package ocr

import (
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
	"unicode"

	"github.com/xkrfer/kairo/internal/bridge"
)

// ParseVisionJSON decodes the JSON produced by libkairo_macos.dylib.
func ParseVisionJSON(data []byte) (bridge.OCRResult, error) {
	var result bridge.OCRResult
	if err := json.Unmarshal(data, &result); err != nil {
		return bridge.OCRResult{}, errors.New("ocr: invalid vision JSON")
	}
	return result, nil
}

// MergeOptions tunes ParagraphMerger. Zero values use the defaults.
type MergeOptions struct {
	// GapRatio compares the vertical gap between lines to the average line
	// height. A ratio above 0 and at most this value continues the paragraph.
	GapRatio float64
	// IndentRatio compares the left-edge X change between lines to the
	// average line height. Larger changes start a new line/paragraph.
	IndentRatio float64
	// IndentSpaces is the number of spaces per estimated indentation unit.
	IndentSpaces int
}

func (o MergeOptions) withDefaults() MergeOptions {
	if o.GapRatio <= 0 {
		o.GapRatio = 0.75
	}
	if o.IndentRatio <= 0 {
		o.IndentRatio = 0.9
	}
	if o.IndentSpaces <= 0 {
		o.IndentSpaces = 2
	}
	return o
}

// ParagraphMerger joins OCR lines belonging to the same paragraph and keeps
// real line breaks for large vertical gaps or indentation (code blocks).
type ParagraphMerger struct {
	opts MergeOptions
}

// NewParagraphMerger creates a merger with default thresholds when opts is zero.
func NewParagraphMerger(opts MergeOptions) *ParagraphMerger {
	return &ParagraphMerger{opts: opts.withDefaults()}
}

type positionedBlock struct {
	block  bridge.OCRBlock
	top    float64
	bottom float64
}

// Merge converts Vision normalized bottom-left blocks into readable text.
func (m *ParagraphMerger) Merge(blocks []bridge.OCRBlock) string {
	if m == nil {
		m = NewParagraphMerger(MergeOptions{})
	}
	opts := m.opts.withDefaults()

	lines := make([]positionedBlock, 0, len(blocks))
	for _, b := range blocks {
		text := strings.TrimSpace(b.Text)
		if text == "" {
			continue
		}
		b.Text = text
		// Vision's origin is bottom-left; flip to a top-down ordering.
		top := 1 - (b.Y + b.H)
		bottom := 1 - b.Y
		lines = append(lines, positionedBlock{block: b, top: top, bottom: bottom})
	}
	if len(lines) == 0 {
		return ""
	}
	sort.SliceStable(lines, func(i, j int) bool {
		if math.Abs(lines[i].top-lines[j].top) > 0.005 {
			return lines[i].top < lines[j].top
		}
		return lines[i].block.X < lines[j].block.X
	})

	baseX := lines[0].block.X
	for _, ln := range lines[1:] {
		if ln.block.X < baseX {
			baseX = ln.block.X
		}
	}

	var out strings.Builder
	prev := lines[0]
	out.WriteString(indentPrefix(prev.block.X, baseX, prev.block.H, opts))
	out.WriteString(prev.block.Text)

	for i := 1; i < len(lines); i++ {
		cur := lines[i]
		if sameParagraph(prev, cur, opts) {
			writeJoined(&out, prev.block.Text, cur.block.Text)
		} else {
			out.WriteByte('\n')
			out.WriteString(indentPrefix(cur.block.X, baseX, cur.block.H, opts))
			out.WriteString(cur.block.Text)
		}
		prev = cur
	}
	return out.String()
}

func sameParagraph(prev, cur positionedBlock, opts MergeOptions) bool {
	refH := (prev.block.H + cur.block.H) / 2
	if refH <= 0 {
		refH = 0.02
	}
	gap := cur.top - prev.bottom
	if gap > opts.GapRatio*refH {
		return false
	}
	if math.Abs(cur.block.X-prev.block.X) > opts.IndentRatio*refH {
		return false
	}
	return true
}

func indentPrefix(x, baseX, lineHeight float64, opts MergeOptions) string {
	if lineHeight <= 0 {
		lineHeight = 0.02
	}
	dx := x - baseX
	if dx <= lineHeight*0.3 {
		return ""
	}
	units := int(math.Round(dx / (lineHeight * 0.8)))
	if units < 1 {
		units = 1
	}
	if units > 8 {
		units = 8
	}
	return strings.Repeat(" ", units*opts.IndentSpaces)
}

func writeJoined(out *strings.Builder, prevText, curText string) {
	if prevText == "" {
		out.WriteString(curText)
		return
	}
	last, _ := lastRune(prevText)
	first, _ := firstRune(curText)
	if last == '-' && isLatinLetterOrDigit(first) {
		// Re-join a soft hyphenated word without a space.
		s := out.String()
		if strings.HasSuffix(s, "-") {
			out.Reset()
			out.WriteString(strings.TrimSuffix(s, "-"))
		}
		out.WriteString(curText)
		return
	}
	if isCJK(last) || isCJK(first) {
		out.WriteString(curText)
		return
	}
	if last == ' ' || first == ' ' {
		out.WriteString(curText)
		return
	}
	out.WriteByte(' ')
	out.WriteString(curText)
}

func lastRune(s string) (rune, bool) {
	runes := []rune(s)
	if len(runes) == 0 {
		return 0, false
	}
	return runes[len(runes)-1], true
}

func firstRune(s string) (rune, bool) {
	for _, r := range s {
		return r, true
	}
	return 0, false
}

func isLatinLetterOrDigit(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

func isCJK(r rune) bool {
	if r == 0 {
		return false
	}
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) ||
		(r >= 0x3000 && r <= 0x30FF) || (r >= 0xFF00 && r <= 0xFFEF)
}
