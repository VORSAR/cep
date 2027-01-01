# S4.1b-2 — plan check (2027-01-01)

*How the faults that an independent code review found after S4.1b are fixed, before S4.1c builds on the same code. Line numbers are of `ffbccf1de`, `main` with #176 merged. A bare § is a section of this file. The design below was agreed with the independent reviewer in four rounds, and the code of every job was written once as a throw-away trial, against which the reviewer's tests and the existing ones ran; the trial is evidence for the design and is not merged.*

```
Sprint S4.1b-2 — The engine keeps its promises at its edges · routine: full · SP 9 · cap 13 points and 2 weeks
Entry (G0)   ☐ this plan approved by the owner ☑ dependencies merged: S4.1b closed, #176 on `main` ☑ `main` green (all checks on `6baf2e60f`, the nightly on `a43d5cec7`)
             ☑ fits the cap ☑ test material: each job writes its own ☐ plan check reviewed by the architect and by QA (§8)
             ☐ `gate/current-sprint` and the record: with the first job that is merged
```

## 1. Why, and what the sprint fixes

The review read S4.1b's code and the code around it. It found no wrong and no missed alert of the matcher. It found that the engine breaks promises at its edges: in a replay, at an input, at a stop. All of these faults but one (F22) were seen in a run, and all are older than S4.1b. Ground rule 11 stops the line for correctness faults, and the owner placed their repair before S4.1c ([2027-01-01](decisions.md#owner-decisions-2027-01-01--the-faults-the-code-review-of-s41b-found), 1).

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
| F22 | A source can be registered after the stop has listed the sources it waits for | read in the code, not forced |
| F20 | `SourceErrors` leaves out a real error that is joined with the cancellation | empty map |
| F19 | Two successful `Stop`s give two reports, although `Stop` promises the same one | nil, then the source's error |

## 2. The pull requests

Each is on `main` directly and is offered for merge as soon as it is green and its review is in. The owner merges.

| # | Faults | Files | Waits for | Points | Blind review |
|---|---|---|---|---|---|
| **P1** | F28, F31 | `internal/event/decode.go`, `internal/playback/reader.go` | — | 1 | yes |
| **P2** | F29 | `internal/parser/literal.go` | — | 0.5 | |
| **P3** | F2 | `internal/runtime/boundary.go`, `internal/runtime/lifecycle.go`; comments in `input.go`, `io/cepio.go` | — | 0.5 | |
| **P4a** | F15, F35 | `io/inmemory/source.go` | — | 1 | yes |
| **P4b** | F36 | `io/inmemory/source.go`, `io/cepio.go`, `apphandle.go`, `api/exports.golden` | P3, P4a | 1 | yes |
| **P5** | F16, F18, F38 | `internal/runtime/recorder.go` | — | 1 | |
| **P6a** | F1, F37 | `internal/runtime/shutdown.go`, `inflight.go`, `build.go`, `runtime.go` | — | 1.5 | yes |
| **P6b** | F17, F22 | `internal/runtime/drain.go`, `app.go`, `lifecycle.go` | P3 | 1.5 | yes |
| **P6c** | F20, F19 | `internal/runtime/drain.go`, `app.go`, `lifecycle.go`, `runtime.go`, `apphandle.go`, `api/exports.golden` | P4b, P6a, P6b | 1 | yes |
| | | | **Sum** | **9** | |

P1, P2, P3, P4a, P5 and P6a share no file and are built side by side, by up to six agents (the owner, 1). P6b follows P3, P4b follows P3 and P4a, P6c comes last.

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

**Tests.** `TestParseLiteralRefusesMalformedUTF8` and `TestAnOverrideIsReadAsADefaultIs`: malformed bytes in a quoted string, in a triple-quoted one and in a comment; U+FFFD itself; a byte order mark; several-byte characters. Each as a default and as an override, with the same answer.

### P3. A batch id is checked like a value

