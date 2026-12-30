package plan_test

// The built plain body: the filter, the three SEMANTICS §8 rate-limit checks of the semantics harness, the rate
// limit at the body (arrival order, per key, the anchor in the body's OpState, which a key's reset or purge clears)
// and no allocation on a non-matching event. Each rule runs alone on one partition.Rule with OnArrival
// (helpers_test.go): an emission happens inside Offer.

import (
	"slices"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/table"
)

// bodyRulesSrc: S(k, n, d, x optional, ts); five plain rules on S, each into its own stream.
const bodyRulesSrc = `language cep/0.1;

stream S (k string, n int, d int, x int optional, ts timestamp)
  time ts watermark bounded 15 min;

stream O1 (k string, f float, ts timestamp);
stream O2 (k string, n int, ts timestamp);
stream O3 (k string, ts timestamp);
stream O4 (k string, ts timestamp);
stream O5 (k string, q int, ts timestamp);

rule Divide
  intent 'Divides by d in the filter, and widens n into a float.'
  partition by k of S ttl 1 hour
  from S[n / d >= 0]
  select k, n as f
  insert into O1;

rule Plain
  intent 'No filter: every event.'
  partition by k of S ttl 1 hour
  from S
  select k, n
  insert into O2;

rule Gt
  intent 'x above 5.'
  partition by k of S ttl 1 hour
  from S[x > 5]
  select k
  insert into O3;

rule NotGt
  intent 'Not x above 5.'
  partition by k of S ttl 1 hour
  from S[not (x > 5)]
  select k
  insert into O4;

rule DivideInSelect
  intent 'Divides by d in the projection.'
  partition by k of S ttl 1 hour
  from S
  select k, n / d as q
  insert into O5;
`

// sEvent is an event of S at t0+at: k, n, d, x (nil: null), ts.
func sEvent(at int64, k string, n, d int64, x *int64) event.Event {
	xv := nullInt()
	if x != nil {
		xv = intValue(*x)
	}
	return newEvent(0, t0+at, strValue(k), intValue(n), intValue(d), xv, tsValue(t0+at))
}

func intAttr(i int64) *int64 { return &i }

// TestFilterTrueFalseNull: SEMANTICS §1.1 — a comparison with a null operand is false (never null), and `not` is
// boolean negation, so with x null `x > 5` is false and `not (x > 5)` is true. A false or null-produced filter is
// not an error: nothing is counted.
func TestFilterTrueFalseNull(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "body.cep", bodyRulesSrc)
	for _, c := range []struct {
		rule string
		x    *int64
		fire bool
	}{
		{"Gt", intAttr(7), true}, {"Gt", intAttr(3), false}, {"Gt", intAttr(5), false}, {"Gt", nil, false},
		{"NotGt", intAttr(7), false}, {"NotGt", intAttr(3), true}, {"NotGt", nil, true},
	} {
		x := startRule(t, ruleNamed(t, p, c.rule))
		x.offer(sEvent(0, "a", 1, 1, c.x))
		if got := len(x.out) == 1; got != c.fire || len(x.out) > 1 {
			t.Errorf("%s with x=%v: %d outputs, want fire=%v", c.rule, c.x, len(x.out), c.fire)
		}
		if st := x.stats(); st != (plan.Stats{}) {
			t.Errorf("%s with x=%v: stats %+v, want zero (a false or null filter is no error)", c.rule, c.x, st)
		}
	}
}

// TestProjectionWidensAndFillsTs: `n as f` into a float attribute widens int → float (validate
// exprs.go: assignable); the target's `ts` holds the output timestamp = the event time; the output is on the
// target stream, at the event's time, its values in the target's attribute order.
func TestProjectionWidensAndFillsTs(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "body.cep", bodyRulesSrc)
	o1 := streamID(t, p, "O1")
	x := startRule(t, ruleNamed(t, p, "Divide"))
	x.offer(sEvent(3*second, "a", 7, 2, nil))
	if len(x.out) != 1 {
		t.Fatalf("%d outputs, want 1 (7 / 2 = 3 >= 0)", len(x.out))
	}
	e := x.out[0]
	want := []event.Value{strValue("a"), floatValue(7), tsValue(t0 + 3*second)}
	if e.StreamID != o1 || e.Ts != t0+3*second || !slices.Equal(e.Values, want) {
		t.Errorf("output %+v; want stream %d (O1), Ts %d, values %+v", e, o1, t0+3*second, want)
	}
}

