package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const configVersion = 1

// Action describes what happens when a hotkey fires.
type Action struct {
	Type   string `json:"type"`             // app | folder | url | text | media
	Path   string `json:"path,omitempty"`   // app / folder / url target
	Args   string `json:"args,omitempty"`   // app command-line arguments
	Toggle bool   `json:"toggle,omitempty"` // app: focus an existing window instead of launching again
	Text   string `json:"text,omitempty"`   // text to type
	Key    string `json:"key,omitempty"`    // media key id
}

// Hotkey is one user-defined entry in config.json.
type Hotkey struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Combo     string `json:"combo"`
	Enabled   bool   `json:"enabled"`
	Action    Action `json:"action"`
	CreatedAt string `json:"created_at"`
}

// AppRule intercepts a combination while a given application is in the
// foreground. Mode "block" swallows the key; mode "action" swallows it and
// runs the Action instead.
type AppRule struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Apps      []string `json:"apps"` // process names such as "code.exe", or "*"
	Combo     string   `json:"combo"`
	Mode      string   `json:"mode"` // block | action
	Enabled   bool     `json:"enabled"`
	Action    Action   `json:"action,omitempty"`
	CreatedAt string   `json:"created_at"`
}

// Config is the on-disk Chord-data/config.json.
type Config struct {
	Version  int       `json:"version"`
	Paused   bool      `json:"paused"`
	Silent   bool      `json:"silent"`
	Observe  bool      `json:"observe"`
	Hotkeys  []Hotkey  `json:"hotkeys"`
	AppRules []AppRule `json:"app_rules"`
}

// mediaKeys lists the supported media/system keys and their Chinese labels.
var mediaKeys = map[string]string{
	"playpause": "播放 / 暂停",
	"next":      "下一首",
	"prev":      "上一首",
	"stop":      "停止",
	"mute":      "静音",
	"volup":     "音量 +",
	"voldown":   "音量 −",
}

var actionTypes = map[string]bool{
	"app": true, "folder": true, "url": true, "text": true, "media": true,
}

func defaultConfig() Config {
	return Config{Version: configVersion}
}

func loadConfig(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			cfg := defaultConfig()
			return cfg, saveConfig(path, cfg)
		}
		return Config{}, err
	}
	cfg := defaultConfig()
	if err := json.Unmarshal(raw, &cfg); err != nil {
		// Keep the broken file for inspection instead of silently overwriting it.
		backup := path + ".broken-" + time.Now().Format("20060102-150405")
		_ = os.WriteFile(backup, raw, 0o600)
		cfg = defaultConfig()
		if werr := saveConfig(path, cfg); werr != nil {
			return cfg, werr
		}
		return cfg, nil
	}
	if cfg.Hotkeys == nil {
		cfg.Hotkeys = []Hotkey{}
	}
	// Repair lightly damaged entries so one bad line never blocks startup.
	seenID := map[string]bool{}
	seenCombo := map[string]bool{}
	clean := cfg.Hotkeys[:0]
	for _, h := range cfg.Hotkeys {
		if h.ID == "" || seenID[h.ID] {
			h.ID = newHotkeyID()
		}
		if _, err := ParseCombo(h.Combo); err != nil {
			continue
		}
		act, err := normalizeAction(h.Action)
		if err != nil {
			continue
		}
		name, err := normalizeName(h.Name)
		if err != nil {
			continue
		}
		c, _ := ParseCombo(h.Combo)
		key := strings.ToLower(c.String())
		if seenCombo[key] {
			continue
		}
		seenID[h.ID] = true
		seenCombo[key] = true
		h.Name = name
		h.Combo = c.String()
		h.Action = act
		if h.CreatedAt == "" {
			h.CreatedAt = time.Now().Format(time.RFC3339)
		}
		clean = append(clean, h)
	}
	cfg.Hotkeys = clean
	if cfg.AppRules == nil {
		cfg.AppRules = []AppRule{}
	}
	seenRuleID := map[string]bool{}
	cleanRules := cfg.AppRules[:0]
	for _, r := range cfg.AppRules {
		if r.ID == "" || seenRuleID[r.ID] {
			r.ID = newRuleID()
		}
		if r.CreatedAt == "" {
			r.CreatedAt = time.Now().Format(time.RFC3339)
		}
		if err := validateAppRule(&r, cleanRules); err != nil {
			continue
		}
		seenRuleID[r.ID] = true
		cleanRules = append(cleanRules, r)
	}
	cfg.AppRules = cleanRules
	cfg.Version = configVersion
	return cfg, nil
}

