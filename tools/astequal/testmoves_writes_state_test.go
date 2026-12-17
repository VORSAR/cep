package main

import "testing"

// A function that keeps something between its calls is shared as memory is, whatever variable holds it.
func TestMoveOfATestRunningASharedFunctionThatKeepsStateIsRefused(t *testing.T) {
	t.Parallel()
	const count = "func counter() func() int { n := 0; return func() int { n++; return n } }\nvar next = counter()\n"
	const how, read = "runs a function that a call made", "_ = tbl; _ = counter()"
	const ctr = "type ctr struct{ n int }\nfunc (c *ctr) inc() int { c.n++; return c.n }\n"
	wantSharedCases(t, []sharedCase{
		{"in a list", count + "var tbl = []func() int{next}\n", "_ = tbl[0]()", read + "; _ = next", "p.tbl", how},
		{"given by a function", count + "func same() func() int { return next }\nvar tbl = same()\n", "_ = tbl()",
			read + "; _, _ = next, same()", "p.tbl", how},
		{"a method's value", ctr + "var one = &ctr{}\nvar tbl = one.inc\n", "_ = tbl()", "_, _ = tbl, one", "p.tbl", how},
		{"a method's value given by a function", ctr + "func counter() func() int { c := &ctr{}; return c.inc }\nvar tbl = counter()\n",
			"_ = tbl()", read + "; _ = ctr{}", "p.tbl", how},
		{"what a literal's pointer holds", "func counter() func() int { p := new(int); return func() int { *p++; return *p } }\nvar tbl = counter()\n",
			"_ = tbl()", read, "p.tbl", how},
		{"a library's", "var tbl = strings.NewReplacer(\"a\", \"b\").Replace\n", "_ = tbl(\"a\")", "_ = tbl", "p.tbl", how},
		{"a once function in a field", "type by struct{ b func() *prod.Box }\nvar tbl = by{" + onceName +
			".OnceValue(func() *prod.Box { return &prod.Box{N: 1} })}\n", "tbl.b().N = 2", "_ = by{}; _ = tbl.b().N", "p.tbl",
			"writes through tbl.b()"},
		{"one that holds what it is given", "func adder(by int) func(int) int { return func(n int) int { return n + by } }\nvar tbl = adder(1)\n",
			"_ = tbl(1)", "_ = tbl(2) + adder(1)(1)", "", ""},
		{"a once function in a field, read", "type by struct{ b func() *prod.Box }\nvar tbl = by{" + onceName +
			".OnceValue(func() *prod.Box { return &prod.Box{N: 1} })}\n", "_ = tbl.b().N", "_ = by{}; _ = tbl.b().N", "", ""},
		{"a list of plain functions", "func one() int { return 1 }\nvar tbl = []func() int{one, func() int { return 2 }}\n",
			"for _, f := range tbl { _ = f() }", "_ = tbl[0]() + one()", "", ""},
	})
}

// A library that asks an error what it wraps gets what its method gives.
func TestMoveOfATestWhoseErrorWrapsASharedOneIsRefused(t *testing.T) {
	t.Parallel()
	const own = "type myErr struct{ n int }\nfunc (e *myErr) Error() string { return \"e\" }\nvar errX error = &myErr{1}\n" +
		"type wrap struct{}\nfunc (w wrap) Error() string { return \"w\" }\nfunc (w wrap) Unwrap() error { return errX }\n"
	wantSharedCases(t, []sharedCase{
		{"written through", own, "if e, ok := errors.AsType[*myErr](wrap{}); ok { e.n = 2 }", "_ = wrap{}; _ = errX.(*myErr).n", "p.errX",
			"has the method (example.com/m/p.wrap).Unwrap, which a library may call"},
	})
}