// TestExample09Projection: 09's `math:round(risk) as scaled` (SPEC §6.7: float → float, half-up), its filter
// `risk * 100 / 100 > ${threshold} and env == ${label}` at the defaults 0.75 and 'prod': its own expect block
// (risk 0.9 → scaled 1.0), a near miss below the threshold (0.7) and one with env 'dev'. Events 2 h apart, so the
// 1 h 30 min rate limit suppresses nothing.
func TestExample09Projection(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "09-params-and-quoting.cep", readExample(t, "09-params-and-quoting.cep"))
	x := startRule(t, ruleNamed(t, p, "HighRisk"))
	ev := func(at int64, agent string, risk float64, env string) event.Event {
		return newEvent(0, t0+at, strValue(agent), floatValue(risk), strValue(env), tsValue(t0+at))
	}
	x.offer(ev(1*second, "a1", 0.9, "prod"))
	x.offer(ev(2*hour, "a2", 0.7, "prod"))
	x.offer(ev(4*hour, "a3", 0.99, "dev"))
	want := []event.Value{strValue("a1"), floatValue(1.0), tsValue(t0 + second)}
	if len(x.out) != 1 || !slices.Equal(x.out[0].Values, want) || x.out[0].Ts != t0+second {
		t.Fatalf("outputs %+v; want exactly one: %+v at %d", x.out, want, t0+second)
	}
}

// TestDivisionByZeroDropsForThatRule: SEMANTICS §10 — a division by zero makes the event erroneous for that rule
// only: dropped, counted (Errored); the same event reaches another rule unharmed. Each rule here has its own body,
// so "the other rule" is the Plain rule offered the same event (the runtime-level version is in playback's tests).
// In the filter (Divide) and in the projection (DivideInSelect) alike.
func TestDivisionByZeroDropsForThatRule(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "body.cep", bodyRulesSrc)
	zero := sEvent(0, "a", 7, 0, nil)
	for name, failedOutputs := range map[string]uint64{"Divide": 0, "DivideInSelect": 1} { // a filter that fails owes no output
		x := startRule(t, ruleNamed(t, p, name))
		x.offer(zero)
		if len(x.out) != 0 {
			t.Errorf("%s: %d outputs for d = 0, want 0 (dropped)", name, len(x.out))
		}
		if st, want := x.stats(), (plan.Stats{Errored: 1, FailedOutputs: failedOutputs}); st != want {
			t.Errorf("%s: stats %+v, want %+v (SEMANTICS §10)", name, st, want)
		}
		x.offer(sEvent(minute, "a", 7, 7, nil)) // the rule is not broken: the next event fires
		if len(x.out) != 1 {
			t.Errorf("%s: %d outputs after a good event, want 1", name, len(x.out))
		}
	}
	plain := startRule(t, ruleNamed(t, p, "Plain"))
	plain.offer(zero)
	if len(plain.out) != 1 || plain.stats().Errored != 0 {
		t.Errorf("Plain on the same event: %d outputs, stats %+v; want 1 output and no error", len(plain.out), plain.stats())
	}
}

// rateRulesSrc: one keyed and one key-less rule, `output first every 10 min`, no filter.
const rateRulesSrc = `language cep/0.1;

stream S (k string, ts timestamp)
  time ts watermark bounded 15 min;

stream OK (k string, ts timestamp);
stream OG (k string, ts timestamp);

rule Keyed
  intent 'One alert per key per 10 minutes.'
  partition by k of S ttl 1 hour
  from S
  select k
  output first every 10 min
  insert into OK;

rule Global
  intent 'One alert per 10 minutes.'
  from S
  select k
  output first every 10 min
  insert into OG;
`

