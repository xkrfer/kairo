package intel

import (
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
		column(func() { p.translationCard(tk, TranslationCard{}, true) })
		column(func() {
			ui.Dynamic(func() { p.translationCard(tk, p.translation.Get(), false) })
		})
	})
}

// Use identical header and text metrics for both columns, including OCR and
// pending states. Long provider names never push the first line down.
func (p *ResultPanel) translationCard(tk *theme.Tokens, card TranslationCard, source bool) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 14, 10, 14), s.Gap(8), s.Radius(11), s.Background(appleCardSurface(tk)), s.BorderWidth(1), s.BorderColor(appleCardBorder(tk)), appleCardShadow(tk)).Children(func() {
		switchable := !source && len(card.Options) > 1
		var header ui.Element
		if switchable {
			header = ui.ButtonBase().Label(p.text(i18n.PanelSwitchService)).Style(
				s.Cursor(s.CursorPointer), s.Radius(5), s.Hover(s.Background(tk.FillTertiary)), s.Pressed(s.Background(tk.FillSecondary)),
			)
		} else {
			header = ui.Row()
		}
		header.Style(s.Width(s.Fill), s.Height(18), s.NoShrink(true), s.Gap(6), s.Align(s.Center)).Children(func() {
			if switchable {
				ui.Icon(lucide.ChevronDown()).Style(s.FontSize(13), s.TextColor(tk.TextSecondary), s.NoShrink(true))
			}
			ui.Dynamic(func() {
				label, name := card.Provider, card.Name
				if source {
					label, name = p.text(i18n.PanelOriginal), p.detectSourceLangTag(p.source.Get())
				} else if card.ID == "" {
					label = p.text(i18n.PanelTranslation)
				}
				ui.Text(label).Style(s.MaxWidth(120), s.SingleLine(true), s.FontSize(12), s.TextColor(tk.TextSecondary))
				if name != "" {
					ui.Text("/").Style(s.FontSize(12), s.TextColor(tk.TextTertiary))
					ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.FontWeight(600), s.TextColor(tk.Text), s.SingleLine(true))
				}
			})
		})
		if switchable {
			p.translationModelMenu(tk, header, card)
		}
		if card.ID != "" {
			overlay.Tooltip(header, card.modelLabel(), overlay.TooltipProps{})
		}
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			skeleton := func() { display.SkeletonText(display.SkeletonTextProps{Rows: 2, FontSize: resultFontSize}) }
			switch {
			case source:
				ui.Show(func() bool { return p.source.Get() == "" && p.loaderState.Get() == loader.StateWorking }, skeleton, func() {
					ui.Text(p.source).Selectable().Style(s.FontSize(resultFontSize), s.LineHeight(1.6), s.TextColor(tk.Text))
				})
			case card.ID == "":
				p.emptyResult(tk)
			case card.Failed && p.output.value() == "":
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
				ui.Show(func() bool { return !card.Done && p.body.Get() == "" }, skeleton, func() { p.output.plain(tk, 1.6) })
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(24), s.NoShrink(true), s.Gap(4), s.Align(s.Center)).Children(func() {
			if source {
				p.textActions("source", p.source.Peek)
				if edit := p.callbacksSnapshot().OnEditSource; edit != nil {
					action.ActionIcon(lucide.Pencil(), action.ActionIconProps{Size: theme.Small, Title: p.text(i18n.ManualTranslation)}).OnClick(func() { edit(p.source.Peek()) })
				}
				return
			}
			if card.ID == "" {
				p.renderStatusStrip(tk)
				return
			}
			if !card.Failed || p.output.value() != "" {
				p.textActions(card.ID, p.output.value)
			}
			if card.Replace != nil && card.Done && !card.Failed {
				action.ActionIcon(lucide.TextSelect(), action.ActionIconProps{Size: theme.Small, Title: p.text(i18n.ReplaceSelection)}).OnClick(func() {
					value := p.output.value()
					if value != "" && card.Replace(value) {
						p.Hide()
						return
					}
					card.Status, card.Replace = p.textNow(i18n.ReplaceFailed), nil
					p.translation.Set(card)
				})
			}
			ui.Box().Style(s.Grow(1))
			color := tk.TextSecondary
			if card.Failed {
				color = tk.Error
			} else if card.Done {
				ui.Icon(lucide.Check()).Style(s.FontSize(14), s.TextColor(tk.Text))
			}
			if !card.Failed || p.output.value() != "" {
				status := ui.Text(card.Status).Style(s.MinWidth(0), s.FontSize(11.5), s.TextColor(color), s.SingleLine(true))
				overlay.Tooltip(status, card.Status, overlay.TooltipProps{})
			}
			if card.Failed {
				p.iconTextButton(lucide.RefreshCw(), p.text(i18n.PanelRetry), action.Default, func() { p.switchModel(card.ID) })
			}
		})
	})
}

func (card TranslationModel) modelLabel() string {
	label := card.Provider
	if card.Name != "" {
		label += " / " + card.Name
	}
	if card.ModelID != "" && card.ModelID != card.Name {
		label += " (" + card.ModelID + ")"
	}
	return label
}

func (p *ResultPanel) translationModelMenu(tk *theme.Tokens, trigger ui.Element, card TranslationCard) {
	// The result can finish and remount the card while the user is choosing.
	open := p.modelMenuOpen
	overlay.Popover(trigger, open, overlay.PopoverProps{Placement: overlay.Bottom, Style: s.Padding(4)}, func() {
		ui.ScrollView().Style(s.Width(254), s.MaxHeight(196)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				for _, option := range card.Options {
					label := option.modelLabel()
					selected := option.ID == card.ID
					row := ui.ButtonBase().Style(s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Radius(6), s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.FillTertiary))).OnClick(func() {
						open.Set(false)
						if !selected {
							p.switchModel(option.ID)
						}
					}).Children(func() {
						ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.SingleLine(true), s.TextColor(tk.Text))
						if selected {
							ui.Icon(lucide.Check()).Style(s.FontSize(13), s.TextColor(appleAccent(tk)), s.NoShrink(true))
						}
					})
					overlay.Tooltip(row, label, overlay.TooltipProps{})
				}
			})
		})
	})
}

func (p *ResultPanel) switchModel(ref string) {
	if run := p.callbacksSnapshot().OnSwitchModel; run != nil && p.source.Peek() != "" {
		run(p.source.Peek(), p.target.Peek(), ref)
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
