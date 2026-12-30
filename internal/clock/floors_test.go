package clock_test

// The stream registry's floors: a stream is quiet once nothing has moved its time forward for idle after, and its
// contribution then runs from its own time at wall speed, never ahead of real time; a stream never seen runs
// from the deployment's start; contributions only rise; EndOfInput raises everything to +∞.

import (
	"slices"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
)

// Fail-closed ("silence is silence, the alert fires on time"): every input quiet, the clock moves at wall speed and
// a due absence fires on time; it does not stay put while all inputs are idle.
// S0 (d 1 min, idle after 30 s) carries the anchor; S1 (d 0, idle after 30 s) never sends; start = 0. The anchor is
// released, and the absence fires, only once the clock is past their instants.
func TestQuiet_AllInputsQuietClockMovesAtWallSpeedAbsenceFiresOnTime(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false, []clock.StreamSpec{
		{Name: "S0", Delay: 1 * minute, IdleAfter: 30 * second}, {Name: "S1", IdleAfter: 30 * second},
	}, 0, 0, 1)
	k := w.rc.NewInstance()
	w.rec.onEvent = func(in *clock.Instance, e event.Event) { in.Schedule(e.Ts+5*minute, clock.Completion, 1) }
	w.arrive(k, ev(0, 0, 1), 0) // adm S0 = −60000; S1 −∞ → clock −∞
	steps := []struct {
		now, s0, s1 int64 // contributions after the tick
		want        []item
	}{
		// 10000 − 0 < 30000: neither quiet; S0 = adm −60000, S1 −∞.
		{10 * second, -1 * minute, negInf, nil},
		// 30000 ≥ 30000: both quiet. S0 = 0 + 30000 − 60000 = −30000; S1 = 0 + 30000 − 0 = 30000. clock −30000.
		{30 * second, -30 * second, 30 * second, nil},
		// S0 = 60000 − 60000 = 0; S1 = 60000. clock 0 is ON the anchor's instant: not yet released.
		{1 * minute, 0, 1 * minute, nil},
		// S0 = 60001 − 60000 = 1; S1 = 60001. clock 1 > 0: the anchor is released, Completion due 300000.
		{1*minute + 1, 1, 1*minute + 1, []item{released(0, 0, 0, 1)}},
		// S0 = 359999 − 60000 = 299999: short.
		{6*minute - 1, 5*minute - 1, 6*minute - 1, nil},
		// S0 = 360000 − 60000 = 300000: ON the deadline — an approval at 10:05 could still come.
		{6 * minute, 5 * minute, 6 * minute, nil},
		// S0 = 360001 − 60000 = 300001 > 300000: fires on time — the first wall ms past deadline 10:05 + d.
		{6*minute + 1, 5*minute + 1, 6*minute + 1, []item{fired(0, 5*minute, clock.Completion, 1)}},
	}
	for _, s := range steps {
		got := w.tick(s.now)
		if w.reg.Contribution(0) != s.s0 || w.reg.Contribution(1) != s.s1 {
			t.Fatalf("tick %d: contributions %d, %d, want %d, %d", s.now, w.reg.Contribution(0), w.reg.Contribution(1), s.s0, s.s1)
		}
		if w.rc.Clock() != min(s.s0, s.s1) { // both rise, so the clamp never holds it above the min
			t.Fatalf("tick %d: clock %d, want %d", s.now, w.rc.Clock(), min(s.s0, s.s1))
		}
		if !slices.Equal(got, s.want) {
			t.Fatalf("tick %d: delivered %v, want %v", s.now, got, s.want)
		}
	}
}

