package plan

// A pattern rule with its parts at work together: patternRule builds it from its text, partition.Rule and the rule's
// clock hand it its events and discards, its program matches with the compiled conditions, and its body makes the
// alerts. Every expected value is worked out by hand from the log beside it. Times are minutes after boT0.

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/parser"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/pattern"
	"github.com/vorsar/cep/internal/table"
	"github.com/vorsar/cep/internal/validate"
)

// pairText is what differs between the programs here. Each has one rule, Pair, that looks for an event a and then an
// event b of one key, within 5 min; a key is purged after 15 min.
type pairText struct {
	streams string // the streams the rule reads; empty: S alone
	key     string // empty: k of S
	chain   string
	share   string // a number the alert needs; empty: one that cannot be made when a.m is 0
	limit   string // the rate limit; empty: none
}

// program is the text of a whole program. An alert names the events of its match twice: by their ids, and in its
// evidence.
func (p pairText) program() string {
	if p.streams == "" {
		p.streams = `stream S (k string, kind string, id string, n int, m int, ok bool optional, ts timestamp)
  time ts watermark bounded 1 min idle after 1 min;`
	}
	if p.key == "" {
		p.key = "k of S"
	}
	if p.share == "" {
		p.share = "12 / a.m"
	}
	return `language cep/0.1;

` + p.streams + `

table Watched (id string) primary key (id);

stream Found (firstId string, lastId string, share int, known bool, evidence object, ts timestamp);

rule Pair
  intent 'An event a and then an event b of one key.'
  partition by ` + p.key + ` ttl 15 min
  from ` + p.chain + `
  within 5 min
  after match skip past last
  late events drop
  select a.id as firstId, b.id as lastId, ` + p.share + ` as share, b.id in Watched as known, chain(a, b) as evidence
  ` + p.limit + `
  insert into Found;
`
}

const (
	// aThenB is the plainest chain: any a of S and then any b.
	aThenB = "every a = S[kind == 'a'] -> b = S[kind == 'b']"
	// aThenBIfN is aThenB with a second condition that fails for a match whose a has 0 for n.
	aThenBIfN = "every a = S[kind == 'a'] -> b = S[kind == 'b' and 10 / a.n > 1]"
	// tenMinutes is a rate limit longer than any of the logs here.
	tenMinutes = "output first every 10 min"
)

