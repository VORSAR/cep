package runtime_test

// The shard step (apply → walk → offers → walk; the on-arrival path), Sync (the live runtime's steps on one shard, on
// the caller's goroutine), RuleStats' counters taken from each body's plan.Counted, and FromPlan.
// Helpers are helpers_test.go's (rt*); syncNew turns a panic in NewSync into a failure naming the call.

import (
	"errors"
	"fmt"
	"reflect"
	goruntime "runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/runtime"
)

// syncNew is runtime.NewSync, a panic or an error failing the test.
func syncNew(t testing.TB, app runtime.App, start int64, virtual bool, out func(event.Event)) *runtime.Sync {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("runtime.NewSync panicked: %v", r)
		}
	}()
	s, err := runtime.NewSync(app, start, virtual, out)
	if err != nil {
		t.Fatalf("NewSync: %v", err)
	}
	return s
}

// syncEvent is one Sync event step on a copy of e, stamped with arrival.
func syncEvent(s *runtime.Sync, e event.Event, arrival int64) (bool, []clock.WMAdvance) {
	return s.Event(&e, arrival, event.Decoded{})
}

// syncApp: S (source, an event-time schema with k and ts; delay d), then the derived streams OA (an on-arrival rule's
// outputs) and OB (a buffered rule's timer outputs). Rule A: on arrival, keyed by k, TTL ttl, emits one OA event
// per event (k, its Seq). Rule B: buffered, keyed by k, TTL ttl, a Completion at Ts + 10 s per release, emitting
// one OB event (k, the timer's Ref) when it fires.
func syncApp(t testing.TB, d, ttl int64, log, births *rtLog) runtime.App {
	t.Helper()
	k := rtAttr("k", event.TString)
	n := rtAttr("n", event.TInt)
	return runtime.App{
		Streams: []clock.StreamSpec{rtSrc("S", d), rtDerived("OA"), rtDerived("OB")},
		Schemas: []event.Schema{rtSchema(t, "S", k), rtSchema(t, "OA", k, n), rtSchema(t, "OB", k, n)},
		Rules: []runtime.Rule{
			{Name: "A", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: ttl, OnArrival: true,
				NewBody: rtBodies(rtBody{rule: "A", log: log, births: births, onEvent: func(b *rtBody, in *partition.Instance, e event.Event) {
					b.emit(rtEv(1, e.Ts, in.Key.First, rtInt(int64(e.Seq))))
				}})},
			{Name: "B", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: ttl,
				NewBody: rtBodies(rtBody{rule: "B", sched: func(e event.Event, n uint64) []clock.Timer {
					return []clock.Timer{{Due: e.Ts + 10*rtSec, Kind: clock.Completion, Ref: e.Seq}}
				}, onTimers: func(b *rtBody, in *partition.Instance, fires []clock.Timer, tables any) {
					for _, f := range fires {
						b.emit(rtEv(2, f.Due, in.Key.First, rtInt(int64(f.Ref))))
					}
				}})},
		},
	}
}

// TestShardStepWalksBeforeOffers: the shard step is apply → walk → offers → walk. Rule A (on arrival, TTL 1 min, S's
// delay 0): a@0 reaches the body at its own step; then a@2 min arrives: its advance moves the clock to 2 min, past a's
// TTL due (1 min), so the first walk purges a BEFORE the offer, and a@2 min starts a fresh instance (a second birth,
// Purged 1). Were the offers made before a single walk, a@2 min would land in the old instance and re-arm its TTL: no
// purge. Live, with 1 and 3 shards; Stats is the barrier (it passes every shard).
func TestShardStepWalksBeforeOffers(t *testing.T) {
	t.Parallel()
	for _, shards := range []int{1, 3} {
		log, births := newRTLog(), newRTLog()
		app := syncApp(t, 0, 60*rtSec, log, births)
		app.Rules = app.Rules[:1]
		ctx := rtCeiling(t)
		r := rtStart(t, runtime.Config{Shards: shards}, app)
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(0), rtStr("a")))
		rtStats(t, ctx, r)
		if got := log.get("A/a"); !rtEqual(got, []string{"ev s0#1 @0"}) {
			t.Fatalf("shards %d: after a@0, A/a saw %v; want [ev s0#1 @0] at its own step", shards, got)
		}
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(120), rtStr("a")))
		st := rtStats(t, ctx, r)
		if got := log.get("A/a"); !rtEqual(got, []string{"ev s0#1 @0", "purge", "ev s0#2 @120000"}) {
			t.Errorf("shards %d: A/a saw %v; want the purge before a@2 min (walk before offers)", shards, got)
		}
		if got := births.get("A/a"); len(got) != 2 {
			t.Errorf("shards %d: births %v, want 2 (a@2 min starts a fresh instance)", shards, got)
		}
		if rs := st.Rules[0][0]; rs.Purged != 1 || rs.ConstructLate != 0 {
			t.Errorf("shards %d: rule stats %+v, want Purged 1, ConstructLate 0", shards, rs)
		}
	}
}

