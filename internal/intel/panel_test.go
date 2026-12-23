package intel

import (
	"bytes"
	"image"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/ocr"
	"github.com/xkrfer/kairo/internal/intel/translate"
	"github.com/xkrfer/kairo/internal/loader"
)

func TestMain(m *testing.M) { os.Exit(apptest.Run(m)) }

func TestPanelReopenAfterDrag(t *testing.T) {
	p := newPanelState(i18n.NewManager("zh-CN", nil))
	p.win = mygo.NewWindow(mygo.WindowOptions{Hidden: true, Frameless: true, Width: 700, Height: 364})
	defer p.win.Destroy()
	area := mygo.Screen.PrimaryDisplay().WorkArea
	assertUpperCenter := func() {
		t.Helper()
		b := p.win.Bounds()
		top := b.Y - area.Y
		bottom := area.Height - b.Height - top
		if b.X != area.X+(area.Width-b.Width)/2 || top <= 0 || top >= bottom {
			t.Fatalf("panel %+v not above center on %+v", b, area)
		}
	}
	p.present(0, false)
	assertUpperCenter()
	p.win.SetPosition(120, 145)
	p.present(0, true)
	p.present(0, false)
	if x, y := p.win.Position(); x != 120 || y != 145 {
		t.Fatal("visible result jumped after update")
	}
	p.win.Hide()
	p.win.SetSize(374, 232)
	p.present(9999, false) // The display used to grab the selection disconnected.
	assertUpperCenter()
	p.noticeMode.Set(true)
	p.noticeHint.Set("请回到原应用，重新选中文字后按 ⌘⇧D。")
	p.status.Set(p.textNow(i18n.ErrorSelectionTimedOut))
	p.noticeActionLbl.Set(p.textNow(i18n.PanelUseScreenshot))
	started := false
	p.noticeAction = func() { started = !p.win.IsVisible() }
	v := ui.NewTester(p.view, 374, 232)
	defer v.Close()
	if !v.HasText("⌘⇧D") || !v.HasText("读取选中文本超时") {
		t.Fatal(v.Texts())
	}
	if err := v.Click("改用截图翻译"); err != nil || !started {
		t.Fatalf("screenshot action must hide notice first: %v", err)
	}
}

func TestContinuousOCRSelection(t *testing.T) {
	p := newPanelState(i18n.NewManager("zh-CN", nil))
	p.ocrMode.Set(true)
	p.title.Set("OCR")
	p.body.Set("first")
	p.actionText.Set("first")
	requests := 0
	p.SetCallbacks(ResultPanelCallbacks{OnContinueOCR: func() { requests++ }})
	view := ui.NewTester(p.view, 500, 400)
	defer view.Close()
	view.Drag(ui.Point{X: 240, Y: 7}, ui.Point{X: 280, Y: 20})
	if view.WindowDrags() != 1 {
		t.Fatal("top inset did not begin a window drag")
	}
	if err := view.Click("连续识别"); err != nil {
		t.Fatal(err)
	}
	view.Resize(420, 320)
	view.Frame()
	if !p.pinned.Peek() || !p.ContinuousOCREnabled() {
		t.Fatal("continuous OCR did not pin the panel")
	}
	if err := view.Click("继续框选"); err != nil || requests != 1 {
		t.Fatal("could not start a new selection", err)
	}
	p.loaderState.Set(loader.StateWorking)
	view.Frame()
	_ = view.Click("继续框选")
	if requests != 1 {
		t.Fatal("the next selection interrupted recognition")
	}
	if err := view.Click("连续识别"); err != nil || p.pinned.Peek() || p.ContinuousOCREnabled() {
		t.Fatal("could not exit continuous OCR", err)
	}
}

