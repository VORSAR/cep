package cep_test

// The app lifecycle through the facade: Deploy, Start, Stop, Undeploy and Close, and the transition table.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep"
	cepio "github.com/vorsar/cep/io"
	"github.com/vorsar/cep/io/inmemory"
)

// TestLifecycleErrors: inactive at Deploy; Start activates; Stop reports; Start after Stop is ErrStopped (a restart
// is a new Deploy); SendRow after Stop is ErrStopped, after Undeploy ErrUndeployed; Undeploy twice.
func TestLifecycleErrors(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("RiskAlerts")
	h := fcDeploy(t, ctx, r, "09", fcExample(t, "09-params-and-quoting.cep"), bind)
	in := fcInput(t, h, "agent-events")
	if err := in.SendRow(ctx, "", fcAgentEvent("a1", 0.9, "prod", fcAt(1))); !errors.Is(err, cep.ErrNotStarted) {
		t.Errorf("SendRow before Start: %v; want ErrNotStarted", err)
	}
	fcStart(t, ctx, h)
	if err := h.Start(ctx); !errors.Is(err, cep.ErrStarted) {
		t.Errorf("Start twice: %v; want ErrStarted", err)
	}
	fcSend(t, ctx, in, fcAgentEvent("a1", 0.9, "prod", fcAt(1)))
	rep := fcStop(t, ctx, h)
	if rep.UnfiredTimers != 0 || len(rep.SourceErrors) != 0 {
		t.Errorf("StopReport %+v; want UnfiredTimers 0 and no source errors", rep)
	}
	if n := len(sink.Received()); n != 1 {
		t.Errorf("%d outputs after Stop; want 1", n)
	}
	if err := in.SendRow(ctx, "", fcAgentEvent("a1", 0.9, "prod", fcAt(2))); !errors.Is(err, cep.ErrStopped) {
		t.Errorf("SendRow after Stop: %v; want ErrStopped", err)
	}
	if err := h.Start(ctx); !errors.Is(err, cep.ErrStopped) {
		t.Errorf("Start after Stop: %v; want ErrStopped: a stopped app does not start again", err)
	}
	if rep2, err := h.Stop(ctx); err != nil || rep2.UnfiredTimers != rep.UnfiredTimers {
		t.Errorf("Stop twice: %+v, %v; want the same report, nil", rep2, err)
	}
	if err := h.Undeploy(ctx); err != nil {
		t.Fatalf("Undeploy: %v", err)
	}
	if err := in.SendRow(ctx, "", fcAgentEvent("a1", 0.9, "prod", fcAt(3))); !errors.Is(err, cep.ErrUndeployed) {
		t.Errorf("SendRow after Undeploy: %v; want ErrUndeployed", err)
	}
	if err := h.Undeploy(ctx); !errors.Is(err, cep.ErrUndeployed) {
		t.Errorf("Undeploy twice: %v; want ErrUndeployed", err)
	}
	h2 := fcDeploy(t, ctx, r, "09b", fcExample(t, "09-params-and-quoting.cep"), bind)
	if err := h2.Undeploy(ctx); err != nil {
		t.Errorf("Undeploy without Start: %v; want nil: an app never started undeploys", err)
	}
}

// fcState makes a handle in one of the lifecycle's states.
type fcState string

const (
	fcDeployed   fcState = "deployed"
	fcStarted    fcState = "started"
	fcStopped    fcState = "stopped"
	fcUndeployed fcState = "undeployed"
)

func fcAppInState(t *testing.T, ctx context.Context, r *cep.Runtime, s fcState) *cep.AppHandle {
	t.Helper()
	_, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "tbl-"+string(s), fcTableSrc, bind)
	switch s {
	case fcStarted:
		fcStart(t, ctx, h)
	case fcStopped:
		fcStart(t, ctx, h)
		fcStop(t, ctx, h)
	case fcUndeployed:
		if err := h.Undeploy(ctx); err != nil {
			t.Fatalf("Undeploy: %v", err)
		}
	}
	return h
}

