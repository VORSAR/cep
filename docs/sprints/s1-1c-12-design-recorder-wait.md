# S1.1c-12 design note: the router waits for the recorder at a full queue

Status: design, for review. Branch `s1-1c-12/fix-recorder-wait` from main `1e5bc888`. A stop-the-line fix (ground rule 11), its own PR to main before other work. The owner chose the approach on 2026-12-02 (section 1); this note designs it so that a builder can follow it step by step: every path, full signatures, the state machine, named tests with exact assertions, ordered steps and the proving runs.

Evidence: the spike `FLAKE-RECTURN` (its report and runtime/trace sit in the coordinator's scratchpad, `s1-1c-12/FLAKE-RECTURN-report.md` and `s1-1c-12/flake-recturn/`). Names below were confirmed by reading the files at `1e5bc888`. The GitNexus index predates S1.1c-12's renames, so every symbol was confirmed by reading the file as well as by the graph.

## 1. Requirements

### 1.1 The defect

`internal/runtime/recorder.go`: when the recording queue is full, `recQ.put` calls `recQ.turn`, which calls `goruntime.Gosched()` at most `recTurns = 2` times and offers the record again after each call. If the queue is still full after that, the recording ends.

`Gosched` does not choose which goroutine runs next. The spike's trace shows the failing case:

- the OS preempted the recorder goroutine, which put it on the global run queue;
- the caller and the router kept handing the processor to each other through wake-ups;
- the race build shuffles the run queue (`randomizeScheduler`), and the 61st-tick fairness check hands the processor straight back to the router;
- so both yields missed a recorder that was ready to run.

As a result, `TestRecorderGetsATurnAtOneCPU` (in `internal/runtime/recorder_turn_internal_test.go`) failed 2 of 70 runs under `-race` beside a CPU hog: once in `late Send` and once in `Tick`. Idle, it failed 0 of 164 runs under `-race` and 0 of 1,110 plain. The test asserts something the scheduler does not promise.

### 1.2 The owner's decisions (2026-12-02), binding

- **D-A.** At a full queue the router **waits** for the recorder's "took one" signal, up to a deadline D. While it waits it is not runnable, so a ready recorder always runs first, whatever the scheduler picks. D2 of S3.2b-2's design changes from "never blocks, at most two yields per record" to "waits at most D at a full queue".
- **D-D.** D = 100 ms.
- **D-C.** The deadline is read from an injected clock/timer handle, so that both proofs are deterministic:
  - with a clock that never moves, the starvation test cannot fail;
  - with a Recorder held inside its call plus one explicit clock advance, the recording ends exactly once, after one deadline.
- **D-P.** The fix is its own PR to main: this note, then the fix test-first, then T2, T4 and the race row under load.

### 1.3 Functional requirements

| # | Requirement | Proof (section 5) |
|---|---|---|
| F1 | At a full queue the router is not runnable until the recorder takes a record, the deadline passes, or Close stops the runtime. | T-B, T-D |
| F2 | A recorder that takes a record before the deadline loses nothing: the record is queued and the recording goes on. | T-B, T-D |
| F3 | A Recorder that takes nothing for D (blocked on disk or network, or held) ends the recording exactly as today: the same error text, the overflow signal, `settled`. It does so once; every later put returns at once. | T-A, T-E |
| F4 | Close during a wait ends the wait at once. No caller (Drain, Remove, Close, Stats, Send, TableWrite) is held longer than D by a wait. | T-C, section 3.4 |
| F5 | The hot path (queue has room) is unchanged on both goroutines. | section 4, the benchmark run |

### 1.4 Non-functional requirements

- **Rule 13a:** no path 5 % or more slower (median, significant, confirmed by a re-run). The benchmarks and the method are in section 7, step 9.
- **Law `TestNoSleepOrPollingInRuntime`** (`internal/runtime/nosleep_test.go`): no `time.Sleep`, `time.After`, `time.Tick` or `time.AfterFunc` in the package's non-test files. `time.NewTimer` is allowed.
- **Determinism:** each new test is deterministic by construction, at any CPU count, under `-race`, under load. A test must not depend on which goroutine the scheduler runs.

## 2. Design at a glance

```mermaid
stateDiagram-v2
    [*] --> Offer: put(it), not ended, not failed
    Offer --> Queued: q.q has room (unchanged hot path)
    Offer --> Waiting: q.q full: arm the deadline, park on the send
    Waiting --> Queued: the recorder's receive takes one, which moves this record into the queue and wakes the router
    Waiting --> Ended: the deadline passed (timer)
    Waiting --> Ended: Close (r.stopped closed)
    Queued --> [*]: queued++, true
    Ended --> [*]: ended = true; fail(same text); overflow <- queued; false
```

**The signal is the channel itself.** The router parks *on the send to the queue*: `select { case q.q <- it: … case <-expired: … case <-q.halted: … }`. When the recorder goroutine receives from a full buffered channel that has a sender parked on it, Go's `chanrecv` does three things in one step:

1. takes the head record;
2. copies the parked sender's record into the freed slot;
3. readies the sender.

That receive is the "took one" signal of D-A. It puts the router's record into the queue at the same moment, so the router has nothing left to retry.

```mermaid
sequenceDiagram
    participant C as caller
    participant R as router (put/wait)
    participant Q as q.q (cap N, full)
    participant G as recorder goroutine (run)
    C->>R: item (Send, TableWrite, Tick...)
    R->>Q: non-blocking offer: full
    R->>R: expired, release := q.timer(recWait)
    R-->>Q: park on send (select with expired, halted)
    Note over R: not runnable: the scheduler can only run G (or others)
    G->>Q: receive head (an existing select case)
    Q-->>R: R's record moved into the slot, R readied
    R->>R: queued++, release(), return true
```

## 3. The design, decision by decision

### 3.1 Question 1: the signal

**Choice:** no new field and no new work on the recorder goroutine. The router waits on the send itself: `case q.q <- it:` inside a blocking `select`. The recorder's existing receive, `case it := <-q.q:` in `run` (recorder.go line 199) and the one in `drainQueue` (line 226), queues the parked record and wakes the router (Go's `chanrecv` with a parked sender).

