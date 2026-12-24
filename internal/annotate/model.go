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
	KindPolyline    Kind = "polyline"
	KindBrush       Kind = "brush"
	KindText        Kind = "text"
	KindMosaic      Kind = "mosaic"
	KindAutoMosaic  Kind = "auto_mosaic"
	KindSpotlight   Kind = "spotlight"
	KindMagnifier   Kind = "magnifier"
	KindWatermark   Kind = "watermark"
	KindBlur        Kind = "blur"
	KindErase       Kind = "erase"
	KindHighlighter Kind = "highlighter"
	KindStep        Kind = "step"
)

// AllKinds lists every annotation kind.
func AllKinds() []Kind {
	return []Kind{
		KindRect, KindEllipse, KindSpotlight, KindBrush, KindHighlighter,
		KindArrow, KindPolyline, KindMagnifier, KindText, KindWatermark,
		KindStep, KindMosaic, KindAutoMosaic, KindLine, KindBlur, KindErase,
	}
}

// PixPinToolKinds returns the 13 core PixPin annotation tools in display order.
func PixPinToolKinds() []Kind {
	return []Kind{
		KindRect, KindEllipse, KindSpotlight, KindBrush, KindHighlighter,
		KindArrow, KindPolyline, KindMagnifier, KindText, KindWatermark,
		KindStep, KindMosaic, KindAutoMosaic,
	}
}

// ShapeMode controls stroke vs fill rendering for Rect and Ellipse.
type ShapeMode uint8

const (
	ShapeOutline ShapeMode = iota
	ShapeFilled
	ShapeDashed
)

// ArrowStyle controls arrowhead geometry for KindArrow.
type ArrowStyle uint8

const (
	ArrowSolid ArrowStyle = iota // PixPin signature tapered solid dart arrow
	ArrowOpen                    // Classic V-shaped open line arrow
	ArrowDouble                  // Two-way double-headed arrow
)

// LineStyle controls line stroke style for KindLine and KindPolyline.
type LineStyle uint8

const (
	LineSolid LineStyle = iota
	LineDashed
	LineWavy
)

// SpotlightShape selects rectangular or elliptical spotlight cutout.
type SpotlightShape uint8

const (
	SpotlightRect SpotlightShape = iota
	SpotlightEllipse
)

// MagnifierShape selects circular or rectangular loupe viewport.
type MagnifierShape uint8

const (
	MagnifierCircle MagnifierShape = iota
	MagnifierRect
)

// WatermarkLayout selects placement mode for KindWatermark.
type WatermarkLayout uint8

const (
	WatermarkTile WatermarkLayout = iota
	WatermarkCorner
	WatermarkCenter
)

// StepStyle selects the appearance of KindStep badges.
type StepStyle uint8

const (
	StepFilled StepStyle = iota
	StepOutline
	StepArrow
)

// MosaicStyle selects pixelation, Gaussian blur, faceted low-poly, or clean
// irreversible privacy redaction styles.
type MosaicStyle uint8

const (
	MosaicPixel MosaicStyle = iota
	MosaicBlur
	MosaicLowPoly
	MosaicBarcode
	MosaicAvatar
	MosaicSolid
)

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

	// Shape & line enhancements
	ShapeMode    ShapeMode
	CornerRadius float64
	ArrowStyle   ArrowStyle
	CurvePoint   *Point
	LineStyle    LineStyle
	SmoothBrush  bool

	// Spotlight enhancements
	SpotlightShape SpotlightShape
	SpotlightDim   uint8 // 0 defaults to 145 (~57%)

	// Magnifier enhancements
	MagnifierShape MagnifierShape
	MagnifierZoom  float64 // 0 defaults to 2.0
	LoupeCenter    Point
	LoupeRadius    float64 // 0 auto-derives from source rect
	ShowConnector  bool
	ShowShadow     bool

	// Text enhancements
	TextBold   bool
	TextItalic bool
	TextStroke bool
	TextBg     bool

	// Watermark enhancements
	WatermarkLayout  WatermarkLayout
	WatermarkOpacity uint8 // 0 defaults to 96

	// Step enhancements
	StepStyle StepStyle

	// Mosaic and smart privacy enhancements
	MosaicStyle    MosaicStyle
	AutoCategory   string
	AutoUnmasked   bool
	AutoConfidence uint8
	AutoBgColor    color.NRGBA
}

// EffectiveSpotlightDim returns the dim alpha (0..255) for spotlight overlays.
func (a Annotation) EffectiveSpotlightDim() uint8 {
	if a.SpotlightDim == 0 {
		return 145
	}
	return a.SpotlightDim
}

// EffectiveMagnifierZoom returns the zoom factor for a magnifier annotation.
func (a Annotation) EffectiveMagnifierZoom() float64 {
	if a.MagnifierZoom < 1.1 {
		return 2.0
	}
	if a.MagnifierZoom > 6.0 {
		return 6.0
	}
	return a.MagnifierZoom
}

