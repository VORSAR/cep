# ADR-0016: Lifecycle — the order in which the engine and an app come up and go down, and a connector's session

## Status

Accepted (owner, 2027-01-02: [decisions](../../sprints/decisions.md#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 3 to 9). Before that it was
reviewed four times: a design review by an independent reviewer, a blind architecture review, a QA review of
testability, and a fresh architecture re-check of sections 1 to 6.

It annotates ADR-0012 §3 (the lifecycle's order) and ADR-0008 §1 (the connector contract), and leaves ADR-0015 §2.2
(the facade has no goroutine and no channel) as it is.

## Context

The owner's direction, 2027-01-02: the start and stop of sources and sinks is a lifecycle, to be solved as
architecture before any implementation; and "there needs to be deterministic init order and stop order of the sub
systems of cep before things comes to live and become completely stopped".

What the engine does today was read from the code at `d3692cb92` (the tree of main `eeeba8a9f`). Six measurements:

| # | Observed | Where it comes from |
| --- | --- | --- |
| M1 | `Start`, `Push`, `Close`, `Stop` on an in-memory source with a buffer of one lost the accepted row: 32 of 32 at one CPU, and 60 of 60 when the source's `Open` is made to enter after the stop. Ten of the 32 stops reported no source error. (Finding F36 of the S4.1b code review.) | `Start` returns once the goroutine of `Open` is launched. `Close` waits only for a pump that is running (`opened` is set inside `Open`). `Drain` refuses the app's input before it cancels the sources. |
| M2 | A source that binds a port already in use: `Start` returned nil, the stream's counters stayed zero, and the bind error appeared only in `StopReport.SourceErrors`. | Everything a source can fail at happens inside `Open`, after the app is live. |
| M3 | During `Stop`, a source's last row, its batch end and the program's batch end all returned `ErrStopped`. The recording held no row and **both** batch ends; `Batches` was 2, `AfterDrain` 0. | `BatchEnd` queues an end it has refused (`queueRefusedBatchEnd`), and the router records it until it has taken the drain item (`inputApp`). Known issue S3.3-1-3, forwarded to S8. |
| M4 | `Emit` returned nil for a row dated past `Config.MaxAhead`; the router then rejected it; no output, no source error. | `Emit` returning nil means "handed to the intake". The engine's judgement comes later. |
| M5 | A type that embeds a built-in source and has its own `Open` satisfies both today's `Source` and a `Source` with a new required method. Through the new method the embedded source runs and the type's own `Open` never does. | Go promotes the embedded type's methods. |
| M6 | A `Send` held between the gate and the intake while a `Stop` ran to its end: `Send` returned nil, the row reached no rule, `AfterDrain` was 1. 20 of 20 and 60 of 60. | The gate is two atomic reads, and nothing joins a call that has passed it before the drain item is queued. |

M1 (the forced form), M3 and M6 ran under `-race` at 1 and 4 CPUs; M2 to M5 also at 14.

The other facts this decision stands on:

- A connector has one call today: a source `Open(ctx, emit)`, a sink `Accepts` and `Write`. Nothing tells it to get
  ready or to finish gracefully. A sink learns that it is over only through its context, at the removal.
- ADR-0012 §3 has `Start` "connect sinks (retry)" first. Nothing connects a sink.
- `Runtime.Close` stops the apps one after the other, then ends the router, the shards, the ticker and whatever is
  left on one signal, in no order among them.
- ADR-0008 keeps the connector contract open until Phase 5. The only built-in connector is `io/inmemory`. S5.1 builds
  the first transports (HTTP in, webhook out).
- Recorded decisions that stand: a stopped app stays stopped and a restart is a new `Deploy` (2026-11-07, 1); the
  ticks stop before the sources (2026-11-04, D3); a drain ends the app's input (2026-11-05, F5); a source's panic ends
  the process and a sink's is counted (2026-11-08, 2; 2026-11-05, F1); the flusher never retries (2026-11-07, 3).
- Decided and not yet built (job P6c): every successful `Stop` gives the same report, with
  `StopReport.SourcesRunning`, and a stop that a source merely noticed is no source error (2027-01-01, 3 and 6).
- Behaviour that tests pin today and this design keeps: a `Stop` of a deployed app stops it for good; a `Stop` whose
  context has ended before it queued anything leaves the app as it was; an output held by a sink is delivered and
  never dropped by a stop that ran out of time, and a repeated stop waits for the same flush; `Undeploy` waits for
  the router's answer past its caller's context once queued.
- Behaviour that changes on purpose: today the activation waits for the router the same way. In this design a start
  returns at its bound (section 5), and its caller still learns for certain whether the app went live.

Two systems with the same problem, read from their source: the OpenTelemetry Collector starts "in reverse topological
order so that downstream components are started before upstream components" and stops upstream first, so "that each
component has a chance to drain to its consumer before the consumer is stopped"; Siddhi gives a source `init` (no
connection), `connect`, `disconnect` and `destroy`.

## Decision

### 1. One lifecycle, and who owns it

`internal/runtime` runs every start and stop as a fixed list of named steps, and owns every goroutine, gate and
report of it. The facade `cep` adapts public values into the runtime's function values and holds no order of its own.
`cepio` holds the contract's types and starts nothing.

**One authority for an app's state.** The state of section 3 belongs to the app's *lifecycle turn*: `Start`, `Stop`
and `Undeploy` of one app, and `Close`'s work on it, take that turn one at a time. A call waits for the turn until its
own bound (I10), so a caller that left never holds another. Whoever holds the turn publishes the state for the fast
path (one atomic read in the gate). The router keeps only what the intake's order needs (activated, quiet, drained,
removing), each set by an item the turn's holder queued. Today two authorities, the caller's phase and the router's
flags, are reconciled by `opened`, `holds` and `restorePhase`; those go.

The turn is held while connector code runs. It is not a lock in the sense of I9: every waiter leaves at its own
bound, and the router, the shards and other apps never wait for it. Three things act without the turn: a cancel of an
attempt, the worker that releases a session, and the runtime's abort. So an app's state and each session's state move
by a compare-and-swap of their own.

"Deterministic" means: the **permissions, acknowledgements and reports** come in a fixed order, and each step is
complete, or named as incomplete, before the next begins. An order is claimed only for calls of which one returns
before the next is made. It is not claimed for goroutines that run side by side, and two network requests that arrive
at the same time get no artificial order: the intake orders them, and the recording keeps that order.

### 2. Invariants

Binding on every implementation. The signatures of section 7 may change; these may not. Each names its instrument.

| # | Invariant | Instrument |
| --- | --- | --- |
| I1 | At a start, every sink is prepared before any source, and every source before the app is live. At a stop, before the drain barrier every source has ended, or is cut off from the intake with every call it had entered decided; and every sink is finished after its last output. | `TestTheStartAndStopCallsComeInTheFixedOrder` |
| I2 | Everything that can fail in a start happens before the commit. A failed start leaves no starting row, no tick, no output, no recording activity and no running source. A source bound by `cepio.Scheduled` is the named exception: it can fail after the commit, and says so in its state. A start that the runtime's abort ends after its commit is no failed start in this sense: its effects stay, and the runtime is closing. | `TestStartFailsWhenASecondListenerIsTaken` |
| I3 | Every session a start prepared has exactly one owner at every moment, and is released exactly once. | a ledger in every fixture; `TestEverySessionIsReleasedOnce` |
| I4 | A committed session's run is launched, or the session is released: always. A stop that comes at the same moment sees no run of the attempt, or all of them. | `TestAStopAndAStartMeetAtTheCommit` |
| I5 | A stop has one cutoff per app. From it on, no new work is admitted: not from the program, not through `Begin`. A queue's own gate closes when the cutoff tells the queue, and what it had accepted until then is admitted work. | `TestEveryUnitIsAdmittedOrRefusedAcrossTheCutoff` |
| I6 | Work admitted before the cutoff may be finished until the bound of the call that leads the stop: its rows and its batch end reach the engine. What a bound revoked stays revoked for a later call with more time. | `TestAnAdmittedBodyFinishesAfterTheCutoff`, `TestAnAdmittedBodyIsRevokedAtTheDeadline` |
| I7 | Before the drain barrier is queued, every admitted unit is complete or revoked, and every call that passed the gate has been decided. No caller is told nil for something behind the barrier. | `TestASendPastTheGateIsDecidedBeforeTheBarrier` |
| I8 | An input refused at the gate is counted, and never queued or recorded. | `TestARefusedInputIsNotRecorded` |
| I9 | No connector code runs under a lock of the runtime, or on the router's or a shard's goroutine. | `TestNoConnectorFunctionRunsUnderALifecycleLock`; an `archcheck` rule |
| I10 | Every wait of a lifecycle call is bounded: by the caller's context, and for a caller without a deadline by `Config.Grace`. That covers the wait for the turn. Past the bound, what has not returned is named, stays tracked, and is never reported as released. Two waits go past a caller's context, each with its own end: a start that failed waits for its rollback for at most `Config.CleanupBudget` more; and a removal that is queued waits for the router's answer or the runtime's abort, as today. When `Config.Grace` ends a wait whose caller's context has not ended, the call returns an error that wraps `context.DeadlineExceeded` and names the engine's limit. | `TestEveryConnectorCallThatIgnoresItsContextIsAnsweredAtTheDeadline` |
| I11 | The engine never finds a lifecycle operation by asserting a type or by reflection. A binding is an explicit value, and a type offers a plan or a plain interface, never both. | an `archcheck` rule; a decoy test |
| I12 | A complete recording replays the same outputs: the header first, each input at its place in intake order, the stop record with the barrier. A recording that was cut stays visibly incomplete. The counter of refused inputs is not part of what replays. | `TestARecordingAcrossAStopWithAdmittedWorkReplaysTheSame` |
| I13 | The lifecycle operations of one app run one at a time. | `TestAStopAndAStartMeetAtTheCommit` |
| I14 | The cutoff waits for no room in the intake and for no turn: it takes effect for every app it is given, also while the intake is full and the router held, and it keeps its order against the ticks. | `TestTheCutoffNeedsNoRoomInTheIntake` |

### 3. States

**The runtime:** `building` → `ready` → `closing` → `closed`. `closed` is published only when every goroutine the
runtime tracks has returned, the late cleanups of section 6 included. A `Close` that met its deadline returns its
context's error and leaves the runtime `closing`; a later `Close` waits for the same end.

**An app.** One row per state and call. "Input" is the program's `SendRow`, `EndBatch` and table writes. `Close`
does to every app what `Undeploy` does, and the calls it beats get `ErrClosed`.

| State | `Start` | `Stop` | `Undeploy` | Input |
| --- | --- | --- | --- | --- |
| `deployed` | → `starting` | → `stopped`, with an empty report | → `removed` | `ErrNotStarted` |
| `starting`, before the commit | `ErrStarting` | cancels the attempt; the app is `stopped` when the rollback has ended; an empty report | the same, then → `removed` | `ErrNotStarted` |
| `starting`, committed | `ErrStarting` | waits for the turn; the start returns nil; then the row `live` | the same | accepted once the launch is done |
| `live` | `ErrStarted` | → `stopping` → `stopped` | the stop, then → `removed` | accepted |
| `stopping` | `ErrStopped` | continues the stop under its own bound | continues it, then removes | `ErrStopped`; admitted units may finish |
| `stopped` | `ErrStopped` | the first successful report | → `removed` | `ErrStopped` |
| `removed` | `ErrUndeployed` | `ErrUndeployed` | `ErrUndeployed` | `ErrUndeployed` |

- **The commit** of a start is the router's taking of the activation (section 5). A cancel after it has no effect.
- **A cancel is the commit of a stop in `starting`.** A call whose context has already ended cancels nothing and
  returns its context's error. Once an attempt is cancelled, the app never returns to `deployed`: the attempt's own
  goroutine publishes `stopped` when its rollback has ended. The call that cancelled waits for that until its bound.
- **The start that was beaten** returns a `*StartError` with the step `cancelled` that wraps `ErrStopped`, or
  `ErrClosed` when a `Close` beat it. `ErrUndeployed` is returned only by calls made after the removal.
- **Only a start that failed by itself,** and whose rollback released everything, returns to `deployed`. While a
  `Prepare` or a cleanup of it has not returned, or a cleanup returned an error and left ownership open, the app
  stays `starting`, and `Start` returns `ErrStarting` naming that binding. When the last of them returns cleanly, its
  worker moves the app back to `deployed`. `Stop` and `Undeploy` do not wait for such a leftover: they go through,
  and it stays tracked by the runtime and visible in `Connectors()`.
- **`live` lasts until the gate closes** in the stop's cutoff (section 6, step 2). A `Stop` whose context ends before
  its cutoff is committed changes nothing and returns its context's error, as today. A `Stop` of a stopped app with
  an ended context returns that context's error, as today.

**A connector's session:** `prepared` → `running` → `ended` (its run returned nil), `failed` (it returned an error)
or `outstanding` (it has not returned at a bound) → `released`. A source bound by `cepio.Scheduled` is `scheduled` in
place of `prepared`. A sink's session is `prepared` → `writing` → `finished`, or `outstanding`.

### 4. The engine's own order

| Step | Done when |
| --- | --- |
| **`New`** 1. build | configuration, queues, clocks and the stop signals exist; nothing is admitted |
| 2. core | the router, then each shard in ascending id, has acknowledged that its loop runs |
| 3. ticker | if `Config.TickEvery > 0`: its loop has acknowledged, with its first timer armed |
| 4. admission | `New` returns: `Deploy` is possible only from here |
| **`Close`** 1. admission | no new `Deploy` or `Start` begins; every attempt under way is cancelled; the calls inside are waited for |
| 2. cutoff | every live app gets its cutoff (section 6, step 2), in reverse deploy order. The cutoff waits for nothing (I14), also not for the turn of an app that another call is stopping, so one app's hung source does not take the time of another app's handover |
| 3. apps | every app in reverse deploy order: the rest of its stop, then its removal, each waited for |
| 4. ticker | the ticker is told on a signal of its own and joined while the router still answers. From here no tick is in flight and none can come |
| 5. core | one signal to the router and the shards, all joined. They exchange work in both directions, so no order among them is claimed |
| 6. closed | published when every tracked goroutine has returned |
| **At `Close`'s deadline** | one abort signal to everything. The abort only signals. A start it finds between its commit and its launch is ended by that start's own goroutine, which releases its sessions and returns `ErrClosed`. Every session is released by the rule of section 6. A sink's `Finish` is called by its flusher once its `Write` has returned, or by the rollback's worker where no flusher exists. `Close` returns its context's error joined with one error per binding that has not returned; they stay tracked |

### 5. An app starts

`Deploy` stays dormant, as today: it validates options, topology, schemas, output modes, starting rows and every
field of every plan, and acquires nothing. Bindings get one stable order: the stream's index in the program, then the
binding's index in option order. (Today `bind` lists the program's annotated sources before those bound in Go.)

