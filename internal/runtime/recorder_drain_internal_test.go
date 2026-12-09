package runtime

// Drain and a stopped recording's queue: Drain waits for the records queued before the recording stopped, so a
// recording that overflowed is whole once Drain returns (internal/playback's TestARecordingThatOverflowsStaysReadable
// reads one back). Internal: the gate on the Recorder opens only once Drain waits for the recording, through the
// recordingWait seam, which a test outside the package cannot set. Prefix: rd.

import (
	"context"
	"strings"
	"sync"
	"testing"
)

// TestDrainWaitsForAStoppedRecordingsQueuedRecords: when the queue fills, the recording ends after the records already
// queued; the recorder still writes every one of them and flushes, and Drain returns only once it has, so Stats after
// Drain counts them. The timing is forced: the Recorder is held inside its first write while the
// router fills the queue past its 64 records, and the gate opens only once Drain waits for the recording (the seam)
// or, with a Drain that does not wait, after the Stats cut — then Records reads 0 against the 65 lines the recorder
// writes before Close returns.
func TestDrainWaitsForAStoppedRecordingsQueuedRecords(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	w, r, id := overflowedRecording(t, ctx)
	waiting := make(chan struct{})
	r.recordingWait = sync.OnceFunc(func() { close(waiting) }) // Close drains again: the seam fires once
	go func() {
		select {
		case <-waiting: // Drain waits for the recording: let it write
		case <-ctx.Done():
		}
		w.let()
	}()
	if _, err := r.Drain(ctx, id); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	st, err := r.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w.let() // a Drain that returned without waiting left the recorder held: Close still needs it to finish
	if err := r.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	lines, flushedAt := w.written()
	rs := st.Recording[id]
	if !rs.Failed || !strings.Contains(rs.Err, "queue full") || lines != 65 || rs.Records != int64(lines) || flushedAt != lines {
		t.Fatalf("Recording %+v after Drain; the recorder wrote %d lines, flushed after line %d; want Failed (queue full), 65 lines = Records, flushed after the last",
			rs, lines, flushedAt)
	}
}

// TestDrainMarksAStoppedRecordingIncompleteAtItsDeadline: at the drain's deadline a stopped recording still flushing is
// marked incomplete like a live one, and the drain succeeds. The recording stopped on a full queue and the writer is
// never let through before the Stats cut; Drain with its own deadline returns nil; Stats then reads Failed, an error
// naming the full queue and the deadline's cut, and Records = the lines written at the cut, none. Close still waits for
// the recorder, let through at the end.
func TestDrainMarksAStoppedRecordingIncompleteAtItsDeadline(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	w, r, id := overflowedRecording(t, ctx)
	dctx, cancel := context.WithCancel(ctx) // the drain's deadline is cancel, called by recordingWait after the barrier
	defer cancel()
	r.recordingWait = cancel
	if _, err := r.Drain(dctx, id); err != nil {
		t.Fatalf("Drain: %v; want success at its deadline", err)
	}
	r.recordingWait = nil
	st, err := r.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	lines, _ := w.written()
	w.let()
	if err := r.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	rs := st.Recording[id]
	if !rs.Failed || !strings.Contains(rs.Err, "queue full") || !strings.Contains(rs.Err, "deadline") || !strings.Contains(rs.Err, "incomplete") || lines != 0 || rs.Records != int64(lines) {
		t.Fatalf("Recording %+v after Drain at its deadline; the recorder had written %d lines; want Failed, an error naming the full queue and the deadline's cut (incomplete), Records = 0 lines",
			rs, lines)
	}
}
