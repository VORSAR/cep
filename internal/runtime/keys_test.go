package runtime_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/runtime"
)

// TestKeyErrorsAndZeroKeys: a null or NaN key is a per-rule key error, never offered; −0.0 and +0.0 reach one instance
// on one shard.
//
// Stream "in" (Delay 0; schema [f optional float, s string]). Rules f0..f3 keyed by f (TFloat), TTL 1 h; rule "s"
// keyed by s, TTL 1 h. Shards 3: a router that hashed the raw −0.0 and +0.0 would put them on shards 0 and 1 for each
// of the four float rules, so the one-birth check catches it. At a power-of-two shard count up to 128, FNV-1a keeps the
// two zeros on one shard and the check could not.
// Events: 1 s f = −0.0; 2 s f = null; 3 s f = NaN; 4 s f = +0.0; 5 s f = 1.5; all s = "a". Drain (5.001 s).
// The NaN event is refused by Send itself (NaN and infinities are never values), so it takes no Seq: the others are
// #1 @1 s, #2 @2 s, #3 @4 s, #4 @5 s.
// Expected: each f rule: key 0 (stored +0.0) released [s0#1 @1 s, s0#3 @4 s] with ONE birth; key 1.5
// [s0#4 @5 s]; nothing else; KeyErrors 1 (null). Rule s: key a gets all four; KeyErrors 0.
func TestKeyErrorsAndZeroKeys(t *testing.T) {
	ctx := rtCeiling(t)
	log, births := newRTLog(), newRTLog()
	var rules []runtime.Rule
	for i := 0; i < 4; i++ {
		name := fmt.Sprintf("f%d", i)
		rules = append(rules, runtime.Rule{Name: name, Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TFloat},
			TTL: 3600 * rtSec, NewBody: rtBodies(rtBody{rule: name, log: log, births: births})})
	}
	rules = append(rules, runtime.Rule{Name: "s", Inputs: []int{0}, KeyAttrs: [][]int{{1}}, KeyTypes: []event.Type{event.TString},
		TTL: 3600 * rtSec, NewBody: rtBodies(rtBody{rule: "s", log: log, births: births})})
	app := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", 0)},
		Schemas: []event.Schema{rtSchema(t, "in", rtOptionalAttr("f", event.TFloat), rtAttr("s", event.TString))},
		Rules:   rules,
	}
	r := rtStart(t, runtime.Config{Shards: 3}, app)
	fs := []event.Value{rtFloat(math.Copysign(0, -1)), {Kind: event.TFloat, Null: true}, rtFloat(math.NaN()), rtFloat(0), rtFloat(1.5)}
	for i, f := range fs {
		e := rtEv(0, rtAt(float64(i+1)), f, rtStr("a"))
		if !f.Null && math.IsNaN(f.F) {
			if err := r.Send(ctx, 0, e); err == nil || !strings.Contains(err.Error(), "NaN and infinities are never values") {
				t.Errorf("Send with a NaN key: %v; want the non-finite refusal", err)
			}
			continue
		}
		rtSend(t, ctx, r, 0, e)
	}
	rtDrain(t, ctx, r, 0)

	want := map[string][]string{"s/a": {"ev s0#1 @1000", "ev s0#2 @2000", "ev s0#3 @4000", "ev s0#4 @5000"}}
	for i := 0; i < 4; i++ {
		want[fmt.Sprintf("f%d/0", i)] = []string{"ev s0#1 @1000", "ev s0#3 @4000"}
		want[fmt.Sprintf("f%d/1.5", i)] = []string{"ev s0#4 @5000"}
	}
	got := log.snapshot()
	for k, w := range want {
		if !rtEqual(got[k], w) {
			t.Errorf("%s: %v, want %v", k, got[k], w)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("%s: %v, want nothing (a null or NaN key is never offered; −0.0 is key 0)", k, got[k])
		}
	}
	for i := 0; i < 4; i++ {
		k := fmt.Sprintf("f%d/0", i)
		if b := births.get(k); len(b) != 1 {
			t.Errorf("%s: births %v, want exactly one (one instance on one shard for −0.0 and +0.0)", k, b)
		}
	}
	st := rtStats(t, ctx, r)
	for i := 0; i < 4; i++ {
		if n := st.Rules[0][i].KeyErrors; n != 1 {
			t.Errorf("rule f%d: KeyErrors %d, want 1 (the null; the NaN never got past Send)", i, n)
		}
	}
	if n := st.Rules[0][4].KeyErrors; n != 0 {
		t.Errorf("rule s: KeyErrors %d, want 0", n)
	}
}

