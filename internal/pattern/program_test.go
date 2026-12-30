package pattern_test

// What Check refuses and in which order, that New refuses the same, and what a program made by New does with the events
// and timers of its keys. Every message, alert, timer and count is written by hand, from the rules of the language.

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"weak"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/pattern"
)

// condition is a compiled yes/no expression, written as a function.
type condition func(expr.Row) (event.Value, error)

func (condition) Type() event.Type { return event.TBool }

func (c condition) Eval(row expr.Row) (event.Value, error) { return c(row) }

func yesNo(b bool) event.Value { return event.Value{Kind: event.TBool, B: b} }

func always(expr.Row) (event.Value, error) { return yesNo(true), nil }

// notYesNo is a compiled expression of another type than bool, which no program may be given as a condition.
type notYesNo event.Type

func (n notYesNo) Type() event.Type { return event.Type(n) }

func (notYesNo) Eval(expr.Row) (event.Value, error) {
	return event.Value{}, errors.New("not a yes/no condition")
}

const (
	readStream     = 0
	sendStream     = 1
	approvalStream = 2

	minute int64 = 60_000 // ms
)

// readThenSend is `every read = Reads -> send = Sends[true] and not Approvals[true] for 3 min within 5 min`, as plan
// would hand it over: the slots are in the order the pattern is written, which is steps first here.
func readThenSend() pattern.Config {
	return pattern.Config{
		Steps: []pattern.Step{
			{Stream: readStream, Slot: 0},
			{Stream: sendStream, Slot: 1, Filter: condition(always)},
		},
		Absences: []pattern.Absence{
			{Stream: approvalStream, Slot: 2, Filter: condition(always), For: 3 * minute},
		},
		Within: 5 * minute,
		Slots:  3,
	}
}

// addAbsence gives cfg one more absence, and one more slot for it.
func addAbsence(cfg *pattern.Config, slot int, forMs int64, filter expr.Expr) {
	cfg.Absences = append(cfg.Absences, pattern.Absence{Stream: approvalStream, Slot: slot, Filter: filter, For: forMs})
	cfg.Slots++
}

// refusal is one fault planted in readThenSend, and the whole text of the error it must give.
type refusal struct {
	name  string
	plant func(cfg *pattern.Config)
	want  string
}

func refusals() []refusal {
	return []refusal{
		{"no step", func(cfg *pattern.Config) { cfg.Steps = nil },
			"pattern: no Steps: a match needs at least one"},
		{"a slot too few", func(cfg *pattern.Config) { cfg.Slots = 2 },
			"pattern: Slots is 2, want 3: one for each step and each absence"},
		{"a slot too many", func(cfg *pattern.Config) { cfg.Slots = 4 },
			"pattern: Slots is 4, want 3: one for each step and each absence"},
		{"a step with a slot below the range", func(cfg *pattern.Config) { cfg.Steps[0].Slot = -1 },
			"pattern: Steps[0] has slot -1, want 0 to 2"},
		{"an absence with a slot past the range", func(cfg *pattern.Config) { cfg.Absences[0].Slot = 3 },
			"pattern: Absences[0] has slot 3, want 0 to 2"},
		{"a slot of two steps", func(cfg *pattern.Config) { cfg.Steps[1].Slot = 0 },
			"pattern: Steps[1] has slot 0, which Steps[0] has too"},
		{"a slot of a step and an absence", func(cfg *pattern.Config) { cfg.Absences[0].Slot = 1 },
			"pattern: Absences[0] has slot 1, which Steps[1] has too"},
		{"no time for the match", func(cfg *pattern.Config) { cfg.Within = 0 },
			"pattern: Within is 0 ms, want more than 0"},
		{"a negative time for the match", func(cfg *pattern.Config) { cfg.Within = -1 },
			"pattern: Within is -1 ms, want more than 0"},
		{"no time for an absence", func(cfg *pattern.Config) { cfg.Absences[0].For = 0 },
			"pattern: Absences[0].For is 0 ms, want more than 0"},
		{"a negative time for an absence", func(cfg *pattern.Config) { cfg.Absences[0].For = -1 },
			"pattern: Absences[0].For is -1 ms, want more than 0"},
		{"a step with a string condition", func(cfg *pattern.Config) { cfg.Steps[1].Filter = notYesNo(event.TString) },
			"pattern: Steps[1].Filter has type string, want bool"},
		{"a first step with a string condition", func(cfg *pattern.Config) { cfg.Steps[0].Filter = notYesNo(event.TString) },
			"pattern: Steps[0].Filter has type string, want bool"},
		{"a second absence with the slot of the first", func(cfg *pattern.Config) { addAbsence(cfg, 2, minute, nil) },
			"pattern: Absences[1] has slot 2, which Absences[0] has too"},
		{"no time for the second absence", func(cfg *pattern.Config) { addAbsence(cfg, 3, 0, nil) },
			"pattern: Absences[1].For is 0 ms, want more than 0"},
		{"a second absence with an int condition",
			func(cfg *pattern.Config) { addAbsence(cfg, 3, minute, notYesNo(event.TInt)) },
			"pattern: Absences[1].Filter has type int, want bool"},
		{"an absence with an int condition", func(cfg *pattern.Config) { cfg.Absences[0].Filter = notYesNo(event.TInt) },
			"pattern: Absences[0].Filter has type int, want bool"},
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()
	for _, c := range refusals() {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			cfg := readThenSend()
			c.plant(&cfg)
			assertRefused(t, cfg, c.want)
		})
	}
	t.Run("a good configuration", func(t *testing.T) {
		t.Parallel()
		if err := pattern.Check(readThenSend()); err != nil {
			t.Fatalf("Check refused it: %v", err)
		}
	})
	t.Run("two absences, one written between the steps and longer than the match", func(t *testing.T) {
		t.Parallel()
		cfg := readThenSend()
		cfg.Steps[1].Slot, cfg.Absences[0].Slot, cfg.Absences[0].For = 2, 1, 8*minute
		addAbsence(&cfg, 3, minute, nil)
		if err := pattern.Check(cfg); err != nil {
			t.Fatalf("Check refused it: %v", err)
		}
	})
	t.Run("one step and nothing else", func(t *testing.T) {
		t.Parallel()
		cfg := pattern.Config{Steps: []pattern.Step{{Stream: readStream}}, Within: 1, Once: true, Slots: 1}
		if err := pattern.Check(cfg); err != nil {
			t.Fatalf("Check refused it: %v", err)
		}
	})
	t.Run("of several faults the first in the fixed order", severalFaults)
}

// severalFaults plants one fault of each kind and repairs them one after the other: Check names the next one each
// time. Steps[1] repeats a slot and comes before the absence, whose slot is out of range, so a check that looked at
// one element at a time would name the repeated slot first.
func severalFaults(t *testing.T) {
	t.Parallel()
	cfg := pattern.Config{
		Absences: []pattern.Absence{{Stream: approvalStream, Slot: 5, Filter: notYesNo(event.TInt)}},
		Slots:    9,
	}
	assertRefused(t, cfg, "pattern: no Steps: a match needs at least one")
	cfg.Steps = []pattern.Step{{Stream: readStream, Slot: 1}, {Stream: sendStream, Slot: 1}}
	assertRefused(t, cfg, "pattern: Slots is 9, want 3: one for each step and each absence")
	cfg.Slots = 3
	assertRefused(t, cfg, "pattern: Absences[0] has slot 5, want 0 to 2")
	cfg.Absences[0].Slot = 2
	assertRefused(t, cfg, "pattern: Steps[1] has slot 1, which Steps[0] has too")
	cfg.Steps[0].Slot = 0
	assertRefused(t, cfg, "pattern: Within is 0 ms, want more than 0")
	cfg.Within = minute
	assertRefused(t, cfg, "pattern: Absences[0].For is 0 ms, want more than 0")
	cfg.Absences[0].For = minute
	assertRefused(t, cfg, "pattern: Absences[0].Filter has type int, want bool")
	cfg.Absences[0].Filter = nil
	if err := pattern.Check(cfg); err != nil {
		t.Fatalf("Check refused the repaired configuration: %v", err)
	}
}

func assertRefused(t *testing.T, cfg pattern.Config, want string) {
	t.Helper()
	err := pattern.Check(cfg)
	if err == nil {
		t.Fatalf("Check accepted it, want %q", want)
	}
	if err.Error() != want {
		t.Fatalf("Check: %q, want %q", err, want)
	}
}

func TestNewPanicsOnWhatCheckRefuses(t *testing.T) {
	t.Parallel()
	for _, c := range refusals() {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			cfg := readThenSend()
			c.plant(&cfg)
			assertPanics(t, "New", c.want, func() { pattern.New(cfg) })
		})
	}
	pattern.New(sequence(5*minute, step(readStream, nil), step(sendStream, always))) // a good configuration does not panic
}

// Check accepts an absence. The program does not wait for one, so it would alert where the absence should have stopped
// the match: New refuses to make it.
func TestNewPanicsOnAnAbsence(t *testing.T) {
	t.Parallel()
	cfg := readThenSend()
	if err := pattern.Check(cfg); err != nil {
		t.Fatalf("Check refused it: %v", err)
	}
	assertPanics(t, "New", "a config with an absence, which the program cannot wait for", func() { pattern.New(cfg) })
}

// assertPanics fails unless call panics with a string that holds text.
func assertPanics(t *testing.T, name, text string, call func()) {
	t.Helper()
	defer func() {
		t.Helper()
		v := recover()
		if v == nil {
			t.Fatalf("%s returned, want a panic that says %q", name, text)
		}
		if s, ok := v.(string); !ok || !strings.Contains(s, text) {
			t.Fatalf("%s panicked with %v, want a text that says %q", name, v, text)
		}
	}()
	call()
}

// ---- a program at work ----

// step is a step of sequence; filter nil takes every event of the stream.
func step(stream int, filter condition) pattern.Step {
	if filter == nil {
		return pattern.Step{Stream: stream}
	}
	return pattern.Step{Stream: stream, Filter: filter}
}

// sequence is `every` with the steps in the order given, each with the slot of its place.
func sequence(within int64, steps ...pattern.Step) pattern.Config {
	for i := range steps {
		steps[i].Slot = i
	}
	return pattern.Config{Steps: steps, Within: within, Slots: len(steps)}
}

// The attributes of every event here, by index.
const (
	attrX  = 0 // a number the conditions read
	attrID = 1 // the event's name in an expected alert
)

// arrival is one event of the key. Its sequence number is its place in the list it is sent in.
type arrival struct {
	stream int
	id     string
	at     int64 // ms
	x      int64
}

