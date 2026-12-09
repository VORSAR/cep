package playback_test

// playback.NewDriverWithOutputs (replay through the runtime on one shard) and runtime.Sync: a replay byte for byte,
// a lone event's output at its own step, a table record from the next event with example 07's table, the per-rule
// error, a purge's fresh anchor, no allocation on a non-matching event. Programs are read through the parser (a
// test-only import: tools/importcheck/rules.json's test_imports) and the validator.

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/parser"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/playback"
	"github.com/vorsar/cep/internal/runtime"
	"github.com/vorsar/cep/internal/table"
	"github.com/vorsar/cep/internal/validate"
)

// TestDriverWithOutputsReplaysByteIdentically: the same log replayed twice through NewDriverWithOutputs gives byte-identical canonical output (example 07, per tenant, with a table record and suppressions).
func TestDriverWithOutputsReplaysByteIdentically(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "07", exampleSource(t, "07-consent-gate.cep"))
	put := `{"table":"RegisteredApps","op":"put","row":{"appId":"crm"}}`
	log := ldLog(put,
		consentGrantLine(0, "t1", "rogue", ""), consentGrantLine(rtMin, "t2", "", ""), consentGrantLine(2*rtMin, "t1", "crm", ""),
		consentGrantLine(3*rtMin, "t1", "x", ""), consentGrantLine(6*rtMin, "t2", "y", ""), consentGrantLine(30*rtMin, "t1", "z", ""))
	encode := func() []byte {
		outs, _ := replayWithLines(t, p, log)
		var b []byte
		for _, o := range outs {
			var err error
			if b, err = playback.AppendEvent(b, p.Streams[o.Ev.StreamID].Schema, o.Ev); err != nil {
				t.Fatalf("AppendEvent: %v", err)
			}
			b = append(b, '\n')
		}
		return b
	}
	first, second := encode(), encode()
	if len(first) == 0 || !bytes.Equal(first, second) {
		t.Errorf("two replays differ or are empty:\n%s\n---\n%s", first, second)
	}
}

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

// TestDriverWithOutputsEmitsALoneEventsOutputAtItsStep: a plain rule's alert goes out as soon as its stream accepts the event: one grant on 07's quiet stream (no `idle after`), no later event, and the
// alert is emitted during that event's own step, before End — in a fixture and in a recording without a stop.
func TestDriverWithOutputsEmitsALoneEventsOutputAtItsStep(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "07", exampleSource(t, "07-consent-gate.cep"))
	for _, c := range []struct{ name, log string }{
		{"fixture", ldLog(consentGrantLine(0, "t1", "rogue", ""))},
		{"recording", ldLog(fmt.Sprintf(`{"recording":{"start":%q}}`, rfc3339Millis(ldT0)), consentGrantLine(0, "t1", "rogue", fmt.Sprintf(`,"arrival":%q`, rfc3339Millis(ldT0+rtSec))))},
	} {
		outs, _ := replayWithLines(t, p, c.log)
		evLine := strings.Count(c.log, "\n")
		if len(outs) != 1 || outs[0].Line != evLine || outs[0].Ev.Ts != ldT0 {
			t.Errorf("%s: outputs %v; want one alert at 10:00 during line %d's step", c.name, outs, evLine)
		}
	}
}

// TestDriverWithOutputsAppliesATableRecordFromTheNextEvent: a table write is visible to the next evaluation, never the current one, and a
// table record takes effect from the next event (SEMANTICS §4, §10), with example 07's RegisteredApps, through
// NewDriverWithOutputs. Grants 10 min apart (07's `first every 5 min` suppresses none):
//
//	L1 grant rogue @0      → alert (not registered)       L2 put rogue
//	L3 grant rogue @10 min → no alert (registered)        L4 delete rogue
//	L5 grant rogue @20 min → alert                        L6 put rogue, the log's last record: changes nothing
func TestDriverWithOutputsAppliesATableRecordFromTheNextEvent(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "07", exampleSource(t, "07-consent-gate.cep"))
	put := `{"table":"RegisteredApps","op":"put","row":{"appId":"rogue"}}`
	del := `{"table":"RegisteredApps","op":"delete","row":{"appId":"rogue"}}`
	log := ldLog(consentGrantLine(0, "t1", "rogue", ""), put, consentGrantLine(10*rtMin, "t1", "rogue", ""), del, consentGrantLine(20*rtMin, "t1", "rogue", ""), put)
	outs, _ := replayWithLines(t, p, log)
	var got []string
	for _, o := range outs {
		got = append(got, fmt.Sprintf("L%d %s", o.Line, rfc3339Millis(o.Ev.Ts)))
	}
	want := []string{"L1 " + rfc3339Millis(ldT0), "L5 " + rfc3339Millis(ldT0+20*rtMin)}
	if !slices.Equal(got, want) {
		t.Errorf("alerts %v, want %v", got, want)
	}
}

// perRuleErrorProgram: two rules on one stream; Divide divides by d (SEMANTICS §10: an error censors no other rule).
const perRuleErrorProgram = `language cep/0.1;

stream S (k string, n int, d int, ts timestamp)
  time ts watermark bounded 1 min;

stream O1 (k string, q int, ts timestamp);
stream O2 (k string, ts timestamp);

rule Divide
  intent 'n over d.'
  partition by k of S ttl 1 hour
  from S[n / d > 0]
  select k, n / d as q
  insert into O1;

rule Plain
  intent 'Every event.'
  partition by k of S ttl 1 hour
  from S
  select k
  insert into O2;
`

