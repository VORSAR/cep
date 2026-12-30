package playback_test

// The namespace examples/ of the registry: the shipped example 01-agent-kill-switch, a sensitive read and then a send
// outside the policy in one session within five minutes, on its own text. In a row's text R is a read of the vault, U
// one of the wiki, X a lookup of the wiki and E a send of the vault, and a time is in minutes after 10:00: R 0, E 3.
// The vault is the one sensitive resource, and inside the one approved destination.
//
// The numbers of a row follow from the rules that semantics_pattern_cases_plan_test.go gives, and from three more:
//   - a key is an agent. It is born with its first record, whether or not a step takes that record;
//   - the rule alerts once in ten minutes for an agent, the end of the ten included. Suppressed is the matches that were
//     complete and held back, not the sends that found no match;
//   - a record that is late on its stream reaches no key, and is counted by the stream alone.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// agentAction is one record of the gateway. The first letter of its id is its kind: r, u, x or e. What a row leaves out
// is agent a1, session s1, and for a send the destination outside without an exception.
type agentAction struct {
	id             string
	at             int64 // ms after 10:00
	agent, session string
	destination    string // of a send, as the log writes it: a text in quotes, or null
	excepted       bool   // the gateway found an exception for exactly this send
}

func (a agentAction) agentAndSession() (agent, session string) {
	return cmp.Or(a.agent, "a1"), cmp.Or(a.session, "s1")
}

func (a agentAction) record() patternRecord {
	var action, resource string
	destination := "null"
	switch a.id[:1] {
	case "r":
		action, resource = "read", "vault"
	case "u":
		action, resource = "read", "wiki"
	case "x":
		action, resource = "lookup", "wiki"
	case "e":
		action, resource, destination = "send", "vault", cmp.Or(a.destination, `"outside"`)
	}
	agent, session := a.agentAndSession()
	return patternRecord{id: a.id, stream: "AgentActions", attrs: fmt.Sprintf(`"action":"%s","agentId":"%s","destination":%s,`+
		`"eventId":"%s","hasSendGrant":%t,"resource":"%s","sessionId":"%s","ts":"%s"`,
		action, agent, destination, a.id, a.excepted, resource, session, rfc3339Millis(ldT0+a.at))}
}

// killSwitchPolicy is the rows of the example's two tables, which stand before the first record of every log.
const killSwitchPolicy = `{"table":"SensitiveResources","op":"put","row":{"resource":"vault"}}
{"table":"ApprovedDestinations","op":"put","row":{"destination":"inside"}}
`

// killSwitchRun is program, the example or a variant of it, over actions. An alert's ids are its read's and its send's.
func killSwitchRun(t testing.TB, program string, actions []agentAction, alerts []caught, counters patternCounters) patternRun {
	t.Helper()
	log := make([]patternRecord, len(actions))
	for i, a := range actions {
		log[i] = a.record()
	}
	run := patternRun{program: program, log: killSwitchPolicy + patternLog(log), want: patternResult{Counters: counters}}
	for _, a := range alerts {
		readID, sendID, _ := strings.Cut(a.ids, " ")
		agent, session := actions[slices.IndexFunc(actions, func(b agentAction) bool { return b.id == readID })].agentAndSession()
		run.want.Alerts = append(run.want.Alerts, patternAlert{
			Stream: "AgentKillSwitch", At: ldT0 + a.at, Stamp: ldT0 + a.at,
			Identity: fmt.Sprintf(`agentId="%s" sessionId="%s" reason="sensitive-read-then-unapproved-egress"`, agent, session),
			Evidence: patternEvidence(patternRecordOf(t, log, readID).captured("read"), patternRecordOf(t, log, sendID).captured("egress")),
		})
	}
	return run
}

// replacedOnce is text with replacement in the one place where part stands.
func replacedOnce(t testing.TB, text, part, replacement string) string {
	t.Helper()
	if n := strings.Count(text, part); n != 1 {
		t.Fatalf("%q stands %d times in the text, want once:\n%s", part, n, text)
	}
	return strings.Replace(text, part, replacement, 1)
}

