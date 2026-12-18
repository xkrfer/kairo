package intel

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/loader"
)

func (p *ResultPanel) translationCards(tk *theme.Tokens) {
	ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(10), s.Align(s.Stretch)).Children(func() {
		column := func(children func()) {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill)).Children(children)
		}
		column(func() { p.translationCard(tk, TranslationCard{ID: "source"}, false) })
		column(func() {
			ui.Show(func() bool { return len(p.engineCards.Get()) > 1 }, func() {
				// A single scroll surface lets answers grow at their own pace.
				ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						ui.For(p.engineCards, func(card TranslationCard) string { return card.ID }, func(card TranslationCard) { p.translationCard(tk, card, true) })
					})
				})
			}, func() {
				ui.Dynamic(func() {
					cards := p.engineCards.Get()
					if len(cards) == 1 {
						p.translationCard(tk, cards[0], false)
					} else {
						p.translationCard(tk, TranslationCard{}, false)
					}
				})
			})
		})
	})
}

// Use identical header and text metrics for both columns, including OCR and
// pending states. Long provider names never push the first line down.
func (p *ResultPanel) translationCard(tk *theme.Tokens, card TranslationCard, stacked bool) {
	source := card.ID == "source"
	box := ui.Column().Style(s.Width(s.Fill), s.Padding(12, 14, 10, 14), s.Gap(8), s.Radius(11), s.Background(appleCardSurface(tk)), s.BorderWidth(1), s.BorderColor(appleCardBorder(tk)), appleCardShadow(tk))
	if stacked {
		size := ui.Current().Size()
		box.Style(s.MinHeight(func() float32 { return max(142, (size.Get().Height-72)/2) }))
	} else {
		box.Style(s.Height(s.Fill))
	}
	box.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(18), s.NoShrink(true), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Dynamic(func() {
				label, name := card.Provider, card.Name
				if source {
					label, name = p.text(i18n.PanelOriginal), p.detectSourceLangTag(p.source.Get())
				} else if card.output == nil {
					label = p.text(i18n.PanelTranslation)
				}
				provider := ui.Text(label).Style(s.MaxWidth(120), s.SingleLine(true), s.FontSize(12), s.TextColor(tk.TextSecondary))
				if name != "" {
					ui.Text("/").Style(s.FontSize(12), s.TextColor(tk.TextTertiary))
					model := ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.FontWeight(600), s.TextColor(tk.Text), s.SingleLine(true))
					if !source {
						full := label + " / " + name
						if card.ModelID != "" && card.ModelID != name {
							full += " (" + card.ModelID + ")"
						}
						overlay.Tooltip(provider, full, overlay.TooltipProps{})
						overlay.Tooltip(model, full, overlay.TooltipProps{})
					}
				}
			})
		})
		body := func() {
			skeleton := func() { display.SkeletonText(display.SkeletonTextProps{Rows: 2, FontSize: resultFontSize}) }
			switch {
			case source:
				ui.Show(func() bool { return p.source.Get() == "" && p.loaderState.Get() == loader.StateWorking }, skeleton, func() {
					ui.Text(p.source).Selectable().Style(s.FontSize(resultFontSize), s.LineHeight(1.6), s.TextColor(tk.Text))
				})
			case card.output == nil:
				p.emptyResult(tk)
			case card.Failed && card.output.value() == "":
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Text(card.Status).Style(s.FontSize(13), s.TextColor(tk.Error))
					if card.MissingPack {
						p.iconTextButton(lucide.Plus(), p.text(i18n.LanguageSettings), action.Default, func() {
							_ = mygo.Shell.OpenExternal("x-apple.systempreferences:com.apple.Localization-Settings.extension")
						})
					} else if settings := p.callbacksSnapshot().OnTranslationSettings; settings != nil {
						p.iconTextButton(lucide.Plus(), p.text(i18n.PanelOpenTranslation), action.Default, settings)
					}
				})
			default:
				ui.Show(func() bool { return !card.Done && card.output.text.Get() == "" }, skeleton, func() { card.output.plain(tk, 1.6) })
			}
		}
		if stacked {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1)).Children(body)
		} else {
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(body)
		}
		ui.Row().Style(s.Width(s.Fill), s.Height(24), s.NoShrink(true), s.Gap(4), s.Align(s.Center)).Children(func() {
			if source {
				p.textActions(card.ID, p.source.Peek)
				if edit := p.callbacksSnapshot().OnEditSource; edit != nil {
					action.ActionIcon(lucide.Pencil(), action.ActionIconProps{Size: theme.Small, Title: p.text(i18n.ManualTranslation)}).OnClick(func() { edit(p.source.Peek()) })
				}
				return
			}
			if card.output == nil {
				p.renderStatusStrip(tk)
				return
			}
			if !card.Failed || card.output.value() != "" {
				p.textActions(card.ID, card.output.value)
			}
			if card.Replace != nil && card.Done && !card.Failed {
				action.ActionIcon(lucide.TextSelect(), action.ActionIconProps{Size: theme.Small, Title: p.text(i18n.ReplaceSelection)}).OnClick(func() {
					value := card.output.value()
					if value != "" && card.Replace(value) {
						p.Hide()
						return
					}
					p.status.Set(p.textNow(i18n.ReplaceFailed))
					p.replaceFailed(card)
				})
			}
			ui.Box().Style(s.Grow(1))
			color := tk.TextSecondary
			if card.Failed {
				color = tk.Error
			} else if card.Done {
				ui.Icon(lucide.Check()).Style(s.FontSize(14), s.TextColor(tk.Text))
			}
			if !card.Failed || card.output.value() != "" {
				status := ui.Text(card.Status).Style(s.MinWidth(0), s.FontSize(11.5), s.TextColor(color), s.SingleLine(true))
				overlay.Tooltip(status, card.Status, overlay.TooltipProps{})
			}
			if card.Failed {
				p.iconTextButton(lucide.RefreshCw(), p.text(i18n.PanelRetry), action.Default, func() { p.retryCard(card) })
			}
		})
	})
}

