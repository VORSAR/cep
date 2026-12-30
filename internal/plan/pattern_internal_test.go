package plan

// A pattern rule with its parts at work together: patternRule builds it from its text, partition.Rule and the rule's
// clock hand it its events and discards, its program matches with the compiled conditions, and its body makes the
// alerts. Every expected value is worked out by hand from the log beside it. Times are minutes after boT0.

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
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
)

// pairOf builds rule Pair as Build will once it accepts patterns.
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
		if strings.Count(ev, `"id":`) != 2 || strings.Index(ev, `"id":"`+f.first+`"`) < 0 ||
			strings.Index(ev, `"id":"`+f.last+`"`) < strings.Index(ev, `"id":"`+f.first+`"`) {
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
	return fmt.Sprintf("%.5g min", float64(ms-boT0)/float64(matchMinute))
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
	ok      string // yes, no, or empty: null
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
		{Kind: event.TBool, B: s.ok == "yes", Null: s.ok == ""}, {Kind: event.TTimestamp, T: ts}}}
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
