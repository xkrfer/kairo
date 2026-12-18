package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/xkrfer/kairo/internal/shortcut"
)

// Action is one instant AI action template. Built-in and user custom actions
// share this shape and persist together in actions.json.
type Action struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Prompt        string `json:"prompt"`
	SupportsText  bool   `json:"supportsText"`
	SupportsImage bool   `json:"supportsImage"`
	Shortcut      string `json:"shortcut"`
}

var (
	ErrActionNameRequired     = errors.New("actions: name required")
	ErrActionPromptRequired   = errors.New("actions: prompt required")
	ErrActionShortcutFormat   = errors.New("actions: invalid shortcut format")
	ErrActionShortcutConflict = errors.New("actions: shortcut conflict")
	ErrActionNotFound         = errors.New("actions: not found")
	ErrActionBuiltinReadOnly  = errors.New("actions: built-in action is read-only")
	ErrActionDuplicateID      = errors.New("actions: duplicate id")
)

// BuiltinActionIDs are the four default action IDs.
var BuiltinActionIDs = []string{"explain", "summarize", "polish", "code"}

// IsBuiltinActionID reports whether id is one of the four built-in actions.
func IsBuiltinActionID(id string) bool {
	for _, item := range BuiltinActionIDs {
		if id == item {
			return true
		}
	}
	return false
}

// DefaultActions returns the four built-in instant text actions.
func DefaultActions() []Action {
	return []Action{
		{
			ID:           "explain",
			Name:         "Explain",
			Prompt:       "Explain the following text clearly and concisely.",
			SupportsText: true,
		},
		{
			ID:           "summarize",
			Name:         "Summarize",
			Prompt:       "Summarize the key points of the following text.",
			SupportsText: true,
		},
		{
			ID:           "polish",
			Name:         "Polish",
			Prompt:       "Polish and rewrite the following text for clarity while preserving meaning.",
			SupportsText: true,
		},
		{
			ID:           "code",
			Name:         "Code & Errors",
			Prompt:       "Explain the following code or error message and suggest a fix if needed.",
			SupportsText: true,
		},
	}
}

// ActionsPath returns ~/Library/Application Support/Kairo/actions.json on macOS.
func ActionsPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", errors.New("actions: user config directory unavailable")
	}
	return filepath.Join(base, "Kairo", "actions.json"), nil
}

// ValidateCustomActions validates names, prompts, shortcut formats and shortcut
// conflicts against core reserved shortcuts and between custom actions.
func ValidateCustomActions(custom []Action, reservedShortcuts []string) error {
	reserved := make(map[string]bool)
	for _, raw := range reservedShortcuts {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		normalized, err := shortcut.Normalize(raw)
		if err != nil {
			continue
		}
		reserved[normalized] = true
	}
	seen := make(map[string]bool)
	for _, a := range custom {
		if strings.TrimSpace(a.Name) == "" {
			return ErrActionNameRequired
		}
		if strings.TrimSpace(a.Prompt) == "" {
			return ErrActionPromptRequired
		}
		raw := strings.TrimSpace(a.Shortcut)
		if raw == "" {
			continue
		}
		normalized, err := shortcut.Normalize(raw)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrActionShortcutFormat, err)
		}
		if reserved[normalized] || seen[normalized] {
			return fmt.Errorf("%w: %s", ErrActionShortcutConflict, normalized)
		}
		seen[normalized] = true
	}
	return nil
}

func normalizeCustomActions(custom []Action) []Action {
	out := make([]Action, len(custom))
	for i, a := range custom {
		a.ID = strings.TrimSpace(a.ID)
		a.Name = strings.TrimSpace(a.Name)
		a.Prompt = strings.TrimSpace(a.Prompt)
		a.Shortcut = strings.TrimSpace(a.Shortcut)
		if a.Shortcut != "" {
			if normalized, err := shortcut.Normalize(a.Shortcut); err == nil {
				a.Shortcut = normalized
			}
		}
		out[i] = a
	}
	return out
}

// ActionStore loads and atomically persists built-in plus custom actions.
type ActionStore struct {
	mu     sync.Mutex
	path   string
	custom []Action
}

// OpenActionStore loads actions from path. A missing file yields built-ins only
// with no error; corrupt JSON yields built-ins plus an error so callers can
// safely fall back.
func OpenActionStore(path string) (*ActionStore, error) {
	s := &ActionStore{path: path}
	if strings.TrimSpace(path) == "" {
		return s, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return s, errors.New("actions: read failed")
	}
	var all []Action
	if err := json.Unmarshal(data, &all); err != nil {
		var wrapped struct {
			Actions []Action `json:"actions"`
		}
		if err2 := json.Unmarshal(data, &wrapped); err2 != nil || wrapped.Actions == nil {
			return s, errors.New("actions: invalid JSON")
		}
		all = wrapped.Actions
	}
	for _, a := range all {
		if IsBuiltinActionID(a.ID) {
			continue
		}
		if strings.TrimSpace(a.ID) == "" {
			continue
		}
		s.custom = append(s.custom, a)
	}
	s.custom = normalizeCustomActions(s.custom)
	return s, nil
}

