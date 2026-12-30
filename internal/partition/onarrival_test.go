package partition_test

// A rule with Config.OnArrival sees each event at Offer — never buffered, never construct-late — with LastActivity =
// max(LastActivity, Ts) and the key's one TTL timer re-armed at LastActivity + TTL; the TTL purge is on a walk, once
// the due is behind the clock (due < clock). One input stream only, no idleness: whether an on-arrival key purges on
// the rule clock or on its stream's admission watermark does not change these. A panic resets the key. The
// rate-limit anchor lives in the body's OpState, so it is not asserted here. Times are ms; 10:00 is 0.

import (
	"slices"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
)

// oaState is a stateless OpState: no timers (a plain body's).
type oaState struct{}

func (oaState) Walk(func(component, key string, state any)) {}
func (oaState) Timers(dst []clock.Timer) []clock.Timer      { return dst }

func itoa(i int64) string { return keyName(event.Value{Kind: event.TInt, I: i}) }

func oaRule(t *testing.T, onArrival bool, ttl int64, b *oaBody) *partition.Rule {
	t.Helper()
	r, err := partition.NewRule(partition.Config{Inputs: []int{0}, KeyTypes: []event.Type{event.TString}, TTL: ttl, Body: b, OnArrival: onArrival})
	if err != nil {
		t.Fatalf("NewRule: %v", err)
	}
	return r
}

func oaTo(r *partition.Rule, c int64) {
	r.Apply(clock.WMAdvance{StreamID: 0, Contribution: c, Moved: true})
	r.Advance(nil)
}

// TestOnArrivalSeesEventAtOffer: the body sees the event inside Offer, with no walk; nothing is
// buffered; LastActivity is the event's time; the key's one timer is its TTL at 0 + TTL.
func TestOnArrivalSeesEventAtOffer(t *testing.T) {
	t.Parallel()
	b := &oaBody{}
	r := oaRule(t, true, 10*minute, b)
	if late := r.Offer(partition.Single(str("a")), ev(0, 0, 1), 0); late {
		t.Fatal("Offer returned construct-late on an on-arrival rule (§7.2)")
	}
	wantArrivals(t, b, "new a", "ev a @0")
	in := find(r, "a")
	if in == nil {
		t.Fatal("no instance for a after Offer")
	}
	if in.LastActivity != 0 || in.Clock.Events(nil) != nil || !slices.Equal(in.Clock.Timers(nil), []clock.Timer{ttlTimer(10 * minute)}) {
		t.Errorf("instance a: LastActivity %d, buffered %v, timers %v; want 0, none, [TTL @10 min]", in.LastActivity, in.Clock.Events(nil), in.Clock.Timers(nil))
	}
	if err := r.CheckTimers(); err != nil {
		t.Error(err)
	}
}

// TestOnArrivalEventBehindTheClockIsNeverConstructLate: an event behind the construct clock (its stream admitted it:
// e.g. an idle-raised contribution) is never construct-late on an on-arrival rule: the body sees it, ConstructLate
// stays 0.
func TestOnArrivalEventBehindTheClockIsNeverConstructLate(t *testing.T) {
	t.Parallel()
	b := &oaBody{}
	r := oaRule(t, true, 30*minute, b)
	oaTo(r, 10*minute)
	if late := r.Offer(partition.Single(str("a")), ev(0, 5*minute, 1), 5*minute); late {
		t.Error("Offer behind the clock returned construct-late on an on-arrival rule (§7.2)")
	}
	wantArrivals(t, b, "new a", "ev a @300000")
	if st := r.Stats(); st.ConstructLate != 0 {
		t.Errorf("ConstructLate %d, want 0", st.ConstructLate)
	}
}

// TestOnArrivalLastActivityIsMax: out-of-order arrivals: 10 min then 5 min. Both reach the body in
// arrival order; LastActivity stays 10 min; one TTL timer, at 10 min + TTL.
func TestOnArrivalLastActivityIsMax(t *testing.T) {
	t.Parallel()
	b := &oaBody{}
	r := oaRule(t, true, 30*minute, b)
	r.Offer(partition.Single(str("a")), ev(0, 10*minute, 1), 10*minute)
	r.Offer(partition.Single(str("a")), ev(0, 5*minute, 2), 5*minute)
	wantArrivals(t, b, "new a", "ev a @600000", "ev a @300000")
	in := find(r, "a")
	if in == nil || in.LastActivity != 10*minute || !slices.Equal(in.Clock.Timers(nil), []clock.Timer{ttlTimer(40 * minute)}) {
		t.Fatalf("instance %+v; want LastActivity 10 min and one TTL timer at 40 min", in)
	}
	if err := r.CheckTimers(); err != nil {
		t.Error(err)
	}
}

// TestOnArrivalPurgeAfterTTL: the idle-key purge stays on a walk: a@0 with TTL 10 min is not purged at 10 min (due <
// clock is false), and is at 10 min + 1 ms; the freed key starts fresh on its return.
func TestOnArrivalPurgeAfterTTL(t *testing.T) {
	t.Parallel()
	b := &oaBody{}
	r := oaRule(t, true, 10*minute, b)
	r.Offer(partition.Single(str("a")), ev(0, 0, 1), 0)
	oaTo(r, 10*minute)
	if r.Stats().Purged != 0 || r.Len() != 1 {
		t.Fatalf("Purged %d, Len %d at clock 10 min; want 0, 1", r.Stats().Purged, r.Len())
	}
	oaTo(r, 10*minute+1)
	if r.Stats().Purged != 1 || r.Len() != 0 {
		t.Fatalf("Purged %d, Len %d at clock 10 min + 1 ms; want 1, 0", r.Stats().Purged, r.Len())
	}
	r.Offer(partition.Single(str("a")), ev(0, 11*minute, 2), 11*minute)
	wantArrivals(t, b, "new a", "ev a @0", "purge a", "new a", "ev a @660000")
}

