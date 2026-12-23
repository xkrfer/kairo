package intel

import (
	"strings"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	mmd "github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/code"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/markdown"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/layout"
)

const resultFontSize = 13.5

// Split only at recent frame boundaries, never into a view per character of
// the full answer. RichText shapes runs together, preserving word wrapping.
func (o *streamOutput) runs(text string, offset int, size float32, style s.Attr) {
	var ink *ui.Signal[blurInk]
	paint := func(part string) {
		if part == "" {
			return
		}
		el := ui.Text(part).Style(style)
		if current := ink; current != nil {
			el.Style(s.Opacity(func() float32 { return current.Get().alpha })).
				Blur(func() float64 { return float64(current.Get().blur * size) })
		}
	}
	for _, m := range o.marks {
		if m.start >= offset+len(text) {
			break
		}
		if i := m.start - offset; i > 0 && utf8.RuneStart(text[i]) {
			paint(text[:i])
			text, offset = text[i:], m.start
		}
		ink = m.ink
	}
	paint(text)
}

func (o *streamOutput) plain(tk *theme.Tokens, lineHeight float32) {
	style := s.Of(s.FontSize(resultFontSize), s.LineHeight(lineHeight), s.TextColor(tk.Text))
	ui.Show(o.busy, func() {
		ui.RichText(func() {
			ui.Dynamic(func() { o.runs(o.text.Get(), 0, resultFontSize, s.Attr{}) })
		}).Selectable().Style(style).Busy(o.busy)
	}, func() {
		ui.Text(o.text).Selectable().Style(style)
	})
}

// Lobe's Chat wrapper doesn't expose a run hook. Use its underlying MyGo
// streaming parser with the same Chat metrics until all runs have settled.
func (o *streamOutput) markdown(tk *theme.Tokens, onLink func(string)) {
	ui.Show(o.busy, func() {
		th := chatTheme(tk)
		options := &mmd.Options{
			Theme: th, Reveal: &mmd.Reveal{Unit: mmd.AtOnce},
			Block: func(d *parser.Document, i int) bool {
				b := d.Block(i)
				if len(o.marks) == 0 || b.End <= o.marks[0].start {
					return false
				}
				switch b.Kind {
				case parser.Heading, parser.Paragraph:
					return o.paragraph(d, i, th, onLink)
				case parser.CodeBlock:
					o.codeBlock(d, i, tk)
					return true
				}
				return false
			},
			CodeBlock: func(b *mmd.CodeBlockView) {
				ui.DynamicOn(b.Code, func(text string) {
					code.Highlighter(text, code.HighlighterProps{Language: b.Language, FullFeatured: true, FontSize: resultFontSize * 0.85})
				})
			},
		}
		if onLink != nil {
			options.OnLink = func(url string) bool {
				onLink(url)
				return true
			}
		}
		ui.Column().Style(s.AlignSelf(s.Stretch)).Busy(o.busy).Children(func() {
			mmd.Stream(o.text, func() bool { return !o.end.IsZero() && len(o.text.Get()) == o.raw.Len() }, options)
		})
	}, func() {
		markdown.Markdown(o.text, markdown.MarkdownProps{
			Variant: markdown.Chat, FontSize: resultFontSize, LineHeight: 1.55,
			FullFeaturedCodeBlock: true, OnLink: onLink,
		})
	})
}

func chatTheme(tk *theme.Tokens) *mmd.Theme {
	th := &mmd.Theme{
		FontSize: resultFontSize, LineHeight: 1.55, Text: tk.Text, Muted: tk.TextSecondary,
		Link: tk.InfoText, Strong: tk.Text, StrongWeight: 600, Code: tk.Text, CodeBackground: tk.FillSecondary,
		BlockSpacing: 0.5, ItemSpacing: 0.33, QuoteBar: tk.Border, QuoteBarWidth: 4, QuoteText: tk.TextSecondary,
		Alerts: [5]s.Color{tk.Info, tk.Success, tk.Purple, tk.Warning, tk.Error}, Rule: tk.Border,
		TableBorder: tk.BorderSecondary, TableHeader: tk.FillQuaternary, TableCellPadding: [2]float32{1, 0.75}, Checkbox: tk.Primary,
	}
	for i, size := range [...]float32{1.375, 1.25, 1.125, 1.0625, 1, 1} {
		th.Headings[i] = mmd.HeadingStyle{Size: size, Weight: 700, Color: tk.Text, Top: 1, Bottom: 1}
	}
	return th
}

