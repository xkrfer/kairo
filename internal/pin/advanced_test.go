package pin

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestFitLongPinOnSecondaryScreen(t *testing.T) {
	p := &Pin{image: &image.NRGBA{Rect: image.Rect(0, 0, 1000, 20000)}, deviceScale: 2, zoom: 1, collapsed: true}
	b := p.fittedBounds(mygo.Rectangle{X: -1440, Y: 40, Width: 1440, Height: 1048})
	if p.Collapsed() || b != (mygo.Rectangle{X: -745, Y: 64, Width: 50, Height: 1000}) {
		t.Fatal(b)
	}
	p.ToggleCollapsed()
	p.ToggleCollapsed()
	p.ZoomBy(1.1)
	if w, h := p.WindowSize(); w != 55 || h != 1100 {
		t.Fatal("fit jumped after expanding", w, h)
	}
	p.setZoomAnchored(.05, false)
	if w, h := p.WindowSize(); w != 50 || h != 1000 {
		t.Fatal("corner resize missed fit", w, h)
	}
}

func TestPinKeysUseCurrentPixelsAndRestoreOpacity(t *testing.T) {
	var actions []string
	track := func(name string) func(*image.NRGBA) {
		return func(img *image.NRGBA) {
			if img.Bounds() != image.Rect(0, 0, 50, 100) {
				t.Fatal("outdated image")
			}
			actions = append(actions, name)
		}
	}
	p := &Pin{manager: NewManager(), image: image.NewNRGBA(image.Rect(0, 0, 100, 50)), imgVersion: ui.NewSignal(0), opacity: .82, zoom: 1,
		cb: Callbacks{OnSave: track("save"), OnCopy: track("copy"), OnEdit: track("edit"), OnOCR: track("ocr"), OnTranslate: track("translate")}}
	v := ui.NewTester(p.view, 400, 200)
	defer v.Close()
	v.Key(0, ui.KeyR)
	v.Key(ui.Cmd, ui.KeyS)
	v.Key(0, ui.KeyE)
	v.Key(0, ui.KeyT)
	v.Key(0, ui.KeyY)
	if !slices.Equal(actions, []string{"save", "edit", "ocr", "translate"}) {
		t.Fatal(actions)
	}
	v.Key(0, ui.KeyO)
	if !p.comparing() || p.Opacity() != .55 {
		t.Fatal("compare did not start")
	}
	v.Key(0, ui.KeyO)
	if p.comparing() || p.Opacity() != .82 {
		t.Fatal("opacity not restored")
	}
	v.Key(0, ui.KeyO)
	p.SetOpacity(.71)
	if p.comparing() || p.Opacity() != .71 {
		t.Fatal("manual adjustment lost")
	}
}

func solidPixel(c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 50), G: uint8(y * 100), B: 10, A: 255})
		}
	}
	img.SetNRGBA(0, 0, c)
	return img
}

func TestRotateAndFlipTransforms(t *testing.T) {
	img := solidPixel(color.NRGBA{R: 200, G: 10, B: 20, A: 255})
	cw := Rotate90CW(img)
	if cw.Rect.Dx() != 2 || cw.Rect.Dy() != 3 {
		t.Fatalf("rotate CW size = %v", cw.Rect)
	}
	// (0,0) moves to top-right (1,0) after 90° clockwise.
	if got := cw.NRGBAAt(1, 0); got.R != 200 {
		t.Fatalf("CW top-right = %+v", got)
	}
	ccw := Rotate90CCW(img)
	if ccw.Rect.Dx() != 2 || ccw.Rect.Dy() != 3 {
		t.Fatalf("rotate CCW size = %v", ccw.Rect)
	}
	// (0,0) moves to bottom-left (0,2) after 90° counter-clockwise.
	if got := ccw.NRGBAAt(0, 2); got.R != 200 {
		t.Fatalf("CCW bottom-left = %+v", got)
	}
	// Rotating CW then CCW restores the original image.
	restored := Rotate90CCW(cw)
	for y := 0; y < img.Rect.Dy(); y++ {
		for x := 0; x < img.Rect.Dx(); x++ {
			if restored.NRGBAAt(x, y) != img.NRGBAAt(x, y) {
				t.Fatalf("roundtrip mismatch at %d,%d", x, y)
			}
		}
	}
	fh := FlipHorizontal(img)
	if got := fh.NRGBAAt(2, 0); got.R != 200 {
		t.Fatalf("flip H marks (0,0) at (2,0): %+v", got)
	}
	fv := FlipVertical(img)
	origBottomLeft := img.NRGBAAt(0, 1)
	if got := fv.NRGBAAt(0, 0); got != origBottomLeft {
		t.Fatalf("flip V top-left = %+v, want %+v", got, origBottomLeft)
	}
	if fh.Rect != img.Rect || fv.Rect != img.Rect {
		t.Fatal("flip must preserve dimensions")
	}
}

func TestPinTransformUpdatesImageAndSize(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 100, 50))
	p := &Pin{image: img, deviceScale: 1, zoom: 1}
	p.RotateCW()
	got := p.Image()
	if got.Rect.Dx() != 50 || got.Rect.Dy() != 100 {
		t.Fatalf("rotated pin image size = %v", got.Rect)
	}
	w, h := p.WindowSize()
	if w != 50 || h != 100 {
		t.Fatalf("window size after rotation = %d,%d", w, h)
	}
	p.FlipH()
	if p.Image().Rect.Dx() != 50 || p.Image().Rect.Dy() != 100 {
		t.Fatal("flip changed dimensions")
	}
}