// The floor runs from the stream's OWN last event time, not the wall minus d. A source that always delivers
// 2 s late (d = 0, idle after 1 min) goes quiet; after a tick at wall 10:10:02 an event stamped 10:10:00 arriving
// at 10:10:02 is NOT construct-late. (Under "wall − d" the floor would be 602000 and the event would be dropped.)
// Harness check "2.1 · quiet · a source that always delivers 2 s late"; each release waits for the floor to pass the
// event's instant.
func TestQuietFloorOfALaggingSourceKeepsItsEvents(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false, []clock.StreamSpec{{Name: "S", IdleAfter: 1 * minute}}, 0, 0)
	k := w.rc.NewInstance()
	// ts 0 arrives at wall 2000: adm 0, clock 0 — ON the event's instant: kept, not released.
	if sl, cl, got := w.arrive(k, ev(0, 0, 1), 2*second); sl || cl || len(got) != 0 {
		t.Fatalf("first event: late %v %v, delivered %v; want kept, not yet released", sl, cl, got)
	}
	// Tick at 602000: 602000 − 2000 = 600000 ≥ 60000 → quiet; floor = 0 + 600000 − 0 = 600000 (10:10:00).
	// 0 < 600000: the first event is released.
	if got, want := w.tick(10*minute+2*second), []item{released(0, 0, 0, 1)}; !slices.Equal(got, want) {
		t.Fatalf("tick 602000 delivered %v, want %v", got, want)
	}
	if got := w.reg.Contribution(0); got != 10*minute {
		t.Fatalf("quiet floor %d, want 600000 = last ts 0 + elapsed 600000 − d 0", got)
	}
	if got := w.rc.Clock(); got != 10*minute {
		t.Fatalf("clock %d, want 600000", got)
	}
	// ts 600000 arriving at 602000: adm before 0 → admitted; 600000 < 600000 is false → kept; the clock is ON
	// 600000 → not released yet.
	sl, cl, got := w.arrive(k, ev(0, 10*minute, 2), 10*minute+2*second)
	if sl || cl {
		t.Fatalf("10:10:00 arriving at 10:10:02: streamLate=%v constructLate=%v, want neither", sl, cl)
	}
	if len(got) != 0 {
		t.Fatalf("clock 600000 delivered %v; the event at 600000 waits for the floor to pass it", got)
	}
	// Quiet again: tick at 662000, 662000 − 602000 = 60000 ≥ 60000; floor = 600000 + 60000 − 0 = 660000 > 600000.
	if got, want := w.tick(11*minute+2*second), []item{released(0, 0, 10*minute, 2)}; !slices.Equal(got, want) {
		t.Fatalf("tick 662000 (clock %d) delivered %v, want %v", w.rc.Clock(), got, want)
	}
}

// contributionsAtTicks runs one stream (d 10 s, idle after 1 min, start = wall 0) whose event of ts 0 arrives at wall
// 0, then for 5 min a record every 50 s, stamped by trickle (nil: no records), and a tick every 20 s, behind the
// record of the same instant. It returns the contribution after each tick; a record must be judged late as given and
// must advance nothing.
func contributionsAtTicks(t *testing.T, trickle func(wall int64) int64, late bool) []int64 {
	t.Helper()
	reg := clock.NewStreamRegistry([]clock.StreamSpec{{Name: "S", Delay: 10 * second, IdleAfter: 1 * minute}}, 0)
	reg.ObserveEvent(0, 0, 0)
	var got []int64
	for wall := 10 * second; wall <= 5*minute; wall += 10 * second {
		if trickle != nil && wall%(50*second) == 0 {
			if sl, adv := reg.ObserveEvent(0, trickle(wall), wall); sl != late || adv.Moved {
				t.Fatalf("record at wall %d: (%v, %+v), want stream-late %v and no advance", wall, sl, adv, late)
			}
		}
		if wall%(20*second) == 0 {
			reg.ObserveTick(wall, nil)
			got = append(got, reg.Contribution(0))
		}
	}
	return got
}

