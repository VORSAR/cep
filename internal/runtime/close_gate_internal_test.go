package runtime

// Add and Activate run inside the in-flight gate; Close closes it first and waits, bounded by its ctx, for the calls
// inside to leave, then drains and removes every app. Run under -race. Internal: the gate, the addHold and removeFault
// seams are unexported, and an Add in flight is observed through the gate.
//
// In shutDown, `if first == nil` keeps Close from draining and removing apps after its in-flight wait met its
// deadline. The race it closes (an enqueue that wins its select against ctx.Done reaches the router after the gate
// gave up) shows only under load, so its test builds the state directly instead.

import (
	"context"
	"errors"
	goruntime "runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
)

// A Close whose in-flight wait meets its deadline sends no Drain and no Remove. The state, with no timing luck: an
// inactive app is installed; a second Add is held inside the router's install (addHold), so the in-flight gate holds
// one call and its channel cannot close; Close gets a context already cancelled, so its select can only take ctx.Done.
// The inactive app is the one Close's walk would reach first, and for an inactive app the walk's first step is Remove,
// whose removeFault hook runs before anything reads ctx: a Remove asked with the expired context is counted. (An
// active app would not do: its Drain fails on the expired context first and ends the walk with nothing counted.)
// Close returning is the positive witness that its walk had its chance; the count must then be zero.
func TestACloseThatMeetsItsDeadlineInTheGateSendsNoDrainOrRemove(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	r := oneSlotRuntime(t)
	idle, err := r.Add(ctx, passThroughApp(t, func(event.Event) error { return nil }))
	if err != nil {
		t.Fatalf("Add of the inactive app: %v", err)
	}
	var removes []AppID // Remove runs on Close's goroutine, the test's own
	planted := errors.New("a planted remove fault")
	r.removeFault = func(app AppID) error {
		removes = append(removes, app)
		return planted // never asks the router, whatever ctx says
	}

	hold, held := make(chan struct{}), make(chan struct{})
	let := sync.OnceFunc(func() { close(hold) })
	t.Cleanup(let)
	r.addHold = func() { close(held); <-hold } // set after the first Add: only the held one calls it
	second := passThroughApp(t, func(event.Event) error { return nil })
	add := make(chan error, 1)
	go func() {
		_, err := r.Add(ctx, second)
		add <- err
	}()
	select {
	case <-held:
	case <-ctx.Done():
		t.Fatal("the second Add never reached the router's install: the ceiling")
	}
	if closing, n := r.inflight.cgRead(); closing || n != 1 {
		t.Fatalf("before Close: the gate reads closing %v with %d calls inside; want open with the held Add inside",
			closing, n)
	}

	expired, cancel := context.WithCancel(ctx)
	cancel()
	if err := r.Close(expired); !errors.Is(err, context.Canceled) {
		t.Errorf("Close with an Add held and a cancelled ctx: %v; want context.Canceled (the gate's wait met it)", err)
	}
	if len(removes) != 0 {
		t.Errorf("Close asked Remove for apps %v (the inactive app is %d) after its in-flight wait met its deadline; "+
			"want none: shutDown's `if first == nil` guard sends no Drain or Remove once the gate's wait met its deadline", removes, idle)
	}

	let()
	select {
	case err := <-add:
		if !errors.Is(err, ErrClosed) {
			t.Errorf("the held Add, released after Close stopped the runtime: %v; want ErrClosed", err)
		}
	case <-ctx.Done():
		t.Fatal("the held Add never returned: the ceiling")
	}
	if err := r.Close(ctx); err != nil {
		t.Errorf("a second Close: %v; want nil (the first left only the held Add's router, now free)", err)
	}
}

// TestAnAddReleasedAfterCloseGaveUpIsNotLeftInstalled: an Add is held inside the gate while Close gives up at its
// deadline (by design: ctx's error, the walk skipped). Released, the Add's install lands in a runtime whose Close has
// already run: the Add returns an error, so its caller holds no id, yet a second Close (the facade's doc: it waits for
// what the first left running, nil once all returned) must find no app installed and not removed.
func TestAnAddReleasedAfterCloseGaveUpIsNotLeftInstalled(t *testing.T) {
	ctx := ceilingCtx(t)
	r := oneSlotRuntime(t)
	hold := make(chan struct{})
	h := &heldSink{}
	h.release = hold
	t.Cleanup(h.let)
	r.addHold = func() { <-hold }
	type added struct {
		id  AppID
		err error
	}
	add := make(chan added, 1)
	app := passThroughApp(t, func(event.Event) error { return nil })
	go func() {
		id, err := r.Add(ctx, app)
		add <- added{id, err}
	}()
	gctx, gcancel := context.WithTimeout(ctx, 10*time.Second)
	defer gcancel()
	if !pollUntil(gctx, func() bool { _, n := r.inflight.cgRead(); return n == 1 }) {
		t.Fatal("the Add never entered the in-flight gate within 10 s")
	}
	short, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if err := r.Close(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Close with an Add held: %v; want context.DeadlineExceeded", err)
	}
	h.let()
	var a added
	select {
	case a = <-add:
	case <-ctx.Done():
		t.Fatal("the Add never returned: the ceiling")
	}
	if !errors.Is(a.err, ErrClosed) {
		t.Errorf("the Add released after Close gave up: id %d, %v; want ErrClosed", a.id, a.err)
	}
	second, cancel2 := context.WithTimeout(ctx, 5*time.Second)
	defer cancel2()
	if err := r.Close(second); err != nil {
		t.Errorf("a second Close: %v; want nil (the first left only the held Add, now returned)", err)
	}
	for id, app := range r.appList() {
		if app != nil && appPhase(app.phase.Load()) != phaseRemoved {
			t.Errorf("app %d after both Closes: phase %d, the Add returned (%d, %v); want removed or never installed",
				id, app.phase.Load(), a.id, a.err)
		}
	}
}

