package bridge

import (
	"encoding/binary"
	"os"
	"testing"
	"time"
)

// Requires a real output device and the current native library. Play silence.
func TestNativeSpeechOutput(t *testing.T) {
	if os.Getenv("KAIRO_TEST_AUDIO") != "1" {
		t.Skip("set KAIRO_TEST_AUDIO=1 to exercise AVFoundation")
	}
	var p SpeechPlayer
	defer p.Close()
	check := func() {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		if p.Pending() <= 0 {
			t.Fatal("no pending audio")
		}
		for p.Pending() > 0 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if p.Pending() != 0 {
			t.Fatal("audio did not drain")
		}
		p.Close()
	}
	pcm := make([]byte, 4800)
	for range 3 {
		if err := p.Write(pcm, 24000); err != nil {
			t.Fatal(err)
		}
	}
	check()
	wav := make([]byte, 44+len(pcm))
	copy(wav, "RIFF")
	copy(wav[8:], "WAVEfmt ")
	copy(wav[36:], "data")
	le := binary.LittleEndian
	le.PutUint32(wav[4:], uint32(len(wav)-8))
	le.PutUint32(wav[16:], 16)
	le.PutUint16(wav[20:], 1)
	le.PutUint16(wav[22:], 1)
	le.PutUint32(wav[24:], 24000)
	le.PutUint32(wav[28:], 48000)
	le.PutUint16(wav[32:], 2)
	le.PutUint16(wav[34:], 16)
	le.PutUint32(wav[40:], uint32(len(pcm)))
	if err := p.Write(wav, 0); err != nil {
		t.Fatal(err)
	}
	check()
	if err := p.Write(pcm, 24000); err != nil {
		t.Fatal(err)
	}
	p.Close()
	if p.Pending() != 0 {
		t.Fatal("audio remained after stop")
	}
}
