package runtime

// A record's arrival stamp is the time it was handed to the engine, however long the router then takes to reach it. The
// router stands still here behind another app's held sink, on an injected clock, while its intake fills. Internal: only
// the intake's length says that an Add waits in it, and only its items say what enqueue stamped.

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
)

// startPlus is the instant s seconds after the tests' start.
func startPlus(s int64) int64 { return fixedStartMs + s*1000 }

// afterStart is ts in whole seconds after the tests' start.
func afterStart(ts int64) int64 { return (ts - fixedStartMs) / 1000 }

// releaseLog is a body that keeps the date of each event its rule's clock releases, in order.
type releaseLog struct {
	partition.TimerFree
	mu   sync.Mutex
	secs []int64
}

func (b *releaseLog) NewState(*partition.Instance) partition.OpState { return cgState{} }
func (b *releaseLog) OnEvent(_ *partition.Instance, e event.Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.secs = append(b.secs, afterStart(e.Ts))
}

func (b *releaseLog) released() []int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.secs)
}

// thriceBody emits each event three times: one output more than a held sink and its queue of one take.
type thriceBody struct{ cgPass }

func (b *thriceBody) OnEvent(in *partition.Instance, e event.Event) {
	for range 3 {
		b.cgPass.OnEvent(in, e)
	}
}

// stampRecorder keeps each record's kind and stamp, and an event's own time.
type stampRecorder struct {
	acceptingRecorder
	mu    sync.Mutex
	lines []string
}

func (s *stampRecorder) add(format string, stamps ...any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = append(s.lines, fmt.Sprintf(format, stamps...))
	return nil
}

func (s *stampRecorder) log() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.lines)
}

func (s *stampRecorder) Header(start int64) error { return s.add("header %d", afterStart(start)) }
func (s *stampRecorder) Event(e *event.Event, arrival int64, _ []byte) error {
	return s.add("event of %d at %d", afterStart(e.Ts), afterStart(arrival))
}
func (s *stampRecorder) Rejected(_ int, arrival int64, _ *event.DecodeError) error {
	return s.add("rejected at %d", afterStart(arrival))
}
func (s *stampRecorder) Tick(now int64) error { return s.add("tick at %d", afterStart(now)) }

// The watched app's source streams: its rule's own, with an event time, and one stamped on arrival.
const (
	streamS     = 0
	streamOther = 2
)

// stalledRouter is a live runtime on one shard whose router waits for the held app's sink and takes nothing from its
// intake until let. The watched app's rule has a clock: its body sees an event once that clock has passed it. Both
// source streams of that app are 2 minutes out of order and idle after 1 minute.
type stalledRouter struct {
	r             *Runtime
	now           atomic.Int64
	held, watched AppID
	body          *releaseLog
	rec           *stampRecorder
	let           func()
}

// newStalledRouter is stallRouter without a ticker; intake is the intake's length.
func newStalledRouter(t *testing.T, ctx context.Context, intake int, inputs ...int) *stalledRouter {
	t.Helper()
	return stallRouter(t, ctx, intake, 0, inputs...)
}

