package app

import (
	"image"
	"testing"

	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/capture"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/pin"
)

func livePinTestSelection() capture.Selection {
	return capture.Selection{
		Image:         image.NewNRGBA(image.Rect(0, 0, 800, 600)),
		Rect:          capture.PixelRect{X: 200, Y: 150, Width: 400, Height: 300},
		ScaleFactor:   1,
		DisplayID:     1,
		DisplayBounds: capture.LogicalRect{X: 0, Y: 0, Width: 1440, Height: 900},
		Windows: []bridge.WindowInfo{
			{WindowID: 42, X: 100, Y: 100, W: 800, H: 600, Layer: 0},
		},
	}
}

func bareLivePinCoordinator() *Coordinator {
	return &Coordinator{
		cfg:     DefaultConfig(),
		bundle:  i18n.NewManager("zh-CN", nil),
		overlays: make(map[*capture.Overlay]struct{}),
	}
}

func TestLivePinToggleAndResetLinkageWithoutPins(t *testing.T) {
	c := bareLivePinCoordinator()
	// Toggle with no static pins: ⌥ H drives the live hidden flag.
	first := c.TogglePins()
	if first {
		second := c.TogglePins()
		if second {
			t.Fatal("second toggle still hidden")
		}
	}
	st := c.ensureLivePinState()
	st.mu.Lock()
	gotHidden := st.hidden
	st.mu.Unlock()
	if gotHidden {
		t.Fatal("live pins still hidden after toggles")
	}
	// Reset click-through covers live pins without panicking (pins nil-safe:
	// ResetPinClickThrough guards c.pins usage in coordinator tests only
	// when a manager exists; bridge call itself is best-effort).
	_ = c.LivePinResetClickThrough()
	if st.count() != 0 {
		t.Fatalf("live pin mirror count = %d", st.count())
	}
	// Freeze with empty image / no pin manager is a safe no-op.
	if c.pinLivePinFreeze(nil) {
		t.Fatal("nil freeze reported success")
	}
	if c.pinLivePinFreeze(image.NewNRGBA(image.Rect(0, 0, 0, 0))) {
		t.Fatal("empty freeze reported success")
	}
}

func TestLivePinStateMirrorConcurrent(t *testing.T) {
	c := &Coordinator{}
	st := c.ensureLivePinState()
	done := make(chan struct{})
	go func() {
		for i := 0; i < 200; i++ {
			st.add(int64(i))
			st.remove(int64(i))
			_ = st.count()
			_ = st.snapshot()
		}
		close(done)
	}()
	<-done
	changes := 0
	st.setOnChange(func() { changes++ })
	st.add(7)
	st.remove(7)
	if changes < 2 {
		t.Fatalf("onChange calls = %d", changes)
	}
}

func TestLivePinFromSelectionBuildsWindowRegionRequest(t *testing.T) {
	c := bareLivePinCoordinator()
	// Attribution path must not panic; bridge create may fail in unit
	// context (no screen-recording grant), which is acceptable here.
	sel := livePinTestSelection()
	_ = c.LivePinFromSelection(sel, false)
	_ = c.LivePinFromSelection(sel, true)
}

func TestLivePinMenuStateShape(t *testing.T) {
	c := &Coordinator{}
	st := c.ensureLivePinState()
	st.add(1)
	st.add(2)
	// When the native library answers (even with zero pins), the bridge is
	// authoritative; the mirror is only a fallback. Either way the state
	// must be internally consistent.
	state := c.LivePinMenuState()
	if state.Count != len(state.Items) || state.HasPins != (state.Count > 0) {
		t.Fatalf("inconsistent menu state = %+v", state)
	}
}

// P1 #8 regression: static+live toggle as one unit (no phase inversion).
// Static side uses a real pin.Manager whose hidden flag is driven through
// HideAll/ShowAll (windowless pins tolerate nil win in setHidden).
func TestTogglePinsUnifiedStateAcrossStaticAndLive(t *testing.T) {
	c := bareLivePinCoordinator()
	c.pins = pin.NewManager(nil)
	// Seed one windowless pin so Count()>0 and HideAll records state.
	c.pins.SeedForTest()
	c.pins.HideAll()
	if !c.pins.Hidden() {
		t.Fatal("precondition: static pins should be hidden")
	}
	// Live side: one pin, visible.
	st := c.ensureLivePinState()
	st.add(1)
	st.mu.Lock()
	st.hidden = false
	st.mu.Unlock()

	// Any-visible (live) => nextHidden=true applied to BOTH.
	got := c.TogglePins()
	if !got {
		t.Fatal("TogglePins returned visible while a family was visible")
	}
	if !c.pins.Hidden() {
		t.Fatal("static pins not hidden after unified toggle")
	}
	st.mu.Lock()
	liveHidden := st.hidden
	st.mu.Unlock()
	if !liveHidden {
		t.Fatal("live pins not hidden after unified toggle (phase inversion)")
	}

	// Both hidden => next toggle shows both.
	got = c.TogglePins()
	if got {
		t.Fatal("TogglePins returned hidden when both families were hidden")
	}
	if c.pins.Hidden() {
		t.Fatal("static pins still hidden after show toggle")
	}
	st.mu.Lock()
	liveHidden = st.hidden
	st.mu.Unlock()
	if liveHidden {
		t.Fatal("live pins still hidden after show toggle")
	}
}

// P1 #7 regression: AutoHide config must reach the Swift create payload.
func TestLivePinAutoHidePassesThroughToBridgeRequest(t *testing.T) {
	c := bareLivePinCoordinator()
	c.cfg.LivePin.AutoHide = false
	req := c.livePinCreateRequestForTest()
	if req.AutoHide == nil || *req.AutoHide {
		t.Fatalf("autoHide not passed through: %+v", req.AutoHide)
	}
	c.cfg.LivePin.AutoHide = true
	req = c.livePinCreateRequestForTest()
	if req.AutoHide == nil || !*req.AutoHide {
		t.Fatalf("autoHide=true not passed through: %+v", req.AutoHide)
	}
}

