package annotate

import (
	"image/color"
	"math"
	"strings"
	"unicode"
)

// Kind identifies an annotation tool.
type Kind string

const (
	KindRect        Kind = "rect"
	KindEllipse     Kind = "ellipse"
	KindArrow       Kind = "arrow"
	KindLine        Kind = "line"
	KindBrush       Kind = "brush"
	KindText        Kind = "text"
	KindMosaic      Kind = "mosaic"
	KindSpotlight   Kind = "spotlight"
	KindBlur        Kind = "blur"
	KindErase       Kind = "erase"
	KindHighlighter Kind = "highlighter"
	KindStep        Kind = "step"
)

// AllKinds lists every annotation kind, including the v0.2 advanced tools.
func AllKinds() []Kind {
	return []Kind{
		KindRect, KindEllipse, KindArrow, KindLine, KindBrush, KindText,
		KindMosaic, KindBlur, KindErase, KindHighlighter, KindStep, KindSpotlight,
	}
}

// Point is a physical-pixel coordinate relative to the cropped selection.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Rect is an axis-aligned physical-pixel rectangle relative to the selection.
type Rect struct {
	X, Y, W, H float64
}

// Empty reports whether the rectangle has no positive area.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

// Style stores drawing attributes in physical pixels.
type Style struct {
	Color     color.NRGBA
	LineWidth float64
	FontSize  float64
}

// Annotation is the vector IR for one annotation, relative to the selection.
type Annotation struct {
	ID         string
	Kind       Kind
	Start      Point
	End        Point
	Points     []Point
	Text       string
	Style      Style
	BlockSize  int
	BlurRadius int
	// Rotation rotates rect and ellipse shapes clockwise in degrees around their center.
	Rotation float64
	// StepNumber is the displayed auto-increment number for KindStep.
	StepNumber int
}

// Bounds returns the physical-pixel bounding box of the annotation.
func (a Annotation) Bounds() Rect {
	switch a.Kind {
	case KindRect, KindEllipse:
		r := normalizeRect(a.Start, a.End)
		if a.Rotation == 0 {
			return r
		}
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		if a.Kind == KindRect {
			corners := []Point{
				{X: r.X, Y: r.Y}, {X: r.X + r.W, Y: r.Y},
				{X: r.X + r.W, Y: r.Y + r.H}, {X: r.X, Y: r.Y + r.H},
			}
			minX, minY := math.Inf(1), math.Inf(1)
			maxX, maxY := math.Inf(-1), math.Inf(-1)
			for _, c := range corners {
				rp := rotatePoint(c, Point{X: cx, Y: cy}, a.Rotation)
				minX = math.Min(minX, rp.X)
				minY = math.Min(minY, rp.Y)
				maxX = math.Max(maxX, rp.X)
				maxY = math.Max(maxY, rp.Y)
			}
			return Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}
		}
		halfW, halfH := r.W/2, r.H/2
		rad := a.Rotation * math.Pi / 180
		sin, cos := math.Sin(rad), math.Cos(rad)
		extX := math.Hypot(halfW*cos, halfH*sin)
		extY := math.Hypot(halfW*sin, halfH*cos)
		return Rect{X: cx - extX, Y: cy - extY, W: 2 * extX, H: 2 * extY}
	case KindMosaic, KindBlur, KindErase, KindSpotlight:
		return normalizeRect(a.Start, a.End)
	case KindLine, KindArrow:
		r := normalizeRect(a.Start, a.End)
		pad := a.lineWidth()/2 + 2
		if a.Kind == KindArrow {
			head := math.Max(12, a.lineWidth()*4)
			pad += head * 0.25
		}
		return Rect{X: r.X - pad, Y: r.Y - pad, W: r.W + 2*pad, H: r.H + 2*pad}
	case KindStep:
		radius := a.StepRadius()
		return Rect{X: a.Start.X - radius, Y: a.Start.Y - radius, W: 2 * radius, H: 2 * radius}
	case KindBrush, KindHighlighter:
		if len(a.Points) == 0 {
			return Rect{}
		}
		minX, minY := a.Points[0].X, a.Points[0].Y
		maxX, maxY := minX, minY
		for _, p := range a.Points[1:] {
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
		pad := a.lineWidth()/2 + 1
		return Rect{X: minX - pad, Y: minY - pad, W: maxX - minX + 2*pad, H: maxY - minY + 2*pad}
	case KindText:
		size := a.FontSize()
		lines := strings.Split(a.Text, "\n")
		var w float64
		for _, line := range lines {
			var advance float64
			for _, r := range line {
				if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
					advance += size
				} else {
					advance += size * 0.68
				}
			}
			w = max(w, advance)
		}
		h := float64(max(1, len(lines))) * size * 1.3
		return Rect{X: a.Start.X, Y: a.Start.Y, W: w, H: h}
	default:
		return normalizeRect(a.Start, a.End)
	}
}

func (a Annotation) lineWidth() float64 {
	if a.Style.LineWidth <= 0 {
		return 2
	}
	return a.Style.LineWidth
}

// FontSize returns the physical font size with a safe default.
func (a Annotation) FontSize() float64 {
	if a.Style.FontSize <= 0 {
		return 16
	}
	return a.Style.FontSize
}

// StepRadius returns the physical radius of a step number bubble.
func (a Annotation) StepRadius() float64 {
	radius := a.FontSize() * 0.58
	if radius < 10 {
		radius = 10
	}
	return radius
}

