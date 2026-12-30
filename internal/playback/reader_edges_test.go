package playback_test

// The reader's edges: each line-level and envelope edge case, an offset timestamp outside the encodable years, a
// line of the maximum length and one byte more, and records that share no slices.

import (
	"errors"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/playback"
)

// TestAnOffsetTimestampOutsideTheEncodableYearsKeepsTheRoundTrip: an RFC 3339 time whose offset puts the instant before
// 0000-01-01T00:00:00Z or after 9999-12-31T23:59:59.999Z is refused by the reader, or read into an event that
// AppendEvent encodes into a line the Reader reads back with the same Ts. The encoder's round trip: "for every event a
// Reader accepts, AppendEvent gives a line the Reader reads back".
func TestAnOffsetTimestampOutsideTheEncodableYearsKeepsTheRoundTrip(t *testing.T) {
	app := readerApp(t)
	for _, ts := range []string{"0000-01-01T00:00:00+00:01", "9999-12-31T23:59:59.999-00:01"} {
		line := `{"stream":"A","attrs":{"ts":"` + ts + `","k":"a"}}`
		recs, err := ldRecords(t, app, line+"\n")
		if len(recs) != 1 {
			t.Logf("%s: the reader refuses it (%v): the round trip holds for this case", ts, err)
			continue
		}
		e := recs[0].Event
		out, err := playback.AppendEvent(nil, app.Streams[0].Schema, e)
		if err != nil {
			t.Errorf("ts %s: the Reader accepts the event (Ts %d ms) but AppendEvent refuses it: %v; want every event the Reader accepts to encode back (the round trip)", ts, e.Ts, err)
			continue
		}
		back, err := ldRecords(t, app, string(out)+"\n")
		if len(back) != 1 || back[0].Event.Ts != e.Ts {
			t.Errorf("ts %s: round trip %s read back as %v, %v", ts, out, back, err)
		}
	}
}

// TestReaderReadsAMaxLengthLineAndRefusesOneByteMore: a line of exactly 16 MiB (its CRLF excluded) is read; one byte more is a fault at its
// line; the fault stops the reader and Next keeps returning it.
func TestReaderReadsAMaxLengthLineAndRefusesOneByteMore(t *testing.T) {
	if testing.Short() {
		t.Skip("16 MiB lines")
	}
	app := readerApp(t)
	head, tail := `{"stream":"R","ts":"2026-01-01T10:00:00Z","attrs":{"k":"`, `"}}`
	const maxLine = 16 << 20
	exact := head + strings.Repeat("a", maxLine-len(head)-len(tail)) + tail
	wantCleanRead(t, app, "exactly 16 MiB, CRLF", "\n"+exact+"\r\n", 1)
	over := head + strings.Repeat("a", maxLine+1-len(head)-len(tail)) + tail
	r, err := playback.NewReader(strings.NewReader("\n"+over+"\n"+exact+"\n"), app)
	if err != nil {
		t.Fatal(err)
	}
	_, e1 := r.Next()
	_, e2 := r.Next()
	var le *playback.LoadError
	if !errors.As(e1, &le) || le.Line != 2 || e1 != e2 {
		t.Errorf("16 MiB + 1: want one *LoadError at line 2, twice; got %v then %v", e1, e2)
	}
}

// TestReaderRecordsShareNoSlices: every slice in a Record is fresh (no aliasing between records).
func TestReaderRecordsShareNoSlices(t *testing.T) {
	app := readerApp(t)
	log := `{"stream":"A","attrs":{"ts":"2026-01-01T10:00:00Z","k":"a","x":"p"}}` + "\n" +
		`{"stream":"A","attrs":{"ts":"2026-01-01T10:00:01Z","k":"b","x":"q"}}` + "\n" +
		`{"table":"U","op":"put","row":{"x":"r","n":1}}` + "\n" + `{"table":"U","op":"put","row":{"x":"s","n":2}}` + "\n"
	recs := wantCleanRead(t, app, "four records", log, 4)
	if len(recs) != 4 {
		return
	}
	recs[0].Event.Values[1].Str = "MUT"
	recs[2].Row[0].Str = "MUT"
	if recs[1].Event.Values[1].Str != "b" || recs[3].Row[0].Str != "s" {
		t.Errorf("a record's slice aliases another's: %v %v", recs[1].Event.Values, recs[3].Row)
	}
}

