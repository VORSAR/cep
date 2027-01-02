package inmemory_test

// What becomes of a push when the source ends: by a Close while the push is under way, by an emit that fails, or by a
// context that ends. A push that returned nil is delivered by Close and otherwise counted; any other is ErrClosed.

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	cepio "github.com/vorsar/cep/io"
	"github.com/vorsar/cep/io/inmemory"
)

// tallyEmitter takes rows and batch ends and counts them. At its entry number mark it closes reached, and refuses that
// entry and every later one with errEmit when refuses is set. Only the pump calls it: read taken once Open or Close
// has returned.
type tallyEmitter struct {
	mark    int
	refuses bool
	reached chan struct{}
	seen    int
	taken   int
}

func (e *tallyEmitter) Emit(context.Context, string, func(cepio.RowWriter) error) error {
	e.seen++
	if e.seen == e.mark {
		close(e.reached)
	}
	if e.refuses && e.seen >= e.mark {
		return errEmit
	}
	e.taken++
	return nil
}

func (e *tallyEmitter) EndBatch(ctx context.Context, batchID string) error {
	return e.Emit(ctx, batchID, nil)
}

// heldCtx is its Context with one change: the first Done read closes reached and waits for letGo.
type heldCtx struct {
	context.Context
	once           sync.Once
	reached, letGo chan struct{}
}

func (c *heldCtx) Done() <-chan struct{} {
	c.once.Do(func() {
		close(c.reached)
		<-c.letGo
	})
	return c.Context.Done()
}

// waitFor receives from ch, or fails the test with state when ctx ends first.
func waitFor[T any](t *testing.T, ctx context.Context, ch <-chan T, state string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-ctx.Done():
		t.Fatalf("ceiling hit before %s: %v", state, ctx.Err())
	}
	var none T
	return none
}

// openWaiting opens src on a goroutine and returns once the pump waits for its first entry; the channel gives Open's
// error.
func openWaiting(t *testing.T, ctx context.Context, src *inmemory.Source, emit cepio.Emitter) <-chan error {
	t.Helper()
	pumpCtx := &parkSignalCtx{Context: ctx, parked: make(chan struct{})}
	opened := make(chan error, 1)
	go func() { opened <- src.Open(pumpCtx, emit) }()
	waitFor(t, ctx, pumpCtx.parked, "the pump waited for its first entry")
	return opened
}

// TestCloseReturnsWhileACallersDoneIsHeld: the Done of a push's context waits, as it may for something that comes only
// after this Close. Close returns meanwhile, and the push is refused once its Done has answered.
func TestCloseReturnsWhileACallersDoneIsHeld(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	src := inmemory.NewSource(1)
	held := &heldCtx{Context: t.Context(), reached: make(chan struct{}), letGo: make(chan struct{})}
	letGo := sync.OnceFunc(func() { close(held.letGo) })
	defer letGo()
	pushed, closed := make(chan error, 1), make(chan struct{})
	go func() { pushed <- src.Push(held, "", fcRow("a", 1, fcAt(1))) }()
	waitFor(t, ctx, held.reached, "the Push asked for its context's Done")
	go func() {
		src.Close()
		close(closed)
	}()
	waitFor(t, ctx, closed, "Close returned (the Push still waits for its context's Done)")
	letGo()
	if err := waitFor(t, ctx, pushed, "the Push returned"); !errors.Is(err, inmemory.ErrClosed) {
		t.Errorf("the Push whose context answered after Close: %v; want ErrClosed", err)
	}
}