`Start`, under the app's lifecycle turn. Steps 2 and 3 are one call after the other; each returns before the next:

1. **Reserve.** The app is `starting`. No lock of the runtime is held while connector code runs.
2. **Prepare the sinks,** in binding order. A sink validates and acquires what it needs locally. It does not need
   its receiver to answer: delivery and its retries stay the connector's (2026-11-07, 3).
3. **Prepare the sources,** in stream order. A source binds, dials or opens, and emits nothing. Right after each
   `Prepare` its session's fields are checked; a session with a missing function is a failed prepare, and whoever
   returned it owns what it acquired.
4. **Commit.**
   1. The attempt queues the activation, which carries the attempt, and waits until the router has taken it, until
      its own bound, or until a cancel.
   2. The router, when it takes the item, commits the attempt by one compare-and-swap (pending to committed), writes
      and records the tables' starting rows, and opens the app's ticks, as today. An attempt that its bound or a
      cancel withdrew first (pending to withdrawn) is an item that does nothing. **The router's compare-and-swap is
      the commit.** Before it, the way back is the rollback; after it, the way down is the stop. So a stop can beat
      an activation that is queued, and a held-up router holds no start past its bound. From the commit on, the
      start's goroutine finishes the launch whatever its caller's context does, and `Start` returns nil: a bound
      that ends after the commit does not turn a live app into an error.
   3. The launch, in one step that excludes the runtime's abort: the flushers and the recorder start, every run is
      registered and launched, and the gate opens. If the abort got there first, nothing is launched: the start's
      goroutine hands every session to a cleanup worker, which calls `Quiesce` and then `Release`, and returns
      `ErrClosed` (I4). That is the end of a
      committed attempt in a runtime that is closing, not a rollback: the starting rows are applied and their
      records queued, though no recorder has run to write them; the ticks were opened; and no retry is offered.