func examplePatternCases(t testing.TB) patternNamespace {
	t.Helper()
	program := exampleSource(t, "01-agent-kill-switch.cep")
	return patternNamespace{
		name: "examples",
		rows: slices.Concat(killSwitchPolicyCases(t, program), killSwitchSessionCases(t, program), killSwitchTimeCases(t, program)),
		ids: "K01 K02 K03 K04 K05 K06 K07 K08 K19 K09 K12 K20 K21 K25 K26 " +
			"K10 K11 K13 K14 K15 K16 K22 K23 K24",
		alerting: 16, silent: 8, alerts: 18,
	}
}

// killSwitchPolicyCases: which read is sensitive, and which send is outside the policy.
func killSwitchPolicyCases(t testing.TB, program string) []patternCase {
	t.Helper()
	noAlert, oneAlert := patternCounters{Purged: 1, MatchesHigh: 1}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 1}
	read, send, wiki := agentAction{id: "r1"}, agentAction{id: "e1", at: 3 * ldMin}, agentAction{id: "u1", at: ldMin}
	fires := func(actions ...agentAction) patternRun {
		return killSwitchRun(t, program, actions, []caught{{3 * ldMin, "r1 e1"}}, oneAlert)
	}
	readThenSend := fires(read, send)
	return []patternCase{
		// R 0, E 3.
		{id: "examples/K01", patternRun: readThenSend},
		// R 0, U 1: nothing is sent, and the read's match runs out of time.
		{
			id: "examples/K02", patternRun: killSwitchRun(t, program, []agentAction{read, wiki}, nil, noAlert),
			control: patternControl{change: "a send at 3 is added", patternRun: fires(read, wiki, send)},
		},
		// R 0, U 1, X 2, E 3: what is neither a sensitive read nor a send changes nothing.
		{id: "examples/K03", patternRun: fires(read, wiki, agentAction{id: "x1", at: 2 * ldMin}, send)},
		// R 0, E 3 with an exception for it.
		{
			id: "examples/K04", patternRun: killSwitchRun(t, program, []agentAction{read, {id: "e1", at: 3 * ldMin, excepted: true}}, nil, noAlert),
			control: patternControl{change: "the send has no exception", patternRun: readThenSend},
		},
		// R 0, E1 1 with an exception, E2 3 without: the exception is E1's alone, and the match waits on for E2.
		{id: "examples/K05", patternRun: killSwitchRun(t, program, []agentAction{read, {id: "e1", at: ldMin, excepted: true}, {id: "e2", at: 3 * ldMin}},
			[]caught{{3 * ldMin, "r1 e2"}}, oneAlert)},
		// R 0, E 3, and an exception given at 4. The gateway wrote E as it ran, so the log is the one without an
		// exception, and so is the alert.
		{id: "examples/K06", patternRun: readThenSend},
		// R 0, E 3 to an approved destination.
		{
			id: "examples/K07", patternRun: killSwitchRun(t, program, []agentAction{read, {id: "e1", at: 3 * ldMin, destination: `"inside"`}}, nil, noAlert),
			control: patternControl{change: "the send goes outside", patternRun: readThenSend},
		},
		// R 0, E 3 without a destination, which is outside the policy.
		{id: "examples/K08", patternRun: fires(read, agentAction{id: "e1", at: 3 * ldMin, destination: "null"})},
		// U 0, E 3: a read of the wiki starts no match, so none was ever open.
		{
			id: "examples/K19", patternRun: killSwitchRun(t, program, []agentAction{{id: "u1"}, send}, nil, patternCounters{Purged: 1}),
			control: patternControl{change: "the read is of the vault, not of the wiki, and so is its id", patternRun: readThenSend},
		},
	}
}

