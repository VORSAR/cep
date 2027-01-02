# S4.1b-3-2 — plan check (draft 1, 2027-01-03; for two reviews, then for the owner)

*The second part of the engine's own start and stop order ([ADR-0016](../architecture/adr/ADR-0016-lifecycle.md)).
Nothing of it is built before [part 1](s4-1b-3-1-plan-check.md) is closed. Sections 1 to 3 are for the owner, the rest
is for the reviewers and the builders. Line numbers are of `main` at `1220fc764`. "Plan 1 §" is a section of part 1's
plan; "the note" is part 1's design note, `s4-1b-3-1-design.md`, which is in review. **[note]** marks each place that
changes if the note's mechanism does. "The trial" is the throw-away branch `s4-1b-3/prep-part2` (last commit
`7ff644422`, never merged). "Run" says that something was seen in a run, "read" that it was not. Nothing here is a
decision of the owner unless it links to [the decisions](decisions.md).*

```
Sprint S4.1b-3-2 — The lifecycle, part 2: the launch, the engine's own time limit, the cutoff, one stop report,
                   Close's order, the recorder's end · routine: full · SP 12.5 as the ADR has it, 11 as
                   recommended in Q1 · cap 13 points and 2 weeks
Before the entry (1.5 points, shown apart) ☐ the red tests of §9 ☐ the short design note of §9 approved (G1)
Entry (G0)   ☐ this plan approved by the owner, §2's questions answered and recorded in decisions.md
             ☐ S4.1b-3-1 closed, its sprint-plan row still open (§10) ☐ main green ☐ fits the cap
             ☐ reviewed by the architect and by QA (§12) ☐ the record opened (`s4-1b-3-2-record.md`)
             ☐ `gate/current-sprint` stays `S4.1b-3`: the gate knows no id with a second number (§10)
```

## 1. For the owner: what this part gives you

**Goal.** After it the engine comes up and goes down in one fixed order, and every call that starts or stops something
comes back.

| What goes wrong today | After this part |
|---|---|
| You call `Stop` and set no time limit. A source hangs. `Stop` never comes back. | It comes back after 30 seconds and says why. You can set another limit, or none. |
| You call `Stop` while the engine is stuck behind a slow receiver. The app cannot even begin to stop. | The app stops taking events at once, and its clock stops in the same moment. |
| You call `Stop` twice. The first says "no errors", the second names one. | Every `Stop` that succeeds gives the same report. |
| You stop an app whose source is still sending. The report shows an error, though nothing is wrong. | The report shows only real errors, and it names the sources that have not come back. |
| The program you record into ends its own goroutine. `Stop` and `Close` wait for ever. | They come back, and the recording says that it failed. |
| `Start` is two steps inside the engine, and a `Stop` can come between them. | `Start` is one step: a source runs, or it was never started. |

**Not in it:** new connector interfaces, and the lost row of the in-memory source (both S4.1b-4); missing events
(S4.1c). No rule matches anything else than before.

**Size.** 12.5 points if everything is built as the accepted design says, 11 with the recommended answer to Q1. The cap
is 13. Before the entry come 1.5 points of preparation, shown apart as in part 1.

**Small things that you would notice and that are not asked.** Say so if you disagree.

- A `Stop` that runs out of time behind a busy engine leaves the app stopping. Today the app goes on as if nothing had
  happened. A second `Stop` finishes the work. (ADR-0016, invariant I14.)
- `New` refuses a negative time limit other than `cep.NoLimit`, so a typing mistake is not read as "no limit".
- A recording's file is flushed once at the end, in `Stop`. Today it is flushed twice, in `Stop` and in `Undeploy`.

## 2. Questions for the owner

**Q1. When the whole engine closes: do all apps stop at the same moment, or one after the other?**

*Example.* App "detect" finds bad logins. Each alert that it writes goes as an event into app "escalate", which you
deployed first. Your program calls `Close` while one alert is still on its way.

- **One after the other, the last deployed first, as today (recommended).** "detect" is emptied first. Its last alert
  reaches "escalate", which still listens, and is handled. Then "escalate" stops. *For:* no alert is lost in a normal
  close. In this version a rule cannot read another rule's output, so this is the only way to chain two rules. The order
  is simple: one app is completely down before the next begins. It is also 1.5 points less work. *Against:* if "detect"
  hangs, it uses up the time of `Close`, and "escalate" is cut off with what it still holds. A program that fears this
  calls `Stop` on its apps side by side before `Close`.
- **All at the same moment.** This is what the accepted design says (ADR-0016 §4, `Close`, step 2). *For:* every app's
  sources are told at once, so a slow app does not delay the others' sources. *Against:* "escalate" refuses the last
  alert in every normal close. The engine counts it, and nobody else is told. In this part the gain is small too: a hung
  app still holds up the emptying of the next one.

The design was accepted without this example in it. The recommended answer changes it (§4, step 2, and "for no turn" in
invariant I14), so the ADR gets a note. S4.1b-4 looks at it again once its sources need time to hand over what they have
begun. *(Run on `main`, 3 of 3: the last alert arrives.)*

**Q2. The engine's 30 seconds run out. Is a clear message enough, or does your program need a name for it?**

*Example.* You call `Stop` and set no limit. After 30 seconds you get an error: "the engine's own limit of 30s
(Config.Grace) ended the call, source S has not returned".

- **The message is enough (recommended).** The program can already ask "was it a time limit?", as for its own limits
  (`errors.Is` with `context.DeadlineExceeded`). If its own context has not ended, it was the engine's. *For:* one
  public name less to keep for ever, and a name can still be added later without breaking anybody.
