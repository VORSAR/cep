package main

import "testing"

// A function literal that calls itself is held by a local declared before it is given one: with no value, it holds no
// function.
func TestMoveOfATestWalkingASharedTreeByARecursiveFunction(t *testing.T) {
	t.Parallel()
	const tree = "type node struct{ n int; kids []*node }\nvar tbl = &node{1, []*node{{2, nil}}}\n"
	const sum = "var walk func(*node) int\n\twalk = func(n *node) int {\n\t\ts := n.n\n\t\tfor _, k := range n.kids { " +
		"s += walk(k) }\n\t\treturn s\n\t}\n\t"
	wantSharedCases(t, []sharedCase{
		{"that reads", tree, sum + "_ = walk(tbl)", "_ = tbl.n", "", ""},
		{"that writes", tree, "var walk func(*node)\n\twalk = func(n *node) { n.n = 2; for _, k := range n.kids { walk(k) } }\n\twalk(tbl)",
			"_ = tbl.n", "p.tbl", "writes through n"},
		{"in a helper both tests run", tree + "func sum(n *node) int {\n\t" + sum + "return walk(n)\n}\n", "_ = sum(tbl)",
			"_ = sum(tbl)", "", ""},
		{"never given one", tree, "var walk func(*node)\n\tif walk != nil { walk(tbl) }", "_ = tbl.n", "", ""},
	})
}

// A parameter holds what each call gives it, whichever way the call names the function, and what the code sets it to.
func TestMoveOfATestVisitingASharedVariableByAParameterIsRefused(t *testing.T) {
	t.Parallel()
	const reg, first, set = "var reg = prod.NewReg()\n", "_ = reg.First().N", "func(b *prod.Box) { b.N = 2 }"
	const visit = "type box struct{ n int }\nvar tbl = []*box{{1}}\nfunc visit(f func(*box)) {\n\tif f == nil { f = " +
		"func(b *box) { b.n = 2 } }\n\tfor _, b := range tbl { f(b) }\n}\n"
	wantSharedCases(t, []sharedCase{
		{"a method named by its type", reg, "(*prod.Reg).Each(reg, " + set + ")", first, "p.reg", "writes through b"},
		{"a method named by its type, that reads", reg, "(*prod.Reg).Each(reg, prod.Look)", first, "", ""},
		{"a default", visit, "visit(nil)", "visit(func(*box) {})", "p.tbl", "writes through b"},
		{"a literal's default", visit, "v := func(f func(*box)) { if f == nil { f = func(*box) {} }; f(tbl[0]) }\n\t" +
			"v(func(b *box) { b.n = 2 })", "visit(func(*box) {})", "p.tbl", "hands it to the function f, which may be any"},
		{"two results", visit + "func two() (int, func(*box)) { return 1, func(b *box) { b.n = 2 } }\n" +
			"func each(_ int, f func(*box)) { f(tbl[0]) }\n", "each(two())", "each(two()); visit(func(*box) {})", "p.tbl",
			"gives example.com/m/p.each the results of two()"},
	})
}