// alert is a match as Out was given it: the names of its captures, by slot, and its two times.
type alert struct {
	captured   string
	start, end int64
}

// matching drives one key of one program with a real rule clock, as partition does: the walk of the clock releases the
// events in their order and hands over the discards that are due.
type matching struct {
	t        *testing.T
	cfg      pattern.Config
	p        *pattern.Program
	s        pattern.State
	rc       *clock.RuleClock
	ck       *clock.Instance
	seq      uint64
	tables   expr.Row
	unmade   []string // the captures of the matches whose output cannot be made
	alerts   []alert
	failed   []alert    // the matches whose output could not be made
	discards [][]uint64 // the groups of discards, as the clock gave them
}

func newMatching(t *testing.T, cfg pattern.Config) *matching {
	t.Helper()
	p := pattern.New(cfg)
	rc := clock.NewRuleClock([]int{readStream, sendStream, approvalStream})
	return &matching{t: t, cfg: cfg, p: p, s: p.NewState(), rc: rc, ck: rc.NewInstance()}
}

// send puts the events in the clock's buffer, where they wait until the clock is past them.
func (k *matching) send(log ...arrival) {
	k.t.Helper()
	for _, a := range log {
		k.seq++
		if late := k.ck.Buffer(k.event(a)); late {
			k.t.Fatalf("%s at %d came after the clock had passed it: a fault of this test", a.id, a.at)
		}
	}
}

func (k *matching) event(a arrival) event.Event {
	return event.Event{
		StreamID: a.stream, Ts: a.at, Seq: k.seq, Tables: "the tables at " + a.id,
		Values: []event.Value{{Kind: event.TInt, I: a.x}, {Kind: event.TString, Str: a.id}},
	}
}

// clockTo moves every stream, and with them the rule's clock, to ms and walks: what lies before ms happens. The state
// is checked after every call of the program.
func (k *matching) clockTo(ms int64) {
	k.t.Helper()
	for _, stream := range []int{readStream, sendStream, approvalStream} {
		k.rc.ApplyAdvance(clock.WMAdvance{StreamID: stream, Contribution: ms, Moved: true})
	}
	k.rc.Advance(clock.Callbacks{
		OnEvent: func(_ *clock.Instance, e event.Event) {
			k.p.OnEvent(&k.s, k.ck, e, k.tables, k.out)
			k.checkState()
		},
		OnTimers: func(_ *clock.Instance, fires []clock.Timer) { k.p.OnTimers(&k.s, k.ck, fires, k.out) },
		OnDiscard: func(_ *clock.Instance, refs []uint64) {
			k.discards = append(k.discards, slices.Clone(refs))
			k.p.OnDiscard(&k.s, k.ck, refs)
			k.checkState()
		},
	})
}

// out notes a match and, unless its captures are listed in unmade, makes its output.
func (k *matching) out(m pattern.Match) bool {
	a := alert{captured: names(m.Captures), start: m.Start, end: m.End}
	if slices.Contains(k.unmade, a.captured) {
		k.failed = append(k.failed, a)
		return false
	}
	k.alerts = append(k.alerts, a)
	return true
}

// names are the names of the events, by slot; an empty slot is "-".
func names(captures []event.Event) string {
	ids := make([]string, len(captures))
	for i, e := range captures {
		ids[i] = "-"
		if e.Values != nil {
			ids[i] = e.Values[attrID].Str
		}
	}
	return strings.Join(ids, " ")
}

func (k *matching) assertAlerts(want ...alert) {
	k.t.Helper()
	if !slices.Equal(k.alerts, want) {
		k.t.Errorf("the alerts are %v, want %v", k.alerts, want)
	}
}

// assertPending compares the timers the clock holds for the key with want: an open match has one, its discard.
func (k *matching) assertPending(want ...clock.Timer) {
	k.t.Helper()
	if got := k.ck.Timers(nil); !slices.Equal(got, want) {
		k.t.Errorf("the key's clock holds the timers %v, want %v", got, want)
	}
}

// assertFailures compares the evaluations that failed, and the events on which one did, with the numbers given.
func (k *matching) assertFailures(conditions, events uint64) {
	k.t.Helper()
	if got := k.p.Stats(); got.FailedConditions != conditions || got.Errored != events {
		k.t.Errorf("%d conditions failed on %d events, want %d on %d", got.FailedConditions, got.Errored, conditions, events)
	}
}

// discard is the timer of an open match: due when its time is over, with its start number.
func discard(due int64, spawn uint64) clock.Timer {
	return clock.Timer{Due: due, Kind: clock.Discard, Ref: spawn}
}

// sameX is true when the x of the event in slot is that of the event in slot of.
func sameX(slot, of int) condition {
	return func(row expr.Row) (event.Value, error) {
		return yesNo(row.Value(slot, attrX).I == row.Value(of, attrX).I), nil
	}
}

// matchCase is one rule and one log. pending are the key's timers once the last event is handled, and the clock 1 ms
// past it; at the end of time nothing more may come out and no timer may be left.
type matchCase struct {
	name    string
	cfg     pattern.Config
	log     []arrival
	unmade  []string
	want    []alert
	pending []clock.Timer
}

func runMatchCases(t *testing.T, cases []matchCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			k := newMatching(t, c.cfg)
			k.unmade = c.unmade
			k.send(c.log...)
			last := c.log[0].at
			for _, a := range c.log {
				last = max(last, a.at)
			}
			k.clockTo(last + 1)
			k.assertAlerts(c.want...)
			k.assertPending(c.pending...)
			k.clockTo(math.MaxInt64)
			k.assertAlerts(c.want...)
			k.assertPending()
			if len(k.failed) != len(c.unmade) {
				t.Errorf("the outputs that could not be made are %v, want %v", k.failed, c.unmade)
			}
		})
	}
}

// readSend is `every read -> send within 5 min`, the send on the condition given.
func readSend(filter condition) pattern.Config {
	return sequence(5*minute, step(readStream, nil), step(sendStream, filter))
}

func TestPatternTakesTheNextEventThatFits(t *testing.T) {
	t.Parallel()
	threeSteps := func() pattern.Config {
		return sequence(5*minute, step(readStream, nil), step(sendStream, nil), step(approvalStream, nil))
	}
	runMatchCases(t, []matchCase{
		{name: "two steps", cfg: readSend(nil),
			log:  []arrival{{readStream, "r1", 0, 0}, {sendStream, "s1", 3 * minute, 0}},
			want: []alert{{"r1 s1", 0, 3 * minute}}},
		{name: "the second step's event comes first", cfg: readSend(nil),
			log:     []arrival{{sendStream, "s1", 0, 0}, {readStream, "r1", minute, 0}},
			pending: []clock.Timer{discard(6*minute, 1)}},
		{name: "an event of another stream in between", cfg: readSend(nil),
			log:  []arrival{{readStream, "r1", 0, 0}, {approvalStream, "p1", minute, 0}, {sendStream, "s1", 2 * minute, 0}},
			want: []alert{{"r1 s1", 0, 2 * minute}}},
		{name: "an event that does not meet the condition in between", cfg: readSend(sameX(1, 0)),
			log:  []arrival{{readStream, "r1", 0, 7}, {sendStream, "s1", minute, 8}, {sendStream, "s2", 2 * minute, 7}},
			want: []alert{{"r1 s2", 0, 2 * minute}}},
		{name: "three steps", cfg: threeSteps(),
			log:  []arrival{{readStream, "r1", 0, 0}, {sendStream, "s1", minute, 0}, {approvalStream, "p1", 2 * minute, 0}},
			want: []alert{{"r1 s1 p1", 0, 2 * minute}}},
		{name: "three steps, the third one's event also before the second", cfg: threeSteps(),
			log: []arrival{{readStream, "r1", 0, 0}, {approvalStream, "p1", minute, 0}, {sendStream, "s1", 2 * minute, 0},
				{approvalStream, "p2", 3 * minute, 0}},
			want: []alert{{"r1 s1 p2", 0, 3 * minute}}},
		{name: "three steps, two taken", cfg: threeSteps(),
			log:     []arrival{{readStream, "r1", minute, 0}, {sendStream, "s1", 2 * minute, 0}},
			pending: []clock.Timer{discard(6*minute, 1)}},
		{name: "one event for one step, though two steps would take it",
			cfg:     sequence(5*minute, step(readStream, nil), step(sendStream, nil), step(sendStream, nil)),
			log:     []arrival{{readStream, "r1", 0, 0}, {sendStream, "s1", minute, 0}},
			pending: []clock.Timer{discard(5*minute, 1)}},
		{name: "two events for two steps on one stream",
			cfg:  sequence(5*minute, step(readStream, nil), step(sendStream, nil), step(sendStream, nil)),
			log:  []arrival{{readStream, "r1", 0, 0}, {sendStream, "s1", minute, 0}, {sendStream, "s2", 2 * minute, 0}},
			want: []alert{{"r1 s1 s2", 0, 2 * minute}}},
		{name: "times before 1970", cfg: readSend(nil),
			log:  []arrival{{readStream, "r1", -9 * minute, 0}, {sendStream, "s1", -7 * minute, 0}},
			want: []alert{{"r1 s1", -9 * minute, -7 * minute}}},
	})
}

// Events of one instant are in the order of their streams, and of their arrival within a stream.
func TestPatternOrdersOneInstant(t *testing.T) {
	t.Parallel()
	sendThenRead := sequence(5*minute, step(sendStream, nil), step(readStream, nil))
	runMatchCases(t, []matchCase{
		{name: "the first step's stream is the first, though its event arrives last", cfg: readSend(nil),
			log:  []arrival{{sendStream, "s1", minute, 0}, {readStream, "r1", minute, 0}},
			want: []alert{{"r1 s1", minute, minute}}},
		{name: "the first step's stream is the second", cfg: sendThenRead,
			log:     []arrival{{sendStream, "s1", minute, 0}, {readStream, "r1", minute, 0}},
			pending: []clock.Timer{discard(6*minute, 1)}},
		{name: "one stream, in the order of arrival",
			cfg:  sequence(5*minute, step(readStream, isX(0, 1)), step(readStream, isX(1, 2))),
			log:  []arrival{{readStream, "r1", minute, 1}, {readStream, "r2", minute, 2}},
			want: []alert{{"r1 r2", minute, minute}}},
		{name: "one stream, in the other order of arrival",
			cfg:     sequence(5*minute, step(readStream, isX(0, 1)), step(readStream, isX(1, 2))),
			log:     []arrival{{readStream, "r2", minute, 2}, {readStream, "r1", minute, 1}},
			pending: []clock.Timer{discard(6*minute, 1)}},
	})
}