// TestKeylessRuleOneInstance: a key-less rule (KeyAttrs nil, KeyTypes [TString], TTL 0) runs as one
// instance under the pseudo-key "", on one shard, never purged. Shards 4. Stream "in" (Delay 0; schema [v int]).
// Events at 1, 2, 3, 4, 5 s and 10000 s (a gap no TTL would survive), v = their index. Drain (10000.001 s).
// Expected: key "" released all six, s0#1..#6, in order; one birth; Purged 0; no other key.
func TestKeylessRuleOneInstance(t *testing.T) {
	ctx := rtCeiling(t)
	log, births := newRTLog(), newRTLog()
	app := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", 0)},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("v", event.TInt))},
		Rules: []runtime.Rule{{Name: "K", Inputs: []int{0}, KeyTypes: []event.Type{event.TString},
			NewBody: rtBodies(rtBody{rule: "K", log: log, births: births})}},
	}
	r := rtStart(t, runtime.Config{Shards: 4}, app)
	tss := []float64{1, 2, 3, 4, 5, 10000}
	var want []string
	for i, s := range tss {
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(s), rtInt(int64(i))))
		want = append(want, fmt.Sprintf("ev s0#%d @%d", i+1, int64(s*1000)))
	}
	rtDrain(t, ctx, r, 0)
	got := log.snapshot()
	if !rtEqual(got["K/"], want) || len(got) != 1 {
		t.Errorf("released %v, want only K/ = %v", got, want)
	}
	if b := births.get("K/"); len(b) != 1 {
		t.Errorf("births %v, want one", b)
	}
	if n := rtStats(t, ctx, r).Rules[0][0].Purged; n != 0 {
		t.Errorf("Purged %d, want 0 (a key-less rule is never purged)", n)
	}
}

// TestPanicResetsTheKey: a body that panics on one key is counted, that key is reset, and other keys and rules are
// unaffected IN THE SAME WALK.
//
// Stream "in" (Delay 10 s, so nothing releases before the drain; schema [k string]). Rules p and q keyed by k, TTL 1 h;
// p's body records, then panics when the key is "boom"; q records. Events: ok1 @1 s, boom @2 s, ok2 @3 s, boom @4 s,
// ok3 @5 s. Drain (5.001 s) walks once per rule: p releases ok1, boom@2 (panic: boom reset), ok2, boom@4 (a fresh
// state: a second birth; panic again), ok3 — all in that one walk.
// Expected: p/ok1 [s0#1], p/ok2 [s0#3], p/ok3 [s0#5], p/boom [s0#2, s0#4] with two births; q gets every event
// under its key; Stats: p Panics 2, Purged 0; q Panics 0.
func TestPanicResetsTheKey(t *testing.T) {
	ctx := rtCeiling(t)
	log, births := newRTLog(), newRTLog()
	panicky := rtBody{rule: "p", log: log, births: births, onEvent: func(b *rtBody, in *partition.Instance, e event.Event) {
		if in.Key.First.Str == "boom" {
			panic("a body's panic on key boom") //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		}
	}}
	app := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", 10*rtSec)},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString))},
		Rules: []runtime.Rule{
			{Name: "p", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec, NewBody: rtBodies(panicky)},
			{Name: "q", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec,
				NewBody: rtBodies(rtBody{rule: "q", log: log})},
		},
	}
	r := rtStart(t, runtime.Config{Shards: 4}, app)
	keys := []string{"ok1", "boom", "ok2", "boom", "ok3"}
	for i, k := range keys {
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(float64(i+1)), rtStr(k)))
	}
	rtDrain(t, ctx, r, 0)
	ev := func(i int) string { return fmt.Sprintf("ev s0#%d @%d", i, int64(i)*rtSec) }
	want := map[string][]string{
		"p/ok1": {ev(1)}, "p/ok2": {ev(3)}, "p/ok3": {ev(5)}, "p/boom": {ev(2), ev(4)},
		"q/ok1": {ev(1)}, "q/ok2": {ev(3)}, "q/ok3": {ev(5)}, "q/boom": {ev(2), ev(4)},
	}
	got := log.snapshot()
	for k, w := range want {
		if !rtEqual(got[k], w) {
			t.Errorf("%s: %v, want %v", k, got[k], w)
		}
	}
	if b := births.get("p/boom"); len(b) != 2 {
		t.Errorf("p/boom births %v, want 2 (reset after its first panic, reborn at boom@4 s)", b)
	}
	st := rtStats(t, ctx, r)
	if p := st.Rules[0][0]; p.Panics != 2 || p.Purged != 0 {
		t.Errorf("rule p: %+v, want Panics 2, Purged 0", p)
	}
	if q := st.Rules[0][1]; q.Panics != 0 {
		t.Errorf("rule q: Panics %d, want 0", q.Panics)
	}
}

