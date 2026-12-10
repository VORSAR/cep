package runtime_test

// The rate limit on the one-thread Sync path: `first every` suppresses ties, older events and exactly the interval's
// end, and re-anchors only on an emitted output.

import (
	"fmt"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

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
