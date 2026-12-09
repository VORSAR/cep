package playback_test

// A recording whose queue overflows: the file the recorder leaves holds whole lines and replays.

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/playback"
	"github.com/vorsar/cep/internal/runtime"
)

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
	p := buildProgram(t, "qa-recorder.cep", keyedRecorderProgram)
	w := &frGated{gate: make(chan struct{})}
	bw := bufio.NewWriterSize(w, 4096)
	app := runtime.FromPlan(p, freshTables(t, p), nil)
	app.Recorder = playback.NewRecorder(bw, p)
	r, err := runtime.Start(runtime.Config{Shards: 1, Now: newSteppingClock(ldT0, rtSec).now, RecordQueue: 64}, []runtime.App{app})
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
		if err := r.SendPayload(ctx, 0, 0, []byte(keyedPayload(int64(i)*rtSec, fmt.Sprintf("k%04d-%s", i, strings.Repeat("x", 40)), 4, 2, ""))); err != nil {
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