func TestVisionActionsSwitchInputAndExport(t *testing.T) {
	p := newPanelState(i18n.NewManager("zh-CN", nil))
	p.ocrMode.Set(true)
	p.mergedText, p.originalText = "A B", "A\nB"
	p.visionLayout.Set(ocr.Layout{Lines: p.originalText, TSV: "A\tB", Markdown: "| A | B |"})
	p.showVisionText()
	var copied string
	p.SetCallbacks(ResultPanelCallbacks{OnCopy: func(s string) { copied = s }})
	v := ui.NewTester(p.view, 500, 440)
	defer v.Close()
	if err := v.Click("保留换行"); err != nil || p.actionText.Peek() != p.originalText {
		t.Fatalf("original lines unavailable: %v", err)
	}
	v.Frame()
	if err := v.Click("复制 TSV"); err != nil || copied != "A\tB" {
		t.Fatalf("wrong TSV: %q %v", copied, err)
	}
	if err := v.Click("保留换行"); err != nil || p.body.Peek() != p.mergedText {
		t.Fatalf("lost paragraphs: %v", err)
	}
}

func TestOCRSelectionForCopyAndTranslation(t *testing.T) {
	p := newPanelState(i18n.NewManager("zh-CN", nil))
	p.ocrMode.Set(true)
	p.mergedText = "你好，Kairo world"
	p.originalText = "你好，Kairo\nworld"
	p.showVisionText()
	var copied, draft, spoken string
	p.SetCallbacks(ResultPanelCallbacks{
		OnCopy:       func(text string) { copied = text },
		OnEditSource: func(text string) { draft = text },
		OnSpeak:      func(text string, _ func(bridge.PlaybackState)) { spoken = text },
	})
	v := ui.NewTester(p.view, 500, 400)
	defer v.Close()
	click := func(s string) {
		t.Helper()
		if err := v.Click(s); err != nil {
			t.Fatal(err, v.Texts())
		}
		v.Frame()
	}
	click("复制")
	if copied != p.mergedText {
		t.Fatal(copied)
	}
	r, ok := v.Find(p.mergedText)
	if !ok {
		t.Fatal(v.Texts())
	}
	v.Drag(ui.Point{X: r.X + 1, Y: r.Y + 10}, ui.Point{X: r.X + 68, Y: r.Y + 10})
	v.Key(ui.Cmd, ui.KeyC)
	selection := v.Clipboard()
	if !strings.HasPrefix(selection, "你好") || selection == p.mergedText {
		t.Fatal(selection)
	}
	click("朗读")
	if spoken != selection {
		t.Fatal("speech ignored OCR selection", spoken)
	}
	click("停止")
	click("复制")
	click("编辑后翻译")
	if copied != selection || draft != copied {
		t.Fatal(copied, draft)
	}
	p.keepLines.Set(true)
	p.showVisionText()
	v.Frame()
	click("编辑后翻译")
	if draft != p.originalText {
		t.Fatal("stale selection", draft)
	}
}

func TestCodeReplacesOnlyLatestExcerpt(t *testing.T) {
	p := newPanelState(i18n.NewManager("zh-CN", nil))
	p.ocrMode.Set(true)
	img := image.NewNRGBA(image.Rect(0, 0, 200, 120))
	p.vision = &visionPage{
		ocrInput: &ocrInput{image: img, beforeMerged: "前文", beforeLines: "前\n文"}, merged: "error id",
		layout: ocr.Layout{Lines: "error\nid", TSV: "error\tid"}, codeLines: "  err_ID",
		code: bridge.OCRResult{Blocks: []bridge.OCRBlock{{Text: "err_ID"}}},
	}
	p.displayVision(false)
	v := ui.NewTester(p.view, 500, 440)
	defer v.Close()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err, v.Texts())
		}
		v.Frame()
	}
	click("代码模式")
	if p.body.Peek() != "前文"+OCRSeparator+"  err_ID" || v.HasText("复制 TSV") {
		t.Fatal(v.Texts())
	}
	click("保留换行")
	click("代码模式")
	if p.actionText.Peek() != "前\n文"+OCRSeparator+"error\nid" || !v.HasText("复制 TSV") {
		t.Fatal(v.Texts())
	}
	p.clearVision()
	v.Frame()
	if p.vision != nil {
		t.Fatal("source survived dismissal")
	}
	if got := ocrStats("中A\nabc", "%d/%d"); got != "2/5" {
		t.Fatal(got)
	}
}

