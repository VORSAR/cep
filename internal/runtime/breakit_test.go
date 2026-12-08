package runtime_test

// The runtime core under hostile inputs and timings. A test not named TestBkGuard* is named for the defect it rules
// out, and its doc states the rule it holds; guard tests are named TestBkGuard*. Helpers are prefixed bk.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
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
)

// bkApp is one source stream "in" (k string, Delay delay) and one derived stream "out"; rule R keyed by k emits one
// output per released event (Values: key, seq), on stream outSID (1 unless a test breaks it); sinks bind "out".
func bkApp(t testing.TB, delay int64, outSID int, sinks ...runtime.Sink) runtime.App {
	t.Helper()
	app := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", delay), rtDerived("out")},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString)), rtSchema(t, "out", rtAttr("k", event.TString), rtAttr("seq", event.TInt))},
		Rules: []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec,
			NewBody: rtBodies(rtBody{rule: "R", onEvent: func(b *rtBody, in *partition.Instance, e event.Event) {
				b.emit(event.Event{StreamID: outSID, Ts: e.Ts, Values: []event.Value{in.Key.First, rtInt(int64(e.Seq))}})
			}})}},
	}
	for _, s := range sinks {
		app.Sinks = append(app.Sinks, runtime.SinkBinding{Stream: 1, Sink: s})
	}
	return app
}

// bkExpired is a context whose deadline has passed.
func bkExpired() (context.Context, context.CancelFunc) {
	return context.WithDeadline(context.Background(), time.Unix(0, 0))
}

// ---- a body's Emit on a stream that is not one of the app's ----

