package runtime

// Close keeps its own deadline whatever keeps it waiting: another app's sink that holds the router up, or a Close that
// came first. Each call under test begins with a live context and runs on a goroutine of its own; its context ends
// only once that goroutine is seen waiting, since a look at the context on the way in would answer one that had ended
// before. Internal: the waits are read from the goroutines' stacks, and the intake's length says that a call is queued.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// Close has queued the removal of an app that the router cannot take, since another app's sink holds it up. Close's
// context ends the wait; the runtime ends, and the removal is nobody's to wait for any more.
func TestCloseGivesUpBehindARemovalTheRouterCannotTake(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	w := newHeldRouter(t, ctx)
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	closing := startCall(func() error { return w.r.Close(cctx) })
	w.awaitQueued(t, ctx, closing, "Close", 1)
	cancel()
	err := closing.answer(t, ctx, "Close, its context ended behind the queued removal,")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Close: %v; want context.Canceled", err)
	}
	w.sink.let()
	if err := w.r.Close(ctx); err != nil {
		t.Errorf("a later Close, the sink let go: %v; want nil", err)
	}
	w.expectEachRemovedOnce(t)
}

// A removal, an Add and an Activate the engine has in its intake are answered by the router and not by their context:
// no app is removed, installed or activated behind a caller that gave up. Ending a context wakes whoever waits for it
// before the cancel returns, so a call that is still parked after it does not.
func TestAQueuedLifecycleCallWaitsPastItsDeadlineForTheRouter(t *testing.T) {
	t.Parallel()
	third := passThroughApp(t, func(event.Event) error { return nil })
	calls := map[string]func(ctx context.Context, w *heldRouter) error{
		"Remove":   func(ctx context.Context, w *heldRouter) error { return w.r.Remove(ctx, w.idle) },
		"Add":      func(ctx context.Context, w *heldRouter) error { _, err := w.r.Add(ctx, third); return err },
		"Activate": func(ctx context.Context, w *heldRouter) error { return w.r.Activate(ctx, w.idle) },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := ceilingCtx(t)
			w := newHeldRouter(t, ctx)
			cctx, cancel := context.WithCancel(ctx)
			defer cancel()
			queued := startCall(func() error { return call(cctx, w) })
			w.awaitQueued(t, ctx, queued, name, 1)
			cancel()
			if !isParkedInSelect(queued.gid, name) {
				t.Errorf("%s stopped waiting when its context ended; want it to wait for the router's answer", name)
			}
			w.sink.let()
			if err := queued.answer(t, ctx, name); err != nil {
				t.Errorf("%s, the sink let go: %v; want nil, the router's answer", name, err)
			}
		})
	}
}

// A removal is queued when Close comes and queues its own for the same app. Close gives up at its deadline and ends the
// runtime, which answers the other caller; or the router goes on and removes the app once.
func TestCloseBesideARemovalOfTheSameApp(t *testing.T) {
	t.Parallel()
	for _, givesUp := range []bool{true, false} {
		name := map[bool]string{true: "Close gives up", false: "the router goes on"}[givesUp]
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := ceilingCtx(t)
			w := newHeldRouter(t, ctx)
			cctx, cancel := context.WithCancel(ctx)
			defer cancel()
			removing := startCall(func() error { return w.r.Remove(ctx, w.idle) })
			w.awaitQueued(t, ctx, removing, "Remove", 1)
			closing := startCall(func() error { return w.r.Close(cctx) })
			w.awaitQueued(t, ctx, closing, "Close", 2)
			var want error
			if givesUp {
				want = context.Canceled
				cancel()
			} else {
				w.sink.let()
			}
			if err := closing.answer(t, ctx, "Close"); !errors.Is(err, want) {
				t.Errorf("Close: %v; want %v", err, want)
			}
			// The router's answer and the runtime's end can both be there when the removal looks.
			if err := removing.answer(t, ctx, "Remove"); !errors.Is(err, ErrClosed) && (givesUp || err != nil) {
				t.Errorf("Remove: %v; want ErrClosed, or nil where the router went on", err)
			}
			w.sink.let()
			if err := w.r.Close(ctx); err != nil {
				t.Errorf("a later Close, the sink let go: %v; want nil", err)
			}
			w.expectEachRemovedOnce(t)
		})
	}
}

