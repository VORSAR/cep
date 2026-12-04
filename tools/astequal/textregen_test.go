package main

import (
	"os"
	"path/filepath"
	"testing"
)

// regenGoldenPath is the regenerated file of the rule R fixture.
const regenGoldenPath = "q/testdata/case.golden"

// regenTestSource is the rule R fixture's package q: TestWrites writes "after\n" to testdata/case.golden under
// -update only; TestReads passes and writes nothing; TestSkips is skipped.
const regenTestSource = "package q\n\nimport (\n\t\"flag\"\n\t\"os\"\n\t\"testing\"\n)\n\n" +
	"var update = flag.Bool(\"update\", false, \"rewrite testdata/case.golden\")\n\n" +
	"func TestWrites(t *testing.T) {\n\tif *update {\n" +
	"\t\tif err := os.WriteFile(\"testdata/case.golden\", []byte(\"after\\n\"), 0o644); err != nil {\n" +
	"\t\t\tt.Fatal(err)\n\t\t}\n\t}\n}\n\n" +
	"func TestReads(t *testing.T) {}\n\n" +
	"func TestSkips(t *testing.T) { t.Skip(\"never runs\") }\n"

// regenTree commits the fixture module with the golden holding the after bytes "after\n", and returns the tree.
func regenTree(t *testing.T) string {
	t.Helper()
	return gitRepo(t, src("go.mod", tinyModule, "q/q_test.go", regenTestSource, regenGoldenPath, "after\n"))
}

// ruleRBeforeSide is a before side whose golden holds "before\n".
func ruleRBeforeSide() side {
	return side{files: map[string][]byte{regenGoldenPath: []byte("before\n")},
		tracked: map[string]bool{regenGoldenPath: true}}
}

// wantRuleR runs rule R for text[0] in tree and wants refusal ("" wants the proof), then wants the tree's golden to
// hold the after bytes again and git status to be clean, as it was: rule R always puts the after bytes back.
func wantRuleR(t *testing.T, tree string, text textFile, before side, refusal string) {
	t.Helper()
	if got := textRegenerationRefusal(tree, 0, text, before); got != refusal {
		t.Errorf("rule R for %+v: got %q, want %q", text, got, refusal)
	}
	if got, err := os.ReadFile(filepath.Join(tree, filepath.FromSlash(text.file))); err != nil || string(got) != "after\n" {
		t.Errorf("after rule R the golden holds %q (%v), want the after bytes %q", got, err, "after\n")
	}
	if status := gitIn(t, tree, "status", "--porcelain", "--untracked-files=all"); status != "" {
		t.Errorf("after rule R git status is %q, want it clean as before the run", status)
	}
}

// TestRuleRMissingTestRefused: a text entry naming a test the package lacks is refused before any run.
func TestRuleRMissingTestRefused(t *testing.T) {
	t.Parallel()
	wantRuleR(t, regenTree(t), textFile{file: regenGoldenPath, test: "TestNoSuchTest", flag: "-update"}, ruleRBeforeSide(),
		"text[0]: TestNoSuchTest is not a test of ./q")
}

// TestRuleRTestThatDoesNotWriteRefused: a real test that passes but never writes the file, run with a
// test-binary flag, leaves the before bytes, which are not the committed ones.
func TestRuleRTestThatDoesNotWriteRefused(t *testing.T) {
	t.Parallel()
	wantRuleR(t, regenTree(t), textFile{file: regenGoldenPath, test: "TestReads", flag: "-test.v"}, ruleRBeforeSide(),
		"text[0]: q/testdata/case.golden is not what TestReads -test.v writes")
}

// TestRuleRFlagLeftOutRefused: TestWrites writes the file only under -update; run without it, the before bytes stay.
func TestRuleRFlagLeftOutRefused(t *testing.T) {
	t.Parallel()
	wantRuleR(t, regenTree(t), textFile{file: regenGoldenPath, test: "TestWrites"}, ruleRBeforeSide(),
		"text[0]: q/testdata/case.golden is not what TestWrites writes")
}

// TestRuleRSkippedTestRefused: a test that exists but skips does not pass, so it did not run.
func TestRuleRSkippedTestRefused(t *testing.T) {
	t.Parallel()
	wantRuleR(t, regenTree(t), textFile{file: regenGoldenPath, test: "TestSkips", flag: "-update"}, ruleRBeforeSide(),
		"text[0]: TestSkips did not run")
}

// TestRuleRRegeneratedFromBeforeEqual is the neighbour: TestWrites -update turns the before bytes into exactly the
// committed after bytes, so rule R proves the file.
func TestRuleRRegeneratedFromBeforeEqual(t *testing.T) {
	t.Parallel()
	wantRuleR(t, regenTree(t), textFile{file: regenGoldenPath, test: "TestWrites", flag: "-update"}, ruleRBeforeSide(), "")
}

// TestRuleRFileNewAtTheAfterSideEqual: the before side lacks the file, so rule R deletes it before the run; TestWrites
// -update writes it again.
func TestRuleRFileNewAtTheAfterSideEqual(t *testing.T) {
	t.Parallel()
	wantRuleR(t, regenTree(t), textFile{file: regenGoldenPath, test: "TestWrites", flag: "-update"},
		side{files: map[string][]byte{}, tracked: map[string]bool{}}, "")
}
