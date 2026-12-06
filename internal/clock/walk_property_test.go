package clock_test

// The rule clock's walk under a random test-double operator and at its edge cases: the operator schedules, cancels
// and replaces timers from inside the callbacks, the walk's result is the same whatever the advance granularity,
// and each edge-case test names the rule it checks.

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
)

const (
	phaseEvent = iota
	phaseInclusive
	phaseStrict
)

// randomOperator is a deterministic test-double operator over one rule clock. Its callbacks schedule, re-arm, cancel and
// purge as a pattern operator would, as a pure function of (key ordinal, item), never of the clock. It records the
// callback sequence and checks the walk's invariants as it goes.
type randomOperator struct {
	t        *testing.T
	rc       *clock.RuleClock
	log      []string
	pos      [2]int64 // (instant, phase) of the last item: non-decreasing when no callback schedules into the past
	posSet   bool
	nEvents  int
	seen     map[evKey]int
	discards map[[2]uint64]int64 // each pending Discard's due by (key ordinal, ref): its place in the walk
}

func (o *randomOperator) at(instant int64, phase int, what string) {
	o.t.Helper()
	p := [2]int64{instant, int64(phase)}
	if o.posSet && (p[0] < o.pos[0] || (p[0] == o.pos[0] && p[1] < o.pos[1])) {
		o.t.Errorf("walk went backwards: %s at (instant %d, phase %d) after (instant %d, phase %d)",
			what, instant, phase, o.pos[0], o.pos[1])
	}
	o.pos, o.posSet = p, true
}

// schedule schedules a timer on in, noting a Discard's due so OnDiscard can place it in the walk.
func (o *randomOperator) schedule(in *clock.Instance, due int64, k clock.TimerKind, ref uint64) {
	in.Schedule(due, k, ref)
	if k == clock.Discard {
		o.discards[[2]uint64{in.Ordinal(), ref}] = due // a second Schedule replaces it, as the clock does
	}
}

// cancelDiscard cancels a pending Discard and forgets its due.
func (o *randomOperator) cancelDiscard(in *clock.Instance, ref uint64) {
	if in.Cancel(clock.Discard, ref) {
		delete(o.discards, [2]uint64{in.Ordinal(), ref})
	}
}

// cancelAll is the purge's reset: every pending timer of the key goes, its Discards' dues with it.
func (o *randomOperator) cancelAll(in *clock.Instance) {
	in.CancelAll()
	for k := range o.discards {
		if k[0] == in.Ordinal() {
			delete(o.discards, k)
		}
	}
}

