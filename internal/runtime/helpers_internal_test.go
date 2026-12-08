package runtime

// Shared helpers for internal/runtime's internal tests (package runtime): the helpers more than one of its test files
// uses.

import (
	"context"
	"fmt"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"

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
	return ldErr(t, ctx, done, "the racing call"), mineErr
}

// addPassThroughApp adds a cgApp with a no-op sink.
func addPassThroughApp(t *testing.T, ctx context.Context, r *Runtime) AppID {
	t.Helper()
	id, err := r.Add(ctx, cgApp(t, func(event.Event) error { return nil }))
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
// counts the lines written and the line count at its last Flush.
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
	r, err := New(Config{Shards: 1, RecordQueue: 64, Now: func() int64 { return cgT0 }})
	if err != nil {
		t.Fatal(err)
	}
	app := cgApp(t, func(event.Event) error { return nil })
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
		if err := r.Send(ctx, id, cgEv(i)); err != nil {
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
