package main

import (
	"go/token"
	"strings"
	"testing"
)

// removalKeepFile is p's test file that stays: TestKeep and the helper it shares with TestDup.
const removalKeepFile = `package p

import "testing"

func TestKeep(t *testing.T) {
	if shared() != 1 {
		t.Fatal("keep")
	}
}

func shared() int { return 1 }
`

// removalDupFile is p's test file holding TestDup and its own assertion helper.
const removalDupFile = `package p

import "testing"

func dupHelper(t *testing.T, n int) {
	if n != 1 {
		t.Errorf("n %d", n)
	}
}

func TestDup(t *testing.T) {
	dupHelper(t, shared())
	if shared() != 1 {
		t.Fatal("dup")
	}
}
`

// removalMap removes TestDup with one plant.
func removalMap(ids ...string) *renameMap {
	m := &renameMap{schema: 2}
	for _, id := range ids {
		m.removed = append(m.removed, removedTest{id: id, what: "a duplicate",
			plants: []string{"docs/sprints/s1-1c-13-plants/TG-1.json"}})
	}
	return m
}

const dupID = "go:example.com/m/p.TestDup"

// removalBefore is p with both test files and the plant file absent.
func removalBefore() []string {
	return []string{"p/p.go", "package p\n", "p/a_test.go", removalKeepFile, "p/dup_test.go", removalDupFile}
}

// removalAfter is p with dup_test.go deleted and the plant file added.
func removalAfter() []string {
	return []string{"p/p.go", "package p\n", "p/a_test.go", removalKeepFile,
		"docs/sprints/s1-1c-13-plants/TG-1.json", "{}\n"}
}

func TestRemovedTestAbsentAfterIsEqual(t *testing.T) {
	t.Parallel()
	wantOutcome(t, kindOutcome(t, removalMap(dupID), removalBefore(), removalAfter()), 0,
		"removed with go:example.com/m/p.TestDup: p [test]: func example.com/m/p.dupHelper",
		"touched go:example.com/m/p.TestDup p/dup_test.go:12 reported in p/dup_test.go:5-9",
		"touched go:example.com/m/p.TestDup p/dup_test.go:14",
		"touched go:example.com/m/p.TestDup p/dup_test.go:7")
}

// A removed test's own variable leaves the initialisation order with it when its value depends on no place there.
func TestRemovalTakingAnUnusedTimeWithItIsEqual(t *testing.T) {
	t.Parallel()
	at := func(value string) []string {
		before := removalBefore()
		before[5] = strings.Replace(strings.Replace(before[5], "import \"testing\"", "import (\n\t\"testing\"\n\t\"time\"\n)\n\n"+
			"var day = "+value, 1), "func TestDup(t *testing.T) {\n", "func TestDup(t *testing.T) {\n\t_ = day\n", 1)
		return before
	}
	wantOutcome(t, kindOutcome(t, removalMap(dupID), at("time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)"), removalAfter()), 0)
	wantOutcome(t, kindOutcome(t, removalMap(dupID), at("time.Now()"), removalAfter()), 2,
		"package example.com/m/p: variable initialisation order differs")
}

func TestRemovalDeletingItsTestsFileIsNotRefusedAsUnpaired(t *testing.T) {
	t.Parallel()
	o := kindOutcome(t, removalMap(dupID), removalBefore(), removalAfter())
	for _, line := range o.refused {
		if strings.Contains(line, "no files or packages entry pairs it") {
			t.Fatalf("refused %q", o.refused)
		}
	}
	wantOutcome(t, o, 0)
}

func TestRemovalAndBodyChangeWithTheirPlantFilesAreNotRefusedAsUnpaired(t *testing.T) {
	t.Parallel()
	wantOutcome(t, kindOutcome(t, removalMap(dupID), removalBefore(), removalAfter()), 0)
}

func TestUnnamedFileUnderThePlantsDirectoryIsRefusedAsUnpaired(t *testing.T) {
	t.Parallel()
	after := append(removalAfter(), "docs/sprints/s1-1c-13-plants/TG-2.json", "{}\n")
	wantOutcome(t, kindOutcome(t, removalMap(dupID), removalBefore(), after), 2,
		"docs/sprints/s1-1c-13-plants/TG-2.json is added or deleted and no files or packages entry pairs it")
}

func TestTestRemovedWithoutAnEntryDiffers(t *testing.T) {
	t.Parallel()
	after := removalAfter()
	after[3] = strings.Replace(removalKeepFile, "func TestKeep", "func helperKeep", 1)
	m := removalMap(dupID)
	wantOutcome(t, kindOutcome(t, m, removalBefore(), after), 1,
		"go:example.com/m/p.TestKeep is removed and the map does not list it")
}

