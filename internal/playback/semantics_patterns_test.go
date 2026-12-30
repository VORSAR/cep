package playback_test

// What a pattern's alerts show beyond their content: after which record an alert is out, in what order the keys alert,
// which copy of a table a match reads, that a record without a required field never reaches a rule, and that evidence is
// whole however deep or long the events are. Every expected value is worked out by hand from the language's rules.

import (
	"encoding/json/jsontext"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/runtime"
)

// alertAfter is an alert and the line of the log after which it is out; -1 is the log's end.
type alertAfter struct {
	line  int
	alert patternAlert
}

// alertsByLine replays log record by record: each alert with the record that brought it out. The alerts are read once
// the whole log is through, so a later record that reached back into one would show.
func alertsByLine(t *testing.T, program, log string) []alertAfter {
	t.Helper()
	p := buildProgram(t, "progress.cep", program)
	outs, _ := replayWithLines(t, p, log)
	var alerts []alertAfter
	for _, o := range outs {
		alerts = append(alerts, alertAfter{o.Line, patternAlertOf(t, p.Streams[o.Ev.StreamID].Schema, o.Ev)})
	}
	return alerts
}

// recordedLine is r as a recording holds it, arrived at the time it is dated.
func recordedLine(r patternRecord, at int64) string {
	return `{"stream":"` + r.stream + `","arrival":"` + rfc3339Millis(ldT0+at) + `","attrs":{` + r.attrs + `}}`
}

// recordedTick is a recording's idle tick, at ms after 10:00.
func recordedTick(at int64) string { return `{"tick":"` + rfc3339Millis(ldT0+at) + `"}` }

// TestPatternProgress: the kill switch's alert is out once its clock is past the send, and not one millisecond earlier.
// It does not come when the send arrives, and it does not wait for the log's end. The read is at 10:00, the send at 10:03.
//
// On a stream that falls quiet the clock follows the ticks. It counts as quiet when nothing came for `idle after`, and
// from then on a tick takes its clock to the tick's time less the delay: with two minutes of delay the tick of 10:05
// takes it exactly to the send, which can still be overtaken by a record of the same time. One millisecond later it
// cannot. In a log without ticks the records of any agent move the clock in the same way.
func TestPatternProgress(t *testing.T) {
	t.Parallel()
	program := exampleSource(t, "01-agent-kill-switch.cep")
	read, send := agentAction{id: "r1"}, agentAction{id: "e1", at: 3 * ldMin}
	otherAgent := func(at int64) string { return agentAction{id: "x1", at: at, agent: "a2"}.record().line() }
	recorded := func(ticks ...int64) string {
		lines := []string{recordedLine(read.record(), read.at), recordedLine(send.record(), send.at)}
		for _, at := range ticks {
			lines = append(lines, recordedTick(at))
		}
		return recordingHeaderLine(ldT0) + "\n" + killSwitchPolicy + ldLog(lines...)
	}
	alert := killSwitchRun(t, program, []agentAction{read, send}, []caught{{3 * ldMin, "r1 e1"}}, patternCounters{}).want.Alerts[0]
	for _, c := range []struct {
		name, program, log string
		line               int // the record that brings the alert out: the last one
	}{
		// 1 the header, 2 and 3 the tables, 4 the read, 5 the send, 6 to 8 the ticks. At 10:04 the stream is quiet,
		// and its clock is at 10:02.
		{"a quiet stream", program, recorded(4*ldMin, 5*ldMin, 5*ldMin+1), 8},
		{"a quiet stream with thirty seconds of delay", replacedOnce(t, program, "bounded 2 min idle after 1 min;", "bounded 30 sec idle after 30 sec;"),
			recorded(3*ldMin+29_999, 3*ldMin+30_000, 3*ldMin+30_001), 8},
		// 1 and 2 the tables, 3 the read, 4 the send, 5 and 6 another agent.
		{"another agent's records", program, killSwitchPolicy + ldLog(read.record().line(), send.record().line(),
			otherAgent(5*ldMin), otherAgent(5*ldMin+1)), 6},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got, want := alertsByLine(t, c.program, c.log), []alertAfter{{c.line, alert}}; !slices.Equal(got, want) {
				t.Errorf("the alerts\n%+v\nwant\n%+v\nthe log:\n%s", got, want, c.log)
			}
		})
	}
}