// TestLifecycleTable: one sub-test per cell of the transition table.
func TestLifecycleTable(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	want := map[fcState]error{fcDeployed: cep.ErrNotStarted, fcStopped: cep.ErrStopped, fcUndeployed: cep.ErrUndeployed}
	for _, s := range []fcState{fcDeployed, fcStarted, fcStopped, fcUndeployed} {
		t.Run(string(s), func(t *testing.T) {
			h := fcAppInState(t, ctx, r, s)
			in, err := h.Input("S")
			if err != nil {
				t.Fatalf("Input in %s: %v; want the handle", s, err)
			}
			tb, err := h.Table("T")
			if err != nil {
				t.Fatalf("Table in %s: %v; want the handle", s, err)
			}
			row := func(w cepio.RowWriter) error { w.SetString(0, "k"); w.SetInt(1, 1); return nil }
			key := func(w cepio.RowWriter) error { w.SetString(0, "k"); return nil }
			calls := map[string]func() error{
				"SendRow":  func() error { return in.SendRow(ctx, "", fcKey("k", fcAt(1))) },
				"EndBatch": func() error { return in.EndBatch(ctx, "b") },
				"Upsert":   func() error { return tb.Upsert(ctx, row) },
				"Delete":   func() error { return tb.Delete(ctx, key) },
				"Load":     func() error { return tb.Load(ctx, []func(cepio.RowWriter) error{row}) },
			}
			for name, call := range calls {
				err := call()
				if w := want[s]; w != nil && !errors.Is(err, w) {
					t.Errorf("%s in %s: %v; want %v", name, s, err, w)
				} else if w == nil && err != nil {
					t.Errorf("%s in %s: %v; want ok", name, s, err)
				}
			}
			st, err := h.Stats(ctx)
			if err != nil {
				t.Errorf("Stats in %s: %v; want rows", s, err)
			} else if _, ok := st.Streams["S"]; !ok {
				t.Errorf("Stats in %s has no row for S: %+v", s, st)
			}
			switch s {
			case fcDeployed:
				if err := h.Start(ctx); err != nil {
					t.Errorf("Start in deployed: %v; want started", err)
				}
			case fcStarted:
				if err := h.Start(ctx); !errors.Is(err, cep.ErrStarted) {
					t.Errorf("Start in started: %v; want ErrStarted", err)
				}
				if _, err := h.Stop(ctx); err != nil {
					t.Errorf("Stop in started: %v; want the report", err)
				}
			case fcStopped:
				if err := h.Start(ctx); !errors.Is(err, cep.ErrStopped) {
					t.Errorf("Start in stopped: %v; want ErrStopped", err)
				}
				if _, err := h.Stop(ctx); err != nil {
					t.Errorf("Stop in stopped: %v; want the same report, nil", err)
				}
				if err := h.Undeploy(ctx); err != nil {
					t.Errorf("Undeploy in stopped: %v; want undeployed", err)
				}
			case fcUndeployed:
				if err := h.Start(ctx); !errors.Is(err, cep.ErrUndeployed) {
					t.Errorf("Start in undeployed: %v; want ErrUndeployed", err)
				}
				if _, err := h.Stop(ctx); !errors.Is(err, cep.ErrUndeployed) {
					t.Errorf("Stop in undeployed: %v; want ErrUndeployed", err)
				}
				if err := h.Undeploy(ctx); !errors.Is(err, cep.ErrUndeployed) {
					t.Errorf("Undeploy in undeployed: %v; want ErrUndeployed", err)
				}
			}
		})
	}
	t.Run("deployed/Stop", func(t *testing.T) {
		h := fcAppInState(t, ctx, r, fcDeployed)
		rep, err := h.Stop(ctx)
		if err != nil || rep.UnfiredTimers != 0 || len(rep.SourceErrors) != 0 {
			t.Errorf("Stop in deployed: %+v, %v; want StopReport{}, nil", rep, err)
		}
		if err := h.Start(ctx); !errors.Is(err, cep.ErrStopped) {
			t.Errorf("Start after a Stop of a deployed app: %v; want ErrStopped", err)
		}
	})
	t.Run("deployed/Undeploy", func(t *testing.T) {
		h := fcAppInState(t, ctx, r, fcDeployed)
		if err := h.Undeploy(ctx); err != nil {
			t.Errorf("Undeploy in deployed: %v; want undeployed", err)
		}
	})
	t.Run("started/Undeploy", func(t *testing.T) {
		h := fcAppInState(t, ctx, r, fcStarted)
		if err := h.Undeploy(ctx); err != nil {
			t.Errorf("Undeploy in started: %v; want stop, then undeployed", err)
		}
		if _, err := h.Stop(ctx); !errors.Is(err, cep.ErrUndeployed) {
			t.Errorf("Stop after Undeploy: %v; want ErrUndeployed", err)
		}
	})
	t.Run("closed", func(t *testing.T) {
		r2, err := cep.New(cep.Config{Now: fcNow})
		if err != nil {
			t.Fatalf("cep.New: %v", err)
		}
		h := fcAppInState(t, ctx, r2, fcStarted)
		in := fcInput(t, h, "S")
		if err := r2.Close(ctx); err != nil {
			t.Fatalf("Close: %v", err)
		}
		for name, call := range map[string]func() error{
			"Start":    func() error { return h.Start(ctx) },
			"Stop":     func() error { _, err := h.Stop(ctx); return err },
			"Undeploy": func() error { return h.Undeploy(ctx) },
			"SendRow":  func() error { return in.SendRow(ctx, "", fcKey("k", fcAt(1))) },
			"Stats":    func() error { _, err := h.Stats(ctx); return err },
			"Deploy":   func() error { _, err := r2.Deploy(ctx, "x", fcTableSrc); return err },
		} {
			if err := call(); !errors.Is(err, cep.ErrClosed) {
				t.Errorf("%s on a closed runtime: %v; want ErrClosed", name, err)
			}
		}
		if err := r2.Close(ctx); err != nil {
			t.Errorf("second Close: %v; want nil", err)
		}
	})
	t.Run("deploy twice with one name", func(t *testing.T) {
		fcDeploy(t, ctx, r, "same", fcTableSrc)
		fcDeploy(t, ctx, r, "same", fcTableSrc)
	})
}