func (o *randomOperator) callbacks() clock.Callbacks {
	return clock.Callbacks{
		OnEvent: func(in *clock.Instance, e event.Event) {
			if e.Ts >= o.rc.Clock() && o.rc.Clock() != math.MaxInt64 { // an instant is finalized only once the clock is past it
				o.t.Errorf("event %+v released with Ts ≥ clock %d", evKeyOf(e), o.rc.Clock())
			}
			o.at(e.Ts, phaseEvent, "event")
			o.seen[evKeyOf(e)]++
			o.nEvents++
			o.log = append(o.log, fmt.Sprintf("E k%d s%d t%d q%d", in.Ordinal(), e.StreamID, e.Ts, e.Seq))
			h := mixHash(in.Ordinal(), uint64(e.Ts), e.Seq)
			// re-arm the TTL at release (ADR-0004 §5 as annotated); its ref varies on purpose
			in.Schedule(e.Ts+int64(h%4), clock.TTLPurge, h%5)
			// an inclusive timer of a varying kind, at or after the event
			kinds := []clock.TimerKind{clock.Completion, clock.CronClose, clock.DelayDue, clock.BatchClose}
			in.Schedule(e.Ts+int64((h>>8)%3), kinds[(h>>16)%4], (h>>20)%2)
			if (h>>24)%2 == 0 {
				o.schedule(in, e.Ts+int64((h>>28)%3), clock.Discard, e.Seq)
			}
			if (h>>32)%3 == 0 {
				o.cancelDiscard(in, e.Seq-1)
			}
		},
		OnTimers: func(in *clock.Instance, fires []clock.Timer) {
			if len(fires) == 0 {
				o.t.Errorf("empty OnTimers batch")
			}
			for _, tm := range fires {
				ph := phaseInclusive
				if tm.Kind == clock.TTLPurge {
					ph = phaseStrict
				}
				if tm.Due >= o.rc.Clock() && o.rc.Clock() != math.MaxInt64 { // every kind needs clock > due
					o.t.Errorf("%+v fired with clock %d (needs clock > due, or +∞)", tm, o.rc.Clock())
				}
				if tm.Kind == clock.Discard {
					o.t.Errorf("Discard through OnTimers: %+v", tm)
				}
				o.at(tm.Due, ph, "timer")
				o.log = append(o.log, fmt.Sprintf("T k%d d%d K%d r%d", in.Ordinal(), tm.Due, tm.Kind, tm.Ref))
			}
			for _, tm := range fires {
				switch {
				case tm.Kind == clock.TTLPurge:
					o.cancelAll(in) // the purge's reset; buffered events stay
				case tm.Kind == clock.Completion && tm.Ref == 0:
					in.Schedule(tm.Due+1, clock.CronClose, 7) // a follow-up that joins the walk in order
				case tm.Kind == clock.CronClose && tm.Ref == 1:
					o.cancelDiscard(in, uint64(tm.Due)) // cancel from inside a group
				}
			}
		},
		OnDiscard: func(in *clock.Instance, refs []uint64) {
			if len(refs) == 0 {
				o.t.Errorf("empty OnDiscard batch")
			}
			o.log = append(o.log, fmt.Sprintf("D k%d", in.Ordinal()))
			for _, r := range refs {
				key := [2]uint64{in.Ordinal(), r}
				if due, ok := o.discards[key]; !ok {
					o.t.Errorf("discard r%d of key %d: no pending Discard with that ref", r, in.Ordinal())
				} else {
					if due >= o.rc.Clock() && o.rc.Clock() != math.MaxInt64 { // clock > due
						o.t.Errorf("discard r%d due %d fired with clock %d (needs clock > due, or +∞)", r, due, o.rc.Clock())
					}
					o.at(due, phaseStrict, "discard")
					delete(o.discards, key)
				}
				o.log = append(o.log, fmt.Sprintf("  r%d", r))
			}
		},
	}
}

type walkScenario struct {
	keys   int
	events []struct {
		key int
		e   event.Event
	}
	timers []struct {
		key  int
		due  int64
		kind clock.TimerKind
		ref  uint64
	}
}

func randomScenario(seed uint64) walkScenario {
	r := &xorshift{s: seed*0x9E3779B97F4A7C15 + 1}
	var sc walkScenario
	sc.keys = 1 + r.intn(4)
	n := r.intn(14)
	seq := map[int]uint64{}
	for i := 0; i < n; i++ {
		sid := r.intn(3)
		seq[sid]++
		sc.events = append(sc.events, struct {
			key int
			e   event.Event
		}{r.intn(sc.keys), ev(sid, int64(r.intn(12)), seq[sid])})
	}
	m := r.intn(8)
	for i := 0; i < m; i++ {
		sc.timers = append(sc.timers, struct {
			key  int
			due  int64
			kind clock.TimerKind
			ref  uint64
		}{r.intn(sc.keys), int64(r.intn(15)), clock.TimerKind(1 + r.intn(6)), uint64(r.intn(3))})
	}
	return sc
}

// runScenario buffers the scenario into a fresh rule clock (input stream 0), then walks it to each target in turn.
// It returns the callback log and the instances.
func runScenario(t *testing.T, sc walkScenario, targets []int64) ([]string, *randomOperator, []*clock.Instance) {
	t.Helper()
	rc := clock.NewRuleClock([]int{0})
	ins := make([]*clock.Instance, sc.keys)
	for i := range ins {
		ins[i] = rc.NewInstance()
	}
	op := &randomOperator{t: t, rc: rc, seen: map[evKey]int{}, discards: map[[2]uint64]int64{}}
	for _, b := range sc.events {
		if ins[b.key].Buffer(b.e) {
			t.Fatalf("event %+v construct-late on a fresh clock at −∞", evKeyOf(b.e))
		}
	}
	for _, tm := range sc.timers {
		op.schedule(ins[tm.key], tm.due, tm.kind, tm.ref)
	}
	for _, x := range targets {
		moveClockTo(rc, x, 0)
		if rc.Clock() < x {
			t.Fatalf("clock %d below target %d", rc.Clock(), x)
		}
		rc.Advance(op.callbacks()) // the position check runs across advances too: the walk only moves forward
	}
	return op.log, op, ins
}

