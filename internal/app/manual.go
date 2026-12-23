package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/layout"
	"github.com/xkrfer/kairo/internal/spacing"
)

func (c *Coordinator) ManualTranslation() { c.inputTranslation("") }

func (c *Coordinator) inputTranslation(initial string) {
	c.selectionGen.Add(1)
	if c.inputWindow != nil {
		c.inputWindow.Focus()
		return
	}
	c.panel.Hide()
	c.cfgMu.Lock()
	c.translationSession = nil
	c.translationSelection, c.translationSource = 0, ""
	target := c.cfg.TranslateTarget
	c.cfgMu.Unlock()
	tr := c.bundle.TNow
	var w *mygo.Window
	content := manualViewWithTarget(initial, manualTargetLabel(target, tr), tr, func() { w.Close() }, func(v string) { w.Close(); c.TranslateText(v, "") })
	w = mygo.NewWindow(mygo.WindowOptions{
		Title:           tr(i18n.ManualTranslation),
		Width:           520,
		Height:          284,
		Frameless:       true,
		Transparent:     true,
		Vibrancy:        mygo.VibrancyPopover,
		CornerRadius:    16,
		DisableResize:   true,
		Hidden:          true,
		BackgroundColor: "#00000000",
		Content:         ui.View(content),
	})
	bridge.ConfigureResultWindow(w.NativeHandle(), false)
	c.inputWindow = w
	w.OnClosed(func() {
		if c.inputWindow == w {
			c.inputWindow = nil
		}
	})
	w.Show()
	w.Focus()
}

func manualTargetLabel(target string, tr func(i18n.Key) string) string {
	switch target {
	case LanguageZhCN:
		return tr(i18n.SettingsTargetZhCN)
	case LanguageZhTW:
		return tr(i18n.SettingsTargetZhTW)
	case LanguageEN:
		return tr(i18n.SettingsTargetEnglish)
	case LanguageJA:
		return tr(i18n.SettingsTargetJA)
	case LanguageKO:
		return tr(i18n.SettingsTargetKO)
	case LanguageFR:
		return tr(i18n.SettingsTargetFR)
	case LanguageDE:
		return tr(i18n.SettingsTargetDE)
	case LanguageES:
		return tr(i18n.SettingsTargetES)
	case LanguageRU:
		return tr(i18n.SettingsTargetRU)
	case LanguagePT:
		return tr(i18n.SettingsTargetPT)
	case LanguageIT:
		return tr(i18n.SettingsTargetIT)
	default:
		return tr(i18n.SettingsTargetAuto)
	}
}

func manualView(initial string, tr func(i18n.Key) string, cancel func(), translate func(string)) func() {
	return manualViewWithTarget(initial, "", tr, cancel, translate)
}