// pairOf is rule Pair of the program text describes, as patternRule builds it.
func pairOf(t *testing.T, text pairText) Rule {
	t.Helper()
	res, err := parser.Parse("pair.cep", text.program())
	if err != nil {
		t.Fatal(err)
	}
	app, diags := validate.Check(res.App, validate.Options{})
	if app == nil {
		t.Fatalf("validate.Check refused the program: %v", diags)
	}
	p, ids := planStreams(t, app)
	r, err := patternRule(app, p, ids, &app.Rules[0])
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// shardRun is a rule on one shard: its body under a partition.Rule, the table Watched and the alerts. Its methods report
// with Errorf, so two shards may run at the same time.
type shardRun struct {
	t         *testing.T
	rule      Rule
	body      *patternBody
	part      *partition.Rule
	watched   *table.Table
	tables    *table.Set
	seq       uint64
	keyErrors int
	out       []event.Event
}

func startShard(t *testing.T, r Rule) *shardRun {
	t.Helper()
	x := &shardRun{t: t, rule: r}
	x.body = r.NewBody(func(e event.Event) { x.out = append(x.out, e) }).(*patternBody)
	var err error
	x.part, err = partition.NewRule(partition.Config{Inputs: r.Inputs, KeyTypes: r.KeyTypes, TTL: r.TTL, Body: x.body,
		OnArrival: r.OnArrival})
	if err != nil {
		t.Fatal(err)
	}
	if x.watched, err = table.New("Watched", []event.Attr{{Name: "id", Type: event.TString}}, []string{"id"}); err != nil {
		t.Fatal(err)
	}
	x.tables = table.NewSet([]*table.Table{x.watched})
	return x
}

// startPair is rule Pair on one shard.
func startPair(t *testing.T, text pairText) *shardRun {
	t.Helper()
	return startShard(t, pairOf(t, text))
}

// watch makes ids the whole table Watched. An event that has arrived keeps the table it arrived with.
func (x *shardRun) watch(ids ...string) {
	x.t.Helper()
	rows := make([][]event.Value, len(ids))
	for i, id := range ids {
		rows[i] = []event.Value{textOf(id)}
	}
	if err := x.watched.Load(rows); err != nil {
		x.t.Errorf("Load(%v): %v", ids, err)
	}
}

// offer gives the rule an event under the key its stream has there, as the router does: an event with a null part is a
// key error and the rule never sees it. The event waits until the rule's clock is past its date.
func (x *shardRun) offer(e event.Event) {
	x.t.Helper()
	attrs := x.rule.KeyAttrs[slices.Index(x.rule.Inputs, e.StreamID)]
	parts := make([]event.Value, len(attrs))
	for i, a := range attrs {
		if parts[i] = e.Values[a]; parts[i].Null {
			x.keyErrors++
			return
		}
	}
	x.seq++
	e.Seq, e.Tables = x.seq, x.tables.Snapshot()
	if x.part.Offer(partition.Key{First: parts[0], Rest: parts[1:]}, e, e.Ts) {
		x.t.Errorf("the event at %s is behind the rule's clock", minutesOf(e.Ts))
	}
	x.checkAtRest("Offer")
}

// clockTo takes every input of the rule to an instant, and then the rule through all that is before it.
func (x *shardRun) clockTo(ms int64) {
	x.t.Helper()
	x.apply(ms)
	x.walk()
}

func (x *shardRun) apply(ms int64) {
	x.t.Helper()
	for _, sid := range x.rule.Inputs {
		x.part.Apply(clock.WMAdvance{StreamID: sid, Contribution: ms, Moved: true})
	}
	x.checkAtRest("Apply")
}

func (x *shardRun) walk() {
	x.t.Helper()
	x.part.Advance(x.tables.Snapshot())
	x.checkAtRest("Advance")
}

// arrive is one event after the other, each on time: the clock comes to its date, which releases the events before it.
func (x *shardRun) arrive(events ...event.Event) {
	x.t.Helper()
	for _, e := range events {
		x.apply(e.Ts)
		x.offer(e)
		x.walk()
	}
}

// checkAtRest checks what holds whenever a call from outside has returned: the clock has the timers that the keys'
// states imply and no other, and neither the body nor its program holds anything of a key, an event or a match.
func (x *shardRun) checkAtRest(after string) {
	x.t.Helper()
	if err := x.part.CheckTimers(); err != nil {
		x.t.Errorf("after %s at %s: %v", after, minutesOf(x.part.Clock()), err)
	}
	b := x.body
	if b.cur != nil || b.row.caps != nil || b.row.tables != nil || !slices.Equal(b.buf, make([]event.Value, len(b.buf))) {
		x.t.Errorf("after %s at %s the body holds the state %p, the row %+v and the values %+v; want nothing", after,
			minutesOf(x.part.Clock()), b.cur, b.row, b.buf)
	}
	prog := reflect.ValueOf(b.prog).Elem()
	if !prog.FieldByName("row").IsZero() || prog.FieldByName("ready").Len() != 0 {
		x.t.Errorf("after %s at %s the program holds an event, a match or its captures; want nothing", after,
			minutesOf(x.part.Clock()))
	}
}

// key is the instance of the key whose first part is k, or nil.
func (x *shardRun) key(k string) *partition.Instance {
	var found *partition.Instance
	x.part.Instances(func(in *partition.Instance) {
		if in.Key.First.Str == k {
			found = in
		}
	})
	return found
}

// open is the first event of each open match of key k, by its id; nil also when the key has no state.
func (x *shardRun) open(k string) []string {
	in := x.key(k)
	if in == nil || in.Op == nil {
		return nil
	}
	var ids []string
	in.Op.Walk(func(component, _ string, state any) {
		if component == "partial" {
			ids = append(ids, state.(pattern.PartialState).Captures[0].Values[idOfS].Str)
		}
	})
	return ids
}

// found is an alert as a test states it.
type found struct {
	first, last string
	at          int64 // ms after boT0
	known       bool  // the last event's id is in Watched
}

// assertFound compares every alert so far, in the order they came. Each is dated at its match's end, in its stream's
// own time attribute too, and its evidence holds its two events and no other.
func (x *shardRun) assertFound(want ...found) {
	x.t.Helper()
	var got []found
	for _, e := range x.out {
		f := found{first: e.Values[0].Str, last: e.Values[1].Str, at: e.Ts - boT0, known: e.Values[3].B}
		got = append(got, f)
		ev, _ := e.Values[4].Obj.(string)
		first, last := strings.Index(ev, `"id":"`+f.first+`"`), strings.Index(ev, `"id":"`+f.last+`"`)
		if strings.Count(ev, `"id":`) != 2 || first < 0 || last < first {
			x.t.Errorf("the evidence of %+v is %s, want its two events in their order", f, ev)
		}
		if e.StreamID != x.rule.Target || e.Values[5] != (event.Value{Kind: event.TTimestamp, T: e.Ts}) {
			x.t.Errorf("%+v is an event of stream %d with the time %+v; want stream %d and its own date", f, e.StreamID,
				e.Values[5], x.rule.Target)
		}
	}
	if !slices.Equal(got, want) {
		x.t.Errorf("alerts %+v, want %+v", got, want)
	}
}

// assertCounts compares the counts of the body and of the partitions under it.
func (x *shardRun) assertCounts(body Stats, keys partition.Stats) {
	x.t.Helper()
	if got := x.body.Stats(); got != body {
		x.t.Errorf("the body counts %+v, want %+v", got, body)
	}
	if got := x.part.Stats(); got != keys {
		x.t.Errorf("the partitions count %+v, want %+v", got, keys)
	}
}

func textOf(s string) event.Value  { return event.Value{Kind: event.TString, Str: s} }
func numberOf(n int64) event.Value { return event.Value{Kind: event.TInt, I: n} }

// minutesOf is an instant in minutes after boT0, for a message.
func minutesOf(ms int64) string {
	return fmt.Sprintf("%.5g min", (float64(ms)-float64(boT0))/float64(matchMinute))
}

// minute is the instant m minutes after boT0.
func minute(m int64) int64 { return boT0 + m*matchMinute }

// idOfS is where S has its id.
const idOfS = 2

// inS is an event of S. Its kind is the first letter of its id.
type inS struct {
	min, ms int64  // its date: so many minutes and milliseconds after boT0
	k       string // empty: x
	id      string
	zeroN   bool   // n is 0 and not 1: a condition that divides by it fails
	zeroM   bool   // m is 0 and not 1: no alert can be made of a match that starts with it
	ok      string // yes, no, or empty: a null, whose payload says yes
}

func (s inS) event() event.Event {
	if s.k == "" {
		s.k = "x"
	}
	n, m := int64(1), int64(1)
	if s.zeroN {
		n = 0
	}
	if s.zeroM {
		m = 0
	}
	ts := minute(s.min) + s.ms
	return event.Event{Ts: ts, Values: []event.Value{textOf(s.k), textOf(s.id[:1]), textOf(s.id), numberOf(n), numberOf(m),
		{Kind: event.TBool, B: s.ok != "no", Null: s.ok == ""}, {Kind: event.TTimestamp, T: ts}}}
}

// inOrder is a log of S.
func inOrder(log ...inS) []event.Event {
	events := make([]event.Event, len(log))
	for i, s := range log {
		events[i] = s.event()
	}
	return events
}

// TestPatternTimerAgreement: whatever becomes of a match, the clock holds one discard for each open match and no other
// after every call from outside. checkAtRest compares the two after each; the timers written out here show that there
// were discards to compare. b1 completes a1 alone: the condition fails for a2, which is skipped while its discard is
// still pending.
func TestPatternTimerAgreement(t *testing.T) {
	t.Parallel()
	x := startPair(t, pairText{chain: aThenBIfN})
	discard := func(m int64, spawn uint64) clock.Timer {
		return clock.Timer{Due: minute(m), Kind: clock.Discard, Ref: spawn}
	}
	purge := func(due int64) clock.Timer { return clock.Timer{Due: due, Kind: clock.TTLPurge} }
	for _, c := range []struct {
		name string
		do   func()
		want []clock.Timer
	}{
		{"a1 waits for its date", func() { x.arrive(inS{min: 0, id: "a1"}.event()) }, nil},
		{"a1 is open", func() { x.arrive(inS{min: 1, id: "a2", zeroN: true}.event()) }, []clock.Timer{discard(5, 1), purge(minute(15))}},
		{"a2 is open too", func() { x.arrive(inS{min: 2, id: "b1"}.event()) },
			[]clock.Timer{discard(5, 1), discard(6, 2), purge(minute(16))}},
		{"a1 is complete and a2 skipped", func() { x.arrive(inS{min: 3, id: "a3"}.event()) }, []clock.Timer{purge(minute(17))}},
		{"a3 is open", func() { x.arrive(inS{min: 4, id: "a4", zeroM: true}.event()) },
			[]clock.Timer{discard(8, 3), purge(minute(18))}},
		{"the last instant of a3", func() { x.clockTo(minute(8)) },
			[]clock.Timer{discard(8, 3), discard(9, 4), purge(minute(19))}},
		{"a3 has run out of time", func() { x.arrive(inS{min: 8, ms: 1, id: "b2"}.event()) },
			[]clock.Timer{discard(9, 4), purge(minute(19))}},
		{"the alert of a4 cannot be made", func() { x.clockTo(minute(9)) }, []clock.Timer{purge(minute(23) + 1)}},
		{"a5 is open", func() { x.arrive(inS{min: 10, id: "a5"}.event()); x.clockTo(minute(11)) },
			[]clock.Timer{discard(15, 5), purge(minute(25))}},
		{"a5 has run out of time", func() { x.clockTo(minute(25)) }, []clock.Timer{purge(minute(25))}},
		{"the key is purged", func() { x.clockTo(minute(25) + 1) }, nil},
	} {
		c.do()
		var got []clock.Timer
		if in := x.key("x"); in != nil {
			got = in.Clock.Timers(nil)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: the clock holds %+v, want %+v", c.name, got, c.want)
		}
	}
	x.assertFound(found{first: "a1", last: "b1", at: 2 * matchMinute})
	x.assertCounts(Stats{Errored: 1, FailedOutputs: 1, MatchesHigh: 2, MatchesSkipped: 1}, partition.Stats{Purged: 1})
}

// TestPatternFailureIsolation: a condition that fails costs one match one event, and an alert that cannot be made costs
// one match. Each has its own count, and neither touches the other matches of the key.
func TestPatternFailureIsolation(t *testing.T) {
	t.Parallel()
	t.Run("both on one event", func(t *testing.T) {
		t.Parallel()
		// On b1 the condition fails for a1 and a2: two evaluations, one event. The alert of a3 cannot be made, so a4 is
		// offered on the same event. Its alert drops a1 and a2, which were still open; a3 was lost before.
		x := startPair(t, pairText{chain: aThenBIfN})
		x.arrive(inOrder(inS{min: 0, id: "a1", zeroN: true}, inS{min: 1, id: "a2", zeroN: true}, inS{min: 2, id: "a3", zeroM: true},
			inS{min: 3, id: "a4"}, inS{min: 4, id: "b1"})...)
		x.clockTo(minute(5))
		x.assertFound(found{first: "a4", last: "b1", at: 4 * matchMinute})
		x.assertCounts(Stats{Errored: 1, FailedOutputs: 1, MatchesHigh: 4, MatchesSkipped: 2}, partition.Stats{})
	})
	t.Run("a condition, and the same match again", func(t *testing.T) {
		t.Parallel()
		x := startPair(t, pairText{chain: "every a = S[kind == 'a'] -> b = S[kind == 'b' and 10 / n > 1]"})
		x.arrive(inOrder(inS{min: 0, id: "a1"}, inS{min: 1, id: "b1", zeroN: true}, inS{min: 2, id: "b2"})...)
		x.clockTo(minute(3))
		x.assertFound(found{first: "a1", last: "b2", at: 2 * matchMinute})
		x.assertCounts(Stats{Errored: 1, MatchesHigh: 1}, partition.Stats{})
	})
	t.Run("an alert, and the rate limit after it", func(t *testing.T) {
		t.Parallel()
		// The lost alert at 1 starts no interval, so the one at 3 comes out. That one does, and holds back the one at 5.
		x := startPair(t, pairText{chain: aThenB, limit: tenMinutes})
		x.arrive(inOrder(inS{min: 0, id: "a1", zeroM: true}, inS{min: 1, id: "b1"}, inS{min: 2, id: "a2"}, inS{min: 3, id: "b2"},
			inS{min: 4, id: "a3"}, inS{min: 5, id: "b3"})...)
		x.clockTo(minute(6))
		x.assertFound(found{first: "a2", last: "b2", at: 3 * matchMinute})
		x.assertCounts(Stats{Suppressed: 1, FailedOutputs: 1, MatchesHigh: 1}, partition.Stats{})
	})
}

// TestPatternPanicReset: a panic while key x is handled costs x all it holds, its rate limit's mark included, and is
// counted once. Key y of the same shard keeps its open match and completes it. The next match of x is its own: its
// alert holds none of the events from before the panic.
func TestPatternPanicReset(t *testing.T) {
	t.Parallel()
	t.Run("in a condition", func(t *testing.T) {
		t.Parallel()
		x := startPair(t, pairText{chain: aThenB, limit: tenMinutes})
		short := inS{min: 2, id: "b1"}.event()
		short.Values = short.Values[:1] // it has its key and no kind, so the condition reads past its end
		x.arrive(inS{min: 0, id: "a1"}.event(), inS{min: 1, k: "y", id: "a9"}.event(), short, inS{min: 3, id: "a2"}.event())
		x.assertReset()
		x.arrive(inOrder(inS{min: 4, id: "b2"}, inS{min: 5, k: "y", id: "b9"})...)
		x.clockTo(minute(6))
		x.assertFound(found{first: "a2", last: "b2", at: 4 * matchMinute}, found{first: "a9", last: "b9", at: 5 * matchMinute})
		x.assertCounts(Stats{MatchesHigh: 1}, partition.Stats{Panics: 1})
	})
	t.Run("in an output", func(t *testing.T) {
		t.Parallel()
		x := startPair(t, pairText{chain: aThenB, limit: tenMinutes})
		x.arrive(inOrder(inS{min: 0, id: "a1"}, inS{min: 1, id: "a3"}, inS{min: 1, k: "y", id: "a9"}, inS{min: 2, id: "b1"})...)
		emit := x.body.emit.emit
		x.body.emit.emit = nil // calling it panics
		x.arrive(inS{min: 3, id: "a2"}.event())
		x.body.emit.emit = emit
		x.assertReset()
		// The lost alert at 2 had set the rate limit's mark. The mark went with the key, or this alert would be held back.
		x.arrive(inOrder(inS{min: 4, id: "b2"}, inS{min: 5, k: "y", id: "b9"})...)
		x.clockTo(minute(6))
		x.assertFound(found{first: "a2", last: "b2", at: 4 * matchMinute}, found{first: "a9", last: "b9", at: 5 * matchMinute})
		x.assertCounts(Stats{MatchesHigh: 2}, partition.Stats{Panics: 1})
	})
}

// assertReset checks the keys right after the panic: x has no state and no timer, only the event that waits for its
// date, and y still has its match.
func (x *shardRun) assertReset() {
	x.t.Helper()
	in := x.key("x")
	if in == nil {
		x.t.Fatal("key x is gone, and its waiting event with it")
	}
	if timers := in.Clock.Timers(nil); in.Op != nil || len(timers) != 0 || len(in.Clock.Events(nil)) != 1 {
		x.t.Errorf("key x has the state %+v, the timers %+v and the events %+v; want none, none and one", in.Op, timers,
			in.Clock.Events(nil))
	}
	if got := x.open("y"); !slices.Equal(got, []string{"a9"}) {
		x.t.Errorf("key y has the open matches of %v, want that of a9", got)
	}
}

// askAndAnswer are two streams, each with two attributes that the key takes, then an id and its date.
func askAndAnswer(asks, answers string) string {
	const clause = ", id string, ts timestamp)\n  time ts watermark bounded 1 min idle after 1 min;\n"
	return "stream Asks (" + asks + clause + "stream Answers (" + answers + clause
}

// inTwo is an event of one of the two: stream 0 is Asks and 1 is Answers.
func inTwo(stream int, min int64, id string, one, two event.Value) event.Event {
	return event.Event{StreamID: stream, Ts: minute(min),
		Values: []event.Value{one, two, textOf(id), {Kind: event.TTimestamp, T: minute(min)}}}
}

const askThenAnswer = "every a = Asks -> b = Answers"

// TestPatternKeysOfTwoStreams: an event of each stream finds its match by its own stream's key attributes, part by part
// in the order of the partition clause. In each log the answers that differ in one part have keys of their own.
func TestPatternKeysOfTwoStreams(t *testing.T) {
	t.Parallel()
	const ask, answer = 0, 1
	null := event.Value{Kind: event.TString, Null: true}
	for _, c := range []struct {
		name      string
		streams   string
		key       string
		log       []event.Event
		want      found
		keys      int
		keyErrors int
	}{
		// Asks has the callee first and the clause the caller. p asks q, under the key (p, q). The answers of r to p, of q
		// to r and of q to p have the keys (p, r), (r, q) and (p, q).
		{"parts in another order on each stream", askAndAnswer("callee string, caller string", "callee string, caller string"),
			"(caller, callee) of Asks, (callee, caller) of Answers", []event.Event{
				inTwo(ask, 0, "a1", textOf("q"), textOf("p")), inTwo(answer, 1, "b1", textOf("p"), textOf("r")),
				inTwo(answer, 2, "b2", textOf("r"), textOf("q")), inTwo(answer, 3, "b3", textOf("p"), textOf("q")),
			}, found{first: "a1", last: "b3", at: 3 * matchMinute}, 3, 0},
		{"parts of two types", askAndAnswer("agent string, attempt int", "agent string, attempt int"),
			"(agent, attempt) of Asks, (agent, attempt) of Answers", []event.Event{
				inTwo(ask, 0, "a1", textOf("x"), numberOf(1)), inTwo(answer, 1, "b1", textOf("x"), numberOf(2)),
				inTwo(answer, 2, "b2", textOf("x"), numberOf(1)),
			}, found{first: "a1", last: "b2", at: 2 * matchMinute}, 2, 0},
		// The router keeps an event with a null part from the rule, so the open match does not see b1.
		{"a part that may be null on one stream", askAndAnswer("agent string, host string", "agent string, host string optional"),
			"(agent, host) of Asks, (agent, host) of Answers", []event.Event{
				inTwo(ask, 0, "a1", textOf("x"), textOf("h")), inTwo(answer, 1, "b1", textOf("x"), null),
				inTwo(answer, 2, "b2", textOf("x"), textOf("h")),
			}, found{first: "a1", last: "b2", at: 2 * matchMinute}, 1, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			x := startPair(t, pairText{streams: c.streams, key: c.key, chain: askThenAnswer, share: "1"})
			x.arrive(c.log...)
			x.clockTo(minute(4))
			x.assertFound(c.want)
			x.assertCounts(Stats{MatchesHigh: 1}, partition.Stats{})
			if x.part.Len() != c.keys || x.keyErrors != c.keyErrors {
				t.Errorf("%d keys and %d key errors, want %d and %d", x.part.Len(), x.keyErrors, c.keys, c.keyErrors)
			}
		})
	}
}

