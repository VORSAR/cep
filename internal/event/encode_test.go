package event_test

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// The first and the last millisecond RFC 3339 can write.
const (
	firstWritableMs int64 = -62167219200000 // 0000-01-01T00:00:00.000Z
	lastWritableMs  int64 = 253402300799999 // 9999-12-31T23:59:59.999Z
)

func intOf(n int64) event.Value { return event.Value{Kind: event.TInt, I: n} }

// TestAppendValueWritesEachTypesCanonicalForm: one text per type, and null for a null of any type, whatever the fields
// a null leaves unread hold.
func TestAppendValueWritesEachTypesCanonicalForm(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		v    event.Value
		want string
	}{
		{"string", event.Value{Kind: event.TString, Str: "a b"}, `"a b"`},
		{"int", intOf(math.MinInt64), "-9223372036854775808"},
		{"float below a million", event.Value{Kind: event.TFloat, F: 123456}, "123456"},
		{"float from a million", event.Value{Kind: event.TFloat, F: 1e6}, "1e+06"},
		{"negative zero", event.Value{Kind: event.TFloat, F: math.Copysign(0, -1)}, "-0"},
		{"bool", event.Value{Kind: event.TBool, B: true}, "true"},
		{"timestamp", event.Value{Kind: event.TTimestamp, T: -1}, `"1969-12-31T23:59:59.999Z"`},
		{"leap day", event.Value{Kind: event.TTimestamp, T: 951782400000}, `"2000-02-29T00:00:00.000Z"`},
		{"first timestamp", event.Value{Kind: event.TTimestamp, T: firstWritableMs}, `"0000-01-01T00:00:00.000Z"`},
		{"last timestamp", event.Value{Kind: event.TTimestamp, T: lastWritableMs}, `"9999-12-31T23:59:59.999Z"`},
		{"duration in ms", event.Value{Kind: event.TDuration, D: 90000}, "90000"},
		{"object as stored", event.Value{Kind: event.TObject, Obj: `{"b":1.50,"a":"\u00e9"}`}, `{"b":1.50,"a":"\u00e9"}`},
		{"null over an unwritable float", event.Value{Kind: event.TFloat, Null: true, F: math.NaN()}, "null"},
		{"null over an unwritable time", event.Value{Kind: event.TTimestamp, Null: true, T: math.MaxInt64}, "null"},
	}
	for kind := event.TString; kind <= event.TObject; kind++ {
		cases = append(cases, struct {
			name string
			v    event.Value
			want string
		}{"null " + kind.String(), event.Value{Kind: kind, Null: true}, "null"})
	}
	for _, c := range cases {
		got, err := event.AppendValue([]byte("x="), c.v)
		if err != nil || string(got) != "x="+c.want {
			t.Errorf("%s: AppendValue = %q, %v; want %q", c.name, got, err, "x="+c.want)
		}
	}
}

// TestAppendStringEscapesWhatJSONNeedsAndNoMore: quotes, backslashes and the bytes below 0x20 are escaped, the short
// forms where JSON has one; so are U+2028 and U+2029. Every other rune is written raw, an invisible one too, so that
// what a payload hid stays in the text; a malformed byte becomes U+FFFD.
func TestAppendStringEscapesWhatJSONNeedsAndNoMore(t *testing.T) {
	t.Parallel()
	cases := []struct{ in, want string }{
		{"", `""`},
		{`say "hi" \ /`, `"say \"hi\" \\ /"`},
		{"\b\f\n\r\t", `"\b\f\n\r\t"`},
		{"\x00\x0b\x1f", `"\u0000\u000b\u001f"`},
		{"\x7f<>&'", "\"\x7f<>&'\""},
		{"é€😀", `"é€😀"`},
		{"a\u200bb\ufeff\u202e", "\"a\u200bb\ufeff\u202e\""}, // a zero-width space, a byte order mark, a direction override
		{"\u2028\u2029", `"\u2028\u2029"`},
		{"a\xffb\xe2\x82", "\"a\ufffdb\ufffd\ufffd\""},
	}
	for _, c := range cases {
		if got := event.AppendString([]byte("x="), c.in); string(got) != "x="+c.want {
			t.Errorf("AppendString(%q) = %q; want %q", c.in, got, "x="+c.want)
		}
	}
}

