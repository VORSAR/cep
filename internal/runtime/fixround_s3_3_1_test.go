package runtime_test

// An app's lifecycle at its edges: an Activate racing a Drain of a never-started app, and a SendPayload racing
// Remove. Prefix: fx.

import (
	"errors"
	"sync"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/runtime"
)

// TestActivateRacesNeverStartedDrain: Activate and Drain of one inactive app with a Recorder, on two goroutines (the
// facade's Start and Stop at once). Either the router took the drain first — Activate is refused and the recorder is
// never called — or the activation first — the recording is whole (header … stop). A recording with a header and no
// stop, or a recorder goroutine Remove cannot stop, fails the test.
func TestActivateRacesNeverStartedDrain(t *testing.T) {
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

// TestSendPayloadRacesRemove: a payload sent while its app is drained and removed is refused or accepted, never a race
// on the app's decoders (run under -race).
func TestSendPayloadRacesRemove(t *testing.T) {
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
