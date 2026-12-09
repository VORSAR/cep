package parser

// Tests of the fragment register: the listed wrong examples and the validator cases it holds.

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestFragmentValidatorCasesReadEachOccurrence: two validator entries for one span take its two occurrences, each
// with the kind its own marker names, as the checker takes one register entry per occurrence.
func TestFragmentValidatorCasesReadEachOccurrence(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	doc := "First `k of S, j of S`<!--cep-invalid:keylist-->; then `k of S, j of S`<!--cep-invalid:partkeys-->.\n"
	if err := os.WriteFile(filepath.Join(root, "doc.md"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := `{"rule": "fragments", "entries": [` +
		`{"target": "doc.md: k of S, j of S", "reason": "validator: E-PART-004 internal/validate.TestGroupedKeyFindings/a"},` +
		`{"target": "doc.md: k of S, j of S", "reason": "validator: E-PART-004 internal/validate.TestGroupedKeyFindings/b"}]}`
	regFile := filepath.Join(root, "fragments.json")
	if err := os.WriteFile(regFile, []byte(reg), 0o600); err != nil {
		t.Fatal(err)
	}
	cases, err := FragmentValidatorCases(root, regFile)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, c := range cases {
		kinds = append(kinds, c.Kind)
	}
	if want := []string{"keylist", "partkeys"}; !slices.Equal(kinds, want) {
		t.Errorf("the entries' kinds = %q; want %q, one per occurrence", kinds, want)
	}
}
