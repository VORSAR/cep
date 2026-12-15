package main

import "testing"

// mutualRecursion are two test-file functions calling each other: f writes count when n is 0, so a call of either
// writes it.
const mutualRecursion = "\nvar count int\n\nfunc f(n int) int {\n\tif n == 0 {\n\t\tcount++\n\t\treturn count\n\t}\n" +
	"\treturn g(n - 1)\n}\n\nfunc g(n int) int { return f(n) }\n"

func TestMoveLeavingABuilderThatCallsIntoMutualRecursionBehindIsRefused(t *testing.T) {
	t.Parallel()
	const f = "calls example.com/m/p_test.f: writes example.com/m/p_test.count"
	wantStartupRefused(t, builderCase("mutual recursion", "", mutualRecursion+"\nvar first = f(1)\n\nvar builder = g(1)\n", [2]string{"first", f},
		builderEffect("calls example.com/m/p_test.g: "+f)))
}

// Run with go test, the reshape passes before and, after it, c and d read 3 and 2 where they read 2 and 3.
func TestReshapeReorderingVariablesThatCallIntoMutualRecursionIsRefused(t *testing.T) {
	t.Parallel()
	const first, c, d = "\nvar first = f(1)\n", "\nvar c = g(1)\n", "\nvar d = f(1)\n"
	for _, moved := range []string{c, "\nvar c = f(1)\n"} {
		wantReshapeExit(t, orderSplitCase("", "", mutualRecursion+first+moved+d, mutualRecursion+first+d, moved).run(t),
			2, initOrderRefusalP)
	}
}
