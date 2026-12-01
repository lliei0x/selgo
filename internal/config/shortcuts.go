package config

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

func NormalizeShortcut(text string) string {
	parts := strings.Split(strings.TrimSpace(text), "+")
	mods := map[string]bool{}
	key := ""
	for _, part := range parts {
		p := strings.ToLower(strings.TrimSpace(part))
		switch p {
		case "ctrl", "control":
			mods["Ctrl"] = true
		case "alt", "option":
			mods["Alt"] = true
		case "shift":
			mods["Shift"] = true
		case "cmd", "command", "meta", "super", "win", "windows":
			mods["Super"] = true
		default:
			if key != "" || p == "" {
				return ""
			}
			key = strings.ToUpper(p)
		}
	}
	switch key {
	case "ESC":
		key = "ESCAPE"
	case "DEL":
		key = "DELETE"
	case "INS":
		key = "INSERT"
	case "RETURN":
		key = "ENTER"
	}
	if !validShortcutKey(key) {
		return ""
	}
	var normalized []string
	for _, m := range []string{"Ctrl", "Alt", "Shift", "Super"} {
		if mods[m] {
			normalized = append(normalized, m)
		}
	}
	if len(normalized) == 0 || len(normalized) == 1 && mods["Shift"] {
		return ""
	}
	if len(normalized) == 1 && (mods["Ctrl"] || mods["Super"]) && strings.Contains("ACVXZYS", key) && len(key) == 1 {
		return ""
	}
	return strings.Join(append(normalized, key), "+")
}

func validShortcutKey(key string) bool {
	if utf8.RuneCountInString(key) == 1 {
		r, _ := utf8.DecodeRuneInString(key)
		return !unicode.IsSpace(r) && !unicode.IsControl(r)
	}
	if strings.ContainsRune(key, '|') {
		return false
	}

	if strings.Contains("|PLUS|SPACE|TAB|CAPSLOCK|NUMLOCK|SCROLLLOCK|BACKSPACE|DELETE|INSERT|ENTER|UP|DOWN|LEFT|RIGHT|HOME|END|PAGEUP|PAGEDOWN|ESCAPE|VOLUMEUP|VOLUMEDOWN|VOLUMEMUTE|MEDIANEXTTRACK|MEDIAPREVIOUSTRACK|MEDIASTOP|MEDIAPLAYPAUSE|PRINTSCREEN|NUMDEC|NUMADD|NUMSUB|NUMMULT|NUMDIV|", "|"+key+"|") {
		return true
	}
	if len(key) >= 2 && key[0] == 'F' {
		n, err := strconv.Atoi(key[1:])
		return err == nil && n >= 1 && n <= 24 && strconv.Itoa(n) == key[1:]
	}
	return len(key) == 4 && strings.HasPrefix(key, "NUM") && key[3] >= '0' && key[3] <= '9'
}
