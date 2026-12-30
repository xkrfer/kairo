//go:build darwin

package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

type nativeCaptureDisplayFunc func(displayID uint32, outWidth, outHeight, outScale, outError unsafe.Pointer) unsafe.Pointer
type nativeFreeBufferFunc func(ptr unsafe.Pointer)
type nativeFreeStringFunc func(ptr unsafe.Pointer)
type nativeOCRRecognizeFunc func(rgba unsafe.Pointer, width, height int32, outJSON, outError unsafe.Pointer) int32
type nativeCopySelectedTextFunc func(outError, outID unsafe.Pointer) unsafe.Pointer
type nativePermissionStatusFunc func(outError unsafe.Pointer) unsafe.Pointer
type nativeOpenPermissionSettingsFunc func(kind int32) int32
type nativeSendCopyFunc func() int32
type nativeClipboardChangeCountFunc func() int64
type nativeClipboardSnapshotFunc func(outError unsafe.Pointer) unsafe.Pointer
type nativeClipboardRestoreFunc func(json string) int32
type nativeClipboardWriteTextFunc func(text unsafe.Pointer) int32
type nativeClipboardWritePNGFunc func(rgba unsafe.Pointer, width, height int32) int32
type nativeSystemLocaleFunc func() unsafe.Pointer
type nativePreferredScrollerStyleFunc func() int32
type nativeListWindowsFunc func(outError unsafe.Pointer) unsafe.Pointer
type nativeClipboardReadPNGFunc func(outWidth, outHeight, outError unsafe.Pointer) unsafe.Pointer
type nativeTTSSpeakFunc func(text, language unsafe.Pointer) int32
type nativeTTSSpeakRateFunc func(text, language unsafe.Pointer, speed float32) int32
type nativeTTSStopFunc func() int32
type nativeOpenURLFunc func(url unsafe.Pointer) int32
type nativeKeychainSetFunc func(account, value unsafe.Pointer) int32
type nativeKeychainGetFunc func(account unsafe.Pointer, outError unsafe.Pointer) unsafe.Pointer
type nativeKeychainDeleteFunc func(account unsafe.Pointer) int32
type nativePickImageFilesFunc func(outError unsafe.Pointer) unsafe.Pointer
type nativeLoginItemStatusFunc func() int32
type nativeLoginItemSetFunc func(enabled int32) int32
type nativeTranslateTextFunc func(text, sourceLang, targetLang, outError unsafe.Pointer) unsafe.Pointer
type nativeAXElementRectAtFunc func(x, y float64, outX, outY, outW, outH unsafe.Pointer) int32
type nativeSaveImagePanelFunc func(defaultName, defaultDir, outError unsafe.Pointer) unsafe.Pointer
type nativePickDirectoryFunc func(defaultDir, outError unsafe.Pointer) unsafe.Pointer
type nativeRevealInFinderFunc func(path unsafe.Pointer) int32

type nativeLibrary struct {
	clipboardSampleHistory   func(unsafe.Pointer) unsafe.Pointer
	clipboardSuppressHistory func(int32)
	clipboardSyncBaseline    func(int64)
	clipboardWriteHistory    func(unsafe.Pointer) int32
	frontmostPID             func() int32
	pasteToPID               func(int32) int32
	handle                   uintptr

	captureDisplay         nativeCaptureDisplayFunc
	recordArea             func(uint32, int32, int32, int32, int32, float64, int32, uintptr, string)
	setRecordingExported   func(uintptr)
	openFile               func(unsafe.Pointer) int32
	focusRecording         func() int32
	readImageFile          func(string, int, *int32, *int32) unsafe.Pointer
	captureWindow          func(uint32, float64, float64, int32, *int32, *int32) unsafe.Pointer
	captureScrollFrame     nativeCaptureDisplayFunc
	freeBuffer             nativeFreeBufferFunc
	freeString             nativeFreeStringFunc
	ocrRecognize           nativeOCRRecognizeFunc
	ocrCode                nativeOCRRecognizeFunc
	ocrBarcodes            nativeOCRRecognizeFunc
	ocrWarmup              func()
	copySelectedText       nativeCopySelectedTextFunc
	replaceSelection       func(uint64, unsafe.Pointer, unsafe.Pointer) int32
	permissionStatus       nativePermissionStatusFunc
	openPermissionSettings nativeOpenPermissionSettingsFunc
	sendCopy               nativeSendCopyFunc
	clipboardChangeCount   nativeClipboardChangeCountFunc
	clipboardSnapshot      nativeClipboardSnapshotFunc
	clipboardRestore       nativeClipboardRestoreFunc
	clipboardWriteText     nativeClipboardWriteTextFunc
	clipboardWritePNG      nativeClipboardWritePNGFunc
	clipboardProjection    func(string)
	systemLocale           nativeSystemLocaleFunc
	preferredScrollerStyle nativePreferredScrollerStyleFunc
	listWindows            nativeListWindowsFunc
	clipboardReadPNG       nativeClipboardReadPNGFunc
	ttsSpeak               nativeTTSSpeakFunc
	ttsSpeakRate           nativeTTSSpeakRateFunc
	ttsStop                nativeTTSStopFunc
	ttsSpeaking            func() int32
	speechCreate           func() uintptr
	speechWrite            func(uintptr, unsafe.Pointer, int32, int32) int32
	speechSetSpeed         func(uintptr, float32)
	speechPending          func(uintptr) int32
	speechClose            func(uintptr)
	openURL                nativeOpenURLFunc
	keychainSet            nativeKeychainSetFunc
	keychainGet            nativeKeychainGetFunc
	keychainDelete         nativeKeychainDeleteFunc
	pickImageFiles         nativePickImageFilesFunc
	loginItemStatus        nativeLoginItemStatusFunc
	loginItemSet           nativeLoginItemSetFunc
	loginItemMigrate       nativeLoginItemSetFunc
	loginItemOpenSettings  func()
	translateText          nativeTranslateTextFunc
	dictionaryLookup       func(unsafe.Pointer) unsafe.Pointer
	textLanguage           func(unsafe.Pointer) unsafe.Pointer
	axElementRectAt        nativeAXElementRectAtFunc
	saveImagePanel         nativeSaveImagePanelFunc
	encodeHEIC             func(unsafe.Pointer, int32, int32, int32, *int) unsafe.Pointer
	pickDirectory          nativePickDirectoryFunc
	revealInFinder         nativeRevealInFinderFunc
	captureSession         func(uintptr)
	showCopyToast          func(uint32, string)
	showWarningToast       func(uint32, string)
	scrollOutline          func(uintptr, float64, float64, float64, float64)
	scrollStep             func(uint32, float64, float64, int32, int32) int32
}

var (
	nativeOnce sync.Once
	nativeLib  *nativeLibrary
	nativeErr  error
)

