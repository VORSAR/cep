package runtime

// The lifecycle's scheduling-only branches: each is reachable only when two goroutines interleave in one window, so
// each test repeats the race raceRounds times and asserts what every interleaving must give. Run at -cpu 1,4 under
// -race.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// raceRounds is each race's repetitions within one test.
const raceRounds = 64

// Drain racing Remove of an inactive app: the Remove always succeeds; the Drain succeeds or is ErrRemoved.
func TestDrainRacingRemoveOfAnInactiveApp(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	r := oneShardRuntime(t)
	t.Cleanup(func() { closeOrFail(t, r) })
	for range raceRounds {
		id := addPassThroughApp(t, ctx, r)
		rmErr, drErr := raceCalls(t, ctx, func() error { return r.Remove(ctx, id) },
			func() error { _, err := r.Drain(ctx, id); return err })
		if rmErr != nil {
			t.Fatalf("Remove racing Drain: %v; want nil", rmErr)
		}
		if drErr != nil && !errors.Is(drErr, ErrRemoved) {
			t.Fatalf("Drain racing Remove: %v; want nil or ErrRemoved", drErr)
		}
	}
}

// Two Removes of one app: exactly one removes it, the other is ErrRemoved.
func TestRemoveRacingRemove(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	r := oneShardRuntime(t)
	t.Cleanup(func() { closeOrFail(t, r) })
	for range raceRounds {
		id := addPassThroughApp(t, ctx, r)
		e1, e2 := raceCalls(t, ctx, func() error { return r.Remove(ctx, id) }, func() error { return r.Remove(ctx, id) })
		if (e1 == nil) == (e2 == nil) || !errors.Is(errors.Join(e1, e2), ErrRemoved) {
			t.Fatalf("two Removes: %v and %v; want one nil and one ErrRemoved", e1, e2)
		}
	}
}

// A Drain whose deadline passes as the recording's stop is written keeps the recording: the marker is closed before
// Drain's wait, so whichever ready arm the select takes, the recording is not cut.
func TestDrainAtItsDeadlineKeepsARecordingWrittenAsItPassed(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	self := rsSelfID()
	r := oneShardRuntime(t)
	t.Cleanup(func() { r.recordingWait = nil; closeOrFail(t, r) })
	for range raceRounds {
		h := newHeldFlushRecorder(nil)
		h.let()
		app := passThroughApp(t, func(event.Event) error { return nil })
		app.Sinks = nil
		app.Recorder = h
		id := addAndActivate(t, ctx, r, app)
		dctx, cancel := context.WithCancel(ctx)
		r.recordingWait = func() {
			cancel()
			pollUntil(ctx, func() bool { _, s, _ := h.counts(); return s == 1 && isRecorderIdle(self) })
		}
		_, err := r.Drain(dctx, id)
		cancel()
		r.recordingWait = nil
		if err != nil {
			t.Fatalf("Drain at its deadline with the stop written: %v; want nil", err)
		}
		if rs := r.appList()[id].rec.stats(); rs.Failed {
			t.Fatalf("recording %+v; want it kept (the stop was written as the deadline passed)", rs)
		}
		if err := r.Remove(ctx, id); err != nil {
			t.Fatalf("Remove: %v", err)
		}
	}
}

// Close past its deadline returns ctx.Err() whichever ready arm its last wait takes: the goroutines all returned (the
// app's OnRemoved waits for the runtime's own to exit) or the deadline.
func TestCloseAfterItsDeadlineReturnsTheDeadline(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	self := rsSelfID()
	for range raceRounds {
		r := oneShardRuntime(t)
		app := passThroughApp(t, func(event.Event) error { return nil })
		app.OnRemoved = func() { pollUntil(ctx, func() bool { return rsRouters(self) == 0 }) }
		if _, err := r.Add(ctx, app); err != nil {
			t.Fatalf("Add: %v", err)
		}
		if err := r.Close(cancelledCtx()); !errors.Is(err, context.Canceled) {
			t.Fatalf("Close with an expired ctx: %v; want context.Canceled", err)
		}
		closeOrFail(t, r)
	}
}

