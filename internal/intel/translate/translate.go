package translate

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode"

	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/intel/ai"
)

// Language is a BCP 47-ish language tag used by the translation pipeline.
type Language string

const (
	LanguageAuto Language = "auto"
	LanguageZhCN Language = "zh-CN"
	LanguageZhTW Language = "zh-TW"
	LanguageEN   Language = "en"
	LanguageJA   Language = "ja"
	LanguageKO   Language = "ko"
	LanguageFR   Language = "fr"
	LanguageDE   Language = "de"
	LanguageES   Language = "es"
	LanguageRU   Language = "ru"
	LanguagePT   Language = "pt"
	LanguageIT   Language = "it"
)

// IsAuto also treats a new request's zero value as automatic detection.
func (l Language) IsAuto() bool { return l == "" || l == LanguageAuto }

// ErrEmptyText is returned when there is no source text to translate.
var ErrEmptyText = errors.New("translate: empty text")

// Result reports the detected source language, resolved target and full translation.
type Result struct {
	Source Language
	Target Language
	Text   string
}

// TranslateProvider abstracts streaming translation engines.
type TranslateProvider interface {
	Translate(ctx context.Context, text string, target Language, onDelta func(string) error) (Result, error)
}

// Provider is an alias for TranslateProvider.
type Provider = TranslateProvider

// NormalizeTarget maps raw config/UI target values to a supported Language tag.
func NormalizeTarget(raw string) Language {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return LanguageAuto
	case "zh", "zh-cn", "zh-hans", "chinese":
		return LanguageZhCN
	case "zh-tw", "zh-hk", "zh-hant":
		return LanguageZhTW
	case "en", "en-us", "en-gb", "english":
		return LanguageEN
	case "ja", "jp", "japanese":
		return LanguageJA
	case "ko", "kr", "korean":
		return LanguageKO
	case "fr", "french":
		return LanguageFR
	case "de", "german":
		return LanguageDE
	case "es", "spanish":
		return LanguageES
	case "ru", "russian":
		return LanguageRU
	case "pt", "portuguese":
		return LanguagePT
	case "it", "italian":
		return LanguageIT
	default:
		return LanguageAuto
	}
}

// DetectLanguage shares the same source tag between auto direction, the
// original-text header and the offline translation session.
func DetectLanguage(text string) Language {
	// Bound recognition work for long OCR captures, preserving UTF-8 boundaries.
	for i := range text {
		if i >= 2048 {
			text = text[:i]
			break
		}
	}
	han, latin := 0, 0
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r):
			han++
		case unicode.Is(unicode.Latin, r):
			latin++
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			return LanguageJA
		case unicode.Is(unicode.Hangul, r):
			return LanguageKO
		}
	}
	if !IsSingleEnglishWord(text) {
		if tag := bridge.TextLanguage(text); tag != "" && tag != "und" {
			if lang := NormalizeTarget(tag); lang != LanguageAuto {
				return lang
			}
			return Language(tag)
		}
	}
	if han > 0 && han >= latin {
		return LanguageZhCN
	}
	return LanguageEN
}

// ResolveTarget returns the detected source and effective target language.
// In auto mode Chinese translates to English and all other languages translate
// to Chinese.
func ResolveTarget(text string, requested Language) (source, target Language) {
	return ResolveLanguages(text, LanguageAuto, requested)
}

// ResolveLanguages applies a manual source before resolving an automatic target.
func ResolveLanguages(text string, source, requested Language) (Language, Language) {
	if source.IsAuto() {
		source = DetectLanguage(text)
	}
	requested = NormalizeTarget(string(requested))
	if requested != LanguageAuto {
		return source, requested
	}
	if source == LanguageZhCN || source == LanguageZhTW {
		return source, LanguageEN
	}
	return source, LanguageZhCN
}

// LLMProvider translates through the shared OpenAI / Responses streaming LLM client.
type LLMProvider struct {
	Client *ai.Client
	Source Language
}

// NewLLMProvider constructs a streaming translation provider using httpClient.
// httpClient should be the Coordinator's shared aiHTTP client.
func NewLLMProvider(baseURL, provider, model string, httpClient *http.Client) *LLMProvider {
	return &LLMProvider{Client: ai.NewClient(baseURL, provider, model, httpClient)}
}

// NewLLMProviderWithKey constructs a streaming translation provider with an
// optional Bearer API key.
func NewLLMProviderWithKey(baseURL, provider, model, apiKey string, httpClient *http.Client) *LLMProvider {
	return &LLMProvider{Client: ai.NewClientWithKey(baseURL, provider, model, apiKey, httpClient)}
}

func languageName(lang Language) string {
	switch lang {
	case LanguageZhCN:
		return "Simplified Chinese"
	case LanguageZhTW:
		return "Traditional Chinese"
	case LanguageJA:
		return "Japanese"
	case LanguageKO:
		return "Korean"
	case LanguageFR:
		return "French"
	case LanguageDE:
		return "German"
	case LanguageES:
		return "Spanish"
	case LanguageRU:
		return "Russian"
	case LanguagePT:
		return "Portuguese"
	case LanguageIT:
		return "Italian"
	default:
		return "English"
	}
}

// Translate streams the translation delta-by-delta. Errors never contain the
// source text, translation text or upstream response body.
func (p *LLMProvider) Translate(ctx context.Context, text string, target Language, onDelta func(string) error) (Result, error) {
	if strings.TrimSpace(text) == "" {
		return Result{}, ErrEmptyText
	}
	if p == nil || p.Client == nil {
		return Result{}, errors.New("translate: provider unavailable")
	}
	source, resolvedTarget := ResolveLanguages(text, p.Source, target)
	result := Result{Source: source, Target: resolvedTarget}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	instruction := "Detect the source language automatically."
	if !p.Source.IsAuto() {
		instruction = fmt.Sprintf("Treat the source text as %s (%s).", languageName(source), source)
	}
	system := fmt.Sprintf("You are a translation engine. Translate the user's text into %s (%s). %s Output only the translation, with no explanations or extra commentary.", languageName(resolvedTarget), resolvedTarget, instruction)
	messages := []ai.Message{
		{Role: "system", Content: system},
		{Role: "user", Content: text},
	}
	var out strings.Builder
	err := p.Client.StreamChat(ctx, messages, func(delta string) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		out.WriteString(delta)
		if onDelta != nil {
			if err := onDelta(delta); err != nil {
				return err
			}
		}
		return nil
	})
	result.Text = out.String()
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return result, err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return result, ctxErr
		}
		if strings.Contains(err.Error(), "HTTP ") {
			return result, fmt.Errorf("translate: request failed: %w", err)
		}
		return result, errors.New("translate: request failed")
	}
	return result, nil
}
