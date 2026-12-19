package subtitle

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/xkrfer/kairo/internal/intel/asr"
)

type Event = asr.Event
type Transform func(context.Context, string) (string, error)
type Refine func(ctx context.Context, original, translation, following string) (string, error)

// Line replaces one row in the transcript. An empty Original retracts a draft.
type Line struct {
	Order             int    `json:"order"`
	Original          string `json:"original"`
	Translation       string `json:"translation"`
	PolishFailed      bool   `json:"polishFailed"`
	TranslationFailed bool   `json:"translationFailed"`
	Pending           bool   `json:"pending"`
}

type Processors struct {
	Polish, Translate                   Transform
	Refine                              Refine
	PolishRevision, TranslationRevision uint64
}

type cue struct {
	line, displayed                     Line
	raw, translatedFrom                 string
	final, previewed, polished, refined bool
	flushAt, previewAt, lastChange      time.Time
	candidate                           string
	job                                 *request
}

type stage int

const (
	preview stage = iota
	polish
	translate
	refine
)

type request struct {
	row    *cue
	stage  stage
	input  string
	cancel context.CancelFunc
}

type response struct {
	request *request
	text    string
}

// A single owner orders ASR events and applies results. Tasks only receive
// immutable text. A slow or cancelled request cannot write to a newer row.
type transcript struct {
	ctx     context.Context
	p       Processors
	show    func(Line)
	ids     map[string]*cue
	rows    []*cue
	drafts  []*cue
	queue   []*cue
	running map[*request]bool
	results chan response
	slots   chan struct{}
}

func (t *transcript) publish(c *cue) {
	if c.line == c.displayed || c.line.Original == "" && c.displayed.Original == "" {
		return
	}
	c.displayed = c.line
	t.show(c.line)
}

func (t *transcript) cancel(c *cue) {
	if c.job != nil {
		c.job.cancel()
		delete(t.running, c.job)
		c.job = nil
	}
}

func (t *transcript) launch(c *cue, step stage, fn Transform) {
	limit := 4 * time.Second
	if step == polish {
		limit = time.Second
	}
	if step == preview || step == refine {
		limit = 2 * time.Second
	}
	ctx, cancel := context.WithTimeout(t.ctx, limit)
	r := &request{row: c, stage: step, input: c.line.Original, cancel: cancel}
	c.job = r
	t.running[r] = true
	// Some system translators cannot interrupt a native call. Bound those
	// independently of timeouts, even when a user changes providers repeatedly.
	go func() {
		out := make(chan string, 1)
		select {
		case t.slots <- struct{}{}:
			go func() {
				defer func() { <-t.slots }()
				if ctx.Err() != nil {
					return
				}
				text, err := fn(ctx, r.input)
				if err != nil {
					text = ""
				}
				out <- strings.TrimSpace(text)
			}()
		case <-ctx.Done():
		}
		var text string
		select {
		case text = <-out:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			text = ""
		}
		select {
		case t.results <- response{r, text}:
		case <-t.ctx.Done():
		}
	}()
}

func (t *transcript) advance(c *cue) {
	if t.p.Polish != nil && !c.polished {
		t.launch(c, polish, t.p.Polish)
		return
	}
	if t.p.Translate != nil && c.translatedFrom != c.line.Original {
		t.launch(c, translate, t.p.Translate)
		return
	}
	c.line.Pending = false
	t.publish(c)
}

func (t *transcript) complete(result response) {
	r := result.request
	c := r.row
	if c.job != r {
		return
	}
	t.cancel(c)
	switch r.stage {
	case polish:
		c.polished = true
		c.line.PolishFailed = result.text == ""
		if result.text != "" {
			c.line.Original = result.text
		}
		c.line.Pending = t.p.Translate != nil && c.translatedFrom != c.line.Original
	case preview, translate:
		if result.text != "" && (r.stage != preview || strings.HasPrefix(c.raw, r.input)) {
			c.translatedFrom = r.input
			c.line.Translation = result.text
		}
		if r.stage == translate {
			c.line.TranslationFailed = result.text == ""
			c.line.Pending = false
		}
	case refine:
		if result.text != "" && c.line.Order == len(t.rows)-1 {
			c.line.Translation = result.text
		}
	}
	t.publish(c)
	if r.stage == polish || r.stage == preview && c.final {
		t.advance(c)
	}
}

