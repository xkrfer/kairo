package subtitle

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

type stream struct {
	events  chan Event
	changes chan Processors
	lines   chan Line
	done    chan struct{}
}

func run(t *testing.T, p Processors) *stream {
	s := &stream{events: make(chan Event), changes: make(chan Processors), lines: make(chan Line, 64), done: make(chan struct{})}
	go func() {
		defer close(s.done)
		Run(t.Context(), s.events, s.changes, p, func(l Line) { s.lines <- l })
	}()
	return s
}

func (s *stream) want(t *testing.T, lines ...Line) {
	t.Helper()
	synctest.Wait()
	var got []Line
	for len(s.lines) > 0 {
		got = append(got, <-s.lines)
	}
	if !slices.Equal(got, lines) {
		t.Fatalf("shown %+v, want %+v", got, lines)
	}
}

func TestDraftsAndReorderedFinals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls []string
		s := run(t, Processors{
			Polish: func(_ context.Context, in string) (string, error) {
				calls = append(calls, in)
				return in + ".", nil
			},
			Translate: func(_ context.Context, in string) (string, error) { return "T:" + in, nil },
		})
		s.events <- Event{ID: "older"}
		s.events <- Event{ID: "cue"}
		s.events <- Event{ID: "older", Text: "late"}
		s.events <- Event{ID: "cue", Text: "t"}
		s.events <- Event{ID: "cue", Text: "two"}
		s.want(t, Line{Original: "t"}, Line{Original: "two"})
		if len(calls) != 0 {
			t.Fatalf("polished drafts: %q", calls)
		}
		s.events <- Event{ID: "cue", Text: "two", Final: true}
		s.events <- Event{ID: "older", Text: "one", Final: true}
		s.events <- Event{ID: "cue", Text: "duplicate", Final: true}
		s.events <- Event{ID: "cue", Text: "late draft", Final: false}
		close(s.events)
		<-s.done
		s.want(t, Line{Original: "two."}, Line{Original: "two.", Translation: "T:two."})
		if !slices.Equal(calls, []string{"two"}) {
			t.Fatalf("polished %q", calls)
		}
	})
}

func TestEmptyFinalRetractsDraft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := run(t, Processors{})
		s.events <- Event{ID: "a", Text: "guess"}
		s.events <- Event{ID: "a", Final: true}
		s.events <- Event{ID: "a", Text: "late"}
		s.want(t, Line{Original: "guess"}, Line{})
	})
}

func TestDelayedFinalOverNewerDraft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := run(t, Processors{Translate: func(_ context.Context, in string) (string, error) {
			time.Sleep(2 * time.Second)
			return "T:" + in, nil
		}})
		s.events <- Event{ID: "a"}
		s.events <- Event{ID: "b", Text: "next", Final: false}
		s.events <- Event{ID: "a", Text: "previous", Final: true}
		s.want(t, Line{Original: "next"})
		time.Sleep(2 * time.Second)
		s.want(t, Line{Original: "previous", Translation: "T:previous"})
		s.events <- Event{ID: "b", Text: "next draft", Final: false}
		time.Sleep(900 * time.Millisecond)
		s.want(t)
		s.events <- Event{ID: "b", Text: "latest draft", Final: false}
		time.Sleep(100 * time.Millisecond)
		s.want(t, Line{Original: "latest draft"})
	})
}

func TestContinuousFinalsFinishActiveAndKeepNewest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls []string
		s := run(t, Processors{Translate: func(_ context.Context, in string) (string, error) {
			calls = append(calls, in)
			if in == "a" {
				time.Sleep(2 * time.Second)
			}
			return in + "!", nil
		}})
		for _, id := range []string{"a", "b", "c", "d"} {
			s.events <- Event{ID: id, Text: id, Final: true}
			s.want(t, Line{Original: id})
			time.Sleep(500 * time.Millisecond)
		}
		s.want(t, Line{Original: "a", Translation: "a!"})
		close(s.events)
		<-s.done
		s.want(t, Line{Original: "d", Translation: "d!"})
		if !slices.Equal(calls, []string{"a", "d"}) {
			t.Fatalf("translated %q", calls)
		}
	})
}

func TestSustainedSpeechKeepsPairsAndCatchesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		s := run(t, Processors{Translate: func(_ context.Context, text string) (string, error) {
			calls++
			time.Sleep(time.Second)
			return "translated " + text, nil
		}})
		for i := range 25 {
			id := string(rune('a' + i))
			s.events <- Event{ID: id, Text: id, Final: true}
			time.Sleep(100 * time.Millisecond)
		}
		close(s.events)
		<-s.done
		var pairs []string
		for len(s.lines) > 0 {
			line := <-s.lines
			if line.Translation != "" {
				if line.Translation != "translated "+line.Original {
					t.Fatal(line)
				}
				pairs = append(pairs, line.Original)
			}
		}
		if len(pairs) < 3 || pairs[0] != "a" || pairs[len(pairs)-1] != "y" || calls > 5 {
			t.Fatal(pairs, calls)
		}
	})
}

