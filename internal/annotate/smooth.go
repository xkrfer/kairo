package annotate

import (
	"image"
	"image/color"
	"math"
)

// SmoothPoints applies Catmull-Rom spline subdivision to turn raw pointer
// samples into a smooth freehand curve while preserving endpoints.
func SmoothPoints(pts []Point) []Point {
	if len(pts) < 3 {
		return pts
	}
	// Light distance decimation keeps micro-jitter from creating kinks.
	reduced := make([]Point, 0, len(pts))
	reduced = append(reduced, pts[0])
	for i := 1; i < len(pts)-1; i++ {
		if distance(reduced[len(reduced)-1], pts[i]) >= 3.0 {
			reduced = append(reduced, pts[i])
		}
	}
	reduced = append(reduced, pts[len(pts)-1])
	if len(reduced) < 3 {
		return reduced
	}
	const segSteps = 6
	out := make([]Point, 0, len(reduced)*segSteps)
	for i := 0; i < len(reduced)-1; i++ {
		p0 := reduced[max(0, i-1)]
		p1 := reduced[i]
		p2 := reduced[i+1]
		p3 := reduced[min(len(reduced)-1, i+2)]
		for s := 0; s < segSteps; s++ {
			t := float64(s) / float64(segSteps)
			out = append(out, catmullRom(p0, p1, p2, p3, t))
		}
	}
	out = append(out, reduced[len(reduced)-1])
	return out
}

func catmullRom(p0, p1, p2, p3 Point, t float64) Point {
	t2 := t * t
	t3 := t2 * t
	x := 0.5 * ((2 * p1.X) +
		(-p0.X+p2.X)*t +
		(2*p0.X-5*p1.X+4*p2.X-p3.X)*t2 +
		(-p0.X+3*p1.X-3*p2.X+p3.X)*t3)
	y := 0.5 * ((2 * p1.Y) +
		(-p0.Y+p2.Y)*t +
		(2*p0.Y-5*p1.Y+4*p2.Y-p3.Y)*t2 +
		(-p0.Y+3*p1.Y-3*p2.Y+p3.Y)*t3)
	return Point{X: x, Y: y}
}

// QuadBezierPoints samples a quadratic Bezier curve from p0 through control
// point ctrl to p1.
func QuadBezierPoints(p0, ctrl, p1 Point, steps int) []Point {
	if steps < 4 {
		steps = 24
	}
	out := make([]Point, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		mt := 1 - t
		out = append(out, Point{
			X: mt*mt*p0.X + 2*mt*t*ctrl.X + t*t*p1.X,
			Y: mt*mt*p0.Y + 2*mt*t*ctrl.Y + t*t*p1.Y,
		})
	}
	return out
}

// WavyPolyline converts a polyline into a sinusoidal wave along each segment.
func WavyPolyline(pts []Point, amp, waveLen float64) []Point {
	if len(pts) < 2 {
		return pts
	}
	if amp <= 0 {
		amp = 4
	}
	if waveLen <= 0 {
		waveLen = 16
	}
	var out []Point
	phase := 0.0
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		dx, dy := b.X-a.X, b.Y-a.Y
		segLen := math.Hypot(dx, dy)
		if segLen < 1 {
			continue
		}
		nx, ny := -dy/segLen, dx/segLen
		steps := max(4, int(math.Ceil(segLen/2)))
		startIdx := 0
		if len(out) > 0 {
			startIdx = 1
		}
		for s := startIdx; s <= steps; s++ {
			frac := float64(s) / float64(steps)
			dist := frac * segLen
			off := math.Sin(2*math.Pi*(phase+dist)/waveLen) * amp
			out = append(out, Point{
				X: a.X + dx*frac + nx*off,
				Y: a.Y + dy*frac + ny*off,
			})
		}
		phase += segLen
	}
	if len(out) == 0 {
		return pts
	}
	return out
}

func drawDashedLine(dst *image.NRGBA, a, b Point, width float64, c color.NRGBA) {
	dx, dy := b.X-a.X, b.Y-a.Y
	total := math.Hypot(dx, dy)
	if total < 0.5 {
		drawThickLine(dst, a, b, width, c)
		return
	}
	dash := math.Max(6, width*3)
	gap := math.Max(4, width*2)
	ux, uy := dx/total, dy/total
	for d := 0.0; d < total; d += dash + gap {
		end := math.Min(d+dash, total)
		p1 := Point{X: a.X + ux*d, Y: a.Y + uy*d}
		p2 := Point{X: a.X + ux*end, Y: a.Y + uy*end}
		drawThickLine(dst, p1, p2, width, c)
	}
}

func fillPolygon(dst *image.NRGBA, poly []Point, c color.NRGBA) {
	if len(poly) < 3 {
		return
	}
	minX, minY := poly[0].X, poly[0].Y
	maxX, maxY := minX, minY
	for _, p := range poly[1:] {
		minX = math.Min(minX, p.X)
		minY = math.Min(minY, p.Y)
		maxX = math.Max(maxX, p.X)
		maxY = math.Max(maxY, p.Y)
	}
	x0 := max(0, int(math.Floor(minX-1)))
	y0 := max(0, int(math.Floor(minY-1)))
	x1 := min(dst.Rect.Dx()-1, int(math.Ceil(maxX+1)))
	y1 := min(dst.Rect.Dy()-1, int(math.Ceil(maxY+1)))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			pt := Point{X: float64(x) + 0.5, Y: float64(y) + 0.5}
			if pointInPoly(pt, poly) {
				blendPixel(dst, x, y, c, 1)
			}
		}
	}
}

