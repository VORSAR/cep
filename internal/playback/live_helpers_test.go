package playback_test

// The live-run and replay harness: a program's text goes parse → validate.Check → plan.Build (buildProgram),
// then runs live (runtime.Start with a fake Config.Now and a sink on every derived stream, fed through Send and
// SendPayload) or replayed (a log through NewDriverWithOutputs). Each output is rendered in its AppendEvent form, so two
// runs compare byte for byte. Multi-part keys are written only as program text: no test here builds plan.Rule's or
// partition's key fields by hand. Prefix: q2.

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/playback"
	"github.com/vorsar/cep/internal/runtime"
	"github.com/vorsar/cep/internal/table"
)

// runOutputs is one run's outputs and its counters.
type runOutputs struct {
	outs  map[int][]string // per derived stream id: outputs in emission order, each in its AppendEvent form
	stats runtime.Stats
}

// renderOutput is e's AppendEvent line under its stream's schema.
func renderOutput(t testing.TB, p *plan.App, e event.Event) string {
	t.Helper()
	b, err := playback.AppendEvent(nil, p.Streams[e.StreamID].Schema, e)
	if err != nil {
		t.Errorf("AppendEvent(%v): %v", e, err)
		return fmt.Sprintf("<unencodable %v>", e)
	}
	return string(b)
}

// streamIndex is the id of p's stream named name.
func streamIndex(t testing.TB, p *plan.App, name string) int {
	t.Helper()
	for i, s := range p.Streams {
		if s.Schema.Stream() == name {
			return i
		}
	}
	t.Fatalf("no stream %q in the program", name)
	return -1
}

// steppingClock is a fake Config.Now: from start, step ms per read; it keeps every value it handed out.
type steppingClock struct {
	mu         sync.Mutex
	next, step int64
	seen       []int64
}

func newSteppingClock(start, step int64) *steppingClock {
	return &steppingClock{next: start, step: step}
}

// pastEveryDate is where a live run's steppingClock starts when its events are dated minutes after ldT0: an hour past
// ldT0, later than all of them. Each event then arrives after its own date and takes its stream's time to that date; on
// a clock behind the dates, that time would lag the events, so fewer of them would be late and keys would expire later.
var pastEveryDate = ldT0 + 60*ldMin

func (c *steppingClock) now() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.next
	c.next += c.step
	c.seen = append(c.seen, v)
	return v
}

func (c *steppingClock) handedOut() []int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.seen)
}

// stampQueueClock is a Config.Now that hands out a recording's stamps in order: the header's start, then each event's
// arrival. The runtime reads the clock once at Start and once per event, so misread names every other read.
type stampQueueClock struct {
	mu     sync.Mutex
	stamps []int64
	extra  int // reads after the last stamp
}

func newStampQueueClock(recs []playback.Record) *stampQueueClock {
	c := &stampQueueClock{}
	for _, rec := range recs {
		switch rec.Kind {
		case playback.RecHeader:
			c.stamps = append(c.stamps, rec.Time)
		case playback.RecEvent:
			c.stamps = append(c.stamps, rec.Arrival)
		}
	}
	return c
}

func (c *stampQueueClock) now() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.stamps) == 0 {
		c.extra++
		return ldT0
	}
	v := c.stamps[0]
	c.stamps = c.stamps[1:]
	return v
}

// misread is nil when the clock was read exactly once per stamp.
func (c *stampQueueClock) misread() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.extra > 0 {
		return fmt.Errorf("Config.Now read %d times beyond once at Start and once per event", c.extra)
	}
	if len(c.stamps) != 0 {
		return fmt.Errorf("Config.Now read %d times short of once at Start and once per event", len(c.stamps))
	}
	return nil
}

// feedRecords gives app 0 of r each record of a log as its live call, in the log's order, and returns the result of the
// Drain its stop is (zero without one). The header is no call: Start reads it through Config.Now.
func feedRecords(ctx context.Context, r *runtime.Runtime, recs []playback.Record) (drained runtime.DrainResult, err error) {
	for _, rec := range recs {
		switch rec.Kind {
		case playback.RecEvent:
			err = r.Send(ctx, 0, rec.Event)
		case playback.RecTable:
			op := runtime.TablePut
			if rec.Op == playback.OpDelete {
				op = runtime.TableDelete
			}
			err = r.TableWrite(ctx, 0, rec.Table, op, [][]event.Value{rec.Row})
		case playback.RecTick:
			err = r.Tick(ctx, rec.Time)
		case playback.RecStop:
			drained, err = r.Drain(ctx, 0)
		}
		if err != nil {
			return drained, fmt.Errorf("line %d: %w (state: the live runtime accepting the record)", rec.Line, err)
		}
	}
	return drained, nil
}