func loadNativeLibrary() (*nativeLibrary, error) {
	nativeOnce.Do(func() {
		path, err := FindNativeLibrary()
		if err != nil {
			nativeErr = err
			return
		}
		handle, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			nativeErr = fmt.Errorf("bridge: load %s: %w", filepath.Base(path), err)
			return
		}
		lib := &nativeLibrary{handle: handle}
		if err := bindNativeSymbols(lib, handle); err != nil {
			_ = purego.Dlclose(handle)
			nativeErr = err
			return
		}
		nativeLib = lib
	})
	return nativeLib, nativeErr
}

func bindNativeSymbols(lib *nativeLibrary, handle uintptr) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("bridge: missing native export: %v", r)
		}
	}()
	purego.RegisterLibFunc(&lib.captureDisplay, handle, "kairo_capture_display")
	purego.RegisterLibFunc(&lib.recordArea, handle, "kairo_record_area_configured")
	purego.RegisterLibFunc(&lib.focusRecording, handle, "kairo_focus_recording")
	purego.RegisterLibFunc(&lib.scrollStep, handle, "kairo_scroll_step")
	purego.RegisterLibFunc(&lib.readImageFile, handle, "kairo_read_image_file")
	purego.RegisterLibFunc(&lib.captureWindow, handle, "kairo_capture_window")
	purego.RegisterLibFunc(&lib.captureScrollFrame, handle, "kairo_capture_scroll_frame")
	purego.RegisterLibFunc(&lib.freeBuffer, handle, "kairo_free_buffer")
	purego.RegisterLibFunc(&lib.freeString, handle, "kairo_free_string")
	purego.RegisterLibFunc(&lib.ocrRecognize, handle, "kairo_ocr_recognize")
	purego.RegisterLibFunc(&lib.ocrCode, handle, "kairo_ocr_code")
	purego.RegisterLibFunc(&lib.copySelectedText, handle, "kairo_read_selection")
	purego.RegisterLibFunc(&lib.replaceSelection, handle, "kairo_replace_selection")
	purego.RegisterLibFunc(&lib.permissionStatus, handle, "kairo_permission_status")
	purego.RegisterLibFunc(&lib.openPermissionSettings, handle, "kairo_open_permission_settings")
	purego.RegisterLibFunc(&lib.sendCopy, handle, "kairo_send_copy")
	purego.RegisterLibFunc(&lib.clipboardChangeCount, handle, "kairo_clipboard_change_count")
	purego.RegisterLibFunc(&lib.clipboardSnapshot, handle, "kairo_clipboard_snapshot")
	purego.RegisterLibFunc(&lib.clipboardRestore, handle, "kairo_clipboard_restore")
	purego.RegisterLibFunc(&lib.clipboardWriteText, handle, "kairo_clipboard_write_text")
	purego.RegisterLibFunc(&lib.clipboardWritePNG, handle, "kairo_clipboard_write_png")
	purego.RegisterLibFunc(&lib.clipboardProjection, handle, "kairo_clipboard_projection")
	purego.RegisterLibFunc(&lib.clipboardSampleHistory, handle, "kairo_clipboard_sample")
	purego.RegisterLibFunc(&lib.clipboardSuppressHistory, handle, "kairo_clipboard_suppress")
	purego.RegisterLibFunc(&lib.clipboardSyncBaseline, handle, "kairo_clipboard_sync_baseline")
	purego.RegisterLibFunc(&lib.clipboardWriteHistory, handle, "kairo_clip_history_write")
	purego.RegisterLibFunc(&lib.frontmostPID, handle, "kairo_frontmost_pid")
	purego.RegisterLibFunc(&lib.pasteToPID, handle, "kairo_paste_to_pid")
	purego.RegisterLibFunc(&lib.systemLocale, handle, "kairo_system_locale")
	purego.RegisterLibFunc(&lib.preferredScrollerStyle, handle, "kairo_preferred_scroller_style")
	purego.RegisterLibFunc(&lib.listWindows, handle, "kairo_list_windows")
	purego.RegisterLibFunc(&lib.clipboardReadPNG, handle, "kairo_clipboard_read_png")
	purego.RegisterLibFunc(&lib.ttsSpeak, handle, "kairo_tts_speak")
	purego.RegisterLibFunc(&lib.ttsStop, handle, "kairo_tts_stop")
	purego.RegisterLibFunc(&lib.ttsSpeaking, handle, "kairo_tts_speaking")
	purego.RegisterLibFunc(&lib.openURL, handle, "kairo_open_url")
	purego.RegisterLibFunc(&lib.keychainSet, handle, "kairo_keychain_set")
	purego.RegisterLibFunc(&lib.keychainGet, handle, "kairo_keychain_get")
	purego.RegisterLibFunc(&lib.keychainDelete, handle, "kairo_keychain_delete")
	purego.RegisterLibFunc(&lib.pickImageFiles, handle, "kairo_pick_image_files")
	purego.RegisterLibFunc(&lib.loginItemStatus, handle, "kairo_login_item_status")
	purego.RegisterLibFunc(&lib.loginItemSet, handle, "kairo_login_item_set")
	purego.RegisterLibFunc(&lib.loginItemMigrate, handle, "kairo_login_item_migrate")
	purego.RegisterLibFunc(&lib.loginItemOpenSettings, handle, "kairo_login_item_open_settings")
	purego.RegisterLibFunc(&lib.translateText, handle, "kairo_translate_text")
	purego.RegisterLibFunc(&lib.dictionaryLookup, handle, "kairo_dictionary_lookup")
	purego.RegisterLibFunc(&lib.textLanguage, handle, "kairo_text_language")
	purego.RegisterLibFunc(&lib.axElementRectAt, handle, "kairo_ax_element_rect_at")
	purego.RegisterLibFunc(&lib.saveImagePanel, handle, "kairo_save_image_panel")
	purego.RegisterLibFunc(&lib.encodeHEIC, handle, "kairo_encode_heic")
	purego.RegisterLibFunc(&lib.pickDirectory, handle, "kairo_pick_directory")
	purego.RegisterLibFunc(&lib.revealInFinder, handle, "kairo_reveal_in_finder")
	purego.RegisterLibFunc(&lib.captureSession, handle, "kairo_capture_session")
	purego.RegisterLibFunc(&lib.showCopyToast, handle, "kairo_show_copy_toast")
	purego.RegisterLibFunc(&lib.showWarningToast, handle, "kairo_show_warning_toast")
	purego.RegisterLibFunc(&lib.scrollOutline, handle, "kairo_scroll_outline")
	// Optional newer exports are registered defensively so older dylibs still load.
	registerOptional := func(fn any, name string) {
		defer func() { _ = recover() }()
		purego.RegisterLibFunc(fn, handle, name)
	}
	registerOptional(&lib.setRecordingExported, "kairo_set_recording_exported_callback")
	registerOptional(&lib.openFile, "kairo_open_file")
	registerOptional(&lib.ocrBarcodes, "kairo_ocr_barcodes")
	registerOptional(&lib.ocrWarmup, "kairo_ocr_warmup")
	registerOptional(&lib.ttsSpeakRate, "kairo_tts_speak_rate")
	registerOptional(&lib.speechCreate, "kairo_speech_create")
	registerOptional(&lib.speechWrite, "kairo_speech_write")
	registerOptional(&lib.speechSetSpeed, "kairo_speech_set_speed")
	registerOptional(&lib.speechPending, "kairo_speech_pending")
	registerOptional(&lib.speechClose, "kairo_speech_close")
	return nil
}

