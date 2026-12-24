package capture

import (
	"image"
	"image/color"
	"testing"

	"github.com/xkrfer/kairo/internal/bridge"
)

func TestWindowSnapperHitAndLocalRect(t *testing.T) {
	windows := []bridge.WindowInfo{
		{WindowID: 1, X: 100, Y: 100, W: 400, H: 300, Layer: 0},
		{WindowID: 2, X: 150, Y: 150, W: 200, H: 120, Layer: 0},
		{WindowID: 3, X: 100, Y: 100, W: 400, H: 300, Layer: 5}, // non-normal layer ignored
	}
	snapper := NewWindowSnapper(windows)
	hit, ok := snapper.Hit(Point{X: 160, Y: 160}, 0)
	if !ok || hit.WindowID != 1 {
		t.Fatalf("overlapping hit = %+v ok=%v, want frontmost window 1", hit, ok)
	}
	if _, ok := snapper.Hit(Point{X: 50, Y: 50}, 0); ok {
		t.Fatal("point outside windows must not hit")
	}
	bounds := LogicalRect{X: 50, Y: 80, Width: 500, Height: 400}
	local, ok := snapper.LocalRect(hit, bounds)
	if !ok {
		t.Fatal("expected local rect")
	}
	if local.X != 50 || local.Y != 20 || local.Width != 400 || local.Height != 300 {
		t.Fatalf("local rect = %+v", local)
	}
	// Normal-layer only: a point over only layer 5 must not hit.
	onlyNonNormal := NewWindowSnapper([]bridge.WindowInfo{{WindowID: 4, X: 0, Y: 0, W: 50, H: 50, Layer: 3}})
	if _, ok := onlyNonNormal.Hit(Point{X: 10, Y: 10}, 0); ok {
		t.Fatal("non-normal layer window must be ignored")
	}
}

func TestWindowSnapperLocalRectClampsToDisplay(t *testing.T) {
	snapper := NewWindowSnapper(nil)
	win := bridge.WindowInfo{X: -100, Y: -50, W: 300, H: 200, Layer: 0}
	bounds := LogicalRect{X: 0, Y: 0, Width: 120, Height: 100}
	local, ok := snapper.LocalRect(win, bounds)
	if !ok {
		t.Fatal("expected clamped local rect")
	}
	if local.X != 0 || local.Y != 0 || local.Width != 120 || local.Height != 100 {
		t.Fatalf("clamped local = %+v", local)
	}
}

func TestMagnifierSamplingAndColorFormat(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 3))
	img.SetNRGBA(1, 1, color.NRGBA{R: 0x12, G: 0x34, B: 0xAB, A: 255})
	if c, ok := PixelAt(img, 1, 1); !ok || c.R != 0x12 {
		t.Fatalf("PixelAt = %+v ok=%v", c, ok)
	}
	if _, ok := PixelAt(img, 9, 9); ok {
		t.Fatal("out-of-bounds PixelAt must fail")
	}
	grid := SampleNeighborhood(img, 0, 0, 1)
	if len(grid) != 3 || len(grid[0]) != 3 {
		t.Fatalf("grid shape = %dx%d", len(grid), len(grid[0]))
	}
	// Sampling near top-left clamps out-of-range neighbors to pixel (0,0).
	if grid[0][0] != img.NRGBAAt(0, 0) || grid[2][2] != img.NRGBAAt(1, 1) {
		t.Fatalf("unexpected clamped samples: %+v .. %+v", grid[0][0], grid[2][2])
	}
	hex := FormatHex(color.NRGBA{R: 0x0A, G: 0xFF, B: 0x00, A: 255})
	if hex != "#0AFF00" {
		t.Fatalf("FormatHex = %q", hex)
	}
	if rgb := FormatRGB(color.NRGBA{R: 10, G: 20, B: 30, A: 255}); rgb != "RGB(10, 20, 30)" {
		t.Fatalf("FormatRGB = %q", rgb)
	}
	mapper := NewSelectionMapper(4, 4, LogicalRect{X: 0, Y: 0, Width: 2, Height: 2}, 2)
	px, py, ok := mapper.CursorPixel(Point{X: 1.5, Y: 0.5})
	if !ok || px != 3 || py != 1 {
		t.Fatalf("CursorPixel = (%d,%d) ok=%v", px, py, ok)
	}
}

