package pattern_test

// What Check refuses and in which order, that New refuses the same, and that a program made by New holds, counts and
// reports nothing while no matching rule is built. Every message is written by hand.

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/pattern"
)

// condition is a compiled expression of the given type. A yes/no one is always true.
type condition event.Type

func (c condition) Type() event.Type { return event.Type(c) }

func (c condition) Eval(expr.Row) (event.Value, error) {
	if c.Type() != event.TBool {
		return event.Value{}, errors.New("not a yes/no condition")
	}
	return event.Value{Kind: event.TBool, B: true}, nil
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
			{Stream: sendStream, Slot: 1, Filter: condition(event.TBool)},
		},
		Absences: []pattern.Absence{
			{Stream: approvalStream, Slot: 2, Filter: condition(event.TBool), For: 3 * minute},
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
		{"a step with a string condition", func(cfg *pattern.Config) { cfg.Steps[1].Filter = condition(event.TString) },
			"pattern: Steps[1].Filter has type string, want bool"},
		{"a first step with a string condition", func(cfg *pattern.Config) { cfg.Steps[0].Filter = condition(event.TString) },
			"pattern: Steps[0].Filter has type string, want bool"},
		{"a second absence with the slot of the first", func(cfg *pattern.Config) { addAbsence(cfg, 2, minute, nil) },
			"pattern: Absences[1] has slot 2, which Absences[0] has too"},
		{"no time for the second absence", func(cfg *pattern.Config) { addAbsence(cfg, 3, 0, nil) },
			"pattern: Absences[1].For is 0 ms, want more than 0"},
		{"a second absence with an int condition",
			func(cfg *pattern.Config) { addAbsence(cfg, 3, minute, condition(event.TInt)) },
			"pattern: Absences[1].Filter has type int, want bool"},
		{"an absence with an int condition", func(cfg *pattern.Config) { cfg.Absences[0].Filter = condition(event.TInt) },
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
		Absences: []pattern.Absence{{Stream: approvalStream, Slot: 5, Filter: condition(event.TInt)}},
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
	pattern.New(readThenSend()) // a good configuration does not panic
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

// A program without matching rules takes a read and a send that would complete a match, and nothing comes of them: no
// output, no timer, no entry of the state, no count. A timer is a fault then, since the program scheduled none.
func TestAProgramWithoutRules(t *testing.T) {
	t.Parallel()
	cfg := readThenSend()
	cfg.Absences, cfg.Slots = nil, 2
	p := pattern.New(cfg)
	s := p.NewState()
	ck := clock.NewRuleClock([]int{readStream, sendStream}).NewInstance()
	out := func(m pattern.Match) bool {
		t.Errorf("an output from %d to %d, want none", m.Start, m.End)
		return true
	}

	p.OnEvent(&s, ck, event.Event{StreamID: readStream, Ts: 0, Seq: 1}, nil, out)
	p.OnEvent(&s, ck, event.Event{StreamID: sendStream, Ts: minute, Seq: 2}, nil, out)
	p.OnDiscard(&s, ck, []uint64{1})

	if got := ck.Timers(nil); len(got) != 0 {
		t.Errorf("the key's clock holds the timers %v, want none", got)
	}
	others := []clock.Timer{{Due: minute, Kind: clock.TTLPurge, Ref: 7}}
	if got := s.Timers(slices.Clone(others)); !slices.Equal(got, others) {
		t.Errorf("Timers gave %v, want the %v it was handed", got, others)
	}
	s.Walk(func(component, key string, state any) {
		t.Errorf("Walk gave the entry (%q, %q, %v), want none", component, key, state)
	})
	if got := p.Stats(); got != (pattern.Stats{}) {
		t.Errorf("Stats gave %+v, want zeros", got)
	}
	assertPanics(t, "OnTimers", "a timer reached a program that schedules none", func() {
		p.OnTimers(&s, ck, []clock.Timer{{Due: minute, Kind: clock.Completion, Ref: 1}}, out)
	})
}
