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
	ShortcutScreenshotTranslate ShortcutField = "screenshotTranslate"
	ShortcutSilentOCR           ShortcutField = "silentOCR"
	ShortcutGrabTranslate       ShortcutField = "grabTranslate"
	ShortcutScreenshotAI        ShortcutField = "screenshotAI"
	ShortcutPinFromClipboard    ShortcutField = "pinFromClipboard"
	ShortcutTogglePins          ShortcutField = "togglePins"
	ShortcutRepeat              ShortcutField = "repeat"
	ShortcutLongShot            ShortcutField = "longShot"
	ShortcutRecordArea          ShortcutField = "recordArea"
	ShortcutShelf               ShortcutField = "shelf"
	ShortcutManualTranslation   ShortcutField = "manualTranslation"
	ShortcutDelay               ShortcutField = "delay"
	ShortcutFullScreen          ShortcutField = "fullScreen"
	ShortcutCaptions            ShortcutField = "captions"
	ShortcutCaptionPause        ShortcutField = "captionPause"
	ShortcutCaptionLock         ShortcutField = "captionLock"
	ShortcutCaptionMode         ShortcutField = "captionMode"
)

// ShortcutFieldOrder lists all shortcut fields in UI order.
var ShortcutFieldOrder = []ShortcutField{
	ShortcutCapture,
	ShortcutScreenshotTranslate,
	ShortcutGrabTranslate,
	ShortcutSilentOCR,
	ShortcutScreenshotAI,
	ShortcutPinFromClipboard,
	ShortcutTogglePins,
	ShortcutRepeat, ShortcutLongShot, ShortcutRecordArea, ShortcutShelf, ShortcutManualTranslation, ShortcutDelay, ShortcutFullScreen,
	ShortcutCaptions, ShortcutCaptionPause, ShortcutCaptionLock, ShortcutCaptionMode,
}

func (field ShortcutField) Optional() bool { return DefaultShortcuts().Value(field) == "" }

// ShortcutValue returns the configured accelerator for field.
func (s ShortcutConfig) Value(field ShortcutField) string {
	switch field {
	case ShortcutCapture:
		return s.Capture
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
	case ShortcutRepeat:
		return s.Repeat
	case ShortcutLongShot:
		return s.LongShot
	case ShortcutRecordArea:
		return s.RecordArea
	case ShortcutShelf:
		return s.Shelf
	case ShortcutManualTranslation:
		return s.ManualTranslation
	case ShortcutDelay:
		return s.Delay
	case ShortcutFullScreen:
		return s.FullScreen
	case ShortcutCaptions:
		return s.Captions
	case ShortcutCaptionPause:
		return s.CaptionPause
	case ShortcutCaptionLock:
		return s.CaptionLock
	case ShortcutCaptionMode:
		return s.CaptionMode
	default:
		return ""
	}
}

// Set updates the accelerator for field.
func (s *ShortcutConfig) Set(field ShortcutField, value string) {
	switch field {
	case ShortcutCapture:
		s.Capture = value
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
	case ShortcutRepeat:
		s.Repeat = value
	case ShortcutLongShot:
		s.LongShot = value
	case ShortcutRecordArea:
		s.RecordArea = value
	case ShortcutShelf:
		s.Shelf = value
	case ShortcutManualTranslation:
		s.ManualTranslation = value
	case ShortcutDelay:
		s.Delay = value
	case ShortcutFullScreen:
		s.FullScreen = value
	case ShortcutCaptions:
		s.Captions = value
	case ShortcutCaptionPause:
		s.CaptionPause = value
	case ShortcutCaptionLock:
		s.CaptionLock = value
	case ShortcutCaptionMode:
		s.CaptionMode = value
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