func TestOCRWindowRetryAfterEmptyAndSwitchBackToVision(t *testing.T) {
	// apptest's window handle is a numeric ID, not an AppKit object.
	p := newResultWindow(i18n.NewManager("en", nil), func(uintptr, bool) {})
	t.Cleanup(func() {
		p.Close()
		// OnClosed posts a final Cancel update. Drain it before another test
		// mounts a standalone UI tester on the shared reactive runtime.
		mygo.RunOnMain(func() {})
	})
	first := image.NewNRGBA(image.Rect(0, 0, 180, 100))
	second := image.NewNRGBA(first.Rect)
	_, gen := p.StartOCR(t.Context(), "OCR", first, "system", 0)
	p.SetNoText(gen)
	p.Finish(gen)
	mygo.RunOnMain(func() {
		if !p.noText.Peek() || p.ocrInput.Peek() == nil {
			t.Error("empty recognition discarded its input")
		}
		_, gen = p.RetryOCR(t.Context(), first)
	})
	p.SetOCRText(gen, "demo/vision", "first")
	p.SetPhase(gen, loader.StateDone, "done")
	p.Finish(gen)
	mygo.RunOnMain(func() {
		if p.noText.Peek() || p.body.Peek() != "first" {
			t.Error("did not recover from empty recognition")
		}
		p.continuousOCR.Set(true)
	})
	_, gen = p.ContinueOCR(t.Context(), "OCR", second, "demo/vision")
	p.SetOCRText(gen, "demo/vision", "x^2")
	p.Finish(gen)
	mygo.RunOnMain(func() {
		if ctx, _ := p.RetryOCR(t.Context(), first); ctx != nil {
			t.Error("old image accepted")
		}
		_, gen = p.RetryOCR(t.Context(), second)
	})
	p.SetVisionResult(gen, second, bridge.OCRResult{Barcodes: []string{"code"}}, "system")
	p.Finish(gen)
	mygo.RunOnMain(func() {
		if p.body.Peek() != "first"+OCRSeparator+"x^2" || len(p.barcodes.Peek()) != 1 {
			t.Error("QR-only retry erased previous text")
		}
		_, gen = p.RetryOCR(t.Context(), second)
	})
	p.SetVisionResult(gen, second, bridge.OCRResult{Blocks: []bridge.OCRBlock{{Text: "last", X: 0.1, Y: 0.5, W: 0.4, H: 0.1}}}, "system")
	p.Finish(gen)
	mygo.RunOnMain(func() {
		if p.vision == nil || p.vision.image != second || p.body.Peek() != "first"+OCRSeparator+"last" {
			t.Error("wrong Vision replacement", p.body.Peek())
		}
	})
	p.Hide()
	mygo.RunOnMain(func() {
		if p.vision != nil || p.ocrInput.Peek() != nil || p.continuousOCR.Peek() {
			t.Error("dismissed review still active")
		}
	})
}

