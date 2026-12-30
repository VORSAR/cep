package playback_test

// The registry of pattern cases. A row is one small program with a pattern, one short log, and the whole result the two
// must give: every alert with its time, its identity and its evidence byte for byte, and every counter of the rule. The
// results are worked out by hand from the language's rules, never read off a run, so the rows can stand before the
// engine runs a pattern: until then a row proves that its program passes every check and is refused for its pattern
// alone, and that its log can be read. The rows live in one file per namespace, semantics_pattern_cases_<name>_test.go,
// and patternNamespaces joins them.

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/model"
	"github.com/vorsar/cep/internal/parser"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/playback"
	"github.com/vorsar/cep/internal/runtime"
	"github.com/vorsar/cep/internal/validate"
)

// patternsRun says that plan.Build accepts a pattern body. While it does not, each row expects the refusal; once it
// does, each row runs and is compared with its whole result.
const patternsRun = false

// patternNamespaces is every namespace of the registry: a new file of rows adds its own here, and nowhere else.
func patternNamespaces(t testing.TB) []patternNamespace {
	t.Helper()
	return []patternNamespace{planPatternCases(t), examplePatternCases(t), restartPatternCases(t)}
}

// patternNamespace is one file's rows with what they must add up to, so that no row is dropped, and no expected alert
// taken away, without a change of these numbers.
type patternNamespace struct {
	name             string
	rows             []patternCase
	ids              string // the rows' names in their order, a space between two
	alerting, silent int    // the rows that expect an alert, and those that expect none
	alerts           int    // the alerts all rows expect together
}

// patternCase is one row.
type patternCase struct {
	id string // its namespace, a slash, its name in it
	patternRun
	control patternControl // for a row that expects no alert; empty for every other row
}

// patternRun is a program, its log, and the whole result of the two.
type patternRun struct {
	program string
	log     string
	want    patternResult
}

// patternControl is a silent row's log or program with one thing changed, after which it must alert: a row that is
// silent because nothing in it can match would otherwise pass for ever.
type patternControl struct {
	change string // what is changed, in words
	patternRun
}

// patternResult is all that a run gives.
type patternResult struct {
	Alerts     []patternAlert // in the order they came out
	Counters   patternCounters
	StreamLate int64 // events dropped as late by their own stream, over all streams
}

// patternAlert is one output of a rule. Its fields are exported for the comparison, which goes through all of them.
type patternAlert struct {
	Stream   string // the stream it was inserted into
	At       int64  // the event time it carries
	Stamp    int64  // its ts attribute, which the engine fills
	Identity string // the other attributes but the evidence, name=value, in the order the stream declares them
	Evidence string // its chain, the bytes
}

// patternCounters is the whole of a rule's statistics in a row's own type.
type patternCounters struct {
	ConstructLate, Purged, KeyErrors, Panics int64
	Suppressed, Errored, OutboxHigh          int64
	FailedOutputs                            int64 // outputs that were due and could not be made
	MatchesHigh                              int64 // the most matches one key held open at once
	MatchesSkipped                           int64 // matches dropped because another match of their key was accepted
}

// patternCountersOf is the one place where a row's counters are read from the engine's.
// TestPatternCaseCountersAreTheWholeRuleStats fails when the runtime reports a counter that is not read here.
func patternCountersOf(rs runtime.RuleStats) patternCounters {
	return patternCounters{
		ConstructLate: rs.ConstructLate, Purged: rs.Purged, KeyErrors: rs.KeyErrors, Panics: rs.Panics,
		Suppressed: rs.Suppressed, Errored: rs.Errored, OutboxHigh: rs.OutboxHigh,
		FailedOutputs: rs.FailedOutputs, MatchesHigh: rs.MatchesHigh, MatchesSkipped: rs.MatchesSkipped,
	}
}

// patternRecord is one input event as its row writes it. attrs holds every attribute its stream declares, sorted by
// name, in the form the language gives an event's text; the log's line and the evidence are both made from it, so
// no expected byte comes from the engine's writer.
type patternRecord struct {
	id     string // the row's name for it, whether or not an attribute holds it too
	stream string
	attrs  string
}

func (r patternRecord) line() string {
	return `{"stream":"` + r.stream + `","attrs":{` + r.attrs + `}}`
}

// captured is the record's entry in a chain, taken by the step named step.
func (r patternRecord) captured(step string) string {
	return `{"attrs":{` + r.attrs + `},"step":"` + step + `","stream":"` + r.stream + `"}`
}

