package settings

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/asr"
	"github.com/xkrfer/kairo/internal/subtitle"
)

func (w *Window) ShowCaptions() { w.Show(sectionCaptions) }

// SyncCaptionStyle applies only controls shared with the floating window.
func (w *Window) SyncCaptionStyle(style subtitle.Style) {
	apply := func() {
		d := w.captions
		d.mode.Set(style.Mode)
		d.originalSize.Set(style.OriginalSize)
		d.translationSize.Set(style.TranslationSize)
		d.reverse.Set(style.Reverse)
	}
	if w.win != nil {
		w.win.Update(apply)
	} else {
		apply()
	}
}

type captionDraft struct {
	provider, appleLocale                         *ui.Signal[string]
	endpoint, key, model, language, application   *ui.Signal[string]
	polish                                        *ui.Signal[bool]
	polishModel, prompt, translator, target, mode *ui.Signal[string]
	originalSize, translationSize, opacity        *ui.Signal[int]
	originalColor, translationColor, background   *ui.Signal[string]
	reverse, outline, bold                        *ui.Signal[bool]
}

func newCaptionDraft(c subtitle.Config) captionDraft {
	style := c.Style
	return captionDraft{
		provider: ui.NewSignal(c.ASR.Provider), appleLocale: ui.NewSignal(c.ASR.AppleLocale),
		endpoint: ui.NewSignal(c.ASR.Endpoint), key: ui.NewSignal(c.ASR.APIKey),
		model: ui.NewSignal(c.ASR.Model), language: ui.NewSignal(c.ASR.Language), application: ui.NewSignal(c.Application),
		polish: ui.NewSignal(c.Polish), polishModel: ui.NewSignal(c.PolishModel), prompt: ui.NewSignal(c.Prompt),
		translator: ui.NewSignal(c.Translator), target: ui.NewSignal(c.Target), mode: ui.NewSignal(style.Mode),
		originalSize: ui.NewSignal(style.OriginalSize), translationSize: ui.NewSignal(style.TranslationSize),
		originalColor: ui.NewSignal(style.OriginalColor), translationColor: ui.NewSignal(style.TranslationColor),
		background: ui.NewSignal(style.BackgroundColor), opacity: ui.NewSignal(style.Opacity),
		reverse: ui.NewSignal(style.Reverse), outline: ui.NewSignal(style.Outline), bold: ui.NewSignal(style.Bold),
	}
}

func (d captionDraft) style() subtitle.Style {
	return subtitle.Style{
		Mode: d.mode.Get(), OriginalSize: d.originalSize.Get(), TranslationSize: d.translationSize.Get(),
		OriginalColor: d.originalColor.Get(), TranslationColor: d.translationColor.Get(),
		BackgroundColor: d.background.Get(), Opacity: d.opacity.Get(),
		Reverse: d.reverse.Get(), Outline: d.outline.Get(), Bold: d.bold.Get(),
	}
}

func (d captionDraft) recognition() asr.Config {
	return asr.Config{
		Provider: d.provider.Get(), AppleLocale: d.appleLocale.Get(),
		Endpoint: d.endpoint.Get(), APIKey: d.key.Get(), Model: d.model.Get(), Language: d.language.Get(),
	}
}

func (d captionDraft) config() subtitle.Config {
	return subtitle.Config{
		ASR:         d.recognition(),
		Application: d.application.Get(), Polish: d.polish.Get(), PolishModel: d.polishModel.Get(), Prompt: d.prompt.Get(),
		Translator: d.translator.Get(), Target: d.target.Get(), Style: d.style(),
	}
}

func (w *Window) captionSourcePicker() {
	load := func() []bridge.CaptionApplication {
		if w.cb.CaptionApplications == nil {
			return nil
		}
		return w.cb.CaptionApplications()
	}
	apps := ui.NewSignalFunc(load(), nil)
	options := func() []field.SelectOption {
		rows := []field.SelectOption{{Label: w.tr(i18n.CaptionAllApps)}}
		for _, app := range apps.Get() {
			rows = append(rows, field.SelectOption{Value: app.ID, Label: app.Name})
		}
		return rows
	}
	open := w.compactSelect(w.captions.application, options, func() string { return w.tr(i18n.CaptionAppUnavailable) }, s.Fill)
	ui.Watch(open.Get, func(expanded, _ bool) {
		if expanded {
			apps.Set(load())
		}
	})
}