func TestReviewOriginalAndRetryReplacesOneExcerpt(t *testing.T) {
	p := newPanelState(i18n.NewManager("zh-CN", nil))
	p.ocrMode.Set(true)
	img := image.NewNRGBA(image.Rect(0, 0, 88, 2600))
	input := &ocrInput{image: img, beforeMerged: "第一段" + OCRSeparator + "  code", beforeLines: "第一\n段" + OCRSeparator + "  code"}
	p.ocrInput.Set(input)
	p.vision = &visionPage{ocrInput: input, merged: "old", layout: ocr.Layout{Lines: "old", TSV: "old"}}
	p.barcodes.Set([]string{"old QR"})
	p.displayVision(false)
	var pinned, recognized *image.NRGBA
	var chosen string
	var gen uint64
	engines := []OCREngine{{ID: "system", Label: "Vision", Local: true}, {ID: "demo/vision", Label: "Demo Vision"}}
	p.SetCallbacks(ResultPanelCallbacks{OnPinImage: func(i *image.NRGBA) { pinned = i }, OCREngines: func() []OCREngine { return engines }, OnRetryOCR: func(i *image.NRGBA, engine string) {
		recognized, chosen = i, engine
		_, gen = p.RetryOCR(t.Context(), i)
	}})
	v := ui.NewTester(p.view, 650, 560)
	defer v.Close()
	click := func(s string) {
		t.Helper()
		if err := v.Click(s); err != nil {
			t.Fatal(s, err, v.Texts())
		}
		v.Advance(300 * time.Millisecond)
	}
	click("对照原图")
	click("贴出原图")
	if pinned != img || !v.HasText("88 × 2600") || recognized != nil {
		t.Fatal("preview or pin requested OCR or lost original")
	}
	click("换引擎重识")
	click("发送图片至 Demo Vision")
	if chosen != "demo/vision" || recognized != img || gen == 0 {
		t.Fatal("unexpected OCR choice", chosen)
	}
	p.replaceOCRText(gen, chosen, " ")
	if p.vision == nil || p.body.Peek() != input.beforeMerged+OCRSeparator+"old" {
		t.Fatal("empty result replaced local recognition")
	}
	_, next := p.RetryOCR(t.Context(), img)
	p.replaceOCRText(next, chosen, "new")
	p.replaceOCRText(gen, "late", "stale")
	v.Frame()
	if p.body.Peek() != input.beforeMerged+OCRSeparator+"new" || p.originalText != input.beforeLines+OCRSeparator+"new" || p.vision != nil || len(p.barcodes.Peek()) != 0 || v.HasText("复制 TSV") {
		t.Fatal(v.Texts())
	}
	click("收起原图")
	click("换引擎重识")
	engines = engines[:1]
	click("发送图片至 Demo Vision")
	if gen == p.gen {
		t.Fatal("stale menu submitted a request")
	}
	p.clearVision()
	v.Frame()
	if v.HasText("换引擎重识") || p.ocrInput.Peek() != nil {
		t.Fatal("review retained a dismissed image")
	}
}

func TestAppendOCRTextUsesSeparatorAndHandlesEmpty(t *testing.T) {
	if got := AppendOCRText("", "first"); got != "first" {
		t.Fatalf("empty existing = %q", got)
	}
	if got := AppendOCRText("first", ""); got != "first" {
		t.Fatalf("empty incoming = %q", got)
	}
	if got := AppendOCRText("  first  ", "  second  "); got != "first"+OCRSeparator+"second" {
		t.Fatalf("append = %q", got)
	}
	combined := AppendOCRText("first", "second")
	if !strings.Contains(combined, OCRSeparator) {
		t.Fatalf("missing separator in %q", combined)
	}
	if got := AppendOCRText("   ", "   "); got != "" {
		t.Fatalf("whitespace only = %q", got)
	}
}

