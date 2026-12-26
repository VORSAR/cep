# S1.1c-13 — sprint record

**Sprint:** S1.1c-13 — the tests' level, home and name · **Routine:** full, no semantics panel ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-plan-check), 1) · **Size:** ≈ 26 SP as sized against the 2-week cap · **Branch:** `s1-1c-13/integration` (PR #82)
**What to build and how each item is proven:** [the plan check §12](s1-1c-13-plan-check.md#12-the-card) · **How it runs:** [the plan check §1](s1-1c-13-plan-check.md#1-routine-shape-waves) · **Process:** [00-sprint-model.md](00-sprint-model.md)

*This record holds the plan check, the owner's decisions at the gates, every proof as it is made, the done-done checklist and the retro. Status stays in code and git.*

*Close-out, first written on 2026-12-16 on `main` @ e1c7b2e2, brought up to date on 2026-12-20 on `main` @ a9fb0318, after #119, with [the plant check](#the-plant-check) on 2026-12-25, and with `main`'s own runs on 2026-12-26; every pull request of the sprint is merged but this close-out.*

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

**The rules for test names before they go on, and the ends of the last findings — the owner, 2026-12-17, later the same day** ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), the paragraph of that name; six answers, five as recommended): the naming rule refuses "sprint" with a number anywhere, and fix, review and a numbered round in a test file's name; `q2` is allowed and a test file may carry its directory's name; the topics `go_rows`, `coverage`, `api` and `astequal` go, so 133 remain; G8-116 ends rejected, and `rgCount` and `rgState` (G4-206) go to S1.1c-15; **G8-88 stays on the S4.x list (≠ R)**; a S4.x sprint takes the listed findings of the directories it touches first.

**The proof tools' last findings and where they stop — the owner, 2026-12-17, in the evening** ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), the paragraph of that name; nine answers, four as recommended): **QE-1 to -7 fixed in #108, QD-1 to -9 in #100 (≠ R)**; after that no more blind checks of the two tools: each is finished when every case the checkers found is judged right and every real commit passes, 249 for Go and 187 for Python; **the about fifteen older findings on the tools are fixed now too, also those that only contrived code reaches (≠ R, two answers)**; QAL2-10 and ARCH-P-14 closed; R1 to R6, QA94-4 and QA92-11 go to S1.1c-15, with the lost stop (R6) a known issue until then; QA-L-4 fixed by calling every entry point in one order and in the reverse; ARCH-P-8 to -13 go to S1.1c-15; **QA-P-2's two plants reworked (≠ R)**.

**The order after this sprint, the list of 106 and two last changes — the owner, 2026-12-17, later in the evening** ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), the paragraph of that name; four answers, one as recommended): S1.1c-16, the CI sprint, runs before S4.1; **every later sprint picks from the list of 106 too, not only the S4.x sprints (≠ R)**; **`TestHandleReachesNoModel` is completed before this sprint closes (≠ R)**; **the 'P-E4' case labels are renamed in #100 and #108 (≠ R)**. Left for S1.1c-16's plan check: which Linux jobs stay on GitHub's `linux-amd64` machines (proposed: `test` and `determinism`).

**Unsafe through reflect, and where the list of 106 starts — the owner, 2026-12-18** ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), the paragraph of that name; two answers, none as recommended): **#110's `reflect.NewAt` in `TestHandleReachesNoModel` is removed with a test accessor in `internal/runtime` (≠ R)**, and ADR-0015's ban on `unsafe` stays as written; **S1.1c-16 does not pick from the list of 106, which starts at S4.1 (≠ R)**.

**The Python move proof's cases, the lint guards, set-up removal and reads at load — the owner, 2026-12-18, later the same morning** ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), the paragraph of that name; five answers, three as recommended): #108 makes the proof accept the five safe moves it refused and refuse the one change it let through; six shapes that bind a test class are documented limits, and the other cases are set as proposed; `.golangci.toml` flags reflect's back doors to `unsafe` in every file and the runtime's test-only accessor outside test files (#112); **a set-up that goes is accepted where nothing an unlisted test reads changes (≠ R)**; `pickle`, `inspect.signature` and `random.Random` stay refused as a test module loads, as documented limits; **a test module may not read the file system as it loads, and the sprint's older commits that did are pinned past sites (≠ R)**.

**The final proof's 20 commits — the owner, 2026-12-18, at midday** ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), the paragraph of that name; two answers, both as recommended): the 18 merged commits that no rename map proves are re-checked in the final proof, the 8 renames done by hand with their old names put back and the 10 test changes from review fixes for touching only test files; W3s-190 and W3s-191, whose row numbers a later rebase made wrong, are proven on stand-in commits with only those numbers corrected. The acceptance lines' line 4 says how the proof runs.

**The Python proof tools after the architecture review — the owner, 2026-12-18, in the afternoon** ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), the paragraph of that name; two answers, both as recommended): after [the blind architecture review of the Python proof tools](../reviews/s1-1c-13-python-proof-architecture.md), every clock read is accepted as a test module loads, while `uuid4` and `random` stay refused; the tools stay live and guarded: AR-4 and AR-5 fixed now, a T4 check that runs each tool on one good and one bad commit, a higher `testreach` floor, and the past-site table dropped after the final proof, whose tool commit is tagged; AR-7 and AR-8 go to S1.1c-15. A ninth rename done by hand, cf5520f1, joins the commits the final proof re-checks by rule, now 21.

**testlist's cost after AR-4 — the owner, 2026-12-18, at night** ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), the paragraph of that name; one answer, as recommended): AR-4's fix re-runs every Python test that may read a data file the commit changes, about 220 modules per side when `gate/registry.json` changes, which would add about 130 runner-hours to the final proof; the complete reader rule stays, `testlist` runs a side's Python modules several at once (#115, 68be9023), and the final proof runs in 120 shards. Compute-heavy runs go to GitHub CI as throw-away build jobs, not to the local machine.

**The sprint's leftover branches — the owner, 2026-12-18, at night** ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), the paragraph of that name; one answer, in the owner's own words): the sprint's 150 local branches, 122 worktrees and 34 branches on GitHub are kept, and deleted right before the next sprint starts.

