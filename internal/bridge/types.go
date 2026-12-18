package bridge

import (
	"errors"
	"image"
)

// ErrAccessibilityDenied reports that macOS Accessibility permission is not granted.
var ErrAccessibilityDenied = errors.New("accessibility permission denied")

// CaptureFrame is a single display capture in physical pixels.
type CaptureFrame struct {
	Image       *image.NRGBA
	DisplayID   uint32
	ScaleFactor float64
}

// Width returns the physical width in pixels.
func (f CaptureFrame) Width() int {
	if f.Image == nil {
		return 0
	}
	return f.Image.Rect.Dx()
}

// Height returns the physical height in pixels.
func (f CaptureFrame) Height() int {
	if f.Image == nil {
		return 0
	}
	return f.Image.Rect.Dy()
}

// OCRBlock is one recognized text line with Vision normalized coordinates
// (origin bottom-left).
type OCRBlock struct {
	Text       string  `json:"text"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	W          float64 `json:"w"`
	H          float64 `json:"h"`
	Confidence float64 `json:"confidence"`
}

// OCRResult is the structured output of Apple Vision recognition.
type OCRResult struct {
	Blocks     []OCRBlock `json:"blocks"`
	Barcodes   []string   `json:"barcodes"`
	CodeBounds []OCRBlock `json:"codeBounds"`
}

// WindowInfo describes one visible normal-layer macOS window in logical screen
// coordinates (CGWindowList top-left origin).
type WindowInfo struct {
	WindowID int     `json:"windowID"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	Layer    int     `json:"layer"`
}

// PermissionState reports macOS privacy permissions for the current process.
type PermissionState struct {
	ScreenRecording bool `json:"screenRecording"`
	Accessibility   bool `json:"accessibility"`
}

// ClipboardSnapshot is a process-local snapshot used to restore the system
// clipboard after the fallback copy gesture. Its contents must never be logged.
type ClipboardSnapshot struct {
	ChangeCount int    `json:"changeCount"`
	Text        string `json:"text,omitempty"`
	ImageBase64 string `json:"imageBase64,omitempty"`
}
