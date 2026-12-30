package plan_test

// plan.Build over examples 07 and 09 and a partitioned, timed program — streams, schemas, delays, Derived, tables;
// per rule Inputs, KeyAttr, KeyType, TTL, OnArrival; 09's interval from ${lookback} (1 h 30 min), shown by the built
// body's behaviour; example 01's pattern rule; and the constructs that are refused with ErrUnsupported. Expected values
// are read off the program text by hand (SPEC §4.2: a source stream's time clause; `time arrival` and `ascending` have no bound).

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/plan"
)

type wantStream struct {
	name     string
	attrs    []event.Attr
	timeAttr int // the time attribute's index, or event.ArrivalTime: a `time arrival` source, or a derived stream (plan.Stream's doc)
	delay    int64
	idle     int64
	derived  bool
}

func assertStreams(t *testing.T, p *plan.App, want []wantStream) {
	t.Helper()
	if len(p.Streams) != len(want) {
		t.Fatalf("%d streams, want %d (declaration order, SEMANTICS §2.2)", len(p.Streams), len(want))
	}
	for i, w := range want {
		s := p.Streams[i]
		if s.Schema.Stream() != w.name {
			t.Errorf("stream %d is %q, want %q (declaration order is the stream id)", i, s.Schema.Stream(), w.name)
			continue
		}
		var got []event.Attr
		for j := 0; j < s.Schema.NumAttrs(); j++ {
			got = append(got, s.Schema.Attr(j))
		}
		if !slices.Equal(got, w.attrs) {
			t.Errorf("stream %s: attributes %+v, want %+v", w.name, got, w.attrs)
		}
		if s.Schema.TimeAttr() != w.timeAttr {
			t.Errorf("stream %s: TimeAttr %d, want %d", w.name, s.Schema.TimeAttr(), w.timeAttr)
		}
		if s.Delay != w.delay || s.IdleAfter != w.idle || s.Derived != w.derived {
			t.Errorf("stream %s: Delay %d, IdleAfter %d, Derived %v; want %d, %d, %v", w.name, s.Delay, s.IdleAfter, s.Derived, w.delay, w.idle, w.derived)
		}
	}
}

func attr(name string, ty event.Type) event.Attr { return event.Attr{Name: name, Type: ty} }
func optAttr(name string, ty event.Type) event.Attr {
	return event.Attr{Name: name, Type: ty, Optional: true}
}

// TestBuildPlansExample07sStreamsTableAndKeyedRule: one source stream (bound 1 min), one derived stream, one table, one rule keyed by tenant
// (`partition by tenantId of ConsentGrants ttl 10 min`).
func TestBuildPlansExample07sStreamsTableAndKeyedRule(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "07-consent-gate.cep", readExample(t, "07-consent-gate.cep"))
	assertStreams(t, p, []wantStream{
		{"ConsentGrants", []event.Attr{attr("tenantId", event.TString), optAttr("appId", event.TString), attr("grantedBy", event.TString), attr("ts", event.TTimestamp)}, 3, minute, 0, false},
		{"ConsentAlerts", []event.Attr{attr("tenantId", event.TString), attr("appId", event.TString), attr("ts", event.TTimestamp)}, event.ArrivalTime, 0, 0, true},
	})
	if len(p.Tables) != 1 {
		t.Fatalf("%d tables, want 1", len(p.Tables))
	}
	tb := p.Tables[0]
	if tb.Name != "RegisteredApps" || !slices.Equal(tb.Attrs, []event.Attr{attr("appId", event.TString)}) || !slices.Equal(tb.Key, []string{"appId"}) {
		t.Errorf("table %+v, want RegisteredApps(appId string) primary key (appId)", tb)
	}
	if len(p.Rules) != 1 {
		t.Fatalf("%d rules, want 1", len(p.Rules))
	}
	r := p.Rules[0]
	if r.Name != "UnknownAppConsent" || !slices.Equal(r.Inputs, []int{0}) {
		t.Errorf("rule %q reads %v, want UnknownAppConsent reading [0]", r.Name, r.Inputs)
	}
	if !reflect.DeepEqual(r.KeyAttrs, [][]int{{0}}) || !slices.Equal(r.KeyTypes, []event.Type{event.TString}) || r.TTL != 10*minute {
		t.Errorf("rule %s: KeyAttrs %v, KeyTypes %v, TTL %d; want [[0]] (tenantId), [string], 10 min", r.Name, r.KeyAttrs, r.KeyTypes, r.TTL)
	}
	if !r.OnArrival {
		t.Errorf("rule %s: OnArrival false; a plain body sees each event on arrival", r.Name)
	}
	if r.NewBody == nil {
		t.Errorf("rule %s: NewBody is nil", r.Name)
	}
}

