package app

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"slices"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/capture"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/layout"
	"github.com/xkrfer/kairo/internal/notification"
	"github.com/xkrfer/kairo/internal/pin"
	"github.com/xkrfer/kairo/internal/spacing"
)

func (c *Coordinator) editImage(img *image.NRGBA) {
	c.editSelection(capture.Selection{Image: img})
}

func (c *Coordinator) editSelection(source capture.Selection) {
	capture.EditImage(c.ctx, source.Image, c.bundle, func(sel capture.Selection, key i18n.Key) {
		// Cropping changes the pixel origin; export effects still apply to the
		// final crop. OCR uses native pixels, pins and shelf items omit stamps.
		sel.SkipWatermark = source.SkipWatermark
		sel.Backdrop, sel.ExportScale = source.Backdrop, source.ExportScale
		switch key {
		case i18n.ActionOCR:
			c.handleSelection(sel, actionOCR)
		case i18n.ActionCopy:
			c.handleSelection(sel, actionCopy)
		case i18n.ActionSave:
			c.handleSelection(sel, actionSave)
		case i18n.AddShelf:
			c.handleSelection(sel, actionShelf)
		case i18n.ActionPin:
			go func() {
				out := sel.Render()
				mygo.RunOnMain(func() { c.pinCentered(out) })
			}()
		}
	})
}

func (c *Coordinator) pinCentered(img *image.NRGBA) {
	c.centeredPin(img)
}

func (c *Coordinator) centeredPin(img *image.NRGBA) *pin.Pin {
	if c.ctx.Err() != nil || img == nil {
		return nil
	}
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	b := d.WorkArea
	scale := max(1, d.ScaleFactor, float64(img.Rect.Dx())/float64(max(1, b.Width-40)), float64(img.Rect.Dy())/float64(max(1, b.Height-40)))
	return c.createPin(capture.Selection{ScaleFactor: scale, DisplayBounds: capture.LogicalRect{X: float64(b.X) + (float64(b.Width)-float64(img.Rect.Dx())/scale)/2, Y: float64(b.Y) + (float64(b.Height)-float64(img.Rect.Dy())/scale)/2}}, img)
}

func (c *Coordinator) addShelf(img *image.NRGBA) {
	if c.ctx.Err() != nil {
		return
	}
	if !c.history.Store(img) {
		message := c.bundle.TNow(i18n.ShelfFull)
		bridge.ShowToast(0, message, true)
		c.addNotification(message, notification.Action{Label: c.bundle.TNow(i18n.NotificationOpenShelf), Run: c.ShowShelf})
		return
	}
	c.ShowShelf()
}