func (w *Window) captionLocalePicker() {
	load := func() []field.SelectOption {
		if w.cb.AppleSpeechLocales == nil {
			return nil
		}
		var rows []field.SelectOption
		for _, locale := range w.cb.AppleSpeechLocales() {
			if locale.Available && locale.ID != "" {
				rows = append(rows, field.SelectOption{Value: locale.ID, Label: locale.Name})
			}
		}
		return rows
	}
	locales := ui.NewSignalFunc[[]field.SelectOption](nil, nil)
	loading := ui.NewSignal(false)
	post := ui.Current().Post
	disposed := false
	ui.OnCleanup(func() { disposed = true })
	refresh := func() {
		if w.win == nil {
			locales.Set(load())
			return
		}
		if loading.Peek() {
			return
		}
		loading.Set(true)
		go func() {
			rows := load()
			post(func() {
				if !disposed {
					locales.Set(rows)
					loading.Set(false)
				}
			})
		}()
	}
	refresh()
	selected := w.captions.appleLocale
	serviceRow(w.tr(i18n.CaptionSourceLanguage), func() {
		open := w.compactSelect(selected, locales.Get, selected.Get, s.Fill)
		ui.Watch(open.Get, func(expanded, _ bool) {
			if expanded {
				refresh()
			}
		})
	})
	ui.Show(func() bool {
		id := selected.Get()
		return !loading.Get() && !slices.ContainsFunc(locales.Get(), func(row field.SelectOption) bool { return row.Value == id })
	}, func() {
		ui.Text(w.tr(i18n.CaptionAppleUnavailable)).Style(s.FontSize(12), s.TextColor(theme.TokensOf().Error), s.Padding(0, tcCardPadX, 11))
	})
}

func (w *Window) captionRealtimeFields() {
	d := w.captions
	defaults := subtitle.DefaultConfig()
	input := func(key i18n.Key, sig *ui.Signal[string], placeholder, hint string) {
		label := w.tr(key)
		serviceRowWithHint(label, hint, func() {
			control := field.Input(sig, field.InputProps{Size: theme.Small, Placeholder: placeholder}).Label(label).Style(s.MinWidth(0))
			if key == i18n.CaptionEndpoint || key == i18n.CaptionModel {
				control.OnFocusLeave(func() {
					if strings.TrimSpace(sig.Peek()) == "" {
						sig.Set(placeholder)
					}
				})
			}
		})
	}
	input(i18n.CaptionEndpoint, d.endpoint, defaults.ASR.Endpoint, w.tr(i18n.CaptionEndpointHint))
	w.cardDivider()
	serviceRow(w.tr(i18n.SettingsEngineKey), func() {
		field.InputPassword(d.key, field.InputProps{Size: theme.Small, Prefix: lucide.KeyRound(), Placeholder: w.tr(i18n.SettingsEngineKeyPlaceholder)}).Label(w.tr(i18n.SettingsEngineKey))
	})
	w.cardDivider()
	input(i18n.CaptionModel, d.model, defaults.ASR.Model, "")
	w.cardDivider()
	input(i18n.CaptionLanguage, d.language, w.tr(i18n.CaptionLanguageHint), "")
}

