package plan

import (
	"fmt"
	"slices"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/model"
	"github.com/vorsar/cep/internal/pattern"
)

// patternRule describes a rule with a pattern body. Whatever is wrong with it is an error here, before any shard has a
// body of it.
func patternRule(app *model.App, p *App, ids map[string]int, r *model.Rule) (Rule, error) {
	if err := refuseUnbuilt(r.Body.Pattern.Elements); err != nil {
		return Rule{}, err
	}
	spec, err := newPatternSpec(app, p, ids, r)
	if err != nil {
		return Rule{}, err
	}
	if _, _, err := spec.compile(); err != nil { // fail at deploy, not per event
		return Rule{}, err
	}
	// a pattern's events wait in the rule's clock and are matched in the order of their dates
	pr := Rule{Name: r.Name, Target: spec.output.target, OnArrival: false}
	if err := pr.key(p.Streams, spec.sources(), &r.Partition); err != nil {
		return Rule{}, err
	}
	return pr, nil
}

// refuseUnbuilt refuses the elements this release cannot match yet, by name: a group of steps that may come in any
// order before a timed absence, whichever is written first.
func refuseUnbuilt(elements []model.PatternElement) error {
	for _, unbuilt := range []struct {
		kind model.ElementKind
		name string
	}{{model.ElemPair, "a logical and group"}, {model.ElemAbsence, "a timed absence"}} {
		if slices.ContainsFunc(elements, func(el model.PatternElement) bool { return el.Kind == unbuilt.kind }) {
			return fmt.Errorf("%s: %w", unbuilt.name, ErrUnsupported)
		}
	}
	return nil
}

// patternSpec is what Build keeps of a pattern rule: the model's nodes and the resolved ids. It holds no compiled
// expression and is not changed after Build makes it, so every body can be compiled from it anew.
type patternSpec struct {
	elements []elementSpec // by slot, which is the order they are written in
	within   int64         // ms
	once     bool
	output   bodySpec // the target, the select and the rate limit; a pattern sets neither its filter nor its scope
	scope    *patternScope
}

// elementSpec is a step or an absence before compiling.
type elementSpec struct {
	stream  int        // the id of the stream it reads
	filter  model.Expr // Kind "": every event of the stream
	absence bool
	forMs   int64 // an absence's time
}

// newPatternSpec resolves the names of rule r, whose elements hold no group; p has the app's streams and ids their
// numbers.
func newPatternSpec(app *model.App, p *App, ids map[string]int, r *model.Rule) (*patternSpec, error) {
	target, ok := ids[r.InsertInto]
	if !ok {
		return nil, fmt.Errorf("unknown stream %s (Build is given only a checked model)", r.InsertInto)
	}
	body := &r.Body.Pattern
	s := &patternSpec{
		within: body.Within.Ms, once: body.Restart == "once",
		output: bodySpec{target: target, tsIdx: -1, every: r.OutputFirstEvery.Ms},
		scope:  newPatternScope(app),
	}
	for i := range body.Elements {
		if err := s.add(p, ids, &body.Elements[i]); err != nil {
			return nil, err
		}
	}
	if err := s.output.project(p.Streams[target].Schema, r.Select); err != nil {
		return nil, err
	}
	return s, nil
}

// add gives the next slot to a step or an absence.
func (s *patternSpec) add(p *App, ids map[string]int, el *model.PatternElement) error {
	absence, source := el.Kind == model.ElemAbsence, &el.Absence
	if !absence {
		source = &el.Steps[0].Source
	}
	id, ok := ids[source.Stream]
	if !ok {
		return fmt.Errorf("unknown stream %s (Build is given only a checked model)", source.Stream)
	}
	if absence {
		s.scope.addAbsence(p.Streams[id].Schema)
	} else if err := s.scope.addStep(el.Steps[0].Name, p.Streams[id].Schema); err != nil {
		return err
	}
	s.elements = append(s.elements, elementSpec{stream: id, filter: source.Filter, absence: absence, forMs: el.For.Ms})
	return nil
}

// sources is the stream each element reads, in written order.
func (s *patternSpec) sources() []int {
	ids := make([]int, len(s.elements))
	for slot, el := range s.elements {
		ids[slot] = el.stream
	}
	return ids
}

// compile builds, for one body, the matcher's configuration and the body itself, each with expression trees of its own.
// A construct this release cannot run is ErrUnsupported; what no matcher can run is pattern.Check's error.
func (s *patternSpec) compile() (pattern.Config, *patternBody, error) {
	cfg := pattern.Config{Within: s.within, Once: s.once, Slots: len(s.elements)}
	for slot, el := range s.elements {
		var filter expr.Expr // nil: every event of the stream
		if el.filter.Kind != "" {
			var err error
			if filter, err = buildRunnable(el.filter, s.scope.at(slot)); err != nil {
				return pattern.Config{}, nil, err
			}
		}
		if el.absence {
			cfg.Absences = append(cfg.Absences, pattern.Absence{Stream: el.stream, Slot: slot, Filter: filter, For: el.forMs})
		} else {
			cfg.Steps = append(cfg.Steps, pattern.Step{Stream: el.stream, Slot: slot, Filter: filter})
		}
	}
	sel, err := compileItems(s.output.sel, s.scope.at(noSlot))
	if err != nil {
		return pattern.Config{}, nil, err
	}
	b := &patternBody{sel: sel}
	if err := pattern.Check(cfg); err != nil {
		return pattern.Config{}, nil, err
	}
	return cfg, b, nil
}

// patternBody is a pattern rule on one shard. It makes no output yet.
type patternBody struct {
	sel []proj
}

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
