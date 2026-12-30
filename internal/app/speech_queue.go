package app

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/intel/tts"
)

type speechPlayer interface {
	Write([]byte, int) error
	Pending() int
	Close()
}

type synthFunc func(context.Context, string, func(tts.Audio) error) error

type speechSegment struct {
	remaining []rune
	end       int
	blocks    chan tts.Audio
	err       error // published by closing blocks
}

func prepareSpeech(ctx context.Context, text []rune, first bool, synth synthFunc) *speechSegment {
	if len(text) == 0 || ctx.Err() != nil {
		return nil
	}
	// Keep the first request short for providers that only return files.
	n := min(480, len(text))
	if first && len(text) > 480 {
		n = 120
	}
	if n < len(text) {
		for i := n - 1; i > n/2; i-- {
			if strings.ContainsRune("。！？.!?\n ", text[i]) {
				n = i + 1
				break
			}
		}
	}
	// A response is capped at 32 MiB. Buffer up to ~245 seconds of 60 ms
	// blocks so playback speed doesn't hold a prefetched HTTP request open.
	s := &speechSegment{remaining: text, end: n, blocks: make(chan tts.Audio, 4096)}
	go func() {
		defer close(s.blocks)
		s.err = synth(ctx, strings.TrimSpace(string(text[:n])), func(a tts.Audio) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case s.blocks <- a:
				return nil
			}
		})
	}()
	return s
}

func (s *speechSegment) rest() []rune {
	text := s.remaining[s.end:]
	for len(text) > 0 && unicode.IsSpace(text[0]) {
		text = text[1:]
	}
	return text
}

type speechOutput struct {
	player   speechPlayer
	tick     <-chan time.Time
	rate     int
	playing  bool
	playback func(bridge.PlaybackState)
}

func (o *speechOutput) setPlaying(on bool) {
	if on == o.playing {
		return
	}
	o.playing = on
	if o.playback == nil {
		return
	}
	if on {
		o.playback(bridge.PlaybackPlaying)
	} else {
		o.playback(bridge.PlaybackPreparing)
	}
}

func (o *speechOutput) wait(ctx context.Context, maxMS int) error {
	for {
		pending := o.player.Pending()
		if pending < 0 {
			return errors.New("speech output stopped")
		}
		if pending <= maxMS {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-o.tick:
		}
	}
}

func (o *speechOutput) write(ctx context.Context, a tts.Audio) error {
	// Adjacent PCM segments share the engine. Drain before changing formats
	// or replacing a complete in-memory file.
	if o.rate >= 0 && (o.rate != a.Rate || o.rate == 0) {
		if err := o.wait(ctx, 0); err != nil {
			return err
		}
		o.player.Close()
	}
	o.rate = a.Rate
	if err := o.wait(ctx, 900); err != nil {
		return err
	}
	if err := o.player.Write(a.Data, a.Rate); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	o.setPlaying(true)
	return nil
}

func playSpeech(ctx context.Context, text string, playback func(bridge.PlaybackState), player speechPlayer, synth synthFunc) (string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer player.Close()
	defer cancel()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	out := speechOutput{player: player, tick: tick.C, playback: playback, rate: -1}
	for seg := prepareSpeech(ctx, []rune(strings.TrimSpace(text)), true, synth); seg != nil; {
		var next *speechSegment
		started := false
	read:
		for {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-tick.C:
				if out.playing && player.Pending() == 0 {
					out.setPlaying(false)
				}
			case a, ok := <-seg.blocks:
				if !ok {
					break read
				}
				if err := out.write(ctx, a); err != nil {
					if ctx.Err() == nil {
						out.setPlaying(false)
					}
					return string(seg.remaining), err
				}
				if !started {
					started = true
					next = prepareSpeech(ctx, seg.rest(), false, synth)
				}
			}
		}
		if seg.err != nil || !started {
			// A failed prefetch must not cut off the previous segment's tail.
			if !started {
				_ = out.wait(ctx, 0)
			}
			if ctx.Err() == nil {
				out.setPlaying(false)
			}
			if seg.err != nil {
				return string(seg.remaining), seg.err
			}
			return string(seg.remaining), errors.New("empty speech")
		}
		if next == nil {
			if err := out.wait(ctx, 0); err != nil {
				return string(seg.remaining), err
			}
			return "", nil
		}
		seg = next
	}
	return "", ctx.Err()
}
