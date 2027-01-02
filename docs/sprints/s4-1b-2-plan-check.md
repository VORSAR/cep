# S4.1b-2 — plan check (2027-01-01; after two reviews; approved by the owner, 2027-01-02)

*How the faults that an independent code review found after S4.1b are fixed, before S4.1c builds on the same code. Line numbers are of `ffbccf1de`, `main` with #176 merged. A bare § is a section of this file. The design below was agreed with the independent reviewer in four rounds, and the code of every job was written once as a throw-away trial, against which the reviewer's tests and the existing ones ran; the trial is evidence for the design and is not merged.*

```
Sprint S4.1b-2 — The engine keeps its promises at its edges · routine: full · SP 10 · cap 13 points and 2 weeks
Entry (G0)   ☑ this plan approved by the owner (2027-01-02) ☑ dependencies merged: S4.1b closed, #176 on `main` ☑ `main` green (all checks on `6baf2e60f`, the nightly on `a43d5cec7`)
             ☑ fits the cap ☑ test material: each job writes its own ☑ plan check reviewed by the architect and by QA (§8)
             ☑ `gate/current-sprint` and the record
```

## 1. Why, and what the sprint fixes

The review read S4.1b's code and the code around it. It found no wrong and no missed alert of the matcher. It found that the engine breaks promises at its edges: in a replay, at an input, at a stop. All of these faults were seen in a run, and all are older than S4.1b. Ground rule 11 stops the line for correctness faults, and the owner placed their repair before S4.1c ([2027-01-01](decisions.md#owner-decisions-2027-01-01--the-faults-the-code-review-of-s41b-found), 1).

The numbers are the review's, kept so that the findings that go elsewhere (§6) can be named too.

| # | Fault | Seen |
|---|---|---|
| F28 | A table column named `text_invisibles` is dropped when a recording is read back. The replay alerts for another key, or panics when the column is a string. The live run was right | 42 of 84 small histories of writes end with a wrong table |
| F31 | The reader of a recording accepts the key `text_invisibles` in the envelope, the header and a rejected record, where every unknown key is refused | two lines accepted |
| F29 | `WithParam` accepts malformed UTF-8 that the same text as a default is refused for; the receiver then reads two values for one field | typed bytes `ff`, JSON U+FFFD |
| F2 | A batch id is checked neither for UTF-8 nor for its length: two ids become one in the evidence and in the recording, and a long one ends the recording | both |
| F15 | The in-memory source takes pushes after its pump has ended: they are lost and not counted, or wait for ever | two calls returned nil, nothing delivered |
| F35 | A `Push` that overlaps a `Close` can return nil and lose its event uncounted | 430 to 530 of 6,000 stressed rounds |
| F36 | `Start`, `Push`, `Close`, `Stop` on a source with a buffer loses the event, although the comment of `Close` promises that "Close, then Stop" delivers every row | 32 of 32, at 1, 2 and 14 CPUs |
| F16 | The last flush of a recording runs outside the recovery that every other call has: a panic there ends the process | through the public API: a `bufio.Writer` over a writer that panics, and `Close` with a cancelled context |
| F38 | An error of the recording's writer whose own `Error` panics ends the process, in a normal write too. Its text is taken under the recording's lock, and the recording reports that it is finished before it reports that it failed | a typed nil `*os.PathError` |
| F18 | `RecordingStats.Records` changes after the stop's deadline, although it is the count at the cut ([2026-11-11](decisions.md#owner-decisions-2026-11-11--the-recorder-flake-found-at-s11c-1s-t2), 3, and the comment of `cut`) | 0, then 65 |
| F1 | A second `Close` waits for the first and not for its own deadline | 301 ms for 10 ms |
| F37 | `Close` waits for ever behind the removal of one app while another app's sink holds the router up | needs a release by hand |
| F17 | A `Stop` or `Close` waits without a deadline while another `Stop` waits for a source | 181 ms for 10 ms |
| F22 | A source can be registered after the stop has listed the sources it waits for | forced: `Run` returns nil and the source starts, while the `Drain` lists only the one before it |
| F20 | `SourceErrors` leaves out a real error that is joined with the cancellation | empty map |
| F19 | Two successful `Stop`s give two reports, although `Stop` promises the same one | nil, then the source's error |
| F39 | A normal `Stop` of a source that is still sending reports a source error: the engine refuses the source's next event with `ErrStopped`, and `Open` returns that. Found by the architecture review of this plan | 73 to 78 of 100 reports |

## 2. The pull requests

Each is on `main` directly and is offered for merge as soon as it is green and its review is in. The owner merges.