func keyedEvent(at int64, k string) event.Event {
	return newEvent(0, t0+at, strValue(k), tsValue(t0+at))
}

func offerAll(x *ruleRun, k string, ats ...int64) {
	for _, at := range ats {
		x.offer(keyedEvent(at, k))
	}
}

// TestRateLimitSuppressesInsideTheIntervalAndEmitsJustPast ports docs/language/checks/test_semantics.py's check "8" — "rate limit first every
// 10 min: 10:10:00.000 suppressed, 10:10:00.001 emits": outputs at 0, 4 min, 10 min exactly → [0], 2 suppressed;
// with 10 min + 1 ms added → [0, 10 min + 1 ms].
func TestRateLimitSuppressesInsideTheIntervalAndEmitsJustPast(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "rate.cep", rateRulesSrc)
	x := startRule(t, ruleNamed(t, p, "Keyed"))
	offerAll(x, "k", 0, 4*minute, 10*minute)
	if got := x.times(); !slices.Equal(got, []int64{0}) {
		t.Errorf("emitted at %v, want [0] (10:10:00.000 is inside (10:00, 10:10])", got)
	}
	if st := x.stats(); st.Suppressed != 2 {
		t.Errorf("Suppressed %d, want 2 (suppressed_outputs)", st.Suppressed)
	}
	offerAll(x, "k", 10*minute+1)
	if got := x.times(); !slices.Equal(got, []int64{0, 10*minute + 1}) {
		t.Errorf("emitted at %v, want [0 %d]", got, 10*minute+1)
	}
}

// TestRateLimitSuppressesATie ports test_semantics.py's check "8" — "rate limit tie: a second output at exactly t_out is
// suppressed (one alert per instant)": 0, 0, 10 min, 10 min + 1 ms → [0, 10 min + 1 ms], 2 suppressed.
func TestRateLimitSuppressesATie(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "rate.cep", rateRulesSrc)
	x := startRule(t, ruleNamed(t, p, "Keyed"))
	offerAll(x, "a", 0, 0, 10*minute, 10*minute+1)
	if got := x.times(); !slices.Equal(got, []int64{0, 10*minute + 1}) {
		t.Errorf("emitted at %v, want [0 %d]", got, 10*minute+1)
	}
	if st := x.stats(); st.Suppressed != 2 {
		t.Errorf("Suppressed %d, want 2", st.Suppressed)
	}
}

// TestRateLimitOfAKeylessRuleHasOneGlobalAnchor ports test_semantics.py's check "8 · RT-16" — "unpartitioned query: the anchor is
// global per rule (key None)": key-less outputs at 0, 4 min, 11 min → [0, 11 min]; [4 min] suppressed. The events
// carry different k values: a key-less rule has one instance, so k does not split the anchor.
func TestRateLimitOfAKeylessRuleHasOneGlobalAnchor(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "rate.cep", rateRulesSrc)
	x := startRule(t, ruleNamed(t, p, "Global"))
	x.offer(keyedEvent(0, "a"))
	x.offer(keyedEvent(4*minute, "b"))
	x.offer(keyedEvent(11*minute, "c"))
	if got := x.times(); !slices.Equal(got, []int64{0, 11 * minute}) {
		t.Errorf("emitted at %v, want [0 %d] (one global anchor)", got, 11*minute)
	}
	if st := x.stats(); st.Suppressed != 1 {
		t.Errorf("Suppressed %d, want 1 (the 4 min output)", st.Suppressed)
	}
}

// TestRateArrivalOrder: outputs reach the rate limit in arrival order (an accepted cost of the body seeing each event
// on arrival), so 10:11 then 10:00 arriving (one key, `first every 10 min`; S's bound 15 min admits both) give
// one alert, at 10:11; the 10:00 output is inside the interval (10:00 <= 10:11 + 10 min) and suppressed.
func TestRateArrivalOrder(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "rate.cep", rateRulesSrc)
	x := startRule(t, ruleNamed(t, p, "Keyed"))
	offerAll(x, "k", 11*minute, 0)
	if got := x.times(); !slices.Equal(got, []int64{11 * minute}) {
		t.Errorf("emitted at %v, want [%d]", got, 11*minute)
	}
	if st := x.stats(); st.Suppressed != 1 {
		t.Errorf("Suppressed %d, want 1", st.Suppressed)
	}
}

