package intel

import (
	"context"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"golang.org/x/image/draw"

	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/layout"
	"github.com/xkrfer/kairo/internal/loader"
)

// Keep only the last rendered input, even when its first recognition failed.
// Earlier excerpts stay as text in both layouts. Never split user text on a
// separator: a captured document can contain the separator itself.
type ocrInput struct {
	image                     *image.NRGBA
	beforeMerged, beforeLines string
}

type OCREngine struct {
	ID, Label string
	Endpoint  string
	Local     bool
}

// RetryOCR runs on the UI thread. Preserve the previous result until a
// complete replacement arrives, even for a streaming model.
func (p *ResultPanel) RetryOCR(parent context.Context, img *image.NRGBA) (context.Context, uint64) {
	input := p.ocrInput.Peek()
	if input == nil || input.image != img || !p.ocrMode.Peek() {
		return nil, 0
	}
	ctx, cancel := context.WithCancel(parent)
	gen := p.begin(cancel)
	if !p.resetOutput(gen, p.output.value()) {
		cancel()
		return nil, 0
	}
	return ctx, gen
}

func (p *ResultPanel) SetOCRText(gen uint64, engine, text string) {
	p.win.Update(func() { p.replaceOCRText(gen, engine, text) })
}

func (p *ResultPanel) replaceOCRText(gen uint64, engine, text string) {
	input := p.ocrInput.Peek()
	if input == nil || strings.TrimSpace(text) == "" || !p.collect(gen) {
		return
	}
	p.clearLayout()
	p.barcodes.Set(nil)
	p.ocrEngine.Set(engine)
	p.mergedText = joinExcerpts(input.beforeMerged, text)
	p.originalText = joinExcerpts(input.beforeLines, text)
	p.showVisionText()
	if input.beforeMerged != "" {
		p.resultScroll.ScrollTo(0, math.MaxFloat32)
	}
	p.status.Set("")
}

func (p *ResultPanel) ocrBusy() bool {
	state := p.loaderState.Get()
	return state == loader.StateThinking || state == loader.StateWorking || state == loader.StateWaiting
}

func (p *ResultPanel) ocrTools(tk *theme.Tokens) {
	ui.DynamicOn(p.ocrInput.Get, func(input *ocrInput) {
		if input == nil {
			return
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
			ui.Dynamic(func() {
				active := p.showOriginal.Get()
				label := i18n.OCROriginal
				fg := tk.TextSecondary
				hoverFg := tk.Text
				bg := s.Transparent
				hoverBg := tk.FillTertiary
				weight := 500
				if active {
					label = i18n.OCRHideOriginal
					fg = appleAccent(tk)
					hoverFg = appleAccentHover(tk)
					bg = appleAccent(tk).Alpha(0.12)
					hoverBg = appleAccent(tk).Alpha(0.18)
					weight = 600
				}
				ui.ButtonBase().Style(
					s.Height(24), s.Padding(0, 8), s.Radius(6), s.Gap(4),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					s.Cursor(s.CursorPointer), s.Background(bg), s.TextColor(fg),
					s.Hover(s.Background(hoverBg), s.TextColor(hoverFg)),
					s.Pressed(s.Background(tk.FillSecondary)), applePress(),
				).OnClick(func() { p.showOriginal.Set(!p.showOriginal.Peek()) }).Children(func() {
					ui.Icon(lucide.Image()).Style(s.FontSize(12), s.NoShrink(true))
					ui.Text(p.text(label)).Style(s.FontSize(12), s.FontWeight(weight), s.SingleLine(true))
				})
			})
			cb := p.callbacksSnapshot()
			if cb.OCREngines != nil && cb.OnRetryOCR != nil {
				open := ui.NewSignal(false)
				trigger := ui.ButtonBase().Style(
					s.Height(24), s.Padding(0, 8), s.Radius(6), s.Gap(4),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					s.Cursor(s.CursorPointer), s.Background(s.Transparent), s.TextColor(tk.TextSecondary),
					s.Hover(s.Background(tk.FillTertiary), s.TextColor(tk.Text)),
					s.Pressed(s.Background(tk.FillSecondary)), applePress(),
				).Disabled(p.ocrBusy).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
					ui.Icon(lucide.RefreshCw()).Style(s.FontSize(11.5), s.NoShrink(true))
					ui.Text(p.text(i18n.OCRRetry)).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
					ui.Icon(lucide.ChevronDown()).Style(s.FontSize(11), s.TextColor(tk.TextTertiary), s.NoShrink(true))
				})
				overlay.Popover(trigger, open, overlay.PopoverProps{Placement: overlay.Bottom, Style: s.Padding(4)}, func() {
					layout.Configure(ui.ScrollView().Style(s.Width(254), s.MaxHeight(196)), tk).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							for _, engine := range cb.OCREngines() {
								label := engine.Label
								if !engine.Local {
									label = fmt.Sprintf(p.text(i18n.OCRSendTo), label)
								}
								row := ui.ButtonBase().Style(s.Width(s.Fill), s.Height(30), s.Padding(0, 8), s.Radius(6), s.Align(s.Center), s.Gap(4), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.FillTertiary))).OnClick(func() {
									open.Set(false)
									if p.ocrInput.Peek() == input && !p.ocrBusy() && slices.Contains(cb.OCREngines(), engine) {
										cb.OnRetryOCR(input.image, engine.ID)
									}
								})
								row.Children(func() {
									ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.SingleLine(true), s.TextColor(tk.Text))
									ui.Show(func() bool { return p.ocrEngine.Get() == engine.ID }, func() { ui.Icon(lucide.Check()).Style(s.FontSize(13), s.TextColor(appleAccent(tk))) })
								})
								overlay.Tooltip(row, label, overlay.TooltipProps{})
							}
						})
					})
				})
			}
			ui.Box().Style(s.Width(1), s.Height(14), s.Margin(0, 2), s.Background(tk.Split), s.NoShrink(true))
		})
	})
}

func (p *ResultPanel) originalPane(tk *theme.Tokens) {
	ui.Dynamic(func() {
		input := p.ocrInput.Get()
		if input == nil || !p.showOriginal.Get() {
			return
		}
		img := input.image
		w, h := img.Rect.Dx(), img.Rect.Dy()
		if edge := max(w, h); edge > 2048 {
			preview := image.NewNRGBA(image.Rect(0, 0, max(1, w*2048/edge), max(1, h*2048/edge)))
			draw.ApproxBiLinear.Scale(preview, preview.Rect, img, img.Rect, draw.Src, nil)
			img = preview
		}
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill), s.Gap(4)).Children(func() {
			ui.Image(ui.NewBitmap(img)).Fit(ui.Contain).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(tk.FillTertiary), s.Radius(6))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Text(fmt.Sprintf("%d × %d", w, h)).Style(s.FontSize(11), s.TextColor(tk.TextTertiary), s.Grow(1), s.SingleLine(true))
				if pin := p.callbacksSnapshot().OnPinImage; pin != nil {
					p.iconTextButton(lucide.Pin(), p.text(i18n.OCRPinImage), action.Default, func() { pin(input.image) })
				}
			})
		})
	})
}
