package annotate

import (
	"image"
	"image/color"
	"testing"
)

func testBase(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x*7 + y*3) % 251),
				G: uint8((x*5 + y*11) % 241),
				B: uint8((x*13 + y*2) % 239),
				A: 255,
			})
		}
	}
	return img
}

func sampleStyle(c color.NRGBA) Style {
	return Style{Color: c, LineWidth: 4, FontSize: 24}
}

func countChanged(a, b *image.NRGBA, r image.Rectangle) int {
	r = r.Intersect(image.Rect(0, 0, a.Rect.Dx(), a.Rect.Dy()))
	changed := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if a.NRGBAAt(x, y) != b.NRGBAAt(x, y) {
				changed++
			}
		}
	}
	return changed
}

func allAnnotations() []Annotation {
	return []Annotation{
		{ID: "rect", Kind: KindRect, Start: Point{10, 10}, End: Point{50, 40}, Style: sampleStyle(color.NRGBA{R: 255, A: 255})},
		{ID: "ellipse", Kind: KindEllipse, Start: Point{60, 10}, End: Point{100, 40}, Style: sampleStyle(color.NRGBA{G: 255, A: 255})},
		{ID: "arrow", Kind: KindArrow, Start: Point{110, 40}, End: Point{150, 10}, Style: sampleStyle(color.NRGBA{B: 255, A: 255})},
		{ID: "line", Kind: KindLine, Start: Point{10, 60}, End: Point{50, 60}, Style: sampleStyle(color.NRGBA{R: 255, G: 255, A: 255})},
		{ID: "brush", Kind: KindBrush, Points: []Point{{60, 70}, {70, 78}, {80, 66}, {90, 74}}, Style: sampleStyle(color.NRGBA{R: 255, B: 255, A: 255})},
		{ID: "text", Kind: KindText, Start: Point{110, 60}, Text: "Hi", Style: Style{Color: color.NRGBA{A: 255}, FontSize: 28}},
		{ID: "mosaic", Kind: KindMosaic, Start: Point{10, 90}, End: Point{50, 130}, BlockSize: 8},
		{ID: "blur", Kind: KindBlur, Start: Point{100, 90}, End: Point{140, 130}, BlurRadius: 5},
	}
}

func TestCompositeEightTools(t *testing.T) {
	base := testBase(240, 160)
	original := cloneImage(base)
	out := Composite(base, allAnnotations())
	if out == nil || out.Rect.Dx() != 240 || out.Rect.Dy() != 160 || out.Stride != 240*4 {
		t.Fatalf("unexpected output image: %#v", out)
	}
	for y := 0; y < 160; y++ {
		for x := 0; x < 240; x++ {
			if base.NRGBAAt(x, y) != original.NRGBAAt(x, y) {
				t.Fatalf("Composite mutated source at %d,%d", x, y)
			}
		}
	}
	for _, ann := range allAnnotations() {
		b := ann.Bounds()
		r := image.Rect(int(b.X)-2, int(b.Y)-2, int(b.X+b.W)+2, int(b.Y+b.H)+2)
		if changed := countChanged(original, out, r); changed == 0 {
			t.Errorf("annotation %s (%s) did not change pixels in bounds %v", ann.ID, ann.Kind, r)
		}
	}
	if countChanged(original, out, image.Rect(220, 140, 240, 160)) != 0 {
		t.Fatal("annotation changed pixels outside its area")
	}
}

func TestCompositeEachToolIndividually(t *testing.T) {
	base := testBase(200, 140)
	for _, ann := range allAnnotations() {
		out := Composite(base, []Annotation{ann})
		b := ann.Bounds()
		r := image.Rect(int(b.X)-4, int(b.Y)-4, int(b.X+b.W)+4, int(b.Y+b.H)+4)
		if changed := countChanged(base, out, r); changed == 0 {
			t.Errorf("tool %s produced no pixel changes", ann.Kind)
		}
	}
}

