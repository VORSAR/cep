package playback_test

// Live equals replay for rules with a pattern. A recording runs live on one and on four shards and in both replays, as
// in equivalence_test.go, whose helpers these tests use: per key the outputs are the same, and so is the whole of the
// rule's statistics, with no panic. A fault that both runs share is no difference between them, so the fixed recordings
// also have their alerts worked out by hand.

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/playback"
)

// twoLeads is a recording for the kill switch: one agent, two sessions, and two records dated ahead of their arrival,
// a read by twenty minutes and a send by eighteen. In minutes after 10:00:
//
//	arrives 0   r1, a read in s2, dated 20
//	arrives 1   r2, a read in s1, dated 1
//	arrives 2   e1, a send in s1, dated 2
//	arrives 3   e2, a send in s2, dated 21
//	ticks at 4 and 5, then the stop
//
// The stream allows two minutes of delay and counts as quiet after one. A record takes its stream's time to its arrival
// at most, so that time stands at 3 after e2, and r2 and e1 are not late. The ticks find the stream quiet: at 4 the
// clock is at 2, which lets r2 go; at 5 it is at 3, which lets e1 go and completes the first match, dated 2. The stop
// takes the clock past 21, the largest date, and so past 17, where the key has been silent for its fifteen minutes: the
// key is purged, r1 starts a new life of it, and e2 completes the second match, dated 21.
//
// By dates alone r1 would take the stream to 20 and the clock to 18: r2 and e1 would be late, and the first alert lost.
func twoLeads(t testing.TB) (run patternRun, beforeStop patternCounters) {
	t.Helper()
	program := replacedOnce(t, exampleSource(t, "01-agent-kill-switch.cep"), "output first every 10 min", "")
	actions := []agentAction{
		{id: "r1", at: 20 * ldMin, session: "s2"}, {id: "r2", at: ldMin},
		{id: "e1", at: 2 * ldMin}, {id: "e2", at: 21 * ldMin, session: "s2"},
	}
	run = killSwitchRun(t, program, actions, []caught{{2 * ldMin, "r2 e1"}, {21 * ldMin, "r1 e2"}},
		patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 1})
	lines := make([]string, len(actions))
	for minute, a := range actions {
		lines[minute] = arriving(int64(minute)*ldMin, a.record())
	}
	run.log = killSwitchRecording(append(lines, tickAt(4*ldMin), tickAt(5*ldMin))...)
	return run, patternCounters{OutboxHigh: 1, MatchesHigh: 1}
}

// TestLiveEqualsReplayOnRecordsDatedAhead: a record dated ahead of its arrival makes no other late, so the match that
// is complete before the stop alerts before it, and the one dated ahead alerts at the stop, each dated at its last
// event, live and in the replay alike.
func TestLiveEqualsReplayOnRecordsDatedAhead(t *testing.T) {
	t.Parallel()
	run, beforeStop := twoLeads(t)
	for _, d := range patternDifferences(run.want, replayForPatternResult(t, run.program, run.log)) {
		t.Errorf("replay: %s", d)
	}
	for _, shards := range []int{1, 4} {
		checkLivePatternRun(t, &run, beforeStop, shards)
	}
}

// watchedBody is a rule's own body on one shard, with counts of what no statistic of the engine says.
type watchedBody struct {
	partition.Body
	plan.Counted
	events   int64 // the events it was given
	expired  int64 // the matches whose time ran out
	cutShort int64 // the matches that a purge of their key ended
}

func (b *watchedBody) OnEvent(in *partition.Instance, e event.Event) {
	b.events++
	b.Body.OnEvent(in, e)
}

func (b *watchedBody) OnDiscard(in *partition.Instance, refs []uint64) {
	b.expired += int64(len(refs))
	b.Body.OnDiscard(in, refs)
}

func (b *watchedBody) OnPurge(in *partition.Instance) {
	b.cutShort += int64(len(in.Op.Timers(nil)))
	b.Body.OnPurge(in)
}

// watchBodies is p with its one rule's bodies watched, one for each shard. They are read once the run is over.
func watchBodies(p *plan.App) (watched *plan.App, bodies *[]*watchedBody) {
	var mu sync.Mutex // the shards make their bodies at the same time
	bodies = &[]*watchedBody{}
	own := p.Rules[0].NewBody
	cp := *p
	cp.Rules = slices.Clone(p.Rules)
	cp.Rules[0].NewBody = func(emit func(event.Event)) partition.Body {
		body := own(emit)
		b := &watchedBody{Body: body, Counted: body.(plan.Counted)}
		mu.Lock()
		defer mu.Unlock()
		*bodies = append(*bodies, b)
		return b
	}
	return &cp, bodies
}

