package plan

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/model"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/table"
)

// scope is what a plain body's expressions see: slot 0 is the source event; the app's tables by id.
type scope struct {
	app    *model.App
	schema event.Schema
}

func (s *scope) Attr(qualifier, name string) (int, int, event.Type, bool) {
	if qualifier != "" {
		return 0, 0, event.TInvalid, false
	}
	for i := range s.schema.NumAttrs() {
		if a := s.schema.Attr(i); a.Name == name {
			return 0, i, a.Type, true
		}
	}
	return 0, 0, event.TInvalid, false
}

func (s *scope) Capture(string) (int, bool) { return 0, false }

func (s *scope) Schema(int) event.Schema { return s.schema }

func (s *scope) Bare() (int, bool) { return 0, true }

func (s *scope) Table(name string) (int, event.Type, bool) {
	for id, t := range s.app.Tables {
		if t.Name != name || len(t.PrimaryKey) != 1 {
			continue
		}
		for _, a := range t.Attrs {
			if a.Name == t.PrimaryKey[0] {
				return id, a.Type, true
			}
		}
	}
	return 0, event.TInvalid, false
}

// bodySpec is a plain rule's operator chain before compiling: filter, projection, emission. A pattern uses its last two
// parts and has a scope of its own (patternSpec), so its bodySpec is never compiled as a whole.
type bodySpec struct {
	filter model.Expr // Kind "": none
	sel    []projSpec
	target int
	nattrs int
	tsIdx  int   // the target's ts attribute, or -1
	every  int64 // output first every D, ms; 0: none
	scope  *scope
}

type projSpec struct {
	idx   int
	node  model.Expr
	widen bool // the target attribute is a float: an int widens
}

// project binds each attribute of the target schema out, in its order, to its select item among items; the ts
// attribute takes the event's time instead.
func (s *bodySpec) project(out event.Schema, items []model.SelectItem) error {
	s.nattrs = out.NumAttrs()
	for i := range out.NumAttrs() {
		a := out.Attr(i)
		if a.Name == "ts" {
			s.tsIdx = i
			continue
		}
		item := selectExprBoundTo(items, a.Name)
		if item == nil {
			return fmt.Errorf("%s.%s is bound by no select item (Build is given only a checked model)", out.Stream(),
				a.Name)
		}
		s.sel = append(s.sel, projSpec{idx: i, node: *item, widen: a.Type == event.TFloat})
	}
	return nil
}

// compile builds a body with its own expression trees; a construct this release cannot run is ErrUnsupported.
func (s *bodySpec) compile() (*body, error) {
	b := &body{target: s.target, nattrs: s.nattrs, tsIdx: s.tsIdx}
	b.emit = emission{every: s.every, stats: &b.stats}
	if s.filter.Kind != "" {
		f, err := buildRunnable(s.filter, s.scope)
		if err != nil {
			return nil, err
		}
		b.filter = f
	}
	sel, err := compileItems(s.sel, s.scope)
	if err != nil {
		return nil, err
	}
	b.sel = sel
	return b, nil
}

// buildRunnable compiles n over sc; a construct this release cannot run is ErrUnsupported by name.
func buildRunnable(n model.Expr, sc expr.Scope) (expr.Expr, error) {
	e, err := expr.BuildRunnable(n, sc)
	if nr, ok := errors.AsType[*expr.NotRunnableError](err); ok {
		return nil, fmt.Errorf("%s: %w", nr.What, ErrUnsupported)
	}
	return e, err
}

// compileItems compiles the select items over sc, each body its own trees.
func compileItems(items []projSpec, sc expr.Scope) ([]proj, error) {
	var sel []proj
	for _, ps := range items {
		e, err := buildRunnable(ps.node, sc)
		if err != nil {
			return nil, err
		}
		sel = append(sel, proj{idx: ps.idx, e: e, widen: ps.widen})
	}
	return sel, nil
}

// Anchor is a rate limit's per-key mark (SEMANTICS §8): the time its last emitted output counted with. It lives in the
// body's OpState (ADR-0006 §2), so a purge or a reset clears it with the state.
type Anchor struct {
	At  int64
	Set bool
}

// state is a plain body's per-key state: its anchor only.
type state struct {
	partition.NoTimers
	anchor Anchor
}

func (s *state) Walk(fn func(component, key string, state any)) {
	if s.anchor.Set {
		fn("anchor", "", s.anchor.At)
	}
}

type proj struct {
	idx   int
	e     expr.Expr
	widen bool
}

