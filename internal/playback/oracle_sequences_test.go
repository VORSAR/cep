package playback_test

// The generated sequence logs. testdata/log/gen_oracle.py runs the reference (docs/language/checks/executor.py) over two
// fixed-seed logs, each under `every` and under `once`, and commits what it saw. The rules here are the generator's own,
// written in the language, and the engine must give what the reference gave. An event's n is the number of its line, and
// the rules select it, so a match is compared by the very records it caught.

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
)

// oracleMatch is one match: its key, the times of its first and its last event, and the lines it caught, in step order.
type oracleMatch struct {
	Key   string `json:"key"`
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Lines []int  `json:"lines"`
}

func (m oracleMatch) equal(o oracleMatch) bool {
	return m.Key == o.Key && m.Start == o.Start && m.End == o.End && slices.Equal(m.Lines, o.Lines)
}

// oracleMatching is what one rule gave over one log: its matches in the order they fired, how many it skipped, how many
// keys were purged, and the late lines.
type oracleMatching struct {
	Matches       []oracleMatch `json:"matches"`
	Skipped       int64         `json:"skipped"`
	Purged        int64         `json:"purged"`
	streamLate    []int
	constructLate []int
}

// oracleStream is one input of a rule, with its delay in ms.
type oracleStream struct {
	Name  string `json:"name"`
	Delay int64  `json:"delay"`
}

// oracleSequences is a result file of the generator.
type oracleSequences struct {
	Seed          int64          `json:"seed"`
	Streams       []oracleStream `json:"streams"`
	Events        int            `json:"events"`
	Within        int64          `json:"within"`
	TTL           int64          `json:"ttl"`
	StreamLate    []int          `json:"stream_late"`
	ConstructLate []int          `json:"construct_late"`
	Every         oracleMatching `json:"every"`
	Once          oracleMatching `json:"once"`
}

// loadOracleSequences reads the log name and what the reference gave for it. A file that could not tell two engines
// apart fails the test.
func loadOracleSequences(t *testing.T, name string) (string, oracleSequences) {
	t.Helper()
	log, err := os.ReadFile("testdata/log/" + name + ".jsonl")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/log/" + name + ".want.json")
	if err != nil {
		t.Fatal(err)
	}
	var want oracleSequences
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	for _, m := range []*oracleMatching{&want.Every, &want.Once} {
		if len(m.Matches) == 0 || m.Skipped == 0 || m.Purged == 0 {
			t.Errorf("%s: %d matches, %d skipped, %d keys purged; want some of each", name, len(m.Matches), m.Skipped, m.Purged)
		}
		m.streamLate, m.constructLate = want.StreamLate, want.ConstructLate
	}
	if len(want.StreamLate) == 0 || (len(want.ConstructLate) > 0) != (len(want.Streams) > 1) {
		t.Errorf("%s: %d lines late on their stream, %d late for the rule, on %d streams", name, len(want.StreamLate),
			len(want.ConstructLate), len(want.Streams))
	}
	if lines := strings.Count(string(log), "\n"); lines != want.Events || want.Within <= 0 || want.TTL <= 0 {
		t.Errorf("%s: %d lines for %d events, within %d ms, ttl %d ms", name, lines, want.Events, want.Within, want.TTL)
	}
	return string(log), want
}

// program is the generator's rule for these streams, with every or once as marker: three steps on one stream, or one
// step on each of two. The streams are declared in the file's order, which settles a tie at one instant.
func (o *oracleSequences) program(marker string) string {
	steps := "a = A\n    -> b = A\n    -> c = A[v == a.v]"
	names := []string{"a", "b", "c"}
	if len(o.Streams) > 1 {
		steps, names = "a = A\n    -> b = B[v == a.v]", names[:2]
	}
	var streams, partition, lines, selected []string
	for _, s := range o.Streams {
		streams = append(streams, fmt.Sprintf("stream %s (k string, n int, ts timestamp, v string)\n"+
			"  time ts watermark bounded %d ms idle after 1 min;\n", s.Name, s.Delay))
		partition = append(partition, "k of "+s.Name)
	}
	for _, name := range names {
		lines = append(lines, "line_"+name+" int")
		selected = append(selected, name+".n as line_"+name)
	}
	return fmt.Sprintf(`language cep/0.1;

%s
stream Found (k string, start timestamp, %s, ts timestamp);

rule Found
  intent 'A sequence whose alert names the lines of its events.'
  partition by %s ttl %d ms
  from %s %s
  within %d ms
  after match skip past last
  late events drop
  select a.k as k, a.ts as start, %s
  insert into Found;
`, strings.Join(streams, "\n"), strings.Join(lines, ", "), strings.Join(partition, ", "), o.TTL, marker, steps, o.Within,
		strings.Join(selected, ", "))
}

