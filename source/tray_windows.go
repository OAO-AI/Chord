//go:build windows

package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	wmApp        = 0x8000
	wmTrayIcon   = wmApp + 1
	wmDestroy    = 0x0002
	wmClose      = 0x0010
	wmEndSession = 0x0016
	wmLButtonUp  = 0x0202
	wmRButtonUp  = 0x0205

	nimAdd    = 0
	nimModify = 1
	nimDelete = 2

	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4
	nifInfo    = 0x10
	niifInfo   = 0x1

	mfString    = 0x0
	mfSeparator = 0x800

	tpmRightButton = 0x2
	tpmNoNotify    = 0x80
	tpmReturnCmd   = 0x100
)

type point struct {
	X, Y int32
}

type winMsg struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	pt       point
	lPrivate uint32
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

var (
	modShell32              = syscall.NewLazyDLL("shell32.dll")
	procShellNotifyIconW    = modShell32.NewProc("Shell_NotifyIconW")
	procRegisterClassExW    = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW     = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW      = modUser32.NewProc("DefWindowProcW")
	procGetMessageW         = modUser32.NewProc("GetMessageW")
	procTranslateMessage    = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW    = modUser32.NewProc("DispatchMessageW")
	procPostQuitMessage     = modUser32.NewProc("PostQuitMessage")
	procDestroyWindow       = modUser32.NewProc("DestroyWindow")
	procGetCursorPos        = modUser32.NewProc("GetCursorPos")
	procSetForegroundWindow = modUser32.NewProc("SetForegroundWindow")
	procCreatePopupMenu     = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW         = modUser32.NewProc("AppendMenuW")
	procTrackPopupMenu      = modUser32.NewProc("TrackPopupMenu")
	procDestroyMenu         = modUser32.NewProc("DestroyMenu")
	procPostMessageW        = modUser32.NewProc("PostMessageW")
	procCreateIconFromRes   = modUser32.NewProc("CreateIconFromResourceEx")
	procDestroyIcon         = modUser32.NewProc("DestroyIcon")
	procLoadCursorW         = modUser32.NewProc("LoadCursorW")
	procRegisterWindowMsgW  = modUser32.NewProc("RegisterWindowMessageW")
	procGetDpiForSystem     = modUser32.NewProc("GetDpiForSystem")

	trayWndProcCallback = syscall.NewCallback(trayWndProc)
	globalTray          *Tray
	taskbarCreatedMsg   uint32
)

type Tray struct {
	mu     sync.Mutex
	hwnd   uintptr
	hicon  uintptr
	nid    notifyIconDataW
	ready  bool
	active bool
	tip    string

	onOpen   func()
	onToggle func()
	onExit   func()
}

func startTray(onOpen, onToggle, onExit func()) (*Tray, error) {
	t := &Tray{onOpen: onOpen, onToggle: onToggle, onExit: onExit}
	globalTray = t
	initDone := make(chan error, 1)
	go trayThread(t, initDone)
	if err := <-initDone; err != nil {
		return nil, err
	}
	return t, nil
}

