package bridge

import (
	"errors"
	"runtime"
	"unsafe"
)

// SpeechPlayer belongs to one playback goroutine. A superseded request can
// only stop its own player. Swift copies all borrowed samples before returning.
type SpeechPlayer struct {
	lib    *nativeLibrary
	handle uintptr
	speed  float64
}

var errSpeechPlayer = errors.New("speech playback failed")

// SetSpeed configures client-side pitch-preserved playback speed (0.5..2.0).
func (p *SpeechPlayer) SetSpeed(speed float64) {
	if speed < 0.5 {
		speed = 0.5
	} else if speed > 2.0 {
		speed = 2.0
	}
	p.speed = speed
	if p.handle != 0 && p.lib != nil && p.lib.speechSetSpeed != nil {
		p.lib.speechSetSpeed(p.handle, float32(speed))
	}
}

func (p *SpeechPlayer) Write(data []byte, rate int) error {
	if len(data) == 0 || len(data) > 32<<20 || rate < 0 || rate > 192000 {
		return errSpeechPlayer
	}
	if p.handle == 0 {
		lib, err := loadNativeLibrary()
		if err != nil {
			return err
		}
		if lib.speechCreate == nil || lib.speechWrite == nil || lib.speechPending == nil || lib.speechClose == nil {
			return errSpeechPlayer
		}
		p.lib, p.handle = lib, lib.speechCreate()
		if p.handle == 0 {
			return errSpeechPlayer
		}
		if p.speed > 0 && lib.speechSetSpeed != nil {
			lib.speechSetSpeed(p.handle, float32(p.speed))
		}
	}
	rc := p.lib.speechWrite(p.handle, unsafe.Pointer(&data[0]), int32(len(data)), int32(rate))
	runtime.KeepAlive(data)
	if rc != 0 {
		return errSpeechPlayer
	}
	return nil
}

// Pending returns queued milliseconds, or a negative value on device failure.
func (p *SpeechPlayer) Pending() int {
	if p.handle == 0 {
		return 0
	}
	return int(p.lib.speechPending(p.handle))
}

func (p *SpeechPlayer) Close() {
	if p.handle != 0 {
		p.lib.speechClose(p.handle)
		p.handle = 0
	}
}
