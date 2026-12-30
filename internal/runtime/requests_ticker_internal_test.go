package runtime

// The engine's own ticker, on synctest's clock: time moves only once every goroutine waits, so a tick comes exactly
// when its interval is over, and whatever is ready to run is done before the next one. Internal: only the intake's
// length says that a tick waits in it.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/vorsar/cep/internal/event"
)

// hourCtx is a test's ceiling on the bubble's clock.
func hourCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	t.Cleanup(cancel)
	return ctx
}

// pass lets sec seconds go by on both clocks, the engine's and the bubble's, and returns once every goroutine waits.
func pass(now *atomic.Int64, sec int) {
	for range sec {
		now.Add(1000)
		synctest.Sleep(time.Second)
	}
}

// ticksOf is the time of each tick in a recording's log, in whole seconds after the tests' start.
func ticksOf(t *testing.T, log []string) []int64 {
	t.Helper()
	var ticks []int64
	for _, line := range log {
		if !strings.HasPrefix(line, "tick ") {
			continue
		}
		var sec int64
		if _, err := fmt.Sscanf(line, "tick at %d", &sec); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		ticks = append(ticks, sec)
	}
	return ticks
}

// A tick carries the clock's time of the moment it is taken: one each second on a router with nothing else to do.
func TestATickCarriesTheTimeItIsTakenAt(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := stallRouter(t, hourCtx(t), 8, time.Second, streamS)
		w.let()
		pass(&w.now, 3)
		if got, want := ticksOf(t, w.rec.log()), []int64{126, 127, 128}; !slices.Equal(got, want) {
			t.Errorf("ticks at %v s; want %v", got, want)
		}
	})
}

// The router stands still from 125 s to 130 s and its intake has room. The ticker's tick of 126 s waits there, alone:
// the next one is taken one interval after the router has handled it, so at 131 s, and from then on each second again.
func TestTheTickerHasOneTickUnderWay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := stallRouter(t, hourCtx(t), 8, time.Second, streamS)
		pass(&w.now, 5)
		if got := len(w.r.intake); got != 1 {
			t.Errorf("%d ticks wait in the intake after 5 intervals; want 1", got)
		}
		w.let()
		pass(&w.now, 2)
		if got, want := ticksOf(t, w.rec.log()), []int64{126, 131, 132}; !slices.Equal(got, want) {
			t.Errorf("ticks at %v s; want %v", got, want)
		}
	})
}

// The router stands still from 125 s to 305 s, longer than the stream's bound, and its intake is full. The ticker waits
// for room with its tick of 126 s, and behind it the stream's one source with its record of 127 s. Once the router goes
// on, the source hands in what it could not before, one record at a time. It was held back, not silent: no tick comes
// between two of its records, and the rule sees every one.
func TestASourceThatWaitedForRoomIsNotTakenForSilent(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx := hourCtx(t)
		w := stallRouter(t, ctx, 2, time.Second, streamS)
		w.send(t, ctx, w.held, streamS, 125)
		w.send(t, ctx, w.held, streamS, 125)
		pass(&w.now, 2)
		sent := make(chan error, 1)
		go func() {
			for sec := 127; sec <= 305; sec++ {
				ev := sourceEvent(sec * 1000)
				ev.StreamID = streamS
				if err := w.r.Send(ctx, w.watched, ev); err != nil {
					sent <- err
					return
				}
			}
			sent <- nil
		}()
		pass(&w.now, 178)
		w.let()
		if err := receiveOrFail(t, ctx, sent, "the source"); err != nil {
			t.Fatalf("the source's Send: %v", err)
		}
		stream, rule := w.drained(t, ctx)
		if stream.Late != 0 || rule.ConstructLate != 0 {
			t.Errorf("Late %d, ConstructLate %d; want 0 and 0: the source waited for room", stream.Late, rule.ConstructLate)
		}
		want := []int64{125}
		for sec := int64(127); sec <= 305; sec++ {
			want = append(want, sec)
		}
		if got := w.body.released(); !slices.Equal(got, want) {
			t.Errorf("the rule saw %d events, %v s; want %d", len(got), got, len(want))
		}
	})
}

// slowRecorder takes 50 ms on the bubble's clock for each event it writes, less than the router waits for a full queue.
type slowRecorder struct{ acceptingRecorder }

func (slowRecorder) Event(*event.Event, int64, []byte) error {
	written, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	<-written.Done()
	return nil
}

