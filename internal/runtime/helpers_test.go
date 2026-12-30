package runtime_test

// Shared helpers for internal/runtime's external tests. Rules (testing.md):
//   - no sleeps, and no wall clock except through Config.Now, which every test injects (rtNow: a fixed instant);
//   - every wait is on a state (a channel, a returned call) under rtCeiling's context deadline, which names the state;
//   - each test owns its world: its own runtime, its own bodies and sinks, no package globals;
//   - every goroutine a test starts, it stops (Send goroutines take the ceiling's ctx, so a hang ends them).
//
// Times are int64 ms since the Unix epoch. rtT0 is 2026-01-01T10:00:00Z (a fixed date: no wall clock is read).
// An instant is final only once the clock is past it: a walk releases an event when Ts < clock and fires a timer when
// due < clock. Every source stream here has IdleAfter 0, so a live tick never moves it, and Delay as stated per test;
// with Delay 0 an event at ts makes its stream's contribution ts, which releases every earlier event of a rule reading
// only that stream.

import (
	"context"
	"errors"
	"fmt"
	"math"
	goruntime "runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/runtime"
	"github.com/vorsar/cep/internal/table"
)

const rtSec int64 = 1000

// rtT0 is 2026-01-01T10:00:00Z in ms.
var rtT0 = time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC).UnixMilli()

// rtAt is rtT0 + s seconds.
func rtAt(s float64) int64 { return rtT0 + int64(s*1000) }

// rtNow is the injected wall clock: a fixed instant, so arrival stamps never depend on the machine. It stands a day after
// rtT0, past every date the tests send: an event moves its stream's clock to its own date, but never past its arrival, so
// at a clock behind those dates no event would release the ones before it, and all would wait for the drain.
func rtNow() int64 { return rtAt(24 * 3600) }

// rtCeilingDur breaks a hang only; it is generous for -race under a CPU hog.
const rtCeilingDur = 60 * time.Second

// rtCeiling is the test's deadline context (testing.md rule 4).
func rtCeiling(t testing.TB) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), rtCeilingDur)
	t.Cleanup(cancel)
	return ctx
}

func rtStr(s string) event.Value    { return event.Value{Kind: event.TString, Str: s} }
func rtInt(i int64) event.Value     { return event.Value{Kind: event.TInt, I: i} }
func rtFloat(f float64) event.Value { return event.Value{Kind: event.TFloat, F: f} }

// rtEv is a source event of stream sid at ts with values, its time attribute (rtSchema's last) set to ts; Seq and
// Tables are the router's.
func rtEv(sid int, ts int64, vals ...event.Value) event.Event {
	return event.Event{StreamID: sid, Ts: ts, Values: append(append([]event.Value(nil), vals...), event.Value{Kind: event.TTimestamp, T: ts})}
}

// rtSrc is a source stream with delay d ms and no idleness.
func rtSrc(name string, d int64) clock.StreamSpec { return clock.StreamSpec{Name: name, Delay: d} }

// rtDerived is a derived stream: a rule's outputs, bound to sinks.
func rtDerived(name string) clock.StreamSpec { return clock.StreamSpec{Name: name, Derived: true} }

// rtSchema is an event-time schema with the attributes attrs and, last, `ts timestamp`, its time attribute, which rtEv
// fills from the event's Ts (an arrival-time schema would have the live intake stamp every event). App.Schemas is
// aligned with App.Streams.
func rtSchema(t testing.TB, name string, attrs ...event.Attr) event.Schema {
	t.Helper()
	s, err := event.NewSchema(name, append(append([]event.Attr(nil), attrs...), rtAttr("ts", event.TTimestamp)), len(attrs))
	if err != nil {
		t.Fatalf("NewSchema(%s): %v", name, err)
	}
	return s
}

func rtAttr(name string, ty event.Type) event.Attr { return event.Attr{Name: name, Type: ty} }
func rtOptionalAttr(name string, ty event.Type) event.Attr {
	return event.Attr{Name: name, Type: ty, Optional: true}
}

