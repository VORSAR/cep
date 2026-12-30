package clock_test

// The stream registry against a direct model of its formulas, checked after every random operation.

import (
	"cmp"
	"fmt"
	"slices"
	"testing"

	"github.com/vorsar/cep/internal/clock"
)

type streamModel struct {
	spec                        clock.StreamSpec
	admitted                    []admittedEvent // in arrival order, behind the deployment's start
	floor, vfloor, punct, drain int64
	ended                       bool
}

type admittedEvent struct{ ts, arrival int64 }

// reached is how far the event takes its stream's time: to its own time, and at most to its arrival.
func (e admittedEvent) reached() int64 { return min(e.ts, e.arrival) }

// newest is the event the quiet floor runs from: the first to arrive of those that took the stream's time furthest, for
// no event after it moved that time forward; before any event, the deployment's start for both of its times.
func (m *streamModel) newest() admittedEvent {
	events := m.admitted
	if len(events) > 1 {
		events = events[1:]
	}
	return slices.MaxFunc(events, func(a, b admittedEvent) int { return cmp.Compare(a.reached(), b.reached()) })
}

// admission is the largest time an admitted event took the stream to, less its bound; −∞ before any event.
func (m *streamModel) admission() int64 {
	if len(m.admitted) == 1 {
		return negInf
	}
	return m.newest().reached() - m.spec.Delay
}

// latestDate is the largest event time admitted, whatever its arrival; −∞ before any event.
func (m *streamModel) latestDate() int64 {
	latest := negInf
	for _, e := range m.admitted[1:] {
		latest = max(latest, e.ts)
	}
	return latest
}

func (m *streamModel) contrib() int64 {
	if m.ended {
		return posInf
	}
	return max(m.admission(), m.floor, m.vfloor, m.punct, m.drain)
}

