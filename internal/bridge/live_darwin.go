package bridge

import (
	"encoding/json"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

// AppKit actions run on the main thread. Allocate each callback just once:
// purego keeps callback trampolines for the lifetime of the process.
var selectionAction func(int32, string, uint64)
var onSelection = purego.NewCallback(func(action int32, text unsafe.Pointer, id uint64) {
	if selectionAction != nil {
		selectionAction(action, borrowedString(text), id)
	}
})

func SelectionToolbar(chinese bool, action func(int32, string, uint64)) error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	selectionAction = action
	var enabled, zh int32
	if action != nil {
		enabled = 1
	}
	if chinese {
		zh = 1
	}
	lib.selectionToolbar(enabled, zh, onSelection)
	return nil
}

type PlaybackState int32

const (
	PlaybackIdle PlaybackState = iota
	PlaybackBegin
	PlaybackPlaying
	PlaybackPreparing
	PlaybackFailed
)

func SelectionPlayback(token uint64, state PlaybackState) {
	if state == PlaybackFailed {
		state = PlaybackIdle
	}
	if lib, err := loadNativeLibrary(); err == nil {
		lib.selectionPlayback(token, int32(state))
	}
}

var panelAction func(int32)
var onPanel = purego.NewCallback(func(action int32) {
	if panelAction != nil {
		panelAction(action)
	}
})

func CaptionPanel(payload string, action func(int32)) {
	if lib, err := loadNativeLibrary(); err == nil {
		panelAction = action
		lib.captionPanel(payload, onPanel)
	}
}

func CaptionPosition(position int32) {
	if lib, err := loadNativeLibrary(); err == nil {
		lib.captionPosition(position)
	}
}

type CaptionApplication struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func CaptionApplications() []CaptionApplication {
	lib, err := loadNativeLibrary()
	if err != nil {
		return nil
	}
	var apps []CaptionApplication
	if json.Unmarshal([]byte(takeCString(lib, lib.captionApplications())), &apps) != nil {
		return nil
	}
	return apps
}

func CaptionApplicationName(id string) string {
	for _, app := range CaptionApplications() {
		if app.ID == id {
			return app.Name
		}
	}
	return ""
}

const CaptionAudioOverflow int32 = -4

type audioSink struct {
	token   uint64
	samples chan<- []byte
	status  func(int32)
}

var audio atomic.Pointer[audioSink]
var onAudio = purego.NewCallback(func(token uint64, data unsafe.Pointer, n int32) {
	sink := audio.Load()
	if sink == nil || sink.token != token {
		return
	}
	if n <= 0 {
		sink.status(n)
		return
	}
	if data == nil || n > 1<<20 || n%2 != 0 {
		return
	}
	buf := append([]byte(nil), unsafe.Slice((*byte)(data), int(n))...)
	select {
	case sink.samples <- buf:
	default:
		if audio.CompareAndSwap(sink, nil) {
			sink.status(CaptionAudioOverflow)
		}
	}
})

func CaptionAudio(token uint64, application string, samples chan<- []byte, status func(int32)) error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	var pid int32
	if token == 0 {
		audio.Store(nil)
	} else {
		if application != "" {
			pid = lib.captionPID(application)
			if pid <= 0 {
				status(-3)
				return nil
			}
		}
		audio.Store(&audioSink{token, samples, status})
	}
	lib.captionAudio(token, pid, onAudio)
	return nil
}