- **A public name, `cep.ErrGrace`.** *For:* one short question instead of two. *Against:* it stays in the API for good.

**Q3. On 2 February the gate turns red because of the lost row. What may it do instead?**

*Example.* You agreed that the lost row (known issue S4.1b-2-1) is fixed in S4.1b-4, also if that is weeks after 30
January. The gate does not know this. It counts 30 days, as ground rule 10 says. From 2 February on every run fails, and
ground rule 11 then stops all work.

- **The gate learns a last day that you set (recommended).** The issue gets a field with a date, and the gate takes it
  only if your recorded decision names the issue. After that day it is red again. *For:* your word counts, and it is not
  open-ended. *Against:* an exception to ground rule 10, which only you can make, and half a point of work.
- **Leave the rule, and have S4.1b-4 merged by 1 February.** *Against:* it comes after this part; that is not realistic.
- **Call it "not a correctness bug".** *Against:* it is one.

It has to be on `main` by 1 February, whichever sprint runs then.

## 3. For the owner: the check at the end

*By running:* `go test -v -run 'WithoutADeadlineEndsAtTheEnginesLimit|StopGivesTheSameReport' .`, which must name two
tests. *By reading:* the additions to `api/exports.golden` (`Config.Grace`, `NoLimit`, `StopReport.SourcesRunning`, and
`ErrGrace` if Q2 says so) and the comments of `Start`, `Stop`, `Undeploy` and `Close`.

## 4. The pull requests

Each is small and on `main` by itself, and `main` is right after each one.

| # | Job | What | Ends | Files (Go; tests beside them) | Waits for | Points |
|---|---|---|---|---|---|---|
| 1 | **L9** | the recorder ends with its recording | BR-1, known issue S4.1b-2-5 | `internal/runtime/recorder.go`, `router_lifecycle.go` (`completeRemove`), `runtime.go` (comments); `internal/playback/recorder.go` | part 1 | 2 |
| 2 | **L4b** | the launch: a start is one call | the gap between `Activate` and `Run` | new `internal/runtime/launch.go`; `lifecycle.go`, `drain.go`, `app.go`, `runtime.go`; `apphandle.go` | part 1 | 1.5 |
| 3 | **L7** | the engine's own limit | the owner's 7 | `internal/runtime/bound.go`, `drain.go`, `lifecycle.go`, `shutdown.go`, `runtime.go`; `config.go`, `cep.go`, `runtime.go` (root), `api/exports.golden` | 1, 2 | 2 |
| 4 | **L5** | the cutoff that needs no room | I14, the note's F4 | new `internal/runtime/cutoff.go`; `messages.go`, `requests.go`, `router_intake.go`, `router_lifecycle.go`, `drain.go`, `app.go`, `runtime.go` | 1, 3 | 2.5 |
| 5 | **L8a** | what counts as a source's error | F20, F39 | new `internal/runtime/says.go`; `launch.go`; `apphandle.go` | 2 | 0.5 |
| 6 | **L8b** | one report for every `Stop` | F19; with L8a known issue S4.1b-2-3 | `internal/runtime/drain.go`, `app.go`, `runtime.go`; `apphandle.go`, `api/exports.golden`, ADR-0012 | 4, 5 | 1 |
| 7 | **L6a** | `New` returns once every loop runs | ADR §4, `New` | `internal/runtime/lifecycle.go`, `shard.go`, `router.go`, `requests.go`, `build.go`, `runtime.go` | 6 | 0.5 |
| 8 | **L6b** | the ticker ends before the core | ADR §4, `Close`, step 4 | `internal/runtime/shutdown.go`, `requests.go`, `runtime.go`; root `runtime.go` (a comment) | 7 | 0.5 |
| 9 | **L6c** | every app cut off before `Close` waits for any; **only if Q1 says "at the same moment"** | ADR §4, `Close`, step 2 | `internal/runtime/shutdown.go`, `cutoff.go`, `drain.go`, `app.go` | 8 | 1.5 |
| — | **K** | the gate's last day (Q3) | — | `gate/runner/aging.py`, `knownissues.py`, `law.py`, their tests, `gate/known-issues.json` | Q3 | 0.5 |
| | | | | | **Sum** | **12.5; 11 without L6c** |

