package main

import (
	"strings"
	"testing"
)

// unbuiltBody is the one declaration of a file this platform's build leaves out, before and after the commit.
const (
	unbuiltBodyBefore = "package p\n\nfunc hidden() int { return 10 }\n"
	unbuiltBodyAfter  = "package p\n\nfunc hidden() int { return 99 }\n"
)

// unbuiltLine is the refusal of a changed Go file no unit of its side compiles.
func unbuiltLine(name string) string {
	return "astequal: " + name + ": no package built on this platform holds it; the proof cannot compare it\n"
}

// otherPlatformFile is a file of package p no build on darwin or linux compiles.
const otherPlatformFile = "p/b_plan9.go"

// unbuiltFiles are the ways a Go file of the main module is in no unit: its name's platform, an unmet build
// constraint (a test file's too), a directory go list leaves out.
var unbuiltFiles = []struct{ name, header string }{
	{otherPlatformFile, ""},
	{"p/ignored.go", "//go:build ignore\n\n"},
	{"p/hidden_test.go", "//go:build plan9\n\n"},
	{"_left/left.go", ""},
	{"p/_prefixed.go", ""},
	{"tools/lone/lone.go", "//go:build ignore\n\n"},
}

func TestRenamesUnbuiltFileChangedRefused(t *testing.T) {
	t.Parallel()
	for _, unbuilt := range unbuiltFiles {
		t.Run(unbuilt.name, func(t *testing.T) {
			t.Parallel()
			dir, before, renamed := scanRenamesRepo(t, src(unbuilt.name, unbuilt.header+unbuiltBodyBefore),
				src(unbuilt.name, unbuilt.header+unbuiltBodyAfter))
			wantRenamesExit(t, dir, 2, unbuiltLine(unbuilt.name)+"astequal: refused\n", "", renamesMapPath, before, renamed)
			wantRenamesExit(t, dir, 2, unbuiltLine(unbuilt.name)+"astequal: refused\n", "", renamesMapPath, before)
		})
	}
}

func TestRenamesUnbuiltFileUnchangedEqual(t *testing.T) {
	t.Parallel()
	for _, unbuilt := range unbuiltFiles {
		t.Run(unbuilt.name, func(t *testing.T) {
			t.Parallel()
			dir, before, renamed := scanRenamesRepo(t, src(unbuilt.name, unbuilt.header+unbuiltBodyBefore), nil)
			wantRenamesExit(t, dir, 0, renamesConsistentLine, "", renamesMapPath, before, renamed)
		})
	}
}

// TestRenamesFileLeavingTheBuildRefused: a file compiled before and left out after holds bytes the compare never
// reads, its declaration standing in another file after.
func TestRenamesFileLeavingTheBuildRefused(t *testing.T) {
	t.Parallel()
	dir, before, renamed := scanRenamesRepo(t, src("p/c.go", "package p\n\nfunc kept() {}\n", "p/d.go", "package p\n"),
		src("p/c.go", "//go:build ignore\n\npackage p\n\nfunc kept() { println(1) }\n",
			"p/d.go", "package p\n\nfunc kept() {}\n"))
	wantRenamesExit(t, dir, 2, unbuiltLine("p/c.go")+"astequal: refused\n", "", renamesMapPath, before, renamed)
}

func TestRenamesUnbuiltFileMovedRefused(t *testing.T) {
	t.Parallel()
	const header = "//go:build ignore\n\n"
	dir, from, to := movedRepo(t, []string{"p/a.go", "package p\n", "p/z.go", header + unbuiltBodyBefore},
		[]string{"p/a.go", "package p\n", "p/b.go", header + unbuiltBodyAfter}, fileMoveMap)
	wantRenamesExit(t, dir, 2, unbuiltLine("p/b.go")+unbuiltLine("p/z.go")+"astequal: refused\n", "",
		renamesMapPath, from, to)
}