// rtHold is a sink hold the test arms: once armed, the next Sink call closes entered and blocks until release.
type rtHold struct {
	mu      sync.Mutex
	armed   bool
	entered chan struct{}
	release chan struct{}
	done    bool
}

func newRTHold() *rtHold {
	return &rtHold{entered: make(chan struct{}), release: make(chan struct{})}
}

func (h *rtHold) arm() { h.mu.Lock(); h.armed = true; h.mu.Unlock() }

// at is called by a sink: it holds the first call after arm.
func (h *rtHold) at() {
	h.mu.Lock()
	hold := h.armed
	h.armed = false
	h.mu.Unlock()
	if hold {
		close(h.entered)
		<-h.release
	}
}

// free releases the hold once; safe at cleanup.
func (h *rtHold) free() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.done {
		h.done = true
		close(h.release)
	}
}

// rtStart starts a runtime with cfg (Now injected when nil) and closes it at the test's end. A test that calls Close
// itself uses runtime.Start directly.
func rtStart(t testing.TB, cfg runtime.Config, apps ...runtime.App) *runtime.Runtime {
	t.Helper()
	if cfg.Now == nil {
		cfg.Now = rtNow
	}
	r, err := runtime.Start(cfg, apps)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), rtCeilingDur)
		defer cancel()
		if err := r.Close(ctx); err != nil {
			t.Errorf("Close at cleanup: %v (state: every goroutine of the runtime stopped)", err)
		}
	})
	return r
}

// rtSend sends e, failing the test on an error.
func rtSend(t testing.TB, ctx context.Context, r *runtime.Runtime, app runtime.AppID, e event.Event) {
	t.Helper()
	if err := r.Send(ctx, app, e); err != nil {
		t.Fatalf("Send(app %d, stream %d, ts %d): %v", app, e.StreamID, e.Ts, err)
	}
}

// rtDrain drains app under ctx, failing the test on an error.
func rtDrain(t testing.TB, ctx context.Context, r *runtime.Runtime, app runtime.AppID) runtime.DrainResult {
	t.Helper()
	res, err := r.Drain(ctx, app)
	if err != nil {
		t.Fatalf("Drain(app %d): %v (state: the drain barrier completing)", app, err)
	}
	return res
}

// rtStats takes a Stats cut under ctx, failing the test on an error.
func rtStats(t testing.TB, ctx context.Context, r *runtime.Runtime) runtime.Stats {
	t.Helper()
	st, err := r.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats: %v (state: the stats cut through the intake)", err)
	}
	return st
}

// rtWait waits for ch to close or deliver under ctx; the failure names the state.
func rtWait(t testing.TB, ctx context.Context, ch <-chan struct{}, state string) {
	t.Helper()
	select {
	case <-ch:
	case <-ctx.Done():
		t.Fatalf("ceiling hit waiting for %s: %v", state, ctx.Err())
	}
}

// rtKey renders a key value for a record: strings bare, floats with their sign, others by kind.
func rtKey(v event.Value) string {
	switch v.Kind {
	case event.TString:
		return v.Str
	case event.TFloat:
		if v.F == 0 && math.Signbit(v.F) {
			return "-0"
		}
		return fmt.Sprintf("%g", v.F)
	case event.TInt:
		return fmt.Sprintf("%d", v.I)
	}
	return fmt.Sprintf("%v", v)
}

// rtLog is a thread-safe per-key record: bodies on several shards and sink flushers append to it.
type rtLog struct {
	mu  sync.Mutex
	per map[string][]string // "rule/key" or a sink's own key → entries in arrival order
	all []string            // every entry, "rule/key: entry", in arrival order
}

func newRTLog() *rtLog { return &rtLog{per: map[string][]string{}} }

