package settings

import (
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/tts"
	"github.com/xkrfer/kairo/internal/spacing"
)

type speechDraft struct {
	modelRef            *ui.Signal[string]
	zh, en              *ui.Signal[string]
	rate, pitch, volume *ui.Signal[int]
}

func newSpeechDraft(t app.TTSConfig) speechDraft {
	ref := strings.TrimSpace(t.ModelRef)
	if ref == "" {
		ref = tts.System
	}
	return speechDraft{
		modelRef: ui.NewSignal(ref),
		zh:       ui.NewSignal(t.VoiceZH),
		en:       ui.NewSignal(t.VoiceEN),
		rate:     ui.NewSignal(t.Rate),
		pitch:    ui.NewSignal(t.Pitch),
		volume:   ui.NewSignal(t.Volume),
	}
}

func (d speechDraft) config() app.TTSConfig {
	return app.TTSConfig{
		ModelRef: strings.TrimSpace(d.modelRef.Peek()),
		VoiceZH:  d.zh.Peek(),
		VoiceEN:  d.en.Peek(),
		Rate:     d.rate.Peek(),
		Pitch:    d.pitch.Peek(),
		Volume:   d.volume.Peek(),
	}
}

func clearKeyOnEndpointChange(endpoint, secret *ui.Signal[string]) {
	previous := strings.TrimSpace(endpoint.Peek())
	ui.Watch(endpoint.Get, func(current, _ string) {
		current = strings.TrimSpace(current)
		if current != previous {
			secret.Set("")
			previous = current
		}
	})
}

func (w *Window) validateSpeech() bool {
	ref := strings.TrimSpace(w.speech.modelRef.Peek())
	if ref == "" || ref == tts.System || ref == tts.Edge {
		return true
	}
	md := w.findModelDraft(ref)
	if md == nil {
		return true
	}
	if !md.config().ValidTTS() {
		w.saveIsError.Set(true)
		w.saveStatus.Set(w.trNow(i18n.SettingsSpeechInvalid))
		return false
	}
	return true
}

func (w *Window) speechModelOptions() []selectItem {
	if w.modelsRev != nil {
		_ = w.modelsRev.Get()
	}
	opts := []selectItem{
		{Value: tts.System, Label: "macOS", Tooltip: "macOS"},
		{Value: tts.Edge, Label: "Edge TTS", Tooltip: "Edge TTS"},
	}
	for _, d := range w.modelDrafts {
		if d.kind.Get() != app.ModelKindTTS {
			continue
		}
		opts = append(opts, w.modelSelectItem(d))
	}
	return opts
}

func (w *Window) hasCustomTTSModels() bool {
	if w.modelsRev != nil {
		_ = w.modelsRev.Get()
	}
	for _, d := range w.modelDrafts {
		if d.kind.Get() == app.ModelKindTTS {
			return true
		}
	}
	return false
}

func (w *Window) speechRateRow(sig *ui.Signal[int]) {
	w.speechRateRowWithLabel(i18n.SettingsRate, sig)
}

func (w *Window) speechRateRowWithLabel(label i18n.Key, sig *ui.Signal[int]) {
	w.settingRow(label, "", func() {
		speed := ui.NewSignal(1.0 + float64(sig.Peek())/100.0)
		ui.Watch(speed.Get, func(v, _ float64) {
			r := int(math.Round((v - 1.0) * 100))
			r = min(100, max(-50, r))
			if sig.Peek() != r {
				sig.Set(r)
			}
		})
		ui.Watch(sig.Get, func(r, _ int) {
			v := 1.0 + float64(r)/100.0
			if math.Abs(speed.Peek()-v) > 0.005 {
				speed.Set(v)
			}
		})
		ui.Row().Style(s.Width(220), s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
			choice.Slider(speed, choice.SliderProps{Min: 0.5, Max: 2.0, Step: 0.1}).Style(s.Grow(1))
			ui.Text(func() string { return formatSpeechRate(sig.Get()) }).Style(
				s.Width(38), s.TextAlign(s.End), s.FontSize(12.5), s.FontWeight(500),
				s.TextColor(theme.TokensOf().TextSecondary), s.FontFeatures("tnum"), s.SingleLine(true), s.NoShrink(true),
			)
		})
	})
}

func (w *Window) speechStepper(label i18n.Key, sig *ui.Signal[int], lo, hi int, format func(int) string) {
	w.settingRow(label, "", func() {
		stepperButtons(sig, lo, hi, 5, func() {
			ui.Text(func() string { return format(sig.Get()) }).Style(
				s.MinWidth(48), s.TextAlign(s.Center), s.FontSize(12.5), s.FontWeight(500),
				s.TextColor(theme.TokensOf().Text), s.FontFeatures("tnum"), s.SingleLine(true),
			)
		})
	})
}

func formatSpeechRate(v int) string {
	rate := 1.0 + float64(v)/100.0
	if v%10 == 0 {
		return fmt.Sprintf("%.1fx", rate)
	}
	return fmt.Sprintf("%.2fx", rate)
}

