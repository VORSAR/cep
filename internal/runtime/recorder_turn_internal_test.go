package runtime

import (
	"context"
	"errors"
	goruntime "runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/table"
)

// TestRecorderGetsATurnAtOneCPU (design s1-1c-7-design-starvation; owner, 2026-12-02, design
// s1-1c-12-design-recorder-wait): on one P, a caller that feeds the router in a tight loop does not end the recording:
// at a full queue the router waits for the recorder goroutine to take a record. The deadline never passes here, so
// only a wait that the recorder's take did not end could end the recording: the test passes whatever the scheduler
// picks. Not parallel: it sets GOMAXPROCS for the whole process.
func TestRecorderGetsATurnAtOneCPU(t *testing.T) {
	defer goruntime.GOMAXPROCS(goruntime.GOMAXPROCS(1))
	const queue, n = 64, 64 * 1024
	row := [][]event.Value{{{Kind: event.TString, Str: "k"}, {Kind: event.TInt, I: 1}}}
	feeds := []struct {
		name  string
		sink  bool
		first bool // one on-time event before the loop, so the loop's events are late
		feed  func(ctx context.Context, r *Runtime, id AppID) error
	}{
		{"TableWrite", false, false, func(ctx context.Context, r *Runtime, id AppID) error {
			return r.TableWrite(ctx, id, 0, TablePut, row)
		}},
		{"BatchEnd", false, false, func(ctx context.Context, r *Runtime, id AppID) error {
			return r.BatchEnd(ctx, id, 0, "b")
		}},
		{"Tick", false, false, func(ctx context.Context, r *Runtime, _ AppID) error { return r.Tick(ctx, cgT0) }},
		{"late Send", true, true, func(ctx context.Context, r *Runtime, id AppID) error {
			return r.Send(ctx, id, cgEv(0))
		}},
	}
	for _, f := range feeds {
		t.Run(f.name, func(t *testing.T) {
			ctx := cgCtx(t)
			r, err := New(Config{Shards: 1, Intake: 1, RecordQueue: queue, Now: func() int64 { return cgT0 }})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = r.Close(ctx) })
			var waits atomic.Int64
			r.recTimer = rwNever(&waits)
			tb, err := table.New("T", []event.Attr{{Name: "k", Type: event.TString}, {Name: "v", Type: event.TInt}},
				[]string{"k"})
			if err != nil {
				t.Fatal(err)
			}
			app := cgApp(t, func(event.Event) error { return nil })
			if !f.sink {
				app.Sinks = nil
			}
			app.Recorder, app.Tables = igRec{}, table.NewSet([]*table.Table{tb})
			id, err := r.Add(ctx, app)
			if err != nil {
				t.Fatal(err)
			}
			if err := r.Activate(ctx, id); err != nil {
				t.Fatal(err)
			}
			want := int64(1 + n + 1) // the header, the loop's records, the stop
			if f.first {
				if err := r.Send(ctx, id, cgEv(n)); err != nil {
					t.Fatal(err)
				}
				want++
			}
			for range n {
				if err := f.feed(ctx, r, id); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := r.Drain(ctx, id); err != nil {
				t.Fatal(err)
			}
			st, err := r.Stats(ctx)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s: %d waits at a full queue", f.name, waits.Load())
			if rs := st.Recording[id]; rs.Failed || rs.Records != want {
				t.Fatalf("recording %+v, want %d records and no failure", rs, want)
			}
		})
	}
}

// rtHeld is a Recorder whose first Table call closes entered and whose every Table call waits for release; only the
// recorder goroutine calls it, so in needs no lock.
type rtHeld struct {
	igRec
	entered, release chan struct{}
	in               bool
}

func (h *rtHeld) Table(int, TableOp, [][]event.Value) error {
	if !h.in {
		h.in = true
		close(h.entered)
	}
	<-h.release
	return nil
}

// rwNever is a full queue's deadline that never passes (design s1-1c-12-design-recorder-wait §3.2): a wait under it
// ends only when the recorder goroutine takes a record or Close stops the runtime. waits counts the waits begun.
func rwNever(waits *atomic.Int64) recTimer {
	return func(time.Duration) (<-chan time.Time, func() bool) {
		waits.Add(1)
		return nil, func() bool { return true } // a nil channel never receives
	}
}