- `func checkBatchID(id string) error` in `boundary.go`: malformed UTF-8 is refused. `checkEvent` calls it after `checkValues`.
- `func checkBatchEnd(app AppID, a *App, stream int, batch string) error`: a source stream, then `checkBatchID`, then the length: `256 + len(name) + 6*len(batch)` must not pass `event.MaxLogLine`, the bound that `lineBound` already puts on a row's batch id. `BatchEnd` and `queueRefusedBatchEnd` both use it, in place of their two copies of the stream check.
- The error of the length names the largest number of bytes an id may have on that stream.
- The comments of `SendRow`, `EndBatch`, `Emit` and `cepio.Emitter` say what an id must be.
- No new rule: "the Go entry points refuse every value a recording cannot copy exactly" ([2026-11-06](decisions.md#owner-decisions-2026-11-06--s32b-2s-design-after-the-architecture-review)). What is new is the length for `EndBatch`, which the owner accepted (1): about 2.7 million bytes, as for a row. One exact measure for every size of a recording stays in [the backlog](../product/backlog.md).

**Tests.** Both calls with a malformed id, U+FFFD, a NUL; `EndBatch` at the last length that passes and one byte more, with plain letters and with NULs; the recording on and off; no counter and no record changes on a refusal; an id that is refused is not queued while the app drains.

### P4a. The in-memory source closes itself when its pump ends

One idea: **a source whose pump has ended is closed.**

- New field `pushing sync.RWMutex`. Each push holds it for reading from its first look at `quit` to its return.
- `refusePushes()` closes `quit` through `once`, then takes and releases `pushing` for writing. A closed `quit` wakes every push that waits, so this never waits long. Afterwards the channel holds all it ever will.
- `Open`, when it sees `quit`, calls `refusePushes()` before `drainBuffered`. However `Open` returns, a deferred `end()` calls `refusePushes()`, takes what is left out of the channel, counts each entry in `dropped` and closes `done`. `emitEntry` counts only the entry that failed.
- A push after the end returns `ErrClosed`; its comment says "after Close, or once Open has returned". The reason of the end stays in `StopReport.SourceErrors`.
- The comment of `Push` says that a `fill` must neither close its own source nor wait for its own pump to take another entry.

**Tests.** `TestEveryPushIsDeliveredOrCounted`: many pushers against `Close`, a failing emit and a cancelled context; the pushes that returned nil are the emitted ones plus `Dropped`, and a `Close` drops none. A push that waits for room when the pump fails returns `ErrClosed`. `Push` and `EndBatch` after the failure return `ErrClosed`.

### P4b. `Close` knows that `Open` is coming

`Start` launches the goroutine of `Open` and returns. A `Close` right after it finds a source that nobody has opened yet, returns at once, and `Stop` then ends the pump before it has begun.

```go
// io/cepio.go
// OpeningSource is a Source that is told that its Open is coming. Start calls Opening before it starts Open's
// goroutine, and calls over once Open has returned, or at once when Open is not called after all.
type OpeningSource interface {
	Source
	Opening() (over func())
}
```

- `AppHandle.Start` asks each bound source with `opening(src) (over func())`, which returns an empty function for a source without `Opening` or with a nil `over`. Each run is `defer over(); return src.Open(ctx, …)`. When `Run` refuses, every `over` is called.
- So the promise lasts as long as the `Open` that the engine really calls, also when it is the `Open` of a type that embeds `*inmemory.Source` and has its `Opening` by promotion.
- `inmemory.Source` gets `opening` and `accepted`, both `atomic.Bool`. `Opening` sets the first. A push that returns nil sets the second, while it holds `pushing`. `over` calls `end()` if the source's own `Open` was never called.
- `Close` is `refusePushes()`, then `if s.opened.Load() || s.opening.Load() && s.accepted.Load() { <-s.done }`. Once pushes are refused, `accepted` is final, and it does not say where the entry is: in the buffer, with the pump, or being counted. A check of the buffer's length instead was wrong in either order.
- A source that nobody opens still closes at once. `Start` waits for nothing.
- **Stays, and the comment says it:** a wrapper into whose embedded source events are pushed, and whose `Open` never hands on, holds `Close` until that `Open` returns.
- A public name: the owner, 2.

**Tests.** `TestStartPushCloseStopDelivers` at 1 and more CPUs, a row and its batch end, asserted at the sink and not through `Dropped`. `TestCloseWaitsForTheRowThePumpHasTaken` (`testing/synctest`): the fill of the last row is held until `Close` waits. `TestCloseSeesTheRowWhereverItIs`: a `Close` at any moment of the pump's work. `TestAWrappedSource`: one that hands on, one that fails first, one that never hands on and gets nothing pushed; a push after the end is refused. `TestASourceOfARunningAppGivenToASecondDeploy`: the first app goes on. `Close` during `Start`; a `Start` that `Run` refuses, then `Close`; a source never deployed.

### P5. The recorder's errors stay the recording's

- `func faultText(fault any) (text string)`: the text of an error, or of a panic's value, made inside a recovery of its own. `fmt` passes on a second panic, so it is not enough alone. When nothing else is left, or the text is empty, it is the name of the type, which calls none of its methods.
- `func recoverRecorder(err *error)`, deferred in `call` and in the new `callFlush`, makes a panic the recording's error through `faultText`.
- `func (q *recQ) end(err error)`: sets `broken`, takes the text, and then calls `fail`, which takes the lock and keeps the first cause. It is the only way a recording fails through its writer: `handle` and `flush` use it.
- `handle` publishes the failure first and calls `settle` after it.
- After the cut, `handle` no longer counts: `if !q.cutOff { q.records++ }`. What is queued is still written. A write that takes the lock before the cut counts.

**Tests.** A returned error, a typed nil, an error that panics with itself, and a panic with each: in a write, in the header and in the last flush; on all three ways out, which are the removal, a full queue and a `Close` that gave up. The lock is free while the text is made. A `Drain` that waited for the recording sees `Failed` at once. `Records` read again after the writer has finished. Through the public API: a `bufio.Writer` over a writer that panics, and `Close` with a cancelled context.

### P6a. `Close` keeps its deadline

- `inflightGate.close()` becomes `close() (idle <-chan struct{}, first bool)`: under the gate's own lock it ends admission and says who is first. `closeOnce` goes; there is no other flag.
- New `Runtime.returned chan struct{}`, made in `build`. `shutDown` ends with `stopRuntime()` and then starts one goroutine that waits for `wg` and closes `returned`: no goroutine starts once the runtime is stopped.
- `awaitReturned(ctx)` looks at `returned` first and then waits for it or for ctx. Every `Close` ends with it. The first one keeps its own error and its failed removals; a later one never ends the first one's drain.
- `Remove(ctx, app)` becomes `remove(ctx, app, r.requestCommitted)`. `closeApp` calls `remove(ctx, app, r.request)`, whose wait ends with its ctx. `Undeploy`, `Add` and `Activate` go on waiting for the router's answer once they are queued ([S3.3-1's design](s3-3-1-design.md), §13). When `Close` gives up, the end of the runtime ends the sinks' context, so nothing is left behind a caller's back.