// patternLog is the records as a log, in the order they arrive.
func patternLog(records []patternRecord) string {
	lines := make([]string, len(records))
	for i, r := range records {
		lines[i] = r.line()
	}
	return ldLog(lines...)
}

// patternRecordOf is the record named id.
func patternRecordOf(t testing.TB, records []patternRecord, id string) patternRecord {
	t.Helper()
	for _, r := range records {
		if r.id == id {
			return r
		}
	}
	t.Fatalf("no event %s in the log", id)
	return patternRecord{}
}

// patternEvidence is a chain's text: its entries, in step order.
func patternEvidence(entries ...string) string { return "[" + strings.Join(entries, ",") + "]" }

// patternDifferences names every place where got is not want; it names none when got is the whole of want.
func patternDifferences(want, got patternResult) []string {
	var differences []string
	if len(got.Alerts) != len(want.Alerts) {
		differences = append(differences, fmt.Sprintf("%d alerts, want %d", len(got.Alerts), len(want.Alerts)))
	}
	for i := range min(len(want.Alerts), len(got.Alerts)) {
		differences = append(differences, fieldDifferences(fmt.Sprintf("alert %d: ", i+1), want.Alerts[i], got.Alerts[i])...)
	}
	differences = append(differences, fieldDifferences("", want.Counters, got.Counters)...)
	if got.StreamLate != want.StreamLate {
		differences = append(differences, fmt.Sprintf("StreamLate is %d, want %d", got.StreamLate, want.StreamLate))
	}
	return differences
}

// fieldDifferences names each field of a struct in which got is not want, so that a field added to the struct is
// compared from then on.
func fieldDifferences[T any](where string, want, got T) []string {
	var differences []string
	w, g := reflect.ValueOf(want), reflect.ValueOf(got)
	for i := range w.NumField() {
		if !g.Field(i).Equal(w.Field(i)) {
			differences = append(differences, fmt.Sprintf("%s%s is %v, want %v", where, w.Type().Field(i).Name, g.Field(i), w.Field(i)))
		}
	}
	return differences
}

// checkPatternRun runs r and compares its whole result, or, while patterns do not run, checks the refusal.
func checkPatternRun(t *testing.T, r *patternRun) {
	t.Helper()
	if !patternsRun {
		checkRefusedPatternRun(t, r)
		return
	}
	got := replayForPatternResult(t, r.program, r.log)
	for _, d := range patternDifferences(r.want, got) {
		t.Error(d)
	}
	if t.Failed() {
		t.Logf("the log:\n%sthe result: %+v", r.log, got)
	}
}

// checkRefusedPatternRun checks what holds before a pattern can run: the program has no finding, not even a lint;
// Build refuses it for its pattern and for nothing else; and its streams read the whole log and drop as many late
// events as the row says.
func checkRefusedPatternRun(t *testing.T, r *patternRun) {
	t.Helper()
	app := checkedModel(t, r.program)
	if _, err := plan.Build(app); !errors.Is(err, plan.ErrUnsupported) || !strings.Contains(err.Error(), "a pattern body") {
		t.Errorf("Build: %v; want a refusal that names a pattern body", err)
	}
	app.Rules = nil
	streams, err := plan.Build(app)
	if err != nil {
		t.Fatalf("Build of the streams without the rule: %v", err)
	}
	if late := streamLateOf(replayWithOutputs(t, streams, r.log).stats); late != r.want.StreamLate {
		t.Errorf("%d events late on their own stream, want %d", late, r.want.StreamLate)
	}
}

// checkedModel is src's model as the validator passes it, with no finding.
func checkedModel(t testing.TB, src string) *model.App {
	t.Helper()
	res, err := parser.Parse("case.cep", src)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, src)
	}
	app, findings := validate.Check(res.App, validate.Options{})
	if app == nil || len(findings) > 0 {
		t.Fatalf("the validator's findings: %v\n%s", findings, src)
	}
	return app
}