// TestSyncStartsNoGoroutine: Sync runs every step on the caller's goroutine and starts none; an output reaches out
// during the step that emits it. Not parallel: the goroutine count is the process's, and the paused parallel tests hold
// theirs still. A goroutine Sync started would be counted at once; the bounded loop only lets goroutines of earlier
// tests finish exiting (time breaks the hang only).
func TestSyncStartsNoGoroutine(t *testing.T) {
	before := goruntime.NumGoroutine()
	var outs []event.Event
	s := syncNew(t, syncApp(t, 0, 60*rtSec, nil, nil), rtT0, false, func(e event.Event) { outs = append(outs, e) })
	if _, _ = syncEvent(s, rtEv(0, rtAt(0), rtStr("a")), rtAt(0)); len(outs) != 1 {
		t.Fatalf("%d outputs after a's step, want 1: rule A emits during its own step", len(outs))
	}
	syncEvent(s, rtEv(0, rtAt(20), rtStr("b")), rtAt(20)) // releases a@0 to B: its timer at 10 s fires at clock 20 s
	s.Tick(rtAt(30))
	s.Drain()
	after := goruntime.NumGoroutine()
	deadline := time.Now().Add(10 * time.Second)
	for after > before && time.Now().Before(deadline) {
		goruntime.Gosched()
		after = goruntime.NumGoroutine()
	}
	if after > before {
		t.Errorf("%d goroutines after Sync's steps, %d before: Sync started goroutines; want none: Sync runs on the caller's goroutine", after, before)
	}
}

type syncIn struct {
	ev      event.Event
	arrival int64
}