// FindNativeLibrary resolves libkairo_macos.dylib using KAIRO_NATIVE_LIB,
// the app bundle's Frameworks directory, local Swift build outputs and @rpath.
func FindNativeLibrary() (string, error) {
	execDir := ""
	if exe, err := os.Executable(); err == nil {
		execDir = filepath.Dir(exe)
	}
	cwd, _ := os.Getwd()
	return findNativeLibrary(os.Getenv("KAIRO_NATIVE_LIB"), execDir, cwd)
}

func findNativeLibrary(envPath, execDir, cwd string) (string, error) {
	candidates := libraryCandidates(envPath, execDir, cwd)
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if candidate == "@rpath/libkairo_macos.dylib" || candidate == "libkairo_macos.dylib" {
			return candidate, nil
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", errors.New("bridge: libkairo_macos.dylib not found; run make native or set KAIRO_NATIVE_LIB")
}

func libraryCandidates(envPath, execDir, cwd string) []string {
	var out []string
	if envPath != "" {
		out = append(out, envPath)
	}
	if execDir != "" {
		out = append(out,
			filepath.Join(execDir, "..", "Frameworks", "libkairo_macos.dylib"),
			filepath.Join(execDir, "libkairo_macos.dylib"),
		)
	}
	rel := filepath.Join("native", "macos", ".build")
	if cwd != "" {
		dir := cwd
		for depth := 0; depth < 6 && dir != ""; depth++ {
			out = append(out,
				filepath.Join(dir, rel, "out", "Products", "Release", "libkairo_macos.dylib"),
				filepath.Join(dir, rel, "release", "libkairo_macos.dylib"),
				filepath.Join(dir, rel, "arm64-apple-macosx", "release", "libkairo_macos.dylib"),
				filepath.Join(dir, "native", "macos", "libkairo_macos.dylib"),
			)
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	out = append(out, "@rpath/libkairo_macos.dylib", "libkairo_macos.dylib")
	return out
}

func takeCString(lib *nativeLibrary, ptr unsafe.Pointer) string {
	if ptr == nil {
		return ""
	}
	defer lib.freeString(ptr)
	bytes := make([]byte, 0, 64)
	for i := 0; ; i++ {
		b := *(*byte)(unsafe.Add(ptr, i))
		if b == 0 {
			break
		}
		bytes = append(bytes, b)
	}
	return string(bytes)
}

func takeNativeError(lib *nativeLibrary, ptr unsafe.Pointer) error {
	if ptr == nil {
		return nil
	}
	msg := takeCString(lib, ptr)
	if msg == "" {
		msg = "native operation failed"
	}
	return errors.New(msg)
}

func sourceImage(ctx context.Context, budget int, load func(*nativeLibrary, *int32, *int32) unsafe.Pointer) (*image.NRGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return nil, err
	}
	var w, h int32
	buf := load(lib, &w, &h)
	if buf == nil {
		return nil, errors.New("image source unavailable")
	}
	defer lib.freeBuffer(buf)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return copyNativePixels(buf, w, h, budget)
}

func copyNativePixels(buf unsafe.Pointer, w, h int32, budget int) (*image.NRGBA, error) {
	if buf == nil || w <= 0 || h <= 0 || int(w) > budget/4/int(h) {
		return nil, errors.New("image exceeds budget")
	}
	out := image.NewNRGBA(image.Rect(0, 0, int(w), int(h)))
	copy(out.Pix, unsafe.Slice((*byte)(buf), len(out.Pix)))
	return out, nil
}

func ReadImageFile(ctx context.Context, path string, budget int) (*image.NRGBA, error) {
	if !filepath.IsAbs(path) || strings.IndexByte(path, 0) >= 0 {
		return nil, errors.New("invalid image path")
	}
	return sourceImage(ctx, budget, func(lib *nativeLibrary, w, h *int32) unsafe.Pointer { return lib.readImageFile(path, budget, w, h) })
}

func CaptureWindow(ctx context.Context, window WindowInfo, shadow bool) (*image.NRGBA, error) {
	var flag int32
	if shadow {
		flag = 1
	}
	return sourceImage(ctx, 128<<20, func(lib *nativeLibrary, w, h *int32) unsafe.Pointer {
		return lib.captureWindow(uint32(window.WindowID), window.W, window.H, flag, w, h)
	})
}

// ScrollStep targets only the window selected before the overlay was dismissed.
func ScrollStep(id uint32, x, y float64, dx, dy int) bool {
	lib, err := loadNativeLibrary()
	return err == nil && lib.scrollStep(id, x, y, int32(dx), int32(dy)) == 1
}

// FocusRecording reveals an existing recording or editor without grabbing a new screen.
func FocusRecording() bool {
	lib, err := loadNativeLibrary()
	return err == nil && lib.focusRecording() != 0
}

// The single recorder and its callback run on the AppKit main thread. Allocate
// one trampoline for the lifetime of the process, not one per recording.
var pinRecordedFrame func(*image.NRGBA) bool
var recordingFrame = purego.NewCallback(func(buf unsafe.Pointer, w, h int32) int32 {
	if pinRecordedFrame == nil {
		return 0
	}
	img, err := copyNativePixels(buf, w, h, 128<<20)
	if err != nil || !pinRecordedFrame(img) {
		return 0
	}
	return 1
})

var recordingExportMu sync.RWMutex
var onRecordingExported func(RecordingExportPayload)
var recordingExportTrampoline = purego.NewCallback(func(raw unsafe.Pointer) uintptr {
	if raw == nil {
		return 0
	}
	// Read C string without freeing (Swift owns the temporary withCString buffer).
	var buf []byte
	for i := 0; ; i++ {
		b := *(*byte)(unsafe.Add(raw, i))
		if b == 0 {
			break
		}
		buf = append(buf, b)
	}
	var payload RecordingExportPayload
	if err := json.Unmarshal(buf, &payload); err != nil {
		return 0
	}
	recordingExportMu.RLock()
	fn := onRecordingExported
	recordingExportMu.RUnlock()
	if fn != nil {
		go fn(payload)
	}
	return 0
})

// SetRecordingExportedCallback installs or clears the callback fired whenever
// a screen recording / clip export succeeds.
func SetRecordingExportedCallback(fn func(RecordingExportPayload)) {
	recordingExportMu.Lock()
	onRecordingExported = fn
	recordingExportMu.Unlock()
	lib, err := loadNativeLibrary()
	if err != nil || lib.setRecordingExported == nil {
		return
	}
	var ptr uintptr
	if fn != nil {
		ptr = recordingExportTrampoline
	}
	lib.setRecordingExported(ptr)
}

// OpenFile opens a local file with its default macOS application.
func OpenFile(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("open file: empty path")
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	if lib.openFile == nil {
		return errors.New("open file: unavailable")
	}
	cPath := append([]byte(path), 0)
	rc := lib.openFile(unsafe.Pointer(&cPath[0]))
	runtime.KeepAlive(cPath)
	if rc != 0 {
		return errors.New("open file failed")
	}
	return nil
}

// WarmupOCR triggers a lightweight background Vision warm-up to reduce first-use latency.
func WarmupOCR() {
	lib, err := loadNativeLibrary()
	if err != nil || lib.ocrWarmup == nil {
		return
	}
	lib.ocrWarmup()
}

// RecognizeBarcodes runs barcode-only detection when supported by the native library,
// falling back to full recognition otherwise.
func RecognizeBarcodes(ctx context.Context, img *image.NRGBA) (OCRResult, error) {
	if err := ctx.Err(); err != nil {
		return OCRResult{}, err
	}
	if img == nil || img.Rect.Empty() {
		return OCRResult{}, errors.New("ocr failed: empty image")
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return OCRResult{}, err
	}
	if lib.ocrBarcodes == nil {
		return visionText(ctx, img, false)
	}
	tight := tightNRGBA(img)
	w := tight.Rect.Dx()
	h := tight.Rect.Dy()
	data := tight.Pix
	var outJSON unsafe.Pointer
	var errPtr unsafe.Pointer
	rc := lib.ocrBarcodes(
		unsafe.Pointer(&data[0]),
		int32(w),
		int32(h),
		unsafe.Pointer(&outJSON),
		unsafe.Pointer(&errPtr),
	)
	runtime.KeepAlive(tight)
	if errPtr != nil {
		return OCRResult{}, takeNativeError(lib, errPtr)
	}
	if rc != 0 || outJSON == nil {
		return OCRResult{}, errors.New("ocr barcode scan failed")
	}
	raw := takeCString(lib, outJSON)
	var result OCRResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return OCRResult{}, errors.New("ocr failed: invalid response")
	}
	return result, nil
}

// RecordArea opens a local preview/record control. Display zero disposes
// of an active session at application shutdown.
func RecordArea(display uint32, area image.Rectangle, scale float64, chinese bool, pin func(*image.NRGBA) bool, path string) error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	var zh int32
	if chinese {
		zh = 1
	}
	pinRecordedFrame = pin
	var callback uintptr
	if pin != nil {
		callback = recordingFrame
	}
	lib.recordArea(display, int32(area.Min.X), int32(area.Min.Y), int32(area.Dx()), int32(area.Dy()), scale, zh, callback, path)
	return nil
}

