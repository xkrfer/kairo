package annotate

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"
	"time"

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
	now := time.Now()
	var magnifiers []Annotation
	for _, a := range annotations {
		switch a.Kind {
		case KindMosaic, KindBlur:
			if a.AutoUnmasked {
				continue
			}
			renderFilter(dst, a, cache, cacheKey)
		case KindErase:
			applyErase(dst, a)
		case KindMagnifier:
			// Render magnifiers after filters so sensitive regions stay masked
			// if needed, sampling from the post-filter state or clean source.
			magnifiers = append(magnifiers, a)
		case KindWatermark:
			renderWatermarkLayer(dst, a, now)
		default:
			renderVector(dst, a)
		}
	}
	applySpotlightShade(dst, annotations)
	// Render magnifiers above spotlight shade so magnified callouts stay crisp and luminous.
	if len(magnifiers) > 0 {
		cleanSample := cloneImage(src)
		for _, a := range annotations {
			switch a.Kind {
			case KindMosaic, KindBlur:
				if a.AutoUnmasked {
					continue
				}
				renderFilter(cleanSample, a, cache, cacheKey)
			case KindErase:
				applyErase(cleanSample, a)
			}
		}
		for _, m := range magnifiers {
			renderMagnifier(dst, cleanSample, m)
		}
	}
	return dst
}

func applySpotlightShade(dst *image.NRGBA, items []Annotation) {
	var spots []Annotation
	hasEllipse := false
	dim := uint8(145)
	for _, a := range items {
		if a.Kind == KindSpotlight {
			spots = append(spots, a)
			if a.SpotlightShape == SpotlightEllipse {
				hasEllipse = true
			}
			dim = a.EffectiveSpotlightDim()
		}
	}
	if len(spots) == 0 {
		return
	}
	if !hasEllipse {
		shade := image.NewUniform(color.NRGBA{A: dim})
		for _, r := range SpotlightShade(dst.Rect, spots) {
			draw.Draw(dst, r, shade, image.Point{}, draw.Over)
		}
		return
	}
	// Pixel-accurate union for elliptical/mixed spotlight cutouts.
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	shadeCol := color.NRGBA{A: dim}
	for y := 0; y < h; y++ {
		py := float64(y) + 0.5
		for x := 0; x < w; x++ {
			px := float64(x) + 0.5
			lit := false
			for _, s := range spots {
				b := s.Bounds()
				if b.Empty() {
					continue
				}
				if s.SpotlightShape == SpotlightEllipse {
					cx, cy := b.X+b.W/2, b.Y+b.H/2
					rx, ry := b.W/2, b.H/2
					if rx > 0 && ry > 0 {
						nx, ny := (px-cx)/rx, (py-cy)/ry
						if nx*nx+ny*ny <= 1 {
							lit = true
							break
						}
					}
				} else if px >= b.X && px <= b.X+b.W && py >= b.Y && py <= b.Y+b.H {
					lit = true
					break
				}
			}
			if !lit {
				blendPixel(dst, x, y, shadeCol, 1)
			}
		}
	}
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
		renderRectStyled(dst, normalizeRect(a.Start, a.End), a.lineWidth(), c, a.Rotation, a.ShapeMode, a.CornerRadius)
	case KindEllipse:
		renderEllipseStyled(dst, a.Start, a.End, a.lineWidth(), c, a.Rotation, a.ShapeMode)
	case KindLine:
		switch a.LineStyle {
		case LineDashed:
			drawDashedLine(dst, a.Start, a.End, a.lineWidth(), c)
		case LineWavy:
			renderBrush(dst, WavyPolyline([]Point{a.Start, a.End}, math.Max(4, a.lineWidth()*1.5), math.Max(16, a.lineWidth()*6)), a.lineWidth(), c)
		default:
			drawThickLine(dst, a.Start, a.End, a.lineWidth(), c)
		}
	case KindPolyline:
		renderPolyline(dst, a, c)
	case KindArrow:
		renderArrowStyled(dst, a, c)
	case KindBrush, KindHighlighter:
		pts := a.Points
		if a.SmoothBrush && len(pts) >= 3 {
			pts = SmoothPoints(pts)
		}
		renderBrush(dst, pts, a.lineWidth(), c)
	case KindText:
		renderText(dst, a, c)
	case KindStep:
		renderStep(dst, a, c)
	}
}

