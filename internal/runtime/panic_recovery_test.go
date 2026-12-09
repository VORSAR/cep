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
func TestBkEmitOnUnknownStreamCrashesProcess(t *testing.T) {
	if os.Getenv("BK_CHILD") == "emit-unknown-stream" { //nolint:forbidigo // PERMANENT reason="the child-process marker: the child runs the crashing scenario" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		ctx := rtCeiling(t)
		r := rtStart(t, runtime.Config{Shards: 1}, keyedEchoApp(t, 0, 7, func(event.Event) error { return nil }))
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(1), rtStr("a")))
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(2), rtStr("a"))) // releases the first: the body emits on stream 7
		rtDrain(t, ctx, r, 0)
		rtStats(t, ctx, r)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestBkEmitOnUnknownStreamCrashesProcess$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), "BK_CHILD=emit-unknown-stream") //nolint:forbidigo // PERMANENT reason="the child-process marker: the child inherits the parent environment" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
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