func (w *Window) captionsSection() {
	d := w.captions
	clearKeyOnEndpointChange(d.endpoint, d.key)
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.groupHeader(i18n.CaptionRecognition)
		w.settingsCard(func() {
			serviceRowWithHint(w.tr(i18n.CaptionApplication), w.tr(i18n.CaptionApplicationHint), w.captionSourcePicker)
			w.cardDivider()
			serviceRow(w.tr(i18n.CaptionProvider), func() {
				w.compactSelect(d.provider, func() []field.SelectOption {
					return []field.SelectOption{
						{Value: asr.Apple, Label: w.tr(i18n.CaptionAppleSpeech)},
						{Value: asr.Realtime, Label: w.tr(i18n.CaptionRealtime)},
					}
				}, nil, s.Fill)
			})
			w.cardDivider()
			ui.DynamicOn(d.provider.Get, func(provider string) {
				if provider == asr.Apple {
					w.captionLocalePicker()
				} else {
					w.captionRealtimeFields()
				}
			})
		})
		ui.Dynamic(func() {
			if d.provider.Get() == asr.Apple {
				w.cardFooter(i18n.CaptionAppleHint)
				return
			}
			cfg := subtitle.Config{ASR: d.recognition()}.Normalize().ASR
			if cfg.Validate() != nil {
				if cfg.APIKey == "" && cfg.Endpoint == asr.DefaultEndpoint {
					w.cardFooter(i18n.CaptionKeyRequired)
				} else {
					ui.Text(w.tr(i18n.CaptionInvalidASR)).Style(s.FontSize(12), s.TextColor(theme.TokensOf().Error), s.Padding(6, 0, 0, 0))
				}
			}
			w.cardFooter(i18n.CaptionAudioHint)
		})
	})

	w.settingsCard(func() {
		w.settingRow(i18n.CaptionPolish, i18n.CaptionPolishHint, func() {
			choice.Switch(d.polish, choice.SwitchProps{Size: theme.Small}).Label(w.tr(i18n.CaptionPolish))
		})
		ui.Show(d.polish, func() {
			w.cardDivider()
			ui.DynamicOn(func() bool { return len(w.captionPolishModels()) == 0 }, func(empty bool) {
				if empty {
					w.settingRow(i18n.SettingsTranslateModelPlaceholder, "", func() {
						w.ghostAction(lucide.Plus(), i18n.SettingsProviderAdd, true, 0, func() { w.navigate(sectionModel) })
					})
					return
				}
				w.settingRow(i18n.CaptionPolishModel, "", func() {
					w.compactSelect(d.polishModel, w.captionPolishModels, func() string { return w.tr(i18n.TranslateMissing) }, 260)
				})
			})
			w.cardDivider()
			ui.Column().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(7)).Children(func() {
				label := w.tr(i18n.CaptionPrompt)
				ui.Text(label).Style(s.FontSize(13), s.FontWeight(500))
				field.TextArea(d.prompt, field.TextAreaProps{Placeholder: w.tr(i18n.CaptionPromptHint), MinRows: 2, MaxRows: 6}).Label(label).Style(s.FontSize(12.5))
			})
		})
	})

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.groupHeader(i18n.SettingsTranslate)
		w.settingsCard(func() {
			w.settingRow(i18n.CaptionMode, "", func() {
				w.inlineSelect(d.mode, []selectOption{
					{"both", i18n.CaptionBoth}, {"original", i18n.CaptionOriginalOnly}, {"translation", i18n.CaptionTranslationOnly},
				}, 260)
			})
			ui.Show(func() bool { return d.mode.Get() != "original" }, func() {
				w.cardDivider()
				ui.DynamicOn(func() bool { return len(w.captionTranslators()) == 0 }, func(empty bool) {
					if empty {
						w.settingRow(i18n.CaptionNoService, "", func() {
							w.ghostAction(lucide.Languages(), i18n.PanelOpenTranslation, true, 0, func() { w.navigate(sectionTranslate) })
						})
						return
					}
					w.settingRow(i18n.CaptionTranslator, "", func() {
						w.compactSelect(d.translator, w.captionTranslators, func() string { return w.tr(i18n.TranslateMissing) }, 260)
					})
				})
				w.cardDivider()
				w.settingRow(i18n.CaptionTarget, "", func() { w.inlineSelect(d.target, translationLanguages, 260) })
			})
		})
		ui.DynamicOn(d.mode.Get, func(mode string) {
			if mode == "original" {
				w.cardFooter(i18n.CaptionTranslationOff)
			} else {
				w.cardFooter(i18n.CaptionTranslationHint)
			}
		})
	})
	w.captionAppearance()
}

func (w *Window) captionPolishModels() []field.SelectOption {
	models := w.allModelSelectOptions("", false)
	if len(models) == 0 {
		return nil
	}
	label := models[0].Label
	for _, model := range models {
		if model.Value == w.defaultTextModel.Get() {
			label = model.Label
		}
	}
	return append([]field.SelectOption{{Label: w.tr(i18n.CaptionDefaultModel) + " · " + label}}, models...)
}

func (w *Window) captionTranslators() []field.SelectOption {
	labels := map[string]string{app.AppleTranslation: w.tr(i18n.CaptionApple)}
	_ = w.providersRev.Get()
	for _, p := range w.providerDrafts {
		if endpoint := strings.TrimSpace(p.baseURL.Get()); endpoint != "" && !bridge.IsAllowedWebURL(endpoint) {
			continue
		}
		_ = p.modelsRev.Get()
		for _, m := range p.models {
			labels[app.ModelRef(p.id, m.ID)] = p.name.Get() + " / " + m.ID
		}
	}
	for _, e := range w.translationEngines {
		if e.BaseURL == "" || bridge.IsAllowedWebURL(e.BaseURL) {
			labels[e.LegacyRef()] = e.Name + " / " + e.Model
		}
	}
	var opts []field.SelectOption
	for _, row := range w.translationModels.Get() {
		label, ok := labels[row.ref]
		if !ok || row.ref == app.SystemDictionary || !row.enabled.Get() {
			continue
		}
		if len(opts) == 0 {
			opts = append(opts, field.SelectOption{Label: w.tr(i18n.CaptionFirstService) + " · " + label})
		}
		opts = append(opts, field.SelectOption{Value: row.ref, Label: label})
	}
	return opts
}

