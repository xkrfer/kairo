package ocr

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/xkrfer/kairo/internal/bridge"
)

// Layout describes one selection. Positions never cross continuous OCR captures.
type Layout struct {
	Lines, Markdown, TSV string
}

// Analyze uses the original Vision observations, before paragraph joining.
func Analyze(blocks []bridge.OCRBlock, width, height int) Layout {
	rows, left := observationRows(blocks)
	if len(rows) == 0 || width <= 0 || height <= 0 {
		return Layout{}
	}
	var lines []string
	for _, row := range rows {
		var line strings.Builder
		indent := int(math.Round((row[0].X - left) * float64(width) / max(1, row[0].H*float64(height)*.55)))
		line.WriteString(strings.Repeat(" ", min(32, max(0, indent))))
		for i, b := range row {
			if i > 0 {
				line.WriteString("\t")
			}
			line.WriteString(b.Text)
		}
		lines = append(lines, line.String())
	}
	out := Layout{Lines: strings.Join(lines, "\n")}
	out.Markdown, out.TSV = table(rows, float64(height)/float64(width))
	return out
}

// CodeLines estimates a shared character advance from the longer ASCII runs.
// A short punctuation-only row (e.g. a closing brace) has a much smaller
// bounding box than its neighbors; using its height would inflate its indent.
func CodeLines(blocks []bridge.OCRBlock, width, height int) string {
	rows, left := observationRows(blocks)
	if len(rows) == 0 || width <= 0 || height <= 0 {
		return ""
	}
	var advances, heights []float64
	for _, row := range rows {
		for _, b := range row {
			heights = append(heights, b.H*float64(height))
			if len(b.Text) >= 5 && utf8.RuneCountInString(b.Text) == len(b.Text) {
				advances = append(advances, b.W*float64(width)/float64(len(b.Text)))
			}
		}
	}
	sort.Float64s(heights)
	advance := heights[len(heights)/2] * .6
	if len(advances) > 0 {
		sort.Float64s(advances)
		advance = advances[len(advances)/2]
	}
	var out strings.Builder
	for i, row := range rows {
		if i > 0 {
			out.WriteByte('\n')
		}
		x := left
		for j, b := range row {
			gap := int(math.Round((b.X - x) * float64(width) / max(1, advance)))
			if j > 0 && gap < 1 {
				gap = 1
			}
			out.WriteString(strings.Repeat(" ", min(80, max(0, gap))))
			out.WriteString(b.Text)
			x = b.X + b.W
		}
	}
	return out.String()
}

func observationRows(blocks []bridge.OCRBlock) ([][]bridge.OCRBlock, float64) {
	var cells []bridge.OCRBlock
	left := 1.0
	for _, b := range blocks {
		b.Text = strings.Join(strings.FieldsFunc(b.Text, func(r rune) bool { return r == '\t' || r == '\r' || r == '\n' }), " ")
		b.Text = strings.TrimSpace(b.Text)
		if b.Text == "" || b.W <= 0 || b.H <= 0 {
			continue
		}
		left = min(left, b.X)
		cells = append(cells, b)
	}
	center := func(b bridge.OCRBlock) float64 { return b.Y + b.H/2 }
	sort.Slice(cells, func(i, j int) bool { return center(cells[i]) > center(cells[j]) })
	var rows [][]bridge.OCRBlock
	for _, b := range cells {
		if n := len(rows); n > 0 {
			anchor := rows[n-1][0]
			if math.Abs(center(anchor)-center(b)) <= .5*min(anchor.H, b.H) {
				rows[n-1] = append(rows[n-1], b)
				continue
			}
		}
		rows = append(rows, []bridge.OCRBlock{b})
	}
	for _, row := range rows {
		sort.Slice(row, func(i, j int) bool { return row[i].X < row[j].X })
	}
	return rows, left
}

var logPrefix = regexp.MustCompile(`(?i)^\[?(?:(?:\d{4}[-/]\d\d[-/]\d\d[T ])?\d{1,2}:\d\d:\d\d|trace|debug|info|warn(?:ing)?|error|fatal)\b`)

// Require repeated column positions. Skip titles and footers, but keep holes
// inside the table. Ambiguous cells must not silently move to another column.
func table(rows [][]bridge.OCRBlock, aspect float64) (string, string) {
	for len(rows) > 0 && len(rows[0]) < 2 {
		rows = rows[1:]
	}
	for len(rows) > 0 && len(rows[len(rows)-1]) < 2 {
		rows = rows[:len(rows)-1]
	}
	if len(rows) < 2 {
		return "", ""
	}
	anchor := rows[0]
	for _, row := range rows {
		if len(row) > len(anchor) {
			anchor = row
		}
	}
	if len(anchor) > 64 {
		return "", ""
	}
	var md, tsv []string
	counts := make([]int, len(anchor))
	logRows, proseRows := 0, 0
	for _, row := range rows {
		if logPrefix.MatchString(row[0].Text) {
			logRows++
		}
		if len(anchor) == 2 && len(row) == 2 && row[0].W+row[1].W > .6 && utf8.RuneCountInString(row[0].Text+row[1].Text) > 30 {
			proseRows++
		}
		if logRows >= 2 || proseRows >= 2 {
			return "", ""
		}
		fields := make([]string, len(anchor))
		prev := -1
		for j, cell := range row {
			if j > 0 && row[j-1].X+row[j-1].W > cell.X {
				return "", ""
			}
			if len(anchor) == 2 && utf8.RuneCountInString(cell.Text) > 40 {
				return "", ""
			}
			best := -1
			for i, col := range anchor {
				d := min(math.Abs(cell.X-col.X), math.Abs((cell.X+cell.W)-(col.X+col.W)))
				if d <= min(.04, .8*aspect*max(cell.H, col.H)) {
					if best >= 0 {
						return "", ""
					}
					best = i
				}
			}
			if best <= prev {
				return "", ""
			}
			fields[best] = cell.Text
			counts[best]++
			prev = best
		}
		tsv = append(tsv, strings.Join(fields, "\t"))
		for j, v := range fields {
			fields[j] = strings.ReplaceAll(strings.ReplaceAll(v, `\`, `\\`), `|`, `\|`)
		}
		md = append(md, "| "+strings.Join(fields, " | ")+" |")
		if len(md) == 1 {
			md = append(md, "|"+strings.Repeat(" --- |", len(anchor)))
		}
	}
	for _, n := range counts {
		if n < 2 {
			return "", ""
		}
	}
	return strings.Join(md, "\n"), strings.Join(tsv, "\n")
}
