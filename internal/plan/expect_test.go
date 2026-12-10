package plan_test

// plan.Build carries every rule's expect blocks as values on the App — tables, lists, then attributes by index, the
// int-to-float widening, typed nulls, the text_invisibles slot, Ts, every position. (TestFromPlanCarriesNoBlocks is
// in internal/playback: this package's tests may not import internal/runtime.) Helpers here are prefixed pe.

import (
	"reflect"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/parser"
	"github.com/vorsar/cep/internal/plan"
)

func boolValue(b bool) event.Value { return event.Value{Kind: event.TBool, B: b} }

func buildExampleExpecting(t testing.TB, file string, want int) *plan.App {
	t.Helper()
	p := buildChecked(t, file, readExample(t, file))
	if len(p.Expects) != want {
		t.Fatalf("%s: Build carried %d expect blocks; want %d", file, len(p.Expects), want)
	}
	return p
}

func assertExpect(t *testing.T, what string, got, want plan.Expect) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got  %+v\n want %+v", what, got, want)
	}
}

func TestBuildCarriesEveryExpectBlockAsValues(t *testing.T) {
	t.Parallel()
	t.Run("example 07's six blocks", func(t *testing.T) {
		p := buildExampleExpecting(t, "07-consent-gate.cep", 6)
		// Block 1: a given table, a given list, one then-record naming every attribute.
		assertExpect(t, "07 block 1", p.Expects[0], plan.Expect{
			Rule: 0, Block: 1, Line: 17, Col: 3, ThenLine: 19, ThenCol: 10,
			Tables: []plan.GivenTable{{Table: 0, Rows: [][]event.Value{{strValue("crm")}}}},
			Lists: []plan.GivenList{{Stream: 0, Events: []plan.GivenEvent{
				{Ts: t0, Values: []event.Value{strValue("t1"), strValue("rogue"), strValue("admin"), tsValue(t0)}}}}},
			Then: []plan.ThenRecord{{Line: 19, Col: 31, Attrs: []int{0, 1, 2}, Values: []event.Value{strValue("t1"), strValue("rogue"), tsValue(t0)}}},
		})
		// Block 3: appId: null is a typed null.
		if got := p.Expects[2].Lists[0].Events[0].Values[1]; got != nullStr() {
			t.Errorf("07 block 3: appId %+v; want a string null", got)
		}
		// Block 6: the list in written order (10:00:30, then 10:00:00), no table.
		b6 := p.Expects[5]
		if b6.Block != 6 || b6.Line != 37 || b6.Col != 3 || len(b6.Tables) != 0 || len(b6.Lists) != 1 ||
			b6.Lists[0].Events[0].Ts != t0+30*second || b6.Lists[0].Events[1].Ts != t0 ||
			b6.ThenLine != 39 || b6.ThenCol != 10 || len(b6.Then) != 1 || b6.Then[0].Line != 39 || b6.Then[0].Col != 31 {
			t.Errorf("07 block 6: %+v; want block 6 at 37:3, its list in written order, then at 39:10, one record at 39:31", b6)
		}
		for i, x := range p.Expects {
			if x.Rule != 0 || x.Block != i+1 {
				t.Errorf("07: Expects[%d] is rule %d block %d; want rule 0 block %d", i, x.Rule, x.Block, i+1)
			}
		}
	})
	t.Run("example 09's lookback block", func(t *testing.T) {
		p := buildExampleExpecting(t, "09-params-and-quoting.cep", 4)
		b2 := p.Expects[1]
		if b2.Line != 20 || b2.Col != 3 || b2.ThenLine != 24 || b2.ThenCol != 10 || len(b2.Lists) != 1 || len(b2.Lists[0].Events) != 4 || len(b2.Then) != 2 {
			t.Fatalf("09 block 2: %+v; want 20:3, then 24:10, 4 given events, 2 then-records", b2)
		}
		want := plan.ThenRecord{Line: 24, Col: 28, Attrs: []int{0, 1, 2}, Values: []event.Value{strValue("a1"), floatValue(1.0), tsValue(t0 - 10*hour + second)}}
		if !reflect.DeepEqual(b2.Then[0], want) {
			t.Errorf("09 block 2's first then-record: %+v; want %+v", b2.Then[0], want)
		}
		if got := b2.Lists[0].Events[3]; got.Ts != t0-10*hour+90*minute+second+1 || got.Values[1] != floatValue(0.8) {
			t.Errorf("09 block 2's fourth event: %+v; want ts 01:30:01.001, risk 0.8", got)
		}
		if len(p.Expects[2].Then) != 0 {
			t.Errorf("09 block 3: %d then-records; want none (then RiskAlerts [ ])", len(p.Expects[2].Then))
		}
	})
	t.Run("widening, nulls and text_invisibles", func(t *testing.T) {
		const src = `language cep/0.1;

stream S (k string, note string optional, x float, text_invisibles bool, ts timestamp)
  time ts watermark bounded 1 min;

stream Out (k string, x float, ts timestamp);

rule R
  intent 'Forward every event.'
  from S
  expect given S [ {k: 'a', x: 2, ts: timestamp '2026-01-01T10:00:00Z'} ]
         then Out [ {x: 2, k: 'a'} ]
  select k, x
  insert into Out;
`
		p := buildChecked(t, "widening.cep", src)
		if len(p.Expects) != 1 {
			t.Fatalf("Build carried %d expect blocks; want 1", len(p.Expects))
		}
		assertExpect(t, "the block", p.Expects[0], plan.Expect{
			Rule: 0, Block: 1, Line: 11, Col: 3, ThenLine: 12, ThenCol: 10,
			Lists: []plan.GivenList{{Stream: 0, Events: []plan.GivenEvent{
				{Ts: t0, Values: []event.Value{strValue("a"), nullStr(), floatValue(2), boolValue(false), tsValue(t0)}}}}},
			Then: []plan.ThenRecord{{Line: 12, Col: 21, Attrs: []int{1, 0}, Values: []event.Value{floatValue(2), strValue("a")}}},
		})
	})
}

