package app

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

// Keep the original on-disk format so pre-Keychain configs work as-is.
const credentialKeyFile = ".credentials.key"
const credentialVersion = "kairo:v1:"

var ErrCredentials = errors.New("config: local credentials unavailable")
var ErrCredentialImport = errors.New("config: legacy credentials unavailable")
var ErrCredentialCleanup = errors.New("config: legacy credentials retained")

type configFile struct {
	Config
	// Missing: possible Keychain build. Explicit empty: locally cleared.
	Credentials *string `json:"encryptedCredentials"`
}

// Only an upgrade of the installed configuration can access the old item.
type legacyCredentialStore interface {
	Get(context.Context, string) (string, error)
	Delete(context.Context, string) error
}

var configMu sync.Mutex

func credentialAccount(path string) string {
	return fmt.Sprintf("credentials.v1.%x", sha256.Sum256([]byte(filepath.Clean(path))))
}

// Publish a fully written key without replacing one created concurrently.
func createCredentialKey(path string) error {
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".key-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if _, err = f.Write(key[:]); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Link(f.Name(), path); err != nil && !os.IsExist(err) {
		return err
	}
	return nil
}

func credentialCipher(configPath string, create bool) (cipher.AEAD, error) {
	path := filepath.Join(filepath.Dir(configPath), credentialKeyFile)
	flags := os.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_NONBLOCK
	f, err := os.OpenFile(path, flags, 0)
	if create && os.IsNotExist(err) {
		if createCredentialKey(path) != nil {
			return nil, ErrCredentials
		}
		f, err = os.OpenFile(path, flags, 0)
	}
	if err != nil {
		return nil, ErrCredentials
	}
	defer func() { _ = f.Close() }()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Mode().Perm() != 0600 || stat.Size() != 32 {
		return nil, ErrCredentials
	}
	var key [32]byte
	if _, err := f.ReadAt(key[:], 0); err != nil {
		return nil, ErrCredentials
	}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, ErrCredentials
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// ClipboardKey returns the raw 32-byte local key shared with credential
// encryption, creating it when missing. The key never leaves this process
// except into the private clipboard store cipher.
func ClipboardKey() ([]byte, error) {
	path, err := ConfigPath()
	if err != nil {
		return nil, ErrCredentials
	}
	keyPath := filepath.Join(filepath.Dir(path), credentialKeyFile)
	flags := os.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_NONBLOCK
	f, err := os.OpenFile(keyPath, flags, 0)
	if err != nil && os.IsNotExist(err) {
		if cerr := createCredentialKey(keyPath); cerr != nil {
			return nil, ErrCredentials
		}
		f, err = os.OpenFile(keyPath, flags, 0)
	}
	if err != nil {
		return nil, ErrCredentials
	}
	defer func() { _ = f.Close() }()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Mode().Perm() != 0600 || stat.Size() != 32 {
		return nil, ErrCredentials
	}
	key := make([]byte, 32)
	if _, err := f.ReadAt(key, 0); err != nil {
		return nil, ErrCredentials
	}
	return key, nil
}

// ClipboardDir returns the private clipboard history directory.
func ClipboardDir() (string, error) {
	path, err := ConfigPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "clipboard"), nil
}

// Match keys by exact service identity rather than slice position. Editing an
// endpoint in the JSON must never route a saved credential to another host.
func (cfg *Config) credentialSlots() map[string]*string {
	slots := make(map[string]*string)
	s3ID := fmt.Sprintf("upload:s3:%x", sha256.Sum256([]byte(cfg.Upload.S3.Endpoint)))
	slots[s3ID+":access"] = &cfg.Upload.S3.AccessKey
	slots[s3ID+":secret"] = &cfg.Upload.S3.SecretKey
	for i := range cfg.Models {
		m := &cfg.Models[i]
		id, _ := json.Marshal([2]string{m.ID, m.BaseURL})
		slots["model:"+string(id)] = &m.APIKey
	}
	return slots
}

func (cfg *Config) sealCredentials(path string) (string, error) {
	values := make(map[string]string)
	for id, slot := range cfg.credentialSlots() {
		if value := strings.TrimSpace(*slot); value != "" {
			values[id] = value
		}
	}
	if len(values) == 0 {
		return "", nil
	}
	aead, err := credentialCipher(path, true)
	if err != nil {
		return "", ErrCredentials
	}
	plain, err := json.Marshal(values)
	if err != nil {
		return "", ErrCredentials
	}
	sealed := aead.Seal(nil, nil, plain, []byte(credentialVersion))
	return credentialVersion + base64.StdEncoding.EncodeToString(sealed), nil
}

func (cfg *Config) applyCredentials(values map[string]string) {
	for id, slot := range cfg.credentialSlots() {
		*slot = values[id]
	}
}

func (cfg *Config) applyCredentialsPreservingMigrated(values map[string]string) {
	for id, slot := range cfg.credentialSlots() {
		if v, ok := values[id]; ok {
			*slot = v
		}
	}
}

func openCredentials(path, stored string) (map[string]string, error) {
	if stored == "" {
		return nil, nil
	}
	encoded, ok := strings.CutPrefix(stored, credentialVersion)
	if !ok {
		return nil, ErrCredentials
	}
	sealed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, ErrCredentials
	}
	aead, err := credentialCipher(path, false)
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, nil, sealed, []byte(credentialVersion))
	var values map[string]string
	if err != nil || json.Unmarshal(plain, &values) != nil || values == nil {
		return nil, ErrCredentials
	}
	return values, nil
}

func (cfg *Config) migrateKeychain(path string, store legacyCredentialStore) error {
	ctx, account := context.Background(), credentialAccount(path)
	raw, err := store.Get(ctx, account)
	if err != nil {
		return ErrCredentialImport
	}
	var values map[string]string
	if raw != "" {
		if json.Unmarshal([]byte(raw), &values) != nil || values == nil {
			return ErrCredentialImport
		}
		cfg.applyCredentials(values)
	}
	if saveConfigLocked(path, *cfg) != nil {
		return ErrCredentials
	}
	if raw == "" {
		return nil
	}
	// Never remove the only copy, including keys for unmatched endpoints.
	data, err := os.ReadFile(path)
	var saved configFile
	if err != nil || json.Unmarshal(data, &saved) != nil || saved.Credentials == nil {
		return ErrCredentials
	}
	restored, err := openCredentials(path, *saved.Credentials)
	if err != nil {
		return ErrCredentials
	}
	if !maps.Equal(restored, values) || store.Delete(ctx, account) != nil {
		return ErrCredentialCleanup
	}
	return nil
}
