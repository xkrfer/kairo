package capture

import (
	"fmt"
	"image/color"
	"math"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/annotate"
	"github.com/xkrfer/kairo/internal/i18n"
)

// pixpinTheme holds unified PixPin-inspired floating chrome colors and shadows.
type pixpinTheme struct {
	Surface         s.Color
	SubSurface      s.Color
	Rim             s.Color
	Divider         s.Color
	Text            s.Color
	TextSecondary   s.Color
	HoverBg         s.Color
	PressedBg       s.Color
	ActiveCoralBg   s.Color
	ActiveCoralFg   s.Color
	ActiveBlueBg    s.Color
	ActiveBlueHover s.Color
	ActiveBlueFg    s.Color
	CopyGreenBg     s.Color
	CopyGreenHover  s.Color
	CopyGreenFg     s.Color
	DangerFg        s.Color
	SelectionBlue   s.Color
	BadgeBg         s.Color
	Shadow          s.Attr
	SubShadow       s.Attr
	PillBg          s.Color
	PillActiveBg    s.Color
	SegmentTrackBg  s.Color
	SegmentActiveBg s.Color
	WhiteSwatchRim  s.Color
}

func pixpinPalette(dark bool) pixpinTheme {
	if dark {
		return pixpinTheme{
			Surface:         s.Hex("#1E222B"),
			SubSurface:      s.Hex("#181C24"),
			Rim:             s.RGBA(255, 255, 255, 0.12),
			Divider:         s.RGBA(255, 255, 255, 0.13),
			Text:            s.Hex("#F1F5F9"),
			TextSecondary:   s.Hex("#94A3B8"),
			HoverBg:         s.RGBA(255, 255, 255, 0.08),
			PressedBg:       s.RGBA(255, 255, 255, 0.14),
			ActiveCoralBg:   s.RGBA(229, 72, 77, 0.22),
			ActiveCoralFg:   s.Hex("#FF8589"),
			ActiveBlueBg:    s.RGBA(43, 124, 255, 0.22),
			ActiveBlueHover: s.RGBA(43, 124, 255, 0.30),
			ActiveBlueFg:    s.Hex("#7CC0FF"),
			CopyGreenBg:     s.RGBA(16, 185, 129, 0.18),
			CopyGreenHover:  s.RGBA(16, 185, 129, 0.26),
			CopyGreenFg:     s.Hex("#6EE7B7"),
			DangerFg:        s.Hex("#FF777E"),
			SelectionBlue:   s.Hex("#3B8BFF"),
			BadgeBg:         s.RGBA(20, 23, 30, 0.92),
			Shadow: s.Shadow(
				s.BoxShadow{Y: 8, Blur: 26, Color: s.RGBA(0, 0, 0, 0.48)},
				s.BoxShadow{Y: 2, Blur: 6, Color: s.RGBA(0, 0, 0, 0.26)},
			),
			SubShadow: s.Shadow(
				s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.42)},
				s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, 0.24)},
			),
			PillBg:          s.RGBA(255, 255, 255, 0.07),
			PillActiveBg:    s.RGBA(43, 124, 255, 0.24),
			SegmentTrackBg:  s.RGBA(255, 255, 255, 0.06),
			SegmentActiveBg: s.Hex("#2C3342"),
			WhiteSwatchRim:  s.RGBA(255, 255, 255, 0.32),
		}
	}
	return pixpinTheme{
		Surface:         s.RGB(255, 255, 255),
		SubSurface:      s.Hex("#F8FAFC"),
		Rim:             s.RGBA(15, 23, 42, 0.10),
		Divider:         s.Hex("#E2E8F0"),
		Text:            s.Hex("#1E293B"),
		TextSecondary:   s.Hex("#64748B"),
		HoverBg:         s.Hex("#F1F5F9"),
		PressedBg:       s.Hex("#E2E8F0"),
		ActiveCoralBg:   s.Hex("#FFE8E8"),
		ActiveCoralFg:   s.Hex("#E5484D"),
		ActiveBlueBg:    s.Hex("#EEF5FF"),
		ActiveBlueHover: s.Hex("#DCEBFF"),
		ActiveBlueFg:    s.Hex("#2B7CFF"),
		CopyGreenBg:     s.Hex("#E8F8EF"),
		CopyGreenHover:  s.Hex("#D4F2E1"),
		CopyGreenFg:     s.Hex("#087D50"),
		DangerFg:        s.Hex("#E5484D"),
		SelectionBlue:   s.Hex("#2B7CFF"),
		BadgeBg:         s.RGBA(24, 27, 34, 0.92),
		Shadow: s.Shadow(
			s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(15, 23, 42, 0.16)},
			s.BoxShadow{Y: 2, Blur: 6, Color: s.RGBA(15, 23, 42, 0.08)},
		),
		SubShadow: s.Shadow(
			s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(15, 23, 42, 0.14)},
			s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(15, 23, 42, 0.06)},
		),
		PillBg:          s.Hex("#F1F5F9"),
		PillActiveBg:    s.Hex("#EEF5FF"),
		SegmentTrackBg:  s.Hex("#F1F5F9"),
		SegmentActiveBg: s.RGB(255, 255, 255),
		WhiteSwatchRim:  s.Hex("#CBD5E1"),
	}
}

