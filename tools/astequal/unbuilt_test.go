package main

import "testing"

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
