package intel

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/ocr"
	"github.com/xkrfer/kairo/internal/loader"
)

// Only the most recent rendered selection can be read again. Keep earlier
// excerpts as text, not pixels or a linked chain of previous selections.
type visionPage struct {
	*ocrInput
	normal, code      bridge.OCRResult
	layout            ocr.Layout
	merged, codeLines string
}

func ocrStats(s, format string) string {
	if s == "" {
		return ""
	}
	breaks := strings.Count(s, "\n")
	return fmt.Sprintf(format, breaks+1, utf8.RuneCountInString(s)-breaks)
}

func (p *ResultPanel) clearVision() {
	p.ocrInput.Set(nil)
	p.showOriginal.Set(false)
	p.ocrEngine.Set("")
	p.clearLayout()
}

func (p *ResultPanel) clearLayout() {
	p.vision = nil
	p.codeMode.Set(false)
	p.codeModeChoice.Set(0)
	p.visionLayout.Set(ocr.Layout{})
}

func (p *ResultPanel) displayVision(code bool) {
	page := p.vision
	if page == nil {
		return
	}
	layout, merged := page.layout, page.merged
	if code {
		layout = ocr.Layout{Lines: page.codeLines}
		merged = page.codeLines
	}
	p.mergedText = joinExcerpts(page.beforeMerged, merged)
	p.originalText = joinExcerpts(page.beforeLines, layout.Lines)
	p.codeMode.Set(code)
	if code {
		p.codeModeChoice.Set(1)
	} else {
		p.codeModeChoice.Set(0)
	}
	p.visionLayout.Set(layout)
	p.showVisionText()
}

func (p *ResultPanel) toggleCode() {
	page := p.vision
	if page == nil || p.ocrBusy() {
		return
	}
	if p.codeMode.Peek() || page.codeLines != "" {
		p.displayVision(!p.codeMode.Peek())
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	gen := p.begin(cancel)
	if !p.resetOutput(gen, p.output.value()) {
		cancel()
		return
	}
	p.SetPhase(gen, loader.StateWorking, p.textNow(i18n.PanelRecognizing))
	go func() {
		defer cancel()
		defer p.Finish(gen)
		result, err := bridge.RecognizeCode(ctx, page.image)
		if ctx.Err() != nil {
			return
		}
		lines := ocr.CodeLines(result.Blocks, page.image.Rect.Dx(), page.image.Rect.Dy())
		if err != nil || lines == "" {
			key := i18n.PanelOCRFailed
			if err == nil {
				key = i18n.PanelNoText
			}
			p.SetPhase(gen, loader.StateIdle, p.textNow(key))
			return
		}
		p.win.Update(func() {
			if !p.collect(gen) || p.vision != page {
				return
			}
			page.code, page.codeLines = result, lines
			p.displayVision(true)
		})
		p.SetPhase(gen, loader.StateDone, p.textNow(i18n.PanelDone))
	}()
}
