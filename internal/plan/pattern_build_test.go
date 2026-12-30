package plan

// How Build describes a pattern rule: what each name of its expressions resolves to, what is refused and with which
// text, and the rule it gives. Slots and indexes are counted by hand in the program text, and every message is written
// by hand.

import (
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/model"
	"github.com/vorsar/cep/internal/parser"
	"github.com/vorsar/cep/internal/pattern"
	"github.com/vorsar/cep/internal/validate"
)

// scopeStreams are the streams of a pattern that reads, in this order, a step read of Reads, an absence of Approvals
// and a step send of Sends:
//
//	Reads     (agent string, n int)
//	Approvals (agent string, granted bool)
//	Sends     (n float, agent string)
func scopeStreams(t *testing.T) (reads, approvals, sends event.Schema) {
	t.Helper()
	schema := func(name string, attrs ...event.Attr) event.Schema {
		sch, err := event.NewSchema(name, attrs, event.ArrivalTime)
		if err != nil {
			t.Fatal(err)
		}
		return sch
	}
	agent := event.Attr{Name: "agent", Type: event.TString}
	return schema("Reads", agent, event.Attr{Name: "n", Type: event.TInt}),
		schema("Approvals", agent, event.Attr{Name: "granted", Type: event.TBool}),
		schema("Sends", event.Attr{Name: "n", Type: event.TFloat}, agent)
}

// resolved is what a scope says of an attribute.
type resolved struct {
	slot, index int
	typ         event.Type
	ok          bool
}

// TestPatternScope: each step and each absence of a pattern has the next slot in the order they are written, an
// absence between two steps included. A step's name reads its slot from anywhere; a bare name reads the one element
// whose condition it stands in, and nothing in the select.
func TestPatternScope(t *testing.T) {
	t.Parallel()
	reads, approvals, sends := scopeStreams(t)
	sc := newPatternScope(&model.App{Tables: []model.Table{
		{Name: "Pair", Attrs: []model.Attr{{Name: "a", Type: event.TString}, {Name: "b", Type: event.TInt}}, PrimaryKey: []string{"a", "b"}},
		{Name: "Vaults", Attrs: []model.Attr{{Name: "note", Type: event.TInt}, {Name: "id", Type: event.TString}}, PrimaryKey: []string{"id"}},
	}})
	if err := sc.addStep("read", reads); err != nil {
		t.Fatal(err)
	}
	sc.addAbsence(approvals)
	if err := sc.addStep("send", sends); err != nil {
		t.Fatal(err)
	}
	const inRead, inAbsence, inSend, inSelect = 0, 1, 2, noSlot

	for _, c := range []struct {
		where           int
		qualifier, name string
		want            resolved
	}{
		{inRead, "", "n", resolved{0, 1, event.TInt, true}},
		{inAbsence, "", "granted", resolved{1, 1, event.TBool, true}},
		{inAbsence, "read", "agent", resolved{0, 0, event.TString, true}},
		{inSend, "", "n", resolved{2, 0, event.TFloat, true}},
		{inSend, "", "agent", resolved{2, 1, event.TString, true}},
		{inSend, "read", "n", resolved{0, 1, event.TInt, true}},
		{inSelect, "read", "n", resolved{0, 1, event.TInt, true}},
		{inSelect, "send", "n", resolved{2, 0, event.TFloat, true}},
		{inSelect, "", "agent", resolved{}},            // no element is its own there
		{inSend, "", "granted", resolved{}},            // the absence's attribute
		{inRead, "read", "nope", resolved{}},           // no such attribute
		{inSelect, "Approvals", "granted", resolved{}}, // a stream is not a step
		{inAbsence, "nobody", "agent", resolved{}},     // no such step
		{inRead, "send", "n", resolved{}},              // a later step has no event yet
		{inAbsence, "send", "n", resolved{}},           // nor may it have one for an absence, wherever that is written
	} {
		slot, index, typ, ok := sc.at(c.where).Attr(c.qualifier, c.name)
		if got := (resolved{slot, index, typ, ok}); ok != c.want.ok || (ok && got != c.want) {
			t.Errorf("in slot %d, %q of %q is %+v; want %+v", c.where, c.name, c.qualifier, got, c.want)
		}
	}

	for name, want := range map[string]int{"read": 0, "send": 2} {
		if slot, ok := sc.at(noSlot).Capture(name); slot != want || !ok {
			t.Errorf("Capture(%s) = %d, %v; want %d, true", name, slot, ok, want)
		}
	}
	for _, name := range []string{"Approvals", "", "nobody"} {
		if slot, ok := sc.Capture(name); ok {
			t.Errorf("Capture(%q) = %d, true; want no capture", name, slot)
		}
	}
	for slot, want := range []event.Schema{reads, approvals, sends} {
		if got := sc.Schema(slot); !reflect.DeepEqual(got, want) {
			t.Errorf("Schema(%d) is that of %s, want %s", slot, got.Stream(), want.Stream())
		}
		if got, ok := sc.at(slot).Bare(); got != slot || !ok {
			t.Errorf("at(%d).Bare() = %d, %v; want %d, true", slot, got, ok, slot)
		}
	}
	if slot, ok := sc.at(noSlot).Bare(); ok {
		t.Errorf("a bare name reads slot %d in the select; want none", slot)
	}
	if id, key, ok := sc.Table("Vaults"); id != 1 || key != event.TString || !ok {
		t.Errorf("Table(Vaults) = %d, %v, %v; want 1, string, true", id, key, ok)
	}
	if _, _, ok := sc.Table("Pair"); ok {
		t.Error("Table(Pair) resolved; a table with a key of two columns must not")
	}
}

