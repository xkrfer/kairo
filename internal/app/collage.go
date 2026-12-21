package app

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/capture"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/layout"
	"github.com/xkrfer/kairo/internal/pin"
	"github.com/xkrfer/kairo/internal/spacing"
	xdraw "golang.org/x/image/draw"
)

type collagePlan struct {
	bounds image.Rectangle
	tiles  []image.Rectangle
	fill   color.NRGBA
	radius int
}

type collageLayout struct {
	columns, gap, align, padding, radius, percent int
	fill                                          color.NRGBA
}

// Scale the common edges before allocation. A reduced export need never
// allocate a full-resolution intermediate, even with large margins.
func (layout collageLayout) plan(items []*image.NRGBA, budget int) collagePlan {
	columns, gap, align := layout.columns, layout.gap, layout.align
	if layout.padding < 0 || layout.padding > 100 || layout.radius < 0 || layout.radius > 100 || layout.percent < 25 || layout.percent > 200 {
		return collagePlan{}
	}
	if len(items) < 2 || len(items) > 10 || columns < 1 || columns > len(items) || gap < 0 || gap > 256 || align < 0 || align > 2 {
		return collagePlan{}
	}
	widths := make([]int, columns)
	heights := make([]int, (len(items)+columns-1)/columns)
	for i, im := range items {
		if im == nil || im.Rect.Empty() || max(im.Rect.Dx(), im.Rect.Dy()) > capture.DefaultStitchMaxHeight {
			return collagePlan{}
		}
		x, y := i%columns, i/columns
		widths[x] = max(widths[x], im.Rect.Dx())
		heights[y] = max(heights[y], im.Rect.Dy())
	}
	span := func(v []int) int {
		size := (len(v) - 1) * gap
		for _, n := range v {
			size += n
		}
		return size
	}
	scaled := func(v int) int { return (v*layout.percent + 50) / 100 }
	w, h := scaled(span(widths)+2*layout.padding), scaled(span(heights)+2*layout.padding)
	if w == 0 || h == 0 {
		return collagePlan{}
	}
	if max(w, h) > capture.DefaultStitchMaxHeight || w > budget/4/h {
		return collagePlan{}
	}
	plan := collagePlan{bounds: image.Rect(0, 0, w, h), fill: layout.fill, radius: scaled(layout.radius)}
	x, y := layout.padding, layout.padding
	for i, im := range items {
		col, row := i%columns, i/columns
		at := image.Pt(x+(widths[col]-im.Rect.Dx())*align/2, y+(heights[row]-im.Rect.Dy())*align/2)
		edge := at.Add(im.Rect.Size())
		tile := image.Rect(scaled(at.X), scaled(at.Y), scaled(edge.X), scaled(edge.Y))
		if tile.Empty() {
			return collagePlan{}
		}
		plan.tiles = append(plan.tiles, tile)
		x += widths[col] + gap
		if col == columns-1 {
			x = layout.padding
			y += heights[row] + gap
		}
	}
	return plan
}

func (p collagePlan) render(items []*image.NRGBA, limit int) *image.NRGBA {
	if p.bounds.Empty() || len(p.tiles) != len(items) {
		return nil
	}
	scale := max(1, float64(max(p.bounds.Dx(), p.bounds.Dy()))/float64(max(1, limit)))
	at := func(v image.Point) image.Point {
		return image.Pt(int(math.Round(float64(v.X)/scale)), int(math.Round(float64(v.Y)/scale)))
	}
	size := at(p.bounds.Max)
	out := image.NewNRGBA(image.Rect(0, 0, max(1, size.X), max(1, size.Y)))
	if p.fill.A != 0 {
		draw.Draw(out, out.Rect, image.NewUniform(p.fill), image.Point{}, draw.Src)
	}
	for i, im := range items {
		edge := p.tiles[i]
		r := image.Rectangle{Min: at(edge.Min), Max: at(edge.Max)}
		if r.Empty() {
			continue
		}
		if r.Size() == im.Rect.Size() {
			op := draw.Src
			if p.fill.A != 0 {
				op = draw.Over
			}
			draw.Draw(out, r, im, im.Rect.Min, op)
		} else {
			xdraw.ApproxBiLinear.Scale(out, r, im, im.Rect, draw.Over, nil)
		}
		if p.radius > 0 {
			capture.RoundImage(out.SubImage(r).(*image.NRGBA), int(math.Round(float64(p.radius)/scale)), p.fill)
		}
	}
	return out
}

func (c *Coordinator) collage(items []*image.NRGBA) {
	var w *mygo.Window
	w = mygo.NewWindow(mygo.WindowOptions{Title: c.bundle.TNow(i18n.Arrange), Width: 880, Height: 640, Hidden: true, Content: ui.View(c.collageView(items, func() { w.Close() }))})
	w.Show()
	w.Focus()
}