**Tests.** `TestCloseGivesUpBehindARemovalTheRouterCannotTake`: app A's sink holds the router, app B is inactive, `Close` is cancelled and returns; A's `Write` sees its context end, a later `Close` returns nil, `OnRemoved` runs once for each app. `Undeploy` in the same place waits and returns nil. An ordinary removal and a `Close` at the same time. A `Close` with an ended context while the first is held returns at once. After a complete `Close`, one with an ended context returns nil, 512 times. A paused first `Close` leaves no way in for an `Add`.

### P6b. `Stop` keeps its deadline, and no source starts behind it

- New `appState.runTurn chan struct{}`, one place: a lock that a context can give up on. The `Drain` that has it queues the quiet item and waits for the runs; another waits for it until its own deadline. Who comes after a `Drain` that gave up does not wait for the runs again, as today.
- `runMu` guards fields only and is never held over a wait. Its two short uses in a drain are `quieted()` and `endRuns()`, which sets `waited`, cancels the sources' context and returns the list.
- `Run` answers `ErrDrained` under `runMu` once `waited` is set: a source is either in the list or never starts.
- The phases and `holds` stay as they are. The comments of `holdDraining` and `releaseDraining` are rewritten, since they describe the long lock.

**Tests.** `TestEveryStopKeepsItsOwnDeadline`: `Stop`, `Undeploy` and `Close` with an ended context while a `Stop` or a `Close` waits for a source; each returns before the source is let go, without a clock. A `Drain` whose quiet item cannot be queued while others wait for the turn. `TestRunAfterTheListIsRefused`, paused between the gate and the lock. The tests of `drain_holds_internal_test.go` and of the lifecycle races stay as they are, but for the call they make.

