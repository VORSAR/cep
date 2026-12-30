package playback_test

// The expect sandbox RunExpects: a fresh sandbox per block, the owning rule alone, tables first, lists merged by time,
// the end at +∞, determinism, a panic failing the block, a fault an error, the divergence texts and their positions,
// the drop counts, −0.0, the weight. Plans are built by
// hand (xpSrc through plan.Build, with Expects filled here) or from a corpus file through plan.Build. Prefix: xp.

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/playback"
	"github.com/vorsar/cep/internal/runtime"
)

// xpSrc has no expect block: every test fills p.Expects by hand. Rule R (index 0) passes each S event whose key is
// not in T; rule Div (index 1) divides by v, so v = 0 is an expression error.
const xpSrc = `language cep/0.1;

stream S (k string optional, v int, f float, ts timestamp)
  time ts watermark bounded 1 min;

table T (k string) primary key (k);

stream O (k string optional, v int, f float, ts timestamp);
stream O2 (k string optional, v int, ts timestamp);

rule R
  intent 'Pass every event whose key is not in T.'
  partition by k of S ttl 10 min
  from S[k not in T]
  select k, v, f
  insert into O;

rule Div
  intent 'Divide by v: v = 0 is an expression error.'
  from S[100 / v > 0]
  select k, v
  insert into O2;
`

const (
	xpS, xpO = 0, 1 // stream ids, in declaration order: S, O, O2
	xpT      = 0    // table id
	xpR      = 0    // rule R
	xpDiv    = 1    // rule Div
	// O's attributes
	xpOK, xpOV, xpOF, xpOTs = 0, 1, 2, 3
)

// xpAt is 2026-01-01T10:00:00Z plus d.
func xpAt(d time.Duration) int64 {
	return time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC).Add(d).UnixMilli()
}

func xpInt(i int64) event.Value       { return event.Value{Kind: event.TInt, I: i} }
func xpFlt(f float64) event.Value     { return event.Value{Kind: event.TFloat, F: f} }
func xpTs(ms int64) event.Value       { return event.Value{Kind: event.TTimestamp, T: ms} }
func xpNull(t event.Type) event.Value { return event.Value{Kind: t, Null: true} }

// xpEv is one given S event: k, v, f = 0.5, ts.
func xpEv(k string, v int64, ts int64) plan.GivenEvent {
	return plan.GivenEvent{Ts: ts, Values: []event.Value{ldStr(k), xpInt(v), xpFlt(0.5), xpTs(ts)}}
}

// xpThen is a then-record at line:col naming the attributes and values given in pairs.
func xpThen(line, col int, attrs []int, vals ...event.Value) plan.ThenRecord {
	return plan.ThenRecord{Line: line, Col: col, Attrs: attrs, Values: vals}
}

// xpBlock is block n of rule r: `expect` at (10n, 3), `then` at (10n+1, 10); then-record j's `{` at (10n+1, 20j).
func xpBlock(r, n int, tables []plan.GivenTable, lists []plan.GivenList, then ...plan.ThenRecord) plan.Expect {
	return plan.Expect{Rule: r, Block: n, Line: 10 * n, Col: 3, ThenLine: 10*n + 1, ThenCol: 10, Tables: tables, Lists: lists, Then: then}
}

// xpK is a then-record naming k only; the j-th of block n (1-based), at (10n+1, 20j).
func xpK(n, j int, k string) plan.ThenRecord {
	return xpThen(10*n+1, 20*j, []int{xpOK}, ldStr(k))
}

// xpPlan is xpSrc built, its Expects replaced by blocks.
func xpPlan(t testing.TB, blocks ...plan.Expect) *plan.App {
	t.Helper()
	p := buildProgram(t, "expect.cep", xpSrc)
	p.Expects = blocks
	return p
}

// xpRun is RunExpects; an error or a panic fails the test.
func xpRun(t testing.TB, p *plan.App) []playback.BlockResult {
	t.Helper()
	defer func() {
		if v := recover(); v != nil {
			t.Fatalf("RunExpects panicked: %v", v)
		}
	}()
	res, err := playback.RunExpects(p)
	if err != nil {
		t.Fatalf("RunExpects: %v", err)
	}
	if len(res) != len(p.Expects) {
		t.Fatalf("RunExpects: %d results for %d blocks", len(res), len(p.Expects))
	}
	return res
}

