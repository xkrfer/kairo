package annotate

import (
	"image"
	"image/color"
	"math"
)

// MagnifierGeometry computes the source region rectangle and the magnified
// loupe bounding rectangle in physical pixels.
func MagnifierGeometry(a Annotation) (srcRect, loupeRect Rect) {
	srcRect = normalizeRect(a.Start, a.End)
	if srcRect.W < 4 {
		srcRect.W = 4
	}
	if srcRect.H < 4 {
		srcRect.H = 4
	}
	zoom := a.EffectiveMagnifierZoom()
	center := a.LoupeCenter
	if center.X == 0 && center.Y == 0 {
		// Default callout position: cleanly offset up-left from the source region.
		offset := math.Max(srcRect.W, srcRect.H)*0.75 + 48
		center = Point{
			X: srcRect.X + srcRect.W/2 - offset*0.85,
			Y: srcRect.Y + srcRect.H/2 - offset*0.55,
		}
		if center.X < 64 {
			center.X = srcRect.X + srcRect.W/2 + offset*0.85
		}
		if center.Y < 64 {
			center.Y = srcRect.Y + srcRect.H/2 + offset*0.55
		}
	}
	if a.MagnifierShape == MagnifierRect {
		lw := math.Max(72, srcRect.W*zoom)
		lh := math.Max(54, srcRect.H*zoom)
		if a.LoupeRadius > 0 {
			aspect := srcRect.H / math.Max(1, srcRect.W)
			lw = a.LoupeRadius * 2
			lh = math.Max(40, lw*aspect)
		}
		loupeRect = Rect{X: center.X - lw/2, Y: center.Y - lh/2, W: lw, H: lh}
	} else {
		radius := a.LoupeRadius
		if radius <= 0 {
			radius = math.Max(44, math.Min(160, math.Hypot(srcRect.W, srcRect.H)*0.5*zoom*0.65))
		}
		loupeRect = Rect{X: center.X - radius, Y: center.Y - radius, W: radius * 2, H: radius * 2}
	}
	return srcRect, loupeRect
}

// renderMagnifier renders a PixPin-style local magnifier: source highlight
// frame, optional dashed connector line, soft drop shadow, zoomed region from
// src, and crisp border.
func renderMagnifier(dst, src *image.NRGBA, a Annotation) {
	if dst == nil || src == nil {
		return
	}
	srcRect, loupeRect := MagnifierGeometry(a)
	zoom := a.EffectiveMagnifierZoom()
	c := a.Style.Color
	if c.A == 0 {
		c = color.NRGBA{R: 239, G: 68, B: 68, A: 255}
	}
	lw := a.lineWidth()
	if lw < 2 {
		lw = 2
	}

	// 1. Source box outline (crisp thin highlight around magnified detail).
	renderRectStyled(dst, srcRect, math.Max(1.5, lw*0.65), c, 0, ShapeOutline, 3)

	// 2. Dashed connector line from source center to loupe center (clipped under loupe).
	srcCx, srcCy := srcRect.X+srcRect.W/2, srcRect.Y+srcRect.H/2
	loupeCx, loupeCy := loupeRect.X+loupeRect.W/2, loupeRect.Y+loupeRect.H/2
	if a.ShowConnector {
		drawDashedLine(dst, Point{X: srcCx, Y: srcCy}, Point{X: loupeCx, Y: loupeCy}, math.Max(1.5, lw*0.6), c)
	}

	// 3. Soft drop shadow beneath the loupe viewport.
	if a.ShowShadow {
		shadowOffY := math.Max(4, lw*2)
		shadowBlur := math.Max(10, lw*4)
		renderLoupeShadow(dst, loupeRect, a.MagnifierShape, shadowOffY, shadowBlur)
	}

	// 4. Sample magnified pixels from clean source image into the loupe interior.
	radius := math.Min(loupeRect.W, loupeRect.H) / 2
	minX := max(0, int(math.Floor(loupeRect.X-1)))
	minY := max(0, int(math.Floor(loupeRect.Y-1)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(loupeRect.X+loupeRect.W+1)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(loupeRect.Y+loupeRect.H+1)))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			dx, dy := px-loupeCx, py-loupeCy
			var coverage float64
			if a.MagnifierShape == MagnifierRect {
				sdf := roundedRectSDF(dx, dy, loupeRect.W/2, loupeRect.H/2, 10)
				coverage = clamp01(0.5 - sdf)
			} else {
				dist := math.Hypot(dx, dy)
				coverage = clamp01(radius + 0.5 - dist)
			}
			if coverage <= 0 {
				continue
			}
			sx := srcCx + dx/zoom
			sy := srcCy + dy/zoom
			sampled := sampleBilinear(src, sx, sy)
			blendPixel(dst, x, y, sampled, coverage)
		}
	}

	// 5. Crisp border around the loupe viewport.
	if a.MagnifierShape == MagnifierRect {
		renderRectStyled(dst, loupeRect, lw, c, 0, ShapeOutline, 10)
	} else {
		renderEllipseStyled(dst, Point{X: loupeRect.X, Y: loupeRect.Y}, Point{X: loupeRect.X + loupeRect.W, Y: loupeRect.Y + loupeRect.H}, lw, c, 0, ShapeOutline)
	}
}

