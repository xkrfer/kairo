package capture

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
)

func TestPickerHSVAndRecentColors(t *testing.T) {
	p := newAnnotationColorPicker()
	h := NewHistory(1)
	for _, raw := range []string{"#000", "#FFF", "#F00", "#0F0", "#00F", "#23B0DE", "#F2A0E7", "#0F0"} {
		c, _ := ParseHexColor(raw)
		p.choose(c)
		if got := p.hsv.Peek().rgb(); got != c {
			t.Fatalf("%s roundtrip: %v", raw, got)
		}
		h.rememberColor(c)
	}
	var got []string
	for _, c := range h.recentColors() {
		got = append(got, FormatHex(c))
	}
	if !slices.Equal(got, []string{"#00FF00", "#F2A0E7", "#23B0DE", "#0000FF", "#FF0000"}) {
		t.Fatalf("recent colors = %v", got)
	}
}

func TestPickerBounds(t *testing.T) {
	for _, y := range []float32{4, 420} {
		bar := ui.Rect{X: 10, Y: y, W: 524, H: 80}
		anchor := ui.Rect{X: 479, Y: y + 50, W: 44, H: 24}
		r := colorPanelBounds(bar, anchor, 600, 504, true)
		if r.X+r.W != bar.X+bar.W || r.Y < 4 || r.Y+r.H > 500 || (r.Y < y+bar.H && r.Y+r.H > y) {
			t.Fatalf("bad panel placement: bar=%v, panel=%v", bar, r)
		}
	}
}

func pickerOverlay(t *testing.T, history *History) (*ui.Tester, *Overlay) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2000, 1440))
	img.SetNRGBA(120, 90, color.NRGBA{R: 13, G: 57, B: 214, A: 255})
	o := &Overlay{
		bundle:  i18n.NewManager("zh-CN", nil),
		frame:   bridge.CaptureFrame{Image: img, ScaleFactor: 2},
		mapper:  NewSelectionMapper(2000, 1440, LogicalRect{Width: 1000, Height: 720}, 2),
		history: history,
	}
	v := ui.NewTester(func() { o.view(Point{}) }, 1000, 720)
	t.Cleanup(v.Close)
	v.Drag(ui.Point{X: 100, Y: 70}, ui.Point{X: 850, Y: 400})
	if err := v.Click("矩形"); err != nil {
		t.Fatal(err)
	}
	return v, o
}

func TestPickerPreviewCancelConfirmAndUndo(t *testing.T) {
	h := NewHistory(10)
	v, o := pickerOverlay(t, h)
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	v.Drag(ui.Point{X: 200, Y: 145}, ui.Point{X: 450, Y: 300})
	checkColor := func(want string) {
		t.Helper()
		items := o.stack.Items()
		if len(items) != 1 || FormatHex(items[0].Style.Color) != want {
			t.Fatalf("want one rectangle in %s, got %+v", want, items)
		}
	}
	click("选择颜色")
	if v.HasText("最近") || !v.HasText("HEX") {
		t.Fatalf("first open: %v", v.Texts())
	}
	click("十六进制颜色")
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("#123ABC")
	checkColor("#EF4444")
	v.Key(0, ui.KeyEscape)
	if v.HasText("HEX") || len(h.recentColors()) != 0 {
		t.Fatal("Escape did not discard preview")
	}
	checkColor("#EF4444")
	click("选择颜色")
	click("色相")
	sv, ok := v.Find("饱和度与亮度")
	if !ok || sv.W < 160 || sv.H != 80 {
		t.Fatalf("bad color plane: %v", sv)
	}
	v.Drag(sv.Center(), ui.Point{X: sv.X + sv.W + 12, Y: sv.Y - 10})
	checkColor("#EF4444")
	v.ClickAt(ui.Point{X: 150, Y: 100})
	checkColor("#00FFFF")
	if got := h.recentColors(); len(got) != 1 || FormatHex(got[0]) != "#00FFFF" {
		t.Fatalf("drag added intermediate colors: %v", got)
	}
	v.Key(ui.Cmd, ui.KeyZ)
	checkColor("#EF4444")
	click("选择颜色")
	click("#00FFFF")
	v.Key(0, ui.KeyEscape)
	v.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	checkColor("#00FFFF")
	click("选择颜色")
	click("十六进制颜色")
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("invalid")
	v.Key(0, ui.KeyEnter)
	if !v.HasText("HEX") {
		t.Fatal("invalid input dismissed the picker")
	}
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("#12a")
	v.Key(0, ui.KeyEnter)
	checkColor("#1122AA")
}