**The order, and why.** L4b is the first job of the chain ([the owner,
2027-01-02](decisions.md#owner-decisions-2027-01-02--s41b-3s-plan), 5). L7 comes before L5: it changes the wrappers that
every later job writes in, and from then on no job can add a wait without an end. L8b comes before L6, because a known
issue hangs on it and none on L6. L6 comes last, because it is what is cut first (§8).

**L9 before L7 leaves no gap.** The trial warned of one: a writer that hangs in its last flush would hold a `Stop` that
returns today. Through the public API it holds it already. The recording's `Stop` record flushes the writer itself
(`internal/playback/recorder.go:218-223`), and the drain waits for that record. *Run on `main`:* with the first flush
held, a `Stop` without a deadline does not return, and a deadline that passes in it marks the recording incomplete. Only
the second flush, which the removal makes, moves into the stop. L9 takes one of the two away (§5), so nothing is left.

**What runs side by side.** One builder on the chain 2, 3, 4, 6, 7, 8 (9). Beside it, one agent: L9 while L4b is built,
then K, then L8a while L5 is built. They share two files with the chain: `runtime.go`, where L9 changes comments only
and rebases on L4b, and `router_lifecycle.go`, which is why L9 is merged before L5 begins. L8a shares none, because L4b
has moved `runReturn` into `launch.go`. A third agent writes the next job's tests, red first; a fourth reviews blind.
The one for the survey findings stays out of `internal/runtime` and the root package's lifecycle files. That is the five
at once that part 1 has (the owner's answer 18 on S4.1b-3's plan, which the note's pull request brings to
`decisions.md`).

## 5. The jobs

**Rules for all,** from plan 1 §3 (D7) and §4, unchanged: every test is seen red first at the assertion that the job
names; every new test has a planted defect in `gate/nets.json`, in the same pull request; no test sleeps; the pull
request lists each test that it changed, from the diff; a test file is named for its production file
([naming](../development/naming.md), rules 11 and 12). Impact is asked of a fresh index before an edit; the one read
here is older than `main` and gives `tickApps`, `startAppGoroutines`, `closeApps`, `completeRemove` and `Config.engine`
LOW, with one direct caller each, as the text search does. Tests of a wait use `testing/synctest`: a call that has not
returned once every goroutine waits never will, so a hang is an assertion.

### L9. The recorder ends with its recording — 2 points

**What is wrong.** A writer that ends the recorder's goroutine (a `t.Fatal` inside `Write` does) leaves a marker that
nobody closes (`recorder.go:207-234`, `drain.go:120-136`). The trial settled the cure by running it.

**The rule.** The goroutine ends when the recording is over, for whatever reason, after its output is final or its
failure is published. Its return, `returned`, is what every drain and every removal waits for.

- **Goes:** `rMarker`, `recItem.marker`, `recQ.stop`, `settled`, `isSettled`, `settle`, and `completeRemove`'s
  `close(a.rec.stop)`. There is no marker any more, so the three cases "held, queued, late" are gone.
- **Comes:** the queue has two ends, the router and the goroutine. The second of them to leave releases it. One end
  alone is a data race (the trial planted it, the race detector caught it) or keeps the queue for good.

```go
func (q *recQ) drainStop() chan struct{}       // puts the stop record, over(), returns q.returned; nil: no recording
func (q *recQ) over()                          // the router's last word, once: ended, then leave
func (q *recQ) leave()                         // under mu; at the second call q.q = nil
func (q *recQ) handle(it recItem) (over bool)  // true at the failure, and at the stop record once it is flushed
```

- `run`'s deferred steps, in the order they run: if `run` did not come to its own end, `end(errGoexit)`; `leave`;
  `close(returned)`; `wg.Done`. The test is "did not return" and not "is not broken": an error's own text can end the
  goroutine too.
- `wait` gets a case for `q.returned`: false. Otherwise the router waits out `recWait` for a goroutine that is gone.
- **One flush at a stop.** `(*playback.Recorder).Stop` writes its line and no longer flushes; the runtime flushes after
  it, as at every other end. So a user waits for the same thing as today. `Records` counts the stop line also when the
  flush after it fails (today it does not).
- `cut`'s text says "was not written and flushed". The comments of `Config.RecordQueue` (the queue goes at the stop) and
  of `Recorder.Stop`, and the ADR's §6, step 6 ("written **and flushed**"), change with it.
- A recording that ended early no longer keeps its goroutine until the removal, as plan 1 §10 has it; nothing needs it.

**Tests** (`recorder_end_internal_test.go`; the trial has them, red on `main` where it says so).

| Test | It forces | It asserts | On `main` |
|---|---|---|---|
| `TestAWriterThatEndsItsGoroutineHoldsNoStop` | the goroutine ends in the header, in an event, in the stop record, in the flush | `Stop` returns; the recording is failed | red: hangs, or the loss is never reported |
| `TestAStopRecordQueuedAfterTheWriterEndedHoldsNoStop` | the router is past the failure check when the goroutine ends | the same | red |
| `TestEveryCallBesideTheFirstStopReturnsWhenTheWriterFails` | 4 places × 5 kinds of fault, beside stops, removals and a `Close` | all return, the failure is readable, the queue is released | red |
| `TestAWriterThatHangsHoldsAStopUntilItsDeadline` | the writer hangs at each place | the deadline cuts the recording, later calls wait, the abort ends them, one flush | red in the flush row |
| `TestARemovalBeforeTheRecorderRunsWritesTheWholeRecording`, `TestARouterWaitingForRoomGoesOnOnceTheWriterFails`, `TestAWriterThatEndsItsGoroutineFailsItsRecordingFirst` | the edges of the new end | a whole recording; the router goes on; failure before return | planted |
| `TestAWriterThatEndsItsGoroutineHoldsNeitherStopNorClose` (root, new) | `WithRecording` with such a writer | both return without a deadline, `Recording.Failed` | red |
| `TestAStopFlushesItsRecordingOnce` (root, new) | `Stop`, then `Undeploy` | one flush after each | red: 2 after the `Undeploy` (run) |

**Planted:** no failure at the goroutine's end; `returned` closed before the failure; the router never leaves; the
goroutine alone releases (with the race detector); `wait` without `returned`; no flush at the stop record; the goroutine
goes on after it; `Recorder.Stop` flushes too.

**Existing tests.** Changed: `TestAnOverflowedRecordingWritesItsQueuedRecordsThenSettles` (it wants the goroutine to
live on), `TestDrainAtItsDeadlineKeepsARecordingWrittenAsItPassed` and
`TestCloseRemovesAnAppWhoseDeadlinePassedAsItsDrainEnded` (they wait for an idle recorder). **Green for the wrong
reason** unless their fixture changes: `TestRemoveGivesUpAtItsDeadlineWhileTheRecordingFlushes`,
`TestRemoveWaitingOnTheRecorderIsErrClosedWhenCloseGivesUp`, `TestCloseGivesUpWhileARemovedRecordingFlushes`; the
fixture is the trial's `flushingRecordingApp`. Unchanged and named:
`TestARemovedAppsRecordingQueueIsReleasedOnceItsRecorderReturns`. Plants: `g2-118` is retired, its property is gone;
`PR2A-3-queue-revert` moves to `leave`. The other seven of `recorder.go` keep their text.

### L4b. The launch: a start is one call — 1.5 points [note]

**What goes:** `Run`, `runMu`, `waited`, `endRuns`, `quieted` as far as they still stand, and the facade's
`openSources`. **What comes:**

```go
// launch.go
func (r *Runtime) Activate(ctx context.Context, app AppID, runs ...func(context.Context) error) error
func (r *Runtime) launch(a *appState, runs []func(context.Context) error) error // in place of startAppGoroutines
func runReturn(err error) error                                                 // moved from drain.go
```

`launch`, in one hold of `inflight.mu` and under the turn: if the runtime has stopped, `ErrClosed` and nothing starts.
Else the flushers and the recorder start; every run is put into `a.runs` and counted in `wg`; `launchHold`; the gate
opens (T3); **then** the runs' goroutines are started. So a source that sends at its first instruction meets an open
gate, and every run is registered before the gate opens.

**Simpler than plan 1 §10,** which starts the goroutines before T3 and parks each on a channel, `a.admitted`. In one
hold of the lock no stop and no abort can come between the registration and the start: the stop needs the turn, the
abort needs the lock. So the channel has nothing to guard.

| Test | It forces | It asserts |
|---|---|---|
| `TestASourceThatEmitsAtItsFirstInstructionIsAdmitted` (`internal/runtime`, and root) | a run that calls `Send` and `BatchEnd` first; held at `launchHold` | at the hold every run is listed and none was entered; then both calls return nil, one row at the sink |
| new rows in `TestACommittedStartGoesLiveAndAStopWaitsForIt` and `TestClosesAbortEndsAStartAtEachWait` [note] | a bound after the commit; `Close`'s deadline at `commitHold` | the runs run; or none is ever entered and the start says `ErrClosed` |
| a new row in `TestAStopBeatsAStartThatTheRouterHasNotTaken` [note] | a `Stop` behind a held router | no run was entered after the router passed the item |

**Planted:** the goroutines are started before T3; the gate opens before the runs are listed; `launch` does not look at
the runtime's stop. **Retired, with the rows above as successors:** `TestRunAfterTheRunsAreListedIsRefused`,
`TestRunRacingDrainIsListedOrRefused`, `TestNoSourceOpensBehindAStop`, and part 1's two plants on `waited` and
`openSources`. **The 13 calls of `Run` in tests** (by text): two are in the retired tests; two are rows of tables of
entry points and go (`helpers_test.go:433` and `lifecycle_test.go:168` of `internal/runtime`); nine pass their runs to
`Activate`, for which the helper `lcStarted` takes runs. Plants: `PR3Q-5` and `G10-1-revert` (`apphandle.go`) and
`g2-127` (the end of `drain.go`) are re-anchored. **S4.1b-4 inherits:** whatever cleans up is registered with the
runtime before T3, in this hold.

### L7. The engine's own limit — 2 points [note]

The owner settled the limit (30 seconds for the whole call,
[7](decisions.md#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors)) and the name for "none"
([3](decisions.md#owner-decisions-2027-01-02--s41b-3s-plan)).

```go
// config.go
Grace time.Duration // how long Start, Stop, Undeploy and Close wait when their context has no deadline; 0: 30 s
const NoLimit time.Duration = -1
// internal/runtime: Config.Grace, 0: no limit, as TickEvery's 0 is "no ticks" there; engine() converts
var ErrGrace = …                                                 // wraps context.DeadlineExceeded
func (r *Runtime) limited(ctx context.Context) (b bound, end func()) // boundOf, and the limit if ctx has no deadline
```

- **The limit must not be a context derived from the caller's.** Plan 1 §10 has `context.WithTimeoutCause(ctx, …)`. Over
  a context type of the caller's own, the standard library calls its `Err` on a goroutine and closes the derived `Done`
  only afterwards. If that `Err` calls `Stop`, the two wait for each other. That is fault F2, which part 1's L0 ends,
  and L7 would bring it back for every caller without a deadline. So `limited` keeps the caller's `Done` channel, as
  `boundOf` does, and joins it with a timer of the engine's own: a context made from `context.Background()`, and, only
  if the caller's `Done` is not nil, one goroutine that waits for either. `end` ends both.
- **One limit per public call.** `Undeploy` is three calls, and `Close` many. So each public method becomes: `limited`,
  an inner method that takes the bound, `answer`. An inner method never makes a limit of its own.
- **`answer` is the one place** that turns the bound's end into an error: `ErrGrace` with the configured time if the
  engine's timer ended it, else the caller's own error, as today. `finishStop` and `awaitRemoved`, which take the real
  context in the note, take the bound too. `ErrGrace` stays inside the engine unless Q2 says otherwise.
- **`Close` asks its context in ten lines** whether the time is over (`shutdown.go:82-175`). With the limit the caller's
  context has not ended, so each must ask the bound. Otherwise `Close` goes on to the next app after its time.
- A removal that the router has taken is waited for past every limit, as today. `Deploy`, `Stats` and the input calls
  get no limit: the owner named a start, a stop and a close. `New` refuses a negative `Grace` other than `NoLimit`.

| Test | It forces | It asserts |
|---|---|---|
| `TestACallWithoutADeadlineEndsAtTheEnginesLimit` (root) | `Start`, `Stop`, `Undeploy`, `Close`, each parked at the turn, at room in the intake, at the router's answer, at the source, in `settle`, at a sink, where it can be | back at 30 s of virtual time; `context.DeadlineExceeded`; the text names `Config.Grace`. With `NoLimit`: still parked after an hour. With a deadline of a minute: after a minute. Cancelled by the caller at 10 s: the caller's error |
| a row for the recording in the same test | the writer hangs | `Stop` returns nil at 30 s and the recording is marked incomplete, as with a deadline today |
| `TestAnUndeployHasOneLimitForAllItsSteps` (root) | an earlier `Stop` with 20 s holds the turn at a hung source, and the sink hangs: two of `Undeploy`'s three calls wait | back at 30 s and not at 50 |
| new rows in `TestALifecycleCallFromACallsOwnContextReturns` (part 1, L0) | the outer context has no deadline | the inner call is back before its second is over |
| the two rows of `TestTheAbortEndsALeadingStop` | `Grace` none, and longer than `Close`'s time | the `Stop` returns `ErrClosed` while the source is held |
| `TestGraceDefaultsToThirtySecondsAndNoLimitIsNone`, `TestNewRefusesANegativeGrace` | the conversion | as named |

All but the last two are red on `main` by a call that is still parked; `Grace` does not compile there, so their red is
shown on part 1's head with a field that nobody reads. **Planted:** the limit derived from the caller's context; each
step of `Undeploy` with its own; a caller's deadline shortened; the default applied for `NoLimit` (green on `main`, so
its plant is its only red); the engine's error for a caller that cancelled; `Close` asks the caller's context.

**Fixtures that could meet 30 s under a 60 s ceiling.** Engine tests use `runtime.Config`, where 0 is none, so they meet
nothing. Through the public API one call chain on `main` has no deadline (`example_test.go:16`), and it ends in
milliseconds. Part 1's own tests under virtual time are to be listed by L7 before it edits. `G2-108` and `g2-128` stand
in `Close`; they are re-anchored if their text moves.

### L5. The cutoff that needs no room — 2.5 points [note]

**What is wrong.** A stop queues an item to quiet the ticks (`drain.go:186`). Behind a full intake it cannot begin.

**The rule.** A tick takes its place among the stops **after** its send has put it into the intake; the router settles
the place if the sender has not yet. A stop takes the next number and stores it. Nobody waits. The trial tried plan 1
§10's other way, a lock with "try the send, wait for room outside": it starves every app's clock as long as one sender
waits, because Go gives a freed slot to a waiting sender first.

```go
// cutoff.go
type tickPlace struct{ cuts atomic.Uint64 }                  // the cutoffs before the tick, plus one; 0: still open
func (r *Runtime) sendTick(ctx context.Context, it item) error
func (r *Runtime) settlePlace(p *tickPlace) uint64           // the first of sender and router settles it
func (r *Runtime) cutOff(b bound, a *appState) error         // the bound first; then the number, once; never waits
// item.place *tickPlace · Runtime.cuts atomic.Uint64 · appState.cutAt atomic.Uint64, in place of quiet
func (rt *router) tickApps(now int64, cuts uint64)           // skips an app with cutAt != 0 && cutAt <= cuts
```

- **`stopLive` [note]** becomes: `cutOff` (this commits the stop), T5 (input is refused), `cancelSrc`, the runs,
  `runBarrier`. None of the first three waits. `iQuiet` and `a.quiet` go. With this the note's F4 ends: input is refused
  at once again also behind a full intake.
- **A call whose bound has ended commits nothing:** `cutOff` looks at the bound first. In the trial a `Drain` with an
  ended context could lead a stop that another call had committed, until this rule was added.
- **The ticks are cut off before the input is refused.** The other way round a refusal makes a silence, and a tick that
  still counts turns it into a false alert. The trial's plant for this was **not** caught, so L5 adds a seam,
  `cutoffHold`, between the two acts.
- "Whoever is first" decides for a tick that overlaps a stop, as today. So there is no question for the owner.

| Test | It forces | It asserts |
|---|---|---|
| `TestAStopHasOnePlaceAmongTheTicks` (`cutoff_internal_test.go`) | the trial's 19 orders of a tick, a stop and another app's event that raises the time | A's ticks and alerts as the trial's table has them; each recording replays to the same outputs and counters |
| `TestTheCutoffNeedsNoRoomInTheIntake` | its rows with the intake full and the router held | the stop commits; red on `main` at "the stop is not committed with every goroutine at rest" (run) |
| `TestAStopQuietsTheTicksBeforeItRefusesInput` (new) | held at `cutoffHold`: an event, then a tick | the event is taken, the tick does not count for the app |
| `TestASenderWaitingForRoomIsWokenByTheSeal`, a new row | the intake is full before the stop | the sender is refused with `ErrDrained` while the router is held |
| `TestARecordingAcrossAStopBetweenTwoTicksReplaysTheSame` (`internal/playback/replay_edges_test.go`) | a recording's own text, two shards, an input refused behind the stop | the same outputs, unfired timers and counters |

**Planted:** no place by the sender; the place before the send; the router does not settle; `<` for `<=`; `tickApps`
compares times; a second stop moves the cutoff; the sources are cancelled before the cutoff
(`TestDrainQuietsTicksBeforeCancellingTheSources`, unchanged); the input is refused before it; an ended bound commits.
**Proved red again,** since the stop's commit moves: part 1's two plants for "a `Stop` that runs out of time drops no
output". **Existing tests:** `TestADrainThatCannotQueueLeavesItsTurnToTheNext` is replaced by the second row above. Four
need an edit for `place` or `cutAt`: `TestRouterTickSkipsEachUnreachableApp`,
`TestRouterTickReachesTheAppsAfterASkippedOne`, `TestBroadcastCarriesNoAdmission`,
`TestRouterTickAtFourShardsAllocatesNothing`. Plants: `g2-132` is re-anchored; `PR3A-2-P1` and `-P2` keep their text,
contrary to plan 1 §10.

### L8a. What counts as a source's error — 0.5 points

```go
// says.go
func SaysOnly(err error, want ...error) bool // every error joined in err is one of want; at most 10,000 steps
```

No, past the limit, and no, when a method of the error panics. `runReturn` asks it for `context.Canceled` in place of
`errors.Is`, once, on the source's own goroutine before `done` closes (`launch.go`), so a method that blocks holds up no
caller. The facade's run asks it for `context.Canceled` and `ErrStopped` once `Open` has returned, and then returns nil.

**Tests:** `TestSaysOnly` (joined, wrapped, no parts, not comparable, a typed nil, panics, the step limit);
`TestAStopReportsARealErrorJoinedWithTheCancellation` (root; red: the map is empty);
`TestStoppingABusySourceReportsNoError` (root; the source is held until its next event was refused, so the red does not
rest on luck); `TestAnErrorWhoseMethodBlocksHoldsUpNoStop` (root; red: the `Stop` hangs in the method). **Planted:** the
reverts of the two askers; `runReturn` called by the stop; no step limit. No existing test pins such an error (Q6).

### L8b. One report for every `Stop` — 1 point [note]

```go
type DrainResult struct { Pending int64; Runs []error; Running []bool } // Running: the run had not returned
func (a *appState) runResult() (runs []error, running []bool)           // a look at every run, now
// appState.result atomic.Pointer[DrainResult]: the first successful stop's, by a swap from nil
// StopReport.SourcesRunning []string
```

The look at the runs moves to the end of `finishStop`: after the barrier, the sinks and the recording. The first stop
that succeeds freezes its result, and every later one returns a copy. A stop that gives up reports the look of that
moment and freezes nothing, since that is where an operator reads which source hangs. So `stopStep.runs` goes. A stop of
an app that never went live keeps its empty result. The public field is the owner's
([2027-01-01](decisions.md#owner-decisions-2027-01-01--the-faults-the-code-review-of-s41b-found), 3). The owner's 7 also
wants the **error** to name the source: when the engine's limit ends a `Stop`, its text lists `SourcesRunning`. An error
of the caller's own context stays as it is.

**Tests** (root): `TestEverySuccessfulStopGivesTheSameReport` (a source that returns never, between the stops, after
them; eight at once; a caller that changes its copy); `TestAStopReportsASourceThatReturnedBeforeItSucceeded`;
`TestAStopThatGivesUpNamesTheSourceThatHangs`. **Planted:** a later stop overwrites the result; the look before the
barrier; a stop that gave up freezes; the map is not copied. ADR-0012's entry for `Stop` gets a note.

### L6a. `New` returns once every loop runs — 0.5 points

Each loop closes a channel of its own as its first act: the router, then each shard in ascending id, then the ticker
once its first timer is armed. `New` waits for them in that order.
`func newHeld(cfg Config, hold func(loop string)) (*Runtime, error)` is `New` with a seam. Test:
`TestNewReturnsWithEveryLoopRunning`: with each loop held in turn `New` has not returned, and the holds come in that
order. **Planted:** no wait for the last shard; none for the ticker.

### L6b. The ticker ends before the core — 0.5 points

`shutDown` gets a step between `closeApps` and `stopRuntime`: `tickStop` is closed, and the ticker is joined through
`tickDone` while the router still answers, until `Close`'s bound. At the bound the abort ends the ticker as today. Test:
`TestCloseStopsTheTickerBeforeTheCore`, with a seam `coreHold` after the join: held there, `tickDone` is closed,
`r.stopped` is open and a caller's `Tick` is answered (two closes read after `Close` would prove nothing, Q11).
`TestCloseEndsTheTickerWhereverItStands` is kept. **Planted:** `r.stopped` closed before the join. `Close`'s comment
says the order, and that a joined error is found by `errors.Is` and not by `==`.

### L6c. Every app cut off before `Close` waits for any — 1.5 points, only if Q1 says so [note]

Between `withdrawStarts` and the wait for the calls inside, `Close` commits the cutoff of every live app, in reverse
deploy order, without the turn. Three things are open, and the design note of §9 settles them before any code:

1. **"Stopping" would mean two things.** `stopTurn` takes the repeated way for a stopping app, and that way does not
   wait for the sources. If `Close` sets the state first, its own stop then leaves every source behind. The app needs a
   mark, under the turn, that a stop has waited for its runs.
2. **T5 without the turn** is a swap live → stopping, beside the stop's own. The note's C4 gets a second exception.
3. **A start that the router has committed** can go live just after `Close` has passed its app. The start then looks at
   `Close`'s gate after T3 and cuts its own app off.

"Refused" means: a **new** input to any app gets `ErrDrained` at once. A sender that already waits for room is woken by
`settle` when its app's stop gets there, otherwise by the abort with `ErrClosed`, since the note wakes late on purpose.
Test: `TestCloseCutsOffEveryAppBeforeItWaitsForAny` (root), with more apps than free slots, the router held, one turn
held by an earlier `Stop`; red on `main` for a new input to the second app. It replaces
`TestCloseStopsAppsInReverseDeployOrder` (`lifecycle_test.go:329`); `TestCloseStopsAppsInReverseAddOrder` stays.

**If Q1 says "one after the other",** these two tests stay, and `TestAnAppsLastOutputsReachAnAppThatClosesAfterIt`
(root) pins what the owner chose: green on `main`, with the plant "`closeApps` goes in deploy order".

### K. The gate's last day — 0.5 points

An entry of `gate/known-issues.json` may have a field `until` (a day); `knownissues.py` refuses every key that it does
not know, so it learns this one. Rule 3 of `aging.py` (`_correctness`) takes the day in place of the 30, only if the
entry's recorded decision names the issue, which `decided` checks already for rule 1. `law.py` names an entry's fields
one by one (`_issue_added`, `_issue_changed`), so it gets the field too. Tests: before and after the day, without a
decision, an unreadable day; each with a plant.

## 6. Speed (rule 13a)

Only L5 touches the path of an event: `item` grows from 256 to 264 bytes, and a tick makes one small allocation. The
trial saw −1.8 % to +0.1 % on `BenchmarkSendPath`, six rounds at 1 CPU, which is inside the noise and no proof. L5 runs
the workloads and the two controls of the note's §12, at 1 and 4 CPUs, against the commit before it; the row `ticking`
must be among them. L9 runs `shards=1/recorded`. The others touch no hot path and name that in their pull request. At
the end: `main` before the first job against `main` after the last. A path that is 5 % slower, confirmed, stops its job.

## 7. Acceptance

| # | What holds | Proof |
|---|---|---|
| 1 | no writer of a recording holds a `Stop` or a `Close` without an end, and its failure is readable | `TestAWriterThatEndsItsGoroutineHoldsNeitherStopNorClose`, `TestEveryCallBesideTheFirstStopReturnsWhenTheWriterFails` |
| 2 | no code of a source runs before the gate is open, and every run is registered before that | `TestASourceThatEmitsAtItsFirstInstructionIsAdmitted` |
| 3 | no source runs after a stop or an abort that beat the start | the new rows of L4b |
| 4 | each of the four calls without a deadline is back at the limit, wherever it waits, once for the whole call | `TestACallWithoutADeadlineEndsAtTheEnginesLimit`, `TestAnUndeployHasOneLimitForAllItsSteps` |
| 5 | a lifecycle call from inside a call's own context still returns | `TestALifecycleCallFromACallsOwnContextReturns` with its new rows |
| 6 | a stop commits with a full intake and a held router | `TestTheCutoffNeedsNoRoomInTheIntake` |
| 7 | no tick behind the cutoff reaches the app, no tick ahead of it is lost, and the recording replays the same | `TestAStopHasOnePlaceAmongTheTicks`, `TestARecordingAcrossAStopBetweenTwoTicksReplaysTheSame` |
| 8 | every successful `Stop` gives one report; it has real errors only and names what still runs | L8a's and L8b's tests |
| 9 | `New` returns with every loop running; `Close` ends the ticker while the router answers | `TestNewReturnsWithEveryLoopRunning`, `TestCloseStopsTheTickerBeforeTheCore` |
| 10 | `Close`'s order is the one that Q1 chose | the test that §5, L6c names for the answer |
| 11 | a `Stop` that runs out of time drops no output | `TestUndeployAfterACancelledStopWaitsForTheHeldOutput`, `TestRetriedDrainWaitsForTheSameFlush`, each plant red again in L5 |
| 12 | no path 5 % slower; no replay baseline moved; only the tests named in §5 changed | §6's comparisons; CI; each pull request's list, compared by the blind review |

**What would make the sprint fail.** A false or a missed alert at a stop that the 19 orders do not show. A call that
still waits for ever without `NoLimit`. A test that is green for the wrong reason: L9 has three that would be. A lost
output at a bound. L5 more than 5 % slower. Part 1's turn or its table changing in review after this plan was approved.
More than 13 points with no answer on what goes.

## 8. Size

The jobs of §4 add up to **11 points, and 12.5 with L6c**. Plan 1 §10 had about 12 for the same without K, and said that
two findings were not in it; the trial has settled both, and they fit into L5 and L9.

L6's first piece, a `Close` that ends a waiting start, is built in part 1 (the note, §1.3). L7 has half a point more,
for the join of the two ends and for what `Close` asks. The sizes are estimates from reading, for L9 and L5 from the
trial. **Unsure:** L5 on part 1's turn (the trial stood on today's `Drain`), half a point; L7, half a point; L6c, half a
point to one. So with L6c the sprint can pass its cap, and without it there is room.

**If it does not fit, in this order:** L6a goes to S4.1b-4 (nothing in this part reads it), then L6b to the same place.
L8 and L9 cannot move without a new forward of their known issues. More than that is the owner's to choose.

## 9. Before the entry (1.5 points, shown apart)

1. **The red tests on today's API, 1 point.** L9's first four exist in the trial; its two through the root package;
   L8a's three; the half of L8b's first that needs no new field. Each is run on part 1's head, and its red line goes
   into the record. L5's are red through the trial's table and are fitted to part 1's turn there.
2. **A short design note, half a point,** at most 200 lines, reviewed by the architect and QA (G1): part 1's transition
   table with the rows that L4b (T3) and L5 (T5) change; `limited`, `answer` and who calls them (L7); where the report
   is frozen (L8b); L6c's three open things if Q1 keeps it. Inside it, half a day to lay the trial's L5 over part 1's
   merged code. L9, L8a, L6a, L6b and K need no note.
3. **A noise floor** for `ticking` and `recorded` at 4 CPUs on a quiet machine: the note's §12 could not tell 5 % there.

## 10. The known issues, and when the gate turns red

| Known issue | Ended by | The gate (`gate/runner/aging.py`) |
|---|---|---|
| S4.1b-2-3, what `Stop` reports | L8a and L8b | no day of its own; red once the row S4.1b-3 is ticked as closed and it is still open |
| S4.1b-2-5, the writer that ends its goroutine | L9 | the same |
| S4.1b-2-2, S4.1b-2-4, S3.3-1-3 | part 1 | the same; **S4.1b-2-2 is a correctness issue: red from 2027-02-02** |
| S4.1b-2-1, the lost row | S4.1b-4, not here | **red from 2027-02-02 on,** the owner's consent notwithstanding: Q3 and job K |

The days were seen by running the gate's own rule for 1 and 2 February. Two consequences. The sprint plan's row S4.1b-3
must **not** be ticked when part 1 closes, only when part 2 does. And `gate/current-sprint` cannot name a part:
`S4.1b-3-2` is no sprint id to the gate, so it reads `S4.1b-3` through both.

## 11. Risks

- **Part 1 is in review.** This plan uses its turn, its attempt, its admission word, `settle`, `runBarrier`,
  `finishStop` and `collectRuns`. A change there reaches the jobs marked [note]: L4b, L7, L5, L8b and L6c. L9, L8a, L6a,
  L6b and K do not depend on it. The plan is read again against part 1's merged code before the entry.
- **`drain.go` is changed by four jobs.** They are one chain with one builder, each from `main`.
- **Calls without a limit now give up after 30 seconds,** and a `Close` then drops what is still queued. The release
  notes begin with that, and with `Grace` and `NoLimit`.
- **The interleavings.** Before the merge of L9, L4b, L7, L5 and L8b the lifecycle tests, every `synctest` test among
  them, run 30 times under the race detector at 1 and 4 CPUs in CI, as in part 1 (Q24).

## 12. Where the findings went

The reviews of this draft get their rows here. Until then: the findings that plan 1 §10 sends to this part, and what the
trial corrected.

| Finding | Where | Answer |
|---|---|---|
| A5, Q10 | L5, L6c | fixture (1) is L5's, each row with a plant; fixture (2) is L6c's, and "refused" is defined there; `cutOff` gives the bound's error and changes nothing |
| A11, I6 | L5 | the place is taken behind the send, so no time past the cutoff can reach the app; 19 orders, no upper bound on any pause |
| I18, A8, Q22 | L9 | no marker at all; `returned` is the one signal; the red is an assertion under virtual time and needs no ceiling |
| the architecture review's question 7 | L9 | no record behind the stop; a recording that ended early keeps no goroutine |
| I1 | L4b | every run registered before the gate, in one hold of the lock |
| A10, Q16, I10 | L7 | `answer` decides by what ended the bound; the table over the places; the fixtures; `New` refuses other negative values |
| Q11 | L6a, L6b | `coreHold`; the order of the holds of `newHeld` |
| Q19 | part 1 | `Close` withdraws a waiting start there |
| Q6 | L6b, L8a | the ticker's test is kept; L8 turns no test red |
| Q8 | L5, L7, L6b, L8b | each named plant is in its job's list |
| Q4 | L5 | the two plants red again |
| Q18 | §6 | `ticking` is on `main` and is the control |
| Q23 | L5 | the replay across a stop with a refused input; order 19 is the stop that gave up behind its cutoff |
| Q24 | §11 | in the 30 runs |
| Q3, Q17 | §5 | the rules for all |
| the trial: L9 before L7 is a gap; `Stop` waits for the flush from now on | §4, L9 | not so through the public API (run); one flush in place of two |
| the trial: cutoff before refusal not caught | L5 | `cutoffHold` and its test |
| where plan 1 §10 no longer holds | L7, L4b, L5, L6c | the derived context (L7); `a.admitted`, and "nothing else changes" for the 13 calls of `Run` (L4b); the lock for the ticks, and the plants `PR3A-2-P1` and `-P2` (L5); the cutoff of all apps as a loop over `cutOff` (L6c) |

## 13. To confirm

- **The note's names and its mechanism,** each place marked [note], once it is approved.
- **`limited`'s goroutine.** Read, not run: that no variant without it keeps the caller's `Err` away from the wait.
- **The start of the runs after T3 in one hold of the lock:** read (`lifecycle.go:127-149`, `shutdown.go:151-155`), not
  run.
- **Who else relies on the flush inside `(*playback.Recorder).Stop`.** By text one production caller, the runtime. L9
  reads the package's own tests before it changes it.
- **That L6c refuses the last output of an app that feeds another** follows from T5; only today's half was run.
- **That an `Undeploy` or a `Close` at the limit names no source.** They return an error alone, and the owner's 7 speaks
  of a `Stop`.
