//go:build windows

package main

import "unsafe"

var (
	procMonitorFromWindow = modUser32.NewProc("MonitorFromWindow")
	procSetWindowPos      = modUser32.NewProc("SetWindowPos")
)

// centerChordWindow moves a freshly created Chord window to the centre of the
// work area of the monitor it currently sits on. The window size is kept as
// Chromium created it (SWP_NOSIZE) so DPI-scaled sizing is not disturbed.
func centerChordWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	var rc winRect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ok == 0 {
		return
	}
	w := rc.Right - rc.Left
	h := rc.Bottom - rc.Top
	if w <= 0 || h <= 0 {
		return
	}
	const monitorDefaultToNearest = 2
	mon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if mon == 0 {
		return
	}
	var mi mnuMonitorInfo
	mi.cbSize = uint32(unsafe.Sizeof(mi))
	if ok, _, _ := mnuProcGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return
	}
	wa := mi.rcWork
	if wa.right <= wa.left || wa.bottom <= wa.top {
		return
	}
	x := int32(wa.left) + (wa.right-wa.left-w)/2
	y := int32(wa.top) + (wa.bottom-wa.top-h)/2
	if x < wa.left {
		x = wa.left
	}
	if y < wa.top {
		y = wa.top
	}
	const swpNoSize = 0x0001
	const swpNoZOrder = 0x0004
	const swpNoActivate = 0x0010
	procSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
}