// TestBuildPlansExample09sQuotedStreamAndKeylessRule: a backticked stream name, params resolved by validate.Check, a key-less rate-limited rule.
func TestBuildPlansExample09sQuotedStreamAndKeylessRule(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "09-params-and-quoting.cep", readExample(t, "09-params-and-quoting.cep"))
	assertStreams(t, p, []wantStream{
		{"agent-events", []event.Attr{attr("agentId", event.TString), attr("risk", event.TFloat), attr("env", event.TString), attr("ts", event.TTimestamp)}, 3, 2 * minute, 0, false},
		{"RiskAlerts", []event.Attr{attr("agentId", event.TString), attr("scaled", event.TFloat), attr("ts", event.TTimestamp)}, event.ArrivalTime, 0, 0, true},
	})
	if len(p.Tables) != 0 {
		t.Errorf("%d tables, want 0", len(p.Tables))
	}
	if len(p.Rules) != 1 {
		t.Fatalf("%d rules, want 1", len(p.Rules))
	}
	r := p.Rules[0]
	if r.Name != "HighRisk" || !slices.Equal(r.Inputs, []int{0}) || r.KeyAttrs != nil || !slices.Equal(r.KeyTypes, []event.Type{event.TString}) || r.TTL != 0 || !r.OnArrival {
		t.Errorf("rule %+v; want HighRisk reading [0], key-less (KeyAttr nil, string, TTL 0), OnArrival", r)
	}
}

// TestBuildTakesTheRateLimitIntervalFromTheLookbackParam: 09's `output first every ${lookback}` with lookback = 1 hour 30 min (the param's
// default) — a firing event at 0, then firing events (same agent) at 1 h 30 min (suppressed: t ≤ anchor + D,
// SEMANTICS §8) and 1 h 30 min + 1 ms (emits). With D taken as anything shorter, the 1 h 30 min event emits; with
// anything longer, the last one is suppressed.
func TestBuildTakesTheRateLimitIntervalFromTheLookbackParam(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "09-params-and-quoting.cep", readExample(t, "09-params-and-quoting.cep"))
	x := startRule(t, ruleNamed(t, p, "HighRisk"))
	fire := func(at int64) event.Event {
		return newEvent(0, t0+at, strValue("a1"), floatValue(0.9), strValue("prod"), tsValue(t0+at))
	}
	x.offer(fire(0))
	x.offer(fire(90 * minute))
	x.offer(fire(90*minute + 1))
	if got, want := x.times(), []int64{0, 90*minute + 1}; !slices.Equal(got, want) {
		t.Errorf("emitted at %v, want %v (D = ${lookback} = 1 h 30 min, ties suppressed)", got, want)
	}
	if st := x.stats(); st.Suppressed != 1 || st.Errored != 0 {
		t.Errorf("stats %+v, want Suppressed 1, Errored 0", st)
	}
}

// partitionedAndTimedSrc covers what 07 and 09 do not: a partitioned rule with an int key, an `idle after`, an ascending
// stream and a `time arrival` stream (both bound 0).
const partitionedAndTimedSrc = `language cep/0.1;

stream S (k string, n int, ts timestamp)
  time ts watermark bounded 15 min idle after 2 min;

stream Ordered (k string, ts timestamp)
  time ts watermark ascending;

stream Arr (k string, n int)
  time arrival;

stream O (k string, n int, ts timestamp);

stream P (k string, n int, ts timestamp);

rule ByN
  intent 'Keyed by an int attribute.'
  partition by n of S ttl 1 hour
  from S[n > 0]
  select k, n
  insert into O;

rule ByK
  intent 'Keyed by a string attribute of an arrival stream.'
  partition by k of Arr ttl 20 min
  from Arr
  select k, n
  insert into P;
`

