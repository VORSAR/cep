package runtime_test

// The recorder seen from outside: a recorder that panics fails the recording, and detection goes on.

import (
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/runtime"
)

// panickingRecorder is a Recorder whose Event panics, as a recorder over a broken io.Writer may (a nil buffer, a closed
// compressor); every other call succeeds.
type panickingRecorder struct{ rrDouble }

func (d *panickingRecorder) Event(*event.Event, int64, []byte) error {
	panic("panickingRecorder: the writer broke") //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
}

// TestARecorderPanicFailsTheRecordingAndDetectionGoesOn: when the recording cannot be written, detection goes on. A live run
// whose recorder panics on its first event keeps every alert and reports the recording failed; the runtime recovers
// the panic, so the test runs in-process.
func TestARecorderPanicFailsTheRecordingAndDetectionGoesOn(t *testing.T) {
	t.Parallel()
	ctx := rtCeiling(t)
	var outs atomic.Int64
	r := rtStart(t, runtime.Config{Shards: 1}, rrApp(t, &panickingRecorder{}, func(event.Event) error { outs.Add(1); return nil }))
	for i := range 3 {
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(float64(1+i)), rtStr("a")))
	}
	rtDrain(t, ctx, r, 0)
	rs := rtStats(t, ctx, r).Recording[0]
	if outs.Load() != 3 || !rs.Failed || !strings.Contains(rs.Err, "panicked") {
		t.Errorf("outputs %d, Recording %+v; want 3 outputs and a recording failed by the panic", outs.Load(), rs)
	}
}
