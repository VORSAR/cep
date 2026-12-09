package playback_test

// The log reader. Messages are not specified word for word: a fault
// case asserts its line, that Decode is set exactly for a payload fault, and — where the line has one — that the
// message names the offending name (a stream, a table, a key, an op).

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
)

// ldReaderApp: S (event time; d 1 min), R (`time arrival`), Out (derived); T(x, n) keyed by x; K(x) key-only; M(x, n) keyed by x.
func ldReaderApp(t *testing.T) *playback.App {
	out := eventTimeStream(t, "Out", 0, 0)
	out.Derived = true
	return &playback.App{
		Streams: []playback.Stream{eventTimeStream(t, "S", rtMin, 0), arrivalTimeStream(t, "R", 0, 0), out},
		Tables: []playback.Table{ldTableT(), {Name: "K", Attrs: []event.Attr{ldAttr("x", event.TString)}, Key: []string{"x"}},
			{Name: "M", Attrs: []event.Attr{ldAttr("x", event.TString), ldAttr("n", event.TInt)}, Key: []string{"x"}}},
	}
}

var (
	goodEvent          = eventLine("S", ldAt(0), "a", "", "")
	recordingHeader    = fmt.Sprintf(`{"recording":{"start":%q}}`, rfc3339Millis(ldT0))
	arrivalMember      = func(s float64) string { return fmt.Sprintf(`,"arrival":%q`, rfc3339Millis(ldAt(s))) }
	tickLine           = func(s float64) string { return fmt.Sprintf(`{"tick":%q}`, rfc3339Millis(ldAt(s))) }
	goodRecordingEvent = eventLine("S", ldAt(0), "a", "", arrivalMember(0))
)

