package app

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/capture"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/layout"
	"github.com/xkrfer/kairo/internal/pin"
)

func colorCard(c color.NRGBA) *image.NRGBA {
	text := pin.RenderTextCard(capture.FormatHex(c)+"\n"+capture.FormatRGB(c)+"\n"+capture.HSL.Format(c)+"\n"+capture.HSV.Format(c), 600)
	if text == nil {
		return nil
	}
	out := image.NewNRGBA(image.Rect(0, 0, text.Rect.Dx()+144, text.Rect.Dy()))
	draw.Draw(out, image.Rect(0, 0, 144, out.Rect.Dy()), image.NewUniform(c), image.Point{}, draw.Src)
	draw.Draw(out, text.Rect.Add(image.Pt(144, 0)), text, text.Rect.Min, draw.Src)
	return out
}

func (c *Coordinator) dismissCard() {
	c.cardGen.Add(1)
	if w := c.cardWindow; w != nil {
		c.cardWindow = nil
		w.Close()
	}
}
func (c *Coordinator) dismissFeedback() {
	c.dismissCard()
	if w := c.recentWindow; w != nil {
		c.recentWindow = nil
		w.Close()
	}
}

// Re-render without the export stamp, then retain only the flattened image.
func (c *Coordinator) feedback(sel capture.Selection) func(string) {
	gen := c.cardGen.Add(1)
	sel.Watermark = nil
	return func(path string) {
		if gen != c.cardGen.Load() || c.ctx.Err() != nil {
			return
		}
		img := sel.Render()
		display := sel.DisplayID
		mygo.RunOnMain(func() {
			if c.ctx.Err() == nil && gen == c.cardGen.Load() && c.Config().Output.ShowCard {
				c.showCard(img, display, path)
			}
		})
	}
}

func (c *Coordinator) showCard(img *image.NRGBA, display uint32, path string) {
	if c.cardWindow != nil {
		c.cardWindow.Close()
	}
	tr := c.bundle.TNow
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	for _, screen := range mygo.Screen.Displays() {
		if uint32(screen.ID) == display {
			d = screen
			break
		}
	}
	b := d.WorkArea
	var w *mygo.Window
	var timer *time.Timer
	var rev int
	hover := func(inside bool) {
		rev++
		if timer != nil {
			timer.Stop()
		}
		if !inside {
			token := rev
			timer = time.AfterFunc(5*time.Second, func() {
				mygo.RunOnMain(func() {
					if c.cardWindow == w && token == rev {
						c.dismissCard()
					}
				})
			})
		}
	}
	w = mygo.NewWindow(mygo.WindowOptions{
		Title: "Kairo", Width: 372, Height: 148,
		Frameless: true, Transparent: true, Panel: true, Hidden: true, DisableResize: true,
		CornerRadius: 14, BackgroundColor: "#00000000",
		Position: &mygo.Point{X: b.X + b.Width - 390, Y: b.Y + b.Height - 166},
		Content: ui.View(func() {
			theme.Apply()
			tk := theme.TokensOf()
			surfaceBg := s.RGB(255, 255, 255)
			surfaceRim := s.RGBA(15, 23, 42, 0.10)
			thumbBg := s.Hex("#F1F5F9")
			pillBg := s.Hex("#F1F5F9")
			pillHover := s.Hex("#E2E8F0")
			if tk.Dark {
				surfaceBg = s.Hex("#1E222B")
				surfaceRim = s.RGBA(255, 255, 255, 0.12)
				thumbBg = s.Hex("#141820")
				pillBg = s.RGBA(255, 255, 255, 0.08)
				pillHover = s.RGBA(255, 255, 255, 0.14)
			}
			ui.Shortcut(0, ui.KeyEscape, c.dismissCard)
			ui.Column().Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(10),
				s.Background(surfaceBg), s.Radius(14),
				s.BorderWidth(1), s.BorderColor(surfaceRim),
			).OnHover(hover).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Box().Style(
						s.Width(116), s.Height(78), s.Radius(8), s.Overflow(s.Clip),
						s.Background(thumbBg), s.BorderWidth(1), s.BorderColor(surfaceRim), s.NoShrink(true),
					).Children(func() {
						ui.Image(ui.NewBitmap(thumbnail(img, 256))).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill)).DragDataFrom(func() transfer.Data { return c.dragImage(img) })
					})
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text(tr(i18n.TrayStatusImageCopied)).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(tk.Text), s.SingleLine(true))
						ui.Text(fmt.Sprintf("%d × %d px", img.Rect.Dx(), img.Rect.Dy())).Style(s.FontSize(11), s.TextColor(tk.TextSecondary), s.SingleLine(true))
					})
					ui.ButtonBase().Label(tr(i18n.ActionCancel)).Style(
						s.Width(24), s.Height(24), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
						s.TextColor(tk.TextSecondary), s.Cursor(s.CursorPointer), s.Hover(s.Background(pillBg), s.TextColor(tk.Text)),
					).OnClick(c.dismissCard).Children(func() {
						ui.Icon(lucide.X()).Style(s.FontSize(13))
					})
				})
				ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
					btn := func(key i18n.Key, fn func()) {
						ui.ButtonBase().Label(tr(key)).Style(
							s.Height(26), s.Padding(0, 10), s.Radius(7),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(pillBg), s.TextColor(tk.Text), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(pillHover)), s.Pressed(s.Scale(0.96)),
						).OnClick(func() { c.dismissCard(); fn() }).Children(func() {
							ui.Text(tr(key)).Style(s.FontSize(11.5), s.FontWeight(500), s.SingleLine(true))
						})
					}
					btn(i18n.EditImage, func() { c.editImage(img) })
					btn(i18n.ActionPin, func() { c.pinCentered(img) })
					btn(i18n.AddShelf, func() { c.addShelf(img) })
					if path != "" {
						btn(i18n.ShowInFinder, func() { go func() { _ = bridge.RevealInFinder(c.ctx, path) }() })
					}
				})
			})
		}),
	})
	c.cardWindow = w
	w.OnClosed(func() {
		if timer != nil {
			timer.Stop()
		}
		if c.cardWindow == w {
			c.cardWindow = nil
		}
	})
	w.ShowInactive()
	hover(false)
}