// TestRuleClockWalkIsTheSameWhateverTheAdvanceGranularity: SEMANTICS §6.4 — results do not depend on how far one advance jumps. Over 3000
// random scenarios (several keys, equal timestamps, equal dues, every kind, callbacks that schedule, re-arm, cancel and
// purge), one advance, random splits and one-ms steps give the same callback log; the same input twice gives the same
// log; every buffered event is released exactly once; every instance ends Empty.
func TestRuleClockWalkIsTheSameWhateverTheAdvanceGranularity(t *testing.T) {
	const final = 40
	for seed := uint64(0); seed < 3000; seed++ {
		sc := randomScenario(seed)
		one, op, ins := runScenario(t, sc, []int64{final})
		again, _, _ := runScenario(t, sc, []int64{final})
		if !reflect.DeepEqual(one, again) {
			t.Fatalf("seed %d: same input twice, different logs:\n%v\n%v", seed, one, again)
		}
		// splits
		r := &xorshift{s: seed + 77}
		var splits []int64
		for x := int64(-2); x < final; x += int64(1 + r.intn(6)) {
			splits = append(splits, x)
		}
		splits = append(splits, final)
		split, _, _ := runScenario(t, sc, splits)
		var steps []int64
		for x := int64(-1); x <= final; x++ {
			steps = append(steps, x)
		}
		step, _, _ := runScenario(t, sc, steps)
		if !reflect.DeepEqual(one, split) {
			t.Fatalf("seed %d: one advance vs splits %v differ:\none:   %v\nsplit: %v", seed, splits, one, split)
		}
		if !reflect.DeepEqual(one, step) {
			t.Fatalf("seed %d: one advance vs one-ms steps differ:\none:  %v\nstep: %v", seed, one, step)
		}
		if op.nEvents != len(sc.events) {
			t.Fatalf("seed %d: %d events released, %d buffered", seed, op.nEvents, len(sc.events))
		}
		for k, n := range op.seen {
			if n != 1 {
				t.Fatalf("seed %d: event %+v released %d times", seed, k, n)
			}
		}
		// everything left is a timer due at or before 40+4; walk to +∞ and every key must be Empty
		moveClockTo(op.rc, posInf, 0)
		op.rc.Advance(op.callbacks())
		for i, in := range ins {
			if !in.Empty() {
				t.Fatalf("seed %d: key %d not Empty after the clock reached +∞", seed, i)
			}
			op.rc.Free(in)
		}
	}
}

// TestRuleClockAdvanceReleasesOnlyEventsBehindTheClock: an advance to x releases exactly the events with Ts < x (an
// instant is finalized only once the clock is past it) and leaves the rest buffered (Empty false
// while one is held), whatever x.
func TestRuleClockAdvanceReleasesOnlyEventsBehindTheClock(t *testing.T) {
	for seed := uint64(0); seed < 500; seed++ {
		sc := randomScenario(seed)
		for x := int64(-1); x <= 12; x++ {
			_, op, ins := runScenario(t, sc, []int64{x})
			want := 0
			held := make([]int, sc.keys)
			for _, b := range sc.events {
				if b.e.Ts < x {
					want++
				} else {
					held[b.key]++
				}
			}
			if op.nEvents != want {
				t.Fatalf("seed %d x %d: released %d, want %d", seed, x, op.nEvents, want)
			}
			for k, n := range held {
				if n > 0 && ins[k].Empty() {
					t.Fatalf("seed %d x %d: key %d holds %d events but reports Empty", seed, x, k, n)
				}
			}
		}
	}
}

