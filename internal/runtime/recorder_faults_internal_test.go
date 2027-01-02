package runtime

// What a fault of the Recorder's writer does to the recording: an error or a panic, whatever its own methods do, ends
// the recording with a text, the process and the app go on, and the first cause stays. Internal: the forced orders
// need the recording's lock, its settled channel and its steps one at a time. Prefix: rf.

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"sync"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// rfSelfPanicking is an error, and a value to panic with, whose text cannot be made: Error panics with the error
// itself, so whoever recovers that panic and asks for its text meets the same panic again.
type rfSelfPanicking struct{}

func (e rfSelfPanicking) Error() string {
	panic(e) //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S4.1b-2
}

// rfSelfPanickingText is rfSelfPanicking for a value that is no error but has a String method.
type rfSelfPanickingText struct{}

func (s rfSelfPanickingText) String() string {
	panic(s) //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S4.1b-2
}

// rfReturn is a writer's fault that returns err, rfPanic one that panics with value.
func rfReturn(err error) func() error { return func() error { return err } }

func rfPanic(value any) func() error {
	return func() error {
		panic(value) //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S4.1b-2
	}
}

// rfFaults are the writer's faults, each with the text the recording must give. A fault whose own text cannot be made,
// or is empty, is named by its type.
var rfFaults = []struct {
	name  string
	fault func() error
	text  string
}{
	{"returns an error", rfReturn(errors.New("the disk is full")), "the disk is full"},
	{"returns an error without a text", rfReturn(errors.New("")), "*errors.errorString"},
	{"returns a typed nil", rfReturn((*fs.PathError)(nil)), "*fs.PathError"},
	{"returns an error that panics with itself", rfReturn(rfSelfPanicking{}), "runtime.rfSelfPanicking"},
	{"panics with a text", rfPanic("the writer broke"), "runtime: the recorder panicked: the writer broke"},
	{"panics with an error", rfPanic(errors.New("closed")), "runtime: the recorder panicked: closed"},
	{"panics with a typed nil", rfPanic((*fs.PathError)(nil)), "runtime: the recorder panicked: *fs.PathError"},
	{"panics with an error that panics with itself", rfPanic(rfSelfPanicking{}),
		"runtime: the recorder panicked: runtime.rfSelfPanicking"},
	{"panics with a value whose text panics with itself", rfPanic(rfSelfPanickingText{}),
		"runtime: the recorder panicked: runtime.rfSelfPanickingText"},
}

// rfPlace is the call of a faultyRecorder that fails.
type rfPlace string

const (
	rfHeader rfPlace = "header"
	rfEvent  rfPlace = "event"
	rfFlush  rfPlace = "flush"
)

// faultyRecorder is a gatedRecorder whose every call at one place fails as fault does, counted, and writes no line.
type faultyRecorder struct {
	*gatedRecorder
	at     rfPlace
	fault  func() error
	faults int // guarded by gatedRecorder's mu
}

func newFaultyRecorder(at rfPlace, fault func() error) *faultyRecorder {
	return &faultyRecorder{gatedRecorder: newGatedRecorder(), at: at, fault: fault}
}

func (f *faultyRecorder) fail() error {
	f.enter()
	<-f.gate
	f.mu.Lock()
	f.faults++
	f.mu.Unlock()
	return f.fault()
}

func (f *faultyRecorder) Header(start int64) error {
	if f.at == rfHeader {
		return f.fail()
	}
	return f.gatedRecorder.Header(start)
}

func (f *faultyRecorder) Event(e *event.Event, arrival int64, payload []byte) error {
	if f.at == rfEvent {
		return f.fail()
	}
	return f.gatedRecorder.Event(e, arrival, payload)
}

func (f *faultyRecorder) Flush() error {
	if f.at == rfFlush {
		return f.fail()
	}
	return f.gatedRecorder.Flush()
}

// faulted is how often a call has failed.
func (f *faultyRecorder) faulted() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.faults
}

// rfRoom is a recording queue that no test here fills, however late the recorder goroutine runs: a recording holds at
// most the header, one event, the stop and the drain's marker.
const rfRoom = 8