func (o *streamOutput) paragraph(d *parser.Document, i int, th *mmd.Theme, onLink func(string)) bool {
	ins := d.Inlines(i)
	for _, in := range ins {
		switch in.Kind {
		case parser.Image, parser.Math, parser.HTML, parser.FootnoteRef:
			return false // Let MyGo keep its special objects and their interactions.
		}
	}
	size := th.FontSize
	b := d.Block(i)
	if b.Kind == parser.Heading {
		size *= th.Headings[b.Level-1].Size
	}
	var render func(int, int, s.Attr)
	render = func(start, end int, style s.Attr) {
		for k := start; k < end; k = ins[k].Next {
			in := ins[k]
			switch in.Kind {
			case parser.Emphasis:
				render(k+1, in.Next, s.Of(style, s.Italic(true)))
			case parser.Strong:
				render(k+1, in.Next, s.Of(style, s.FontWeight(th.StrongWeight)))
			case parser.Strikethrough:
				render(k+1, in.Next, s.Of(style, s.Strikethrough(true)))
			case parser.Link:
				link := ui.RichText(func() { render(k+1, in.Next, s.Of(style, s.TextColor(th.Link))) })
				if !in.Pending && onLink != nil {
					link.OnClick(func() { onLink(in.Dest) })
				}
			case parser.Code:
				codeSize := size * 0.875
				pos := in.Start + max(0, strings.Index(d.Source()[in.Start:in.End], in.Text))
				ui.RichText(func() {
					o.runs(in.Text, pos, codeSize, s.Of(style, s.Font("monospace"), s.FontSize(codeSize),
						s.TextColor(th.Code), s.Background(th.CodeBackground), s.Radius(max(3, codeSize/4))))
				}).Style(codeMargins(ins, k, codeSize))
			case parser.SoftBreak:
				ui.Text(" ")
			case parser.LineBreak:
				ui.Text("\n")
			default:
				o.runs(in.Text, in.Start, size, style)
			}
		}
	}
	el := ui.RichText(func() { render(0, len(ins), s.Attr{}) })
	if b.Kind == parser.Heading {
		el.Style(s.FontSize(size), s.FontWeight(700), s.TextColor(th.Text)).Role(ui.RoleHeading).Level(b.Level)
	}
	return true
}

func codeMargins(ins []parser.Inline, i int, size float32) s.Attr {
	room := func(r rune, n int) float32 {
		if n == 0 || unicode.IsSpace(r) {
			return 0
		}
		if unicode.IsPunct(r) {
			return size * 0.22
		}
		return size*0.22 + resultFontSize*0.125
	}
	var before, after float32
	if i > 0 {
		before = room(utf8.DecodeLastRuneInString(ins[i-1].Text))
	}
	if i+1 < len(ins) {
		after = room(utf8.DecodeRuneInString(ins[i+1].Text))
	}
	return s.Of(s.MarginStart(before), s.MarginEnd(after))
}

// Keep the full-featured code surface and Lobe syntax colors. Token offsets
// refer to the code, so map each line back to its source before applying age.
func (o *streamOutput) codeBlock(d *parser.Document, i int, tk *theme.Tokens) {
	b := d.Block(i)
	lang := b.Language()
	src := strings.TrimRight(strings.TrimLeft(d.Lines(i), "\r\n"), " \t\r\n")
	if src == "" && d.Streaming() {
		return
	}
	const size = resultFontSize * 0.85
	open := ui.NewSignal(true)
	ui.Column().Style(s.AlignSelf(s.Stretch), s.Radius(tk.BorderRadius), s.Overflow(s.Clip), s.Background(tk.FillQuaternary)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Padding(4), s.AlignSelf(s.Stretch)).Children(func() {
			ui.Text(code.LanguageName(lang)).Style(s.FontSize(13), s.SingleLine(true), s.TextColor(tk.Text), s.Grow(1), s.Padding(0, 8))
			action.CopyButton(src, action.CopyButtonProps{Size: theme.Small})
			ui.DynamicOn(open.Get, func(expanded bool) {
				icon := lucide.ChevronRight()
				if expanded {
					icon = lucide.ChevronDown()
				}
				action.ActionIcon(icon, action.ActionIconProps{Size: theme.Small}).OnClick(func() { open.Set(!expanded) })
			})
		})
		ui.Show(open, func() {
			layout.Configure(ui.ScrollView().Direction(ui.LeftToRight).Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.AlignSelf(s.Stretch),
				s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.FillQuaternary), s.Font("monospace"), s.FontSize(size), s.LineHeight(1.8), s.TabSize(4)), tk).Children(func() {
				ui.Column().Style(s.Padding(16), s.NoShrink(true)).Children(func() {
					o.codeRuns(d, i, code.Spans(code.Theme(tk), lang, src), size)
				})
			})
		})
	})
}

func (o *streamOutput) codeRuns(d *parser.Document, block int, spans []ui.Span, size float32) {
	line, offset := 0, 0
	for line < d.LineCount(block) {
		text, pos := d.Line(block, line)
		offset = pos
		if text != "" {
			break
		}
		line++
	}
	ui.RichText(func() {
		// Lobe emits one separate newline span between lines. Keep all
		// settled tokens in a single run, even in a long code block.
		prefix := true
		for i, span := range spans {
			if prefix && len(o.marks) > 0 && offset+len(span.Text) > o.marks[0].start {
				ui.Spans(spans[:i])
				prefix = false
			}
			if !prefix {
				o.runs(span.Text, offset, size, span.Style)
			}
			offset += len(span.Text)
			if span.Text == "\n" && line+1 < d.LineCount(block) {
				line++
				_, offset = d.Line(block, line)
			}
		}
		if prefix {
			ui.Spans(spans)
		}
	}).Style(s.NoWrap(true))
}
