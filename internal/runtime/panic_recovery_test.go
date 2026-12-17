package runtime_test

// A body's or a sink's panic is recovered and counted: the process and the runtime keep running.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/runtime"
)

// A body's Emit on a stream that is not one of the app's derived streams is the body's fault: the emit panics inside
// the body's call, partition recovers it and resets the key, and the router never sees the event, so the process
// survives. The child process runs the scenario (the body emits on stream 7 of an app with two streams); the parent
// checks the child exits cleanly and ran this test, so a -test.run pattern that selects nothing cannot pass.
func TestABodysEmitOnAnUnknownStreamLeavesTheProcessRunning(t *testing.T) {
	if os.Getenv("RUNTIME_TEST_CHILD") == "emit-unknown-stream" { //nolint:forbidigo // PERMANENT reason="the child-process marker: the child runs the crashing scenario" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		ctx := rtCeiling(t)
		r := rtStart(t, runtime.Config{Shards: 1}, keyedEchoApp(t, 0, 7, func(event.Event) error { return nil }))
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(1), rtStr("a")))
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(2), rtStr("a"))) // releases the first: the body emits on stream 7
		rtDrain(t, ctx, r, 0)
		rtStats(t, ctx, r)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestABodysEmitOnAnUnknownStreamLeavesTheProcessRunning$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), "RUNTIME_TEST_CHILD=emit-unknown-stream") //nolint:forbidigo // PERMANENT reason="the child-process marker: the child inherits the parent environment" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
	out, err := cmd.CombinedOutput()
	if err != nil {
		s := string(out)
		if i := strings.Index(s, "panic:"); i >= 0 {
			s = s[i:min(len(s), i+600)]
		}
		t.Fatalf("a body's Emit on stream 7 (the app has 2) killed the process: %v\n%s", err, s)
	}
	if !strings.Contains(string(out), "--- PASS: "+t.Name()) {
		t.Fatalf("the child did not run %s: its -test.run selects nothing\n%s", t.Name(), out)
	}
}

// A panic storm in every body hook, sinks that panic and fail, tiny capacities: nothing crashes, Drain returns,
// and the counters add up.
func TestAPanicStormCrashesNothingAndIsCounted(t *testing.T) {
	ctx := rtCeiling(t)
	var sinkCalls atomic.Int64
	body := rtBody{rule: "R", onEvent: func(b *rtBody, in *partition.Instance, e event.Event) {
		b.emit(event.Event{StreamID: 1, Ts: e.Ts, Values: []event.Value{in.Key.First, rtInt(int64(e.Seq))}})
		in.Clock.Schedule(e.Ts+500, clock.TimerKind(1), e.Seq)
		in.Op.(*rtState).timers = append(in.Op.(*rtState).timers, clock.Timer{Due: e.Ts + 500, Kind: clock.TimerKind(1), Ref: e.Seq})
		if e.Seq%3 == 0 {
			panic("OnEvent storm") //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		}
	}, onTimers: func(b *rtBody, in *partition.Instance, fires []clock.Timer, _ any) {
		if fires[0].Ref%2 == 0 {
			panic("OnTimers storm") //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		}
	}}
	app := keyedEchoApp(t, 0, 1,
		func(e event.Event) error {
			sinkCalls.Add(1)
			if e.Values[1].I%5 == 0 {
				panic("sink storm") //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
			}
			if e.Values[1].I%7 == 0 {
				return errors.New("sink error")
			}
			return nil
		})
	app.Rules[0].NewBody = rtBodies(body)
	r := rtStart(t, runtime.Config{Shards: 3, Mailbox: 1, Intake: 1, SinkQueue: 1}, app)
	const n = 300
	for i := 0; i < n; i++ {
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(float64(i)/4), rtStr(fmt.Sprint(i%6))))
	}
	rtDrain(t, ctx, r, 0)
	st := rtStats(t, ctx, r)
	if sinkCalls.Load() != n {
		t.Errorf("sink calls %d, want %d (one output per released event, emitted before any panic)", sinkCalls.Load(), n)
	}
	if st.Rules[0][0].Panics == 0 || st.SinkErrors[0][0] == 0 {
		t.Errorf("stats %+v: want panics and sink errors counted", st)
	}
}

// TestABodysPanicResetsOnlyItsKeyAndIsCounted: a body that panics on one key is counted, that key is reset, and other keys and rules are
// unaffected IN THE SAME WALK.
//
// Stream "in" (Delay 10 s, so nothing releases before the drain; schema [k string]). Rules p and q keyed by k, TTL 1 h;
// p's body records, then panics when the key is "boom"; q records. Events: ok1 @1 s, boom @2 s, ok2 @3 s, boom @4 s,
// ok3 @5 s. Drain (5.001 s) walks once per rule: p releases ok1, boom@2 (panic: boom reset), ok2, boom@4 (a fresh
// state: a second birth; panic again), ok3 — all in that one walk.
// Expected: p/ok1 [s0#1], p/ok2 [s0#3], p/ok3 [s0#5], p/boom [s0#2, s0#4] with two births; q gets every event
// under its key; Stats: p Panics 2, Purged 0; q Panics 0.
func TestABodysPanicResetsOnlyItsKeyAndIsCounted(t *testing.T) {
	ctx := rtCeiling(t)
	log, births := newRTLog(), newRTLog()
	panicky := rtBody{rule: "p", log: log, births: births, onEvent: func(b *rtBody, in *partition.Instance, e event.Event) {
		if in.Key.First.Str == "boom" {
			panic("a body's panic on key boom") //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		}
	}}
	app := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", 10*rtSec)},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString))},
		Rules: []runtime.Rule{
			{Name: "p", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec, NewBody: rtBodies(panicky)},
			{Name: "q", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec,
				NewBody: rtBodies(rtBody{rule: "q", log: log})},
		},
	}
	r := rtStart(t, runtime.Config{Shards: 4}, app)
	keys := []string{"ok1", "boom", "ok2", "boom", "ok3"}
	for i, k := range keys {
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(float64(i+1)), rtStr(k)))
	}
	rtDrain(t, ctx, r, 0)
	ev := func(i int) string { return fmt.Sprintf("ev s0#%d @%d", i, int64(i)*rtSec) }
	want := map[string][]string{
		"p/ok1": {ev(1)}, "p/ok2": {ev(3)}, "p/ok3": {ev(5)}, "p/boom": {ev(2), ev(4)},
		"q/ok1": {ev(1)}, "q/ok2": {ev(3)}, "q/ok3": {ev(5)}, "q/boom": {ev(2), ev(4)},
	}
	got := log.snapshot()
	for k, w := range want {
		if !rtEqual(got[k], w) {
			t.Errorf("%s: %v, want %v", k, got[k], w)
		}
	}
	if b := births.get("p/boom"); len(b) != 2 {
		t.Errorf("p/boom births %v, want 2 (reset after its first panic, reborn at boom@4 s)", b)
	}
	st := rtStats(t, ctx, r)
	if p := st.Rules[0][0]; p.Panics != 2 || p.Purged != 0 {
		t.Errorf("rule p: %+v, want Panics 2, Purged 0", p)
	}
	if q := st.Rules[0][1]; q.Panics != 0 {
		t.Errorf("rule q: Panics %d, want 0", q.Panics)
	}
}