func TestRemovedTestStillDeclaredDiffers(t *testing.T) {
	t.Parallel()
	after := append(removalAfter(), "p/dup_test.go", removalDupFile)
	wantOutcome(t, kindOutcome(t, removalMap(dupID), removalBefore(), after), 1,
		"removed[0]: go:example.com/m/p.TestDup is still declared")
}

func TestRemovedIDThatIsNoTestBeforeIsRefused(t *testing.T) {
	t.Parallel()
	wantOutcome(t, kindOutcome(t, removalMap(dupID, "go:example.com/m/p.TestNone"), removalBefore(), removalAfter()),
		2, "removed[1]: go:example.com/m/p.TestNone is not a test at the before side")
}

func TestRemovalTakingAHelperOtherTestsUseDiffers(t *testing.T) {
	t.Parallel()
	after := removalAfter()
	after[3] = strings.Replace(removalKeepFile, "func shared() int { return 1 }\n", "", 1)
	after[3] = strings.Replace(after[3], "shared()", "1", 1)
	wantOutcome(t, kindOutcome(t, removalMap(dupID), removalBefore(), after), 1,
		"p [test]: func example.com/m/p.shared differs")
}

func TestRemovalDroppingAnInitIsRefused(t *testing.T) {
	t.Parallel()
	before := removalBefore()
	before[5] += "\nfunc init() {}\n"
	wantOutcome(t, kindOutcome(t, removalMap(dupID), before, removalAfter()), 2,
		"removal: harness p: init changes; a removal or body change keeps the harness")
}

func TestRemovalDroppingABlankVarIsRefused(t *testing.T) {
	t.Parallel()
	before := removalBefore()
	before[5] += "\nvar _ = shared()\n"
	wantOutcome(t, kindOutcome(t, removalMap(dupID), before, removalAfter()), 2,
		"removal: harness p: blank vars changes; a removal or body change keeps the harness")
}

func TestRemovalDroppingAFakeMethodOtherTestsReachDiffers(t *testing.T) {
	t.Parallel()
	before := removalBefore()
	before[3] += "\ntype fake struct{}\n\nfunc TestB(t *testing.T) { _ = fake{} }\n"
	before[5] += "\nfunc (fake) Write() {}\n"
	after := removalAfter()
	after[3] = before[3]
	wantOutcome(t, kindOutcome(t, removalMap(dupID), before, after), 1,
		"p [test]: method (example.com/m/p.fake).example.com/m/p.fake.Write is removed and reached by "+
			"go:example.com/m/p.TestB (p/a_test.go:15)")
}

func TestKindCommitChangingProductionIsRefused(t *testing.T) {
	t.Parallel()
	after := removalAfter()
	after[1] = "package p\n\nfunc Prod() {}\n"
	wantOutcome(t, kindOutcome(t, removalMap(dupID), removalBefore(), after), 2,
		"removal: p/p.go is not a test file; a removal changes test files only")
}

// twoTests is p/a_test.go with TestA's and TestB's bodies, then helpers and extra.
func twoTests(aBody, bBody, extra string) string {
	return testFile("\nfunc TestA(t *testing.T) {\n" + aBody + "}\n\nfunc TestB(t *testing.T) {\n" + bBody + "}\n" +
		helpers + extra)
}

func TestBodyChangeOfAListedTestIsAccepted(t *testing.T) {
	t.Parallel()
	o := changeA(t, "\tif f(1) != 1 {\n\t\tt.Fatal(\"one\")\n\t}\n", "\tif f(1) != 1 {\n\t\tt.Fatal(\"first\")\n\t}\n")
	wantPrinted(t, o, []string{changedLine, "touched go:example.com/m/p.TestA p/a_test.go:7",
		"added go:example.com/m/p.TestA p/a_test.go:7"})
}

func TestBodyChangeOfAnUnlistedTestDiffers(t *testing.T) {
	t.Parallel()
	o := bodyChange(t, changedMap(changedEntry(testAID)), twoTests("\tuse(f(1))\n", "\tuse(f(2))\n", ""),
		twoTests("\tuse(g(1))\n", "\tuse(g(2))\n", ""))
	wantOutcome(t, o, 1, "go:example.com/m/p.TestB differs and changed does not list it")
}

