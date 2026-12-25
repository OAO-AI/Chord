package main

import (
	"fmt"
	"time"
)

// ---------- hotkey mutations & probing ----------

func (a *App) CreateHotkey(in HotkeyInput) (HotkeyView, error) {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	h := Hotkey{
		ID:        newHotkeyID(),
		Name:      in.Name,
		Combo:     in.Combo,
		Enabled:   enabled,
		Action:    in.Action,
		CreatedAt: time.Now().Format(time.RFC3339),
	}
	err := a.mutate(func(cfg *Config) error {
		if err := validateHotkey(&h, cfg.Hotkeys); err != nil {
			return err
		}
		cfg.Hotkeys = append(cfg.Hotkeys, h)
		return nil
	})
	if err != nil {
		return HotkeyView{}, err
	}
	v, _ := a.viewOf(h.ID)
	return v, nil
}

func (a *App) UpdateHotkey(id string, in HotkeyInput) (HotkeyView, error) {
	err := a.mutate(func(cfg *Config) error {
		idx := cfg.indexOf(id)
		if idx < 0 {
			return errNotFound
		}
		cur := cfg.Hotkeys[idx]
		cand := cur
		cand.Name = in.Name
		cand.Combo = in.Combo
		cand.Action = in.Action
		if in.Enabled != nil {
			cand.Enabled = *in.Enabled
		}
		others := make([]Hotkey, 0, len(cfg.Hotkeys)-1)
		for i, o := range cfg.Hotkeys {
			if i != idx {
				others = append(others, o)
			}
		}
		if err := validateHotkey(&cand, others); err != nil {
			return err
		}
		cfg.Hotkeys[idx] = cand
		return nil
	})
	if err != nil {
		return HotkeyView{}, err
	}
	v, _ := a.viewOf(id)
	return v, nil
}

func (a *App) DeleteHotkey(id string) error {
	return a.mutate(func(cfg *Config) error {
		idx := cfg.indexOf(id)
		if idx < 0 {
			return errNotFound
		}
		cfg.Hotkeys = append(cfg.Hotkeys[:idx], cfg.Hotkeys[idx+1:]...)
		return nil
	})
}

func (a *App) SetEnabled(id string, enabled bool) (HotkeyView, error) {
	err := a.mutate(func(cfg *Config) error {
		idx := cfg.indexOf(id)
		if idx < 0 {
			return errNotFound
		}
		cfg.Hotkeys[idx].Enabled = enabled
		return nil
	})
	if err != nil {
		return HotkeyView{}, err
	}
	v, _ := a.viewOf(id)
	return v, nil
}

// Probe reports whether a combination is free: first against Chord's own
// list, then against the operating system.
func (a *App) Probe(rawCombo, excludeID string) ProbeResult {
	c, err := ParseCombo(rawCombo)
	if err != nil {
		return ProbeResult{OK: false, Reason: "invalid", Message: err.Error()}
	}
	a.mu.Lock()
	for _, h := range a.cfg.Hotkeys {
		if h.ID == excludeID {
			continue
		}
		oc, perr := ParseCombo(h.Combo)
		if perr == nil && oc.Mods == c.Mods && oc.VK == c.VK {
			a.mu.Unlock()
			return ProbeResult{OK: false, Reason: "internal", Message: fmt.Sprintf("与「%s」使用了相同的组合", h.Name)}
		}
	}
	a.mu.Unlock()
	if a.hm == nil {
		return ProbeResult{OK: true}
	}
	free, code := a.hm.Probe(c.Mods, c.VK)
	if free {
		if a.obs != nil {
			if app, n, global, ok := a.obs.NoticeFor(c.String()); ok {
				switch {
				case global && app != "":
					return ProbeResult{OK: true, Notice: fmt.Sprintf("组合可用，但近期作为全局热键被 %s 响应了 %d 次，可能已被该应用占用；如需接管它，请到「应用监听」里建一条规则。", app, n)}
				case global:
					return ProbeResult{OK: true, Notice: fmt.Sprintf("组合可用，但近期被其他应用作为全局热键使用过 %d 次（未能识别响应应用）。", n)}
				case app != "":
					return ProbeResult{OK: true, Notice: fmt.Sprintf("组合可用，但近期在 %s 中按下过 %d 次，可能已被该应用内部使用。仍可使用；若需接管它，请到「应用监听」里建一条规则。", app, n)}
				}
			}
		}
		return ProbeResult{OK: true}
	}
	if code == errHotkeyAlreadyRegistered {
		return ProbeResult{OK: false, Reason: "occupied", Message: "该组合已被其他程序或系统占用"}
	}
	return ProbeResult{OK: false, Reason: "error", Message: fmt.Sprintf("系统无法注册该组合（错误码 %d）", code)}
}