// isX is true when the x of the event in slot is x.
func isX(slot int, x int64) condition {
	return func(row expr.Row) (event.Value, error) { return yesNo(row.Value(slot, attrX).I == x), nil }
}

// The time of a match runs from its first event, whichever step it waits for, and its end belongs to it.
func TestPatternWithin(t *testing.T) {
	t.Parallel()
	threeSteps := func() pattern.Config {
		return sequence(5*minute, step(readStream, nil), step(sendStream, nil), step(approvalStream, nil))
	}
	runMatchCases(t, []matchCase{
		{name: "the last event at the end", cfg: readSend(nil),
			log:  []arrival{{readStream, "r1", minute, 0}, {sendStream, "s1", 6 * minute, 0}},
			want: []alert{{"r1 s1", minute, 6 * minute}}},
		{name: "the last event 1 ms after the end", cfg: readSend(nil),
			log: []arrival{{readStream, "r1", minute, 0}, {sendStream, "s1", 6*minute + 1, 0}}},
		{name: "a step in between does not start the time again", cfg: threeSteps(),
			log: []arrival{{readStream, "r1", 0, 0}, {sendStream, "s1", 4 * minute, 0},
				{approvalStream, "p1", 5*minute + 1, 0}}},
		{name: "a step in between, and the last event at the end", cfg: threeSteps(),
			log: []arrival{{readStream, "r1", 0, 0}, {sendStream, "s1", 4 * minute, 0},
				{approvalStream, "p1", 5 * minute, 0}},
			want: []alert{{"r1 s1 p1", 0, 5 * minute}}},
		{name: "nothing after the start", cfg: readSend(nil),
			log:     []arrival{{readStream, "r1", minute, 0}},
			pending: []clock.Timer{discard(6*minute, 1)}},
		{name: "a match that is over does not hold up a later one", cfg: readSend(nil),
			log:  []arrival{{readStream, "r1", 0, 0}, {readStream, "r2", 4 * minute, 0}, {sendStream, "s1", 6 * minute, 0}},
			want: []alert{{"r2 s1", 4 * minute, 6 * minute}}},
		{name: "the end past the largest time stops there", cfg: readSend(nil),
			log:  []arrival{{readStream, "r1", math.MaxInt64 - 2, 0}, {sendStream, "s1", math.MaxInt64 - 1, 0}},
			want: []alert{{"r1 s1", math.MaxInt64 - 2, math.MaxInt64 - 1}}},
	})
}

// A step's slot is where its event is captured and read, whatever the place of the step.
func TestPatternCapturesBySlot(t *testing.T) {
	t.Parallel()
	cfg := pattern.Config{
		Steps: []pattern.Step{
			{Stream: readStream, Slot: 1, Filter: isX(1, 7)},
			{Stream: sendStream, Slot: 0, Filter: sameX(0, 1)},
		},
		Within: 5 * minute, Slots: 2,
	}
	k := newMatching(t, cfg)
	k.send(arrival{readStream, "r1", 0, 7}, arrival{sendStream, "s1", minute, 7})
	k.clockTo(math.MaxInt64)
	k.assertAlerts(alert{"s1 r1", 0, minute})
}

// The four things a condition can give, by the x of the event it is asked about. The last two hold B, as a value can:
// a null is no yes and a failure is no yes, whatever B says.
const (
	givesYes = iota
	givesNo
	givesNull
	givesFailure
)

func byX(slot int) condition {
	return func(row expr.Row) (event.Value, error) {
		switch row.Value(slot, attrX).I {
		case givesYes:
			return yesNo(true), nil
		case givesNo:
			return yesNo(false), nil
		case givesNull:
			return event.Value{Kind: event.TBool, B: true, Null: true}, nil
		}
		return yesNo(true), errors.New("a division by zero")
	}
}

// Only a yes takes an event. After anything else the match waits on and takes the next event that fits, and a failure is
// counted: once for the evaluation and once for its event.
func TestPatternConditionResults(t *testing.T) {
	t.Parallel()
	for place, stream := range []int{readStream, sendStream, approvalStream} {
		for result, name := range []string{"yes", "no", "null", "failure"} {
			t.Run(fmt.Sprintf("%s from step %d", name, place), func(t *testing.T) {
				t.Parallel()
				k := newMatching(t, sequence(5*minute,
					step(readStream, byX(0)), step(sendStream, byX(1)), step(approvalStream, byX(2))))
				var log []arrival
				captured := []string{"r1", "s1", "p1"}
				for i, id := range captured {
					a := arrival{stream: []int{readStream, sendStream, approvalStream}[i], id: id, at: int64(i) * minute}
					if a.stream == stream {
						a.x = int64(result)
					}
					log = append(log, a)
					if a.stream == stream && result != givesYes {
						captured[i] = id + " again"
						log = append(log, arrival{stream: stream, id: captured[i], at: a.at + 1})
					}
				}
				k.send(log...)
				k.clockTo(math.MaxInt64)

				start := int64(0)
				if stream == readStream && result != givesYes {
					start = 1
				}
				end := 2 * minute
				if stream == approvalStream && result != givesYes {
					end++
				}
				k.assertAlerts(alert{strings.Join(captured, " "), start, end})
				if result == givesFailure {
					k.assertFailures(1, 1)
				} else {
					k.assertFailures(0, 0)
				}
			})
		}
	}
}

// tablesOfTheCall stands for the row that plan hands to OnEvent; conditions read the tables through it.
type tablesOfTheCall struct{ expr.Row }

// tablesOf is the row that row's own Table comes from, nil for none. A test here may not name the type that Table
// returns, so it looks at the embedded row itself.
func tablesOf(row expr.Row) expr.Row {
	tables, _ := reflect.ValueOf(row).Elem().FieldByName("Row").Interface().(expr.Row)
	return tables
}

// A condition reads the event it is asked about through its step's slot, earlier events through theirs, all of them
// whole, and the tables of the call.
func TestPatternConditionReads(t *testing.T) {
	t.Parallel()
	tables := &tablesOfTheCall{}
	asked := 0
	second := func(row expr.Row) (event.Value, error) {
		asked++
		read, send := row.Event(0), row.Event(1)
		if names([]event.Event{read, send}) != "r1 s1" || row.Value(0, attrID).Str != "r1" || row.Value(1, attrID).Str != "s1" {
			t.Errorf("the condition reads %v and %v, want r1 and s1", read, send)
		}
		if read.Ts != 0 || send.Ts != minute || send.StreamID != sendStream || send.Seq != 2 {
			t.Errorf("the condition reads the events %+v and %+v, want them whole", read, send)
		}
		if row.Invisibles(0) || !row.Invisibles(1) {
			t.Errorf("the flags are %t and %t, want them of the read and of the send", row.Invisibles(0), row.Invisibles(1))
		}
		if read.Tables != nil {
			t.Errorf("the captured read holds the tables %v, want none", read.Tables)
		}
		if tablesOf(row) != tables {
			t.Errorf("the condition's tables are %v, want those of the call", tablesOf(row))
		}
		return yesNo(true), nil
	}
	k := newMatching(t, readSend(second))
	k.seq = 1
	k.p.OnEvent(&k.s, k.ck, k.event(arrival{readStream, "r1", 0, 0}), tables, k.out)
	k.seq = 2
	send := k.event(arrival{sendStream, "s1", minute, 0})
	send.Invisibles = true
	k.p.OnEvent(&k.s, k.ck, send, tables, func(m pattern.Match) bool {
		for _, e := range m.Captures {
			if e.Tables != nil {
				t.Errorf("the capture %s holds the tables %v, want none", names([]event.Event{e}), e.Tables)
			}
		}
		return k.out(m)
	})
	k.assertAlerts(alert{"r1 s1", 0, minute})
	if asked != 1 {
		t.Errorf("the condition was asked %d times, want once", asked)
	}
}

// The first step's condition has no captures to read: one that asks for another slot finds nothing, never an event of
// the match looked at before.
func TestPatternStartReadsNoCaptures(t *testing.T) {
	t.Parallel()
	ask := false
	first := func(row expr.Row) (event.Value, error) {
		if ask {
			t.Errorf("the start reads %s in the second step's slot", names([]event.Event{row.Event(1)}))
		}
		return yesNo(true), nil
	}
	k := newMatching(t, sequence(5*minute, step(readStream, first), step(readStream, isX(1, 1)), step(sendStream, nil)))
	k.send(arrival{readStream, "r1", 0, 0})
	k.clockTo(minute)
	ask = true
	k.send(arrival{readStream, "r2", minute, 0})
	assertPanicsAtAll(t, "the start's condition", func() { k.clockTo(2 * minute) })
}

// assertPanicsAtAll fails unless call panics, with whatever value.
func assertPanicsAtAll(t *testing.T, name string, call func()) {
	t.Helper()
	defer func() {
		t.Helper()
		if recover() == nil {
			t.Fatalf("%s returned, want a panic", name)
		}
	}()
	call()
}

func plantedPanic() {
	panic("planted") //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the program holds nothing after it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S4.1a
}

// Between two calls the program holds nothing of an event, of a match or of the tables: a condition that kept the row it
// was given finds it empty, also when the call ended in a panic. The ready matches are gone too, so none of them comes
// out with another key's event.
func TestPatternKeepsNothingBetweenCalls(t *testing.T) {
	t.Parallel()
	fault := func(pattern.Match) bool { plantedPanic(); return true }
	for _, c := range []struct {
		name            string
		inCondition     bool
		out             pattern.Out
		panics, matches bool
	}{
		{name: "no match", out: nil},
		{name: "a match", out: func(pattern.Match) bool { return true }, matches: true},
		{name: "an output that cannot be made", out: func(pattern.Match) bool { return false }, matches: true},
		{name: "a panic in the output", out: fault, panics: true, matches: true},
		{name: "a panic in the condition", inCondition: true, panics: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var kept expr.Row
			k := newMatching(t, readSend(func(row expr.Row) (event.Value, error) {
				kept = row
				if c.inCondition {
					plantedPanic()
				}
				return yesNo(c.matches), nil
			}))
			k.p.OnEvent(&k.s, k.ck, k.event(arrival{readStream, "r1", 0, 0}), &tablesOfTheCall{}, nil)
			last := func() {
				k.p.OnEvent(&k.s, k.ck, k.event(arrival{sendStream, "s1", minute, 0}), &tablesOfTheCall{}, c.out)
			}
			if c.panics {
				assertPanics(t, "OnEvent", "planted", last)
			} else {
				last()
			}

			if kept == nil {
				t.Fatal("the condition was never asked")
			}
			if got := kept.Event(0); !reflect.DeepEqual(got, event.Event{}) {
				t.Errorf("the row still holds the event %+v", got)
			}
			assertPanicsAtAll(t, "reading a capture after the call", func() { kept.Event(1) })
			if got := tablesOf(kept); got != nil {
				t.Errorf("the row still holds the tables %v", got)
			}
			other := k.p.NewState()
			k.p.OnEvent(&other, k.rc.NewInstance(), k.event(arrival{readStream, "r2", minute, 0}), nil, k.out)
			k.assertAlerts()
		})
	}
}

