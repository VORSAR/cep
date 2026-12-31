package event

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Sources cited below:
//   r<n>           - NewSchema's rule n, in the order its doc checks them (r1 empty stream; r2 zero
//                    attributes; r3 empty attribute name; r4 duplicate name, case-sensitive; r5 Type
//                    TInvalid or above TObject; r6 timeAttr neither ArrivalTime nor a valid index; r7
//                    timeAttr naming a non-TTimestamp attribute)
//   NewSchema doc  - event.go's NewSchema comment: the rules above, its acceptances, its copy rule (it
//                    reads attrs and never writes it, and keeps its own copy), and its error contract: on
//                    error the zero Schema, and a message that names the offending attribute where one
//                    exists
//   ARCH §4        - ARCHITECTURE.md §4 and the note at its head, item 2 (private fields, the accessors,
//                    the rejections); "declaration order; index = attribute id used everywhere downstream"
//   grammar        - grammar.lark's attr_list: a stream declares at least one attribute
//   SPEC §2.1      - "Identifiers are case-sensitive"
//   SEM §1.1       - a null event timestamp is an event-level error, not a schema error
//
// Attribute names the error must contain start with "qz_", a token unlikely in any rule's wording,
// so a message cannot carry the name by accident.

// schemaInput is one NewSchema call's arguments.
type schemaInput struct {
	stream   string
	attrs    []Attr
	timeAttr int
}

// mustReject asserts NewSchema refuses in: a non-nil error, the zero Schema, the caller's slice
// untouched, and, when mention is not empty, an error message that contains it.
func mustReject(t *testing.T, in schemaInput, mention string) {
	t.Helper()
	before := slices.Clone(in.attrs)
	got, err := NewSchema(in.stream, in.attrs, in.timeAttr)
	if err == nil {
		t.Errorf("NewSchema(%q, %+v, %d) returned no error; want a rejection", in.stream, before, in.timeAttr)
	} else {
		if err.Error() == "" {
			t.Errorf("NewSchema(%q, %+v, %d): the error message is empty; want it to name the broken rule", in.stream, before, in.timeAttr)
		}
		if mention != "" && !strings.Contains(err.Error(), mention) {
			t.Errorf("NewSchema(%q, %+v, %d) error %q does not name the attribute %q", in.stream, before, in.timeAttr, err, mention)
		}
	}
	// NewSchema doc: on error the returned Schema is the zero Schema.
	if !reflect.DeepEqual(got, Schema{}) {
		t.Errorf("NewSchema(%q, %+v, %d) returned %#v with its error; want the zero Schema", in.stream, before, in.timeAttr, got)
	}
	// NewSchema doc's copy rule: NewSchema reads the caller's slice and never writes it.
	if !slices.Equal(in.attrs, before) {
		t.Errorf("NewSchema changed the caller's slice from %+v to %+v", before, in.attrs)
	}
}

// mustAccept asserts NewSchema accepts in and that every accessor reads it back: the stream name,
// the attribute count, each attribute in declaration order, and the time attribute.
func mustAccept(t *testing.T, in schemaInput) {
	t.Helper()
	before := slices.Clone(in.attrs)
	got, err := NewSchema(in.stream, in.attrs, in.timeAttr)
	if err != nil {
		t.Errorf("NewSchema(%q, %+v, %d) = error %q; want it accepted", in.stream, before, in.timeAttr, err)
		return
	}
	if got.Stream() != in.stream {
		t.Errorf("Stream() = %q; want %q", got.Stream(), in.stream)
	}
	if got.NumAttrs() != len(before) {
		t.Errorf("NumAttrs() = %d; want %d", got.NumAttrs(), len(before))
	}
	// ARCH §4: attributes keep declaration order; index = attribute id.
	for i := range min(got.NumAttrs(), len(before)) {
		if a := got.Attr(i); a != before[i] {
			t.Errorf("Attr(%d) = %+v; want %+v", i, a, before[i])
		}
	}
	if got.TimeAttr() != in.timeAttr {
		t.Errorf("TimeAttr() = %d; want %d", got.TimeAttr(), in.timeAttr)
	}
	// NewSchema doc's copy rule: NewSchema reads the caller's slice and never writes it.
	if !slices.Equal(in.attrs, before) {
		t.Errorf("NewSchema changed the caller's slice from %+v to %+v", before, in.attrs)
	}
}

