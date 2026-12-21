//go:build !darwin

package bridge

import (
	"context"
	"errors"
)

// ClipboardSampleHistory reads one watcher sample (stub: no data).
func ClipboardSampleHistory(ctx context.Context) (ClipboardSamplePayload, bool, error) {
	if err := ctx.Err(); err != nil {
		return ClipboardSamplePayload{}, false, err
	}
	return ClipboardSamplePayload{}, false, nil
}

// ClipboardHistorySuppress toggles native suppression (stub no-op).
func ClipboardHistorySuppress(ctx context.Context, on bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return nil
}

// ClipboardHistorySyncBaseline records the watcher baseline (stub no-op).
func ClipboardHistorySyncBaseline(ctx context.Context, changeCount int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return nil
}

// ClipboardHistoryWrite writes a marked history payload (stub).
func ClipboardHistoryWrite(ctx context.Context, req HistoryWriteRequest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.New("clipboard history: unavailable")
}

// FrontmostPID returns the frontmost application pid (stub: 0).
func FrontmostPID(ctx context.Context) int32 {
	_ = ctx.Err()
	return 0
}

// PasteToPID activates pid and sends ⌘V when trusted (stub degraded).
func PasteToPID(ctx context.Context, pid int32) HistoryPasteResult {
	_ = ctx.Err()
	if pid == 0 {
		return HistoryPasteFailed
	}
	return HistoryPasteDegraded
}
