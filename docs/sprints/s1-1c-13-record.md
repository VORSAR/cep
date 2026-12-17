# S1.1c-13 — sprint record

**Sprint:** S1.1c-13 — the tests' level, home and name · **Routine:** full, no semantics panel ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-plan-check), 1) · **Size:** ≈ 26 SP as sized against the 2-week cap · **Branch:** `s1-1c-13/integration` (PR #82)
**What to build and how each item is proven:** [the plan check §12](s1-1c-13-plan-check.md#12-the-card) · **How it runs:** [the plan check §1](s1-1c-13-plan-check.md#1-routine-shape-waves) · **Process:** [00-sprint-model.md](00-sprint-model.md)

*This record holds the plan check, the owner's decisions at the gates, every proof as it is made, the done-done checklist and the retro. Status stays in code and git.*

***Close-out draft, first written on 2026-12-16 on `main` @ e1c7b2e2, brought up to date on 2026-12-17 on `main` @ bed5a06e (cf5520f1 and #88) while the sprint runs.** "OPEN:" marks a fact not known yet or an answer not given yet; no OPEN may be left at G5. An open pull request's commits are named by their subject, because a rebase changes their shas.*

---

## Plan check (step 0)

The full plan is [s1-1c-13-plan-check.md](s1-1c-13-plan-check.md) (v2), drafted read-only from `main` @ 6072b817.
- **Blind reviews of v1** ([architecture](../reviews/s1-1c-13-plan-check-architecture.md): 2 blockers, 8 should-fix, 5 later; [QA](../reviews/s1-1c-13-plan-check-qa.md): 1 blocker, 13 should-fix, 3 later). The three blockers: merges and removals had no proof, though [2026-11-20's decision 4](decisions.md#owner-decisions-2026-11-20--s11c-7s-plan-check) requires one; the move proof compared only the moved code, so a move could drop goleak, a stress row or a helper's meaning; a split empties a coarse stress id in `gate/timing.json` silently. Every finding is dispositioned in v2's §10.
- **What the plan did not know at first** (§0): almost no end-to-end scenarios exist (one whole file and parts of four); the import law forbids most of the moves v1 planned (`conformance` is public-only, runtime's tests import no other internal package, G6-31's test lives in playback by that law); 27 Python test modules import another test module; S1.1c-12's rate puts the Go renames past 100 commits in one pull request.
- **The measurement behind §0:** six read-only agents against a GitNexus index of the sprint tree, one JSON line per test file or finding (531 test files, 4,803 tests; 701 finding rows; 16,132 references outside the tests); the coordinator re-checked the strongest claims by hand and by a run (`io/inmemory` 97.1 % → 88.2 % without its five app-driven tests), and both reviewers re-derived the counts. The JSON lines seed the classification table's first columns.

## Decisions at the gates

**The plan check — the owner, 2026-12-04** ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-plan-check); twelve answers, ten as recommended): the full loop without the semantics panel; one sprint in four pull requests; semantics and document checks that need internal packages stay there; `io/inmemory`'s app-driven tests and the two replay tests stay as unit tests; **all 169 G7 comment findings in tests fixed here (≠ R)**; names with sprint ids as data renamed; **the coordinator re-anchors `gate/nets.json` (≠ R)**; runtime's tests may import parser, validate and plan; G6-31 closed; copies across packages stay; the scenario package gets the root's checks.

**During W0 — the owner, 2026-12-04** ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table); three answers, two as recommended): **the findings that change a test's body are done here, each with a plant proof in its own commit (≠ R)**; `conformance/` gets the root's goleak and nightly race checks; every history id in a test comment is fixed (about 845 lines, a rough scan). The size grows from ≈ 26 to ≈ 31 SP (inferred); W0's commit plan says whether a pull request must be cut again.

**During W0, the second batch — the owner, 2026-12-04** ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table-the-second-batch); seven answers, all as recommended): pytests floors move in the same commit through integer `edits`; `TestRatePurgeStartsFreshAnchor` to plan with `internal/clock` in plan's test imports; history ids in test failure messages and labels fixed as string edits; PR 3 cut in two if its plan passes 85 commits; the weaker race test removed (carried-G2-111 reversed); the `test_semantics.py` comment commit kept; the proofs wrapper's tests in one `gate/proofs/tests/test_row.py`.

**Comments PR and table reviews — the owner, 2026-12-04** ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-comments-pr-and-the-table-reviews); five answers, all as recommended): production comments' history ids fixed here too; comment commits squashed per package; the comment fixes in their own (fifth) PR now; validate, event and plan gain goleak and a 20-run nightly race row; PR 4 may be cut in two.

**W3 floors and the wider early W1 — the owner, 2026-12-04** ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-w3-floors-and-the-wider-early-w1); two answers, both as recommended): W3's lanes stay parallel and the coordinator moves each pytests floor as it picks their commits; the coordinator's first W1 commits (goleak and nightly race rows for conformance, the scenario package, validate, event and plan) and lane TS start before G1.

**Design re-review and the sprint's size — the owner, 2026-12-04** ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-re-review-and-the-sprints-size); four answers, all as recommended): one sprint, with TG split into TG-a and TG-b and TP into TP and TL; every body change carries a plant; `executor.py` and `test_semantics.py` lose their history ids; the merged comments branch is deleted.

**G1 questions, the first batch — the owner, 2026-12-04** ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch); eight answers, seven as recommended): every kept assertion beside changed code planted; **G3-164 rewritten with 23 plants (≠ R)**; the dry run a sample plus negative rows, its branches pushed; naming rules 11–14 and the level rule approved; five name forms and 124 topics; the four W1 test modules renamed; about 50 data-named constants renamed.

**G1 passed — 2026-12-05** (the owner's rule: no blocker after the last fix; [decisions](decisions.md)): the design note v6.1 after five blind review rounds (v1–v5 architecture and QA; a narrow check of v6's four blocker fixes; its one blocker N1 fixed in v6.1 by the owner's answer). Every blocker went to the owner; the should-fix findings are fixed in the note. Lasting rules: docs/development/naming.md (rules 11–14) and testing.md ("Where a test lives"), approved at G1.

**2026-12-06 to 2026-12-15:** the scope-down is under [Scope changes](#scope-changes); the answers that followed, up to "The order of the work and the agent count", stand below it [in the same section](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built).

**Tests that depend on each other, #90's merge and two Python questions — the owner, 2026-12-16** ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), the paragraph of that name; four answers, three as recommended): no Go test may depend on another, shown by a nightly row that runs each alone and each package shuffled, and by the same runs in the proof of a commit; #90 merges once its review's second half finds nothing that touches cep's real code, its open findings forwarded to a follow-up pull request (#100); **the gate refuses program text that imports a real support module too (≠ R)**; `RaceRow` moves to a support module.

**The merges after #90's review, #100's findings and the last history names — the owner, 2026-12-16** ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), the paragraph of that name; four answers, two as recommended): #90 merges with QA90-13 to -19 fixed in #100; #98 first, then #85, #86 and #87 once QA90-13 is fixed and their nine moves pass the fixed tool; **all twelve QG2 findings fixed before #100 merges, then one short check (≠ R)**; **every test name that still tells history renamed by hand first, then the naming rule on with no exceptions (≠ R)**.

**The last merges, the open survey findings and the file names — the owner, 2026-12-17** ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), the paragraph of that name; six answers, four as recommended): #99 merges with QB99-1 forwarded to a follow-up (#108) before the sprint closes; **of 139 survey findings with no end, the 33 should-fix are fixed in this sprint and the 106 later go on one list that every S4.x sprint picks from (≠ R)**; the 44 badly named test files renamed, moved or given a topic, and the check switched on; **all eleven QC findings fixed in #100 (≠ R)**; G8-17 and G8-163 rejected with their reasons; the 30 [plant exceptions](#plant-exceptions-approved-on-2026-12-17) approved.

