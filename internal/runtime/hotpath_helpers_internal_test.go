package runtime

// The hot path's bench world, shared by hotpath_bench_internal_test.go's benchmarks and
// hotpath_allocs_internal_test.go's allocation pins: the world's names and bodies stay fixed, since
// gate/bench/compare.py compares the benchmarks built before and after a change by name. Prefix: hp.

import (
	"math"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
)

// hpQuiet is an on-arrival body that emits nothing.
type hpQuiet struct{ partition.TimerFree }

func (*hpQuiet) NewState(*partition.Instance) partition.OpState { return cgState{} }
func (*hpQuiet) OnEvent(*partition.Instance, event.Event)       {}

// hpEcho is an on-arrival body that emits each event on stream out (1), its values shared: the take→sink path with
// no allocation of the body's own.
type hpEcho struct {
	partition.TimerFree
	emit Emit
}

func (*hpEcho) NewState(*partition.Instance) partition.OpState { return cgState{} }
func (b *hpEcho) OnEvent(_ *partition.Instance, e event.Event) {
	b.emit(event.Event{StreamID: 1, Ts: e.Ts, Values: e.Values})
}

// hpApp is passThroughApp with its rule keyed by k (TTL 60 s); emitting picks hpEcho as its body, otherwise hpQuiet; sink is
// bound to out.
func hpApp(tb testing.TB, emitting bool, sink Sink) App {
	tb.Helper()
	app := passThroughApp(tb, sink)
	app.Rules[0].KeyAttrs, app.Rules[0].TTL = [][]int{{0}}, hpTTL
	app.Rules[0].NewBody = func(emit func(event.Event)) partition.Body {
		if emitting {
			return &hpEcho{emit: emit}
		}
		return &hpQuiet{}
	}
	return app
}

// hpKey is event i's key: ka to ke, in turn.
func hpKey(i int) string { return "k" + string(rune('a'+i%hpKeys)) }

// hpTs is event i's ts as RFC 3339 UTC with milliseconds.
func hpTs(i int) string {
	return time.UnixMilli(fixedStartMs + int64(i)).UTC().Format("2006-01-02T15:04:05.000Z07:00")
}

// hpPayload is event i as a JSON payload of stream s; rejected: k holds a number, which the decoder refuses.
func hpPayload(i int, rejected bool) []byte {
	k := strconv.Quote(hpKey(i))
	if rejected {
		k = strconv.Itoa(i)
	}
	return []byte(`{"k":` + k + `,"ts":"` + hpTs(i) + `"}`)
}

// hpPayloads is payloads from to from+n-1.
func hpPayloads(from, n int, rejected bool) [][]byte {
	ps := make([][]byte, n)
	for i := range n {
		ps[i] = hpPayload(from+i, rejected)
	}
	return ps
}

// hpWorld is one benchmark run's world.
type hpWorld struct {
	r    *Runtime
	outs *atomic.Int64 // the sink's calls
}

// hpStart starts the world's runtime on shards shards (recorded: with a Recorder that accepts every call), closed at
// the run's cleanup.
func hpStart(b *testing.B, shards int, recorded, emitting bool) *hpWorld {
	b.Helper()
	w := &hpWorld{outs: new(atomic.Int64)}
	app := hpApp(b, emitting, func(event.Event) error { w.outs.Add(1); return nil })
	if recorded {
		app.Recorder = acceptingRecorder{}
	}
	r, err := Start(Config{Shards: shards, Now: func() int64 { return fixedStartMs }}, []App{app})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := r.Close(ceilingCtx(b)); err != nil {
			b.Errorf("Close at cleanup: %v (state: every goroutine of the runtime stopped)", err)
		}
	})
	w.r = r
	return w
}

// assertRejectedAndEmitted takes the Stats cut that ends the timed region, stops the timer, and fails the run unless every event took
// its path: rejected of them refused by the boundary, none late, none a key error. emitted (when not -1) is the
// outputs the sink must have had once the app is drained (the drain runs untimed).
func (w *hpWorld) assertRejectedAndEmitted(b *testing.B, rejected int64, emitted int64) {
	b.Helper()
	ctx := ceilingCtx(b)
	st, err := w.r.Stats(ctx)
	b.StopTimer()
	if err != nil {
		b.Fatalf("Stats: %v", err)
	}
	s, rs := st.Streams[0][0], st.Rules[0][0]
	if s.Late != 0 || s.Rejected != rejected || s.AfterDrain != 0 || rs.KeyErrors != 0 || rs.Purged != 0 {
		b.Fatalf("stream s: %+v, rule %+v; want %d rejected and no late event, key error or purge", s, rs, rejected)
	}
	if emitted < 0 {
		return
	}
	if _, err := w.r.Drain(ctx, 0); err != nil {
		b.Fatalf("Drain: %v", err)
	}
	if got := w.outs.Load(); got != emitted {
		b.Fatalf("the sink had %d outputs after the drain; want %d, one per event", got, emitted)
	}
}

// hpKeyCase is one routeKey case: its attrs over hpKeyValues, and its exact allocations per call (the pin).
type hpKeyCase struct {
	name   string
	attrs  []int
	allocs float64
}

const (
	hpTTL  = 60_000 // the rule's TTL, ms: each key sees an event every 5 ms, which re-arms its TTL, so no key is purged
	hpKeys = 5      // resident keys
	hpWarm = 2_000  // warm events, before the timer starts
)

// hpEv is event i of stream s: key hpKey(i), ts fixedStartMs + i ms.
func hpEv(i int) event.Event {
	ts := fixedStartMs + int64(i)
	return event.Event{StreamID: 0, Ts: ts, Values: []event.Value{{Kind: event.TString, Str: hpKey(i)},
		{Kind: event.TTimestamp, T: ts}}}
}

// hpEvents is events from to from+n-1.
func hpEvents(from, n int) []event.Event {
	evs := make([]event.Event, n)
	for i := range n {
		evs[i] = hpEv(from + i)
	}
	return evs
}

// hpKeyValues is an event's values for routeKey's cases: k, ts and a float -0.0.
func hpKeyValues() []event.Value {
	return []event.Value{{Kind: event.TString, Str: "ka"}, {Kind: event.TTimestamp, T: fixedStartMs},
		{Kind: event.TFloat, F: math.Copysign(0, -1)}}
}

// hpKeyCases are BenchmarkRouteKey's cases, with the allocations TestRouteKeyAllocatesOnlyAMultiPartKeysRest pins: a key-less route's
// pseudo-key and a one-part key are values (0); a two-part key's Rest is fresh per event (1, ADR-0010 §4); a float
// zero part is +0.0 stored in the returned value (0).
func hpKeyCases() []hpKeyCase {
	return []hpKeyCase{
		{"keyless", nil, 0},
		{"one-part", []int{0}, 0},
		{"two-parts", []int{0, 1}, 1},
		{"float-zero", []int{2}, 0},
	}
}