// TestSyncMatchesLiveOneShard: Sync is the live runtime's steps on one shard, so the same input gives the same outputs,
// per derived stream in order, and the same counters as runtime.Start with Shards 1. The input has out-of-order and
// stream-late events (S's delay 10 s), two keys, and purges (TTL 30 s).
func TestSyncMatchesLiveOneShard(t *testing.T) {
	t.Parallel()
	in := []syncIn{
		{rtEv(0, rtAt(0), rtStr("a")), rtAt(0)},
		{rtEv(0, rtAt(5), rtStr("b")), rtAt(5)},
		{rtEv(0, rtAt(2), rtStr("a")), rtAt(6)},
		{rtEv(0, rtAt(30), rtStr("b")), rtAt(30)},
		{rtEv(0, rtAt(1), rtStr("a")), rtAt(31)}, // stream-late: 1 s < 30 s − 10 s
		{rtEv(0, rtAt(25), rtStr("a")), rtAt(32)},
		{rtEv(0, rtAt(100), rtStr("c")), rtAt(100)}, // the clock to 90 s: purges a and b
		{rtEv(0, rtAt(101), rtStr("a")), rtAt(101)},
	}
	// Live.
	var mu sync.Mutex
	stamps := []int64{rtT0}
	for _, x := range in {
		stamps = append(stamps, x.arrival)
	}
	now := func() int64 {
		mu.Lock()
		defer mu.Unlock()
		if len(stamps) == 0 {
			t.Error("Config.Now read more than once at Start and once per event")
			return rtT0
		}
		v := stamps[0]
		stamps = stamps[1:]
		return v
	}
	live := map[int][]event.Event{}
	var lmu sync.Mutex
	sink := func(e event.Event) error {
		lmu.Lock()
		live[e.StreamID] = append(live[e.StreamID], e)
		lmu.Unlock()
		return nil
	}
	lapp := syncApp(t, 10*rtSec, 30*rtSec, nil, nil)
	lapp.Sinks = []runtime.SinkBinding{{Stream: 1, Sink: sink}, {Stream: 2, Sink: sink}}
	ctx := rtCeiling(t)
	r := rtStart(t, runtime.Config{Shards: 1, Now: now}, lapp)
	for _, x := range in {
		rtSend(t, ctx, r, 0, x.ev)
	}
	lres := rtDrain(t, ctx, r, 0)
	lst := rtStats(t, ctx, r)
	// Replay.
	replay := map[int][]event.Event{}
	s := syncNew(t, syncApp(t, 10*rtSec, 30*rtSec, nil, nil), rtT0, false, func(e event.Event) { replay[e.StreamID] = append(replay[e.StreamID], e) })
	for _, x := range in {
		syncEvent(s, x.ev, x.arrival)
	}
	_, sres := s.Drain()
	sst := s.Stats()
	for _, sid := range []int{1, 2} {
		if !slices.EqualFunc(live[sid], replay[sid], syncSameOut) {
			t.Errorf("stream %d: live %v\nreplay %v", sid, live[sid], replay[sid])
		}
	}
	if len(live[1]) == 0 || len(live[2]) == 0 {
		t.Errorf("the input exercises neither rule: live %v", live)
	}
	if lres.Pending != sres.Pending /* DrainResult holds a slice: compare the counter */ {
		t.Errorf("drain: live %+v, replay %+v", lres, sres)
	}
	if !slices.Equal(rtLate(lst.Streams[0]), rtLate(sst.Streams[0])) || lst.Streams[0][0].Late != 1 {
		t.Errorf("StreamLate: live %v, replay %v; want [1 0 0] both", rtLate(lst.Streams[0]), rtLate(sst.Streams[0]))
	}
	if !slices.Equal(lst.Rules[0], sst.Rules[0]) {
		t.Errorf("rule stats: live %+v, replay %+v", lst.Rules[0], sst.Rules[0])
	}
}

func syncSameOut(a, b event.Event) bool {
	return a.StreamID == b.StreamID && a.Ts == b.Ts && slices.Equal(a.Values, b.Values)
}

// countedBody is a body that reports fixed plan.Stats, a number of its own in each field.
type countedBody struct{ rtBody }

func (countedBody) Stats() plan.Stats {
	return plan.Stats{Suppressed: 3, Errored: 2, FailedOutputs: 5, MatchesHigh: 7, MatchesSkipped: 11}
}

// TestRuleStatsSumEachBodysCountedStats: RuleStats takes each counter of each body's plan.Counted. There is one body per
// shard: with 2 shards every counter is doubled but MatchesHigh, the largest of one key, and Sync (one shard) gives the
// body's own numbers.
func TestRuleStatsSumEachBodysCountedStats(t *testing.T) {
	t.Parallel()
	app := syncApp(t, 0, 60*rtSec, nil, nil)
	app.Rules = app.Rules[:1]
	app.Rules[0].NewBody = func(emit runtime.Emit) partition.Body { return &countedBody{rtBody{rule: "A", emit: emit}} }
	ctx := rtCeiling(t)
	r := rtStart(t, runtime.Config{Shards: 2}, app)
	want := runtime.RuleStats{Suppressed: 6, Errored: 4, FailedOutputs: 10, MatchesHigh: 7, MatchesSkipped: 22}
	if rs := rtStats(t, ctx, r).Rules[0][0]; rs != want {
		t.Errorf("live, 2 shards: %+v; want %+v", rs, want)
	}
	s := syncNew(t, app, rtT0, false, func(event.Event) {})
	want = runtime.RuleStats{Suppressed: 3, Errored: 2, FailedOutputs: 5, MatchesHigh: 7, MatchesSkipped: 11}
	if rs := s.Stats().Rules[0][0]; rs != want {
		t.Errorf("Sync: %+v; want %+v", rs, want)
	}
}

