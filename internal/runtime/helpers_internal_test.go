package runtime

// Shared helpers for internal/runtime's internal tests (package runtime): the helpers more than one of its test files
// uses.

import (
	"context"
	"errors"
	"fmt"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/table"
)

// raceCalls runs other on its own goroutine and mine on the test's, and returns other's error.
func raceCalls(t *testing.T, ctx context.Context, other, mine func() error) (otherErr, mineErr error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- other() }()
	mineErr = mine()
	return receiveOrFail(t, ctx, done, "the racing call"), mineErr
}

// addPassThroughApp adds a passThroughApp with a no-op sink.
func addPassThroughApp(t *testing.T, ctx context.Context, r *Runtime) AppID {
	t.Helper()
	id, err := r.Add(ctx, passThroughApp(t, func(event.Event) error { return nil }))
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	return id
}

// isRecorderIdle says the recorder goroutine a lifecycle call on goroutine creator started is parked in its select.
func isRecorderIdle(creator string) bool {
	for _, s := range rsStacks() {
		if strings.Contains(s, "internal/runtime.(*recQ).run(") &&
			strings.Contains(s, "created by github.com/vorsar/cep/internal/runtime.(*Runtime).") &&
			strings.Contains(s, " in goroutine "+creator+"\n") {
			return strings.Contains(strings.SplitN(s, "\n", 2)[0], "[select")
		}
	}
	return false
}

// gatedRecorder is a Recorder whose every call writes one line after the gate opens; the first call closes entered. It
// counts the lines written and the line count at its last Flush. It holds the records and lets Flush pass, where
// heldFlushRecorder does the opposite: a queue fills behind a held record, and Remove waits behind a held Flush.
type gatedRecorder struct {
	entered chan struct{}
	gate    chan struct{}
	enter   func() // closes entered, once
	let     func() // opens the gate, once

	mu        sync.Mutex
	lines     int
	flushedAt int // lines at the last Flush; -1: never flushed
}

func newGatedRecorder() *gatedRecorder {
	w := &gatedRecorder{entered: make(chan struct{}), gate: make(chan struct{}), flushedAt: -1}
	w.enter = sync.OnceFunc(func() { close(w.entered) })
	w.let = sync.OnceFunc(func() { close(w.gate) })
	return w
}

func (w *gatedRecorder) line() error {
	w.enter()
	<-w.gate
	w.mu.Lock()
	defer w.mu.Unlock()
	w.lines++
	return nil
}

func (w *gatedRecorder) Header(int64) error                            { return w.line() }
func (w *gatedRecorder) Event(*event.Event, int64, []byte) error       { return w.line() }
func (w *gatedRecorder) Rejected(int, int64, *event.DecodeError) error { return w.line() }
func (w *gatedRecorder) Tick(int64) error                              { return w.line() }
func (w *gatedRecorder) Table(int, TableOp, [][]event.Value) error     { return w.line() }
func (w *gatedRecorder) Stop() error                                   { return w.line() }
func (w *gatedRecorder) BatchEnd(int, string) error                    { return w.line() }

func (w *gatedRecorder) Flush() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.flushedAt = w.lines
	return nil
}

// written is the lines written and the line count at the last Flush.
func (w *gatedRecorder) written() (lines, flushedAt int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.lines, w.flushedAt
}