// TestReaderFaults: one case per reader fault. Each log is good up to the faulty line.
func TestReaderFaults(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		log    string
		line   int
		phrase string // "" when the line names nothing in particular
		decode bool
	}{
		// in the envelope
		{"syntax", ldLog(goodEvent, `{"stream":"S",`), 2, "", false},
		{"not an object", ldLog(goodEvent, `[1,2]`), 2, "", false},
		{"wrong-typed stream", ldLog(goodEvent, `{"stream":7,"attrs":{"ts":"2026-01-01T10:00:00Z","k":"a"}}`), 2, "stream", false},
		{"ts not RFC 3339", ldLog(`{"stream":"R","ts":"10:00","attrs":{"k":"a"}}`), 1, "ts", false},
		{"unknown key", ldLog(goodEvent, eventLine("S", ldAt(1), "a", "", `,"foo":1`)), 2, "", false},
		{"no kind key", ldLog(goodEvent, `{"attrs":{"k":"a"}}`), 2, "", false},
		{"empty object", ldLog(`{}`), 1, "", false},
		{"forbidden key on a table record", ldLog(`{"table":"T","op":"put","row":{"x":"p"},"stream":"S"}`), 1, "stream", false},
		{"a batch on a table record", ldLog(`{"table":"T","op":"put","row":{"x":"p"},"batch":"b"}`), 1, "batch", false},
		{"missing attrs", ldLog(`{"stream":"S"}`), 1, "attrs", false},
		{"missing row", ldLog(`{"table":"T","op":"put"}`), 1, "row", false},
		{"missing op", ldLog(`{"table":"T","row":{"x":"p"}}`), 1, "op", false},
		{"batch end missing stream", ldLog(`{"batch_end":"b1"}`), 1, "stream", false},
		{"wrong-typed batch", ldLog(eventLine("S", ldAt(0), "a", "", `,"batch":5`)), 1, "batch", false},
		// in naming
		{"unknown stream", ldLog(goodEvent, eventLine("Nope", ldAt(1), "a", "", "")), 2, "Nope", false},
		{"unknown table", ldLog(`{"table":"Nope","op":"put","row":{"x":"p"}}`), 1, "Nope", false},
		{"derived stream", ldLog(eventLine("Out", ldAt(0), "a", "", "")), 1, "Out", false},
		{"batch end on an unknown stream", ldLog(`{"batch_end":"b1","stream":"Nope"}`), 1, "Nope", false},
		// in time: ts only when the stream has no time attribute
		{"ts on an event-time stream", ldLog(goodEvent, `{"stream":"S","ts":"2026-01-01T10:00:00Z","attrs":{"ts":"2026-01-01T10:00:00Z","k":"a"}}`), 2, "ts", false},
		{"no ts on a time-arrival stream", ldLog(`{"stream":"R","attrs":{"k":"a"}}`), 1, "ts", false},
		// a fixture with recording records
		{"arrival in a fixture", ldLog(goodEvent, eventLine("S", ldAt(1), "a", "", arrivalMember(1))), 2, "arrival", false},
		{"tick in a fixture", ldLog(goodEvent, tickLine(1)), 2, "tick", false},
		{"stop in a fixture", ldLog(goodEvent, `{"stop":true}`), 2, "stop", false},
		{"header not first", ldLog(goodEvent, recordingHeader), 2, "", false},
		// a recording's rules
		{"missing arrival in a recording", ldLog(recordingHeader, goodRecordingEvent, eventLine("S", ldAt(1), "a", "", "")), 3, "arrival", false},
		{"arrival on a time-arrival stream", ldLog(recordingHeader, arrivalEventLine("R", ldAt(1), "a", "", arrivalMember(1))), 2, "arrival", false},
		{"decreasing arrival", ldLog(recordingHeader, eventLine("S", ldAt(0), "a", "", arrivalMember(5)), eventLine("S", ldAt(1), "a", "", arrivalMember(4))), 3, "", false},
		{"decreasing tick", ldLog(recordingHeader, tickLine(10), tickLine(9)), 3, "", false},
		{"tick before the last arrival", ldLog(recordingHeader, eventLine("S", ldAt(0), "a", "", arrivalMember(10)), tickLine(9)), 3, "", false},
		{"time-arrival ts before the last tick", ldLog(recordingHeader, tickLine(10), arrivalEventLine("R", ldAt(9), "a", "", "")), 3, "", false},
		{"a record after stop", ldLog(recordingHeader, goodRecordingEvent, `{"stop":true}`, eventLine("S", ldAt(1), "a", "", arrivalMember(1))), 4, "", false},
		{"two headers", ldLog(recordingHeader, recordingHeader), 2, "", false},
		{"tick not RFC 3339", ldLog(recordingHeader, `{"tick":"soon"}`), 2, "tick", false},
		{"stop not a bool", ldLog(recordingHeader, `{"stop":"yes"}`), 2, "stop", false},
		// in a table record
		{"op upsert", ldLog(`{"table":"T","op":"upsert","row":{"x":"p"}}`), 1, "upsert", false},
		{"put missing a column", ldLog(`{"table":"M","op":"put","row":{"x":"p"}}`), 1, "n", false},
		{"put wrong type", ldLog(`{"table":"T","op":"put","row":{"x":"p","n":"one"}}`), 1, "n", false},
		{"put null key", ldLog(`{"table":"T","op":"put","row":{"x":null,"n":1}}`), 1, "x", false},
		{"delete with a non-key column", ldLog(`{"table":"T","op":"delete","row":{"x":"p","n":1}}`), 1, "", false},
		{"delete missing its key", ldLog(`{"table":"K","op":"delete","row":{}}`), 1, "x", false},
		{"delete null key", ldLog(`{"table":"K","op":"delete","row":{"x":null}}`), 1, "x", false},
		// in the payload: the cause rides in Decode
		{"payload wrong type", ldLog(goodEvent, `{"stream":"S","attrs":{"ts":"2026-01-01T10:00:01Z","k":5}}`), 2, "", true},
		{"payload missing its time", ldLog(`{"stream":"S","attrs":{"k":"a"}}`), 1, "", true},
		{"payload not an object", ldLog(`{"stream":"S","attrs":[1]}`), 1, "", true},
		// lines
		{"BOM at line 1", "\ufeff" + ldLog(goodEvent), 1, "", false},
		{"a line over 16 MiB", ldLog(goodEvent, eventLine("S", ldAt(1), strings.Repeat("a", 16<<20+16), "", "")), 2, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			recs, err := ldRecords(t, ldReaderApp(t), c.log)
			le := ldLoadErr(t, err)
			if le.Line != c.line {
				t.Errorf("LoadError at line %d (%q), want line %d", le.Line, le.Msg, c.line)
			}
			if len(recs) != c.line-1 {
				t.Errorf("%d records before the fault, want %d (every line before it is good)", len(recs), c.line-1)
			}
			if le.Msg == "" {
				t.Error("an empty message")
			}
			if c.phrase != "" && !strings.Contains(le.Msg, c.phrase) {
				t.Errorf("message %q does not name %q", le.Msg, c.phrase)
			}
			if c.decode {
				if le.Decode == nil {
					t.Errorf("a payload fault without its *event.DecodeError: %q", le.Msg)
				}
			} else if le.Decode != nil {
				t.Errorf("Decode %v set on a non-payload fault", le.Decode)
			}
			if !strings.Contains(le.Error(), le.Msg) {
				t.Errorf("Error() %q does not carry the message %q", le.Error(), le.Msg)
			}
			// Next after a fault returns the same error.
			r := ldReader(t, ldReaderApp(t), c.log)
			var first error
			for i := 0; i <= c.line; i++ {
				if _, first = r.Next(); first != nil {
					break
				}
			}
			_, again := r.Next()
			le1, le2 := ldLoadErr(t, first), ldLoadErr(t, again)
			if le1.Line != le2.Line || le1.Msg != le2.Msg {
				t.Errorf("Next after a fault: %v, want the same %v", again, first)
			}
		})
	}
}