// TestPatternKeyOrder: when matches of several keys end at one instant, their alerts come in the order of the events
// that end them. The order in which the keys began, and that of their names, do not matter.
func TestPatternKeyOrder(t *testing.T) {
	t.Parallel()
	// An event's id is its kind and its key: a5 is an A of key k5.
	at := func(minute int64, ids ...string) []patternRecord {
		var records []patternRecord
		for _, id := range ids {
			records = append(records, patternRecord{id: id, stream: "S", attrs: fmt.Sprintf(`"id":"%s","k":"k%s","kind":"%s","n":0,"ts":"%s","x":""`,
				id, id[1:], strings.ToUpper(id[:1]), rfc3339Millis(ldT0+minute*ldMin))})
		}
		return records
	}
	pair := oneStreamRule("every", 15, kindA, kindB)
	for _, c := range []struct {
		name string
		run  patternRun
	}{
		// k1 begins before k2, and k2's match ends first.
		{"two keys", sequenceRun(t, pair, slices.Concat(at(0, "a1", "a2"), at(1, "b2", "b1")),
			[]caught{{ldMin, "a2 b2"}, {ldMin, "a1 b1"}}, patternCounters{Purged: 2, OutboxHigh: 2, MatchesHigh: 1})},
		// The B of k1 matches nothing, but k1 is a key from then on.
		{"a pattern of one step", sequenceRun(t, oneStreamRule("every", 15, kindA), slices.Concat(at(0, "b1"), at(1, "a2", "a1")),
			[]caught{{ldMin, "a2"}, {ldMin, "a1"}}, patternCounters{Purged: 2, OutboxHigh: 2, MatchesHigh: 1})},
		// So many keys that their right order does not come about by chance.
		{"eight keys", sequenceRun(t, pair, slices.Concat(at(0, "a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8"),
			at(1, "b5", "b2", "b7", "b1", "b8", "b3", "b6", "b4")), []caught{
			{ldMin, "a5 b5"}, {ldMin, "a2 b2"}, {ldMin, "a7 b7"}, {ldMin, "a1 b1"},
			{ldMin, "a8 b8"}, {ldMin, "a3 b3"}, {ldMin, "a6 b6"}, {ldMin, "a4 b4"},
		}, patternCounters{Purged: 8, OutboxHigh: 8, MatchesHigh: 1})},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			checkPatternRun(t, &c.run)
		})
	}
}

// markedRule is A -> B under one key, on a stream with two minutes of delay, beside a table of names. conditionOnTable
// ends both steps' conditions, and marked is the one attribute that the select may take from the table.
func markedRule(conditionOnTable, marked string) string {
	return fmt.Sprintf(`language cep/0.1;

stream S (id string, k string, kind string, name string, ts timestamp)
  time ts watermark bounded 2 min idle after 1 min;

table Names (name string) primary key (name);

stream Found (firstId string, lastId string, marked bool, ts timestamp);

rule Found
  intent 'A pair of events beside a table that changes while they wait.'
  partition by k of S ttl 15 min
  from every a = S[kind == 'A'%[1]s]
    -> b = S[kind == 'B'%[1]s]
  within 5 min
  after match skip past last
  late events drop
  select a.id as firstId, b.id as lastId, %[2]s as marked
  insert into Found;
`, conditionOnTable, marked)
}

// TestPatternSnapshotAtCompletion: a condition reads the table as it was when its own event arrived, and the select as
// it was when the event that completed the match arrived. It does not matter how the table stood when the match began,
// how it stands when the clock lets the events go, or how it changes after the alert is out.
//
// A at 10:00 and B at 10:01 wait for the clock until C of another key arrives at 10:03:00.001. Every change of the
// table stands in the log at the place where it happens. The name n is A's, m is B's, and the select asks for f.
func TestPatternSnapshotAtCompletion(t *testing.T) {
	t.Parallel()
	const (
		selectReads = "a.kind == 'A' and 'f' in Names"
		bothRead    = " and name in Names"
	)
	line := func(id, key, name string, at int64) string {
		return patternRecord{stream: "S", attrs: fmt.Sprintf(`"id":"%s","k":"%s","kind":"%s","name":"%s","ts":"%s"`,
			id, key, strings.ToUpper(id[:1]), name, rfc3339Millis(ldT0+at))}.line()
	}
	put := func(name string) string { return `{"table":"Names","op":"put","row":{"name":"` + name + `"}}` }
	drop := func(name string) string { return `{"table":"Names","op":"delete","row":{"name":"` + name + `"}}` }
	a, b, c := line("a1", "k1", "n", 0), line("b1", "k1", "m", ldMin), line("c1", "k2", "", 3*ldMin+1)
	for _, tc := range []struct {
		name, program string
		log           []string
		line          int // the record after which the alert is out: C's; 0: no alert
		marked        bool
	}{
		{"the select: f is there but not when B arrives", markedRule("", selectReads),
			[]string{put("f"), a, drop("f"), b, put("f"), c, drop("f"), put("n")}, 6, false},
		{"the select: f is there only when B arrives", markedRule("", selectReads),
			[]string{a, put("f"), b, drop("f"), c, put("f"), drop("f")}, 5, true},
		{"the conditions: each name is there only when its event arrives", markedRule(bothRead, "true"),
			[]string{put("n"), a, drop("n"), put("m"), b, drop("m"), c}, 7, true},
		{"the first condition: n comes just after A", markedRule(bothRead, "true"),
			[]string{a, put("n"), put("m"), b, c}, 0, false},
		{"the last condition: m comes just after B", markedRule(bothRead, "true"),
			[]string{put("n"), a, b, put("m"), c}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var want []alertAfter
			if tc.line > 0 {
				want = []alertAfter{{tc.line, patternAlert{Stream: "Found", At: ldT0 + ldMin, Stamp: ldT0 + ldMin,
					Identity: fmt.Sprintf(`firstId="a1" lastId="b1" marked=%t`, tc.marked)}}}
			}
			log := ldLog(tc.log...)
			if got := alertsByLine(t, tc.program, log); !slices.Equal(got, want) {
				t.Errorf("the alerts\n%+v\nwant\n%+v\nthe log:\n%s", got, want, log)
			}
		})
	}
}

