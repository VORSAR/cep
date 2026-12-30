package pattern

import (
	"errors"
	"fmt"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
)

// Program is one rule's pattern on one shard. It is not safe for concurrent use.
type Program struct {
	cfg   Config
	stats Stats

	// What one OnEvent works with. All of it is empty between two calls: see letGo.
	row     row
	ready   []*partial // the matches that got their last event in this call, in the order they started
	errored bool       // a condition has failed on this call's event
}

// New is the program of cfg, which has passed Check: a cfg that Check refuses is a programming fault and panics. So is
// one with an absence, which Check accepts: the program cannot wait for one, and it would alert where the absence
// should have stopped the match. The program keeps cfg's slices and expressions, so cfg is given to no other New.
func New(cfg Config) *Program {
	if err := Check(cfg); err != nil {
		panic(fmt.Sprintf("pattern: New: a config that Check refuses: %v", err)) //nolint:forbidigo,lll // PERMANENT reason="plan runs Check at deploy on the same config; one it refuses here is a programming fault" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S4.1a
	}
	if len(cfg.Absences) > 0 {
		panic("pattern: New: a config with an absence, which the program cannot wait for") //nolint:forbidigo,lll // PERMANENT reason="the program would alert without waiting for the absence, so a rule that has one must never reach it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S4.1a
	}
	return &Program{cfg: cfg}
}

var errNoSteps = errors.New("pattern: no Steps: a match needs at least one")

// Check says why cfg cannot run, or nil. Of several faults it reports the first in this order: no step; a number of
// slots that is not one for each step and each absence; a slot out of range; a slot used twice; no time for the match;
// no time for an absence; a condition that is not bool. A slot that nothing uses needs no check of its own: with the
// right number of slots, all in range and none used twice, none is left over. It cannot see which slots a condition
// reads, nor whether a stream exists: the caller answers for both.
func Check(cfg Config) error {
	if len(cfg.Steps) == 0 {
		return errNoSteps
	}
	parts := cfg.parts()
	if cfg.Slots != len(parts) {
		return fmt.Errorf("pattern: Slots is %d, want %d: one for each step and each absence", cfg.Slots, len(parts))
	}
	if err := checkSlots(parts); err != nil {
		return err
	}
	if cfg.Within <= 0 {
		return fmt.Errorf("pattern: Within is %d ms, want more than 0", cfg.Within)
	}
	for i, a := range cfg.Absences {
		if a.For <= 0 {
			return fmt.Errorf("pattern: Absences[%d].For is %d ms, want more than 0", i, a.For)
		}
	}
	return checkConditions(parts)
}

// part is what Check reads of a step and of an absence alike.
type part struct {
	name   string // its place in the Config, for the error
	slot   int
	filter expr.Expr
}

// parts are the steps and then the absences, each in the order of the Config.
func (cfg *Config) parts() []part {
	ps := make([]part, 0, len(cfg.Steps)+len(cfg.Absences))
	for i, s := range cfg.Steps {
		ps = append(ps, part{fmt.Sprintf("Steps[%d]", i), s.Slot, s.Filter})
	}
	for i, a := range cfg.Absences {
		ps = append(ps, part{fmt.Sprintf("Absences[%d]", i), a.Slot, a.Filter})
	}
	return ps
}

// checkSlots says whether the parts use each of the slots 0 to len(parts)-1 once.
func checkSlots(parts []part) error {
	for _, p := range parts {
		if p.slot < 0 || p.slot >= len(parts) {
			return fmt.Errorf("pattern: %s has slot %d, want 0 to %d", p.name, p.slot, len(parts)-1)
		}
	}
	users := make([]string, len(parts)) // by slot; "" while nothing uses it
	for _, p := range parts {
		if users[p.slot] != "" {
			return fmt.Errorf("pattern: %s has slot %d, which %s has too", p.name, p.slot, users[p.slot])
		}
		users[p.slot] = p.name
	}
	return nil
}

func checkConditions(parts []part) error {
	for _, p := range parts {
		if p.filter != nil && p.filter.Type() != event.TBool {
			return fmt.Errorf("pattern: %s.Filter has type %s, want bool", p.name, p.filter.Type())
		}
	}
	return nil
}
