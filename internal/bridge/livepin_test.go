//go:build darwin

package bridge

import (
	"encoding/json"
	"image"
	"testing"

	"github.com/ebitengine/purego"
	"unsafe"
)

func TestLivePinCapabilitiesShape(t *testing.T) {
	caps, err := LivePinCapabilitiesJSON()
	if err != nil {
		t.Skipf("native library unavailable: %v", err)
	}
	if !caps.L1 {
		t.Fatalf("capabilities = %+v, want L1 true", caps)
	}
	raw, _ := json.Marshal(caps)
	var decoded LivePinCapabilities
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded != caps {
		t.Fatalf("capabilities json roundtrip failed: %s (%v)", raw, err)
	}
}

func TestLivePinArrangeCornerAndHiddenBadge(t *testing.T) {
	show := false
	raw, err := json.Marshal(LivePinCreateRequest{Kind: "display", DisplayID: 1, ShowPill: &show})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || string(fields["showPill"]) != "false" {
		t.Fatalf("explicitly hidden badge missing from payload: %s (%v)", raw, err)
	}
	if _, err := loadNativeLibrary(); err != nil {
		t.Skipf("native library unavailable: %v", err)
	}
	for _, corner := range []string{"bottomLeft", "topRight"} {
		if err := LivePinSetArrangeCorner(corner); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLivePinListDecodes(t *testing.T) {
	list, err := LivePinListJSON()
	if err != nil {
		t.Skipf("native library unavailable: %v", err)
	}
	if list.Pins == nil {
		t.Fatal("pins nil")
	}
	if list.Count != len(list.Pins) {
		t.Fatalf("count %d != pins %d", list.Count, len(list.Pins))
	}
}

func TestLivePinRejectsInvalidIDs(t *testing.T) {
	if LivePinClose(0) == nil {
		t.Fatal("close 0 accepted")
	}
	if LivePinUpdate(0, LivePinUpdatePatch{}) == nil {
		t.Fatal("update 0 accepted")
	}
	if _, err := LivePinCreate(LivePinCreateRequest{Kind: "hologram"}); err == nil {
		t.Fatal("invalid kind accepted")
	}
}

func TestLivePinFreezeTrampolineCopiesBorrowedPixels(t *testing.T) {
	var send func(unsafe.Pointer, int32, int32, float64, int32, int32) int32
	purego.RegisterFunc(&send, livePinFreezeTrampoline)
	var out *image.NRGBA
	livePinCallbacksMu.Lock()
	livePinCurrentFreezeCallback = func(img *image.NRGBA, scale float64, x, y int) bool {
		out = img
		return true
	}
	livePinCurrentStateCallback = nil
	livePinCallbacksMu.Unlock()
	defer func() {
		livePinCallbacksMu.Lock()
		livePinCurrentFreezeCallback = nil
		livePinCallbacksMu.Unlock()
	}()
	pixels := []byte{1, 2, 3, 255, 4, 5, 6, 255}
	ptr := unsafe.Pointer(&pixels[0])
	if send(ptr, 0, 1, 2, 0, 0) != 0 || out != nil {
		t.Fatal("invalid freeze frame accepted")
	}
	if send(ptr, 2, 1, 2, 10, 20) != 1 || out == nil {
		t.Fatal("freeze transfer failed")
	}
	clear(pixels)
	if out.Rect != image.Rect(0, 0, 2, 1) {
		t.Fatal("retained borrowed buffer")
	}
}