// TestPatternMissingGrantIsRejected: hasSendGrant says whether a send had an exception. A send without it, or with a
// null, is refused before it reaches the rule: the agent's read stays without an alert, and only the stream's Rejected
// tells. With an explicit false the same send alerts. Another agent's read and send, whole in every run, alert each
// time, so a silent rule is not taken for a refused record.
func TestPatternMissingGrantIsRejected(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "01-agent-kill-switch.cep", exampleSource(t, "01-agent-kill-switch.cep"))
	const grant = `"hasSendGrant":false,`
	payload := func(a agentAction) string { return "{" + a.record().attrs + "}" }
	send := payload(agentAction{id: "e1", at: 3 * ldMin})
	for _, c := range []struct {
		name, send string
		rejected   int64
		agents     []string // whose alerts come out
	}{
		{"missing", replacedOnce(t, send, grant, ""), 1, []string{"a2"}},
		{"null", replacedOnce(t, send, grant, `"hasSendGrant":null,`), 1, []string{"a2"}},
		{"false", send, 0, []string{"a1", "a2"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			live := startLive(t, p, 1, newSteppingClock(pastEveryDate, 1).now, nil)
			if _, err := feedRecords(live.ctx, live.r, readAllRecords(t, playbackAppOf(p), killSwitchPolicy)); err != nil {
				t.Fatal(err)
			}
			actions := streamIndex(t, p, "AgentActions")
			live.payload(actions, payload(agentAction{id: "r1"}))
			live.payload(actions, payload(agentAction{id: "r2", agent: "a2"}))
			live.payload(actions, c.send)
			live.payload(actions, payload(agentAction{id: "e2", at: 3 * ldMin, agent: "a2"}))
			got := live.finish()
			var agents []string
			for _, alert := range got.outs[streamIndex(t, p, "AgentKillSwitch")] {
				agents = append(agents, attrOf(alert, "agentId"))
			}
			if !slices.Equal(agents, c.agents) {
				t.Errorf("alerts of the agents %q, want %q", agents, c.agents)
			}
			if stats := streamStatsOf(t, got.stats, actions); stats != (runtime.StreamStats{Rejected: c.rejected}) {
				t.Errorf("the stream's counters are %+v, want only Rejected, at %d", stats, c.rejected)
			}
		})
	}
}

// evidenceRule is A -> B on a stream whose events carry an object, and its alert is their evidence.
const evidenceRule = `language cep/0.1;

stream S (id string, k string, kind string, payload object, ts timestamp)
  time ts watermark bounded 2 min idle after 1 min;

stream Found (evidence object, ts timestamp);

rule Found
  intent 'Two events, whole.'
  partition by k of S ttl 15 min
  from every a = S[kind == 'A']
    -> b = S[kind == 'B']
  within 5 min
  after match skip past last
  late events drop
  select chain(a, b) as evidence
  insert into Found;
`

// carrying is an event of evidenceRule's stream at a minute after 10:00, with payload as its object.
func carrying(id string, minute int64, payload string) patternRecord {
	return patternRecord{id: id, stream: "S", attrs: fmt.Sprintf(`"id":"%s","k":"k1","kind":"%s","payload":%s,"ts":"%s"`,
		id, strings.ToUpper(id[:1]), payload, rfc3339Millis(ldT0+minute*ldMin))}
}