**Outside the sprint, at G1's close (2026-12-05):** the 15 `golangci-lint` entries of `tools/allowlists/vulns.json` (expiry 2026-12-14) are not renewed now; upstream's latest release is still v2.15.0.

**At G0 — 2026-12-04:** the marker commit 579511a3; main's CI green on #81's merge 6072b817 (the owner's report).

## How it runs

As [the plan check §1](s1-1c-13-plan-check.md#1-routine-shape-waves): W0 (the table, its commit plan and the design note; G1) → W1 (TG, TP, TS) and its break-it → PR 1 (#82) → the dry run → W2 (six lanes) and W2s → PR 2, PR 3 → S4, W3 (five lanes) and W3s → PR 4. Up to six agents at once.

## Pull requests

Times are the merge's, in UTC; each was rebased onto `main`.

| PR | Merged | Commits | What it holds |
|---|---|---|---|
| #83 | 2026-12-04 14:00 | 55 | Test comments, then production comments, say what the code does, without history ids |
| #84 | 2026-12-04 16:15 | 31 | The same, part 2 |
| #82 | 2026-12-12 18:04 | 8 | PR 1: the sprint marker, the plan check, the design note and its reviews; the two proofs of schema-2 maps, `testlist` under maps, the ledger as built, the naming and import rows (built, not registered), the fuzz seed check, the new goleak and nightly race rows |
| #92 | 2026-12-15 15:26 | 14 | The `testlist`, Python proof and parity fixes the lanes needed; the owner's answers of 2026-12-09 to 2026-12-13 |
| #93 | 2026-12-15 17:38 | 7 | The gaps #92's blind review found (QA92) |
| #94 | 2026-12-15 17:54 | 4 | A CPU hog that died early leaves no other running; macOS's EPERM read as "nothing left to stop" |
| #95 | 2026-12-15 18:15 | 3 | The owner's answers of 2026-12-13 and 2026-12-15 |
| #96 | 2026-12-15 18:56 | 5 | The gaps #94's blind review found (QA94) |
| #97 | 2026-12-16 07:40 | 1 | The owner's answers of 2026-12-16 |
| #90 | 2026-12-16 08:09 | 66 | No start-up side effects in cep's Go code (`startup-effects`, in the `archcheck` row), and the Go move proof that relies on it |
| #98 | 2026-12-16 08:45 | 64 | PR 2a: the root's, io's, runtime's and playback's tests, first half |
| #85 | 2026-12-16 09:14 | 50 | PR 2b: the second half, the scenario package's tests and five moves between packages |
| #86 | 2026-12-16 09:20 | 73 | PR 3a: clock, expr, metrics, model, partition, plan, table, text and validate |
| #87 | 2026-12-16 09:28 | 62 | PR 3b: event, parser, conformance and the tools |
| #103 | 2026-12-17 04:59 | 1 | `TestHandleReachesNoModel` walks the runtime after its goroutines have returned: a race in the test, seen once in a nightly |
| #101 | 2026-12-17 05:00 | 1 | Six comments and a backlog row name the test files that exist now |
| #99 | 2026-12-17 06:17 | 57 | Test code reaches another test module only by importing it (`testreach`), and the Python move proof that relies on it |
| #104 | 2026-12-17 06:17 | 9 | The last eleven history names in the Go tests, and a test's environment marker |
| #88 | 2026-12-17 11:47 | 69 | PR 4: the gate's Python tests (support, runner, bench, drivers, toolchain, canary, CI, hooks, coverage); it holds #89's commits too |
| #89 | closed 2026-12-17 | 0 | PR 4b, merged inside #88 |
| #100 | OPEN | 69 | The gaps that the reviews of #90 and of itself found in the Go move proof, and the nightly `test-order` row. Waits for a green gate run, the re-proof of the Go commits with its last version and the check of the QC fixes |
| #102 | OPEN | 98 | PR 4c: shared Python helpers into support modules, the last moves and names, the semantics checks' labels. Waits for the re-proof of its commits |
| #105 | OPEN, on #102 | 23 | `testnames`, `testimports` and the file-name check on, with no exceptions; 13 files renamed or moved, 14 topics. Gate green at 68464724 (run 50041614587) |
| #106 | OPEN | 23 | The Go half of the 33 should-fix survey findings. Re-proven at f1fe81dc (run 50010493451); three commits came after |
| #107 | OPEN, on #102 | 20 | The Python half. Its gate run 50011616097 is red only because one macOS job never got a runner |
| #108 | OPEN | 4 | QB99-1 to -3: the Python proof sees a test that reaches a changed helper or test indirectly. Waits for the re-proof of the Python commits with it; its gate run 50043080434 is red for the reason #107's is |
| This close-out | OPEN | | This record, the [survey findings](s1-1c-13-findings.md), the reviews and the owner's answers |

Outside the sprint: #91 (2026-12-13, 4 commits), golangci-lint v2.16.0 and Go 1.27.5 ([owner](decisions.md#owner-decisions-2026-12-12--outside-the-sprint-the-linters-advisory-and-the-macos-runners)); #109 (OPEN, 1 commit), the macOS jobs on the project's own Mac while its runners are up.

## Measured results

*(filled as the waves land: each acceptance line's proof, as a number)*

- **The new nightly race rows' walls** (20 race runs of one package, the first nightly on the branch, run 47351544949; the local provisional walls in brackets): race-stress-conformance 16.9 s (5.7), race-stress-validate 60.8 s (89), race-stress-event 981.9 s (776), race-stress-plan 25.3 s (42). Each go timeout is at least 3 × its wall: event's rises from 39m to 50m (timeout_s 3180); the others keep 5m (480). The run's `pytests` job was never given a macOS runner (GitHub's capacity notice), so its failed jobs were re-run.

### The acceptance lines ([the card](s1-1c-13-plan-check.md#12-the-card)), checked on `main` @ cf5520f1 and again on bed5a06e, with #88

The tree of bed5a06e is the one that #88's last gate run judged (49991126042, green); cf5520f1's own run is 49990668642, green.

| # | Line | State | Evidence |
|---|---|---|---|
| 1 | Every test file has a row, lives where it says, and is named for a production file or a listed topic | **not met; waits for #105** | The table is not committed ([owner, 2026-12-06](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), 8), so only the names are checked. `testledger.name_faults`, run by hand, names 64 files on cf5520f1 (42 Python, 22 Go), 55 on bed5a06e (33, 22), 46 on #102 and none on #105, whose `TreeNames` test holds the whole tree to the rule |
| 2 | No history name in a test or support module | **not met; waits for #102 and #105** | `gate/runner/testnames.py`, run by hand: 110 hits on cf5520f1, none in Go since #104; 33 on bed5a06e; none on #102. The row is registered in #105 only (PASS, 629 files, run 50041614587), with no exceptions ([owner, 2026-12-16](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built)) |
| 3 | No Python test or support module imports a test module | **not met; waits for #102 and #105** | `gate/runner/rows/testimports.py`, run by hand: 39 imports on cf5520f1, 33 on bed5a06e, none on #102. The row is registered in #105 only (PASS, 254 files, the same run) |
| 4 | Every commit keeps what each test checks and what runs it | **met for the Go commits of #98, #85, #86 and #87 and for #88; open for the rest** | CI re-proves every commit ([owner, 2026-12-06](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), 5). Go: all 249 commits passed with #90's proof (runs 49751787233, 49752096749, 49752161548, 49757345210) and with two later states of #100's (49764522281 at 772bf86c, 49989685047 at 2d378735). #88: all 69 passed with #99's proof (49991168381). #104: one map; the other renames, which the proof refuses, were checked by putting the old names back and by 18 plants (its description). #102: 96 of 98 passed (49992253255); the two others change the semantics checks' labels and the row's docstring, forms that run's script did not know. OPEN: the Go commits with #100's last version; #88, #102 and #107 with #108's; #106's last three commits; where the coordinator's comparison of plants with touched checks is recorded |
| 5 | The scenario package imports only public packages | **met** | `tools/importcheck/rules.json`'s entry, pinned by `tools/archcheck/scenariorule_test.go`; `archcheck` PASS, 366 files, in both runs |
| 6 | Each package keeps its floor from its own unit tests | **met** | `coverage-inclusion` PASS, covered 16, in both runs; at T4 on each earlier head: 49751641655 (#98), 49756800048 (#85), 49761891461 (#86), 49762942139 (#87). #105 (50041614587), #102 (49992158118) and #106 at f1fe81dc (50010356634) pass too. OPEN: the open pull requests' last heads |
| 7 | Every survey finding has one disposition | **not met; two findings have none** | [s1-1c-13-findings.md](s1-1c-13-findings.md) lists all 878: 708 fixed, 62 of them in #102, #106 or #107, 50 forwarded, 12 rejected, and the 106 rated later on the list for the S4.x sprints ([owner, 2026-12-17](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), 2). OPEN: G4-23 and G4-24, two drivers' file names and homes, being finished on `s1-1c-13/fix33-left`; the list with these numbers is on `docs/s1-1c-13-findings` |
| 8 | No net escapes: the nightly `nets` job green on each branch before its merge | **missed for #98, #85, #86, #87 and #88; open for the rest** | No nightly ran on the heads that merged. After the Go merges, `nets` is green on `main` @ e1c7b2e2 (49776408595, all 22 jobs green) and on cf5520f1 (50020846518). #88's commits were in #102's nightly of 2026-12-16, before both were rebased: `nets` green (49778802723, at 2de4ea54). #100 at c938d012: all 23 jobs green (49991946868). OPEN: the first nightly on `main` with #88; a nightly on the last heads of #100, #102, #105, #106 and #107 |
| 9 | No old name left in a live file | **not met; waits for #102 and for three fixes that no open pull request holds** | The seven mentions found on e1c7b2e2 are gone (#101). A scan of bed5a06e's live files for the 88 test files and 351 Go tests that the sprint removed or renamed, sample data aside, finds four: line 210 of `gate/runner/tests/test_breakit_s11c2.py` names `breakit_s11c2_test.go` (gone in #102); OPEN: line 5 of `internal/validate/grouped_keys_test.go` names `TestStatic`, line 194 of `tools/shape/main_test.go` names `TestLoweringCodes`, and `SLOWEST_CI_ENTRY_S` in `gate/bench/tests/test_load.py` still has `TestIngestFlagDeclaredStream`. `PAST_SITES` in `gate/bench/rename_reach.py` names old files on purpose and goes at this close-out |
| 10 | Every fuzz seed directory names its target | **met** | `gate/runner/tests/test_rows_gofuzz_corpus.py`, in the `pytests-runner` job, green in both runs. #100 adds that a moved target takes its seeds with it |

## Test material

*(filled in W0 and W1: the table, the maps, the planted cases)*

### Plant exceptions approved on 2026-12-17

A changed check needs a plant that turns it red. The owner approved these lines without one ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), "The last merges, the open survey findings and the file names", 6). W3s-117, -127, -128 and -129 are in #107, the others in #106. They are 27 lines and count as 30: W3s-117's two and W3s-127's one are listed for both sides of their commit. The line numbers are those of the map's own commit. Earlier exceptions are in [decisions.md](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built).

| Map | File: lines | Reason |
|---|---|---|
| W3s-117 | `gate/runner/tests/test_vulns_row.py`: 499, 501 | checks the corrupted zip the test itself makes; only test code builds it, so no change of the code under test reaches it |
| W3s-127 | `gate/proofs/drivers/test_tripwire_planted.py`: 65 | counts the plant's anchor in the engine's test helper rule_corpus_helpers_test.go, a test file, which no plant may change |
| W3s-128 | `gate/runner/tests/test_apidiff.py`: 175, 176, 178, 187, 188, 189, 199, 201 | a git command of the test's own set-up, which fails only when git itself does; no change of the code under test reaches it |
| W3s-128 | `gate/runner/tests/test_apidiff.py`: 179, 190, 202 | runs the row and waits for it, which can only error or time out, never fail; the assertions on its reason below have their plants |
| W3s-129 | `gate/runner/tests/test_summarize.py`: 187, 318, 325, 333 | writes the test's own registry file, which only an error can stop; no change of the code under test fails it |
| W3s-137 | `internal/playback/rule_expression_overflow_test.go`: 88 | streamIndex looks up OL, OM, OD and OP, which checkOverflowRun has just looked up in the same program, so a missing stream fails there first |
| W3s-137 | `internal/playback/multipart_keys_test.go`: 330 | comparableRuleStats reads the replay's rules, which the comparison with the live run has just read, so a missing row fails there first |
| W3s-137 | `internal/playback/multipart_keys_test.go`: 335 | streamStatsOf reads the replay's streams, which the comparison with the live run has just read, so a missing row fails there first |
| W3s-137 | `internal/playback/rule_expression_overflow_test.go`: 161 | streamIndex looks up OS, OW and OP, which checkOverflowRun has just looked up in the same program, so a missing stream fails there first |
| W3s-138 | `internal/playback/multipart_keys_test.go`: 330 | comparableRuleStats reads the replay's rules, which the comparison with the live run has just read, so a missing row fails there first |
| W3s-138 | `internal/playback/multipart_keys_test.go`: 335 | streamStatsOf reads the replay's streams, which the comparison with the live run has just read, so a missing row fails there first |
| W3s-138 | `internal/playback/multipart_keys_test.go`: 98 | no log of this test holds a tick, so the live run ticks nothing |
| W3s-150 | `internal/validate/operands_test.go`: 296, 326 | calls posOf, which fails only when its token is absent from the test's own source text; no mutation of production code reaches it |

## Scope changes

- **2026-12-04, during W0** ([owner](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table)): in — the findings that change a test's body (about 20, each with a plant proof), every history id in test comments (about 845 lines, beyond the 169 G7 ids), `conformance/`'s goleak and nightly race checks. Size ≈ 26 → ≈ 31 SP (inferred); nothing moved out.
- **2026-12-04, during W0, the second batch** ([owner](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table-the-second-batch)): in — history ids in test failure messages and table labels (string edits); the table counts 68 body changes, not about 20. Size ≈ 31 → ≈ 35 SP (inferred); PR 3 may be cut in two before its wave.
- **2026-12-04, the comments PR and table reviews** ([owner](decisions.md#owner-decisions-2026-12-04--s11c-13s-comments-pr-and-the-table-reviews)): in — history ids in production comments (from S1.1c-15); goleak and nightly race rows for validate, event and plan; a fifth pull request for the comment fixes. S1.1c-15 shrinks by the production comments.

- **2026-12-04, design re-review** ([owner](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-re-review-and-the-sprints-size)): W1 measured at ≈ 20 SP (plan ≈ 6); the sprint ≈ 35 → ≈ 49 SP (inferred); TG and TP split before they start; in — the history ids of `docs/language/checks/executor.py` and `test_semantics.py`.
- **2026-12-06, the scope-down** ([owner](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built)): out — the ledger's enforcement (the plant runner's proof mode, the whole-table mode, the committed tests table), the tools' break-it and the dry run; in — a pilot lane (G1), the coordinator's re-run of every commit's proof and listing per pull request, a no-production-change check per pull request; PR 1 squashed by tool area; the refactor is 307 commits in five pull requests. Not built and listed: `testlist`'s wider Python listing (`docs/language/checks/test_semantics.py`), the Python proof's judgement of a literal's `test` key (`testlist` names a wrong one as a lost subtest), the commit order of maps in the re-anchor pairs.
- **2026-12-16 and 2026-12-17** ([owner](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built)): in — every Go test run alone and shuffled, as a nightly row and in the proof (#100); the last history names renamed by hand and the naming rule on with no exceptions (#104, #102, #105); the file-name check on (#105); the 33 should-fix survey findings with no end (#106, #107). Out — the 106 later ones, to the S4.x sprints.

## Findings

The plan check's are in [its §10](s1-1c-13-plan-check.md#10-reviews-of-this-plan-check); the design note's and the table's in their reviews in [docs/reviews](../reviews/). Below, each later blind review. A sha is on `main` unless its section says otherwise; a fix on an open pull request is named by the pull request and, in quotes, by its commit's subject or a part of it. "Proposed" is the draft's word where no disposition is recorded yet. The reviews of #90, #93, #94, #99, #100 and of the late Go fixes are in [docs/reviews](../reviews/) (`s1-1c-13-pr…-qa.md`, `s1-1c-13-late-go-fixes-qa.md`). The earlier reports, behind the PR1B, RULES, RR, RR2, QA92, R, ARCH-G, QA-G, ARCH-L, QA-L, ARCH-P and QA-P rows, are there too, each linked above its table.

**The tools of PR 1** ([QA](../reviews/s1-1c-13-pr1-qa.md), 2026-12-06), fixed inside #82; the shas are on `s1-1c-13/w1-history`, since #82 was squashed by tool area:

| Finding | Severity | End |
|---|---|---|
| QA-1 and -2, -3, -4, -5, -6, -11 | blocker | fixed, 565e7fba, dbfa3dec, 55892db6, 5c5eeb97, 24f87201, 3ce9c855 |
| QA-7, QA-9 | should-fix, later | fixed, 55426a0c, b5752361 |
| QA-8, QA-10 | should-fix, later | OPEN: no disposition recorded; waits for the owner's word |

**The Go proof** (tools/astequal, tools/archcheck/startupfx; [PR1B](../reviews/s1-1c-13-pr1b-qa.md), [RULES](../reviews/s1-1c-13-start-up-rules-qa.md), [RR](../reviews/s1-1c-13-start-up-rules-recheck-qa.md), [RR2](../reviews/s1-1c-13-start-up-rules-recheck-2-qa.md)):

| Finding | Severity | End |
|---|---|---|
| PR1B-1, -2 | blocker | fixed, e78dbd2e |
| PR1B-3 | blocker | fixed, 3d63ac07 (the owner's 2026-12-10 rule), then replaced by the start-up rule, 7289376d |
| PR1B-4 | should-fix | fixed, d0dbd54e |
| PR1B-9, -10 | later | OPEN: proposed forwarded, S1.1c-15; waits for the owner's word |
| RULES-1 to -6 | blocker | fixed, b9a90f29, 522b68ea, 38ae0702, 217af825, dbffd919, 7742b573 |
| RULES-7, -8 | later | rejected: the behaviour is right as written, d4dcecaa and a38ca4b8 say why |
| RR-1 to RR-7 | blocker | fixed, 4490bc17, da3e4478, 56e8d4ed, 0a2b0311, 30316f51, 3de8f26e, 4d351afb |
| RR-8 | should-fix | forwarded, S1.1c-15 (owner, 2026-12-13) |
| RR2-1 to -6 | blocker | fixed by the rule that replaced the analysis: 7289376d, 8061d05e, 885655f9 |
| RR2-7 | should-fix | in part: `fmt.Errorf` values accepted; imports with start-up work still refused, the owner's rule |

**#90** ([first half](../reviews/s1-1c-13-pr90-qa.md), [second half](../reviews/s1-1c-13-pr90-second-half-qa.md)); the open findings were forwarded past #90 to #100 with the owner's consent (2026-12-16):

| Finding | Severity | End |
|---|---|---|
| QA90-1 | blocker | fixed in #100, by the [owner's answer of 2026-12-16](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built): every test runs alone and shuffled, each night ("the nightly test-order row is registered") and in the proof of a commit ("testlist runs each touched Go package's tests alone and shuffled"). The check of shared writes stays as a second net and now accepts a shared variable "only when each use of it is a read this check follows" |
| QA90-2 | blocker | fixed in #100, as QA90-1: those runs cover splits, merges, removals and body changes too |
| QA90-3 | blocker | fixed in #100: "a merge, a removal or a body change is refused when a test binary links or orders other packages with start-up work" |
| QA90-4 | blocker | fixed in #100: "a //go:debug line is a finding, as a //go:linkname is" |
| QA90-5 | blocker | fixed in #100: "an initialiser that reads a library's variable some library may change after it is set is refused" |
| QA90-6 | blocker | fixed in #100: "every commit that changes a Go file is proven only from a tree with no start-up effect" |
| QA90-7a | blocker | fixed in #100: "a move is refused when the moved code opens a file of its directory by any name, runs a command there, or holds its type's name" |
| QA90-7b | should-fix | rejected as a written limit (#100's description); its working-directory part is fixed since, as QC-6 |
| QA90-8 | question | answered ([owner, 2026-12-16](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built)): running each test alone covers it; since QC-10 a move of a test that sets such state is refused too |
| QA90-9 | should-fix | fixed in #100: "arriving variables whose values depend on no place in the order may arrive in another"; "an initialiser that reads a variable of an imported package alone may stand at any place of the order" |
| QA90-10 | should-fix | fixed in #100: "a library function that only reads a shared table it is given is no writer of it" |
| QA90-11 | later | OPEN: proposed forwarded, S1.1c-15; waits for the owner's word |
| QA90-12 | later | fixed in #100: "a side keeps no package sources and no import list read from types"; "the order check knows no initialiser a method may read" |
| QA90-13 | blocker | fixed in #100: "a moved declaration is compared by every field of its syntax tree" |
| QA90-14 | blocker | fixed in #100: "a fuzz target that moves or takes another name carries its seed corpus" |
| QA90-15 | blocker | fixed in #100: "a moved, copied or merged constant keeps its value and type" |
| QA90-16 | blocker | fixed in #100: "a moved, copied or merged declaration keeps the //go: lines the compiler reads for it" |
| QA90-17 | blocker | fixed in #100: "a parser definition whose method reads a variable of its package's test files is refused" |
| QA90-18 | blocker | fixed in #100: "a move between two TestMains is judged by what each reaches of production code" |
| QA90-19 | blocker | fixed in #100: "a move is refused when a test file gives a production type a method" |
| QA90-20 | later | OPEN: proposed forwarded, S1.1c-15; waits for the owner's word |

**#100** ([QA](../reviews/s1-1c-13-pr100-qa.md)); the owner had all twelve fixed before the merge (2026-12-16):

| Finding | Severity | End |
|---|---|---|
| QG2-1 | blocker | fixed in #100: "a proof is refused over a Go file with a line comment"; "the proof refuses a moved method that only a library's type gives after the move" |
| QG2-2 | blocker | fixed in #100: "a move or a copy onto a type whose methods are not the source's is refused"; "a copy that gives a type of the destination another method is refused" |
| QG2-3 | blocker | fixed in #100: "a write through what a library or a production function hands on, or runs of what it is given, is a write of the shared variable" |
| QG2-4 | blocker | fixed in #100: "a move to another package of code whose meaning an unexported name decides is refused" |
| QG2-5 | blocker | fixed in #100: "a moved test's command is refused unless it is given at once a directory that is never empty and no package's" |
| QG2-6 | blocker | fixed in #100: "the test-order row gives every run an empty temporary folder and names the test that leaves its package's directory changed" |
| QG2-7 | blocker | fixed in #100: "the test-order row refuses a test that runs other subtests alone than in a seed's order" |
| QG2-8 | blocker | fixed in #100: "a renamed, moved or split file that go no longer builds as it did is refused"; "a file's platforms are read in one place, as go reads them" |
| QG2-9 | blocker | fixed in #100: "a moved test that asks for its directory, its environment or its binary's name by another function is refused" |
| QG2-10 | blocker | fixed in #100: "a move between two TestMains that read their own name, or ask for an unexported one, differs" |
| QG2-11 | should-fix | fixed in #100: "the test-order row refuses a listing it cannot read, a test the listing does not name and a test file the build leaves out" |
| QG2-12 | later | fixed in #100: "a moved test's text is a path only where the code opens it or hands it to code that may"; "the test-order row runs a package of up to 60 tests in nine shuffled orders"; "a KILL of the test-order row ends its test binaries and removes their folder" |

**#100, the check of those fixes** ([QA](../reviews/s1-1c-13-pr100-recheck-qa.md)); the owner had all eleven fixed in #100 (2026-12-17). OPEN: the check of these last fixes, under way on 2026-12-17:

| Finding | Severity | End |
|---|---|---|
| QC-1 | blocker | fixed in #100: "a moved test's text of a path's shape is a path or unsure unless the code is known only to print or compare it" |
| QC-2 | blocker | fixed in #100: "production code that opens what it is given with os.DirFS, a command or a command's Dir counts as opening a file" |
| QC-3 | blocker | fixed in #100: "a moved test and another may share a package-level variable only when each use of it is a read this check follows" |
| QC-4 | blocker | fixed in #100 by the same commit as QC-3 |
| QC-5 | blocker | fixed in #100 by the same commit as QC-3 |
| QC-6 | blocker | fixed in #100: "a moved test or a TestMain whose production code asks for its working directory, runs a command in it or opens a relative name is refused" |
| QC-7 | blocker | fixed in #100 by the same commit as QC-3 |
| QC-8 | should-fix | fixed in #100: "exec.LookPath, os.Chown, os.Lchown and io/ioutil's temporary files open the path they are given" |
| QC-9 | should-fix | fixed in #100: "an edit of text the moved code compares differs when that code opens another file by name"; "a bare name edited where production code may open it, or only compare it, differs" |
| QC-10 | should-fix | fixed in #100: "a move is refused when the moved test, or a test beside it, sets the environment, the working directory or the standard logger for the whole process" |
| QC-11 | later | fixed in #100: "the test-order row names the test that writes a file outside its package's directory, one git ignores too" |

**The Python proof and `testlist`** (gate/bench, gate/runner's reach rule; [PR1B](../reviews/s1-1c-13-pr1b-qa.md), [QA92](../reviews/s1-1c-13-pr92-qa.md)):

| Finding | Severity | End |
|---|---|---|
| PR1B-5, -6, -8 | blocker, should-fix, should-fix | fixed, e321f7d6, bcd4af4f, 67d3d39f |
| PR1B-7 | later | fixed, c18083af |
| QA92-1 to -4 | blocker | fixed, 2d29d1e9, fbde2bc3, c18083af, 9b2d784b |
| QA92-5, -8 | should-fix | fixed, 0399f6e6, c18083af |
| QA92-6 | later | fixed, 56abd026 |
| QA92-7 | later | fixed, 094676e5 "the move proof stops guessing from strings, and asks of every import whether it brings a test": the search it found fault with is gone; a `sys.modules` reached by another name is refused since da9a46b9 and 3e3444b4, as QA93-1 |
| QA92-9, -10, -11 | later | OPEN: no disposition recorded; waits for the owner's word |

**#93** ([QA](../reviews/s1-1c-13-pr93-qa.md)); every fix but QA93-14's is in #99:

| Finding | Severity | End |
|---|---|---|
| QA93-1 | blocker | fixed by banning the pattern, da9a46b9 "test code reads a test module only by importing it, and loading one only binds names", checked on both sides of a commit, 3e3444b4 "the move proof judges a commit only when both its sides keep the reach rule"; forwarded past #93 to #99 with the owner's consent (2026-12-15) |
| QA93-2 | blocker | fixed, as QA93-1 |
| QA93-3 | blocker | fixed, as QA93-1 |
| QA93-4 | blocker | fixed, da9a46b9, as QA93-1: module-wide set-up is banned |
| QA93-5 | blocker | fixed, as QA93-1 |
| QA93-6 | blocker | fixed, as QA93-1: relative and star imports are banned |
| QA93-7 | question | answered (owner, 2026-12-15): computed names are banned, as QA93-1 |
| QA93-8 | should-fix | fixed, 094676e5 "the move proof stops guessing from strings, and asks of every import whether it brings a test" |
| QA93-9 | should-fix | fixed, 094676e5, as QA93-8, and 9c484cd8 "the move proof sees a reader outside the rule's scope, and a class with tests a split imports" |
| QA93-10 | later | in part: the patched functions and the constants bound again are refused since da9a46b9 and 3e3444b4, as QA93-1. OPEN: a `str` subclass given to `os.path.basename`; proposed forwarded, S1.1c-15; waits for the owner's word |
| QA93-11 | later | OPEN: proposed forwarded, S1.1c-15; waits for the owner's word |
| QA93-12 | later | fixed, 130d922b "the reach rule refuses a string that goes through a test module to what it imported" and 0083063f "the reach rule refuses a program in a string that imports a support module too" (owner, 2026-12-15 and 2026-12-16) |
| QA93-13 | later | OPEN: proposed forwarded, S1.1c-15; waits for the owner's word |
| QA93-14 | later | fixed, 6c35dda4 "the owner's answers of 2026-12-13 and 2026-12-15" |

**#99** ([QA](../reviews/s1-1c-13-pr99-qa.md)), fixed inside #99:

| Finding | Severity | End |
|---|---|---|
| QA99-1 | blocker | fixed, 6506c568 "a move or copy of a name its module binds more than once is refused" |
| QA99-2 | blocker | fixed, fef81cb7 "a body change takes a helper only its listed tests use, whatever way another test may use it" and 0c1aad6e "a listed test that another test runs changes only with that test listed too" |
| QA99-3 | blocker | fixed, 5fdc7c97 "a split is compared with its names resolved" |
| QA99-4 | blocker | fixed, fef81cb7, the same rewrite as QA99-2 |
| QA99-5 | blocker | fixed, 59d53677 "a class that may hold a test is neither re-pointed nor copied into a support module" |
| QA99-6 | blocker | fixed, 3e317620 "a move whose objects read a name their module deletes, binds again or imports below them is refused" |
| QA99-7 | should-fix | fixed, 81f04b4b "a past finding of the reach rule is accepted in its own function, as often as it stood there" |
| QA99-8 | should-fix | fixed, 7f4edbc0 "the testreach row refuses a test module run by a child process, and a class set through its instance". OPEN: the other forms are listed as not seen in `gate/runner/testreach.py`'s docstring; no answer says that this is enough; waits for the owner's word |
| QA99-9 | should-fix | fixed, 4a25cb15 "an allowed lookup is waived only for what its reason names" |
| QA99-10 | later | fixed, f5d5f68f "the testreach row ends on names given each other over and over" |
| QA99-11 | later | in part: fixed, 6ccc71e4 "a removal takes a class whole with its last test". OPEN: the split whose import leaves with its base, and the library calls refused at module level; no disposition recorded; waits for the owner's word |
| QA99-12 | later | fixed, 05e81e27 "a Python file whose bytes are not UTF-8, or that names another encoding, is refused" |

**#99, the check of those fixes** ([QA](../reviews/s1-1c-13-pr99-recheck-qa.md)):

| Finding | Severity | End |
|---|---|---|
| QB99-1 | blocker | forwarded past #99 with the owner's consent (2026-12-17); fixed in #108: "a changed helper is an unlisted test's too when that test reaches it through a member it never names" |
| QB99-2 | should-fix | fixed in #108: "the testreach row trusts self and cls only as a method's own first parameter" |
| QB99-3 | should-fix | fixed in #108: "a listed test changes only when no unlisted one may run it by a made-up name or through its class" |
| QB99-4 | later | OPEN: no disposition recorded; waits for the owner's word |
| QB99-5 | later | OPEN: no disposition recorded; waits for the owner's word |
| QB99-6 | later | OPEN: no disposition recorded; waits for the owner's word |
| QB99-7 | later | OPEN: no disposition recorded; waits for the owner's word |
| QB99-8 | later | OPEN: no disposition recorded; waits for the owner's word |
| QB99-9 | later | OPEN: no disposition recorded; waits for the owner's word |
| QB99-10 | later | OPEN: no disposition recorded; waits for the owner's word |

**The gate's processes** (#94, [QA](../reviews/s1-1c-13-pr94-qa.md); R1 to R6 are from the same reviewer's [check of #96](../reviews/s1-1c-13-pr96-qa.md)):

| Finding | Severity | End |
|---|---|---|
| QA94-1 | blocker | fixed, 96c221ac "a stop that lands while the CPU hogs are being killed no longer leaves the rest running" |
| QA94-2 | should-fix | fixed, 80955822 "load.py shows a run's counts and why it is red when a hog died too" |
| QA94-3 | should-fix | fixed, 6666bfce "a hog already reaped gets no signal, pinned by the kills the cleanup sends" |
| QA94-4 | later | forwarded with R6, below; OPEN: its sprint |
| QA94-5 | later | fixed, c09ce63b "the real nets anchors test fails when nets.py crashes after its summary line" |
| QA94-6 | later | rejected: a dead hog fails the run on Linux too, which is right (#96's description) |
| QA94-7 | later | fixed, 5aa09103 "a broken stdout no longer replaces the error of a block that also lost a hog" |
| R1 to R5 | later | forwarded, below; OPEN: their sprint |
| R6 | should-fix | forwarded, below; OPEN: its sprint |

**The Go tests** (#98, #85 to #87; the lanes: [ARCH-G](../reviews/s1-1c-13-go-lanes-architecture.md), [QA-G](../reviews/s1-1c-13-go-lanes-qa.md); the late commits: [ARCH-L](../reviews/s1-1c-13-late-go-architecture.md), [QA-L](../reviews/s1-1c-13-late-go-qa.md)):

| Finding | Severity | End |
|---|---|---|
| ARCH-G-1, -2 | blocker by the brief's scale | fixed, dcbb34a4, 71f93d34; the Python docstring of -2 is QA-L-3 |
| ARCH-G-3 | should-fix | forwarded: a kept name, below |
| ARCH-G-4, -5, -6 | should-fix | fixed, 3025c31e, a48cb38b, 6efc5e03 |
| ARCH-G-7, -8 | should-fix | fixed, c2e80216, ae6cf856 |
| ARCH-G-9 | should-fix | forwarded: the proof refuses the move, below |
| ARCH-G-10, -11 | should-fix | fixed, 1e6de8d4, 5d6612e0, a70989d6 and a83463e6; 95ab6f40 |
| ARCH-G-12 | should-fix | plan's `pq…` fixed, f31f1d71; the others forwarded: kept names, below |
| ARCH-G-13 to -20 | later | forwarded, S1.1c-15 |
| ARCH-G-21 | question | answered: the tools' freeze; forwarded, S1.1c-15 |
| QA-G-1, -2, -3 | should-fix | fixed, 7d9d2edf, ba381fde, a821d603 |
| QA-G-4 | should-fix | 25500c98's exception is a keyed plant now; the other exceptions rejected: the owner had approved them (2026-12-06 to 2026-12-10) |
| QA-G-5 | should-fix | fixed, 7c1e2111 |
| QA-G-6 | later | rejected: the broad plants are broad on purpose |
| QA-G-7 to -10 | later | forwarded, S1.1c-15 |
| ARCH-L-1 to -5 | should-fix | fixed, 96844739; 904bc5dc and 90a884da; f501a913; da2cdae0; 4aee2480 |
| ARCH-L-6, -9 | should-fix, later | fixed, c8b85276, 7237ed4b and 8a6f2da0; 8996a981, 42cd126f, 17f52950 and 64ea05da; `t0`, `fcAB` and `qa-eq` forwarded, below |
| ARCH-L-7, -8 | later | fixed, beacc42e; 16f53afc and 2e10f74e |
| QA-L-1, -2 | should-fix | fixed, a4109933; 3c2aaa83 and 245aca36 |
| QA-L-3 | should-fix | fixed in #102, as QAL2-2 |
| QA-L-4 | later | OPEN: the owner had every QA-L finding fixed ([2026-12-13](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), "The late Go reviews", 1) and no commit fixes this one; waits for a fix or the owner's word |
| QA-L-5 | later | rejected: both checks stand before the first changed statement, so no plant is owed |
| QA-L-6, -7, -8 | later | fixed, 16f53afc; beacc42e; the maps as merged prove |

**The late Go fixes** ([QA](../reviews/s1-1c-13-late-go-fixes-qa.md)):

| Finding | Severity | End |
|---|---|---|
| QAL2-1 | should-fix | fixed, 54e0bd42 "the error-semantics and invisibles-flag tests run on a live harness of their own": the harness refuses a timestamp that RFC 3339 cannot write |
| QAL2-2 | should-fix | fixed in #102, with QA-L-3: "the counted-but-never-run case's docstring names the Go test that holds the same rule" |
| QAL2-3 | later | fixed, 54e0bd42, as QAL2-1 |
| QAL2-4 | later | fixed, 96844739 "the live error-semantics and invisibles-flag tests move from playback to runtime, which they test" |
| QAL2-5 | later | fixed, 16f53afc "runtime's tests may import parser and validate, so they build their programs from rule text": the subject is right as merged |
| QAL2-6 | later | fixed, da2cdae0 "the keyed alert program and its event, which the Sync allocation and rate-limit tests share, join program_helpers_test.go" |
| QAL2-7 | later | fixed, 8a6f2da0 "the Source tests push the one forwarding program's rows and park on one context type" and b430bb90 "the deadline of the Close at a test's end is closeDeadline"; `t0` forwarded, below |
| QAL2-8 | later | fixed, a4109933 "the nightly race-stress-scenario row" |
| QAL2-9 | later | fixed, e1c7b2e2 "the fragments instrument lists fragment_register_test.go beside its sibling topic tests" |
| QAL2-10 | later | OPEN: proposed rejected (a form only; the proof accepts both); waits for the owner's word |
| QAL2-11 | later | fixed: the branches merged in #85 to #87 and #98 without the two conflicts |

**The Python tests** (#88, #102, #105, #107; [ARCH-P](../reviews/s1-1c-13-python-lanes-architecture.md), [QA-P](../reviews/s1-1c-13-python-lanes-qa.md)):

| Finding | Severity | End |
|---|---|---|
| ARCH-P-1, -2 | should-fix | fixed in #102: the shared helpers are in support modules and no import of a test module is left (line 3 above) |
| ARCH-P-3 | should-fix | fixed: in #102 "the docsync driver commits and runs its row through support.commit_and_run" and "the expect driver runs go list through support.tool_executable"; in #107 "the vulns and regen drivers find the pinned tools through support; their own copies go" |
| ARCH-P-4 | should-fix | fixed in #102: "the ruff-row tests name the suppressions row module suppressions_row" |
| ARCH-P-5 | blocker for exit | fixed: in #102 the proofs row's, the drivers' world's, the canary's archive-pins and the smells' go-files tests live with what they test; in #105 "the stop module's tests live with gate/term.py" and "the tests of gate/wait.py, gate/run.py and gate/bootstrap.py live beside the stop module's" |
| ARCH-P-6 | should-fix | fixed in #102: no test module carries a history name (line 2 above) |
| ARCH-P-7 | should-fix | fixed in #102: "two removed-constant checks fail with messages that say what they assert, without a design section" |
| ARCH-P-8, -9, -11, -13, -14 | later | OPEN: no disposition recorded; waits for the owner's word |
| ARCH-P-10 | later | in part: fixed in #102 (for one, "the pytests rows' second planted driver is named for what it is, SECOND_DRIVER") and #107 ("the FIFO tests' hashing thread is hash-call", "the failed stamp write's world is a vulndb- temporary directory"). OPEN: `T09`, `INDENT_07_36` and `LAST_LINE_09`; waits for the owner's word |
| ARCH-P-12 | later | in part: `PythonRowsTest` in #102 ("the pytests rows' world, its passing module and its wrapper command are named for what they hold"). OPEN: bench's `Base`, and `Scan` beside `VulnsScan`; waits for the owner's word |
| QA-P-1 | should-fix | fixed, 06e9ce18 "the gorun tests check a process is gone through support.alive": its plant file now has both plants (`test_gorun.py:84` and `:258`) |
| QA-P-2, -3, -4, -6 | later | recorded: plants keyed, broad or on a neighbour, accepted as such. OPEN: the plants keyed on the thread count wait to be shown to the owner |
| QA-P-5 | later | rejected: the owner approved the class of exception (2026-12-04) |
| QA-P-7 | later | forwarded, S1.1c-15 |

**Seen at the close-out:** a nightly whose failed jobs alone are run again cannot turn green: `strict-gate` asks for every job's records under the new attempt's number (`records-lint-2`), and the jobs that passed at first uploaded theirs under `-1`. Runs 49667483542 and 47351544949 are red for it alone after the re-run. OPEN: proposed should-fix, a backlog row; waits for the owner's word. A re-run of the whole run can: 49776408595 is green on its second attempt.

## Forwarded

| What | To |
|---|---|
| **R6, should-fix, older than the sprint:** a stop raised inside an object's destructor is lost (`gate/term.py:41-47`): Python prints "Exception ignored", later TERMs are ignored, and the program runs on until SIGKILL. Seen once for real | OPEN: the owner's sprint. Proposed: a known issue, S1.1c-15 |
| R1 to R3: `gate/runner/stress.py`'s kill loop can end early on an unexpected `killpg` error, two signals at exact moments, or a signal on another thread; one fix covers all three (catch per hog, go on, raise at the end) | OPEN: with R6 |
| R4, R5, QA94-4: the dead hog is printed while signals are held; `load.py` gives no reason for two kinds of red run with a dead hog; a refused kill waits without limit | OPEN: with R6 |
| RR-8: fresh memory a start-up builder hands to a test helper counts as a shared write (a false refusal) | S1.1c-15 (owner, 2026-12-13) |
| G3-127: `internal/expr`'s `call` helper and the variables built through it | S1.1c-15 (owner, 2026-12-09) |
| ARCH-G-9: `TestFromPlanCarriesNoBlocks` belongs in runtime; the proof reads its `"."` as the package's directory | S1.1c-15 |
| `fragment_test.go`'s split by topic and the merge of `incidentRe` into `arrowBeforeAbsencePattern`; `fragment_research_test.go`'s rename | S1.1c-15 |
| The stale `t0` in `io/inmemory`: #100 lets the proof accept its removal | OPEN: waits for #100's merge |
| `tools/astequal/tokenrule_test.go`'s case labels (`P-E4 …`); `docs/language/checks/test_semantics.py`'s are done in #102 ("the semantics checks' labels say what each check shows") | OPEN: waits for a sprint to be named |
| ARCH-G-13 to -21, QA-G-7 to -10, QA-P-7 | S1.1c-15 |
| The 106 survey findings rated later that have no end ([list](s1-1c-13-findings.md)) | every S4.x sprint picks from them until the list is empty (owner, 2026-12-17) |
| `TestHandleReachesNoModel`'s walk stops at the runtime's app list, behind an atomic pointer, so nothing in it is checked (#103's description; older than the sprint) | OPEN: waits for its backlog row |
| `PAST_SITES` in `gate/bench/rename_reach.py` (#99) | deleted at this close-out, after the last Python commit is re-proven |

**Names the proof refused, kept as they are** ([owner, 2026-12-07](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built): a refused rename goes to S1.1c-15). Each was looked up on `main` @ bed5a06e. The owner changed this on [2026-12-16](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built) for the names that tell history: they are renamed by hand, and the naming rule finds none of the names below.

| Why | Names |
|---|---|
| `fmt` or `reflect` may read the name | playback: `hpLastLine`, `hpRepeat`, `ldWorld`, `ldEntry`'s `K` and `Kind`, `lvLog`, `lvBody`, `frFar`, `eqState`, `ldBody`, `bdStuck`, `frGated`; runtime: `rgCount`, `rgState`, `cgPass`, `cgState` |
| A tool's test data or another file holds the name | `TestDrainBarrier`, `TestValidCorpus`, `peoOperandRows`, `fcAB`, `corpus` (conformance), `TestDecodeAllocationBudget`, `TestWalkersMatchTheReference` |
| A production file or a gate driver names it | `TestBaseline` (`gate/baseline/regen.py`), `TestDeterminismGolden` (`gate/registry.json` and two drivers) |
| A test file's method on a production type | `inflightGate.cgRead` |
| Outside what the proof reads, or golden data | The program name `qa-eq`, the `vsc-f…` program names in `lexer_test.go`, ten case names in `internal/event/order_test.go` |
| OPEN: the reasons | The names that the Python lanes kept; waits for their list |

Gone since they were listed: `bkParkCtx` (8a6f2da0), `cvKey`, `TestBreakitActivateRacesRemove` (47b04cdf), `TestIngestFlagDeclaredStream`'s entry in `gate/timing.json`, and with #104 `qa`, `bkState`, `bkBody`, `bkQuiet`, `bkErrWriter`, `cnFailWriter`, `cnEndless`, `cnFailing`, `qaCounted`, `nr1Shape`, `TestBkEmitOnUnknownStreamCrashesProcess` and `BK_CHILD`.

## Done-done

```
Sprint S1.1c-13 — the tests' level, home and name · routine: full, no panel · SP ≈ 26 · cap 2 weeks
Entry (G0)   ☑ card complete and approved (the plan check §12; decisions 2026-12-04)
             ☑ dependencies merged, main green (S1.1c-12 merged #66, #69, #73, close-out #74; main green on 6072b817, the owner's report)
             ☑ fits the cap, lanes ≤ 8 days (≈ 26 SP; four pull requests)
             ☑ plan check reviewed (architect, QA) and answered by the owner
             ☑ test material exists, or making it is an item (the table and the tools are W0/W1 items)
             ☑ `gate/current-sprint` set, the first commit (579511a3)
Design (G1)  ☑ architecture + the-fool findings resolved ☑ QA testability findings resolved
             ☑ owner decisions recorded ☐ ADRs written for lasting decisions (none written: the lasting rules are naming.md and testing.md; the owner to confirm at G5)
Build (G2)   ☐ every lane at T2 (OPEN) ☐ T3 combine-check exit 0 (OPEN: T4 ran in CI on each pull request, which holds T3's rows)
             ☑ conformance cases for every construct shipped or changed — n/a (no construct)
             ☐ tests on the real code ☐ every breaker's red test committed (OPEN: #100, #108)
Review (G3)  ☐ architecture review of the combined diff: no drift (Go lanes: done, ARCH-G and ARCH-L; OPEN: Python as combined)
             ☐ QA break-it run ☐ every finding fixed, forwarded (owner consent for blockers) or rejected with reason (OPEN: the rows above)
Verify (G4)  ☐ T4 strict-gate / CI exit 0, run complete (#98 49751641655, #85 49756800048, #86 49761891461, #87 49762942139; #88 49991126042; main @ cf5520f1 49990668642; OPEN: the rest)
             ☐ owner's check passed (OPEN)
             ☐ every acceptance line met by its named proof (met: 5, 6, 10, and 4 for #98, #85, #86, #87 and #88; missed for those five: 8; not met yet: 1, 2, 3, 7, 9 and the rest of 4)
Exit (G5)    ☐ the pull requests above, ≤ 100 commits each, merged by the owner (OPEN: #100, #102, #105 to #108 and this close-out)
             ☐ main CI green on the merge commit (cf5520f1 green, 49990668642; OPEN: bed5a06e and the merges to come)
             ☐ sprint record + five-line retro ☐ known issues (OPEN: R6) ☐ sprint-plan §Status line
             ☐ documents reconciled (plan + reasons only) ☐ memory updated
             ☐ worktrees removed ☐ points and duration recorded (≈ 49 SP inferred at the design re-review; from 2026-12-04 to OPEN)
             ☐ the row closed in gate/sprints.json as in the plan table (the T2 pin; S1.1c-1)
```

## Retro

### Mini-retro — S1.1c-13 (draft)

1. **Worked —** each Go commit carries its own proof: 249 commits changed 309 Go test files in four pull requests, each re-proven in CI, and no production file changed.
2. **Missed —** the proofs were not sound when the lanes began. PR 1's blind review ran beside the pilot lane, not before it, and every later review of the two proofs found false passes (PR1B, RULES, RR, RR2, QA90, QG2 and QC in Go; PR1B, QA92, QA93, QA99 and QB99 in Python). No real commit was found to use one, but each fix meant proving the recorded commits again.
3. **Missed —** the card's nightly on each branch before its merge ran for none of the four Go pull requests, nor for #88's last head, though S1.1c-12's retro had made the rigs a checklist.
4. **Friction —** #92 and #94 merged before their blind reviews ended; those found four blockers and one, and #93 and #96 had to follow.
5. **Change next sprint** *(1 is agreed; 2 to 4 are proposals for the owner, ground rule 22)* **—**
   1. a proof tool passes its blind review before the work that relies on it starts;
   2. when a second review finds new forms of the same gap, the pattern is banned by a gate rule instead of judged more cleverly: four rounds on start-up order and three on names in strings ended only that way (#90, #99);
   3. a pull request's description lists the card's rigs with each run's id, and the owner is not asked to merge while one is empty;
   4. a pull request that changes a proof or the gate merges only after its blind review has reported.

**Size:** ≈ 26 SP at the plan check, ≈ 49 SP at the design re-review (inferred), against a cap of 2 weeks that ends on 2026-12-18. OPEN: the closing date.
