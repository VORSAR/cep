package playback_test

// A recording that falls behind: a blocked writer never slows detection, and a full queue ends the recording.

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
	"github.com/vorsar/cep/internal/runtime"
)

// bdStuck is a writer whose second Write blocks until release is closed.
type bdStuck struct {
	mu      sync.Mutex
	n       int
	release chan struct{}
}

func (w *bdStuck) Write(b []byte) (int, error) {
	w.mu.Lock()
	w.n++
	n := w.n
	w.mu.Unlock()
	if n == 2 {
		<-w.release
	}
	return len(b), nil
}

// TestARecordingThatFallsBehindStops: a writer that blocks never
// slows detection — the recorder writes on its own goroutine behind a bounded queue, a full queue ends the recording,
// counted and reported, and every alert still goes out. The drain waits for the stalled recording's queued records
// only until its own deadline, then succeeds.
func TestARecordingThatFallsBehindStops(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "qa-recorder.cep", keyedRecorderProgram)
	w := &bdStuck{release: make(chan struct{})}
	var mu sync.Mutex
	outs := 0
	all := make(chan struct{})
	okStream := streamIndex(t, p, "OK")
	var sinks []runtime.SinkBinding
	for i, s := range p.Streams {
		if s.Derived {
			sinks = append(sinks, runtime.SinkBinding{Stream: i, Sink: func(e event.Event) error {
				if e.StreamID == okStream {
					mu.Lock()
					outs++
					if outs == 20 {
						close(all)
					}
					mu.Unlock()
				}
				return nil
			}})
		}
	}
	app := runtime.FromPlan(p, freshTables(t, p), sinks)
	app.Recorder = playback.NewRecorder(w, p)
	r, err := runtime.Start(runtime.Config{Shards: 1, Now: newSteppingClock(ldT0, rtSec).now, RecordQueue: 4}, []runtime.App{app})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	defer func() {
		close(w.release)
		if err := r.Close(ctx); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	for i := range 20 {
		if err := r.SendPayload(ctx, 0, 0, []byte(keyedPayload(int64(i)*2*rtMin, "a", 4, 2, ""))); err != nil {
			t.Fatalf("SendPayload %d: %v", i, err)
		}
	}
	// every alert out, waited for by state under ctx's 60 s cap: the 300 ms below then bounds only what it is about,
	// how long the drain waits for the stalled recording
	select {
	case <-all:
	case <-ctx.Done():
		t.Fatalf("waiting for Keyed's 20 alerts: %v", ctx.Err())
	}
	dctx, dcancel := context.WithTimeout(ctx, 300*time.Millisecond) // the drain's deadline: the stalled recording holds it no longer
	defer dcancel()
	if _, err := r.Drain(dctx, 0); err != nil {
		t.Fatalf("Drain: %v (a stalled recording holds the drain only until its deadline)", err)
	}
	st, err := r.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	got := outs
	mu.Unlock()
	if got != 20 {
		t.Errorf("Keyed gave %d alerts; want 20 (detection waits at most 100 ms for a stalled recording, once)", got)
	}
	if len(st.Recording) != 1 || !st.Recording[0].Failed || !strings.Contains(st.Recording[0].Err, "queue full") {
		t.Errorf("Recording %+v; want Failed with a queue-full message", st.Recording)
	}
}
