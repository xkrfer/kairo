package annotate

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// ExpandWatermarkText resolves {date} and {time} placeholders in watermark copy.
func ExpandWatermarkText(raw string, now time.Time) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	text = strings.ReplaceAll(text, "{date}", now.Format("2006-01-02"))
	text = strings.ReplaceAll(text, "{time}", now.Format("15:04"))
	return text
}

// renderWatermarkLayer renders an interactive KindWatermark annotation across
// the selection (tiled diagonally, bottom-right corner, or centered).
func renderWatermarkLayer(dst *image.NRGBA, a Annotation, now time.Time) {
	if dst == nil {
		return
	}
	text := ExpandWatermarkText(a.Text, now)
	if text == "" {
		return
	}
	size := a.FontSize()
	if size < 12 {
		size = 18
	}
	face, err := newTextFace(size)
	if err != nil {
		return
	}
	defer func() { _ = face.Close() }()

	c := a.Style.Color
	if c.R == 0 && c.G == 0 && c.B == 0 && c.A == 0 {
		c = color.NRGBA{R: 100, G: 116, B: 139, A: 255}
	}
	c.A = a.EffectiveWatermarkOpacity()

	lines := strings.Split(text, "\n")
	metrics := face.Metrics()
	ascent := metrics.Ascent.Ceil()
	lineH := int(math.Ceil(size * 1.3))
	maxW := 0
	for _, line := range lines {
		w := font.MeasureString(face, line).Ceil()
		if w > maxW {
			maxW = w
		}
	}
	if maxW <= 0 {
		return
	}
	stampW := maxW + 16
	stampH := len(lines)*lineH + 8
	stamp := image.NewNRGBA(image.Rect(0, 0, stampW, stampH))
	for i, line := range lines {
		if line == "" {
			continue
		}
		d := font.Drawer{
			Dst:  stamp,
			Src:  image.NewUniform(c),
			Face: face,
			Dot:  fixed.P(8, 4+i*lineH+ascent),
		}
		d.DrawString(line)
	}

	bounds := normalizeRect(a.Start, a.End)
	if bounds.W < 4 || bounds.H < 4 {
		bounds = Rect{X: 0, Y: 0, W: float64(dst.Rect.Dx()), H: float64(dst.Rect.Dy())}
	}

	switch a.WatermarkLayout {
	case WatermarkCorner:
		ox := int(math.Round(bounds.X + bounds.W - float64(stampW) - 16))
		oy := int(math.Round(bounds.Y + bounds.H - float64(stampH) - 12))
		blitImage(dst, stamp, ox, oy)
	case WatermarkCenter:
		ox := int(math.Round(bounds.X + (bounds.W-float64(stampW))/2))
		oy := int(math.Round(bounds.Y + (bounds.H-float64(stampH))/2))
		blitImage(dst, stamp, ox, oy)
	default: // WatermarkTile: diagonal -28deg tiled grid
		rotated := rotateImage(stamp, -28)
		stepX := max(rotated.Rect.Dx()+56, 120)
		stepY := max(rotated.Rect.Dy()+48, 96)
		x0 := int(math.Floor(bounds.X))
		y0 := int(math.Floor(bounds.Y))
		x1 := int(math.Ceil(bounds.X + bounds.W))
		y1 := int(math.Ceil(bounds.Y + bounds.H))
		row := 0
		for y := y0 - rotated.Rect.Dy()/2; y < y1; y += stepY {
			shift := 0
			if row%2 == 1 {
				shift = stepX / 2
			}
			for x := x0 - rotated.Rect.Dx()/2 + shift; x < x1; x += stepX {
				blitClipped(dst, rotated, x, y, image.Rect(x0, y0, x1, y1))
			}
			row++
		}
	}
}

func blitImage(dst, src *image.NRGBA, ox, oy int) {
	blitClipped(dst, src, ox, oy, dst.Rect)
}

func blitClipped(dst, src *image.NRGBA, ox, oy int, clip image.Rectangle) {
	clip = clip.Intersect(dst.Rect)
	w, h := src.Rect.Dx(), src.Rect.Dy()
	for sy := 0; sy < h; sy++ {
		dy := oy + sy
		if dy < clip.Min.Y || dy >= clip.Max.Y {
			continue
		}
		for sx := 0; sx < w; sx++ {
			dx := ox + sx
			if dx < clip.Min.X || dx >= clip.Max.X {
				continue
			}
			c := src.NRGBAAt(sx, sy)
			if c.A == 0 {
				continue
			}
			blendPixel(dst, dx, dy, c, 1)
		}
	}
}

func rotateImage(src *image.NRGBA, degrees float64) *image.NRGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	rad := degrees * math.Pi / 180
	sin, cos := math.Sin(rad), math.Cos(rad)
	newW := int(math.Ceil(math.Abs(float64(w)*cos) + math.Abs(float64(h)*sin)))
	newH := int(math.Ceil(math.Abs(float64(w)*sin) + math.Abs(float64(h)*cos)))
	if newW < 1 {
		newW = 1
	}
	if newH < 1 {
		newH = 1
	}
	out := image.NewNRGBA(image.Rect(0, 0, newW, newH))
	srcCx, srcCy := float64(w)/2, float64(h)/2
	dstCx, dstCy := float64(newW)/2, float64(newH)/2
	for y := 0; y < newH; y++ {
		for x := 0; x < newW; x++ {
			dx := float64(x) + 0.5 - dstCx
			dy := float64(y) + 0.5 - dstCy
			sx := dx*cos + dy*sin + srcCx
			sy := -dx*sin + dy*cos + srcCy
			if sx < 0 || sy < 0 || sx >= float64(w) || sy >= float64(h) {
				continue
			}
			out.SetNRGBA(x, y, sampleBilinear(src, sx, sy))
		}
	}
	return out
}
