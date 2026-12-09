package runtime_test

// The per-app lifecycle's entry points called at once, from outside the package; lifecycle_races_internal_test.go
// holds the races that need the package's internals.

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/runtime"
)

// TestTwoRemovesOfADrainedAppAtOnceReturnNilOrErrRemoved (removing twice is ErrRemoved): two Remove calls on one drained app, at once, both
// return before a short deadline, one nil and the other nil or ErrRemoved; neither waits on sink queues whose
// flushers the first removal already ended.
func TestTwoRemovesOfADrainedAppAtOnceReturnNilOrErrRemoved(t *testing.T) {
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

// TestActivateRacingRemoveOfAnInactiveAppEitherWinsOrIsErrRemoved (run under -race, as T4 does): Activate and Remove of one inactive app at once.
// Activate either wins (the app is active and Remove refuses it with ErrActive, or ErrDrainIncomplete from the router
// once it activated the app first) or loses (ErrRemoved), never both: no flushers start for a removed app, and the
// race detector sees no race between Activate reading the recorder and the removal clearing it.
func TestActivateRacingRemoveOfAnInactiveAppEitherWinsOrIsErrRemoved(t *testing.T) {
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

// TestActivateRacingDrainOfAnInactiveAppRecordsAllOrNothing: Activate and Drain of one inactive app with a Recorder, on two goroutines (the
// facade's Start and Stop at once). Either the router took the drain first — Activate is refused and the recorder is
// never called — or the activation first — the recording is whole (header … stop). A recording with a header and no
// stop, or a recorder goroutine Remove cannot stop, fails the test.
func TestActivateRacingDrainOfAnInactiveAppRecordsAllOrNothing(t *testing.T) {
	t.Parallel()
	ctx := rtCeiling(t)
	r := lcNew(t, runtime.Config{Shards: 1})
	for i := 0; i < 500; i++ {
		rec := &lcRec{}
		app := lcApp(t)
		app.Recorder = rec
		id := lcAdd(t, ctx, r, app)
		var wg sync.WaitGroup
		var actErr error
		wg.Add(2)
		go func() { defer wg.Done(); actErr = r.Activate(ctx, id) }()
		go func() { defer wg.Done(); _, _ = r.Drain(ctx, id) }()
		wg.Wait()
		if _, err := r.Drain(ctx, id); err != nil { // complete the drain whichever side won
			t.Fatalf("iteration %d: Drain after the race: %v", i, err)
		}
		lcRemove(t, ctx, r, id) // waits for the recorder goroutine, if one was started
		log := rec.log()
		switch {
		case actErr == nil && (len(log) == 0 || log[0] != "header" || log[len(log)-1] != "stop"):
			t.Fatalf("iteration %d: Activate succeeded and the recording is %v; want header … stop (a whole recording)", i, log)
		case actErr != nil && len(log) != 0:
			t.Fatalf("iteration %d: Activate refused (%v) and the recorder was called %v; want never", i, actErr, log)
		}
	}
}

// TestSendPayloadRacingRemoveIsAcceptedOrRefused: a payload sent while its app is drained and removed is refused or accepted, never a race
// on the app's decoders (run under -race).
func TestSendPayloadRacingRemoveIsAcceptedOrRefused(t *testing.T) {
	t.Parallel()
	ctx := rtCeiling(t)
	r := lcNew(t, runtime.Config{Shards: 2})
	for i := 0; i < 100; i++ {
		id := lcStarted(t, ctx, r, lcApp(t, func(event.Event) error { return nil }))
		stop := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				err := r.SendPayload(ctx, id, 0, []byte(`{"k":"a","ts":"2026-01-01T10:00:01Z"}`))
				if err != nil && !errors.Is(err, runtime.ErrDrained) && !errors.Is(err, runtime.ErrRemoved) {
					t.Errorf("SendPayload during Remove: %v; want nil, ErrDrained or ErrRemoved", err)
					return
				}
			}
		}()
		rtDrain(t, ctx, r, id)
		lcRemove(t, ctx, r, id)
		close(stop)
		wg.Wait()
	}
}