// Rotatable reports whether the annotation supports rotation.
func (a Annotation) Rotatable() bool {
	return a.Kind == KindRect || a.Kind == KindEllipse
}

// Translate returns a copy of a shifted by (dx, dy) physical pixels.
func Translate(a Annotation, dx, dy float64) Annotation {
	out := a
	out.Start = Point{X: a.Start.X + dx, Y: a.Start.Y + dy}
	out.End = Point{X: a.End.X + dx, Y: a.End.Y + dy}
	if len(a.Points) > 0 {
		out.Points = make([]Point, len(a.Points))
		for i, p := range a.Points {
			out.Points[i] = Point{X: p.X + dx, Y: p.Y + dy}
		}
	}
	return out
}

// ResizeHandle identifies a draggable control handle on a selected annotation.
type ResizeHandle int

const (
	HandleNone ResizeHandle = iota
	HandleTL
	HandleTR
	HandleBL
	HandleBR
	HandleStart
	HandleEnd
)

// Resize returns a copy of a resized by moving handle to target (physical pixels).
func Resize(a Annotation, handle ResizeHandle, target Point) Annotation {
	if handle == HandleNone {
		return a
	}
	out := a
	switch a.Kind {
	case KindLine, KindArrow:
		switch handle {
		case HandleStart, HandleTL, HandleBL:
			out.Start = target
		case HandleEnd, HandleTR, HandleBR:
			out.End = target
		}
		return out
	case KindRect, KindEllipse, KindMosaic, KindBlur, KindErase, KindSpotlight:
		r := normalizeRect(a.Start, a.End)
		x1, y1, x2, y2 := r.X, r.Y, r.X+r.W, r.Y+r.H
		switch handle {
		case HandleTL:
			x1, y1 = target.X, target.Y
		case HandleTR:
			x2, y1 = target.X, target.Y
		case HandleBL:
			x1, y2 = target.X, target.Y
		case HandleBR:
			x2, y2 = target.X, target.Y
		}
		if math.Abs(x2-x1) < 4 {
			if x2 >= x1 {
				x2 = x1 + 4
			} else {
				x2 = x1 - 4
			}
		}
		if math.Abs(y2-y1) < 4 {
			if y2 >= y1 {
				y2 = y1 + 4
			} else {
				y2 = y1 - 4
			}
		}
		out.Start = Point{X: math.Min(x1, x2), Y: math.Min(y1, y2)}
		out.End = Point{X: math.Max(x1, x2), Y: math.Max(y1, y2)}
		return out
	case KindText, KindStep:
		b := a.Bounds()
		if b.H <= 0 || b.W <= 0 {
			return out
		}
		var anchor Point
		switch handle {
		case HandleTL:
			anchor = Point{X: b.X + b.W, Y: b.Y + b.H}
		case HandleTR:
			anchor = Point{X: b.X, Y: b.Y + b.H}
		case HandleBL:
			anchor = Point{X: b.X + b.W, Y: b.Y}
		default:
			anchor = Point{X: b.X, Y: b.Y}
		}
		origDist := math.Hypot(b.W, b.H)
		newDist := math.Hypot(target.X-anchor.X, target.Y-anchor.Y)
		if origDist > 0 && newDist > 4 {
			ratio := newDist / origDist
			nextSize := a.FontSize() * ratio
			if nextSize < 10 {
				nextSize = 10
			}
			if nextSize > 160 {
				nextSize = 160
			}
			out.Style.FontSize = nextSize
		}
		return out
	case KindBrush, KindHighlighter:
		if len(a.Points) == 0 {
			return out
		}
		b := a.Bounds()
		if b.W <= 1 || b.H <= 1 {
			return out
		}
		var anchor Point
		switch handle {
		case HandleTL:
			anchor = Point{X: b.X + b.W, Y: b.Y + b.H}
		case HandleTR:
			anchor = Point{X: b.X, Y: b.Y + b.H}
		case HandleBL:
			anchor = Point{X: b.X + b.W, Y: b.Y}
		default:
			anchor = Point{X: b.X, Y: b.Y}
		}
		sx := math.Abs(target.X-anchor.X) / b.W
		sy := math.Abs(target.Y-anchor.Y) / b.H
		if sx < 0.1 {
			sx = 0.1
		}
		if sy < 0.1 {
			sy = 0.1
		}
		out.Points = make([]Point, len(a.Points))
		for i, p := range a.Points {
			out.Points[i] = Point{
				X: anchor.X + (p.X-anchor.X)*sx,
				Y: anchor.Y + (p.Y-anchor.Y)*sy,
			}
		}
		return out
	default:
		return out
	}
}

// RotatePoint rotates p around center by degrees clockwise (screen coordinates).
func rotatePoint(p, center Point, degrees float64) Point {
	if degrees == 0 {
		return p
	}
	rad := degrees * math.Pi / 180
	sin, cos := math.Sin(rad), math.Cos(rad)
	dx, dy := p.X-center.X, p.Y-center.Y
	return Point{X: center.X + dx*cos - dy*sin, Y: center.Y + dx*sin + dy*cos}
}

func normalizeRect(a, b Point) Rect {
	x1, x2 := a.X, b.X
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	y1, y2 := a.Y, b.Y
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	return Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
}
