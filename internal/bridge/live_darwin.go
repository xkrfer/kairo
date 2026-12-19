package bridge

import (
	"encoding/json"
	"strconv"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/xkrfer/kairo/internal/intel/asr"
)

type PlaybackState uint8

const (
	PlaybackIdle PlaybackState = iota
	PlaybackPreparing
	PlaybackPlaying
	PlaybackFailed
)

// purego keeps callback trampolines for the lifetime of the process.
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

type SpeechLocale struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Reserved  bool   `json:"reserved"`
}

func AppleSpeechLocales(language string) []SpeechLocale {
	lib, err := loadNativeLibrary()
	if err != nil {
		return nil
	}
	var locales []SpeechLocale
	if json.Unmarshal([]byte(takeCString(lib, lib.speechLocales(language))), &locales) != nil {
		return nil
	}
	return locales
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

const (
	CaptionAudioOverflow    int32 = -4
	SpeechPermissionDenied  int32 = -6
	SpeechLocaleUnavailable int32 = -7
	SpeechRecognitionFailed int32 = -8
)

type audioSink struct {
	token       uint64
	samples     chan<- []byte
	transcripts chan<- asr.Event
	status      func(int32)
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
	if sink.samples == nil || data == nil || n > 1<<20 || n%2 != 0 {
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

var onTranscript = purego.NewCallback(func(token, turn uint64, data unsafe.Pointer, n, final int32) {
	sink := audio.Load()
	if sink == nil || sink.token != token || sink.transcripts == nil || data == nil || n < 0 || n > 1<<20 {
		return
	}
	event := asr.Event{ID: strconv.FormatUint(turn, 10), Text: string(unsafe.Slice((*byte)(data), int(n))), Final: final != 0}
	select {
	case sink.transcripts <- event:
	default:
		if event.Final && audio.CompareAndSwap(sink, nil) {
			sink.status(CaptionAudioOverflow)
		}
	}
})

func StopCaptionAudio() {
	audio.Store(nil)
	if lib, err := loadNativeLibrary(); err == nil {
		lib.captionAudio(0, 0, onAudio)
	}
}

func CaptionAudio(token uint64, application string, samples chan<- []byte, status func(int32)) error {
	return startAudio(application, "", &audioSink{token: token, samples: samples, status: status})
}

func AppleCaptions(token uint64, application, locale string, events chan<- asr.Event, status func(int32)) error {
	return startAudio(application, locale, &audioSink{token: token, transcripts: events, status: status})
}

func startAudio(application, locale string, sink *audioSink) error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	var pid int32
	if application != "" {
		pid = lib.captionPID(application)
		if pid <= 0 {
			sink.status(-3)
			return nil
		}
	}
	audio.Store(sink)
	if sink.transcripts != nil {
		lib.captionApple(sink.token, pid, locale, onAudio, onTranscript)
	} else {
		lib.captionAudio(sink.token, pid, onAudio)
	}
	return nil
}
