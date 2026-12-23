package settings

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/tts"
	"github.com/xkrfer/kairo/internal/layout"
)

type serviceDraft struct {
	endpoint, model, voice, appID, script, secret *ui.Signal[string]
}

func (d serviceDraft) service() tts.Service {
	return tts.Service{Endpoint: strings.TrimSpace(d.endpoint.Peek()), Model: strings.TrimSpace(d.model.Peek()), Voice: strings.TrimSpace(d.voice.Peek()), AppID: strings.TrimSpace(d.appID.Peek()), Script: d.script.Peek(), APIKey: strings.TrimSpace(d.secret.Peek())}
}

type speechDraft struct {
	provider            *ui.Signal[string]
	services            map[string]serviceDraft
	zh, en              *ui.Signal[string]
	rate, pitch, volume *ui.Signal[int]
}

func newSpeechDraft(t app.TTSConfig) speechDraft {
	d := speechDraft{provider: ui.NewSignal(t.Provider), services: make(map[string]serviceDraft), zh: ui.NewSignal(t.VoiceZH), en: ui.NewSignal(t.VoiceEN), rate: ui.NewSignal(t.Rate), pitch: ui.NewSignal(t.Pitch), volume: ui.NewSignal(t.Volume)}
	for id, svc := range map[string]tts.Service{tts.OpenAI: t.OpenAI, tts.Gemini: t.Gemini, tts.Volc: t.Volc, tts.Custom: t.Custom} {
		d.services[id] = serviceDraft{endpoint: ui.NewSignal(svc.Endpoint), model: ui.NewSignal(svc.Model), voice: ui.NewSignal(svc.Voice), appID: ui.NewSignal(svc.AppID), script: ui.NewSignal(svc.Script), secret: ui.NewSignal(svc.APIKey)}
	}
	return d
}

func (d speechDraft) config() app.TTSConfig {
	return app.TTSConfig{Provider: d.provider.Peek(), OpenAI: d.services[tts.OpenAI].service(), Gemini: d.services[tts.Gemini].service(), Volc: d.services[tts.Volc].service(), Custom: d.services[tts.Custom].service(), VoiceZH: d.zh.Peek(), VoiceEN: d.en.Peek(), Rate: d.rate.Peek(), Pitch: d.pitch.Peek(), Volume: d.volume.Peek()}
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
	for id, d := range w.speech.services {
		if id != w.speech.provider.Peek() && d.secret.Peek() == "" {
			continue
		}
		if !d.service().Valid(id) {
			w.saveIsError.Set(true)
			w.saveStatus.Set(w.trNow(i18n.SettingsSpeechInvalid))
			return false
		}
	}
	return true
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

func (w *Window) speechSection() {
	d := w.speech
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		w.settingsCard(func() {
			serviceRow(w.tr(i18n.SettingsSpeechService), func() {
				w.compactSelect(d.provider, func() []field.SelectOption {
					return []field.SelectOption{
						{Value: tts.System, Label: "macOS"}, {Value: tts.Edge, Label: "Edge TTS"}, {Value: tts.OpenAI, Label: "OpenAI"},
						{Value: tts.Gemini, Label: "Gemini"}, {Value: tts.Volc, Label: w.tr(i18n.SettingsSpeechVolc)}, {Value: tts.Custom, Label: w.tr(i18n.SettingsSpeechCustom)},
					}
				}, func() string { return w.tr(i18n.SettingsSpeechSelect) }, s.Fill)
			})
		})
		w.cardFooter(i18n.SettingsSpeechHint)
	})
	ui.DynamicOn(d.provider.Get, func(provider string) {
		switch provider {
		case tts.Edge:
			w.edgeSettings(d)
		case tts.OpenAI, tts.Gemini, tts.Volc, tts.Custom:
			w.speechService(provider, d.services[provider])
		}
		w.speechTest(provider)
	})
}