// TestPatternScopeRefusesTwoStepsOfOneName: a second step of a name would hide the first, and a condition would read
// another event than the one the author named.
func TestPatternScopeRefusesTwoStepsOfOneName(t *testing.T) {
	t.Parallel()
	reads, _, sends := scopeStreams(t)
	sc := newPatternScope(&model.App{})
	if err := sc.addStep("a", reads); err != nil {
		t.Fatal(err)
	}
	const want = "two steps are named a (E-PAT-006; Build is given only a checked model)"
	if err := sc.addStep("a", sends); err == nil || err.Error() != want {
		t.Errorf("the second step a: error %v; want %q", err, want)
	}
}

// patternProgram is a program of one pattern rule, SendAfterRead, whose pattern is chain and whose select holds item
// beside the agent. The ids of its streams are Reads 0, Approvals 1, Sends 2, Alerts 3.
func patternProgram(chain, item string) string {
	return `language cep/0.1;

stream Reads (agent string, n int, file string, ts timestamp)
  time ts watermark bounded 1 min idle after 1 min;

stream Approvals (granted bool, agent string, ts timestamp)
  time ts watermark bounded 1 min idle after 1 min;

stream Sends (file string, ts timestamp, agent string)
  time ts watermark bounded 1 min idle after 1 min;

stream Alerts (flag bool, agent string, ts timestamp);

rule SendAfterRead
  intent 'A read and then a send of one agent.'
  partition by agent of Reads, agent of Approvals, agent of Sends ttl 15 min
  from ` + chain + `
  within 5 min
  after match skip past last
  late events drop
  select read.agent, ` + item + ` as flag
  output first every 10 min
  insert into Alerts;
`
}

// readThenSend is a pattern this release can run.
const readThenSend = "every read = Reads[n > 1] -> send = Sends[file == read.file]"

// checkedPattern is the checked model of patternProgram.
func checkedPattern(t *testing.T, chain, item string) *model.App {
	t.Helper()
	res, err := parser.Parse("pattern.cep", patternProgram(chain, item))
	if err != nil {
		t.Fatal(err)
	}
	app, diags := validate.Check(res.App, validate.Options{})
	if app == nil {
		t.Fatalf("validate.Check refused the program: %v", diags)
	}
	return app
}

