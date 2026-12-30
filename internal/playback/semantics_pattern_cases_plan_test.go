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
	"strings"
	"testing"
)

// oneStreamEvent is an event of oneStreamRule's stream S, all under one key. The first letter of its id is its kind in
// lower case.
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
		name:     "plan",
		rows:     whichMatchTakesAnEvent(t),
		ids:      "D1 D2",
		alerting: 2, silent: 0, alerts: 2,
	}
}

// whichMatchTakesAnEvent: several matches of one key are open, and an event fits one of them, or more.
func whichMatchTakesAnEvent(t testing.TB) []patternCase {
	t.Helper()
	sameX := oneStreamRule("every", 15, kindA, kindB, "kind == 'C' and x == a.x")
	return []patternCase{
		// A1 0, A2 1, B 2, C 3 with A2's x. Both matches take B; only A2's takes C. Its alert drops A1's match, which
		// started before C.
		{id: "plan/D1", patternRun: oneStreamRun(t, sameX, []oneStreamEvent{
			{id: "a1", x: "x1"}, {id: "a2", at: ldMin, x: "x2"}, {id: "b1", at: 2 * ldMin}, {id: "c1", at: 3 * ldMin, x: "x2"},
		}, []caught{{3 * ldMin, "a2 b1 c1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 2, MatchesSkipped: 1})},
		// The same with A1's x on C: the other match.
		{id: "plan/D2", patternRun: oneStreamRun(t, sameX, []oneStreamEvent{
			{id: "a1", x: "x1"}, {id: "a2", at: ldMin, x: "x2"}, {id: "b1", at: 2 * ldMin}, {id: "c1", at: 3 * ldMin, x: "x1"},
		}, []caught{{3 * ldMin, "a1 b1 c1"}}, patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 2, MatchesSkipped: 1})},
	}
}

// TestPatternCaseEvidence: an expected alert's text, which a row's helpers put together, is the text written out here by
// hand; and the comparison tells D1's alert from that of the other match, though the time and every counter are equal.
func TestPatternCaseEvidence(t *testing.T) {
	t.Parallel()
	rows := whichMatchTakesAnEvent(t)
	want := `[{"attrs":{"id":"a2","k":"k1","kind":"A","n":0,"ts":"2026-01-01T10:01:00.000Z","x":"x2"},"step":"a","stream":"S"},` +
		`{"attrs":{"id":"b1","k":"k1","kind":"B","n":0,"ts":"2026-01-01T10:02:00.000Z","x":""},"step":"b","stream":"S"},` +
		`{"attrs":{"id":"c1","k":"k1","kind":"C","n":0,"ts":"2026-01-01T10:03:00.000Z","x":"x2"},"step":"c","stream":"S"}]`
	d1, d2 := rows[0].want, rows[1].want
	if got := d1.Alerts[0]; got.Evidence != want || got.Identity != `firstId="a2" lastId="c1"` {
		t.Errorf("the first row's alert is\n%s\n%s\nwant firstId a2, lastId c1 and\n%s", got.Identity, got.Evidence, want)
	}
	if d1.Counters != d2.Counters || d1.Alerts[0].At != d2.Alerts[0].At {
		t.Fatal("the first two rows differ in more than their match, so they cannot show that a swapped match is caught")
	}
	if d := patternDifferences(d1, d2); len(d) != 2 || !strings.Contains(d[0], "Identity") || !strings.Contains(d[1], "Evidence") {
		t.Errorf("planted: the other match wins; the differences reported: %q", d)
	}
}
