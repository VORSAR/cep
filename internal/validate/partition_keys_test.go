package validate

// Two partition-key rules of the validator: one stream keyed twice in a partition clause is E-PART-004, and a rule's
// own partition-key attribute is never null when the rule runs, so it is no E-NULL-003 even when declared optional.

import (
	"strings"
	"testing"
)

// checkCodes runs each case as a parallel subtest: the codes Check reports for base and the case's rules, joined by
// spaces, are exactly want, and when msg is set the first finding's message holds it.
func checkCodes(t *testing.T, cases []struct{ name, rules, want, msg string }) {
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fs := findings(t, "unit.cep", base+c.rules, Options{})
			var codes []string
			for _, f := range fs {
				codes = append(codes, f.Code)
			}
			if got := strings.Join(codes, " "); got != c.want {
				t.Fatalf("codes [%s], want [%s]: %v", got, c.want, fs)
			}
			if c.msg != "" && !strings.Contains(fs[0].Msg, c.msg) {
				t.Fatalf("message %q lacks %q", fs[0].Msg, c.msg)
			}
		})
	}
}

// streamKeyedTwiceProgram keys stream S twice in one partition clause, by k and by j, in a rule that would alert once
// per (k, j) per 5 min. Check refuses it: E-PART-004 at the second key.
const streamKeyedTwiceProgram = `language cep/0.1;

stream S (k string, j string, ts timestamp)
  time ts watermark bounded 1 min;

stream O (k string, j string, ts timestamp);

rule Pair
  intent 'Alert per (k, j) at most once per 5 min.'
  partition by k of S, j of S ttl 10 min
  from S
  select k, j
  output first every 5 min
  insert into O;
`

// TestCheckRefusesAStreamKeyedTwice: one stream keyed twice in a partition clause is E-PART-004 (the planner carries
// one key value per stream, so a second key would be silently dropped and alerts lost; a multi-part key is written
// `(k, j) of S`); two streams keyed once each are accepted. A whole program that keys a stream twice gets no app and
// that one diagnostic, so no plan ever keeps one key of the two and drops the other.
func TestCheckRefusesAStreamKeyedTwice(t *testing.T) {
	t.Parallel()
	checkCodes(t, []struct{ name, rules, want, msg string }{
		{"a stream keyed twice", "rule P intent 'x' partition by k of S, note of S ttl 10 min from S select k insert into Out;\n", "E-PART-004", "S is keyed twice"},
		{"a stream keyed twice by one attribute", "rule P intent 'x' partition by k of S, k of S ttl 10 min from S select k insert into Out;\n", "E-PART-004", ""},
		{"two streams keyed once each", "rule P intent 'x' partition by k of S, k of R ttl 1 hour from every a = S -> b = R within 5 min after match skip past last late events drop select a.k as k insert into Out;\n", "", ""},
	})
	app, diags := Check(parse(t, streamKeyedTwiceProgram), Options{})
	if app != nil || len(diags) != 1 || diags[0].Code != "E-PART-004" {
		t.Fatalf("Check = app %v, %v; want no app and one E-PART-004", app != nil, diags)
	}
}

// TestCheckNeverReportsARulesOwnKeyAsNullable: a rule's own partition-key attribute is never null when the rule runs
// (a null key never reaches it, SEMANTICS §1.1, §9), so it is no E-NULL-003 even when declared optional; E-NULL-003
// is only for what can be null.
func TestCheckNeverReportsARulesOwnKeyAsNullable(t *testing.T) {
	t.Parallel()
	const s3 = "stream S3 (k string optional, n string optional, ts timestamp) time ts watermark bounded 1 min idle after 1 min;\nstream O9 (k string, ts timestamp);\n"
	pattern := func(sel string) string {
		return "rule Q intent 'x' partition by k of S3 ttl 1 hour from every a = S3 within 5 min after match skip past last late events drop select " + sel + " insert into O9;\n"
	}
	checkCodes(t, []struct{ name, rules, want, msg string }{
		{"the rule's own optional key, selected", s3 + "rule P intent 'x' partition by k of S3 ttl 10 min from S3 select k insert into O9;\n" + plainRuleIntoOut, "", ""},
		{"a capture's optional key, selected", s3 + pattern("a.k as k") + plainRuleIntoOut, "", ""},
		{"another optional attribute is still refused", s3 + "rule P intent 'x' partition by k of S3 ttl 10 min from S3 select n as k insert into O9;\n" + plainRuleIntoOut, "E-NULL-003", "n can be null"},
		{"an optional key of a key-less rule is still refused", s3 + "rule P intent 'x' from S3 select k insert into O9;\n" + plainRuleIntoOut, "E-NULL-003", "k can be null"},
	})
}
