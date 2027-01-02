# S4.1b-2 — sprint record

**Sprint:** S4.1b-2 — the engine keeps its promises at its edges · **Routine:** the full loop · **Size:** 10 SP planned, 7 built · **Branches:** one `s4-1b-2/<job>` per pull request
**What to build, how each item is proven and in what order:** [the plan check](s4-1b-2-plan-check.md) · **Process:** [00-sprint-model.md](00-sprint-model.md)

*This record holds the owner's decisions at the gates, measured results, the done-done checklist and the retro. Status stays in code and git.*

---

## What the sprint fixes

Seventeen faults that a code review found around the sequences of S4.1b: in a replay, at the inputs, and when an app or the engine stops. [The plan check, §1](s4-1b-2-plan-check.md#1-why-and-what-the-sprint-fixes) has each one with what was seen of it.

Thirteen of them are fixed, in seven of the plan's nine jobs. The other four, F36 (job P4b) and F19, F20 and F39 (job P6c), moved into the two lifecycle sprints, S4.1b-4 and S4.1b-3, and stand in the [known issues](../product/known-issues.md) until then.

## Decisions at the gates

**The code review's faults — the owner, 2027-01-01 and 2027-01-02** ([decisions](decisions.md#owner-decisions-2027-01-01--the-faults-the-code-review-of-s41b-found), 1 to 6): this sprint comes before S4.1c, with up to six agents at once; `cepio.OpeningSource`; one report from every successful `Stop`; outputs dated outside the years 0 to 9999 in S4.1c; emoji codes in a pull request of their own; a stop that a source merely noticed is no source error.

**The plan check — the owner, 2027-01-02:** approved, after an architecture and a QA review and five rounds with the independent reviewer, and #177 merged by the owner ("approved, merged 177. go parallel").

**The lifecycle — the owner, 2027-01-02** ([decisions](decisions.md#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 1, 2, 6 and 9): job P4b stops, since the start and stop of sources and sinks is solved as architecture before anything of it is built; job P6c waits for that design; the sprint closes with its seven merged jobs, and F36 and the three corrections of the stop report move into S4.1b-4 and S4.1b-3; [ADR-0016](../architecture/adr/ADR-0016-lifecycle.md) is accepted. With it `cepio.OpeningSource` is not published (3).

**The close — the owner, 2027-01-02** ([decisions](decisions.md#owner-decisions-2027-01-02--s41b-2s-close), 1): F36 is fixed at its root in S4.1b-4 and nothing is patched before that, also if that is weeks after 2027-01-30. Until then it is known issue S4.1b-2-1, a correctness bug forwarded with the owner's consent. The `Send` that is told nil for a row dropped at a stop, known issue S4.1b-2-2, is a correctness bug too, and is forwarded to S4.1b-3 with the owner's consent (2). The other five known issues of the close are recorded there (3) and were not put to the owner.

## The pull requests

Each is on `main` directly, merged by the owner by rebase; [the plan check, §2](s4-1b-2-plan-check.md#2-the-pull-requests) has the files, the order and who reviews what.

| Pull request | Job | What it holds |
|---|---|---|
| #177 | — | the plan check, the owner's answers, the row in the sprint plan |
| #178 | — | the marker `gate/current-sprint` and this record |
| #179 | P2 | an override that is not UTF-8 is refused, as the same text is in a default (F29) |
| #180 | P3 | a batch id is checked like a value (F2) |
| #181 | P1 | a record that is no event has its own decoder; a replay keeps a table's column whatever it is called (F28, F31) |
| #182 | P5 | an error or a panic of a recording's writer ends the recording, never the process; `Records` stays the count at the cut (F16, F18, F38) |
| #183 | P6a | every `Close` is answered by its own deadline (F1, F37) |
| #184 | P4a | a push under the source's lock; the pump's end closes the source (F15, F35) |
| #185 | P6b | every stop keeps its own deadline; no source starts behind a stop (F17, F22) |
| #186 | — | ADR-0016, the lifecycle, and the owner's nine decisions of 2027-01-02 |
| #187 | — | ADR-0016, corrections from the independent review of its merged text |
| #188 | — | the fix round of the closing reviews |

Not built: P4b (F36) and P6c (F19, F20, F39); see the scope changes.

## Measured results

Each acceptance line of [the plan check, §4](s4-1b-2-plan-check.md#4-acceptance), with its proof on `main`. The numbers are those of the pull requests' texts. The closing architecture review found lines 1, 2, 3, 5, 6 and 9 met by their named tests, line 4's built half proven less by force than planned (finding A1), and line 8 met on the pull requests' word (finding A2).

| Line | What holds | Proof | PR |
|---|---|---|---|
| 1 | a recording replays to the live run's alerts whatever a table's columns are called | `TestReplayKeepsATableColumnNamedTextInvisibles`: live against replay, the alerts and the table after each write, five kinds of column. `TestReaderTableHistoriesEndAsWritten`: all 84 histories of one to three writes; 42 ended with a wrong table before, none now. `TestReaderRefusesTheFlagsNameOutsideAnEvent`, `TestNewDecoderSkipsInvisiblesAttrDeclaredOrNot`, `TestNewRecordDecoderReadsInvisiblesAttrAsAnyOtherName` | #181 |
| 2 | an override and a default are refused and read alike | `TestParseLiteralRefusesMalformedUTF8` (18 texts) and `TestWithParamReadsALiteralAsADefault` (7 through `Deploy`), each text read as a default and as an override, which must agree; 11 and 3 of them fail without the change | #179 |
| 3 | no batch id changes in the evidence or ends a recording | `TestSendAndBatchEndRefuseABatchIDOfMalformedUTF8`, `TestBatchEndRefusesABatchIDPastTheLongestThatFitsARecordingLine`, `TestBatchEndNamesItsFirstFault`, `TestBatchEndQueuesNoRefusedIDWhileTheAppDrains`, and `TestABatchIDIsRecordedExactlyOrRefused`, which reads a recording back and compares every id it took, the longest allowed ones included; six tests fail without the change, as in the pull request | #180 |
| 4, the half of P4a | an event the in-memory source accepted is delivered when `Close` follows, and counted when its pump has ended | `TestEveryPushIsDeliveredOrCounted`: eight pushers against three ways of ending, every event accounted for. `TestAPushOnceOpenHasReturnedReturnsErrClosed`, `TestAPushWaitingWhenThePumpFailsReturnsErrClosed`, `TestAPushTakesTheLockBeforeItLooks`, `TestThePumpDeliversTheEntryOfAPushUnderWay`, `TestPushRefusesAMalformedBatchID`; since the fix round `TestAPushThatItsContextEndedNeverReturnsNil`. The plan's forced test `TestCloseDeliversTheRowOfAPushUnderWay` was not written (finding A1, known issue S4.1b-2-7) | #184, #188 |
| 4, the half of P4b | delivered when a `Close` after `Start`, and then `Stop`, follow | not built: moved to S4.1b-4; known issue S4.1b-2-1 | — |
| 5 | no error and no panic of a recording's writer ends the process, and `Stats` shows it as long as the runtime is open | `TestAWritersFaultEndsItsRecordingAndNothingElse`: nine faults, each in the header, in an event and in the last flush, on all three ways a recording ends. `TestARecordingFailsBeforeItSettles`, `TestRecordsStaysAtTheDrainsCut`, `TestAFailedRecordingKeepsItsFirstCause`. Through the public API `TestAPanicInTheLastFlushOfARecordingIsSurvived` and `TestARecordingWritersErrorWithoutATextIsNamedByItsType`: without the change they end the test process | #182 |
| 6 | every `Close`, `Stop` and `Undeploy` is answered by its own deadline, except an `Undeploy` the engine has already begun | `Close`: `TestCloseGivesUpBehindARemovalTheRouterCannotTake`, `TestASecondCloseGivesUpWhileTheFirstGoesOn`, `TestAFirstCloseGivesUpWhileASecondGoesOn`, `TestACloseWithAnEndedContextReturnsNilOnceAllHasReturned`, `TestACloseThatGivesUpEndsTheContextOfAHeldWrite`; `Undeploy`: `TestUndeployWaitsPastItsDeadlineOnceTheEngineHasTheRemoval`. Behind another stop: `TestEveryStopKeepsItsOwnDeadline`, `TestADrainWaitingForItsTurnIsErrClosedWhenCloseGivesUp`, `TestRunAfterTheRunsAreListedIsRefused`, `TestStopUndeployAndCloseKeepTheirDeadlineBehindAnotherStop`. Each wait is forced and seen before its context ends. Before: a second `Close` took 301 ms for a deadline of 10 ms, a `Stop` behind another 181 ms for 10 ms. The lifecycle tests 30 times at 1 and 4 CPUs under the race detector, in CI on a scratch branch: run `53191358099` (P6a) and run `53267948974` (P6b), both green | #183, #185 |
| 7 | every successful `Stop` gives the same report, with each source's own error and nothing for a source that only noticed the stop | not built: moved with P6c to S4.1b-3; known issue S4.1b-2-3 | — |
| 8 | no function is left 5 % slower (rule 13a) | The decoder's two benchmarks: −1.7 % and −0.3 %, medians of 10 alternating runs (#181). `Send`: not measurably slower in 20 alternating pairs; the largest difference, +3.3 %, is within the noise (#180). `Push` alone against `main`, two full runs: with a buffer of 1024, 44 % faster on one CPU and 11 to 33 % on four; without a buffer 2 to 10 % faster; one case of twenty is slower, four pushers with a batch id on four CPUs, by 1 to 3 % (#184). A recording: the time and the allocations per record do not change, as in the pull request (#182). The benchmarks of `Push` were not in the tree when #184 was measured; they are since #188 | #180 to #182, #184, #188 |
| 9 | the existing tests pass unchanged, but for the calls of changed internal functions; the baselines do not move | every pull request's CI: 16 of 16 checks green on the last commit of each of #177 to #188; the nightly on `eeeba8a9f`, the commit that holds the seven jobs (run `53282133550`), green | all |

## Scope changes

| Date | Change | Who |
|---|---|---|
| 2027-01-02 | F39, a normal stop that reports a source error, found by the plan's architecture review | [the owner](decisions.md#owner-decisions-2027-01-01--the-faults-the-code-review-of-s41b-found), 6 |
| 2027-01-02 | P4b (F36) is not built and moves to S4.1b-4: its notice to a source needed one redesign after another, and the start and stop of sources and sinks is solved as architecture first | [the owner](decisions.md#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 1 and 6 |
| 2027-01-02 | P6c (F19, F20, F39) is not built and moves to S4.1b-3: it waits for the lifecycle's design, which could change the report | [the owner](decisions.md#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 2 and 6 |
| 2027-01-02 | ADR-0016 and the corrections to its text (#186, #187) come in this sprint's days; they change no engine code | [the owner](decisions.md#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 9 |

**Built beyond the plan.** The closing architecture review listed what the code holds and the plan does not name:

- **P6a, three more cases of the same promise,** found by its independent review, all older than the sprint and each with a test that fails without the change. `listApp` in `router_lifecycle.go`: a `Deploy` that overlapped a `Close` that gave up could leave its app in the engine's list for ever; it is refused and leaves nothing. `Close` joins its context's error with every failed removal, where a removal's error was lost when the deadline passed later. `closeApp` treats `ErrRemoved` from `Drain` as nothing to report, where `Close` returned "the app is undeployed" after an `Undeploy` had taken the same app first.
- **P4a, a design other than the plan's.** The independent reviewer found a hang in the first one. The source as built has a field `refused`, a send that is tried before the push waits, two pads of 128 bytes and `doneOnce`, and a push calls nothing of its caller's context under the lock. It is also faster than the code before it (line 8).
- **P4a, a test under other names.** The plan's `TestCloseDeliversTheRowOfAPushUnderWay` is not in the tree. Its work is split over `TestAPushTakesTheLockBeforeItLooks` and `TestThePumpDeliversTheEntryOfAPushUnderWay` (finding A1).

## Findings

The findings of the plan's reviews are in [the plan check, §8](s4-1b-2-plan-check.md#8-where-the-reviews-findings-went).

**Reviews of single jobs.** Each pull request was read, and its tests were seen red without the change and green with it. An independent reviewer reviewed P1, P2, P3 and P5, with no findings; P6a, with three findings, fixed before the merge (a wrong error after a competing `Undeploy`, a removal's error lost at a later deadline, an `Add` listed after the stop) and a flaky test helper; P4a, with one hang, fixed by a new design that is also faster; and P6b, with the verdict to merge.

**The closing reviews** (gate G3), both on 2027-01-02 on the seven merged jobs together (`eeeba8a9f`), neither with a blocker. A1 to A10 are the architecture review's own numbers (it has no 8), Q1 and Q2 the break-it's; the other labels are this record's. Where a review gave no severity, the cell says so.

| # | From | Severity | Finding | Disposition |
|---|---|---|---|---|
| A1 | closing architecture review | should-fix | the plan's forced test of "a push holds the lock until its send is decided" was never written; a fault planted there is caught by one other test, in 3 of its 6 subtests and never without a buffer | forwarded to S4.1b-4: [known issue](../product/known-issues.md) S4.1b-2-7. The test the review named for adoption is red on the real code for another reason (Q2), so there was none to adopt, and on the built design a real `Push` cannot be held under the lock |
| A2 | closing architecture review | should-fix | the benchmark of `Push` that #184 was measured with is not in the tree | fixed (#188): ten benchmarks, which S4.1b-3 and S4.1b-4 measure against |
| A3 | closing architecture review | should-fix | the documents still describe nine jobs, and P6a's three additions and P4a's extra fields and test names are recorded nowhere | fixed: the plan check's §4 in #186, its §7 and this record in the close-out |
| A4 | closing architecture review | later | two public comments: `Close` does not say that it joins errors or that a second `Close` gives up at its own deadline; `Push` says "no later one is accepted" where it means one that begins later | fixed (#188) |
| A5 | closing architecture review | later | four waivers in the recorder's tests name S4.1b as their sprint | fixed (#188) |
| A6 | closing architecture review | not rated | the comment of `runMu` says it is never held over a call out, and `Run` takes the in-flight gate's lock under it | [the backlog](../product/backlog.md) |
| A7 | closing architecture review | not rated | the `Drain` that has the turn does not see the runtime's stop: a `Stop` without a deadline on a source that never returns stays blocked after `Close` has given up | forwarded to S4.1b-3: known issue S4.1b-2-4 |
| A9 | closing architecture review | not rated | the planted defect `G10-21` is anchored wider than before: it now removes the check of the batch id too | [the backlog](../product/backlog.md) |
| A10 | closing architecture review | not rated | older tests force less since a push asks for its context's `Done` before the lock; the new forced tests read goroutine stacks by text | [the backlog](../product/backlog.md) |
| PM2 | closing architecture review, its pre-mortem | not rated | one batch id too long for its stream passes `Push`, is refused at the pump, and ends the whole feed | [the backlog](../product/backlog.md), for the HTTP source's contract in S5.1 |
| Q1 | closing break-it | should-fix, older than the sprint | a recording's writer that ends the recorder's goroutine with `runtime.Goexit` leaves `Stop` and `Close` waiting, and `Stats` shows the recording as healthy | forwarded to S4.1b-3: known issue S4.1b-2-5 |
| Q2 | closing break-it | later | `Push` returned nil for a row it had not queued, when the caller's context had its `Done` closed while its `Err` was still nil | fixed (#188): `Push` returns `context.Canceled`; `TestAPushThatItsContextEndedNeverReturnsNil`, red first |
| Q3 | closing break-it, seen while reading | later | `playback.Recorder.writeLine` ignores the count that `Write` returns | [the backlog](../product/backlog.md) |
| Q4 | closing break-it, seen while reading | not rated | a `Stop` without a deadline does not end at the runtime's abort | the same as A7: known issue S4.1b-2-4 |
| L1 | the architecture review of the lifecycle (2027-01-02), in today's code and older than the sprint | a correctness bug | a `Send` that has passed the gate while a `Stop` runs to its end returns nil for a row that is dropped (`AfterDrain` 1), also when the caller's own context calls `Stop` | forwarded to S4.1b-3 with the owner's consent: known issue S4.1b-2-2 |
| L2 | the same | not rated | a source that cannot get its port is seen only at `Stop` | forwarded to S4.1b-4: known issue S4.1b-2-6 |
| F36 | the code review after S4.1b | a correctness bug | a row accepted by the in-memory source is lost when `Close` and `Stop` follow a `Start` at once | forwarded to S4.1b-4 with the owner's consent ([2027-01-02](decisions.md#owner-decisions-2027-01-02--s41b-2s-close), 1): known issue S4.1b-2-1 |
| F19, F20, F39 | the code review after S4.1b; the plan's architecture review | not rated; no correctness bug, since no alert, output or recording differs | what `Stop` reports: two reports from two successful stops, a real error left out, a source error for a normal stop | forwarded to S4.1b-3 with job P6c: known issue S4.1b-2-3 |

**The closing break-it** attacked all seven jobs and could not break what any of them promised. Attacked: batch ids at the limit of 2,796,159 bytes through `SendRow`, `EndBatch` and the in-memory source, read back byte for byte; 58 column names in 5 table shapes, 235 programs live against replay; 55 texts as a string parameter's default and override, and 68 for int, float and bool; 3,000 rounds of 8 pushers against `Close`, the pump's context and a failing emit, with accepted = emitted + `Dropped` in every round; contexts whose `Done` or `Err` waits; a writer that fails at each of its calls 1 to 8 in 7 ways (126 cases), typed nil writers and a writer that never returns; 60 rounds of 10 lifecycle calls at once on two apps; `Start` against `Stop` and against `Close`, 1,500 rounds each. Not attacked: `SendPayload`, which is not on the facade; two runtimes side by side; the reporting of failed removals, which was read only.

**For the next release's notes.** A deploy with an override that is not UTF-8 is refused (#179). `SendRow` and `EndBatch` refuse a batch id that is not UTF-8, and `EndBatch` one longer than about 2.7 million bytes (#180). A push into an in-memory source whose pump has ended returns `ErrClosed` (#184), and one whose context gave up returns an error (#188). A second `Close` with a short deadline returns its own deadline's error while the first still drains, and a `Close` past its deadline returns its context's error joined with each failed removal: `errors.Is` holds, `==` does not (#183). A source that ignores its context under a `Stop` without a deadline holds every later stop of its app (known issue S4.1b-2-4). `cepio.OpeningSource` and `StopReport.SourcesRunning` are not in this release: neither was built.

## The owner's check

From [the plan check, §4](s4-1b-2-plan-check.md#4-acceptance), as annotated on 2027-01-02:

- *By running:* `go test -v -run 'TestReplayKeepsATableColumnNamedTextInvisibles' ./internal/playback`, which must name the test and pass.
- *By reading:* `api/exports.golden` is unchanged by the sprint; its two planned additions went with P4b and P6c.
- *LAW Δ block read and intended.* The sprint's rule-file changes: `gate/current-sprint` (S4.1b-2); `gate/sprints.json` (the rows S4.1b-2, S4.1b-3 and S4.1b-4, and S4.1b-2 closed); `gate/nets.json` (planted defects anchored again on the changed code, as #180, #181 and #183 list them); `gate/known-issues.json` (S3.3-1-3 forwarded to S4.1b-3, and the seven entries of the close); the ADR folder (ADR-0016, and a note each in ADR-0008 and ADR-0012).

## Done-done

```
Sprint S4.1b-2 — the engine keeps its promises at its edges · routine: full · SP 10 · cap 2 weeks
Entry (G0)   ☑ plan check approved (the owner, 2027-01-02) ☑ dependencies merged: S4.1b closed, #176
             ☑ main green (`6baf2e60f`, and the nightly on the commit before it) ☑ fits the cap ☑ test material: each job writes its own
             ☑ plan check reviewed by the architect and by QA ☑ `gate/current-sprint` set, with this record
Design (G1)  ☑ in the plan check, §3: agreed with the independent reviewer, tried once as a throw-away
Build (G2)   ☑ every job at T2, inside T4 ☑ T4 in CI on every pull request (16 of 16 checks green on the last commit of each of #177 to #188)
             ☑ tests on the real code ☑ every fault's red test committed (each pull request's tests fail without its change)
Review (G3)  ☑ independent review of P1, P4a, P6a and P6b, and of P2, P3 and P5 beside them; P4b and P6c were not built
             ☑ architecture review of the combined diff: drift in the texts and in one test, no blocker (A1 to A10)
             ☑ QA break-it run: nothing broken that a job promised (Q1 to Q4)
             ☑ every finding fixed (#188), forwarded (the owner's consent for F36: decisions, 2027-01-02, S4.1b-2's close, 1) or sent to the backlog
Verify (G4)  ☑ T4 strict-gate / CI exit 0, run complete (#188's checks on its last commit, 16 of 16)
             ☑ owner's check passed (the owner, 2027-01-02: [decisions](decisions.md#owner-decisions-2027-01-02--s41b-3s-plan), 14)
             ☑ every acceptance line of the seven jobs met by its named proof (the table above; line 4's built half with less force, A1);
               line 7 and the other half of line 4 moved with P6c and P4b
Exit (G5)    ☑ every PR of the list, #177 to #188, at most 5 commits each, merged by the owner
             ☑ main CI green on the merge commit — run `53310193136` on `5f94cb141`, the last merge (#188), green;
               the nightly on `eeeba8a9f` (run `53282133550`), which holds the seven jobs, is green
             ☑ sprint record + five-line retro ☑ known issues (S4.1b-2-1 to S4.1b-2-7) ☑ sprint-plan §Status line
             ☑ documents reconciled (the plan check's §4 in #186, its §7 here) ☑ memory updated
             ☑ worktrees removed (the sprint's branches and worktrees are gone)
             ☑ points and duration recorded (10 SP planned; 7 built: P1 1, P2 0.5, P3 0.5, P4a 1, P5 1, P6a 1.5, P6b 1.5; 3 moved with P4b
               and P6c; 2027-01-01 to 2027-01-02)
             ☑ the row closed in gate/sprints.json as in the plan table
```

## Retro

1. **Stopped — a fix that needed one redesign after another was a missing piece of architecture.** P4b's notice to a source was redesigned again and again. The owner stopped it and asked for the architecture first: ADR-0016, and two sprints that build it.
2. **Found — runnable probes from the independent reviewer found faults that reading did not.**
3. **Missed — a test that the plan named was never written,** and nobody noticed until the closing review (finding A1).
4. **Friction — a partial re-run in CI cannot turn the summary job green.** A failed upload on the macOS runner cost two full re-runs.
5. **Proposed for the next sprint, for the owner to accept.** A fix that needs a second redesign stops for an architecture question before a third. Each pull request lists the plan's test names beside the tests it holds, so that a missing one shows at the merge.
