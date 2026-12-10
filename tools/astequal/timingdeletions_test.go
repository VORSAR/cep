package main

import (
	"slices"
	"strings"
	"testing"
)

// timingList is gate/timing.json with one go entry per "<pkg> <test>" pair, count 10 and timeout_s 300, one entry per
// line as the committed file writes them, and no py entry.
func timingList(entries ...string) string {
	var lines []string
	for _, e := range entries {
		pkg, test, _ := strings.Cut(e, " ")
		lines = append(lines, `    {"pkg": "`+pkg+`", "test": "`+test+`", "count": 10, "timeout_s": 300}`)
	}
	return "{\n  \"schema\": 1,\n  \"go\": [\n" + strings.Join(lines, ",\n") + "\n  ],\n  \"py\": []\n}\n"
}

// removalWithTiming proves the removal of TestDup with gate/timing.json before and after added to both sides.
func removalWithTiming(t *testing.T, m *renameMap, before, after string) renameOutcome {
	t.Helper()
	return kindOutcome(t, m, append(removalBefore(), "gate/timing.json", before),
		append(removalAfter(), "gate/timing.json", after))
}

// dupTimingLine is the line a removal prints for TestDup's timing entry deleted with it.
const dupTimingLine = "removal: gate/timing.json: the entry for p TestDup goes with its test"

func TestRemovalDeletingItsTestsTimingEntryIsEqual(t *testing.T) {
	t.Parallel()
	o := removalWithTiming(t, removalMap(dupID), timingList("p TestKeep", "p TestDup"), timingList("p TestKeep"))
	wantOutcome(t, o, 0, dupTimingLine)
}

func TestRemovalLeavingItsTestsTimingEntryDoesNotReadTheFile(t *testing.T) {
	t.Parallel()
	list := timingList("p TestKeep", "p TestDup")
	o := removalWithTiming(t, removalMap(dupID), list, list)
	wantOutcome(t, o, 0)
	if slices.ContainsFunc(o.printed, func(line string) bool { return strings.Contains(line, "gate/timing.json") }) {
		t.Fatalf("printed %q; an unchanged gate/timing.json is no line of the removal", o.printed)
	}
}

func TestRemovalDeletingAKeptTestsTimingEntryDiffers(t *testing.T) {
	t.Parallel()
	o := removalWithTiming(t, removalMap(dupID), timingList("p TestKeep", "p TestDup"), timingList())
	wantOutcome(t, o, 1,
		"removal: gate/timing.json: the entry for p TestKeep is deleted and the map does not remove its test")
	if slices.Contains(o.differ, dupTimingLine) || len(o.differ) != 1 {
		t.Fatalf("differ %q; want only TestKeep's line", o.differ)
	}
}

func TestRemovalDeletingTheEntryOfItsTestsNameInAnotherPackageDiffers(t *testing.T) {
	t.Parallel()
	o := removalWithTiming(t, removalMap(dupID), timingList("p TestDup", "q TestDup"), timingList())
	wantOutcome(t, o, 1,
		"removal: gate/timing.json: the entry for q TestDup is deleted and the map does not remove its test")
}

func TestRemovalWithAnotherTimingEditDiffers(t *testing.T) {
	t.Parallel()
	before := timingList("p TestKeep", "p TestDup")
	for name, after := range map[string]string{
		"a count changes":     strings.Replace(timingList("p TestKeep"), `"count": 10`, `"count": 5`, 1),
		"an entry is added":   timingList("p TestKeep", "p TestNew"),
		"the entries reorder": timingList("q TestOther", "p TestKeep"),
		"a py entry is added": strings.Replace(timingList("p TestKeep"), `"py": []`,
			`"py": [{"id": "gate.x.tests.test_a", "runs": 2}]`, 1),
		"the removed test's entry stays and changes": strings.Replace(before, `"TestDup", "count": 10`,
			`"TestDup", "count": 5`, 1),
	} {
		b := before
		if name == "the entries reorder" {
			b = timingList("p TestKeep", "q TestOther", "p TestDup")
		}
		o := removalWithTiming(t, removalMap(dupID), b, after)
		if exitOf(o) != 1 || !slices.Contains(o.differ, "removal: gate/timing.json: changes other than deleting entries") {
			t.Errorf("%s: exit %d, refused %q, differ %q; want 1 with the other-change line", name, exitOf(o),
				o.refused, o.differ)
		}
	}
}