func TestCommandStackUndoRedoAndClear(t *testing.T) {
	stack := NewCommandStack()
	a1 := Annotation{Kind: KindRect, Start: Point{1, 1}, End: Point{10, 10}}
	a2 := Annotation{Kind: KindLine, Start: Point{2, 2}, End: Point{20, 20}}
	stack.Add(a1)
	stack.Add(a2)
	if stack.Len() != 2 || len(stack.Items()) != 2 {
		t.Fatal("expected two annotations")
	}
	if !stack.Undo() {
		t.Fatal("undo returned false")
	}
	if stack.Len() != 1 || stack.Items()[0].Kind != KindRect {
		t.Fatalf("after undo: %+v", stack.Items())
	}
	if !stack.Redo() {
		t.Fatal("redo returned false")
	}
	if stack.Len() != 2 {
		t.Fatal("redo did not restore second annotation")
	}
	stack.Clear()
	if stack.Len() != 0 {
		t.Fatal("clear did not remove annotations")
	}
	if !stack.Undo() {
		t.Fatal("clear should be undoable")
	}
	if stack.Len() != 2 {
		t.Fatal("undo clear did not restore annotations")
	}
	if !stack.Redo() {
		t.Fatal("redo clear failed")
	}
	if stack.Len() != 0 {
		t.Fatal("redo clear should empty annotations")
	}
	stack.Add(a1)
	if stack.CanRedo() {
		t.Fatal("new Add must clear redo stack")
	}
}

func TestMosaicAndBlurClipOutOfBounds(t *testing.T) {
	base := testBase(64, 64)
	anns := []Annotation{
		{ID: "m", Kind: KindMosaic, Start: Point{-20, -10}, End: Point{30, 30}, BlockSize: 6},
		{ID: "b", Kind: KindBlur, Start: Point{50, 50}, End: Point{120, 120}, BlurRadius: 4},
		{ID: "outside", Kind: KindMosaic, Start: Point{200, 200}, End: Point{240, 240}, BlockSize: 8},
	}
	out := Composite(base, anns)
	if countChanged(base, out, image.Rect(1, 1, 29, 29)) == 0 {
		t.Fatal("clipped mosaic did not affect in-bounds area")
	}
	if countChanged(base, out, image.Rect(49, 49, 64, 64)) == 0 {
		t.Fatal("clipped blur did not affect in-bounds area")
	}
	if countChanged(base, out, image.Rect(36, 36, 48, 48)) != 0 {
		t.Fatal("filters leaked outside their regions")
	}
}

func TestMosaicBlurRegionCacheReuse(t *testing.T) {
	base := testBase(64, 64)
	cache := NewRegionCache()
	anns := []Annotation{{ID: "m", Kind: KindMosaic, Start: Point{4, 4}, End: Point{28, 28}, BlockSize: 4}}
	first := CompositeWithCache(base, anns, cache, "rev-1")
	_, missesAfterFirst := cache.Stats()
	if missesAfterFirst == 0 {
		t.Fatal("expected cache miss on first render")
	}
	second := CompositeWithCache(base, anns, cache, "rev-1")
	hits, misses := cache.Stats()
	if hits == 0 || misses != missesAfterFirst {
		t.Fatalf("expected cache hit, hits=%d misses=%d", hits, misses)
	}
	if countChanged(first, second, image.Rect(0, 0, 64, 64)) != 0 {
		t.Fatal("cached render differs from first render")
	}
	_ = CompositeWithCache(base, anns, cache, "rev-2")
	_, missesAfterSecondRev := cache.Stats()
	if missesAfterSecondRev <= missesAfterFirst {
		t.Fatal("new cache key did not invalidate cached region")
	}
}

// BreakCheck: if local filter clipping were removed or applied globally, pixels
// outside the out-of-bounds mosaic/blur would change and this test fails.
func TestBreakCheckLocalFilterGuard(t *testing.T) {
	base := testBase(48, 48)
	out := Composite(base, []Annotation{
		{ID: "edge", Kind: KindBlur, Start: Point{32, 32}, End: Point{96, 96}, BlurRadius: 3},
	})
	if changed := countChanged(base, out, image.Rect(0, 0, 30, 30)); changed != 0 {
		t.Fatalf("filter guard broken: %d pixels changed outside local region", changed)
	}
	if changed := countChanged(base, out, image.Rect(34, 34, 47, 47)); changed == 0 {
		t.Fatal("filter guard broken: local region was not blurred")
	}
}
