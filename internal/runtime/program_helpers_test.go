package runtime_test

// Helpers that build a program from rule text and drive it through the one-thread Sync path, copies of the playback
// tests' helpers of the same names, and the keyed alert program and its event that the Sync allocation and rate-limit
// tests share.

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/parser"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/runtime"
	"github.com/vorsar/cep/internal/table"
	"github.com/vorsar/cep/internal/validate"
)

// buildProgram is parse → validate.Check → plan.Build; a panic in plan.Build fails the test with its value.
func buildProgram(t testing.TB, name, src string) (p *plan.App) {
	t.Helper()
	res, err := parser.Parse(name, src)
	if err != nil {
		t.Fatalf("%s: parse: %v", name, err)
	}
	app, diags := validate.Check(res.App, validate.Options{})
	if app == nil {
		t.Fatalf("%s: validate.Check refused the program: %v", name, diags)
	}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("plan.Build panicked: %v", r)
		}
	}()
	p, err = plan.Build(app)
	if err != nil || p == nil {
		t.Fatalf("%s: plan.Build: %v, %v", name, p, err)
	}
	return p
}

func exampleSource(t testing.TB, file string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("../../docs/language/examples", file))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// newFixtureSync is a fixture-mode Sync over p with fresh tables.
func newFixtureSync(t testing.TB, p *plan.App, out func(event.Event)) *runtime.Sync {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("runtime.Sync panicked: %v", r)
		}
	}()
	s, err := runtime.NewSync(runtime.FromPlan(p, freshTables(t, p), nil), 0, true, out)
	if err != nil {
		t.Fatalf("NewSync: %v", err)
	}
	return s
}

// stepSyncEvent is one Sync event step, with an empty event.Decoded.
func stepSyncEvent(s *runtime.Sync, e *event.Event, arrival int64) (bool, []clock.WMAdvance) {
	return s.Event(e, arrival, event.Decoded{})
}

func freshTables(t testing.TB, p *plan.App) *table.Set {
	t.Helper()
	var tabs []*table.Table
	for _, tb := range p.Tables {
		x, err := table.New(tb.Name, tb.Attrs, tb.Key)
		if err != nil {
			t.Fatal(err)
		}
		tabs = append(tabs, x)
	}
	return table.NewSet(tabs)
}

// rfc3339Millis renders ms as RFC 3339 UTC with milliseconds.
func rfc3339Millis(ms int64) string {
	return time.UnixMilli(ms).UTC().Format("2006-01-02T15:04:05.000Z")
}

// rtMin is one minute in ms.
const rtMin = 60 * rtSec

// keyedAlertProgram: one keyed plain rule that passes n > 100 and gives a key at most one output in 5 minutes; a second
// stream, so a fixture's virtual floor moves too.
const keyedAlertProgram = `language cep/0.1;

stream S (k string, n int, ts timestamp)
  time ts watermark bounded 1 min;

stream T (k string, ts timestamp)
  time ts watermark ascending;

stream O (k string, n int, ts timestamp);

rule Keyed
  intent 'Alert per key when n is large.'
  partition by k of S ttl 10 min
  from S[n > 100]
  select k, n
  output first every 5 min
  insert into O;
`

func keyedEvent(k string, n, ts int64) event.Event {
	return event.Event{StreamID: 0, Ts: ts, Values: []event.Value{rtStr(k), {Kind: event.TInt, I: n}, {Kind: event.TTimestamp, T: ts}}}
}
