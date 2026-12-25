//go:build windows

package main

import (
	"math"
	"strings"
	"syscall"
	"unsafe"
)

// Custom Win11-style tray context menu, drawn with GDI to match the
// PeriphPower tray menu: white rounded card, small grey heading, dark status
// line, hairline separators, rounded hover highlight and a green check mark.

const (
	menuLogicalW   = 252
	menuItemH      = 40
	menuHeadingH   = 26
	menuSepH       = 9
	menuOuterPad   = 8
	menuRadius     = 14

	menuKindHeading = 0
	menuKindItem    = 1
	menuKindSep     = 2
	menuKindCheck   = 3
	menuKindStatus  = 4

	mnuWMActivate    = 0x0006
	mnuWMPaint       = 0x000F
	mnuWMEraseBkgnd  = 0x0014
	mnuWMMouseActivate = 0x0021
	mnuWMKeyDown     = 0x0100
	mnuWMMouseMove   = 0x0200
	mnuWMLButtonDown = 0x0201
	mnuWMRButtonDown = 0x0204
)

type trayMenuEntry struct {
	text    string
	kind    int
	checked bool
	click   func()
}

type mnuRect struct {
	left, top, right, bottom int32
}

type mnuPoint struct {
	x, y int32
}

type mnuPaintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     mnuRect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type mnuMonitorInfo struct {
	cbSize    uint32
	rcMonitor mnuRect
	rcWork    mnuRect
	dwFlags   uint32
}

type trayMenuWindow struct {
	hwnd      uintptr
	scale     float64
	width     int
	height    int
	entries   []trayMenuEntry
	bounds    []mnuRect // device pixels
	hover     int
	fontTitle uintptr
	fontItem  uintptr
}

var (
	mnuModGdi32 = syscall.NewLazyDLL("gdi32.dll")

	mnuProcCreateFontW        = mnuModGdi32.NewProc("CreateFontW")
	mnuProcSelectObject       = mnuModGdi32.NewProc("SelectObject")
	mnuProcDeleteObject       = mnuModGdi32.NewProc("DeleteObject")
	mnuProcCreateSolidBrush   = mnuModGdi32.NewProc("CreateSolidBrush")
	mnuProcCreatePen          = mnuModGdi32.NewProc("CreatePen")
	mnuProcCreateRoundRectRgn = mnuModGdi32.NewProc("CreateRoundRectRgn")
	mnuProcRoundRect          = mnuModGdi32.NewProc("RoundRect")
	mnuProcPolyline           = mnuModGdi32.NewProc("Polyline")
	mnuProcMoveToEx           = mnuModGdi32.NewProc("MoveToEx")
	mnuProcLineTo             = mnuModGdi32.NewProc("LineTo")
	mnuProcSetBkMode          = mnuModGdi32.NewProc("SetBkMode")
	mnuProcSetTextColor       = mnuModGdi32.NewProc("SetTextColor")
	mnuProcGetStockObject     = mnuModGdi32.NewProc("GetStockObject")

	mnuProcSetWindowRgn     = modUser32.NewProc("SetWindowRgn")
	mnuProcFillRect         = modUser32.NewProc("FillRect")
	mnuProcDrawTextW        = modUser32.NewProc("DrawTextW")
	mnuProcBeginPaint       = modUser32.NewProc("BeginPaint")
	mnuProcEndPaint         = modUser32.NewProc("EndPaint")
	mnuProcSetCapture       = modUser32.NewProc("SetCapture")
	mnuProcReleaseCapture   = modUser32.NewProc("ReleaseCapture")
	mnuProcInvalidateRect   = modUser32.NewProc("InvalidateRect")
	mnuProcMonitorFromPoint = modUser32.NewProc("MonitorFromPoint")
	mnuProcGetMonitorInfoW  = modUser32.NewProc("GetMonitorInfoW")
	mnuProcSetThreadDpiCtx  = modUser32.NewProc("SetThreadDpiAwarenessContext")

	trayMenuWndProcCallback = syscall.NewCallback(trayMenuWndProc)
	currentTrayMenu         *trayMenuWindow
)

func mnuRGB(r, g, b int) uintptr {
	return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16
}

func mnuPx(v int, scale float64) int {
	return int(math.Round(float64(v) * scale))
}

