package intel

import (
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/motion"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/translate"
	"github.com/xkrfer/kairo/internal/layout"
	"github.com/xkrfer/kairo/internal/loader"
	"github.com/xkrfer/kairo/internal/spacing"
)

func (p *ResultPanel) translationCards(tk *theme.Tokens) {
	ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(spacing.Panel), resultGroupMargin(), s.Align(s.Stretch)).Children(func() {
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
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Padding(spacing.Group, spacing.Panel), s.Gap(spacing.Related),
		s.Radius(11), s.Background(appleCardSurface(tk)), s.BorderWidth(1), s.BorderColor(appleCardBorder(tk)), appleCardShadow(tk),
	).Children(func() {
		switchable := !source && len(card.Options) > 1
		var header ui.Element
		if switchable {
			header = ui.ButtonBase().Label(p.text(i18n.PanelSwitchService)).Style(
				s.Cursor(s.CursorPointer), s.Radius(5), s.Hover(s.Background(tk.FillTertiary)), s.Pressed(s.Background(tk.FillSecondary)),
			)
		} else {
			header = ui.Row()
		}
		header.Style(s.Width(s.Fill), s.Height(20), s.NoShrink(true), s.Gap(4), s.Align(s.Center)).Children(func() {
			if source {
				ui.Text(p.text(i18n.PanelOriginal)).Style(s.FontSize(12), s.TextColor(tk.TextSecondary), s.NoShrink(true))
				ui.Dynamic(func() {
					if p.source.Get() != "" {
						ui.Text("/").Style(s.FontSize(12), s.TextColor(tk.TextTertiary))
						p.sourceLanguageSelector(tk)
					}
				})
				return
			}
			if switchable {
				ui.Icon(lucide.ChevronDown()).Style(s.FontSize(13), s.TextColor(tk.TextSecondary), s.NoShrink(true))
			}
			ui.Dynamic(func() {
				label, name := card.Provider, card.Name
				if card.ID == "" {
					label = p.text(i18n.PanelTranslation)
				}
				if label != "" {
					ui.Text(label).Style(s.MaxWidth(120), s.SingleLine(true), s.FontSize(12), s.TextColor(tk.TextSecondary))
					if name != "" {
						ui.Text("/").Style(s.FontSize(12), s.TextColor(tk.TextTertiary))
					}
				}
				if name != "" {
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
		layout.Configure(ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)), tk).Children(func() {
			skeleton := func() { display.SkeletonText(display.SkeletonTextProps{Rows: 2, FontSize: resultFontSize}) }
			switch {
			case source:
				ui.Show(func() bool { return p.source.Get() == "" && p.loaderState.Get() == loader.StateWorking }, skeleton, func() {
					ui.Text(p.source).Selectable().Style(s.FontSize(resultFontSize), s.LineHeight(1.6), s.TextColor(tk.Text))
				})
			case card.ID == "":
				p.emptyResult(tk)
			case card.Failed && p.output.value() == "":
				ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Children(func() {
					ui.Text(card.Status).Style(s.FontSize(13), s.TextColor(tk.TextSecondary))
					if card.MissingPack {
						p.iconTextButton(lucide.Plus(), p.text(i18n.LanguageSettings), action.Primary, func() {
							_ = mygo.Shell.OpenExternal("x-apple.systempreferences:com.apple.Localization-Settings.extension")
						})
					} else if settings := p.callbacksSnapshot().OnTranslationSettings; settings != nil {
						p.iconTextButton(lucide.Plus(), p.text(i18n.PanelOpenTranslation), action.Primary, settings)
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
			if !card.Failed && card.Done {
				ui.Icon(lucide.Check()).Style(s.FontSize(12), s.TextColor(appleAccent(tk)), s.NoShrink(true))
			}
			p.targetLanguageSelector(tk)
			if !card.Failed || p.output.value() != "" {
				status := ui.Text(card.Status).Style(s.MinWidth(0), s.FontSize(11.5), s.TextColor(tk.TextSecondary), s.SingleLine(true))
				overlay.Tooltip(status, card.Status, overlay.TooltipProps{})
			}
			if card.Failed {
				p.iconTextButton(lucide.RefreshCw(), p.text(i18n.PanelRetry), action.Primary, func() { p.switchModel(card.ID) })
			}
		})
	})
}

func (p *ResultPanel) sourceLanguageSelector(tk *theme.Tokens) {
	trigger := ui.ButtonBase().Label(p.text(i18n.PanelSwitchSource)).Style(
		s.Height(20), s.MinWidth(0), s.Padding(0, 4), s.Radius(6), s.Align(s.Center), s.Gap(3),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.FillTertiary)), s.Pressed(s.Background(tk.FillSecondary)),
	).Children(func() {
		ui.Text(p.sourceDisplayLabel).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(tk.Text), s.SingleLine(true))
		ui.Dynamic(func() {
			if p.translation.Get().SourceLang.IsAuto() {
				ui.Text(p.text(i18n.PanelSourceDetected)).Style(s.FontSize(11.5), s.TextColor(tk.TextSecondary), s.SingleLine(true))
			}
		})
		ui.Icon(lucide.ChevronDown()).Style(s.FontSize(10), s.TextColor(tk.TextTertiary), s.NoShrink(true))
	})
	// Align to the start of the label so short words remain visible beside the menu.
	open := p.sourceMenuOpen
	trigger.OnClick(func() { open.Set(!open.Peek()) })
	ui.PopoverBase(trigger, open, func(panel ui.Element) {
		panel.Style(s.Radius(tk.BorderRadius), s.Background(tk.BgElevated), motion.Popup(motion.Bottom))
		tk.Elevate(panel, theme.BoxShadowSecondary)
		panel.Children(func() { p.languageMenu(tk, true) })
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

// targetLanguageSelector keeps the target choice beside the translation status,
// where the user can see which language pair produced the current result.
func (p *ResultPanel) targetLanguageSelector(tk *theme.Tokens) {
	trigger := ui.ButtonBase().Style(
		s.Height(24), s.Padding(0, 4), s.Radius(6),
		s.Background(s.Transparent), s.Align(s.Center), s.Gap(4),
		s.Cursor(s.CursorPointer), s.NoShrink(true),
		s.Hover(s.Background(tk.FillTertiary)),
		s.Pressed(s.Background(tk.FillSecondary)),
	).Disabled(func() bool { return p.source.Get() == "" }).Children(func() {
		ui.Text(func() string {
			return p.sourceDisplayLabel() + " → " + p.targetDisplayLabel(p.target.Get())
		}).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(tk.TextSecondary), s.SingleLine(true))
		ui.Icon(lucide.ChevronDown()).Style(s.FontSize(10), s.TextColor(tk.TextTertiary), s.NoShrink(true))
	})
	overlay.Popover(trigger, p.targetMenuOpen, overlay.PopoverProps{Placement: overlay.Top, Style: s.Padding(0)}, func() {
		p.languageMenu(tk, false)
	})
}

func (p *ResultPanel) languageMenu(tk *theme.Tokens, source bool) {
	width, height, gap := 164, 240, 4
	if source {
		height, gap = 246, 2
		if p.locale() == i18n.LocaleEN {
			width = 220
		}
	}
	layout.Configure(ui.ScrollView().Style(s.Width(width), s.MaxHeight(height)), tk).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(4), s.Gap(gap)).Children(func() {
			ui.Dynamic(func() {
				open, current := p.targetMenuOpen, p.target.Get()
				if source {
					open, current = p.sourceMenuOpen, string(p.translation.Get().SourceLang)
					if current == "" {
						current = "auto"
					}
				}
				for _, opt := range panelLanguageOptions {
					selected := current == opt.value
					rowBg := tk.BgElevated
					if selected {
						rowBg = tk.FillQuaternary
					}
					ui.ButtonBase().Style(
						s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Radius(6),
						s.Background(rowBg), s.Align(s.Center), s.Gap(4), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(tk.FillQuaternary)),
					).OnClick(func() {
						open.Set(false)
						if !selected {
							p.changeLanguage(source, opt.value)
						}
					}).Children(func() {
						label := p.text(opt.key)
						if source && opt.value == "auto" {
							label = p.text(i18n.PanelSourceAuto)
						} else if source {
							label = p.sourceLanguageName(opt.value)
						}
						ui.Text(label).Style(s.FontSize(12), s.TextColor(tk.Text), s.SingleLine(true))
						if source && opt.value == "auto" {
							detected := p.sourceLanguageName(string(translate.DetectLanguage(p.source.Get())))
							ui.Text(detected).Style(s.MinWidth(0), s.SingleLine(true), s.FontSize(11), s.TextColor(tk.TextSecondary))
						}
						ui.Box().Style(s.Grow(1))
						if selected {
							ui.Icon(lucide.Check()).Style(s.FontSize(12), s.TextColor(appleAccent(tk)), s.NoShrink(true))
						}
					})
				}
			})
		})
	})
}

func (p *ResultPanel) translationRequest() TranslationRequest {
	card := p.translation.Peek()
	return TranslationRequest{Text: p.source.Peek(), Target: p.target.Peek(), SourceLang: card.SourceLang, ModelRef: card.ID}
}

func (p *ResultPanel) changeLanguage(source bool, value string) {
	req := p.translationRequest()
	cb := p.callbacksSnapshot()
	run := cb.OnChangeTarget
	if source {
		req.SourceLang = translate.Language(value)
		run = cb.OnRefreshTranslation
	} else {
		req.Target = value
		p.target.Set(value)
	}
	if req.Text != "" && run != nil {
		run(req)
	}
}

func (card TranslationModel) modelLabel() string {
	if card.Provider == "" {
		return card.Name
	}
	if card.Name == "" {
		return card.Provider
	}
	return card.Provider + " / " + card.Name
}

func (p *ResultPanel) translationModelMenu(tk *theme.Tokens, trigger ui.Element, card TranslationCard) {
	// The result can finish and remount the card while the user is choosing.
	open := p.modelMenuOpen
	query := ui.NewSignal("")
	ui.Watch(open.Get, func(isOpen, _ bool) {
		if !isOpen {
			query.Set("")
		}
	})
	overlay.Popover(trigger, open, overlay.PopoverProps{Placement: overlay.Bottom, Style: s.Padding(6)}, func() {
		ui.Column().Style(s.Width(254), s.Gap(4)).Children(func() {
			if len(card.Options) > 4 {
				field.SearchBar(query, field.SearchBarProps{
					Placeholder: p.textNow(i18n.SettingsModelsSearchPlaceholder),
					Size:        theme.Small,
					Variant:     field.InputFilled,
				})
			}
			layout.Configure(ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(196)), tk).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.Dynamic(func() {
						q := strings.ToLower(strings.TrimSpace(query.Get()))
						for _, option := range card.Options {
							option := option
							label := option.modelLabel()
							if q != "" && !strings.Contains(strings.ToLower(label), q) && !strings.Contains(strings.ToLower(option.ModelID), q) {
								continue
							}
							selected := option.ID == card.ID
							row := ui.ButtonBase().Style(s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Radius(6), s.Align(s.Center), s.Gap(4), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.FillTertiary))).OnClick(func() {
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
		})
	})
}

func (p *ResultPanel) switchModel(ref string) {
	req := p.translationRequest()
	req.ModelRef = ref
	if run := p.callbacksSnapshot().OnRefreshTranslation; run != nil && req.Text != "" {
		run(req)
	}
}

func (p *ResultPanel) textActions(id string, value func() string) {
	p.speechButton(id, value)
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
	ui.Row().DragWindow().Style(s.Width(s.Fill), s.Padding(12, 0, 4, 0), s.Align(s.Center)).Children(func() {
		ui.Text(p.title).Style(s.Grow(1), s.FontSize(13), s.FontWeight(600), s.TextColor(tk.TextSecondary))
		action.ActionIcon(lucide.X(), action.ActionIconProps{Size: theme.Small, Title: p.text(i18n.PanelClose)}).OnClick(p.Hide)
	})
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.Padding(12, 16), s.Radius(11), s.Background(appleCardSurface(tk)), s.BorderWidth(1), s.BorderColor(appleCardBorder(tk)), appleCardShadow(tk)).Children(func() {
		ui.Icon(lucide.TextSelect()).Style(s.FontSize(22), s.TextColor(tk.TextTertiary), s.Margin(0, 0, 4, 0))
		ui.Text(p.status).Style(s.FontWeight(600), s.FontSize(14), s.TextColor(tk.Text))
		ui.Text(p.noticeHint).Style(s.FontSize(12), s.TextColor(tk.TextSecondary), s.TextAlign(s.Center), s.LineHeight(1.45))
		ui.ButtonBase().Style(s.Padding(0, 12), s.Height(28), s.Margin(8, 0, 0, 0), s.Align(s.Center), s.Gap(4), s.Radius(7), s.Background(appleAccent(tk)), s.Cursor(s.CursorPointer), applePress()).OnClick(func() {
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
