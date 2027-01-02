package inmemory

// The order of steps inside a push and at the end of a source, which no test from outside can hold still: these tests
// take the source's own lock and give its signals one at a time.

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	cepio "github.com/vorsar/cep/io"
)

var errHeldEmit = errors.New("emit refused")

// idEmitter keeps the batch id of each entry it gets. Read ids once Open has returned.
type idEmitter struct{ ids []string }

func (e *idEmitter) Emit(_ context.Context, batchID string, _ func(cepio.RowWriter) error) error {
	e.ids = append(e.ids, batchID)
	return nil
}

func (e *idEmitter) EndBatch(_ context.Context, batchID string) error {
	e.ids = append(e.ids, batchID)
	return nil
}

// heldEmitter closes entered at its first entry, waits for fail and refuses the entry with errHeldEmit.
type heldEmitter struct{ entered, fail chan struct{} }

func (e heldEmitter) Emit(context.Context, string, func(cepio.RowWriter) error) error {
	close(e.entered)
	<-e.fail
	return errHeldEmit
}

func (e heldEmitter) EndBatch(ctx context.Context, batchID string) error {
	return e.Emit(ctx, batchID, nil)
}

// lockProbeCtx is its Context with two changes: each call of Done and Err notes in under whether the source's lock was
// held, and Done cancels the context, so a push that waits goes on to Err. It is for a source with one pusher.
type lockProbeCtx struct {
	context.Context
	cancel context.CancelFunc
	src    *Source
	under  []string
}

func (c *lockProbeCtx) probe(method string) {
	if !c.src.pushing.TryLock() {
		c.under = append(c.under, method)
		return
	}
	c.src.pushing.Unlock()
}

func (c *lockProbeCtx) Done() <-chan struct{} {
	c.probe("Done")
	c.cancel()
	return c.Context.Done()
}

func (c *lockProbeCtx) Err() error {
	c.probe("Err")
	return c.Context.Err()
}

// yieldUntil yields until reached says true, and fails the test with state when five seconds pass first.
func yieldUntil(t *testing.T, reached func() bool, state string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for !reached() {
		if ctx.Err() != nil {
			t.Fatalf("ceiling hit before %s", state)
		}
		runtime.Gosched()
	}
}

// hasGoroutineIn says whether the stack of one goroutine holds every one of marks: a call as it is printed there, or
// the goroutine's state in its brackets.
func hasGoroutineIn(marks ...string) bool {
	buf := make([]byte, 1<<16)
	n := runtime.Stack(buf, true)
	for n == len(buf) { // it may be cut off
		buf = make([]byte, 2*len(buf))
		n = runtime.Stack(buf, true)
	}
	for stack := range strings.SplitSeq(string(buf[:n]), "\n\n") {
		if !slices.ContainsFunc(marks, func(mark string) bool { return !strings.Contains(stack, mark) }) {
			return true
		}
	}
	return false
}

// TestAPushCallsItsContextOutsideTheLock: a context is the caller's code and may wait for anything, a Close of the same
// source among it. A push that finds no room, waits and sees its context end calls Done and Err with the lock free.
func TestAPushCallsItsContextOutsideTheLock(t *testing.T) {
	t.Parallel()
	src := NewSource(0)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	probe := &lockProbeCtx{Context: ctx, cancel: cancel, src: src}
	if err := src.EndBatch(probe, "b"); !errors.Is(err, context.Canceled) {
		t.Errorf("EndBatch whose context ended: %v; want context.Canceled", err)
	}
	if len(probe.under) != 0 {
		t.Errorf("the push called %v of its context while it held the lock; want none", probe.under)
	}
}

// TestAPushTakesTheLockBeforeItLooks: a push that looked first and then took the lock could find the source open, and
// send once the pump has drained it and gone. The source here is closed and its lock held for writing: a push that
// looks first returns at once, and one that takes the lock first waits for it.
func TestAPushTakesTheLockBeforeItLooks(t *testing.T) {
	t.Parallel()
	src := NewSource(1)
	src.Close()
	src.pushing.Lock()
	pushed := make(chan error, 1)
	go func() { pushed <- src.EndBatch(t.Context(), "late") }()
	yieldUntil(t, func() bool {
		return len(pushed) > 0 ||
			hasGoroutineIn(t.Name()+".func", "inmemory.(*Source).push(", "sync.(*RWMutex).RLock(")
	}, "the push waited for the lock")
	if len(pushed) > 0 {
		t.Error("the push returned while the lock was held for writing; want it to take the lock before it looks")
	}
	src.pushing.Unlock()
	if err := <-pushed; !errors.Is(err, ErrClosed) {
		t.Errorf("the push: %v; want ErrClosed", err)
	}
}