// TestReaderReadsOrRefusesEachLineAndEnvelopeEdge: the reader's line-level and envelope edges, one subtest per case: each log faults with
// a *LoadError at its line, or reads to its end with its number of records and passes the case's own check.
func TestReaderReadsOrRefusesEachLineAndEnvelopeEdge(t *testing.T) {
	app := readerApp(t)
	ev := `{"stream":"R","ts":"2026-01-01T10:00:00Z","attrs":{"k":"a"}}`
	hdr := `{"recording":{"start":"2026-01-01T10:00:00Z"}}`
	cases := []struct {
		what  string
		log   string
		fault bool // the log faults at line at; else it reads clean with at records
		at    int
		check func(t *testing.T, recs []playback.Record)
	}{
		{what: "a BOM in the middle", log: ev + "\n\xef\xbb\xbf" + ev + "\n", fault: true, at: 2},
		{what: "a NUL byte", log: ev + "\n" + `{"stream":"R","ts":"2026-01-01T10:00:00Z","attrs":{"k":"a` + "\x00" + `"}}` + "\n", fault: true, at: 2},
		{what: "a NUL between records", log: ev + "\x00\n", fault: true, at: 1},
		{what: "a lone CR between two records", log: ev + "\r" + ev + "\n", fault: true, at: 1},
		{what: "CR CR LF", log: ev + "\r\r\n", at: 1},
		{what: "a last line with no newline, CR-ended", log: ev + "\n" + ev + "\r", at: 2},
		{what: `"stop":false`, log: hdr + "\n" + `{"stop":false}` + "\n", fault: true, at: 2},
		{what: `"stop":"true"`, log: hdr + "\n" + `{"stop":"true"}` + "\n", fault: true, at: 2},
		{what: "a record after stop", log: hdr + "\n" + `{"stop":true}` + "\n\n" + `{"tick":"2026-01-01T10:00:01Z"}` + "\n", fault: true, at: 4},
		{what: "blank lines after stop", log: hdr + "\n" + `{"stop":true}` + "\n \n\t\n", at: 2},
		{what: "a header after blank lines", log: "\n \n" + hdr + "\n", at: 1},
		{what: "a second header", log: hdr + "\n" + hdr + "\n", fault: true, at: 2},
		{what: "an arrival equal to the previous tick", log: hdr + "\n" + `{"tick":"2026-01-01T10:00:05Z"}` + "\n" +
			`{"stream":"A","arrival":"2026-01-01T10:00:05Z","attrs":{"ts":"2026-01-01T09:00:00Z","k":"a"}}` + "\n" +
			`{"tick":"2026-01-01T10:00:05Z"}` + "\n", at: 4, check: func(t *testing.T, recs []playback.Record) {
			if len(recs) == 4 && recs[2].Arrival != recs[1].Time {
				t.Errorf("arrival %d, want the tick's %d", recs[2].Arrival, recs[1].Time)
			}
		}},
		{what: "an arrival before the previous tick", log: hdr + "\n" + `{"tick":"2026-01-01T10:00:05Z"}` + "\n" +
			`{"stream":"A","arrival":"2026-01-01T10:00:04.999Z","attrs":{"ts":"2026-01-01T09:00:00Z","k":"a"}}` + "\n", fault: true, at: 3},
		{what: "repeated keys: the last wins", log: `{"stream":"A","stream":"R","ts":"2026-01-01T10:00:00Z","attrs":{"ts":"bad"},"attrs":{"k":"z"}}` + "\n", at: 1,
			check: func(t *testing.T, recs []playback.Record) {
				if len(recs) == 1 && (recs[0].Event.StreamID != 1 || recs[0].Event.Values[0].Str != "z") {
					t.Errorf("repeated keys: got stream %d values %v, want R and k z", recs[0].Event.StreamID, recs[0].Event.Values)
				}
			}},
		{what: "a put with its optional key column null", log: `{"table":"T","op":"put","row":{"x":null,"n":1}}` + "\n", fault: true, at: 1},
		{what: "a put with its optional key column absent", log: `{"table":"T","op":"put","row":{"n":1}}` + "\n", fault: true, at: 1},
		{what: "a delete with its key null", log: `{"table":"T","op":"delete","row":{"x":null}}` + "\n", fault: true, at: 1},
		{what: "a delete with a non-key column", log: `{"table":"U","op":"delete","row":{"x":"a","n":1}}` + "\n", fault: true, at: 1},
		{what: "attrs as an array", log: `{"stream":"R","ts":"2026-01-01T10:00:00Z","attrs":["k"]}` + "\n", fault: true, at: 1},
		{what: "a header as an array", log: `{"recording":["2026-01-01T10:00:00Z"]}` + "\n", fault: true, at: 1},
		{what: "a header start with a second key", log: `{"recording":{"start":"2026-01-01T10:00:00Z","x":1}}` + "\n", fault: true, at: 1},
		{what: "a stream and a table key", log: `{"table":"U","op":"put","row":{"x":"a"},"stream":"R"}` + "\n", fault: true, at: 1},
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			if c.fault {
				wantLoadFault(t, app, c.what, c.log, c.at)
				return
			}
			recs := wantCleanRead(t, app, c.what, c.log, c.at)
			if c.check != nil {
				c.check(t, recs)
			}
		})
	}
}
