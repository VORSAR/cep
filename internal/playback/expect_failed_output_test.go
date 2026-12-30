package playback_test

// An output that could not be made fails an expect block, whether or not the outputs that were made match the then-list
// (firstDivergence, verdict.go), and an event with a failed condition is called dropped only for a plain rule. The rule
// is a body that does what each event's v tells it to, so that each count is known.

import (
	"fmt"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/plan"
)

// What scriptedBody does with an event, by the event's v.
const (
	scriptEmits int64 = iota + 1
	scriptFailsOutput
	scriptFailsCondition
	scriptSuppresses
	scriptPanics
)

// scriptedBody does with each event what its v says, and counts it as a rule's body counts it.
type scriptedBody struct {
	partition.TimerFree
	emit  func(event.Event)
	stats plan.Stats
}

func (b *scriptedBody) Stats() plan.Stats { return b.stats }

func (*scriptedBody) NewState(*partition.Instance) partition.OpState { return &eqState{} }

func (b *scriptedBody) OnEvent(in *partition.Instance, e event.Event) {
	switch e.Values[xpOV].I {
	case scriptEmits:
		b.emit(event.Event{StreamID: xpO, Ts: e.Ts, Values: e.Values})
	case scriptFailsOutput:
		b.stats.FailedOutputs++
	case scriptFailsCondition:
		b.stats.Errored++
	case scriptSuppresses:
		b.stats.Suppressed++
	case scriptPanics:
		xpBoom{}.OnEvent(in, e)
	}
}

// scriptedPlan is xpPlan with scriptedBody in place of rule R: a pattern's place in the engine, which matches released
// events, or a plain rule's, which sees each event on its arrival.
func scriptedPlan(t testing.TB, plain bool, blocks ...plan.Expect) *plan.App {
	t.Helper()
	p := xpPlan(t, blocks...)
	p.Rules[xpR] = plan.Rule{Name: "R", Target: xpO, Inputs: []int{xpS}, KeyTypes: []event.Type{event.TString}, OnArrival: plain,
		NewBody: func(emit func(event.Event)) partition.Body { return &scriptedBody{emit: emit} }}
	return p
}

// scriptedList gives one event for each step, one second apart, with the keys a, b, c and so on.
func scriptedList(steps ...int64) []plan.GivenList {
	l := plan.GivenList{Stream: xpS}
	for i, step := range steps {
		l.Events = append(l.Events, xpEv(string(rune('a'+i)), step, xpAt(time.Duration(i)*time.Second)))
	}
	return []plan.GivenList{l}
}

// TestExpectFailedOutput: a block fails when an output of its rule could not be made, and says how many: on its own when
// the outputs match, beside the text of a mismatch or a panic otherwise. A suppressed output and a failed condition
// alone fail nothing.
func TestExpectFailedOutput(t *testing.T) {
	t.Parallel()
	const expectLine, expectCol, thenLine, thenCol, firstRecordCol = 10, 3, 11, 10, 20 // xpBlock's positions, block 1
	a, b := xpK(1, 1, "a"), xpK(1, 1, "b")
	cases := []struct {
		name      string
		plain     bool
		steps     []int64
		then      []plan.ThenRecord
		text      string
		line, col int
	}{
		{"the outputs match and one failed", false, []int64{scriptEmits, scriptFailsOutput}, []plan.ThenRecord{a},
			"1 output could not be made", expectLine, expectCol},
		{"an empty then-list, no output and one failed", false, []int64{scriptFailsOutput}, nil,
			"1 output could not be made", expectLine, expectCol},
		{"two failed", false, []int64{scriptFailsOutput, scriptEmits, scriptFailsOutput}, []plan.ThenRecord{b},
			"2 outputs could not be made", expectLine, expectCol},
		{"one failed, and a condition failed on another event", false, []int64{scriptFailsOutput, scriptFailsCondition}, nil,
			"1 output could not be made (on 1 event a condition could not be evaluated)", expectLine, expectCol},
		{"beside a missing output", false, []int64{scriptFailsOutput}, []plan.ThenRecord{a},
			`then-record 1 has no output: expected {k: "a"}; the rule emitted 0 (1 output could not be made)`,
			thenLine, firstRecordCol},
		{"beside an unexpected output", false, []int64{scriptEmits, scriptFailsOutput, scriptFailsOutput}, nil,
			`output 1 was not expected: {k: "a", v: 1, f: 0.5, ts: "2026-01-01T10:00:00.000Z"}; the then-list is empty` +
				" (2 outputs could not be made)", thenLine, thenCol},
		{"beside another order", false, []int64{scriptEmits, scriptEmits, scriptFailsOutput},
			[]plan.ThenRecord{b, xpK(1, 2, "a")},
			"the outputs are in another order: then-record 1 matches output 2 (1 output could not be made)",
			thenLine, firstRecordCol},
		{"beside a panic", false, []int64{scriptFailsOutput, scriptPanics}, nil,
			"the rule panicked 1 time(s) (1 output could not be made)", expectLine, expectCol},
		{"a suppressed output alone", false, []int64{scriptEmits, scriptSuppresses}, []plan.ThenRecord{a}, "", 0, 0},
		{"a failed condition alone", false, []int64{scriptEmits, scriptFailsCondition}, []plan.ThenRecord{a}, "", 0, 0},
		{"a pattern's failed condition beside a missing output", false, []int64{scriptFailsCondition}, []plan.ThenRecord{a},
			`then-record 1 has no output: expected {k: "a"}; the rule emitted 0 (on 1 event a condition could not be evaluated)`,
			thenLine, firstRecordCol},
		{"a pattern's two failed conditions beside a missing output", false,
			[]int64{scriptFailsCondition, scriptFailsCondition}, []plan.ThenRecord{a},
			`then-record 1 has no output: expected {k: "a"}; the rule emitted 0 (on 2 events a condition could not be evaluated)`,
			thenLine, firstRecordCol},
		{"a plain rule's expression error beside a missing output", true, []int64{scriptFailsCondition}, []plan.ThenRecord{a},
			`then-record 1 has no output: expected {k: "a"}; the rule emitted 0 (1 dropped by an expression error)`,
			thenLine, firstRecordCol},
		{"a panic and nothing failed", false, []int64{scriptPanics}, nil, "the rule panicked 1 time(s)", expectLine, expectCol},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := xpRun(t, scriptedPlan(t, c.plain, xpBlock(xpR, 1, nil, scriptedList(c.steps...), c.then...)))[0]
			if r.Divergence != c.text || r.Line != c.line || r.Col != c.col {
				t.Errorf("got  %q at %d:%d\nwant %q at %d:%d", r.Divergence, r.Line, r.Col, c.text, c.line, c.col)
			}
		})
	}
}

