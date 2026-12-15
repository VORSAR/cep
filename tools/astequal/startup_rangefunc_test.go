package main

import (
	"strings"
	"testing"
)

func TestMoveLeavingABuilderThatRangesOverAnEffectBehindIsRefused(t *testing.T) {
	t.Parallel()
	var cases []startupCase
	const shared, loop = "var shared = []int{1}\n\n", "var builder = func() int {\n\tfor range ITER {\n\t}\n\treturn 1\n}()\n"
	for _, c := range []struct{ name, iterator, operand string }{
		{"a function", "func seq(yield func(int) bool) { shared[0] = 99 }\n\n", "seq"},
		{"a function variable", "var seq = func(yield func(int) bool) { shared[0] = 99 }\n\n", "seq"},
		{"a method value", "type rows struct{}\n\nfunc (rows) all(yield func(int) bool) { shared[0] = 99 }\n\n",
			"(rows{}).all"},
	} {
		cases = append(cases, builderCase(c.name, "", shared+c.iterator+replaceIter(loop, c.operand),
			builderEffect("ranges over a function")))
	}
	wantStartupRefused(t, cases...)
}

// A range over a function calls it back and forth with the loop's body, which the rule does not follow, whatever the
// function does.
func TestMoveLeavingABuilderThatRangesOverAFunctionWithNoEffectBehindIsRefused(t *testing.T) {
	t.Parallel()
	wantStartupRefused(t, builderCase("an empty iterator", "", "func seq(yield func(int) bool) {}\n\n"+
		"var builder = func() int {\n\tfor range seq {\n\t}\n\treturn 1\n}()\n", builderEffect("ranges over a function")))
}

// replaceIter is loop with its ITER placeholder replaced by operand.
func replaceIter(loop, operand string) string {
	return strings.Replace(loop, "ITER", operand, 1)
}

// Run with go test, the operand case passes before the move and, moved, TestA receives the value the builder left
// behind had drained from ch.
func TestMoveLeavingABuilderThatRangesOverAChannelBehindIsRefused(t *testing.T) {
	t.Parallel()
	var cases []startupCase
	const ch = "var ch = func() chan int { c := make(chan int, 1); c <- 1; return c }()\n\n"
	for _, c := range []struct{ name, body, effect string }{
		{"a package-level channel", "var builder = func() int {\n\tfor v := range ch {\n\t\treturn v\n\t}\n" +
			"\treturn 0\n}()\n", "ranges over a channel"},
		{"a call's result", "func get() chan int { return ch }\n\nvar builder = func() int {\n" +
			"\tfor range get() {\n\t\treturn 1\n\t}\n\treturn 0\n}()\n", "ranges over a channel"},
		{"a type parameter", "func drain[C ~chan int](c C) int {\n\tfor v := range c {\n\t\treturn v\n\t}\n" +
			"\treturn 0\n}\n\nvar builder = drain(ch)\n", "calls example.com/m/p_test.drain: ranges over a type parameter that " +
			"may be a channel or a function"},
	} {
		cases = append(cases, builderCase(c.name, "", ch+c.body, [2]string{"ch", "sends on a channel"},
			builderEffect(c.effect)))
	}
	wantStartupRefused(t, cases...)
}

// A builder can range over a channel it made only after a send and a close, each an effect of its own, so no
// effect-free builder ranges over a channel; a range over a package-level slice only reads it.
func TestMoveLeavingABuilderThatRangesOverASliceBehindIsEqual(t *testing.T) {
	t.Parallel()
	wantNoHarnessLine(t, "", sharedSlice+"var builder = func() int {\n\tn := 0\n\tfor _, v := range shared {\n"+
		"\t\tn += v\n\t}\n\treturn n\n}()\n")
}
