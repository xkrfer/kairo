package capture

import (
	"image/color"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// Keep the hue independent of RGB so moving the hue slider while on white
// or black still determines the next saturated color.
type pickerHSV struct{ h, s, v float64 }

func (a pickerHSV) rgb() color.NRGBA {
	channel := func(offset float64) uint8 {
		k := math.Mod(offset+6*a.h, 6)
		return uint8(math.Round(255 * a.v * (1 - a.s*max(0, min(k, 4-k, 1)))))
	}
	return color.NRGBA{R: channel(5), G: channel(3), B: channel(1), A: 255}
}

type annotationColorPicker struct {
	color    *ui.Signal[color.NRGBA]
	open     *ui.Signal[bool]
	sampling *ui.Signal[bool]
	hsv      *ui.Signal[pickerHSV]
	hex      *ui.Signal[string]
	original color.NRGBA
	anchor   ui.Rect
}

func newAnnotationColorPicker() *annotationColorPicker {
	return &annotationColorPicker{
		color:    ui.NewSignal(color.NRGBA{R: 239, G: 68, B: 68, A: 255}),
		open:     ui.NewSignal(false),
		sampling: ui.NewSignal(false),
		hsv:      ui.NewSignal(pickerHSV{}),
		hex:      ui.NewSignal(""),
	}
}

func (p *annotationColorPicker) setRGB(c color.NRGBA) {
	c.A = 255
	h, chroma, v := colorComponents(c)
	if chroma == 0 {
		h = p.hsv.Peek().h
	}
	a := pickerHSV{h: h, v: v}
	if v > 0 {
		a.s = chroma / v
	}
	p.hsv.Set(a)
	p.color.Set(c)
}

func (p *annotationColorPicker) choose(c color.NRGBA) {
	p.setRGB(c)
	p.hex.Set(FormatHex(c))
}

func (p *annotationColorPicker) withAlpha(alpha uint8) color.NRGBA {
	c := p.color.Peek()
	c.A = alpha
	return c
}

func pickerColor(c color.NRGBA) s.Color { return s.RGB(c.R, c.G, c.B) }

func (st *pixpinSubBarState) colorButton(pt pixpinTheme) {
	p := st.picker
	button := ui.ButtonBase().Label(st.tr("选择颜色", "Choose color")).Style(
		s.Width(44), s.Height(24), s.Radius(6), s.Gap(6), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Background(func() s.Color {
			if p.open.Get() {
				return pt.PillActiveBg
			}
			return pt.PillBg
		}), s.Hover(s.Background(pt.PressedBg)),
	)
	button.OnClick(func() {
		p.anchor = button.Bounds()
		p.original = p.color.Peek()
		p.choose(p.original)
		p.open.Set(true)
	}).Children(func() {
		ui.Box().Style(s.Width(15), s.Height(15), s.Radius(7.5), s.BorderWidth(1), s.BorderColor(pt.Rim),
			s.Background(func() s.Color { return pickerColor(p.color.Get()) }))
		ui.Show(p.open, func() {
			ui.Icon(lucide.ChevronUp()).Style(s.FontSize(11), s.TextColor(pt.ActiveBlueFg))
		}, func() {
			ui.Icon(lucide.ChevronDown()).Style(s.FontSize(11), s.TextColor(pt.TextSecondary))
		})
	})
}

func colorPanelBounds(bar, anchor ui.Rect, w, h float32, hasRecent bool) ui.Rect {
	const gap, edge = 7, 4
	r := ui.Rect{W: 188, H: 156}
	if hasRecent {
		r.H += 28
	}
	r.X = max(edge, min(anchor.X+anchor.W+11-r.W, w-edge-r.W))
	r.Y = bar.Y + bar.H + gap
	if r.Y+r.H+edge > h && bar.Y > h-bar.Y-bar.H {
		r.Y = bar.Y - gap - r.H
	}
	r.Y = max(edge, min(r.Y, h-edge-r.H))
	return r
}

// A modal layer consumes outside clicks and keeps editing keys out of the
// screenshot canvas. Only a confirmed change reaches the undo stack.
func (st *pixpinSubBarState) showColorPicker(bar ui.Rect, w, h float32, history *History,
	onApply func(), onMove func(float32, float32), sample func(ui.Point) (color.NRGBA, bool)) {
	p := st.picker
	recent := history.recentColors()
	bounds := colorPanelBounds(bar, p.anchor, w, h, len(recent) > 0)
	apply := func() {
		c, ok := ParseHexColor(p.hex.Peek())
		if !ok {
			return
		}
		p.color.Set(c)
		if c != p.original {
			history.rememberColor(c)
			onApply()
		}
		p.open.Set(false)
	}
	cancel := func() {
		if p.sampling.Peek() {
			p.sampling.Set(false)
			return
		}
		p.color.Set(p.original)
		p.open.Set(false)
	}
	ui.Overlay(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Modal().Children(func() {
			ui.Shortcut(0, ui.KeyEscape, cancel)
			ui.Shortcut(0, ui.KeyEnter, func() {
				if !p.sampling.Peek() {
					apply()
				}
			})
			ui.Box().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Cursor(func() s.CursorShape {
				if p.sampling.Get() {
					return s.CursorCrosshair
				}
				return s.CursorDefault
			})).OnPointerMove(func(x, y float32) {
				if p.sampling.Peek() {
					onMove(x, y)
				}
			}).OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind != ui.PointerPress {
					return
				}
				if ev.Button != 0 {
					cancel()
				} else if p.sampling.Peek() {
					if c, ok := sample(ev.Window); ok {
						p.choose(c)
						p.sampling.Set(false)
					}
				} else {
					// An unfinished HEX edit must not trap the user in the panel.
					if _, ok := ParseHexColor(p.hex.Peek()); !ok {
						p.hex.Set(FormatHex(p.color.Peek()))
					}
					apply()
				}
			})
			ui.Show(func() bool { return !p.sampling.Get() }, func() {
				st.colorPanel(bounds, recent, apply, cancel)
			})
		})
	})
}

