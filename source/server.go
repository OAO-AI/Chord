package main

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"strings"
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
	for _, name := range []string{"api.js", "hotkeys.js", "rules.js", "observe.js", "app.js"} {
		mux.Handle("GET /"+name, noCache(static.ServeHTTP))
	}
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
