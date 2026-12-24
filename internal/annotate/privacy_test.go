package annotate

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"testing"

	"github.com/xkrfer/kairo/internal/bridge"
)

func makeSyntheticChatImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	canvas := color.NRGBA{R: 237, G: 237, B: 237, A: 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, canvas)
		}
	}
	drawTexturedAvatar := func(x0, y0, size int) {
		for y := y0; y < y0+size; y++ {
			for x := x0; x < x0+size; x++ {
				// High-contrast checkerboard/floral texture so stddev >> 14.
				v := uint8(((x*7 + y*13) % 200) + 20)
				r := v
				g := uint8(240 - v/2)
				b := uint8((x*11 ^ y*17) & 0xff)
				img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
			}
		}
	}
	fillRect := func(x0, y0, rw, rh int, c color.NRGBA) {
		for y := y0; y < y0+rh && y < h; y++ {
			for x := x0; x < x0+rw && x < w; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
	}

	// Left avatar 1 + white bubble
	drawTexturedAvatar(12, 48, 48)
	fillRect(72, 74, 280, 44, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	// Right avatar + green bubble
	fillRect(240, 140, 210, 44, color.NRGBA{R: 149, G: 236, B: 105, A: 255})
	drawTexturedAvatar(460, 138, 48)
	// Left avatar 2 + white bubble
	drawTexturedAvatar(12, 240, 48)
	fillRect(72, 266, 170, 44, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	// Left avatar 3 + white bubble + muted gray quote box
	drawTexturedAvatar(12, 336, 48)
	fillRect(72, 362, 130, 44, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	fillRect(72, 414, 220, 34, color.NRGBA{R: 222, G: 222, B: 222, A: 255})
	return img
}

func makeVisionLine(text string, px, py, pw, ph float64, imgW, imgH int) bridge.PrivacyLine {
	runes := []rune(text)
	nx := px / float64(imgW)
	ny := 1.0 - (py+ph)/float64(imgH)
	nw := pw / float64(imgW)
	nh := ph / float64(imgH)
	cboxes := make([]bridge.PrivacyNormRect, len(runes))
	step := nw / float64(max(1, len(runes)))
	for i := range runes {
		cboxes[i] = bridge.PrivacyNormRect{
			X: nx + float64(i)*step,
			Y: ny,
			W: step,
			H: nh,
		}
	}
	return bridge.PrivacyLine{
		Text:       text,
		X:          nx,
		Y:          ny,
		W:          nw,
		H:          nh,
		Confidence: 0.98,
		CharBoxes:  cboxes,
	}
}

func TestPrivacyChatEndToEnd(t *testing.T) {
	const w, h = 520, 480
	img := makeSyntheticChatImage(w, h)

	scan := bridge.PrivacyScanResult{
		Lines: []bridge.PrivacyLine{
			makeVisionLine("昨天 21:02", 210, 12, 90, 16, w, h),
			makeVisionLine("表姐", 74, 48, 32, 16, w, h),
			makeVisionLine("宝宝名字定了：王沐宸锦悦", 84, 86, 250, 22, w, h),
			makeVisionLine("这是新开的楼盘吗", 254, 152, 180, 22, w, h),
			makeVisionLine("08:15", 236, 206, 48, 16, w, h),
			makeVisionLine("表姐", 74, 240, 32, 16, w, h),
			makeVisionLine("改了，叫王芳", 84, 278, 130, 22, w, h),
			makeVisionLine("舅妈", 74, 336, 32, 16, w, h),
			makeVisionLine("满意了吧", 84, 374, 90, 22, w, h),
			makeVisionLine("浩浩：这是新开的楼盘吗", 80, 422, 200, 18, w, h),
		},
	}

	opts := DefaultAutoMosaicOptions()
	masks := DetectPrivacyRegions(scan, img, opts)

	var avatars, nicknames, persons int
	for _, m := range masks {
		switch m.AutoCategory {
		case "avatar":
			avatars++
			if m.MosaicStyle != MosaicAvatar {
				t.Errorf("avatar style = %d, want MosaicAvatar", m.MosaicStyle)
			}
		case "nickname":
			nicknames++
		case "person":
			persons++
		}
	}
	if avatars != 4 {
		t.Fatalf("detected %d avatars, want 4", avatars)
	}
	if nicknames < 4 {
		t.Fatalf("detected %d nicknames (expected 表姐x2, 舅妈, 浩浩), got %+v", nicknames, masks)
	}
	if persons < 2 {
		t.Fatalf("detected %d in-message names (expected 王沐宸锦悦, 王芳), got %+v", persons, masks)
	}

	// Verify partial-line precision on "改了，叫王芳": mask must start after "改了，叫".
	foundPartial := false
	for _, m := range masks {
		if m.AutoCategory == "person" && m.Start.Y >= 265 && m.Start.Y <= 295 {
			foundPartial = true
			if m.Start.X < 150 {
				t.Fatalf("partial name mask for 王芳 started too far left at x=%.1f (line starts at 84)", m.Start.X)
			}
		}
	}
	if !foundPartial {
		t.Fatal("missing partial mask for 王芳 inside 改了，叫王芳")
	}
}

func TestPrivacyCrossScenarioRules(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 800, 400))
	scan := bridge.PrivacyScanResult{
		Lines: []bridge.PrivacyLine{
			makeVisionLine("收货人：张伟", 20, 20, 160, 20, 800, 400),
			makeVisionLine("收货地址：上海市浦东新区世纪大道100号", 20, 60, 380, 20, 800, 400),
			makeVisionLine("订单号：20261224998877", 20, 100, 260, 20, 800, 400),
			makeVisionLine("车牌 京A88888", 20, 140, 160, 20, 800, 400),
			makeVisionLine("export API_KEY=sk-proj1234567890abcdef", 20, 180, 400, 20, 800, 400),
			makeVisionLine("Valid card 4532 0151 1283 0366", 20, 220, 300, 20, 800, 400),
			makeVisionLine("Invalid num 4532 0151 1283 0367", 20, 260, 300, 20, 800, 400),
		},
	}
	masks := DetectPrivacyRegions(scan, img, DefaultAutoMosaicOptions())
	cats := map[string]int{}
	for _, m := range masks {
		cats[m.AutoCategory]++
		if m.Start.Y >= 250 && m.Start.Y <= 285 {
			t.Fatalf("Luhn-invalid number should not be masked: %+v", m)
		}
	}
	for _, want := range []string{"person", "address", "secret", "id"} {
		if cats[want] == 0 {
			t.Errorf("missing expected category %q in %+v", want, cats)
		}
	}
}

func TestBarcodeAndAvatarAntiRecoveryErase(t *testing.T) {
	base := image.NewNRGBA(image.Rect(0, 0, 160, 100))
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	for y := 0; y < 100; y++ {
		for x := 0; x < 160; x++ {
			base.SetNRGBA(x, y, white)
		}
	}
	// Paint bright red "secret text" and "avatar" pixels inside target boxes.
	for y := 20; y < 50; y++ {
		for x := 20; x < 80; x++ {
			base.SetNRGBA(x, y, red)
		}
	}
	for y := 20; y < 70; y++ {
		for x := 100; x < 150; x++ {
			base.SetNRGBA(x, y, red)
		}
	}

	anns := []Annotation{
		{
			ID:           "bc-1",
			Kind:         KindMosaic,
			Start:        Point{X: 20, Y: 20},
			End:          Point{X: 80, Y: 50},
			MosaicStyle:  MosaicBarcode,
			AutoCategory: "person",
		},
		{
			ID:           "av-1",
			Kind:         KindMosaic,
			Start:        Point{X: 100, Y: 20},
			End:          Point{X: 150, Y: 70},
			MosaicStyle:  MosaicAvatar,
			AutoCategory: "avatar",
		},
	}

	out := Composite(base, anns)
	for y := 20; y < 70; y++ {
		for x := 20; x < 150; x++ {
			c := out.NRGBAAt(x, y)
			if c.R > 200 && c.G < 50 && c.B < 50 {
				t.Fatalf("original secret red pixel leaked at (%d,%d): %+v", x, y, c)
			}
		}
	}
}

func TestAutoUnmaskedSkipsExportAndUpdateBatchUndo(t *testing.T) {
	base := image.NewNRGBA(image.Rect(0, 0, 80, 40))
	blue := color.NRGBA{R: 10, G: 80, B: 220, A: 255}
	for y := 0; y < 40; y++ {
		for x := 0; x < 80; x++ {
			base.SetNRGBA(x, y, blue)
		}
	}

	stack := NewCommandStack()
	stack.AddBatch([]Annotation{
		{Kind: KindMosaic, Start: Point{X: 10, Y: 10}, End: Point{X: 40, Y: 30}, MosaicStyle: MosaicBarcode, AutoCategory: "person"},
		{Kind: KindMosaic, Start: Point{X: 45, Y: 10}, End: Point{X: 70, Y: 30}, MosaicStyle: MosaicSolid, AutoCategory: "person"},
	})
	items := stack.Items()
	for i := range items {
		items[i].AutoUnmasked = true
	}
	if !stack.UpdateBatch(items) {
		t.Fatal("UpdateBatch failed")
	}

	// Unmasked regions must leave exported image pixels untouched.
	out := Composite(base, stack.Items())
	if out.NRGBAAt(25, 20) != blue {
		t.Fatalf("unmasked region modified exported pixel: %+v", out.NRGBAAt(25, 20))
	}

	// Single Undo restores both regions to masked state.
	if !stack.Undo() {
		t.Fatal("Undo failed")
	}
	for _, it := range stack.Items() {
		if it.AutoUnmasked {
			t.Fatal("Undo did not restore masked state")
		}
	}
}

func TestBuildSemanticPrivacyAnnotationsDedup(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 400, 120))
	lines := []bridge.PrivacyLine{
		makeVisionLine("宝宝名字定了：王沐宸锦悦", 20, 20, 300, 24, 400, 120),
	}
	existing := []Annotation{
		{
			Kind:         KindMosaic,
			Start:        Point{X: 195, Y: 18},
			End:          Point{X: 325, Y: 46},
			AutoCategory: "person",
		},
	}
	spans := []bridge.PrivacySpanHit{
		{LineIdx: 0, StartRune: 7, EndRune: 12, Category: "person", Source: "foundation", Confidence: 0.9},
	}
	extra := BuildSemanticPrivacyAnnotations(lines, spans, existing, img, DefaultAutoMosaicOptions())
	if len(extra) != 0 {
		t.Fatalf("expected overlapping semantic hit to be deduplicated, got %+v", extra)
	}
}

