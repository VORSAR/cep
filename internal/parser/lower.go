package parser

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/model"
)

// lowerError is a problem found while turning the tree into the model: a literal the model cannot hold.
type lowerError struct {
	code string
	pos  Position
	msg  string
}

type lowerer struct {
	err   *lowerError
	parts int // the parts counted so far of the expression at hand (wholeExpr)
}

func (l *lowerer) fail(code string, pos Position, format string, args ...any) {
	if l.err == nil {
		l.err = &lowerError{code: code, pos: pos, msg: fmt.Sprintf(format, args...)}
	}
}

// lower turns the parse tree into the model (ADR-0002 §6): plain data, with each node's source position in the
// model's Pos fields for diagnostics.
func lower(p *Program) (*model.App, *lowerError) {
	l := &lowerer{}
	app := &model.App{
		Language: p.Pragma.Value, LanguagePos: modelPos(p.Pragma.Pos),
		Params: []model.Param{}, Streams: []model.Stream{}, Tables: []model.Table{}, Rules: []model.Rule{},
	}
	for _, s := range p.Statements {
		switch {
		case s.Param != nil:
			app.Params = append(app.Params, model.Param{
				Name: unquoteName(s.Param.Name), Type: attrType(s.Param.Type), Default: l.signedLiteral(s.Param.Default),
				Pos: modelPos(s.Param.Pos),
			})
		case s.Stream != nil:
			app.Streams = append(app.Streams, l.stream(s.Stream))
		case s.Table != nil:
			t := model.Table{Name: unquoteName(s.Table.Name), Attrs: l.attrs(s.Table.Attrs), PrimaryKey: []string{},
				Pos: modelPos(s.Table.Pos)}
			for _, k := range s.Table.Cols {
				t.PrimaryKey = append(t.PrimaryKey, unquoteName(k))
			}
			app.Tables = append(app.Tables, t)
		case s.Rule != nil:
			app.Rules = append(app.Rules, l.rule(s.Rule))
		}
	}
	return app, l.err
}

var attrTypeByName = map[string]event.Type{
	"string": event.TString, "int": event.TInt, "float": event.TFloat, "bool": event.TBool,
	"timestamp": event.TTimestamp, "duration": event.TDuration, "object": event.TObject,
}

func attrType(s string) event.Type { return attrTypeByName[s] }

// modelPos is a parse position as the model's: line and column in runes, both 1-based.
func modelPos(p Position) model.Pos { return model.Pos{Line: p.Line, Col: p.Column} }

// unquoteName strips a backticked name's quotes; a plain identifier is itself.
func unquoteName(s string) string {
	return strings.TrimSuffix(strings.TrimPrefix(s, "`"), "`")
}

func paramName(ref string) string {
	return strings.TrimSuffix(strings.TrimPrefix(ref, "${"), "}")
}

func (l *lowerer) attrs(in []*Attr) []model.Attr {
	out := []model.Attr{}
	for _, a := range in {
		out = append(out, model.Attr{Name: unquoteName(a.Name), Type: attrType(a.Type), Optional: a.Optional,
			Pos: modelPos(a.Pos)})
	}
	return out
}

func (l *lowerer) stream(s *StreamDecl) model.Stream {
	out := model.Stream{
		Annotations: []model.Annotation{}, Name: unquoteName(s.Name), Attrs: l.attrs(s.Attrs),
		Time: model.TimeClause{Kind: model.TimeNone}, Pos: modelPos(s.Pos),
	}
	for _, a := range s.Annotations {
		out.Annotations = append(out.Annotations, l.annotation(a))
	}
	if t := s.Time; t != nil {
		out.Time.Pos = modelPos(t.Pos)
		switch {
		case t.Arrival:
			out.Time.Kind = model.TimeArrival
		case t.Bounded != nil:
			out.Time.Kind, out.Time.Attr, out.Time.Bound = model.TimeBounded, unquoteName(t.Attr.Value), l.duration(t.Bounded)
		default:
			out.Time.Kind, out.Time.Attr = model.TimeAscending, unquoteName(t.Attr.Value)
		}
		if t.Attr != nil {
			out.Time.AttrPos = modelPos(t.Attr.Pos)
		}
		if t.Idle != nil {
			out.Time.IdleAfter, out.Time.IdlePos = l.duration(t.Idle.D), modelPos(t.Idle.D.Parts[0].Pos)
		}
	}
	return out
}

