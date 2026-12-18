package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestConfigLegacyFieldsBackwardCompatible(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Kairo", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := `{"ollamaBaseURL":"http://127.0.0.1:11434","provider":"openai","model":"legacy-model","pinOpacity":0.72}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfigFrom(path)
	if err != nil {
		t.Fatalf("load legacy config: %v", err)
	}
	if cfg.BaseURL != "http://127.0.0.1:11434" || cfg.Provider != ProviderOpenAI || cfg.Model != "legacy-model" || cfg.PinOpacity != 0.72 {
		t.Fatalf("legacy fields lost: %#v", cfg)
	}
	def := DefaultConfig()
	if cfg.Language != def.Language || cfg.TranslateTarget != def.TranslateTarget || cfg.VisionModel != def.VisionModel || cfg.Shortcuts != def.Shortcuts {
		t.Fatalf("new fields did not default: got %#v want %#v", cfg, def)
	}
}

func TestConfigExtendedFieldsSaveReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Kairo", "config.json")
	in := DefaultConfig()
	in.VisionModel = "llava:latest"
	in.TranslateTarget = "en"
	in.Language = "zh-CN"
	in.Shortcuts = ShortcutConfig{
		Capture:             "Alt+2",
		ScreenshotTranslate: "Alt+Shift+S",
		SilentOCR:           "Alt+C",
		GrabTranslate:       "Option+D",
		ScreenshotAI:        "Alt+Q",
	}
	if err := SaveConfigTo(path, in); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 0600", info.Mode().Perm())
	}
	out, err := LoadConfigFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if out.Language != "zh-CN" || out.TranslateTarget != "en" || out.VisionModel != "llava:latest" {
		t.Fatalf("extended fields mismatch: %#v", out)
	}
	if out.Shortcuts.Capture != "Alt+2" || out.Shortcuts.GrabTranslate != "Alt+D" || out.Shortcuts.ScreenshotTranslate != "Alt+Shift+S" {
		t.Fatalf("shortcuts mismatch: %#v", out.Shortcuts)
	}
}

func TestConfigSanitizesInvalidExtendedValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	raw := `{"language":"fr","translateTarget":"xx","shortcuts":{"capture":"bad","screenshotTranslate":"Alt+D","silentOCR":"Alt+D","grabTranslate":"Alt+D","inputTranslate":"Alt+A","screenshotAI":"Alt+Q"}}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfigFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Language != LanguageAuto || cfg.TranslateTarget != TranslateTargetAuto {
		t.Fatalf("language/target not sanitized: %#v", cfg)
	}
	if err := ValidateShortcuts(cfg.Shortcuts); err != nil {
		t.Fatalf("sanitized shortcuts still invalid: %v (%#v)", err, cfg.Shortcuts)
	}
}

func TestNormalizeShortcutFormatAndAliases(t *testing.T) {
	good := map[string]string{
		"Alt+D":             "Alt+D",
		"Option+D":          "Alt+D",
		"alt+shift+s":       "Alt+Shift+S",
		"Cmd+Shift+S":       "Super+Shift+S",
		"Ctrl+F5":           "Ctrl+F5",
		"Ctrl+`":            "Ctrl+`",
		"control+backquote": "Ctrl+`",
		"Ctrl+Shift+grave":  "Ctrl+Shift+`",
		"Alt+,":             "Alt+,",
	}
	for raw, want := range good {
		got, err := NormalizeShortcut(raw)
		if err != nil || got != want {
			t.Errorf("NormalizeShortcut(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	bad := []string{"", "D", "Alt+", "Alt", "Hyper+D", "Alt+Foo", "Alt+A+B"}
	for _, raw := range bad {
		if _, err := NormalizeShortcut(raw); !errors.Is(err, ErrShortcutFormat) {
			t.Errorf("NormalizeShortcut(%q) err = %v, want format error", raw, err)
		}
	}
}

func TestShortcutConflictDetection(t *testing.T) {
	sc := DefaultShortcuts()
	sc.ScreenshotAI = "Option+D" // conflicts with GrabTranslate Alt+D after normalization
	if err := ValidateShortcuts(sc); !errors.Is(err, ErrShortcutConflict) {
		t.Fatalf("err = %v, want conflict", err)
	}
	prev, next, ok := FindShortcutConflict(sc)
	if !ok || prev != ShortcutGrabTranslate || next != ShortcutScreenshotAI {
		t.Fatalf("conflict = %s/%s ok=%v", prev, next, ok)
	}
	sc.ScreenshotAI = "Alt+Shift+D"
	if err := ValidateShortcuts(sc); err != nil {
		t.Fatalf("valid shortcuts rejected: %v", err)
	}
}
