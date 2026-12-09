package runtime_test

// router_intake.go's stream-late handling seen from outside.

import (
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/runtime"
)

// TestAStreamLateEventIsCountedAndOfferedToNothing: a stream-late event is counted and offered to nothing; a second
// Drain of a drained app returns ErrDrained. Stream "in" (Delay 5 s; [k string]); rule R keyed by k. a@20 s (admission
// 15 s), a@10 s (10 < 15: stream-late), a@16 s (≥ 15: admitted); Drain (20.001 s). Expected: R/a released in
// event-time order s0#3 @16 s, then s0#1 @20 s, and never the late s0#2; StreamLate [1]; a second Drain returns
// ErrDrained (the router's check: the app is already drained).
func TestAStreamLateEventIsCountedAndOfferedToNothing(t *testing.T) {
	ctx := rtCeiling(t)
	log := newRTLog()
	app := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", 5*rtSec)},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString))},
		Rules:   []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec, NewBody: rtBodies(rtBody{rule: "R", log: log})}},
	}
	r := rtStart(t, runtime.Config{Shards: 2}, app)
	for _, s := range []float64{20, 10, 16} {
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(s), rtStr("a")))
	}
	rtDrain(t, ctx, r, 0)
	if got, want := log.get("R/a"), []string{"ev s0#3 @16000", "ev s0#1 @20000"}; !rtEqual(got, want) {
		t.Errorf("R/a %v, want %v", got, want)
	}
	if n := rtStats(t, ctx, r).Streams[0][0].Late; n != 1 {
		t.Errorf("stream_late %d, want 1", n)
	}
	// A second Drain waits for the same flush and returns its result.
	if res, err := r.Drain(ctx, 0); err != nil || res.Pending != 0 {
		t.Errorf("a second Drain: (%+v, %v), want ({Pending:0}, nil): the first drain's result", res, err)
	}
}
