package annotate

import (
	"image"
	"math"
)

// applyErase removes objects inside rect by smoothly interpolating surrounding
// border pixels (bilinear / inverse-distance-weighted boundary diffusion).
func applyErase(dst *image.NRGBA, a Annotation) {
	if dst == nil || dst.Rect.Empty() {
		return
	}
	r := normalizeRect(a.Start, a.End)
	if r.Empty() {
		return
	}
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	x0 := clampIntRange(int(math.Floor(r.X)), 0, w-1)
	y0 := clampIntRange(int(math.Floor(r.Y)), 0, h-1)
	x1 := clampIntRange(int(math.Ceil(r.X+r.W)), x0+1, w)
	y1 := clampIntRange(int(math.Ceil(r.Y+r.H)), y0+1, h)
	if x1 <= x0 || y1 <= y0 {
		return
	}

	// Sample 1px outside each of the 4 edges (clamped to image bounds).
	hasLeft := x0 > 0
	hasRight := x1 < w
	hasTop := y0 > 0
	hasBottom := y1 < h

	samplePixel := func(x, y int) (r, g, b float64) {
		x = clampIntRange(x, 0, w-1)
		y = clampIntRange(y, 0, h-1)
		off := y*dst.Stride + x*4
		return float64(dst.Pix[off]), float64(dst.Pix[off+1]), float64(dst.Pix[off+2])
	}

	// Pre-sample a copy of the 4 border rings so writes don't feed back.
	rw := x1 - x0
	rh := y1 - y0
	topEdge := make([][3]float64, rw)
	botEdge := make([][3]float64, rw)
	leftEdge := make([][3]float64, rh)
	rightEdge := make([][3]float64, rh)

	for i := 0; i < rw; i++ {
		tr, tg, tb := samplePixel(x0+i, y0-1)
		topEdge[i] = [3]float64{tr, tg, tb}
		br, bg, bb := samplePixel(x0+i, y1)
		botEdge[i] = [3]float64{br, bg, bb}
	}
	for j := 0; j < rh; j++ {
		lr, lg, lb := samplePixel(x0-1, y0+j)
		leftEdge[j] = [3]float64{lr, lg, lb}
		rr, rg, rb := samplePixel(x1, y0+j)
		rightEdge[j] = [3]float64{rr, rg, rb}
	}

	for j := 0; j < rh; j++ {
		y := y0 + j
		dTop := float64(j + 1)
		dBot := float64(rh - j)
		for i := 0; i < rw; i++ {
			x := x0 + i
			dLeft := float64(i + 1)
			dRight := float64(rw - i)

			var sumR, sumG, sumB, sumW float64
			add := func(px [3]float64, dist float64) {
				weight := 1.0 / (dist * dist)
				sumR += px[0] * weight
				sumG += px[1] * weight
				sumB += px[2] * weight
				sumW += weight
			}
			if hasTop {
				add(topEdge[i], dTop)
			}
			if hasBottom {
				add(botEdge[i], dBot)
			}
			if hasLeft {
				add(leftEdge[j], dLeft)
			}
			if hasRight {
				add(rightEdge[j], dRight)
			}
			if sumW == 0 {
				add(topEdge[i], 1)
			}
			off := y*dst.Stride + x*4
			dst.Pix[off] = uint8(math.Round(sumR / sumW))
			dst.Pix[off+1] = uint8(math.Round(sumG / sumW))
			dst.Pix[off+2] = uint8(math.Round(sumB / sumW))
			dst.Pix[off+3] = 255
		}
	}
}

func clampIntRange(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
