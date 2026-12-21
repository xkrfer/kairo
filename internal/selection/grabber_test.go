package selection

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeClipboard struct {
	mu           sync.Mutex
	text         string
	changeCount  int64
	orders       []string
	snapshotErr  error
	restoreErr   error
	copyText     string
	copyChanges  bool
	readErr      error
	restoreCalls int
}

func (f *fakeClipboard) Snapshot(ctx context.Context) (Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.orders = append(f.orders, "snapshot")
	if f.snapshotErr != nil {
		return Snapshot{}, f.snapshotErr
	}
	return Snapshot{Token: "token:" + f.text, ChangeCount: f.changeCount}, nil
}

func (f *fakeClipboard) ChangeCount(ctx context.Context) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.changeCount, nil
}

func (f *fakeClipboard) ReadText(ctx context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.orders = append(f.orders, "read")
	if f.readErr != nil {
		return "", f.readErr
	}
	return f.text, nil
}

func (f *fakeClipboard) Restore(ctx context.Context, token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.orders = append(f.orders, "restore")
	f.restoreCalls++
	if f.restoreErr != nil {
		return f.restoreErr
	}
	f.text = strings.TrimPrefix(token, "token:")
	f.changeCount++
	return nil
}

func (f *fakeClipboard) SendCopy(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.orders = append(f.orders, "copy")
	if f.copyChanges {
		f.text = f.copyText
		f.changeCount++
	}
	return nil
}

func (f *fakeClipboard) currentText() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.text
}