func renderPolyline(dst *image.NRGBA, a Annotation, c color.NRGBA) {
	if len(a.Points) < 2 {
		return
	}
	w := a.lineWidth()
	switch a.LineStyle {
	case LineDashed:
		for i := 1; i < len(a.Points); i++ {
			drawDashedLine(dst, a.Points[i-1], a.Points[i], w, c)
		}
	case LineWavy:
		waved := WavyPolyline(a.Points, math.Max(4, w*1.4), math.Max(16, w*6))
		renderBrush(dst, waved, w, c)
	default:
		renderBrush(dst, a.Points, w, c)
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

func renderArrowStyled(dst *image.NRGBA, a Annotation, c color.NRGBA) {
	start, end := a.Start, a.End
	width := a.lineWidth()
	dx, dy := end.X-start.X, end.Y-start.Y
	length := math.Hypot(dx, dy)
	if length < 0.5 {
		drawThickLine(dst, start, end, width, c)
		return
	}
	if a.CurvePoint != nil {
		pts := QuadBezierPoints(start, *a.CurvePoint, end, 28)
		renderBrush(dst, pts, width, c)
		endAngle := math.Atan2(end.Y-a.CurvePoint.Y, end.X-a.CurvePoint.X)
		drawArrowHead(dst, end, endAngle, width, c, a.ArrowStyle == ArrowOpen)
		if a.ArrowStyle == ArrowDouble {
			startAngle := math.Atan2(start.Y-a.CurvePoint.Y, start.X-a.CurvePoint.X)
			drawArrowHead(dst, start, startAngle, width, c, false)
		}
		return
	}
	angle := math.Atan2(dy, dx)
	switch a.ArrowStyle {
	case ArrowOpen:
		drawThickLine(dst, start, end, width, c)
		drawArrowHead(dst, end, angle, width, c, true)
	case ArrowDouble:
		headLen := math.Max(14, width*4.2)
		trim := math.Min(length*0.35, headLen*0.7)
		ux, uy := dx/length, dy/length
		drawThickLine(dst, Point{X: start.X + ux*trim, Y: start.Y + uy*trim}, Point{X: end.X - ux*trim, Y: end.Y - uy*trim}, width, c)
		drawArrowHead(dst, end, angle, width, c, false)
		drawArrowHead(dst, start, angle+math.Pi, width, c, false)
	default: // ArrowSolid: PixPin tapered dart arrow
		headLen := math.Min(length*0.85, math.Max(16, width*5.0))
		headHalfW := math.Max(7.5, width*2.3)
		ux, uy := dx/length, dy/length
		nx, ny := -uy, ux
		neckDist := math.Max(0, length-headLen*0.76)
		baseDist := math.Max(0, length-headLen)
		tailW := math.Max(1.0, width*0.36)
		neckW := math.Max(2.6, width*0.95)
		neckCenter := Point{X: start.X + ux*neckDist, Y: start.Y + uy*neckDist}
		baseCenter := Point{X: start.X + ux*baseDist, Y: start.Y + uy*baseDist}
		poly := []Point{
			{X: start.X + nx*tailW, Y: start.Y + ny*tailW},
			{X: neckCenter.X + nx*neckW, Y: neckCenter.Y + ny*neckW},
			{X: baseCenter.X + nx*headHalfW, Y: baseCenter.Y + ny*headHalfW},
			end,
			{X: baseCenter.X - nx*headHalfW, Y: baseCenter.Y - ny*headHalfW},
			{X: neckCenter.X - nx*neckW, Y: neckCenter.Y - ny*neckW},
			{X: start.X - nx*tailW, Y: start.Y - ny*tailW},
		}
		fillPolygon(dst, poly, c)
	}
}

func drawArrowHead(dst *image.NRGBA, tip Point, angle, width float64, c color.NRGBA, open bool) {
	head := math.Max(14, width*4.2)
	const spread = math.Pi / 6
	left := Point{X: tip.X + math.Cos(angle+math.Pi-spread)*head, Y: tip.Y + math.Sin(angle+math.Pi-spread)*head}
	right := Point{X: tip.X + math.Cos(angle+math.Pi+spread)*head, Y: tip.Y + math.Sin(angle+math.Pi+spread)*head}
	if open {
		drawThickLine(dst, tip, left, width, c)
		drawThickLine(dst, tip, right, width, c)
		return
	}
	notch := Point{X: tip.X + math.Cos(angle+math.Pi)*head*0.72, Y: tip.Y + math.Sin(angle+math.Pi)*head*0.72}
	fillPolygon(dst, []Point{tip, left, notch, right}, c)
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

	if a.TextBg {
		b := a.Bounds()
		bg := c
		bg.A = 235
		renderRectStyled(dst, b, 1, bg, 0, ShapeFilled, math.Max(6, size*0.28))
		// Switch foreground text to high-contrast white or dark over pill background.
		if isLightColor(c) {
			c = color.NRGBA{R: 15, G: 23, B: 42, A: 255}
		} else {
			c = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		}
	}

	drawLines := func(col color.NRGBA, ox, oy float64) {
		for i, line := range lines {
			if line == "" {
				continue
			}
			d := font.Drawer{
				Dst:  dst,
				Src:  image.NewUniform(col),
				Face: face,
				Dot:  fixed.P(int(math.Floor(a.Start.X+ox)), int(math.Floor(a.Start.Y+float64(i)*lineHeight+ascent+oy))),
			}
			d.DrawString(line)
		}
	}

	if a.TextStroke && !a.TextBg {
		outline := color.NRGBA{R: 255, G: 255, B: 255, A: 240}
		if isLightColor(c) {
			outline = color.NRGBA{R: 15, G: 23, B: 42, A: 225}
		}
		r := math.Max(1.5, size*0.07)
		for _, off := range [][2]float64{{-r, 0}, {r, 0}, {0, -r}, {0, r}, {-r, -r}, {r, -r}, {-r, r}, {r, r}} {
			drawLines(outline, off[0], off[1])
		}
	}
	drawLines(c, 0, 0)
	if a.TextBold {
		drawLines(c, 1, 0)
	}
}

func isLightColor(c color.NRGBA) bool {
	return float64(c.R)*0.299+float64(c.G)*0.587+float64(c.B)*0.114 > 180
}

func renderStep(dst *image.NRGBA, a Annotation, c color.NRGBA) {
	radius := a.StepRadius()
	if a.StepStyle == StepArrow && (a.End.X != a.Start.X || a.End.Y != a.Start.Y) {
		arrowW := math.Max(3, radius*0.24)
		renderArrowStyled(dst, Annotation{
			Kind:       KindArrow,
			Start:      a.Start,
			End:        a.End,
			ArrowStyle: ArrowSolid,
			Style:      Style{Color: c, LineWidth: arrowW},
		}, c)
	}
	if a.StepStyle == StepOutline {
		stampDisc(dst, a.Start.X, a.Start.Y, radius, colorNRGBA(255, 255, 255, 245))
		drawRing(dst, a.Start, radius-1.5, math.Max(2, radius*0.16), c)
	} else {
		stampDisc(dst, a.Start.X, a.Start.Y, radius, c)
		ring := colorNRGBA(255, 255, 255, 230)
		if a.StepNumberLabel() {
			ring = colorNRGBA(0, 0, 0, 200)
		}
		drawRing(dst, a.Start, radius-1, 1.5, ring)
	}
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
	if a.StepStyle == StepOutline {
		textColor = c
	} else if c.R > 200 && c.G > 200 && c.B > 200 {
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
