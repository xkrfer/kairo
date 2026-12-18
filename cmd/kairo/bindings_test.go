package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/intel/ai"
)

type testKeys struct {
	keys    bindings
	busy    string
	changes int
}

func (h *testKeys) Register(key string, fn func()) error {
	if key == h.busy || h.keys[key] != nil {
		return errors.New("taken")
	}
	h.keys[key] = fn
	h.changes++
	return nil
}
func (h *testKeys) Unregister(key string) { delete(h.keys, key); h.changes++ }

func TestRegistrationPreservesLiveKeys(t *testing.T) {
	h := &testKeys{keys: bindings{}, busy: "C"}
	r := shortcutRegistry{host: h}
	var got string
	a, b := func() { got = "a" }, func() { got = "b" }
	finish, failed := r.prepare(bindings{"A": a, "B": b, "C": a})
	finish(true)
	if !slices.Equal(failed, []string{"C"}) || len(h.keys) != 2 {
		t.Fatal("partial startup", failed)
	}
	finish, failed = r.prepare(bindings{"A": b, "C": a, "D": a})
	h.keys["A"]()
	h.keys["D"]()
	if got != "a" || len(failed) != 1 {
		t.Fatal("uncommitted changes went live")
	}
	finish(false)
	if len(h.keys) != 2 || h.keys["B"] == nil || h.keys["D"] != nil {
		t.Fatal("rollback lost old keys")
	}
	before := h.changes
	finish, _ = r.prepare(bindings{"A": b, "B": a})
	finish(true)
	h.keys["A"]()
	if got != "b" || h.changes != before {
		t.Fatal("swap re-registered keys")
	}
	h.busy = ""
	finish, _ = r.prepare(bindings{"C": a})
	finish(true)
	if len(r.missing) != 0 || len(h.keys) != 1 || h.keys["C"] == nil {
		t.Fatal("retry failed")
	}
}

func TestOptionalAndCustomKeys(t *testing.T) {
	sc := app.DefaultShortcuts()
	sc.Shelf = "Alt+9"
	sc.RecordArea = "Alt+R"
	keys := desiredBindings(&app.Coordinator{}, sc, []ai.Action{{ID: "notes", SupportsText: true, Shortcut: "Option+J"}, {ID: "image", SupportsImage: true, Shortcut: "Alt+K"}})
	if keys[""] != nil || keys["Alt+9"] == nil || keys["Alt+R"] == nil || keys["Alt+J"] == nil || keys["Alt+K"] != nil {
		t.Fatal("unexpected action bindings")
	}
}