// checkedContext calls onCheck before each Err, on the goroutine that asks.
type checkedContext struct {
	context.Context
	onCheck func()
}

func (c checkedContext) Err() error { c.onCheck(); return c.Context.Err() }

// competingRemoval is an ordinary removal that takes app from under a Close, and ends Close's context after it if ends.
type competingRemoval struct {
	r    *Runtime
	app  AppID
	ends bool
	err  error // the removal's
}

// beforeCloses returns the context for a Close that finds app, and has the removal come before Close's own step: before
// its removal, right after that looked the app up; or before its drain, as that asks the context before it queues its
// item. The context ends before Close looks at it again.
func (c *competingRemoval) beforeCloses(ctx context.Context, step string) context.Context {
	cctx, cancel := context.WithCancel(ctx)
	remove := func() { c.err = c.r.Remove(ctx, c.app) }
	end := func() {
		if c.ends {
			cancel()
		}
	}
	if step == "removal" {
		c.r.removeFault = func(AppID) error { c.r.removeFault = nil; remove(); end(); return nil }
		return cctx
	}
	checks := 0
	return checkedContext{Context: cctx, onCheck: func() {
		switch checks++; checks {
		case 1:
			remove()
		case 2:
			end()
		}
	}}
}

// An ordinary removal takes an app that Close has found and not yet removed. That is nothing for Close to report: it
// returns its context's error if that has ended, and goes on with the next app otherwise.
func TestCloseReportsNothingOfARemovalThatCameFirst(t *testing.T) {
	t.Parallel()
	for _, step := range []string{"drain", "removal"} {
		for ends, want := range map[bool]error{true: context.Canceled, false: nil} {
			t.Run(fmt.Sprintf("before the %s, context ends %v", step, ends), func(t *testing.T) {
				t.Parallel()
				ctx := ceilingCtx(t)
				r := oneShardRuntime(t)
				t.Cleanup(func() { closeOrFail(t, r) })
				var removed [2]atomic.Int32
				competing := &competingRemoval{r: r, ends: ends, err: errors.New("it never ran")}
				for i := range removed {
					app := passThroughApp(t, func(event.Event) error { return nil })
					app.OnRemoved = func() { removed[i].Add(1) }
					competing.app = addAndActivate(t, ctx, r, app) // the last one added: Close begins there
				}
				if _, err := r.Drain(ctx, competing.app); err != nil { // it can be removed from here
					t.Fatalf("Drain: %v", err)
				}
				err := r.Close(competing.beforeCloses(ctx, step))
				if !errors.Is(err, want) || errors.Is(err, ErrRemoved) {
					t.Errorf("Close: %v; want %v", err, want)
				}
				if competing.err != nil {
					t.Errorf("the ordinary removal: %v; want nil", competing.err)
				}
				if err := r.Close(ctx); err != nil {
					t.Errorf("a later Close: %v; want nil", err)
				}
				if first, last := removed[0].Load(), removed[1].Load(); first != 1 || last != 1 {
					t.Errorf("OnRemoved calls: %d and %d; want 1 for each app", first, last)
				}
			})
		}
	}
}

// Close's context ends as its second removal fails: its error holds the context's and both removals'.
func TestCloseJoinsItsContextsErrorWithEveryRemovals(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	r := oneShardRuntime(t)
	t.Cleanup(func() { closeOrFail(t, r) })
	addPassThroughApp(t, ctx, r)
	addPassThroughApp(t, ctx, r)
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	faults := [2]error{errors.New("app 0's planted Remove fault"), errors.New("app 1's planted Remove fault")}
	r.removeFault = func(app AppID) error {
		if app == 0 { // the last one Close asks for
			cancel()
		}
		return faults[app]
	}
	err := r.Close(cctx)
	for _, want := range []error{context.Canceled, faults[0], faults[1]} {
		if !errors.Is(err, want) {
			t.Errorf("Close: %v; want it to hold %v", err, want)
		}
	}
}

