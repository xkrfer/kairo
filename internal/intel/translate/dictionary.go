package translate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/xkrfer/kairo/internal/intel/ai"
)

var ErrDictionaryLanguage = errors.New("dictionary: English source required")

// DictionaryEntry is the structured result of a single-word dictionary lookup.
type DictionaryEntry struct {
	Word         string   `json:"word"`
	Phonetic     string   `json:"phonetic"`
	PartOfSpeech string   `json:"partOfSpeech"`
	Definitions  []string `json:"definitions"`
	Examples     []string `json:"examples"`
	Unstructured string   `json:"-"`
}

// IsSingleEnglishWord reports whether text is a single English word made only
// of ASCII letters with optional internal apostrophes or hyphens.
func IsSingleEnglishWord(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return false
	}
	letters := 0
	prevSep := false
	for i := 0; i < len(trimmed); i++ {
		b := trimmed[i]
		switch {
		case (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z'):
			letters++
			prevSep = false
		case b == '\'' || b == '-':
			if i == 0 || i == len(trimmed)-1 || prevSep {
				return false
			}
			prevSep = true
		default:
			return false
		}
	}
	return letters > 0 && !prevSep
}

// BuildDictionaryMessages builds a structured dictionary prompt requesting
// phonetics, part of speech, definitions and examples.
func BuildDictionaryMessages(word string, target Language) []ai.Message {
	word = strings.TrimSpace(word)
	target = NormalizeTarget(string(target))
	if target == LanguageAuto {
		target = LanguageZhCN
	}
	system := fmt.Sprintf(`You are a precise English dictionary. For the single English word provided, return ONLY a JSON object (no markdown, no extra text) with these fields:
{"word": string, "phonetic": string (IPA), "partOfSpeech": string, "definitions": [string, ...], "examples": [string, ...]}
Write definitions and example sentences in %s (%s). Keep definitions concise and accurate.`, languageName(target), target)
	return []ai.Message{
		{Role: "system", Content: system},
		{Role: "user", Content: word},
	}
}

// ParseDictionaryResponse parses a structured JSON dictionary response. It
// accepts JSON wrapped in markdown fences or surrounding prose. When the
// response is not structured JSON it returns ok=false so callers can display
// the raw text as a graceful fallback.
func ParseDictionaryResponse(raw string) (DictionaryEntry, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DictionaryEntry{}, false
	}
	candidate := trimmed
	if start := strings.Index(candidate, "{"); start >= 0 {
		if end := strings.LastIndex(candidate, "}"); end > start {
			candidate = candidate[start : end+1]
		}
	}
	var payload struct {
		Word         string          `json:"word"`
		Phonetic     string          `json:"phonetic"`
		PartOfSpeech json.RawMessage `json:"partOfSpeech"`
		Definitions  json.RawMessage `json:"definitions"`
		Examples     json.RawMessage `json:"examples"`
	}
	if err := json.Unmarshal([]byte(candidate), &payload); err != nil {
		return DictionaryEntry{}, false
	}
	entry := DictionaryEntry{
		Word:         strings.TrimSpace(payload.Word),
		Phonetic:     strings.TrimSpace(payload.Phonetic),
		PartOfSpeech: strings.Join(parseStringOrList(payload.PartOfSpeech), ", "),
		Definitions:  parseStringOrList(payload.Definitions),
		Examples:     parseStringOrList(payload.Examples),
	}
	if entry.Phonetic == "" && entry.PartOfSpeech == "" && len(entry.Definitions) == 0 && len(entry.Examples) == 0 {
		return DictionaryEntry{}, false
	}
	return entry, true
}

