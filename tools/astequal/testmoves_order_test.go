package main

import (
	"go/token"
	"slices"
	"strings"
	"testing"
)

// varFile is a test file of package pkg declaring each of vars ("t0 = int64(0)") in order, then funcs.
func varFile(pkg string, vars []string, funcs string) string {
	src := "package " + pkg + "\n\nimport \"testing\"\n"
	for _, v := range vars {
		src += "\nvar " + v + "\n"
	}
	return src + funcs
}

// mainFile is a test file of package pkg holding only TestMain.
func mainFile(pkg string) string {
	return "package " + pkg + "\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) { m.Run() }\n"
}

// varMoveOutcome proves m over module sides holding the before and after path, source pairs, every test file changed.
func varMoveOutcome(t *testing.T, m *renameMap, before, after []string) renameOutcome {
	t.Helper()
	fset := token.NewFileSet()
	b, a := module(t, fset, before...), module(t, fset, after...)
	notTest := func(name string) bool { return !strings.HasSuffix(name, "_test.go") }
	b.changed, a.changed = slices.DeleteFunc(b.changed, notTest), slices.DeleteFunc(a.changed, notTest)
	o, err := compareKindSides(b, a, m, fset)
	if err != nil {
		t.Fatalf("compareKindSides: %v", err)
	}
	return o
}

// varCopy moves TestA from p to q, copying each named var of p_test to q_test.
func varCopy(names ...string) *renameMap {
	mv := testMove{from: "p", to: "q", decls: []string{"p/p_test.TestA"}}
	for _, n := range names {
		mv.copies = append(mv.copies, pathMove{from: "p/p_test." + n, to: "q/q_test." + n})
	}
	return &renameMap{schema: 2, moves: []testMove{mv}}
}

// The source p_test at both sides: t0 and t1 initialise in that order; TestA reads both and moves, TestB stays.
var (
	pVars    = []string{"t0 = int64(0)", "t1 = int64(1)"}
	testA    = "\nfunc TestA(t *testing.T) { _, _ = t0, t1 }\n"
	testB    = "\nfunc TestB(t *testing.T) { _, _ = t0, t1 }\n"
	pBefore  = varFile("p_test", pVars, testA+testB)
	pAfter   = varFile("p_test", pVars, testB)
	qQ0Q1    = varFile("q_test", []string{"q0 = int64(10)", "q1 = int64(11)"}, "\nfunc TestQ(t *testing.T) { _, _ = q0, q1 }\n")
	qQ1Q0    = varFile("q_test", []string{"q1 = int64(11)", "q0 = int64(10)"}, "\nfunc TestQ(t *testing.T) { _, _ = q0, q1 }\n")
	arriving = varFile("q_test", pVars, testA)
	reversed = varFile("q_test", []string{"t1 = int64(1)", "t0 = int64(0)"}, testA)
)

// noOutcome fails unless o neither differs nor refuses.
func noOutcome(t *testing.T, o renameOutcome) {
	t.Helper()
	if len(o.differ)+len(o.refused) > 0 {
		t.Fatalf("differ %q, refused %q; want neither", o.differ, o.refused)
	}
}

// refusedOnly fails unless o refuses exactly want and differs in nothing.
func refusedOnly(t *testing.T, o renameOutcome, want ...string) {
	t.Helper()
	if len(o.differ) > 0 || !slices.Equal(o.refused, want) {
		t.Fatalf("differ %q, refused %q; want refused %q alone", o.differ, o.refused, want)
	}
}

func TestCopiedVarArrivingBesideOnlyTestMainIsEqual(t *testing.T) {
	t.Parallel()
	o := varMoveOutcome(t, varCopy("t0", "t1"),
		[]string{"p/main_test.go", mainFile("p_test"), "p/a_test.go", pBefore, "q/main_test.go", mainFile("q_test")},
		[]string{"p/main_test.go", mainFile("p_test"), "p/a_test.go", pAfter, "q/main_test.go", mainFile("q_test"),
			"q/a_test.go", arriving})
	noOutcome(t, o)
}

func TestCopiedVarArrivingAfterTheDestinationsOwnVarsIsEqual(t *testing.T) {
	t.Parallel()
	o := varMoveOutcome(t, varCopy("t0", "t1"),
		[]string{"p/a_test.go", pBefore, "q/b_test.go", qQ0Q1},
		[]string{"p/a_test.go", pAfter, "q/b_test.go", qQ0Q1, "q/z_test.go", arriving})
	noOutcome(t, o)
}