func captionColorInput(label string, color *ui.Signal[string]) {
	edit := ui.NewSignal(color.Peek())
	ui.Watch(color.Get, func(value, _ string) { edit.Set(value) })
	invalid := ui.NewMemo(func() bool {
		value := strings.TrimSpace(edit.Get())
		_, err := s.ParseHex(value)
		return len(value) != 7 || value[0] != '#' || err != nil
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Box().Style(s.Width(16), s.Height(16), s.Radius(4), s.BorderWidth(1), s.BorderColor(theme.TokensOf().Border),
			s.Background(func() s.Color { return s.Hex(color.Get()) }))
		ui.Box().Style(s.Width(96)).Children(func() {
			field.Input(edit, field.InputProps{Size: theme.Small, Placeholder: "#RRGGBB", InvalidReader: invalid, OnChange: func(value string) {
				if !invalid.Peek() {
					color.Set(strings.TrimSpace(value))
				}
			}}).Label(label).OnFocusLeave(func() { edit.Set(color.Peek()) }).Style(s.FontFeatures("tnum"))
		})
	})
}

func (w *Window) captionAppearance() {
	d := w.captions
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.groupHeader(i18n.CaptionPreview)
		w.settingsCard(func() {
			w.captionPreview()
			row := func(label i18n.Key, color *ui.Signal[string], size *ui.Signal[int]) {
				w.cardDivider()
				w.settingRow(label, "", func() {
					captionColorInput(w.tr(label), color)
					if size == nil {
						w.intStepper(d.opacity, 0, 100, 1, "%")
					} else {
						w.intStepper(size, 12, 72, 1, " pt")
					}
				})
			}
			row(i18n.PanelOriginal, d.originalColor, d.originalSize)
			row(i18n.PanelTranslation, d.translationColor, d.translationSize)
			row(i18n.CaptionBackground, d.background, nil)
			toggle := func(label i18n.Key, sig *ui.Signal[bool]) {
				w.cardDivider()
				w.settingRow(label, "", func() { choice.Switch(sig, choice.SwitchProps{Size: theme.Small}).Label(w.tr(label)) })
			}
			ui.Show(func() bool { return d.mode.Get() == "both" }, func() { toggle(i18n.CaptionReverse, d.reverse) })
			toggle(i18n.CaptionOutline, d.outline)
			toggle(i18n.CaptionBold, d.bold)
			w.cardDivider()
			ui.Row().Style(s.Width(s.Fill), s.Padding(8, tcCardPadX), s.Justify(s.End)).Children(func() {
				w.ghostAction(lucide.RotateCcw(), i18n.CaptionResetStyle, false, 0, func() {
					style := subtitle.DefaultConfig().Style
					d.originalSize.Set(style.OriginalSize)
					d.translationSize.Set(style.TranslationSize)
					d.originalColor.Set(style.OriginalColor)
					d.translationColor.Set(style.TranslationColor)
					d.background.Set(style.BackgroundColor)
					d.opacity.Set(style.Opacity)
					d.reverse.Set(style.Reverse)
					d.outline.Set(style.Outline)
					d.bold.Set(style.Bold)
				})
			})
		})
		w.cardFooter(i18n.CaptionColorHint)
	})
}

func (w *Window) captionPreview() {
	backdrop := ui.LinearGradient{From: s.Hex("#314866"), To: s.Hex("#B6C8DC"), Angle: 120}
	ui.Column().Style(s.Width(s.Fill), s.Padding(18), s.Radius(tcCardRadius), ui.GradientFill(backdrop), s.Align(s.Center), s.Justify(s.Center), s.MinHeight(114)).Children(func() {
		ui.Dynamic(func() {
			style := w.captions.style()
			bg := s.Hex(style.BackgroundColor)
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14), s.Radius(9), s.Gap(3), s.Align(s.Center),
				s.Background(s.RGBA(bg.R, bg.G, bg.B, float32(style.Opacity)/100))).Children(func() {
				line := func(key i18n.Key, size int, color string) {
					text := ui.Text(w.tr(key)).Style(s.FontSize(float32(size)), s.TextColor(s.Hex(color)), s.TextAlign(s.Center))
					if style.Bold {
						text.Style(s.FontWeight(700))
					}
					if style.Outline {
						text.Style(ui.TextStroke(2, s.RGB(0, 0, 0)))
					}
				}
				translation := func() { line(i18n.CaptionSampleTranslation, style.TranslationSize, style.TranslationColor) }
				if style.Mode != "original" && style.Reverse {
					translation()
				}
				if style.Mode != "translation" {
					line(i18n.CaptionSampleOriginal, style.OriginalSize, style.OriginalColor)
				}
				if style.Mode != "original" && !style.Reverse {
					translation()
				}
			})
		})
	})
}