// A final always has priority over speculative work. Keep every final in
// order, including late arrivals for a turn announced by Realtime earlier.
func (t *transcript) schedule() {
	for len(t.queue) > 0 && len(t.running) < 3 {
		c := t.queue[0]
		t.queue = t.queue[1:]
		t.advance(c)
	}
	if len(t.running) >= 2 || len(t.rows) < 2 || t.p.Refine == nil || t.p.Translate == nil {
		return
	}
	n := len(t.rows)
	prev, next := t.rows[n-2], t.rows[n-1]
	if prev.refined || !prev.final || (!next.final && !next.previewed) || prev.job != nil || prev.line.Pending || prev.line.TranslationFailed || prev.line.Translation == "" || next.raw == "" {
		return
	}
	prev.refined = true
	// A hard ASR boundary can split a sentence. Only send the adjacent
	// fragment when the previous utterance appears unfinished.
	last, _ := utf8.DecodeLastRuneInString(prev.line.Original)
	if strings.ContainsRune(".?!。？！…", last) || prev.line.Original == prev.line.Translation {
		return
	}
	fn, old, following := t.p.Refine, prev.line.Translation, next.raw
	if !next.final {
		following = next.candidate
	}
	t.launch(prev, refine, func(ctx context.Context, text string) (string, error) { return fn(ctx, text, old, following) })
}

func meaningful(text string) bool {
	if len(strings.Fields(text)) >= 3 {
		return true
	}
	count := 0
	for _, r := range text {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) {
			count++
		}
	}
	return count >= 5
}

func (t *transcript) accept(e Event) {
	c := t.ids[e.ID]
	if c == nil {
		if len(t.rows) >= 2 {
			old := t.rows[len(t.rows)-2]
			if old.job != nil && old.job.stage == refine {
				t.cancel(old)
			}
		}
		c = &cue{line: Line{Order: len(t.rows) + 1}}
		t.rows = append(t.rows, c)
		t.ids[e.ID] = c
	}
	if c.final {
		return
	}
	text := strings.TrimSpace(e.Text)
	if !e.Final {
		if text == "" || text == c.raw {
			return
		}
		if c.raw == "" {
			t.drafts = append(t.drafts, c)
		}
		c.raw = text
		now := time.Now()
		c.lastChange = now
		if c.flushAt.IsZero() {
			c.flushAt = now.Add(350 * time.Millisecond)
		}
		// Growth after the candidate does not reset its stability timer.
		if !c.previewed && (c.candidate == "" || !strings.HasPrefix(text, c.candidate)) {
			c.candidate = ""
			c.previewAt = time.Time{}
			if meaningful(text) {
				c.candidate = text
				c.previewAt = now.Add(600 * time.Millisecond)
			}
		}
		return
	}
	t.drafts = slices.DeleteFunc(t.drafts, func(draft *cue) bool { return draft == c })
	c.raw, c.final = text, true
	c.line.Original = text
	if text == "" {
		t.cancel(c)
		c.line = Line{Order: c.line.Order}
		t.publish(c)
		return
	}
	c.line.Pending = t.p.Translate != nil && c.translatedFrom != text
	t.publish(c)
	if c.job != nil && c.job.input == text {
		return
	}
	t.cancel(c)
	t.queue = append(t.queue, c)
}

