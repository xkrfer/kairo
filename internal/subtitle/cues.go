package subtitle

import (
	"context"
	"strings"
	"time"

	"github.com/xkrfer/kairo/internal/intel/asr"
)

type Event = asr.Event

type Transform func(context.Context, string) (string, error)

type Line struct {
	Original, Translation           string
	PolishFailed, TranslationFailed bool
}

type Processors struct {
	Polish, Translate                   Transform
	PolishRevision, TranslationRevision uint64
}

type recentTurns struct {
	ids [64]string
	n   int
}

func (h *recentTurns) firstSeenOrder(id string) int {
	for i := h.n; i > 0 && i > h.n-len(h.ids); i-- {
		if h.ids[(i-1)%len(h.ids)] == id {
			return i
		}
	}
	h.ids[h.n%len(h.ids)] = id
	h.n++
	return h.n
}

type phase uint8

const (
	polish phase = iota
	translate
	ready
	shown
)

type cue struct {
	order             int
	raw               string
	line              Line
	step              phase
	cachedTranslation Line
}

func (c *cue) advance(ctx context.Context, slots chan struct{}, p Processors) call {
	if c.step == polish {
		if p.Polish != nil {
			return start(ctx, slots, p.Polish, c.raw, time.Second)
		}
		c.step = translate
	}
	if c.step == translate {
		if p.Translate != nil {
			if c.cachedTranslation.Original != c.line.Original || c.cachedTranslation.Translation == "" {
				return start(ctx, slots, p.Translate, c.line.Original, 4*time.Second)
			}
			c.line.Translation = c.cachedTranslation.Translation
		}
		c.step = ready
	}
	return call{}
}

func (c *cue) finish(result string) {
	if c.step == polish {
		c.line.PolishFailed = result == ""
		if result != "" {
			c.line.Original = result
		}
		c.step = translate
	} else {
		c.line.Translation = result
		c.line.TranslationFailed = result == ""
		c.step = ready
	}
}

type call struct {
	reply   chan string
	expired <-chan struct{}
	cancel  context.CancelFunc
}

func start(ctx context.Context, slots chan struct{}, fn Transform, text string, limit time.Duration) call {
	ctx, cancel := context.WithTimeout(ctx, limit)
	reply := make(chan string, 1)
	go func() {
		select {
		case slots <- struct{}{}:
			if ctx.Err() != nil {
				<-slots
				return
			}
			out, err := fn(ctx, text)
			<-slots
			if err != nil || ctx.Err() != nil {
				out = ""
			}
			reply <- strings.TrimSpace(out)
		case <-ctx.Done():
		}
	}()
	return call{reply, ctx.Done(), cancel}
}

// Run finishes one active final and keeps only the newest waiting final. It
// drains both when events closes. Cancel ctx to stop immediately.
// Change revisions when replacing an enabled service or its parameters.
func Run(ctx context.Context, events <-chan Event, changes <-chan Processors, initial Processors, show func(Line)) {
	var seen recentTurns
	var draft Line
	var draftOrder int
	var finalized int
	var visible Line
	var latest, active *cue
	var hold <-chan time.Time
	var job call
	slots := make(chan struct{}, 4)
	p := initial
	stop := func() {
		if job.cancel != nil {
			job.cancel()
			job = call{}
		}
	}
	defer stop()

	for ctx.Err() == nil {
		if active == nil || active.step == shown {
			active = latest
		}
		if active != nil && job.reply == nil {
			job = active.advance(ctx, slots, p)
		}

		live := draft
		if latest != nil && latest.order >= draftOrder {
			live = latest.line
		}
		if hold == nil {
			next := live
			if active != nil && active.step == ready {
				if active.line.Translation != "" {
					next = active.line
					hold = time.After(time.Second)
				}
				active.step = shown
			}
			if next != visible {
				visible = next
				show(next)
			}
			if active != latest && active.step == shown {
				continue
			}
		}
		if events == nil && (active == nil || active.step == shown && live == visible) {
			return
		}

		var result string
		select {
		case <-ctx.Done():
			return
		case <-hold:
			hold = nil
			continue
		case e, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			order := seen.firstSeenOrder(e.ID)
			if order <= finalized {
				continue
			}
			if strings.TrimSpace(e.Text) == "" {
				if e.Final {
					finalized = order
					if draftOrder == order {
						draft = Line{}
					}
				}
				continue
			}
			line := Line{Original: e.Text}
			if e.Final {
				finalized = order
				latest = &cue{order: order, raw: e.Text, line: line}
			} else if order == seen.n {
				draftOrder, draft = order, line
			}
			continue
		case updated, ok := <-changes:
			if !ok {
				changes = nil
				continue
			}
			keepPolish := active == latest && p.Polish != nil && updated.Polish != nil &&
				p.PolishRevision == updated.PolishRevision && ((p.Translate == nil) != (updated.Translate == nil) || p.TranslationRevision != updated.TranslationRevision)
			keepTranslation := p.Translate != nil && updated.Translate != nil && p.TranslationRevision == updated.TranslationRevision &&
				(p.Polish == nil) != (updated.Polish == nil)
			p, hold = updated, nil
			if latest == nil || latest.order < draftOrder {
				stop()
				active, latest = nil, nil
				continue
			}
			if keepPolish && active.step == polish {
				continue
			}
			stop()
			active = latest
			active.cachedTranslation = Line{}
			if keepTranslation {
				active.cachedTranslation = active.line
			}
			if keepPolish {
				active.line.Translation, active.line.TranslationFailed = "", false
				active.step = translate
			} else {
				active.line, active.step = Line{Original: active.raw}, polish
			}
			continue
		case <-job.expired:
		case result = <-job.reply:
		}
		stop()
		active.finish(result)
	}
}
