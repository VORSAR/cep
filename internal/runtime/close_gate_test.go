package runtime

// Add and Activate run inside the in-flight gate; Close closes it first and waits, bounded by its ctx, for the calls inside to leave, then drains and removes
// every app. Run under -race. Internal: the gate is unexported, and an Add in flight is observed through it.

import (
	"context"
	"errors"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
)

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
	if ch := empty.close(); !closed(ch) {
		t.Error("close of an empty gate: its channel is open; want it closed at once")
	}
	if empty.enter() {
		t.Error("enter after close: admitted; want refused")
	}

	var g inflightGate
	if !g.enter() || !g.enter() {
		t.Fatal("enter before close: refused; want admitted")
	}
	ch := g.close()
	if closed(ch) {
		t.Error("close with two calls inside: its channel is closed; want it open")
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
func TestCloseDrainsAnAppActivatedBeforeItBegan(t *testing.T) {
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
		t.Errorf("Close: %v; want it to carry the planted Remove error (errors.Join, A3)", err)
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
