package intel

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/ocr"
	"github.com/xkrfer/kairo/internal/loader"
)

func TestOCRTableActionsFitMinimumWindow(t *testing.T) {
	for _, lang := range []string{"zh-CN", "en"} {
		t.Run(lang, func(t *testing.T) {
			p := newPanelState(i18n.NewManager(lang, nil))
			p.ocrMode.Set(true)
			p.title.Set(p.textNow(i18n.PanelTitleOCR))
			input := &ocrInput{image: image.NewNRGBA(image.Rect(0, 0, 100, 50))}
			p.ocrInput.Set(input)
			p.vision = &visionPage{ocrInput: input, merged: "A B", layout: ocr.Layout{Lines: "A B", TSV: "A\tB", Markdown: "| A | B |"}}
			p.displayVision(false)
			p.continuousOCR.Set(true)
			p.loaderState.Set(loader.StateDone)
			p.elapsedText.Set("12.3s")
			p.status.Set(p.textNow(i18n.PanelDone))
			var copied string
			p.SetCallbacks(ResultPanelCallbacks{OnCopy: func(text string) { copied = text }})
			v := ui.NewTester(p.view, 420, 320)
			defer v.Close()
			for _, key := range []i18n.Key{i18n.PanelOCRResult, i18n.OCRProse, i18n.OCRCodeMode, i18n.OCRKeepLines, i18n.OCREditTranslate, i18n.CopyTable, i18n.CopyTSV} {
				label := p.textNow(key)
				r, ok := v.Find(label)
				if !ok || r.W <= 0 || r.H <= 0 || r.X < 16 || r.X+r.W > 420-16 || r.Y < 0 || r.Y+r.H > 320-12 {
					t.Errorf("%q outside result card: %+v", label, r)
				}
			}
			if err := v.Click(p.textNow(i18n.CopyTSV)); err != nil || copied != "A\tB" {
				t.Fatalf("TSV button unreachable: %q, %v", copied, err)
			}
			v.Frame()
			if overflow := p.resultScroll.MaxY(); overflow > 0 {
				t.Errorf("copy feedback clipped a single line of text by %.1f px", overflow)
			}
		})
	}
}

func TestOCRProofreadAndCopyPill(t *testing.T) {
	p := newPanelState(i18n.NewManager("zh-CN", nil))
	p.ocrMode.Set(true)
	p.title.Set(p.textNow(i18n.PanelTitleOCR))
	input := &ocrInput{image: image.NewNRGBA(image.Rect(0, 0, 100, 50))}
	p.ocrInput.Set(input)
	p.vision = &visionPage{ocrInput: input, merged: "今天的风很温柔", layout: ocr.Layout{Lines: "今天的风很温柔"}}
	p.displayVision(false)
	var copied string
	p.SetCallbacks(ResultPanelCallbacks{OnCopy: func(text string) { copied = text }})

	v := ui.NewTester(p.view, 500, 380)
	defer v.Close()

	if err := v.Click(p.textNow(i18n.OCRProofread)); err != nil {
		t.Fatalf("click proofread failed: %v", err)
	}
	if !p.proofreading.Peek() {
		t.Fatal("expected proofreading mode active")
	}
	p.proofreadText.Set("今天的风很温柔，阳光正好。")
	if err := v.Click(p.textNow(i18n.PanelCopy)); err != nil {
		t.Fatalf("click copy pill failed: %v", err)
	}
	if copied != "今天的风很温柔，阳光正好。" {
		t.Fatalf("copied = %q, want proofread text", copied)
	}
	if err := v.Click(p.textNow(i18n.OCRProofreadDone)); err != nil {
		t.Fatalf("click proofread done failed: %v", err)
	}
	if p.proofreading.Peek() || p.body.Peek() != "今天的风很温柔，阳光正好。" {
		t.Fatalf("expected proofread text committed, proofreading=%v body=%q", p.proofreading.Peek(), p.body.Peek())
	}
}