func TestReplaceRefusesStaleSelectionAndKeepsTranslation(t *testing.T) {
	p := newPanelState(i18n.NewManager("zh-CN", nil))
	p.showTranslation.Set(true)
	p.source.Set("My example.")
	var value string
	p.output.reset("示例")
	p.translation.Set(TranslationCard{TranslationModel: TranslationModel{ID: "example", Name: "example"}, Done: true, Replace: func(s string) bool { value = s; return false }})
	v := ui.NewTester(p.view, 620, 360)
	defer v.Close()
	if err := v.Click("回填选区"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if value != "示例" || !v.HasText("示例") || v.HasText("回填选区") || !v.HasText("选区已变更或不可写，请复制译文") {
		t.Fatalf("unexpected fallback: %v", v.Texts())
	}
}

func TestTranslationCardLayoutAndRetry(t *testing.T) {
	p := newPanelState(i18n.NewManager("zh-CN", nil))
	p.showTranslation.Set(true)
	p.showSource.Set(true)
	p.showTarget.Set(true)
	p.source.Set("An example sentence.")
	a := TranslationModel{ID: "a/first", Provider: "Provider", Name: strings.Repeat("long-model", 12)}
	b := TranslationModel{ID: "b/second", Provider: "Other", Name: "Second"}
	card := TranslationCard{TranslationModel: a, Done: true, Status: "2.7s"}
	p.output.reset("第一份译文")
	p.translation.Set(card)
	v := ui.NewTester(p.view, 600, 364)
	defer v.Close()
	assertAligned := func() {
		t.Helper()
		left, ok := v.Find(p.source.Peek())
		right, ok2 := v.Find("第一份译文")
		if !ok || !ok2 || left.Y != right.Y || left.X >= right.X {
			t.Fatalf("misaligned %v %v: %v", left, right, v.Texts())
		}
	}
	assertAligned()
	v.Resize(700, 364)
	card.Options = []TranslationModel{a, b}
	p.translation.Set(card)
	v.Frame()
	assertAligned()
	if v.HasText("Second") {
		t.Fatal("alternative model must not render a second result")
	}
	var spoken, copied string
	p.SetCallbacks(ResultPanelCallbacks{OnSpeak: func(text string, _ func(bridge.PlaybackState)) { spoken = text }, OnCopy: func(text string) { copied = text }})
	// The card footer is right-aligned with its own status, independently of the source.
	footer, ok := v.Find(card.Status)
	answer, _ := v.Find(p.output.value())
	if !ok {
		t.Fatal(v.Texts())
	}
	v.ClickAt(ui.Point{X: answer.X + 12, Y: footer.Y + footer.H/2})
	v.ClickAt(ui.Point{X: answer.X + 40, Y: footer.Y + footer.H/2})
	stop, active := v.Find("停止")
	if spoken != p.output.value() || copied != spoken || !active || stop.X < answer.X-1 {
		t.Fatalf("wrong card actions: %q %q", spoken, copied)
	}
	var retry string
	p.SetCallbacks(ResultPanelCallbacks{OnRefreshTranslation: func(req TranslationRequest) { retry = req.ModelRef }})
	card.Failed, card.Status = true, "翻译失败"
	p.translation.Set(card)
	v.Frame()
	if err := v.Click("重试"); err != nil {
		t.Fatal(err)
	}
	if retry != a.ID {
		t.Fatalf("retry used the wrong model: %s", retry)
	}
}

func TestSpeechFollowsCurrentResultButton(t *testing.T) {
	for _, kind := range []string{"translation", "ocr", "ai"} {
		t.Run(kind, func(t *testing.T) {
			p := newPanelState(i18n.NewManager("zh-CN", nil))
			p.source.Set("Where is the train station?")
			p.output.reset("火车站在哪里？")
			p.showTranslation.Set(kind == "translation")
			p.showSource.Set(kind != "ocr")
			p.ocrMode.Set(kind == "ocr")
			p.translation.Set(TranslationCard{TranslationModel: TranslationModel{ID: "test", Name: "Apple"}, Done: true})
			var signals []func(bridge.PlaybackState)
			var spoken []string
			stops := 0
			p.SetCallbacks(ResultPanelCallbacks{OnSpeak: func(text string, notify func(bridge.PlaybackState)) {
				signals = append(signals, notify)
				spoken = append(spoken, text)
			}, OnStopSpeak: func() { stops++ }})
			v := ui.NewTester(p.view, 680, 364)
			defer v.Close()
			click := func(name string) {
				t.Helper()
				if err := v.Click(name); err != nil {
					t.Fatal(err)
				}
				v.MoveTo(ui.Point{})
				v.Frame()
			}
			click("朗读")
			if len(signals) != 1 {
				t.Fatal("speech request missing")
			}
			first, ok := v.Find("停止")
			if !ok {
				t.Fatal("cannot stop during preparation")
			}
			signals[0](bridge.PlaybackPlaying)
			v.Frame()
			img := v.Image()
			v.Advance(200 * time.Millisecond)
			if bytes.Equal(img.Pix, v.Image().Pix) {
				t.Fatal("playing icon was static")
			}
			if kind != "ocr" {
				click("朗读")
				if len(signals) != 2 || spoken[0] != p.source.Peek() || spoken[1] != p.output.value() {
					t.Fatal("wrong text on switching source", spoken)
				}
				signals[1](bridge.PlaybackPlaying)
				signals[0](bridge.PlaybackFailed)
				v.Frame()
				second, ok := v.Find("停止")
				if !ok || second == first || p.status.Peek() != "" {
					t.Fatal("a late result changed the new playback")
				}
			}
			click("停止")
			signals[len(signals)-1](bridge.PlaybackPlaying)
			v.Frame()
			if _, ok := v.Find("停止"); ok || stops != 1 {
				t.Fatal("stopped button reactivated")
			}
			click("朗读")
			signals[len(signals)-1](bridge.PlaybackIdle)
			v.Frame()
			if _, ok := v.Find("停止"); ok {
				t.Fatal("completion failed to restore speaker")
			}
			click("朗读")
			signals[len(signals)-1](bridge.PlaybackFailed)
			v.Frame()
			if _, ok := v.Find("停止"); ok || p.status.Peek() != p.textNow(i18n.PanelSpeakFailed) {
				t.Fatal("speech failure left a stale player")
			}
		})
	}
}

func TestTranslationSourceLanguageMenu(t *testing.T) {
	p := newPanelState(i18n.NewManager("zh-CN", nil))
	p.showTranslation.Set(true)
	p.target.Set("zh-CN")
	card := TranslationCard{TranslationModel: TranslationModel{ID: "test", Name: "Test"}, Done: true}
	var refresh, target []TranslationRequest
	p.SetCallbacks(ResultPanelCallbacks{
		OnRefreshTranslation: func(req TranslationRequest) {
			refresh = append(refresh, req)
			card.SourceLang = req.SourceLang
			p.translation.Set(card)
		},
		OnChangeTarget: func(req TranslationRequest) { target = append(target, req) },
	})
	v := ui.NewTester(p.view, 600, 300)
	defer v.Close()
	if _, ok := v.Find("切换原文语言"); ok {
		t.Fatal("empty OCR source should not offer a menu")
	}
	p.source.Set("Gift")
	p.translation.Set(card)
	v.Frame()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatalf("%v: %v", err, v.Texts())
		}
		v.Advance(250 * time.Millisecond)
	}
	if !v.HasText("（自动识别）") || !v.HasText("英语 → 简体中文") {
		t.Fatal(v.Texts())
	}
	click("英语")
	click("自动识别")
	if len(refresh) != 0 || p.sourceMenuOpen.Peek() {
		t.Fatal("reselecting auto should only close the menu")
	}
	click("切换原文语言")
	// At the minimum window height the lower languages require scrolling.
	row, _ := v.Find("日语")
	v.Scroll(ui.Point{X: row.X + 8, Y: row.Y + row.H/2}, 0, 100)
	click("德语")
	want := TranslationRequest{Text: "Gift", Target: "zh-CN", ModelRef: "test", SourceLang: translate.LanguageDE}
	if len(refresh) != 1 || refresh[0] != want || len(target) != 0 || v.HasText("（自动识别）") || !v.HasText("德语 → 简体中文") {
		t.Fatalf("source change: %v %v %v", refresh, target, v.Texts())
	}
	click("德语 → 简体中文")
	click("日本語")
	want.Target = "ja"
	if len(target) != 1 || target[0] != want {
		t.Fatalf("lost source override on target change: %v", target)
	}
	p.switchModel("other")
	want.ModelRef = "other"
	if len(refresh) != 2 || refresh[1] != want {
		t.Fatalf("lost source override on model change: %v", refresh)
	}
	click("切换原文语言")
	click("自动识别")
	if len(refresh) != 3 || refresh[2].SourceLang != translate.LanguageAuto || !v.HasText("（自动识别）") || !v.HasText("英语 → 日本語") {
		t.Fatalf("restore auto: %v %v", refresh, v.Texts())
	}
}

