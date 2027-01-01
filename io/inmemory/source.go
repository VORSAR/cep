// Package inmemory is the programmatic connector: a channel-fed source and a collecting sink for Go programs and
// tests. It imports the connector contracts only.
package inmemory

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	cepio "github.com/vorsar/cep/io"
)

// ErrClosed is Push or EndBatch after Close, or once Open has returned.
var ErrClosed = errors.New("inmemory: the source is closed")

// ErrReopened is a second Open of one Source: one Source feeds one Open; a new Deploy takes a new Source.
var ErrReopened = errors.New("inmemory: the source was already opened: make a new Source for a new Deploy")

type queuedEntry struct {
	batch string
	fill  func(cepio.RowWriter) error // nil: a batch-close signal
}

// Source is a channel-fed source for one Open (a redeploy takes a new Source). Push hands one row to the pump; the
// row's fill runs on the pump's goroutine (the one that called Open), so fill must not touch the pusher's state
// without synchronisation. A source whose pump has ended is closed, whoever ended it. The channel is never closed:
// quit says that the source takes no more, so no send can panic and a Push that waits for the pump holds no Close.
type Source struct {
	ch       chan queuedEntry
	quit     chan struct{} // closed by refusePushes
	quitOnce sync.Once
	pushing  sync.RWMutex  // each push holds it for reading from its first look at quit to its return
	opened   atomic.Bool   // Open was called; a second Open returns ErrReopened
	done     chan struct{} // closed by end
	doneOnce sync.Once
	dropped  atomic.Int64
}

// NewSource makes a source whose buffer rows may wait for the pump; 0 or less: unbuffered.
func NewSource(buffer int) *Source {
	return &Source{ch: make(chan queuedEntry, max(buffer, 0)), quit: make(chan struct{}), done: make(chan struct{})}
}

func (s *Source) push(ctx context.Context, it queuedEntry) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.pushing.RLock()
	defer s.pushing.RUnlock()
	select { // closed first: a Push after Close never races its row into the channel
	case <-s.quit:
		return ErrClosed
	default:
	}
	select {
	case s.ch <- it:
		return nil
	case <-s.quit:
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Push blocks until the pump or the buffer takes the row, the source closes or ctx ends; ErrClosed after Close, or once
// Open has returned (StopReport.SourceErrors has the reason). A row that waits in the buffer has not arrived yet: it
// arrives when the pump hands it to the engine. Push refuses a batchID of malformed UTF-8. The engine refuses one that
// is too long for its stream, when the pump hands the row on, and that ends the source. A fill must neither close its
// own source nor wait for its own pump to take another entry: it runs on the pump, so either would wait for itself.
func (s *Source) Push(ctx context.Context, batchID string, fill func(cepio.RowWriter) error) error {
	if fill == nil {
		return errors.New("inmemory: Push with a nil fill")
	}
	if !utf8.ValidString(batchID) {
		return errors.New("inmemory: Push with a batch id that holds malformed UTF-8, " +
			"which a recording would replace with U+FFFD")
	}
	return s.push(ctx, queuedEntry{batch: batchID, fill: fill})
}

// EndBatch is queued like a row, in order, and returns as Push does. It refuses an empty batchID too.
func (s *Source) EndBatch(ctx context.Context, batchID string) error {
	if batchID == "" {
		return errors.New("inmemory: EndBatch with an empty batch id")
	}
	if !utf8.ValidString(batchID) {
		return errors.New("inmemory: EndBatch with a batch id that holds malformed UTF-8, " +
			"which a recording would replace with U+FFFD")
	}
	return s.push(ctx, queuedEntry{batch: batchID})
}

// refusePushes closes the source to pushes and returns once none is under way: a push that waits wakes and returns
// ErrClosed, or its entry went in just before. Afterwards the channel holds all it ever will.
func (s *Source) refusePushes() {
	s.quitOnce.Do(func() { close(s.quit) })
	s.pushing.Lock() // waits for each push under way; the closed quit wakes the ones that wait for the pump
	defer s.pushing.Unlock()
}

// Close ends the pushes (a parked Push returns ErrClosed) and, once Open is running, returns only when the pump has
// emitted every entry whose push returned nil or Open has returned — so "Close, then Stop" delivers every row. Before
// Open it returns at once (Open then drains what is buffered and returns nil).
func (s *Source) Close() {
	s.refusePushes()
	if s.opened.Load() {
		<-s.done
	}
}

// Dropped counts the rows and batch ends whose push returned nil and that were never emitted (Open's ctx ended first,
// or an emit failed). It is final once Open has returned.
func (s *Source) Dropped() int64 { return s.dropped.Load() }

// end closes the source because no pump will take its entries any more: it refuses further pushes, takes what is left
// out of the channel and counts it in Dropped, and lets Close return. Only the first call does this.
func (s *Source) end() {
	s.doneOnce.Do(func() {
		s.refusePushes()
		for {
			select {
			case <-s.ch:
				s.dropped.Add(1)
			default:
				close(s.done)
				return
			}
		}
	})
}

// Open pumps into emit until the source is closed and drained (nil), ctx ends first (ctx.Err()) or an emit fails (its
// error). The source is closed once Open has returned, and every entry it had taken and not emitted is counted in
// Dropped. A second Open returns ErrReopened.
func (s *Source) Open(ctx context.Context, emit cepio.Emitter) error {
	if !s.opened.CompareAndSwap(false, true) {
		return ErrReopened
	}
	defer s.end()
	for {
		select {
		case it := <-s.ch:
			if err := s.emitEntry(ctx, emit, it); err != nil {
				return err
			}
		case <-s.quit: // closed: emit what is buffered, with the entry of a push still under way, then end
			s.refusePushes()
			return s.drainBuffered(ctx, emit)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// drainBuffered emits what is buffered once no push is under way, then returns nil; an emit error ends it.
func (s *Source) drainBuffered(ctx context.Context, emit cepio.Emitter) error {
	for {
		select {
		case it := <-s.ch:
			if err := s.emitEntry(ctx, emit, it); err != nil {
				return err
			}
		default:
			return nil
		}
	}
}

// emitEntry hands one entry to emit, a row or a batch end; an error counts that entry in Dropped.
func (s *Source) emitEntry(ctx context.Context, emit cepio.Emitter, it queuedEntry) error {
	var err error
	if it.fill != nil {
		err = emit.Emit(ctx, it.batch, it.fill)
	} else {
		err = emit.EndBatch(ctx, it.batch)
	}
	if err != nil {
		s.dropped.Add(1)
	}
	return err
}
