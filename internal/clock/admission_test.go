package clock_test

import (
	"math"
	"slices"
	"testing"

	"github.com/vorsar/cep/internal/clock"
)

// TestAdmissionIsTheStreamsOwnWatermark: Admission is the largest min(event time, arrival) of the stream's own admitted
// events, less d. It is never moved by a stream-late event, an idle tick, the virtual floor or the drain, which raise
// only the contribution (SEMANTICS §2.1). An on-arrival rule's keys expire on it.
func TestAdmissionIsTheStreamsOwnWatermark(t *testing.T) {
	const S, T = 0, 1
	r := clock.NewStreamRegistry([]clock.StreamSpec{
		{Name: "S", Delay: 10, IdleAfter: 5},
		{Name: "T", Delay: 0},
	}, 0)
	if got := r.Admission(S); got != math.MinInt64 {
		t.Fatalf("before any event: Admission %d; want MinInt64", got)
	}
	r.ObserveEvent(S, 100, 100)
	if got := r.Admission(S); got != 90 {
		t.Fatalf("after S@100 (d 10): Admission %d; want 90", got)
	}
	if late, _ := r.ObserveEvent(S, 80, 101); !late || r.Admission(S) != 90 {
		t.Fatalf("a stream-late S@80: late %v, Admission %d; want true, 90", late, r.Admission(S))
	}
	r.ObserveEvent(T, 500, 102)
	r.ObserveVirtual(500, nil)
	r.ObserveTick(10_000, nil)
	r.Drain(nil)
	if got, c := r.Admission(S), r.Contribution(S); got != 90 || c <= 90 {
		t.Fatalf("after T@500, the virtual floor, a tick and the drain: Admission %d (want 90), contribution %d (want above it)", got, c)
	}
}

// ruleReader is one rule with one key, and how many events the key kept.
type ruleReader struct {
	rc   *clock.RuleClock
	k    *clock.Instance
	rec  *recorder
	sids []int
	kept int
}

func newRuleReader(t *testing.T, sids ...int) *ruleReader {
	rc := clock.NewRuleClock(sids)
	return &ruleReader{rc: rc, k: rc.NewInstance(), rec: &recorder{t: t}, sids: sids}
}

// TestStreamRegistryAnEventInsideItsBoundIsNeverLate: an event that arrives within d of its own time is neither
// stream-late nor late for a rule that reads its stream, whatever dates other events carry. Random logs of one and two
// streams, with ticks, and events dated up to an hour ahead of their arrival or further back than d; one rule reads each
// stream alone and one reads them all. After every input each contribution is at most the latest arrival or tick less
// its stream's d, and at the end of input every event a rule kept is released to it.
func TestStreamRegistryAnEventInsideItsBoundIsNeverLate(t *testing.T) {
	t.Parallel()
	const inputs = 200
	ahead := 0      // events dated ahead of their arrival
	endangered := 0 // events inside their bound, though further than d behind an earlier event's date
	for seed := uint64(1); seed <= 500; seed++ {
		r := &xorshift{s: seed * 0x2545F4914F6CDD1D}
		specs := make([]clock.StreamSpec, 1+r.intn(2))
		latest := make([]int64, len(specs)) // per stream, the largest event time so far
		all := make([]int, len(specs))
		var rules []*ruleReader
		for sid := range specs {
			specs[sid] = clock.StreamSpec{Delay: int64(r.intn(4)) * int64(r.intn(40_000)), IdleAfter: int64(r.intn(3)) * 20 * second}
			latest[sid], all[sid] = negInf, sid
			rules = append(rules, newRuleReader(t, sid))
		}
		rules = append(rules, newRuleReader(t, all...))
		now := int64(r.intn(1_000_000))
		reg := clock.NewStreamRegistry(specs, now)
		apply := func(advs ...clock.WMAdvance) {
			for _, rule := range rules {
				for _, a := range advs {
					rule.rc.ApplyAdvance(a)
				}
			}
		}
		for i := range inputs {
			now += int64(r.intn(20_000))
			if r.intn(4) == 0 {
				apply(reg.ObserveTick(now, nil)...)
			} else {
				sid := r.intn(len(specs))
				d := specs[sid].Delay
				var ts int64
				switch r.intn(4) {
				case 0:
					ts = now + 1 + int64(r.intn(int(60*minute)))
					ahead++
				case 1:
					ts = now - d - 1 - int64(r.intn(int(minute)))
				default:
					ts = now - int64(r.intn(int(d)+1))
				}
				inside := now-ts <= d
				if inside && latest[sid] != negInf && ts < latest[sid]-d {
					endangered++
				}
				latest[sid] = max(latest[sid], ts)
				late, adv := reg.ObserveEvent(sid, ts, now)
				if late && inside {
					t.Fatalf("seed %d, input %d: an event of stream %d (d %d) dated %d, arriving at %d, is stream-late", seed, i, sid, d, ts, now)
				}
				apply(adv)
				for _, rule := range rules {
					if late || !slices.Contains(rule.sids, sid) {
						continue
					}
					switch constructLate := rule.k.Buffer(ev(sid, ts, uint64(i))); {
					case !constructLate:
						rule.kept++
					case inside:
						t.Fatalf("seed %d, input %d: an event of stream %d (d %d) dated %d, arriving at %d, is late for the rule of streams %v, its clock at %d",
							seed, i, sid, d, ts, now, rule.sids, rule.rc.Clock())
					}
				}
			}
			for sid := range specs {
				if c := reg.Contribution(sid); c > now-specs[sid].Delay {
					t.Fatalf("seed %d, input %d: stream %d contributes %d at %d, want at most %d less", seed, i, sid, c, now, specs[sid].Delay)
				}
			}
			for _, rule := range rules {
				rule.rec.advance(rule.rc)
			}
		}
		apply(reg.EndOfInput(nil)...)
		for _, rule := range rules {
			rule.rec.advance(rule.rc)
			if got := len(rule.rec.items); got != rule.kept {
				t.Fatalf("seed %d: the rule of streams %v was given %d events, want the %d it kept", seed, rule.sids, got, rule.kept)
			}
		}
	}
	if ahead < 10_000 || endangered < 10_000 {
		t.Fatalf("%d events dated ahead, %d inside their bound behind such a date; want at least 10000 of each", ahead, endangered)
	}
}

