package scenario_test

// Several apps on one runtime: each app's lifecycle goes on while another app's is held.

import (
	"context"
	"errors"
	"testing"

	"github.com/vorsar/cep"
	cepio "github.com/vorsar/cep/io"
)

// TestAnAppRunsWhileAnotherDrainsOnAHeldSink (guard): app A's Stop parked on a sink that holds its Write until its context
// ends; app B deploys, starts, delivers and stops meanwhile; then A's Undeploy cancels the sink's context and both end.
// "Parked" means A's drain has run: the test waits for it before going on. A Stop cancelled before its
// drain ran is undone, and the app's Undeploy then waits for the held sink until its deadline, by design: that timing,
// forced, is TestUndeployAfterACancelledStopWaitsForTheHeldOutput. Left to the scheduler, it hung this test once in
// about 185 runs, under a loaded gate run.
func TestAnAppRunsWhileAnotherDrainsOnAHeldSink(t *testing.T) {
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
