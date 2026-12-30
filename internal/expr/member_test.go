package expr_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/model"
	"github.com/vorsar/cep/internal/table"
)

// ---- membership (SEMANTICS §1.1, §4; SPEC §5.6) ----

// mScope: one event (slot 0) whose attributes are h, g (string), p (int), fl (float), hn (nullable string), bo (bool),
// tm (timestamp), du (duration); and six single-key tables, one per key type, whose ids are their positions.
type mScope struct{}

var mAttrs = []struct {
	name string
	typ  event.Type
}{
	{"h", event.TString}, {"g", event.TString}, {"p", event.TInt}, {"fl", event.TFloat},
	{"hn", event.TString}, {"bo", event.TBool}, {"tm", event.TTimestamp}, {"du", event.TDuration},
}

var membershipTables = []struct {
	name string
	key  event.Type
}{
	{"Hosts", event.TString}, {"Ports", event.TInt}, {"Scores", event.TFloat},
	{"Flags", event.TBool}, {"Times", event.TTimestamp}, {"Spans", event.TDuration},
}

func (mScope) Attr(q, n string) (int, int, event.Type, bool) {
	if q != "" {
		return 0, 0, event.TInvalid, false
	}
	for i, a := range mAttrs {
		if a.name == n {
			return 0, i, a.typ, true
		}
	}
	return 0, 0, event.TInvalid, false
}

func (mScope) Capture(string) (int, bool) { return 0, false }

func (mScope) Schema(int) event.Schema {
	attrs := make([]event.Attr, len(mAttrs))
	for i, a := range mAttrs {
		attrs[i] = event.Attr{Name: a.name, Type: a.typ, Optional: a.name == "hn"}
	}
	sch, err := event.NewSchema("Connections", attrs, event.ArrivalTime)
	if err != nil {
		return event.Schema{}
	}
	return sch
}

func (mScope) Bare() (int, bool) { return 0, true }

func (mScope) Table(name string) (int, event.Type, bool) {
	for id, tb := range membershipTables {
		if tb.name == name {
			return id, tb.key, true
		}
	}
	return 0, event.TInvalid, false
}

// pinned is a row pinned to its snapshots, as the runtime's row is. onValue, when set,
// runs inside every Value call: the test's way to write a table in the middle of one evaluation.
type pinned struct {
	vals    []event.Value
	tables  []*table.Version
	onValue func()
}

func (r *pinned) Value(slot, attr int) event.Value {
	if r.onValue != nil {
		r.onValue()
	}
	return r.vals[attr]
}

func (r *pinned) Invisibles(int) bool { return false }

func (r *pinned) Event(int) event.Event { return event.Event{Values: r.vals} }

func (r *pinned) Table(id int) *table.Version {
	if id < 0 || id >= len(r.tables) {
		return nil
	}
	return r.tables[id]
}

// membershipValues: h "db1", g "DB1", p 7, fl -0.0, hn null, bo false, tm 1000, du 1.
func membershipValues() []event.Value {
	return []event.Value{
		{Kind: event.TString, Str: "db1"}, {Kind: event.TString, Str: "DB1"}, {Kind: event.TInt, I: 7},
		{Kind: event.TFloat, F: math.Copysign(0, -1)}, {Kind: event.TString, Null: true}, {Kind: event.TBool, B: false},
		{Kind: event.TTimestamp, T: 1000}, {Kind: event.TDuration, D: 1},
	}
}