func (l *rtLog) add(key, entry string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.per[key] = append(l.per[key], entry)
	l.all = append(l.all, key+": "+entry)
}

// get copies key's entries.
func (l *rtLog) get(key string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.per[key]...)
}

// snapshot copies the per-key map.
func (l *rtLog) snapshot() map[string][]string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make(map[string][]string, len(l.per))
	for k, v := range l.per {
		out[k] = append([]string(nil), v...)
	}
	return out
}

func (l *rtLog) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.all)
}

// dump renders the log for a failure message, keys sorted.
func (l *rtLog) dump() string {
	m := l.snapshot()
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "\n\t%s: %v", k, m[k])
	}
	return b.String()
}

// rtState is a recording body's per-key state: it implies exactly the timers it scheduled and has not seen fire.
type rtState struct {
	timers []clock.Timer
	n      uint64 // releases since birth
}

func (s *rtState) Walk(fn func(component, key string, state any)) { fn("op", "", len(s.timers)) }
func (s *rtState) Timers(dst []clock.Timer) []clock.Timer         { return append(dst, s.timers...) }

// rtBody is a recording partition.Body. Entries go to log under "rule/key": "ev s<stream>#<seq> @<ts-rtT0 ms>",
// "tm k<kind> @<due-rtT0 ms> r<ref>", "purge". sched names timers to schedule for a release (n counts the key's
// releases since its birth, from 1); onEvent and onTimers run after the record, on the shard's goroutine.
type rtBody struct {
	rule     string
	shard    int // which NewBody call made it: one body per (rule, shard)
	log      *rtLog
	emit     runtime.Emit
	births   *rtLog // "rule/key" → one "birth b<shard>" entry per NewState
	sched    func(e event.Event, n uint64) []clock.Timer
	onEvent  func(b *rtBody, in *partition.Instance, e event.Event)
	onTimers func(b *rtBody, in *partition.Instance, fires []clock.Timer, tables any)
}

func (b *rtBody) key(in *partition.Instance) string { return b.rule + "/" + rtKey(in.Key.First) }

func (b *rtBody) NewState(in *partition.Instance) partition.OpState {
	if b.births != nil {
		b.births.add(b.key(in), fmt.Sprintf("birth b%d", b.shard))
	}
	return &rtState{}
}

func (b *rtBody) OnEvent(in *partition.Instance, e event.Event) {
	if b.log != nil {
		b.log.add(b.key(in), fmt.Sprintf("ev s%d#%d @%d", e.StreamID, e.Seq, e.Ts-rtT0))
	}
	st := in.Op.(*rtState)
	st.n++
	if b.sched != nil {
		for _, tm := range b.sched(e, st.n) {
			in.Clock.Schedule(tm.Due, tm.Kind, tm.Ref)
			st.timers = append(st.timers, tm)
		}
	}
	if b.onEvent != nil {
		b.onEvent(b, in, e)
	}
}

func (b *rtBody) OnTimers(in *partition.Instance, fires []clock.Timer, tables any) {
	st := in.Op.(*rtState)
	for _, tm := range fires {
		if b.log != nil {
			b.log.add(b.key(in), fmt.Sprintf("tm k%d @%d r%d", tm.Kind, tm.Due-rtT0, tm.Ref))
		}
		for i, x := range st.timers {
			if x.Kind == tm.Kind && x.Ref == tm.Ref {
				st.timers = append(st.timers[:i], st.timers[i+1:]...)
				break
			}
		}
	}
	if b.onTimers != nil {
		b.onTimers(b, in, fires, tables)
	}
}

func (b *rtBody) OnDiscard(in *partition.Instance, refs []uint64) {}

func (b *rtBody) OnPurge(in *partition.Instance) {
	if b.log != nil {
		b.log.add(b.key(in), "purge")
	}
}

