package main

import (
	"go/token"
	"testing"
)

// initOrderRefusalP and the test-order refusals of package example.com/m/p, as the order rule writes them.
const initOrderRefusalP = "package example.com/m/p: variable initialisation order differs"

// effectSource is p/a.go: effect has a side effect, and vars declares package variables from line 5 on.
func effectSource(vars string) string {
	return "package p\n\nfunc effect(s string) int { println(s); return len(s) }\n\n" + vars
}

func TestRenamedVariableInitialisationOrderSwappedRefused(t *testing.T) {
	t.Parallel()
	first, second := "var first = effect(\"a\")\n", "var second = effect(\"b\")\n"
	wantRenamed(t, nil, []string{"p/a.go", effectSource(first + second)},
		[]string{"p/a.go", effectSource(second + first)}, 2, initOrderRefusalP)
}

func TestRenamedVariableMovedToEarlierFileRefused(t *testing.T) {
	t.Parallel()
	first, second := "var first = effect(\"a\")\n", "var second = effect(\"b\")\n"
	wantRenamed(t, nil, []string{"p/a.go", effectSource(first), "p/b.go", "package p\n\n" + second},
		[]string{"p/a.go", effectSource(second), "p/b.go", "package p\n\n" + first}, 2, initOrderRefusalP)
}

func TestRenamedVariableOrderOfATestVariantRefused(t *testing.T) {
	t.Parallel()
	first, second := "var first = effect(\"a\")\n", "var second = effect(\"b\")\n"
	wantRenamed(t, nil, []string{"p/a.go", effectSource(""), "p/b_test.go", "package p\n\n" + first + second},
		[]string{"p/a.go", effectSource(""), "p/b_test.go", "package p\n\n" + second + first}, 2, initOrderRefusalP)
}

func TestRenamedExternalTestVariableOrderRefused(t *testing.T) {
	t.Parallel()
	const effect = "package p_test\n\nfunc effect(s string) int { println(s); return len(s) }\n\n"
	first, second := "var first = effect(\"a\")\n", "var second = effect(\"b\")\n"
	wantRenamed(t, nil, []string{"p/b_test.go", effect + first + second},
		[]string{"p/b_test.go", effect + second + first}, 2,
		"package example.com/m/p_test: variable initialisation order differs")
}

// TestRenamedUnitWithoutFilesEqual: go list names a directory holding only external tests as a package of no files.
func TestRenamedUnitWithoutFilesEqual(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	sides := [2]side{}
	for i := range sides {
		sides[i] = module(t, fset, "p/b_test.go", "package p_test\n\nvar Only = 1\n")
		sides[i].units = append(sides[i].units, unit{path: pkgP, variant: pkgP})
	}
	v, err := compareRenamed(sides[0], sides[1], &renameMap{}, fset)
	if err != nil || renamedExit(v) != 0 {
		t.Fatalf("compareRenamed: exit %d (%v), refused %q, differ %q; want exit 0", renamedExit(v), err, v.refused, v.differ)
	}
}

// TestRenamedBlankVariablesAcrossContextsRefused: the two blank variables are in different contexts (one file has a
// build constraint), so each context's own numbering stays the same when the files swap places.
func TestRenamedBlankVariablesAcrossContextsRefused(t *testing.T) {
	t.Parallel()
	const tagged = "//go:build go1.21\n\n"
	wantRenamed(t, nil, []string{
		"p/a.go", effectSource("var _ = effect(\"a\")\n"), "p/b.go", tagged + "package p\n\nvar _ = effect(\"b\")\n",
	}, []string{
		"p/a.go", tagged + "package p\n\nvar _ = effect(\"b\")\n", "p/b.go", effectSource("var _ = effect(\"a\")\n"),
	}, 2, initOrderRefusalP)
}

// TestRenamedDeclarationsMovedWithoutInitOrderChangeEqual: constants, functions, a variable with no initialiser and a
// variable whose dependency fixes its place move; types.Info.InitOrder is base, total on both sides.
func TestRenamedDeclarationsMovedWithoutInitOrderChangeEqual(t *testing.T) {
	t.Parallel()
	wantRenamed(t, nil, []string{"p/a.go",
		"package p\n\nconst limit = 1\n\nconst size = 2\n\nvar plain int\n\nvar base = limit\n\nvar total = base + size\n\n" +
			"func F() int { return total + plain }\n"},
		[]string{"p/a.go",
			"package p\n\nvar total = base + size\n\nfunc F() int { return total + plain }\n\nconst size = 2\n\n" +
				"var base = limit\n\nvar plain int\n\nconst limit = 1\n"}, 0)
}

func TestRenamedInitialiserRenamedInPlaceEqual(t *testing.T) {
	t.Parallel()
	source := func(name string) string {
		return effectSource("var " + name + " = effect(\"a\")\n\nvar last = effect(\"b\") + " + name + "\n")
	}
	wantRenamed(t, []string{"Old", "New"}, []string{"p/a.go", source("Old")}, []string{"p/a.go", source("New")}, 0)
}