// eventOfEveryType is an event of the stream "Every", timed by its attribute ts, with an attribute of each type declared out
// of the names' order. Sorted by their bytes the names are B, _f, a, d, o, s, ts, é.
func eventOfEveryType(t testing.TB) (event.Schema, event.Event) {
	t.Helper()
	s := mustSchema(t, "Every", 1, req("s", event.TString), req("ts", event.TTimestamp), req("é", event.TInt),
		req("B", event.TBool), opt("o", event.TObject), req("_f", event.TFloat), req("d", event.TDuration), opt("a", event.TString))
	return s, event.Event{Ts: 1500, Values: []event.Value{
		{Kind: event.TString, Str: "q\"\n"}, {Kind: event.TTimestamp, T: 1500}, intOf(7), {Kind: event.TBool},
		{Kind: event.TObject, Obj: `{"k":[1]}`}, {Kind: event.TFloat, F: 0.5}, {Kind: event.TDuration, D: 60000},
		{Kind: event.TString, Null: true}}}
}

// TestAppendEventWritesTheLogLineWithSortedNames: the attributes sorted by their names' bytes, a null as null; batch
// only when the event has one; ts only on a stream of arrival time, where no attribute holds it.
func TestAppendEventWritesTheLogLineWithSortedNames(t *testing.T) {
	t.Parallel()
	const everyAttrs = `{"attrs":{"B":false,"_f":0.5,"a":null,"d":60000,"o":{"k":[1]},"s":"q\"\n",` +
		`"ts":"1970-01-01T00:00:01.500Z","é":7}`
	every, e := eventOfEveryType(t)
	inBatch := e
	inBatch.BatchID = "b\t1"
	arrival := mustSchema(t, "A\"1", event.ArrivalTime, req("n\\", event.TInt))
	arrived := event.Event{Ts: 1500, Values: []event.Value{intOf(1)}}
	arrivedInBatch := arrived
	arrivedInBatch.BatchID = "b1"
	cases := []struct {
		name string
		s    event.Schema
		e    event.Event
		want string
	}{
		{"event time", every, e, everyAttrs + `,"stream":"Every"}`},
		{"event time in a batch", every, inBatch, everyAttrs + `,"batch":"b\t1","stream":"Every"}`},
		{"arrival time", arrival, arrived, `{"attrs":{"n\\":1},"stream":"A\"1","ts":"1970-01-01T00:00:01.500Z"}`},
		{"arrival time in a batch", arrival, arrivedInBatch,
			`{"attrs":{"n\\":1},"batch":"b1","stream":"A\"1","ts":"1970-01-01T00:00:01.500Z"}`},
	}
	for _, c := range cases {
		got, err := event.AppendEvent([]byte("x="), c.s, c.e)
		if err != nil || string(got) != "x="+c.want {
			t.Errorf("%s: AppendEvent = %s, %v; want %s", c.name, got, err, "x="+c.want)
		}
	}
}

