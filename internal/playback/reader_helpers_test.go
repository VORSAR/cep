package playback_test

// The reader tests' shared helpers: the app the edge cases read against, reading a log to its end, and the fault
// and clean-read checks.

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
)

const backslash = "\\"

// readerApp: stream A (ts timestamp, k string, x optional string), stream R (`time arrival`: k string), table T (x
// optional string, the key; n int) and table U (x string, the key; n optional int).
func readerApp(t testing.TB) *playback.App {
	t.Helper()
	return &playback.App{
		Streams: []playback.Stream{
			{Schema: ldSchema(t, "A", 0, event.Attr{Name: "ts", Type: event.TTimestamp}, event.Attr{Name: "k", Type: event.TString},
				event.Attr{Name: "x", Type: event.TString, Optional: true}), Delay: 1000, IdleAfter: 5000},
			{Schema: ldSchema(t, "R", event.ArrivalTime, event.Attr{Name: "k", Type: event.TString})},
		},
		Tables: []playback.Table{
			{Name: "T", Attrs: []event.Attr{{Name: "x", Type: event.TString, Optional: true}, {Name: "n", Type: event.TInt}}, Key: []string{"x"}},
			{Name: "U", Attrs: []event.Attr{{Name: "x", Type: event.TString}, {Name: "n", Type: event.TInt, Optional: true}}, Key: []string{"x"}},
		},
	}
}

// readAll reads every record of log up to the first error (io.EOF at a clean end).
func readAll(t testing.TB, app *playback.App, log string) ([]playback.Record, error) {
	t.Helper()
	r, err := playback.NewReader(strings.NewReader(log), app)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	var recs []playback.Record
	for {
		rec, err := r.Next()
		if err != nil {
			return recs, err
		}
		recs = append(recs, rec)
	}
}

// wantLoadFault asserts log faults with a *LoadError at line.
func wantLoadFault(t *testing.T, app *playback.App, what, log string, line int) {
	t.Helper()
	_, err := readAll(t, app, log)
	var le *playback.LoadError
	if !errors.As(err, &le) || le.Line != line {
		t.Errorf("%s: want a *LoadError at line %d, got %v", what, line, err)
	}
}

// wantCleanRead asserts log reads to its end with n records.
func wantCleanRead(t *testing.T, app *playback.App, what, log string, n int) []playback.Record {
	t.Helper()
	recs, err := readAll(t, app, log)
	if !errors.Is(err, io.EOF) || len(recs) != n {
		t.Errorf("%s: want %d records and EOF, got %d and %v", what, n, len(recs), err)
	}
	return recs
}
