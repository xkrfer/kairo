package capture

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"testing"
)

func stitchPatternPixel(row, col int) color.NRGBA {
	return color.NRGBA{
		R: uint8((row*37 + col*11 + 17) % 251),
		G: uint8((row*53 + col*7 + 29) % 241),
		B: uint8((row*19 + col*13 + 5) % 239),
		A: 255,
	}
}

func makeScrollFrame(width, height, startRow int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetNRGBA(x, y, stitchPatternPixel(startRow+y, x))
		}
	}
	return img
}

func TestScrollReplay(t *testing.T) {
	for _, tc := range []struct {
		name                string
		top, bottom, period int
		offsets             []int
	}{
		{"ordinary", 0, 0, 0, []int{0, 100, 200, 300}},
		{"header", 64, 0, 0, []int{0, 100, 200, 300}},
		{"footer", 0, 24, 0, []int{0, 100, 200, 300}},
		{"both", 64, 44, 0, []int{0, 100, 200, 300}},
		{"periodic", 0, 0, 40, []int{0, 100}},
		{"bounce", 0, 0, 0, []int{0, 100, 80, 200, 300}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			frame := func(height, offset int) *image.NRGBA {
				img := image.NewNRGBA(image.Rect(0, 0, 320, height))
				for y := 0; y < height; y++ {
					row := offset + y
					switch {
					case y < tc.top:
						row = 100000 + y
					case y >= height-tc.bottom:
						row = 200000 + height - y
					case tc.period > 0:
						row %= tc.period
					}
					for x := 0; x < 320; x++ {
						img.SetNRGBA(x, y, stitchPatternPixel(row, x))
					}
				}
				return img
			}
			s := NewStitcher(StitchOptions{MinOverlap: 120})
			for _, offset := range tc.offsets {
				_, err := s.Add(frame(480, offset))
				switch {
				case tc.period != 0 && offset > 0:
					if !errors.Is(err, ErrStitchAmbiguous) {
						t.Fatalf("accepted ambiguous offset: %v", err)
					}
				case offset == 80:
					if err == nil {
						t.Fatal("rebound appended")
					}
				default:
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			height := 780
			if tc.period != 0 {
				height = 480
			}
			if !bytes.Equal(s.Image().Pix, frame(height, 0).Pix) {
				t.Fatalf("incorrect content or height %d", s.Height())
			}
		})
	}
}

func TestStitcherIgnoresStaticPageWithChangingSidebar(t *testing.T) {
	s := NewStitcher(StitchOptions{})
	frame := makeScrollFrame(64, 100, 0)
	if _, err := s.Add(frame); err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 100; y++ {
		frame.SetNRGBA(63, y, color.NRGBA{R: 255, A: 255})
	}
	if _, err := s.Add(frame); err == nil || s.FrameCount() != 1 {
		t.Fatal("a sidebar repaint should not enable finishing a long capture")
	}
}

func TestStitchBothEndsWithFixedBars(t *testing.T) {
	frame := func(height, start int) *image.NRGBA {
		im := makeScrollFrame(320, height, start)
		for y := range height {
			for x := range 320 {
				if y < 38 {
					im.SetNRGBA(x, y, stitchPatternPixel(30000+y, x))
				}
				if y >= height-24 {
					im.SetNRGBA(x, y, stitchPatternPixel(40000+height-y, x))
				}
			}
		}
		return im
	}
	s := NewStitcher(StitchOptions{Bidirectional: true, MinOverlap: 120, MaxHeight: 980})
	for _, tc := range []struct{ pos, shift int }{{200, 0}, {320, 120}, {470, 150}, {200, 0}, {80, -120}, {0, -80}, {500, 30}} {
		if tc.pos == 200 && s.Height() > 480 {
			for _, middle := range []int{450, 400, 350, 310, 250, 230} {
				if res, err := s.Add(frame(480, middle)); err == nil && !res.Duplicate {
					t.Fatalf("repeated viewport %d was appended: %+v", middle, res)
				}
			}
		}
		res, err := s.Add(frame(480, tc.pos))
		if err != nil || res.Offset != tc.shift {
			t.Fatal(tc, res, err)
		}
	}
	if _, err := s.Add(frame(480, 530)); err != ErrStitchMaxHeight {
		t.Fatal(err)
	}
	if !bytes.Equal(s.Image().Pix, frame(980, 0).Pix) {
		t.Fatal("reverse join lost or duplicated rows")
	}
}

func TestBidirectionalStitchRejectsRepetitionAndToleratesSidebar(t *testing.T) {
	s := NewStitcher(StitchOptions{Bidirectional: true, MinOverlap: 120})
	for _, offset := range []int{0, 100} {
		im := makeScrollFrame(320, 480, offset)
		for y := range 480 {
			for x := range 105 {
				im.SetNRGBA(x, y, stitchPatternPixel(10000+y, x))
			}
		}
		res, err := s.Add(im)
		if err != nil || res.Offset != offset {
			t.Fatal(res, err)
		}
	}
	for y := range 580 {
		if s.canvas.NRGBAAt(180, y) != stitchPatternPixel(y, 180) {
			t.Fatal("moving content displaced", y)
		}
	}
	s.Reset()
	for _, offset := range []int{0, 20} {
		im := image.NewNRGBA(image.Rect(0, 0, 80, 480))
		for y := range 480 {
			for x := range 80 {
				im.SetNRGBA(x, y, stitchPatternPixel((y+offset)%40, x))
			}
		}
		if _, err := s.Add(im); offset != 0 && err != ErrStitchAmbiguous {
			t.Fatal(err)
		}
	}
	if s.Height() != 480 {
		t.Fatal("ambiguous rows accepted")
	}
}

func TestStitcherVerticalOverlapSeamlessStitch(t *testing.T) {
	s := NewStitcher(StitchOptions{})
	first := makeScrollFrame(32, 80, 0)
	res, err := s.Add(first)
	if err != nil {
		t.Fatal(err)
	}
	if res.Height != 80 || res.FrameCount != 1 || res.Offset != 0 {
		t.Fatalf("first result = %+v", res)
	}
	second := makeScrollFrame(32, 80, 30)
	res, err = s.Add(second)
	if err != nil {
		t.Fatal(err)
	}
	if res.Offset != 30 || res.Duplicate || res.Height != 110 || res.FrameCount != 2 {
		t.Fatalf("second result = %+v", res)
	}
	third := makeScrollFrame(32, 80, 60)
	res, err = s.Add(third)
	if err != nil {
		t.Fatal(err)
	}
	if res.Offset != 30 || res.Height != 140 || res.FrameCount != 3 {
		t.Fatalf("third result = %+v", res)
	}
	out := s.Image()
	if out == nil || out.Rect.Dx() != 32 || out.Rect.Dy() != 140 {
		t.Fatalf("stitched image = %#v", out)
	}
	for y := 0; y < 140; y++ {
		for x := 0; x < 32; x++ {
			want := stitchPatternPixel(y, x)
			if got := out.NRGBAAt(x, y); got != want {
				t.Fatalf("pixel (%d,%d) = %+v, want %+v", x, y, got, want)
			}
		}
	}
	// Ensure Image returns a copy that does not alias internal state.
	out.SetNRGBA(0, 0, color.NRGBA{A: 255})
	if s.Image().NRGBAAt(0, 0) == out.NRGBAAt(0, 0) {
		t.Fatal("Image must return a copy")
	}
}

func TestStitcherIgnoresStaticDuplicateFrames(t *testing.T) {
	s := NewStitcher(StitchOptions{})
	frame := makeScrollFrame(24, 60, 0)
	if _, err := s.Add(frame); err != nil {
		t.Fatal(err)
	}
	dup := makeScrollFrame(24, 60, 0)
	res, err := s.Add(dup)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Duplicate || res.Offset != 0 || res.Height != 60 || res.FrameCount != 1 {
		t.Fatalf("duplicate result = %+v", res)
	}
	if s.Duplicates() != 1 || s.Height() != 60 {
		t.Fatalf("duplicates=%d height=%d", s.Duplicates(), s.Height())
	}
	if _, err := s.Add(makeScrollFrame(24, 60, 0)); err != nil {
		t.Fatal(err)
	}
	if s.Duplicates() != 2 || s.FrameCount() != 1 {
		t.Fatalf("expected two ignored duplicates, got dup=%d frames=%d", s.Duplicates(), s.FrameCount())
	}
}

func TestStitcherMaxFramesBreakCheck(t *testing.T) {
	s := NewStitcher(StitchOptions{MaxFrames: 3})
	for i := 0; i < 3; i++ {
		if _, err := s.Add(makeScrollFrame(20, 50, i*10)); err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
	}
	if s.FrameCount() != 3 {
		t.Fatalf("frames = %d", s.FrameCount())
	}
	if _, err := s.Add(makeScrollFrame(20, 50, 40)); !errors.Is(err, ErrStitchMaxFrames) {
		t.Fatalf("err = %v, want ErrStitchMaxFrames", err)
	}
	if s.FrameCount() != 3 {
		t.Fatalf("frame count changed after limit: %d", s.FrameCount())
	}
	// Options above the hard cap are clamped to 40.
	clamped := NewStitcher(StitchOptions{MaxFrames: 999})
	if clamped.opts.MaxFrames != DefaultStitchMaxFrames {
		t.Fatalf("max frames = %d, want %d", clamped.opts.MaxFrames, DefaultStitchMaxFrames)
	}
}

func TestStitcherMaxHeightBreakCheck(t *testing.T) {
	s := NewStitcher(StitchOptions{MaxHeight: 100})
	if _, err := s.Add(makeScrollFrame(20, 80, 0)); err != nil {
		t.Fatal(err)
	}
	before := s.Image()
	if _, err := s.Add(makeScrollFrame(20, 80, 30)); !errors.Is(err, ErrStitchMaxHeight) {
		t.Fatalf("err = %v, want ErrStitchMaxHeight", err)
	}
	if s.Height() != 80 || s.FrameCount() != 1 {
		t.Fatalf("height/frames mutated after limit: %d/%d", s.Height(), s.FrameCount())
	}
	if after := s.Image(); after.Rect.Dy() != before.Rect.Dy() {
		t.Fatalf("canvas mutated after height limit: %d", after.Rect.Dy())
	}
	tooTall := NewStitcher(StitchOptions{MaxHeight: 50})
	if _, err := tooTall.Add(makeScrollFrame(10, 60, 0)); !errors.Is(err, ErrStitchMaxHeight) {
		t.Fatalf("oversized first frame err = %v", err)
	}
	clamped := NewStitcher(StitchOptions{MaxHeight: 999999})
	if clamped.opts.MaxHeight != DefaultStitchMaxHeight {
		t.Fatalf("max height = %d, want %d", clamped.opts.MaxHeight, DefaultStitchMaxHeight)
	}
}

func TestStitcherErrorsForNoOverlapAndSizeMismatch(t *testing.T) {
	s := NewStitcher(StitchOptions{})
	if _, err := s.Add(nil); !errors.Is(err, ErrStitchEmptyFrame) {
		t.Fatalf("nil frame err = %v", err)
	}
	if _, err := s.Add(makeScrollFrame(20, 60, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(makeScrollFrame(21, 60, 10)); !errors.Is(err, ErrStitchSizeMismatch) {
		t.Fatalf("size mismatch err = %v", err)
	}
	// A completely unrelated frame has no matching vertical overlap.
	other := image.NewNRGBA(image.Rect(0, 0, 20, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 20; x++ {
			// Nearly uniform noise-free pattern with inverted structure.
			v := uint8(255 - (y*3+x*5)%255)
			other.SetNRGBA(x, y, color.NRGBA{R: v, G: uint8(255 - int(v)), B: 128, A: 255})
		}
	}
	if _, err := s.Add(other); !errors.Is(err, ErrStitchNoOverlap) {
		t.Fatalf("no overlap err = %v", err)
	}
	// Reset clears everything.
	s.Reset()
	if s.Height() != 0 || s.Image() != nil || s.FrameCount() != 0 {
		t.Fatal("Reset did not clear stitcher state")
	}
}
