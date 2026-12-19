package bridge

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"

	"github.com/ebitengine/purego"
)

var (
	ErrSpeechAssetLimit       = errors.New("Apple Speech language reservation limit reached")
	ErrSpeechAssetUnavailable = errors.New("Apple Speech language unavailable")
	ErrSpeechAssetFailed      = errors.New("Apple Speech language update failed")
)

type assetRequest struct {
	token    uint64
	progress chan int32
	done     chan int32
}

var assetID atomic.Uint64
var currentAsset atomic.Pointer[assetRequest]

// The callback can arrive on an Apple worker thread, including after cancellation.
// Coalesce progress without ever dropping completion behind a full queue.
var onSpeechAsset = purego.NewCallback(func(token uint64, code int32) {
	r := currentAsset.Load()
	if r == nil || r.token != token {
		return
	}
	ch := r.progress
	if code < 0 || code >= 100 {
		ch = r.done
	}
	select {
	case ch <- code:
	default:
	}
})

func UpdateSpeechAsset(ctx context.Context, locale string, release bool, progress func(int)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if locale == "" || strings.IndexByte(locale, 0) >= 0 {
		return ErrSpeechAssetUnavailable
	}
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	r := &assetRequest{token: assetID.Add(1), progress: make(chan int32, 1), done: make(chan int32, 1)}
	if !currentAsset.CompareAndSwap(nil, r) {
		return ErrSpeechAssetFailed
	}
	defer currentAsset.CompareAndSwap(r, nil)
	action := int32(1)
	if release {
		action = 2
	}
	lib.speechAsset(r.token, locale, action, onSpeechAsset)
	last := -1
	for {
		select {
		case <-ctx.Done():
			lib.speechAsset(r.token, "", 0, onSpeechAsset)
			return ctx.Err()
		case n := <-r.progress:
			if int(n) > last && progress != nil {
				last = int(n)
				progress(last)
			}
		case code := <-r.done:
			if err := ctx.Err(); err != nil {
				return err
			}
			switch code {
			case 100:
				return nil
			case -2:
				return ErrSpeechAssetUnavailable
			case -3:
				return ErrSpeechAssetLimit
			case -4:
				return context.Canceled
			default:
				return ErrSpeechAssetFailed
			}
		}
	}
}