func (l *lowerer) annotation(a *Annotation) model.Annotation {
	out := model.Annotation{Name: unquoteName(a.Name), Items: []model.AnnotationItem{}, Pos: modelPos(a.Pos)}
	for _, it := range a.Items {
		item := model.AnnotationItem{Nested: []model.Annotation{}, Pos: modelPos(it.Pos)}
		switch {
		case it.Nested != nil:
			item.Nested = append(item.Nested, l.annotation(it.Nested))
		case it.Param != nil:
			item.Key, item.Value = unquoteName(it.Key), model.Literal{Kind: model.LitParam, Param: paramName(it.Param.Value)}
			item.ValuePos = modelPos(it.Param.Pos)
		default:
			item.Key, item.Value, item.ValuePos = unquoteName(it.Key), l.literal(it.Value), modelPos(it.Value.Pos)
		}
		out.Items = append(out.Items, item)
	}
	return out
}

func (l *lowerer) rule(r *RuleDecl) model.Rule {
	out := model.Rule{
		Name:          unquoteName(r.Name),
		Intent:        l.str(r.Intent.Value, r.Intent.Pos),
		Partition:     model.Partition{Keys: []model.PartitionKey{}},
		Expects:       []model.Expect{},
		Todos:         []string{},
		Select:        []model.SelectItem{},
		InsertInto:    unquoteName(r.InsertInto.Value),
		Pos:           modelPos(r.Pos),
		SelectPos:     modelPos(r.Select.Pos),
		InsertIntoPos: modelPos(r.InsertInto.Pos),
		TodoPos:       []model.Pos{},
	}
	if p := r.Partition; p != nil {
		out.Partition.Pos = modelPos(p.Pos)
		for _, k := range p.Keys {
			key := model.PartitionKey{Stream: unquoteName(k.Stream.Value), Pos: modelPos(k.Pos),
				StreamPos: modelPos(k.Stream.Pos)}
			if k.Group != nil {
				key.Grouped = true
				for _, a := range k.Group.Attrs {
					key.Attrs = append(key.Attrs, model.KeyAttr{Name: unquoteName(a.Value), Pos: modelPos(a.Pos)})
				}
			} else {
				key.Attrs = []model.KeyAttr{{Name: unquoteName(k.Attr.Value), Pos: modelPos(k.Attr.Pos)}}
			}
			out.Partition.Keys = append(out.Partition.Keys, key)
		}
		out.Partition.TTL = l.durationOrParam(p.TTL)
	}
	out.Body = l.body(r.Body)
	for _, e := range r.Extras {
		if e.Expect != nil {
			out.Expects = append(out.Expects, l.expect(e.Expect, e.Pos))
		} else {
			out.Todos = append(out.Todos, l.str(e.Todo.Value, e.Todo.Pos))
			out.TodoPos = append(out.TodoPos, modelPos(e.Pos))
		}
	}
	for _, s := range r.Select.Items {
		out.Select = append(out.Select, model.SelectItem{Expr: l.wholeExpr(s.Expr), As: unquoteName(s.As),
			Pos: modelPos(s.Pos)})
	}
	if r.Rate != nil {
		out.OutputFirstEvery = l.durationOrParam(r.Rate.Every)
	}
	return out
}

func (l *lowerer) body(b *Body) model.Body {
	switch {
	case b.Pattern != nil:
		return model.Body{Kind: model.BodyPattern, Pattern: l.pattern(b.Pattern), Pos: modelPos(b.Pos)}
	case b.Window != nil:
		w := model.Window{Source: l.source(b.Source), LateEvents: l.late(b.Late), EmitPos: modelPos(b.Emit.Pos)}
		switch k := b.Window.Kind; {
		case k.Batch:
			w.Kind = model.WindowBatch
		case k.Delay != nil:
			w.Kind, w.Delay = model.WindowDelay, l.durationOrParam(k.Delay)
		case k.CronExpr != nil:
			w.Kind = model.WindowCron
			w.CronExpr, w.CronTZ = l.str(k.CronExpr.Value, k.CronExpr.Pos), l.str(k.CronTZ.Value, k.CronTZ.Pos)
		default:
			w.Kind, w.SortAttr, w.SortDir, w.SortAttrPos = model.WindowSort, unquoteName(k.SortAttr.Value), k.SortDir, modelPos(
				k.SortAttr.Pos)
			w.SortN = l.sortSize(k.SortN)
		}
		w.Emit = b.Emit.Value
		if strings.HasPrefix(w.Emit, "batch") {
			w.Emit = "batch end"
		}
		return model.Body{Kind: model.BodyWindow, Window: w, Pos: modelPos(b.Pos)}
	default:
		return model.Body{Kind: model.BodyPlain, Source: l.source(b.Source), Pos: modelPos(b.Pos)}
	}
}

// sortSize is `sort(n, …)`'s n: SPEC §6.3 wants a positive integer, which the model's int64 must hold exactly
// (E-WIN-004 here, at the number: the grammar takes any number, and 1.5 or an overflow cannot be seen later).
func (l *lowerer) sortSize(n *NumTok) int64 {
	v, err := strconv.ParseInt(n.Value, 10, 64)
	if err != nil || v < 1 {
		l.fail("E-WIN-004", n.Pos, "sort size %s is not a positive integer", n.Value)
		return 0
	}
	return v
}

