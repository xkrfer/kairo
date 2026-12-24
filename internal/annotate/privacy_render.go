package annotate

import (
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"sort"
)

// sampleOuterMedianColor samples the 2 px ring outside r and returns its
// component-wise median opaque RGB color. This allows clean, irreversible
// background erasure before drawing barcode stripes or avatar placeholders.
func sampleOuterMedianColor(img *image.NRGBA, r image.Rectangle) color.NRGBA {
	if img == nil || img.Rect.Empty() {
		return color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	var rs, gs, bs []uint8
	add := func(x, y int) {
		if x < 0 || y < 0 || x >= w || y >= h {
			return
		}
		off := y*img.Stride + x*4
		rs = append(rs, img.Pix[off])
		gs = append(gs, img.Pix[off+1])
		bs = append(bs, img.Pix[off+2])
	}

	stepX := max(1, r.Dx()/24)
	stepY := max(1, r.Dy()/24)
	for ring := 1; ring <= 2; ring++ {
		topY := r.Min.Y - ring
		botY := r.Max.Y - 1 + ring
		for x := r.Min.X; x < r.Max.X; x += stepX {
			add(x, topY)
			add(x, botY)
		}
		leftX := r.Min.X - ring
		rightX := r.Max.X - 1 + ring
		for y := r.Min.Y; y < r.Max.Y; y += stepY {
			add(leftX, y)
			add(rightX, y)
		}
	}
	if len(rs) == 0 {
		// Fall back to image corners if rect covers the full image.
		add(0, 0)
		add(w-1, 0)
		add(0, h-1)
		add(w-1, h-1)
	}
	if len(rs) == 0 {
		return color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i] < rs[j] })
	sort.Slice(gs, func(i, j int) bool { return gs[i] < gs[j] })
	sort.Slice(bs, func(i, j int) bool { return bs[i] < bs[j] })
	mid := len(rs) / 2
	return color.NRGBA{R: rs[mid], G: gs[mid], B: bs[mid], A: 255}
}

func resolveRedactionBg(dst *image.NRGBA, r image.Rectangle, a Annotation) color.NRGBA {
	if a.AutoBgColor.A > 0 {
		bg := a.AutoBgColor
		bg.A = 255
		return bg
	}
	return sampleOuterMedianColor(dst, r)
}

func fillOpaqueRect(dst *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	c.A = 255
	clipped := r.Intersect(image.Rect(0, 0, dst.Rect.Dx(), dst.Rect.Dy()))
	for y := clipped.Min.Y; y < clipped.Max.Y; y++ {
		off := y*dst.Stride + clipped.Min.X*4
		for x := clipped.Min.X; x < clipped.Max.X; x++ {
			dst.Pix[off] = c.R
			dst.Pix[off+1] = c.G
			dst.Pix[off+2] = c.B
			dst.Pix[off+3] = 255
			off += 4
		}
	}
}

// renderBarcodeRedaction first destroys every original pixel with the sampled
// local background color, then draws deterministic high-contrast barcode bars.
func renderBarcodeRedaction(dst *image.NRGBA, r image.Rectangle, a Annotation) {
	bg := resolveRedactionBg(dst, r, a)
	// Step 1: 100% destructive background erasure so nothing can leak through gaps.
	fillOpaqueRect(dst, r, bg)

	rw, rh := r.Dx(), r.Dy()
	if rw < 4 || rh < 4 {
		return
	}
	ink := color.NRGBA{R: 28, G: 28, B: 30, A: 255}
	if !isLightColor(bg) {
		ink = color.NRGBA{R: 229, G: 231, B: 235, A: 255}
	}

	// Deterministic pseudo-random barcode pattern seeded by region identity/bounds.
	h := fnv.New64a()
	_, _ = h.Write([]byte(a.ID))
	_, _ = h.Write([]byte(a.AutoCategory))
	seed := h.Sum64() ^ uint64(r.Min.X)*0x9e3779b97f4a7c15 ^ uint64(r.Min.Y)*0xbf58476d1ce4e5b9 ^ uint64(rw<<16|rh)
	nextRand := func() uint64 {
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		return seed
	}

	// Scale bar unit cleanly to glyph height so Retina 2x and 1x look crisp.
	unit := max(1, int(math.Round(float64(rh)/11.0)))
	if unit > 5 {
		unit = 5
	}
	padY := max(1, int(math.Round(float64(rh)*0.10)))
	padX := max(1, unit/2)
	y0 := r.Min.Y + padY
	y1 := r.Max.Y - padY
	if y1 <= y0 {
		y0, y1 = r.Min.Y, r.Max.Y
	}
	x := r.Min.X + padX
	maxX := r.Max.X - padX
	drawBar := true
	for x < maxX {
		var mult int
		if drawBar {
			// Bar widths: 1x, 2x, or 3x unit.
			switch nextRand() % 6 {
			case 0, 1:
				mult = 1
			case 2, 3, 4:
				mult = 2
			default:
				mult = 3
			}
		} else {
			// Gap widths: 1x or 2x unit.
			if nextRand()%3 == 0 {
				mult = 2
			} else {
				mult = 1
			}
		}
		barW := mult * unit
		if x+barW > maxX {
			barW = maxX - x
		}
		if drawBar && barW > 0 {
			fillOpaqueRect(dst, image.Rect(x, y0, x+barW, y1), ink)
		}
		x += barW
		drawBar = !drawBar
	}
}