// Records that never move their stream's time forward do not keep it from going quiet: its contribution rises at
// every tick from idle after on, exactly as it does without them. ts 0 at wall 0 gives the admission watermark
// 0 − 10 s = −10 s; from the tick at 60 s (60 − 0 ≥ 60) the floor is 0 + now − 10 s.
func TestStreamRegistryRecordsThatMoveNoTimeDoNotHoldOffTheQuietFloor(t *testing.T) {
	t.Parallel()
	want := []int64{-10 * second, -10 * second} // ticks at 20 s and 40 s: not yet quiet
	for now := 1 * minute; now <= 5*minute; now += 20 * second {
		want = append(want, now-10*second)
	}
	if got := contributionsAtTicks(t, nil, false); !slices.Equal(got, want) {
		t.Fatalf("no records: contributions %v, want %v", got, want)
	}
	for _, tc := range []struct {
		name    string
		trickle func(wall int64) int64
		late    bool
	}{
		// 0 < −10 s is false: admitted.
		{"a repeated timestamp", func(int64) int64 { return 0 }, false},
		// −9 s … −4 s: over the admission watermark, under the largest event time.
		{"admitted records behind the newest", func(wall int64) int64 { return wall/50 - 10*second }, false},
		// −59 s … −54 s, each one newer than the record before it: under −10 s.
		{"stream-late records", func(wall int64) int64 { return wall/50 - 1*minute }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := contributionsAtTicks(t, tc.trickle, tc.late); !slices.Equal(got, want) {
				t.Errorf("contributions %v, want those without the records, %v", got, want)
			}
		})
	}
}

// A source that stamps whole minutes and sends every 10 s repeats its largest timestamp five times a minute, and a
// repeat does not keep the stream awake. With d or idle after at least the minute, no event is late for the rule. With
// both shorter, the floor passes the minute at the tick of its 30th second, and the events of its 40th and 50th are
// late for the rule: 2 of 6 in each of 10 minutes.
func TestRuleClockACoarseSourceNeedsABoundOrAnIdleAfterOfItsStep(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		delay, idle int64
		wantLate    int
	}{
		{"both shorter, no bound", 0, 30 * second, 20},
		{"both shorter", 10 * second, 30 * second, 20},
		{"idle after of the step", 0, 1 * minute, 0},
		{"bound of the step", 1 * minute, 30 * second, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, false, []clock.StreamSpec{{Name: "S", Delay: tc.delay, IdleAfter: tc.idle}}, 0, 0)
			k := w.rc.NewInstance()
			late := 0
			for wall, seq := int64(0), uint64(1); wall < 10*minute; wall += second {
				if wall%(10*second) == 0 {
					streamLate, ruleLate, _ := w.arrive(k, ev(0, wall/minute*minute, seq), wall)
					if streamLate {
						t.Fatalf("the event at wall %d is late for its stream", wall)
					}
					if ruleLate {
						late++
					}
					seq++
				}
				w.tick(wall)
			}
			if late != tc.wantLate {
				t.Errorf("%d events late for the rule, want %d", late, tc.wantLate)
			}
		})
	}
}

// quietStep is one input to a stream and the contribution it leaves: an event (ts, arriving at wall) or a tick.
type quietStep struct {
	tick bool
	ts   int64 // an event's
	wall int64
	want int64
}

func quietTick(wall, want int64) quietStep      { return quietStep{tick: true, wall: wall, want: want} }
func quietEvent(ts, wall, want int64) quietStep { return quietStep{ts: ts, wall: wall, want: want} }

// runQuietSteps drives one stream (d 10 s, idle after 1 min, start = wall 0) whose event of ts 0 arrives at wall 0
// through the steps, and checks each contribution, which never falls.
func runQuietSteps(t *testing.T, steps []quietStep) {
	t.Helper()
	reg := clock.NewStreamRegistry([]clock.StreamSpec{{Name: "S", Delay: 10 * second, IdleAfter: 1 * minute}}, 0)
	reg.ObserveEvent(0, 0, 0)
	prev := reg.Contribution(0)
	for i, s := range steps {
		if s.tick {
			reg.ObserveTick(s.wall, nil)
		} else if late, _ := reg.ObserveEvent(0, s.ts, s.wall); late {
			t.Fatalf("step %d %+v: stream-late, want admitted", i, s)
		}
		got := reg.Contribution(0)
		if got < prev {
			t.Fatalf("step %d %+v: the contribution fell %d → %d", i, s, prev, got)
		}
		if got != s.want {
			t.Fatalf("step %d %+v: contribution %d, want %d", i, s, got, s.want)
		}
		prev = got
	}
}

