package plan

// What a pattern rule's body does with a completed match, and what it holds of a key between two calls. The matches are
// made by hand and handed to output, as the body's program would; every expected value is worked out by hand.

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/model"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/pattern"
	"github.com/vorsar/cep/internal/table"
)

const matchMinute int64 = 60_000 // ms

// outputRule is `from every a = S -> b = S within 5 min select … insert into <into>` over boApp's streams.
func outputRule(into string, items ...model.SelectItem) *model.Rule {
	step := func(name string) model.PatternElement {
		return model.PatternElement{Kind: model.ElemStep, Steps: []model.Step{{Name: name, Source: model.Source{Stream: "S"}}}}
	}
	return &model.Rule{Name: "Pair", InsertInto: into, Select: items, Body: model.Body{Kind: model.BodyPattern,
		Pattern: model.Pattern{Restart: "every", Elements: []model.PatternElement{step("a"), step("b")},
			Within: model.DurationOrParam{Ms: 5 * matchMinute}}}}
}

// stepAttr is `step.name`.
func stepAttr(step, name string) model.Expr {
	return model.Expr{Kind: model.ExprAttr, Qualifier: step, Name: name}
}

func selectAs(e model.Expr, as string) model.SelectItem { return model.SelectItem{Expr: e, As: as} }

// quotient selects `b.n / b.x as n`, which cannot be evaluated when b.x is 0.
func quotient() model.SelectItem {
	return selectAs(model.Expr{Kind: model.ExprArith, Op: "/", Args: []model.Expr{stepAttr("b", "n"), stepAttr("b", "x")}}, "n")
}

// outputRun is one body of a rule with one key's state in its hands, as while its program runs, and what it emitted.
type outputRun struct {
	body  *patternBody
	state *patternState
	in    *partition.Instance
	out   []event.Event
}

func startOutputs(t *testing.T, r *model.Rule) *outputRun {
	t.Helper()
	x := &outputRun{}
	x.body = outputBodies(t, r)(func(e event.Event) { x.out = append(x.out, e) }).(*patternBody)
	x.in = &partition.Instance{Clock: clock.NewRuleClock([]int{0}).NewInstance()}
	x.in.Op = x.body.NewState(x.in)
	x.state = x.in.Op.(*patternState)
	x.body.cur = x.state
	return x
}

// outputBodies is the NewBody of r, a rule over boApp's streams.
func outputBodies(t *testing.T, r *model.Rule) func(emit func(event.Event)) partition.Body {
	t.Helper()
	app := boApp()
	p, err := Build(app)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int{}
	for i, s := range app.Streams {
		ids[s.Name] = i
	}
	rule, err := patternRule(app, p, ids, r)
	if err != nil {
		t.Fatal(err)
	}
	return rule.NewBody
}

// captured is an event of S, minutes after boT0, with k, n and x.
func captured(minutes int64, k string, n, x int64) event.Event {
	return event.Event{Ts: boT0 + minutes*matchMinute, Values: []event.Value{{Kind: event.TString, Str: k}, {Kind: event.TInt, I: n},
		{Kind: event.TInt, I: x}, {Kind: event.TFloat}, boNullBool(), {Kind: event.TTimestamp, T: boT0 + minutes*matchMinute}}}
}

// pairAt is a match of a at 0 min and b at 1 min that completes end minutes after boT0; b.x is x.
func pairAt(end, x int64) pattern.Match {
	return pattern.Match{Start: boT0, End: boT0 + end*matchMinute, Captures: []event.Event{captured(0, "first", 1, 1), captured(1, "second", 12, x)}}
}

// assertHoldsNothing fails if the body still has a value or a capture of the match it was given.
func (x *outputRun) assertHoldsNothing(t *testing.T, after string) {
	t.Helper()
	if x.body.row.caps != nil {
		t.Errorf("after %s the body holds the captures %+v", after, x.body.row.caps)
	}
	if !slices.Equal(x.body.buf, make([]event.Value, len(x.body.buf))) {
		t.Errorf("after %s the body's buffer holds %+v", after, x.body.buf)
	}
}

func TestPatternOutput(t *testing.T) {
	t.Parallel()
	t.Run("the output of a match", matchOutput)
	t.Run("a target without a time attribute", outputWithoutTime)
	t.Run("an output that cannot be made", failedOutput)
	t.Run("an output the rate limit holds back", suppressedOutput)
	t.Run("a panic while an output is emitted", panickingOutput)
	t.Run("the calls of a key", keyCalls)
	t.Run("a discard of a key without a state", discardWithoutState)
	t.Run("the row a select reads", selectRow)
	t.Run("the counts", outputCounts)
	t.Run("the parts of a key's state", stateParts)
	t.Run("two bodies", separateBodies)
}

