package layout

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// ScrollDirection describes the axes a scroll area can use.
type ScrollDirection int

const (
	Vertical ScrollDirection = iota
	Horizontal
	Both
)

// ScrollAreaProps keeps the existing shared scroll-area API while using
// MyGo's native scroll indicators underneath.
type ScrollAreaProps struct {
	Direction ScrollDirection
	Fade      bool
	State     *ui.ScrollState
}

const fadeSize = 40

// ScrollArea is the shared scroll container for Kairo. It preserves native
// wheel, trackpad, keyboard, touch and accessibility scrolling and applies the
// app-wide quiet scrollbar style.
func ScrollArea(p ScrollAreaProps, content func()) ui.Element {
	tk := theme.TokensOf()
	root := ui.Box()
	state := p.State
	if state == nil {
		state = ui.NewScrollState()
	}
	size := root.Size()

	root.Children(func() {
		var scroll ui.Element
		switch p.Direction {
		case Horizontal:
			scroll = ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX))
		case Both:
			scroll = ui.ScrollView().Style(style.Overflow(style.ScrollBoth))
		default:
			scroll = ui.ScrollView()
		}
		scroll = Configure(scroll.Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(state), tk)
		scroll.Children(content)
		if p.Fade {
			ui.Effect(func() { fadeEdges(scroll, p.Direction, size.Get(), state) })
		}
	})
	return root
}

// Configure applies the shared style to a raw ScrollView or another native
// scrolling element, such as a combobox popup panel.
func Configure(el ui.Element, tk *theme.Tokens) ui.Element {
	if tk == nil {
		tk = theme.TokensOf()
	}
	// KeepScrollbars(false) alone still respects macOS's "Always" preference
	// and flashes after programmatic scrolling. Gate only the indicators.
	el.ScrollbarStyle(scrollbarStyle(tk)).Scrollbars(false)
	return el.OnHover(func(inside bool) { el.Scrollbars(inside) })
}

func scrollbarStyle(tk *theme.Tokens) ui.ScrollbarStyle {
	return ui.ScrollbarStyle{
		TrackWidth: 10,
		ThumbWidth: 4,
		MinLength:  24,
		Thumb:      tk.TextSecondary.Alpha(0.35),
		Hover:      tk.TextSecondary.Alpha(0.55),
		Active:     tk.Text.Alpha(0.65),
	}
}

func fadeEdges(el ui.Element, d ScrollDirection, size ui.Size, state *ui.ScrollState) {
	vertical := fade(180, size.Height, state.Y(), state.MaxY()-state.Y())
	horizontal := fade(90, size.Width, state.X(), state.MaxX()-state.X())
	switch d {
	case Horizontal:
		el.Mask(ui.Mask{Image: horizontal})
	case Both:
		el.Mask(ui.Mask{Image: vertical, Composite: ui.MaskIntersect}, ui.Mask{Image: horizontal})
	default:
		el.Mask(ui.Mask{Image: vertical})
	}
}

func fade(angle, length, before, after float32) ui.LinearGradient {
	black := style.RGB(0, 0, 0)
	if length <= 0 {
		return ui.LinearGradient{From: black, To: black}
	}
	start := min(fadeSize, max(before, 0)) / length
	end := 1 - min(fadeSize, max(after, 0))/length
	return ui.LinearGradient{Angle: angle, Stops: []ui.GradientStop{
		{Color: style.Transparent, At: 0},
		{Color: black, At: start},
		{Color: black, At: end},
		{Color: style.Transparent, At: 1},
	}}
}
