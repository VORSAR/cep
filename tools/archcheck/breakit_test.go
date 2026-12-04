package main

import (
	"strings"
	"testing"
)

// Every local name of an import, and the exact names a fence allows: archcheck's named purity exceptions, the expr
// fences and the clock rule read a second import name and a dot import too, and the expr -> model fence admits no
// prefix match (ADR-0015 §2).

// wantFindingAll fails unless some finding holds every needle.
func wantFindingAll(t *testing.T, got []string, needles ...string) {
	t.Helper()
	for _, f := range got {
		all := true
		for _, n := range needles {
			all = all && strings.Contains(f, n)
		}
		if all {
			return
		}
	}
	t.Fatalf("want a finding containing all of %q, got %q", needles, got)
}

// ADR-0015 §2: internal/table may use only sync.Mutex and atomic.Pointer, and internal/event only sync.Pool. Go
// accepts a second import of the same path under another name, and a blank first import, so namedSync must check
// the selectors on every local name: sync.WaitGroup, sync.RWMutex and atomic.Int64 behind a second name are
// findings.
func TestBreakitNamedSyncSecondImportName(t *testing.T) {
	cases := []struct{ path, src, banned string }{
		{"internal/table/x.go", "package table\nimport (\n\"sync\"\ns2 \"sync\"\n)\ntype T struct {\nmu sync.Mutex\nwg s2.WaitGroup\n}\n", "WaitGroup"},
		{"internal/table/x.go", "package table\nimport (\n\"sync/atomic\"\na2 \"sync/atomic\"\n)\ntype V struct{}\ntype T struct {\np atomic.Pointer[V]\nn a2.Int64\n}\n", "Int64"},
		{"internal/table/x.go", "package table\nimport (\n_ \"sync\"\ns \"sync\"\n)\ntype T struct{ wg s.WaitGroup }\n", "WaitGroup"},
		{"internal/event/x.go", "package event\nimport (\n\"sync\"\ns2 \"sync\"\n)\nvar pool = sync.Pool{}\ntype T struct{ mu s2.RWMutex }\n", "RWMutex"},
	}
	for _, c := range cases {
		t.Run(c.path+"/"+c.banned, func(t *testing.T) {
			wantFindingAll(t, checkNamed(t, c.path, c.src), "purity:", c.banned)
		})
	}
}

// rules.json "fences": internal/expr's production code may use table.Version only. A second import of
// internal/table under another name is fenced too, so expr's production code cannot build and write a table
// through it.
func TestBreakitExprFenceSecondImportName(t *testing.T) {
	src := "package expr\nimport (\n\"" + mod + "internal/table\"\nt2 \"" + mod + "internal/table\"\n)\n" +
		"func f(v *table.Version) error {\n_ = v.Len()\ntb, _ := t2.New(\"T\", nil, nil)\nreturn tb.Upsert(nil)\n}\n"
	wantFindingAll(t, check(t, "internal/expr/x.go", src), "fence:", "New")
}

// rules.json "fences": internal/expr reads the model's expression node only. A fence prefix "Lit" would also admit
// model.LitValue and model.LitType, internal/model's literal helpers, so expr could convert literals through the
// model with no finding; both are findings. model.Literal, the eight LitX constants and the ExprX constants stay
// allowed.
func TestBreakitExprFenceLitPrefix(t *testing.T) {
	t.Parallel()
	imp := "import \"" + mod + "internal/model\"\n"
	for _, c := range []struct{ path, ident string }{
		{"internal/expr/x.go", "LitValue"},
		{"internal/expr/x.go", "LitType"},
		{"internal/expr/x_test.go", "LitValue"},
		{"internal/expr/x_test.go", "LitType"},
	} {
		t.Run(c.path+"/"+c.ident, func(t *testing.T) {
			t.Parallel()
			src := "package expr\n" + imp + "var _ = model." + c.ident + "\n"
			wantFindingAll(t, check(t, c.path, src), "fence:", "not model."+c.ident)
		})
	}
	t.Run("Literal, the eight LitX constants and ExprAnd", func(t *testing.T) {
		t.Parallel()
		src := "package expr\n" + imp + "var _ = []any{model.Literal{}, model.ExprAnd, model.LitBool, model.LitDuration, " +
			"model.LitFloat, model.LitInt, model.LitNull, model.LitParam, model.LitString, model.LitTimestamp}\n"
		wantNone(t, check(t, "internal/expr/x.go", src))
	})
}

// ADR-0015 §2.2's clock rule: a package that may import time but not read the wall clock (here internal/plan)
// cannot read it through a second import name either: clock() checks every local name of "time".
func TestBreakitClockSecondImportName(t *testing.T) {
	src := "package plan\nimport (\n\"time\"\nt2 \"time\"\n)\nvar _ = time.Duration(0)\nfunc f() int64 { return t2.Now().UnixNano() }\n"
	wantFindingAll(t, check(t, "internal/plan/x.go", src), "clock:", "Now")
}

// rules.json "fences": a dot-import of a fenced package is fenced too. A dot-import has no qualifier for fences()
// to match, so without this check internal/expr's production code could call table.New and write the table with no
// finding, and model.App would pass as App under the expr -> model fence.
func TestBreakitFenceDotImport(t *testing.T) {
	t.Run("expr dot-imports table", func(t *testing.T) {
		src := "package expr\nimport . \"" + mod + "internal/table\"\nfunc f() error {\ntb, _ := New(\"T\", nil, nil)\nreturn tb.Upsert(nil)\n}\n"
		wantFindingAll(t, check(t, "internal/expr/x.go", src), "internal/table")
	})
	t.Run("expr dot-imports model", func(t *testing.T) {
		src := "package expr\nimport . \"" + mod + "internal/model\"\nvar _ = App{}\n"
		wantFindingAll(t, check(t, "internal/expr/x.go", src), "internal/model")
	})
}
