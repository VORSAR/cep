package main

import (
	"strings"
	"testing"
)

// lineCommentRule ends the refusal of a line comment.
const lineCommentRule = "a line comment gives the code after it a place in another file, and the proof finds code by its " +
	"place\nastequal: refused\n"

// failingTestA is TestA of package pkg, which fails; passingTestA, which checks nothing, follows the comment beside.
func failingTestA(pkg string) string {
	return "package " + pkg + "\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { t.Fatal(\"ran\") }\n"
}

func passingTestA(pkg, beside string) string {
	return "package " + pkg + "\n\nimport \"testing\"\n\n" + beside + "TestA(t *testing.T) {}\n"
}

// A line comment names the file and line of the code after it, so TestA, emptied by the move, is looked for in the
// file the comment names.
func TestMoveUnderALineCommentIsRefused(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, before, after, rAfter, place string }{
		{"of a later file of the destination", failingTestA("p_test"), passingTestA("q_test", "//line q_test.go:1\nfunc "),
			pureR, "q/a_test.go:5"},
		{"inside the declaration", failingTestA("p_test"), passingTestA("q_test", "func /*line q_test.go:1*/ "), pureR,
			"q/a_test.go:5"},
		{"of no file", failingTestA("p_test"), passingTestA("q_test", "//line z_test.go:1\nfunc "), pureR, "q/a_test.go:5"},
		{"with a column", failingTestA("p_test"), passingTestA("q_test", "//line q_test.go:1:1\nfunc "), pureR,
			"q/a_test.go:5"},
		{"at the before side", passingTestA("p_test", "//line b_test.go:1\nfunc "), failingTestA("q_test"), pureR,
			"p/a_test.go:5"},
		{"in a file the move does not name", failingTestA("p_test"), failingTestA("q_test"),
			strings.Replace(pureR, "func setS", "//line s_test.go:1\nfunc setS", 1), "r/r_test.go:7"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			before, after := moveTestAPairs(pureR, c.rAfter)
			before[1], after[1] = c.before, c.after
			dir, from, to := kindRepo(t, before, after, moveTestAMap)
			code, stdout, stderr := renamesIn(dir, kindMapPath, from, to)
			if code != 2 || stderr != "" || !strings.HasSuffix(stdout, ": "+c.place+": "+lineCommentRule) {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit 2 and the line comment at %s", code, stdout, stderr, c.place)
			}
		})
	}
}

// A rename commit looks its code up by place too.
func TestRenameUnderALineCommentIsRefused(t *testing.T) {
	t.Parallel()
	before, after := movedPackageSides("io", "box")
	tests := func(body string) []string { return []string{"p/z_test.go", passingTestA("p", body)} }
	dir, from, to := movedRepo(t, append(before, tests("func ")...), append(after, tests("//line b.go:1\nfunc ")...),
		packageMoveMap)
	code, stdout, stderr := renamesIn(dir, renamesMapPath, from, to)
	if code != 2 || stderr != "" || !strings.HasSuffix(stdout, ": p/z_test.go:5: "+lineCommentRule) {
		t.Errorf("exit %d, stdout %q, stderr %q; want exit 2 and the line comment at p/z_test.go:5", code, stdout, stderr)
	}
}

// Text that only looks like one names no place: the compiler reads no space before the word, and no comment in a string.
func TestMoveBesideWordsOfALineIsEqual(t *testing.T) {
	t.Parallel()
	const words = "// line q_test.go:1\n// TestA holds each\n//lines of a file.\nfunc TestA(t *testing.T) {\n" +
		"\tif t.Name() == \"//line q_test.go:1\" {\n\t\tt.Fatal(\"ran\")\n\t}\n}\n"
	before, after := moveTestAPairs(pureR, pureR)
	before[1] = "package p_test\n\nimport \"testing\"\n\n" + words
	after[1] = "package q_test\n\nimport \"testing\"\n\n" + words
	dir, from, to := kindRepo(t, before, after, moveTestAMap)
	if code, stdout, stderr := renamesIn(dir, kindMapPath, from, to); code != 0 || stderr != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want exit 0", code, stdout, stderr)
	}
}