// TestPatternBodyIsolation: two bodies of one rule, each on its own shard and both with a key x.
func TestPatternBodyIsolation(t *testing.T) {
	t.Parallel()
	t.Run("in turn", shardsInTurn)
	t.Run("at the same time", shardsAtOnce)
}

// shardsInTurn hands the two shards one event each, turn by turn. b1 comes to both at the same date, and only one of
// them watches it. The second shard's last alert cannot be made, which the first does not count.
func shardsInTurn(t *testing.T) {
	t.Parallel()
	r := pairOf(t, pairText{chain: aThenB})
	one, other := startShard(t, r), startShard(t, r)
	one.watch("b1")
	oneLog := inOrder(inS{min: 0, id: "a1"}, inS{min: 1, id: "c1"}, inS{min: 2, id: "b1"}, inS{min: 3, id: "a2"}, inS{min: 4, id: "b2"})
	otherLog := inOrder(inS{min: 0, id: "c2"}, inS{min: 1, id: "a3"}, inS{min: 2, id: "b1"}, inS{min: 3, id: "a4", zeroM: true}, inS{min: 4, id: "b3"})
	for i := range oneLog {
		one.arrive(oneLog[i])
		other.arrive(otherLog[i])
	}
	one.clockTo(minute(5))
	other.clockTo(minute(5))
	one.assertFound(found{first: "a1", last: "b1", at: 2 * matchMinute, known: true}, found{first: "a2", last: "b2", at: 4 * matchMinute})
	other.assertFound(found{first: "a3", last: "b1", at: 2 * matchMinute})
	one.assertCounts(Stats{MatchesHigh: 1}, partition.Stats{})
	other.assertCounts(Stats{FailedOutputs: 1, MatchesHigh: 1}, partition.Stats{})
}

