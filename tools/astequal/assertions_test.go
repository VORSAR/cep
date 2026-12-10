package main

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	testAID   = "go:example.com/m/p.TestA"
	plantPath = "docs/sprints/s1-1c-13-plants/TG-1.json"
)

// changedEntry is a changed entry for id with one plant, its successors into.
func changedEntry(id string, into ...string) changedTest {
	return changedTest{id: id, finding: "G8-41", into: into, plants: []string{plantPath}}
}

// changedMap is a body-change map of entries.
func changedMap(entries ...changedTest) *renameMap { return &renameMap{schema: 2, changed: entries} }

// testFile is p/a_test.go: package p importing testing, then decls (written to start with a blank line, so the
// first declaration is at line 5).
func testFile(decls string) string { return "package p\n\nimport \"testing\"\n" + decls }

// helpers are package p's helpers the cases call; none fails a test.
const helpers = `
func f(x int) int { return x }

func g(x int) int { return x }

func use(int) {}
`

// bodyChange proves m over p/a_test.go before and after, the plant file added after.
func bodyChange(t *testing.T, m *renameMap, before, after string) renameOutcome {
	t.Helper()
	return kindOutcome(t, m, []string{"p/a_test.go", before}, []string{"p/a_test.go", after, plantPath, "{}\n"})
}

// changeA proves a body change of TestA from the body before to the body after, helpers appended to both.
func changeA(t *testing.T, before, after string) renameOutcome {
	t.Helper()
	b := testFile("\nfunc TestA(t *testing.T) {\n" + before + "}\n" + helpers)
	a := testFile("\nfunc TestA(t *testing.T) {\n" + after + "}\n" + helpers)
	return bodyChange(t, changedMap(changedEntry(testAID)), b, a)
}

// wantPrinted fails unless o exits 0 printing every line of want and no line starting with a prefix of absent.
func wantPrinted(t *testing.T, o renameOutcome, want []string, absent ...string) {
	t.Helper()
	wantOutcome(t, o, 0, want...)
	for _, line := range o.printed {
		for _, prefix := range absent {
			if strings.HasPrefix(line, prefix) {
				t.Errorf("printed %q holds %q", o.printed, line)
			}
		}
	}
}

const (
	changedLine = "changed go:example.com/m/p.TestA (G8-41): plants 1"
	computation = "computation go:example.com/m/p.TestA: "
)

// kept is the kept line of TestA's unit at line from, kept as line to, with suffix.
func kept(from, to int, suffix string) string {
	return "kept go:example.com/m/p.TestA p/a_test.go:" + strconv.Itoa(from) + " as p/a_test.go:" + strconv.Itoa(to) +
		suffix
}

const checkOne = "\tif f(1) != 1 {\n\t\tt.Fatal(\"one\")\n\t}\n"

func TestChangedComputationAheadOfAKeptUnitPrintsComputation(t *testing.T) {
	t.Parallel()
	const body = "\tgot := %s(1)\n\tif got != 1 {\n\t\tt.Fatalf(\"got %%d\", got)\n\t}\n"
	o := changeA(t, strings.ReplaceAll(body, "%s", "f"), strings.ReplaceAll(body, "%s", "g"))
	wantPrinted(t, o, []string{changedLine, kept(8, 8, ""),
		"computation go:example.com/m/p.TestA: 2 statements that are not assertions differ"})
}

func TestAssertionRewordedAloneDoesNotPrintComputation(t *testing.T) {
	t.Parallel()
	const body = "\tgot := f(1)\n\tif got != 1 {\n\t\tt.Fatalf(\"%s %%d\", got)\n\t}\n"
	o := changeA(t, strings.Replace(body, "%s", "got", 1), strings.Replace(body, "%s", "value", 1))
	wantPrinted(t, o, []string{"touched go:example.com/m/p.TestA p/a_test.go:8",
		"added go:example.com/m/p.TestA p/a_test.go:8"}, computation, "kept ")
}

func TestAssertionRewordedInsideATRunClosureDoesNotPrintComputation(t *testing.T) {
	t.Parallel()
	const body = "\tt.Run(\"a\", func(t *testing.T) {\n\t\tif f(1) != 1 {\n\t\t\tt.Fatal(\"%s\")\n\t\t}\n\t})\n"
	o := changeA(t, strings.Replace(body, "%s", "a", 1), strings.Replace(body, "%s", "b", 1))
	wantPrinted(t, o, []string{"touched go:example.com/m/p.TestA p/a_test.go:8",
		"added go:example.com/m/p.TestA p/a_test.go:8"}, computation)
}

