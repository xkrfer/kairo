package capture

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
)

// BackdropPreset defines one curated Beautiful Background gradient or solid style.
type BackdropPreset struct {
	ID       string
	Name     string
	Gradient bool
	Start    color.NRGBA
	End      color.NRGBA
}

// BackdropPresets are curated Apple-inspired screenshot background templates.
var BackdropPresets = []BackdropPreset{
	{ID: "none", Name: "无背景"},
	{ID: "ocean", Name: "海湾蓝", Gradient: true, Start: color.NRGBA{R: 56, G: 130, B: 246, A: 255}, End: color.NRGBA{R: 139, G: 92, B: 246, A: 255}},
	{ID: "sunset", Name: "晚霞橙", Gradient: true, Start: color.NRGBA{R: 255, G: 122, B: 89, A: 255}, End: color.NRGBA{R: 236, G: 72, B: 153, A: 255}},
	{ID: "aurora", Name: "极光绿", Gradient: true, Start: color.NRGBA{R: 16, G: 185, B: 129, A: 255}, End: color.NRGBA{R: 14, G: 165, B: 233, A: 255}},
	{ID: "lavender", Name: "薰衣草", Gradient: true, Start: color.NRGBA{R: 168, G: 85, B: 247, A: 255}, End: color.NRGBA{R: 99, G: 102, B: 241, A: 255}},
	{ID: "graphite", Name: "深空灰", Gradient: true, Start: color.NRGBA{R: 48, G: 48, B: 54, A: 255}, End: color.NRGBA{R: 22, G: 22, B: 26, A: 255}},
	{ID: "frost", Name: "浅雾白", Gradient: true, Start: color.NRGBA{R: 244, G: 245, B: 248, A: 255}, End: color.NRGBA{R: 226, G: 230, B: 238, A: 255}},
	{ID: "purewhite", Name: "纯白", Gradient: false, Start: color.NRGBA{R: 255, G: 255, B: 255, A: 255}, End: color.NRGBA{R: 255, G: 255, B: 255, A: 255}},
}

// BackdropOptions configures Beautiful Backgrounds rendering.
type BackdropOptions struct {
	Enabled       bool
	PresetID      string
	Gradient      bool
	StartColor    color.NRGBA
	EndColor      color.NRGBA
	Padding       int         // physical pixels around the screenshot
	CornerRadius  int         // physical pixel corner radius for the screenshot
	ShadowRadius  int         // physical pixel shadow blur radius (0 = no shadow)
	ShadowOffsetX int         // physical pixel horizontal shadow offset
	ShadowOffsetY int         // physical pixel vertical shadow offset
	ShadowColor   color.NRGBA // shadow RGB color (alpha controls peak opacity, default 0.34)
	HasExplicit   bool        // true when padding/radius/shadow fields are explicitly set (allowing 0)
}

// ParseHexColor parses "#RRGGBB" or "RRGGBB" into an opaque color.NRGBA.
func ParseHexColor(raw string) (color.NRGBA, bool) {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return color.NRGBA{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.NRGBA{}, false
	}
	return color.NRGBA{
		R: uint8((v >> 16) & 0xFF),
		G: uint8((v >> 8) & 0xFF),
		B: uint8(v & 0xFF),
		A: 255,
	}, true
}