// An agent reads a secret at 10:00 and sends it out at 10:04; between them, at 10:01, a record dated 10:21 arrives. With
// d = 1 min that record takes the clock to 10:00, its arrival less d, so the send is on time and is released once the
// clock is past 10:04. The record itself waits for the clock to pass 10:21.
func TestRuleClockReleasesAnEventOnTimeDespiteAnotherDatedAhead(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false, []clock.StreamSpec{{Name: "AgentActions", Delay: 1 * minute}}, 0, 0)
	k := w.rc.NewInstance()
	for _, s := range []struct {
		ts, arrival, clock int64
		seq                uint64
		want               []item
	}{
		{0, 0, -1 * minute, 1, nil},                                           // the read
		{21 * minute, 1 * minute, 0, 2, nil},                                  // dated 10:21; the clock is ON the read's instant
		{4 * minute, 4 * minute, 3 * minute, 3, []item{released(0, 0, 0, 1)}}, // the send
		{6 * minute, 6 * minute, 5 * minute, 4, []item{released(0, 0, 4*minute, 3)}},
		{23 * minute, 23 * minute, 22 * minute, 5, []item{released(0, 0, 6*minute, 4), released(0, 0, 21*minute, 2)}},
	} {
		streamLate, constructLate, got := w.arrive(k, ev(0, s.ts, s.seq), s.arrival)
		if streamLate || constructLate {
			t.Errorf("dated %d, arriving at %d: stream-late %v, late for the rule %v; want neither", s.ts, s.arrival, streamLate, constructLate)
		}
		if w.rc.Clock() != s.clock || !slices.Equal(got, s.want) {
			t.Errorf("dated %d, arriving at %d: clock %d, delivered %v; want %d, %v", s.ts, s.arrival, w.rc.Clock(), got, s.clock, s.want)
		}
	}
}

// A source whose clock runs ahead of real time by a fixed lead loses no event, and each is released that much later than
// an event a source on time sends at the same moment. One event every 10 s, d = 20 s: the event sent at w is dated
// w + lead, and the first arrival more than 20 s past that date releases it, at w + lead + 30 s.
func TestRuleClockASourceAlwaysAheadLosesNothingAndIsReleasedLaterByItsLead(t *testing.T) {
	t.Parallel()
	const (
		step = 10 * second
		sent = 60 // the events looked at; the source goes on until the last of them is released
	)
	for _, lead := range []int64{0, 30 * second, 10 * minute, 60 * minute} {
		w := newWorld(t, false, []clock.StreamSpec{{Name: "S", Delay: 20 * second}}, 0, 0)
		k := w.rc.NewInstance()
		var got, want []delivery
		for i := range int64(sent) {
			want = append(want, delivery{i*step + lead + 30*second, released(0, 0, i*step+lead, uint64(i))})
		}
		for wall := int64(0); wall <= want[sent-1].wall; wall += step {
			streamLate, constructLate, items := w.arrive(k, ev(0, wall+lead, uint64(wall/step)), wall)
			if streamLate || constructLate {
				t.Fatalf("lead %d: the event sent at %d is stream-late %v, late for the rule %v; want neither", lead, wall, streamLate, constructLate)
			}
			for _, it := range items {
				got = append(got, delivery{wall, it})
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("lead %d: delivered %v, want %v", lead, got, want)
		}
	}
}