- **Who sends:** nobody, explicitly. The router is a parked sender, and the recorder's receive completes that send.
- **Who receives:** the recorder goroutine, as it does today.
- **Hot-path cost when the queue has room:**
  - Router: zero added. `put`'s first `select { case q.q <- it: … default: }` is unchanged; `wait` is entered only from its `default`.
  - Recorder: zero added. `run` and `drainQueue` are not changed. A receive from a buffered channel already checks the channel's sender queue under the channel's lock.
- **Rule 13a measurement:** section 7, step 9. It uses `gate/bench/compare.py` at one CPU on `BenchmarkSendPath`, `BenchmarkSendPayloadPath`, `BenchmarkTableWritePath` and `BenchmarkTableWritePathRecorded`. The recorded variants at one CPU are the full-queue regime, so they time the changed path. The unrecorded ones are the control.

**Alternative considered: a one-slot `took chan struct{}`**, with a non-blocking send per record from the recorder and a receive by the router only while it waits. Rejected for three reasons:

- it adds a channel operation per record on the recorder (the fast-path check of a full buffered channel: a few ns, but not zero);
- the router must loop to throw away stale tokens, which every earlier take leaves behind;
- it adds a field and a state the parked send does not need.

The parked send gives exactly the "took one" event, and it gives it at the moment of the take.

**Alternative considered: a waiting flag** (S1.1c-7's candidate 1). It failed 34–37 of 50 runs under load (`docs/sprints/s1-1c-7-design-starvation.md`, its annotation). It is not needed here.

### 3.2 Question 2: the deadline's handle

**What exists:**

- `Config.Now func() int64` is wall milliseconds for stamps. Tests pin it to a constant (`cgT0`), so a deadline read from it would never pass in most of the package's tests, and the blocked-recorder tests would hang. It is also a value, not a timer.
- `internal/clock` is the event-time service ("no time.Time and no clock read appear here", `internal/clock/clock.go` line 4). It has no wall timer.
- The runtime's only wall-time machinery is `tick()`'s `time.NewTicker` (`internal/runtime/requests.go` line 147).
- `TestNoSleepOrPollingInRuntime` bans `time.After`.

None of these fits, so the note adds the smallest handle: one function type.

**The handle** (`internal/runtime/recorder.go`):

```go
// recTimer arms one wait's deadline at a full recording queue (owner, 2026-12-02; design
// s1-1c-12-design-recorder-wait §3.2): expired receives once d has passed; release frees the timer early and reports
// whether it stopped it. The runtime's is wallTimer; the package's tests set Runtime.recTimer to their own.
type recTimer func(d time.Duration) (expired <-chan time.Time, release func() bool)

// wallTimer is the runtime's recTimer: a wall-clock timer. time.NewTimer, not time.After, which the package does not
// use (TestNoSleepOrPollingInRuntime); release stops it, so a wait that ends early leaves no timer behind.
func wallTimer(d time.Duration) (<-chan time.Time, func() bool) {
	t := time.NewTimer(d)
	return t.C, t.Stop
}
```

**Where it is injected:** an unexported field on `Runtime`, in the same pattern as the existing test seams `addHold`, `activateHold`, `openHold` and `recordingWait` (`internal/runtime/runtime.go`, the `Runtime` struct):

- production: `build` sets it to `wallTimer`;
- a test overwrites it after `New` and before the `Add` whose recording it times;
- `newAppState` passes it to `newRecQ`, and the `recQ` keeps its own copy.

The test's write happens before the Add request crosses the intake channel, and the router reads the field after receiving that request, so the read is race-free (the same argument as `addHold`'s "Set before the Add it holds").

**Why not a public `Config` field:** it would be an API change (ground rule 3), and nothing outside the package needs it. External-package tests (`runtime_test`, `internal/playback`) run on the wall timer, which is deterministic for them because their recorders are held or blocked, never "about to take".

**The test fakes** (section 5.1):

- `rwNever`: a nil channel, which never passes;
- `rwClock`: armed waits are reported on a channel, and the deadline passes only on an explicit `advance`;
- `rwPassed`: the deadline has already passed.

**Cost of the production handle:** one `time.NewTimer` and one method-value closure per wait, and only at a full queue. Nothing while the queue has room. No zero-allocation test meets a full queue: `hotpath_allocs_internal_test.go` and `s3_2b_2_alloc_test.go` run no recorder at a full queue (checked by reading their test list; the builder re-checks with the T2 run).

### 3.3 Question 3: the state machine in `put` and `wait`, and what goes

**`recTurns`, `turn` and the `turns` counter are removed.** There is no pre-wait yield. Parking already gives the processor away, and a yield first adds only scheduler noise.

- `Stats` never read `turns`. Only two tests read it (`recorder_turn_internal_test.go` lines 168 and 182), and both change in section 5.
- `goruntime` (`runtime`) leaves recorder.go's imports. `time` joins them.

**The new constant:**

```go
// recWait is the longest the router waits at a full recording queue for one record (owner, 2026-12-02: D2 of S3.2b-2's
// design as annotated; design s1-1c-12-design-recorder-wait): it parks on the queue until the recorder goroutine takes
// a record, which queues this one, or until recWait has passed, when the recording ends. A Recorder blocked on disk or
// network costs one recWait, once: the recording has then ended and every later put returns at once. A Recorder that
// keeps taking records, however slowly, is waited for record by record: the router then runs at its pace.
const recWait = 100 * time.Millisecond
```

**`put` keeps its signature** (`func (q *recQ) put(it recItem) bool`). The only line that changes is the call `q.turn(it)`, which becomes `q.wait(it)`:

```go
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
```

**`wait` replaces `turn`.** Exact text:

```go
// wait is put's step at a full queue (owner, 2026-12-02; design s1-1c-12-design-recorder-wait): the router parks on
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
```

**The `recQ` struct** (`internal/runtime/recorder.go`):

- Remove: `turns  int64 // the router's: the yields it made at a full queue`.
- Add, after `settled`:

```go
	timer  recTimer        // the router's: arms a full queue's deadline (wallTimer; a test's own)
	halted <-chan struct{} // the runtime's stopped, closed by Close: a waiting router gives up at once
```

**`newRecQ`'s new signature:**

```go
func newRecQ(rec Recorder, capacity int, timer recTimer, halted <-chan struct{}) *recQ {
	return &recQ{q: make(chan recItem, capacity), rec: rec, overflow: make(chan int64, 1), stop: make(chan struct{}),
		returned: make(chan struct{}), settled: make(chan struct{}), timer: timer, halted: halted}
}
```

**Its one caller, `internal/runtime/app.go` line 79** (GitNexus `impact newRecQ` upstream: one direct caller, `newAppState`, then `build`; risk LOW, exact):

```go
		a.rec = newRecQ(app.Recorder, recordQueueFor(r.cfg.RecordQueue, app.Loads), r.recTimer, r.stopped)
```

**`internal/runtime/runtime.go`, the `Runtime` struct:** add after `recordingWait`:

```go
	// recTimer arms a full recording queue's deadline (recorder.go's wait): wallTimer, set by build. The package's tests
	// replace it after New and before the Add whose recording it times; each recQ copies it at its Add.
	recTimer recTimer
```

**`internal/runtime/build.go`, the `&Runtime{…}` literal (line 26):** add `recTimer: wallTimer,`. It must be in the literal and not set after it, because `build` calls `newAppState` for its own apps (NewSync, `igBuild`) before it returns.

**Why each exit is exactly today's ending.** The `default:` branch of `put` is kept word for word:

- the same `fail` text;
- `ended = true`;
- the one-slot `overflow` send, which never blocks: it is sent once, and `ended` stops every later put;
- `run`'s `case <-q.overflow` drains, flushes and settles as today. This holds on the deadline exit and the `halted` exit alike. On `halted` the recorder goroutine is also leaving through `case <-r.stopped`, which drains and flushes; `settle` runs from its `defer`.

**Select fairness.** When two cases are ready at once (a take and the deadline in the same instant), Go picks one at random:

- either outcome is a correct ending: the record is queued, or the recording ends after D;
- no test depends on it, because each test makes exactly one case ready (section 5).

### 3.4 Every caller's guarantee (none held past D)

The router is one goroutine, and `wait` runs on it. Everything the router serves waits behind a wait, for at most D, once per record.

| Caller | What it sees | Bound |
|---|---|---|
| `Send`, `SendPayload` | `enqueue` into the intake. It blocks only when the intake is full. | At most D per waiting record, while the router waits. |
| `TableWrite` | `request`: the reply comes after `applyWrite`'s puts. A write of k rows can wait k times only if the recorder takes a record within D each time (it moves). A blocked one ends the recording at the first wait, and the other k−1 puts return at once. | D once for a blocked Recorder; a moving recorder sets the pace. |
| `Stats` | Its cut is an intake item: it waits behind the wait. | D. |
| `Drain` | `beginDrain` → `drainStop`, which puts `rStop` and `rMarker` and can meet a full queue. Its caller-side deadline is `awaitRecordingStop`'s `ctx` (`drain.go`), which needs nothing from the router while it waits. A Drain whose ctx passes while the drain item is still behind a wait returns its ctx error as today. | D, or the caller's ctx. |
| `Remove` | Its router step (`completeRemove`, which closes `a.rec.stop`) runs on the router, so it cannot run *during* a wait. It runs after one, within D. | D. |
| `Close` | `stopRuntime` closes `r.stopped`. A waiting router wakes at once (`halted`), ends the recording as today (the same text as a full queue met during Close today) and returns at the loop's top. | 0 beyond scheduling. |
| `Activate`'s starting rows (`applyLoads` → `applyWrite` → `put`, before the recorder starts) | `recordQueueFor` sizes the queue so the header and every starting row fit. A full queue here is impossible unless that sizing breaks (plant `g10-1-size-revert`). Then the router waits D with no recorder running, and the recording ends: still caught. | D, only under a broken invariant. |
| `Sync` (replay; it starts no goroutine) | Production `Sync` has no Recorder (`internal/playback/driver.go` passes `FromPlan(…, nil)`, which sets none). A Sync given a Recorder (no caller does) would wait D once at its second record, then end the recording, where today it ends at once. | D once. |

**GitNexus.** `impact put` upstream gives:

- six direct callers: `newAppState`, `drainStop`, `applyWrite`, `ingestBatchEnd`, `ingestEvent`, `ingestReject`;
- risk **MEDIUM**, epistemic lower-bound: one call site was dropped for receiver typing. Reading `router_in.go` line 92 shows it is `tickApps`'s `a.rec.put(recItem{kind: rTick, …})`. It is covered by the table above (Tick).

`impact turn` upstream: one direct caller (`put`), risk LOW, exact.

