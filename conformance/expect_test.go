package conformance_test

// The expect sandbox through the public API, written from SPEC §6.8 and errors.md. Each planted program is a corpus
// file with one block changed; a refused Deploy is asserted on its code, its position (the failing block's `expect`
// keyword, or the mistake's token), the rule's name and, where there is one, the attribute's name — never the
// message's wording.

import (
	"errors"
	"strings"
	"testing"

	"github.com/vorsar/cep"
)

// TestExpectBlockAcceptsARequiredObjectAttribute: a source stream may declare a required `object` attribute, and a
// rule reading it can carry a block: the block gives the object as a string holding its JSON text.
func TestExpectBlockAcceptsARequiredObjectAttribute(t *testing.T) {
	t.Parallel()
	const src = "language cep/0.1;\n\n" +
		"stream S (k string, doc object, ts timestamp)\n  time ts watermark bounded 1 min;\n\n" +
		"stream O (k string, ts timestamp);\n\n" +
		"rule R\n  intent 'Pass every key.'\n  from S\n" +
		"  expect given S [ {k: 'a', doc: '{\"tool\": \"rm\"}', ts: timestamp '2026-01-01T10:00:00Z'} ]\n" +
		"         then O [ {k: 'a'} ]\n" +
		"  select k\n  insert into O;\n"
	if _, err := exDeploy(t, src); err != nil {
		t.Errorf("Deploy: %v; want it deployed (a rule reading a stream with a required object attribute can carry a block)", err)
	}
}

// TestExpectCorpusFilesDeployWithEveryBlockPassing (guard): the three corpus files that build today deploy with every
// block run — 07's six, 09's four and 10's five.
func TestExpectCorpusFilesDeployWithEveryBlockPassing(t *testing.T) {
	t.Parallel()
	for _, f := range []string{ex07, ex09, ex10} {
		t.Run(f, func(t *testing.T) {
			t.Parallel()
			exDeploys(t, fcExample(t, f))
		})
	}
}

// TestExpectAWrongBlockFailsDeployAtThatBlock: each planted wrong expect — a one-line change to one corpus block —
// fails Deploy with E-EXP-001 at that block, naming the rule and, for a wrong value or timestamp, the attribute.
func TestExpectAWrongBlockFailsDeployAtThatBlock(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		file  string
		plant func(t *testing.T, src string) string
		want  exWant
	}{
		// 09 block 1: math:round(0.9) is 1.0; the block now expects 2.0.
		{"wrong value", ex09, func(t *testing.T, s string) string {
			return exPlant(t, s, "scaled: 1.0, ts: timestamp '2026-01-01T00:00:01Z'} ]", "scaled: 2.0, ts: timestamp '2026-01-01T00:00:01Z'} ]")
		}, exWant{1, "HighRisk", "scaled", 1}},
		// 10 block 1: the grant's scope is now 'read', so the alert the then-list expects never comes.
		{"missing output", ex10, func(t *testing.T, s string) string {
			return exPlant(t, s, "expect given Grants [ {tenantId: 't1', userId: 'alice', scope: 'admin', ts: timestamp '2026-01-01T10:00:00Z'} ]",
				"expect given Grants [ {tenantId: 't1', userId: 'alice', scope: 'read', ts: timestamp '2026-01-01T10:00:00Z'} ]")
		}, exWant{1, "AdminScopeGrant", "", 1}},
		// 07 block 5: the then-list drops t2's alert, which still fires: one output more than listed.
		{"extra output", ex07, func(t *testing.T, s string) string {
			return exPlantRe(t, s, `,\s*\{tenantId: 't2', appId: 'rogue', ts: timestamp '2026-01-01T10:02:00Z'\} \]`, " ]")
		}, exWant{5, "UnknownAppConsent", "", exThen}},
		// 07 block 5: t2's alert (10:02) listed before t1's (10:00).
		{"wrong order", ex07, func(t *testing.T, s string) string {
			return exPlantRe(t, s,
				`\{tenantId: 't1', appId: 'rogue', ts: timestamp '2026-01-01T10:00:00Z'\},(\s*)\{tenantId: 't2', appId: 'rogue', ts: timestamp '2026-01-01T10:02:00Z'\} \]`,
				"{tenantId: 't2', appId: 'rogue', ts: timestamp '2026-01-01T10:02:00Z'},${1}{tenantId: 't1', appId: 'rogue', ts: timestamp '2026-01-01T10:00:00Z'} ]")
		}, exWant{5, "UnknownAppConsent", "", 1}},
		// 09 block 3: a risk of 0.76 crosses the 0.75 threshold under `then RiskAlerts [ ]`.
		{"an output under an empty then", ex09, func(t *testing.T, s string) string {
			return exPlant(t, s, "risk: 0.75", "risk: 0.76")
		}, exWant{3, "HighRisk", "", exThen}},
		// 10 block 1: the alert is at 10:00:00; the block now expects 10:00:01.
		{"wrong timestamp", ex10, func(t *testing.T, s string) string {
			return exPlant(t, s, "then GrantAlerts [ {tenantId: 't1', userId: 'alice', scope: 'admin', ts: timestamp '2026-01-01T10:00:00Z'} ]",
				"then GrantAlerts [ {tenantId: 't1', userId: 'alice', scope: 'admin', ts: timestamp '2026-01-01T10:00:01Z'} ]")
		}, exWant{1, "AdminScopeGrant", "ts", 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			src := c.plant(t, fcExample(t, c.file))
			exRefusedDeploy(t, src, []exWant{c.want})
		})
	}
}

