package runtime

// The helpers of the tests that hold a lifecycle call up: a call on a goroutine of its own, seen waiting before its
// context ends, and a runtime whose router a sink holds.

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
)

// answerCap caps the wait for a call whose context has ended, so that a call that misses its deadline fails in seconds.
const answerCap = 10 * time.Second

// ownCall is a call that runs on its own goroutine, gid; done gets its error.
type ownCall struct {
	gid  string
	done <-chan error
}

func startCall(call func() error) ownCall {
	gid, done := make(chan string, 1), make(chan error, 1)
	go func() { gid <- rsSelfID(); done <- call() }()
	return ownCall{gid: <-gid, done: done}
}

// answer is the call's error, awaited for answerCap at most.
func (c ownCall) answer(t *testing.T, ctx context.Context, what string) error {
	t.Helper()
	capped, cancel := context.WithTimeout(ctx, answerCap)
	defer cancel()
	return receiveOrFail(t, capped, c.done, what)
}

// isHeldUp says the call waits inside (*Runtime).fn, in a select or for a lock: a call that waits behind another one's
// lock is the one that misses its deadline, and it must be seen waiting too.
func (c ownCall) isHeldUp(fn string) bool {
	for _, s := range rsStacks() {
		header, _, _ := strings.Cut(s, "\n")
		if state, mine := strings.CutPrefix(header, "goroutine "+c.gid+" ["); mine {
			return strings.Contains(s, "internal/runtime.(*Runtime)."+fn+"(") &&
				(strings.HasPrefix(state, "select") || strings.HasPrefix(state, "sync.Mutex.Lock"))
		}
	}
	return false
}

// awaitHeldUp waits until the call waits inside (*Runtime).fn.
func (c ownCall) awaitHeldUp(t *testing.T, ctx context.Context, fn string) {
	t.Helper()
	capped, cancel := context.WithTimeout(ctx, answerCap)
	defer cancel()
	if !pollUntil(capped, func() bool { return c.isHeldUp(fn) }) {
		t.Fatalf("the call was never seen waiting in %s", fn)
	}
}

// heldRouter is a runtime of two apps whose router waits to hand an output to the first one's sink: the sink holds one
// output, its queue is full, and the intake is empty. So the router takes nothing from the intake until the sink lets
// go. The second app was never activated, and Close asks for its removal first.
type heldRouter struct {
	r          *Runtime
	sink       *heldSink
	busy, idle AppID
	removed    [2]atomic.Int32 // by app: its OnRemoved calls
}

func newHeldRouter(t *testing.T, ctx context.Context) *heldRouter {
	t.Helper()
	r, err := New(Config{Shards: 1, Intake: 4, SinkQueue: 1, Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	w := &heldRouter{r: r, sink: newHeldSink()}
	t.Cleanup(func() { w.sink.let(); closeOrFail(t, r) })
	busy := passThroughApp(t, w.sink.sink)
	busy.OnRemoved = func() { w.removed[0].Add(1) }
	w.busy = addAndActivate(t, ctx, r, busy)
	idle := passThroughApp(t, func(event.Event) error { return nil })
	idle.OnRemoved = func() { w.removed[1].Add(1) }
	if w.idle, err = r.Add(ctx, idle); err != nil {
		t.Fatalf("Add of the idle app: %v", err)
	}
	for i := 1; i <= 3; i++ { // one in the sink, one in its queue, one in the router's hands
		if err := r.Send(ctx, w.busy, sourceEvent(i)); err != nil {
			t.Fatalf("Send %d: %v", i, err)
		}
		// The sink has the first before the next comes: a flusher yet to run would free its queue, and the router, later.
		waitOrFail(t, ctx, w.sink.entered, "the sink was never called")
	}
	self, pos := rsSelfID(), rsSelectAt(t, "case head.sink.q <- head.si:")
	if !pollUntil(ctx, func() bool { return rsParkedAt(self, pos) && len(r.intake) == 0 }) {
		t.Fatalf("the router never waited in its sink send (the select at %s) with the intake empty: the ceiling", pos)
	}
	return w
}

// awaitQueued waits until the call, inside (*Runtime).fn, has queued its request as the intake's nth and waits for the
// router's answer.
func (w *heldRouter) awaitQueued(t *testing.T, ctx context.Context, c ownCall, fn string, n int) {
	t.Helper()
	capped, cancel := context.WithTimeout(ctx, answerCap)
	defer cancel()
	if !pollUntil(capped, func() bool { return len(w.r.intake) == n && isParkedInSelect(c.gid, fn) }) {
		t.Fatalf("%s was never seen waiting with %d requests in the intake; it holds %d", fn, n, len(w.r.intake))
	}
}

// expectEachRemovedOnce checks that OnRemoved has run once for each app.
func (w *heldRouter) expectEachRemovedOnce(t *testing.T) {
	t.Helper()
	if busy, idle := w.removed[0].Load(), w.removed[1].Load(); busy != 1 || idle != 1 {
		t.Errorf("OnRemoved calls: %d for the busy app, %d for the idle one; want 1 and 1", busy, idle)
	}
}