// The program completes no match by a timer, so one that is not a discard is a fault.
func TestPatternOnTimersPanics(t *testing.T) {
	t.Parallel()
	k := newMatching(t, readSend(nil))
	k.ck.Schedule(minute, clock.Completion, 1)
	assertPanics(t, "OnTimers", "a timer that is no discard, and the program schedules none", func() { k.clockTo(2 * minute) })
}

// once makes cfg alert one time per key.
func once(cfg pattern.Config) pattern.Config {
	cfg.Once = true
	return cfg
}

// readRead is `every read -> read within 5 min`: one event can end a match and could start another.
func readRead() pattern.Config {
	return sequence(5*minute, step(readStream, nil), step(readStream, nil))
}

// The first match accepted wins, the oldest first on one event. It drops every match that started at or before its last
// event, and that event starts none.
func TestPatternSkipsPastTheLastEvent(t *testing.T) {
	t.Parallel()
	runMatchCases(t, []matchCase{
		{name: "two starts and one last event", cfg: readSend(nil),
			log:  []arrival{{readStream, "r1", 0, 0}, {readStream, "r2", minute, 0}, {sendStream, "s1", 2 * minute, 0}},
			want: []alert{{"r1 s1", 0, 2 * minute}}},
		{name: "two starts at the instant of the last event", cfg: readSend(nil),
			log:  []arrival{{readStream, "r1", minute, 0}, {readStream, "r2", minute, 0}, {sendStream, "s1", minute, 0}},
			want: []alert{{"r1 s1", minute, minute}}},
		{name: "the later start is complete first", cfg: readSend(sameX(1, 0)),
			log: []arrival{{readStream, "r1", 0, 1}, {readStream, "r2", minute, 2}, {sendStream, "s1", 2 * minute, 2},
				{sendStream, "s2", 3 * minute, 1}},
			want: []alert{{"r2 s1", minute, 2 * minute}}},
		{name: "the older start is complete first, and the other one has not its event yet", cfg: readSend(sameX(1, 0)),
			log: []arrival{{readStream, "r1", 0, 1}, {readStream, "r2", minute, 2}, {sendStream, "s1", 2 * minute, 1},
				{sendStream, "s2", 3 * minute, 2}},
			want: []alert{{"r1 s1", 0, 2 * minute}}},
		{name: "a second last event", cfg: readSend(nil),
			log:  []arrival{{readStream, "r1", 0, 0}, {sendStream, "s1", minute, 0}, {sendStream, "s2", 2 * minute, 0}},
			want: []alert{{"r1 s1", 0, minute}}},
		{name: "a start at the last event's instant and before it by its stream, though it arrives later", cfg: readSend(nil),
			log: []arrival{{readStream, "r1", 0, 0}, {sendStream, "s1", minute, 0}, {readStream, "r2", minute, 0},
				{sendStream, "s2", 2 * minute, 0}},
			want: []alert{{"r1 s1", 0, minute}}},
		{name: "a start at the last event's instant and after it by its stream",
			cfg: sequence(5*minute, step(sendStream, nil), step(readStream, nil)),
			log: []arrival{{sendStream, "s1", 0, 0}, {readStream, "r1", minute, 0}, {sendStream, "s2", minute, 0},
				{readStream, "r2", 2 * minute, 0}},
			want: []alert{{"s1 r1", 0, minute}, {"s2 r2", minute, 2 * minute}}},
		{name: "a new start after the match", cfg: readSend(nil),
			log: []arrival{{readStream, "r1", 0, 0}, {sendStream, "s1", minute, 0}, {readStream, "r2", 2 * minute, 0},
				{sendStream, "s2", 3 * minute, 0}},
			want: []alert{{"r1 s1", 0, minute}, {"r2 s2", 2 * minute, 3 * minute}}},
		{name: "the last event starts no match", cfg: readRead(),
			log:     []arrival{{readStream, "r1", 0, 0}, {readStream, "r2", minute, 0}, {readStream, "r3", 2 * minute, 0}},
			want:    []alert{{"r1 r2", 0, minute}},
			pending: []clock.Timer{discard(7*minute, 2)}},
		{name: "one step", cfg: sequence(5*minute, step(readStream, nil)),
			log:  []arrival{{readStream, "r1", minute, 0}, {readStream, "r2", 2 * minute, 0}},
			want: []alert{{"r1", minute, minute}, {"r2", 2 * minute, 2 * minute}}},
	})
}

// A match that started after the winner's last event stays open, and only `once` drops it too. After means after in the
// order of events, so at one instant the stream decides; a start that is level with the last event is dropped. The clock
// hands over a key's events in their order, so a match completed by an event never meets a later start: here the test
// itself hands the program its events, each with the sequence number 0, to see that the skip compares the two events.
func TestPatternSkipEndsAtTheLastEvent(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		cfg  pattern.Config
		log  []arrival
		want alert
		open []string
	}{
		{"every", readSend(sameX(1, 0)),
			[]arrival{{readStream, "r1", 0, 1}, {readStream, "r2", 2 * minute, 2}, {sendStream, "s1", minute, 1}},
			alert{"r1 s1", 0, minute}, []string{"2: r2 -"}},
		{"once", once(readSend(sameX(1, 0))),
			[]arrival{{readStream, "r1", 0, 1}, {readStream, "r2", 2 * minute, 2}, {sendStream, "s1", minute, 1}},
			alert{"r1 s1", 0, minute}, nil},
		{"a start at the same time, on a later stream", sequence(5*minute, step(sendStream, nil), step(readStream, sameX(1, 0))),
			[]arrival{{sendStream, "s1", 0, 1}, {sendStream, "s2", minute, 2}, {readStream, "r1", minute, 1}},
			alert{"s1 r1", 0, minute}, []string{"2: s2 -"}},
		{"a start level with the last event", sequence(5*minute, step(readStream, nil), step(readStream, sameX(1, 0))),
			[]arrival{{readStream, "r1", 0, 1}, {readStream, "r2", minute, 2}, {readStream, "r3", minute, 1}},
			alert{"r1 r3", 0, minute}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			k := newMatching(t, c.cfg)
			for _, a := range c.log {
				k.p.OnEvent(&k.s, k.ck, k.event(a), nil, k.out)
				k.checkState()
			}
			k.assertAlerts(c.want)
			k.assertOpen(3, c.open...)
		})
	}
}

// A match whose output cannot be made is lost alone: the next one that is ready gets its turn on the same event, the
// others stay open, and the event may still start a match.
func TestPatternOutputThatCannotBeMade(t *testing.T) {
	t.Parallel()
	runMatchCases(t, []matchCase{
		{name: "the next ready match", cfg: readSend(nil), unmade: []string{"r1 s1"},
			log:  []arrival{{readStream, "r1", 0, 0}, {readStream, "r2", minute, 0}, {sendStream, "s1", 2 * minute, 0}},
			want: []alert{{"r2 s1", minute, 2 * minute}}},
		{name: "a match that still waits", cfg: readSend(sameX(1, 0)), unmade: []string{"r1 s1"},
			log:     []arrival{{readStream, "r1", 0, 1}, {readStream, "r2", minute, 2}, {sendStream, "s1", 2 * minute, 1}},
			pending: []clock.Timer{discard(6*minute, 2)}},
		{name: "a match that still waits is complete later", cfg: readSend(sameX(1, 0)), unmade: []string{"r1 s1"},
			log: []arrival{{readStream, "r1", 0, 1}, {readStream, "r2", minute, 2}, {sendStream, "s1", 2 * minute, 1},
				{sendStream, "s2", 3 * minute, 2}},
			want: []alert{{"r2 s2", minute, 3 * minute}}},
		{name: "the event starts a match", cfg: readRead(), unmade: []string{"r1 r2"},
			log:  []arrival{{readStream, "r1", 0, 0}, {readStream, "r2", minute, 0}, {readStream, "r3", 2 * minute, 0}},
			want: []alert{{"r2 r3", minute, 2 * minute}}},
		{name: "one step, offered one time", cfg: sequence(5*minute, step(readStream, nil)), unmade: []string{"r1"},
			log:  []arrival{{readStream, "r1", minute, 0}, {readStream, "r2", 2 * minute, 0}},
			want: []alert{{"r2", 2 * minute, 2 * minute}}},
		{name: "an event that an older match took also starts one", unmade: []string{"r1 r2 s1"},
			cfg: sequence(5*minute, step(readStream, nil), step(readStream, nil), step(sendStream, nil)),
			log: []arrival{{readStream, "r1", 0, 0}, {readStream, "r2", minute, 0}, {readStream, "r3", 2 * minute, 0},
				{sendStream, "s1", 3 * minute, 0}},
			want: []alert{{"r2 r3 s1", minute, 3 * minute}}},
	})
}