func TestKeptUnitBeforeTheFirstChangeNeedsNoPlant(t *testing.T) {
	t.Parallel()
	const body = checkOne + "\tgot := %s(2)\n\tif got != 2 {\n\t\tt.Fatal(\"two\")\n\t}\n"
	o := changeA(t, strings.ReplaceAll(body, "%s", "f"), strings.ReplaceAll(body, "%s", "g"))
	wantPrinted(t, o, []string{kept(7, 7, " (before the first change)"), kept(11, 11, ""),
		"computation go:example.com/m/p.TestA: 2 statements that are not assertions differ"})
}

func TestKeptUnitBeforeTheFirstChangeInsideALoopHoldingTheChangeNeedsOne(t *testing.T) {
	t.Parallel()
	const body = "\tfor i := range 2 {\n\t\tif f(i) != i {\n\t\t\tt.Fatal(\"one\")\n\t\t}\n\t\tuse(%s(2))\n\t}\n"
	o := changeA(t, strings.ReplaceAll(body, "%s", "f"), strings.ReplaceAll(body, "%s", "g"))
	wantPrinted(t, o, []string{kept(8, 8, "")})
}

func TestKeptUnitBeforeTheFirstChangeInADeferNeedsOne(t *testing.T) {
	t.Parallel()
	const body = "\tdefer func() {\n\t\tif f(1) != 1 {\n\t\t\tt.Fatal(\"one\")\n\t\t}\n\t}()\n\tuse(%s(2))\n"
	o := changeA(t, strings.ReplaceAll(body, "%s", "f"), strings.ReplaceAll(body, "%s", "g"))
	wantPrinted(t, o, []string{kept(8, 8, "")})
}

func TestKeptUnitBeforeTheFirstChangeInATRunClosureNeedsOne(t *testing.T) {
	t.Parallel()
	const body = "\tt.Run(\"a\", func(t *testing.T) {\n\t\tif f(1) != 1 {\n\t\t\tt.Fatal(\"one\")\n\t\t}\n\t})\n" +
		"\tuse(%s(2))\n"
	o := changeA(t, strings.ReplaceAll(body, "%s", "f"), strings.ReplaceAll(body, "%s", "g"))
	wantPrinted(t, o, []string{kept(8, 8, "")})
}

func TestKeptUnitBeforeTheFirstChangeInABodyWithAGotoNeedsOne(t *testing.T) {
	t.Parallel()
	const body = checkOne + "\tgoto end\nend:\n\tuse(%s(2))\n"
	o := changeA(t, strings.ReplaceAll(body, "%s", "f"), strings.ReplaceAll(body, "%s", "g"))
	wantPrinted(t, o, []string{kept(7, 7, "")})
}

func TestKeptUnitBeforeTheFirstChangeInABodyWithALabelNeedsOne(t *testing.T) {
	t.Parallel()
	const body = checkOne + "outer:\n\tfor range 1 {\n\t\tbreak outer\n\t}\n\tuse(%s(2))\n"
	o := changeA(t, strings.ReplaceAll(body, "%s", "f"), strings.ReplaceAll(body, "%s", "g"))
	wantPrinted(t, o, []string{kept(7, 7, "")})
}

func TestDeferredChangeCountsAfterEveryUnit(t *testing.T) {
	t.Parallel()
	const body = "\tdefer %s()\n" + checkOne
	b := testFile("\nfunc TestA(t *testing.T) {\n" + strings.Replace(body, "%s", "cleanA", 1) + "}\n" + helpers +
		"\nfunc cleanA() {}\n\nfunc cleanB() {}\n")
	a := strings.Replace(b, "\tdefer cleanA()", "\tdefer cleanB()", 1)
	o := bodyChange(t, changedMap(changedEntry(testAID)), b, a)
	wantPrinted(t, o, []string{kept(8, 8, " (before the first change)"),
		"computation go:example.com/m/p.TestA: 2 statements that are not assertions differ"})
}

func TestChangedDeferArgumentCountsAtTheDefer(t *testing.T) {
	t.Parallel()
	const body = "\tdefer use(%s(1))\n" + checkOne
	o := changeA(t, strings.Replace(body, "%s", "f", 1), strings.Replace(body, "%s", "g", 1))
	wantPrinted(t, o, []string{kept(8, 8, "")})
}

func TestCleanupInATRunClosureCountsAtTheSubtestsEnd(t *testing.T) {
	t.Parallel()
	const body = checkOne + "\tt.Run(\"a\", func(t *testing.T) {\n\t\tt.Cleanup(func() { use(%s(1)) })\n\t})\n" +
		"\tif f(2) != 2 {\n\t\tt.Fatal(\"two\")\n\t}\n"
	o := changeA(t, strings.Replace(body, "%s", "f", 1), strings.Replace(body, "%s", "g", 1))
	wantPrinted(t, o, []string{kept(7, 7, " (before the first change)"), kept(13, 13, "")})
}

