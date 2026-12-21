package notification

import "testing"

func TestStoreDeduplicatesAndNotifies(t *testing.T) {
	s := NewStore()
	updates := 0
	stop := s.Subscribe(func() { updates++ })
	defer stop()

	first := s.Add("Title", "Message")
	if first == 0 || s.Count() != 1 || updates != 1 {
		t.Fatalf("unexpected first add: id=%d count=%d updates=%d", first, s.Count(), updates)
	}
	if got := s.Add("Title", "Message"); got != first || s.Count() != 1 || updates != 1 {
		t.Fatalf("duplicate was not ignored: id=%d count=%d updates=%d", got, s.Count(), updates)
	}

	s.Remove(first)
	if s.Count() != 0 || updates != 2 {
		t.Fatalf("remove did not notify: count=%d updates=%d", s.Count(), updates)
	}
}

func TestStoreListsNewestFirst(t *testing.T) {
	s := NewStore()
	s.Add("Old", "one")
	s.Add("New", "two")
	items := s.List()
	if len(items) != 2 || items[0].Title != "New" || items[1].Title != "Old" {
		t.Fatalf("unexpected order: %+v", items)
	}
}
