# S4.1b — sprint record

**Sprint:** S4.1b — sequences: the kill switch fires in playback · **Routine:** the full loop · **Size:** 13 SP as sized against the 2-week cap · **Branches:** one `s4-1b/<job>` per pull request
**What to build, how each item is proven and in what order:** [the plan check](s4-1b-plan-check.md) · **The design:** [s4-1-design.md](s4-1-design.md) · **Process:** [00-sprint-model.md](00-sprint-model.md)

*This record holds the owner's decisions at the gates, measured results, the done-done checklist and the retro. Status stays in code and git.*

---

## What the sprint builds

A rule that names one event after another, `every read = … -> egress = … within 5 min`, deploys, matches and alerts, in a replay and live. Examples 01, the agent kill switch, and 08, the session flow, are the two shipped rules that run from here on. With it: the refusal of a condition or a `chain` that reads a step out of its order, three public counters, an `expect` block that fails when an alert could not be made, and the language texts (SPEC revisions 16 to 19). A group (`and` between steps) and a timed absence (`and not … for`) stay refused by name: the absence is S4.1c's, the group S4.2's.

## Decisions at the gates

**The plan check — the owner, 2026-12-30** ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 21 to 24): approved after two blind reviews. The tests that count the matcher's work move to S4.1c, `UnfiredTimers` counts only alerts that were still waiting for time, and the sprint starts once #138, #140 and #141 are merged. What S4.1b and S4.1c each build was settled the same day (17 to 19), and the design was approved in S4.1a (12).

**During the build — the owner, 2026-12-30:** one agent works on the survey findings beside the jobs (25), and a lost alert fails the `expect` block of every rule, a plain one too (26).

**After the break-it — the owner, 2026-12-30** ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 27 to 29): a record gets its arrival time when the program hands it in; for one very busy agent a warning is enough until S4.1d; a rule nested more than 100 levels deep is refused.

**From the building of those — the owner, 2026-12-31** ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 30 to 32): an expression with more than 1,000 parts is refused; where the rename proof refuses for a limit of the tool, an exact put-back counts as the proof; alerts lost behind a webhook that hangs are documented now and S5.1 fixes the cause.

**The merges — the owner, 2026-12-31** ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 33): the coordinator merges the rest of this sprint's pull requests, each once its checks are green.

## The pull requests