// TestExpectEveryFailingBlockInSourceOrder: two failing blocks of 10 (planted in the order 4, then 2) give two
// E-EXP-001 diagnostics, block 2's first; the three passing blocks give none.
func TestExpectEveryFailingBlockInSourceOrder(t *testing.T) {
	t.Parallel()
	src := fcExample(t, ex10)
	// block 4: a non-null userId fires under `then GrantAlerts [ ]`
	src = exPlant(t, src, "{tenantId: 't1', userId: null, scope: 'admin', ts: timestamp '2026-01-01T10:00:00Z'} ]",
		"{tenantId: 't1', userId: 'bob', scope: 'admin', ts: timestamp '2026-01-01T10:00:00Z'} ]")
	// block 2: an admin scope fires under `then GrantAlerts [ ]`
	src = exPlant(t, src, "scope: 'read'", "scope: 'admin'")
	exRefusedDeploy(t, src, []exWant{{2, "AdminScopeGrant", "", exThen}, {4, "AdminScopeGrant", "", exThen}})
}

// TestExpectFreshSandboxPerBlock (rule 1): each block starts with no rule state and empty tables.
//   - the rate limit: block 1 alerts for key a at 10:00; block 2's alert for a at 10:01 passes only if block 1's
//     anchor is gone (10:01 <= 10:00 + 5 min would suppress it);
//   - the table: block 1 seeds b into T; block 2's b passes T's `not in` only if T is empty again.
//
// Each pair: the block as it must read deploys; the block reading as if state leaked is refused at block 2.
func TestExpectFreshSandboxPerBlock(t *testing.T) {
	t.Parallel()
	const anchor = "  expect given S [ {k: 'a', ts: timestamp '2026-01-01T10:00:00Z'} ]\n" +
		"         then O [ {k: 'a', ts: timestamp '2026-01-01T10:00:00Z'} ]\n"
	const seeded = "  expect given table T [ {k: 'b'} ]\n" +
		"         given S [ {k: 'b', ts: timestamp '2026-01-01T10:00:00Z'} ]\n" +
		"         then O [ ]\n"
	cases := []struct {
		name         string
		first        string
		fresh, stale string // block 2 as a fresh sandbox reads it, and as a leaking one would
	}{
		{"rate-limit anchor", anchor,
			"  expect given S [ {k: 'a', ts: timestamp '2026-01-01T10:01:00Z'} ]\n         then O [ {k: 'a', ts: timestamp '2026-01-01T10:01:00Z'} ]\n",
			"  expect given S [ {k: 'a', ts: timestamp '2026-01-01T10:01:00Z'} ]\n         then O [ ]\n"},
		{"table rows", seeded,
			"  expect given S [ {k: 'b', ts: timestamp '2026-01-01T10:00:00Z'} ]\n         then O [ {k: 'b', ts: timestamp '2026-01-01T10:00:00Z'} ]\n",
			"  expect given S [ {k: 'b', ts: timestamp '2026-01-01T10:00:00Z'} ]\n         then O [ ]\n"},
	}
	for _, c := range cases {
		t.Run(c.name+"/fresh deploys", func(t *testing.T) {
			t.Parallel()
			exDeploys(t, exSandbox(c.first, c.fresh))
		})
		t.Run(c.name+"/stale refused", func(t *testing.T) {
			t.Parallel()
			src := exSandbox(c.first, c.stale)
			exRefusedDeploy(t, src, []exWant{{2, "R", "", exThen}})
		})
	}
}

