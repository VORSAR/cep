package playback_test

// Edge cases of the reader, the driver, the encoder, the trace and Replay. A JSON escape is written as backslash+"u…" so
// no escape sequence is ever typed into this file.

import (
	"testing"

	"github.com/vorsar/cep/internal/playback"
)

// TestBreakitGuardReaderEdges: the reader's line-level and envelope edges, one subtest per case: each log faults with
// a *LoadError at its line, or reads to its end with its number of records and passes the case's own check.
func TestBreakitGuardReaderEdges(t *testing.T) {
	app := bkApp(t)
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
				bkFault(t, app, c.what, c.log, c.at)
				return
			}
			recs := bkClean(t, app, c.what, c.log, c.at)
			if c.check != nil {
				c.check(t, recs)
			}
		})
	}
}