// A body's Emit on a stream that is not one of the app's derived streams is the body's fault: the emit panics inside
// the body's call, partition recovers it and resets the key, and the router never sees the event, so the process
// survives. The child process runs the scenario (the body emits on stream 7 of an app with two streams); the parent
// checks the child exits cleanly and ran this test, so a -test.run pattern that selects nothing cannot pass.
func TestBkEmitOnUnknownStreamCrashesProcess(t *testing.T) {
	if os.Getenv("BK_CHILD") == "emit-unknown-stream" { //nolint:forbidigo // PERMANENT reason="the child-process marker: the child runs the crashing scenario" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		ctx := rtCeiling(t)
		r := rtStart(t, runtime.Config{Shards: 1}, bkApp(t, 0, 7, func(event.Event) error { return nil }))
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

// ---- Close and queued outputs after stop ----

// Once Close has stopped the runtime, each flusher finishes its current Sink call and drops the outputs queued behind
// it. Each of 12 tries holds a sink in its first call with the rest of its outputs queued, runs Close under an expired
// context, releases the hold and closes again: the held sink must have been called exactly once. The flusher checks
// for the stop again after taking an item, so a select that picks its queue over the stop signal still delivers
// nothing after stop.
func TestBkCloseDeliversAfterStop(t *testing.T) {
	const tries = 12
	extra := 0
	for try := 0; try < tries; try++ {
		ctx := rtCeiling(t)
		hold := newRTHold()
		hold.arm()
		var held atomic.Int64
		var free atomic.Int64
		freeAll := make(chan struct{})
		const n = 20 // n events release n-1 outputs
		r, err := runtime.Start(runtime.Config{Shards: 1, SinkQueue: 64, Now: rtNow}, []runtime.App{bkApp(t, 0, 1,
			func(event.Event) error { held.Add(1); hold.at(); return nil },
			func(event.Event) error {
				if free.Add(1) == n-1 {
					close(freeAll)
				}
				return nil
			})})
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < n; i++ {
			rtSend(t, ctx, r, 0, rtEv(0, rtAt(float64(i)), rtStr("a")))
		}
		rtWait(t, ctx, hold.entered, "the held sink's first call")
		rtWait(t, ctx, freeAll, "the free sink receiving every output (so the held sink's queue holds the rest)")
		expired, cancel := bkExpired()
		if err := r.Close(expired); err == nil {
			t.Fatalf("try %d: Close with a held sink and an expired context: nil, want the context's error", try)
		}
		cancel()
		hold.free()
		if err := r.Close(ctx); err != nil {
			t.Fatalf("try %d: second Close: %v", try, err)
		}
		if got := held.Load(); got != 1 {
			extra += int(got - 1)
		}
	}
	if extra != 0 {
		t.Fatalf("over %d tries, the held sink was called %d more times after Close had stopped the runtime; design §6: the flusher finishes its current call and drops the rest", tries, extra)
	}
}

// ---- guards ----

// bkGoroutinesBack waits until the goroutine count is at most base, to a deadline.
func bkGoroutinesBack(t *testing.T, base int, what string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for goruntime.NumGoroutine() > base {
		if time.Now().After(deadline) {
			buf := make([]byte, 1<<16)
			nb := goruntime.Stack(buf, true)
			t.Fatalf("%s: %d goroutines, want <= %d\n%s", what, goruntime.NumGoroutine(), base, buf[:nb])
		}
		goruntime.Gosched()
	}
}

// Close during traffic: a Send racing it is refused, Close twice is nil, and no goroutine is left (every entry point
// after Close is TestClosedRuntimeIsErrClosedFirst's).
func TestBkGuardAfterCloseAndLeaks(t *testing.T) {
	ctx := rtCeiling(t)
	base := goruntime.NumGoroutine()
	for try := 0; try < 20; try++ {
		r, err := runtime.Start(runtime.Config{Shards: 4, Mailbox: 1, Intake: 1, SinkQueue: 1, TickEvery: time.Millisecond, Now: rtNow},
			[]runtime.App{bkApp(t, 0, 1, func(event.Event) error { return nil }), bkApp(t, 0, 1, func(event.Event) error { return nil })})
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for a := 0; a < 2; a++ {
			wg.Add(1)
			go func(a int) {
				defer wg.Done()
				for i := 0; ; i++ {
					if err := r.Send(ctx, runtime.AppID(a), rtEv(0, rtAt(float64(i)), rtStr(fmt.Sprint(i%7)))); err != nil {
						// Close drains and removes each app before it stops, so a Send during Close
						// sees ErrDrained, then ErrRemoved, for either app before ErrClosed.
						if !errors.Is(err, runtime.ErrClosed) && !errors.Is(err, runtime.ErrDrained) && !errors.Is(err, runtime.ErrRemoved) {
							t.Errorf("Send during Close: %v, want ErrClosed, ErrDrained or ErrRemoved", err)
						}
						if errors.Is(err, runtime.ErrDrained) || errors.Is(err, runtime.ErrRemoved) {
							continue // drained or removed by Close: keep calling until Close
						}
						return
					}
				}
			}(a)
		}
		go func() { _, _ = r.Drain(ctx, 1) }()
		if err := r.Close(ctx); err != nil {
			t.Fatalf("Close during traffic: %v", err)
		}
		wg.Wait()
		if err := r.Close(ctx); err != nil {
			t.Fatalf("second Close: %v", err)
		}
	}
	bkGoroutinesBack(t, base+2, "after 20 runtimes closed during traffic") // +2: a Drain goroutine may still be returning
}

// Tiny capacities, many apps and shards, bursty senders, Stats and Ticks interleaved: every Send's output has been
// through the sink when its app's Drain returns, per key in seq order; nothing is lost.
func TestBkGuardTinyCapacityDrainFlushesEverything(t *testing.T) {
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
		as = append(as, bkApp(t, 0, 1, func(e event.Event) error {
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
func TestBkGuardSendRacingDrainNeverLost(t *testing.T) {
	for try := 0; try < 40; try++ {
		ctx := rtCeiling(t)
		var got atomic.Int64
		r := rtStart(t, runtime.Config{Shards: 3, Mailbox: 1, Intake: 2, SinkQueue: 1}, bkApp(t, 0, 1, func(event.Event) error { got.Add(1); return nil }))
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

// Every key type, across 1 and 5 shards: each key value is born once (one instance on one shard), and -0.0 and +0.0
// are one key; the per-key release records are equal across shard counts. Then, per scalar key type on 1 and 4 shards
// (a subtest each): stream "in" (Delay 0; [key T]); rule R keyed by key (KeyType T), TTL 1 h; six events at 1..6 s with
// keys k[i mod 3]; Drain releases all. Expected (Seq = i + 1, ts = i + 1 s): k0 gets #1, #4; k1 #2, #5; k2 #3, #6 —
// except float, whose k0 = −0.0 and k1 = +0.0 are one key f0 (stored +0.0) with #1, #2, #4, #5. Every key has one
// birth.
func TestBkGuardEveryKeyTypeOneInstance(t *testing.T) {
	types := []event.Type{event.TString, event.TInt, event.TFloat, event.TBool, event.TTimestamp, event.TDuration}
	vals := func(ty event.Type, i int) event.Value {
		switch ty {
		case event.TString:
			return rtStr(fmt.Sprint("s", i%4))
		case event.TInt:
			return rtInt(int64(i%4) - 2)
		case event.TFloat:
			fs := []float64{0, -1.5, 2.25, 0}
			v := rtFloat(fs[i%4])
			if i%8 == 3 {
				v.F = -v.F // -0.0
			}
			return v
		case event.TBool:
			return event.Value{Kind: event.TBool, B: i%2 == 0}
		case event.TTimestamp:
			return event.Value{Kind: event.TTimestamp, T: rtT0 + int64(i%4)}
		}
		return event.Value{Kind: event.TDuration, D: int64(i % 4)}
	}
	run := func(shards int) (map[string][]string, map[string][]string) {
		ctx := rtCeiling(t)
		log, births := newRTLog(), newRTLog()
		var attrs []event.Attr
		var rules []runtime.Rule
		for i, ty := range types {
			attrs = append(attrs, rtAttr(fmt.Sprint("a", i), ty))
			rules = append(rules, runtime.Rule{Name: fmt.Sprint("R", i), Inputs: []int{0}, KeyAttrs: [][]int{{i}}, KeyTypes: []event.Type{ty}, TTL: 3600 * rtSec,
				NewBody: rtBodies(rtBody{rule: fmt.Sprint("R", i), log: log, births: births})})
		}
		rules = append(rules, runtime.Rule{Name: "L", Inputs: []int{0}, KeyTypes: []event.Type{event.TString}, NewBody: rtBodies(rtBody{rule: "L", log: log, births: births})})
		r := rtStart(t, runtime.Config{Shards: shards, Mailbox: 1, Intake: 1}, runtime.App{
			Streams: []clock.StreamSpec{rtSrc("in", 0)}, Schemas: []event.Schema{rtSchema(t, "in", attrs...)}, Rules: rules,
		})
		for i := 0; i < 40; i++ {
			var vs []event.Value
			for _, ty := range types {
				vs = append(vs, vals(ty, i))
			}
			rtSend(t, ctx, r, 0, rtEv(0, rtAt(float64(i)), vs...))
		}
		rtDrain(t, ctx, r, 0)
		b := births.snapshot()
		for k, v := range b {
			if len(v) != 1 {
				t.Errorf("shards %d: %s born %d times: %v", shards, k, len(v), v)
			}
		}
		return log.snapshot(), b
	}
	l1, b1 := run(1)
	l5, b5 := run(5)
	if len(b1) != len(b5) || len(b1) != 4+4+3+2+4+4+1 {
		t.Errorf("keys: 1 shard %d, 5 shards %d, want %d", len(b1), len(b5), 4+4+3+2+4+4+1)
	}
	for k, v := range l1 {
		if !rtEqual(v, l5[k]) {
			t.Errorf("%s: 1 shard %v, 5 shards %v", k, v, l5[k])
		}
	}
	ev := func(i int) string { return fmt.Sprintf("ev s0#%d @%d", i, int64(i)*rtSec) }
	for _, c := range []struct {
		ty   event.Type
		keys [3]event.Value
		want map[string][]string
	}{
		{event.TInt, [3]event.Value{rtInt(-7), rtInt(0), rtInt(1 << 40)},
			map[string][]string{"i-7": {ev(1), ev(4)}, "i0": {ev(2), ev(5)}, "i1099511627776": {ev(3), ev(6)}}},
		{event.TFloat, [3]event.Value{rtFloat(math.Copysign(0, -1)), rtFloat(0), rtFloat(2.5)},
			map[string][]string{"f0": {ev(1), ev(2), ev(4), ev(5)}, "f2.5": {ev(3), ev(6)}}},
		{event.TBool, [3]event.Value{{Kind: event.TBool, B: true}, {Kind: event.TBool, B: false}, {Kind: event.TBool, B: true}},
			map[string][]string{"btrue": {ev(1), ev(3), ev(4), ev(6)}, "bfalse": {ev(2), ev(5)}}},
		{event.TTimestamp, [3]event.Value{{Kind: event.TTimestamp, T: rtT0}, {Kind: event.TTimestamp, T: 0}, {Kind: event.TTimestamp, T: -1}},
			map[string][]string{fmt.Sprintf("t%d", rtT0): {ev(1), ev(4)}, "t0": {ev(2), ev(5)}, "t-1": {ev(3), ev(6)}}},
		{event.TDuration, [3]event.Value{{Kind: event.TDuration, D: 1}, {Kind: event.TDuration, D: 60000}, {Kind: event.TDuration, D: 0}},
			map[string][]string{"d1": {ev(1), ev(4)}, "d60000": {ev(2), ev(5)}, "d0": {ev(3), ev(6)}}},
	} {
		for _, shards := range []int{1, 4} {
			t.Run(fmt.Sprintf("%v/shards=%d", c.ty, shards), func(t *testing.T) {
				ctx := rtCeiling(t)
				log, births := newRTLog(), newRTLog()
				body := rtBodies(rtBody{rule: "R", onEvent: func(b *rtBody, in *partition.Instance, e event.Event) {
					log.add(cvKey(in.Key.First), fmt.Sprintf("ev s%d#%d @%d", e.StreamID, e.Seq, e.Ts-rtT0))
				}})
				newBody := func(emit runtime.Emit) partition.Body {
					b := body(emit).(*rtBody)
					b.births = births
					return b
				}
				app := runtime.App{
					Streams: []clock.StreamSpec{rtSrc("in", 0)},
					Schemas: []event.Schema{rtSchema(t, "in", rtAttr("key", c.ty))},
					Rules:   []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{c.ty}, TTL: 3600 * rtSec, NewBody: newBody}},
				}
				r := rtStart(t, runtime.Config{Shards: shards}, app)
				for i := 0; i < 6; i++ {
					rtSend(t, ctx, r, 0, rtEv(0, rtAt(float64(i+1)), c.keys[i%3]))
				}
				rtDrain(t, ctx, r, 0)
				got := log.snapshot()
				if len(got) != len(c.want) {
					t.Errorf("keys %v, want %v", got, c.want)
				}
				for k, w := range c.want {
					if !rtEqual(got[k], w) {
						t.Errorf("%s: %v, want %v", k, got[k], w)
					}
				}
				for k, b := range births.snapshot() {
					if len(b) != 1 {
						t.Errorf("%s: births %v, want one", k, b)
					}
				}
			})
		}
	}
}

// A panic storm in every body hook, sinks that panic and fail, tiny capacities: nothing crashes, Drain returns,
// and the counters add up.
func TestBkGuardPanicStorm(t *testing.T) {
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
	app := bkApp(t, 0, 1,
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