Each is on `main` directly; [the plan check, §2](s4-1b-plan-check.md#2-the-pull-requests) has what each one tests and which waits for which.

| Pull request | Job | What it holds |
|---|---|---|
| #142, #154 | — | the plan check; the plan as built, and decisions 25 to 32 |
| #143 | b6 | examples 01 and 08 in their final form, and the baseline's block key for a rule over several streams |
| #144 | b1 | a live run and its replay compared on every counter; three new counters; the verdict of an `expect` block on a lost alert |
| #145 | b2 | the skeleton of `internal/pattern` |
| #146 | b5 | generated logs of sequences, with the reference's results |
| #147 | b3 | E-PAT-007, E-PAT-008 and the language texts |
| #148, #152 | b7, b8 | the registry of pattern cases, 36 rows and 30 |
| #149 | b4 | three functions lifted out of the plain rule's body |
| #150, #157 | b9, b10 | the matcher; its counters, and the events it lets go of |
| #151 | b11 | the plan's pattern body, behind the refusal |
| #155, #159 | b12 | what `UnfiredTimers` counts; the matcher, the body and the partitions tested together |
| #168 | b16 | a record's arrival is the moment it is handed in |
| #167 | b17 | a rule nested more than 100 levels deep is refused |
| #162 | b13 | sequences on, the documents a user reads, this record and the marker |
| #163, #164 | b14a, b14b | live runs against their replays, `Stop` and the first alert through the public API; the generated logs compared, order, table copies, the limits of the evidence |
| #174 | b18 | an expression with more than 1,000 parts is refused |
| #175 | b15 | what the closing reviews found, the survey's list, the close-out |
| #153, #156, #158, #160, #161, #165, #166, #169 to #173 | — | 59 survey findings in twelve batches, beside the jobs; #176, the thirteenth, was merged by the owner after the close, on 2026-12-31 |

## Measured results

Each acceptance line of [the plan check, §3](s4-1b-plan-check.md#3-acceptance), with its proof on `main`. The closing test review ran every test named here and planted 21 usable faults over most lines; each one turned a test red.

| Line | What holds | Proof | PR |
|---|---|---|---|
| 1 | the kill switch alerts on its fire path, stays silent on the near misses, and its alert is out before the engine stops | `TestCorpus/01-agent-kill-switch.cep` (four `expect` blocks), `TestKillSwitchAlertsBeforeStop`, the row `notbuilt` | #162, #163 |
| 2 | example 08 alerts once, for the right session | `TestCorpus/08-session-flow.cep` | #162 |
| 2a | 66 hand-derived cases give the exact alerts, evidence and every counter | `TestPatternCases`, `TestPatternCaseControls` (14), `TestPatternCaseComparer` (81) | #148, #152, #162 |
| 5 | the clock's timers equal those the state implies after every call, a pending discard included | `TestPatternTimerAgreement` | #159 |
| 6 | the engine equals the reference on four generated runs | `TestOracleSequencesMatch`; the generator catches the 15 faults it plants in the reference | #146, #164 |
| 7 | live on 1 and on 4 shards equals the replay, with records dated ahead too | `TestLiveEqualsReplayOnPatterns`, `TestLiveEqualsReplayOnRecordsDatedAhead`, `TestPatternLiveStop` | #144, #163 |
| 12 | start order, timers, `once`, events let go of, a lost discard | `TestPatternLiveOrder`, `TestPatternDerivedTimers`, `TestPatternOnceState`, `TestPatternCaptureLifetime`, `TestPatternLostDiscardPanics` | #150, #157 |
| 13 | a failed condition, a failed alert or a panic costs one match, or one key | `TestPatternFailureIsolation`, `TestPatternPanicReset`, `TestPatternOutput`, the cases R2, R4, R6 and X5, `api/exports.golden` | #144, #151, #159, #162 |
| 14 | the rule's copies on two shards share nothing; what cannot run is refused by name | `TestPatternBodyIsolation`, `TestPatternBuild` | #151, #159 |
| 15 | keys alert in the order of their last events; tables are read as they were at the arrival | `TestPatternKeyOrder`, `TestPatternSnapshotAtCompletion` | #164 |
| 18 | a send without `hasSendGrant` is refused and counted, never taken for false | `TestPatternMissingGrantIsRejected` | #164 |
| 19 | the evidence is whole at the deepest accepted event and at two events of 9 MiB | `TestPatternEvidenceBounds` | #164 |
| 24, its first half | an alert that could not be made fails its `expect` block; `FailedOutputs`, `MatchesHigh` and `MatchesSkipped` are right, live too | `TestExpectFailedOutput`, `TestPatternNumbers`, `TestRuleStatsSumEachBodysCountedStats`, `TestRouterStatsSumsEveryShardsPart`, `TestStatsAreKeyedByName` | #144, #157, #163 |
| 29 | E-PAT-007 and E-PAT-008 come at the right place with the right text | `TestPatternScopeAndIdle` (36 cases) and their counter programs | #147 |
| — (owner, 22) | `UnfiredTimers` counts only alerts that were still waiting for time | `TestPendingLeavesOutDiscards` | #155 |
| — (owner, 27) | a record's arrival is the moment it is handed in; the kill switch alerts although its webhook hung for longer than the stream is out of order | `TestKillSwitchAlertsAfterItsWebhookHangs`, `TestTicksGoOnWhateverAppsThereAre` | #168, #163 |
| — (owner, 29 and 30) | a rule nested too deep, or with too many parts, is refused with line and column, and a rule already running goes on | `TestARuleNestedTooDeepIsRefusedAndARunningRuleGoesOn`, `TestAConditionOfTooManyPartsIsRefusedAndARunningRuleGoesOn` | #167, #174 |

**Speed.** With 100 matches open for one key, 1,000 starts and 1,000 expiries moved 200,700 list entries before #157 and move 999 since. An event that no step takes allocates nothing. Parsing the examples took 4.33 ms before the limit on an expression's parts and 4.37 ms with it (+1 %, within the noise; medians of five alternating runs).

## Scope changes

| Date | Change | Who |
|---|---|---|
| 2026-12-30 | an agent for the survey findings, on top of the points | [the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 25 |
| 2026-12-30 | the verdict on a lost alert holds for every rule, not only for one with a sequence | [the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 26 |
| 2026-12-30 | the arrival stamped at the hand-in (b16) and the limit of 100 levels (b17), each a pull request of its own | [the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 27 and 29 |
| 2026-12-31 | the limit of 1,000 parts (b18) | [the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 30 |

## Findings

**The blind break-it** (2026-12-30, two reviewers, on the sequences switched on, before they were merged) found no wrong and no missing alert of the matcher: 230,000 random logs against an independent reading of the rules, 20,366 `expect` blocks, 3,300 live runs against their replays. What it found lies around the matcher:

| # | From | Severity | Finding | Disposition |
|---|---|---|---|---|
| B1 | break-it | blocker | after the engine is held up for longer than a stream is out of order, records that came on time count as late, and their alert is lost | fixed: the arrival is stamped at the hand-in ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 27; #168) |
| B2 | break-it | blocker, known since the plan | one agent's 45,000 reads at once stall every agent for about 20 s, and alerts of others are lost | a warning in the README; the limit is S4.1d's ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 28) |
| B3 | break-it | blocker, older than the sprint | a rule file with about 70,000 brackets inside each other ends the process | fixed: at most 100 levels ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 29; #167) |
| B4 | the job that fixed B3 | blocker, older than the sprint | a condition of 300,000 parts ends the process in the same way | fixed: at most 1,000 parts ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 30; #174) |
| B5 | break-it | should-fix | README and comments said that sequences are not built, and did not say that a restart forgets a half-finished match, that a stopped app keeps its events, or that the kill switch needs rows in its table | fixed (#162) |
| B6 | break-it | later | `Stats` while a sink blocks; the memory of table copies and finished keys; a refusal without line and column; a failed block that does not name the parameters set from outside; a quiet block whose record was late | [the backlog](../product/backlog.md) |
| B7 | break-it | later | the null warning E-NULL-002 fires although null is handled | rejected: with `is not null and`, `is null or` and `coalesce` it does not fire |
| R1 | blind review of B1's fix | blocker | after the hold-up the engine's own clock called a source silent whose records still waited: 57 of 180 lost, none before | fixed before the merge: the next tick comes one interval after the last was handled (#168); a second blind check lost nothing in 820 runs |
| R2 | the same | known | with several sources on one stream, or one goroutine that feeds two streams, alerts can still be lost behind a sink that hangs | documented (#174); S5.1 cures the cause ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 32) |
| A1 | closing architecture review | should-fix | the contract of a source does not say when a row arrives | fixed: `Emitter`, `SendRow`, ADR-0008 (#175) |
| A2 | closing architecture review | should-fix | the architecture overview lists sequences as not built, and leaves out `internal/pattern` | fixed (#175) |
| A3 | closing architecture review | should-fix | ADR-0013 differs from the matcher in four places; the code is right in each | annotated (#175) |
| A4 | closing architecture review | later | the two limits stand in the parser alone, so a model made by the Go builder would pass them | nothing can reach it today; ADR-0003 and [the backlog](../product/backlog.md) say it, for S6.1 |
| Q1 | closing test review | should-fix | an expression of 300,000 parts is refused only after 1.2 GB and 3 s | forwarded to [the backlog](../product/backlog.md): a limit on the size of the text cures it and the valid giants too, and is the owner's to set |
| Q2 | closing test review | later | a test of the literal's parser takes 39 s under the race detector | rejected: it runs once for a pull request, far inside its row's limit, and its five cases stay |

**The closing architecture review** read the combined sprint: 1,000,000 random logs against a model of its own (2.1 million alerts, 460,000 planted panics) with equal alerts, open matches, keys and counters, 11,790 programs built to get past the limits with none that did, and 150,076 of 150,076 alerts in live runs under load. **The closing test review** compared 4,400 generated programs near the limits with a count of its own, none wrong, and repeated 428,546 token sequences on a small stack without an overflow. Of its 23 planted faults, 21 were usable, and the tests caught all 21.

**Reviews of single jobs.** Eleven of the jobs (b1 to b3, b5 to b11 and b16) had a blind review of their own before their pull request was merged; what they found was fixed there.

**Survey findings:** 60 fixed, one in b1 and 59 in twelve pull requests beside the jobs; 46 are left on [the list](s1-1c-13-findings.md#still-to-do-the-list-the-s4x-sprints-pick-from). A thirteenth pull request (#176), merged the same day after the close, fixed three more and a part of a fourth: 43 are left.

**For S4.1c:** `pattern.New` refuses a program with an absence by a panic, which goes when absences are built. **For the next release's notes:** an `expect` block now fails when a record made an alert impossible, so a test that passed can turn red (26); a record's arrival is the moment it is handed in (27); a rule file nested more than 100 levels deep, or with an expression of more than 1,000 parts, is refused (29, 30); `UnfiredTimers` counts less than before (22).

## Done-done

```
Sprint S4.1b — sequences: the kill switch fires in playback · routine: full · SP 13 · cap 2 weeks
Entry (G0)   ☑ plan check approved (the owner, 2026-12-30, 24) ☑ dependencies merged: S4.1a closed, #138, #140 and #141
             ☑ main green (the nightly of 2026-12-30) ☑ fits the cap ☑ test material: making it was b5 to b8
             ☑ plan check reviewed by the architect and by QA ☑ `gate/current-sprint` set, with this record
Design (G1)  ☑ approved in S4.1a (the owner, 2026-12-30, 12)
Build (G2)   ☑ every job at T2 ☑ T4 in CI on every pull request
             ☑ conformance cases for every construct shipped or changed (the corpus, the 66 cases, the counter programs)
             ☑ tests on the real code ☑ every breaker's red test committed
Review (G3)  ☑ architecture review of the combined diff: no drift in the code, the texts corrected (A1 to A3)
             ☑ QA break-it run ☑ every finding fixed, forwarded (the owner's word for the blockers: 28 and 32) or rejected with reason
Verify (G4)  ☑ T4 strict-gate / CI exit 0, run complete ☐ owner's check: the LAW Δ blocks of the pull requests the coordinator merged
             ☑ every acceptance line met by its named proof (the table above)
Exit (G5)    ☑ every PR of the plan check's list, ≤ 100 commits each; #142 to #149, #153 to #156, #158, #160, #161, #165, #166 and
               #168 to #173 merged by the owner, the other eleven by the coordinator on the owner's word (33)
             ☑ main CI green on the merge commit (`6baf2e60f`), and a nightly run, 23 of 23 jobs, on the commit before the close-out, which changed texts only
             ☑ sprint record + five-line retro ☑ known issues (none new; the rest is in the backlog) ☑ sprint-plan §Status line
             ☑ documents reconciled (plan + reasons only) ☑ memory updated
             ☑ worktrees removed ☑ points and duration recorded (13 SP as sized; b16, b17, b18 and the survey findings on top; 2026-12-30 to 2026-12-31)
             ☑ the row closed in gate/sprints.json as in the plan table
```

## Retro

1. **Worked — the evidence came before the engine.** The reference's logs and 66 cases derived by hand stood before the first sequence ran. The break-it's 230,000 random logs then found no wrong and no missing alert in the matcher.
2. **Worked — every pattern stayed refused until all of it was in and attacked.** The faults that lose alerts were found and cured, or decided on by the owner, before a user could meet one.
3. **Missed — four ways in which something around the matcher loses alerts or ends the process,** all but one older than the sprint. The one-by-one search found brackets first, then long chains, then the memory a long chain takes.
4. **Friction — a stack of pull requests that wait for each other.** Each merge changed the base of the next, so each needed a rebase and a full CI run of its own; two pull requests on one commit showed each other's cancelled run as a failure.
5. **Change next sprint.** When one crash or one lost alert of a kind is found, the same job looks for all others of its kind. And each job's brief names the decision records and overview lines that its change makes untrue, so that they change with the code and not at the close.