// shardsAtOnce runs the two shards in goroutines of their own, as a deployment does. Under the race detector, whatever
// the bodies share is reported, also what an expression keeps deep inside from one evaluation to the next.
func shardsAtOnce(t *testing.T) {
	t.Parallel()
	const pairs = 50
	r := pairOf(t, pairText{chain: aThenBIfN})
	shards := []*shardRun{startShard(t, r), startShard(t, r)}
	want := make([][]found, len(shards))
	var running sync.WaitGroup
	for i, x := range shards {
		var log []event.Event
		for n := range int64(pairs) {
			f := found{first: fmt.Sprintf("a%d of %d", n, i), last: fmt.Sprintf("b%d of %d", n, i), at: (2*n + 1) * matchMinute}
			want[i] = append(want[i], f)
			log = append(log, inOrder(inS{min: 2 * n, id: f.first}, inS{min: 2*n + 1, id: f.last})...)
		}
		running.Go(func() {
			x.arrive(log...)
			x.clockTo(minute(2 * pairs))
		})
	}
	running.Wait()
	for i, x := range shards {
		x.assertFound(want[i]...)
		x.assertCounts(Stats{MatchesHigh: 1}, partition.Stats{})
	}
}

// TestPatternReadsTheTablesOfTheArrival: an event waits for its date in the rule's clock, and the tables may change
// meanwhile. Conditions and alerts read them as they were when the event arrived.
func TestPatternReadsTheTablesOfTheArrival(t *testing.T) {
	t.Parallel()
	const chain = "every a = S[kind == 'a' and id in Watched] -> b = S[kind == 'b']"
	t.Run("a condition and an alert", func(t *testing.T) {
		t.Parallel()
		x := startPair(t, pairText{chain: chain})
		x.watch("a1", "b1")
		for _, e := range inOrder(inS{min: 0, id: "a1"}, inS{min: 1, id: "a2"}, inS{min: 2, id: "b1"}) {
			x.offer(e)
		}
		x.watch("a2")
		x.clockTo(minute(3))
		before := found{first: "a1", last: "b1", at: 2 * matchMinute, known: true}
		x.assertFound(before)
		x.assertCounts(Stats{MatchesHigh: 1}, partition.Stats{})
		// The same ids once more, after the change.
		x.arrive(inOrder(inS{min: 4, id: "a1"}, inS{min: 5, id: "a2"}, inS{min: 6, id: "b1"})...)
		x.clockTo(minute(7))
		x.assertFound(before, found{first: "a2", last: "b1", at: 6 * matchMinute})
	})
	t.Run("the second alert of an event", func(t *testing.T) {
		t.Parallel()
		x := startPair(t, pairText{chain: chain})
		x.watch("a1", "a2", "b1")
		for _, e := range inOrder(inS{min: 0, id: "a1", zeroM: true}, inS{min: 1, id: "a2"}, inS{min: 2, id: "b1"}) {
			x.offer(e)
		}
		x.watch()
		x.clockTo(minute(3))
		x.assertFound(found{first: "a2", last: "b1", at: 2 * matchMinute, known: true})
		x.assertCounts(Stats{FailedOutputs: 1, MatchesHigh: 2}, partition.Stats{})
	})
}