// TestStopClosesSourcesBeforeTheDrain: Stop cancels the source first and waits for Open to return before the
// barrier; the row the source emits after its ctx ended is refused with ErrStopped (the app is draining: Stop's phase
// change precedes the cancel), and Open had returned the moment Stop returned.
func TestStopClosesSourcesBeforeTheDrain(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("RiskAlerts")
	var returned atomic.Bool
	var last atomic.Value
	emitted := make(chan struct{})
	src := fcFuncSource(func(sctx context.Context, emit cepio.Emitter) error {
		if err := emit.Emit(sctx, "", fcAgentEvent("a1", 0.9, "prod", fcAt(1))); err != nil {
			return err
		}
		close(emitted)
		<-sctx.Done()
		last.Store(emit.Emit(context.Background(), "", fcAgentEvent("a2", 0.9, "prod", fcAt(2))))
		returned.Store(true)
		return sctx.Err()
	})
	h := fcDeploy(t, ctx, r, "09", fcExample(t, "09-params-and-quoting.cep"), bind, cep.WithSource("agent-events", src))
	fcStart(t, ctx, h)
	select {
	case <-emitted:
	case <-ctx.Done():
		t.Fatalf("ceiling hit waiting for the source's first emit: %v", ctx.Err())
	}
	rep := fcStop(t, ctx, h)
	if !returned.Load() {
		t.Error("Open had not returned when Stop returned; want the source awaited before the drain")
	}
	if len(rep.SourceErrors) != 0 {
		t.Errorf("SourceErrors %v; want none (context.Canceled excluded)", rep.SourceErrors)
	}
	if err, _ := last.Load().(error); !errors.Is(err, cep.ErrStopped) {
		t.Errorf("the Emit after ctx ended: %v; want ErrStopped (the app is draining)", err)
	}
	if n := len(sink.Received()); n != 1 {
		t.Errorf("%d outputs; want 1", n)
	}
	if st := fcStats(t, ctx, h); st.Streams["agent-events"].AfterDrain != 0 {
		t.Errorf("AfterDrain %d; want 0 (refused on the caller's side, before the router)", st.Streams["agent-events"].AfterDrain)
	}
}

// TestOpenErrorIsReported: a source whose Open returns an error at once → StopReport.SourceErrors[stream].
func TestOpenErrorIsReported(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	_, bind := fcSink("RiskAlerts")
	boom := errors.New("the feed is down")
	src := fcFuncSource(func(context.Context, cepio.Emitter) error { return boom })
	h := fcDeploy(t, ctx, r, "09", fcExample(t, "09-params-and-quoting.cep"), bind, cep.WithSource("agent-events", src))
	fcStart(t, ctx, h)
	rep := fcStop(t, ctx, h)
	if !errors.Is(rep.SourceErrors["agent-events"], boom) {
		t.Errorf("SourceErrors %v; want agent-events → %v", rep.SourceErrors, boom)
	}
}

// TestUndeployCancelsTheSinksContext: a sink that blocks until its ctx ends; Undeploy returns nil and
// the sink saw ctx done (after the drain's flush markers passed).
func TestUndeployCancelsTheSinksContext(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	var sawDone atomic.Bool
	entered := make(chan struct{})
	sink := &fcFuncSink{mode: cepio.Append, write: func(wctx context.Context, e cepio.OutEvent) error {
		close(entered)
		<-wctx.Done()
		sawDone.Store(true)
		return wctx.Err()
	}}
	h := fcDeploy(t, ctx, r, "09", fcExample(t, "09-params-and-quoting.cep"), cep.WithSink("RiskAlerts", sink))
	fcStart(t, ctx, h)
	fcSend(t, ctx, fcInput(t, h, "agent-events"), fcAgentEvent("a1", 0.9, "prod", fcAt(1)))
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatalf("ceiling hit waiting for the sink to enter Write: %v", ctx.Err())
	}
	short, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if _, err := h.Stop(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Stop with a Write that never returns: %v; want DeadlineExceeded: Stop ends at its deadline while the sink still blocks", err)
	}
	if err := h.Undeploy(ctx); err != nil { // removes the stopped app: its sinks' context ends before the flushers are awaited
		t.Errorf("Undeploy: %v; want nil", err)
	}
	if !sawDone.Load() {
		t.Error("the sink's ctx was not cancelled by Undeploy")
	}
}

// TestCloseStopsAppsInReverseDeployOrder: two deploys of 09, each its own sink and source; Close stops app 2 before
// app 1 (its source returned first), and each sink has its own outputs only.
func TestCloseStopsAppsInReverseDeployOrder(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r, err := cep.New(cep.Config{Now: fcNow})
	if err != nil {
		t.Fatalf("cep.New: %v", err)
	}
	var seq atomic.Int64
	type app struct {
		sink      *inmemory.Sink
		lastWrite atomic.Int64
		returned  atomic.Int64
		h         *cep.AppHandle
	}
	apps := make([]*app, 2)
	emitted := make(chan struct{}, 2) // Close before the sources emitted would refuse their rows
	for i := range apps {
		a := &app{sink: &inmemory.Sink{}}
		apps[i] = a
		wrap := &fcFuncSink{mode: cepio.Append, write: func(wctx context.Context, e cepio.OutEvent) error {
			err := a.sink.Write(wctx, e)
			a.lastWrite.Store(seq.Add(1))
			return err
		}}
		src := fcFuncSource(func(sctx context.Context, emit cepio.Emitter) error {
			for j, agent := range []string{"a1", "a2", "a3"} {
				if err := emit.Emit(sctx, "", fcAgentEvent(agent, 0.9, "prod", fcAt(float64(j+1)))); err != nil {
					return err
				}
			}
			emitted <- struct{}{}
			<-sctx.Done()
			a.returned.Store(seq.Add(1))
			return nil
		})
		a.h = fcDeploy(t, ctx, r, "09", fcExample(t, "09-params-and-quoting.cep"), cep.WithSink("RiskAlerts", wrap), cep.WithSource("agent-events", src))
		fcStart(t, ctx, a.h)
	}
	for range apps {
		select {
		case <-emitted:
		case <-ctx.Done():
			t.Fatalf("ceiling hit waiting for the sources' emits: %v", ctx.Err())
		}
	}
	if err := r.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// Example 09's rule is rate-limited (`output first every`, one
	// alert per lookback), so each app emits one output for its three events; and an on-arrival rule's outputs go out
	// as the events arrive, so the reverse order of Close is read from the sources' cancellation, not the writes.
	for i, a := range apps {
		if n := len(a.sink.Received()); n != 1 {
			t.Errorf("app %d: %d outputs; want its own 1 (example 09 rate-limits)", i, n)
		}
	}
	if !(apps[1].returned.Load() < apps[0].returned.Load()) {
		t.Errorf("sources returned app1 %d, app0 %d; want app 1's before app 0's", apps[1].returned.Load(), apps[0].returned.Load())
	}
	if apps[0].lastWrite.Load() == 0 || apps[1].lastWrite.Load() == 0 {
		t.Errorf("writes app0 %d, app1 %d; want both apps' outputs written before Close returned", apps[0].lastWrite.Load(), apps[1].lastWrite.Load())
	}
}

