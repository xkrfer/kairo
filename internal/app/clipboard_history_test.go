package app

import (
	"context"
	"crypto/rand"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/bridge"
	clip "github.com/xkrfer/kairo/internal/clipboard"
	"github.com/xkrfer/kairo/internal/i18n"
)

func newTestClipStore(t *testing.T) *clip.Store {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	s, err := clip.NewStore(clip.Options{Dir: t.TempDir(), Key: key, MaxEntries: 1000})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newTestClipService(store *clip.Store, payload bridge.ClipboardSamplePayload, changed bool) *clipboardService {
	return &clipboardService{
		store:     store,
		filter:    clip.NewFilter(nil),
		suppress:  &clip.Suppressor{},
		frontmost: func() int32 { return 42 },
		sample: func() (bridge.ClipboardSamplePayload, bool, error) {
			return payload, changed, nil
		},
	}
}

func TestPollOnceDropsSuppressedInternalAndEmpty(t *testing.T) {
	store := newTestClipStore(t)

	// Suppressed payload must be dropped even when changed.
	svc := newTestClipService(store, bridge.ClipboardSamplePayload{
		ChangeCount: 9, Kind: "text", Text: "temp", Suppressed: true,
	}, true)
	svc.pollOnce()
	if len(store.Entries()) != 0 {
		t.Fatal("suppressed payload entered history")
	}

	// Internal payload must be dropped.
	svc = newTestClipService(store, bridge.ClipboardSamplePayload{
		ChangeCount: 10, Kind: "text", Text: "temp", Internal: true,
	}, true)
	svc.pollOnce()
	if len(store.Entries()) != 0 {
		t.Fatal("internal payload entered history")
	}

	// Empty kind must be dropped.
	svc = newTestClipService(store, bridge.ClipboardSamplePayload{
		ChangeCount: 11, Text: "orphan",
	}, true)
	svc.pollOnce()
	if len(store.Entries()) != 0 {
		t.Fatal("empty-kind payload entered history")
	}

	// Normal text passes through.
	svc = newTestClipService(store, bridge.ClipboardSamplePayload{
		ChangeCount: 12, Kind: "text", Text: "real entry", SourceName: "Editor",
	}, true)
	svc.pollOnce()
	if len(store.Entries()) != 1 {
		t.Fatalf("normal payload lost: %d entries", len(store.Entries()))
	}
}

func TestRecordFrontPIDIgnoresSelfAndZero(t *testing.T) {
	c := &Coordinator{ctx: context.Background()}
	orig := bridgeFrontmostPIDForTest
	defer func() { bridgeFrontmostPIDForTest = orig }()
	_ = orig
	// Drive via the injectable seam if present; fallback: direct field check
	// with the real bridge stub returning 0 on non-Darwin test runs.
	bridgeFrontmostPIDForTest = func(context.Context) int32 { return 4242 }
	c.recordFrontPID()
	if c.clipFrontPID != 4242 {
		t.Fatalf("front PID = %d, want 4242", c.clipFrontPID)
	}
	bridgeFrontmostPIDForTest = func(context.Context) int32 { return 0 }
	c.recordFrontPID()
	if c.clipFrontPID != 4242 {
		t.Fatal("zero PID must not overwrite recorded front PID")
	}
}

func TestActivateDegradedToastAsync(t *testing.T) {
	store := newTestClipStore(t)
	entry, ok := store.Add(clip.Sample{Kind: clip.KindText, Text: "hello paste"})
	if !ok {
		t.Fatal("seed add failed")
	}
	var (
		mu       sync.Mutex
		toasts   []string
		pastePID int32
	)
	svc := &clipboardService{
		store:     store,
		filter:    clip.NewFilter(nil),
		suppress:  &clip.Suppressor{},
		frontmost: func() int32 { return 777 },
		write: func(e clip.Entry, textOnly bool) error {
			if e.ID != entry.ID {
				t.Errorf("write entry = %q, want %q", e.ID, entry.ID)
			}
			return nil
		},
		paste: func(pid int32) bridge.HistoryPasteResult {
			mu.Lock()
			pastePID = pid
			mu.Unlock()
			return bridge.HistoryPasteDegraded
		},
		toast: func(msg string) {
			mu.Lock()
			toasts = append(toasts, msg)
			mu.Unlock()
		},
	}
	c := &Coordinator{
		clipSvc:      svc,
		clipFrontPID: 777,
		bundle:       i18n.NewManager("en", nil),
	}
	c.activateClipboardEntry(entry, false, true)
	// Paste/toast are async (goroutine); poll briefly.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		done := pastePID == 777 && len(toasts) == 1
		mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if pastePID != 777 {
		t.Fatalf("paste PID = %d, want 777", pastePID)
	}
	if len(toasts) != 1 || toasts[0] != c.bundle.TNow(i18n.ClipboardPasteHint) {
		t.Fatalf("toasts = %v", toasts)
	}
}

func TestClipboardPanelKeyboardDirectAndDelete(t *testing.T) {
	store := newTestClipStore(t)
	for _, txt := range []string{"first", "second", "third"} {
		if _, ok := store.Add(clip.Sample{Kind: clip.KindText, Text: txt}); !ok {
			t.Fatalf("seed %q failed", txt)
		}
	}
	var writes []string
	var mu sync.Mutex
	svc := &clipboardService{
		store:     store,
		filter:    clip.NewFilter(nil),
		suppress:  &clip.Suppressor{},
		frontmost: func() int32 { return 1 },
		write: func(e clip.Entry, textOnly bool) error {
			mu.Lock()
			writes = append(writes, e.Text)
			mu.Unlock()
			return nil
		},
		paste: func(int32) bridge.HistoryPasteResult { return bridge.HistoryPasteOK },
		toast: func(string) {},
	}
	c := &Coordinator{clipSvc: svc, bundle: i18n.NewManager("zh-CN", nil), ctx: context.Background()}
	st := &clipboardPanelState{
		query:      ui.NewSignal(""),
		filter:     ui.NewSignal("all"),
		selected:   ui.NewSignal(0),
		rev:        ui.NewSignal(0),
		shown:      ui.NewSignal(clipboardPageSize),
		listScroll: ui.NewScrollState(),
	}
	c.clipState = st
	c.refreshClipboardPanel()
	if len(st.entries) != 3 {
		t.Fatalf("entries = %d, want 3", len(st.entries))
	}
	v := ui.NewTester(c.clipboardHistoryView(st, c.bundle.TNow, func() {}, func() {}), 720, 480)
	defer v.Close()

	// ⌘2 direct-picks the second entry (most-recent-first order: third, second, first).
	v.Key(ui.Cmd, ui.Key2)
	mu.Lock()
	got := append([]string(nil), writes...)
	mu.Unlock()
	if len(got) != 1 {
		t.Fatalf("direct pick writes = %v", got)
	}

	// Bare Backspace while searching must NOT delete (search input);
	// ⌘⌫ deletes the selected entry.
	before := len(store.Entries())
	v.Key(0, ui.KeyBackspace)
	if len(store.Entries()) != before {
		t.Fatal("bare Backspace deleted an entry")
	}
	v.Key(ui.Cmd, ui.KeyBackspace)
	if len(store.Entries()) != before-1 {
		t.Fatalf("⌘⌫ entries = %d, want %d", len(store.Entries()), before-1)
	}
}

func TestClipboardPanelPaging(t *testing.T) {
	store := newTestClipStore(t)
	for i := 0; i < 130; i++ {
		txt := "item-" + string(rune('a'+i/26)) + string(rune('A'+i%26))
		if _, ok := store.Add(clip.Sample{Kind: clip.KindText, Text: txt}); !ok {
			t.Fatalf("seed %d failed", i)
		}
	}
	svc := &clipboardService{store: store, filter: clip.NewFilter(nil), suppress: &clip.Suppressor{}}
	c := &Coordinator{clipSvc: svc, bundle: i18n.NewManager("en", nil), ctx: context.Background()}
	st := &clipboardPanelState{
		query:      ui.NewSignal(""),
		filter:     ui.NewSignal("all"),
		selected:   ui.NewSignal(0),
		rev:        ui.NewSignal(0),
		shown:      ui.NewSignal(clipboardPageSize),
		listScroll: ui.NewScrollState(),
	}
	c.clipState = st
	c.refreshClipboardPanel()
	if len(st.entries) != 130 {
		t.Fatalf("entries = %d, want 130", len(st.entries))
	}
	v := ui.NewTester(c.clipboardHistoryView(st, c.bundle.TNow, func() {}, func() {}), 720, 480)
	defer v.Close()
	if st.shown.Peek() != clipboardPageSize {
		t.Fatalf("first page = %d, want %d", st.shown.Peek(), clipboardPageSize)
	}
	// Keyboard paging: moving to the last entry grows the window.
	for i := 0; i < 130; i++ {
		v.Key(0, ui.KeyDown)
	}
	if st.selected.Peek() < 60 {
		t.Fatalf("selected = %d, paging did not grow window", st.selected.Peek())
	}
}

func TestClipboardPanelClickActions(t *testing.T) {
	store := newTestClipStore(t)
	e1, ok := store.Add(clip.Sample{Kind: clip.KindText, Text: "alpha entry", SourceName: "Notes"})
	if !ok {
		t.Fatal("seed e1 failed")
	}
	e2, ok := store.Add(clip.Sample{Kind: clip.KindText, Text: "beta entry", SourceName: "Safari"})
	if !ok {
		t.Fatal("seed e2 failed")
	}

	var (
		mu      sync.Mutex
		writes  []string
		pasted  []int32
		toasted []string
	)
	svc := &clipboardService{
		store:     store,
		filter:    clip.NewFilter(nil),
		suppress:  &clip.Suppressor{},
		frontmost: func() int32 { return 9001 },
		write: func(e clip.Entry, textOnly bool) error {
			mu.Lock()
			writes = append(writes, e.ID)
			mu.Unlock()
			return nil
		},
		paste: func(pid int32) bridge.HistoryPasteResult {
			mu.Lock()
			pasted = append(pasted, pid)
			mu.Unlock()
			return bridge.HistoryPasteOK
		},
		toast: func(msg string) {
			mu.Lock()
			toasted = append(toasted, msg)
			mu.Unlock()
		},
	}
	c := &Coordinator{
		clipSvc:      svc,
		clipFrontPID: 9001,
		bundle:       i18n.NewManager("zh-CN", nil),
		ctx:          context.Background(),
	}
	st := &clipboardPanelState{
		query:      ui.NewSignal(""),
		filter:     ui.NewSignal("all"),
		selected:   ui.NewSignal(0),
		rev:        ui.NewSignal(0),
		shown:      ui.NewSignal(clipboardPageSize),
		listScroll: ui.NewScrollState(),
	}
	c.clipState = st
	c.refreshClipboardPanel()

	v := ui.NewTester(c.clipboardHistoryView(st, c.bundle.TNow, func() {}, func() {}), 720, 480)
	defer v.Close()

	// 1. Click row #2's inline pin button -> e1 (second row, since most-recent-first) becomes pinned.
	if err := v.Click("收藏 #2"); err != nil {
		t.Fatalf("click inline pin #2: %v", err)
	}
	got1, _ := store.Entry(e1.ID)
	if !got1.Pinned {
		t.Fatal("clicking row #2 pin button did not pin e1")
	}

	// 2. Click preview bar Pin button -> pins selected entry (e2, index 0), then click Unpin.
	if err := v.Click("收藏当前"); err != nil {
		t.Fatalf("click preview pin: %v", err)
	}
	got2, _ := store.Entry(e2.ID)
	if !got2.Pinned {
		t.Fatal("clicking preview pin button did not pin e2")
	}
	if err := v.Click("取消收藏当前"); err != nil {
		t.Fatalf("click preview unpin: %v", err)
	}
	got2, _ = store.Entry(e2.ID)
	if got2.Pinned {
		t.Fatal("clicking preview unpin button did not unpin e2")
	}

	// 3. Click preview Copy button -> writes e2 and shows copied toast without pasting.
	if err := v.Click("复制"); err != nil {
		t.Fatalf("click preview copy: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		done := len(toasted) == 1
		mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	if len(writes) != 1 || writes[0] != e2.ID || len(pasted) != 0 || len(toasted) != 1 {
		mu.Unlock()
		t.Fatalf("copy click state: writes=%v pasted=%v toasted=%v", writes, pasted, toasted)
	}
	mu.Unlock()

	// 4. Click preview Paste button -> writes e2 and invokes paste(9001).
	if err := v.Click("粘贴"); err != nil {
		t.Fatalf("click preview paste: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		done := len(pasted) == 1
		mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	if len(pasted) != 1 || pasted[0] != 9001 {
		mu.Unlock()
		t.Fatalf("paste click state: pasted=%v", pasted)
	}
	mu.Unlock()

	// 5. Click row #2 inline delete button -> deletes e1, leaving only e2.
	if err := v.Click("删除 #2"); err != nil {
		t.Fatalf("click inline delete #2: %v", err)
	}
	if _, ok := store.Entry(e1.ID); ok {
		t.Fatal("clicking inline delete #2 did not delete e1")
	}

	// 6. Click preview Delete button -> deletes remaining e2.
	if err := v.Click("删除"); err != nil {
		t.Fatalf("click preview delete: %v", err)
	}
	if len(store.Entries()) != 0 {
		t.Fatalf("clicking preview delete left %d entries", len(store.Entries()))
	}
}