// planStreams is app's streams as Build describes them, and their ids by name.
func planStreams(t *testing.T, app *model.App) (*App, map[string]int) {
	t.Helper()
	p, ids := &App{}, map[string]int{}
	for i, s := range app.Streams {
		st, err := stream(s)
		if err != nil {
			t.Fatal(err)
		}
		p.Streams, ids[s.Name] = append(p.Streams, st), i
	}
	return p, ids
}

// TestPatternBuild: patternRule, called as Build will call it, refuses what this release cannot run and what no
// matcher can run, each with its own text and before any shard starts; and it describes a rule it accepts.
func TestPatternBuild(t *testing.T) {
	t.Parallel()
	const notBuilt = ": plan: this body kind is not built yet"
	for _, c := range []struct{ name, chain, item, want string }{
		{"a group", "every (read = Reads and send = Sends)", "read.n > 1", "a logical and group" + notBuilt},
		{"an absence", readThenSend + " and not Approvals[granted] for 3 min", "read.n > 1", "a timed absence" + notBuilt},
		{"a text operator in a condition", "every read = Reads -> send = Sends[file has_ci 'key']", "read.n > 1",
			"a text operator" + notBuilt},
		{"a text operator in the select", readThenSend, "send.file contains_cs 'key'", "a text operator" + notBuilt},
		{"a group written after an absence", "every read = Reads and not Approvals for 3 min -> (send = Sends and again = Reads)",
			"read.n > 1", "a logical and group" + notBuilt},
		{"an absence written after a text operator", "every read = Reads[file has_ci 'key'] and not Approvals for 3 min",
			"read.n > 1", "a timed absence" + notBuilt},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			app := checkedPattern(t, c.chain, c.item)
			assertPatternRefused(t, app, c.want, true)
		})
	}
	t.Run("a model the validator never saw", uncheckedPatterns)
	t.Run("a plain rule's text operator", func(t *testing.T) {
		t.Parallel()
		src, err := os.ReadFile("../../docs/language/examples/05-text-operators.cep")
		if err != nil {
			t.Fatal(err)
		}
		res, err := parser.Parse("05-text-operators.cep", string(src))
		if err != nil {
			t.Fatal(err)
		}
		app, _ := validate.Check(res.App, validate.Options{})
		const want = "plan: rule SuspiciousPromptText: a text operator" + notBuilt
		if _, err := Build(app); err == nil || err.Error() != want {
			t.Errorf("Build: %v; want %q", err, want)
		}
	})
	t.Run("a rule it accepts", acceptedPattern)
	t.Run("a configuration for each body", separateConfigurations)
}

// assertPatternRefused fails unless patternRule refuses app's rule with exactly the text want, and as something this
// release cannot run yet only when notBuilt says so.
func assertPatternRefused(t *testing.T, app *model.App, want string, notBuilt bool) {
	t.Helper()
	p, ids := planStreams(t, app)
	r, err := patternRule(app, p, ids, &app.Rules[0])
	if err == nil {
		t.Fatalf("patternRule accepted it, want %q", want)
	}
	if err.Error() != want {
		t.Errorf("patternRule: %q, want %q", err, want)
	}
	if errors.Is(err, ErrUnsupported) != notBuilt {
		t.Errorf("errors.Is(err, ErrUnsupported) = %v, want %v", !notBuilt, notBuilt)
	}
	if !reflect.DeepEqual(r, Rule{}) {
		t.Errorf("a refused rule is described as %+v, want nothing", r)
	}
}

