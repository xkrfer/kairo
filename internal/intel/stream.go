package intel

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

const (
	streamSpeed = 110.0 // characters per second
	streamLag   = 400 * time.Millisecond
	streamDrain = 300 * time.Millisecond
	blurFade    = 400 * time.Millisecond
	blurClear   = blurFade * 3 / 5
	blurEm      = 0.09
)

var blurEase = ui.CubicBezier(0, 0, 0.2, 1)

type streamUnit uint8

const (
	byLetter streamUnit = iota
	byWord
	byPhrase
)

func outputUnit(action string, translation, ocr bool) streamUnit {
	switch {
	case ocr || action == string(ActionCode):
		return byLetter
	case translation || action == string(ActionSummarize) || action == string(ActionPolish):
		return byPhrase
	default:
		return byWord
	}
}

func cjk(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana)
}

// A zero end means that the next whole word or phrase hasn't arrived yet.
func unitEnd(text string, unit streamUnit, final bool) int {
	const stops = ",.;:!?，。；：！？、…．"
	for i, r := range text {
		if unit == byLetter || (unit == byWord && cjk(r)) {
			if i > 0 {
				return i
			}
			_, end := utf8.DecodeRuneInString(text)
			join := false
			for _, next := range text[end:] {
				modifier := next >= 0x1f3fb && next <= 0x1f3ff
				punctuation := unit == byWord && (strings.ContainsRune(stops, next) || unicode.In(next, unicode.Pe, unicode.Pf))
				if !join && next != '\u200d' && !unicode.IsMark(next) && !modifier && !punctuation {
					break
				}
				join = next == '\u200d'
				_, width := utf8.DecodeRuneInString(text[end:])
				end += width
			}
			return end
		}
		if r == '\n' || (unit == byWord && (unicode.IsSpace(r) || i == 0 && strings.ContainsRune(stops, r))) || (unit == byPhrase && strings.ContainsRune(stops, r)) {
			return i + utf8.RuneLen(r)
		}
	}
	if final {
		return len(text)
	}
	return 0
}

// Units first shown in the same frame share a clock. Source byte offsets stay
// stable even when Markdown reparses a paragraph or a card is remounted.
type birth struct {
	start int
	at    time.Time
	ink   *ui.Signal[blurInk]
}

type blurInk struct{ alpha, blur float32 }

func inkAt(age time.Duration) blurInk {
	if age >= blurFade {
		return blurInk{alpha: 1}
	}
	ink := blurInk{alpha: blurEase(float32(age) / float32(blurFade))}
	if age < blurClear {
		ink.blur = blurEm * (1 - blurEase(float32(age)/float32(blurClear)))
	}
	return ink
}

type codeRange struct{ start, end int }

type streamOutput struct {
	text      *ui.Signal[string]
	busy      *ui.Signal[bool]
	raw       strings.Builder
	unit      streamUnit
	doc       *parser.Document
	code      []codeRange
	holdFence bool

	backlog      int
	rate, credit float64
	end          time.Time
	marks        []birth
}

func newStreamOutput(text *ui.Signal[string]) *streamOutput {
	return &streamOutput{text: text, busy: ui.NewSignal(false)}
}

func (o *streamOutput) reset(text string) {
	*o = streamOutput{text: o.text, busy: o.busy, rate: streamSpeed}
	o.text.Set(text)
	o.busy.Set(false)
}

// Copy and speech use the actual answer, even while the screen catches up.
func (o *streamOutput) value() string {
	if o.busy.Peek() {
		return o.raw.String()
	}
	return o.text.Peek()
}

func (o *streamOutput) append(delta string, unit streamUnit, markdown bool) {
	if !o.busy.Peek() {
		o.raw.WriteString(o.text.Peek())
		o.busy.Set(true)
		o.unit, o.rate = unit, streamSpeed
		if markdown {
			o.doc = parser.New(parser.Default)
			o.doc.SetStreaming(true)
		}
	}
	o.raw.WriteString(delta)
	o.backlog += utf8.RuneCountInString(delta)
	if o.doc != nil {
		o.updateCodeRanges()
	}
}

// Inspect only the still-buffered tail. Let the same parser that draws the
// answer identify code, including unfinished spans and fences inside lists.
func (o *streamOutput) updateCodeRanges() {
	d := o.doc
	d.Append(o.raw.String()[len(d.Source()):])
	shown := len(o.text.Peek())
	o.code = o.code[:0]
	o.holdFence = false
	i := d.Len()
	for i > 1 && d.Block(i-1).End > shown {
		i--
	}
	for ; i < d.Len(); i++ {
		b := d.Block(i)
		switch b.Kind {
		case parser.CodeBlock:
			if b.Open && b.Fenced && (d.LineCount(i) == 0 || d.LineCount(i) == 1 && !strings.HasSuffix(d.Source(), "\n")) {
				o.holdFence = true
			}
			o.code = append(o.code, codeRange{b.Start, b.End})
		case parser.TableCell:
			o.code = append(o.code, codeRange{b.Start, b.End})
		case parser.Paragraph, parser.Heading:
			for _, in := range d.Inlines(i) {
				if in.Kind == parser.Code && in.End > shown {
					o.code = append(o.code, codeRange{in.Start, in.End})
				}
			}
		}
	}
}