// TestAppendRecordingEventLeavesOutTheSkippedAttribute: the named attribute is left out, first, middle or last in the
// sorted order, and its value is never read, so one that could not be written refuses nothing; no name, and a name the
// stream has not, leave out nothing.
func TestAppendRecordingEventLeavesOutTheSkippedAttribute(t *testing.T) {
	t.Parallel()
	s := mustSchema(t, "S", event.ArrivalTime, req("c", event.TInt), req("a", event.TInt), req("b", event.TInt))
	e := event.Event{Values: []event.Value{intOf(3), intOf(1), intOf(2)}}
	const tail = `},"stream":"S","ts":"1970-01-01T00:00:00.000Z"}`
	for _, c := range []struct {
		skip string
		slot int // the skipped attribute's, -1 for none
		want string
	}{
		{"", -1, `"a":1,"b":2,"c":3`}, {"z", -1, `"a":1,"b":2,"c":3`},
		{"a", 1, `"b":2,"c":3`}, {"b", 2, `"a":1,"c":3`}, {"c", 0, `"a":1,"b":2`},
	} {
		in := e
		if c.slot >= 0 {
			in.Values = append([]event.Value(nil), e.Values...)
			in.Values[c.slot] = event.Value{}
		}
		got, err := event.AppendRecordingEvent(nil, s, in, c.skip)
		if want := `{"attrs":{` + c.want + tail; err != nil || string(got) != want {
			t.Errorf("AppendRecordingEvent(skip %q) = %s, %v; want %s", c.skip, got, err, want)
		}
	}
}

// TestAppendEventSortsMoreAttributesThanItsStackHolds: 64 attributes are sorted in an array on the stack, one more in
// a slice, the call's one allocation; declared in reverse, both are written sorted.
// Not parallel: testing.AllocsPerRun counts the whole process's allocations.
func TestAppendEventSortsMoreAttributesThanItsStackHolds(t *testing.T) {
	for _, c := range []struct {
		n      int
		allocs float64
	}{{64, 0}, {65, 1}} {
		attrs := make([]event.Attr, c.n)
		e := event.Event{Values: make([]event.Value, c.n)}
		members := make([]string, c.n)
		for i := range c.n {
			attrs[c.n-1-i] = req(fmt.Sprintf("x%02d", i), event.TInt)
			e.Values[c.n-1-i] = intOf(int64(i))
			members[i] = fmt.Sprintf(`"x%02d":%d`, i, i)
		}
		s := mustSchema(t, "S", event.ArrivalTime, attrs...)
		want := `{"attrs":{` + strings.Join(members, ",") + `},"stream":"S","ts":"1970-01-01T00:00:00.000Z"}`
		buf := make([]byte, 0, 4096)
		var err error
		allocs := testing.AllocsPerRun(100, func() { buf, err = event.AppendEvent(buf[:0], s, e) })
		if err != nil || string(buf) != want {
			t.Errorf("AppendEvent(%d attributes) = %s, %v; want %s", c.n, buf, err, want)
		}
		if allocs != c.allocs {
			t.Errorf("AppendEvent(%d attributes) allocates %v times per call; want %v", c.n, allocs, c.allocs)
		}
	}
}

// TestAppendEventAllocatesNothingForEveryType: an event with an attribute of each type, in a batch, goes into a buffer
// with room without an allocation.
// Not parallel: testing.AllocsPerRun counts the whole process's allocations.
func TestAppendEventAllocatesNothingForEveryType(t *testing.T) {
	s, e := eventOfEveryType(t)
	e.BatchID = "b\x01é"
	buf := make([]byte, 0, 512)
	var err error
	if allocs := testing.AllocsPerRun(200, func() { buf, err = event.AppendEvent(buf[:0], s, e) }); allocs != 0 {
		t.Errorf("AppendEvent allocates %v times per call; want 0", allocs)
	}
	if err != nil {
		t.Errorf("AppendEvent: %v", err)
	}
}

