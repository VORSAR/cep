package runtime

// The router's intake dispatch (router_intake.go), driven in place: a built runtime (no goroutines), its router, and
// ingest called on the test goroutine with each item kind. Internal: the router's state (drained, quiet, removing, the
// counters) is unexported, and several of these branches are reachable live only by a caller racing a Drain or a Remove.

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
)

// Each per-stream input of a gone app is dropped uncounted; of a drained app, counted in after; otherwise taken.
func TestRouterDropsAGoneAppsInputsAndCountsADrainedAppsInputs(t *testing.T) {
	t.Parallel()
	ev := sourceEvent(1)
	kinds := map[string]item{
		"event":     {kind: iEvent, app: 0, ev: ev},
		"reject":    {kind: iReject, app: 0, stream: 0, fault: &event.DecodeError{}},
		"batch end": {kind: iBatchEnd, app: 0, stream: 0, batch: "b1"},
	}
	for kn, it := range kinds {
		for gn, gone := range goneAppEdits {
			t.Run(kn+"/"+gn, func(t *testing.T) {
				t.Parallel()
				w := newInPlaceRouter(t, 1)
				a := w.a
				gone(w)
				w.rt.ingest(it)
				if w.msgs != 0 || a.after[0] != 0 || a.batches[0] != 0 {
					t.Fatalf("a gone app's %s: msgs %d after %d batches %d; want nothing", kn, w.msgs, a.after[0], a.batches[0])
				}
			})
		}
		t.Run(kn+"/drained", func(t *testing.T) {
			t.Parallel()
			w := newInPlaceRouter(t, 1)
			w.a.drained = true
			w.rt.ingest(it)
			if w.msgs != 0 || w.a.after[0] != 1 || w.a.batches[0] != 0 || w.a.ing.counts[0].rejected != 0 {
				t.Fatalf("a drained app's %s: msgs %d after %d batches %d; want counted in after only", kn, w.msgs,
					w.a.after[0], w.a.batches[0])
			}
		})
	}
	w := newInPlaceRouter(t, 1)
	w.rt.ingest(kinds["batch end"])
	if w.a.batches[0] != 1 || w.a.after[0] != 0 {
		t.Fatalf("a live batch end: batches %d after %d; want batches 1", w.a.batches[0], w.a.after[0])
	}
}

// An event on a `time arrival` stream takes the router's stamp as its time; one with a time attribute keeps its own.
func TestRouterStampsAnArrivalTimeEvent(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		timeAttr int
		wantTs   int64
	}{"arrival": {event.ArrivalTime, fixedStartMs}, "attribute": {1, fixedStartMs + 500}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newInPlaceRouter(t, c.timeAttr)
			var got int64 = -1
			w.rt.deliver = func(_ int, m message) {
				if m.ev.StreamID == 0 && len(m.offers) > 0 {
					got = m.ev.Ts
				}
			}
			w.rt.ingest(item{kind: iEvent, app: 0, ev: sourceEvent(500)})
			if got != c.wantTs {
				t.Fatalf("the offered event's ts %d; want %d", got, c.wantTs)
			}
		})
	}
}

func TestRouterRefusesAGoneAppsWriteOrDrainAndADrainedAppsWrite(t *testing.T) {
	t.Parallel()
	for gn, gone := range goneAppEdits {
		for kind, k := range map[string]itemKind{"write": iWrite, "drain": iDrain} {
			t.Run(gn+"/"+kind, func(t *testing.T) {
				t.Parallel()
				w := newInPlaceRouter(t, 1)
				gone(w)
				if rep := w.req(t, item{kind: k, app: 0}); !errors.Is(rep.err, ErrRemoved) || w.msgs != 0 {
					t.Fatalf("kind %d of a gone app: %v, msgs %d; want ErrRemoved, none", k, rep.err, w.msgs)
				}
			})
		}
	}
	w := newInPlaceRouter(t, 1)
	w.a.drained = true
	if rep := w.req(t, item{kind: iWrite, app: 0}); !errors.Is(rep.err, ErrDrained) {
		t.Fatalf("iWrite of a drained app: %v; want ErrDrained", rep.err)
	}
}