// killSwitchSessionCases: several agents, sessions, reads or sends. A session is part of the condition and no key: the
// matches of one agent's sessions are open side by side, and an accepted one takes the others with it.
func killSwitchSessionCases(t testing.TB, program string) []patternCase {
	t.Helper()
	read := agentAction{id: "r1"}
	oneAlert := patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 1}
	oneSkipped := patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 2, MatchesSkipped: 1}
	otherAgentSends := agentAction{id: "e2", at: 4 * ldMin, agent: "a2"}
	return []patternCase{
		// R 0, E1 3 in session s2, E2 4 by agent a2 in s1: neither is a send of the read's agent and session. Two keys.
		{
			id: "examples/K09", patternRun: killSwitchRun(t, program, []agentAction{read, {id: "e1", at: 3 * ldMin, session: "s2"}, otherAgentSends},
				nil, patternCounters{Purged: 2, MatchesHigh: 1}),
			control: patternControl{change: "the first send is in the read's session", patternRun: killSwitchRun(t, program,
				[]agentAction{read, {id: "e1", at: 3 * ldMin}, otherAgentSends},
				[]caught{{3 * ldMin, "r1 e1"}}, patternCounters{Purged: 2, OutboxHigh: 1, MatchesHigh: 1})},
		},
		// R1 0 in s1, R2 1 in s2, E1 2 in s1, E2 3 in s2. E1 completes R1's match, whose alert drops R2's. So E2 completes
		// nothing, and the rate limit has nothing to hold back.
		{id: "examples/K12", patternRun: killSwitchRun(t, program, []agentAction{
			read, {id: "r2", at: ldMin, session: "s2"}, {id: "e1", at: 2 * ldMin}, {id: "e2", at: 3 * ldMin, session: "s2"},
		}, []caught{{2 * ldMin, "r1 e1"}}, oneSkipped)},
		// R1 0, R2 1, E 3: E completes both, and the older goes out. The other is dropped before it is an alert, so it is
		// skipped and not suppressed.
		{id: "examples/K20", patternRun: killSwitchRun(t, program, []agentAction{read, {id: "r2", at: ldMin}, {id: "e1", at: 3 * ldMin}},
			[]caught{{3 * ldMin, "r1 e1"}}, oneSkipped)},
		// R 0, E1 3, E2 4: the read is used up by E1, so E2 completes nothing that could be held back.
		{id: "examples/K21", patternRun: killSwitchRun(t, program, []agentAction{read, {id: "e1", at: 3 * ldMin}, {id: "e2", at: 4 * ldMin}},
			[]caught{{3 * ldMin, "r1 e1"}}, oneAlert)},
		// R1 0 by a1, R2 1 by a2, E1 2 by a2, E2 3 by a1: each agent has a rate limit of its own. The clock stands at 1 when
		// the log ends, so the end brings both alerts.
		{id: "examples/K25", patternRun: killSwitchRun(t, program, []agentAction{
			read, {id: "r2", at: ldMin, agent: "a2"}, {id: "e1", at: 2 * ldMin, agent: "a2"}, {id: "e2", at: 3 * ldMin},
		}, []caught{{2 * ldMin, "r2 e1"}, {3 * ldMin, "r1 e2"}}, patternCounters{Purged: 2, OutboxHigh: 2, MatchesHigh: 1})},
		// K12's reads, but s2 sends first: the alert is that of s2, and it drops the older match of s1.
		{id: "examples/K26", patternRun: killSwitchRun(t, program, []agentAction{
			read, {id: "r2", at: ldMin, session: "s2"}, {id: "e1", at: 2 * ldMin, session: "s2"}, {id: "e2", at: 3 * ldMin},
		}, []caught{{2 * ldMin, "r2 e1"}}, oneSkipped)},
	}
}