// firstClose is a Close that waits for what let ends.
type firstClose struct {
	ownCall
	waitsIn string // the (*Runtime) method it waits in
	let     func() // ends what it waits for
}

// closeBehindASink begins a Close that waits for an app's drain, whose sink is held. fault is what the removal of a
// second app returned before.
func closeBehindASink(fault error) func(t *testing.T, ctx context.Context, r *Runtime) firstClose {
	return func(t *testing.T, ctx context.Context, r *Runtime) firstClose {
		t.Helper()
		h := newHeldSink()
		busy := addAndActivate(t, ctx, r, passThroughApp(t, h.sink))
		if err := r.Send(ctx, busy, sourceEvent(1)); err != nil {
			t.Fatalf("Send: %v", err)
		}
		waitOrFail(t, ctx, h.entered, "the sink was never called")
		idle := addPassThroughApp(t, ctx, r)
		r.removeFault = func(app AppID) error {
			if app == idle {
				return fault
			}
			return nil
		}
		return firstClose{ownCall: startCall(func() error { return r.Close(ctx) }), waitsIn: "awaitMarkers", let: h.let}
	}
}

// closeBehindAnAdd begins a Close that waits for an Add to leave the gate, held as the router installs its app.
func closeBehindAnAdd(t *testing.T, ctx context.Context, r *Runtime) firstClose {
	t.Helper()
	hold, held := make(chan struct{}), make(chan struct{})
	r.addHold = sync.OnceFunc(func() { close(held); <-hold })
	app := passThroughApp(t, func(event.Event) error { return nil })
	go func() { _, _ = r.Add(ctx, app) }()
	waitOrFail(t, ctx, held, "the Add never reached the router's install")
	return firstClose{ownCall: startCall(func() error { return r.Close(ctx) }), waitsIn: "shutDown",
		let: sync.OnceFunc(func() { close(hold) })}
}

// A second Close gives up at its own deadline while the first still waits. It ends nothing for the first, which goes on
// waiting, lets no Add in meanwhile, and returns what it would have returned alone.
func TestASecondCloseGivesUpWhileTheFirstGoesOn(t *testing.T) {
	t.Parallel()
	errRemoval := errors.New("a planted Remove fault")
	cases := map[string]struct {
		begin func(t *testing.T, ctx context.Context, r *Runtime) firstClose
		want  error // the first Close's
	}{
		"the first waits for a sink":                        {closeBehindASink(nil), nil},
		"the first waits for a sink after a failed removal": {closeBehindASink(errRemoval), errRemoval},
		"the first waits for an Add":                        {closeBehindAnAdd, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := ceilingCtx(t)
			r := oneShardRuntime(t)
			first := tc.begin(t, ctx, r)
			t.Cleanup(func() { first.let(); closeOrFail(t, r) })
			first.awaitHeldUp(t, ctx, first.waitsIn)

			cctx, cancel := context.WithCancel(ctx)
			defer cancel()
			second := startCall(func() error { return r.Close(cctx) })
			second.awaitHeldUp(t, ctx, "Close")
			cancel()
			err := second.answer(t, ctx, "the second Close, its context ended while it waited,")
			if !errors.Is(err, context.Canceled) {
				t.Errorf("the second Close: %v; want context.Canceled", err)
			}
			if err := r.Close(cancelledCtx()); !errors.Is(err, context.Canceled) {
				t.Errorf("a Close whose context had ended: %v; want context.Canceled", err)
			}
			if !first.isHeldUp(first.waitsIn) || r.isStopped() {
				t.Errorf("the first Close no longer waits in %s (stopped: %v); want it to go on", first.waitsIn, r.isStopped())
			}
			if _, err := r.Add(ctx, App{}); !errors.Is(err, ErrClosed) {
				t.Errorf("Add while the first Close waits: %v; want ErrClosed", err)
			}
			first.let()
			if err := first.answer(t, ctx, "the first Close"); !errors.Is(err, tc.want) {
				t.Errorf("the first Close: %v; want %v", err, tc.want)
			}
			if err := r.Close(ctx); err != nil {
				t.Errorf("a Close after both: %v; want nil", err)
			}
		})
	}
}