// Join without resampling. Check the padded canvas before allocating it.
func joinImages(images []*image.NRGBA, across bool, budget int) *image.NRGBA {
	if len(images) < 2 {
		return nil
	}
	w, h := 0, 0
	for _, img := range images {
		if img == nil || img.Rect.Empty() {
			return nil
		}
		if across {
			w += img.Rect.Dx()
			h = max(h, img.Rect.Dy())
		} else {
			w = max(w, img.Rect.Dx())
			h += img.Rect.Dy()
		}
		if w > capture.DefaultStitchMaxHeight || h > capture.DefaultStitchMaxHeight || w > budget/4/h {
			return nil
		}
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var pos image.Point
	for _, img := range images {
		draw.Draw(out, img.Rect.Sub(img.Rect.Min).Add(pos), img, img.Rect.Min, draw.Src)
		if across {
			pos.X += img.Rect.Dx()
		} else {
			pos.Y += img.Rect.Dy()
		}
	}
	return out
}

type shelfActions struct {
	items       func() []*image.NRGBA
	drag        func(*image.NRGBA) transfer.Data
	batchOCR    func([]*image.NRGBA)
	copyImage   func(*image.NRGBA)
	pinImage    func(*image.NRGBA)
	editImage   func(*image.NRGBA)
	saveImage   func(*image.NRGBA)
	ocrImage    func(*image.NRGBA)
	removeImage func(*image.NRGBA)
	joinImages  func([]*image.NRGBA, bool)
	openCollage func([]*image.NRGBA)
	closeWindow func()
}

func (c *Coordinator) ShowShelf() {
	if c.shelfWindow != nil {
		c.refreshShelf()
		c.shelfWindow.Show()
		c.shelfWindow.Focus()
		return
	}
	tr := c.bundle.TNow
	rev := ui.NewSignal(0)
	var win *mygo.Window
	join := func(images []*image.NRGBA, across bool) {
		go func() {
			img := joinImages(images, across, c.Config().Capture.HistoryMiB<<20)
			if img == nil {
				message := tr(i18n.ShelfFull)
				bridge.ShowToast(0, message, true)
				c.addNotification(message, notification.Action{Label: tr(i18n.NotificationOpenShelf), Run: c.ShowShelf})
				return
			}
			mygo.RunOnMain(func() { c.pinCentered(img) })
		}()
	}
	view, refresh := shelfView(rev, tr, shelfActions{
		items: func() []*image.NRGBA { return c.history.Shelf() },
		drag:  c.dragImage,
		batchOCR: func(imgs []*image.NRGBA) {
			c.scanBatch(len(imgs), func(_ context.Context, i int) (*image.NRGBA, error) { return imgs[i], nil })
		},
		copyImage:   func(img *image.NRGBA) { c.handleSelection(capture.Selection{Image: img}, actionCopy) },
		pinImage:    c.pinCentered,
		editImage:   c.editImage,
		saveImage:   func(img *image.NRGBA) { c.handleSelection(capture.Selection{Image: img}, actionSave) },
		ocrImage:    c.RecognizeSelection,
		removeImage: func(img *image.NRGBA) { c.history.RemoveStored(img) },
		joinImages:  join,
		openCollage: c.collage,
		closeWindow: func() {
			if win != nil {
				win.Close()
			}
		},
	})
	win = mygo.NewWindow(mygo.WindowOptions{
		Title:   tr(i18n.Shelf),
		Width:   760,
		Height:  540,
		Hidden:  true,
		Content: ui.View(view),
	})
	c.shelfWindow = win
	c.refreshShelf = func() { win.Update(refresh) }
	win.OnClosed(func() { c.shelfWindow = nil; c.refreshShelf = nil })
	win.Show()
	win.Focus()
}

func shelfAspectLabel(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	mp := float64(w*h) / 1_000_000
	if mp >= 0.1 {
		return fmt.Sprintf("%.1f MP", mp)
	}
	return fmt.Sprintf("%d KB", max(1, w*h*4/1024))
}

func shelfView(rev *ui.Signal[int], tr func(i18n.Key) string, act shelfActions) (func(), func()) {
	var selected []*image.NRGBA
	refresh := func() {
		items := act.items()
		selected = slices.DeleteFunc(selected, func(i *image.NRGBA) bool { return !slices.Contains(items, i) })
		rev.Set(rev.Peek() + 1)
	}
	toggleItem := func(img *image.NRGBA) {
		if idx := slices.Index(selected, img); idx >= 0 {
			selected = slices.Delete(selected, idx, idx+1)
		} else {
			selected = append(selected, img)
		}
		refresh()
	}

	view := func() {
		theme.Apply()
		ui.Shortcut(0, ui.KeyEscape, act.closeWindow)

		isChinese := tr(i18n.Shelf) == "截图暂存架"
		zhEn := func(zh, en string) string {
			if isChinese {
				return zh
			}
			return en
		}

		ui.Dynamic(func() {
			tk := theme.TokensOf()
			accent := s.Hex("#2B7CFF")
			accentHover := s.Hex("#1A66E8")
			chromeBg := s.RGB(255, 255, 255)
			stageBg := s.Hex("#F1F5F9")
			cardBg := s.RGB(255, 255, 255)
			cardSelBg := s.Hex("#EEF5FF")
			cardRim := s.RGBA(15, 23, 42, 0.08)
			cardShadow := s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(15, 23, 42, 0.06)})
			thumbBg := s.Hex("#F8FAFC")
			pillBg := s.Hex("#F1F5F9")
			pillHover := s.Hex("#E2E8F0")
			pillRim := s.RGBA(15, 23, 42, 0.08)
			dangerFg := s.Hex("#E5484D")
			if tk.Dark {
				accent = s.Hex("#3B8BFF")
				accentHover = s.Hex("#5EA2FF")
				chromeBg = s.Hex("#1E222B")
				stageBg = s.Hex("#11141C")
				cardBg = s.Hex("#1E222B")
				cardSelBg = s.Hex("#1A2942")
				cardRim = s.RGBA(255, 255, 255, 0.10)
				cardShadow = s.Shadow(s.BoxShadow{Y: 4, Blur: 12, Color: s.RGBA(0, 0, 0, 0.34)})
				thumbBg = s.Hex("#141820")
				pillBg = s.RGBA(255, 255, 255, 0.07)
				pillHover = s.RGBA(255, 255, 255, 0.13)
				pillRim = s.RGBA(255, 255, 255, 0.10)
				dangerFg = s.Hex("#FF777E")
			}

			vDivider := func() {
				ui.Box().Style(s.Width(1), s.Height(18), s.Background(tk.Split), s.Margin(0, 4), s.NoShrink(true))
			}
			pillBtn := func(svg *ui.SVG, label, tip string, disabled func() bool, onClick func()) {
				b := ui.ButtonBase().Label(label).Style(
					s.Height(28), s.Padding(0, 8), s.Radius(7),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					s.Background(pillBg), s.BorderWidth(1), s.BorderColor(pillRim),
					s.TextColor(tk.Text), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(pillHover)),
					s.Pressed(s.Scale(0.97)),
					s.Disabled(s.Background(pillBg.Alpha(0.5)), s.TextColor(tk.TextDisabled), s.Cursor(s.CursorDefault)),
				).OnClick(onClick)
				if disabled != nil {
					b.Disabled(disabled)
				}
				b.Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						if svg != nil {
							ui.Icon(svg).Style(s.FontSize(13.5), s.NoShrink(true))
						}
						ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
					})
				})
				if tip != "" {
					overlay.Tooltip(b, tip, overlay.TooltipProps{})
				}
			}
			primaryBtn := func(svg *ui.SVG, label, tip string, disabled func() bool, onClick func()) {
				b := ui.ButtonBase().Label(label).Style(
					s.Height(28), s.Padding(0, 12), s.Radius(7),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					s.Background(accent), s.TextColor(s.RGB(255, 255, 255)),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(accentHover)),
					s.Pressed(s.Scale(0.97)),
					s.Disabled(s.Background(accent.Alpha(0.36)), s.TextColor(s.RGBA(255, 255, 255, 0.72)), s.Cursor(s.CursorDefault)),
				).OnClick(onClick)
				if disabled != nil {
					b.Disabled(disabled)
				}
				b.Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						if svg != nil {
							ui.Icon(svg).Style(s.FontSize(13.5), s.NoShrink(true))
						}
						ui.Text(label).Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true))
					})
				})
				if tip != "" {
					overlay.Tooltip(b, tip, overlay.TooltipProps{})
				}
			}
			cardIconBtn := func(svg *ui.SVG, key i18n.Key, danger bool, onClick func()) {
				label := tr(key)
				fg := tk.TextSecondary
				hoverBg := tk.FillTertiary
				hoverFg := tk.Text
				if danger {
					hoverBg = dangerFg.Alpha(0.12)
					hoverFg = dangerFg
				}
				b := ui.ButtonBase().Label(label).Style(
					s.Width(28), s.Height(28), s.Radius(7),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					s.TextColor(fg), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(hoverBg), s.TextColor(hoverFg)),
					s.Pressed(s.Scale(0.94)),
				).OnClick(onClick).Children(func() {
					ui.Icon(svg).Style(s.FontSize(14.5))
				})
				overlay.Tooltip(b, label, overlay.TooltipProps{})
			}

			ui.Column().Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Background(stageBg),
			).Children(func() {
				// Top header bar.
				ui.Row().Style(
					s.Width(s.Fill), s.Height(48), s.Padding(0, spacing.Panel), s.Gap(8),
					s.Align(s.Center), s.Background(chromeBg), s.NoShrink(true),
				).Children(func() {
					ui.Box().Style(
						s.Width(26), s.Height(26), s.Radius(7),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(accent.Alpha(0.12)), s.NoShrink(true),
					).Children(func() {
						ui.Icon(lucide.Images()).Style(s.FontSize(14), s.TextColor(accent))
					})
					ui.Text(tr(i18n.Shelf)).Style(
						s.FontSize(13.5), s.FontWeight(600), s.TextColor(tk.Text), s.SingleLine(true),
					)
					ui.Box().Style(
						s.Height(20), s.Padding(0, 8), s.Radius(10),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(tk.FillQuaternary), s.NoShrink(true),
					).Children(func() {
						ui.Text(func() string {
							rev.Get()
							return fmt.Sprintf("%d / 10", len(act.items()))
						}).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(tk.TextSecondary), s.SingleLine(true))
					})

					ui.Box().Style(s.Grow(1))

					ui.DynamicOn(rev.Get, func(_ int) {
						items := act.items()
						allSelected := len(items) > 0 && len(selected) == len(items)
						selLabel := zhEn("全选", "Select All")
						selIcon := lucide.Square()
						if allSelected {
							selLabel = zhEn("取消全选", "Clear")
							selIcon = lucide.CheckSquare()
						}
						pillBtn(selIcon, selLabel, "", func() bool { return len(items) == 0 }, func() {
							if allSelected {
								selected = nil
							} else {
								selected = slices.Clone(items)
							}
							refresh()
						})
					})
					pillBtn(lucide.ScanText(), zhEn("批量识别", "Batch OCR"), tr(i18n.BatchOCR), func() bool {
						rev.Get()
						return len(selected) == 0
					}, func() {
						act.batchOCR(slices.Clone(selected))
					})
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split), s.NoShrink(true))

				// Main scrollable stage.
				layout.Configure(ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(stageBg)), tk).Children(func() {
					ui.DynamicOn(rev.Get, func(_ int) {
						items := act.items()
						if len(items) == 0 {
							// Centered empty dropzone state.
							ui.Column().Style(
								s.Width(s.Fill), s.Padding(spacing.Empty, spacing.Section),
								s.Align(s.Center), s.Justify(s.Center),
							).Children(func() {
								ui.Column().Style(
									s.Width(440), s.Padding(32, 24), s.Gap(12),
									s.Radius(14), s.Align(s.Center), s.Justify(s.Center),
									s.Background(cardBg), s.BorderWidth(1), s.BorderColor(cardRim),
									cardShadow,
								).Children(func() {
									ui.Box().Style(
										s.Width(48), s.Height(48), s.Radius(14),
										s.Align(s.Center), s.Justify(s.Center),
										s.Background(accent.Alpha(0.10)),
									).Children(func() {
										ui.Icon(lucide.ImagePlus()).Style(s.FontSize(22), s.TextColor(accent))
									})
									ui.Text(zhEn("暂存架为空", "Shelf is Empty")).Style(
										s.FontSize(14.5), s.FontWeight(600), s.TextColor(tk.Text),
									)
									ui.Text(zhEn(
										"在截图工具栏「更多工具 → 加入暂存架」或贴图右键菜单中添加成图，勾选后即可拼接、拼图或批量识别。",
										"Add screenshots from the capture toolbar or pin menu, then select items to join, collage, or run batch OCR.",
									)).Style(
										s.FontSize(12), s.LineHeight(1.55), s.TextColor(tk.TextSecondary), s.TextAlign(s.Center),
									)
								})
							})
							return
						}

						ui.Column().Style(s.Width(s.Fill), s.Padding(spacing.Panel), s.Gap(spacing.Group)).Children(func() {
							// Compact contextual hint strip.
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(0, 4, 4, 4)).Children(func() {
								ui.Icon(lucide.Info()).Style(s.FontSize(12.5), s.TextColor(tk.TextTertiary), s.NoShrink(true))
								ui.Text(tr(i18n.ShelfHint)).Style(s.FontSize(11.5), s.TextColor(tk.TextTertiary), s.Grow(1), s.SingleLine(true))
								ui.Text(zhEn("拖拽缩略图可导出 PNG", "Drag thumbnail to export PNG")).Style(
									s.FontSize(11), s.TextColor(tk.TextTertiary), s.SingleLine(true), s.NoShrink(true),
								)
							})

							for i, img := range items {
								i, img := i, img
								selIdx := slices.Index(selected, img)
								isSelected := selIdx >= 0

								rowBg := cardBg
								rowBorder := cardRim
								var borderW float32 = 1
								if isSelected {
									rowBg = cardSelBg
									rowBorder = accent.Alpha(0.60)
									borderW = 1.5
								}

								ui.Row().Style(
									s.Width(s.Fill), s.Padding(spacing.Group), s.Gap(12),
									s.Radius(11), s.Align(s.Center),
									s.Background(rowBg), s.BorderWidth(borderW), s.BorderColor(rowBorder),
									cardShadow,
								).Children(func() {
									// Selection order badge (clickable).
									badgeBg := s.Transparent
									badgeRim := s.RGBA(0, 0, 0, 0.22)
									if tk.Dark {
										badgeRim = s.RGBA(255, 255, 255, 0.28)
									}
									if isSelected {
										badgeBg = accent
										badgeRim = accent
									}
									selBtn := ui.ButtonBase().Label(fmt.Sprintf("%s #%d", zhEn("选择", "Select"), i+1)).Style(
										s.Width(24), s.Height(24), s.Radius(12),
										s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
										s.Background(badgeBg), s.BorderWidth(1.5), s.BorderColor(badgeRim),
										s.Cursor(s.CursorPointer),
										s.Hover(s.BorderColor(accent)),
										s.Pressed(s.Scale(0.92)),
									).OnClick(func() { toggleItem(img) })
									if isSelected {
										selBtn.Children(func() {
											ui.Text(fmt.Sprint(selIdx+1)).Style(
												s.FontSize(11.5), s.FontWeight(700), s.TextColor(s.RGB(255, 255, 255)), s.SingleLine(true),
											)
										})
									}

									// Thumbnail with native PNG drag-out support.
									factor := max(1, float64(img.Rect.Dx())/192, float64(img.Rect.Dy())/124)
									thumb := capture.ResizeImage(img, max(1, int(float64(img.Rect.Dx())/factor)), max(1, int(float64(img.Rect.Dy())/factor)))
									thumbBox := ui.Box().Style(
										s.Width(96), s.Height(60), s.Radius(7), s.Overflow(s.Clip),
										s.Background(thumbBg), s.BorderWidth(1), s.BorderColor(tk.Split),
										s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
										s.Cursor(s.CursorPointer),
									).OnClick(func() { toggleItem(img) })
									if act.drag != nil {
										thumbBox.DragDataFrom(func() transfer.Data { return act.drag(img) })
									}
									thumbBox.Children(func() {
										ui.Image(ui.NewBitmap(thumb)).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
									})

									// Metadata area (clickable to toggle selection).
									ui.Column().Style(
										s.Grow(1), s.MinWidth(0), s.Gap(4), s.Cursor(s.CursorPointer),
									).OnClick(func() { toggleItem(img) }).Children(func() {
										ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
											ui.Text(fmt.Sprintf("%d × %d px", img.Rect.Dx(), img.Rect.Dy())).Style(
												s.FontSize(13), s.FontWeight(600), s.TextColor(tk.Text), s.SingleLine(true),
											)
											if mp := shelfAspectLabel(img.Rect.Dx(), img.Rect.Dy()); mp != "" {
												ui.Box().Style(
													s.Height(18), s.Padding(0, 8), s.Radius(4),
													s.Align(s.Center), s.Justify(s.Center),
													s.Background(tk.FillQuaternary), s.NoShrink(true),
												).Children(func() {
													ui.Text(mp).Style(s.FontSize(10.5), s.FontWeight(500), s.TextColor(tk.TextTertiary), s.SingleLine(true))
												})
											}
										})
										if isSelected {
											ui.Text(fmt.Sprintf(zhEn("已勾选 · 拼接顺序 #%d", "Selected · Join order #%d"), selIdx+1)).Style(
												s.FontSize(11.5), s.FontWeight(500), s.TextColor(accent), s.SingleLine(true),
											)
										} else {
											ui.Text(fmt.Sprintf(zhEn("素材 #%d · 点击勾选参与拼接或批量识别", "Item #%d · Click to select for join or OCR"), i+1)).Style(
												s.FontSize(11.5), s.TextColor(tk.TextTertiary), s.SingleLine(true),
											)
										}
									})

									// Right: clean Lucide icon action cluster.
									ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
										cardIconBtn(lucide.Copy(), i18n.ActionCopy, false, func() { act.copyImage(img) })
										cardIconBtn(lucide.Pin(), i18n.ActionPin, false, func() { act.pinImage(img) })
										cardIconBtn(lucide.Pencil(), i18n.EditImage, false, func() { act.editImage(img) })
										cardIconBtn(lucide.Download(), i18n.ActionSave, false, func() { act.saveImage(img) })
										cardIconBtn(lucide.ScanText(), i18n.ActionOCR, false, func() { act.ocrImage(img) })
										vDivider()
										cardIconBtn(lucide.Trash2(), i18n.RemoveTile, true, func() { act.removeImage(img); refresh() })
									})
								})
							}
						})
					})
				})

				// Bottom layered action dock.
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split), s.NoShrink(true))
				ui.Row().Style(
					s.Width(s.Fill), s.Height(56), s.Padding(0, spacing.Panel), s.Gap(8),
					s.Align(s.Center), s.Background(chromeBg), s.NoShrink(true),
				).Children(func() {
					ui.DynamicOn(rev.Get, func(_ int) {
						n := len(selected)
						if n == 0 {
							ui.Text(zhEn("勾选 2 张以上图片即可拼接或拼图", "Select 2+ images to join or create a collage")).Style(
								s.FontSize(12), s.TextColor(tk.TextTertiary), s.SingleLine(true),
							)
							return
						}
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Box().Style(
								s.Height(24), s.Padding(0, 8), s.Radius(6),
								s.Align(s.Center), s.Justify(s.Center),
								s.Background(accent.Alpha(0.12)), s.NoShrink(true),
							).Children(func() {
								ui.Text(fmt.Sprintf(zhEn("已选 %d 张", "%d selected"), n)).Style(
									s.FontSize(11.5), s.FontWeight(600), s.TextColor(accent), s.SingleLine(true),
								)
							})
							ui.ButtonBase().Style(
								s.Height(22), s.Padding(0, 8), s.Radius(5),
								s.Align(s.Center), s.Justify(s.Center),
								s.TextColor(tk.TextTertiary), s.Cursor(s.CursorPointer),
								s.Hover(s.Background(tk.FillTertiary), s.TextColor(tk.TextSecondary)),
							).OnClick(func() {
								selected = nil
								refresh()
							}).Children(func() {
								ui.Text(zhEn("取消选择", "Clear")).Style(s.FontSize(11.5), s.FontWeight(500), s.SingleLine(true))
							})
						})
					})

					ui.Box().Style(s.Grow(1))

					needTwo := func() bool { rev.Get(); return len(selected) < 2 }
					pillBtn(lucide.Rows3(), tr(i18n.JoinDown), "", needTwo, func() { act.joinImages(slices.Clone(selected), false) })
					pillBtn(lucide.Columns3(), tr(i18n.JoinAcross), "", needTwo, func() { act.joinImages(slices.Clone(selected), true) })
					vDivider()
					primaryBtn(lucide.LayoutGrid(), tr(i18n.Arrange), "", needTwo, func() { act.openCollage(slices.Clone(selected)) })
				})
			})
		})
	}
	return view, refresh
}
