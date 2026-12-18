//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	procEnumWindows              = modUser32.NewProc("EnumWindows")
	procIsWindowVisible          = modUser32.NewProc("IsWindowVisible")
	procGetWindowTextLengthW     = modUser32.NewProc("GetWindowTextLengthW")
	procGetWindowThreadProcessId = modUser32.NewProc("GetWindowThreadProcessId")
	procIsIconic                 = modUser32.NewProc("IsIconic")
	procShowWindow               = modUser32.NewProc("ShowWindow")
	procGetForegroundWindow      = modUser32.NewProc("GetForegroundWindow")
	procAttachThreadInput        = modUser32.NewProc("AttachThreadInput")
	procBringWindowToTop         = modUser32.NewProc("BringWindowToTop")
	procGetWindowLongPtrW        = modUser32.NewProc("GetWindowLongPtrW")
	procSendInput                = modUser32.NewProc("SendInput")
	procGetAsyncKeyState         = modUser32.NewProc("GetAsyncKeyState")
	procKeybdEvent               = modUser32.NewProc("keybd_event")
	procOpenProcess              = modKernel32.NewProc("OpenProcess")
	procQueryFullProcessImage    = modKernel32.NewProc("QueryFullProcessImageNameW")
	procShellExecuteW            = modShell32.NewProc("ShellExecuteW")
	modComdlg32                  = syscall.NewLazyDLL("comdlg32.dll")
	procGetOpenFileNameW         = modComdlg32.NewProc("GetOpenFileNameW")
)

// actionMu serialises simulated input and window juggling.
var actionMu sync.Mutex

// executeAction performs the action described by a (already validated) Action.
func executeAction(a Action) error {
	actionMu.Lock()
	defer actionMu.Unlock()
	switch a.Type {
	case "app":
		return runAppAction(a)
	case "folder":
		return runFolderAction(a)
	case "url":
		return runURLAction(a)
	case "text":
		return typeText(a.Text)
	case "media":
		return pressMediaKey(a.Key)
	}
	return fmt.Errorf("未知的动作类型：%s", a.Type)
}

var envPercentRe = regexp.MustCompile(`%([^%]+)%`)

// expandVars expands both %NAME% and $NAME / ${NAME} style variables.
func expandVars(s string) string {
	s = envPercentRe.ReplaceAllStringFunc(s, func(m string) string {
		name := m[1 : len(m)-1]
		if v, ok := os.LookupEnv(name); ok {
			return v
		}
		return m
	})
	return os.ExpandEnv(s)
}