// liveRun is one live runtime over p with one app.
type liveRun struct {
	t      testing.TB
	p      *plan.App
	r      *runtime.Runtime
	tables *table.Set // the app's tables, as the runtime writes them
	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.Mutex
	res    runOutputs
}

// startLive starts p live on shards shards with now as Config.Now (no ticker) and rec as the app's recorder (nil:
// none); every derived stream gets a sink. The runtime closes at the test's end.
func startLive(t testing.TB, p *plan.App, shards int, now func() int64, rec runtime.Recorder) *liveRun {
	t.Helper()
	l := &liveRun{t: t, p: p, tables: freshTables(t, p), res: runOutputs{outs: map[int][]string{}}}
	var sinks []runtime.SinkBinding
	for i, s := range p.Streams {
		if !s.Derived {
			continue
		}
		sinks = append(sinks, runtime.SinkBinding{Stream: i, Sink: func(e event.Event) error {
			line := renderOutput(t, p, e)
			l.mu.Lock()
			l.res.outs[e.StreamID] = append(l.res.outs[e.StreamID], line)
			l.mu.Unlock()
			return nil
		}})
	}
	app := runtime.FromPlan(p, l.tables, sinks)
	app.Recorder = rec
	r, err := runtime.Start(runtime.Config{Shards: shards, Now: now, TickEvery: 0}, []runtime.App{app})
	if err != nil {
		t.Fatalf("runtime.Start (shards %d, recorder %v): %v", shards, rec != nil, err)
	}
	l.r = r
	l.ctx, l.cancel = context.WithTimeout(context.Background(), 60*time.Second) // only breaks a hang
	t.Cleanup(func() {
		cctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := r.Close(cctx); err != nil {
			t.Errorf("Close: %v", err)
		}
		l.cancel()
	})
	return l
}

// payload hands one JSON payload of stream to SendPayload; an error to the caller fails the test (a payload that
// fails its schema is not one).
func (l *liveRun) payload(stream int, js string) {
	l.t.Helper()
	if err := l.r.SendPayload(l.ctx, 0, stream, []byte(js)); err != nil {
		l.t.Fatalf("SendPayload(stream %d, %s): %v", stream, js, err)
	}
}

// finish drains the app (every output through its sink), then takes the counters.
func (l *liveRun) finish() *runOutputs {
	l.t.Helper()
	if _, err := l.r.Drain(l.ctx, 0); err != nil {
		l.t.Fatalf("Drain: %v", err)
	}
	st, err := l.r.Stats(l.ctx)
	if err != nil {
		l.t.Fatalf("Stats: %v", err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	out := &runOutputs{outs: map[int][]string{}, stats: st}
	for k, v := range l.res.outs {
		out.outs[k] = slices.Clone(v)
	}
	return out
}

// replayWithOutputs replays log through NewDriverWithOutputs (End included): its outputs, and the driver's counters.
func replayWithOutputs(t testing.TB, p *plan.App, log string) *runOutputs {
	t.Helper()
	res := &runOutputs{outs: map[int][]string{}}
	d, err := playback.NewDriverWithOutputs(p, func(e event.Event) { res.outs[e.StreamID] = append(res.outs[e.StreamID], renderOutput(t, p, e)) })
	if err != nil {
		t.Fatalf("NewDriverWithOutputs: %v", err)
	}
	r := ldReader(t, playbackAppOf(p), log)
	for {
		rec, err := r.Next()
		if ldEOF(err) {
			break
		}
		if err != nil {
			t.Fatalf("replaying the log: %v\nlog:\n%s", err, log)
		}
		d.Step(rec)
	}
	d.End()
	res.stats = d.Stats()
	return res
}

// streamStatsOf is app 0's stream counters, guarded: the test fails instead of panicking on a short Stats.
func streamStatsOf(t testing.TB, st runtime.Stats, stream int) runtime.StreamStats {
	t.Helper()
	if len(st.Streams) == 0 || stream >= len(st.Streams[0]) {
		t.Fatalf("Stats.Streams %v has no app 0 stream %d", st.Streams, stream)
	}
	return st.Streams[0][stream]
}

// comparableRuleStats is app 0's rule counters, guarded.
func comparableRuleStats(t testing.TB, st runtime.Stats, rule int) runtime.RuleStats {
	t.Helper()
	if len(st.Rules) == 0 || rule >= len(st.Rules[0]) {
		t.Fatalf("Stats.Rules %v has no app 0 rule %d", st.Rules, rule)
	}
	rs := st.Rules[0][rule]
	rs.OutboxHigh = 0 // a capacity mark, per worker: left out of live-equals-replay
	return rs
}

// ruleIndex is the index of p's rule named name.
func ruleIndex(t testing.TB, p *plan.App, name string) int {
	t.Helper()
	for i, r := range p.Rules {
		if r.Name == name {
			return i
		}
	}
	t.Fatalf("no rule %q in the program", name)
	return -1
}

// outputsByKey groups one stream's outputs by their first n attributes (the tests' programs select the key parts
// first), keeping each key's order: per-key order is what live with several shards and replay share.
func outputsByKey(t testing.TB, p *plan.App, lines []string, n int) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, l := range lines {
		// AppendEvent sorts attribute names; the key is recovered from the line by the caller's key names instead.
		key := keyOfOutput(l, n)
		out[key] = append(out[key], l)
	}
	return out
}

// keyOfOutput is a line's grouping key: its "p1".."pn" attributes (the key projections the tests' programs name p1, p2,
// …), in order, each as its JSON, so a string and a number that read alike stay two keys.
func keyOfOutput(line string, n int) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = attrJSON(line, fmt.Sprintf("p%d", i+1))
	}
	return strings.Join(parts, "|")
}

