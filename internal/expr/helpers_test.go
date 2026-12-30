package expr_test

// The helpers the package's tests share: a scope and a row with fixed attributes, the expression builders, and the
// overflow operands at the int64 boundaries.

import (
	"errors"
	"math"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/model"
	"github.com/vorsar/cep/internal/table"
)

type attrInfo struct {
	slot, index int
	typ         event.Type
}

type scope struct {
	attrs    map[string]attrInfo
	captures map[string]int
	tables   map[string]event.Type
	schemas  []event.Schema // by slot
	bare     int            // the slot a bare name reads; -1: none
}

func (s scope) Attr(q, n string) (int, int, event.Type, bool) {
	a, ok := s.attrs[key(q, n)]
	return a.slot, a.index, a.typ, ok
}

func (s scope) Capture(n string) (int, bool) { slot, ok := s.captures[n]; return slot, ok }

// Schema is the zero Schema for a slot whose test declares none: enough to type an expression, never to read an event.
func (s scope) Schema(slot int) event.Schema {
	if slot >= len(s.schemas) {
		return event.Schema{}
	}
	return s.schemas[slot]
}

func (s scope) Bare() (int, bool) { return s.bare, s.bare >= 0 }

func (s scope) Table(t string) (int, event.Type, bool) {
	for i, name := range []string{"Hosts", "Ports"} {
		if name == t {
			typ, ok := s.tables[t]
			return i, typ, ok
		}
	}
	return 0, event.TInvalid, false
}

type row struct {
	slots   [][]event.Value
	flagged map[int]bool            // the slots whose event holds an invisible character
	tables  func() []*table.Version // the snapshots the row reads, by table id; nil: none (a wiring fault)
}

func (r row) Value(slot, index int) event.Value { return r.slots[slot][index] }
func (r row) Invisibles(slot int) bool          { return r.flagged[slot] }
func (r row) Event(slot int) event.Event {
	return event.Event{StreamID: slot, Values: r.slots[slot], Invisibles: r.flagged[slot]}
}

func (r row) Table(id int) *table.Version {
	if r.tables == nil {
		return nil
	}
	if ts := r.tables(); id >= 0 && id < len(ts) {
		return ts[id]
	}
	return nil
}

func attrRef(name string) model.Expr { return model.Expr{Kind: model.ExprAttr, Name: name} }

func qualifiedAttrRef(q, name string) model.Expr {
	return model.Expr{Kind: model.ExprAttr, Qualifier: q, Name: name}
}

func lit(v any) model.Expr {
	l := model.Literal{}
	switch v := v.(type) {
	case int:
		l = model.Literal{Kind: model.LitInt, Int: int64(v)}
	case float64:
		l = model.Literal{Kind: model.LitFloat, Float: v}
	case string:
		l = model.Literal{Kind: model.LitString, Str: v}
	case bool:
		l = model.Literal{Kind: model.LitBool, Bool: v}
	case model.Literal:
		l = v
	}
	return model.Expr{Kind: model.ExprLiteral, Lit: l}
}

func compareExpr(op string, l, r model.Expr) model.Expr { return bin(model.ExprCompare, op, l, r) }
func arith(op string, l, r model.Expr) model.Expr       { return bin(model.ExprArith, op, l, r) }
func and(l, r model.Expr) model.Expr                    { return bin(model.ExprAnd, "", l, r) }
func or(l, r model.Expr) model.Expr                     { return bin(model.ExprOr, "", l, r) }
func not(x model.Expr) model.Expr                       { return model.Expr{Kind: model.ExprNot, Args: []model.Expr{x}} }
func neg(x model.Expr) model.Expr                       { return model.Expr{Kind: model.ExprNeg, Args: []model.Expr{x}} }
func isNull(x model.Expr, negated bool) model.Expr {
	return model.Expr{Kind: model.ExprIsNull, Negated: negated, Args: []model.Expr{x}}
}

func in(x model.Expr, table string, negated bool) model.Expr {
	return model.Expr{Kind: model.ExprIn, Table: table, Negated: negated, Args: []model.Expr{x}}
}

func call(name string, args ...model.Expr) model.Expr {
	ns, n := "", name
	if i := indexByte(name, ':'); i >= 0 {
		ns, n = name[:i], name[i+1:]
	}
	return model.Expr{Kind: model.ExprCall, Namespace: ns, Name: n, Args: args}
}

func eval(t *testing.T, node model.Expr) (event.Value, error) {
	t.Helper()
	e, err := expr.Build(node, testScope)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return e.Eval(testRow)
}

func wantCode(t *testing.T, node model.Expr, code string) {
	t.Helper()
	_, err := expr.Build(node, testScope)
	var e *expr.Error
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("want %s, got %v", code, err)
	}
}

const (
	maxInt  = math.MaxInt64
	minInt  = math.MinInt64
	twoTo62 = int64(1) << 62
)

// overflowValues are one row's operand values; a field a row does not read stays zero.
type overflowValues struct{ i, j, d, e, t int64 }

func (v overflowValues) row() *row {
	return &row{slots: [][]event.Value{{
		{Kind: event.TInt, I: v.i}, {Kind: event.TInt, I: v.j},
		{Kind: event.TDuration, D: v.d}, {Kind: event.TDuration, D: v.e},
		{Kind: event.TTimestamp, T: v.t},
	}}}
}

func intOperand(v int64) event.Value { return event.Value{Kind: event.TInt, I: v} }

func dur(ms int64) model.Expr { return lit(model.Literal{Kind: model.LitDuration, Ms: ms}) }

func ts(ms int64) model.Expr { return lit(model.Literal{Kind: model.LitTimestamp, Ms: ms}) }

func text(op string, x model.Expr, operand model.TextOperand) model.Expr {
	return model.Expr{Kind: model.ExprText, Op: op, Operand: operand, Args: []model.Expr{x}}
}

func mustEval(t *testing.T, node model.Expr) event.Value {
	t.Helper()
	v, err := eval(t, node)
	if err != nil {
		t.Fatalf("Eval: %v", err)
	}
	return v
}