// With once the first match accepted is the key's only one, and it drops every other. Until then a match may start while
// another is open, and an output that cannot be made does not use the one up.
func TestPatternOnce(t *testing.T) {
	t.Parallel()
	runMatchCases(t, []matchCase{
		{name: "a second pair", cfg: once(readSend(nil)),
			log: []arrival{{readStream, "r1", 0, 0}, {sendStream, "s1", minute, 0}, {readStream, "r2", 2 * minute, 0},
				{sendStream, "s2", 3 * minute, 0}},
			want: []alert{{"r1 s1", 0, minute}}},
		{name: "a second start while the first is open", cfg: once(readSend(nil)),
			log:  []arrival{{readStream, "r1", 0, 0}, {readStream, "r2", 4 * minute, 0}, {sendStream, "s1", 6 * minute, 0}},
			want: []alert{{"r2 s1", 4 * minute, 6 * minute}}},
		{name: "two ready on one event", cfg: once(readSend(nil)),
			log:  []arrival{{readStream, "r1", 0, 0}, {readStream, "r2", minute, 0}, {sendStream, "s1", 2 * minute, 0}},
			want: []alert{{"r1 s1", 0, 2 * minute}}},
		{name: "an older start still waits", cfg: once(readSend(sameX(1, 0))),
			log: []arrival{{readStream, "r1", 0, 1}, {readStream, "r2", minute, 2}, {sendStream, "s1", 2 * minute, 2},
				{sendStream, "s2", 3 * minute, 1}},
			want: []alert{{"r2 s1", minute, 2 * minute}}},
		{name: "one step", cfg: once(sequence(5*minute, step(readStream, nil))),
			log:  []arrival{{readStream, "r1", minute, 0}, {readStream, "r2", 2 * minute, 0}},
			want: []alert{{"r1", minute, minute}}},
		{name: "the first output cannot be made", cfg: once(readSend(nil)), unmade: []string{"r1 s1"},
			log: []arrival{{readStream, "r1", 0, 0}, {sendStream, "s1", minute, 0}, {readStream, "r2", 2 * minute, 0},
				{sendStream, "s2", 3 * minute, 0}},
			want: []alert{{"r2 s2", 2 * minute, 3 * minute}}},
		{name: "the first of two ready cannot be made", cfg: once(readSend(nil)), unmade: []string{"r1 s1"},
			log:  []arrival{{readStream, "r1", 0, 0}, {readStream, "r2", minute, 0}, {sendStream, "s1", 2 * minute, 0}},
			want: []alert{{"r2 s1", minute, 2 * minute}}},
		{name: "the event of an output that cannot be made starts the match", cfg: once(readRead()), unmade: []string{"r1 r2"},
			log: []arrival{{readStream, "r1", 0, 0}, {readStream, "r2", minute, 0}, {readStream, "r3", 2 * minute, 0},
				{readStream, "r4", 3 * minute, 0}, {readStream, "r5", 4 * minute, 0}},
			want: []alert{{"r2 r3", minute, 2 * minute}}},
		{name: "one step whose first output cannot be made", cfg: once(sequence(5*minute, step(readStream, nil))),
			unmade: []string{"r1"},
			log: []arrival{{readStream, "r1", minute, 0}, {readStream, "r2", 2 * minute, 0},
				{readStream, "r3", 3 * minute, 0}},
			want: []alert{{"r2", 2 * minute, 2 * minute}}},
	})
}

// A condition that fails costs one match one try. The other matches still see the event, it may still start one, and the
// match it failed for stays open. Each failure is counted, and an event on which one happened is counted one time.
func TestPatternConditionThatFailsCostsOneTry(t *testing.T) {
	t.Parallel()
	t.Run("another match takes the event", func(t *testing.T) {
		t.Parallel()
		k := newMatching(t, readSend(byX(0)))
		k.send(arrival{readStream, "r1", 0, givesFailure}, arrival{readStream, "r2", 1, givesFailure},
			arrival{readStream, "r3", 2, givesYes}, arrival{sendStream, "s1", minute, 0})
		k.clockTo(math.MaxInt64)
		k.assertAlerts(alert{"r3 s1", 2, minute})
		k.assertFailures(2, 1)
	})
	t.Run("the event starts a match", func(t *testing.T) {
		t.Parallel()
		k := newMatching(t, sequence(5*minute, step(readStream, nil), step(readStream, byX(0))))
		k.send(arrival{readStream, "r1", 0, givesFailure}, arrival{readStream, "r2", minute, givesYes})
		k.clockTo(minute + 1)
		k.assertPending(discard(5*minute, 1), discard(6*minute, 2))
		k.send(arrival{readStream, "r3", 2 * minute, 0})
		k.clockTo(math.MaxInt64)
		k.assertAlerts(alert{"r2 r3", minute, 2 * minute})
		k.assertFailures(2, 2)
	})
	t.Run("the match stays open beside another", func(t *testing.T) {
		t.Parallel()
		k := newMatching(t, readSend(byX(0)))
		k.send(arrival{readStream, "r1", 0, givesFailure}, arrival{readStream, "r2", 1, givesNo}, arrival{sendStream, "s1", 2, 0})
		k.clockTo(3)
		k.assertAlerts()
		k.assertPending(discard(5*minute, 1), discard(5*minute+1, 2))
		k.assertFailures(1, 1)
	})
	t.Run("a waiting match and the start fail on one event", func(t *testing.T) {
		t.Parallel()
		k := newMatching(t, sequence(5*minute, step(readStream, byX(0)), step(readStream, byX(1))))
		k.send(arrival{readStream, "r1", 0, givesYes}, arrival{readStream, "r2", minute, givesFailure})
		k.clockTo(minute + 1)
		k.assertPending(discard(5*minute, 1))
		k.assertFailures(2, 1)
	})
	t.Run("a younger match is asked although an older one is complete", func(t *testing.T) {
		t.Parallel()
		k := newMatching(t, readSend(byX(0)))
		k.send(arrival{readStream, "r1", 0, givesYes}, arrival{readStream, "r2", 1, givesFailure}, arrival{sendStream, "s1", 2, 0})
		k.clockTo(3)
		k.assertAlerts(alert{"r1 s1", 0, 2})
		k.assertFailures(1, 1)
	})
}

// ---- what must hold of a key's state whenever the program has returned ----

// keyState is what Walk yields for a key.
type keyState struct {
	open []pattern.PartialState
	next uint64
	done bool
}

// walked reads the state through Walk and holds Walk to its order: the open matches under their start numbers, the next
// start number, and the mark of `once` where there is one.
func (k *matching) walked() keyState {
	k.t.Helper()
	var ks keyState
	var parts []string
	k.s.Walk(func(component, key string, state any) {
		parts = append(parts, component+":"+key)
		switch v := state.(type) {
		case pattern.PartialState:
			v.Captures = slices.Clone(v.Captures) // they are lent for this call
			ks.open = append(ks.open, v)
		case uint64:
			ks.next = v
		case bool:
			ks.done = v
		}
	})
	var want []string
	for _, m := range ks.open {
		want = append(want, fmt.Sprintf("partial:%d", m.Spawn))
	}
	want = append(want, "spawn:")
	if ks.done {
		want = append(want, "once:")
	}
	if !slices.Equal(parts, want) {
		k.t.Errorf("Walk gave the entries %v, want %v", parts, want)
	}
	return ks
}

// checkState holds the key's state to the rules of its package: the open matches are in start order, each waits for a
// step and holds the events of the steps before it, each has the one timer its start implies and the clock holds the
// same timers, and a key that is done holds no match.
func (k *matching) checkState() {
	k.t.Helper()
	ks := k.walked()
	if again := k.walked(); !reflect.DeepEqual(ks, again) {
		k.t.Errorf("Walk gave %+v and then %+v", ks, again)
	}
	implied := []clock.Timer{}
	for i, m := range ks.open {
		if m.Spawn == 0 || m.Spawn >= ks.next {
			k.t.Errorf("start number %d is open, and the next one is %d", m.Spawn, ks.next)
		}
		if i > 0 && (ks.open[i-1].Spawn >= m.Spawn || !before(ks.open[i-1].Start, m.Start)) {
			k.t.Errorf("the match %+v is behind %+v, want start order", m, ks.open[i-1])
		}
		k.checkCaptures(m)
		due := m.Start.Ts + k.cfg.Within
		if due < m.Start.Ts {
			due = math.MaxInt64
		}
		implied = append(implied, discard(due, m.Spawn))
	}
	if got := k.s.Timers([]clock.Timer{}); !slices.Equal(got, implied) {
		k.t.Errorf("Timers gave %v, want %v", got, implied)
	}
	if got := k.ck.Timers([]clock.Timer{}); !slices.Equal(got, implied) {
		k.t.Errorf("the key's clock holds the timers %v, and its state implies %v", got, implied)
	}
	if ks.done && len(ks.open) > 0 {
		k.t.Errorf("the key is done and holds %d matches", len(ks.open))
	}
}

// checkCaptures: the steps before the one m waits for have their events, in order, without tables; the others none.
func (k *matching) checkCaptures(m pattern.PartialState) {
	k.t.Helper()
	if m.Next < 1 || m.Next >= len(k.cfg.Steps) || len(m.Captures) != k.cfg.Slots {
		k.t.Errorf("the match %+v waits for no step", m)
		return
	}
	for i, st := range k.cfg.Steps {
		e := m.Captures[st.Slot]
		if (e.Values != nil) != (i < m.Next) || e.Tables != nil {
			k.t.Errorf("the match %d waits for step %d and holds %+v for step %d", m.Spawn, m.Next, e, i)
		}
	}
	first, last := m.Captures[k.cfg.Steps[0].Slot], m.Captures[k.cfg.Steps[m.Next-1].Slot]
	if m.Start != orderOf(first) || m.Last != orderOf(last) {
		k.t.Errorf("the match %d runs from %+v to %+v, want from %+v to %+v", m.Spawn, m.Start, m.Last, orderOf(first), orderOf(last))
	}
}

func orderOf(e event.Event) pattern.Order {
	return pattern.Order{Ts: e.Ts, StreamID: e.StreamID, Seq: e.Seq}
}

// before is the order of events, by event.Compare.
func before(a, b pattern.Order) bool {
	return event.Compare(&event.Event{Ts: a.Ts, StreamID: a.StreamID, Seq: a.Seq},
		&event.Event{Ts: b.Ts, StreamID: b.StreamID, Seq: b.Seq}) < 0
}

// assertOpen compares the open matches with want, each written as its start number and its captures.
func (k *matching) assertOpen(next uint64, want ...string) {
	k.t.Helper()
	ks := k.walked()
	got := make([]string, len(ks.open))
	for i, m := range ks.open {
		got[i] = fmt.Sprintf("%d: %s", m.Spawn, names(m.Captures))
	}
	if !slices.Equal(got, want) || ks.next != next {
		k.t.Errorf("the open matches are %q and the next start number is %d, want %q and %d", got, ks.next, want, next)
	}
}

// The open matches stay in the order they started, also at one instant, and a start number is given one time: one that
// left from the middle leaves a gap. The discards of one instant come together, in the order of the starts.
func TestPatternLiveOrder(t *testing.T) {
	t.Parallel()
	k := newMatching(t, readSend(sameX(1, 0)))
	k.unmade = []string{"r2 s1"}
	k.assertOpen(1)
	k.send(arrival{readStream, "r1", 0, 1}, arrival{readStream, "r2", 0, 2}, arrival{readStream, "r3", 0, 3},
		arrival{readStream, "r4", minute, 4})
	k.clockTo(minute + 1)
	k.assertOpen(5, "1: r1 -", "2: r2 -", "3: r3 -", "4: r4 -")
	k.send(arrival{sendStream, "s1", 2 * minute, 2})
	k.clockTo(2*minute + 1)
	k.assertOpen(5, "1: r1 -", "3: r3 -", "4: r4 -")
	k.send(arrival{readStream, "r5", 3 * minute, 5})
	k.clockTo(5*minute + 1)
	k.assertOpen(6, "4: r4 -", "5: r5 -")
	if want := [][]uint64{{1, 3}}; !reflect.DeepEqual(k.discards, want) {
		t.Errorf("the discards came as %v, want %v", k.discards, want)
	}
	k.send(arrival{sendStream, "s2", 5*minute + 2, 5}, arrival{readStream, "r6", 5*minute + 3, 6})
	k.clockTo(5*minute + 4)
	k.assertAlerts(alert{"r5 s2", 3 * minute, 5*minute + 2})
	k.assertOpen(7, "6: r6 -")
	k.clockTo(math.MaxInt64)
	k.assertOpen(7)
}