func (c *Coordinator) collageView(input []*image.NRGBA, closeWindow func()) func() {
	items, originals := slices.Clone(input), slices.Clone(input)
	selected, editing := 0, false
	tr := c.bundle.TNow
	columns := int(math.Ceil(math.Sqrt(float64(len(items)))))
	gap, align, fill := 12, 1, 0
	padding, radius, percent := 0, 0, 100
	colors := []color.NRGBA{{}, {R: 255, G: 255, B: 255, A: 255}, {R: 22, G: 24, B: 29, A: 255}}
	rev := ui.NewSignal(0)
	change := func() { rev.Set(rev.Peek() + 1) }
	plan := func() collagePlan {
		layout := collageLayout{columns: columns, gap: gap, align: align, padding: padding, radius: radius, percent: percent, fill: colors[fill]}
		return layout.plan(items, c.Config().Capture.HistoryMiB<<20)
	}
	move := func(from, to int) {
		if to < 0 || to >= len(items) {
			return
		}
		items[from], items[to] = items[to], items[from]
		originals[from], originals[to] = originals[to], originals[from]
		selected = to
	}
	return func() {
		theme.Apply()
		tk := theme.TokensOf()
		ui.DynamicOn(rev.Get, func(_ int) {
			if editing {
				back := func() { editing = false; change() }
				capture.TileEditor(c.ctx, items[selected], c.bundle, back, func(sel capture.Selection) { items[selected] = sel.Render(); back() })
				return
			}
			ui.Shortcut(0, ui.KeyEscape, closeWindow)
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tk.BgContainer), s.Padding(spacing.Panel), s.Gap(spacing.Panel)).Children(func() {
				p := plan()
				btn := func(label string, fn func()) {
					action.Button(label, action.ButtonProps{Size: theme.Small}).OnClick(func() { fn(); change() })
				}
				ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
					btn(tr(i18n.JoinDown), func() { columns = 1 })
					btn(tr(i18n.JoinAcross), func() { columns = len(items) })
					btn(fmt.Sprintf("%s · %d", tr(i18n.JoinGrid), columns), func() { columns = columns%len(items) + 1 })
					btn(fmt.Sprintf("%s · %d", tr(i18n.Gap), gap), func() { gap = (gap + 4) % 36 })
					btn(tr(i18n.AlignImage)+[]string{" ◧", " ◫", " ◨"}[align], func() { align = (align + 1) % 3 })
					btn(tr(i18n.CanvasColor)+[]string{" ◌", " ○", " ●"}[fill], func() { fill = (fill + 1) % 3 })
					btn(fmt.Sprintf("%s · %d", tr(i18n.SettingsTemplatePadding), padding), func() { padding = (padding + 8) % 72 })
					btn(fmt.Sprintf("%s · %d", tr(i18n.SettingsTemplateRadius), radius), func() { radius = (radius + 4) % 36 })
					btn(fmt.Sprintf("%s · %d%%", tr(i18n.CollageScale), percent), func() { percent = percent%200 + 25 })
				})
				ui.Row().Style(s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ui.Text(fmt.Sprintf("#%d", selected+1)).Style(s.TextColor(tk.TextSecondary))
					btn(tr(i18n.EditImage), func() { editing = true })
					btn(tr(i18n.PinRotateCW), func() { items[selected] = pin.Rotate90CW(items[selected]) })
					btn(tr(i18n.PinFlipH), func() { items[selected] = pin.FlipHorizontal(items[selected]) })
					btn(tr(i18n.PinFlipV), func() { items[selected] = pin.FlipVertical(items[selected]) })
					btn(tr(i18n.RestoreTile), func() { items[selected] = originals[selected] })
					action.Button(tr(i18n.RemoveTile), action.ButtonProps{Size: theme.Small}).Disabled(func() bool { return len(items) <= 2 }).OnClick(func() {
						if len(items) <= 2 {
							return
						}
						items = slices.Delete(items, selected, selected+1)
						originals = slices.Delete(originals, selected, selected+1)
						columns = min(columns, len(items))
						selected = min(selected, len(items)-1)
						change()
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12)).Children(func() {
					layout.Configure(ui.ScrollView().Style(s.Width(192), s.Height(s.Fill)), tk).Children(func() {
						for i, img := range items {
							ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Padding(4)).Children(func() {
								variant := action.Default
								if i == selected {
									variant = action.Primary
								}
								action.Button(fmt.Sprint(i+1), action.ButtonProps{Size: theme.Small, Variant: variant}).OnClick(func() { selected = i; change() })
								thumb := thumbnail(img, 80)
								ui.Image(ui.NewBitmap(thumb)).Fit(ui.Contain).Style(s.Width(44), s.Height(34)).OnClick(func() { selected = i; change() })
								btn("↑", func() { move(i, i-1) })
								btn("↓", func() { move(i, i+1) })
							})
						}
					})
					if img := p.render(items, 1024); img != nil {
						ui.Image(ui.NewBitmap(img)).Fit(ui.Contain).Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(tk.FillTertiary))
					} else {
						ui.Text(tr(i18n.ShelfFull)).Style(s.TextColor(tk.Error))
					}
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(fmt.Sprintf("%d × %d px", p.bounds.Dx(), p.bounds.Dy())).Style(s.Grow(1), s.TextColor(tk.TextSecondary))
					for _, key := range []i18n.Key{i18n.EditCollage, i18n.ActionPin, i18n.ActionCopy, i18n.ActionSave} {
						action.Button(tr(key), action.ButtonProps{Size: theme.Small}).Disabled(func() bool { return p.bounds.Empty() }).OnClick(func() {
							snapshot := slices.Clone(items)
							current := plan()
							if current.bounds.Empty() {
								change()
								return
							}
							closeWindow()
							go func() {
								img := current.render(snapshot, capture.DefaultStitchMaxHeight)
								mygo.RunOnMain(func() {
									if c.ctx.Err() != nil {
										return
									}
									switch key {
									case i18n.EditCollage:
										c.editImage(img)
									case i18n.ActionPin:
										c.pinCentered(img)
									case i18n.ActionCopy:
										c.handleSelection(capture.Selection{Image: img}, actionCopy)
									case i18n.ActionSave:
										c.handleSelection(capture.Selection{Image: img}, actionSave)
									}
								})
							}()
						})
					}
				})
			})
		})
	}
}
