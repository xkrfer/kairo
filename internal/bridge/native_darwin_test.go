//go:build darwin

package bridge

import (
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/xkrfer/kairo/internal/intel/asr"
)

func TestCaptionApplicationBridge(t *testing.T) {
	if os.Getenv("KAIRO_NATIVE_LIB") == "" {
		t.Skip("requires a built macOS bridge")
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		t.Fatal(err)
	}
	if lib.captionPID("dev.kairo.invalid.test.app") >= 0 || CaptionApplicationName("dev.kairo.invalid.test.app") != "" {
		t.Fatal("unavailable app resolved to a capture source")
	}
	seen := map[string]bool{}
	for _, item := range CaptionApplications() {
		if item.ID == "" || item.Name == "" || seen[item.ID] {
			t.Fatal("invalid audio source")
		}
		seen[item.ID] = true
	}
}

func TestAppleSpeechLocaleBridge(t *testing.T) {
	if os.Getenv("KAIRO_NATIVE_LIB") == "" {
		t.Skip("requires a built macOS bridge")
	}
	locales := AppleSpeechLocales("zh-CN")
	if locales == nil {
		t.Fatal("failed to enumerate local languages")
	}
	seen := map[string]bool{}
	for _, locale := range locales {
		if locale.ID == "" || locale.Name == "" || seen[locale.ID] {
			t.Fatal("invalid on-device speech locale")
		}
		seen[locale.ID] = true
	}
}

func TestAppleSpeechAssetRejectsMissingLocale(t *testing.T) {
	if os.Getenv("KAIRO_NATIVE_LIB") == "" {
		t.Skip("requires a built macOS bridge")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := UpdateSpeechAsset(ctx, "und-ZZ", false, nil); err != ErrSpeechAssetUnavailable {
		t.Fatal(err)
	}
	cancel()
	if err := UpdateSpeechAsset(ctx, "ja-JP", false, nil); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestAppleSpeechBridgeKeepsTurnsAndRejectsStaleAudio(t *testing.T) {
	defer audio.Store(nil)
	var transcript func(uint64, uint64, unsafe.Pointer, int32, int32)
	purego.RegisterFunc(&transcript, onTranscript)
	var sample func(uint64, unsafe.Pointer, int32)
	purego.RegisterFunc(&sample, onAudio)
	events := make(chan asr.Event, 2)
	var status int32
	audio.Store(&audioSink{token: 7, transcripts: events, status: func(code int32) { status = code }})
	data := []byte("字幕测试")
	ptr := unsafe.Pointer(&data[0])
	sample(7, ptr, int32(len(data)))
	transcript(6, 1, ptr, 6, 1)
	transcript(7, 2, ptr, 6, 0)
	transcript(7, 2, ptr, int32(len(data)), 1)
	clear(data)
	if len(events) != 2 || status != 0 {
		t.Fatal("unexpected callback")
	}
	if <-events != (asr.Event{ID: "2", Text: "字幕"}) || <-events != (asr.Event{ID: "2", Text: "字幕测试", Final: true}) {
		t.Fatal("invalid draft or final event")
	}
	audio.Store(nil)
	transcript(7, 2, ptr, 6, 1)
	if len(events) > 0 {
		t.Fatal("received text after stop")
	}
}

func TestCaptionAudioCopiesBorrowedDataAndDropsStalePackets(t *testing.T) {
	defer audio.Store(nil)
	var send func(uint64, unsafe.Pointer, int32)
	purego.RegisterFunc(&send, onAudio)
	samples := make(chan []byte, 1)
	var codes []int32
	audio.Store(&audioSink{token: 2, samples: samples, status: func(code int32) { codes = append(codes, code) }})
	packet := []byte{12, 34}
	send(1, unsafe.Pointer(&packet[0]), 2)
	send(1, nil, -1)
	send(2, nil, 0)
	send(2, unsafe.Pointer(&packet[0]), 2)
	clear(packet)
	if len(samples) != 1 || (<-samples)[0] != 12 || len(codes) != 1 || codes[0] != 0 {
		t.Fatal("stale audio or borrowed buffer survived")
	}
	send(2, unsafe.Pointer(&packet[0]), 2)
	send(2, unsafe.Pointer(&packet[0]), 2)
	send(2, nil, -1)
	if len(codes) != 2 || codes[1] != -4 || audio.Load() != nil {
		t.Fatal("overflow did not stop accepting audio")
	}
}

func TestRecordedFrameTrampolineCopiesBorrowedPixels(t *testing.T) {
	var send func(unsafe.Pointer, int32, int32) int32
	purego.RegisterFunc(&send, recordingFrame)
	var out *image.NRGBA
	pinRecordedFrame = func(img *image.NRGBA) bool { out = img; return true }
	defer func() { pinRecordedFrame = nil }()
	pixels := []byte{1, 2, 3, 255, 4, 5, 6, 255}
	ptr := unsafe.Pointer(&pixels[0])
	if send(ptr, 0, 1) != 0 || send(ptr, 1<<24, 1<<24) != 0 || out != nil {
		t.Fatal("invalid frame accepted")
	}
	if send(ptr, 2, 1) != 1 || out == nil {
		t.Fatal("frame transfer failed")
	}
	clear(pixels)
	if out.Rect != image.Rect(0, 0, 2, 1) || out.NRGBAAt(1, 0) != (color.NRGBA{4, 5, 6, 255}) {
		t.Fatal("retained a borrowed buffer")
	}
	pinRecordedFrame = nil
	if send(ptr, 2, 1) != 0 {
		t.Fatal("frame accepted after shutdown")
	}
}

func TestLibraryCandidatesOrder(t *testing.T) {
	dir := t.TempDir()
	frameworks := filepath.Join(dir, "Kairo.app", "Contents", "Frameworks")
	if err := os.MkdirAll(frameworks, 0o755); err != nil {
		t.Fatal(err)
	}
	libPath := filepath.Join(frameworks, "libkairo_macos.dylib")
	if err := os.WriteFile(libPath, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	execDir := filepath.Join(dir, "Kairo.app", "Contents", "MacOS")
	if err := os.MkdirAll(execDir, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := findNativeLibrary("", execDir, "")
	if err != nil {
		t.Fatal(err)
	}
	if got != libPath {
		t.Fatalf("found %q, want %q", got, libPath)
	}
}

func TestLibraryCandidatesPreferEnv(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, "custom.dylib")
	if err := os.WriteFile(envPath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := findNativeLibrary(envPath, t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got != envPath {
		t.Fatalf("found %q, want env path %q", got, envPath)
	}
}

func TestFindNativeLibraryFallsBackToRuntimePath(t *testing.T) {
	got, err := findNativeLibrary("", t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got != "@rpath/libkairo_macos.dylib" {
		t.Fatalf("fallback = %q", got)
	}
}

func TestTightNRGBA(t *testing.T) {
	full := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			full.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), A: 255})
		}
	}
	sub := full.SubImage(image.Rect(2, 3, 6, 7)).(*image.NRGBA)
	tight := tightNRGBA(sub)
	if tight.Stride != 4*4 {
		t.Fatalf("stride = %d", tight.Stride)
	}
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			if got, want := tight.NRGBAAt(x, y), full.NRGBAAt(2+x, 3+y); got != want {
				t.Fatalf("(%d,%d) = %+v, want %+v", x, y, got, want)
			}
		}
	}
}