// An open match has one timer, its discard at the end of its time, whatever step it waits for. The state gives the
// timers that the clock holds, after every call.
func TestPatternDerivedTimers(t *testing.T) {
	t.Parallel()
	threeSteps := func() pattern.Config {
		return sequence(5*minute, step(readStream, nil), step(sendStream, nil), step(approvalStream, nil))
	}
	t.Run("from the start to the last event", func(t *testing.T) {
		t.Parallel()
		k := newMatching(t, threeSteps())
		k.send(arrival{readStream, "r1", 0, 0})
		k.clockTo(1)
		k.assertPending(discard(5*minute, 1))
		k.send(arrival{sendStream, "s1", minute, 0}, arrival{readStream, "r2", minute, 0})
		k.clockTo(minute + 1)
		k.assertPending(discard(5*minute, 1), discard(6*minute, 2))
		k.send(arrival{approvalStream, "p1", 2 * minute, 0})
		k.clockTo(2*minute + 1)
		k.assertAlerts(alert{"r1 s1 p1", 0, 2 * minute})
		k.assertPending()
	})
	t.Run("the discard is gone before the output is made, and stays gone when it cannot be", func(t *testing.T) {
		t.Parallel()
		k := newMatching(t, readSend(sameX(1, 0)))
		k.send(arrival{readStream, "r1", 0, 1}, arrival{readStream, "r2", minute, 2})
		k.clockTo(minute + 1)
		outputs := 0
		k.p.OnEvent(&k.s, k.ck, k.event(arrival{sendStream, "s1", 2 * minute, 1}), nil, func(pattern.Match) bool {
			outputs++
			k.assertPending(discard(6*minute, 2))
			return false
		})
		k.checkState()
		k.assertPending(discard(6*minute, 2))
		if outputs != 1 {
			t.Errorf("%d outputs were asked for, want 1", outputs)
		}
	})
	t.Run("the timers of others are left alone", func(t *testing.T) {
		t.Parallel()
		k := newMatching(t, readSend(nil))
		k.p.OnEvent(&k.s, k.ck, k.event(arrival{readStream, "r1", 0, 0}), nil, k.out)
		k.ck.Schedule(9*minute, clock.TTLPurge, 1)
		k.p.OnEvent(&k.s, k.ck, k.event(arrival{sendStream, "s1", minute, 0}), nil, k.out)
		k.assertPending(clock.Timer{Due: 9 * minute, Kind: clock.TTLPurge, Ref: 1})
		k.p.OnEvent(&k.s, k.ck, k.event(arrival{readStream, "r2", 2 * minute, 0}), nil, k.out)
		purge := clock.Timer{Due: 9 * minute, Kind: clock.TTLPurge}
		if got, want := k.s.Timers([]clock.Timer{purge}), []clock.Timer{purge, discard(7*minute, 2)}; !slices.Equal(got, want) {
			t.Errorf("Timers gave %v, want %v", got, want)
		}
	})
	for _, c := range []struct {
		name       string
		start, due int64
	}{
		{"the end is the largest time", math.MaxInt64 - 5*minute, math.MaxInt64},
		{"the end would be 1 ms past the largest time", math.MaxInt64 - 5*minute + 1, math.MaxInt64},
		{"a start 1 ms before the largest time", math.MaxInt64 - 1, math.MaxInt64},
		{"a start at the smallest time", math.MinInt64, math.MinInt64 + 5*minute},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			k := newMatching(t, readSend(nil))
			k.p.OnEvent(&k.s, k.ck, k.event(arrival{readStream, "r1", c.start, 0}), nil, k.out)
			k.checkState()
			k.assertPending(discard(c.due, 1))
			k.p.OnEvent(&k.s, k.ck, k.event(arrival{sendStream, "s1", c.due, 0}), nil, k.out)
			k.checkState()
			k.assertAlerts(alert{"r1 s1", c.start, c.due})
		})
	}
}

// After its one alert a key of a `once` rule holds no match and no timer. It starts none, asks no condition and gives no
// start number. A failed output does not bring it there, and a new state, as after a purge, alerts again.
func TestPatternOnceState(t *testing.T) {
	t.Parallel()
	t.Run("one step", func(t *testing.T) {
		t.Parallel()
		asked := 0
		k := newMatching(t, once(sequence(5*minute, step(readStream, func(expr.Row) (event.Value, error) {
			asked++
			return yesNo(true), nil
		}))))
		k.unmade = []string{"r1"}
		k.send(arrival{readStream, "r1", minute, 0})
		k.clockTo(minute + 1)
		k.assertDone(false, 2)
		k.send(arrival{readStream, "r2", 2 * minute, 0}, arrival{readStream, "r3", 3 * minute, 0})
		k.clockTo(3*minute + 1)
		k.assertAlerts(alert{"r2", 2 * minute, 2 * minute})
		k.assertDone(true, 3)
		if asked != 2 {
			t.Errorf("the condition was asked %d times, want 2: never once the key is done", asked)
		}
	})
	t.Run("two steps, and two other matches open", func(t *testing.T) {
		t.Parallel()
		k := newMatching(t, once(readSend(sameX(1, 0))))
		k.send(arrival{readStream, "r1", 0, 1}, arrival{readStream, "r2", 1, 2}, arrival{readStream, "r3", 2, 3})
		k.clockTo(3)
		k.assertDone(false, 4)
		k.assertOpen(4, "1: r1 -", "2: r2 -", "3: r3 -")
		k.send(arrival{sendStream, "s1", minute, 2}, arrival{readStream, "r4", 2 * minute, 1})
		k.clockTo(math.MaxInt64)
		k.assertAlerts(alert{"r2 s1", 1, minute})
		k.assertDone(true, 4)

		k.s, k.ck = k.p.NewState(), k.rc.NewInstance()
		k.assertDone(false, 1)
		k.p.OnEvent(&k.s, k.ck, k.event(arrival{readStream, "r5", 0, 5}), nil, k.out)
		k.p.OnEvent(&k.s, k.ck, k.event(arrival{sendStream, "s5", 1, 5}), nil, k.out)
		k.assertAlerts(alert{"r2 s1", 1, minute}, alert{"r5 s5", 0, 1})
	})
}

// assertDone compares the mark of `once` and the next start number; a key that is done holds nothing else.
func (k *matching) assertDone(done bool, next uint64) {
	k.t.Helper()
	ks := k.walked()
	if ks.done != done || ks.next != next {
		k.t.Errorf("done is %t and the next start number %d, want %t and %d", ks.done, ks.next, done, next)
	}
	if done {
		k.assertOpen(next)
		k.assertPending()
	}
}

// The state and the clock must agree on what is open. A match past its limit has lost its discard, and a discard
// without its match has lost the match: an alert may be missing, so both are faults and neither is passed over.
func TestPatternLostDiscardPanics(t *testing.T) {
	t.Parallel()
	const overrun = "an open match is past its limit, so its discard was lost"
	t.Run("the next event after the limit", func(t *testing.T) {
		t.Parallel()
		for _, stream := range []int{readStream, sendStream, approvalStream} {
			k := newMatching(t, readSend(nil))
			k.send(arrival{readStream, "r1", 0, 0})
			k.clockTo(1)
			k.ck.Cancel(clock.Discard, 1)
			k.send(arrival{stream, "late", 5*minute + 1, 0})
			assertPanics(t, fmt.Sprintf("OnEvent on stream %d", stream), overrun, func() { k.clockTo(6 * minute) })
			k.assertAlerts()
		}
	})
	t.Run("an event at the limit is in time", func(t *testing.T) {
		t.Parallel()
		k := newMatching(t, readSend(nil))
		k.p.OnEvent(&k.s, k.ck, k.event(arrival{readStream, "r1", 0, 0}), nil, k.out)
		k.ck.Cancel(clock.Discard, 1)
		k.p.OnEvent(&k.s, k.ck, k.event(arrival{sendStream, "s1", 5 * minute, 0}), nil, k.out)
		k.assertAlerts(alert{"r1 s1", 0, 5 * minute})
	})
	t.Run("a discard on a key without an open match", func(t *testing.T) {
		t.Parallel()
		const text = "a discard without its open match, start number 1"
		fresh := newMatching(t, readSend(nil))
		fresh.ck.Schedule(minute, clock.Discard, 1)
		assertPanics(t, "OnDiscard on a fresh key", text, func() { fresh.clockTo(2 * minute) })
		done := newMatching(t, once(readSend(nil)))
		done.send(arrival{readStream, "r1", 0, 0}, arrival{sendStream, "s1", 1, 0})
		done.clockTo(2)
		done.assertDone(true, 2)
		done.ck.Schedule(minute, clock.Discard, 1)
		assertPanics(t, "OnDiscard on a key that is done", text, func() { done.clockTo(2 * minute) })
	})
	for _, c := range []struct {
		name string
		refs []uint64
		text string
	}{
		{"a discard of a match that is complete", []uint64{1}, "start number 1"},
		{"a discard of a match that was dropped", []uint64{2}, "start number 2"},
		{"a discard that no match ever had", []uint64{4}, "start number 4"},
		{"one of a group has no match", []uint64{3, 4}, "start number 4"},
		{"the first of a group has no match", []uint64{2, 3}, "start number 2"},
		{"a discard that comes twice", []uint64{3, 3}, "start number 3"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			k := newMatching(t, readSend(nil))
			k.send(arrival{readStream, "r1", 0, 0}, arrival{readStream, "r2", 1, 0}, arrival{sendStream, "s1", 2, 0},
				arrival{readStream, "r3", 3, 0})
			k.clockTo(4)
			k.assertOpen(4, "3: r3 -")
			for _, ref := range slices.Compact(slices.Clone(c.refs)) {
				k.ck.Schedule(minute, clock.Discard, ref)
			}
			call := func() { k.clockTo(2 * minute) }
			if c.refs[0] == c.refs[len(c.refs)-1] && len(c.refs) > 1 { // the clock holds a number one time only
				call = func() { k.p.OnDiscard(&k.s, k.ck, c.refs) }
			}
			assertPanics(t, "OnDiscard", "a discard without its open match, "+c.text, call)
		})
	}
}