// stallRouter starts both apps at 0 s, hands the watched one an event of 125 s at 125 s, then stalls the router. inputs
// are the streams the watched rule reads; intake is the intake's length, tickEvery the engine's own ticker's interval.
func stallRouter(t *testing.T, ctx context.Context, intake int, tickEvery time.Duration, inputs ...int) *stalledRouter {
	t.Helper()
	sink := newHeldSink()
	w := &stalledRouter{body: &releaseLog{}, rec: &stampRecorder{}, let: sink.let}
	w.now.Store(startPlus(0))
	r, err := New(Config{Shards: 1, Intake: intake, SinkQueue: 1, TickEvery: tickEvery, Now: w.now.Load})
	if err != nil {
		t.Fatal(err)
	}
	w.r = r
	t.Cleanup(func() {
		sink.let()
		closeOrFail(t, r)
	})
	held := passThroughApp(t, sink.sink)
	held.Rules[0].NewBody = func(emit Emit) partition.Body { return &thriceBody{cgPass{emit: emit}} }
	w.held = addAndActivate(t, ctx, r, held)

	app := passThroughApp(t, func(event.Event) error { return nil })
	other, err := event.NewSchema("other", []event.Attr{{Name: "k", Type: event.TString}, {Name: "ts", Type: event.TTimestamp}},
		event.ArrivalTime)
	if err != nil {
		t.Fatal(err)
	}
	const minute = 60_000
	app.Streams[streamS].Delay, app.Streams[streamS].IdleAfter = 2*minute, minute
	app.Streams = append(app.Streams, clock.StreamSpec{Name: "other", Delay: 2 * minute, IdleAfter: minute})
	app.Schemas = append(app.Schemas, other)
	app.Rules[0].Inputs, app.Rules[0].OnArrival = inputs, false
	app.Rules[0].NewBody = func(Emit) partition.Body { return w.body }
	app.Sinks, app.Recorder = nil, w.rec
	w.watched = addAndActivate(t, ctx, r, app)

	w.now.Store(startPlus(125))
	w.send(t, ctx, w.watched, streamS, 125)
	// The three outputs of one event reach the router in one handoff: the sink holds the first, the second fills its
	// queue, and the router waits with the third. Once the sink has the first, the router reads no more of its intake.
	w.send(t, ctx, w.held, streamS, 125)
	waitOrFail(t, ctx, sink.entered, "the held app's sink was never called")
	return w
}

// send hands app an event of stream dated sec seconds after the start.
func (w *stalledRouter) send(t *testing.T, ctx context.Context, app AppID, stream int, sec int64) {
	t.Helper()
	ev := sourceEvent(int(sec) * 1000)
	ev.StreamID = stream
	if err := w.r.Send(ctx, app, ev); err != nil {
		t.Fatalf("Send(app %d, stream %d, %d s): %v", app, stream, sec, err)
	}
}

func (w *stalledRouter) tick(t *testing.T, ctx context.Context, sec int64) {
	t.Helper()
	if err := w.r.Tick(ctx, startPlus(sec)); err != nil {
		t.Fatalf("Tick(%d s): %v", sec, err)
	}
}

// add adds an app on its own goroutine, since Add returns only once the router has installed it, and waits until the
// Add is in the intake, behind the queued items there. started gives, once the router goes on, the new app's start.
func (w *stalledRouter) add(t *testing.T, ctx context.Context) (started func() int64) {
	t.Helper()
	type added struct {
		id  AppID
		err error
	}
	app, done, queued := passThroughApp(t, func(event.Event) error { return nil }), make(chan added, 1), len(w.r.intake)
	go func() {
		id, err := w.r.Add(ctx, app)
		done <- added{id, err}
	}()
	if !pollUntil(ctx, func() bool { return len(w.r.intake) == queued+1 }) {
		t.Fatal("the Add never reached the intake: the ceiling")
	}
	return func() int64 {
		select {
		case a := <-done:
			if a.err != nil {
				t.Fatalf("Add: %v", a.err)
			}
			return afterStart(w.r.appList()[a.id].start)
		case <-ctx.Done():
			t.Fatal("Add never returned: the ceiling")
			return 0
		}
	}
}

// drained drains the watched app and gives its counters: its stream s's and its rule's.
func (w *stalledRouter) drained(t *testing.T, ctx context.Context) (StreamStats, RuleStats) {
	t.Helper()
	if _, err := w.r.Drain(ctx, w.watched); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	st, err := w.r.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	return st.Streams[w.watched][streamS], st.Rules[w.watched][0]
}

