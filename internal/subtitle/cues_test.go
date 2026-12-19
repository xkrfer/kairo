package subtitle

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

type stream struct {
	events  chan Event
	changes chan Processors
	retry   chan int
	lines   chan Line
	done    chan struct{}
}

func run(t *testing.T, p Processors) *stream {
	s := &stream{events: make(chan Event), changes: make(chan Processors), retry: make(chan int), lines: make(chan Line, 128), done: make(chan struct{})}
	go func() {
		defer close(s.done)
		Run(t.Context(), s.events, s.changes, s.retry, p, func(l Line) { s.lines <- l })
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
	for i := range lines {
		if lines[i].Order == 0 {
			lines[i].Order = 1
		}
	}
	if !slices.Equal(got, lines) {
		t.Fatalf("shown %+v, want %+v", got, lines)
	}
}

func TestDraftsAndReorderedFinals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		s := run(t, Processors{
			Polish: func(_ context.Context, in string) (string, error) {
				calls.Add(1)
				return in + ".", nil
			},
			Translate: func(_ context.Context, in string) (string, error) { return "T:" + in, nil },
		})
		s.events <- Event{ID: "older"}
		s.events <- Event{ID: "cue"}
		s.events <- Event{ID: "older", Text: "late"}
		s.events <- Event{ID: "cue", Text: "t"}
		s.events <- Event{ID: "cue", Text: "two"}
		s.want(t)
		time.Sleep(350 * time.Millisecond)
		s.want(t, Line{Order: 1, Original: "late", Pending: true}, Line{Order: 2, Original: "two", Pending: true})
		if calls.Load() != 0 {
			t.Fatal("polished drafts")
		}
		s.events <- Event{ID: "cue", Text: "two", Final: true}
		s.events <- Event{ID: "older", Text: "one", Final: true}
		s.events <- Event{ID: "cue", Text: "duplicate", Final: true}
		s.events <- Event{ID: "cue", Text: "late draft", Final: false}
		close(s.events)
		<-s.done
		rows := map[int]Line{}
		for len(s.lines) > 0 {
			line := <-s.lines
			rows[line.Order] = line
		}
		if calls.Load() != 2 || rows[1].Translation != "T:one." || rows[2].Translation != "T:two." {
			t.Fatal(rows, calls.Load())
		}
	})
}

func TestEmptyFinalRetractsDraft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := run(t, Processors{})
		s.events <- Event{ID: "a", Text: "guess"}
		time.Sleep(400 * time.Millisecond)
		synctest.Wait()
		s.events <- Event{ID: "a", Final: true}
		s.events <- Event{ID: "a", Text: "late"}
		s.want(t, Line{Original: "guess"}, Line{})
	})
}

func TestPhrasePreviewPersistsUntilFinalAndContextRevision(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var translations, revisions atomic.Int32
		s := run(t, Processors{
			Translate: func(_ context.Context, text string) (string, error) {
				translations.Add(1)
				if text == "We reached the bank" {
					time.Sleep(time.Second)
				}
				return "T:" + text, nil
			},
			Refine: func(_ context.Context, original, translation, following string) (string, error) {
				revisions.Add(1)
				if original != "We reached the bank" || translation != "T:We reached the bank" || following != "of the river." {
					t.Error("wrong context")
				}
				return "我们到了岸边", nil
			},
		})
		s.events <- Event{ID: "1", Text: "We reached the"}
		time.Sleep(350 * time.Millisecond)
		s.want(t, Line{Original: "We reached the", Pending: true})
		time.Sleep(250 * time.Millisecond)
		s.want(t, Line{Original: "We reached the", Translation: "T:We reached the", Pending: true})
		s.events <- Event{ID: "1", Text: "We reached the bank", Final: true}
		s.want(t, Line{Original: "We reached the bank", Translation: "T:We reached the", Pending: true})
		time.Sleep(time.Second)
		s.want(t, Line{Original: "We reached the bank", Translation: "T:We reached the bank"})
		s.events <- Event{ID: "2", Text: "of the river.", Final: true}
		synctest.Wait()
		seen := map[int]string{}
		for len(s.lines) > 0 {
			line := <-s.lines
			seen[line.Order] = line.Translation
		}
		if seen[1] != "我们到了岸边" || seen[2] != "T:of the river." {
			t.Fatal(seen)
		}
		s.events <- Event{ID: "3", Text: "Then we left.", Final: true}
		time.Sleep(30 * time.Second)
		s.want(t, Line{Order: 3, Original: "Then we left.", Pending: true}, Line{Order: 3, Original: "Then we left.", Translation: "T:Then we left."})
		if translations.Load() != 4 || revisions.Load() != 1 {
			t.Fatal(translations.Load(), revisions.Load())
		}
	})
}

func TestRepeatedDraftChangesReuseStableTranslation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		s := run(t, Processors{Translate: func(_ context.Context, text string) (string, error) { calls.Add(1); return text + "!", nil }})
		for _, text := range []string{"We", "We got", "We got to", "We got to the", "We got to the station"} {
			s.events <- Event{ID: "1", Text: text}
			time.Sleep(120 * time.Millisecond)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if calls.Load() != 1 || len(s.lines) > 3 {
			t.Fatal("draft churn", calls.Load(), len(s.lines))
		}
		s.events <- Event{ID: "1", Text: "We got to the station", Final: true}
		close(s.events)
		<-s.done
		if calls.Load() != 1 {
			t.Fatal("retranslated an identical final")
		}
	})
}

