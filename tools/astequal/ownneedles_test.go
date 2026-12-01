package main

import (
	"encoding/json/v2"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// ownProofTestRoots are the proofs' own tests and fixtures, as repo paths: the Go proof's test files and testdata, and
// the Python proof's tests with their testdata.
var ownProofTestRoots = []string{"tools/astequal", "gate/bench/tests"}

// isOwnProofTestFile reports whether a repo path is one of the proofs' own tests or fixtures: under tools/astequal a
// _test.go file or a testdata file, anything under gate/bench/tests.
func isOwnProofTestFile(name string) bool {
	if rest, ok := strings.CutPrefix(name, "tools/astequal/"); ok {
		return strings.HasPrefix(rest, "testdata/") || !strings.Contains(rest, "/") && strings.HasSuffix(rest, "_test.go")
	}
	return strings.HasPrefix(name, "gate/bench/tests/")
}

// plannedFileMoves are the files moves of every row of docs/sprints/s1-1c-12-renames.json, in row order.
func plannedFileMoves(t *testing.T, root string) []pathMove {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(root, "docs", "sprints", "s1-1c-12-renames.json"))
	if err != nil {
		t.Fatal(err)
	}
	var sidecar struct {
		Rows []struct {
			Files []struct {
				From string `json:"from"`
				To   string `json:"to"`
			} `json:"files"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(body, &sidecar); err != nil {
		t.Fatal(err)
	}
	var moves []pathMove
	for _, row := range sidecar.Rows {
		for _, move := range row.Files {
			moves = append(moves, pathMove{from: move.From, to: move.To})
		}
	}
	return moves
}

// TestOwnTestsHoldNoPlannedMoveNeedle: no file of the proofs' own tests and fixtures holds an occurrence of a planned
// files move's needle (every form movePathForms builds: the old path, the base name, the stem, the pattern and the
// fragment) in a bare segment as the leftover scan reads it, so a real move's proof never refuses on the proofs'
// invented sample names (the owner's fifth batch: the proof's tests never spell a planned row's real modules or
// files; RC-1 S1).
func TestOwnTestsHoldNoPlannedMoveNeedle(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	moves := plannedFileMoves(t, root)
	if len(moves) == 0 {
		t.Fatal("the sidecar names no files move")
	}
	forms := movePathForms("", &renameMap{files: moves})
	var hits []string
	for _, dir := range ownProofTestRoots {
		err := filepath.WalkDir(filepath.Join(root, dir), func(file string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			name, err := filepath.Rel(root, file)
			if err != nil || !isOwnProofTestFile(filepath.ToSlash(name)) {
				return err
			}
			body, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			hits = append(hits, plannedNeedleHits(filepath.ToSlash(name), body, forms)...)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(hits)
	if hits = slices.Compact(hits); len(hits) > 0 {
		t.Errorf("the proofs' own tests spell a planned files move's needle (%d):\n%s", len(hits),
			strings.Join(hits, "\n"))
	}
}

// plannedNeedleHits are one file's occurrences of the forms' needles in its bare segments, as "<file>: <text>
// (<kind> of <moved from>)".
func plannedNeedleHits(name string, body []byte, forms []movePathForm) []string {
	var hits []string
	for _, seg := range leftoverSegments(name, body) {
		if !seg.bare {
			continue
		}
		for _, form := range forms {
			for _, span := range needleSpans(seg.text, form.needle) {
				hits = append(hits, fmt.Sprintf("%s: %q (%s %q)", name, seg.text[span.start:span.end],
					form.needle.kind, form.needle.text))
			}
		}
	}
	return hits
}

func TestIsOwnProofTestFile(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"tools/astequal/scanglob_test.go":                          true,
		"tools/astequal/testdata/renamemap/valid/a.json":           true,
		"tools/astequal/scanglob.go":                               false,
		"tools/astequal/sub/x_test.go":                             false,
		"gate/bench/tests/testdata/renamecheck/name_patterns.json": true,
		"gate/bench/rename_glob.py":                                false,
	} {
		if got := isOwnProofTestFile(name); got != want {
			t.Errorf("isOwnProofTestFile(%q) = %v, want %v", name, got, want)
		}
	}
}