// rtBodies makes a NewBody that numbers its bodies (one per shard) and fills each from proto.
func rtBodies(proto rtBody) func(emit runtime.Emit) partition.Body {
	var mu sync.Mutex
	n := 0
	return func(emit runtime.Emit) partition.Body {
		mu.Lock()
		defer mu.Unlock()
		b := proto
		b.shard = n
		b.emit = emit
		n++
		return &b
	}
}

// rtEqual compares two string slices.
func rtEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// rtLate is a row of StreamStats' Late counters.
func rtLate(ss []runtime.StreamStats) []int64 {
	out := make([]int64, len(ss))
	for i, s := range ss {
		out[i] = s.Late
	}
	return out
}

// emittingApp: stream "in" [k string] (Delay 0), derived "out" [what string]; rule R keyed by k emits "ev@<s>" per release.
func emittingApp(t *testing.T, sink runtime.Sink) runtime.App {
	t.Helper()
	return runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", 0), rtDerived("out")},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString)), rtSchema(t, "out", rtAttr("what", event.TString))},
		Rules: []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec,
			NewBody: rtBodies(rtBody{rule: "R", onEvent: func(b *rtBody, in *partition.Instance, e event.Event) {
				b.emit(event.Event{StreamID: 1, Ts: e.Ts, Values: []event.Value{rtStr(fmt.Sprintf("ev@%d", (e.Ts-rtT0)/rtSec))}})
			}})}},
		Sinks: []runtime.SinkBinding{{Stream: 1, Sink: sink}},
	}
}

// keyedEchoApp is one source stream "in" (k string, Delay delay) and one derived stream "out"; rule R keyed by k emits one
// output per released event (Values: key, seq), on stream outSID (1 unless a test breaks it); sinks bind "out".
func keyedEchoApp(t testing.TB, delay int64, outSID int, sinks ...runtime.Sink) runtime.App {
	t.Helper()
	app := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", delay), rtDerived("out")},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString)), rtSchema(t, "out", rtAttr("k", event.TString), rtAttr("seq", event.TInt))},
		Rules: []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec,
			NewBody: rtBodies(rtBody{rule: "R", onEvent: func(b *rtBody, in *partition.Instance, e event.Event) {
				b.emit(event.Event{StreamID: outSID, Ts: e.Ts, Values: []event.Value{in.Key.First, rtInt(int64(e.Seq))}})
			}})}},
	}
	for _, s := range sinks {
		app.Sinks = append(app.Sinks, runtime.SinkBinding{Stream: 1, Sink: s})
	}
	return app
}

// expiredCtx is a context whose deadline has passed.
func expiredCtx() (context.Context, context.CancelFunc) {
	return context.WithDeadline(context.Background(), time.Unix(0, 0))
}

// awaitGoroutinesAtMost waits until the goroutine count is at most base, to a deadline.
func awaitGoroutinesAtMost(t *testing.T, base int, what string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for goruntime.NumGoroutine() > base {
		if time.Now().After(deadline) {
			buf := make([]byte, 1<<16)
			nb := goruntime.Stack(buf, true)
			t.Fatalf("%s: %d goroutines, want <= %d\n%s", what, goruntime.NumGoroutine(), base, buf[:nb])
		}
		goruntime.Gosched()
	}
}

// lcFwd forwards every event of stream 0 to stream 1 (a plain, key-less body).
type lcFwd struct {
	partition.TimerFree
	emit runtime.Emit
}

type lcState struct{}

func (lcState) Walk(func(component, key string, state any)) {}
func (lcState) Timers(dst []clock.Timer) []clock.Timer      { return dst }

func (b *lcFwd) NewState(*partition.Instance) partition.OpState { return lcState{} }
func (b *lcFwd) OnEvent(_ *partition.Instance, e event.Event) {
	b.emit(event.Event{StreamID: 1, Ts: e.Ts, Values: []event.Value{e.Values[0], {Kind: event.TTimestamp, T: e.Ts}}})
}