// CaptureDisplay captures one frame of displayID at physical resolution.
func CaptureDisplay(ctx context.Context, displayID uint32) (CaptureFrame, error) {
	return captureFrame(ctx, displayID, false)
}

// CaptureDisplayWithoutKairo excludes our floating panels and live capture controls.
func CaptureDisplayWithoutKairo(ctx context.Context, displayID uint32) (CaptureFrame, error) {
	return captureFrame(ctx, displayID, true)
}

func captureFrame(ctx context.Context, displayID uint32, excludeKairo bool) (CaptureFrame, error) {
	if err := ctx.Err(); err != nil {
		return CaptureFrame{}, err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return CaptureFrame{}, err
	}
	var width, height int32
	var scale float64
	var errPtr unsafe.Pointer
	capture := lib.captureDisplay
	if excludeKairo {
		capture = lib.captureScrollFrame
	}
	buf := capture(
		displayID,
		unsafe.Pointer(&width),
		unsafe.Pointer(&height),
		unsafe.Pointer(&scale),
		unsafe.Pointer(&errPtr),
	)
	if errPtr != nil {
		err := takeNativeError(lib, errPtr)
		if buf != nil {
			lib.freeBuffer(buf)
		}
		return CaptureFrame{}, err
	}
	if buf == nil {
		return CaptureFrame{}, errors.New("capture failed: empty frame")
	}
	defer lib.freeBuffer(buf)
	if width <= 0 || height <= 0 {
		return CaptureFrame{}, errors.New("capture failed: invalid dimensions")
	}
	n := int(width) * int(height) * 4
	pix := make([]byte, n)
	copy(pix, unsafe.Slice((*byte)(buf), n))
	return CaptureFrame{
		Image: &image.NRGBA{
			Pix:    pix,
			Stride: int(width) * 4,
			Rect:   image.Rect(0, 0, int(width), int(height)),
		},
		DisplayID:   displayID,
		ScaleFactor: scale,
	}, nil
}

// RecognizedText runs offline Apple Vision OCR and barcode detection.
func RecognizedText(ctx context.Context, img *image.NRGBA) (OCRResult, error) {
	return visionText(ctx, img, false)
}

// RecognizeCode keeps the same strip geometry but disables Vision dictionary correction.
func RecognizeCode(ctx context.Context, img *image.NRGBA) (OCRResult, error) {
	return recognizeStripsWithOverview(ctx, img, func(ctx context.Context, part *image.NRGBA) (OCRResult, error) {
		return visionText(ctx, part, true)
	}, RecognizeBarcodes)
}

func visionText(ctx context.Context, img *image.NRGBA, code bool) (OCRResult, error) {
	if err := ctx.Err(); err != nil {
		return OCRResult{}, err
	}
	if img == nil || img.Rect.Empty() {
		return OCRResult{}, errors.New("ocr failed: empty image")
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return OCRResult{}, err
	}
	tight := tightNRGBA(img)
	w := tight.Rect.Dx()
	h := tight.Rect.Dy()
	data := tight.Pix
	var outJSON unsafe.Pointer
	var errPtr unsafe.Pointer
	run := lib.ocrRecognize
	if code {
		run = lib.ocrCode
	}
	rc := run(
		unsafe.Pointer(&data[0]),
		int32(w),
		int32(h),
		unsafe.Pointer(&outJSON),
		unsafe.Pointer(&errPtr),
	)
	// The Swift side reads the slice only during this synchronous call.
	runtime.KeepAlive(tight)
	if errPtr != nil {
		return OCRResult{}, takeNativeError(lib, errPtr)
	}
	if rc != 0 {
		return OCRResult{}, errors.New("ocr failed")
	}
	defer func() {
		if outJSON != nil {
			lib.freeString(outJSON)
		}
	}()
	if outJSON == nil {
		return OCRResult{}, errors.New("ocr failed: empty result")
	}
	var result OCRResult
	raw := takeCString(lib, outJSON)
	outJSON = nil // takeCString already released it
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return OCRResult{}, errors.New("ocr failed: invalid response")
	}
	return result, nil
}

