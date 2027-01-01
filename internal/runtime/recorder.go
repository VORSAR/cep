package runtime

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/vorsar/cep/internal/event"
)

// recKind is a recording record's kind.
type recKind uint8

const (
	rHeader recKind = iota + 1
	rEvent
	rRejected
	rTick
	rTable
	rStop
	rMarker   // a drain's flush marker: closed when every record before it has been handed to the Recorder
	rBatchEnd // a source's batch-close signal
)

// recItem is one record on an app's recording queue. Everything in it is immutable once put: the
// Event is a copy whose Values the router and the shards only read; payload and rows are the record's own.
type recItem struct {
	kind    recKind
	ev      event.Event
	arrival int64
	payload []byte
	stream  int
	fault   *event.DecodeError
	table   int
	op      TableOp
	rows    [][]event.Value
	marker  chan struct{}
	batch   string // rBatchEnd
}

// recQ is one app's recording: a bounded
// queue the router puts records on, waiting at a full queue at most recWait for the recorder goroutine to take one
// (wait), drained in order by the app's recorder goroutine, the only caller of the Recorder. A full queue the recorder
// does not empty within recWait, or the Recorder's first error or panic ends the recording for good: the app goes on.
// After a full queue the goroutine still writes every record already queued, then flushes, so the file holds whole
// lines, and a drain waits for that through settled, so Stats after a drain counts them.
type recQ struct {
	q        chan recItem
	rec      Recorder
	overflow chan int64    // the router's one signal that the queue filled: the records queued before it
	stop     chan struct{} // closed by Remove's router step: write what is queued, flush, return
	returned chan struct{} // closed by the goroutine when it returns
	// closed by the goroutine once an ended recording's output is final: the records queued before a full queue written
	// and flushed, or the Recorder's failure
	settled chan struct{}

	timer  recTimer        // the router's: arms a full queue's deadline (wallTimer; a test's own)
	halted <-chan struct{} // the runtime's stopped, closed by Close: a waiting router gives up at once

	// the router's: the recording has ended (a full queue the recorder did not empty within recWait, Close during that
	// wait, or it saw the goroutine fail); put nothing more
	ended  bool
	queued int64 // the router's: records put

	broken    bool // the goroutine's: the Recorder failed or panicked, in a flush too; it is never called again (end)
	isSettled bool // the goroutine's: settled is closed

	mu      sync.Mutex // guards the results, read by Stats outside the cut
	records int64      // the records written, until the cut
	failed  bool       // the recording has ended: a full queue (set by the router at once) or the Recorder's failure
	err     string
	cutOff  bool // a drain's deadline cut the recording off while it still had writes to make (cut, once)
}

// recWait is the longest the router waits at a full recording queue for one record: it parks on the queue until the
// recorder goroutine takes a record, which queues this one, or until recWait has passed, when the recording ends. A
// Recorder blocked on disk or network costs one recWait, once: the recording has then ended and every later put returns
// at once. A Recorder that keeps taking records, however slowly, is waited for record by record: the router then runs
// at its pace.
const recWait = 100 * time.Millisecond

// recTimer arms one wait's deadline at a full recording queue: expired receives once d has passed; release frees the
// timer early and reports whether it stopped it. The runtime's is wallTimer; the package's tests set Runtime.recTimer
// to their own.
type recTimer func(d time.Duration) (expired <-chan time.Time, release func() bool)

// wallTimer is the runtime's recTimer: a wall-clock timer. time.NewTimer, not time.After, which the package does not
// use (TestNoSleepOrPollingInRuntime); release stops it, so a wait that ends early leaves no timer behind.
func wallTimer(d time.Duration) (<-chan time.Time, func() bool) {
	t := time.NewTimer(d)
	return t.C, t.Stop
}

func newRecQ(rec Recorder, capacity int, timer recTimer, halted <-chan struct{}) *recQ {
	return &recQ{q: make(chan recItem, capacity), rec: rec, overflow: make(chan int64, 1), stop: make(chan struct{}),
		returned: make(chan struct{}), settled: make(chan struct{}), timer: timer, halted: halted}
}

