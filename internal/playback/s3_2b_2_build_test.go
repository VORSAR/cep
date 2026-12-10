package playback_test

import (
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// TestSyncSuppressedMatchAllocatesNothing (zero allocations per event through the rate limit): a
// matching event the rate limit suppresses allocates nothing on the one-thread replay path.
func TestSyncSuppressedMatchAllocatesNothing(t *testing.T) {
	p := buildProgram(t, "bk-keyed.cep", keyedAlertProgram) // partition by k of S ttl 10 min; from S[n > 100]; output first every 5 min
	outs := 0
	s := newFixtureSync(t, p, func(event.Event) { outs++ })
	ts := ldT0
	e := keyedEvent("a", 500, ts) // matches and emits: the anchor is set
	stepSyncEvent(s, &e, ts)
	vals := []event.Value{ldStr("a"), {Kind: event.TInt, I: 500}, {Kind: event.TTimestamp}}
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