// sightings are the things a recording made happen in its replay, by name, and how often.
type sightings map[string]int64

const (
	sawAlert         = "an alert"
	sawSkipped       = "a match skipped"
	sawExpired       = "a match expired"
	sawCutShort      = "a match ended by a purge"
	sawFailedOutput  = "an output failed"
	sawFailedEvent   = "a condition failed"
	sawSuppressed    = "an alert suppressed"
	sawPurged        = "a key purged"
	sawNullKey       = "a null in a key"
	sawStreamLate    = "a record late on its stream"
	sawConstructLate = "a record late for the rule"
	sawAhead         = "a record dated ahead"
)

// replaySightings reads a replay's result, its body and its records.
func replaySightings(res *eqResult, bodies []*watchedBody, recs []playback.Record) sightings {
	rs := res.rules[0]
	seen := sightings{
		sawSkipped: rs.MatchesSkipped, sawFailedOutput: rs.FailedOutputs, sawFailedEvent: rs.Errored,
		sawSuppressed: rs.Suppressed, sawPurged: rs.Purged, sawNullKey: rs.KeyErrors, sawConstructLate: rs.ConstructLate,
	}
	for _, lines := range res.out {
		seen[sawAlert] += int64(len(lines))
	}
	for _, late := range res.streamLate {
		seen[sawStreamLate] += late
	}
	for _, b := range bodies {
		seen[sawExpired] += b.expired
		seen[sawCutShort] += b.cutShort
	}
	for i := range recs {
		if recs[i].Kind == playback.RecEvent && recs[i].Event.Ts > recs[i].Arrival {
			seen[sawAhead]++
		}
	}
	return seen
}

// comparePatternRuns runs a recording of p, whose one rule has a pattern, live on one and on four shards and in both
// replays, and gives the first difference, or "". It also gives what the replay saw, and how many of the four shards
// had an event.
func comparePatternRuns(t testing.TB, p *plan.App, recording string) (diff string, seen sightings, atWork int) {
	t.Helper()
	recs := readAllRecords(t, playbackAppOf(p), recording)
	replayed, replayBodies := watchBodies(p)
	replay := eqSync(t, replayed, recs)
	seen = replaySightings(replay, *replayBodies, recs)
	if d := eqDiff(replay, eqDriver(t, p, recording), false); d != "" {
		return "Sync vs NewDriverWithOutputs: " + d, seen, 0
	}
	for _, shards := range []int{1, 4} {
		watched, bodies := watchBodies(p)
		live, err := eqLive(t, watched, recs, shards)
		if err != nil {
			return fmt.Sprintf("live on %d shards: %v", shards, err), seen, 0
		}
		if d := eqDiff(live, replay, true); d != "" {
			return fmt.Sprintf("live on %d shards vs Sync: %s", shards, d), seen, 0
		}
		var expired, cutShort int64
		atWork = 0
		for _, b := range *bodies {
			expired, cutShort = expired+b.expired, cutShort+b.cutShort
			if b.events > 0 {
				atWork++
			}
		}
		if expired != seen[sawExpired] || cutShort != seen[sawCutShort] {
			return fmt.Sprintf("live on %d shards vs Sync: %d matches expired and %d were ended by a purge vs %d and %d",
				shards, expired, cutShort, seen[sawExpired], seen[sawCutShort]), seen, 0
		}
	}
	return "", seen, atWork
}

// asRecording is a log of a pattern case as a recording: it starts at 10:00, each event arrives at its date or, when it
// comes out of order, with the event before it, and the log's end is a stop.
func asRecording(t testing.TB, p *plan.App, log string) string {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(log, "\n"), "\n")
	arrival := ldT0
	for _, rec := range readAllRecords(t, playbackAppOf(p), log) {
		if rec.Kind == playback.RecEvent {
			arrival = max(arrival, rec.Event.Ts)
			lines[rec.Line-1] = replacedOnce(t, lines[rec.Line-1], `,"attrs":{`,
				fmt.Sprintf(`,"arrival":"%s","attrs":{`, rfc3339Millis(arrival)))
		}
	}
	return ldLog(append(append([]string{recordingHeaderLine(ldT0)}, lines...), `{"stop":true}`)...)
}

// generatedPattern is a rule with a pattern and how a recording for it is generated. An alert's first attribute names
// its key, since the comparison is made key by key.
type generatedPattern struct {
	name    string
	program string
	tables  string // the lines that fill its tables
	// record is the n-th record, dated ms after 10:00
	record func(rng *rand.Rand, n int, date int64) patternRecord
	// tableWrite is a line that writes a table; nil for a rule that reads none
	tableWrite func(rng *rand.Rand) string
	sees       []string // what its recordings must make happen, beyond what every rule's must
}