// TestFromPlanMapsStreamsRulesAndSinks: FromPlan maps plan.App onto runtime.App: per stream its spec (name, bound, idleness, derived) and
// schema; per rule its routing, TTL, OnArrival and body; the tables and sinks as given.
func TestFromPlanMapsStreamsRulesAndSinks(t *testing.T) {
	t.Parallel()
	sch := rtSchema(t, "S", rtAttr("k", event.TString))
	osch := rtSchema(t, "O", rtAttr("k", event.TString))
	emitted := 0
	p := &plan.App{
		Streams: []plan.Stream{{Schema: sch, Delay: 5 * rtSec, IdleAfter: 60 * rtSec}, {Schema: osch, Derived: true}},
		Rules: []plan.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 60 * rtSec, OnArrival: true,
			NewBody: func(emit func(event.Event)) partition.Body {
				emit(rtEv(1, 0, rtStr("x")))
				return &rtBody{rule: "R"}
			}}},
	}
	sinks := []runtime.SinkBinding{{Stream: 1, Sink: func(event.Event) error { return nil }}}
	var app runtime.App
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("runtime.FromPlan panicked: %v", r)
			}
		}()
		app = runtime.FromPlan(p, nil, sinks)
	}()
	want := []clock.StreamSpec{{Name: "S", Delay: 5 * rtSec, IdleAfter: 60 * rtSec}, {Name: "O", Derived: true}}
	if !slices.Equal(app.Streams, want) || len(app.Schemas) != 2 || app.Schemas[0].Stream() != "S" || app.Schemas[1].Stream() != "O" {
		t.Errorf("streams %+v, schemas %v; want %+v and S, O", app.Streams, app.Schemas, want)
	}
	if len(app.Rules) != 1 {
		t.Fatalf("%d rules, want 1", len(app.Rules))
	}
	r := app.Rules[0]
	if r.Name != "R" || !slices.Equal(r.Inputs, []int{0}) || !reflect.DeepEqual(r.KeyAttrs, [][]int{{0}}) || !slices.Equal(r.KeyTypes, []event.Type{event.TString}) || r.TTL != 60*rtSec || !r.OnArrival || r.NewBody == nil {
		t.Errorf("rule %+v; want R's routing, TTL 1 min, OnArrival and a body", r)
	}
	if len(app.Sinks) != 1 || app.Sinks[0].Stream != 1 {
		t.Errorf("sinks %+v, want the one given", app.Sinks)
	}
	if r.NewBody != nil {
		r.NewBody(func(event.Event) { emitted++ })
		if emitted != 1 {
			t.Errorf("the rule's NewBody did not pass emit through to plan's NewBody (%d emits)", emitted)
		}
	}
}

// TestSyncWalksBeforeOffers: through Sync, the shard step walks before it offers an event, as it does live: rule A (on
// arrival, TTL 1 min, delay 0) sees a@0; a@2 min's advance passes a's TTL due, so the first walk purges a before the
// offer and a@2 min starts a fresh instance.
func TestSyncWalksBeforeOffers(t *testing.T) {
	t.Parallel()
	log, births := newRTLog(), newRTLog()
	app := syncApp(t, 0, 60*rtSec, log, births)
	app.Rules = app.Rules[:1]
	s := syncNew(t, app, rtAt(0), false, func(event.Event) {})
	syncEvent(s, rtEv(0, rtAt(0), rtStr("a")), rtAt(0))
	syncEvent(s, rtEv(0, rtAt(120), rtStr("a")), rtAt(120))
	if got := log.get("A/a"); !rtEqual(got, []string{"ev s0#1 @0", "purge", "ev s0#2 @120000"}) {
		t.Errorf("A/a saw %v; want the purge before a@2 min", got)
	}
	if got := births.get("A/a"); len(got) != 2 {
		t.Errorf("births %v, want 2", got)
	}
	if rs := s.Stats().Rules[0][0]; rs.Purged != 1 || rs.ConstructLate != 0 {
		t.Errorf("rule stats %+v, want Purged 1, ConstructLate 0", rs)
	}
}