| # | Faults | Files | Waits for | Points | Blind review |
|---|---|---|---|---|---|
| **P1** | F28, F31 | `internal/event/decode.go`, `internal/playback/reader.go` | — | 1 | yes |
| **P2** | F29 | `internal/parser/literal.go` | — | 0.5 | |
| **P3** | F2 | `internal/runtime/boundary.go`, `internal/runtime/lifecycle.go`; comments in `input.go`, `io/cepio.go` | — | 0.5 | |
| **P4a** | F15, F35 | `io/inmemory/source.go` | — | 1 | yes |
| **P4b** *(not built: moved to S4.1b-4 by [the owner, 2027-01-02](decisions.md#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 1 and 6)* | F36 | `io/inmemory/source.go`, `io/cepio.go`, `apphandle.go`, `api/exports.golden`, ADR-0008 | P3, P4a | 1.5 | yes |
| **P5** | F16, F18, F38 | `internal/runtime/recorder.go` | — | 1 | |
| **P6a** | F1, F37 | `internal/runtime/shutdown.go`, `inflight.go`, `build.go`, `runtime.go` | — | 1.5 | yes |
| **P6b** | F17, F22 | `internal/runtime/drain.go`, `app.go`, `lifecycle.go` | P3, P6a | 1.5 | yes |
| **P6c** *(not built: moved to S4.1b-3 by [the owner, 2027-01-02](decisions.md#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 2 and 6)* | F20, F19, F39 | `internal/runtime/drain.go`, `app.go`, `lifecycle.go`, `runtime.go`, `apphandle.go`, `api/exports.golden`, ADR-0012 | P4b, P6b | 1.5 | yes |
| | | | **Sum** | **10** | |

P1, P2, P3, P4a, P5 and P6a share no Go file and are built side by side, by up to six agents (the owner, 1). Then P4b, and P6b beside it; P6c comes last.

**The planted defects.** 53 of the 280 in `gate/nets.json` stand in files this sprint changes, and a defect is found by the exact text around it. One that no longer fits turns the pull request red at T2 (`nets-anchors`). In the trial these went stale: `G2-71` (P1), `G2-141` (P4a), `G2-108` and `g2-128` (P6a), `g10-21-revert` (`lifecycle.go`), `g2-117` and `g2-127` (`drain.go`), `G10-1-revert` (`apphandle.go`). Each job anchors its own again, proves each one red, and lists them in its pull request. The file is shared, so a pull request that is merged later is rebased on the one before it.

**Survey findings.** Four of the 43 on [the list](s1-1c-13-findings.md#still-to-do-the-list-the-s4x-sprints-pick-from) stand in directories this sprint touches: G8-2 (`lifecycle_test.go`), G8-122 (`literal.go:18`, `parse.go`), G8-146 and G8-147 (`internal/playback`). G8-122 is a commit of its own in P2. The other three are in test files that the jobs only add to; the clean-up agent takes them once P6c is merged.

## 3. The jobs

Every job writes its tests first and shows each one red on `main`. Comments say what the code does and why, without dates or ids.

### P1. A record that is no event has its own decoder

`event.NewDecoder` treats `InvisiblesAttr` as the engine's flag: it takes the name out of its index, skips the value and sets false. That is right for a stream's event and wrong for everything else the reader of a recording decodes.

- New: `func NewRecordDecoder(s Schema) *Decoder`. Every attribute is in `index`, `reserved` is -1, and the new field `events bool` is false. `NewDecoder` sets `events` to true and is otherwise unchanged.
- `(*Decoder).record` looks in `index` first. Then: `if d.events && string(k) == InvisiblesAttr { info.Reserved = true; return }`. Then `info.Unknown++`. A stream's index never holds the name, so its answer stays the same.
- `playback.NewReader` and `addTable` use `NewRecordDecoder` for `env`, `header`, `rejected`, `tput` and `tdel`. `sdec` and the runtime's `a.dec` stay on `NewDecoder`.
- The comments of `Decoder`, `Decode`, `value` and `Decoded.Reserved` say which of the two contracts they follow.
- **Impact:** `NewDecoder` is rated HIGH (reader, tables, every app's input); its signature and its answers do not change.
- **Speed (rule 13a):** measured before and after with `BenchmarkScannerDocument` and `BenchmarkScannerManyMembers`; +1.3 % and +2.2 % in the trial, medians of 8.

**Tests.** `internal/playback`: `TestReplayKeepsATableColumnNamedTextInvisibles`, live against replay, comparing the alerts and the table after each write: a `bool` and a `string` column, put and delete, a composite key declared in another order, an optional column that is no key, the name spelt with an escape. `TestReaderTableHistoriesEndAsWritten`, all 84 histories of one to three puts and deletes for this name and for a plain one. `TestReaderRefusesTheFlagsNameOutsideAnEvent`: envelope, header, rejected record, an undeclared table column, a delete row with a column that is no key. `internal/event`: a stream's decoder still skips the name, declared or not, and counts it in `Reserved`.

### P2. An override is held to the source's UTF-8 rule

- `parser.ParseLiteral` begins with `if at := invalidUTF8(text); at.Line > 0 { return model.Literal{}, newError(name, "E-SYN-001", at, "the text is not UTF-8: this byte starts no character") }`. `Deploy` wraps it as `E-PARAM-001`, as it wraps every other literal it cannot read. A byte order mark stays the lexer's refusal: only a file may begin with one.

**Tests.** `internal/parser`: `TestParseLiteralRefusesMalformedUTF8`. The root package: `TestWithParamReadsALiteralAsADefault`. Both: malformed bytes in a quoted string, in a triple-quoted one and in a comment; U+FFFD itself; a byte order mark; several-byte characters. Each as a default and as an override, with the same answer.

### P3. A batch id is checked like a value

- `func checkBatchID(id string) error` in `boundary.go`: malformed UTF-8 is refused, by the check and in the words that `recordable` has for a string, which both take from one place. `checkEvent` calls it after `checkValues`.
- `func checkBatchEnd(app AppID, a *App, stream int, batch string) error`: a source stream, then `checkBatchID`, then the length: `256 + len(name) + 6*len(batch)` must not pass `event.MaxLogLine`, the bound that `lineBound` already puts on a row's batch id. `BatchEnd` and `queueRefusedBatchEnd` both use it, in place of their two copies of the stream check.
- The error of the length names the largest number of bytes an id may have on that stream.
- The comments of `SendRow`, `EndBatch`, `Emit` and `cepio.Emitter` say what an id must be.
- No new rule: "the Go entry points refuse every value a recording cannot copy exactly" ([2026-11-06](decisions.md#owner-decisions-2026-11-06--s32b-2s-design-after-the-architecture-review)). What is new is the length for `EndBatch`, which the owner accepted (1): about 2.7 million bytes, as for a row. One exact measure for every size of a recording stays in [the backlog](../product/backlog.md).

**Tests.** `internal/runtime` (`boundary_internal_test.go`), and the two calls once through the root package. Both calls with a malformed id, U+FFFD, a NUL; `EndBatch` at the last length that passes and one byte more, with plain letters and with NULs; the recording on and off; no counter and no record changes on a refusal; an id that is refused is not queued while the app drains.

### P4a. The in-memory source closes itself when its pump ends

One idea: **a source whose pump has ended is closed.**

- New field `pushing sync.RWMutex`. Each push holds it for reading from its first look at `quit` to its return.
- `refusePushes()` closes `quit` through `once`, then takes and releases `pushing` for writing. A closed `quit` wakes every push that waits, so this never waits long. Afterwards the channel holds all it ever will.
- `Open`, when it sees `quit`, calls `refusePushes()` before `drainBuffered`. However `Open` returns, a deferred `end()` calls `refusePushes()`, takes what is left out of the channel, counts each entry in `dropped` and closes `done`. `emitEntry` counts only the entry that failed.
- A push after the end returns `ErrClosed`; its comment says "after Close, or once Open has returned". The reason of the end stays in `StopReport.SourceErrors`.
- `Push` and `EndBatch` refuse an id of malformed UTF-8 themselves, as `EndBatch` refuses an empty one. Otherwise `Push` returns nil, P3 refuses the id when the pump hands it on, and one bad id ends the whole feed. The length depends on the stream and stays the engine's; the comment says that such an id ends the source.
- The comment of `Push` says that a `fill` must neither close its own source nor wait for its own pump to take another entry.

**Tests**, in `io/inmemory`. Two are forced and need no luck:

- `TestCloseDeliversTheRowOfAPushUnderWay`: the context of a `Push` holds its `Done`, which the push asks for between its look at `quit` and its send. `Close` starts, then the context lets go. Each row whose push returned nil is delivered, not only counted; 64 rounds. It is red on today's code, and for an `Open` that does not call `refusePushes` before it drains, which 1,000 rounds of eight pushers did not catch.
- `TestAPushWaitingWhenThePumpFailsReturnsErrClosed`, with `EndBatch` beside it.

Beside them, `TestEveryPushIsDeliveredOrCounted`: many pushers against `Close`, a failing emit and a cancelled context. `Push` and `EndBatch` after the failure, and with a malformed id. The held push waits on a mutex, where `synctest.Wait` would hang, so these use channels.

### P4b. `Close` knows that `Open` is coming

*(Annotated 2027-01-02, [the owner, 2027-01-02](decisions.md#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 1, 3 and 6: not built. The notice to a source before its `Open` is replaced by a plan and a session for every connector ([ADR-0016](../architecture/adr/ADR-0016-lifecycle.md)); finding F36 is fixed in S4.1b-4. What follows is kept as the record of the design that was reviewed.)*

`Start` launches the goroutine of `Open` and returns. A `Close` right after it finds a source that nobody has opened yet, returns at once, and `Stop` then ends the pump before it has begun.

```go
// io/cepio.go
// OpeningSource is a Source that is told that its Open is coming. Start calls Opening before it starts Open's
// goroutine, and calls over once Open has returned, or at once when Open is not called after all. There is one Opening
// for each stream the source is bound to. Neither call may block or call the lifecycle. A type that embeds an
// OpeningSource has its Opening too; one that holds it in a field passes the call on itself. An Opening that panics
// counts as none: a type can have it only because it embeds a source that its Open has yet to make.
type OpeningSource interface {
	Source
	Opening() (over func())
}
```

**In `AppHandle.Start`.** `opening(src) (over func())` gives an empty function for a source without `Opening` or with a nil `over`. It is called after `Activate` has succeeded and directly before `Run`: an error before the activation leaves the source untouched, since `Start` may then be called again. Each run calls `openUntil(ctx, src, emit, over)`, which is `defer over()` and `src.Open(ctx, emit)` and nothing else, and looks at the error only after that (P6c). So `over` is said as soon as `Open` has returned, and an error whose own method blocks holds up no `Close` of the source. When `Run` refuses, every `over` is called, each by a `defer`, so that none is left out. So the promise lasts as long as the `Open` that the engine really calls, also when it is the `Open` of a type that embeds `*inmemory.Source`.

**The call is protected where it is made.** A type that embeds `*inmemory.Source`, and sets it only in its own `Open`, has the method by promotion and nothing behind it: the call panics, sometimes before any method body runs, so a check of the receiver does not help. `Start` would then panic after the activation and leave an app that is live without its source. So `opening` recovers and gives the empty function: such a source behaves as today. That a panic in `Open` ends the process ([2026-11-08](decisions.md#owner-decisions-2026-11-08--s33-1s-review-and-break-it), 2) stays; the engine sends `Opening` to types whose authors never wrote it.

**In `inmemory.Source`.**

- `told atomic.Bool`: an `Open` has been announced, ever. `coming atomic.Int64`: the announced ones that are not over. `accepted atomic.Bool`: a push has returned nil, set while it holds `pushing`.
- `Opening` counts `coming` up and sets `told`. Its `over` is a `sync.OnceFunc`: it counts `coming` down, and calls `end()` if that was the last one and the source's own `Open` was never called. So one app's `over` cannot end a source that another app, or another stream, is about to open.
- `end()` closes `done` through a `sync.Once`, since an `Open` can come after an `over`. Such an `Open`, on a source that has ended without one, returns `ErrReopened`: the source had its one chance, and a new `Deploy` takes a new source. Nil would make a dead feed look healthy.
- `Close` is `refusePushes()`, then `if s.opened.Load() || s.told.Load() && s.accepted.Load() { <-s.done }`. Once pushes are refused, `accepted` is final, and it does not say where the entry is: in the buffer, with the pump, or being counted. A check of the buffer's length instead was wrong in either order.
- A source that nobody opens still closes at once. `Start` waits for nothing.
- **The order `Push`, `Close`, `Start`:** the first `Close` returns at once, since no `Open` was announced, and a `Stop` right after the start still drops the rows. A second `Close` after the start waits for them. The comment of `Close` says so.
- **Stays, and the comment says it:** a wrapper into whose embedded source events are pushed, and whose `Open` never hands on, holds `Close` until that `Open` returns.

The public name and its signature: the owner, 2. ADR-0008 §1 gets a note.

**Tests**, in `io/inmemory` unless it says otherwise:

- `TestCloseAfterStartDeliversEveryRow`, at 1 and more CPUs: `Start`, `Push`, `Close`, `Stop`, a row and its batch end, asserted at the sink and not through `Dropped`. The same for `Push`, `Close`, `Start`, `Close`, `Stop`.
- `TestCloseWaitsForARowThePumpHasTaken`, inside the package and forced: `Opening`, `Push`, the test takes the row out of the channel itself, `Close` must still wait. It is red for a `Close` that looks at the buffer's length, which 2,000 rounds at four numbers of CPUs did not catch.
- `TestAnOpenAfterTheEndReturnsErrReopened`; `over` called twice; two `Opening`s and one `over`, then `Push` and `Open` deliver.
- `TestAWrapperThatHandsOnDelivers`, `TestAWrapperThatFailsFirstEndsItsSource` (a push after it is refused, and a second `Deploy` of it reports `ErrReopened` and does not panic), `TestAWrapperThatNeverHandsOnHoldsNoClose` with nothing pushed.
- `TestASecondDeployOfASourceLeavesTheFirstRunning`, once the first app's `Open` has begun; and the second app's `Start` refused before it has.
- The root package: `TestASourceMadeInsideOpenStillStarts`, for a type that embeds the source directly, through a second type, and through one whose `Opening` checks its receiver: `Start` returns nil, `Open` runs once, its row is delivered, the report names nothing. `TestAnOpeningThatPanicsCostsNoOtherSource` (`testing/synctest`): a second source, with an accepted push, delivers and closes.
- The root package: `TestCloseDoesNotWaitForTheJudgingOfAnError`: a wrapper returns an error without handing on, and the error's `Is` is held; meanwhile `EndBatch` returns `ErrClosed`, `Close` returns and `Dropped` is 1; afterwards the report has the error. It is red only once P6c judges errors, so it is written there.
- The root package: `TestAStartThatFailsBeforeItsActivationCanBeRepeated`, which then delivers; a `Start` that `Run` refuses, then `Close`.

### P5. The recorder's errors stay the recording's

- `func faultText(fault any) (text string)`: the text of an error, or of a panic's value, made inside a recovery of its own. `fmt` passes on a second panic, so it is not enough alone. When nothing else is left, or the text is empty, it is the name of the type, which calls none of its methods.
- `func recoverRecorder(err *error)`, deferred in `call` and in the new `callFlush`, makes a panic the recording's error through `faultText`.
- `func (q *recQ) end(err error)`: sets `broken`, takes the text, and then calls `fail`, which takes the lock and keeps the first cause. It is the only way a recording fails through its writer: `handle` and `flush` use it.
- `handle` publishes the failure first and calls `settle` after it.
- An error that the last flush returns now fails the recording; until now it was thrown away.
- After the cut, `handle` no longer counts: `if !q.cutOff { q.records++ }`. What is queued is still written. A write that takes the lock before the cut counts.

**Tests**, in `internal/runtime`. A returned error, a typed nil, an error that panics with itself, and a panic with each: in a write, in the header and in the last flush; on all three ways out, which are the removal, a full queue and a `Close` that gave up. `TestARecordingFailsBeforeItSettles`, forced: the writer's error holds its `Error`; meanwhile the recording's lock is free and `settled` is open. `Records` read again after the writer has finished. Through the public API, in the root package: a `bufio.Writer` over a writer that panics, and `Close` with a cancelled context. The red runs of F16 and F38 end the test binary, so each is shown alone with `-run`.

### P6a. `Close` keeps its deadline

- `inflightGate.close()` becomes `close() (idle <-chan struct{}, first bool)`: under the gate's own lock it ends admission and says who is first. `closeOnce` goes; there is no other flag.
- New `Runtime.returned chan struct{}`, made in `build`. `shutDown` ends with `stopRuntime()` and then starts one goroutine that waits for `wg` and closes `returned`: no goroutine starts once the runtime is stopped.
- `awaitReturned(ctx)` looks at `returned` first and then waits for it or for ctx. Every `Close` ends with it. The first one keeps its own error and its failed removals; a later one never ends the first one's drain.
- `Remove(ctx, app)` becomes `remove(ctx, app, r.requestCommitted)`. `closeApp` calls `remove(ctx, app, r.request)`, whose wait ends with its ctx. `Undeploy`, `Add` and `Activate` go on waiting for the router's answer once they are queued ([S3.3-1's design](s3-3-1-design.md), §13). When `Close` gives up, the end of the runtime ends the sinks' context, so nothing is left behind a caller's back. The comment of `Undeploy` says that it waits past its deadline once the engine has taken the removal.

**Tests**, in `internal/runtime` unless it says otherwise. Each case begins with a live context: the caller is seen waiting (`isParkedInSelect`), and then its context ends. A context that had ended before the call proves little, since a look at it on the way in would pass; those cases stand beside the others.

- `TestCloseGivesUpBehindARemovalTheRouterCannotTake`, forced: app A's sink holds the router, which is seen waiting to send, with the sink's queue full and the intake empty; app B is inactive; `Close` has queued the removal; then it is cancelled and returns. A later `Close` returns nil, and `OnRemoved` has run once for each app.
- The root package: in the same story A's `Write` sees its context end.
- `Undeploy` in the same place waits and returns nil. An ordinary removal and a `Close` at the same time.
- A second `Close` whose context ends while the first is held; the first then ends as it would have. After a complete `Close`, one with an ended context returns nil, 512 times. A paused first `Close` leaves no way in for an `Add`.

### P6b. `Stop` keeps its deadline, and no source starts behind it

- New `appState.runTurn chan struct{}`, one place: a lock that a context can give up on. The `Drain` that has it queues the quiet item and waits for the runs; another waits for it until its own deadline, or until the runtime has stopped (`ErrClosed`), as every other wait for the engine does. Who comes after a `Drain` that gave up does not wait for the runs again, as today.
- `runMu` guards fields only and is never held over a wait. Its two short uses in a drain are `quieted()` and `endRuns()`, which sets `waited`, cancels the sources' context and returns the list.
- `Run` answers `ErrDrained` under `runMu` once `waited` is set: a source is either in the list or never starts.
- The phases and `holds` stay as they are. The comments of `holdDraining` and `releaseDraining` are rewritten, since they describe the long lock.

**Tests**, in `internal/runtime`. `TestEveryStopKeepsItsOwnDeadline`: `Drain`, `Remove` after it, and `Close`, behind a `Drain` and behind a `Close` that wait for a source; begun with a live context that ends once the caller is seen waiting, and with one that had ended. Each returns before the source is let go. Each waits 10 s at most, so that a red run is short. The same through `Stop` and `Undeploy` in the root package. A `Drain` whose quiet item cannot be queued while others wait for the turn. A second `Stop` without a deadline that waits for the turn when the runtime stops gets `ErrClosed` before the source is let go. `TestRunAfterTheRunsAreListedIsRefused`, paused between the gate and the lock. The tests of `drain_holds_internal_test.go` and of the lifecycle races stay as they are, but for the call they make.

### P6c. One report, and no error lost in it

*(Annotated 2027-01-02, [the owner, 2027-01-02](decisions.md#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 2 and 6: not built in this sprint. The report is built in S4.1b-3, on the stop order of [ADR-0016](../architecture/adr/ADR-0016-lifecycle.md), as decided on 2027-01-01, 3 and 6.)*

- `runtime.SaysOnly(err error, want ...error) bool`: every error joined in `err` is one of `want`. It walks at most `maxErrorSteps` (10,000) steps and compares no errors, since joined errors can share parts and need not be comparable. A joined error without parts counts as itself. Past the limit, and when a method of the error panics, the answer is no. That a source's panic ends the process ([2026-11-08](decisions.md#owner-decisions-2026-11-08--s33-1s-review-and-break-it), 2) is about `Open`, and stays.
- `runReturn` asks it for `context.Canceled`. It is called once, on the source's own goroutine, before `done` closes: what an error's own methods do holds up no caller.
- F39: the facade's run, after `openUntil` has returned, asks it for `context.Canceled` and `ErrStopped`, and returns nil when the source said nothing else (the owner, 6). Only the facade can, since `mapErr` keeps the engine's error as text. What `Emit` answers stays as it is.
- `DrainResult` gets `Running []bool`. `runResult()` looks at the runs when the barrier, the sinks and the recording are done. `reported(res)` keeps the first such result under `runMu` and returns a copy to every `Drain` that succeeds.
- A `Drain` that fails returns `runResult()` as it stands then, and keeps nothing: the first `Stop` that gives up is where an operator must read which source hangs. Before any source was asked to end, it is empty.
- `StopReport` gets `SourcesRunning []string`: the bound sources whose `Open` had not returned when the engine stopped waiting, or had returned an error whose own methods had not. `SourceErrors` holds what `Open` returned and nothing else (the owner, 3). ADR-0012 §3 gets a note.

**Tests**, in the root package unless it says otherwise. `TestEverySuccessfulStopGivesTheSameReport`: a source that returns never, between the stops, or after them; eight `Stop`s at once; a caller that changes its copy. `TestAStopReportsASourceThatReturnedBeforeItSucceeded` (`testing/synctest`). `TestAStopThatGivesUpNamesTheSourceThatHangs`. `TestAnErrorWhoseMethodBlocksHoldsUpNoStop`: a source's error with a blocking `Is` or `Unwrap`; `Stop` returns at its deadline, and the next one names the stream in `SourcesRunning`. `TestStoppingABusySourceReportsNoError`; the same joined with a real error, which stays. `internal/runtime`: `TestSaysOnly` with joined and wrapped errors, one without parts, one that is not comparable, a typed nil, a panicking `Unwrap` and `Is`, and 23 joins of one error with the number of steps asserted.

## 4. Acceptance

| Line | What holds | Proof |
|---|---|---|
| 1 | a recording replays to the live run's alerts whatever a table's columns are called | P1's tests |
| 2 | an override and a default are refused and read alike | P2's tests |
| 3 | no batch id changes in the evidence or ends a recording | P3's tests |
| 4 | an event the in-memory source accepted is delivered when a `Close` after `Start`, and then `Stop`, follow, and counted otherwise | P4a's and P4b's tests *(P4a's part holds; "delivered when a `Close` after `Start`, and then `Stop`, follow" moves with P4b to S4.1b-4: [the owner, 2027-01-02](decisions.md#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 6)* |
| 5 | no error and no panic of a recording's writer ends the process, and `Stats` shows it as long as the runtime is open | P5's tests |
| 6 | every `Close`, `Stop` and `Undeploy` is answered by its own deadline, except an `Undeploy` the engine has already begun | P6a's and P6b's tests |
| 7 | every successful `Stop` gives the same report; it names each source's own error, or that the source had not returned, and nothing for a source that only noticed the stop | P6c's tests |
| 8 | no function is left 5 % slower (rule 13a) | the decoder (P1), `Send` with and without a batch id (P3), `Push` at 1 and 4 CPUs (P4a, P4b), measured before and after and named in each pull request |
| 9 | the existing tests pass unchanged, but for the calls of changed internal functions; the baselines do not move | every pull request's CI |

**Owner's check.** *By running:* `go test -v -run 'TestCloseAfterStartDeliversEveryRow|TestReplayKeepsATableColumnNamedTextInvisibles' ./io/inmemory ./internal/playback`, which must name both tests. *By reading:* the two additions to `api/exports.golden`, `cepio.OpeningSource` and `StopReport.SourcesRunning`. *(Annotated 2027-01-02, [the owner, 2027-01-02](decisions.md#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 6: `TestCloseAfterStartDeliversEveryRow` and the two additions to `api/exports.golden` go with P4b and P6c. The check runs `TestReplayKeepsATableColumnNamedTextInvisibles` alone.)*

## 5. Not in this sprint

- A change of what a rule matches or of the language. The emoji codes (the owner, 5) come in a pull request of their own after P6c, with the SPEC, the reference grammar and the editor extension.
- Outputs dated outside the years 0 to 9999 (the owner, 4): S4.1c.
- A limit on the open matches of a key: S4.1d.

## 6. Where the review's other findings go

| # | Finding | Goes to |
|---|---|---|
| F4 | which steps a condition may read is worked out in `validate/scope.go` and again in `plan/pattern.go`; for a group the two would number the steps differently | **S4.1c, its first job:** one traversal in `internal/model` |
| F6 | a pattern borrows half of a plain rule's `bodySpec`, and a comment says which half not to use | S4.1c, after F4: one type for making an output |
| F30 | an output whose computed timestamp lies outside the years 0 to 9999 reaches nobody, counts as a sink error, and uses up `once` | S4.1c, with F6: it counts as a failed output and uses up neither `once`, nor the skip, nor the limit |
| F7 | the verdict of an `expect` block infers the kind of rule from `OnArrival` | S4.1c: the plan says what a failed condition does |
| F8 | `pattern.Check` accepts an absence that `New` refuses | S4.1c, which builds absences |
| F11 | `Pending` sorts every timer to count some | S4.1c, which adds kinds of timers |
| F3 | each event is checked against every open match of its key, also where the condition reads no earlier step | S4.1d, which measures it, with the limit |
| F10 | live and replay add up the counters in two places | S4.1d, whose limit brings new ones |
| F21 | a batch end refused while an app drains is still recorded | S8, known issue S3.3-1-3 |
| F5 | a removed app keeps its queues, plan and recorder in memory | the backlog, before v0.1.0 |
| F26 | the sizes of a recording's lines are bounded in three places | the backlog; the two ids of 2,796,160 bytes that fit a line and are refused are its examples |
| F33 | `\uD83D\uDE00` in a rule is two replacement characters | its own pull request after P6c (the owner, 5) |
| F9, F12, F13, F14, F23, F24, F25, F27, F32, F34 | small ones, in the next table | the clean-up agent, four to six in a pull request |

| # | For the clean-up agent | Where |
|---|---|---|
| F9 | the router's offers keep the keys of the last event; clear them once delivered, with a measurement | `internal/runtime/router_intake.go:166-190` |
| F12 | `chainArgs` looks a name up among all earlier ones; keep the last slot and a set | `internal/validate/selects.go:86-109` |
| F13 | a test takes `iActivate + 1` for an unknown kind, which the next real kind will be | `internal/runtime/requests_arrival_internal_test.go:383` |
| F14 | nothing says that the generated logs are older than their generator; a `--check` that writes nothing | `internal/playback/testdata/log/gen_oracle.py` |
| F23 | outputs in another order are reported as a missing one when one expected record fits both | `internal/playback/verdict.go:61-90` |
| F24 | the search for that order has no limit, as the alignment after it has | the same |
| F25 | a table write copies its rows for a recording that is off; the comment says one record a call, and it is one a row | `internal/runtime/router_intake.go:144`, `table.go:11` |
| F27 | the advice to split a long `or` over several rules can give two alerts for one event | `internal/parser/errors.go:54`, `docs/language/errors.md` |
| F32 | typed input must set `text_invisibles`, which the engine then overwrites | `row.go`, `input.go` |
| F34 | a sink bound twice gets two calls at once; the comments promise one at a time and mean one binding | `io/cepio.go:81`, `options.go:56` |

## 7. Risks

- **The shutdown code has many interleavings.** P6a to P6c change one thing each and are merged one after the other. No row of the gate repeats tests at 1 and 4 CPUs under the race detector, so before each of these merges a job on a scratch branch runs the lifecycle tests 30 times that way, and the pull request links it. The blind reviews look for interleavings and not at the trial.
- **P4b adds a public name.** It is optional. That no existing source changes is proven by `TestASourceMadeInsideOpenStillStarts` and by the wrappers of P4b's tests, with one exception: a wrapper that failed before it handed on can no longer be given to a second `Deploy`.
- **P2, P3 and P4a refuse what was accepted.** They refuse only what the documents already exclude, but for the length of a batch id, and pushes into a source whose pump has ended.
- **The next release's notes name** these three, `cepio.OpeningSource`, `StopReport.SourcesRunning`, and the stop that no longer counts as a source's error. *(Annotated 2027-01-02, [the owner, 2027-01-02](decisions.md#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 2, 3 and 6: neither `cepio.OpeningSource` nor `StopReport.SourcesRunning` was built, and a stop that a source merely noticed still counts as that source's error. `cepio.OpeningSource` is not published; the stop report is built in S4.1b-3. What the notes name for this sprint is in [the record](s4-1b-2-record.md#findings), "For the next release's notes".)*
- **The trial may steer the builders.** They get this file and not the trial; the coordinator compares the two afterwards.

## 8. Where the reviews' findings went

Two reviews on 2027-01-01, each without the other's findings and without the trial. Both approve with changes, and every finding is worked in. The independent reviewer, who agreed the design, went on testing it and found two more. The coordinator repeated the runs behind A1, A2, A4, Q1, Q2, Q3 and Q5, and the corrected designs of P4b and P6c ran in the trial.

| Finding | Severity | What it was | Where it went |
|---|---|---|---|
| A1, Q1, Q6 | blocker | `done` could be closed twice, which ends the process, and one app's `over` could end another app's source | P4b: `sync.Once`, the count of announced `Open`s, `ErrReopened`, five tests |
| Q2 | blocker | tests with contexts that had already ended stay green with F1 and F17 in place | P6a and P6b: live contexts that end during the wait |
| Q3 | blocker | the tests "at any moment" of P4a and P4b miss two real faults | two forced tests |
| the independent reviewer | blocker | `Start` panics for a type that embeds a source and makes it only in its `Open` | P4b: the call is protected where it is made, two tests |
| the independent reviewer | blocker | an error whose method blocks holds up the `Close` of a source whose `Open` has returned | P4b and P6c: `openUntil` |
| A2 | should-fix | a normal stop of a busy source reports a source error | F39, P6c (the owner, 6) |
| A3 | should-fix | P6b's first test needs P6a | §2 |
| A4 | should-fix | a `Close` before `Start` still loses the rows | P4b's comment and test, acceptance line 4 |
| A5 | should-fix | the place of `Opening` beside the activation | P4b |
| A6, Q11 | should-fix | what a `Stop` that gives up reports | P6c |
| A7, Q12 | should-fix | one bad batch id ends a whole in-memory feed | P4a: refused at the push |
| Q4 | should-fix | F37's test was luck | P6a: forced |
| Q5 | should-fix | no test with an error whose method blocks | P6c |
| Q7 | should-fix | "sees `Failed` at once" passes with the fault in place | P5: forced |
| Q8 | should-fix | the planted defects in the changed files | §2 |
| Q9 | should-fix | no row repeats tests as §7 said | §7 |
| Q10 | should-fix | the owner's check could run nothing | §4, and a home for every test |
| A8 | later | the decision records and the release notes | §2, §7 |
| A9 | later | acceptance line 5 promised more than anyone can read | §4, P5 |
| A10 | later | four points of clarity | P3, P4b, P6b; acceptance line 6 and `Undeploy`'s comment |
| Q13 | later | measurements, `synctest` and a mutex, long red runs, test names | §3, §4 |