// overflowedRecording is a one-shard runtime with one app recording on w through a queue of 64, activated, its recorder
// held inside its first write (the header) so it writes nothing until the gate opens, and the queue filled past its
// 64 records so the recording has stopped — confirmed through Stats (the positive witness).
func overflowedRecording(t *testing.T, ctx context.Context) (*gatedRecorder, *Runtime, AppID) {
	t.Helper()
	w := newGatedRecorder()
	r, err := New(Config{Shards: 1, RecordQueue: 64, Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	app := passThroughApp(t, func(event.Event) error { return nil })
	app.Recorder = w
	id, err := r.Add(ctx, app)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := r.Activate(ctx, id); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	select {
	case <-w.entered:
	case <-ctx.Done():
		t.Fatal("the recorder never reached its first write: the ceiling")
	}
	for i := range 2 * 64 { // 64 fill the queue; the 65th waits one deadline (100 ms), then ends the recording
		if err := r.Send(ctx, id, sourceEvent(i)); err != nil {
			t.Fatalf("Send %d: %v", i, err)
		}
	}
	st, err := r.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rs := st.Recording[id]; !rs.Failed || !strings.Contains(rs.Err, "queue full") {
		t.Fatalf("Recording %+v before the drain; want Failed: queue full", rs)
	}
	return w, r, id
}

type inPlaceRouter struct {
	r    *Runtime
	rt   *router
	a    *appState
	msgs int // messages the router delivered to a shard
}

// req ingests it with a reply channel and returns the reply the router gave: exactly one, before ingest returns. The
// channel has room for a second, so a step that answers twice fails here instead of blocking the test.
func (w *inPlaceRouter) req(t *testing.T, it item) reply {
	t.Helper()
	it.reply = make(chan reply, 2)
	w.rt.ingest(it)
	if n := len(it.reply); n != 1 {
		t.Fatalf("ingest(kind %d) gave %d replies; want exactly one before it returns", it.kind, n)
	}
	return <-it.reply
}

// rsHeld is an on-arrival body whose every OnEvent blocks until release; the first closes entered.
type rsHeld struct {
	partition.TimerFree
	entered, release chan struct{}
	once             *sync.Once
}

func (b *rsHeld) NewState(*partition.Instance) partition.OpState { return cgState{} }
func (b *rsHeld) OnEvent(*partition.Instance, event.Event) {
	b.once.Do(func() { close(b.entered) })
	<-b.release
}

// rsStacks is every goroutine's stack, one string each.
func rsStacks() []string {
	buf := make([]byte, 1<<16)
	for {
		n := goruntime.Stack(buf, true)
		if n < len(buf) {
			return strings.Split(string(buf[:n]), "\n\n")
		}
		buf = make([]byte, 2*len(buf))
	}
}

// rsSelfID is the calling goroutine's id, from its stack's `goroutine <id> [` header.
func rsSelfID() string {
	buf := make([]byte, 64)
	f := strings.Fields(string(buf[:goruntime.Stack(buf, false)]))
	return f[1]
}

// rsRouters counts the router goroutines (a route frame) that goroutine creator started through New.
func rsRouters(creator string) int {
	n := 0
	for _, s := range rsStacks() {
		if strings.Contains(s, "internal/runtime.(*Runtime).route(") &&
			strings.Contains(s, fmt.Sprintf("created by github.com/vorsar/cep/internal/runtime.New in goroutine %s\n", creator)) {
			n++
		}
	}
	return n
}

// startingRowsTable is a table name (k string, the key; v int) for the starting-rows tests.
func startingRowsTable(t testing.TB, name string) *table.Table {
	t.Helper()
	tb, err := table.New(name, []event.Attr{{Name: "k", Type: event.TString}, {Name: "v", Type: event.TInt}}, []string{"k"})
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

// startingRows is n rows of T: k1 → 1, k2 → 2, ….
func startingRows(n int) [][]event.Value {
	rows := make([][]event.Value, n)
	for i := range rows {
		rows[i] = []event.Value{{Kind: event.TString, Str: fmt.Sprintf("k%d", i+1)}, {Kind: event.TInt, I: int64(i + 1)}}
	}
	return rows
}

// ceilingDur breaks a hang only (testing.md rule 4); generous for -race under a CPU hog.
const ceilingDur = 60 * time.Second

func ceilingCtx(t testing.TB) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), ceilingDur)
	t.Cleanup(cancel)
	return ctx
}

// cgPass is an on-arrival body that emits each event on stream 1 as (k, ts).
type cgPass struct {
	partition.TimerFree
	emit Emit
}

type cgState struct{}

func (cgState) Walk(func(component, key string, state any)) {}
func (cgState) Timers(dst []clock.Timer) []clock.Timer      { return dst }

func (b *cgPass) NewState(*partition.Instance) partition.OpState { return cgState{} }
func (b *cgPass) OnEvent(_ *partition.Instance, e event.Event) {
	b.emit(event.Event{StreamID: 1, Ts: e.Ts, Values: []event.Value{e.Values[0], {Kind: event.TTimestamp, T: e.Ts}}})
}