// TestAPushOnceOpenHasReturnedReturnsErrClosed: Open returned because its emit failed or its context ended, and nobody
// called Close. Push and EndBatch return ErrClosed, although the buffer has room, and Dropped stays as Open left it.
func TestAPushOnceOpenHasReturnedReturnsErrClosed(t *testing.T) {
	t.Parallel()
	ctx := testCtx(t)
	ended, cancel := context.WithCancel(ctx)
	cancel()
	for _, tt := range []struct {
		name    string
		ctx     context.Context
		pushes  int
		wantErr error
	}{
		{"its emit failed", ctx, 1, errEmit},
		{"its context ended", ended, 0, context.Canceled},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			src := inmemory.NewSource(4)
			for range tt.pushes {
				if err := src.Push(ctx, "", fcRow("a", 1, fcAt(1))); err != nil {
					t.Fatalf("Push before Open: %v", err)
				}
			}
			if err := src.Open(tt.ctx, refusingEmitter{}); !errors.Is(err, tt.wantErr) {
				t.Fatalf("Open: %v; want %v", err, tt.wantErr)
			}
			if err := src.Push(ctx, "", fcRow("a", 2, fcAt(2))); !errors.Is(err, inmemory.ErrClosed) {
				t.Errorf("Push once Open has returned: %v; want ErrClosed", err)
			}
			if err := src.EndBatch(ctx, "b"); !errors.Is(err, inmemory.ErrClosed) {
				t.Errorf("EndBatch once Open has returned: %v; want ErrClosed", err)
			}
			if got := src.Dropped(); got != int64(tt.pushes) {
				t.Errorf("Dropped %d; want %d", got, tt.pushes)
			}
		})
	}
}

// pushUntilRefused starts pushers that push rows and batch ends by turns until a call returns an error, which must be
// ErrClosed. wait returns how many calls returned nil, once every pusher has ended.
func pushUntilRefused(ctx context.Context, src *inmemory.Source, pushers int) (wait func() (accepted int, err error)) {
	var accepted atomic.Int64
	var wg sync.WaitGroup
	refusals := make([]error, pushers)
	for p := range pushers {
		wg.Go(func() {
			for i := 0; ; i++ {
				var err error
				if i%2 == 0 {
					err = src.Push(ctx, "b", fcRow("a", int64(i), fcAt(1)))
				} else {
					err = src.EndBatch(ctx, "b")
				}
				if err != nil {
					if !errors.Is(err, inmemory.ErrClosed) {
						refusals[p] = fmt.Errorf("pusher %d, call %d: %w; want ErrClosed", p, i, err)
					}
					return
				}
				accepted.Add(1)
			}
		})
	}
	return func() (int, error) {
		wg.Wait()
		return int(accepted.Load()), errors.Join(refusals...)
	}
}

// sourceEnding is one way a source ends while it is pushed to: the emitter refuses its entry number 20, or the test
// calls end once the emitter has seen that entry. Open then returns wantErr.
type sourceEnding struct {
	name    string
	refuses bool
	end     func(src *inmemory.Source, cancelPump context.CancelFunc)
	wantErr error
}

// pushWhileItEnds opens a source, lets eight pushers push without a pause, and ends it. The error names each promise
// that was broken: a call that returned nil is delivered or dropped, and by the time Close returns it is delivered.
func (e sourceEnding) pushWhileItEnds(t *testing.T, ctx context.Context, buffer int) error {
	t.Helper()
	src := inmemory.NewSource(buffer)
	emit := &tallyEmitter{mark: 20, refuses: e.refuses, reached: make(chan struct{})}
	pumpCtx, cancelPump := context.WithCancel(ctx)
	defer cancelPump()
	opened := openWaiting(t, pumpCtx, src, emit)
	wait := pushUntilRefused(ctx, src, 8)
	waitFor(t, ctx, emit.reached, "the emitter saw 20 entries")
	atClose := 0
	if e.end != nil {
		e.end(src, cancelPump)
	}
	if e.wantErr == nil {
		atClose = emit.taken // Close has returned, so the pump has ended
	}
	if err := waitFor(t, ctx, opened, "Open returned"); !errors.Is(err, e.wantErr) {
		return fmt.Errorf("Open: %v; want %v", err, e.wantErr)
	}
	accepted, err := wait()
	dropped := int(src.Dropped())
	if emit.taken+dropped != accepted {
		err = errors.Join(err, fmt.Errorf("%d calls returned nil; %d entries delivered and %d dropped",
			accepted, emit.taken, dropped))
	}
	if e.wantErr == nil && atClose != accepted {
		err = errors.Join(err, fmt.Errorf("%d calls returned nil; %d entries delivered when Close returned",
			accepted, atClose))
	}
	return err
}