// TestNewSchemaRejects pairs each rejection with a positive control that differs from it in one
// argument (or, inside attrs, in one attribute's one field), so a red row names the rule that fired.
func TestNewSchemaRejects(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		bad     schemaInput
		control schemaInput
		mention string // the offending attribute's name, or "" when there is none
	}{
		// ARCH §4: an empty stream name. Control: the stream named.
		{
			"empty stream name",
			schemaInput{"", []Attr{{Name: "ts", Type: TTimestamp}}, 0},
			schemaInput{"orders", []Attr{{Name: "ts", Type: TTimestamp}}, 0},
			"",
		},
		// grammar: zero attributes (nil). Control: one attribute.
		{
			"no attributes, a nil slice",
			schemaInput{"orders", nil, ArrivalTime},
			schemaInput{"orders", []Attr{{Name: "id", Type: TString}}, ArrivalTime},
			"",
		},
		// grammar: zero attributes (empty, not nil). Control: one attribute.
		{
			"no attributes, an empty slice",
			schemaInput{"orders", []Attr{}, ArrivalTime},
			schemaInput{"orders", []Attr{{Name: "id", Type: TString}}, ArrivalTime},
			"",
		},
		// The only attribute has an empty name. Control: it is named.
		{
			"empty attribute name, the only attribute",
			schemaInput{"orders", []Attr{{Name: "", Type: TInt}}, ArrivalTime},
			schemaInput{"orders", []Attr{{Name: "id", Type: TInt}}, ArrivalTime},
			"",
		},
		// An empty name after a valid one (every attribute is checked, not the first).
		{
			"empty attribute name, the second attribute",
			schemaInput{"orders", []Attr{{Name: "id", Type: TInt}, {Name: "", Type: TString}}, ArrivalTime},
			schemaInput{"orders", []Attr{{Name: "id", Type: TInt}, {Name: "label", Type: TString}}, ArrivalTime},
			"",
		},
		// Adjacent duplicates of different types. Control: the second renamed.
		{
			"duplicate attribute name, adjacent",
			schemaInput{"orders", []Attr{{Name: "qz_dup", Type: TInt}, {Name: "qz_dup", Type: TFloat}}, ArrivalTime},
			schemaInput{"orders", []Attr{{Name: "qz_dup", Type: TInt}, {Name: "qz_other", Type: TFloat}}, ArrivalTime},
			"qz_dup",
		},
		// Duplicates that are not neighbours (a neighbour-only check misses them).
		{
			"duplicate attribute name, not adjacent",
			schemaInput{"orders", []Attr{{Name: "qz_dup", Type: TInt}, {Name: "mid", Type: TString}, {Name: "qz_dup", Type: TInt}}, ArrivalTime},
			schemaInput{"orders", []Attr{{Name: "qz_dup", Type: TInt}, {Name: "mid", Type: TString}, {Name: "qz_other", Type: TInt}}, ArrivalTime},
			"qz_dup",
		},
		// Duplicates that differ only in Optional (the name alone decides, not the whole Attr).
		{
			"duplicate attribute name, one of the two optional",
			schemaInput{"orders", []Attr{{Name: "qz_dup", Type: TInt}, {Name: "qz_dup", Type: TInt, Optional: true}}, ArrivalTime},
			schemaInput{"orders", []Attr{{Name: "qz_dup", Type: TInt}, {Name: "qz_other", Type: TInt, Optional: true}}, ArrivalTime},
			"qz_dup",
		},
		// A duplicate of the time attribute.
		{
			"duplicate attribute name, the time attribute's",
			schemaInput{"orders", []Attr{{Name: "qz_dup", Type: TTimestamp}, {Name: "qz_dup", Type: TTimestamp}}, 0},
			schemaInput{"orders", []Attr{{Name: "qz_dup", Type: TTimestamp}, {Name: "qz_other", Type: TTimestamp}}, 0},
			"qz_dup",
		},
		// TInvalid is never a declared type. Control: TString, the lowest valid Type.
		{
			"invalid attribute type, TInvalid",
			schemaInput{"orders", []Attr{{Name: "qz_kind", Type: TInvalid}}, ArrivalTime},
			schemaInput{"orders", []Attr{{Name: "qz_kind", Type: TString}}, ArrivalTime},
			"qz_kind",
		},
		// Type(8), one past TObject. Control: TObject, the highest valid Type
		// (catches a range test written as ">= TObject").
		{
			"invalid attribute type, Type(8)",
			schemaInput{"orders", []Attr{{Name: "qz_kind", Type: Type(8)}}, ArrivalTime},
			schemaInput{"orders", []Attr{{Name: "qz_kind", Type: TObject}}, ArrivalTime},
			"qz_kind",
		},
		// Type(255), the largest uint8. Control: TObject.
		{
			"invalid attribute type, Type(255)",
			schemaInput{"orders", []Attr{{Name: "qz_kind", Type: Type(255)}}, ArrivalTime},
			schemaInput{"orders", []Attr{{Name: "qz_kind", Type: TObject}}, ArrivalTime},
			"qz_kind",
		},
		// An invalid type after a valid time attribute (every attribute is checked).
		{
			"invalid attribute type, TInvalid on the second attribute",
			schemaInput{"orders", []Attr{{Name: "ts", Type: TTimestamp}, {Name: "qz_kind", Type: TInvalid}}, 0},
			schemaInput{"orders", []Attr{{Name: "ts", Type: TTimestamp}, {Name: "qz_kind", Type: TBool}}, 0},
			"qz_kind",
		},
		// timeAttr == len(attrs), one past the end. Control: index 0.
		{
			"time attribute index out of range, one past the end",
			schemaInput{"orders", []Attr{{Name: "ts", Type: TTimestamp}}, 1},
			schemaInput{"orders", []Attr{{Name: "ts", Type: TTimestamp}}, 0},
			"",
		},
		// One past the end of two attributes (catches "> len" written for ">= len").
		{
			"time attribute index out of range, one past the end of two",
			schemaInput{"orders", []Attr{{Name: "id", Type: TString}, {Name: "ts", Type: TTimestamp}}, 2},
			schemaInput{"orders", []Attr{{Name: "id", Type: TString}, {Name: "ts", Type: TTimestamp}}, 1},
			"",
		},
		// -2, the first negative that is not ArrivalTime. Control: ArrivalTime.
		{
			"time attribute index out of range, -2",
			schemaInput{"orders", []Attr{{Name: "ts", Type: TTimestamp}}, -2},
			schemaInput{"orders", []Attr{{Name: "ts", Type: TTimestamp}}, ArrivalTime},
			"",
		},
		// The largest int. Control: index 0.
		{
			"time attribute index out of range, MaxInt",
			schemaInput{"orders", []Attr{{Name: "ts", Type: TTimestamp}}, math.MaxInt},
			schemaInput{"orders", []Attr{{Name: "ts", Type: TTimestamp}}, 0},
			"",
		},
		// The smallest int. Control: ArrivalTime.
		{
			"time attribute index out of range, MinInt",
			schemaInput{"orders", []Attr{{Name: "ts", Type: TTimestamp}}, math.MinInt},
			schemaInput{"orders", []Attr{{Name: "ts", Type: TTimestamp}}, ArrivalTime},
			"",
		},
		// The time attribute is a string. Control: it is a timestamp.
		{
			"time attribute not a timestamp, a string",
			schemaInput{"orders", []Attr{{Name: "qz_when", Type: TString}}, 0},
			schemaInput{"orders", []Attr{{Name: "qz_when", Type: TTimestamp}}, 0},
			"qz_when",
		},
		// The time attribute is an int (epoch millis are still not a timestamp).
		{
			"time attribute not a timestamp, an int",
			schemaInput{"orders", []Attr{{Name: "qz_when", Type: TInt}}, 0},
			schemaInput{"orders", []Attr{{Name: "qz_when", Type: TTimestamp}}, 0},
			"qz_when",
		},
		// The time attribute is a float.
		{
			"time attribute not a timestamp, a float",
			schemaInput{"orders", []Attr{{Name: "qz_when", Type: TFloat}}, 0},
			schemaInput{"orders", []Attr{{Name: "qz_when", Type: TTimestamp}}, 0},
			"qz_when",
		},
		// The time attribute is a bool.
		{
			"time attribute not a timestamp, a bool",
			schemaInput{"orders", []Attr{{Name: "qz_when", Type: TBool}}, 0},
			schemaInput{"orders", []Attr{{Name: "qz_when", Type: TTimestamp}}, 0},
			"qz_when",
		},
		// The time attribute is a duration (the time-like near miss).
		{
			"time attribute not a timestamp, a duration",
			schemaInput{"orders", []Attr{{Name: "qz_when", Type: TDuration}}, 0},
			schemaInput{"orders", []Attr{{Name: "qz_when", Type: TTimestamp}}, 0},
			"qz_when",
		},
		// The time attribute is an object.
		{
			"time attribute not a timestamp, an object",
			schemaInput{"orders", []Attr{{Name: "qz_when", Type: TObject}}, 0},
			schemaInput{"orders", []Attr{{Name: "qz_when", Type: TTimestamp}}, 0},
			"qz_when",
		},
		// timeAttr 1 names an int while attribute 0 is a timestamp (the rule reads
		// attrs[timeAttr], not attrs[0]). Control: timeAttr 0, the same attributes.
		{
			"time attribute not a timestamp, an int beside a timestamp",
			schemaInput{"orders", []Attr{{Name: "ts", Type: TTimestamp}, {Name: "qz_when", Type: TInt}}, 1},
			schemaInput{"orders", []Attr{{Name: "ts", Type: TTimestamp}, {Name: "qz_when", Type: TInt}}, 0},
			"qz_when",
		},
		// An int attribute is legal when the stream is `time arrival`. Control: ArrivalTime.
		{
			"time attribute not a timestamp, an int that arrival time allows",
			schemaInput{"orders", []Attr{{Name: "qz_when", Type: TInt}}, 0},
			schemaInput{"orders", []Attr{{Name: "qz_when", Type: TInt}}, ArrivalTime},
			"qz_when",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			mustReject(t, c.bad, c.mention)
			mustAccept(t, c.control)
		})
	}
}

