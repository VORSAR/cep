package cep_test

// The facade under hostile inputs and interleavings: the binding, the boundary at Deploy, the order of the starting
// table rows, the lifecycle under interleavings, and the second Close.

import (
	"context"
	"errors"
	"testing"

	"github.com/vorsar/cep"
	"github.com/vorsar/cep/internal/parser"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/validate"
	cepio "github.com/vorsar/cep/io"
)

// bkPlan parses, checks and plans src as Deploy does.
func bkPlan(t *testing.T, src string) *plan.App {
	t.Helper()
	res, err := parser.Parse("p", src)
	if err != nil {
		t.Fatal(err)
	}
	checked, diags := validate.Check(res.App, validate.Options{})
	for _, d := range diags {
		if !d.Lint {
			t.Fatalf("validate: %+v", d)
		}
	}
	p, err := plan.Build(checked)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestWriterFromAPanickingFillIsDisarmed: a writer kept past its fill cannot write, even when the fill
// panicked: a later Set on it panics with ErrRowUsedAfterFill.
func TestWriterFromAPanickingFillIsDisarmed(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	_, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "p", fcFwdSrc, bind)
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	var kept cepio.RowWriter
	func() {
		defer func() { _ = recover() }()
		_ = in.SendRow(ctx, "", func(w cepio.RowWriter) error { kept = w; panic("the caller's fill fails") }) //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
	}()
	if kept == nil {
		t.Fatal("the fill never ran")
	}
	var got any
	func() {
		defer func() { got = recover() }()
		kept.SetInt(kept.AttrIndex("i"), 1)
	}()
	if err, ok := got.(error); !ok || !errors.Is(err, cep.ErrRowUsedAfterFill) {
		t.Errorf("Set on a writer kept from a fill that panicked: recovered %v; want a panic with ErrRowUsedAfterFill", got)
	}
}

// TestBreakitAddWhileAnotherAppDrains (guard): app A's Stop parked on a sink that holds its Write until its context
// ends; app B deploys, starts, delivers and stops meanwhile; then A's Undeploy cancels the sink's context and both end.
// "Parked" means A's drain has run: the test waits for it before going on. A Stop cancelled before its
// drain ran is undone, and the app's Undeploy then waits for the held sink until its deadline, by design: that timing,
// forced, is TestUndeployAfterACancelledStopWaitsForTheHeldOutput. Left to the scheduler, it hung this test once in
// about 185 runs, under a loaded gate run.
func TestBreakitAddWhileAnotherAppDrains(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	entered := make(chan struct{}, 1)
	hold := &fcFuncSink{mode: cepio.Append, write: func(c context.Context, _ cepio.OutEvent) error {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-c.Done()
		return c.Err()
	}}
	a := fcDeploy(t, ctx, r, "A", fcFwdSrc, cep.WithSink("O", hold))
	fcStart(t, ctx, a)
	fcSend(t, ctx, fcInput(t, a, "S"), fcRow("a", 1, fcAt(1)))
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("A's sink was never called")
	}
	sctx, cancel := context.WithCancel(ctx)
	stopped := make(chan error, 1)
	go func() { _, err := a.Stop(sctx); stopped <- err }()
	fcAwaitDrainRan(t, ctx, a, "S")
	sink, bind := fcSink("O")
	b := fcDeploy(t, ctx, r, "B", fcFwdSrc, bind)
	fcStart(t, ctx, b)
	fcSend(t, ctx, fcInput(t, b, "S"), fcRow("b", 1, fcAt(1)))
	fcStop(t, ctx, b)
	if n := len(sink.Received()); n != 1 {
		t.Errorf("B delivered %d outputs while A drained; want 1", n)
	}
	cancel()
	if err := <-stopped; !errors.Is(err, context.Canceled) {
		t.Errorf("A's Stop with its ctx cancelled: %v; want context.Canceled", err)
	}
	if err := a.Undeploy(ctx); err != nil {
		t.Errorf("A's Undeploy after the cancelled Stop: %v; want nil (the sink's context ends at the removal)", err)
	}
}