// lostRatioSrc is a plain rule that divides by v in its select. An event with v = 0 passes the filter, so an alert was
// due, and the division loses it.
const lostRatioSrc = `language cep/0.1;

stream S (k string, v int, ts timestamp)
  time ts watermark bounded 1 min;
stream O (k string, n int, ts timestamp);

rule Ratio
  intent 'Ten divided by v, of every event.'
  from S%s
  expect given S [ {k: 'a', v: 0, ts: timestamp '2026-01-01T10:00:00Z'} ]
         then O [ ]
  expect given S [ {k: 'a', v: 0, ts: timestamp '2026-01-01T10:00:00Z'}, {k: 'b', v: 5, ts: timestamp '2026-01-01T10:00:01Z'} ]
         then O [ {k: 'b', n: 2} ]
  expect given S [ {k: 'b', v: 5, ts: timestamp '2026-01-01T10:00:01Z'} ]
         then O [ {k: 'b', n: 2} ]
  select k, 10 / v as n
  insert into O;
`

// TestExpectFailsWhenAPlainRuleLosesItsOutput: a block whose rule loses an alert to a division by zero in its select
// fails, although it expects none, and although the other outputs are the expected ones. A division by zero in the
// filter fails no block: whether an alert was due is not known.
func TestExpectFailsWhenAPlainRuleLosesItsOutput(t *testing.T) {
	t.Parallel()
	const lost = "1 output could not be made (1 dropped by an expression error)"
	for _, c := range []struct {
		name, filter string
		texts        []string // by block
	}{
		{"in the select", "", []string{lost, lost, ""}},
		{"in the filter", "[10 / v > 0]", []string{"", "", ""}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			for i, r := range xpRun(t, buildProgram(t, "ratio.cep", fmt.Sprintf(lostRatioSrc, c.filter))) {
				if r.Divergence != c.texts[i] {
					t.Errorf("block %d: got  %q\nwant %q", i+1, r.Divergence, c.texts[i])
				}
			}
		})
	}
}

// TestExpectFailedOutputStaysInItsBlock: a block with nothing lost passes after one that lost an output.
func TestExpectFailedOutputStaysInItsBlock(t *testing.T) {
	t.Parallel()
	res := xpRun(t, scriptedPlan(t, false,
		xpBlock(xpR, 1, nil, scriptedList(scriptFailsOutput)),
		xpBlock(xpR, 2, nil, scriptedList(scriptEmits), xpK(2, 1, "a"))))
	if r := res[0]; r.Divergence != "1 output could not be made" || r.Counts.FailedOutputs != 1 {
		t.Errorf("block 1: %q, %+v; want 1 output that could not be made", r.Divergence, r.Counts)
	}
	if r := res[1]; r.Divergence != "" || r.Line != 0 || r.Col != 0 || r.Counts.FailedOutputs != 0 {
		t.Errorf("block 2: %q at %d:%d, %+v; want it to pass", r.Divergence, r.Line, r.Col, r.Counts)
	}
}
