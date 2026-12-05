package main

import (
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