**The final proof's last five commits and its tag — the owner, 2026-12-19** ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), the four paragraphs from "The final proof's four testlist refusals" to "The proof tools' tag"; four answers, all as recommended): a commit on which a gate test is red in the middle of its pull request is proven over the red span, 22b013fa; where the span holds deliberate test changes, each red side is proven on a stand-in that carries the later fix, #105's d87a5280 and 9944aa50, without the topic `go_rows` and with the topic-count pin one lower; `testlist` learns that a subtest keyed by a test the map removes goes with that test, for 22e5f281 (#118); one annotated tag, `s1-1c-13-proof-tools`, at 76391438, marks the tools that prove every refactor commit.

**The plant check — the owner, 2026-12-20, 2026-12-21 and 2026-12-25** ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), the four paragraphs from "The plant check" to "The 18 checks without a plant"; twelve answers, ten as recommended): a machine compares every body change's checks with its plants, for all 112 commits whose maps list plants, **and goes on until only real findings remain (≠ R)**; two different tests may share a planted fault, a helper's check needs one plant, only checks from a body's or a helper's first change on need one, and an approved exception covers the same check after the commit; 13 commits with wrong plant files are judged on corrected copies; the 15 missing plants that a fault can reach are written, and 3 more the later runs asked for; **the other 18 checks are not approved as exceptions (≠ R)** and go to S1.1c-15.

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
| #102 | 2026-12-17 14:00 | 100 | PR 4c: shared Python helpers into support modules, the last moves and names, the semantics checks' labels. Imports between test modules: 93 before, none after |
| #106 | 2026-12-17 14:01 | 24 | The Go half of the 33 should-fix survey findings, and QA-L-4 |
| #105 | 2026-12-17 14:14 | 37 | `testnames`, `testimports` and the file-name check on, with no exceptions; 18 test files and support modules renamed or moved, 133 topics; at T0 a row's floor judges all the files its scope lists |
| #107 | 2026-12-17 14:21 | 27 | The Python half of the 33; the determinism row's proof in a driver of its own; the last three old names in live files |
| #100 | 2026-12-18 02:47 | 96 | The gaps that the reviews of #90 and of itself found in the Go move proof (QA90, QG2, QC, QD and the older findings on the tool), and the nightly `test-order` row: every Go test alone and every package shuffled |
| #110 | 2026-12-18 02:53 | 1 | `TestHandleReachesNoModel` walks into the runtime's app list, through `reflect.NewAt` |
| #111 | 2026-12-18 03:12 | 3 | The tripwire and the two determinism drivers build the playback world through one support helper, and the two determinism drivers plant it through one (G4-24) |
| #112 | 2026-12-18 05:51 | 4 | The no-model walk reads the app list through the test-only accessor `AppListForTest`, not `reflect.NewAt`, and fails on what it cannot read; two lint guards in `.golangci.toml`, `[unsafe]` and `[testonly]` |
| #108 | 2026-12-18 07:17 | 54 | The holes the checks of #99 and of itself found in the Python move proof (QB99, QE and the older findings on the tool), with the owner's rulings of 2026-12-18 on its cases; a test module may not read the file system as it loads |
| #113 | 2026-12-18 07:17 | 1 | `testlist` no longer calls a test file that holds only a `TestMain` left out, a fault the final re-proof found on 82dff227 |
| #116 | 2026-12-18 14:45 | 3 | The `testreach` row refuses every read of the file system as a test module loads and accepts every clock read (AR-1, AR-2, AR-10's message) |
| #115 | 2026-12-18 15:32 | 7 | The proof tools stay live and guarded: `testlist` runs the tests that may read a changed data file, several at once (AR-4); `renamecheck` refuses a side without `gate/registry.json` (AR-5); each tool's good-and-bad-commit checks and the `testreach` floor of 350 (AR-9); `t0` merged into `fcT0` |
| #117 | 2026-12-19 11:10 | 3 | A gate test failed once under load in the final re-proof, so the line stopped (ground rule 11): `run_modules` and `testorder.map` hand out queued work only from the main thread, so nothing starts after a stop; the forcing tests failed 10 runs of 10 before |
| #118 | 2026-12-19 11:10 | 1 | `testlist` lets a Python subtest keyed by a test the map removes go with that test, which 22e5f281 needed |
| #119 | 2026-12-19 19:50 | 1 | The reach rule's past-site table, `PAST_SITES` and `PAST_TEXTS`, goes after the final re-proof; re-proving the sprint's history uses the tag `s1-1c-13-proof-tools` (AR-6) |
| #114, this close-out | the merge that closes the sprint | | This record, the [survey findings](s1-1c-13-findings.md), the reviews and the owner's answers |

Outside the sprint: #91 (2026-12-13, 4 commits), golangci-lint v2.16.0 and Go 1.27.5 ([owner](decisions.md#owner-decisions-2026-12-12--outside-the-sprint-the-linters-advisory-and-the-macos-runners)); #109 (2026-12-17 13:22, 2 commits), the macOS jobs on the project's own Mac while its runners are up ([owner](decisions.md#owner-decisions-2026-12-12--outside-the-sprint-the-linters-advisory-and-the-macos-runners), 5).

## Measured results

*(filled as the waves land: each acceptance line's proof, as a number)*

- **The new nightly race rows' walls** (20 race runs of one package, the first nightly on the branch, run 47351544949; the local provisional walls in brackets): race-stress-conformance 16.9 s (5.7), race-stress-validate 60.8 s (89), race-stress-event 981.9 s (776), race-stress-plan 25.3 s (42). Each go timeout is at least 3 × its wall: event's rises from 39m to 50m (timeout_s 3180); the others keep 5m (480). The run's `pytests` job was never given a macOS runner (GitHub's capacity notice), so its failed jobs were re-run.

### The acceptance lines ([the card](s1-1c-13-plan-check.md#12-the-card)), checked on `main` @ 9d299dbb, with every pull request of the refactor

