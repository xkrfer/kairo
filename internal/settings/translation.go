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
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/layout"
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

func (w *Window) removeTranslationModel(ref string) {
	rows := w.translationModels.Peek()
	next := slices.DeleteFunc(slices.Clone(rows), func(d translationDraft) bool { return d.ref == ref })
	if len(next) == len(rows) {
		return
	}
	w.translationModels.Set(next)
}

func (w *Window) moveTranslationModels(moved []int, to int) {
	rows := w.translationModels.Peek()
	if len(moved) == 0 || len(rows) < 2 {
		return
	}
	next := ui.MoveItems(rows, moved, to)
	if slices.EqualFunc(rows, next, func(a, b translationDraft) bool { return a.ref == b.ref }) {
		return
	}
	w.translationModels.Set(next)
}

type translationOption struct{ ref, provider, model, id string }

func (w *Window) translationOptions(added map[string]bool) ([]translationOption, map[string]translationOption) {
	if w.modelsRev != nil {
		_ = w.modelsRev.Get()
	}
	options := []translationOption{
		{app.AppleTranslation, "Apple", w.tr(i18n.SettingsTranslateSystem), w.tr(i18n.SettingsTranslateSystem)},
		{app.SystemDictionary, "Apple", w.tr(i18n.SystemDictionary), w.tr(i18n.SystemDictionary)},
	}
	for _, d := range w.modelDrafts {
		if d.kind.Get() != app.ModelKindLLM {
			continue
		}
		name := strings.TrimSpace(d.name.Get())
		modelID := strings.TrimSpace(d.model.Get())
		if name == "" {
			name = w.protocolLabel(app.ModelKindLLM, d.protocol.Get())
		}
		if modelID == "" {
			modelID = name
		}
		provider := name
		modelLabel := modelID
		if provider == modelLabel {
			provider = w.protocolLabel(app.ModelKindLLM, d.protocol.Get())
		}
		options = append(options, translationOption{d.id, provider, modelLabel, modelID})
	}
	for _, e := range w.translationEngines {
		if added == nil || added[e.LegacyRef()] {
			options = append(options, translationOption{e.LegacyRef(), e.Name, e.Model, e.Model})
		}
	}
	available := make(map[string]translationOption, len(options))
	for _, opt := range options {
		available[opt.ref] = opt
	}
	return options, available
}

