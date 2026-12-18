//go:build windows

package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	wmHotkey      = 0x0312
	wmHKPoke      = 0x8000 + 0x51 // wake the hotkey thread so it drains reqCh
	hotkeyProbeID = 0xBFFE
	hotkeyIDBase  = 100
	hotkeyIDMax   = 0xBFF0
)

const errHotkeyAlreadyRegistered = 1409

var (
	procRegisterHotKey     = modUser32.NewProc("RegisterHotKey")
	procUnregisterHotKey   = modUser32.NewProc("UnregisterHotKey")
	procPeekMessageW       = modUser32.NewProc("PeekMessageW")
	procPostThreadMessageW = modUser32.NewProc("PostThreadMessageW")
	procGetCurrentThreadId = modKernel32.NewProc("GetCurrentThreadId")
)

type hkItem struct {
	ID   string
	Mods uint32
	VK   uint32
}

type hkRequest struct {
	kind  string // "sync" | "probe"
	items []hkItem
	mods  uint32
	vk    uint32
	reply chan hkResponse
}

type hkResponse struct {
	errs map[string]string
	free bool
	code uint32
}

// HotkeyManager owns the single OS thread that registers global hotkeys and
// pumps WM_HOTKEY messages. RegisterHotKey with a NULL window associates the
// hotkey with the calling thread's message queue, so every registration,
// removal and probe must happen on that one thread.
type HotkeyManager struct {
	reqCh     chan hkRequest
	tid       uint32
	ready     chan error
	onTrigger func(id string)

	// Owned exclusively by the hotkey thread.
	nextID uintptr
	active map[uintptr]string
}

func startHotkeyManager(onTrigger func(id string)) (*HotkeyManager, error) {
	m := &HotkeyManager{
		reqCh:     make(chan hkRequest, 16),
		ready:     make(chan error, 1),
		onTrigger: onTrigger,
		active:    map[uintptr]string{},
	}
	go m.thread()
	if err := <-m.ready; err != nil {
		return nil, err
	}
	return m, nil
}

func (m *HotkeyManager) thread() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Calling PeekMessage guarantees this thread has a message queue before
	// any other goroutine posts to it.
	var msg winMsg
	procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)
	tid, _, _ := procGetCurrentThreadId.Call()
	m.tid = uint32(tid)
	m.ready <- nil

	for {
		for {
			select {
			case req := <-m.reqCh:
				m.handle(req)
				continue
			default:
			}
			break
		}
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 { // WM_QUIT or error
			break
		}
		if msg.message == wmHotkey {
			id := uintptr(msg.wParam)
			if hkID, ok := m.active[id]; ok && m.onTrigger != nil {
				go m.onTrigger(hkID)
			}
		}
		// wmHKPoke and any other message just loop back to drain reqCh.
	}
	m.unregisterAll()
}

func (m *HotkeyManager) handle(req hkRequest) {
	switch req.kind {
	case "sync":
		m.unregisterAll()
		errs := map[string]string{}
		for _, it := range req.items {
			if m.nextID < hotkeyIDBase || m.nextID >= hotkeyIDMax {
				m.nextID = hotkeyIDBase
			}
			id := m.nextID
			m.nextID++
			r, _, callErr := procRegisterHotKey.Call(0, id, uintptr(it.Mods|modNoRepeat), uintptr(it.VK))
			if r == 0 {
				errs[it.ID] = registerErrorText(callErr)
				continue
			}
			m.active[id] = it.ID
		}
		req.reply <- hkResponse{errs: errs}
	case "probe":
		r, _, callErr := procRegisterHotKey.Call(0, hotkeyProbeID, uintptr(req.mods|modNoRepeat), uintptr(req.vk))
		resp := hkResponse{}
		if r != 0 {
			procUnregisterHotKey.Call(0, hotkeyProbeID)
			resp.free = true
		} else if e, ok := callErr.(syscall.Errno); ok {
			resp.code = uint32(e)
		}
		req.reply <- resp
	}
}

func (m *HotkeyManager) unregisterAll() {
	for id := range m.active {
		procUnregisterHotKey.Call(0, id)
	}
	m.active = map[uintptr]string{}
}

func registerErrorText(err error) string {
	if e, ok := err.(syscall.Errno); ok && uint32(e) == errHotkeyAlreadyRegistered {
		return "该组合已被其他程序或系统占用"
	}
	code := uint32(0)
	if e, ok := err.(syscall.Errno); ok {
		code = uint32(e)
	}
	return fmt.Sprintf("系统拒绝注册该组合（错误码 %d）", code)
}

// Sync replaces the set of registered hotkeys and reports per-hotkey errors.
func (m *HotkeyManager) Sync(items []hkItem) map[string]string {
	reply := make(chan hkResponse, 1)
	m.reqCh <- hkRequest{kind: "sync", items: items, reply: reply}
	procPostThreadMessageW.Call(uintptr(m.tid), wmHKPoke, 0, 0)
	return (<-reply).errs
}

// Probe asks the OS whether a combination is currently free without keeping it.
func (m *HotkeyManager) Probe(mods, vk uint32) (free bool, code uint32) {
	reply := make(chan hkResponse, 1)
	m.reqCh <- hkRequest{kind: "probe", mods: mods, vk: vk, reply: reply}
	procPostThreadMessageW.Call(uintptr(m.tid), wmHKPoke, 0, 0)
	r := <-reply
	return r.free, r.code
}

// Stop terminates the hotkey thread; Windows releases its hotkeys automatically.
func (m *HotkeyManager) Stop() {
	procPostThreadMessageW.Call(uintptr(m.tid), 0x0012 /* WM_QUIT */, 0, 0)
}