func TestGrabAXPreferredDoesNotTouchClipboard(t *testing.T) {
	fc := &fakeClipboard{text: "original"}
	g := &Grabber{
		AX: func(ctx context.Context) (string, error) {
			return "selected via ax", nil
		},
		Clipboard: fc,
	}
	res, err := g.Grab(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != SourceAccessibility || res.Text != "selected via ax" {
		t.Fatalf("result = %#v", res)
	}
	if len(fc.orders) != 0 {
		t.Fatalf("clipboard touched during AX success: %v", fc.orders)
	}
}

func TestGrabFallbackRestoresClipboard(t *testing.T) {
	fc := &fakeClipboard{text: "original clipboard", changeCount: 1, copyText: "copied selection", copyChanges: true}
	g := &Grabber{
		AX:          func(ctx context.Context) (string, error) { return "", nil },
		Clipboard:   fc,
		CopyTimeout: 200 * time.Millisecond,
	}
	res, err := g.Grab(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != SourceClipboard || res.Text != "copied selection" {
		t.Fatalf("result = %#v", res)
	}
	if got := fc.currentText(); got != "original clipboard" {
		t.Fatalf("clipboard not restored: %q", got)
	}
	wantOrder := []string{"snapshot", "copy", "read", "restore"}
	if strings.Join(fc.orders, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("order = %v, want %v", fc.orders, wantOrder)
	}
}

type changedClipboard struct{ *fakeClipboard }

func (c changedClipboard) ReadText(ctx context.Context) (string, error) {
	text, err := c.fakeClipboard.ReadText(ctx)
	c.text = "new user copy"
	c.changeCount++
	return text, err
}

func TestGrabKeepsSubsequentCopy(t *testing.T) {
	clip := changedClipboard{&fakeClipboard{text: "old", copyText: "selection", copyChanges: true}}
	g := Grabber{Clipboard: clip}
	result, err := g.Grab(context.Background())
	if err != nil || result.Text != "selection" || result.SelectionID != 0 || clip.restoreCalls != 0 || clip.text != "new user copy" {
		t.Fatal("clipboard fallback replaced a newer copy or offered writeback", err)
	}
}

func TestGrabSnapshotFailureAbortsWithoutCopy(t *testing.T) {
	fc := &fakeClipboard{text: "original", changeCount: 1, snapshotErr: errors.New("snapshot boom")}
	g := &Grabber{
		AX:        func(ctx context.Context) (string, error) { return "", errors.New("no ax") },
		Clipboard: fc,
	}
	if _, err := g.Grab(context.Background()); err == nil {
		t.Fatal("expected snapshot error")
	}
	if len(fc.orders) != 1 || fc.orders[0] != "snapshot" {
		t.Fatalf("copy happened after failed snapshot: %v", fc.orders)
	}
}

func TestGrabTimeoutStillRestoresAndRedacts(t *testing.T) {
	fc := &fakeClipboard{text: "secret clipboard value", changeCount: 1, copyChanges: false}
	g := &Grabber{
		AX:           func(ctx context.Context) (string, error) { return "", nil },
		Clipboard:    fc,
		CopyTimeout:  25 * time.Millisecond,
		PollInterval: 5 * time.Millisecond,
	}
	_, err := g.Grab(context.Background())
	if !errors.Is(err, ErrCopyTimeout) {
		t.Fatal("expected timeout")
	}
	if fc.currentText() != "secret clipboard value" || fc.restoreCalls != 1 {
		t.Fatalf("clipboard not restored on timeout: text=%q restores=%d", fc.currentText(), fc.restoreCalls)
	}
	if strings.Contains(FormatGrabError(err), "secret") {
		t.Fatalf("error leaked clipboard content: %s", FormatGrabError(err))
	}
}

func TestGrabCancelStillRestores(t *testing.T) {
	fc := &fakeClipboard{text: "keep me", changeCount: 1, copyChanges: false}
	g := &Grabber{
		AX:           func(ctx context.Context) (string, error) { return "", nil },
		Clipboard:    fc,
		CopyTimeout:  5 * time.Second,
		PollInterval: 50 * time.Millisecond,
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	_, err := g.Grab(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if fc.currentText() != "keep me" || fc.restoreCalls != 1 {
		t.Fatalf("clipboard not restored on cancel")
	}
}

func TestGrabRestoreFailureReturnsSanitizedError(t *testing.T) {
	fc := &fakeClipboard{text: "sensitive", changeCount: 1, copyText: "copied", copyChanges: true, restoreErr: errors.New("restore boom")}
	g := &Grabber{
		AX:        func(ctx context.Context) (string, error) { return "", nil },
		Clipboard: fc,
	}
	_, err := g.Grab(context.Background())
	if err == nil || !strings.Contains(err.Error(), "restore failed") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "sensitive") || strings.Contains(err.Error(), "copied") {
		t.Fatalf("error leaked clipboard content: %v", err)
	}
}

// BreakCheck: removing the defer restore guard leaves the clipboard holding
// the copied selection, so the assertion below fails.
func TestBreakCheckClipboardRestoreGuard(t *testing.T) {
	fc := &fakeClipboard{text: "original", changeCount: 1, copyText: "temporary selection", copyChanges: true}
	g := &Grabber{
		AX:        func(ctx context.Context) (string, error) { return "", nil },
		Clipboard: fc,
	}
	if _, err := g.Grab(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fc.currentText() != "original" {
		t.Fatalf("restore guard broken: clipboard = %q", fc.currentText())
	}
}

func TestGrabPermissionDeniedAbortsWithoutTouchingClipboard(t *testing.T) {
	fc := &fakeClipboard{text: "original", changeCount: 1}
	g := &Grabber{
		AX:        func(ctx context.Context) (string, error) { return "", ErrPermissionDenied },
		Clipboard: fc,
	}
	_, err := g.Grab(context.Background())
	if !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("err = %v, want ErrPermissionDenied", err)
	}
	if len(fc.orders) != 0 {
		t.Fatalf("clipboard touched on permission denied: %v", fc.orders)
	}
	if got := FormatGrabError(err); got != "selection failed: permission" {
		t.Fatalf("FormatGrabError = %q", got)
	}
}

// recordingSuppress captures suppression ordering for Break Checks.
type recordingSuppress struct{ events []string }

func (r *recordingSuppress) Begin() { r.events = append(r.events, "begin") }
func (r *recordingSuppress) Sync(n int64) {
	r.events = append(r.events, "sync")
}
func (r *recordingSuppress) End() { r.events = append(r.events, "end") }

// BreakCheck: skipping Begin/Sync (removing the guard) leaves events empty
// and the fallback clipboard writes would enter history in production.
func TestGrabSuppressGuardWrapsFallback(t *testing.T) {
	fc := &fakeClipboard{text: "original", changeCount: 1, copyText: "temp selection", copyChanges: true}
	sup := &recordingSuppress{}
	g := &Grabber{
		AX:          func(ctx context.Context) (string, error) { return "", nil },
		Clipboard:   fc,
		Suppress:    sup,
		CopyTimeout: 200 * time.Millisecond,
	}
	res, err := g.Grab(context.Background())
	if err != nil || res.Text != "temp selection" {
		t.Fatalf("grab = %#v err=%v", res, err)
	}
	want := "begin,sync,end"
	if got := strings.Join(sup.events, ","); got != want {
		t.Fatalf("suppress events = %v, want %v", sup.events, want)
	}
}

func TestGrabSuppressNotUsedOnAXPath(t *testing.T) {
	sup := &recordingSuppress{}
	g := &Grabber{
		AX:         func(ctx context.Context) (string, error) { return "ax text", nil },
		Clipboard:  &fakeClipboard{},
		Suppress:   sup,
	}
	if _, err := g.Grab(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(sup.events) != 0 {
		t.Fatalf("suppression must not run on AX path: %v", sup.events)
	}
}