// trayThread owns the hidden tray window for its whole lifetime. Windows
// delivers notification-area callbacks to the thread that created the window,
// so creation, Shell_NotifyIcon and the GetMessage loop share one OS thread.
func trayThread(t *Tray, initDone chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := t.createWindow(); err != nil {
		initDone <- err
		return
	}
	initDone <- nil
	var m winMsg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (t *Tray) createWindow() error {
	if name, nerr := syscall.UTF16PtrFromString("TaskbarCreated"); nerr == nil {
		if m, _, _ := procRegisterWindowMsgW.Call(uintptr(unsafe.Pointer(name))); m != 0 {
			taskbarCreatedMsg = uint32(m)
		}
	}
	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, err := syscall.UTF16PtrFromString("ChordTrayWindowClass")
	if err != nil {
		return err
	}
	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   trayWndProcCallback,
		hInstance:     hInst,
		hCursor:       mustLoadCursor(),
		lpszClassName: className,
	}
	r0, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if r0 == 0 {
		if errno, ok := regErr.(syscall.Errno); !ok || errno != 1410 { // ERROR_CLASS_ALREADY_EXISTS
			return fmt.Errorf("RegisterClassEx: %v", regErr)
		}
	}
	title, _ := syscall.UTF16PtrFromString("Chord")
	hwnd, _, createErr := procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		0, 0, 0, 0, 0, 0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowEx: %v", createErr)
	}
	hicon, err := createIconFromICO(iconICOData)
	if err != nil {
		procDestroyWindow.Call(hwnd)
		return err
	}
	tip := "Chord · 正在启动"
	nid := notifyIconDataW{
		cbSize:           uint32(unsafe.Sizeof(notifyIconDataW{})),
		hWnd:             hwnd,
		uID:              1,
		uFlags:           nifMessage | nifIcon | nifTip,
		uCallbackMessage: wmTrayIcon,
		hIcon:            hicon,
	}
	setNIDTip(&nid, tip)
	if ok, _, sErr := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid))); ok == 0 {
		procDestroyIcon.Call(hicon)
		procDestroyWindow.Call(hwnd)
		return fmt.Errorf("Shell_NotifyIcon: %v", sErr)
	}
	t.mu.Lock()
	t.hwnd, t.hicon, t.nid, t.tip, t.ready = hwnd, hicon, nid, tip, true
	t.mu.Unlock()
	return nil
}

func (t *Tray) reAddTaskbar() {
	t.mu.Lock()
	if !t.ready {
		t.mu.Unlock()
		return
	}
	nid := t.nid
	setNIDTip(&nid, t.tip)
	t.mu.Unlock()
	go func() {
		for i := 0; i < 20; i++ {
			if ok, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid))); ok != 0 {
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
	}()
}

func mustLoadCursor() uintptr {
	c, _, _ := procLoadCursorW.Call(0, 32512) // IDC_ARROW
	return c
}

func trayWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	t := globalTray
	if taskbarCreatedMsg != 0 && message == taskbarCreatedMsg {
		if t != nil {
			t.reAddTaskbar()
		}
		return 0
	}
	switch message {
	case wmTrayIcon:
		if t == nil {
			return 0
		}
		switch uint32(lParam & 0xffff) {
		case wmLButtonUp:
			if t.onOpen != nil {
				go t.onOpen()
			}
		case wmRButtonUp:
			t.showMenu()
		}
		return 0
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmEndSession:
		if wParam != 0 && t != nil && t.onExit != nil {
			go t.onExit()
		}
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

func (t *Tray) showMenu() {
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	appendMenuItem := func(flags uintptr, id uintptr, text string) {
		p, _ := syscall.UTF16PtrFromString(text)
		procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(p)))
	}
	t.mu.Lock()
	active := t.active
	t.mu.Unlock()

	appendMenuItem(mfString, 1, "打开 Chord")
	appendMenuItem(mfSeparator, 0, "")
	if active {
		appendMenuItem(mfString, 2, "暂停全部快捷键")
	} else {
		appendMenuItem(mfString, 2, "恢复快捷键监听")
	}
	appendMenuItem(mfSeparator, 0, "")
	appendMenuItem(mfString, 3, "退出 Chord")

	procSetForegroundWindow.Call(t.hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmReturnCmd|tpmNoNotify|tpmRightButton, uintptr(pt.X), uintptr(pt.Y), 0, t.hwnd, 0)
	procPostMessageW.Call(t.hwnd, 0, 0, 0)
	switch cmd {
	case 1:
		if t.onOpen != nil {
			go t.onOpen()
		}
	case 2:
		if t.onToggle != nil {
			go t.onToggle()
		}
	case 3:
		if t.onExit != nil {
			go t.onExit()
		}
	}
}