func formatSpeechVolume(v int) string {
	return fmt.Sprintf("%d%%", 100+v)
}

func formatSpeechPitch(v int) string {
	if v == 0 {
		return "0 Hz"
	}
	return fmt.Sprintf("%+d Hz", v)
}

func (w *Window) speechServiceSubtitle(ref string) string {
	switch ref {
	case "", tts.System:
		return w.tr(i18n.SettingsSpeechDescSystem)
	case tts.Edge:
		return w.tr(i18n.SettingsSpeechDescEdge)
	}
	md := w.findModelDraft(ref)
	if md == nil || md.kind.Get() != app.ModelKindTTS {
		return w.tr(i18n.TranslateMissing)
	}
	proto := md.protocol.Get()
	modelID := strings.TrimSpace(md.model.Get())
	voice := voiceDisplayName(proto, modelID, md.voice.Get())
	parts := []string{w.protocolLabel(app.ModelKindTTS, proto)}
	if modelID != "" {
		parts = append(parts, modelID)
	}
	if voice != "" {
		parts = append(parts, shortVoiceLabel(voice))
	}
	return strings.Join(parts, " · ")
}

func (w *Window) speechSection() {
	d := w.speech
	tk := theme.TokensOf()
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.settingsCard(func() {
			// Header row matching OCR & Translate card layout.
			ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(12), s.Align(s.Center)).Children(func() {
				iconBadge(lucide.Volume2(), macBlue, 28, 15, 7)
				ui.Column().Style(s.Grow(1), s.MinWidth(120), s.Gap(spacing.Inline)).Children(func() {
					ui.Text(func() string { return w.tr(i18n.SettingsSpeechService) }).Style(
						s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text), s.SingleLine(true),
					)
					ui.Text(func() string {
						if w.modelsRev != nil {
							_ = w.modelsRev.Get()
						}
						return w.speechServiceSubtitle(d.modelRef.Get())
					}).Style(s.FontSize(11.5), s.TextColor(tk.TextSecondary), s.SingleLine(true))
				})
				w.searchableSelect(
					d.modelRef,
					w.speechModelOptions,
					func() string { return w.tr(i18n.SettingsSpeechSelect) },
					func() string { return w.tr(i18n.SettingsModelsEmpty) },
					s.Px(260),
					w.hasCustomTTSModels,
				)
			})

			ui.Dynamic(func() {
				if w.modelsRev != nil {
					_ = w.modelsRev.Get()
				}
				ref := d.modelRef.Get()
				if ref == tts.Edge {
					w.edgeVoiceRows(d)
				}
				w.cardDivider()
				w.speechRateRow(d.rate)
				if ref == tts.Edge {
					w.cardDivider()
					w.speechStepper(i18n.SettingsPitch, d.pitch, -50, 50, formatSpeechPitch)
					w.cardDivider()
					w.speechStepper(i18n.SettingsVolume, d.volume, -90, 100, formatSpeechVolume)
				}
				w.cardDivider()
				w.speechTest(ref)
			})
		})

		// Unified footer below the card with quick links to edit or manage TTS models.
		ui.Row().Style(s.Width(s.Fill), s.Padding(6, tcCardPadX, 0, tcCardPadX), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text(func() string { return w.tr(i18n.SettingsSpeechHint) }).Style(
				s.Grow(1), s.MinWidth(0), s.FontSize(11.5), s.LineHeight(1.45), s.TextColor(tk.TextSecondary),
			)
			ui.Dynamic(func() {
				if w.modelsRev != nil {
					_ = w.modelsRev.Get()
				}
				ref := d.modelRef.Get()
				md := w.findModelDraft(ref)
				ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
					if md != nil && md.kind.Get() == app.ModelKindTTS {
						w.ghostAction(lucide.Pencil(), i18n.SettingsModelEdit, true, 0, func() {
							w.openModelForEdit(md.id, app.ModelKindTTS)
						})
					}
					w.ghostAction(lucide.SlidersHorizontal(), i18n.SettingsModelManage, true, 0, func() {
						w.openModelForEdit("", app.ModelKindTTS)
					})
				})
			})
		})
	})
}

func (w *Window) edgeVoiceRows(d speechDraft) {
	voice := func(title i18n.Key, sig *ui.Signal[string], voices []string) {
		w.cardDivider()
		w.settingRow(title, "", func() {
			w.searchableSelect(sig, func() []selectItem {
				opts := make([]selectItem, len(voices))
				for i, v := range voices {
					opts[i] = selectItem{Value: v, Label: v, Tooltip: v}
				}
				return opts
			}, func() string { return w.tr(i18n.SettingsSpeechSelectVoice) }, func() string { return w.tr(i18n.SettingsModelsEmpty) }, s.Px(260))
		})
	}
	voice(i18n.SettingsVoiceZH, d.zh, app.ChineseVoices)
	voice(i18n.SettingsVoiceEN, d.en, app.EnglishVoices)
}
