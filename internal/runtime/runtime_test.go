package runtime_test

// Start (runtime.go): its defaults and a refusal validateApp does not check.

import (
	"context"
	goruntime "runtime"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/runtime"
)

// TestStartDefaultsShardsToGOMAXPROCSAndNowToTheWallClock (Shards 0 is GOMAXPROCS; Now nil is the wall clock). Shards 0 and Now nil; one event
// a@1 s and a Drain release it (the wall clock only stamps its arrival: nothing here reads it). Expected: MailboxHigh
// and SaturatedParks have GOMAXPROCS entries; R released a once.
func TestStartDefaultsShardsToGOMAXPROCSAndNowToTheWallClock(t *testing.T) {
	ctx := rtCeiling(t)
	log := newRTLog()
	app := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", 0)},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString))},
		Rules:   []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec, NewBody: rtBodies(rtBody{rule: "R", log: log})}},
	}
	r, err := runtime.Start(runtime.Config{}, []runtime.App{app})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		if err := r.Close(ctx); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	rtSend(t, ctx, r, 0, rtEv(0, rtAt(1), rtStr("a")))
	rtDrain(t, ctx, r, 0)
	st := rtStats(t, ctx, r)
	if n := goruntime.GOMAXPROCS(0); len(st.MailboxHigh) != n || len(st.SaturatedParks) != n {
		t.Errorf("shards: MailboxHigh %d, SaturatedParks %d entries; want GOMAXPROCS = %d", len(st.MailboxHigh), len(st.SaturatedParks), n)
	}
	if got := log.get("R/a"); !rtEqual(got, []string{"ev s0#1 @1000"}) {
		t.Errorf("R/a %v, want [ev s0#1 @1000]", got)
	}
}

// TestStartRefusesANewBodyThatReturnsANilBody: the refusal validateApp does not check. Base: "in" ([k string]), rule R keyed by k, TTL 1 h.
// Refused: a NewBody that returns a nil body (partition refuses it when a shard builds the rule). Schemas shorter than
// Streams, a rule with no inputs and a TObject key type are cases of TestValidateAppRefusesEachMalformedRule.
func TestStartRefusesANewBodyThatReturnsANilBody(t *testing.T) {
	base := func(t *testing.T) runtime.App {
		return runtime.App{
			Streams: []clock.StreamSpec{rtSrc("in", 0)},
			Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString))},
			Rules:   []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec, NewBody: rtBodies(rtBody{rule: "R"})}},
		}
	}
	for _, c := range []struct {
		name string
		bad  func(a *runtime.App)
	}{
		{"nil_body", func(a *runtime.App) { a.Rules[0].NewBody = func(runtime.Emit) partition.Body { return nil } }},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := base(t)
			c.bad(&a)
			r, err := runtime.Start(runtime.Config{Shards: 2, Now: rtNow}, []runtime.App{a})
			if err == nil {
				ctx, cancel := context.WithTimeout(context.Background(), rtCeilingDur)
				defer cancel()
				_ = r.Close(ctx)
				t.Fatalf("Start accepted %s, want an error", c.name)
			}
		})
	}
}
