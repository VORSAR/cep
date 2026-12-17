package runtime

// The router's intake dispatch (router_intake.go), driven in place: a built runtime (no goroutines), its router, and
// ingest called on the test goroutine with each item kind. Internal: the router's state (drained, quiet, removing, the
// counters) is unexported, and several of these branches are reachable live only by a caller racing a Drain or a Remove.

import (
	"errors"
	"testing"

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
