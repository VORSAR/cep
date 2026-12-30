package partition_test

// Rule's callbacks do not depend on how often it walks or how the messages are batched: per message, per chunk or
// once, a key, its events, its fires and its purges are the same (ordinals aside). Edge cases of partition.Rule: -0.0
// keys, allocation on a resident key and an offer after the end of input.

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
)

// pendingTimers is a body's per-key state: the timers it scheduled and has not seen fire.
type pendingTimers struct{ timers []clock.Timer }

func (s *pendingTimers) Walk(fn func(component, key string, state any)) { fn("op", "", len(s.timers)) }
func (s *pendingTimers) Timers(dst []clock.Timer) []clock.Timer         { return append(dst, s.timers...) }

// textLogBody logs every callback as text; keyText renders the instance's Key (sign of zero included).
type textLogBody struct {
	log      []string
	complete int64 // > 0: schedule Completion at e.Ts+complete-1 (so 0 is "at the event's own instant")
	discard  int64 // > 0: schedule Discard at e.Ts+discard
	chain    bool  // on a fired Completion with an odd ref, schedule CronClose at the same instant
}

func keyText(v event.Value) string {
	if v.Kind == event.TFloat {
		return fmt.Sprintf("f%v/neg=%v", v.F, math.Signbit(v.F))
	}
	return v.Str
}

func (b *textLogBody) sched(in *partition.Instance, due int64, k clock.TimerKind, ref uint64) {
	in.Clock.Schedule(due, k, ref)
	st := in.Op.(*pendingTimers)
	st.timers = slices.DeleteFunc(st.timers, func(x clock.Timer) bool { return x.Kind == k && x.Ref == ref })
	st.timers = append(st.timers, clock.Timer{Due: due, Kind: k, Ref: ref})
}

func (b *textLogBody) NewState(in *partition.Instance) partition.OpState {
	b.log = append(b.log, "new "+keyText(in.Key.First))
	return &pendingTimers{}
}

func (b *textLogBody) OnEvent(in *partition.Instance, e event.Event) {
	b.log = append(b.log, fmt.Sprintf("event %s s%d #%d @%d", keyText(in.Key.First), e.StreamID, e.Seq, e.Ts))
	ref := uint64(e.StreamID)<<32 | e.Seq
	if b.complete > 0 {
		b.sched(in, e.Ts+b.complete-1, clock.Completion, ref)
	}
	if b.discard > 0 {
		b.sched(in, e.Ts+b.discard, clock.Discard, ref)
	}
}

func (b *textLogBody) OnTimers(in *partition.Instance, fires []clock.Timer, _ any) {
	b.log = append(b.log, fmt.Sprintf("timers %s %v", keyText(in.Key.First), fires))
	st := in.Op.(*pendingTimers)
	st.timers = slices.DeleteFunc(st.timers, func(x clock.Timer) bool { return slices.Contains(fires, x) })
	if b.chain {
		for _, f := range fires {
			if f.Kind == clock.Completion && f.Ref%2 == 1 {
				b.sched(in, f.Due, clock.CronClose, f.Ref)
			}
		}
	}
}

func (b *textLogBody) OnDiscard(in *partition.Instance, refs []uint64) {
	b.log = append(b.log, fmt.Sprintf("discard %s %v", keyText(in.Key.First), refs))
	st := in.Op.(*pendingTimers)
	st.timers = slices.DeleteFunc(st.timers, func(x clock.Timer) bool {
		return x.Kind == clock.Discard && slices.Contains(refs, x.Ref)
	})
}

func (b *textLogBody) OnPurge(in *partition.Instance) {
	b.log = append(b.log, fmt.Sprintf("purge %s last=%d", keyText(in.Key.First), in.LastActivity))
}

// logMessage is one message of the step contract: advances, then an optional event under a key.
type logMessage struct {
	adv   []clock.WMAdvance
	key   event.Value
	e     event.Event
	event bool
}

