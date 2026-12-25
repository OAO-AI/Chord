package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ---------- portable config export / import ----------

// exportFile is the JSON document produced by GET /api/export and accepted by
// POST /api/import.
type exportFile struct {
	App        string    `json:"app"`
	Version    string    `json:"version"`
	ExportedAt string    `json:"exported_at,omitempty"`
	Silent     bool      `json:"silent"`
	Observe    *bool     `json:"observe,omitempty"`
	Hotkeys    []Hotkey  `json:"hotkeys"`
	AppRules   []AppRule `json:"app_rules"`
}

func (a *App) Export() exportFile {
	a.mu.Lock()
	defer a.mu.Unlock()
	hs := make([]Hotkey, len(a.cfg.Hotkeys))
	copy(hs, a.cfg.Hotkeys)
	rs := make([]AppRule, len(a.cfg.AppRules))
	copy(rs, a.cfg.AppRules)
	observe := a.cfg.Observe
	return exportFile{
		App:        "chord",
		Version:    appVersion,
		ExportedAt: time.Now().Format(time.RFC3339),
		Silent:     a.cfg.Silent,
		Observe:    &observe,
		Hotkeys:    hs,
		AppRules:   rs,
	}
}

// Import validates the whole document first, then replaces the current list.
func (a *App) Import(raw []byte) (int, error) {
	var doc exportFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		return 0, errors.New("不是有效的配置文件（JSON 解析失败）")
	}
	if doc.Hotkeys == nil {
		return 0, errors.New("配置文件中没有 hotkeys 列表")
	}
	clean := make([]Hotkey, 0, len(doc.Hotkeys))
	for i, h := range doc.Hotkeys {
		h.ID = newHotkeyID()
		if h.CreatedAt == "" {
			h.CreatedAt = time.Now().Format(time.RFC3339)
		}
		if err := validateHotkey(&h, clean); err != nil {
			return 0, fmt.Errorf("第 %d 条快捷键无效：%v", i+1, err)
		}
		clean = append(clean, h)
	}
	// app_rules is optional so v1.0 export files still import cleanly; when it
	// is present (even as []) it replaces the current rules.
	var cleanRules []AppRule
	if doc.AppRules != nil {
		cleanRules = make([]AppRule, 0, len(doc.AppRules))
		for i, r := range doc.AppRules {
			r.ID = newRuleID()
			if r.CreatedAt == "" {
				r.CreatedAt = time.Now().Format(time.RFC3339)
			}
			if err := validateAppRule(&r, cleanRules); err != nil {
				return 0, fmt.Errorf("第 %d 条应用规则无效：%v", i+1, err)
			}
			cleanRules = append(cleanRules, r)
		}
	}
	err := a.mutate(func(cfg *Config) error {
		cfg.Hotkeys = clean
		cfg.Silent = doc.Silent
		if doc.Observe != nil {
			cfg.Observe = *doc.Observe
		}
		if cleanRules != nil {
			cfg.AppRules = cleanRules
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(clean), nil
}