func TestFailedFinalKeepsPreviewAndRetriesOnlyRequestedRow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		s := run(t, Processors{Translate: func(_ context.Context, text string) (string, error) {
			if calls.Add(1) == 2 {
				return "partial", errors.New("invalid")
			}
			return "T:" + text, nil
		}})
		s.events <- Event{ID: "1", Text: "one two three"}
		time.Sleep(time.Second)
		synctest.Wait()
		s.events <- Event{ID: "1", Text: "one two three four", Final: true}
		synctest.Wait()
		var last Line
		for len(s.lines) > 0 {
			last = <-s.lines
		}
		if !last.TranslationFailed || last.Translation != "T:one two three" {
			t.Fatal(last)
		}
		s.events <- Event{ID: "2", Text: "new", Final: true}
		s.want(t, Line{Order: 2, Original: "new", Pending: true}, Line{Order: 2, Original: "new", Translation: "T:new"})
		s.retry <- 2
		s.retry <- 1
		s.want(t, Line{Original: last.Original, Translation: last.Translation, Pending: true}, Line{Original: last.Original, Translation: "T:" + last.Original})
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
		s.want(t, Line{Original: "previous", Pending: true})
		time.Sleep(400 * time.Millisecond)
		s.want(t, Line{Order: 2, Original: "next", Pending: true})
		time.Sleep(1600 * time.Millisecond)
		s.want(t, Line{Original: "previous", Translation: "T:previous"})
		s.events <- Event{ID: "b", Text: "next draft", Final: false}
		time.Sleep(100 * time.Millisecond)
		s.want(t)
		s.events <- Event{ID: "b", Text: "latest draft", Final: false}
		time.Sleep(300 * time.Millisecond)
		s.want(t, Line{Order: 2, Original: "latest draft", Pending: true})
	})
}

func TestContinuousFinalsKeepEveryPair(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		s := run(t, Processors{Translate: func(_ context.Context, in string) (string, error) {
			calls.Add(1)
			if in == "a" {
				time.Sleep(2 * time.Second)
			}
			return in + "!", nil
		}})
		for i, id := range []string{"a", "b", "c", "d"} {
			s.events <- Event{ID: id, Text: id, Final: true}
			if i == 0 {
				s.want(t, Line{Original: id, Pending: true})
			} else {
				s.want(t, Line{Order: i + 1, Original: id, Pending: true}, Line{Order: i + 1, Original: id, Translation: id + "!"})
			}
			time.Sleep(500 * time.Millisecond)
		}
		s.want(t, Line{Original: "a", Translation: "a!"})
		close(s.events)
		<-s.done
		s.want(t)
		if calls.Load() != 4 {
			t.Fatal(calls.Load())
		}
	})
}

func TestSustainedSpeechKeepsPairsAndCatchesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		s := run(t, Processors{Translate: func(_ context.Context, text string) (string, error) {
			calls.Add(1)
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
		slices.Sort(pairs)
		if len(slices.Compact(pairs)) != 25 || calls.Load() != 25 {
			t.Fatal(pairs, calls.Load())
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
		s.want(t, Line{Original: "raw", Pending: true})
		time.Sleep(time.Millisecond)
		s.want(t, Line{Original: "raw", PolishFailed: true, Pending: true})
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
		s.want(t, Line{Original: "raw", Pending: true}, Line{Original: "clean", Pending: true}, Line{Original: "clean", Translation: "T:clean"})
		s.changes <- Processors{Polish: polish}
		s.want(t) // Switching display modes keeps the translation in history.
		if calls != 1 {
			t.Fatalf("polished %d times", calls)
		}
		s.changes <- Processors{Translate: translate}
		s.want(t, Line{Original: "raw", Translation: "T:clean"}, Line{Original: "raw", Translation: "T:raw"})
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
		s.want(t, Line{Original: "raw", Pending: true})
		s.changes <- Processors{Translate: func(context.Context, string) (string, error) {
			return "partial", errors.New("failed")
		}}
		s.want(t, Line{Original: "raw"}, Line{Original: "raw", Pending: true}, Line{Original: "raw", TranslationFailed: true})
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
		s.want(t, Line{Original: "clean", Pending: true}, Line{Original: "clean", Translation: "translated"})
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
		s.want(t, Line{Original: "old"})
		s.changes <- Processors{Translate: func(_ context.Context, text string) (string, error) {
			return text + "!", nil
		}}
		s.want(t)
		s.events <- Event{ID: "b", Text: "live", Final: true}
		s.want(t, Line{Order: 2, Original: "live", Pending: true}, Line{Order: 2, Original: "live", Translation: "live!"})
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
			Run(ctx, events, nil, nil, p, func(l Line) { lines = append(lines, l) })
		}()
		events <- Event{ID: "id", Text: "draft", Final: true}
		job := <-started
		synctest.Wait()
		cancel()
		<-done
		if job.Err() != context.Canceled || !slices.Equal(lines, []Line{{Order: 1, Original: "draft"}}) {
			t.Fatalf("work error %v, shown %+v", job.Err(), lines)
		}
	})
}