// runLog drives one rule through msgs, walking after every message whose index is in walkAfter (and always at the
// end, after +inf on every input). It returns the body's log, the stats and every Offer's construct-late result.
func runLog(t *testing.T, kt event.Type, ttl int64, mk func() *textLogBody, inputs []int, msgs []logMessage, walkAfter func(i int) bool) ([]string, partition.Stats, []bool) {
	t.Helper()
	b := mk()
	r, err := partition.NewRule(partition.Config{Inputs: inputs, KeyTypes: []event.Type{kt}, TTL: ttl, Body: b})
	if err != nil {
		t.Fatal(err)
	}
	var late []bool
	walk := func() {
		r.Advance(nil)
		if err := r.CheckTimers(); err != nil {
			t.Fatalf("CheckTimers: %v", err)
		}
	}
	for i, m := range msgs {
		for _, a := range m.adv {
			r.Apply(a)
		}
		if m.event {
			late = append(late, r.Offer(partition.Single(m.key), m.e, m.e.Ts))
		}
		if walkAfter(i) {
			walk()
		}
	}
	for _, sid := range inputs {
		r.Apply(clock.WMAdvance{StreamID: sid, Contribution: math.MaxInt64, Moved: true})
	}
	walk()
	if r.Len() != 0 && ttl > 0 {
		t.Errorf("after +inf %d instances are resident; every key purges at the end of input", r.Len())
	}
	return b.log, r.Stats(), late
}

func floatKey(f float64) event.Value { return event.Value{Kind: event.TFloat, F: f} }
func advanceTo(sid int, c int64) clock.WMAdvance {
	return clock.WMAdvance{StreamID: sid, Contribution: c, Moved: true}
}

// TestRuleNegZeroKeyIsIndependentOfWalkFrequency: -0.0 and +0.0 are one key, stored as +0.0 whichever zero arrives first,
// so the Key a body (and a trace's "key") sees is the same whether or not a walk ran between the purge's due passing
// and the next event's offer. Walking per message or per chunk MUST give the same callbacks (only Ordinals may
// differ).
//
// Timeline (TTL 10, one input): -0.0 at 0; the clock to 1 releases it (TTL due 10); an advance alone to 15 passes
// the due; then +0.0 at 20; the clock to 21 releases it.
//   - walking per message: the walk at 15 purges and frees the key; +0.0 makes a new instance, Key +0.0;
//   - walking only after the advances to 1 and 21: +0.0 is offered to the still-resident instance (Key +0.0), the
//     walk purges it (it holds the buffered event, so it stays) and it is born again, its Key still +0.0.
func TestRuleNegZeroKeyIsIndependentOfWalkFrequency(t *testing.T) {
	negZero := math.Copysign(0, -1)
	msgs := []logMessage{
		{key: floatKey(negZero), e: event.Event{StreamID: 0, Ts: 0, Seq: 1}, event: true},
		{adv: []clock.WMAdvance{advanceTo(0, 1)}},
		{adv: []clock.WMAdvance{advanceTo(0, 15)}},
		{key: floatKey(0), e: event.Event{StreamID: 0, Ts: 20, Seq: 2}, event: true},
		{adv: []clock.WMAdvance{advanceTo(0, 21)}},
	}
	mk := func() *textLogBody { return &textLogBody{} }
	perMsg, _, _ := runLog(t, event.TFloat, 10, mk, []int{0}, msgs, func(int) bool { return true })
	chunked, _, _ := runLog(t, event.TFloat, 10, mk, []int{0}, msgs, func(i int) bool { return i == 1 || i == 4 })
	if !slices.Equal(perMsg, chunked) {
		t.Errorf("the callbacks depend on walk frequency (walking per message or per chunk must give the same callbacks):\n per message: %q\n per chunk:   %q", perMsg, chunked)
	}
}