func TestBodyChangeTouchingAHelperOtherTestsUseDiffers(t *testing.T) {
	t.Parallel()
	const h = "\nfunc h() int { return %s }\n"
	o := bodyChange(t, changedMap(changedEntry(testAID)),
		twoTests("\tuse(h())\n", "\tuse(h())\n", strings.Replace(h, "%s", "1", 1)),
		twoTests("\tuse(h())\n", "\tuse(h())\n", strings.Replace(h, "%s", "2", 1)))
	wantOutcome(t, o, 1, "p [test]: func example.com/m/p.h differs and is used by go:example.com/m/p.TestB "+
		"(p/a_test.go:9); list every test it changes")
}

func TestBodyChangeAddingAHelperOnlyItUsesIsAccepted(t *testing.T) {
	t.Parallel()
	o := bodyChange(t, changedMap(changedEntry(testAID)), twoTests("\tuse(1)\n", "\tuse(2)\n", ""),
		twoTests("\tuse(h())\n", "\tuse(2)\n", "\nfunc h() int { return 1 }\n"))
	wantOutcome(t, o, 0, changedLine)
}

// splitTestA is TestA split into TestA1 and TestA2, TestA2 in file a2 (p/a_test.go or a new file); entries the map's.
func splitTestA(t *testing.T, a2 string, entries ...changedTest) renameOutcome {
	t.Helper()
	before := []string{"p/a_test.go", testFile("\nfunc TestA(t *testing.T) {\n\tuse(1)\n\tuse(2)\n}\n" + helpers)}
	a1 := "\nfunc TestA1(t *testing.T) {\n\tuse(1)\n}\n"
	a2Decl := "\nfunc TestA2(t *testing.T) {\n\tuse(2)\n}\n"
	after := []string{"p/a_test.go", testFile(a1 + a2Decl + helpers), plantPath, "{}\n"}
	if a2 != "p/a_test.go" {
		after = []string{"p/a_test.go", testFile(a1 + helpers), a2, testFile(a2Decl), plantPath, "{}\n"}
	}
	return kindOutcome(t, changedMap(entries...), before, after)
}

const (
	testA1ID = "go:example.com/m/p.TestA1"
	testA2ID = "go:example.com/m/p.TestA2"
)

func TestSplitListingEveryNewIDIsAccepted(t *testing.T) {
	t.Parallel()
	o := splitTestA(t, "p/a_test.go", changedEntry(testAID, testA1ID, testA2ID), changedEntry(testA1ID),
		changedEntry(testA2ID))
	wantOutcome(t, o, 0, changedLine)
}

func TestSplitAddingAFileIsNotRefusedAsUnpaired(t *testing.T) {
	t.Parallel()
	o := splitTestA(t, "p/a2_test.go", changedEntry(testAID, testA1ID, testA2ID), changedEntry(testA1ID),
		changedEntry(testA2ID))
	wantOutcome(t, o, 0, changedLine)
}

func TestSplitWithAnUnlistedNewIDDiffers(t *testing.T) {
	t.Parallel()
	o := splitTestA(t, "p/a_test.go", changedEntry(testAID, testA1ID), changedEntry(testA1ID))
	wantOutcome(t, o, 1, "go:example.com/m/p.TestA2 differs and changed does not list it")
}

func TestChangedPlantMissingFromTheCommitIsRefused(t *testing.T) {
	t.Parallel()
	b := testFile("\nfunc TestA(t *testing.T) {\n\tuse(f(1))\n}\n" + helpers)
	o := kindOutcome(t, changedMap(changedEntry(testAID)), []string{"p/a_test.go", b},
		[]string{"p/a_test.go", strings.Replace(b, "f(1)", "g(1)", 1)})
	wantOutcome(t, o, 2, "changed[0]: plant docs/sprints/s1-1c-13-plants/TG-1.json is not in the commit")
}

func TestBodyChangeInARenameMapDiffers(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	b := testFile("\nfunc TestA(t *testing.T) {\n\tuse(f(1))\n}\n" + helpers)
	a := strings.ReplaceAll(strings.Replace(b, "use(f(1))", "use(f(2))", 1), "f(", "fx(")
	m := &renameMap{schema: 2, goNames: []goRename{{pkg: "example.com/m/p", object: "f",
		path: parseObjectPath("f"), to: "fx"}}}
	v, _, err := compareRenamedSides(module(t, fset, "p/a_test.go", b), module(t, fset, "p/a_test.go", a), m, fset)
	if err != nil || renamedExit(v) != 1 {
		t.Fatalf("compareRenamedSides: exit %d, refused %q, differ %q, err %v; want exit 1", renamedExit(v), v.refused,
			v.differ, err)
	}
}

