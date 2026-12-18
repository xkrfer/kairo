package annotate

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// Composite renders annotations over src at physical resolution and returns a
// tight copy. src is never modified.
func Composite(src *image.NRGBA, annotations []Annotation) *image.NRGBA {
	return CompositeWithCache(src, annotations, nil, "")
}

// CompositeWithCache renders annotations while reusing cached local filter
// regions. cacheKey must change whenever the base image or earlier annotations
// affecting cached regions change.
func CompositeWithCache(src *image.NRGBA, annotations []Annotation, cache *RegionCache, cacheKey string) *image.NRGBA {
	if src == nil || src.Rect.Empty() {
		return nil
	}
	dst := cloneImage(src)
	for _, a := range annotations {
		switch a.Kind {
		case KindMosaic, KindBlur:
			renderFilter(dst, a, cache, cacheKey)
		case KindErase:
			applyErase(dst, a)
		default:
			renderVector(dst, a)
		}
	}
	shade := image.NewUniform(color.NRGBA{A: 145})
	for _, r := range SpotlightShade(dst.Rect, annotations) {
		draw.Draw(dst, r, shade, image.Point{}, draw.Over)
	}
	return dst
}

// SpotlightShade subtracts the union of all focus areas. Rectangles never
// overlap, so adding a second spotlight cannot darken the background twice.
func SpotlightShade(bounds image.Rectangle, items []Annotation) []image.Rectangle {
	var rest []image.Rectangle
	for _, a := range items {
		if a.Kind != KindSpotlight {
			continue
		}
		b := a.Bounds()
		hole := image.Rect(int(math.Floor(b.X)), int(math.Floor(b.Y)), int(math.Ceil(b.X+b.W)), int(math.Ceil(b.Y+b.H))).Intersect(bounds)
		if hole.Empty() {
			continue
		}
		if rest == nil {
			rest = []image.Rectangle{bounds}
		}
		next := make([]image.Rectangle, 0, len(rest)+4)
		for _, r := range rest {
			q := r.Intersect(hole)
			if q.Empty() {
				next = append(next, r)
				continue
			}
			for _, piece := range []image.Rectangle{image.Rect(r.Min.X, r.Min.Y, r.Max.X, q.Min.Y), image.Rect(r.Min.X, q.Max.Y, r.Max.X, r.Max.Y), image.Rect(r.Min.X, q.Min.Y, q.Min.X, q.Max.Y), image.Rect(q.Max.X, q.Min.Y, r.Max.X, q.Max.Y)} {
				if !piece.Empty() {
					next = append(next, piece)
				}
			}
		}
		rest = next
	}
	return rest
}

func cloneImage(src *image.NRGBA) *image.NRGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		srcOff := src.PixOffset(src.Rect.Min.X, src.Rect.Min.Y+y)
		copy(out.Pix[y*out.Stride:(y+1)*out.Stride], src.Pix[srcOff:srcOff+w*4])
	}
	return out
}

func renderVector(dst *image.NRGBA, a Annotation) {
	c := a.Style.Color
	if c.A == 0 {
		c.A = 255
	}
	switch a.Kind {
	case KindRect:
		renderRect(dst, a.Start, a.End, a.lineWidth(), c, a.Rotation)
	case KindEllipse:
		renderEllipse(dst, a.Start, a.End, a.lineWidth(), c, a.Rotation)
	case KindLine:
		drawThickLine(dst, a.Start, a.End, a.lineWidth(), c)
	case KindArrow:
		renderArrow(dst, a.Start, a.End, a.lineWidth(), c)
	case KindBrush, KindHighlighter:
		renderBrush(dst, a.Points, a.lineWidth(), c)
	case KindText:
		renderText(dst, a, c)
	case KindStep:
		renderStep(dst, a, c)
	}
}

func renderRect(dst *image.NRGBA, p1, p2 Point, width float64, c color.NRGBA, rotation float64) {
	r := normalizeRect(p1, p2)
	if r.Empty() {
		return
	}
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
		drawThickLine(dst, corners[i], corners[(i+1)%len(corners)], width, c)
	}
}

