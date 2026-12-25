package main

import (
	"errors"
	"log"
	"net/http"
)

// ---------- app rules & observation ----------

func (a *App) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	var in RuleInput
	if !decodeBody(w, r, &in) {
		return
	}
	v, err := a.CreateRule(in)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	log.Printf("rule created: %s %s (%s) mode=%s apps=%v", v.ID, v.Name, v.Combo, v.Mode, v.Apps)
	writeJSON(w, 201, v)
}

func (a *App) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	var in RuleInput
	if !decodeBody(w, r, &in) {
		return
	}
	v, err := a.UpdateRule(r.PathValue("id"), in)
	if err != nil {
		if errors.Is(err, errNotFound) {
			writeErr(w, 404, err)
			return
		}
		writeErr(w, 400, err)
		return
	}
	log.Printf("rule updated: %s %s (%s) mode=%s apps=%v", v.ID, v.Name, v.Combo, v.Mode, v.Apps)
	writeJSON(w, 200, v)
}

func (a *App) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	if err := a.DeleteRule(r.PathValue("id")); err != nil {
		if errors.Is(err, errNotFound) {
			writeErr(w, 404, err)
			return
		}
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *App) handleToggleRule(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	v, err := a.SetRuleEnabled(r.PathValue("id"), in.Enabled)
	if err != nil {
		if errors.Is(err, errNotFound) {
			writeErr(w, 404, err)
			return
		}
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, v)
}

func (a *App) handleTestRule(w http.ResponseWriter, r *http.Request) {
	entry, err := a.TestRule(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, errNotFound) {
			writeErr(w, 404, err)
			return
		}
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": entry.OK, "error": entry.Error, "entry": entry})
}

func (a *App) handleObserveToggle(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if err := a.SetObserve(in.Enabled); err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, a.Snapshot())
}

func (a *App) handleObserve(w http.ResponseWriter, r *http.Request) {
	entries, recent, total := a.ObservedData()
	writeJSON(w, 200, map[string]any{"entries": entries, "recent": recent, "total": total})
}

func (a *App) handleObserveClear(w http.ResponseWriter, r *http.Request) {
	a.ClearObserved()
	writeJSON(w, 200, map[string]any{"ok": true})
}
