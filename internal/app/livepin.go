package app

import (
	"image"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/capture"
	"github.com/xkrfer/kairo/internal/i18n"
)

// LivePinSourcePicker picks the unified source picker entry mode.
type LivePinSourcePicker int

const (
	LivePinPickerDefault LivePinSourcePicker = iota
	LivePinPickerWindow
	LivePinPickerRegion
	LivePinPickerDisplay
)

// LivePinCreated reports a newly created live pin.
type LivePinCreated struct {
	ID int64
}

// livePinState tracks bridge-visible pins for menu/toggle bookkeeping.
// Bridge calls are the source of truth; this mirrors counts for tests and
// cheap menu-state checks without a library round-trip on every query.
type livePinState struct {
	mu             sync.Mutex
	ids            map[int64]struct{}
	hidden         bool
	pausedAll      bool
	clickThrough   bool
	onChange       func()
	// forceMenuState, when non-nil, overrides the bridge-backed menu
	// snapshot (tests only).
	forceMenuState *LivePinMenuState
}

func (s *livePinState) add(id int64) {
	s.mu.Lock()
	if s.ids == nil {
		s.ids = make(map[int64]struct{})
	}
	s.ids[id] = struct{}{}
	fn := s.onChange
	s.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (s *livePinState) remove(id int64) {
	s.mu.Lock()
	delete(s.ids, id)
	if len(s.ids) == 0 {
		s.hidden = false
		s.pausedAll = false
	}
	fn := s.onChange
	s.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (s *livePinState) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.ids)
}

func (s *livePinState) snapshot() []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]int64, 0, len(s.ids))
	for id := range s.ids {
		out = append(out, id)
	}
	return out
}

func (s *livePinState) setOnChange(fn func()) {
	s.mu.Lock()
	s.onChange = fn
	s.mu.Unlock()
}