// Every key type, across 1 and 5 shards: each key value is born once (one instance on one shard), and -0.0 and +0.0
// are one key; the per-key release records are equal across shard counts. Then, per scalar key type on 1 and 4 shards
// (a subtest each): stream "in" (Delay 0; [key T]); rule R keyed by key (KeyType T), TTL 1 h; six events at 1..6 s with
// keys k[i mod 3]; Drain releases all. Expected (Seq = i + 1, ts = i + 1 s): k0 gets #1, #4; k1 #2, #5; k2 #3, #6 —
// except float, whose k0 = −0.0 and k1 = +0.0 are one key f0 (stored +0.0) with #1, #2, #4, #5. Every key has one
// birth.
func TestEachKeyValueIsBornOnceOnOneShard(t *testing.T) {
	types := []event.Type{event.TString, event.TInt, event.TFloat, event.TBool, event.TTimestamp, event.TDuration}
	vals := func(ty event.Type, i int) event.Value {
		switch ty {
		case event.TString:
			return rtStr(fmt.Sprint("s", i%4))
		case event.TInt:
			return rtInt(int64(i%4) - 2)
		case event.TFloat:
			fs := []float64{0, -1.5, 2.25, 0}
			v := rtFloat(fs[i%4])
			if i%8 == 3 {
				v.F = -v.F // -0.0
			}
			return v
		case event.TBool:
			return event.Value{Kind: event.TBool, B: i%2 == 0}
		case event.TTimestamp:
			return event.Value{Kind: event.TTimestamp, T: rtT0 + int64(i%4)}
		}
		return event.Value{Kind: event.TDuration, D: int64(i % 4)}
	}
	run := func(shards int) (map[string][]string, map[string][]string) {
		ctx := rtCeiling(t)
		log, births := newRTLog(), newRTLog()
		var attrs []event.Attr
		var rules []runtime.Rule
		for i, ty := range types {
			attrs = append(attrs, rtAttr(fmt.Sprint("a", i), ty))
			rules = append(rules, runtime.Rule{Name: fmt.Sprint("R", i), Inputs: []int{0}, KeyAttrs: [][]int{{i}}, KeyTypes: []event.Type{ty}, TTL: 3600 * rtSec,
				NewBody: rtBodies(rtBody{rule: fmt.Sprint("R", i), log: log, births: births})})
		}
		rules = append(rules, runtime.Rule{Name: "L", Inputs: []int{0}, KeyTypes: []event.Type{event.TString}, NewBody: rtBodies(rtBody{rule: "L", log: log, births: births})})
		r := rtStart(t, runtime.Config{Shards: shards, Mailbox: 1, Intake: 1}, runtime.App{
			Streams: []clock.StreamSpec{rtSrc("in", 0)}, Schemas: []event.Schema{rtSchema(t, "in", attrs...)}, Rules: rules,
		})
		for i := 0; i < 40; i++ {
			var vs []event.Value
			for _, ty := range types {
				vs = append(vs, vals(ty, i))
			}
			rtSend(t, ctx, r, 0, rtEv(0, rtAt(float64(i)), vs...))
		}
		rtDrain(t, ctx, r, 0)
		b := births.snapshot()
		for k, v := range b {
			if len(v) != 1 {
				t.Errorf("shards %d: %s born %d times: %v", shards, k, len(v), v)
			}
		}
		return log.snapshot(), b
	}
	l1, b1 := run(1)
	l5, b5 := run(5)
	if len(b1) != len(b5) || len(b1) != 4+4+3+2+4+4+1 {
		t.Errorf("keys: 1 shard %d, 5 shards %d, want %d", len(b1), len(b5), 4+4+3+2+4+4+1)
	}
	for k, v := range l1 {
		if !rtEqual(v, l5[k]) {
			t.Errorf("%s: 1 shard %v, 5 shards %v", k, v, l5[k])
		}
	}
	ev := func(i int) string { return fmt.Sprintf("ev s0#%d @%d", i, int64(i)*rtSec) }
	for _, c := range []struct {
		ty   event.Type
		keys [3]event.Value
		want map[string][]string
	}{
		{event.TInt, [3]event.Value{rtInt(-7), rtInt(0), rtInt(1 << 40)},
			map[string][]string{"i-7": {ev(1), ev(4)}, "i0": {ev(2), ev(5)}, "i1099511627776": {ev(3), ev(6)}}},
		{event.TFloat, [3]event.Value{rtFloat(math.Copysign(0, -1)), rtFloat(0), rtFloat(2.5)},
			map[string][]string{"f0": {ev(1), ev(2), ev(4), ev(5)}, "f2.5": {ev(3), ev(6)}}},
		{event.TBool, [3]event.Value{{Kind: event.TBool, B: true}, {Kind: event.TBool, B: false}, {Kind: event.TBool, B: true}},
			map[string][]string{"btrue": {ev(1), ev(3), ev(4), ev(6)}, "bfalse": {ev(2), ev(5)}}},
		{event.TTimestamp, [3]event.Value{{Kind: event.TTimestamp, T: rtT0}, {Kind: event.TTimestamp, T: 0}, {Kind: event.TTimestamp, T: -1}},
			map[string][]string{fmt.Sprintf("t%d", rtT0): {ev(1), ev(4)}, "t0": {ev(2), ev(5)}, "t-1": {ev(3), ev(6)}}},
		{event.TDuration, [3]event.Value{{Kind: event.TDuration, D: 1}, {Kind: event.TDuration, D: 60000}, {Kind: event.TDuration, D: 0}},
			map[string][]string{"d1": {ev(1), ev(4)}, "d60000": {ev(2), ev(5)}, "d0": {ev(3), ev(6)}}},
	} {
		for _, shards := range []int{1, 4} {
			t.Run(fmt.Sprintf("%v/shards=%d", c.ty, shards), func(t *testing.T) {
				ctx := rtCeiling(t)
				log, births := newRTLog(), newRTLog()
				body := rtBodies(rtBody{rule: "R", onEvent: func(b *rtBody, in *partition.Instance, e event.Event) {
					log.add(scalarKeyText(in.Key.First), fmt.Sprintf("ev s%d#%d @%d", e.StreamID, e.Seq, e.Ts-rtT0))
				}})
				newBody := func(emit runtime.Emit) partition.Body {
					b := body(emit).(*rtBody)
					b.births = births
					return b
				}
				app := runtime.App{
					Streams: []clock.StreamSpec{rtSrc("in", 0)},
					Schemas: []event.Schema{rtSchema(t, "in", rtAttr("key", c.ty))},
					Rules:   []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{c.ty}, TTL: 3600 * rtSec, NewBody: newBody}},
				}
				r := rtStart(t, runtime.Config{Shards: shards}, app)
				for i := 0; i < 6; i++ {
					rtSend(t, ctx, r, 0, rtEv(0, rtAt(float64(i+1)), c.keys[i%3]))
				}
				rtDrain(t, ctx, r, 0)
				got := log.snapshot()
				if len(got) != len(c.want) {
					t.Errorf("keys %v, want %v", got, c.want)
				}
				for k, w := range c.want {
					if !rtEqual(got[k], w) {
						t.Errorf("%s: %v, want %v", k, got[k], w)
					}
				}
				for k, b := range births.snapshot() {
					if len(b) != 1 {
						t.Errorf("%s: births %v, want one", k, b)
					}
				}
			})
		}
	}
}

// scalarKeyText renders a key of any scalar type.
func scalarKeyText(v event.Value) string {
	switch v.Kind {
	case event.TInt:
		return fmt.Sprintf("i%d", v.I)
	case event.TFloat:
		if v.F == 0 && math.Signbit(v.F) {
			return "f-0"
		}
		return fmt.Sprintf("f%g", v.F)
	case event.TBool:
		return fmt.Sprintf("b%v", v.B)
	case event.TTimestamp:
		return fmt.Sprintf("t%d", v.T)
	case event.TDuration:
		return fmt.Sprintf("d%d", v.D)
	}
	return "s" + v.Str
}
