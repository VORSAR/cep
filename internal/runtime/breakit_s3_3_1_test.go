package runtime_test

// The per-app lifecycle's entry points called at once.

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/runtime"
)

// TestBreakitTwoRemovesAtOnce (removing twice is ErrRemoved): two Remove calls on one drained app, at once, both
// return before a short deadline, one nil and the other nil or ErrRemoved; neither waits on sink queues whose
// flushers the first removal already ended.
func TestBreakitTwoRemovesAtOnce(t *testing.T) {
	t.Parallel()
	ctx := rtCeiling(t)
	var n atomic.Int64
	r := lcNew(t, runtime.Config{Shards: 4})
	for i := range 40 {
		id := lcStarted(t, ctx, r, lcApp(t, lcCount(&n)))
		rtDrain(t, ctx, r, id)
		rctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for j := range errs {
			wg.Add(1)
			go func() { defer wg.Done(); errs[j] = r.Remove(rctx, id) }()
		}
		wg.Wait()
		cancel()
		for j, err := range errs {
			if err != nil && !errors.Is(err, runtime.ErrRemoved) {
				t.Fatalf("iteration %d: Remove %d of two at once: %v; want nil or ErrRemoved", i, j, err)
			}
		}
	}
}

// TestBreakitActivateRacesRemove (run under -race, as T4 does): Activate and Remove of one inactive app at once.
// Activate either wins (the app is active and Remove refuses it with ErrActive, or ErrDrainIncomplete from the router
// once it activated the app first) or loses (ErrRemoved), never both: no flushers start for a removed app, and the
// race detector sees no race between Activate reading the recorder and the removal clearing it.
func TestBreakitActivateRacesRemove(t *testing.T) {
	t.Parallel()
	ctx := rtCeiling(t)
	var n atomic.Int64
	r := lcNew(t, runtime.Config{Shards: 4})
	for i := range 60 {
		app := lcApp(t, lcCount(&n))
		app.Recorder = &lcRec{}
		id := lcAdd(t, ctx, r, app)
		var aerr, rerr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); aerr = r.Activate(ctx, id) }()
		go func() { defer wg.Done(); rerr = r.Remove(ctx, id) }()
		wg.Wait()
		if aerr == nil && rerr == nil {
			t.Fatalf("iteration %d: Activate and Remove of one app both returned nil: the app was activated and removed at once", i)
		}
		if aerr != nil && !errors.Is(aerr, runtime.ErrRemoved) {
			t.Fatalf("iteration %d: Activate racing Remove: %v; want nil or ErrRemoved", i, aerr)
		}
		if rerr != nil && !errors.Is(rerr, runtime.ErrActive) && !errors.Is(rerr, runtime.ErrDrainIncomplete) {
			t.Fatalf("iteration %d: Remove racing Activate: %v; want nil, ErrActive or ErrDrainIncomplete", i, rerr)
		}
		if aerr != nil && rerr != nil {
			t.Fatalf("iteration %d: both refused: Activate %v, Remove %v", i, aerr, rerr)
		}
		if aerr == nil { // Activate won: the app is active; drain and remove it
			rtDrain(t, ctx, r, id)
			lcRemove(t, ctx, r, id)
		}
	}
}