// endsAfterFirstCheck is a context whose first Err returns nil and every later Err context.Canceled; Done closes at
// the second Err. Inside Start it ends the context after the activation was queued and before anything later.
type endsAfterFirstCheck struct {
	context.Context
	mu     sync.Mutex
	checks int
	done   chan struct{}
}

func (c *endsAfterFirstCheck) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.checks++
	switch c.checks {
	case 1:
		return nil
	case 2:
		close(c.done)
	}
	return context.Canceled
}

func (c *endsAfterFirstCheck) Done() <-chan struct{} { return c.done }

// TestAStartWithAnEndedContextLeavesTheAppStartable: a Start whose context has already ended fails with
// context.Canceled before the activation and leaves the app as it was (Start's doc), so a second Start returns nil
// and the starting row is in T before the first event.
func TestAStartWithAnEndedContextLeavesTheAppStartable(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	row := func(w cepio.RowWriter) error {
		w.SetString(w.AttrIndex("k"), "a")
		w.SetInt(w.AttrIndex("v"), 1)
		return nil
	}
	h := fcDeploy(t, ctx, r, "tbl", fcTableSrc, bind, cep.WithTableRows("T", row))
	ended, cancel := context.WithCancel(ctx)
	cancel()
	if err := h.Start(ended); !errors.Is(err, context.Canceled) {
		t.Fatalf("Start with an ended context: %v; want context.Canceled", err)
	}
	if err := h.Start(ctx); err != nil {
		t.Fatalf("Start after a Start refused for its ended context: %v; want nil (the refusal left the app as it was)", err)
	}
	in := fcInput(t, h, "S")
	fcSend(t, ctx, in, fcKey("a", fcAt(1)))
	fcSend(t, ctx, in, fcKey("b", fcAt(2)))
	fcStop(t, ctx, h)
	if recs := sink.Received(); len(recs) != 1 || recs[0].Values[0] != "b" {
		t.Errorf("outputs %+v; want exactly b (a was in T before the first event)", recs)
	}
}

// TestAStartWhoseContextEndsMidwayLeavesTheAppStartable: Start either completes, starting rows included, or leaves
// the app startable; the starting row is in T before the first event either way.
func TestAStartWhoseContextEndsMidwayLeavesTheAppStartable(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	row := func(w cepio.RowWriter) error {
		w.SetString(w.AttrIndex("k"), "a")
		w.SetInt(w.AttrIndex("v"), 1)
		return nil
	}
	h := fcDeploy(t, ctx, r, "tbl", fcTableSrc, bind, cep.WithTableRows("T", row))
	sctx := &endsAfterFirstCheck{Context: context.Background(), done: make(chan struct{})}
	if first := h.Start(sctx); first != nil {
		if err := h.Start(ctx); err != nil {
			t.Fatalf("Start after a Start that failed with %v: %v; want nil (a failed Start leaves the app startable)", first, err)
		}
	}
	in := fcInput(t, h, "S")
	fcSend(t, ctx, in, fcKey("a", fcAt(1)))
	fcSend(t, ctx, in, fcKey("b", fcAt(2)))
	fcStop(t, ctx, h)
	if recs := sink.Received(); len(recs) != 1 || recs[0].Values[0] != "b" {
		t.Errorf("outputs %+v; want exactly b (a was in T before the first event)", recs)
	}
}

