package bridge

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
)

// ClipboardSamplePayload is the JSON returned by kairo_clipboard_sample.
type ClipboardSamplePayload struct {
	ChangeCount int64    `json:"changeCount"`
	Kind        string   `json:"kind,omitempty"`
	Text        string   `json:"text,omitempty"`
	ImageBase64 string   `json:"imageBase64,omitempty"`
	URLs        []string `json:"urls,omitempty"`
	Types       []string `json:"types,omitempty"`
	SourceApp   string   `json:"sourceApp,omitempty"`
	SourceName  string   `json:"sourceName,omitempty"`
	Internal    bool     `json:"internal,omitempty"`
	Suppressed  bool     `json:"suppressed,omitempty"`
}

// HistoryWriteRequest describes a marked clipboard write-back.
type HistoryWriteRequest struct {
	Kind        string `json:"kind"`
	Text        string `json:"text,omitempty"`
	ImageBase64 string `json:"imageBase64,omitempty"`
	URLs        []string `json:"urls,omitempty"`
}

// EncodeHistoryWritePNG builds a write request from PNG bytes.
func EncodeHistoryWritePNG(pngData []byte) HistoryWriteRequest {
	return HistoryWriteRequest{
		Kind:        "image",
		ImageBase64: base64.StdEncoding.EncodeToString(pngData),
	}
}

// DecodeSampleImageBase64 decodes the image payload (empty when absent).
func (p ClipboardSamplePayload) DecodeSampleImageBase64() []byte {
	if p.ImageBase64 == "" {
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(p.ImageBase64)
	if err != nil {
		return nil
	}
	return data
}

// ParseClipboardHistorySample parses a sample payload without retaining logs.
func ParseClipboardHistorySample(raw string) (ClipboardSamplePayload, error) {
	if raw == "" {
		return ClipboardSamplePayload{}, errors.New("clipboard history: empty sample")
	}
	var p ClipboardSamplePayload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return ClipboardSamplePayload{}, errors.New("clipboard history: invalid sample")
	}
	return p, nil
}

// HistoryPasteResult is returned by the Darwin paste-to-pid path.
type HistoryPasteResult int

const (
	// HistoryPasteOK means the target app was activated and ⌘V sent.
	HistoryPasteOK HistoryPasteResult = iota
	// HistoryPasteDegraded means no Accessibility trust; content is
	// already copied and the user must press ⌘V manually.
	HistoryPasteDegraded
	// HistoryPasteFailed is any other failure.
	HistoryPasteFailed
)

// FrontmostPIDFunc and paste seams are implemented per-platform below.
var _ = context.Background
