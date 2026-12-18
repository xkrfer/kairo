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
)

func TestLocalCredentialsRoundTripAndClear(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	cfg := DefaultConfig()
	cfg.Upload = UploadConfig{Enabled: true, Script: `export function upload(image) { /* local-only */ }`}
	cfg.Providers = []AIProvider{{ID: "one", BaseURL: "https://one.example", APIKey: "llm-test-secret"}}
	cfg.TTS.OpenAI.APIKey = "speech-test-secret"
	cfg.TTS.Volc.APIKey = "speech-test-token"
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
		for _, key := range []string{cfg.Providers[0].APIKey, cfg.TTS.OpenAI.APIKey, cfg.TTS.Volc.APIKey, cfg.Upload.Script} {
			if bytes.Contains(data, []byte(key)) || bytes.Contains(plain, []byte(key)) {
				t.Fatal("plaintext key in serialized config")
			}
		}
		out, err := LoadConfigFrom(path)
		if err != nil {
			t.Fatal(err)
		}
		if out.Upload != cfg.Upload || out.TTS != cfg.TTS || out.Providers[0].APIKey != "llm-test-secret" {
			t.Fatal("credentials lost on reload")
		}
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("preferences must be owner-only")
	}
	if info, err := os.Stat(filepath.Join(dir, credentialKeyFile)); err != nil || info.Mode().Perm() != 0600 || info.Size() != 32 {
		t.Fatal("expected a private 256-bit local key")
	}
	cfg.TTS.OpenAI.APIKey = ""
	if err := SaveConfigTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfigFrom(path)
	if err != nil || got.TTS.OpenAI.APIKey != "" || got.TTS.Volc.APIKey != cfg.TTS.Volc.APIKey {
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
	cfg.Upload = UploadConfig{Enabled: true, Provider: "s3", Script: "retained-script"}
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
	for _, private := range []string{s3.AccessKey, s3.SecretKey, cfg.Upload.Script} {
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
	if err != nil || got.Upload.Ready() || got.Upload.S3.AccessKey != "" || got.Upload.S3.SecretKey != "" || got.Upload.Script != cfg.Upload.Script {
		t.Fatal("changing the endpoint must invalidate only S3 credentials")
	}
}

func TestMigratePlaintextAndRejectInvalidCredentials(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	legacy := []byte(`{"providers":[{"id":"old","baseUrl":"https://old.example","apiKey":"legacy-test-value"}],"language":"en"}`)
	if err := os.WriteFile(path, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfigFrom(path)
	if err != nil || cfg.Providers[0].APIKey != "legacy-test-value" || cfg.Language != "en" {
		t.Fatal("migration failed")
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
	if err != nil || got.Providers[0].APIKey != "" {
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
	cfg := DefaultConfig()
	plain, _ := json.Marshal(map[string]string{cfg.TTS.Gemini.KeyRef("gemini"): "migration-test"})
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
		if err != nil || got.TTS.Gemini.APIKey != "migration-test" {
			t.Fatal("lost migrated value", err)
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
			cfg.Providers = []AIProvider{{ID: "one", BaseURL: "https://example.com"}}
			data, _ := json.Marshal(cfg) // v0.3.0–v0.3.2 did not include encryptedCredentials.
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			values := map[string]string{cfg.TTS.Volc.KeyRef("volcengine"): "test-access-token", `llm:["one","https://example.com"]`: "test-model-key"}
			if mode == "endpoint changed" {
				values[`llm:["two","https://other.example"]`] = "unmatched"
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
			} else if got.TTS.Volc.APIKey != "test-access-token" || got.Providers[0].APIKey != "test-model-key" {
				t.Fatal("missing migrated credentials")
			}
			store.denied = true
			reloaded, err := loadConfigFrom(path, store)
			if err != nil || reloaded.TTS.Volc.APIKey != got.TTS.Volc.APIKey || reloaded.Providers[0].APIKey != got.Providers[0].APIKey {
				t.Fatal("failed local reload", err)
			}
			got.Providers[0].APIKey, got.TTS.Volc.APIKey = "", ""
			if err := SaveConfigTo(path, got); err != nil {
				t.Fatal(err)
			}
			cleared, err := loadConfigFrom(path, store)
			if err != nil || cleared.TTS.Volc.APIKey != "" || cleared.Providers[0].APIKey != "" || store.reads != 1 {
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
	cfg.TTS.Gemini.APIKey = "replacement-test"
	if err := SaveConfigTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	reloaded, err := loadConfigFrom(path, store)
	if err != nil || reloaded.TTS.Gemini.APIKey != cfg.TTS.Gemini.APIKey || store.reads != 1 || store.deletes != 0 {
		t.Fatal("local credentials should work without Keychain access", err)
	}
}

func TestKeychainMigrationFailurePreservesOriginal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := DefaultConfig()
	data, _ := json.Marshal(cfg)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]string{cfg.TTS.OpenAI.KeyRef("openai"): "migration-test"})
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