// A payload fault's Decode is the decoder's own error: the reason and the attribute.
func TestReaderPayloadFaultCarriesDecode(t *testing.T) {
	t.Parallel()
	_, err := ldRecords(t, ldReaderApp(t), ldLog(`{"stream":"S","attrs":{"ts":"2026-01-01T10:00:00Z","k":5}}`))
	le := ldLoadErr(t, err)
	if le.Decode == nil || le.Decode.Reason != event.DecodeType || le.Decode.Attr != "k" {
		t.Fatalf("Decode %+v, want DecodeType on attribute k", le.Decode)
	}
}

// TestReaderRecords: what a good log reads to: kinds, ids, fields; whitespace-only lines skipped and counted; CRLF;
// an explicit null reads as absent; io.EOF at the end; fresh Values slices (ADR-0010 §4).
func TestReaderRecords(t *testing.T) {
	t.Parallel()
	log := strings.Join([]string{
		"",
		" \t ",
		eventLine("S", ldAt(0), "a", "p", `,"batch":"b1"`),
		`{"table":"T","op":"put","row":{"n":2,"x":"p"}}`,
		"  ",
		`{"table":"K","op":"delete","row":{"x":"q"}}`,
		`{"batch_end":"b1","stream":"S"}`,
		arrivalEventLine("R", ldAt(3), "b", "", `,"batch":null`),
		eventLine("S", ldAt(1), "c", "", ""),
	}, "\r\n") + "\r\n"
	recs, err := ldRecords(t, ldReaderApp(t), log)
	if !ldEOF(err) {
		t.Fatalf("err %v, want io.EOF", err)
	}
	if len(recs) != 6 {
		t.Fatalf("%d records, want 6: %+v", len(recs), recs)
	}
	e := recs[0]
	if e.Line != 3 || e.Kind != playback.RecEvent || e.Event.StreamID != 0 || e.Event.Ts != ldAt(0) || e.Event.BatchID != "b1" ||
		len(e.Event.Values) != 4 || e.Event.Values[1].Str != "a" || e.Event.Values[2].Str != "p" || !e.Event.Values[3].Null {
		t.Errorf("line 3: %+v", e)
	}
	if p := recs[1]; p.Line != 4 || p.Kind != playback.RecTable || p.Table != 0 || p.Op != playback.OpPut ||
		len(p.Row) != 2 || p.Row[0].Str != "p" || p.Row[1].I != 2 {
		t.Errorf("line 4 (a put: the row in attribute order): %+v", p)
	}
	if d := recs[2]; d.Line != 6 || d.Kind != playback.RecTable || d.Table != 1 || d.Op != playback.OpDelete || len(d.Row) != 1 || d.Row[0].Str != "q" {
		t.Errorf("line 6 (a delete: the key in key order): %+v", d)
	}
	if b := recs[3]; b.Line != 7 || b.Kind != playback.RecBatchEnd || b.Stream != 0 || b.Batch != "b1" {
		t.Errorf("line 7: %+v", b)
	}
	if a := recs[4]; a.Line != 8 || a.Kind != playback.RecEvent || a.Event.StreamID != 1 || a.Event.Ts != ldAt(3) || a.Event.BatchID != "" {
		t.Errorf("line 8 (time arrival; batch null = absent): %+v", a)
	}
	if recs[5].Line != 9 {
		t.Errorf("line 9: %+v", recs[5])
	}
	recs[0].Event.Values[1].Str = "clobbered"
	if recs[5].Event.Values[1].Str != "c" {
		t.Error("two records share a Values slice: every slice in a Record is fresh (ADR-0010 §4)")
	}
	r := ldReader(t, ldReaderApp(t), log)
	for i := 0; i < 6; i++ {
		_, _ = r.Next()
	}
	if _, err := r.Next(); !ldEOF(err) {
		t.Errorf("Next at the end: %v, want io.EOF", err)
	}
	if _, err := r.Next(); !ldEOF(err) {
		t.Errorf("Next after io.EOF: %v, want io.EOF again", err)
	}
}

