package translate

import (
	"context"
	"fmt"
	"testing"
)

type sessionProvider struct{ calls int }

func (p *sessionProvider) Translate(_ context.Context, _ string, target Language, delta func(string) error) (Result, error) {
	p.calls++
	if p.calls == 1 {
		return Result{}, context.Canceled
	}
	result := Result{Text: fmt.Sprint(p.calls), Target: target}
	return result, delta(result.Text)
}

func TestSessionReplaysOnlySuccessForMatchingModelAndTarget(t *testing.T) {
	var session Session
	provider := &sessionProvider{}
	a, b := session.Wrap("a", provider), session.Wrap("b", provider)
	if _, err := a.Translate(t.Context(), "input", LanguageDE, nil); err == nil {
		t.Fatal("expected cancellation")
	}
	check := func(p TranslateProvider, target Language, want string) {
		t.Helper()
		var out string
		result, err := p.Translate(t.Context(), "input", target, func(s string) error { out += s; return nil })
		if err != nil || result.Text != want || out != want {
			t.Fatalf("target %s: %q (stream %q), want %q, %v", target, result.Text, out, want, err)
		}
	}
	check(a, LanguageDE, "2")
	check(a, LanguageJA, "3")
	check(b, LanguageDE, "4")
	check(a, LanguageDE, "2")
	session.Forget("input", "a", LanguageDE)
	check(a, LanguageDE, "5")
	check(a, LanguageJA, "3")
	check(b, LanguageDE, "4")
	check(a, LanguageDE, "5")
}