func parseStringOrList(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		single = strings.TrimSpace(single)
		if single == "" {
			return nil
		}
		return []string{single}
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		out := make([]string, 0, len(list))
		for _, item := range list {
			if s := strings.TrimSpace(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	var objects []map[string]any
	if err := json.Unmarshal(raw, &objects); err == nil {
		out := make([]string, 0, len(objects))
		for _, obj := range objects {
			if s, ok := obj["definition"].(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
				continue
			}
			if s, ok := obj["meaning"].(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	}
	return nil
}

// FormatDictionaryEntry renders a parsed entry for the result panel.
func FormatDictionaryEntry(entry DictionaryEntry, target Language) string {
	target = NormalizeTarget(string(target))
	labels := map[string]string{
		"phonetic": "Phonetic",
		"pos":      "Part of speech",
		"defs":     "Definitions",
		"examples": "Examples",
	}
	if target == LanguageZhCN {
		labels = map[string]string{
			"phonetic": "音标",
			"pos":      "词性",
			"defs":     "释义",
			"examples": "例句",
		}
	}
	var b strings.Builder
	word := entry.Word
	if word == "" {
		word = entry.Unstructured
	}
	if word == "" {
		return ""
	}
	b.WriteString(word)
	b.WriteByte('\n')
	if entry.Phonetic != "" {
		b.WriteString(labels["phonetic"])
		b.WriteString(": /")
		b.WriteString(strings.Trim(entry.Phonetic, "/"))
		b.WriteString("/\n")
	}
	if entry.PartOfSpeech != "" {
		b.WriteString(labels["pos"])
		b.WriteString(": ")
		b.WriteString(entry.PartOfSpeech)
		b.WriteByte('\n')
	}
	if len(entry.Definitions) > 0 {
		b.WriteString(labels["defs"])
		b.WriteString(":\n")
		for _, def := range entry.Definitions {
			b.WriteString("• ")
			b.WriteString(def)
			b.WriteByte('\n')
		}
	}
	if len(entry.Examples) > 0 {
		b.WriteString(labels["examples"])
		b.WriteString(":\n")
		for _, ex := range entry.Examples {
			b.WriteString("- ")
			b.WriteString(ex)
			b.WriteByte('\n')
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// DictionaryProvider emits a single formatted answer instead of streaming raw JSON.
type DictionaryProvider struct{ Client *ai.Client }

func (p DictionaryProvider) Translate(ctx context.Context, text string, target Language, onDelta func(string) error) (Result, error) {
	source, resolved := ResolveTarget(text, target)
	entry, raw, err := DefineWord(ctx, p.Client, text, resolved, nil)
	if err != nil {
		return Result{}, err
	}
	if entry.Unstructured == "" {
		raw = FormatDictionaryEntry(entry, resolved)
	}
	if onDelta != nil {
		err = onDelta(raw)
	}
	return Result{Source: source, Target: resolved, Text: raw}, err
}

// DefineWord requests a structured dictionary entry through the shared
// streaming LLM client. Errors never contain the word or response body.
func DefineWord(ctx context.Context, client *ai.Client, word string, target Language, onDelta func(string) error) (DictionaryEntry, string, error) {
	word = strings.TrimSpace(word)
	if word == "" {
		return DictionaryEntry{}, "", ErrEmptyText
	}
	if client == nil {
		return DictionaryEntry{}, "", errors.New("dictionary: provider unavailable")
	}
	if err := ctx.Err(); err != nil {
		return DictionaryEntry{}, "", err
	}
	messages := BuildDictionaryMessages(word, target)
	var out strings.Builder
	err := client.StreamChat(ctx, messages, func(delta string) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		out.WriteString(delta)
		if onDelta != nil {
			return onDelta(delta)
		}
		return nil
	})
	raw := out.String()
	entry, ok := ParseDictionaryResponse(raw)
	if !ok {
		entry = DictionaryEntry{Word: word, Unstructured: raw}
	} else if entry.Word == "" {
		entry.Word = word
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return entry, raw, err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return entry, raw, ctxErr
		}
		if strings.Contains(err.Error(), "HTTP ") {
			return entry, raw, fmt.Errorf("dictionary: request failed: %w", err)
		}
		return entry, raw, errors.New("dictionary: request failed")
	}
	return entry, raw, nil
}