// xpCorpus builds a corpus file and requires Build to have filled want blocks.
func xpCorpus(t testing.TB, file, src string, want int) *plan.App {
	t.Helper()
	p := buildProgram(t, file, src)
	if len(p.Expects) != want {
		t.Fatalf("%s: plan.Build filled %d expect blocks, want %d", file, len(p.Expects), want)
	}
	return p
}

func xpCanon(t testing.TB, v event.Value) string {
	t.Helper()
	b, err := playback.AppendValue(nil, v)
	if err != nil {
		t.Fatalf("AppendValue(%+v): %v", v, err)
	}
	return string(b)
}

func xpKeys(out []event.Event) []string {
	var ks []string
	for _, e := range out {
		ks = append(ks, e.Values[xpOK].Str)
	}
	return ks
}

// TestBlocksDoNotShareState: block 1 seeds T with a (nothing fires) and gives a at 10:00; block 2 gives a at 09:59 with no table, and
// expects its alert — T empty again, and the release state fresh (09:59 is not stream-late in a fresh sandbox).
func TestBlocksDoNotShareState(t *testing.T) {
	p := xpPlan(t,
		xpBlock(xpR, 1, []plan.GivenTable{{Table: xpT, Rows: [][]event.Value{{ldStr("a")}}}},
			[]plan.GivenList{{Stream: xpS, Events: []plan.GivenEvent{xpEv("a", 1, xpAt(0)), xpEv("b", 2, xpAt(time.Minute))}}},
			xpK(1, 1, "b")),
		xpBlock(xpR, 2, nil,
			[]plan.GivenList{{Stream: xpS, Events: []plan.GivenEvent{xpEv("a", 3, xpAt(-61*time.Second))}}},
			xpK(2, 1, "a")),
	)
	res := xpRun(t, p)
	for i, r := range res {
		if r.Divergence != "" {
			t.Errorf("block %d: %q at %d:%d; want it to pass (a block sees another's state)", i+1, r.Divergence, r.Line, r.Col)
		}
	}
	if got := xpKeys(res[1].Outputs); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("block 2 outputs %v; want [a] (T and the clock fresh)", got)
	}
	if res[1].Counts.Late != 0 {
		t.Errorf("block 2: %d stream-late; want 0 (block 1's watermark leaked)", res[1].Counts.Late)
	}
}

// TestOtherRulesDoNotRun: a block of R runs R alone — Div's filter, an expression error on v = 0, never runs; a block of Div runs
// Div alone and counts its error.
func TestOtherRulesDoNotRun(t *testing.T) {
	list := []plan.GivenList{{Stream: xpS, Events: []plan.GivenEvent{xpEv("a", 0, xpAt(0))}}}
	p := xpPlan(t,
		xpBlock(xpR, 1, nil, list, xpK(1, 1, "a")),
		xpBlock(xpDiv, 1, nil, list),
	)
	res := xpRun(t, p)
	if res[0].Rule != "R" || res[0].Divergence != "" || res[0].Counts.Errored != 0 {
		t.Errorf("R's block: rule %q, %q, %d errored; want R passing with 0 errored (Div ran in R's sandbox)", res[0].Rule, res[0].Divergence, res[0].Counts.Errored)
	}
	if len(res[0].Outputs) != 1 || res[0].Outputs[0].StreamID != xpO {
		t.Errorf("R's block outputs %+v; want one O event", res[0].Outputs)
	}
	if res[1].Rule != "Div" || res[1].Counts.Errored != 1 || len(res[1].Outputs) != 0 {
		t.Errorf("Div's block: rule %q, %d errored, %d outputs; want Div, 1 errored, 0 outputs", res[1].Rule, res[1].Counts.Errored, len(res[1].Outputs))
	}
}

// TestTablesSeedFirst: every table row is in place before the first event.
func TestTablesSeedFirst(t *testing.T) {
	p := xpPlan(t, xpBlock(xpR, 1,
		[]plan.GivenTable{{Table: xpT, Rows: [][]event.Value{{ldStr("a")}, {ldStr("c")}}}},
		[]plan.GivenList{{Stream: xpS, Events: []plan.GivenEvent{xpEv("a", 1, xpAt(0)), xpEv("b", 2, xpAt(time.Second)), xpEv("c", 3, xpAt(2*time.Second))}}},
		xpK(1, 1, "b")))
	res := xpRun(t, p)
	if got := xpKeys(res[0].Outputs); !reflect.DeepEqual(got, []string{"b"}) || res[0].Divergence != "" {
		t.Errorf("outputs %v, %q; want [b] passing (a row seeded after an event)", got, res[0].Divergence)
	}
}

