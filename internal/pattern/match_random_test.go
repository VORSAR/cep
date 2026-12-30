package pattern_test

// The program against a second reading of its rules, on generated logs. The second reading matches nothing step by
// step and holds no open match: it has the whole log, in order, and looks ahead from each event for the match that
// starts there. It shares no code with the program, not even the order of events.

import (
	"cmp"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/pattern"
)

// What a generated step asks of its event, by the event's x, which is 0, 1 or 2.
const (
	asksNothing = iota
	asksFirstX  // the x of the match's first event
	nullOnTwo   // null when x is 2, yes otherwise
	failsOnTwo  // an error when x is 2, yes otherwise
)

type randomStep struct{ stream, asks int }

// condition is the step's condition as the program gets it.
func (s randomStep) condition(slot int) condition {
	return func(row expr.Row) (event.Value, error) {
		x := row.Value(slot, attrX).I
		switch {
		case s.asks == asksFirstX:
			return yesNo(x == row.Value(0, attrX).I), nil
		case s.asks == nullOnTwo && x == 2:
			return event.Value{Kind: event.TBool, B: true, Null: true}, nil
		case s.asks == failsOnTwo && x == 2:
			return yesNo(true), errors.New("a division by zero")
		}
		return yesNo(true), nil
	}
}

// takes is the same condition as the second reading has it, with the step's stream.
func (s randomStep) takes(a, first arrival) bool {
	if s.asks == asksFirstX && a.x != first.x || s.asks >= nullOnTwo && a.x == 2 {
		return false
	}
	return a.stream == s.stream
}

// reading is one generated rule and its log, in the order of the events.
type reading struct {
	steps  []randomStep
	within int64
	once   bool
	log    []arrival
	unmade []bool // by place in the log: the output of the match that starts there cannot be made
}

func randomReading(r *rand.Rand) reading {
	rd := reading{within: 1 + r.Int64N(4), once: r.IntN(3) == 0}
	for range 1 + r.IntN(3) {
		rd.steps = append(rd.steps, randomStep{stream: r.IntN(2), asks: r.IntN(4)})
	}
	for i := range 6 + r.IntN(11) {
		rd.log = append(rd.log, arrival{r.IntN(2), string(rune('a' + i)), r.Int64N(14), r.Int64N(3)})
		rd.unmade = append(rd.unmade, r.IntN(4) == 0)
	}
	return rd
}

func (rd *reading) config() pattern.Config {
	var steps []pattern.Step
	for slot, s := range rd.steps {
		steps = append(steps, step(s.stream, s.condition(slot)))
	}
	cfg := sequence(rd.within, steps...)
	cfg.Once = rd.once
	return cfg
}

// ahead gives the places of the events that a match starting at place i takes in its time, while no other match drops
// it: none when the event at i starts no match, one for each step when the match is whole.
func (rd *reading) ahead(i int) []int {
	var took []int
	at := i
	for _, s := range rd.steps {
		for at < len(rd.log) && !s.takes(rd.log[at], rd.log[i]) {
			if at == i {
				return nil
			}
			at++
		}
		if at == len(rd.log) || rd.log[at].at-rd.log[i].at > rd.within {
			break
		}
		took = append(took, at)
		at++
	}
	return took
}

// alert is the match that took the events at the places given.
func (rd *reading) alert(took []int) alert {
	first, last := rd.log[took[0]], rd.log[took[len(took)-1]]
	a := alert{captured: first.id, start: first.at, end: last.at}
	for _, at := range took[1:] {
		a.captured += " " + rd.log[at].id
	}
	return a
}

// result is what the second reading expects of a log.
type result struct {
	alerts, failed []alert
	high           int // the most matches open at once, counted at each start
	dropped        int // open matches that an accepted one took with it
	expired        int // matches whose time was over before the event that ends their stretch of the log
}