// TestInstanceCancelAllInsideAPurgeDropsTheKeysSameInstantDiscard: the purge precedes the discard at one instant and its
// CancelAll inside OnTimers removes the key's discard due at that very instant; another key's discard still fires.
func TestInstanceCancelAllInsideAPurgeDropsTheKeysSameInstantDiscard(t *testing.T) {
	rc := clock.NewRuleClock([]int{0})
	a, b := rc.NewInstance(), rc.NewInstance()
	a.Schedule(5, clock.Discard, 0) // ref 0 < the TTL's ref: the kind still orders the purge first
	a.Schedule(5, clock.TTLPurge, 9)
	b.Schedule(5, clock.Discard, 1)
	rec := &recorder{t: t, onTimer: func(in *clock.Instance, tm clock.Timer) {
		if tm.Kind == clock.TTLPurge {
			in.CancelAll()
		}
	}}
	moveClockTo(rc, 6, 0)
	got := rec.advance(rc)
	want := []item{fired(0, 5, clock.TTLPurge, 9), discarded(1, 1)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if !a.Empty() || !b.Empty() {
		t.Fatalf("Empty: a %v b %v", a.Empty(), b.Empty())
	}
}

// TestRuleClockATimerScheduledForAnotherKeyJoinsTheWalkInBirthOrder: OnEvent of key 1 schedules an inclusive timer for key 0 at the
// same instant; it joins the walk in order. Keys go in BIRTH order (the oracle's, as the two tests below pin): key 1
// was born first, by its own timer; key 0 is born only when the callback schedules for it. The instant 5 goes once
// the clock is past it, at 6.
func TestRuleClockATimerScheduledForAnotherKeyJoinsTheWalkInBirthOrder(t *testing.T) {
	rc := clock.NewRuleClock([]int{0})
	k0, k1 := rc.NewInstance(), rc.NewInstance()
	k1.Buffer(ev(0, 5, 1))
	k1.Schedule(5, clock.Completion, 0)
	rec := &recorder{t: t, onEvent: func(in *clock.Instance, e event.Event) { k0.Schedule(5, clock.DelayDue, 3) }}
	moveClockTo(rc, 5, 0)
	if got := rec.advance(rc); len(got) != 0 {
		t.Fatalf("clock 5 delivered %+v; the instant 5 waits for the clock to pass it", got)
	}
	moveClockTo(rc, 6, 0)
	got := rec.advance(rc)
	want := []item{released(1, 0, 5, 1), fired(1, 5, clock.Completion, 0), fired(0, 5, clock.DelayDue, 3)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// TestRuleClockEveryKeyKeepsAnEventAtAPendingTimersInstant: no key seals an instant; construct-late is
// Ts < clock alone. At clock 5 key c's Discard due 4 fires (4 < 5) and
// key a's Completion due 5 waits; then an event at 5 is kept for every key — a, whose timer is pending at 5, b,
// which has none, and c, whose strict timer just fired. At clock 6 the instant 5 goes: the three events in
// event.Compare order, then a's Completion. Then 5 < 6 makes an event at 5 construct-late for every key alike.
func TestRuleClockEveryKeyKeepsAnEventAtAPendingTimersInstant(t *testing.T) {
	rc := clock.NewRuleClock([]int{0})
	a, b, c := rc.NewInstance(), rc.NewInstance(), rc.NewInstance()
	a.Schedule(5, clock.Completion, 0)
	c.Schedule(4, clock.Discard, 0)
	rec := &recorder{t: t}
	moveClockTo(rc, 5, 0)
	if got, want := rec.advance(rc), []item{discarded(2, 0)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("clock 5: got %+v, want %+v (only the Discard due 4)", got, want)
	}
	for i, in := range []*clock.Instance{a, b, c} {
		if in.Buffer(ev(0, 5, uint64(i+1))) {
			t.Fatalf("key %d: event at 5 = clock construct-late; want it kept (no instant is sealed)", i)
		}
	}
	moveClockTo(rc, 6, 0)
	want := []item{released(0, 0, 5, 1), released(1, 0, 5, 2), released(2, 0, 5, 3), fired(0, 5, clock.Completion, 0)}
	if got := rec.advance(rc); !reflect.DeepEqual(got, want) {
		t.Fatalf("clock 6: got %+v, want %+v", got, want)
	}
	for i, in := range []*clock.Instance{a, b, c} {
		if !in.Buffer(ev(0, 5, uint64(i+4))) {
			t.Fatalf("key %d: event at 5 with the clock at 6 kept, want construct-late", i)
		}
	}
}

// TestInstanceHasOneTTLTimerWhateverItsRef: a key has exactly one TTL timer whatever its ref (ADR-0004 §5); Cancel of the
// TTL with any ref cancels it.
func TestInstanceHasOneTTLTimerWhateverItsRef(t *testing.T) {
	rc := clock.NewRuleClock([]int{0})
	a := rc.NewInstance()
	for ref := uint64(0); ref < 5; ref++ {
		a.Schedule(int64(10+ref), clock.TTLPurge, ref)
	}
	rec := &recorder{t: t}
	moveClockTo(rc, 100, 0)
	got := rec.advance(rc)
	if want := []item{fired(0, 14, clock.TTLPurge, 4)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	a.Schedule(200, clock.TTLPurge, 1)
	if !a.Cancel(clock.TTLPurge, 99) || !a.Empty() {
		t.Fatalf("Cancel(TTLPurge, other ref) must cancel the key's one TTL timer")
	}
}

// TestRuleClockAStrictTimerAtTheClockWaitsAndASameInstantEventGoesFirst: a timer due at the clock does not fire, of any
// kind (an instant is finalized only once the clock is past it), so an event at that instant is
// kept, and on the next advance it is released before the timer (events, then inclusive, then strict at one instant).
func TestRuleClockAStrictTimerAtTheClockWaitsAndASameInstantEventGoesFirst(t *testing.T) {
	rc := clock.NewRuleClock([]int{0})
	a := rc.NewInstance()
	a.Schedule(5, clock.Discard, 1)
	a.Schedule(5, clock.TTLPurge, 0)
	rec := &recorder{t: t}
	moveClockTo(rc, 5, 0)
	if got := rec.advance(rc); len(got) != 0 {
		t.Fatalf("strict timers due 5 fired at clock 5: %+v", got)
	}
	if a.Buffer(ev(0, 5, 1)) {
		t.Fatalf("event at 5 dropped; nothing inclusive fired, nothing is sealed")
	}
	moveClockTo(rc, 6, 0)
	got := rec.advance(rc)
	want := []item{released(0, 0, 5, 1), fired(0, 5, clock.TTLPurge, 0), discarded(0, 1)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// ---- freeing a key, birth order and the extreme instants ----

// TestRuleClockFreeingAnEmptyKeyLosesNothing: a key's Completion due 5 waits at clock 5 (the key is not Empty: its
// timer is pending), so its event at 5 is kept; at clock 6 the event, then the Completion, and the key is Empty. The
// shard frees it; a fresh instance for the same key rejects an event at 5 by the clock alone (5 < 6) and keeps one at
// 6 = clock, so freeing an empty key loses nothing.
func TestRuleClockFreeingAnEmptyKeyLosesNothing(t *testing.T) {
	rc := clock.NewRuleClock([]int{0})
	a := rc.NewInstance()
	a.Schedule(5, clock.Completion, 0)
	rec := &recorder{t: t}
	moveClockTo(rc, 5, 0)
	if got := rec.advance(rc); len(got) != 0 {
		t.Fatalf("clock 5 delivered %+v; the Completion due 5 waits for the clock to pass it", got)
	}
	if a.Empty() {
		t.Fatalf("Empty with its Completion due 5 pending")
	}
	if a.Buffer(ev(0, 5, 1)) {
		t.Fatalf("event at 5 = clock construct-late, want kept")
	}
	moveClockTo(rc, 6, 0)
	if got, want := rec.advance(rc), []item{released(0, 0, 5, 1), fired(0, 5, clock.Completion, 0)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("clock 6: got %+v, want %+v", got, want)
	}
	if !a.Empty() {
		t.Fatalf("not Empty after its event and timer went (no instant is sealed, so nothing keeps the key)")
	}
	rc.Free(a)
	reborn := rc.NewInstance()
	if !reborn.Buffer(ev(0, 5, 2)) {
		t.Fatalf("fresh instance: event at 5 with the clock at 6 kept, want construct-late")
	}
	if reborn.Buffer(ev(0, 6, 3)) {
		t.Fatalf("fresh instance: event at 6 = clock construct-late, want kept")
	}
}

// TestRuleClockWalksKeysInOrderOfFirstRelease: ADR-0004: "RuleClock … walks its instances (keys in birth
// order)"; SEMANTICS §9: "an instance for key k is born when the first event routes to k"; the oracle (executor.py
// `_next_timer`: `for order, k in enumerate(self.last_act)`, with last_act first written in `_process`, i.e. when the
// key's first event is RELEASED in §2.2 order) orders keys by first release, not by NewInstance, which the shard
// calls at ARRIVAL. Key b's event (ts 10) arrives before key a's (ts 5); both keys' completions are due at 20, and
// a's fires first because a's event was released first.
func TestRuleClockWalksKeysInOrderOfFirstRelease(t *testing.T) {
	rc := clock.NewRuleClock([]int{0})
	b := rc.NewInstance() // b's event arrives first: the shard needs b's instance to Buffer it
	b.Buffer(ev(0, 10, 1))
	a := rc.NewInstance()
	a.Buffer(ev(0, 5, 2))
	name := map[*clock.Instance]string{a: "a", b: "b"}
	var got []string
	cb := clock.Callbacks{
		OnEvent: func(in *clock.Instance, e event.Event) {
			got = append(got, "event "+name[in])
			in.Schedule(20, clock.Completion, 0)
		},
		OnTimers: func(in *clock.Instance, fires []clock.Timer) { got = append(got, "complete "+name[in]) },
	}
	moveClockTo(rc, 30, 0)
	rc.Advance(cb)
	want := []string{"event a", "event b", "complete a", "complete b"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v (keys in birth order; the oracle's birth is the key's first released event)",
			got, want)
	}
}

// TestRuleClockAPurgedKeyIsBornAgainAfterLaterKeys: SEMANTICS §9: "a purge falls at its instant in the walk, before the key's later
// events, which are kept and start the key fresh"; "after a purge, a returning key starts a fresh instance";
// executor.py `_walk` deletes last_act[k] on purge, so the key's next released event re-inserts it LAST in birth
// order. The purged key keeps its buffered events, and its next release gives it a new birth after every key born
// since. Key a (born first) is purged at its TTL due 4 with an event at 8 still buffered; key b is born at 6. Both
// complete at 20, and b fires first: a was born again at 8.
func TestRuleClockAPurgedKeyIsBornAgainAfterLaterKeys(t *testing.T) {
	rc := clock.NewRuleClock([]int{0})
	a := rc.NewInstance()
	a.Buffer(ev(0, 1, 1))
	b := rc.NewInstance()
	b.Buffer(ev(0, 6, 2))
	a.Buffer(ev(0, 8, 3))
	name := map[*clock.Instance]string{a: "a", b: "b"}
	var got []string
	cb := clock.Callbacks{
		OnEvent: func(in *clock.Instance, e event.Event) {
			got = append(got, fmt.Sprintf("event %s@%d", name[in], e.Ts))
			if in == a && e.Ts == 1 {
				in.Schedule(4, clock.TTLPurge, 0) // TTL 3 from the release at 1: purged once the clock passes 4
				return
			}
			in.Schedule(20, clock.Completion, 0)
		},
		OnTimers: func(in *clock.Instance, fires []clock.Timer) {
			for _, f := range fires {
				if f.Kind == clock.TTLPurge {
					got = append(got, "purge "+name[in])
					in.CancelAll()
				} else {
					got = append(got, "complete "+name[in])
				}
			}
		},
	}
	moveClockTo(rc, 30, 0)
	rc.Advance(cb)
	want := []string{"event a@1", "purge a", "event b@6", "event a@8", "complete b", "complete a"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v (a purged key's kept events start a fresh instance, born after b)", got, want)
	}
}

// TestInstanceKeepsAnEventAtMinInt64OnAFreshClock: Buffer is construct-late only when Ts < clock, so an event at
// Ts = math.MinInt64 is kept on a fresh key while the rule clock is still at −∞.
func TestInstanceKeepsAnEventAtMinInt64OnAFreshClock(t *testing.T) {
	rc := clock.NewRuleClock([]int{0})
	a := rc.NewInstance()
	if a.Buffer(ev(0, math.MinInt64, 1)) {
		t.Errorf("event at Ts=MinInt64 judged construct-late on a fresh key at a fresh clock: no timer fired, " +
			"nothing is sealed")
	}
}

// TestRuleClockAStrictTimerDueAtMaxInt64FiresAtEndOfInput: the clock is +∞ only after EndOfInput; a strict timer fires
// only if clock > t; the executor drains to math.inf at end of input, where inf > every due. The clock represents +∞
// as math.MaxInt64, so a strict timer whose due saturated to MaxInt64 (additions saturate at MaxInt64: t_last + TTL
// or t_first + within near the top of the range) never fires on a finite clock, and fires once EndOfInput moves the
// clock to +∞, leaving its key Empty.
func TestRuleClockAStrictTimerDueAtMaxInt64FiresAtEndOfInput(t *testing.T) {
	reg := clock.NewStreamRegistry([]clock.StreamSpec{{Name: "s", Delay: 0}}, 0)
	rc := clock.NewRuleClock([]int{0})
	a := rc.NewInstance()
	a.Schedule(math.MaxInt64, clock.Discard, 1)
	for _, adv := range reg.EndOfInput(nil) {
		rc.ApplyAdvance(adv)
	}
	got := (&recorder{t: t}).advance(rc)
	if want := []item{discarded(0, 1)}; !reflect.DeepEqual(got, want) || !a.Empty() {
		t.Errorf("after EndOfInput (clock +∞): got %+v, Empty %v; want %+v and Empty (the oracle's wm = inf > due)",
			got, a.Empty(), want)
	}
}

// TestRuleClockRandomWalkScenariosExerciseEveryCallback guards the random test against generating nothing: across its seeds
// the walk delivers events, every kind of timer, discards and purges, and same-instant ties across keys.
func TestRuleClockRandomWalkScenariosExerciseEveryCallback(t *testing.T) {
	counts := map[byte]int{}
	kinds := map[clock.TimerKind]int{}
	ties := 0
	for seed := uint64(0); seed < 3000; seed++ {
		log, _, _ := runScenario(t, randomScenario(seed), []int64{40})
		var lastAt, lastKey int64
		have := false
		for _, l := range log {
			counts[l[0]]++
			var k, at, x, y int64
			switch l[0] {
			case 'E':
				if _, err := fmt.Sscanf(l, "E k%d s%d t%d q%d", &k, &x, &at, &y); err != nil {
					t.Fatalf("seed %d: unreadable log line %q: %v", seed, l, err)
				}
			case 'T':
				var kind int64
				if _, err := fmt.Sscanf(l, "T k%d d%d K%d r%d", &k, &at, &kind, &y); err != nil {
					t.Fatalf("seed %d: unreadable log line %q: %v", seed, l, err)
				}
				kinds[clock.TimerKind(kind)]++
			default:
				continue // a discard's lines carry no instant
			}
			if have && at == lastAt && k != lastKey {
				ties++
			}
			lastAt, lastKey, have = at, k, true
		}
	}
	if counts['E'] < 10000 || counts['T'] < 10000 || counts['D'] < 1000 {
		t.Fatalf("too little exercised: %v", counts)
	}
	for _, k := range []clock.TimerKind{clock.Completion, clock.CronClose, clock.DelayDue, clock.BatchClose, clock.TTLPurge} {
		if kinds[k] < 100 {
			t.Errorf("timer kind %d fired %d times across the seeds; want at least 100 (kinds %v)", k, kinds[k], kinds)
		}
	}
	if ties < 100 {
		t.Errorf("%d same-instant walk items from two different keys; want at least 100", ties)
	}
}