// TestListsInterleaveByTime: lists merge by time, each in its written order, ties to the list written first. R is a plain rule (it sees
// each event as it arrives), so its outputs are the merge order. Two lists of one stream are refused by the validator
// but are the one shape whose merge order a body can see: a buffered body of two streams releases in
// event.Compare order (ts, stream, seq), whatever the arrival order. Three ties (10:00, 10:03, 10:04); b5 at 10:00:30,
// written last, waits its turn.
func TestListsInterleaveByTime(t *testing.T) {
	l1 := plan.GivenList{Stream: xpS, Events: []plan.GivenEvent{
		xpEv("a1", 1, xpAt(0)), xpEv("a2", 2, xpAt(time.Minute)), xpEv("a3", 3, xpAt(3*time.Minute)), xpEv("a4", 4, xpAt(4*time.Minute)),
	}}
	l2 := plan.GivenList{Stream: xpS, Events: []plan.GivenEvent{
		xpEv("b1", 1, xpAt(0)), xpEv("b2", 2, xpAt(2*time.Minute)), xpEv("b3", 3, xpAt(3*time.Minute)), xpEv("b4", 4, xpAt(4*time.Minute)),
		xpEv("b5", 5, xpAt(4*time.Minute+30*time.Second)),
	}}
	p := xpPlan(t, xpBlock(xpR, 1, nil, []plan.GivenList{l1, l2}))
	// O's then-list is left empty: the block fails, and its outputs are the order.
	res := xpRun(t, p)
	want := []string{"a1", "b1", "a2", "b2", "a3", "b3", "a4", "b4", "b5"}
	if got := xpKeys(res[0].Outputs); !reflect.DeepEqual(got, want) {
		t.Errorf("merge order %v; want %v", got, want)
	}
	// The same lists written the other way round: the ties go to l2 now.
	p = xpPlan(t, xpBlock(xpR, 1, nil, []plan.GivenList{l2, l1}))
	res = xpRun(t, p)
	want = []string{"b1", "a1", "a2", "b2", "b3", "a3", "b4", "a4", "b5"}
	if got := xpKeys(res[0].Outputs); !reflect.DeepEqual(got, want) {
		t.Errorf("merge order, lists swapped: %v; want %v", got, want)
	}
	// Written order kept: a list whose later event has a smaller ts gives it after the earlier one.
	l3 := plan.GivenList{Stream: xpS, Events: []plan.GivenEvent{xpEv("x", 1, xpAt(30*time.Second)), xpEv("y", 2, xpAt(0))}}
	p = xpPlan(t, xpBlock(xpR, 1, nil, []plan.GivenList{l3}))
	res = xpRun(t, p)
	if got := xpKeys(res[0].Outputs); !reflect.DeepEqual(got, []string{"x", "y"}) {
		t.Errorf("one list, a later event with a smaller ts: %v; want [x y] (the list was sorted)", got)
	}
}

// TestListOrderIsArrivalOrder, on the corpus: example 07's block 6 gives app-b at 10:00:30 before app-a at 10:00:00; the rate limit
// alerts app-b only.
func TestListOrderIsArrivalOrder(t *testing.T) {
	p := xpCorpus(t, "07-consent-gate.cep", exampleSource(t, "07-consent-gate.cep"), 6)
	res := xpRun(t, p)
	r := res[5]
	if r.Divergence != "" || len(r.Outputs) != 1 || r.Outputs[0].Values[1].Str != "app-b" {
		t.Errorf("07 block 6: %q, outputs %+v; want it passing with app-b's alert alone", r.Divergence, r.Outputs)
	}
}

// xpTimerBody schedules a Completion one day after each released event and emits an O event at its due on fire.
type xpTimerBody struct{ emit func(event.Event) }

func (b *xpTimerBody) NewState(*partition.Instance) partition.OpState { return &eqState{} }
func (b *xpTimerBody) OnEvent(in *partition.Instance, e event.Event) {
	in.Clock.Schedule(e.Ts+24*int64(time.Hour/time.Millisecond), clock.Completion, e.Seq)
}
func (b *xpTimerBody) OnTimers(in *partition.Instance, fires []clock.Timer, _ any) {
	for _, f := range fires {
		b.emit(event.Event{StreamID: xpO, Ts: f.Due, Values: []event.Value{in.Key.First, xpInt(int64(f.Ref)), xpFlt(0), xpTs(f.Due)}})
	}
}
func (b *xpTimerBody) OnDiscard(*partition.Instance, []uint64) {}
func (b *xpTimerBody) OnPurge(*partition.Instance)             {}

