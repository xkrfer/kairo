package ai

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultActionsPersistAndCRUD(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Kairo", "actions.json")
	store, err := OpenActionStore(path)
	if err != nil {
		t.Fatalf("open missing: %v", err)
	}
	if len(store.Actions()) != 4 || len(store.Custom()) != 0 {
		t.Fatalf("defaults = %d actions / %d custom", len(store.Actions()), len(store.Custom()))
	}
	reserved := []string{"Alt+1", "Alt+3"}
	created, err := store.AddCustom(Action{
		Name: "Slang", Prompt: "Rewrite as slang.", SupportsText: true, Shortcut: "Option+Shift+T",
	}, reserved)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if created.ID == "" || created.Shortcut != "Alt+Shift+T" {
		t.Fatalf("created = %+v", created)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 0600", info.Mode().Perm())
	}
	// No leftover temporary files.
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("unexpected files after atomic save: %d", len(entries))
	}
	// Reload verifies persistence of built-ins + custom.
	reloaded, err := OpenActionStore(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(reloaded.Actions()) != 5 || len(reloaded.Custom()) != 1 {
		t.Fatalf("reloaded count = %d/%d", len(reloaded.Actions()), len(reloaded.Custom()))
	}
	if got, ok := reloaded.ActionByID(created.ID); !ok || got.Name != "Slang" || !got.SupportsText {
		t.Fatalf("reloaded action = %+v ok=%v", got, ok)
	}
	// Update.
	if err := reloaded.UpdateCustom(created.ID, Action{
		Name: "Slang v2", Prompt: "Rewrite in casual slang.", SupportsImage: true, Shortcut: "Alt+Shift+Y",
	}, reserved); err != nil {
		t.Fatalf("update: %v", err)
	}
	if got, _ := reloaded.ActionByID(created.ID); got.Name != "Slang v2" || !got.SupportsImage || got.Shortcut != "Alt+Shift+Y" {
		t.Fatalf("updated = %+v", got)
	}
	// Built-in actions are read-only.
	if err := reloaded.DeleteCustom("explain"); !errors.Is(err, ErrActionBuiltinReadOnly) {
		t.Fatalf("delete builtin err = %v", err)
	}
	if err := reloaded.UpdateCustom("summarize", Action{Name: "x", Prompt: "y"}, nil); !errors.Is(err, ErrActionBuiltinReadOnly) {
		t.Fatalf("update builtin err = %v", err)
	}
	// Delete.
	if err := reloaded.DeleteCustom(created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(reloaded.Custom()) != 0 {
		t.Fatal("delete did not remove custom action")
	}
	third, err := OpenActionStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(third.Custom()) != 0 || len(third.Actions()) != 4 {
		t.Fatalf("deleted action persisted unexpectedly: %+v", third.Custom())
	}
}

func TestActionValidationErrorsAndShortcutConflicts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "actions.json")
	store, _ := OpenActionStore(path)
	reserved := []string{"Alt+1", "Alt+3"}

	if _, err := store.AddCustom(Action{Name: " ", Prompt: "p", SupportsText: true}, reserved); !errors.Is(err, ErrActionNameRequired) {
		t.Fatalf("empty name err = %v", err)
	}
	if _, err := store.AddCustom(Action{Name: "n", Prompt: "  ", SupportsText: true}, reserved); !errors.Is(err, ErrActionPromptRequired) {
		t.Fatalf("empty prompt err = %v", err)
	}
	if _, err := store.AddCustom(Action{Name: "n", Prompt: "p", SupportsText: true, Shortcut: "T"}, reserved); !errors.Is(err, ErrActionShortcutFormat) {
		t.Fatalf("bad shortcut err = %v", err)
	}
	if _, err := store.AddCustom(Action{Name: "n", Prompt: "p", SupportsText: true, Shortcut: "Option+3"}, reserved); !errors.Is(err, ErrActionShortcutConflict) {
		t.Fatalf("reserved conflict err = %v", err)
	}
	first, err := store.AddCustom(Action{Name: "one", Prompt: "p1", SupportsText: true, Shortcut: "Alt+Shift+T"}, reserved)
	if err != nil {
		t.Fatalf("first custom: %v", err)
	}
	if _, err := store.AddCustom(Action{Name: "two", Prompt: "p2", SupportsText: true, Shortcut: "Option+Shift+T"}, reserved); !errors.Is(err, ErrActionShortcutConflict) {
		t.Fatalf("duplicate shortcut err = %v", err)
	}
	// Failed writes must not create/modify the file with invalid content.
	dataBefore, _ := os.ReadFile(path)
	if len(dataBefore) == 0 {
		t.Fatal("expected persisted actions after first valid add")
	}
	if err := store.UpdateCustom(first.ID, Action{Name: "", Prompt: "p"}, reserved); !errors.Is(err, ErrActionNameRequired) {
		t.Fatalf("invalid update err = %v", err)
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(dataBefore) {
		t.Fatal("failed validation modified actions.json")
	}
	// SaveCustom validates full list and assigns IDs.
	err = store.SaveCustom([]Action{
		{Name: "text", Prompt: "do text", SupportsText: true, Shortcut: "Alt+Shift+K"},
		{Name: "image", Prompt: "describe image", SupportsImage: true},
	}, reserved)
	if err != nil {
		t.Fatalf("save custom: %v", err)
	}
	custom := store.Custom()
	if len(custom) != 2 || custom[0].ID == "" || custom[1].ID == "" || custom[0].ID == custom[1].ID {
		t.Fatalf("saved custom = %+v", custom)
	}
}

func TestActionStoreCorruptFileFallsBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "actions.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenActionStore(path)
	if err == nil {
		t.Fatal("expected error for corrupt actions.json")
	}
	if len(store.Actions()) != 4 || len(store.Custom()) != 0 {
		t.Fatalf("corrupt fallback = %+v", store.Actions())
	}
}