// TestPatternDiscardReachesTheProgram: a match is open through the last instant of its time and gone after it, although
// no event of the key says so. An event that comes later finds nothing to complete and no match past its limit.
func TestPatternDiscardReachesTheProgram(t *testing.T) {
	t.Parallel()
	x := startPair(t, pairText{chain: aThenB})
	x.arrive(inS{min: 0, id: "a1"}.event())
	x.clockTo(minute(5))
	if got := x.open("x"); !slices.Equal(got, []string{"a1"}) {
		t.Errorf("at its last instant the open matches are those of %v, want that of a1", got)
	}
	x.clockTo(minute(5) + 1)
	if got := x.open("x"); got != nil || x.key("x").Op == nil {
		t.Errorf("after its time the open matches are those of %v and the key's state is %v; want none, in a state", got, x.key("x").Op)
	}
	x.arrive(inS{min: 6, id: "b1"}.event())
	x.clockTo(minute(7))
	x.assertFound()
	x.assertCounts(Stats{MatchesHigh: 1}, partition.Stats{})
}

// parts is the state of key x, part by part.
func (x *shardRun) parts() []string {
	x.t.Helper()
	in := x.key("x")
	if in == nil || in.Op == nil {
		x.t.Fatal("key x has no state")
	}
	var out []string
	in.Op.Walk(func(component, key string, state any) {
		out = append(out, fmt.Sprintf("%s/%s=%+v", component, key, state))
	})
	return out
}