// TestNewSchemaAccepts covers declarations NewSchema accepts: the acceptances its doc names and the valid side of
// each rule's edges.
func TestNewSchemaAccepts(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   schemaInput
	}{
		// The smallest declaration: one timestamp attribute, the event time.
		{"one timestamp, event time", schemaInput{"s", []Attr{{Name: "a", Type: TTimestamp}}, 0}},
		// One object attribute and arrival time; TObject is the highest valid Type.
		{"one object, arrival time", schemaInput{"s", []Attr{{Name: "a", Type: TObject}}, -1}},
		// r6: with ArrivalTime no attribute needs to be a timestamp.
		{"one int, ArrivalTime", schemaInput{"s", []Attr{{Name: "a", Type: TInt}}, ArrivalTime}},
		// NewSchema doc: an Optional time attribute is legal; SEM §1.1: a null timestamp is an event-level error.
		{"optional time attribute", schemaInput{"s", []Attr{{Name: "ts", Type: TTimestamp, Optional: true}}, 0}},
		// NewSchema doc: an Optional time attribute that is not the first attribute.
		{"optional time attribute, second", schemaInput{"s", []Attr{{Name: "id", Type: TString}, {Name: "ts", Type: TTimestamp, Optional: true}}, 1}},
		// r4; SPEC §2.1: "a" and "A" are distinct names.
		{"a and A coexist", schemaInput{"s", []Attr{{Name: "a", Type: TInt}, {Name: "A", Type: TInt}}, ArrivalTime}},
		// r4; SPEC §2.1: "a" and "A" of different types, the time attribute named by "A".
		{"a and A, A is the time attribute", schemaInput{"s", []Attr{{Name: "a", Type: TString}, {Name: "A", Type: TTimestamp}}, 1}},
		// SEM §1; r5: all seven declared types, in Type order, the time attribute at index 4.
		{"all seven types", schemaInput{"s", []Attr{
			{Name: "s", Type: TString},
			{Name: "i", Type: TInt},
			{Name: "f", Type: TFloat},
			{Name: "b", Type: TBool},
			{Name: "t", Type: TTimestamp},
			{Name: "d", Type: TDuration},
			{Name: "o", Type: TObject},
		}, 4}},
		// r7: two timestamps, the time attribute the last of them (index len-1).
		{"two timestamps, the last one", schemaInput{"s", []Attr{{Name: "created", Type: TTimestamp}, {Name: "seen", Type: TTimestamp}}, 1}},
		// ARCH §4 (Attr.Optional): optional non-time attributes beside a required time attribute.
		{"optional payload attributes", schemaInput{"s", []Attr{{Name: "ts", Type: TTimestamp}, {Name: "note", Type: TString, Optional: true}, {Name: "obj", Type: TObject, Optional: true}}, 0}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			mustAccept(t, c.in)
		})
	}
}