// Remove's stop reaches the recorder with records still queued: the goroutine writes every one, then flushes, so the
// file holds every record queued before the stop (the drain before it was cut at its deadline).
func TestRemoveWritesEveryRecordQueuedBeforeItsStop(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	r := oneShardRuntime(t)
	t.Cleanup(func() { r.recordingWait = nil; closeOrFail(t, r) })
	for range raceRounds {
		w := newGatedRecorder()
		app := passThroughApp(t, func(event.Event) error { return nil })
		app.Recorder = w
		app.OnRemoved = w.let // the gate opens once the stop is closed: the queue and the stop both ready
		id := addAndActivate(t, ctx, r, app)
		waitOrFail(t, ctx, w.entered, "the recorder never reached its header")
		for i := range 4 {
			if err := r.Send(ctx, id, sourceEvent(i)); err != nil {
				t.Fatalf("Send %d: %v", i, err)
			}
		}
		dctx, cancel := context.WithCancel(ctx)
		r.recordingWait = cancel
		_, err := r.Drain(dctx, id)
		cancel()
		r.recordingWait = nil
		if err != nil {
			t.Fatalf("Drain cut at its deadline: %v; want nil", err)
		}
		if rs := r.appList()[id].rec.stats(); !rs.Failed || !strings.Contains(rs.Err, "incomplete") {
			t.Fatalf("recording %+v after the cut drain; want it marked incomplete", rs)
		}
		if err := r.Remove(ctx, id); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		if lines, flushedAt := w.written(); lines != 6 || flushedAt != 6 {
			t.Fatalf("lines %d, flushed at %d; want 6 and 6 (the header, 4 events, the stop)", lines, flushedAt)
		}
	}
}

// Close that gives up stops the recorder with records still queued: the goroutine writes every one, then flushes.
func TestCloseWritesTheRecordsQueuedWhenItGaveUp(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	for range raceRounds {
		r := oneShardRuntime(t)
		w := newGatedRecorder()
		app := passThroughApp(t, func(event.Event) error { return nil })
		app.Recorder = w
		app.OnRemoved = w.let // the gate opens once the runtime is stopped: the queue and the stop both ready
		id := addAndActivate(t, ctx, r, app)
		waitOrFail(t, ctx, w.entered, "the recorder never reached its header")
		for i := range 4 {
			if err := r.Send(ctx, id, sourceEvent(i)); err != nil {
				t.Fatalf("Send %d: %v", i, err)
			}
		}
		if _, err := r.Stats(ctx); err != nil { // behind the sends in intake order: their records are queued
			t.Fatal(err)
		}
		if err := r.Close(cancelledCtx()); !errors.Is(err, context.Canceled) {
			t.Fatalf("Close with an expired ctx: %v; want context.Canceled", err)
		}
		closeOrFail(t, r)
		if lines, flushedAt := w.written(); lines != 5 || flushedAt != 5 {
			t.Fatalf("lines %d, flushed at %d; want 5 and 5 (the header and 4 events)", lines, flushedAt)
		}
	}
}

// Two Drains of one active app at once, one whose ctx has already ended: the ended one returns context.Canceled, the
// other drains the app, and input is refused after both, whichever Drain takes the run lock first.
func TestTwoDrainsAtOnceOneAlreadyCancelledLeaveTheAppDrained(t *testing.T) {
	t.Parallel()
	ctx := ceilingCtx(t)
	r := oneShardRuntime(t)
	t.Cleanup(func() { closeOrFail(t, r) })
	for range raceRounds {
		id := addAndActivate(t, ctx, r, passThroughApp(t, func(event.Event) error { return nil }))
		live, ended := raceCalls(t, ctx, func() error { _, err := r.Drain(ctx, id); return err },
			func() error { _, err := r.Drain(cancelledCtx(), id); return err })
		if live != nil {
			t.Fatalf("the live Drain: %v; want nil", live)
		}
		if !errors.Is(ended, context.Canceled) {
			t.Fatalf("the Drain whose ctx had ended: %v; want context.Canceled", ended)
		}
		if err := r.Send(ctx, id, sourceEvent(1)); !errors.Is(err, ErrDrained) {
			t.Fatalf("Send after both Drains: %v; want ErrDrained", err)
		}
	}
}
