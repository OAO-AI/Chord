//go:build windows

package main

import (
	"strings"
	"syscall"
	"unsafe"
)

// Shared window helpers used by the keyboard hook, the observer and Chord's
// own single-window management. Keeping one copy of the title match and size
// heuristics here is what keeps "is this Chord's window?" / "is this a real
// responder window?" consistent across all callers.

const dwmwaCloaked = 14

type winRect struct {
	Left, Top, Right, Bottom int32
}

var (
	procGetWindowTextW   = modUser32.NewProc("GetWindowTextW")
	procGetAncestor      = modUser32.NewProc("GetAncestor")
	procGetClassNameW    = modUser32.NewProc("GetClassNameW")
	procGetWindowRect    = modUser32.NewProc("GetWindowRect")
	modDwmapi            = syscall.NewLazyDLL("dwmapi.dll")
	procDwmGetWindowAttr = modDwmapi.NewProc("DwmGetWindowAttribute")
)

// isChordWindowTitle matches the document titles used by Chord's own UI
// ("Chord — 快捷键管理", "Chord — 已暂停", ...).
func isChordWindowTitle(title string) bool {
	t := strings.TrimSpace(title)
	// Only the em dash used by Chord's own page titles counts; File Explorer
	// titles such as "Chord - 文件资源管理器" must not be mistaken for it.
	return t == "Chord" || strings.HasPrefix(t, "Chord — ")
}

// isOwnChordWindow recognises Chord's own Edge app window by its title.
func isOwnChordWindow(exe, title string) bool {
	return strings.EqualFold(exe, "msedge.exe") && isChordWindowTitle(title)
}

func windowClass(hwnd uintptr) string {
	var buf [128]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return strings.ToLower(syscall.UTF16ToString(buf[:n]))
}

func isCloakedWindow(hwnd uintptr) bool {
	var cloaked uint32
	r, _, _ := procDwmGetWindowAttr.Call(hwnd, dwmwaCloaked, uintptr(unsafe.Pointer(&cloaked)), unsafe.Sizeof(cloaked))
	return r == 0 && cloaked != 0
}

func windowTitle(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	var buf [128]uint16
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// windowRectOf returns the window rectangle; ok is false when the call fails.
func windowRectOf(hwnd uintptr) (winRect, bool) {
	var rc winRect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ok == 0 {
		return rc, false
	}
	return rc, true
}

// windowMinSizeOK reports whether hwnd passes a minimum-size heuristic.
// Minimised browser windows keep a placeholder rectangle, so they always pass;
// hidden tray helpers and tiny transient popups are rejected.
func windowMinSizeOK(hwnd uintptr, minW, minH int32) bool {
	return windowMinSizeAreaOK(hwnd, minW, minH, 0)
}

// windowMinSizeAreaOK is windowMinSizeOK with an additional minimum area
// (pass 0 to skip the area check), used to filter out toasts and tooltips.
func windowMinSizeAreaOK(hwnd uintptr, minW, minH int32, minArea int64) bool {
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		return true
	}
	rc, ok := windowRectOf(hwnd)
	if !ok {
		return false
	}
	w := int64(rc.Right - rc.Left)
	h := int64(rc.Bottom - rc.Top)
	if w < int64(minW) || h < int64(minH) {
		return false
	}
	return minArea <= 0 || w*h >= minArea
}
