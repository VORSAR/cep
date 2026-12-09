package playback_test

// Edge cases of the replay path: a non-matching resident key's allocations as time advances, a partition clause
// keying one stream twice, and the rate limit's boundaries. Prefix: bk.

import (
	"fmt"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/parser"
	"github.com/vorsar/cep/internal/validate"
)

// keyedAlertProgram: one keyed plain rule with a filter that the probe events fail; a second stream so a fixture's virtual
// floor moves too.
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
	return event.Event{StreamID: 0, Ts: ts, Values: []event.Value{ldStr(k), {Kind: event.TInt, I: n}, {Kind: event.TTimestamp, T: ts}}}
}

// TestSyncEventStepAllocatesNothingForANonMatchingResidentKeyAsTimeAdvances: the replay path's event step allocates nothing for a non-matching
// event of a resident key. TestSyncNoMatchAllocatesNothing holds the event time still (no watermark moves); here each
// event is 1 ms later, so the stream's admission and the virtual floor move every step, as in any real recording.
func TestSyncEventStepAllocatesNothingForANonMatchingResidentKeyAsTimeAdvances(t *testing.T) {
	p := buildProgram(t, "bk-keyed.cep", keyedAlertProgram)
	outs := 0
	s := newFixtureSync(t, p, func(event.Event) { outs++ })
	ts := ldT0
	e := keyedEvent("a", 500, ts) // the key becomes resident (and alerts once)
	stepSyncEvent(s, &e, ts)
	vals := []event.Value{ldStr("a"), {Kind: event.TInt, I: 1}, {Kind: event.TTimestamp}}
	allocs := testing.AllocsPerRun(500, func() {
		ts++
		vals[2].T = ts
		e = event.Event{StreamID: 0, Ts: ts, Values: vals}
		stepSyncEvent(s, &e, ts)
	})
	if allocs != 0 || outs != 1 {
		t.Errorf("%v allocations per non-matching event of a resident key with a moving watermark (want 0); %d outputs (want 1)", allocs, outs)
	}
}

// bkTwoKeysSrc keys stream S twice in one partition clause: by k and by j. validate.Check refuses it: E-PART-004 at
// the second key.
const bkTwoKeysSrc = `language cep/0.1;

stream S (k string, j string, ts timestamp)
  time ts watermark bounded 1 min;

stream O (k string, j string, ts timestamp);

rule Pair
  intent 'Alert per (k, j) at most once per 5 min.'
  partition by k of S, j of S ttl 10 min
  from S
  select k, j
  output first every 5 min
  insert into O;
`

// TestBreakitPartitionKeyNotDropped: a partition clause naming two keys of one stream is refused at deploy (a stream
// named twice in a partition clause is refused, E-PART-004): validate.Check returns no app and that one diagnostic,
// so no plan ever keeps one key of the two and drops the other.
func TestBreakitPartitionKeyNotDropped(t *testing.T) {
	t.Parallel()
	res, err := parser.Parse("bk-twokeys.cep", bkTwoKeysSrc)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	app, diags := validate.Check(res.App, validate.Options{})
	if app != nil || len(diags) != 1 || diags[0].Code != "E-PART-004" {
		t.Fatalf("validate.Check = app %v, %v; want no app and one E-PART-004 (SPEC: a stream keyed twice in one partition clause is refused)", app != nil, diags)
	}
}

// TestFirstEverySuppressesTiesOlderEventsAndExactlyTheIntervalsEnd: SEMANTICS §8, outputs reaching the rate limit in arrival order, on the Sync path,
// one key, `first every 5 min` (keyedAlertProgram; n > 100 matches; every event inside S's 1-min bound). 10:00 emits; a tie at 10:00 and an older
// 09:59:30 (behind the anchor, accepted by the stream) are suppressed and never re-anchor; another key at 10:00:10
// emits (per key); 10:05:00.000 (= t_out + D) is suppressed; 10:05:00.001 emits and re-anchors; 10:10:00.001 is again
// exactly t_out + D: suppressed. Suppressed counts 4.
func TestFirstEverySuppressesTiesOlderEventsAndExactlyTheIntervalsEnd(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "bk-keyed.cep", keyedAlertProgram)
	var got []string
	s := newFixtureSync(t, p, func(e event.Event) { got = append(got, e.Values[0].Str+"@"+rfc3339Millis(e.Ts)) })
	for _, x := range []struct {
		k  string
		at int64
	}{
		{"a", 0}, {"a", 0}, {"a", -30 * rtSec}, {"b", 10 * rtSec}, {"a", 5 * rtMin},
		{"a", 5*rtMin + 1}, {"a", 10*rtMin + 1},
	} {
		e := keyedEvent(x.k, 500, ldT0+x.at)
		stepSyncEvent(s, &e, ldT0+x.at)
	}
	want := []string{"a@" + rfc3339Millis(ldT0), "b@" + rfc3339Millis(ldT0+10*rtSec), "a@" + rfc3339Millis(ldT0+5*rtMin+1)}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("outputs %v, want %v", got, want)
	}
	if sup := s.Stats().Rules[0][0].Suppressed; sup != 4 {
		t.Errorf("Suppressed %d, want 4", sup)
	}
}
