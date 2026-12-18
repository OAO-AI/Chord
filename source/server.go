package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"
)

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()

	// Static UI (no secrets; the API below is token-protected).
	static := http.StripPrefix("/", http.FileServer(http.FS(webSubFS())))
	noCache := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			h(w, r)
		}
	}
	mux.HandleFunc("GET /{$}", noCache(a.handleIndex))
	mux.HandleFunc("GET /index.html", noCache(a.handleIndex))
	mux.Handle("GET /styles.css", noCache(static.ServeHTTP))
	mux.Handle("GET /app.js", noCache(static.ServeHTTP))
	mux.Handle("GET /favicon.svg", noCache(static.ServeHTTP))
	mux.Handle("GET /favicon.ico", noCache(static.ServeHTTP))
	for _, name := range []string{"favicon-16.png", "favicon-20.png", "favicon-24.png", "favicon-32.png", "favicon-48.png", "favicon-64.png", "favicon-256.png"} {
		mux.Handle("GET /"+name, noCache(static.ServeHTTP))
	}

	// API
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"app": "chord", "version": appVersion})
	})
	h := a.authed
	mux.HandleFunc("GET /api/state", h(a.handleState))
	mux.HandleFunc("GET /api/logs", h(a.handleLogs))
	mux.HandleFunc("DELETE /api/logs", h(a.handleClearLogs))
	mux.HandleFunc("POST /api/hotkeys", h(a.handleCreate))
	mux.HandleFunc("PUT /api/hotkeys/{id}", h(a.handleUpdate))
	mux.HandleFunc("DELETE /api/hotkeys/{id}", h(a.handleDelete))
	mux.HandleFunc("POST /api/hotkeys/{id}/toggle", h(a.handleToggle))
	mux.HandleFunc("POST /api/hotkeys/{id}/test", h(a.handleTest))
	mux.HandleFunc("POST /api/rules", h(a.handleCreateRule))
	mux.HandleFunc("PUT /api/rules/{id}", h(a.handleUpdateRule))
	mux.HandleFunc("DELETE /api/rules/{id}", h(a.handleDeleteRule))
	mux.HandleFunc("POST /api/rules/{id}/toggle", h(a.handleToggleRule))
	mux.HandleFunc("POST /api/rules/{id}/test", h(a.handleTestRule))
	mux.HandleFunc("POST /api/observe/toggle", h(a.handleObserveToggle))
	mux.HandleFunc("GET /api/observe", h(a.handleObserve))
	mux.HandleFunc("DELETE /api/observe", h(a.handleObserveClear))
	mux.HandleFunc("POST /api/probe", h(a.handleProbe))
	mux.HandleFunc("POST /api/master", h(a.handleMaster))
	mux.HandleFunc("POST /api/settings", h(a.handleSettings))
	mux.HandleFunc("GET /api/export", h(a.handleExport))
	mux.HandleFunc("POST /api/import", h(a.handleImport))
	mux.HandleFunc("POST /api/pick-file", h(a.handlePickFile))
	mux.HandleFunc("POST /api/open-data-dir", h(a.handleOpenDataDir))
	mux.HandleFunc("POST /api/window/show", h(a.handleShowWindow))
	mux.HandleFunc("POST /api/quit", h(a.handleQuit))

	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	page, err := fs.ReadFile(webSubFS(), "index.html")
	if err != nil {
		http.Error(w, "index missing", 500)
		return
	}
	out := strings.Replace(string(page), "__CHORD_TOKEN__", a.token, 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, out)
}

func (a *App) authed(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-Chord-Token")
		if len(got) == 0 || subtle.ConstantTimeCompare([]byte(got), []byte(a.token)) != 1 {
			writeJSON(w, 401, map[string]string{"error": "未授权的请求"})
			return
		}
		fn(w, r)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	body := http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(body)
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, 400, map[string]string{"error": "请求格式无效"})
		return false
	}
	return true
}

func (a *App) handleShowWindow(w http.ResponseWriter, r *http.Request) {
	go a.OpenWindow()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, a.Snapshot())
}

func (a *App) handleLogs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"entries": a.Logs()})
}

func (a *App) handleClearLogs(w http.ResponseWriter, r *http.Request) {
	a.ClearLogs()
	writeJSON(w, 200, map[string]any{"ok": true})
}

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

func (a *App) handleSettings(w http.ResponseWriter, r *http.Request) {
	var in SettingsInput
	if !decodeBody(w, r, &in) {
		return
	}
	if err := a.UpdateSettings(in); err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, a.Snapshot())
}

func (a *App) handleExport(w http.ResponseWriter, r *http.Request) {
	data, err := json.MarshalIndent(a.Export(), "", "  ")
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="chord-hotkeys.json"`)
	_, _ = w.Write(append(data, '\n'))
}

func (a *App) handleImport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Config json.RawMessage `json:"config"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if len(in.Config) == 0 {
		writeJSON(w, 400, map[string]string{"error": "缺少配置内容"})
		return
	}
	n, err := a.Import(in.Config)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	snap := a.Snapshot()
	writeJSON(w, 200, map[string]any{"imported": n, "state": snap})
}

func (a *App) handlePickFile(w http.ResponseWriter, r *http.Request) {
	path := pickFile("选择要打开的程序")
	writeJSON(w, 200, map[string]string{"path": path})
}

func (a *App) handleOpenDataDir(w http.ResponseWriter, r *http.Request) {
	if err := shellOpen(a.dataDir, ""); err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *App) handleQuit(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true})
	go func() {
		time.Sleep(180 * time.Millisecond)
		a.Quit()
	}()
}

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
