package playback_test

// Live equals replay: the same recording run live (runtime.Start, N shards, Config.Now popping the recording's arrival stamps, TickEvery 0)
// and in replay (NewDriverWithOutputs; and runtime.Sync directly) gives, per
// rule and key, the identical output sequence, equal stream-late counts, and equal RuleStats in every counter but
// OutboxHigh, with no panic in either. The construct-late count is compared but not exercised: no seed drops an event
// construct-late, and TestLiveEqualsReplay's coverage guard does not ask for one. Each rule has its own derived
// stream with the key projected into it, so an output names its rule and key. No stream here is `time arrival`:
// arrival stamping is pinned in recorder_test.go. Teeth: a planted body whose output depends on the shard
// that built it turns the comparison red for N > 1.

import (
	"context"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/playback"
	"github.com/vorsar/cep/internal/runtime"
)

// liveReplaySrc: A (nullable key k, divisor d), B (idle after 1 min), table T; Keyed (partitioned, rate-limited, can
// divide by zero, reads T), Global (key-less, rate-limited), Double (replaced by the buffered test double).
const liveReplaySrc = `language cep/0.1;

stream A (k string optional, v int, d int, ts timestamp)
  time ts watermark bounded 1 min;

stream B (k string, v int, ts timestamp)
  time ts watermark bounded 30 sec idle after 1 min;

table T (k string) primary key (k);

stream OK (k string optional, v int, ts timestamp); -- k can be null on A: optional (E-NULL-003)
stream OG (k string, v int, ts timestamp);
stream OD (k string, n int, ts timestamp);

rule Keyed
  intent 'Keyed, rate-limited, can divide by zero, reads a table.'
  partition by k of A ttl 5 min
  from A[v / d > 0 and k not in T]
  select k, v
  output first every 2 min
  insert into OK;

rule Global
  intent 'Key-less and rate-limited.'
  from B[v > 5]
  select k, v
  output first every 1 min
  insert into OG;

rule Double
  intent 'Replaced by the buffered test double.'
  partition by k of B ttl 3 min
  from B
  select k, v as n
  insert into OD;
`

const (
	eqA, eqB, eqOK, eqOG, eqOD = 0, 1, 2, 3, 4
)

// eqState is the double's per-key state: the timers it scheduled and has not seen fire.
type eqState struct{ timers []clock.Timer }

func (s *eqState) Walk(fn func(component, key string, state any)) { fn("op", "", len(s.timers)) }
func (s *eqState) Timers(dst []clock.Timer) []clock.Timer         { return append(dst, s.timers...) }

// eqDouble is a buffered test-double body: per released event a Completion at Ts + 20 s (Ref = Seq·10 + stream id,
// unique across A and B); on
// fire, one OD output (k, n = Ref + plant·shard·1000, ts = due).
type eqDouble struct {
	emit  func(event.Event)
	shard int64
	plant bool
}

func (b *eqDouble) NewState(*partition.Instance) partition.OpState { return &eqState{} }
func (b *eqDouble) OnEvent(in *partition.Instance, e event.Event) {
	tm := clock.Timer{Due: e.Ts + 20*ldSec, Kind: clock.Completion, Ref: e.Seq*10 + uint64(e.StreamID)}
	in.Clock.Schedule(tm.Due, tm.Kind, tm.Ref)
	st := in.Op.(*eqState)
	st.timers = append(st.timers, tm)
}
func (b *eqDouble) OnTimers(in *partition.Instance, fires []clock.Timer, _ any) {
	st := in.Op.(*eqState)
	for _, f := range fires {
		st.timers = slices.DeleteFunc(st.timers, func(x clock.Timer) bool { return x == f })
		n := int64(f.Ref)
		if b.plant {
			n += b.shard * 1000 // planted: the output depends on the shard that built the body
		}
		b.emit(event.Event{StreamID: eqOD, Ts: f.Due, Values: []event.Value{in.Key.First, {Kind: event.TInt, I: n}, {Kind: event.TTimestamp, T: f.Due}}})
	}
}
func (b *eqDouble) OnDiscard(*partition.Instance, []uint64) {}
func (b *eqDouble) OnPurge(*partition.Instance)             {}

