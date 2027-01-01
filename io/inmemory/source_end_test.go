package inmemory_test

// What becomes of a push when the source ends: by a Close while the push is under way, by an emit that fails, or by a
// context that ends. A push that returned nil is delivered by Close and otherwise counted; any other is ErrClosed.

import (
	"context"
	"errors"
	"fmt"
	"runtime"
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

// heldCtx is its Context with one change: the first Done read closes reached and waits for letGo. Source.push reads
// Done between its look at whether the source is closed and its send, so a Push given a heldCtx stands there until the
// test closes letGo.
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

// heldEmitter closes entered at its first entry, waits for fail and refuses the entry with errEmit.
type heldEmitter struct{ entered, fail chan struct{} }

func (e heldEmitter) Emit(context.Context, string, func(cepio.RowWriter) error) error {
	close(e.entered)
	<-e.fail
	return errEmit
}

func (e heldEmitter) EndBatch(ctx context.Context, batchID string) error {
	return e.Emit(ctx, batchID, nil)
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

// TestCloseDeliversTheRowOfAPushUnderWay: a Push has seen an open source and stands just before its send when Close
// starts. The Push then sends its row or returns ErrClosed, by chance, so there are 64 rounds. A row whose Push
// returned nil is delivered, not only counted: the pump may not take the source for drained while a push is under way.
// The yields give a pump that does not wait for the push the time to drain the source before the push goes on.
func TestCloseDeliversTheRowOfAPushUnderWay(t *testing.T) {
	t.Parallel()
	ctx := testCtx(t)
	for round := range 64 {
		src, emit := inmemory.NewSource(1), &tallyEmitter{}
		opened := openWaiting(t, ctx, src, emit)
		held := &heldCtx{Context: ctx, reached: make(chan struct{}), letGo: make(chan struct{})}
		pushed := make(chan error, 1)
		go func() { pushed <- src.Push(held, "", fcRow("a", 1, fcAt(1))) }()
		waitFor(t, ctx, held.reached, "the Push stood before its send")

		closing, closed := make(chan struct{}), make(chan struct{})
		go func() {
			close(closing)
			src.Close()
			close(closed)
		}()
		waitFor(t, ctx, closing, "Close started")
		for range 1000 {
			runtime.Gosched()
		}
		close(held.letGo)

		pushErr := waitFor(t, ctx, pushed, "the Push returned")
		waitFor(t, ctx, closed, "Close returned")
		if err := waitFor(t, ctx, opened, "Open returned"); err != nil {
			t.Fatalf("round %d: Open: %v; want nil (closed and drained)", round, err)
		}
		want := 1
		if pushErr != nil {
			want = 0
			if !errors.Is(pushErr, inmemory.ErrClosed) {
				t.Fatalf("round %d: the Push returned %v; want nil or ErrClosed", round, pushErr)
			}
		}
		if emit.taken != want || src.Dropped() != 0 {
			t.Fatalf("round %d: the Push returned %v; %d rows delivered, Dropped %d; want %d and 0",
				round, pushErr, emit.taken, src.Dropped(), want)
		}
	}
}

// TestAPushWaitingWhenThePumpFailsReturnsErrClosed: a Push and an EndBatch wait for the pump, whose emit then fails. No
// pump will ever take them, so both return ErrClosed, and only the refused row counts as dropped.
func TestAPushWaitingWhenThePumpFailsReturnsErrClosed(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	src, emit := inmemory.NewSource(0), heldEmitter{entered: make(chan struct{}), fail: make(chan struct{})}
	opened := openWaiting(t, ctx, src, emit)
	if err := src.Push(ctx, "", fcRow("a", 1, fcAt(1))); err != nil {
		t.Fatalf("the first Push: %v", err)
	}
	waitFor(t, ctx, emit.entered, "the pump handed the first row on")

	calls := []struct {
		name string
		call func(context.Context) error
	}{
		{"Push", func(ctx context.Context) error { return src.Push(ctx, "", fcRow("a", 2, fcAt(2))) }},
		{"EndBatch", func(ctx context.Context) error { return src.EndBatch(ctx, "b") }},
	}
	returned := make([]chan error, len(calls))
	for i, c := range calls {
		returned[i] = make(chan error, 1)
		pctx := &parkSignalCtx{Context: ctx, parked: make(chan struct{})}
		go func() { returned[i] <- c.call(pctx) }()
		waitFor(t, ctx, pctx.parked, "the "+c.name+" waited for the pump")
	}
	close(emit.fail)
	if err := waitFor(t, ctx, opened, "Open returned"); !errors.Is(err, errEmit) {
		t.Errorf("Open: %v; want errEmit", err)
	}
	for i, c := range calls {
		if err := <-returned[i]; !errors.Is(err, inmemory.ErrClosed) { // ctx bounds the call, so it returns
			t.Errorf("the waiting %s returned %v; want ErrClosed", c.name, err)
		}
	}
	if got := src.Dropped(); got != 1 {
		t.Errorf("Dropped %d; want 1 (the refused row)", got)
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