func TestRemovalWithATimingListOfAnotherShapeDiffers(t *testing.T) {
	t.Parallel()
	const other = "removal: gate/timing.json: changes other than deleting entries"
	for _, c := range []struct {
		name, before, after string
		want                []string
	}{
		{"a top level that is no object", timingList("p TestDup"), "[]\n",
			[]string{other}},
		{"a top level that was no object", "[]\n", timingList(), []string{other}},
		{"a go entry that is no object", strings.Replace(timingList("p TestDup"), "[\n", "[\n    \"x\",\n", 1),
			timingList(), []string{`removal: gate/timing.json: the entry for "x" is deleted and the map does not ` +
				`remove its test`}},
		{"a go value that is no array", `{"schema": 1, "go": {}, "py": []}`, `{"schema": 1, "go": {"a": 1}, "py": []}`,
			[]string{other}},
	} {
		o := removalWithTiming(t, removalMap(dupID), c.before, c.after)
		if exitOf(o) != 1 || !slices.Equal(o.differ, c.want) {
			t.Errorf("%s: exit %d, refused %q, differ %q; want 1 with %q", c.name, exitOf(o), o.refused, o.differ,
				c.want)
		}
	}
}

func TestRemovalWithATimingListThatDoesNotDecodeIsRefused(t *testing.T) {
	t.Parallel()
	o := removalWithTiming(t, removalMap(dupID), timingList("p TestKeep", "p TestDup"), "{\n")
	if exitOf(o) != 2 || !slices.ContainsFunc(o.refused, func(line string) bool {
		return strings.HasPrefix(line, "gate/timing.json: not JSON: ")
	}) {
		t.Fatalf("exit %d, refused %q; want 2 with gate/timing.json: not JSON", exitOf(o), o.refused)
	}
}

func TestRemovalWithALiteralOnTheTimingListLeavesItToRuleT(t *testing.T) {
	t.Parallel()
	m := removalMap(dupID)
	m.literals = []literalEdit{{file: "gate/timing.json", line: 5, from: "TestDup", to: "TestKeep2"}}
	o := removalWithTiming(t, m, timingList("p TestKeep", "p TestDup"), timingList("p TestKeep"))
	wantOutcome(t, o, 2)
	for _, line := range slices.Concat(o.refused, o.differ) {
		if strings.HasPrefix(line, "removal: gate/timing.json") {
			t.Fatalf("refused %q, differ %q; a listed literal leaves the file to rule T", o.refused, o.differ)
		}
	}
}

// splitWithTiming proves the split of TestA into TestA1 and TestA2 with gate/timing.json before and after added.
func splitWithTiming(t *testing.T, before, after string) renameOutcome {
	t.Helper()
	b := []string{"p/a_test.go", testFile("\nfunc TestA(t *testing.T) {\n\tuse(1)\n\tuse(2)\n}\n" + helpers),
		"gate/timing.json", before}
	a := []string{"p/a_test.go", testFile("\nfunc TestA1(t *testing.T) {\n\tuse(1)\n}\n" +
		"\nfunc TestA2(t *testing.T) {\n\tuse(2)\n}\n" + helpers), plantPath, "{}\n", "gate/timing.json", after}
	m := changedMap(changedEntry(testAID, testA1ID, testA2ID), changedEntry(testA1ID), changedEntry(testA2ID))
	return kindOutcome(t, m, b, a)
}

func TestBodyChangeDeletingAGoneTestsTimingEntryIsEqual(t *testing.T) {
	t.Parallel()
	o := splitWithTiming(t, timingList("p TestA", "p TestKeep"), timingList("p TestKeep"))
	wantOutcome(t, o, 0, "body change: gate/timing.json: the entry for p TestA goes with its test")
}