// everyPatternSees is what the recordings of each rule must make happen.
func everyPatternSees() []string {
	return []string{sawAlert, sawSkipped, sawExpired, sawPurged, sawStreamLate, sawConstructLate, sawAhead}
}

// generate writes a recording: a start at 10:00, sixty steps, and a stop. A step is a record, a table write, or a
// silence of up to eight minutes with a tick at its end, after which a record can be late for the rule although its
// stream still takes it. Dates, arrivals and ticks stand on whole tens of seconds, so that many fall on one instant
// and some on the last instant of a match. A record is dated up to two minutes before its arrival, which its stream
// allows, or, one in eight, up to four; when ahead is set, one in five is dated up to 20 minutes after it.
func (g *generatedPattern) generate(seed uint64, ahead bool) string {
	const ten = 10 * ldSec
	rng := rand.New(rand.NewPCG(seed, 0x9a77e4))
	var lines []string
	now := int64(0)
	for n := range 60 {
		now += rng.Int64N(4) * ten
		switch step := rng.IntN(100); {
		case step < 10:
			now += rng.Int64N(49) * ten
			lines = append(lines, tickAt(now))
		case step < 14 && g.tableWrite != nil:
			lines = append(lines, g.tableWrite(rng))
		default:
			date := now - rng.Int64N(13)*ten
			if rng.IntN(8) == 0 {
				date -= 2 * ldMin
			}
			if ahead && rng.IntN(5) == 0 {
				date = now + (1+rng.Int64N(120))*ten
			}
			lines = append(lines, arriving(now, g.record(rng, n, date)))
		}
	}
	return ldLog(recordingHeaderLine(ldT0)) + g.tables + ldLog(append(lines, `{"stop":true}`)...)
}

// oneOf is one of the texts; one that is listed twice is twice as likely.
func oneOf(rng *rand.Rand, texts ...string) string { return texts[rng.IntN(len(texts))] }

// generatedKillSwitch is the example as it is shipped: five agents, two sessions of each, reads of the vault and of the
// wiki, sends outside and inside the policy, and a policy that changes.
func generatedKillSwitch(t testing.TB) *generatedPattern {
	t.Helper()
	return &generatedPattern{
		name: "the kill switch", program: exampleSource(t, "01-agent-kill-switch.cep"), tables: killSwitchPolicy,
		record: func(rng *rand.Rand, n int, date int64) patternRecord {
			return agentAction{
				id: fmt.Sprintf("%s%d", oneOf(rng, "r", "r", "r", "u", "e", "e", "e", "e"), n), at: date,
				agent: oneOf(rng, "a1", "a2", "a3", "a4", "a5"), session: oneOf(rng, "s1", "s2"),
				destination: oneOf(rng, `"outside"`, `"outside"`, `"inside"`, "null"), excepted: rng.IntN(8) == 0,
			}.record()
		},
		tableWrite: func(rng *rand.Rand) string {
			op := oneOf(rng, "put", "delete")
			if rng.IntN(2) == 0 {
				return fmt.Sprintf(`{"table":"SensitiveResources","op":"%s","row":{"resource":"vault"}}`, op)
			}
			return fmt.Sprintf(`{"table":"ApprovedDestinations","op":"%s","row":{"destination":"outside"}}`, op)
		},
		sees: []string{sawSuppressed},
	}
}

// generatedAnswers is an ask and its answer on two streams, under a key of two parts that stand in the other order on
// the second stream; either stream can leave out one of the two, which gives no key. The key lives no longer than a
// match, so that a purge can end one. The ask's pair names the key.
func generatedAnswers() *generatedPattern {
	return &generatedPattern{
		name: "an ask and its answer",
		program: `language cep/0.1;

stream Asks (pair string, caller string, callee string optional, id string, ts timestamp)
  time ts watermark bounded 2 min idle after 1 min;

stream Answers (caller string optional, callee string, id string, ts timestamp)
  time ts watermark bounded 2 min idle after 1 min;

stream Found (pair string, askId string, answerId string, evidence object, ts timestamp);

rule Found
  intent 'The first answer to an ask within five minutes.'
  partition by (caller, callee) of Asks, (callee, caller) of Answers ttl 5 min
  from every a = Asks
    -> b = Answers
  within 5 min
  after match skip past last
  late events drop
  select a.pair, a.id as askId, b.id as answerId, chain(a, b) as evidence
  insert into Found;
`,
		record: func(rng *rand.Rand, n int, date int64) patternRecord {
			from, to := oneOf(rng, "p", "q"), oneOf(rng, "p", "q", "r")
			optional := `"` + to + `"` // the part that its stream can leave out
			if rng.IntN(12) == 0 {
				optional = "null"
			}
			stream, key := "Asks", fmt.Sprintf(`"pair":"%s>%s","caller":"%s","callee":%s`, from, to, from, optional)
			if rng.IntN(2) == 0 {
				stream, key = "Answers", fmt.Sprintf(`"caller":%s,"callee":"%s"`, optional, from)
			}
			return patternRecord{stream: stream, attrs: fmt.Sprintf(`%s,"id":"n%d","ts":"%s"`, key, n, rfc3339Millis(ldT0+date))}
		},
		sees: []string{sawNullKey, sawCutShort},
	}
}