// The router stands still from 125 s to 305 s, longer than the stream's bound. Its intake holds a record that does not
// move stream s, a tick of 126 s, an event of 126 s and one of 127 s, each handed in on time. The stream's source was
// never silent, so the tick finds it awake, both events reach the rule, and the recording holds the times of handing in.
func TestAStalledRouterMakesNoEventLate(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		harmless func(t *testing.T, ctx context.Context, w *stalledRouter) (started func() int64)
		recorded []string // of the harmless record, in the watched app's recording
		released []int64  // of the harmless record, by the watched rule
	}{
		"an event one second out of order": {
			harmless: func(t *testing.T, ctx context.Context, w *stalledRouter) func() int64 {
				w.send(t, ctx, w.watched, streamS, 124)
				return nil
			},
			recorded: []string{"event of 124 at 126"}, released: []int64{124},
		},
		"another stream's event": {
			harmless: func(t *testing.T, ctx context.Context, w *stalledRouter) func() int64 {
				w.send(t, ctx, w.watched, streamOther, 0)
				return nil
			},
			recorded: []string{"event of 126 at 126"},
		},
		"another app's event": {
			harmless: func(t *testing.T, ctx context.Context, w *stalledRouter) func() int64 {
				w.send(t, ctx, w.held, streamS, 126)
				return nil
			},
		},
		"a payload that fails its schema": {
			harmless: func(t *testing.T, ctx context.Context, w *stalledRouter) func() int64 {
				if err := w.r.SendPayload(ctx, w.watched, streamS, []byte(`{"k":1}`)); err != nil {
					t.Fatalf("SendPayload: %v", err)
				}
				return nil
			},
			recorded: []string{"rejected at 126"},
		},
		"an event dated too far ahead": {
			harmless: func(t *testing.T, ctx context.Context, w *stalledRouter) func() int64 {
				w.send(t, ctx, w.watched, streamS, 126+3601)
				return nil
			},
			recorded: []string{"rejected at 126"},
		},
		"an app being added": {
			harmless: func(t *testing.T, ctx context.Context, w *stalledRouter) func() int64 { return w.add(t, ctx) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := ceilingCtx(t)
			w := newStalledRouter(t, ctx, 8, streamS)
			w.now.Store(startPlus(126))
			started := c.harmless(t, ctx, w)
			w.tick(t, ctx, 126)
			w.send(t, ctx, w.watched, streamS, 126)
			w.now.Store(startPlus(127))
			w.send(t, ctx, w.watched, streamS, 127)
			w.now.Store(startPlus(305))
			w.let()
			if started != nil {
				if got := started(); got != 126 {
					t.Errorf("the added app starts at %d s; want 126, when its Add was called", got)
				}
			}
			stream, rule := w.drained(t, ctx)
			if stream.Late != 0 || rule.ConstructLate != 0 {
				t.Errorf("Late %d, ConstructLate %d; want 0 and 0: every event was handed in on time", stream.Late,
					rule.ConstructLate)
			}
			if got, want := w.body.released(), append(slices.Clone(c.released), 125, 126, 127); !slices.Equal(got, want) {
				t.Errorf("the rule saw the events of %v s; want %v", got, want)
			}
			want := slices.Concat([]string{"header 0", "event of 125 at 125"}, c.recorded,
				[]string{"tick at 126", "event of 126 at 126", "event of 127 at 127"})
			if got := w.rec.log(); !slices.Equal(got, want) {
				t.Errorf("the recording holds %q; want %q", got, want)
			}
		})
	}
}

// Three events of a stream stamped on arrival wait for the router: two in the intake, and one whose sender waits for room
// in it. Each is dated with the time its Send was called, whatever date its caller set, and with no time the router read.
func TestAWaitingEventKeepsTheTimeItWasHandedInAt(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	w := newStalledRouter(t, ctx, 2, streamS)
	for _, sec := range []int64{126, 127} {
		w.now.Store(startPlus(sec))
		w.send(t, ctx, w.watched, streamOther, 0)
	}
	w.now.Store(startPlus(128))
	self, sent := make(chan string, 1), make(chan error, 1)
	go func() {
		ev := sourceEvent(0)
		ev.StreamID = streamOther
		self <- rsSelfID()
		sent <- w.r.Send(ctx, w.watched, ev)
	}()
	sender := <-self
	if !pollUntil(ctx, func() bool { return isParkedInSelect(sender, "enqueue") }) {
		t.Fatal("the third sender never waited for room in the intake: the ceiling")
	}
	w.now.Store(startPlus(305))
	w.let()
	if err := receiveOrFail(t, ctx, sent, "the waiting Send"); err != nil {
		t.Fatalf("the waiting Send: %v", err)
	}
	w.drained(t, ctx)
	want := []string{"header 0", "event of 125 at 125", "event of 126 at 126", "event of 127 at 127", "event of 128 at 128"}
	if got := w.rec.log(); !slices.Equal(got, want) {
		t.Errorf("the recording holds %q; want %q", got, want)
	}
}