func TestDeadlineFallbackIgnoresLateSuccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		defer close(release)
		s := run(t, Processors{
			Polish: func(context.Context, string) (string, error) { <-release; return "late", nil },
			Translate: func(ctx context.Context, in string) (string, error) {
				if in != "raw" {
					t.Errorf("translated %q", in)
				}
				<-ctx.Done()
				return "late", nil
			},
		})
		s.events <- Event{ID: "a", Text: "raw", Final: true}
		time.Sleep(999 * time.Millisecond)
		s.want(t, Line{Original: "raw"})
		time.Sleep(time.Millisecond)
		s.want(t, Line{Original: "raw", PolishFailed: true})
		time.Sleep(4 * time.Second)
		s.want(t, Line{Original: "raw", PolishFailed: true, TranslationFailed: true})
	})
}

func TestServiceToggle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		polish := func(context.Context, string) (string, error) {
			calls++
			time.Sleep(time.Millisecond)
			return "clean", nil
		}
		translate := func(_ context.Context, in string) (string, error) { return "T:" + in, nil }
		s := run(t, Processors{Polish: polish})
		s.events <- Event{ID: "a", Text: "raw", Final: true}
		s.want(t, Line{Original: "raw"})
		s.changes <- Processors{Polish: polish, Translate: translate}
		time.Sleep(time.Millisecond)
		s.want(t, Line{Original: "clean"}, Line{Original: "clean", Translation: "T:clean"})
		s.changes <- Processors{Polish: polish}
		s.want(t, Line{Original: "clean"})
		if calls != 1 {
			t.Fatalf("polished %d times", calls)
		}
		s.changes <- Processors{Translate: translate}
		s.want(t, Line{Original: "raw"}, Line{Original: "raw", Translation: "T:raw"})
	})
}

func TestReplacementCancelsAndDiscardsOldResponse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var old context.Context
		s := run(t, Processors{Translate: func(ctx context.Context, _ string) (string, error) {
			old = ctx
			<-ctx.Done()
			return "obsolete", nil
		}})
		s.events <- Event{ID: "a", Text: "raw", Final: true}
		s.want(t, Line{Original: "raw"})
		s.changes <- Processors{Translate: func(context.Context, string) (string, error) {
			return "partial", errors.New("failed")
		}}
		s.want(t, Line{Original: "raw", TranslationFailed: true})
		if old == nil || old.Err() != context.Canceled {
			t.Fatal("old call still active")
		}
		s.changes <- Processors{}
		s.want(t, Line{Original: "raw"})
	})
}

func TestPolishToggleReusesTranslationForSameText(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		translate := func(context.Context, string) (string, error) {
			calls++
			return "translated", nil
		}
		s := run(t, Processors{Translate: translate})
		s.events <- Event{ID: "a", Text: "clean", Final: true}
		s.want(t, Line{Original: "clean"}, Line{Original: "clean", Translation: "translated"})
		s.changes <- Processors{Polish: func(_ context.Context, in string) (string, error) { return in, nil }, Translate: translate}
		synctest.Wait()
		s.changes <- Processors{Translate: translate}
		synctest.Wait()
		if calls != 1 {
			t.Fatalf("translated unchanged input %d times", calls)
		}
	})
}

func TestChangeDoesNotReplaySupersededFinal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := run(t, Processors{})
		s.events <- Event{ID: "a", Text: "old", Final: true}
		s.events <- Event{ID: "b", Text: "", Final: false}
		s.events <- Event{ID: "b", Text: "live", Final: false}
		s.want(t, Line{Original: "old"}, Line{Original: "live"})
		s.changes <- Processors{Translate: func(_ context.Context, text string) (string, error) {
			return text + "!", nil
		}}
		s.want(t)
		s.events <- Event{ID: "b", Text: "live", Final: true}
		s.want(t, Line{Original: "live", Translation: "live!"})
	})
}

func TestStuckTransformsAreBoundedAndRunStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		defer close(release)
		started := make(chan struct{}, 32)
		p := Processors{Translate: func(context.Context, string) (string, error) {
			started <- struct{}{}
			<-release
			return "late", nil
		}}
		s := run(t, p)
		s.events <- Event{ID: "a", Text: "raw", Final: true}
		for range 20 {
			synctest.Wait()
			s.changes <- p
		}
		close(s.events)
		<-s.done
		if n := len(started); n == 0 || n > 4 {
			t.Fatalf("started %d stuck calls", n)
		}
	})
}

func TestCancelStopsRunAndPendingWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		events := make(chan Event)
		done := make(chan struct{})
		started := make(chan context.Context)
		p := Processors{Polish: func(ctx context.Context, _ string) (string, error) {
			started <- ctx
			<-ctx.Done()
			return "late", nil
		}}
		var lines []Line
		go func() {
			defer close(done)
			Run(ctx, events, nil, p, func(l Line) { lines = append(lines, l) })
		}()
		events <- Event{ID: "id", Text: "draft", Final: true}
		job := <-started
		synctest.Wait()
		cancel()
		<-done
		if job.Err() != context.Canceled || !slices.Equal(lines, []Line{{Original: "draft"}}) {
			t.Fatalf("work error %v, shown %+v", job.Err(), lines)
		}
	})
}
