package translate

import (
	"context"
	"strings"
	"sync"
)

// Session is scoped to a single source and configuration. Only completed
// answers are reused when switching targets.
type Session struct {
	Source  Language // Fixed for the lifetime of this cache, including auto mode.
	mu      sync.Mutex
	results map[sessionEntry]Result
}

type sessionEntry struct {
	text   string
	engine string
	target Language
}

type cachedProvider struct {
	session  *Session
	id       string
	provider TranslateProvider
}

func (s *Session) Wrap(id string, provider TranslateProvider) TranslateProvider {
	return cachedProvider{s, id, provider}
}

// Forget lets an explicit retranslation replace just this cached answer.
func (s *Session) Forget(text, engine string, target Language) {
	s.mu.Lock()
	delete(s.results, sessionEntry{text, engine, target})
	s.mu.Unlock()
}

func (p cachedProvider) Translate(ctx context.Context, text string, target Language, delta func(string) error) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	id := sessionEntry{text, p.id, target}
	s := p.session
	s.mu.Lock()
	hit, ok := s.results[id]
	s.mu.Unlock()
	if ok {
		if delta != nil {
			return hit, delta(hit.Text)
		}
		return hit, nil
	}
	result, err := p.provider.Translate(ctx, text, target, delta)
	if err == nil && strings.TrimSpace(result.Text) != "" && len(result.Text) <= 256*1024 {
		s.mu.Lock()
		defer s.mu.Unlock()
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		if s.results == nil || len(s.results) >= 24 {
			s.results = make(map[sessionEntry]Result)
		}
		s.results[id] = result
	}
	return result, err
}
