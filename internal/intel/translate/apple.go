package translate

import (
	"context"
	"errors"
	"strings"

	"github.com/xkrfer/kairo/internal/bridge"
)

var ErrNoDefinition = errors.New("dictionary: no local definition")

// AppleProvider never falls back to an online service.
type AppleProvider struct {
	Dictionary bool
	Source     Language
}

func (p AppleProvider) Translate(ctx context.Context, text string, target Language, onDelta func(string) error) (Result, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Result{}, ErrEmptyText
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	src, dst := ResolveLanguages(text, p.Source, target)
	var out string
	var err error
	if p.Dictionary {
		if src != LanguageEN {
			return Result{}, ErrDictionaryLanguage
		}
		out, err = bridge.DictionaryLookup(text)
		if err == nil && out == "" {
			err = ErrNoDefinition
		}
	} else {
		out, err = bridge.TranslateSystem(ctx, text, string(src), string(dst))
	}
	if err != nil {
		return Result{}, err
	}
	if err = ctx.Err(); err != nil {
		return Result{}, err
	}
	if onDelta != nil {
		err = onDelta(out)
	}
	return Result{Source: src, Target: dst, Text: out}, err
}