// pixpinColorPresets provides 7 curated high-contrast annotation colors that fit
// cleanly in a compact single-row sub-bar.
var pixpinColorPresets = []color.NRGBA{
	{R: 239, G: 68, B: 68, A: 255},  // Coral Red (PixPin default)
	{R: 245, G: 158, B: 11, A: 255}, // Amber Orange
	{R: 250, G: 204, B: 21, A: 255}, // Bright Yellow
	{R: 16, G: 185, B: 129, A: 255}, // Emerald Green
	{R: 43, G: 124, B: 255, A: 255}, // PixPin Blue
	{R: 24, G: 24, B: 27, A: 255},   // Ink Black
	{R: 255, G: 255, B: 255, A: 255},
}

// pixpinChip renders a crisp compact toggle pill inside the secondary property bar.
func pixpinChip(label string, active bool, onClick func()) ui.Element {
	pt := pixpinPalette(theme.TokensOf().Dark)
	bg := pt.PillBg
	hoverBg := pt.PressedBg
	fg := pt.TextSecondary
	weight := 500
	if active {
		bg = pt.PillActiveBg
		hoverBg = pt.ActiveBlueHover
		fg = pt.ActiveBlueFg
		weight = 600
	}
	return ui.ButtonBase().Label(label).Style(
		s.Height(22), s.Padding(0, 7), s.Radius(6),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(bg), s.TextColor(fg), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(hoverBg)),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(weight), s.SingleLine(true))
	})
}

// pixpinSegmentOption renders one crisp tab inside a segmented group switcher.
func pixpinSegmentOption(label string, active bool, onClick func()) ui.Element {
	pt := pixpinPalette(theme.TokensOf().Dark)
	bg := s.Transparent
	fg := pt.TextSecondary
	weight := 500
	var sh s.Attr
	if active {
		bg = pt.SegmentActiveBg
		fg = pt.ActiveCoralFg
		weight = 600
		sh = s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(15, 23, 42, 0.10)})
	}
	return ui.ButtonBase().Label(label).Style(
		s.Height(20), s.Padding(0, 7), s.Radius(5),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(bg), s.TextColor(fg), s.Cursor(s.CursorPointer),
		sh,
		s.Hover(s.TextColor(pt.Text)),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(weight), s.SingleLine(true))
	})
}

// drawPixPinSelectionChrome paints the crisp #2B7CFF frame, 8 white-fill square
// corner/edge anchors, and the floating dark dimension pill.
func drawPixPinSelectionChrome(p *ui.Painter, sel, bar ui.Rect, borderWidth float32, showAnchors bool, logicalW, logicalH float32) ui.Rect {
	blue := s.Hex("#2B7CFF")
	if borderWidth <= 0 {
		borderWidth = 1.75
	}
	p.Border(sel, blue, borderWidth, 0)
	if showAnchors {
		const aSize = float32(7)
		mx, my := sel.X+sel.W/2, sel.Y+sel.H/2
		anchors := [][2]float32{
			{sel.X, sel.Y}, {mx, sel.Y}, {sel.X + sel.W, sel.Y},
			{sel.X, my}, {sel.X + sel.W, my},
			{sel.X, sel.Y + sel.H}, {mx, sel.Y + sel.H}, {sel.X + sel.W, sel.Y + sel.H},
		}
		for _, pt := range anchors {
			ar := ui.Rect{X: pt[0] - aSize/2, Y: pt[1] - aSize/2, W: aSize, H: aSize}
			p.Fill(ar, s.RGB(255, 255, 255), 1.5)
			p.Border(ar, blue, 1.5, 1.5)
		}
	}

	label := fmt.Sprintf("%.0f × %.0f", math.Round(float64(sel.W)), math.Round(float64(sel.H)))
	layout := p.ShapeText(label, s.FontSize(11.5), 0)
	badge := sizeLabelBounds(sel, bar, layout.Width+16, layout.Height+8, logicalW, logicalH)
	p.Fill(badge, s.RGBA(24, 27, 34, 0.92), 6)
	p.Border(badge, s.RGBA(255, 255, 255, 0.14), 1, 6)
	p.Text(layout, badge.X+8, badge.Y+4, s.RGB(255, 255, 255))
	return badge
}

