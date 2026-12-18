package capture

import (
	"context"
	"fmt"
	"image"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
)

// Require motion followed by a stable frame before sending another step.
// A stationary end, continuous animation or uncertain stitch returns to manual.
type scrollPilot struct {
	waiting, moved bool
	ticks          int
}

func (p *scrollPilot) observe(duplicate bool, err error) (step, stop bool) {
	if err != nil {
		return false, true
	}
	if !p.waiting {
		p.waiting = true
		return true, false
	}
	p.ticks++
	if duplicate && p.moved {
		p.moved = false
		p.ticks = 0
		return true, false
	}
	p.moved = p.moved || !duplicate
	return false, p.ticks >= 6
}

// Only the compact controls take input. ScreenCaptureKit excludes both
// the controls and the four click-through border panels.
func (o *Overlay) startScroll(rect ui.Rect, sel Selection, across bool) {
	if o.callbacks.OnScrollStart != nil {
		o.callbacks.OnScrollStart(o)
	}
	ctx, cancel := context.WithCancel(context.Background())
	finish := make(chan bool, 1)
	commands := make(chan seamCommand, 1)
	var frozen atomic.Bool
	var busy bool // Main thread: one review command at a time.
	preview := ui.NewSignal[*seamSnapshot](nil)
	canReview := ui.NewSignal(false)
	var auto atomic.Pointer[scrollPilot]
	direction := i18n.ToolScrollCapturing
	baseHeight := sel.Rect.Height
	if across {
		baseHeight = sel.Rect.Width
		direction = i18n.ScrollRight
	}
	status := ui.NewSignal(o.textNow(direction))
	height := ui.NewSignal(baseHeight)
	complete := func(edit bool) {
		if !busy && height.Peek() > baseHeight {
			busy = true
			frozen.Store(true)
			auto.Store(nil)
			select {
			case finish <- edit:
			default:
			}
		}
	}
	accept := func() { complete(false) }
	b := sel.DisplayBounds
	x, y := b.X+float64(rect.X+rect.W/2), b.Y+float64(rect.Y+rect.H/2)
	target, canAuto := o.snapper.Hit(Point{X: x, Y: y}, 0)
	canAuto = canAuto && target.WindowID > 0
	canEdit := o.callbacks.OnEdit != nil
	barWidth, barHeight, stacked := scrollCompactSize(rect.W, float32(b.Width), canAuto, canEdit)
	dx, dy := 0, min(180, max(24, int(rect.H/4)))
	if across {
		dx, dy = min(180, max(24, int(rect.W/4))), 0
	}
	enabled := ui.NewSignal(false)
	alertText := ui.NewSignal("")
	send := func(cmd seamCommand) {
		if busy {
			return
		}
		busy = true
		frozen.Store(true)
		auto.Store(nil)
		enabled.Set(false)
		commands <- cmd
	}
	toggle := func() {
		if busy || frozen.Load() {
			return
		}
		if enabled.Peek() {
			auto.Store(nil)
		} else {
			auto.Store(&scrollPilot{})
		}
		enabled.Set(!enabled.Peek())
	}
	boundsRect := func(w, h int) mygo.Rectangle {
		p := scrollBarBoundsFor(rect, float32(b.Width), float32(b.Height), float32(w), float32(h))
		return mygo.Rectangle{X: int(b.X) + int(p.X), Y: int(b.Y) + int(p.Y), Width: w, Height: h}
	}
	compact := boundsRect(barWidth, barHeight)
	noticeWidth := max(barWidth, min(360, max(220, int(b.Width)-16)))
	compactNotice := boundsRect(noticeWidth, barHeight+30)
	expW := min(580, max(360, int(b.Width)-16))
	expH := min(324, max(240, int(b.Height)-16))
	expanded := boundsRect(expW, expH)
	currentCompact := func(hasNotice bool) mygo.Rectangle {
		if !stacked && hasNotice {
			return compactNotice
		}
		return compact
	}
	// Remove the full-screen renderer completely: a transparent MyGo clear
	// can be composited as white on macOS. Only four native strips remain.
	bridge.ShowScrollOutline(o.win.NativeHandle(), float64(rect.X), float64(rect.Y), float64(rect.W), float64(rect.H))
	o.win.Hide()
	bar := mygo.NewWindow(mygo.WindowOptions{
		Title: "Kairo Scroll", Width: compact.Width, Height: compact.Height, Hidden: true, Panel: true,
		Position:  &mygo.Point{X: compact.X, Y: compact.Y},
		Frameless: true, Transparent: true, DisableResize: true, BackgroundColor: "#00000000",
		Content: ui.View(func() {
			theme.Apply()
			ui.Shortcut(0, ui.KeyEscape, o.finishCancel)
			ui.Shortcut(0, ui.KeyEnter, accept)
			scrollBarView(scrollBarProps{
				tr:         o.textNow,
				across:     across,
				stacked:    stacked,
				canAuto:    canAuto,
				canEdit:    canEdit,
				baseHeight: baseHeight,
				status:     status,
				height:     height,
				enabled:    enabled,
				alertText:  alertText,
				canReview:  canReview,
				preview:    preview,
				onToggle:   toggle,
				onSeam:     send,
				onCancel:   o.finishCancel,
				onEdit:     func() { complete(true) },
				onFinish:   accept,
			})
		}),
	})
	o.mu.Lock()
	o.scrollCancel, o.scrollBar = cancel, bar
	o.mu.Unlock()
	bridge.ConfigureOverlayWindow(bar.NativeHandle())
	bar.Show()
	bar.Focus()
	go func() {
		stitch := NewStitcher(StitchOptions{MinOverlap: max(1, baseHeight/4), Bidirectional: true, ReviewSeam: true})
		orient := func(img *image.NRGBA) *image.NRGBA {
			if across {
				return transpose(img)
			}
			return img
		}
		_, err := stitch.Add(orient(sel.Image))
		ticker := time.NewTicker(180 * time.Millisecond)
		defer ticker.Stop()
		var lastMsg string
		var lastHeight int
		var reviewing bool
		column := stitch.Width() / 2
		var notice i18n.Key
		pause := func(pilot *scrollPilot, reason i18n.Key) {
			if pilot == nil || !auto.CompareAndSwap(pilot, nil) {
				return
			}
			notice = reason
			bar.Update(func() {
				if ctx.Err() == nil && auto.Load() == nil {
					enabled.Set(false)
				}
			})
		}
		for {
			messageID := direction
			tick := ticker.C
			switch err {
			case ErrStitchMaxFrames, ErrStitchMaxHeight:
				messageID, tick = i18n.ToolScrollLimit, nil
			case ErrStitchNoOverlap:
				messageID = i18n.ToolScrollMiss
			case ErrStitchAmbiguous:
				messageID = i18n.ScrollAmbiguous
			case nil:
				if notice != "" {
					messageID = notice
				}
			default:
				messageID = i18n.PanelCaptureFailed
			}
			h := stitch.Height()
			available := stitch.review != nil
			if reviewing {
				tick = nil
				if available {
					h += stitch.review.delta
				}
			}
			msg := o.textNow(messageID)
			warnMsg := ""
			if reviewing {
				msg = o.textNow(i18n.InspectSeam)
			} else if messageID != direction {
				warnMsg = msg
			}
			if lastMsg != msg || lastHeight != h {
				lastMsg, lastHeight = msg, h
				bar.Update(func() {
					if ctx.Err() == nil {
						prevWarn := alertText.Peek() != ""
						status.Set(msg)
						alertText.Set(warnMsg)
						height.Set(h)
						canReview.Set(available)
						if preview.Peek() == nil && prevWarn != (warnMsg != "") {
							bar.SetBounds(currentCompact(warnMsg != ""))
						}
					}
				})
			}
			select {
			case <-ctx.Done():
				return
			case cmd := <-commands:
				var snap *seamSnapshot
				reviewing = !cmd.resume
				if cmd.resume || cmd.undo {
					stitch.resolveSeam(cmd.undo)
					err, notice = nil, ""
				}
				if reviewing {
					snap = &seamSnapshot{}
					if r := stitch.review; r != nil {
						column = min(stitch.Width(), max(0, column+cmd.move))
						if cmd.reset {
							stitch.adjustSeam(0)
						} else {
							stitch.adjustSeam(r.delta + cmd.adjust)
						}
						snap.delta = r.delta
						snap.image = stitch.seamPreview(across, column)
					}
				}
				newHeight := stitch.Height()
				if snap != nil {
					newHeight += snap.delta
				}
				hasJoin := stitch.review != nil
				bar.Update(func() {
					if ctx.Err() != nil {
						return
					}
					if snap == nil {
						alertText.Set("")
						bar.SetBounds(currentCompact(false))
						frozen.Store(false)
					} else if preview.Peek() == nil {
						alertText.Set("")
						bar.SetBounds(expanded)
					}
					canReview.Set(hasJoin)
					height.Set(newHeight)
					preview.Set(snap)
					busy = false
				})
			case edit := <-finish:
				if stitch.FrameCount() < 2 {
					continue
				}
				stitch.resolveSeam(false)
				area := Selection{DisplayID: sel.DisplayID, DisplayBounds: sel.DisplayBounds, ScaleFactor: sel.ScaleFactor, Rect: sel.Rect}
				sel.Image = orient(stitch.Image())
				sel.Rect.Width, sel.Rect.Height = sel.Image.Rect.Dx(), sel.Image.Rect.Dy()
				mygo.RunOnMain(func() {
					if ctx.Err() != nil {
						return
					}
					if o.callbacks.OnArea != nil {
						o.callbacks.OnArea(area)
					}
					o.Close()
					if edit && o.callbacks.OnEdit != nil {
						o.callbacks.OnEdit(sel)
					} else if o.callbacks.OnLongCapture != nil {
						o.callbacks.OnLongCapture(sel)
					}
				})
				return
			case <-tick:
				if frozen.Load() {
					continue
				}
				pilot := auto.Load()
				fresh, captureErr := bridge.CaptureDisplayWithoutKairo(ctx, sel.DisplayID)
				if ctx.Err() != nil {
					return
				}
				if captureErr != nil {
					pause(pilot, i18n.AutoPaused)
					err = captureErr
					continue
				}
				if fresh.ScaleFactor != sel.ScaleFactor || fresh.Width() != o.mapper.FrameWidth || fresh.Height() != o.mapper.FrameHeight {
					pause(pilot, i18n.AutoPaused)
					err = ErrStitchSizeMismatch
					continue
				}
				crop, cropErr := CropPhysical(fresh.Image, sel.Rect)
				if cropErr != nil {
					pause(pilot, i18n.AutoPaused)
					err = cropErr
					continue
				}
				var result StitchAddResult
				if frozen.Load() {
					continue
				}
				result, err = stitch.Add(orient(crop))
				if pilot == nil || auto.Load() != pilot {
					if result.Offset != 0 {
						notice = ""
					}
					continue
				}
				notice = ""
				step, stop := pilot.observe(result.Duplicate, err)
				if stop || result.Offset < 0 || result.FrameCount >= DefaultStitchMaxFrames || result.Height >= DefaultStitchMaxHeight {
					pause(pilot, i18n.AutoPaused)
					continue
				}
				if step {
					// Dispatch off the main UI thread so micro-stepped scroll delivery
					// never stalls clicking Pause or Cancel.
					if ctx.Err() != nil || auto.Load() != pilot {
						continue
					}
					if !bridge.ScrollStep(uint32(target.WindowID), x, y, -dx, -dy) {
						if ctx.Err() == nil && auto.Load() == pilot {
							pause(pilot, i18n.AutoUnavailable)
						}
					}
				}
			}
		}
	}()
}

