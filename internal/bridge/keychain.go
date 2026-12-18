package bridge

import (
	"context"
	"errors"
	"strings"
	"sync"
)

// Keychain stores translation engine API keys by opaque reference identifier.
// Implementations must never write secret values to disk or logs.
type Keychain interface {
	Set(ctx context.Context, account, value string) error
	Get(ctx context.Context, account string) (string, error)
	Delete(ctx context.Context, account string) error
}

// ErrKeychainInvalid reports an empty account/value or NUL byte.
var ErrKeychainInvalid = errors.New("keychain: invalid argument")

func validKeychainAccount(account string) bool {
	return strings.TrimSpace(account) != "" && !strings.ContainsRune(account, 0)
}

func validKeychainValue(value string) bool {
	return value != "" && !strings.ContainsRune(value, 0)
}

// MemoryKeychain is a pure Go in-memory mock for tests and dependency injection.
type MemoryKeychain struct {
	mu     sync.RWMutex
	values map[string]string
}

// NewMemoryKeychain creates an empty in-memory secret store.
func NewMemoryKeychain() *MemoryKeychain {
	return &MemoryKeychain{values: make(map[string]string)}
}

// Set stores value for account in memory.
func (m *MemoryKeychain) Set(ctx context.Context, account, value string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validKeychainAccount(account) || !validKeychainValue(value) {
		return ErrKeychainInvalid
	}
	if m == nil {
		return errors.New("keychain: unavailable")
	}
	m.mu.Lock()
	if m.values == nil {
		m.values = make(map[string]string)
	}
	m.values[account] = value
	m.mu.Unlock()
	return nil
}

// Get returns the stored value or an empty string when absent.
func (m *MemoryKeychain) Get(ctx context.Context, account string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !validKeychainAccount(account) {
		return "", ErrKeychainInvalid
	}
	if m == nil {
		return "", errors.New("keychain: unavailable")
	}
	m.mu.RLock()
	value := m.values[account]
	m.mu.RUnlock()
	return value, nil
}

// Delete removes a stored value. Deleting a missing account succeeds.
func (m *MemoryKeychain) Delete(ctx context.Context, account string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validKeychainAccount(account) {
		return ErrKeychainInvalid
	}
	if m == nil {
		return errors.New("keychain: unavailable")
	}
	m.mu.Lock()
	delete(m.values, account)
	m.mu.Unlock()
	return nil
}