// TestBlockEndsAtPlaybackEnd: a block ends as playback ends — every clock to +∞, so a timer a day after the last event fires (a Drain,
// one past the max, would leave it pending).
func TestBlockEndsAtPlaybackEnd(t *testing.T) {
	p := xpPlan(t)
	p.Rules[xpR] = plan.Rule{Name: "Later", Inputs: []int{xpS}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 48 * int64(time.Hour/time.Millisecond),
		NewBody: func(emit func(event.Event)) partition.Body { return &xpTimerBody{emit: emit} }}
	due := xpAt(24 * time.Hour)
	p.Expects = []plan.Expect{xpBlock(xpR, 1, nil,
		[]plan.GivenList{{Stream: xpS, Events: []plan.GivenEvent{xpEv("a", 1, xpAt(0))}}},
		xpThen(11, 20, []int{xpOK, xpOTs}, ldStr("a"), xpTs(due)))}
	res := xpRun(t, p)
	if res[0].Divergence != "" || len(res[0].Outputs) != 1 || res[0].Outputs[0].Ts != due {
		t.Errorf("block: %q, outputs %+v; want the timer's output at %d (the block did not end at +∞)", res[0].Divergence, res[0].Outputs, due)
	}
}

// TestRunExpectsIsDeterministic: 07, 09, 10 twice each, deep-equal.
func TestRunExpectsIsDeterministic(t *testing.T) {
	for _, c := range []struct {
		file string
		n    int
	}{{"07-consent-gate.cep", 6}, {"09-params-and-quoting.cep", 4}, {"10-grouped-keys.cep", 5}} {
		src := exampleSource(t, c.file)
		a := xpRun(t, xpCorpus(t, c.file, src, c.n))
		b := xpRun(t, xpCorpus(t, c.file, src, c.n))
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s: two runs differ:\n%+v\n%+v", c.file, a, b)
		}
		for _, r := range a {
			if r.Divergence != "" {
				t.Errorf("%s: rule %s block %d: %q; want every corpus block passing", c.file, r.Rule, r.Block, r.Divergence)
			}
		}
	}
}

// xpBoom panics on every event.
type xpBoom struct{ partition.TimerFree }

func (xpBoom) NewState(*partition.Instance) partition.OpState { return &eqState{} }
func (xpBoom) OnEvent(*partition.Instance, event.Event)       { panic("xp: boom") } //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5

// TestPanicFailsADefeatPath: a body that panics on its event, under an empty then-list, fails the block at `expect`.
func TestPanicFailsADefeatPath(t *testing.T) {
	p := xpPlan(t)
	p.Rules[xpR] = plan.Rule{Name: "Boom", Inputs: []int{xpS}, KeyTypes: []event.Type{event.TString}, OnArrival: true,
		NewBody: func(func(event.Event)) partition.Body { return xpBoom{} }}
	p.Expects = []plan.Expect{xpBlock(xpR, 1, nil, []plan.GivenList{{Stream: xpS, Events: []plan.GivenEvent{xpEv("a", 1, xpAt(0))}}})}
	res := xpRun(t, p)
	r := res[0]
	if r.Divergence != "the rule panicked 1 time(s)" || r.Line != 10 || r.Col != 3 || r.Counts.Panics != 1 {
		t.Errorf("block: %q at %d:%d, %d panics; want %q at 10:3 (expect), 1 panic", r.Divergence, r.Line, r.Col, r.Counts.Panics, "the rule panicked 1 time(s)")
	}
}

// TestSandboxFaultIsAnError: a table that refuses a given row (a null key) is RunExpects' error, never a panic.
func TestSandboxFaultIsAnError(t *testing.T) {
	p := xpPlan(t, xpBlock(xpR, 1, []plan.GivenTable{{Table: xpT, Rows: [][]event.Value{{xpNull(event.TString)}}}}, nil))
	var res []playback.BlockResult
	var err error
	func() {
		defer func() {
			if v := recover(); v != nil {
				t.Fatalf("RunExpects panicked on a refused table row: %v", v)
			}
		}()
		res, err = playback.RunExpects(p)
	}()
	if err == nil || !strings.Contains(err.Error(), "rule R, expect block 1") || strings.Contains(err.Error(), "not built") {
		t.Errorf("RunExpects: %v, %v; want an error naming rule R, expect block 1 (the table's refusal)", res, err)
	}
}

