package pin

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
)

const (
	// Matches capture overlay PixPin toolbar geometry (40px bar, 28x28 buttons, 15px icons)
	// with completely transparent headroom so overlay.Tooltip renders identically without clipping.
	pinBarPillH  = 40
	pinBarPadX   = 44
	pinBarPadY   = 42
	pinBarWinH   = pinBarPillH + pinBarPadY*2
	pinBarGap    = 8
	pinHideDelay = 240 * time.Millisecond
)

func (p *Pin) toolbarPillWidth(selMode bool) int {
	if selMode {
		w := 16 + 62 + 3 // padding + Copy pill + gap
		if p.cb.OnTranslateText != nil {
			w += 31
		}
		w += 11 + 4*31 + 11 + 31 + 6 // div + 4 marks + div + cancel + slack
		return w
	}
	count := 1 // close
	divs := 1
	if p.cb.OnEdit != nil {
		count++
	}
	if p.ocrLines != nil && len(p.ocrLines.Peek()) > 0 {
		count++
	}
	if p.marks != nil && len(p.marks.Peek()) > 0 {
		count++
	}
	if p.cb.OnOCR != nil {
		count++
	}
	if p.cb.OnTranslate != nil {
		count++
	}
	// RotateCW + FlipH + Compare are always shown regardless of pin size/rotation.
	count += 3
	divs++
	if p.cb.OnSave != nil {
		count++
	}
	if p.cb.OnCopy != nil {
		count++
	}
	return 16 + count*31 + divs*11 + 6
}

func (p *Pin) toolbarWidth(selMode bool) int {
	return p.toolbarPillWidth(selMode) + pinBarPadX*2
}

func (p *Pin) computeToolbarBounds(selMode bool) mygo.Rectangle {
	w := p.toolbarWidth(selMode)
	h := pinBarWinH
	if p.win == nil {
		return mygo.Rectangle{Width: w, Height: h}
	}
	b := p.win.Bounds()
	d := mygo.Screen.DisplayNearestPoint(mygo.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2})
	area := d.WorkArea
	if area.Width <= 0 || area.Height <= 0 {
		area = d.Bounds
	}
	pillW := p.toolbarPillWidth(selMode)
	pillX := b.X + (b.Width-pillW)/2
	if area.Width > 0 {
		if pillX+pillW > area.X+area.Width-8 {
			pillX = area.X + area.Width - pillW - 8
		}
		if pillX < area.X+8 {
			pillX = area.X + 8
		}
	}
	// Position the visual pill 8px below the pin (falling back 8px above),
	// shifting window origin by the transparent headroom padding.
	pillY := b.Y + b.Height + pinBarGap
	if area.Height > 0 && pillY+pinBarPillH > area.Y+area.Height-8 {
		above := b.Y - pinBarPillH - pinBarGap
		if above >= area.Y+8 {
			pillY = above
		} else {
			pillY = area.Y + area.Height - pinBarPillH - 10
		}
	}
	return mygo.Rectangle{
		X:      pillX - pinBarPadX,
		Y:      pillY - pinBarPadY,
		Width:  w,
		Height: h,
	}
}

func (p *Pin) ensureToolbarWindow() *mygo.Window {
	p.mu.Lock()
	if p.closed || p.win == nil {
		p.mu.Unlock()
		return nil
	}
	if p.barWin != nil {
		bw := p.barWin
		p.mu.Unlock()
		return bw
	}
	follow := p.followSpaces
	p.mu.Unlock()

	bounds := p.computeToolbarBounds(false)
	bw := mygo.NewWindow(mygo.WindowOptions{
		Title:             "Kairo Pin Toolbar",
		Width:             bounds.Width,
		Height:            bounds.Height,
		Position:          &mygo.Point{X: bounds.X, Y: bounds.Y},
		Frameless:         true,
		Transparent:       true,
		Panel:             true,
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		Hidden:            true,
		BackgroundColor:   "#00000000",
		Content:           ui.View(p.toolbarView),
	})
	bridge.ConfigureFloatingOverlayWindow(bw.NativeHandle(), follow)

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		bw.Close()
		return nil
	}
	p.barWin = bw
	p.mu.Unlock()
	return bw
}

func (p *Pin) cancelHideToolbarLocked() {
	if p.hideTimer != nil {
		p.hideTimer.Stop()
		p.hideTimer = nil
	}
}

func (p *Pin) scheduleHideToolbar() {
	p.mu.Lock()
	p.cancelHideToolbarLocked()
	p.hideTimer = time.AfterFunc(pinHideDelay, func() {
		mygo.RunOnMain(func() {
			p.syncToolbar()
		})
	})
	p.mu.Unlock()
}