// rwClock is a full queue's deadline in the test's hand: each wait begun reports its duration on armed; the deadline
// passes only when the test calls advance (one advance, one wait ended). armed holds 8 reports, so a router that
// begins more waits than a test expects is seen, not blocked, until the eighth.
type rwClock struct {
	armed   chan time.Duration
	expired chan time.Time
}

func newRWClock() *rwClock {
	return &rwClock{armed: make(chan time.Duration, 8), expired: make(chan time.Time, 1)}
}

func (c *rwClock) timer(d time.Duration) (<-chan time.Time, func() bool) {
	c.armed <- d
	return c.expired, func() bool { return true }
}

func (c *rwClock) advance() { c.expired <- time.Time{} }

// rwPassed is a full queue's deadline that has already passed.
func rwPassed(time.Duration) (<-chan time.Time, func() bool) {
	ch := make(chan time.Time, 1)
	ch <- time.Time{}
	return ch, func() bool { return false }
}

// rwRow is the one row every write in these tests puts.
var rwRow = [][]event.Value{{{Kind: event.TString, Str: "k"}, {Kind: event.TInt, I: 1}}}

// rwHeld is a one-shard runtime whose recording queue holds 4 and whose recorder is held inside its first Table call,
// with the queue then filled: the header written (Records 1), the first write's record in the held call, 4 records
// queued (queued 6). timer is the recording's deadline. release lets the Recorder go (registered as a cleanup after
// Close's, so a failed test does not hold Close).
func rwHeld(t *testing.T, ctx context.Context, timer recTimer) (r *Runtime, id AppID, q *recQ, release func()) {
	t.Helper()
	r, err := New(Config{Shards: 1, RecordQueue: 4, Now: func() int64 { return cgT0 }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(ctx) })
	r.recTimer = timer // before the Add whose recording it times
	tb, err := table.New("T", []event.Attr{{Name: "k", Type: event.TString}, {Name: "v", Type: event.TInt}}, []string{"k"})
	if err != nil {
		t.Fatal(err)
	}
	held := &rtHeld{entered: make(chan struct{}), release: make(chan struct{})}
	release = sync.OnceFunc(func() { close(held.release) })
	t.Cleanup(release)
	app := cgApp(t, func(event.Event) error { return nil })
	app.Sinks, app.Recorder, app.Tables = nil, held, table.NewSet([]*table.Table{tb})
	if id, err = r.Add(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := r.Activate(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := r.TableWrite(ctx, id, 0, TablePut, rwRow); err != nil {
		t.Fatal(err)
	}
	select {
	case <-held.entered: // the header taken and written, this record taken: the queue is empty
	case <-ctx.Done():
		t.Fatal("the recorder never entered Table: the ceiling")
	}
	for i := range 4 { // the queue holds 4: these fill it
		if err := r.TableWrite(ctx, id, 0, TablePut, rwRow); err != nil {
			t.Fatalf("write %d into the empty queue: %v", i, err)
		}
	}
	q = r.appList()[id].rec
	if rs := q.stats(); rs != (RecordingStats{Records: 1}) {
		t.Fatalf("the recording with its queue full: %+v; want Records 1 (the header) and no failure", rs)
	}
	return r, id, q, release
}

// rwWrite puts one table write straight into the intake and returns the router's reply: read only from the router,
// never from r.stopped, so it arrives after the router's put has returned and its outcome is in the recording.
func rwWrite(ctx context.Context, t *testing.T, r *Runtime, id AppID) <-chan reply {
	t.Helper()
	rep := make(chan reply, 1)
	go func() {
		select {
		case r.intake <- item{kind: iWrite, app: id, table: 0, op: TablePut, rows: rwRow, reply: rep}:
		case <-ctx.Done():
		}
	}()
	return rep
}

// rwWaitBegun waits for the router to begin a wait at its full queue and returns the deadline it armed; the write
// returning first, or the ceiling, is fatal.
func rwWaitBegun(ctx context.Context, t *testing.T, c *rwClock, done <-chan reply) time.Duration {
	t.Helper()
	select {
	case d := <-c.armed:
		return d
	case <-done:
		t.Fatal("the fifth write returned before the router began a wait at its full queue; want it to wait")
	case <-ctx.Done():
		t.Fatal("the router never began a wait at its full queue: the ceiling")
	}
	return 0
}

// rwStillWaiting fails the test if the write has returned: the clock stands still and the Recorder is held, so the
// router must still be waiting.
func rwStillWaiting(t *testing.T, done <-chan reply) {
	t.Helper()
	select {
	case <-done:
		t.Fatal("the fifth write returned while the clock stood still and the Recorder was held; want the router " +
			"still waiting")
	default:
	}
}

// rwReply receives the write's reply under the ceiling, naming the state it waits for.
func rwReply(ctx context.Context, t *testing.T, done <-chan reply, state string) reply {
	t.Helper()
	select {
	case rep := <-done:
		return rep
	case <-ctx.Done():
		t.Fatalf("%s: the ceiling", state)
	}
	return reply{}
}

// rwQueueFull is the text that ends a recording at a full queue after 6 records were queued (the header, the held
// write's record and the 4 queued behind it): the same text as before the wait (design §3.3).
const rwQueueFull = "runtime: recording queue full after record 6: the recording stopped; detection goes on"

// TestARecorderBlockedInItsRecorderEndsTheRecordingAfterOneDeadline (owner, 2026-12-02: D2 of S3.2b-2's design as
// annotated; design s1-1c-12-design-recorder-wait): at a full queue behind a Recorder held inside its call, the router
// waits one deadline of 100 ms (the owner's D, written here, not read from recWait), and the recording ends then,
// once, with the queue-full text; the write returns, so detection goes on.
func TestARecorderBlockedInItsRecorderEndsTheRecordingAfterOneDeadline(t *testing.T) {
	t.Parallel()
	ctx := cgCtx(t)
	c := newRWClock()
	r, id, q, release := rwHeld(t, ctx, c.timer)
	done := rwWrite(ctx, t, r, id)
	if d := rwWaitBegun(ctx, t, c, done); d != 100*time.Millisecond {
		t.Fatalf("the router's wait at a full queue is %v; want 100ms, the owner's D (2026-12-02)", d)
	}
	rwStillWaiting(t, done)
	if rs := q.stats(); rs != (RecordingStats{Records: 1}) {
		t.Fatalf("the recording while the router waits: %+v; want Records 1 and no failure", rs)
	}
	c.advance()
	if rep := rwReply(ctx, t, done, "the waiting write never returned after its deadline passed"); rep.err != nil {
		t.Fatalf("the fifth write after its deadline: %v; want nil, detection goes on", rep.err)
	}
	if rs := q.stats(); rs != (RecordingStats{Records: 1, Failed: true, Err: rwQueueFull}) {
		t.Fatalf("after one deadline: %+v; want Records 1, Failed, %q", rs, rwQueueFull)
	}
	if err := r.TableWrite(ctx, id, 0, TablePut, rwRow); err != nil {
		t.Fatal(err)
	}
	if n := len(c.armed); n != 0 {
		t.Fatalf("a write after the recording ended began %d more waits; want none: the recording ends once", n)
	}
	release()
	ldWait(t, ctx, q.settled, "the ended recording never settled")
	if rs := q.stats(); rs != (RecordingStats{Records: 6, Failed: true, Err: rwQueueFull}) {
		t.Fatalf("after the release: %+v; want the 6 records queued before the end written, the same failure", rs)
	}
}

// TestARecorderThatIsBehindIsWaitedFor (owner, 2026-12-02; design s1-1c-12-design-recorder-wait): at a full queue the
// router waits for the recorder goroutine, not for the scheduler: a Recorder held inside its call while the clock
// never moves keeps the router waiting, and once it is let go its first take queues the waiting record; nothing is
// lost and the recording does not end.
func TestARecorderThatIsBehindIsWaitedFor(t *testing.T) {
	t.Parallel()
	ctx := cgCtx(t)
	c := newRWClock() // never advanced: a clock that never moves
	r, id, _, release := rwHeld(t, ctx, c.timer)
	done := rwWrite(ctx, t, r, id)
	rwWaitBegun(ctx, t, c, done)
	rwStillWaiting(t, done)
	release()
	if rep := rwReply(ctx, t, done, "the waiting write never returned after the Recorder was let go"); rep.err != nil {
		t.Fatalf("the waited-for write: %v; want nil", rep.err)
	}
	// Read before the drain: the router has done nothing since this write's reply, so the count is exactly its waits.
	// The drain's own puts may meet the queue still full and wait too, ended by the recorder's take (the clock never
	// moves), so a count after it would depend on the scheduler.
	if n := len(c.armed); n != 0 {
		t.Fatalf("%d more waits for the fifth write; want one", n)
	}
	if _, err := r.Drain(ctx, id); err != nil {
		t.Fatal(err)
	}
	st, err := r.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rs := st.Recording[id]; rs != (RecordingStats{Records: 8}) {
		t.Fatalf("recording %+v; want 8 records (the header, the held write, the 4 queued, the waited-for write, the "+
			"stop) and no failure", rs)
	}
}

// TestCloseEndsARoutersWaitAtAFullQueue (design s1-1c-12-design-recorder-wait §3.4): Close stops a router waiting at a
// full queue at once, whatever its deadline; the recording ends as at a deadline, with the same text.
func TestCloseEndsARoutersWaitAtAFullQueue(t *testing.T) {
	t.Parallel()
	ctx := cgCtx(t)
	c := newRWClock() // never advanced
	r, id, q, release := rwHeld(t, ctx, c.timer)
	done := rwWrite(ctx, t, r, id)
	rwWaitBegun(ctx, t, c, done)
	if err := r.Close(ldExpired()); !errors.Is(err, context.Canceled) {
		t.Fatalf("Close with an expired ctx: %v; want context.Canceled", err)
	}
	select {
	case rep := <-done:
		if rep.err != nil {
			t.Fatalf("the waiting write after Close stopped the runtime: %v; want nil", rep.err)
		}
	case <-ctx.Done():
		t.Fatal("the waiting write never got its reply after Close stopped the runtime: the wait ignores the stop")
	}
	if rs := q.stats(); rs != (RecordingStats{Records: 1, Failed: true, Err: rwQueueFull}) {
		t.Fatalf("after Close ended the wait: %+v; want Records 1, Failed, %q", rs, rwQueueFull)
	}
	release()
	ldClose(t, r)
}

// TestAWaitThatQueuesTheRecordCountsIt: a record that wait queues is counted as put's own are, so the queue-full text
// names the records queued before it; at a full queue whose deadline has passed and no recorder goroutine, put ends
// the recording, once, and signals the overflow.
func TestAWaitThatQueuesTheRecordCountsIt(t *testing.T) {
	t.Parallel()
	var waits atomic.Int64
	halted := make(chan struct{})
	q := newRecQ(igRec{}, 1, rwNever(&waits), halted)
	q.q <- recItem{}      // the one slot is full and queued is still 0
	go func() { <-q.q }() // a stand-in recorder that takes one record
	if !q.wait(recItem{}) {
		t.Fatal("wait at a full queue whose record was then taken: false; want true")
	}
	if q.queued != 1 || waits.Load() != 1 {
		t.Fatalf("queued %d, waits %d; want 1 and 1", q.queued, waits.Load())
	}
	q.timer = rwPassed
	if q.put(recItem{}) {
		t.Fatal("put at a full queue whose deadline has passed, no recorder goroutine: true; want false")
	}
	want := RecordingStats{Failed: true,
		Err: "runtime: recording queue full after record 1: the recording stopped; detection goes on"}
	if st := q.stats(); st != want {
		t.Fatalf("the recording after its deadline passed: %+v; want %+v", st, want)
	}
	select {
	case n := <-q.overflow:
		if n != 1 {
			t.Fatalf("the overflow signal: %d; want 1, the records queued before the end", n)
		}
	default:
		t.Fatal("no overflow signal after the recording ended at a full queue")
	}
	if q.put(recItem{}) {
		t.Fatal("put after the end: true; want false at once")
	}
}
