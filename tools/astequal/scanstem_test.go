package main

import (
	"strings"
	"testing"
)

// stemMoveMap moves pk/vv_in.go to pk/vv_intake.go: the stem vv_in becomes vv_intake.
const stemMoveMap = `{"schema": 1, "commit": "refactor: vv_in.go -> vv_intake.go", "files": ` +
	`[{"from": "pk/vv_in.go", "to": "pk/vv_intake.go"}]}` + "\n"

// stemMovedWith is package pk's a.go and vv_in.go (vv_intake.go after), with the extra path-and-text
// pairs on both sides.
func stemMovedWith(extra ...string) (before, after []string) {
	const old = "package pk\n\nvar Old = 1\n"
	const body = "package pk\n\nfunc F() int { return Old }\n"
	return append([]string{"pk/a.go", old, "pk/vv_in.go", body}, extra...),
		append([]string{"pk/a.go", old, "pk/vv_intake.go", body}, extra...)
}

// TestRenamesMovedFileStemLeftRefused: a string holding a moved .go file's old stem as a whole token, its spelled
// directory agreeing with the move's old one, is a leftover (the owner's decision of 2026-12-01, WA-2).
func TestRenamesMovedFileStemLeftRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, text, line string }{
		{"q/w_test.go", "package q\n\nvar W = \"vv_in\" + \".go\"\n", `leftover q/w_test.go:3: "vv_in" (string)`},
		{"q/v.go", "package q\n\nvar X = \"d\"\nvar V = X + \"/vv_in\"\n", `leftover q/v.go:4: "vv_in" (string)`},
		{"q/u_test.go", "package q\n\nvar U = \"../pk/vv_in\"\n",
			`leftover q/u_test.go:3: "vv_in" (string)`},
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
		"package q\n\nvar W = []string{\"other/vv_in\", \"gate/q/vv_in\", \"vv_in_test\", \"xvv_in\"}\n",
		"package q\n\n// vv_in is named in a comment only\nvar W = 1\n",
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
	before, after := stemMovedWith("q/w.go", "package q\n\nvar W = \"vv_in.go\"\n")
	dir, from, to := movedRepo(t, before, after, stemMoveMap)
	code, stdout, stderr := renamesIn(dir, renamesMapPath, from, to)
	const want, stem = `leftover q/w.go:3: "vv_in.go" (string)`, `"vv_in" (string)`
	if code != 2 || !strings.Contains(stdout, want) || strings.Contains(stdout, stem) {
		t.Fatalf("exit %d stdout %q stderr %q; want exit 2 with %q and no %q", code, stdout, stderr, want, stem)
	}
}

// TestRenamesMovedFileStemImportPathEqual: an import path names a package, never a file, so the standard library's
// "bytes" beside a bytes.go → wq_buf.go move is no leftover.
func TestRenamesMovedFileStemImportPathEqual(t *testing.T) {
	t.Parallel()
	const old = "package p\n\nvar Old = 1\n"
	const body = "package p\n\nfunc F() int { return Old }\n"
	const user = "package q\n\nimport \"bytes\"\n\nvar M bytes.Buffer\n"
	before := []string{"p/a.go", old, "p/bytes.go", body, "q/w.go", user}
	after := []string{"p/a.go", old, "p/wq_buf.go", body, "q/w.go", user}
	mapBody := `{"schema": 1, "commit": "refactor: bytes.go -> wq_buf.go", "files": ` +
		`[{"from": "p/bytes.go", "to": "p/wq_buf.go"}]}` + "\n"
	dir, from, to := movedRepo(t, before, after, mapBody)
	wantMoveEqual(t, dir, from, to)
}

func TestRenamesMovedFileStemKeptEqual(t *testing.T) {
	t.Parallel()
	before, after := stemMovedWith("q/w.go", "package q\n\nvar W = \"vv_in\" + \".go\"\n")
	kept := `"kept": [{"file": "q/w.go", "line": 3, "index": 0, "text": "\"vv_in\""}]`
	dir, from, to := movedRepo(t, before, after, strings.Replace(stemMoveMap, `"files"`, kept+`, "files"`, 1))
	wantMoveEqual(t, dir, from, to)
}

// TestRenamesMovedFileStemLiteralEqual: a literal renaming the old stem to the new one lies where the scan reports
// the old stem, so the edit scope covers it.
func TestRenamesMovedFileStemLiteralEqual(t *testing.T) {
	t.Parallel()
	const witness = "package q\n\nvar W = \"%s\" + \".go\"\n"
	before, _ := stemMovedWith("q/w_test.go", strings.ReplaceAll(witness, "%s", "vv_in"))
	_, after := stemMovedWith("q/w_test.go", strings.ReplaceAll(witness, "%s", "vv_intake"))
	literal := `"literals": [{"file": "q/w_test.go", "line": 3, "from": "\"vv_in\"", "to": "\"vv_intake\""}]`
	dir, from, to := movedRepo(t, before, after, strings.Replace(stemMoveMap, `"files"`, literal+`, "files"`, 1))
	wantMoveEqual(t, dir, from, to)
}