func TestPrivacyRealImageManual(t *testing.T) {
	inPath := os.Getenv("KAIRO_PRIVACY_TEST_IMG")
	if inPath == "" {
		t.Skip("set KAIRO_PRIVACY_TEST_IMG to run real-image privacy verification")
	}
	f, err := os.Open(inPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	dec, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	b := dec.Bounds()
	nrgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(nrgba, nrgba.Bounds(), dec, b.Min, draw.Src)

	scan, err := bridge.ScanPrivacy(context.Background(), nrgba)
	if err != nil {
		t.Fatalf("ScanPrivacy: %v", err)
	}
	t.Logf("Pass 1: %d lines, %d visualHits, %d nltagger spans, semanticAvailable=%v, elapsed=%dms",
		len(scan.Lines), len(scan.VisualHits), len(scan.SpanHits), scan.SemanticAvailable, scan.ElapsedMs)
	for i, l := range scan.Lines {
		t.Logf("  line[%d] %q box=(%.3f,%.3f,%.3f,%.3f) chars=%d", i, l.Text, l.X, l.Y, l.W, l.H, len(l.CharBoxes))
	}
	opts := DefaultAutoMosaicOptions()
	masks := DetectPrivacyRegions(scan, nrgba, opts)
	t.Logf("Pass 1 masks (%d):", len(masks))
	for i, m := range masks {
		t.Logf("  mask[%d] cat=%s style=%d rect=(%.1f,%.1f)-(%.1f,%.1f) bg=%+v",
			i, m.AutoCategory, m.MosaicStyle, m.Start.X, m.Start.Y, m.End.X, m.End.Y, m.AutoBgColor)
	}

	if scan.SemanticAvailable && len(scan.Lines) > 0 {
		inputs := make([]bridge.PrivacySemanticLineInput, len(scan.Lines))
		for i, l := range scan.Lines {
			inputs[i] = bridge.PrivacySemanticLineInput{LineIdx: i, Text: l.Text}
		}
		sem, semErr := bridge.ScanPrivacySemantic(context.Background(), inputs)
		if semErr != nil {
			t.Logf("Pass 2 semantic error: %v", semErr)
		} else {
			t.Logf("Pass 2 semantic: %d spans, elapsed=%dms", len(sem.SpanHits), sem.ElapsedMs)
			extra := BuildSemanticPrivacyAnnotations(scan.Lines, sem.SpanHits, masks, nrgba, opts)
			t.Logf("Pass 2 extra masks: %d", len(extra))
			masks = append(masks, extra...)
		}
	}

	if outPath := os.Getenv("KAIRO_PRIVACY_TEST_OUT"); outPath != "" {
		out := Composite(nrgba, masks)
		wf, err := os.Create(outPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(wf, out); err != nil {
			_ = wf.Close()
			t.Fatal(err)
		}
		if err := wf.Close(); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote redacted output to %s", outPath)
	}
}
