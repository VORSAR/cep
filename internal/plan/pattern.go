package plan

import (
	"fmt"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/model"
)

// patternScope is what a pattern rule's expressions see. Each step and each absence has a slot, numbered from 0 in the
// order they are written, which is how the validator numbers them. A step's name stands for its slot; an absence has no
// name. A bare name reads the one element whose condition it stands in, and nothing in the select.
type patternScope struct {
	app      *model.App
	schemas  []event.Schema // by slot
	captures map[string]int // a step's name: its slot
	bare     int            // the slot a bare name reads, or noSlot
}

// noSlot is where a bare name of a pattern's select reads: nowhere.
const noSlot = -1

// newPatternScope is the scope of a pattern of app that has no element yet; no bare name resolves in it.
func newPatternScope(app *model.App) *patternScope {
	return &patternScope{app: app, captures: map[string]int{}, bare: noSlot}
}

// addStep gives the next slot to the step name, whose events have the schema sch.
func (s *patternScope) addStep(name string, sch event.Schema) error {
	if _, taken := s.captures[name]; taken {
		return fmt.Errorf("two steps are named %s (E-PAT-006; Build is given only a checked model)", name)
	}
	s.captures[name] = len(s.schemas)
	s.schemas = append(s.schemas, sch)
	return nil
}

// addAbsence gives the next slot to an absence, whose events have the schema sch.
func (s *patternScope) addAbsence(sch event.Schema) { s.schemas = append(s.schemas, sch) }

// at is the same scope with bare names reading slot, or nothing for noSlot.
func (s *patternScope) at(slot int) *patternScope {
	cp := *s
	cp.bare = slot
	return &cp
}

func (s *patternScope) Attr(qualifier, name string) (int, int, event.Type, bool) {
	slot, ok := s.Bare()
	if qualifier != "" {
		slot, ok = s.Capture(qualifier)
	}
	if !ok {
		return 0, 0, event.TInvalid, false
	}
	_, i, typ, known := (&scope{schema: s.schemas[slot]}).Attr("", name)
	return slot, i, typ, known
}

func (s *patternScope) Capture(name string) (int, bool) {
	slot, ok := s.captures[name]
	return slot, ok
}

func (s *patternScope) Schema(slot int) event.Schema { return s.schemas[slot] }

func (s *patternScope) Bare() (int, bool) { return s.bare, s.bare >= 0 }

func (s *patternScope) Table(name string) (int, event.Type, bool) {
	return (&scope{app: s.app}).Table(name)
}
