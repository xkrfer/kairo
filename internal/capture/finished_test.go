package capture

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/annotate"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
)

func TestHistorySharesBudgetWithExplicitShelf(t *testing.T) {
	h := NewHistory(10)
	h.Configure(true, 32)
	frame := func() *image.NRGBA { return image.NewNRGBA(image.Rect(0, 0, 2, 2)) }
	a, b, c := frame(), frame(), frame()
	for _, im := range []*image.NRGBA{a, b, c} {
		h.Push(HistoryEntry{Frame: im})
	}
	if h.Len() != 2 || h.Entries()[0].Frame != b {
		t.Fatal("wrong eviction order")
	}
	h.Push(HistoryEntry{Frame: image.NewNRGBA(image.Rect(0, 0, 4, 4))})
	if h.Len() != 2 || !h.Store(a) || h.Len() != 1 {
		t.Fatal("raw and explicit images must share a limit")
	}
	if got, ok := h.Older(); !ok || got.Frame != c {
		t.Fatal("wrong history after trim")
	}
	h.Configure(false, 32)
	h.Push(HistoryEntry{Frame: b})
	if h.Len() != 0 || len(h.Shelf()) != 1 || !h.Store(c) || h.Store(b) {
		t.Fatal("disabled history leaked or shelf silently evicted")
	}
	h.RemoveStored(a)
	h.Clear()
	h.Configure(true, 32)
	h.Push(HistoryEntry{Frame: b})
	if got, ok := h.Older(); !ok || got.Frame != b || len(h.Shelf()) != 1 {
		t.Fatal("cursor or shelf not restored")
	}
}

func TestColorSpaceExtremes(t *testing.T) {
	for _, tc := range []struct{ rgb, hsl, hsv string }{
		{"#000", "HSL(0, 0%, 0%)", "HSV(0, 0%, 0%)"},
		{"#fff", "HSL(0, 0%, 100%)", "HSV(0, 0%, 100%)"},
		{"#804080", "HSL(300, 33%, 38%)", "HSV(300, 50%, 50%)"},
		{"#ff0080", "HSL(330, 100%, 50%)", "HSV(330, 100%, 100%)"},
	} {
		c, _ := ParseHexColor(tc.rgb)
		if HSL.Format(c) != tc.hsl || HSV.Format(c) != tc.hsv {
			t.Error(tc, HSL.Format(c), HSV.Format(c))
		}
	}
}

func TestRecordingShortcutSelectsPhysicalAreaWithoutCopy(t *testing.T) {
	var area image.Rectangle
	o := &Overlay{
		mode: ModeRecord, bundle: i18n.NewManager("zh-CN", nil),
		frame:  bridge.CaptureFrame{DisplayID: 77, Image: image.NewNRGBA(image.Rect(0, 0, 1800, 1200)), ScaleFactor: 2},
		mapper: NewSelectionMapper(1800, 1200, LogicalRect{X: -900, Width: 900, Height: 600}, 2),
		callbacks: OverlayCallbacks{
			OnRecord: func(display uint32, r image.Rectangle, scale float64) {
				if display != 77 || scale != 2 || !area.Empty() {
					t.Fatal(display, scale, area)
				}
				area = r
			},
			OnCopy: func(Selection) { t.Fatal("record mode copied screenshot") },
		},
	}
	v := ui.NewTester(func() { o.view(Point{}) }, 900, 600)
	defer v.Close()
	v.Drag(ui.Point{X: 100, Y: 100}, ui.Point{X: 110, Y: 110})
	if !area.Empty() {
		t.Fatal("tiny area accepted")
	}
	v.Drag(ui.Point{X: 600, Y: 260}, ui.Point{X: 110, Y: 70})
	if area != image.Rect(220, 140, 1200, 520) {
		t.Fatal(area)
	}
}

func TestStepCopiesAndSave(t *testing.T) {
	var save Selection
	o := &Overlay{bundle: i18n.NewManager("zh-CN", nil), frame: bridge.CaptureFrame{Image: image.NewNRGBA(image.Rect(0, 0, 900, 600)), ScaleFactor: 1}, mapper: NewSelectionMapper(900, 600, LogicalRect{Width: 900, Height: 600}, 1), callbacks: OverlayCallbacks{OnSave: func(s Selection) { save = s }}}
	v := ui.NewTester(func() { o.view(Point{}) }, 900, 600)
	defer v.Close()
	v.Drag(ui.Point{X: 110, Y: 70}, ui.Point{X: 600, Y: 260})
	if err := v.Click("步骤序号"); err != nil {
		t.Fatal(err)
	}
	v.ClickAt(ui.Point{X: 200, Y: 132})
	v.Key(ui.Cmd, ui.KeyC)
	v.Key(ui.Cmd, ui.KeyD)
	v.Key(ui.Cmd, ui.KeyV)
	v.Key(ui.Cmd, ui.KeyS)
	if len(save.Annotations) != 3 {
		t.Fatal(save.Annotations)
	}
	for i, a := range save.Annotations {
		if a.StepNumber != i+1 {
			t.Fatal("reused step number", a)
		}
	}
}

