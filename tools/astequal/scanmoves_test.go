package main

import (
	"encoding/json"
	"os"
	"path/filepath"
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
		{"q/w_test.go", "package q\n\nimport \"path\"\n\nfunc W() string { return path.Join(\"d\", \"z.go\") }\n",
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

// TestRenamesMovedFileBaseNameComputedPrefixRefused: g/p/z.go moves to g/p/b.go; a string joining a computed part
// to "/p/z.go" spells the old directory's last folder after the computed part, so it is a leftover (the qualified
// needle g/p/z.go does not occur in it).
func TestRenamesMovedFileBaseNameComputedPrefixRefused(t *testing.T) {
	t.Parallel()
	const old = "package p\n\nvar Old = 1\n"
	const body = "package p\n\nfunc F() int { return Old }\n"
	const joined = "package q\n\nvar X = \"d\"\nvar V = X + \"/p/z.go\"\n"
	before := []string{"g/p/a.go", old, "g/p/z.go", body, "q/v.go", joined}
	after := []string{"g/p/a.go", old, "g/p/b.go", body, "q/v.go", joined}
	mapBody := `{"schema": 1, "commit": "refactor: z.go -> b.go", "files": [{"from": "g/p/z.go", "to": "g/p/b.go"}]}` + "\n"
	dir, from, to := movedRepo(t, before, after, mapBody)
	const want = `leftover q/v.go:4: "z.go" (string)`
	if code, stdout, stderr := renamesIn(dir, renamesMapPath, from, to); code != 2 || !strings.Contains(stdout, want) {
		t.Fatalf("exit %d stdout %q stderr %q; want exit 2 with %q", code, stdout, stderr, want)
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

// sharedBaseNames is the base-name table both proofs read (the Python proof's test_rename_scan reads it too).
const sharedBaseNames = "gate/bench/tests/testdata/renamecheck/base_names.json"

func TestBaseNameOccurrences(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(sharedBaseNames)))
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Cases []struct {
			Text string `json:"text"`
			Base string `json:"base"`
			Dir  string `json:"dir"`
			Want int    `json:"want"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &table); err != nil || len(table.Cases) == 0 {
		t.Fatalf("%s: %v (%d cases)", sharedBaseNames, err, len(table.Cases))
	}
	for _, tc := range table.Cases {
		if got := len(baseNameOccurrences(tc.Text, tc.Base, tc.Dir)); got != tc.Want {
			t.Errorf("baseNameOccurrences(%q, %q, %q) = %d occurrences; want %d", tc.Text, tc.Base, tc.Dir, got, tc.Want)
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
	before, after := movedFileWith("q/w.go",
		"package q\n\nimport \"path\"\n\nfunc W() string { return path.Join(\"d\", \"z.go\") }\n")
	kept := `"kept": [{"file": "q/w.go", "line": 5, "index": 0, "text": "\"z.go\""}]`
	dir, from, to := movedRepo(t, before, after, strings.Replace(fileMoveMap, `"files"`, kept+`, "files"`, 1))
	wantMoveEqual(t, dir, from, to)
}

// TestRenamesMovedFileBaseNameLiteral: a Go file move pairs its base name's runs as a .py move pairs its dotted
// parts (z → b), so a literal renaming the old base name to the new one is equal; one changing the extension or
// naming an unrelated file is refused by the token rule.
func TestRenamesMovedFileBaseNameLiteral(t *testing.T) {
	t.Parallel()
	const witness = "package q\n\nimport \"path\"\n\nfunc W() string { return path.Join(\"d\", \"%s\") }\n"
	before, _ := movedFileWith("q/w_test.go", strings.ReplaceAll(witness, "%s", "z.go"))
	for _, tc := range []struct{ to, reason string }{
		{"b.go", ""},
		{"b.py", "(go → py is not a pair of the map)"},
		{"c.go", "(z → c is not a pair of the map)"},
	} {
		_, after := movedFileWith("q/w_test.go", strings.ReplaceAll(witness, "%s", tc.to))
		literal := `"literals": [{"file": "q/w_test.go", "line": 5, "from": "\"z.go\"", "to": "\"` + tc.to + `\""}]`
		dir, from, to := movedRepo(t, before, after, strings.Replace(fileMoveMap, `"files"`, literal+`, "files"`, 1))
		if tc.reason == "" {
			wantMoveEqual(t, dir, from, to)
			continue
		}
		code, stdout, stderr := renamesIn(dir, renamesMapPath, from, to)
		if code != 2 || !strings.Contains(stdout, tc.reason) {
			t.Fatalf("%s: exit %d stdout %q stderr %q; want exit 2 with %q", tc.to, code, stdout, stderr, tc.reason)
		}
	}
}