func TestCallIntoAChangedHelperCountsAsTheDifference(t *testing.T) {
	t.Parallel()
	const decls = "\nfunc TestA(t *testing.T) {\n" + checkOne + "\tx := build()\n\tif x != 1 {\n\t\tt.Fatal(\"two\")\n" +
		"\t}\n}\n" + helpers + "\nfunc build() int { return %s }\n"
	o := bodyChange(t, changedMap(changedEntry(testAID)), testFile(strings.Replace(decls, "%s", "1", 1)),
		testFile(strings.Replace(decls, "%s", "2 - 1", 1)))
	wantPrinted(t, o, []string{kept(7, 7, " (before the first change)"), kept(11, 11, ""),
		"computation go:example.com/m/p.TestA: 2 statements that are not assertions differ"})
}

func TestUseOfAChangedPackageTableCountsAsTheDifference(t *testing.T) {
	t.Parallel()
	const decls = "\nfunc TestA(t *testing.T) {\n" + checkOne + "\tfor _, c := range cases {\n\t\tif c == 0 {\n" +
		"\t\t\tt.Fatal(\"zero\")\n\t\t}\n\t}\n}\n" + helpers + "\nvar cases = []int{%s}\n"
	o := bodyChange(t, changedMap(changedEntry(testAID)), testFile(strings.Replace(decls, "%s", "1, 2", 1)),
		testFile(strings.Replace(decls, "%s", "1", 1)))
	wantPrinted(t, o, []string{kept(7, 7, " (before the first change)"), kept(11, 11, ""),
		"computation go:example.com/m/p.TestA: 2 statements that are not assertions differ"})
}

func TestKeptUnitAfterBuildingAFakeWhoseMethodChangedNeedsAPlant(t *testing.T) {
	t.Parallel()
	const decls = "\nfunc TestA(t *testing.T) {\n" + checkOne + "\tsink := &fake{}\n\t_ = sink\n" +
		"\tif f(2) != 2 {\n\t\tt.Fatal(\"two\")\n\t}\n}\n" + helpers +
		"\ntype fake struct{}\n\nfunc (fake) Write() int { return %s }\n"
	o := bodyChange(t, changedMap(changedEntry(testAID)), testFile(strings.Replace(decls, "%s", "1", 1)),
		testFile(strings.Replace(decls, "%s", "2", 1)))
	wantPrinted(t, o, []string{kept(7, 7, " (before the first change)"), kept(12, 12, "")})
}

func TestGuardHeaderChangedAroundAStatementPrintsComputation(t *testing.T) {
	t.Parallel()
	body := "\tsend, slow := true, false\n\t_ = slow\n\tif %s {\n\t\tuse(1)\n" + "\t" +
		strings.ReplaceAll(checkOne, "\n\t", "\n\t\t") + "\t}\n\tif f(2) != 2 {\n\t\tt.Fatal(\"two\")\n\t}\n"
	o := changeA(t, strings.Replace(body, "%s", "send", 1), strings.Replace(body, "%s", "send && !slow", 1))
	wantPrinted(t, o, []string{"touched go:example.com/m/p.TestA p/a_test.go:11",
		"added go:example.com/m/p.TestA p/a_test.go:11", kept(15, 15, ""),
		"computation go:example.com/m/p.TestA: 2 statements that are not assertions differ"})
}

func TestChangedArgumentOfAnAssertionHelperCallPrintsComputation(t *testing.T) {
	t.Parallel()
	const decls = "\nfunc TestA(t *testing.T) {\n\tfcSend(t, %s)\n" + checkOne + "}\n" + helpers +
		"\nfunc fcSend(t *testing.T, n int) {\n\tt.Helper()\n\tif n == 0 {\n\t\tt.Fatal(\"zero\")\n\t}\n}\n"
	o := bodyChange(t, changedMap(changedEntry(testAID)), testFile(strings.Replace(decls, "%s", "1", 1)),
		testFile(strings.Replace(decls, "%s", "2", 1)))
	wantPrinted(t, o, []string{"touched go:example.com/m/p.TestA p/a_test.go:6",
		"added go:example.com/m/p.TestA p/a_test.go:6", kept(8, 8, ""),
		"computation go:example.com/m/p.TestA: 2 statements that are not assertions differ"})
}