// drawPixPinAnnotationPreview renders live interactive vector previews matching
// PixPin's 13-tool annotation engine.
func drawPixPinAnnotationPreview(p *ui.Painter, ann annotate.Annotation, sel ui.Rect, scaleX, scaleY float64) {
	if scaleX <= 0 {
		scaleX = 1
	}
	if scaleY <= 0 {
		scaleY = 1
	}
	toLogical := func(pt annotate.Point) (float32, float32) {
		return sel.X + float32(pt.X/scaleX), sel.Y + float32(pt.Y/scaleY)
	}
	c := ann.Style.Color
	if c.A == 0 {
		c.A = 255
	}
	col := s.RGBA(c.R, c.G, c.B, float32(c.A)/255)
	lineWidth := ann.Style.LineWidth
	if lineWidth <= 0 {
		lineWidth = 2
	}
	avgScale := (scaleX + scaleY) / 2
	width := float32(lineWidth / avgScale)
	if width < 1 {
		width = 1
	}

	strokeDashed := func(a, b [2]float32) {
		dx, dy := float64(b[0]-a[0]), float64(b[1]-a[1])
		total := math.Hypot(dx, dy)
		if total < 1 {
			return
		}
		dash := math.Max(6, float64(width)*3)
		gap := math.Max(4, float64(width)*2)
		ux, uy := dx/total, dy/total
		for d := 0.0; d < total; d += dash + gap {
			end := math.Min(d+dash, total)
			p.StrokePolyline([][2]float32{
				{a[0] + float32(ux*d), a[1] + float32(uy*d)},
				{a[0] + float32(ux*end), a[1] + float32(uy*end)},
			}, width, col)
		}
	}

	switch ann.Kind {
	case annotate.KindRect:
		x1, y1 := toLogical(ann.Start)
		x2, y2 := toLogical(ann.End)
		left, right := minFloat(x1, x2), maxF(x1, x2)
		top, bottom := minFloat(y1, y2), maxF(y1, y2)
		r := ui.Rect{X: left, Y: top, W: right - left, H: bottom - top}
		rad := float32(ann.CornerRadius / avgScale)
		if ann.Rotation == 0 {
			switch ann.ShapeMode {
			case annotate.ShapeFilled:
				p.Fill(r, col, rad)
				return
			case annotate.ShapeOutline:
				if rad > 0 {
					p.Border(r, col, width, rad)
					return
				}
			}
		}
		cx, cy := (float64(left)+float64(right))/2, (float64(top)+float64(bottom))/2
		corners := [][2]float32{{left, top}, {right, top}, {right, bottom}, {left, bottom}}
		if ann.Rotation != 0 {
			for i := range corners {
				corners[i][0], corners[i][1] = rotateLogicalPoint(float64(corners[i][0]), float64(corners[i][1]), cx, cy, ann.Rotation)
			}
		}
		for i := 0; i < len(corners); i++ {
			if ann.ShapeMode == annotate.ShapeDashed {
				strokeDashed(corners[i], corners[(i+1)%len(corners)])
			} else {
				p.StrokePolyline([][2]float32{corners[i], corners[(i+1)%len(corners)]}, width, col)
			}
		}

	case annotate.KindEllipse:
		x1, y1 := toLogical(ann.Start)
		x2, y2 := toLogical(ann.End)
		left, right := minFloat(x1, x2), maxF(x1, x2)
		top, bottom := minFloat(y1, y2), maxF(y1, y2)
		w, h := right-left, bottom-top
		if w <= 0 || h <= 0 {
			return
		}
		if ann.ShapeMode == annotate.ShapeFilled && ann.Rotation == 0 && math.Abs(float64(w-h)) < 1.5 {
			p.Fill(ui.Rect{X: left, Y: top, W: w, H: h}, col, w/2)
			return
		}
		cx, cy := (float64(left)+float64(right))/2, (float64(top)+float64(bottom))/2
		rx, ry := float64(w)/2, float64(h)/2
		if ann.ShapeMode == annotate.ShapeFilled {
			steps := max(12, int(h/2))
			for i := 0; i < steps; i++ {
				frac := (float64(i)+0.5)/float64(steps)*2 - 1
				span := math.Sqrt(math.Max(0, 1-frac*frac)) * rx
				sy := top + float32((frac+1)/2)*h
				p.Fill(ui.Rect{X: float32(cx - span), Y: sy - 1, W: float32(2 * span), H: maxF(2, h/float32(steps)+0.5)}, col, 0)
			}
			return
		}
		pts := make([][2]float32, 0, 97)
		for i := 0; i <= 96; i++ {
			a := 2 * math.Pi * float64(i) / 96
			px := cx + rx*math.Cos(a)
			py := cy + ry*math.Sin(a)
			if ann.Rotation != 0 {
				lx, ly := rotateLogicalPoint(px, py, cx, cy, ann.Rotation)
				pts = append(pts, [2]float32{lx, ly})
			} else {
				pts = append(pts, [2]float32{float32(px), float32(py)})
			}
		}
		if ann.ShapeMode == annotate.ShapeDashed {
			for i := 0; i+3 < len(pts); i += 6 {
				p.StrokePolyline(pts[i:min(len(pts), i+4)], width, col)
			}
		} else {
			p.StrokePolyline(pts, width, col)
		}

	case annotate.KindLine:
		x1, y1 := toLogical(ann.Start)
		x2, y2 := toLogical(ann.End)
		switch ann.LineStyle {
		case annotate.LineDashed:
			strokeDashed([2]float32{x1, y1}, [2]float32{x2, y2})
		case annotate.LineWavy:
			waved := annotate.WavyPolyline([]annotate.Point{ann.Start, ann.End}, math.Max(4, lineWidth*1.4), math.Max(16, lineWidth*6))
			drawLogicalPoints(p, waved, toLogical, width, col)
		default:
			p.StrokePolyline([][2]float32{{x1, y1}, {x2, y2}}, width, col)
		}

	case annotate.KindPolyline:
		if len(ann.Points) < 2 {
			return
		}
		switch ann.LineStyle {
		case annotate.LineDashed:
			for i := 1; i < len(ann.Points); i++ {
				x1, y1 := toLogical(ann.Points[i-1])
				x2, y2 := toLogical(ann.Points[i])
				strokeDashed([2]float32{x1, y1}, [2]float32{x2, y2})
			}
		case annotate.LineWavy:
			waved := annotate.WavyPolyline(ann.Points, math.Max(4, lineWidth*1.4), math.Max(16, lineWidth*6))
			drawLogicalPoints(p, waved, toLogical, width, col)
		default:
			drawLogicalPoints(p, ann.Points, toLogical, width, col)
		}

	case annotate.KindArrow:
		drawPixPinArrowPreview(p, ann, toLogical, width, col)

	case annotate.KindBrush, annotate.KindHighlighter:
		pts := ann.Points
		if ann.SmoothBrush && len(pts) >= 3 {
			pts = annotate.SmoothPoints(pts)
		}
		drawLogicalPoints(p, pts, toLogical, width, col)

	case annotate.KindText:
		x, y := toLogical(ann.Start)
		size := float32(ann.FontSize() / scaleY)
		if size < 1 {
			size = 1
		}
		layout := p.ShapeText(ann.Text, s.FontSize(size), 0)
		textCol := col
		if ann.TextBg {
			pad := maxF(4, size*0.32)
			bgRect := ui.Rect{X: x - pad, Y: y - pad*0.5, W: layout.Width + pad*2, H: layout.Height + pad}
			p.Fill(bgRect, col, maxF(5, size*0.25))
			if float64(c.R)*0.299+float64(c.G)*0.587+float64(c.B)*0.114 > 180 {
				textCol = s.Hex("#0F172A")
			} else {
				textCol = s.RGB(255, 255, 255)
			}
		} else if ann.TextStroke {
			outline := s.RGBA(255, 255, 255, 0.94)
			if float64(c.R)*0.299+float64(c.G)*0.587+float64(c.B)*0.114 > 180 {
				outline = s.RGBA(15, 23, 42, 0.88)
			}
			r := maxF(1.2, size*0.06)
			for _, off := range [][2]float32{{-r, 0}, {r, 0}, {0, -r}, {0, r}} {
				p.Text(layout, x+off[0], y+off[1], outline)
			}
		}
		p.Text(layout, x, y, textCol)
		if ann.TextBold {
			p.Text(layout, x+0.8, y, textCol)
		}

	case annotate.KindStep:
		x, y := toLogical(ann.Start)
		radius := float32(ann.StepRadius() / avgScale)
		if radius < 4 {
			radius = 4
		}
		if ann.StepStyle == annotate.StepArrow && (ann.End.X != ann.Start.X || ann.End.Y != ann.Start.Y) {
			arrowW := maxF(2.5, radius*0.24)
			arrowAnn := annotate.Annotation{
				Kind:       annotate.KindArrow,
				Start:      ann.Start,
				End:        ann.End,
				ArrowStyle: annotate.ArrowSolid,
				Style:      annotate.Style{Color: c, LineWidth: float64(arrowW) * avgScale},
			}
			drawPixPinArrowPreview(p, arrowAnn, toLogical, arrowW, col)
		}
		bubble := ui.Rect{X: x - radius, Y: y - radius, W: radius * 2, H: radius * 2}
		if ann.StepStyle == annotate.StepOutline {
			p.Fill(bubble, s.RGBA(255, 255, 255, 0.95), radius)
			p.Border(bubble, col, maxF(2, radius*0.16), radius)
		} else {
			p.Fill(bubble, col, radius)
			p.Border(bubble, s.RGBA(255, 255, 255, 0.92), 1.5, radius)
		}
		number := ann.StepNumber
		if number <= 0 {
			number = 1
		}
		size := radius * 1.1
		layout := p.ShapeText(strconv.Itoa(number), s.FontSize(size), 0)
		textColor := s.RGB(255, 255, 255)
		if ann.StepStyle == annotate.StepOutline {
			textColor = col
		} else if c.R > 200 && c.G > 200 && c.B > 200 {
			textColor = s.RGB(0, 0, 0)
		}
		p.Text(layout, x-layout.Width/2, y-layout.Height/2, textColor)

	case annotate.KindMosaic, annotate.KindBlur:
		if len(ann.Points) > 0 {
			drawLogicalPoints(p, ann.Points, toLogical, maxF(width, 10), s.RGBA(99, 102, 241, 0.45))
			return
		}
		x1, y1 := toLogical(ann.Start)
		x2, y2 := toLogical(ann.End)
		r := ui.Rect{X: minFloat(x1, x2), Y: minFloat(y1, y2), W: float32(math.Abs(float64(x2 - x1))), H: float32(math.Abs(float64(y2 - y1)))}
		if r.W > 0 && r.H > 0 {
			p.Border(r, s.RGBA(99, 102, 241, 0.9), 1.5, 2)
		}

	case annotate.KindMagnifier:
		src, loupe := annotate.MagnifierGeometry(ann)
		sr := ui.Rect{
			X: sel.X + float32(src.X/scaleX), Y: sel.Y + float32(src.Y/scaleY),
			W: float32(src.W / scaleX), H: float32(src.H / scaleY),
		}
		p.Border(sr, col, 1.5, 2)
		if loupe.W > 0 {
			lr := ui.Rect{
				X: sel.X + float32(loupe.X/scaleX), Y: sel.Y + float32(loupe.Y/scaleY),
				W: float32(loupe.W / scaleX), H: float32(loupe.H / scaleY),
			}
			rad := float32(8)
			if ann.MagnifierShape == annotate.MagnifierCircle {
				rad = minFloat(lr.W, lr.H) / 2
			}
			p.Border(lr, col, maxF(2, width), rad)
		}

	case annotate.KindErase:
		x1, y1 := toLogical(ann.Start)
		x2, y2 := toLogical(ann.End)
		r := ui.Rect{X: minFloat(x1, x2), Y: minFloat(y1, y2), W: float32(math.Abs(float64(x2 - x1))), H: float32(math.Abs(float64(y2 - y1)))}
		if r.W > 0 && r.H > 0 {
			p.Fill(r, s.RGBA(43, 124, 255, 0.16), 3)
			p.Border(r, s.RGBA(43, 124, 255, 0.95), 1.5, 3)
		}
	}
}

