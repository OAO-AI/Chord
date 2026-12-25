package main

import (
	"errors"
	"log"
	"net/http"
)

// ---------- hotkey / probe / master handlers ----------

func (a *App) handleCreate(w http.ResponseWriter, r *http.Request) {
	var in HotkeyInput
	if !decodeBody(w, r, &in) {
		return
	}
	v, err := a.CreateHotkey(in)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	log.Printf("hotkey created: %s %s (%s)", v.ID, v.Name, v.Combo)
	writeJSON(w, 201, v)
}

func (a *App) handleUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in HotkeyInput
	if !decodeBody(w, r, &in) {
		return
	}
	v, err := a.UpdateHotkey(id, in)
	if err != nil {
		if errors.Is(err, errNotFound) {
			writeErr(w, 404, err)
			return
		}
		writeErr(w, 400, err)
		return
	}
	log.Printf("hotkey updated: %s %s (%s)", v.ID, v.Name, v.Combo)
	writeJSON(w, 200, v)
}

func (a *App) handleDelete(w http.ResponseWriter, r *http.Request) {
	if err := a.DeleteHotkey(r.PathValue("id")); err != nil {
		if errors.Is(err, errNotFound) {
			writeErr(w, 404, err)
			return
		}
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *App) handleToggle(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	v, err := a.SetEnabled(r.PathValue("id"), in.Enabled)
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

func (a *App) handleTest(w http.ResponseWriter, r *http.Request) {
	entry, err := a.TestHotkey(r.PathValue("id"))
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

func (a *App) handleProbe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Combo     string `json:"combo"`
		ExcludeID string `json:"exclude_id"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	writeJSON(w, 200, a.Probe(in.Combo, in.ExcludeID))
}

func (a *App) handleMaster(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Paused bool `json:"paused"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if err := a.SetPaused(in.Paused); err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, a.Snapshot())
}