// TestPatternEventThatNoStepTakes: such an event changes neither the state of its key nor a count.
func TestPatternEventThatNoStepTakes(t *testing.T) {
	t.Parallel()
	t.Run("the conditions refuse it", func(t *testing.T) {
		t.Parallel()
		x := startPair(t, pairText{chain: aThenB, limit: tenMinutes})
		x.arrive(inOrder(inS{min: 0, id: "a1"}, inS{min: 1, id: "b1"}, inS{min: 2, id: "a2"}, inS{min: 3, id: "c1"})...)
		before := x.parts()
		if got := x.open("x"); !slices.Equal(got, []string{"a2"}) || len(before) != 3 {
			t.Fatalf("the key has the open matches of %v and the parts %v; want that of a2, the next number and the mark", got, before)
		}
		x.clockTo(minute(4))
		if in := x.key("x"); in.LastActivity != minute(3) {
			t.Fatalf("the key's last event is that at %s, want c1's", minutesOf(in.LastActivity))
		}
		if got := x.parts(); !slices.Equal(got, before) {
			t.Errorf("after c1 the key has the parts\n%v\nwant those before it,\n%v", got, before)
		}
		x.assertCounts(Stats{MatchesHigh: 1}, partition.Stats{})
	})
	t.Run("no step waits for its stream", func(t *testing.T) {
		t.Parallel()
		x := startPair(t, pairText{streams: askAndAnswer("agent string, host string", "agent string, host string"),
			key: "agent of Asks, agent of Answers", chain: askThenAnswer, share: "1"})
		x.arrive(inTwo(1, 0, "b1", textOf("x"), textOf("h")))
		x.clockTo(minute(1))
		if got := x.parts(); !slices.Equal(got, []string{"spawn/=1"}) {
			t.Errorf("after b1 the key has the parts %v, want the number of its first match alone", got)
		}
		x.assertCounts(Stats{}, partition.Stats{})
	})
}