// replayForPatternResult replays log through program's one rule to its end.
func replayForPatternResult(t testing.TB, program, log string) patternResult {
	t.Helper()
	p := buildProgram(t, "case.cep", program)
	var res patternResult
	d, err := playback.NewDriverWithOutputs(p, func(e event.Event) {
		res.Alerts = append(res.Alerts, patternAlertOf(t, p.Streams[e.StreamID].Schema, e))
	})
	if err != nil {
		t.Fatalf("NewDriverWithOutputs: %v", err)
	}
	for _, rec := range readAllRecords(t, playbackAppOf(p), log) {
		d.Step(rec)
	}
	d.End()
	st := d.Stats()
	if len(st.Rules) != 1 || len(st.Rules[0]) != 1 {
		t.Fatalf("statistics of %v, want those of one rule", st.Rules)
	}
	res.Counters, res.StreamLate = patternCountersOf(st.Rules[0][0]), streamLateOf(st)
	return res
}

// patternAlertOf reads an output of a stream with schema s: the time attribute ts, the one object as the evidence, and
// everything else as the identity, a ts that holds no time included.
func patternAlertOf(t testing.TB, s event.Schema, e event.Event) patternAlert {
	t.Helper()
	a := patternAlert{Stream: s.Stream(), At: e.Ts}
	var identity []string
	for i, v := range e.Values {
		text, err := playback.AppendValue(nil, v)
		if err != nil {
			t.Fatalf("attribute %s of %v: %v", s.Attr(i).Name, e, err)
		}
		switch {
		case s.Attr(i).Name == "ts" && v.Kind == event.TTimestamp && !v.Null:
			a.Stamp = v.T
		case v.Kind == event.TObject:
			a.Evidence += string(text)
		default:
			identity = append(identity, s.Attr(i).Name+"="+string(text))
		}
	}
	a.Identity = strings.Join(identity, " ")
	return a
}

// streamLateOf is the late events of app 0's streams together.
func streamLateOf(st runtime.Stats) (late int64) {
	for _, s := range st.Streams[0] {
		late += s.Late
	}
	return late
}

// TestPatternAlertWithoutItsTime: an output whose ts is null, or is no timestamp, does not read like the output that
// has its time there, even when the right number stands in the value.
func TestPatternAlertWithoutItsTime(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "alert.cep", xpSrc)
	s := p.Streams[p.Rules[0].Target].Schema
	alertWith := func(ts event.Value) patternAlert {
		e := event.Event{StreamID: p.Rules[0].Target, Ts: ldT0, Values: make([]event.Value, s.NumAttrs())}
		for i := range e.Values {
			e.Values[i] = event.Value{Kind: s.Attr(i).Type, Null: true}
			if s.Attr(i).Name == "ts" {
				e.Values[i] = ts
			}
		}
		return patternAlertOf(t, s, e)
	}
	right := alertWith(event.Value{Kind: event.TTimestamp, T: ldT0})
	for _, wrong := range []event.Value{{Kind: event.TTimestamp, T: ldT0, Null: true}, {Kind: event.TInt, T: ldT0}} {
		if got := alertWith(wrong); got == right {
			t.Errorf("ts %+v reads like the time itself: %+v", wrong, got)
		}
	}
}

// TestPatternCases: each row gives its whole result, and each namespace holds the rows it names, as many that alert and
// that do not, and as many alerts, as it says.
func TestPatternCases(t *testing.T) {
	t.Parallel()
	for _, ns := range patternNamespaces(t) {
		var ids []string
		var alerting, silent, alerts int
		for i := range ns.rows {
			c := &ns.rows[i]
			name, ok := strings.CutPrefix(c.id, ns.name+"/")
			if !ok {
				t.Errorf("row %s stands in namespace %s", c.id, ns.name)
			}
			ids = append(ids, name)
			alerts += len(c.want.Alerts)
			if len(c.want.Alerts) > 0 {
				alerting++
			} else {
				silent++
			}
			t.Run(c.id, func(t *testing.T) {
				t.Parallel()
				checkPatternRun(t, &c.patternRun)
			})
		}
		if got := strings.Join(ids, " "); got != ns.ids {
			t.Errorf("%s: rows %s\nwant %s", ns.name, got, ns.ids)
		}
		if alerting != ns.alerting || silent != ns.silent || alerts != ns.alerts {
			t.Errorf("%s: %d rows alert, %d do not, %d alerts; want %d, %d, %d", ns.name, alerting, silent, alerts,
				ns.alerting, ns.silent, ns.alerts)
		}
	}
}