// An event that moves its stream's time forward starts a new quiet period, from its own time and stamp; while that
// period runs the contribution stays where it was.
func TestStreamRegistryAnEventThatMovesTimeRestartsTheQuietPeriod(t *testing.T) {
	t.Parallel()
	runQuietSteps(t, []quietStep{
		quietTick(1*minute, 50*second),                 // quiet: 0 + 60 − 10
		quietTick(100*second, 90*second),               // 0 + 100 − 10
		quietEvent(40*second, 100*second, 90*second),   // time 0 → 40 s; 40 − 10 = 30 s is under the floor
		quietTick(159*second, 90*second),               // 159 − 100 = 59 s: not quiet
		quietTick(160*second, 90*second),               // quiet: 40 + 60 − 10 = 90 s, no higher
		quietTick(161*second, 91*second),               // 40 + 61 − 10
		quietEvent(200*second, 200*second, 190*second), // time 40 → 200 s: 200 − 10
		quietTick(259*second, 190*second),              // 259 − 200 = 59 s: not quiet
		quietTick(260*second, 250*second),              // quiet: 200 + 60 − 10
	})
}

// Events after one dated ahead of its arrival move their stream's time as if it carried its arrival's date, so they
// restart the quiet period. An event dated ahead moves that time too, though its date is no later than one before it,
// but only as far as its arrival.
func TestStreamRegistryEventsAfterOneDatedAheadRestartTheQuietPeriod(t *testing.T) {
	t.Parallel()
	runQuietSteps(t, []quietStep{
		quietEvent(10*minute, 10*second, 0),           // time 0 → 10 s, its arrival: 10 − 10
		quietEvent(20*second, 30*second, 10*second),   // time 10 → 20 s: 20 − 10
		quietTick(89*second, 10*second),               // 89 − 30 = 59 s: not quiet
		quietTick(90*second, 70*second),               // quiet: 20 + 60 − 10
		quietEvent(10*minute, 100*second, 90*second),  // the date of the first again: time 20 → 100 s, 100 − 10
		quietEvent(11*minute, 100*second, 90*second),  // a later date, the same arrival: moves nothing
		quietEvent(12*minute, 95*second, 90*second),   // dated ahead, with an earlier stamp: reaches 95 s, moves nothing
		quietEvent(100*second, 130*second, 90*second), // no further than 100 s: moves nothing
		quietTick(159*second, 90*second),              // 159 − 100 = 59 s: not quiet
		quietTick(160*second, 150*second),             // quiet: 100 + 60 − 10
	})
}

// A stream is quiet once idle after has fully elapsed, not one millisecond before; only an event that moves its time
// forward starts that count again, and an event at the last millisecond does so too.
func TestStreamRegistryQuietStartsExactlyAtIdleAfter(t *testing.T) {
	t.Parallel()
	const idle = 1 * minute
	for _, tc := range []struct {
		name  string
		steps []quietStep
	}{
		{"ticks alone", []quietStep{
			quietTick(idle-1, -10*second), // 59,999 < 60,000: the admission watermark, 0 − 10 s
			quietTick(idle, 50*second),    // 60,000 ≥ 60,000: 0 + 60 − 10
		}},
		{"an event that moves time, one millisecond before", []quietStep{
			quietEvent(1*second, idle-1, -9*second), // 1 − 10
			quietTick(idle, -9*second),              // 1 ms since the event
			quietTick(2*idle-2, -9*second),          // 59,999 since the event
			quietTick(2*idle-1, 51*second),          // 60,000 since the event: 1 + 60 − 10
		}},
		{"an event that moves time, at the instant, before its tick", []quietStep{
			quietEvent(1*second, idle, -9*second),
			quietTick(idle, -9*second),
			quietTick(2*idle-1, -9*second),
			quietTick(2*idle, 51*second),
		}},
		{"an event that moves time, at the instant, behind its tick", []quietStep{
			quietTick(idle, 50*second),
			quietEvent(1*second, idle, 50*second),
			quietTick(2*idle-1, 50*second),
			quietTick(2*idle, 51*second),
		}},
		{"a repeated timestamp, one millisecond before", []quietStep{
			quietEvent(0, idle-1, -10*second),
			quietTick(idle, 50*second),
		}},
		{"a repeated timestamp, at the instant", []quietStep{
			quietEvent(0, idle, -10*second),
			quietTick(idle, 50*second),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runQuietSteps(t, tc.steps)
		})
	}
}