// TestAppendValueRefusesWhatJSONCannotHold: the refusal's text, and dst returned as it was.
func TestAppendValueRefusesWhatJSONCannotHold(t *testing.T) {
	t.Parallel()
	const nonFinite = "a NaN or infinite float is not encodable"
	const outOfRange = "a timestamp outside the years 0000-9999 is not encodable in RFC 3339"
	for _, c := range []struct {
		v    event.Value
		want string
	}{
		{event.Value{Kind: event.TFloat, F: math.NaN()}, nonFinite},
		{event.Value{Kind: event.TFloat, F: math.Inf(1)}, nonFinite},
		{event.Value{Kind: event.TFloat, F: math.Inf(-1)}, nonFinite},
		{event.Value{Kind: event.TTimestamp, T: firstWritableMs - 1}, outOfRange},
		{event.Value{Kind: event.TTimestamp, T: lastWritableMs + 1}, outOfRange},
		{event.Value{Kind: event.TObject, Obj: 7}, "an object value is not its JSON text (int)"},
		{event.Value{Kind: event.TObject}, "an object value is not its JSON text (<nil>)"},
		{event.Value{}, "a value of type invalid is not encodable"},
		{event.Value{Null: true}, "a value of type invalid is not encodable"},
		{event.Value{Kind: event.Type(99)}, "a value of type Type(99) is not encodable"},
	} {
		got, err := event.AppendValue([]byte("x"), c.v)
		if err == nil || err.Error() != c.want || string(got) != "x" {
			t.Errorf("AppendValue(%+v) = %q, %v; want %q with the error %q", c.v, got, err, "x", c.want)
		}
		if errors.Is(err, event.ErrTimeRange) != (c.want == outOfRange) {
			t.Errorf("AppendValue(%+v) = %v; it is ErrTimeRange: %v", c.v, err, errors.Is(err, event.ErrTimeRange))
		}
	}
}

// TestAppendEventRefusalsNameTheStreamAndTheAttribute: each refusal's whole text, which names no package: the caller
// adds its own.
func TestAppendEventRefusalsNameTheStreamAndTheAttribute(t *testing.T) {
	t.Parallel()
	s := mustSchema(t, "S", event.ArrivalTime, req("f", event.TFloat), req("at", event.TTimestamp))
	at := event.Value{Kind: event.TTimestamp}
	half := event.Value{Kind: event.TFloat, F: 0.5}
	for _, c := range []struct {
		name       string
		e          event.Event
		want       string
		outOfRange bool
	}{
		{"too few values", event.Event{Values: []event.Value{half}}, `stream "S": an event with 1 values for 2 attributes`, false},
		{"too many values", event.Event{Values: []event.Value{half, at, at}}, `stream "S": an event with 3 values for 2 attributes`, false},
		{"another type", event.Event{Values: []event.Value{intOf(1), at}}, `stream "S": attribute "f" holds a int value; it is declared float`, false},
		{"a null of another type", event.Event{Values: []event.Value{{Kind: event.TInt, Null: true}, at}},
			`stream "S": attribute "f" holds a int value; it is declared float`, false},
		{"a non-finite float", event.Event{Values: []event.Value{{Kind: event.TFloat, F: math.NaN()}, at}},
			`stream "S": attribute "f": a NaN or infinite float is not encodable`, false},
		{"an attribute's time out of range", event.Event{Values: []event.Value{half, {Kind: event.TTimestamp, T: lastWritableMs + 1}}},
			`stream "S": attribute "at": a timestamp outside the years 0000-9999 is not encodable in RFC 3339`, true},
		{"the arrival out of range", event.Event{Ts: firstWritableMs - 1, Values: []event.Value{half, at}},
			`stream "S": ts: a timestamp outside the years 0000-9999 is not encodable in RFC 3339`, true},
	} {
		_, err := event.AppendEvent(nil, s, c.e)
		if err == nil || err.Error() != c.want || errors.Is(err, event.ErrTimeRange) != c.outOfRange {
			t.Errorf("%s: AppendEvent error = %v; want %q, ErrTimeRange %v", c.name, err, c.want, c.outOfRange)
		}
	}
}

// actionAt1003 is an event of the stream "Actions", timed by its attribute at, 2026-01-01T10:03:00Z, whose names are
// declared out of their order and whose optional tool is null.
func actionAt1003(t testing.TB) (event.Schema, event.Event) {
	t.Helper()
	const ms = 1767261780000
	s := mustSchema(t, "Actions", 1, req("session", event.TString), req("at", event.TTimestamp), opt("tool", event.TString))
	return s, event.Event{Ts: ms, Values: []event.Value{
		{Kind: event.TString, Str: "s1"}, {Kind: event.TTimestamp, T: ms}, {Kind: event.TString, Null: true}}}
}

