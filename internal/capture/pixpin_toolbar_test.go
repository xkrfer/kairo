package capture

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/annotate"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
)

func TestPixPinCompactToolbarAndGroupSwitchers(t *testing.T) {
	var saved Selection
	o := &Overlay{
		bundle: i18n.NewManager("zh-CN", nil),
		frame:  bridge.CaptureFrame{Image: image.NewNRGBA(image.Rect(0, 0, 1200, 720)), ScaleFactor: 1},
		mapper: NewSelectionMapper(1200, 720, LogicalRect{Width: 1200, Height: 720}, 1),
		callbacks: OverlayCallbacks{
			OnSave: func(s Selection) { saved = s },
		},
	}
	v := ui.NewTester(func() { o.view(Point{}) }, 1200, 720)
	defer v.Close()

	// Create a selection box.
	v.Drag(ui.Point{X: 120, Y: 80}, ui.Point{X: 760, Y: 420})

	// Compact main bar exposes all 7 PixPin annotation groups without bloat.
	for _, label := range []string{"矩形", "箭头", "画笔", "放大镜", "文本", "步骤序号", "马赛克"} {
		if err := v.Click(label); err != nil {
			t.Fatalf("missing primary group button %q: %v", label, err)
		}
		// Toggle off to verify clean return to neutral state.
		if err := v.Click(label); err != nil {
			t.Fatalf("failed toggling %q off: %v", label, err)
		}
	}

	// Activate Magnifier and verify contextual controls + drag.
	if err := v.Click("放大镜"); err != nil {
		t.Fatal(err)
	}
	if !v.HasText("圆形") || !v.HasText("引出线") || !v.HasText("2×") {
		t.Fatalf("magnifier sub-bar controls missing: %v", v.Texts())
	}
	v.Drag(ui.Point{X: 300, Y: 180}, ui.Point{X: 360, Y: 220})

	// Open Arrow group -> switch to Polyline via sub-bar segmented tab -> draw 3 vertices + Enter.
	if err := v.Click("箭头"); err != nil {
		t.Fatal(err)
	}
	if err := v.Click("折线"); err != nil {
		t.Fatalf("polyline switcher tab missing: %v", err)
	}
	if !v.HasText("波浪线") {
		t.Fatalf("polyline sub-bar controls missing: %v", v.Texts())
	}
	v.ClickAt(ui.Point{X: 200, Y: 160})
	v.ClickAt(ui.Point{X: 260, Y: 210})
	v.ClickAt(ui.Point{X: 320, Y: 170})
	v.Key(0, ui.KeyEnter)

	// Open Text group -> switch to Watermark via sub-bar tab -> apply.
	if err := v.Click("文本"); err != nil {
		t.Fatal(err)
	}
	if err := v.Click("水印"); err != nil {
		t.Fatalf("watermark switcher tab missing: %v", err)
	}
	if err := v.Click("应用水印"); err != nil {
		t.Fatalf("watermark apply button missing: %v", err)
	}

	// Open Mosaic group -> verify Auto-Mosaic tab is accessible.
	if err := v.Click("马赛克"); err != nil {
		t.Fatal(err)
	}
	if !v.HasText("自动马赛克") {
		t.Fatalf("auto-mosaic switcher tab missing: %v", v.Texts())
	}

	// Save and verify annotations landed cleanly.
	v.Key(ui.Cmd, ui.KeyS)
	if len(saved.Annotations) != 3 {
		t.Fatalf("expected 3 annotations (magnifier, polyline, watermark), got %d: %+v", len(saved.Annotations), saved.Annotations)
	}
	if saved.Annotations[0].Kind != annotate.KindMagnifier ||
		saved.Annotations[1].Kind != annotate.KindPolyline ||
		saved.Annotations[2].Kind != annotate.KindWatermark {
		t.Fatalf("unexpected annotation kinds: %+v", saved.Annotations)
	}
}

func TestTextBoxCanBeMovedAndToolFontSizesAreIndependent(t *testing.T) {
	var saved Selection
	o := &Overlay{
		bundle: i18n.NewManager("zh-CN", nil),
		frame:  bridge.CaptureFrame{Image: image.NewNRGBA(image.Rect(0, 0, 1200, 720)), ScaleFactor: 1},
		mapper: NewSelectionMapper(1200, 720, LogicalRect{Width: 1200, Height: 720}, 1),
		callbacks: OverlayCallbacks{
			OnSave: func(s Selection) { saved = s },
		},
	}
	v := ui.NewTester(func() { o.view(Point{}) }, 1200, 720)
	defer v.Close()

	v.Drag(ui.Point{X: 100, Y: 80}, ui.Point{X: 800, Y: 480})

	// Place a text box and commit it.
	if err := v.Click("文本"); err != nil {
		t.Fatal(err)
	}
	v.ClickAt(ui.Point{X: 250, Y: 200})
	v.Type("Hello Kairo")
	v.Key(0, ui.KeyEnter)

	// Immediately drag the committed text box while Text tool is still active.
	v.Drag(ui.Point{X: 270, Y: 210}, ui.Point{X: 370, Y: 260})

	// Place a Step bubble and verify independent font size.
	if err := v.Click("步骤序号"); err != nil {
		t.Fatal(err)
	}
	v.ClickAt(ui.Point{X: 480, Y: 240})

	// Verify independent font size state directly.
	st := newPixPinSubBarState(true)
	st.textFontSize.Set(32)
	st.watermarkFontSize.Set(14)
	st.stepFontSize.Set(26)
	if st.currentStyle(annotate.KindText, 1).FontSize != 32 ||
		st.currentStyle(annotate.KindWatermark, 1).FontSize != 14 ||
		st.currentStyle(annotate.KindStep, 1).FontSize != 26 {
		t.Fatalf("tool font sizes must be independent: text=%v wm=%v step=%v",
			st.currentStyle(annotate.KindText, 1).FontSize,
			st.currentStyle(annotate.KindWatermark, 1).FontSize,
			st.currentStyle(annotate.KindStep, 1).FontSize)
	}

	v.Key(ui.Cmd, ui.KeyS)
	if len(saved.Annotations) != 2 || saved.Annotations[0].Kind != annotate.KindText {
		t.Fatalf("unexpected annotations: %+v", saved.Annotations)
	}
	// Original local Start.X was 150 (250-100); after dragging +100px right it should be ~250.
	moved := saved.Annotations[0]
	if moved.Start.X < 230 || moved.Start.Y < 160 {
		t.Fatalf("text box did not move on drag: start=%+v (expected around 250, 170)", moved.Start)
	}
}
