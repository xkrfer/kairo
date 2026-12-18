package capture

import (
	"bytes"
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/i18n"
)

func TestSeamRollbackBothEdges(t *testing.T) {
	frame := func(offset int) *image.NRGBA {
		im := makeScrollFrame(256, 400, offset)
		for y := 0; y < 25; y++ {
			for x := range 256 {
				im.SetNRGBA(x, y, stitchPatternPixel(4000+y, x))
				im.SetNRGBA(x, 399-y, stitchPatternPixel(8000+y, x))
			}
		}
		return im
	}
	for _, pos := range []int{100, 400} {
		s := NewStitcher(StitchOptions{Bidirectional: true, ReviewSeam: true, MaxFrames: 3, MinOverlap: 100})
		for _, y := range []int{200, 300} {
			if _, err := s.Add(frame(y)); err != nil {
				t.Fatal(err)
			}
		}
		before := s.Image()
		if _, err := s.Add(frame(pos)); err != nil {
			t.Fatal(err)
		}
		joined := s.Image()
		if _, err := s.Add(frame(pos)); err != ErrStitchMaxFrames {
			t.Fatal(err)
		}
		if !s.adjustSeam(8) || s.adjustSeam(33) || s.adjustSeam(-33) {
			t.Fatal("offset bounds")
		}
		if s.seamPreview(true, 20) == nil || !bytes.Equal(s.Image().Pix, joined.Pix) {
			t.Fatal("preview changed canvas")
		}
		s.resolveSeam(true)
		if s.FrameCount() != 2 || s.Height() != 500 || !bytes.Equal(before.Pix, s.Image().Pix) || s.review != nil {
			t.Fatal("rollback", pos)
		}
		if _, err := s.Add(frame(pos)); err != nil || !bytes.Equal(s.Image().Pix, joined.Pix) {
			t.Fatal("rejoin", pos, err)
		}
		s.Reset()
		if s.seamPreview(false, 0) != nil {
			t.Fatal("stale preview")
		}
	}
}

func TestSeamCorrectionPreviewMatchesExport(t *testing.T) {
	for _, pos := range []int{100, 400} {
		for _, delta := range []int{-7, 8} {
			s := NewStitcher(StitchOptions{Bidirectional: true, ReviewSeam: true, MaxHeight: 608})
			for _, y := range []int{200, 300, pos} {
				if _, err := s.Add(makeScrollFrame(256, 400, y)); err != nil {
					t.Fatal(err)
				}
			}
			if s.adjustSeam(9) || !s.adjustSeam(delta) {
				t.Fatal("height limit")
			}
			preview := s.seamPreview(false, 128)
			horizontal := s.seamPreview(true, 128)
			s.resolveSeam(false)
			if s.Height() != 600+delta || s.FrameCount() != 3 {
				t.Fatal("geometry")
			}
			cut, horizontalCut := 350+delta, 250+delta
			if pos == 100 {
				cut, horizontalCut = 250, 250
			}
			for y := range s.Height() {
				row := min(200, pos) + y
				if y >= cut {
					row -= delta
				}
				for x := range 256 {
					want := stitchPatternPixel(row, x)
					if s.canvas.NRGBAAt(x, y) != want {
						t.Fatal("incorrect row", pos, delta, x, y)
					}
				}
				if y >= cut-90 && y < cut+90 {
					want := stitchPatternPixel(row, 128)
					if preview.NRGBAAt(128, y-cut+90) != want || horizontal.NRGBAAt(y-cut+horizontalCut, 90) != want {
						t.Fatal("preview mismatch", pos, delta, y)
					}
				}
			}
		}
	}
}

func TestSeamPanelCommands(t *testing.T) {
	var got seamCommand
	v := ui.NewTester(func() {
		theme.Apply()
		seamPanel(i18n.NewManager("zh-CN", nil).TNow, false, &seamSnapshot{image: makeScrollFrame(680, 180, 0)}, func(c seamCommand) { got = c })
	}, 790, 266)
	defer v.Close()
	for title, want := range map[string]seamCommand{"+1": {adjust: 1}, "−8": {adjust: -8}, "撤销上次拼接": {undo: true}, "继续采集": {resume: true}} {
		if err := v.Click(title); err != nil || got != want {
			t.Fatal(title, got, err)
		}
	}
}