// TestAppendCaptureWritesTheEventWithItsStepBeforeItsStream: an entry of an alert's evidence is the event's own form
// with the step's name between the optional batch and the stream, which keeps the names sorted; ts stands there only
// for a stream of arrival time. Every original value stays as it arrived, a null as null.
func TestAppendCaptureWritesTheEventWithItsStepBeforeItsStream(t *testing.T) {
	t.Parallel()
	const actionAttrs = `{"attrs":{"at":"2026-01-01T10:03:00.000Z","session":"s1","tool":null}`
	const everyAttrs = `{"attrs":{"B":false,"_f":0.5,"a":null,"d":60000,"o":{"k":[1]},"s":"q\"\n",` +
		`"ts":"1970-01-01T00:00:01.500Z","é":7}`
	actions, action := actionAt1003(t)
	inBatch := action
	inBatch.BatchID = "b\t1"
	every, everyType := eventOfEveryType(t)
	arrival := mustSchema(t, "A\"1", event.ArrivalTime, req("n\\", event.TInt))
	arrived := event.Event{Ts: 1500, Values: []event.Value{intOf(1)}}
	arrivedInBatch := arrived
	arrivedInBatch.BatchID = "b1"
	first, last := arrived, arrived
	first.Ts, last.Ts = firstWritableMs, lastWritableMs
	mail := mustSchema(t, "Mail", event.ArrivalTime, req("text", event.TString), req("head", event.TObject))
	written := event.Event{Values: []event.Value{
		{Kind: event.TString, Str: "say \"hi\" \\\x00\n é😀 a\u200bb\u202e\u2028"},
		{Kind: event.TObject, Obj: `{"to":[{"b":1.50,"a":null}],"é":"\u00e9"}`}}}
	cases := []struct {
		name string
		s    event.Schema
		e    event.Event
		step string
		want string
	}{
		{"event time, a null", actions, action, "egress", actionAttrs + `,"step":"egress","stream":"Actions"}`},
		{"event time in a batch", actions, inBatch, "egress",
			actionAttrs + `,"batch":"b\t1","step":"egress","stream":"Actions"}`},
		{"an attribute of every type", every, everyType, "e", everyAttrs + `,"step":"e","stream":"Every"}`},
		{"arrival time", arrival, arrived, "read",
			`{"attrs":{"n\\":1},"step":"read","stream":"A\"1","ts":"1970-01-01T00:00:01.500Z"}`},
		{"arrival time in a batch", arrival, arrivedInBatch, "read",
			`{"attrs":{"n\\":1},"batch":"b1","step":"read","stream":"A\"1","ts":"1970-01-01T00:00:01.500Z"}`},
		{"the first time a line can hold", arrival, first, "read",
			`{"attrs":{"n\\":1},"step":"read","stream":"A\"1","ts":"0000-01-01T00:00:00.000Z"}`},
		{"the last time a line can hold", arrival, last, "read",
			`{"attrs":{"n\\":1},"step":"read","stream":"A\"1","ts":"9999-12-31T23:59:59.999Z"}`},
		{"a step's name that needs escaping", actions, action, "a\"\\\n\u2028é",
			actionAttrs + `,"step":"a\"\\\n\u2028é","stream":"Actions"}`},
		{"an empty step's name is written too", actions, action, "", actionAttrs + `,"step":"","stream":"Actions"}`},
		{"quotes, controls, non-ASCII and invisible characters, and a nested object", mail, written, "sent",
			`{"attrs":{"head":{"to":[{"b":1.50,"a":null}],"é":"\u00e9"},` +
				"\"text\":\"say \\\"hi\\\" \\\\\\u0000\\n é😀 a\u200bb\u202e\\u2028\"}," +
				`"step":"sent","stream":"Mail","ts":"1970-01-01T00:00:00.000Z"}`},
	}
	for _, c := range cases {
		got, err := event.AppendCapture([]byte("x="), c.s, c.e, c.step)
		if err != nil || string(got) != "x="+c.want {
			t.Errorf("%s: AppendCapture = %s, %v; want %s", c.name, got, err, "x="+c.want)
		}
	}
}