func TestNudgePixelRectOnePixelAndBounds(t *testing.T) {
	r := PixelRect{X: 10, Y: 10, Width: 100, Height: 80}
	if got := NudgePixelRect(r, 1, -1, 500, 400); got.X != 11 || got.Y != 9 || got.Width != 100 || got.Height != 80 {
		t.Fatalf("1px nudge = %+v", got)
	}
	if got := NudgePixelRect(r, 10, 0, 500, 400); got.X != 20 || got.Width != 100 {
		t.Fatalf("10px nudge = %+v", got)
	}
	if got := NudgePixelRect(r, -50, -50, 500, 400); got.X != 0 || got.Y != 0 || got.Width != 100 || got.Height != 80 {
		t.Fatalf("clamped top-left = %+v", got)
	}
	if got := NudgePixelRect(r, 1000, 1000, 500, 400); got.X != 400 || got.Y != 320 || got.Width != 100 || got.Height != 80 {
		t.Fatalf("clamped bottom-right = %+v", got)
	}
	mapper := NewSelectionMapper(1000, 800, LogicalRect{X: 0, Y: 0, Width: 500, Height: 400}, 2)
	lr := mapper.PixelRectToLogical(PixelRect{X: 20, Y: 40, Width: 200, Height: 100})
	if lr.X != 10 || lr.Y != 20 || lr.Width != 100 || lr.Height != 50 {
		t.Fatalf("PixelRectToLogical = %+v", lr)
	}
}

func TestResizePixelRectAndBounds(t *testing.T) {
	r := PixelRect{X: 10, Y: 20, Width: 100, Height: 80}
	if got := ResizePixelRect(r, 1, -1, 500, 400); got != (PixelRect{X: 10, Y: 20, Width: 101, Height: 79}) {
		t.Fatalf("1px resize = %+v", got)
	}
	if got := ResizePixelRect(r, 10, 10, 500, 400); got != (PixelRect{X: 10, Y: 20, Width: 110, Height: 90}) {
		t.Fatalf("10px resize = %+v", got)
	}
	if got := ResizePixelRect(r, -500, -500, 500, 400); got != (PixelRect{X: 10, Y: 20, Width: 1, Height: 1}) {
		t.Fatalf("min clamp resize = %+v", got)
	}
	if got := ResizePixelRect(r, 1000, 1000, 500, 400); got != (PixelRect{X: 10, Y: 20, Width: 490, Height: 380}) {
		t.Fatalf("max clamp resize = %+v", got)
	}
}

func TestHistoryBoundedEvictionAndNavigation(t *testing.T) {
	h := NewHistory(10)
	if h.Max() != 10 {
		t.Fatalf("max = %d", h.Max())
	}
	for i := 1; i <= 12; i++ {
		f := image.NewNRGBA(image.Rect(0, 0, 1, 1))
		f.SetNRGBA(0, 0, color.NRGBA{R: uint8(i), A: 255})
		h.Push(HistoryEntry{Frame: f, Rect: PixelRect{X: i, Y: i, Width: 10, Height: 10}})
		if h.Len() > 10 {
			t.Fatalf("history exceeded bound: %d", h.Len())
		}
	}
	if h.Len() != 10 {
		t.Fatalf("len = %d, want 10", h.Len())
	}
	entries := h.Entries()
	if entries[0].Rect.X != 3 || entries[9].Rect.X != 12 {
		t.Fatalf("evicted entries = first %+v last %+v", entries[0].Rect, entries[9].Rect)
	}
	prev, ok := h.Older()
	if !ok || prev.Rect.X != 12 {
		t.Fatalf("Older = %+v ok=%v, want newest 12", prev, ok)
	}
	prev2, ok := h.Older()
	if !ok || prev2.Rect.X != 11 {
		t.Fatalf("second Older = %+v", prev2)
	}
	next, ok := h.Newer()
	if !ok || next.Rect.X != 12 {
		t.Fatalf("Newer = %+v ok=%v", next, ok)
	}
	if _, ok := h.Newer(); ok {
		t.Fatal("Newer past newest must fail")
	}
	// Pushing after navigating back truncates the forward branch.
	h.Older() // cursor at 11
	h.Push(HistoryEntry{Frame: imgSolid(99), Rect: PixelRect{X: 99, Y: 99, Width: 1, Height: 1}})
	if h.Len() != 10 {
		t.Fatalf("len after truncation = %d, want 10", h.Len())
	}
	latest, ok := h.Older()
	if !ok || latest.Rect.X != 99 {
		t.Fatalf("latest after truncation = %+v", latest)
	}
	// History with max > 10 is capped.
	if capH := NewHistory(50); capH.Max() != 10 {
		t.Fatalf("capped max = %d", capH.Max())
	}
}

func imgSolid(v uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: v, A: 255})
	return img
}