// passThroughApp is one source stream s (k string, ts) and one derived stream out, a pass-through rule, and sink on out.
func passThroughApp(t testing.TB, sink Sink) App {
	t.Helper()
	attrs := []event.Attr{{Name: "k", Type: event.TString}, {Name: "ts", Type: event.TTimestamp}}
	s, err := event.NewSchema("s", attrs, 1)
	if err != nil {
		t.Fatal(err)
	}
	o, err := event.NewSchema("out", attrs, 1)
	if err != nil {
		t.Fatal(err)
	}
	return App{
		Streams: []clock.StreamSpec{{Name: "s"}, {Name: "out", Derived: true}},
		Schemas: []event.Schema{s, o},
		Rules: []Rule{{Name: "pass", Inputs: []int{0}, KeyTypes: []event.Type{event.TString}, OnArrival: true,
			NewBody: func(emit func(event.Event)) partition.Body { return &cgPass{emit: emit} }}},
		Sinks: []SinkBinding{{Stream: 1, Sink: sink}},
	}
}

// fixedNow is the wall clock of the tests that send events dated from fixedStartMs on: a fixed instant a day later, past
// every date they send. An event moves its stream's clock to its own date, but never past its arrival, so at a clock
// behind those dates no event would move anything.
func fixedNow() int64 { return fixedStartMs + 24*3_600_000 }

func sourceEvent(i int) event.Event {
	ts := fixedStartMs + int64(i)
	return event.Event{StreamID: 0, Ts: ts, Values: []event.Value{{Kind: event.TString, Str: "k"}, {Kind: event.TTimestamp, T: ts}}}
}

