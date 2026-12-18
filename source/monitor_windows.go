//go:build windows

package main

import (
	"fmt"
	"log"
	"runtime"
	"sort"
	"strings"
	"sync"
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
	attrWindowMs    = 600
	dwmwaCloaked    = 14

	maxObservedEntries   = 400
	maxRecentEvents      = 40
	maxObservedTitleRune = 72
)

type kbdLLHookStruct struct {
	vkCode      uint32
	scanCode    uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

type winRect struct {
	Left, Top, Right, Bottom int32
}

var (
	procSetWindowsHookExW   = modUser32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = modUser32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = modUser32.NewProc("CallNextHookEx")
	procGetWindowTextW      = modUser32.NewProc("GetWindowTextW")
	procMonitorGetModuleW   = modKernel32.NewProc("GetModuleHandleW")
	procSetWinEventHook     = modUser32.NewProc("SetWinEventHook")
	procUnhookWinEvent      = modUser32.NewProc("UnhookWinEvent")
	procGetAncestor         = modUser32.NewProc("GetAncestor")
	procGetClassNameW       = modUser32.NewProc("GetClassNameW")
	procGetWindowRect       = modUser32.NewProc("GetWindowRect")
	procSetTimer            = modUser32.NewProc("SetTimer")
	procKillTimer           = modUser32.NewProc("KillTimer")
	modDwmapi               = syscall.NewLazyDLL("dwmapi.dll")
	procDwmGetWindowAttr    = modDwmapi.NewProc("DwmGetWindowAttribute")
	llKeyboardHookCallback  = syscall.NewCallback(llKeyboardProc)
	winEventHookCallback    = syscall.NewCallback(winEventProc)
	hookMon                 *InputMonitor // set once the hook thread installs the hook
)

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

// ruleSet is swapped atomically on every configuration change; the hook
// callback only reads it, so no locks are needed on the hot path.
type ruleSet struct {
	paused   bool
	observe  bool
	byApp    map[string]*compiledRule // "app.exe|ctrl+alt+k" -> rule
	wildcard map[string]*compiledRule // "ctrl+alt+k" -> rule for "*"
	globals  map[string]bool          // combos owned by Chord's own global hotkeys
}

func buildRuleSet(cfg *Config) *ruleSet {
	rs := &ruleSet{
		paused:   cfg.Paused,
		observe:  cfg.Observe,
		byApp:    map[string]*compiledRule{},
		wildcard: map[string]*compiledRule{},
		globals:  map[string]bool{},
	}
	for _, h := range cfg.Hotkeys {
		if !h.Enabled {
			continue
		}
		if c, err := ParseCombo(h.Combo); err == nil {
			rs.globals[strings.ToLower(c.String())] = true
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
		key := strings.ToLower(c.String())
		cr := &compiledRule{ID: r.ID, Name: r.Name, Mode: r.Mode, Combo: c.String(), Action: r.Action}
		for _, app := range r.Apps {
			if app == "*" {
				if _, exists := rs.wildcard[key]; !exists {
					rs.wildcard[key] = cr
				}
				continue
			}
			ak := strings.ToLower(app) + "|" + key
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

	// Owned exclusively by the hook thread.
	mods      uint32
	swallowed map[uint32]bool
	down      map[uint32]bool
	pidCache  map[uint32]string
	pending   pendingAttr
}

func startInputMonitor(obs *Observer, onRule func(rule *compiledRule, app, title string)) (*InputMonitor, error) {
	m := &InputMonitor{
		obs:       obs,
		onRule:    onRule,
		ready:     make(chan error, 1),
		swallowed: map[uint32]bool{},
		down:      map[uint32]bool{},
		pidCache:  map[uint32]string{},
	}
	go m.thread()
	if err := <-m.ready; err != nil {
		return nil, err
	}
	return m, nil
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
		}
	}
	m.flushPending()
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

// llKeyboardProc runs on the hook thread for every keyboard event.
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
	if up {
		delete(m.down, vk)
		if m.swallowed[vk] {
			delete(m.swallowed, vk)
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
	combo := Combo{Mods: m.mods, VK: vk}
	comboText := combo.String()
	comboKey := strings.ToLower(comboText)
	if rs.globals[comboKey] {
		// Chord's own global hotkey: RegisterHotKey handles it.
		return callNextHook(nCode, wParam, lParam)
	}

	fg, _, _ := procGetForegroundWindow.Call()
	app := m.exeForWindow(fg)
	title := windowTitle(fg)

	if rule := m.match(rs, app, comboKey); rule != nil {
		m.swallowed[vk] = true
		result := "replaced"
		if rule.Mode == "block" {
			result = "blocked"
		}
		if rs.observe && m.obs != nil {
			m.obs.Record(obsEvent{
				App: app, Title: title, Foreground: app, ForegroundTitle: title,
				Combo: comboText, Result: result, Rule: rule.Name,
			})
		}
		if m.onRule != nil {
			r := *rule
			go m.onRule(&r, app, title)
		}
		return 1
	}
	if rs.observe {
		m.handleObservedShortcut(combo, comboText, app, title)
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

// isOwnChordWindow recognises Chord's own Edge app window by its title.
func isOwnChordWindow(exe, title string) bool {
	return strings.EqualFold(exe, "msedge.exe") && isChordWindowTitle(title)
}

// handleObservedShortcut decides which application actually handled a shortcut.
//
//   - If the combination is not registered as a global hotkey, it belongs to
//     the foreground application (ordinary in-app shortcuts).
//   - If another program registered it globally, the foreground app did not
//     receive it; we watch briefly for the window that program pops up
//     (e.g. a screenshot overlay) and attribute the press to that process.
//     When nothing shows up the press is recorded as an unidentified global
//     hotkey instead of being blamed on the foreground window.
func (m *InputMonitor) handleObservedShortcut(c Combo, comboText, fgApp, fgTitle string) {
	if m.obs == nil {
		return
	}
	if probeHotkeyFree(c.Mods, c.VK) {
		if isOwnChordWindow(fgApp, fgTitle) {
			// Ordinary shortcuts typed inside Chord's own window are not
			// "other apps" and would only pollute the list.
			return
		}
		m.obs.Record(obsEvent{
			App: fgApp, Title: fgTitle, Foreground: fgApp, ForegroundTitle: fgTitle,
			Combo: comboText, Result: "observed",
		})
		return
	}
	m.startPending(comboText, fgApp, fgTitle)
}

func (m *InputMonitor) startPending(combo, fgApp, fgTitle string) {
	m.flushPending()
	m.pending = pendingAttr{
		active:   true,
		deadline: time.Now().Add(attrWindowMs * time.Millisecond),
		combo:    combo,
		fgApp:    fgApp,
		fgTitle:  fgTitle,
	}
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
	var rc winRect
	if ok, _, _ := procGetWindowRect.Call(topHwnd, uintptr(unsafe.Pointer(&rc))); ok == 0 {
		return
	}
	w := int64(rc.Right - rc.Left)
	h := int64(rc.Bottom - rc.Top)
	if w < 220 || h < 140 || w*h < 40000 {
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

func windowClass(hwnd uintptr) string {
	var buf [128]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return strings.ToLower(syscall.UTF16ToString(buf[:n]))
}

func isCloakedWindow(hwnd uintptr) bool {
	var cloaked uint32
	r, _, _ := procDwmGetWindowAttr.Call(hwnd, dwmwaCloaked, uintptr(unsafe.Pointer(&cloaked)), unsafe.Sizeof(cloaked))
	return r == 0 && cloaked != 0
}

func (m *InputMonitor) match(rs *ruleSet, app, comboKey string) *compiledRule {
	if app != "" {
		if r, ok := rs.byApp[app+"|"+comboKey]; ok {
			return r
		}
	}
	if r, ok := rs.wildcard[comboKey]; ok {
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

func (m *InputMonitor) exeForPid(pid uint32) string {
	if name, ok := m.pidCache[pid]; ok {
		return name
	}
	if len(m.pidCache) > 512 {
		m.pidCache = map[uint32]string{}
	}
	name := processBaseName(pid)
	m.pidCache[pid] = name
	return name
}

func windowTitle(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	var buf [128]uint16
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// ---------- observer: aggregated shortcuts seen in other apps ----------

// obsEvent is one observed shortcut press. App is the responding application
// (empty for a global hotkey whose responder window never appeared).
type obsEvent struct {
	App             string
	Title           string
	Foreground      string
	ForegroundTitle string
	Combo           string
	Result          string // observed | blocked | replaced
	Rule            string
	Global          bool
}

// ObservedEntry aggregates one (responder app, combo) pair seen while monitoring.
type ObservedEntry struct {
	App             string `json:"app"` // responder; empty = unidentified global hotkey
	Title           string `json:"title,omitempty"`
	Foreground      string `json:"foreground,omitempty"`
	ForegroundTitle string `json:"foreground_title,omitempty"`
	Global          bool   `json:"global,omitempty"`
	Combo           string `json:"combo"`
	Count           int    `json:"count"`
	Blocked         int    `json:"blocked"`
	Replace         int    `json:"replaced"`
	First           string `json:"first"`
	Last            string `json:"last"`
}

// RecentEvent is one line in the live observation feed.
type RecentEvent struct {
	Time            string `json:"time"`
	App             string `json:"app"`
	Title           string `json:"title,omitempty"`
	Foreground      string `json:"foreground,omitempty"`
	ForegroundTitle string `json:"foreground_title,omitempty"`
	Global          bool   `json:"global,omitempty"`
	Combo           string `json:"combo"`
	Result          string `json:"result"` // observed | blocked | replaced
	Rule            string `json:"rule,omitempty"`
}

// Observer keeps the in-memory observed shortcut registry.
type Observer struct {
	mu      sync.Mutex
	entries map[string]*ObservedEntry
	recent  []RecentEvent
	total   int
}

func newObserver() *Observer {
	return &Observer{entries: map[string]*ObservedEntry{}, recent: []RecentEvent{}}
}

func trimTitle(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > maxObservedTitleRune {
		return string(r[:maxObservedTitleRune]) + "…"
	}
	return string(r)
}

// Record notes one shortcut press.
func (o *Observer) Record(ev obsEvent) {
	if o == nil {
		return
	}
	ev.Title = trimTitle(ev.Title)
	ev.ForegroundTitle = trimTitle(ev.ForegroundTitle)
	now := time.Now().Format(time.RFC3339)
	key := "__global__|" + ev.Combo
	if ev.App != "" {
		key = ev.App + "|" + ev.Combo
	}

	o.mu.Lock()
	defer o.mu.Unlock()
	e := o.entries[key]
	if e == nil {
		e = &ObservedEntry{App: ev.App, Combo: ev.Combo, Global: ev.Global, First: now}
		o.entries[key] = e
	}
	e.Count++
	e.Global = ev.Global
	e.Title = ev.Title
	e.Foreground = ev.Foreground
	e.ForegroundTitle = ev.ForegroundTitle
	e.Last = now
	switch ev.Result {
	case "blocked":
		e.Blocked++
	case "replaced":
		e.Replace++
	}
	re := RecentEvent{
		Time: now, App: ev.App, Title: ev.Title,
		Foreground: ev.Foreground, ForegroundTitle: ev.ForegroundTitle,
		Global: ev.Global, Combo: ev.Combo, Result: ev.Result, Rule: ev.Rule,
	}
	o.recent = append([]RecentEvent{re}, o.recent...)
	if len(o.recent) > maxRecentEvents {
		o.recent = o.recent[:maxRecentEvents]
	}
	o.total++
	if len(o.entries) > maxObservedEntries {
		o.evictLocked()
	}
}

// evictLocked drops the least useful entry: lowest count, then oldest.
func (o *Observer) evictLocked() {
	var victimKey string
	var victim *ObservedEntry
	for k, e := range o.entries {
		if victim == nil || e.Count < victim.Count || (e.Count == victim.Count && e.Last < victim.Last) {
			victimKey, victim = k, e
		}
	}
	if victim != nil {
		delete(o.entries, victimKey)
	}
}

func (o *Observer) Clear() {
	if o == nil {
		return
	}
	o.mu.Lock()
	o.entries = map[string]*ObservedEntry{}
	o.recent = []RecentEvent{}
	o.total = 0
	o.mu.Unlock()
}

// Snapshot returns entries sorted by count (desc), then most recent first.
func (o *Observer) Snapshot() ([]ObservedEntry, []RecentEvent, int) {
	if o == nil {
		return []ObservedEntry{}, []RecentEvent{}, 0
	}
	o.mu.Lock()
	out := make([]ObservedEntry, 0, len(o.entries))
	for _, e := range o.entries {
		out = append(out, *e)
	}
	recent := make([]RecentEvent, len(o.recent))
	copy(recent, o.recent)
	total := o.total
	o.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Last > out[j].Last
	})
	return out, recent, total
}

// NoticeFor reports the most frequent observed entry for a combination.
func (o *Observer) NoticeFor(combo string) (app string, count int, global bool, ok bool) {
	if o == nil {
		return "", 0, false, false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, e := range o.entries {
		if strings.EqualFold(e.Combo, combo) && e.Count > count {
			app, count, global, ok = e.App, e.Count, e.Global, true
		}
	}
	return
}