// The gate alone: enter is refused once close has begun; close's channel is closed at once when no call is inside,
// and after the last leave otherwise.
func TestInflightGateRefusesAfterClose(t *testing.T) {
	defer func() {
		if v := recover(); v != nil {
			t.Fatalf("the gate panicked: %v", v) // a panicking gate is not built
		}
	}()
	closed := func(ch <-chan struct{}) bool {
		select {
		case <-ch:
			return true
		default:
			return false
		}
	}
	var empty inflightGate
	if ch, first := empty.close(); !closed(ch) || !first {
		t.Errorf("close of an empty gate: its channel closed: %v, the first: %v; want it closed at once, and the first",
			closed(ch), first)
	}
	if empty.enter() {
		t.Error("enter after close: admitted; want refused")
	}

	var g inflightGate
	if !g.enter() || !g.enter() {
		t.Fatal("enter before close: refused; want admitted")
	}
	ch, first := g.close()
	if closed(ch) || !first {
		t.Errorf("close with two calls inside: its channel closed: %v, the first: %v; want it open, and the first",
			closed(ch), first)
	}
	if again, first := g.close(); closed(again) || first {
		t.Errorf("a second close with two calls inside: its channel closed: %v, the first: %v; want it open, and not "+
			"the first", closed(again), first)
	}
	if g.enter() {
		t.Error("enter after close, calls inside: admitted; want refused")
	}
	g.leave()
	if closed(ch) {
		t.Error("one call still inside: the channel is closed; want it open")
	}
	g.leave()
	if !closed(ch) {
		t.Error("the last call left: the channel is open; want it closed")
	}
	if late, first := g.close(); !closed(late) || first {
		t.Errorf("a close after the last call left: its channel closed: %v, the first: %v; want it closed, and not the "+
			"first", closed(late), first)
	}
}

// Of many closes at once, one is the first; whoever has an answer finds the gate shut.
func TestInflightGateNamesOneFirstClose(t *testing.T) {
	t.Parallel()
	for range raceRounds {
		var g inflightGate
		var firsts, entered atomic.Int32
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				if _, first := g.close(); first {
					firsts.Add(1)
				}
				if g.enter() {
					entered.Add(1)
				}
			})
		}
		wg.Wait()
		if f, e := firsts.Load(), entered.Load(); f != 1 || e != 0 {
			t.Fatalf("8 closes at once: %d were the first and %d found a way in; want 1 and 0", f, e)
		}
	}
}

// Close behind a router that waits on a blocked sink (a Write that ignores its context) returns its ctx's error at
// its deadline: Close's drain is bounded by its ctx, so a barrier awaited through requestCommitted, which waits
// whatever ctx does, would fail this test.
func TestCloseReturnsAtDeadlineBehindABlockedSink(t *testing.T) {
	ctx := ceilingCtx(t)
	r := oneSlotRuntime(t)
	h := newHeldSink()
	t.Cleanup(h.let)
	blockRouterOnHeldSink(t, ctx, r, h)

	cctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- r.Close(cctx) }()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Close behind a blocked sink: %v; want context.DeadlineExceeded", err)
		}
	case <-ctx.Done():
		t.Fatal("Close behind a blocked sink never returned: the ceiling")
	}
}

// Activate racing Close on one P, 200 times: whichever wins, Close returns nil and the app ends removed;
// Activate returns nil or ErrClosed.
func TestCloseRacingActivateEndsWithTheAppRemoved(t *testing.T) {
	defer goruntime.GOMAXPROCS(goruntime.GOMAXPROCS(1))
	ctx := ceilingCtx(t)
	for i := range 200 {
		r := oneSlotRuntime(t)
		id, err := r.Add(ctx, passThroughApp(t, func(event.Event) error { return nil }))
		if err != nil {
			t.Fatalf("iteration %d: Add: %v", i, err)
		}
		act := make(chan error, 1)
		go func() { act <- r.Activate(ctx, id) }()
		if err := r.Close(ctx); err != nil {
			t.Fatalf("iteration %d: Close: %v; want nil", i, err)
		}
		if err := <-act; err != nil && !errors.Is(err, ErrClosed) {
			t.Fatalf("iteration %d: Activate: %v; want nil or ErrClosed", i, err)
		}
		if !isRemoved(r, id) {
			t.Fatalf("iteration %d: after Close the app is in phase %d; want removed", i, r.appList()[id].phase.Load())
		}
	}
}