func (p *Pin) setPinHovered(inside bool) {
	p.mu.Lock()
	if p.clickThrough {
		p.pinHovered = false
		p.cancelHideToolbarLocked()
		p.mu.Unlock()
		return
	}
	p.pinHovered = inside
	if inside {
		p.cancelHideToolbarLocked()
	}
	p.mu.Unlock()
	if inside {
		p.syncToolbar()
	} else {
		p.scheduleHideToolbar()
	}
}

func (p *Pin) setBarHovered(inside bool) {
	p.mu.Lock()
	p.barHovered = inside
	if inside {
		p.cancelHideToolbarLocked()
	}
	p.mu.Unlock()
	if !inside {
		p.scheduleHideToolbar()
	}
}

func (p *Pin) toggleToolbarPinned() {
	p.mu.Lock()
	p.toolbarPinned = !p.toolbarPinned
	p.cancelHideToolbarLocked()
	p.mu.Unlock()
	p.syncToolbar()
}

func (p *Pin) detachToolbarWindow(bw *mygo.Window) {
	if p == nil || bw == nil || p.win == nil {
		return
	}
	bridge.RemoveChildWindow(p.win.NativeHandle(), bw.NativeHandle())
}

func (p *Pin) hideToolbarNow() {
	p.mu.Lock()
	p.cancelHideToolbarLocked()
	bw := p.barWin
	p.mu.Unlock()
	if bw != nil {
		p.detachToolbarWindow(bw)
		bw.Hide()
	}
}

func (p *Pin) closeToolbarWindow() {
	p.mu.Lock()
	p.cancelHideToolbarLocked()
	bw := p.barWin
	p.barWin = nil
	p.mu.Unlock()
	if bw != nil {
		p.detachToolbarWindow(bw)
		bw.Close()
	}
}

func (p *Pin) refreshToolbar() {
	if p == nil {
		return
	}
	p.mu.Lock()
	bw := p.barWin
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return
	}
	if bw != nil {
		bw.Update(func() {
			if p.barRev != nil {
				p.barRev.Set(p.barRev.Peek() + 1)
			}
		})
	}
	p.syncToolbar()
}

func (p *Pin) syncToolbar() {
	if p == nil {
		return
	}
	p.mu.Lock()
	closed := p.closed || p.hidden || p.collapsed || p.clickThrough || p.win == nil
	wantHover := p.pinHovered || p.barHovered || p.toolbarPinned
	bw := p.barWin
	p.mu.Unlock()

	if closed {
		if bw != nil {
			p.detachToolbarWindow(bw)
			bw.Hide()
		}
		return
	}
	selMode := p.selectionMenuOpen != nil && p.selection != nil && p.selectionMenuOpen.Peek() && !p.selection.Peek().Empty()
	if !wantHover && !selMode {
		if bw != nil {
			p.detachToolbarWindow(bw)
			bw.Hide()
		}
		return
	}
	created := false
	if bw == nil {
		bw = p.ensureToolbarWindow()
		if bw == nil {
			return
		}
		created = true
	}
	bounds := p.computeToolbarBounds(selMode)
	if created || !bw.IsVisible() || bw.Bounds() != bounds {
		bw.SetBounds(bounds)
	}
	if !bw.IsVisible() {
		bw.Show()
		if p.win != nil {
			bridge.AddChildWindowAbove(p.win.NativeHandle(), bw.NativeHandle())
		}
	}
}

func (p *Pin) repositionToolbarIfVisible() {
	if p == nil {
		return
	}
	p.mu.Lock()
	bw := p.barWin
	closed := p.closed || p.hidden || p.collapsed || p.clickThrough || p.win == nil
	p.mu.Unlock()
	if closed || bw == nil || !bw.IsVisible() {
		return
	}
	selMode := p.selectionMenuOpen != nil && p.selection != nil && p.selectionMenuOpen.Peek() && !p.selection.Peek().Empty()
	bounds := p.computeToolbarBounds(selMode)
	// Attached child window already moves in lockstep with `p.win` in
	// WindowServer; only adjust bounds when edge clamping or resize changed it.
	if bw.Bounds() != bounds {
		bw.SetBounds(bounds)
	}
}

func (p *Pin) runOnPinWindow(fn func()) {
	if p == nil {
		return
	}
	p.mu.Lock()
	win := p.win
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return
	}
	if win != nil {
		win.Update(fn)
	} else {
		fn()
	}
}