// TestRenamesOtherRulesKeepTheirGoFiles: a changed Go file another rule judges keeps that rule's verdict: rule T
// (gate/proofs, its own module), a Python-owned golden (gate/**/testdata), a golden no text entry names (testdata).
func TestRenamesOtherRulesKeepTheirGoFiles(t *testing.T) {
	t.Parallel()
	for _, kept := range []struct{ name, stdout string }{
		{"gate/proofs/drivers/d.go", "gate/proofs/drivers/d.go changed and is neither compared nor listed"},
		{"gate/bench/testdata/d.go", pythonOwnedRefusal("gate/bench/testdata/d.go")},
		{"p/testdata/d.go", goldenNotInTextRefusal("p/testdata/d.go")},
		{"gate/bench/d.go", "gate/bench/d.go: no package built on this platform holds it; the proof cannot compare it"},
	} {
		t.Run(kept.name, func(t *testing.T) {
			t.Parallel()
			header := "//go:build ignore\n\n"
			want := "astequal: " + kept.stdout + "\nastequal: refused\n"
			extra := src(kept.name, header+unbuiltBodyBefore)
			extra["gate/proofs/go.mod"] = []byte("module example.com/proofs\n\ngo 1.27\n")
			dir, before, renamed := scanRenamesRepo(t, extra, src(kept.name, header+unbuiltBodyAfter))
			wantRenamesExit(t, dir, 2, want, "", renamesMapPath, before, renamed)
		})
	}
}

// A test file that a split adds and go leaves out takes its tests out of every run. No entry that pairs the file would
// help, so the refusal says what keeps it out.
func TestSplitIntoAFileGoDoesNotBuildSaysWhy(t *testing.T) {
	t.Parallel()
	testA, testZ := emptyTest("p", "TestA"), emptyTest("p", "TestZ")
	for _, c := range []struct{ file, head, why string }{
		{"z_test.go", "//go:build long\n\n", "its //go:build line asks for long"},
		{"z_test.go", "//go:build !go1.1 || race\n\n", "its //go:build line asks for !go1.1 || race"},
		{"z_plan9_test.go", "", "its name is for plan9"},
		{"z_js_wasm_test.go", "//go:build long\n\n", "its name is for js wasm"},
	} {
		dir, from, to := kindRepo(t, []string{"p/p.go", "package p\n", "p/a_test.go", testA + "\nfunc TestZ(t *testing.T) {}\n"},
			[]string{"p/p.go", "package p\n", "p/a_test.go", testA, "p/" + c.file, c.head + testZ},
			strings.Replace(splitMap, "z_test.go", c.file, 1))
		want := "astequal: p/" + c.file + " is added or deleted, and go does not build it here: " + c.why +
			"; the proof cannot compare it\n"
		code, stdout, stderr := renamesIn(dir, kindMapPath, from, to)
		if code != 2 || stderr != "" || !strings.Contains(stdout, want) || strings.Contains(stdout, "pairs it") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want 2 with %q alone", c.file, code, stdout, stderr, want)
		}
	}
}

// A test moved into such a file is refused for that alone: the file it left is no missing entry of the map.
func TestMoveIntoAFileGoDoesNotBuildIsRefusedForThatAlone(t *testing.T) {
	t.Parallel()
	both := []string{"p/p.go", "package p\n", "q/q.go", "package q\n", "p/b_test.go", emptyTest("p_test", "TestB")}
	dir, from, to := kindRepo(t, append(both[:len(both):len(both)], "p/a_test.go", emptyTest("p_test", "TestA")),
		append(both[:len(both):len(both)], "q/a_test.go", "//go:build never\n\n"+emptyTest("q_test", "TestA")), moveTestAMap)
	want := "astequal: moves[0]: decls[0]: q/a_test.go declares p/p_test.TestA after the move, and go does not build " +
		"that file here: its //go:build line asks for never\nastequal: refused\n"
	wantRenamesExit(t, dir, 2, want, "", kindMapPath, from, to)
}
