package main

import (
	"strings"
	"testing"
)

func TestMoveLeavingABuilderThatRangesOverAnEffectBehindDiffers(t *testing.T) {
	t.Parallel()
	const shared, loop = "var shared = []int{1}\n\n", "var builder = func() int {\n\tfor range ITER {\n\t}\n\treturn 1\n}()\n"
	for _, c := range []struct{ name, iterator, operand string }{
		{"a function", "func seq(yield func(int) bool) { shared[0] = 99 }\n\n", "seq"},
		{"a function variable", "var seq = func(yield func(int) bool) { shared[0] = 99 }\n\n", "seq"},
		{"a method value", "type rows struct{}\n\nfunc (rows) all(yield func(int) bool) { shared[0] = 99 }\n\n",
			"(rows{}).all"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			wantBuilderEffect(t, "", shared+c.iterator+replaceIter(loop, c.operand), "writes example.com/m/p_test.shared")
		})
	}
}

func TestMoveLeavingABuilderThatRangesOverAFunctionWithNoEffectBehindIsEqual(t *testing.T) {
	t.Parallel()
	wantNoHarnessLine(t, "", "func seq(yield func(int) bool) {}\n\nvar builder = func() int {\n\tfor range seq {\n"+
		"\t}\n\treturn 1\n}()\n")
}

// replaceIter is loop with its ITER placeholder replaced by operand.
func replaceIter(loop, operand string) string {
	return strings.Replace(loop, "ITER", operand, 1)
}
