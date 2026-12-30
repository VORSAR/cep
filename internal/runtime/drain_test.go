package runtime_test

import (
	"context"
	"errors"
	"fmt"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/runtime"
	"github.com/vorsar/cep/internal/table"
)

// TestDrainBarrier: the moment Drain returns, the app's sink holds every release and fire the drain produced.
//
// App 0: stream "in" (Delay 0; schema [k string]), derived "out" ([what string]), table T(x string) keyed x. Rule R
// keyed by k, TTL 1 h; on each release it emits "ev@<s>" and schedules Completion at ts + 8 s (ref = release count);
// on a fire it emits "tm@<s>". Sink 0 records in order.
// App 1: stream "q" (Delay 0, IdleAfter 5 s; schema [k string]), derived "out1" ([what string]); rule Q keyed by k,
// TTL 1 h; on a release it schedules Completion at ts + 1 s and on a fire emits "tm@<s>"; sink 1 records, and the
// test can hold it.
// Config.Now reads a value the test sets: T0 + 20 s, the last date step 1 sends, until step 3, then T0 + 100 s, the same
// as the Tick's argument, so the tick's time is T0 + 100 s whether the router takes it from the argument or from Now.
//
//  1. App 0: a@10 s, a@12 s, a@20 s. Clock 12 s releases ev@10 (timer 18 s); clock 20 s releases ev@12 (timer 20 s),
//     fires tm@18. Drain: Ingest.Drain → 20.001 s: releases ev@20 (timer 28 s; an event precedes a timer at one
//     instant), fires tm@20. Expected: Drain returns nil with Pending 1 (the 28 s timer; a's TTL timer, due 1 h after
//     20 s, is not counted: Pending excepts TTL timers); sink 0 holds exactly [ev@10, ev@12, tm@18, ev@20, tm@20] the
//     moment Drain returns.
//  2. After the drain, for app 0: Send, TableWrite → ErrDrained.
//  3. Ticks still reach app 1 and never the drained app 0: b@0 s on "q" (arrival T0 + 20 s). Arm sink 1's
//     hold; Tick(T0 + 100 s): q has been quiet 80 s ≥ 5 s, so its floor = 0 + 80 s − 0 → releases b@0 (timer 1 s),
//     fires tm@1 → sink 1's held call (the positive witness the tick ran). Tick returns nil (app 1 is live). App 0
//     had its chance at that tick and fired nothing: sink 0 still holds exactly the five outputs (no tm@28).
//  4. With sink 1 held, Drain(app 1) under a context whose deadline has passed returns an error that is
//     context.DeadlineExceeded (the barrier cannot complete while the sink is held). The test then releases the sink.
//     A Tick once every app is drained or draining is not asserted here.
func TestDrainBarrier(t *testing.T) {
	ctx := rtCeiling(t)
	tb, err := table.New("T", []event.Attr{rtAttr("x", event.TString)}, []string{"x"})
	if err != nil {
		t.Fatalf("table.New: %v", err)
	}
	out0, out1 := newRTLog(), newRTLog()
	hold1 := newRTHold()
	emitEv := func(b *rtBody, in *partition.Instance, e event.Event) {
		b.emit(event.Event{StreamID: 1, Ts: e.Ts, Values: []event.Value{rtStr(fmt.Sprintf("ev@%d", (e.Ts-rtT0)/rtSec))}})
	}
	emitTm := func(b *rtBody, in *partition.Instance, fires []clock.Timer, _ any) {
		for _, f := range fires {
			b.emit(event.Event{StreamID: 1, Ts: f.Due, Values: []event.Value{rtStr(fmt.Sprintf("tm@%d", (f.Due-rtT0)/rtSec))}})
		}
	}
	app0 := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", 0), rtDerived("out")},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString)), rtSchema(t, "out", rtAttr("what", event.TString))},
		Tables:  table.NewSet([]*table.Table{tb}),
		Rules: []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec,
			NewBody: rtBodies(rtBody{rule: "R",
				sched: func(e event.Event, n uint64) []clock.Timer {
					return []clock.Timer{{Due: e.Ts + 8*rtSec, Kind: clock.Completion, Ref: n}}
				},
				onEvent: emitEv, onTimers: emitTm})}},
		Sinks: []runtime.SinkBinding{{Stream: 1, Sink: func(e event.Event) error { out0.add("out", e.Values[0].Str); return nil }}},
	}
	app1 := runtime.App{
		Streams: []clock.StreamSpec{{Name: "q", IdleAfter: 5 * rtSec}, rtDerived("out1")},
		Schemas: []event.Schema{rtSchema(t, "q", rtAttr("k", event.TString)), rtSchema(t, "out1", rtAttr("what", event.TString))},
		Rules: []runtime.Rule{{Name: "Q", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec,
			NewBody: rtBodies(rtBody{rule: "Q",
				sched: func(e event.Event, n uint64) []clock.Timer {
					return []clock.Timer{{Due: e.Ts + 1*rtSec, Kind: clock.Completion, Ref: 1}}
				},
				onTimers: emitTm})}},
		Sinks: []runtime.SinkBinding{{Stream: 1, Sink: func(e event.Event) error {
			hold1.at()
			out1.add("out1", e.Values[0].Str)
			return nil
		}}},
	}
	var now atomic.Int64
	now.Store(rtAt(20))
	r := rtStart(t, runtime.Config{Shards: 2, Now: now.Load}, app0, app1)
	t.Cleanup(hold1.free)

	// 1.
	for _, s := range []float64{10, 12, 20} {
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(s), rtStr("a")))
	}
	res := rtDrain(t, ctx, r, 0)
	want0 := []string{"ev@10", "ev@12", "tm@18", "ev@20", "tm@20"}
	if got := out0.get("out"); !rtEqual(got, want0) {
		t.Fatalf("sink 0 when Drain returned: %v, want %v (every output before the barrier)", got, want0)
	}
	if res.Pending != 1 {
		t.Errorf("Pending %d, want 1 (the 28 s timer; TTL timers excepted)", res.Pending)
	}

	// 2.
	if err := r.Send(ctx, 0, rtEv(0, rtAt(30), rtStr("a"))); !errors.Is(err, runtime.ErrDrained) {
		t.Errorf("Send after the drain: %v, want ErrDrained", err)
	}
	if err := r.TableWrite(ctx, 0, 0, runtime.TablePut, [][]event.Value{{rtStr("p")}}); !errors.Is(err, runtime.ErrDrained) {
		t.Errorf("TableWrite after the drain: %v, want ErrDrained", err)
	}

	// 3.
	rtSend(t, ctx, r, 1, rtEv(0, rtAt(0), rtStr("b")))
	// Send returns once queued; the router stamps the arrival when it takes the event. A Stats call is an intake barrier:
	// once it returns, b has been stamped at T0 + 20 s, so moving the clock now cannot restamp it (moving the clock first
	// would make b look freshly active at the tick).
	if _, err := r.Stats(ctx); err != nil {
		t.Fatalf("Stats (an intake barrier): %v", err)
	}
	hold1.arm()
	now.Store(rtAt(100))
	if err := r.Tick(ctx, rtAt(100)); err != nil {
		t.Fatalf("Tick with app 1 live: %v, want nil", err)
	}
	rtWait(t, ctx, hold1.entered, "app 1's tick output at its sink (the tick ran)")
	if got := out0.get("out"); !rtEqual(got, want0) {
		t.Errorf("sink 0 after a tick: %v, want still %v (no tick reaches a drained app)", got, want0)
	}

	// 4.
	expired, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer cancel()
	if _, err := r.Drain(expired, 1); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Drain under a passed deadline with the sink held: %v, want context.DeadlineExceeded", err)
	}
	hold1.free()
}