// rfRecorded is a one-shard runtime with one activated app recording on rec through a queue of queue records, whose
// deadline at a full queue has always passed already.
func rfRecorded(t *testing.T, ctx context.Context, rec Recorder, queue int) (*Runtime, AppID, *recQ) {
	t.Helper()
	r, err := New(Config{Shards: 1, RecordQueue: queue, Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	r.recTimer = rwPassed
	app := passThroughApp(t, func(event.Event) error { return nil })
	app.Recorder = rec
	id := addAndActivate(t, ctx, r, app)
	return r, id, r.appList()[id].rec
}

// rfSend sends events and returns once the router has handled them, so their records are queued or refused.
func rfSend(t *testing.T, ctx context.Context, r *Runtime, id AppID, events int) {
	t.Helper()
	for i := range events {
		if err := r.Send(ctx, id, sourceEvent(i)); err != nil {
			t.Fatalf("Send %d: %v", i, err)
		}
	}
	if _, err := r.Stats(ctx); err != nil {
		t.Fatalf("Stats: %v", err)
	}
}

// rfWaysOut are the three ways a recording comes to its last flush. Each records the header and events on rec, lets
// the writer go and returns what the recording says once the goroutine has returned or the recording is final.
var rfWaysOut = []struct {
	name string
	run  func(t *testing.T, ctx context.Context, rec *faultyRecorder) RecordingStats
	// the records written before the fault at each place
	records map[rfPlace]int64
	cause   string // the recording had ended before the writer was let go: the text that stays; empty: the fault's
}{
	{name: "the app's removal", run: rfRemove, records: map[rfPlace]int64{rfHeader: 0, rfEvent: 1, rfFlush: 3}},
	{name: "a full queue", run: rfOverflow, records: map[rfPlace]int64{rfHeader: 0, rfEvent: 1, rfFlush: 3},
		cause: "runtime: recording queue full after record 3: the recording stopped; detection goes on"},
	{name: "a Close that gave up", run: rfGiveUpClose, records: map[rfPlace]int64{rfHeader: 0, rfEvent: 1, rfFlush: 2}},
}

// rfRemove records the header, an event and the stop, and removes the app: its removal flushes.
func rfRemove(t *testing.T, ctx context.Context, rec *faultyRecorder) RecordingStats {
	t.Helper()
	rec.let()
	r, id, _ := rfRecorded(t, ctx, rec, rfRoom)
	t.Cleanup(func() { closeOrFail(t, r) })
	rfSend(t, ctx, r, id, 1)
	if _, err := r.Drain(ctx, id); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	if err := r.Remove(ctx, id); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	st, err := r.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	return st.Recording[id]
}

// rfOverflow holds the writer in its first call while two events fill the queue and a third ends the recording.
func rfOverflow(t *testing.T, ctx context.Context, rec *faultyRecorder) RecordingStats {
	t.Helper()
	r, id, q := rfRecorded(t, ctx, rec, 2)
	t.Cleanup(func() { rec.let(); closeOrFail(t, r) })
	waitOrFail(t, ctx, rec.entered, "the recorder never reached its first call")
	rfSend(t, ctx, r, id, 3)
	rec.let()
	waitOrFail(t, ctx, q.settled, "the overflowed recording never settled")
	if err := r.Close(ctx); err != nil { // the goroutine's last flush: a writer that has failed is not called again
		t.Fatalf("Close: %v", err)
	}
	return q.stats()
}

// rfGiveUpClose holds the writer in its first call while a Close whose context has ended gives up on it. Stats
// answers no more then, so the recording is read from the queue.
func rfGiveUpClose(t *testing.T, ctx context.Context, rec *faultyRecorder) RecordingStats {
	t.Helper()
	r, id, q := rfRecorded(t, ctx, rec, rfRoom)
	t.Cleanup(func() { rec.let(); closeOrFail(t, r) })
	waitOrFail(t, ctx, rec.entered, "the recorder never reached its first call")
	rfSend(t, ctx, r, id, 1)
	if err := r.Close(cancelledCtx()); !errors.Is(err, context.Canceled) {
		t.Fatalf("Close with an ended context: %v; want context.Canceled", err)
	}
	rec.let()
	waitOrFail(t, ctx, q.returned, "the recorder goroutine never returned")
	return q.stats()
}

// TestAWritersFaultEndsItsRecordingAndNothingElse: an error or a panic of the recording's writer, in the header, in an
// event and in the last flush, on all three ways out, fails the recording with a text. The process, the drain and the
// removal go on, the writer is not called again, and a recording that had already ended keeps its own cause.
func TestAWritersFaultEndsItsRecordingAndNothingElse(t *testing.T) {
	t.Parallel()
	for _, way := range rfWaysOut {
		for _, at := range []rfPlace{rfHeader, rfEvent, rfFlush} {
			for _, f := range rfFaults {
				t.Run(way.name+"/"+string(at)+" "+f.name, func(t *testing.T) {
					t.Parallel()
					rec := newFaultyRecorder(at, f.fault)
					got := way.run(t, ceilingCtx(t), rec)
					want := RecordingStats{Records: way.records[at], Failed: true, Err: f.text}
					if way.cause != "" {
						want.Err = way.cause
					}
					if got != want {
						t.Errorf("the recording: %+v; want %+v", got, want)
					}
					if n := rec.faulted(); n != 1 {
						t.Errorf("the writer failed %d times; want once: it is not called after its failure", n)
					}
				})
			}
		}
	}
}

// rfHeldError is an error whose Error closes asked and then waits for answer.
type rfHeldError struct{ asked, answer chan struct{} }

func (e rfHeldError) Error() string {
	close(e.asked)
	<-e.answer
	return "the disk is full"
}

// isFailingUnderHeldLock says a recorder goroutine that creator's call started waits for its recording's lock in fail.
func isFailingUnderHeldLock(creator string) bool {
	for _, s := range rsStacks() {
		if strings.Contains(s, "internal/runtime.(*recQ).fail(") && strings.Contains(s, "sync.(*Mutex).") &&
			strings.Contains(s, " in goroutine "+creator+"\n") {
			return true
		}
	}
	return false
}

// TestARecordingFailsBeforeItSettles: whoever waits for settled reads the failure in Stats. The order is forced twice.
// While the error makes its text, the recording is not settled and its lock is free, so Stats does not wait for the
// writer's own code. Then the test holds the lock: the goroutine waits for it to publish the failure, and the
// recording is still not settled.
func TestARecordingFailsBeforeItSettles(t *testing.T) {
	t.Parallel()
	ctx, self := ceilingCtx(t), rsSelfID()
	held := rfHeldError{asked: make(chan struct{}), answer: make(chan struct{})}
	answer := sync.OnceFunc(func() { close(held.answer) })
	rec := newFaultyRecorder(rfHeader, rfReturn(held))
	rec.let()
	r, _, q := rfRecorded(t, ctx, rec, rfRoom)
	t.Cleanup(func() { closeOrFail(t, r) })
	t.Cleanup(answer)
	waitOrFail(t, ctx, held.asked, "nobody asked the writer's error for its text")
	isSettled := func() bool {
		select {
		case <-q.settled:
			return true
		default:
			return false
		}
	}
	if isSettled() {
		t.Error("the recording is settled while its error still makes its text; want it settled after its failure")
	}
	if !q.mu.TryLock() {
		t.Fatal("the recording's lock is held while the writer's error makes its text; want it free, for Stats")
	}
	answer()
	isWaiting := pollUntil(ctx, func() bool { return isFailingUnderHeldLock(self) })
	settledFirst, failed := isSettled(), q.failed
	q.mu.Unlock()
	if !isWaiting {
		t.Fatal("the goroutine never came to publish the failure: the ceiling")
	}
	if settledFirst || failed {
		t.Errorf("before the failure could be published: settled %t, failed %t; want neither", settledFirst, failed)
	}
	waitOrFail(t, ctx, q.settled, "the failed recording never settled")
	if got, want := q.stats(), (RecordingStats{Failed: true, Err: "the disk is full"}); got != want {
		t.Errorf("the settled recording: %+v; want %+v", got, want)
	}
}

// rfHeldEvents is a gatedRecorder whose header passes the closed gate, so its first held call is an event's.
type rfHeldEvents struct{ *gatedRecorder }

func (h rfHeldEvents) Header(int64) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lines++
	return nil
}

// rfLive is a recording held in its first event, with the header written.
func rfLive(t *testing.T, ctx context.Context) (*gatedRecorder, *Runtime, AppID) {
	t.Helper()
	w := newGatedRecorder()
	r, id, _ := rfRecorded(t, ctx, rfHeldEvents{w}, rfRoom)
	rfSend(t, ctx, r, id, 1)
	waitOrFail(t, ctx, w.entered, "the recorder never reached the event")
	return w, r, id
}

// TestRecordsStaysAtTheDrainsCut: Records is the count of the lines written when the drain's deadline cut the
// recording off, and stays it once the writer goes on: what is queued is still written and flushed, and not counted.
func TestRecordsStaysAtTheDrainsCut(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		held  func(*testing.T, context.Context) (*gatedRecorder, *Runtime, AppID)
		atCut int64 // the lines written at the cut
		lines int   // the lines written in the end
	}{
		{"a live recording", rfLive, 1, 3}, // the header; the event and the stop after it
		{"a recording that a full queue ended", overflowedRecording, 0, 65},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ctx := ceilingCtx(t)
			w, r, id := c.held(t, ctx)
			t.Cleanup(func() { w.let(); closeOrFail(t, r) })
			dctx, cancel := context.WithCancel(ctx) // the drain's deadline passes once it waits for the recording
			defer cancel()
			r.recordingWait = cancel
			if _, err := r.Drain(dctx, id); err != nil {
				t.Fatalf("Drain: %v; want success at its deadline", err)
			}
			r.recordingWait = nil
			records := func() int64 {
				st, err := r.Stats(ctx)
				if err != nil {
					t.Fatalf("Stats: %v", err)
				}
				if rs := st.Recording[id]; !rs.Failed || !strings.Contains(rs.Err, "incomplete") {
					t.Errorf("Recording %+v after the cut; want Failed, incomplete", rs)
				}
				return st.Recording[id].Records
			}
			atCut := records()
			w.let()
			if err := r.Remove(ctx, id); err != nil { // returns once the recorder goroutine has
				t.Fatalf("Remove: %v", err)
			}
			if after := records(); atCut != c.atCut || after != c.atCut {
				t.Errorf("Records %d at the cut and %d once the writer had finished; want %d and %d", atCut, after, c.atCut,
					c.atCut)
			}
			if lines, flushedAt := w.written(); lines != c.lines || flushedAt != c.lines {
				t.Errorf("%d lines written, flushed after line %d; want %d, flushed after the last", lines, flushedAt, c.lines)
			}
		})
	}
}