// A slow recording lets the router take 20 events a second, and their source always has the next one ready, so the
// intake is full all the time. The ticks go on, and another app's recording has them: the router reaches a tick behind
// a full intake of 20 after a good second, and the next one is taken a second later, so no 3 s go by without one.
func TestTicksGoOnWhileTheIntakeStaysFull(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx := hourCtx(t)
		var now atomic.Int64
		now.Store(startPlus(0))
		r, err := New(Config{Shards: 1, Intake: 20, RecordQueue: 1, TickEvery: time.Second, Now: now.Load})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { closeOrFail(t, r) })
		app := func(rec Recorder) App {
			a := passThroughApp(t, func(event.Event) error { return nil })
			a.Recorder = rec
			return a
		}
		rec := &stampRecorder{}
		busy, _ := addAndActivate(t, ctx, r, app(slowRecorder{})), addAndActivate(t, ctx, r, app(rec))

		source, stop := context.WithCancel(ctx)
		defer stop()
		ended := make(chan error, 1)
		go func() {
			for {
				if err := r.Send(source, busy, sourceEvent(0)); err != nil {
					ended <- err
					return
				}
			}
		}()
		const seconds, longest = 60, 3
		for sec := range seconds {
			pass(&now, 1)
			if got := len(r.intake); got != cap(r.intake) {
				t.Fatalf("%d items in the intake at %d s; want it full", got, sec+1)
			}
		}
		stop()
		if err := receiveOrFail(t, ctx, ended, "the source"); !errors.Is(err, context.Canceled) {
			t.Errorf("the source ended with %v; want its context's error", err)
		}
		ticks, last := ticksOf(t, rec.log()), int64(0)
		for _, sec := range append(ticks, seconds) {
			if sec-last > longest {
				t.Errorf("no tick from %d s to %d s; want one every %d s at the latest; all: %v", last, sec, longest, ticks)
			}
			last = sec
		}
	})
}

// The router answers every tick, whatever apps there are, or the ticker would stand still for good, for every app: five
// seconds go by before the first app is there, then two apps have the ticks, then one of them is drained and removed.
func TestTicksGoOnWhateverAppsThereAre(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx := hourCtx(t)
		var now atomic.Int64
		now.Store(startPlus(0))
		r, err := New(Config{Shards: 1, TickEvery: time.Second, Now: now.Load})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { closeOrFail(t, r) })
		pass(&now, 5)
		recorded := func() (AppID, *stampRecorder) {
			rec, app := &stampRecorder{}, passThroughApp(t, func(event.Event) error { return nil })
			app.Recorder = rec
			return addAndActivate(t, ctx, r, app), rec
		}
		_, stays := recorded()
		removed, leaves := recorded()
		pass(&now, 2)
		if _, err := r.Drain(ctx, removed); err != nil {
			t.Fatalf("Drain: %v", err)
		}
		pass(&now, 2)
		if err := r.Remove(ctx, removed); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		pass(&now, 3)
		if got, want := ticksOf(t, stays.log()), []int64{6, 7, 8, 9, 10, 11, 12}; !slices.Equal(got, want) {
			t.Errorf("the app that stays has ticks at %v s; want %v", got, want)
		}
		if got, want := ticksOf(t, leaves.log()), []int64{6, 7}; !slices.Equal(got, want) {
			t.Errorf("the app that is removed has ticks at %v s; want %v", got, want)
		}
	})
}

// Close ends the ticker wherever it stands: between two ticks, with a tick that waits for room in the intake, and with
// one that waits there for the router. In the last two the router stands still, so Close meets its deadline; the second
// one returns nil once every goroutine is gone, the ticker's too.
func TestCloseEndsTheTickerWhereverItStands(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		ahead  int // the items queued ahead of the tick, in an intake of 2
		queued int // the items in the intake once the tick is taken
		stalls bool
	}{
		"between two ticks":             {},
		"its tick waits for room":       {ahead: 2, queued: 2, stalls: true},
		"its tick waits for the router": {queued: 1, stalls: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx := hourCtx(t)
				w := stallRouter(t, ctx, 2, time.Second, streamS)
				for range c.ahead {
					w.send(t, ctx, w.held, streamS, 125)
				}
				if !c.stalls {
					w.let()
				}
				pass(&w.now, 1)
				if got := len(w.r.intake); got != c.queued {
					t.Fatalf("%d items in the intake; want %d", got, c.queued)
				}
				if c.stalls {
					if err := w.r.Close(cancelledCtx()); !errors.Is(err, context.Canceled) {
						t.Errorf("Close while the router stands still: %v; want its context's error", err)
					}
					w.let()
				}
				if err := w.r.Close(ctx); err != nil {
					t.Errorf("Close: %v; want nil once every goroutine has ended", err)
				}
			})
		})
	}
}