// TestRatePerKey: SEMANTICS §8/§9 — the anchor is per key: keys a and b at the same instant both emit, and a's
// second output inside its interval is suppressed while b's anchor is untouched.
func TestRatePerKey(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "rate.cep", rateRulesSrc)
	x := startRule(t, ruleNamed(t, p, "Keyed"))
	x.offer(keyedEvent(0, "a"))
	x.offer(keyedEvent(0, "b"))
	x.offer(keyedEvent(5*minute, "a"))
	x.offer(keyedEvent(10*minute+1, "b"))
	if len(x.out) != 3 || x.out[0].Values[0] != strValue("a") || x.out[1].Values[0] != strValue("b") || x.out[2].Values[0] != strValue("b") {
		t.Fatalf("outputs %+v, want a@0, b@0, b@10 min + 1 ms", x.out)
	}
	if st := x.stats(); st.Suppressed != 1 {
		t.Errorf("Suppressed %d, want 1 (a@5 min)", st.Suppressed)
	}
}

// TestRatePanicResetStartsFresh: the anchor is per-key state and dies with the key's reset (SEMANTICS §8, §9;
// the anchor lives in the body's OpState). The planted emit
// panics on its first call, so the body panics inside a@0's emission; partition recovers it and resets the key
// (Panics 1). a@1 min, inside 10 min of a@0, must then alert: no stale suppression survives the reset.
func TestRatePanicResetStartsFresh(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "rate.cep", rateRulesSrc)
	rule := ruleNamed(t, p, "Keyed")
	calls := 0
	var out []event.Event
	body := rule.NewBody(func(e event.Event) {
		calls++
		if calls == 1 {
			panic("planted: the first emission fails") //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		}
		out = append(out, e)
	})
	pr, err := partition.NewRule(partition.Config{Inputs: rule.Inputs, KeyTypes: rule.KeyTypes, TTL: rule.TTL, Body: body, OnArrival: rule.OnArrival})
	if err != nil {
		t.Fatal(err)
	}
	pr.Offer(partition.Single(strValue("a")), keyedEvent(0, "a"), t0)
	if pr.Stats().Panics != 1 {
		t.Fatalf("Panics %d after the planted emit, want 1 (the key reset)", pr.Stats().Panics)
	}
	pr.Offer(partition.Single(strValue("a")), keyedEvent(minute, "a"), t0+minute)
	if len(out) != 1 || out[0].Ts != t0+minute {
		t.Errorf("outputs %+v after the reset, want a@1 min (no stale anchor)", out)
	}
}

