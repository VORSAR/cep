package clock_test

import (
	"testing"

	"github.com/vorsar/cep/internal/clock"
)

// An advance for a stream the rule does not read changes nothing.
func TestEdge_AdvanceForUnreadStreamIsIgnored(t *testing.T) {
	t.Parallel()
	rc := clock.NewRuleClock([]int{1})
	if c, moved := rc.ApplyAdvance(clock.WMAdvance{StreamID: 0, Contribution: 500, Moved: true}); c != negInf || moved {
		t.Fatalf("unread stream 0: ApplyAdvance = (%d, %v), want (−∞, false)", c, moved)
	}
	if c, moved := rc.ApplyAdvance(clock.WMAdvance{StreamID: 1, Contribution: 300, Moved: true}); c != 300 || !moved {
		t.Fatalf("read stream 1: ApplyAdvance = (%d, %v), want (300, true)", c, moved)
	}
	if c, moved := rc.ApplyAdvance(clock.WMAdvance{StreamID: 0, Contribution: 900, Moved: true}); c != 300 || moved {
		t.Fatalf("unread stream 0 again: ApplyAdvance = (%d, %v), want (300, false)", c, moved)
	}
}

// Moved false is no advance — including the zero value, which is stream 0 at time 0.
func TestEdge_MovedFalseIsNoAdvance(t *testing.T) {
	t.Parallel()
	rc := clock.NewRuleClock([]int{0})
	if c, moved := rc.ApplyAdvance(clock.WMAdvance{StreamID: 0, Contribution: 500}); c != negInf || moved {
		t.Fatalf("Moved false: (%d, %v), want (−∞, false)", c, moved)
	}
	if c, moved := rc.ApplyAdvance(clock.WMAdvance{}); c != negInf || moved {
		t.Fatalf("zero WMAdvance: (%d, %v), want (−∞, false)", c, moved)
	}
}

// The clock never retreats, and the min over inputs holds it at the slowest stream.
func TestEdge_ClampedMinNeverRetreats(t *testing.T) {
	t.Parallel()
	rc := clock.NewRuleClock([]int{0, 1})
	moveClockTo(rc, 100, 0)
	if c, _ := rc.ApplyAdvance(clock.WMAdvance{StreamID: 1, Contribution: 50, Moved: true}); c != 50 {
		t.Fatalf("clock %d, want min(100, 50) = 50", c)
	}
	if c, moved := rc.ApplyAdvance(clock.WMAdvance{StreamID: 1, Contribution: 40, Moved: true}); c != 50 || moved {
		t.Fatalf("a lower contribution: (%d, %v), want (50, false)", c, moved)
	}
}

// Subtractions saturate at math.MinInt64 and additions at math.MaxInt64; a wrap would make every later
// event stream-late, or a drain fall short of the last event.
func TestEdge_SaturatingArithmetic(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name      string
		delay, ts int64
	}{
		{"1 s below the floor", 1000, negInf + 10}, // MinInt64 + 10 − 1000 would wrap to MaxInt64 − 989
		{"MinInt64 − 1", 1, negInf},
		{"delay MaxInt64", posInf, -2}, // −2 − MaxInt64 would wrap
	} {
		reg := clock.NewStreamRegistry([]clock.StreamSpec{{Name: "S", Delay: c.delay}}, 0)
		if late, _ := reg.ObserveEvent(0, c.ts, 0); late {
			t.Fatalf("%s: the first event is stream-late", c.name)
		}
		if got := reg.Contribution(0); got != negInf {
			t.Fatalf("%s: Contribution = %d, want math.MinInt64", c.name, got)
		}
		if late, _ := reg.ObserveEvent(0, c.ts, 0); late {
			t.Fatalf("%s: an equal second event is stream-late (wrapped)", c.name)
		}
		virtualReg := clock.NewStreamRegistry([]clock.StreamSpec{{Name: "S", Delay: c.delay}}, 0)
		virtualReg.ObserveVirtual(c.ts, nil)
		if got := virtualReg.Contribution(0); got != negInf {
			t.Fatalf("%s: virtual floor = %d, want math.MinInt64", c.name, got)
		}
	}
	// A quiet floor at the top: the event takes its stream's time to its arrival, 0, and 0 + elapsed MaxInt64 is the
	// tick's own time. Its date plus the elapsed time would wrap.
	reg := clock.NewStreamRegistry([]clock.StreamSpec{{Name: "S", IdleAfter: 1}}, 0)
	reg.ObserveEvent(0, posInf-10, 0)
	reg.ObserveTick(posInf, nil)
	if got := reg.Contribution(0); got != posInf {
		t.Fatalf("quiet floor at MaxInt64 = %d, want math.MaxInt64", got)
	}
	// The drain at the top: one past an event of MaxInt64 would wrap, and leave the event unreleased.
	reg = clock.NewStreamRegistry([]clock.StreamSpec{{Name: "S"}}, 0)
	reg.ObserveEvent(0, posInf, 0)
	reg.Drain(nil)
	if got := reg.Contribution(0); got != posInf {
		t.Fatalf("drained past MaxInt64 = %d, want math.MaxInt64 (saturated)", got)
	}
}

// The quiet floor is never past the tick's own time where its parts meet the int64 bounds too: an event dated near the
// top takes its stream's time only to its arrival, so the estimate does not overflow, and the estimate minus d saturates.
func TestStreamRegistryQuietFloorIsLimitedAtTheInt64Bounds(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                          string
		delay, ts, arrival, now, want int64
	}{
		// The arrival, MaxInt64 − 1000, plus 997 elapsed is the tick; the date plus 997 would wrap.
		{"time and tick near the top", 0, posInf - 10, posInf - 1000, posInf - 3, posInf - 3},
		{"time and tick near the top, with a delay", 1000, posInf - 10, posInf - 1000, posInf - 3, posInf - 1003},
		// The arrival, 0, plus 1000 elapsed is the tick; the date plus 1000 would wrap.
		{"time near the top, tick far below", 0, posInf - 10, 0, 1000, 1000},
		{"time near the top, tick far below, with a delay", 3000, posInf - 10, 0, 1000, -2000},
		// The arrival, −20, plus 10 elapsed is the tick, −10; −10 − MaxInt64 saturates at MinInt64.
		{"delay MaxInt64", posInf, -15, -20, -10, negInf},
	} {
		reg := clock.NewStreamRegistry([]clock.StreamSpec{{Name: "S", Delay: c.delay, IdleAfter: 1}}, 0)
		reg.ObserveEvent(0, c.ts, c.arrival)
		reg.ObserveTick(c.now, nil)
		if got := quietFloor(reg); got != c.want {
			t.Errorf("%s: quiet floor %d, want %d", c.name, got, c.want)
		}
	}
}

// Advance with nothing due calls no callback; nil callbacks are then never touched.
func TestEdge_AdvanceWithNothingDueCallsNothing(t *testing.T) {
	t.Parallel()
	rc := clock.NewRuleClock([]int{0})
	k := rc.NewInstance()
	r := &recorder{t: t}
	if got := r.advance(rc); len(got) != 0 {
		t.Fatalf("fresh rule clock delivered %v", got)
	}
	moveClockTo(rc, 100, 0)
	k.Buffer(ev(0, 101, 1))
	k.Schedule(101, clock.Completion, 1)
	k.Schedule(100, clock.Discard, 2) // strict: due = clock waits
	if got := r.advance(rc); len(got) != 0 {
		t.Fatalf("nothing due at 100 delivered %v", got)
	}
	rc.Advance(clock.Callbacks{})
}
