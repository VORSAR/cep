package parser

// Tests of bindPlaceholders: each listed placeholder binds to a stand-in that parses where it stands.

import (
	"regexp"
	"strings"
	"testing"
)

// angleLeft finds an <angle name> placeholder that binding left behind.
var angleLeft = regexp.MustCompile(anglePattern)

// fragBindings: the angle placeholders and the bare forms the documents use; each bound text must parse at kind (not
// an exact string).
var fragBindings = []struct {
	src  string
	kind fragmentKind
}{
	{"for <duration>", kindFor},
	{"and not <Stream>[<pred>] for <duration>", kindChainElem},
	{"param p <type> = <literal>;", kindStatements},
	{"<expr>", kindExpr},
	{"S[<pred>]", kindSource},
	{"time <attr> watermark bounded <duration>", kindTimeClause},
	{"every <step> -> b = B", kindChain},
	{"from every <step>…", kindFrom},
	{"sort(<n>, <attr>, <dir>)", kindWindowKind},
	{"cron('0 0 * * *', <tz>)", kindWindowKind},
	{"cron(<cron>, <tz>)", kindWindowKind}, // SPEC's cron(<cron>, <tz>) form: <cron> binds to a cron string
	// Two notations errors.md's pinned fix texts use: a list continued with a bare … before ttl, and a clause shown
	// with its leading comma.
	{"partition by <key> of <Stream> … ttl <duration>", kindPartition},
	{", <key> of <ThatStream>", kindPartKey},
	{"rule <Name>", kindRuleHead},
	{"intent '<one sentence>'", kindIntent}, // inside quotes a placeholder stays a string
	{"ttl <duration>", kindTTL},
	{"<attr> of <Stream>", kindPartKey},
	{"within D", kindWithin},
	{"S[pred]", kindSource},
	{"S[filter]", kindSource},
	{"and not Stream[filter] for D", kindChainElem},
	{"select a, …", kindSelect},
	{"${…} > 1", kindExpr},
	{"S[…]", kindSource},
}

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