// matchOutput: each select item reads the step it names, an int becomes a float where the target wants one, and the
// output is dated at the match's end, which is here after its last event.
func matchOutput(t *testing.T) {
	t.Parallel()
	x := startOutputs(t, outputRule("OW", selectAs(stepAttr("a", "k"), "k"), selectAs(stepAttr("b", "n"), "w")))
	if !x.body.output(pairAt(3, 1)) {
		t.Error("output returned false, want true: it was made")
	}
	end := boT0 + 3*matchMinute
	want := []event.Event{{StreamID: 1, Ts: end, Values: []event.Value{{Kind: event.TString, Str: "first"},
		{Kind: event.TFloat, F: 12}, {Kind: event.TTimestamp, T: end}}}}
	if !reflect.DeepEqual(x.out, want) {
		t.Errorf("outputs %+v, want %+v", x.out, want)
	}
	if got := x.body.Stats(); got != (Stats{}) {
		t.Errorf("stats %+v, want zeros", got)
	}
	if x.state.anchor != (Anchor{}) {
		t.Errorf("the mark is %+v without a rate limit, want none", x.state.anchor)
	}
	x.assertHoldsNothing(t, "an emitted output")

	x.body.output(pairAt(4, 1)) // the buffer is used again: the first output has values of its own
	if !reflect.DeepEqual(x.out[:1], want) {
		t.Errorf("after a second match the first output is %+v, want %+v", x.out[0], want[0])
	}
}

func outputWithoutTime(t *testing.T) {
	t.Parallel()
	x := startOutputs(t, outputRule("OK", selectAs(stepAttr("b", "k"), "k")))
	x.body.output(pairAt(1, 1))
	want := []event.Event{{StreamID: 4, Ts: boT0 + matchMinute, Values: []event.Value{{Kind: event.TString, Str: "second"}}}}
	if !reflect.DeepEqual(x.out, want) {
		t.Errorf("outputs %+v, want %+v", x.out, want)
	}
}

// failedOutput: a select item that cannot be evaluated costs its match alone. It is counted, the rate limit's mark
// stays where it was, the item evaluated before it leaves nothing behind, and the next match, which the same event may
// complete and which then reads the same tables, has its output.
func failedOutput(t *testing.T) {
	t.Parallel()
	r := outputRule("OI", selectAs(stepAttr("a", "k"), "k"), quotient())
	r.OutputFirstEvery.Ms = 10 * matchMinute
	x := startOutputs(t, r)
	tables := table.NewSet(nil).Snapshot()
	x.body.row.tables = tables
	if x.body.output(pairAt(1, 0)) {
		t.Error("output returned true for a division by zero, want false: the match is lost")
	}
	if len(x.out) != 0 || x.state.anchor != (Anchor{}) {
		t.Errorf("outputs %+v and the mark %+v after a failed output, want neither", x.out, x.state.anchor)
	}
	x.assertHoldsNothing(t, "a failed output")
	if x.body.row.tables != tables {
		t.Error("the tables of the event are gone before its next match")
	}
	if !x.body.output(pairAt(2, 4)) {
		t.Error("output returned false for the next match, want true")
	}
	end := boT0 + 2*matchMinute
	want := []event.Event{{StreamID: 2, Ts: end, Values: []event.Value{{Kind: event.TString, Str: "first"},
		{Kind: event.TInt, I: 3}, {Kind: event.TTimestamp, T: end}}}}
	if !reflect.DeepEqual(x.out, want) {
		t.Errorf("outputs %+v, want %+v", x.out, want)
	}
	if got := x.body.Stats(); got != (Stats{FailedOutputs: 1}) {
		t.Errorf("stats %+v, want one failed output and nothing else", got)
	}
}

// suppressedOutput: the interval runs from the end of the last emitted match to the end of this one, its last instant
// included. A match whose output is held back is complete all the same: output returns true.
func suppressedOutput(t *testing.T) {
	t.Parallel()
	r := outputRule("OI", selectAs(stepAttr("a", "k"), "k"), quotient())
	r.OutputFirstEvery.Ms = 10 * matchMinute
	x := startOutputs(t, r)
	for _, c := range []struct {
		end     int64
		emitted int
		mark    int64
		counted uint64
	}{{3, 1, 3, 0}, {4, 1, 3, 1}, {13, 1, 3, 2}, {14, 2, 14, 2}} {
		if !x.body.output(pairAt(c.end, 1)) {
			t.Errorf("a match that ends at %d min: output returned false, want true", c.end)
		}
		x.assertHoldsNothing(t, "a match that ends at "+strconv.FormatInt(c.end, 10)+" min")
		if want := (Anchor{At: boT0 + c.mark*matchMinute, Set: true}); len(x.out) != c.emitted || x.state.anchor != want {
			t.Errorf("a match that ends at %d min: %d outputs and the mark %+v; want %d and %+v", c.end, len(x.out), x.state.anchor,
				c.emitted, want)
		}
		if got := x.body.Stats(); got != (Stats{Suppressed: c.counted}) {
			t.Errorf("a match that ends at %d min: stats %+v, want %d suppressed", c.end, got, c.counted)
		}
	}
}

