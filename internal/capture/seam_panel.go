package capture

import (
	"fmt"
	"image"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/spacing"
)

type seamCommand struct {
	move, adjust        int
	reset, undo, resume bool
}

type seamSnapshot struct {
	image *image.NRGBA
	delta int
}

func seamPanel(tr func(i18n.Key) string, across bool, snap *seamSnapshot, send func(seamCommand)) {
	tk := theme.TokensOf()
	btn := func(title string, cmd seamCommand) {
		action.Button(title, action.ButtonProps{Size: theme.Small}).OnClick(func() { send(cmd) })
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(spacing.Group), s.Gap(8), s.Align(s.Center)).Children(func() {
		if snap.image == nil {
			ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(tr(i18n.JoinRemoved)).Style(s.FontSize(12), s.TextColor(tk.TextSecondary))
			})
		} else {
			ui.Text(tr(i18n.SeamHint)).Style(s.FontSize(11.5), s.TextColor(tk.TextSecondary))
			ui.Box().Style(
				s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
				s.Background(tk.FillTertiary), s.Radius(8),
				s.BorderWidth(1), s.BorderColor(tk.Split),
			).Children(func() {
				ui.Image(ui.NewBitmap(snap.image)).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
			})
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.Wrap(true)).Children(func() {
			if snap.image != nil {
				prev, next, step := "←", "→", 540
				if across {
					prev, next, step = "↑", "↓", 140
				}
				btn(prev, seamCommand{move: -step})
				btn(next, seamCommand{move: step})
				ui.Box().Style(s.Width(1), s.Height(16), s.Background(tk.Split), s.Margin(0, 4))
				btn("−8", seamCommand{adjust: -8})
				btn("−1", seamCommand{adjust: -1})
				ui.Text(fmt.Sprintf("%+d px", snap.delta)).Style(
					s.FontSize(11.5), s.FontWeight(600), s.TextColor(tk.Text),
					s.Padding(0, 4),
				)
				btn("+1", seamCommand{adjust: 1})
				btn("+8", seamCommand{adjust: 8})
				btn("0 px", seamCommand{reset: true})
				ui.Box().Style(s.Width(1), s.Height(16), s.Background(tk.Split), s.Margin(0, 4))
				btn(tr(i18n.DropJoin), seamCommand{undo: true})
			}
			action.Button(tr(i18n.ResumeCapture), action.ButtonProps{Size: theme.Small, Variant: action.Primary}).OnClick(func() { send(seamCommand{resume: true}) })
		})
	})
}