// TestPatternCaseControls: each row that expects no alert has a control of its own, which differs from it and alerts;
// a row that alerts has none.
func TestPatternCaseControls(t *testing.T) {
	t.Parallel()
	for _, ns := range patternNamespaces(t) {
		for i := range ns.rows {
			c := &ns.rows[i]
			if len(c.want.Alerts) > 0 {
				if c.control.change != "" || c.control.program != "" {
					t.Errorf("%s alerts, and has a control all the same", c.id)
				}
				continue
			}
			if c.control.change == "" || len(c.control.want.Alerts) == 0 {
				t.Errorf("%s is silent, and has no control that alerts", c.id)
				continue
			}
			if c.control.program == c.program && c.control.log == c.log {
				t.Errorf("%s: its control changes nothing", c.id)
			}
			t.Run(c.id, func(t *testing.T) {
				t.Parallel()
				t.Logf("the change: %s", c.control.change)
				checkPatternRun(t, &c.control.patternRun)
			})
		}
	}
}

// patternRowOf is the row named id.
func patternRowOf(t testing.TB, id string) patternCase {
	t.Helper()
	for _, ns := range patternNamespaces(t) {
		for _, c := range ns.rows {
			if c.id == id {
				return c
			}
		}
	}
	t.Fatalf("no row %s", id)
	return patternCase{}
}

// patternRuns is every row's run and every control's, by name.
func patternRuns(t testing.TB) (names []string, runs []patternRun) {
	t.Helper()
	for _, ns := range patternNamespaces(t) {
		for i := range ns.rows {
			c := &ns.rows[i]
			names, runs = append(names, c.id), append(runs, c.patternRun)
			if c.control.change != "" {
				names, runs = append(names, c.id+", its control"), append(runs, c.control.patternRun)
			}
		}
	}
	return names, runs
}

// TestPatternCaseComparer: a row's own expectation, taken as a result, is equal to it; and a result with one thing
// changed is not. The changes are one in each field of an alert and in each counter, each reported once and by its
// name; a missing alert, one too many, and two in the other order; and another match that wins at the same time, with
// every counter equal.
func TestPatternCaseComparer(t *testing.T) {
	t.Parallel()
	names, runs := patternRuns(t)
	for i, run := range runs {
		t.Run(names[i], func(t *testing.T) {
			t.Parallel()
			if d := patternDifferences(run.want, copyPatternResult(run.want)); len(d) != 0 {
				t.Errorf("the row's own expectation differs from itself: %q", d)
			}
			for n := range run.want.Alerts {
				eachFieldChanged(run.want.Alerts[n], func(field string, changed patternAlert) {
					got := copyPatternResult(run.want)
					got.Alerts[n] = changed
					wantOnePlantNamed(t, run.want, got, field)
				})
			}
			eachFieldChanged(run.want.Counters, func(field string, changed patternCounters) {
				got := copyPatternResult(run.want)
				got.Counters = changed
				wantOnePlantNamed(t, run.want, got, field)
			})
			got := copyPatternResult(run.want)
			got.StreamLate++
			wantOnePlantNamed(t, run.want, got, "StreamLate")
			plantWrongAlertLists(t, run.want)
		})
	}
	t.Run("another match wins and every count is equal", func(t *testing.T) {
		t.Parallel()
		want, got := patternRowOf(t, "plan/D1").want, patternRowOf(t, "plan/D2").want
		if want.Counters != got.Counters || len(want.Alerts) != len(got.Alerts) || want.Alerts[0].At != got.Alerts[0].At {
			t.Fatalf("the two rows differ in more than the match that wins:\n%+v\n%+v", want, got)
		}
		d := patternDifferences(want, got)
		if len(d) != 2 || !strings.Contains(d[0], "Identity") || !strings.Contains(d[1], "Evidence") {
			t.Errorf("the differences reported: %q; want the alert's identity and its evidence", d)
		}
	})
}

// plantWrongAlertLists gives want's alerts with the last left out, with one more, and with each two neighbours swapped.
func plantWrongAlertLists(t *testing.T, want patternResult) {
	t.Helper()
	last := len(want.Alerts) - 1
	more := copyPatternResult(want)
	more.Alerts = append(more.Alerts, patternAlert{Stream: "Found"})
	wantOnePlantNamed(t, want, more, "alerts")
	if last < 0 {
		return
	}
	fewer := copyPatternResult(want)
	fewer.Alerts = fewer.Alerts[:last]
	wantOnePlantNamed(t, want, fewer, "alerts")
	for i := range last {
		swapped := copyPatternResult(want)
		swapped.Alerts[i], swapped.Alerts[i+1] = swapped.Alerts[i+1], swapped.Alerts[i]
		if len(patternDifferences(want, swapped)) == 0 {
			t.Errorf("planted: alerts %d and %d swapped; no difference reported", i+1, i+2)
		}
	}
}

