package pin

import (
	"image"
	"image/color"
	"math"
	"sort"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xkrfer/kairo/internal/bridge"
)

// TextMarkKind identifies a document-style markup placed on recognized pin text.
type TextMarkKind int

const (
	MarkHighlight TextMarkKind = iota
	MarkWavy
	MarkUnderline
	MarkStrike
)

// normRect is a normalized rectangle in top-left image coordinates [0..1].
type normRect struct {
	X, Y, W, H float64
}

// TextMark represents one non-destructive highlight or underline applied to a
// selected span of OCR text on a pin image.
type TextMark struct {
	Kind  TextMarkKind
	Color color.NRGBA
	Rects []normRect
}

// DefaultMarkColor returns the PixPin-inspired default color for each mark kind.
func DefaultMarkColor(kind TextMarkKind) color.NRGBA {
	switch kind {
	case MarkHighlight:
		return color.NRGBA{R: 255, G: 210, B: 82, A: 118}
	case MarkWavy:
		return color.NRGBA{R: 244, G: 114, B: 128, A: 235}
	case MarkUnderline:
		return color.NRGBA{R: 43, G: 124, B: 255, A: 230}
	case MarkStrike:
		return color.NRGBA{R: 229, G: 72, B: 77, A: 225}
	default:
		return color.NRGBA{R: 255, G: 210, B: 82, A: 118}
	}
}

// ocrLine is a recognized text line in top-left normalized coordinates with
// weighted per-character horizontal offsets in [0..1] along the line width.
type ocrLine struct {
	Text        string
	Runes       []rune
	Rect        normRect
	CharOffsets []float64 // len == len(Runes)+1, monotonically increasing 0..1
}

type textPos struct {
	Line int
	Char int
}

type textSelection struct {
	Anchor textPos
	Focus  textPos
	Active bool
}

func (sel textSelection) ordered() (textPos, textPos) {
	a, b := sel.Anchor, sel.Focus
	if a.Line > b.Line || (a.Line == b.Line && a.Char > b.Char) {
		return b, a
	}
	return a, b
}

func (sel textSelection) Empty() bool {
	if !sel.Active {
		return true
	}
	a, b := sel.ordered()
	return a.Line == b.Line && a.Char == b.Char
}

func runeAdvanceWeight(r rune) float64 {
	if unicode.IsSpace(r) {
		return 0.55
	}
	if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
		return 1.85
	}
	if r >= 0x3000 && r <= 0x303F || r >= 0xFF00 && r <= 0xFFEF {
		return 1.75
	}
	switch r {
	case 'i', 'l', 'I', '!', '.', ',', ':', ';', '|', '\'', '`':
		return 0.55
	case 'm', 'w', 'M', 'W', '@', '%':
		return 1.35
	}
	return 1.0
}

func buildCharOffsets(runes []rune) []float64 {
	n := len(runes)
	offsets := make([]float64, n+1)
	if n == 0 {
		return offsets
	}
	total := 0.0
	for i, r := range runes {
		total += runeAdvanceWeight(r)
		offsets[i+1] = total
	}
	if total <= 0 {
		for i := range offsets {
			offsets[i] = float64(i) / float64(n)
		}
		return offsets
	}
	for i := range offsets {
		offsets[i] /= total
	}
	offsets[n] = 1
	return offsets
}

