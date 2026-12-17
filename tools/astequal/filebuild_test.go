package main

import (
	"fmt"
	"strings"
	"testing"
)

// buildNameCase is a commit that gives a file of package p, whose test TestA it holds, another name or place. refused
// is the whole refusal, "" for a commit the proof accepts.
type buildNameCase struct {
	name, mapBody string
	before, after map[string]string
	refused       string
}

func runBuildNameCases(t *testing.T, cases []buildNameCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			before, after := fuzzSides(nil, tc.before, tc.after)
			dir, from, to := kindRepo(t, before, after, tc.mapBody)
			code, stdout, stderr := renamesIn(dir, kindMapPath, from, to)
			want := 0
			if tc.refused != "" {
				want = 2
			}
			if code != want || stderr != "" || !strings.Contains(stdout, tc.refused) {
				t.Fatalf("exit %d, stdout %q, stderr %q; want exit %d and %q", code, stdout, stderr, want, tc.refused)
			}
		})
	}
}

// renamedFile is the case of p's file from, holding TestA, renamed to to.
func renamedFile(from, to, refused string) buildNameCase {
	testA := emptyTest("p", "TestA")
	return buildNameCase{name: from + " to " + to, refused: refused,
		mapBody: fmt.Sprintf(`{"schema": 2, "commit": "test(p): a file's name", "files": [{"from": "p/%s", "to": "p/%s"}]}`+
			"\n", from, to),
		before: map[string]string{"p/" + from: testA}, after: map[string]string{"p/" + to: testA}}
}

// A file's name tells go whether it holds tests and for which platforms it is built, so a rename that changes either
// stops its tests, though no token of them differs.
func TestFileRenameThatChangesWhatGoBuildsIsRefused(t *testing.T) {
	t.Parallel()
	runBuildNameCases(t, []buildNameCase{
		renamedFile("a_test.go", "a_tests.go",
			"files[0]: go reads p/a_test.go as a test file and p/a_tests.go as a file of the package"),
		renamedFile("a_test.go", "a_darwin_test.go",
			"files[0]: go reads p/a_test.go as a test file and p/a_darwin_test.go as a test file for darwin"),
		renamedFile("a_test.go", "a_linux_arm64_test.go", "as a test file for arm64 linux"),
		renamedFile("a_test.go", "a_arm64_test.go", "as a test file for arm64"),
		renamedFile("a_test.go", "a_darwin.x_test.go", "as a test file for darwin"),
		renamedFile("a_test.go", "_a_test.go", "and p/_a_test.go as a file no package holds"),
		renamedFile("a_test.go", ".a_test.go", "and p/.a_test.go as a file no package holds"),
		renamedFile("a_linux_test.go", "a_test.go",
			"go reads p/a_linux_test.go as a test file for linux and p/a_test.go as a test file"),
		renamedFile("a.go", "a_test.go", "go reads p/a.go as a file of the package and p/a_test.go as a test file"),
	})
}

// A rename that leaves what go builds as it was refuses nothing: an element of the name that is no platform, or a
// platform's name that begins it, is a name like any other.
func TestFileRenameThatKeepsWhatGoBuildsIsEqual(t *testing.T) {
	t.Parallel()
	runBuildNameCases(t, []buildNameCase{
		renamedFile("c_test.go", "d_test.go", ""),
		renamedFile("c_test.go", "linux_test.go", ""),
		renamedFile("c_test.go", "c_unix_test.go", ""),
		renamedFile("c_test.go", "c_darwin_rows_test.go", ""),
	})
}

