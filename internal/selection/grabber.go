package selection

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrPermissionDenied indicates macOS Accessibility permission is not granted.
var ErrPermissionDenied = errors.New("selection: accessibility permission denied")

var ErrCopyTimeout = errors.New("selection: copy timeout")

// TextSource indicates where selected text came from.
type TextSource string

const (
	SourceAccessibility TextSource = "accessibility"
	SourceClipboard     TextSource = "clipboard"
)

// Result is the text returned by Grab.
type Result struct {
	SelectionID uint64
	Text        string
	Source      TextSource
}

// AXReader reads selected text via Accessibility without touching the clipboard.
type AXReader func(ctx context.Context) (string, error)

// Clipboard abstracts the system clipboard for safe fallback testing.
type Clipboard interface {
	// Snapshot saves the current clipboard and returns an opaque token plus metadata.
	Snapshot(ctx context.Context) (Snapshot, error)
	// ChangeCount returns the system clipboard change count.
	ChangeCount(ctx context.Context) (int64, error)
	// ReadText reads the current clipboard text.
	ReadText(ctx context.Context) (string, error)
	// Restore restores a snapshot token.
	Restore(ctx context.Context, token string) error
	// SendCopy posts a synthetic Cmd+C keystroke.
	SendCopy(ctx context.Context) error
}

// Snapshot describes clipboard state captured before the copy gesture.
type Snapshot struct {
	Token       string
	ChangeCount int64
}

// SuppressGuard keeps temporary fallback clipboard writes out of history.
// Begin runs after a successful snapshot; Sync+End run after Restore.
type SuppressGuard interface {
	Begin()
	Sync(changeCount int64)
	End()
}

// Grabber implements AX-first selection with a guarded clipboard fallback.
type Grabber struct {
	selectionID    uint64
	AX             AXReader
	Clipboard      Clipboard
	Suppress       SuppressGuard
	CopyTimeout    time.Duration
	PollInterval   time.Duration
	RestoreDelay   time.Duration
	RestoreTimeout time.Duration
}

func (g *Grabber) defaults() {
	if g.CopyTimeout <= 0 {
		g.CopyTimeout = 500 * time.Millisecond
	}
	if g.PollInterval <= 0 {
		g.PollInterval = 10 * time.Millisecond
	}
	if g.RestoreDelay < 0 {
		g.RestoreDelay = 0
	}
	if g.RestoreTimeout <= 0 {
		g.RestoreTimeout = 2 * time.Second
	}
}

// Grab returns selected text. It tries AX first and falls back to a guarded
// clipboard snapshot/copy/restore flow.
func (g *Grabber) Grab(ctx context.Context) (result Result, err error) {
	g.defaults()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	if g.AX != nil {
		text, axErr := g.AX(ctx)
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		if errors.Is(axErr, ErrPermissionDenied) {
			return Result{}, ErrPermissionDenied
		}
		if axErr == nil && strings.TrimSpace(text) != "" {
			return Result{Text: text, Source: SourceAccessibility, SelectionID: g.selectionID}, nil
		}
	}

	if g.Clipboard == nil {
		return Result{}, errors.New("selection: clipboard unavailable")
	}
	snap, err := g.Clipboard.Snapshot(ctx)
	if err != nil {
		// Guard: never send Copy without a successful snapshot.
		return Result{}, errors.New("selection: clipboard snapshot failed")
	}
	if g.Suppress != nil {
		g.Suppress.Begin()
	}
	defer func() {
		if g.Suppress != nil {
			g.Suppress.End()
		}
	}()

	expectedCount := snap.ChangeCount
	restore := func() error {
		if g.RestoreDelay > 0 {
			timer := time.NewTimer(g.RestoreDelay)
			<-timer.C
		}
		rctx, cancel := context.WithTimeout(context.Background(), g.RestoreTimeout)
		defer cancel()
		// A subsequent copy belongs to the user, even during RestoreDelay.
		if count, err := g.Clipboard.ChangeCount(rctx); err != nil || count != expectedCount {
			return err
		}
		return g.Clipboard.Restore(rctx, snap.Token)
	}
	defer func() {
		if rerr := restore(); rerr != nil {
			restoreErr := errors.New("selection: clipboard restore failed")
			if err != nil {
				err = errors.Join(err, restoreErr)
			} else {
				err = restoreErr
			}
		}
		// Restore (or its guard) settled the clipboard: sync the watcher
		// baseline before the suppression defer above releases the lock.
		if g.Suppress != nil {
			rctx, cancel := context.WithTimeout(context.Background(), g.RestoreTimeout)
			if count, cerr := g.Clipboard.ChangeCount(rctx); cerr == nil {
				g.Suppress.Sync(count)
			}
			cancel()
		}
	}()

	if err := g.Clipboard.SendCopy(ctx); err != nil {
		if errors.Is(err, ErrPermissionDenied) {
			return Result{}, ErrPermissionDenied
		}
		return Result{}, errors.New("selection: copy keystroke failed")
	}

	deadline := time.Now().Add(g.CopyTimeout)
	for {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		count, countErr := g.Clipboard.ChangeCount(ctx)
		if countErr == nil && count != snap.ChangeCount {
			expectedCount = count
			text, readErr := g.Clipboard.ReadText(ctx)
			if readErr != nil {
				return Result{}, errors.New("selection: clipboard read failed")
			}
			return Result{Text: text, Source: SourceClipboard}, nil
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return Result{}, ErrCopyTimeout
		}
		wait := g.PollInterval
		if wait > remaining {
			wait = remaining
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return Result{}, ctx.Err()
		case <-timer.C:
		}
	}
}

// FormatGrabError is a privacy-preserving error formatter that never includes
// selection, clipboard, or screen content.
func FormatGrabError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) {
		return "selection canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "selection timed out"
	}
	return fmt.Sprintf("selection failed: %s", classify(err))
}

func classify(err error) string {
	switch {
	case errors.Is(err, ErrPermissionDenied) || strings.Contains(err.Error(), "permission"):
		return "permission"
	case strings.Contains(err.Error(), "snapshot"):
		return "snapshot"
	case strings.Contains(err.Error(), "restore"):
		return "restore"
	case strings.Contains(err.Error(), "timeout"):
		return "timeout"
	case strings.Contains(err.Error(), "copy"):
		return "copy"
	default:
		return "unavailable"
	}
}