`main`'s own gate runs are green on the last four merges: 0cd793c7 (#102, 50070289234), f265409f (#106, 50070357220), 0eb64a58 (#105, 50072971746) and 9d299dbb (#107, 50074543749). bed5a06e's (#88, 50045660394) is red because its one macOS job never got a machine. The row counts below are from 50073324808, #107's last run, on the same tree as 9d299dbb. On a9fb0318, after #119, the T4 lint job on this close-out's tree passes, with `testnames` over 677 files, `testimports` over 261 and `archcheck` over 372. `main`'s own gate runs since are green too, read on 2026-12-26: 8a6b43b5 (#100, 50212086326), 6c42c493 (#110, 50212932994), 5111f4bd (#111, 50215342912), f0701818 (#112, 50235465146), bedce3b7 (#108, 50246852394), 3bccc08e (#113, 50246891049), 6eb3a428 (#116, 50318720849), 68be9023 (#115, 50327576993), 11a62501 (#117, 50480146445), 76391438 (#118, 50480168005) and a9fb0318 (#119, 50532139217).

| # | Line | State | Evidence |
|---|---|---|---|
| 1 | Every test file has a row, lives where it says, and is named for a production file or a listed topic | **met for the names; the table is not committed** | The owner kept the table out ([2026-12-06](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), 8), so only the names are checked. `testledger.name_faults`, run by hand, names no file (64 on cf5520f1), with 133 topics; its `TreeNames` test, in the `pytests-bench` job, holds the whole tree to the rule since #105 |
| 2 | No history name in a test or support module | **met** | The `testnames` row, on since #105 with no exceptions ([owner, 2026-12-16](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built)): PASS, 635 files. Run by hand: no hit (110 on cf5520f1) |
| 3 | No Python test or support module imports a test module | **met** | The `testimports` row, on since #105: PASS, 255 files. Run by hand: no import (39 on cf5520f1) |
| 4 | Every commit keeps what each test checks and what runs it | **met: every commit is proven; plant coverage is checked by machine, and 18 checks are forwarded** | CI re-proves every commit ([owner, 2026-12-06](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), 5). Go: all 249 commits passed with #90's proof (runs 49751787233, 49752096749, 49752161548, 49757345210) and with two later states of #100's (49764522281 at 772bf86c, 49989685047 at 2d378735). #88: all 69 passed with #99's proof (49991168381). #102, 92 of 100 commits with a map: 96 of the 98 refactor commits passed before its last rebase (49992253255); the two others change the semantics checks' labels and the row's docstring, forms that run's script did not know. #106, 14 of 24 with a map: the first 20 passed (50010493451 at f1fe81dc). #104, one map, #105, 14 of 37, and #107, 21 of 27: no CI run re-proves them commit by commit; their descriptions say what was run, and what was checked by putting the old names back. The final re-proof: every refactor commit after 7b3dc7b0 up to 9d299dbb is proven again with `main`'s last tools, so with #100's and #108's last versions, on GitHub's hosted Linux. A commit with a map passes its proof, Go or Python, and `testlist`. The 21 that no committed map proves are re-checked by rule, as the owner decided ([2026-12-18](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), "The final proof's 20 commits" and, that afternoon, "The Python proof tools after the architecture review"): the 9 renames done by hand (8 Go from #104, 1 Python from #105), with their old names put back, match the commit before exactly; the 10 test changes from review fixes (#99, #102, #103, #106) change only test files, each logged with its pull request and reason; W3s-190 and W3s-191 are proven on a stand-in commit, the real one on the same parent with only its map's row numbers moved by 2. [The table below](#the-21-commits-the-final-proof-re-checks-by-rule) names each. An earlier run found the fault #113 fixes (82dff227 refused). A run of the final proof with `main`'s tools at 3bccc08e proved 575 of 576 commits; the one left, cf5520f1, is on the put-back list since. The architecture review's tool fixes merged in #116 and #115, so the final proof ran once more, with `main`'s tools at 68be9023, in 120 shards on GitHub's hosted Linux: run 50327844240, on the throw-away branch `s1-1c-13/reproof-go2`. 115 shards passed. It refused 5 commits, all by `testlist`'s stricter rule (AR-4), which now re-ran the gate's own tests that read data files, tests CI had run only at each pull request's head. Run 50480260759 proved those 5 with the tools at 76391438, as the owner decided on 2026-12-19; [the table below](#the-five-commits-re-run-and-the-proof-tools-tag) names each. So all 576 refactor commits 7b3dc7b0..9d299dbb are proven, and the tools that prove them are tagged `s1-1c-13-proof-tools`. Plants: each check a body change touches or adds needs a plant or an exception the owner approved ([owner, 2026-12-06](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), 2). The coordinator was to compare them by hand; that was never recorded, and no tool did it: `astequal` checks only that a body change or a removal names plant files, and that they are in the commit (`tools/astequal/rmap_removals.go:15`, `tools/astequal/changed.go:93`), and since the tools froze `testledger.plant_findings` (`gate/bench/testledger.py:2217`) had no caller outside its tests. A machine compares them now, for all 112 commits whose maps list plants ([owner, 2026-12-20](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), "The plant check"): a mode of the throw-away proof harness (branch `s1-1c-13/reproof-plants`) feeds the tagged tools' `plant_findings`. 18 checks have neither a plant nor an approved exception and are [forwarded](#forwarded); [the plant check](#the-plant-check) below says what else it found. The last run, 51834831416 (the harness at 9c6ab120, the tools at 76391438, 40 shards), judged all 112: 106 are clean, and the other 6 (`a811eb5f`, `669ee7e5`, `2b280c87`, `9f972891`, `ddbbadca` and `08c78726`) are refused only for the 18 forwarded checks and for the misread places of the forwarded tool limit. The lanes' QA reviews read the plants of the Go and Python lanes' commits (QA-G-4, QA-P-1 to -4) |
| 5 | The scenario package imports only public packages | **met** | `tools/importcheck/rules.json`'s entry, pinned by `tools/archcheck/scenariorule_test.go`; `archcheck` PASS, 371 files |
| 6 | Each package keeps its floor from its own unit tests | **met** | `coverage-inclusion` PASS, covered 16; at T4 on the last head of each: 49751641655 (#98), 49756800048 (#85), 49761891461 (#86), 49762942139 (#87), 49991126042 (#88), 50063970706 (#102), 50063323455 (#106), 50071466451 (#105), 50073324808 (#107), 50210886802 (#100), 50211797223 (#110), 50213691538 (#111), 50217609277 (#112), 50245633601 (#108), 50245677790 (#113), 50313501076 (#116), 50325837090 (#115), 50435367321 (#117), 50435369300 (#118), 50481075272 (#119) |
| 7 | Every survey finding has one disposition | **met** | [s1-1c-13-findings.md](s1-1c-13-findings.md) lists all 878 survey findings: 710 fixed, all on `main`, 50 forwarded, 12 rejected, and the 106 rated later on the list for the S4.x sprints ([owner, 2026-12-17](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built)). The last, G4-24, ended with #111: both determinism drivers build and plant their world through one helper (19eb51a4, 2b39fcc8). It lists too the ten findings of [the architecture review of the Python proof tools](../reviews/s1-1c-13-python-proof-architecture.md), no survey findings: 7 fixed, in #116, #115, #119 and this close-out (AR-3), and 3 forwarded; 888 in all |
| 8 | No net escapes: the nightly `nets` job green on each branch before its merge | **met for #102 and #106; missed for #98, #85, #86, #87, #88, #105, #107, #100, #108, #110 to #113, #116, #115 and #117 to #119; closed as missed ([owner, 2026-12-26](decisions.md#owner-decisions-2026-12-26--s11c-13s-close-out), 2)** | #102 and #106 were run joined (50065931770 at 0f016b87, whose tree is the one `main` had after both, f265409f): `nets` PASS. That run is red: its `unit` row hit its limit of 600 s on the project's Mac, which was overloaded; the whole `test` job, run again by hand there on the same commit at the nightly tier, passed (`unit` in 469 s). No nightly ran on the heads of #98, #85, #86, #87 and #88 that merged; #88's commits were in #102's nightly of 2026-12-16, before both were rebased: `nets` green (49778802723, at 2de4ea54). #105 and #107 merged without one: the joined nightly did not hold them. `main` after the Go merges: `nets` green on e1c7b2e2 (49776408595) and cf5520f1 (50020846518). #100 at c938d012: all 23 jobs green (49991946868); the one at c22c9e4f (50044816318) was cancelled, and none ran on its last head, 9ed57e2e. None ran on the heads of #108, #110 to #113, #116, #115 and #117 to #119. `main` @ 3bccc08e, after #108 and #113: the whole nightly green (50265017609). `main` @ 68be9023, after #116 and #115: the whole nightly green, all 23 jobs (50327965238, and again 50468075857). `main` @ a9fb0318, after #117 to #119, so with all of the sprint's code: the whole nightly green, all 23 jobs, four times (50605847988, 50778657854, 51028010844 and 51300947190, 2026-12-20 to 2026-12-23). The next three on the same commit are red in the macOS jobs only: [the Mac's lid was shut](#the-red-nightlies-of-2026-12-24-to-2026-12-26) |
| 9 | No old name left in a live file | **met** | A scan of 9d299dbb's live files for the 118 test files and 353 Go tests that the sprint removed or renamed finds only sample data, the naming guide's examples and `PAST_SITES` in `gate/bench/rename_reach.py`, which named old files on purpose, for the final re-proof (line 4); #108 had added to it the reads at load of the sprint's older commits. #119 (a9fb0318) removed it, with `PAST_TEXTS`, after that proof; re-proving the sprint's history uses the tag `s1-1c-13-proof-tools` |
| 10 | Every fuzz seed directory names its target | **met** | `gate/runner/tests/test_rows_gofuzz_corpus.py`, in the `pytests-runner` job: green. #100 adds that a moved target takes its seeds with it |

### The 21 commits the final proof re-checks by rule

No committed rename map proves these; the owner's answers of 2026-12-18 (line 4) say how each is checked.

| Commit | PR | How | Why |
|---|---|---|---|
| `12b5fc8e` | #104 | put back | renamed by hand: the walk-frequency bodies `textLogBody` and `allocFreeBody`, the per-key state `pendingTimers` |
| `24a10c40` | #104 | put back | renamed by hand: `qaCounted` is `countedBody` |
| `34fadd90` | #104 | put back | renamed by hand: the writer whose every Write fails is `failingWriter` |
| `37cb3f2d` | #104 | put back | renamed by hand: the qualified attribute reference's builder is `qualifiedAttrRef` |
| `5a2df12f` | #104 | put back | renamed by hand: the reader tests' inputs `endlessReader` and `failingReader` |
| `7eb88ae0` | #104 | put back | renamed by hand: the disk-full recording writer is `fullDiskWriter` |
| `9b710b8e` | #104 | put back | renamed by hand: the unknown-stream Emit test is named for what it asserts |
| `cf5520f1` | #104 | put back | renamed by hand: the environment variable `BK_CHILD` is `RUNTIME_TEST_CHILD` |
| `fbc76d9c` | #105 | put back | renamed by hand: the API rows' proof driver is named for its three rows |
| `dd5a7fdf` | #106 | test files only | `attrJSON` decodes with `encoding/json/v2`, so a member written twice is an error |
| `e5cb8b6a` | #103 | test files only | `TestHandleReachesNoModel` closes the runtime first and requires reaching `*partition.Rule` |
| `f265409f` | #106 | test files only | `checkEveryEntryPointErrClosed` calls every entry point in one order, then in the reverse |
| `c9257ca6` | #102 | test files only | the `testreach` scope test asserts `docs/language/checks/test_semantics.py` is outside again |
| `f59519f9` | #99 | test files only | `support.py` drops its self-alias and `test_renamecheck` imports directly; behaviour kept |
| `963edc57` | #99 | test files only | a fixture string names an invented module |
| `b2e730ed` | #99 | test files only | two new tests pin that a string is plain data |
| `ebd2b756` | #99 | test files only | the stress test patches `os.killpg` and `signal.pthread_sigmask` by their written names |
| `204e2d75` | #99 | test files only | the stress test builds its patch objects by written name |
| `66229a8c` | #99 | test files only | fixture strings name invented modules; the stopped-driver programs move to `support_stop_children.py` |
| `9e50acc1` | #107 | corrected map | W3s-190: a later rebase put two gate rows ahead of the rows its map names; proven on a stand-in commit with the row numbers moved by 2 |
| `9ec89aac` | #107 | corrected map | W3s-191: the same; its map moves row 36's floor from 19 to 20, but at the commit row 36 is the determinism row and the proofs row is 38 |

### The five commits re-run, and the proof tools' tag

Run 50327844240 (the tools at 68be9023) refused these five; run 50480260759 (the tools at 76391438, on the throw-away branch `s1-1c-13/reproof-timing`) proved them, as the owner decided on 2026-12-19 ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), from "The final proof's four testlist refusals" to "The proof tools' tag"). No test was lost.

