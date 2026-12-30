package partition_test

// A body's panic is recovered inside partition and resets its key as a purge does; the walk continues; OnPurge's own
// panic still completes the purge; Rule.Pending counts the pending timers of every resident key, TTL timers and
// discards excepted. Helpers here are prefixed pn (this file's only).
//
// Times are ms (absolute values do not matter to a Rule). A walk releases an event when Ts < clock and fires a timer
// when due < clock.

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
)

func pnEv(ts int64, seq uint64) event.Event { return event.Event{StreamID: 0, Ts: ts, Seq: seq} }

func pnAdv(c int64) clock.WMAdvance {
	return clock.WMAdvance{StreamID: 0, Contribution: c, Moved: true}
}

// pnState implies exactly the timers it scheduled and has not seen fire.
type pnState struct{ timers []clock.Timer }

func (s *pnState) Walk(fn func(component, key string, state any)) { fn("op", "", len(s.timers)) }
func (s *pnState) Timers(dst []clock.Timer) []clock.Timer         { return append(dst, s.timers...) }

// pnBody records "ev <key> @<ts>", "tm <key> @<due>", "purge <key>"; sched names a release's timers; panicOn and
// purgePanicOn name keys whose OnEvent (after scheduling and recording) or OnPurge panics.
type pnBody struct {
	log          []string
	sched        func(e event.Event) []clock.Timer
	panicOn      string
	purgePanicOn string
}

func (b *pnBody) NewState(*partition.Instance) partition.OpState { return &pnState{} }

func (b *pnBody) OnEvent(in *partition.Instance, e event.Event) {
	b.log = append(b.log, fmt.Sprintf("ev %s @%d", in.Key.First.Str, e.Ts))
	st := in.Op.(*pnState)
	if b.sched != nil {
		for _, tm := range b.sched(e) {
			in.Clock.Schedule(tm.Due, tm.Kind, tm.Ref)
			st.timers = append(st.timers, tm)
		}
	}
	if in.Key.First.Str == b.panicOn {
		panic("pn: a body's panic in OnEvent") //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
	}
}

func (b *pnBody) OnTimers(in *partition.Instance, fires []clock.Timer, _ any) {
	st := in.Op.(*pnState)
	for _, tm := range fires {
		b.log = append(b.log, fmt.Sprintf("tm %s @%d", in.Key.First.Str, tm.Due))
		st.timers = slices.DeleteFunc(st.timers, func(x clock.Timer) bool { return x.Kind == tm.Kind && x.Ref == tm.Ref })
	}
}

func (b *pnBody) OnDiscard(*partition.Instance, []uint64) {}

func (b *pnBody) OnPurge(in *partition.Instance) {
	b.log = append(b.log, "purge "+in.Key.First.Str)
	if in.Key.First.Str == b.purgePanicOn {
		panic("pn: a body's panic in OnPurge") //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
	}
}

func pnRule(t *testing.T, ttl int64, b *pnBody) *partition.Rule {
	t.Helper()
	r, err := partition.NewRule(partition.Config{Inputs: []int{0}, KeyTypes: []event.Type{event.TString}, TTL: ttl, Body: b})
	if err != nil {
		t.Fatalf("NewRule: %v", err)
	}
	return r
}

// pnAdvance applies c and walks; a panic escaping Advance fails the test.
func pnAdvance(t *testing.T, r *partition.Rule, c int64) {
	t.Helper()
	r.Apply(pnAdv(c))
	func() {
		defer func() {
			if p := recover(); p != nil {
				t.Fatalf("Advance(clock %d) panicked: %v (partition recovers a body's panic per callback)", c, p)
			}
		}()
		r.Advance(nil)
	}()
}

// pnInstance returns key's resident instance, or nil.
func pnInstance(r *partition.Rule, key string) *partition.Instance {
	var found *partition.Instance
	r.Instances(func(in *partition.Instance) {
		if in.Key.First.Str == key {
			found = in
		}
	})
	return found
}

