package settings

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/intel/tts"
)

func TestVoiceCatalog(t *testing.T) {
	for _, tc := range []struct{ provider, model, want, exclude string }{
		{tts.OpenAI, "tts-1-hd", "ash", "marin"},
		{tts.OpenAI, "gpt-4o-mini-tts", "cedar", "Kore"},
		{tts.Gemini, "", "Zubenelgenubi", "alloy"},
		{tts.Volc, "seed-tts-2.0", "zh_female_vv_uranus_bigtts", "multi_female_tuanzi_v3_uranus_bigtts"},
		{tts.Volc, "seed-tts-3.0", "multi_female_tuanzi_v3_uranus_bigtts", "zh_female_vv_uranus_bigtts"},
		{tts.Volc, "custom", "zh_female_vv_uranus_bigtts", ""},
	} {
		seen := map[string]bool{}
		for _, v := range voiceOptions(tc.provider, tc.model) {
			if seen[v.id] || v.id == "" || v.name == "" {
				t.Fatalf("invalid voice: %+v", v)
			}
			seen[v.id] = true
		}
		if !seen[tc.want] || seen[tc.exclude] {
			t.Errorf("wrong voices for %s %s", tc.provider, tc.model)
		}
	}
}

func TestVoicePicker(t *testing.T) {
	def := tts.DefaultService(tts.Volc)
	modelSig := ui.NewSignal(def.Model)
	voiceSig := ui.NewSignal(def.Voice)
	v := ui.NewTester(func() { serviceRow("Speaker", func() { voicePicker(tts.Volc, modelSig, voiceSig, "Voice ID", "") }) }, 600, 360)
	defer v.Close()
	if err := v.Click("Voice ID"); err != nil {
		t.Fatal(err)
	}
	if err := v.Click("团子 2.0"); err != nil {
		t.Fatal(err)
	}
	if voiceSig.Peek() != "zh_female_tuanzi_uranus_bigtts" {
		t.Fatal("selection must store the ID")
	}
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("云舟")
	if !v.HasText("云舟 2.0") || v.HasText("团子 2.0") {
		t.Fatal("name filter failed")
	}
	v.Key(0, ui.KeyEnter)
	if voiceSig.Peek() != "zh_male_m191_uranus_bigtts" {
		t.Fatal("keyboard selection failed")
	}
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("my-voice-id")
	v.ClickAt(ui.Point{X: 20, Y: 290})
	if voiceSig.Peek() != "my-voice-id" {
		t.Fatal("custom ID lost on blur")
	}
}
