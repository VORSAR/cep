package expr_test

import (
	"errors"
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
		"qualified name":   qa("nope", "x"),
		"text table":       text("has_ci", attrRef("s"), model.TextOperand{Table: "Nope"}),
		"unknown function": call("nope:fn"),
	}
	for name, node := range cases {
		t.Run(name, func(t *testing.T) {
			wantCode(t, node, "E-NAME-001")
		})
	}
	_, err := expr.Build(qa("nope", "x"), testScope)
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
			if got := must(t, c.node); got.B != c.want {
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
			if got := must(t, c.node); got != c.want {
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
			if got := must(t, c.node); got != c.want {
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

func TestRegistryArityAndLookup(t *testing.T) {
	r := expr.NewRegistry()
	err := r.Register(expr.Descriptor{Name: "pick", Kind: expr.Scalar, MinArgs: 1, MaxArgs: 2,
		Factory: func(args []expr.Expr, _ model.Expr) (expr.Expr, error) { return args[0], nil }})
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.Build(call("pick"), testScope)
	if err == nil || err.Error() != "E-FN-001: pick takes 1 to 2 arguments, got 0" {
		t.Fatalf("got %v", err)
	}
	if _, ok := r.Lookup("nope"); ok {
		t.Fatal("found nope")
	}
	if _, err := r.Build(call("abs", lit(1)), testScope); err == nil {
		t.Fatal("a registry without abs built abs")
	}
}

// TestRegisterRefusesADescriptorBuildCannotCall: Register refuses a nil Factory for a scalar or an aggregate, and
// MinArgs above MaxArgs for every kind, registering nothing; a pattern-only callable needs no Factory (chain has none).
func TestRegisterRefusesADescriptorBuildCannotCall(t *testing.T) {
	first := func(args []expr.Expr, _ model.Expr) (expr.Expr, error) { return args[0], nil }
	refused := []struct {
		name string
		d    expr.Descriptor
		want string
	}{
		{"a scalar with no Factory", expr.Descriptor{Name: "s", Kind: expr.Scalar, MinArgs: 1, MaxArgs: 1},
			"expr: s: a nil Factory; only a pattern-only callable has none"},
		{"an aggregate with no Factory", expr.Descriptor{Name: "g", Kind: expr.Aggregate},
			"expr: g: a nil Factory; only a pattern-only callable has none"},
		{"MinArgs above MaxArgs", expr.Descriptor{Name: "m", Kind: expr.Scalar, MinArgs: 2, MaxArgs: 1, Factory: first},
			"expr: m: MinArgs 2 is above MaxArgs 1"},
		{"a pattern-only callable with MinArgs above MaxArgs", expr.Descriptor{Name: "q", Kind: expr.PatternOnly, MinArgs: 2, MaxArgs: 1},
			"expr: q: MinArgs 2 is above MaxArgs 1"},
		{"an aggregate with MinArgs above MaxArgs", expr.Descriptor{Name: "h", Kind: expr.Aggregate, MinArgs: 2, MaxArgs: 1, Factory: first},
			"expr: h: MinArgs 2 is above MaxArgs 1"},
	}
	for _, c := range refused {
		t.Run(c.name, func(t *testing.T) {
			r := expr.NewRegistry()
			if err := r.Register(c.d); err == nil || err.Error() != c.want {
				t.Errorf("Register = %v, want %q", err, c.want)
			}
			if _, ok := r.Lookup(c.d.Name); ok {
				t.Errorf("the refused descriptor %s is registered", c.d.Name)
			}
		})
	}
	r := expr.NewRegistry()
	if err := r.Register(expr.Descriptor{Name: "p", Kind: expr.PatternOnly, MinArgs: 1, MaxArgs: 2}); err != nil {
		t.Errorf("a pattern-only callable with no Factory: %v, want it registered", err)
	}
	if err := r.Register(expr.Descriptor{Name: "e", Kind: expr.Scalar, MinArgs: 1, MaxArgs: 1, Factory: first}); err != nil {
		t.Errorf("MinArgs equal to MaxArgs: %v, want it registered", err)
	}
}

// TestErrorsCarryThePosition: an error is placed at the innermost node that failed; an unknown name is structured
// (the validator reports Line:Col and suggests the nearest name from Name and What).
func TestErrorsCarryThePosition(t *testing.T) {
	at := func(e model.Expr, line, col int) model.Expr { e.Pos.Line, e.Pos.Col = line, col; return e } // inside the fence
	cases := []struct {
		name               string
		node               model.Expr
		line, col          int
		code, nameOf, what string
	}{
		{"a type error at the comparison", at(compareExpr("<", at(attrRef("s"), 3, 5), at(attrRef("n"), 3, 9)), 3, 5), 3, 5, "E-TYPE-001", "", ""},
		{"an unknown attribute at itself, not its parent",
			at(compareExpr("<", at(attrRef("n"), 4, 2), at(attrRef("nope"), 4, 6)), 4, 2), 4, 6, "E-NAME-001", "nope", "attribute"},
		{"an unknown table at the table's name",
			func() model.Expr {
				e := at(in(at(attrRef("s"), 5, 3), "Nope", false), 5, 3)
				e.TablePos.Line, e.TablePos.Col = 5, 8
				return e
			}(),
			5, 8, "E-NAME-001", "Nope", "table"},
		{"an unknown function", at(call("ns:nope", lit(1)), 6, 1), 6, 1, "E-NAME-001", "ns:nope", "function"},
		{"an unknown capture in chain", at(call("chain", at(attrRef("ghost"), 7, 7)), 7, 1), 7, 7, "E-NAME-001", "ghost", "capture"},
		{"no position: a Go-API model", compareExpr("<", attrRef("s"), attrRef("n")), 0, 0, "E-TYPE-001", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := expr.Build(c.node, testScope)
			var e *expr.Error
			if !errors.As(err, &e) {
				t.Fatalf("want an *expr.Error, got %v", err)
			}
			if e.Code != c.code || e.Line != c.line || e.Col != c.col || e.Name != c.nameOf || e.What != c.what {
				t.Fatalf("got %s at %d:%d name %q what %q", e.Code, e.Line, e.Col, e.Name, e.What)
			}
		})
	}
}