5. `Start` returns nil. The app is `live`.

The sources are prepared before the starting rows are written, and emit nothing before them. The effect of
2026-11-07 (2) holds; its wording "before any source opens" has a note (owner, 2027-01-02, 9).

**Rollback** (a failure in step 2 or 3, a withdrawn attempt, a cancelled one). The attempt owns every session until
the launch, and nobody else releases one before it. A worker the runtime tracks calls the cleanups one after the
other in reverse order: the sources' `Release`, then the sinks' `Finish` (no flusher exists yet). They share one
budget: the caller's context while it lives, then `Config.CleanupBudget`. When the budget ends, each cleanup not yet
called is called on a tracked worker of its own with an ended context, so that one that hangs holds no other; what
does not return is `outstanding`. `Start` waits for the rollback, past its own context for at most
`Config.CleanupBudget`, and returns a `*StartError` with the stream, the step, the cause and each cleanup that
failed. A `Prepare` that ignores its context does not hold `Start` past its bound: its worker stays tracked, and it
releases at once a session that arrives late.

### 6. An app stops

`Stop`, under the app's lifecycle turn. Each step is complete, or named at the bound, before the next:

1. **Reserve.** A later `Stop` joins the one under way and is answered by its own deadline (as built by job P6b). A
   caller that leaves does not cancel the stop it joined.
2. **Cutoff,** three acts one after the other, none of which waits:
   1. the ticks are quiet for the app from this instant (2026-11-04, item 3; 2026-11-07, 1). **This commits the
      stop.** A stop whose context ended before it leaves the app as it was. It needs no room in the intake (I14).
      Today the quiet item is queued into the same bounded intake as the events, so a held router with a full
      intake would hold every cutoff. How the router learns of the cutoff in order is S4.1b-3's design. A time
      alone cannot order it: two ticks can carry the cutoff's own instant, and a tick can be queued after the
      cutoff with a time that was read before it. It takes one ordering point that the admission of a tick and the
      cutoff share, or a place in the intake that is always free for the cutoff;
   2. the gate closes: the program's input is refused and counted, and `Begin` fails. No silence that the refusal
      creates can fire an alert: a tick that still counts for the app is ordered before the cutoff;
   3. every source is told: `Quiesce`, each on a worker of its own. A queue closes its own gate here.

   A bound that comes inside step 2 first completes it.
3. **Handover.** Units admitted before the cutoff finish: their rows and batch ends go to the engine. The runtime
   waits until every unit is complete, and every `Quiesce` and every run has returned.
4. **Settle.** The runtime seals every handle of the program's input and every unit, and waits until each call that
   had entered is decided (I7). A call that waits for room in the intake is woken by the seal. The releases are not
   waited for here.
5. **Barrier,** as today: the drain item; the clocks one past the newest event; each shard's answer; a marker
   through each sink queue; the recording's stop record, which is queued with the barrier and says only that the
   replay's input ended.