func TestArrivalThatSwapsTwoExistingVarsIsRefused(t *testing.T) {
	t.Parallel()
	// q0 and q1 read qBase, so their order counts (a variable with no effect and no read may change its place).
	q := func(vars ...string) string {
		return varFile("q_test", append([]string{"qBase = int64(10)"}, vars...),
			"\nfunc TestQ(t *testing.T) { _, _ = q0, q1 }\n")
	}
	o := varMoveOutcome(t, varCopy("t0", "t1"),
		[]string{"p/a_test.go", pBefore, "q/b_test.go", q("q0 = qBase", "q1 = qBase + 1")},
		[]string{"p/a_test.go", pAfter, "q/b_test.go", q("q1 = qBase + 1", "q0 = qBase"), "q/z_test.go", arriving})
	refusedOnly(t, o, "package example.com/m/q_test: variable initialisation order differs")
}

// movedVar moves TestA and t0 from p to q, p keeping tBase, t1 and t2 (in the order left) for TestB; t1 and t2 read
// tBase, so their order counts (a variable with no effect and no read may change its place).
func movedVar(t *testing.T, left []string) renameOutcome {
	t.Helper()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p_test.TestA",
		"p/p_test.t0"}}}}
	keepB := "\nfunc TestB(t *testing.T) { _, _ = t1, t2 }\n"
	return varMoveOutcome(t, m,
		[]string{"p/a_test.go", varFile("p_test", []string{"t0 = int64(0)", "tBase = int64(5)", "t1 = tBase + 1",
			"t2 = tBase + 2"},
			"\nfunc TestA(t *testing.T) { _ = t0 }\n"+keepB), "q/b_test.go", qQ0Q1},
		[]string{"p/a_test.go", varFile("p_test", left, keepB), "q/b_test.go", qQ0Q1,
			"q/z_test.go", varFile("q_test", []string{"t0 = int64(0)"}, "\nfunc TestA(t *testing.T) { _ = t0 }\n")})
}

func TestMovedVarBetweenExistingUnitsIsEqual(t *testing.T) {
	t.Parallel()
	noOutcome(t, movedVar(t, []string{"tBase = int64(5)", "t1 = tBase + 1", "t2 = tBase + 2"}))
}

func TestMovedVarWithASwapAtItsSourceIsRefused(t *testing.T) {
	t.Parallel()
	refusedOnly(t, movedVar(t, []string{"tBase = int64(5)", "t2 = tBase + 2", "t1 = tBase + 1"}),
		"package example.com/m/p_test: variable initialisation order differs")
}

// reversedArrivals is the refusal of t0 and t1 arriving in q_test in the reverse of their order in p_test.
const reversedArrivals = "order p -> q: the arriving variables initialise in another order: " +
	"before [p_test.t0 p_test.t1]; after [q_test.t1 q_test.t0]"

// placed are TestA and the variables t0 and t1 in the order given, each initialised by init, in a test file of pkg.
func placed(pkg, init, first, second, funcs string) string {
	return counterFile(pkg, []string{first + " = " + init, second + " = " + init}, funcs)
}

func TestArrivalsInReversedOrderInAnExistingUnitAreRefused(t *testing.T) {
	t.Parallel()
	const seven = "c.Seven()"
	o := varMoveOutcome(t, varCopy("t0", "t1"),
		[]string{"c/c.go", counterProd, "p/a_test.go", placed("p_test", seven, "t0", "t1", testA+testB), "q/b_test.go", qQ0Q1},
		[]string{"c/c.go", counterProd, "p/a_test.go", placed("p_test", seven, "t0", "t1", testB), "q/b_test.go", qQ0Q1,
			"q/z_test.go", placed("q_test", seven, "t1", "t0", testA)})
	refusedOnly(t, o, reversedArrivals)
}

func TestArrivalsInReversedOrderInANewUnitAreRefused(t *testing.T) {
	t.Parallel()
	const seven = "c.Seven()"
	o := varMoveOutcome(t, varCopy("t0", "t1"),
		[]string{"c/c.go", counterProd, "p/a_test.go", placed("p_test", seven, "t0", "t1", testA+testB)},
		[]string{"c/c.go", counterProd, "p/a_test.go", placed("p_test", seven, "t0", "t1", testB),
			"q/a_test.go", placed("q_test", seven, "t1", "t0", testA)})
	refusedOnly(t, o, reversedArrivals)
}