// TestEveryPushIsDeliveredOrCounted: eight pushers push without a pause while the source ends. Every call that returned
// nil is delivered or counted in Dropped, once; after a Close every one is delivered, and by the time Close returns.
func TestEveryPushIsDeliveredOrCounted(t *testing.T) {
	t.Parallel()
	for _, ending := range []sourceEnding{
		{name: "Close", end: func(src *inmemory.Source, _ context.CancelFunc) { src.Close() }},
		{name: "the emit fails", refuses: true, wantErr: errEmit},
		{
			name:    "the context ends",
			end:     func(_ *inmemory.Source, cancelPump context.CancelFunc) { cancelPump() },
			wantErr: context.Canceled,
		},
	} {
		for _, buffer := range []int{0, 3} {
			t.Run(fmt.Sprintf("%s, buffer %d", ending.name, buffer), func(t *testing.T) {
				t.Parallel()
				ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
				defer cancel()
				for round := range 200 {
					if err := ending.pushWhileItEnds(t, ctx, buffer); err != nil {
						t.Fatalf("round %d: %v", round, err)
					}
				}
			})
		}
	}
}

// TestPushRefusesAMalformedBatchID: an id of malformed UTF-8 is refused where it is given and not queued, by Push and
// by EndBatch, so it cannot end the pump of a source that is otherwise sound. U+FFFD itself and letters of several
// bytes are well-formed.
func TestPushRefusesAMalformedBatchID(t *testing.T) {
	t.Parallel()
	ctx := testCtx(t)
	src := inmemory.NewSource(16)
	for _, id := range []string{"\xff", "a\xc3", "\xed\xa0\x80"} { // no character, half of one, a lone surrogate
		if err := src.Push(ctx, id, fcRow("a", 1, fcAt(1))); err == nil || errors.Is(err, inmemory.ErrClosed) {
			t.Errorf("Push with the batch id %q: %v; want an error that names the id's fault", id, err)
		}
		if err := src.EndBatch(ctx, id); err == nil || errors.Is(err, inmemory.ErrClosed) {
			t.Errorf("EndBatch with the batch id %q: %v; want an error that names the id's fault", id, err)
		}
	}
	for _, id := range []string{"\uFFFD", "Zoë-猫"} {
		if err := src.Push(ctx, id, fcRow("a", 1, fcAt(1))); err != nil {
			t.Errorf("Push with the batch id %q: %v; want nil", id, err)
		}
		if err := src.EndBatch(ctx, id); err != nil {
			t.Errorf("EndBatch with the batch id %q: %v; want nil", id, err)
		}
	}
	src.Close()
	emit := &tallyEmitter{}
	if err := src.Open(ctx, emit); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if emit.taken != 4 {
		t.Errorf("%d entries reached the emitter; want 4 (no refused id was queued)", emit.taken)
	}
}

// doneWithoutErr is a context whose Done is closed while its Err still says nil: it breaks Context's contract.
type doneWithoutErr struct {
	context.Context
	done chan struct{}
}

func (c doneWithoutErr) Done() <-chan struct{} { return c.done }
func (c doneWithoutErr) Err() error            { return nil }

// TestAPushThatItsContextEndedNeverReturnsNil: a push that gives up because its context's Done is closed has not queued
// its entry, so it returns an error whatever that context's Err says. Nil would promise a row that is neither
// delivered nor counted.
func TestAPushThatItsContextEndedNeverReturnsNil(t *testing.T) {
	ctx := testCtx(t)
	src := inmemory.NewSource(0) // no buffer and no pump yet: the push can only give up
	done := make(chan struct{})
	close(done)
	err := src.Push(doneWithoutErr{Context: ctx, done: done}, "b", func(cepio.RowWriter) error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Push with a context that is done and names no error: %v; want context.Canceled", err)
	}
	emit := &tallyEmitter{}
	opened := openWaiting(t, ctx, src, emit)
	src.Close()
	if err := waitFor(t, ctx, opened, "Open's return after Close"); err != nil {
		t.Errorf("Open after Close: %v; want nil", err)
	}
	if emit.taken != 0 || src.Dropped() != 0 {
		t.Errorf("%d emitted and %d counted in Dropped after a push that gave up; want none", emit.taken, src.Dropped())
	}
}