// TestNewSchemaErrorsNameTheirRule: NewSchema's doc gives each rule its own message, naming the rule it breaks,
// so no two of the seven rules can share one message. The wording itself is not pinned.
func TestNewSchemaErrorsNameTheirRule(t *testing.T) {
	t.Parallel()
	one := []Attr{{Name: "ts", Type: TTimestamp}}
	rules := []struct {
		rule string
		in   schemaInput
	}{
		{"r1 empty stream name", schemaInput{"", one, 0}},
		{"r2 zero attributes", schemaInput{"orders", nil, ArrivalTime}},
		{"r3 empty attribute name", schemaInput{"orders", []Attr{{Name: "", Type: TInt}}, ArrivalTime}},
		{"r4 duplicate name", schemaInput{"orders", []Attr{{Name: "id", Type: TInt}, {Name: "id", Type: TInt}}, ArrivalTime}},
		{"r5 invalid type", schemaInput{"orders", []Attr{{Name: "id", Type: TInvalid}}, ArrivalTime}},
		{"r6 time index out of range", schemaInput{"orders", one, 1}},
		{"r7 non-timestamp time attribute", schemaInput{"orders", []Attr{{Name: "id", Type: TInt}}, 0}},
	}
	byMessage := make(map[string]string)
	for _, r := range rules {
		_, err := NewSchema(r.in.stream, r.in.attrs, r.in.timeAttr)
		if err == nil {
			t.Errorf("%s: NewSchema(%q, %+v, %d) returned no error", r.rule, r.in.stream, r.in.attrs, r.in.timeAttr)
			continue
		}
		if other, ok := byMessage[err.Error()]; ok {
			t.Errorf("%s and %s share the error message %q; want each message to name its own rule", other, r.rule, err)
			continue
		}
		byMessage[err.Error()] = r.rule
	}
}