// TestAFailedRecordingKeepsItsFirstCause: whatever ends the recording first is what Stats names. A drain's cut is
// added to an earlier cause; a writer's fault after another cause is not.
func TestAFailedRecordingKeepsItsFirstCause(t *testing.T) {
	t.Parallel()
	const (
		full     = "runtime: recording queue full after record 1: the recording stopped; detection goes on"
		cutOff   = "runtime: the recording's stop was not written before the drain's deadline: the recording is incomplete"
		cutLater = "; its queued records were not written before the drain's deadline: the recording is incomplete"
	)
	overflow := func(q *recQ) { q.put(recItem{kind: rTick}); q.put(recItem{kind: rTick}) } // the queue holds one
	write := func(q *recQ) { q.handle(recItem{kind: rEvent}) }
	for _, c := range []struct {
		name  string
		at    rfPlace // the writer's fault
		steps []func(*recQ)
		want  string
	}{
		{"a full queue, then a failing flush", rfFlush, []func(*recQ){overflow, (*recQ).flush}, full},
		{"a full queue, then a failing write", rfEvent, []func(*recQ){overflow, write}, full},
		{"a full queue, then the cut, then a failing flush", rfFlush, []func(*recQ){overflow, (*recQ).cut, (*recQ).flush},
			full + cutLater},
		{"a failing write, then the cut", rfEvent, []func(*recQ){write, (*recQ).cut}, "the disk is full" + cutLater},
		{"a failing write, then the last flush", rfEvent, []func(*recQ){write, (*recQ).flush}, "the disk is full"},
		{"the cut, then a failing flush", rfFlush, []func(*recQ){(*recQ).cut, (*recQ).flush}, cutOff},
		{"the cut, then a failing write", rfEvent, []func(*recQ){(*recQ).cut, write}, cutOff},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rec := newFaultyRecorder(c.at, rfReturn(errors.New("the disk is full")))
			rec.let()
			q := newRecQ(rec, 1, rwPassed, make(chan struct{}))
			for _, step := range c.steps {
				step(q)
			}
			if got, want := q.stats(), (RecordingStats{Failed: true, Err: c.want}); got != want {
				t.Errorf("the recording: %+v; want %+v", got, want)
			}
			if n := rec.faulted(); n != 1 {
				t.Errorf("the writer failed %d times; want once", n)
			}
		})
	}
}