func TestRenamedInitialiserRenamedAndSwappedRefused(t *testing.T) {
	t.Parallel()
	wantRenamed(t, []string{"Old", "New"},
		[]string{"p/a.go", effectSource("var Old = effect(\"a\")\n\nvar last = effect(\"b\")\n")},
		[]string{"p/a.go", effectSource("var last = effect(\"b\")\n\nvar New = effect(\"a\")\n")}, 2, initOrderRefusalP)
}

func TestRenamedInitFunctionsSwappedUnequal(t *testing.T) {
	t.Parallel()
	first, second := "func init() { println(1) }\n\n", "func init() { println(2) }\n\n"
	wantRenamed(t, nil, []string{"p/a.go", "package p\n\n" + first + second},
		[]string{"p/a.go", "package p\n\n" + second + first}, 1,
		"p: func example.com/m/p.init@1 differs", "p: func example.com/m/p.init@2 differs")
}

func TestRenamedInitFunctionMovedToEarlierFileUnequal(t *testing.T) {
	t.Parallel()
	first, second := "func init() { println(1) }\n", "func init() { println(2) }\n"
	const other = "package p\n\nvar Kept = 1\n"
	wantRenamed(t, nil, []string{"p/a.go", other, "p/b.go", "package p\n\n" + first, "p/c.go", "package p\n\n" + second},
		[]string{"p/a.go", other + "\n" + second, "p/b.go", "package p\n\n" + first, "p/c.go", "package p\n"}, 1,
		"p: func example.com/m/p.init@1 differs", "p: func example.com/m/p.init@2 differs")
}

// goTestSource is a _test.go file of package p importing testing and holding body.
func goTestSource(body string) string { return "package p\n\nimport \"testing\"\n\n" + body }

func TestRenamedTestFunctionOrderRefused(t *testing.T) {
	t.Parallel()
	for kind, parameter := range map[string]string{
		"Test": "t *testing.T", "Benchmark": "b *testing.B", "Fuzz": "f *testing.F", "Example": "",
	} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			body := func(name string) string {
				return "func " + kind + name + "(" + parameter + ") {\n\tprintln()\n\t// Output: x\n}\n\n"
			}
			const anchor = "var anchor testing.TB\n\n"
			refusal := "package example.com/m/p: " + kind + " function order differs"
			wantRenamed(t, nil, []string{"p/a_test.go", goTestSource(anchor + body("A") + body("B"))},
				[]string{"p/a_test.go", goTestSource(anchor + body("B") + body("A"))}, 2, refusal)
			other := func(body string) string { return "package p\n\nimport \"testing\"\n\nvar other testing.TB\n\n" + body }
			wantRenamed(t, nil,
				[]string{"p/a_test.go", goTestSource(anchor + body("A")), "p/b_test.go", other(body("B"))},
				[]string{"p/a_test.go", goTestSource(anchor), "p/b_test.go", other(body("B") + body("A"))}, 2, refusal)
		})
	}
}

// TestRenamedTestMovedPastOtherKindsEqual: go test runs tests, benchmarks and fuzz targets as separate lists, and
// TestMain and a helper are in none, so moving past one of another kind changes no order.
func TestRenamedTestMovedPastOtherKindsEqual(t *testing.T) {
	t.Parallel()
	const test, benchmark = "func TestA(t *testing.T) {}\n\n", "func BenchmarkA(b *testing.B) {}\n\n"
	const testMain, helper = "func TestMain(m *testing.M) {}\n\n", "func helper() {}\n\n"
	wantRenamed(t, nil, []string{"p/a_test.go", goTestSource(test + benchmark + testMain + helper)},
		[]string{"p/a_test.go", goTestSource(helper + testMain + benchmark + test)}, 0)
}

func TestRenamedExampleOutputChangedUnequal(t *testing.T) {
	t.Parallel()
	source := func(comment string) []string {
		return []string{"p/a_test.go", "package p\n\nfunc ExampleF() {\n\tprintln(1)\n" + comment + "}\n"}
	}
	const output = "\t// Output: 1\n"
	for name, comment := range map[string]string{
		"removed": "", "changed": "\t// Output: 2\n", "unordered": "\t// Unordered output: 1\n",
		"emptied": "\t// Output:\n", "not last": output + "\n\t// done\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			const differs = "p [test]: func example.com/m/p.ExampleF differs"
			wantRenamed(t, nil, source(output), source(comment), 1, differs)
			wantRenamed(t, nil, source(comment), source(output), 1, differs)
		})
	}
	t.Run("kept", func(t *testing.T) {
		t.Parallel()
		wantRenamed(t, nil, source("\t// one\n\n"+output), source("\t// another\n\n"+output), 0)
	})
}
