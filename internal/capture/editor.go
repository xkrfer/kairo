package capture

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/annotate"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/layout"
	"github.com/xkrfer/kairo/internal/spacing"
)

// The source is already flattened. History only describes edits made in
// this window, in original pixel coordinates even after a crop.
type editStep struct {
	crop  image.Rectangle
	marks []annotate.Annotation
}

func editSelection(src *image.NRGBA, steps []editStep) Selection {
	r := image.Rectangle{Max: src.Rect.Size()}
	var marks []annotate.Annotation
	for _, step := range steps {
		if !step.crop.Empty() {
			r = step.crop.Intersect(image.Rectangle{Max: src.Rect.Size()})
		}
		marks = append(marks, step.marks...)
	}
	for i, a := range marks {
		marks[i] = annotate.Translate(a, -float64(r.Min.X), -float64(r.Min.Y))
	}
	return Selection{Image: src.SubImage(r.Add(src.Rect.Min)).(*image.NRGBA), Rect: PixelRect{X: r.Min.X, Y: r.Min.Y, Width: r.Dx(), Height: r.Dy()}, Annotations: marks}
}

// EditImage uses a scrollable preview so a long capture stays readable. The
// preview bitmap is never used for output, OCR, or history.
func EditImage(parent context.Context, src *image.NRGBA, bundle *i18n.Manager, done func(Selection, i18n.Key)) {
	if src == nil || src.Rect.Empty() || parent.Err() != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	var win *mygo.Window
	view := editorView(ctx, src, bundle, func() { win.Close() }, done)
	win = mygo.NewWindow(mygo.WindowOptions{Title: bundle.TNow(i18n.EditImage), Width: 960, Height: 700, Hidden: true, Content: ui.View(view)})
	win.OnClosed(cancel)
	win.Show()
	win.Focus()
}

func editorView(ctx context.Context, src *image.NRGBA, bundle *i18n.Manager, closeWindow func(), done func(Selection, i18n.Key)) func() {
	return imageEditor(ctx, src, bundle, closeWindow, done, false)
}

// TileEditor runs inside the collage. There is no implicit save, clipboard
// write, pin or history entry; applying replaces only the working tile.
func TileEditor(parent context.Context, src *image.NRGBA, bundle *i18n.Manager, cancel func(), apply func(Selection)) {
	ctx, stop := context.WithCancel(parent)
	ui.OnCleanup(stop)
	imageEditor(ctx, src, bundle, cancel, func(s Selection, _ i18n.Key) { apply(s) }, true)()
}

func drawCheckerboard(p *ui.Painter, r ui.Rect, dark bool) {
	c1, c2 := s.Hex("#FFFFFF"), s.Hex("#E8ECF2")
	if dark {
		c1, c2 = s.Hex("#1E2430"), s.Hex("#272E3D")
	}
	p.Fill(r, c1, 0)
	const tile = float32(10)
	cols := int(math.Ceil(float64(r.W / tile)))
	rows := int(math.Ceil(float64(r.H / tile)))
	if cols*rows > 24000 {
		return
	}
	for row := 0; row < rows; row++ {
		y := r.Y + float32(row)*tile
		h := minFloat(tile, r.Y+r.H-y)
		for col := row % 2; col < cols; col += 2 {
			x := r.X + float32(col)*tile
			w := minFloat(tile, r.X+r.W-x)
			p.Fill(ui.Rect{X: x, Y: y, W: w, H: h}, c2, 0)
		}
	}
}

