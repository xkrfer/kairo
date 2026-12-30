package app

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCaptureAndSpeechPreferencesRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := DefaultConfig()
	if cfg.TTS.ModelRef != "system" {
		t.Fatal("online speech must be opt-in")
	}
	cfg.TTS = normalizeTTS(TTSConfig{ModelRef: "edge", VoiceZH: ChineseVoices[1], VoiceEN: EnglishVoices[1], Rate: 25, Pitch: -5, Volume: 15}, nil)
	cfg.Capture.Templates[1].Name = "自定义橙色"
	cfg.Capture.Templates[1].ShadowBlur = 0
	cfg.Capture.Templates[1].Padding = 0
	if err := SaveConfigTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfigFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.TTS != cfg.TTS || !reflect.DeepEqual(got.Capture.Templates, cfg.Capture.Templates) {
		t.Fatalf("settings lost: %+v %+v", got.TTS, got.Capture.Templates)
	}
}

func TestRetiredCaptionPreferencesAreIgnoredOnUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	previous := `{
		"captions":{"asr":{"provider":"apple","appleLocale":"ja-JP"},"style":{"mode":"both"}},
		"shortcuts":{"captions":"Alt+J","captionPause":"Alt+P","captionLock":"Alt+L","captionMode":"Alt+M","grabTranslate":"Alt+D"},
		"translateTarget":"zh-CN","tts":{"provider":"system"},
		"upload":{"enabled":true,"provider":"custom"}
	}`
	if err := os.WriteFile(path, []byte(previous), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfigFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Shortcuts.GrabTranslate != "Alt+D" || cfg.TranslateTarget != LanguageZhCN || cfg.TTS.ModelRef != "system" || cfg.Upload.Enabled {
		t.Fatal("upgrading changed selection translation, speech, or failed to disable legacy custom upload")
	}
	if err := SaveConfigTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"caption`) {
		t.Fatal("obsolete settings or shortcuts survived a save")
	}
}

func TestGeminiDefaultMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	old := `{"tts":{"provider":"gemini","gemini":{"endpoint":"https://generativelanguage.googleapis.com/v1beta","model":"gemini-2.5-flash-preview-tts","voice":"Puck"}}}`
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfigFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := ResolveTTSModel(cfg, cfg.TTS.ModelRef)
	if !ok || m.Model != "gemini-3.8-flash-tts" || m.Voice != "Puck" {
		t.Fatalf("old Gemini preset did not migrate: %+v %+v", cfg.TTS, cfg.Models)
	}
	for i := range cfg.Models {
		if cfg.Models[i].ID == m.ID {
			cfg.Models[i].Model = "gemini-2.5-flash-preview-tts"
		}
	}
	if err := SaveConfigTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfigFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	gotModel, ok := ResolveTTSModel(got, got.TTS.ModelRef)
	if !ok || gotModel.Model != "gemini-2.5-flash-preview-tts" {
		t.Fatal("explicit model choice overwritten on reload")
	}
}

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if len(cfg.Models) != 0 {
		t.Fatalf("default models = %#v, want empty", cfg.Models)
	}
	if cfg.TranslateEngine != "" || cfg.OCREngine != EngineSystem {
		t.Fatalf("default engines = translate:%q ocr:%q, want '' / system", cfg.TranslateEngine, cfg.OCREngine)
	}
}

