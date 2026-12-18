package ocr

import (
	"testing"

	"github.com/xkrfer/kairo/internal/bridge"
)

func block(text string, x, y, w, h float64) bridge.OCRBlock {
	return bridge.OCRBlock{Text: text, X: x, Y: y, W: w, H: h, Confidence: 0.99}
}

func TestLayoutKeepsMissingColumnsAndSkipsTitle(t *testing.T) {
	rows := []bridge.OCRBlock{
		block("价格表", .3, .9, .3, .05),
		block("Qty", .4, .805, .1, .04), block("Name", .1, .8, .15, .04), block("Cost", .7, .8, .1, .04),
		block("A|B", .1, .6, .15, .04), block("99", .75, .6, .05, .04),
		block("C", .1, .4, .1, .04), block("5", .4, .4, .05, .04), block("15", .7, .4, .1, .04),
	}
	got := Analyze(rows, 900, 500)
	if got.TSV != "Name\tQty\tCost\nA|B\t\t99\nC\t5\t15" || got.Markdown != "| Name | Qty | Cost |\n| --- | --- | --- |\n| A\\|B |  | 99 |\n| C | 5 | 15 |" {
		t.Fatalf("unexpected exports: %+v", got)
	}
	rows[5].X = .55
	if Analyze(rows, 900, 500).TSV != "" {
		t.Fatal("uncertain column must fall back to plain text")
	}
}

func TestCodePreservesIdentifiersAndShortPunctuation(t *testing.T) {
	blocks := []bridge.OCRBlock{
		block("}", .09, .15, .008, .009), block("// OK", .29, .5, .05, .04),
		block("if ready {", .05, .8, .1, .04), block("get_ID2()", .13, .5, .09, .04),
	}
	if got := CodeLines(blocks, 1000, 480); got != "if ready {\n        get_ID2()       // OK\n    }" {
		t.Fatalf("code: %q", got)
	}
}

func TestLayoutKeepsCodeLines(t *testing.T) {
	got := Analyze([]bridge.OCRBlock{block("if ok {", 0, .8, .3, .04), block("send()", .044, .7, .1, .04), block("}", 0, .6, .03, .04)}, 800, 400)
	if got.Lines != "if ok {\n    send()\n}" || got.TSV != "" {
		t.Fatalf("code formatting: %+v", got)
	}
}

func TestLayoutRejectsAlignedProseAndLogs(t *testing.T) {
	for _, pair := range [][2]string{{"A paragraph in the first column", "Another column of prose"}, {"[12:34:56]", "Server started"}} {
		var blocks []bridge.OCRBlock
		for _, y := range []float64{.8, .7, .6} {
			blocks = append(blocks, block(pair[0], .05, y, .39, .05), block(pair[1], .52, y, .38, .05))
		}
		if got := Analyze(blocks, 900, 500); got.TSV != "" || got.Markdown != "" || got.Lines == "" {
			t.Fatalf("misclassified text: %+v", got)
		}
	}
}

func TestMergeWrappedLatinParagraph(t *testing.T) {
	merger := NewParagraphMerger(MergeOptions{})
	// Vision coordinates: origin bottom-left. Two adjacent lines, same indent.
	got := merger.Merge([]bridge.OCRBlock{
		block("Hello", 0.10, 0.70, 0.30, 0.03),
		block("world", 0.10, 0.66, 0.30, 0.03),
	})
	if got != "Hello world" {
		t.Fatalf("merge = %q, want %q", got, "Hello world")
	}
}

func TestMergeCJKWithoutSpace(t *testing.T) {
	merger := NewParagraphMerger(MergeOptions{})
	got := merger.Merge([]bridge.OCRBlock{
		block("本地优先", 0.10, 0.70, 0.30, 0.03),
		block("隐私可控", 0.10, 0.66, 0.30, 0.03),
	})
	if got != "本地优先隐私可控" {
		t.Fatalf("merge = %q, want CJK joined without spaces", got)
	}
}

func TestMergeLargeGapStartsParagraph(t *testing.T) {
	merger := NewParagraphMerger(MergeOptions{})
	got := merger.Merge([]bridge.OCRBlock{
		block("First paragraph.", 0.10, 0.80, 0.40, 0.03),
		block("Second paragraph.", 0.10, 0.60, 0.40, 0.03),
	})
	if got != "First paragraph.\nSecond paragraph." {
		t.Fatalf("merge = %q", got)
	}
}

func TestMergeIndentChangePreservesCodeLine(t *testing.T) {
	merger := NewParagraphMerger(MergeOptions{})
	got := merger.Merge([]bridge.OCRBlock{
		block("func main() {", 0.10, 0.80, 0.30, 0.03),
		block("return", 0.13, 0.76, 0.20, 0.03),
		block("}", 0.10, 0.72, 0.05, 0.03),
	})
	if got != "func main() {\n  return\n}" {
		t.Fatalf("merge = %q", got)
	}
}

func TestMergeOutOfOrderBlocksSortsTopToBottom(t *testing.T) {
	merger := NewParagraphMerger(MergeOptions{})
	got := merger.Merge([]bridge.OCRBlock{
		block("second", 0.10, 0.60, 0.30, 0.03),
		block("first", 0.10, 0.80, 0.30, 0.03),
	})
	if got != "first\nsecond" {
		t.Fatalf("merge = %q", got)
	}
}

func TestMergeHyphenatedLine(t *testing.T) {
	merger := NewParagraphMerger(MergeOptions{})
	got := merger.Merge([]bridge.OCRBlock{
		block("inter-", 0.10, 0.70, 0.20, 0.03),
		block("national", 0.10, 0.66, 0.20, 0.03),
	})
	if got != "international" {
		t.Fatalf("merge = %q, want %q", got, "international")
	}
}

func TestParseVisionJSON(t *testing.T) {
	raw := []byte(`{"blocks":[{"text":"hi","x":0.1,"y":0.2,"w":0.3,"h":0.04,"confidence":0.9}],"barcodes":["https://example.com"]}`)
	res, err := ParseVisionJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Blocks) != 1 || res.Blocks[0].Text != "hi" || len(res.Barcodes) != 1 {
		t.Fatalf("unexpected result: %#v", res)
	}
	if _, err := ParseVisionJSON([]byte("not-json")); err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

// BreakCheck: if the vertical gap guard is removed (sameParagraph always true),
// this test fails because the two paragraphs would be joined into one line.
func TestBreakCheckParagraphGapGuard(t *testing.T) {
	merger := NewParagraphMerger(MergeOptions{})
	blocks := []bridge.OCRBlock{
		block("Alpha", 0.10, 0.80, 0.20, 0.03),
		block("Beta", 0.10, 0.60, 0.20, 0.03),
	}
	got := merger.Merge(blocks)
	if got == "Alpha Beta" || got == "AlphaBeta" {
		t.Fatalf("gap guard failed: large gap was joined as %q", got)
	}
	if got != "Alpha\nBeta" {
		t.Fatalf("merge = %q, want paragraph break", got)
	}
}
