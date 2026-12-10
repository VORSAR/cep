package playback_test

// Overflow in a rule's expressions, live and replayed: every 64-bit operation — ints, durations and timestamps alike —
// overflows as an expression error for that rule, as division by zero is: the event is dropped for that rule only and
// counted (RuleStats.Errored); every other rule sees it (SEMANTICS §10), and no rule acts on a wrapped number.
// TestDurationAndTimestampOverflowDropsTheEventForThatRuleOnly reaches timestamp + duration, unary - on a duration and
// duration × int from a stream's duration attribute, in a filter and in a select, with four rules on one stream, each
// overflowing on a different event; TestOverflowDropsTheEventForThatRuleOnly covers int × int.

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/playback"
)

const durationOverflowProgram = `language cep/0.1;

stream S (k string, n int, d duration, ts timestamp)
  time ts watermark bounded 1 min;

stream OL (k string, ts timestamp);
stream OM (k string, nd duration, ts timestamp);
stream OD (k string, dd duration, ts timestamp);
stream OP (k string, ts timestamp);

rule Later
  intent 'The events whose d moves ts forward.'
  from S[ts + d > ts]
  select k
  insert into OL;

rule Flip
  intent 'd negated.'
  from S
  select k, -d as nd
  insert into OM;

rule Twice
  intent 'd times n.'
  from S
  select k, d * n as dd
  insert into OD;

rule Plain
  intent 'Every accepted event.'
  from S
  select k
  insert into OP;
`

// durationOverflowEvents: a fits everywhere; b's ts + d and d * 2 overflow (d is the largest duration), and its -d fits; c's -d
// overflows (d is the smallest duration), its d * 1 fits, and its ts + d fits and is not later than ts.
var durationOverflowEvents = []struct {
	k    string
	n, d int64
}{{"a", 2, 1000}, {"b", 2, 9223372036854775807}, {"c", 1, -9223372036854775808}}

// TestDurationAndTimestampOverflowDropsTheEventForThatRuleOnly: Later drops b (errored 1), Flip drops c
// (errored 1), Twice drops b (errored 1), Plain emits all three; every result that fits is exact; live and replay
// agree byte for byte with the same counters.
func TestDurationAndTimestampOverflowDropsTheEventForThatRuleOnly(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "qa-breakit-overflow.cep", durationOverflowProgram)
	s := streamIndex(t, p, "S")
	w := &rcRec{}
	live := startLive(t, p, 1, newSteppingClock(ldT0, rtSec).now, playback.NewRecorder(w, p))
	for i, ev := range durationOverflowEvents {
		live.payload(s, fmt.Sprintf(`{"k":%q,"n":%d,"d":%d,"ts":%q}`, ev.k, ev.n, ev.d, rfc3339Millis(ldT0+int64(i)*rtSec)))
	}
	res := live.finish()
	log := w.text()

	want := map[string]overflowWant{
		"Later": {1, []string{"a"}, "OL", nil},
		"Flip":  {1, []string{"a", "b"}, "OM", []string{`"nd":-1000`, `"nd":-9223372036854775807`}},
		"Twice": {1, []string{"a", "c"}, "OD", []string{`"dd":2000`, `"dd":-9223372036854775808`}},
		"Plain": {0, []string{"a", "b", "c"}, "OP", nil},
	}
	order := []string{"Later", "Flip", "Twice", "Plain"}
	checkOverflowRun(t, p, "live", res, order, want)
	replay := replayWithOutputs(t, p, log)
	checkOverflowRun(t, p, "replay", replay, order, want)
	for _, name := range []string{"OL", "OM", "OD", "OP"} {
		o := streamIndex(t, p, name)
		if !slices.Equal(res.outs[o], replay.outs[o]) {
			t.Errorf("%s: live %v vs replay %v (MUST 10)\nrecording:\n%s", name, res.outs[o], replay.outs[o], log)
		}
	}
	assertCountersEqual(t, res, replay, len(p.Streams), len(p.Rules))
}

// intOverflowProgram: one source stream S read by three rules. Scale projects n * 10^12 (its select overflows for |n| ≥ 9223373);
// Wrapped keeps the events whose n * 10^12 is negative (its filter overflows on the same events, so it drops them
// rather than act on a wrapped number); Plain projects n and is the
// witness that an event the other two drop still reaches it.
const intOverflowProgram = `language cep/0.1;

stream S (k string, n int, ts timestamp)
  time ts watermark bounded 1 min;

stream OS (k string, q int, ts timestamp);
stream OW (k string, ts timestamp);
stream OP (k string, n int, ts timestamp);

rule Scale
  intent 'n in trillionths.'
  from S
  select k, n * 1000000000000 as q
  insert into OS;

rule Wrapped
  intent 'The events whose scaled n is negative.'
  from S[n * 1000000000000 < 0]
  select k
  insert into OW;

rule Plain
  intent 'Every accepted event.'
  from S
  select k, n
  insert into OP;
`