// TestDrainWithExpiredContextLeavesTheAppLive: a Drain whose context has already expired queues nothing, so the app
// is not drained and keeps accepting input. The intake checks the context before its select, so an expired context
// never queues the drain item even when the intake is ready; the failed Drain then gives up its hold, which clears the
// draining flag and restores the phase, so Send returns nil.
func TestDrainWithExpiredContextLeavesTheAppLive(t *testing.T) {
	ctx := rtCeiling(t)
	app := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", 0), rtDerived("out")},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString)), rtSchema(t, "out", rtAttr("what", event.TString))},
		Rules: []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec,
			NewBody: rtBodies(rtBody{rule: "R"})}},
		Sinks: []runtime.SinkBinding{{Stream: 1, Sink: func(event.Event) error { return nil }}},
	}
	r := rtStart(t, runtime.Config{Shards: 2}, app)
	for i := 0; i < 50; i++ { // a select between the expired context and a ready intake picks each about half the time: 50 tries make a pass by luck ~2^-50
		expired, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
		_, err := r.Drain(expired, 0)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("try %d: Drain with an expired context: %v, want DeadlineExceeded", i, err)
		}
		if err := r.Send(ctx, 0, rtEv(0, rtAt(float64(i)), rtStr("a"))); err != nil {
			t.Fatalf("try %d: Send after a Drain that queued nothing: %v, want nil (the app is not drained)", i, err)
		}
	}
	if _, err := r.Drain(ctx, 0); err != nil {
		t.Fatalf("a real Drain afterwards: %v, want nil", err)
	}
}

