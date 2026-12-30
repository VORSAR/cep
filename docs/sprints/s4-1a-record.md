# S4.1a — sprint record

**Sprint:** S4.1a — the pattern engine's seams and its evidence · **Routine:** the full loop · **Size:** 11 SP as sized against the 2-week cap (5.5 at the opening; 5.5 added by [the owner, 2026-12-30](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design)) · **Branches:** `s4-1/plan`, then one `s4-1a/<job>` per pull request
**What to build, how each item is proven and in what order:** [the plan check](s4-1-plan-check.md), items marked a · **The design:** [s4-1-design.md](s4-1-design.md) · **Process:** [00-sprint-model.md](00-sprint-model.md)

*This record holds the owner's decisions at the gates, measured results, the done-done checklist and the retro. Status stays in code and git.*

---

## Decisions at the gates

**The plan check — the owner, 2026-12-27 and 2026-12-28** ([decisions](decisions.md#owner-decisions-2026-12-27--s41s-plan-check), [decisions](decisions.md#owner-decisions-2026-12-28--s41s-plan-after-an-independent-review)): S4.1 is cut into S4.1a to S4.1d, sequences before missing events; the plan is approved and S4.1a starts, with every job that touches no other job's files run at the same time (13, 14, 16).

**After the blind panel on the design — the owner, 2026-12-30** ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design)): in this sprint, a stream is quiet when its time does not move, a live record dated over an hour ahead is refused, a null test covers its own element only, and the intake's nesting limit leaves room for evidence. In S4.1b, five public numbers, tests that count the work, and an `expect` block that fails on a lost alert. In S4.1d, the shared part of a condition evaluated once. In S5.1, an oversized alert sent again without its evidence.

**G1, the design — the owner, 2026-12-30** ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 9 to 12): approved, after an independent review the owner asked for. With it: the clock of a quiet stream never runs ahead of real time; the validator finds an empty value inside an absence wherever it can turn the result; and how far a record may move the clock ahead is settled before S4.1b starts.

**After the reviews of the combined build — the owner, 2026-12-30** ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 13 to 16): a record moves the clock at most to its own arrival time; the clock ticks once a second by default; the rule for coarse timestamps stays; and the first two are built in this sprint.

**After the reviews of the clock's new rule — the owner, 2026-12-30** ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 20): the alert limit of a plain rule counts from an alert's arrival where its date is later, and this is built here too.

## How it runs

| Step | Jobs, each in its own worktree |
|---|---|
| Opening | the coordinator: the four rows, the marker, this record, the not-built entries |
| Together | the writer's move · the new interface methods and `text_invisibles` · E-IDLE-001 for every pattern rule · the reference's corrections · the blind panel on the design (breaker, challenger, architect) |
| Then | the emission stage and the key per input (after the interfaces, which share a file) · the design after the panel (**G1**) |
| Added on 2026-12-30 | the clock's quiet rule · the refusal of a record dated too far ahead · the null check per element · the intake's nesting limit |
| After G1 | together: `AppendCapture`, then `chain` · the limit on a quiet stream's clock, in the open pull request of the quiet rule · the empty value wherever it can turn the result |
| After the reviews | the default tick · the clock limited to a record's arrival: the Go rule, the reference and the texts apart, then one pull request, with three reviewers on it · what they found: the alert limit counted from arrival. Then the close-out |

## Measured results