// uncheckedPatterns plants, in a model the validator accepted, faults only a model it never saw can have. Those a
// matcher's configuration shows are what pattern.Check refuses: an error here, never a panic when a shard starts.
func uncheckedPatterns(t *testing.T) {
	t.Parallel()
	attrOf := func(step, name string) model.Expr {
		return model.Expr{Kind: model.ExprAttr, Qualifier: step, Name: name}
	}
	for _, c := range []struct {
		name  string
		plant func(r *model.Rule)
		want  string
	}{
		{"no time for the match", func(r *model.Rule) { r.Body.Pattern.Within.Ms = 0 },
			"pattern: Within is 0 ms, want more than 0"},
		{"no element", func(r *model.Rule) {
			r.Body.Pattern.Elements, r.Select = nil, []model.SelectItem{
				{Expr: model.Expr{Kind: model.ExprLiteral, Lit: model.Literal{Kind: model.LitString, Str: "a"}}, As: "agent"},
				{Expr: model.Expr{Kind: model.ExprLiteral, Lit: model.Literal{Kind: model.LitBool}}, As: "flag"}}
		},
			"pattern: no Steps: a match needs at least one"},
		{"a condition that is a text", func(r *model.Rule) { r.Body.Pattern.Elements[1].Steps[0].Source.Filter = attrOf("", "file") },
			"pattern: Steps[1].Filter has type string, want bool"},
		{"a condition on an attribute nobody declared", func(r *model.Rule) {
			r.Body.Pattern.Elements[1].Steps[0].Source.Filter = attrOf("read", "nope")
		}, "E-NAME-001: unknown attribute read.nope"},
		{"a condition on a later step", func(r *model.Rule) { r.Body.Pattern.Elements[0].Steps[0].Source.Filter = attrOf("send", "file") },
			"E-NAME-001: unknown attribute send.file"},
		{"a bare name in the select", func(r *model.Rule) { r.Select[0].Expr = attrOf("", "agent") },
			"E-NAME-001: unknown attribute agent"},
		{"two steps of one name", func(r *model.Rule) { r.Body.Pattern.Elements[1].Steps[0].Name = "read" },
			"two steps are named read (E-PAT-006; Build is given only a checked model)"},
		{"a step of an unknown stream", func(r *model.Rule) { r.Body.Pattern.Elements[0].Steps[0].Source.Stream = "Nope" },
			"unknown stream Nope (Build is given only a checked model)"},
		{"an unknown target", func(r *model.Rule) { r.InsertInto = "Nope" },
			"unknown stream Nope (Build is given only a checked model)"},
		{"an attribute of the target nothing gives", func(r *model.Rule) { r.Select = r.Select[:1] },
			"Alerts.flag is bound by no select item (Build is given only a checked model)"},
		{"a stream without a key", func(r *model.Rule) { r.Partition.Keys = r.Partition.Keys[:1] },
			"1 of the rule's 2 streams have a partition key (E-PART-002; Build is given only a checked model)"},
	} {
		app := checkedPattern(t, readThenSend, "read.n > 1")
		c.plant(&app.Rules[0])
		t.Run(c.name, func(t *testing.T) { assertPatternRefused(t, app, c.want, false) })
	}
}

// acceptedPattern: a rule that is accepted has its events released in the order of their dates, one input for each
// stream it reads, in declared order and with its own key column, and a matcher's configuration read off the text.
func acceptedPattern(t *testing.T) {
	t.Parallel()
	app := checkedPattern(t, "once send = Sends -> read = Reads[n > 1] -> again = Sends[file == read.file]", "read.n > 1")
	p, ids := planStreams(t, app)
	r, err := patternRule(app, p, ids, &app.Rules[0])
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "SendAfterRead" || r.Target != 3 || r.OnArrival {
		t.Errorf("name %q, target %d, on arrival %v; want SendAfterRead, 3 (Alerts), false", r.Name, r.Target, r.OnArrival)
	}
	want := ruleKey{inputs: []int{0, 2}, attrs: [][]int{{0}, {2}}, types: []event.Type{event.TString}, ttl: 15 * 60_000}
	if got := ruleKeyOf(r); !reflect.DeepEqual(got, want) {
		t.Errorf("inputs, attributes, types, ttl = %v; want %v", got, want)
	}
	assertConfig(t, app, pattern.Config{Within: 5 * 60_000, Once: true, Slots: 3,
		Steps: []pattern.Step{{Stream: 2, Slot: 0}, {Stream: 0, Slot: 1}, {Stream: 2, Slot: 2}}}, "Steps[1] Steps[2]")
}