func (w *Window) translationList() {
	ui.Dynamic(func() {
		tk := theme.TokensOf()
		rows := w.translationModels.Get()
		added := make(map[string]bool, len(rows))
		for _, row := range rows {
			added[row.ref] = true
		}
		options, available := w.translationOptions(added)
		canAdd := false
		for _, opt := range options {
			canAdd = canAdd || !added[opt.ref]
		}
		ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(12), s.Align(s.Center)).Children(func() {
			iconBadge(lucide.Languages(), macTeal, 28, 15, 7)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(w.tr(i18n.SettingsTranslateEngine)).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text))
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
				w.ghostAction(lucide.Plus(), i18n.SettingsProviderAdd, true, 0, func() { w.openModelForEdit("", app.ModelKindLLM) })
			} else {
				open := ui.NewSignal(false)
				query := ui.NewSignal("")
				ui.Watch(open.Get, func(isOpen, _ bool) {
					if !isOpen {
						query.Set("")
					}
				})
				btn := w.ghostAction(lucide.Plus(), i18n.TranslateAdd, canAdd, 0, func() { open.Set(!open.Peek()) }).Disabled(!canAdd)
				if !canAdd {
					overlay.Tooltip(btn, w.tr(i18n.TranslateAllAdded), overlay.TooltipProps{})
					return
				}
				overlay.Popover(btn, open, overlay.PopoverProps{Placement: overlay.Bottom, Style: s.Padding(8)}, func() {
					ui.Column().Style(s.Width(310), s.Gap(6)).Children(func() {
						field.SearchBar(query, field.SearchBarProps{
							Placeholder: w.trNow(i18n.SettingsModelsSearchPlaceholder),
							Size:        theme.Small,
							Variant:     field.InputFilled,
						})
						layout.ScrollArea(layout.ScrollAreaProps{Fade: true}, func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
								ui.Dynamic(func() {
									q := strings.ToLower(strings.TrimSpace(query.Get()))
									matched := 0
									for _, opt := range options {
										opt := opt
										name := opt.model
										if opt.id != name {
											name += " (" + opt.id + ")"
										}
										full := opt.provider + " / " + name
										if q != "" && !strings.Contains(strings.ToLower(full), q) && !strings.Contains(strings.ToLower(opt.id), q) {
											continue
										}
										matched++
										used := added[opt.ref]
										ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(8), s.Radius(6), s.Align(s.Center), s.Gap(8), s.Hover(s.Background(tk.FillTertiary))).Disabled(used).OnClick(func() { open.Set(false); w.addTranslationModel(opt.ref) }).Children(func() {
											label := ui.Text(full).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12.5))
											overlay.Tooltip(label, opt.provider+" / "+opt.id, overlay.TooltipProps{})
											if used {
												ui.Text(w.tr(i18n.TranslateAdded)).Style(s.FontSize(11), s.TextColor(tk.TextSecondary), s.NoShrink(true))
											}
										})
									}
									if matched == 0 {
										ui.Text(w.tr(i18n.SettingsModelsEmpty)).Style(s.FontSize(12), s.TextColor(tk.TextTertiary), s.Padding(8))
									} else if q == "" && !w.hasCustomLLMModels(false) {
										ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split), s.Margin(2, 0))
										ui.Text(w.tr(i18n.SettingsModelsEmpty)).Style(s.FontSize(12), s.TextColor(tk.TextTertiary), s.Padding(4, 8))
									}
								})
							})
						}).Style(s.Width(s.Fill), s.MaxHeight(240))
					})
				})
			}
		})
	})
	ui.List(w.translationModels, func(d translationDraft) string { return d.ref }, func(row translationDraft, r ui.ListRow) {
		dragging := ui.NewSignal(false)
		hovered := ui.NewSignal(false)
		r.Element().OnDragging(func(on bool) { dragging.Set(on) })
		ui.Dynamic(func() {
			tk := theme.TokensOf()
			_, available := w.translationOptions(nil)
			opt, ok := available[row.ref]
			if !ok {
				opt = translationOption{row.ref, w.tr(i18n.TranslateMissing), row.ref, row.ref}
			}
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				w.cardDivider()
				ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(tcCardPadY, tcCardPadX),
					s.Gap(10),
					s.Align(s.Center),
					s.Dynamic(func() s.Attr {
						if dragging.Get() {
							return s.Of(s.Opacity(0.42), s.Cursor(s.CursorGrabbing))
						}
						if len(w.translationModels.Get()) > 1 {
							if hovered.Get() {
								return s.Of(s.Background(tk.FillQuaternary), s.Cursor(s.CursorGrab))
							}
							return s.Cursor(s.CursorGrab)
						}
						return s.Of()
					}),
				).OnHover(func(on bool) { hovered.Set(on) }).Children(func() {
					ui.Show(func() bool { return len(w.translationModels.Get()) > 1 }, func() {
						grip := ui.Box().Style(
							s.Width(16), s.Height(20),
							s.Align(s.Center), s.Justify(s.Center),
							s.NoShrink(true),
							s.Dynamic(func() s.Attr {
								if hovered.Get() || dragging.Get() {
									return s.TextColor(tk.TextSecondary)
								}
								return s.TextColor(tk.TextTertiary)
							}),
						).Children(func() {
							ui.Icon(lucide.GripVertical()).Style(s.FontSize(14))
						})
						overlay.Tooltip(grip, w.tr(i18n.TranslateReorder), overlay.TooltipProps{})
					})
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
						w.removeTranslationModel(row.ref)
					})
				})
			})
		})
	}).Style(s.Width(s.Fill)).RowStyle(s.Radius(0)).MoveAnimation(ui.Smooth).Reorder(func(moved []int, to int) {
		w.moveTranslationModels(moved, to)
	})
}