// quietFloor is the quiet floor of a registry's one stream, as its walk shows it.
func quietFloor(reg *clock.StreamRegistry) int64 {
	var floor int64
	reg.Walk(func(_, _ string, state any) { floor = state.(clock.StreamState).Floor })
	return floor
}

// One record dated 10 min ahead of its arrival, the last before 4 min of silence among good ones every 10 s. It takes
// the stream's time to 1:00, its arrival, so the stream is quiet from 2:00 on and its floor runs at the tick's own time
// minus d, never past it; the records from 5:00 on find it there. The contribution is that of a record on time, and no
// good record is lost.
func TestStreamRegistryARecordDatedAheadNeverRunsTheQuietFloorAheadOfRealTime(t *testing.T) {
	t.Parallel()
	const delay = 2 * minute
	reg := clock.NewStreamRegistry([]clock.StreamSpec{{Name: "S", Delay: delay, IdleAfter: 1 * minute}}, 0)
	prev := negInf
	var lost []int64
	for wall := int64(0); wall <= 25*minute; wall += 10 * second {
		ts := wall
		if wall == 1*minute {
			ts = 11 * minute
		}
		if silent := wall > 1*minute && wall < 5*minute; !silent {
			if late, _ := reg.ObserveEvent(0, ts, wall); late || ts < reg.Contribution(0) {
				lost = append(lost, wall)
			}
		}
		reg.ObserveTick(wall, nil)
		quiet := wall >= 2*minute && wall < 5*minute
		if got := quietFloor(reg); got > wall-delay || quiet && got != wall-delay {
			t.Fatalf("tick %d: quiet floor %d, want at most the tick's time minus d, %d, and that while quiet", wall, got, wall-delay)
		}
		want := wall - delay
		if wall > 1*minute && wall < 2*minute { // silent and not yet quiet: 1:00 − 2:00
			want = -1 * minute
		}
		got := reg.Contribution(0)
		if got < prev {
			t.Fatalf("tick %d: the contribution fell %d → %d", wall, prev, got)
		}
		if got != want {
			t.Fatalf("tick %d: contribution %d, want %d", wall, got, want)
		}
		prev = got
	}
	if len(lost) != 0 {
		t.Errorf("records lost at %v, want none", lost)
	}
}

// contributionsEvery5s runs one stream (d 2 min, idle after 1 min, start = wall 0) for 10 min: every 5 s the record
// that arrives then, if stamp gives one, and a tick behind it. It returns the contribution after each tick, by its wall
// time.
func contributionsEvery5s(stamp func(wall int64) (ts int64, arrives bool)) map[int64]int64 {
	reg := clock.NewStreamRegistry([]clock.StreamSpec{{Name: "S", Delay: 2 * minute, IdleAfter: 1 * minute}}, 0)
	got := map[int64]int64{}
	for wall := int64(0); wall <= 10*minute; wall += 5 * second {
		if ts, arrives := stamp(wall); arrives {
			reg.ObserveEvent(0, ts, wall)
		}
		reg.ObserveTick(wall, nil)
		got[wall] = reg.Contribution(0)
	}
	return got
}

