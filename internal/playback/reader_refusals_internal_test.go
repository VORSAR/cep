package playback

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// readAllRecords reads every record of log; the test fails at a fault.
func readAllRecords(t testing.TB, app *App, log string) []Record {
	t.Helper()
	rd, err := NewReader(strings.NewReader(log), app)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	var out []Record
	for {
		rec, err := rd.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("log %q: %v; want no fault", log, err)
		}
		out = append(out, rec)
	}
}

// TestNewReaderRefusesATableItCannotDecode: a table event.NewSchema refuses (no attributes) is refused with the
// schema's error (addTable).
func TestNewReaderRefusesATableItCannotDecode(t *testing.T) {
	t.Parallel()
	_, err := NewReader(strings.NewReader(""), &App{Tables: []Table{{Name: "T"}}})
	const want = `playback: table "T": event: invalid schema for stream "T": no attributes declared (a stream declares at ` +
		`least one)`
	if err == nil || err.Error() != want {
		t.Errorf("NewReader(a table of no attributes) = %v; want %q", err, want)
	}
}

// TestNewReaderRefusesAKeyColumnNotDeclared: a key naming no column is refused (addTable).
func TestNewReaderRefusesAKeyColumnNotDeclared(t *testing.T) {
	t.Parallel()
	app := &App{Tables: []Table{{Name: "T", Attrs: []event.Attr{{Name: "k", Type: event.TString}}, Key: []string{"z"}}}}
	_, err := NewReader(strings.NewReader(""), app)
	const want = `playback: table "T": key column "z" is not declared`
	if err == nil || err.Error() != want {
		t.Errorf("NewReader(key z) = %v; want %q", err, want)
	}
}

// TestNewReaderRefusesAKeyNamedTwice: a key naming one column twice builds a key schema with a duplicate attribute,
// which event.NewSchema refuses (addTable's key schema).
func TestNewReaderRefusesAKeyNamedTwice(t *testing.T) {
	t.Parallel()
	app := &App{Tables: []Table{{Name: "T", Attrs: []event.Attr{{Name: "k", Type: event.TString}},
		Key: []string{"k", "k"}}}}
	_, err := NewReader(strings.NewReader(""), app)
	const want = `playback: table "T"'s key: event: invalid schema for stream "T": attribute 1 "k": duplicate attribute ` +
		`name, first declared as attribute 0 (names are case-sensitive)`
	if err == nil || err.Error() != want {
		t.Errorf("NewReader(key k, k) = %v; want %q", err, want)
	}
}

// TestNewReaderRefusesAnAppItCannotRead: validateApp's refusals in their order (validateStreams, then validateTables), with both
// operands of each `||`.
func TestNewReaderRefusesAnAppItCannotRead(t *testing.T) {
	t.Parallel()
	s := func(delay, idle int64) Stream {
		return Stream{Schema: mustSchema(t, "S", event.ArrivalTime, event.Attr{Name: "k", Type: event.TString}),
			Delay: delay, IdleAfter: idle}
	}
	tbl := Table{Name: "T", Attrs: []event.Attr{{Name: "k", Type: event.TString}}, Key: []string{"k"}}
	cases := []struct {
		name string
		app  *App
		want string
	}{
		{"nil", nil, "playback: no app"},
		{"a zero stream", &App{Streams: []Stream{s(0, 0), {}}}, "playback: stream 1 has no schema"},
		{"a stream declared twice", &App{Streams: []Stream{s(0, 0), s(0, 0)}}, `playback: stream "S" is declared twice`},
		{"a negative delay", &App{Streams: []Stream{s(-1, 0)}}, `playback: stream "S" has a negative bound`},
		{"a negative idle", &App{Streams: []Stream{s(0, -1)}}, `playback: stream "S" has a negative bound`},
		{"a table with no name", &App{Tables: []Table{tbl, {}}}, "playback: table 1 has no name"},
		{"a table declared twice", &App{Tables: []Table{tbl, tbl}}, `playback: table "T" is declared twice`},
	}
	for _, c := range cases {
		if _, err := NewReader(strings.NewReader(""), c.app); err == nil || err.Error() != c.want {
			t.Errorf("%s: NewReader = %v; want %q", c.name, err, c.want)
		}
	}
	if _, err := NewReader(strings.NewReader(""), &App{Streams: []Stream{s(1, 1)}, Tables: []Table{tbl}}); err != nil {
		t.Errorf("NewReader(positive bounds) = %v; want nil", err)
	}
}

// endlessReader yields 'a' forever until it has yielded limit bytes, then fails with errEndlessReaderDone.
type endlessReader struct{ n, limit int }