// TestCloseRefusesADeployOnceItHasBegun: Close refuses new apps from the moment it starts,
// before its snapshot of the apps. The window is forced: app "held" has a source that waits for its cancellation
// and a sink whose Write holds the drain; once the source is cancelled, Close has taken its snapshot and is inside
// held's drain, and a Deploy then must get ErrClosed, not be registered after the snapshot and never drained.
func TestCloseRefusesADeployOnceItHasBegun(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r, err := cep.New(cep.Config{Now: fcNow})
	if err != nil {
		t.Fatalf("cep.New: %v", err)
	}
	release := make(chan struct{})
	var once sync.Once
	free := func() { once.Do(func() { close(release) }) }
	t.Cleanup(free)
	entered := make(chan struct{}, 1)
	sink := &fcFuncSink{mode: cepio.Append, write: func(wctx context.Context, e cepio.OutEvent) error {
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-release:
			return nil
		case <-wctx.Done():
			return wctx.Err()
		}
	}}
	cancelled := make(chan struct{})
	src := fcFuncSource(func(sctx context.Context, emit cepio.Emitter) error {
		if err := emit.Emit(sctx, "", fcAgentEvent("a1", 0.9, "prod", fcAt(1))); err != nil {
			return err
		}
		<-sctx.Done()
		close(cancelled)
		return nil
	})
	h := fcDeploy(t, ctx, r, "held", fcExample(t, ex09), cep.WithSink("RiskAlerts", sink), cep.WithSource("agent-events", src))
	fcStart(t, ctx, h)
	select {
	case <-entered: // the alert is in the sink's Write, held
	case <-ctx.Done():
		t.Fatalf("ceiling hit waiting for the sink to hold the alert: %v", ctx.Err())
	}
	// idle is deployed and never started: Close has begun when its Start comes (the Start case).
	idle := fcDeploy(t, ctx, r, "idle", fcExample(t, ex07))
	closed := make(chan error, 1)
	go func() { closed <- r.Close(ctx) }()
	select {
	case <-cancelled: // Close is draining held: its snapshot is taken
	case <-ctx.Done():
		t.Fatalf("ceiling hit waiting for Close to cancel held's source: %v", ctx.Err())
	}
	late, err := r.Deploy(ctx, "late", fcExample(t, ex09))
	if !errors.Is(err, cep.ErrClosed) || late != nil {
		t.Errorf("Deploy while Close drains: handle %v, error %v; want ErrClosed and no handle", late != nil, err)
	}
	if err := idle.Start(ctx); !errors.Is(err, cep.ErrClosed) {
		t.Errorf("Start while Close drains: %v; want ErrClosed", err)
	}
	free()
	select {
	case err := <-closed:
		if err != nil {
			t.Errorf("Close: %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("ceiling hit waiting for Close: %v", ctx.Err())
	}
}

// TestDeployOnAClosedRuntimeIsErrClosed: Deploy after Close is ErrClosed, whatever the program —
// an invalid one included; the closed runtime is checked before the program is read.
func TestDeployOnAClosedRuntimeIsErrClosed(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r, err := cep.New(cep.Config{Now: fcNow})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Close(ctx); err != nil {
		t.Fatal(err)
	}
	for name, src := range map[string]string{"valid": fcFwdSrc, "invalid": "language cep/0.1;\nrule R from Nowhere;\n"} {
		if _, err := r.Deploy(ctx, name, src); !errors.Is(err, cep.ErrClosed) {
			t.Errorf("Deploy of a %s program after Close: %v; want ErrClosed", name, err)
		}
	}
}

func TestDeployDuringCloseCallsNoFactory(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r, err := cep.New(cep.Config{Now: fcNow})
	if err != nil {
		t.Fatalf("cep.New: %v", err)
	}
	release := make(chan struct{})
	var once sync.Once
	free := func() { once.Do(func() { close(release) }) }
	t.Cleanup(free)
	entered := make(chan struct{}, 1)
	sink := &fcFuncSink{mode: cepio.Append, write: func(wctx context.Context, e cepio.OutEvent) error {
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-release:
			return nil
		case <-wctx.Done():
			return wctx.Err()
		}
	}}
	cancelled := make(chan struct{})
	src := fcFuncSource(func(sctx context.Context, emit cepio.Emitter) error {
		if err := emit.Emit(sctx, "", fcAgentEvent("a1", 0.9, "prod", fcAt(1))); err != nil {
			return err
		}
		<-sctx.Done()
		close(cancelled)
		return nil
	})
	h := fcDeploy(t, ctx, r, "held", fcExample(t, ex09), cep.WithSink("RiskAlerts", sink), cep.WithSource("agent-events", src))
	fcStart(t, ctx, h)
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatalf("ceiling hit waiting for the sink to hold the alert: %v", ctx.Err())
	}
	closed := make(chan error, 1)
	go func() { closed <- r.Close(ctx) }()
	select {
	case <-cancelled: // Close is in its walk, draining held
	case <-ctx.Done():
		t.Fatalf("ceiling hit waiting for Close to cancel held's source: %v", ctx.Err())
	}
	f := &efCounting{}
	if _, err := r.Deploy(ctx, "late", efAnnotated(t), cep.WithConnectors(f)); !errors.Is(err, cep.ErrClosed) {
		t.Errorf("Deploy during Close: %v; want ErrClosed", err)
	}
	if n := f.sources.Load() + f.sinks.Load(); n != 0 {
		t.Errorf("Deploy during Close called the connector factory %d time(s); want none", n)
	}
	free()
	select {
	case err := <-closed:
		if err != nil {
			t.Errorf("Close: %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("ceiling hit waiting for Close: %v", ctx.Err())
	}
}

// TestARepeatedCloseWaitsForAStuckSinkThenReturnsNil (cep.Runtime.Close's doc): a Close
// that gave up at its deadline on a sink ignoring its context, then a second Close.
func TestARepeatedCloseWaitsForAStuckSinkThenReturnsNil(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r, err := cep.New(cep.Config{Now: fcNow})
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	entered := make(chan struct{}, 1)
	stuck := &fcFuncSink{mode: cepio.Append, write: func(_ context.Context, _ cepio.OutEvent) error {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release // ignores its context
		return nil
	}}
	h := fcDeploy(t, ctx, r, "stuck", fcFwdSrc, cep.WithSink("O", stuck))
	fcStart(t, ctx, h)
	fcSend(t, ctx, fcInput(t, h, "S"), fcRow("x", 1, fcAt(1)))
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("the sink was never called")
	}
	c1, cancel1 := context.WithTimeout(ctx, 100*time.Millisecond)
	err1 := r.Close(c1)
	cancel1()
	c2, cancel2 := context.WithTimeout(ctx, 100*time.Millisecond)
	err2 := r.Close(c2)
	cancel2()
	close(release)
	c3, cancel3 := context.WithTimeout(ctx, 10*time.Second)
	err3 := r.Close(c3)
	cancel3()
	if !errors.Is(err1, context.DeadlineExceeded) {
		t.Errorf("first Close past its deadline: %v; want DeadlineExceeded", err1)
	}
	// Close's doc states the contract: a second Close waits for the goroutines the first left running until its own
	// deadline, nil once they have returned, ctx's error otherwise
	if !errors.Is(err2, context.DeadlineExceeded) {
		t.Errorf("second Close with the sink still stuck: %v; want DeadlineExceeded (the stuck flusher still runs)", err2)
	}
	if err3 != nil {
		t.Errorf("third Close after the sink returned: %v; want nil", err3)
	}
}