func (st *pixpinSubBarState) colorPanel(r ui.Rect, recent []color.NRGBA, apply, cancel func()) {
	pt := pixpinPalette(theme.TokensOf().Dark)
	p := st.picker
	ui.Column().Style(s.Position(s.Absolute), s.Left(r.X), s.Top(r.Y), s.Width(r.W), s.Height(r.H),
		s.Background(pt.Surface), s.Radius(10), s.BorderColor(pt.Rim), s.BorderWidth(1), pt.Shadow,
		s.Padding(10), s.Gap(10), s.Cursor(s.CursorDefault),
	).OnPointer(func(ui.PointerEvent) {}).Children(func() {
		p.track(st.tr("饱和度与亮度", "Saturation and brightness"), false)
		p.track(st.tr("色相", "Hue"), true)
		ui.Row().Style(s.Height(24), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Height(24), s.Grow(1), s.Padding(0, 6), s.Gap(6), s.Align(s.Center),
				s.Radius(6), s.Background(pt.PillBg), s.BorderWidth(1), s.BorderColor(func() s.Color {
					if _, ok := ParseHexColor(p.hex.Get()); !ok {
						return pt.DangerFg
					}
					return s.Transparent
				})).Children(func() {
				ui.Box().Style(s.Width(13), s.Height(13), s.Radius(4), s.BorderWidth(1), s.BorderColor(pt.Rim),
					s.Background(func() s.Color { return pickerColor(p.color.Get()) }))
				ui.Text("HEX").Style(s.FontSize(9), s.FontWeight(600), s.TextColor(pt.TextSecondary))
				field := ui.TextInput(p.hex).OnChange(func() {
					if c, ok := ParseHexColor(p.hex.Peek()); ok {
						p.setRGB(c)
					}
				}).OnSubmit(apply).OnTextKey(func(ev ui.TextKey) bool {
					if ev.Key == ui.KeyEscape {
						cancel()
						return true
					}
					return false
				})
				field.Label(st.tr("十六进制颜色", "Hex color")).Style(s.Width(72), s.Height(22), s.FontSize(11),
					s.TextColor(pt.Text), s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0))
			})
			ui.ButtonBase().Label(st.tr("从截图吸色", "Pick from screenshot")).Style(s.Width(25), s.Height(24),
				s.Radius(6), s.Background(pt.PillBg), s.Hover(s.Background(pt.PressedBg)), s.Cursor(s.CursorPointer),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).OnClick(func() {
				p.sampling.Set(true)
			}).Children(func() {
				ui.Icon(lucide.Pipette()).Style(s.FontSize(15), s.TextColor(pt.Text))
			})
		})
		if len(recent) > 0 {
			row := ui.Row().Style(s.Height(18), s.Align(s.Center), s.Gap(7))
			if len(recent) == 5 {
				row.Style(s.Justify(s.SpaceBetween))
			}
			row.Children(func() {
				ui.Text(st.tr("最近", "Recent")).Style(s.FontSize(10), s.TextColor(pt.TextSecondary))
				for _, c := range recent {
					ui.ButtonBase().Label(FormatHex(c)).Style(s.Width(18), s.Height(18), s.Radius(9),
						s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.BorderWidth(1),
						s.BorderColor(func() s.Color {
							if p.color.Get() == c {
								return pt.SelectionBlue
							}
							return s.Transparent
						}), s.Hover(s.Background(pt.PressedBg))).OnClick(func() { p.choose(c) }).Children(func() {
						ui.Box().Style(s.Width(14), s.Height(14), s.Radius(7), s.Background(pickerColor(c)), s.BorderWidth(1), s.BorderColor(pt.Rim))
					})
				}
			})
		}
	})
}

