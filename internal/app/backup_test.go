package app

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/xkrfer/kairo/internal/capture"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/ai"
)

func TestBackupRoundTripKeepsCredentialsLocal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.kairo")
	cfg := DefaultConfig()
	cfg.Language = LanguageEN
	cfg.Capture.Templates[0].Name = "My preset"
	cfg.Providers = []AIProvider{{ID: "one", Name: "Provider", BaseURL: "https://one.example", APIKey: "source-private", Models: []ProviderModel{{ID: "vision", Vision: true}}}}
	cfg.OCREngine = "one/vision"
	cfg.TTS.OpenAI.APIKey = "speech-private"
	cfg.TTS.Custom.Script = "private-script"
	cfg.Upload = UploadConfig{Enabled: true, Script: "private-upload-script"}
	cfg.Upload.S3.Bucket = "private-upload-bucket"
	actions := []ai.Action{{ID: "custom-1", Name: "Review", Prompt: "Explain", SupportsText: true}}
	if err := NewBackup(cfg, actions).Save(path); err != nil {
		t.Fatal(err)
	}
	if cfg.Providers[0].APIKey == "" {
		t.Fatal("export changed the live provider")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"source-private", "speech-private", "private-script", "private-upload-script", "private-upload-bucket", `"upload"`, "encryptedCredentials"} {
		if bytes.Contains(data, []byte(private)) {
			t.Fatal("private data present in backup")
		}
	}
	local := DefaultConfig()
	local.Providers = []AIProvider{{ID: "one", BaseURL: "https://one.example", APIKey: "local"}}
	local.TTS.OpenAI.APIKey = "local-speech"
	b, err := LoadBackup(path, local)
	if err != nil {
		t.Fatal(err)
	}
	if b.Models.Providers[0].APIKey != "local" || b.Speech.OpenAI.APIKey != "local-speech" || b.Speech.Custom != local.TTS.Custom {
		t.Fatal("local service settings were lost")
	}
	if b.Models.OCREngine != cfg.OCREngine || b.General.Language != cfg.Language || !reflect.DeepEqual(*b.Capture, cfg.Capture) || !reflect.DeepEqual(*b.Actions, actions) {
		t.Fatal("backup did not round-trip")
	}
	local.Providers[0].BaseURL = "https://other.example"
	local.TTS.OpenAI.Endpoint = "https://other.example"
	b, err = LoadBackup(path, local)
	if err != nil || b.Models.Providers[0].APIKey != "" || b.Speech.OpenAI.APIKey != "" {
		t.Fatal("keys crossed endpoint boundaries", err)
	}
}

func TestOneShotOCRDoesNotChangeDefaults(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Providers = []AIProvider{{ID: "demo", Name: "Demo", BaseURL: "https://example.invalid", Models: []ProviderModel{{ID: "vision", Vision: true}, {ID: "plain"}}}}
	c := &Coordinator{cfg: cfg, aiHTTP: &http.Client{}, bundle: i18n.NewManager("en", nil), history: capture.NewHistory(1)}
	opts := c.ocrEngines()
	if len(opts) != 2 || !opts[0].Local || opts[1].ID != "demo/vision" {
		t.Fatal("incorrect retry engine list", opts)
	}
	chosen := c.ocrPlan("demo/vision")
	def := c.ocrPlan("")
	if chosen.OCREngine != "demo/vision" || def.OCREngine != EngineSystem {
		t.Fatal("retry affected default OCR")
	}
}

func TestLegacyCloudOCRFallsBackToSystem(t *testing.T) {
	for _, legacy := range []string{"builtin:baidu-ocr", "builtin:youdao-ocr"} {
		cfg := DefaultConfig()
		cfg.OCREngine = legacy
		got := sanitizeConfig(cfg)
		if got.OCREngine != EngineSystem {
			t.Fatalf("legacy %q resolved to %q, want %q", legacy, got.OCREngine, EngineSystem)
		}
	}
}

func TestRejectInvalidBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.kairo")
	for _, raw := range []string{
		`{"version":"kairo-backup/v2","actions":[]}`,
		`{"version":"kairo-backup/v1"}`,
		`{"version":"kairo-backup/v1","actions":[]} {}`,
		`{"version":"kairo-backup/v1","actions":[],"encryptedCredentials":"data"}`,
		`{"version":"kairo-backup/v1","shortcuts":{"capture":"Alt+1"}}`,
		`{"version":"kairo-backup/v1","speech":{"provider":"custom","custom":{"script":"untrusted"}}}`,
		`{"version":"kairo-backup/v1","actions":[{"id":"explain","name":"name","prompt":"prompt"}]}`,
	} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadBackup(path, DefaultConfig()); err == nil {
			t.Errorf("accepted invalid backup: %s", raw)
		}
	}
}

func TestBackupExcludesClipboardHistoryData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.kairo")
	cfg := DefaultConfig()
	cfg.ClipboardHistory.Enabled = true
	cfg.ClipboardHistory.IgnoreApps = []string{"com.example.secretapp"}
	if err := NewBackup(cfg, nil).Save(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Shortcuts (incl. the clipboardHistory accelerator) may travel, but
	// history entries, ignore lists and key material must never leak.
	for _, banned := range []string{"com.example.secretapp", "encryptedCredentials", "kairo-clip", `"clipboardHistory":{`} {
		if bytes.Contains(data, []byte(banned)) {
			t.Fatalf("backup leaked %q", banned)
		}
	}
	if !bytes.Contains(data, []byte(`"clipboardHistory": "Alt+V"`)) {
		t.Fatal("shortcut accelerator should be exported")
	}
}

func TestBackupRejectsUnknownClipboardHistoryField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.kairo")
	raw := `{"version":"kairo-backup/v1","clipboardHistory":{"enabled":true,"entries":["secret"]}}`
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadBackup(path, DefaultConfig()); err == nil {
		t.Fatal("strict decode must reject unknown clipboardHistory section")
	}
	raw2 := `{"version":"kairo-backup/v1","shortcuts":{"capture":"Alt+1","clipboardHistory":"Alt+V","unknownField":"x"}}`
	if err := os.WriteFile(path, []byte(raw2), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadBackup(path, DefaultConfig()); err == nil {
		t.Fatal("strict decode must reject unknown shortcut field")
	}
}

func TestLegacyBackupWithoutClipboardHistoryImports(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.kairo")
	cfg := DefaultConfig()
	// Simulate a pre-clipboardHistory backup by stripping the field.
	legacy := NewBackup(cfg, nil)
	legacy.Shortcuts.ClipboardHistory = ""
	if err := legacy.Save(path); err != nil {
		t.Fatal(err)
	}
	b, err := LoadBackup(path, DefaultConfig())
	if err != nil {
		t.Fatalf("legacy backup must import: %v", err)
	}
	if b.Shortcuts == nil || b.Shortcuts.ClipboardHistory != DefaultShortcuts().ClipboardHistory {
		t.Fatalf("clipboardHistory not backfilled: %+v", b.Shortcuts)
	}
	// Conflict in the backfilled value still rejects.
	bad := NewBackup(cfg, nil)
	bad.Shortcuts.ClipboardHistory = bad.Shortcuts.Capture
	rawPath := filepath.Join(t.TempDir(), "conflict.kairo")
	if err := bad.Save(rawPath); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadBackup(rawPath, DefaultConfig()); err == nil {
		t.Fatal("conflicting clipboardHistory shortcut must reject")
	}
}