func TestDroppedAssertionHelperCallPrintsComputation(t *testing.T) {
	t.Parallel()
	const decls = "\nfunc TestA(t *testing.T) {\n%s" + checkOne + "}\n" + helpers +
		"\nfunc fcSend(t *testing.T, n int) {\n\tt.Helper()\n\tif n == 0 {\n\t\tt.Fatal(\"zero\")\n\t}\n}\n"
	o := bodyChange(t, changedMap(changedEntry(testAID)),
		testFile(strings.Replace(decls, "%s", "\tfcSend(t, 1)\n", 1)), testFile(strings.Replace(decls, "%s", "", 1)))
	wantPrinted(t, o, []string{"touched go:example.com/m/p.TestA p/a_test.go:6", kept(8, 7, ""),
		"computation go:example.com/m/p.TestA: 1 statements that are not assertions differ"})
}

func TestCheckWithAReceiveInItsArgumentsStaysInTheSequence(t *testing.T) {
	t.Parallel()
	const body = "\tch := make(chan int, 1)\n\tch <- 1\n\tt.Log(\"%s\", <-ch)\n\tt.Error(\"%s\", <-ch)\n"
	o := changeA(t, strings.ReplaceAll(body, "%s", "a"), strings.ReplaceAll(body, "%s", "b"))
	wantPrinted(t, o, []string{"touched go:example.com/m/p.TestA p/a_test.go:9",
		"computation go:example.com/m/p.TestA: 4 statements that are not assertions differ"})
}

func TestStatementsSwappedPrintComputation(t *testing.T) {
	t.Parallel()
	o := changeA(t, "\tuse(1)\n\tuse(2)\n"+checkOne, "\tuse(2)\n\tuse(1)\n"+checkOne)
	wantPrinted(t, o, []string{kept(9, 9, ""),
		"computation go:example.com/m/p.TestA: 1 statements that are not assertions differ"})
}

func TestStatementMovedIntoABranchPrintsComputation(t *testing.T) {
	t.Parallel()
	o := changeA(t, "\tverbose := f(1) == 1\n\tuse(2)\n\tif verbose {\n\t}\n",
		"\tverbose := f(1) == 1\n\tif verbose {\n\t\tuse(2)\n\t}\n")
	wantPrinted(t, o, []string{"computation go:example.com/m/p.TestA: 2 statements that are not assertions differ"})
}

func TestCaseListChangedPrintsComputation(t *testing.T) {
	t.Parallel()
	const body = "\tfast, slow := 1, 2\n\tswitch f(1) {\n\tcase %s:\n\t\tuse(1)\n\tcase slow:\n\t\tuse(2)\n\t}\n" +
		"\t_ = fast\n"
	o := changeA(t, strings.Replace(body, "%s", "fast", 1), strings.Replace(body, "%s", "slow", 1))
	wantPrinted(t, o, []string{"computation go:example.com/m/p.TestA: 2 statements that are not assertions differ"})
}

func TestBreakBeforeAKeptUnitPrintsComputation(t *testing.T) {
	t.Parallel()
	const loop = "\tfor i := range 2 {\n%s\t\tif f(i) != i {\n\t\t\tt.Fatal(\"one\")\n\t\t}\n\t}\n"
	o := changeA(t, strings.Replace(loop, "%s", "", 1), strings.Replace(loop, "%s", "\t\tcontinue\n", 1))
	wantPrinted(t, o, []string{kept(8, 9, ""),
		"computation go:example.com/m/p.TestA: 1 statements that are not assertions differ"})
}

func TestTestWithNoAssertionIsItsOwnUnit(t *testing.T) {
	t.Parallel()
	o := changeA(t, "\tuse(f(1))\n", "\tuse(g(1))\n")
	wantPrinted(t, o, []string{kept(5, 5, " (whole test)"),
		"computation go:example.com/m/p.TestA: 2 statements that are not assertions differ"})
}

func TestExampleOutputIsItsUnit(t *testing.T) {
	t.Parallel()
	const example = "package p\n\nimport \"fmt\"\n\nfunc ExampleA() {\n\tfmt.Println(\"%s\")\n\t// Output: %s\n}\n"
	o := kindOutcome(t, changedMap(changedEntry("go:example.com/m/p.ExampleA")),
		[]string{"p/e_test.go", strings.ReplaceAll(example, "%s", "x")},
		[]string{"p/e_test.go", strings.ReplaceAll(example, "%s", "y"), plantPath, "{}\n"})
	wantPrinted(t, o, []string{"touched go:example.com/m/p.ExampleA p/e_test.go:7 (example output)",
		"added go:example.com/m/p.ExampleA p/e_test.go:7 (example output)"})
}

// checkHelper is an assertion helper of p; helper is "\tt.Helper()\n" or "".
func checkHelper(helper string) string {
	return "\nfunc check(t *testing.T, n int) {\n" + helper + "\tif n != 1 {\n\t\tt.Fatal(\"n\")\n\t}\n}\n"
}