// ---- what the program counts of its matches ----

// assertMatches compares the counts of matches with the numbers given.
func (k *matching) assertMatches(high, skipped uint64) {
	k.t.Helper()
	if got := k.p.Stats(); got.MatchesHigh != high || got.MatchesSkipped != skipped {
		k.t.Errorf("MatchesHigh is %d and MatchesSkipped %d, want %d and %d", got.MatchesHigh, got.MatchesSkipped, high, skipped)
	}
}

// MatchesHigh is the most matches the key had open at once, counted when one starts, the new one with it; one that has
// left on the same event is no longer open. MatchesSkipped are the open matches that an accepted one took with it. The
// accepted one is not among them, and neither is one that ran out of time or whose output could not be made.
func TestPatternNumbers(t *testing.T) {
	t.Parallel()
	oneStep := func() pattern.Config { return sequence(5*minute, step(readStream, nil)) }
	read := func(id string, at, x int64) arrival { return arrival{readStream, id, at * minute, x} }
	send := func(id string, at, x int64) arrival { return arrival{sendStream, id, at * minute, x} }
	for _, c := range []struct {
		name                  string
		cfg                   pattern.Config
		log                   []arrival
		unmade                []string
		alerts, high, skipped int
	}{
		{name: "no match starts", cfg: readSend(nil), log: []arrival{send("s1", 0, 0)}},
		{name: "one match", cfg: readSend(nil), log: []arrival{read("r1", 0, 0), send("s1", 1, 0)}, alerts: 1, high: 1},
		{name: "two matches, one after the other", cfg: readSend(nil), alerts: 2, high: 1,
			log: []arrival{read("r1", 0, 0), send("s1", 1, 0), read("r2", 2, 0), send("s2", 3, 0)}},
		{name: "a match that is ready on the winner's own event", cfg: readSend(nil), alerts: 1, high: 2, skipped: 1,
			log: []arrival{read("r1", 0, 0), read("r2", 1, 0), send("s1", 2, 0)}},
		{name: "a younger match that still waits", cfg: readSend(sameX(1, 0)), alerts: 1, high: 2, skipped: 1,
			log: []arrival{read("r1", 0, 1), read("r2", 1, 2), send("s1", 2, 1)}},
		{name: "an older match that still waits", cfg: readSend(sameX(1, 0)), alerts: 1, high: 2, skipped: 1,
			log: []arrival{read("r1", 0, 1), read("r2", 1, 2), send("s1", 2, 2)}},
		{name: "a dropped match that a later event would complete", cfg: readSend(sameX(1, 0)), alerts: 2, high: 2, skipped: 1,
			log: []arrival{read("r1", 0, 1), send("s1", 1, 1), read("r2", 8, 1), read("r3", 9, 2), send("s2", 10, 1), send("s3", 12, 2)}},
		{name: "two matches whose condition fails on the winner's event", cfg: readSend(byX(0)), alerts: 1, high: 3, skipped: 2,
			log: []arrival{read("r1", 0, givesFailure), read("r2", 1, givesFailure), read("r3", 1, givesYes), send("s1", 2, 0)}},
		{name: "a match that took the winner's last event for an earlier step", alerts: 1, high: 2, skipped: 1,
			cfg: sequence(5*minute, step(readStream, nil), step(readStream, nil), step(readStream, nil)),
			log: []arrival{read("r1", 0, 0), read("r2", 1, 0), read("r3", 2, 0), read("r4", 3, 0)}},
		{name: "the peak and the sum of two rounds", cfg: readSend(nil), alerts: 3, high: 3, skipped: 3,
			log: []arrival{read("r1", 0, 0), read("r2", 1, 0), send("s1", 2, 0), read("r3", 3, 0), read("r4", 3, 0), read("r5", 4, 0),
				send("s2", 5, 0), read("r6", 6, 0), send("s3", 7, 0)}},
		{name: "a match that ran out of time", cfg: readSend(nil), alerts: 1, high: 2,
			log: []arrival{read("r1", 0, 0), read("r2", 4, 0), send("s1", 6, 0)}},
		{name: "two matches that run out of time", cfg: readSend(nil), high: 2, log: []arrival{read("r1", 0, 0), read("r2", 5, 0)}},
		{name: "a match that ran out of time before the next starts", cfg: readSend(nil), high: 1,
			log: []arrival{read("r1", 0, 0), read("r2", 6, 0)}},
		{name: "an output that cannot be made, and the next one is", cfg: readSend(nil), unmade: []string{"r1 s1"}, alerts: 1, high: 2,
			log: []arrival{read("r1", 0, 0), read("r2", 1, 0), send("s1", 2, 0)}},
		{name: "an output that cannot be made, and the winner drops a third match", cfg: readSend(nil), unmade: []string{"r1 s1"},
			alerts: 1, high: 3, skipped: 1,
			log: []arrival{read("r1", 0, 0), read("r2", 1, 0), read("r3", 1, 0), send("s1", 2, 0)}},
		{name: "an output that cannot be made drops nothing", cfg: readSend(sameX(1, 0)), unmade: []string{"r1 s1"}, high: 2,
			log: []arrival{read("r1", 0, 1), read("r2", 1, 2), send("s1", 2, 1)}},
		{name: "the event of an output that cannot be made starts the next match", cfg: readRead(), unmade: []string{"r1 r2"},
			alerts: 1, high: 1, log: []arrival{read("r1", 0, 0), read("r2", 1, 0), read("r3", 2, 0)}},
		{name: "the same, and another match is open", unmade: []string{"r1 r3"}, high: 2,
			cfg: sequence(5*minute, step(readStream, nil), step(readStream, sameX(1, 0))),
			log: []arrival{read("r1", 0, 1), read("r2", 1, 2), read("r3", 2, 1)}},
		{name: "one step: a match that goes out at once was open", cfg: oneStep(), alerts: 2, high: 1,
			log: []arrival{read("r1", 0, 0), read("r2", 0, 0)}},
		{name: "one step whose output cannot be made", cfg: oneStep(), unmade: []string{"r1"}, high: 1, log: []arrival{read("r1", 0, 0)}},
		{name: "once drops every other match and starts none", cfg: once(readSend(sameX(1, 0))), alerts: 1, high: 3, skipped: 2,
			log: []arrival{read("r1", 0, 1), read("r2", 1, 2), read("r3", 2, 3), send("s1", 3, 2), read("r4", 4, 1), send("s2", 5, 1)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			k := newMatching(t, c.cfg)
			k.unmade = c.unmade
			k.send(c.log...)
			k.clockTo(math.MaxInt64)
			if len(k.alerts) != c.alerts || len(k.failed) != len(c.unmade) {
				t.Errorf("the alerts are %v and the failed outputs %v, want %d and %q", k.alerts, k.failed, c.alerts, c.unmade)
			}
			k.assertMatches(uint64(c.high), uint64(c.skipped))
		})
	}
	t.Run("several keys: the most of one key, and the skips of all", severalKeys)
}

// severalKeys: two keys with two and three matches open at one time, then a third key with one. The most that one key
// had is 3, whichever key starts its matches last; the skips are 2 of the key with three and 1 of the key with two.
func severalKeys(t *testing.T) {
	t.Parallel()
	k := newMatching(t, readSend(nil))
	keys := []pattern.State{k.p.NewState(), k.p.NewState(), k.p.NewState()}
	clocks := []*clock.Instance{k.rc.NewInstance(), k.rc.NewInstance(), k.rc.NewInstance()}
	on := func(key, stream int, at int64) {
		k.seq++
		k.p.OnEvent(&keys[key], clocks[key], k.event(arrival{stream: stream, id: "e", at: at}), nil, k.out)
	}
	on(0, readStream, 0)
	k.assertMatches(1, 0)
	on(1, readStream, 1)
	k.assertMatches(1, 0)
	on(1, readStream, 2)
	on(1, readStream, 3)
	k.assertMatches(3, 0)
	on(0, readStream, 4)
	k.assertMatches(3, 0)
	on(1, sendStream, 5)
	k.assertMatches(3, 2)
	on(0, sendStream, 6)
	on(2, readStream, 7)
	k.assertMatches(3, 3)
}

// ---- what a released match lets go ----

// lend adds the captures of the open matches to lent, under the name of their first event. They are the program's own
// memory and no copies: what the program does to them later shows.
func (k *matching) lend(lent map[string][]event.Event) {
	k.s.Walk(func(_, _ string, state any) {
		if m, ok := state.(pattern.PartialState); ok {
			lent[m.Captures[0].Values[attrID].Str] = m.Captures
		}
	})
}

