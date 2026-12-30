package playback_test

// The namespace plan/ of the registry: sequences on small streams, one question a row. In a row's text a capital letter
// is a kind of event, a number after it its place among its kind, and a time is in minutes after 10:00: A1 0, B1 2.
//
// The numbers of a row follow from a few rules:
//   - an instant is settled once the clock is past it, and the clock is two minutes behind the newest event, so what a
//     log completes in its last two minutes comes out with its end: OutboxHigh is the alerts of one step of the log;
//   - every life of a key ends in a purge, at the end of the log at the latest: Purged is the lives of all keys;
//   - MatchesHigh is counted when a match starts, the new one included;
//   - MatchesSkipped is what an accepted match takes with it, never a match that ran out of time.

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// oneStreamEvent is an event of oneStreamRule's stream S, all under one key. The first letter of its id is its kind in
// lower case; what a row leaves out is 0 or the empty text.
type oneStreamEvent struct {
	id string
	at int64 // ms after 10:00
	x  string
	n  int
}

func (e oneStreamEvent) record() patternRecord {
	return patternRecord{id: e.id, stream: "S", attrs: fmt.Sprintf(`"id":"%s","k":"k1","kind":"%s","n":%d,"ts":"%s","x":"%s"`,
		e.id, strings.ToUpper(e.id[:1]), e.n, rfc3339Millis(ldT0+e.at), e.x)}
}

// oneStreamRule is a rule over one stream S, which allows two minutes of delay: a pattern under marker, with one step
// named a, b, c for each condition, within five minutes. Its alert names the first and the last event caught, and
// carries them all.
func oneStreamRule(marker string, ttlMinutes int, conditions ...string) string {
	names := []string{"a", "b", "c"}[:len(conditions)]
	steps := make([]string, len(conditions))
	for i, condition := range conditions {
		steps[i] = fmt.Sprintf("%s = S[%s]", names[i], condition)
	}
	return fmt.Sprintf(`language cep/0.1;

stream S (id string, k string, kind string, n int, ts timestamp, x string)
  time ts watermark bounded 2 min idle after 1 min;

stream Found (firstId string, lastId string, evidence object, ts timestamp);

rule Found
  intent 'A small sequence on one stream.'
  partition by k of S ttl %d min
  from %s %s
  within 5 min
  after match skip past last
  late events drop
  select a.id as firstId, %s.id as lastId, chain(%s) as evidence
  insert into Found;
`, ttlMinutes, marker, strings.Join(steps, "\n    -> "), names[len(names)-1], strings.Join(names, ", "))
}

// caught is an alert as a row states it: its time, in ms after 10:00, and the ids of the events its steps caught, in
// step order, a space between two.
type caught struct {
	at  int64
	ids string
}

// foundIn is the alerts of a rule that inserts into Found, written whole: the events are log's, by their ids.
func foundIn(t testing.TB, log []patternRecord, alerts []caught) []patternAlert {
	t.Helper()
	var out []patternAlert
	for _, a := range alerts {
		ids := strings.Fields(a.ids)
		entries := make([]string, len(ids))
		for i, id := range ids {
			entries[i] = recordOf(t, log, id).captured([]string{"a", "b", "c"}[i])
		}
		out = append(out, patternAlert{
			Stream: "Found", At: ldT0 + a.at, Stamp: ldT0 + a.at,
			Identity: fmt.Sprintf(`firstId="%s" lastId="%s"`, ids[0], ids[len(ids)-1]), Evidence: patternEvidence(entries...),
		})
	}
	return out
}

func recordOf(t testing.TB, log []patternRecord, id string) patternRecord {
	t.Helper()
	for _, r := range log {
		if r.id == id {
			return r
		}
	}
	t.Fatalf("no event %s in the log", id)
	return patternRecord{}
}

func logOf(records []patternRecord) string {
	lines := make([]string, len(records))
	for i, r := range records {
		lines[i] = r.line()
	}
	return ldLog(lines...)
}

// sequenceRun is program over log, whose rule inserts into Found.
func sequenceRun(t testing.TB, program string, log []patternRecord, alerts []caught, counters patternCounters) patternRun {
	t.Helper()
	return patternRun{program: program, log: logOf(log), want: patternResult{Alerts: foundIn(t, log, alerts), Counters: counters}}
}