// A tick reaches only an app that is present, activated, not drained and not quiet; each condition alone skips it.
func TestRouterTickSkipsEachUnreachableApp(t *testing.T) {
	t.Parallel()
	cases := map[string]func(w *inPlaceRouter){
		"nil slot":    goneAppEdits["nil slot"],
		"nil ingest":  goneAppEdits["nil ingest"],
		"inactive":    func(w *inPlaceRouter) { w.a.activated = false },
		"drained":     func(w *inPlaceRouter) { w.a.drained = true },
		"quiet":       func(w *inPlaceRouter) { w.a.quiet = true },
		"reached (0)": func(*inPlaceRouter) {},
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newInPlaceRouter(t, 1)
			g := w.a.ing
			set(w)
			w.rt.ingest(item{kind: iTick, now: fixedStartMs + 60_000})
			if want := name == "reached (0)"; (g.stamp == fixedStartMs+60_000) != want {
				t.Fatalf("a tick: the app's ingest stamp %d; want reached %v (the positive case is the witness)", g.stamp, want)
			}
		})
	}
}

// A skipped app does not end the tick: the apps after it in the list are still reached.
func TestRouterTickReachesTheAppsAfterASkippedOne(t *testing.T) {
	t.Parallel()
	w := newInPlaceRouter(t, 1)
	b := w.r.newAppState(1, w.a.app, fixedStartMs)
	b.activated = true
	w.a.quiet = true
	list := []*appState{w.a, b}
	w.r.apps.Store(&list)
	w.rt.ingest(item{kind: iTick, now: fixedStartMs + 60_000})
	if w.a.ing.stamp == fixedStartMs+60_000 || b.ing.stamp != fixedStartMs+60_000 {
		t.Fatalf("a tick: stamps %d, %d; want the quiet app skipped and the next reached", w.a.ing.stamp, b.ing.stamp)
	}
}

// Known issue S3.3-1-3 (docs/product/known-issues.md) as it stands: a batch end queued between Stop (the caller's
// phase is draining) and the drain item is taken by the router, which reads its own a.drained (still false): counted
// in Batches and recorded.
func TestRouterStillRecordsABatchEndQueuedBetweenStopAndItsDrainItem(t *testing.T) {
	t.Parallel()
	w := buildInPlaceRouter(t, 1, 1, func(app *App) { app.Recorder = acceptingRecorder{} })
	w.a.phase.Store(int32(phaseDraining))
	w.a.draining.Store(true)
	queuedRecords(w.a) // the header
	w.rt.ingest(item{kind: iBatchEnd, app: 0, stream: 0, batch: "b1"})
	recs := queuedRecords(w.a)
	if w.a.batches[0] != 1 || w.a.after[0] != 0 || len(recs) != 1 || recs[0].kind != rBatchEnd || recs[0].batch != "b1" {
		t.Fatalf("a batch end before the drain item: batches %d after %d records %+v; want counted and recorded once",
			w.a.batches[0], w.a.after[0], recs)
	}
}

// An event dated past the limit is recorded and counted as a rejected input, by the same step: the stamp is raised, the
// "rejected" record names the time attribute and reason DecodeType, no Seq is taken, and no shard hears of it.
func TestRouterRecordsAnEventDatedTooFarAheadAsRejected(t *testing.T) {
	t.Parallel()
	w := buildInPlaceRouter(t, 1, 1, func(app *App) { app.Recorder = acceptingRecorder{} })
	queuedRecords(w.a) // the header
	arrival := fixedStartMs + 1000
	w.r.cfg.Now = func() int64 { return arrival }
	w.rt.ingest(item{kind: iEvent, app: 0, ev: sourceEvent(1000 + 3_600_001)}) // 1 ms past the default hour
	recs := queuedRecords(w.a)
	if len(recs) != 1 || recs[0].kind != rRejected || recs[0].stream != 0 || recs[0].arrival != arrival {
		t.Fatalf("records %+v; want one rejected record of stream 0 at %d", recs, arrival)
	}
	fault := recs[0].fault
	if fault == nil || fault.Reason != event.DecodeType || fault.Attr != "ts" {
		t.Fatalf("fault %+v; want reason DecodeType on the time attribute ts", fault)
	}
	at := func(ms int64) string { return time.UnixMilli(ms).UTC().Format("2006-01-02T15:04:05.000Z") }
	for what, text := range map[string]string{
		"the event's time": at(arrival + 3_600_001), "the arrival": at(arrival), "the limit": "1h0m0s",
	} {
		if !strings.Contains(fault.Msg, text) {
			t.Errorf("message %q does not name %s, %s", fault.Msg, what, text)
		}
	}
	if w.a.ing.counts[0].rejected != 1 || w.a.ing.stamp != arrival || w.a.ing.seq[0] != 0 || w.msgs != 0 {
		t.Errorf("rejected %d, stamp %d, seq %d, messages %d; want 1, %d, 0, 0", w.a.ing.counts[0].rejected,
			w.a.ing.stamp, w.a.ing.seq[0], w.msgs, arrival)
	}
}