// checkEveryEntryPointErrClosed calls each entry point of r, which Close has stopped, on app id (Add offers an empty
// App: a closed runtime refuses it before reading it), in one order and then in the reverse, so a call that changes what
// another answers is seen whichever comes first. It returns nil when every call returns ErrClosed, else one error per
// call that did not, joined in call order.
func checkEveryEntryPointErrClosed(ctx context.Context, r *runtime.Runtime, id runtime.AppID) error {
	calls := []struct {
		name string
		call func() error
	}{
		{"Add", func() error { _, err := r.Add(ctx, runtime.App{}); return err }},
		{"Activate", func() error { return r.Activate(ctx, id) }},
		{"Run", func() error { return r.Run(ctx, id, func(context.Context) error { return nil }) }},
		{"Send", func() error { return r.Send(ctx, id, rtEv(0, rtAt(1), rtStr("a"))) }},
		{"Tick", func() error { return r.Tick(ctx, rtAt(1)) }},
		{"TableWrite", func() error { return r.TableWrite(ctx, id, 0, runtime.TablePut, nil) }},
		{"BatchEnd", func() error { return r.BatchEnd(ctx, id, 0, "b") }},
		{"Drain", func() error { _, err := r.Drain(ctx, id); return err }},
		{"Stats", func() error { _, err := r.Stats(ctx); return err }},
		{"Remove", func() error { return r.Remove(ctx, id) }},
	}
	reversed := slices.Clone(calls)
	slices.Reverse(reversed)
	var errs []error
	for i, c := range slices.Concat(calls, reversed) {
		if err := c.call(); !errors.Is(err, runtime.ErrClosed) {
			errs = append(errs, fmt.Errorf("%s after Close, call %d: %v; want ErrClosed", c.name, i+1, err))
		}
	}
	return errors.Join(errs...)
}

// lcApp is one event-time source S (k string, ts timestamp), a forwarding rule on O and the sinks given.
func lcApp(t testing.TB, sinks ...runtime.Sink) runtime.App {
	t.Helper()
	a := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("S", 0), rtDerived("O")},
		Schemas: []event.Schema{rtSchema(t, "S", rtAttr("k", event.TString)), rtSchema(t, "O", rtAttr("k", event.TString))},
		Rules: []runtime.Rule{{Name: "Fwd", Inputs: []int{0}, KeyTypes: []event.Type{event.TString}, OnArrival: true, // on arrival, as plan's plain rules are, so one event reaches the sink
			NewBody: func(emit runtime.Emit) partition.Body { return &lcFwd{emit: emit} }}},
	}
	for _, s := range sinks {
		a.Sinks = append(a.Sinks, runtime.SinkBinding{Stream: 1, Sink: s})
	}
	return a
}

// lcCount is a sink counting its outputs.
func lcCount(n *atomic.Int64) runtime.Sink { return func(event.Event) error { n.Add(1); return nil } }

// lcNew starts an empty runtime (Now injected when nil) and closes it at the test's end.
func lcNew(t testing.TB, cfg runtime.Config) *runtime.Runtime {
	t.Helper()
	if cfg.Now == nil {
		cfg.Now = rtNow
	}
	r, err := runtime.New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), rtCeilingDur)
		defer cancel()
		if err := r.Close(ctx); err != nil {
			t.Errorf("Close at cleanup: %v (state: every goroutine of the runtime stopped)", err)
		}
	})
	return r
}

// lcAdd adds app, failing the test on an error.
func lcAdd(t testing.TB, ctx context.Context, r *runtime.Runtime, app runtime.App) runtime.AppID {
	t.Helper()
	id, err := r.Add(ctx, app)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	return id
}

// lcActivate activates app, failing the test on an error.
func lcActivate(t testing.TB, ctx context.Context, r *runtime.Runtime, app runtime.AppID) {
	t.Helper()
	if err := r.Activate(ctx, app); err != nil {
		t.Fatalf("Activate(app %d): %v", app, err)
	}
}