| Commit | PR | Why it was refused | How it is proven |
|---|---|---|---|
| `22e5f281` | #98 | a `test_load` subtest keyed by the `gate/timing.json` entry of the Go test the commit removes went with that entry | its map, and `testlist`, which since #118 lets a subtest keyed by a test the map removes go with that test: 1923 Go and 4029 Python tests equal |
| `d87a5280` | #105 | a renamed file left the topic `go_rows` with no file, so `test_testledger`'s topic check was red from this commit until 3f404c5e removed the topic | its map, and `testlist` with the red side on a stand-in: without the `go_rows` line and with the topic-count pin one lower (136 → 135), checked to differ from the commit by exactly those two lines; 1918 Go and 4301 Python tests equal |
| `9944aa50` | #105 | the same topic check, red on both its sides | the same, both sides on stand-ins: 1918 Go and 4309 Python tests equal |
| `22b013fa` | #107 | `test_instruments_pin`'s teeth check was red for one commit: the law's case counts trailed the driver move until 9d299dbb | its map, and `testlist` over the span e0b28d72 → 9d299dbb: 1918 Go and 4309 Python tests equal |
| `068de720` | #88 | a gate test, `test_stop_children`'s `test_a_row_whose_term_is_handled_outside_its_wait_starts_no_further_module`, failed once under load and passed about 208 other times | its root, a race in which a queued module could start after a SIGTERM, is fixed by #117 (ground rule 11). The re-run runs the commit's own code, so its pass is a sample; the root fix is on `main` |

**The tag** `s1-1c-13-proof-tools`, annotated, at 76391438: the tools that prove every refactor commit of the sprint. It differs from 68be9023 by #117 and #118, neither of which can turn a pass into a refusal. #119 then removed the past-site table from `main`, so re-proving the sprint's history uses this tag.

### The plant check

For the 112 commits whose maps list plants, `plant_findings` asks of each check that the commit touches or adds, and of each kept check from the first change on, whether a plant or an approved exception covers it. The owner's answers of 2026-12-20 and 2026-12-21 say how it counts ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built)). The last run's result is in line 4.

- **The exceptions.** 113 of the maps' 116 trace to a recorded answer of the owner. G6-9's `tools/shape/shape_test.go:58` is the floor check approved at :54, as the commit left it, so that approval covers it. G4-14's and P2-25's have none and are among the 18.
- **The 18 missing plants** that a fault can reach are written: P2-22 (1), P2-24 (7), P5-4 (3), P5-5 (2) and W3s-103 (2), then W3s-150 (1, `operands_test.go:261`), G5-43 (1, `operands_test.go:352`) and W2s-47 (1, `helpers_test.go:93`). Run 51659107081 (branch `s1-1c-13/reproof-newplants`): each test passed at its commit and failed with the plant, at the check the plant covers.
- **The 13 corrected copies.** The committed files stay as they are. The harness refuses a copy that differs from its file in more than the listed fields; no planted fault changes, but for a Go version in its text.

| Commit | Map | What the committed file names wrongly |
|---|---|---|
| `2bffe268` | P2-22 | lines that hold no check; the parent's checks are at :84 and :90 |
| `669ee7e5` | W3s-153 | the commit's lines; the parent's are one lower down |
| `75dc13e9` | P4-11 | lines 40 above the parent's checks, the map's exception too |
| `529c4ff3` | W3s-150 | the check that all cases share, not the renamed case each plant is for |
| `aeabd746` | W3s-65 | the shared helper's line, not each test's own call |
| `25500c98` | G2-8 | the map leaves out the test that holds the dropped cases |
| `0051e197` | G5-43 | the map leaves out `TestCycle`, which takes the case; one plant names a check, not the lost case |
| `ddbe6f13` | P2-7 | lines one below the parent's checks |
| `b38dbbe5` | G6-3 | cases of a removed test, not its one check, at :63 |
| `f81cb9de` | P4-9 | go1.27.4 in the text to change; the files name go1.27.5 at this commit |
| `87e1bca7` | W3s-48 | the same |
| `052e2a6b` | W2s-47 | no successor for a call the commit rewrites; a second plant lists that call as an added check, and the copy leaves it out; it leaves out plant #7 too, which repeats #3's fault for another check, now covered by a new plant |
| `da7963c8` | P4-7 | no successor for a `with` statement the commit rewrites |

## Test material

*(filled in W0 and W1: the table, the maps, the planted cases)*

### Plant exceptions approved on 2026-12-17

A changed check needs a plant that turns it red. The owner approved these lines without one ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), "The last merges, the open survey findings and the file names", 6). W3s-117, -127, -128 and -129 came with #107, the others with #106. They are 27 lines and count as 30: W3s-117's two and W3s-127's one are listed for both sides of their commit. The line numbers are the maps', those of the commit's parent. Earlier exceptions are in [decisions.md](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built).

