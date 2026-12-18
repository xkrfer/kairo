package i18n

import (
	"context"
	"strings"
)

// Locale is one of the two UI languages supported by Kairo.
type Locale string

// Status labels use the interface language, unlike the language picker,
// which lists languages by their own names.
var languageNames = map[string]struct{ zh, en string }{
	"zh-CN": {"中文", "Chinese"},
	"zh-TW": {"繁体中文", "Traditional Chinese"},
	"en":    {"英语", "English"},
	"ja":    {"日语", "Japanese"},
	"ko":    {"韩语", "Korean"},
	"fr":    {"法语", "French"},
	"de":    {"德语", "German"},
	"es":    {"西班牙语", "Spanish"},
	"ru":    {"俄语", "Russian"},
	"pt":    {"葡萄牙语", "Portuguese"},
	"it":    {"意大利语", "Italian"},
}

func (l Locale) LanguageName(code string) string {
	names := languageNames[code]
	if l == LocaleZhCN {
		return names.zh
	}
	return names.en
}

func (m *Manager) TranslationDirection(source, target string) string {
	l := m.Locale()
	from, to := l.LanguageName(source), l.LanguageName(target)
	if from == "" {
		return to
	}
	if to == "" {
		return from
	}
	return from + " → " + to
}

const (
	LocaleZhCN Locale = "zh-CN"
	LocaleEN   Locale = "en"

	ModeAuto = "auto"
)

// LocaleResolver reads the macOS preferred language tag. It is an interface so
// the resolution rules stay testable without the native bridge.
type LocaleResolver interface {
	SystemLocale(ctx context.Context) (string, error)
}

// FuncResolver adapts a function to LocaleResolver.
type FuncResolver func(ctx context.Context) (string, error)

// SystemLocale implements LocaleResolver.
func (f FuncResolver) SystemLocale(ctx context.Context) (string, error) {
	return f(ctx)
}

// ResolveLocale maps a raw system or user locale tag to a supported locale.
// Any tag beginning with "zh" becomes zh-CN; everything else, including empty
// input, becomes en.
func ResolveLocale(raw string) Locale {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if strings.HasPrefix(trimmed, "zh") {
		return LocaleZhCN
	}
	return LocaleEN
}

// NormalizeLanguageMode keeps only supported config modes: auto, zh-CN, en.
func NormalizeLanguageMode(mode string) string {
	trimmed := strings.TrimSpace(mode)
	switch strings.ToLower(trimmed) {
	case ModeAuto, "":
		return ModeAuto
	case "zh-cn", "zh":
		return string(LocaleZhCN)
	case "en", "en-us", "en-gb":
		return string(LocaleEN)
	default:
		return ModeAuto
	}
}
