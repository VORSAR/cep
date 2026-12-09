package runtime_test

// The recorder seen from outside: it is called once per intake item in intake order, its first error or a queue it
// does not keep up with ends the recording, a recorder that panics fails the recording, and detection goes on.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

const rrGood = `{"k":"a","ts":"2026-01-01T10:00:01Z"}`

// TestRecorderRecordsTheIntake: the recorder goroutine gets the header, then one call per intake item in intake order —
// an event, a rejected payload, a table write that succeeded, a tick — and the stop at the drain; Records counts every
// line; a drained app's later payloads count in AfterDrain, recorded or not.
func TestRecorderRecordsTheIntake(t *testing.T) {
	t.Parallel()
	ctx := rtCeiling(t)
	d := &rrDouble{}
	r := rtStart(t, runtime.Config{Shards: 2}, rrApp(t, d, func(event.Event) error { return nil }))
	for _, p := range []string{rrGood, `{"ts":"2026-01-01T10:00:02Z"}`} {
		if err := r.SendPayload(ctx, 0, 0, []byte(p)); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.TableWrite(ctx, 0, 0, runtime.TablePut, [][]event.Value{{rtStr("x")}}); err != nil {
		t.Fatal(err)
	}
	if err := r.TableWrite(ctx, 0, 0, runtime.TablePut, [][]event.Value{{rtInt(1)}}); err == nil {
		t.Error("a wrong-typed row was written; want an error (and no record)")
	}
	if err := r.Tick(ctx, rtAt(100)); err != nil {
		t.Fatal(err)
	}
	rtDrain(t, ctx, r, 0)
	if err := r.SendPayload(ctx, 0, 0, []byte(rrGood)); !errors.Is(err, runtime.ErrDrained) {
		t.Errorf("SendPayload after the drain: %v; want ErrDrained", err)
	}
	if want := []string{"header", "event", "rejected", "table", "tick", "stop"}; !slices.Equal(d.log(), want) {
		t.Errorf("calls %v; want %v", d.log(), want)
	}
	st := rtStats(t, ctx, r)
	if rs := st.Recording[0]; rs.Failed || rs.Records != 6 {
		t.Errorf("Recording %+v; want 6 records, not failed", rs)
	}
	if ss := st.Streams[0][0]; ss.Rejected != 1 {
		t.Errorf("Streams %+v; want S's Rejected 1", ss)
	}
}

// TestRecorderErrorEndsTheRecording: the recorder's first error ends the recording — it is never called again — and the
// app goes on.
func TestRecorderErrorEndsTheRecording(t *testing.T) {
	t.Parallel()
	ctx := rtCeiling(t)
	d := &rrDouble{failAt: 2}
	var outs atomic.Int64
	r := rtStart(t, runtime.Config{Shards: 1}, rrApp(t, d, func(event.Event) error { outs.Add(1); return nil }))
	for i := range 4 {
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(float64(1+i)), rtStr("a")))
	}
	rtDrain(t, ctx, r, 0) // every output through its sink when it returns
	if n := outs.Load(); n != 4 {
		t.Errorf("%d outputs; want 4: detection goes on after the recording failed", n)
	}
	if got := d.log(); len(got) != 2 {
		t.Errorf("calls %v; want 2: the header, then the failing event", got)
	}
	if rs := rtStats(t, ctx, r).Recording[0]; !rs.Failed || rs.Records != 1 || !strings.Contains(rs.Err, "disk is full") {
		t.Errorf("Recording %+v; want Failed, Records 1, the error", rs)
	}
}

// TestRecorderQueueFullEndsTheRecording: a recorder that does not keep up holds the router at most 100 ms at a full
// queue, then ends the recording, named; the records already queued are still written and flushed, and Close stops the
// goroutine once the recorder returns; Close flushes a recorder that has Flush.
func TestRecorderQueueFullEndsTheRecording(t *testing.T) {
	t.Parallel()
	d := &rrDouble{hold: make(chan struct{})}
	r, err := runtime.Start(runtime.Config{Shards: 1, Now: rtNow, RecordQueue: 2}, []runtime.App{rrApp(t, d, func(event.Event) error { return nil })})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for i := range 6 {
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(float64(1+i)), rtStr("a")))
	}
	st := rtStats(t, ctx, r)
	if rs := st.Recording[0]; !rs.Failed || !strings.Contains(rs.Err, "recording queue full after record") {
		t.Errorf("Recording %+v; want Failed: queue full", rs)
	}
	close(d.hold)
	if err := r.Close(ctx); err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.flushed == 0 || slices.Contains(d.calls, "stop") {
		t.Errorf("Flush called %d times, calls %v; want the queued records written and flushed, no stop", d.flushed, d.calls)
	}
	d2 := &rrDouble{}
	r2, err := runtime.Start(runtime.Config{Shards: 1, Now: rtNow}, []runtime.App{rrApp(t, d2, func(event.Event) error { return nil })})
	if err != nil {
		t.Fatal(err)
	}
	rtSend(t, ctx, r2, 0, rtEv(0, rtAt(1), rtStr("a")))
	if err := r2.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if d2.flushed != 1 {
		t.Errorf("Flush called %d times at Close without a drain; want 1", d2.flushed)
	}
}