// Arrivals whose values depend on no variable and no call the order check cannot follow give them at any place.
func TestOrderFreeArrivalsInAnotherOrderAreEqual(t *testing.T) {
	t.Parallel()
	for _, destination := range [][]string{nil, {"q/b_test.go", qQ0Q1}} {
		noOutcome(t, varMoveOutcome(t, varCopy("t0", "t1"),
			append([]string{"p/a_test.go", pBefore}, destination...),
			append([]string{"p/a_test.go", pAfter, "q/a_test.go", reversed}, destination...)))
	}
}

// An arrival a moved method reads keeps its place: an arrival that calls the method through an interface reads it with
// no initialisation dependency. Run with go test, TestA reads y as 7 before such a move and as 0 after it.
func TestArrivalAMethodReadsMovedPastAnInterfaceCallIsRefused(t *testing.T) {
	t.Parallel()
	const types = "\ntype getter interface{ get() int }\n\ntype impl struct{}\n\nfunc (impl) get() int { return x }\n\n" +
		"var g getter = impl{}\n"
	const x, y, test = "\nvar x = int(7)\n", "\nvar y = g.get()\n", "\nfunc TestA(t *testing.T) {\n\tif y != 7 {\n" +
		"\t\tt.Fatal(y)\n\t}\n}\n"
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q"}}}
	for _, name := range []string{"TestA", "x", "y", "g", "getter", "impl", "impl.get"} {
		m.moves[0].decls = append(m.moves[0].decls, "p/p_test."+name)
	}
	header := func(pkg string) string { return "package " + pkg + "\n\nimport \"testing\"\n" }
	refusedOnly(t, varMoveOutcome(t, m,
		[]string{"p/a_test.go", header("p_test") + types + x + y + test, "p/b_test.go", emptyTest("p_test", "TestB")},
		[]string{"q/a_test.go", header("q_test") + types + y + x + test, "p/b_test.go", emptyTest("p_test", "TestB")}),
		"order p -> q: the arriving variables initialise in another order: "+
			"before [p_test.x p_test.y]; after [q_test.y q_test.x]")
}

func TestArrivalsFromTwoSourcesKeepEachSourcesOrder(t *testing.T) {
	t.Parallel()
	rVars := []string{"r0 = c.Seven()", "r1 = c.Seven()"}
	testR, testS := "\nfunc TestR(t *testing.T) { _, _ = r0, r1 }\n", "\nfunc TestS(t *testing.T) { _, _ = r0, r1 }\n"
	m := varCopy("t0", "t1")
	m.moves = append(m.moves, testMove{from: "r", to: "q", decls: []string{"r/r_test.TestR"},
		copies: []pathMove{{from: "r/r_test.r0", to: "q/q_test.r0"}, {from: "r/r_test.r1", to: "q/q_test.r1"}}})
	interleaved := func(vars ...string) []string {
		return []string{"c/c.go", counterProd, "p/a_test.go", pAfter, "r/a_test.go", counterFile("r_test", rVars, testS),
			"q/z_test.go", counterFile("q_test", vars, testA+testR)}
	}
	before := []string{"c/c.go", counterProd, "p/a_test.go", pBefore, "r/a_test.go",
		counterFile("r_test", rVars, testR+testS)}
	noOutcome(t, varMoveOutcome(t, m, before,
		interleaved(rVars[0], "t0 = int64(0)", rVars[1], "t1 = int64(1)")))
	refusedOnly(t, varMoveOutcome(t, m, before,
		interleaved("t0 = int64(0)", rVars[1], "t1 = int64(1)", rVars[0])),
		"order r -> q: the arriving variables initialise in another order: "+
			"before [r_test.r0 r_test.r1]; after [q_test.r1 q_test.r0]")
}

// counterProd is package c's production file: Next counts its calls, so the order of the variables it initialises
// decides their values. Seven has no effect, but the order check does not follow a call into production code, so a
// variable it initialises is not known to be free of its place.
const counterProd = "package c\n\nvar n int\n\n// Next counts its calls.\nfunc Next() int {\n\tn++\n\treturn n\n}\n\n" +
	"// Seven is 7.\nfunc Seven() int { return 7 }\n"

// counterFile is a test file of package pkg declaring each of vars ("t0 = c.Next()") in order, then funcs; it imports
// testing when it holds funcs and c when a variable reads it.
func counterFile(pkg string, vars []string, funcs string) string {
	src := "package " + pkg + "\n"
	if funcs != "" {
		src += "\nimport \"testing\"\n"
	}
	if strings.Contains(strings.Join(vars, " "), "c.") {
		src += "\nimport \"example.com/m/c\"\n"
	}
	for _, v := range vars {
		src += "\nvar " + v + "\n"
	}
	return src + funcs
}