// TestExpectGivenTableSeedsBeforeAnyEvent (SPEC §6.8): a `given table` written after the block's
// `given S` still seeds T before S's event, so c is in T and nothing fires. Read the other way (the row loaded after
// the event) c would alert; that block is refused.
func TestExpectGivenTableSeedsBeforeAnyEvent(t *testing.T) {
	t.Parallel()
	const given = "  expect given S [ {k: 'c', ts: timestamp '2026-01-01T10:00:00Z'} ]\n" +
		"         given table T [ {k: 'c'} ]\n"
	t.Run("seeded first deploys", func(t *testing.T) {
		t.Parallel()
		exDeploys(t, exSandbox(given+"         then O [ ]\n"))
	})
	t.Run("seeded after refused", func(t *testing.T) {
		t.Parallel()
		src := exSandbox(given + "         then O [ {k: 'c', ts: timestamp '2026-01-01T10:00:00Z'} ]\n")
		exRefusedDeploy(t, src, []exWant{{1, "R", "", 1}})
	})
}

// TestExpectListOrderIsArrivalOrder (SPEC §6.8): within one list the written order is the arrival order,
// even where its times go backwards. 07 block 6: app-b (10:00:30) arrives first and alerts; app-a (10:00:00) is
// then rate-limited for tenant t1. Read sorted by time, app-a would alert and app-b be suppressed: that then-list
// is refused at block 6.
func TestExpectListOrderIsArrivalOrder(t *testing.T) {
	t.Parallel()
	src := exPlant(t, fcExample(t, ex07),
		"then ConsentAlerts [ {tenantId: 't1', appId: 'app-b', ts: timestamp '2026-01-01T10:00:30Z'} ]",
		"then ConsentAlerts [ {tenantId: 't1', appId: 'app-a', ts: timestamp '2026-01-01T10:00:00Z'} ]")
	exRefusedDeploy(t, src, []exWant{{6, "UnknownAppConsent", "", 1}})
}

// TestExpectThenChecksOnlyNamedAttributes (rule 2; guard): 07 block 1's then-record naming tenantId alone passes;
// naming a wrong tenantId is refused at block 1, naming the attribute.
func TestExpectThenChecksOnlyNamedAttributes(t *testing.T) {
	t.Parallel()
	const old = "then ConsentAlerts [ {tenantId: 't1', appId: 'rogue', ts: timestamp '2026-01-01T10:00:00Z'} ]"
	t.Run("named only deploys", func(t *testing.T) {
		t.Parallel()
		exDeploys(t, exPlant(t, fcExample(t, ex07), old, "then ConsentAlerts [ {tenantId: 't1'} ]"))
	})
	t.Run("named wrong refused", func(t *testing.T) {
		t.Parallel()
		src := exPlant(t, fcExample(t, ex07), old, "then ConsentAlerts [ {tenantId: 't2'} ]")
		exRefusedDeploy(t, src, []exWant{{1, "UnknownAppConsent", "tenantId", 1}})
	})
}