// A source whose records arrive 30 s after their time keeps that lag once it falls silent: its floor stays 30 s behind
// the tick's time minus d, never at it.
func TestStreamRegistryALaggingSourceKeepsItsLagOnceQuiet(t *testing.T) {
	t.Parallel()
	got := contributionsEvery5s(func(wall int64) (int64, bool) {
		return wall - 30*second, wall <= 1*minute && wall%(10*second) == 0
	})
	for wall := int64(0); wall <= 10*minute; wall += 5 * second {
		var want int64
		switch {
		case wall < 1*minute: // the newest record's admission watermark: a record every 10 s, 30 s old
			want = wall - wall%(10*second) - 30*second - 2*minute
		case wall < 2*minute: // the last record, 0:30 at 1:00, and not quiet: 0:30 − 2:00
			want = -90 * second
		default: // quiet: 0:30 + (wall − 1:00) − 2:00
			want = wall - 150*second
		}
		if got[wall] != want {
			t.Errorf("tick %d: contribution %d, want %d", wall, got[wall], want)
		}
	}
}

// A source stuck on one timestamp, repeated every 50 s, passes a deadline at 5:00 at the first tick strictly past
// d + 5:00 = 7:00.
func TestStreamRegistryAStuckSourcePassesADeadlineAtDelayPastIt(t *testing.T) {
	t.Parallel()
	got := contributionsEvery5s(func(wall int64) (int64, bool) { return 0, wall%(50*second) == 0 })
	for wall := int64(0); wall <= 10*minute; wall += 5 * second {
		if passed := got[wall] > 5*minute; passed != (wall > 7*minute) {
			t.Errorf("tick %d: contribution %d, past 5:00 is %v, want %v", wall, got[wall], passed, !passed)
		}
	}
}

// delivery is one item the walk delivered and the wall time it was delivered at.
type delivery struct {
	wall int64
	item item
}

const replySeq = 9 // the seq of the event that answers awaitReply's request

// awaitReply runs one rule over one stream (d 2 min, idle after 1 min, start = wall 0) for 10 min. A request of time 0
// arrives at wall 0; its release starts a timer due at 5:00, which the reply's release cancels. Every 5 s the event that
// arrives then, if there is one, and a tick behind it. It returns what the walk delivered, and the events the rule
// refused as late; the clock ends past the timer's due, so a timer that did not fire was cancelled.
func awaitReply(t *testing.T, arrivals map[int64]event.Event) (delivered []delivery, refused []evKey) {
	t.Helper()
	w := newWorld(t, false, []clock.StreamSpec{{Name: "S", Delay: 2 * minute, IdleAfter: 1 * minute}}, 0, 0)
	k := w.rc.NewInstance()
	w.rec.onEvent = func(in *clock.Instance, e event.Event) {
		switch e.Seq {
		case 1:
			in.Schedule(5*minute, clock.Completion, 1)
		case replySeq:
			in.Cancel(clock.Completion, 1)
		}
	}
	w.arrive(k, ev(0, 0, 1), 0)
	for wall := int64(0); wall <= 10*minute; wall += 5 * second {
		var got []item
		if e, arrives := arrivals[wall]; arrives {
			streamLate, constructLate, released := w.arrive(k, e, wall)
			if streamLate {
				t.Fatalf("wall %d: %+v is stream-late, want admitted", wall, evKeyOf(e))
			}
			if constructLate {
				refused = append(refused, evKeyOf(e))
			}
			got = released
		}
		for _, it := range append(got, w.tick(wall)...) {
			delivered = append(delivered, delivery{wall, it})
		}
	}
	if w.rc.Clock() <= 5*minute {
		t.Fatalf("the clock ended at %d, want it past the timer's due", w.rc.Clock())
	}
	return delivered, refused
}

