package runtime_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/runtime"
)

// TestCvFailedRedrainKeepsTheInputEnded: after an app's drain has completed, a second Drain whose context has already
// passed returns DeadlineExceeded and leaves the app's input closed: Send returns ErrDrained to its caller and nothing
// reaches the router. The failed Drain queued nothing; the first Drain already queued the quiet item, so
// releaseDraining leaves the app draining.
// Stream "in" ([k string]); rule R keyed by k. Steps: a@1 s; Drain (completes); Send a@2 s → ErrDrained; Drain under a
// passed deadline → DeadlineExceeded; then Send a@3 s → ErrDrained; Stats: AfterDrain [0] (nothing reached the router).
func TestCvFailedRedrainKeepsTheInputEnded(t *testing.T) {
	ctx := rtCeiling(t)
	app := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", 0)},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString))},
		Rules:   []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec, NewBody: rtBodies(rtBody{rule: "R"})}},
	}
	r := rtStart(t, runtime.Config{Shards: 2}, app)
	rtSend(t, ctx, r, 0, rtEv(0, rtAt(1), rtStr("a")))
	rtDrain(t, ctx, r, 0)
	if err := r.Send(ctx, 0, rtEv(0, rtAt(2), rtStr("a"))); !errors.Is(err, runtime.ErrDrained) {
		t.Fatalf("Send after a completed Drain: %v, want ErrDrained", err)
	}
	passed, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer cancel()
	if _, err := r.Drain(passed, 0); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a second Drain under a passed deadline: %v, want DeadlineExceeded", err)
	}
	if err := r.Send(ctx, 0, rtEv(0, rtAt(3), rtStr("a"))); !errors.Is(err, runtime.ErrDrained) {
		t.Errorf("Send after the drain, behind a failed second Drain: %v, want ErrDrained (design v2 §2, owner F5)", err)
	}
	if n := rtStats(t, ctx, r).Streams[0][0].AfterDrain; n != 0 {
		t.Errorf("AfterDrain %d, want 0: the Send should have been refused in its caller", n)
	}
}
