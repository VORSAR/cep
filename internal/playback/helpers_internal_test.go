package playback

// The internal test package's shared helpers: schemas and values, the two-table app, a failing writer, and the
// reader test app with the log fixtures and fault checks the reader tests share.

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/plan"
)

// mustSchema builds a schema the test needs, failing the test if event.NewSchema refuses it.
func mustSchema(t testing.TB, stream string, timeAttr int, attrs ...event.Attr) event.Schema {
	t.Helper()
	s, err := event.NewSchema(stream, attrs, timeAttr)
	if err != nil {
		t.Fatalf("event.NewSchema(%q): %v", stream, err)
	}
	return s
}

func intValue(i int64) event.Value { return event.Value{Kind: event.TInt, I: i} }

func strValue(s string) event.Value { return event.Value{Kind: event.TString, Str: s} }

// twoTableApp is an app of one table T(k string, v int) keyed by k, and a second table U(a string, b int, c int) keyed
// by (c, a): a key written in another order than its columns.
func twoTableApp() *plan.App {
	return &plan.App{Tables: []plan.Table{
		{Name: "T", Attrs: []event.Attr{{Name: "k", Type: event.TString}, {Name: "v", Type: event.TInt}}, Key: []string{"k"}},
		{Name: "U", Attrs: []event.Attr{{Name: "a", Type: event.TString}, {Name: "b", Type: event.TInt}, {Name: "c",
			Type: event.TInt}}, Key: []string{"c", "a"}},
	}}
}

// failingWriter fails every Write with err and counts the calls.
type failingWriter struct {
	err    error
	writes int
}

func (w *failingWriter) Write([]byte) (int, error) { w.writes++; return 0, w.err }

var errTestWrite = errors.New("the test writer's failure")

// The reader nets' times: recordingStart is the recording's start, beforeStart one millisecond earlier.
const (
	recordingStart  = "2026-01-01T10:00:00.000Z"
	beforeStart     = "2026-01-01T09:59:59.999Z"
	recordingHeader = `{"recording":{"start":"` + recordingStart + `"}}`
)

// readerTestApp reads against S(k string, ts timestamp) timed by ts, A(k string) of `time arrival`, a derived D(k
// string), and the table T(k string, v int) keyed by k.
func readerTestApp(t testing.TB) *App {
	t.Helper()
	k := event.Attr{Name: "k", Type: event.TString}
	return &App{
		Streams: []Stream{
			{Schema: mustSchema(t, "S", 1, k, event.Attr{Name: "ts", Type: event.TTimestamp})},
			{Schema: mustSchema(t, "A", event.ArrivalTime, k)},
			{Schema: mustSchema(t, "D", event.ArrivalTime, k), Derived: true},
		},
		Tables: []Table{{Name: "T", Attrs: []event.Attr{k, {Name: "v", Type: event.TInt}}, Key: []string{"k"}}},
	}
}

// firstLoadError reads log to its first fault and returns it as a *LoadError; the test fails if there is none.
func firstLoadError(t testing.TB, app *App, log string) *LoadError {
	t.Helper()
	rd, err := NewReader(strings.NewReader(log), app)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	for {
		_, err := rd.Next()
		if errors.Is(err, io.EOF) {
			t.Fatalf("log %q read to its end; want a fault", log)
		}
		if err != nil {
			le, ok := errors.AsType[*LoadError](err)
			if !ok {
				t.Fatalf("log %q: %v (%T); want a *LoadError", log, err, err)
			}
			return le
		}
	}
}

// faultCase is a log and the fault it must stop at.
type faultCase struct {
	name string
	log  string
	line int
	msg  string
}

func checkFaults(t *testing.T, cases []faultCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			le := firstLoadError(t, readerTestApp(t), c.log)
			if le.Line != c.line || le.Msg != c.msg {
				t.Errorf("fault = line %d %q; want line %d %q", le.Line, le.Msg, c.line, c.msg)
			}
		})
	}
}
