package runtime

// A Drain and the app's runs. One call at a time waits for them; every other one that has to stop the app waits for its
// turn at that, until its own deadline or the runtime's stop. And a run is among those the Drain waits for, or it never
// starts. Internal: the waits are read from the goroutines' stacks, and the gate Run passes is opened by hand.

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// stuckApp is an app with one run, which stays once its context has ended until let is called.
type stuckApp struct {
	r     *Runtime
	id    AppID
	asked chan struct{} // closed once the run's context has ended: a Drain has listed the runs and waits for them
	let   func()
}

func newStuckApp(t *testing.T, ctx context.Context) *stuckApp {
	t.Helper()
	w := &stuckApp{r: oneShardRuntime(t), asked: make(chan struct{})}
	release := make(chan struct{})
	w.let = sync.OnceFunc(func() { close(release) })
	t.Cleanup(func() { w.let(); closeOrFail(t, w.r) })
	w.id = addAndActivate(t, ctx, w.r, passThroughApp(t, func(event.Event) error { return nil }))
	run := func(src context.Context) error { <-src.Done(); close(w.asked); <-release; return nil }
	if err := w.r.Run(ctx, w.id, run); err != nil {
		t.Fatalf("Run: %v", err)
	}
	return w
}

func (w *stuckApp) drain(ctx context.Context) error { _, err := w.r.Drain(ctx, w.id); return err }

func (w *stuckApp) closeAll(ctx context.Context) error { return w.r.Close(ctx) }

// begin starts call, with ctx's time left, and returns once it waits for the run.
func (w *stuckApp) begin(t *testing.T, ctx context.Context, call func(ctx context.Context) error) ownCall {
	t.Helper()
	first := startCall(func() error { return call(ctx) })
	waitOrFail(t, ctx, w.asked, "the run's context never ended")
	first.awaitHeldUp(t, ctx, "awaitRuns")
	return first
}

// A Drain or a Close waits, with time left, for a run that does not return. A Drain, a Drain and the Remove after it,
// and a Close that come behind it are each answered by their own deadline, before the run lets go. The first one goes
// on waiting.
func TestEveryStopKeepsItsOwnDeadline(t *testing.T) {
	t.Parallel()
	type stopCall func(w *stuckApp, ctx context.Context) error
	drainAndRemove := func(w *stuckApp, ctx context.Context) error {
		return errors.Join(w.drain(ctx), w.r.Remove(context.WithoutCancel(ctx), w.id))
	}
	for first, begin := range map[string]stopCall{"Drain": (*stuckApp).drain, "Close": (*stuckApp).closeAll} {
		for name, late := range map[string]lateStop{
			"Drain":            {(*stuckApp).drain, "Drain", []error{context.Canceled}},
			"Drain and Remove": {drainAndRemove, "Drain", []error{context.Canceled, ErrDrainIncomplete}},
			"Close":            {(*stuckApp).closeAll, "Close", []error{context.Canceled}},
		} {
			for _, ended := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s behind a %s, its context ended before %v", name, first, ended), func(t *testing.T) {
					t.Parallel()
					ctx := ceilingCtx(t)
					w := newStuckApp(t, ctx)
					held := w.begin(t, ctx, func(ctx context.Context) error { return begin(w, ctx) })
					late.expectItsDeadlineKept(t, ctx, w, ended)
					if !held.isHeldUp("awaitRuns") {
						t.Errorf("the first %s no longer waits for the run; want it to go on", first)
					}
					w.let()
					// A Close that gave up has stopped the runtime, which ends the first Drain's next wait.
					err := held.answer(t, ctx, "the first "+first)
					if stopped := name == "Close" && errors.Is(err, ErrClosed); err != nil && !stopped {
						t.Errorf("the first %s, the run let go: %v; want nil, or ErrClosed if a Close gave up", first, err)
					}
				})
			}
		}
	}
}

// lateStop is a call that stops an app another call is already stopping.
type lateStop struct {
	call    func(w *stuckApp, ctx context.Context) error
	waitsIn string // the (*Runtime) method it waits in
	want    []error
}

// expectItsDeadlineKept checks that the call returns when its context ends, which is before the call, or once the call
// is seen waiting.
func (l lateStop) expectItsDeadlineKept(t *testing.T, ctx context.Context, w *stuckApp, endedBefore bool) {
	t.Helper()
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if endedBefore {
		cancel()
	}
	call := startCall(func() error { return l.call(w, cctx) })
	if !endedBefore {
		call.awaitHeldUp(t, ctx, l.waitsIn)
		cancel()
	}
	err := call.answer(t, ctx, "the late call, its context ended,")
	for _, want := range l.want {
		if !errors.Is(err, want) {
			t.Errorf("the late call: %v; want %v", err, want)
		}
	}
}

