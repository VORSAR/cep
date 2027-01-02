package runtime

// The hot path's bench world, shared by hotpath_bench_internal_test.go's benchmarks and
// hotpath_allocs_internal_test.go's allocation pins: the world's names and bodies stay fixed, since
// gate/bench/compare.py compares the benchmarks built before and after a change by name. Prefix: hp.

import (
	"fmt"
	"math"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
)

// hpQuiet is an on-arrival body that emits nothing and counts its events. Each shard has one of its own, so the count
// is a plain field: a Stats cut, which every shard answers behind the events before it, makes it the benchmark's to
// read.
type hpQuiet struct {
	partition.TimerFree
	seen int64
}

func (*hpQuiet) NewState(*partition.Instance) partition.OpState { return cgState{} }
func (b *hpQuiet) OnEvent(*partition.Instance, event.Event)     { b.seen++ }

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

// hpApp is passThroughApp with its rule keyed by k (TTL 60 s); emitting picks hpEcho as its body, otherwise a hpQuiet
// that made is told of; sink is bound to out.
func hpApp(tb testing.TB, emitting bool, made func(*hpQuiet), sink Sink) App {
	tb.Helper()
	app := passThroughApp(tb, sink)
	app.Rules[0].KeyAttrs, app.Rules[0].TTL = [][]int{{0}}, hpTTL
	app.Rules[0].NewBody = func(emit func(event.Event)) partition.Body {
		if emitting {
			return &hpEcho{emit: emit}
		}
		body := &hpQuiet{}
		made(body)
		return body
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
	return hpObject(k, i)
}

// hpObject is the JSON payload of stream s with k as its key's JSON text, dated event i's ts.
func hpObject(k string, i int) []byte { return []byte(`{"k":` + k + `,"ts":"` + hpTs(i) + `"}`) }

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
	r       *Runtime
	outs    *atomic.Int64 // the sink's calls
	events  int64         // the events handed in, warm ones too: the boundary refuses each, or a quiet body must see it
	batches int64         // the batch ends handed in, each of which the router must have counted

	mu    sync.Mutex
	quiet []*hpQuiet // the quiet bodies, one to a shard

	clockReads atomic.Int64 // of a world with a ticker: one for each event handed in and one for each tick
}

// addQuiet takes a quiet body as its shard makes it.
func (w *hpWorld) addQuiet(body *hpQuiet) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.quiet = append(w.quiet, body)
}

// seen is the events that the quiet bodies have had. It is read behind a Stats cut.
func (w *hpWorld) seen() int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	var n int64
	for _, body := range w.quiet {
		n += body.seen
	}
	return n
}

// now is the clock of a world with a ticker: fixedNow, which counts its reads.
func (w *hpWorld) now() int64 {
	w.clockReads.Add(1)
	return fixedNow()
}

// hpStart starts the world's runtime on shards shards (recorded: with a Recorder that accepts every call), closed at
// the run's cleanup.
func hpStart(b *testing.B, shards int, recorded, emitting bool) *hpWorld {
	b.Helper()
	return hpStartWith(b, Config{Shards: shards}, recorded, emitting)
}

// hpStartWith is hpStart on a configuration of the benchmark's own; its clock is the world's, whatever cfg.Now says.
func hpStartWith(b *testing.B, cfg Config, recorded, emitting bool) *hpWorld {
	b.Helper()
	w := &hpWorld{outs: new(atomic.Int64)}
	cfg.Now = fixedNow
	if cfg.TickEvery > 0 {
		cfg.Now = w.now
	}
	app := hpApp(b, emitting, w.addQuiet, func(event.Event) error { w.outs.Add(1); return nil })
	if recorded {
		app.Recorder = acceptingRecorder{}
	}
	r, err := Start(cfg, []App{app})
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
// its path: rejected of them refused by the boundary, none late, none a key error, and every batch end counted. emitted
// (when not -1) is the outputs the sink must have had once the app is drained (the drain runs untimed).
func (w *hpWorld) assertRejectedAndEmitted(b *testing.B, rejected int64, emitted int64) {
	b.Helper()
	ctx := ceilingCtx(b)
	st, err := w.r.Stats(ctx)
	b.StopTimer()
	if err != nil {
		b.Fatalf("Stats: %v", err)
	}
	s, rs := st.Streams[0][0], st.Rules[0][0]
	if s.Late != 0 || s.Rejected != rejected || s.AfterDrain != 0 || rs.KeyErrors != 0 || rs.Purged != 0 ||
		s.Batches != w.batches {
		b.Fatalf("stream s: %+v, rule %+v; want %d rejected, %d batch ends and no late event, key error or purge", s, rs,
			rejected, w.batches)
	}
	if got, want := w.seen(), w.events-rejected; emitted < 0 && got != want {
		b.Fatalf("the rule's bodies had %d events; want %d, every event handed in and not refused", got, want)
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

// startTimer starts the timed region once the engine is done with the warm inputs: a Stats cut waits for the router and
// every shard to have had them, or their rest would count as the timed inputs' time and bytes.
func (w *hpWorld) startTimer(b *testing.B) {
	b.Helper()
	if _, err := w.r.Stats(ceilingCtx(b)); err != nil {
		b.Fatalf("Stats after the warm inputs: %v", err)
	}
	w.clockReads.Store(0)
	b.ResetTimer()
}

// reportTicks adds the run's ticks per event to its result, and fails a run of hpTickedRun or longer that had none.
// reads is the clock's reads from the timer's start to the last send's return: one is each of the b.N events', the rest
// are the ticker's. It reads the clock for a tick only once the router has answered the one before, so a second read
// says that a tick was handled. It is called once the timer has stopped.
func reportTicks(b *testing.B, reads int64) {
	b.Helper()
	ticks := reads - int64(b.N)
	b.ReportMetric(float64(ticks)/float64(b.N), "ticks/op")
	if b.Elapsed() >= hpTickedRun && ticks < 2 {
		b.Fatalf("%d ticks in %v beside %d events; want 2 at least: the run measured a runtime without ticks", ticks,
			b.Elapsed(), b.N)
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
	// hpTickEvery is the ticking world's interval, short beside the time a tick waits in the full intake behind the
	// events there: so the intake always holds a tick or is about to, one to about a thousand events
	hpTickEvery = 100 * time.Microsecond
	// hpTickedRun is how long a run must be for its ticks to be judged: some fifty times what a tick takes with its
	// interval and its wait in the full intake. A shorter run, as the benchmark's first ones are, can have none.
	hpTickedRun = 50 * time.Millisecond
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

// hpEventsOfOneDate is one event per resident key, each dated event hpWarm's ts, for senders that run side by side: see
// BenchmarkSendPathParallel. They share the events, whose values nobody changes.
func hpEventsOfOneDate() []event.Event {
	evs := hpEvents(hpWarm, hpKeys)
	for i := range evs {
		evs[i].Ts, evs[i].Values[1].T = evs[0].Ts, evs[0].Ts
	}
	return evs
}

// hpPayloadsOfOneDate is hpEventsOfOneDate's events as JSON payloads.
func hpPayloadsOfOneDate() [][]byte {
	ps := make([][]byte, hpKeys)
	for i := range ps {
		ps[i] = hpObject(strconv.Quote(hpKey(hpWarm+i)), hpWarm)
	}
	return ps
}

// hpBatchIDs is the ids of batch ends from to from+n-1, all of one length.
func hpBatchIDs(from, n int) []string {
	ids := make([]string, n)
	for i := range n {
		ids[i] = fmt.Sprintf("batch-%010d", from+i)
	}
	return ids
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