func mnuCreateFont(px int, semibold bool) uintptr {
	if px < 8 {
		px = 8
	}
	weight := uintptr(400)
	if semibold {
		weight = 600
	}
	face, _ := syscall.UTF16PtrFromString("Microsoft YaHei UI")
	h, _, _ := mnuProcCreateFontW.Call(
		uintptr(uint32(-int32(px))), 0, 0, 0, weight, 0, 0, 0,
		1,   // DEFAULT_CHARSET
		0, 0,
		5, // CLEARTYPE_QUALITY
		0,
		uintptr(unsafe.Pointer(face)),
	)
	return h
}

func mnuDrawText(hdc uintptr, text string, font uintptr, color uintptr, rc mnuRect) {
	p, err := syscall.UTF16PtrFromString(text)
	if err != nil || font == 0 {
		return
	}
	old, _, _ := mnuProcSelectObject.Call(hdc, font)
	mnuProcSetTextColor.Call(hdc, color)
	// DT_SINGLELINE | DT_VCENTER | DT_END_ELLIPSIS | DT_NOPREFIX
	mnuProcDrawTextW.Call(hdc, uintptr(unsafe.Pointer(p)), uintptr(0xFFFFFFFF), uintptr(unsafe.Pointer(&rc)), 0x00000020|0x00000004|0x00008000|0x00000800)
	mnuProcSelectObject.Call(hdc, old)
}

func mnuLine(hdc uintptr, x1, y1, x2, y2 int32) {
	mnuProcMoveToEx.Call(hdc, uintptr(x1), uintptr(y1), 0)
	mnuProcLineTo.Call(hdc, uintptr(x2), uintptr(y2))
}

// trayMenuStatus strips the "App · " tooltip prefix so the same text can be
// used as the menu status line.
func trayMenuStatus(tip, fallback string) string {
	s := strings.TrimSpace(tip)
	if i := strings.Index(s, "·"); i >= 0 {
		s = strings.TrimSpace(s[i+len("·"):])
	}
	if s == "" {
		return fallback
	}
	return s
}

func showTrayMenu(className string, entries []trayMenuEntry) {
	// The host app stays DPI-unaware for its existing windows; make just this
	// tray thread per-monitor-v2 aware so the menu renders at native pixels
	// instead of being bitmap-stretched by DWM on scaled displays.
	if err := mnuProcSetThreadDpiCtx.Find(); err == nil {
		mnuProcSetThreadDpiCtx.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	}
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	hInst, _, _ := procGetModuleHandleW.Call(0)
	cls, err := syscall.UTF16PtrFromString(className)
	if err != nil {
		return
	}
	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		style:         0x00020000, // CS_DROPSHADOW
		lpfnWndProc:   trayMenuWndProcCallback,
		hInstance:     hInst,
		hCursor:       mustLoadCursor(),
		lpszClassName: cls,
	}
	r0, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if r0 == 0 {
		if errno, ok := regErr.(syscall.Errno); !ok || errno != 1410 { // ERROR_CLASS_ALREADY_EXISTS
			return
		}
	}

	scale := 1.0
	if dpi, _, _ := procGetDpiForSystem.Call(); dpi >= 96 {
		scale = float64(dpi) / 96.0
		if scale < 1.0 {
			scale = 1.0
		}
		if scale > 3.0 {
			scale = 3.0
		}
	}

	m := &trayMenuWindow{scale: scale, entries: entries, hover: -1}
	totalLogical := menuOuterPad * 2
	for _, e := range entries {
		switch e.kind {
		case menuKindSep:
			totalLogical += menuSepH
		case menuKindHeading, menuKindStatus:
			totalLogical += menuHeadingH
		default:
			totalLogical += menuItemH
		}
	}
	m.width = mnuPx(menuLogicalW, scale)
	m.height = mnuPx(totalLogical, scale)
	m.bounds = make([]mnuRect, len(entries))
	y := menuOuterPad
	for i, e := range entries {
		eh := menuItemH
		switch e.kind {
		case menuKindSep:
			eh = menuSepH
		case menuKindHeading, menuKindStatus:
			eh = menuHeadingH
		}
		m.bounds[i] = mnuRect{0, int32(mnuPx(y, scale)), int32(m.width), int32(mnuPx(y+eh, scale))}
		y += eh
	}

	// Work area of the monitor under the cursor. MonitorFromPoint takes a POINT
	// struct by value (8 bytes packed into one register on x64); passing X and Y
	// as separate arguments made the call fail and fell back to 1920x1080, which
	// clamped the menu far away from the tray on larger/scaled screens.
	packedPt := uintptr(uint32(pt.X)) | uintptr(uint32(pt.Y))<<32
	mon, _, _ := mnuProcMonitorFromPoint.Call(packedPt, 2) // MONITOR_DEFAULTTONEAREST
	wa := mnuRect{0, 0, 1920, 1080}
	var mi mnuMonitorInfo
	mi.cbSize = uint32(unsafe.Sizeof(mi))
	if mon != 0 {
		if ok, _, _ := mnuProcGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			wa = mi.rcWork
		}
	}
	x := int(pt.X) - m.width + mnuPx(20, scale)
	yy := int(pt.Y) - m.height - mnuPx(8, scale)
	margin := mnuPx(4, scale)
	if x < int(wa.left)+margin {
		x = int(wa.left) + margin
	}
	if x+m.width > int(wa.right)-margin {
		x = int(wa.right) - m.width - margin
	}
	if yy < int(wa.top)+margin {
		yy = int(pt.Y) + mnuPx(8, scale)
	}
	if yy+m.height > int(wa.bottom)-margin {
		yy = int(wa.bottom) - m.height - margin
	}

	m.fontTitle = mnuCreateFont(mnuPx(11, scale), false)
	m.fontItem = mnuCreateFont(mnuPx(14, scale), false)

	title, _ := syscall.UTF16PtrFromString("")
	hwnd, _, _ := procCreateWindowExW.Call(
		uintptr(0x00000080|0x00000008), // WS_EX_TOOLWINDOW | WS_EX_TOPMOST
		uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)),
		uintptr(0x80000000), // WS_POPUP
		uintptr(int32(x)), uintptr(int32(yy)), uintptr(m.width), uintptr(m.height),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		m.releaseFonts()
		return
	}
	m.hwnd = hwnd
	radius := mnuPx(menuRadius, scale)
	hrgn, _, _ := mnuProcCreateRoundRectRgn.Call(0, 0, uintptr(m.width+1), uintptr(m.height+1), uintptr(radius*2), uintptr(radius*2))
	if hrgn != 0 {
		mnuProcSetWindowRgn.Call(hwnd, hrgn, 1)
	}
	currentTrayMenu = m
	procShowWindow.Call(hwnd, 5) // SW_SHOW
	procSetForegroundWindow.Call(hwnd)
	mnuProcSetCapture.Call(hwnd)
	mnuProcInvalidateRect.Call(hwnd, 0, 1)
}