func manualViewWithTarget(initial, targetLabel string, tr func(i18n.Key) string, cancel func(), translate func(string)) func() {
	return func() {
		theme.Apply()
		tk := theme.TokensOf()
		text := ui.NewSignal(initial)
		submit := func() {
			if v := strings.TrimSpace(text.Peek()); v != "" {
				translate(v)
			}
		}
		ui.Shortcut(0, ui.KeyEscape, cancel)
		ui.Shortcut(ui.Cmd, ui.KeyEnter, submit)

		isChinese := tr(i18n.ManualTranslation) == "输入翻译"
		zhEn := func(zh, en string) string {
			if isChinese {
				return zh
			}
			return en
		}

		accent := s.Hex("#007AFF")
		accentHover := s.Hex("#0066D6")
		shellBg := s.RGBA(246, 247, 250, 0.88)
		shellRim := s.RGBA(0, 0, 0, 0.10)
		cardBg := s.RGBA(255, 255, 255, 0.94)
		cardRim := s.RGBA(0, 0, 0, 0.08)
		cardShadow := s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, 0.05)})
		cancelBg := s.RGBA(255, 255, 255, 0.86)
		cancelHover := s.RGBA(0, 0, 0, 0.05)
		cancelRim := s.RGBA(0, 0, 0, 0.10)
		if tk.Dark {
			accent = s.Hex("#0A84FF")
			accentHover = s.Hex("#2E96FF")
			shellBg = s.RGBA(28, 30, 35, 0.90)
			shellRim = s.RGBA(255, 255, 255, 0.14)
			cardBg = s.RGBA(40, 42, 48, 0.92)
			cardRim = s.RGBA(255, 255, 255, 0.10)
			cardShadow = s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: s.RGBA(0, 0, 0, 0.30)})
			cancelBg = s.RGBA(255, 255, 255, 0.08)
			cancelHover = s.RGBA(255, 255, 255, 0.13)
			cancelRim = s.RGBA(255, 255, 255, 0.12)
		}

		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Radius(16), s.Overflow(s.Clip),
			s.Background(shellBg),
			s.BorderWidth(1), s.BorderColor(shellRim),
		).Children(func() {
			// Draggable header bar matching ResultPanel visual language.
			ui.Row().DragWindow().Style(
				s.Width(s.Fill), s.Height(48), s.Padding(0, spacing.Panel), s.Gap(8),
				s.Align(s.Center), s.NoShrink(true),
			).Children(func() {
				ui.Box().Style(
					s.Width(24), s.Height(24), s.Radius(7),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(accent.Alpha(0.12)), s.NoShrink(true),
				).Children(func() {
					ui.Icon(lucide.Languages()).Style(s.FontSize(13.5), s.TextColor(accent))
				})
				ui.Text(tr(i18n.ManualTranslation)).Style(
					s.FontSize(13.5), s.FontWeight(600), s.TextColor(tk.Text), s.SingleLine(true),
				)
				ui.Box().Style(s.Grow(1))
				if targetLabel != "" {
					ui.Row().Style(
						s.Height(22), s.Padding(0, 8), s.Radius(6), s.Align(s.Center), s.Gap(4),
						s.Background(tk.FillQuaternary), s.NoShrink(true),
					).Children(func() {
						ui.Text("→ "+targetLabel).Style(
							s.FontSize(11), s.FontWeight(500), s.TextColor(tk.TextSecondary), s.SingleLine(true),
						)
					})
				}
				closeBtn := ui.ButtonBase().Label(tr(i18n.PanelClose)).Style(
					s.Width(28), s.Height(28), s.Radius(7),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					s.TextColor(tk.TextSecondary), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(tk.FillTertiary), s.TextColor(tk.Text)),
					s.Pressed(s.Scale(0.95)),
				).OnClick(cancel).Children(func() {
					ui.Icon(lucide.X()).Style(s.FontSize(14))
				})
				overlay.Tooltip(closeBtn, tr(i18n.PanelClose)+" (Esc)", overlay.TooltipProps{})
			})

			// Elevated borderless text input card.
			ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(0, spacing.Panel)).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill), s.Height(s.Fill),
					s.Radius(12), s.Background(cardBg),
					s.BorderWidth(1), s.BorderColor(cardRim),
					cardShadow,
				).Children(func() {
					ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(8, 4, 4, 4)).Children(func() {
						layout.Configure(field.TextArea(text, field.TextAreaProps{
							Variant:     field.InputBorderless,
							MinRows:     5,
							MaxRows:     6,
							Placeholder: zhEn("输入或粘贴需要翻译的文本…", "Type or paste text to translate…"),
						}), tk).Style(s.Width(s.Fill), s.Height(s.Fill), s.FontSize(14), s.LineHeight(1.55)).AutoFocus()
					})
					// Subtle inside-card footer: char count + quick clear.
					ui.Row().Style(
						s.Width(s.Fill), s.Height(28), s.Padding(0, spacing.Panel, spacing.Related, spacing.Panel),
						s.Align(s.Center), s.Gap(8), s.NoShrink(true),
					).Children(func() {
						ui.Text(func() string {
							v := strings.TrimSpace(text.Get())
							if v == "" {
								return zhEn("Enter 换行 · ⌘↩ 翻译", "Enter for newline · ⌘↩ to translate")
							}
							n := utf8.RuneCountInString(v)
							if isChinese {
								return fmt.Sprintf("%d 字", n)
							}
							if n == 1 {
								return "1 char"
							}
							return fmt.Sprintf("%d chars", n)
						}).Style(s.FontSize(11), s.TextColor(tk.TextTertiary), s.SingleLine(true))
						ui.Box().Style(s.Grow(1))
						ui.Show(func() bool { return text.Get() != "" }, func() {
							ui.ButtonBase().Style(
								s.Height(20), s.Padding(0, 8), s.Radius(5),
								s.Align(s.Center), s.Justify(s.Center),
								s.TextColor(tk.TextTertiary), s.Cursor(s.CursorPointer),
								s.Hover(s.Background(tk.FillTertiary), s.TextColor(tk.TextSecondary)),
							).OnClick(func() { text.Set("") }).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
									ui.Icon(lucide.X()).Style(s.FontSize(11))
									ui.Text(zhEn("清空", "Clear")).Style(s.FontSize(11), s.FontWeight(500), s.SingleLine(true))
								})
							})
						})
					})
				})
			})

			// Right-aligned macOS action footer with Apple Blue primary CTA.
			ui.Row().Style(
				s.Width(s.Fill), s.Height(56), s.Padding(0, spacing.Panel), s.Gap(8),
				s.Align(s.Center), s.NoShrink(true),
			).Children(func() {
				ui.Text(zhEn("Esc 取消", "Esc to cancel")).Style(
					s.FontSize(11.5), s.TextColor(tk.TextTertiary), s.SingleLine(true),
				)
				ui.Box().Style(s.Grow(1))

				// Secondary Cancel button.
				ui.ButtonBase().Label(tr(i18n.ActionCancel)).Style(
					s.Height(32), s.Padding(0, 16), s.Radius(8),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(cancelBg), s.BorderWidth(1), s.BorderColor(cancelRim),
					s.TextColor(tk.Text), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(cancelHover)),
					s.Pressed(s.Scale(0.97)),
				).OnClick(cancel).Children(func() {
					ui.Text(tr(i18n.ActionCancel)).Style(s.FontSize(12.5), s.FontWeight(500), s.SingleLine(true))
				})

				// Primary Apple-Blue Translate CTA with keycap badge.
				ui.ButtonBase().Label(tr(i18n.PanelTitleTranslate)).Disabled(func() bool {
					return strings.TrimSpace(text.Get()) == ""
				}).Style(
					s.Height(32), s.Padding(0, 12, 0, 16), s.Radius(8),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(accent), s.TextColor(s.RGB(255, 255, 255)),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(accentHover)),
					s.Pressed(s.Scale(0.97)),
					s.Disabled(s.Background(accent.Alpha(0.38)), s.TextColor(s.RGBA(255, 255, 255, 0.72)), s.Cursor(s.CursorDefault)),
				).OnClick(submit).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Icon(lucide.Languages()).Style(s.FontSize(13.5))
						ui.Text(tr(i18n.PanelTitleTranslate)).Style(s.FontSize(12.5), s.FontWeight(600), s.SingleLine(true))
						ui.Box().Style(
							s.Height(18), s.Padding(0, 4), s.Radius(4),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(s.RGBA(255, 255, 255, 0.18)),
						).Children(func() {
							ui.Text("⌘↩").Style(s.FontSize(10.5), s.FontWeight(600), s.SingleLine(true))
						})
					})
				})
			})
		})
	}
}