func TestTranslationModelSwitch(t *testing.T) {
	p := newPanelState(i18n.NewManager("zh-CN", nil))
	p.showTranslation.Set(true)
	p.source.Set("An example sentence.")
	p.target.Set("ja")
	p.showTarget.Set(true)
	a := TranslationModel{ID: "a/model", Provider: "First", Name: "Model"}
	b := TranslationModel{ID: "b/model", Provider: "Second", Name: "Model"}
	card := TranslationCard{TranslationModel: a, Options: []TranslationModel{a}, Done: true}
	var calls []string
	p.SetCallbacks(ResultPanelCallbacks{OnRefreshTranslation: func(req TranslationRequest) {
		if req.Text != "An example sentence." || req.Target != "ja" {
			t.Fatalf("lost translation context: %+v", req)
		}
		calls = append(calls, req.ModelRef)
		card.TranslationModel, card.Done = b, false
		p.output.reset("")
		p.translation.Set(card)
	}})
	p.output.reset("第一份译文")
	p.translation.Set(card)
	v := ui.NewTester(p.view, 600, 300)
	defer v.Close()
	if _, ok := v.Find("切换翻译服务"); ok {
		t.Fatal("single model should not show a menu")
	}
	card.Options = append(card.Options, b)
	p.translation.Set(card)
	v.Frame()
	button, ok := v.Find("切换翻译服务")
	provider, hasProvider := v.Find("First")
	name, hasModel := v.Find("Model")
	if !ok || !hasProvider || !hasModel || button.X < 300 || button.X >= provider.X || button.X+button.W < name.X+name.W {
		t.Fatalf("service switch should cover the whole header: %+v, %+v, %+v", button, provider, name)
	}
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
		v.Advance(250 * time.Millisecond)
	}
	click("First")
	click("First / Model")
	if len(calls) != 0 || !v.HasText("第一份译文") {
		t.Fatal("choosing the current model should just close the menu")
	}
	click("Model")
	click("Second / Model")
	if len(calls) != 1 || calls[0] != b.ID || !v.HasText("Second") || v.HasText("First") || v.HasText("第一份译文") {
		t.Fatalf("expected the selected model to replace the previous result: %v, %v", calls, v.Texts())
	}
	v.ClickAt(ui.Point{X: button.X + 6, Y: button.Y + button.H/2})
	v.Advance(250 * time.Millisecond)
	card.Done = true
	p.output.reset("第二份译文")
	p.translation.Set(card)
	v.Advance(250 * time.Millisecond)
	click("Second / Model")
	var selected, language string
	p.SetCallbacks(ResultPanelCallbacks{OnChangeTarget: func(req TranslationRequest) { selected, language = req.ModelRef, req.Target }})
	click("英语 → 日本語")
	click("简体中文")
	if selected != b.ID || language != "zh-CN" {
		t.Fatalf("language change lost chosen model: %q, %q", selected, language)
	}
}