func TestReportSpanOfAHelperWithoutTHelperIsPrinted(t *testing.T) {
	t.Parallel()
	const decls = "\nfunc TestA(t *testing.T) {\n\tcheck(t, %s(1))\n}\n" + helpers
	for _, c := range []struct{ helper, suffix string }{
		{"", " reported in p/a_test.go:15-19"},
		{"\tt.Helper()\n", ""},
	} {
		o := bodyChange(t, changedMap(changedEntry(testAID)),
			testFile(strings.Replace(decls, "%s", "f", 1)+checkHelper(c.helper)),
			testFile(strings.Replace(decls, "%s", "g", 1)+checkHelper(c.helper)))
		wantPrinted(t, o, []string{"touched go:example.com/m/p.TestA p/a_test.go:6" + c.suffix,
			"added go:example.com/m/p.TestA p/a_test.go:6" + c.suffix})
	}
}

func TestKeptUnitsArePairedInSourceOrder(t *testing.T) {
	t.Parallel()
	const errCheck = "\tif err := error(nil); err != nil {\n\t\tt.Fatal(err)\n\t}\n"
	o := changeA(t, errCheck+errCheck, errCheck)
	wantPrinted(t, o, []string{kept(7, 7, " (before the first change)"),
		"touched go:example.com/m/p.TestA p/a_test.go:10"})
}

// splitA is TestA's two units split into TestA1 and TestA2, one each; the into list in order.
func splitA(t *testing.T, into ...string) renameOutcome {
	t.Helper()
	const errCheck = "\tif err := error(nil); err != nil {\n\t\tt.Fatal(err)\n\t}\n"
	b := testFile("\nfunc TestA(t *testing.T) {\n" + errCheck + errCheck + "}\n")
	a := testFile("\nfunc TestA1(t *testing.T) {\n" + errCheck + "}\n\nfunc TestA2(t *testing.T) {\n" + errCheck + "}\n")
	m := changedMap(changedEntry(testAID, into...), changedEntry("go:example.com/m/p.TestA1"),
		changedEntry("go:example.com/m/p.TestA2"))
	return bodyChange(t, m, b, a)
}

func TestKeptUnitsPairWithAnySameTextUnitAfter(t *testing.T) {
	t.Parallel()
	o := splitA(t, "go:example.com/m/p.TestA2", "go:example.com/m/p.TestA1")
	wantPrinted(t, o, []string{kept(7, 7, ",p/a_test.go:13 (before the first change)"), kept(10, 7, ",p/a_test.go:13")})
}

func TestSplitDroppingAnAssertionPrintsItTouched(t *testing.T) {
	t.Parallel()
	const unit = "\tif f(%d) != %d {\n\t\tt.Fatal(\"%d\")\n\t}\n"
	u := func(n string) string { return strings.ReplaceAll(unit, "%d", n) }
	b := testFile("\nfunc TestA(t *testing.T) {\n" + u("1") + u("2") + u("3") + "}\n" + helpers)
	a := testFile("\nfunc TestA2(t *testing.T) {\n" + u("1") + u("2") + "}\n" + helpers)
	m := changedMap(changedEntry(testAID, "go:example.com/m/p.TestA2"), changedEntry("go:example.com/m/p.TestA2"))
	wantPrinted(t, bodyChange(t, m, b, a), []string{"touched go:example.com/m/p.TestA p/a_test.go:13",
		kept(7, 7, " (before the first change)"), kept(10, 10, " (before the first change)")})
}

func TestAssertionAddedAfterPrintsAdded(t *testing.T) {
	t.Parallel()
	const id = "go:example.com/m/p.TestBkEmitOnUnknownStreamCrashesProcess"
	b := testFile("\nfunc TestBkEmitOnUnknownStreamCrashesProcess(t *testing.T) {\n\tuse(f(1))\n}\n" + helpers)
	a := testFile("\nfunc TestBkEmitOnUnknownStreamCrashesProcess(t *testing.T) {\n\tuse(f(1))\n" + checkOne + "}\n" +
		helpers)
	o := bodyChange(t, changedMap(changedEntry(id)), b, a)
	wantPrinted(t, o, []string{"added " + id + " p/a_test.go:8",
		"touched " + id + " p/a_test.go:5 (whole test)"})
}

func TestChangedComputationBesideATouchedUnitPrintsEveryKeptUnit(t *testing.T) {
	t.Parallel()
	const body = "\tif f(1) != 1 {\n\t\tt.Fatal(\"%s\")\n\t}\n\tgot2 := %s\n\tif got2 != 2 {\n\t\tt.Fatal(\"two\")\n\t}\n"
	before := strings.Replace(strings.Replace(body, "%s", "one", 1), "%s", "f(2)", 1)
	after := strings.Replace(strings.Replace(body, "%s", "first", 1), "%s", "2", 1)
	wantPrinted(t, changeA(t, before, after), []string{"touched go:example.com/m/p.TestA p/a_test.go:7",
		"added go:example.com/m/p.TestA p/a_test.go:7", kept(11, 11, ""),
		"computation go:example.com/m/p.TestA: 2 statements that are not assertions differ"})
}

