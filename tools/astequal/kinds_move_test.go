package main

import (
	"slices"
	"strings"
	"testing"
)

// abMove moves internal/a's TestMoved to internal/b.
var abMove = &renameMap{schema: 2, moves: []testMove{{from: "internal/a", to: "internal/b",
	decls: []string{"internal/a/a.TestMoved"}}}}

// abSides are internal/a holding aBefore's tests before and aAfter's after, internal/b holding TestKeepB, and
// TestMoved in internal/b/moved_test.go after; extra pairs join both sides.
func abSides(aBefore, aAfter string, extra ...string) (before, after []string) {
	before = slices.Concat([]string{"internal/a/a_test.go", aBefore, "internal/b/b_test.go",
		testFileOf("b", "TestKeepB")}, extra)
	after = slices.Concat([]string{"internal/a/a_test.go", aAfter, "internal/b/b_test.go",
		testFileOf("b", "TestKeepB"), "internal/b/moved_test.go", testFileOf("b", "TestMoved")}, extra)
	return before, after
}

func TestMoveWhoseRowsDifferDiffers(t *testing.T) {
	t.Parallel()
	g := registry(raceRepeat("race-stress-a", "20", "5m", "./internal/a"))
	before, after := abSides(testFileOf("a", "TestKeepA", "TestMoved"), testFileOf("a", "TestKeepA"),
		"gate/registry.json", g)
	wantOutcome(t, kindOutcome(t, abMove, before, after), 1, "rows go:example.com/m/internal/a.TestMoved -> "+
		"go:example.com/m/internal/b.TestMoved: race-repeat: before [count=20 tiers=[nightly]]; after []")
}

func TestMoveReorderingTestsIsNotAnOrderRefusal(t *testing.T) {
	t.Parallel()
	before, after := abSides(testFileOf("a", "TestKeepA", "TestMoved", "TestKeepA2"),
		testFileOf("a", "TestKeepA", "TestKeepA2"))
	wantOutcome(t, kindOutcome(t, abMove, before, after), 0,
		"1 declarations moved, 0 copied, 1 tests; harness, rows and paths equal")
}

func TestMoveChangingAnUnlistedDeclarationDiffersAtKindLevel(t *testing.T) {
	t.Parallel()
	helper := func(n string) string { return "\nfunc helper() int { return " + n + " }\n" }
	before, after := abSides(testFileOf("a", "TestKeepA", "TestMoved")+helper("1"),
		testFileOf("a", "TestKeepA")+helper("2"))
	wantOutcome(t, kindOutcome(t, abMove, before, after), 1, "internal/a [test]: func example.com/m/internal/a.helper differs")
}

func TestBlankImportChangeInAKindCommitDiffers(t *testing.T) {
	t.Parallel()
	withEmbed := func(src string) string {
		return strings.Replace(src, "import \"testing\"", "import (\n\t_ \"embed\"\n\t\"testing\"\n)", 1)
	}
	before, after := abSides(withEmbed(testFileOf("a", "TestKeepA", "TestMoved")), testFileOf("a", "TestKeepA"))
	wantOutcome(t, kindOutcome(t, abMove, before, after), 1, `internal/a [test]: import "embed" as _ differs`)
}

// abRepo commits internal/a with TestKeepA and, in moved_test.go, TestMoved, and internal/b with TestKeepB, then
// moves moved_test.go whole into internal/b under abMove's map with extra files added, and runs the rename mode.
func abRepo(t *testing.T, extra ...string) (int, string) {
	t.Helper()
	dir := gitRepo(t, src("go.mod", tinyModule, "internal/a/a_test.go", testFileOf("a", "TestKeepA"),
		"internal/a/moved_test.go", testFileOf("a", "TestMoved"), "internal/b/b_test.go", testFileOf("b", "TestKeepB")))
	before := gitIn(t, dir, "rev-parse", "HEAD")
	mapBody := `{"schema": 2, "commit": "test(b): TestMoved moves to internal/b", "moves": [{"from": "internal/a", ` +
		`"to": "internal/b", "decls": ["internal/a/a.TestMoved"]}]}` + "\n"
	after := commitFiles(t, dir, src(append([]string{"internal/b/moved_test.go", testFileOf("b", "TestMoved"),
		kindMapPath, mapBody}, extra...)...), "internal/a/moved_test.go")
	code, stdout, stderr := renamesIn(dir, kindMapPath, before, after)
	return code, stdout + stderr
}

func TestMoveOfAWholeFileIsNotRefusedAsUnpaired(t *testing.T) {
	t.Parallel()
	code, out := abRepo(t)
	if want := "astequal: 1 declarations moved, 0 copied, 1 tests; harness, rows and paths equal\n"; code != 0 ||
		!strings.Contains(out, want) {
		t.Fatalf("exit %d, output %q; want 0 with %q", code, out, want)
	}
}

func TestMoveAddingAnUnaccountedFileIsRefused(t *testing.T) {
	t.Parallel()
	code, out := abRepo(t, "internal/b/x_test.go", "package b\n\nfunc unlisted() {}\n")
	if want := "astequal: internal/b/x_test.go is added or deleted and no files or packages entry pairs it\n"; code != 2 ||
		!strings.Contains(out, want) {
		t.Fatalf("exit %d, output %q; want 2 with %q", code, out, want)
	}
}
