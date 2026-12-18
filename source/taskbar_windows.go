//go:build windows

package main

import (
	"log"
	"math"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Edge's app window only provides a 16px small icon and a 32px big icon that
// Chromium derives from the page's small favicon. Windows 11 then scales that
// blurry 32px bitmap into its 24px taskbar slot. To keep the taskbar icon
// pixel-sharp we replace ICON_BIG with an exact 24px-per-100%-DPI HICON from
// our ICO and ask ITaskbarList to re-create the taskbar button so Explorer
// picks up the new icon immediately.

const (
	wmSetIcon  = 0x0080
	wmGetIcon  = 0x007F
	iconBigIdx = 1
	// UIA / taskbar pixel size at 100% DPI.
	taskbarBasePx = 24
)

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	modOle32             = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize   = modOle32.NewProc("CoUninitialize")
	procCoCreateInstance = modOle32.NewProc("CoCreateInstance")
	procSendMessageW     = modUser32.NewProc("SendMessageW")
	procGetDpiForWindow  = modUser32.NewProc("GetDpiForWindow")

	taskbarListCLSID = comGUID{0x56FDF344, 0xFD6D, 0x11d0, [8]byte{0x95, 0x8A, 0x00, 0x60, 0x97, 0xC9, 0xA0, 0x90}}
	taskbarListIID   = comGUID{0x56FDF342, 0xFD6D, 0x11d0, [8]byte{0x95, 0x8A, 0x00, 0x60, 0x97, 0xC9, 0xA0, 0x90}}

	taskbarIconMu sync.Mutex
	taskbarIcons  = map[int]uintptr{}

	taskbarGuardMu   sync.Mutex
	taskbarGuardBusy = map[uintptr]bool{}
)

// taskbarIconForWindow returns a cached HICON whose native frame exactly
// matches the taskbar slot size for this window's DPI (24px at 100%, 30px at
// 125%, 36px at 150%, ...).
func taskbarIconForWindow(hwnd uintptr) uintptr {
	dpi := 96
	if hwnd != 0 {
		if r, _, _ := procGetDpiForWindow.Call(hwnd); r != 0 {
			dpi = int(r)
		}
	}
	if dpi <= 0 {
		if r, _, _ := procGetDpiForSystem.Call(); r != 0 {
			dpi = int(r)
		}
	}
	target := int(math.Round(float64(taskbarBasePx) * float64(dpi) / 96.0))
	if target < 16 {
		target = 16
	}
	if target > 96 {
		target = 96
	}
	taskbarIconMu.Lock()
	defer taskbarIconMu.Unlock()
	if h := taskbarIcons[target]; h != 0 {
		return h
	}
	h, err := createIconFromICOTarget(iconICOData, target)
	if err != nil {
		log.Printf("taskbar icon %dpx failed: %v", target, err)
		return 0
	}
	// Keep the HICON alive for the lifetime of the process; the window and
	// Explorer may reference it until Chord quits.
	taskbarIcons[target] = h
	return h
}

// applyTaskbarIcon installs the crisp big icon on Edge's window. It returns
// true only when the window's icon was actually changed.
func applyTaskbarIcon(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	if r, _, _ := procIsWindow.Call(hwnd); r == 0 {
		return false
	}
	hicon := taskbarIconForWindow(hwnd)
	if hicon == 0 {
		return false
	}
	cur, _, _ := procSendMessageW.Call(hwnd, wmGetIcon, iconBigIdx, 0)
	if cur == hicon {
		return false
	}
	procSendMessageW.Call(hwnd, wmSetIcon, iconBigIdx, hicon)
	after, _, _ := procSendMessageW.Call(hwnd, wmGetIcon, iconBigIdx, 0)
	if after != hicon {
		return false
	}
	if !refreshTaskbarTab(hwnd) {
		log.Printf("taskbar tab refresh failed for hwnd=%#x", hwnd)
	}
	return true
}

// ensureTaskbarIcon schedules a few re-checks after a window is shown so that
// Edge's asynchronous favicon update cannot overwrite our icon unnoticed.
func ensureTaskbarIcon(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	taskbarGuardMu.Lock()
	if taskbarGuardBusy[hwnd] {
		taskbarGuardMu.Unlock()
		return
	}
	taskbarGuardBusy[hwnd] = true
	taskbarGuardMu.Unlock()

	go func() {
		defer func() {
			taskbarGuardMu.Lock()
			delete(taskbarGuardBusy, hwnd)
			taskbarGuardMu.Unlock()
		}()
		applyTaskbarIcon(hwnd)
		for _, delay := range []time.Duration{
			350 * time.Millisecond,
			700 * time.Millisecond,
			1100 * time.Millisecond,
			1800 * time.Millisecond,
		} {
			time.Sleep(delay)
			if r, _, _ := procIsWindow.Call(hwnd); r == 0 {
				return
			}
			applyTaskbarIcon(hwnd)
		}
	}()
}

// refreshTaskbarTab re-creates the window's taskbar button via
// ITaskbarList::{HrInit,DeleteTab,AddTab}. Without this Explorer keeps showing
// the icon it cached when the Edge window first appeared.
func refreshTaskbarTab(hwnd uintptr) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, 0x2) // COINIT_APARTMENTTHREADED
	initialized := hr == 0 || hr == 1           // S_OK or S_FALSE
	if initialized {
		defer procCoUninitialize.Call()
	}

	var tb unsafe.Pointer
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&taskbarListCLSID)),
		0,
		0x1, // CLSCTX_INPROC_SERVER
		uintptr(unsafe.Pointer(&taskbarListIID)),
		uintptr(unsafe.Pointer(&tb)),
	)
	if hr != 0 || tb == nil {
		return false
	}
	release := func() { comInvoke(tb, 2) }
	defer release()

	if comInvoke(tb, 3) != 0 { // HrInit
		return false
	}
	if comInvoke(tb, 5, hwnd) != 0 { // DeleteTab
		return false
	}
	time.Sleep(120 * time.Millisecond)
	hr = comInvoke(tb, 4, hwnd) // AddTab
	if hr != 0 {
		time.Sleep(120 * time.Millisecond)
		hr = comInvoke(tb, 4, hwnd)
	}
	return hr == 0
}

// comInvoke calls vtable slot index on an IUnknown-compatible interface.
func comInvoke(obj unsafe.Pointer, index int, args ...uintptr) uintptr {
	if obj == nil {
		return ^uintptr(0)
	}
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(index)*unsafe.Sizeof(uintptr(0))))
	callArgs := make([]uintptr, 0, len(args)+1)
	callArgs = append(callArgs, uintptr(obj))
	callArgs = append(callArgs, args...)
	r, _, _ := syscall.SyscallN(fn, callArgs...)
	return r
}
