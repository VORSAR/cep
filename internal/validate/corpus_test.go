package validate

// The checker run over whole programs: the language corpus, the generated evaluation programs and the grouped-key
// evaluation programs.

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// TestCorpusExamplesCheckClean: no corpus example raises any code, lints included. The examples are the language's reference
// programs. (eval/generated is a dated evaluation record, pinned below; its torture
// subdirectory is grammar material for the differential, not valid programs.)
func TestCorpusExamplesCheckClean(t *testing.T) {
	t.Parallel()
	files := glob(t, "examples/*.cep", "examples/torture/*.cep")
	if len(files) != 12 { // examples 01-10 and the two torture programs
		t.Fatalf("found %d example programs, want 12", len(files))
	}
	for _, path := range files {
		t.Run(strings.TrimPrefix(path, languageDocs+"/"), func(t *testing.T) {
			t.Parallel()
			if got := findings(t, path, readFile(t, path), Options{}); len(got) != 0 {
				t.Fatalf("a corpus example raised %v", got)
			}
		})
	}
}

// TestGeneratedEvalProgramsRaiseTheirPinnedFindings pins what the twelve programs of the language evaluation record (eval/generated) raise
// now. The evaluation audited them clean against the rules of its day; two later rules make four of them invalid: SPEC
// §4.2 asks every stream a window rule reads for `idle after`, and rev 3 removed `late events allow`. The record
// is not rewritten; this test keeps the difference visible and fixed.
func TestGeneratedEvalProgramsRaiseTheirPinnedFindings(t *testing.T) {
	t.Parallel()
	want := map[string][]string{
		"t04.cep": {"E-IDLE-001 at 5:3", "E-LATE-002 at 14:15"},
		"t05.cep": {"E-IDLE-001 at 5:3"},
		"t06.cep": {"E-IDLE-001 at 5:3"},
		"t07.cep": {"E-IDLE-001 at 5:3"},
	}
	files := glob(t, "eval/generated/*.cep")
	if len(files) != 12 {
		t.Fatalf("found %d generated programs, want 12", len(files))
	}
	for _, path := range files {
		var got []string
		for _, f := range findings(t, path, readFile(t, path), Options{}) {
			got = append(got, fmt.Sprintf("%s at %d:%d", f.Code, f.Line, f.Col))
		}
		if w := want[filepath.Base(path)]; strings.Join(got, "; ") != strings.Join(w, "; ") {
			t.Errorf("%s: got %v, want %v", path, got, w)
		}
	}
}

// TestGroupedKeyEvalProgramsCheckClean: the five programs of SPEC rev 5's grouped-key evaluation
// (docs/language/eval/rev5-grouped-keys.md) were audited clean by hand against errors.md before the
// validator knew grouped keys; the validator agrees.
func TestGroupedKeyEvalProgramsCheckClean(t *testing.T) {
	t.Parallel()
	files := glob(t, "eval/generated/rev5/*.cep")
	if len(files) != 5 {
		t.Fatalf("found %d rev 5 evaluation programs, want 5", len(files))
	}
	for _, path := range files {
		if got := findings(t, path, readFile(t, path), Options{}); len(got) != 0 {
			t.Errorf("%s: %v; want none", path, got)
		}
	}
}