// An event's date is judged against the raised stamp, the arrival its recording keeps: a wall clock that steps back
// two hours refuses nothing the earlier stamp admits.
func TestRouterJudgesAnEventsDateAgainstTheRaisedStamp(t *testing.T) {
	t.Parallel()
	const hourMs = 3_600_000
	w := newInPlaceRouter(t, 1)
	now := fixedStartMs + 2*hourMs
	w.r.cfg.Now = func() int64 { return now }
	w.rt.ingest(item{kind: iEvent, app: 0, ev: sourceEvent(0)}) // raises the stamp to two hours on
	now = fixedStartMs
	w.rt.ingest(item{kind: iEvent, app: 0, ev: sourceEvent(3 * hourMs)})
	if n, seq := w.a.ing.counts[0].rejected, w.a.ing.seq[0]; n != 0 || seq != 2 {
		t.Fatalf("an event at the limit past the raised stamp: rejected %d, seq %d; want 0 and 2 (admitted)", n, seq)
	}
	w.rt.ingest(item{kind: iEvent, app: 0, ev: sourceEvent(3*hourMs + 1)})
	if n, seq := w.a.ing.counts[0].rejected, w.a.ing.seq[0]; n != 1 || seq != 2 {
		t.Fatalf("1 ms past it: rejected %d, seq %d; want 1 and 2 (refused)", n, seq)
	}
}

// A stream stamped on arrival is dated by its arrival, whatever date its caller set, so it is never ahead.
func TestRouterNeverRefusesAnArrivalStreamsEventForItsDate(t *testing.T) {
	t.Parallel()
	w := newInPlaceRouter(t, event.ArrivalTime)
	for _, ts := range []int64{fixedStartMs + 366*24*3_600_000, math.MaxInt64} {
		ev := sourceEvent(0)
		ev.Ts = ts
		w.rt.ingest(item{kind: iEvent, app: 0, ev: ev})
	}
	if n, seq := w.a.ing.counts[0].rejected, w.a.ing.seq[0]; n != 0 || seq != 2 {
		t.Fatalf("two arrivals dated far ahead by their caller: rejected %d, seq %d; want 0 and 2", n, seq)
	}
}

// The judgement holds at the ends of int64, where the limit added to the arrival, or the arrival taken from the event's
// time, does not fit one.
func TestRouterJudgesTheLargestEventTimesWithoutOverflow(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		ts, arrival int64
		refused     bool
	}{
		"the largest time, an ordinary arrival":      {math.MaxInt64, fixedStartMs, true},
		"the largest time, an arrival just before":   {math.MaxInt64, math.MaxInt64 - 1, false},
		"the largest time, an arrival over an hour":  {math.MaxInt64, math.MaxInt64 - 3_600_001, true},
		"the largest time, an arrival before 1970":   {math.MaxInt64, -1, true},
		"the smallest time, an ordinary arrival":     {math.MinInt64, fixedStartMs, false},
		"the smallest time, the largest arrival":     {math.MinInt64, math.MaxInt64, false},
		"the last recordable time, an arrival today": {253_402_300_799_999, fixedStartMs, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newInPlaceRouter(t, 1)
			w.rt.stamp = math.MinInt64
			w.r.cfg.Now = func() int64 { return c.arrival }
			ev := sourceEvent(0)
			ev.Ts, ev.Values[1].T = c.ts, c.ts
			w.rt.ingest(item{kind: iEvent, app: 0, ev: ev})
			if refused := w.a.ing.counts[0].rejected == 1; refused != c.refused {
				t.Fatalf("refused %v; want %v", refused, c.refused)
			}
		})
	}
}