// drainStop is the router's drain step: it queues the recording's stop and a marker closed once the stop is written,
// and returns the marker for Drain to wait on. A recording that has ended (a full queue, the Recorder's failure) takes
// neither; Drain then waits on settled, so a stopped recording's queued records are written and flushed before Drain
// returns and Stats counts every one of them. Nil: no recording.
func (q *recQ) drainStop() chan struct{} {
	if q == nil {
		return nil
	}
	if q.put(recItem{kind: rStop}) {
		if m := make(chan struct{}); q.put(recItem{kind: rMarker, marker: m}) {
			return m
		}
	}
	return q.settled
}

// put is the router's hand-over; it reports whether the record was queued. At a full queue it waits (wait) at most
// recWait for the recorder goroutine to take a record; if none is taken, the recording ends, with the record it could
// not take named.
func (q *recQ) put(it recItem) bool {
	if q == nil || q.ended {
		return false
	}
	if q.isFailed() {
		q.ended = true
		return false
	}
	select {
	case q.q <- it:
		q.queued++
		return true
	default:
		if q.wait(it) {
			return true
		}
		q.ended = true
		q.fail(fmt.Sprintf("runtime: recording queue full after record %d: the recording stopped; detection goes on",
			q.queued))
		q.overflow <- q.queued // once: ended stops every later put; the goroutine writes what is queued
		return false
	}
}

// wait is put's step at a full queue: the router parks on
// the send until the recorder goroutine takes a record — that receive moves this record into the freed slot and wakes
// the router — or until recWait has passed, or until Close stops the runtime. While it waits the router is not
// runnable, so a runnable recorder gets the processor whatever the scheduler picks. False: the record was not queued.
func (q *recQ) wait(it recItem) bool {
	expired, release := q.timer(recWait)
	defer release()
	select {
	case q.q <- it:
		q.queued++
		return true
	case <-expired:
		return false
	case <-q.halted:
		return false
	}
}

func (q *recQ) fail(msg string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.failed {
		q.failed, q.err = true, msg
	}
}

// cut is a drain's deadline passing while the recording still has writes to make — a live one its stop, an ended one
// the records queued before its end: the recording is marked incomplete,
// once. An ended recording keeps its cause, the cut appended; Records stays what was written at the cut. fail is the
// router's and the Recorder's, and keeps its first-wins meaning.
func (q *recQ) cut() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.cutOff {
		return
	}
	q.cutOff = true
	if !q.failed {
		q.failed, q.err = true,
			"runtime: the recording's stop was not written before the drain's deadline: the recording is incomplete"
		return
	}
	q.err += "; its queued records were not written before the drain's deadline: the recording is incomplete"
}

func (q *recQ) isFailed() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.failed
}