// TestRunExpectsBytes: a block is light — NewSync's queues of one slot: under 200 KB a run of 07's six blocks.
func TestRunExpectsBytes(t *testing.T) {
	p := xpCorpus(t, "07-consent-gate.cep", exampleSource(t, "07-consent-gate.cep"), 6)
	xpRun(t, p)
	var failed error
	r := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := playback.RunExpects(p); err != nil && failed == nil {
				failed = err
			}
		}
	})
	if failed != nil {
		t.Fatalf("RunExpects in the benchmark: %v", failed)
	}
	if got := r.AllocedBytesPerOp(); got >= 200_000 {
		t.Errorf("RunExpects on 07: %d bytes per run; want < 200000", got)
	}
}

// TestFromPlanCarriesNoBlocks: the blocks live on plan.App, never on plan.Rule, so runtime.FromPlan carries none into a running app. A
// walk of runtime.App's type reaches no plan.Expect (the type, so an empty field counts too). In internal/playback,
// not internal/plan: plan's tests may not import internal/runtime. It fails once plan.Rule gains an Expects field.
func TestFromPlanCarriesNoBlocks(t *testing.T) {
	p := buildProgram(t, "07-consent-gate.cep", exampleSource(t, "07-consent-gate.cep"))
	app := runtime.FromPlan(p, freshTables(t, p), nil)
	target := reflect.TypeFor[plan.Expect]()
	seen := map[reflect.Type]bool{}
	var walk func(ty reflect.Type, path string)
	walk = func(ty reflect.Type, path string) {
		if ty == target {
			t.Errorf("runtime.App reaches plan.Expect at %s", path)
			return
		}
		if seen[ty] {
			return
		}
		seen[ty] = true
		switch ty.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map, reflect.Chan:
			if ty.Kind() == reflect.Map {
				walk(ty.Key(), path+"[key]")
			}
			walk(ty.Elem(), path+"[]")
		case reflect.Struct:
			for i := range ty.NumField() {
				f := ty.Field(i)
				walk(f.Type, path+"."+f.Name)
			}
		}
	}
	walk(reflect.TypeOf(app), "runtime.App")
}

// limitedExpectSrc: given events that jump 41 minutes ahead between two alerts, and one at exactly an interval's end.
const limitedExpectSrc = `language cep/0.1;

stream S (k string, ts timestamp)
  time ts watermark bounded 1 min;

stream O (k string, ts timestamp);

rule Limited
  intent 'At most one alert per key in 5 minutes.'
  partition by k of S ttl 10 min
  from S
  expect given S [ {k: 'a', ts: timestamp '2026-01-01T10:00:00Z'}, {k: 'a', ts: timestamp '2026-01-01T10:05:00Z'},
                   {k: 'a', ts: timestamp '2026-01-01T10:05:00.001Z'}, {k: 'a', ts: timestamp '2026-01-01T10:46:00Z'},
                   {k: 'a', ts: timestamp '2026-01-01T10:51:00Z'}, {k: 'a', ts: timestamp '2026-01-01T10:51:00.001Z'} ]
         then O [ {k: 'a', ts: timestamp '2026-01-01T10:00:00Z'}, {k: 'a', ts: timestamp '2026-01-01T10:05:00.001Z'},
                  {k: 'a', ts: timestamp '2026-01-01T10:46:00Z'}, {k: 'a', ts: timestamp '2026-01-01T10:51:00.001Z'} ]
  select k
  output first every 5 min
  insert into O;
`

// TestAGivenEventCountsForTheRateLimitAtItsOwnDate: a given event arrives at its date, however far that lies past the
// one before it, so an interval ends exactly its length after the last alert's date, that instant included.
func TestAGivenEventCountsForTheRateLimitAtItsOwnDate(t *testing.T) {
	t.Parallel()
	for _, r := range xpRun(t, xpCorpus(t, "limited.cep", limitedExpectSrc, 1)) {
		if r.Divergence != "" || len(r.Outputs) != 4 {
			t.Errorf("block %d: %d outputs, divergence %q; want 4 and none", r.Block, len(r.Outputs), r.Divergence)
		}
	}
}
