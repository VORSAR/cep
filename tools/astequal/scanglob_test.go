package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// globMoveMap moves q/zz_qex.go to q/zz_qhandex.go (invented names): the base name zz_qex.go becomes zz_qhandex.go.
const globMoveMap = `{"schema": 1, "commit": "refactor: zz_qex.go -> zz_qhandex.go", "files": ` +
	`[{"from": "q/zz_qex.go", "to": "q/zz_qhandex.go"}]}` + "\n"

// globMovedWith is package q's a.go and zz_qex.go (zz_qhandex.go after), with the extra path-and-text pairs on both
// sides.
func globMovedWith(extra ...string) (before, after []string) {
	const old = "package q\n\nvar Old = 1\n"
	const body = "package q\n\nfunc F() int { return Old }\n"
	return append([]string{"q/a.go", old, "q/zz_qex.go", body}, extra...),
		append([]string{"q/a.go", old, "q/zz_qhandex.go", body}, extra...)
}

// TestRenamesMovedFilePatternLeftRefused: a glob pattern whose match a move changes, or a word-boundary fragment of
// the old base name the new one does not share, is a leftover (decisions.md, S1.1c-12's PR 1 review, answer 5).
func TestRenamesMovedFilePatternLeftRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ text, line string }{
		{"package q\n\nimport \"path/filepath\"\n\nvar W, _ = filepath.Glob(\"*_qex.go\")\n",
			`leftover q/w_test.go:5: "*_qex.go" (pattern)`},
		{"package q\n\nvar W = \"q/z?_qex.go\"\n", `leftover q/w_test.go:3: "q/z?_qex.go" (pattern)`},
		{"package q\n\nimport \"strings\"\n\nvar W = strings.HasSuffix(\"n\", \"_qex.go\")\n",
			`leftover q/w_test.go:5: "_qex.go" (fragment)`},
		{"package q\n\nvar W = \"qex.go\"\n", `leftover q/w_test.go:3: "qex.go" (fragment)`},
	} {
		before, after := globMovedWith("q/w_test.go", tc.text)
		dir, from, to := movedRepo(t, before, after, globMoveMap)
		code, stdout, stderr := renamesIn(dir, renamesMapPath, from, to)
		if code != 2 || !strings.Contains(stdout, tc.line) {
			t.Errorf("%q: exit %d stdout %q stderr %q; want exit 2 with %q", tc.text, code, stdout, stderr, tc.line)
		}
	}
}

// TestRenamesMovedFilePatternNeighboursEqual: a pattern matching both names or neither, a pattern of another
// directory, a prefix both names share, and a pattern or fragment in a comment are no leftover.
func TestRenamesMovedFilePatternNeighboursEqual(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"package q\n\nvar W = []string{\"zz_*.go\", \"*.go\", \"other/*_qex.go\", \"zz_\", \"zz\", \".go\", \"_\"}\n",
		"package q\n\n// \"*_qex.go\" and \"_qex.go\" are named in a comment only\nvar W = 1\n",
	} {
		before, after := globMovedWith("q/w.go", text)
		dir, from, to := movedRepo(t, before, after, globMoveMap)
		wantMoveEqual(t, dir, from, to)
	}
}

// TestRenamesMovedFilePatternKeptEqual: a kept entry holds the pattern token.
func TestRenamesMovedFilePatternKeptEqual(t *testing.T) {
	t.Parallel()
	before, after := globMovedWith("q/w.go", "package q\n\nvar W = \"*_qex.go\"\n")
	kept := `"kept": [{"file": "q/w.go", "line": 3, "index": 0, "text": "\"*_qex.go\""}]`
	dir, from, to := movedRepo(t, before, after, strings.Replace(globMoveMap, `"files"`, kept+`, "files"`, 1))
	wantMoveEqual(t, dir, from, to)
}

// TestRenamesMovedFilePatternLiteralEqual: a literal turning a pattern or a fragment into the form that matches the
// new base name as the old one matched the old lies where the scan reports it, so the edit scope covers it.
func TestRenamesMovedFilePatternLiteralEqual(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ old, renamed string }{{"*_qex.go", "*_qhandex.go"}, {"_qex.go", "_qhandex.go"}} {
		const witness = "package q\n\nvar W = \"%s\"\n"
		before, _ := globMovedWith("q/w_test.go", strings.ReplaceAll(witness, "%s", tc.old))
		_, after := globMovedWith("q/w_test.go", strings.ReplaceAll(witness, "%s", tc.renamed))
		literal := `"literals": [{"file": "q/w_test.go", "line": 3, "from": "\"` + tc.old + `\"", "to": "\"` +
			tc.renamed + `\""}]`
		dir, from, to := movedRepo(t, before, after, strings.Replace(globMoveMap, `"files"`, literal+`, "files"`, 1))
		wantMoveEqual(t, dir, from, to)
	}
}

// sharedNamePatterns is the name-pattern table both proofs read (the Python proof's test_rename_glob reads it too).
const sharedNamePatterns = "gate/bench/tests/testdata/renamecheck/name_patterns.json"

func TestNamePatternMatchDiffers(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(sharedNamePatterns)))
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Cases []struct {
			Pattern string `json:"pattern"`
			Old     string `json:"old"`
			New     string `json:"new"`
			Want    bool   `json:"want"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &table); err != nil || len(table.Cases) == 0 {
		t.Fatalf("%s: %v (%d cases)", sharedNamePatterns, err, len(table.Cases))
	}
	for _, tc := range table.Cases {
		if got := patternMatchDiffers(tc.Pattern, tc.Old, tc.New); got != tc.Want {
			t.Errorf("patternMatchDiffers(%q, %q, %q) = %t; want %t", tc.Pattern, tc.Old, tc.New, got, tc.Want)
		}
	}
}

// TestRenamesMovedFilePatternEnteringRefused: a pattern the before side holds already that matches the new base name
// but not the old one is a file entering it, a leftover.
func TestRenamesMovedFilePatternEnteringRefused(t *testing.T) {
	t.Parallel()
	before, after := globMovedWith("q/w_test.go", "package q\n\nvar W = \"*_qhandex.go\"\n")
	dir, from, to := movedRepo(t, before, after, globMoveMap)
	code, stdout, stderr := renamesIn(dir, renamesMapPath, from, to)
	const want = `leftover q/w_test.go:3: "*_qhandex.go" (pattern)`
	if code != 2 || !strings.Contains(stdout, want) {
		t.Fatalf("exit %d stdout %q stderr %q; want exit 2 with %q", code, stdout, stderr, want)
	}
}