var errEndlessReaderDone = errors.New("the endless reader ran out")

func (r *endlessReader) Read(p []byte) (int, error) {
	if r.n >= r.limit {
		return 0, errEndlessReaderDone
	}
	m := min(len(p), r.limit-r.n)
	for i := range m {
		p[i] = 'a'
	}
	r.n += m
	return m, nil
}

// TestReaderStopsAnEndlessLine: a line that never ends is refused once it passes maxLine+2 bytes
// (rawLine's maxLine+2 check): a LoadError at line 1, never the reader's own error, which comes only after twice maxLine.
func TestReaderStopsAnEndlessLine(t *testing.T) {
	t.Parallel()
	rd, err := NewReader(&endlessReader{limit: 2 * maxLine}, readerTestApp(t))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	_, err = rd.Next()
	le, ok := errors.AsType[*LoadError](err)
	if !ok || le.Line != 1 || le.Msg != "the line is longer than 16777216 bytes" {
		t.Fatalf("Next = %v; want the LoadError at line 1 \"the line is longer than 16777216 bytes\"", err)
	}
}

// failingReader yields its text, then fails with errTestRead.
type failingReader struct{ text string }

var errTestRead = errors.New("the test reader's failure")

func (r *failingReader) Read(p []byte) (int, error) {
	if r.text == "" {
		return 0, errTestRead
	}
	n := copy(p, r.text)
	r.text = r.text[n:]
	return n, nil
}

// TestReaderReturnsAReadError: a read error that is not io.EOF is Next's error itself, not a LoadError
// (readLine), after the lines before it, whether it cuts a line or comes at a line's end with nothing read
// (readLine's io.EOF operand); Next returns it again.
func TestReaderReturnsAReadError(t *testing.T) {
	t.Parallel()
	line := `{"table":"T","op":"put","row":{"k":"a","v":1}}` + "\n"
	for _, text := range []string{line + `{"tab`, line} {
		rd, err := NewReader(&failingReader{text: text}, readerTestApp(t))
		if err != nil {
			t.Fatalf("NewReader: %v", err)
		}
		if rec, err := rd.Next(); err != nil || rec.Kind != RecTable {
			t.Fatalf("text %q: Next = %+v, %v; want the table record", text, rec, err)
		}
		for range 2 {
			_, err := rd.Next()
			if _, isLoad := errors.AsType[*LoadError](err); !errors.Is(err, errTestRead) || isLoad {
				t.Fatalf("text %q: Next = %v; want the reader's own error", text, err)
			}
		}
	}
}

// TestReaderReadsEachLineEnding: readLine's operands — io.EOF with nothing left; io.EOF after a
// last line with no newline; "\n" alone (an empty line); "\r\n"; a final "\r" with no "\n".
func TestReaderReadsEachLineEnding(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"x", []string{"x"}},
		{"\n", []string{""}},
		{"a\n\nb\r\n\r\nc\r", []string{"a", "", "b", "", "c"}},
		{"d\r\n", []string{"d"}},
	}
	for _, c := range cases {
		rd, err := NewReader(strings.NewReader(c.in), readerTestApp(t))
		if err != nil {
			t.Fatalf("NewReader: %v", err)
		}
		var got []string
		eof := false
		for range len(c.want) + 2 { // bounded: a readLine that never says io.EOF fails here, not at go test's timeout
			line, err := rd.readLine()
			if errors.Is(err, io.EOF) {
				eof = true
				break
			}
			if err != nil {
				t.Fatalf("readLine(%q): %v", c.in, err)
			}
			got = append(got, string(line))
		}
		if !eof || strings.Join(got, "|") != strings.Join(c.want, "|") || len(got) != len(c.want) {
			t.Errorf("readLine(%q) lines = %q (io.EOF reached: %v); want %q, then io.EOF", c.in, got, eof, c.want)
		}
	}
}

// TestReaderNamesTheFirstFaultOfALine: two-fault lines in record's order — a decode fault, an
// unknown key, a record after the stop, no choosing key, a key the kind does not allow, then the kind's own checks.
func TestReaderNamesTheFirstFaultOfALine(t *testing.T) {
	t.Parallel()
	stop := `{"stop":true}`
	checkFaults(t, []faultCase{
		{"an unknown key after the stop names the unknown key", recordingHeader + "\n" + stop + "\n" + `{"bogus":1}`, 3,
			"a key the log format does not define"},
		{"no choosing key after the stop names the stop", recordingHeader + "\n" + stop + "\n" + `{"attrs":{}}`, 3,
			"a record after the stop record"},
		{"a table with a stream key names the key", `{"table":"T","op":"put","row":{"k":"a","v":1},"stream":"S"}`, 1,
			`a table record takes no "stream" key`},
		{"a tick with a stream key and no header names the key", `{"tick":"` + recordingStart + `","stream":"S"}`, 1,
			`a tick record takes no "stream" key`},
		{"no choosing key", `{"attrs":{}}`, 1,
			"a record names none of recording, table, batch_end, tick, stop, rejected or stream"},
	})
}