func renderEllipse(dst *image.NRGBA, p1, p2 Point, width float64, c color.NRGBA, rotation float64) {
	r := normalizeRect(p1, p2)
	if r.W < 1 || r.H < 1 {
		return
	}
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	rx := r.W / 2
	ry := r.H / 2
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
				// Rotate into the ellipse's local frame (inverse rotation).
				rxLocal := dx*cos + dy*sin
				ryLocal := -dx*sin + dy*cos
				dx, dy = rxLocal, ryLocal
			}
			nx := dx / rx
			ny := dy / ry
			q := math.Sqrt(nx*nx + ny*ny)
			dist := math.Abs(q-1) * minScale
			coverage := clamp01(half + 0.5 - dist)
			if coverage > 0 {
				blendPixel(dst, x, y, c, coverage)
			}
		}
	}
}

func renderArrow(dst *image.NRGBA, start, end Point, width float64, c color.NRGBA) {
	dx, dy := end.X-start.X, end.Y-start.Y
	length := math.Hypot(dx, dy)
	if length < 0.5 {
		drawThickLine(dst, start, end, width, c)
		return
	}
	drawThickLine(dst, start, end, width, c)
	head := math.Max(12, width*4)
	angle := math.Atan2(dy, dx)
	const spread = math.Pi / 6
	for _, dir := range []float64{angle + math.Pi - spread, angle + math.Pi + spread} {
		tip := Point{X: end.X + math.Cos(dir)*head, Y: end.Y + math.Sin(dir)*head}
		drawThickLine(dst, end, tip, width, c)
	}
}

func renderBrush(dst *image.NRGBA, points []Point, width float64, c color.NRGBA) {
	if len(points) == 0 {
		return
	}
	if width <= 0 {
		width = 2
	}
	radius := width / 2
	minX, minY := points[0].X, points[0].Y
	maxX, maxY := minX, minY
	for _, p := range points[1:] {
		if p.X < minX {
			minX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	x0 := max(0, int(math.Floor(minX-radius-1)))
	y0 := max(0, int(math.Floor(minY-radius-1)))
	x1 := min(dst.Rect.Dx()-1, int(math.Ceil(maxX+radius+1)))
	y1 := min(dst.Rect.Dy()-1, int(math.Ceil(maxY+radius+1)))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			pt := Point{X: float64(x) + 0.5, Y: float64(y) + 0.5}
			dist := distance(pt, points[0])
			for i := 1; i < len(points); i++ {
				if d := distanceToSegment(pt, points[i-1], points[i]); d < dist {
					dist = d
				}
			}
			coverage := clamp01(radius + 0.5 - dist)
			if coverage > 0 {
				blendPixel(dst, x, y, c, coverage)
			}
		}
	}
}

func renderText(dst *image.NRGBA, a Annotation, c color.NRGBA) {
	if strings.TrimSpace(a.Text) == "" {
		return
	}
	size := a.FontSize()
	face, err := newTextFace(size)
	if err != nil {
		return
	}
	defer func() { _ = face.Close() }()
	metrics := face.Metrics()
	ascent := float64(metrics.Ascent) / 64
	lineHeight := size * 1.3
	lines := strings.Split(a.Text, "\n")
	for i, line := range lines {
		if line == "" {
			continue
		}
		d := font.Drawer{
			Dst:  dst,
			Src:  image.NewUniform(c),
			Face: face,
			Dot:  fixed.P(int(math.Floor(a.Start.X)), int(math.Floor(a.Start.Y+float64(i)*lineHeight+ascent))),
		}
		d.DrawString(line)
	}
}