func TestPickerSamplesFrozenPixelsAndReusesRecentColor(t *testing.T) {
	h := NewHistory(10)
	v, o := pickerOverlay(t, h)
	for _, label := range []string{"选择颜色", "从截图吸色"} {
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	v.Key(0, ui.KeyEscape)
	if !v.HasText("HEX") {
		t.Fatal("Escape from sampling should return to panel")
	}
	if err := v.Click("从截图吸色"); err != nil {
		t.Fatal(err)
	}
	v.ClickAt(ui.Point{X: 60, Y: 45})
	if !v.HasText("HEX") || len(h.recentColors()) != 0 {
		t.Fatal("sampling should return to preview only")
	}
	v.ClickAt(ui.Point{X: 200, Y: 130})
	v.Drag(ui.Point{X: 200, Y: 145}, ui.Point{X: 450, Y: 300})
	if items := o.stack.Items(); len(items) != 1 || FormatHex(items[0].Style.Color) != "#0D39D6" {
		t.Fatalf("wrong sampled color: %+v", items)
	}
	v2, o2 := pickerOverlay(t, h)
	for _, label := range []string{"选择颜色", "#0D39D6"} {
		if err := v2.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	v2.ClickAt(ui.Point{X: 220, Y: 140})
	v2.Drag(ui.Point{X: 200, Y: 145}, ui.Point{X: 450, Y: 300})
	if items := o2.stack.Items(); len(items) != 1 || FormatHex(items[0].Style.Color) != "#0D39D6" {
		t.Fatalf("wrong recent color: %+v", items)
	}
}

func TestPickerOpensAboveToolbarAndPreservesOpacity(t *testing.T) {
	o := &Overlay{
		bundle: i18n.NewManager("zh-CN", nil),
		frame:  bridge.CaptureFrame{Image: image.NewNRGBA(image.Rect(0, 0, 900, 600)), ScaleFactor: 1},
		mapper: NewSelectionMapper(900, 600, LogicalRect{Width: 900, Height: 600}, 1),
	}
	v := ui.NewTesterWith(func() { o.view(Point{}) }, 900, 600, ui.TesterOptions{Dark: true})
	defer v.Close()
	v.Drag(ui.Point{X: 50, Y: 80}, ui.Point{X: 820, Y: 480})
	for _, label := range []string{"画笔", "100%"} {
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	v.Drag(ui.Point{X: 100, Y: 120}, ui.Point{X: 200, Y: 240})
	trigger, ok := v.Find("选择颜色")
	if !ok {
		t.Fatal("no color button")
	}
	v.ClickAt(trigger.Center())
	field, ok := v.Find("十六进制颜色")
	if !ok || field.Y+field.H >= trigger.Y-overlayToolbarMainH {
		t.Fatalf("panel should be above both rows: field=%v, trigger=%v", field, trigger)
	}
	v.ClickAt(field.Center())
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("345678")
	v.Key(0, ui.KeyEnter)
	if items := o.stack.Items(); len(items) != 1 || items[0].Style.Color != (color.NRGBA{R: 0x34, G: 0x56, B: 0x78, A: 153}) {
		t.Fatalf("changing RGB should keep 60%% opacity: %+v", items)
	}
}