// ApplyBackdrop composites img onto a custom solid or gradient background with
// configurable padding, rounded corners, and customizable shadow color/blur/offset.
func ApplyBackdrop(img *image.NRGBA, opts BackdropOptions) *image.NRGBA {
	if img == nil || img.Rect.Empty() {
		return img
	}

	var startCol, endCol color.NRGBA
	useGradient := opts.Gradient

	if opts.Enabled {
		startCol = opts.StartColor
		endCol = opts.EndColor
		if startCol.A == 0 {
			startCol = color.NRGBA{R: 56, G: 130, B: 246, A: 255}
		}
		if !useGradient || endCol.A == 0 {
			endCol = startCol
		}
	} else {
		preset, ok := findBackdropPreset(opts.PresetID)
		if !ok || preset.ID == "none" {
			return img
		}
		startCol = preset.Start
		endCol = preset.End
		useGradient = preset.Gradient
	}

	srcW := img.Rect.Dx()
	srcH := img.Rect.Dy()

	pad := opts.Padding
	radius := opts.CornerRadius
	shadowR := opts.ShadowRadius
	shadowOX := float64(opts.ShadowOffsetX)
	shadowOY := float64(opts.ShadowOffsetY)

	if !opts.HasExplicit {
		if pad <= 0 {
			pad = maxInt(28, minInt(srcW, srcH)/10)
			if pad > 120 {
				pad = 120
			}
		}
		if radius <= 0 {
			radius = maxInt(14, pad/3)
			if radius > 32 {
				radius = 32
			}
		}
		if shadowR <= 0 {
			shadowR = maxInt(18, pad/2)
			if shadowR > 48 {
				shadowR = 48
			}
		}
		if shadowOY == 0 {
			shadowOY = float64(shadowR) * 0.28
		}
	}
	if pad < 0 {
		pad = 0
	}
	if radius < 0 {
		radius = 0
	}
	if shadowR < 0 {
		shadowR = 0
	}

	shadowCol := opts.ShadowColor
	peakAlpha := 0.34
	if shadowCol.A > 0 {
		peakAlpha = float64(shadowCol.A) / 255.0
	}

	outW := srcW + pad*2
	outH := srcH + pad*2
	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))

	// 1. Render solid or smooth diagonal gradient background.
	denom := float64(outW + outH - 2)
	if denom < 1 {
		denom = 1
	}
	for y := 0; y < outH; y++ {
		for x := 0; x < outW; x++ {
			off := y*out.Stride + x*4
			if !useGradient {
				out.Pix[off] = startCol.R
				out.Pix[off+1] = startCol.G
				out.Pix[off+2] = startCol.B
				out.Pix[off+3] = 255
				continue
			}
			t := float64(x+y) / denom
			r := float64(startCol.R)*(1-t) + float64(endCol.R)*t
			g := float64(startCol.G)*(1-t) + float64(endCol.G)*t
			b := float64(startCol.B)*(1-t) + float64(endCol.B)*t
			out.Pix[off] = clampByte(r)
			out.Pix[off+1] = clampByte(g)
			out.Pix[off+2] = clampByte(b)
			out.Pix[off+3] = 255
		}
	}

	// 2. Render customizable drop shadow (color, blur radius, X/Y offset).
	cardX0, cardY0 := float64(pad), float64(pad)
	cardX1, cardY1 := float64(pad+srcW), float64(pad+srcH)
	radF := float64(radius)
	if shadowR > 0 && peakAlpha > 0 {
		srF := float64(shadowR)
		for y := 0; y < outH; y++ {
			for x := 0; x < outW; x++ {
				d := roundedRectSDF(float64(x)+0.5-shadowOX, float64(y)+0.5-shadowOY, cardX0, cardY0, cardX1, cardY1, radF)
				if d <= 0 || d >= srF {
					continue
				}
				u := d / srF
				alpha := peakAlpha * math.Exp(-3.2*u*u)
				blendOver(out, x, y, shadowCol.R, shadowCol.G, shadowCol.B, alpha)
			}
		}
	}

	// 3. Composite the rounded-corner screenshot on top with anti-aliased edge.
	for y := 0; y < srcH; y++ {
		dy := pad + y
		for x := 0; x < srcW; x++ {
			dx := pad + x
			d := roundedRectSDF(float64(dx)+0.5, float64(dy)+0.5, cardX0, cardY0, cardX1, cardY1, radF)
			if d >= 0.5 {
				continue
			}
			cov := 1.0
			if d > -0.5 {
				cov = 0.5 - d
			}
			srcOff := y*img.Stride + x*4
			sa := (float64(img.Pix[srcOff+3]) / 255.0) * cov
			if sa <= 0 {
				continue
			}
			blendOver(out, dx, dy, img.Pix[srcOff], img.Pix[srcOff+1], img.Pix[srcOff+2], sa)
		}
	}

	return out
}

func findBackdropPreset(id string) (BackdropPreset, bool) {
	for _, p := range BackdropPresets {
		if p.ID == id {
			return p, true
		}
	}
	return BackdropPreset{}, false
}

// RoundImage clips only the corners of a flattened image in place. For a
// tile already composited over an opaque fill, blend the edges back to it.
func RoundImage(img *image.NRGBA, radius int, fill color.NRGBA) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	radius = min(radius, w/2, h/2)
	for y := 0; y < radius; y++ {
		for x := 0; x < radius; x++ {
			d := roundedRectSDF(float64(x)+.5, float64(y)+.5, 0, 0, float64(w), float64(h), float64(radius))
			if d <= -.5 {
				continue
			}
			for _, u := range []int{x, w - 1 - x} {
				for _, v := range []int{y, h - 1 - y} {
					i := img.PixOffset(img.Rect.Min.X+u, img.Rect.Min.Y+v)
					if fill.A == 255 {
						weight := max(0, .5-d)
						for k, bg := range [...]uint8{fill.R, fill.G, fill.B} {
							img.Pix[i+k] = uint8(math.Round(float64(img.Pix[i+k])*weight + float64(bg)*(1-weight)))
						}
						continue
					}
					a := uint8(math.Round(float64(img.Pix[i+3]) * max(0, .5-d)))
					if a == 0 {
						clear(img.Pix[i : i+4])
					} else {
						img.Pix[i+3] = a
					}
				}
			}
		}
	}
}

// roundedRectSDF returns signed distance from (px, py) to the rounded box
// [x0..x1] x [y0..y1] with corner radius r. Negative inside, positive outside.
func roundedRectSDF(px, py, x0, y0, x1, y1, r float64) float64 {
	cx := (x0 + x1) / 2
	cy := (y0 + y1) / 2
	hw := (x1-x0)/2 - r
	hh := (y1-y0)/2 - r
	if hw < 0 {
		hw = 0
	}
	if hh < 0 {
		hh = 0
	}
	qx := math.Abs(px-cx) - hw
	qy := math.Abs(py-cy) - hh
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	inside := math.Min(math.Max(qx, qy), 0)
	return outside + inside - r
}

func blendOver(dst *image.NRGBA, x, y int, sr, sg, sb uint8, sa float64) {
	if sa <= 0 {
		return
	}
	if sa > 1 {
		sa = 1
	}
	off := y*dst.Stride + x*4
	inv := 1 - sa
	dst.Pix[off] = clampByte(float64(sr)*sa + float64(dst.Pix[off])*inv)
	dst.Pix[off+1] = clampByte(float64(sg)*sa + float64(dst.Pix[off+1])*inv)
	dst.Pix[off+2] = clampByte(float64(sb)*sa + float64(dst.Pix[off+2])*inv)
	dst.Pix[off+3] = 255
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