// replayForMatching replays log through program's one rule to its end. The rule's other counters must read 0: none of
// its events has a null key, a condition that fails or an output that cannot be made, and nothing may panic.
func replayForMatching(t *testing.T, program, log string) oracleMatching {
	t.Helper()
	p := buildProgram(t, "oracle.cep", program)
	var got oracleMatching
	d, err := playback.NewDriverWithOutputs(p, func(e event.Event) {
		last := len(e.Values) - 1 // the alert's ts; the lines stand between start and it
		m := oracleMatch{Key: e.Values[0].Str, Start: e.Values[1].T, End: e.Values[last].T}
		for _, v := range e.Values[2:last] {
			m.Lines = append(m.Lines, int(v.I))
		}
		got.Matches = append(got.Matches, m)
	})
	if err != nil {
		t.Fatalf("NewDriverWithOutputs: %v", err)
	}
	for _, rec := range readAllRecords(t, playbackAppOf(p), log) {
		before := comparableRuleStats(t, d.Stats(), 0).ConstructLate
		if st := d.Step(rec); st.Kind == playback.StepStreamLate {
			got.streamLate = append(got.streamLate, rec.Line)
		}
		if comparableRuleStats(t, d.Stats(), 0).ConstructLate > before {
			got.constructLate = append(got.constructLate, rec.Line)
		}
	}
	d.End()
	stats := patternCountersOf(comparableRuleStats(t, d.Stats(), 0))
	got.Skipped, got.Purged = stats.MatchesSkipped, stats.Purged
	// MatchesHigh has no counterpart in the result file.
	quiet := patternCounters{ConstructLate: int64(len(got.constructLate)), Purged: stats.Purged, MatchesHigh: stats.MatchesHigh, MatchesSkipped: stats.MatchesSkipped}
	for _, difference := range fieldDifferences("", quiet, stats) {
		t.Error(difference)
	}
	return got
}

// matchingDifferences names each part in which the engine's result is not the reference's, and of the matches the first
// that differs, with the records that each side caught, as log holds them.
func matchingDifferences(reference, engine *oracleMatching, log string) []string {
	var differences []string
	if n := firstMatchApart(reference.Matches, engine.Matches); n >= 0 {
		differences = append(differences, fmt.Sprintf("match %d is not the same (the reference has %d, the engine %d)\nthe reference: %s\nthe engine: %s",
			n+1, len(reference.Matches), len(engine.Matches), describeMatch(reference.Matches, n, log), describeMatch(engine.Matches, n, log)))
	}
	for _, late := range []struct {
		what              string
		reference, engine []int
	}{
		{"late on their stream", reference.streamLate, engine.streamLate},
		{"late for the rule", reference.constructLate, engine.constructLate},
	} {
		if !slices.Equal(late.reference, late.engine) {
			differences = append(differences, fmt.Sprintf("lines %s: the reference has %v, the engine %v", late.what, late.reference, late.engine))
		}
	}
	if reference.Skipped != engine.Skipped {
		differences = append(differences, fmt.Sprintf("matches skipped: the reference has %d, the engine %d", reference.Skipped, engine.Skipped))
	}
	if reference.Purged != engine.Purged {
		differences = append(differences, fmt.Sprintf("keys purged: the reference has %d, the engine %d", reference.Purged, engine.Purged))
	}
	return differences
}

// firstMatchApart is the first place where a and b do not hold the same match, or -1.
func firstMatchApart(a, b []oracleMatch) int {
	for n := range max(len(a), len(b)) {
		if n >= len(a) || n >= len(b) || !a[n].equal(b[n]) {
			return n
		}
	}
	return -1
}

// describeMatch is match n in words, with the lines of log that it caught below it.
func describeMatch(matches []oracleMatch, n int, log string) string {
	if n >= len(matches) {
		return "no such match"
	}
	m := matches[n]
	text := fmt.Sprintf("key %s, %s to %s, lines %v", m.Key, rfc3339Millis(m.Start), rfc3339Millis(m.End), m.Lines)
	records := strings.Split(log, "\n")
	for _, line := range m.Lines {
		if line < 1 || line > len(records) {
			text += fmt.Sprintf("\n  %d: no such line", line)
			continue
		}
		text += fmt.Sprintf("\n  %d: %s", line, records[line-1])
	}
	return text
}

// TestOracleSequencesMatch: over the reference's logs the engine finds the same matches, in the same order, each with
// the same records; it calls the same lines late, on their stream and for the rule; it skips as many matches and purges
// as many keys. In what order the keys of one instant alert follows from the events that complete their matches, so
// their common order is compared too.
//
// The result files also count the matches that ran out of time and those open when their key was purged. The engine has
// no counter for either, so the two are not compared. Here `within` and the time to live are equally long.
func TestOracleSequencesMatch(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"oracle3", "oracle4"} {
		log, want := loadOracleSequences(t, name)
		for _, run := range []struct {
			marker    string
			reference *oracleMatching
		}{{"every", &want.Every}, {"once", &want.Once}} {
			t.Run(name+"/"+run.marker, func(t *testing.T) {
				t.Parallel()
				got := replayForMatching(t, want.program(run.marker), log)
				for _, d := range matchingDifferences(run.reference, &got, log) {
					t.Errorf("seed %d: %s", want.Seed, d)
				}
			})
		}
	}
}