func drawLogicalPoints(p *ui.Painter, pts []annotate.Point, toLogical func(annotate.Point) (float32, float32), width float32, col s.Color) {
	if len(pts) == 0 {
		return
	}
	lpts := make([][2]float32, 0, len(pts))
	for _, pt := range pts {
		x, y := toLogical(pt)
		lpts = append(lpts, [2]float32{x, y})
	}
	if len(lpts) == 1 {
		r := width / 2
		p.Fill(ui.Rect{X: lpts[0][0] - r, Y: lpts[0][1] - r, W: width, H: width}, col, r)
		return
	}
	p.StrokePolyline(lpts, width, col)
}

func drawPixPinArrowPreview(p *ui.Painter, ann annotate.Annotation, toLogical func(annotate.Point) (float32, float32), width float32, col s.Color) {
	x1, y1 := toLogical(ann.Start)
	x2, y2 := toLogical(ann.End)
	dx, dy := float64(x2-x1), float64(y2-y1)
	length := math.Hypot(dx, dy)
	if length < 1 {
		return
	}
	w := float64(width)
	if w < 1.5 {
		w = 1.5
	}

	fillSolidHead := func(tipX, tipY float32, angle float64) {
		headLen := math.Max(16, w*5.0)
		headHalfW := math.Max(7.5, w*2.3)
		ux, uy := math.Cos(angle), math.Sin(angle)
		nx, ny := -uy, ux
		baseX := float64(tipX) - ux*headLen
		baseY := float64(tipY) - uy*headLen
		notchX := float64(tipX) - ux*(headLen*0.74)
		notchY := float64(tipY) - uy*(headLen*0.74)

		var head ui.Path
		head.MoveTo(tipX, tipY)
		head.LineTo(float32(baseX+nx*headHalfW), float32(baseY+ny*headHalfW))
		head.LineTo(float32(notchX), float32(notchY))
		head.LineTo(float32(baseX-nx*headHalfW), float32(baseY-ny*headHalfW))
		head.Close()
		p.FillPath(&head, col)
	}

	strokeOpenHead := func(tipX, tipY float32, angle float64) {
		headLen := math.Max(15, w*4.6)
		const spread = math.Pi / 6
		lx := tipX + float32(math.Cos(angle+math.Pi-spread)*headLen)
		ly := tipY + float32(math.Sin(angle+math.Pi-spread)*headLen)
		rx := tipX + float32(math.Cos(angle+math.Pi+spread)*headLen)
		ry := tipY + float32(math.Sin(angle+math.Pi+spread)*headLen)

		var barb ui.Path
		barb.Cap(ui.RoundCap).Join(ui.RoundJoin)
		barb.MoveTo(lx, ly)
		barb.LineTo(tipX, tipY)
		barb.LineTo(rx, ry)
		p.StrokePath(&barb, float32(w), col)
	}

	if ann.CurvePoint != nil {
		cx, cy := toLogical(*ann.CurvePoint)
		endAngle := math.Atan2(float64(y2-cy), float64(x2-cx))
		startAngle := math.Atan2(float64(y1-cy), float64(x1-cx))
		headLen := math.Max(16, w*5.0)
		trim := headLen * 0.65
		sx, sy := x1, y1
		ex, ey := x2, y2
		if ann.ArrowStyle != annotate.ArrowOpen {
			ex = x2 - float32(math.Cos(endAngle)*trim)
			ey = y2 - float32(math.Sin(endAngle)*trim)
		}
		if ann.ArrowStyle == annotate.ArrowDouble {
			sx = x1 - float32(math.Cos(startAngle)*trim)
			sy = y1 - float32(math.Sin(startAngle)*trim)
		}
		var curve ui.Path
		curve.Cap(ui.RoundCap).Join(ui.RoundJoin)
		curve.MoveTo(sx, sy)
		curve.QuadTo(cx, cy, ex, ey)
		p.StrokePath(&curve, float32(w), col)
		if ann.ArrowStyle == annotate.ArrowOpen {
			strokeOpenHead(x2, y2, endAngle)
		} else {
			fillSolidHead(x2, y2, endAngle)
		}
		if ann.ArrowStyle == annotate.ArrowDouble {
			fillSolidHead(x1, y1, startAngle)
		}
		return
	}

	angle := math.Atan2(dy, dx)
	ux, uy := dx/length, dy/length
	nx, ny := -uy, ux

	switch ann.ArrowStyle {
	case annotate.ArrowOpen:
		var shaft ui.Path
		shaft.Cap(ui.RoundCap)
		shaft.MoveTo(x1, y1)
		shaft.LineTo(x2, y2)
		p.StrokePath(&shaft, float32(w), col)
		strokeOpenHead(x2, y2, angle)

	case annotate.ArrowDouble:
		headLen := math.Max(16, w*5.0)
		trim := math.Min(length*0.35, headLen*0.65)
		var shaft ui.Path
		shaft.Cap(ui.RoundCap)
		shaft.MoveTo(x1+float32(ux*trim), y1+float32(uy*trim))
		shaft.LineTo(x2-float32(ux*trim), y2-float32(uy*trim))
		p.StrokePath(&shaft, float32(w), col)
		fillSolidHead(x2, y2, angle)
		fillSolidHead(x1, y1, angle+math.Pi)

	default: // ArrowSolid: PixPin signature tapered solid dart arrow
		headLen := math.Min(length*0.85, math.Max(16, w*5.0))
		headHalfW := math.Max(7.5, w*2.3)
		tailW := math.Max(1.0, w*0.36)
		neckW := math.Max(2.6, w*0.95)
		neckDist := math.Max(0, length-headLen*0.76)
		baseDist := math.Max(0, length-headLen)
		neckX := float64(x1) + ux*neckDist
		neckY := float64(y1) + uy*neckDist
		baseX := float64(x1) + ux*baseDist
		baseY := float64(y1) + uy*baseDist

		var dart ui.Path
		dart.MoveTo(float32(float64(x1)+nx*tailW), float32(float64(y1)+ny*tailW))
		dart.LineTo(float32(neckX+nx*neckW), float32(neckY+ny*neckW))
		dart.LineTo(float32(baseX+nx*headHalfW), float32(baseY+ny*headHalfW))
		dart.LineTo(x2, y2)
		dart.LineTo(float32(baseX-nx*headHalfW), float32(baseY-ny*headHalfW))
		dart.LineTo(float32(neckX-nx*neckW), float32(neckY-ny*neckW))
		dart.LineTo(float32(float64(x1)-nx*tailW), float32(float64(y1)-ny*tailW))
		dart.Close()
		p.FillPath(&dart, col)
	}
}

