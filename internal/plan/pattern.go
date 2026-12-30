package plan

import (
	"fmt"
	"slices"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/model"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/pattern"
	"github.com/vorsar/cep/internal/table"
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
	pr.NewBody = newPatternBody(spec, r.Name)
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
	if err := pattern.Check(cfg); err != nil {
		return pattern.Config{}, nil, err
	}
	b := &patternBody{sel: sel, target: s.output.target, tsIdx: s.output.tsIdx, buf: make([]event.Value, s.output.nattrs)}
	b.emit = emission{every: s.output.every, stats: &b.stats}
	return cfg, b, nil
}

// newPatternBody is the NewBody of rule name: each call compiles spec again, so no two bodies share an expression, a
// buffer or a program.
func newPatternBody(spec *patternSpec, name string) func(emit func(event.Event)) partition.Body {
	return func(emit func(event.Event)) partition.Body {
		cfg, b, err := spec.compile()
		if err != nil {
			panic(fmt.Sprintf("plan: rule %s: a pattern Build accepted failed to compile again: %v", name, err)) //nolint:forbidigo,lll // PERMANENT reason="a pattern Build accepted compiles again the same way; a failure is a programming fault" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S4.1a
		}
		b.prog = pattern.New(cfg)
		b.emit.emit = emit
		b.out = b.output
		return b
	}
}

// patternScope is what a pattern rule's expressions see. Each step and each absence has a slot, numbered from 0 in the
// order they are written, which is how the validator numbers them. A step's name stands for its slot; an absence has no
// name. A bare name reads the one element whose condition it stands in, and nothing in the select. A step that may have
// no event yet where the name stands is unknown there: the matcher would read a capture that does not exist.
type patternScope struct {
	app      *model.App
	schemas  []event.Schema // by slot
	absence  []bool         // by slot
	captures map[string]int // a step's name: its slot
	bare     int            // the slot a bare name reads, or noSlot
	last     int            // the last slot a step's name may read
}

// noSlot is where a bare name of a pattern's select reads: nowhere.
const noSlot = -1

// newPatternScope is the scope of a pattern of app that has no element yet; no name resolves in it.
func newPatternScope(app *model.App) *patternScope {
	return &patternScope{app: app, captures: map[string]int{}, bare: noSlot, last: noSlot}
}

// addStep gives the next slot to the step name, whose events have the schema sch.
func (s *patternScope) addStep(name string, sch event.Schema) error {
	if _, taken := s.captures[name]; taken {
		return fmt.Errorf("two steps are named %s (E-PAT-006; Build is given only a checked model)", name)
	}
	s.captures[name] = len(s.schemas)
	s.schemas, s.absence = append(s.schemas, sch), append(s.absence, false)
	return nil
}

// addAbsence gives the next slot to an absence, whose events have the schema sch.
func (s *patternScope) addAbsence(sch event.Schema) {
	s.schemas, s.absence = append(s.schemas, sch), append(s.absence, true)
}

// at is the same scope for the condition of the element in slot, or for the select when slot is noSlot. A step's
// condition is judged on its own event, so it reads that step and those before it. An absence's is judged from the
// first step's event on, so of the steps it reads the first alone. The select reads a whole match.
func (s *patternScope) at(slot int) *patternScope {
	cp := *s
	cp.bare = slot
	switch {
	case slot == noSlot:
		cp.last = len(s.schemas) - 1
	case s.absence[slot]:
		cp.last = 0
	default:
		cp.last = slot
	}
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
	return slot, ok && slot <= s.last
}

func (s *patternScope) Schema(slot int) event.Schema { return s.schemas[slot] }

func (s *patternScope) Bare() (int, bool) { return s.bare, s.bare >= 0 }

func (s *patternScope) Table(name string) (int, event.Type, bool) {
	return (&scope{app: s.app}).Table(name)
}

// patternState is what one key holds of a pattern rule: its open matches and the rate limit's mark. The timers it
// implies are those of the matches.
type patternState struct {
	pattern.State
	anchor Anchor
}

// Walk yields the parts of the open matches, then the mark once it is set.
func (s *patternState) Walk(fn func(component, key string, state any)) {
	s.State.Walk(fn)
	if s.anchor.Set {
		fn("anchor", "", s.anchor.At)
	}
}

// matchRow is what a select reads: every slot is an event the completed match captured. The program's conditions take
// their tables through it too, and nothing else.
type matchRow struct {
	caps   []event.Event   // by slot; the program's own, lent for the length of one output
	tables *table.Snapshot // of the event that completed the match, or of the advance that fired its timer
}