func divideEventLine(at int64, k string, n, d int64) string {
	return fmt.Sprintf(`{"stream":"S","attrs":{"k":%q,"n":%d,"d":%d,"ts":%q}}`, k, n, d, rfc3339Millis(ldT0+at))
}

// TestDriverWithOutputsCountsAnExpressionErrorForItsRuleOnly: one event with d = 0: Divide drops it (division by zero) and counts it in its Errored; Plain still fires on it. Through
// NewDriverWithOutputs for the outputs, and through runtime.Sync for the counters.
func TestDriverWithOutputsCountsAnExpressionErrorForItsRuleOnly(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "qa-err.cep", perRuleErrorProgram)
	log := ldLog(divideEventLine(0, "a", 6, 2), divideEventLine(rtSec, "a", 6, 0))
	outs, _ := replayWithLines(t, p, log)
	var got []string
	for _, o := range outs {
		got = append(got, fmt.Sprintf("L%d s%d", o.Line, o.Ev.StreamID))
	}
	if want := []string{"L1 s1", "L1 s2", "L2 s2"}; !slices.Equal(got, want) {
		t.Errorf("outputs %v, want %v (Divide drops line 2; Plain fires on it)", got, want)
	}
	s := newFixtureSync(t, p, func(event.Event) {})
	for _, rec := range readAllRecords(t, playbackAppOf(p), log) {
		e := rec.Event
		stepSyncEvent(s, &e, e.Ts)
	}
	st := s.Stats()
	if comparableRuleStats(t, st, 0).Errored != 1 || comparableRuleStats(t, st, 1).Errored != 0 {
		t.Errorf("Errored: Divide %d, Plain %d; want 1, 0", comparableRuleStats(t, st, 0).Errored, comparableRuleStats(t, st, 1).Errored)
	}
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

// qaPBRateSrc: one keyed rule, `first every 10 min`, TTL 10 min (= D, the §11.3 minimum).
const qaPBRateSrc = `language cep/0.1;

stream S (k string, ts timestamp)
  time ts watermark bounded 15 min;

stream O (k string, ts timestamp);

rule Keyed
  intent 'One alert per key per 10 minutes.'
  partition by k of S ttl 10 min
  from S
  select k
  output first every 10 min
  insert into O;
`

// TestRatePurgeStartsFreshAnchor: SEMANTICS §8, §9 — the anchor is per-key state and dies with the purge. The
// built rule on one partition.Rule (single input, driven by hand): a@0 emits; the clock passes 0 + TTL and a purges
// (Purged 1); a@5 min, behind the clock, reaches the on-arrival body and must alert: inside 0 + 10 min a
// surviving anchor would suppress it. (The case needs an event behind the clock.)
func TestRatePurgeStartsFreshAnchor(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "rate.cep", qaPBRateSrc)
	rule := p.Rules[0]
	var out []event.Event
	body := rule.NewBody(func(e event.Event) { out = append(out, e) })
	pr, err := partition.NewRule(partition.Config{Inputs: rule.Inputs, KeyTypes: rule.KeyTypes, TTL: rule.TTL, Body: body, OnArrival: rule.OnArrival})
	if err != nil {
		t.Fatal(err)
	}
	ev := func(at int64) event.Event {
		return event.Event{StreamID: 0, Ts: ldT0 + at, Values: []event.Value{ldStr("a"), {Kind: event.TTimestamp, T: ldT0 + at}}}
	}
	pr.Offer(partition.Single(ldStr("a")), ev(0))
	pr.Apply(clock.WMAdvance{StreamID: 0, Contribution: ldT0 + 10*rtMin + 1, Moved: true})
	pr.Advance(nil)
	if pr.Stats().Purged != 1 {
		t.Fatalf("Purged %d, want 1", pr.Stats().Purged)
	}
	pr.Offer(partition.Single(ldStr("a")), ev(5*rtMin))
	if len(out) != 2 || out[1].Ts != ldT0+5*rtMin {
		t.Errorf("outputs %v, want a@0 and a@5 min (a purge clears the anchor)", out)
	}
}

// TestSyncNoMatchAllocatesNothing: a non-matching event through the Sync path allocates nothing. Steady state: one
// key-less rule (09's shape, filter false for this event), the same event time every step, so no watermark moves;
// the keyed path with moving watermarks is TestSyncEventStepAllocatesNothingForANonMatchingResidentKeyAsTimeAdvances. Not parallel: AllocsPerRun
// measures the process.
func TestSyncNoMatchAllocatesNothing(t *testing.T) {
	p := buildProgram(t, "09", exampleSource(t, "09-params-and-quoting.cep"))
	outs := 0
	s := newFixtureSync(t, p, func(event.Event) { outs++ })
	e := event.Event{StreamID: 0, Ts: ldT0, Values: []event.Value{ldStr("a1"), {Kind: event.TFloat, F: 0.1}, ldStr("prod"), {Kind: event.TTimestamp, T: ldT0}}}
	stepSyncEvent(s, &e, ldT0)
	allocs := testing.AllocsPerRun(200, func() { stepSyncEvent(s, &e, ldT0) })
	if allocs != 0 || outs != 0 {
		t.Errorf("%v allocations per non-matching event on the Sync path (want 0); %d outputs (want 0)", allocs, outs)
	}
}