// RecognizeImage keeps the geometry of very long screenshots in source coordinates.
func RecognizeImage(ctx context.Context, img *image.NRGBA) (OCRResult, error) {
	return recognizeStripsWithOverview(ctx, img, RecognizedText, RecognizeBarcodes)
}

func EncodeHEIC(img *image.NRGBA, quality int) ([]byte, error) {
	if img == nil || img.Rect.Empty() {
		return nil, errors.New("heic: empty image")
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return nil, err
	}
	tight := tightNRGBA(img)
	var n int
	buf := lib.encodeHEIC(unsafe.Pointer(&tight.Pix[0]), int32(tight.Rect.Dx()), int32(tight.Rect.Dy()), int32(quality), &n)
	runtime.KeepAlive(tight)
	if buf == nil {
		return nil, errors.New("heic: encoding failed")
	}
	defer lib.freeBuffer(buf)
	return bytes.Clone(unsafe.Slice((*byte)(buf), n)), nil
}

func tightNRGBA(img *image.NRGBA) *image.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if img.Stride == w*4 && img.Rect.Min == (image.Point{}) {
		return img
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		srcOff := y * img.Stride
		copy(out.Pix[y*out.Stride:(y+1)*out.Stride], img.Pix[srcOff:srcOff+w*4])
	}
	return out
}

// SelectedText reads AXUIElement selected text without touching the clipboard.
func SelectedText(ctx context.Context) (string, error) {
	return SelectedTextWithID(ctx, nil)
}

func ReplaceSelection(id uint64, original, replacement string) bool {
	if id == 0 || original == "" || strings.TrimSpace(replacement) == "" || strings.ContainsRune(original, 0) || strings.ContainsRune(replacement, 0) {
		return false
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return false
	}
	a, b := append([]byte(original), 0), append([]byte(replacement), 0)
	ok := lib.replaceSelection(id, unsafe.Pointer(&a[0]), unsafe.Pointer(&b[0])) == 1
	runtime.KeepAlive(a)
	runtime.KeepAlive(b)
	return ok
}

func SelectedTextWithID(ctx context.Context, outID *uint64) (string, error) {
	if outID != nil {
		*outID = 0
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return "", err
	}
	var errPtr unsafe.Pointer
	var token uint64
	ptr := lib.copySelectedText(unsafe.Pointer(&errPtr), unsafe.Pointer(&token))
	if outID != nil {
		*outID = token
	}
	if errPtr != nil {
		if ptr != nil {
			lib.freeString(ptr)
		}
		nativeErr := takeNativeError(lib, errPtr)
		if strings.Contains(nativeErr.Error(), "accessibility permission denied") {
			return "", ErrAccessibilityDenied
		}
		return "", nativeErr
	}
	if ptr == nil {
		return "", nil
	}
	return takeCString(lib, ptr), nil
}

// PermissionStatus queries Screen Recording and Accessibility permission flags.
func PermissionStatus(ctx context.Context) (PermissionState, error) {
	if err := ctx.Err(); err != nil {
		return PermissionState{}, err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return PermissionState{}, err
	}
	var errPtr unsafe.Pointer
	ptr := lib.permissionStatus(unsafe.Pointer(&errPtr))
	if errPtr != nil {
		if ptr != nil {
			lib.freeString(ptr)
		}
		return PermissionState{}, takeNativeError(lib, errPtr)
	}
	if ptr == nil {
		return PermissionState{}, errors.New("permission status unavailable")
	}
	raw := takeCString(lib, ptr)
	var status PermissionState
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		return PermissionState{}, errors.New("permission status invalid")
	}
	return status, nil
}

// OpenPermissionSettings opens System Settings at the requested privacy pane.
func OpenPermissionSettings(ctx context.Context, screenRecording bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	kind := int32(1)
	if screenRecording {
		kind = 0
	}
	if rc := lib.openPermissionSettings(kind); rc != 0 {
		return errors.New("failed to open system settings")
	}
	return nil
}

// ElementRectAt probes the macOS Accessibility UI element beneath Kairo's
// overlay at global screen coordinates (top-left origin).
func ElementRectAt(ctx context.Context, x, y float64) (rx, ry, rw, rh float64, ok bool) {
	if ctx.Err() != nil {
		return 0, 0, 0, 0, false
	}
	lib, err := loadNativeLibrary()
	if err != nil || lib.axElementRectAt == nil {
		return 0, 0, 0, 0, false
	}
	var ox, oy, ow, oh float64
	rc := lib.axElementRectAt(
		x, y,
		unsafe.Pointer(&ox),
		unsafe.Pointer(&oy),
		unsafe.Pointer(&ow),
		unsafe.Pointer(&oh),
	)
	if rc != 0 || ow <= 0 || oh <= 0 {
		return 0, 0, 0, 0, false
	}
	return ox, oy, ow, oh, true
}

// SaveImagePanel presents a native macOS NSSavePanel for saving a screenshot.
// Returns an empty path if the user cancels.
func SaveImagePanel(ctx context.Context, defaultName, defaultDir string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return "", err
	}
	nameBuf := append([]byte(defaultName), 0)
	dirBuf := append([]byte(defaultDir), 0)
	var errPtr unsafe.Pointer
	ptr := lib.saveImagePanel(unsafe.Pointer(&nameBuf[0]), unsafe.Pointer(&dirBuf[0]), unsafe.Pointer(&errPtr))
	runtime.KeepAlive(nameBuf)
	runtime.KeepAlive(dirBuf)
	if errPtr != nil {
		if ptr != nil {
			lib.freeString(ptr)
		}
		return "", takeNativeError(lib, errPtr)
	}
	if ptr == nil {
		return "", nil
	}
	return takeCString(lib, ptr), nil
}

// PickDirectory presents a native macOS folder picker. Returns "" on cancel.
func PickDirectory(ctx context.Context, defaultDir string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return "", err
	}
	dirBuf := append([]byte(defaultDir), 0)
	var errPtr unsafe.Pointer
	ptr := lib.pickDirectory(unsafe.Pointer(&dirBuf[0]), unsafe.Pointer(&errPtr))
	runtime.KeepAlive(dirBuf)
	if errPtr != nil {
		if ptr != nil {
			lib.freeString(ptr)
		}
		return "", takeNativeError(lib, errPtr)
	}
	if ptr == nil {
		return "", nil
	}
	return takeCString(lib, ptr), nil
}