func TestBodyChangeEditingAnInterfaceCalledFakeMethodDiffers(t *testing.T) {
	t.Parallel()
	const fake = "\ntype fake struct{}\n\nfunc (fake) Write() int { return %s }\n"
	o := bodyChange(t, changedMap(changedEntry(testAID)),
		twoTests("\tuse(f(1))\n", "\t_ = fake{}\n", strings.Replace(fake, "%s", "1", 1)),
		twoTests("\tuse(g(1))\n", "\t_ = fake{}\n", strings.Replace(fake, "%s", "2", 1)))
	wantOutcome(t, o, 1, "p [test]: method (example.com/m/p.fake).example.com/m/p.fake.Write differs and is used by "+
		"go:example.com/m/p.TestB (p/a_test.go:9); list every test it changes")
}

func TestBodyChangeAddingAnInitIsRefused(t *testing.T) {
	t.Parallel()
	b := testFile("\nfunc TestA(t *testing.T) {\n\tuse(f(1))\n}\n" + helpers)
	o := bodyChange(t, changedMap(changedEntry(testAID)), b,
		strings.Replace(b, "use(f(1))", "use(g(1))", 1)+"\nfunc init() {}\n")
	wantOutcome(t, o, 2, "body change: harness p: init changes; a removal or body change keeps the harness")
}

func TestChangedIDGoneAfterWithoutSuccessorsIsRefused(t *testing.T) {
	t.Parallel()
	o := splitTestA(t, "p/a_test.go", changedEntry(testAID), changedEntry(testA1ID), changedEntry(testA2ID))
	wantOutcome(t, o, 2, "changed[0]: go:example.com/m/p.TestA is gone after and names no successors; a test "+
		"removed is a removed entry")
}

func TestChangedIDAtNeitherSideIsRefused(t *testing.T) {
	t.Parallel()
	b := testFile("\nfunc TestA(t *testing.T) {\n\tuse(f(1))\n}\n" + helpers)
	o := bodyChange(t, changedMap(changedEntry("go:example.com/m/p.TestZ"), changedEntry(testAID)), b,
		strings.Replace(b, "f(1)", "g(1)", 1))
	wantOutcome(t, o, 2, "changed[0]: go:example.com/m/p.TestZ is at neither side")
}

func TestIntoNamingNoTestAfterDiffers(t *testing.T) {
	t.Parallel()
	o := splitTestA(t, "p/a_test.go", changedEntry(testAID, testA1ID, testA2ID, "go:example.com/m/p.TestA9"),
		changedEntry(testA1ID), changedEntry(testA2ID))
	wantOutcome(t, o, 1, "changed[0]: into: go:example.com/m/p.TestA9 is not a test after")
}

func TestRemovalTakingATypeWithItsMethodIsEqual(t *testing.T) {
	t.Parallel()
	before := removalBefore()
	before[5] += "\ntype logger struct{}\n\nfunc (logger) Fatal(...any) {}\n\nfunc TestUsesLogger(t *testing.T) {}\n"
	before[5] = strings.Replace(before[5], "func TestDup(t *testing.T) {\n", "func TestDup(t *testing.T) {\n"+
		"\tlogger{}.Fatal()\n", 1)
	wantOutcome(t, kindOutcome(t, removalMap(dupID, "go:example.com/m/p.TestUsesLogger"), before, removalAfter()), 0,
		"removed with go:example.com/m/p.TestDup: p [test]: type example.com/m/p.logger",
		"removed with go:example.com/m/p.TestDup: p [test]: method (example.com/m/p.logger).example.com/m/p.logger.Fatal")
}

func TestRemovalWithAnExceptionLoads(t *testing.T) {
	t.Parallel()
	const mapBody = `{"schema": 2, "commit": "test(p): TestDup is removed", "removed": [{` +
		`"id": "go:github.com/vorsar/cep/p.TestDup", "what": "test", "proof": {` +
		`"plants": ["docs/sprints/s1-1c-13-plants/TG-1.json"], "exceptions": [` +
		`{"unit": "p/dup_test.go:14", "reason": "the check reads a value no repository file holds"}]}}]}` + "\n"
	dir := gitRepo(t, src("go.mod", "module github.com/vorsar/cep\n\ngo 1.27\n", "p/p.go", "package p\n",
		"p/a_test.go", removalKeepFile, "p/dup_test.go", removalDupFile))
	before := gitIn(t, dir, "rev-parse", "HEAD")
	after := commitFiles(t, dir, src(kindMapPath, mapBody, plantPath, "{}\n"), "p/dup_test.go")
	code, stdout, stderr := renamesIn(dir, kindMapPath, before, after)
	if want := "astequal: touched go:github.com/vorsar/cep/p.TestDup p/dup_test.go:14\n"; code != 0 ||
		!strings.Contains(stdout, want) {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, want)
	}
}