// TestNewSchemaCopiesAttrs: NewSchema keeps its own copy of attrs, so the caller mutating its slice
// afterwards changes nothing (NewSchema doc).
func TestNewSchemaCopiesAttrs(t *testing.T) {
	t.Parallel()
	attrs := []Attr{{Name: "id", Type: TString}, {Name: "ts", Type: TTimestamp}}
	s, err := NewSchema("orders", attrs, 1)
	if err != nil {
		t.Fatalf("NewSchema = error %q; want it accepted", err)
	}
	// Mutate every field of every element the caller passed in.
	attrs[0] = Attr{Name: "qz_mut", Type: TObject, Optional: true}
	attrs[1].Name = "id"
	attrs[1].Type = TInt
	attrs[1].Optional = true

	if s.NumAttrs() != 2 {
		t.Errorf("NumAttrs() = %d after the caller's mutation; want 2", s.NumAttrs())
	}
	if got, want := s.Attr(0), (Attr{Name: "id", Type: TString}); got != want {
		t.Errorf("Attr(0) = %+v after the caller's mutation; want %+v", got, want)
	}
	if got, want := s.Attr(1), (Attr{Name: "ts", Type: TTimestamp}); got != want {
		t.Errorf("Attr(1) = %+v after the caller's mutation; want %+v", got, want)
	}
	if s.TimeAttr() != 1 {
		t.Errorf("TimeAttr() = %d after the caller's mutation; want 1", s.TimeAttr())
	}
}

