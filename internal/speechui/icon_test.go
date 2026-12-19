package speechui

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/bridge"
)

func TestOnlyPlaybackMoves(t *testing.T) {
	for _, dark := range []bool{false, true} {
		state := ui.NewSignal(bridge.PlaybackIdle)
		v := ui.NewTesterWith(func() { theme.Apply(); ui.DynamicOn(state.Get, Icon) }, 16, 16, ui.TesterOptions{Dark: dark})
		v.SetScale(2)
		frame := func() []byte { v.Advance(180 * time.Millisecond); return v.Image().Pix }
		idle := frame()
		state.Set(bridge.PlaybackPreparing)
		waiting := frame()
		if bytes.Equal(waiting, idle) || !bytes.Equal(waiting, frame()) {
			t.Fatal("preparing must have a distinct still icon")
		}
		state.Set(bridge.PlaybackPlaying)
		if bytes.Equal(frame(), frame()) {
			t.Fatal("speech has no animation")
		}
		v.SetReduceMotion(true)
		still := frame()
		if bytes.Equal(still, waiting) || !bytes.Equal(still, frame()) {
			t.Fatal("reduced motion must show a static waveform")
		}
		v.SetReduceMotion(false)
		state.Set(bridge.PlaybackIdle)
		if !bytes.Equal(frame(), idle) {
			t.Fatal("speaker did not return")
		}
		v.Close()
	}
}
