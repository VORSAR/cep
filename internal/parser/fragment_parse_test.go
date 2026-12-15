package parser

// Tests of parseFragment: each fragment kind parses at its own entry point.

import (
	"strings"
	"testing"
)

// fragKinds: for each of the 36 kinds, a fragment that parses at it and one that must not.
var fragKinds = []struct {
	kind      fragmentKind
	good, bad string
}{
	{kindProgram, "language cep/0.1;\nstream S (a string, ts timestamp);\n", "stream S (a string);"},
	{kindTrivia, "/* block */ -- to end of line", "from S"},
	{kindStatements, "stream S (a string); table T (a string) primary key (a);", "language cep/0.1;"},
	{kindRule, "rule R intent 'x' from S select a insert into T;", "rule R from S select a insert into T;"},
	{kindBody, "from S", "from"},
	{kindPattern, "from every a = A -> b = B within 5 min after match skip past last late events drop", "from every a = A -> b = B within 5 min"}, // PatternHead: from is the pattern's
	{kindChain, "every a = A -> b = B", "a = A -> b = B"},
	{kindChainElem, "and not B[x == 1] for 5 min", "-> and not B[x == 1] for 5 min"},
	{kindPosElem, "(a = A and b = B)", "and not B"},
	{kindStep, "a = A[x == 1]", "A[x == 1]"},
	{kindSource, "S[a == 'x']", "S[a = 'x']"},
	{kindWithin, "within 5 min", "within 5"},
	{kindAfterMatch, "after match skip past last", "after match skip past first"},
	{kindLate, "late events allow 1 min", "late events keep"},
	{kindRate, "output first every 5 min", "output first 5 min"},
	{kindFor, "for 5 min", "for min"},
	{kindPartition, "partition by a of S ttl 1 hour", "partition by a of S"},
	{kindPartKeys, "partition by (src, dst) of Requests, (dst, src) of Responses", "partition by a"},
	{kindPartKey, "k of S", "k S"},
	{kindExpr, "a == 'x' and b is not null", "a has 'x'"},
	{kindDuration, "1 hour 30 min", "30 sec 5 min"}, // the bad one fails in the lowering (E-DUR-002)
	{kindTimeClause, "time ts watermark bounded 1 min idle after 5 min", "time ts watermark"},
	{kindWindowKind, "cron('0 0 * * *', 'UTC')", "cron('0 0 * * *')"},
	{kindSelect, "select a, b as c", "select *"},
	{kindAnnotation, "@doc(summary = 'x')", "@doc()"},
	{kindExtra, "todo 'later'", "todo"},
	{kindGivenSec, "given S [{a: 'x'}]", "given S {a: 'x'}"},
	{kindRecord, "{a: 'x', b: null}", "{}"},
	{kindIdle, "idle after 5 min", "idle 5 min"},
	{kindTTL, "ttl 1 hour", "ttl"},
	{kindRuleHead, "rule R", "rule select"},
	{kindIntent, "intent 'one sentence'", "intent x"},
	{kindFrom, "from every a = A -> b = B", "from a = A -> b = B"},
	{kindWindow, "window cron('0 0 * * *', 'America/New_York')", "window cron('0 0 * * *')"},
	{kindPrimaryKey, "primary key (a, b)", "primary key a"},
	{kindKeyList, "(k, j) of S, (k2, j2) of T", "(k, j) S"},
}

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
