package parser

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The rule-fragment test: every rule-like span and fence quoted in SPEC.md, SEMANTICS.md and errors.md parses at
// the kind its marker names, through the real grammar's production for it, or is listed in
// tools/allowlists/fragments.json as a documented-invalid example at the stage it fails at.

// The detector's token kinds (fragment_detector_helpers_test.go), read from lexer.go's rules at start-up. They
// start after fragment_research_test.go's incidentRe, which waits for the arrow-before-absence pattern.
var (
	tokArrow = rules.Symbols()["Arrow"]
	tokSpace = rules.Symbols()["Whitespace"]
	tokCmt   = rules.Symbols()["Comment"]
	tokIdent = rules.Symbols()["Ident"]
	angleAt  = regexp.MustCompile(`^` + anglePattern)
)

// fragmentDocs are the three documents whose quoted rule fragments the test judges.
var fragmentDocs = []string{"docs/language/SPEC.md", "docs/language/SEMANTICS.md", "docs/language/errors.md"}

// docCensus is one document's count: its rule-like spans (exempt mentions included) and its markers by form, a
// fence counted by its tag.
type docCensus struct {
	ruleLike int
	markers  map[string]int
}

func censusOf(md string) docCensus {
	c := docCensus{markers: map[string]int{}}
	prose, lineAt, _ := readBlocks(md, func(int, int, string, ...any) {})
	for _, s := range readSpans(prose, lineAt) {
		if detect(s.text).ruleLike {
			c.ruleLike++
		}
		if s.hasMarker {
			form, _, _ := strings.Cut(s.marker, ":")
			c.markers[form]++
		}
	}
	for l := range strings.Lines(md) {
		if _, tag, ok := openFence(strings.TrimRight(l, "\n")); ok && tag != "" {
			c.markers["fence "+tag]++
		}
	}
	return c
}

// TestEveryQuotedRuleFragmentParses: every rule-like span and fence in SPEC.md, SEMANTICS.md and errors.md is
// marked and parses at its kind, or is listed in tools/allowlists/fragments.json at the stage it fails at; each
// document's rule-like span count and markers by form are pinned, and move with each document commit.
func TestEveryQuotedRuleFragmentParses(t *testing.T) {
	t.Parallel()
	var invalid []invalidExample
	entries, err := readRegister(filepath.FromSlash(registerPath))
	if err != nil {
		t.Fatalf("the register tools/allowlists/fragments.json: %v", err)
	}
	for _, e := range entries {
		invalid = append(invalid, e.invalidExample)
	}
	pins := map[string]docCensus{
		// A document commit that adds, removes or marks a span moves its pin, as the corpus pin moves.
		"docs/language/SPEC.md": {ruleLike: 93, markers: map[string]int{
			"cep": 18, "cep-meta": 23, "cep-invalid": 4, "text": 13,
			"fence go": 1, "fence cep": 2, "fence cep-body": 1, "fence cep-patternbody": 1, "fence cep-rule": 1,
			"fence cep-trivia": 1, "fence text": 2,
		}},
		"docs/language/SEMANTICS.md": {ruleLike: 68, markers: map[string]int{
			"cep": 17, "cep-meta": 17, "cep-invalid": 3, "text": 16, "fence cep-patternbody": 1,
		}},
		"docs/language/errors.md": {ruleLike: 66, markers: map[string]int{
			"cep": 20, "cep-meta": 16, "cep-invalid": 9, "text": 1,
		}},
	}
	for _, file := range fragmentDocs {
		data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		md := string(data)
		got, want := censusOf(md), pins[file]
		if got.ruleLike != want.ruleLike {
			t.Errorf("%s: %d rule-like spans; pinned %d", file, got.ruleLike, want.ruleLike)
		}
		for _, form := range unionKeys(got.markers, want.markers) {
			if got.markers[form] != want.markers[form] {
				t.Errorf("%s: %d markers %s; pinned %d", file, got.markers[form], form, want.markers[form])
			}
		}
		if got.ruleLike == 0 {
			t.Errorf("%s: no fragments", file)
		}
		for _, f := range checkMarkdown(file, md, invalid) {
			t.Error(f)
		}
	}
}

func unionKeys(a, b map[string]int) []string {
	var out []string
	for _, m := range []map[string]int{a, b} {
		for k := range m {
			if !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
	}
	slices.Sort(out)
	return out
}