func drawCropFrame(p *ui.Painter, r ui.Rect, x, y, x2, y2 float32) {
	dim := s.RGBA(0, 0, 0, .58)
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: y}, dim, 0)
	p.Fill(ui.Rect{X: r.X, Y: r.Y + y2, W: r.W, H: r.H - y2}, dim, 0)
	p.Fill(ui.Rect{X: r.X, Y: r.Y + y, W: x, H: y2 - y}, dim, 0)
	p.Fill(ui.Rect{X: r.X + x2, Y: r.Y + y, W: r.W - x2, H: y2 - y}, dim, 0)

	cropR := ui.Rect{X: r.X + x, Y: r.Y + y, W: x2 - x, H: y2 - y}
	if cropR.W <= 2 || cropR.H <= 2 {
		return
	}
	// Rule-of-thirds subtle guides.
	guide := s.RGBA(255, 255, 255, 0.28)
	for _, f := range []float32{1.0 / 3.0, 2.0 / 3.0} {
		gx := cropR.X + cropR.W*f
		gy := cropR.Y + cropR.H*f
		p.Fill(ui.Rect{X: gx, Y: cropR.Y, W: 1, H: cropR.H}, guide, 0)
		p.Fill(ui.Rect{X: cropR.X, Y: gy, W: cropR.W, H: 1}, guide, 0)
	}
	p.Border(cropR, s.RGBA(255, 255, 255, 0.92), 1.5, 0)
	// Crisp corner L-handles.
	arm := minFloat(12, minFloat(cropR.W/3, cropR.H/3))
	const thick = float32(2.5)
	white := s.RGB(255, 255, 255)
	// Top-left
	p.Fill(ui.Rect{X: cropR.X, Y: cropR.Y, W: arm, H: thick}, white, 0)
	p.Fill(ui.Rect{X: cropR.X, Y: cropR.Y, W: thick, H: arm}, white, 0)
	// Top-right
	p.Fill(ui.Rect{X: cropR.X + cropR.W - arm, Y: cropR.Y, W: arm, H: thick}, white, 0)
	p.Fill(ui.Rect{X: cropR.X + cropR.W - thick, Y: cropR.Y, W: thick, H: arm}, white, 0)
	// Bottom-left
	p.Fill(ui.Rect{X: cropR.X, Y: cropR.Y + cropR.H - thick, W: arm, H: thick}, white, 0)
	p.Fill(ui.Rect{X: cropR.X, Y: cropR.Y + cropR.H - arm, W: thick, H: arm}, white, 0)
	// Bottom-right
	p.Fill(ui.Rect{X: cropR.X + cropR.W - arm, Y: cropR.Y + cropR.H - thick, W: arm, H: thick}, white, 0)
	p.Fill(ui.Rect{X: cropR.X + cropR.W - thick, Y: cropR.Y + cropR.H - arm, W: thick, H: arm}, white, 0)
}