// A clock set back a minute lowers no stamp: what is handed in after it carries the last stamp, an event, a rejected
// input, a tick and an added app alike.
func TestAStampNeverFallsWhenTheClockIsSetBack(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	w := newStalledRouter(t, ctx, 8, streamS)
	w.now.Store(startPlus(65))
	w.send(t, ctx, w.watched, streamOther, 0)
	if err := w.r.SendPayload(ctx, w.watched, streamS, []byte(`{"k":1}`)); err != nil {
		t.Fatalf("SendPayload: %v", err)
	}
	w.tick(t, ctx, 65)
	started := w.add(t, ctx)
	w.let()
	if got := started(); got != 125 {
		t.Errorf("the app added after the clock was set back starts at %d s; want 125, the last stamp", got)
	}
	w.drained(t, ctx)
	want := []string{"header 0", "event of 125 at 125", "event of 125 at 125", "rejected at 125", "tick at 125"}
	if got := w.rec.log(); !slices.Equal(got, want) {
		t.Errorf("the recording holds %q; want %q", got, want)
	}
}

// A rule reads a busy stream and one that never sends. Each second from 126 s to 305 s an event of the busy one and a
// tick are handed in, and all of them wait. The ticks that waited still count: the last one puts the quiet stream at
// 305 s less its bound of 2 minutes, so before the drain the rule has every event dated before 185 s.
func TestATickThatWaitedMovesAQuietStream(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	w := newStalledRouter(t, ctx, 1024, streamS, streamOther)
	var want []int64
	for sec := int64(125); sec < 185; sec++ {
		want = append(want, sec)
	}
	for sec := int64(126); sec <= 305; sec++ {
		w.now.Store(startPlus(sec))
		w.send(t, ctx, w.watched, streamS, sec)
		w.tick(t, ctx, sec)
	}
	w.let()
	if _, err := w.r.Stats(ctx); err != nil { // the router and the shard have worked off every item before it
		t.Fatalf("Stats: %v", err)
	}
	if got := w.body.released(); !slices.Equal(got, want) {
		t.Errorf("the rule saw the events of %v s; want %v", got, want)
	}
}

// enqueue stamps the items that arrive from outside and an app being added, reading the clock once for each; a tick
// brings its own time, and the rest have none, so no clock is read for them. A kind this list does not name is stamped:
// a stamp nobody reads costs a clock read, a stamp nobody gave would make the item as old as the last one before it.
func TestEnqueueStampsEachItemThatArrives(t *testing.T) {
	t.Parallel()
	const own = 7 // the time an item brings
	stamped := map[itemKind]bool{iEvent: true, iReject: true, iAdd: true, iActivate + 1: true}
	for kind := iEvent; kind <= iActivate+1; kind++ {
		reads := int64(0)
		r, err := build(Config{Shards: 1, Intake: 1, Now: func() int64 { reads++; return fixedStartMs }}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.enqueue(ceilingCtx(t), item{kind: kind, now: own}); err != nil {
			t.Fatalf("kind %d: %v", kind, err)
		}
		wantNow, wantReads := int64(own), int64(0)
		if stamped[kind] {
			wantNow, wantReads = fixedStartMs, 1
		}
		if it := <-r.intake; it.now != wantNow || reads != wantReads {
			t.Errorf("kind %d: stamp %d after %d clock reads; want %d after %d", kind, it.now, reads, wantNow, wantReads)
		}
	}
}
