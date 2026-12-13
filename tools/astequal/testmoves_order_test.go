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

func TestArrivalsInReversedOrderInAnExistingUnitAreRefused(t *testing.T) {
	t.Parallel()
	o := varMoveOutcome(t, varCopy("t0", "t1"),
		[]string{"p/a_test.go", pBefore, "q/b_test.go", qQ0Q1},
		[]string{"p/a_test.go", pAfter, "q/b_test.go", qQ0Q1, "q/z_test.go", reversed})
	refusedOnly(t, o, reversedArrivals)
}

func TestArrivalsInReversedOrderInANewUnitAreRefused(t *testing.T) {
	t.Parallel()
	o := varMoveOutcome(t, varCopy("t0", "t1"),
		[]string{"p/a_test.go", pBefore},
		[]string{"p/a_test.go", pAfter, "q/a_test.go", reversed})
	refusedOnly(t, o, reversedArrivals)
}

func TestArrivalsFromTwoSourcesKeepEachSourcesOrder(t *testing.T) {
	t.Parallel()
	rVars := []string{"r0 = int64(20)", "r1 = int64(21)"}
	testR, testS := "\nfunc TestR(t *testing.T) { _, _ = r0, r1 }\n", "\nfunc TestS(t *testing.T) { _, _ = r0, r1 }\n"
	m := varCopy("t0", "t1")
	m.moves = append(m.moves, testMove{from: "r", to: "q", decls: []string{"r/r_test.TestR"},
		copies: []pathMove{{from: "r/r_test.r0", to: "q/q_test.r0"}, {from: "r/r_test.r1", to: "q/q_test.r1"}}})
	interleaved := func(vars ...string) []string {
		return []string{"p/a_test.go", pAfter, "r/a_test.go", varFile("r_test", rVars, testS),
			"q/z_test.go", varFile("q_test", vars, testA+testR)}
	}
	before := []string{"p/a_test.go", pBefore, "r/a_test.go", varFile("r_test", rVars, testR+testS)}
	noOutcome(t, varMoveOutcome(t, m, before,
		interleaved("r0 = int64(20)", "t0 = int64(0)", "r1 = int64(21)", "t1 = int64(1)")))
	refusedOnly(t, varMoveOutcome(t, m, before,
		interleaved("t0 = int64(0)", "r1 = int64(21)", "t1 = int64(1)", "r0 = int64(20)")),
		"order r -> q: the arriving variables initialise in another order: "+
			"before [r_test.r0 r_test.r1]; after [q_test.r1 q_test.r0]")
}

// counterProd is package c's production file: Next counts its calls, so the order of the variables it initialises
// decides their values.
const counterProd = "package c\n\nvar n int\n\n// Next counts its calls.\nfunc Next() int {\n\tn++\n\treturn n\n}\n"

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

func TestArrivalsSplitAcrossTheDestinationsTwoTestPackagesKeepTheirOrder(t *testing.T) {
	t.Parallel()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p_test.TestA",
		"p/p_test.t0", "p/p_test.t1"}}}}
	testA := "\nfunc TestA(t *testing.T) { _ = t0 }\n"
	o := varMoveOutcome(t, m,
		[]string{"c/c.go", counterProd, "p/a_test.go", counterFile("p_test", []string{"t0 = c.Next()", "t1 = c.Next()"},
			testA), "p/b_test.go", counterFile("p_test", nil, keepB)},
		[]string{"c/c.go", counterProd, "p/b_test.go", counterFile("p_test", nil, keepB),
			"q/i_test.go", counterFile("q", []string{"t1 = c.Next()"}, ""),
			"q/x_test.go", counterFile("q_test", []string{"t0 = c.Next()"}, testA)})
	refusedOnly(t, o, "order p -> q: the arriving variables initialise in another order: "+
		"before [p_test.t0 p_test.t1]; after [q.t1 q_test.t0]", departingEffect("p_test.t0", next, "TestB"),
		departingEffect("p_test.t1", next, "TestB"))
}

func TestArrivalsFromTheSourcesTwoTestPackagesKeepTheirOrder(t *testing.T) {
	t.Parallel()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p_test.TestA",
		"p/p_test.t0", "p/p.u0"}}}}
	testA := "\nfunc TestA(t *testing.T) { _ = t0 }\n"
	o := varMoveOutcome(t, m,
		[]string{"c/c.go", counterProd, "p/i_test.go", counterFile("p", []string{"u0 = c.Next()"}, ""),
			"p/a_test.go", counterFile("p_test", []string{"t0 = c.Next()"}, testA),
			"p/b_test.go", counterFile("p_test", nil, keepB)},
		[]string{"c/c.go", counterProd, "p/b_test.go", counterFile("p_test", nil, keepB),
			"q/x_test.go", counterFile("q_test", []string{"t0 = c.Next()", "u0 = c.Next()"}, testA)})
	refusedOnly(t, o, "order p -> q: the arriving variables initialise in another order: "+
		"before [p.u0 p_test.t0]; after [q_test.t0 q_test.u0]", departingEffect("p.u0", next, "TestB"),
		departingEffect("p_test.t0", next, "TestB"))
}