func TestBuildPlansIntKeysIdleAfterAscendingAndArrivalStreams(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "build.cep", partitionedAndTimedSrc)
	assertStreams(t, p, []wantStream{
		{"S", []event.Attr{attr("k", event.TString), attr("n", event.TInt), attr("ts", event.TTimestamp)}, 2, 15 * minute, 2 * minute, false},
		{"Ordered", []event.Attr{attr("k", event.TString), attr("ts", event.TTimestamp)}, 1, 0, 0, false},
		{"Arr", []event.Attr{attr("k", event.TString), attr("n", event.TInt)}, event.ArrivalTime, 0, 0, false},
		{"O", []event.Attr{attr("k", event.TString), attr("n", event.TInt), attr("ts", event.TTimestamp)}, event.ArrivalTime, 0, 0, true},
		{"P", []event.Attr{attr("k", event.TString), attr("n", event.TInt), attr("ts", event.TTimestamp)}, event.ArrivalTime, 0, 0, true},
	})
	if len(p.Rules) != 2 {
		t.Fatalf("%d rules, want 2", len(p.Rules))
	}
	byN, byK := p.Rules[0], p.Rules[1]
	if byN.Name != "ByN" || !slices.Equal(byN.Inputs, []int{0}) || !reflect.DeepEqual(byN.KeyAttrs, [][]int{{1}}) || !slices.Equal(byN.KeyTypes, []event.Type{event.TInt}) || byN.TTL != hour || !byN.OnArrival {
		t.Errorf("rule %+v; want ByN reading [0], KeyAttr [1] (n), KeyType int, TTL 1 h, OnArrival", byN)
	}
	if byK.Name != "ByK" || !slices.Equal(byK.Inputs, []int{2}) || !reflect.DeepEqual(byK.KeyAttrs, [][]int{{0}}) || !slices.Equal(byK.KeyTypes, []event.Type{event.TString}) || byK.TTL != 20*minute || !byK.OnArrival {
		t.Errorf("rule %+v; want ByK reading [2], KeyAttr [0] (k), KeyType string, TTL 20 min, OnArrival", byK)
	}
}

// TestBuildPlansExample01sPattern: the kill switch reads one stream, keyed by agentId with a ttl of 15 min. Its events
// wait in the rule's clock, since a pattern is matched in the order of their dates, and its four expect blocks are kept.
func TestBuildPlansExample01sPattern(t *testing.T) {
	t.Parallel()
	p := buildChecked(t, "01-agent-kill-switch.cep", readExample(t, "01-agent-kill-switch.cep"))
	if len(p.Rules) != 1 || len(p.Expects) != 4 {
		t.Fatalf("%d rules and %d expect blocks, want 1 and 4", len(p.Rules), len(p.Expects))
	}
	r := p.Rules[0]
	if r.Name != "AgentKillSwitch" || r.Target != 1 || !slices.Equal(r.Inputs, []int{0}) || r.OnArrival {
		t.Errorf("rule %q reads %v into %d, on arrival %v; want AgentKillSwitch reading [0] into 1, not on arrival", r.Name, r.Inputs, r.Target, r.OnArrival)
	}
	if !reflect.DeepEqual(r.KeyAttrs, [][]int{{0}}) || !slices.Equal(r.KeyTypes, []event.Type{event.TString}) || r.TTL != 15*minute {
		t.Errorf("KeyAttrs %v, KeyTypes %v, TTL %d; want [[0]] (agentId), [string], 15 min", r.KeyAttrs, r.KeyTypes, r.TTL)
	}
}

// TestBuildRefusesWhatThisReleaseCannotRun: Build refuses with ErrUnsupported, naming the rule and the construct, a
// window body (02), a pattern with an `and` group (06) or with a timed absence (01 with one added), and a plain rule
// whose filter or select uses an expression that cannot run yet (05: text operators). It returns no plan with the error.
func TestBuildRefusesWhatThisReleaseCannotRun(t *testing.T) {
	t.Parallel()
	const within = "  within ${kill_window}\n"
	killSwitch := readExample(t, "01-agent-kill-switch.cep")
	if n := strings.Count(killSwitch, within); n != 1 {
		t.Fatalf("example 01 has %d lines %q, want 1", n, within)
	}
	absence := strings.Replace(killSwitch, within, "    and not AgentActions[action == 'revoke'] for 3 min\n"+within, 1)
	for _, c := range []struct{ name, src, rule, construct string }{
		{"a window", readExample(t, "02-cron-digest.cep"), "DailyDigest", "a window body"},
		{"a group", readExample(t, "06-once-and-group.cep"), "BadRollout", "a logical and group"},
		{"a timed absence", absence, "AgentKillSwitch", "a timed absence"},
		{"a text operator", readExample(t, "05-text-operators.cep"), "SuspiciousPromptText", "a text operator"},
	} {
		p, err := tryBuild(t, checkedModel(t, c.name, c.src))
		if !errors.Is(err, plan.ErrUnsupported) || p != nil {
			t.Errorf("%s: Build = %v, %v; want nil and ErrUnsupported", c.name, p, err)
			continue
		}
		if want := "plan: rule " + c.rule + ": " + c.construct + ": " + plan.ErrUnsupported.Error(); err.Error() != want {
			t.Errorf("%s: Build: %q, want %q", c.name, err, want)
		}
	}
}