// TestPatternNullConditionIsANo: a condition that gives null takes no event, neither for the first step nor for a later
// one, and is no failure. Only a condition that is an optional value itself can give one: a comparison or an `and` over a
// null is false.
func TestPatternNullConditionIsANo(t *testing.T) {
	t.Parallel()
	x := startPair(t, pairText{chain: "every a = S[ok] -> b = S[ok]"})
	x.arrive(inOrder(inS{min: 0, id: "a1"}, inS{min: 1, id: "a2", ok: "yes"}, inS{min: 2, id: "b1"}, inS{min: 3, id: "b2", ok: "no"},
		inS{min: 4, id: "b3", ok: "yes"})...)
	x.clockTo(minute(5))
	x.assertFound(found{first: "a2", last: "b3", at: 4 * matchMinute})
	x.assertCounts(Stats{MatchesHigh: 1}, partition.Stats{})
}

// TestPatternEventThatNoStepTakesAllocatesNothing: most events are no step of anything, so what they cost is what a rule
// costs. Not parallel: AllocsPerRun measures the whole process.
func TestPatternEventThatNoStepTakesAllocatesNothing(t *testing.T) {
	refused := startPair(t, pairText{chain: "every a = S[kind == 'a'] -> b = S[kind == 'b' and k == a.k and id in Watched]"})
	refused.arrive(inS{min: 0, id: "a1"}.event())
	unread := startPair(t, pairText{streams: askAndAnswer("agent string, host string", "agent string, host string"),
		key: "agent of Asks, agent of Answers", chain: askThenAnswer, share: "1"})
	unread.arrive(inTwo(1, 0, "b1", textOf("x"), textOf("h")))
	for _, c := range []struct {
		name string
		x    *shardRun
		e    event.Event
		open []string
	}{
		{"refused by the conditions of both steps", refused, inS{min: 1, id: "b1"}.event(), []string{"a1"}},
		{"of a stream that no step waits for", unread, inTwo(1, 1, "b2", textOf("x"), textOf("h")), nil},
	} {
		c.x.clockTo(minute(1))
		c.e.Tables = c.x.tables.Snapshot()
		in, before := c.x.key("x"), c.x.body.Stats()
		if got := testing.AllocsPerRun(200, func() { c.x.body.OnEvent(in, c.e) }); got != 0 {
			t.Errorf("an event %s: %v allocations, want none", c.name, got)
		}
		if got := c.x.open("x"); !slices.Equal(got, c.open) || c.x.body.Stats() != before || len(c.x.out) != 0 {
			t.Errorf("an event %s: the open matches of %v, the counts %+v and the alerts %+v; want %v, %+v and none", c.name, got,
				c.x.body.Stats(), c.x.out, c.open, before)
		}
	}
}