// A Drain with no deadline of its own waits for its turn behind one that waits for a run. Close gives up on both and
// stops the runtime, which answers the one that waits for its turn while the run still holds the other.
func TestADrainWaitingForItsTurnIsErrClosedWhenCloseGivesUp(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	w := newStuckApp(t, ctx)
	w.begin(t, ctx, w.drain)
	second := startCall(func() error { return w.drain(ctx) })
	second.awaitHeldUp(t, ctx, "Drain")
	closing := startCall(func() error { return w.r.Close(cancelledCtx()) })
	if err := closing.answer(t, ctx, "Close, its context ended before,"); !errors.Is(err, context.Canceled) {
		t.Errorf("Close: %v; want context.Canceled", err)
	}
	if err := second.answer(t, ctx, "the second Drain, the runtime stopped,"); !errors.Is(err, ErrClosed) {
		t.Errorf("the second Drain: %v; want ErrClosed", err)
	}
}

// waitingDrains are three Drains of one app, begun in this order: the first has its turn and cannot queue its first
// item, since the router is held up and its intake full; the others wait for their turn.
type waitingDrains struct {
	calls  [3]ownCall
	cancel [3]context.CancelFunc
	res    [3]DrainResult // each one's, once it has answered
}

func beginWaitingDrains(t *testing.T, ctx context.Context, w *heldRouter) *waitingDrains {
	t.Helper()
	for i := range cap(w.r.intake) {
		if err := w.r.Send(ctx, w.busy, sourceEvent(4+i)); err != nil {
			t.Fatalf("Send %d: %v", 4+i, err)
		}
	}
	d := &waitingDrains{}
	for i, waitsIn := range []string{"enqueue", "Drain", "Drain"} {
		dctx, cancel := context.WithCancel(ctx)
		t.Cleanup(cancel)
		d.cancel[i] = cancel
		d.calls[i] = startCall(func() (err error) { d.res[i], err = w.r.Drain(dctx, w.busy); return err })
		d.calls[i].awaitHeldUp(t, ctx, waitsIn)
	}
	return d
}

// expectGivesUp ends the context of Drain i while it waits, and checks that this answers it.
func (d *waitingDrains) expectGivesUp(t *testing.T, ctx context.Context, i int) {
	t.Helper()
	d.cancel[i]()
	err := d.calls[i].answer(t, ctx, fmt.Sprintf("Drain %d, its context ended while it waited,", i+1))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Drain %d, its context ended while it waited: %v; want context.Canceled", i+1, err)
	}
}

// The Drain whose turn it is cannot queue its first item. One that waits for its turn gives up at its own deadline,
// then the first does, and the last one's turn comes. Nothing was queued until then, so the app's run has not been
// asked to end. The last one drains the app, or gives up too and leaves the app taking input.
func TestADrainThatCannotQueueLeavesItsTurnToTheNext(t *testing.T) {
	t.Parallel()
	for _, lastGivesUp := range []bool{false, true} {
		t.Run(fmt.Sprintf("the last gives up %v", lastGivesUp), func(t *testing.T) {
			t.Parallel()
			ctx := ceilingCtx(t)
			w := newHeldRouter(t, ctx)
			asked := make(chan struct{})
			run := func(src context.Context) error { <-src.Done(); close(asked); return nil }
			if err := w.r.Run(ctx, w.busy, run); err != nil {
				t.Fatalf("Run: %v", err)
			}
			d := beginWaitingDrains(t, ctx, w)
			d.expectGivesUp(t, ctx, 1)
			d.expectGivesUp(t, ctx, 0)
			d.calls[2].awaitHeldUp(t, ctx, "enqueue") // its turn has come
			if err := w.r.Send(ctx, w.busy, sourceEvent(8)); !errors.Is(err, ErrDrained) {
				t.Errorf("Send while the last Drain goes on: %v; want ErrDrained", err)
			}
			expectOpen(t, asked, "the run was asked to end, and no Drain has queued anything")
			if lastGivesUp {
				d.expectGivesUp(t, ctx, 2)
				expectOpen(t, asked, "the run was asked to end, and every Drain gave up with nothing queued")
				w.sink.let()
				if err := w.r.Send(ctx, w.busy, sourceEvent(8)); err != nil {
					t.Errorf("Send once every Drain gave up with nothing queued: %v; want nil", err)
				}
				return
			}
			w.sink.let()
			if err := d.calls[2].answer(t, ctx, "the last Drain"); err != nil {
				t.Errorf("the last Drain, the sink let go: %v; want nil", err)
			}
			if runs := d.res[2].Runs; len(runs) != 1 || runs[0] != nil {
				t.Errorf("the last Drain's runs: %v; want one that returned nil", runs)
			}
			if err := w.r.Remove(ctx, w.busy); err != nil {
				t.Errorf("Remove after it: %v; want nil", err)
			}
		})
	}
}

