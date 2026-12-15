package main

import (
	"strings"
	"testing"
)

// moveTestAMap moves TestA from p's external test package to q's; splitMap splits p's a_test.go in two.
const (
	moveTestAMap = `{"schema": 2, "commit": "test(q): TestA moves to q", "moves": [{"from": "p", "to": "q", ` +
		`"decls": ["p/p_test.TestA"], "qualifiers": {}, "copies": []}]}` + "\n"
	splitMap = `{"schema": 2, "commit": "test(p): a_test.go splits", "reshapes": [{"dir": "p", ` +
		`"from": ["a_test.go"], "to": ["a_test.go", "z_test.go"]}]}` + "\n"
)

// pureR and effectfulR are package r's test file, which no move or split touches: w's initialiser writes s in one and
// not in the other.
const (
	pureR      = "package r\n\nvar s = 1\n\nvar w = setS()\n\nfunc setS() int {\n\treturn s\n}\n"
	effectfulR = "package r\n\nvar s = 1\n\nvar w = setS()\n\nfunc setS() int {\n\ts = 2\n\treturn s\n}\n"
)

// refusedAtStartup is the command's output when the side breaks the precondition in effectfulR alone.
func refusedAtStartup(side string) string {
	return "astequal: " + side + ": r/r_test.go:5: w has a start-up effect: calls example.com/m/r.setS: writes " +
		"example.com/m/r.s; the proof assumes a start-up with no effects (archcheck's startup-effects check)\n"
}

// kindRepo is movedRepo for a schema-2 map.
func kindRepo(t *testing.T, before, after []string, mapBody string) (dir, from, to string) {
	t.Helper()
	dir = gitRepo(t, filesOf(before))
	from = gitIn(t, dir, "rev-parse", "HEAD")
	files, deleted := filesOf(after), []string(nil)
	for name := range filesOf(before) {
		if _, held := files[name]; !held {
			deleted = append(deleted, name)
		}
	}
	files[kindMapPath] = []byte(mapBody)
	return dir, from, commitFiles(t, dir, files, deleted...)
}

// moveTestAPairs are the TestA move's two sides with r's test file rBefore and rAfter.
func moveTestAPairs(rBefore, rAfter string) (before, after []string) {
	both := []string{"p/p.go", "package p\n", "q/q.go", "package q\n", "r/r.go", "package r\n",
		"p/b_test.go", emptyTest("p_test", "TestB"), "q/q_test.go", emptyTest("q_test", "TestQ")}
	before = append([]string{"p/a_test.go", emptyTest("p_test", "TestA"), "r/r_test.go", rBefore}, both...)
	after = append([]string{"q/a_test.go", emptyTest("q_test", "TestA"), "r/r_test.go", rAfter}, both...)
	return before, after
}

func TestMoveProofRefusesBeforeSideStartupEffect(t *testing.T) {
	t.Parallel()
	before, after := moveTestAPairs(effectfulR, pureR)
	dir, from, to := kindRepo(t, before, after, moveTestAMap)
	wantRenamesExit(t, dir, 2, refusedAtStartup("before")+"astequal: refused\n", "", kindMapPath, from, to)
}

func TestMoveProofRefusesAfterSideStartupEffect(t *testing.T) {
	t.Parallel()
	before, after := moveTestAPairs(pureR, effectfulR)
	dir, from, to := kindRepo(t, before, after, moveTestAMap)
	const refused = "astequal: refused\n"
	wantRenamesExit(t, dir, 2, refusedAtStartup("after")+refused, "", kindMapPath, from, to)
	wantRenamesExit(t, dir, 2, refusedAtStartup("after")+refused, "", kindMapPath, from) // the work tree
}

// An effect both sides hold in a package the move does not touch is refused at each.
func TestMoveProofRefusesAStartupEffectAtBothSides(t *testing.T) {
	t.Parallel()
	before, after := moveTestAPairs(effectfulR, effectfulR)
	dir, from, to := kindRepo(t, before, after, moveTestAMap)
	wantRenamesExit(t, dir, 2, refusedAtStartup("before")+refusedAtStartup("after")+"astequal: refused\n", "",
		kindMapPath, from, to)
}

func TestMoveProofOfAPureStartupIsEqual(t *testing.T) {
	t.Parallel()
	before, after := moveTestAPairs(pureR, pureR)
	dir, from, to := kindRepo(t, before, after, moveTestAMap)
	if code, stdout, stderr := renamesIn(dir, kindMapPath, from, to); code != 0 || stderr != "" ||
		!strings.Contains(stdout, "1 declarations moved, 0 copied, 1 tests") {
		t.Fatalf("exit %d, stdout %q, stderr %q; want exit 0 and the move's counts", code, stdout, stderr)
	}
}

// splitPairs are a split of p's a_test.go, beside r's test file.
func splitPairs(r string) (before, after []string) {
	both := []string{"p/p.go", "package p\n", "r/r.go", "package r\n", "r/r_test.go", r}
	const testZ = "\nfunc TestZ(t *testing.T) {}\n"
	before = append([]string{"p/a_test.go", emptyTest("p", "TestA") + testZ}, both...)
	after = append([]string{"p/a_test.go", emptyTest("p", "TestA"), "p/z_test.go", emptyTest("p", "TestZ")}, both...)
	return before, after
}

// A reshape's compare leaves variables out of the initialisation order as a move's does, so it needs the same
// precondition.
func TestReshapeProofRefusesAStartupEffect(t *testing.T) {
	t.Parallel()
	before, after := splitPairs(effectfulR)
	dir, from, to := kindRepo(t, before, after, splitMap)
	wantRenamesExit(t, dir, 2, refusedAtStartup("before")+refusedAtStartup("after")+"astequal: refused\n", "",
		kindMapPath, from, to)
	before, after = splitPairs(pureR)
	dir, from, to = kindRepo(t, before, after, splitMap)
	if code, stdout, stderr := renamesIn(dir, kindMapPath, from, to); code != 0 || stderr != "" {
		t.Fatalf("a pure start-up: exit %d, stdout %q, stderr %q; want exit 0", code, stdout, stderr)
	}
}

// A rename map with no reshape compares every initialisation order exactly, so nothing it proves rests on what a
// start-up does.
func TestPlainRenameOfATreeWithAStartupEffectIsEqual(t *testing.T) {
	t.Parallel()
	before, after := movedPackageSides("io", "box")
	r := []string{"s/s.go", "package s\n", "s/s_test.go", strings.Replace(effectfulR, "package r", "package s", 1)}
	dir, from, to := movedRepo(t, append(before, r...), append(after, r...), packageMoveMap)
	wantMoveEqual(t, dir, from, to)
}
