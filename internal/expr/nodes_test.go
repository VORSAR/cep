package expr_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/model"
)

// Children that fail at Eval, one per type a node may wrap.
var (
	failInt   = call("cast", lit("x"), lit("int"))
	failFloat = call("cast", lit("x"), lit("float"))
	failBool  = call("cast", lit("x"), lit("bool"))
)

// TestRuntimeErrorsPropagate: a child's runtime error comes out of every node unchanged, from either side.
func TestRuntimeErrorsPropagate(t *testing.T) {
	cases := map[string]model.Expr{
		"not":               not(failBool),
		"and left":          and(failBool, lit(true)),
		"and right":         and(lit(true), failBool),
		"or left":           or(failBool, lit(false)),
		"or right":          or(lit(false), failBool),
		"is null":           isNull(failInt, false),
		"compare left":      compareExpr("<", failInt, lit(1)),
		"compare right":     compareExpr("<", lit(1), failInt),
		"arith left":        arith("+", failInt, lit(1)),
		"arith right":       arith("+", lit(1), failInt),
		"neg":               neg(failInt),
		"coalesce first":    call("coalesce", failInt, lit(1)),
		"coalesce second":   call("coalesce", attrRef("x"), failInt),
		"minimum first":     call("minimum", failInt, lit(1)),
		"minimum second":    call("minimum", lit(1), failInt),
		"abs":               call("abs", failInt),
		"math:round":        call("math:round", failFloat),
		"cast":              call("cast", failInt, lit("string")),
		"ifThenElse cond":   call("ifThenElse", failBool, lit(1), lit(2)),
		"ifThenElse branch": call("ifThenElse", lit(true), failInt, lit(2)),
	}
	for name, node := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := eval(t, node)
			var re *expr.RuntimeError
			if !errors.As(err, &re) || !strings.HasPrefix(re.Error(), "cast: ") {
				t.Fatalf("want the cast's RuntimeError, got %v", err)
			}
		})
	}
}

// TestBuildErrorsPropagate: an unknown name inside any node kind surfaces as that E-NAME-001, from either side.
func TestBuildErrorsPropagate(t *testing.T) {
	bad := attrRef("nope")
	badBool := compareExpr("==", bad, lit(1))
	cases := map[string]model.Expr{
		"neg":              neg(bad),
		"not":              not(badBool),
		"and left":         and(badBool, lit(true)),
		"and right":        and(lit(true), badBool),
		"compare":          compareExpr("<", bad, lit(1)),
		"arith":            arith("+", lit(1), bad),
		"is null":          isNull(bad, false),
		"in":               in(bad, "Hosts", false),
		"text":             text("has_ci", bad, model.TextOperand{Strings: []string{"x"}}),
		"call argument":    call("abs", bad),
		"qualified name":   qualifiedAttrRef("nope", "x"),
		"text table":       text("has_ci", attrRef("s"), model.TextOperand{Table: "Nope"}),
		"unknown function": call("nope:fn"),
	}
	for name, node := range cases {
		t.Run(name, func(t *testing.T) {
			wantCode(t, node, "E-NAME-001")
		})
	}
	_, err := expr.Build(qualifiedAttrRef("nope", "x"), testScope)
	if err == nil || err.Error() != "E-NAME-001: unknown attribute nope.x" {
		t.Fatalf("got %v", err)
	}
	if _, err := expr.Build(text("has_ci", attrRef("s"), model.TextOperand{Table: "Hosts"}), testScope); err != nil {
		t.Fatalf("a text operand naming a known table: %v", err)
	}
	wantCode(t, model.Expr{Kind: model.ExprKind("bogus")}, "E-TYPE-001")
	wantCode(t, lit(model.Literal{Kind: model.LitNull}), "E-TYPE-001")
}