6. **Finish the sinks.** Each flusher calls `Finish` once, after its last `Write` has returned, and ends. `Finish`
   runs under the session's own context, as `Write` does, and not under a caller's: a `Stop` that runs out of time
   while a sink flushes returns its error, the flush goes on, and a later `Stop` waits for the same one. A flush that
   fails for good is kept with its step and shown to every later call. The recorder's goroutine ends when the stop
   record is written. The stop then joins the sources' releases, until its bound. The app is `stopped`: it holds no
   connection and no goroutine of a connector, unless `Connectors()` names one as `outstanding`.

**The release is the session's own rule,** not a step of one caller's stop. A worker the runtime tracks releases a
source's session, once, as soon as the cutoff or the abort has come and its run, its `Quiesce` and its units are over
(complete or revoked, the calls inside decided). So a listener's port is free from then on, whatever a sibling that
hangs or a caller that left does, and the barrier never waits for a release.

**At the bound** (the deadline, or `Config.Grace`), only what the current step waits for is cut. In steps 2 to 4:
every unit is revoked, so that an `Emit` that resumes fails and nothing can be queued behind the barrier, and the
runs' contexts are cancelled. In steps 5 and 6 nothing is cut: the flusher goes on, a later `Stop` waits for the same
flush, and no output is dropped, as today. A sink's context ends only at `Undeploy` and at `Close` (owner,
2027-01-02, 5). `Stop` returns its context's error; `Connectors()` names each session that has not returned.

**The runtime's abort ends every wait of a stop as a bound does,** the wait of the stop that leads too, and that call
returns `ErrClosed`. Today only the calls that wait for the turn see the abort: a `Stop` with no deadline that waits
for a source stays blocked after `Close` has given up, until the source returns. `Config.Grace` does not cover this,
since it can be set to none, and a long one can outlast the abort. The source stays tracked until it returns.

