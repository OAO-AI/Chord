//go:build windows

package main

import (
	"encoding/binary"
	"syscall"
	"unsafe"
)

const (
	hkeyCurrentUser = uintptr(0x80000001)
	keyQueryValue   = uint32(0x0001)
	keySetValue     = uint32(0x0002)

	regSZ = uint32(1)

	errFileNotFound = syscall.Errno(2)

	runKeyPath         = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartValueName = "Chord"
)

var (
	modAdvapi32          = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW    = modAdvapi32.NewProc("RegOpenKeyExW")
	procRegCreateKeyExW  = modAdvapi32.NewProc("RegCreateKeyExW")
	procRegQueryValueExW = modAdvapi32.NewProc("RegQueryValueExW")
	procRegSetValueExW   = modAdvapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW  = modAdvapi32.NewProc("RegDeleteValueW")
	procRegCloseKey      = modAdvapi32.NewProc("RegCloseKey")
)

// RegValue is a lossless snapshot of one registry value.
type RegValue struct {
	Present bool
	Type    uint32
	Data    []byte
}

func newRegString(s string) RegValue {
	u, _ := syscall.UTF16FromString(s) // includes NUL
	b := make([]byte, len(u)*2)
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[i*2:], c)
	}
	return RegValue{Present: true, Type: regSZ, Data: b}
}

func (v RegValue) StringValue() string {
	if !v.Present || len(v.Data) < 2 {
		return ""
	}
	u := make([]uint16, 0, len(v.Data)/2)
	for i := 0; i+1 < len(v.Data); i += 2 {
		c := binary.LittleEndian.Uint16(v.Data[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return syscall.UTF16ToString(u)
}

func regOpenKey(path string, access uint32) (uintptr, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var h uintptr
	r0, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(p)), 0, uintptr(access), uintptr(unsafe.Pointer(&h)))
	if r0 != 0 {
		return 0, syscall.Errno(r0)
	}
	return h, nil
}

func regCreateKey(path string, access uint32) (uintptr, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var h uintptr
	var disp uint32
	r0, _, _ := procRegCreateKeyExW.Call(
		hkeyCurrentUser, uintptr(unsafe.Pointer(p)), 0, 0, 0,
		uintptr(access), 0,
		uintptr(unsafe.Pointer(&h)), uintptr(unsafe.Pointer(&disp)),
	)
	if r0 != 0 {
		return 0, syscall.Errno(r0)
	}
	return h, nil
}

func regCloseKey(h uintptr) {
	if h != 0 {
		procRegCloseKey.Call(h)
	}
}

func regQueryValue(h uintptr, name string) (RegValue, error) {
	np, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return RegValue{}, err
	}
	var typ, size uint32
	r0, _, _ := procRegQueryValueExW.Call(h, uintptr(unsafe.Pointer(np)), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&size)))
	if r0 == uintptr(errFileNotFound) {
		return RegValue{}, nil
	}
	if r0 != 0 && r0 != 234 { // ERROR_MORE_DATA
		return RegValue{}, syscall.Errno(r0)
	}
	buf := make([]byte, size)
	if size > 0 {
		r0, _, _ = procRegQueryValueExW.Call(h, uintptr(unsafe.Pointer(np)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
		if r0 != 0 && r0 != 234 {
			return RegValue{}, syscall.Errno(r0)
		}
		if int(size) < len(buf) {
			buf = buf[:size]
		}
	}
	return RegValue{Present: true, Type: typ, Data: buf}, nil
}

func regSetValue(h uintptr, name string, val RegValue) error {
	np, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	if !val.Present {
		r0, _, _ := procRegDeleteValueW.Call(h, uintptr(unsafe.Pointer(np)))
		if r0 != 0 && r0 != uintptr(errFileNotFound) {
			return syscall.Errno(r0)
		}
		return nil
	}
	var ptr uintptr
	if len(val.Data) > 0 {
		ptr = uintptr(unsafe.Pointer(&val.Data[0]))
	}
	r0, _, _ := procRegSetValueExW.Call(h, uintptr(unsafe.Pointer(np)), 0, uintptr(val.Type), ptr, uintptr(len(val.Data)))
	if r0 != 0 {
		return syscall.Errno(r0)
	}
	return nil
}
