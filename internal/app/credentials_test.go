package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/xkrfer/kairo/internal/intel/tts"
)

func TestLocalCredentialsRoundTripAndClear(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	cfg := DefaultConfig()
	cfg.Upload = UploadConfig{Enabled: true}
	cfg.Upload.S3.Bucket = "captures"
	cfg.Upload.S3.AccessKey = "s3-access-secret"
	cfg.Upload.S3.SecretKey = "s3-key-secret"
	cfg.Models = []ModelConfig{
		{ID: "one", Name: "One", Kind: ModelKindLLM, Protocol: ProviderOpenAI, BaseURL: "https://one.example", APIKey: "llm-test-secret", Model: "gpt-4o-mini"},
		{ID: "tts-openai", Name: "OpenAI TTS", Kind: ModelKindTTS, Protocol: tts.OpenAI, BaseURL: "https://api.openai.com", APIKey: "speech-test-secret", Model: "gpt-4o-mini-tts", Voice: "alloy"},
		{ID: "tts-volc", Name: "Volc TTS", Kind: ModelKindTTS, Protocol: tts.Volc, BaseURL: "https://openspeech.bytedance.com/api/v3/tts/unidirectional", APIKey: "speech-test-token", AppID: "app-1", Model: "seed-tts-2.0", Voice: "zh_female_vv_uranus_bigtts"},
	}
	var previous []byte
	for range 2 {
		if err := SaveConfigTo(path, cfg); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !json.Valid(data) || !bytes.Contains(data, []byte(credentialVersion)) || bytes.Equal(previous, data) {
			t.Fatal("expected fresh ciphertext on each save")
		}
		previous = data
		plain, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{cfg.Models[0].APIKey, cfg.Models[1].APIKey, cfg.Models[2].APIKey, cfg.Upload.S3.AccessKey, cfg.Upload.S3.SecretKey} {
			if bytes.Contains(data, []byte(key)) || bytes.Contains(plain, []byte(key)) {
				t.Fatal("plaintext key in serialized config")
			}
		}
		out, err := LoadConfigFrom(path)
		if err != nil {
			t.Fatal(err)
		}
		if out.Upload != cfg.Upload || len(out.Models) != 3 ||
			out.Models[0].APIKey != "llm-test-secret" ||
			out.Models[1].APIKey != "speech-test-secret" ||
			out.Models[2].APIKey != "speech-test-token" {
			t.Fatal("credentials lost on reload")
		}
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("preferences must be owner-only")
	}
	if info, err := os.Stat(filepath.Join(dir, credentialKeyFile)); err != nil || info.Mode().Perm() != 0600 || info.Size() != 32 {
		t.Fatal("expected a private 256-bit local key")
	}
	cfg.Models[1].APIKey = ""
	if err := SaveConfigTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfigFrom(path)
	if err != nil || got.Models[1].APIKey != "" || got.Models[2].APIKey != cfg.Models[2].APIKey {
		t.Fatal("clear affected wrong service")
	}
	if err := SaveConfigTo(path, DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || bytes.Contains(data, []byte(credentialVersion)) {
		t.Fatal("cleared credentials left a payload behind")
	}
}

func TestUploadCredentialsBoundToEndpoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := DefaultConfig()
	cfg.Upload = UploadConfig{Enabled: true}
	s3 := &cfg.Upload.S3
	s3.Endpoint, s3.Bucket, s3.Region, s3.Prefix = "https://storage.example", "screenshots", "auto", "work"
	s3.AccessKey, s3.SecretKey = "local-access-id", "local-secret-value"
	if err := SaveConfigTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{s3.AccessKey, s3.SecretKey} {
		if bytes.Contains(data, []byte(private)) {
			t.Fatal("plaintext upload credentials in config")
		}
	}
	got, err := LoadConfigFrom(path)
	if err != nil || got.Upload != cfg.Upload || !got.Upload.Ready() {
		t.Fatal("upload config did not round trip")
	}
	data = bytes.ReplaceAll(data, []byte("storage.example"), []byte("other.example"))
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	got, err = LoadConfigFrom(path)
	if err != nil || got.Upload.Ready() || got.Upload.S3.AccessKey != "" || got.Upload.S3.SecretKey != "" {
		t.Fatal("changing the endpoint must invalidate S3 credentials")
	}
}