func (r *matchRow) Value(slot, attr int) event.Value { return r.caps[slot].Values[attr] }
func (r *matchRow) Invisibles(slot int) bool         { return r.caps[slot].Invisibles }
func (r *matchRow) Event(slot int) event.Event       { return r.caps[slot] }
func (r *matchRow) Table(id int) *table.Version      { return r.tables.Table(id) }

// patternBody is a pattern rule on one shard: its program matches, and output makes the event of each match. Between
// two calls it holds nothing of a key, an event or a match. It hands every discard to the program and so does not embed
// partition.TimerFree, whose empty OnDiscard would keep matches open after their time.
type patternBody struct {
	prog   *pattern.Program
	sel    []proj
	target int
	tsIdx  int // the target's ts attribute, or -1
	emit   emission
	buf    []event.Value // the values of the output being made, reused: an emitted output gets its own copy
	row    matchRow
	cur    *patternState // the state of the key being handled; nil between calls
	stats  Stats         // Suppressed and FailedOutputs; the program counts the rest
	out    pattern.Out   // output, bound once: a method value made for each event could cost an allocation each time
}

var (
	_ partition.Body    = (*patternBody)(nil)
	_ partition.OpState = (*patternState)(nil)
	_ Counted           = (*patternBody)(nil)
)

// Stats are the counts of the outputs and of the matching.
func (b *patternBody) Stats() Stats { return withMatching(b.stats, b.prog.Stats()) }

// withMatching is outputs with the counts that a program keeps itself put in.
func withMatching(outputs Stats, matching pattern.Stats) Stats {
	outputs.Errored = matching.Errored
	outputs.MatchesHigh = matching.MatchesHigh
	outputs.MatchesSkipped = matching.MatchesSkipped
	return outputs
}

func (b *patternBody) NewState(*partition.Instance) partition.OpState {
	return &patternState{State: b.prog.NewState()}
}

// OnEvent hands a released event to the program. The conditions it evaluates, and the outputs of the matches it
// completes, read their tables as they were when the event was ingested.
func (b *patternBody) OnEvent(in *partition.Instance, e event.Event) {
	s := b.hold(in, e.Tables)
	defer b.release()
	b.prog.OnEvent(&s.State, in.Clock, e, &b.row, b.out)
}

// OnTimers hands a group of the key's timers to the program. An output they complete reads tables, which can be newer
// than those of any event of its match.
func (b *patternBody) OnTimers(in *partition.Instance, fires []partition.Timer, tables any) {
	s := b.hold(in, tables)
	defer b.release()
	b.prog.OnTimers(&s.State, in.Clock, fires, b.out)
}

// OnDiscard hands the matches whose time has passed to the program. None of them has an output.
func (b *patternBody) OnDiscard(in *partition.Instance, refs []uint64) {
	b.prog.OnDiscard(&in.Op.(*patternState).State, in.Clock, refs)
}

// OnPurge does nothing: an output already emitted is never taken back.
func (b *patternBody) OnPurge(*partition.Instance) {}

// hold keeps, for one call of the program, the key's state and the tables its outputs read.
func (b *patternBody) hold(in *partition.Instance, tables any) *patternState {
	b.cur = in.Op.(*patternState)
	b.row.tables, _ = tables.(*table.Snapshot)
	return b.cur
}

// release lets go of what hold kept; deferred, so that a panic leaves nothing of one key to the next.
func (b *patternBody) release() { b.cur, b.row = nil, matchRow{} }

// output makes the event of match m and emits it through the rate limit; it is the program's pattern.Out. The event is
// dated at the match's end and counts with the limit at that same time, which the rule's clock has passed, and not with
// how far the match's last event reaches (partition.Instance.Reached), as a plain rule's does. false: a select item
// could not be evaluated, so the match is lost, and the limit's mark stays where it was. true: the event was made,
// whether or not the limit held it back.
func (b *patternBody) output(m pattern.Match) bool {
	b.row.caps = m.Captures
	defer b.dropMatch()
	if err := projectInto(b.sel, &b.row, b.buf); err != nil {
		b.stats.FailedOutputs++
		return false
	}
	if b.tsIdx >= 0 {
		b.buf[b.tsIdx] = event.Value{Kind: event.TTimestamp, T: m.End}
	}
	b.emit.out(&b.cur.anchor, m.End, event.Event{StreamID: b.target, Ts: m.End, Values: b.buf})
	return true
}

// dropMatch lets go of a match's captures and of the values made from them, a failed output's included.
func (b *patternBody) dropMatch() {
	b.row.caps = nil
	clear(b.buf)
}