// firstPerKeyDifference names the first difference between two runs' outputs, per stream and per key of n parts ("" if equal).
func firstPerKeyDifference(t testing.TB, p *plan.App, a, b *runOutputs, n int) string {
	t.Helper()
	streams := map[int]bool{}
	for k := range a.outs {
		streams[k] = true
	}
	for k := range b.outs {
		streams[k] = true
	}
	ids := make([]int, 0, len(streams))
	for k := range streams {
		ids = append(ids, k)
	}
	sort.Ints(ids)
	for _, s := range ids {
		ka, kb := outputsByKey(t, p, a.outs[s], n), outputsByKey(t, p, b.outs[s], n)
		keys := map[string]bool{}
		for k := range ka {
			keys[k] = true
		}
		for k := range kb {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			if !slices.Equal(ka[k], kb[k]) {
				return fmt.Sprintf("stream %d, key %s:\n  %v\nvs\n  %v", s, k, ka[k], kb[k])
			}
		}
	}
	return ""
}

// recordingHeaderLine is a recording's header line.
func recordingHeaderLine(start int64) string {
	return fmt.Sprintf(`{"recording":{"start":%q}}`, rfc3339Millis(start))
}

// lateRow is a row of StreamStats' Late counters.
func lateRow(ss []runtime.StreamStats) []int64 {
	out := make([]int64, len(ss))
	for i, s := range ss {
		out[i] = s.Late
	}
	return out
}

// zeroWidthSpaceEscape is U+200B ZERO WIDTH SPACE, a format character (SEMANTICS §5.1 stage 1's class): its payload form is the
// JSON escape, so the source holds no invisible byte.
const zeroWidthSpaceEscape = `\u200b`

// attrJSON is attribute name's value in an AppendEvent line as JSON, the bytes AppendEvent wrote; "<absent>" when the
// event has no such attribute, and "<not an event: …>" for a line that is not an event's JSON or writes a member twice.
// Neither is JSON, so neither equals a value.
func attrJSON(line, name string) string {
	var e struct {
		Attrs map[string]jsontext.Value `json:"attrs"`
	}
	if err := json.Unmarshal([]byte(line), &e); err != nil {
		return fmt.Sprintf("<not an event: %v>", err)
	}
	value, ok := e.Attrs[name]
	if !ok {
		return "<absent>"
	}
	return string(value)
}

// attrOf is attrJSON with a string value's own text in place of its JSON.
func attrOf(line, name string) string {
	value := attrJSON(line, name)
	var text string
	if strings.HasPrefix(value, `"`) && json.Unmarshal([]byte(value), &text) == nil {
		return text
	}
	return value
}