// renderAvatarRedaction erases the original avatar with local background color
// and paints a crisp circular generic silhouette avatar placeholder.
func renderAvatarRedaction(dst *image.NRGBA, r image.Rectangle, a Annotation) {
	bg := resolveRedactionBg(dst, r, a)
	// Slightly bleed background fill by 2 px to clean rounded corner anti-aliasing.
	eraseRect := image.Rect(r.Min.X-2, r.Min.Y-2, r.Max.X+2, r.Max.Y+2)
	fillOpaqueRect(dst, eraseRect, bg)

	rw, rh := r.Dx(), r.Dy()
	if rw < 6 || rh < 6 {
		return
	}
	cx := float64(r.Min.X) + float64(rw)/2.0
	cy := float64(r.Min.Y) + float64(rh)/2.0
	radius := math.Min(float64(rw), float64(rh)) * 0.48
	if radius < 3 {
		return
	}

	circleCol := color.NRGBA{R: 207, G: 207, B: 212, A: 255}
	glyphCol := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	if !isLightColor(bg) {
		circleCol = color.NRGBA{R: 72, G: 72, B: 74, A: 255}
		glyphCol = color.NRGBA{R: 229, G: 229, B: 234, A: 255}
	}

	headCX, headCY, headR := cx, cy-radius*0.18, radius*0.30
	bodyCX, bodyCY, bodyR := cx, cy+radius*0.80, radius*0.66

	minX := max(0, int(math.Floor(cx-radius-1)))
	minY := max(0, int(math.Floor(cy-radius-1)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(cx+radius+1)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(cy+radius+1)))

	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			circleCov := clamp01(radius + 0.5 - math.Hypot(px-cx, py-cy))
			if circleCov <= 0 {
				continue
			}
			blendPixel(dst, x, y, circleCol, circleCov)

			headCov := clamp01(headR + 0.5 - math.Hypot(px-headCX, py-headCY))
			bodyCov := clamp01(bodyR + 0.5 - math.Hypot(px-bodyCX, py-bodyCY))
			glyphCov := math.Max(headCov, bodyCov) * circleCov
			if glyphCov > 0 {
				blendPixel(dst, x, y, glyphCol, glyphCov)
			}
		}
	}
}

// renderSolidRedaction destroys the underlying pixels and paints a clean rounded
// solid redaction pill adapted to light or dark backgrounds.
func renderSolidRedaction(dst *image.NRGBA, r image.Rectangle, a Annotation) {
	bg := resolveRedactionBg(dst, r, a)
	fillOpaqueRect(dst, r, bg)
	rw, rh := r.Dx(), r.Dy()
	if rw < 2 || rh < 2 {
		return
	}
	ink := color.NRGBA{R: 28, G: 28, B: 30, A: 255}
	if !isLightColor(bg) {
		ink = color.NRGBA{R: 229, G: 231, B: 235, A: 255}
	}
	padY := max(1, int(math.Round(float64(rh)*0.08)))
	pill := Rect{
		X: float64(r.Min.X),
		Y: float64(r.Min.Y + padY),
		W: float64(rw),
		H: float64(max(2, rh-padY*2)),
	}
	rad := math.Min(6, pill.H*0.28)
	renderRectStyled(dst, pill, 1, ink, 0, ShapeFilled, rad)
}