func TestCompareEveryTypeAndOperator(t *testing.T) {
	f := func(x float64) model.Expr { return lit(x) }
	cases := []struct {
		name string
		node model.Expr
		want bool
	}{
		{"int ==", compareExpr("==", lit(3), lit(3)), true},
		{"int !=", compareExpr("!=", lit(3), lit(3)), false},
		{"int <=", compareExpr("<=", lit(3), lit(3)), true},
		{"int >=", compareExpr(">=", lit(2), lit(3)), false},
		{"int >", compareExpr(">", lit(4), lit(3)), true},
		{"float == promoted", compareExpr("==", f(3), lit(3)), true},
		{"float >", compareExpr(">", f(3.5), f(3)), true},
		{"float <", compareExpr("<", f(3.5), f(3)), false},
		{"string == ", compareExpr("==", lit("a"), lit("a")), true},
		{"string >", compareExpr(">", lit("b"), lit("a")), true},
		{"bool == true", compareExpr("==", lit(true), attrRef("b")), true},
		{"bool != false", compareExpr("!=", lit(false), attrRef("b")), true},
		{"bool false < true as ==", compareExpr("==", lit(false), lit(false)), true},
		{"timestamp <", compareExpr("<", ts(1), attrRef("ts")), true},
		{"timestamp == self", compareExpr("==", attrRef("ts"), attrRef("ts")), true},
		{"duration >", compareExpr(">", attrRef("d"), dur(1)), true},
		{"duration == self", compareExpr("==", attrRef("d"), attrRef("d")), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := mustEval(t, c.node); got.B != c.want {
				t.Fatalf("got %+v, want %v", got, c.want)
			}
		})
	}
}

