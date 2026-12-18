package i18n

import (
	"context"
	"fmt"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Manager owns the active locale signal and resolves auto mode through a
// LocaleResolver.
type Manager struct {
	mu        sync.RWMutex
	mode      string
	locale    Locale
	resolver  LocaleResolver
	current   *ui.Signal[Locale]
	listeners []func(Locale)
}

// NewManager creates a manager in mode (auto/zh-CN/en). The resolver is only
// called when mode is auto; nil resolves to en.
func NewManager(mode string, resolver LocaleResolver) *Manager {
	m := &Manager{
		mode:     NormalizeLanguageMode(mode),
		resolver: resolver,
	}
	locale := m.resolveMode(m.mode)
	m.locale = locale
	m.current = ui.NewSignal(locale)
	return m
}

func (m *Manager) resolveMode(mode string) Locale {
	switch mode {
	case string(LocaleZhCN):
		return LocaleZhCN
	case string(LocaleEN):
		return LocaleEN
	}
	if m.resolver == nil {
		return LocaleEN
	}
	raw, err := m.resolver.SystemLocale(context.Background())
	if err != nil {
		return LocaleEN
	}
	return ResolveLocale(raw)
}

// Locale returns the current locale without subscribing to reactive updates.
func (m *Manager) Locale() Locale {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.locale
}

// Current returns the reactive locale signal.
func (m *Manager) Current() *ui.Signal[Locale] {
	return m.current
}

// Mode returns the configured language mode.
func (m *Manager) Mode() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.mode
}

// SetMode switches between auto, zh-CN and en, updating the reactive signal
// immediately and notifying listeners. Call it on the UI/main thread.
func (m *Manager) SetMode(mode string) Locale {
	normalized := NormalizeLanguageMode(mode)
	locale := m.resolveMode(normalized)
	m.mu.Lock()
	m.mode = normalized
	previous := m.locale
	m.locale = locale
	listeners := append([]func(Locale){}, m.listeners...)
	m.mu.Unlock()
	if previous != locale || m.current.Peek() != locale {
		m.current.Set(locale)
	}
	for _, fn := range listeners {
		fn(locale)
	}
	return locale
}

// OnChange registers a callback invoked after SetMode changes the locale.
func (m *Manager) OnChange(fn func(Locale)) {
	if fn == nil {
		return
	}
	m.mu.Lock()
	m.listeners = append(m.listeners, fn)
	m.mu.Unlock()
}

// T returns the translation for key in the current locale. Reading the locale
// signal here subscribes UI bindings so text updates immediately on switch.
func (m *Manager) T(key Key) string {
	return Translate(m.current.Get(), key)
}

// TNow returns the translation for key using the current locale without
// subscribing, safe for background goroutines that need a label.
func (m *Manager) TNow(key Key) string {
	return Translate(m.Locale(), key)
}

// TF formats the translation for key with args.
func (m *Manager) TF(key Key, args ...any) string {
	return fmt.Sprintf(m.TNow(key), args...)
}

// TFReactive formats the translation while subscribing to locale changes.
func (m *Manager) TFReactive(key Key, args ...any) string {
	return fmt.Sprintf(m.T(key), args...)
}