**After a bound.** A later `Stop` continues the same stop: it does not wait again for a run that is cut off from the
intake (as today's repeated drain), and its report, the first successful one, is what every later `Stop` returns; an
error that arrives later never changes it (2027-01-01, 3). When an outstanding run does return, the release's rule
applies, with `Config.CleanupBudget`. A session is never released while its run, its `Quiesce` or an admitted unit
could still use what it holds.

**`Undeploy`** of an app that was activated has two paths, as today; an app that was only deployed is removed at
once (section 3). Which path it takes depends on whether the app's barrier is through when the removal is tried: the last shard's answer is that point, and it comes before any flusher has taken its marker.

- **The barrier is not through** (the app is live, or a stop of it was cut off before its barrier): `Undeploy` runs
  the stop under its own bound, and waits for the sinks as a stop does. Asking to remove an app never cuts a
  delivery: an `Undeploy` that runs out of time here returns its error and discards nothing.
- **The barrier is through** (for example after a `Stop` that ran out of time at a sink): the removal is queued at
  once, without waiting again for a `Write` or a `Finish` that is under way. **When the router has taken it, the
  removal cannot be undone.** At that point, and before any flusher is waited for, the sinks' contexts end. A `Write`
  that waits only for its context returns; its flusher calls `Finish` once, with `Config.CleanupBudget`, and ends.
  That is a discard, and it is reported as one, apart from a flush that succeeded. Until then another `Stop` still
  waits for the same flush.

`Close` takes every app the same way, and its abort ends the sinks' contexts without waiting for anything.
`Undeploy` does not wait for an outstanding session: that stays the runtime's. A flusher that ended at the stop needs
no last marker from the removal.

### 7. The connector contract

A binding is a **plan**: a concrete value with function fields. The engine calls the functions of the value it was
given and nothing else (I11). A plan's fields are required and checked at `Deploy`; a session's are required and
checked right after its `Prepare`.

```go
// package cepio

// SourcePlan binds a source stream. Prepare is called once per Start attempt.
type SourcePlan struct {
	// Prepare acquires what the source needs to receive: it binds, dials, opens. It emits nothing. ctx ends when the
	// attempt is cancelled.
	Prepare func(ctx context.Context) (SourceSession, error)
	// ReserveBacklog asks for Intake.Backlog. Only a queue that closes its own gate in Quiesce may set it.
	ReserveBacklog bool
	// Unprepared says that Prepare acquires nothing, so the source shows as scheduled, not as ready. Scheduled sets it.
	Unprepared bool
}

// SourceSession is what one attempt owns of a source.
type SourceSession struct {
	// Run hands work to the engine until the source has ended (nil), ctx ends (ctx.Err()) or it fails. It runs on a
	// goroutine the engine owns, after the commit. ctx is the session's own, not Start's. Run returns only when every
	// goroutine it started has ended.
	Run func(ctx context.Context, in Intake) error
	// Quiesce makes the source take no new work and interrupts its wait for some. It returns once that has taken
	// effect and waits for nothing else. It is safe before Run has begun, while it runs, after it has returned, and
	// when Run is never called. It is called for every committed session, and never in a rollback.
	Quiesce func(ctx context.Context) error
	// Release frees what Prepare acquired. It is called once. After a Quiesce it ends the session for good: Run has
	// returned and its units are settled, or Run was never launched. Without a Quiesce before it, it is a rollback:
	// the attempt never went live, and the source may be prepared again.
	Release func(ctx context.Context) error
}

// Intake is a running source's way into its stream. It is the session's own: it fails once the cutoff has come or
// Run has returned, whoever kept a copy.
type Intake struct {
	// Begin admits one finite unit of work: one request body, one batch, one line. It does not wait.
	Begin func() (Work, error)
	// Backlog is the one unit for what a queue had accepted before its gate closed; nil unless the plan reserved it.
	Backlog *Work
}

// Work is one admitted unit. Every copy of it shares one state. Emitter is valid until Complete.
type Work struct {
	Emitter  Emitter
	Complete func() // seals this unit, and only this one, once its calls under way have returned
}

// SinkPlan binds a sink to a derived stream.
type SinkPlan struct {
	Mode    Mode
	Prepare func(ctx context.Context) (SinkSession, error)
}

// SinkSession is what one attempt owns of a sink. Write is called from the binding's flusher only, one call at a
// time. Finish is called once, never while a Write runs: by the flusher after the last Write, or by the rollback.
type SinkSession struct {
	Write  func(ctx context.Context, e OutEvent) error
	Finish func(ctx context.Context) error
}

// Scheduled binds a source that has only Open. Nothing is prepared: Start succeeds once Open is scheduled, and a
// failure inside Open shows in the source's state and at Stop. Its Quiesce cancels Open's context, so it hands
// nothing over.
func Scheduled(s Source) SourcePlan

// Plain binds a sink that has only Accepts and Write: nothing is prepared, nothing is finished, and nothing it
// buffers is flushed.
func Plain(s Sink) SinkPlan
```

The facade (owner, 2027-01-02, 3):

```go
func WithSource(stream string, p cepio.SourcePlan) DeployOption
func WithSink(stream string, p cepio.SinkPlan) DeployOption

type ConnectorFactory interface {
	Source(typ string, keys map[string]string) (cepio.SourcePlan, error)
	Sink(typ string, keys map[string]string) (cepio.SinkPlan, error)
}
```

`io/inmemory`: `(*Source).Plan()` and `(*Sink).Plan()`. `(*Source).Open` and `(*Sink)`'s `Accepts` and `Write` are no
longer exported, so neither can be bound any other way (I11).

No function of a plan or of a session may call the app's lifecycle (`Start`, `Stop`, `Undeploy`, `Close`): it would
wait for a turn that waits for it.

**Two scopes of admission.** The session's gate governs `Begin`: it closes at the cutoff and when `Run` returns. Each
unit has a state of its own: `Complete` seals that unit only, the cutoff leaves admitted units open, and a revoke at
the bound seals them all. `Emit` and `EndBatch` enter the unit, look at its state, queue, and leave; a seal waits for
those inside. The count is the unit's own, so producers do not share it. A call that waits for room in the intake
is woken by a seal of its unit or handle: the send is tried first without waiting, so the extra case is only on the
path that waits.

**Errors.** `Begin` after the cutoff or after `Run` returned: `ErrStopped`. `Emit` or `EndBatch` on a revoked unit:
`ErrStopped`. On a unit after its `Complete`: `ErrWorkComplete`. After the app's removal: `ErrUndeployed`. A second
`Complete` does nothing.

**Who calls what.**

| Operation | Goroutine | Context | Called |
| --- | --- | --- | --- |
| `Prepare` | a worker the runtime tracks | the attempt's: `Start`'s, cancelled by a stop, a removal or a close | once per attempt, one after the other |
| `Run` | one per source, the runtime's | the session's own; cancelled at a bound | once, in the commit |
| `Begin`, `Emit`, `EndBatch`, `Complete` | the connector's | the caller's, for `Emit` and `EndBatch` | `Begin` per unit |
| `Quiesce` | a worker per source | the stop's bound | once per committed session, also one whose run was never launched; never in a rollback |
| `Release` | a worker per source, by the rule of section 6; in a rollback, the rollback's worker | the stop's bound; in a rollback or after a bound, `Config.CleanupBudget` | once per prepared session |
| `Write` | the binding's flusher | the sink's, which ends at the removal and at `Close`, as today | per output |
| `Finish` | the flusher; in a rollback, the rollback's worker | the session's own, as `Write`'s: no waiting `Stop` ends it. After the sink's context has ended, and in a rollback, `Config.CleanupBudget` | once |

**Errors, panics, calls that do not return.**

| Case | What happens |
| --- | --- |
| `Prepare` returns an error, or a session with a missing function | `Start` fails with it; the rollback runs |
| `Run` returns an error while the app is live | the session is `failed`; its state shows it at once; the stop's report has it |
| `Run` returns nil while the app is live | the session is `ended`: the normal end of an input such as stdin. Its `Begin` fails from then on |
| `Write` returns an error | counted, the output dropped, as today |
| `Quiesce`, `Release` or `Finish` returns an error | kept with its stream and step; the other cleanups go on |
| a source's function panics | the process ends, as `Open`'s panic does today |
| a sink's `Prepare` panics | recovered; the start fails with it |
| a sink's `Write` or `Finish` panics | recovered and counted, with its step |
| a call ignores its context | the caller is answered at its bound; the worker stays tracked and `outstanding`; its resource is not reported as released |

### 8. What a receipt means

A transport must say which of these its answer to its own client certifies:

1. **Ready:** the binding can receive, locally. (`Prepare` returned.)
2. **Admitted:** a unit of work was begun before the cutoff. (`Begin` returned.)
3. **Handed over:** a row is in the engine's intake. (`Emit` returned nil.)
4. **Accepted:** the engine's own checks took the row. Not known at `Emit`: a row can still be rejected (M4) or late.
5. **Written:** an output's `Write` returned, with its result. An error there is a dropped output.
6. **Delivered:** the destination acknowledged it, as the connector documents. A `Write` that buffers can still
   fail in `Finish`.

`Emit` returning nil certifies 3 and nothing more. This ADR adds no receipt per row.

### 9. The in-memory source under this contract

- The source has four states: idle, reserved (its `Prepare` returned), running (its `Run` has entered), ended.
  `Prepare` reserves it; a second reservation while one holds is refused. A rollback's `Release` makes it idle again,
  and the rows pushed before stay in the buffer for the next attempt. One source feeds one committed attempt.
- The plan sets `ReserveBacklog`. The pump emits every accepted entry through `Intake.Backlog`, also when `Run`
  enters after the cutoff, then completes the unit and returns nil.
- `Push` and `EndBatch` are accepted until the source's gate closes: at its `Quiesce`, at the program's `Close`, or
  when the pump ends. Closing the gate first wakes a push that waits, then waits for the pushes under way, as
  `refusePushes` does today; both send paths of `push` are inside it. `Push` itself does not change.
- `Close` on an idle source closes the gate and returns. On a reserved or running one it returns only when the
  pump has ended, with every accepted entry handed over or counted in `Dropped`, or when a rollback has released the
  source, with its entries kept in the buffer for the next attempt.
- At a bound the backlog unit is revoked. An entry accepted after that cannot be handed over: the pump counts it in
  `Dropped` when it runs, and the session's `Release` after a stop closes the gate for good and counts what is
  left. So every accepted entry ends in one of three ways: handed over, counted in `Dropped`, or, after a rollback,
  kept for the next attempt. No push succeeds once a session is released after a stop.
- The source tells the two ends of a reserved session apart by `Quiesce`. A `Release` without one is a rollback: the
  source is idle again and keeps its buffer. A `Release` after one ends the source, also when no pump ever ran (an
  abort between a commit and its launch): what it holds is counted in `Dropped`, and a `Close` that waits returns.
- So `Start, Push, Close, Stop` and `Start, Push, Stop` deliver each row once, and so does `Push, Close, Start, Stop`
  on a buffered source. (An unbuffered `Push` before the start waits for a pump, so that order needs a buffer.)
  `Dropped` counts only what a bound or a failure of the pump cut off. A row that is handed over can still be
  rejected by the engine (M4).
- A fill, or a session's own code, must not call `Close` on the goroutine of the pump: it would wait for itself.
  This is today's rule for a fill.

### 10. Reports and counters

```go
// StartError is Start's failure before the app was live.
type StartError struct {
	Stream  string  // the binding's stream; "" when no single binding failed
	Step    string  // "prepare", "commit" or "cancelled"
	Err     error   // the cause; Unwrap returns it
	Cleanup []error // what the rollback could not release, each naming its stream and step
}

// ConnectorStatus is one binding's state. It is read without the router, so it answers while the router is held up.
type ConnectorStatus struct {
	Stream string
	Sink   bool           // false: the stream's source
	Index  int            // a sink's place among the stream's bindings
	State  ConnectorState // Scheduled, Prepared, Running, Ended, Failed, Outstanding, Released; Writing, Finished
	Errs   []StepError    // the failures of the steps that run once, in the order they arose
	// A sink's Write can fail at every output for as long as the app lives, so its failures are counted, and only the
	// last error is kept. Nothing of an output is kept with it.
	WriteErrors  int64
	LastWriteErr error
}

// StepError is the failure of a step that runs once for a session.
type StepError struct {
	Step string // "prepare", "run", "quiesce", "release", "finish"
	Err  error
}

func (a *AppHandle) Connectors() []ConnectorStatus
```

- `StopReport` is what is decided: `UnfiredTimers`, `SourceErrors`, `SourcesRunning`, frozen at the first successful
  `Stop` (2027-01-01, 3 and 6). It is the drain's result. Whether a worker has really ended, and every cleanup's
  error, is in `Connectors()`.
- **Counters.** A call refused at the gate (an event, a payload, a batch end) is counted per stream in `AfterDrain`,
  on the caller's side, and is never queued. With I7 nothing reaches the router behind the barrier, so `AfterDrain`
  means: inputs refused because the app was stopping or stopped. It is not in a recording, and a replay shows 0
  there (I12). `Batches` counts only batch ends that were accepted (owner, 2027-01-02, 4).

### 11. Not in this design

A generic `Init`; notifications without an obligation; pause and resume; a restart of a stopped app; a reconnect
loop run by the engine; a readiness probe of a sink's remote receiver; a receipt per row; an order among the router
and the shards at their end.

## Alternatives considered

- **A notice before `Open`** (`OpeningSource` with `Opening(OpeningNotice)`, found by an assertion, with a check by
  reflection that no embedded field has the method). It fixes M1 for a source bound directly, passed every trial
  (96 buffered runs), and leaves M2, M3, M6 and a graceful stop as they are. Not built: the owner
  chose a plan for every binding and a fix at the root (2027-01-02, 3 and 6).
- **Required methods on `Source`.** Rejected: M5. The compiler accepts a type that embeds a built-in, and the type's
  own `Open` is then bypassed unseen.
- **Signals on the handle given to `Open`** (`Ready()`, `Stopping()`). Rejected: a sink has no handle; a source that
  never says `Ready` holds `Start` to its deadline; and the handover depends on the intake's order (M3, M6).
- **One emitter for a whole session.** Rejected: a long-lived HTTP or WebSocket source would keep admitting new
  requests during a stop. The cutoff is per unit of work.
- **A view of the attempt's phase given to `Prepare`** (`Attempt`, in an earlier draft). Dropped: only a queue needed it, it put
  a call on every `Push`, and a queue that closes its gate in `Quiesce` and waits in `Close` for "ended or released"
  needs neither flag.
- **The additive binding** (`WithSource` and `WithSink` as today, plus managed options beside them). Nothing existing
  breaks. The common call `WithSource("S", src)` then keeps M1 until its caller changes it, or needs the notice. Not chosen (owner, 2027-01-02, 3).
- **The program's racing `Send` decided by intake order and only counted** (today, M6). Rejected: the count costs
  nothing that can be measured (below).

### What the count on `Send` costs

A spike on `d3692cb92`, nine alternating rounds, an identical binary as control, medians against the unchanged code:

| Senders | Control | A count on the caller's own handle | One count shared by the app | A read lock per app |
| --- | --- | --- | --- | --- |
| 1 CPU | +0.3 % | +0.1 % | −0.1 % | −0.3 % |
| 4 CPUs | −0.5 % | −0.5 % | −0.3 % | −0.2 % |
| 14 CPUs | −0.7 % | +0.4 % | +2.7 % | +1.2 % |

The run at 14 CPUs spread by 44 % from round to round, so its figures say little. A unit counts on itself: nothing
is shared between producers. For the program's input the place of the count is chosen by measurement in S4.1b-3's
design note: a `StreamInput` is safe for many goroutines, can be copied, and `AppHandle.Input` makes a new one at
each call, so a count on the handle must register with the cutoff and keep bounded memory; a count on the app, or on
a few shared slots, needs neither. The build measures again.

## Consequences

- Positive: a start that reports success has inputs that can receive, unless a binding says it is only scheduled; a
  stop hands over what was admitted, until its bound; every acquired resource has an owner; a wrapper's author
  chooses at the call site; known issue S3.3-1-3 and M6 are closed; the first transports are built on a lifecycle.
- Negative: every binding call site changes once (48 calls in 16 Go files of this repository); six new public types,
  two adapters and one method; `AfterDrain` changes its meaning; about 30 planted defects of the gate lose their
  anchors and are re-anchored or retired with a named successor in the same pull request; the flushers and the
  recorder end at the stop, which changes `Remove`; the wait for room in the intake gets one more case, measured
  like the count; a `Start` behind a held-up router returns at its bound, where today it waits.
- The contract stays experimental until Phase 5 (ADR-0008). Its signatures are settled by S4.1b-4's design note,
  after the fixtures below and a skeleton of S5.1's HTTP source have been written against them. The invariants are
  not experimental.

## Slices

Each is a sprint with its own plan check, where it is sized (ground rule 6).

1. **S4.1b-3, the engine's order, behind today's API:** the lifecycle turn and the state table; the activation that can
   be withdrawn, and the commit with its launch (I4, I13); the cutoff's order; the count on the handles, the wake of
   a waiting sender and the settle step (M6); refused inputs counted and
   not queued (M3); `New`'s acknowledgements and `Close`'s order; the stop report of job P6c (findings F19, F20, F39).
2. **S4.1b-4, the contract:** the plans, sessions and units in `cepio`; the facade's bindings and every call site;
   `inmemory` as the first planned source and sink; `Connectors()`; findings F36 (M1) and M2.
3. **S5.1:** the HTTP source and the webhook sink on it. **S5.2:** stdin, SMTP, log, health.

## Tests

No sleeps: every interleaving is forced by a latch. A plan is a value, so a test wraps any of its functions with a
latch and needs no hook in production code for a connector's call. The `Send` path gets no hook: a context whose
`Err` waits reaches between the gate and the intake.

**Red first, in two groups.** (a) Tests on today's API that are red now, committed before the change of their sprint:
M1 (forced by a source whose `Open` enters after the stop), M2, M3, M6. (b) Tests of the new API, which cannot be red
on code that does not compile: each has a planted defect in `gate/nets.json` that it catches.

**Fixtures,** all test code, each with a ledger that fails the test when a session was prepared and not released
exactly once: a source that binds a real loopback port; a source that holds a request open; a source with many
producers, each with its own units; a sink that dials a loopback listener in `Prepare` and must flush in `Finish`.

| Test | Sprint | It must show |
| --- | --- | --- |
| `TestASendPastTheGateIsDecidedBeforeTheBarrier` (and for `SendPayload`, `BatchEnd`, a table write; a shared, a copied and a newly made handle) | S4.1b-3 | M6's sequence with the `Stop` running beside the sender: the seal is seen, then the sender is let go. Nil and the row before the stop record with its output, or an error and a count |
| `TestTheCutoffNeedsNoRoomInTheIntake` | S4.1b-3 | two fixtures. (1) App A is stopped and app B stays live: a tick queued before A's cutoff counts for A and a later one does not, also when both carry the cutoff's own time, and for a tick held between the reading of its clock and its queuing; B's recording has every tick. (2) The runtime is closed with the router held and the intake full through the cutoff, more apps than free slots, a producer parked and one app's turn held by an earlier `Stop`: every app gets its cutoff before `Close`'s bound, the parked producer is refused, and no app takes a tick after its cutoff |
| `TestAStartsBoundAfterTheCommitStillGoesLive` | S4.1b-3 | held right after the router's commit and before its answer, the start's context ends: `Start` returns nil, and the app is live with its runs |
| `TestARefusedInputIsNotRecorded` | S4.1b-3 | M3's sequence for rows, payloads and batch ends: nothing refused is in the recording; `AfterDrain` counts each |
| `TestAStopAndAStartMeetAtTheCommit` (also `Undeploy`, `Close`; before and after the router's answer) | S4.1b-3 | each row of the state table: one winner, the loser's exact error, the app's state, no session without an owner, no run after a rollback was reported |
| `TestAStopBeatsAnActivationThatIsQueued` | S4.1b-3 | the router is held; a `Stop` cancels; the withdrawn item writes no starting row and records nothing; the app is `stopped`; the start returns its `*StartError` |
| `TestAStartsBoundWithdrawsItsActivation` | S4.1b-3 | the router is held; the start's context ends: it returns at its bound, and the app can be started again |
| `TestAStopThatQueuedNothingLeavesTheAppAsItWas` | S4.1b-3 | today's two tests of that meaning still pass; a call whose context has ended cancels no attempt |
| `TestASenderWaitingForRoomIsWokenByTheSeal` | S4.1b-3 | a full intake, a `SendRow` with a context that does not end, a `Stop`: the call returns `ErrStopped` before the barrier, and the stop does not wait for its context |
| `TestAStopsBoundDropsNoOutput` | S4.1b-3 | today's `TestUndeployAfterACancelledStopWaitsForTheHeldOutput` and `TestRetriedDrainWaitsForTheSameFlush` still pass |
| `TestTheAbortEndsALeadingStop` | S4.1b-3 | a source that does not return, a `Stop` with no deadline, then a `Close` that reaches its deadline: the `Stop` returns `ErrClosed` while the source is still held, with `Config.Grace` set to none and with a long one; the source stays tracked |
| `TestCloseCutsOffEveryAppBeforeItWaitsForAny` | S4.1b-3 | two apps, one with a source that hangs: the other's admitted work is handed over. It replaces `TestCloseStopsAppsInReverseDeployOrder`, which asserts that one app's source has returned before the other's is told |
| `TestCloseStopsTheTickerBeforeTheCore` | S4.1b-3 | a tick under way when `Close` begins is answered; when the core is told, no tick is in flight |
| `TestNewReturnsWithEveryLoopRunning` | S4.1b-3 | with the last shard and the ticker held, `New` has not returned |
| `TestTheStartAndStopCallsComeInTheFixedOrder` | S4.1b-4 | one journal over wrapped plans: sink `Prepare`, each source's `Prepare`; at the stop the gate closed inside every `Quiesce`, the last `Write` before `Finish`, each session released once |
| `TestStartFailsWhenASecondListenerIsTaken` (and each other step failing) | S4.1b-4 | no starting row, no output, nothing recorded, and a second live app did get its tick; the rollback's calls in reverse order; the first listener's accept loop ended; a second `Start` delivers the rows pushed before, once |
| `TestEverySessionIsReleasedOnce` | S4.1b-4 | a table over the endings: rollback at each step, a rollback whose first cleanup hangs, stop, stop at its bound then a late return, `Undeploy` without `Stop`, `Close`, `Close` at its deadline, `Close`'s deadline between a commit and its launch, a `Prepare` that succeeds late |
| `TestEveryUnitIsAdmittedOrRefusedAcrossTheCutoff` | S4.1b-4 | many producers against one `Stop`: every `Emit` that returned nil is before the stop record; every refused `Begin` failed with `ErrStopped`; nobody is left waiting |
| `TestAnAdmittedBodyFinishesAfterTheCutoff` | S4.1b-4 | two sources, one held in `Quiesce`, one with a held request: new requests fail after the cutoff; the held body's rows, emitted after it, and one batch end are recorded |
| `TestTwoRequestsOfOneSessionDoNotShareTheirEnd` | S4.1b-4 | requests A and B overlap; A completes; C is admitted; the cutoff: B and C finish, a copy of A cannot emit, D cannot begin |
| `TestASavedIntakeFailsOnceItsRunHasEnded` | S4.1b-4 | a source ends or fails while its sibling is live: its saved `Begin` fails, its earlier unit is accounted for once, the sibling still admits |
| `TestAnAdmittedBodyIsRevokedAtTheDeadline` | S4.1b-4 | the stop returns at its bound; the next `Emit` fails with `ErrStopped`; nothing is recorded after the stop record |
| `TestTheLastWriteComesBeforeFinish` | S4.1b-4 | an output still queued at the barrier, a slow sink: the count of `Write`s equals the outputs; `Finish` once, after the last |
| `TestFinishFollowsAWriteThatTheRemovalEnded` | S4.1b-4 | a `Write` that waits for its context: the stop returns its error at its bound and drops nothing; an `Undeploy` queues the removal, the router takes it, the `Write` sees its context end, `Finish` follows once, and the app is removed. An `Undeploy` of an app whose stop was cut off before its barrier waits for the held output and cuts nothing. A `Write` that ignores its context is `Outstanding`, and `Finish` is not called |
| `TestAFlushHeldAcrossAStopsBoundDeliversOnce` | S4.1b-4 | a sink that buffers: `Finish` is held across the first `Stop`'s bound, goes on at a second `Stop`, and the output is acknowledged once; a flush that fails for good shows in every later call |
| `TestManyFailedWritesKeepBoundedState` | S4.1b-4 | ten thousand failing `Write`s and then a `Finish` that fails: the count is exact, one last error is kept, the cause of `Finish` is kept with its step, and a status read earlier does not change |
| `TestAPushAfterARevokedBacklogIsCounted` | S4.1b-4 | the queue's `Quiesce` held, the bound revokes the backlog, the pump held before it enters, then a `Push` into the empty buffer: the entry is in `Dropped`, and no push succeeds after the release |
| `TestAHealthySessionIsReleasedBesideAHungOne` | S4.1b-4 | two sources, one whose run never returns: after the first `Stop`'s bound the other's listener is released; and the same for a healthy app beside a hung one at `Close`'s deadline |
| `TestAHungRunIsNamedAndStaysTracked` | S4.1b-4 | three stops: one that fails at its bound, one that succeeds with `SourcesRunning`, one that gets the same report; `Connectors()` shows `Outstanding`, then `Released` after the late return |
| `TestASourceThatFailsWhileLiveShowsInItsState` | S4.1b-4 | a listener that fails and one that ends: `Failed` with its cause and `Ended`, before any `Stop`, also while the router is held up |
| `TestCloseAfterStartDeliversEveryRow` | S4.1b-4 | M1's sequence with the pump forced to enter after the cutoff, and `Push, Close, Start, Stop` buffered: each row at the sink once; no waiter left |
| `TestACommittedSourceThatNeverRanIsEnded` | S4.1b-4 | one row buffered, the source reserved, the router commits, the launch is held, the program calls `Close` on the source, and the runtime's abort comes: the `Close` returns, `Dropped` is 1, nothing is delivered twice, and the source cannot be prepared again. Paired with the rollback below, after which it can |
| `TestAFailedStartKeepsTheBuffer` | S4.1b-4 | a `Close` held inside the rollback's `Release`, then a retry with one row: it arrives once |
| `TestEveryConnectorCallThatIgnoresItsContextIsAnsweredAtTheDeadline` | S4.1b-4 | a table over `Prepare`, `Quiesce`, `Release`, `Finish`, a unit never completed, and `Close` |
| `TestNoConnectorFunctionRunsUnderALifecycleLock` | S4.1b-4 | each connector function tries the runtime's locks and checks its goroutine |
| `TestAScheduledSourceIsCalledOnlyThroughOpen` | S4.1b-4 | a source that also has `Prepare`, `Quiesce`, `Release` and `Close` methods, bound by `cepio.Scheduled`: none of them is called |
| `TestARecordingAcrossAStopWithAdmittedWorkReplaysTheSame` | S4.1b-4 | a stop with a body that finishes after the cutoff, refused inputs and a `MaxAhead` reject: the replay's outputs are byte-equal, the stop record last |
| a panic in each new function | S4.1b-4 | a source's in a child process (the process ends); a sink's `Prepare` fails the start; a sink's `Finish` is counted |

Existing tests that this design turns red on purpose, and that change with their successors: `batch_test.go` (the
refused end recorded), `lifecycle_test.go` (`AfterDrain` 0 for a refused send), `TestASecondOpenReturnsErrReopened`,
`TestCloseStopsAppsInReverseDeployOrder`.

**Speed** (ground rule 13a). Added on `main` before S4.1b-3, since the comparison matches benchmarks by name: senders
side by side on `Send` and `SendPayload`; `BatchEnd`; `inmemory`'s `Push`, buffered and not, one and several pushers;
a unit of 1 row and of 100 through `Begin`, `Emit`, `Complete`; `TableWrite`; a sender that waits for room. `gate/bench/compare.py` learns to run
the side-by-side ones at 4 CPUs. The allocation pins stay for `Send` and are added for `Begin` and `Complete`.

## Owner decisions

All of 2027-01-02, in [the decisions record](../../sprints/decisions.md#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors):

- 3: every source and sink is bound by a plan, `WithSource("S", src.Plan())`.
- 4: an input refused at the gate is counted in `AfterDrain` and never queued or recorded. Known issue S3.3-1-3 comes
  forward from S8.
- 5: a `Stop` that runs out of time drops no output; a sink's context ends only at `Undeploy` and `Close`.
- 6: two sprints right after S4.1b-2 and before S4.1c, S4.1b-3 and S4.1b-4. Findings F36, F19, F20 and F39 move
  into them, and F36 may be fixed a few days after 2027-01-30.
- 7: `Config.Grace`, 30 s, and `Config.CleanupBudget`, 10 s. How a configuration says "no limit" apart from "not
  set" is settled in S4.1b-3's design note.
- 8: a source's panic in a new function ends the process; a sink's in `Prepare` fails the start; a sink's in
  `Finish` is counted.
- 9: this ADR; its public names are settled with S4.1b-4's design.

## Implementation notes for coding agents

- S4.1b-3, in this order: the benchmarks on `main`; the four red tests of group (a); refused inputs counted and not
  queued; the count on the handles, the wake and the settle step; the lifecycle turn with the state table; the
  activation that can be withdrawn and the commit with its launch; `Close`'s order and `New`'s acknowledgements; the
  stop report.
- S4.1b-4, in this order: the fixtures with their ledger; a skeleton of the HTTP source against the contract, as a
  test of the signatures and not as a connector; the plans, sessions and units; `inmemory`; the facade and the call
  sites; `Connectors()`.
- Never find a lifecycle function by a type assertion or by reflection. Never call a connector's function while
  holding a lock of the runtime. Never run one on the router or a shard.
- The facade stays free of goroutines, channels and `sync` (ADR-0015 §2.2): workers, gates and waits are the
  runtime's, and `cepio` may use `sync` and no goroutine.
- Every planted defect whose anchor a change removes is re-anchored, or retired with its successor named, in the
  same pull request: among them `drain-p1` to `p7`, `recheck-P1` to `P5`, `g10-21-revert`, `G2-141`, `PR3Q-5`.
