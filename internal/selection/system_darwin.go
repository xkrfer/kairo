//go:build darwin

package selection

import (
	"context"
	"errors"
	"time"

	"github.com/xkrfer/kairo/internal/bridge"
)

// SystemClipboard is the macOS bridge-backed clipboard implementation.
type SystemClipboard struct{}

func (SystemClipboard) Snapshot(ctx context.Context) (Snapshot, error) {
	raw, snap, err := bridge.SnapshotClipboard(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Token: raw, ChangeCount: int64(snap.ChangeCount)}, nil
}

func (SystemClipboard) ChangeCount(ctx context.Context) (int64, error) {
	return bridge.ClipboardChangeCount(ctx)
}

func (SystemClipboard) ReadText(ctx context.Context) (string, error) {
	_, snap, err := bridge.SnapshotClipboard(ctx)
	if err != nil {
		return "", err
	}
	return snap.Text, nil
}

func (SystemClipboard) Restore(ctx context.Context, token string) error {
	return bridge.RestoreClipboard(ctx, token)
}

func (SystemClipboard) SendCopy(ctx context.Context) error {
	if err := bridge.SendCopy(ctx); err != nil {
		if errors.Is(err, bridge.ErrAccessibilityDenied) {
			return ErrPermissionDenied
		}
		return err
	}
	return nil
}

type systemSuppressGuard struct{}

func (systemSuppressGuard) Begin() {
	_ = bridge.ClipboardHistorySuppress(context.Background(), true)
}

func (systemSuppressGuard) Sync(changeCount int64) {
	_ = bridge.ClipboardHistorySyncBaseline(context.Background(), changeCount)
}

func (systemSuppressGuard) End() {
	_ = bridge.ClipboardHistorySuppress(context.Background(), false)
}

// NewSystemGrabber creates a Grabber backed by AXUIElement and AppKit clipboard.
func NewSystemGrabber() *Grabber {
	g := &Grabber{
		Clipboard:      SystemClipboard{},
		Suppress:       systemSuppressGuard{},
		CopyTimeout:    600 * time.Millisecond,
		PollInterval:   10 * time.Millisecond,
		RestoreDelay:   100 * time.Millisecond,
		RestoreTimeout: 2 * time.Second,
	}
	g.AX = func(ctx context.Context) (string, error) {
		text, err := bridge.SelectedTextWithID(ctx, &g.selectionID)
		if errors.Is(err, bridge.ErrAccessibilityDenied) {
			return "", ErrPermissionDenied
		}
		return text, err
	}
	return g
}