func saveConfig(path string, cfg Config) error {
	if cfg.Hotkeys == nil {
		cfg.Hotkeys = []Hotkey{}
	}
	if cfg.AppRules == nil {
		cfg.AppRules = []AppRule{}
	}
	cfg.Version = configVersion
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func newHotkeyID() string {
	b := make([]byte, 5)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("hk_%d", time.Now().UnixNano())
	}
	return "hk_" + hex.EncodeToString(b)
}

func newRuleID() string {
	b := make([]byte, 5)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("rl_%d", time.Now().UnixNano())
	}
	return "rl_" + hex.EncodeToString(b)
}

func (c *Config) ruleIndexOf(id string) int {
	for i := range c.AppRules {
		if c.AppRules[i].ID == id {
			return i
		}
	}
	return -1
}

// normalizeApps turns loose user input ("Code.exe", "idea64") into canonical
// lowercase process names with an ".exe" suffix. "*" means every application.
func normalizeApps(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, errors.New("请填写作用应用，例如 code.exe，或用 * 表示所有应用")
	}
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		s := strings.ToLower(strings.TrimSpace(item))
		s = strings.Trim(s, `"'`)
		if s == "" {
			continue
		}
		if s == "*" || s == "all" || s == "全部" {
			if !seen["*"] {
				seen["*"] = true
				out = append(out, "*")
			}
			continue
		}
		s = strings.ReplaceAll(s, "/", `\`)
		if i := strings.LastIndex(s, `\`); i >= 0 {
			s = s[i+1:]
		}
		s = strings.TrimSpace(s)
		if strings.HasSuffix(s, `.exe`) {
			s = strings.TrimSuffix(s, ".exe")
		}
		if s == "" {
			return nil, fmt.Errorf("应用名「%s」无效，请填写进程名，例如 chrome.exe", item)
		}
		if utf8.RuneCountInString(s) > 60 {
			return nil, fmt.Errorf("应用名「%s」过长", item)
		}
		for _, r := range s {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && r != '_' && r != '-' && r != '+' && r != ' ' {
				return nil, fmt.Errorf("应用名「%s」无效，请填写进程名，例如 chrome.exe，或用 * 表示所有应用", item)
			}
		}
		name := s + ".exe"
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("请填写作用应用，例如 code.exe，或用 * 表示所有应用")
	}
	if len(out) > 12 {
		return nil, errors.New("一条规则最多指定 12 个应用")
	}
	return out, nil
}

// appsOverlap reports whether two canonical app lists can match the same process.
func appsOverlap(a, b []string) bool {
	for _, x := range a {
		if x == "*" {
			return true
		}
		for _, y := range b {
			if y == "*" || strings.EqualFold(x, y) {
				return true
			}
		}
	}
	return false
}

// validateAppRule checks a candidate against the other rules and writes the
// normalized values back into r.
func validateAppRule(r *AppRule, others []AppRule) error {
	name, err := normalizeName(r.Name)
	if err != nil {
		return err
	}
	apps, err := normalizeApps(r.Apps)
	if err != nil {
		return err
	}
	c, err := ParseCombo(r.Combo)
	if err != nil {
		return err
	}
	mode := strings.ToLower(strings.TrimSpace(r.Mode))
	if mode != "block" && mode != "action" {
		return errors.New("请选择规则行为：屏蔽按键，或替代为其他动作")
	}
	act := Action{}
	if mode == "action" {
		act, err = normalizeAction(r.Action)
		if err != nil {
			return err
		}
	}
	for _, o := range others {
		oc, perr := ParseCombo(o.Combo)
		if perr != nil {
			continue
		}
		if oc.Mods == c.Mods && oc.VK == c.VK && appsOverlap(apps, o.Apps) {
			return fmt.Errorf("与规则「%s」对同一应用使用了相同的快捷键组合（%s）", o.Name, c.String())
		}
	}
	r.Name = name
	r.Apps = apps
	r.Combo = c.String()
	r.Mode = mode
	r.Action = act
	return nil
}

// describeRule returns a short human-readable summary for the UI.
func describeRule(r AppRule) string {
	if r.Mode == "block" {
		return "屏蔽按键，不让应用收到"
	}
	return "替代为 · " + describeAction(r.Action)
}

func (c *Config) indexOf(id string) int {
	for i := range c.Hotkeys {
		if c.Hotkeys[i].ID == id {
			return i
		}
	}
	return -1
}

func normalizeName(raw string) (string, error) {
	s := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(raw))
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", errors.New("请填写快捷键名称")
	}
	if utf8.RuneCountInString(s) > 40 {
		return "", errors.New("名称不能超过 40 个字")
	}
	return s, nil
}

func normalizeAction(a Action) (Action, error) {
	out := Action{Type: strings.TrimSpace(strings.ToLower(a.Type))}
	if !actionTypes[out.Type] {
		return out, errors.New("请选择动作类型")
	}
	switch out.Type {
	case "app":
		out.Path = strings.TrimSpace(a.Path)
		if out.Path == "" {
			return out, errors.New("请填写要打开的程序路径或名称")
		}
		out.Args = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(a.Args, "\r", " "), "\n", " "))
		out.Toggle = a.Toggle
	case "folder":
		out.Path = strings.TrimSpace(a.Path)
		if out.Path == "" {
			return out, errors.New("请填写文件夹路径")
		}
	case "url":
		u := strings.TrimSpace(a.Path)
		if u == "" {
			return out, errors.New("请填写网址")
		}
		lower := strings.ToLower(u)
		schemeErr := errors.New("仅支持 http、https 或 ms-settings 链接")
		switch {
		case strings.HasPrefix(lower, "ms-settings:"):
			// Windows Settings deep link, used as-is.
		case strings.Contains(u, "://"):
			if scheme := lower[:strings.Index(lower, "://")]; scheme != "http" && scheme != "https" {
				return out, schemeErr
			}
		default:
			// Reject explicit non-web schemes such as javascript: or file:,
			// while still accepting host:port (e.g. localhost:3000).
			if i := strings.Index(u, ":"); i > 0 {
				rest := u[i+1:]
				j := 0
				for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
					j++
				}
				isPort := j > 0 && (j == len(rest) || rest[j] == '/' || rest[j] == '?' || rest[j] == '#')
				if !isPort {
					return out, schemeErr
				}
			}
			u = "https://" + u
		}
		out.Path = u
	case "text":
		if a.Text == "" {
			return out, errors.New("请填写要输入的文字")
		}
		if utf8.RuneCountInString(a.Text) > 2000 {
			return out, errors.New("要输入的文字过长（最多 2000 字）")
		}
		out.Text = a.Text
	case "media":
		k := strings.TrimSpace(strings.ToLower(a.Key))
		if _, ok := mediaKeys[k]; !ok {
			return out, errors.New("请选择媒体按键")
		}
		out.Key = k
	}
	return out, nil
}

// validateHotkey checks a candidate against the rest of the configuration.
// other yields all hotkeys except the candidate itself.
func validateHotkey(h *Hotkey, others []Hotkey) error {
	name, err := normalizeName(h.Name)
	if err != nil {
		return err
	}
	c, err := ParseCombo(h.Combo)
	if err != nil {
		return err
	}
	act, err := normalizeAction(h.Action)
	if err != nil {
		return err
	}
	for _, o := range others {
		oc, perr := ParseCombo(o.Combo)
		if perr == nil && oc.Mods == c.Mods && oc.VK == c.VK {
			return fmt.Errorf("与「%s」使用了相同的快捷键组合（%s）", o.Name, c.String())
		}
	}
	h.Name = name
	h.Combo = c.String()
	h.Action = act
	return nil
}

// describeAction returns a short human-readable summary for the UI.
func describeAction(a Action) string {
	switch a.Type {
	case "app":
		base := filepath.Base(strings.ReplaceAll(a.Path, "/", `\`))
		if a.Toggle {
			return "启动或切换窗口 · " + base
		}
		return "打开程序 · " + base
	case "folder":
		return "打开文件夹 · " + a.Path
	case "url":
		return "打开网址 · " + a.Path
	case "text":
		r := []rune(strings.ReplaceAll(a.Text, "\n", " "))
		s := string(r)
		if len(r) > 24 {
			s = string(r[:24]) + "…"
		}
		return "输入文本 · " + s
	case "media":
		return "媒体按键 · " + mediaKeys[a.Key]
	}
	return "未知动作"
}
