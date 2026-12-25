package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	appName     = "Chord"
	appVersion  = "1.1.7"
	defaultPort = 17892
	maxLogs     = 200
)

var errNotFound = errors.New("快捷方式不存在，可能已被删除")

// Options carries command-line switches into the application.
type Options struct {
	DataDir   string
	APIPort   int
	NoBrowser bool
	NoTray    bool
	Minimized bool
	ExitFunc  func()
}

// LogEntry is one line in the in-memory activity log.
type LogEntry struct {
	Time   string `json:"time"`
	Hotkey string `json:"hotkey_id,omitempty"`
	Name   string `json:"name"`
	Combo  string `json:"combo"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	Manual bool   `json:"manual"`
	Source string `json:"source,omitempty"` // hotkey | rule
	App    string `json:"app,omitempty"`    // foreground app for rule entries
}

type hotkeyStatus struct {
	Status string // active | disabled | conflict
	Error  string
}

// HotkeyView is a Hotkey enriched with its live registration state.
type HotkeyView struct {
	Hotkey
	Status  string `json:"status"` // active | paused | disabled | conflict
	Error   string `json:"error,omitempty"`
	Summary string `json:"summary"`
}

// AppRuleView is an AppRule enriched with its summary for the UI.
type AppRuleView struct {
	AppRule
	Summary string `json:"summary"`
}

type Counts struct {
	Total    int `json:"total"`
	Active   int `json:"active"`
	Disabled int `json:"disabled"`
	Conflict int `json:"conflict"`
	Paused   int `json:"paused"`
}

// StateSnapshot is everything the dashboard needs to draw a frame.
type StateSnapshot struct {
	App       string        `json:"app"`
	Version   string        `json:"version"`
	Paused    bool          `json:"paused"`
	Silent    bool          `json:"silent"`
	Autostart bool          `json:"autostart"`
	Port      int           `json:"port"`
	DataDir   string        `json:"data_dir"`
	Hotkeys   []HotkeyView  `json:"hotkeys"`
	Rules     []AppRuleView `json:"rules"`
	Counts    Counts        `json:"counts"`
	Observe   bool          `json:"observe"`
	HookOK    bool          `json:"hook_ok"`
	HookError string        `json:"hook_error,omitempty"`
	LogCount  int           `json:"log_count"`
	UptimeSec int64         `json:"uptime_sec"`
}

// RuleInput is the editable payload for app rule create / update requests.
type RuleInput struct {
	Name    string   `json:"name"`
	Apps    []string `json:"apps"`
	Combo   string   `json:"combo"`
	Mode    string   `json:"mode"`
	Enabled *bool    `json:"enabled"`
	Action  Action   `json:"action"`
}

// HotkeyInput is the editable payload for create / update requests.
type HotkeyInput struct {
	Name    string `json:"name"`
	Combo   string `json:"combo"`
	Enabled *bool  `json:"enabled"`
	Action  Action `json:"action"`
}

// SettingsInput toggles application-level preferences.
type SettingsInput struct {
	Autostart *bool `json:"autostart"`
	Silent    *bool `json:"silent"`
}

// ProbeResult answers "is this combination available?".
type ProbeResult struct {
	OK      bool   `json:"ok"`
	Reason  string `json:"reason,omitempty"` // internal | occupied | invalid | error
	Message string `json:"message,omitempty"`
	Notice  string `json:"notice,omitempty"` // non-blocking hint when the combo is free
}

type App struct {
	opts    Options
	dataDir string
	apiPort int
	token   string
	started time.Time

	syncMu sync.Mutex // serialises config mutations + apply()

	winMu sync.Mutex // serialises opening / focusing the single UI window
	uiPID uint32     // Edge process of the last launched UI window (0 = unknown)

	mu       sync.Mutex
	cfg      Config
	statuses map[string]hotkeyStatus
	logs     []LogEntry
	quitting bool

	// Cached autostart state: the registry is read once, then kept in sync
	// with UpdateSettings so Snapshot does not hit the registry on every poll.
	autoStart      bool
	autoStartKnown bool

	hm      *HotkeyManager
	mon     *InputMonitor
	obs     *Observer
	hookOK  bool
	hookErr string
	tray    *Tray
	srv     *http.Server
	ln      net.Listener
}

func NewApp(opts Options) (*App, error) {
	cfgPath := filepath.Join(opts.DataDir, "config.json")
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		return nil, err
	}
	a := &App{
		opts:     opts,
		dataDir:  opts.DataDir,
		token:    randomToken(16),
		started:  time.Now(),
		cfg:      cfg,
		statuses: map[string]hotkeyStatus{},
		logs:     []LogEntry{},
		obs:      newObserver(),
	}
	return a, nil
}

func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func (a *App) configPath() string { return filepath.Join(a.dataDir, "config.json") }

// ---------- lifecycle ----------

func (a *App) Start() error {
	hm, err := startHotkeyManager(func(id string) { a.Trigger(id, false) })
	if err != nil {
		return fmt.Errorf("无法创建快捷键监听线程：%w", err)
	}
	a.hm = hm
	if mon, merr := startInputMonitor(a.obs, a.onRuleFire); merr != nil {
		a.hookErr = merr.Error()
		log.Printf("input monitor unavailable: %v", merr)
	} else {
		a.mon = mon
		a.hookOK = true
	}
	a.apply()

	if !a.opts.NoTray {
		tray, terr := startTray(
			func() { a.OpenWindow() },
			func() { _ = a.SetPaused(!a.IsPaused()) },
			func() { a.Quit() },
		)
		if terr != nil {
			log.Printf("tray init failed: %v", terr)
		} else {
			a.tray = tray
			a.apply()
		}
	}

	ln, port, lerr := listenLocal(a.opts.APIPort)
	if lerr != nil {
		return fmt.Errorf("本地界面端口不可用：%w", lerr)
	}
	a.ln, a.apiPort = ln, port
	a.srv = &http.Server{Handler: a.routes()}
	go func() { _ = a.srv.Serve(ln) }()
	a.writeRuntimeInfo()

	// A window left over from a previous session (crash / forced kill) would
	// carry a stale token, so close it before optionally opening the fresh one.
	closeChordWindows()
	if !a.opts.NoBrowser && !a.opts.Minimized {
		a.OpenWindow()
	}
	return nil
}

// OpenWindow focuses Chord's single UI window, opening it only when it does
// not exist. Calls are serialised and wait for a freshly launched window so
// rapid tray clicks or repeated exe launches never create extra windows.
func (a *App) OpenWindow() {
	a.winMu.Lock()
	defer a.winMu.Unlock()
	port := a.apiPort
	if port == 0 {
		return
	}
	if hwnd := findChordWindow(a.uiPID); hwnd != 0 {
		activateChordWindow(hwnd)
		ensureTaskbarIcon(hwnd)
		return
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/", port)
	if pid := openAppWindow(url, filepath.Join(a.dataDir, "ui-profile")); pid > 0 {
		a.uiPID = uint32(pid)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(90 * time.Millisecond)
		if hwnd := findChordWindow(a.uiPID); hwnd != 0 {
			centerChordWindow(hwnd)
			time.Sleep(120 * time.Millisecond)
			centerChordWindow(hwnd)
			activateChordWindow(hwnd)
			ensureTaskbarIcon(hwnd)
			return
		}
	}
}

func (a *App) Quit() {
	a.mu.Lock()
	if a.quitting {
		a.mu.Unlock()
		return
	}
	a.quitting = true
	a.mu.Unlock()
	if a.hm != nil {
		a.hm.Stop()
	}
	if a.mon != nil {
		a.mon.Stop()
	}
	if a.tray != nil {
		a.tray.Remove()
	}
	closeChordWindows()
	time.Sleep(500 * time.Millisecond)
	cleanUiCache(filepath.Join(a.dataDir, "ui-profile"), 4)
	if a.srv != nil {
		_ = a.srv.Close()
	}
	if a.opts.ExitFunc != nil {
		a.opts.ExitFunc()
	}
}

func listenLocal(from int) (net.Listener, int, error) {
	if from <= 0 {
		from = defaultPort
	}
	var lastErr error
	for p := from; p <= from+20; p++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil {
			return ln, p, nil
		}
		lastErr = err
	}
	return nil, 0, lastErr
}

type runtimeInfo struct {
	APIPort int `json:"api_port"`
	PID     int `json:"pid"`
}

func (a *App) writeRuntimeInfo() {
	b, _ := json.Marshal(runtimeInfo{APIPort: a.apiPort, PID: os.Getpid()})
	_ = os.WriteFile(filepath.Join(a.dataDir, "runtime.json"), b, 0o600)
}

// ---------- registration ----------

// apply pushes the current configuration to the hotkey thread and refreshes
// per-hotkey statuses + tray tooltip. Callers must hold syncMu (or be Start).
func (a *App) apply() {
	a.mu.Lock()
	paused := a.cfg.Paused
	items := make([]hkItem, 0, len(a.cfg.Hotkeys))
	if !paused {
		for _, h := range a.cfg.Hotkeys {
			if !h.Enabled {
				continue
			}
			c, err := ParseCombo(h.Combo)
			if err != nil {
				continue
			}
			items = append(items, hkItem{ID: h.ID, Mods: c.Mods, VK: c.VK})
		}
	}
	a.mu.Unlock()

	errs := map[string]string{}
	if a.hm != nil {
		errs = a.hm.Sync(items)
	}

	a.mu.Lock()
	next := make(map[string]hotkeyStatus, len(a.cfg.Hotkeys))
	for _, h := range a.cfg.Hotkeys {
		switch {
		case !h.Enabled:
			next[h.ID] = hotkeyStatus{Status: "disabled"}
		case paused:
			next[h.ID] = hotkeyStatus{Status: "active"}
		default:
			if msg, bad := errs[h.ID]; bad {
				next[h.ID] = hotkeyStatus{Status: "conflict", Error: msg}
			} else {
				next[h.ID] = hotkeyStatus{Status: "active"}
			}
		}
	}
	a.statuses = next
	rs := buildRuleSet(&a.cfg)
	activeListening, tip := a.trayStateLocked()
	a.mu.Unlock()
	if a.mon != nil {
		a.mon.SetRules(rs)
	}
	if a.tray != nil {
		a.tray.SetStatus(activeListening, tip)
	}
}

func (a *App) trayStateLocked() (bool, string) {
	if a.cfg.Paused {
		return false, "Chord · 快捷键已暂停"
	}
	n := 0
	for _, h := range a.cfg.Hotkeys {
		if h.Enabled && a.statuses[h.ID].Status == "active" {
			n++
		}
	}
	if n == 0 {
		return true, "Chord · 监听中（暂无生效的快捷键）"
	}
	return true, fmt.Sprintf("Chord · 监听中 · %d 个快捷键生效", n)
}

// mutate runs fn with cfg locked, persists the result and re-registers hotkeys.
func (a *App) mutate(fn func(cfg *Config) error) error {
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	a.mu.Lock()
	if err := fn(&a.cfg); err != nil {
		a.mu.Unlock()
		return err
	}
	if a.cfg.Hotkeys == nil {
		a.cfg.Hotkeys = []Hotkey{}
	}
	if a.cfg.AppRules == nil {
		a.cfg.AppRules = []AppRule{}
	}
	err := saveConfig(a.configPath(), a.cfg)
	a.mu.Unlock()
	if err != nil {
		log.Printf("save config failed: %v", err)
		return fmt.Errorf("保存配置失败：%v", err)
	}
	a.apply()
	return nil
}

// ---------- queries ----------

func (a *App) IsPaused() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.Paused
}

func (a *App) viewLocked(h Hotkey) HotkeyView {
	st := a.statuses[h.ID]
	status, msg := st.Status, st.Error
	if status == "" {
		if h.Enabled {
			status = "active"
		} else {
			status = "disabled"
		}
	}
	if status == "active" && a.cfg.Paused {
		status = "paused"
	}
	return HotkeyView{Hotkey: h, Status: status, Error: msg, Summary: describeAction(h.Action)}
}

func (a *App) viewOf(id string) (HotkeyView, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, h := range a.cfg.Hotkeys {
		if h.ID == id {
			return a.viewLocked(h), true
		}
	}
	return HotkeyView{}, false
}

func (a *App) Snapshot() StateSnapshot {
	a.mu.Lock()
	views := make([]HotkeyView, 0, len(a.cfg.Hotkeys))
	var counts Counts
	for _, h := range a.cfg.Hotkeys {
		v := a.viewLocked(h)
		views = append(views, v)
		counts.Total++
		switch v.Status {
		case "active":
			counts.Active++
		case "paused":
			counts.Paused++
		case "disabled":
			counts.Disabled++
		case "conflict":
			counts.Conflict++
		}
	}
	ruleViews := make([]AppRuleView, 0, len(a.cfg.AppRules))
	for _, r := range a.cfg.AppRules {
		ruleViews = append(ruleViews, AppRuleView{AppRule: r, Summary: describeRule(r)})
	}
	snap := StateSnapshot{
		App:       "chord",
		Version:   appVersion,
		Paused:    a.cfg.Paused,
		Silent:    a.cfg.Silent,
		Port:      a.apiPort,
		DataDir:   a.dataDir,
		Hotkeys:   views,
		Rules:     ruleViews,
		Counts:    counts,
		Observe:   a.cfg.Observe,
		HookOK:    a.hookOK,
		HookError: a.hookErr,
		LogCount:  len(a.logs),
		UptimeSec: int64(time.Since(a.started).Seconds()),
		Autostart: a.autoStartLocked(),
	}
	a.mu.Unlock()
	return snap
}

// autoStartLocked returns the cached autostart state, reading the registry at
// most once per process. Caller holds a.mu.
func (a *App) autoStartLocked() bool {
	if !a.autoStartKnown {
		a.autoStart = isAutoStartEnabled()
		a.autoStartKnown = true
	}
	return a.autoStart
}

func (a *App) Logs() []LogEntry {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]LogEntry, len(a.logs))
	copy(out, a.logs)
	return out
}

func (a *App) ClearLogs() {
	a.mu.Lock()
	a.logs = []LogEntry{}
	a.mu.Unlock()
}

// ---------- mutations ----------

func (a *App) SetPaused(paused bool) error {
	return a.mutate(func(cfg *Config) error {
		cfg.Paused = paused
		return nil
	})
}

func (a *App) UpdateSettings(in SettingsInput) error {
	if in.Autostart != nil {
		if err := setAutoStart(*in.Autostart); err != nil {
			return err
		}
		a.mu.Lock()
		a.autoStart = *in.Autostart
		a.autoStartKnown = true
		a.mu.Unlock()
	}
	if in.Silent != nil {
		return a.mutate(func(cfg *Config) error {
			cfg.Silent = *in.Silent
			return nil
		})
	}
	return nil
}

// ---------- triggering ----------

// Trigger executes a hotkey's action and records the outcome.
func (a *App) Trigger(id string, manual bool) {
	a.mu.Lock()
	var hk *Hotkey
	for i := range a.cfg.Hotkeys {
		if a.cfg.Hotkeys[i].ID == id {
			h := a.cfg.Hotkeys[i]
			hk = &h
			break
		}
	}
	silent := a.cfg.Silent
	a.mu.Unlock()
	if hk == nil {
		return
	}
	err := executeAction(hk.Action)
	entry := LogEntry{
		Time:   time.Now().Format(time.RFC3339),
		Hotkey: hk.ID,
		Name:   hk.Name,
		Combo:  hk.Combo,
		OK:     err == nil,
		Manual: manual,
		Source: "hotkey",
	}
	if err != nil {
		entry.Error = err.Error()
		log.Printf("trigger %q (%s) failed: %v", hk.Name, hk.Combo, err)
	} else {
		log.Printf("trigger %q (%s) ok", hk.Name, hk.Combo)
	}
	a.mu.Lock()
	a.logs = append([]LogEntry{entry}, a.logs...)
	if len(a.logs) > maxLogs {
		a.logs = a.logs[:maxLogs]
	}
	a.mu.Unlock()

	if a.tray != nil && !silent && !manual {
		title := hk.Name
		text := hk.Combo + " · 已执行"
		if err != nil {
			text = hk.Combo + " · " + err.Error()
		}
		a.tray.Notify(title, text)
	}
}

// TestHotkey runs a hotkey right now (ignoring pause) and reports the result.
func (a *App) TestHotkey(id string) (LogEntry, error) {
	a.mu.Lock()
	var hk *Hotkey
	for i := range a.cfg.Hotkeys {
		if a.cfg.Hotkeys[i].ID == id {
			h := a.cfg.Hotkeys[i]
			hk = &h
			break
		}
	}
	a.mu.Unlock()
	if hk == nil {
		return LogEntry{}, errNotFound
	}
	a.Trigger(id, true)
	logs := a.Logs()
	if len(logs) == 0 {
		return LogEntry{}, errors.New("执行结果未知")
	}
	return logs[0], nil
}