func TestAHelperThatNeverFailsItsTestIsNoAssertionHelper(t *testing.T) {
	t.Parallel()
	const decls = "\nfunc TestA(t *testing.T) {\n\tceiling(t, %s)\n" + checkOne + "}\n" + helpers +
		"\nfunc ceiling(t *testing.T, n int) {\n\tt.Cleanup(func() { use(n) })\n}\n"
	o := bodyChange(t, changedMap(changedEntry(testAID)), testFile(strings.Replace(decls, "%s", "1", 1)),
		testFile(strings.Replace(decls, "%s", "2", 1)))
	wantPrinted(t, o, []string{kept(8, 8, ""),
		"computation go:example.com/m/p.TestA: 2 statements that are not assertions differ"}, "touched ", "added ")
}

func TestStatementMovedAcrossTestsOfASplitPrintsComputation(t *testing.T) {
	t.Parallel()
	b := testFile("\nfunc TestA(t *testing.T) {\n\tuse(1)\n\tuse(2)\n}\n" + helpers)
	a := testFile("\nfunc TestA1(t *testing.T) {\n\tuse(1)\n}\n\nfunc TestA2(t *testing.T) {\n\tuse(2)\n}\n" + helpers)
	m := changedMap(changedEntry(testAID, "go:example.com/m/p.TestA1", "go:example.com/m/p.TestA2"),
		changedEntry("go:example.com/m/p.TestA1"), changedEntry("go:example.com/m/p.TestA2"))
	wantPrinted(t, bodyChange(t, m, b, a), []string{computation +
		"2 statements that are not assertions differ"})
}

// goldenCases are the cases whose lines testdata/lines/units.txt holds, in its order.
var goldenCases = []func(t *testing.T) renameOutcome{
	func(t *testing.T) renameOutcome {
		const unit = "\tif f(%d) != %d {\n\t\tt.Fatal(\"%d\")\n\t}\n"
		u := func(n string) string { return strings.ReplaceAll(unit, "%d", n) }
		b := testFile("\nfunc TestA(t *testing.T) {\n" + u("1") + u("2") + u("3") + "}\n" + helpers)
		a := testFile("\nfunc TestA2(t *testing.T) {\n" + u("1") + u("2") + "}\n" + helpers)
		m := changedMap(changedEntry(testAID, "go:example.com/m/p.TestA2"),
			changedEntry("go:example.com/m/p.TestA2"))
		return bodyChange(t, m, b, a)
	},
	func(t *testing.T) renameOutcome {
		return splitA(t, "go:example.com/m/p.TestA2", "go:example.com/m/p.TestA1")
	},
	func(t *testing.T) renameOutcome {
		const body = checkOne + "\tgot := %s(2)\n\tif got != 2 {\n\t\tt.Fatal(\"two\")\n\t}\n"
		return changeA(t, strings.ReplaceAll(body, "%s", "f"), strings.ReplaceAll(body, "%s", "g"))
	},
	func(t *testing.T) renameOutcome {
		const decls = "\nfunc TestA(t *testing.T) {\n\tcheck(t, %s(1))\n}\n" + helpers
		return bodyChange(t, changedMap(changedEntry(testAID)), testFile(strings.Replace(decls, "%s", "f", 1)+
			checkHelper("")), testFile(strings.Replace(decls, "%s", "g", 1)+checkHelper("")))
	},
	func(t *testing.T) renameOutcome {
		const example = "package p\n\nimport \"fmt\"\n\nfunc ExampleA() {\n\tfmt.Println(\"%s\")\n\t// Output: %s\n}\n"
		return kindOutcome(t, changedMap(changedEntry("go:example.com/m/p.ExampleA")),
			[]string{"p/e_test.go", strings.ReplaceAll(example, "%s", "x")},
			[]string{"p/e_test.go", strings.ReplaceAll(example, "%s", "y"), plantPath, "{}\n"})
	},
	func(t *testing.T) renameOutcome { return changeA(t, "\tuse(f(1))\n", "\tuse(g(1))\n") },
	func(t *testing.T) renameOutcome {
		const id = "go:example.com/m/p.TestBkEmitOnUnknownStreamCrashesProcess"
		b := testFile("\nfunc TestBkEmitOnUnknownStreamCrashesProcess(t *testing.T) {\n\tuse(f(1))\n}\n" + helpers)
		a := testFile("\nfunc TestBkEmitOnUnknownStreamCrashesProcess(t *testing.T) {\n\tuse(f(1))\n" + checkOne +
			"}\n" + helpers)
		return bodyChange(t, changedMap(changedEntry(id)), b, a)
	},
	func(t *testing.T) renameOutcome {
		const body = "\tif f(1) != 1 {\n\t\tt.Fatal(\"%s\")\n\t}\n\tgot2 := %s\n\tif got2 != 2 {\n\t\tt.Fatal(\"two\")\n\t}\n"
		return changeA(t, strings.Replace(strings.Replace(body, "%s", "one", 1), "%s", "f(2)", 1),
			strings.Replace(strings.Replace(body, "%s", "first", 1), "%s", "2", 1))
	},
	func(t *testing.T) renameOutcome {
		const body = "\tdefer %s()\n" + checkOne
		b := testFile("\nfunc TestA(t *testing.T) {\n" + strings.Replace(body, "%s", "cleanA", 1) + "}\n" + helpers +
			"\nfunc cleanA() {}\n\nfunc cleanB() {}\n")
		return bodyChange(t, changedMap(changedEntry(testAID)), b,
			strings.Replace(b, "\tdefer cleanA()", "\tdefer cleanB()", 1))
	},
	func(t *testing.T) renameOutcome {
		body := "\tsend, slow := true, false\n\t_ = slow\n\tif %s {\n\t\tuse(1)\n" + "\t" +
			strings.ReplaceAll(checkOne, "\n\t", "\n\t\t") + "\t}\n\tif f(2) != 2 {\n\t\tt.Fatal(\"two\")\n\t}\n"
		return changeA(t, strings.Replace(body, "%s", "send", 1), strings.Replace(body, "%s", "send && !slow", 1))
	},
}

