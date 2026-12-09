package runtime_test

// requests.go seen from outside: the internal ticker, and each call's wait under its own context.

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/runtime"
)

// TestTheInternalTickerMovesAQuietStreamsFloor (Config.TickEvery): with TickEvery set, a quiet stream's floor moves
// through the runtime's own ticker. Stream q (Delay 0, IdleAfter 5 s; [k string]); rule Q keyed by k, TTL 1 h,
// schedules Completion at ts + 1 s and emits "tm@<s>" on a fire. Now reads a value the test sets.
//   - Now = T0; Send b@0 s; Stats (an intake barrier: b's arrival is stamped T0 when the router dequeues it).
//   - Now = T0 + 100 s. The ticker's next tick stamps T0 + 100 s: q has been quiet 100 s ≥ 5 s, its floor is
//     0 + 100 s − 0 → the clock passes 1 s: b@0 is released and its timer @1 s fires → the sink gets "tm@1".
//   - The test waits for that output under the ceiling; then Close returns nil (the ticker goroutine included).
func TestTheInternalTickerMovesAQuietStreamsFloor(t *testing.T) {
	ctx := rtCeiling(t)
	var now atomic.Int64
	now.Store(rtT0)
	got := make(chan string, 1)
	app := runtime.App{
		Streams: []clock.StreamSpec{{Name: "q", IdleAfter: 5 * rtSec}, rtDerived("out")},
		Schemas: []event.Schema{rtSchema(t, "q", rtAttr("k", event.TString)), rtSchema(t, "out", rtAttr("what", event.TString))},
		Rules: []runtime.Rule{{Name: "Q", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec,
			NewBody: rtBodies(rtBody{rule: "Q",
				sched: func(e event.Event, n uint64) []clock.Timer {
					return []clock.Timer{{Due: e.Ts + rtSec, Kind: clock.Completion, Ref: 1}}
				},
				onTimers: func(b *rtBody, in *partition.Instance, fires []clock.Timer, _ any) {
					b.emit(event.Event{StreamID: 1, Ts: fires[0].Due, Values: []event.Value{rtStr(fmt.Sprintf("tm@%d", (fires[0].Due-rtT0)/rtSec))}})
				}})}},
		Sinks: []runtime.SinkBinding{{Stream: 1, Sink: func(e event.Event) error {
			select {
			case got <- e.Values[0].Str:
			default:
			}
			return nil
		}}},
	}
	r, err := runtime.Start(runtime.Config{Shards: 2, TickEvery: time.Millisecond, Now: now.Load}, []runtime.App{app})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	rtSend(t, ctx, r, 0, rtEv(0, rtAt(0), rtStr("b")))
	rtStats(t, ctx, r)
	now.Store(rtAt(100))
	select {
	case s := <-got:
		if s != "tm@1" {
			t.Errorf("the ticker's output %q, want tm@1", s)
		}
	case <-ctx.Done():
		t.Fatalf("ceiling hit waiting for the internal ticker to fire b's timer: %v", ctx.Err())
	}
	if err := r.Close(ctx); err != nil {
		t.Fatalf("Close: %v (state: every goroutine, the ticker's included, stopped)", err)
	}
}

