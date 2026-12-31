# S4.1b — plan check (2026-12-30; after two blind reviews; approved by the owner the same day)

*How S4.1b is built: the pull requests, their tests and pins, and the first jobs in full. It takes the place of what [the plan check of S4.1](s4-1-plan-check.md) says about S4.1b; [§6](#6-what-this-replaces-in-the-plan-check) lists each place. "Plan check" below is that file, "design" is [s4-1-design.md](s4-1-design.md), and a bare § is a section of this file. Line numbers are of `b053cc330`, `main` with #141 merged. Text marked **(inferred)** was reasoned and not checked against code or run. Two blind reviews, architecture and QA, are worked in; [§8](#8-where-the-reviews-findings-went) says where each finding went.*

```
Sprint S4.1b — Sequences: the kill switch fires in playback · routine: full · SP 13.0 · cap 13 points and 2 weeks
Entry (G0)   ☑ approved (the owner, 2026-12-30, 24) ☑ dependencies merged: S4.1a closed, #138, #140 and #141 on `main` ☐ main green (the owner reports it)
             ☑ fits the cap ☑ test material: making it is b5 to b8 ☑ plan check reviewed by the architect and by QA (§8)
             ☐ `gate/current-sprint`: S4.1b with b13, the pull request that switches sequences on, and the sprint's record with it
```

The SPEC is at revision 15 when the sprint starts. S4.1b's texts make it revision 16.

## 1. Scope

The owner's answers of 2026-12-30 ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design)) that shape this sprint: 6 (a lost output fails an `expect` block), 17 (what moved), 18 (the names), 19 (up to eight agents, as files allow), 21 (the counting tests go to S4.1c), 22 (what `UnfiredTimers` counts), 23 (one survey finding), 24 (the start), 25 (an agent for the survey findings, beside the jobs and on top of the points), 27 to 29 (what the break-it found).

| Item of the plan check's §0 | What S4.1b builds | Before the reviews | Now | What changed |
|---|---|---|---|---|
| 1 | the core for sequences: start, advance, complete on the event, skip, `every`, `once`, `within`, counters, `Walk`, head index | 3.0 | 3.0 | |
| 3c | plan wiring: the lift, the pattern body, the refusal narrowed | 1.5 | 1.6 | the body called with a hand-made match (0.1) |
| 3d | E-PAT-007 and E-PAT-008 | 0.75 | 0.75 | |
| new | six sentences of the design (part 2 §12, all but number 5), and the texts tied to 01's old form | 0.25 | 0.25 | |
| new | the counters `FailedOutputs`, `MatchesHigh`, `MatchesSkipped` | 0.5 | 0.5 | |
| new | an `expect` block fails when an output could not be made | 0.25 | 0.25 | |
| new | counting tests at 100 open matches | 0.5 | — | to S4.1c (21) |
| 5a | 01 and 08's expects, the registry (66 rows), its pins and controls, the block key | 2.25 | 2.5 | the comparer's own proof, two counters by hand for 44 more rows, the table of hand against reference (0.25) |
| 5b | state, failure, order and table-copy tests | 1.25 | 1.35 | the 66 rows run once before the switch, `Pending` with its test (0.1) |
| 5d | the evidence limits | 0.25 | 0.25 | |
| 6a | live = replay with patterns, a live `Stop`, the first alert through the public API | 0.75 | 1.0 | the recording with records dated ahead, the generator's dates, the root test (0.25) |
| 6b | generated sequence logs and their comparison | 0.5 | 0.75 | the generator proves its own logs against planted faults; the balance of starts (0.25) |
| 7 | keys of several parts over two streams | 0.25 | 0.25 | |
| 11 | gate material | 0.5 | 0.55 | one more proof driver (0.05) |
| | **Sum** | **12.5** | **13.0** | the reviews +1.0, the counting tests −0.5 |

The other tests that the reviews name (`TestPatternNumbers`, a panic in an output, the planted discards, times near the largest timestamp, a failed output in a live run) are in the design's part 5 already. The sizes of items 1 and 5b were made from it, so they add nothing.

**Moved to S4.1c** (6 → 7.75 points): events waiting, how far the clock is behind, time since a source last sent; example 12 with its four corpus pins (17); the counting tests, `TestPatternVisitsPerEvent` and `TestPatternCompactsOnce` (21). **Two registry rows follow example 12:** K17 and K18 run on it. S4.1b has 66 rows, S4.1c 95; the total stays 161.

So S4.1b does not touch `internal/runtime/ingest.go`, `internal/runtime/messages.go` or the counting in `partition.onEvent`, and net `G2-94` stays where it is.

## 2. The pull requests

Each is on `main` directly, never on another branch. Every pattern rule stays refused until b13, so nothing half-built can run. The numbers b1 to b15 replace 10 to 16 of the plan check's §1; S4.1c keeps 17 to 19.

| # | Pull request | Points | Waits for | Added lines, about (inferred) |
|---|---|---|---|---|
| **b1** | live = replay compares every counter; three counters that read 0; the `expect` verdict | 0.75 | — | 350 |
| **b2** | the skeleton of `internal/pattern`, the alias, the race row | 0.25 | — | 300 |
| **b3** | E-PAT-007, E-PAT-008, and all language texts (revision 16) | 1.0 | merges after b1 and b6, so that the texts on `expect` and on example 01 are true | 450 |
| **b4** | the lift in `internal/plan/body.go` | 0.25 | — | 80 |
| **b5** | generated sequence logs (fixtures only) | 0.5 | — | 350, and data files |
| **b6** | examples 01 and 08, their goldens, the block key, the texts that quote 01 | 0.5 | — | 300 |
| **b7** | the registry: types, runner, comparer, pins, the 36 `plan/` rows | 1.25 | written at once; merges after b1, whose three fields of `Counts` and `RuleStats` it reads | 700 |
| **b8** | the registry: 24 `examples/` rows and 6 `restart/` rows | 0.75 | b6, b7 | 500 |
| **b9** | the core's rules, `Timers`, `Walk` | 1.75 | b2 | 600 |
| **b10** | the core's counters, head index, compaction, captures cleared | 1.0 | b9 | 450 |
| **b11** | plan's pattern body, behind the refusal | 1.1 | b1, b2, b4 | 550 |
| **b12** | tests of core, body and partition together; the 66 rows run once in a scratch clone | 1.1 | b8, b10, b11 | 550 |
| **b13** | **sequences on** | 0.8 | b1 to b12 | 350, and two baselines |
| **b14a** | live = replay with patterns, live `Stop`, the first alert through the public API | 1.0 | merges after b13 | 600 |
| **b14b** | the generated logs compared, progress, order, table copy, evidence limits | 1.0 | merges after b13 | 500 |
| **b16** | *from the break-it (27):* a record's arrival is the moment it is handed in; SPEC rev 17 | in the growth | merges after b3, before b13 | 250 |
| **b17** | *from the break-it (29):* a rule nested more than 100 levels deep is refused; SPEC rev 18 | in the growth | merges after b16, before b13 | 200 |
| **b18** | *from b17 (30):* an expression with more than 1,000 parts is refused; the README on a sink that hangs (32); SPEC rev 19 | in the growth | merges after b14b | 250 |
| **b15** | what is left of the break-it's findings; the close-out | in the growth | b18 | — |

**What runs at the same time**

| Step | Together | Agents |
|---|---|---|
| 1 | b1, b2, b3, b4, b5, b6, b7 | 7 |
| 2 | b8 (after b6 and b7), b9 (after b2), b11 (after b1, b2, b4) | 3 |
| 3 | b10 (after b9) | 1, with reviews |
| 4 | b12 | 1 |
| 5 | b13, b14a, b14b | 3 |
| 6 | the blind break-it, two angles, on b13, b14a and b14b together | 2 |
| 7 | b16, b17, and the documents a user reads (on b13's branch); then a blind review of b16 | 3 |
| 8 | b18, on b13's branch until that is merged | 1 |

**b13 and b14.** b14a and b14b are written on b13's branch. Their pull requests open on `main` when their branches start (ground rule 19a), marked "merge after b13". Until b13 is merged they show its commits too; then they are rebased. b13 does not merge before the tests of both pass on it and the break-it has read all three. The three then merge one after the other, on the same day.

**The survey findings, beside the jobs** (25). One agent at a time takes small findings from [the list](s1-1c-13-findings.md#still-to-do-the-list-the-s4x-sprints-pick-from), four to six in a pull request, only in files that no job above touches. Its pull requests need nothing and hold up nothing. The first batch: G4-118, G4-121, G4-122, G4-216, G7-5 and G8-108.

**What the break-it finds.** A blocker, or any wrong or missing alert, is fixed **before b13 merges**: in b13, in b14a or b14b, or in a pull request of its own under the refusal. b15 holds only the rest. *(As it went, 2026-12-30: 230,000 random logs against an independent reading of the rules and 3,300 live runs against their replays gave no wrong and no missing alert of the matcher. Two faults of the engine around it did lose alerts: the arrival time after a stall, fixed in b16 (27), and one busy agent that slows all, a warning until S4.1d (28). An older crash of the parser is fixed in b17 (29), and the same crash by a very long condition in b18 (30). Several sources on one stream can still lose alerts behind a sink that hangs: documented, and S5.1's to fix (32). What the README and the comments said wrongly is corrected on b13's branch.)*

**The file check.** Every file that two pull requests touch, with the reason they are never open at once:

| File | Pull requests | Kept apart by |
|---|---|---|
| `internal/partition/partition.go` | b2 (the alias), b12 (`Pending`) | step 1, step 4 |
| `internal/plan/plan.go` | b1 (`Stats`), b13 (the refusal) | step 1, step 5 |
| `internal/playback/baseline_test.go` | b6 (block key), b13 (`blWantBlocks`) | step 1, step 5 |
| `conformance/baseline/` | b3 (three headers), b13 (two new files) | step 1, step 5 |
| `docs/architecture/ARCHITECTURE.md` | b6 (`:233`, `:240`), b12 (`:375`) | step 1, step 4 |
| `README.md` | b6 (lines 110-125), b13 (127-130) | step 1, step 5 |
| `internal/pattern/**` | b2, b9, b10 | one after the other, one owner |
| `internal/playback/semantics_pattern_cases*_test.go` | b7, b8, b13 (one constant) | one after the other |

In step 1 no file appears twice: b3 owns everything under `docs/language/` except `examples/` and `SYNTAX.md`; b6 owns those two. b14a and b14b own different new files. `internal/playback/equivalence_test.go` belongs to b1 alone; b14a uses its helpers and changes none.

**In every pull request:** the graph's impact query before a function is edited; the commit hook's green run; CI's full tier; a review by someone who did not write it; `GATE_ROW_DIR=<scratch dir> <pinned python> -I -B -X utf8 gate/bench/nets.py --anchors` when a file with a net is touched. "Go" below is the pinned one, 1.27.5. A `//nolint … PERMANENT` line needs `sprint=`, and the gate refuses a sprint later than the marker: up to b12 it must say `S4.1a` (`sprint_fault` in `gate/runner/allowlists.py`).

**Names of test files.** The gate refuses a test file whose name fits no source file of its directory and no topic of `gate/testtopics.json`. Two names in this plan and in the design are refused, by a run of the gate's own check (`name_faults` in `gate/bench/testledger.py`): `internal/playback/pattern_cases_test.go` and `internal/validate/pattern_test.go`. The names below passed it. They are `semantics_pattern_cases_test.go` and `scope_pattern_test.go`.

### b1 · Three counters, and the verdict

*First commit: live = replay sees every counter.* Today `eqDiff` compares five counters by name (`internal/playback/equivalence_test.go:326`) and not `Panics`. The QA review planted a panic on every seventh number in a body: alerts were lost and the test stayed green. The fix is drafted, outside the repository, and applies to this base. `eqDiff` then compares the whole `RuleStats` with only `OutboxHigh` set to 0, and a panic on either side is a difference. So the three new counters are compared with no edit of their own, `MatchesHigh` too, since it is a number per key and does not depend on the shard count. The same commit holds the one survey finding S4.1b fixes, G7-149, a guard in this test that names the wrong step ([the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 23); b1 takes it off [the list](s1-1c-13-findings.md#still-to-do-the-list-the-s4x-sprints-pick-from). In the same commit `eqLive` binds a sink to every derived stream, not to the ids 2, 3 and 4: b14a's program has other ids.

*Then builds.* `FailedOutputs`, `MatchesHigh`, `MatchesSkipped` (decision 18), from a body's statistics to the public `RuleStats`. The last two read 0 until b13. An `expect` block fails when an output of its rule could not be made, and says how many. That holds for **every rule** ([decision 26](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design)): a plain rule whose `select` fails counts the event in `Errored` and the lost output in `FailedOutputs`; a failing filter counts only `Errored`, and fails no block.

| File | Change |
|---|---|
| `internal/plan/plan.go:67-70` | `Stats` gains three `uint64` fields |
| `internal/runtime/runtime.go:138-145` | the runtime's `RuleStats` gains three `int64` fields |
| `internal/runtime/stats.go:70-72` | `statsAck`: two sums; `MatchesHigh` is the largest over the shards, as `OutboxHigh` is |
| `internal/runtime/sync.go:146-150` | the same three for a replay. Keep the broadcast line net `g2-120` anchors on |
| `stats.go:18`, `:48-49` | the public fields with their doc comments, and `statsFrom` |
| `api/exports.golden:62-64` | by hand: this file is a law and has no writer |
| `internal/plan/body.go`, `project` | a failed select item counts in `FailedOutputs` too |
| `internal/playback/expect.go:14-19`, `:125-136` | `Counts.FailedOutputs`; `blockCounts` fills it. Keep `fault("%w", inPlayback{err})`, the anchor of `G10-19` |
| `internal/playback/verdict.go:15-38`, `:180-192` | see below |
| `internal/playback/equivalence_test.go` | the first commit, above |

*The units* (design part 2 §9): `FailedOutputs`, outputs that were due and could not be made. `MatchesHigh`, the most open matches of **one key** since the start, and not of the rule. `MatchesSkipped`, matches dropped by the skip.

*The verdict.* `firstDivergence` returns "equal" at `verdict.go:21`, before it looks at any count. It must look at `FailedOutputs` before that return, and name the number beside a mismatch or a panic too: "1 output could not be made", "2 outputs could not be made". `messages.go` needs no change, since it carries `plan.Stats` whole.

*The word "dropped".* An event on which a condition could not be evaluated is not dropped for a pattern rule, so `drops` (`:180-192`) must say something else there: "on 1 event a condition could not be evaluated". ("A failed condition" reads like a condition that was false.) Neither `drops` nor `firstDivergence` gets the rule, and `plan.Rule` has no kind. `runBlock` does have `rule.OnArrival`, false only for a rule that matches released events. Carry it inside `Counts`, as an unexported field that is **true for a pattern**, `pattern: !rule.OnArrival`: the signature and its four direct callers in `verdict_internal_test.go` stay as they are, and a plain rule's `Counts` still equal the literals that today's tests compare them with.

*Tests.*

| Test | Proves |
|---|---|
| `TestExpectFailedOutput` in `internal/playback/expect_failed_output_test.go` (new) | outputs equal and one failed → the block fails with the number, an empty list with an empty result included; beside a mismatch and beside a panic the number is named too; a suppressed output alone, a failed condition alone, and a clean block after a failing one pass; none failed → the old texts, byte for byte. It uses a hand-made body that implements `plan.Counted`, since no pattern runs yet |
| `TestExpectFailsWhenAPlainRuleLosesItsOutput`, same file (new) | a real plain rule that divides by zero in its `select` fails its block, beside a good output too; the same division in its filter fails none |
| `TestEveryCounterIsCompared` in `internal/playback/equivalence_test.go` (new) | `eqDiff` reports a difference in each field of `RuleStats` but `OutboxHigh`, and a panic that both sides have. Red on today's `eqDiff` |
| `TestRuleStatsSumEachBodysCountedStats`, `internal/runtime/sync_test.go:218`, extended | a replay carries each field |
| `TestRouterStatsSumsEveryShardsPart`, `internal/runtime/stats_internal_test.go:29`, extended | shards with 3 and 5 give `MatchesHigh` 5, and the other two add up |
| `TestStatsAreKeyedByName`, `deploy_test.go:144`, extended | the public names |

*Proof:* `go test . ./internal/plan ./internal/runtime ./internal/playback`, and the `api` row of the gate.

### b2 · The skeleton

*Builds:* the public surface of `internal/pattern`, `Check` whole, and nothing that matches. In detail in §4.2.

*Files:* `internal/pattern/pattern.go`, `program.go`, `program_test.go` (new); one line in `internal/partition/partition.go`; `gate/registry.json` and `gate/law.json`.

*Pins.* **The race row**: a package in no race row fails the full tier (`gate/runner/rows/race.py:46-50`). Add `./internal/pattern` in three places: the race row's `expected_scope` (after `gate/registry.json:1046`), its `command` (after `:1078`), the row's instrument in `gate/law.json` (after `:1243`). They are laws, so the pull request shows a LAW change. `tools/importcheck/rules.json:14` has the package already, and so has `ARCHITECTURE.md:122`. The coverage floor of 90 % holds for each package, from this pull request on.

*Tests:* `TestCheck`, one case per reason of §4.2, and one good configuration; `TestNewPanicsOnWhatCheckRefuses`; `TestAProgramWithoutRules`: `NewState`, `Stats` and `Timers` give the empty answers of §4.2, and `OnTimers` panics. Without the last test the package stands at 88.9 % (the architecture review's measurement), under the floor.

*Proof:* `go test -cover ./internal/pattern ./internal/partition`; CI's `race` job.

### b3 · The two refusals and the language texts

*Builds:* §4.1, and every edit of S4.1b in SPEC, SEMANTICS and errors.md, in one pull request, because each change of these files moves the same pins.

*Files:* `internal/validate/{exprs,selects,scope,catalog}.go`, `scope_test.go`, `scope_pattern_test.go` (new), `testdata/e-pat-007-*.cep` and `e-pat-008-*.cep` (new); `docs/language/{SPEC,SEMANTICS,errors}.md`; `internal/parser/fragment_test.go`; three baseline headers; `tools/allowlists/fragments.json` only if a new `cep-invalid` marker is written.

*The texts.*

| Place | Change |
|---|---|
| SPEC status line, Appendix E | revision 16, one entry |
| SPEC `:118-125`, `:127` | the rule shown is 01's new form |
| SPEC §6.4 `:175` | sentence 4 of the design |
| SPEC §6.8 `:183` | a block also fails when an output could not be made |
| SPEC `:220` | 68 codes become 70; 45 static become 47 (counted today: 45 static, 23 parse) |
| SPEC `:270` | `chain`: E-PAT-008 named beside "in step order" |
| SEMANTICS §2.1, §2.2, §6.4, §6.5, §10 (`:124-135`, `:195-197`) | sentences 1, 2, 3, 4, 6 and 7 of design part 2 §12, word for word. In place of "MATCH_RECOGNIZE" at `:135`; `wm ≥ …` at `:126`, `:128` and `:130` becomes `wm > …`, and so the "first event with timestamp ≥ 10:07" of `:128` becomes "after 10:07". `:124` no longer gives the timed form as example 01's, and `:128` says that it shows the timed rule and not the shipped kill switch |
| errors.md, after E-PAT-006 (`:223-225`) | two entries (§4.1) |

Sentence 5 (a failing absence condition) goes with S4.1c.

*Pins.*

| Pin | Moves | How |
|---|---|---|
| `internal/parser/fragment_test.go:69-81` | rule-like passages: SPEC 87, SEMANTICS 66, errors.md 63 today; and their markers | by hand: run the test, read its count, check that the added passages are the ones written |
| header `spec_rev` of `conformance/baseline/07-consent-gate`, `09-params-and-quoting`, `10-grouped-keys` (`.cep.jsonl`) | 15 → 16 | `make regen-baseline`, with no `ACCEPT`, since no block changes; only the first line of each file may change |
| **`internal/validate/scope_test.go:58` and `:91`** | the absence of `qualified` reads `b.text_invisibles`, a later step: refused from now on | change it to `a.text_invisibles` and the expected slot from 1 to 0. **No earlier list names this pin** |
| net `G2-137` | stays | keep the line `c.report("E-FN-001", n.Pos, "%s() is an aggregate…` in `exprs.go` |

No corpus file and no program under `docs/language/eval/generated/` names a later step in an absence, and their three uses of `chain` (t08, t10, t11) are in step order (read, not run).

*Tests:* `TestPatternScopeAndIdle` in `scope_pattern_test.go` with §4.1's cases; `TestEachCounterProgramRaisesItsOneFinding`, `TestEveryStaticCodeIsAccountedFor`, `TestDocsyncStaticCatalog` read the new files and entries by themselves.

*Proof:* `go test ./internal/validate ./internal/parser ./internal/playback ./conformance`.

### b4 · The lift

*Builds* three functions out of `bodySpec.compile` and `body.project`, in §4.3. *File:* `internal/plan/body.go`. No test changes. *Proof:* `go test ./internal/plan`, and the benchmark of §4.3.

### b5 · Generated sequence logs

*Builds:* two seeded logs, the reference's results for them, and a proof that the logs would catch a wrong rule, in §4.4. *Files:* `internal/playback/testdata/log/gen_oracle.py`, `oracle3.*`, `oracle4.*` (new). *Pins:* `oracle1` and `oracle2` stay byte-equal. *Proof:* run the generator twice, then `git diff --exit-code -- internal/playback/testdata/log/oracle1* internal/playback/testdata/log/oracle2*`; `go test ./internal/playback -run Oracle`.

### b6 · The examples

*Builds:* 01 as the kill switch stamped at the send, with four expects (design part 3, K); 08 with two: N3's fire path (10:00, 10:03, 10:05) and a near miss. Both stay refused by the engine and stay on the not-built list.

*Files:* `docs/language/examples/01-agent-kill-switch.cep`, `08-session-flow.cep`; the pins below; `README.md:110-125` (the scenario and the rule); `docs/language/SYNTAX.md:61-79`; `docs/architecture/ARCHITECTURE.md:233`, `:240`; `docs/product/02-roadmap.md:13-16`, `:25-42`.

| Pin | How |
|---|---|
| `internal/parser/testdata/golden/01-agent-kill-switch.json`, `08-session-flow.json` | `go test ./internal/parser -run TestEveryExampleParsesToItsGoldenModel -args -update` |
| `tools/shape/testdata/corpus.golden`, line 34 (01) | `go test ./tools/shape -run TestShapeCorpusGolden -args -update` |
| the block key `blUses`, `internal/playback/baseline_test.go:222-251`: a pattern is refused at `:242-243`; its test at `:256-269` | by hand: a pattern's sources are the streams of all its steps and absences |

*Tests:* the block key's test gets a pattern with two streams (red first). Each expect is derived by hand, then confirmed on the reference; the two results go into the pull request's text. *Proof:* `go test ./internal/parser ./tools/shape ./internal/playback ./conformance`.

### b7 and b8 · The registry

*Builds:* the rows of §6 as data, before the engine runs them.

*Files:* b7: `internal/playback/semantics_pattern_cases_test.go` (types, runner, comparer, pins) and `semantics_pattern_cases_plan_test.go` (D1, D2, E1 to E5, M3, G3, F1 to F3, F5 to F7, N1 to N8, X2, X4, X5, V2, W1, Y1, Y2, Z1 to Z6: 36). b8: `semantics_pattern_cases_examples_test.go` (K01 to K16, K19 to K26: 24) and the restart rows F10, R1, R2, R4, R6, R7.

*Two rows were sharpened by b7's review.* E2's second start stands at the instant of the first end, so that a skip which compares times and not the order gives a second alert. X2 has two starts whose condition fails on one event, so that a body which counts evaluations and not events differs.

*A row's expectation* is written whole: identities, times, order, evidence bytes, and the **whole `RuleStats`**, `MatchesSkipped` and `MatchesHigh` included. They are derived by hand. 22 rows have these two numbers already, derived by the QA review and equal on the reference: D1, D2, E1 to E5, M3, F1 to F3, F5, W1, N4 to N6, N8, K12, K13, K20, K26, R7. The other 44 are derived in b7 and b8.

*The comparer is a function of a row and a result,* and it is proven before the engine runs. b7 feeds it each row's own expectation as if it were a result: equal. Then one plant for each compared field: another identity, a time 1 ms off, two alerts swapped, one evidence byte, each counter off by one. Each plant must be reported.

*How it is green while patterns are refused.* One constant, `patternsRun = false`. While it is false, each row builds its program and asserts that `Build` refuses it with "a pattern body"; the pins on ids, counts and controls, and the comparer's proof, hold at once. b13 sets it to true. No row is skipped.

*In the pull request's text:* a table of the hand result against the reference's result for each row, naming the rows that the reference cannot express (X5 among them). The QA review derived 38 of the 66 rows again and agrees. It did not check N3, X4, Y1, Y2, Z3, Z4, F10, R1, R2, R4, R6 and 17 of the K rows, so these need the most care.

*Tests.*

| Test | Proves |
|---|---|
| `TestPatternCases` | per row: the whole expectation. Per namespace: the set of ids, the rows that alert, the rows that do not, the sum of alerts |
| `TestPatternCaseControls` | each silent row has a control of its own (design part 4), which alerts |
| `TestPatternCaseComparer` | a row's own expectation passes; one plant per compared field is caught, one row's winner swapped with every count equal among them |

The reference confirms an expected value. It never writes one. *Proof:* `go test ./internal/playback -run TestPatternCase`.

### b9 and b10 · The core

*Files:* `internal/pattern/**` only.

*b9 builds* design part 1 §4 without its absences: E0, E2 to E5, T2, the start, the short way out, the skip in the order of §2.2, `once` as "release every match and close the key", and `Timers` and `Walk`, which its tests read. *b10 builds* the counters, the head index, the compaction, and the clearing of captures on release.

*Hold to these:* the row's `caps`, `cur` and embedded `Row` are cleared on every return, a panic included. Every sum of a time and a duration saturates. `OnTimers` panics: no completion timer is ever scheduled in this sprint. No reuse of matches (S4.1d). Lint: production functions of at most 60 lines, comments counted, complexity at most 10, at most 5 arguments. **A throw-away sketch made for the design's review showed that its surface compiles and that 01 and 08 fire, but the sketch's `OnEvent` breaks both limits.** It was a check of the design and is not a base to copy.

*Tests,* all in `program_test.go` with hand-written condition doubles:

| Test | In | Proves |
|---|---|---|
| `TestPatternLiveOrder` | b9 | open matches stay in start order at every return (I1) |
| `TestPatternDerivedTimers` | b9 | `State.Timers` equals what the clock holds, after every step (I2). Dates near the largest timestamp: every sum stops at `MaxInt64` and does not wrap |
| `TestPatternOnceState` | b9 | after the one alert the key holds no match and starts none; F10's fault shows only here |
| `TestPatternLostDiscardPanics` | b9 | the two defences of design part 1 §10.1: with a planted missed discard, the next event that finds the overrun match panics; a discard whose match is gone panics. Neither goes on in silence |
| `TestPatternCaptureLifetime` | b10 | a released match holds no event, on every way out |
| `TestPatternNumbers` | b10 | what `MatchesHigh` and `MatchesSkipped` mean; nothing else defines them. The peak stays 1 when A₂ completes A₁'s match, the output fails and A₂ starts the next. A one-step match that goes out at once counts. Skipped: R7 gives 1; a match that expired or failed gives 0; a match ready on the winner's own event counts. (The design's test of this name also covers the clock's lag and a source's age: S4.1c) |

The counting tests are S4.1c's (21). How a visit is counted is settled there, before the loops change again. *Proof:* `go test -race -cover ./internal/pattern`.

### b11 · Plan's pattern body

*Builds* design part 2 §3 to §5 in `internal/plan/pattern.go` (new): `patternSpec`, `compile()` ending in `pattern.Check`, `patternState`, `matchRow`, `patternBody`, `patternRule`. `plan.go` stays untouched: `rule()` still refuses, and the tests call `patternRule` directly.

*The scope.* A pattern needs an `expr.Scope` of its own in plan, `patternScope`, about 30 lines: one slot per step and per absence in written order, as the validator gives them; qualified names; `Capture`, `Schema`, `Bare`. The plain rule's `scope` (`body.go:17-52`) knows one source only.

*The rate limit.* The emission stage has a time of its own to count with: `out(a *Anchor, at int64, e event.Event)` (`body.go:244`; design part 2 §5.2). The body passes the completion time for both: `b.emit.out(&b.cur.anchor, m.End, event.Event{StreamID: b.target, Ts: m.End, Values: b.buf})`. It must not use `partition.Instance.Reached`, which is the plain rule's.

*Refusals, in this order:* "a logical and group" (S4.2), "a timed absence" (S4.1c), then what `BuildRunnable` cannot run.

*Tests.*

| Test | Proves |
|---|---|
| `TestPatternBuild` in `internal/plan/pattern_build_test.go` | each refusal with its text; a configuration `Check` refuses is a `Build` error and not a panic; `OnArrival` is false |
| `TestPatternOutput` in `internal/plan/pattern_output_internal_test.go` | the body's `output` called with a hand-made `pattern.Match`, since the core gives none yet: an int widened to a float; the output's time is the match's end; a failed output adds one to `FailedOutputs` and returns false; a suppressed one returns true; afterwards buffer, row and `cur` are empty; `Stats` and `Walk` |

Without the second test `internal/plan` falls to 87.9 % (the architecture review's measurement), under the floor of 90. *Proof:* `go test -cover ./internal/plan`.

### b12 · Core, body and partition together

*Files:* `internal/plan/pattern_internal_test.go` (new); for what `UnfiredTimers` counts (22), `internal/partition/partition.go`, `panic_test.go`, the comment at `apphandle.go:29` and `docs/architecture/ARCHITECTURE.md:375`.

| Test | Proves |
|---|---|
| `TestPatternTimerAgreement` | `partition.Rule.CheckTimers` agrees after each completed outside operation; the test saw a pending discard. Plant: one `Cancel` missed |
| `TestPatternBodyIsolation` | two bodies of one `Build` share no expression, buffer or output slice |
| `TestPatternFailureIsolation` | a failed condition costs one try, a failed output one match, each in its own counter; the next ready match is offered |
| `TestPatternPanicReset` | a panic in a condition, and in a second case a panic **in an output**: the key resets, `Panics` 1, the next match works and holds none of the old captures (X3). **Another key of the same shard keeps its open match** and completes it |
| `TestPatternKeysOfTwoStreams` | Z3, Z4 and X4: built through `patternRule` and driven through `partition.Rule`, since no deploy can succeed before b13. The deploy itself is their registry rows in b13 |
| `TestPendingLeavesOutDiscards`, in `internal/partition/panic_test.go` beside `TestPendingExcludesTTL` | a match's timer that only throws it away is not pending; a completion timer is (22) |

*The registry, once, before the switch.* When b8, b10 and b11 are merged, take a scratch clone outside the repository, put b13's branch in `plan.go` and `patternsRun = true`, and run the 66 rows. The result, row by row, goes into this pull request's text. A row that differs stops the line here and not in b13.

*Proof:* `go test -race ./internal/plan ./internal/partition`.

### b13 · Sequences on

*Builds:* the branch at `internal/plan/plan.go:194-196`: a pattern goes to `patternRule`, a window keeps "a window body". Keep the error line of `Build` that `G2-88` anchors on. Everything else is pins:

| Pin | Moves |
|---|---|
| `internal/plan/plan_test.go:192-194` | 01 now builds and is asserted so. A rule with a timed absence takes its place, and 06 shows the group. Keep the test's name (net `G2-88`) |
| `expect_test.go:148-157` (root) | 01 no longer unsupported: a rule with a timed absence instead |
| `conformance/notbuilt.json` | 9 → **7** entries: 01 and 08 leave; `06` says "a logical and group"; `torture/comments` and `torture/lexical` say "a timed absence" |
| `conformance/notbuilt_test.go:75`, comment `:15` | 7 |
| `gate/runner/tests/test_notbuilt.py:4-6`, `:20-30`, `:45`, `:94-101`, `:106-117` | the hand copy of the entries, and the expiry cases |
| net `PR3Q-23` in `gate/nets.json` | it runs `…LoadEntries.test_nine_entries_load_in_file_order`. Rename the test without a number, and the net with it |
| `gate/proofs/drivers/test_notbuilt_expired.py:18-25`, `:76-78`, `:86-88`, `:104` | the first sprint due is now S4.1c, with its files |
| `gate/current-sprint` | S4.1a → S4.1b, **with** `docs/sprints/s4-1b-record.md` in the same pull request (`gate/runner/sprintid.py:239-265` requires both together) |
| `internal/playback/baseline_test.go:40`, `blWantBlocks`, comment `:37` | 15 → **21** (01: 4, 08: 2). `blWantFiles` and every corpus count stay |
| **`gate/proofs/drivers/test_regen_baseline.py:233`, `:235`, comments `:224`, `:256`** | it searches the line above for 15 and writes 16: now 21 and 22. Only CI's full tier runs it, so it would turn red after the push |
| `conformance/baseline/01-agent-kill-switch.cep.jsonl`, `08-session-flow.cep.jsonl` | new: `make regen-baseline`; if it refuses the new blocks, `ACCEPT='01-agent-kill-switch.cep 08-session-flow.cep'` (`ACCEPT` takes files or `<file>:<rule>:<ordinal>`, not a reason). No other baseline changes. A block's failed outputs are written only when above 0 |
| `patternsRun` | true |
| `README.md:127-130` | "This one doesn't run yet" goes. In its place: 01 runs, and needs a Go sink, `cep.WithSink`, because its `@sink(type = 'http')` is not available in this release |
| comments that say a pattern cannot be built | `deploy_test.go:241`; `internal/plan/plan.go:75-77` (`ErrUnsupported`) and the comment above `rule` (`:192`) |

These do **not** move, and a change in one of them is a fault: the determinism golden, the tripwire and `gate/tripwire.json` (`corpusPrograms` is a fixed list of plain rules, so the change of `drained_pending` that the plan check's §1 lists for number 15 is not needed), `gate/proofs/drivers/test_lawdelta_planted.py` (it reads the marker).

*Tests that turn green here:* `TestCorpus/01-agent-kill-switch.cep`, `TestCorpus/08-session-flow.cep`, the 66 rows. *Proof:* `go test ./...`, then `make check`; CI's full tier, `notbuilt` row included.

### b14a · Live, with patterns

| File (new) | Test | Proves |
|---|---|---|
| `internal/playback/equivalence_patterns_test.go` | `TestLiveEqualsReplayOnPatterns` | live on 1 and on 4 shards equals the replay of its recording, per key, outputs and the whole `RuleStats`, with no panic |
| the same | `TestLiveEqualsReplayOnRecordsDatedAhead` | the fixed recording below |
| `internal/playback/live_patterns_test.go` | `TestPatternLiveStop` | L6: the pending send comes out once at `Stop`, stamped 3; nothing panics. A second stop, with one harmless read open, reports 0 unfired timers (22) |
| `live_patterns_test.go` (the root package) | `TestKillSwitchAlertsBeforeStop` | the first alert through the public API, below |

*The programs:* the kill switch with several agents, K25's log among them; a rule over two inputs (Z1, Z3, Z5's instant, a null key part); and a rule whose output divides by a captured number, so that `FailedOutputs` rises in a live run (line 24).

*The generator* has its own rules and writes records and ticks. In every second log one record in five is dated ahead of its arrival, as `eqGenerateDated` does for plain rules. It asserts over all seeds that it saw: alerts, matches skipped, expired (K22's log), an output failed, one suppressed, a key purged, a construct-late record, a record dated ahead; and in the runs on 4 shards at least two shards with work.

*The fixed recording* (kill switch without its rate limit, agent a1, delay 2 min; dates and arrivals on 2026-01-01):

| Arrival | Record | Date |
|---|---|---|
| 10:00 | read r1, session s2 | 10:20 |
| 10:01 | read r2, session s1 | 10:01 |
| 10:02 | send e1, session s1 | 10:02 |
| 10:03 | send e2, session s2 | 10:21 |
| 10:04, 10:05 | ticks | |
| | stop | |

Expected: (r2, e1) stamped 10:02, before the stop; (r1, e2) stamped 10:21, at the stop; nothing late, nothing suppressed. The reference gives this too (run on this base). A reader that goes by dates alone calls r2 and e1 late and misses the first alert.

*The root test.* The root package has no way to tick by hand, so its tests run without ticks: `fcNew` sets `TickEvery` to -1. Its `Now` is three hours past midnight (`fcNow`), and a record dated over an hour ahead is refused, so this test gives `Config.Now` a fixed 11:00. Deploy 01 with `WithSink`, load `vault`, send the read of 10:00, the send of 10:03, and an unrelated record of 10:05:00.001, which takes the clock past 10:03. Wait on the sink's channel for **one alert stamped 10:03 with its exact evidence**. Only then `Stop`, and no second alert comes.

*Ticks* are driven in tests of `internal/runtime` and `internal/playback`, where `TickEvery: 0` means none, as `eqLive` has it. A record moves its stream's clock at most to its own arrival, so every live test gives arrivals that fit its dates.

*Proof:* `go test -race ./internal/playback .`

### b14b · The logs, the order, the limits

| File (new) | Tests | Proves |
|---|---|---|
| `internal/playback/oracle_sequences_test.go` | `TestOracleSequencesMatch` | the engine equals the reference on b5's four runs: matches by the records they caught, the late lines, `MatchesSkipped`, `Purged`, `ConstructLate`; `Panics` 0. No counter of the engine says "expired", so that number is not compared |
| `internal/playback/semantics_patterns_test.go` | `TestPatternProgress` (L1, L10), `TestPatternKeyOrder` | seen step by step through `Driver.Step`, before the end of a log; the order between keys |
| the same | `TestPatternSnapshotAtCompletion`, `TestPatternMissingGrantIsRejected`, `TestPatternEvidenceBounds` | the completing event's table copy; lines 18 and 19 |

*Open for the builder:* the two inputs of 9 MiB belong in CI's full tier only (decision 11 of 2026-12-28). The package's one long test sits behind `testing.Short()` (`internal/playback/reader_edges_test.go:43`), but no row of `gate/registry.json` passes `-short`, so that alone keeps nothing out of the commit's run. Measure them first: if they take under a second or two, run them everywhere; if not, the coordinator gives them a full-tier row.

*Proof:* `go test -race ./internal/playback`.

## 3. Acceptance

The numbers of the plan check's §7.1 stay. Line 16 moves whole to S4.1c with example 12, and line 25 with the counting tests.

| Line | Proved by | In |
|---|---|---|
| 1 | `TestCorpus/01-agent-kill-switch.cep`, four expects; the T4 `notbuilt` row; plants as in the plan check's §7.1; `TestKillSwitchAlertsBeforeStop`. 01's rate limit hides a second alert, so its registry rows compare the whole `RuleStats` | b13, b14a |
| 2 | `TestCorpus/08-session-flow.cep`; plant: the step filter ignored | b13 |
| 2a | `TestPatternCases`, `TestPatternCaseControls`, `TestPatternCaseComparer`: **66 rows** (was 68), each with its whole `RuleStats` | b7, b8, b12 (once), b13 |
| 5 | `TestPatternTimerAgreement`, a pending discard seen | b12 |
| 6 | `TestOracleSequencesMatch`; the generator's floors, balance and planted faults (§4.4) | b5, b14b |
| 7 | `TestLiveEqualsReplayOnPatterns`, `TestLiveEqualsReplayOnRecordsDatedAhead`, `TestPatternLiveStop`; on 4 shards at least two with work; plant: one program shared by two shards | b1, b14a |
| 12 | `TestPatternLiveOrder`, `TestPatternDerivedTimers`, `TestPatternOnceState`, `TestPatternCaptureLifetime`, `TestPatternLostDiscardPanics` | b9, b10 |
| 13 | `TestPatternFailureIsolation`, `TestPatternPanicReset`, `TestPatternOutput`; rows R2, R4, R6, X5; `api/exports.golden` | b1, b11, b12, b13 |
| 14 | `TestPatternBodyIsolation`, `TestPatternBuild` | b11, b12 |
| 15 | `TestPatternKeyOrder`, `TestPatternSnapshotAtCompletion`, the half that completes on an event | b14b |
| 18 | `TestPatternMissingGrantIsRejected` | b14b |
| 19 | `TestPatternEvidenceBounds` | b14b |
| 24 | **split.** b: `TestExpectFailedOutput`, `TestPatternNumbers`, the three extended statistics tests, and the three counters above 0 in a live run. c: the other three numbers | b1, b10, b14a |
| *29, new* | E-PAT-007 and E-PAT-008: `TestPatternScopeAndIdle` and their counter programs. They were a job with no acceptance line | b3 |

## 4. The first-day jobs

### 4.1 The refusals (b3)

**E-PAT-007 — "Condition on a step that may not have happened yet".**
errors.md, after E-PAT-006:

> ### E-PAT-007 Condition on a step that may not have happened yet **[static]**
> Rule: SPEC §5.2 — a step's condition reads its own event and earlier steps; an `and not` condition reads its own event and the first step, because the engine watches for the forbidden event from the first step on.
> Fix: in a step, use only that step and earlier ones; in an `and not`, use only its own event and the first step, or keep the values in a table and check them in the later step.

*Messages.* In the first step: `step a's condition uses c, which may not have happened yet: use only step a`. In another: `step b's condition uses c, which may not have happened yet: use only step b and the steps before it`. In an absence: `this "and not" condition uses egress, but an event of HumanApprovals can arrive before egress happens: use only that event and step read, or keep the values in a table and check them in step egress`. *(Reworded after b3's review. The first named "the steps before it" where there are none; "comes after it" is untrue in a pair; the third, shown to the owner on 2026-12-27, forbade the absence its own event.)*

*What it judges.* The qualifier of every node of the filter, function arguments and `capture.text_invisibles` included. Judged on slots of `scope.captures` (`scope.go:12-46`), never on positions in the text: an absence between two steps does not shift them. In a step with slot s, a capture slot above s is refused. In an absence, every capture slot but the first step's is refused; an absence reads its own event through bare names. An unknown qualifier stays E-NAME-001. In a group, the first step is S4.2's to define; until then "first" is the first one written, and plan refuses the rule anyway **(inferred)**.

*Where.* A new walk in `exprs.go`, called in `filter()` (`exprs.go:43-57`) after `foundPreTypingFinding` and before `build`, so it comes before typing. One finding per filter, at the position of the first offending node. `filter()` needs the first step's slot and, for the text, the names of the step and of the absence's stream: pass them in `scope` (the first step's capture is `scope.order[0]`), not as more arguments. An absence is known by `inAbsence`.

**E-PAT-008 — "`chain` out of step order".**

> ### E-PAT-008 `chain` out of step order **[static]**
> Rule: SPEC Appendix F — `chain` takes capture names in step order, each once.
> Fix: name the steps in the order the rule writes them, each once.

*Messages:* `chain names b before a: name the steps in the order the rule writes them`; `chain names a twice: name each step once`. Position: the first argument that is out of order or repeated.

*Where.* `itemType` in **`internal/validate/selects.go:60-70`**, after `foundPreTypingFinding` and before `c.build`: `walk` the item, and check each call whose `callName` is `chain`. An argument that is no capture is left to `build`, which reports E-NAME-001 or E-FN-001 as today (`check_test.go:90` must stay green).

**The catalogue.** Two lines after `catalog.go:58`. `Fix` is errors.md's "Fix: " line without its markers, or `TestDocsyncStaticCatalog` fails.

**Counter programs** in `internal/validate/testdata/`, each with the first line `-- expect: <CODE> (<reason>) @ <line>:<col>` and exactly one finding: `e-pat-007-later-step.cep`, `e-pat-007-absence-names-later-step.cep`, `e-pat-007-inside-a-function.cep`, `e-pat-008-reversed.cep`, `e-pat-008-named-twice.cep`.

**`TestPatternScopeAndIdle`**, further cases. Refused: a qualified `text_invisibles` of a later step; an absence between two steps that names the second; a second absence that names a later step. Accepted: a step that names itself and an earlier step; an absence with its own bare attributes and the first step; `chain(a, c)` with b left out. Position and full text are asserted for each refusal. Red first: all of them are accepted today.

### 4.2 The skeleton (b2)

`pattern.go` holds the surface, `program.go` `Check`, `New` and the program. Signatures from design part 2 §2, compared with `partition.Body` and `partition.OpState` (`partition.go:20-25`, `:53-65`), `clock.Timer` (`clock.go:250`) and `expr.Row`:

```go
// Package pattern matches one rule's sequence of steps over one key at a time.
type Step struct { Stream, Slot int; Filter expr.Expr }              // nil Filter: every event of the stream
type Absence struct { Stream, Slot int; Filter expr.Expr; For int64 } // For: ms from the start, end included
type Config struct {
	Steps    []Step
	Absences []Absence
	Within   int64 // ms from the start, end included
	Once     bool
	Slots    int
}
func Check(cfg Config) error
func New(cfg Config) *Program // panics on a cfg Check refuses
func (p *Program) NewState() State

type Match struct { Start, End int64; Captures []event.Event } // lent to Out until it returns
type Out func(m Match) bool                                    // false: the output could not be made

func (p *Program) OnEvent(s *State, ck *clock.Instance, e event.Event, tables expr.Row, out Out)
func (p *Program) OnTimers(s *State, ck *clock.Instance, fires []clock.Timer, out Out)
func (p *Program) OnDiscard(s *State, ck *clock.Instance, refs []uint64)
func (p *Program) Stats() Stats

type Stats struct { FailedConditions, Errored, MatchesHigh, MatchesSkipped uint64 }

func (s *State) Walk(fn func(component, key string, state any))
func (s *State) Timers(dst []clock.Timer) []clock.Timer
```

| Seam | Fits | Note |
|---|---|---|
| `Body.NewState(in) OpState` | `patternState{pattern.State; anchor}` | `Walk` and `Timers` have pointer receivers, so the state is held by pointer |
| `Body.OnEvent(in, e)` | `OnEvent(s, in.Clock, e, row, out)` | `tables` and `out` are plan's. Five parameters: exactly the lint limit |
| `Body.OnTimers(in, fires, tables any)` | `OnTimers(s, in.Clock, fires, out)` | a timer group runs no condition |
| `Body.OnDiscard(in, refs)` | `OnDiscard(s, in.Clock, refs)` | do **not** embed `partition.TimerFree`: its empty `OnDiscard` swallows the expiry |
| `Body.OnPurge(in)` | — | plan's body does nothing |

`in.Clock` is `partition.Instance.Clock` (`partition.go:93`), a `*clock.Instance`.

*The alias,* beside `OpState`: `type Timer = clock.Timer`, with a comment that says why: plan may not import `clock`'s kinds. `Body.OnTimers` may then say `[]Timer`; it is the same type, and nothing else changes.

*`Check` refuses, each with its own text, in this order:* no step; `Slots != len(Steps)+len(Absences)`; a slot out of range; a slot used twice; `Within <= 0`; an absence with `For <= 0`; a condition whose type is not `bool`. The design also lists "a slot left unused". It gets no branch of its own: with the right number of slots, all in range and none used twice, none can be left over, so no test could reach it.

*What the methods do in b2:* `NewState` gives a state of this program, `Stats` its counters, `Timers` returns `dst`. `OnEvent`, `OnDiscard` and `Walk` have empty bodies, and their comments say that nothing is matched yet. `OnTimers` panics. Its panic and that of `New` need `//nolint:forbidigo,lll // PERMANENT reason="…" ref=docs/sprints/decisions.md#… sprint=S4.1a`, and a test each, or the package falls under the 90 % floor.

*Not in b2:* `State`'s fields beyond the program, `partial`, `Order`, `PartialState`, `row`. b9 adds them as design part 1 §3 and part 2 §4 write them.

### 4.3 The lift (b4)

Today: the closure `build` in `compile` (`body.go:95-101`), the loop over the select items (`:109-115`), the select loop with int-to-float widening in `body.project` (`:215-228`). Afterwards:

```go
// buildRunnable compiles n over sc; a construct this release cannot run is ErrUnsupported by name.
func buildRunnable(n model.Expr, sc expr.Scope) (expr.Expr, error)
// compileItems compiles the select items over sc, each body its own trees.
func compileItems(items []projSpec, sc expr.Scope) ([]proj, error)
// projectInto evaluates sel over row into vals, an int widened to a float where the item says so.
func projectInto(sel []proj, row expr.Row, vals []event.Value) error
```

`body.project` keeps its signature, calls `projectInto` and counts `Errored` itself; the pattern body counts `FailedOutputs`. `bodySpec.project` (`:73`) is reused as it is. The error texts stay byte-equal.

*Proof.* The package's tests pass unchanged, `TestEmittedMatchAllocatesOnce` (one allocation) among them. Then, on the commit before and after: `go test ./internal/plan -run '^$' -bench BenchmarkBodyOnEvent -count 10`, medians compared for each of its cases (filtered out, projected, widened).

*Ground rule 13a.* A case at least 5 % slower, significant and seen again in a second run: stop. The function stays as it was, the pattern body keeps its own copy of the loop (12 lines, as in the sketch), and an architecture review looks for a better form; the owner decides from its options. Passing `&b.row` through an interface may put it on the heap: the allocation test tells **(inferred)**.

### 4.4 The generated sequence logs (b5)

`gen_oracle.py` has two cases today, lateness and an absence, and knows only the "never" step. Add two, with the reference as `run_pattern_multi` runs it in playback:

| Case | Inputs | Rule | What it is for |
|---|---|---|---|
| `oracle3` | one stream, delay 2 s | `every a -> b -> c`: b is any event, c's value equals a's | skips and expiries on one input, three steps |
| `oracle4` | B with delay 3 s, A with 1 s, declared in this order | `every a = A -> b = B`: b's value equals a's | the merge, order at one instant, construct-late |

Each is run twice, with `every` and with `once` (`for_each` true and false), and with a time to live equal to `within`, so that a key lives more than once.

*Size:* 400 events in `oracle3` over two keys, 600 in `oracle4` over three; arrivals up to 1.5 s apart; a date up to 1.5 s before its arrival, or up to 10 s for 15 % of them; `within` and ttl 6 s.

*Events:* a key, a value of two, and `n`, the event's own line in the file. The Go rule selects `a.n, b.n` (and `c.n`), so a match is compared by the very records it caught and not only by its time.

*Dates:* on a grid of 500 ms, and one date in seven 1 ms later. B is declared **before** A in `oracle4`, B lags by 1.5 s and is half as frequent. **This matters more than the floors.** On dates that are free to the millisecond, the logs of this plan's first draft met every floor, and the QA review showed that a reference with a wrong limit or a wrong order gave the same results on them: 400 to 600 events held one pair of one key's events at one instant, and no match that ended exactly at `within`.

*The rule of `oracle3`* was another one at first: b's value equal to a's, c's different. The blind review of b5 showed what it hides, whatever the seed: no event fits both b and c, and b's value always equals a's. So a matcher that fills two steps with one event, or that reads the capture before the one it names, gave the same results. The rule above shows both.

*The proof that the logs are good, inside the generator.* It loads the reference again with one fault planted at a time and runs the four cases. Unless every fault changes at least one of the four results, it writes nothing and names the fault:

| Planted in the reference | Caught by (seeds 20261307 for `oracle3`, 20261231 for `oracle4`) |
|---|---|
| `within` excludes its end | `oracle3` every; `oracle4` both |
| `within` 1 ms too long | `oracle3` every |
| `within` counted from the last capture | `oracle3` both |
| ttl 1 ms early | `oracle3` once; `oracle4` both |
| at one instant: streams reversed | `oracle4` both |
| at one instant: order of arrival, not of streams | `oracle4` both |
| at one instant: a stream's own events reversed | `oracle3` both; `oracle4` every |
| the latest start wins | all four |
| the skip drops only the winner, or only up to its start | both with `every` |
| an event that completes also starts | `oracle3` every |
| a construct-late event is processed | `oracle4` both |
| one event fills two steps of a match | `oracle3` both |
| a condition reads the capture before it, and not the one it names | `oracle3` both |
| an instant is closed when the clock reaches it, and not when it passes it | `oracle4` both |

A fault counts as caught only when a match changes, not when a count alone does. Of the 144 pairs of the first twelve seeds of each log, 17 catch all fifteen, and four of those meet every floor too. The plants are text replacements that must match exactly once, so a change of the reference breaks them in the open. One more fault cannot show in S4.1b: a skip that drops a match which started after the winner's last event at the same instant. It needs a match that waits, so S4.1c adds it. The opposite one, a skip that spares a match which started before the winner's last event at the same instant, shows: row E2 of the registry holds it. And one cannot show on these two rules: an event that is given only to the oldest match it fits. Row D1 of the registry holds it.

*The balance.* For each run: **starts = fired + skipped + expired + open when their key was purged.** The generator asserts it. *Skipped* has two parts: the matches that leave the key in `_emit`, and those that were ready on the winner's own event, `len(completed) - 1` for each alert. The second part was missing in this plan's first draft (50 instead of 67 on its log), and the engine counts both (design part 1 §7). Count in a subclass or in the loaded copy; `executor.py` is not changed.

*The result file:* seeds, streams, delays, within, ttl, `stream_late`, `construct_late`, matches as `{key, start, end, lines}`, and `fired`, `skipped`, `expired`, `purged_open`, `purged` (keys).

*Floors, asserted before writing:* fired, skipped, expired and open at a purge above 0 in all four runs; construct-late above 0 in both runs of `oracle4`; at least one match that ends exactly at `within` in each log under `every`. The numbers:

| Run | fired | skipped | expired | open at a purge | construct-late | ends exactly at `within` |
|---|---|---|---|---|---|---|
| `oracle4` every | 74 | 98 | 201 | 34 | 11 | 5 |
| `oracle4` once | 27 | 37 | 77 | 12 | 11 | 2 |
| `oracle3` every | 90 | 138 | 36 | 9 | 0 | 3 |
| `oracle3` once | 10 | 15 | 5 | 1 | 0 | 0 |

*For b14b.* Some faults change only a count or a late line, never a match, so b14b compares fired, skipped, the purged keys and both lists of late lines too. "Expired" and "open at a purge" have no counter in the engine. Time to live and `within` end at the same instant here, and the purge goes first.

*Until b14b,* rows N5, N6, K10, K11, K15, K16, Z5, Z6 and W1 hold the same edges by hand.

*First, by hand:* a log of about eight events for each case, its matches written down before the reference runs, kept as a test inside the generator. *Command:* `<pinned python> -I -B -X utf8 internal/playback/testdata/log/gen_oracle.py`. Two runs give the same bytes. The comparison with the engine is b14b's `TestOracleSequencesMatch`.

## 5. Risks since the plan was written

1. **#141 is the base of everything.** If it is late, only b5 can be finished; b7 can be written, and merges after b1.
2. **The three counters are added in two places,** `statsAck` for a live run and `Sync.Stats` for a replay, by hand (`internal/runtime/stats.go`, `sync.go`), and a third time in the root's `stats.go`. One function for both was proposed with the survey findings and is not in this sprint (23). b1's review reads the three side by side.
3. **13.0 points, the limit.** The usual growth is about a quarter, so it may end between 16 and 17. The findings of two reviews are in the size now; those of the break-it are not. What could go next, with the owner's word, is item 7 (0.25: the two-stream keys), as risk 10 of the plan check says. The tests that protect the matcher do not move.
4. **For some hours `main` runs patterns without their live tests,** between b13 and b14b. That is why the tests of b14a and b14b must pass on b13's branch first, and a break-it blocker is fixed before b13 merges.
5. **`MatchesHigh` is a number per key.** A rule with a million keys of one open match each shows 1. The doc comment must say so, or it is read as the size of the state.
6. **A lost output fails a block that was green.** No example has one, so b1 changes no result here; a user's file may turn red from b1 on, for any rule that loses an alert (decision 26). b15's release notes say so.
7. **Late records at the default tick.** The public engine ticks once a second by the wall clock. A root test that leaves the tick on is flaky by construction: use `fcNew`.
8. **Two pins that no list named were found late:** `scope_test.go:58` and `gate/proofs/drivers/test_regen_baseline.py:233`, the second only in CI's full tier. There may be more. b3 and b13 run the whole test suite before their first review.

**Stop, and ask, when:**
- a registry row differs from the hand-derived result. Never edit the expected value: first find which of the engine, the reference and the derivation is wrong;
- the core needs a change of the clock's exported API (`api/clock.golden` is frozen, ADR-0004);
- live and replay differ once, even if a second run agrees (ground rule 11);
- the lift costs 5 % (4.3);
- the determinism golden or a baseline of 07, 09 or 10 changes in more than its revision;
- a planted fault of §4.4 is no longer caught: change the log, never the list of faults;
- the work left grows past 13 points.

## 6. What this replaces in the plan check

| Place in the plan check | Was | Now |
|---|---|---|
| Header, the row of S4.1b (`:21`) | 10.5 points; 01, 12 and 08 fire | 13.0; 01 and 08 |
| §0's size table, items 3c, 3d, 5a, 5b, 5c, 6a, 6b, 11 | the sizes of the draft | §1 above |
| §1, "S4.1b — sequences" (W0 to W3, `:129-133`) | three waves | the steps of §2 |
| §1, pull requests 10 to 16 | seven | b1 to b15, 14 in two parts |
| §1, the pins of number 15 (`:170-183`) | 01, 08 and 12; `gate/tripwire.json` with `G2-98` | b13's table: without 12, without the tripwire, with `test_regen_baseline.py` |
| §0.14, item 18 (`:89`): `Pending()` counts discards | forwarded to S4.2's drain case | b12: discards are left out before any pattern runs (22) |
| §1, "The marker" (`:167`) | the record with the switch | the same, and b1 to b12 run under S4.1a's marker, waivers included |
| §3, "the partial high-water mark (S4.1d)" | S4.1d | S4.1b, `MatchesHigh` (decisions 3 and 18) |
| §4, rows "b, W1" to "b, W2–W3" | by lane | by pull request, §2 |
| §4, §7.1, design part 5: `pattern_cases_test.go`, `validate/pattern_test.go` | names the gate refuses | `semantics_pattern_cases*_test.go`, `scope_pattern_test.go` |
| §6, the sprint of each row (`:310-318`) | 68 and 93 | 66 and 95: K17 and K18 to S4.1c |
| §7.1, lines 2a, 16, 24 | 68 rows; 12 in b; five numbers in b | 66 rows; 12 in c; three numbers in b, three in c. The failed-output counter is not one of the owner's five, so the two parts make six |
| §7.1 | no line for the refusals | line 29 |
| §7.1, line 25 | S4.1b | S4.1c (21) |
| §7.4 | the slice of the survey findings in S4.1d | G7-149 in S4.1b; the rest in S4.1c and S4.1d (23) |
| §8, risk 10 | about 15 with growth | risk 3 above |
| §9, lanes A, C and Q for b | skeletons | §2 and §4 above |
| Design part 2 §2, `Check` | "or left unused" | covered by the number of slots (4.2) |
| Design part 5 §2, `TestPatternNumbers` | the lag and the source's age too | those two parts in S4.1c, with their numbers |

## 7. The owner's answers

All on 2026-12-30, as recommended ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 21 to 24, and 25 and 26 since): the counting tests go to S4.1c; `UnfiredTimers` counts only alerts that were still waiting for time; of the survey findings this sprint fixes the one it needs; and it starts when #138, #140 and #141 are merged. One agent works on the survey findings all the time, beside the jobs. A lost alert fails the `expect` block of every rule.

*For information:* the texts of E-PAT-007 for a step and of E-PAT-008 (§4.1) are new and follow decision 2 of 2026-12-27; they are shown with b3.

## 8. Where the reviews' findings went

| Finding | Where |
|---|---|
| **Architecture 1**, the proof driver that searches for 15 | b13's table; risk 8 |
| 2, coverage of `internal/plan` | b11, `TestPatternOutput` |
| 3, b7 waits for b1 | §2's tables; risk 1 |
| 4, a break-it blocker before b13 merges | §2, "What the break-it finds" |
| 5, when b14's pull request opens | §2, "b13 and b14" |
| 6, `UnfiredTimers` | decision 22; built in b12, shown in b14a |
| 7, no deploy in b12 | b12, `TestPatternKeysOfTwoStreams` |
| 8, `Check`'s unused slot, coverage, the waiver | §4.2; b2, `TestAProgramWithoutRules` |
| 9, no rule in the verdict | b1, "The word dropped"; the field is true for a pattern, so that today's literals keep their meaning |
| 10, 01 needs a Go sink | b13, `README.md` |
| 11, SPEC's pin is 87 | b3's pins |
| 12, a scope for patterns | b11, "The scope" |
| 13, stale comments | b13's table |
| **QA 1**, logs that miss a wrong limit | §4.4, dates and planted faults |
| 2, the skip count | §4.4, "The balance"; b14b |
| 3, live = replay blind to a panic | b1's first commit, with `eqLive`'s sinks |
| 4, five tests of the design | b9 `TestPatternLostDiscardPanics`, `TestPatternDerivedTimers`; b10 `TestPatternNumbers`; b12 `TestPatternPanicReset`; b14a, the failed output |
| 5, nothing proves an expected value before b13 | b7 and b8, the comparer, the two counters, the table; b12, the run before the switch |
| 6, no pattern on records dated ahead | b14a, the fixed recording and the generator |
| 7, no first alert through the public API | b14a, `TestKillSwitchAlertsBeforeStop` |
| later: shards, purge, suppression, K22; `Driver.Step`; L6 | b14a; b14b, `TestPatternProgress` without L6 |
| later: the whole `RuleStats` per row | b7 and b8; lines 1 and 2a |

None was rejected.