func TestPinThumbnailToggleRestoresSizeAndZoom(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	p := &Pin{image: img, deviceScale: 1, zoom: 1}
	p.ZoomBy(1.5)
	if w, h := p.WindowSize(); w != 300 || h != 150 {
		t.Fatalf("zoomed size = %d,%d", w, h)
	}
	if collapsed := p.ToggleCollapsed(); !collapsed || !p.Collapsed() {
		t.Fatal("expected collapsed state")
	}
	w, h := p.WindowSize()
	if h != 96 || w != 192 {
		t.Fatalf("thumbnail size = %d,%d, want 192x96", w, h)
	}
	if collapsed := p.ToggleCollapsed(); collapsed || p.Collapsed() {
		t.Fatal("expected expanded state")
	}
	if got := p.Zoom(); got != 1.5 {
		t.Fatalf("zoom after restore = %v, want 1.5", got)
	}
	if w, h := p.WindowSize(); w != 300 || h != 150 {
		t.Fatalf("restored size = %d,%d", w, h)
	}
	tw, th := ThumbnailSize(100, 300, 96)
	if tw != 96 || th != 288 {
		t.Fatalf("portrait ThumbnailSize = %v,%v", tw, th)
	}
}

func TestMenuStateAfterClosingHiddenPins(t *testing.T) {
	m := NewManager()
	if m.ToggleHidden() {
		t.Fatal("toggling with no pins must not hide the next one")
	}
	p := &Pin{manager: m}
	m.pins[1] = p
	m.pins[2] = &Pin{manager: m}
	var got MenuState
	m.SetOnChange(func() { got = m.MenuState() })
	p.pinHovered = true
	p.barHovered = true
	p.toolbarPinned = true
	p.SetClickThrough(true)
	if !got.HasPins || !got.ClickThrough {
		t.Fatal("missing click-through recovery")
	}
	if p.pinHovered || p.barHovered || p.toolbarPinned {
		t.Fatal("click-through left toolbar hover/pin state active")
	}
	p.setPinHovered(true)
	if p.pinHovered {
		t.Fatal("hover reactivated while click-through is enabled")
	}
	m.HideAll()
	if !got.Hidden {
		t.Fatal("menu did not offer to restore hidden pins")
	}
	m.remove(1)
	if got.ClickThrough || !got.Hidden {
		t.Fatal("stale click-through state")
	}
	m.remove(2)
	if got != (MenuState{}) || m.Hidden() {
		t.Fatal("closing the last pin must reset visibility")
	}
}

func TestManagerVisibilityAndFollowSpacesState(t *testing.T) {
	m := NewManager()
	p1 := &Pin{image: image.NewNRGBA(image.Rect(0, 0, 10, 10)), deviceScale: 1, zoom: 1}
	p2 := &Pin{image: image.NewNRGBA(image.Rect(0, 0, 10, 10)), deviceScale: 1, zoom: 1}
	m.pins[1] = p1
	m.pins[2] = p2
	if m.Hidden() {
		t.Fatal("new manager must not be hidden")
	}
	if !m.FollowSpaces() {
		t.Fatal("default followSpaces must be true")
	}
	if hidden := m.ToggleHidden(); !hidden || !m.Hidden() || !p1.Hidden() || !p2.Hidden() {
		t.Fatal("hide all did not set hidden state")
	}
	if hidden := m.ToggleHidden(); hidden || m.Hidden() || p1.Hidden() || p2.Hidden() {
		t.Fatal("show all did not restore visible state")
	}
	m.HideAll()
	m.ShowAll()
	m.SetFollowSpaces(false)
	if m.FollowSpaces() || p1.FollowSpaces() || p2.FollowSpaces() {
		t.Fatal("SetFollowSpaces did not update existing pins")
	}
	m.SetFollowSpaces(true)
	if !p1.FollowSpaces() || !p2.FollowSpaces() {
		t.Fatal("SetFollowSpaces true did not update existing pins")
	}
}

func TestRenderTextCard(t *testing.T) {
	card := RenderTextCard("Hello clipboard 中文贴图文本测试", 720)
	if card == nil || card.Rect.Dx() < 240 || card.Rect.Dy() < 80 {
		t.Fatalf("unexpected card: %v", card)
	}
	if card.Rect.Dx() > 720 {
		t.Fatalf("card exceeded max width: %d", card.Rect.Dx())
	}
	dark := 0
	for i := 0; i+3 < len(card.Pix); i += 4 {
		if card.Pix[i] < 128 && card.Pix[i+1] < 128 && card.Pix[i+2] < 128 {
			dark++
		}
	}
	if dark == 0 {
		t.Fatal("text card rendered no dark glyph pixels")
	}
	if RenderTextCard("   ", 720) != nil {
		t.Fatal("blank text must return nil")
	}
	long := ""
	for i := 0; i < 800; i++ {
		long += "长文本 "
	}
	if wrapped := RenderTextCard(long, 400); wrapped == nil || wrapped.Rect.Dy() <= card.Rect.Dy() {
		t.Fatal("long text card did not wrap to a taller image")
	}
}
