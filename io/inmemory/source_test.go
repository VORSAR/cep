package inmemory_test

// The channel-fed Source: its pump, Push and Close, a Close with a Push parked and no pump, and a second Open.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	cepio "github.com/vorsar/cep/io"
	"github.com/vorsar/cep/io/inmemory"
)

// nopEmitter accepts every row and batch signal without running the fill.
type nopEmitter struct{}

func (nopEmitter) Emit(context.Context, string, func(cepio.RowWriter) error) error { return nil }
func (nopEmitter) EndBatch(context.Context, string) error                          { return nil }

// bkParkCtx is a context that never ends and closes parked the first time Done is read: Source.push reads Done only
// in its blocking select, so parked means the Push waits to hand its row to a pump.
type bkParkCtx struct {
	context.Context
	once   sync.Once
	parked chan struct{}
}

func (c *bkParkCtx) Done() <-chan struct{} {
	c.once.Do(func() { close(c.parked) })
	return nil
}

// TestCloseUnblocksAPushParkedWithNoPump (Source.Close's doc: "Before Open it returns at once"; Push's doc: "ErrClosed
// after Close"): a Push parked on an unbuffered source with no pump, then Close; Close returns at once and the Push
// returns ErrClosed.
func TestCloseUnblocksAPushParkedWithNoPump(t *testing.T) {
	t.Parallel()
	src := inmemory.NewSource(0)
	pctx := &bkParkCtx{Context: context.Background(), parked: make(chan struct{})}
	pushed := make(chan error, 1)
	go func() { pushed <- src.Push(pctx, "", keyRow("a", 1)) }()
	parkCtx, cancelPark := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancelPark()
	select {
	case <-pctx.parked:
	case <-parkCtx.Done():
		t.Fatal("the Push never reached its send (state: the pusher waiting on the channel)")
	}
	closed := make(chan struct{})
	go func() { src.Close(); close(closed) }()
	closeCtx, cancelClose := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancelClose()
	select {
	case <-closed:
	case <-closeCtx.Done():
		t.Errorf("Close with a Push parked and no Open did not return in 5 s; want it to return at once and the Push to get ErrClosed")
		// Release both: a pump takes the parked row, Close then closes the channel and the pump returns.
		go func() { _ = src.Open(context.Background(), nopEmitter{}) }()
		releaseCtx, cancelRelease := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancelRelease()
		select {
		case <-closed:
		case <-releaseCtx.Done():
			t.Fatal("Close did not return in 10 s after a pump took the parked row (state: Close returned once Open drained the source)")
		}
	}
	pushCtx, cancelPush := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancelPush()
	select {
	case err := <-pushed:
		if err != nil && !errors.Is(err, inmemory.ErrClosed) {
			t.Errorf("the parked Push returned %v; want ErrClosed (or nil had a pump taken it)", err)
		}
	case <-pushCtx.Done():
		t.Fatal("the parked Push did not return in 10 s after Close (state: the Push returned ErrClosed, or nil had a pump taken it)")
	}
}