func TestQRResultPanelDisplaysCopyAndOpenActions(t *testing.T) {
	p := newPanelState(i18n.NewManager("zh-CN", nil))
	p.qrMode.Set(true)
	p.title.Set("二维码识别")
	p.barcodes.Set([]string{"https://github.com/xkrfer/kairo"})
	var copied, opened string
	p.SetCallbacks(ResultPanelCallbacks{
		OnCopy:    func(s string) { copied = s },
		OnOpenURL: func(u string) { opened = u },
	})
	v := ui.NewTester(p.view, 460, 260)
	defer v.Close()
	payload, ok := v.Find("https://github.com/xkrfer/kairo")
	if !ok {
		t.Fatalf("missing QR payload: %v", v.Texts())
	}
	copyBtn, hasCopy := v.Find("复制")
	openBtn, hasOpen := v.Find("在浏览器打开")
	if !hasCopy || !hasOpen {
		t.Fatalf("expected copy and open actions: %v", v.Texts())
	}
	if copyBtn.Y <= payload.Y+payload.H || openBtn.Y <= payload.Y+payload.H {
		t.Fatalf("actions must sit below the payload in the footer: payload=%+v copy=%+v open=%+v", payload, copyBtn, openBtn)
	}
	if err := v.Click("复制"); err != nil || copied != "https://github.com/xkrfer/kairo" {
		t.Fatalf("copy failed: %v %q", err, copied)
	}
	if p.status.Peek() != p.textNow(i18n.PanelCopied) {
		t.Fatalf("copy did not update footer status: %q", p.status.Peek())
	}
	if err := v.Click("在浏览器打开"); err != nil || opened != "https://github.com/xkrfer/kairo" {
		t.Fatalf("open failed: %v %q", err, opened)
	}
}