// An Add in flight when Close begins — its install held inside the router (the addHold seam). Close closes
// the gate and waits; once the hold is released the Add returns its id, and Close drains and removes both apps and
// returns nil. The seam holds the install deterministically: holding it behind another app's blocked sink loses the
// race about 1 run in 9 under -count=50 -cpu 1,4, since the router still reads handoffs while it waits on a sink, so
// an Add read just before the wait completes at once.
func TestCloseWaitsForAnAddInFlight(t *testing.T) {
	ctx := ceilingCtx(t)
	r := oneSlotRuntime(t)
	first, err := r.Add(ctx, passThroughApp(t, func(event.Event) error { return nil }))
	if err != nil {
		t.Fatalf("Add of the first app: %v", err)
	}
	hold := make(chan struct{})
	h := &heldSink{} // the release below: let() closes hold once
	h.release = hold
	t.Cleanup(h.let)
	r.addHold = func() { <-hold }

	type added struct {
		id  AppID
		err error
	}
	add := make(chan added, 1)
	go func() {
		id, err := r.Add(ctx, passThroughApp(t, func(event.Event) error { return nil }))
		add <- added{id, err}
	}()
	// The gate's two steps take no lock the router holds: 10 s only breaks a hang.
	gctx, gcancel := context.WithTimeout(ctx, 10*time.Second)
	defer gcancel()
	if !pollUntil(gctx, func() bool { _, n := r.inflight.cgRead(); return n == 1 }) {
		t.Fatal("the Add never entered the in-flight gate within 10 s")
	}
	closed := make(chan error, 1)
	go func() { closed <- r.Close(ctx) }()
	if !pollUntil(gctx, func() bool { c, _ := r.inflight.cgRead(); return c }) {
		t.Fatal("Close never closed the in-flight gate within 10 s")
	}
	select {
	case err := <-closed:
		t.Fatalf("Close returned %v with an Add in flight; want it waiting", err)
	case a := <-add:
		t.Fatalf("the Add returned %v, %v while its install is held", a.id, a.err)
	default:
	}
	h.let()
	var a added
	select {
	case a = <-add:
	case <-ctx.Done():
		t.Fatal("the Add never returned: the ceiling")
	}
	if a.err != nil {
		t.Fatalf("the Add in flight: %v; want its id (it entered before Close began)", a.err)
	}
	select {
	case err := <-closed:
		if err != nil {
			t.Errorf("Close: %v; want nil", err)
		}
	case <-ctx.Done():
		t.Fatal("Close never returned: the ceiling")
	}
	for _, id := range []AppID{first, a.id} {
		if !isRemoved(r, id) {
			t.Errorf("app %d after Close: phase %d; want removed", id, r.appList()[id].phase.Load())
		}
	}
}

// A Remove that fails with a non-ctx error appears in Close's result, never dropped (the seam is removeFault).
func TestCloseReportsARemoveError(t *testing.T) {
	ctx := ceilingCtx(t)
	r := oneSlotRuntime(t)
	planted := errors.New("cg: a planted remove fault")
	r.removeFault = func(AppID) error { return planted }
	if _, err := r.Add(ctx, passThroughApp(t, func(event.Event) error { return nil })); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := r.Close(ctx); !errors.Is(err, planted) {
		t.Errorf("Close: %v; want it to carry the planted Remove error (errors.Join keeps every Remove error)", err)
	}
}

// An Activate the router answered, held before its tail while Close gives up at its deadline, returns ErrClosed and
// starts nothing once released: no flushers, no phase change, no nil on a closed runtime.
func TestActivateAfterCloseGaveUpIsErrClosed(t *testing.T) {
	ctx := ceilingCtx(t)
	r := oneSlotRuntime(t)
	id, err := r.Add(ctx, passThroughApp(t, func(event.Event) error { return nil }))
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	hold, held := make(chan struct{}), make(chan struct{})
	r.activateHold = func() { close(held); <-hold }
	act := make(chan error, 1)
	go func() { act <- r.Activate(ctx, id) }()
	select {
	case <-held:
	case <-ctx.Done():
		t.Fatal("Activate never reached its tail: the ceiling")
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if err := r.Close(cctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Close with a cancelled ctx: %v; want context.Canceled", err)
	}
	close(hold)
	select {
	case err := <-act:
		if !errors.Is(err, ErrClosed) {
			t.Errorf("Activate after Close gave up: %v; want ErrClosed", err)
		}
	case <-ctx.Done():
		t.Fatal("Activate never returned: the ceiling")
	}
	if ph := appPhase(r.appList()[id].phase.Load()); ph == phaseActive {
		t.Errorf("the app is active on a closed runtime; want it never activated by the caller")
	}
}

var fixedStartMs = time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC).UnixMilli()