// TestExpectOmittedGivenAttributeIsNull (SPEC §6.8): 07 block 3 with `appId: null` left out reads appId as
// null, so coalesce gives 'missing' and the block passes; with `then ConsentAlerts [ ]` that alert is refused.
func TestExpectOmittedGivenAttributeIsNull(t *testing.T) {
	t.Parallel()
	omitted := func(t *testing.T) string { return exPlant(t, fcExample(t, ex07), "appId: null, ", "") }
	t.Run("omitted deploys", func(t *testing.T) {
		t.Parallel()
		exDeploys(t, omitted(t))
	})
	t.Run("omitted alerts under an empty then", func(t *testing.T) {
		t.Parallel()
		src := exPlant(t, omitted(t), "then ConsentAlerts [ {tenantId: 't1', appId: 'missing', ts: timestamp '2026-01-01T10:00:00Z'} ]", "then ConsentAlerts [ ]")
		exRefusedDeploy(t, src, []exWant{{3, "UnknownAppConsent", "", exThen}})
	})
}

// TestExpectBlocksRunWithTheDeploymentsParams (SPEC §6.8): the blocks run the plan built with the
// deployment's overrides.
//
// Refused: `lookback` at 2 hours. 09's rule is rate-limited without a partition, so block 2's four events share one
// anchor: a1 00:00:01 alerts (anchor); a2 00:30:00 suppressed; a1 01:30:01 suppressed (<= anchor + 2 h); a2
// 01:30:01.001 suppressed (<= 02:00:01) — one alert where the block expects two.
//
// Deploys (worked by hand, block by block, against 09's four blocks):
//   - threshold 0.79: block 1 (0.9 > 0.79) alerts; block 2's risks 0.9 and 0.8 still cross, the rate limit is
//     unchanged, so a1 00:00:01 and a2 01:30:01.001 alert as written; block 3's 0.75 and 0.5 stay at or under it,
//     nothing fires; block 4's staging event fails the label, the prod one at 00:10:00 alerts. Every result is the
//     default's. (Any threshold in [0.75, 0.8) would do; lookback, by contrast, has no other value: block 2 needs
//     01:30:01 suppressed and 01:30:01.001 alerting, so lookback is exactly 1 h 30 min at ms resolution.)
//   - lookback `90 min`: the default's value written another way.
//   - strict false: the rule never reads ${strict}.
func TestExpectBlocksRunWithTheDeploymentsParams(t *testing.T) {
	t.Parallel()
	t.Run("lookback 2 hour refused", func(t *testing.T) {
		t.Parallel()
		exRefusedDeploy(t, fcExample(t, ex09), []exWant{{2, "HighRisk", "", 2}}, cep.WithParam("lookback", "2 hour"))
	})
	for _, p := range [][2]string{{"threshold", "0.79"}, {"lookback", "90 min"}, {"strict", "false"}} {
		t.Run(p[0]+" "+p[1]+" deploys", func(t *testing.T) {
			t.Parallel()
			exDeploys(t, fcExample(t, ex09), cep.WithParam(p[0], p[1]))
		})
	}
}