// A move or a package's rename into a directory ./... leaves out takes its tests out of every run: no package holds
// them, so the proof finds nothing to compare them with.
func TestMoveOrRenameIntoADirectoryGoLeavesOutIsNotAccepted(t *testing.T) {
	t.Parallel()
	testA := emptyTest("r", "TestA")
	rename := func(to string) string {
		return fmt.Sprintf(`{"schema": 2, "commit": "refactor: r's place", "packages": [{"from": "r", "to": "%s"}]}`+"\n", to)
	}
	packages := func(to, refused string) buildNameCase {
		return buildNameCase{name: to, mapBody: rename(to), refused: refused,
			before: map[string]string{"r/r.go": "package r\n", "r/r_test.go": testA},
			after:  map[string]string{to + "/r.go": "package r\n", to + "/r_test.go": testA}}
	}
	const unbuilt = ": no package built on this platform holds it; the proof cannot compare it"
	runBuildNameCases(t, []buildNameCase{
		packages("_r", "_r/r_test.go"+unbuilt), packages(".r", ".r/r_test.go"+unbuilt),
		packages("vendor/r", "vendor/r/r_test.go"+unbuilt), packages("testdata/r", "testdata/r/r_test.go changed and is not"),
		{name: "a move", mapBody: strings.Replace(moveTestAMap, `"to": "q"`, `"to": "q/testdata/q"`, 1),
			before:  map[string]string{"p/a_test.go": emptyTest("p_test", "TestA")},
			after:   map[string]string{"q/testdata/q/a_test.go": emptyTest("q_test", "TestA")},
			refused: "q/testdata/q/a_test.go changed and is not in text"},
	})
}

// A name with a second dot is read by go up to its first one, so a declaration that moves there is built for the
// platform before it. The refusal is one text on every platform, though no one of them builds every file here: a
// declaration that this platform does not build in its new file is judged by that file.
func TestMoveOrSplitIntoAFileOfAnotherBuildIsRefused(t *testing.T) {
	t.Parallel()
	testA := func(pkg string) string { return emptyTest(pkg, "TestA") }
	moveTo := func(name, to, head, refused string) buildNameCase {
		return buildNameCase{name: name, mapBody: moveTestAMap, before: map[string]string{"p/a_test.go": testA("p_test")},
			after: map[string]string{"q/" + to: head + testA("q_test")}, refused: "moves[0]: decls[0]: " + refused}
	}
	const asPlain = "go reads p/a_test.go as a test file and q/"
	runBuildNameCases(t, []buildNameCase{
		moveTo("a move", "a_darwin.x_test.go", "", asPlain+"a_darwin.x_test.go as a test file for darwin"),
		moveTo("a move to linux", "a_linux.x_test.go", "", asPlain+"a_linux.x_test.go as a test file for linux"),
		moveTo("a move to a plain name", "a_windows_test.go", "", asPlain+"a_windows_test.go as a test file for windows"),
		moveTo("a move under a +build line", "a_test.go", "// +build !linux\n\n", "q/a_test.go has a // +build line"),
		moveTo("a move under a +build line for linux", "a_test.go", "// +build linux\n\n",
			"q/a_test.go has a // +build line"),
		moveTo("a move under a constraint no platform meets", "a_test.go", "//go:build never\n\n",
			"q/a_test.go declares p/p_test.TestA after the move, and go does not build that file here: its //go:build line "+
				"asks for never"),
		{name: "a split", mapBody: strings.Replace(splitMap, "z_test.go", "z_darwin.x_test.go", 1),
			before:  map[string]string{"p/a_test.go": testA("p") + "\nfunc TestZ(t *testing.T) {}\n"},
			after:   map[string]string{"p/a_test.go": testA("p"), "p/z_darwin.x_test.go": emptyTest("p", "TestZ")},
			refused: "reshapes[0]: p/z_darwin.x_test.go has a second dot, and go reads a name up to its first"},
		{name: "a plain split", mapBody: splitMap,
			before: map[string]string{"p/a_test.go": testA("p") + "\nfunc TestZ(t *testing.T) {}\n"},
			after:  map[string]string{"p/a_test.go": testA("p"), "p/z_test.go": emptyTest("p", "TestZ")}},
		{name: "a plain move", mapBody: moveTestAMap, before: map[string]string{"p/a_test.go": testA("p_test")},
			after: map[string]string{"q/a_test.go": testA("q_test")}},
	})
}