// blockDecls: S stamped by ts, A on arrival, table T with the text_invisibles column, Out (the target) and Other.
const blockDecls = `language cep/0.1;

stream S (k string, text_invisibles bool, ts timestamp)
  time ts watermark bounded 1 min;

stream A (k string)
  time arrival;

table T (k string, text_invisibles bool) primary key (k);

stream Out (k string, ts timestamp);
stream Other (k string, ts timestamp);
`

const blockTs = "timestamp '2026-01-01T10:00:00Z'"

// buildRuleWithBlock parses rule R (from S, select k, into Out) with its one block, never validating it, and builds it.
func buildRuleWithBlock(t *testing.T, block string) (*plan.App, error) {
	t.Helper()
	res, err := parser.Parse("pe.cep", blockDecls+`
rule R
  intent 'Forward every event.'
  from S
  expect `+block+`
  select k
  insert into Out;
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return plan.Build(res.App)
}

// blockRefusal is Build's error for rule R's block 1 failing with msg.
func blockRefusal(msg string) string {
	return "plan: rule R, expect block 1: " + msg + " (Build is given only a checked model)"
}

// TestBuildNamesABlocksFirstFault: a block with two faults (a model the validator never saw) is refused for the one
// met first in the block's order: every given in written order (a table's name, then
// its rows; a stream's name, its time attribute, then its records), then the then's target, then its records, each
// record's fields in written order, then a given stream record's time value. One row per adjacent pair of that
// order, each wanting the earlier fault.
func TestBuildNamesABlocksFirstFault(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, block, want string }{
		{"an unknown table before a later table's row", "given table U [ ] given table T [ {k: 1} ] then Out [ ]", "unknown table U"},
		{"a table's row before a later unknown stream", "given table T [ {k: 1} ] given Q [ ] then Out [ ]",
			"k: a literal of kind int is not of type string"},
		{"an unknown stream before a later timeless stream", "given Q [ ] given A [ ] then Out [ ]", "unknown stream Q"},
		{"a timeless stream before a later stream's record", "given A [ ] given S [ {k: 1, ts: " + blockTs + "} ] then Out [ ]",
			"stream A has no time attribute a block can give"},
		{"a timeless stream before its own record", "given A [ {k: 1} ] then Out [ ]", "stream A has no time attribute a block can give"},
		{"a record's field before its own null time", "given S [ {k: 1} ] then Out [ ]", "k: a literal of kind int is not of type string"},
		{"a stream's record before the then's target", "given S [ {k: 1, ts: " + blockTs + "} ] then Other [ ]",
			"k: a literal of kind int is not of type string"},
		{"the then's target before its records", "given S [ ] then Other [ {q: 1} ]", "then names Other, not the rule's target Out"},
		{"an unknown table before a wrong then", "given table U [ ] then Other [ ]", "unknown table U"},
		{"a stream given before a table given", "given S [ {k: 1, ts: " + blockTs + "} ] given table U [ ] then Out [ ]",
			"k: a literal of kind int is not of type string"},
		{"a record before a later record", "given S [ {k: 1, ts: " + blockTs + "}, {q: 1, ts: " + blockTs + "} ] then Out [ ]",
			"k: a literal of kind int is not of type string"},
		{"a then-record before a later one", "given S [ ] then Out [ {q: 1}, {k: 1} ]", "Out has no attribute q"},
		{"a then field before a later one", "given S [ ] then Out [ {k: 1, q: 1} ]", "Out.k: a literal of kind int is not of type string"},
	} {
		p, err := buildRuleWithBlock(t, c.block)
		if want := blockRefusal(c.want); err == nil || err.Error() != want || p != nil {
			t.Errorf("%s: Build = %v, %v; want nil and %q", c.name, p, err, want)
		}
	}
}

// TestBuildRefusesAThenOffTheRuleTarget: a then naming a stream that is not the rule's target is refused when no
// stream has that name (SPEC §6.8: the then-records are the rule's outputs). Another stream's name is
// TestBuildNamesABlocksFirstFault's row "the then's target before its records".
func TestBuildRefusesAThenOffTheRuleTarget(t *testing.T) {
	t.Parallel()
	for _, then := range []string{"Nope"} {
		p, err := buildRuleWithBlock(t, "given S [ ] then "+then+" [ ]")
		if want := blockRefusal("then names " + then + ", not the rule's target Out"); err == nil || err.Error() != want || p != nil {
			t.Errorf("then %s: Build = %v, %v; want nil and %q", then, p, err, want)
		}
	}
}

// TestBuildFillsInvisiblesAndChecksTimeOnlyForAStream: values — the text_invisibles slot is false
// in a given stream's event (the ingest step computes it) but a table's text_invisibles column omitted from a row
// is null like any other; a row of a table, which has no time attribute, is never refused for one, while a
// stream's event with its time attribute omitted is.
func TestBuildFillsInvisiblesAndChecksTimeOnlyForAStream(t *testing.T) {
	t.Parallel()
	p, err := buildRuleWithBlock(t, "given table T [ {k: 'a'} ] given S [ {k: 'b', ts: "+blockTs+"} ] then Out [ ]")
	if err != nil {
		t.Fatalf("Build: %v; want none", err)
	}
	assertExpect(t, "the block", p.Expects[0], plan.Expect{
		Rule: 0, Block: 1, Line: 17, Col: 3, ThenLine: 17, ThenCol: 96, // `expect` at 17:3 (the decls, a blank line, R), `then` 86 columns into the block
		Tables: []plan.GivenTable{{Table: 0, Rows: [][]event.Value{{strValue("a"), {Kind: event.TBool, Null: true}}}}},
		Lists:  []plan.GivenList{{Stream: 0, Events: []plan.GivenEvent{{Ts: t0, Values: []event.Value{strValue("b"), boolValue(false), tsValue(t0)}}}}},
	})
	p, err = buildRuleWithBlock(t, "given S [ {k: 'b'} ] then Out [ ]")
	if want := blockRefusal("the time attribute ts is null"); err == nil || err.Error() != want || p != nil {
		t.Errorf("a stream's event without its time: Build = %v, %v; want nil and %q", p, err, want)
	}
}

// The build's own coverage of expect blocks: Build's refusals for a block a checked model never holds, reached by
// building a parsed model the validator never saw, and the value kinds no corpus block writes (bool, duration) and an
// int literal for an int field.
const uncheckedBlockDecls = `language cep/0.1;

stream S (k string, n int, ts timestamp)
  time ts watermark bounded 1 min;

stream A (k string)
  time arrival;

table T (k string) primary key (k);

stream Out (k string, ts timestamp);
stream Other (k string, ts timestamp);
`

// ruleWithBlock is a rule over from, its one block given then.
func ruleWithBlock(from, block string) string {
	return uncheckedBlockDecls + `
rule R
  intent 'Forward every event.'
  from ` + from + `
  expect ` + block + `
  select k
  insert into Out;
`
}

func TestBuildRefusesABlockACheckedModelNeverHolds(t *testing.T) {
	t.Parallel()
	const at = "timestamp '2026-01-01T10:00:00Z'"
	for _, c := range []struct{ name, from, block, want string }{
		{"an unknown table", "S", "given table U [ {k: 'a'} ] given S [ ] then Out [ ]", "unknown table U"},
		{"a table row's wrong type", "S", "given table T [ {k: 1} ] given S [ ] then Out [ ]", "k: a literal of kind int is not of type string"},
		{"an unknown stream", "S", "given Q [ ] then Out [ ]", "unknown stream Q"},
		{"a stream stamped on arrival", "A", "given A [ {k: 'a'} ] then Out [ ]", "stream A has no time attribute"},
		{"an unknown field", "S", "given S [ {k: 'a', m: 1, ts: " + at + "} ] then Out [ ]", "no attribute m"},
		{"a given value's wrong type", "S", "given S [ {k: 'a', n: 'x', ts: " + at + "} ] then Out [ ]", "n: a literal of kind string is not of type int"},
		{"a null time attribute", "S", "given S [ {k: 'a'} ] then Out [ ]", "the time attribute ts is null"},
		{"a then on another stream", "S", "given S [ ] then Other [ ]", "then names Other, not the rule's target Out"},
		{"an unknown then attribute", "S", "given S [ ] then Out [ {q: 1} ]", "Out has no attribute q"},
		{"a then value's wrong type", "S", "given S [ ] then Out [ {k: 1} ]", "Out.k: a literal of kind int is not of type string"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			res, err := parser.Parse("cv.cep", ruleWithBlock(c.from, c.block))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			_, err = plan.Build(res.App)
			if err == nil || !strings.Contains(err.Error(), "rule R, expect block 1: ") || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Build: %v; want an error naming rule R's block 1 and %q", err, c.want)
			}
		})
	}
}

func TestBuildCarriesBoolDurationAndIntValues(t *testing.T) {
	t.Parallel()
	const src = `language cep/0.1;

stream S (k string, flag bool, d duration, n int, ts timestamp)
  time ts watermark bounded 1 min;

stream Out (k string, flag bool, d duration, ts timestamp);

rule R
  intent 'Forward every event.'
  from S
  expect given S [ {k: 'a', flag: true, d: 5 min, n: 3, ts: timestamp '2026-01-01T10:00:00Z'} ]
         then Out [ {flag: true, d: 5 min} ]
  select k, flag, d
  insert into Out;
`
	p := buildChecked(t, "kinds.cep", src)
	if len(p.Expects) != 1 || len(p.Expects[0].Lists) != 1 || len(p.Expects[0].Then) != 1 {
		t.Fatalf("Build carried %+v; want one block, one list, one then-record", p.Expects)
	}
	ev := p.Expects[0].Lists[0].Events[0].Values
	if ev[3] != (event.Value{Kind: event.TInt, I: 3}) {
		t.Errorf("the given event's n %+v; want the int 3", ev[3])
	}
	if ev[1] != (event.Value{Kind: event.TBool, B: true}) || ev[2] != (event.Value{Kind: event.TDuration, D: 5 * 60 * 1000}) {
		t.Errorf("the given event's values %+v; want true and 5 min", ev)
	}
	th := p.Expects[0].Then[0].Values
	if th[0] != (event.Value{Kind: event.TBool, B: true}) || th[1] != (event.Value{Kind: event.TDuration, D: 5 * 60 * 1000}) {
		t.Errorf("the then-record's values %+v; want true and 5 min", th)
	}
}

// TestBuildCarriesAnObjectAsItsJSONText: an object field in a block is a string holding its JSON text,
// carried in the form the live boundary requires (event.CleanObject: whitespace outside strings removed).
func TestBuildCarriesAnObjectAsItsJSONText(t *testing.T) {
	t.Parallel()
	const src = `language cep/0.1;

stream S (k string, doc object, ts timestamp)
  time ts watermark bounded 1 min;

stream Out (k string, doc object, ts timestamp);

rule R
  intent 'Forward every event.'
  from S
  expect given S [ {k: 'a', doc: '{ "tool": "rm" }', ts: timestamp '2026-01-01T10:00:00Z'} ]
         then Out [ {doc: '[1, 2]'} ]
  select k, doc
  insert into Out;
`
	p := buildChecked(t, "object.cep", src)
	if got := p.Expects[0].Lists[0].Events[0].Values[1]; got != (event.Value{Kind: event.TObject, Obj: `{"tool":"rm"}`}) {
		t.Errorf("the given object %+v; want its compact JSON text", got)
	}
	if got := p.Expects[0].Then[0].Values[0]; got != (event.Value{Kind: event.TObject, Obj: `[1,2]`}) {
		t.Errorf("the then-record's object %+v; want its compact JSON text", got)
	}
}