// TestStreamRegistryMatchesItsReferenceModel: random events (out of order, stream-late), ticks, virtual time,
// punctuations and drains over random specs; after every operation each contribution equals the model's formulas
// (admission from the largest min(event time, arrival); quiet floor from that time at wall speed since it was first
// reached; virtual floor, punctuation, drain level from the largest event time), never falls, Moved is set exactly when
// it rose, buffers are appended to and not reset; the rule clock is the clamped min. Some events are dated ahead of
// their arrival.
func TestStreamRegistryMatchesItsReferenceModel(t *testing.T) {
	limited := 0 // ticks that raised the contribution of a quiet stream whose newest event is dated ahead of its arrival
	spared := 0  // events admitted although they are further than d behind the largest event time
	for seed := uint64(1); seed <= 2000; seed++ {
		r := &xorshift{s: seed * 0x2545F4914F6CDD1D}
		n := 1 + r.intn(3)
		start := int64(r.intn(50)) - 25
		specs := make([]clock.StreamSpec, n)
		ms := make([]*streamModel, n)
		for i := range specs {
			specs[i] = clock.StreamSpec{Name: fmt.Sprint(i), Delay: int64(r.intn(4)), IdleAfter: int64(r.intn(4)),
				Derived: r.intn(6) == 0}
			ms[i] = &streamModel{spec: specs[i], admitted: []admittedEvent{{start, start}}, floor: negInf, vfloor: negInf,
				punct: negInf, drain: negInf}
		}
		reg := clock.NewStreamRegistry(specs, start)
		inputs := []int{}
		for i := 0; i < n; i++ {
			if r.intn(3) != 0 {
				inputs = append(inputs, i)
			}
		}
		if len(inputs) == 0 {
			inputs = []int{0}
		}
		rc := clock.NewRuleClock(inputs)
		prev := make([]int64, n)
		for i := range prev {
			prev[i] = negInf
		}
		wall := start
		clockPrev := negInf
		var trace []string
		check := func(advs []clock.WMAdvance) {
			for _, a := range advs {
				if !a.Moved {
					t.Fatalf("seed %d %v: an unmoved advance in buf: %+v", seed, trace, a)
				}
				rc.ApplyAdvance(a)
			}
			moved := map[int]bool{}
			for _, a := range advs {
				moved[a.StreamID] = true
				if a.Contribution != reg.Contribution(a.StreamID) {
					t.Fatalf("seed %d %v: advance %+v vs Contribution %d", seed, trace, a, reg.Contribution(a.StreamID))
				}
			}
			for i, m := range ms {
				got, want := reg.Contribution(i), m.contrib()
				if got != want {
					t.Fatalf("seed %d %v: stream %d contribution %d, model %d", seed, trace, i, got, want)
				}
				if got < prev[i] {
					t.Fatalf("seed %d %v: stream %d contribution fell %d → %d", seed, trace, i, prev[i], got)
				}
				if (got > prev[i]) != moved[i] {
					t.Fatalf("seed %d %v: stream %d rose %v but Moved %v", seed, trace, i, got > prev[i], moved[i])
				}
				prev[i] = got
			}
			want := posInf
			for _, sid := range inputs {
				want = min(want, ms[sid].contrib())
			}
			if rc.Clock() != max(clockPrev, want) {
				t.Fatalf("seed %d %v: rule clock %d, want max(previous %d, min over inputs %d)", seed, trace,
					rc.Clock(), clockPrev, want)
			}
			clockPrev = rc.Clock()
		}
		ops := 5 + r.intn(25)
		for k := 0; k < ops; k++ {
			wall += int64(r.intn(4))
			switch op := r.intn(11); {
			case op < 5:
				sid := r.intn(n)
				m := ms[sid]
				if m.spec.Derived {
					continue
				}
				ts := wall + int64(r.intn(9)) - 6
				trace = append(trace, fmt.Sprintf("ev(s%d,t%d,a%d)", sid, ts, wall))
				late, adv := reg.ObserveEvent(sid, ts, wall)
				wantLate := ts < m.admission()
				if !wantLate {
					if len(m.admitted) > 1 && ts < m.latestDate()-m.spec.Delay {
						spared++
					}
					m.admitted = append(m.admitted, admittedEvent{ts, wall})
				}
				if late != wantLate {
					t.Fatalf("seed %d %v: streamLate %v, want %v", seed, trace, late, wantLate)
				}
				var advs []clock.WMAdvance
				if adv.Moved {
					advs = append(advs, adv)
				}
				check(advs)
			case op < 8:
				trace = append(trace, fmt.Sprintf("tick(%d)", wall))
				for sid, m := range ms {
					last := m.newest()
					if !m.spec.Derived && m.spec.IdleAfter > 0 && wall-last.arrival >= m.spec.IdleAfter {
						// a source behind real time keeps its lag; one ahead of it has no lag, and no lead either
						lag := last.arrival - last.reached()
						m.floor = max(m.floor, wall-lag-m.spec.Delay)
						if last.ts > last.arrival && m.floor > prev[sid] {
							limited++
						}
					}
				}
				sentinel := clock.WMAdvance{StreamID: 99, Contribution: 1, Moved: true}
				buf := reg.ObserveTick(wall, []clock.WMAdvance{sentinel})
				if len(buf) == 0 || buf[0] != sentinel {
					t.Fatalf("seed %d: ObserveTick dropped the caller's buffer prefix", seed)
				}
				check(buf[1:])
			case op < 9:
				v := wall - int64(r.intn(10))
				trace = append(trace, fmt.Sprintf("virt(%d)", v))
				for _, m := range ms {
					if !m.spec.Derived {
						m.vfloor = max(m.vfloor, v-m.spec.Delay)
					}
				}
				check(reg.ObserveVirtual(v, nil))
			case op < 10:
				sid := r.intn(n)
				w := wall - int64(r.intn(10))
				trace = append(trace, fmt.Sprintf("punct(s%d,%d)", sid, w))
				ms[sid].punct = max(ms[sid].punct, w)
				adv := reg.ObservePunctuation(sid, w)
				var advs []clock.WMAdvance
				if adv.Moved {
					advs = append(advs, adv)
				}
				check(advs)
			default:
				trace = append(trace, "drain")
				latest := negInf
				for _, m := range ms {
					latest = max(latest, m.latestDate())
				}
				if latest != negInf {
					for _, m := range ms {
						m.drain = max(m.drain, latest+1)
					}
				}
				check(reg.Drain(nil))
			}
		}
		trace = append(trace, "eoi")
		for _, m := range ms {
			m.ended = true
		}
		check(reg.EndOfInput(nil))
		if rc.Clock() != posInf {
			t.Fatalf("seed %d: rule clock %d after EndOfInput", seed, rc.Clock())
		}
		// more input after the end moves nothing
		if _, adv := reg.ObserveEvent(0, wall+1000, wall+1000); adv.Moved {
			t.Fatalf("seed %d: an event after EndOfInput moved a contribution", seed)
		}
	}
	if limited == 0 {
		t.Fatal("no tick raised a quiet stream whose newest record is dated ahead of its arrival")
	}
	if spared == 0 {
		t.Fatal("no event was admitted further than d behind the largest event time")
	}
}
