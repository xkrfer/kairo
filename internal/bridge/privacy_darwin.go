//go:build darwin

package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"runtime"
	"unsafe"
)

type nativePrivacyScanFunc func(rgba unsafe.Pointer, width, height int32, outJSON, outError unsafe.Pointer) int32
type nativePrivacySemanticFunc func(linesJSON, outJSON, outError unsafe.Pointer) int32

// ScanPrivacy runs Pass 1 of Kairo's on-device privacy pipeline:
// Vision OCR with per-rune boxes, barcodes, human faces, and offline NLTagger.
func ScanPrivacy(ctx context.Context, img *image.NRGBA) (PrivacyScanResult, error) {
	if err := ctx.Err(); err != nil {
		return PrivacyScanResult{}, err
	}
	if img == nil || img.Rect.Empty() {
		return PrivacyScanResult{}, errors.New("privacy scan failed: empty image")
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return PrivacyScanResult{}, err
	}
	tight := tightNRGBA(img)
	w := tight.Rect.Dx()
	h := tight.Rect.Dy()
	data := tight.Pix
	var outJSON unsafe.Pointer
	var errPtr unsafe.Pointer
	rc := lib.privacyScan(
		unsafe.Pointer(&data[0]),
		int32(w),
		int32(h),
		unsafe.Pointer(&outJSON),
		unsafe.Pointer(&errPtr),
	)
	runtime.KeepAlive(tight)
	if errPtr != nil {
		return PrivacyScanResult{}, takeNativeError(lib, errPtr)
	}
	if rc != 0 {
		return PrivacyScanResult{}, errors.New("privacy scan failed")
	}
	if outJSON == nil {
		return PrivacyScanResult{}, errors.New("privacy scan failed: empty result")
	}
	raw := takeCString(lib, outJSON)
	var result PrivacyScanResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return PrivacyScanResult{}, errors.New("privacy scan failed: invalid response")
	}
	return result, nil
}

// ScanPrivacySemantic runs Pass 2 on-device semantic NER (macOS 26 FoundationModels)
// over extracted OCR lines. Returns Available=false with empty hits when unsupported.
func ScanPrivacySemantic(ctx context.Context, lines []PrivacySemanticLineInput) (PrivacySemanticResult, error) {
	if err := ctx.Err(); err != nil {
		return PrivacySemanticResult{}, err
	}
	if len(lines) == 0 {
		return PrivacySemanticResult{}, nil
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return PrivacySemanticResult{}, err
	}
	payload, err := json.Marshal(lines)
	if err != nil {
		return PrivacySemanticResult{}, err
	}
	buf := make([]byte, len(payload)+1)
	copy(buf, payload)
	var outJSON unsafe.Pointer
	var errPtr unsafe.Pointer
	rc := lib.privacySemantic(
		unsafe.Pointer(&buf[0]),
		unsafe.Pointer(&outJSON),
		unsafe.Pointer(&errPtr),
	)
	runtime.KeepAlive(buf)
	if errPtr != nil {
		return PrivacySemanticResult{}, takeNativeError(lib, errPtr)
	}
	if rc != 0 {
		return PrivacySemanticResult{}, errors.New("privacy semantic scan failed")
	}
	if outJSON == nil {
		return PrivacySemanticResult{}, nil
	}
	raw := takeCString(lib, outJSON)
	var result PrivacySemanticResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return PrivacySemanticResult{}, errors.New("privacy semantic scan failed: invalid response")
	}
	return result, nil
}