// TestEachCallReturnsItsContextsErrorWhileTheRouterIsStalled (a caller waits on the intake send, then on its reply, each under
// select { …, stopped, ctx.Done }; Close returns ctx's error while a Sink has not returned).
//
// App 0: "in" (Delay 0; [k string]), derived "out" ([n int]); rule R keyed by k emits 3 outputs per release. App 1:
// "in1" ([k string]); rule R1 keyed by k. Config: Shards 2, Intake 2, SinkQueue 1. The sink is armed to hold.
//  1. a@1 s, a@2 s: the second releases a@1 → 3 outputs; the flusher holds the first (state: entered), the second
//     fills the queue, the third stays at the router's FIFO head. The router reads no intake from here on.
//  2. Stats under a passed deadline → DeadlineExceeded (nothing queued).
//  3. Stats under a 20 ms deadline → queued (intake slot 1), its reply never comes → DeadlineExceeded.
//  4. Drain(app 1) under a 20 ms deadline → queued (slot 2), its reply never comes → DeadlineExceeded.
//  5. Send(app 0) under a 20 ms deadline → the intake is full → DeadlineExceeded.
//  6. A goroutine Sends to app 0 under the ceiling: it can only wait (full intake) or see Close → ErrClosed.
//  7. Close under a passed deadline → DeadlineExceeded: the held flusher has not returned.
//  8. The goroutine's Send returns ErrClosed. The test releases the sink; Close under the ceiling returns nil; Stats
//     returns ErrClosed.
//
// The outcomes do not depend on timing: the router is provably stalled from step 1 until Close.
func TestEachCallReturnsItsContextsErrorWhileTheRouterIsStalled(t *testing.T) {
	ceiling := rtCeiling(t)
	hold := newRTHold()
	t.Cleanup(hold.free)
	app0 := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", 0), rtDerived("out")},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString)), rtSchema(t, "out", rtAttr("n", event.TInt))},
		Rules: []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec,
			NewBody: rtBodies(rtBody{rule: "R", onEvent: func(b *rtBody, in *partition.Instance, e event.Event) {
				for n := 0; n < 3; n++ {
					b.emit(event.Event{StreamID: 1, Ts: e.Ts, Values: []event.Value{rtInt(int64(n))}})
				}
			}})}},
		Sinks: []runtime.SinkBinding{{Stream: 1, Sink: func(event.Event) error { hold.at(); return nil }}},
	}
	app1 := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in1", 0)},
		Schemas: []event.Schema{rtSchema(t, "in1", rtAttr("k", event.TString))},
		Rules:   []runtime.Rule{{Name: "R1", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec, NewBody: rtBodies(rtBody{rule: "R1"})}},
	}
	r, err := runtime.Start(runtime.Config{Shards: 2, Intake: 2, SinkQueue: 1, Now: rtNow}, []runtime.App{app0, app1})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	short := func() context.Context {
		ctx, cancel := context.WithTimeout(ceiling, 20*time.Millisecond)
		t.Cleanup(cancel)
		return ctx
	}
	passed, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer cancel()

	hold.arm()
	rtSend(t, ceiling, r, 0, rtEv(0, rtAt(1), rtStr("a")))
	rtSend(t, ceiling, r, 0, rtEv(0, rtAt(2), rtStr("a")))
	rtWait(t, ceiling, hold.entered, "the sink's held call (a@1's outputs)")

	if _, err := r.Stats(passed); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("2. Stats under a passed deadline: %v, want DeadlineExceeded", err)
	}
	if _, err := r.Stats(short()); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("3. Stats awaiting its reply: %v, want DeadlineExceeded", err)
	}
	if _, err := r.Drain(short(), 1); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("4. Drain awaiting its reply: %v, want DeadlineExceeded", err)
	}
	if err := r.Send(short(), 0, rtEv(0, rtAt(3), rtStr("b"))); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("5. Send into a full intake: %v, want DeadlineExceeded", err)
	}
	waiting := make(chan error, 1)
	go func() { waiting <- r.Send(ceiling, 0, rtEv(0, rtAt(4), rtStr("c"))) }()
	if err := r.Close(passed); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("7. Close with the flusher held: %v, want DeadlineExceeded", err)
	}
	select {
	case err := <-waiting:
		if !errors.Is(err, runtime.ErrClosed) {
			t.Errorf("8. the waiting Send: %v, want ErrClosed", err)
		}
	case <-ceiling.Done():
		t.Fatalf("ceiling hit waiting for the waiting Send to see Close")
	}
	hold.free()
	if err := r.Close(ceiling); err != nil {
		t.Errorf("8. Close after the sink returned: %v, want nil", err)
	}
	if _, err := r.Stats(ceiling); !errors.Is(err, runtime.ErrClosed) {
		t.Errorf("8. Stats after Close: %v, want ErrClosed", err)
	}
}