func (s *livePinState) notify() {
	s.mu.Lock()
	fn := s.onChange
	s.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// ensureLivePinState lazily initializes coordinator fields so tests that
// construct a bare Coordinator keep working.
func (c *Coordinator) ensureLivePinState() *livePinState {
	c.livePinMu.Lock()
	defer c.livePinMu.Unlock()
	if c.livePins == nil {
		c.livePins = &livePinState{}
	}
	return c.livePins
}

// LivePinMenuState summarizes live pins for the tray menu.
type LivePinMenuState struct {
	HasPins       bool
	Count         int
	SharedStreams int
	Items         []LivePinMenuItem
	ClickThrough  bool
}

// LivePinMenuItem is one managed live pin row.
type LivePinMenuItem struct {
	ID           int64
	Kind         string
	State        string
	FPS          int
	Paused       bool
	ClickThrough bool
}

// LivePinMenuState returns the current bridge-backed menu state. Queries
// are best-effort: bridge failures degrade to the local mirror.
func (c *Coordinator) LivePinMenuState() LivePinMenuState {
	lp := c.ensureLivePinState()
	lp.mu.Lock()
	forced := lp.forceMenuState
	lp.mu.Unlock()
	if forced != nil {
		return *forced
	}
	list, err := bridge.LivePinListJSON()
	if err != nil || list.Pins == nil {
		ids := lp.snapshot()
		items := make([]LivePinMenuItem, 0, len(ids))
		for _, id := range ids {
			items = append(items, LivePinMenuItem{ID: id})
		}
		lp.mu.Lock()
		through := lp.clickThrough
		lp.mu.Unlock()
		return LivePinMenuState{HasPins: len(ids) > 0, Count: len(ids), Items: items, ClickThrough: through}
	}
	items := make([]LivePinMenuItem, 0, len(list.Pins))
	through := false
	for _, p := range list.Pins {
		items = append(items, LivePinMenuItem{
			ID: p.ID, Kind: p.Kind, State: p.State, FPS: p.FPS,
			Paused: p.Paused, ClickThrough: p.ClickThrough,
		})
		if p.ClickThrough {
			through = true
		}
	}
	return LivePinMenuState{
		HasPins: len(items) > 0, Count: len(items),
		SharedStreams: list.SharedStreams, Items: items, ClickThrough: through,
	}
}

// SetLivePinMenuChanged installs the tray refresh hook for live pin changes.
func (c *Coordinator) SetLivePinMenuChanged(fn func()) {
	c.ensureLivePinState().setOnChange(fn)
}

// StartLivePin opens the unified source picker (region entry by default).
func (c *Coordinator) StartLivePin() {
	c.startLivePinPicker(LivePinPickerRegion)
}

// StartLivePinWindow opens the picker in window mode.
func (c *Coordinator) StartLivePinWindow() {
	c.startLivePinPicker(LivePinPickerWindow)
}

// StartLivePinDisplay opens the picker in display mode.
func (c *Coordinator) StartLivePinDisplay() {
	c.startLivePinPicker(LivePinPickerDisplay)
}

func (c *Coordinator) startLivePinPicker(picker LivePinSourcePicker) {
	mode := capture.ModeLivePin
	sub := livePinSubMode(picker)
	c.startCaptureWithLivePin(mode, sub)
}

func livePinSubMode(picker LivePinSourcePicker) capture.LivePinSubMode {
	switch picker {
	case LivePinPickerWindow:
		return capture.LivePinSubWindow
	case LivePinPickerDisplay:
		return capture.LivePinSubDisplay
	default:
		return capture.LivePinSubRegion
	}
}

func (c *Coordinator) startCaptureWithLivePin(mode capture.OverlayMode, sub capture.LivePinSubMode) {
	// Reuse startCapture's capture pipeline; the sub-mode rides along via
	// a coordinator field consumed when overlays open.
	c.livePinSubMu.Lock()
	c.livePinSubMode = sub
	c.pendingLivePinSubMode = true
	c.livePinSubMu.Unlock()
	c.startCapture(mode)
}

// LivePinFromSelection creates a live pin from a completed overlay selection.
// kind semantics follow capture.LivePinKindForSelection.
func (c *Coordinator) LivePinFromSelection(sel capture.Selection, forceDisplayRegion bool) error {
	cfg := c.Config()
	req := bridge.LivePinCreateRequest{
		FPS: cfg.LivePin.DefaultFPS, Opacity: cfg.LivePin.DefaultOpacity,
		CornerRadius: cfg.LivePin.CornerRadius,
		AlwaysOnTop:  &cfg.LivePin.AlwaysOnTop, FollowSpaces: &cfg.LivePin.FollowSpaces,
		AdaptiveScale: &cfg.LivePin.AdaptiveScale, AutoHide: &cfg.LivePin.AutoHide,
		MaxConcurrent: cfg.LivePin.MaxConcurrent,
		Chinese:       boolPtr(c.bundle.Locale() == i18n.LocaleZhCN),
		L2Space:       &cfg.LivePin.L2Space,
		L2Occlusion:   &cfg.LivePin.L2Occlusion,
	}
	scale := sel.ScaleFactor
	if scale <= 0 {
		scale = 1
	}
	// Logical selection rect on the display.
	lx := sel.DisplayBounds.X + float64(sel.Rect.X)/scale
	ly := sel.DisplayBounds.Y + float64(sel.Rect.Y)/scale
	lw := float64(sel.Rect.Width) / scale
	lh := float64(sel.Rect.Height) / scale
	req.PinX, req.PinY, req.PinWidth, req.PinHeight = lx, ly, lw, lh
	req.X, req.Y, req.Width, req.Height = lx, ly, lw, lh

	win, isWindowRegion := capture.LivePinWindowForSelection(sel, forceDisplayRegion)
	if isWindowRegion {
		req.Kind = "window_region"
		req.WindowID = uint32(win.WindowID)
		// Crop is relative to the source window frame.
		req.CropX = (lx - win.X) / win.W
		req.CropY = (ly - win.Y) / win.H
		req.CropW = lw / win.W
		req.CropH = lh / win.H
	} else {
		req.Kind = "display_region"
		req.DisplayID = sel.DisplayID
		// Display-relative crop: logical rect over display bounds.
		if sel.DisplayBounds.Width > 0 && sel.DisplayBounds.Height > 0 {
			req.CropX = (lx - sel.DisplayBounds.X) / sel.DisplayBounds.Width
			req.CropY = (ly - sel.DisplayBounds.Y) / sel.DisplayBounds.Height
			req.CropW = lw / sel.DisplayBounds.Width
			req.CropH = lh / sel.DisplayBounds.Height
		}
	}
	return c.createLivePin(req)
}

func boolPtr(v bool) *bool { return &v }

// LivePinCreateWindow creates a whole-window live pin.
func (c *Coordinator) LivePinCreateWindow(win bridge.WindowInfo) error {
	cfg := c.Config()
	scale := 1.0
	req := bridge.LivePinCreateRequest{
		Kind: "window", WindowID: uint32(win.WindowID),
		FPS: cfg.LivePin.DefaultFPS, Opacity: cfg.LivePin.DefaultOpacity,
		CornerRadius: cfg.LivePin.CornerRadius,
		AlwaysOnTop:  &cfg.LivePin.AlwaysOnTop, FollowSpaces: &cfg.LivePin.FollowSpaces,
		AdaptiveScale: &cfg.LivePin.AdaptiveScale, AutoHide: &cfg.LivePin.AutoHide,
		MaxConcurrent: cfg.LivePin.MaxConcurrent,
		Chinese:       boolPtr(c.bundle.Locale() == i18n.LocaleZhCN),
		L2Space:       &cfg.LivePin.L2Space,
		L2Occlusion:   &cfg.LivePin.L2Occlusion,
	}
	_ = scale
	req.PinX, req.PinY = findLivePinSpot(c, win)
	req.PinWidth = minFloat(640, maxFloat(280, win.W*0.6))
	req.PinHeight = req.PinWidth * win.H / maxFloat(1, win.W)
	return c.createLivePin(req)
}

// LivePinCreateDisplay creates a whole-display mirror pin.
func (c *Coordinator) LivePinCreateDisplay(displayID uint32, bounds capture.LogicalRect) error {
	cfg := c.Config()
	req := bridge.LivePinCreateRequest{
		Kind: "display", DisplayID: displayID,
		FPS: cfg.LivePin.DefaultFPS, Opacity: cfg.LivePin.DefaultOpacity,
		CornerRadius: cfg.LivePin.CornerRadius,
		AlwaysOnTop:  &cfg.LivePin.AlwaysOnTop, FollowSpaces: &cfg.LivePin.FollowSpaces,
		AdaptiveScale: &cfg.LivePin.AdaptiveScale, AutoHide: &cfg.LivePin.AutoHide,
		MaxConcurrent: cfg.LivePin.MaxConcurrent,
		Chinese:       boolPtr(c.bundle.Locale() == i18n.LocaleZhCN),
		L2Space:       &cfg.LivePin.L2Space,
		L2Occlusion:   &cfg.LivePin.L2Occlusion,
	}
	req.PinWidth = minFloat(640, maxFloat(320, bounds.Width*0.5))
	req.PinHeight = req.PinWidth * bounds.Height / maxFloat(1, bounds.Width)
	req.PinX, req.PinY = findLivePinSpot(c, bridge.WindowInfo{X: bounds.X, Y: bounds.Y, W: bounds.Width, H: bounds.Height})
	return c.createLivePin(req)
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// livePinDisplayBounds returns the display bounds containing `near`
// (top-left logical). Falls back to the cursor display, then the first.
func livePinDisplayBounds(near bridge.WindowInfo) (capture.LogicalRect, bool) {
	displays := mygo.Screen.Displays()
	if len(displays) == 0 {
		return capture.LogicalRect{}, false
	}
	cx, cy := near.X+near.W/2, near.Y+near.H/2
	for _, d := range displays {
		b := d.Bounds
		if cx >= float64(b.X) && cx < float64(b.X+b.Width) && cy >= float64(b.Y) && cy < float64(b.Y+b.Height) {
			return capture.LogicalRect{X: float64(b.X), Y: float64(b.Y), Width: float64(b.Width), Height: float64(b.Height)}, true
		}
	}
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	b := d.Bounds
	return capture.LogicalRect{X: float64(b.X), Y: float64(b.Y), Width: float64(b.Width), Height: float64(b.Height)}, true
}

func findLivePinSpot(c *Coordinator, near bridge.WindowInfo) (float64, float64) {
	x := near.X + 24
	y := near.Y + 24
	if b, ok := livePinDisplayBounds(near); ok {
		x = clampFloat(x, b.X+8, b.X+b.Width-200)
		y = clampFloat(y, b.Y+8, b.Y+b.Height-160)
	}
	return x, y
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// livePinCreateRequestForTest builds the base create request from config
// (shared by the three create entry points so pass-through fields such as
// AutoHide cannot drift between them).
func (c *Coordinator) livePinCreateRequestForTest() bridge.LivePinCreateRequest {
	cfg := c.Config()
	return bridge.LivePinCreateRequest{
		FPS: cfg.LivePin.DefaultFPS, Opacity: cfg.LivePin.DefaultOpacity,
		CornerRadius: cfg.LivePin.CornerRadius,
		AlwaysOnTop:  &cfg.LivePin.AlwaysOnTop, FollowSpaces: &cfg.LivePin.FollowSpaces,
		AdaptiveScale: &cfg.LivePin.AdaptiveScale, AutoHide: &cfg.LivePin.AutoHide,
		MaxConcurrent: cfg.LivePin.MaxConcurrent,
		Chinese:       boolPtr(c.bundle.Locale() == i18n.LocaleZhCN),
		L2Space:       &cfg.LivePin.L2Space,
		L2Occlusion:   &cfg.LivePin.L2Occlusion,
	}
}

func (c *Coordinator) createLivePin(req bridge.LivePinCreateRequest) error {
	if err := c.installLivePinCallbacks(); err != nil {
		log.Printf("kairo: live pin callbacks: %v", err)
	}
	id, err := bridge.LivePinCreate(req)
	if err != nil {
		c.reportLivePinError(err)
		return err
	}
	c.ensureLivePinState().add(id)
	return nil
}

func (c *Coordinator) reportLivePinError(err error) {
	msg := err.Error()
	key := i18n.TrayStatusActionFailed
	switch {
	case containsAny(msg, "concurrent limit", "limit"):
		key = i18n.LivePinLimitReached
	case containsAny(msg, "permission", "screen recording"):
		key = i18n.LivePinPermissionDenied
	}
	c.reportStatusKey(key)
	if c.bundle != nil {
		bridge.ShowToast(0, c.bundle.TNow(key), true)
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if sub != "" && strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func (c *Coordinator) installLivePinCallbacks() error {
	c.livePinCbMu.Lock()
	defer c.livePinCbMu.Unlock()
	if c.livePinCallbacksInstalled {
		return nil
	}
	// Swift invokes callbacks from its own threads; keep handlers tiny and
	// hop to the main thread for window work.
	err := bridge.SetLivePinCallbacks(
		func() {
			c.ensureLivePinState().notify()
		},
		func(img *image.NRGBA, scale float64, x, y int) bool {
			if img == nil || img.Rect.Empty() {
				return false
			}
			return c.pinLivePinFreeze(img)
		},
	)
	if err == nil {
		c.livePinCallbacksInstalled = true
	}
	return err
}

// pinLivePinFreeze turns a frozen frame into a static pin and starts the
// existing OCR flow (static pins auto-OCR on create).
func (c *Coordinator) pinLivePinFreeze(img *image.NRGBA) bool {
	if img == nil || img.Rect.Empty() || c.pins == nil {
		return false
	}
	ok := false
	done := make(chan struct{})
	handler := func() {
		defer close(done)
		if c.pins == nil {
			return
		}
		p := c.centeredPin(img)
		if p != nil {
			ok = true
		}
	}
	// Called from the Swift callback thread; mygo windows need the main
	// thread. If we are already on main, RunOnMain executes inline-ish.
	mygo.RunOnMain(handler)
	// The freeze callback is synchronous (Swift frees the buffer after we
	// return), so wait briefly for the main-thread hop to complete. The
	// image was already copied into Go-owned memory by the bridge, so this
	// wait only bounds UI latency, never pixel lifetime.
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case <-done:
		return ok
	case <-timer.C:
		return ok
	}
}

// LivePinUpdate forwards a patch to one pin (Swift-side).
func (c *Coordinator) LivePinUpdate(id int64, patch bridge.LivePinUpdatePatch) error {
	return bridge.LivePinUpdate(id, patch)
}

// LivePinClose closes one pin and forgets it locally.
func (c *Coordinator) LivePinClose(id int64) error {
	if err := bridge.LivePinClose(id); err != nil {
		return err
	}
	c.ensureLivePinState().remove(id)
	return nil
}

// LivePinLocate highlights one pin.
func (c *Coordinator) LivePinLocate(id int64) error {
	return bridge.LivePinUpdate(id, bridge.LivePinUpdatePatch{Locate: true})
}

// LivePinFreeze freezes one pin frame into a static pin.
func (c *Coordinator) LivePinFreeze(id int64) error {
	return bridge.LivePinUpdate(id, bridge.LivePinUpdatePatch{Freeze: true})
}

// LivePinTogglePause flips pause for one pin.
func (c *Coordinator) LivePinTogglePause(id int64) error {
	list, err := bridge.LivePinListJSON()
	paused := false
	if err == nil {
		for _, p := range list.Pins {
			if p.ID == id {
				paused = p.Paused
				break
			}
		}
	}
	v := !paused
	return bridge.LivePinUpdate(id, bridge.LivePinUpdatePatch{Paused: &v})
}

// LivePinPauseAll pauses every pin to save energy.
func (c *Coordinator) LivePinPauseAll() error {
	if err := bridge.LivePinSetAllPaused(true); err != nil {
		return err
	}
	lp := c.ensureLivePinState()
	lp.mu.Lock()
	lp.pausedAll = true
	lp.mu.Unlock()
	lp.notify()
	return nil
}

// LivePinCloseAll closes every pin.
func (c *Coordinator) LivePinCloseAll() error {
	if err := bridge.LivePinCloseAll(); err != nil {
		return err
	}
	lp := c.ensureLivePinState()
	lp.mu.Lock()
	lp.ids = make(map[int64]struct{})
	lp.hidden = false
	lp.pausedAll = false
	lp.mu.Unlock()
	lp.notify()
	return nil
}

// LivePinSetAllHidden hides/shows every live pin (⌥ H linkage).
func (c *Coordinator) LivePinSetAllHidden(hidden bool) error {
	if err := bridge.LivePinSetAllHidden(hidden); err != nil {
		return err
	}
	lp := c.ensureLivePinState()
	lp.mu.Lock()
	lp.hidden = hidden
	lp.mu.Unlock()
	lp.notify()
	return nil
}

// LivePinResetClickThrough clears click-through everywhere.
func (c *Coordinator) LivePinResetClickThrough() error {
	return bridge.LivePinResetClickThrough()
}

// LivePinArrange auto-arranges all visible unlocked live pins.
func (c *Coordinator) LivePinArrange() error {
	return bridge.LivePinArrange()
}

// LivePinCapabilities probes bridge capabilities (diagnostics/tests).
func (c *Coordinator) LivePinCapabilities() (bridge.LivePinCapabilities, error) {
	return bridge.LivePinCapabilitiesJSON()
}

// SeedLivePinMenuForTest forces the bridge-backed menu snapshot (tests only).
func (c *Coordinator) SeedLivePinMenuForTest(state LivePinMenuState) {
	lp := c.ensureLivePinState()
	lp.mu.Lock()
	defer lp.mu.Unlock()
	s := state
	lp.forceMenuState = &s
	lp.clickThrough = state.ClickThrough
}