// keyedRateLimitProgram: one keyed rule, `first every 10 min`, TTL 10 min (= D, the §11.3 minimum).
const keyedRateLimitProgram = `language cep/0.1;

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

// TestAPurgeClearsTheRateLimitAnchor: SEMANTICS §8, §9 — the anchor is per-key state and dies with the purge. The
// built rule on one partition.Rule (single input, driven by hand): a@0 emits; the clock passes 0 + TTL and a purges
// (Purged 1); a@5 min, behind the clock, reaches the on-arrival body and must alert: inside 0 + 10 min a
// surviving anchor would suppress it. (The case needs an event behind the clock.)
func TestAPurgeClearsTheRateLimitAnchor(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "rate.cep", keyedRateLimitProgram)
	rule := p.Rules[0]
	var out []event.Event
	body := rule.NewBody(func(e event.Event) { out = append(out, e) })
	pr, err := partition.NewRule(partition.Config{Inputs: rule.Inputs, KeyTypes: rule.KeyTypes, TTL: rule.TTL, Body: body, OnArrival: rule.OnArrival})
	if err != nil {
		t.Fatal(err)
	}
	ev := func(at int64) event.Event {
		return event.Event{StreamID: 0, Ts: t0 + at, Values: []event.Value{strValue("a"), {Kind: event.TTimestamp, T: t0 + at}}}
	}
	pr.Offer(partition.Single(strValue("a")), ev(0), t0)
	pr.Apply(clock.WMAdvance{StreamID: 0, Contribution: t0 + 10*minute + 1, Moved: true})
	pr.Advance(nil)
	if pr.Stats().Purged != 1 {
		t.Fatalf("Purged %d, want 1", pr.Stats().Purged)
	}
	pr.Offer(partition.Single(strValue("a")), ev(5*minute), t0+5*minute)
	if len(out) != 2 || out[1].Ts != t0+5*minute {
		t.Errorf("outputs %v, want a@0 and a@5 min (a purge clears the anchor)", out)
	}
}

// TestExample07AlertsOncePerTenantForUnregisteredApps: example 07's cases at the body — an unregistered app (alert), a registered app (no
// alert), a null appId (alert with 'missing', SEMANTICS §1.1 + coalesce), another tenant's grant inside those 5 min
// (its own alert: UnknownAppConsent is limited per tenant), and a same-tenant grant inside them (suppressed).
func TestExample07AlertsOncePerTenantForUnregisteredApps(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "07-consent-gate.cep", readExample(t, "07-consent-gate.cep"))
	reg, err := table.New("RegisteredApps", []event.Attr{{Name: "appId", Type: event.TString}}, []string{"appId"})
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Upsert([][]event.Value{{strValue("known")}}); err != nil {
		t.Fatal(err)
	}
	snap := tableSnapshot(t, reg)
	x := startRule(t, ruleNamed(t, p, "UnknownAppConsent"))
	grant := func(at int64, tenant string, app event.Value) event.Event {
		e := newEvent(0, t0+at, strValue(tenant), app, strValue("admin"), tsValue(t0+at))
		e.Tables = snap
		return e
	}
	x.offer(grant(0, "t1", strValue("rogue")))         // alert
	x.offer(grant(10*minute, "t1", strValue("known"))) // registered: no alert
	x.offer(grant(20*minute, "t2", nullStr()))         // alert, appId 'missing'
	x.offer(grant(22*minute, "t3", strValue("other"))) // another tenant inside 5 min of 20: its own alert (limited per tenant)
	x.offer(grant(23*minute, "t2", strValue("other"))) // t2 again inside 5 min of its alert: suppressed
	want := [][]event.Value{
		{strValue("t1"), strValue("rogue"), tsValue(t0)},
		{strValue("t2"), strValue("missing"), tsValue(t0 + 20*minute)},
		{strValue("t3"), strValue("other"), tsValue(t0 + 22*minute)},
	}
	if len(x.out) != len(want) {
		t.Fatalf("outputs %+v, want %+v", x.out, want)
	}
	for i := range want {
		if !slices.Equal(x.out[i].Values, want[i]) {
			t.Errorf("output %d: %+v, want %+v", i, x.out[i].Values, want[i])
		}
	}
	if st := x.stats(); st.Suppressed != 1 || st.Errored != 0 {
		t.Errorf("stats %+v, want Suppressed 1, Errored 0", st)
	}
}

// TestFilterNoMatchAllocatesNothing: evaluating the filter on an event that does not match MUST NOT allocate (the
// body's row is a long-lived struct passed by pointer). The body's OnEvent is called directly,
// as partition calls it, on a born instance.
func TestFilterNoMatchAllocatesNothing(t *testing.T) {
	p := buildChecked(t, "body.cep", bodyRulesSrc) // not parallel: AllocsPerRun measures the whole process
	rule := ruleNamed(t, p, "Gt")
	var out []event.Event
	body := rule.NewBody(func(e event.Event) { out = append(out, e) })
	in := &partition.Instance{Key: partition.Single(strValue("a"))}
	in.Op = body.NewState(in)
	e := sEvent(0, "a", 1, 1, intAttr(3)) // 3 > 5 is false
	allocs := testing.AllocsPerRun(200, func() { body.OnEvent(in, e) })
	if allocs != 0 || len(out) != 0 {
		t.Errorf("%v allocations per non-matching event (want 0), %d outputs (want 0)", allocs, len(out))
	}
}