// TestSyncClampsTheStamp: a direct Sync caller's arrival stamps are made monotone, as the router's are: an event
// stamped before the last arrival is taken at the last arrival. b is dated 10 s and stamped 5 s, behind a's arrival
// at 10 s: taken there it moves the stream's time from a's 9 s to 10 s, where at its own stamp it would move nothing.
func TestSyncClampsTheStamp(t *testing.T) {
	t.Parallel()
	app := syncApp(t, 0, 60*rtSec, newRTLog(), newRTLog())
	s := syncNew(t, app, rtAt(0), false, func(event.Event) {})
	syncEvent(s, rtEv(0, rtAt(9), rtStr("a")), rtAt(10))
	syncEvent(s, rtEv(0, rtAt(10), rtStr("b")), rtAt(5)) // an earlier stamp
	var last, reached int64
	s.Registry().Walk(func(_, key string, state any) {
		if key == "S" {
			last, reached = state.(clock.StreamState).LastArrival, state.(clock.StreamState).LastTs
		}
	})
	if last != rtAt(10) || reached != rtAt(10) {
		t.Errorf("S's newest event is stamped %d and takes S to %d, want %d for both (the earlier stamp raised to the last)",
			last, reached, rtAt(10))
	}
}

// TestSyncReplaysARecordingsSteps: the replay loop takes a recording's steps — the header's start, events with their
// decode report, a rejected record, a tick, a table write, the stop — and counts as live ingest does; a drained Sync
// counts what follows in AfterDrain.
func TestSyncReplaysARecordingsSteps(t *testing.T) {
	t.Parallel()
	var outs []event.Event
	app := rrApp(t, nil, nil)
	app.Sinks = nil
	s, err := runtime.NewSync(app, rtAt(0), false, func(e event.Event) { outs = append(outs, e) })
	if err != nil {
		t.Fatal(err)
	}
	s.Begin(rtAt(0))
	e := rtEv(0, rtAt(1), rtStr("a"))
	s.Event(&e, rtAt(1), event.Decoded{Unknown: 2, Reserved: true})
	s.Reject(0, rtAt(2))
	s.Tick(rtAt(3))
	if err := s.TableWrite(0, runtime.TablePut, [][]event.Value{{rtStr("x")}}); err != nil {
		t.Fatal(err)
	}
	if s.Snapshot() == nil {
		t.Error("no table snapshot")
	}
	walked := 0
	s.Walk(func(string, string, any) { walked++ })
	s.Drain()
	s.Reject(0, rtAt(4))
	e2 := rtEv(0, rtAt(5), rtStr("b"))
	s.Event(&e2, rtAt(5), event.Decoded{})
	if err := s.TableWrite(0, runtime.TablePut, [][]event.Value{{rtStr("y")}}); !errors.Is(err, runtime.ErrDrained) {
		t.Errorf("TableWrite after the drain: %v; want ErrDrained", err)
	}
	s.End()
	ss := s.Stats().Streams[0][0]
	if ss.Unknown != 2 || ss.FlagOverrides != 1 || ss.Rejected != 1 || ss.AfterDrain != 2 || walked == 0 || len(outs) != 1 {
		t.Errorf("Streams %+v, walked %d, outputs %d; want Unknown 2, FlagOverrides 1, Rejected 1, AfterDrain 2, a walk, 1 output", ss, walked, len(outs))
	}
	_ = clock.StreamSpec{}
}

// timerApp: S keyed by k; each key's first event schedules a timer one second on, whose firing emits one output.
func timerApp(t *testing.T, sink runtime.Sink) runtime.App {
	return runtime.App{
		Streams: []clock.StreamSpec{rtSrc("S", 0), rtDerived("O")},
		Schemas: []event.Schema{rtSchema(t, "S", rtAttr("k", event.TString)), rtSchema(t, "O", rtAttr("k", event.TString))},
		Rules: []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec,
			NewBody: rtBodies(rtBody{rule: "R",
				sched: func(e event.Event, n uint64) []clock.Timer {
					if n > 1 {
						return nil
					}
					return []clock.Timer{{Due: e.Ts + rtSec, Kind: clock.Completion, Ref: n}}
				},
				onTimers: func(b *rtBody, in *partition.Instance, fires []clock.Timer, _ any) {
					for _, f := range fires {
						b.emit(event.Event{StreamID: 1, Ts: f.Due, Values: []event.Value{in.Key.First, {Kind: event.TTimestamp, T: f.Due}}})
					}
				}})}},
		Sinks: []runtime.SinkBinding{{Stream: 1, Sink: sink}},
	}
}