// splitArgs splits a Windows-style command line into arguments, honouring quotes.
func splitArgs(s string) []string {
	var args []string
	var cur strings.Builder
	inQuote, has := false, false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
			has = true
		case (r == ' ' || r == '\t') && !inQuote:
			if has {
				args = append(args, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	if has {
		args = append(args, cur.String())
	}
	return args
}

func runAppAction(a Action) error {
	exe := strings.TrimSpace(expandVars(a.Path))
	if exe == "" {
		return errors.New("没有填写程序路径")
	}
	args := splitArgs(expandVars(a.Args))
	if a.Toggle && toggleWindow(exe) {
		return nil
	}
	resolved := exe
	isPath := strings.ContainsAny(exe, `\/:`)
	if isPath {
		if _, err := os.Stat(exe); err != nil {
			return fmt.Errorf("找不到程序：%s", exe)
		}
	} else if p, err := exec.LookPath(exe); err == nil {
		resolved = p
		isPath = true
	}
	cmd := exec.Command(resolved, args...)
	if isPath {
		cmd.Dir = filepath.Dir(resolved)
	}
	if err := cmd.Start(); err != nil {
		// Let the shell resolve names that live in the App Paths registry.
		if !isPath {
			if se := shellOpen(exe, strings.Join(args, " ")); se == nil {
				return nil
			}
		}
		return fmt.Errorf("无法启动 %s：%v", exe, err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func runFolderAction(a Action) error {
	target := strings.TrimSpace(expandVars(a.Path))
	if target == "" {
		return errors.New("没有填写文件夹路径")
	}
	lower := strings.ToLower(target)
	if !strings.HasPrefix(lower, "shell:") && !strings.HasPrefix(target, "::{") {
		if _, err := os.Stat(target); err != nil {
			return fmt.Errorf("找不到文件夹：%s", target)
		}
	}
	return shellOpen(target, "")
}

func runURLAction(a Action) error {
	u := strings.TrimSpace(expandVars(a.Path))
	if u == "" {
		return errors.New("没有填写网址")
	}
	if !strings.Contains(u, "://") && !strings.HasPrefix(strings.ToLower(u), "ms-settings:") {
		u = "https://" + u
	}
	return shellOpen(u, "")
}

func shellOpen(file, params string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	f, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	var p uintptr
	if params != "" {
		pp, _ := syscall.UTF16PtrFromString(params)
		p = uintptr(unsafe.Pointer(pp))
	}
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(f)), p, 0, 1 /* SW_SHOWNORMAL */)
	if r <= 32 {
		return fmt.Errorf("系统无法打开（错误码 %d）", r)
	}
	return nil
}

// ---------- window toggling ----------

var (
	enumWinCallback = syscall.NewCallback(enumWinProc)
	enumNames       map[string]bool
	enumFound       []uintptr
)

func exeBaseNames(exe string) map[string]bool {
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(exe, "/", `\`)))
	names := map[string]bool{base: true}
	if strings.HasSuffix(base, ".exe") {
		names[strings.TrimSuffix(base, ".exe")] = true
	} else {
		names[base+".exe"] = true
	}
	return names
}

func enumWinProc(hwnd, _ uintptr) uintptr {
	if r, _, _ := procIsWindowVisible.Call(hwnd); r == 0 {
		return 1
	}
	ex, _, _ := procGetWindowLongPtrW.Call(hwnd, ^uintptr(19) /* GWL_EXSTYLE = -20 */)
	if ex&0x80 != 0 { // WS_EX_TOOLWINDOW
		return 1
	}
	if n, _, _ := procGetWindowTextLengthW.Call(hwnd); n == 0 {
		return 1
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return 1
	}
	if base := processBaseName(pid); base != "" && enumNames[base] {
		enumFound = append(enumFound, hwnd)
	}
	return 1
}

func processBaseName(pid uint32) string {
	h, _, _ := procOpenProcess.Call(0x1000 /* PROCESS_QUERY_LIMITED_INFORMATION */, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer procCloseHandle.Call(h)
	buf := make([]uint16, 520)
	size := uint32(len(buf))
	r, _, _ := procQueryFullProcessImage.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 || size == 0 {
		return ""
	}
	full := syscall.UTF16ToString(buf[:size])
	i := strings.LastIndexAny(full, `\/`)
	return strings.ToLower(full[i+1:])
}

// toggleWindow focuses (or restores) a window of the given program.
// When that window is already in front it is minimised instead.
func toggleWindow(exe string) bool {
	enumNames = exeBaseNames(exe)
	enumFound = enumFound[:0]
	procEnumWindows.Call(enumWinCallback, 0)
	if len(enumFound) == 0 {
		return false
	}
	fg, _, _ := procGetForegroundWindow.Call()
	target := enumFound[0]
	for _, h := range enumFound {
		if h == fg {
			target = h
			break
		}
	}
	if target == fg {
		if iconic, _, _ := procIsIconic.Call(target); iconic == 0 {
			procShowWindow.Call(target, 6) // SW_MINIMIZE
			return true
		}
	}
	if iconic, _, _ := procIsIconic.Call(target); iconic != 0 {
		procShowWindow.Call(target, 9) // SW_RESTORE
	} else {
		procShowWindow.Call(target, 5) // SW_SHOW
	}
	focusWindow(target)
	return true
}

func focusWindow(hwnd uintptr) {
	// A synthetic Alt tap lifts the foreground lock for background processes.
	procKeybdEvent.Call(0x12, 0, 0, 0)
	procKeybdEvent.Call(0x12, 0, 2, 0)
	cur, _, _ := procGetCurrentThreadId.Call()
	fg, _, _ := procGetForegroundWindow.Call()
	fgTid, _, _ := procGetWindowThreadProcessId.Call(fg, 0)
	tgtTid, _, _ := procGetWindowThreadProcessId.Call(hwnd, 0)
	if fgTid != 0 && fgTid != cur {
		procAttachThreadInput.Call(cur, fgTid, 1)
	}
	if tgtTid != 0 && tgtTid != cur {
		procAttachThreadInput.Call(cur, tgtTid, 1)
	}
	procBringWindowToTop.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)
	if tgtTid != 0 && tgtTid != cur {
		procAttachThreadInput.Call(cur, tgtTid, 0)
	}
	if fgTid != 0 && fgTid != cur {
		procAttachThreadInput.Call(cur, fgTid, 0)
	}
}

// ---------- simulated input ----------

type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	_           uint32
	dwExtraInfo uintptr
}

// input mirrors the Win32 INPUT structure (40 bytes on amd64).
type input struct {
	typ uint32
	_   uint32
	ki  keybdInput
	_   [8]byte
}

const (
	inputKeyboard     = 1
	keyeventfExtended = 0x0001
	keyeventfKeyUp    = 0x0002
	keyeventfUnicode  = 0x0004
)

func sendInputs(in []input) error {
	if len(in) == 0 {
		return nil
	}
	r, _, _ := procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(input{}))
	if int(r) != len(in) {
		return errors.New("系统拒绝了模拟按键输入")
	}
	return nil
}

func vkInput(vk uint16, keyUp bool) input {
	flags := uint32(0)
	if keyUp {
		flags |= keyeventfKeyUp
	}
	return input{typ: inputKeyboard, ki: keybdInput{wVk: vk, dwFlags: flags}}
}

func unicodeInput(unit uint16, keyUp bool) input {
	flags := uint32(keyeventfUnicode)
	if keyUp {
		flags |= keyeventfKeyUp
	}
	return input{typ: inputKeyboard, ki: keybdInput{wScan: unit, dwFlags: flags}}
}

// waitModifiersReleased waits until Ctrl/Alt/Shift/Win are physically up again.
// The hotkey fires on key-down, so simulated typing that starts immediately
// would otherwise be swallowed or turned into shortcuts by the held modifiers.
func waitModifiersReleased() {
	deadline := time.Now().Add(700 * time.Millisecond)
	for {
		held := false
		for _, vk := range []uintptr{0x11, 0x12, 0x10, 0x5B} { // Ctrl, Alt, Shift, LWin
			if r, _, _ := procGetAsyncKeyState.Call(vk); r&0x8000 != 0 {
				held = true
				break
			}
		}
		if !held || time.Now().After(deadline) {
			return
		}
		time.Sleep(8 * time.Millisecond)
	}
}

// typeText types text into the foreground window as Unicode keystrokes, so the
// clipboard is never touched.
func typeText(text string) error {
	waitModifiersReleased()
	units := utf16.Encode([]rune(text))
	in := make([]input, 0, len(units)*2)
	for _, u := range units {
		switch u {
		case '\r':
			continue
		case '\n':
			in = append(in, vkInput(0x0D, false), vkInput(0x0D, true))
		case '\t':
			in = append(in, vkInput(0x09, false), vkInput(0x09, true))
		default:
			in = append(in, unicodeInput(u, false), unicodeInput(u, true))
		}
	}
	for len(in) > 0 {
		n := len(in)
		if n > 64 {
			n = 64
		}
		if err := sendInputs(in[:n]); err != nil {
			return err
		}
		in = in[n:]
	}
	return nil
}

var mediaVK = map[string]uint16{
	"playpause": 0xB3,
	"next":      0xB0,
	"prev":      0xB1,
	"stop":      0xB2,
	"mute":      0xAD,
	"volup":     0xAF,
	"voldown":   0xAE,
}

func pressMediaKey(key string) error {
	vk, ok := mediaVK[key]
	if !ok {
		return errors.New("未知的媒体按键")
	}
	waitModifiersReleased()
	return sendInputs([]input{
		{typ: inputKeyboard, ki: keybdInput{wVk: vk, dwFlags: keyeventfExtended}},
		{typ: inputKeyboard, ki: keybdInput{wVk: vk, dwFlags: keyeventfExtended | keyeventfKeyUp}},
	})
}

// ---------- native file picker ----------

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

// pickFile shows the standard "open file" dialog owned by the foreground
// window and returns the chosen path ("" when cancelled).
func pickFile(title string) string {
	buf := make([]uint16, 1024)
	filter := utf16.Encode([]rune("程序 (*.exe)\x00*.exe\x00所有文件 (*.*)\x00*.*\x00\x00"))
	var filterBuf [256]uint16
	copy(filterBuf[:], filter)
	t, _ := syscall.UTF16PtrFromString(title)
	ofn := openFileNameW{
		lStructSize:  uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:    func() uintptr { h, _, _ := procGetForegroundWindow.Call(); return h }(),
		lpstrFilter:  &filterBuf[0],
		nFilterIndex: 1,
		lpstrFile:    &buf[0],
		nMaxFile:     uint32(len(buf)),
		lpstrTitle:   t,
		flags:        0x00080000 | 0x00001000 | 0x00000008 | 0x00000004 | 0x00000002, // OFN_EXPLORER|FILEMUSTEXIST|NOCHANGEDIR|HIDEREADONLY|PATHMUSTEXIST
	}
	r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
