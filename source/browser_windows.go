//go:build windows

package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"
)

func findEdge() string {
	candidates := []string{}
	if v := os.Getenv("ProgramFiles(x86)"); v != "" {
		candidates = append(candidates, filepath.Join(v, "Microsoft", "Edge", "Application", "msedge.exe"))
	}
	if v := os.Getenv("ProgramFiles"); v != "" {
		candidates = append(candidates, filepath.Join(v, "Microsoft", "Edge", "Application", "msedge.exe"))
	}
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		candidates = append(candidates, filepath.Join(v, "Microsoft", "Edge", "Application", "msedge.exe"))
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// openAppWindow shows Chord in Edge's chromeless app mode using an isolated
// profile stored inside Chord's own data directory. No Electron runtime.
// It returns the launched process id (0 when launching failed).
func openAppWindow(url, profileDir string) int {
	if edge := findEdge(); edge != "" {
		_ = os.MkdirAll(profileDir, 0o755)
		cmd := exec.Command(edge,
			"--app="+url,
			"--user-data-dir="+profileDir,
			"--no-first-run",
			"--no-default-browser-check",
			"--disable-sync",
			"--disable-background-mode",
			"--no-service-autorun",
			"--disable-component-update",
			"--disable-background-networking",
			"--disable-domain-reliability",
			"--no-pings",
			"--disable-client-side-phishing-detection",
			"--disable-extensions",
			"--disk-cache-size=20971520",
			"--media-cache-size=10485760",
			"--disable-features=msEdgeFirstRunExperience,msEdgeSidebarV2,OptimizationHints",
			"--window-size=1320,860",
		)
		if err := cmd.Start(); err == nil {
			pid := cmd.Process.Pid
			go func() { _ = cmd.Wait() }()
			return pid
		}
	}
	// Fallback: default browser (normal tab).
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	if err := cmd.Start(); err == nil {
		pid := cmd.Process.Pid
		go func() { _ = cmd.Wait() }()
		return pid
	}
	return 0
}

var chordTokenPattern = regexp.MustCompile(`name="chord-token" content="([^"]+)"`)

// requestShowWindow asks the already-running Chord instance to focus its UI
// window (or open one if the user closed it). Using the running instance keeps
// repeated exe launches from creating several windows.
func requestShowWindow(port int) bool {
	if port <= 0 {
		return false
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	client := &http.Client{
		Timeout:   2 * time.Second,
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
	}
	resp, err := client.Get(base + "/")
	if err != nil {
		return false
	}
	page, _ := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return false
	}
	m := chordTokenPattern.FindSubmatch(page)
	if len(m) < 2 {
		return false
	}
	req, err := http.NewRequest(http.MethodPost, base+"/api/window/show", nil)
	if err != nil {
		return false
	}
	req.Header.Set("X-Chord-Token", string(m[1]))
	resp2, err := client.Do(req)
	if err != nil {
		return false
	}
	resp2.Body.Close()
	return resp2.StatusCode == 200
}