func renderStep(dst *image.NRGBA, a Annotation, c color.NRGBA) {
	radius := a.StepRadius()
	stampDisc(dst, a.Start.X, a.Start.Y, radius, c)
	// White/contrast ring for clarity on mixed backgrounds.
	ring := colorNRGBA(255, 255, 255, 230)
	if !a.StepNumberLabel() {
		ring = colorNRGBA(0, 0, 0, 200)
	}
	drawRing(dst, a.Start, radius-1, 1.5, ring)
	label := strconv.Itoa(a.StepNumber)
	if a.StepNumber <= 0 {
		label = "1"
	}
	size := math.Max(10, radius*1.05)
	face, err := newTextFace(size)
	if err != nil {
		return
	}
	defer func() { _ = face.Close() }()
	var width float64
	for _, r := range label {
		if adv, ok := face.GlyphAdvance(r); ok {
			width += float64(adv) / 64
		}
	}
	metrics := face.Metrics()
	ascent := float64(metrics.Ascent) / 64
	descent := float64(metrics.Descent) / 64
	textColor := colorNRGBA(255, 255, 255, 255)
	if c.R > 200 && c.G > 200 && c.B > 200 {
		textColor = colorNRGBA(0, 0, 0, 255)
	}
	d := font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(textColor),
		Face: face,
		Dot:  fixed.P(int(math.Round(a.Start.X-width/2)), int(math.Round(a.Start.Y+(ascent-descent)/2))),
	}
	d.DrawString(label)
}

// StepNumberLabel reports whether the bubble color is light enough to use a
// dark inner ring.
func (a Annotation) StepNumberLabel() bool {
	return a.Style.Color.R > 200 && a.Style.Color.G > 200 && a.Style.Color.B > 200
}

func drawRing(dst *image.NRGBA, center Point, radius, width float64, c color.NRGBA) {
	if radius <= 0 {
		return
	}
	steps := int(math.Ceil(2 * math.Pi * radius))
	if steps < 16 {
		steps = 16
	}
	prev := Point{X: center.X + radius, Y: center.Y}
	for i := 1; i <= steps; i++ {
		angle := 2 * math.Pi * float64(i) / float64(steps)
		cur := Point{X: center.X + radius*math.Cos(angle), Y: center.Y + radius*math.Sin(angle)}
		drawThickLine(dst, prev, cur, width, c)
		prev = cur
	}
}

func drawThickLine(dst *image.NRGBA, a, b Point, width float64, c color.NRGBA) {
	if width <= 0 {
		width = 2
	}
	dx, dy := b.X-a.X, b.Y-a.Y
	length := math.Hypot(dx, dy)
	radius := width / 2
	if length < 0.01 {
		stampDisc(dst, a.X, a.Y, radius, c)
		return
	}
	steps := int(math.Ceil(length * 2))
	if steps < 1 {
		steps = 1
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		stampDisc(dst, a.X+dx*t, a.Y+dy*t, radius, c)
	}
}

func stampDisc(dst *image.NRGBA, cx, cy, radius float64, c color.NRGBA) {
	if radius < 0.5 {
		radius = 0.5
	}
	minX := max(0, int(math.Floor(cx-radius-1)))
	minY := max(0, int(math.Floor(cy-radius-1)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(cx+radius+1)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(cy+radius+1)))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			dist := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			coverage := clamp01(radius + 0.5 - dist)
			if coverage > 0 {
				blendPixel(dst, x, y, c, coverage)
			}
		}
	}
}

func blendPixel(dst *image.NRGBA, x, y int, c color.NRGBA, coverage float64) {
	if x < 0 || y < 0 || x >= dst.Rect.Dx() || y >= dst.Rect.Dy() {
		return
	}
	sa := float64(c.A) / 255 * clamp01(coverage)
	if sa <= 0 {
		return
	}
	d := dst.NRGBAAt(x, y)
	da := float64(d.A) / 255
	outA := sa + da*(1-sa)
	if outA <= 0 {
		return
	}
	blend := func(s, d uint8) uint8 {
		v := (float64(s)*sa + float64(d)*da*(1-sa)) / outA
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		return uint8(math.Round(v))
	}
	dst.SetNRGBA(x, y, color.NRGBA{
		R: blend(c.R, d.R),
		G: blend(c.G, d.G),
		B: blend(c.B, d.B),
		A: uint8(math.Round(outA * 255)),
	})
}

func colorNRGBA(r, g, b, a uint8) color.NRGBA {
	return color.NRGBA{R: r, G: g, B: b, A: a}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func floor(v float64) float64 { return math.Floor(v) }
func ceil(v float64) float64  { return math.Ceil(v) }
func exp(v float64) float64   { return math.Exp(v) }

func clampIndex(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
