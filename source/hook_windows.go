//go:build windows

package main

import (
	"fmt"
	"log"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// Win32 constants used by the keyboard hook and the response-window watcher.
const (
	whKeyboardLL    = 13
	wmKeyDown       = 0x0100
	wmKeyUp         = 0x0101
	wmSysKeyDown    = 0x0104
	wmSysKeyUp      = 0x0105
	wmTimer         = 0x0113
	llkhfInjected   = 0x00000010
	eventSystemFore = 0x0003
	eventObjectShow = 0x8002
	wineventOutCtx  = 0x0000
	gaRoot          = 2
	objIDWindow     = 0
	monitorProbeID  = 0x7A02
	attrTimerID     = 0x7A03
	wmAttrDispatch  = 0x8000 + 0x61 // worker -> hook thread: a pending attribution is waiting
	attrWindowMs    = 600

	hookEventBuffer = 256
	pidCacheTTLMs   = 10_000 // re-resolve a PID's exe after this long (guards against PID reuse)
	pidCacheLimit   = 512
)

var (
	procSetWindowsHookExW   = modUser32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = modUser32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = modUser32.NewProc("CallNextHookEx")
	procMonitorGetModuleW   = modKernel32.NewProc("GetModuleHandleW")
	procSetWinEventHook     = modUser32.NewProc("SetWinEventHook")
	procUnhookWinEvent      = modUser32.NewProc("UnhookWinEvent")
	procSetTimer            = modUser32.NewProc("SetTimer")
	procKillTimer           = modUser32.NewProc("KillTimer")
	procGetTickCount64      = modKernel32.NewProc("GetTickCount64")
	llKeyboardHookCallback  = syscall.NewCallback(llKeyboardProc)
	winEventHookCallback    = syscall.NewCallback(winEventProc)
	hookMon                 *InputMonitor // set once the hook thread installs the hook
)

type comboCode uint32

func makeComboCode(mods, vk uint32) comboCode {
	return comboCode((mods&0x000F)<<16) | comboCode(vk&0xFFFF)
}

type kbdLLHookStruct struct {
	vkCode      uint32
	scanCode    uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

// ignoredResponderClasses are transient / shell windows that never count as a
// shortcut "responder".
var ignoredResponderClasses = map[string]bool{
	"tooltips_class32":            true,
	"ime":                         true,
	"msctfime ui":                 true,
	"#43":                         true,
	"progman":                     true,
	"workerw":                     true,
	"shell_traywnd":               true,
	"shell_secondarytraywnd":      true,
	"windows.ui.core.corewindow":  true,
	"foregroundstaging":           true,
	"multitaskingviewframewindow": true,
}

// ignoredResponderExes are shell components that show windows for system
// gestures (Start menu, task switcher, input UI) rather than handling the
// shortcut themselves.
var ignoredResponderExes = map[string]bool{
	"explorer.exe":                true,
	"textinputhost.exe":           true,
	"searchhost.exe":              true,
	"shellexperiencehost.exe":     true,
	"startmenuexperiencehost.exe": true,
	"applicationframehost.exe":    true,
	"lockapp.exe":                 true,
}

// ---------- compiled rule set handed to the hook thread ----------

// compiledRule is an immutable snapshot of one enabled AppRule.
type compiledRule struct {
	ID     string
	Name   string
	Mode   string // block | action
	Combo  string
	Action Action
}

// appRuleKey is the lookup key for per-app rules (lower-case exe + combo code).
type appRuleKey struct {
	app   string
	combo comboCode
}

// ruleSet is swapped atomically on every configuration change; the hook
// callback only reads it, so no locks are needed on the hot path.
type ruleSet struct {
	paused   bool
	observe  bool
	byApp    map[appRuleKey]*compiledRule // (app.exe, combo) -> rule
	wildcard map[comboCode]*compiledRule  // combo -> rule for "*"
	globals  map[comboCode]bool           // combos owned by Chord's own global hotkeys
}

func buildRuleSet(cfg *Config) *ruleSet {
	rs := &ruleSet{
		paused:   cfg.Paused,
		observe:  cfg.Observe,
		byApp:    map[appRuleKey]*compiledRule{},
		wildcard: map[comboCode]*compiledRule{},
		globals:  map[comboCode]bool{},
	}
	for _, h := range cfg.Hotkeys {
		if !h.Enabled {
			continue
		}
		if c, err := ParseCombo(h.Combo); err == nil {
			rs.globals[makeComboCode(c.Mods, c.VK)] = true
		}
	}
	if cfg.Paused {
		return rs
	}
	for _, r := range cfg.AppRules {
		if !r.Enabled {
			continue
		}
		c, err := ParseCombo(r.Combo)
		if err != nil {
			continue
		}
		key := makeComboCode(c.Mods, c.VK)
		cr := &compiledRule{ID: r.ID, Name: r.Name, Mode: r.Mode, Combo: c.String(), Action: r.Action}
		for _, app := range r.Apps {
			if app == "*" {
				if _, exists := rs.wildcard[key]; !exists {
					rs.wildcard[key] = cr
				}
				continue
			}
			ak := appRuleKey{app: strings.ToLower(app), combo: key}
			if _, exists := rs.byApp[ak]; !exists {
				rs.byApp[ak] = cr
			}
		}
	}
	return rs
}

// pendingAttr tracks a shortcut that was registered globally by some other
// program. We wait a short moment for that program to show its window (for
// example a screenshot overlay) so the event can be attributed to it.
type pendingAttr struct {
	active   bool
	deadline time.Time
	combo    string
	fgApp    string
	fgTitle  string
}

// ---------- input monitor (WH_KEYBOARD_LL + WinEvent watcher) ----------

// hookEvent is a queued key-down handed from the hook thread to the
// attribution worker, where all heavier work (hotkey probing, observation
// bookkeeping, rule activation) happens without delaying the hook.
type hookEvent struct {
	rule    *compiledRule // non-nil when a rule matched and swallowed the key
	combo   Combo
	app     string
	title   string
	observe bool
}

type pidEntry struct {
	name string
	at   uint64
}

// InputMonitor observes key presses system-wide and applies per-app rules.
// The hook is always installed; whether it records or blocks anything is
// decided by the current ruleSet.
type InputMonitor struct {
	rules  atomic.Pointer[ruleSet]
	obs    *Observer
	onRule func(rule *compiledRule, app, title string)

	tid      uint32
	hook     uintptr
	evShow   uintptr
	evFg     uintptr
	ready    chan error
	hasEvent bool

	events    chan hookEvent
	pendingCh chan pendingAttr

	// Owned exclusively by the hook thread.
	mods      uint32
	swallowed [256]bool
	down      [256]bool
	pidCache  map[uint32]pidEntry
	pending   pendingAttr
}

func startInputMonitor(obs *Observer, onRule func(rule *compiledRule, app, title string)) (*InputMonitor, error) {
	m := &InputMonitor{
		obs:       obs,
		onRule:    onRule,
		ready:     make(chan error, 1),
		events:    make(chan hookEvent, hookEventBuffer),
		pendingCh: make(chan pendingAttr, 4),
		pidCache:  map[uint32]pidEntry{},
	}
	go m.worker()
	go m.thread()
	if err := <-m.ready; err != nil {
		return nil, err
	}
	return m, nil
}

// worker drains hook events in order, off the hook thread.
func (m *InputMonitor) worker() {
	for ev := range m.events {
		m.processEvent(ev)
	}
}

// enqueue hands an event to the worker without ever blocking the hook.
func (m *InputMonitor) enqueue(ev hookEvent) {
	select {
	case m.events <- ev:
	default:
		// Worker saturated (pathological key rate): drop rather than stall input.
	}
}

func (m *InputMonitor) processEvent(ev hookEvent) {
	if ev.rule != nil {
		result := "replaced"
		if ev.rule.Mode == "block" {
			result = "blocked"
		}
		if ev.observe && m.obs != nil {
			m.obs.Record(obsEvent{
				App: ev.app, Title: ev.title, Foreground: ev.app, ForegroundTitle: ev.title,
				Combo: ev.combo.String(), Result: result, Rule: ev.rule.Name,
			})
		}
		if m.onRule != nil {
			r := *ev.rule
			m.onRule(&r, ev.app, ev.title)
		}
		return
	}
	if !ev.observe || m.obs == nil {
		return
	}
	comboText := ev.combo.String()
	if probeHotkeyFree(ev.combo.Mods, ev.combo.VK) {
		if isOwnChordWindow(ev.app, ev.title) {
			// Ordinary shortcuts typed inside Chord's own window are not
			// "other apps" and would only pollute the list.
			return
		}
		m.obs.Record(obsEvent{
			App: ev.app, Title: ev.title, Foreground: ev.app, ForegroundTitle: ev.title,
			Combo: comboText, Result: "observed",
		})
		return
	}
	// Registered globally by another program: ask the hook thread to watch
	// briefly for the window that program pops up.
	req := pendingAttr{active: true, combo: comboText, fgApp: ev.app, fgTitle: ev.title}
	select {
	case m.pendingCh <- req:
	default:
		select {
		case <-m.pendingCh:
		default:
		}
		select {
		case m.pendingCh <- req:
		default:
		}
	}
	procPostThreadMessageW.Call(uintptr(m.tid), wmAttrDispatch, 0, 0)
}

func (m *InputMonitor) drainPendingRequests() {
	for {
		select {
		case req := <-m.pendingCh:
			m.startPending(req)
		default:
			return
		}
	}
}

func (m *InputMonitor) thread() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Make sure this thread owns a message queue before installing the hooks.
	var msg winMsg
	procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)

	hookMon = m
	hmod, _, _ := procMonitorGetModuleW.Call(0)
	h, _, callErr := procSetWindowsHookExW.Call(whKeyboardLL, llKeyboardHookCallback, hmod, 0)
	if h == 0 {
		hookMon = nil
		code := uint32(0)
		if e, ok := callErr.(syscall.Errno); ok {
			code = uint32(e)
		}
		log.Printf("keyboard hook install failed: code=%d", code)
		m.ready <- fmt.Errorf("无法安装全局键盘钩子（错误码 %d）", code)
		return
	}
	m.hook = h
	// Out-of-context WinEvent hooks deliver their callbacks on this thread as
	// long as it pumps messages, which the loop below does.
	evShow, _, _ := procSetWinEventHook.Call(eventObjectShow, eventObjectShow, 0, winEventHookCallback, 0, 0, wineventOutCtx)
	evFg, _, _ := procSetWinEventHook.Call(eventSystemFore, eventSystemFore, 0, winEventHookCallback, 0, 0, wineventOutCtx)
	m.evShow, m.evFg = evShow, evFg
	m.hasEvent = evShow != 0 || evFg != 0
	if !m.hasEvent {
		log.Printf("window event hooks unavailable; global hotkey responders cannot be identified")
	}
	tid, _, _ := procGetCurrentThreadId.Call()
	m.tid = uint32(tid)
	m.ready <- nil

	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if msg.message == wmTimer && msg.wParam == attrTimerID {
			m.checkPending()
		} else if msg.message == wmAttrDispatch {
			m.drainPendingRequests()
		}
	}
	m.flushPending()
	close(m.events)
	procKillTimer.Call(0, attrTimerID)
	if m.evShow != 0 {
		procUnhookWinEvent.Call(m.evShow)
	}
	if m.evFg != 0 {
		procUnhookWinEvent.Call(m.evFg)
	}
	procUnhookWindowsHookEx.Call(m.hook)
	hookMon = nil
}