// TestExpectMistakeIsReportedAloneBeforeAnyBlockRuns (SPEC §6.8): 07 with a misspelt field in
// block 1's given record (appID) and a block 2 that would fail: Deploy reports E-EXP-002 at the field's key and
// nothing else — no block ran, so no E-EXP-001.
func TestExpectMistakeIsReportedAloneBeforeAnyBlockRuns(t *testing.T) {
	t.Parallel()
	src := exPlant(t, fcExample(t, ex07),
		"given ConsentGrants [ {tenantId: 't1', appId: 'rogue', grantedBy: 'admin', ts: timestamp '2026-01-01T10:00:00Z'} ]",
		"given ConsentGrants [ {tenantId: 't1', appID: 'rogue', grantedBy: 'admin', ts: timestamp '2026-01-01T10:00:00Z'} ]")
	src = exPlant(t, src, "then ConsentAlerts [ ]", "then ConsentAlerts [ {tenantId: 't1'} ]") // block 2 would fail
	line, col := exPosOf(t, src, "appID", 1)
	h, err := exDeploy(t, src)
	var de *cep.DeployError
	if !errors.As(err, &de) {
		t.Fatalf("Deploy: handle %v, error %v; want a *cep.DeployError carrying E-EXP-002", h != nil, err)
	}
	if len(de.Diagnostics) != 1 || de.Diagnostics[0].Code != "E-EXP-002" || de.Diagnostics[0].Line != line || de.Diagnostics[0].Col != col {
		t.Fatalf("%v\nwant exactly one diagnostic, E-EXP-002 at %d:%d (the key appID), and no E-EXP-001", de, line, col)
	}
}

// TestExpectThenTypoIsAMistake (SPEC §6.8): a misspelt attribute in a
// then-record (09 block 1's `scaled` as `scaeld`) would read as unasserted; it is E-EXP-002 at the key.
func TestExpectThenTypoIsAMistake(t *testing.T) {
	t.Parallel()
	src := exPlant(t, fcExample(t, ex09), "scaled: 1.0, ts: timestamp '2026-01-01T00:00:01Z'} ]", "scaeld: 1.0, ts: timestamp '2026-01-01T00:00:01Z'} ]")
	line, col := exPosOf(t, src, "scaeld", 1)
	h, err := exDeploy(t, src)
	var de *cep.DeployError
	if !errors.As(err, &de) {
		t.Fatalf("Deploy: handle %v, error %v; want a *cep.DeployError carrying E-EXP-002", h != nil, err)
	}
	if len(de.Diagnostics) != 1 || de.Diagnostics[0].Code != "E-EXP-002" || de.Diagnostics[0].Line != line || de.Diagnostics[0].Col != col {
		t.Fatalf("%v\nwant exactly one diagnostic, E-EXP-002 at %d:%d (the key scaeld)", de, line, col)
	}
}

// TestExpectThenComparesAnObjectFieldByValue (SPEC §6.8): an object field in a block takes a string holding its JSON text; the
// then-record compares the object.
func TestExpectThenComparesAnObjectFieldByValue(t *testing.T) {
	t.Parallel()
	prog := func(then string) string {
		return "language cep/0.1;\n\n" +
			"stream S (k string, doc object, ts timestamp)\n  time ts watermark bounded 1 min;\n\n" +
			"stream O (k string, doc object, ts timestamp);\n\n" +
			"rule R\n  intent 'Pass every key with its document.'\n  from S\n" +
			"  expect given S [ {k: 'a', doc: '{ \"tool\": \"rm\", \"args\": [1, 2] }', ts: timestamp '2026-01-01T10:00:00Z'} ]\n" +
			"         then O [ {k: 'a', doc: '" + then + "'} ]\n" +
			"  select k, doc\n  insert into O;\n"
	}
	if _, err := exDeploy(t, prog(`{"tool":"rm","args":[1,2]}`)); err != nil {
		t.Errorf("the same object, written compact in the then-record: %v; want it deployed", err)
	}
	_, err := exDeploy(t, prog(`{"tool":"ls"}`))
	var de *cep.DeployError
	if !errors.As(err, &de) || len(de.Diagnostics) != 1 || de.Diagnostics[0].Code != "E-EXP-001" || !strings.Contains(de.Diagnostics[0].Message, "doc is ") {
		t.Errorf("another object in the then-record: %v; want one E-EXP-001 naming doc", err)
	}
}