// oneSlotRuntime is a one-shard runtime with one-slot queues and a fixed clock; the test closes it itself.
func oneSlotRuntime(t testing.TB) *Runtime {
	t.Helper()
	r, err := New(Config{Shards: 1, Mailbox: 1, Intake: 1, SinkQueue: 1, Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// heldSink is a sink whose first call closes entered and blocks until release, ignoring every context.
type heldSink struct {
	once, free sync.Once
	entered    chan struct{}
	release    chan struct{}
}

func newHeldSink() *heldSink {
	return &heldSink{entered: make(chan struct{}), release: make(chan struct{})}
}

func (h *heldSink) sink(event.Event) error {
	h.once.Do(func() { close(h.entered) })
	<-h.release
	return nil
}
func (h *heldSink) let() { h.free.Do(func() { close(h.release) }) }

// blockRouterOnHeldSink activates an app on h's sink and sends until the router waits on the full sink queue: event 1 is
// held in the sink, 2 fills the queue, 3 is the router's pending send, 4 sits in the intake (Send returns once
// queued, and with Intake 1 it can queue 4 only once the router took 3).
func blockRouterOnHeldSink(t testing.TB, ctx context.Context, r *Runtime, h *heldSink) AppID {
	t.Helper()
	id, err := r.Add(ctx, passThroughApp(t, h.sink))
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := r.Activate(ctx, id); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	if err := r.Send(ctx, id, sourceEvent(1)); err != nil {
		t.Fatalf("Send 1: %v", err)
	}
	select {
	case <-h.entered:
	case <-ctx.Done():
		t.Fatal("the sink was never called: the ceiling")
	}
	for i := 2; i <= 4; i++ {
		if err := r.Send(ctx, id, sourceEvent(i)); err != nil {
			t.Fatalf("Send %d: %v", i, err)
		}
	}
	return id
}

// isRemoved reports whether app id's slot is gone or removed.
func isRemoved(r *Runtime, id AppID) bool {
	apps := r.appList()
	if int(id) >= len(apps) || apps[id] == nil {
		return true
	}
	return appPhase(apps[id].phase.Load()) == phaseRemoved
}

// pollUntil polls cond (yielding each time: testing.md, a polling loop must Gosched) until it holds or ctx ends.
func pollUntil(ctx context.Context, cond func() bool) bool {
	for !cond() {
		if ctx.Err() != nil {
			return false
		}
		goruntime.Gosched()
	}
	return true
}

func (g *inflightGate) cgRead() (closing bool, n int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.closing, g.n
}

// heldFlushRecorder is a Recorder whose record calls return at once, counted, and whose every Flush closes entered,
// calls onFlush (when set) and blocks until release: gatedRecorder's opposite, for the waits on a recording that is
// written but not flushed.
type heldFlushRecorder struct {
	onFlush func()
	entered chan struct{}
	release chan struct{}
	enter   func() // closes entered, once
	let     func() // closes release, once

	mu      sync.Mutex
	records int // every record call, Stop included
	stops   int
	flushes int
}

func newHeldFlushRecorder(onFlush func()) *heldFlushRecorder {
	h := &heldFlushRecorder{onFlush: onFlush, entered: make(chan struct{}), release: make(chan struct{})}
	h.enter = sync.OnceFunc(func() { close(h.entered) })
	h.let = sync.OnceFunc(func() { close(h.release) })
	return h
}

func (h *heldFlushRecorder) record(stop bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records++
	if stop {
		h.stops++
	}
	return nil
}

func (h *heldFlushRecorder) Header(int64) error                            { return h.record(false) }
func (h *heldFlushRecorder) Event(*event.Event, int64, []byte) error       { return h.record(false) }
func (h *heldFlushRecorder) Rejected(int, int64, *event.DecodeError) error { return h.record(false) }
func (h *heldFlushRecorder) Tick(int64) error                              { return h.record(false) }
func (h *heldFlushRecorder) Table(int, TableOp, [][]event.Value) error     { return h.record(false) }
func (h *heldFlushRecorder) Stop() error                                   { return h.record(true) }
func (h *heldFlushRecorder) BatchEnd(int, string) error                    { return h.record(false) }

func (h *heldFlushRecorder) Flush() error {
	h.mu.Lock()
	h.flushes++
	h.mu.Unlock()
	h.enter()
	if h.onFlush != nil {
		h.onFlush()
	}
	<-h.release
	return nil
}

// counts is the record calls, the Stop calls and the Flush calls so far.
func (h *heldFlushRecorder) counts() (records, stops, flushes int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.records, h.stops, h.flushes
}

// oneShardRuntime is a one-shard runtime whose sink queues hold 4 (the router never waits on a held sink here) and a fixed
// clock; closeOrFail closes it in the test's cleanup.
func oneShardRuntime(t *testing.T) *Runtime {
	t.Helper()
	r, err := New(Config{Shards: 1, SinkQueue: 4, Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// closeOrFail is the cleanup's Close: every goroutine back once the test released what it held.
func closeOrFail(t *testing.T, r *Runtime) {
	t.Helper()
	if err := r.Close(ceilingCtx(t)); err != nil {
		t.Errorf("the cleanup's Close: %v; want nil once every held call is released", err)
	}
}

// cancelledCtx is a context that has already ended (context.Canceled).
func cancelledCtx() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

// addAndActivate adds app and activates it.
func addAndActivate(t *testing.T, ctx context.Context, r *Runtime, app App) AppID {
	t.Helper()
	id, err := r.Add(ctx, app)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := r.Activate(ctx, id); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	return id
}

// isParkedInSelect says goroutine gid is parked in a select with (*Runtime).fn on its stack and none of the frames in
// excluded.
func isParkedInSelect(gid, fn string, excluded ...string) bool {
	for _, s := range rsStacks() {
		if !strings.HasPrefix(s, "goroutine "+gid+" [select") {
			continue
		}
		if !strings.Contains(s, "internal/runtime.(*Runtime)."+fn+"(") {
			return false
		}
		for _, n := range excluded {
			if strings.Contains(s, n) {
				return false
			}
		}
		return true
	}
	return false
}

// doWhen runs do on its own goroutine once cond holds; at ctx's end it gives up, and the caller's wait under test then
// fails at the test's own deadline.
func doWhen(ctx context.Context, cond func() bool, do func()) {
	go func() {
		if pollUntil(ctx, cond) {
			do()
		}
	}()
}

// heldBody returns an on-arrival body whose OnEvent blocks until let; entered closes at the first.
func heldBody() (body *rsHeld, let func()) {
	body = &rsHeld{entered: make(chan struct{}), release: make(chan struct{}), once: &sync.Once{}}
	return body, sync.OnceFunc(func() { close(body.release) })
}

// waitOrFail waits for ch under ctx, naming the state.
func waitOrFail(t *testing.T, ctx context.Context, ch <-chan struct{}, state string) {
	t.Helper()
	select {
	case <-ch:
	case <-ctx.Done():
		t.Fatalf("%s: the ceiling", state)
	}
}

// receiveOrFail receives a goroutine's error under ctx, naming it.
func receiveOrFail(t *testing.T, ctx context.Context, ch <-chan error, what string) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-ctx.Done():
		t.Fatalf("%s never returned: the ceiling", what)
		return nil
	}
}

// drainingBehindAHeldSink activates an app on h's sink, holds an event in it and gives up a Drain at its deadline, so the
// app is draining (Remove accepts it) with the drain's marker unpassed behind the held sink.
func drainingBehindAHeldSink(t *testing.T, ctx context.Context, r *Runtime, h *heldSink, self string) AppID {
	t.Helper()
	id := addAndActivate(t, ctx, r, passThroughApp(t, h.sink))
	if err := r.Send(ctx, id, sourceEvent(1)); err != nil {
		t.Fatalf("Send: %v", err)
	}
	waitOrFail(t, ctx, h.entered, "the sink was never called")
	dctx, cancel := context.WithCancel(ctx)
	defer cancel()
	doWhen(ctx, func() bool { return isParkedInSelect(self, "Drain", framesBeforeTheWaitUnderTest...) }, cancel)
	if _, err := r.Drain(dctx, id); !errors.Is(err, context.Canceled) {
		t.Fatalf("Drain behind the held sink at its deadline: %v; want context.Canceled", err)
	}
	return id
}

// drainedRecordingApp activates an app with no sink and rec as its Recorder and drains it (the stop is written; Flush
// is not called at a drain), so a Remove then waits only on the recorder goroutine's return.
func drainedRecordingApp(t *testing.T, ctx context.Context, r *Runtime, rec Recorder) AppID {
	t.Helper()
	app := passThroughApp(t, func(event.Event) error { return nil })
	app.Sinks = nil
	app.Recorder = rec
	id := addAndActivate(t, ctx, r, app)
	if _, err := r.Drain(ctx, id); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	return id
}

// newInPlaceRouter builds one app (passThroughApp: a source stream with time attribute ts, a pass-through rule) on one shard, with timeAttr
// replacing the source stream's time attribute (1, or event.ArrivalTime).
func newInPlaceRouter(t *testing.T, timeAttr int) *inPlaceRouter {
	t.Helper()
	return buildInPlaceRouter(t, timeAttr, 1, nil)
}

// buildInPlaceRouter is newInPlaceRouter on shards shards, with edit (when not nil) changing the app before it is built.
func buildInPlaceRouter(t *testing.T, timeAttr, shards int, edit func(*App)) *inPlaceRouter {
	t.Helper()
	app := passThroughApp(t, func(event.Event) error { return nil })
	attrs := []event.Attr{{Name: "k", Type: event.TString}, {Name: "ts", Type: event.TTimestamp}}
	s, err := event.NewSchema("s", attrs, timeAttr)
	if err != nil {
		t.Fatal(err)
	}
	app.Schemas[0] = s
	if edit != nil {
		edit(&app)
	}
	r, err := build(Config{Shards: shards, Mailbox: 1, Intake: 1, SinkQueue: 1, RecordQueue: 1, Now: func() int64 {
		return fixedStartMs
	}}, []App{app})
	if err != nil {
		t.Fatal(err)
	}
	w := &inPlaceRouter{r: r, rt: newRouter(r), a: r.appList()[0]}
	w.rt.deliver = func(int, message) { w.msgs++ }
	return w
}

// goneAppEdits makes the app unreachable the two ways the router checks: its slot nil, or its ingest step gone.
var goneAppEdits = map[string]func(w *inPlaceRouter){
	"nil slot":   func(w *inPlaceRouter) { list := []*appState{nil}; w.r.apps.Store(&list) },
	"nil ingest": func(w *inPlaceRouter) { w.a.ing = nil },
}

// acceptingRecorder is a Recorder that accepts every call; the tests read the app's recording queue, never the Recorder.
// It holds no state and takes no lock: the benchmarks measure the runtime with it, so a double
// that counts or logs would be measured too.
type acceptingRecorder struct{}

func (acceptingRecorder) Header(int64) error                            { return nil }
func (acceptingRecorder) Event(*event.Event, int64, []byte) error       { return nil }
func (acceptingRecorder) Rejected(int, int64, *event.DecodeError) error { return nil }
func (acceptingRecorder) Tick(int64) error                              { return nil }
func (acceptingRecorder) Table(int, TableOp, [][]event.Value) error     { return nil }
func (acceptingRecorder) Stop() error                                   { return nil }
func (acceptingRecorder) BatchEnd(int, string) error                    { return nil }
func (acceptingRecorder) Flush() error                                  { return nil }

// queuedRecords takes every record queued so far from a's recording queue, without blocking.
func queuedRecords(a *appState) []recItem {
	var out []recItem
	for {
		select {
		case it := <-a.rec.q:
			out = append(out, it)
		default:
			return out
		}
	}
}
