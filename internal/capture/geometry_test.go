package capture

import (
	"image"
	"image/color"
	"testing"
)

func testImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x % 251), G: uint8(y % 241), B: uint8((x + y) % 239), A: 255})
		}
	}
	return img
}

func TestRetinaHiDPISelectionCrop(t *testing.T) {
	img := testImage(2880, 1800)
	m := NewSelectionMapper(2880, 1800, LogicalRect{X: 0, Y: 0, Width: 1440, Height: 900}, 2)
	cropped, rect, err := CropSelection(img, m, Point{X: 100, Y: 50}, Point{X: 400, Y: 300})
	if err != nil {
		t.Fatal(err)
	}
	want := PixelRect{X: 200, Y: 100, Width: 600, Height: 500}
	if rect != want {
		t.Fatalf("rect = %+v, want %+v", rect, want)
	}
	if cropped.Rect.Dx() != 600 || cropped.Rect.Dy() != 500 || cropped.Stride != 600*4 {
		t.Fatalf("cropped size/stride = %v stride=%d", cropped.Rect, cropped.Stride)
	}
	for _, pt := range []image.Point{{0, 0}, {599, 0}, {0, 499}, {599, 499}, {123, 234}} {
		wantColor := img.NRGBAAt(200+pt.X, 100+pt.Y)
		gotColor := cropped.NRGBAAt(pt.X, pt.Y)
		if gotColor != wantColor {
			t.Fatalf("pixel %v = %+v, want %+v", pt, gotColor, wantColor)
		}
	}
}

func TestReverseDragAndClamp(t *testing.T) {
	m := NewSelectionMapper(2880, 1800, LogicalRect{X: 0, Y: 0, Width: 1440, Height: 900}, 2)
	rect, ok := m.PixelRect(Point{X: 500, Y: 400}, Point{X: -20, Y: 950})
	if !ok {
		t.Fatal("expected valid clamped selection")
	}
	want := PixelRect{X: 0, Y: 800, Width: 1000, Height: 1000}
	if rect != want {
		t.Fatalf("rect = %+v, want %+v", rect, want)
	}
}

func TestZeroSelectionRejected(t *testing.T) {
	m := NewSelectionMapper(2880, 1800, LogicalRect{X: 0, Y: 0, Width: 1440, Height: 900}, 2)
	if _, ok := m.PixelRect(Point{X: 10, Y: 10}, Point{X: 10, Y: 20}); ok {
		t.Fatal("zero-width selection must be rejected")
	}
	if _, ok := m.PixelRect(Point{X: -50, Y: -50}, Point{X: -10, Y: -10}); ok {
		t.Fatal("fully out-of-bounds selection must be rejected")
	}
}

func TestMultiDisplayOffsetsAndMixedScale(t *testing.T) {
	mRetina := NewSelectionMapper(2880, 1800, LogicalRect{X: -1440, Y: 0, Width: 1440, Height: 900}, 2)
	mExternal := NewSelectionMapper(1920, 1080, LogicalRect{X: 0, Y: 0, Width: 1920, Height: 1080}, 1)

	r1, ok := mRetina.PixelRectFromGlobal(Point{X: -1340, Y: 50}, Point{X: -1040, Y: 300})
	if !ok {
		t.Fatal("retina selection invalid")
	}
	if r1 != (PixelRect{X: 200, Y: 100, Width: 600, Height: 500}) {
		t.Fatalf("retina global mapping = %+v", r1)
	}
	r2, ok := mExternal.PixelRectFromGlobal(Point{X: 100, Y: 50}, Point{X: 400, Y: 300})
	if !ok {
		t.Fatal("external selection invalid")
	}
	if r2 != (PixelRect{X: 100, Y: 50, Width: 300, Height: 250}) {
		t.Fatalf("external mapping = %+v", r2)
	}
}

func TestCropPhysicalOutOfBounds(t *testing.T) {
	img := testImage(10, 10)
	if _, err := CropPhysical(img, PixelRect{X: 5, Y: 5, Width: 10, Height: 10}); err == nil {
		t.Fatal("expected out of bounds error")
	}
	if _, err := CropPhysical(img, PixelRect{}); err == nil {
		t.Fatal("expected empty selection error")
	}
}

func TestCropPhysicalSubImageStride(t *testing.T) {
	full := testImage(20, 20)
	sub := full.SubImage(image.Rect(5, 5, 15, 15)).(*image.NRGBA)
	cropped, err := CropPhysical(sub, PixelRect{X: 2, Y: 3, Width: 4, Height: 5})
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 5; y++ {
		for x := 0; x < 4; x++ {
			if got, want := cropped.NRGBAAt(x, y), full.NRGBAAt(7+x, 8+y); got != want {
				t.Fatalf("pixel (%d,%d) = %+v, want %+v", x, y, got, want)
			}
		}
	}
}

// BreakCheck: if mapping ignored the display scale or clamping, the HiDPI
// assertions above fail; this test checks the guard directly at the boundary.
func TestBreakCheckHiDPIBoundaryGuard(t *testing.T) {
	m := NewSelectionMapper(2880, 1800, LogicalRect{X: 0, Y: 0, Width: 1440, Height: 900}, 2)
	r, ok := m.PixelRect(Point{X: 0, Y: 0}, Point{X: 1440, Y: 900})
	if !ok || r != (PixelRect{X: 0, Y: 0, Width: 2880, Height: 1800}) {
		t.Fatalf("full-frame boundary mapping broken: %+v ok=%v", r, ok)
	}
}
