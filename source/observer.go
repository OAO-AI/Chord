//go:build windows

package main

import (
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxObservedEntries   = 400
	maxRecentEvents      = 40
	maxObservedTitleRune = 72
)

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
	mu         sync.Mutex
	entries    map[string]*ObservedEntry
	recent     [maxRecentEvents]RecentEvent // ring buffer, newest at recentHead-1
	recentHead int                          // next write index
	recentLen  int
	total      int
}

func newObserver() *Observer {
	return &Observer{entries: map[string]*ObservedEntry{}}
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
	o.recent[o.recentHead] = re
	o.recentHead = (o.recentHead + 1) % maxRecentEvents
	if o.recentLen < maxRecentEvents {
		o.recentLen++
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
	o.recent = [maxRecentEvents]RecentEvent{}
	o.recentHead = 0
	o.recentLen = 0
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
	recent := make([]RecentEvent, o.recentLen)
	for i := 0; i < o.recentLen; i++ {
		idx := o.recentHead - 1 - i
		if idx < 0 {
			idx += maxRecentEvents
		}
		recent[i] = o.recent[idx]
	}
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
