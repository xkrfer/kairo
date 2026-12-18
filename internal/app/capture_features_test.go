package app

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/annotate"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/capture"
	"github.com/xkrfer/kairo/internal/i18n"
)

func TestManualTranslationOnlySubmitsExplicitly(t *testing.T) {
	var requests []string
	v := ui.NewTester(manualView("", i18n.NewManager("zh-CN", nil).TNow, func() {}, func(s string) { requests = append(requests, s) }), 500, 250)
	defer v.Close()
	v.Type("Kairo")
	v.Key(0, ui.KeyEnter)
	v.Type("测试")
	if len(requests) != 0 {
		t.Fatal("typing sent text")
	}
	v.Key(ui.Cmd, ui.KeyEnter)
	if len(requests) != 1 || requests[0] != "Kairo\n测试" {
		t.Fatalf("expected one multiline request: %q, %v", requests, v.Texts())
	}
}

func TestDragPNGMaterializesOnlyOnRequest(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	c := Coordinator{cfg: DefaultConfig()}
	c.cfg.Output.Watermark = "Kairo"
	img := image.NewNRGBA(image.Rect(0, 0, 384, 100))
	data := c.dragImage(img)
	if _, err := os.Stat(temporaryPNGDir()); !os.IsNotExist(err) {
		t.Fatal("drag allocated a file before a receiver requested it")
	}
	paths, err := data.Files()
	if err != nil || len(paths) != 1 || filepath.Dir(paths[0]) != temporaryPNGDir() {
		t.Fatal(paths, err)
	}
	f, err := os.Open(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	out, err := png.Decode(f)
	if err != nil || out.Bounds() != img.Rect {
		t.Fatal("invalid drag image", err)
	}
	marked := false
	for p := range img.Rect.Dx() {
		for q := range img.Rect.Dy() {
			_, _, _, a := out.At(p, q).RGBA()
			marked = marked || a != 0
			if img.NRGBAAt(p, q).A != 0 {
				t.Fatal("watermark changed original")
			}
		}
	}
	if !marked {
		t.Fatal("export lacked watermark")
	}
}

func TestRecaptureNeedsFreshMatchingFrame(t *testing.T) {
	var c Coordinator
	c.rememberArea(capture.Selection{DisplayID: 3, ScaleFactor: 2, Rect: capture.PixelRect{X: 12, Y: 6, Width: 10, Height: 4}, DisplayBounds: capture.LogicalRect{X: -20, Width: 20, Height: 10}, Annotations: []annotate.Annotation{{Kind: annotate.KindBlur}}})
	f := bridge.CaptureFrame{Image: image.NewNRGBA(image.Rect(0, 0, 40, 20)), ScaleFactor: 2, DisplayID: 3}
	f.Image.Set(12, 6, color.White)
	s, ok := c.lastArea.crop(f)
	if !ok || !c.lastArea.review || s.Image.NRGBAAt(0, 0).R != 255 || len(s.Annotations) != 0 {
		t.Fatal("wrong pixels or unsafe replay")
	}
	f.ScaleFactor = 1
	if _, ok = c.lastArea.crop(f); ok {
		t.Fatal("changed scale")
	}
	f.ScaleFactor = 2
	f.DisplayID = 7
	if _, ok = c.lastArea.crop(f); ok {
		t.Fatal("changed display")
	}
}

func TestRecordingPathUsesCaptureTemplate(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	now := time.Date(2026, 12, 17, 11, 34, 56, 0, time.Local)
	out := OutputConfig{QuickSaveDir: "~/我的 录屏", FilenameTemplate: "演示.v2-$HH-mm-ss$.HEIC"}
	if got := recordingPath(out, now); got != filepath.Join(home, "我的 录屏", "演示.v2-11-34-56.mp4") {
		t.Fatal(got)
	}
	for _, name := range []string{"../clip.png", "/tmp/clip", "hidden/clip", ".gif", ".hidden", "clip\x00.png"} {
		out.FilenameTemplate = name
		if got := recordingPath(out, now); got != "" {
			t.Fatalf("unsafe template: %q", got)
		}
	}
	out.QuickSaveDir, out.FilenameTemplate = "relative", "clip"
	if recordingPath(out, now) != "" {
		t.Fatal("relative save directory")
	}
}

func TestSaveUniqueRacingWriters(t *testing.T) {
	dir := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 10, 8))
	path := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if _, err := saveUnique(dir, "shot.png", img, 90); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if _, err := saveUnique(dir, "shot.png", nil, 90); err == nil {
		t.Fatal("empty save succeeded")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 7 {
		t.Fatal(entries, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "keep" {
		t.Fatal("overwrote original")
	}
}

func TestCollageGeometryAndBudget(t *testing.T) {
	items := []*image.NRGBA{image.NewNRGBA(image.Rect(20, 10, 24, 16)), image.NewNRGBA(image.Rect(0, 0, 7, 2)), image.NewNRGBA(image.Rect(0, 0, 2, 3))}
	items[2].Set(0, 0, color.Black)
	fill := color.NRGBA{R: 255, A: 255}
	layout := collageLayout{columns: 2, gap: 3, align: 1, percent: 100, fill: fill}
	p := layout.plan(items, 14*12*4)
	img := p.render(items, 128)
	if img == nil || img.Rect != image.Rect(0, 0, 14, 12) || img.NRGBAAt(1, 9).R != 0 || img.NRGBAAt(5, 8) != fill || p.tiles[1].Min != image.Pt(7, 2) {
		t.Fatal(p)
	}
	if !layout.plan(items, 14*12*4-1).bounds.Empty() {
		t.Fatal("ignored padded budget")
	}
}

func TestCollageInlineEditingKeepsShelfOriginals(t *testing.T) {
	c := &Coordinator{ctx: context.Background(), cfg: DefaultConfig(), bundle: i18n.NewManager("zh-CN", nil)}
	a := image.NewNRGBA(image.Rect(0, 0, 820, 500))
	b := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	items := []*image.NRGBA{a, b}
	closed := false
	v := ui.NewTester(c.collageView(items, func() { closed = true }), 880, 640)
	defer v.Close()
	click := func(name string) {
		t.Helper()
		if err := v.Click(name); err != nil {
			t.Fatal(err, v.Texts())
		}
	}
	check := func(text string) {
		t.Helper()
		if closed || !slices.Contains(v.Texts(), text) {
			t.Fatal(closed, v.Texts())
		}
	}
	check("932 × 500 px")
	click("裁剪与标注")
	v.Drag(ui.Point{X: 110, Y: 160}, ui.Point{X: 510, Y: 360})
	v.Key(ui.Cmd, ui.KeyC)
	check("应用到拼图")
	v.Key(0, ui.KeyEscape)
	check("932 × 500 px")
	click("裁剪与标注")
	v.Drag(ui.Point{X: 110, Y: 160}, ui.Point{X: 510, Y: 360})
	v.Key(ui.Cmd, ui.KeyS)
	check("512 × 200 px")
	click("顺时针旋转 90°")
	check("312 × 400 px")
	click("↓")
	check("#2")
	click("还原原图")
	check("932 × 500 px")
	if items[0] != a || items[1] != b {
		t.Fatal("shelf reordered by tile edit")
	}
}

func TestCollageScaledCornersAndMargins(t *testing.T) {
	src := image.NewNRGBA(image.Rect(9, 3, 49, 43))
	draw.Draw(src, src.Rect, image.White, image.Point{}, draw.Src)
	items := []*image.NRGBA{src, src}
	for _, fill := range []color.NRGBA{{}, {R: 7, G: 55, A: 255}} {
		layout := collageLayout{columns: 2, gap: 8, padding: 8, radius: 12, percent: 50, fill: fill}
		p := layout.plan(items, 52*28*4)
		img := p.render(items, 100)
		if img == nil || img.Rect != image.Rect(0, 0, 52, 28) || img.NRGBAAt(4, 4) != fill || img.NRGBAAt(28, 4) != fill || img.NRGBAAt(25, 12) != fill || img.NRGBAAt(35, 12).R != 255 {
			t.Fatal(p)
		}
		if !layout.plan(items, 52*28*4-1).bounds.Empty() || src.NRGBAAt(9, 3).A != 255 {
			t.Fatal("budget ignored or source changed")
		}
	}
}

func TestOptionalShortcutRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := DefaultConfig()
	cfg.Output.ShowCard = true
	cfg.Output.AdaptiveClipboard = true
	cfg.Shortcuts.Repeat = "Option+9"
	cfg.Shortcuts.Shelf = "Alt+9"
	if !errors.Is(ValidateShortcuts(cfg.Shortcuts), ErrShortcutConflict) {
		t.Fatal("missed conflict")
	}
	cfg.Shortcuts.Shelf = ""
	if err := SaveConfigTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	out, err := LoadConfigFrom(path)
	if err != nil || !out.Output.ShowCard || !out.Output.AdaptiveClipboard || out.Shortcuts.Repeat != "Alt+9" || out.Shortcuts.Shelf != "" {
		t.Fatal(err, out.Shortcuts)
	}
}
