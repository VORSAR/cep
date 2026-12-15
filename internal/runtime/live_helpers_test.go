package runtime_test

// A live runtime over one program's app, started by startCounting with its outputs kept for the test, and the accessors
// of its counters and ids: copies of the playback tests' helpers of the same names.

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/runtime"
)

// runOutputs is one run's outputs and its counters.
type runOutputs struct {
	outs  map[int][]string // per derived stream id: outputs in emission order, each as the run keeps it
	stats runtime.Stats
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

// liveRun is one live runtime over p with one app.
type liveRun struct {
	t      testing.TB
	p      *plan.App
	r      *runtime.Runtime
	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.Mutex
	res    runOutputs
}

// startCounting starts p live on shards shards with now as Config.Now, no ticker and no recorder; every derived stream
// gets a sink that keeps each output as keep writes it, and fails the test on one that does not conform to its stream
// (conforms). The runtime closes at the test's end.
func startCounting(t testing.TB, p *plan.App, shards int, now func() int64, keep func(event.Schema, event.Event) string) *liveRun {
	t.Helper()
	l := &liveRun{t: t, p: p, res: runOutputs{outs: map[int][]string{}}}
	var sinks []runtime.SinkBinding
	for i, st := range p.Streams {
		if !st.Derived {
			continue
		}
		sinks = append(sinks, runtime.SinkBinding{Stream: i, Sink: func(e event.Event) error {
			line := "" // an output that does not conform counts, unread: keep may index past its values
			if err := conforms(st.Schema, e); err != nil {
				t.Errorf("output %v: %v", e, err)
			} else {
				line = keep(st.Schema, e)
			}
			l.mu.Lock()
			l.res.outs[e.StreamID] = append(l.res.outs[e.StreamID], line)
			l.mu.Unlock()
			return nil
		}})
	}
	r, err := runtime.Start(runtime.Config{Shards: shards, Now: now, TickEvery: 0}, []runtime.App{runtime.FromPlan(p, nil, sinks)})
	if err != nil {
		t.Fatalf("runtime.Start (shards %d): %v", shards, err)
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

// conforms is nil when e carries one value per attribute of s, each of its declared type (a null keeps its type), and
// every timestamp in it, e's own included, is an instant RFC 3339 can write: the years 0000 to 9999.
func conforms(s event.Schema, e event.Event) error {
	if len(e.Values) != s.NumAttrs() {
		return fmt.Errorf("stream %q: %d values for %d attributes", s.Stream(), len(e.Values), s.NumAttrs())
	}
	for i, v := range e.Values {
		a := s.Attr(i)
		if v.Kind != a.Type {
			return fmt.Errorf("stream %q: attribute %q holds a %v value; it is declared %v", s.Stream(), a.Name, v.Kind, a.Type)
		}
		if v.Kind == event.TTimestamp && !v.Null && !event.TimestampInRange(v.T) {
			return fmt.Errorf("stream %q: attribute %q holds %d ms, outside the years 0000 to 9999", s.Stream(), a.Name, v.T)
		}
	}
	if !event.TimestampInRange(e.Ts) {
		return fmt.Errorf("stream %q: Ts %d ms, outside the years 0000 to 9999", s.Stream(), e.Ts)
	}
	return nil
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

// zeroWidthSpaceEscape is U+200B ZERO WIDTH SPACE, a format character (SEMANTICS §5.1 stage 1's class): its payload form is the
// JSON escape, so the source holds no invisible byte.
const zeroWidthSpaceEscape = `\u200b`