func thumbnail(img *image.NRGBA, limit int) *image.NRGBA {
	factor := max(1, float64(max(img.Rect.Dx(), img.Rect.Dy()))/float64(limit))
	return capture.ResizeImage(img, max(1, int(float64(img.Rect.Dx())/factor)), max(1, int(float64(img.Rect.Dy())/factor)))
}

// History is opt-in to view. Never present full displays alongside explicit shelf items.
func (c *Coordinator) ShowRecent() {
	if c.recentWindow != nil {
		c.recentWindow.Close()
	}
	tr := c.bundle.TNow
	var w *mygo.Window
	rev := ui.NewSignal(0)
	w = mygo.NewWindow(mygo.WindowOptions{Title: tr(i18n.RecentImages), Width: 620, Height: 430, Hidden: true, Content: ui.View(func() {
		theme.Apply()
		tk := theme.TokensOf()
		ui.Shortcut(0, ui.KeyEscape, func() { w.Close() })
		layout.Configure(ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tk.BgContainer), s.Padding(12)), tk).Children(func() {
			ui.DynamicOn(rev.Get, func(_ int) {
				entries := c.history.Entries()
				slices.Reverse(entries)
				ui.Text(fmt.Sprintf("%s · %d", tr(i18n.RecentImages), len(entries))).Style(s.TextColor(tk.TextSecondary))
				for _, entry := range entries {
					small, err := capture.CropPhysical(entry.Frame, entry.Rect)
					if err != nil {
						continue
					}
					thumb := thumbnail(small, 168)
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(12, 4), s.Wrap(true)).Children(func() {
						ui.Image(ui.NewBitmap(thumb)).Fit(ui.Contain).Style(s.Width(100), s.Height(68))
						ui.Text(fmt.Sprintf("%d × %d", entry.Rect.Width, entry.Rect.Height)).Style(s.Grow(1), s.TextColor(tk.Text))
						for _, key := range []i18n.Key{i18n.EditImage, i18n.ActionPin, i18n.ActionCopy, i18n.RemoveTile} {
							action.Button(tr(key), action.ButtonProps{Size: theme.Small}).OnClick(func() {
								if key == i18n.RemoveTile {
									c.history.Forget(entry.Frame)
									rev.Set(rev.Peek() + 1)
									return
								}
								if !slices.Contains(c.history.Entries(), entry) {
									rev.Set(rev.Peek() + 1)
									return
								}
								img, err := capture.CropPhysical(entry.Frame, entry.Rect)
								if err != nil {
									return
								}
								w.Close()
								switch key {
								case i18n.EditImage:
									c.history.Forget(entry.Frame)
									c.editImage(img)
								case i18n.ActionPin:
									c.pinCentered(img)
								case i18n.ActionCopy:
									c.handleSelection(capture.Selection{Image: img}, actionCopy)
								}
							})
						}
					})
				}
			})
		})
	})})
	c.recentWindow = w
	w.OnClosed(func() {
		if c.recentWindow == w {
			c.recentWindow = nil
		}
	})
	w.Show()
	w.Focus()
}