// TestSequenceSkipAtOneInstantOfTwoStreams: the skip drops a match that began before the winner's last event, and at one
// instant the stream declared first comes first, whatever number an event has on its own stream. The generated log of
// two streams cannot show it: it declares B first, so no match that begins at an instant is open when a B of that
// instant ends another.
//
// A x at 10:00:00, A y at 10:00:01, B x at 10:00:01, B y at 10:00:02, on lines 1 to 4. B x ends the match of A x. With A
// declared first the match of A y began before B x: it is skipped, and B y ends nothing. With B declared first A y
// comes after B x: its match begins when the other is over, and B y ends it.
func TestSequenceSkipAtOneInstantOfTwoStreams(t *testing.T) {
	t.Parallel()
	log := ldLog(
		`{"stream":"A","attrs":{"ts":"2026-01-01T10:00:00.000Z","k":"a","v":"x","n":1}}`,
		`{"stream":"A","attrs":{"ts":"2026-01-01T10:00:01.000Z","k":"a","v":"y","n":2}}`,
		`{"stream":"B","attrs":{"ts":"2026-01-01T10:00:01.000Z","k":"a","v":"x","n":3}}`,
		`{"stream":"B","attrs":{"ts":"2026-01-01T10:00:02.000Z","k":"a","v":"y","n":4}}`,
	)
	first := oracleMatch{Key: "a", Start: ldT0, End: ldT0 + ldSec, Lines: []int{1, 3}}
	second := oracleMatch{Key: "a", Start: ldT0 + ldSec, End: ldT0 + 2*ldSec, Lines: []int{2, 4}}
	for _, c := range []struct {
		name    string
		streams []oracleStream
		want    oracleMatching
	}{
		{"A is declared first", []oracleStream{{"A", 3000}, {"B", 3000}}, oracleMatching{Matches: []oracleMatch{first}, Skipped: 1, Purged: 1}},
		{"B is declared first", []oracleStream{{"B", 3000}, {"A", 3000}}, oracleMatching{Matches: []oracleMatch{first, second}, Purged: 1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rule := oracleSequences{Streams: c.streams, Within: 6000, TTL: 6000}
			got := replayForMatching(t, rule.program("every"), log)
			for _, d := range matchingDifferences(&c.want, &got, log) {
				t.Error(d)
			}
		})
	}
}

// TestOracleSequenceDifferences: two equal results have no difference, and one with a single thing changed has one,
// which names the match and the records of both sides, or the lines, or the count.
func TestOracleSequenceDifferences(t *testing.T) {
	t.Parallel()
	const log = "first\nsecond\nthird\n"
	result := func(change func(*oracleMatching)) *oracleMatching {
		m := &oracleMatching{
			Matches:    []oracleMatch{{Key: "a", Start: ldT0, End: ldT0 + 1, Lines: []int{1, 2}}, {Key: "b", Start: ldT0, End: ldT0 + 2, Lines: []int{1, 3}}},
			streamLate: []int{7}, constructLate: []int{8}, Skipped: 5, Purged: 6,
		}
		change(m)
		return m
	}
	same := func(*oracleMatching) {}
	if d := matchingDifferences(result(same), result(same), log); len(d) != 0 {
		t.Errorf("a result differs from itself: %q", d)
	}
	for _, c := range []struct {
		what   string
		change func(*oracleMatching)
		want   []string // each stands in the one difference
	}{
		{"another record caught", func(m *oracleMatching) { m.Matches[1].Lines = []int{2, 3} }, []string{"match 2", "lines [1 3]\n  1: first\n  3: third", "lines [2 3]\n  2: second\n  3: third"}},
		{"another key", func(m *oracleMatching) { m.Matches[0].Key = "c" }, []string{"match 1", "key a", "key c"}},
		{"another start", func(m *oracleMatching) { m.Matches[0].Start-- }, []string{"match 1", "09:59:59.999Z"}},
		{"another end", func(m *oracleMatching) { m.Matches[1].End++ }, []string{"match 2", "10:00:00.003Z"}},
		{"the other order", func(m *oracleMatching) { slices.Reverse(m.Matches) }, []string{"match 1", "key a", "key b"}},
		{"a match missing", func(m *oracleMatching) { m.Matches = m.Matches[:1] }, []string{"match 2", "the engine 1", "the engine: no such match"}},
		{"a match too many", func(m *oracleMatching) { m.Matches = append(m.Matches, m.Matches[0]) }, []string{"match 3", "the reference: no such match"}},
		{"a line late on its stream", func(m *oracleMatching) { m.streamLate = nil }, []string{"late on their stream", "[7]"}},
		{"a line late for the rule", func(m *oracleMatching) { m.constructLate = []int{9} }, []string{"late for the rule", "[8]", "[9]"}},
		{"one skipped more", func(m *oracleMatching) { m.Skipped++ }, []string{"matches skipped", "5", "6"}},
		{"one purged less", func(m *oracleMatching) { m.Purged-- }, []string{"keys purged", "6", "5"}},
	} {
		d := matchingDifferences(result(same), result(c.change), log)
		if len(d) != 1 || slices.ContainsFunc(c.want, func(part string) bool { return !strings.Contains(d[0], part) }) {
			t.Errorf("%s: %q, want one difference that names %q", c.what, d, c.want)
		}
	}
}
