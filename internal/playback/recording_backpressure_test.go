package playback_test

// A recording that falls behind: a blocked writer never slows detection, a full queue ends the recording, and the file
// the recorder leaves holds whole lines and replays.

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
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
	p := buildProgram(t, "recorder.cep", keyedRecorderProgram)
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
	r, err := runtime.Start(runtime.Config{Shards: 1, Now: newSteppingClock(pastEveryDate, ldSec).now, RecordQueue: 4}, []runtime.App{app})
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
		if err := r.SendPayload(ctx, 0, 0, []byte(keyedPayload(int64(i)*2*ldMin, "a", 4, 2, ""))); err != nil {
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

// frGated is a writer whose writes wait until gate is closed.
type frGated struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	gate chan struct{}
}

func (w *frGated) Write(b []byte) (int, error) {
	<-w.gate
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(b)
}

// TestARecordingThatOverflowsStaysReadable: when the queue fills, the
// recording ends after the records already queued — the recorder writes every one of them and flushes, so the file
// holds whole lines only, Records counts them, the message names the last record queued, and the file replays.
func TestARecordingThatOverflowsStaysReadable(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "recorder.cep", keyedRecorderProgram)
	w := &frGated{gate: make(chan struct{})}
	bw := bufio.NewWriterSize(w, 4096)
	app := runtime.FromPlan(p, freshTables(t, p), nil)
	app.Recorder = playback.NewRecorder(bw, p)
	r, err := runtime.Start(runtime.Config{Shards: 1, Now: newSteppingClock(ldT0, ldSec).now, RecordQueue: 64}, []runtime.App{app})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	released, closed := false, false
	defer func() { // a failure before the end still releases the writer, then closes the runtime: goleak sees no leak
		if !released {
			close(w.gate)
		}
		if !closed {
			if err := r.Close(ctx); err != nil {
				t.Errorf("Close: %v", err)
			}
		}
	}()
	for i := range 2000 {
		if err := r.SendPayload(ctx, 0, 0, []byte(keyedPayload(int64(i)*ldSec, fmt.Sprintf("k%04d-%s", i, strings.Repeat("x", 40)), 4, 2, ""))); err != nil {
			t.Fatal(err)
		}
	}
	close(w.gate)
	released = true
	if _, err := r.Drain(ctx, 0); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	st, err := r.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	err = r.Close(ctx)
	closed = true
	if err != nil {
		t.Fatal(err)
	}
	text := w.buf.String()
	if len(st.Recording) != 1 {
		t.Fatalf("Stats.Recording %+v; want one recording", st.Recording)
	}
	rs := st.Recording[0]
	if !rs.Failed || !strings.Contains(rs.Err, "queue full") || rs.Records != int64(strings.Count(text, "\n")) || !strings.HasSuffix(text, "\n") ||
		!strings.Contains(rs.Err, fmt.Sprintf("queue full after record %d:", rs.Records)) {
		t.Fatalf("Recording %+v; the file has %d lines, ends with a newline: %v; want Failed (queue full), Records = lines, whole lines, the message naming record Records",
			rs, strings.Count(text, "\n"), strings.HasSuffix(text, "\n"))
	}
	rd := ldReader(t, playbackAppOf(p), text)
	for {
		_, err := rd.Next()
		if ldEOF(err) {
			break
		}
		if err != nil {
			t.Fatalf("the overflowed recording does not read back: %v", err)
		}
	}
}