func TestSpotlightsShareShade(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	draw.Draw(img, img.Rect, image.White, image.Point{}, draw.Src)
	region := func(k annotate.Kind, x, y float64) annotate.Annotation {
		return annotate.Annotation{Kind: k, Start: annotate.Point{X: x, Y: y}, End: annotate.Point{X: x + 7, Y: y + 7}}
	}
	out := annotate.Composite(img, []annotate.Annotation{region(annotate.KindSpotlight, 2, 2), region(annotate.KindSpotlight, 5, 5)})
	if out.NRGBAAt(6, 6).R != 255 || out.NRGBAAt(3, 3).R != 255 || out.NRGBAAt(1, 1).R != 110 {
		t.Fatal("incorrect spotlight union")
	}
}

func TestTemporaryStampOverride(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 160, 80))
	draw.Draw(src, src.Rect, image.White, image.Point{}, draw.Src)
	stamp := image.NewNRGBA(image.Rect(0, 0, 14, 14))
	draw.Draw(stamp, stamp.Rect, image.Black, image.Point{}, draw.Src)
	shot := Selection{Image: src, Watermark: stamp, SkipWatermark: true}
	plain := shot.Render()
	shot.SkipWatermark = false
	marked := shot.Render()
	if plain.NRGBAAt(140, 60).R != 255 || marked.NRGBAAt(140, 60).R != 0 || src.NRGBAAt(0, 0).A != 255 {
		t.Fatal("stamp toggle modified source or failed")
	}
}

func TestScrollPilotRequiresSettledMotion(t *testing.T) {
	var p scrollPilot
	for i, dup := range []bool{true, true, false, false, true} {
		step, stop := p.observe(dup, nil)
		if stop || step != (i == 0 || i == 4) {
			t.Fatal(i, step, stop)
		}
	}
	for i := 1; i <= 6; i++ {
		step, stop := p.observe(true, nil)
		if step || stop != (i == 6) {
			t.Fatal("stationary page", i)
		}
	}
	if step, stop := p.observe(false, ErrStitchAmbiguous); step || !stop {
		t.Fatal("ambiguous page")
	}
}

func TestHorizontalStitchPreservesPixels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 700, 220))
	for x := 0; x < 700; x++ {
		for y := 0; y < 220; y++ {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x*x + y*31), G: uint8(x*29 + y), B: uint8(x/3 + y/3), A: 255})
		}
	}
	s := NewStitcher(StitchOptions{Bidirectional: true})
	for _, x := range []int{160, 300, 0} {
		if _, err := s.Add(transpose(src.SubImage(image.Rect(x, 0, x+400, 220)).(*image.NRGBA))); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(src.Pix, transpose(s.Image()).Pix) {
		t.Fatal("horizontal seam")
	}
}

func TestEditorCropsRenderedPixelsAndKeepsAnnotations(t *testing.T) {
	src := image.NewNRGBA(image.Rect(50, 40, 350, 240))
	draw.Draw(src, src.Rect, image.White, image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(72, 55, 77, 65), image.Black, image.Point{}, draw.Src)
	steps := []editStep{{crop: image.Rect(20, 10, 260, 180)}, {marks: []annotate.Annotation{{Kind: annotate.KindRect, Start: annotate.Point{X: 40, Y: 40}, End: annotate.Point{X: 70, Y: 55}, Style: annotate.Style{Color: color.NRGBA{R: 255, A: 255}, LineWidth: 2}}}}}
	sel := editSelection(src, steps)
	img := sel.Render()
	black := color.NRGBA{A: 255}
	if img.Rect != image.Rect(0, 0, 240, 170) || img.NRGBAAt(3, 6) != black || img.NRGBAAt(20, 30).R != 255 || img.NRGBAAt(20, 30).G != 0 {
		t.Fatal("annotation moved after crop")
	}
	undo := editSelection(src, steps[:1]).Render()
	if undo.NRGBAAt(3, 6) != black || undo.NRGBAAt(20, 30).G == 0 {
		t.Fatal("undo affected flattened pixels")
	}
	sel.Watermark = annotate.Watermark("Kairo {date}", time.Now())
	marked := sel.Render()
	if bytes.Equal(marked.Pix, img.Pix) || !bytes.Equal(img.Pix, editSelection(src, steps).Render().Pix) {
		t.Fatal("watermark missing or modified source")
	}
}

func TestEditorFreehandAndStepUndo(t *testing.T) {
	var result Selection
	src := image.NewNRGBA(image.Rect(0, 0, 820, 500))
	v := ui.NewTester(editorView(context.Background(), src, i18n.NewManager("zh-CN", nil), func() {}, func(s Selection, _ i18n.Key) { result = s }), 880, 640)
	defer v.Close()
	if err := v.Click("荧光笔"); err != nil {
		t.Fatal(err)
	}
	v.Drag(ui.Point{X: 100, Y: 220}, ui.Point{X: 380, Y: 220})
	if err := v.Click("步骤序号"); err != nil {
		t.Fatal(err)
	}
	v.ClickAt(ui.Point{X: 220, Y: 260})
	v.ClickAt(ui.Point{X: 250, Y: 260})
	v.Key(ui.Cmd, ui.KeyZ)
	v.ClickAt(ui.Point{X: 300, Y: 260})
	v.Key(ui.Cmd, ui.KeyC)
	a := result.Annotations
	if len(a) != 3 || a[0].Kind != annotate.KindHighlighter || len(a[0].Points) < 2 || a[1].StepNumber != 1 || a[2].StepNumber != 2 || a[2].Start.X <= a[1].Start.X+60 {
		t.Fatal(a)
	}
}