// TestConcurrentUndeploysBothReturn: two Undeploy calls on one stopped app, at once, both return promptly, one nil
// and the other nil or ErrUndeployed (Undeploy on an undeployed app); neither waits on sink queues whose flushers
// the first removal already ended.
func TestConcurrentUndeploysBothReturn(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	for i := range 40 {
		_, bind := fcSink("O")
		h := fcDeploy(t, ctx, r, fmt.Sprintf("u%d", i), fcFwdSrc, bind)
		fcStart(t, ctx, h)
		fcStop(t, ctx, h)
		uctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for j := range errs {
			wg.Add(1)
			go func() { defer wg.Done(); errs[j] = h.Undeploy(uctx) }()
		}
		wg.Wait()
		cancel()
		for j, err := range errs {
			if err != nil && !errors.Is(err, cep.ErrUndeployed) {
				t.Fatalf("iteration %d: concurrent Undeploy %d returned %v; want nil or ErrUndeployed (a second remove waited for last markers no flusher will close)", i, j, err)
			}
		}
	}
}

// TestCloseDuringUndeployReturns: Close and Undeploy of a stopped app at once; Close returns nil before its
// deadline, whichever of the two removes the app.
func TestCloseDuringUndeployReturns(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	for i := range 40 {
		r, err := cep.New(cep.Config{Now: fcNow})
		if err != nil {
			t.Fatal(err)
		}
		_, bind := fcSink("O")
		h := fcDeploy(t, ctx, r, "c", fcFwdSrc, bind)
		fcStart(t, ctx, h)
		fcStop(t, ctx, h)
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		var uerr, cerr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); uerr = h.Undeploy(cctx) }()
		go func() { defer wg.Done(); cerr = r.Close(cctx) }()
		wg.Wait()
		cancel()
		if cerr != nil {
			t.Fatalf("iteration %d: Close while Undeploy ran: %v (Undeploy: %v); want nil", i, cerr, uerr)
		}
		if uerr != nil && !errors.Is(uerr, cep.ErrUndeployed) && !errors.Is(uerr, cep.ErrClosed) {
			t.Fatalf("iteration %d: Undeploy while Close ran: %v; want nil, ErrUndeployed or ErrClosed", i, uerr)
		}
	}
}

// TestStartRacingUndeployIsSafe: Start and Undeploy of a deployed, recorded app at once; the race detector sees no
// race between the app's activation, which reads its recorder and starts its flushers, and its removal, which clears
// them.
func TestStartRacingUndeployIsSafe(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	for i := range 60 {
		_, bind := fcSink("O")
		var buf bytes.Buffer
		h := fcDeploy(t, ctx, r, fmt.Sprintf("s%d", i), fcFwdSrc, bind, cep.WithRecording(&buf))
		lctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		var serr, uerr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); serr = h.Start(lctx) }()
		go func() { defer wg.Done(); uerr = h.Undeploy(lctx) }()
		wg.Wait()
		cancel()
		if serr != nil && !errors.Is(serr, cep.ErrUndeployed) && !errors.Is(serr, cep.ErrStopped) {
			t.Fatalf("iteration %d: Start racing Undeploy: %v; want nil, ErrUndeployed or ErrStopped", i, serr)
		}
		if uerr != nil && !errors.Is(uerr, cep.ErrUndeployed) {
			t.Fatalf("iteration %d: Undeploy racing Start: %v; want nil", i, uerr)
		}
		if err := h.Undeploy(ctx); !errors.Is(err, cep.ErrUndeployed) && err != nil {
			t.Fatalf("iteration %d: a final Undeploy: %v", i, err)
		}
	}
}