// separateConfigurations: every body has conditions and select expressions compiled for it alone, since an expression may
// keep memory from one evaluation to the next and each shard has its own body.
func separateConfigurations(t *testing.T) {
	t.Parallel()
	app := checkedPattern(t, readThenSend, "read.n > 1")
	p, ids := planStreams(t, app)
	spec, err := newPatternSpec(app, p, ids, &app.Rules[0])
	if err != nil {
		t.Fatal(err)
	}
	one, oneBody, err := spec.compile()
	if err != nil {
		t.Fatal(err)
	}
	other, otherBody, err := spec.compile()
	if err != nil {
		t.Fatal(err)
	}
	if &one.Steps[0] == &other.Steps[0] {
		t.Error("two configurations share their steps")
	}
	for i := range one.Steps {
		if one.Steps[i].Filter == other.Steps[i].Filter {
			t.Errorf("two configurations share the condition of step %d", i)
		}
	}
	for i := range oneBody.sel {
		if oneBody.sel[i].e == otherBody.sel[i].e {
			t.Errorf("two bodies share the expression of select item %d", i)
		}
	}
}

// TestPatternSpecGivesAnAbsenceItsTimeAndItsPlaceInTheWrittenOrder: an absence is no step, and one that stands between
// two steps takes the slot between theirs, as in the scope their conditions are compiled with.
func TestPatternSpecGivesAnAbsenceItsTimeAndItsPlaceInTheWrittenOrder(t *testing.T) {
	t.Parallel()
	app := checkedPattern(t, "every read = Reads and not Approvals[granted] for 3 min -> send = Sends[file == read.file]"+
		" and not Approvals for 4 min", "read.n > 1")
	assertConfig(t, app, pattern.Config{Within: 5 * 60_000, Slots: 4,
		Steps:    []pattern.Step{{Stream: 0, Slot: 0}, {Stream: 2, Slot: 2}},
		Absences: []pattern.Absence{{Stream: 1, Slot: 1, For: 3 * 60_000}, {Stream: 1, Slot: 3, For: 4 * 60_000}},
	}, "Steps[1] Absences[0]")
}

// assertConfig compares the configuration app's rule gives a matcher with want, whose conditions are left out:
// filtered names the elements that have one.
func assertConfig(t *testing.T, app *model.App, want pattern.Config, filtered string) {
	t.Helper()
	p, ids := planStreams(t, app)
	spec, err := newPatternSpec(app, p, ids, &app.Rules[0])
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := spec.compile()
	if err != nil {
		t.Fatal(err)
	}
	var have []string
	for i := range cfg.Steps {
		if cfg.Steps[i].Filter != nil {
			have, cfg.Steps[i].Filter = append(have, "Steps["+strconv.Itoa(i)+"]"), nil
		}
	}
	for i := range cfg.Absences {
		if cfg.Absences[i].Filter != nil {
			have, cfg.Absences[i].Filter = append(have, "Absences["+strconv.Itoa(i)+"]"), nil
		}
	}
	if got := strings.Join(have, " "); got != filtered {
		t.Errorf("conditions on %q, want on %q", got, filtered)
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("the configuration without its conditions is\n%+v\nwant\n%+v", cfg, want)
	}
}

// TestPatternBodyOfARecipeThatStopsCompilingPanics: Build has compiled the same recipe before any shard asks for a
// body, so a failure there is a fault in the engine: it names the rule and never gives a body that matches nothing.
func TestPatternBodyOfARecipeThatStopsCompilingPanics(t *testing.T) {
	t.Parallel()
	app := checkedPattern(t, readThenSend, "read.n > 1")
	p, ids := planStreams(t, app)
	spec, err := newPatternSpec(app, p, ids, &app.Rules[0])
	if err != nil {
		t.Fatal(err)
	}
	spec.within = 0
	defer func() {
		const want = "plan: rule SendAfterRead: a pattern Build accepted failed to compile again: pattern: Within is 0 ms, " +
			"want more than 0"
		if got := recover(); got != want {
			t.Errorf("NewBody panicked with %v, want %q", got, want)
		}
	}()
	newPatternBody(spec, "SendAfterRead")(func(event.Event) {})
}