// TestRuleCallbacksAreIndependentOfWalkFrequency: randomized logs of string keys over two inputs, ties at one
// instant, construct-late events, timers due at event instants (Completion at e.Ts), chained timers at the instant
// being walked, discards and TTL purges inside large jumps, then +inf: walking after every message, after random
// chunks, or only at the end gives the same callbacks, the same stats and the same construct-late verdicts.
func TestRuleCallbacksAreIndependentOfWalkFrequency(t *testing.T) {
	for seed := uint64(1); seed <= 300; seed++ {
		rng := rand.New(rand.NewPCG(seed, 99))
		contrib := []int64{0, 0}
		var seq [2]uint64
		var msgs []logMessage
		for range 40 {
			var m logMessage
			for sid := range 2 {
				if rng.IntN(3) == 0 {
					step := int64(rng.IntN(3))
					if rng.IntN(8) == 0 {
						step = int64(5 + rng.IntN(30)) // a jump across TTLs and discards
					}
					contrib[sid] += step
					m.adv = append(m.adv, advanceTo(sid, contrib[sid]))
				}
			}
			if rng.IntN(4) != 0 {
				sid := rng.IntN(2)
				seq[sid]++
				lo := min(contrib[0], contrib[1])
				ts := lo - 1 + int64(rng.IntN(4)) // some construct-late, many at the clock itself
				m.event, m.key = true, str(string(rune('a'+rng.IntN(4))))
				m.e = event.Event{StreamID: sid, Ts: ts, Seq: seq[sid]}
			}
			msgs = append(msgs, m)
		}
		mk := func() *textLogBody {
			return &textLogBody{complete: int64(1 + seed%3), discard: int64(2 + seed%4), chain: true}
		}
		ttl := int64(3 + seed%5)
		baseLog, baseStats, baseLate := runLog(t, event.TString, ttl, mk, []int{0, 1}, msgs, func(int) bool { return true })
		chunk := rand.New(rand.NewPCG(seed, 7))
		for _, w := range []struct {
			name      string
			walkAfter func(int) bool
		}{
			{"chunks", func(int) bool { return chunk.IntN(3) == 0 }},
			{"end", func(int) bool { return false }},
		} {
			name, walkAfter := w.name, w.walkAfter
			log, stats, late := runLog(t, event.TString, ttl, mk, []int{0, 1}, msgs, walkAfter)
			if !slices.Equal(baseLog, log) || baseStats != stats || !slices.Equal(baseLate, late) {
				t.Fatalf("seed %d, walking %s: differs from walking per message\n per message: %q %+v\n %s: %q %+v", seed, name, baseLog, baseStats, name, log, stats)
			}
		}
	}
}

// allocFreeBody is a body that allocates nothing.
type allocFreeBody struct{ st pendingTimers }

func (q *allocFreeBody) NewState(*partition.Instance) partition.OpState   { return &q.st }
func (q *allocFreeBody) OnEvent(*partition.Instance, event.Event)         {}
func (q *allocFreeBody) OnTimers(*partition.Instance, []clock.Timer, any) {}
func (q *allocFreeBody) OnDiscard(*partition.Instance, []uint64)          {}
func (q *allocFreeBody) OnPurge(*partition.Instance)                      {}

// TestRuleResidentKeyOfferAndAdvanceAllocateNothing: Apply, Offer and Advance on a resident, born key allocate
// nothing (ADR-0010 §1), the TTL re-arm included (a replacing Schedule must not allocate), for a string key on one
// input and a -0.0 float key on two inputs; the key stays resident (nothing purged) and its timers consistent. Each
// step moves the clock, buffers one event and releases the previous one.
// Not parallel: testing.AllocsPerRun counts the whole process's allocations.
func TestRuleResidentKeyOfferAndAdvanceAllocateNothing(t *testing.T) {
	cases := []struct {
		name   string
		key    event.Value
		inputs []int
		ttl    int64
		move   int64 // the clock's move per step
		warm   int   // the warm-up steps: birth, the instance's map entries, the heaps' capacity
		vals   []event.Value
		body   partition.Body
	}{
		{"a string key on one input", str("a"), []int{0}, 5 * minute, second, 16, nil, &quiet{}},
		{"a -0.0 float key on two inputs", floatKey(math.Copysign(0, -1)), []int{0, 1}, 1000, 1, 64, []event.Value{str("x")}, &allocFreeBody{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := partition.NewRule(partition.Config{Inputs: c.inputs, KeyTypes: []event.Type{c.key.Kind}, TTL: c.ttl, Body: c.body})
			if err != nil {
				t.Fatalf("NewRule: %v", err)
			}
			var ts int64
			var seq uint64
			step := func() {
				ts += c.move
				seq++
				for _, in := range c.inputs {
					r.Apply(clock.WMAdvance{StreamID: in, Contribution: ts, Moved: true})
				}
				r.Offer(partition.Single(c.key), event.Event{StreamID: 0, Ts: ts, Seq: seq, Values: c.vals}, ts)
				r.Advance(nil)
			}
			for range c.warm {
				step()
			}
			if got := testing.AllocsPerRun(1000, step); got != 0 {
				t.Errorf("Offer + Advance on a resident key: %v allocations per step, want 0", got)
			}
			if err := r.CheckTimers(); err != nil {
				t.Errorf("CheckTimers: %v", err)
			}
			if r.Stats().Purged != 0 || r.Len() != 1 {
				t.Errorf("Purged %d, Len %d; want 0, 1", r.Stats().Purged, r.Len())
			}
		})
	}
}