// eqPlan builds liveReplaySrc and replaces rule Double with the buffered double reading A and B by k. NewBody numbers its
// bodies in call order: the runtime builds one per shard, shard by shard.
func eqPlan(t testing.TB, plant bool) *plan.App {
	t.Helper()
	p := buildProgram(t, "eq.cep", liveReplaySrc)
	var mu sync.Mutex
	n := int64(0)
	p.Rules[2] = plan.Rule{Name: "Double", Inputs: []int{eqA, eqB}, KeyAttrs: [][]int{{0}, {0}}, KeyTypes: []event.Type{event.TString}, TTL: 3 * ldMin,
		NewBody: func(emit func(event.Event)) partition.Body {
			mu.Lock()
			defer mu.Unlock()
			b := &eqDouble{emit: emit, shard: n, plant: plant}
			n++
			return b
		}}
	return p
}

// eqGenerate writes a recording: a header at 10:00, 40 records (events on A and B with arrival stamps that never
// go back, event times up to 90 s behind the arrival — some stream-late —, keys a–e and, on A, a null key; a
// divisor that is sometimes 0; puts and deletes on T; ticks), then a stop.
func eqGenerate(seed uint64) string { return eqGenerateDated(seed, false) }

// eqGenerateDated is eqGenerate, with one event in five dated up to 20 minutes past its arrival when ahead is set, as a
// source with a wrong clock dates it.
func eqGenerateDated(seed uint64, ahead bool) string {
	rng := rand.New(rand.NewPCG(seed, 0x5eed))
	keys := []string{"a", "b", "c", "d", "e"}
	lines := []string{fmt.Sprintf(`{"recording":{"start":%q}}`, rfc3339Millis(ldT0))}
	wall := ldT0
	date := func(behind int64) string {
		if ahead && rng.IntN(5) == 0 {
			return rfc3339Millis(wall + rng.Int64N(20*ldMin))
		}
		return rfc3339Millis(wall - rng.Int64N(behind))
	}
	for range 40 {
		wall += rng.Int64N(20 * ldSec)
		switch r := rng.IntN(100); {
		case r < 55:
			attrs := fmt.Sprintf(`"v":%d,"d":%d,"ts":%q`, rng.IntN(10), rng.IntN(4), date(90*ldSec))
			if rng.IntN(10) > 0 {
				attrs += fmt.Sprintf(`,"k":%q`, keys[rng.IntN(len(keys))])
			}
			lines = append(lines, fmt.Sprintf(`{"stream":"A","arrival":%q,"attrs":{%s}}`, rfc3339Millis(wall), attrs))
		case r < 88:
			lines = append(lines, fmt.Sprintf(`{"stream":"B","arrival":%q,"attrs":{"k":%q,"v":%d,"ts":%q}}`,
				rfc3339Millis(wall), keys[rng.IntN(len(keys))], rng.IntN(10), date(60*ldSec)))
		case r < 94:
			op := "put"
			if rng.IntN(2) == 0 {
				op = "delete"
			}
			lines = append(lines, fmt.Sprintf(`{"table":"T","op":%q,"row":{"k":%q}}`, op, keys[rng.IntN(len(keys))]))
		default:
			lines = append(lines, fmt.Sprintf(`{"tick":%q}`, rfc3339Millis(wall)))
		}
	}
	return ldLog(append(lines, `{"stop":true}`)...)
}

// eqResult is one run's outputs per "stream/key" and its counters.
type eqResult struct {
	out        map[string][]string
	lastOK     map[string]int64 // per key, the date of its last output on OK
	closer     int              // outputs on OK dated no more than Keyed's 2 minutes after their key's last one
	streamLate []int64
	rules      []runtime.RuleStats
}

