package translate

import (
	"context"
	"strings"
	"sync"
)

// Session is scoped to a single source and configuration. Only completed
// answers are reused when switching targets; retries bypass it.
type Session struct {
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

func (s *Session) Wrap(engines []MultiEngine) {
	for i, e := range engines {
		engines[i].Provider = cachedProvider{s, e.ID, e.Provider}
	}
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
	if err == nil && ctx.Err() == nil && strings.TrimSpace(result.Text) != "" && len(result.Text) <= 256*1024 {
		s.mu.Lock()
		if s.results == nil || len(s.results) >= 24 {
			s.results = make(map[sessionEntry]Result)
		}
		s.results[id] = result
		s.mu.Unlock()
	}
	return result, err
}