// RevealInFinder opens a folder or reveals a file in Finder.
func RevealInFinder(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	pathBuf := append([]byte(path), 0)
	rc := lib.revealInFinder(unsafe.Pointer(&pathBuf[0]))
	runtime.KeepAlive(pathBuf)
	if rc != 0 {
		return errors.New("reveal in finder failed")
	}
	return nil
}

// Capture-session callbacks are installed, invoked and released on the main thread.
var cancelCapture func()
var spaceChanged = purego.NewCallback(func() {
	if cancelCapture != nil {
		cancelCapture()
	}
})

func SetCaptureSession(cancel func()) {
	lib, err := loadNativeLibrary()
	if err != nil {
		return
	}
	cancelCapture = cancel
	if cancel == nil {
		lib.captureSession(0)
	} else {
		lib.captureSession(spaceChanged)
	}
}

// ShowToast displays a localized result without activating Kairo.
func ShowToast(displayID uint32, message string, warning bool) {
	if lib, err := loadNativeLibrary(); err == nil && message != "" {
		if warning {
			lib.showWarningToast(displayID, message)
		} else {
			lib.showCopyToast(displayID, message)
		}
	}
}

func ShowScrollOutline(handle uintptr, x, y, w, h float64) {
	if lib, err := loadNativeLibrary(); err == nil && handle != 0 {
		lib.scrollOutline(handle, x, y, w, h)
	}
}

// SendCopy posts a synthetic Cmd+C keystroke.
func SendCopy(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	rc := lib.sendCopy()
	if rc == -2 {
		return ErrAccessibilityDenied
	}
	if rc != 0 {
		return errors.New("failed to send copy keystroke")
	}
	return nil
}

// ClipboardChangeCount returns the system clipboard change count.
func ClipboardChangeCount(ctx context.Context) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return 0, err
	}
	return lib.clipboardChangeCount(), nil
}

// SnapshotClipboard snapshots current clipboard text/image as opaque JSON.
func SnapshotClipboard(ctx context.Context) (string, ClipboardSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return "", ClipboardSnapshot{}, err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return "", ClipboardSnapshot{}, err
	}
	var errPtr unsafe.Pointer
	ptr := lib.clipboardSnapshot(unsafe.Pointer(&errPtr))
	if errPtr != nil {
		if ptr != nil {
			lib.freeString(ptr)
		}
		return "", ClipboardSnapshot{}, takeNativeError(lib, errPtr)
	}
	if ptr == nil {
		return "", ClipboardSnapshot{}, errors.New("clipboard snapshot unavailable")
	}
	raw := takeCString(lib, ptr)
	var snap ClipboardSnapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return "", ClipboardSnapshot{}, errors.New("clipboard snapshot invalid")
	}
	return raw, snap, nil
}

// RestoreClipboard restores a snapshot previously returned by SnapshotClipboard.
func RestoreClipboard(ctx context.Context, rawJSON string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	if rc := lib.clipboardRestore(rawJSON); rc != 0 {
		return errors.New("clipboard restore failed")
	}
	return nil
}

// SystemLocale reads the macOS preferred language tag through kairo_system_locale.
func SystemLocale(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return "", err
	}
	ptr := lib.systemLocale()
	if ptr == nil {
		return "", errors.New("system locale unavailable")
	}
	return takeCString(lib, ptr), nil
}

// PreferredScrollerStyleAlways reports whether macOS is configured to keep
// classic scroll bars visible instead of using overlay indicators.
func PreferredScrollerStyleAlways() bool {
	lib, err := loadNativeLibrary()
	return err == nil && lib.preferredScrollerStyle() != 0
}

// ClipboardWriteText writes text to the system clipboard on the AppKit main thread.
func ClipboardWriteText(ctx context.Context, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	buf := make([]byte, len(text)+1)
	copy(buf, text)
	rc := lib.clipboardWriteText(unsafe.Pointer(&buf[0]))
	runtime.KeepAlive(buf)
	if rc != 0 {
		return errors.New("clipboard write failed")
	}
	return nil
}

// SetClipboardProjection enables adaptive image copies in a private directory.
// An empty directory removes the activation observer and restores PNG-only paste.
func SetClipboardProjection(dir string) {
	if lib, err := loadNativeLibrary(); err == nil {
		lib.clipboardProjection(dir)
	}
}

// ClipboardWritePNG writes a tight NRGBA image as PNG to the system clipboard on the
// AppKit main thread. The pixel buffer stays alive until the synchronous FFI call returns.
func ClipboardWritePNG(ctx context.Context, img *image.NRGBA) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if img == nil || img.Rect.Empty() {
		return errors.New("clipboard write failed: empty image")
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	tight := tightNRGBA(img)
	w, h := tight.Rect.Dx(), tight.Rect.Dy()
	if w <= 0 || h <= 0 || len(tight.Pix) < w*h*4 {
		return errors.New("clipboard write failed: invalid image")
	}
	rc := lib.clipboardWritePNG(unsafe.Pointer(&tight.Pix[0]), int32(w), int32(h))
	runtime.KeepAlive(tight)
	if rc != 0 {
		return errors.New("clipboard write failed")
	}
	return nil
}

// ListWindows returns visible normal-layer windows from front to back, excluding
// Kairo's own process windows.
func ListWindows(ctx context.Context) ([]WindowInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return nil, err
	}
	var errPtr unsafe.Pointer
	ptr := lib.listWindows(unsafe.Pointer(&errPtr))
	if errPtr != nil {
		if ptr != nil {
			lib.freeString(ptr)
		}
		return nil, takeNativeError(lib, errPtr)
	}
	if ptr == nil {
		return nil, errors.New("window list unavailable")
	}
	raw := takeCString(lib, ptr)
	if raw == "" {
		return nil, nil
	}
	var windows []WindowInfo
	if err := json.Unmarshal([]byte(raw), &windows); err != nil {
		return nil, errors.New("window list invalid")
	}
	return windows, nil
}

