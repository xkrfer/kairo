package annotate

import (
	"image"
	"image/color"
	"image/draw"
	"strings"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// Watermark returns a small, independent bitmap shared by preview and
// export. It never samples the source, including pixels beneath a mask.
func Watermark(pattern string, now time.Time) *image.NRGBA {
	text := strings.Join(strings.Fields(pattern), " ")
	if text == "" {
		return nil
	}
	runes := []rune(strings.ReplaceAll(text, "{date}", now.Format("2006-01-02")))
	text = string(runes[:min(len(runes), 128)])
	face, err := newTextFace(20)
	if err != nil {
		return nil
	}
	defer func() { _ = face.Close() }()
	m := face.Metrics()
	stamp := image.NewNRGBA(image.Rect(0, 0, font.MeasureString(face, text).Ceil()+20, (m.Ascent+m.Descent).Ceil()+10))
	draw.Draw(stamp, stamp.Rect, image.NewUniform(color.NRGBA{A: 165}), image.Point{}, draw.Src)
	d := font.Drawer{Dst: stamp, Src: image.White, Face: face, Dot: fixed.P(10, 5+m.Ascent.Ceil())}
	d.DrawString(text)
	return stamp
}