// SetRules publishes a new immutable rule snapshot to the hook thread.
func (m *InputMonitor) SetRules(rs *ruleSet) {
	if m != nil {
		m.rules.Store(rs)
	}
}

// Stop removes the hooks and ends their message loop.
func (m *InputMonitor) Stop() {
	if m != nil && m.tid != 0 {
		procPostThreadMessageW.Call(uintptr(m.tid), 0x0012 /* WM_QUIT */, 0, 0)
	}
}

// kbdStructFromLParam reinterprets the LPARAM pointer handed to the hook.
// Going through the address of the parameter keeps go vet's unsafeptr check
// satisfied while producing the same pointer value Windows passed in.
func kbdStructFromLParam(lParam uintptr) *kbdLLHookStruct {
	return *(**kbdLLHookStruct)(unsafe.Pointer(&lParam))
}

func callNextHook(nCode, wParam, lParam uintptr) uintptr {
	r, _, _ := procCallNextHookEx.Call(0, nCode, wParam, lParam)
	return r
}

func modifierBit(vk uint32) uint32 {
	switch vk {
	case 0xA2, 0xA3, 0x11: // L/R Ctrl
		return modCtrl
	case 0xA4, 0xA5, 0x12: // L/R Alt
		return modAlt
	case 0xA0, 0xA1, 0x10: // L/R Shift
		return modShift
	case 0x5B, 0x5C: // L/R Win
		return modWin
	}
	return 0
}