// panickingOutput: partition turns a body's panic into a reset of the key, and the body goes on with other keys: it
// must not carry the values of the lost match into them.
func panickingOutput(t *testing.T) {
	t.Parallel()
	x := startOutputs(t, outputRule("OW", selectAs(stepAttr("a", "k"), "k"), selectAs(stepAttr("b", "n"), "w")))
	x.body.emit.emit = nil // calling it panics
	if recovered(func() { x.body.output(pairAt(1, 1)) }) == nil {
		t.Fatal("output returned, want the emitter's panic")
	}
	x.assertHoldsNothing(t, "a panic")
}

// recovered is the value call panics with, or nil.
func recovered(call func()) (v any) {
	defer func() { v = recover() }()
	call()
	return nil
}

// keyCalls: once a call for a key is over, the body holds neither the key's state nor the tables the call read, a call
// that panics included. A timer reaches the program, which has scheduled none and says so.
func keyCalls(t *testing.T) {
	t.Parallel()
	x := startOutputs(t, outputRule("OK", selectAs(stepAttr("a", "k"), "k")))
	tables := table.NewSet(nil).Snapshot()
	e := captured(0, "first", 1, 1)
	e.Tables = tables
	assertReleased := func(after string) {
		t.Helper()
		if x.body.cur != nil || x.body.row.tables != nil {
			t.Errorf("after %s the body holds the state %p and the tables %p, want neither", after, x.body.cur, x.body.row.tables)
		}
	}
	x.body.OnEvent(x.in, e)
	assertReleased("an event")
	fires := []partition.Timer{{Due: boT0, Kind: clock.Completion, Ref: 1}}
	got := recovered(func() { x.body.OnTimers(x.in, fires, tables) })
	if want := recovered(func() { x.body.prog.OnTimers(&x.state.State, x.in.Clock, fires, nil) }); got == nil || got != want {
		t.Errorf("OnTimers panicked with %v, want the program's own %v", got, want)
	}
	assertReleased("a timer that panics")
	x.body.OnPurge(x.in)
	assertReleased("a purge")
	if len(x.out) != 0 {
		t.Errorf("outputs %+v of one read and no match, want none", x.out)
	}
}

// discardWithoutState: a discard belongs to a match, so to a key with a state. One that finds none is a fault, which
// partition counts: a body that ignored discards would keep matches open whose time has passed.
func discardWithoutState(t *testing.T) {
	t.Parallel()
	x := startOutputs(t, outputRule("OK", selectAs(stepAttr("a", "k"), "k")))
	x.in.Op = nil
	if recovered(func() { x.body.OnDiscard(x.in, []uint64{1}) }) == nil {
		t.Error("OnDiscard ignored a discard of a key without a state, want a panic")
	}
}

// selectRow: every slot is a capture of the match, whole, and a table is read as it was for the call.
func selectRow(t *testing.T) {
	t.Parallel()
	vaults, err := table.New("Vaults", []event.Attr{{Name: "id", Type: event.TString}}, []string{"id"})
	if err != nil {
		t.Fatal(err)
	}
	if err := vaults.Upsert([][]event.Value{{{Kind: event.TString, Str: "v1"}}}); err != nil {
		t.Fatal(err)
	}
	a, b := captured(0, "first", 1, 1), captured(1, "second", 2, 2)
	b.Seq, b.BatchID, b.Invisibles = 7, "b1", true
	r := &matchRow{caps: []event.Event{a, b}, tables: table.NewSet([]*table.Table{vaults}).Snapshot()}
	if got := r.Value(0, 0).Str + " " + r.Value(1, 0).Str; got != "first second" {
		t.Errorf("k of the two steps is %q, want %q", got, "first second")
	}
	if r.Invisibles(0) || !r.Invisibles(1) {
		t.Errorf("invisible characters in a: %v, in b: %v; want false, true", r.Invisibles(0), r.Invisibles(1))
	}
	if !reflect.DeepEqual(r.Event(0), a) || !reflect.DeepEqual(r.Event(1), b) {
		t.Errorf("events %+v and %+v, want %+v and %+v", r.Event(0), r.Event(1), a, b)
	}
	if v := r.Table(0); !v.Has(event.Value{Kind: event.TString, Str: "v1"}) {
		t.Errorf("table 0 has %d rows and not v1", v.Len())
	}
}