// read takes the log in stretches, each up to the last event of a match that is accepted: of the whole matches that
// start in what is left of the log, the one whose last event comes first, and of two with one last event the older.
// One whose output cannot be made is passed over.
func (rd *reading) read() result {
	var res result
	for from := 0; from < len(rd.log); {
		var whole [][]int
		for i := from; i < len(rd.log); i++ {
			if took := rd.ahead(i); len(took) == len(rd.steps) {
				whole = append(whole, took)
			}
		}
		last := func(took []int) int { return took[len(took)-1] }
		slices.SortStableFunc(whole, func(a, b []int) int { return cmp.Compare(last(a), last(b)) })
		n := slices.IndexFunc(whole, func(took []int) bool { return !rd.unmade[took[0]] })
		lost, end := whole, len(rd.log)-1
		if n >= 0 {
			lost, end = whole[:n], last(whole[n])
			res.alerts = append(res.alerts, rd.alert(whole[n]))
		}
		over := map[int]bool{} // the starts whose match has had its turn
		for _, took := range lost {
			res.failed = append(res.failed, rd.alert(took))
			over[took[0]] = true
		}
		for i := from; i < end; i++ {
			switch {
			case len(rd.ahead(i)) == 0 || over[i]:
			case rd.log[i].at+rd.within < rd.log[end].at:
				res.expired++
			case n >= 0 && i != whole[n][0]:
				res.dropped++
			}
		}
		for i := from; i <= end; i++ {
			if n < 0 || i < end || len(rd.steps) == 1 { // the last event of an accepted match starts none
				res.high = max(res.high, rd.openAt(from, i))
			}
		}
		if n < 0 || rd.once {
			break
		}
		from = end + 1
	}
	return res
}

// openAt counts the matches open once the event at i has started one, of those that start from place from on; 0 when it
// starts none. A match is open from its start to its last event, or while its time runs.
func (rd *reading) openAt(from, i int) int {
	if len(rd.ahead(i)) == 0 {
		return 0
	}
	open := 1
	for j := from; j < i; j++ {
		took := rd.ahead(j)
		whole := len(took) == len(rd.steps)
		if len(took) > 0 && rd.log[i].at <= rd.log[j].at+rd.within && !(whole && took[len(took)-1] <= i) {
			open++
		}
	}
	return open
}

// justLate counts the matches that miss their last event by 1 ms.
func (rd *reading) justLate() int {
	patient := *rd
	patient.within++
	n := 0
	for i := range rd.log {
		if took := patient.ahead(i); len(took) == len(rd.steps) && rd.log[took[len(took)-1]].at-rd.log[i].at == patient.within {
			n++
		}
	}
	return n
}

// Both readings give the same alerts and the same outputs that could not be made, in the same order, and the same two
// counts of matches. The counts at the end say that the logs hold what the rules are about: a generator that no longer makes it would test nothing.
func TestPatternAgainstASecondReading(t *testing.T) {
	t.Parallel()
	const logs = 3000
	seen := map[string]int{}
	see := func(what string, is bool) {
		if is {
			seen[what]++
		}
	}
	for seed := range uint64(logs) {
		rd := randomReading(rand.New(rand.NewPCG(seed, 1)))
		k := newMatching(t, rd.config())
		k.send(rd.log...) // in the order they arrive, which is not that of their times
		slices.SortStableFunc(rd.log, func(a, b arrival) int { return cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(a.stream, b.stream)) })
		for i := range rd.log {
			if took := rd.ahead(i); rd.unmade[i] && len(took) == len(rd.steps) {
				k.unmade = append(k.unmade, rd.alert(took).captured)
			}
		}
		k.clockTo(math.MaxInt64)
		want := rd.read()
		k.assertMatches(uint64(want.high), uint64(want.dropped))
		if t.Failed() || !slices.Equal(k.alerts, want.alerts) || !slices.Equal(k.failed, want.failed) {
			t.Fatalf("seed %d: %+v\ngives the alerts %v and the failed outputs %v,\nwant %v and %v", seed, rd, k.alerts, k.failed,
				want.alerts, want.failed)
		}
		see("an alert", len(want.alerts) > 0)
		see("more than one alert of several steps", len(want.alerts) > 1 && len(rd.steps) > 1)
		see("a match that an accepted one drops", want.dropped > 0)
		see("a match that runs out of time", want.expired > 0)
		see("an output that cannot be made", len(want.failed) > 0)
		see("a condition that fails", k.p.Stats().FailedConditions > 0)
		see("a last event at the end of the time", slices.ContainsFunc(want.alerts, func(a alert) bool { return a.end-a.start == rd.within }))
		see("a last event 1 ms after it", rd.justLate() > 0)
	}
	for _, what := range []string{"an alert", "more than one alert of several steps", "a match that an accepted one drops", "a match that runs out of time",
		"an output that cannot be made", "a condition that fails", "a last event at the end of the time", "a last event 1 ms after it"} {
		if seen[what] < logs/20 {
			t.Errorf("%d of %d logs have %s, want one in twenty at least", seen[what], logs, what)
		}
	}
}
