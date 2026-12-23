package layout

import (
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

func TestScrollbarsFollowPointerInEachPane(t *testing.T) {
	state := ui.NewScrollState()
	v := ui.NewTester(func() {
		theme.Apply()
		ui.Row().Children(func() {
			for i := range 2 {
				pane := ui.ScrollView().Style(s.Width(100), s.Height(120), s.Background(s.RGB(255, 255, 255)))
				if i == 0 {
					pane.TrackScroll(state)
				}
				Configure(pane, nil).Children(func() {
					ui.Box().Style(s.Height(360), s.Width(s.Fill), s.NoShrink(true))
				})
			}
		})
	}, 220, 140)
	defer v.Close()
	check := func(left, right bool) {
		t.Helper()
		img := v.Image()
		for i, want := range []bool{left, right} {
			x := (i*100 + 95) * img.Bounds().Dx() / 220
			visible := false
			for y := 2; y < 118*img.Bounds().Dy()/140; y++ {
				if color.GrayModel.Convert(img.At(x, y)).(color.Gray).Y < 248 {
					visible = true
					break
				}
			}
			if visible != want {
				t.Fatalf("pane %d: scrollbar visible=%v, want %v", i, visible, want)
			}
		}
	}
	for _, always := range []bool{false, true} {
		v.SetPreferences(ui.Preferences{AlwaysShowScrollbars: always})
		v.MoveTo(ui.Point{X: 210, Y: 130})
		state.ScrollTo(0, 0)
		v.Frame()
		check(false, false)
		v.MoveTo(ui.Point{X: 42, Y: 30})
		check(true, false)
		v.Scroll(ui.Point{X: 42, Y: 30}, 0, 60)
		if state.Y() == 0 {
			t.Fatal("wheel scrolling stopped")
		}
		v.MoveTo(ui.Point{X: 148, Y: 30})
		check(false, true)
		v.MoveTo(ui.Point{X: 210, Y: 130})
		check(false, false)
	}
}
