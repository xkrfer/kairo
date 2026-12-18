package bridge

import (
	"context"
	"errors"
	"image"
	"math"
	"testing"
)

func TestStripGeometryAndCancellation(t *testing.T) {
	for _, vertical := range []bool{true, false} {
		w, h := 3000, 240
		if vertical {
			w, h = h, w
		}
		img := image.NewNRGBA(image.Rect(30, 70, 30+w, 70+h))
		calls := 0
		run := func(ctx context.Context, part *image.NRGBA) (OCRResult, error) {
			calls++
			if part.Rect.Min.X == 0 {
				return OCRResult{}, nil
			}
			a := part.Rect.Sub(img.Rect.Min)
			var blocks []OCRBlock
			for _, p := range []int{30, 960, 1919, 2950} {
				x, y := p, 40
				if vertical {
					x, y = y, x
				}
				if !image.Pt(x, y).In(a) {
					continue
				}
				blocks = append(blocks, OCRBlock{Text: "same", X: float64(x-5-a.Min.X) / float64(a.Dx()), Y: float64(a.Max.Y-y-5) / float64(a.Dy()), W: 10 / float64(a.Dx()), H: 10 / float64(a.Dy())})
			}
			return OCRResult{Blocks: blocks, CodeBounds: blocks}, nil
		}
		res, err := recognizeStrips(context.Background(), img, run)
		if err != nil || len(res.Blocks) != 4 || len(res.Barcodes) != 4 {
			t.Fatalf("geometry: %+v %v", res, err)
		}
		for i, p := range []int{30, 960, 1919, 2950} {
			b := res.Blocks[i]
			center := (b.X + b.W/2) * float64(w)
			if vertical {
				center = (1 - b.Y - b.H/2) * float64(h)
			}
			if math.Abs(center-float64(p)) > .01 {
				t.Fatal(center, p)
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		calls = 0
		res, err = recognizeStrips(ctx, img, func(ctx context.Context, part *image.NRGBA) (OCRResult, error) { cancel(); return run(ctx, part) })
		if !errors.Is(err, context.Canceled) || calls != 1 || len(res.Blocks) > 0 {
			t.Fatal("cancellation leaked partial scan")
		}
	}
}

func TestStripFailureDiscardsEarlierResults(t *testing.T) {
	failed := errors.New("vision unavailable")
	calls := 0
	result, err := recognizeStrips(context.Background(), image.NewNRGBA(image.Rect(0, 0, 300, 3500)), func(context.Context, *image.NRGBA) (OCRResult, error) {
		calls++
		if calls == 2 {
			return OCRResult{}, failed
		}
		return OCRResult{Blocks: []OCRBlock{{Text: "first", W: .3, H: .1, Y: .7}}}, nil
	})
	if !errors.Is(err, failed) || len(result.Blocks) != 0 || calls != 2 {
		t.Fatal(result, err, calls)
	}
}
