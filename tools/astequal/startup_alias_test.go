package main

import (
	"slices"
	"testing"
)

// The alias cases leave p/data_test.go behind in the TestA move (harnessMoveSides): a builder that writes memory a
// package-level variable holds, reached through a call's result, a field, an element, a range or another local, is
// refused at both sides; one that writes only memory it made leaves the move's harness lines empty.

// stayingBuilderLines proves the plain TestA move from p to q beside p/data_test.go, which holds body after imports at
// both sides, and returns the move's harness lines that differ or are refused.
func stayingBuilderLines(t *testing.T, imports, body string) []string {
	t.Helper()
	bc, ac, b, a := harnessMoveSides(t, moveTestFile("p_test", "1"), moveTestFile("q_test", "1"),
		stayBehindFile, "p/data_test.go", stayingVar("p_test", imports, body))
	_, differ, refused := harnessLinesOf(t, bc, ac, b, a, helperCopy)
	return slices.Concat(differ, refused)
}

// wantBuilderEffect fails t unless the start-up precondition refuses p/data_test.go's builder, at both sides, for
// effect alone.
func wantBuilderEffect(t *testing.T, imports, body, effect string) {
	t.Helper()
	wantBuilderEffects(t, imports, body, [2]string{"builder", effect})
}

// wantBuilderEffects is wantBuilderEffect for each of several variables of p/data_test.go, name and effect, in source
// order.
func wantBuilderEffects(t *testing.T, imports, body string, effects ...[2]string) {
	t.Helper()
	_, _, b, a := harnessMoveSides(t, moveTestFile("p_test", "1"), moveTestFile("q_test", "1"),
		stayBehindFile, "p/data_test.go", stayingVar("p_test", imports, body))
	var want []string
	for _, sideName := range []string{"before", "after"} {
		for _, e := range effects {
			want = append(want, effectOf(sideName, "p/data_test.go", e[0], e[1]))
		}
	}
	wantStartupRefused(t, b.files, a.files, want...)
}

// wantNoHarnessLine fails t when the move reports any harness line for the staying file.
func wantNoHarnessLine(t *testing.T, imports, body string) {
	t.Helper()
	if lines := stayingBuilderLines(t, imports, body); len(lines) > 0 {
		t.Errorf("lines %q, want none", lines)
	}
}

// sharedSlice is a package-level slice of p's test files and a function returning it.
const sharedSlice = "var shared = []int{1, 2, 3}\n\nfunc get() []int { return shared }\n\n"

// Run with go test, the call's-result case passes before the move and, moved, TestA reads shared as [1 2 3] where the
// builder had made it [99 2 3].
func TestMoveLeavingABuilderThatWritesThroughAnAliasBehindIsRefused(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, body, effect string }{
		{"a call's result", "var builder = func() int { s := get(); s[0] = 99; return 1 }()\n", "writes through s"},
		{"a field", "var builder = func() int { var h struct{ s []int }; h.s = shared; h.s[0] = 99; return 1 }()\n",
			"writes through h.s"},
		{"an element", "var builder = func() int { var a [1][]int; a[0] = shared; a[0][0] = 99; return 1 }()\n",
			"writes through a[0]"},
		{"a range over a call's result", "func rows() [][]int { return [][]int{shared} }\n\n" +
			"var builder = func() int {\n\tfor _, r := range rows() {\n\t\tr[0] = 99\n\t}\n\treturn 1\n}()\n",
			"writes through r"},
		{"clear", "var builder = func() int { clear(get()); return 1 }()\n", "calls clear on get()"},
		{"append", "var builder = func() int { _ = append(get()[:1], 9); return 1 }()\n",
			"calls append on get()[:1]"},
		{"copy", "var builder = func() int { copy(get(), []int{9}); return 1 }()\n", "calls copy into get()"},
		{"a helper", "func touch() { s := get(); s[0] = 99 }\n\nvar builder = func() int { touch(); return 1 }()\n",
			"calls example.com/m/p_test.touch: writes through s"},
		{"another local", "var builder = func() int {\n\tvar st struct{ s []int }\n\tp := &st\n\tp.s = shared\n" +
			"\tst.s[0] = 99\n\treturn 1\n}()\n", "writes through p"},
		{"a pointer to a local", "var builder = func() int {\n\tvar st struct{ s []int }\n\tst.s = shared\n" +
			"\tp := &st\n\tp.s[0] = 99\n\treturn 1\n}()\n", "writes through p.s"},
		{"a field of a pointer", "var builder = func() int {\n\tp := &struct{ s []int }{}\n\tp.s = shared\n" +
			"\tp.s[0] = 99\n\treturn 1\n}()\n", "writes through p.s"},
		{"a literal's parameter set later in the loop", "var builder = func() int {\n\tvar y []int\n" +
			"\tfor i := range 2 {\n\t\tif i == 1 {\n\t\t\ty[0] = 99\n\t\t}\n\t\tfunc(s []int) { y = s }(shared)\n" +
			"\t}\n\treturn 1\n}()\n", "writes through y"},
		{"a type switch", "var builder = func() int {\n\tvar v any = shared\n\tswitch x := v.(type) {\n" +
			"\tcase []int:\n\t\tx[0] = 99\n\t}\n\treturn 1\n}()\n", "writes through x"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			wantBuilderEffect(t, "", sharedSlice+c.body, c.effect)
		})
	}
}

func TestMoveLeavingABuilderThatWritesOnlyMemoryItMadeBehindIsEqual(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, body string }{
		{"make", "var builder = func() int { s := make([]int, 3); s[0] = 99; return len(s) }()\n"},
		{"a field set from a literal", "var builder = func() int {\n\tvar h struct{ s []int }\n\th.s = []int{1}\n" +
			"\th.s[0] = 99\n\treturn 1\n}()\n"},
		{"an element set from make", "var builder = func() int {\n\tvar a [1][]int\n\ta[0] = make([]int, 1)\n" +
			"\ta[0][0] = 9\n\treturn 1\n}()\n"},
		{"a copy", "var builder = func() int {\n\tbuf := make([]int, 3)\n\tcopy(buf, shared)\n\tbuf[0] = 99\n" +
			"\treturn len(buf)\n}()\n"},
		{"an append to nil", "var builder = func() int {\n\tout := append([]int(nil), shared...)\n\tout[0] = 99\n" +
			"\treturn len(out)\n}()\n"},
		{"a field of a pointer set from shared", "var builder = func() int {\n\tp := &struct{ s []int }{}\n" +
			"\tp.s = shared\n\treturn len(p.s)\n}()\n"},
		{"an append to a local holding shared", "var builder = func() int {\n\tout := make([][]int, 1)\n" +
			"\tout[0] = shared\n\tout = append(out, nil)\n\treturn len(out)\n}()\n"},
		{"a range over a literal", "var builder = func() int {\n\tfor _, r := range [][]int{{1}} {\n" +
			"\t\tr[0] = 99\n\t}\n\treturn 1\n}()\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			wantNoHarnessLine(t, "", sharedSlice+c.body)
		})
	}
}
