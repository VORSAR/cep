package main

import (
	"strings"
	"testing"
)

// movedFileWith is movedFile's sides (p/z.go moved to p/b.go, fileMoveMap) with the extra path-and-text pairs on
// both sides.
func movedFileWith(extra ...string) (before, after []string) {
	const body = "func F() int { return Old }\n"
	return append(movedFile("p/z.go", body), extra...), append(movedFile("p/b.go", body), extra...)
}

func TestRenamesMovedFileBaseNameLeftRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, text, line string }{
		{"q/w_test.go", "package q\n\nimport \"path\"\n\nvar W = path.Join(\"d\", \"z.go\")\n",
			`leftover q/w_test.go:5: "z.go" (string)`},
		{"ci.yaml", "steps:\n  - run: go test ./p # z.go here is a comment\n  - file: z.go\n",
			`leftover ci.yaml:3: "z.go" (string)`},
		{"list.json", "{\"files\": [\"d\", \"z.go\"]}\n", `leftover list.json:1: "z.go" (string)`},
	} {
		before, after := movedFileWith(tc.name, tc.text)
		dir, from, to := movedRepo(t, before, after, fileMoveMap)
		code, stdout, stderr := renamesIn(dir, renamesMapPath, from, to)
		if code != 2 || !strings.Contains(stdout+stderr, tc.line) {
			t.Fatalf("%s: exit %d stdout %q stderr %q; want exit 2 with %q", tc.name, code, stdout, stderr, tc.line)
		}
	}
}

func TestRenamesMovedFileBaseNameNeighboursEqual(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"package q\n\nvar W = []string{\"bz.go\", \"z.go.orig\", \"other/z.go\", \"gate/q/z.go\", \"z.gopher\"}\n",
		"package q\n\n// z.go is named in a comment only\nvar W = 1\n",
	} {
		before, after := movedFileWith("q/w.go", text)
		dir, from, to := movedRepo(t, before, after, fileMoveMap)
		wantMoveEqual(t, dir, from, to)
	}
}

func TestBaseNameOccurrences(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		s    string
		want int
	}{{"z.go", 1}, {"p/z.go", 1}, {"./p/z.go", 1}, {"d/p/z.go", 1}, {"q/z.go", 0}, {"bz.go", 0}, {"z.go.orig", 0},
		{"z.go z.go", 2}} {
		if got := len(baseNameOccurrences(tc.s, "z.go", "p")); got != tc.want {
			t.Errorf("baseNameOccurrences(%q) = %d occurrences; want %d", tc.s, got, tc.want)
		}
	}
	if !sameTrailingSegments("a/b", ".") || keepsBase() {
		t.Error("a root directory agrees with every directory; a move keeping the base name has no base form")
	}
}

// keepsBase reports a move keeping its base name as having no base-name form.
func keepsBase() bool {
	_, ok := baseNameForm(pathMove{from: "a/z.go", to: "b/z.go"})
	return ok
}

func TestRenamesMovedFileBaseNameKeptEqual(t *testing.T) {
	t.Parallel()
	before, after := movedFileWith("q/w.go", "package q\n\nimport \"path\"\n\nvar W = path.Join(\"d\", \"z.go\")\n")
	kept := `"kept": [{"file": "q/w.go", "line": 5, "index": 0, "text": "\"z.go\""}]`
	dir, from, to := movedRepo(t, before, after, strings.Replace(fileMoveMap, `"files"`, kept+`, "files"`, 1))
	wantMoveEqual(t, dir, from, to)
}
