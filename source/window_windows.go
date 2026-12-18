//go:build windows

package main

import (
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Single-window management: Chord's interface runs in an Edge app window. Tray
// clicks, repeated exe launches and the local API must all focus that one
// window instead of spawning additional Edge app windows.

var (
	chordWinMu       sync.Mutex
	enumChordPID     uint32
	enumChordHwnd    uintptr
	chordWinCallback = syscall.NewCallback(chordWinProc)

	procIsWindow = modUser32.NewProc("IsWindow")

	closeWinMu       sync.Mutex
	closeChordList   []uintptr
	closeWinCallback = syscall.NewCallback(closeChordProc)
)

// isChordWindowTitle matches the document titles used by Chord's own UI
// ("Chord — 快捷键管理", "Chord — 已暂停", ...).
func isChordWindowTitle(title string) bool {
	t := strings.TrimSpace(title)
	// Only the em dash used by Chord's own page titles counts; File Explorer
	// titles such as "Chord - 文件资源管理器" must not be mistaken for it.
	return t == "Chord" || strings.HasPrefix(t, "Chord — ")
}

func chordWinProc(hwnd, _ uintptr) uintptr {
	if r, _, _ := procIsWindowVisible.Call(hwnd); r == 0 {
		return 1
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return 1
	}
	if enumChordPID != 0 {
		if pid != enumChordPID {
			return 1
		}
		if !strings.EqualFold(processBaseName(pid), "msedge.exe") || windowClass(hwnd) != "chrome_widgetwin_1" {
			return 1
		}
		enumChordHwnd = hwnd
		return 0
	}
	if !isChordWindowTitle(windowTitle(hwnd)) {
		return 1
	}
	// Ignore the hidden tray window and other tiny helper windows; minimised
	// browser windows keep a placeholder rectangle, so only size-check normal ones.
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic == 0 {
		var rc winRect
		if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ok == 0 {
			return 1
		}
		if rc.Right-rc.Left < 300 || rc.Bottom-rc.Top < 200 {
			return 1
		}
	}
	enumChordHwnd = hwnd
	return 0
}

// findChordWindow returns Chord's visible UI window, preferring a window that
// belongs to the Edge process launched for it (pid) and falling back to a
// title match (covers restarts and the default-browser fallback).
func findChordWindow(pid uint32) uintptr {
	chordWinMu.Lock()
	defer chordWinMu.Unlock()
	if pid != 0 {
		enumChordPID, enumChordHwnd = pid, 0
		procEnumWindows.Call(chordWinCallback, 0)
		if enumChordHwnd != 0 {
			return enumChordHwnd
		}
	}
	enumChordPID, enumChordHwnd = 0, 0
	procEnumWindows.Call(chordWinCallback, 0)
	return enumChordHwnd
}

// activateChordWindow restores (if minimised) and brings the window to front.
// LockOSThread keeps AttachThreadInput paired with the SetForegroundWindow call.
func activateChordWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		procShowWindow.Call(hwnd, 9) // SW_RESTORE
	} else {
		procShowWindow.Call(hwnd, 5) // SW_SHOW
	}
	focusWindow(hwnd)
}

func isRealChordWindow(hwnd uintptr) bool {
	if r, _, _ := procIsWindowVisible.Call(hwnd); r == 0 {
		return false
	}
	if !isChordWindowTitle(windowTitle(hwnd)) {
		return false
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic == 0 {
		var rc winRect
		if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ok == 0 {
			return false
		}
		if rc.Right-rc.Left < 300 || rc.Bottom-rc.Top < 200 {
			return false
		}
	}
	return true
}

func closeChordProc(hwnd, _ uintptr) uintptr {
	if isRealChordWindow(hwnd) {
		closeChordList = append(closeChordList, hwnd)
	}
	return 1
}

// closeChordWindows asks any of Chord's UI windows to close and waits briefly
// for them to disappear. Used on quit and to clear a window left behind by an
// earlier crashed / killed session so only the current window can remain.
func closeChordWindows() {
	closeWinMu.Lock()
	defer closeWinMu.Unlock()
	closeChordList = closeChordList[:0]
	procEnumWindows.Call(closeWinCallback, 0)
	if len(closeChordList) == 0 {
		return
	}
	for _, h := range closeChordList {
		procPostMessageW.Call(h, wmClose, 0, 0)
	}
	deadline := time.Now().Add(900 * time.Millisecond)
	for len(closeChordList) > 0 && time.Now().Before(deadline) {
		time.Sleep(60 * time.Millisecond)
		alive := closeChordList[:0]
		for _, h := range closeChordList {
			if r, _, _ := procIsWindow.Call(h); r != 0 {
				alive = append(alive, h)
			}
		}
		closeChordList = alive
	}
}