// Path returns the backing file path.
func (s *ActionStore) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

// Actions returns built-in actions followed by custom actions.
func (s *ActionStore) Actions() []Action {
	if s == nil {
		return DefaultActions()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := DefaultActions()
	out = append(out, s.custom...)
	return out
}

// Custom returns a copy of the custom actions.
func (s *ActionStore) Custom() []Action {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Action(nil), s.custom...)
}

// ActionByID looks up an action by ID.
func (s *ActionStore) ActionByID(id string) (Action, bool) {
	for _, a := range s.Actions() {
		if a.ID == id {
			return a, true
		}
	}
	return Action{}, false
}

func (s *ActionStore) nextCustomIDLocked() string {
	used := make(map[string]bool, len(s.custom))
	for _, a := range s.custom {
		used[a.ID] = true
	}
	return s.nextCustomIDExcludingLocked(used)
}

func (s *ActionStore) nextCustomIDExcludingLocked(used map[string]bool) string {
	for n := 1; ; n++ {
		candidate := fmt.Sprintf("custom-%d", n)
		if !used[candidate] && !IsBuiltinActionID(candidate) {
			return candidate
		}
	}
}

// AddCustom validates and appends one custom action, persisting atomically.
func (s *ActionStore) AddCustom(a Action, reserved []string) (Action, error) {
	if s == nil {
		return Action{}, errors.New("actions: nil store")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	a.ID = strings.TrimSpace(a.ID)
	if a.ID == "" {
		a.ID = s.nextCustomIDLocked()
	} else if IsBuiltinActionID(a.ID) {
		return Action{}, ErrActionBuiltinReadOnly
	} else {
		for _, existing := range s.custom {
			if existing.ID == a.ID {
				return Action{}, ErrActionDuplicateID
			}
		}
	}
	next := append(append([]Action(nil), s.custom...), a)
	next = normalizeCustomActions(next)
	if err := ValidateCustomActions(next, reserved); err != nil {
		return Action{}, err
	}
	if err := s.saveLocked(next); err != nil {
		return Action{}, err
	}
	s.custom = next
	return next[len(next)-1], nil
}

// UpdateCustom replaces one custom action by ID, persisting atomically.
func (s *ActionStore) UpdateCustom(id string, a Action, reserved []string) error {
	if s == nil {
		return errors.New("actions: nil store")
	}
	if IsBuiltinActionID(id) {
		return ErrActionBuiltinReadOnly
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, existing := range s.custom {
		if existing.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrActionNotFound
	}
	next := append([]Action(nil), s.custom...)
	a.ID = id
	next[idx] = a
	next = normalizeCustomActions(next)
	if err := ValidateCustomActions(next, reserved); err != nil {
		return err
	}
	if err := s.saveLocked(next); err != nil {
		return err
	}
	s.custom = next
	return nil
}

// DeleteCustom removes one custom action by ID, persisting atomically.
func (s *ActionStore) DeleteCustom(id string) error {
	if s == nil {
		return errors.New("actions: nil store")
	}
	if IsBuiltinActionID(id) {
		return ErrActionBuiltinReadOnly
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, existing := range s.custom {
		if existing.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrActionNotFound
	}
	next := append(append([]Action(nil), s.custom[:idx]...), s.custom[idx+1:]...)
	if err := s.saveLocked(next); err != nil {
		return err
	}
	s.custom = next
	return nil
}

// SaveCustom replaces all custom actions with validated input and persists.
func (s *ActionStore) SaveCustom(custom []Action, reserved []string) error {
	if s == nil {
		return errors.New("actions: nil store")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := normalizeCustomActions(custom)
	used := make(map[string]bool)
	for i := range next {
		a := &next[i]
		if a.ID == "" {
			a.ID = s.nextCustomIDExcludingLocked(used)
		}
		if IsBuiltinActionID(a.ID) {
			return ErrActionBuiltinReadOnly
		}
		if used[a.ID] {
			return ErrActionDuplicateID
		}
		used[a.ID] = true
	}
	if err := ValidateCustomActions(next, reserved); err != nil {
		return err
	}
	if err := s.saveLocked(next); err != nil {
		return err
	}
	s.custom = next
	return nil
}

func (s *ActionStore) saveLocked(custom []Action) error {
	if s.path == "" {
		return nil
	}
	all := append(DefaultActions(), custom...)
	data, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return errors.New("actions: encode failed")
	}
	data = append(data, '\n')
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("actions: create directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".actions-*.tmp")
	if err != nil {
		return fmt.Errorf("actions: temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("actions: chmod: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("actions: write: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("actions: sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("actions: close: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("actions: replace: %w", err)
	}
	return os.Chmod(s.path, 0o600)
}
