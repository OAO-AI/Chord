package main

import (
	"log"
	"strings"
	"time"
)

// ---------- app rule CRUD ----------

func ruleView(r AppRule) AppRuleView {
	cp := r
	cp.Apps = append([]string{}, r.Apps...)
	return AppRuleView{AppRule: cp, Summary: describeRule(r)}
}

func (a *App) ruleViewOf(id string) (AppRuleView, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, r := range a.cfg.AppRules {
		if r.ID == id {
			return ruleView(r), true
		}
	}
	return AppRuleView{}, false
}

// CreateRule validates and stores a new per-app shortcut rule.
func (a *App) CreateRule(in RuleInput) (AppRuleView, error) {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	r := AppRule{
		ID:        newRuleID(),
		Name:      in.Name,
		Apps:      in.Apps,
		Combo:     in.Combo,
		Mode:      in.Mode,
		Enabled:   enabled,
		Action:    in.Action,
		CreatedAt: time.Now().Format(time.RFC3339),
	}
	err := a.mutate(func(cfg *Config) error {
		if err := validateAppRule(&r, cfg.AppRules); err != nil {
			return err
		}
		cfg.AppRules = append(cfg.AppRules, r)
		return nil
	})
	if err != nil {
		return AppRuleView{}, err
	}
	v, _ := a.ruleViewOf(r.ID)
	return v, nil
}

// UpdateRule modifies an existing rule in place.
func (a *App) UpdateRule(id string, in RuleInput) (AppRuleView, error) {
	err := a.mutate(func(cfg *Config) error {
		idx := cfg.ruleIndexOf(id)
		if idx < 0 {
			return errNotFound
		}
		cand := cfg.AppRules[idx]
		cand.Name = in.Name
		cand.Apps = in.Apps
		cand.Combo = in.Combo
		cand.Mode = in.Mode
		cand.Action = in.Action
		if in.Enabled != nil {
			cand.Enabled = *in.Enabled
		}
		others := make([]AppRule, 0, len(cfg.AppRules)-1)
		for i, o := range cfg.AppRules {
			if i != idx {
				others = append(others, o)
			}
		}
		if err := validateAppRule(&cand, others); err != nil {
			return err
		}
		cfg.AppRules[idx] = cand
		return nil
	})
	if err != nil {
		return AppRuleView{}, err
	}
	v, _ := a.ruleViewOf(id)
	return v, nil
}

func (a *App) DeleteRule(id string) error {
	return a.mutate(func(cfg *Config) error {
		idx := cfg.ruleIndexOf(id)
		if idx < 0 {
			return errNotFound
		}
		cfg.AppRules = append(cfg.AppRules[:idx], cfg.AppRules[idx+1:]...)
		return nil
	})
}

func (a *App) SetRuleEnabled(id string, enabled bool) (AppRuleView, error) {
	err := a.mutate(func(cfg *Config) error {
		idx := cfg.ruleIndexOf(id)
		if idx < 0 {
			return errNotFound
		}
		cfg.AppRules[idx].Enabled = enabled
		return nil
	})
	if err != nil {
		return AppRuleView{}, err
	}
	v, _ := a.ruleViewOf(id)
	return v, nil
}

// TestRule runs a rule's replacement action right now (ignoring pause).
func (a *App) TestRule(id string) (LogEntry, error) {
	a.mu.Lock()
	var found *AppRule
	for i := range a.cfg.AppRules {
		if a.cfg.AppRules[i].ID == id {
			r := a.cfg.AppRules[i]
			r.Apps = append([]string{}, r.Apps...)
			found = &r
			break
		}
	}
	a.mu.Unlock()
	if found == nil {
		return LogEntry{}, errNotFound
	}
	return a.executeRule(*found, "（手动试运行）", true), nil
}

// ---------- rule execution ----------

// onRuleFire is invoked by the keyboard hook (on its own goroutine) whenever a
// rule swallows a key combination in a matching application.
func (a *App) onRuleFire(rule *compiledRule, app, title string) {
	r := AppRule{ID: rule.ID, Name: rule.Name, Combo: rule.Combo, Mode: rule.Mode, Action: rule.Action}
	if app == "" {
		app = "(unknown)"
	}
	a.executeRule(r, app, false)
}

func (a *App) executeRule(r AppRule, app string, manual bool) LogEntry {
	entry := LogEntry{
		Time:   time.Now().Format(time.RFC3339),
		Hotkey: r.ID,
		Name:   r.Name,
		Combo:  r.Combo,
		OK:     true,
		Manual: manual,
		Source: "rule",
		App:    app,
	}
	verb := "屏蔽"
	if r.Mode == "action" {
		verb = "替代"
		if err := executeAction(r.Action); err != nil {
			entry.OK = false
			entry.Error = err.Error()
		}
	}
	if entry.OK {
		log.Printf("rule %q (%s) %s in %s ok", r.Name, r.Combo, verb, app)
	} else {
		log.Printf("rule %q (%s) in %s failed: %s", r.Name, r.Combo, app, entry.Error)
	}

	a.mu.Lock()
	a.logs = append([]LogEntry{entry}, a.logs...)
	if len(a.logs) > maxLogs {
		a.logs = a.logs[:maxLogs]
	}
	silent := a.cfg.Silent
	a.mu.Unlock()

	if a.tray != nil && !silent && !manual {
		title := r.Name + " · " + app
		text := r.Combo + " · 已" + verb
		if !entry.OK {
			text = r.Combo + " · " + entry.Error
		}
		a.tray.Notify(title, text)
	}
	return entry
}

// ---------- observation switches & data ----------

func (a *App) SetObserve(enabled bool) error {
	log.Printf("observe set: %v", enabled)
	return a.mutate(func(cfg *Config) error {
		cfg.Observe = enabled
		return nil
	})
}

// ObservedData returns the aggregated observed shortcuts and the recent feed.
func (a *App) ObservedData() ([]ObservedEntry, []RecentEvent, int) {
	if a.obs == nil {
		return []ObservedEntry{}, []RecentEvent{}, 0
	}
	return a.obs.Snapshot()
}

func (a *App) ClearObserved() {
	if a.obs != nil {
		a.obs.Clear()
	}
}

// ruleSummaryLabel is a helper for tray/log copy.
func ruleAppsLabel(apps []string) string {
	if len(apps) == 1 && apps[0] == "*" {
		return "所有应用"
	}
	return strings.Join(apps, ", ")
}
