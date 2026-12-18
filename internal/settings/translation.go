package settings

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/i18n"
)

func (w *Window) ShowTranslation() { w.Show(sectionTranslate) }

type translationDraft struct {
	ref     string
	enabled *ui.Signal[bool]
}

func translationDrafts(models []app.TranslationModel) []translationDraft {
	rows := make([]translationDraft, 0, len(models))
	for _, m := range models {
		rows = append(rows, translationDraft{m.ModelRef, ui.NewSignal(m.Enabled)})
	}
	return rows
}

func (w *Window) selectedTranslationModels() []app.TranslationModel {
	rows := w.translationModels.Peek()
	models := make([]app.TranslationModel, 0, len(rows))
	for _, row := range rows {
		models = append(models, app.TranslationModel{ModelRef: row.ref, Enabled: row.enabled.Peek()})
	}
	return models
}

func (w *Window) addTranslationModel(ref string) {
	rows := w.translationModels.Peek()
	if ref == "" || slices.ContainsFunc(rows, func(d translationDraft) bool { return d.ref == ref }) {
		return
	}
	w.translationModels.Set(append(slices.Clone(rows), translationDraft{ref, ui.NewSignal(true)}))
}

type translationOption struct{ ref, provider, model, id string }

func (w *Window) translationList() {
	ui.Dynamic(func() {
		tk := theme.TokensOf()
		_ = w.providersRev.Get()
		rows := w.translationModels.Get()
		added := make(map[string]bool, len(rows))
		for _, row := range rows {
			added[row.ref] = true
		}
		options := []translationOption{
			{app.AppleTranslation, "Apple", w.tr(i18n.SettingsTranslateSystem), "macOS 15+"},
			{app.SystemDictionary, "Apple", w.tr(i18n.SystemDictionary), w.tr(i18n.SystemDictionary)},
			{app.DeepLTranslation, "DeepL", "API Free / Pro", "API Free / Pro"},
			{app.AnthropicTranslation, "Anthropic", "Messages API", "Messages API"},
		}
		for _, p := range w.providerDrafts {
			_ = p.modelsRev.Get()
			name := strings.TrimSpace(p.name.Get())
			if name == "" {
				name = p.id
			}
			for _, m := range p.models {
				options = append(options, translationOption{app.ModelRef(p.id, m.ID), name, m.Label(), m.ID})
			}
		}
		for _, e := range w.translationEngines {
			if added[e.LegacyRef()] {
				options = append(options, translationOption{e.LegacyRef(), e.Name, e.Model, e.Model})
			}
		}
		available := make(map[string]translationOption, len(options))
		canAdd := false
		for _, opt := range options {
			available[opt.ref] = opt
			canAdd = canAdd || !added[opt.ref]
		}
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(12), s.Align(s.Center)).Children(func() {
			iconBadge(lucide.Languages(), macTeal, 32, 17, 8)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(w.tr(i18n.SettingsTranslateEngine)).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(tk.Text))
				ui.Text(func() string {
					if len(options) == 0 {
						return w.tr(i18n.SettingsTranslateModelPlaceholder)
					}
					n := 0
					for _, row := range rows {
						if _, ok := available[row.ref]; ok && row.enabled.Get() {
							n++
						}
					}
					switch n {
					case 0:
						return w.tr(i18n.PanelNoModels)
					case 1:
						return w.tr(i18n.TranslateOne)
					}
					return fmt.Sprintf(w.tr(i18n.TranslateCount), n)
				}).Style(s.FontSize(11.5), s.TextColor(tk.TextSecondary))
			})
			if len(options) == 0 {
				w.iconButton(lucide.Plus(), i18n.SettingsProviderAdd, action.Default, func() { w.navigate(sectionModel) })
			} else {
				open := ui.NewSignal(false)
				btn := w.iconButton(lucide.Plus(), i18n.TranslateAdd, action.Default, func() { open.Set(!open.Peek()) }).Disabled(!canAdd)
				if !canAdd {
					overlay.Tooltip(btn, w.tr(i18n.TranslateAllAdded), overlay.TooltipProps{})
					return
				}
				overlay.Popover(btn, open, overlay.PopoverProps{Placement: overlay.Bottom, Style: s.Padding(4)}, func() {
					layout.ScrollArea(layout.ScrollAreaProps{Fade: true}, func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
							for _, opt := range options {
								used := added[opt.ref]
								ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(7, 9), s.Radius(6), s.Align(s.Center), s.Gap(8), s.Hover(s.Background(tk.FillTertiary))).Disabled(used).OnClick(func() { open.Set(false); w.addTranslationModel(opt.ref) }).Children(func() {
									name := opt.model
									if opt.id != name {
										name += " (" + opt.id + ")"
									}
									label := ui.Text(opt.provider+" / "+name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12.5))
									overlay.Tooltip(label, opt.provider+" / "+opt.id, overlay.TooltipProps{})
									if used {
										ui.Text(w.tr(i18n.TranslateAdded)).Style(s.FontSize(11), s.TextColor(tk.TextSecondary), s.NoShrink(true))
									}
								})
							}
						})
					}).Style(s.Width(310), s.MaxHeight(260))
				})
			}
		})
		for i, row := range rows {
			w.cardDivider()
			opt, ok := available[row.ref]
			if !ok {
				opt = translationOption{row.ref, w.tr(i18n.TranslateMissing), row.ref, row.ref}
			}
			ui.Row().Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(opt.provider).Style(s.FontSize(12.5), s.MaxWidth(146), s.SingleLine(true), s.TextColor(tk.TextSecondary))
				ui.Text("/").Style(s.TextColor(tk.TextTertiary))
				label := ui.Text(opt.model).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(500), s.SingleLine(true), s.TextColor(func() s.Color {
					if ok && row.enabled.Get() {
						return tk.Text
					}
					return tk.TextSecondary
				}))
				overlay.Tooltip(label, opt.provider+" / "+opt.id, overlay.TooltipProps{})
				choice.Switch(row.enabled, choice.SwitchProps{Size: theme.Small}).Label(opt.provider + " / " + opt.model).Disabled(!ok)
				action.ActionIcon(lucide.CircleMinus(), action.ActionIconProps{Size: theme.Small, Title: w.tr(i18n.TranslateRemove)}).OnClick(func() {
					if row.ref == app.DeepLTranslation {
						w.deepLKey.Set("")
					}
					if row.ref == app.AnthropicTranslation {
						w.anthropicKey.Set("")
						w.anthropicModel.Set("")
					}
					w.translationModels.Set(slices.Delete(slices.Clone(rows), i, i+1))
				})
			})
			if row.ref == app.DeepLTranslation || row.ref == app.AnthropicTranslation {
				ui.Row().Style(s.Width(s.Fill), s.Padding(0, 16, 10, 16), s.Gap(8)).Children(func() {
					credential := w.deepLKey
					if row.ref == app.AnthropicTranslation {
						credential = w.anthropicKey
						field.Input(w.anthropicModel, field.InputProps{Placeholder: w.tr(i18n.SettingsEngineModel) + " ID", Size: theme.Small}).Style(s.Grow(1), s.MinWidth(100))
					}
					field.InputPassword(credential, field.InputProps{Placeholder: w.tr(i18n.SettingsEngineKey), Prefix: lucide.KeyRound(), Size: theme.Small}).Style(s.Grow(1), s.MinWidth(110))
				})
			}
		}
	})
}