func transpose(src *image.NRGBA) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, src.Rect.Dy(), src.Rect.Dx()))
	for y := 0; y < src.Rect.Dy(); y++ {
		for x := 0; x < src.Rect.Dx(); x++ {
			a, b := y*src.Stride+4*x, x*dst.Stride+4*y
			copy(dst.Pix[b:b+4], src.Pix[a:a+4])
		}
	}
	return dst
}

type scrollBarProps struct {
	tr         func(i18n.Key) string
	across     bool
	stacked    bool
	canAuto    bool
	canEdit    bool
	baseHeight int
	status     *ui.Signal[string]
	height     *ui.Signal[int]
	enabled    *ui.Signal[bool]
	alertText  *ui.Signal[string]
	canReview  *ui.Signal[bool]
	preview    *ui.Signal[*seamSnapshot]
	onToggle   func()
	onSeam     func(seamCommand)
	onCancel   func()
	onEdit     func()
	onFinish   func()
}

// scrollBarView renders the compact floating scroll-capture toolbar.
// In-window tooltips are intentionally omitted because the 44px panel would
// clamp them directly over the action icons.
func scrollBarView(p scrollBarProps) {
	tk := theme.TokensOf()
	barBg := s.RGB(255, 255, 255)
	barRim := s.Hex("#D9E0EA")
	idlePillBg := s.Hex("#182234").Alpha(0.055)
	if tk.Dark {
		barBg = s.Hex("#181E29")
		barRim = s.Hex("#465064")
		idlePillBg = s.Hex("#F5F7FC").Alpha(0.08)
	}
	vDivider := func() {
		ui.Box().Style(s.Width(1), s.Height(18), s.Background(tk.Split), s.Margin(0, 2), s.NoShrink(true))
	}
	scrollIconBtn := func(svg *ui.SVG, key i18n.Key, active bool, disabled func() bool, onClick func()) {
		title := p.tr(key)
		btn := ui.ButtonBase().Label(title).Style(
			s.Width(28), s.Height(28), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			toolbarButtonStyle(tk.Dark, key, active),
		).OnClick(onClick)
		if disabled != nil {
			btn.Disabled(disabled)
		}
		btn.Children(func() { ui.Icon(svg).Style(s.FontSize(15)) })
	}
	scrollAutoBtn := func(svg *ui.SVG, key i18n.Key, active bool) {
		title := p.tr(key)
		baseStyle := toolbarButtonStyle(tk.Dark, key, active)
		if !active {
			baseStyle = s.Of(baseStyle, s.Background(idlePillBg))
		}
		btn := ui.ButtonBase().Label(title).Style(
			s.Direction(s.Horizontal), s.Height(28), s.Padding(0, 9), s.Gap(5), s.Radius(7),
			s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			baseStyle,
		).OnClick(p.onToggle)
		btn.Children(func() {
			ui.Icon(svg).Style(s.FontSize(13.5), s.NoShrink(true))
			ui.Text(title).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true), s.NoShrink(true))
		})
	}
	actionControls := func() {
		ui.Show(func() bool { return p.preview.Get() == nil }, func() {
			if p.canAuto {
				ui.DynamicOn(p.enabled.Get, func(running bool) {
					if running {
						scrollAutoBtn(lucide.SquareStop(), i18n.PauseScroll, true)
					} else {
						scrollAutoBtn(lucide.CirclePlay(), i18n.AutoScroll, false)
					}
				})
			}
			scrollIconBtn(lucide.SlidersHorizontal(), i18n.InspectSeam, false, func() bool { return !p.canReview.Get() }, func() { p.onSeam(seamCommand{}) })
			vDivider()
		})
		scrollIconBtn(lucide.X(), i18n.ActionCancel, false, nil, p.onCancel)
		if p.canEdit {
			scrollIconBtn(lucide.Crop(), i18n.EditFirst, false, func() bool { return p.height.Get() <= p.baseHeight }, p.onEdit)
		}
		captureIconTextButton(lucide.Check(), p.tr(i18n.ToolScrollFinish), action.Primary, func() bool { return p.height.Get() <= p.baseHeight }, p.onFinish)
	}
	statusDot := func() {
		dotColor := s.Hex("#10B981")
		if p.alertText.Get() != "" {
			dotColor = s.Hex("#F59E0B")
		} else if p.preview.Get() != nil {
			dotColor = s.Hex("#007AFF")
		}
		ui.Box().Style(s.Width(7), s.Height(7), s.Radius(3.5), s.Background(dotColor), s.NoShrink(true))
	}
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Background(barBg), s.Radius(12), s.Overflow(s.Clip),
		s.BorderWidth(1), s.BorderColor(barRim),
	).Children(func() {
		// Optional alert banner in single-row mode when a warning/pause notice is active.
		ui.Show(func() bool { return !p.stacked && p.preview.Get() == nil && p.alertText.Get() != "" }, func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Height(28), s.Align(s.Center), s.Padding(0, 10), s.Gap(6),
				s.Radius(11, 11, 0, 0),
				s.Background(s.Hex("#F59E0B").Alpha(0.10)),
			).Children(func() {
				ui.Icon(lucide.AlertCircle()).Style(s.FontSize(12), s.TextColor(s.Hex("#D97706")), s.NoShrink(true))
				ui.Text(p.alertText).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.SingleLine(true), s.TextColor(tk.Text))
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split))
		})
		if p.stacked {
			ui.Show(func() bool { return p.preview.Get() == nil }, func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Align(s.Center), s.Padding(0, 10), s.Gap(6)).Children(func() {
					ui.Dynamic(statusDot)
					ui.Text(p.status).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11.5), s.SingleLine(true), s.TextColor(tk.TextSecondary))
					ui.Text(func() string {
						if p.across {
							return fmt.Sprintf("W %d px", p.height.Get())
						}
						return fmt.Sprintf("%d px", p.height.Get())
					}).Style(s.FontSize(11), s.FontWeight(600), s.SingleLine(true), s.TextColor(tk.Text), s.NoShrink(true))
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split))
				ui.Row().Style(s.Width(s.Fill), s.Height(41), s.Align(s.Center), s.Padding(0, 8), s.Gap(4)).Children(func() {
					ui.Box().Style(s.Grow(1))
					actionControls()
					ui.Box().Style(s.Grow(1))
				})
			}, func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(42), s.Align(s.Center), s.Padding(0, 10), s.Gap(6)).Children(func() {
					ui.Dynamic(statusDot)
					ui.Text(p.status).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.FontWeight(500), s.SingleLine(true), s.TextColor(tk.Text))
					ui.Textf("%d px", p.height).Style(s.FontSize(11), s.TextColor(tk.TextSecondary), s.NoShrink(true))
					actionControls()
				})
			})
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Height(42), s.Align(s.Center), s.Padding(0, 10), s.Gap(5)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Dynamic(statusDot)
					ui.Text(func() string {
						if p.preview.Get() != nil {
							return p.status.Get()
						}
						if p.across {
							return fmt.Sprintf("W %d px", p.height.Get())
						}
						return fmt.Sprintf("%d px", p.height.Get())
					}).Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true), s.TextColor(tk.Text))
				})
				actionControls()
			})
		}
		ui.DynamicOn(p.preview.Get, func(snap *seamSnapshot) {
			if snap != nil {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split))
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() { seamPanel(p.tr, p.across, snap, p.onSeam) })
			}
		})
	})
}