// TestRetriedDrainWaitsForTheSameFlush: the first Drain is cancelled while its flush is held at a slow sink; a second
// Drain started then returns only after the flush, with the same Pending, and every output is through the sink when it
// returns. By hand: a@1 s, a@2 s, a@3 s; the drain (to 3.001 s) releases all three: three outputs; Pending 0 (no body
// timers).
func TestRetriedDrainWaitsForTheSameFlush(t *testing.T) {
	ctx := rtCeiling(t)
	out := newRTLog()
	hold := newRTHold()
	r := rtStart(t, runtime.Config{Shards: 2}, emittingApp(t, func(e event.Event) error {
		hold.at()
		out.add("out", e.Values[0].Str)
		return nil
	}))
	t.Cleanup(hold.free)
	for _, s := range []float64{1, 2, 3} {
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(s), rtStr("a")))
	}
	hold.arm()
	first, cancelFirst := context.WithCancel(ctx)
	firstDone := make(chan error, 1)
	go func() { _, err := r.Drain(first, 0); firstDone <- err }()
	rtWait(t, ctx, hold.entered, "the drain's first output held at the sink")
	cancelFirst()
	if err := <-firstDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("first Drain, cancelled during its flush: %v, want context.Canceled", err)
	}
	type result struct {
		res runtime.DrainResult
		err error
	}
	second := make(chan result, 1)
	go func() { res, err := r.Drain(ctx, 0); second <- result{res, err} }()
	hold.free()
	got := <-second
	if got.err != nil {
		t.Fatalf("second Drain: %v, want nil: it waits for the first drain's flush", got.err)
	}
	if want := []string{"ev@1", "ev@2", "ev@3"}; !rtEqual(out.get("out"), want) {
		t.Errorf("sink when the second Drain returned: %v, want %v", out.get("out"), want)
	}
	if got.res.Pending != 0 {
		t.Errorf("Pending %d, want 0", got.res.Pending)
	}
}

// TestDrainWaitsForTheRecordingOnlyUntilItsDeadline: with a recorder stuck in a write, the drain still delivers every
// alert and returns success at its deadline, the recording marked failed.
func TestDrainWaitsForTheRecordingOnlyUntilItsDeadline(t *testing.T) {
	t.Parallel()
	ctx := rtCeiling(t)
	d := &rrDouble{hold: make(chan struct{})}
	var outs atomic.Int64
	r := rtStart(t, runtime.Config{Shards: 1}, rrApp(t, d, func(event.Event) error { outs.Add(1); return nil }))
	t.Cleanup(func() { close(d.hold) }) // runs before rtStart's Close: the stuck write returns
	for i := range 3 {
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(float64(1+i)), rtStr("a")))
	}
	dctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	if _, err := r.Drain(dctx, 0); err != nil {
		t.Fatalf("Drain: %v; want success: every alert went out", err)
	}
	if outs.Load() != 3 {
		t.Errorf("%d outputs; want 3", outs.Load())
	}
	if rs := rtStats(t, ctx, r).Recording[0]; !rs.Failed || !strings.Contains(rs.Err, "deadline") {
		t.Errorf("Recording %+v; want Failed: the stop not written by the drain's deadline", rs)
	}
}

// Tiny capacities, many apps and shards, bursty senders, Stats and Ticks interleaved: every Send's output has been
// through the sink when its app's Drain returns, per key in seq order; nothing is lost.
func TestDrainFlushesEveryOutputAtTinyCapacities(t *testing.T) {
	const apps, keys, perApp = 4, 9, 300
	ctx := rtCeiling(t)
	type rec struct {
		mu   sync.Mutex
		last map[string]int64
		n    int
		bad  string
	}
	recs := make([]*rec, apps)
	var as []runtime.App
	for a := 0; a < apps; a++ {
		rc := &rec{last: map[string]int64{}}
		recs[a] = rc
		as = append(as, keyedEchoApp(t, 0, 1, func(e event.Event) error {
			rc.mu.Lock()
			defer rc.mu.Unlock()
			k, s := e.Values[0].Str, e.Values[1].I
			if s <= rc.last[k] && rc.bad == "" {
				rc.bad = fmt.Sprintf("key %s: seq %d after %d", k, s, rc.last[k])
			}
			rc.last[k] = s
			rc.n++
			if s%17 == 0 {
				goruntime.Gosched()
			}
			return nil
		}))
	}
	r := rtStart(t, runtime.Config{Shards: 7, Mailbox: 1, Intake: 1, SinkQueue: 1}, as...)
	stop := make(chan struct{})
	var side sync.WaitGroup
	side.Add(1)
	go func() {
		defer side.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			_, _ = r.Stats(ctx)
			_ = r.Tick(ctx, rtAt(0))
		}
	}()
	var wg sync.WaitGroup
	for a := 0; a < apps; a++ {
		wg.Add(1)
		go func(a int) {
			defer wg.Done()
			for i := 0; i < perApp; i++ {
				if err := r.Send(ctx, runtime.AppID(a), rtEv(0, rtAt(float64(i)), rtStr(fmt.Sprint(i%keys)))); err != nil {
					t.Errorf("app %d Send %d: %v", a, i, err)
					return
				}
			}
			if _, err := r.Drain(ctx, runtime.AppID(a)); err != nil {
				t.Errorf("app %d Drain: %v", a, err)
				return
			}
			rc := recs[a]
			rc.mu.Lock()
			defer rc.mu.Unlock()
			if rc.n != perApp || rc.bad != "" {
				t.Errorf("app %d: at Drain's return the sink saw %d outputs (want %d); order: %q", a, rc.n, perApp, rc.bad)
			}
		}(a)
	}
	wg.Wait()
	close(stop)
	side.Wait()
	st := rtStats(t, ctx, r)
	for a := 0; a < apps; a++ {
		if st.Streams[a][0].AfterDrain != 0 || st.Streams[a][0].Late != 0 {
			t.Errorf("app %d: AfterDrain %d, StreamLate %d, want 0", a, st.Streams[a][0].AfterDrain, st.Streams[a][0].Late)
		}
	}
}