// TestUndeployAfterACancelledStopWaitsForTheHeldOutput (guard): the guard above with its unlucky timing
// forced. A Stop cancelled before it began is undone, so the app is still running; its Undeploy stops it first, and a
// sink holding its Write keeps that stop until Undeploy's deadline: the app is not removed and the held output is not
// dropped. Once the sink returns, Undeploy completes and the output was delivered.
func TestUndeployAfterACancelledStopWaitsForTheHeldOutput(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	entered, release := make(chan struct{}, 1), make(chan struct{})
	var mu sync.Mutex
	delivered := 0
	hold := &fcFuncSink{mode: cepio.Append, write: func(c context.Context, _ cepio.OutEvent) error {
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-release:
			mu.Lock()
			delivered++
			mu.Unlock()
			return nil
		case <-c.Done():
			return c.Err()
		}
	}}
	releaseOnce := sync.OnceFunc(func() { close(release) })
	t.Cleanup(releaseOnce) // a failure before the release must not hold the sink to Close's deadline
	a := fcDeploy(t, ctx, r, "A", fcFwdSrc, cep.WithSink("O", hold))
	fcStart(t, ctx, a)
	fcSend(t, ctx, fcInput(t, a, "S"), fcRow("a", 1, fcAt(1)))
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("A's sink was never called")
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := a.Stop(gone); !errors.Is(err, context.Canceled) {
		t.Fatalf("A's Stop with its ctx already cancelled: %v; want context.Canceled", err)
	}
	short, done := context.WithTimeout(ctx, 500*time.Millisecond)
	defer done()
	if err := a.Undeploy(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("A's Undeploy while the sink holds its Write: %v; want context.DeadlineExceeded (it stops A first and waits for the sink)", err)
	}
	if _, err := a.Stats(ctx); err != nil {
		t.Fatalf("A's Stats after the Undeploy that ran out of time: %v; want A still deployed", err)
	}
	releaseOnce()
	if err := a.Undeploy(ctx); err != nil {
		t.Fatalf("A's Undeploy once the sink returned: %v; want nil", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if delivered != 1 {
		t.Errorf("the sink delivered %d outputs; want 1 (the held output is delivered, never dropped)", delivered)
	}
}

// fcGoroutineID is the calling goroutine's id, from its stack's `goroutine <id> [` header.
func fcGoroutineID() string {
	buf := make([]byte, 64)
	return strings.Fields(string(buf[:goruntime.Stack(buf, false)]))[1]
}

// fcIsHeldUp says a goroutine whose stack holds every one of marks waits in a select or for a lock: a call that waits
// behind another one's lock is the one that misses its deadline, and it must be seen waiting too.
func fcIsHeldUp(marks ...string) bool {
	buf := make([]byte, 1<<16)
	n := goruntime.Stack(buf, true)
	for ; n == len(buf); n = goruntime.Stack(buf, true) {
		buf = make([]byte, 2*len(buf))
	}
next:
	for s := range strings.SplitSeq(string(buf[:n]), "\n\n") {
		header, _, _ := strings.Cut(s, "\n")
		if !strings.Contains(header, " [select") && !strings.Contains(header, " [sync.Mutex.Lock") {
			continue
		}
		for _, m := range marks {
			if !strings.Contains(s, m) {
				continue next
			}
		}
		return true
	}
	return false
}

// fcAwait polls cond until it holds, for 10 s at most, and names the state it waits for.
func fcAwait(t *testing.T, ctx context.Context, state string, cond func() bool) {
	t.Helper()
	capped, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for !cond() {
		if capped.Err() != nil {
			t.Fatalf("never seen: %s", state)
		}
		goruntime.Gosched()
	}
}

// fcHeldEngine is a runtime whose router waits for app a's sink and takes no request until it goes on: a's Write holds
// one output until its context ends or let is called, the sink's queue is full, and the router has the next output.
// idle is a second app, never started: Close asks for its removal first.
type fcHeldEngine struct {
	r          *cep.Runtime
	idle       *cep.AppHandle
	writeEnded chan struct{} // closed once a's Write has seen its context end
	let        func()
}

func fcNewHeldEngine(t *testing.T, ctx context.Context) *fcHeldEngine {
	t.Helper()
	w := &fcHeldEngine{writeEnded: make(chan struct{})}
	entered, release := make(chan struct{}), make(chan struct{})
	w.let = sync.OnceFunc(func() { close(release) })
	enter, ended := sync.OnceFunc(func() { close(entered) }), sync.OnceFunc(func() { close(w.writeEnded) })
	sink := &fcFuncSink{mode: cepio.Append, write: func(wctx context.Context, _ cepio.OutEvent) error {
		enter()
		select {
		case <-release:
			return nil
		case <-wctx.Done():
			ended()
			return wctx.Err()
		}
	}}
	w.r = fcNew(t, cep.Config{Shards: 1, Intake: 4, SinkQueue: 1})
	t.Cleanup(w.let)
	a := fcDeploy(t, ctx, w.r, "a", fcFwdSrc, cep.WithSink("O", sink))
	fcStart(t, ctx, a)
	w.idle = fcDeploy(t, ctx, w.r, "idle", fcFwdSrc)
	in := fcInput(t, a, "S")
	for i := range 3 { // one in the Write, one in the sink's queue, one with the router
		fcSend(t, ctx, in, fcRow("x", int64(i), fcAt(float64(i))))
		// The Write has the first before the next comes: one yet to begin would free the queue, and the router, later.
		select {
		case <-entered:
		case <-ctx.Done():
			t.Fatal("the sink was never called: the ceiling")
		}
	}
	self := fcGoroutineID()
	fcAwait(t, ctx, "the router waiting for room in the sink's queue", func() bool {
		return fcIsHeldUp("internal/runtime.(*router).sendHead(",
			"created by github.com/vorsar/cep/internal/runtime.New in goroutine "+self+"\n")
	})
	return w
}

// fcEndContextOnceWaiting runs call on its own goroutine with a live context and ends that context once the goroutine
// waits in method. stillWaits says it waits there all the same: a cancel wakes whoever waits for it before it returns.
func fcEndContextOnceWaiting(t *testing.T, ctx context.Context, method string,
	call func(ctx context.Context) error) (done <-chan error, stillWaits bool) {
	t.Helper()
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	id, answered := make(chan string, 1), make(chan error, 1)
	go func() { id <- fcGoroutineID(); answered <- call(cctx) }()
	marks := []string{"goroutine " + <-id + " [", method}
	fcAwait(t, ctx, "a wait in "+method, func() bool { return fcIsHeldUp(marks...) })
	cancel()
	return answered, fcIsHeldUp(marks...)
}

// TestACloseThatGivesUpEndsTheContextOfAHeldWrite: one app's Write holds the engine up, so the removal of another app,
// which Close waits for, is never answered. Close returns at its deadline all the same, and ends the Write's context.
func TestACloseThatGivesUpEndsTheContextOfAHeldWrite(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	w := fcNewHeldEngine(t, ctx)
	done, _ := fcEndContextOnceWaiting(t, ctx, "(*Runtime).Close(", w.r.Close)
	capped, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Close, its context ended while it waited: %v; want context.Canceled", err)
		}
	case <-capped.Done():
		t.Error("Close did not return within 10 s of its context's end")
	}
	select {
	case <-w.writeEnded:
	case <-capped.Done():
		t.Fatal("the held Write never saw its context end")
	}
	if err := w.r.Close(ctx); err != nil {
		t.Errorf("a later Close, the Write returned: %v; want nil", err)
	}
}