// rejectedLine is a rejected record on stream with the fault object fault, arriving at arrival.
func rejectedLine(stream, fault, arrival string) string {
	return `{"rejected":` + fault + `,"stream":"` + stream + `","arrival":"` + arrival + `"}`
}

// TestReaderRefusesAMalformedRejectedRecord: every refusal of rejectedRecord, with both operands of
// `!present(eStream) || !present(eArrival)`, and the valid forms.
func TestReaderRefusesAMalformedRejectedRecord(t *testing.T) {
	t.Parallel()
	h := recordingHeader + "\n"
	const carries = "a rejected record carries stream and arrival"
	checkFaults(t, []faultCase{
		{"no header", rejectedLine("S", `{"reason":"syntax"}`, recordingStart), 1, "a rejected record in a log without a recording header"},
		{"no stream", h + `{"rejected":{"reason":"syntax"},"arrival":"` + recordingStart + `"}`, 2, carries},
		{"no arrival", h + `{"rejected":{"reason":"syntax"},"stream":"S"}`, 2, carries},
		{"neither", h + `{"rejected":{"reason":"syntax"}}`, 2, carries},
		{"an unknown stream", h + rejectedLine("Z", `{"reason":"syntax"}`, recordingStart), 2, `unknown stream "Z"`},
		{"a derived stream", h + rejectedLine("D", `{"reason":"syntax"}`, recordingStart), 2,
			`stream "D" is a rule's output; a log holds source streams only`},
		{"a nested decode fault", h + rejectedLine("S", `{"reason":1}`, recordingStart), 2,
			`the rejected record: attribute "reason" (string) at offset 10: want a string, found a number "1"`},
		{"a nested unknown key", h + rejectedLine("S", `{"reason":"syntax","x":1}`, recordingStart), 2,
			"the rejected record has a key other than reason and attr"},
		{"a bogus reason", h + rejectedLine("S", `{"reason":"bogus"}`, recordingStart), 2,
			`the rejected record's reason "bogus" is none of syntax, type, missing, null`},
		{"syntax with an attr", h + rejectedLine("S", `{"attr":"k","reason":"syntax"}`, recordingStart), 2,
			"a syntax fault names no attribute"},
		{"type without an attr", h + rejectedLine("S", `{"reason":"type"}`, recordingStart), 2, "a type fault names its attribute"},
		{"an arrival before the start", h + rejectedLine("S", `{"attr":"k","reason":"type"}`, beforeStart), 2,
			"an arrival before the previous arrival or tick"},
	})
	ms := func(s string) int64 { // the header's start, read the reader's own way
		recs := readAllRecords(t, readerTestApp(t), `{"recording":{"start":"`+s+`"}}`)
		return recs[0].Time
	}
	t0 := ms(recordingStart)
	cases := []struct {
		fault  string
		reason event.DecodeReason
		attr   string
	}{
		{`{"reason":"syntax"}`, event.DecodeSyntax, ""},
		{`{"attr":"k","reason":"type"}`, event.DecodeType, "k"},
		{`{"attr":"k","reason":"missing"}`, event.DecodeMissing, "k"},
		{`{"attr":"k","reason":"null"}`, event.DecodeNull, "k"},
	}
	for _, c := range cases {
		recs := readAllRecords(t, readerTestApp(t), h+rejectedLine("A", c.fault, recordingStart))
		want := Record{Line: 2, Kind: RecRejected, Stream: 1, Arrival: t0, Reason: c.reason, Attr: c.attr}
		if len(recs) != 2 || recs[1].Line != want.Line || recs[1].Kind != want.Kind || recs[1].Stream != want.Stream ||
			recs[1].Arrival != want.Arrival || recs[1].Reason != want.Reason || recs[1].Attr != want.Attr {
			t.Errorf("rejected %s = %+v; want %+v", c.fault, recs, want)
		}
	}
}