**The pacing consequence (D-A's accepted cost, stated plainly).** A Recorder that keeps taking records, but more slowly than the input arrives, is waited for record by record. Detection then runs at the recorder's speed instead of the recording ending. Today such a recorder ends the recording after two yields. The doc texts in section 6 say this plainly.

## 4. Cost (rule 13a)

- **Router, queue has room:** no operation added. The non-blocking offer in `put` is unchanged.
- **Router, queue full:** one `time.NewTimer` plus one closure, and a park. This replaces two `Gosched` calls and two offers. At one CPU, the recorder runs as soon as the router parks instead of whenever the scheduler reaches it. Expected equal or faster; measured in step 9.
- **Recorder goroutine:** no code change; no operation added.
- **Benchmarks:**
  - `BenchmarkSendPath` (with its `shards=1/recorded` sub-benchmark) and `BenchmarkSendPayloadPath`, in `internal/runtime/hotpath_bench_test.go`;
  - `BenchmarkTableWritePath` and `BenchmarkTableWritePathRecorded`, in `internal/runtime/table_write_bench_test.go`.
  - `compare.py` runs at `-test.cpu=1`. That is where a recorded path meets a full queue, so the recorded variants time the changed path, and the others are the control.

## 5. Tests (question 4)

All of the tests below are in `internal/runtime/recorder_turn_internal_test.go` (package `runtime`), unless another file is named. Helpers already in the package that these tests use:

| Helper | File |
|---|---|
| `cgCtx` (60 s ceiling), `cgApp`, `cgEv`, `cgT0` | `close_gate_test.go` |
| `igRec` | `router_intake_internal_test.go` |
| `rtHeld` | this file |
| `ldExpired`, `ldClose`, `ldWait` | `lifecycle_deadlines_internal_test.go` |

The file's imports gain `context`, `errors`, `sync/atomic` and `time`. Keep the imports that are still used.

### 5.1 The fakes and the shared world (new, this file)

```go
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

// rwQueueFull is the text that ends a recording at a full queue after 6 records were queued (the header, the held
// write's record and the 4 queued behind it): the same text as before the wait (design §3.3).
const rwQueueFull = "runtime: recording queue full after record 6: the recording stopped; detection goes on"
```

The builder confirms that `item`'s fields are named `kind`, `app`, `table`, `op`, `rows` and `reply`, as `TableWrite` builds them in `requests.go` line 140.

### 5.2 The tests

**T-A `TestARecorderBlockedInItsRecorderEndsTheRecordingAfterOneDeadline`.** It replaces `TestARecorderBlockedInItsRecorderEndsTheRecordingAfterTwoTurns`; delete the old one. `t.Parallel()`.

Doc comment:

> (owner, 2026-12-02: D2 of S3.2b-2's design as annotated; design s1-1c-12-design-recorder-wait): at a full queue behind a Recorder held inside its call, the router waits one deadline of 100 ms (the owner's D, written here, not read from recWait), and the recording ends then, once, with the queue-full text; the write returns, so detection goes on.

Steps and exact assertions:

1. `ctx := cgCtx(t); c := newRWClock(); r, id, q, release := rwHeld(t, ctx, c.timer)`.
2. `done := rwWrite(ctx, t, r, id)`.
3. A `select`:
   - `d := <-c.armed`: if `d != 100*time.Millisecond`, fatal `"the router's wait at a full queue is %v; want 100ms, the owner's D (2026-12-02)"`.
   - `<-done`: fatal `"the fifth write returned before the router began a wait at its full queue; want it to wait"`.
   - `<-ctx.Done()`: fatal with the ceiling.
4. A non-blocking `select` on `done`. If it is ready, fatal `"the fifth write returned while the clock stood still and the Recorder was held; want the router still waiting"`.
5. `if rs := q.stats(); rs != (RecordingStats{Records: 1}) {` fatal `"the recording while the router waits: %+v; want Records 1 and no failure"`.
6. `c.advance()`. Then receive `rep := <-done` (under the ctx ceiling). Fatal if `rep.err != nil`: the write succeeds, so detection goes on.
7. `if rs := q.stats(); rs != (RecordingStats{Records: 1, Failed: true, Err: rwQueueFull}) {` fatal `"after one deadline: %+v; want Records 1, Failed, %q"`.
8. `if err := r.TableWrite(ctx, id, 0, TablePut, rwRow); err != nil {` fatal. Then `if n := len(c.armed); n != 0 {` fatal `"a write after the recording ended began %d more waits; want none: the recording ends once"`.
9. `release()`. Then `ldWait(t, ctx, q.settled, "the ended recording never settled")`.
10. `if rs := q.stats(); rs != (RecordingStats{Records: 6, Failed: true, Err: rwQueueFull}) {` fatal `"after the release: %+v; want the 6 records queued before the end written, the same failure"`.

Red against today's code: at step 3, the fifth write returns after two yields with no wait begun. This holds only once the seam (step 2 of section 7) is in, which is why the seam is its own commit first. Red at once, deterministic.

**T-B `TestARecorderThatIsBehindIsWaitedFor`** (new). `t.Parallel()`. *(annotated 2026-12-02, as built: the wait count is checked right after the fifth write's reply, before the Drain; checked after the Drain it depends on the scheduler — the OS can deschedule the recorder right after the take that woke the router, and the drain's own puts then arm a second wait while the recording is correct. The 8-records assertion is unchanged.)*

Doc comment:

> (owner, 2026-12-02; design s1-1c-12-design-recorder-wait): at a full queue the router waits for the recorder goroutine, not for the scheduler: a Recorder held inside its call while the clock never moves keeps the router waiting, and once it is let go its first take queues the waiting record; nothing is lost and the recording does not end.

Steps and exact assertions:

1. `c := newRWClock()` (it is never advanced: a clock that never moves). Then `r, id, q, release := rwHeld(t, ctx, c.timer)`.
2. `done := rwWrite(ctx, t, r, id)`. Then `<-c.armed`, as in T-A step 3, without the duration check.
3. A non-blocking `select` on `done`: fatal if it is ready (as in T-A step 4).
4. `release()`. Then `rep := <-done` (under the ceiling). Fatal if `rep.err != nil`.
5. `if _, err := r.Drain(ctx, id); err != nil {` fatal. Then `st, err := r.Stats(ctx)`.
6. `if rs := st.Recording[id]; rs != (RecordingStats{Records: 8}) {` fatal `"recording %+v; want 8 records (the header, the held write, the 4 queued, the waited-for write, the stop) and no failure"`.
7. `if n := len(c.armed); n != 0 {` fatal `"%d more waits; want one in all"`.

Why the count is 8: the drain's `rStop` and `rMarker` are put after the release, while the recorder drains. The marker is not a record (`handle` closes it), so it does not count.

Red against today's code (with the seam in): two yields cannot reach a held recorder, so the fifth write returns without a wait and the recording has failed. Deterministic.

**T-C `TestCloseEndsARoutersWaitAtAFullQueue`** (new). `t.Parallel()`.

Doc comment:

> (design s1-1c-12-design-recorder-wait §3.4): Close stops a router waiting at a full queue at once, whatever its deadline; the recording ends as at a deadline, with the same text.

Steps and exact assertions:

1. `c := newRWClock()` (never advanced). Then `r, id, q, release := rwHeld(t, ctx, c.timer)`.
2. `done := rwWrite(ctx, t, r, id)`. Then `<-c.armed` (as in T-B).
3. `if err := r.Close(ldExpired()); !errors.Is(err, context.Canceled) {` fatal `"Close with an expired ctx: %v; want context.Canceled"`. Close then gives up at once: the recorder is held. It has closed `r.stopped` (`shutdown.go` line 80), as `TestCloseStopsAnIdleRecorderItGaveUpOn` relies on.
4. `select { case rep := <-done: …; case <-ctx.Done(): …}`:
   - on `ctx.Done()`: fatal `"the waiting write never got its reply after Close stopped the runtime: the wait ignores the stop"`;
   - on the reply: fatal if `rep.err != nil`.
5. `if rs := q.stats(); rs != (RecordingStats{Records: 1, Failed: true, Err: rwQueueFull}) {` fatal.
6. `release()`. Then `ldClose(t, r)`.

Red against today's code (with the seam in): no wait begins, so step 2 fails at once.

**T-D `TestRecorderGetsATurnAtOneCPU`** (kept, made deterministic).

- Change: after `New` and before `Add`, add `var waits atomic.Int64` and `r.recTimer = rwNever(&waits)`.
- Before the final check, add `t.Logf("%s: %d waits at a full queue", f.name, waits.Load())`. This is information, not an assertion: how often the queue fills is up to the scheduler.
- The assertion is unchanged: `rs.Failed || rs.Records != want` → fatal.
- New doc comment: "(design s1-1c-7-design-starvation; owner, 2026-12-02, design s1-1c-12-design-recorder-wait): on one P, a caller that feeds the router in a tight loop does not end the recording: at a full queue the router waits for the recorder goroutine to take a record. The deadline never passes here, so only a wait that the recorder's take did not end could end the recording: the test passes whatever the scheduler picks. Not parallel: it sets GOMAXPROCS for the whole process."
- Red evidence: the spike's runs on today's code (2 of 70 under `-race` with a CPU hog), not a deterministic red. The deterministic reds of rule 9 are T-A, T-B and T-C.

**T-E `TestAWaitThatQueuesTheRecordCountsIt`.** It replaces `TestATurnThatQueuesTheRecordCountsIt`; delete the old one. `t.Parallel()`.

Doc comment:

> a record that wait queues is counted as put's own are, so the queue-full text names the records queued before it; at a full queue whose deadline has passed and no recorder goroutine, put ends the recording, once, and signals the overflow.

Steps and exact assertions:

1. `var waits atomic.Int64; halted := make(chan struct{}); q := newRecQ(igRec{}, 1, rwNever(&waits), halted)`. Then `q.q <- recItem{}`: the one slot is full and `queued` is still 0.
2. `go func() { <-q.q }()` (a stand-in recorder that takes one record). Then `if !q.wait(recItem{}) {` fatal `"wait at a full queue whose record was then taken: false; want true"`. This is deterministic: only the send case or the never-passing deadline can be chosen, and only the send ever becomes ready.
3. `if q.queued != 1 || waits.Load() != 1 {` fatal `"queued %d, waits %d; want 1 and 1"`.
4. `q.timer = rwPassed`. Then `if q.put(recItem{}) {` fatal `"put at a full queue whose deadline has passed, no recorder goroutine: true; want false"`.
5. `if st := q.stats(); st != (RecordingStats{Failed: true, Err: "runtime: recording queue full after record 1: the recording stopped; detection goes on"}) {` fatal.
6. `select { case n := <-q.overflow: if n != 1 { fatal }; default: fatal "no overflow signal" }`.
7. `if q.put(recItem{}) {` fatal `"put after the end: true; want false at once"`.

Red-first: none. This is a rename of an existing test onto the new step. Today's code does not compile against it (`wait` does not exist).

### 5.3 Tests that keep their claim (re-read, unchanged code or comment only)

| Test | File | Effect of the wait | Change |
|---|---|---|---|
| `TestRecorderQueueFullEndsTheRecording` | `s3_2b_2_recorder_test.go` | The recorder is held (`rrDouble.hold`), so the first full queue waits 100 ms (wall), then ends. The assertions hold. | Doc comment: "never holds the router: a full queue ends the recording at once" becomes "holds the router at most 100 ms at a full queue (owner, 2026-12-02), then ends the recording, named". |
| `TestDrainWaitsForAStoppedRecordingsQueuedRecords`, `TestDrainMarksAStoppedRecordingIncompleteAtItsDeadline`, `TestAnOverflowedRecordingWritesItsQueuedRecordsThenSettles` (all through `rdOverflowed`) | `recorder_drain_test.go`, `recorder_stop_internal_test.go` | The recorder is held in the header, so the 65th Send waits 100 ms once, then ends. Lines stay 65. | `rdOverflowed`'s loop comment: "the 65th ends the recording" becomes "the 65th waits one deadline (100 ms), then ends the recording". No code change. |
| `TestARecordingThatOverflowsStaysReadable` | `internal/playback/s3_2b_2_fixround_test.go` | The writer is gated, so the recorder blocks once bufio flushes; one wait of 100 ms, then the end. The assertion `Records = lines`, with the message naming it, holds. | None. |
| `TestARecordingThatFallsBehindStops` (line 78) | `internal/playback/s3_2b_2_build_test.go` | The recording is stalled, so one wait of 100 ms during the sends. The alerts are still 20. | Message at line 141: "(detection never waits for the recording)" becomes "(detection waits at most 100 ms for a stalled recording, once)". |
| `TestStartingRowsBeyondRecordQueueRecordInFull`, `TestRouterTakesABatchEndBeforeItsDrainItem`, the remaining recorder tests | various | Never meet a full queue. | None. |

`gate/timing.json` lists `TestRecorderQueueFullEndsTheRecording`, `TestAnOverflowedRecordingWritesItsQueuedRecordsThenSettles`, `TestARecordingThatOverflowsStaysReadable` and `TestARecordingThatFallsBehindStops` at count 10, with caps of 300 s. 100 ms per run is far inside the caps: no change.

### 5.4 Nets (`gate/nets.json`, a law path: the LAW Δ block shows it)

Retire, with this reason for each: `"the yield is gone: the router waits on the queue (design s1-1c-12-design-recorder-wait)"`. Move each `from` into `retired`:

- `starve-1-TableWrite`, `starve-1-BatchEnd`, `starve-1-Tick`, `starve-1-late_Send` (they plant on `goruntime.Gosched()`);
- `starve2-a` (Gosched);
- `starve2-b` and `starve2-c` (`const recTurns = 2`);
- `starve2-d` (turn's select).

Re-anchor (keep each id and `from`; change `find`, `replace`, `test` and `guards`):

| id | find → replace | test | guards |
|---|---|---|---|
| `recheck-P4` | `"\tcase q.q <- it:\n\t\tq.queued++\n\t\treturn true\n\tcase <-expired:"` → `"\tcase q.q <- it:\n\t\treturn true\n\tcase <-expired:"` | `TestAWaitThatQueuesTheRecordCountsIt` | `"P4: a record wait queues is not counted (wait's q.queued++ dropped)"` |
| `recheck-P6` | `"\tcase <-expired:\n\t\treturn false\n"` → `"\tcase <-expired:\n\t\treturn true\n"` | `TestARecorderBlockedInItsRecorderEndsTheRecordingAfterOneDeadline` | `"P6: wait reports the record queued at the deadline when it was not"` |
| `recheck-P6b` (as built: not marked `reanchored` — its find and replace equal its plant's; only its test and guards change) | unchanged (`"\tn := configured\n"` → `"\tn := configured + 1\n"` in app.go) | `TestARecorderBlockedInItsRecorderEndsTheRecordingAfterOneDeadline` | `"P6b: each recording queue one slot larger: the fifth write fits and no wait begins"` |
| `g10-1-size-revert` | `"recordQueueFor(r.cfg.RecordQueue, app.Loads)"` → `"r.cfg.RecordQueue"` (app.go; the old find no longer matches once `newRecQ` takes four arguments) | unchanged | unchanged |

New plants. Write them first as `docs/sprints/s1-1c-12-plants/recorder-wait.json`, an array in the E1 plant files' shape: `id`, `note`, `file`, `find`, `replace`, `test`, `pkg: "./internal/runtime"`. Then add each as a net with `from: "docs/sprints/s1-1c-12-plants/recorder-wait.json#<i>"`, `pkg: "internal/runtime"`, `expect: "caught"`, and the timeout below:

| # | id | file | find → replace | test | timeout |
|---|---|---|---|---|---|
| 0 | `rwait-no-take` | recorder.go | `"\tselect {\n\tcase q.q <- it:\n\t\tq.queued++\n\t\treturn true\n\tcase <-expired:"` → `"\tselect {\n\tcase <-expired:"` | `TestARecorderThatIsBehindIsWaitedFor` (red at the 60 s ceiling) | `180s` |
| 1 | `rwait-no-halt` | recorder.go | `"\tcase <-q.halted:\n\t\treturn false\n"` → `""` | `TestCloseEndsARoutersWaitAtAFullQueue` (red at the ceiling) | `180s` |
| 2 | `rwait-d` | recorder.go | `"const recWait = 100 * time.Millisecond\n"` → `"const recWait = 200 * time.Millisecond\n"` | `TestARecorderBlockedInItsRecorderEndsTheRecordingAfterOneDeadline` | `120s` |
| 3 | `rwait-gives-up` | recorder.go | `"\texpired, release := q.timer(recWait)\n\tdefer release()\n"` → `"\texpired, release := q.timer(recWait)\n\tdefer release()\n\tif expired != nil {\n\t\treturn false\n\t}\n"` | `TestARecorderThatIsBehindIsWaitedFor` | `120s` |

Plant 3 gives up at once with any real clock: rwClock's channel is non-nil.

## 6. Docs (question 5)

### 6.1 `docs/sprints/decisions.md`

Annotate, never rewrite (ground rule 4). One owner per file: the coordinator writes these, from this text.

- **New section** (and its row in the index table at the top, date 2026-12-02): `### Owner decisions, 2026-12-02 — the recorder's wait at a full queue`. Its body is D-A, D-D, D-C and D-P of section 1.2, plus:
  - the evidence: the spike's counts and its trace;
  - "Rejected: B (more yields: a lower rate, not a fix), C (a scheduled-since counter: still a count of scheduler chances; S1.1c-7's waiting flag failed 34–37 of 50), D (keep two yields and weaken the test: removes the red, not the recording loss)."
- **Append, at the end of item 2 of `Owner decisions, 2026-11-06 — S3.2b-2's design (after the architecture review)`** ("When the recording falls behind, it stops; detection never waits"):
  > *(annotated 2026-12-02: at a full queue the router now waits at most 100 ms per record for the recorder goroutine to take one; a recorder that takes none in that time ends the recording as before, and one that keeps taking records paces detection; [the recorder's wait at a full queue](decisions.md#owner-decisions-2026-12-02--the-recorders-wait-at-a-full-queue).)*
- **Append, at the end of item 1 of `Owner decisions, 2026-11-22 — the starvation fix under load`** ("The flag is dropped: … yields at most twice …"), and at the end of its item 2 ("The bound stays at 2"):
  > *(annotated 2026-12-02: the yields are gone; the router waits on the queue up to 100 ms, [the recorder's wait at a full queue](decisions.md#owner-decisions-2026-12-02--the-recorders-wait-at-a-full-queue).)*
- **Append, at the end of the `2026-11-22 — the recorder's starvation and C7's timing` item 2 annotation:** the same link.

Verify the anchor `#owner-decisions-2026-12-02--the-recorders-wait-at-a-full-queue` with the `doclinks` row (T2).

### 6.2 `internal/runtime/recorder.go` comments

- **The `recQ` doc (lines 41–46),** first sentence:
  > recQ is one app's recording (owner D2 of S3.2b-2's design as annotated 2026-12-02; review F2; MUST 13): a bounded queue the router puts records on, waiting at a full queue at most recWait for the recorder goroutine to take one (wait), drained in order by the app's recorder goroutine, the only caller of the Recorder.

  Keep the rest. Replace "A full queue or the Recorder's first error" with "A full queue the recorder does not empty within recWait, or the Recorder's first error".
- **The `recTurns` doc and const (lines 71–79):** removed. `recWait`, `recTimer` and `wallTimer` take their place (section 3).
- **`put`, `wait`:** as in section 3.3.
- **`run`'s doc (lines 189–192),** last sentence:
  > It tells the router nothing: a router waiting at a full queue is parked on the queue's send, so this goroutine's next receive queues its record and wakes it (wait).
- **The `ended` field's comment:** "(a full queue the recorder did not empty within recWait, Close during that wait, or it saw the goroutine fail)".

### 6.3 `internal/runtime/runtime.go`, `Config.RecordQueue`'s doc (lines 90–93)

Replace the two sentences "At a full queue the router first gives up the processor, at most twice, and offers the record again; if the queue is still full, the recording ends (owner D2 of S3.2b-2's design)." with:

> At a full queue the router waits for the recorder to take a record, at most 100 ms per record; if it takes none in that time (a Recorder blocked on disk or network), the recording ends (owner D2 of S3.2b-2's design, as annotated 2026-12-02). A blocked Recorder costs that wait once; one that keeps taking records more slowly than the input arrives paces the input.

Keep the remaining sentences. This is a doc change to an exported field. The signature is unchanged.

### 6.4 Design notes to annotate

- **`docs/sprints/s1-1c-7-design-starvation.md`:** add one annotation line under its existing annotation (line 5):
  > *(annotated 2026-12-02: the yields are replaced by a bounded wait on the queue, [s1-1c-12-design-recorder-wait.md](s1-1c-12-design-recorder-wait.md); its §3 describes code that no longer exists.)*
- **Closed sprint notes and reviews** that mention "never blocking" or "at most twice" (`s1-1c-1-plan-check.md`, `s3-2a-2-design.md`, and the reviews) stay as they are. Section 6.1's annotations carry the change. ADR-0015's "never blocking" is about the LAW Δ row, not the recorder.

## 7. Ordered build steps and proofs (question 6)

Each step is one commit of one kind. Run T0 at each commit (the hooks). Commit subjects carry no AI attribution (ground rule 20).

1. **`docs(sprints)`:** this note. The coordinator adds the decisions entry and the annotations (section 6.1) in the same commit or the next.
2. **`refactor(runtime)`: the deadline's seam, no behaviour change.**
   - Add `recTimer`, `wallTimer` and the `recQ` fields `timer` and `halted`.
   - Change `newRecQ`'s signature (section 3.3) and its caller in app.go.
   - Add the `Runtime.recTimer` field, and set it in `build`'s literal.
   - `turn` and `recTurns` stay; `wait` and `recWait` do not exist yet.
   - Update `TestATurnThatQueuesTheRecordCountsIt`'s `newRecQ(igRec{}, 1)` to `newRecQ(igRec{}, 1, wallTimer, make(chan struct{}))`, so the package compiles.
   - Re-anchor `g10-1-size-revert` (section 5.4) in this commit, because this commit changes its line.
   - T2 (`make check`): exit 0.
3. **`test(runtime)`: red first.**
   - Add the fakes and helpers of section 5.1.
   - Add T-A, T-B and T-C, with T-A under its new name. Delete `TestARecorderBlockedInItsRecorderEndsTheRecordingAfterTwoTurns`.
   - Run `go test -run '^(TestARecorderBlockedInItsRecorderEndsTheRecordingAfterOneDeadline|TestARecorderThatIsBehindIsWaitedFor|TestCloseEndsARoutersWaitAtAFullQueue)$' -count=1 ./internal/runtime` and read the exit code yourself: it must be 1, each test failing at "returned before the router began a wait".
   - Commit with the red recorded in the message ("red: …"), as the repo's test-first commits do.
   - T-A, T-B and T-C reference `recWait` nowhere, and `RecordingStats` and `rwQueueFull` exist, so the commit compiles.
   - The deleted test's nets (`recheck-P6`, `recheck-P6b`, `starve2-b`, `starve2-c`) are stale from here until step 5. If `nets-anchors` at T0/T1 refuses the commit, fold steps 3–5 into one test-then-fix pair: the test commit with the red run recorded, then the fix commit with the nets. The red run is the proof either way.
4. **`fix(runtime)`: the wait.**
   - `recWait`, `wait`, `put`'s call, `turn` and `recTurns` deleted, `turns` deleted, the `goruntime` import dropped, all of section 6.2's comments.
   - T-E replaces `TestATurnThatQueuesTheRecordCountsIt`.
   - T-D gets `rwNever` and its new comment.
   - Section 6.3's doc, and section 5.3's comment and message edits.
   - Green: the step-3 command exits 0. Then run `go test -race -run '^(TestARecorder|TestCloseEndsARoutersWait|TestAWaitThat|TestRecorderGetsATurnAtOneCPU)' -count=20 ./internal/runtime`: exit 0.
5. **`chore(gate)`: the nets.** Section 5.4: the retirements, the re-anchors, the four new plants, and `docs/sprints/s1-1c-12-plants/recorder-wait.json`. Prove each changed or new net caught:
   - apply its plant by hand on a scratch copy;
   - run its test;
   - expect a non-zero exit;
   - revert.
   The cheapest proof is the gate's net runner for the changed ids, if `gate/bench/nets.py --help` offers a selection; otherwise `make nets` (all 284 nets: heavy, owner's call).
   `nets-anchors` (T2) must be green.
6. **T2:** `make check` on the head. Exit 0, read from the `exit:` line.
7. **The race row under load (the spike's conditions).**
   - Build once with `go test -c -race -o <scratch>/rt.race.test ./internal/runtime`.
   - Then run `python3.15 -I -B gate/bench/load.py --hogs 28 --wall 1800 -- -race -run '^TestRecorderGetsATurnAtOneCPU$' -count=100 ./internal/runtime`. It must print `TestRecorderGetsATurnAtOneCPU: 100/100 under load` and exit 0.
   - Repeat with `-cpu 1` added after `-race`. The spike's second red was `Tick`, at `-cpu 1`.
   - Then run the same with `-run '^(TestARecorderBlockedInItsRecorderEndsTheRecordingAfterOneDeadline|TestARecorderThatIsBehindIsWaitedFor|TestCloseEndsARoutersWaitAtAFullQueue|TestAWaitThatQueuesTheRecordCountsIt|TestRecorderQueueFullEndsTheRecording|TestAnOverflowedRecordingWritesItsQueuedRecordsThenSettles)$' -count=50`: N/N each.
   - Serialise these runs (accuracy first): one load run at a time, each in the background, never with a shell `&`.
8. **T4:** `make vulndb` if the copy is more than 7 days old, then `make strict-gate`. Exit 0 read from the `exit:` line, with its race row green.
9. **Rule 13a: the benchmark comparison.**
   - Build `<scratch>/rt.before.test` at `1e5bc888` (a detached scratch worktree) and `<scratch>/rt.after.test` at the head, both with `go test -c -o … ./internal/runtime`.
   - Run `python3.15 -I -B gate/bench/compare.py --before <scratch>/rt.before.test --after <scratch>/rt.after.test --bench '^(BenchmarkSendPath|BenchmarkSendPayloadPath|BenchmarkTableWritePath|BenchmarkTableWritePathRecorded)$' --dir internal/runtime --pairs 10 --before-label main-1e5bc888 --after-label recorder-wait`.
   - Read the last line and the medians.
   - If any benchmark is ≥ 5 % slower with p < 0.05, re-run once. If it is confirmed, **stop** (rule 13a): the area gets an architecture review, and the owner decides.
   - A difference in allocations (compare.py's exact check) on a recorded variant is reported to the owner with the wait count per op. It is not waived.
10. **`docs(sprints)`:** the record. Add each run's exit code, wall time and counts to the sprint record, and update the status line.
11. **GitNexus before the PR:** run `detect_changes` with `{"scope": "compare", "base_ref": "main"}`. Expect changed symbols `put`, `wait` (new), `turn` (removed), `newRecQ`, `newAppState`, `build`, `recQ`, `Runtime`, `recTimer` and `wallTimer` (new), and the tests. No process outside `Runtime`.

## 8. Risks and mitigations

| Risk | Mitigation |
|---|---|
| A moving but slow Recorder now paces detection, where today the recording ends. | The owner accepted this with D-A. It is stated in `Config.RecordQueue`'s doc and `recWait`'s comment. A product that prefers losing the recording to slowing detection would need another decision. |
| A test fake left on a production path. | `recTimer` is unexported and set only by `build`. Tests set it after `New`. No exported surface. |
| `wallTimer` leaks a timer per wait. | `release` (`t.Stop`) is deferred in `wait`. Since Go 1.23 (go.mod says 1.27) an unstopped, unreferenced timer is collectable anyway. |
| The law "no sleep or polling" read in spirit. | A bounded park on a channel with a deadline is neither a sleep nor a poll. The reviewers judge it, since the test cannot. It is the router's first wall-time wait (the ticker is its own goroutine). |
| A wait at `applyLoads` with no recorder running. | Impossible under `recordQueueFor`. Under the plant it costs D, and the plant is still caught. |
| The race build picks the deadline over a take that arrived at the same instant. | A correct outcome (the recording ends after D). No test makes both ready. |

## 9. Pre-mortem (the-fool)

"The fix shipped and the flake came back." The only way the recording ends at a full queue is now `expired` or `halted`. Under `rwNever`, `expired` never fires, and `halted` fires only at Close, which T-D does not call before Drain and Stats. So a red T-D would mean one of three things:

- the recorder did not take a record for ever, which is a hang, caught by the ceiling;
- `igRec` failed, which it cannot;
- the code is not this design, which the nets catch.

"Production loses recordings it kept before." Not possible: every case that queued a record before still queues it. The wait only replaces two yields with up to D of parking.

"Something hangs." Every wait ends within D, or at Close. Section 3.4 lists each caller.

## 10. Questions for the owner

*Answered 2026-12-02, all as recommended: the queue's own send is the signal; Close during a wait ends the recording with today's queue-full text; the nets change as listed in §5.4; a replay given a Recorder waits like a live run.*

1. **The signal is the queue itself (recommended; a design choice inside option A, not a change to it).** The router parks on its send to the full queue. The recorder's next take queues the record and wakes the router in one step. There is no separate "took one" channel and no added work per record on the recorder. Pro: zero hot-path cost, no stale signals to clear. Con: none found. The alternative (a one-slot signal channel per record) costs a channel check per record. Object if you want the explicit signal.
2. **Close during a wait ends the recording with today's queue-full text (recommended).** This is what Close in the middle of the two yields produces today. The alternative is a distinct text ("the runtime closed while the recording waited"), which is a user-visible text change for a rare case.
3. **The fix touches `gate/nets.json` (a law path).** It retires 8 nets that plant on the removed yields, re-anchors 4, and adds 4 that plant on the wait (section 5.4). The LAW Δ block will show them. Confirm that this is intended.
4. **A Sync (replay) given a Recorder would wait 100 ms once** where today it ends the recording at once. No caller gives a Sync a Recorder. Recommended: accept it. Alternative: refuse a Recorder in `NewSync`, which is an API behaviour change for no current caller.

## Appendix: graph and freshness

- **GitNexus:**
  - `impact turn` upstream: 1 direct (`put`), 10 in all, LOW, exact.
  - `impact put` upstream: 6 direct, MEDIUM, lower-bound. The dropped site is `tickApps` (`router_in.go` line 92), confirmed by reading.
  - `impact newRecQ` upstream: `newAppState`, then `build`. LOW, exact.
  - `recQ.run` is not changed by this design, so its impact was not needed.
- **Freshness:** the MCP context resource was not readable in this session, so the index commit was not read. The index predates S1.1c-12's renames. Every name above was confirmed by reading the files at `1e5bc888`.
