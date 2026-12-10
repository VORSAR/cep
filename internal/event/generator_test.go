package event_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// TestTheGeneratorsEscapedSpellingsHoldTheirEscapes: no list repeats a value (a lost backslash leaves a twin), every
// escapedStrings entry holds a backslash, and the escaped spellings of é中, 😀 and text_invisibles are written as
// backslash-u text.
func TestTheGeneratorsEscapedSpellingsHoldTheirEscapes(t *testing.T) {
	t.Parallel()
	lists := map[string][]string{"invisiblesKeys": invisiblesKeys, "validFor[TString]": validFor[event.TString],
		"escapedStrings": escapedStrings, "stringPieces": stringPieces}
	for name, list := range lists {
		seen := map[string]bool{}
		for _, s := range list {
			if seen[s] {
				t.Errorf("%s holds %q twice", name, s)
			}
			seen[s] = true
		}
	}
	for _, s := range escapedStrings {
		if !strings.Contains(s, `\`) {
			t.Errorf("escapedStrings holds %q, which has no escape", s)
		}
	}
	for _, s := range []string{`"\u00e9\u4e2d"`, `"\ud83d\ude00"`} {
		if !slices.Contains(validFor[event.TString], s) {
			t.Errorf("validFor[TString] lacks %s", s)
		}
	}
	for _, s := range []string{`\u00e9`, `\ud83d\ude00`} {
		if !slices.Contains(stringPieces, s) {
			t.Errorf("stringPieces lacks %s", s)
		}
	}
	for _, k := range invisiblesKeys[1:] {
		if !strings.Contains(k, `\u`) {
			t.Errorf("invisiblesKeys holds %q; want an escaped spelling of %s", k, event.InvisiblesAttr)
		}
	}
}