// expectOpen checks that ch is not closed; was says what it means if it is.
func expectOpen(t *testing.T, ch <-chan struct{}, was string) {
	t.Helper()
	select {
	case <-ch:
		t.Error(was)
	default:
	}
}

// A Run passes its gate just before a Drain begins, and goes on once the Drain has listed the runs it waits for: it is
// refused, and nothing starts behind the Drain. The phase put back to active while the Drain waits lets a Run through
// the gate at that moment.
func TestRunAfterTheRunsAreListedIsRefused(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	w := newStuckApp(t, ctx)
	var res DrainResult
	draining := w.begin(t, ctx, func(ctx context.Context) (err error) { res, err = w.r.Drain(ctx, w.id); return err })
	a := w.r.appList()[w.id]
	a.phase.Store(int32(phaseActive))
	var started atomic.Bool
	late := startCall(func() error {
		return w.r.Run(ctx, w.id, func(context.Context) error { started.Store(true); return nil })
	})
	past := func() bool { return len(late.done) == 1 || late.isHeldUp("Run") }
	if !pollUntil(ctx, past) {
		t.Fatal("the late Run neither returned nor waited behind the Drain: the ceiling")
	}
	a.phase.Store(int32(phaseDraining))
	w.let()
	if err := draining.answer(t, ctx, "the Drain, the run let go,"); err != nil {
		t.Errorf("the Drain: %v; want nil", err)
	}
	if err := late.answer(t, ctx, "the late Run"); !errors.Is(err, ErrDrained) {
		t.Errorf("a Run that goes on once the Drain has listed the runs: %v; want ErrDrained", err)
	}
	if len(res.Runs) != 1 {
		t.Errorf("the Drain reports %d runs; want 1, the one it waited for", len(res.Runs))
	}
	if err := w.r.Close(ctx); err != nil { // every goroutine has returned: a late one has had its chance
		t.Errorf("Close: %v; want nil", err)
	}
	if started.Load() {
		t.Error("the late run started behind the Drain; want it never to start")
	}
}

// Run racing Drain: either the Drain has waited for the run and reports it, or the Run is refused.
func TestRunRacingDrainIsListedOrRefused(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	r := oneShardRuntime(t)
	t.Cleanup(func() { closeOrFail(t, r) })
	for range raceRounds {
		id := addAndActivate(t, ctx, r, passThroughApp(t, func(event.Event) error { return nil }))
		var (
			ended atomic.Bool
			res   DrainResult
		)
		run := func(src context.Context) error { <-src.Done(); ended.Store(true); return nil }
		ran, drained := raceCalls(t, ctx, func() error { return r.Run(ctx, id, run) },
			func() (err error) { res, err = r.Drain(ctx, id); return err })
		if drained != nil {
			t.Fatalf("Drain racing Run: %v; want nil", drained)
		}
		listed := len(res.Runs) == 1 && ended.Load()
		refused := len(res.Runs) == 0 && errors.Is(ran, ErrDrained)
		if ran == nil && !listed || ran != nil && !refused {
			t.Fatalf("Run racing Drain: %v, and the Drain reports %d runs; want nil and 1, or ErrDrained and 0", ran,
				len(res.Runs))
		}
	}
}

// Once the runs have been waited for, a Drain says what they returned even if its own context had ended, whichever it
// might look at first: each round is another chance to look at the wrong one.
func TestADrainWithAnEndedContextStillReportsTheRuns(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	r := oneShardRuntime(t)
	t.Cleanup(func() { closeOrFail(t, r) })
	id := addAndActivate(t, ctx, r, passThroughApp(t, func(event.Event) error { return nil }))
	fault := errors.New("the run's own error")
	if err := r.Run(ctx, id, func(context.Context) error { return fault }); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, err := r.Drain(ctx, id); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	for i := range 512 {
		res, err := r.Drain(cancelledCtx(), id)
		if !errors.Is(err, context.Canceled) || len(res.Runs) != 1 || !errors.Is(res.Runs[0], fault) {
			t.Fatalf("Drain %d, its context ended: %v, runs %v; want context.Canceled and the run's error", i+2, err, res.Runs)
		}
	}
}
