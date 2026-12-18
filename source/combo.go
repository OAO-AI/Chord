package main

import (
	"fmt"
	"strings"
)

// RegisterHotKey modifier flags (winuser.h).
const (
	modAlt      = 0x0001
	modCtrl     = 0x0002
	modShift    = 0x0004
	modWin      = 0x0008
	modNoRepeat = 0x4000
)

// Combo is a normalized global hotkey: modifier flags plus exactly one key.
type Combo struct {
	Mods uint32
	VK   uint32
}

var (
	keyNameToVK  = map[string]uint32{}
	keyLowerToCa = map[string]string{}
	vkToKeyName  = map[uint32]string{}
)

func init() {
	for c := 'A'; c <= 'Z'; c++ {
		keyNameToVK[string(c)] = uint32(c)
	}
	for d := '0'; d <= '9'; d++ {
		keyNameToVK[string(d)] = uint32(d)
	}
	for i := 1; i <= 24; i++ {
		keyNameToVK[fmt.Sprintf("F%d", i)] = uint32(0x6F + i)
	}
	for i := 0; i <= 9; i++ {
		keyNameToVK[fmt.Sprintf("Numpad%d", i)] = uint32(0x60 + i)
	}
	special := map[string]uint32{
		"Space": 0x20, "Tab": 0x09, "Enter": 0x0D, "Backspace": 0x08, "Escape": 0x1B,
		"Delete": 0x2E, "Insert": 0x2D, "Home": 0x24, "End": 0x23,
		"PageUp": 0x21, "PageDown": 0x22, "Left": 0x25, "Up": 0x26, "Right": 0x27, "Down": 0x28,
		"Pause":    0x13,
		"Multiply": 0x6A, "Add": 0x6B, "Subtract": 0x6D, "Decimal": 0x6E, "Divide": 0x6F,
	}
	for k, v := range special {
		keyNameToVK[k] = v
	}
	for k, v := range keyNameToVK {
		keyLowerToCa[strings.ToLower(k)] = k
		vkToKeyName[v] = k
	}
}

// ParseCombo parses a canonical or loosely written combination such as
// "Ctrl+Alt+K" or "alt + shift + f1" and returns the normalized form.
func ParseCombo(raw string) (Combo, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Combo{}, fmt.Errorf("请先录制一个快捷键组合")
	}
	var mods, vk uint32
	for _, part := range strings.Split(s, "+") {
		p := strings.TrimSpace(part)
		if p == "" {
			return Combo{}, fmt.Errorf("快捷键格式无效：%s", raw)
		}
		switch strings.ToLower(p) {
		case "ctrl", "control":
			mods |= modCtrl
			continue
		case "alt":
			mods |= modAlt
			continue
		case "shift":
			mods |= modShift
			continue
		case "win", "windows", "super":
			mods |= modWin
			continue
		}
		canon, ok := keyLowerToCa[strings.ToLower(p)]
		if !ok {
			return Combo{}, fmt.Errorf("不支持的按键：%s", p)
		}
		if vk != 0 {
			return Combo{}, fmt.Errorf("一个快捷键只能包含一个主键")
		}
		vk = keyNameToVK[canon]
	}
	c := Combo{Mods: mods, VK: vk}
	if err := c.Validate(); err != nil {
		return Combo{}, err
	}
	return c, nil
}

// Validate checks that the combination can be registered as a global hotkey.
func (c Combo) Validate() error {
	if c.VK == 0 {
		return fmt.Errorf("快捷键缺少主键")
	}
	mods := c.Mods & (modCtrl | modAlt | modShift | modWin)
	isFKey := c.VK >= 0x70 && c.VK <= 0x87
	if mods == 0 && !isFKey {
		return fmt.Errorf("全局快捷键需要至少包含 Ctrl、Alt、Shift 或 Win 之一（单独的 F1–F24 除外）")
	}
	if mods == modCtrl|modAlt && c.VK == 0x2E {
		return fmt.Errorf("Ctrl+Alt+Del 是系统保留组合，无法注册")
	}
	return nil
}

// String returns the canonical text form, e.g. "Ctrl+Alt+K".
func (c Combo) String() string {
	parts := make([]string, 0, 5)
	if c.Mods&modCtrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if c.Mods&modAlt != 0 {
		parts = append(parts, "Alt")
	}
	if c.Mods&modShift != 0 {
		parts = append(parts, "Shift")
	}
	if c.Mods&modWin != 0 {
		parts = append(parts, "Win")
	}
	key := vkToKeyName[c.VK]
	if key == "" {
		key = fmt.Sprintf("VK%02X", c.VK)
	}
	parts = append(parts, key)
	return strings.Join(parts, "+")
}

// ComboParts splits a canonical combo into display labels for keycaps.
func ComboParts(combo string) []string {
	return strings.Split(combo, "+")
}