// TestReaderNamesTheFirstFaultOfARejectedRecord: one two-fault case per adjacent boundary of the rejected record's
// checks (the checks keep their written order: the stream, then rejectedFault's decode fault, unknown key, reason, and its two
// attribute rules, then advance).
func TestReaderNamesTheFirstFaultOfARejectedRecord(t *testing.T) {
	t.Parallel()
	h := recordingHeader + "\n"
	checkFaults(t, []faultCase{
		{"an unknown stream before a decode fault", h + rejectedLine("Z", `{"reason":1}`, recordingStart), 2, `unknown stream "Z"`},
		{"a decode fault before an unknown key", h + rejectedLine("S", `{"reason":1,"x":1}`, recordingStart), 2,
			`the rejected record: attribute "reason" (string) at offset 10: want a string, found a number "1"`},
		{"an unknown key before a bogus reason", h + rejectedLine("S", `{"reason":"bogus","x":1}`, recordingStart), 2,
			"the rejected record has a key other than reason and attr"},
		{"a bogus reason before the attribute rule", h + rejectedLine("S", `{"attr":"k","reason":"bogus"}`, recordingStart), 2,
			`the rejected record's reason "bogus" is none of syntax, type, missing, null`},
		{"syntax with an attr before an early arrival", h + rejectedLine("S", `{"attr":"k","reason":"syntax"}`, beforeStart), 2,
			"a syntax fault names no attribute"},
		{"type without an attr before an early arrival", h + rejectedLine("S", `{"reason":"type"}`, beforeStart), 2,
			"a type fault names its attribute"},
	})
}

// TestReaderRefusesAPutRowWithAnUndeclaredColumn: a put row with a column the table does not declare
// (tableRow, the put side).
func TestReaderRefusesAPutRowWithAnUndeclaredColumn(t *testing.T) {
	t.Parallel()
	checkFaults(t, []faultCase{{"undeclared column", `{"table":"T","op":"put","row":{"k":"a","v":1,"z":2}}`, 1,
		`table "T": the row has a column the table does not declare`}})
}

// TestReaderRefusesTheFlagsNameOutsideAnEvent: the key text_invisibles, written plainly or with an escape, is an
// unknown key in every record that is no event: the envelope, the recording header, a rejected record and a table's row
// that declares no such column. A delete row takes it only as a key column. Under an event's attrs it is still the
// engine's flag: read over, and noted.
func TestReaderRefusesTheFlagsNameOutsideAnEvent(t *testing.T) {
	t.Parallel()
	h := recordingHeader + "\n"
	for _, key := range []string{`"text_invisibles":true`, `"text\u005finvisibles":null`} {
		const envelope = "a key the log format does not define"
		checkFaults(t, []faultCase{
			{"the envelope of a table record, " + key, `{"table":"T","op":"put","row":{"k":"a","v":1},` + key + `}`, 1,
				envelope},
			{"the envelope of an event, " + key, `{"stream":"S","attrs":{"k":"a","ts":"` + recordingStart + `"},` + key + `}`, 1,
				envelope},
			{"the envelope of a stop, " + key, h + `{"stop":true,` + key + `}`, 2, envelope},
			{"the recording header, " + key, `{"recording":{"start":"` + recordingStart + `",` + key + `}}`, 1,
				"the recording header has a key other than start"},
			{"a rejected record, " + key, h + rejectedLine("S", `{"reason":"syntax",`+key+`}`, recordingStart), 2,
				"the rejected record has a key other than reason and attr"},
			{"a put row, " + key, `{"table":"T","op":"put","row":{"k":"a","v":1,` + key + `}}`, 1,
				`table "T": the row has a column the table does not declare`},
			{"a delete row, " + key, `{"table":"T","op":"delete","row":{"k":"a",` + key + `}}`, 1,
				`table "T": a delete row holds only the key columns`},
		})
		declared := &App{Tables: []Table{{Name: "N", Key: []string{"k"}, Attrs: []event.Attr{{Name: "k", Type: event.TString},
			{Name: event.InvisiblesAttr, Type: event.TBool, Optional: true}}}}}
		le := firstLoadError(t, declared, `{"table":"N","op":"delete","row":{"k":"a",`+key+`}}`)
		if want := `table "N": a delete row holds only the key columns`; le.Line != 1 || le.Msg != want {
			t.Errorf("a delete row with the declared column that is no key = line %d %q; want line 1 %q", le.Line, le.Msg, want)
		}
		recs := readAllRecords(t, readerTestApp(t), `{"stream":"S","attrs":{"k":"a","ts":"`+recordingStart+`",`+key+`}}`)
		if len(recs) != 1 || recs[0].Kind != RecEvent || !recs[0].Info.Reserved || recs[0].Info.Unknown != 0 {
			t.Errorf("an event whose attrs hold %s = %+v; want one event, the flag noted and no unknown key", key, recs)
		}
	}
}