// ClipboardReadImage reads a PNG/TIFF image from the system clipboard on the
// AppKit main thread. It returns (nil, nil) when the clipboard has no image.
func ClipboardReadImage(ctx context.Context) (*image.NRGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return nil, err
	}
	var width, height int32
	var errPtr unsafe.Pointer
	buf := lib.clipboardReadPNG(
		unsafe.Pointer(&width),
		unsafe.Pointer(&height),
		unsafe.Pointer(&errPtr),
	)
	if errPtr != nil {
		if buf != nil {
			lib.freeBuffer(buf)
		}
		return nil, takeNativeError(lib, errPtr)
	}
	if buf == nil {
		return nil, nil
	}
	defer lib.freeBuffer(buf)
	if width <= 0 || height <= 0 {
		return nil, errors.New("clipboard image invalid")
	}
	n := int(width) * int(height) * 4
	pix := make([]byte, n)
	copy(pix, unsafe.Slice((*byte)(buf), n))
	return &image.NRGBA{
		Pix:    pix,
		Stride: int(width) * 4,
		Rect:   image.Rect(0, 0, int(width), int(height)),
	}, nil
}

// ClipboardSampleHistory reads one watcher sample on the main thread.
// changed is false when changeCount is unchanged or suppressed-only.
func ClipboardSampleHistory(ctx context.Context) (ClipboardSamplePayload, bool, error) {
	if err := ctx.Err(); err != nil {
		return ClipboardSamplePayload{}, false, err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return ClipboardSamplePayload{}, false, err
	}
	var errPtr unsafe.Pointer
	ptr := lib.clipboardSampleHistory(unsafe.Pointer(&errPtr))
	if errPtr != nil {
		if ptr != nil {
			lib.freeString(ptr)
		}
		return ClipboardSamplePayload{}, false, takeNativeError(lib, errPtr)
	}
	if ptr == nil {
		return ClipboardSamplePayload{}, false, nil
	}
	raw := takeCString(lib, ptr)
	if raw == "" {
		return ClipboardSamplePayload{}, false, nil
	}
	p, err := ParseClipboardHistorySample(raw)
	if err != nil {
		return ClipboardSamplePayload{}, false, err
	}
	changed := p.Kind != "" || p.Internal || p.Suppressed || p.ChangeCount != 0
	return p, changed, nil
}

// ClipboardHistorySuppress toggles the native watcher suppression lock.
func ClipboardHistorySuppress(ctx context.Context, on bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	v := int32(0)
	if on {
		v = 1
	}
	lib.clipboardSuppressHistory(v)
	return nil
}

// ClipboardHistorySyncBaseline advances the watcher baseline.
func ClipboardHistorySyncBaseline(ctx context.Context, changeCount int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	lib.clipboardSyncBaseline(changeCount)
	return nil
}

// ClipboardHistoryWrite writes a history payload with the internal marker.
func ClipboardHistoryWrite(ctx context.Context, req HistoryWriteRequest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	data, err := json.Marshal(req)
	if err != nil {
		return errors.New("clipboard history: encode failed")
	}
	buf := append(data, 0)
	rc := lib.clipboardWriteHistory(unsafe.Pointer(&buf[0]))
	runtime.KeepAlive(buf)
	if rc != 0 {
		return errors.New("clipboard history: write failed")
	}
	return nil
}

// FrontmostPID returns the frontmost application process identifier.
func FrontmostPID(ctx context.Context) int32 {
	if ctx.Err() != nil {
		return 0
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return 0
	}
	return lib.frontmostPID()
}

// PasteToPID activates pid and sends synthetic ⌘V when trusted.
// Returns HistoryPasteDegraded (without sending keys) when untrusted.
func PasteToPID(ctx context.Context, pid int32) HistoryPasteResult {
	if ctx.Err() != nil || pid == 0 {
		return HistoryPasteFailed
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return HistoryPasteFailed
	}
	switch lib.pasteToPID(pid) {
	case 0:
		return HistoryPasteOK
	case 2:
		return HistoryPasteDegraded
	default:
		return HistoryPasteFailed
	}
}

// ClipboardReadText reads plain clipboard text without logging it.
func ClipboardReadText(ctx context.Context) (string, error) {
	_, snap, err := SnapshotClipboard(ctx)
	if err != nil {
		return "", err
	}
	return snap.Text, nil
}

// TTSSpeak starts offline system speech synthesis for text in languageTag.
// It never logs the spoken text.
func TTSSpeak(ctx context.Context, text, languageTag string) error {
	return TTSSpeakWithRate(ctx, text, languageTag, 1.0)
}

// TTSSpeakWithRate starts offline system speech synthesis at speed (0.5..2.0).
func TTSSpeakWithRate(ctx context.Context, text, languageTag string, speed float64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("tts: empty text")
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	textBuf := make([]byte, len(text)+1)
	copy(textBuf, text)
	langBuf := make([]byte, len(languageTag)+1)
	copy(langBuf, languageTag)
	var rc int32
	if lib.ttsSpeakRate != nil {
		rc = lib.ttsSpeakRate(unsafe.Pointer(&textBuf[0]), unsafe.Pointer(&langBuf[0]), float32(speed))
	} else {
		rc = lib.ttsSpeak(unsafe.Pointer(&textBuf[0]), unsafe.Pointer(&langBuf[0]))
	}
	runtime.KeepAlive(textBuf)
	runtime.KeepAlive(langBuf)
	if rc != 0 {
		return errors.New("tts: speak failed")
	}
	return nil
}

func TTSSpeaking() bool {
	lib, err := loadNativeLibrary()
	return err == nil && lib.ttsSpeaking() != 0
}

// TTSStop immediately stops system speech synthesis.
func TTSStop(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	if rc := lib.ttsStop(); rc != 0 {
		return errors.New("tts: stop failed")
	}
	return nil
}

