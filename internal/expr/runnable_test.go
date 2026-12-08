package expr_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/model"
)

// TestBuildRunnableRefusesAConstructThisReleaseCannotRun: BuildRunnable refuses, with a *NotRunnableError naming the construct, an expression that holds
// a node this release cannot evaluate — a text operator, count(), chain() — wherever it sits in the tree;
// it builds everything else exactly as Build does.
func TestBuildRunnableRefusesAConstructThisReleaseCannotRun(t *testing.T) {
	textOp := text("has_ci", attrRef("s"), model.TextOperand{Strings: []string{"x"}})
	refused := []struct {
		name string
		node model.Expr
		what string
	}{
		{"a text operator", textOp, "a text operator"},
		{"a text operator under `or`", or(textOp, compareExpr("==", attrRef("n"), lit(1))), "a text operator"},
		{"count", call("count"), "count()"},
		{"count in arithmetic", arith("+", call("count"), lit(1)), "count()"},
		{"chain", call("chain", attrRef("read"), attrRef("egress")), "chain()"},
	}
	for _, c := range refused {
		t.Run(c.name, func(t *testing.T) {
			if _, err := expr.Build(c.node, testScope); err != nil {
				t.Fatalf("Build: %v; the validator's typing must still accept it", err)
			}
			e, err := expr.BuildRunnable(c.node, testScope)
			nr, ok := errors.AsType[*expr.NotRunnableError](err)
			if !ok || e != nil {
				t.Fatalf("BuildRunnable = (%v, %v); want (nil, *NotRunnableError)", e, err)
			}
			if nr.What != c.what || !strings.Contains(err.Error(), c.what) {
				t.Errorf("NotRunnableError %q (%q); want What %q", nr.What, err, c.what)
			}
		})
	}
	runnable := []model.Expr{
		compareExpr("==", attrRef("n"), lit(1)),
		and(compareExpr(">", attrRef("n"), lit(0)), not(isNull(attrRef("s"), false))),
		call("coalesce", attrRef("s"), lit("x")),
	}
	for _, node := range runnable {
		if _, err := expr.BuildRunnable(node, testScope); err != nil {
			t.Errorf("BuildRunnable(%v) = %v; want it built", node.Kind, err)
		}
	}
	if _, err := expr.BuildRunnable(attrRef("nope"), testScope); err == nil || errors.Is(err, nil) {
		t.Errorf("an unknown name: %v; want Build's own error", err)
	} else if _, ok := errors.AsType[*expr.NotRunnableError](err); ok {
		t.Errorf("an unknown name gave a NotRunnableError; want Build's own error")
	}
}