func (q *recQ) stats() RecordingStats {
	if q == nil {
		return RecordingStats{}
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	return RecordingStats{Records: q.records, Failed: q.failed, Err: q.err}
}

// run is the recorder goroutine: it waits only on its queue and its own Recorder. After a failure it calls the
// Recorder no more but still closes markers, so a drain never waits on a dead recording. At stop it writes what is
// queued, then flushes a Recorder that can. It tells the router nothing: a router waiting at a full queue is parked
// on the queue's send, so this goroutine's next receive queues its record and wakes it (wait).
func (q *recQ) run(r *Runtime) {
	defer r.wg.Done()
	defer close(q.returned)
	defer q.settle()
	for {
		select {
		case it := <-q.q:
			q.handle(it)
		case <-q.stop: // Remove: every record queued before it is in q (the router put them first): write, flush, return
			q.drainQueue()
			q.flush()
			// The queue is released here, on the Remove path only:
			// the router's last write to it came before its close(stop), which came before this receive, and the
			// tombstone keeps q for Stats, which reads the counters under mu and never the queue. Not on the Close
			// path below: there the router may still be running.
			q.q = nil
			return
		case <-q.overflow: // every record queued before the overflow is in q: write them, then flush
			q.drainQueue()
			q.flush()
			q.settle() // the output is final: nothing is put after a full queue; a drain waiting for it goes on
		case <-r.stopped:
			q.drainQueue()
			q.flush()
			return
		}
	}
}

// drainQueue writes every record already queued and returns when the queue is empty.
func (q *recQ) drainQueue() {
	for {
		select {
		case it := <-q.q:
			q.handle(it)
		default:
			return
		}
	}
}

func (q *recQ) handle(it recItem) {
	if it.kind == rMarker {
		close(it.marker)
		return
	}
	if q.broken {
		return
	}
	if err := q.call(it); err != nil {
		q.end(err)
		q.settle() // the output is final: the Recorder is never called again, nothing is flushed
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.cutOff { // Records stays the count at the cut; what was queued is still written
		q.records++
	}
}

// end is the recording's end at err, its Recorder's error or panic, and the only way a recording fails through its
// Recorder: it is never called again. The text is made first, by err's own code, which may take its time: the lock is
// not held, since the router takes it for every record and for Stats. Then the failure is published, an earlier cause
// kept (fail). The caller settles after it, so whoever waited for settled reads the failure.
func (q *recQ) end(err error) {
	q.broken = true
	q.fail(faultText(err))
}

// settle closes settled once: the goroutine's, after an ended recording's last write and flush, or at its return.
func (q *recQ) settle() {
	if !q.isSettled {
		q.isSettled = true
		close(q.settled)
	}
}

// recordFlusher is a Recorder that holds lines back until Flush.
type recordFlusher interface{ Flush() error }

// flush flushes a Recorder that can, unless it has failed: a file then ends on a whole line. A flush that fails, by an
// error or a panic, fails the recording: lines counted as written are missing from its output.
func (q *recQ) flush() {
	f, ok := q.rec.(recordFlusher)
	if !ok || q.broken {
		return
	}
	if err := callFlush(f); err != nil {
		q.end(err)
	}
}

// callFlush calls Flush; a panic is its error (recoverRecorder).
func callFlush(f recordFlusher) (err error) {
	defer recoverRecorder(&err)
	return f.Flush()
}

// recoverRecorder, deferred around a call of the Recorder, makes a panic the call's error: it is the recording's
// failure, never the process's, as a sink's is counted.
func recoverRecorder(err *error) {
	if p := recover(); p != nil {
		*err = errors.New("runtime: the recorder panicked: " + faultText(p))
	}
}

// faultText is the text of an error, or of a panic's value. That text is made by the fault's own methods, and these can
// panic too: on a nil pointer in a non-nil error, or with the fault itself, where fmt, which recovers one panic of a
// value's method, passes on the second. So it recovers by itself, and names a fault without a text, or with an empty
// one, by its type, which calls none of its methods.
func faultText(fault any) (text string) {
	defer func() {
		if recover() != nil || text == "" {
			text = fmt.Sprintf("%T", fault)
		}
	}()
	if err, ok := fault.(error); ok {
		return err.Error()
	}
	return fmt.Sprint(fault)
}

// call hands one record to the Recorder; a panic is its error (recoverRecorder).
func (q *recQ) call(it recItem) (err error) {
	defer recoverRecorder(&err)
	switch it.kind {
	case rHeader:
		err = q.rec.Header(it.arrival)
	case rEvent:
		err = q.rec.Event(&it.ev, it.arrival, it.payload)
	case rRejected:
		err = q.rec.Rejected(it.stream, it.arrival, it.fault)
	case rTick:
		err = q.rec.Tick(it.arrival)
	case rTable:
		err = q.rec.Table(it.table, it.op, it.rows)
	case rStop:
		err = q.rec.Stop()
	case rBatchEnd:
		err = q.rec.BatchEnd(it.stream, it.batch)
	}
	return err
}
