package main

import (
	"encoding/json"
	"net/http"
	"time"
)

// ---------- settings / export / import / window / quit ----------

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
