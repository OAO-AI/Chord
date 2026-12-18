//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func isAutoStartEnabled() bool {
	h, err := regOpenKey(runKeyPath, keyQueryValue)
	if err != nil {
		return false
	}
	defer regCloseKey(h)
	v, err := regQueryValue(h, autoStartValueName)
	if err != nil || !v.Present {
		return false
	}
	return strings.TrimSpace(v.StringValue()) != ""
}

// setAutoStart writes (or removes) the per-user Run entry. The stored command
// launches Chord with --minimized so booting Windows only brings up the tray.
func setAutoStart(enabled bool) error {
	h, err := regCreateKey(runKeyPath, keyQueryValue|keySetValue)
	if err != nil {
		return fmt.Errorf("无法写入开机启动项：%w", err)
	}
	defer regCloseKey(h)
	if !enabled {
		return regSetValue(h, autoStartValueName, RegValue{})
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe = filepath.Clean(exe)
	cmd := `"` + exe + `" --minimized`
	return regSetValue(h, autoStartValueName, newRegString(cmd))
}