// A Send racing its app's Drain is refused (ErrDrained), or accepted and then either through the sink by Drain's
// return or counted in AfterDrain: never lost silently.
func TestASendRacingDrainIsNeverLostSilently(t *testing.T) {
	for try := 0; try < 40; try++ {
		ctx := rtCeiling(t)
		var got atomic.Int64
		r := rtStart(t, runtime.Config{Shards: 3, Mailbox: 1, Intake: 2, SinkQueue: 1}, keyedEchoApp(t, 0, 1, func(event.Event) error { got.Add(1); return nil }))
		var ok atomic.Int64
		started := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			for i := 0; ; i++ {
				if i == 50 {
					close(started)
				}
				err := r.Send(ctx, 0, rtEv(0, rtAt(float64(i)), rtStr(fmt.Sprint(i%5))))
				if errors.Is(err, runtime.ErrDrained) {
					return
				}
				if err != nil {
					t.Errorf("Send: %v", err)
					return
				}
				ok.Add(1)
			}
		}()
		rtWait(t, ctx, started, "50 sends")
		rtDrain(t, ctx, r, 0)
		atDrain := got.Load()
		rtWait(t, ctx, done, "the sender seeing ErrDrained")
		st := rtStats(t, ctx, r)
		if atDrain+st.Streams[0][0].AfterDrain != ok.Load() {
			t.Fatalf("try %d: %d Sends returned nil; %d outputs by Drain's return + %d AfterDrain = %d", try, ok.Load(), atDrain, st.Streams[0][0].AfterDrain, atDrain+st.Streams[0][0].AfterDrain)
		}
	}
}

// TestAFailedSecondDrainKeepsADrainedAppRefusingSend: after an app's drain has completed, a second Drain whose context has already
// passed returns DeadlineExceeded and leaves the app's input closed: Send returns ErrDrained to its caller and nothing
// reaches the router. The failed Drain queued nothing; the first Drain already queued the quiet item, so
// releaseDraining leaves the app draining.
// Stream "in" ([k string]); rule R keyed by k. Steps: a@1 s; Drain (completes); Send a@2 s → ErrDrained; Drain under a
// passed deadline → DeadlineExceeded; then Send a@3 s → ErrDrained; Stats: AfterDrain [0] (nothing reached the router).
func TestAFailedSecondDrainKeepsADrainedAppRefusingSend(t *testing.T) {
	ctx := rtCeiling(t)
	app := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", 0)},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString))},
		Rules:   []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec, NewBody: rtBodies(rtBody{rule: "R"})}},
	}
	r := rtStart(t, runtime.Config{Shards: 2}, app)
	rtSend(t, ctx, r, 0, rtEv(0, rtAt(1), rtStr("a")))
	rtDrain(t, ctx, r, 0)
	if err := r.Send(ctx, 0, rtEv(0, rtAt(2), rtStr("a"))); !errors.Is(err, runtime.ErrDrained) {
		t.Fatalf("Send after a completed Drain: %v, want ErrDrained", err)
	}
	passed, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer cancel()
	if _, err := r.Drain(passed, 0); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a second Drain under a passed deadline: %v, want DeadlineExceeded", err)
	}
	if err := r.Send(ctx, 0, rtEv(0, rtAt(3), rtStr("a"))); !errors.Is(err, runtime.ErrDrained) {
		t.Errorf("Send after the drain, behind a failed second Drain: %v, want ErrDrained: a failed second Drain leaves the input ended", err)
	}
	if n := rtStats(t, ctx, r).Streams[0][0].AfterDrain; n != 0 {
		t.Errorf("AfterDrain %d, want 0: the Send should have been refused in its caller", n)
	}
}