func (p *Pin) toolbarView() {
	theme.Apply()
	// Clear the window theme background to truly transparent so only the floating
	// PixPin pill and its native overlay.Tooltip are painted.
	ctx := ui.Current()
	th := *ctx.Theme()
	th.Background = s.Transparent
	ctx.SetTheme(&th)

	p.ensureSignals()

	ui.Box().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Background(s.Transparent),
		s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.DynamicOn(p.barRev.Get, func(_ int) {
			selMode := p.selectionMenuOpen.Peek() && !p.selection.Peek().Empty()
			tr := p.manager.tr
			tk := theme.TokensOf()

			// Pixel-identical to capture/pixpin_style.go pixpinPalette.
			barBg := s.RGB(255, 255, 255)
			barRim := s.RGBA(15, 23, 42, 0.10)
			fg := s.Hex("#1E293B")
			hoverBg := s.Hex("#F1F5F9")
			pressedBg := s.Hex("#E2E8F0")
			divCol := s.Hex("#E2E8F0")
			accentFg := s.Hex("#2B7CFF")
			accentBg := s.Hex("#EEF5FF")
			accentHover := s.Hex("#DCEBFF")
			copyFg := s.Hex("#087D50")
			copyBg := s.Hex("#E8F8EF")
			copyHover := s.Hex("#D4F2E1")
			darkPillBg := s.Hex("#18181B")
			darkPillFg := s.RGB(255, 255, 255)
			dangerFg := s.Hex("#E5484D")
			barShadow := s.Shadow(
				s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(15, 23, 42, 0.16)},
				s.BoxShadow{Y: 2, Blur: 6, Color: s.RGBA(15, 23, 42, 0.08)},
			)
			if tk.Dark {
				barBg = s.Hex("#1E222B")
				barRim = s.RGBA(255, 255, 255, 0.12)
				fg = s.Hex("#F1F5F9")
				hoverBg = s.RGBA(255, 255, 255, 0.08)
				pressedBg = s.RGBA(255, 255, 255, 0.14)
				divCol = s.RGBA(255, 255, 255, 0.13)
				accentFg = s.Hex("#7CC0FF")
				accentBg = s.RGBA(43, 124, 255, 0.22)
				accentHover = s.RGBA(43, 124, 255, 0.30)
				copyFg = s.Hex("#6EE7B7")
				copyBg = s.RGBA(16, 185, 129, 0.18)
				copyHover = s.RGBA(16, 185, 129, 0.26)
				darkPillBg = s.Hex("#F4F4F5")
				darkPillFg = s.Hex("#09090B")
				dangerFg = s.Hex("#FF777E")
				barShadow = s.Shadow(
					s.BoxShadow{Y: 8, Blur: 26, Color: s.RGBA(0, 0, 0, 0.48)},
					s.BoxShadow{Y: 2, Blur: 6, Color: s.RGBA(0, 0, 0, 0.26)},
				)
			}

			vDiv := func() {
				ui.Box().Style(s.Width(1), s.Height(16), s.Background(divCol), s.Margin(0, 3), s.NoShrink(true))
			}

			pinToolBtn := func(svg *ui.SVG, label string, tintBg, tintHover, tintFg s.Color, onClick func()) {
				b := ui.ButtonBase().Label(label).Style(
					s.Width(28), s.Height(28), s.Radius(7),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					s.Background(tintBg), s.TextColor(tintFg), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(tintHover)),
					s.Pressed(s.Background(pressedBg), s.Scale(0.94)),
				).OnClick(onClick).Children(func() {
					ui.Icon(svg).Style(s.FontSize(15))
				})
				overlay.Tooltip(b, label, overlay.TooltipProps{Placement: overlay.Bottom})
			}

			ui.Row().Style(
				s.Height(pinBarPillH), s.Padding(0, 7), s.Gap(3), s.Radius(11),
				s.Align(s.Center), s.Background(barBg),
				s.BorderWidth(1), s.BorderColor(barRim), barShadow,
				s.Cursor(s.CursorDefault),
			).OnHover(func(inside bool) {
				p.setBarHovered(inside)
			}).Children(func() {
				if selMode {
					if p.cb.OnCopyText != nil {
						cb := ui.ButtonBase().Label(tr(i18n.PinCopyText)).Style(
							s.Height(28), s.Padding(0, 10), s.Radius(7), s.Gap(5),
							s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
							s.Background(darkPillBg), s.TextColor(darkPillFg), s.Cursor(s.CursorPointer),
							s.Pressed(s.Scale(0.96)),
						).OnClick(func() {
							p.runOnPinWindow(func() {
								if txt := selectedOCRText(p.ocrLines.Peek(), p.selection.Peek()); txt != "" {
									p.cb.OnCopyText(txt)
								}
								p.clearTextSelection()
							})
						}).Children(func() {
							ui.Icon(lucide.Copy()).Style(s.FontSize(13))
							ui.Text(tr(i18n.PanelCopy)).Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true))
						})
						overlay.Tooltip(cb, tr(i18n.PinCopyText), overlay.TooltipProps{Placement: overlay.Bottom})
					}
					if p.cb.OnTranslateText != nil {
						pinToolBtn(lucide.Languages(), tr(i18n.PinTranslate), s.Transparent, hoverBg, fg, func() {
							p.runOnPinWindow(func() {
								if txt := selectedOCRText(p.ocrLines.Peek(), p.selection.Peek()); txt != "" {
									p.cb.OnTranslateText(txt)
								}
								p.clearTextSelection()
							})
						})
					}
					vDiv()
					pinToolBtn(lucide.Highlighter(), tr(i18n.PinMarkHighlight), s.Transparent, hoverBg, s.Hex("#D97706"), func() {
						p.runOnPinWindow(func() { p.addTextMark(MarkHighlight) })
					})
					pinToolBtn(lucide.Waves(), tr(i18n.PinMarkWavy), s.Transparent, hoverBg, s.Hex("#E11D48"), func() {
						p.runOnPinWindow(func() { p.addTextMark(MarkWavy) })
					})
					pinToolBtn(lucide.Underline(), tr(i18n.PinMarkUnderline), s.Transparent, hoverBg, s.Hex("#2563EB"), func() {
						p.runOnPinWindow(func() { p.addTextMark(MarkUnderline) })
					})
					pinToolBtn(lucide.Strikethrough(), tr(i18n.PinMarkStrike), s.Transparent, hoverBg, fg, func() {
						p.runOnPinWindow(func() { p.addTextMark(MarkStrike) })
					})
					vDiv()
					pinToolBtn(lucide.X(), tr(i18n.ActionCancel), s.Transparent, hoverBg, tk.TextTertiary, func() {
						p.runOnPinWindow(p.clearTextSelection)
					})
					return
				}

				// Full Pin Quick Toolbar — identical visual language & tooltips to Capture Overlay toolbar.
				if p.cb.OnEdit != nil {
					pinToolBtn(lucide.Pencil(), tr(i18n.EditImage), accentBg, accentHover, accentFg, func() { p.cb.OnEdit(p.RenderedImage()) })
				}
				if len(p.ocrLines.Peek()) > 0 {
					tBg, tHover, tFg := s.Transparent, hoverBg, fg
					if p.textEnabled.Peek() {
						tBg, tHover, tFg = accentBg, accentHover, accentFg
					}
					pinToolBtn(lucide.TextCursor(), tr(i18n.PinTextReady), tBg, tHover, tFg, func() {
						p.runOnPinWindow(func() {
							next := !p.textEnabled.Peek()
							p.textEnabled.Set(next)
							if !next {
								p.clearTextSelection()
							}
						})
						p.refreshToolbar()
					})
				}
				if len(p.marks.Peek()) > 0 {
					pinToolBtn(lucide.Undo2(), tr(i18n.ToolUndo), s.Transparent, hoverBg, fg, func() {
						p.runOnPinWindow(p.undoTextMark)
					})
				}
				if p.cb.OnOCR != nil {
					pinToolBtn(lucide.ScanText(), tr(i18n.PinOCR), s.Transparent, hoverBg, fg, func() { p.cb.OnOCR(p.Image()) })
				}
				if p.cb.OnTranslate != nil {
					pinToolBtn(lucide.Languages(), tr(i18n.PinTranslate), s.Transparent, hoverBg, fg, func() { p.cb.OnTranslate(p.Image()) })
				}
				vDiv()
				pinToolBtn(lucide.RotateCw(), tr(i18n.PinRotateCW), s.Transparent, hoverBg, fg, p.RotateCW)
				pinToolBtn(lucide.FlipHorizontal2(), tr(i18n.PinFlipH), s.Transparent, hoverBg, fg, p.FlipH)
				pinToolBtn(lucide.Eye(), tr(i18n.PinCompare), s.Transparent, hoverBg, fg, p.toggleCompare)
				vDiv()
				if p.cb.OnSave != nil {
					pinToolBtn(lucide.Download(), tr(i18n.ActionSave), s.Transparent, hoverBg, fg, func() { p.cb.OnSave(p.RenderedImage()) })
				}
				if p.cb.OnCopy != nil {
					pinToolBtn(lucide.Copy(), tr(i18n.ActionCopy), copyBg, copyHover, copyFg, func() { p.cb.OnCopy(p.RenderedImage()) })
				}
				pinToolBtn(lucide.X(), tr(i18n.PinClose), s.Transparent, hoverBg, dangerFg, p.Close)
			})
		})
	})
}