// A reply that arrives on time cancels its request's timer, whether or not a record dated 3 min ahead of its arrival
// came before it. That record takes the stream's time to 0:10, its arrival, and the quiet floor stays at the tick's time
// minus d: 1:55 when the reply of 4:00 arrives at 4:00. The reply starts a new quiet period; from 5:00 on the floor is
// 4:00 + (wall − 4:00) − 2:00.
func TestRuleClockAReplyCancelsItsTimerDespiteARecordDatedAhead(t *testing.T) {
	t.Parallel()
	reply := ev(0, 4*minute, replySeq)
	for _, tc := range []struct {
		name     string
		arrivals map[int64]event.Event
		want     []delivery
	}{
		{"no record dated ahead", map[int64]event.Event{4 * minute: reply}, []delivery{
			{125 * second, released(0, 0, 0, 1)},               // quiet from 1:00: 2:05 − 2:00 is past 0
			{365 * second, released(0, 0, 4*minute, replySeq)}, // 6:05 − 2:00 is past 4:00
		}},
		{"a record dated ahead", map[int64]event.Event{10 * second: ev(0, 190*second, 2), 4 * minute: reply}, []delivery{
			{125 * second, released(0, 0, 0, 1)},          // quiet from 1:10: 2:05 − 2:00 is past 0
			{315 * second, released(0, 0, 190*second, 2)}, // 5:15 − 2:00 is past 3:10
			{365 * second, released(0, 0, 4*minute, replySeq)},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, refused := awaitReply(t, tc.arrivals)
			if len(refused) != 0 {
				t.Errorf("late for the rule: %+v, want none", refused)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("delivered %+v, want %+v", got, tc.want)
			}
		})
	}
}

// The timer of a source that runs 30 s ahead of real time and falls silent fires at the first tick strictly past
// d + 5:00, as it does for a source on time: the lead brings it forward by nothing.
func TestRuleClockASilentSourceAheadOfRealTimeFiresNoEarlier(t *testing.T) {
	t.Parallel()
	// 1:30 arrives at 1:00; quiet from 2:00, the floor is the tick's time − 2:00
	got, refused := awaitReply(t, map[int64]event.Event{1 * minute: ev(0, 90*second, 2)})
	want := []delivery{
		{125 * second, released(0, 0, 0, 1)},
		{215 * second, released(0, 0, 90*second, 2)},
		{425 * second, fired(0, 5*minute, clock.Completion, 1)}, // 7:05, not 6:35
	}
	if len(refused) != 0 || !slices.Equal(got, want) {
		t.Errorf("delivered %+v, late for the rule %+v; want %+v and none", got, refused, want)
	}
}