func (o *streamOutput) next(src string, at int) int {
	for len(o.code) > 0 && o.code[0].end <= at {
		o.code = o.code[1:]
	}
	if len(o.code) > 0 {
		c := o.code[0]
		if at < c.start {
			return unitEnd(src[at:c.start], o.unit, true)
		}
		if o.holdFence && len(o.code) == 1 && o.end.IsZero() {
			return 0
		}
		return unitEnd(src[at:], byLetter, true)
	}
	return unitEnd(src[at:], o.unit, !o.end.IsZero())
}

// advance publishes at most one prefix per frame. It sleeps through network
// stalls and unfinished phrases, waking on input or the end of the request.
func (o *streamOutput) advance(f ui.Frame, reduced bool) bool {
	if !o.busy.Peek() {
		return false
	}
	for _, m := range o.marks {
		age := f.Now.Sub(m.at)
		if reduced {
			age = blurFade
		}
		m.ink.Set(inkAt(age))
	}
	for len(o.marks) > 0 && (reduced || f.Now.Sub(o.marks[0].at) >= blurFade) {
		o.marks = o.marks[1:]
	}
	src := o.raw.String()
	start := len(o.text.Peek())
	at := start
	dt := min(f.Delta.Seconds(), 0.05)
	target := max(0.4*streamSpeed, float64(o.backlog)/streamLag.Seconds())
	o.rate += (target - o.rate) * min(1, dt*5)
	budget := o.rate * dt
	if !o.end.IsZero() {
		left := o.end.Sub(f.Now).Seconds()
		if left <= 0 {
			budget = float64(o.backlog)
		} else {
			budget = max(budget, float64(o.backlog)*dt/(left+dt))
		}
	}
	o.credit += budget
	ready := false
	for at < len(src) {
		n := o.next(src, at)
		if n == 0 {
			break
		}
		if !reduced && o.credit < 1 && (o.end.IsZero() || f.Now.Before(o.end)) {
			ready = true
			break
		}
		count := utf8.RuneCountInString(src[at : at+n])
		o.credit -= float64(count)
		o.backlog -= count
		at += n
	}
	if at > start {
		if !reduced {
			o.marks = append(o.marks, birth{start, f.Now, ui.NewSignal(inkAt(0))})
		}
		o.text.Set(src[:at])
	}
	if !ready {
		o.credit = min(0, o.credit)
		if len(o.marks) == 0 {
			o.credit = 0 // don't carry a long phrase's debt across a stall
		}
	}
	return ready || len(o.marks) > 0
}

// Feed all engines through one frame clock. Only the first chunk after the
// last collection needs to post a wakeup to the window's main thread.
func (p *ResultPanel) enqueue(gen uint64, id, delta string) {
	if p == nil || delta == "" {
		return
	}
	p.mu.Lock()
	if gen != p.gen || p.cancel == nil {
		p.mu.Unlock()
		return
	}
	wake := p.pending == nil
	if wake {
		p.pending = make(map[string]*strings.Builder)
	}
	if p.pending[id] == nil {
		p.pending[id] = new(strings.Builder)
	}
	p.pending[id].WriteString(delta)
	p.mu.Unlock()
	if wake {
		p.win.Update(func() {
			if p.frameGen == gen && p.frames != nil {
				p.frames.Start()
			}
		})
	}
}

func (p *ResultPanel) resetOutput(gen uint64, initial string) bool {
	p.mu.Lock()
	current := gen == p.gen
	p.mu.Unlock()
	if !current {
		return false
	}
	p.frameGen = gen
	p.output.reset(initial)
	return true
}

func (p *ResultPanel) collect(gen uint64) bool {
	p.mu.Lock()
	if gen != p.gen || gen != p.frameGen {
		p.mu.Unlock()
		return false
	}
	batch := p.pending
	p.pending = nil
	p.mu.Unlock()
	if batch == nil {
		return true
	}
	if p.multiMode.Peek() {
		for _, card := range p.engineCards.Peek() {
			if b := batch[card.ID]; b != nil {
				card.output.append(b.String(), byPhrase, false)
			}
		}
	} else if b := batch[""]; b != nil {
		unit := outputUnit(p.activeActionID.Peek(), p.showTranslation.Peek(), p.ocrMode.Peek())
		p.output.append(b.String(), unit, p.markdownMode.Peek())
	}
	return true
}

func (p *ResultPanel) endOutput(o *streamOutput) {
	if o.busy.Peek() && o.end.IsZero() {
		o.credit = max(0, o.credit)
		now := time.Now()
		if p.frames != nil {
			now = ui.Current().Now()
			p.frames.Start()
		}
		o.end = now.Add(streamDrain)
	}
}

func (p *ResultPanel) advanceOutputs(f ui.Frame) bool {
	if !p.collect(p.frameGen) {
		return false
	}
	c := ui.Current()
	reduced := c.Preferences().ReduceMotion
	advance := func(o *streamOutput) bool {
		if o.advance(f, reduced) {
			return true
		}
		if o.busy.Peek() && !o.end.IsZero() {
			answer := o.value()
			if p.ocrMode.Peek() && p.actionText.Peek() != "" {
				answer = p.actionText.Peek() // OCR's final, whitespace-trimmed result
			}
			o.reset(answer)
			c.Announce(answer)
		}
		return false
	}
	active := advance(p.output)
	for _, card := range p.engineCards.Peek() {
		active = advance(card.output) || active
	}
	return active
}
