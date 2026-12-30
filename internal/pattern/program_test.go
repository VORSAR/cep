package pattern_test

// What Check refuses and in which order, that New refuses the same, and what a program made by New does with the events
// and timers of its keys. Every message, alert, timer and count is written by hand, from the rules of the language.

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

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
	t      *testing.T
	p      *pattern.Program
	s      pattern.State
	rc     *clock.RuleClock
	ck     *clock.Instance
	seq    uint64
	tables expr.Row
	unmade []string // the captures of the matches whose output cannot be made
	alerts []alert
	failed []alert // the matches whose output could not be made
}

func newMatching(t *testing.T, cfg pattern.Config) *matching {
	t.Helper()
	p := pattern.New(cfg)
	rc := clock.NewRuleClock([]int{readStream, sendStream, approvalStream})
	return &matching{t: t, p: p, s: p.NewState(), rc: rc, ck: rc.NewInstance()}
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

// clockTo moves every stream, and with them the rule's clock, to ms and walks: what lies before ms happens.
func (k *matching) clockTo(ms int64) {
	k.t.Helper()
	for _, stream := range []int{readStream, sendStream, approvalStream} {
		k.rc.ApplyAdvance(clock.WMAdvance{StreamID: stream, Contribution: ms, Moved: true})
	}
	k.rc.Advance(clock.Callbacks{
		OnEvent:   func(_ *clock.Instance, e event.Event) { k.p.OnEvent(&k.s, k.ck, e, k.tables, k.out) },
		OnTimers:  func(_ *clock.Instance, fires []clock.Timer) { k.p.OnTimers(&k.s, k.ck, fires, k.out) },
		OnDiscard: func(_ *clock.Instance, refs []uint64) { k.p.OnDiscard(&k.s, k.ck, refs) },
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
// match it failed for stays open.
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
}