func TestOCRBridgeOnBlankImage(t *testing.T) {
	if _, err := loadNativeLibrary(); err != nil {
		t.Skipf("native library not built: %v", err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	res, err := RecognizedText(context.Background(), img)
	if err != nil {
		t.Fatalf("ocr bridge: %v", err)
	}
	if len(res.Blocks) != 0 {
		t.Fatalf("blank image unexpectedly recognized %d blocks", len(res.Blocks))
	}
}

func TestNativeLibraryLoadsAndPermissionStatus(t *testing.T) {
	lib, err := loadNativeLibrary()
	if err != nil {
		t.Skipf("native library not built: %v", err)
	}
	if lib == nil || lib.handle == 0 {
		t.Fatal("native library handle is empty")
	}
	status, err := PermissionStatus(context.Background())
	if err != nil {
		t.Fatalf("permission status: %v", err)
	}
	_ = status.ScreenRecording
	_ = status.Accessibility
}

func TestListWindowsBridgeSmoke(t *testing.T) {
	if _, err := loadNativeLibrary(); err != nil {
		t.Skipf("native library not built: %v", err)
	}
	windows, err := ListWindows(context.Background())
	if err != nil {
		t.Fatalf("list windows: %v", err)
	}
	for _, w := range windows {
		if w.Layer != 0 || w.W <= 0 || w.H <= 0 {
			t.Fatalf("unexpected window entry: %+v", w)
		}
	}
	if err := TTSSpeak(context.Background(), "   ", "en-US"); err == nil {
		t.Fatal("empty TTS text must be rejected")
	}
}