func (t *transcript) flush(now time.Time) {
	for _, c := range t.drafts {
		ready := !c.previewAt.IsZero() && !now.Before(c.previewAt)
		if !ready && (c.flushAt.IsZero() || now.Before(c.flushAt)) {
			continue
		}
		// Coalesce single-word deltas during continuous speech. If the speaker
		// pauses, reveal even a single word. Defer edits far behind the tail
		// until the recognizer commits its final transcript.
		if !ready && now.Sub(c.lastChange) < 350*time.Millisecond && strings.HasPrefix(c.raw, c.line.Original) {
			delta := strings.TrimPrefix(c.raw, c.line.Original)
			if len(strings.Fields(delta)) < 2 && !meaningful(delta) {
				continue
			}
		}
		if !stablePrefix(c.line.Original, c.raw) {
			continue
		}
		c.flushAt = time.Time{}
		c.line.Original = c.raw
		c.line.Pending = t.p.Translate != nil
		t.publish(c)
		if ready {
			c.previewed = true
			c.previewAt = time.Time{}
			if t.p.Translate != nil && len(t.running) < 2 && len(t.queue) == 0 {
				t.launch(c, preview, t.p.Translate)
			}
		}
	}
}

func stablePrefix(shown, draft string) bool {
	if strings.HasPrefix(draft, shown) {
		return true
	}
	words := strings.Fields(shown)
	if len(words) > 3 {
		return strings.HasPrefix(draft, strings.Join(words[:len(words)-3], " "))
	}
	if len(words) == 1 && utf8.RuneCountInString(shown) > 8 {
		runes := []rune(shown)
		return strings.HasPrefix(draft, string(runes[:len(runes)-8]))
	}
	return true
}

func (t *transcript) change(p Processors) {
	old := t.p
	t.p = p
	editChanged := old.PolishRevision != p.PolishRevision || (old.Polish == nil) != (p.Polish == nil)
	// Never replay session history to a newly selected service.
	for r := range t.running {
		if r.stage == polish && !editChanged && r.row.line.Order == len(t.rows) {
			continue
		}
		t.cancel(r.row)
		r.row.line.Pending = false
		t.publish(r.row)
	}
	for _, c := range t.queue {
		c.line.Pending = false
		t.publish(c)
	}
	t.queue = nil
	if len(t.rows) == 0 {
		return
	}
	for _, row := range t.rows[max(0, len(t.rows)-2):] {
		row.refined = true
	}
	c := t.rows[len(t.rows)-1]
	if c.raw == "" {
		return
	}
	if editChanged {
		c.polished = false
		c.line.PolishFailed = false
		if c.final {
			c.line.Original = c.raw
		}
	}
	if old.TranslationRevision != p.TranslationRevision || (old.Translate == nil) != (p.Translate == nil) {
		c.translatedFrom = ""
		c.line.TranslationFailed = false
	}
	c.line.Pending = p.Translate != nil && c.line.Translation == ""
	if c.line.Original != "" {
		t.publish(c)
	}
	if c.final && c.job == nil {
		t.queue = append(t.queue, c)
	}
}

// Run emits incremental row replacements. Closing events drains final work;
// cancelling the session immediately invalidates every outstanding request.
func Run(ctx context.Context, events <-chan Event, changes <-chan Processors, retries <-chan int, initial Processors, show func(Line)) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	t := transcript{
		ctx: ctx, p: initial, show: show, ids: make(map[string]*cue),
		running: make(map[*request]bool), results: make(chan response), slots: make(chan struct{}, 4),
	}
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for ctx.Err() == nil {
		t.schedule()
		if events == nil && len(t.running) == 0 && len(t.queue) == 0 {
			return
		}
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			t.flush(now)
		case e, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			t.accept(e)
		case p, ok := <-changes:
			if !ok {
				changes = nil
				continue
			}
			t.change(p)
		case result := <-t.results:
			t.complete(result)
		case order, ok := <-retries:
			if !ok {
				retries = nil
				continue
			}
			if order <= 0 || order > len(t.rows) || t.p.Translate == nil {
				continue
			}
			c := t.rows[order-1]
			if c.job == nil && c.final && c.line.TranslationFailed {
				c.line.TranslationFailed = false
				c.line.Pending = true
				c.polished = true
				t.publish(c)
				t.queue = append(t.queue, c)
			}
		}
	}
}