// TestRuleOfferAfterEndOfInputIsConstructLate: after +inf every key purged and was freed; an event offered then is
// construct-late, counted, and leaves no instance.
func TestRuleOfferAfterEndOfInputIsConstructLate(t *testing.T) {
	r, err := partition.NewRule(partition.Config{Inputs: []int{0}, KeyTypes: []event.Type{event.TString}, TTL: 5, Body: &textLogBody{}})
	if err != nil {
		t.Fatal(err)
	}
	r.Offer(partition.Single(str("a")), event.Event{Ts: 1, Seq: 1}, 1)
	r.Apply(advanceTo(0, math.MaxInt64))
	r.Advance(nil)
	if r.Len() != 0 || r.Stats().Purged != 1 {
		t.Fatalf("after +inf: Len %d, Purged %d; want 0 and 1", r.Len(), r.Stats().Purged)
	}
	if !r.Offer(partition.Single(str("a")), event.Event{Ts: 100, Seq: 2}, 100) || r.Len() != 0 || r.Stats().ConstructLate != 1 {
		t.Errorf("an offer after +inf: want construct-late, no instance; Len %d, stats %+v", r.Len(), r.Stats())
	}
	r.Advance(nil)
}

// Batch invariance (ADR-0010 §2): one fixed sequence of messages (two inputs, 40 keys, events ahead of and behind the
// clock, a Completion at e.Ts + 30 s per released event, TTL 2 min so keys purge and return) gives the same body
// callbacks walked after every message, every 7 messages, and once at the end. The ordinal is left out of the
// comparison: a key freed between walks returns on a new ordinal, one never freed keeps its own; what the body sees —
// keys, events, fires, purges — is compared.
func TestRuleCallbacksAreTheSameWhateverTheBatching(t *testing.T) {
	t.Parallel()
	type msg struct {
		c0, c1 int64
		has    bool
		key    string
		e      event.Event
	}
	rng := rand.New(rand.NewPCG(7, 11))
	var msgs []msg
	var base int64
	seq := [2]uint64{}
	for range 400 {
		base += rng.Int64N(15_000)
		m := msg{c0: base, c1: base - rng.Int64N(20_000)}
		if rng.IntN(5) != 0 {
			sid := rng.IntN(2)
			seq[sid]++
			m.has, m.key = true, "k"+strconv.Itoa(rng.IntN(40))
			m.e = ev(sid, base+rng.Int64N(90_000)-25_000, seq[sid])
		}
		msgs = append(msgs, m)
	}
	run := func(every int) ([]rec, partition.Stats) {
		b := &body{t: t, schedule: func(in *partition.Instance, e event.Event) []clock.Timer {
			return []clock.Timer{{Due: e.Ts + 30*second, Kind: clock.Completion, Ref: uint64(e.StreamID)<<32 | e.Seq}}
		}}
		w := newWorld(t, 2*minute, b, 0, 1)
		for i, m := range msgs {
			w.r.Apply(clock.WMAdvance{StreamID: 0, Contribution: m.c0, Moved: true})
			w.r.Apply(clock.WMAdvance{StreamID: 1, Contribution: m.c1, Moved: true})
			if m.has {
				w.r.Offer(partition.Single(str(m.key)), m.e, m.e.Ts)
			}
			if every > 0 && (i+1)%every == 0 {
				w.advance()
			}
		}
		w.advance()
		w.advanceTo(posInf)
		for i := range b.log {
			b.log[i].Ord = 0
		}
		return b.log, w.r.Stats()
	}
	perMsg, s1 := run(1)
	for _, cb := range []string{"event", "timers", "purge"} {
		n := 0
		for _, r := range perMsg {
			if r.Cb == cb {
				n++
			}
		}
		if n == 0 {
			t.Fatalf("the sequence has no %q callback: the test proves nothing", cb)
		}
	}
	if s1.ConstructLate == 0 {
		t.Fatal("the sequence has no construct-late event: the test proves nothing")
	}
	for _, every := range []int{7, 0} {
		got, s := run(every)
		if s != s1 {
			t.Errorf("walk every %d: Stats %+v, want %+v (walked per message)", every, s, s1)
		}
		if !slices.EqualFunc(got, perMsg, recEqual) {
			i := 0
			for i < len(got) && i < len(perMsg) && recEqual(got[i], perMsg[i]) {
				i++
			}
			t.Errorf("walk every %d: callbacks differ from walked-per-message at %d of %d/%d", every, i, len(got), len(perMsg))
		}
	}
}
