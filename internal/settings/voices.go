package settings

import (
	_ "embed"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/intel/tts"
	"github.com/xkrfer/kairo/internal/layout"
)

// Volcengine's public synthesis voices (generation, speaker ID, display name).
// https://www.volcengine.com/docs/6561/1257544 (excludes S2S-only voices)
// https://www.volcengine.com/docs/doubao-voice/voice-list-3-0-1
//
//go:embed volc_voices.tsv
var volcVoices string

type voiceOption struct{ id, name string }

func voiceOptions(provider, model string) []voiceOption {
	model = strings.ToLower(strings.TrimSpace(model))
	var names string
	var out []voiceOption
	switch provider {
	case tts.OpenAI:
		names = "alloy ash ballad cedar coral echo fable marin nova onyx sage shimmer verse"
		if model == "tts-1" || model == "tts-1-hd" {
			names = "alloy ash coral echo fable nova onyx sage shimmer"
		}
	case tts.Gemini:
		names = "Achernar Achird Algenib Algieba Alnilam Aoede Autonoe Callirrhoe Charon Despina Enceladus Erinome Fenrir Gacrux Iapetus Kore Laomedeia Leda Orus Puck Pulcherrima Rasalgethi Sadachbia Sadaltager Schedar Sulafat Umbriel Vindemiatrix Zephyr Zubenelgenubi"
	case tts.Volc:
		for row := range strings.Lines(volcVoices) {
			generation, rest, _ := strings.Cut(row, "\t")
			if strings.HasPrefix(model, "seed-tts-") && !strings.HasPrefix(model, "seed-tts-"+generation+".") {
				continue
			}
			id, name, _ := strings.Cut(strings.TrimSpace(rest), "\t")
			out = append(out, voiceOption{id, name})
		}
	case tts.MOSS:
		out = append(out, voiceOption{tts.DefaultService(tts.MOSS).Voice, "MOSS Default"})
	}
	for name := range strings.FieldsSeq(names) {
		out = append(out, voiceOption{name, name})
	}
	return out
}

func voiceDisplayName(provider, model, voiceID string) string {
	voiceID = strings.TrimSpace(voiceID)
	if voiceID == "" {
		return ""
	}
	for _, opt := range voiceOptions(provider, model) {
		if opt.id == voiceID {
			return opt.name
		}
	}
	return voiceID
}

// shortVoiceLabel shortens raw UUID voice IDs (e.g. MOSS) for compact UI rows
// while leaving human-readable voice names intact.
func shortVoiceLabel(voice string) string {
	voice = strings.TrimSpace(voice)
	if len(voice) == 36 && voice[8] == '-' && voice[13] == '-' && voice[18] == '-' && voice[23] == '-' {
		return voice[:8] + "…" + voice[len(voice)-4:]
	}
	return voice
}

// Bind directly to the editable ID: choosing a suggestion is optional, and a
// model change must not discard a custom or newly released voice.
func voicePicker(provider string, modelSig, voiceSig *ui.Signal[string], label, placeholder string) {
	tk := theme.TokensOf()
	cb := ui.ComboboxBase(voiceSig)
	cb.Input.Placeholder(placeholder).Label(label).FocusRing(false).Style(
		s.Width(s.Fill), s.Height(tcControlHeight), s.Padding(0, 32, 0, 8), s.Radius(tk.BorderRadiusSM),
		s.BorderWidth(1), s.BorderColor(tk.Border), s.Background(tk.BgContainer), s.FontSize(12.5),
		s.TextColor(tk.Text), s.PlaceholderColor(tk.TextPlaceholder), s.Focused(s.BorderColor(tk.Primary)),
	)
	ui.Icon(lucide.ChevronDown()).Style(s.Position(s.Absolute), s.Right(8), s.Top(6), s.FontSize(14), s.TextColor(tk.TextSecondary)).
		HitTest(func(float32, float32, ui.Rect) bool { return false })
	cb.Popup(func(panel ui.Element) {
		panel = layout.Configure(panel.Style(s.Padding(4), s.Radius(tk.BorderRadius), s.Overflow(s.Scroll), s.MaxHeight(224), s.Background(tk.BgElevated)), tk)
		tk.Elevate(panel, theme.BoxShadowSecondary)
		options := voiceOptions(provider, modelSig.Peek())
		panel.Children(func() {
			ui.For(func() []voiceOption {
				q := strings.ToLower(strings.TrimSpace(cb.Filter()))
				if q == "" {
					return options
				}
				var matches []voiceOption
				for _, v := range options {
					if strings.Contains(strings.ToLower(v.name), q) || strings.Contains(strings.ToLower(v.id), q) {
						matches = append(matches, v)
					}
				}
				return matches
			}, func(v voiceOption) string { return v.id }, func(v voiceOption) {
				cb.Item(v.id).Label(v.name).Style(s.Padding(8), s.Gap(8), s.Align(s.Center), s.NoShrink(true),
					s.Radius(tk.BorderRadiusSM), s.Cursor(s.CursorPointer), s.FontSize(12.5), s.TextColor(tk.Text),
					s.Checked(s.Background(tk.FillSecondary)), s.Hover(s.Background(tk.FillTertiary))).Children(func() {
					ui.Text(v.name).Style(s.SingleLine(true), s.NoShrink(true))
					if v.name != v.id {
						ui.Text(v.id).Style(s.SingleLine(true), s.MinWidth(0), s.FontSize(11), s.TextColor(tk.TextSecondary))
					}
				})
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4, MatchWidth: true})
}
