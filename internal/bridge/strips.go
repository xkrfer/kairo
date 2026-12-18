package bridge

import (
	"context"
	"fmt"
	"image"
	"math"
	"sort"

	"golang.org/x/image/draw"
)

const stripSize = 960
const stripBleed = 96

type recognizeFunc func(context.Context, *image.NRGBA) (OCRResult, error)

type StripError struct {
	Region image.Rectangle
	Cause  error
}

func (e *StripError) Error() string { return fmt.Sprintf("ocr: strip %v: %v", e.Region, e.Cause) }
func (e *StripError) Unwrap() error { return e.Cause }

// Only the strip entering the native bridge needs a tightly packed buffer.
// Never return partial text: a failed scan must not look like a clean redaction.
func recognizeStrips(ctx context.Context, img *image.NRGBA, run recognizeFunc) (OCRResult, error) {
	if err := ctx.Err(); err != nil {
		return OCRResult{}, err
	}
	if img == nil || img.Rect.Empty() {
		return OCRResult{}, fmt.Errorf("ocr: empty input")
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	length, short := max(w, h), min(w, h)
	if length <= 1800 || length < short*2 && length <= 4096 {
		return run(ctx, img)
	}
	vertical := h >= w
	bleed := stripBleed
	if !vertical { // A horizontal seam cuts across words, not just line height.
		bleed = 384
	}
	var out OCRResult
	for start := 0; start < length; start += stripSize {
		if err := ctx.Err(); err != nil {
			return OCRResult{}, err
		}
		end := min(length, start+stripSize)
		lo, hi := max(0, start-bleed), min(length, end+bleed)
		r := image.Rect(lo, 0, hi, h)
		if vertical {
			r = image.Rect(0, lo, w, hi)
		}
		part, err := run(ctx, img.SubImage(r.Add(img.Rect.Min)).(*image.NRGBA))
		if err != nil {
			pending := image.Rect(start, 0, w, h)
			if vertical {
				pending = image.Rect(0, start, w, h)
			}
			return OCRResult{}, &StripError{Region: pending, Cause: err}
		}
		if err = ctx.Err(); err != nil {
			return OCRResult{}, err
		}
		merge := func(dst *[]OCRBlock, blocks []OCRBlock) {
			for _, b := range blocks {
				if b.W <= 0 || b.H <= 0 {
					continue
				}
				center := float64(lo) + (b.X+b.W/2)*float64(hi-lo)
				if vertical {
					center = float64(lo) + (1-b.Y-b.H/2)*float64(hi-lo)
				}
				if center < float64(start) || center >= float64(end) {
					continue
				}
				b.X = (float64(r.Min.X) + b.X*float64(r.Dx())) / float64(w)
				b.Y = (float64(h-r.Max.Y) + b.Y*float64(r.Dy())) / float64(h)
				b.W *= float64(r.Dx()) / float64(w)
				b.H *= float64(r.Dy()) / float64(h)
				*dst = mergeObservation(*dst, b)
			}
		}
		merge(&out.Blocks, part.Blocks)
		merge(&out.CodeBounds, part.CodeBounds)
	}
	// A QR code can straddle an entire overlap. A bounded overview gives
	// Vision another chance to locate it; never use its reduced text boxes.
	if length > stripSize && short >= 64 {
		size := image.Rect(0, 0, max(1, w*1600/length), max(1, h*1600/length))
		overview := image.NewNRGBA(size)
		draw.ApproxBiLinear.Scale(overview, size, img, img.Rect, draw.Src, nil)
		res, err := run(ctx, overview)
		if err != nil {
			return OCRResult{}, fmt.Errorf("ocr: overview: %w", err)
		}
		for _, b := range res.CodeBounds {
			out.CodeBounds = mergeObservation(out.CodeBounds, b)
		}
	}
	if err := ctx.Err(); err != nil {
		return OCRResult{}, err
	}
	order := func(blocks []OCRBlock) {
		sort.SliceStable(blocks, func(i, j int) bool {
			a, b := blocks[i], blocks[j]
			ay, by := a.Y+a.H/2, b.Y+b.H/2
			if ay == by {
				return a.X < b.X
			}
			return ay > by
		})
	}
	order(out.Blocks)
	order(out.CodeBounds)
	for _, b := range out.CodeBounds {
		out.Barcodes = append(out.Barcodes, b.Text)
	}
	return out, nil
}

func mergeObservation(dst []OCRBlock, b OCRBlock) []OCRBlock {
	for i := len(dst) - 1; i >= 0; i-- {
		a := dst[i]
		if math.Abs(a.Y-b.Y) > max(a.H, b.H) {
			continue
		}
		dx := min(a.X+a.W, b.X+b.W) - max(a.X, b.X)
		dy := min(a.Y+a.H, b.Y+b.H) - max(a.Y, b.Y)
		if dx > 0 && dy > 0 && dx*dy > .65*max(a.W*a.H, b.W*b.H) {
			if b.Confidence > a.Confidence {
				dst[i] = b
			}
			return dst
		}
	}
	return append(dst, b)
}