// TestAppendCaptureKeepsTheInvisiblesAttributeOnlyWhereItIsDeclared: a recording leaves text_invisibles out, because
// the engine computes it again in a replay; evidence is read by people and keeps it as every declared attribute, with
// the value its slot holds. A stream that does not declare it gets no such name, although its event is flagged.
func TestAppendCaptureKeepsTheInvisiblesAttributeOnlyWhereItIsDeclared(t *testing.T) {
	t.Parallel()
	declared := mustSchema(t, "D", event.ArrivalTime, req(event.InvisiblesAttr, event.TBool), req("s", event.TString))
	plain := mustSchema(t, "P", event.ArrivalTime, req("s", event.TString))
	hidden := event.Value{Kind: event.TString, Str: "a\u200bb"}
	for _, c := range []struct {
		name string
		s    event.Schema
		e    event.Event
		want string
	}{
		{"declared", declared, event.Event{Invisibles: true, Values: []event.Value{{Kind: event.TBool, B: true}, hidden}},
			"{\"attrs\":{\"s\":\"a\u200bb\",\"text_invisibles\":true},\"step\":\"m\",\"stream\":\"D\",\"ts\":\"1970-01-01T00:00:00.000Z\"}"},
		{"not declared", plain, event.Event{Invisibles: true, Values: []event.Value{hidden}},
			"{\"attrs\":{\"s\":\"a\u200bb\"},\"step\":\"m\",\"stream\":\"P\",\"ts\":\"1970-01-01T00:00:00.000Z\"}"},
	} {
		if got, err := event.AppendCapture(nil, c.s, c.e, "m"); err != nil || string(got) != c.want {
			t.Errorf("%s: AppendCapture = %s, %v; want %s", c.name, got, err, c.want)
		}
	}
}

// TestAppendCaptureSortsMoreAttributesThanItsStackHolds: an entry sorts its names as an event's line does, 64 of them
// without an allocation and one more with the call's only one.
// Not parallel: testing.AllocsPerRun counts the whole process's allocations.
func TestAppendCaptureSortsMoreAttributesThanItsStackHolds(t *testing.T) {
	for _, c := range []struct {
		n      int
		allocs float64
	}{{64, 0}, {65, 1}, {100, 1}} {
		attrs := make([]event.Attr, c.n)
		e := event.Event{BatchID: "b1", Values: make([]event.Value, c.n)}
		members := make([]string, c.n)
		for i := range c.n {
			attrs[c.n-1-i] = req(fmt.Sprintf("x%02d", i), event.TInt)
			e.Values[c.n-1-i] = intOf(int64(i))
			members[i] = fmt.Sprintf(`"x%02d":%d`, i, i)
		}
		s := mustSchema(t, "S", event.ArrivalTime, attrs...)
		want := `{"attrs":{` + strings.Join(members, ",") +
			`},"batch":"b1","step":"read","stream":"S","ts":"1970-01-01T00:00:00.000Z"}`
		buf := make([]byte, 0, 4096)
		var err error
		allocs := testing.AllocsPerRun(100, func() { buf, err = event.AppendCapture(buf[:0], s, e, "read") })
		if err != nil || string(buf) != want {
			t.Errorf("AppendCapture(%d attributes) = %s, %v; want %s", c.n, buf, err, want)
		}
		if allocs != c.allocs {
			t.Errorf("AppendCapture(%d attributes) allocates %v times per call; want %v", c.n, allocs, c.allocs)
		}
	}
}

