package app

import (
	"fmt"

	"github.com/xkrfer/kairo/internal/shortcut"
)

var (
	// ErrShortcutFormat reports an invalid accelerator string.
	ErrShortcutFormat = shortcut.ErrFormat
	// ErrShortcutConflict reports two actions bound to the same accelerator.
	ErrShortcutConflict = shortcut.ErrConflict
)

// ShortcutField names one configurable accelerator field.
type ShortcutField string

const (
	ShortcutCapture             ShortcutField = "capture"
	ShortcutOCR                 ShortcutField = "ocr"
	ShortcutScreenshotTranslate ShortcutField = "screenshotTranslate"
	ShortcutSilentOCR           ShortcutField = "silentOCR"
	ShortcutGrabTranslate       ShortcutField = "grabTranslate"
	ShortcutScreenshotAI        ShortcutField = "screenshotAI"
	ShortcutPinFromClipboard    ShortcutField = "pinFromClipboard"
	ShortcutTogglePins          ShortcutField = "togglePins"
	ShortcutClipboardHistory    ShortcutField = "clipboardHistory"
	ShortcutLongShot            ShortcutField = "longShot"
	ShortcutRecordArea          ShortcutField = "recordArea"
	ShortcutShelf               ShortcutField = "shelf"
	ShortcutManualTranslation   ShortcutField = "manualTranslation"
	ShortcutLivePin             ShortcutField = "livePin"
	ShortcutLivePinWindow       ShortcutField = "livePinWindow"
	ShortcutLivePinDisplay      ShortcutField = "livePinDisplay"
)

// ShortcutFieldOrder lists all shortcut fields in UI order.
var ShortcutFieldOrder = []ShortcutField{
	ShortcutCapture,
	ShortcutPinFromClipboard,
	ShortcutOCR,
	ShortcutRecordArea,
	ShortcutClipboardHistory,
	ShortcutShelf,
	ShortcutScreenshotTranslate,
	ShortcutGrabTranslate,
	ShortcutSilentOCR,
	ShortcutScreenshotAI,
	ShortcutTogglePins,
	ShortcutLongShot,
	ShortcutManualTranslation,
	ShortcutLivePin,
	ShortcutLivePinWindow,
	ShortcutLivePinDisplay,
}

func (field ShortcutField) Optional() bool { return DefaultShortcuts().Value(field) == "" }

// ShortcutValue returns the configured accelerator for field.
func (s ShortcutConfig) Value(field ShortcutField) string {
	switch field {
	case ShortcutCapture:
		return s.Capture
	case ShortcutOCR:
		return s.OCR
	case ShortcutScreenshotTranslate:
		return s.ScreenshotTranslate
	case ShortcutSilentOCR:
		return s.SilentOCR
	case ShortcutGrabTranslate:
		return s.GrabTranslate
	case ShortcutScreenshotAI:
		return s.ScreenshotAI
	case ShortcutPinFromClipboard:
		return s.PinFromClipboard
	case ShortcutTogglePins:
		return s.TogglePins
	case ShortcutClipboardHistory:
		return s.ClipboardHistory
	case ShortcutLongShot:
		return s.LongShot
	case ShortcutRecordArea:
		return s.RecordArea
	case ShortcutShelf:
		return s.Shelf
	case ShortcutManualTranslation:
		return s.ManualTranslation
	case ShortcutLivePin:
		return s.LivePin
	case ShortcutLivePinWindow:
		return s.LivePinWindow
	case ShortcutLivePinDisplay:
		return s.LivePinDisplay
	default:
		return ""
	}
}

// Set updates the accelerator for field.
func (s *ShortcutConfig) Set(field ShortcutField, value string) {
	switch field {
	case ShortcutCapture:
		s.Capture = value
	case ShortcutOCR:
		s.OCR = value
	case ShortcutScreenshotTranslate:
		s.ScreenshotTranslate = value
	case ShortcutSilentOCR:
		s.SilentOCR = value
	case ShortcutGrabTranslate:
		s.GrabTranslate = value
	case ShortcutScreenshotAI:
		s.ScreenshotAI = value
	case ShortcutPinFromClipboard:
		s.PinFromClipboard = value
	case ShortcutTogglePins:
		s.TogglePins = value
	case ShortcutClipboardHistory:
		s.ClipboardHistory = value
	case ShortcutLongShot:
		s.LongShot = value
	case ShortcutRecordArea:
		s.RecordArea = value
	case ShortcutShelf:
		s.Shelf = value
	case ShortcutManualTranslation:
		s.ManualTranslation = value
	case ShortcutLivePin:
		s.LivePin = value
	case ShortcutLivePinWindow:
		s.LivePinWindow = value
	case ShortcutLivePinDisplay:
		s.LivePinDisplay = value
	}
}

// NormalizeShortcut validates and canonicalizes an accelerator such as
// "Alt+D" or "Option+Shift+S". It requires at least one modifier and one key.
func NormalizeShortcut(raw string) (string, error) {
	return shortcut.Normalize(raw)
}

// NormalizeShortcuts validates and normalizes every field in a ShortcutConfig.
func NormalizeShortcuts(sc ShortcutConfig) (ShortcutConfig, error) {
	var out ShortcutConfig
	seen := make(map[string]ShortcutField)
	for _, field := range ShortcutFieldOrder {
		if field.Optional() && sc.Value(field) == "" {
			continue
		}
		value, err := NormalizeShortcut(sc.Value(field))
		if err != nil {
			return ShortcutConfig{}, fmt.Errorf("%w: %s", ErrShortcutFormat, field)
		}
		if prev, ok := seen[value]; ok {
			return ShortcutConfig{}, fmt.Errorf("%w: %s and %s use %s", ErrShortcutConflict, prev, field, value)
		}
		seen[value] = field
		out.Set(field, value)
	}
	return out, nil
}

// ValidateShortcuts reports format or conflict errors without returning a
// normalized config.
func ValidateShortcuts(sc ShortcutConfig) error {
	_, err := NormalizeShortcuts(sc)
	return err
}

// FindShortcutConflict returns the two fields sharing an accelerator, if any.
func FindShortcutConflict(sc ShortcutConfig) (ShortcutField, ShortcutField, bool) {
	seen := make(map[string]ShortcutField)
	for _, field := range ShortcutFieldOrder {
		value, err := NormalizeShortcut(sc.Value(field))
		if err != nil {
			continue
		}
		if prev, ok := seen[value]; ok {
			return prev, field, true
		}
		seen[value] = field
	}
	return "", "", false
}