// panics reports whether f panics.
func panics(f func()) (did bool) {
	defer func() {
		if recover() != nil {
			did = true
		}
	}()
	f()
	return false
}

// TestSchemaAccessors: the four accessors on a schema NewSchema built.
func TestSchemaAccessors(t *testing.T) {
	t.Parallel()
	s, err := NewSchema("orders", []Attr{
		{Name: "id", Type: TString},
		{Name: "amount", Type: TFloat, Optional: true},
		{Name: "ts", Type: TTimestamp},
	}, 2)
	if err != nil {
		t.Fatalf("NewSchema = error %q; want it accepted", err)
	}
	// Stream, NumAttrs, TimeAttr read back the declaration.
	if s.Stream() != "orders" {
		t.Errorf("Stream() = %q; want %q", s.Stream(), "orders")
	}
	if s.NumAttrs() != 3 {
		t.Errorf("NumAttrs() = %d; want 3", s.NumAttrs())
	}
	if s.TimeAttr() != 2 {
		t.Errorf("TimeAttr() = %d; want 2", s.TimeAttr())
	}
	// ARCH §4: declaration order, index = attribute id.
	if got, want := s.Attr(1), (Attr{Name: "amount", Type: TFloat, Optional: true}); got != want {
		t.Errorf("Attr(1) = %+v; want %+v", got, want)
	}

	// Attr(i) returns a copy; changing it leaves the schema as declared.
	a := s.Attr(0)
	a.Name, a.Type, a.Optional = "qz_mut", TObject, true
	if got, want := s.Attr(0), (Attr{Name: "id", Type: TString}); got != want {
		t.Errorf("Attr(0) = %+v after changing a returned copy; want %+v", got, want)
	}

	// An out-of-range i panics like any slice index.
	for _, i := range []int{-1, 3} {
		if !panics(func() { s.Attr(i) }) {
			t.Errorf("Attr(%d) on a 3-attribute schema did not panic", i)
		}
	}
}

// TestTheZeroSchemaHasNoAttributes: the zero Schema{} has no attributes, so TimeAttr()'s 0 can never silently name a
// real attribute (Schema's doc).
func TestTheZeroSchemaHasNoAttributes(t *testing.T) {
	t.Parallel()
	var s Schema
	if s.NumAttrs() != 0 {
		t.Errorf("Schema{}.NumAttrs() = %d; want 0", s.NumAttrs())
	}
	if s.TimeAttr() != 0 {
		t.Errorf("Schema{}.TimeAttr() = %d; want 0", s.TimeAttr())
	}
	if !panics(func() { s.Attr(0) }) {
		t.Errorf("Schema{}.Attr(0) did not panic; the zero Schema has no attributes")
	}
}

// TestNewSchemaRefusesAStreamWithNoAttributes: NewSchema refuses an empty attribute list, and the zero Schema has no
// stream and no attributes, so a schema that names a stream always has attributes (playback's validateStreams relies
// on this).
func TestNewSchemaRefusesAStreamWithNoAttributes(t *testing.T) {
	t.Parallel()
	for _, attrs := range [][]Attr{nil, {}} {
		if s, err := NewSchema("S", attrs, ArrivalTime); err == nil {
			t.Errorf("event.NewSchema(%v attributes) = %+v, nil; want an error", len(attrs), s)
		}
	}
	var zero Schema
	if zero.Stream() != "" || zero.NumAttrs() != 0 {
		t.Errorf("the zero schema: stream %q, %d attributes; want \"\" and 0", zero.Stream(), zero.NumAttrs())
	}
}

// TestSchemaFieldsArePrivate: ARCH §4 and Schema's doc: its fields are private, so the only way to
// build a usable Schema is NewSchema.
func TestSchemaFieldsArePrivate(t *testing.T) {
	t.Parallel()
	typ := reflect.TypeFor[Schema]()
	for i := range typ.NumField() {
		if f := typ.Field(i); f.IsExported() {
			t.Errorf("Schema has the exported field %s; want every field private", f.Name)
		}
	}
}