// row is the body's one long-lived expr.Row, passed by pointer so evaluation boxes nothing.
type row struct {
	ev     event.Event
	tables *table.Snapshot
}

func (r *row) Value(_, attr int) event.Value { return r.ev.Values[attr] }
func (r *row) Invisibles(int) bool           { return r.ev.Invisibles }
func (r *row) Event(int) event.Event         { return r.ev }
func (r *row) Table(id int) *table.Version   { return r.tables.Table(id) }

// body is a plain rule on one shard: filter, project, then the emission stage.
type body struct {
	partition.TimerFree
	filter expr.Expr // nil: every event passes
	sel    []proj
	target int
	nattrs int
	tsIdx  int
	emit   emission
	row    row
	buf    []event.Value // the projection, reused: copied only when the output is emitted
	stats  Stats
}

func (b *body) Stats() Stats { return b.stats }

func (b *body) NewState(*partition.Instance) partition.OpState { return &state{} }

// OnEvent filters, projects and emits through the rate limit; an expression error drops the event for this rule
// only, counted.
func (b *body) OnEvent(in *partition.Instance, e event.Event) {
	b.row.ev = e
	b.row.tables, _ = e.Tables.(*table.Snapshot)
	defer func() { b.row = row{} }() // hold nothing of the event between calls
	if !b.passes() {
		return
	}
	if len(b.buf) != b.nattrs {
		b.buf = make([]event.Value, b.nattrs)
	}
	vals := b.buf
	defer clear(vals) // hold nothing of the event between calls
	if !b.project(vals) {
		return
	}
	if b.tsIdx >= 0 {
		vals[b.tsIdx] = event.Value{Kind: event.TTimestamp, T: e.Ts}
	}
	b.emit.out(&in.Op.(*state).anchor, in.Reached, event.Event{StreamID: b.target, Ts: e.Ts, Values: vals})
}

// passes is OnEvent's filter over b.row: every event passes a rule with no filter; an expression error fails it,
// counted (the event is dropped for this rule only), and so does a null or false result.
func (b *body) passes() bool {
	if b.filter != nil {
		v, err := b.filter.Eval(&b.row)
		if err != nil {
			b.stats.Errored++
			return false
		}
		if v.Null || !v.B {
			return false
		}
	}
	return true
}

// project is OnEvent's select over b.row into vals. An expression error fails it. The event passed the filter, so an
// output was due: it counts as a failed output, and as an event dropped for this rule only.
func (b *body) project(vals []event.Value) bool {
	if err := projectInto(b.sel, &b.row, vals); err != nil {
		b.stats.Errored++
		b.stats.FailedOutputs++
		return false
	}
	return true
}

// projectInto evaluates sel over row into vals, an int widened to a float where the item says so. An expression error
// stops it: the items before it are written, and the caller counts it.
func projectInto(sel []proj, row expr.Row, vals []event.Value) error {
	for _, p := range sel {
		v, err := p.e.Eval(row)
		if err != nil {
			return err
		}
		if p.widen && v.Kind == event.TInt {
			v = event.Value{Kind: event.TFloat, F: float64(v.I), Null: v.Null}
		}
		vals[p.idx] = v
	}
	return nil
}

// emission is the last stage of a rule's body, one per body: the rate limit (SEMANTICS §8), then the output's own copy
// of its values.
type emission struct {
	every int64 // output first every D, ms; 0: none
	emit  func(event.Event)
	stats *Stats // the owning body's own, set when the body is made: never nil
}

// out emits e or suppresses it. at is the time e counts with: with D > 0, an output with at <= At + D (saturating; ties
// included) is suppressed and counted; otherwise it is emitted and the anchor moves to at. A plain rule passes how far
// its event reaches (partition.Instance.Reached), so an event dated ahead of its arrival neither gets past an interval
// by its date nor starts one there, which would silence its key until that date. A rule that completes later than its
// events, as a pattern does, passes the time of completion. e keeps its own Ts either way. e.Values is the body's
// projection buffer: an emitted output gets its own copy, so a suppressed one allocates nothing.
func (s *emission) out(a *Anchor, at int64, e event.Event) {
	if s.every > 0 {
		if a.Set && at <= addSat(a.At, s.every) {
			s.stats.Suppressed++
			return
		}
		a.At, a.Set = at, true
	}
	e.Values = slices.Clone(e.Values)
	s.emit(e)
}

// addSat is a + b for b >= 0, saturating at MaxInt64.
func addSat(a, b int64) int64 {
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}