func imageEditor(ctx context.Context, src *image.NRGBA, bundle *i18n.Manager, closeWindow func(), done func(Selection, i18n.Key), tile bool) func() {
	tr := bundle.TNow
	return func() {
		theme.Apply()
		tk := theme.TokensOf()
		var steps []editStep
		var index int
		var canvas ui.Element
		var draft annotate.Annotation
		var dragging bool
		rev := ui.NewSignal(0)
		tool := ui.NewSignal(i18n.Crop)
		colorIdx := ui.NewSignal(0)
		strokeIdx := ui.NewSignal(1) // 0=thin(2), 1=medium(3), 2=thick(5)
		zoomPct := ui.NewSignal(100)

		w, h := src.Rect.Dx(), src.Rect.Dy()
		baseScale := max(0.5, float64(w)/820)
		currentScale := func() float64 {
			return baseScale * 100 / float64(zoomPct.Peek())
		}
		bitmap := src
		if factor := max(float64(w)/4096, float64(h)/8192); factor > 1 {
			bitmap = ResizeImage(src, max(1, int(float64(w)/factor)), max(1, int(float64(h)/factor)))
		}
		bmp := ui.NewBitmap(bitmap)

		strokeWidths := []float64{2, 3, 5}
		editorColors := []color.NRGBA{
			{R: 255, G: 59, B: 48, A: 255},  // Red
			{R: 255, G: 149, B: 0, A: 255},  // Orange
			{R: 255, G: 204, B: 0, A: 255},  // Yellow
			{R: 52, G: 199, B: 89, A: 255},  // Green
			{R: 10, G: 132, B: 255, A: 255}, // Blue
			{R: 175, G: 82, B: 222, A: 255}, // Purple
			{R: 24, G: 24, B: 27, A: 255},   // Dark
			{R: 255, G: 255, B: 255, A: 255},
		}

		activeCrop := func() image.Rectangle {
			var r image.Rectangle
			for _, st := range steps[:index] {
				if !st.crop.Empty() {
					r = st.crop.Intersect(image.Rect(0, 0, w, h))
				}
			}
			return r
		}

		change := func(n int) {
			index = max(0, min(n, len(steps)))
			dragging = false
			rev.Set(rev.Peek() + 1)
			canvas.Repaint()
		}
		add := func(st editStep) { steps = append(steps[:index], st); change(index + 1) }
		undo := func() { change(index - 1) }
		redo := func() { change(index + 1) }
		clearAll := func() {
			if index > 0 {
				steps = nil
				change(0)
			}
		}
		resetCrop := func() {
			if !activeCrop().Empty() {
				add(editStep{crop: image.Rect(0, 0, w, h)})
			}
		}

		ui.Shortcut(ui.Cmd, ui.KeyZ, undo)
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, redo)
		ui.Shortcut(0, ui.KeyEscape, closeWindow)
		output := func(key i18n.Key) {
			if dragging || ctx.Err() != nil {
				return
			}
			sel := editSelection(src, steps[:index])
			if !tile {
				closeWindow()
			}
			done(sel, key)
		}
		if tile {
			ui.Shortcut(ui.Cmd, ui.KeyS, func() { output(i18n.ApplyTile) })
		} else {
			ui.Shortcut(ui.Cmd, ui.KeyS, func() { output(i18n.ActionSave) })
			ui.Shortcut(ui.Cmd, ui.KeyC, func() { output(i18n.ActionCopy) })
			ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, func() { output(i18n.ActionSave) })
		}

		pt := pixpinPalette(tk.Dark)
		chromeBg := pt.Surface
		subBg := pt.SubSurface
		stageBg := s.Hex("#EEF1F6")
		if tk.Dark {
			stageBg = s.Hex("#0F131B")
		}
		vDivider := func() {
			ui.Box().Style(s.Width(1), s.Height(18), s.Background(pt.Divider), s.Margin(0, 4), s.NoShrink(true))
		}
		iconBtn := func(svg *ui.SVG, key i18n.Key, tip string, active bool, disabled func() bool, onClick func()) {
			label := tr(key)
			if tip == "" {
				tip = label
			}
			isAnnot := key != i18n.Crop && key != i18n.ToolUndo && key != i18n.ToolRedo && key != i18n.ToolClear && key != i18n.ActionOCR && key != i18n.AddShelf && key != i18n.ActionPin
			btn := ui.ButtonBase().Label(label).Style(
				s.Width(30), s.Height(30), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				pixpinToolbarButtonStyle(tk.Dark, key, active, isAnnot),
			).OnClick(onClick)
			if disabled != nil {
				btn.Disabled(disabled)
			}
			btn.Children(func() { ui.Icon(svg).Style(s.FontSize(16)) })
			overlay.Tooltip(btn, tip, overlay.TooltipProps{})
		}

		isChinese := tr(i18n.Crop) == "裁剪"
		zhEn := func(zh, en string) string {
			if isChinese {
				return zh
			}
			return en
		}

		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(stageBg)).Children(func() {
			// Top primary toolbar.
			ui.Row().Style(
				s.Width(s.Fill), s.Height(48), s.Padding(0, spacing.Panel), s.Gap(4),
				s.Align(s.Center), s.Background(chromeBg), s.NoShrink(true),
			).Children(func() {
				ui.DynamicOn(tool.Get, func(cur i18n.Key) {
					iconBtn(lucide.Crop(), i18n.Crop, "", cur == i18n.Crop, nil, func() { tool.Set(i18n.Crop) })
					vDivider()
					drawTools := []struct {
						key i18n.Key
						svg func() *ui.SVG
					}{
						{i18n.ToolRect, lucide.Square},
						{i18n.ToolEllipse, lucide.Circle},
						{i18n.Spotlight, lucide.Lightbulb},
						{i18n.ToolBrush, lucide.Pencil},
						{i18n.ToolHighlighter, lucide.Highlighter},
						{i18n.ToolArrow, lucide.MoveUpRight},
						{i18n.ToolPolyline, lucide.Activity},
						{i18n.ToolMagnifier, lucide.Search},
						{i18n.ToolStep, lucide.Hash},
						{i18n.ToolMosaic, lucide.Grid2x2},
					}
					for _, dt := range drawTools {
						dt := dt
						iconBtn(dt.svg(), dt.key, "", cur == dt.key, nil, func() { tool.Set(dt.key) })
					}
				})

				ui.Box().Style(s.Grow(1))

				// History & Zoom cluster.
				iconBtn(lucide.Undo2(), i18n.ToolUndo, tr(i18n.ToolUndo)+" (⌘Z)", false, func() bool { rev.Get(); return index == 0 }, undo)
				iconBtn(lucide.Redo2(), i18n.ToolRedo, tr(i18n.ToolRedo)+" (⇧⌘Z)", false, func() bool { rev.Get(); return index >= len(steps) }, redo)
				iconBtn(lucide.Trash2(), i18n.ToolClear, tr(i18n.ToolClear), false, func() bool { rev.Get(); return index == 0 }, clearAll)
				vDivider()
				ui.Row().Style(
					s.Height(28), s.Padding(0, 4), s.Gap(4), s.Radius(7), s.Align(s.Center),
					s.Background(tk.FillQuaternary), s.BorderWidth(1), s.BorderColor(tk.Split), s.NoShrink(true),
				).Children(func() {
					zoomStep := func(delta int) {
						next := clampInt(zoomPct.Peek()+delta, 50, 200)
						zoomPct.Set(next)
						canvas.Repaint()
					}
					zBtn := func(label string, tip string, fn func()) {
						b := ui.ButtonBase().Style(
							s.Width(20), s.Height(20), s.Radius(5), s.Align(s.Center), s.Justify(s.Center),
							s.TextColor(tk.TextSecondary), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.FillTertiary)),
						).OnClick(fn).Children(func() {
							ui.Text(label).Style(s.FontSize(12), s.FontWeight(600))
						})
						overlay.Tooltip(b, tip, overlay.TooltipProps{})
					}
					zBtn("−", zhEn("缩小", "Zoom Out"), func() { zoomStep(-25) })
					resetZoom := ui.ButtonBase().Style(
						s.Height(20), s.Padding(0, 4), s.Radius(5), s.Align(s.Center), s.Justify(s.Center),
						s.TextColor(tk.Text), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.FillTertiary)),
					).OnClick(func() { zoomPct.Set(100) }).Children(func() {
						ui.Textf("%d%%", zoomPct).Style(s.FontSize(11), s.FontWeight(500), s.SingleLine(true))
					})
					overlay.Tooltip(resetZoom, zhEn("重置缩放", "Reset Zoom"), overlay.TooltipProps{})
					zBtn("+", zhEn("放大", "Zoom In"), func() { zoomStep(25) })
				})
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split), s.NoShrink(true))

			// Contextual style / crop strip.
			ui.Row().Style(
				s.Width(s.Fill), s.Height(36), s.Padding(0, spacing.Panel), s.Gap(8),
				s.Align(s.Center), s.Background(subBg), s.NoShrink(true),
			).Children(func() {
				ui.Dynamic(func() {
					cur := tool.Get()
					rev.Get()
					switch cur {
					case i18n.Crop:
						ui.Icon(lucide.Crop()).Style(s.FontSize(13), s.TextColor(tk.TextSecondary), s.NoShrink(true))
						cr := activeCrop()
						if cr.Empty() || (cr.Dx() == w && cr.Dy() == h) {
							ui.Text(zhEn("在画布上拖拽框选需要保留的区域", "Drag on the canvas to select a crop region")).Style(
								s.FontSize(11.5), s.TextColor(tk.TextSecondary), s.SingleLine(true),
							)
						} else {
							ui.Text(fmt.Sprintf("%d × %d  →  %d × %d px", w, h, cr.Dx(), cr.Dy())).Style(
								s.FontSize(11.5), s.FontWeight(500), s.TextColor(tk.Text), s.SingleLine(true),
							)
							action.Button(zhEn("还原整图", "Reset Crop"), action.ButtonProps{Size: theme.Small}).OnClick(resetCrop)
						}
					case i18n.Spotlight:
						ui.Text(tr(cur)).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(tk.Text), s.SingleLine(true))
						ui.Text(zhEn("在画布上拖拽框选区域", "Drag on the canvas to apply")).Style(
							s.FontSize(11.5), s.TextColor(tk.TextSecondary), s.SingleLine(true),
						)
					default:
						// Color swatches.
						selColor := colorIdx.Get()
						for i, c := range editorColors {
							i, c := i, c
							border := tk.Border
							bw := float32(1)
							if i == selColor {
								border = s.Hex("#007AFF")
								bw = 2
							}
							ui.ButtonBase().Style(
								s.Width(17), s.Height(17), s.Radius(8.5),
								s.Background(s.RGBA(c.R, c.G, c.B, 1)),
								s.BorderWidth(bw), s.BorderColor(border),
								s.Cursor(s.CursorPointer), s.Pressed(s.Scale(0.9)),
							).OnClick(func() { colorIdx.Set(i) })
						}
						if cur != i18n.ToolStep {
							vDivider()
							selW := strokeIdx.Get()
							dotSizes := []float32{4, 7, 10}
							labels := []string{zhEn("细", "Thin"), zhEn("中", "Medium"), zhEn("粗", "Thick")}
							for i, sz := range dotSizes {
								i, sz := i, sz
								active := i == selW
								bg := s.Transparent
								dotCol := tk.TextSecondary
								if active {
									bg = s.Hex("#007AFF").Alpha(0.14)
									dotCol = s.Hex("#007AFF")
								}
								b := ui.ButtonBase().Style(
									s.Width(24), s.Height(24), s.Radius(6),
									s.Align(s.Center), s.Justify(s.Center),
									s.Background(bg), s.Cursor(s.CursorPointer),
									s.Hover(s.Background(tk.FillTertiary)),
								).OnClick(func() { strokeIdx.Set(i) }).Children(func() {
									ui.Box().Style(s.Width(sz), s.Height(sz), s.Radius(sz/2), s.Background(dotCol))
								})
								overlay.Tooltip(b, labels[i], overlay.TooltipProps{})
							}
						}
					}
				})
				ui.Box().Style(s.Grow(1))
				ui.Text(zhEn("⌘Z 撤销 · ⌘C 复制 · ⌘S 保存", "⌘Z Undo · ⌘C Copy · ⌘S Save")).Style(
					s.FontSize(11), s.TextColor(tk.TextTertiary), s.SingleLine(true),
				)
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split), s.NoShrink(true))

			// Centered canvas stage with transparent checkerboard backdrop.
			layout.Configure(ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(stageBg)), tk).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(16, 24), s.Align(s.Center)).Children(func() {
					ui.DynamicOn(zoomPct.Get, func(z int) {
						sc := baseScale * 100 / float64(z)
						dispW := float32(float64(w) / sc)
						dispH := float32(float64(h) / sc)
						ui.Box().Style(
							s.NoShrink(true),
							s.BorderWidth(1), s.BorderColor(tk.Split),
							s.Shadow(s.BoxShadow{Y: 6, Blur: 22, Color: s.RGBA(0, 0, 0, 0.14)}),
						).Children(func() {
							ui.Box().Ref(&canvas).Style(
								s.NoShrink(true), s.Width(dispW), s.Height(dispH), s.Cursor(s.CursorCrosshair),
							).Draw(func(p *ui.Painter, r ui.Rect) {
								drawCheckerboard(p, r, tk.Dark)
								p.Image(bmp, r, ui.FillBox)
								var crop image.Rectangle
								var lights []annotate.Annotation
								for _, st := range steps[:index] {
									if !st.crop.Empty() {
										crop = st.crop
									}
									for _, a := range st.marks {
										if a.Kind == annotate.KindSpotlight {
											lights = append(lights, a)
										}
										drawAnnotationPreview(p, a, r, sc, sc)
									}
								}
								if dragging {
									if draft.Kind == annotate.KindSpotlight {
										lights = append(lights, draft)
									}
									drawAnnotationPreview(p, draft, r, sc, sc)
								}
								drawSpotlights(p, r, sc, sc, lights)
								if !crop.Empty() && (crop.Dx() != w || crop.Dy() != h) {
									x, y := float32(float64(crop.Min.X)/sc), float32(float64(crop.Min.Y)/sc)
									x2, y2 := float32(float64(crop.Max.X)/sc), float32(float64(crop.Max.Y)/sc)
									drawCropFrame(p, r, x, y, x2, y2)
								}
							}).OnPointer(func(ev ui.PointerEvent) {
								scNow := currentScale()
								pt := annotate.Point{X: min(float64(w), max(0, math.Round(float64(ev.X)*scNow))), Y: min(float64(h), max(0, math.Round(float64(ev.Y)*scNow)))}
								switch ev.Kind {
								case ui.PointerPress:
									if ev.Button != 0 {
										return
									}
									kind := annotate.KindRect
									switch tool.Peek() {
									case i18n.ToolArrow:
										kind = annotate.KindArrow
									case i18n.ToolEllipse:
										kind = annotate.KindEllipse
									case i18n.ToolLine:
										kind = annotate.KindLine
									case i18n.ToolPolyline:
										kind = annotate.KindPolyline
									case i18n.ToolBrush:
										kind = annotate.KindBrush
									case i18n.ToolHighlighter:
										kind = annotate.KindHighlighter
									case i18n.ToolMagnifier:
										kind = annotate.KindMagnifier
									case i18n.ToolMosaic:
										kind = annotate.KindMosaic
									case i18n.ToolStep:
										kind = annotate.KindStep
									case i18n.Spotlight:
										kind = annotate.KindSpotlight
									}
									chosenColor := editorColors[clampInt(colorIdx.Peek(), 0, len(editorColors)-1)]
									lw := strokeWidths[clampInt(strokeIdx.Peek(), 0, len(strokeWidths)-1)] * baseScale
									dragging = true
									draft = annotate.Annotation{Kind: kind, Start: pt, End: pt, Style: annotate.Style{Color: chosenColor, LineWidth: lw}, SmoothBrush: true}
									switch kind {
									case annotate.KindBrush, annotate.KindHighlighter, annotate.KindPolyline:
										draft.Points = []annotate.Point{pt}
										if kind == annotate.KindHighlighter {
											hl := chosenColor
											if colorIdx.Peek() == 0 {
												hl = color.NRGBA{R: 255, G: 220, B: 26, A: 110}
											} else {
												hl.A = 110
											}
											draft.Style.Color = hl
											draft.Style.LineWidth = lw * 5.2
										}
									case annotate.KindMagnifier:
										draft.MagnifierZoom = 2.0
										draft.ShowConnector = true
										draft.ShowShadow = true
									case annotate.KindMosaic:
										draft.BlockSize = max(8, int(math.Round(12*baseScale)))
									case annotate.KindStep:
										draft.StepNumber = 1
										draft.Style.FontSize = 24 * baseScale
										for _, st := range steps[:index] {
											for _, mark := range st.marks {
												if mark.Kind == kind {
													draft.StepNumber = max(draft.StepNumber, mark.StepNumber+1)
												}
											}
										}
									}
								case ui.PointerMove:
									if !dragging {
										return
									}
									if draft.Points != nil && pt != draft.End {
										draft.Points = append(draft.Points, pt)
									}
									draft.End = pt
								case ui.PointerCancel:
									dragging = false
								case ui.PointerRelease:
									if !dragging {
										return
									}
									dragging = false
									if draft.Points != nil && pt != draft.End {
										draft.Points = append(draft.Points, pt)
									}
									draft.End = pt
									r := image.Rect(int(draft.Start.X), int(draft.Start.Y), int(pt.X), int(pt.Y))
									line := draft.Kind == annotate.KindArrow || draft.Kind == annotate.KindLine
									if !r.Empty() || line && draft.Start != pt || draft.Points != nil || draft.Kind == annotate.KindStep {
										if tool.Peek() == i18n.Crop {
											add(editStep{crop: r})
										} else {
											add(editStep{marks: []annotate.Annotation{draft}})
										}
									}
								}
								canvas.Repaint()
							})
						})
					})
				})
			})

			// Bottom layered action dock.
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split), s.NoShrink(true))
			ui.Row().Style(
				s.Width(s.Fill), s.Height(52), s.Padding(0, spacing.Panel), s.Gap(8),
				s.Align(s.Center), s.Background(chromeBg), s.NoShrink(true),
			).Children(func() {
				// Left: live output pixel readout + optional status notice.
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Box().Style(
						s.Height(24), s.Padding(0, 8), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
						s.Background(tk.FillQuaternary), s.BorderWidth(1), s.BorderColor(tk.Split), s.NoShrink(true),
					).Children(func() {
						ui.Text(func() string {
							rev.Get()
							cr := activeCrop()
							if !cr.Empty() {
								return fmt.Sprintf("%d × %d px", cr.Dx(), cr.Dy())
							}
							return fmt.Sprintf("%d × %d px", w, h)
						}).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(tk.TextSecondary), s.SingleLine(true))
					})
				})

				if tile {
					action.Button(tr(i18n.ActionCancel), action.ButtonProps{Size: theme.Small}).OnClick(closeWindow)
					captureIconTextButton(lucide.Check(), tr(i18n.ApplyTile), action.Primary, nil, func() { output(i18n.ApplyTile) })
					return
				}

				// Secondary utility actions (compact icon buttons with tooltips & labels).
				ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
					iconBtn(lucide.ScanText(), i18n.ActionOCR, tr(i18n.ActionOCR), false, nil, func() { output(i18n.ActionOCR) })
					iconBtn(lucide.Plus(), i18n.AddShelf, tr(i18n.AddShelf), false, nil, func() { output(i18n.AddShelf) })
					iconBtn(lucide.Pin(), i18n.ActionPin, tr(i18n.ActionPin), false, nil, func() { output(i18n.ActionPin) })
				})
				vDivider()
				// Primary output actions with clear visual hierarchy.
				saveBtn := captureIconTextButton(lucide.Download(), tr(i18n.ActionSave), action.Default, nil, func() { output(i18n.ActionSave) })
				overlay.Tooltip(saveBtn, tr(i18n.ActionSave)+" (⌘S)", overlay.TooltipProps{})

				copyBtn := captureIconTextButton(lucide.Copy(), tr(i18n.ActionCopy), action.Primary, nil, func() { output(i18n.ActionCopy) })
				overlay.Tooltip(copyBtn, tr(i18n.ActionCopy)+" (⌘C)", overlay.TooltipProps{})
			})
		})
	}
}

func captureIconTextButton(svg *ui.SVG, label string, variant action.ButtonVariant, disabled func() bool, onClick func()) ui.Element {
	b := action.StyleButton(ui.ButtonBase(), "", action.ButtonProps{Variant: variant, Size: theme.Small})
	b.Label(label).Style(s.NoShrink(true)).OnClick(onClick)
	if disabled != nil {
		b.Disabled(disabled)
	}
	b.Children(func() {
		if svg != nil {
			ui.Icon(svg).Style(s.FontSize(13))
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
	return b
}
