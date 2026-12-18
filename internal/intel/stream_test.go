package intel

import (
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

func TestStreamWholeUnits(t *testing.T) {
	for _, tc := range []struct {
		unit        streamUnit
		input, want string
	}{
		{byWord, "stream", ""}, {byWord, "stream text", "stream "},
		{byWord, "你好", "你"}, {byWord, "好！”下", "好！”"}, {byWord, "한글", "한"},
		{byWord, "カタカナ", "カ"}, {byLetter, "👩🏽‍💻!", "👩🏽‍💻"}, {byLetter, "e\u0301x", "e\u0301"},
		{byPhrase, "未写完", ""}, {byPhrase, "写完了，下一句", "写完了，"}, {byPhrase, "one; two", "one;"},
	} {
		if got := tc.input[:unitEnd(tc.input, tc.unit, false)]; got != tc.want {
			t.Errorf("unit of %q = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestStreamPacesBurstsAndDrains(t *testing.T) {
	o := newStreamOutput(ui.NewSignal(""))
	f := ui.Frame{Now: time.Unix(100, 0), Delta: 10 * time.Millisecond}
	for step := range 200 {
		if step%20 == 0 {
			o.append(strings.Repeat("你好", 12), byWord, true)
		}
		before := len(o.text.Peek())
		f.Now = f.Now.Add(f.Delta)
		o.advance(f, false)
		if n := utf8.RuneCountInString(o.text.Peek()[before:]); n > 3 {
			t.Fatalf("burst exposed %d characters at once", n)
		}
	}
	if o.backlog < 24 || o.backlog > 72 {
		t.Fatalf("lag at 120 chars/sec: %d characters", o.backlog)
	}
	o.append(strings.Repeat(" abc", 300), byWord, true)
	o.end = f.Now.Add(streamDrain)
	for range 30 {
		f.Now = f.Now.Add(f.Delta)
		o.advance(f, false)
	}
	if o.text.Peek() != o.value() || o.backlog != 0 {
		t.Fatalf("%d characters left after 300ms", o.backlog)
	}
	f.Now = f.Now.Add(blurFade)
	if o.advance(f, false) || len(o.marks) != 0 {
		t.Error("animation didn't go idle")
	}
}

func TestPhraseStreamSwitchesToLettersForMarkdownCode(t *testing.T) {
	o := newStreamOutput(ui.NewSignal(""))
	o.append("总结：\n```go\nx := 3.14\n```\n\n看 `a.b` 这个", byPhrase, true)
	src := o.value()
	for _, code := range []string{"3.14", "a.b"} {
		pos := strings.Index(src, code)
		if n := o.next(src, pos); n != 1 {
			t.Errorf("%q revealed %d bytes at once", code, n)
		}
	}
}

func TestParallelTranslationsAndRequestReplacement(t *testing.T) {
	a, b := newStreamOutput(ui.NewSignal("")), newStreamOutput(ui.NewSignal(""))
	p := &ResultPanel{
		output: newStreamOutput(ui.NewSignal("")), multiMode: ui.NewSignal(true), ocrMode: ui.NewSignal(false),
		engineCards: ui.NewSignalFunc([]TranslationCard{{ID: "a", output: a}, {ID: "b", output: b}}, nil),
	}
	gen := p.begin(func() {})
	p.resetOutput(gen, "")
	// One wake-up is already queued. The transport callbacks may race.
	p.pending = make(map[string]*strings.Builder)
	var wg sync.WaitGroup
	for _, id := range []string{"a", "b"} {
		wg.Go(func() {
			for range 10 {
				p.AppendEngineDelta(gen, id, id)
			}
		})
	}
	wg.Wait()
	p.AppendEngineDelta(gen, "a", "，后半句")
	if !p.collect(gen) {
		t.Fatal("dropped current request")
	}
	f := ui.Frame{Now: time.Unix(123, 0), Delta: 20 * time.Millisecond}
	a.advance(f, false)
	b.advance(f, false)
	if a.text.Peek() != "aaaaaaaaaa，" || b.text.Peek() != "" || b.value() != "bbbbbbbbbb" {
		t.Fatalf("engines interfered or showed partial phrases: %q / %q", a.text.Peek(), b.text.Peek())
	}
	b.end = f.Now
	b.advance(f, false)
	if b.text.Peek() != "bbbbbbbbbb" || a.text.Peek() != "aaaaaaaaaa，" {
		t.Fatal("finishing one engine flushed another")
	}
	next := p.begin(func() {})
	p.resetOutput(next, "new result")
	p.AppendEngineDelta(gen, "b", "stale")
	p.Finish(gen)
	if p.collect(gen) || p.pending != nil || p.cancel == nil || p.output.value() != "new result" {
		t.Fatal("previous generation affected replacement")
	}
}

func TestBlurStopsBeforeFadeAndDoesNotRestart(t *testing.T) {
	o := newStreamOutput(ui.NewSignal(""))
	f := ui.Frame{Now: time.Unix(100, 0), Delta: 20 * time.Millisecond}
	o.append("First ", byWord, true)
	o.advance(f, false)
	first := o.marks[0].ink
	for range 12 {
		f.Now = f.Now.Add(f.Delta)
		o.advance(f, false)
	}
	f.Now = f.Now.Add(f.Delta)
	o.append("second ", byWord, true)
	o.advance(f, false)
	if ink := first.Peek(); ink.blur != 0 || ink.alpha <= 0 || ink.alpha >= 1 {
		t.Fatalf("expected sharp text still fading, got %+v", ink)
	}
	f.Now = f.Now.Add(170 * time.Millisecond)
	o.advance(f, false)
	if first.Peek().alpha != 1 || len(o.marks) != 1 || o.marks[0].start != len("First ") {
		t.Fatalf("first word was animated again or second word was skipped: %v", o.marks)
	}
}

func TestBlurInRendersAndSettles(t *testing.T) {
	const answer = "## 结果\n\n你好，**世界**。 Run `x.y` and [read](https://example.com).\n\n```go\nvalue := 3.14\n```\n\n最后一段"
	for _, mode := range []string{"plain", "markdown", "reduced"} {
		t.Run(mode, func(t *testing.T) {
			o := newStreamOutput(ui.NewSignal(""))
			panel := &ResultPanel{output: o, engineCards: ui.NewSignalFunc[[]TranslationCard](nil, nil), ocrMode: ui.NewSignal(false)}
			tt := ui.NewTesterWith(func() {
				theme.Apply()
				tk := theme.TokensOf()
				if mode == "plain" {
					o.plain(tk, 1.6)
				} else {
					o.markdown(tk, func(string) {})
				}
				panel.frames = ui.OnFrame(panel.advanceOutputs)
				ui.Current().After(50*time.Millisecond, func() {
					o.append(answer, byWord, mode != "plain")
					panel.endOutput(o)
				})
			}, 360, 480, ui.TesterOptions{Dark: mode == "markdown", ReduceMotion: mode == "reduced"})
			defer tt.Close()
			tt.UseScreenReader()
			tt.SetScale(2)
			tt.Advance(80 * time.Millisecond)
			if mode == "reduced" {
				if o.busy.Peek() || o.text.Peek() != answer {
					t.Fatal("reduced motion didn't skip animation")
				}
			} else if !o.busy.Peek() || o.text.Peek() == "" || o.text.Peek() == answer {
				t.Fatalf("expected a partially visible answer: %q", o.text.Peek())
			}
			tt.Advance(280 * time.Millisecond)
			if !tt.HasText("最后一段") {
				t.Fatalf("missing end: %v", tt.Texts())
			}
			if mode == "markdown" && (!tt.HasText("3.14") || tt.HasText("**")) {
				t.Fatalf("incorrect Markdown during reveal: %v", tt.Texts())
			}
			before, found := tt.Find("最后一段")
			tt.Advance(450 * time.Millisecond)
			if after, ok := tt.Find("最后一段"); mode == "markdown" && (!found || !ok || before != after) {
				t.Fatalf("last line moved on settling: %v -> %v", before, after)
			}
			if panel.frames.Running() || o.busy.Peek() || o.text.Peek() != answer {
				t.Fatalf("answer did not settle: %v", tt.Texts())
			}
			if got := tt.Announcements(); len(got) != 1 || got[0] != answer {
				t.Fatalf("screen reader announcements: %q", got)
			}
		})
	}
}