// outputCounts: the counts of a rule are the outputs' own and the matching's, each under its own name; reading them
// twice gives the same numbers.
func outputCounts(t *testing.T) {
	t.Parallel()
	outputs := Stats{Suppressed: 1, FailedOutputs: 2}
	matching := pattern.Stats{FailedConditions: 9, Errored: 3, MatchesHigh: 4, MatchesSkipped: 5}
	want := Stats{Suppressed: 1, Errored: 3, FailedOutputs: 2, MatchesHigh: 4, MatchesSkipped: 5}
	if got := withMatching(outputs, matching); got != want {
		t.Errorf("counts %+v, want %+v", got, want)
	}
	x := startOutputs(t, outputRule("OI", selectAs(stepAttr("a", "k"), "k"), quotient()))
	x.body.output(pairAt(1, 0))
	if first, second := x.body.Stats(), x.body.Stats(); first != second || first.FailedOutputs != 1 {
		t.Errorf("stats %+v and then %+v, want one failed output both times", first, second)
	}
}

// stateParts: a key's state yields what its matcher yields and then the rate limit's mark, once there is one, and the
// timers it implies are the matcher's.
func stateParts(t *testing.T) {
	t.Parallel()
	x := startOutputs(t, outputRule("OK", selectAs(stepAttr("a", "k"), "k")))
	parts := func(walk func(fn func(component, key string, state any))) []string {
		var out []string
		walk(func(component, key string, state any) {
			out = append(out, fmt.Sprintf("%s/%s=%v", component, key, state))
		})
		return out
	}
	matching := parts(x.state.State.Walk)
	if got := parts(x.state.Walk); !slices.Equal(got, matching) {
		t.Errorf("a key without a mark has the parts %v, want its matcher's %v", got, matching)
	}
	x.state.anchor = Anchor{At: 42, Set: true}
	if got, want := parts(x.state.Walk), slices.Concat(matching, []string{"anchor/=42"}); !slices.Equal(got, want) {
		t.Errorf("a key with a mark has the parts %v, want %v", got, want)
	}
	if got, want := x.state.Timers(nil), x.state.State.Timers(nil); !slices.Equal(got, want) {
		t.Errorf("the state implies the timers %v, want its matcher's %v", got, want)
	}
}

// separateBodies: two bodies of one rule, one for each shard, share no expression, no buffer and no mark, and an output
// of one is left alone by the other.
func separateBodies(t *testing.T) {
	t.Parallel()
	r := outputRule("OW", selectAs(stepAttr("a", "k"), "k"), selectAs(stepAttr("b", "n"), "w"))
	r.OutputFirstEvery.Ms = 10 * matchMinute
	newBody := outputBodies(t, r)
	var out [2][]event.Event
	var bodies [2]*patternBody
	for i := range bodies {
		b := newBody(func(e event.Event) { out[i] = append(out[i], e) }).(*patternBody)
		b.cur = b.NewState(nil).(*patternState)
		b.output(pairAt(1, 1))
		b.output(pairAt(2, 1)) // held back
		bodies[i] = b
	}
	one, other := bodies[0], bodies[1]
	if one.prog == other.prog || &one.buf[0] == &other.buf[0] {
		t.Error("the two bodies share their program or their buffer")
	}
	for i := range one.sel {
		if one.sel[i].e == other.sel[i].e {
			t.Errorf("the two bodies share the expression of select item %d", i)
		}
	}
	if want := (Stats{Suppressed: 1}); one.Stats() != want || other.Stats() != want {
		t.Errorf("stats %+v and %+v, want %+v for each", one.Stats(), other.Stats(), want)
	}
	if len(out[0]) != 1 || !reflect.DeepEqual(out[0], out[1]) || &out[0][0].Values[0] == &out[1][0].Values[0] {
		t.Errorf("outputs %+v and %+v, want one of each body, equal and not one slice", out[0], out[1])
	}
}

// TestAPatternsOutputAllocatesItsOwnValuesOnly: an emitted output costs one allocation, its copy of the body's buffer,
// and one the rate limit holds back costs none. Not parallel: AllocsPerRun measures the whole process.
func TestAPatternsOutputAllocatesItsOwnValuesOnly(t *testing.T) {
	for _, c := range []struct {
		name         string
		everyMinutes int64
		want         float64
	}{{"without a rate limit", 0, 1}, {"held back by the rate limit", 10, 0}} {
		r := outputRule("OW", selectAs(stepAttr("a", "k"), "k"), selectAs(stepAttr("b", "n"), "w"))
		r.OutputFirstEvery.Ms = c.everyMinutes * matchMinute
		x := startOutputs(t, r)
		x.body.emit.emit = func(event.Event) {}
		m := pairAt(1, 1)
		x.body.output(m)
		if got := testing.AllocsPerRun(200, func() { x.body.output(m) }); got != c.want {
			t.Errorf("%s: %v allocations for each output, want %v", c.name, got, c.want)
		}
	}
}