// oneStreamRun is program over events of S.
func oneStreamRun(t testing.TB, program string, events []oneStreamEvent, alerts []caught, counters patternCounters) patternRun {
	t.Helper()
	log := make([]patternRecord, len(events))
	for i, e := range events {
		log[i] = e.record()
	}
	return sequenceRun(t, program, log, alerts, counters)
}

const (
	kindA = "kind == 'A'"
	kindB = "kind == 'B'"
	kindC = "kind == 'C'"
)

func planPatternCases(t testing.TB) patternNamespace {
	t.Helper()
	return patternNamespace{
		name: "plan",
		rows: slices.Concat(whichMatchTakesAnEvent(t), onceAndPurgeCases(t), wholeMatchBoundCases(t), conditionCases(t),
			twoStreamCases(t)),
		ids: "D1 D2 V2 W1 E1 E2 E3 E4 E5 M3 G3 F1 F2 F3 F5 F6 F7 N1 N2 N3 N4 N5 N6 N7 N8 X2 X5 Y1 Y2 " +
			"X4 Z3 Z4 Z1 Z2 Z5 Z6",
		alerting: 30, silent: 6, alerts: 35,
	}
}

// whichMatchTakesAnEvent: several matches of one key are open, and an event fits one of them, or more. The first that
// is complete wins and takes with it every match that started at or before its last event.
func whichMatchTakesAnEvent(t testing.TB) []patternCase {
	t.Helper()
	sameX := oneStreamRule("every", 15, kindA, kindB, "kind == 'C' and x == a.x")
	d1 := []oneStreamEvent{{id: "a1", x: "x1"}, {id: "a2", at: ldMin, x: "x2"}, {id: "b1", at: 2 * ldMin}, {id: "c1", at: 3 * ldMin, x: "x2"}}
	pair := oneStreamRule("every", 15, kindA, kindB)
	aThenA := oneStreamRule("every", 15, kindA, kindA)
	return []patternCase{
		// A1 0, A2 1, B 2, C 3 with A2's x. Both matches take B; only A2's takes C. Its alert drops A1's match, which
		// started before C.
		{id: "plan/D1", patternRun: oneStreamRun(t, sameX, d1,
			[]caught{{3 * ldMin, "a2 b1 c1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 2, MatchesSkipped: 1})},
		// The same with A1's x on C: the other match.
		{id: "plan/D2", patternRun: oneStreamRun(t, sameX, []oneStreamEvent{
			{id: "a1", x: "x1"}, {id: "a2", at: ldMin, x: "x2"}, {id: "b1", at: 2 * ldMin}, {id: "c1", at: 3 * ldMin, x: "x1"},
		}, []caught{{3 * ldMin, "a1 b1 c1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 2, MatchesSkipped: 1})},
		// D1, then a C with A1's x at 4: A1's match is gone, so nothing takes it.
		{id: "plan/V2", patternRun: oneStreamRun(t, sameX, append(slices.Clone(d1), oneStreamEvent{id: "c2", at: 4 * ldMin, x: "x1"}),
			[]caught{{3 * ldMin, "a2 b1 c1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 2, MatchesSkipped: 1})},
		// A1(x1) 0, A2(x2) 1, then B(x2) and B(x1) at the instant 2, in that order. The first B completes A2's match,
		// which drops A1's before the second B is looked at.
		{id: "plan/W1", patternRun: oneStreamRun(t, oneStreamRule("every", 15, kindA, "kind == 'B' and x == a.x"), []oneStreamEvent{
			{id: "a1", x: "x1"}, {id: "a2", at: ldMin, x: "x2"}, {id: "b1", at: 2 * ldMin, x: "x2"}, {id: "b2", at: 2 * ldMin, x: "x1"},
		}, []caught{{2 * ldMin, "a2 b1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 2, MatchesSkipped: 1})},
		// A1 0, A2 1, B 2: B completes both matches at once, and the older one goes out.
		{id: "plan/E1", patternRun: oneStreamRun(t, pair, []oneStreamEvent{{id: "a1"}, {id: "a2", at: ldMin}, {id: "b1", at: 2 * ldMin}},
			[]caught{{2 * ldMin, "a1 b1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 2, MatchesSkipped: 1})},
		// A second B at 3 finds no match: both ended with the first.
		{id: "plan/E2", patternRun: oneStreamRun(t, pair, []oneStreamEvent{
			{id: "a1"}, {id: "a2", at: ldMin}, {id: "b1", at: 2 * ldMin}, {id: "b2", at: 3 * ldMin},
		}, []caught{{2 * ldMin, "a1 b1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 2, MatchesSkipped: 1})},
		// A1 0, B1 1, A2 2, B2 3: two matches, one after the other. The clock stands at 1 when the log ends, so the
		// end brings both alerts.
		{id: "plan/E3", patternRun: oneStreamRun(t, pair, []oneStreamEvent{
			{id: "a1"}, {id: "b1", at: ldMin}, {id: "a2", at: 2 * ldMin}, {id: "b2", at: 3 * ldMin},
		}, []caught{{ldMin, "a1 b1"}, {3 * ldMin, "a2 b2"}}, patternCounters{Purged: 1, OutboxHigh: 2, MatchesHigh: 1})},
		// A -> A over four events: the event that completes a match does not start one, so the pairs do not overlap.
		{id: "plan/E4", patternRun: oneStreamRun(t, aThenA, []oneStreamEvent{
			{id: "a1"}, {id: "a2", at: ldMin}, {id: "a3", at: 2 * ldMin}, {id: "a4", at: 3 * ldMin},
		}, []caught{{ldMin, "a1 a2"}, {3 * ldMin, "a3 a4"}}, patternCounters{Purged: 1, OutboxHigh: 2, MatchesHigh: 1})},
		// Over three, A3's match stays alone and runs out of time: it is not a skipped one.
		{id: "plan/E5", patternRun: oneStreamRun(t, aThenA, []oneStreamEvent{{id: "a1"}, {id: "a2", at: ldMin}, {id: "a3", at: 2 * ldMin}},
			[]caught{{ldMin, "a1 a2"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 1})},
		// A -> A -> A over four events: an event is one step of a match, never two. A2 is the second step of A1's match
		// and the start of its own; A3 completes the first, which drops the second. A4's runs out of time.
		{id: "plan/M3", patternRun: oneStreamRun(t, oneStreamRule("every", 15, kindA, kindA, kindA), []oneStreamEvent{
			{id: "a1"}, {id: "a2", at: ldMin}, {id: "a3", at: 2 * ldMin}, {id: "a4", at: 3 * ldMin},
		}, []caught{{2 * ldMin, "a1 a2 a3"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 2, MatchesSkipped: 1})},
		// One step, two events at one instant: the second comes after the first in order, so the first alert does not
		// drop it. A match that goes out as it starts counts as one open match.
		{id: "plan/G3", patternRun: oneStreamRun(t, oneStreamRule("every", 15, kindA), []oneStreamEvent{{id: "a1"}, {id: "a2"}},
			[]caught{{0, "a1"}, {0, "a2"}}, patternCounters{Purged: 1, OutboxHigh: 2, MatchesHigh: 1})},
	}
}

// onceAndPurgeCases: a rule under once alerts once in a life of its key, and a purge ends a life with all it holds. A
// purge falls due when the key has been silent for longer than its ttl.
func onceAndPurgeCases(t testing.TB) []patternCase {
	t.Helper()
	once := oneStreamRule("once", 15, kindA, kindB)
	onceShortLife := oneStreamRule("once", 5, kindA, kindB)
	everyShortLife := oneStreamRule("every", 5, kindA, kindB)
	return []patternCase{
		// A1 0, B1 1, A2 2, B2 3: the second pair finds the one alert spent.
		{id: "plan/F1", patternRun: oneStreamRun(t, once, []oneStreamEvent{
			{id: "a1"}, {id: "b1", at: ldMin}, {id: "a2", at: 2 * ldMin}, {id: "b2", at: 3 * ldMin},
		}, []caught{{ldMin, "a1 b1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 1})},
		// A1 0, A2 5, A3 one ms after, B 6. A2 may start while A1's match is open, at its last instant; A1's then runs
		// out, A3 starts, and B completes A2's and A3's. The older goes out and takes the other with it.
		{id: "plan/F2", patternRun: oneStreamRun(t, once, []oneStreamEvent{
			{id: "a1"}, {id: "a2", at: 5 * ldMin}, {id: "a3", at: 5*ldMin + 1}, {id: "b1", at: 6 * ldMin},
		}, []caught{{6 * ldMin, "a2 b1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 2, MatchesSkipped: 1})},
		// A1 0, A2 4, B one ms after 5: A1's match has run out, A2's takes B.
		{id: "plan/F3", patternRun: oneStreamRun(t, once, []oneStreamEvent{{id: "a1"}, {id: "a2", at: 4 * ldMin}, {id: "b1", at: 5*ldMin + 1}},
			[]caught{{5*ldMin + 1, "a2 b1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 2})},
		// With a ttl of 5: a pair at 0 and 1, silence, a pair at 10 and 11. The key is purged at 6, so it may alert
		// again.
		{id: "plan/F5", patternRun: oneStreamRun(t, onceShortLife, []oneStreamEvent{
			{id: "a1"}, {id: "b1", at: ldMin}, {id: "a2", at: 10 * ldMin}, {id: "b2", at: 11 * ldMin},
		}, []caught{{ldMin, "a1 b1"}, {11 * ldMin, "a2 b2"}}, patternCounters{Purged: 2, OutboxHigh: 1, MatchesHigh: 1})},
		// The key returns at 6, exactly its ttl after 1: the event comes before the purge of its instant and keeps the
		// life going.
		{id: "plan/F6", patternRun: oneStreamRun(t, onceShortLife, []oneStreamEvent{
			{id: "a1"}, {id: "b1", at: ldMin}, {id: "a2", at: 6 * ldMin}, {id: "b2", at: 7 * ldMin},
		}, []caught{{ldMin, "a1 b1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 1})},
		// One ms later it is too late, and a new life begins.
		{id: "plan/F7", patternRun: oneStreamRun(t, onceShortLife, []oneStreamEvent{
			{id: "a1"}, {id: "b1", at: ldMin}, {id: "a2", at: 6*ldMin + 1}, {id: "b2", at: 7 * ldMin},
		}, []caught{{ldMin, "a1 b1"}, {7 * ldMin, "a2 b2"}}, patternCounters{Purged: 2, OutboxHigh: 1, MatchesHigh: 1})},
		// every, with a ttl as long as the match: A1 0, A2 one ms after 5, B 6. The purge at 5 ends A1's match with the
		// key, and a timer of it that stayed behind would fire into the new life.
		{id: "plan/N1", patternRun: oneStreamRun(t, everyShortLife, []oneStreamEvent{{id: "a1"}, {id: "a2", at: 5*ldMin + 1}, {id: "b1", at: 6 * ldMin}},
			[]caught{{6 * ldMin, "a2 b1"}}, patternCounters{Purged: 2, OutboxHigh: 1, MatchesHigh: 1})},
		// The same with B at 5, the last instant of A1's match and of the key's silence: B comes before both ends. A2
		// then starts a match that runs out.
		{id: "plan/N2", patternRun: oneStreamRun(t, everyShortLife, []oneStreamEvent{{id: "a1"}, {id: "b1", at: 5 * ldMin}, {id: "a2", at: 5*ldMin + 1}},
			[]caught{{5 * ldMin, "a1 b1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 1})},
	}
}

// sessionFlowRule is a public read, a private read and a public write within one session and ten minutes: the rule of
// the example 08-session-flow.
const sessionFlowRule = `language cep/0.1;

stream ToolCalls (sessionId string, tool string, visibility string, ts timestamp)
  time ts watermark bounded 1 min idle after 2 min;

stream FlowAlerts (sessionId string, ts timestamp, evidence object);

rule CrossVisibilityFlow
  intent 'Within one session: a public read, then a private read, then a public write.'
  partition by sessionId of ToolCalls ttl 1 hour
  from every a = ToolCalls[tool == 'get_issue' and visibility == 'public']
    -> b = ToolCalls[tool == 'file_read' and visibility == 'private'
                     and sessionId == a.sessionId]
    -> c = ToolCalls[tool == 'create_pull_request' and visibility == 'public'
                     and sessionId == a.sessionId]
  within 10 min
  after match skip past last
  late events drop
  select a.sessionId, chain(a, b, c) as evidence
  insert into FlowAlerts;
`

func toolCall(at int64, session, tool, visibility string) patternRecord {
	return patternRecord{stream: "ToolCalls", attrs: fmt.Sprintf(`"sessionId":"%s","tool":"%s","ts":"%s","visibility":"%s"`,
		session, tool, rfc3339Millis(ldT0+at), visibility)}
}

// sessionFlowRun: s1 reads in public at 0, writes too early at 2, reads in private at 3 and writes at 5; s2 reads in
// public at 1 and writes at 4, and never reads in private. s1 alone alerts, with its reads and its second write. Two
// keys, one open match in each.
func sessionFlowRun() patternRun {
	publicRead, privateRead := toolCall(0, "s1", "get_issue", "public"), toolCall(3*ldMin, "s1", "file_read", "private")
	write := toolCall(5*ldMin, "s1", "create_pull_request", "public")
	return patternRun{
		program: sessionFlowRule,
		log: logOf([]patternRecord{
			publicRead, toolCall(ldMin, "s2", "get_issue", "public"), toolCall(2*ldMin, "s1", "create_pull_request", "public"),
			privateRead, toolCall(4*ldMin, "s2", "create_pull_request", "public"), write,
		}),
		want: patternResult{
			Alerts: []patternAlert{{Stream: "FlowAlerts", At: ldT0 + 5*ldMin, Stamp: ldT0 + 5*ldMin, Identity: `sessionId="s1"`,
				Evidence: patternEvidence(publicRead.captured("a"), privateRead.captured("b"), write.captured("c"))}},
			Counters: patternCounters{Purged: 2, OutboxHigh: 1, MatchesHigh: 1},
		},
	}
}

// wholeMatchBoundCases: three steps. The bound of five minutes counts from the first step, its end included, and a
// step takes the first event that fits it, for good.
func wholeMatchBoundCases(t testing.TB) []patternCase {
	t.Helper()
	abc := oneStreamRule("every", 15, kindA, kindB, kindC)
	sameAsB := oneStreamRule("every", 15, kindA, kindB, "kind == 'C' and x == b.x")
	// A 0, B 3, C at at.
	lastStepAt := func(at int64, alerts []caught, counters patternCounters) patternRun {
		return oneStreamRun(t, abc, []oneStreamEvent{{id: "a1"}, {id: "b1", at: 3 * ldMin}, {id: "c1", at: at}}, alerts, counters)
	}
	// A 0, B1(x1) 1, B2(x2) 2, C 3 with x.
	thirdAsksFor := func(x string, alerts []caught, counters patternCounters) patternRun {
		return oneStreamRun(t, sameAsB, []oneStreamEvent{
			{id: "a1"}, {id: "b1", at: ldMin, x: "x1"}, {id: "b2", at: 2 * ldMin, x: "x2"}, {id: "c1", at: 3 * ldMin, x: x},
		}, alerts, counters)
	}
	noAlert, oneAlert := patternCounters{Purged: 1, MatchesHigh: 1}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 1}
	inTime := lastStepAt(5*ldMin, []caught{{5 * ldMin, "a1 b1 c1"}}, oneAlert)
	asksForTheFirst := thirdAsksFor("x1", []caught{{3 * ldMin, "a1 b1 c1"}}, oneAlert)
	return []patternCase{
		{id: "plan/N3", patternRun: sessionFlowRun()},
		// C 6 is three minutes after B and six after A.
		{
			id: "plan/N4", patternRun: lastStepAt(6*ldMin, nil, noAlert),
			control: patternControl{change: "C comes at 5, not at 6", patternRun: inTime},
		},
		// C at 5, the last instant.
		{id: "plan/N5", patternRun: inTime},
		// One ms after it.
		{
			id: "plan/N6", patternRun: lastStepAt(5*ldMin+1, nil, noAlert),
			control: patternControl{change: "C comes one millisecond earlier", patternRun: inTime},
		},
		// The match took B1, and C asks for B2's x: the match does not go back to take B2.
		{
			id: "plan/N7", patternRun: thirdAsksFor("x2", nil, noAlert),
			control: patternControl{change: "C has the x of B1, not of B2", patternRun: asksForTheFirst},
		},
		// C asks for B1's.
		{id: "plan/N8", patternRun: asksForTheFirst},
	}
}

// conditionCases: what a step's condition does to its match when it fails, and which event a bare name reads.
func conditionCases(t testing.TB) []patternCase {
	t.Helper()
	flaggedB := oneStreamRule("every", 15, kindA, "kind == 'B' and text_invisibles")
	const plain, withZeroWidthSpace = "x1", "x\u200b1"
	flagOn := func(a, b string, alerts []caught, counters patternCounters) patternRun {
		return oneStreamRun(t, flaggedB, []oneStreamEvent{{id: "a1", x: a}, {id: "b1", at: ldMin, x: b}}, alerts, counters)
	}
	onB := flagOn(plain, withZeroWidthSpace, []caught{{ldMin, "a1 b1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 1})
	return []patternCase{
		// A1(n 0) 0, A2(n 5) 1, B 2. For A1's match the condition divides by zero, so that match does not take B; A2's
		// does and goes out, which drops A1's. One event with a failed condition.
		{id: "plan/X2", patternRun: oneStreamRun(t, oneStreamRule("every", 15, kindA, "kind == 'B' and 10 / a.n > 1"), []oneStreamEvent{
			{id: "a1"}, {id: "a2", at: ldMin, n: 5}, {id: "b1", at: 2 * ldMin},
		}, []caught{{2 * ldMin, "a2 b1"}}, patternCounters{Purged: 1, Errored: 1, OutboxHigh: 1, MatchesHigh: 2, MatchesSkipped: 1})},
		// A 0, B1(n 0) 1, B2(n 2) 2: the condition fails on B1 and the match lives on to take B2.
		{id: "plan/X5", patternRun: oneStreamRun(t, oneStreamRule("every", 15, kindA, "kind == 'B' and 10 / b.n > 1"), []oneStreamEvent{
			{id: "a1"}, {id: "b1", at: ldMin}, {id: "b2", at: 2 * ldMin, n: 2},
		}, []caught{{2 * ldMin, "a1 b2"}}, patternCounters{Purged: 1, Errored: 1, OutboxHigh: 1, MatchesHigh: 1})},
		// The bare text_invisibles in B's condition is B's own flag, whatever A holds; the evidence keeps the text as it
		// came.
		{id: "plan/Y1", patternRun: onB},
		// The invisible character stands in A.
		{
			id: "plan/Y2", patternRun: flagOn(withZeroWidthSpace, plain, nil, patternCounters{Purged: 1, MatchesHigh: 1}),
			control: patternControl{change: "the invisible character stands in B, not in A", patternRun: onB},
		},
	}
}

// twoStreamRule is A -> B within five minutes, A and B on two streams that allow two minutes of delay each. streams
// declares the two, Asks for A and Answers for B, in the order that settles a tie; key is the partition clause's list.
func twoStreamRule(streams [2]string, key string) string {
	return fmt.Sprintf(`language cep/0.1;

stream %s
  time ts watermark bounded 2 min idle after 1 min;

stream %s
  time ts watermark bounded 2 min idle after 1 min;

stream Found (firstId string, lastId string, evidence object, ts timestamp);

rule Found
  intent 'A small sequence over two streams.'
  partition by %s ttl 15 min
  from every a = Asks
    -> b = Answers
  within 5 min
  after match skip past last
  late events drop
  select a.id as firstId, b.id as lastId, chain(a, b) as evidence
  insert into Found;
`, streams[0], streams[1], key)
}

// twoStreamEvent is an event at at, in ms after 10:00, whose key attributes are written out in the form of
// patternRecord. Their names must sort before id, and the attributes that sort after id are only ts.
func twoStreamEvent(stream, id string, at int64, key string) patternRecord {
	return patternRecord{id: id, stream: stream, attrs: fmt.Sprintf(`%s,"id":"%s","ts":"%s"`, key, id, rfc3339Millis(ldT0+at))}
}

// twoStreamCases: a rule over two inputs. Its clock is the slower of the two, and a replay moves a silent stream along
// with the newest event of any; an event behind that clock is late for the rule.
func twoStreamCases(t testing.TB) []patternCase {
	t.Helper()
	const asks, answers = "Asks (agent string, id string, ts timestamp)", "Answers (agent string, id string, ts timestamp)"
	const byAgent = "agent of Asks, agent of Answers"
	asksFirst := twoStreamRule([2]string{asks, answers}, byAgent)
	answersFirst := twoStreamRule([2]string{answers, asks}, byAgent)
	const agentX, agentY = `"agent":"x"`, `"agent":"y"`
	// A(x) 0, A(y) at at, B(x) 3, in this order of arrival. Two keys.
	otherKeyAt := func(at int64, alerts []caught, counters patternCounters) patternRun {
		return sequenceRun(t, asksFirst, []patternRecord{
			twoStreamEvent("Asks", "a1", 0, agentX), twoStreamEvent("Asks", "a2", at, agentY), twoStreamEvent("Answers", "b1", 3*ldMin, agentX),
		}, alerts, counters)
	}
	stillInTime := otherKeyAt(5*ldMin, []caught{{3 * ldMin, "a1 b1"}}, patternCounters{Purged: 2, OutboxHigh: 1, MatchesHigh: 1})
	oneAlert := patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 1}
	a, b := twoStreamEvent("Asks", "a1", 0, agentX), twoStreamEvent("Answers", "b1", 0, agentX)
	return slices.Concat(twoPartKeyCases(t), []patternCase{
		// A(y) at 5 takes the clock to 3. B at 3 is not behind it, so it still counts.
		{id: "plan/Z1", patternRun: stillInTime},
		// One ms later, B is behind the rule's clock, though not behind its own stream's.
		{
			id: "plan/Z2", patternRun: otherKeyAt(5*ldMin+1, nil, patternCounters{ConstructLate: 1, Purged: 2, MatchesHigh: 1}),
			control: patternControl{change: "A(y) comes at 5, one millisecond earlier", patternRun: stillInTime},
		},
		// A and B at one instant: the stream declared first comes first, not the event that arrives first, which is B.
		{id: "plan/Z5", patternRun: sequenceRun(t, asksFirst, []patternRecord{b, a}, []caught{{0, "a1 b1"}}, oneAlert)},
		// B's stream is declared first: B is over before A starts, though A arrives first.
		{
			id: "plan/Z6", patternRun: sequenceRun(t, answersFirst, []patternRecord{a, b}, nil, patternCounters{Purged: 1, MatchesHigh: 1}),
			control: patternControl{change: "A's stream is declared first", patternRun: sequenceRun(t, asksFirst, []patternRecord{a, b}, []caught{{0, "a1 b1"}}, oneAlert)},
		},
	})
}

// twoPartKeyCases: a key of two parts, matched part by part across the streams. Every combination is a key of its own.
func twoPartKeyCases(t testing.TB) []patternCase {
	t.Helper()
	const byPair = "(agent, host) of Asks, (agent, host) of Answers"
	pair := func(agent, host string) string { return fmt.Sprintf(`"agent":"%s","host":%s`, agent, host) }
	between := func(caller, callee string) string { return fmt.Sprintf(`"callee":"%s","caller":"%s"`, callee, caller) }
	attempt := func(n int) string { return fmt.Sprintf(`"agent":"a1","attempt":%d`, n) }
	return []patternCase{
		// A(a1, h1) 0, B with no host 1, B(a1, h1) 2. The null part is a key error, and the open match does not see
		// that event.
		{id: "plan/X4", patternRun: sequenceRun(t, twoStreamRule([2]string{
			"Asks (agent string, host string, id string, ts timestamp)", "Answers (agent string, host string optional, id string, ts timestamp)",
		}, byPair), []patternRecord{
			twoStreamEvent("Asks", "a1", 0, pair("a1", `"h1"`)), twoStreamEvent("Answers", "b1", ldMin, pair("a1", "null")),
			twoStreamEvent("Answers", "b2", 2*ldMin, pair("a1", `"h1"`)),
		}, []caught{{2 * ldMin, "a1 b2"}}, patternCounters{Purged: 1, KeyErrors: 1, OutboxHigh: 1, MatchesHigh: 1})},
		// The parts stand in one order on the asks and in the other on the answers. p asks q 0, under the key (p, q).
		// Three answers: r to p 1 has the key (p, r), q to r 2 has (r, q), and q to p 3 has (p, q). Only the last is the
		// ask's. Three keys.
		{id: "plan/Z3", patternRun: sequenceRun(t, twoStreamRule([2]string{
			"Asks (callee string, caller string, id string, ts timestamp)", "Answers (callee string, caller string, id string, ts timestamp)",
		}, "(caller, callee) of Asks, (callee, caller) of Answers"), []patternRecord{
			twoStreamEvent("Asks", "a1", 0, between("p", "q")), twoStreamEvent("Answers", "b1", ldMin, between("r", "p")),
			twoStreamEvent("Answers", "b2", 2*ldMin, between("q", "r")), twoStreamEvent("Answers", "b3", 3*ldMin, between("q", "p")),
		}, []caught{{3 * ldMin, "a1 b3"}}, patternCounters{Purged: 3, OutboxHigh: 1, MatchesHigh: 1})},
		// A string and an int: A(a1, 1) 0, B(a1, 2) 1, B(a1, 1) 2. Two keys.
		{id: "plan/Z4", patternRun: sequenceRun(t, twoStreamRule([2]string{
			"Asks (agent string, attempt int, id string, ts timestamp)", "Answers (agent string, attempt int, id string, ts timestamp)",
		}, "(agent, attempt) of Asks, (agent, attempt) of Answers"), []patternRecord{
			twoStreamEvent("Asks", "a1", 0, attempt(1)), twoStreamEvent("Answers", "b1", ldMin, attempt(2)), twoStreamEvent("Answers", "b2", 2*ldMin, attempt(1)),
		}, []caught{{2 * ldMin, "a1 b2"}}, patternCounters{Purged: 2, OutboxHigh: 1, MatchesHigh: 1})},
	}
}

// TestPatternCaseEvidence: an expected alert's text, which a row's helpers put together, is the text written out here by
// hand, an invisible character left in its place.
func TestPatternCaseEvidence(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		id   string
		want patternAlert
	}{
		{"plan/D1", patternAlert{
			Stream: "Found", At: ldT0 + 180_000, Stamp: ldT0 + 180_000, Identity: `firstId="a2" lastId="c1"`,
			Evidence: `[{"attrs":{"id":"a2","k":"k1","kind":"A","n":0,"ts":"2026-01-01T10:01:00.000Z","x":"x2"},"step":"a","stream":"S"},` +
				`{"attrs":{"id":"b1","k":"k1","kind":"B","n":0,"ts":"2026-01-01T10:02:00.000Z","x":""},"step":"b","stream":"S"},` +
				`{"attrs":{"id":"c1","k":"k1","kind":"C","n":0,"ts":"2026-01-01T10:03:00.000Z","x":"x2"},"step":"c","stream":"S"}]`,
		}},
		{"plan/Y1", patternAlert{
			Stream: "Found", At: ldT0 + 60_000, Stamp: ldT0 + 60_000, Identity: `firstId="a1" lastId="b1"`,
			Evidence: `[{"attrs":{"id":"a1","k":"k1","kind":"A","n":0,"ts":"2026-01-01T10:00:00.000Z","x":"x1"},"step":"a","stream":"S"},` +
				`{"attrs":{"id":"b1","k":"k1","kind":"B","n":0,"ts":"2026-01-01T10:01:00.000Z","x":"x` + "\xe2\x80\x8b" + `1"},"step":"b","stream":"S"}]`,
		}},
		{"plan/Z4", patternAlert{
			Stream: "Found", At: ldT0 + 120_000, Stamp: ldT0 + 120_000, Identity: `firstId="a1" lastId="b2"`,
			Evidence: `[{"attrs":{"agent":"a1","attempt":1,"id":"a1","ts":"2026-01-01T10:00:00.000Z"},"step":"a","stream":"Asks"},` +
				`{"attrs":{"agent":"a1","attempt":1,"id":"b2","ts":"2026-01-01T10:02:00.000Z"},"step":"b","stream":"Answers"}]`,
		}},
		{"plan/N3", patternAlert{
			Stream: "FlowAlerts", At: ldT0 + 300_000, Stamp: ldT0 + 300_000, Identity: `sessionId="s1"`,
			Evidence: `[{"attrs":{"sessionId":"s1","tool":"get_issue","ts":"2026-01-01T10:00:00.000Z","visibility":"public"},"step":"a","stream":"ToolCalls"},` +
				`{"attrs":{"sessionId":"s1","tool":"file_read","ts":"2026-01-01T10:03:00.000Z","visibility":"private"},"step":"b","stream":"ToolCalls"},` +
				`{"attrs":{"sessionId":"s1","tool":"create_pull_request","ts":"2026-01-01T10:05:00.000Z","visibility":"public"},"step":"c","stream":"ToolCalls"}]`,
		}},
	} {
		if got := patternRowOf(t, c.id).want.Alerts; len(got) != 1 || got[0] != c.want {
			t.Errorf("%s expects the alerts\n%+v\nwant one,\n%+v", c.id, got, c.want)
		}
	}
}