// keepB is p_test's staying test, which reads none of the moved variables.
const keepB = "\nfunc TestB(t *testing.T) {}\n"

// orderedArrivals proves m over the sides sidesOf builds with an initialiser that has no effect, where only the
// arrivals' order is judged, and returns it; with c.Next() in its place, whose counter makes the order show, the
// start-up precondition refuses effects.
func orderedArrivals(t *testing.T, m *renameMap, sidesOf func(init string) (before, after []string),
	effects ...string) renameOutcome {
	t.Helper()
	before, after := sidesOf("c.Next()")
	wantStartupRefused(t, startupCase{"c.Next()", src(before...), src(after...), effects})
	before, after = sidesOf("c.Seven()")
	return varMoveOutcome(t, m, before, after)
}

func TestArrivalsSplitAcrossTheDestinationsTwoTestPackagesKeepTheirOrder(t *testing.T) {
	t.Parallel()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p_test.TestA",
		"p/p_test.t0", "p/p_test.t1"}}}}
	testA := "\nfunc TestA(t *testing.T) { _ = t0 }\n"
	o := orderedArrivals(t, m, func(init string) (before, after []string) {
		t0, t1 := "t0 = "+init, "t1 = "+init
		return []string{"c/c.go", counterProd, "p/a_test.go", counterFile("p_test", []string{t0, t1}, testA),
				"p/b_test.go", counterFile("p_test", nil, keepB)},
			[]string{"c/c.go", counterProd, "p/b_test.go", counterFile("p_test", nil, keepB),
				"q/i_test.go", counterFile("q", []string{t1}, ""), "q/x_test.go", counterFile("q_test", []string{t0}, testA)}
	}, effectOf("before", "p/a_test.go", "t0", next), effectOf("before", "p/a_test.go", "t1", next),
		effectOf("after", "q/i_test.go", "t1", next), effectOf("after", "q/x_test.go", "t0", next))
	refusedOnly(t, o, "order p -> q: the arriving variables initialise in another order: "+
		"before [p_test.t0 p_test.t1]; after [q.t1 q_test.t0]")
}

func TestArrivalsFromTheSourcesTwoTestPackagesKeepTheirOrder(t *testing.T) {
	t.Parallel()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p_test.TestA",
		"p/p_test.t0", "p/p.u0"}}}}
	testA := "\nfunc TestA(t *testing.T) { _ = t0 }\n"
	o := orderedArrivals(t, m, func(init string) (before, after []string) {
		t0, u0 := "t0 = "+init, "u0 = "+init
		return []string{"c/c.go", counterProd, "p/i_test.go", counterFile("p", []string{u0}, ""),
				"p/a_test.go", counterFile("p_test", []string{t0}, testA), "p/b_test.go", counterFile("p_test", nil, keepB)},
			[]string{"c/c.go", counterProd, "p/b_test.go", counterFile("p_test", nil, keepB),
				"q/x_test.go", counterFile("q_test", []string{t0, u0}, testA)}
	}, effectOf("before", "p/a_test.go", "t0", next), effectOf("before", "p/i_test.go", "u0", next),
		effectOf("after", "q/x_test.go", "t0", next), effectOf("after", "q/x_test.go", "u0", next))
	refusedOnly(t, o, "order p -> q: the arriving variables initialise in another order: "+
		"before [p.u0 p_test.t0]; after [q_test.t0 q_test.u0]")
}

func TestTwoNameVarSpecMovedWholeKeepsItsOrder(t *testing.T) {
	t.Parallel()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p_test.TestA",
		"p/p_test.t0", "p/p_test.t1"}, copies: []pathMove{{from: "p/p_test.two", to: "q/q_test.two"}}}}}
	noOutcome(t, orderedArrivals(t, m, func(init string) (before, after []string) {
		head := func(pkg string) string {
			imports := "\nimport \"testing\"\n"
			if strings.HasPrefix(init, "c.") {
				imports += "\nimport \"example.com/m/c\"\n"
			}
			return "package " + pkg + "\n" + imports + "\nfunc two() (int, int) { return " + init + ", " + init + " }\n"
		}
		spec := "\nvar t0, t1 = two()\n\nfunc TestA(t *testing.T) { _, _ = t0, t1 }\n"
		testB := "\nfunc TestB(t *testing.T) { _, _ = two() }\n"
		return []string{"c/c.go", counterProd, "p/a_test.go", head("p_test") + spec + testB},
			[]string{"c/c.go", counterProd, "p/a_test.go", head("p_test") + testB, "q/a_test.go", head("q_test") + spec}
	}, effectOf("before", "p/a_test.go", "t0, t1", "calls example.com/m/p_test.two: "+next),
		effectOf("after", "q/a_test.go", "t0, t1", "calls example.com/m/q_test.two: "+next)))
}

