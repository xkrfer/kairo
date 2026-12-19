package speechui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/bridge"
)

type bar struct {
	period  time.Duration
	heights [5]float32
}

var waveform = [...]bar{
	{940 * time.Millisecond, [5]float32{4, 7, 3, 6, 4}},
	{1120 * time.Millisecond, [5]float32{8, 4, 10, 5, 8}},
	{1020 * time.Millisecond, [5]float32{12, 6, 10, 5, 12}},
	{880 * time.Millisecond, [5]float32{7, 10, 4, 9, 7}},
	{1180 * time.Millisecond, [5]float32{4, 3, 7, 3, 4}},
}

func (b bar) height(elapsed time.Duration) float32 {
	phase := float64(elapsed%b.period) * 4 / float64(b.period)
	i := int(phase)
	t := float32(phase - float64(i))
	return b.heights[i] + (b.heights[i+1]-b.heights[i])*t*t*(3-2*t)
}

// Icon occupies the same space throughout synthesis and playback.
func Icon(state bridge.PlaybackState) {
	if state == bridge.PlaybackIdle {
		ui.Icon(lucide.Volume2()).Style(s.FontSize(16), s.NoShrink(true))
		return
	}
	start := ui.Current().Now()
	ui.Box().Style(s.Width(16), s.Height(16), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		ink := theme.TokensOf().TextSecondary
		if state != bridge.PlaybackPlaying {
			for i := range 3 {
				p.Fill(ui.Rect{X: r.X + 3 + float32(i)*4, Y: r.Y + 7, W: 2, H: 2}, ink, 1)
			}
			return
		}
		var elapsed time.Duration
		if !p.ReduceMotion() {
			elapsed = max(0, p.Now().Sub(start))
			p.RepaintNext()
		}
		for i, b := range waveform {
			h := b.height(elapsed)
			p.Fill(ui.Rect{X: r.X + 1 + float32(i)*3, Y: r.Y + 8 - h/2, W: 2, H: h}, ink, 1)
		}
	})
}