### P6c. One report, and no error lost in it

- `runReturn` is called once, on the source's own goroutine, before `done` closes: what an error's own methods do holds up no caller. It gives nil when every error joined in the return is a cancellation. It walks at most `maxErrorSteps` (10,000) steps and compares no errors, since joined errors can share parts and need not be comparable. A joined error without parts counts as itself. Past the limit, and when a method of the error panics, the error is reported as it is. That a source's panic ends the process ([2026-11-08](decisions.md#owner-decisions-2026-11-08--s33-1s-review-and-break-it), 2) is about `Open`, and stays.
- `DrainResult` gets `Running []bool`. `runResult()` looks at the runs when the barrier, the sinks and the recording are done. `reported(res)` keeps the first such result under `runMu` and returns a copy to every `Drain` that succeeds.
- `StopReport` gets `SourcesRunning []string`: the bound sources whose `Open` had not returned when the engine stopped waiting, or had returned an error whose own methods had not. `SourceErrors` holds what `Open` returned and nothing else (the owner, 3).

**Tests.** `TestEverySuccessfulStopGivesTheSameReport`: a source that returns never, between the stops, or after them; eight `Stop`s at once; a caller that changes its copy. `TestAStopReportsASourceThatReturnedBeforeItSucceeded` (`testing/synctest`). `TestACancellationHidesNoOtherError`: joined, wrapped, without parts, not comparable, a typed nil, a panicking `Unwrap` and `Is`, 23 joins of one error with the number of steps asserted.

## 4. Acceptance

| Line | What holds | Proof |
|---|---|---|
| 1 | a recording replays to the live run's alerts whatever a table's columns are called | P1's tests |
| 2 | an override and a default are refused and read alike | P2's tests |
| 3 | no batch id changes in the evidence or ends a recording | P3's tests |
| 4 | an event the in-memory source accepted is delivered when `Close` and `Stop` follow, and counted otherwise | P4a's and P4b's tests |
| 5 | no error and no panic of a recording's writer ends the process or goes unreported | P5's tests |
| 6 | every `Close`, `Stop` and `Undeploy` is answered by its own deadline, except an `Undeploy` the engine has already begun | P6a's and P6b's tests |
| 7 | every successful `Stop` gives the same report, and it names each source's error or that it had not returned | P6c's tests |
| 8 | no function is left 5 % slower (rule 13a) | P1's measurements |
| 9 | the existing tests pass unchanged, but for the calls of changed internal functions; the baselines do not move | every pull request's CI |

**Owner's check.** *By running:* `go test -run 'TestStartPushCloseStopDelivers|TestReplayKeepsATableColumnNamedTextInvisibles' . ./internal/playback`. *By reading:* the two additions to `api/exports.golden`, `cepio.OpeningSource` and `StopReport.SourcesRunning`.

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

- **The shutdown code has many interleavings.** P6a to P6c change one thing each and are merged one after the other. Each runs the lifecycle tests 30 times at 1 and 4 CPUs under the race detector in CI before its merge. The blind reviews look for interleavings and not at the trial.
- **P4b adds a public name.** It is optional, and no existing source changes.
- **P3 and P2 refuse what was accepted.** Both refuse only what the documents already exclude, but for the length of a batch id. The next release's notes name both.
- **The trial may steer the builders.** They get this file and not the trial; the coordinator compares the two afterwards.

## 8. Where the reviews' findings went

*Filled when the architecture and the QA review of this plan are in.*