// A stream with no event yet runs from the deployment's start (its last event time and its quiet stamp); IdleAfter 0
// never goes quiet; a quiet floor is monotone and stays once the stream speaks again.
func TestQuiet_NeverSeenStreamStartsFromStart_IdleAfterZeroNeverQuiet(t *testing.T) {
	t.Parallel()
	const start = 1_000_000
	reg := clock.NewStreamRegistry([]clock.StreamSpec{
		{Name: "S0", Delay: 1 * minute, IdleAfter: 30 * second}, {Name: "S1", Delay: 1 * minute},
	}, start)
	var buf []clock.WMAdvance
	// 1010000 − 1000000 = 10000 < 30000: not quiet, still −∞.
	buf = reg.ObserveTick(start+10*second, buf[:0])
	if got := reg.Contribution(0); got != negInf {
		t.Fatalf("before IdleAfter: %d, want −∞", got)
	}
	// 30000 ≥ 30000: floor = 1000000 + 30000 − 60000 = 970000.
	buf = reg.ObserveTick(start+30*second, buf[:0])
	if got := reg.Contribution(0); got != start-30*second {
		t.Fatalf("quiet from start: %d, want 970000", got)
	}
	// floor = 1000000 + 100000 − 60000 = 1040000.
	buf = reg.ObserveTick(start+100*second, buf[:0])
	if got := reg.Contribution(0); got != start+40*second {
		t.Fatalf("quiet from start: %d, want 1040000", got)
	}
	if got := reg.Contribution(1); got != negInf {
		t.Fatalf("IdleAfter 0 stream moved by a tick: %d, want −∞", got)
	}
	// S0 speaks: ts 500000 (arr start+100000): adm = 440000 < floor 1040000 → contribution stays 1040000 (monotone).
	if late, adv := reg.ObserveEvent(0, 500*second, start+100*second); late || adv.Moved {
		t.Fatalf("event under the floor: (%v, %+v), want admitted, no advance", late, adv)
	}
	if got := reg.Contribution(0); got != start+40*second {
		t.Fatalf("contribution fell to %d, want 1040000 (only rises)", got)
	}
	// Not quiet any more at start+110000 (110000 − 100000 = 10000 < 30000): nothing moves.
	buf = reg.ObserveTick(start+110*second, buf[:0])
	if got := reg.Contribution(0); got != start+40*second {
		t.Fatalf("tick after the event moved S0 to %d, want 1040000", got)
	}
	// Quiet again at start+130000 (30000 ≥ 30000): floor = max(1040000, 500000 + 30000 − 60000 = 470000) = 1040000.
	buf = reg.ObserveTick(start+130*second, buf[:0])
	if got := reg.Contribution(0); got != start+40*second {
		t.Fatalf("quiet floor fell to %d, want 1040000", got)
	}
	_ = buf
}

// ObserveTick, ObserveVirtual and EndOfInput append to the caller's buffer and return it.
func TestRegistry_AppendsToCallerBuffer(t *testing.T) {
	t.Parallel()
	sentinel := clock.WMAdvance{StreamID: 99, Contribution: 42, Moved: true}
	reg := clock.NewStreamRegistry([]clock.StreamSpec{{Name: "S0", IdleAfter: 1}, {Name: "S1"}}, 0)
	for name, f := range map[string]func([]clock.WMAdvance) []clock.WMAdvance{
		"ObserveTick":    func(b []clock.WMAdvance) []clock.WMAdvance { return reg.ObserveTick(10, b) },
		"ObserveVirtual": func(b []clock.WMAdvance) []clock.WMAdvance { return reg.ObserveVirtual(20, b) },
		"EndOfInput":     func(b []clock.WMAdvance) []clock.WMAdvance { return reg.EndOfInput(b) },
	} {
		got := f([]clock.WMAdvance{sentinel})
		if len(got) == 0 || got[0] != sentinel {
			t.Errorf("%s did not append to the caller's buffer: %v", name, got)
		}
	}
}

// End of input (SEMANTICS §2.1: wm → +∞, all open state fires/expires): every contribution rises to +∞, and the
// walk delivers everything left, strict timers included, in order.
func TestEndOfInput_EverythingFires(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false, []clock.StreamSpec{{Name: "S0", Delay: 1 * minute}, {Name: "S1"}}, 0, 0, 1)
	k := w.rc.NewInstance()
	w.arrive(k, ev(0, 1000, 1), 1000)
	k.Schedule(5000, clock.Completion, 1)
	k.Schedule(6000, clock.Discard, 2)
	k.Schedule(7000, clock.TTLPurge, 0)
	w.buf = w.reg.EndOfInput(w.buf[:0])
	w.apply(w.buf)
	if w.reg.Contribution(0) != posInf || w.reg.Contribution(1) != posInf || w.rc.Clock() != posInf {
		t.Fatalf("after EndOfInput: %d %d clock %d, want all +∞", w.reg.Contribution(0), w.reg.Contribution(1), w.rc.Clock())
	}
	want := []item{released(0, 0, 1000, 1), fired(0, 5000, clock.Completion, 1), discarded(0, 2), fired(0, 7000, clock.TTLPurge, 0)}
	if got := w.rec.advance(w.rc); !slices.Equal(got, want) {
		t.Fatalf("delivered %v, want %v", got, want)
	}
}