// TestUndeployWaitsPastItsDeadlineOnceTheEngineHasTheRemoval: an Undeploy whose removal is queued waits for the
// engine's answer, whatever its context does, so no app goes behind a caller that was told it did not.
func TestUndeployWaitsPastItsDeadlineOnceTheEngineHasTheRemoval(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	w := fcNewHeldEngine(t, ctx)
	done, stillWaits := fcEndContextOnceWaiting(t, ctx, "(*AppHandle).Undeploy(", w.idle.Undeploy)
	if !stillWaits {
		t.Error("Undeploy stopped waiting when its context ended; want it to wait for the engine's answer")
	}
	w.let()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Undeploy, the Write let go: %v; want nil", err)
		}
	case <-ctx.Done():
		t.Fatal("Undeploy never returned: the ceiling")
	}
}

// TestStopUndeployAndCloseKeepTheirDeadlineBehindAnotherStop: a Stop or a Close waits, with time left, for a source
// that does not return. Whoever comes after it is answered by its own deadline, and not once the source lets go.
func TestStopUndeployAndCloseKeepTheirDeadlineBehindAnotherStop(t *testing.T) {
	t.Parallel()
	type lifecycleCall func(ctx context.Context, r *cep.Runtime, a *cep.AppHandle) error
	stop := func(ctx context.Context, _ *cep.Runtime, a *cep.AppHandle) error { _, err := a.Stop(ctx); return err }
	undeploy := func(ctx context.Context, _ *cep.Runtime, a *cep.AppHandle) error { return a.Undeploy(ctx) }
	closeAll := func(ctx context.Context, r *cep.Runtime, _ *cep.AppHandle) error { return r.Close(ctx) }
	const inDrain, inClose = "internal/runtime.(*Runtime).Drain(", "internal/runtime.(*Runtime).Close("
	for first, begin := range map[string]lifecycleCall{"Stop": stop, "Close": closeAll} {
		for name, tc := range map[string]struct {
			call    lifecycleCall
			waitsIn string
		}{"Stop": {stop, inDrain}, "Undeploy": {undeploy, inDrain}, "Close": {closeAll, inClose}} {
			t.Run(name+" behind a "+first, func(t *testing.T) {
				t.Parallel()
				ctx := fcCeiling(t)
				asked, release := make(chan struct{}), make(chan struct{})
				let := sync.OnceFunc(func() { close(release) })
				src := fcFuncSource(func(sctx context.Context, _ cepio.Emitter) error {
					<-sctx.Done()
					close(asked)
					<-release
					return nil
				})
				r := fcNew(t, cep.Config{Shards: 1})
				t.Cleanup(let)
				a := fcDeploy(t, ctx, r, "a", fcFwdSrc, cep.WithSource("S", src))
				fcStart(t, ctx, a)
				began := make(chan error, 1)
				go func() { began <- begin(ctx, r, a) }()
				fcReceive(t, ctx, asked, "the source's context to end")

				call := func(cctx context.Context) error { return tc.call(cctx, r, a) }
				done, _ := fcEndContextOnceWaiting(t, ctx, tc.waitsIn, call)
				err := fcReceive(t, ctx, done, name+"'s answer, its context ended while it waited")
				if !errors.Is(err, context.Canceled) {
					t.Errorf("%s, its context ended while it waited: %v; want context.Canceled", name, err)
				}
				ended, cancel := context.WithCancel(ctx)
				cancel()
				if err := call(ended); !errors.Is(err, context.Canceled) {
					t.Errorf("%s with a context that had ended: %v; want context.Canceled", name, err)
				}
				let()
				err = fcReceive(t, ctx, began, "the first "+first+"'s answer, the source let go")
				if stopped := name == "Close" && errors.Is(err, cep.ErrClosed); err != nil && !stopped {
					t.Errorf("the first %s, the source let go: %v; want nil, or ErrClosed if a Close gave up meanwhile", first, err)
				}
			})
		}
	}
}

// fcReceive receives from ch, for 10 s at most, and names what it waits for.
func fcReceive[T any](t *testing.T, ctx context.Context, ch <-chan T, what string) T {
	t.Helper()
	capped, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case v := <-ch:
		return v
	case <-capped.Done():
		t.Fatalf("never seen within 10 s: %s", what)
	}
	return *new(T) // never reached: Fatalf ends the test
}