// TestReaderChecksAnEventsKeys: every operand of the seven checks in eventKeys and arrivalKeys, refused
// and accepted.
func TestReaderChecksAnEventsKeys(t *testing.T) {
	t.Parallel()
	h := recordingHeader + "\n"
	sEv := `{"stream":"S","attrs":{"k":"a","ts":"` + recordingStart + `"}`
	aEv := `{"stream":"A","attrs":{"k":"a"}`
	checkFaults(t, []faultCase{
		{"an arrival stream without ts", aEv + `}`, 1, "stream \"A\" is `time arrival`: its events carry ts"},
		{"an attribute stream with ts", sEv + `,"ts":"` + recordingStart + `"}`, 1,
			`ts on stream "S", whose time is its attribute "ts"`},
		{"arrival with no header", sEv + `,"arrival":"` + recordingStart + `"}`, 1, "arrival in a log without a recording header"},
		{"arrival on an arrival stream in a recording", h + aEv + `,"ts":"` + recordingStart + `","arrival":"` + recordingStart + `"}`, 2,
			"arrival on `time arrival` stream \"A\": its ts is the arrival"},
		{"a recording's attribute-time event without arrival", h + sEv + `}`, 2, "an event in a recording carries arrival"},
		{"a present but empty batch", sEv + `,"batch":""}`, 1, "an empty batch id"},
	})
	for _, log := range []string{
		aEv + `,"ts":"` + recordingStart + `"}`,     // an arrival stream with ts
		sEv + `}`,                                   // an attribute stream without ts
		sEv + `,"batch":"b"}`,                       // a non-empty batch
		h + aEv + `,"ts":"` + recordingStart + `"}`, // a recording's arrival-stream event
		h + sEv + `,"arrival":"` + recordingStart + `","batch":"b"}`, // a recording's attribute-time event with arrival
	} {
		recs := readAllRecords(t, readerTestApp(t), log)
		last := recs[len(recs)-1]
		wantBatch := ""
		if strings.Contains(log, `"batch":"b"`) {
			wantBatch = "b"
		}
		if last.Kind != RecEvent || last.Event.BatchID != wantBatch {
			t.Errorf("log %q: last record %+v; want an event with batch %q", log, last, wantBatch)
		}
	}
}

// TestReaderNamesTheFirstFaultOfAnEvent: an event's checks keep their written order — one
// two-fault case per adjacent boundary of the stream check, eventKeys, arrivalKeys, the payload and the arrival.
func TestReaderNamesTheFirstFaultOfAnEvent(t *testing.T) {
	t.Parallel()
	h := recordingHeader + "\n"
	checkFaults(t, []faultCase{
		{"an unknown stream before no attrs", `{"stream":"Z"}`, 1, `unknown stream "Z"`},
		{"no attrs before an empty batch", `{"stream":"S","batch":""}`, 1, "an event needs attrs"},
		{"no attrs before an arrival stream without ts", `{"stream":"A"}`, 1, "an event needs attrs"},
		{"no ts before arrival with no header", `{"stream":"A","attrs":{"k":"a"},"arrival":"` + recordingStart + `"}`, 1,
			"stream \"A\" is `time arrival`: its events carry ts"},
		{"ts on an attribute stream before arrival with no header",
			`{"stream":"S","attrs":{"k":"a","ts":"` + recordingStart + `"},"ts":"` + recordingStart + `","arrival":"` + recordingStart + `"}`, 1,
			`ts on stream "S", whose time is its attribute "ts"`},
		{"arrival with no header before an empty batch",
			`{"stream":"S","attrs":{"k":"a","ts":"` + recordingStart + `"},"arrival":"` + recordingStart + `","batch":""}`, 1,
			"arrival in a log without a recording header"},
		{"arrival on an arrival stream before an empty batch",
			h + `{"stream":"A","attrs":{"k":"a"},"ts":"` + recordingStart + `","arrival":"` + recordingStart + `","batch":""}`, 2,
			"arrival on `time arrival` stream \"A\": its ts is the arrival"},
		{"no arrival in a recording before an empty batch",
			h + `{"stream":"S","attrs":{"k":"a","ts":"` + recordingStart + `"},"batch":""}`, 2, "an event in a recording carries arrival"},
		{"an empty batch before a payload fault", `{"stream":"A","attrs":{"k":null},"ts":"` + recordingStart + `","batch":""}`, 1,
			"an empty batch id"},
		{"a payload fault before an early arrival",
			h + `{"stream":"A","attrs":{"k":null},"ts":"` + beforeStart + `"}`, 2,
			`the payload fails stream "A"'s schema: attribute "k" (string) at offset 5 is null`},
	})
}