// wantOnePlantNamed checks that got, which differs from want in one place, is reported in one difference that names it.
func wantOnePlantNamed(t *testing.T, want, got patternResult, place string) {
	t.Helper()
	if d := patternDifferences(want, got); len(d) != 1 || !strings.Contains(d[0], place) {
		t.Errorf("planted: another %s; the differences reported: %q", place, d)
	}
}

func copyPatternResult(r patternResult) patternResult {
	r.Alerts = slices.Clone(r.Alerts)
	return r
}

// eachFieldChanged calls fn once for each field of v, with that field alone changed: a number is one higher, a text has
// one bit of its middle byte turned.
func eachFieldChanged[T any](v T, fn func(field string, changed T)) {
	for i := range reflect.TypeFor[T]().NumField() {
		changed := v
		switch f := reflect.ValueOf(&changed).Elem().Field(i); f.Kind() {
		case reflect.Int64:
			f.SetInt(f.Int() + 1)
		case reflect.String:
			b := []byte(f.String())
			b[len(b)/2] ^= 1
			f.SetString(string(b))
		}
		fn(reflect.TypeFor[T]().Field(i).Name, changed)
	}
}

// TestPatternCaseCountersAreTheWholeRuleStats: every counter the runtime reports for a rule reaches the row's counter
// of the same name, and no other.
func TestPatternCaseCountersAreTheWholeRuleStats(t *testing.T) {
	t.Parallel()
	eachFieldChanged(runtime.RuleStats{}, func(field string, rs runtime.RuleStats) {
		want := patternCounters{}
		f := reflect.ValueOf(&want).Elem().FieldByName(field)
		if !f.IsValid() {
			t.Errorf("runtime.RuleStats has %s, and a row has no counter of that name", field)
			return
		}
		f.SetInt(1)
		if got := patternCountersOf(rs); got != want {
			t.Errorf("with %s at 1 a row reads %+v; want %+v", field, got, want)
		}
	})
}

// TestPatternCaseResult: what a replay gives is read whole, shown on a plain rule, which can run without patterns. Its
// filter divides by n, its key can be null, and it alerts once in two minutes. The stream allows two minutes of delay,
// the key lives five.
//
//	r1 at 0  → an alert                           r2 at 1 → suppressed, within two minutes of r1
//	r3 at 1, n 0 → the filter fails               r4 at 3, no key → a key error
//	r5 at 10 → the key was purged at 6; an alert   r6 at 7 → late, since the stream stands at 8
//
// The end purges the key again. No event made two alerts.
func TestPatternCaseResult(t *testing.T) {
	t.Parallel()
	const program = `language cep/0.1;

stream Docs (id string, k string optional, n int, doc object, ts timestamp)
  time ts watermark bounded 2 min;

stream Found (firstId string, evidence object, n int, ts timestamp);

rule Found
  intent 'A plain rule that gives an alert the shape of a pattern alert.'
  partition by k of Docs ttl 5 min
  from Docs[10 / n > 1]
  select id as firstId, doc as evidence, n
  output first every 2 min
  insert into Found;
`
	line := func(at int64, id, k string, n int) string {
		return fmt.Sprintf(`{"stream":"Docs","attrs":{"doc":{"of":%q},"id":%q,"k":%s,"n":%d,"ts":%q}}`, id, id, k, n, rfc3339Millis(ldT0+at))
	}
	got := replayForPatternResult(t, program, ldLog(
		line(0, "r1", `"k1"`, 2), line(ldMin, "r2", `"k1"`, 2), line(ldMin, "r3", `"k1"`, 0),
		line(3*ldMin, "r4", "null", 2), line(10*ldMin, "r5", `"k1"`, 4), line(7*ldMin, "r6", `"k1"`, 2)))
	at := ldT0 + 10*ldMin
	want := patternResult{
		Alerts: []patternAlert{
			{Stream: "Found", At: ldT0, Stamp: ldT0, Identity: `firstId="r1" n=2`, Evidence: `{"of":"r1"}`},
			{Stream: "Found", At: at, Stamp: at, Identity: `firstId="r5" n=4`, Evidence: `{"of":"r5"}`},
		},
		Counters:   patternCounters{Purged: 2, KeyErrors: 1, Suppressed: 1, Errored: 1, OutboxHigh: 1},
		StreamLate: 1,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the result is\n%+v\nwant\n%+v", got, want)
	}
}
