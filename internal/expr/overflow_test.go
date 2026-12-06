package expr_test

// Integer overflow is an expression error for that rule, as division by zero is: the event is dropped for that rule
// only and counted; other rules see it; no rule acts on a wrong number. The rule covers every 64-bit operation:
// ints, durations and timestamps alike — `+`, `-`, `*`, `/` (the smallest int divided by −1) and unary `-` on ints,
// `abs`, duration ± duration, duration × int, int × duration, duration / int, unary `-` on a duration, timestamp ±
// duration.
//
// An expression error is what Eval returns for a division by zero (SEMANTICS §10): a *expr.RuntimeError and a null
// value of the node's type. Each overflow row overflows by exactly one step; each in-range row sits right at the
// boundary and must still compute exactly: no result that fits changes. The operands come from the row, as an
// event's attributes do at runtime; a few rows repeat with literal operands. The helpers only this file uses are
// prefixed ov.

import (
	"errors"
	"math"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/model"
)

const (
	maxInt  = math.MaxInt64
	minInt  = math.MinInt64
	twoTo62 = int64(1) << 62
)

// overflowScope: slot 0 holds i, j (int), d, e (duration) and t (timestamp), in that order.
var overflowScope = scope{attrs: map[string]attrInfo{
	"i": {0, 0, event.TInt}, "j": {0, 1, event.TInt},
	"d": {0, 2, event.TDuration}, "e": {0, 3, event.TDuration},
	"t": {0, 4, event.TTimestamp},
}}

// overflowValues are one row's operand values; a field a row does not read stays zero.
type overflowValues struct{ i, j, d, e, t int64 }

func (v overflowValues) row() *row {
	return &row{slots: [][]event.Value{{
		{Kind: event.TInt, I: v.i}, {Kind: event.TInt, I: v.j},
		{Kind: event.TDuration, D: v.d}, {Kind: event.TDuration, D: v.e},
		{Kind: event.TTimestamp, T: v.t},
	}}}
}

func ovInt(v int64) model.Expr { return lit(model.Literal{Kind: model.LitInt, Int: v}) }

func intOperand(v int64) event.Value { return event.Value{Kind: event.TInt, I: v} }
func ovD(v int64) event.Value        { return event.Value{Kind: event.TDuration, D: v} }
func ovT(v int64) event.Value        { return event.Value{Kind: event.TTimestamp, T: v} }