func TestArithmeticEveryBranch(t *testing.T) {
	f := func(x float64) model.Expr { return lit(x) }
	cases := []struct {
		name string
		node model.Expr
		want event.Value
	}{
		{"int +", arith("+", lit(2), lit(3)), event.Value{Kind: event.TInt, I: 5}},
		{"int -", arith("-", lit(2), lit(3)), event.Value{Kind: event.TInt, I: -1}},
		{"int *", arith("*", lit(2), lit(3)), event.Value{Kind: event.TInt, I: 6}},
		{"float -", arith("-", f(2.5), lit(1)), event.Value{Kind: event.TFloat, F: 1.5}},
		{"float *", arith("*", f(2.5), lit(2)), event.Value{Kind: event.TFloat, F: 5}},
		{"duration + duration", arith("+", attrRef("d"), dur(1)), event.Value{Kind: event.TDuration, D: 60_001}},
		{"duration - duration", arith("-", attrRef("d"), dur(1)), event.Value{Kind: event.TDuration, D: 59_999}},
		{"int * duration", arith("*", lit(2), attrRef("d")), event.Value{Kind: event.TDuration, D: 120_000}},
		{"neg float", neg(attrRef("f")), event.Value{Kind: event.TFloat, F: -2.5}},
		{"neg duration", neg(attrRef("d")), event.Value{Kind: event.TDuration, D: -60_000}},
		{"neg of null stays null", neg(attrRef("x")), event.Value{Kind: event.TInt, Null: true}},
		{"minimum of floats", call("minimum", f(1.5), f(0.5)), event.Value{Kind: event.TFloat, F: 0.5}},
		{"maximum promotes", call("maximum", lit(1), f(0.5)), event.Value{Kind: event.TFloat, F: 1}},
		{"abs of a null", call("abs", attrRef("x")), event.Value{Kind: event.TInt, Null: true}},
		{"abs of a positive int", call("abs", lit(4)), event.Value{Kind: event.TInt, I: 4}},
		{"round of a null", call("math:round", call("cast", attrRef("x"), lit("float"))), event.Value{Kind: event.TFloat, Null: true}},
		{"not nested keeps its type", and(not(attrRef("b")), lit(true)), event.Value{Kind: event.TBool, B: false}},
		{"round nested keeps its type", compareExpr("==", call("math:round", f(2.5)), f(3)), event.Value{Kind: event.TBool, B: true}},
		{"ifThenElse nested keeps its type", arith("+", call("ifThenElse", attrRef("b"), lit(1), lit(2)), lit(1)), event.Value{Kind: event.TInt, I: 2}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := mustEval(t, c.node); got != c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
	if _, err := eval(t, arith("/", attrRef("d"), lit(0))); err == nil {
		t.Fatal("duration / 0 passed")
	}
}

func TestCastEveryPair(t *testing.T) {
	f := func(x float64) model.Expr { return lit(x) }
	ok := []struct {
		name string
		node model.Expr
		want event.Value
	}{
		{"string → string", call("cast", lit("a"), lit("string")), event.Value{Kind: event.TString, Str: "a"}},
		{"int → int", call("cast", lit(1), lit("int")), event.Value{Kind: event.TInt, I: 1}},
		{"float → float", call("cast", f(1.5), lit("float")), event.Value{Kind: event.TFloat, F: 1.5}},
		{"bool → bool", call("cast", lit(true), lit("bool")), event.Value{Kind: event.TBool, B: true}},
		{"'true' → bool", call("cast", lit("true"), lit("bool")), event.Value{Kind: event.TBool, B: true}},
	}
	for _, c := range ok {
		t.Run(c.name, func(t *testing.T) {
			if got := mustEval(t, c.node); got != c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
	bad := map[string]model.Expr{
		"'x' → float":  call("cast", lit("x"), lit("float")),
		"bool → int":   call("cast", lit(true), lit("int")),
		"bool → float": call("cast", lit(true), lit("float")),
	}
	for name, node := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := eval(t, node); err == nil {
				t.Fatal("passed")
			}
		})
	}
}

// TestCastOfAWholeFloatOutsideTheIntRangeIsARuntimeError: cast(x as int) of a whole float outside the int64 range is a
// runtime error (SPEC Appendix F: "failed cast = runtime error"). Go's int64(f) of an out-of-range value is
// implementation-defined (MaxInt64 on arm64, MinInt64 on amd64), so converting it would give the same event different
// values on two machines and break deterministic replay. 2^63 is whole, so a Trunc check alone would let it through.
func TestCastOfAWholeFloatOutsideTheIntRangeIsARuntimeError(t *testing.T) {
	for name, f := range map[string]float64{
		"1e19":          1e19,
		"2^63":          math.Ldexp(1, 63), // float64(math.MaxInt64) rounds up to this
		"-1e19":         -1e19,
		"MaxFloat64":    math.MaxFloat64,
		"-2^63 - 2^11":  -math.Ldexp(1, 63) - 2048,
		"-MaxFloat64":   -math.MaxFloat64,
		"a large 1e300": 1e300,
	} {
		t.Run(name, func(t *testing.T) {
			v, err := eval(t, call("cast", lit(f), lit("int")))
			var re *expr.RuntimeError
			if !errors.As(err, &re) {
				t.Fatalf("cast(%v as int) = %+v, %v; want a RuntimeError (the value is not an int64)", f, v, err)
			}
		})
	}
	t.Run("-2^63 is an int64 and stays a value", func(t *testing.T) {
		v, err := eval(t, call("cast", lit(-math.Ldexp(1, 63)), lit("int")))
		if err != nil || v.I != math.MinInt64 {
			t.Fatalf("cast(-2^63 as int) = %+v, %v; want MinInt64", v, err)
		}
	})
}

// TestRoundIsExactlyHalfUp: math:round is half-up (SPEC Appendix F) and exact: math.Floor(x + 0.5) would be wrong
// because the addition itself rounds. 0.49999999999999994 is below one half and must give 0, not 1; 2^52 + 1 is
// already whole and must stay itself, not become 2^52 + 2.
func TestRoundIsExactlyHalfUp(t *testing.T) {
	for _, c := range []struct {
		in, want float64
	}{
		{0.49999999999999994, 0},
		{4503599627370497, 4503599627370497},   // 2^52 + 1
		{-4503599627370497, -4503599627370497}, // -(2^52 + 1)
	} {
		v, err := eval(t, call("math:round", lit(c.in)))
		if err != nil || v.F != c.want {
			t.Errorf("math:round(%v) = %v, %v; want %v", c.in, v.F, err, c.want)
		}
	}
}