func TestProofLinesMatchTheGolden(t *testing.T) {
	t.Parallel()
	var got []string
	for _, c := range goldenCases {
		o := c(t)
		wantOutcome(t, o, 0)
		for _, line := range o.printed {
			if !strings.HasPrefix(line, "changed ") {
				got = append(got, "astequal: "+line)
			}
		}
	}
	want, err := os.ReadFile("testdata/lines/units.txt")
	if err != nil {
		t.Fatalf("read the golden: %v", err)
	}
	if lines := strings.Split(strings.TrimSuffix(string(want), "\n"), "\n"); !slices.Equal(got, lines) {
		t.Fatalf("lines:\n%s\nwant the golden's:\n%s", strings.Join(got, "\n"), strings.Join(lines, "\n"))
	}
}

// linesWith are the lines of lines starting with prefix.
func linesWith(lines []string, prefix string) []string {
	var out []string
	for _, l := range lines {
		if strings.HasPrefix(l, prefix) {
			out = append(out, l)
		}
	}
	return out
}

func TestAssertionCallsAreFound(t *testing.T) {
	t.Parallel()
	const file = `package p

import (
	"errors"
	"fmt"
	"testing"
)

func TestA(t *testing.T) {
	var tb testing.TB = t
	t.Errorf("a")
	tb.Fatal("b")
	check(t, 1)
	viaB(nil)
	viaF(nil)
	t.Run("c", func(t *testing.T) {
		t.Fatal("c")
	})
	_ = fmt.Errorf("d: %w", errors.ErrUnsupported)
	if false {
		logger{}.Fatal("e")
	}
}

func check(t *testing.T, n int) {
	t.Helper()
	if n != 1 {
		t.Fatal("n")
	}
}

func viaB(b *testing.B) { b.Fatalf("x") }

func viaF(f *testing.F) { f.Fail() }

type logger struct{}

func (logger) Fatal(...any) {}
`
	o := kindOutcome(t, removalMap(testAID), []string{"p/p.go", "package p\n", "p/a_test.go", file},
		[]string{"p/p.go", "package p\n", plantPath, "{}\n"})
	const id = "touched go:example.com/m/p.TestA p/a_test.go:"
	want := []string{id + "11", id + "12", id + "13", id + "14 reported in p/a_test.go:32-32",
		id + "15 reported in p/a_test.go:34-34", id + "17", id + "28", id + "32", id + "34"}
	if got := linesWith(o.printed, "touched "); exitOf(o) != 0 || !slices.Equal(got, want) {
		t.Fatalf("exit %d, touched %q (refused %q, differ %q); want 0, %q", exitOf(o), got, o.refused, o.differ, want)
	}
}