func (p *ResultPanel) replaceFailed(card TranslationCard) {
	cards := slices.Clone(p.engineCards.Peek())
	for i, c := range cards {
		if c.output == card.output {
			cards[i].Status = p.textNow(i18n.ReplaceFailed)
			cards[i].Replace = nil
		}
	}
	p.engineCards.Set(cards)
}

func (p *ResultPanel) retryCard(card TranslationCard) {
	if p.retryTranslation == nil {
		return
	}
	cards := slices.Clone(p.engineCards.Peek())
	for i, c := range cards {
		if c.output != card.output || !c.Failed {
			continue
		}
		if p.speaking.Peek() == c.ID {
			p.stopSpeaking()
		}
		cards[i].output = newStreamOutput(ui.NewSignal(""))
		cards[i].Status = p.textNow(i18n.PanelStreaming)
		cards[i].Failed, cards[i].Done = false, false
		cards[i].MissingPack = false
		p.engineCards.Set(cards)
		p.retryTranslation(c.ID)
		return
	}
}

func (p *ResultPanel) textActions(id string, value func() string) {
	ui.Dynamic(func() {
		active := p.speaking.Get() == id
		svg, title := lucide.Volume2(), i18n.PanelSpeak
		if active {
			svg, title = lucide.SquareStop(), i18n.PanelStop
		}
		action.ActionIcon(svg, action.ActionIconProps{Size: theme.Small, Active: active, Title: p.text(title)}).OnClick(func() {
			if p.speaking.Peek() == id {
				p.stopSpeaking()
				return
			}
			text := strings.TrimSpace(value())
			if speak := p.callbacksSnapshot().OnSpeak; speak != nil && text != "" {
				p.speaking.Set(id)
				speak(text)
			}
		})
	})
	copied := ui.NewSignal(false)
	ui.Dynamic(func() {
		svg, title := lucide.Copy(), i18n.PanelCopy
		if copied.Get() {
			svg, title = lucide.Check(), i18n.PanelCopied
		}
		action.ActionIcon(svg, action.ActionIconProps{Size: theme.Small, Title: p.text(title)}).OnClick(func() {
			text := value()
			if copyText := p.callbacksSnapshot().OnCopy; copyText != nil && text != "" {
				copyText(text)
				copied.Set(true)
				ui.Current().After(time.Second, func() { copied.Set(false) })
			}
		})
	})
}

func (p *ResultPanel) selectionNoticeView(tk *theme.Tokens) {
	ui.Row().DragWindow().Style(s.Width(s.Fill), s.Padding(12, 2, 2, 2), s.Align(s.Center)).Children(func() {
		ui.Text(p.title).Style(s.Grow(1), s.FontSize(13), s.FontWeight(600), s.TextColor(tk.TextSecondary))
		action.ActionIcon(lucide.X(), action.ActionIconProps{Size: theme.Small, Title: p.text(i18n.PanelClose)}).OnClick(p.Hide)
	})
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(10, 14), s.Radius(11), s.Background(appleCardSurface(tk)), s.BorderWidth(1), s.BorderColor(appleCardBorder(tk)), appleCardShadow(tk)).Children(func() {
		ui.Box().Style(s.Width(42), s.Height(42), s.Radius(13), s.Margin(0, 0, 4, 0), s.Align(s.Center), s.Justify(s.Center), s.Background(appleAccent(tk).Alpha(.09))).Children(func() { ui.Icon(lucide.TextSelect()).Style(s.FontSize(23), s.TextColor(appleAccent(tk))) })
		ui.Text(p.status).Style(s.FontWeight(600), s.FontSize(14), s.TextColor(tk.Text))
		ui.Text(p.noticeHint).Style(s.FontSize(12), s.TextColor(tk.TextSecondary), s.TextAlign(s.Center), s.LineHeight(1.45))
		ui.ButtonBase().Style(s.Padding(0, 11), s.Height(28), s.Margin(6, 0, 0, 0), s.Align(s.Center), s.Gap(5), s.Radius(7), s.Background(appleAccent(tk)), s.Cursor(s.CursorPointer), applePress()).OnClick(func() {
			p.cbMu.RLock()
			fn := p.noticeAction
			p.cbMu.RUnlock()
			p.win.Hide()
			if fn != nil {
				fn()
			}
		}).Children(func() {
			ui.Icon(lucide.ScanText()).Style(s.FontSize(14), s.TextColor(s.Hex("#ffffff")))
			ui.Text(p.noticeActionLbl).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(s.Hex("#ffffff")))
		})
	})
}