| Map | File: lines | Reason |
|---|---|---|
| W3s-117 | `gate/runner/tests/test_vulns_row.py`: 524, 526 | checks the corrupted zip the test itself makes; only test code builds it, so no change of the code under test reaches it |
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
- **2026-12-16 and 2026-12-17** ([owner](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built)): in — every Go test run alone and shuffled, as a nightly row and in the proof (#100); the last history names renamed by hand and the naming rule on with no exceptions (#104, #102, #105); the file-name check on (#105); the 33 should-fix survey findings with no end (#106, #107); in the evening, the older findings on the two proof tools, also those that only contrived code reaches (#100, #108). Out — the 106 later ones, to the S4.x sprints; R1 to R6, QA94-4, QA92-11 and ARCH-P-8 to -13, to S1.1c-15.

## Findings

The plan check's are in [its §10](s1-1c-13-plan-check.md#10-reviews-of-this-plan-check); the design note's and the table's in their reviews in [docs/reviews](../reviews/). Below, each later blind review. A sha is on `main` unless its section says otherwise; a fix in #100 or #108, both merged on 2026-12-18, is named by the pull request and by its sha on `main` or, in quotes, by its commit's subject or a part of it. "The evening's answer" is the owner's of 2026-12-17, ["The proof tools' last findings and where they stop"](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built). The reviews of #90, #93, #94, #99, #100 and of the late Go fixes are in [docs/reviews](../reviews/) (`s1-1c-13-pr…-qa.md`, `s1-1c-13-late-go-fixes-qa.md`). The earlier reports, behind the PR1B, RULES, RR, RR2, QA92, R, ARCH-G, QA-G, ARCH-L, QA-L, ARCH-P and QA-P rows, are there too, each linked above its table.

**The tools of PR 1** ([QA](../reviews/s1-1c-13-pr1-qa.md), 2026-12-06), fixed inside #82; the shas are on `s1-1c-13/w1-history`, since #82 was squashed by tool area:

| Finding | Severity | End |
|---|---|---|
| QA-1 and -2, -3, -4, -5, -6, -11 | blocker | fixed, 565e7fba, dbfa3dec, 55892db6, 5c5eeb97, 24f87201, 3ce9c855 |
| QA-7, QA-9 | should-fix, later | fixed, 55426a0c, b5752361 |
| QA-8, QA-10 | should-fix, later | fixed in #100 (the evening's answer 4): f139615f "a map that names test files only is refused when production code changes" and d719f6e4; 57958cc9 "a Go file that is added or deleted and that go does not build is refused for that, with its name or build line as the reason" |

**The Go proof** (tools/astequal, tools/archcheck/startupfx; [PR1B](../reviews/s1-1c-13-pr1b-qa.md), [RULES](../reviews/s1-1c-13-start-up-rules-qa.md), [RR](../reviews/s1-1c-13-start-up-rules-recheck-qa.md), [RR2](../reviews/s1-1c-13-start-up-rules-recheck-2-qa.md)):

| Finding | Severity | End |
|---|---|---|
| PR1B-1, -2 | blocker | fixed, e78dbd2e |
| PR1B-3 | blocker | fixed, 3d63ac07 (the owner's 2026-12-10 rule), then replaced by the start-up rule, 7289376d |
| PR1B-4 | should-fix | fixed, d0dbd54e |
| PR1B-9, -10 | later | fixed in #100 (the evening's answer 4): c87713d7 "a move refuses a gate row whose scope kind it does not know, and any row over Go packages whose program it does not know"; 800581be "of two subtest names a map edits, the one spanning more levels wins whatever the order they are listed in" |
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
| QA90-11 | later | fixed in #100 (the evening's answer 4): d0dda517 "a data row that names a moved test and one that does not go with it keeps its package" |
| QA90-12 | later | fixed in #100: "a side keeps no package sources and no import list read from types"; "the order check knows no initialiser a method may read" |
| QA90-13 | blocker | fixed in #100: "a moved declaration is compared by every field of its syntax tree" |
| QA90-14 | blocker | fixed in #100: "a fuzz target that moves or takes another name carries its seed corpus" |
| QA90-15 | blocker | fixed in #100: "a moved, copied or merged constant keeps its value and type" |
| QA90-16 | blocker | fixed in #100: "a moved, copied or merged declaration keeps the //go: lines the compiler reads for it" |
| QA90-17 | blocker | fixed in #100: "a parser definition whose method reads a variable of its package's test files is refused" |
| QA90-18 | blocker | fixed in #100: "a move between two TestMains is judged by what each reaches of production code" |
| QA90-19 | blocker | fixed in #100: "a move is refused when a test file gives a production type a method" |
| QA90-20 | later | fixed in #100 (the evening's answer 5): 6b53a7f1, d1ff7fd2 and c73a9afc, the worktrees and slots of killed runs; f3d87e6d, a law proof left behind by a move; 8a04cd23, two moves that copy the same declarations; ae5528f5, start-up work behind the `race` build tag |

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

**#100, the check of those fixes** ([QA](../reviews/s1-1c-13-pr100-recheck-qa.md)); the owner had all eleven fixed in #100 (2026-12-17):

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

**#100, its last blind check** ([QA](../reviews/s1-1c-13-pr100-last-check-qa.md), 2026-12-17); no further check follows, by the evening's answer 3:

| Finding | Severity | End |
|---|---|---|
| QD-1 to -5 | blocker | fixed in #100 (the evening's answer 2): a5496060, 8b3095dd, e5adb753, 71e63b64, 9280969d |
| QD-6 to -8 | should-fix | fixed in #100, the same: 43f2c835, 1afb6e25, ec6510bc |
| QD-9 | later | fixed in #100, the same: 71e63b64, e5adb753 and 4cbf848b accept its four ordinary moves. QD-1, -2, -6 and -9, and QD-3 in part, came with the last rewrite |

**The Python proof and `testlist`** (gate/bench, gate/runner's reach rule; [PR1B](../reviews/s1-1c-13-pr1b-qa.md), [QA92](../reviews/s1-1c-13-pr92-qa.md)):

| Finding | Severity | End |
|---|---|---|
| PR1B-5, -6, -8 | blocker, should-fix, should-fix | fixed, e321f7d6, bcd4af4f, 67d3d39f |
| PR1B-7 | later | fixed, c18083af |
| QA92-1 to -4 | blocker | fixed, 2d29d1e9, fbde2bc3, c18083af, 9b2d784b |
| QA92-5, -8 | should-fix | fixed, 0399f6e6, c18083af |
| QA92-6 | later | fixed, 56abd026 |
| QA92-7 | later | fixed, 094676e5 "the move proof stops guessing from strings, and asks of every import whether it brings a test": the search it found fault with is gone; a `sys.modules` reached by another name is refused since da9a46b9 and 3e3444b4, as QA93-1 |
| QA92-9, -10 | later | fixed in #108 (the evening's answer 4): 0acb85d8 "an added import is not blocked by a name another function binds as its own local"; 2efc6874 "testlist shows a lost subtest by the name it had before, beside the name the map makes of it" |
| QA92-11 | later | forwarded, S1.1c-15 (owner, 2026-12-17), with R6, below |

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
| QA93-10 | later | fixed: the patched functions and the constants bound again are refused since da9a46b9 and 3e3444b4, as QA93-1; a `str` subclass given to `os.path.basename` in #108 (the evening's answer 5), 21dcd279 "what os.path gives, and the order of two containers, may be a class where a class says so" |
| QA93-11 | later | fixed in #108 (the evening's answer 4): 94db959f "testlist numbers the random names of a subtest" |
| QA93-12 | later | fixed, 130d922b "the reach rule refuses a string that goes through a test module to what it imported" and 0083063f "the reach rule refuses a program in a string that imports a support module too" (owner, 2026-12-15 and 2026-12-16) |
| QA93-13 | later | fixed in #108 (the evening's answer 4): c54b0b02 "testlist records an expected failure that passes as a result of its own, and the run as failed" |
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
| QA99-8 | should-fix | fixed, 7f4edbc0 "the testreach row refuses a test module run by a child process, and a class set through its instance"; the other forms in #108 (the evening's answer 5): 74703e1f "a child process is given no test module however its command is made", 1d471652 "the testreach row follows a shared value through attributes, collections, parameters and what functions return", 9325f9ce "no test module holds an iterator, and what a test changes for the whole process it puts back"; 9033e2ac's docstring names four ways to a shared value the rule does not follow |
| QA99-9 | should-fix | fixed, 4a25cb15 "an allowed lookup is waived only for what its reason names" |
| QA99-10 | later | fixed, f5d5f68f "the testreach row ends on names given each other over and over" |
| QA99-11 | later | fixed, 6ccc71e4 "a removal takes a class whole with its last test"; in #108 (the evening's answer 4), ecb1a6c4 "a split's test module may drop an import only the members leaving its class read", and 74da3e7f "a test module may read what the machine is, and the clock, as it loads"; the other library calls stay refused at load, documented limits ([owner, 2026-12-18](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), "The Python move proof's cases, the lint guards, set-up removal and reads at load", 4) |
| QA99-12 | later | fixed, 05e81e27 "a Python file whose bytes are not UTF-8, or that names another encoding, is refused" |

**#99, the check of those fixes** ([QA](../reviews/s1-1c-13-pr99-recheck-qa.md)):

| Finding | Severity | End |
|---|---|---|
| QB99-1 | blocker | forwarded past #99 with the owner's consent (2026-12-17); fixed in #108: "a changed helper is an unlisted test's too when that test reaches it through a member it never names" |
| QB99-2 | should-fix | fixed in #108: "the testreach row trusts self and cls only as a method's own first parameter" |
| QB99-3 | should-fix | fixed in #108: "a listed test changes only when no unlisted one may run it by a made-up name or through its class" |
| QB99-4 | later | fixed in #108 (the evening's answer 5): 7f05684b "a function that declares a text is not trusted where its call reaches a class with a test" |
| QB99-5 | later | fixed in #108 (the evening's answer 4): 53535081 "a class that goes takes the helpers, bases and mixins only it used" |
| QB99-6 | later | fixed in #108 (the evening's answer 4): 38e29452 "moved names may change places where no load reads one through the other" |
| QB99-7 | later | fixed in #108 (the evening's answer 4): cd05ae5c "a text names a member where something looks it up, not wherever it equals the name" |
| QB99-8 | later | fixed in #108 (the evening's answer 5): aaadd41e "a base of a test's class may call any member, so a helper there is every test's of the class" |
| QB99-9 | later | fixed in #108 (the evening's answer 5): d87cd78b "a guarded import counts as guarded only where the guard ran before it, and for the whole name" |
| QB99-10 | later | fixed in #108 (the evening's answer 4): 74703e1f "a child process is given no test module however its command is made, and finds none by itself" |

**#108, its blind check** ([QA](../reviews/s1-1c-13-pr108-qa.md), with [an addendum](../reviews/s1-1c-13-pr108-addendum-qa.md) run on the pinned Python build, 2026-12-17); no further check follows, by the evening's answer 3:

| Finding | Severity | End |
|---|---|---|
| QE-1, QE-2 | blocker | fixed in #108 (the evening's answer 1): 1a88dba9 "a class body that reads a name it binds reads the module's until it has bound its own"; e80790c4 "a helper read through a module or a class that only imports it is followed to its definition" |
| QE-3, QE-4 | should-fix | fixed in #108, the same: e80790c4, as QE-2; 53e918da "a name looked up on an object that is no test finds none" and 9b382ea8 "an override is an unlisted test's only on an instance of its own class" |
| QE-5 to -7 | later | fixed in #108, the same: 3f9a5472 "a look-up that may find any name counts only where a test of the class may reach the object" and 89015045, its message; d177b473 "product code given a test inside another value, or by a helper, may run any test of its class"; 97fc3e49 "a class or static method made by assignment is one". QE-1, -2, -4 and -5 can happen by accident or are new |

**The last four merges, each blind-checked on 2026-12-17** (QA of [#102](../reviews/s1-1c-13-pr102-qa.md), [#106](../reviews/s1-1c-13-pr106-qa.md), [#105](../reviews/s1-1c-13-pr105-qa.md) and [#107](../reviews/s1-1c-13-pr107-qa.md)). This is what the pull requests' descriptions say; each report lists every finding with its severity:

| PR | What the check found | End |
|---|---|---|
| #102 | May merge. 4,289 tests compared at both ends with every helper they reach: none lost, none run by no row or by two. One test had become weaker, two notes were out of date | fixed, c9257ca6, 0cd793c7 |
| #106 | 17 planted defects. One test had become weaker (`TestMultiPartKeysLiveEqualsReplay` drained twice and hid a first drain that returned early), an attribute written twice in an output line was accepted, three comments were not true | fixed, 517a24b8, dd5a7fdf, 52626a24 |
| #105 | Merge after fixes: words the naming rule let through, loose topics, nested test directories the import rule did not read, no real floors | fixed, 9f962ff4 to 0eb64a58 |
| #107 | May merge. 38 planted faults: no check lost, two stronger; findings on wording | fixed inside #107 |

**The Python proof tools, combined** ([AR](../reviews/s1-1c-13-python-proof-architecture.md), on `main` @ 3bccc08e, 2026-12-18): one blocker, four should-fix, five later; each finding's end is in [the findings list](s1-1c-13-findings.md#ar--the-python-proof-tools-architecture-review): AR-1, -2, -4, -5 and -9 fixed in #116 and #115 (1a33987a; 3654bff4 and 6eb3a428; 439410c7 and 68be9023; 78cc51f3; 9219d692, a3b26e10 and 3261268c); AR-6 fixed in #119 (a9fb0318) after the final proof, its tools tagged `s1-1c-13-proof-tools`; AR-7 and AR-8 forwarded to S1.1c-15, and AR-10's cost with them, its message fixed in 1a33987a; AR-3 fixed by this close-out, #114, which brings the rulings to `main`.

**The gate's processes** (#94, [QA](../reviews/s1-1c-13-pr94-qa.md); R1 to R6 are from the same reviewer's [check of #96](../reviews/s1-1c-13-pr96-qa.md)):

| Finding | Severity | End |
|---|---|---|
| QA94-1 | blocker | fixed, 96c221ac "a stop that lands while the CPU hogs are being killed no longer leaves the rest running" |
| QA94-2 | should-fix | fixed, 80955822 "load.py shows a run's counts and why it is red when a hog died too" |
| QA94-3 | should-fix | fixed, 6666bfce "a hog already reaped gets no signal, pinned by the kills the cleanup sends" |
| QA94-4 | later | forwarded, S1.1c-15 (owner, 2026-12-17), with R6, below |
| QA94-5 | later | fixed, c09ce63b "the real nets anchors test fails when nets.py crashes after its summary line" |
| QA94-6 | later | rejected: a dead hog fails the run on Linux too, which is right (#96's description) |
| QA94-7 | later | fixed, 5aa09103 "a broken stdout no longer replaces the error of a block that also lost a hog" |
| R1 to R5 | later | forwarded, S1.1c-15 (owner, 2026-12-17), below |
| R6 | should-fix | forwarded, S1.1c-15 (owner, 2026-12-17), and a known issue until then, below |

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
| ARCH-L-6, -9 | should-fix, later | fixed, c8b85276, 7237ed4b and 8a6f2da0; 8996a981, 42cd126f, 17f52950 and 64ea05da; `t0` merged into `fcT0` in #115, 56ac33ba; `fcAB` and `qa-eq` forwarded, below |
| ARCH-L-7, -8 | later | fixed, beacc42e; 16f53afc and 2e10f74e |
| QA-L-1, -2 | should-fix | fixed, a4109933; 3c2aaa83 and 245aca36 |
| QA-L-3 | should-fix | fixed, 383e2c4b, as QAL2-2 |
| QA-L-4 | later | fixed, f265409f "every entry point of a closed runtime is called in one order and then in the reverse, so a call that changes what another answers is seen" (the evening's answer 7) |
| QA-L-5 | later | rejected: both checks stand before the first changed statement, so no plant is owed |
| QA-L-6, -7, -8 | later | fixed, 16f53afc; beacc42e; the maps as merged prove |

**The late Go fixes** ([QA](../reviews/s1-1c-13-late-go-fixes-qa.md)):

| Finding | Severity | End |
|---|---|---|
| QAL2-1 | should-fix | fixed, 54e0bd42 "the error-semantics and invisibles-flag tests run on a live harness of their own": the harness refuses a timestamp that RFC 3339 cannot write |
| QAL2-2 | should-fix | fixed, with QA-L-3, 383e2c4b "the counted-but-never-run case's docstring names the Go test that holds the same rule" |
| QAL2-3 | later | fixed, 54e0bd42, as QAL2-1 |
| QAL2-4 | later | fixed, 96844739 "the live error-semantics and invisibles-flag tests move from playback to runtime, which they test" |
| QAL2-5 | later | fixed, 16f53afc "runtime's tests may import parser and validate, so they build their programs from rule text": the subject is right as merged |
| QAL2-6 | later | fixed, da2cdae0 "the keyed alert program and its event, which the Sync allocation and rate-limit tests share, join program_helpers_test.go" |
| QAL2-7 | later | fixed, 8a6f2da0 "the Source tests push the one forwarding program's rows and park on one context type" and b430bb90 "the deadline of the Close at a test's end is closeDeadline"; `t0` merged into `fcT0` in #115, 56ac33ba |
| QAL2-8 | later | fixed, a4109933 "the nightly race-stress-scenario row" |
| QAL2-9 | later | fixed, e1c7b2e2 "the fragments instrument lists fragment_register_test.go beside its sibling topic tests" |
| QAL2-10 | later | closed (the evening's answer 5): it concerns merged commits, and the proof accepts both forms |
| QAL2-11 | later | fixed: the branches merged in #85 to #87 and #98 without the two conflicts |

**The Python tests** (#88, #102, #105, #107; [ARCH-P](../reviews/s1-1c-13-python-lanes-architecture.md), [QA-P](../reviews/s1-1c-13-python-lanes-qa.md)):

| Finding | Severity | End |
|---|---|---|
| ARCH-P-1, -2 | should-fix | fixed in #102: the shared helpers are in support modules and no import of a test module is left (line 3 above) |
| ARCH-P-3 | should-fix | fixed, fcb9af52 "the docsync driver commits and runs its row through support.commit_and_run", aeabd746 "the expect driver runs go list through support.tool_executable" and 0d994c92 "the vulns and regen drivers find the pinned tools through support; their own copies go" |
| ARCH-P-4 | should-fix | fixed, a48c1c14 "the ruff-row tests name the suppressions row module suppressions_row" |
| ARCH-P-5 | blocker for exit | fixed: in #102 the proofs row's, the drivers' world's, the canary's archive-pins and the smells' go-files tests live with what they test; b96c350d "the stop module's tests live with gate/term.py" and f67f8579 "the tests of gate/wait.py, gate/run.py and gate/bootstrap.py live beside the stop module's" |
| ARCH-P-6 | should-fix | fixed in #102: no test module carries a history name (line 2 above) |
| ARCH-P-7 | should-fix | fixed, 9df9f20b "two removed-constant checks fail with messages that say what they assert, without a design section" |
| ARCH-P-8, -9, -11, -13 | later | forwarded, S1.1c-15 (the evening's answer 8) |
| ARCH-P-14 | later | closed (the evening's answer 5): it concerns merged commits |
| ARCH-P-10 | later | in part: fixed, 39a8c7ed "the pytests rows' second planted driver is named for what it is, SECOND_DRIVER", 27c7bc9a "the FIFO tests' hashing thread is hash-call" and db39f7b9 "the failed stamp write's world is a vulndb- temporary directory", among others. `T09`, `INDENT_07_36` and `LAST_LINE_09` forwarded, S1.1c-15 (the evening's answer 8) |
| ARCH-P-12 | later | in part: `PythonRowsTest`, f10eec14 "the pytests rows' world, its passing module and its wrapper command are named for what they hold". Bench's `Base`, and `Scan` beside `VulnsScan`, forwarded, S1.1c-15 (the evening's answer 8) |
| QA-P-1 | should-fix | fixed, 06e9ce18 "the gorun tests check a process is gone through support.alive": its plant file now has both plants (`test_gorun.py:84` and `:258`) |
| QA-P-2 | later | recorded: plants keyed on what the test gives, accepted as such. Its two plants keyed on the thread count (`P3-4.json`) reworked in #108 (the evening's answer 9), 4900530d "the plants of the two stopped-parent gorun tests are faults of run itself, not switched on by the number of running threads" |
| QA-P-3, -4, -6 | later | recorded: plants broad or on a neighbour, accepted as such |
| QA-P-5 | later | rejected: the owner approved the class of exception (2026-12-04) |
| QA-P-7 | later | forwarded, S1.1c-15 |

**Seen at the close-out:** a nightly whose failed jobs alone are run again cannot turn green: `strict-gate` asks for every job's records under the new attempt's number (`records-lint-2`), and the jobs that passed at first uploaded theirs under `-1`. Runs 49667483542 and 47351544949 are red for it alone after the re-run. So is #108's run 50043080434. Forwarded to the small sprint that brings the Linux jobs to the project's Mac ([owner, 2026-12-17](decisions.md#owner-decisions-2026-12-12--outside-the-sprint-the-linters-advisory-and-the-macos-runners), 6). A re-run of the whole run can: 49776408595 is green on its second attempt.

**Found by the final proof:** a gate test, `test_stop_children.RowModules.test_a_row_whose_term_is_handled_outside_its_wait_starts_no_further_module`, failed once in run 50327844240, in the proof of 068de720 (#88), on GitHub's hosted Linux under load; it passed about 208 other times there. Its root: `run_modules` gave its pool every module at once, so a module that ended while a SIGTERM was being handled let a worker start a queued one, which got no TERM; `testorder.map` had the same pattern. The line stopped (ground rule 11) and #117 (11a62501) fixed the root: the main thread hands out queued work one item as each ends, so nothing starts after a stop. Its forcing tests failed 10 runs of 10 before the fix and pass after. 068de720's re-run in 50480260759 runs that commit's own code, so its pass is a sample; the fix is on `main`.

### The red nightlies of 2026-12-24 to 2026-12-26

Runs 51560798235, 51767399742 and 51929166604 are on a9fb0318, the commit of the four green ones before them, and every Linux job but the summary passed in each. Their macOS jobs ran on the project's Mac while its lid was shut, by the Mac's own power log. macOS then sleeps and wakes in turns, and the runner's `caffeinate -i` does not prevent that.

- 2026-12-24: one test of the `pytests-bench` job passed its 60 s limit; the job's modules ran about five times slower than usual. The slow Mac is the likely cause, not a proven one.
- 2026-12-25: all four macOS jobs lost their connection to GitHub. The Mac went to sleep 33 times during the run.
- 2026-12-26: the Mac went to sleep seven minutes into the `test` job, which lost its connection; `pytests-runner` could not reach GitHub, and `pytests` failed without a log.

On the four green days the lid was open while the macOS jobs ran, but for seven minutes on 2026-12-21.

## Forwarded

| What | To |
|---|---|
| **R6, should-fix, older than the sprint:** a stop raised inside an object's destructor is lost (`gate/term.py:41-47`): Python prints "Exception ignored", later TERMs are ignored, and the program runs on until SIGKILL. Seen once for real | S1.1c-15, and known issue S1.1c-13-1 until then (owner, 2026-12-17) |
| R1 to R3: `gate/runner/stress.py`'s kill loop can end early on an unexpected `killpg` error, two signals at exact moments, or a signal on another thread; one fix covers all three (catch per hog, go on, raise at the end) | S1.1c-15, with R6 |
| R4, R5, QA94-4, QA92-11: the dead hog is printed while signals are held; `load.py` gives no reason for two kinds of red run with a dead hog; after a refused kill, `gate/runner/stress.py` and `gate/toolchain/parity.py` wait without limit | S1.1c-15, with R6 |
| RR-8: fresh memory a start-up builder hands to a test helper counts as a shared write (a false refusal) | S1.1c-15 (owner, 2026-12-13) |
| G3-127: `internal/expr`'s `call` helper and the variables built through it | S1.1c-15 (owner, 2026-12-09) |
| ARCH-G-9: `TestFromPlanCarriesNoBlocks` belongs in runtime; the proof reads its `"."` as the package's directory | S1.1c-15 |
| `fragment_test.go`'s split by topic and the merge of `incidentRe` into `arrowBeforeAbsencePattern`; `fragment_research_test.go`'s rename | S1.1c-15 |
| The stale `t0` in `io/inmemory`: #100 lets the proof accept its removal | ended in #115, 56ac33ba "t0, a copy of fcT0 that nothing read, merges into fcT0": recorded as a merge into `fcT0` (map W3s-197.json), which the Go move proof accepts |
| `tools/astequal/tokenrule_test.go`'s case labels (`P-E4 …`) and `gate/bench/tests/test_rename_strings.py`'s; `docs/language/checks/test_semantics.py`'s were done in #102, 842bcf27 | renamed, as the owner asked (2026-12-17, later in the evening): 5090d832 in #100; b87b53d7 and c311947d in #108 |
| ARCH-G-13 to -21, QA-G-7 to -10, QA-P-7 | S1.1c-15 |
| ARCH-P-8 to -13, or what is left of them: weak names and copied helpers in the gate's Python tests | S1.1c-15 (owner, 2026-12-17) |
| The summary job stays red when only a run's failed jobs are run again | S1.1c-16, the small sprint for the Linux jobs, before S4.1 (owner, 2026-12-17) |
| The macOS jobs fail when the project's Mac has its lid shut ([the three red nightlies](#the-red-nightlies-of-2026-12-24-to-2026-12-26)). It weighs more once the Linux jobs run there too | S1.1c-16 (owner, 2026-12-26) |
| The weekly canary is red (50816169477, 2026-12-21): Python 3.15.3 is out, and `test_manifest` pins 3.15.2 | S1.1c-16 (owner, 2026-12-26) |
| The 106 survey findings rated later that have no end ([list](s1-1c-13-findings.md)) | every sprint from S4.1 on picks from them until the list is empty, those of the directories it touches first (owner, 2026-12-17; after S4.2 too, by the answers later that evening) |
| `TestHandleReachesNoModel`'s walk stops at the runtime's app list, behind an atomic pointer, so nothing in it is checked (#103's description; older than the sprint) | completed, as the owner asked (2026-12-17, later in the evening): #110 walks into the app list (6c42c493); #112 reads it through `AppListForTest` and fails on what it cannot read (d86e41b9, 211472b3) |
| `PAST_SITES` in `gate/bench/rename_reach.py` (#99) | removed by #119 (a9fb0318) after the final re-proof (acceptance line 4); the tools that proof used are tagged `s1-1c-13-proof-tools`, at 76391438 (AR-6; owner, 2026-12-18, in the afternoon, and 2026-12-19, in the evening) |
| AR-7, AR-8 and AR-10's cost: the rename group's own grounds for a name's readers; the proof tools' size, positional results and dead paths; one `git show` per file and side | S1.1c-15 (AR-7 and AR-8: owner, 2026-12-18, in the afternoon) |
| Later, found while building #115: the `testreach` row matches calls by name, so a new helper named like an attribute elsewhere (`renamed`) was taken for `idmap.renamed`, a call that runs a child process | S1.1c-15 |
| 18 checks with neither a plant nor an approved exception. #107, W3s-128 (`a811eb5f`): 14 set-up lines of the class's `commit()` and `base()` helpers in `gate/runner/tests/test_apidiff.py`, 12 of the parent's between 137 and 154, and :142 and :145 as the commit adds them. #106, W3s-153 (`669ee7e5`): `internal/parser/fragment_validator_test.go:45`, the `runValidatorCases` call. #87, G6-5 (`2b280c87`): `tools/archcheck/archcheck_test.go:1495` at the parent, the `UnusedTargetLines` call. #88, P2-25 (`9f972891`): `gate/runner/tests/test_aging.py:395` at the parent. #87, G4-14 (`ddbbadca`): `internal/parser/fragment_rules_test.go:331` | S1.1c-15, as open coverage gaps (owner, 2026-12-25) |
| Two limits of `testledger.plant_findings`. It keys a place by file and line, with no side, so it misreads an exception where a check before the commit and one after it share a line (`08c78726`, `corpus_test.go:69`; `2b280c87`, `archcheck_test.go:1487`). In Python it reads the assertions of class methods only, so a check in a module function is not compared | S1.1c-15 (the first: owner, 2026-12-20) |

The final re-proof and #117 to #119 forward nothing new; the last two rows are the plant check's.

**Names the proof refused, kept as they are** ([owner, 2026-12-07](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built): a refused rename goes to S1.1c-15). Each was looked up on `main` @ 9d299dbb. The owner changed this on [2026-12-16](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built) for the names that tell history: they are renamed by hand, and the naming rule finds none of the names below.

| Why | Names |
|---|---|
| `fmt` or `reflect` may read the name | playback: `hpLastLine`, `hpRepeat`, `ldWorld`, `ldEntry`'s `K` and `Kind`, `lvLog`, `lvBody`, `frFar`, `eqState`, `ldBody`, `bdStuck`, `frGated`; runtime: `rgCount`, `rgState`, `cgPass`, `cgState` |
| A tool's test data or another file holds the name | `TestDrainBarrier`, `TestValidCorpus`, `peoOperandRows`, `fcAB`, `corpus` (conformance), `TestDecodeAllocationBudget`, `TestWalkersMatchTheReference` |
| A production file or a gate driver names it | `TestBaseline` (`gate/baseline/regen.py`), `TestDeterminismGolden` (`gate/registry.json` and two drivers) |
| A test file's method on a production type | `inflightGate.cgRead` |
| Outside what the proof reads, or golden data | The program name `qa-eq`, the `vsc-f…` program names in `lexer_test.go`, ten case names in `internal/event/order_test.go` |
| The Python lanes: no refusal is recorded; the lanes left these, and they go to S1.1c-15 with ARCH-P-10 and -12 ([owner, 2026-12-17, in the evening](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), 8); looked up on `main` @ a9fb0318 | `T09` (`gate/proofs/drivers/test_differential_swap.py`), `INDENT_07_36` (`test_conformance_planted.py`), `LAST_LINE_09` (`test_regen_baseline.py`); bench's `Base` (`gate/bench/tests/support.py`), and `Scan` (`gate/runner/tests/support_rows_vulns.py`) beside `VulnsScan` |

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
             ☑ owner decisions recorded ☑ ADRs written for lasting decisions (none needed: the lasting rules are in naming.md and testing.md; owner, 2026-12-26, 6)
Build (G2)   ☑ every lane at T2 ☑ T3 combine-check exit 0 (T4, which holds T3's rows, ran green in CI on every pull request's last head; line 6)
             ☑ conformance cases for every construct shipped or changed — n/a (no construct)
             ☑ tests on the real code (the sprint moves and renames cep's own tests, and each keeps what it checks: line 4) ☑ every breaker's red test committed (#100's and #108's with their merges)
Review (G3)  ☑ architecture review of the combined diff: no drift (Go lanes: done, ARCH-G and ARCH-L; Python lanes: done, ARCH-P; the combined Python proof tools: done, AR in docs/reviews/s1-1c-13-python-proof-architecture.md, its fixes merged in #116, #115 and #119; AR-3 ends with this close-out)
             ☑ QA break-it run (the tools' own went out at the scope-down, owner, 2026-12-06, 4; the blind QA break-it reviews of #90, #93, #99 and #100 took the two proofs)
             ☑ every finding fixed, forwarded (owner consent for blockers) or rejected with reason
Verify (G4)  ☑ T4 strict-gate / CI exit 0, run complete (#98 49751641655, #85 49756800048, #86 49761891461, #87 49762942139, #88 49991126042, #102 50063970706, #106 50063323455, #105 50071466451, #107 50073324808, #100 50210886802, #110 50211797223, #111 50213691538, #112 50217609277, #108 50245633601, #113 50245677790, #116 50313501076, #115 50325837090, #117 50435367321, #118 50435369300, #119 50481075272; main @ 9d299dbb 50074543749 and @ a9fb0318 50532139217; the nightly on a9fb0318 51300947190; this close-out at a7e78dc9 51968673561)
             ☑ owner's check passed (owner, 2026-12-26, 5: the move proof accepts the real commit ec28e9c8 and refuses it with one assertion flipped, run by the coordinator, the result accepted by the owner; the rule-file changes confirmed as intended)
             ☑ every acceptance line met by its named proof, but for 8 (met: 1 for the names, 2 to 7, 9 and 10, 4 with 18 checks without a plant forwarded; 8 for #102 and #106, closed as missed for the eighteen other merges, owner, 2026-12-26)
Exit (G5)    ☑ the pull requests above, ≤ 100 commits each, merged by the owner (#114, this close-out, last)
             ☑ main CI green on the merge commits (9d299dbb green, 50074543749, and every merge since, to a9fb0318, 50532139217; on #114's own merge, the owner reports it)
             ☑ sprint record + five-line retro ☑ known issues (S1.1c-13-1, R6; its row reaches main with this close-out) ☑ sprint-plan §Status line
             ☑ documents reconciled (plan + reasons only) ☑ memory updated
             ☐ worktrees removed: not yet, by the owner's word (the sprint's leftover branches and worktrees are kept until right before the next sprint starts: the owner, 2026-12-18, at night)
             ☑ points and duration recorded (≈ 49 SP inferred at the design re-review; from 2026-12-04 to 2026-12-26)
             ☑ the row closed in gate/sprints.json as in the plan table (the T2 pin; S1.1c-1)
```

## Retro

### Mini-retro — S1.1c-13

1. **Worked —** each Go commit carries its own proof: 249 commits changed 309 Go test files in four pull requests, each re-proven in CI, and no production file changed.
2. **Missed —** the proofs were not sound when the lanes began. PR 1's blind review ran beside the pilot lane, not before it, and every later review of the two proofs found false passes (PR1B, RULES, RR, RR2, QA90, QG2, QC and QD in Go; PR1B, QA92, QA93, QA99, QB99 and QE in Python). No real commit was found to use one, but each fix meant proving the recorded commits again.
3. **Missed —** the card's nightly on each branch before its merge ran for none of the four Go pull requests, nor for #88's last head, #105 or #107, though S1.1c-12's retro had made the rigs a checklist.
4. **Friction —** #92 and #94 merged before their blind reviews ended; those found four blockers and one, and #93 and #96 had to follow.
5. **Change next sprint** *(all four are in [the sprint model](00-sprint-model.md)'s quality bar, §10: [owner, 2026-12-26](decisions.md#owner-decisions-2026-12-26--s11c-13s-close-out), 3)* **—**
   1. a proof tool passes its blind review before the work that relies on it starts;
   2. when a second review finds new forms of the same gap, the pattern is banned by a gate rule instead of judged more cleverly: four rounds on start-up order and three on names in strings ended only that way (#90, #99);
   3. a pull request's description lists the card's rigs with each run's id, and the owner is not asked to merge while one is empty;
   4. a pull request that changes a proof or the gate merges only after its blind review has reported.

**Size:** ≈ 26 SP at the plan check, ≈ 49 SP at the design re-review (inferred), against a cap of 2 weeks that ended on 2026-12-18. The work ended on 2026-12-26, eight days over the cap; the sprint closes with #114's merge.