// EffectiveWatermarkOpacity returns alpha (0..255) for a watermark annotation.
func (a Annotation) EffectiveWatermarkOpacity() uint8 {
	if a.WatermarkOpacity == 0 {
		return 96
	}
	return a.WatermarkOpacity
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
	case KindMosaic:
		if len(a.Points) > 0 {
			return pointsBounds(a.Points, max(a.lineWidth(), float64(max(a.BlockSize, 12)))/2+2)
		}
		return normalizeRect(a.Start, a.End)
	case KindBlur, KindErase, KindSpotlight, KindWatermark:
		return normalizeRect(a.Start, a.End)
	case KindMagnifier:
		src, loupe := MagnifierGeometry(a)
		minX := math.Min(src.X, loupe.X)
		minY := math.Min(src.Y, loupe.Y)
		maxX := math.Max(src.X+src.W, loupe.X+loupe.W)
		maxY := math.Max(src.Y+src.H, loupe.Y+loupe.H)
		pad := a.lineWidth() + 6
		return Rect{X: minX - pad, Y: minY - pad, W: maxX - minX + 2*pad, H: maxY - minY + 2*pad}
	case KindLine, KindArrow:
		pts := []Point{a.Start, a.End}
		if a.CurvePoint != nil {
			pts = append(pts, *a.CurvePoint)
		}
		pad := a.lineWidth()/2 + 2
		if a.Kind == KindArrow {
			head := math.Max(12, a.lineWidth()*4)
			pad += head * 0.35
		}
		return pointsBounds(pts, pad)
	case KindPolyline:
		pad := a.lineWidth()/2 + 4
		if a.LineStyle == LineWavy {
			pad += math.Max(6, a.lineWidth()*2)
		}
		return pointsBounds(a.Points, pad)
	case KindStep:
		radius := a.StepRadius()
		r := Rect{X: a.Start.X - radius, Y: a.Start.Y - radius, W: 2 * radius, H: 2 * radius}
		if a.StepStyle == StepArrow && (a.End.X != a.Start.X || a.End.Y != a.Start.Y) {
			minX := math.Min(r.X, a.End.X-4)
			minY := math.Min(r.Y, a.End.Y-4)
			maxX := math.Max(r.X+r.W, a.End.X+4)
			maxY := math.Max(r.Y+r.H, a.End.Y+4)
			return Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}
		}
		return r
	case KindBrush, KindHighlighter:
		return pointsBounds(a.Points, a.lineWidth()/2+1)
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
		w = max(w, size*0.9)
		h := float64(max(1, len(lines))) * size * 1.35
		pad := 0.0
		if a.TextBg {
			pad = size * 0.35
		}
		return Rect{X: a.Start.X - pad, Y: a.Start.Y - pad*0.6, W: w + 2*pad, H: h + 1.2*pad}
	default:
		return normalizeRect(a.Start, a.End)
	}
}

func pointsBounds(pts []Point, pad float64) Rect {
	if len(pts) == 0 {
		return Rect{}
	}
	minX, minY := pts[0].X, pts[0].Y
	maxX, maxY := minX, minY
	for _, p := range pts[1:] {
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
	return Rect{X: minX - pad, Y: minY - pad, W: maxX - minX + 2*pad, H: maxY - minY + 2*pad}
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
	if a.CurvePoint != nil {
		cp := Point{X: a.CurvePoint.X + dx, Y: a.CurvePoint.Y + dy}
		out.CurvePoint = &cp
	}
	if a.Kind == KindMagnifier && (a.LoupeCenter.X != 0 || a.LoupeCenter.Y != 0) {
		out.LoupeCenter = Point{X: a.LoupeCenter.X + dx, Y: a.LoupeCenter.Y + dy}
	}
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
	HandleCurve // Midpoint control handle to bend an arrow
	HandleLoupe // Loupe center handle to reposition a magnifier viewport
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
		case HandleCurve:
			cp := target
			out.CurvePoint = &cp
		}
		return out
	case KindMagnifier:
		if handle == HandleLoupe {
			out.LoupeCenter = target
			return out
		}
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
		if math.Abs(x2-x1) < 8 {
			x2 = x1 + 8
		}
		if math.Abs(y2-y1) < 8 {
			y2 = y1 + 8
		}
		out.Start = Point{X: math.Min(x1, x2), Y: math.Min(y1, y2)}
		out.End = Point{X: math.Max(x1, x2), Y: math.Max(y1, y2)}
		return out
	case KindRect, KindEllipse, KindMosaic, KindBlur, KindErase, KindSpotlight, KindWatermark:
		if a.Kind == KindMosaic && len(a.Points) > 0 {
			return resizePoints(out, handle, target)
		}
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
		if a.Kind == KindStep && handle == HandleEnd {
			out.End = target
			return out
		}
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
	case KindBrush, KindHighlighter, KindPolyline:
		return resizePoints(out, handle, target)
	default:
		return out
	}
}

func resizePoints(out Annotation, handle ResizeHandle, target Point) Annotation {
	if len(out.Points) == 0 {
		return out
	}
	b := out.Bounds()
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
	pts := make([]Point, len(out.Points))
	for i, p := range out.Points {
		pts[i] = Point{
			X: anchor.X + (p.X-anchor.X)*sx,
			Y: anchor.Y + (p.Y-anchor.Y)*sy,
		}
	}
	out.Points = pts
	return out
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