// llKeyboardProc runs on the hook thread for every keyboard event. It must
// stay tiny: state tracking, an atomic rule load, an in-memory lookup and
// (at most) one cached pid->exe lookup. Everything else is queued to the
// worker via enqueue.
func llKeyboardProc(nCode, wParam, lParam uintptr) uintptr {
	m := hookMon
	if int32(nCode) < 0 || m == nil {
		return callNextHook(nCode, wParam, lParam)
	}
	kb := kbdStructFromLParam(lParam)
	// Injected events are intentionally processed too: automation tools such as
	// AutoHotkey or SendKeys are legitimate sources of shortcuts. Chord's own
	// SendInput calls (Unicode text, media keys) never carry a shortcut key, so
	// they cannot trigger rules or show up as observed shortcuts.
	msg := uint32(wParam)
	down := msg == wmKeyDown || msg == wmSysKeyDown
	up := msg == wmKeyUp || msg == wmSysKeyUp
	vk := kb.vkCode

	if bit := modifierBit(vk); bit != 0 {
		if down {
			m.mods |= bit
		} else if up {
			m.mods &^= bit
		}
		return callNextHook(nCode, wParam, lParam)
	}
	if vk >= 256 {
		return callNextHook(nCode, wParam, lParam)
	}
	if up {
		m.down[vk] = false
		if m.swallowed[vk] {
			m.swallowed[vk] = false
			return 1
		}
		return callNextHook(nCode, wParam, lParam)
	}
	if !down {
		return callNextHook(nCode, wParam, lParam)
	}
	if m.swallowed[vk] {
		// auto-repeat while the key is held down on a swallowed key
		return 1
	}
	if m.down[vk] {
		// auto-repeat of a shortcut that was already handled on key-down
		return callNextHook(nCode, wParam, lParam)
	}
	if _, known := vkToKeyName[vk]; !known {
		return callNextHook(nCode, wParam, lParam)
	}
	isFKey := vk >= 0x70 && vk <= 0x87
	if m.mods == 0 && !isFKey {
		return callNextHook(nCode, wParam, lParam)
	}
	rs := m.rules.Load()
	if rs == nil || rs.paused {
		return callNextHook(nCode, wParam, lParam)
	}
	m.down[vk] = true
	code := makeComboCode(m.mods, vk)
	if rs.globals[code] {
		// Chord's own global hotkey: RegisterHotKey handles it.
		return callNextHook(nCode, wParam, lParam)
	}

	needApp := len(rs.byApp) > 0 || rs.observe
	needTitle := rs.observe
	var fg uintptr
	var app, title string
	if needApp || needTitle {
		fg, _, _ = procGetForegroundWindow.Call()
	}
	if needApp {
		app = m.exeForWindow(fg)
	}

	if rule := m.matchCode(rs, app, code); rule != nil {
		m.swallowed[vk] = true
		if needTitle {
			title = windowTitle(fg)
		}
		m.enqueue(hookEvent{
			rule: rule, combo: Combo{Mods: m.mods, VK: vk},
			app: app, title: title, observe: rs.observe,
		})
		return 1
	}
	if rs.observe {
		title = windowTitle(fg)
		m.enqueue(hookEvent{
			combo: Combo{Mods: m.mods, VK: vk},
			app:   app, title: title, observe: true,
		})
	}
	return callNextHook(nCode, wParam, lParam)
}

