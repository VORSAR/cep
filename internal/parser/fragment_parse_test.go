package parser

// Tests of parseFragment: each fragment kind parses at its own entry point.

import (
	"strings"
	"testing"
)

// TestParseFragmentParsesEachKindAtItsEntryPoint: every kind has an entry point; trailing tokens are refused; the lowering runs where the
// lowerer takes the sub-tree; an error at the first token carries participle's own position.
func TestParseFragmentParsesEachKindAtItsEntryPoint(t *testing.T) {
	if len(fragKinds) != 36 {
		t.Fatalf("the table holds %d kinds; fragment_parse_helpers_test.go declares 36 kinds", len(fragKinds))
	}
	for _, k := range fragKinds {
		t.Run(string(k.kind)+"/parses", func(t *testing.T) {
			if err := parseFragment(k.kind, k.good); err != nil {
				t.Errorf("parseFragment(%s, %q) = %v; want nil", k.kind, k.good, err)
			}
		})
		t.Run(string(k.kind)+"/refused", func(t *testing.T) {
			if err := parseFragment(k.kind, k.bad); err == nil || err == errFragmentNotBuilt {
				t.Errorf("parseFragment(%s, %q) = %v; want the parser's refusal", k.kind, k.bad, err)
			}
		})
		t.Run(string(k.kind)+"/trailing tokens", func(t *testing.T) {
			// The ")" goes on its own line: after a "--" comment a same-line ")" is comment text.
			if err := parseFragment(k.kind, k.good+"\n)"); err == nil || err == errFragmentNotBuilt {
				t.Errorf("parseFragment(%s, %q) = %v; want trailing tokens refused", k.kind, k.good+"\n)", err)
			}
		})
	}
	t.Run("an unknown kind", func(t *testing.T) {
		if err := parseFragment("frob", "within 5 min"); err == nil || err == errFragmentNotBuilt || !strings.Contains(err.Error(), "frob") {
			t.Errorf("parseFragment(frob, …) = %v; want an error naming frob", err)
		}
	})
	t.Run("the first token's position", func(t *testing.T) {
		err := parseFragment(kindWithin, "5 min within")
		if err == nil || err == errFragmentNotBuilt || !strings.Contains(err.Error(), "1:1") || strings.Contains(err.Error(), "E-PRAG-001") {
			t.Errorf("parseFragment(within, %q) = %v; want participle's 1:1, not E-PRAG-001", "5 min within", err)
		}
	})
	t.Run("the incident at chain names the and", func(t *testing.T) {
		err := parseFragment(kindChain, "every a = A[x == 1] -> and not B[x == 1] for 5 min")
		if err == nil || err == errFragmentNotBuilt || !strings.Contains(err.Error(), `"and"`) || !strings.Contains(err.Error(), "1:24") {
			t.Errorf("parseFragment(chain, the incident) = %v; want participle's error at the and, 1:24", err)
		}
	})
}