func (p *annotationColorPicker) track(label string, hue bool) {
	height := float32(80)
	if hue {
		height = 10
	}
	track := ui.Box().Label(label).Style(s.Width(s.Fill), s.Height(height), s.Cursor(s.CursorCrosshair))
	track.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 || (ev.Kind != ui.PointerPress && ev.Kind != ui.PointerMove) {
			return
		}
		r := track.Bounds()
		x := float64(max(0, min(1, ev.X/r.W)))
		a := p.hsv.Peek()
		if hue {
			a.h = x
		} else {
			a.s, a.v = x, 1-float64(max(0, min(1, ev.Y/r.H)))
		}
		p.hsv.Set(a)
		c := a.rgb()
		p.color.Set(c)
		p.hex.Set(FormatHex(c))
	}).Draw(func(painter *ui.Painter, r ui.Rect) {
		a := p.hsv.Peek()
		pure := pickerColor(pickerHSV{a.h, 1, 1}.rgb())
		x, y, radius, fill := float32(a.s), float32(1-a.v), float32(5.5), pickerColor(a.rgb())
		if hue {
			var stops [7]ui.GradientStop
			for i := range stops {
				stops[i] = ui.GradientStop{At: float32(i) / 6, Color: pickerColor(pickerHSV{float64(i) / 6, 1, 1}.rgb())}
			}
			painter.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: stops[:]}, 5)
			x, y, radius, fill = float32(a.h), .5, 7, pure
		} else {
			painter.FillGradient(r, ui.LinearGradient{Angle: 90, From: s.RGB(255, 255, 255), To: pure}, 6)
			painter.FillGradient(r, ui.LinearGradient{Angle: 180, From: s.Transparent, To: s.RGB(0, 0, 0)}, 6)
		}
		knob := ui.Rect{X: r.X + x*r.W - radius, Y: r.Y + y*r.H - radius, W: radius * 2, H: radius * 2}
		painter.Fill(knob, fill, radius)
		painter.Border(knob, s.RGB(255, 255, 255), 2, radius)
		painter.Border(knob, s.RGBA(0, 0, 0, .25), .5, radius)
	})
	ui.Effect(func() { p.hsv.Get(); track.Repaint() })
}