func TestMigratePlaintextAndLegacyProvidersAndTTS(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	legacy := []byte(`{"providers":[{"id":"old","name":"Old","baseUrl":"https://old.example","apiKey":"legacy-test-value","models":[{"id":"gpt-4o","vision":true}]}],"language":"en"}`)
	if err := os.WriteFile(path, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfigFrom(path)
	if err != nil || len(cfg.Models) != 1 || cfg.Models[0].ID != "old/gpt-4o" || cfg.Models[0].APIKey != "legacy-test-value" || !cfg.Models[0].Vision || cfg.Language != "en" {
		t.Fatalf("migration failed: %+v, %v", cfg.Models, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || bytes.Contains(data, []byte("legacy-test-value")) {
		t.Fatal("migration left plaintext")
	}
	other := bytes.ReplaceAll(data, []byte("old.example"), []byte("other.example"))
	if err := os.WriteFile(path, other, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfigFrom(path)
	if err != nil || got.Models[0].APIKey != "" {
		t.Fatal("key followed changed endpoint")
	}
}

func TestReadExistingEncryptedCredentials(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	keyPath := filepath.Join(dir, credentialKeyFile)
	if err := os.WriteFile(keyPath, make([]byte, 32), 0600); err != nil {
		t.Fatal(err)
	}
	aead, err := credentialCipher(path, false)
	if err != nil {
		t.Fatal(err)
	}
	geminiSvc := tts.DefaultService(tts.Gemini)
	cfg := DefaultConfig()
	cfg.TTS.ModelRef = ""
	cfg.TTS.LegacyProvider = tts.Gemini
	cfg.TTS.LegacyGemini = &geminiSvc
	plain, _ := json.Marshal(map[string]string{geminiSvc.KeyRef(tts.Gemini): "migration-test"})
	sealed := aead.Seal(nil, nil, plain, []byte(credentialVersion))
	stored := credentialVersion + base64.StdEncoding.EncodeToString(sealed)
	data, _ := json.Marshal(configFile{Config: cfg, Credentials: &stored})
	bad := bytes.Replace(data, []byte(credentialVersion), []byte(credentialVersion+"AAAA"), 1)
	if err := os.WriteFile(path, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfigFrom(path); !errors.Is(err, ErrCredentials) {
		t.Fatal("accepted corrupt credentials")
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfigFrom(path); !errors.Is(err, ErrCredentials) {
		t.Fatal("ignored missing key")
	}
	if _, err := os.Stat(keyPath); !os.IsNotExist(err) {
		t.Fatal("missing key must not be regenerated when loading")
	}
	if err := os.WriteFile(keyPath, make([]byte, 32), 0600); err != nil {
		t.Fatal(err)
	}
	store := &legacyStore{denied: true}
	for range 2 {
		got, err := loadConfigFrom(path, store)
		m, ok := ResolveTTSModel(got, got.TTS.ModelRef)
		if err != nil || !ok || m.APIKey != "migration-test" {
			t.Fatal("lost migrated value", err, ok, m)
		}
	}
	if raw, err := os.ReadFile(path); err != nil || !bytes.Equal(raw, data) || store.reads != 0 {
		t.Fatal("loading an encrypted configuration should not migrate it")
	}
}

type legacyStore struct {
	account, raw   string
	reads, deletes int
	denied, keep   bool
}

func (s *legacyStore) Get(_ context.Context, account string) (string, error) {
	s.reads++
	if s.denied || s.account != account {
		return "", errors.New("denied")
	}
	return s.raw, nil
}

func (s *legacyStore) Delete(_ context.Context, account string) error {
	s.deletes++
	if s.keep || s.account != account {
		return errors.New("denied")
	}
	s.raw = ""
	return nil
}

func TestKeychainMigrationOnlyOnce(t *testing.T) {
	for _, mode := range []string{"normal", "empty", "delete denied", "endpoint changed"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			cfg := DefaultConfig()
			cfg.Models = []ModelConfig{
				{ID: "one", Name: "One", Kind: ModelKindLLM, Protocol: ProviderOpenAI, BaseURL: "https://example.com", Model: "gpt-4o"},
				{ID: "tts-volc", Name: "Volc", Kind: ModelKindTTS, Protocol: tts.Volc, BaseURL: "https://openspeech.bytedance.com/api/v3/tts/unidirectional", AppID: "app", Model: "seed-tts-2.0", Voice: "v"},
			}
			data, _ := json.Marshal(cfg)
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			values := map[string]string{
				`model:["one","https://example.com"]`: "test-model-key",
				`model:["tts-volc","https://openspeech.bytedance.com/api/v3/tts/unidirectional"]`: "test-access-token",
			}
			if mode == "endpoint changed" {
				values[`model:["two","https://other.example"]`] = "unmatched"
			}
			raw, _ := json.Marshal(values)
			store := &legacyStore{account: credentialAccount(path), raw: string(raw), keep: mode == "delete denied"}
			if mode == "empty" {
				store.raw = ""
			}
			got, err := loadConfigFrom(path, store)
			retained := store.keep || mode == "endpoint changed"
			if retained && !errors.Is(err, ErrCredentialCleanup) || !retained && err != nil {
				t.Fatal(err)
			}
			if (store.raw != "") != retained {
				t.Fatal("wrong legacy cleanup result")
			}
			if mode == "empty" {
				if _, err := os.Stat(filepath.Join(filepath.Dir(path), credentialKeyFile)); !os.IsNotExist(err) {
					t.Fatal("empty config created an encryption key")
				}
			} else if got.Models[0].APIKey != "test-model-key" || got.Models[1].APIKey != "test-access-token" {
				t.Fatal("missing migrated credentials")
			}
			store.denied = true
			reloaded, err := loadConfigFrom(path, store)
			if err != nil || reloaded.Models[0].APIKey != got.Models[0].APIKey || reloaded.Models[1].APIKey != got.Models[1].APIKey {
				t.Fatal("failed local reload", err)
			}
			got.Models[0].APIKey, got.Models[1].APIKey = "", ""
			if err := SaveConfigTo(path, got); err != nil {
				t.Fatal(err)
			}
			cleared, err := loadConfigFrom(path, store)
			if err != nil || cleared.Models[0].APIKey != "" || cleared.Models[1].APIKey != "" || store.reads != 1 {
				t.Fatal("revisited old secrets after clearing", err)
			}
		})
	}
}

func TestReenterCredentialsAfterDeniedMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"language":"en"}`), 0600); err != nil {
		t.Fatal(err)
	}
	store := &legacyStore{denied: true}
	cfg, err := loadConfigFrom(path, store)
	if !errors.Is(err, ErrCredentialImport) || cfg.Language != LanguageEN {
		t.Fatal("expected usable preferences after denied access", err)
	}
	cfg.Models = []ModelConfig{{ID: "tts-1", Name: "Gemini TTS", Kind: ModelKindTTS, Protocol: tts.Gemini, BaseURL: "https://generativelanguage.googleapis.com/v1beta", APIKey: "replacement-test", Model: "gemini-3.8-flash-tts", Voice: "Kore"}}
	if err := SaveConfigTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	reloaded, err := loadConfigFrom(path, store)
	if err != nil || len(reloaded.Models) != 1 || reloaded.Models[0].APIKey != "replacement-test" || store.reads != 1 || store.deletes != 0 {
		t.Fatal("local credentials should work without Keychain access", err)
	}
}

func TestKeychainMigrationFailurePreservesOriginal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := DefaultConfig()
	cfg.Models = []ModelConfig{{ID: "m1", Name: "OpenAI", Kind: ModelKindLLM, Protocol: ProviderOpenAI, BaseURL: "https://api.openai.com", Model: "gpt-4o-mini"}}
	data, _ := json.Marshal(cfg)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]string{`model:["m1","https://api.openai.com"]`: "migration-test"})
	store := &legacyStore{account: credentialAccount(path), raw: string(raw), denied: true}
	for _, failure := range []string{"denied", "bad local key"} {
		want := ErrCredentialImport
		if failure == "bad local key" {
			want = ErrCredentials
			store.denied = false
			if err := os.WriteFile(filepath.Join(filepath.Dir(path), credentialKeyFile), []byte("short"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := loadConfigFrom(path, store); !errors.Is(err, want) {
			t.Fatal("expected migration error", failure)
		}
		if saved, err := os.ReadFile(path); err != nil || !bytes.Equal(saved, data) || store.deletes != 0 {
			t.Fatal("lost original credentials", failure)
		}
	}
}
