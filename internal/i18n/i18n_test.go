package i18n

import (
	"context"
	"testing"
)

func TestResolveLocaleRules(t *testing.T) {
	cases := map[string]Locale{
		"zh-Hans-CN": LocaleZhCN,
		"zh-Hant-TW": LocaleZhCN,
		"zh-CN":      LocaleZhCN,
		"zh":         LocaleZhCN,
		"en-US":      LocaleEN,
		"en":         LocaleEN,
		"ja-JP":      LocaleEN,
		"":           LocaleEN,
		"   ":        LocaleEN,
	}
	for raw, want := range cases {
		if got := ResolveLocale(raw); got != want {
			t.Errorf("ResolveLocale(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestManagerAutoAndManualSwitch(t *testing.T) {
	systemTag := "zh-Hans-CN"
	resolver := FuncResolver(func(ctx context.Context) (string, error) {
		return systemTag, nil
	})
	m := NewManager(ModeAuto, resolver)
	if got := m.Locale(); got != LocaleZhCN {
		t.Fatalf("auto locale = %q, want zh-CN", got)
	}
	changes := 0
	m.OnChange(func(Locale) { changes++ })

	if got := m.SetMode("en"); got != LocaleEN {
		t.Fatalf("manual en = %q", got)
	}
	if m.Locale() != LocaleEN || m.Current().Peek() != LocaleEN {
		t.Fatalf("locale signal did not update to en")
	}
	if m.TNow(TrayPreferences) == "" || m.TNow(TrayPreferences) == "tray.preferences" {
		t.Fatalf("missing en translation for preferences")
	}
	enLabel := m.TNow(TrayPreferences)

	if got := m.SetMode(ModeAuto); got != LocaleZhCN {
		t.Fatalf("auto zh = %q", got)
	}
	if m.TNow(TrayPreferences) == enLabel {
		t.Fatalf("auto zh did not change translation label")
	}
	systemTag = "en-GB"
	if got := m.SetMode(ModeAuto); got != LocaleEN {
		t.Fatalf("auto en = %q", got)
	}
	if changes != 3 {
		t.Fatalf("listener calls = %d, want 3", changes)
	}
}

func TestManagerResolverFailureFallsBackToEnglish(t *testing.T) {
	resolver := FuncResolver(func(context.Context) (string, error) {
		return "", context.DeadlineExceeded
	})
	m := NewManager("auto", resolver)
	if m.Locale() != LocaleEN {
		t.Fatalf("fallback locale = %q, want en", m.Locale())
	}
}

func TestDictionaryKeyCompleteness(t *testing.T) {
	keys := AllKeys()
	seen := map[Key]bool{}
	for _, k := range keys {
		if seen[k] {
			t.Fatalf("duplicate key in AllKeys: %q", k)
		}
		seen[k] = true
	}
	for _, locale := range []Locale{LocaleZhCN, LocaleEN} {
		dict := DictionaryFor(locale)
		for _, k := range keys {
			if dict[k] == "" {
				t.Errorf("locale %s missing translation for %q", locale, k)
			}
		}
		for k := range dict {
			if !seen[k] {
				t.Errorf("locale %s has dictionary key %q not listed in AllKeys", locale, k)
			}
		}
	}
	for _, k := range keys {
		if Translate(LocaleZhCN, k) == Translate(LocaleEN, k) {
			// Some proper nouns/abbreviations intentionally match (OCR, AI, English, OpenAI, Responses).
			switch k {
			case ActionOCR, ActionAI, SettingsOCR, SettingsProviders, SettingsLanguageEnglish, SettingsTargetEnglish,
				SettingsProviderOpenAI, SettingsProviderResponses, SettingsEngineTypeOpenAI, SettingsEngineTypeResponses,
				SettingsModelVision, SettingsModelText,
				SettingsLanguageZhCN, SettingsTargetZhCN, SettingsTargetZhTW,
				SettingsTargetJA, SettingsTargetKO, SettingsTargetFR, SettingsTargetDE, SettingsTargetES, SettingsTargetRU, SettingsTargetPT, SettingsTargetIT,
				TrayCapture:
				continue
			}
		}
		if got := Translate("unknown", k); got == string(k) {
			t.Errorf("unexpected fallback for defined key %q", k)
		}
	}
}