// TestBodyPanicResetsTheKey: ok1 @1 s, boom @2 s, ok2 @3 s, boom @4 s are offered (TTL 10 s; each release schedules
// Completion at ts + 5 s, ref 1); boom's OnEvent schedules, records, then panics. Apply 3.5 s and Advance once:
//   - the walk releases ok1@1, boom@2 (panics), ok2@3, all in this one Advance (the walk continues);
//   - boom is reset as a purge resets it: CancelAll (its Completion @7 s and TTL @12 s are gone), Op nil,
//     LastActivity −∞; its buffered boom@4 stays, so it stays resident;
//   - Stats: Panics 1, Purged 0; CheckTimers holds.
//
// Then Apply 4.5 s: boom@4 is released into a fresh state (NewState again) and panics again: Panics 2; after the walk
// boom is unborn with nothing buffered, so it is freed: 2 resident keys (ok1, ok2). ok1's and ok2's Completion
// (@6 s, @8 s) are not yet due.
func TestBodyPanicResetsTheKey(t *testing.T) {
	t.Parallel()
	b := &pnBody{panicOn: "boom", sched: func(e event.Event) []clock.Timer {
		return []clock.Timer{{Due: e.Ts + 5*second, Kind: clock.Completion, Ref: 1}}
	}}
	r := pnRule(t, 10*second, b)
	for i, x := range []struct {
		k  string
		ts int64
	}{{"ok1", 1 * second}, {"boom", 2 * second}, {"ok2", 3 * second}, {"boom", 4 * second}} {
		if r.Offer(partition.Single(str(x.k)), pnEv(x.ts, uint64(i+1)), x.ts) {
			t.Fatalf("offer %s@%d: construct-late, want buffered", x.k, x.ts)
		}
	}
	pnAdvance(t, r, 3500)
	if want := []string{"ev ok1 @1000", "ev boom @2000", "ev ok2 @3000"}; !slices.Equal(b.log, want) {
		t.Fatalf("one Advance released %v, want %v (the walk continues past a body's panic)", b.log, want)
	}
	if st := r.Stats(); st.Panics != 1 || st.Purged != 0 {
		t.Errorf("Stats %+v, want Panics 1, Purged 0 (a reset is not a purge)", st)
	}
	boom := pnInstance(r, "boom")
	switch {
	case boom == nil:
		t.Fatalf("boom freed, want resident: its buffered boom@4 s starts it fresh")
	case boom.Op != nil || boom.LastActivity != math.MinInt64:
		t.Errorf("boom after its panic: Op %v, LastActivity %d; want nil, MinInt64 (reset as a purge resets)", boom.Op, boom.LastActivity)
	case len(boom.Clock.Timers(nil)) != 0:
		t.Errorf("boom's timers %v, want none (CancelAll)", boom.Clock.Timers(nil))
	}
	if err := r.CheckTimers(); err != nil {
		t.Errorf("CheckTimers after the panic: %v", err)
	}

	pnAdvance(t, r, 4500)
	if st := r.Stats(); st.Panics != 2 {
		t.Errorf("Panics %d, want 2 (boom@4 s panics in its fresh state)", st.Panics)
	}
	if n := r.Len(); n != 2 || pnInstance(r, "boom") != nil {
		t.Errorf("resident %d (boom %v), want 2 and boom freed (unborn, nothing buffered)", n, pnInstance(r, "boom"))
	}
	if err := r.CheckTimers(); err != nil {
		t.Errorf("CheckTimers: %v", err)
	}
}

// TestPanicInOnPurgeStillPurges: key a (TTL 5 s; no body timers) is released at 0 s (Apply 0.5 s), its TTL purge
// due 5 s; Apply 6 s fires it; OnPurge panics. The purge still completes: a is reset and,
// holding nothing, freed — never left born without a TTL timer. Panics 1; CheckTimers holds. Then b @7 s is offered
// and Apply 8 s releases it: the walk works after the panic. Purged is 1: the purge completed, and its OnPurge panic
// counts in Panics as well.
func TestPanicInOnPurgeStillPurges(t *testing.T) {
	t.Parallel()
	b := &pnBody{purgePanicOn: "a"}
	r := pnRule(t, 5*second, b)
	r.Offer(partition.Single(str("a")), pnEv(0, 1), 0)
	pnAdvance(t, r, 500)
	pnAdvance(t, r, 6*second)
	if want := []string{"ev a @0", "purge a"}; !slices.Equal(b.log, want) {
		t.Fatalf("log %v, want %v", b.log, want)
	}
	if st := r.Stats(); st.Panics != 1 {
		t.Errorf("Panics %d, want 1", st.Panics)
	}
	if st := r.Stats(); st.Purged != 1 {
		t.Errorf("Purged %d, want 1: a purge whose OnPurge panicked still completed", st.Purged)
	}
	if a := pnInstance(r, "a"); a != nil {
		t.Errorf("a resident after its purge (Op %v, timers %v), want freed", a.Op, a.Clock.Timers(nil))
	}
	if err := r.CheckTimers(); err != nil {
		t.Errorf("CheckTimers: %v", err)
	}
	r.Offer(partition.Single(str("b")), pnEv(7*second, 2), 7*second)
	pnAdvance(t, r, 8*second)
	if want := []string{"ev a @0", "purge a", "ev b @7000"}; !slices.Equal(b.log, want) {
		t.Errorf("log %v, want %v", b.log, want)
	}
}