func (l *lowerer) source(s *Source) model.Source {
	out := model.Source{Stream: unquoteName(s.Stream), Pos: modelPos(s.Pos)}
	if s.Filter != nil {
		out.Filter = l.wholeExpr(s.Filter)
	}
	return out
}

func (l *lowerer) pattern(p *PatternBody) model.Pattern {
	out := model.Pattern{
		Restart:    p.Restart,
		Elements:   []model.PatternElement{l.posElem(p.First)},
		Within:     l.durationOrParam(p.Within),
		AfterMatch: "skip past last",
		LateEvents: l.late(p.Late),
	}
	for _, c := range p.Chain {
		if c.Followed != nil {
			out.Elements = append(out.Elements, l.posElem(c.Followed))
		} else {
			out.Elements = append(out.Elements, model.PatternElement{
				Kind: model.ElemAbsence, Steps: []model.Step{}, Absence: l.source(c.Absence), For: l.durationOrParam(c.For.D),
			})
		}
	}
	return out
}

func (l *lowerer) posElem(e *PosElem) model.PatternElement {
	if e.Step != nil {
		return model.PatternElement{Kind: model.ElemStep, Steps: []model.Step{l.step(e.Step)}}
	}
	return model.PatternElement{Kind: model.ElemPair, Steps: []model.Step{l.step(e.Left), l.step(e.Right)}}
}

func (l *lowerer) step(s *Step) model.Step {
	return model.Step{Name: unquoteName(s.Name), Source: l.source(s.Source), Pos: modelPos(s.Pos)}
}

func (l *lowerer) late(c *LateClause) model.LateEvents {
	if c == nil {
		return model.LateEvents{Mode: "drop"}
	}
	if c.Drop {
		return model.LateEvents{Mode: "drop", Pos: modelPos(c.Pos)}
	}
	return model.LateEvents{Mode: "allow", Allow: l.durationOrParam(c.Allow), Pos: modelPos(c.Pos)}
}

// expect lowers one block; at is the enclosing `expect` keyword.
func (l *lowerer) expect(e *ExpectBlock, at Position) model.Expect {
	out := model.Expect{Givens: []model.Given{}, Pos: modelPos(at)}
	for _, g := range e.Givens {
		out.Givens = append(out.Givens, model.Given{
			Table: g.Table, Name: unquoteName(g.Name.Value), Records: l.records(g.Records), Pos: modelPos(g.Pos),
			NamePos: modelPos(g.Name.Pos),
		})
	}
	out.Then = model.Then{
		Name: unquoteName(e.Then.Name.Value), Records: l.records(e.Then.Records), Pos: modelPos(e.Then.Pos),
		NamePos: modelPos(e.Then.Name.Pos),
	}
	return out
}

func (l *lowerer) records(in []*Record) []model.Record {
	out := []model.Record{}
	for _, r := range in {
		rec := model.Record{Fields: []model.Field{}, Pos: modelPos(r.Pos)}
		for _, f := range r.Fields {
			field := model.Field{Name: unquoteName(f.Name), Pos: modelPos(f.Pos), ValuePos: modelPos(f.Value.Pos)}
			if f.Value.Null {
				field.Value = model.Literal{Kind: model.LitNull}
			} else {
				field.Value = l.signedLiteral(f.Value.Lit)
			}
			rec.Fields = append(rec.Fields, field)
		}
		out = append(out, rec)
	}
	return out
}

// ---- expressions: each level folds its repetition to the left, up to the limit on their parts (parts.go) ----

func (l *lowerer) expr(e *Expr) model.Expr {
	out := l.andExpr(e.Left)
	for _, r := range e.Rest {
		if !l.joins(r.Pos) {
			break
		}
		out = model.Expr{Kind: model.ExprOr, Args: []model.Expr{out, l.andExpr(r)}, Pos: modelPos(e.Pos)}
	}
	return out
}

func (l *lowerer) andExpr(e *AndExpr) model.Expr {
	out := l.notExpr(e.Left)
	for _, r := range e.Rest {
		if !l.joins(r.Pos) {
			break
		}
		out = model.Expr{Kind: model.ExprAnd, Args: []model.Expr{out, l.notExpr(r)}, Pos: modelPos(e.Pos)}
	}
	return out
}

func (l *lowerer) notExpr(e *NotExpr) model.Expr {
	if e.Not != nil {
		return model.Expr{Kind: model.ExprNot, Args: []model.Expr{l.notExpr(e.Not)}, Pos: modelPos(e.Pos)}
	}
	return l.membership(e.Member)
}