// TestOnceAPushIsRefusedEveryLaterOneIs: the source has given its signal and the pump still takes what is buffered. The
// first push finds no room and is refused. The pump then makes room, and the next push is refused all the same.
func TestOnceAPushIsRefusedEveryLaterOneIs(t *testing.T) {
	t.Parallel()
	src := NewSource(1)
	if err := src.EndBatch(t.Context(), "fills the buffer"); err != nil {
		t.Fatalf("EndBatch on an open source with room: %v", err)
	}
	src.signalClosed()
	if err := src.EndBatch(t.Context(), "no room"); !errors.Is(err, ErrClosed) {
		t.Errorf("EndBatch after the signal, with a full buffer: %v; want ErrClosed", err)
	}
	<-src.ch
	if err := src.EndBatch(t.Context(), "room"); !errors.Is(err, ErrClosed) {
		t.Errorf("EndBatch after the signal, with room again: %v; want ErrClosed", err)
	}
}

// TestTheSignalRefusesPushesBeforeItWakesOne: a waiting push may return ErrClosed as soon as quit is closed, so the
// source refuses every other push by then. The test has closed quit itself: the step that closes it panics, which shows
// whether the step before it was done.
func TestTheSignalRefusesPushesBeforeItWakesOne(t *testing.T) {
	t.Parallel()
	src := NewSource(0)
	close(src.quit)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the signal closed no channel; want it to close quit")
			}
		}()
		src.signalClosed()
	}()
	if !src.refused.Load() {
		t.Error("pushes were not refused yet when quit was closed; want them refused first")
	}
}

// TestThePumpDeliversTheEntryOfAPushUnderWay: a push has looked at an open source and holds the lock when the source
// gives its signal. The test stands for that push. The pump is the only one that wants the lock for writing, so once a
// second reader is turned away it waits for the push. The entry that the push then sends is delivered: a pump that took
// the source for drained before it waited would only count it.
func TestThePumpDeliversTheEntryOfAPushUnderWay(t *testing.T) {
	t.Parallel()
	src, emit := NewSource(1), &idEmitter{}
	src.pushing.RLock()
	src.signalClosed()
	opened := make(chan error, 1)
	go func() { opened <- src.Open(t.Context(), emit) }()
	yieldUntil(t, func() bool {
		if len(opened) > 0 || !src.pushing.TryRLock() {
			return true
		}
		src.pushing.RUnlock()
		return false
	}, "the pump waited for the push")
	if len(opened) > 0 {
		t.Error("Open returned while a push was under way; want it to wait for the push")
	}
	src.ch <- queuedEntry{batch: "last"}
	src.pushing.RUnlock()
	if err := <-opened; err != nil {
		t.Errorf("Open: %v; want nil (closed and drained)", err)
	}
	if !slices.Equal(emit.ids, []string{"last"}) || src.Dropped() != 0 {
		t.Errorf("delivered %q, Dropped %d; want the one entry of the push and 0", emit.ids, src.Dropped())
	}
}

// TestAPushWaitingWhenThePumpFailsReturnsErrClosed: a call waits for the pump, whose emit then fails. No pump will ever
// take its entry, so the failure wakes it: it returns ErrClosed, and only the refused entry counts as dropped. The emit
// fails once the call is seen in its wait; a call that had yet to look at the source would be refused without waiting.
// The cases run one after the other, since each looks for the one goroutine of this test that waits in a push.
func TestAPushWaitingWhenThePumpFailsReturnsErrClosed(t *testing.T) {
	t.Parallel()
	test := t.Name()
	fill := func(cepio.RowWriter) error { return nil }
	for _, tt := range []struct {
		name string
		call func(context.Context, *Source) error
	}{
		{"Push", func(ctx context.Context, src *Source) error { return src.Push(ctx, "", fill) }},
		{"EndBatch", func(ctx context.Context, src *Source) error { return src.EndBatch(ctx, "b") }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			src, emit := NewSource(0), heldEmitter{entered: make(chan struct{}), fail: make(chan struct{})}
			failEmit := sync.OnceFunc(func() { close(emit.fail) })
			defer failEmit()
			opened, returned := make(chan error, 1), make(chan error, 1)
			go func() { opened <- src.Open(ctx, emit) }()
			if err := src.Push(ctx, "", fill); err != nil {
				t.Fatalf("the first Push: %v", err)
			}
			<-emit.entered // the pump has the first row, so it emits it
			go func() { returned <- tt.call(ctx, src) }()
			yieldUntil(t, func() bool {
				return hasGoroutineIn(test+".func", "[select]", "inmemory.(*Source).push(")
			}, "the call waited for the pump")
			failEmit()
			if err := <-opened; !errors.Is(err, errHeldEmit) {
				t.Errorf("Open: %v; want the emit's error", err)
			}
			if err := <-returned; !errors.Is(err, ErrClosed) { // ctx bounds the call, so it returns
				t.Errorf("the waiting %s: %v; want ErrClosed", tt.name, err)
			}
			if got := src.Dropped(); got != 1 {
				t.Errorf("Dropped %d; want 1 (the refused row)", got)
			}
		})
	}
}