// Whitespace-only lines count in line numbers, so a fault after them is at its file line.
func TestReaderFaultLineCountsBlankLines(t *testing.T) {
	t.Parallel()
	_, err := ldRecords(t, ldReaderApp(t), ldLog("", goodEvent, "   ", "", `{"stream":"Nope","attrs":{}}`))
	if le := ldLoadErr(t, err); le.Line != 5 {
		t.Fatalf("fault at line %d, want 5", le.Line)
	}
}

// TestReplayStopsAtTheFirstFault: Replay delivers every step before a fault, then returns the fault; End is not delivered. fn's own error
// stops it the same way.
func TestReplayStopsAtTheFirstFault(t *testing.T) {
	t.Parallel()
	app := ldReaderApp(t)
	log := ldLog(goodEvent, `{"table":"T","op":"put","row":{"x":"p"}}`, `{"stream":"S","attrs":{"ts":"2026-01-01T10:00:01Z","k":5}}`, eventLine("S", ldAt(2), "a", "", ""))
	d, err := playback.NewDriver(app)
	if err != nil {
		t.Fatal(err)
	}
	var lines []int
	rerr := playback.Replay(ldReader(t, app, log), d, func(s *playback.Step) error { lines = append(lines, s.Line); return nil })
	le := ldLoadErr(t, rerr)
	if le.Line != 3 || le.Decode == nil {
		t.Errorf("Replay returned %v, want the payload fault at line 3 with its DecodeError", rerr)
	}
	if fmt.Sprint(lines) != "[1 2]" {
		t.Errorf("steps delivered at lines %v, want [1 2]: every step before the fault, nothing after (no End)", lines)
	}
	stop := errors.New("planted")
	failingDriver, err := playback.NewDriver(app)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	lines = nil
	rerr = playback.Replay(ldReader(t, app, ldLog(goodEvent, goodEvent, goodEvent)), failingDriver, func(s *playback.Step) error {
		lines = append(lines, s.Line)
		if s.Line == 2 {
			return stop
		}
		return nil
	})
	if !errors.Is(rerr, stop) || fmt.Sprint(lines) != "[1 2]" {
		t.Errorf("fn's error: Replay returned %v after lines %v, want the planted error after [1 2]", rerr, lines)
	}
}

// TestNewDriverRefusesAnInvalidApp: NewDriver returns an error, not a panic, for an invalid App: duplicate stream
// names, duplicate table names, a negative delay. NewReader's refusals of the same apps are
// TestNewReaderRefusesAnAppItCannotRead's.
func TestNewDriverRefusesAnInvalidApp(t *testing.T) {
	t.Parallel()
	s := eventTimeStream(t, "S", 0, 0)
	neg := eventTimeStream(t, "N", 0, 0)
	neg.Delay = -1
	for name, app := range map[string]*playback.App{
		"duplicate stream": {Streams: []playback.Stream{s, s}},
		"duplicate table":  {Streams: []playback.Stream{s}, Tables: []playback.Table{ldTableT(), ldTableT()}},
		"negative delay":   {Streams: []playback.Stream{neg}},
	} {
		if _, err := playback.NewDriver(app); err == nil {
			t.Errorf("%s: NewDriver accepted it", name)
		}
	}
}