func TestQRResultPanelSinglePlainTextHidesOpenAction(t *testing.T) {
	p := newPanelState(i18n.NewManager("zh-CN", nil))
	p.qrMode.Set(true)
	p.barcodes.Set([]string{"123123123"})
	var copied string
	p.SetCallbacks(ResultPanelCallbacks{OnCopy: func(s string) { copied = s }})
	v := ui.NewTester(p.view, 460, 260)
	defer v.Close()
	if _, ok := v.Find("在浏览器打开"); ok {
		t.Fatalf("plain text QR payload must not show an open action: %v", v.Texts())
	}
	if err := v.Click("复制"); err != nil || copied != "123123123" {
		t.Fatalf("copy failed: %v %q", err, copied)
	}
	p.barcodes.Set([]string{"456456456"})
	v.Advance(250 * time.Millisecond)
	if !v.HasText("456456456") {
		t.Fatalf("updated QR payload missing: %v", v.Texts())
	}
	if err := v.Click("复制"); err != nil || copied != "456456456" {
		t.Fatalf("copy used stale payload: %v %q", err, copied)
	}
}

func TestQRResultPanelMultipleCodesOnlyOfferCopyAll(t *testing.T) {
	p := newPanelState(i18n.NewManager("zh-CN", nil))
	p.qrMode.Set(true)
	p.barcodes.Set([]string{"first payload", "https://example.com/second"})
	var copied, opened string
	p.SetCallbacks(ResultPanelCallbacks{
		OnCopy:    func(s string) { copied = s },
		OnOpenURL: func(u string) { opened = u },
	})
	v := ui.NewTester(p.view, 460, 260)
	defer v.Close()
	if !v.HasText("first payload") || !v.HasText("https://example.com/second") {
		t.Fatalf("missing QR payloads: %v", v.Texts())
	}
	if _, ok := v.Find("复制"); ok {
		t.Fatalf("multiple codes must not offer single-result copy: %v", v.Texts())
	}
	if _, ok := v.Find("在浏览器打开"); ok {
		t.Fatalf("multiple codes must not offer single-result open: %v", v.Texts())
	}
	if err := v.Click("复制全部"); err != nil || copied != "first payload\nhttps://example.com/second" {
		t.Fatalf("copy all failed: %v %q", err, copied)
	}
	if opened != "" {
		t.Fatalf("copy all opened URL unexpectedly: %q", opened)
	}
	if p.status.Peek() != p.textNow(i18n.PanelCopied) {
		t.Fatalf("copy all did not update footer status: %q", p.status.Peek())
	}
}