// buildOCRLines converts Apple Vision OCR blocks (bottom-left normalized) into
// top-left normalized lines sorted in natural reading order.
func buildOCRLines(blocks []bridge.OCRBlock) []ocrLine {
	if len(blocks) == 0 {
		return nil
	}
	lines := make([]ocrLine, 0, len(blocks))
	for _, b := range blocks {
		text := strings.TrimSpace(b.Text)
		if text == "" || b.W <= 0 || b.H <= 0 {
			continue
		}
		x := clamp01(b.X)
		y := clamp01(1.0 - b.Y - b.H)
		w := clamp01(b.X+b.W) - x
		h := clamp01(1.0-b.Y) - y
		if w <= 0.001 || h <= 0.001 {
			continue
		}
		runes := []rune(text)
		lines = append(lines, ocrLine{
			Text:        text,
			Runes:       runes,
			Rect:        normRect{X: x, Y: y, W: w, H: h},
			CharOffsets: buildCharOffsets(runes),
		})
	}
	sort.SliceStable(lines, func(i, j int) bool {
		a, b := lines[i].Rect, lines[j].Rect
		sameRowTol := min(a.H, b.H) * 0.55
		if math.Abs((a.Y+a.H/2)-(b.Y+b.H/2)) <= sameRowTol {
			return a.X < b.X
		}
		return a.Y < b.Y
	})
	return lines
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

func (l ocrLine) charIndexAt(nx float64) int {
	n := len(l.Runes)
	if n == 0 || l.Rect.W <= 0 {
		return 0
	}
	rel := clamp01((nx - l.Rect.X) / l.Rect.W)
	bestIdx := 0
	bestDist := math.MaxFloat64
	for i, off := range l.CharOffsets {
		d := math.Abs(off - rel)
		if d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}
	return bestIdx
}

func (l ocrLine) spanRect(startChar, endChar int) normRect {
	n := len(l.Runes)
	if startChar < 0 {
		startChar = 0
	}
	if endChar > n {
		endChar = n
	}
	if startChar >= endChar || n == 0 {
		return normRect{}
	}
	x0 := l.Rect.X + l.Rect.W*l.CharOffsets[startChar]
	x1 := l.Rect.X + l.Rect.W*l.CharOffsets[endChar]
	return normRect{X: x0, Y: l.Rect.Y, W: max(0, x1-x0), H: l.Rect.H}
}

func hitTestOCRLine(lines []ocrLine, nx, ny float64) (int, bool) {
	const padX = 0.008
	const padY = 0.008
	for i, l := range lines {
		if nx >= l.Rect.X-padX && nx <= l.Rect.X+l.Rect.W+padX &&
			ny >= l.Rect.Y-padY && ny <= l.Rect.Y+l.Rect.H+padY {
			return i, true
		}
	}
	return -1, false
}

func nearestTextPos(lines []ocrLine, nx, ny float64) (textPos, bool) {
	if len(lines) == 0 {
		return textPos{}, false
	}
	if idx, ok := hitTestOCRLine(lines, nx, ny); ok {
		return textPos{Line: idx, Char: lines[idx].charIndexAt(nx)}, true
	}
	bestLine := 0
	bestScore := math.MaxFloat64
	for i, l := range lines {
		cy := l.Rect.Y + l.Rect.H/2
		dy := math.Abs(ny - cy)
		dx := 0.0
		if nx < l.Rect.X {
			dx = l.Rect.X - nx
		} else if nx > l.Rect.X+l.Rect.W {
			dx = nx - (l.Rect.X + l.Rect.W)
		}
		score := dy*3.0 + dx
		if score < bestScore {
			bestScore = score
			bestLine = i
		}
	}
	l := lines[bestLine]
	if ny < l.Rect.Y && nx < l.Rect.X {
		return textPos{Line: bestLine, Char: 0}, true
	}
	if ny > l.Rect.Y+l.Rect.H && nx > l.Rect.X+l.Rect.W {
		return textPos{Line: bestLine, Char: len(l.Runes)}, true
	}
	return textPos{Line: bestLine, Char: l.charIndexAt(nx)}, true
}

func selectedOCRText(lines []ocrLine, sel textSelection) string {
	if sel.Empty() || len(lines) == 0 {
		return ""
	}
	a, b := sel.ordered()
	if a.Line < 0 {
		a.Line = 0
	}
	if b.Line >= len(lines) {
		b.Line = len(lines) - 1
	}
	if a.Line > b.Line {
		return ""
	}
	var out strings.Builder
	for li := a.Line; li <= b.Line; li++ {
		l := lines[li]
		sIdx, eIdx := 0, len(l.Runes)
		if li == a.Line {
			sIdx = min(max(0, a.Char), len(l.Runes))
		}
		if li == b.Line {
			eIdx = min(max(0, b.Char), len(l.Runes))
		}
		if sIdx >= eIdx {
			continue
		}
		if out.Len() > 0 {
			prev := lines[li-1].Rect
			cur := l.Rect
			if math.Abs((prev.Y+prev.H/2)-(cur.Y+cur.H/2)) <= min(prev.H, cur.H)*0.55 {
				out.WriteByte(' ')
			} else {
				out.WriteByte('\n')
			}
		}
		out.WriteString(string(l.Runes[sIdx:eIdx]))
	}
	return out.String()
}

func allOCRText(lines []ocrLine) string {
	if len(lines) == 0 {
		return ""
	}
	return selectedOCRText(lines, textSelection{
		Anchor: textPos{Line: 0, Char: 0},
		Focus:  textPos{Line: len(lines) - 1, Char: len(lines[len(lines)-1].Runes)},
		Active: true,
	})
}

func selectionNormRects(lines []ocrLine, sel textSelection) []normRect {
	if sel.Empty() || len(lines) == 0 {
		return nil
	}
	a, b := sel.ordered()
	if a.Line < 0 {
		a.Line = 0
	}
	if b.Line >= len(lines) {
		b.Line = len(lines) - 1
	}
	var rects []normRect
	for li := a.Line; li <= b.Line; li++ {
		l := lines[li]
		sIdx, eIdx := 0, len(l.Runes)
		if li == a.Line {
			sIdx = min(max(0, a.Char), len(l.Runes))
		}
		if li == b.Line {
			eIdx = min(max(0, b.Char), len(l.Runes))
		}
		if r := l.spanRect(sIdx, eIdx); r.W > 0 && r.H > 0 {
			rects = append(rects, r)
		}
	}
	return rects
}

func drawWavyPainterLine(pt *ui.Painter, x0, x1, y, amp, period, strokeW float32, col s.Color) {
	if x1 <= x0+1 {
		return
	}
	var p ui.Path
	p.Cap(ui.RoundCap)
	p.Join(ui.RoundJoin)
	steps := max(4, int((x1-x0)/1.8))
	for i := 0; i <= steps; i++ {
		t := float32(i) / float32(steps)
		x := x0 + (x1-x0)*t
		wy := y + amp*float32(math.Sin(float64(x-x0)*2*math.Pi/float64(period)))
		if i == 0 {
			p.MoveTo(x, wy)
		} else {
			p.LineTo(x, wy)
		}
	}
	pt.StrokePath(&p, strokeW, col)
}

func drawPinTextOverlay(pt *ui.Painter, bounds ui.Rect, marks []TextMark, selRects []normRect) {
	w, h := bounds.W, bounds.H
	for _, m := range marks {
		col := s.RGBA(m.Color.R, m.Color.G, m.Color.B, float32(m.Color.A)/255.0)
		for _, nr := range m.Rects {
			rx := bounds.X + float32(nr.X)*w
			ry := bounds.Y + float32(nr.Y)*h
			rw := float32(nr.W) * w
			rh := float32(nr.H) * h
			switch m.Kind {
			case MarkHighlight:
				padY := max(float32(1), rh*0.08)
				pt.Fill(ui.Rect{X: rx - 1, Y: ry - padY, W: rw + 2, H: rh + padY*2}, col, min(float32(4), rh*0.22))
			case MarkWavy:
				amp := min(float32(2.4), max(float32(1.3), rh*0.10))
				period := min(float32(10), max(float32(6), rh*0.42))
				strokeW := min(float32(2.2), max(float32(1.4), rh*0.09))
				drawWavyPainterLine(pt, rx, rx+rw, ry+rh+amp*0.65, amp, period, strokeW, col)
			case MarkUnderline:
				strokeW := min(float32(2.5), max(float32(1.5), rh*0.10))
				pt.Line(rx, ry+rh+strokeW*0.5, rx+rw, ry+rh+strokeW*0.5, strokeW, col)
			case MarkStrike:
				strokeW := min(float32(2.2), max(float32(1.4), rh*0.09))
				pt.Line(rx, ry+rh*0.52, rx+rw, ry+rh*0.52, strokeW, col)
			}
		}
	}
	// Active text selection highlight (PixPin warm amber tint + subtle crisp border).
	selFill := s.RGBA(255, 206, 86, 0.44)
	selRim := s.RGBA(234, 154, 24, 0.40)
	for _, nr := range selRects {
		rx := bounds.X + float32(nr.X)*w
		ry := bounds.Y + float32(nr.Y)*h
		rw := float32(nr.W) * w
		rh := float32(nr.H) * h
		padY := max(float32(1), rh*0.07)
		rad := min(float32(3.5), rh*0.18)
		box := ui.Rect{X: rx - 1, Y: ry - padY, W: rw + 2, H: rh + padY*2}
		pt.Fill(box, selFill, rad)
		pt.Border(box, selRim, 1, rad)
	}
}

// BakeTextMarks composites persistent document-style text marks (highlight,
// wavy underline, underline, strikethrough) onto a copy of src at native pixel resolution.
func BakeTextMarks(src *image.NRGBA, marks []TextMark) *image.NRGBA {
	if src == nil || len(marks) == 0 {
		return src
	}
	out := cloneNRGBA(src)
	w := float64(out.Rect.Dx())
	h := float64(out.Rect.Dy())
	for _, m := range marks {
		for _, nr := range m.Rects {
			rx := nr.X * w
			ry := nr.Y * h
			rw := nr.W * w
			rh := nr.H * h
			switch m.Kind {
			case MarkHighlight:
				padY := max(1, rh*0.08)
				blendFilledRect(out, rx-1, ry-padY, rw+2, rh+padY*2, m.Color)
			case MarkWavy:
				amp := min(5.0, max(2.0, rh*0.10))
				period := min(20.0, max(10.0, rh*0.42))
				thick := min(4.2, max(2.0, rh*0.09))
				bakeWavyLine(out, rx, rx+rw, ry+rh+amp*0.65, amp, period, thick, m.Color)
			case MarkUnderline:
				thick := min(4.5, max(2.0, rh*0.10))
				blendFilledRect(out, rx, ry+rh, rw, thick, m.Color)
			case MarkStrike:
				thick := min(4.0, max(2.0, rh*0.09))
				blendFilledRect(out, rx, ry+rh*0.52-thick/2, rw, thick, m.Color)
			}
		}
	}
	return out
}

func blendPixel(img *image.NRGBA, x, y int, c color.NRGBA, extraAlpha float64) {
	if x < 0 || y < 0 || x >= img.Rect.Dx() || y >= img.Rect.Dy() || extraAlpha <= 0 {
		return
	}
	sa := (float64(c.A) / 255.0) * min(1, extraAlpha)
	if sa <= 0 {
		return
	}
	off := img.PixOffset(x, y)
	dr := float64(img.Pix[off])
	dg := float64(img.Pix[off+1])
	db := float64(img.Pix[off+2])
	da := float64(img.Pix[off+3]) / 255.0
	outA := sa + da*(1-sa)
	if outA <= 0 {
		return
	}
	img.Pix[off] = uint8(min(255, math.Round((float64(c.R)*sa+dr*da*(1-sa))/outA)))
	img.Pix[off+1] = uint8(min(255, math.Round((float64(c.G)*sa+dg*da*(1-sa))/outA)))
	img.Pix[off+2] = uint8(min(255, math.Round((float64(c.B)*sa+db*da*(1-sa))/outA)))
	img.Pix[off+3] = uint8(min(255, math.Round(outA*255)))
}

func blendFilledRect(img *image.NRGBA, x, y, w, h float64, c color.NRGBA) {
	x0 := max(0, int(math.Floor(x)))
	y0 := max(0, int(math.Floor(y)))
	x1 := min(img.Rect.Dx(), int(math.Ceil(x+w)))
	y1 := min(img.Rect.Dy(), int(math.Ceil(y+h)))
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			blendPixel(img, px, py, c, 1)
		}
	}
}

func bakeWavyLine(img *image.NRGBA, x0, x1, cy, amp, period, thick float64, c color.NRGBA) {
	if x1 <= x0+1 {
		return
	}
	rad := thick / 2
	minX := max(0, int(math.Floor(x0-rad-1)))
	maxX := min(img.Rect.Dx()-1, int(math.Ceil(x1+rad+1)))
	minY := max(0, int(math.Floor(cy-amp-rad-1)))
	maxY := min(img.Rect.Dy()-1, int(math.Ceil(cy+amp+rad+1)))
	for px := minX; px <= maxX; px++ {
		fx := float64(px) + 0.5
		if fx < x0 || fx > x1 {
			continue
		}
		wy := cy + amp*math.Sin((fx-x0)*2*math.Pi/period)
		for py := minY; py <= maxY; py++ {
			dist := math.Abs((float64(py) + 0.5) - wy)
			if dist <= rad+0.8 {
				alpha := clamp01((rad + 0.8 - dist) / 1.1)
				blendPixel(img, px, py, c, alpha)
			}
		}
	}
}