// intOverflowEvents: keys a and c fit; b overflows upward (9300000 * 10^12 > MaxInt64), d downward (−9300000 * 10^12 <
// MinInt64). One second apart, in order.
var intOverflowEvents = []struct {
	k string
	n int64
}{{"a", 6}, {"b", 9300000}, {"c", 7}, {"d", -9300000}}

// TestOverflowDropsTheEventForThatRuleOnly: the four events live on one shard, recorded, then replayed through
// NewDriverWithOutputs. Scale and Wrapped each drop b and d and count them (Errored 2), and no output of theirs carries b or
// d; Plain emits all four; live and replay give the same outputs byte for byte and the same counters.
func TestOverflowDropsTheEventForThatRuleOnly(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "qa-overflow.cep", intOverflowProgram)
	s := streamIndex(t, p, "S")
	w := &rcRec{}
	live := startLive(t, p, 1, newSteppingClock(ldT0, rtSec).now, playback.NewRecorder(w, p))
	for i, ev := range intOverflowEvents {
		live.payload(s, fmt.Sprintf(`{"k":%q,"n":%d,"ts":%q}`, ev.k, ev.n, rfc3339Millis(ldT0+int64(i)*rtSec)))
	}
	res := live.finish()
	log := w.text()

	want := map[string]overflowWant{
		"Scale":   {2, []string{"a", "c"}, "OS", []string{`"q":6000000000000`, `"q":7000000000000`}},
		"Wrapped": {2, nil, "OW", nil},
		"Plain":   {0, []string{"a", "b", "c", "d"}, "OP", nil},
	}
	order := []string{"Scale", "Wrapped", "Plain"}
	checkOverflowRun(t, p, "live", res, order, want)

	replay := replayWithOutputs(t, p, log)
	checkOverflowRun(t, p, "replay", replay, order, want)
	for _, name := range []string{"OS", "OW", "OP"} {
		o := streamIndex(t, p, name)
		if !slices.Equal(res.outs[o], replay.outs[o]) {
			t.Errorf("%s: live %v vs replay %v (MUST 10)\nrecording:\n%s", name, res.outs[o], replay.outs[o], log)
		}
	}
	assertCountersEqual(t, res, replay, len(p.Streams), len(p.Rules))
}

// overflowWant is one rule's expected outputs in an overflow run: its Errored count, the keys of its outputs in order,
// its output stream, and a substring each of its first outputs carries, in order.
type overflowWant struct {
	errored int64
	keys    []string // the keys of the rule's outputs, in order
	out     string
	has     []string // a substring each output carries, in order
}

// checkOverflowRun asserts one run (live or replay) of the rules in order against want: each rule's Errored count,
// the keys of its outputs, and the substrings its outputs carry, so a rule that drops an overflowing event drops
// exactly that one and no result that fits changes.
func checkOverflowRun(t *testing.T, p *plan.App, run string, r *runOutputs, order []string, want map[string]overflowWant) {
	t.Helper()
	for _, name := range order {
		wr := want[name]
		rs := comparableRuleStats(t, r.stats, ruleIndex(t, p, name))
		if rs.Errored != wr.errored {
			t.Errorf("%s: %s's Errored %d (RuleStats %+v); want %d — an overflow is an expression error for that rule, counted (owner, 2026-11-06)", run, name, rs.Errored, rs, wr.errored)
		}
		lines := r.outs[streamIndex(t, p, wr.out)]
		var keys []string
		for _, l := range lines {
			keys = append(keys, outputKey(l))
		}
		if !slices.Equal(keys, wr.keys) {
			t.Errorf("%s: %s emitted for keys %v %v; want %v — \"No rule acts on a wrong number\" (owner, 2026-11-06), and the other rules still see the event (SEMANTICS §10)", run, name, keys, lines, wr.keys)
		}
		for i, sub := range wr.has {
			if i >= len(lines) || !strings.Contains(lines[i], sub) {
				t.Errorf("%s: %s's outputs %v; want output %d to carry %s exactly (no result that fits changes)", run, name, lines, i, sub)
			}
		}
	}
}

// outputKey is the value of a rendered output's "k" attribute ("<absent>" if it has none).
func outputKey(line string) string {
	const name = `"k":"`
	i := strings.Index(line, name)
	if i < 0 {
		return "<absent>"
	}
	rest := line[i+len(name):]
	return rest[:strings.IndexByte(rest, '"')]
}
