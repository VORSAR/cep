package plan

// How Build describes a pattern rule: what each name of its expressions resolves to, what is refused and with which
// text, and the rule it gives. Slots and indexes are counted by hand in the program text, and every message is written
// by hand.

import (
	"reflect"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/model"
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
