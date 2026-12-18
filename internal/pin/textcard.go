package pin

import (
	"image"
	"image/color"
	"math"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/xkrfer/kairo/internal/annotate"
)

// RenderTextCard renders plain clipboard text onto a clear white card bitmap.
// width is the maximum physical pixel width; the returned image height adapts
// to wrapped lines. It never logs or persists the text.
func RenderTextCard(text string, width int) *image.NRGBA {
	cleaned := strings.ReplaceAll(text, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")
	cleaned = strings.TrimRight(cleaned, "\n")
	if strings.TrimSpace(cleaned) == "" {
		return nil
	}
	if width <= 0 {
		width = 720
	}
	if width < 240 {
		width = 240
	}
	const (
		fontSize   = 28.0
		padding    = 28
		lineHeight = 42
		minWidth   = 240
		maxLines   = 60
	)
	parsed := annotate.TextFont()
	if parsed == nil {
		return nil
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: fontSize, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil
	}
	defer func() { _ = face.Close() }()

	maxTextWidth := width - 2*padding
	measure := func(s string) float64 {
		total := 0.0
		for _, r := range s {
			if adv, ok := face.GlyphAdvance(r); ok {
				total += float64(adv) / 64
			}
		}
		return total
	}

	var lines []string
	for _, paragraph := range strings.Split(cleaned, "\n") {
		if paragraph == "" {
			lines = append(lines, "")
			continue
		}
		var current strings.Builder
		currentW := 0.0
		for _, r := range paragraph {
			adv := 0.0
			if a, ok := face.GlyphAdvance(r); ok {
				adv = float64(a) / 64
			}
			if current.Len() > 0 && currentW+adv > float64(maxTextWidth) {
				lines = append(lines, current.String())
				current.Reset()
				currentW = 0
			}
			current.WriteRune(r)
			currentW += adv
		}
		lines = append(lines, current.String())
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] = "…"
	}
	if len(lines) == 0 || (len(lines) == 1 && lines[0] == "") {
		return nil
	}

	// Narrow the card for short text but keep it at least minWidth wide.
	longest := 0.0
	for _, line := range lines {
		if w := measure(line); w > longest {
			longest = w
		}
	}
	cardW := int(math.Ceil(longest)) + 2*padding
	if cardW < minWidth {
		cardW = minWidth
	}
	if cardW > width {
		cardW = width
	}
	cardH := 2*padding + len(lines)*lineHeight
	img := image.NewNRGBA(image.Rect(0, 0, cardW, cardH))
	// Paint a clean white card with a subtle 1px border.
	bg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	border := color.NRGBA{R: 210, G: 214, B: 220, A: 255}
	for y := 0; y < cardH; y++ {
		for x := 0; x < cardW; x++ {
			c := bg
			if x == 0 || y == 0 || x == cardW-1 || y == cardH-1 {
				c = border
			}
			img.SetNRGBA(x, y, c)
		}
	}
	metrics := face.Metrics()
	ascent := float64(metrics.Ascent) / 64
	ink := color.NRGBA{R: 28, G: 31, B: 35, A: 255}
	for i, line := range lines {
		if line == "" {
			continue
		}
		d := font.Drawer{
			Dst:  img,
			Src:  image.NewUniform(ink),
			Face: face,
			Dot:  fixed.P(padding, padding+i*lineHeight+int(math.Round(ascent))),
		}
		d.DrawString(line)
	}
	return img
}
