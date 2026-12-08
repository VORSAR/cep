package playback_test

// The reader's edges: an offset timestamp outside the encodable years, a line of the maximum length and one byte more,
// and records that share no slices.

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
	app := bkApp(t)
	for _, ts := range []string{"0000-01-01T00:00:00+00:01", "9999-12-31T23:59:59.999-00:01"} {
		line := `{"stream":"A","attrs":{"ts":"` + ts + `","k":"a"}}`
		recs, err := readAll(t, app, line+"\n")
		if len(recs) != 1 {
			t.Logf("%s: the reader refuses it (%v): the round trip holds for this case", ts, err)
			continue
		}
		e := recs[0].Event
		out, err := playback.AppendEvent(nil, app.Streams[0].Schema, e)
		if err != nil {
			t.Errorf("ts %s: the Reader accepts the event (Ts %d ms) but AppendEvent refuses it: %v (design §5.4 round trip)", ts, e.Ts, err)
			continue
		}
		back, err := readAll(t, app, string(out)+"\n")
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
	app := bkApp(t)
	head, tail := `{"stream":"R","ts":"2026-01-01T10:00:00Z","attrs":{"k":"`, `"}}`
	const maxLine = 16 << 20
	exact := head + strings.Repeat("a", maxLine-len(head)-len(tail)) + tail
	bkClean(t, app, "exactly 16 MiB, CRLF", "\n"+exact+"\r\n", 1)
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
	app := bkApp(t)
	log := `{"stream":"A","attrs":{"ts":"2026-01-01T10:00:00Z","k":"a","x":"p"}}` + "\n" +
		`{"stream":"A","attrs":{"ts":"2026-01-01T10:00:01Z","k":"b","x":"q"}}` + "\n" +
		`{"table":"U","op":"put","row":{"x":"r","n":1}}` + "\n" + `{"table":"U","op":"put","row":{"x":"s","n":2}}` + "\n"
	recs := bkClean(t, app, "four records", log, 4)
	if len(recs) != 4 {
		return
	}
	recs[0].Event.Values[1].Str = "MUT"
	recs[2].Row[0].Str = "MUT"
	if recs[1].Event.Values[1].Str != "b" || recs[3].Row[0].Str != "s" {
		t.Errorf("a record's slice aliases another's: %v %v", recs[1].Event.Values, recs[3].Row)
	}
}