func buildMembership(t *testing.T, node model.Expr) expr.Expr {
	t.Helper()
	e, err := expr.Build(node, mScope{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return e
}

func buildSingleKeyTable(t *testing.T, name string, key event.Type, keys ...event.Value) *table.Table {
	t.Helper()
	tb, err := table.New(name, []event.Attr{{Name: "k", Type: key}}, []string{"k"})
	if err != nil {
		t.Fatal(err)
	}
	rows := make([][]event.Value, len(keys))
	for i, k := range keys {
		rows[i] = []event.Value{k}
	}
	if err := tb.Upsert(rows); err != nil {
		t.Fatal(err)
	}
	return tb
}

// membershipSnapshots builds the six tables: Hosts {"db1", "abc"}, Ports {7, 443}, Scores {0.0, 1.5}, Flags {true},
// Times {1000}, Spans {60000}; it returns their current snapshots by id.
func membershipSnapshots(t *testing.T) []*table.Version {
	t.Helper()
	str := func(s string) event.Value { return event.Value{Kind: event.TString, Str: s} }
	return []*table.Version{
		buildSingleKeyTable(t, "Hosts", event.TString, str("db1"), str("abc")).CurrentVersion(),
		buildSingleKeyTable(t, "Ports", event.TInt, event.Value{Kind: event.TInt, I: 7}, event.Value{Kind: event.TInt, I: 443}).CurrentVersion(),
		buildSingleKeyTable(t, "Scores", event.TFloat, event.Value{Kind: event.TFloat, F: 0}, event.Value{Kind: event.TFloat, F: 1.5}).CurrentVersion(),
		buildSingleKeyTable(t, "Flags", event.TBool, event.Value{Kind: event.TBool, B: true}).CurrentVersion(),
		buildSingleKeyTable(t, "Times", event.TTimestamp, event.Value{Kind: event.TTimestamp, T: 1000}).CurrentVersion(),
		buildSingleKeyTable(t, "Spans", event.TDuration, event.Value{Kind: event.TDuration, D: 60_000}).CurrentVersion(),
	}
}

func wantBool(t *testing.T, e expr.Expr, r expr.Row, want bool, what string) {
	t.Helper()
	v, err := e.Eval(r)
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if v.Kind != event.TBool || v.Null || v.B != want {
		t.Fatalf("%s = %+v, want %v", what, v, want)
	}
}

// TestMembership: `in` is Has on the row's snapshot of the table, per key type; `not in` is its negation; a null
// operand is false for both.
func TestMembership(t *testing.T) {
	r := &pinned{vals: membershipValues(), tables: membershipSnapshots(t)}
	cases := []struct {
		name string
		node model.Expr
		want bool
	}{
		{"a string hit", in(attrRef("h"), "Hosts", false), true},
		{"a string hit, negated", in(attrRef("h"), "Hosts", true), false},
		{"strings are byte-exact: DB1 misses", in(attrRef("g"), "Hosts", false), false},
		{"a string miss, negated", in(attrRef("g"), "Hosts", true), true},
		{"a literal operand", in(lit("abc"), "Hosts", false), true},
		{"an int hit", in(attrRef("p"), "Ports", false), true},
		{"an int miss", in(lit(8080), "Ports", false), false},
		{"-0.0 finds the 0.0 key", in(attrRef("fl"), "Scores", false), true},
		{"a float miss, negated", in(lit(2.5), "Scores", true), true},
		{"a bool miss", in(attrRef("bo"), "Flags", false), false},
		{"a bool miss, negated", in(attrRef("bo"), "Flags", true), true},
		{"a timestamp hit", in(attrRef("tm"), "Times", false), true},
		{"a duration miss", in(attrRef("du"), "Spans", false), false},
		{"null: in is false", in(attrRef("hn"), "Hosts", false), false},
		{"null: not in is false", in(attrRef("hn"), "Hosts", true), false},
		{"not over in is pure negation", not(in(attrRef("h"), "Hosts", false)), false},
		{"membership inside and", and(in(attrRef("h"), "Hosts", false), in(attrRef("p"), "Ports", true)), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wantBool(t, buildMembership(t, c.node), r, c.want, c.name)
		})
	}
}

// TestMembershipNilSnapshot: a row with no snapshot for the table is a wiring fault and a RuntimeError, never an
// empty table.
func TestMembershipNilSnapshot(t *testing.T) {
	snaps := membershipSnapshots(t)
	for name, r := range map[string]*pinned{
		"no snapshots at all":          {vals: membershipValues()},
		"a nil snapshot for Hosts":     {vals: membershipValues(), tables: append([]*table.Version{nil}, snaps[1:]...)},
		"snapshots for other ids only": {vals: membershipValues(), tables: []*table.Version{}},
	} {
		for _, negated := range []bool{false, true} {
			v, err := buildMembership(t, in(attrRef("h"), "Hosts", negated)).Eval(r)
			var re *expr.RuntimeError
			if !errors.As(err, &re) {
				t.Errorf("%s, negated %v: want a RuntimeError, got %+v, %v", name, negated, v, err)
			}
		}
	}
	// The other table's snapshot is still read.
	r := &pinned{vals: membershipValues(), tables: append([]*table.Version{nil}, snaps[1:]...)}
	wantBool(t, buildMembership(t, in(attrRef("p"), "Ports", false)), r, true, "p in Ports beside a nil Hosts")
}

// TestMembershipOperandError: the operand's runtime error comes out as is.
func TestMembershipOperandError(t *testing.T) {
	r := &pinned{vals: membershipValues(), tables: membershipSnapshots(t)}
	bad := call("cast", lit("x"), lit("int")) // cast: "x" is not an int
	_, want := buildMembership(t, bad).Eval(r)
	for _, negated := range []bool{false, true} {
		_, err := buildMembership(t, in(bad, "Ports", negated)).Eval(r)
		var re *expr.RuntimeError
		if !errors.As(err, &re) || !strings.HasPrefix(re.Error(), "cast: ") || err.Error() != want.Error() {
			t.Fatalf("negated %v: want the cast's RuntimeError %v, got %v", negated, want, err)
		}
	}
}

// TestMembershipSnapshot: a row pinned to a Version keeps that Version's answers for `in` and `not in` while the table
// moves on: when the write happens inside the row's own Value call in the middle of one evaluation, and when it happens
// between two evaluations. Each write starts while the pinned Version is the table's current one, so a table that
// changed its current Version in place would show it. A row pinned to the new CurrentVersion() reads the new state.
func TestMembershipSnapshot(t *testing.T) {
	str := func(s string) event.Value { return event.Value{Kind: event.TString, Str: s} }
	hosts := buildSingleKeyTable(t, "Hosts", event.TString, str("a"))
	v1 := hosts.CurrentVersion()
	pin := func(v *table.Version) []*table.Version {
		snaps := membershipSnapshots(t)
		snaps[0] = v
		return snaps
	}

	vals := membershipValues()
	vals[0] = str("b") // h: absent from v1, added below
	vals[1] = str("a") // g: present in v1, deleted below
	r1 := &pinned{vals: vals, tables: pin(v1)}

	hIn, hNotIn := buildMembership(t, in(attrRef("h"), "Hosts", false)), buildMembership(t, in(attrRef("h"), "Hosts", true))
	gIn, gNotIn := buildMembership(t, in(attrRef("g"), "Hosts", false)), buildMembership(t, in(attrRef("g"), "Hosts", true))
	// (h not in Hosts) and (g in Hosts): true under v1, false once b is in or a is out.
	both := buildMembership(t, and(in(attrRef("h"), "Hosts", true), in(attrRef("g"), "Hosts", false)))
	// (h in Hosts) or (g not in Hosts): false under v1, true once b is in or a is out.
	either := buildMembership(t, or(in(attrRef("h"), "Hosts", false), in(attrRef("g"), "Hosts", true)))
	v1Answers := func(r expr.Row, when string) {
		t.Helper()
		wantBool(t, hIn, r, false, when+": h in Hosts")
		wantBool(t, hNotIn, r, true, when+": h not in Hosts")
		wantBool(t, gIn, r, true, when+": g in Hosts")
		wantBool(t, gNotIn, r, false, when+": g not in Hosts")
		wantBool(t, both, r, true, when+": (h not in Hosts) and (g in Hosts)")
		wantBool(t, either, r, false, when+": (h in Hosts) or (g not in Hosts)")
	}
	v1Answers(r1, "v1, before any write")
	if hosts.CurrentVersion() != v1 {
		t.Fatal("evaluating published a Version")
	}

	// Mid-evaluation: v1 is current when the first read of an attribute deletes a and the second upserts b. The
	// evaluation reads the table after each write; every answer is still v1's.
	writes := 0
	r1.onValue = func() {
		writes++
		var err error
		switch writes {
		case 1:
			err = hosts.Delete([][]event.Value{{str("a")}})
		case 2:
			err = hosts.Upsert([][]event.Value{{str("b")}})
		}
		if err != nil {
			t.Errorf("the write inside Value: %v", err)
		}
	}
	wantBool(t, both, r1, true, "(h not in Hosts) and (g in Hosts), written mid-evaluation")
	if writes != 2 {
		t.Fatalf("the evaluation read %d attributes, want 2: the mid-evaluation writes did not both happen", writes)
	}
	r1.onValue = nil
	v1Answers(r1, "the row pinned to v1, after the mid-evaluation writes")
	if v1.Len() != 1 || !v1.Has(str("a")) || v1.Has(str("b")) {
		t.Fatalf("v1 changed: Len %d", v1.Len())
	}

	// Between evaluations: pin a row to the current Version v2 (b in, a out), then write a back and remove b.
	v2 := hosts.CurrentVersion()
	if v2 == v1 || !v2.Has(str("b")) || v2.Has(str("a")) {
		t.Fatal("the table's current snapshot does not hold the mid-evaluation writes")
	}
	r2 := &pinned{vals: vals, tables: pin(v2)}
	v2Answers := func(r expr.Row, when string) {
		t.Helper()
		wantBool(t, hIn, r, true, when+": h in Hosts")
		wantBool(t, hNotIn, r, false, when+": h not in Hosts")
		wantBool(t, gIn, r, false, when+": g in Hosts")
		wantBool(t, gNotIn, r, true, when+": g not in Hosts")
		wantBool(t, both, r, false, when+": (h not in Hosts) and (g in Hosts)")
		wantBool(t, either, r, true, when+": (h in Hosts) or (g not in Hosts)")
	}
	v2Answers(r2, "v2")
	if err := hosts.Upsert([][]event.Value{{str("a")}, {str("c")}}); err != nil {
		t.Fatal(err)
	}
	if err := hosts.Delete([][]event.Value{{str("b")}}); err != nil {
		t.Fatal(err)
	}
	v2Answers(r2, "the row pinned to v2, after later writes")
	v1Answers(r1, "the row pinned to v1, after every write")

	// The next evaluation, pinned to the table's new snapshot v3 (a and c in, b out), sees the writes.
	v3 := hosts.CurrentVersion()
	if v3 == v2 || v3.Len() != 2 {
		t.Fatalf("v3: Len %d", v3.Len())
	}
	v1Answers(&pinned{vals: vals, tables: pin(v3)}, "a row pinned to v3 (the same membership as v1)")
}

// TestMembershipNullAndOperandErrorComeBeforeAMissingSnapshot: membership's order of checks. A null operand is false
// for in and not in even when the row has no snapshot of the table (null comes before the nil-snapshot check); an
// operand error beats a nil snapshot.
func TestMembershipNullAndOperandErrorComeBeforeAMissingSnapshot(t *testing.T) {
	noSnap := &pinned{vals: membershipValues()}
	for _, negated := range []bool{false, true} {
		v, err := buildMembership(t, in(attrRef("hn"), "Hosts", negated)).Eval(noSnap)
		if err != nil || v.Null || v.Kind != event.TBool || v.B {
			t.Errorf("null operand, no snapshot, negated %v: got %+v, %v; want false", negated, v, err)
		}
		_, err = buildMembership(t, in(call("cast", lit("x"), lit("int")), "Ports", negated)).Eval(noSnap)
		var re *expr.RuntimeError
		if !errors.As(err, &re) || len(re.Error()) < 5 || re.Error()[:5] != "cast:" {
			t.Errorf("operand error, no snapshot, negated %v: got %v; want the cast's error", negated, err)
		}
	}
}
