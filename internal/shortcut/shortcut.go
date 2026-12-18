// Package shortcut provides shared accelerator parsing, normalization and
// validation used by preferences and custom AI actions.
package shortcut

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

var (
	// ErrFormat reports an invalid accelerator string.
	ErrFormat = errors.New("shortcut: invalid format")
	// ErrConflict reports two actions bound to the same accelerator.
	ErrConflict = errors.New("shortcut: conflict")
)

// Normalize validates and canonicalizes an accelerator such as "Alt+D" or
// "Option+Shift+S". It requires at least one modifier and one key.
func Normalize(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: empty", ErrFormat)
	}
	parts := strings.Split(trimmed, "+")
	if len(parts) < 2 {
		return "", fmt.Errorf("%w: missing modifier", ErrFormat)
	}
	var super, ctrl, alt, shift bool
	key := ""
	for i, part := range parts {
		p := strings.TrimSpace(part)
		if p == "" {
			return "", fmt.Errorf("%w: empty part", ErrFormat)
		}
		last := i == len(parts)-1
		mod, ok := shortcutModifier(p)
		if ok && !last {
			switch mod {
			case "Super":
				super = true
			case "Ctrl":
				ctrl = true
			case "Alt":
				alt = true
			case "Shift":
				shift = true
			}
			continue
		}
		if !last {
			return "", fmt.Errorf("%w: unknown modifier", ErrFormat)
		}
		parsed, ok := normalizeShortcutKey(p)
		if !ok {
			return "", fmt.Errorf("%w: unknown key", ErrFormat)
		}
		key = parsed
	}
	if key == "" {
		return "", fmt.Errorf("%w: missing key", ErrFormat)
	}
	var mods []string
	if super {
		mods = append(mods, "Super")
	}
	if ctrl {
		mods = append(mods, "Ctrl")
	}
	if alt {
		mods = append(mods, "Alt")
	}
	if shift {
		mods = append(mods, "Shift")
	}
	if len(mods) < 1 || len(mods) > 2 {
		return "", fmt.Errorf("%w: must have 2-3 keys", ErrFormat)
	}
	mods = append(mods, key)
	return strings.Join(mods, "+"), nil
}

func shortcutModifier(token string) (string, bool) {
	switch strings.ToLower(token) {
	case "super", "cmd", "command", "meta", "mod", "commandorcontrol", "cmdorctrl":
		return "Super", true
	case "ctrl", "control":
		return "Ctrl", true
	case "alt", "option", "altgr":
		return "Alt", true
	case "shift":
		return "Shift", true
	default:
		return "", false
	}
}

var namedShortcutKeys = map[string]string{
	"space":     "Space",
	"tab":       "Tab",
	"enter":     "Enter",
	"return":    "Enter",
	"backspace": "Backspace",
	"delete":    "Delete",
	"del":       "Delete",
	"escape":    "Escape",
	"esc":       "Escape",
	"up":        "Up",
	"down":      "Down",
	"left":      "Left",
	"right":     "Right",
	"home":      "Home",
	"end":       "End",
	"pageup":    "PageUp",
	"pagedown":  "PageDown",
	"comma":     ",",
	"period":    ".",
	"slash":     "/",
	"semicolon": ";",
	"backquote": "`",
	"backtick":  "`",
	"grave":     "`",
	"minus":     "-",
	"equal":     "=",
	"plus":      "+",
}

func normalizeShortcutKey(token string) (string, bool) {
	if len([]rune(token)) == 1 {
		r := []rune(token)[0]
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return strings.ToUpper(string(r)), true
		}
		if strings.ContainsRune(",-./;=+`", r) {
			return string(r), true
		}
		return "", false
	}
	lower := strings.ToLower(token)
	if named, ok := namedShortcutKeys[lower]; ok {
		return named, true
	}
	if len(lower) >= 2 && lower[0] == 'f' {
		var n int
		if _, err := fmt.Sscanf(lower[1:], "%d", &n); err == nil && n >= 1 && n <= 24 && fmt.Sprint(n) == lower[1:] {
			return fmt.Sprintf("F%d", n), true
		}
	}
	return "", false
}