// TestAppendCaptureRefusesWhatAppendEventRefuses: the same events with the same text, ErrTimeRange found in both or in
// neither, and dst left the same way: as it was when no value could be written, otherwise as far as it was written.
func TestAppendCaptureRefusesWhatAppendEventRefuses(t *testing.T) {
	t.Parallel()
	s := mustSchema(t, "S", event.ArrivalTime, req("f", event.TFloat), req("at", event.TTimestamp))
	at := event.Value{Kind: event.TTimestamp}
	half := event.Value{Kind: event.TFloat, F: 0.5}
	const outOfRange = "a timestamp outside the years 0000-9999 is not encodable in RFC 3339"
	const atWritten = `x={"attrs":{"at":"1970-01-01T00:00:00.000Z"`
	for _, c := range []struct {
		name        string
		e           event.Event
		want        string
		eventLeft   string
		captureLeft string
	}{
		{"too few values", event.Event{Values: []event.Value{half}},
			`stream "S": an event with 1 values for 2 attributes`, "x=", "x="},
		{"another type", event.Event{Values: []event.Value{intOf(1), at}},
			`stream "S": attribute "f" holds a int value; it is declared float`, atWritten, atWritten},
		{"a non-finite float", event.Event{Values: []event.Value{{Kind: event.TFloat, F: math.Inf(1)}, at}},
			`stream "S": attribute "f": a NaN or infinite float is not encodable`, atWritten + `,"f":`, atWritten + `,"f":`},
		{"an attribute before the year 0000",
			event.Event{Values: []event.Value{half, {Kind: event.TTimestamp, T: firstWritableMs - 1}}},
			`stream "S": attribute "at": ` + outOfRange, `x={"attrs":{"at":`, `x={"attrs":{"at":`},
		{"an arrival before the year 0000", event.Event{Ts: firstWritableMs - 1, Values: []event.Value{half, at}},
			`stream "S": ts: ` + outOfRange, atWritten + `,"f":0.5},"stream":"S"`,
			atWritten + `,"f":0.5},"step":"read","stream":"S"`},
		{"an arrival after the year 9999", event.Event{Ts: lastWritableMs + 1, Values: []event.Value{half, at}},
			`stream "S": ts: ` + outOfRange, atWritten + `,"f":0.5},"stream":"S"`,
			atWritten + `,"f":0.5},"step":"read","stream":"S"`},
	} {
		line, lineErr := event.AppendEvent([]byte("x="), s, c.e)
		entry, entryErr := event.AppendCapture([]byte("x="), s, c.e, "read")
		if lineErr == nil || lineErr.Error() != c.want || string(line) != c.eventLeft {
			t.Errorf("%s: AppendEvent = %s, %v; want %s with the error %q", c.name, line, lineErr, c.eventLeft, c.want)
		}
		if entryErr == nil || entryErr.Error() != c.want || string(entry) != c.captureLeft {
			t.Errorf("%s: AppendCapture = %s, %v; want %s with the error %q", c.name, entry, entryErr, c.captureLeft, c.want)
		}
		if ofLine, ofEntry := errors.Is(lineErr, event.ErrTimeRange), errors.Is(entryErr, event.ErrTimeRange); ofLine != ofEntry ||
			ofEntry != strings.HasSuffix(c.want, outOfRange) {
			t.Errorf("%s: ErrTimeRange in AppendEvent's error: %v, in AppendCapture's: %v", c.name, ofLine, ofEntry)
		}
	}
}

// TestAppendCaptureAllocatesNothingForEveryType: an entry with an attribute of each type, in a batch, goes into a
// buffer with room without an allocation.
// Not parallel: testing.AllocsPerRun counts the whole process's allocations.
func TestAppendCaptureAllocatesNothingForEveryType(t *testing.T) {
	s, e := eventOfEveryType(t)
	e.BatchID = "b\x01é"
	buf := make([]byte, 0, 512)
	var err error
	if allocs := testing.AllocsPerRun(200, func() { buf, err = event.AppendCapture(buf[:0], s, e, "read") }); allocs != 0 {
		t.Errorf("AppendCapture allocates %v times per call; want 0", allocs)
	}
	if err != nil {
		t.Errorf("AppendCapture: %v", err)
	}
}