// TestPendingExcludesTTL: TTL 5 s; each release schedules Completion at ts + 2 s (ref 1)
// and DelayDue at ts + 100 s (ref 2). Offer a@0, b@1 s.
//   - Before any walk: nothing born, no timers: Pending 0.
//   - Apply 0.5 s: releases a@0 → a: TTL @5 s, C @2 s, D @100 s → Pending 2 (TTL excepted).
//   - Apply 3 s: releases b@1 s (TTL @6 s, C @3 s, D @101 s); fires a's C @2 s (2 < 3) → a: D; b: C, D → Pending 3.
//   - Apply 5.5 s: fires b's C @3 s; a's TTL @5 s purges a (CancelAll: its D goes) → b: D → Pending 1.
func TestPendingExcludesTTL(t *testing.T) {
	t.Parallel()
	b := &pnBody{sched: func(e event.Event) []clock.Timer {
		return []clock.Timer{{Due: e.Ts + 2*second, Kind: clock.Completion, Ref: 1}, {Due: e.Ts + 100*second, Kind: clock.DelayDue, Ref: 2}}
	}}
	r := pnRule(t, 5*second, b)
	r.Offer(partition.Single(str("a")), pnEv(0, 1), 0)
	r.Offer(partition.Single(str("b")), pnEv(1*second, 2), 1*second)
	pending := func(want int, when string) {
		t.Helper()
		var got int
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("Pending panicked %s: %v", when, p)
				}
			}()
			got = r.Pending()
		}()
		if got != want {
			t.Errorf("Pending %s: %d, want %d (TTL timers excepted)", when, got, want)
		}
	}
	pending(0, "before any walk")
	pnAdvance(t, r, 500)
	pending(2, "after a@0 s")
	pnAdvance(t, r, 3*second)
	pending(3, "after b@1 s and a's C @2 s")
	pnAdvance(t, r, 5500)
	pending(1, "after a's purge and b's C @3 s")
	if err := r.CheckTimers(); err != nil {
		t.Errorf("CheckTimers: %v", err)
	}
}

// TestPendingLeavesOutDiscards: a discard only throws a match away, so no output waits for it and Pending leaves it
// out; a completion makes an output once its time comes, so Pending counts it. One key, TTL 60 s: a@0's release
// schedules Discard @10 s (ref 1), a@1 s's schedules Completion @3 s (ref 2).
//   - Apply 0.5 s: releases a@0 → the discard and the TTL timer → Pending 0.
//   - Apply 2 s: releases a@1 s → the completion too → Pending 1.
//   - Apply 4 s: fires the completion; the discard is still set → Pending 0.
//
// CheckTimers goes on comparing the discard with the state: it holds while the state implies the discard, and names
// the discard once the state no longer does.
func TestPendingLeavesOutDiscards(t *testing.T) {
	t.Parallel()
	discard := clock.Timer{Due: 10 * second, Kind: clock.Discard, Ref: 1}
	completion := clock.Timer{Due: 3 * second, Kind: clock.Completion, Ref: 2}
	b := &pnBody{sched: func(e event.Event) []clock.Timer {
		if e.Ts == 0 {
			return []clock.Timer{discard}
		}
		return []clock.Timer{completion}
	}}
	r := pnRule(t, 60*second, b)
	r.Offer(partition.Single(str("a")), pnEv(0, 1), 0)
	r.Offer(partition.Single(str("a")), pnEv(1*second, 2), 1*second)
	for _, step := range []struct {
		clock  int64
		timers []clock.Timer // the key's pending timers after the walk, in walk order
		want   int
	}{
		{500, []clock.Timer{discard, ttlTimer(60 * second)}, 0},
		{2 * second, []clock.Timer{completion, discard, ttlTimer(61 * second)}, 1},
		{4 * second, []clock.Timer{discard, ttlTimer(61 * second)}, 0},
	} {
		pnAdvance(t, r, step.clock)
		if got := pnInstance(r, "a").Clock.Timers(nil); !slices.Equal(got, step.timers) {
			t.Fatalf("at clock %d the key holds %v, want %v", step.clock, got, step.timers)
		}
		if got := r.Pending(); got != step.want {
			t.Errorf("Pending at clock %d: %d, want %d (the key holds %v)", step.clock, got, step.want, step.timers)
		}
		if err := r.CheckTimers(); err != nil {
			t.Errorf("CheckTimers at clock %d: %v", step.clock, err)
		}
	}
	if want := []string{"ev a @0", "ev a @1000", "tm a @3000"}; !slices.Equal(b.log, want) {
		t.Errorf("log %v, want %v", b.log, want)
	}
	pnInstance(r, "a").Op.(*pnState).timers = nil
	if err := r.CheckTimers(); err == nil || !strings.Contains(err.Error(), fmt.Sprint(discard)) {
		t.Errorf("CheckTimers with a state that lost its discard: %v, want an error naming %v", err, discard)
	}
}

// TestTimerFreeRefusesATimer: a timer reaching a timer-free body is a fault, never dropped in silence: TimerFree's
// OnTimers panics, which partition recovers, counts as the body's panic and answers by resetting the key.
func TestTimerFreeRefusesATimer(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("TimerFree.OnTimers dropped a timer in silence; want a panic partition counts")
		}
	}()
	partition.TimerFree{}.OnTimers(nil, []clock.Timer{{Kind: clock.Completion}}, nil)
}