// TestOnArrivalPanicResetsKey: a body's panic at Offer resets its key: counted, and the key's next event starts it
// fresh (a second birth), so no per-key state — a rate-limit anchor included, which lives in the OpState — survives
// the reset.
func TestOnArrivalPanicResetsKey(t *testing.T) {
	t.Parallel()
	b := &oaBody{onEvent: func(in *partition.Instance, e event.Event) {
		if e.Ts == 0 {
			panic("planted") //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		}
	}}
	r := oaRule(t, true, 10*minute, b)
	r.Offer(partition.Single(str("a")), ev(0, 0, 1), 0)
	if st := r.Stats(); st.Panics != 1 {
		t.Errorf("Panics %d, want 1", st.Panics)
	}
	r.Offer(partition.Single(str("a")), ev(0, second, 2), second)
	wantArrivals(t, b, "new a", "ev a @0", "new a", "ev a @1000")
	if err := r.CheckTimers(); err != nil {
		t.Error(err)
	}
}

// TestOnArrivalReadsOneStream: an on-arrival rule reads exactly one stream — its purge
// argument and its admission-fed clock assume one.
func TestOnArrivalReadsOneStream(t *testing.T) {
	b := &oaBody{}
	if _, err := partition.NewRule(partition.Config{Inputs: []int{0, 1}, KeyTypes: []event.Type{event.TString}, TTL: 10, Body: b, OnArrival: true}); err == nil {
		t.Fatal("NewRule accepted an on-arrival rule reading two streams")
	}
	if _, err := partition.NewRule(partition.Config{Inputs: []int{0, 1}, KeyTypes: []event.Type{event.TString}, TTL: 10, Body: b}); err != nil {
		t.Fatalf("a buffered rule reading two streams: %v", err)
	}
}

// TestOnArrivalOneTTLTimerPerKey: on the on-arrival path, one TTL timer per key, re-armed from
// the largest event time seen, never one per event — 1,000 events on one key, in and out of order, then 100 keys.
func TestOnArrivalOneTTLTimerPerKey(t *testing.T) {
	t.Parallel()
	const ttl = 10 * 60_000
	r, err := partition.NewRule(partition.Config{Inputs: []int{0}, KeyTypes: []event.Type{event.TString}, TTL: ttl, Body: &oaBody{}, OnArrival: true})
	if err != nil {
		t.Fatal(err)
	}
	key := func(s string) event.Value { return event.Value{Kind: event.TString, Str: s} }
	for i := range int64(1000) {
		ts := i * 1000
		if i%3 == 0 {
			ts -= 1500 // out of order
		}
		r.Offer(partition.Single(key("a")), event.Event{StreamID: 0, Ts: ts}, ts)
	}
	for i := range 100 {
		r.Offer(partition.Single(key("k"+itoa(int64(i)))), event.Event{StreamID: 0, Ts: 0}, 0)
	}
	if err := r.CheckTimers(); err != nil {
		t.Fatal(err)
	}
	var timers, keys int
	r.Walk(func(component, _ string, state any) {
		if is, ok := state.(partition.InstanceState); ok && component == "instance" {
			keys++
			for _, tm := range is.Timers {
				if tm.Kind == clock.TTLPurge {
					timers++
				}
			}
		}
	})
	if keys != 101 || timers != 101 {
		t.Errorf("%d keys with %d TTL timers, want 101 and 101 (one per key)", keys, timers)
	}
}

// TestTheBodySeesHowFarEachEventReaches: during OnEvent the instance's Reached is the time the event was offered with on
// an on-arrival rule, whatever the event's date, and the event's own date on a rule whose clock releases its events.
// The key's activity and its TTL stay on the largest date.
func TestTheBodySeesHowFarEachEventReaches(t *testing.T) {
	t.Parallel()
	offers := []struct{ date, reached int64 }{{51 * minute, minute}, {2 * minute, 2 * minute}, {40 * minute, 3 * minute}}
	for _, c := range []struct {
		name      string
		onArrival bool
		want      []int64
	}{
		{"on arrival", true, []int64{minute, 2 * minute, 3 * minute}},
		{"released by the clock, in date order", false, []int64{2 * minute, 40 * minute, 51 * minute}},
	} {
		var got []int64
		r := oaRule(t, c.onArrival, 10*minute, &oaBody{onEvent: func(in *partition.Instance, _ event.Event) {
			got = append(got, in.Reached)
		}})
		for i, o := range offers {
			r.Offer(partition.Single(str("a")), ev(0, o.date, uint64(i+1)), o.reached)
		}
		oaTo(r, 51*minute+1)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: OnEvent saw Reached %v; want %v", c.name, got, c.want)
		}
		in := find(r, "a")
		if in == nil || in.LastActivity != 51*minute || !slices.Equal(in.Clock.Timers(nil), []clock.Timer{ttlTimer(61 * minute)}) {
			t.Errorf("%s: instance %+v; want LastActivity 51 min and one TTL timer at 61 min", c.name, in)
		}
	}
}