// OpenURL opens a strict http/https URL with NSWorkspace on the main thread.
// The Go side validates the scheme before calling the Swift export, which
// validates again.
func OpenURL(ctx context.Context, raw string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	safe, err := ValidateWebURL(raw)
	if err != nil {
		return err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	buf := make([]byte, len(safe)+1)
	copy(buf, safe)
	rc := lib.openURL(unsafe.Pointer(&buf[0]))
	runtime.KeepAlive(buf)
	if rc != 0 {
		return errors.New("url: open failed")
	}
	return nil
}

var (
	ErrLanguagePack  = errors.New("translate: missing language pack")
	ErrTranslationOS = errors.New("translate: system translation requires macOS 26+")
	ErrLanguagePair  = errors.New("translate: unsupported language pair")
)

// TextLanguage returns a BCP 47 tag from the on-device language recognizer.
func TextLanguage(text string) string {
	lib, err := loadNativeLibrary()
	if err != nil {
		return ""
	}
	buf := append([]byte(text), 0)
	ptr := lib.textLanguage(unsafe.Pointer(&buf[0]))
	runtime.KeepAlive(buf)
	if ptr == nil {
		return ""
	}
	return takeCString(lib, ptr)
}

func DictionaryLookup(word string) (string, error) {
	lib, err := loadNativeLibrary()
	if err != nil {
		return "", err
	}
	buf := append([]byte(word), 0)
	ptr := lib.dictionaryLookup(unsafe.Pointer(&buf[0]))
	runtime.KeepAlive(buf)
	if ptr == nil {
		return "", nil
	}
	return takeCString(lib, ptr), nil
}

// TranslateSystem translates text through macOS's native Translation framework.
func TranslateSystem(ctx context.Context, text, sourceLang, targetLang string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if strings.TrimSpace(text) == "" {
		return "", errors.New("translate: empty text")
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return "", err
	}
	textBuf := make([]byte, len(text)+1)
	copy(textBuf, text)
	srcBuf := make([]byte, len(sourceLang)+1)
	copy(srcBuf, sourceLang)
	tgtBuf := make([]byte, len(targetLang)+1)
	copy(tgtBuf, targetLang)
	var errPtr unsafe.Pointer
	ptr := lib.translateText(
		unsafe.Pointer(&textBuf[0]),
		unsafe.Pointer(&srcBuf[0]),
		unsafe.Pointer(&tgtBuf[0]),
		unsafe.Pointer(&errPtr),
	)
	runtime.KeepAlive(textBuf)
	runtime.KeepAlive(srcBuf)
	runtime.KeepAlive(tgtBuf)
	if errPtr != nil {
		msg := takeCString(lib, errPtr)
		if ptr != nil {
			lib.freeString(ptr)
		}
		for _, known := range []error{ErrLanguagePack, ErrTranslationOS, ErrLanguagePair} {
			if msg == known.Error() {
				return "", known
			}
		}
		return "", errors.New("translate: system translation failed")
	}
	if ptr == nil {
		return "", errors.New("translate: empty response")
	}
	return takeCString(lib, ptr), nil
}

// SystemKeychain implements Keychain through Security.framework exports.
type SystemKeychain struct{}

// NewSystemKeychain returns the macOS Keychain backed secret store.
func NewSystemKeychain() SystemKeychain { return SystemKeychain{} }

// Set stores value for account in the macOS Keychain. It never logs values.
func (SystemKeychain) Set(ctx context.Context, account, value string) error {
	return KeychainSet(ctx, account, value)
}

// Get reads a secret for account, returning an empty string when absent.
func (SystemKeychain) Get(ctx context.Context, account string) (string, error) {
	return KeychainGet(ctx, account)
}

// Delete removes a secret for account, treating a missing item as success.
func (SystemKeychain) Delete(ctx context.Context, account string) error {
	return KeychainDelete(ctx, account)
}

// KeychainSet writes a C string pair through kairo_keychain_set.
func KeychainSet(ctx context.Context, account, value string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validKeychainAccount(account) || !validKeychainValue(value) {
		return ErrKeychainInvalid
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	accBuf := make([]byte, len(account)+1)
	copy(accBuf, account)
	valBuf := make([]byte, len(value)+1)
	copy(valBuf, value)
	rc := lib.keychainSet(unsafe.Pointer(&accBuf[0]), unsafe.Pointer(&valBuf[0]))
	runtime.KeepAlive(accBuf)
	runtime.KeepAlive(valBuf)
	if rc != 0 {
		return errors.New("keychain: write failed")
	}
	return nil
}

// KeychainGet reads a secret through kairo_keychain_get. A missing item returns
// an empty string and nil error.
func KeychainGet(ctx context.Context, account string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !validKeychainAccount(account) {
		return "", ErrKeychainInvalid
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return "", err
	}
	accBuf := make([]byte, len(account)+1)
	copy(accBuf, account)
	var errPtr unsafe.Pointer
	ptr := lib.keychainGet(unsafe.Pointer(&accBuf[0]), unsafe.Pointer(&errPtr))
	runtime.KeepAlive(accBuf)
	if errPtr != nil {
		if ptr != nil {
			lib.freeString(ptr)
		}
		return "", takeNativeError(lib, errPtr)
	}
	if ptr == nil {
		return "", nil
	}
	return takeCString(lib, ptr), nil
}

// KeychainDelete removes a secret through kairo_keychain_delete.
func KeychainDelete(ctx context.Context, account string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validKeychainAccount(account) {
		return ErrKeychainInvalid
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	accBuf := make([]byte, len(account)+1)
	copy(accBuf, account)
	rc := lib.keychainDelete(unsafe.Pointer(&accBuf[0]))
	runtime.KeepAlive(accBuf)
	if rc != 0 {
		return errors.New("keychain: delete failed")
	}
	return nil
}

// PickImageFiles presents a multi-select image panel on the main thread and
// returns the selected absolute paths. Cancellation returns an empty slice.
func PickImageFiles(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return nil, err
	}
	var errPtr unsafe.Pointer
	ptr := lib.pickImageFiles(unsafe.Pointer(&errPtr))
	if errPtr != nil {
		if ptr != nil {
			lib.freeString(ptr)
		}
		return nil, takeNativeError(lib, errPtr)
	}
	if ptr == nil {
		return nil, errors.New("file picker unavailable")
	}
	raw := takeCString(lib, ptr)
	if raw == "" {
		return nil, nil
	}
	var paths []string
	if err := json.Unmarshal([]byte(raw), &paths); err != nil {
		return nil, errors.New("file picker invalid response")
	}
	return paths, nil
}

var (
	ErrLoginItem     = errors.New("login item: unavailable or update failed")
	ErrLoginApproval = errors.New("login item: approval required")
	ErrLoginNotFound = errors.New("login item: service not found")
	ErrLoginLegacy   = errors.New("login item: legacy agent still active")
)

// LoginItemStatus reports eligibility to launch, not just registration.
func LoginItemStatus(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return false, err
	}
	switch rc := lib.loginItemStatus(); rc {
	case 0:
		return false, nil
	case 1:
		return true, nil
	case 2:
		return false, ErrLoginApproval
	case 3:
		return false, ErrLoginNotFound
	case 4:
		return true, ErrLoginLegacy
	default:
		return false, ErrLoginItem
	}
}

// SetLoginItem changes the main application's macOS login item.
func SetLoginItem(ctx context.Context, enabled bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	return updateLoginItem(lib.loginItemSet, enabled)
}

// MigrateLoginItem only acts when an old Kairo LaunchAgent is present.
func MigrateLoginItem(enabled bool) error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	return updateLoginItem(lib.loginItemMigrate, enabled)
}

func updateLoginItem(update nativeLoginItemSetFunc, enabled bool) error {
	value := int32(0)
	if enabled {
		value = 1
	}
	switch update(value) {
	case 0:
		return nil
	case 2:
		return ErrLoginApproval
	default:
		return ErrLoginItem
	}
}

// OpenLoginItemSettings opens the system Login Items pane on user request.
func OpenLoginItemSettings() error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	lib.loginItemOpenSettings()
	return nil
}
