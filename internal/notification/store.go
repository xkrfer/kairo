package notification

import (
	"sync"
	"time"
)

// Action is a single follow-up operation offered by a notification.
type Action struct {
	Label string
	Run   func()
}

// Item is a notification that remains available until it is handled or
// dismissed. Actions are intentionally kept in memory because they are bound
// to the current application session.
type Item struct {
	ID        uint64
	Title     string
	Message   string
	CreatedAt time.Time
	Actions   []Action
}

// Store owns the in-session notification list and notifies views when it
// changes. It is safe to call from background work.
type Store struct {
	mu        sync.RWMutex
	items     []Item
	nextID    uint64
	nextSubID uint64
	subs      map[uint64]func()
}

func NewStore() *Store {
	return &Store{subs: make(map[uint64]func())}
}

// Add appends a notification unless an identical pending item already exists.
func (s *Store) Add(title, message string, actions ...Action) uint64 {
	if s == nil || message == "" {
		return 0
	}
	s.mu.Lock()
	for _, item := range s.items {
		if item.Title == title && item.Message == message {
			id := item.ID
			s.mu.Unlock()
			return id
		}
	}
	s.nextID++
	item := Item{ID: s.nextID, Title: title, Message: message, CreatedAt: time.Now(), Actions: append([]Action(nil), actions...)}
	s.items = append([]Item{item}, s.items...)
	subs := s.subscribersLocked()
	s.mu.Unlock()
	s.notify(subs)
	return item.ID
}

func (s *Store) Remove(id uint64) {
	if s == nil || id == 0 {
		return
	}
	s.mu.Lock()
	for i, item := range s.items {
		if item.ID == id {
			s.items = append(s.items[:i], s.items[i+1:]...)
			subs := s.subscribersLocked()
			s.mu.Unlock()
			s.notify(subs)
			return
		}
	}
	s.mu.Unlock()
}

func (s *Store) Clear() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if len(s.items) == 0 {
		s.mu.Unlock()
		return
	}
	s.items = nil
	subs := s.subscribersLocked()
	s.mu.Unlock()
	s.notify(subs)
}

func (s *Store) List() []Item {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	items := make([]Item, len(s.items))
	copy(items, s.items)
	for i := range items {
		items[i].Actions = append([]Action(nil), items[i].Actions...)
	}
	s.mu.RUnlock()
	return items
}

func (s *Store) Count() int {
	if s == nil {
		return 0
	}
	s.mu.RLock()
	n := len(s.items)
	s.mu.RUnlock()
	return n
}

// Subscribe returns a function that removes the subscription.
func (s *Store) Subscribe(fn func()) func() {
	if s == nil || fn == nil {
		return func() {}
	}
	s.mu.Lock()
	s.nextSubID++
	id := s.nextSubID
	s.subs[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.subs, id)
		s.mu.Unlock()
	}
}

func (s *Store) subscribersLocked() []func() {
	subs := make([]func(), 0, len(s.subs))
	for _, fn := range s.subs {
		subs = append(subs, fn)
	}
	return subs
}

func (s *Store) notify(subs []func()) {
	for _, fn := range subs {
		fn()
	}
}