// lcStarted adds and activates app.
func lcStarted(t testing.TB, ctx context.Context, r *runtime.Runtime, app runtime.App) runtime.AppID {
	t.Helper()
	id := lcAdd(t, ctx, r, app)
	lcActivate(t, ctx, r, id)
	return id
}

// lcRemove removes app, failing the test on an error.
func lcRemove(t testing.TB, ctx context.Context, r *runtime.Runtime, app runtime.AppID) {
	t.Helper()
	if err := r.Remove(ctx, app); err != nil {
		t.Fatalf("Remove(app %d): %v", app, err)
	}
}

// lcRec is a Recorder double logging each call's kind and the header's stamp. It has no Flush, and that keeps it apart
// from rrDouble, which logs its calls too: the runtime flushes a Recorder only when it has one, so the tests on lcRec run
// the path without it.
type lcRec struct {
	mu     sync.Mutex
	calls  []string
	header int64
}

func (d *lcRec) add(kind string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls = append(d.calls, kind)
	return nil
}
func (d *lcRec) log() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.calls...)
}
func (d *lcRec) Header(start int64) error {
	d.mu.Lock()
	d.header = start
	d.mu.Unlock()
	return d.add("header")
}
func (d *lcRec) Event(*event.Event, int64, []byte) error           { return d.add("event") }
func (d *lcRec) Rejected(int, int64, *event.DecodeError) error     { return d.add("rejected") }
func (d *lcRec) Tick(int64) error                                  { return d.add("tick") }
func (d *lcRec) Table(int, runtime.TableOp, [][]event.Value) error { return d.add("table") }
func (d *lcRec) Stop() error                                       { return d.add("stop") }
func (d *lcRec) BatchEnd(int, string) error                        { return d.add("batch_end") }

var bdNoObj = event.Value{Kind: event.TObject, Null: true}

// rrDouble is a runtime.Recorder that logs each call's kind; it fails its failAt-th call (0: never), blocks every call
// while hold is open, and counts Flush, the method lcRec must not have.
type rrDouble struct {
	mu      sync.Mutex
	calls   []string
	failAt  int
	hold    chan struct{}
	flushed int
}

func (d *rrDouble) add(kind string) error {
	if d.hold != nil {
		<-d.hold
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls = append(d.calls, kind)
	if d.failAt > 0 && len(d.calls) == d.failAt {
		return errors.New("rrDouble: the disk is full")
	}
	return nil
}

func (d *rrDouble) log() []string { d.mu.Lock(); defer d.mu.Unlock(); return slices.Clone(d.calls) }

func (d *rrDouble) Header(int64) error                                { return d.add("header") }
func (d *rrDouble) Event(*event.Event, int64, []byte) error           { return d.add("event") }
func (d *rrDouble) Rejected(int, int64, *event.DecodeError) error     { return d.add("rejected") }
func (d *rrDouble) Tick(int64) error                                  { return d.add("tick") }
func (d *rrDouble) Table(int, runtime.TableOp, [][]event.Value) error { return d.add("table") }
func (d *rrDouble) Stop() error                                       { return d.add("stop") }
func (d *rrDouble) BatchEnd(int, string) error                        { return d.add("batch_end") }
func (d *rrDouble) Flush() error                                      { d.mu.Lock(); d.flushed++; d.mu.Unlock(); return nil }

// rrApp is one event-time source S (k string, ts timestamp), a key-less rule emitting each event on O, a table T
// (k string) and the recorder.
func rrApp(t *testing.T, rec runtime.Recorder, sink runtime.Sink) runtime.App {
	t.Helper()
	tb, err := table.New("T", []event.Attr{rtAttr("k", event.TString)}, []string{"k"})
	if err != nil {
		t.Fatal(err)
	}
	a := burstApp(t, 1, sink)
	a.Tables, a.Recorder = table.NewSet([]*table.Table{tb}), rec
	return a
}