func (m *trayMenuWindow) releaseFonts() {
	if m.fontTitle != 0 {
		mnuProcDeleteObject.Call(m.fontTitle)
		m.fontTitle = 0
	}
	if m.fontItem != 0 {
		mnuProcDeleteObject.Call(m.fontItem)
		m.fontItem = 0
	}
}

func (m *trayMenuWindow) close() {
	if m.hwnd == 0 {
		return
	}
	h := m.hwnd
	m.hwnd = 0
	mnuProcReleaseCapture.Call()
	procDestroyWindow.Call(h)
}

func (m *trayMenuWindow) hit(x, y int) int {
	if x < 0 || y < 0 || x >= m.width || y >= m.height {
		return -1
	}
	for i, e := range m.entries {
		if e.kind != menuKindItem && e.kind != menuKindCheck {
			continue
		}
		b := m.bounds[i]
		if int32(x) >= b.left && int32(x) < b.right && int32(y) >= b.top && int32(y) < b.bottom {
			return i
		}
	}
	return -1
}

func (m *trayMenuWindow) updateHover(x, y int) {
	h := m.hit(x, y)
	if h != m.hover {
		m.hover = h
		if m.hwnd != 0 {
			mnuProcInvalidateRect.Call(m.hwnd, 0, 0)
		}
	}
}