// ruleSentinels holds each rule's sentinel, r1 at index 0 through r7 at index 6.
func ruleSentinels() []error {
	return []error{
		errEmptyStream, errNoAttrs, errEmptyAttrName, errDuplicateAttrName,
		errInvalidAttrType, errTimeAttrRange, errTimeAttrType,
	}
}

// rulesReported lists the rule numbers (1 to 7) whose sentinel err wraps, in rule order.
func rulesReported(err error) []int {
	var rules []int
	for i, s := range ruleSentinels() {
		if errors.Is(err, s) {
			rules = append(rules, i+1)
		}
	}
	return rules
}

// TestNewSchemaReportsTheBrokenRule: each input breaks exactly one rule, and NewSchema's error wraps
// that rule's sentinel and no other, so the message names the rule that fired, not a neighbour.
func TestNewSchemaReportsTheBrokenRule(t *testing.T) {
	t.Parallel()
	ts := []Attr{{Name: "ts", Type: TTimestamp}}
	cases := []struct {
		name    string
		in      schemaInput
		rule    int    // the broken rule's number, as rulesReported counts
		mention string // text the message must contain: the offending attribute, or "" for none
	}{
		{"empty stream name", schemaInput{"", ts, 0}, 1, ""},
		// Nil and empty are both zero attributes.
		{"no attributes, a nil slice", schemaInput{"orders", nil, ArrivalTime}, 2, ""},
		{"no attributes, an empty slice", schemaInput{"orders", []Attr{}, ArrivalTime}, 2, ""},
		// The attribute has no name, so the doc's "names the offending attribute" can only
		// mean its position.
		{"empty attribute name, the first attribute", schemaInput{"orders", []Attr{{Name: "", Type: TInt}}, ArrivalTime}, 3, "attribute 0"},
		{"empty attribute name, the second attribute", schemaInput{"orders", []Attr{{Name: "id", Type: TInt}, {Name: "", Type: TString}}, ArrivalTime}, 3, "attribute 1"},
		// The duplicate is named.
		{"duplicate attribute name, not adjacent", schemaInput{"orders", []Attr{{Name: "qz_dup", Type: TInt}, {Name: "mid", Type: TString}, {Name: "qz_dup", Type: TInt}}, ArrivalTime}, 4, "qz_dup"},
		// SPEC §2.1 (case-sensitive): only the exact repeat is a duplicate, and it is the one named.
		{"duplicate attribute name, after a case variant", schemaInput{"orders", []Attr{{Name: "qz_a", Type: TInt}, {Name: "QZ_A", Type: TInt}, {Name: "qz_a", Type: TInt}}, ArrivalTime}, 4, "qz_a"},
		// Both ends of the invalid range.
		{"invalid attribute type, TInvalid", schemaInput{"orders", []Attr{{Name: "qz_kind", Type: TInvalid}}, ArrivalTime}, 5, "qz_kind"},
		{"invalid attribute type, Type(8)", schemaInput{"orders", []Attr{{Name: "qz_kind", Type: Type(8)}}, ArrivalTime}, 5, "qz_kind"},
		// Past the end, and negatives that are not ArrivalTime.
		{"time attribute index out of range, one past the end", schemaInput{"orders", ts, 1}, 6, ""},
		{"time attribute index out of range, -2", schemaInput{"orders", ts, -2}, 6, ""},
		{"time attribute index out of range, MinInt", schemaInput{"orders", ts, math.MinInt}, 6, ""},
		// The time attribute is the duration, not the timestamp beside it.
		{"time attribute not a timestamp, a duration", schemaInput{"orders", []Attr{{Name: "ts", Type: TTimestamp}, {Name: "qz_when", Type: TDuration}}, 1}, 7, "qz_when"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewSchema(c.in.stream, c.in.attrs, c.in.timeAttr)
			if err == nil {
				t.Fatalf("NewSchema(%q, %+v, %d) returned no error; want r%d", c.in.stream, c.in.attrs, c.in.timeAttr, c.rule)
			}
			if got, want := rulesReported(err), []int{c.rule}; !slices.Equal(got, want) {
				t.Errorf("error %q reports rules %v; want exactly %v", err, got, want)
			}
			if c.mention != "" && !strings.Contains(err.Error(), c.mention) {
				t.Errorf("error %q does not contain %q", err, c.mention)
			}
		})
	}
}