// generatedShares is a rule whose alert divides by a number its first event brought, which can be zero, and whose
// second condition divides by its own event's. Its rate limit counts only the alerts that could be made.
func generatedShares() *generatedPattern {
	return &generatedPattern{
		name: "a share of a caught number",
		program: `language cep/0.1;

stream Parts (k string, kind string, n int, id string, ts timestamp)
  time ts watermark bounded 2 min idle after 1 min;

stream Shares (k string, firstId string, lastId string, share int, ts timestamp);

rule Shares
  intent 'A share of the number that the first part brought.'
  partition by k of Parts ttl 6 min
  from every a = Parts[kind == 'A']
    -> b = Parts[kind == 'B' and 12 / n > 1]
  within 5 min
  after match skip past last
  late events drop
  select a.k, a.id as firstId, b.id as lastId, 12 / a.n as share
  output first every 2 min
  insert into Shares;
`,
		record: func(rng *rand.Rand, n int, date int64) patternRecord {
			return patternRecord{stream: "Parts", attrs: fmt.Sprintf(`"k":"%s","kind":"%s","n":%d,"id":"n%d","ts":"%s"`,
				oneOf(rng, "k1", "k2", "k3", "k4"), oneOf(rng, "A", "B"), rng.IntN(4), n, rfc3339Millis(ldT0+date))}
		},
		sees: []string{sawFailedOutput, sawFailedEvent, sawSuppressed},
	}
}

// TestLiveEqualsReplayOnPatterns: a rule with a pattern gives the same alerts for each key, and the same statistics,
// live and in replay: over fixed recordings, whose alerts are those that the pattern cases worked out by hand, and over
// generated ones, every second with one record in five dated ahead. The generated recordings of a rule must together
// make happen all that the rule is there for, and each must give work to at least two of the four shards.
func TestLiveEqualsReplayOnPatterns(t *testing.T) {
	t.Parallel()
	for _, id := range []string{
		"examples/K25", // two agents alert, each within the other's rate limit
		"examples/K22", // the first match runs out, the second takes the send
		"plan/Z1",      // two inputs, the second key's event ahead of the first key's answer
		"plan/Z3",      // the parts of the key in the other order on the second input
		"plan/Z5",      // the ask and its answer at one instant, the answer first to arrive
		"plan/X4",      // a null in the key of an answer
		"plan/N1",      // a purge ends a match, and the key comes back
	} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			row := patternRowOf(t, id)
			p := buildProgram(t, "case.cep", row.program)
			recording := asRecording(t, p, row.log)
			diff, _, _ := comparePatternRuns(t, p, recording)
			if diff != "" {
				t.Errorf("%s\nrecording:\n%s", diff, recording)
			}
			if got := replayForPatternResult(t, row.program, recording).Alerts; !slices.Equal(got, row.want.Alerts) {
				t.Errorf("the alerts are\n%+v\nwant\n%+v\nrecording:\n%s", got, row.want.Alerts, recording)
			}
		})
	}
	for _, g := range []*generatedPattern{generatedKillSwitch(t), generatedAnswers(), generatedShares()} {
		t.Run(g.name, func(t *testing.T) {
			t.Parallel()
			p := buildProgram(t, "generated.cep", g.program)
			total := sightings{}
			for seed := range uint64(60) {
				recording := g.generate(seed, seed%2 == 1)
				diff, seen, atWork := comparePatternRuns(t, p, recording)
				if diff != "" {
					t.Fatalf("seed %d: %s\nrecording:\n%s", seed, diff, recording)
				}
				if atWork < 2 {
					t.Errorf("seed %d: %d of four shards had an event, want at least two", seed, atWork)
				}
				for what, n := range seen {
					total[what] += n
				}
			}
			for _, what := range append(everyPatternSees(), g.sees...) {
				if total[what] == 0 {
					t.Errorf("no recording made this happen: %s", what)
				}
			}
			t.Logf("seen over all recordings: %v", total)
		})
	}
}