// TestReplayRuleStatsMatchLiveAtAnyShardCountExceptOutboxHigh (replaying a recording gives the live run's RuleStats; OutboxHigh is a
// RuleStats field, the most outputs one rule emitted from one message on one shard): eight keys' timers fire on one watermark advance. Live on four shards the advance is one message per shard, each
// emitting its own keys' outputs; replay runs one shard, where the same advance is one message emitting all eight. The
// outputs agree, the RuleStats do not: OutboxHigh depends on the shard count, so the property cannot hold for it (and
// the tripwire's ceiling means different things live and in replay). No built program body schedules timers yet, so
// the test double shows it.
func TestReplayRuleStatsMatchLiveAtAnyShardCountExceptOutboxHigh(t *testing.T) {
	t.Parallel()
	ctx := rtCeiling(t)
	var liveOuts atomic.Int64
	r := rtStart(t, runtime.Config{Shards: 4}, timerApp(t, func(event.Event) error { liveOuts.Add(1); return nil }))
	var evs []event.Event
	for i := range 8 {
		evs = append(evs, rtEv(0, rtAt(1), rtStr(fmt.Sprintf("k%d", i))))
	}
	evs = append(evs, rtEv(0, rtAt(100), rtStr("z"))) // the watermark passes every k's timer
	for _, e := range evs {
		rtSend(t, ctx, r, 0, e)
	}
	rtDrain(t, ctx, r, 0)
	live := rtStats(t, ctx, r).Rules[0][0]
	var replayOuts int64
	s, err := runtime.NewSync(timerApp(t, func(event.Event) error { return nil }), rtT0, false, func(event.Event) { replayOuts++ })
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		s.Event(&e, e.Ts, event.Decoded{})
	}
	s.Drain()
	replay := s.Stats().Rules[0][0]
	if liveOuts.Load() != replayOuts {
		t.Fatalf("outputs: live %d, replay %d", liveOuts.Load(), replayOuts)
	}
	// OutboxHigh is a capacity mark, per worker, left out of the live-equals-replay check; every detection counter
	// must still match.
	live.OutboxHigh, replay.OutboxHigh = 0, 0
	if live != replay {
		t.Errorf("RuleStats live (4 shards) %+v vs replay (1 shard) %+v: the detection counters must match", live, replay)
	}
}

// TestSyncAdmitsAnEventDatedYearsAhead: a replay judges no event against an arrival clock. A fixture has none, and a
// recording holds only what live intake admitted, so an event dated ten years past everything else is processed by both.
func TestSyncAdmitsAnEventDatedYearsAhead(t *testing.T) {
	t.Parallel()
	for name, fixture := range map[string]bool{"fixture": true, "recording": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			log := newRTLog()
			s := syncNew(t, syncApp(t, 0, 3600*rtSec, log, newRTLog()), rtAt(0), fixture, func(event.Event) {})
			if !fixture {
				s.Begin(rtAt(0))
			}
			const tenYears = 10 * 366 * 24 * 3600
			syncEvent(s, rtEv(0, rtAt(1), rtStr("a")), rtAt(1))
			if late, _ := syncEvent(s, rtEv(0, rtAt(tenYears), rtStr("b")), rtAt(1)); late {
				t.Error("the event dated ten years on is late; want it admitted")
			}
			if ss := s.Stats().Streams[0][0]; ss.Rejected != 0 || ss.Late != 0 {
				t.Errorf("Rejected %d, Late %d; want 0 and 0", ss.Rejected, ss.Late)
			}
			if got, want := log.get("A/b"), []string{fmt.Sprintf("ev s0#2 @%d", tenYears*rtSec)}; !rtEqual(got, want) {
				t.Errorf("A/b %v; want %v", got, want)
			}
		})
	}
}