func (m *trayMenuWindow) paint(hwnd uintptr) {
	var ps mnuPaintStruct
	hdc, _, _ := mnuProcBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer mnuProcEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	s := m.scale
	px := func(v int) int32 { return int32(mnuPx(v, s)) }

	bg, _, _ := mnuProcCreateSolidBrush.Call(mnuRGB(255, 255, 255))
	rcAll := mnuRect{0, 0, int32(m.width), int32(m.height)}
	mnuProcFillRect.Call(hdc, uintptr(unsafe.Pointer(&rcAll)), bg)
	mnuProcDeleteObject.Call(bg)

	nullPen, _, _ := mnuProcGetStockObject.Call(8) // NULL_PEN
	mnuProcSelectObject.Call(hdc, nullPen)
	mnuProcSetBkMode.Call(hdc, 1) // TRANSPARENT

	divider := mnuRGB(229, 236, 244)
	hoverBg := mnuRGB(240, 244, 250)
	titleColor := mnuRGB(126, 140, 158)
	textColor := mnuRGB(24, 38, 34)
	checkColor := mnuRGB(11, 140, 88)

	for i, e := range m.entries {
		b := m.bounds[i]
		switch e.kind {
		case menuKindSep:
			pen, _, _ := mnuProcCreatePen.Call(0, 1, divider)
			old, _, _ := mnuProcSelectObject.Call(hdc, pen)
			midY := (b.top + b.bottom) / 2
			mnuLine(hdc, px(16), midY, int32(m.width)-px(16), midY)
			mnuProcSelectObject.Call(hdc, old)
			mnuProcDeleteObject.Call(pen)
		case menuKindHeading:
			rc := mnuRect{px(20), b.top, int32(m.width) - px(40), b.bottom}
			mnuDrawText(hdc, e.text, m.fontTitle, titleColor, rc)
		case menuKindStatus:
			rc := mnuRect{px(20), b.top, int32(m.width) - px(40), b.bottom}
			mnuDrawText(hdc, e.text, m.fontItem, textColor, rc)
		default:
			if m.hover == i {
				brush, _, _ := mnuProcCreateSolidBrush.Call(hoverBg)
				old, _, _ := mnuProcSelectObject.Call(hdc, brush)
				mnuProcRoundRect.Call(hdc,
					uintptr(px(6)), uintptr(b.top+px(2)),
					uintptr(int32(m.width)-px(6)), uintptr(b.bottom-px(2)),
					uintptr(px(16)), uintptr(px(16)))
				mnuProcSelectObject.Call(hdc, old)
				mnuProcDeleteObject.Call(brush)
			}
			rc := mnuRect{px(20), b.top, int32(m.width) - px(56), b.bottom}
			mnuDrawText(hdc, e.text, m.fontItem, textColor, rc)
			if e.kind == menuKindCheck && e.checked {
				pen, _, _ := mnuProcCreatePen.Call(0, uintptr(px(2)), checkColor)
				old, _, _ := mnuProcSelectObject.Call(hdc, pen)
				cx := int32(m.width) - px(30)
				cy := (b.top + b.bottom) / 2
				pts := [3]mnuPoint{
					{cx - px(6), cy},
					{cx - px(1), cy + px(5)},
					{cx + px(7), cy - px(6)},
				}
				mnuProcPolyline.Call(hdc, uintptr(unsafe.Pointer(&pts[0])), 3)
				mnuProcSelectObject.Call(hdc, old)
				mnuProcDeleteObject.Call(pen)
			}
		}
	}
}

func trayMenuWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	m := currentTrayMenu
	switch msg {
	case mnuWMMouseActivate:
		return 1 // MA_ACTIVATE
	case mnuWMEraseBkgnd:
		return 1
	case mnuWMMouseMove:
		if m != nil && m.hwnd == hwnd {
			x := int(int16(lParam & 0xffff))
			y := int(int16((lParam >> 16) & 0xffff))
			m.updateHover(x, y)
		}
		return 0
	case mnuWMLButtonDown:
		if m != nil && m.hwnd == hwnd {
			x := int(int16(lParam & 0xffff))
			y := int(int16((lParam >> 16) & 0xffff))
			if m.hit(x, y) < 0 {
				m.close()
			}
		}
		return 0
	case mnuWMRButtonDown:
		if m != nil && m.hwnd == hwnd {
			m.close()
		}
		return 0
	case wmLButtonUp:
		if m != nil && m.hwnd == hwnd {
			x := int(int16(lParam & 0xffff))
			y := int(int16((lParam >> 16) & 0xffff))
			idx := m.hit(x, y)
			if idx < 0 {
				m.close()
				return 0
			}
			click := m.entries[idx].click
			m.close()
			if click != nil {
				click()
			}
		}
		return 0
	case mnuWMActivate:
		if uint32(wParam&0xffff) == 0 { // WA_INACTIVE
			if m != nil && m.hwnd == hwnd {
				m.close()
			}
		}
		return 0
	case mnuWMKeyDown:
		if wParam == 0x1B { // VK_ESCAPE
			if m != nil && m.hwnd == hwnd {
				m.close()
			}
			return 0
		}
	case mnuWMPaint:
		if m != nil && m.hwnd == hwnd {
			m.paint(hwnd)
			return 0
		}
	case wmDestroy:
		if m != nil {
			m.releaseFonts()
			if m.hwnd == hwnd {
				m.hwnd = 0
			}
			if currentTrayMenu == m {
				currentTrayMenu = nil
			}
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}