func renderLoupeShadow(dst *image.NRGBA, loupe Rect, shape MagnifierShape, offY, blur float64) {
	cx, cy := loupe.X+loupe.W/2, loupe.Y+loupe.H/2+offY
	radius := math.Min(loupe.W, loupe.H) / 2
	minX := max(0, int(math.Floor(loupe.X-blur)))
	minY := max(0, int(math.Floor(loupe.Y+offY-blur)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(loupe.X+loupe.W+blur)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(loupe.Y+loupe.H+offY+blur)))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			var sdf float64
			if shape == MagnifierRect {
				sdf = roundedRectSDF(dx, dy, loupe.W/2, loupe.H/2, 10)
			} else {
				sdf = math.Hypot(dx, dy) - radius
			}
			if sdf > blur {
				continue
			}
			t := clamp01(1 - math.Max(0, sdf)/blur)
			alpha := uint8(math.Round(56 * t * t))
			if alpha > 0 {
				blendPixel(dst, x, y, color.NRGBA{R: 15, G: 23, B: 42, A: alpha}, 1)
			}
		}
	}
}

func sampleBilinear(src *image.NRGBA, x, y float64) color.NRGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	if w == 0 || h == 0 {
		return color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	}
	cx := math.Max(0, math.Min(float64(w-1), x-0.5))
	cy := math.Max(0, math.Min(float64(h-1), y-0.5))
	x0 := int(math.Floor(cx))
	y0 := int(math.Floor(cy))
	x1 := min(w-1, x0+1)
	y1 := min(h-1, y0+1)
	fx, fy := cx-float64(x0), cy-float64(y0)
	c00 := src.NRGBAAt(src.Rect.Min.X+x0, src.Rect.Min.Y+y0)
	c10 := src.NRGBAAt(src.Rect.Min.X+x1, src.Rect.Min.Y+y0)
	c01 := src.NRGBAAt(src.Rect.Min.X+x0, src.Rect.Min.Y+y1)
	c11 := src.NRGBAAt(src.Rect.Min.X+x1, src.Rect.Min.Y+y1)
	lerp := func(a, b, c, d uint8) uint8 {
		top := float64(a)*(1-fx) + float64(b)*fx
		bot := float64(c)*(1-fx) + float64(d)*fx
		return clampByte(top*(1-fy) + bot*fy)
	}
	return color.NRGBA{
		R: lerp(c00.R, c10.R, c01.R, c11.R),
		G: lerp(c00.G, c10.G, c01.G, c11.G),
		B: lerp(c00.B, c10.B, c01.B, c11.B),
		A: lerp(c00.A, c10.A, c01.A, c11.A),
	}
}