// TestASecondOpenReturnsErrReopened: a Source given to a second Deploy (a restart is a new Deploy) is opened a second time. The
// second Open returns ErrReopened and does not panic: a panic on the engine's run goroutine has nothing to recover
// it, so the process would die.
func TestASecondOpenReturnsErrReopened(t *testing.T) {
	t.Parallel()
	src := inmemory.NewSource(1)
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := src.Open(cctx, nopEmitter{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("first Open with an ended ctx: %v; want context.Canceled", err)
	}
	var p any
	var err2 error
	func() {
		defer func() { p = recover() }()
		err2 = src.Open(cctx, nopEmitter{})
	}()
	if p != nil {
		t.Errorf("the second Open panicked: %v; want it to return (an error naming the reuse, or nil)", p)
	}
	if !errors.Is(err2, inmemory.ErrReopened) {
		t.Errorf("the second Open: %v; want inmemory.ErrReopened", err2)
	}
	src.Close()
}

// TestSourcePumpsUntilClosed: Push ×3, Close; Stop: 3 records at the sink, Open returned nil (no source error).
func TestSourcePumpsUntilClosed(t *testing.T) {
	t.Parallel()
	ctx := testCtx(t)
	src := inmemory.NewSource(0)
	h, sink := deployForward(t, ctx, src)
	for i := 1; i <= 3; i++ {
		if err := src.Push(ctx, "", fcRow("a", int64(i), fcAt(float64(i)))); err != nil {
			t.Fatalf("Push %d: %v", i, err)
		}
	}
	src.Close()
	rep, err := h.Stop(ctx)
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if len(rep.SourceErrors) != 0 {
		t.Errorf("SourceErrors %v; want none (Open returned nil when closed and drained)", rep.SourceErrors)
	}
	if n := len(sink.Received()); n != 3 {
		t.Errorf("%d records; want 3", n)
	}
	if src.Dropped() != 0 {
		t.Errorf("Dropped %d; want 0", src.Dropped())
	}
}

// TestCloseThenStopDeliversEverything: push 1,000, Close, Stop: the sink saw 1,000, Dropped 0.
func TestCloseThenStopDeliversEverything(t *testing.T) {
	t.Parallel()
	ctx := testCtx(t)
	src := inmemory.NewSource(16)
	h, sink := deployForward(t, ctx, src)
	for i := 0; i < 1000; i++ {
		if err := src.Push(ctx, "", fcRow("a", int64(i), fcAt(float64(i)))); err != nil {
			t.Fatalf("Push %d: %v", i, err)
		}
	}
	src.Close()
	if _, err := h.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if n := len(sink.Received()); n != 1000 || src.Dropped() != 0 {
		t.Errorf("%d records, Dropped %d; want 1000 and 0", n, src.Dropped())
	}
}

// TestStopWithoutCloseAccountsForEveryRow: a Stop while rows are still buffered: Dropped + the sink's count == 1000.
func TestStopWithoutCloseAccountsForEveryRow(t *testing.T) {
	t.Parallel()
	ctx := testCtx(t)
	src := inmemory.NewSource(1000)
	h, sink := deployForward(t, ctx, src)
	for i := 0; i < 1000; i++ {
		if err := src.Push(ctx, "", fcRow("a", int64(i), fcAt(float64(i)))); err != nil {
			t.Fatalf("Push %d: %v", i, err)
		}
	}
	if _, err := h.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if n := len(sink.Received()); int64(n)+src.Dropped() != 1000 {
		t.Errorf("%d records + Dropped %d; want 1000", n, src.Dropped())
	}
}

// TestPushAfterCloseIsAnError: Push and EndBatch after Close are ErrClosed.
func TestPushAfterCloseIsAnError(t *testing.T) {
	t.Parallel()
	ctx := testCtx(t)
	src := inmemory.NewSource(1)
	src.Close()
	if err := src.Push(ctx, "", keyRow("a", 1)); !errors.Is(err, inmemory.ErrClosed) {
		t.Errorf("Push after Close: %v; want ErrClosed", err)
	}
	if err := src.EndBatch(ctx, "b"); !errors.Is(err, inmemory.ErrClosed) {
		t.Errorf("EndBatch after Close: %v; want ErrClosed", err)
	}
	src.Close() // twice: no panic
}

// TestEndBatchIsCountedByTheStream: EndBatch is queued like a row; the stream counts it.
func TestEndBatchIsCountedByTheStream(t *testing.T) {
	t.Parallel()
	ctx := testCtx(t)
	src := inmemory.NewSource(0)
	h, sink := deployForward(t, ctx, src)
	if err := src.Push(ctx, "b1", fcRow("a", 1, fcAt(1))); err != nil {
		t.Fatalf("Push: %v", err)
	}
	if err := src.EndBatch(ctx, "b1"); err != nil {
		t.Fatalf("EndBatch: %v", err)
	}
	src.Close()
	if _, err := h.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	st, err := h.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Streams["S"].Batches != 1 || len(sink.Received()) != 1 {
		t.Errorf("Batches %d, %d records; want 1 and 1", st.Streams["S"].Batches, len(sink.Received()))
	}
}

// parkSignalCtx is its Context with one change: the first Done read closes parked. Source.push reads Done only in its
// blocking select, after its expired-context check, so parked means the Push waits there with a live context.
type parkSignalCtx struct {
	context.Context
	once   sync.Once
	parked chan struct{}
}

func (c *parkSignalCtx) Done() <-chan struct{} {
	c.once.Do(func() { close(c.parked) })
	return c.Context.Done()
}

// refusingEmitter fails every Emit and EndBatch with errEmit.
type refusingEmitter struct{}

func (refusingEmitter) Emit(context.Context, string, func(cepio.RowWriter) error) error {
	return errEmit
}
func (refusingEmitter) EndBatch(context.Context, string) error { return errEmit }

// TestSourceRefusesBadPushesAndHonoursItsContext: a negative buffer is unbuffered; a nil fill and an empty batch id are refused;
// an expired context and a context ending while the pump does not take the row both return the context's error;
// an emit error ends Open with it and counts the row and the rest in Dropped.
func TestSourceRefusesBadPushesAndHonoursItsContext(t *testing.T) {
	t.Parallel()
	ctx := testCtx(t)
	s := inmemory.NewSource(-1)
	if err := s.Push(ctx, "", nil); err == nil {
		t.Error("Push with a nil fill: nil; want an error")
	}
	if err := s.EndBatch(ctx, ""); err == nil {
		t.Error("EndBatch with an empty batch id: nil; want an error")
	}
	expired, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.Push(expired, "", keyRow("a", 1)); !errors.Is(err, context.Canceled) {
		t.Errorf("Push with an expired context: %v; want context.Canceled", err)
	}
	short, cancelShort := context.WithCancel(ctx)
	pctx := &parkSignalCtx{Context: short, parked: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- s.Push(pctx, "", keyRow("a", 1)) }() // unbuffered, no pump: blocks until short ends
	select {
	case <-pctx.parked: // past the expired-context check: the Push waits in its select
	case <-ctx.Done():
		t.Fatalf("ceiling hit before the Push reached its select: %v", ctx.Err())
	}
	cancelShort()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("Push while nothing pumps, its context ended: %v; want context.Canceled", err)
	}

	b := inmemory.NewSource(4)
	for i := 1; i <= 3; i++ {
		if err := b.Push(ctx, "", keyRow("a", i)); err != nil {
			t.Fatalf("Push %d: %v", i, err)
		}
	}
	if err := b.Open(ctx, refusingEmitter{}); !errors.Is(err, errEmit) {
		t.Errorf("Open with a refusing emitter: %v; want errEmit", err)
	}
	if got := b.Dropped(); got != 3 {
		t.Errorf("Dropped %d; want 3 (the refused row and the two behind it)", got)
	}
	b.Close()
	if err := b.Push(ctx, "", keyRow("a", 4)); !errors.Is(err, inmemory.ErrClosed) {
		t.Errorf("Push after Close: %v; want ErrClosed", err)
	}
}