// A match that is released holds no event any more, whichever way it leaves, and nothing keeps the match itself: not
// its key's list, and not the program. A panic is no release: partition drops the key's state, and the program must
// have let go of the matches it was working on. The matches that stay keep what they hold.
func TestPatternCaptureLifetime(t *testing.T) {
	t.Parallel()
	const panicsOnX = 9
	read := func(id string, at, x int64) arrival { return arrival{readStream, id, at * minute, x} }
	send := func(id string, at, x int64) arrival { return arrival{sendStream, id, at * minute, x} }
	oneStep := sequence(5*minute, step(readStream, nil))
	for _, c := range []struct {
		name        string
		cfg         pattern.Config
		log         []arrival // before the matches are looked at
		clock       int64     // then the clock is moved here, if it is not 0
		last        arrival   // the event that releases them; without an id the clock's next minute does
		unmade      []string
		gone, stays []string // the matches, by the name of their first event
		panics      bool
	}{
		{name: "it is complete", cfg: readSend(nil), log: []arrival{read("r1", 0, 0)}, last: send("s1", 1, 0), gone: []string{"r1"}},
		{name: "it is complete with one step", cfg: oneStep, last: read("r1", 0, 0), gone: []string{"r1"}},
		{name: "its output cannot be made", cfg: readSend(sameX(1, 0)), log: []arrival{read("r1", 0, 1), read("r2", 1, 2)},
			last: send("s1", 2, 1), unmade: []string{"r1 s1"}, gone: []string{"r1"}, stays: []string{"r2"}},
		{name: "its output cannot be made, after one step", cfg: oneStep, last: read("r1", 0, 0), unmade: []string{"r1"},
			gone: []string{"r1"}},
		{name: "it leaves from behind an older one, as another did before", cfg: readSend(sameX(1, 0)),
			log:  []arrival{read("r1", 0, 1), read("r2", 1, 2), read("r3", 2, 3), send("s1", 3, 2)},
			last: send("s2", 4, 3), unmade: []string{"r2 s1", "r3 s2"}, gone: []string{"r3"}, stays: []string{"r1"}},
		{name: "it is skipped while it waits", cfg: readSend(sameX(1, 0)), log: []arrival{read("r1", 0, 1), read("r2", 1, 2)},
			last: send("s1", 2, 1), gone: []string{"r1", "r2"}},
		{name: "it is skipped when it is ready", cfg: readSend(nil), log: []arrival{read("r1", 0, 0), read("r2", 1, 0)},
			last: send("s1", 2, 0), gone: []string{"r1", "r2"}},
		{name: "once ends its key", cfg: once(readSend(sameX(1, 0))),
			log:  []arrival{read("r1", 0, 1), read("r2", 1, 2), read("r3", 2, 3)},
			last: send("s1", 3, 2), gone: []string{"r1", "r2", "r3"}},
		{name: "it runs out of time", cfg: readSend(nil), log: []arrival{read("r1", 0, 0), read("r2", 2, 0)}, clock: 4 * minute,
			gone: []string{"r1"}, stays: []string{"r2"}},
		{name: "it runs out of time, and more than one stays", cfg: readSend(nil),
			log: []arrival{read("r1", 0, 0), read("r2", 2, 0), read("r3", 3, 0)}, clock: 4 * minute,
			gone: []string{"r1"}, stays: []string{"r2", "r3"}},
		{name: "it is complete after an older one ran out of time", cfg: readSend(nil),
			log: []arrival{read("r1", 0, 0), read("r2", 2, 0)}, clock: 5*minute + 1, last: send("s1", 6, 0), gone: []string{"r2"}},
		{name: "its output panics", cfg: readSend(nil), log: []arrival{read("r1", 0, 0), read("r2", 1, 0)},
			last: send("s1", 2, panicsOnX), gone: []string{"r1", "r2"}, panics: true},
		{name: "its output panics, after one step", cfg: oneStep, last: read("r1", 0, panicsOnX), gone: []string{"r1"}, panics: true},
		{name: "a condition panics", cfg: readSend(func(expr.Row) (event.Value, error) { plantedPanic(); return yesNo(true), nil }),
			log: []arrival{read("r1", 0, 0)}, last: send("s1", 2, 0), gone: []string{"r1"}, panics: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			k := newMatching(t, c.cfg)
			k.unmade = c.unmade
			for _, a := range c.log {
				k.p.OnEvent(&k.s, k.ck, k.event(a), nil, k.out)
			}
			if c.clock != 0 {
				k.clockTo(c.clock)
			}
			lent := map[string][]event.Event{}
			k.lend(lent)
			release := func() {
				k.p.OnEvent(&k.s, k.ck, k.event(c.last), nil, func(m pattern.Match) bool {
					lent[m.Captures[0].Values[attrID].Str] = m.Captures
					if c.last.x == panicsOnX {
						plantedPanic()
					}
					return k.out(m)
				})
			}
			switch {
			case c.panics:
				assertPanics(t, "OnEvent", "planted", release)
				k.s = k.p.NewState() // as partition drops it
			case c.last.id == "":
				k.clockTo(c.clock + 2*minute)
				k.checkState()
			default:
				release()
				k.checkState()
			}
			k.assertLetGo(lent, c.gone, c.stays, !c.panics)
		})
	}
}

// assertLetGo fails unless lent holds the matches gone and stays; the matches gone are empty, when they must be, and the
// collector frees them while the key and the program live on; the matches that stay hold their first event.
func (k *matching) assertLetGo(lent map[string][]event.Event, gone, stays []string, empty bool) {
	k.t.Helper()
	if got, want := slices.Sorted(maps.Keys(lent)), slices.Sorted(slices.Values(slices.Concat(gone, stays))); !slices.Equal(got, want) {
		k.t.Fatalf("the matches looked at are %q, want %q", got, want)
	}
	for _, id := range gone {
		if empty && slices.ContainsFunc(lent[id], func(e event.Event) bool { return !reflect.DeepEqual(e, event.Event{}) }) {
			k.t.Errorf("the match of %s is released and holds %s", id, names(lent[id]))
		}
	}
	for _, id := range stays {
		if got := lent[id][0]; got.Values == nil || got.Values[attrID].Str != id {
			k.t.Errorf("the match of %s is open and holds %+v as its first event", id, got)
		}
	}
	held := map[string]weak.Pointer[event.Event]{}
	for id, captures := range lent {
		held[id] = weak.Make(&captures[0])
	}
	clear(lent)
	isHeld := func(id string) bool { return held[id].Value() != nil }
	for range 20 { // the collector may need more than one cycle for a match that nothing holds
		if runtime.GC(); !slices.ContainsFunc(gone, isHeld) {
			break
		}
	}
	for _, id := range gone {
		if isHeld(id) {
			k.t.Errorf("the match of %s is released, and the key or the program still holds it", id)
		}
	}
	for _, id := range stays {
		if !isHeld(id) {
			k.t.Errorf("the match of %s is open, and the collector freed it: this test would not see one that is held", id)
		}
	}
	runtime.KeepAlive(k)
}

// assertList compares the open matches with want, as assertOpen does, and checks that the list they are kept in is
// shorter than twice their number, and empty when none is open.
func (k *matching) assertList(next uint64, want ...string) {
	k.t.Helper()
	k.assertOpen(next, want...)
	if got := k.places(); got > 0 && got >= 2*len(want) {
		k.t.Errorf("the list of the %d open matches has %d places, want fewer than two for each", len(want), got)
	}
}

// places is the length of the slice the key keeps its open matches in. It also counts the places at its front that
// released matches have left.
func (k *matching) places() int {
	k.t.Helper()
	list := reflect.ValueOf(&k.s).Elem().FieldByName("live")
	if !list.IsValid() {
		k.t.Fatal("pattern.State has no field live: this test reads the length of the list of open matches there")
	}
	return list.Len()
}

// The matches that stay are found again whichever ones leave: from the front, from behind an open one, or all of them.
// One that leaves from the front leaves its place behind, and nothing is moved. The places left behind stay fewer than
// the open matches: then the open ones move up, as they do when a match leaves from behind an open one.
func TestPatternListOfOpenMatches(t *testing.T) {
	t.Parallel()
	k := newMatching(t, readSend(sameX(1, 0)))
	k.unmade = []string{"r4 s1", "r5 s2"}
	k.send(arrival{readStream, "r1", 0, 1}, arrival{readStream, "r2", minute, 2}, arrival{readStream, "r3", 2 * minute, 3},
		arrival{readStream, "r4", 3 * minute, 4}, arrival{readStream, "r5", 4 * minute, 5})
	k.clockTo(5 * minute)
	k.assertList(6, "1: r1 -", "2: r2 -", "3: r3 -", "4: r4 -", "5: r5 -")
	before := k.places()
	k.clockTo(5*minute + 1) // r1 is out of time
	if got := k.places(); got != before {
		t.Errorf("the oldest of five matches left, and the list of them went from %d to %d places: the others were moved", before, got)
	}
	k.assertList(6, "2: r2 -", "3: r3 -", "4: r4 -", "5: r5 -")
	k.send(arrival{sendStream, "s1", 5*minute + 1, 4})
	k.clockTo(5*minute + 2) // the output of r4 cannot be made
	k.assertList(6, "2: r2 -", "3: r3 -", "5: r5 -")
	k.send(arrival{readStream, "r6", 5*minute + 2, 6})
	k.clockTo(5*minute + 3)
	k.assertList(7, "2: r2 -", "3: r3 -", "5: r5 -", "6: r6 -")
	k.clockTo(6*minute + 1) // r2 is out of time
	k.assertList(7, "3: r3 -", "5: r5 -", "6: r6 -")
	k.clockTo(7*minute + 1) // r3 is out of time: two places would be left, and two matches are open
	k.assertList(7, "5: r5 -", "6: r6 -")
	k.send(arrival{readStream, "r7", 7*minute + 1, 7}, arrival{sendStream, "s2", 7*minute + 2, 5})
	k.clockTo(7*minute + 3) // r7 starts, and the output of r5 cannot be made
	k.assertList(8, "6: r6 -", "7: r7 -")
	k.send(arrival{sendStream, "s3", 7*minute + 3, 7})
	k.clockTo(7*minute + 4) // r7 is complete and drops r6
	k.assertList(8)
	k.send(arrival{readStream, "r8", 8 * minute, 8}, arrival{sendStream, "s4", 9 * minute, 8})
	k.clockTo(10 * minute)
	k.assertList(9)
	k.assertAlerts(alert{"r7 s3", 7*minute + 1, 7*minute + 3}, alert{"r8 s4", 8 * minute, 9 * minute})
}

// An event that no open match takes costs no allocation, however many are open. A match costs three: the match, its
// captures and its timer. One of a single step has no timer, so it costs two.
func TestPatternAllocations(t *testing.T) { // not parallel: AllocsPerRun measures the whole process
	made := func(pattern.Match) bool { return true }
	const open = 50
	k := newMatching(t, readSend(sameX(1, 0)))
	for i := range int64(open) {
		k.p.OnEvent(&k.s, k.ck, k.event(arrival{readStream, "r", i, 1}), nil, made)
	}
	miss, start := k.event(arrival{sendStream, "s", open, 2}), k.event(arrival{readStream, "r", open, 1})
	refs := []uint64{0}

	pair := newMatching(t, readSend(nil))
	first, last := pair.event(arrival{readStream, "r", 0, 0}), pair.event(arrival{sendStream, "s", 1, 0})
	single := newMatching(t, sequence(minute, step(readStream, nil)))
	for _, c := range []struct {
		name string
		run  func()
		want float64
	}{
		{"an event that no open match takes", func() { k.p.OnEvent(&k.s, k.ck, miss, nil, made) }, 0},
		{"a start, and the oldest match runs out of time", func() {
			k.p.OnEvent(&k.s, k.ck, start, nil, made)
			refs[0]++
			k.p.OnDiscard(&k.s, k.ck, refs)
		}, 3},
		{"a start and its last event", func() {
			pair.p.OnEvent(&pair.s, pair.ck, first, nil, made)
			pair.p.OnEvent(&pair.s, pair.ck, last, nil, made)
		}, 3},
		{"a match of one step", func() { single.p.OnEvent(&single.s, single.ck, first, nil, made) }, 2},
	} {
		if got := testing.AllocsPerRun(200, c.run); got != c.want {
			t.Errorf("%s: %v allocations, want %v", c.name, got, c.want)
		}
	}
	if got := len(k.walked().open); got != open {
		t.Errorf("%d matches are open, want %d", got, open)
	}
}