func TestEditorRequiresExplicitOutput(t *testing.T) {
	var result Selection
	var action i18n.Key
	src := image.NewNRGBA(image.Rect(0, 0, 820, 1300))
	v := ui.NewTester(editorView(context.Background(), src, i18n.NewManager("zh-CN", nil), func() {}, func(s Selection, key i18n.Key) { result, action = s, key }), 880, 640)
	defer v.Close()
	v.Drag(ui.Point{X: 110, Y: 125}, ui.Point{X: 510, Y: 325})
	if err := v.Click("矩形"); err != nil {
		t.Fatal(err)
	}
	v.Drag(ui.Point{X: 130, Y: 150}, ui.Point{X: 175, Y: 175})
	v.Key(ui.Cmd, ui.KeyZ)
	v.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if action != "" {
		t.Fatal("editing triggered output")
	}
	if err := v.Click("加入暂存架"); err != nil {
		t.Fatal(err)
	}
	if action != i18n.AddShelf || result.Rect.Width != 400 || result.Rect.Height != 200 || len(result.Annotations) != 1 {
		t.Fatalf("wrong editor result: %s %+v %+v", action, result.Rect, result.Annotations)
	}
}

func TestStitchUsesDetailsBetweenSampleColumns(t *testing.T) {
	frame := func(start int) *image.NRGBA {
		im := image.NewNRGBA(image.Rect(0, 0, 320, 480))
		for y := 0; y < 480; y++ {
			for x := 0; x < 320; x++ {
				row := (y + start) % 40
				if x == 8 {
					row = y + start
				}
				im.SetNRGBA(x, y, stitchPatternPixel(row, x))
			}
		}
		return im
	}
	s := NewStitcher(StitchOptions{MinOverlap: 120})
	if _, err := s.Add(frame(0)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Add(frame(100)); err != nil || got.Offset != 100 {
		t.Fatalf("missed unique column: %+v %v", got, err)
	}
}

func TestScrollBarCompactSizeAndBounds(t *testing.T) {
	wideW, wideH, wideStacked := scrollCompactSize(600, 1440, true, true)
	if wideStacked || wideW >= 400 || wideH != 44 {
		t.Fatalf("wide selection bar = (%d,%d,stacked=%v), want compact single row <400px", wideW, wideH, wideStacked)
	}
	narrowW, narrowH, narrowStacked := scrollCompactSize(240, 1440, true, true)
	if !narrowStacked || narrowW > 320 || narrowW < 280 || narrowH != 74 {
		t.Fatalf("narrow selection bar = (%d,%d,stacked=%v), want stacked card ~304px", narrowW, narrowH, narrowStacked)
	}
	// Tall narrow selection filling display height should place bar beside it rather than over it.
	tall := ui.Rect{X: 100, Y: 10, W: 240, H: 880}
	pos := scrollBarBoundsFor(tall, 1440, 900, float32(narrowW), float32(narrowH))
	if overlaps(pos, tall) {
		t.Fatalf("scroll bar %+v overlapped tall narrow selection %+v", pos, tall)
	}
}

func TestScrollBarAutoToggle(t *testing.T) {
	mgr := i18n.NewManager("zh-CN", nil)
	enabled := ui.NewSignal(false)
	w, h, stacked := scrollCompactSize(640, 1440, true, true)
	v := ui.NewTester(func() {
		scrollBarView(scrollBarProps{
			tr:         mgr.TNow,
			stacked:    stacked,
			canAuto:    true,
			canEdit:    true,
			baseHeight: 800,
			status:     ui.NewSignal(mgr.TNow(i18n.ToolScrollCapturing)),
			height:     ui.NewSignal(1420),
			enabled:    enabled,
			alertText:  ui.NewSignal(""),
			canReview:  ui.NewSignal(true),
			preview:    ui.NewSignal[*seamSnapshot](nil),
			onToggle:   func() { enabled.Set(!enabled.Peek()) },
			onSeam:     func(seamCommand) {},
			onCancel:   func() {},
			onEdit:     func() {},
			onFinish:   func() {},
		})
	}, float32(w), float32(h))
	defer v.Close()
	if err := v.Click("自动滚动"); err != nil {
		t.Fatalf("click 自动滚动 failed: %v", err)
	}
	if !enabled.Peek() {
		t.Fatal("expected auto-scroll enabled after clicking 自动滚动")
	}
	if err := v.Click("暂停滚动"); err != nil {
		t.Fatalf("click 暂停滚动 failed: %v", err)
	}
	if enabled.Peek() {
		t.Fatal("expected auto-scroll paused after clicking 暂停滚动")
	}
}
