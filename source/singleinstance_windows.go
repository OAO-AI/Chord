//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	modKernel32          = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW     = modKernel32.NewProc("CreateMutexW")
	procCloseHandle      = modKernel32.NewProc("CloseHandle")
	procGetModuleHandleW = modKernel32.NewProc("GetModuleHandleW")
	modUser32            = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW      = modUser32.NewProc("MessageBoxW")
	singleMutexHandle    uintptr
)

const errorAlreadyExists = syscall.Errno(183)

// acquireSingleInstance returns (true, nil) when this process owns the
// per-session mutex, or (false, nil) when another Chord is already running.
func acquireSingleInstance() (bool, error) {
	name, err := syscall.UTF16PtrFromString(`Local\ChordPortableAppSingletonV1`)
	if err != nil {
		return false, err
	}
	h, _, lastErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return false, lastErr
	}
	if lastErr == errorAlreadyExists {
		procCloseHandle.Call(h)
		return false, nil
	}
	singleMutexHandle = h
	return true, nil
}

func fatalDialog(msg string) {
	text, _ := syscall.UTF16PtrFromString(msg)
	title, _ := syscall.UTF16PtrFromString("Chord")
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x10)
}
