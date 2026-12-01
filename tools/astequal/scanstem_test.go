package main

import (
	"strings"
	"testing"
)

// stemMoveMap moves runtime/router_in.go to runtime/router_intake.go: the stem router_in becomes router_intake.
const stemMoveMap = `{"schema": 1, "commit": "refactor: router_in.go -> router_intake.go", "files": ` +
	`[{"from": "runtime/router_in.go", "to": "runtime/router_intake.go"}]}` + "\n"

// stemMovedWith is package runtime's a.go and router_in.go (router_intake.go after), with the extra path-and-text
// pairs on both sides.
func stemMovedWith(extra ...string) (before, after []string) {
	const old = "package runtime\n\nvar Old = 1\n"
	const body = "package runtime\n\nfunc F() int { return Old }\n"
	return append([]string{"runtime/a.go", old, "runtime/router_in.go", body}, extra...),
		append([]string{"runtime/a.go", old, "runtime/router_intake.go", body}, extra...)
}

// TestRenamesMovedFileStemLeftRefused: a string holding a moved .go file's old stem as a whole token, its spelled
// directory agreeing with the move's old one, is a leftover (the owner's decision of 2026-12-01, WA-2).
func TestRenamesMovedFileStemLeftRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, text, line string }{
		{"q/w_test.go", "package q\n\nvar W = \"router_in\" + \".go\"\n", `leftover q/w_test.go:3: "router_in" (string)`},
		{"q/v.go", "package q\n\nvar X = \"d\"\nvar V = X + \"/router_in\"\n", `leftover q/v.go:4: "router_in" (string)`},
		{"q/u_test.go", "package q\n\nvar U = \"../runtime/router_in\"\n",
			`leftover q/u_test.go:3: "router_in" (string)`},
	} {
		before, after := stemMovedWith(tc.name, tc.text)
		dir, from, to := movedRepo(t, before, after, stemMoveMap)
		code, stdout, stderr := renamesIn(dir, renamesMapPath, from, to)
		if code != 2 || !strings.Contains(stdout, tc.line) {
			t.Errorf("%s: exit %d stdout %q stderr %q; want exit 2 with %q", tc.name, code, stdout, stderr, tc.line)
		}
	}
}

// TestRenamesMovedFileStemNeighboursEqual: the stem in another directory's path, inside a longer name, or in a
// comment is no leftover.
func TestRenamesMovedFileStemNeighboursEqual(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"package q\n\nvar W = []string{\"other/router_in\", \"gate/q/router_in\", \"router_in_test\", \"xrouter_in\"}\n",
		"package q\n\n// router_in is named in a comment only\nvar W = 1\n",
	} {
		before, after := stemMovedWith("q/w.go", text)
		dir, from, to := movedRepo(t, before, after, stemMoveMap)
		wantMoveEqual(t, dir, from, to)
	}
}

// TestRenamesMovedFileStemBaseNameOnce: the old base name is the base-name needle's leftover alone; the stem inside
// it is no second line.
func TestRenamesMovedFileStemBaseNameOnce(t *testing.T) {
	t.Parallel()
	before, after := stemMovedWith("q/w.go", "package q\n\nvar W = \"router_in.go\"\n")
	dir, from, to := movedRepo(t, before, after, stemMoveMap)
	code, stdout, stderr := renamesIn(dir, renamesMapPath, from, to)
	const want, stem = `leftover q/w.go:3: "router_in.go" (string)`, `"router_in" (string)`
	if code != 2 || !strings.Contains(stdout, want) || strings.Contains(stdout, stem) {
		t.Fatalf("exit %d stdout %q stderr %q; want exit 2 with %q and no %q", code, stdout, stderr, want, stem)
	}
}

// TestRenamesMovedFileStemImportPathEqual: an import path names a package, never a file, so the standard library's
// "sync" beside a sync.go → stepper.go move is no leftover.
func TestRenamesMovedFileStemImportPathEqual(t *testing.T) {
	t.Parallel()
	const old = "package p\n\nvar Old = 1\n"
	const body = "package p\n\nfunc F() int { return Old }\n"
	const user = "package q\n\nimport \"sync\"\n\nvar M sync.Mutex\n"
	before := []string{"p/a.go", old, "p/sync.go", body, "q/w.go", user}
	after := []string{"p/a.go", old, "p/stepper.go", body, "q/w.go", user}
	mapBody := `{"schema": 1, "commit": "refactor: sync.go -> stepper.go", "files": ` +
		`[{"from": "p/sync.go", "to": "p/stepper.go"}]}` + "\n"
	dir, from, to := movedRepo(t, before, after, mapBody)
	wantMoveEqual(t, dir, from, to)
}

func TestRenamesMovedFileStemKeptEqual(t *testing.T) {
	t.Parallel()
	before, after := stemMovedWith("q/w.go", "package q\n\nvar W = \"router_in\" + \".go\"\n")
	kept := `"kept": [{"file": "q/w.go", "line": 3, "index": 0, "text": "\"router_in\""}]`
	dir, from, to := movedRepo(t, before, after, strings.Replace(stemMoveMap, `"files"`, kept+`, "files"`, 1))
	wantMoveEqual(t, dir, from, to)
}

// TestRenamesMovedFileStemLiteralEqual: a literal renaming the old stem to the new one lies where the scan reports
// the old stem, so the edit scope covers it.
func TestRenamesMovedFileStemLiteralEqual(t *testing.T) {
	t.Parallel()
	const witness = "package q\n\nvar W = \"%s\" + \".go\"\n"
	before, _ := stemMovedWith("q/w_test.go", strings.ReplaceAll(witness, "%s", "router_in"))
	_, after := stemMovedWith("q/w_test.go", strings.ReplaceAll(witness, "%s", "router_intake"))
	literal := `"literals": [{"file": "q/w_test.go", "line": 3, "from": "\"router_in\"", "to": "\"router_intake\""}]`
	dir, from, to := movedRepo(t, before, after, strings.Replace(stemMoveMap, `"files"`, literal+`, "files"`, 1))
	wantMoveEqual(t, dir, from, to)
}
