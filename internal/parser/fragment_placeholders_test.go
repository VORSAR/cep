package parser

// Tests of bindPlaceholders: each listed placeholder binds to a stand-in that parses where it stands.

import (
	"strings"
	"testing"
)

// TestBindPlaceholdersGivesEachListedNameAStandIn: the closed table binds every listed name to a stand-in that parses where it stands; a name
// outside it is an error naming it.
func TestBindPlaceholdersGivesEachListedNameAStandIn(t *testing.T) {
	for _, b := range fragBindings {
		t.Run(b.src, func(t *testing.T) {
			bound, err := bindPlaceholders(b.src)
			if err != nil {
				t.Fatalf("bindPlaceholders(%q) = %v", b.src, err)
			}
			// A placeholder survives as an <angle name> or an ellipsis; the ">" of a "->" is not one.
			if (angleLeft.MatchString(bound) || strings.Contains(bound, "…")) && b.kind != kindExpr {
				t.Errorf("bindPlaceholders(%q) = %q: a placeholder survived", b.src, bound)
			}
			if err := parseFragment(b.kind, bound); err != nil {
				t.Errorf("bindPlaceholders(%q) = %q, which does not parse at %s: %v", b.src, bound, b.kind, err)
			}
		})
	}
	t.Run("an unknown name", func(t *testing.T) {
		_, err := bindPlaceholders("within <frob>")
		if err == nil || err == errFragmentNotBuilt || !strings.Contains(err.Error(), "<frob>") {
			t.Errorf("bindPlaceholders(%q) = %v; want an error naming <frob>", "within <frob>", err)
		}
	})
	t.Run("a comparison is not a placeholder", func(t *testing.T) {
		bound, err := bindPlaceholders("a < 1 and b > 2")
		if err != nil || bound != "a < 1 and b > 2" {
			t.Errorf("bindPlaceholders(%q) = %q, %v; want it unchanged", "a < 1 and b > 2", bound, err)
		}
	})
}