Each acceptance line of [the plan check, §7.1](s4-1-plan-check.md#71-acceptance) that is this sprint's, with its proof on `main`:

| Line | What holds | Proof | PR |
|---|---|---|---|
| 9 | a pattern rule without `idle after` on a stream it reads is refused; a plain rule is not | `operands_test.go`'s rows `pattern_without_absence` (red first) and `one_step_pattern`, `testdata/e-idle-001-pattern-no-absence.cep` | #124 |
| 10 | the writer's move changes no byte and no error; an alert's evidence has its exact text | `internal/event/encode_test.go`, `internal/expr/chain_test.go` | #126, #135 |
| 11 | the reference gives what the design derives | 20 new checks in `test_semantics.py` for matches in progress, `once` and one-step patterns; three corrections in `executor.py` | #125 |
| 20 | a stream that only repeats a timestamp, or gets late records, goes quiet | `TestStreamRegistryRecordsThatMoveNoTimeDoNotHoldOffTheQuietFloor`, the reference model, two checks "2.1 · quiet" | #129 |
| 21 | one live event dated a year ahead is refused; the ten after it are on time; the replay counts the same | `TestARowDatedAYearAheadIsRejectedLiveAndInTheReplay`, `TestOneEventDatedAYearAheadLeavesTheEventsAfterItOnTime` | #128 |
| 22 | a null test on one element does not cover another of the same stream | `TestNullTestHandlesTheAttributeOfOneElement` | #131 |
| 23 | the deepest payload the intake accepts gives an alert both readers read | `TestAnAlertHoldingTheDeepestAcceptedEventReadsBack` | #132 |
| 27 | a quiet stream's own floor is never past real time less the delay; a reply on time cancels | `TestStreamRegistryARecordDatedAheadNeverRunsTheQuietFloorAheadOfRealTime`, `TestRuleClockAReplyCancelsItsTimerDespiteARecordDatedAhead`, a check "2.1 · quiet" | #129 |
| — (owner, 13) | an event that arrives within `d` of its own time is never late, whatever dates other events carry; the drain still passes the largest date | `TestStreamRegistryAnEventInsideItsBoundIsNeverLate`, `TestRuleClockReleasesAnEventOnTimeDespiteAnotherDatedAhead`, `TestStreamRegistryDrainPassesAnEventDatedAhead`, `TestLiveEqualsReplay` with dates ahead, two checks "2.1 · wrong date" | #140 |
| — (owner, 14) | an engine with the default settings ticks once a second, a negative value turns ticks off | `TestAnAppTicksWithTheDefaultConfig`, `TestTickEveryDefaultsToOneSecondAndNegativeIsNone` | #139 |
| — (owner, 20) | one record dated ahead does not silence a plain rule's alerts: 11 alerts in the hour, as without it; the alert keeps its own date | `TestRateLimitCountsAnEventAtItsDateOrItsArrivalWhicheverIsEarlier` (live and its replay), `TestTheRateLimitCountsWithTheTimeItIsGivenNotTheOutputsDate`, `TestLiveEqualsReplay`, which requires that an arrival decided, two checks "8 · wrong date" | #141 |
| 28 | a value that can be null inside an absence is refused wherever it can turn the result | `TestNullableOperandInAnAbsenceIsRefused`, `TestNullableYesNoInAnAbsenceIsRefused`, `TestHandledNullInAnAbsenceIsAccepted` | #134 |

The reference has 77 checks, 50 before the sprint.

**Speed.** The event writer, shared now by recordings, sinks and evidence: a small event 80.2 → 83.1 ns (+3.6 %, under rule 13a's 5 %), recording one 158.8 → 158.1 ns, allocations unchanged (medians of 10 alternating runs). The first version of the shared pieces was 7 % slower; `2c4102d56` passes them an event's parts and not the event.

**The combined build** (the seven open branches together, before their merges): `go build` and `go test ./...` exit 0, the 73 checks pass.

## Scope changes

| Date | Change | Points | Who |
|---|---|---|---|
| 2026-12-30 | four correctness fixes the panel led to: the clock's quiet rule (1), the refusal of a live record dated more than an hour ahead (1), the null check per element (0.5), the intake's nesting limit (0.25) | +2.75 | [the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 1, 2, 5 and 8 |
| 2026-12-30 | the limit on a quiet stream's clock (0.25); an empty value inside an absence found wherever it can turn the result (0.75) | +1 | [the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 9 and 10 |
| 2026-12-30 | a record moves the clock at most to its own arrival (1); one tick a second by default (0.25) | +1.25 | [the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 13, 14 and 16 |
| 2026-12-30 | the alert limit of a plain rule counts from an alert's arrival where its date is later | +0.5 | [the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 20 |

## Findings

The blind panel's findings on the design (29 lines, some raised by two reviewers), each with where it went: [the design note](s4-1-design.md#what-the-blind-panel-changed). None is a blocker. A further review before G1, asked for by the owner, read what the panel had changed: no blocker, and its corrections are in the same section of the note.

| # | From | Severity | Finding | Disposition |
|---|---|---|---|---|
| A1 | architecture review | should-fix | with both the bound and `idle after` shorter than the step of a source's timestamps, the new quiet rule makes good events late: 20 of 60 in the reviewer's run, none with the clock before the sprint; the texts spoke of "much older" records only | the texts say it, a clock test holds the boundary (#136); the rule stays ([the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 15) |
| A2 | architecture review | later | the fix line of the null errors gives a text as the fallback; for a yes/no it leads to a type error | fixed, in E-NULL-001 to E-NULL-003 (#136) |
| A3 | architecture review | later | the refusal of an event dated too far ahead, and the nesting limit, are in no architecture document | fixed: ADR-0004 and the walkthrough (#136) |
| Q1 | break-it | later now, a missed detection from S4.1b on | with the engine's default settings there is no clock tick, so `idle after` does nothing live: a quiet stream's last event waits for ever, and nothing says so | one tick a second by default ([the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 14; #139) |
| Q2 | break-it | later | the message for a bare `text_invisibles` in a pattern's `select` names nothing to write instead | fixed (#137) |
| Q3 | break-it | later | a stream that declares `text_invisibles` optional gets a second, wrong finding inside an absence | fixed (#137) |
| C1 | architecture and break-it, on the clock's rule | should-fix | `output first every D` on a plain rule counts from an alert's own date, so one record dated ahead silences the rule until that date: 3 alerts in the hour instead of 11. It was so before the sprint; the lost alerts now count as suppressed and not as late | fixed: the limit counts from arrival ([the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 20; #141) |
| C2 | architecture, on the clock's rule | should-fix | texts that still took the watermark from the largest event time, or did not say what a record dated ahead means for a plain rule, at `Stop` and in a log without arrivals | fixed (#140; the design's in #138) |
| C3 | break-it, on the clock's rule | later | two planted faults no test caught: a drain that wraps at the largest `int64`, and an early stamp judged by its event's date | a test each (#140) |
| C4 | break-it, on the clock's rule | later | a stream that has sent nothing yet runs on the engine's clock alone; if that clock is fast and is then set right, its records are late until real time has caught up. The same before the sprint | [the note](s4-1-clock-ahead.md) says it; nothing else to build, since the engine cannot know which clock is right |
| L1 | break-it, on the alert limit | later | two planted faults no committed test caught: a failed output that moves the limit, and the raw reading of a clock that was set back | a case each (#141) |

**The architecture review** (the combined diff, with a pattern body written in a scratch copy against this sprint's interfaces) found no blocker: the interfaces carry the body the design describes, and 300 random runs, live against replay, gave equal alerts and counters. **The break-it** found no blocker and no should-fix: 25,000 random live runs against a model written from SEMANTICS §2.1, 40,000 absence conditions against their real evaluation with none missed, 30,000 captured events read back, 7,000 programs of plain rules against the engine before the sprint with equal outputs, and 66 planted faults of which 62 were caught; the other four change no result.

**Three blind reviews of the clock's new rule** (#140) found no blocker. The clock against a model with unbounded integers: 20.4 million random events, 6.4 million of them on time behind a date ahead, none wrongly late. Go against the Python reference: 33,000 random logs, no difference. Live against replay: about 21,000 random runs, equal outputs and counters. The event path's speed is unchanged within the noise (730 to 722 ns on one shard, medians of 8 alternating runs).

**A break-it of the alert limit** (#141), written from the rule by someone who had not seen the code, found no fault: 38,000 random programs with 1.7 million inputs, live, recorded and hand-written, give the model's outputs and counters. Of 22 planted faults it catches 21, and the last can change no output. Two of them passed the pull request's own tests, a failed output that moves the limit and the reading of a clock that was set back; both have a case now. Speed: a plain rule's body 2 to 4 % faster, the send path on one shard +2.0 % (medians of 8 and 20 alternating runs), within the noise.

**Known, and left as they are:** an optional attribute that is the rule's own partition key is reported inside an absence, although an event without it never reaches the rule. `abs(v) is not null and abs(v) == 1` is refused, since only a test of the attribute itself counts. Both refuse a rule that would be right; neither lets a wrong one through.

**Survey findings:** none taken here. The plan puts the slice of S4.1 in S4.1d ([§7.4](s4-1-plan-check.md#74-survey-findings-taken)), so all 106 are still on [the list](s1-1c-13-findings.md#still-to-do-the-list-the-s4x-sprints-pick-from).

## Done-done

```
Sprint S4.1a — the pattern engine's seams and its evidence · routine: full · SP 11 · cap 2 weeks
Entry (G0)   ☑ card complete and approved (the plan check; owner, 2026-12-28, 16)
             ☑ dependencies merged, main green (S1.1c-16, #120) ☑ fits the cap, lanes ≤ 8 days
             ☑ plan check reviewed (architect and QA, drafts 2 and 3; an independent review of draft 4) and answered by the owner
             ☑ test material exists, or making it is an item ☑ `gate/current-sprint` set, the opening pull request
Design (G1)  ☑ architecture + the-fool findings resolved ☑ QA testability findings resolved
             ☑ owner decisions recorded ☑ ADRs written for lasting decisions (ADR-0004, ADR-0011 and ADR-0013 annotated)
Build (G2)   ☑ every lane at T2 ☑ T3 combine-check exit 0 (T4 in CI holds it: 16 of 16 jobs on every pull request)
             ☑ conformance cases for every construct shipped or changed — n/a (no pattern runs yet; the refusals are in `internal/validate/testdata`)
             ☑ tests on the real code ☑ every breaker's red test committed (Q2 and Q3; A1's boundary test)
Review (G3)  ☑ architecture review of the combined diff: no drift
             ☑ QA break-it run ☑ every finding fixed, or decided by the owner (15); no blocker
Verify (G4)  ☑ T4 strict-gate / CI exit 0, run complete ☐ owner's check: the LAW Δ block of this record's pull request
             ☑ every acceptance line met by its named proof (the table above)
Exit (G5)    ☐ every PR of the plan check's list, ≤ 100 commits each, merged by the owner (#121, #123 to #126, #128 to #135; #136, #137, #139, #140, #141 and #138 with the close)
             ☐ main CI green on the merge commit (the owner reports it)
             ☑ sprint record + five-line retro ☑ known issues (none) ☑ sprint-plan §Status line
             ☑ documents reconciled (plan + reasons only) ☑ memory updated
             ☐ worktrees removed (the last ones after the merges) ☑ points and duration recorded (11 SP; 2026-12-27 to 2026-12-30)
             ☑ the row closed in gate/sprints.json as in the plan table
```

## Retro

1. **Worked — small pull requests from the first day.** Nineteen build pull requests (#122 to #137, #139, #140 and #141), fifteen of them under 500 added lines.
2. **Worked — a second, independent review of the design before G1.** It corrected the design's counts, its sentences for the semantics and its part on capacity before any matching code exists.
3. **Missed — two pull requests never reached `main`.** #122 and #127 were based on other branches, and were merged after those had merged. Their commits came back with #130 and #133.
4. **Friction — the sprint grew from 5.5 to 11 points** by nine correctness fixes in the clock, the intake, the alert limit and the validator that the reviews led to. Each was the owner's choice, but none was foreseen at the plan check.
5. **Change next sprint.** Every pull request is based on `main`, and after each merge `git cherry` must show nothing missing from it.