// probeHotkeyFree reports whether a combination can be registered right now.
// A successful registration is released immediately, so nothing stays owned.
func probeHotkeyFree(mods, vk uint32) bool {
	r, _, _ := procRegisterHotKey.Call(0, monitorProbeID, uintptr(mods|modNoRepeat), uintptr(vk))
	if r == 0 {
		return false
	}
	procUnregisterHotKey.Call(0, monitorProbeID)
	return true
}

// startPending arms the short attribution window (called on the hook thread
// after the worker reported that another program owns the combination).
//   - If the combination is not registered as a global hotkey, it belongs to
//     the foreground application (ordinary in-app shortcuts).
//   - If another program registered it globally, the foreground app did not
//     receive it; we watch briefly for the window that program pops up
//     (e.g. a screenshot overlay) and attribute the press to that process.
//     When nothing shows up the press is recorded as an unidentified global
//     hotkey instead of being blamed on the foreground window.
func (m *InputMonitor) startPending(p pendingAttr) {
	m.flushPending()
	p.active = true
	p.deadline = time.Now().Add(attrWindowMs * time.Millisecond)
	m.pending = p
	procSetTimer.Call(0, attrTimerID, 100, 0)
}

func (m *InputMonitor) clearPending() {
	m.pending = pendingAttr{}
	procKillTimer.Call(0, attrTimerID)
}

