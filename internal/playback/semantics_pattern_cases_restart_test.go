package playback_test

// The namespace restart/ of the registry: what a completed match leaves behind it when its rule is finished, when the
// rate limit holds its alert back, and when its alert cannot be made. The rules are oneStreamRule's with an output that
// is limited, or divides, or both; events and numbers read as in semantics_pattern_cases_plan_test.go. Two more:
//   - Suppressed is the matches that were complete and held back. Such a match is as complete as one that alerts;
//   - FailedOutputs is the matches whose alert could not be made. Such a match ends alone, and takes nothing with it.

import (
	"testing"
)

// limitedRule is rule, of the shape of oneStreamRule, with at most one alert in ten minutes.
func limitedRule(t testing.TB, rule string) string {
	t.Helper()
	return replacedOnce(t, rule, "  insert into Found;", "  output first every 10 min\n  insert into Found;")
}

// dividingRule is rule, of the shape of oneStreamRule, with 10 / a.n in its alert.
func dividingRule(t testing.TB, rule string) string {
	t.Helper()
	rule = replacedOnce(t, rule, "stream Found (", "stream Found (quotient int, ")
	return replacedOnce(t, rule, "  select ", "  select 10 / a.n as quotient, ")
}

// withQuotient is run with quotient in each of its alerts.
func withQuotient(run patternRun, quotient string) patternRun {
	for i := range run.want.Alerts {
		run.want.Alerts[i].Identity = "quotient=" + quotient + " " + run.want.Alerts[i].Identity
	}
	return run
}

func restartPatternCases(t testing.TB) patternNamespace {
	t.Helper()
	pair := oneStreamRule("every", 15, kindA, kindB)
	sameX := oneStreamRule("every", 15, kindA, "kind == 'B' and x == a.x")
	return patternNamespace{
		name: "restart",
		rows: []patternCase{
			// once, one step: A1 1, A2 2. A1's match is complete as it starts, and the key is finished with it.
			{id: "restart/F10", patternRun: oneStreamRun(t, oneStreamRule("once", 15, kindA), []oneStreamEvent{{id: "a1", at: ldMin}, {id: "a2", at: 2 * ldMin}},
				[]caught{{ldMin, "a1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 1})},
			// Limited: A1 0, B1 1, A2 8, B2 9, B3 12. The second pair is held back, and used up all the same: B3, for which
			// the limit is over, finds no match.
			{id: "restart/R1", patternRun: oneStreamRun(t, limitedRule(t, pair), []oneStreamEvent{
				{id: "a1"}, {id: "b1", at: ldMin}, {id: "a2", at: 8 * ldMin}, {id: "b2", at: 9 * ldMin}, {id: "b3", at: 12 * ldMin},
			}, []caught{{ldMin, "a1 b1"}}, patternCounters{Purged: 1, Suppressed: 1, OutboxHigh: 1, MatchesHigh: 1})},
			// Dividing: A1(n 0) 0, A2(n 2) 1, B 2 completes both. A1's alert cannot be made, so A2's goes out for the same B.
			// A1's match failed, so A2's does not skip it.
			{id: "restart/R2", patternRun: withQuotient(oneStreamRun(t, dividingRule(t, pair), []oneStreamEvent{
				{id: "a1"}, {id: "a2", at: ldMin, n: 2}, {id: "b1", at: 2 * ldMin},
			}, []caught{{2 * ldMin, "a2 b1"}}, patternCounters{Purged: 1, OutboxHigh: 1, FailedOutputs: 1, MatchesHigh: 2}), "5")},
			// once, dividing, A -> A: A1(n 0) 0, A2(n 2) 1, A3(n 0) 2. A2 completes A1's match, whose alert cannot be made. That
			// neither finishes the key nor uses A2 up: A2 starts the match that A3 completes. A1's match is over when A2's
			// starts, so one was open at most.
			{id: "restart/R4", patternRun: withQuotient(oneStreamRun(t, dividingRule(t, oneStreamRule("once", 15, kindA, kindA)), []oneStreamEvent{
				{id: "a1"}, {id: "a2", at: ldMin, n: 2}, {id: "a3", at: 2 * ldMin},
			}, []caught{{2 * ldMin, "a2 a3"}}, patternCounters{Purged: 1, OutboxHigh: 1, FailedOutputs: 1, MatchesHigh: 1}), "5")},
			// Limited and dividing: A1(n 2) 0, B1 1, A2(n 0) 8, B2 9, A3(n 2) 11, B3 12. The second alert would be held back,
			// but it cannot even be made: it is a failed one, and not a suppressed one. It does not start the ten minutes
			// again, so the third, eleven minutes after the first, goes out.
			{id: "restart/R6", patternRun: withQuotient(oneStreamRun(t, limitedRule(t, dividingRule(t, pair)), []oneStreamEvent{
				{id: "a1", n: 2}, {id: "b1", at: ldMin}, {id: "a2", at: 8 * ldMin}, {id: "b2", at: 9 * ldMin},
				{id: "a3", at: 11 * ldMin, n: 2}, {id: "b3", at: 12 * ldMin},
			}, []caught{{ldMin, "a1 b1"}, {12 * ldMin, "a3 b3"}}, patternCounters{Purged: 1, OutboxHigh: 1, FailedOutputs: 1, MatchesHigh: 1}), "5")},
			// Limited, B with A's x: A1(x1) 0, B1(x1) 1, A2(x1) 8, A3(x2) 9, B2(x1) 10, B3(x2) 12. B2 completes A2's match, which
			// is held back and takes A3's with it. Else B3 would complete that one at 12, when the limit is over.
			{id: "restart/R7", patternRun: oneStreamRun(t, limitedRule(t, sameX), []oneStreamEvent{
				{id: "a1", x: "x1"}, {id: "b1", at: ldMin, x: "x1"}, {id: "a2", at: 8 * ldMin, x: "x1"},
				{id: "a3", at: 9 * ldMin, x: "x2"}, {id: "b2", at: 10 * ldMin, x: "x1"}, {id: "b3", at: 12 * ldMin, x: "x2"},
			}, []caught{{ldMin, "a1 b1"}}, patternCounters{Purged: 1, Suppressed: 1, OutboxHigh: 1, MatchesHigh: 2, MatchesSkipped: 1})},
		},
		ids:      "F10 R1 R2 R4 R6 R7",
		alerting: 6, silent: 0, alerts: 7,
	}
}

// TestPatternCaseQuotientEvidence: the alert of a rule that divides, as the row's helpers put it together, is the text
// written out here by hand.
func TestPatternCaseQuotientEvidence(t *testing.T) {
	t.Parallel()
	want := patternAlert{
		Stream: "Found", At: ldT0 + 120_000, Stamp: ldT0 + 120_000, Identity: `quotient=5 firstId="a2" lastId="b1"`,
		Evidence: `[{"attrs":{"id":"a2","k":"k1","kind":"A","n":2,"ts":"2026-01-01T10:01:00.000Z","x":""},"step":"a","stream":"S"},` +
			`{"attrs":{"id":"b1","k":"k1","kind":"B","n":0,"ts":"2026-01-01T10:02:00.000Z","x":""},"step":"b","stream":"S"}]`,
	}
	if got := patternRowOf(t, "restart/R2").want.Alerts; len(got) != 1 || got[0] != want {
		t.Errorf("restart/R2 expects the alerts\n%+v\nwant one,\n%+v", got, want)
	}
}