func pointInPoly(pt Point, poly []Point) bool {
	inside := false
	j := len(poly) - 1
	for i := 0; i < len(poly); i++ {
		pi, pj := poly[i], poly[j]
		if (pi.Y > pt.Y) != (pj.Y > pt.Y) &&
			pt.X < (pj.X-pi.X)*(pt.Y-pi.Y)/(pj.Y-pi.Y+1e-9)+pi.X {
			inside = !inside
		}
		j = i
	}
	return inside
}

func roundedRectSDF(dx, dy, halfW, halfH, radius float64) float64 {
	r := math.Min(radius, math.Min(halfW, halfH))
	if r < 0 {
		r = 0
	}
	qx := math.Abs(dx) - (halfW - r)
	qy := math.Abs(dy) - (halfH - r)
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	inside := math.Min(math.Max(qx, qy), 0)
	return outside + inside - r
}

func renderRectStyled(dst *image.NRGBA, r Rect, width float64, c color.NRGBA, rotation float64, mode ShapeMode, radius float64) {
	if r.Empty() {
		return
	}
	if mode == ShapeDashed && radius <= 0 {
		corners := []Point{
			{X: r.X, Y: r.Y}, {X: r.X + r.W, Y: r.Y},
			{X: r.X + r.W, Y: r.Y + r.H}, {X: r.X, Y: r.Y + r.H},
		}
		if rotation != 0 {
			center := Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
			for i := range corners {
				corners[i] = rotatePoint(corners[i], center, rotation)
			}
		}
		for i := 0; i < len(corners); i++ {
			drawDashedLine(dst, corners[i], corners[(i+1)%len(corners)], width, c)
		}
		return
	}
	if mode == ShapeOutline && radius <= 0 {
		renderRect(dst, Point{X: r.X, Y: r.Y}, Point{X: r.X + r.W, Y: r.Y + r.H}, width, c, rotation)
		return
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	halfW, halfH := r.W/2, r.H/2
	halfStroke := width / 2
	rad := rotation * math.Pi / 180
	sin, cos := math.Sin(rad), math.Cos(rad)
	pad := halfStroke + 2
	extX := math.Hypot(halfW*cos, halfH*sin) + pad
	extY := math.Hypot(halfW*sin, halfH*cos) + pad
	minX := max(0, int(math.Floor(cx-extX)))
	minY := max(0, int(math.Floor(cy-extY)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(cx+extX)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(cy+extY)))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			if rotation != 0 {
				rxLocal := dx*cos + dy*sin
				ryLocal := -dx*sin + dy*cos
				dx, dy = rxLocal, ryLocal
			}
			sdf := roundedRectSDF(dx, dy, halfW, halfH, radius)
			var coverage float64
			if mode == ShapeFilled {
				coverage = clamp01(0.5 - sdf)
			} else {
				dist := math.Abs(sdf)
				coverage = clamp01(halfStroke + 0.5 - dist)
				if mode == ShapeDashed && coverage > 0 {
					// Modulate perimeter position into crisp dashes.
					perim := math.Mod(math.Abs(dx)+math.Abs(dy), math.Max(10, width*5))
					if perim > math.Max(6, width*3) {
						coverage = 0
					}
				}
			}
			if coverage > 0 {
				blendPixel(dst, x, y, c, coverage)
			}
		}
	}
}

func renderEllipseStyled(dst *image.NRGBA, p1, p2 Point, width float64, c color.NRGBA, rotation float64, mode ShapeMode) {
	r := normalizeRect(p1, p2)
	if r.W < 1 || r.H < 1 {
		return
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	rx, ry := r.W/2, r.H/2
	half := width / 2
	minScale := math.Min(rx, ry)
	if minScale <= 0 {
		return
	}
	rad := rotation * math.Pi / 180
	sin, cos := math.Sin(rad), math.Cos(rad)
	pad := half + 1
	extX := math.Hypot(rx*cos, ry*sin) + pad
	extY := math.Hypot(rx*sin, ry*cos) + pad
	minX := max(0, int(math.Floor(cx-extX)))
	minY := max(0, int(math.Floor(cy-extY)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(cx+extX)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(cy+extY)))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			if rotation != 0 {
				rxLocal := dx*cos + dy*sin
				ryLocal := -dx*sin + dy*cos
				dx, dy = rxLocal, ryLocal
			}
			nx, ny := dx/rx, dy/ry
			q := math.Sqrt(nx*nx + ny*ny)
			var coverage float64
			if mode == ShapeFilled {
				dist := (q - 1) * minScale
				coverage = clamp01(0.5 - dist)
			} else {
				dist := math.Abs(q-1) * minScale
				coverage = clamp01(half + 0.5 - dist)
				if mode == ShapeDashed && coverage > 0 {
					angle := math.Atan2(ny, nx) + math.Pi
					arcLen := angle * (rx + ry) / 2
					period := math.Max(10, width*5)
					if math.Mod(arcLen, period) > period*0.6 {
						coverage = 0
					}
				}
			}
			if coverage > 0 {
				blendPixel(dst, x, y, c, coverage)
			}
		}
	}
}