// SetStatus refreshes the tray tooltip and remembers whether listening is active.
func (t *Tray) SetStatus(active bool, tip string) {
	t.mu.Lock()
	t.active = active
	t.tip = tip
	if !t.ready {
		t.mu.Unlock()
		return
	}
	nid := t.nid
	setNIDTip(&nid, tip)
	t.mu.Unlock()
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

// Notify shows a tray balloon (rendered as a system toast on Windows 10/11).
func (t *Tray) Notify(title, text string) {
	t.mu.Lock()
	if !t.ready {
		t.mu.Unlock()
		return
	}
	nid := t.nid
	nid.uFlags = nifInfo | nifIcon | nifTip
	nid.dwInfoFlags = niifInfo
	setNIDInfo(&nid, title, text)
	t.mu.Unlock()
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (t *Tray) Remove() {
	t.mu.Lock()
	if !t.ready {
		t.mu.Unlock()
		return
	}
	t.ready = false
	nid, hicon, hwnd := t.nid, t.hicon, t.hwnd
	t.mu.Unlock()
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	if hicon != 0 {
		procDestroyIcon.Call(hicon)
	}
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
}

func copyUTF16(dst []uint16, s string) {
	for i := range dst {
		dst[i] = 0
	}
	u := syscall.StringToUTF16(s)
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}

func setNIDTip(nid *notifyIconDataW, tip string) { copyUTF16(nid.szTip[:], tip) }

func setNIDInfo(nid *notifyIconDataW, title, text string) {
	copyUTF16(nid.szInfoTitle[:], title)
	copyUTF16(nid.szInfo[:], text)
}

func createIconFromICO(data []byte) (uintptr, error) {
	// Pick the icon frame that matches the tray's real pixel size for the
	// current system DPI (16px at 100%, 20px at 125%, 24px at 150% ...) so
	// Windows does not have to blur a larger frame by scaling it down.
	target := 16
	if dpi, _, _ := procGetDpiForSystem.Call(); dpi != 0 {
		target = int((16*int(dpi) + 48) / 96)
	}
	if target < 16 {
		target = 16
	}
	if target > 64 {
		target = 64
	}
	return createIconFromICOTarget(data, target)
}

// createIconFromICOTarget creates a HICON from the ICO frame closest to target
// pixels. The ICO contains exact native frames for all standard taskbar and
// tray sizes, so callers usually get a 1:1 bitmap without resampling.
func createIconFromICOTarget(data []byte, target int) (uintptr, error) {
	if len(data) < 6 || binary.LittleEndian.Uint16(data[0:2]) != 0 || binary.LittleEndian.Uint16(data[2:4]) != 1 {
		return 0, errors.New("invalid ICO header")
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if count == 0 || len(data) < 6+count*16 {
		return 0, errors.New("invalid ICO directory")
	}
	type entry struct {
		w, h, bits int
		off, size  int
	}
	var entries []entry
	for i := 0; i < count; i++ {
		base := 6 + i*16
		w := int(data[base])
		if w == 0 {
			w = 256
		}
		h := int(data[base+1])
		if h == 0 {
			h = 256
		}
		bits := int(binary.LittleEndian.Uint16(data[base+6:]))
		size := int(binary.LittleEndian.Uint32(data[base+8:]))
		off := int(binary.LittleEndian.Uint32(data[base+12:]))
		if size <= 0 || off < 0 || off+size > len(data) {
			continue
		}
		entries = append(entries, entry{w: w, h: h, bits: bits, off: off, size: size})
	}
	if len(entries) == 0 {
		return 0, errors.New("no usable icon entries")
	}
	if target < 1 {
		target = 16
	}
	best, bestScore := entries[0], -1<<30
	for _, e := range entries {
		diff := e.w - target
		if diff < 0 {
			diff = -diff
		}
		score := -diff * 100
		if e.w == e.h {
			score += 20
		}
		if e.bits >= 32 {
			score += 10
		}
		if score > bestScore {
			bestScore, best = score, e
		}
	}
	ptr := uintptr(unsafe.Pointer(&data[best.off]))
	h, _, _ := procCreateIconFromRes.Call(ptr, uintptr(best.size), 1, 0x00030000, 0, 0, 0)
	if h == 0 {
		h, _, _ = procCreateIconFromRes.Call(ptr, uintptr(best.size), 1, 0x00030000, uintptr(best.w), uintptr(best.h), 0)
	}
	if h == 0 {
		return 0, errors.New("CreateIconFromResourceEx failed")
	}
	return h, nil
}
