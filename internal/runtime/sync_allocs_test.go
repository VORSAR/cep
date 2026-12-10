package runtime_test

// The one-thread Sync path's allocations: a non-matching event, of a key-less rule or of a resident key as time
// advances, and a match the rate limit suppresses, each allocate nothing.

import (
	"testing"

	"github.com/vorsar/cep/internal/event"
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
	return event.Event{StreamID: 0, Ts: ts, Values: []event.Value{rtStr(k), {Kind: event.TInt, I: n}, {Kind: event.TTimestamp, T: ts}}}
}

// TestSyncEventStepAllocatesNothingForANonMatchingResidentKeyAsTimeAdvances: the replay path's event step allocates nothing for a non-matching
// event of a resident key. TestSyncNoMatchAllocatesNothing holds the event time still (no watermark moves); here each
// event is 1 ms later, so the stream's admission and the virtual floor move every step, as in any real recording.
func TestSyncEventStepAllocatesNothingForANonMatchingResidentKeyAsTimeAdvances(t *testing.T) {
	p := buildProgram(t, "bk-keyed.cep", keyedAlertProgram)
	outs := 0
	s := newFixtureSync(t, p, func(event.Event) { outs++ })
	ts := rtT0
	e := keyedEvent("a", 500, ts) // the key becomes resident (and alerts once)
	stepSyncEvent(s, &e, ts)
	vals := []event.Value{rtStr("a"), {Kind: event.TInt, I: 1}, {Kind: event.TTimestamp}}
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

// TestSyncNoMatchAllocatesNothing: a non-matching event through the Sync path allocates nothing. Steady state: one
// key-less rule (09's shape, filter false for this event), the same event time every step, so no watermark moves;
// the keyed path with moving watermarks is TestSyncEventStepAllocatesNothingForANonMatchingResidentKeyAsTimeAdvances. Not parallel: AllocsPerRun
// measures the process.
func TestSyncNoMatchAllocatesNothing(t *testing.T) {
	p := buildProgram(t, "09", exampleSource(t, "09-params-and-quoting.cep"))
	outs := 0
	s := newFixtureSync(t, p, func(event.Event) { outs++ })
	e := event.Event{StreamID: 0, Ts: rtT0, Values: []event.Value{rtStr("a1"), {Kind: event.TFloat, F: 0.1}, rtStr("prod"), {Kind: event.TTimestamp, T: rtT0}}}
	stepSyncEvent(s, &e, rtT0)
	allocs := testing.AllocsPerRun(200, func() { stepSyncEvent(s, &e, rtT0) })
	if allocs != 0 || outs != 0 {
		t.Errorf("%v allocations per non-matching event on the Sync path (want 0); %d outputs (want 0)", allocs, outs)
	}
}

// TestSyncSuppressedMatchAllocatesNothing (zero allocations per event through the rate limit): a
// matching event the rate limit suppresses allocates nothing on the one-thread replay path.
func TestSyncSuppressedMatchAllocatesNothing(t *testing.T) {
	p := buildProgram(t, "bk-keyed.cep", keyedAlertProgram) // partition by k of S ttl 10 min; from S[n > 100]; output first every 5 min
	outs := 0
	s := newFixtureSync(t, p, func(event.Event) { outs++ })
	ts := rtT0
	e := keyedEvent("a", 500, ts) // matches and emits: the anchor is set
	stepSyncEvent(s, &e, ts)
	vals := []event.Value{rtStr("a"), {Kind: event.TInt, I: 500}, {Kind: event.TTimestamp}}
	allocs := testing.AllocsPerRun(500, func() {
		ts++ // 1 ms later: inside the interval, so the output is suppressed
		vals[2].T = ts
		e = event.Event{StreamID: 0, Ts: ts, Values: vals}
		stepSyncEvent(s, &e, ts)
	})
	if allocs != 0 || outs != 1 {
		t.Errorf("%v allocations per suppressed match (want 0); %d outputs (want 1)", allocs, outs)
	}
}