// pixpinToolbarButtonStyle styles floating toolbar icon buttons cleanly without
// icon scaling jitter: soft coral active pill for annotations, soft green for Copy.
func pixpinToolbarButtonStyle(dark bool, key i18n.Key, active bool, isAnnotation bool) s.Attr {
	pt := pixpinPalette(dark)
	fg := pt.Text
	bg := s.Transparent
	hoverBg := pt.HoverBg
	pressedBg := pt.PressedBg
	switch {
	case active && isAnnotation:
		fg = pt.ActiveCoralFg
		bg = pt.ActiveCoralBg
		hoverBg = pt.ActiveCoralBg
		pressedBg = pt.ActiveCoralBg
	case active:
		fg = pt.ActiveBlueFg
		bg = pt.ActiveBlueBg
		hoverBg = pt.ActiveBlueHover
		pressedBg = pt.ActiveBlueHover
	case key == i18n.ActionCopy:
		fg = pt.CopyGreenFg
		bg = pt.CopyGreenBg
		hoverBg = pt.CopyGreenHover
		pressedBg = pt.CopyGreenHover
	case key == i18n.ActionCancel:
		fg = pt.DangerFg
	}
	return s.Of(
		s.TextColor(fg),
		s.Background(bg),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(hoverBg)),
		s.Pressed(s.Background(pressedBg)),
		s.Disabled(s.Background(s.Transparent), s.TextColor(pt.TextSecondary.Alpha(0.32)), s.Cursor(s.CursorDefault)),
	)
}