func TestBodyChangeDeletingAChangedTestsTimingEntryDiffers(t *testing.T) {
	t.Parallel()
	b := testFile("\nfunc TestA(t *testing.T) {\n\tuse(f(1))\n}\n" + helpers)
	o := kindOutcome(t, changedMap(changedEntry(testAID)), []string{"p/a_test.go", b, "gate/timing.json",
		timingList("p TestA")}, []string{"p/a_test.go", strings.Replace(b, "f(1)", "g(1)", 1), plantPath, "{}\n",
		"gate/timing.json", timingList()})
	wantOutcome(t, o, 1,
		"body change: gate/timing.json: the entry for p TestA is deleted and the map does not remove its test")
}

// timingRemovalRepo commits package p with TestKeep and TestDup, each with a gate/timing.json entry, then removes
// TestDup under a removal map with after as the timing list, and runs the rename mode over the two commits.
func timingRemovalRepo(t *testing.T, after string) (int, string) {
	t.Helper()
	dir := gitRepo(t, src("go.mod", "module github.com/vorsar/cep\n\ngo 1.27\n", "p/p.go", "package p\n",
		"p/a_test.go", removalKeepFile,
		"p/dup_test.go", removalDupFile, "gate/timing.json", timingList("p TestKeep", "p TestDup")))
	before := gitIn(t, dir, "rev-parse", "HEAD")
	const mapBody = `{"schema": 2, "commit": "test(p): TestDup is removed", "removed": [{` +
		`"id": "go:github.com/vorsar/cep/p.TestDup", "what": "test", "proof": {` +
		`"plants": ["docs/sprints/s1-1c-13-plants/TG-1.json"]}}]}` + "\n"
	files := src(kindMapPath, mapBody, plantPath, "{}\n", "gate/timing.json", after)
	afterRev := commitFiles(t, dir, files, "p/dup_test.go")
	code, stdout, stderr := renamesIn(dir, kindMapPath, before, afterRev)
	t.Logf("exit %d\n%s%s", code, stdout, stderr)
	return code, stdout + stderr
}

func TestRemovalCommitDeletingItsTimingEntryPrintsTheEntry(t *testing.T) {
	t.Parallel()
	code, out := timingRemovalRepo(t, timingList("p TestKeep"))
	if want := "astequal: " + dupTimingLine + "\n"; code != 0 || !strings.Contains(out, want) {
		t.Fatalf("exit %d, output %q; want 0 with %q", code, out, want)
	}
	code, out = timingRemovalRepo(t, timingList())
	if want := "astequal: removal: gate/timing.json: the entry for p TestKeep is deleted and the map does not " +
		"remove its test\n"; code != 1 || !strings.Contains(out, want) {
		t.Fatalf("with TestKeep's entry deleted: exit %d, output %q; want 1 with %q", code, out, want)
	}
}

func TestRenameCommitChangingTheTimingListUnlistedIsRefusedAsBefore(t *testing.T) {
	t.Parallel()
	file := func(name string) string {
		return "package p\n\nimport \"testing\"\n\nfunc " + name + "(t *testing.T) {}\n"
	}
	dir := gitRepo(t, src("go.mod", tinyModule, "p/p.go", "package p\n", "p/a_test.go", file("TestOld"),
		"gate/timing.json", timingList("p TestOld")))
	before := gitIn(t, dir, "rev-parse", "HEAD")
	const mapBody = `{"schema": 2, "commit": "refactor(p): TestOld -> TestNew", ` +
		`"go": [{"pkg": "example.com/m/p", "object": "TestOld", "to": "TestNew"}]}` + "\n"
	after := commitFiles(t, dir, src("p/a_test.go", file("TestNew"), "gate/timing.json", timingList("p TestNew"),
		kindMapPath, mapBody))
	code, stdout, stderr := renamesIn(dir, kindMapPath, before, after)
	if want := "astequal: gate/timing.json changed and is neither compared nor listed\n"; code != 2 ||
		!strings.Contains(stdout+stderr, want) {
		t.Fatalf("exit %d, output %q; want 2 with %q", code, stdout+stderr, want)
	}
}