// The first Close gives up at its deadline while a second one, with time left, waits. The first returns its context's
// error as it is, joined with that of a removal that had failed before; the second gets nil once the goroutines the
// first left running have returned.
func TestAFirstCloseGivesUpWhileASecondGoesOn(t *testing.T) {
	t.Parallel()
	for name, fault := range map[string]error{
		"no removal failed": nil, "a removal failed before": errors.New("a planted Remove fault"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := ceilingCtx(t)
			r := oneShardRuntime(t)
			cctx, cancel := context.WithCancel(ctx)
			defer cancel()
			first := closeBehindASink(fault)(t, cctx, r)
			t.Cleanup(func() { first.let(); closeOrFail(t, r) })
			first.awaitHeldUp(t, ctx, first.waitsIn)
			second := startCall(func() error { return r.Close(ctx) })
			second.awaitHeldUp(t, ctx, "Close")
			cancel()
			err := first.answer(t, ctx, "the first Close")
			if !errors.Is(err, context.Canceled) || !errors.Is(err, fault) && fault != nil {
				t.Errorf("the first Close: %v; want context.Canceled, with the removal's error: %v", err, fault)
			}
			if fault == nil && err != context.Canceled {
				t.Errorf("the first Close: %#v; want its context's error itself, not wrapped", err)
			}
			second.awaitHeldUp(t, ctx, "Close") // the sink still holds its flusher
			first.let()
			if err := second.answer(t, ctx, "the second Close"); err != nil {
				t.Errorf("the second Close, the sink let go: %v; want nil", err)
			}
		})
	}
}

// Once every goroutine has returned, a Close is answered by that and never by its ended context, whichever it might
// look at first: each round is another chance to look at the wrong one.
func TestACloseWithAnEndedContextReturnsNilOnceAllHasReturned(t *testing.T) {
	t.Parallel()
	r := oneShardRuntime(t)
	addPassThroughApp(t, ceilingCtx(t), r)
	closeOrFail(t, r)
	for i := range 512 {
		if err := r.Close(cancelledCtx()); err != nil {
			t.Fatalf("Close %d after a complete one, its context ended: %v; want nil", i+1, err)
		}
	}
}

// However many Closes give up, one goroutine waits for those that the runtime started.
func TestClosesThatGiveUpLeaveOneGoroutineWaiting(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	self := rsSelfID()
	r := oneShardRuntime(t)
	h := newHeldSink()
	t.Cleanup(func() { h.let(); closeOrFail(t, r) })
	id := addAndActivate(t, ctx, r, passThroughApp(t, h.sink))
	if err := r.Send(ctx, id, sourceEvent(1)); err != nil {
		t.Fatalf("Send: %v", err)
	}
	waitOrFail(t, ctx, h.entered, "the sink was never called")
	for range 16 {
		if err := r.Close(cancelledCtx()); !errors.Is(err, context.Canceled) {
			t.Fatalf("Close with the sink held: %v; want context.Canceled", err)
		}
	}
	waiting := 0
	for _, s := range rsStacks() {
		if strings.Contains(s, "created by github.com/vorsar/cep/internal/runtime.(*Runtime).") &&
			strings.Contains(s, " in goroutine "+self+"\n") && !strings.Contains(s, "internal/runtime.(*sinkQ).run(") {
			waiting++
		}
	}
	if waiting != 1 {
		t.Errorf("%d goroutines wait for the runtime's own after 16 Closes that gave up; want 1", waiting)
	}
}