// The two-name spec keeps its order; its start-up effect is refused while TestB stays in p's binary.
func TestTwoNameVarSpecMovedWholeKeepsItsOrder(t *testing.T) {
	t.Parallel()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p_test.TestA",
		"p/p_test.t0", "p/p_test.t1"}, copies: []pathMove{{from: "p/p_test.two", to: "q/q_test.two"}}}}}
	head := func(pkg string) string {
		return "package " + pkg + "\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/c\"\n)\n\n" +
			"func two() (int, int) { return c.Next(), c.Next() }\n"
	}
	spec := "\nvar t0, t1 = two()\n\nfunc TestA(t *testing.T) { _, _ = t0, t1 }\n"
	testB := "\nfunc TestB(t *testing.T) { _, _ = two() }\n"
	refusedOnly(t, varMoveOutcome(t, m,
		[]string{"c/c.go", counterProd, "p/a_test.go", head("p_test") + spec + testB},
		[]string{"c/c.go", counterProd, "p/a_test.go", head("p_test") + testB, "q/a_test.go", head("q_test") + spec}),
		departingEffect("p_test.t0", next, "TestB"), departingEffect("p_test.t1", next, "TestB"))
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

// moveT0Beside proves moveT0 with t0's initialiser init: p_test declares pVars (holding t0 and the staying s0) and
// keeps s0; t0 lands in q/<file> beside q_test's staying s0 in q/b_test.go.
func moveT0Beside(t *testing.T, init string, pVars []string, file string) renameOutcome {
	t.Helper()
	q := counterFile("q_test", []string{stay}, testQ)
	return varMoveOutcome(t, moveT0,
		[]string{"c/c.go", counterProd, "p/a_test.go", counterFile("p_test", pVars, testA0+testS), "q/b_test.go", q},
		[]string{"c/c.go", counterProd, "p/a_test.go", counterFile("p_test", []string{stay}, testS), "q/b_test.go", q,
			"q/" + file, counterFile("q_test", []string{"t0 = " + init}, testA0)})
}

func TestEffectfulArrivalBeforeAStayingVarIsRefused(t *testing.T) {
	t.Parallel()
	refusedOnly(t, moveT0Beside(t, "c.Next()", []string{stay, "t0 = c.Next()"}, "a_test.go"),
		"order p -> q: the arriving q_test.t0 has a start-up effect (calls example.com/m/c.Next) and initialises "+
			"before q_test.s0, which stays; an arriving variable with an effect must initialise after every variable "+
			"that stays", arrivingEffect("q_test.t0", next, "TestQ"), departingEffect("p_test.t0", next, "TestB"))
}

// The arrival placed last keeps the staying variables' order; its start-up effect is refused while TestB stays in p's
// binary and TestQ runs in q's.
func TestEffectfulArrivalPlacedLastKeepsTheOrder(t *testing.T) {
	t.Parallel()
	refusedOnly(t, moveT0Beside(t, "c.Next()", []string{stay, "t0 = c.Next()"}, "z_test.go"),
		arrivingEffect("q_test.t0", next, "TestQ"), departingEffect("p_test.t0", next, "TestB"))
}

func TestEffectFreeArrivalBeforeAStayingVarIsEqual(t *testing.T) {
	t.Parallel()
	noOutcome(t, moveT0Beside(t, "int64(7)", []string{stay, "t0 = int64(7)"}, "a_test.go"))
}

func TestEffectfulDepartureBeforeAStayingVarIsRefused(t *testing.T) {
	t.Parallel()
	refusedOnly(t, moveT0Beside(t, "c.Next()", []string{"t0 = c.Next()", stay}, "z_test.go"),
		"order p -> q: the departing p_test.t0 had a start-up effect (calls example.com/m/c.Next) and initialised "+
			"before p_test.s0, which stays; a departing variable with an effect must have initialised after every "+
			"variable that stays", arrivingEffect("q_test.t0", next, "TestQ"), departingEffect("p_test.t0", next, "TestB"))
}

func TestEffectfulDepartureFromThePackageUnderTestBeforeAnExternalStayingVarIsRefused(t *testing.T) {
	t.Parallel()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p.TestU", "p/p.u0"}}}}
	testU := "\nfunc TestU(t *testing.T) { _ = u0 }\n"
	p, q := counterFile("p_test", []string{stay}, testS), counterFile("q_test", []string{stay}, testQ)
	o := varMoveOutcome(t, m,
		[]string{"c/c.go", counterProd, "p/i_test.go", counterFile("p", []string{"u0 = c.Next()"}, testU),
			"p/z_test.go", p, "q/b_test.go", q},
		[]string{"c/c.go", counterProd, "p/z_test.go", p, "q/b_test.go", q,
			"q/z_test.go", counterFile("q_test", []string{"u0 = c.Next()"}, testU)})
	refusedOnly(t, o, "order p -> q: the departing p.u0 had a start-up effect (calls example.com/m/c.Next) and "+
		"initialised before p_test.s0, which stays; a departing variable with an effect must have initialised after "+
		"every variable that stays", arrivingEffect("q_test.u0", next, "TestQ"), departingEffect("p.u0", next, "TestB"))
}