// flushPending records the waiting global hotkey as unidentified.
func (m *InputMonitor) flushPending() {
	p := m.pending
	if !p.active {
		return
	}
	m.clearPending()
	if m.obs != nil {
		m.obs.Record(obsEvent{
			Foreground: p.fgApp, ForegroundTitle: p.fgTitle,
			Combo: p.combo, Result: "observed", Global: true,
		})
	}
}

// checkPending is called from the hook thread's timer message.
func (m *InputMonitor) checkPending() {
	if m.pending.active && time.Now().After(m.pending.deadline) {
		m.flushPending()
	}
}

// winEventProc receives EVENT_OBJECT_SHOW / EVENT_SYSTEM_FOREGROUND on the
// hook thread while a pending global hotkey is waiting for its responder.
func winEventProc(hook, event, hwnd, idObject, idChild, idEventThread, dwmsEventTime uintptr) uintptr {
	m := hookMon
	if m == nil || hwnd == 0 || !m.pending.active {
		return 0
	}
	m.onWinEvent(uint32(event), hwnd, int32(idObject), int32(idChild))
	return 0
}

func (m *InputMonitor) onWinEvent(event uint32, hwnd uintptr, idObject, idChild int32) {
	if time.Now().After(m.pending.deadline) {
		m.flushPending()
		return
	}
	if event == eventObjectShow && (idObject != objIDWindow || idChild != 0) {
		return // only whole windows, not child controls / menu items
	}
	top, _, _ := procGetAncestor.Call(hwnd, gaRoot)
	topHwnd := top
	if topHwnd == 0 {
		topHwnd = hwnd
	}
	if vis, _, _ := procIsWindowVisible.Call(topHwnd); vis == 0 {
		return
	}
	if ignoredResponderClasses[windowClass(topHwnd)] {
		return
	}
	if isCloakedWindow(topHwnd) {
		return
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(topHwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return
	}
	exe := m.exeForPid(pid)
	if exe == "" || ignoredResponderExes[exe] {
		return
	}
	title := windowTitle(topHwnd)
	if isOwnChordWindow(exe, title) {
		return
	}
	if !windowMinSizeAreaOK(topHwnd, 220, 140, 40000) {
		return // ignore toasts, tooltips and other small transient windows
	}
	p := m.pending
	m.clearPending()
	if m.obs != nil {
		m.obs.Record(obsEvent{
			App: exe, Title: title,
			Foreground: p.fgApp, ForegroundTitle: p.fgTitle,
			Combo: p.combo, Result: "observed", Global: true,
		})
	}
}

func (m *InputMonitor) matchCode(rs *ruleSet, app string, code comboCode) *compiledRule {
	if app != "" {
		if r, ok := rs.byApp[appRuleKey{app: app, combo: code}]; ok {
			return r
		}
	}
	if r, ok := rs.wildcard[code]; ok {
		return r
	}
	return nil
}

func (m *InputMonitor) exeForWindow(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return ""
	}
	return m.exeForPid(pid)
}

// exeForPid resolves a PID to its lower-case exe name. Results are cached for
// pidCacheTTLMs so a reused PID cannot be attributed to a stale process, and
// expired entries are swept before the cache is dropped wholesale.
func (m *InputMonitor) exeForPid(pid uint32) string {
	raw, _, _ := procGetTickCount64.Call()
	now := uint64(raw)
	if e, ok := m.pidCache[pid]; ok && now-e.at < pidCacheTTLMs {
		return e.name
	}
	if len(m.pidCache) >= pidCacheLimit {
		for k, e := range m.pidCache {
			if now-e.at >= pidCacheTTLMs {
				delete(m.pidCache, k)
			}
		}
		if len(m.pidCache) >= pidCacheLimit {
			m.pidCache = make(map[uint32]pidEntry, 64)
		}
	}
	name := processBaseName(pid)
	m.pidCache[pid] = pidEntry{name: name, at: now}
	return name
}