// killSwitchTimeCases: the five minutes of a match, the ten of the rate limit, and records out of order.
func killSwitchTimeCases(t testing.TB, program string) []patternCase {
	t.Helper()
	noAlert, oneAlert := patternCounters{Purged: 1, MatchesHigh: 1}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 1}
	read := agentAction{id: "r1"}
	inTime := killSwitchRun(t, program, []agentAction{read, {id: "e1", at: 5 * ldMin}}, []caught{{5 * ldMin, "r1 e1"}}, oneAlert)
	atOnce := killSwitchRun(t, program, []agentAction{read, {id: "e1"}}, []caught{{0, "r1 e1"}}, oneAlert)
	// The example for a feed that comes closer to order: E 3 arrives, then R at at.
	closeToOrder := replacedOnce(t, program, "bounded 2 min idle after 1 min;", "bounded 30 sec idle after 30 sec;")
	readAfterSend := func(at int64, alerts []caught, counters patternCounters) patternRun {
		return killSwitchRun(t, closeToOrder, []agentAction{{id: "e1", at: 3 * ldMin}, {id: "r1", at: at}}, alerts, counters)
	}
	admitted := readAfterSend(2*ldMin+30_000, []caught{{3 * ldMin, "r1 e1"}}, oneAlert)
	tooLate := readAfterSend(2*ldMin+29_999, nil, patternCounters{Purged: 1})
	tooLate.want.StreamLate = 1
	return []patternCase{
		// R 0, E 5, the last instant.
		{id: "examples/K10", patternRun: inTime},
		// One ms after it.
		{
			id: "examples/K11", patternRun: killSwitchRun(t, program, []agentAction{read, {id: "e1", at: 5*ldMin + 1}}, nil, noAlert),
			control: patternControl{change: "the send comes one millisecond earlier", patternRun: inTime},
		},
		// R1 0, E1 1, R2 10:30, E2 11, R3 at the same instant after it, E3 13. The second match is complete ten minutes
		// after the first alert, which is still within the ten: it is held back, and does not start them again, so the
		// third goes out. The limit looks at no start: R2 is more than ten minutes after R1, and R3 is not after E1.
		{id: "examples/K13", patternRun: killSwitchRun(t, program, []agentAction{
			read, {id: "e1", at: ldMin}, {id: "r2", at: 10*ldMin + 30_000}, {id: "e2", at: 11 * ldMin}, {id: "r3", at: 11 * ldMin}, {id: "e3", at: 13 * ldMin},
		}, []caught{{ldMin, "r1 e1"}, {13 * ldMin, "r3 e3"}}, patternCounters{Purged: 1, Suppressed: 1, OutboxHigh: 1, MatchesHigh: 1})},
		// E 3 arrives, then R 2, within the stream's two minutes: the read comes first all the same.
		{id: "examples/K14", patternRun: killSwitchRun(t, program, []agentAction{{id: "e1", at: 3 * ldMin}, {id: "r1", at: 2 * ldMin}},
			[]caught{{3 * ldMin, "r1 e1"}}, oneAlert)},
		// R and E at one instant: the one that arrives first comes first.
		{id: "examples/K15", patternRun: atOnce},
		// E arrives first, so it is over before R starts a match.
		{
			id: "examples/K16", patternRun: killSwitchRun(t, program, []agentAction{{id: "e1"}, read}, nil, noAlert),
			control: patternControl{change: "the read arrives first", patternRun: atOnce},
		},
		// R1 0, R2 4, E 6: R1's match has run out, R2's takes E.
		{id: "examples/K22", patternRun: killSwitchRun(t, program, []agentAction{read, {id: "r2", at: 4 * ldMin}, {id: "e1", at: 6 * ldMin}},
			[]caught{{6 * ldMin, "r2 e1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 2})},
		// With thirty seconds of delay, a read exactly that far behind the send still counts.
		{id: "examples/K23", patternRun: admitted},
		// One ms further behind, its stream drops it.
		{
			id: "examples/K24", patternRun: tooLate,
			control: patternControl{change: "the read is dated one millisecond later", patternRun: admitted},
		},
	}
}

// TestPatternCaseKillSwitchEvidence: the alerts that the rows' helpers put together are the texts written out here by
// hand, and the first of them is the evidence that the example itself expects.
func TestPatternCaseKillSwitchEvidence(t *testing.T) {
	t.Parallel()
	const reason = ` reason="sensitive-read-then-unapproved-egress"`
	const baseline = `[{"attrs":{"action":"read","agentId":"a1","destination":null,"eventId":"r1","hasSendGrant":false,"resource":"vault","sessionId":"s1","ts":"2026-01-01T10:00:00.000Z"},"step":"read","stream":"AgentActions"},` +
		`{"attrs":{"action":"send","agentId":"a1","destination":"outside","eventId":"e1","hasSendGrant":false,"resource":"vault","sessionId":"s1","ts":"2026-01-01T10:03:00.000Z"},"step":"egress","stream":"AgentActions"}]`
	for _, c := range []struct {
		id   string
		want patternAlert
	}{
		{"examples/K01", patternAlert{
			Stream: "AgentKillSwitch", At: ldT0 + 180_000, Stamp: ldT0 + 180_000, Identity: `agentId="a1" sessionId="s1"` + reason, Evidence: baseline,
		}},
		{"examples/K08", patternAlert{
			Stream: "AgentKillSwitch", At: ldT0 + 180_000, Stamp: ldT0 + 180_000, Identity: `agentId="a1" sessionId="s1"` + reason,
			Evidence: `[{"attrs":{"action":"read","agentId":"a1","destination":null,"eventId":"r1","hasSendGrant":false,"resource":"vault","sessionId":"s1","ts":"2026-01-01T10:00:00.000Z"},"step":"read","stream":"AgentActions"},` +
				`{"attrs":{"action":"send","agentId":"a1","destination":null,"eventId":"e1","hasSendGrant":false,"resource":"vault","sessionId":"s1","ts":"2026-01-01T10:03:00.000Z"},"step":"egress","stream":"AgentActions"}]`,
		}},
		{"examples/K23", patternAlert{
			Stream: "AgentKillSwitch", At: ldT0 + 180_000, Stamp: ldT0 + 180_000, Identity: `agentId="a1" sessionId="s1"` + reason,
			Evidence: `[{"attrs":{"action":"read","agentId":"a1","destination":null,"eventId":"r1","hasSendGrant":false,"resource":"vault","sessionId":"s1","ts":"2026-01-01T10:02:30.000Z"},"step":"read","stream":"AgentActions"},` +
				`{"attrs":{"action":"send","agentId":"a1","destination":"outside","eventId":"e1","hasSendGrant":false,"resource":"vault","sessionId":"s1","ts":"2026-01-01T10:03:00.000Z"},"step":"egress","stream":"AgentActions"}]`,
		}},
		{"examples/K26", patternAlert{
			Stream: "AgentKillSwitch", At: ldT0 + 120_000, Stamp: ldT0 + 120_000, Identity: `agentId="a1" sessionId="s2"` + reason,
			Evidence: `[{"attrs":{"action":"read","agentId":"a1","destination":null,"eventId":"r2","hasSendGrant":false,"resource":"vault","sessionId":"s2","ts":"2026-01-01T10:01:00.000Z"},"step":"read","stream":"AgentActions"},` +
				`{"attrs":{"action":"send","agentId":"a1","destination":"outside","eventId":"e1","hasSendGrant":false,"resource":"vault","sessionId":"s2","ts":"2026-01-01T10:02:00.000Z"},"step":"egress","stream":"AgentActions"}]`,
		}},
	} {
		if got := patternRowOf(t, c.id).want.Alerts; len(got) != 1 || got[0] != c.want {
			t.Errorf("%s expects the alerts\n%+v\nwant one,\n%+v", c.id, got, c.want)
		}
	}
	if !strings.Contains(exampleSource(t, "01-agent-kill-switch.cep"), "evidence: '"+baseline+"'") {
		t.Errorf("the example expects no alert with the evidence\n%s", baseline)
	}
}