func (w *Window) edgeSettings(d speechDraft) {
	w.settingsCard(func() {
		voice := func(title i18n.Key, sig *ui.Signal[string], voices []string) {
			serviceRow(w.tr(title), func() {
				w.searchableSelect(sig, func() []field.SelectOption {
					opts := make([]field.SelectOption, len(voices))
					for i, v := range voices {
						opts[i] = field.SelectOption{Value: v, Label: v}
					}
					return opts
				}, func() string { return w.tr(i18n.SettingsSpeechSelectVoice) }, func() string { return w.tr(i18n.SettingsNoModels) }, s.Fill)
			})
		}
		voice(i18n.SettingsVoiceZH, d.zh, app.ChineseVoices)
		w.cardDivider()
		voice(i18n.SettingsVoiceEN, d.en, app.EnglishVoices)
		w.cardDivider()
		w.speechStepper(i18n.SettingsRate, d.rate, -50, 100, formatSpeechRate)
		w.cardDivider()
		w.speechStepper(i18n.SettingsPitch, d.pitch, -50, 50, formatSpeechPitch)
		w.cardDivider()
		w.speechStepper(i18n.SettingsVolume, d.volume, -90, 100, formatSpeechVolume)
	})
}

func (w *Window) speechService(provider string, d serviceDraft) {
	clearKeyOnEndpointChange(d.endpoint, d.secret)
	example := tts.DefaultService(provider)
	if provider == tts.Custom {
		example.Endpoint = "https://api.example.com/v1/audio/speech"
	}
	w.settingsCard(func() {
		input := func(label string, sig *ui.Signal[string], placeholder string) {
			serviceRow(label, func() {
				field.Input(sig, field.InputProps{Size: theme.Small, Placeholder: placeholder}).Label(label).Style(s.MinWidth(0))
			})
			w.cardDivider()
		}
		input(w.tr(i18n.SettingsBaseURL), d.endpoint, example.Endpoint)
		label, placeholder := "API Key", w.tr(i18n.SettingsEngineKeyPlaceholder)
		if provider == tts.Volc {
			input("App ID", d.appID, w.tr(i18n.SettingsSpeechAppIDPlaceholder))
			input("Resource ID", d.model, example.Model)
			label, placeholder = "Access Token", w.tr(i18n.SettingsSpeechTokenPlaceholder)
		} else {
			input(w.tr(i18n.SettingsSpeechModel), d.model, example.Model)
		}
		voiceLabel := w.tr(i18n.SettingsSpeechVoice)
		if provider == tts.Custom {
			input(voiceLabel, d.voice, example.Voice)
		} else {
			serviceRow(voiceLabel, func() { voicePicker(provider, d, voiceLabel, example.Voice) })
			w.cardDivider()
		}
		serviceRow(label, func() {
			// Reserve room inside the field beside the built-in visibility toggle.
			field.InputPassword(d.secret, field.InputProps{Size: theme.Small, Placeholder: placeholder}).Label(label).Style(s.Padding(0, 24, 0, 0))
			ui.Show(func() bool { return d.secret.Get() != "" }, func() {
				action.ActionIcon(lucide.CircleX(), action.ActionIconProps{
					BlockSize: 20, GlyphSize: 14, Title: w.tr(i18n.SettingsEngineKeyClear),
				}).Style(s.Position(s.Absolute), s.Right(29), s.Top(3)).OnClick(func() { d.secret.Set("") })
			})
		})
		if provider != tts.Gemini {
			w.cardDivider()
			w.speechStepper(i18n.SettingsRate, w.speech.rate, -50, 100, formatSpeechRate)
		}
	})
	if provider == tts.Custom {
		w.cardFooter(i18n.SettingsSpeechScript)
		layout.Configure(field.TextArea(d.script, field.TextAreaProps{Placeholder: tts.ExampleScript, MinRows: 8, MaxRows: 18}), nil).Style(s.Font("monospace"), s.FontSize(12), s.Width(s.Fill))
	}
}