// nested is an object that nests levels objects, itself counted.
func nested(levels int) string {
	return strings.Repeat(`{"in":`, levels-1) + "{}" + strings.Repeat("}", levels-1)
}

// foundLine is the alert of evidenceRule on a and b as a log's line writes an event of a derived stream: with its time
// among its attributes and beside them.
func foundLine(a, b patternRecord) string {
	ts := `"ts":"` + rfc3339Millis(ldT0+ldMin) + `"`
	return `{"attrs":{"evidence":` + patternEvidence(a.captured("a"), b.captured("b")) + `,` + ts + `},"stream":"Found",` + ts + `}`
}

// wantOnlyLine compares the one line of a run with want. Both can be megabytes long, so it shows where they part.
func wantOnlyLine(t *testing.T, how string, got []string, want string) {
	t.Helper()
	if len(got) != 1 {
		t.Errorf("%s: %d alerts, want one", how, len(got))
		return
	}
	if got[0] == want {
		return
	}
	n := 0
	for n < min(len(got[0]), len(want)) && got[0][n] == want[n] {
		n++
	}
	around := func(s string) string { return s[max(0, n-40):min(len(s), n+40)] }
	t.Errorf("%s: the alert has %d bytes, want %d; from byte %d on\n got %q\nwant %q", how, len(got[0]), len(want), n, around(got[0]), around(want))
}

// foundLive sends a's and b's attributes as payloads to a live run of p, and gives its alerts and how many of the
// payloads were refused.
func foundLive(t *testing.T, p *plan.App, a, b patternRecord) (alerts []string, rejected int64) {
	t.Helper()
	live := startLive(t, p, 1, newSteppingClock(pastEveryDate, 1).now, nil)
	input := streamIndex(t, p, "S")
	live.payload(input, "{"+a.attrs+"}")
	live.payload(input, "{"+b.attrs+"}")
	got := live.finish()
	return got.outs[streamIndex(t, p, "Found")], streamStatsOf(t, got.stats, input).Rejected
}

// TestPatternEvidenceBounds: an alert carries its events whole, live and in a replay, however deep they nest and however
// long they are.
//
// The alert puts four levels around an event's attributes, and the intake leaves room for them: the alert on the deepest
// events it takes nests exactly as deep as a JSON reader goes, and one level more is refused at the intake. Two events of
// 9 MiB make an alert that is longer than any line of a log may be. An alert is no input, so that limit is not its own.
func TestPatternEvidenceBounds(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "evidence.cep", evidenceRule)
	bothRuns := func(t *testing.T, a, b patternRecord) string {
		t.Helper()
		want := foundLine(a, b)
		alerts, rejected := foundLive(t, p, a, b)
		wantOnlyLine(t, "live", alerts, want)
		if rejected != 0 {
			t.Errorf("%d events refused, want none", rejected)
		}
		wantOnlyLine(t, "replay", replayWithOutputs(t, p, patternLog([]patternRecord{a, b})).outs[streamIndex(t, p, "Found")], want)
		return want
	}
	t.Run("depth", func(t *testing.T) {
		t.Parallel()
		// The payload is an object too, one level above the attribute.
		const deepest = event.MaxIntakeDepth - 1
		alert := bothRuns(t, carrying("a1", 0, nested(deepest)), carrying("b1", 1, nested(deepest)))
		if !jsontext.Value(alert).IsValid() {
			t.Error("a JSON reader cannot read the alert back")
		}
		if jsontext.Value(`[` + alert + `]`).IsValid() {
			t.Error("the alert has room for one level more, so the deepest event was not tried")
		}
		alerts, rejected := foundLive(t, p, carrying("a1", 0, "{}"), carrying("b1", 1, nested(deepest+1)))
		if len(alerts) != 0 || rejected != 1 {
			t.Errorf("one level deeper: %d alerts and %d events refused, want none and 1", len(alerts), rejected)
		}
	})
	t.Run("size", func(t *testing.T) {
		t.Parallel()
		// Two texts of 9 MiB, each a run of numbered blocks, one with even numbers and one with odd: a cut or a mix-up
		// shows, and where.
		const size, block = 9 << 20, 4 << 10
		long := func(first int) string {
			var text strings.Builder
			for n := first; text.Len() < size; n += 2 {
				fmt.Fprintf(&text, "%0*d ", block-1, n)
			}
			return `{"text":"` + text.String() + `"}`
		}
		if alert := bothRuns(t, carrying("a1", 0, long(0)), carrying("b1", 1, long(1))); len(alert) <= event.MaxLogLine {
			t.Errorf("the alert has %d bytes, want more than a log's line may have, %d", len(alert), event.MaxLogLine)
		}
	})
}
