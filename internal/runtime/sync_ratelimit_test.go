package runtime_test

// The rate limit on the one-thread Sync path: `first every` suppresses ties, older events and exactly the interval's
// end, and re-anchors only on an emitted output.

import (
	"fmt"
	"math"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/runtime"
)

// TestFirstEverySuppressesTiesOlderEventsAndExactlyTheIntervalsEnd: SEMANTICS §8, outputs reaching the rate limit in arrival order, on the Sync path,
// one key, `first every 5 min` (keyedAlertProgram; n > 100 matches; every event inside S's 1-min bound). 10:00 emits; a tie at 10:00 and an older
// 09:59:30 (behind the anchor, accepted by the stream) are suppressed and never re-anchor; another key at 10:00:10
// emits (per key); 10:05:00.000 (= t_out + D) is suppressed; 10:05:00.001 emits and re-anchors; 10:10:00.001 is again
// exactly t_out + D: suppressed. Suppressed counts 4.
func TestFirstEverySuppressesTiesOlderEventsAndExactlyTheIntervalsEnd(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "keyed.cep", keyedAlertProgram)
	var got []string
	s := newFixtureSync(t, p, func(e event.Event) { got = append(got, e.Values[0].Str+"@"+rfc3339Millis(e.Ts)) })
	for _, x := range []struct {
		k  string
		at int64
	}{
		{"a", 0}, {"a", 0}, {"a", -30 * rtSec}, {"b", 10 * rtSec}, {"a", 5 * rtMin},
		{"a", 5*rtMin + 1}, {"a", 10*rtMin + 1},
	} {
		e := keyedEvent(x.k, 500, rtT0+x.at)
		stepSyncEvent(s, &e, rtT0+x.at)
	}
	want := []string{"a@" + rfc3339Millis(rtT0), "b@" + rfc3339Millis(rtT0+10*rtSec), "a@" + rfc3339Millis(rtT0+5*rtMin+1)}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("outputs %v, want %v", got, want)
	}
	if sup := s.Stats().Rules[0][0].Suppressed; sup != 4 {
		t.Errorf("Suppressed %d, want 4", sup)
	}
}

// TestFirstEveryHoldsToTheEndOfTimeWhenItsIntervalPassesTheLargestInstant: an alert less than the interval before the
// largest int64 suppresses everything after it, the largest instant included: the end of its interval saturates and does
// not wrap below it. The first event is dated ahead of its arrival, so the interval starts at that arrival.
func TestFirstEveryHoldsToTheEndOfTimeWhenItsIntervalPassesTheLargestInstant(t *testing.T) {
	t.Parallel()
	const top = math.MaxInt64
	p := buildProgram(t, "keyed.cep", keyedAlertProgram)
	var got []int64
	s, err := runtime.NewSync(runtime.FromPlan(p, freshTables(t, p), nil), top-10*rtMin, false,
		func(e event.Event) { got = append(got, e.Ts) })
	if err != nil {
		t.Fatalf("NewSync: %v", err)
	}
	for _, x := range []struct{ date, arrival int64 }{
		{top - 2*rtMin, top - 3*rtMin}, {top - rtMin, top - rtMin}, {top, top - rtMin}, {top, top},
	} {
		e := keyedEvent("a", 500, x.date)
		if late, _ := stepSyncEvent(s, &e, x.arrival); late {
			t.Fatalf("the event dated %d below the top is late", top-x.date)
		}
	}
	if len(got) != 1 || got[0] != top-2*rtMin {
		t.Errorf("outputs dated %v; want one, dated %d", got, int64(top-2*rtMin))
	}
	if sup := s.Stats().Rules[0][0].Suppressed; sup != 3 {
		t.Errorf("Suppressed %d, want 3", sup)
	}
}