// TestNewSchemaFirstBrokenRuleWins: when one declaration breaks several rules, NewSchema reports one
// error, the first broken rule in the NewSchema doc's order, so the same input always gets the same message.
func TestNewSchemaFirstBrokenRuleWins(t *testing.T) {
	t.Parallel()
	const dup = `event: invalid schema for stream "S": attribute 1 "x": duplicate attribute name, first declared as ` +
		`attribute 0 (names are case-sensitive)`
	cases := []struct {
		name string
		in   schemaInput
		rule int
		msg  string // the whole message; "" when not pinned
	}{
		// Breaks r1, r2 and r6: the stream name comes first.
		{"r1 before r2 and r6", schemaInput{"", nil, 5}, 1, ""},
		// Breaks r2 and r6 (index 0 of no attributes): the attribute count comes before the index.
		{"r2 before r6", schemaInput{"s", nil, 0}, 2, ""},
		// Breaks r3, r5 and r6 on one attribute: its name comes before its type and the index.
		{"r3 before r5 and r6", schemaInput{"s", []Attr{{Name: "", Type: TInvalid}}, 3}, 3, ""},
		// Breaks r4, r5 and r7 on attribute 1: its name comes before its type and the time attribute.
		{"r4 before r5 and r7", schemaInput{"s", []Attr{{Name: "a", Type: TInt}, {Name: "a", Type: TInvalid}}, 0}, 4, ""},
		// Breaks r5 on attribute 0 and r3 on attribute 1: declaration order comes before rule order.
		{"attribute 0's r5 before attribute 1's r3", schemaInput{"s", []Attr{{Name: "a", Type: TInvalid}, {Name: "", Type: TInt}}, ArrivalTime}, 5, ""},
		// Breaks r5 and r6: every attribute comes before the index.
		{"r5 before r6", schemaInput{"s", []Attr{{Name: "a", Type: TInt}, {Name: "b", Type: Type(9)}}, 7}, 5, ""},
		// Breaks r5 and r7 on the same attribute: its type comes before the time attribute's type.
		{"r5 before r7", schemaInput{"s", []Attr{{Name: "a", Type: TInvalid}}, 0}, 5, ""},
		// Breaks r4 and r6: every attribute comes before the index.
		{"r4 before r6", schemaInput{"s", []Attr{{Name: "a", Type: TTimestamp}, {Name: "a", Type: TTimestamp}}, 2}, 4, ""},
		// Breaks r4 and r7: the duplicate's whole message names where the name was first declared.
		{"r4 before r7, the whole message", schemaInput{"S", []Attr{{Name: "x", Type: TInt}, {Name: "x", Type: TInt}}, 0}, 4, dup},
		// Breaks r4 and r6: the same duplicate's whole message.
		{"r4 before r6, the whole message", schemaInput{"S", []Attr{{Name: "x", Type: TInt}, {Name: "x", Type: TInt}}, 5}, 4, dup},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := NewSchema(c.in.stream, c.in.attrs, c.in.timeAttr)
			if err == nil {
				t.Fatalf("NewSchema(%q, %+v, %d) returned no error; want r%d", c.in.stream, c.in.attrs, c.in.timeAttr, c.rule)
			}
			if rules, want := rulesReported(err), []int{c.rule}; !slices.Equal(rules, want) {
				t.Errorf("error %q reports rules %v; want exactly %v", err, rules, want)
			}
			if c.msg != "" && err.Error() != c.msg {
				t.Errorf("error %q; want %q", err, c.msg)
			}
			// NewSchema doc: on any error, the zero Schema.
			if !reflect.DeepEqual(got, Schema{}) {
				t.Errorf("NewSchema returned %#v with its error; want the zero Schema", got)
			}
		})
	}
}