// TestOverflowIsAnExpressionError is exits 3 and 4's table: overflow rows (overflow true) must return a
// *expr.RuntimeError and a null of the node's type, never a wrapped number; in-range rows must return want exactly,
// with no error, and allocate nothing (ADR-0010 §1: scalar evaluation allocates nothing).
func TestOverflowIsAnExpressionError(t *testing.T) {
	cases := []struct {
		name     string
		node     model.Expr
		vals     overflowValues
		overflow bool
		want     event.Value // in-range rows only
	}{
		// ---- int + ----
		{name: "int +: MaxInt64 + 1 overflows", node: arith("+", attrRef("i"), attrRef("j")), vals: overflowValues{i: maxInt, j: 1}, overflow: true},
		{name: "int +: MinInt64 + -1 overflows", node: arith("+", attrRef("i"), attrRef("j")), vals: overflowValues{i: minInt, j: -1}, overflow: true},
		{name: "int +: literal MaxInt64 + literal 1 overflows", node: arith("+", ovInt(maxInt), ovInt(1)), overflow: true},
		{name: "int +: MaxInt64-1 + 1 = MaxInt64", node: arith("+", attrRef("i"), attrRef("j")), vals: overflowValues{i: maxInt - 1, j: 1}, want: intOperand(maxInt)},
		{name: "int +: MinInt64+1 + -1 = MinInt64", node: arith("+", attrRef("i"), attrRef("j")), vals: overflowValues{i: minInt + 1, j: -1}, want: intOperand(minInt)},
		{name: "int +: MaxInt64 + MinInt64 = -1", node: arith("+", attrRef("i"), attrRef("j")), vals: overflowValues{i: maxInt, j: minInt}, want: intOperand(-1)},
		{name: "int +: literal MaxInt64-1 + literal 1 = MaxInt64", node: arith("+", ovInt(maxInt-1), ovInt(1)), want: intOperand(maxInt)},
		// ---- int - ----
		{name: "int -: MinInt64 - 1 overflows", node: arith("-", attrRef("i"), attrRef("j")), vals: overflowValues{i: minInt, j: 1}, overflow: true},
		{name: "int -: MaxInt64 - -1 overflows", node: arith("-", attrRef("i"), attrRef("j")), vals: overflowValues{i: maxInt, j: -1}, overflow: true},
		{name: "int -: 0 - MinInt64 overflows", node: arith("-", attrRef("i"), attrRef("j")), vals: overflowValues{i: 0, j: minInt}, overflow: true},
		{name: "int -: -2 - MaxInt64 overflows", node: arith("-", attrRef("i"), attrRef("j")), vals: overflowValues{i: -2, j: maxInt}, overflow: true},
		{name: "int -: MinInt64+1 - 1 = MinInt64", node: arith("-", attrRef("i"), attrRef("j")), vals: overflowValues{i: minInt + 1, j: 1}, want: intOperand(minInt)},
		{name: "int -: MaxInt64-1 - -1 = MaxInt64", node: arith("-", attrRef("i"), attrRef("j")), vals: overflowValues{i: maxInt - 1, j: -1}, want: intOperand(maxInt)},
		{name: "int -: -1 - MaxInt64 = MinInt64", node: arith("-", attrRef("i"), attrRef("j")), vals: overflowValues{i: -1, j: maxInt}, want: intOperand(minInt)},
		{name: "int -: -1 - MinInt64 = MaxInt64", node: arith("-", attrRef("i"), attrRef("j")), vals: overflowValues{i: -1, j: minInt}, want: intOperand(maxInt)},
		{name: "int -: MinInt64 - MinInt64 = 0", node: arith("-", attrRef("i"), attrRef("j")), vals: overflowValues{i: minInt, j: minInt}, want: intOperand(0)},
		// ---- int * ----
		{name: "int *: MaxInt64 * 2 overflows", node: arith("*", attrRef("i"), attrRef("j")), vals: overflowValues{i: maxInt, j: 2}, overflow: true},
		{name: "int *: 2^62 * 2 overflows", node: arith("*", attrRef("i"), attrRef("j")), vals: overflowValues{i: twoTo62, j: 2}, overflow: true},
		{name: "int *: -2^62 * -2 overflows", node: arith("*", attrRef("i"), attrRef("j")), vals: overflowValues{i: -twoTo62, j: -2}, overflow: true},
		{name: "int *: MinInt64 * -1 overflows", node: arith("*", attrRef("i"), attrRef("j")), vals: overflowValues{i: minInt, j: -1}, overflow: true},
		{name: "int *: -1 * MinInt64 overflows", node: arith("*", attrRef("i"), attrRef("j")), vals: overflowValues{i: -1, j: minInt}, overflow: true},
		{name: "int *: MinInt64 * 2 overflows", node: arith("*", attrRef("i"), attrRef("j")), vals: overflowValues{i: minInt, j: 2}, overflow: true},
		{name: "int *: 3037000500 * 3037000500 overflows", node: arith("*", attrRef("i"), attrRef("j")), vals: overflowValues{i: 3037000500, j: 3037000500}, overflow: true},
		{name: "int *: -2^62 * 2 = MinInt64", node: arith("*", attrRef("i"), attrRef("j")), vals: overflowValues{i: -twoTo62, j: 2}, want: intOperand(minInt)},
		{name: "int *: MaxInt64 * -1 = MinInt64+1", node: arith("*", attrRef("i"), attrRef("j")), vals: overflowValues{i: maxInt, j: -1}, want: intOperand(minInt + 1)},
		{name: "int *: MinInt64 * 1 = MinInt64", node: arith("*", attrRef("i"), attrRef("j")), vals: overflowValues{i: minInt, j: 1}, want: intOperand(minInt)},
		{name: "int *: MinInt64 * 0 = 0", node: arith("*", attrRef("i"), attrRef("j")), vals: overflowValues{i: minInt, j: 0}, want: intOperand(0)},
		{name: "int *: 3037000499 * 3037000499 fits", node: arith("*", attrRef("i"), attrRef("j")), vals: overflowValues{i: 3037000499, j: 3037000499}, want: intOperand(9223372030926249001)},
		// ---- int / and % ----
		{name: "int /: MinInt64 / -1 overflows", node: arith("/", attrRef("i"), attrRef("j")), vals: overflowValues{i: minInt, j: -1}, overflow: true},
		{name: "int /: literal MinInt64 / literal -1 overflows", node: arith("/", ovInt(minInt), ovInt(-1)), overflow: true},
		{name: "int /: MinInt64 / 1 = MinInt64", node: arith("/", attrRef("i"), attrRef("j")), vals: overflowValues{i: minInt, j: 1}, want: intOperand(minInt)},
		{name: "int /: MinInt64 / 2 = -2^62", node: arith("/", attrRef("i"), attrRef("j")), vals: overflowValues{i: minInt, j: 2}, want: intOperand(-twoTo62)},
		{name: "int /: MaxInt64 / -1 = MinInt64+1", node: arith("/", attrRef("i"), attrRef("j")), vals: overflowValues{i: maxInt, j: -1}, want: intOperand(minInt + 1)},
		{name: "int /: MinInt64 / MinInt64 = 1", node: arith("/", attrRef("i"), attrRef("j")), vals: overflowValues{i: minInt, j: minInt}, want: intOperand(1)},
		{name: "int %: MinInt64 % -1 = 0", node: arith("%", attrRef("i"), attrRef("j")), vals: overflowValues{i: minInt, j: -1}, want: intOperand(0)},
		// ---- unary - on an int ----
		{name: "int unary -: -MinInt64 overflows", node: neg(attrRef("i")), vals: overflowValues{i: minInt}, overflow: true},
		{name: "int unary -: -(literal MinInt64) overflows", node: neg(ovInt(minInt)), overflow: true},
		{name: "int unary -: -(MinInt64+1) = MaxInt64", node: neg(attrRef("i")), vals: overflowValues{i: minInt + 1}, want: intOperand(maxInt)},
		{name: "int unary -: -MaxInt64 = MinInt64+1", node: neg(attrRef("i")), vals: overflowValues{i: maxInt}, want: intOperand(minInt + 1)},
		// ---- abs ----
		{name: "abs: abs(MinInt64) overflows", node: call("abs", attrRef("i")), vals: overflowValues{i: minInt}, overflow: true},
		{name: "abs: abs(literal MinInt64) overflows", node: call("abs", ovInt(minInt)), overflow: true},
		{name: "abs: abs(MinInt64+1) = MaxInt64", node: call("abs", attrRef("i")), vals: overflowValues{i: minInt + 1}, want: intOperand(maxInt)},
		{name: "abs: abs(MaxInt64) = MaxInt64", node: call("abs", attrRef("i")), vals: overflowValues{i: maxInt}, want: intOperand(maxInt)},
		// ---- duration ± duration ----
		{name: "duration +: MaxInt64 ms + 1 ms overflows", node: arith("+", attrRef("d"), attrRef("e")), vals: overflowValues{d: maxInt, e: 1}, overflow: true},
		{name: "duration +: MinInt64 ms + -1 ms overflows", node: arith("+", attrRef("d"), attrRef("e")), vals: overflowValues{d: minInt, e: -1}, overflow: true},
		{name: "duration +: literal MaxInt64 ms + literal 1 ms overflows", node: arith("+", dur(maxInt), dur(1)), overflow: true},
		{name: "duration +: MaxInt64-1 ms + 1 ms = MaxInt64 ms", node: arith("+", attrRef("d"), attrRef("e")), vals: overflowValues{d: maxInt - 1, e: 1}, want: ovD(maxInt)},
		{name: "duration +: MinInt64+1 ms + -1 ms = MinInt64 ms", node: arith("+", attrRef("d"), attrRef("e")), vals: overflowValues{d: minInt + 1, e: -1}, want: ovD(minInt)},
		{name: "duration -: MinInt64 ms - 1 ms overflows", node: arith("-", attrRef("d"), attrRef("e")), vals: overflowValues{d: minInt, e: 1}, overflow: true},
		{name: "duration -: MaxInt64 ms - -1 ms overflows", node: arith("-", attrRef("d"), attrRef("e")), vals: overflowValues{d: maxInt, e: -1}, overflow: true},
		{name: "duration -: MinInt64+1 ms - 1 ms = MinInt64 ms", node: arith("-", attrRef("d"), attrRef("e")), vals: overflowValues{d: minInt + 1, e: 1}, want: ovD(minInt)},
		{name: "duration -: MaxInt64-1 ms - -1 ms = MaxInt64 ms", node: arith("-", attrRef("d"), attrRef("e")), vals: overflowValues{d: maxInt - 1, e: -1}, want: ovD(maxInt)},
		// ---- duration × int, int × duration ----
		{name: "duration * int: MaxInt64 ms * 2 overflows", node: arith("*", attrRef("d"), attrRef("i")), vals: overflowValues{d: maxInt, i: 2}, overflow: true},
		{name: "duration * int: MinInt64 ms * -1 overflows", node: arith("*", attrRef("d"), attrRef("i")), vals: overflowValues{d: minInt, i: -1}, overflow: true},
		{name: "duration * int: 2^62 ms * 2 overflows", node: arith("*", attrRef("d"), attrRef("i")), vals: overflowValues{d: twoTo62, i: 2}, overflow: true},
		{name: "duration * int: -2^62 ms * 2 = MinInt64 ms", node: arith("*", attrRef("d"), attrRef("i")), vals: overflowValues{d: -twoTo62, i: 2}, want: ovD(minInt)},
		{name: "duration * int: MaxInt64 ms * -1 = MinInt64+1 ms", node: arith("*", attrRef("d"), attrRef("i")), vals: overflowValues{d: maxInt, i: -1}, want: ovD(minInt + 1)},
		{name: "duration * int: MinInt64 ms * 1 = MinInt64 ms", node: arith("*", attrRef("d"), attrRef("i")), vals: overflowValues{d: minInt, i: 1}, want: ovD(minInt)},
		{name: "int * duration: 2 * MaxInt64 ms overflows", node: arith("*", attrRef("i"), attrRef("d")), vals: overflowValues{i: 2, d: maxInt}, overflow: true},
		{name: "int * duration: -1 * MinInt64 ms overflows", node: arith("*", attrRef("i"), attrRef("d")), vals: overflowValues{i: -1, d: minInt}, overflow: true},
		{name: "int * duration: 2 * 2^62 ms overflows", node: arith("*", attrRef("i"), attrRef("d")), vals: overflowValues{i: 2, d: twoTo62}, overflow: true},
		{name: "int * duration: 2 * -2^62 ms = MinInt64 ms", node: arith("*", attrRef("i"), attrRef("d")), vals: overflowValues{i: 2, d: -twoTo62}, want: ovD(minInt)},
		{name: "int * duration: -1 * MaxInt64 ms = MinInt64+1 ms", node: arith("*", attrRef("i"), attrRef("d")), vals: overflowValues{i: -1, d: maxInt}, want: ovD(minInt + 1)},
		// ---- duration / int ----
		{name: "duration / int: MinInt64 ms / -1 overflows", node: arith("/", attrRef("d"), attrRef("i")), vals: overflowValues{d: minInt, i: -1}, overflow: true},
		{name: "duration / int: MinInt64 ms / 1 = MinInt64 ms", node: arith("/", attrRef("d"), attrRef("i")), vals: overflowValues{d: minInt, i: 1}, want: ovD(minInt)},
		{name: "duration / int: MaxInt64 ms / -1 = MinInt64+1 ms", node: arith("/", attrRef("d"), attrRef("i")), vals: overflowValues{d: maxInt, i: -1}, want: ovD(minInt + 1)},
		{name: "duration / int: MinInt64 ms / 2 = -2^62 ms", node: arith("/", attrRef("d"), attrRef("i")), vals: overflowValues{d: minInt, i: 2}, want: ovD(-twoTo62)},
		// ---- unary - on a duration ----
		{name: "duration unary -: -(MinInt64 ms) overflows", node: neg(attrRef("d")), vals: overflowValues{d: minInt}, overflow: true},
		{name: "duration unary -: -(literal MinInt64 ms) overflows", node: neg(dur(minInt)), overflow: true},
		{name: "duration unary -: -(MinInt64+1 ms) = MaxInt64 ms", node: neg(attrRef("d")), vals: overflowValues{d: minInt + 1}, want: ovD(maxInt)},
		// ---- timestamp ± duration ----
		{name: "timestamp + duration: MaxInt64 + 1 ms overflows", node: arith("+", attrRef("t"), attrRef("d")), vals: overflowValues{t: maxInt, d: 1}, overflow: true},
		{name: "timestamp + duration: MinInt64 + -1 ms overflows", node: arith("+", attrRef("t"), attrRef("d")), vals: overflowValues{t: minInt, d: -1}, overflow: true},
		{name: "timestamp + duration: literal MaxInt64 + literal 1 ms overflows", node: arith("+", ts(maxInt), dur(1)), overflow: true},
		{name: "timestamp + duration: MaxInt64-1 + 1 ms = MaxInt64", node: arith("+", attrRef("t"), attrRef("d")), vals: overflowValues{t: maxInt - 1, d: 1}, want: ovT(maxInt)},
		{name: "timestamp + duration: MinInt64+1 + -1 ms = MinInt64", node: arith("+", attrRef("t"), attrRef("d")), vals: overflowValues{t: minInt + 1, d: -1}, want: ovT(minInt)},
		{name: "timestamp + duration: MaxInt64 + MinInt64 ms = -1", node: arith("+", attrRef("t"), attrRef("d")), vals: overflowValues{t: maxInt, d: minInt}, want: ovT(-1)},
		{name: "timestamp - duration: MinInt64 - 1 ms overflows", node: arith("-", attrRef("t"), attrRef("d")), vals: overflowValues{t: minInt, d: 1}, overflow: true},
		{name: "timestamp - duration: MaxInt64 - -1 ms overflows", node: arith("-", attrRef("t"), attrRef("d")), vals: overflowValues{t: maxInt, d: -1}, overflow: true},
		{name: "timestamp - duration: 0 - MinInt64 ms overflows", node: arith("-", attrRef("t"), attrRef("d")), vals: overflowValues{t: 0, d: minInt}, overflow: true},
		{name: "timestamp - duration: MinInt64+1 - 1 ms = MinInt64", node: arith("-", attrRef("t"), attrRef("d")), vals: overflowValues{t: minInt + 1, d: 1}, want: ovT(minInt)},
		{name: "timestamp - duration: MaxInt64-1 - -1 ms = MaxInt64", node: arith("-", attrRef("t"), attrRef("d")), vals: overflowValues{t: maxInt - 1, d: -1}, want: ovT(maxInt)},
		{name: "timestamp - duration: -1 - MinInt64 ms = MaxInt64", node: arith("-", attrRef("t"), attrRef("d")), vals: overflowValues{t: -1, d: minInt}, want: ovT(maxInt)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, err := expr.Build(c.node, overflowScope)
			if err != nil {
				t.Fatalf("Build: %v (an overflow is an expression error at evaluation, counted for the rule, not a deploy error)", err)
			}
			r := c.vals.row()
			got, err := e.Eval(r)
			if c.overflow {
				var re *expr.RuntimeError
				if !errors.As(err, &re) {
					t.Fatalf("got %+v, error %v; want a *expr.RuntimeError and a null %s: the owner's 2026-11-06 decision, \"No rule acts on a wrong number\"", got, err, e.Type())
				}
				if !got.Null || got.Kind != e.Type() {
					t.Fatalf("got %+v with the error %v; want a null %s, as division by zero returns", got, err, e.Type())
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("got %+v, error %v; want %+v exactly (exit 4: no result that fits changes)", got, err, c.want)
			}
			if allocs := testing.AllocsPerRun(100, func() { _, _ = e.Eval(r) }); allocs != 0 {
				t.Fatalf("an in-range evaluation allocated %v times per run (ADR-0010 §1)", allocs)
			}
		})
	}
}