func (l *lowerer) membership(m *Membership) model.Expr {
	out := l.comparison(m.Cmp)
	if m.Table != nil {
		out = model.Expr{
			Kind: model.ExprIn, Negated: m.NotIn, Table: unquoteName(m.Table.Value), Args: []model.Expr{out},
			Pos: modelPos(m.Pos), TablePos: modelPos(m.Table.Pos),
		}
	}
	return out
}

func (l *lowerer) comparison(c *Comparison) model.Expr {
	left := l.sum(c.Left)
	t := c.Tail
	if t == nil {
		return left
	}
	at := modelPos(c.Pos)
	switch {
	case t.Op != "":
		return model.Expr{Kind: model.ExprCompare, Op: t.Op, Args: []model.Expr{left, l.sum(t.Right)}, Pos: at}
	case t.IsNull || t.NotNull:
		return model.Expr{Kind: model.ExprIsNull, Negated: t.NotNull, Args: []model.Expr{left}, Pos: at}
	case t.TextOp != "":
		operand := model.TextOperand{Strings: []string{}, Pos: modelPos(t.Operand.Pos)}
		if t.Operand.Param != "" {
			operand.Param = paramName(t.Operand.Param)
		} else {
			operand.Strings = append(operand.Strings, l.str(t.Operand.String, t.Operand.Pos))
		}
		return model.Expr{Kind: model.ExprText, Op: t.TextOp, Operand: operand, Args: []model.Expr{left}, Pos: at}
	default:
		operand := model.TextOperand{Strings: []string{}, Pos: modelPos(t.SetArg.Pos)}
		switch a := t.SetArg; {
		case a.Param != "":
			operand.Param = paramName(a.Param)
		case a.Table != "":
			operand.Table = unquoteName(a.Table)
		default:
			for _, s := range a.Strings {
				operand.Strings = append(operand.Strings, l.str(s.Value, s.Pos))
			}
		}
		return model.Expr{Kind: model.ExprText, Op: t.SetOp, Operand: operand, Args: []model.Expr{left}, Pos: at}
	}
}

func (l *lowerer) sum(s *Sum) model.Expr {
	out := l.term(s.Left)
	for _, r := range s.Rest {
		if !l.joins(r.Term.Pos) {
			break
		}
		out = model.Expr{Kind: model.ExprArith, Op: r.Op, Args: []model.Expr{out, l.term(r.Term)}, Pos: modelPos(s.Pos)}
	}
	return out
}

func (l *lowerer) term(t *Term) model.Expr {
	out := l.atom(t.Left)
	for _, r := range t.Rest {
		if !l.joins(r.Atom.Pos) {
			break
		}
		out = model.Expr{Kind: model.ExprArith, Op: r.Op, Args: []model.Expr{out, l.atom(r.Atom)}, Pos: modelPos(t.Pos)}
	}
	return out
}

func (l *lowerer) atom(a *Atom) model.Expr {
	at := modelPos(a.Pos)
	switch {
	case a.Literal != nil:
		return model.Expr{Kind: model.ExprLiteral, Lit: l.literal(a.Literal), Args: []model.Expr{}, Pos: at}
	case a.Param != "":
		return model.Expr{Kind: model.ExprLiteral, Lit: model.Literal{Kind: model.LitParam, Param: paramName(a.Param)},
			Args: []model.Expr{}, Pos: at}
	case a.Raw != nil:
		return model.Expr{Kind: model.ExprRaw, Qualifier: unquoteName(a.Raw.Qualifier), Name: unquoteName(a.Raw.Name),
			Args: []model.Expr{}, Pos: at}
	case a.Call != nil:
		out := model.Expr{Kind: model.ExprCall, Namespace: unquoteName(a.Call.Namespace), Name: unquoteName(a.Call.Name),
			Args: []model.Expr{}, Pos: at}
		for _, arg := range a.Call.Args {
			out.Args = append(out.Args, l.expr(arg))
		}
		return out
	case a.Attr != nil:
		return model.Expr{Kind: model.ExprAttr, Qualifier: unquoteName(a.Attr.Qualifier), Name: unquoteName(a.Attr.Name),
			Args: []model.Expr{}, Pos: at}
	case a.Neg != nil:
		if n := a.Neg.Literal; n != nil && isMinInt64Magnitude(n.Number) {
			return model.Expr{Kind: model.ExprLiteral, Lit: model.Literal{Kind: model.LitInt, Int: math.MinInt64},
				Args: []model.Expr{}, Pos: at}
		}
		return model.Expr{Kind: model.ExprNeg, Args: []model.Expr{l.atom(a.Neg)}, Pos: at}
	default:
		return l.expr(a.Paren)
	}
}