func TestConfigMissingFileReturnsDefaults(t *testing.T) {
	dir := t.TempDir()
	cfg, err := LoadConfigFrom(filepath.Join(dir, "Kairo", "config.json"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(cfg, DefaultConfig()) {
		t.Fatalf("cfg = %#v, want defaults", cfg)
	}
}

func TestConfigSaveAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Kairo", "config.json")
	in := Config{
		BaseURL:    "https://api.example.com/",
		Provider:   ProviderResponses,
		Model:      "gpt-4.1-mini",
		PinOpacity: 0.65,
	}
	if err := SaveConfigTo(path, in); err != nil {
		t.Fatalf("save: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("config mode = %o, want 600", perm)
	}
	out, err := LoadConfigFrom(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if out.BaseURL != "https://api.example.com" {
		t.Fatalf("endpoint = %q", out.BaseURL)
	}
	if out.Provider != ProviderResponses || out.Model != "gpt-4.1-mini" || out.PinOpacity != 0.65 {
		t.Fatalf("unexpected config: %#v", out)
	}
}

func TestConfigCorruptFileFallsBackSafely(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfigFrom(path)
	if err == nil {
		t.Fatal("expected an error for corrupt config")
	}
	if !reflect.DeepEqual(cfg, DefaultConfig()) {
		t.Fatalf("corrupt config did not fall back to defaults: %#v", cfg)
	}
}

func TestConfigSanitizesUnsafeValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"baseURL":"","provider":"ollama","model":"","pinOpacity":99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfigFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	def := DefaultConfig()
	if cfg.BaseURL != "" || cfg.Provider != ProviderOpenAI || cfg.Model != "" || cfg.PinOpacity != def.PinOpacity {
		t.Fatalf("unsanitized config: %#v", cfg)
	}
}

func TestConfigPinFollowSpacesAndNewShortcuts(t *testing.T) {
	def := DefaultConfig()
	if !def.PinFollowSpaces {
		t.Fatal("default PinFollowSpaces must be true")
	}
	if def.Shortcuts.PinFromClipboard != "Alt+3" {
		t.Fatalf("default clipboard pin shortcut = %q", def.Shortcuts.PinFromClipboard)
	}
	if def.Shortcuts.TogglePins == "" || def.Shortcuts.TogglePins == def.Shortcuts.PinFromClipboard {
		t.Fatalf("invalid default toggle pins shortcut = %q", def.Shortcuts.TogglePins)
	}
	path := filepath.Join(t.TempDir(), "Kairo", "config.json")
	in := DefaultConfig()
	in.PinFollowSpaces = false
	in.Shortcuts.PinFromClipboard = "Alt+Shift+3"
	in.Shortcuts.TogglePins = "Alt+Shift+H"
	if err := SaveConfigTo(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := LoadConfigFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if out.PinFollowSpaces || out.Shortcuts.PinFromClipboard != "Alt+Shift+3" || out.Shortcuts.TogglePins != "Alt+Shift+H" {
		t.Fatalf("roundtrip new fields mismatch: %#v shortcuts=%#v", out.PinFollowSpaces, out.Shortcuts)
	}
	legacyPath := filepath.Join(t.TempDir(), "legacy.json")
	if err := os.WriteFile(legacyPath, []byte(`{"ollamaBaseURL":"http://localhost:11434","provider":"ollama","pinOpacity":0.8}`), 0o600); err != nil {
		t.Fatal(err)
	}
	legacy, err := LoadConfigFrom(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	if legacy.BaseURL != DefaultBaseURL || legacy.Provider != ProviderOpenAI {
		t.Fatalf("legacy ollama config did not migrate to OpenAI: %#v", legacy)
	}
	if !legacy.PinFollowSpaces || legacy.Shortcuts.PinFromClipboard != "Alt+3" || legacy.Shortcuts != def.Shortcuts {
		t.Fatalf("legacy config did not default new fields: %#v", legacy)
	}
	if legacy.LaunchAtLogin || len(legacy.Models) != 0 || legacy.TranslateEngine != "" || legacy.OCREngine != EngineSystem {
		t.Fatalf("legacy config did not default v0.3 fields: %#v", legacy)
	}
}

func TestConfigV03EnginesAndSecretRedCheck(t *testing.T) {
	def := DefaultConfig()
	if def.LaunchAtLogin {
		t.Fatal("DefaultConfig LaunchAtLogin must be false")
	}
	if len(def.Models) != 0 || len(def.TranslationEngines) != 0 {
		t.Fatalf("default models/engines should be empty: %#v / %#v", def.Models, def.TranslationEngines)
	}
	const secret = "sk-super-secret-redcheck-value"
	cfg := def
	cfg.LaunchAtLogin = true
	cfg.TranslationEngines = []TranslationEngine{
		{ID: "openai-main", Type: EngineTypeOpenAI, Name: "OpenAI", BaseURL: "https://api.openai.com/", Model: "gpt-4o-mini", Enabled: true},
		{ID: "responses-main", Type: EngineTypeResponses, Name: "OpenAI Responses", BaseURL: "https://api.openai.com", Model: "gpt-4.1-mini", Enabled: false},
	}
	path := filepath.Join(t.TempDir(), "Kairo", "config.json")
	if err := SaveConfigTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, secret) || strings.Contains(text, `"apiKey"`) || strings.Contains(text, `"key"`) {
		t.Fatalf("config leaked secret fields: %s", text)
	}
	if !strings.Contains(text, `"keyRef": "translation.openai-main"`) || !strings.Contains(text, `"launchAtLogin": true`) {
		t.Fatalf("config missing keyRef/launchAtLogin: %s", text)
	}
	out, err := LoadConfigFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if !out.LaunchAtLogin || len(out.TranslationEngines) != 2 {
		t.Fatalf("reloaded config = %#v", out)
	}
	if out.TranslationEngines[0].BaseURL != "https://api.openai.com" || out.TranslationEngines[0].KeyRef != "translation.openai-main" {
		t.Fatalf("engine sanitization failed: %#v", out.TranslationEngines[0])
	}
	if out.TranslationEngines[1].KeyRef != "translation.responses-main" || out.TranslationEngines[1].Type != EngineTypeResponses {
		t.Fatalf("missing keyRef or type not preserved: %#v", out.TranslationEngines[1])
	}
	if len(ActiveTranslationEngines(out)) != 1 {
		t.Fatalf("active engines = %#v", ActiveTranslationEngines(out))
	}
	// Unknown plaintext apiKey fields supplied by a manual config are ignored.
	legacy := filepath.Join(t.TempDir(), "legacy.json")
	if err := os.WriteFile(legacy, []byte(`{"translationEngines":[{"id":"x","type":"openai","name":"X","apiKey":"`+secret+`","enabled":true}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadConfigFrom(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.TranslationEngines[0]; got.KeyRef != "translation.x" || strings.Contains(got.Name, secret) {
		t.Fatalf("unsafe engine config not sanitized: %#v", got)
	}
}