func eqKey(e event.Event) string {
	k := e.Values[0]
	if k.Null {
		return fmt.Sprintf("s%d/<null>", e.StreamID)
	}
	return fmt.Sprintf("s%d/%s", e.StreamID, k.Str)
}

func eqRender(e event.Event) string { return fmt.Sprintf("@%s %v", rfc3339Millis(e.Ts), e.Values[1:]) }

func (r *eqResult) add(e event.Event) {
	k := eqKey(e)
	r.out[k] = append(r.out[k], eqRender(e))
	if e.StreamID == eqOK {
		if last, ok := r.lastOK[k]; ok && e.Ts <= last+2*ldMin {
			r.closer++
		}
		r.lastOK[k] = e.Ts
	}
}

func newEqResult() *eqResult {
	return &eqResult{out: map[string][]string{}, lastOK: map[string]int64{}}
}

// eqLive runs recs through runtime.Start with n shards and a sink on every derived stream. Config.Now hands out the
// recording's stamps, and a read of it more or less than once at Start and once per event is an error. Its sinks keep
// each output by stream and key, in the form eqSync and eqDriver give, and it returns its errors, so eqCompare names
// the seed: startLive does neither.
func eqLive(t testing.TB, p *plan.App, recs []playback.Record, n int) (*eqResult, error) {
	t.Helper()
	res := newEqResult()
	var mu sync.Mutex
	sink := func(e event.Event) error { mu.Lock(); res.add(e); mu.Unlock(); return nil }
	var sinks []runtime.SinkBinding
	for id := range p.Streams {
		if p.Streams[id].Derived {
			sinks = append(sinks, runtime.SinkBinding{Stream: id, Sink: sink})
		}
	}
	clk := newStampQueueClock(recs)
	r, err := runtime.Start(runtime.Config{Shards: n, Now: clk.now, TickEvery: 0}, []runtime.App{runtime.FromPlan(p, freshTables(t, p), sinks)})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	defer func() {
		if err := r.Close(ctx); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	if _, err := feedRecords(ctx, r, recs); err != nil {
		return nil, err
	}
	st, err := r.Stats(ctx)
	if err != nil {
		return nil, err
	}
	if err := clk.misread(); err != nil {
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()
	res.streamLate, res.rules = lateRow(st.Streams[0]), st.Rules[0]
	return res, nil
}

// eqSync replays recs through runtime.Sync directly (recording mode from the header's start): every counter.
func eqSync(t testing.TB, p *plan.App, recs []playback.Record) *eqResult {
	t.Helper()
	res := newEqResult()
	var s *runtime.Sync
	for _, rec := range recs {
		switch rec.Kind {
		case playback.RecHeader:
			var err error
			if s, err = runtime.NewSync(runtime.FromPlan(p, freshTables(t, p), nil), rec.Time, false, res.add); err != nil {
				t.Fatalf("NewSync: %v", err)
			}
		case playback.RecEvent:
			e := rec.Event
			stepSyncEvent(s, &e, rec.Arrival)
		case playback.RecTable:
			op := runtime.TablePut
			if rec.Op == playback.OpDelete {
				op = runtime.TableDelete
			}
			if err := s.TableWrite(rec.Table, op, [][]event.Value{rec.Row}); err != nil {
				t.Fatalf("line %d: Sync.TableWrite: %v", rec.Line, err)
			}
		case playback.RecTick:
			s.Tick(rec.Time)
		case playback.RecStop:
			s.Drain()
		}
	}
	st := s.Stats()
	res.streamLate, res.rules = lateRow(st.Streams[0]), st.Rules[0]
	return res
}

// eqDriver replays log through NewDriverWithOutputs: the outputs and the stream-late steps per stream.
func eqDriver(t testing.TB, p *plan.App, log string) *eqResult {
	t.Helper()
	res := newEqResult()
	res.streamLate = make([]int64, len(p.Streams))
	outs, steps := replayWithLines(t, p, log)
	for _, o := range outs {
		res.add(o.Ev)
	}
	for _, s := range steps {
		if s.Kind == playback.StepStreamLate {
			res.streamLate[s.Event.StreamID]++
		}
	}
	return res
}

// eqDiff names the first difference between two runs ("" when equal): per stream/key sequences (equal sequences
// for every key make the multisets equal), then the counters when both runs have them. A panic is a difference even
// when both runs have it: the outputs it loses are missing from both, so the sequences alone would hide it.
func eqDiff(a, b *eqResult, counters bool) string {
	keys := map[string]bool{}
	for k := range a.out {
		keys[k] = true
	}
	for k := range b.out {
		keys[k] = true
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	for _, k := range sorted {
		if !slices.Equal(a.out[k], b.out[k]) {
			return fmt.Sprintf("%s: %v vs %v", k, a.out[k], b.out[k])
		}
	}
	if !slices.Equal(a.streamLate, b.streamLate) {
		return fmt.Sprintf("stream-late %v vs %v", a.streamLate, b.streamLate)
	}
	if counters {
		if len(a.rules) != len(b.rules) {
			return fmt.Sprintf("counters of %d rules vs %d", len(a.rules), len(b.rules))
		}
		for i := range a.rules {
			x, y := a.rules[i], b.rules[i]
			x.OutboxHigh, y.OutboxHigh = 0, 0 // one message's outputs on one shard: it depends on the shard count
			if x != y || x.Panics != 0 {
				return fmt.Sprintf("rule %d: %+v vs %+v; want equal, with no panic", i, x, y)
			}
		}
	}
	return ""
}

// TestEveryCounterIsCompared: eqDiff reports a difference in each counter of a rule's RuleStats, whichever side has the
// larger one, a rule whose counters one side lacks, and a panic that both sides have, since a panic can lose the same
// outputs in both runs. OutboxHigh alone may differ: it is one shard's mark, so it depends on the shard count.
func TestEveryCounterIsCompared(t *testing.T) {
	t.Parallel()
	run := func(rs runtime.RuleStats) *eqResult {
		res := newEqResult()
		res.rules = []runtime.RuleStats{{Purged: 1}, rs}
		return res
	}
	for f := range reflect.TypeFor[runtime.RuleStats]().Fields() {
		var one runtime.RuleStats
		reflect.ValueOf(&one).Elem().FieldByIndex(f.Index).SetInt(1)
		zero := runtime.RuleStats{}
		wantDiff := f.Name != "OutboxHigh"
		if d := eqDiff(run(one), run(zero), true); (d != "") != wantDiff {
			t.Errorf("%s is 1 in the first run and 0 in the second: eqDiff = %q; want a difference: %v", f.Name, d, wantDiff)
		}
		if d := eqDiff(run(zero), run(one), true); (d != "") != wantDiff {
			t.Errorf("%s is 0 in the first run and 1 in the second: eqDiff = %q; want a difference: %v", f.Name, d, wantDiff)
		}
		wantBoth := f.Name == "Panics"
		if d := eqDiff(run(one), run(one), true); (d != "") != wantBoth {
			t.Errorf("%s is 1 in both runs: eqDiff = %q; want a difference: %v", f.Name, d, wantBoth)
		}
	}
	two, one := run(runtime.RuleStats{}), newEqResult()
	one.rules = two.rules[:1]
	if eqDiff(two, one, true) == "" || eqDiff(one, two, true) == "" {
		t.Error("one run has the counters of two rules and the other of one: eqDiff reports no difference")
	}
}

// derivedFirstSrc declares its derived streams around liveReplaySrc's sources, so their ids are 0 and 3.
const derivedFirstSrc = `language cep/0.1;

stream OA (k string optional, v int, ts timestamp);

stream A (k string optional, v int, d int, ts timestamp)
  time ts watermark bounded 1 min;

stream B (k string, v int, ts timestamp)
  time ts watermark bounded 30 sec idle after 1 min;

stream OB (k string, v int, ts timestamp);

table T (k string) primary key (k);

rule FromA
  intent 'Passes every event of A.'
  from A
  select k, v
  insert into OA;

rule FromB
  intent 'Passes every event of B.'
  from B
  select k, v
  insert into OB;
`

// TestLiveRunHasASinkOnEveryDerivedStream: a live run's outputs on every derived stream are compared, whatever the
// stream's id is.
func TestLiveRunHasASinkOnEveryDerivedStream(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "derived-first.cep", derivedFirstSrc)
	recs := readAllRecords(t, p, eqGenerate(1))
	live, err := eqLive(t, p, recs, 2)
	if err != nil {
		t.Fatalf("live: %v", err)
	}
	if d := eqDiff(live, eqSync(t, p, recs), true); d != "" {
		t.Errorf("live vs Sync: %s", d)
	}
	streams := map[string]bool{}
	for k := range live.out {
		id, _, _ := strings.Cut(k, "/")
		streams[id] = true
	}
	if !streams["s0"] || !streams["s3"] || len(streams) != 2 {
		t.Errorf("the live run has outputs on %v; want s0 and s3", streams)
	}
}

// eqCompare runs one seed live with n shards and in both replays; it returns the first difference, or "".
func eqCompare(t testing.TB, seed uint64, n int, plant bool) (diff, log string) {
	t.Helper()
	log = eqGenerateDated(seed, seed%2 == 1)
	recs := readAllRecords(t, buildProgram(t, "eq.cep", liveReplaySrc), log)
	live, err := eqLive(t, eqPlan(t, plant), recs, n)
	if err != nil {
		t.Fatalf("seed %d, %d shards: live: %v\nrecording:\n%s", seed, n, err, log)
	}
	if d := eqDiff(live, eqSync(t, eqPlan(t, plant), recs), true); d != "" {
		return "live vs Sync: " + d, log
	}
	if d := eqDiff(live, eqDriver(t, eqPlan(t, plant), log), false); d != "" {
		return "live vs NewDriverWithOutputs: " + d, log
	}
	return "", log
}

// TestLiveEqualsReplay: 200 seeds × N ∈ {1, 2, 4, 7}, every second log with events dated ahead. Over all seeds the
// recordings must exercise what the comparison is about: every rule emits, the rate limits suppress, the division
// errors, a key is null, an event is stream-late, an event is dated ahead of its arrival, a key purges, and an arrival
// decides for a rate limit: by dates alone, no output could follow its key's last one by the interval or less.
func TestLiveEqualsReplay(t *testing.T) {
	t.Parallel()
	var total runtime.RuleStats
	var late, ahead int64
	closer := 0
	outs := map[int]int{}
	for seed := range uint64(200) {
		for _, n := range []int{1, 2, 4, 7} {
			if d, log := eqCompare(t, seed, n, false); d != "" {
				t.Fatalf("seed %d, %d shards: %s\nrecording:\n%s", seed, n, d, log)
			}
		}
		recs := readAllRecords(t, buildProgram(t, "eq.cep", liveReplaySrc), eqGenerateDated(seed, seed%2 == 1))
		for i := range recs {
			if recs[i].Kind == playback.RecEvent && recs[i].Event.Ts > recs[i].Arrival {
				ahead++
			}
		}
		res := eqSync(t, eqPlan(t, false), recs)
		for _, rs := range res.rules {
			total.Suppressed += rs.Suppressed
			total.Errored += rs.Errored
			total.KeyErrors += rs.KeyErrors
			total.Purged += rs.Purged
		}
		for _, x := range res.streamLate {
			late += x
		}
		closer += res.closer
		for k, v := range res.out {
			outs[int(k[1]-'0')] += len(v)
		}
	}
	if total.Suppressed == 0 || total.Errored == 0 || total.KeyErrors == 0 || total.Purged == 0 || late == 0 || ahead == 0 || closer == 0 || outs[eqOK] == 0 || outs[eqOG] == 0 || outs[eqOD] == 0 {
		t.Errorf("the generator does not exercise the comparison: totals %+v, stream-late %d, dated ahead %d, decided by an arrival %d, outputs per stream %v", total, late, ahead, closer, outs)
	}
}

// eqStalled runs recs live with the clock standing at each record's own time as it is handed in, and with sinks that
// hang until all of them are: once a sink holds an output and its queue of one another, the router waits with the next,
// and what follows waits in the intake. The clock is ten minutes on when the sinks let go.
func eqStalled(t testing.TB, recs []playback.Record, n int) *eqResult {
	t.Helper()
	res, letGo := newEqResult(), make(chan struct{})
	open := sync.OnceFunc(func() { close(letGo) })
	defer open()
	var mu sync.Mutex
	sink := func(e event.Event) error { <-letGo; mu.Lock(); res.add(e); mu.Unlock(); return nil }
	var now atomic.Int64
	now.Store(recs[0].Time)
	p := eqPlan(t, false)
	r, err := runtime.Start(runtime.Config{Shards: n, SinkQueue: 1, Now: now.Load}, []runtime.App{runtime.FromPlan(p, freshTables(t, p),
		[]runtime.SinkBinding{{Stream: eqOK, Sink: sink}, {Stream: eqOG, Sink: sink}, {Stream: eqOD, Sink: sink}})})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	defer func() {
		open()
		if err := r.Close(ctx); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	for _, rec := range recs {
		switch rec.Kind {
		case playback.RecEvent:
			now.Store(rec.Arrival)
		case playback.RecTick:
			now.Store(rec.Time)
		case playback.RecStop:
			now.Add(10 * ldMin)
			open()
		}
		if _, err := feedRecords(ctx, r, []playback.Record{rec}); err != nil {
			t.Fatal(err)
		}
	}
	st, err := r.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	res.streamLate, res.rules = lateRow(st.Streams[0]), st.Rules[0]
	return res
}

// TestLiveEqualsReplayAcrossAStall: 40 logs, handed in while the sinks hang, give their replay's outputs and counters:
// what waits in a stalled engine keeps the times it was handed in at. The logs' table writes are left out, since one
// returns only once the router has applied it.
func TestLiveEqualsReplayAcrossAStall(t *testing.T) {
	t.Parallel()
	for seed := range uint64(40) {
		log := eqGenerateDated(seed, seed%2 == 1)
		recs := slices.DeleteFunc(readAllRecords(t, buildProgram(t, "eq.cep", liveReplaySrc), log),
			func(r playback.Record) bool { return r.Kind == playback.RecTable })
		for _, n := range []int{1, 4} {
			if d := eqDiff(eqStalled(t, recs, n), eqSync(t, eqPlan(t, false), recs), true); d != "" {
				t.Fatalf("seed %d, %d shards: stalled live vs Sync: %s\nrecording:\n%s", seed, n, d, log)
			}
		}
	}
}

// TestLiveEqualsReplayCatchesAShardDependentBody: the planted shard-dependent body makes the comparison fail for every N > 1 within
// the first 20 seeds, and never for N = 1 (one shard: the replay's).
func TestLiveEqualsReplayCatchesAShardDependentBody(t *testing.T) {
	t.Parallel()
	for _, n := range []int{1, 2, 4, 7} {
		caught := false
		for seed := range uint64(20) {
			if d, _ := eqCompare(t, seed, n, true); d != "" {
				if n == 1 {
					t.Errorf("seed %d, 1 shard: the plant differs on one shard: %s", seed, d)
				}
				caught = true
				break
			}
		}
		if n > 1 && !caught {
			t.Errorf("%d shards: the planted shard-dependent body was not caught in 20 seeds", n)
		}
	}
}