// moveT0 moves TestA and t0 from p to q.
var moveT0 = &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p_test.TestA",
	"p/p_test.t0"}}}}

// The staying s0 = c.Next(), held by both binaries so the harness compares them equal: testS reads it in p, testQ in q; testA0 reads t0.
const (
	stay   = "s0 = c.Next()"
	testA0 = "\nfunc TestA(t *testing.T) { _ = t0 }\n"
	testS  = "\nfunc TestB(t *testing.T) { _ = s0 }\n"
	testQ  = "\nfunc TestQ(t *testing.T) { _ = s0 }\n"
)

// t0Beside are moveT0's sides with t0's initialiser init: p_test declares pVars (holding t0 and the staying s0) and
// keeps s0; t0 lands in q/<file> beside q_test's staying s0 in q/b_test.go.
func t0Beside(init string, pVars []string, file string) (before, after []string) {
	q := counterFile("q_test", []string{stay}, testQ)
	return []string{"c/c.go", counterProd, "p/a_test.go", counterFile("p_test", pVars, testA0+testS), "q/b_test.go", q},
		[]string{"c/c.go", counterProd, "p/a_test.go", counterFile("p_test", []string{stay}, testS), "q/b_test.go", q,
			"q/" + file, counterFile("q_test", []string{"t0 = " + init}, testA0)}
}

// Each case moves t0 = c.Next(), or c's counter under a staying s0 = c.Next(), to another place in some binary's
// start-up, so a staying test or TestA reads another count; the rule refuses the counter's every user.
func TestEffectfulMoveBesideAStayingVarIsRefused(t *testing.T) {
	t.Parallel()
	const t0 = "t0 = c.Next()"
	var cases []startupCase
	for _, c := range []struct {
		name, file string
		pVars      []string
	}{
		{"arriving before it", "a_test.go", []string{stay, t0}},
		{"arriving after it", "z_test.go", []string{stay, t0}},
		{"departing from before it", "z_test.go", []string{t0, stay}},
	} {
		before, after := t0Beside("c.Next()", c.pVars, c.file)
		arrived := effectOf("after", "q/"+c.file, "t0", next)
		want := []string{effectOf("before", "p/a_test.go", c.pVars[0][:2], next),
			effectOf("before", "p/a_test.go", c.pVars[1][:2], next), effectOf("before", "q/b_test.go", "s0", next),
			effectOf("after", "p/a_test.go", "s0", next)}
		if c.file == "a_test.go" {
			want = append(want, arrived, effectOf("after", "q/b_test.go", "s0", next))
		} else {
			want = append(want, effectOf("after", "q/b_test.go", "s0", next), arrived)
		}
		cases = append(cases, startupCase{c.name, src(before...), src(after...), want})
	}
	wantStartupRefused(t, cases...)
}

// The staying s0 = c.Next() is one the precondition refuses; the arriving t0 has no effect, so its own order is free.
func TestEffectFreeArrivalBeforeAStayingVarIsEqual(t *testing.T) {
	t.Parallel()
	before, after := t0Beside("int64(7)", []string{stay, "t0 = int64(7)"}, "a_test.go")
	noOutcome(t, varMoveOutcome(t, moveT0, before, after))
}

func TestEffectfulDepartureFromThePackageUnderTestIsRefused(t *testing.T) {
	t.Parallel()
	testU := "\nfunc TestU(t *testing.T) { _ = u0 }\n"
	p, q := counterFile("p_test", []string{stay}, testS), counterFile("q_test", []string{stay}, testQ)
	wantStartupRefused(t, startupCase{"a departure from the package under test",
		src("c/c.go", counterProd, "p/i_test.go", counterFile("p", []string{"u0 = c.Next()"}, testU),
			"p/z_test.go", p, "q/b_test.go", q),
		src("c/c.go", counterProd, "p/z_test.go", p, "q/b_test.go", q,
			"q/z_test.go", counterFile("q_test", []string{"u0 = c.Next()"}, testU)),
		[]string{effectOf("before", "p/i_test.go", "u0", next), effectOf("before", "p/z_test.go", "s0", next),
			effectOf("before", "q/b_test.go", "s0", next), effectOf("after", "p/z_test.go", "s0", next),
			effectOf("after", "q/b_test.go", "s0", next), effectOf("after", "q/z_test.go", "u0", next)}})
}