func TestAssertionUnitHoldsItsGuard(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, before, after string }{
		{"if", "\tif f(1) != 1 {\n\t\tt.Fatal(\"x\")\n\t}\n", "\tif false {\n\t\tt.Fatal(\"x\")\n\t}\n"},
		{"case", "\tswitch f(1) {\n\tcase 1:\n\t\tt.Fatal(\"x\")\n\t}\n", "\tswitch f(1) {\n\tcase 2:\n\t\tt.Fatal(\"x\")\n\t}\n"},
		{"range", "\tfor range []int{1} {\n\t\tt.Fatal(\"x\")\n\t}\n", "\tfor range []int{2} {\n\t\tt.Fatal(\"x\")\n\t}\n"},
	} {
		o := changeA(t, c.before, c.after)
		if exitOf(o) != 0 || len(linesWith(o.printed, "touched ")) != 1 || len(linesWith(o.printed, "added ")) != 1 ||
			len(linesWith(o.printed, "kept ")) != 0 {
			t.Errorf("%s: printed %q (refused %q, differ %q); want one touched and one added unit", c.name, o.printed,
				o.refused, o.differ)
		}
	}
	const unit = "\tif f(1) != 1 {\n\t\tt.Fatal(\"x\")\n\t}\n"
	o := bodyChange(t, changedMap(changedEntry(testAID, testA2ID), changedEntry(testA2ID)),
		testFile("\nfunc TestA(t *testing.T) {\n"+unit+"}\n"+helpers),
		testFile("\nfunc TestA2(t *testing.T) {\n"+unit+"}\n"+helpers))
	wantPrinted(t, o, []string{kept(7, 7, " (before the first change)")}, "touched ", "added ")
}

func TestUnitMovedIntoANewHelperIsTouchedAndAdded(t *testing.T) {
	t.Parallel()
	b := testFile("\nfunc TestA(t *testing.T) {\n\tif f(1) != 1 {\n\t\tt.Fatal(\"one\")\n\t}\n}\n" + helpers)
	a := testFile("\nfunc TestA2(t *testing.T) {\n\th(t, 1)\n}\n" + helpers +
		"\nfunc h(t *testing.T, n int) {\n\tt.Helper()\n\tif f(n) != n {\n\t\tt.Fatal(\"one\")\n\t}\n}\n")
	o := bodyChange(t, changedMap(changedEntry(testAID, testA2ID), changedEntry(testA2ID)), b, a)
	wantPrinted(t, o, []string{"touched go:example.com/m/p.TestA p/a_test.go:7",
		"added go:example.com/m/p.TestA2 p/a_test.go:6", "added go:example.com/m/p.TestA2 p/a_test.go:18",
		"computation go:example.com/m/p.TestA: 4 statements that are not assertions differ"})
}

func TestMergeOfNearCopiesIntoATablePrintsTouchedAndAddedUnits(t *testing.T) {
	t.Parallel()
	b := testFile("\nfunc TestA(t *testing.T) {\n\tif f(1) != 1 {\n\t\tt.Fatal(\"a\")\n\t}\n}\n" +
		"\nfunc TestB(t *testing.T) {\n\tif f(2) != 2 {\n\t\tt.Fatal(\"b\")\n\t}\n}\n" + helpers)
	a := testFile("\nfunc TestAB(t *testing.T) {\n\tfor _, c := range []int{1, 2} {\n\t\tif f(c) != c {\n" +
		"\t\t\tt.Fatal(c)\n\t\t}\n\t}\n}\n" + helpers)
	const ab = "go:example.com/m/p.TestAB"
	o := bodyChange(t, changedMap(changedEntry(testAID, ab), changedEntry("go:example.com/m/p.TestB", ab),
		changedEntry(ab)), b, a)
	wantPrinted(t, o, []string{"touched go:example.com/m/p.TestA p/a_test.go:7",
		"touched go:example.com/m/p.TestB p/a_test.go:13", "added " + ab + " p/a_test.go:8"})
	if added, comp := linesWith(o.printed, "added "), linesWith(o.printed, "computation "); len(added) != 1 ||
		len(comp) != 1 {
		t.Fatalf("printed %q; want one added line and one computation line", o.printed)
	}
}

func TestTwoShadowedErrChecksOneGuardChangedKeepOneUnit(t *testing.T) {
	t.Parallel()
	const check = "\tif err := error(nil); err != nil%s {\n\t\tt.Fatal(err)\n\t}\n"
	plain, changed := strings.Replace(check, "%s", "", 1), strings.Replace(check, "%s", " && f(1) == 1", 1)
	for _, c := range []struct{ name, after string }{
		{"the second changed", plain + changed},
		{"the first changed", changed + plain},
	} {
		o := changeA(t, plain+plain, c.after)
		touched, keptLines := linesWith(o.printed, "touched "), linesWith(o.printed, "kept ")
		if exitOf(o) != 0 || len(touched) != 1 || len(keptLines) != 1 || len(linesWith(o.printed, "added ")) != 1 {
			t.Errorf("%s: printed %q; want one touched, one kept and one added unit", c.name, o.printed)
		}
	}
}
