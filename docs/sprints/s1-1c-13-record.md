# S1.1c-13 — sprint record

**Sprint:** S1.1c-13 — the tests' level, home and name · **Routine:** full, no semantics panel ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-plan-check), 1) · **Size:** ≈ 26 SP as sized against the 2-week cap · **Branch:** `s1-1c-13/integration` (PR #82)
**What to build and how each item is proven:** [the plan check §12](s1-1c-13-plan-check.md#12-the-card) · **How it runs:** [the plan check §1](s1-1c-13-plan-check.md#1-routine-shape-waves) · **Process:** [00-sprint-model.md](00-sprint-model.md)

*This record holds the plan check, the owner's decisions at the gates, every proof as it is made, the done-done checklist and the retro. Status stays in code and git.*

***Close-out draft, 2026-12-16, written on `main` @ e1c7b2e2 while the sprint runs.** "OPEN:" marks a fact not known yet or an answer not given yet; no OPEN may be left at G5.*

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

**Outside the sprint, the same day:** the 15 `golangci-lint` entries of `tools/allowlists/vulns.json` (expiry 2026-12-14) are not renewed now; upstream's latest release is still v2.15.0.

**At G0 — 2026-12-04:** the marker commit 579511a3; main's CI green on #81's merge 6072b817 (the owner's report).

## How it runs

As [the plan check §1](s1-1c-13-plan-check.md#1-routine-shape-waves): W0 (the table, its commit plan and the design note; G1) → W1 (TG, TP, TS) and its break-it → PR 1 (#82) → the dry run → W2 (six lanes) and W2s → PR 2, PR 3 → S4, W3 (five lanes) and W3s → PR 4. Up to six agents at once.

## Pull requests

Dates are the merge's, in UTC; each was rebased onto `main`.

| PR | Merged | Commits | What it holds |
|---|---|---|---|
| #83 | 2026-12-04 | 55 | Test comments, then production comments, say what the code does, without history ids |
| #84 | 2026-12-04 | 31 | The same, part 2 |
| #82 | 2026-12-12 | 8 | PR 1: the sprint marker, the plan check, the design note and its reviews; the two proofs of schema-2 maps, `testlist` under maps, the ledger as built, the naming and import rows (built, not registered), the fuzz seed check, the new goleak and nightly race rows |
| #92 | 2026-12-15 | 14 | The `testlist`, Python proof and parity fixes the lanes needed; the owner's answers of 2026-12-09 to 2026-12-13 |
| #93 | 2026-12-15 | 7 | The gaps #92's blind review found (QA92) |
| #94 | 2026-12-15 | 4 | A CPU hog that died early leaves no other running; macOS's EPERM read as "nothing left to stop" |
| #95 | 2026-12-15 | 3 | The owner's answers of 2026-12-13 and 2026-12-15 |
| #96 | 2026-12-15 | 5 | The gaps #94's blind review found (QA94) |
| #97 | 2026-12-16 | 1 | The owner's answers of 2026-12-16 |
| #90 | 2026-12-16 | 66 | No start-up side effects in cep's Go code (`startup-effects`, in the `archcheck` row), and the Go move proof that relies on it |
| #98 | 2026-12-16 | 64 | PR 2a: the root's, io's, runtime's and playback's tests, first half |
| #85 | 2026-12-16 | 50 | PR 2b: the second half, the scenario package's tests and five moves between packages |
| #86 | 2026-12-16 | 73 | PR 3a: clock, expr, metrics, model, partition, plan, table, text and validate |
| #87 | 2026-12-16 | 62 | PR 3b: event, parser, conformance and the tools |
| #88 | OPEN | 85 | PR 4a: the gate's Python tests (support, runner, bench, drivers) |
| #89 | OPEN | 14 above #88 | PR 4b: the gate's Python tests (toolchain, canary, CI, hooks, coverage) |
| #99 | OPEN | 39 | Test code reaches another test module only by importing it (`testreach`), and the Python proof that relies on it |
| #100 | OPEN | 28 | The gaps #90's blind review found, and the nightly `test-order` row |
| OPEN: the rest | | | The support-module lanes' commits (local `asm/pr4c`, 41 above `asm/pr4b`), the stale test-file mentions (`fix/stale-test-file-mentions`), this close-out |

Outside the sprint: #91 (2026-12-13, 4 commits), golangci-lint v2.16.0 and Go 1.27.5 ([owner](decisions.md#owner-decisions-2026-12-12--outside-the-sprint-the-linters-advisory-and-the-macos-runners)).

## Measured results

*(filled as the waves land: each acceptance line's proof, as a number)*

- **The new nightly race rows' walls** (20 race runs of one package, the first nightly on the branch, run 47351544949; the local provisional walls in brackets): race-stress-conformance 16.9 s (5.7), race-stress-validate 60.8 s (89), race-stress-event 981.9 s (776), race-stress-plan 25.3 s (42). Each go timeout is at least 3 × its wall: event's rises from 39m to 50m (timeout_s 3180); the others keep 5m (480). The run's `pytests` job was never given a macOS runner (GitHub's capacity notice), so its failed jobs were re-run.

### The acceptance lines ([the card](s1-1c-13-plan-check.md#12-the-card)), checked on `main` @ e1c7b2e2

| # | Line | State | Evidence |
|---|---|---|---|
| 1 | Every test file has a row, lives where it says, and is named for a production file or a listed topic | **open** | The table is not committed and its check is not built ([owner, 2026-12-06](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), 7 and 8), so only the names can be checked. The ledger's file-name rule (`testledger.name_faults`), run by hand, names 64 files: 42 Python, for #88, #89 and `asm/pr4c`, and 22 Go: 16 in `tools/astequal` (the tools' freeze), `scenariorule_test.go` and `startupeffects_test.go` in `tools/archcheck`, three `inline_test.go` (from #91) and `internal/runtime/error_semantics_test.go`. No gate row runs the rule. OPEN: list the topics or rename the files |
| 2 | No history name in a test or support module | **open** | The `testnames` row is built and has its planted driver, but it is not in `gate/registry.json`. Run by hand over 626 files: 121 hits, 11 in Go (each a kept name below, or `nr1Shape` in `tools/astequal`) and 110 in Python. On `asm/pr4c` @ bb8346b3: 11 and 30. OPEN: how the kept names pass when the row turns on |
| 3 | No Python test or support module imports a test module | **open** | The `testimports` row is built, not registered; by hand it names 39 imports on `main` and 12 on `asm/pr4c` |
| 4 | Every commit keeps what each test checks and what runs it | **Go: met by #90's proof; Python: open** | The ledger's check is replaced by CI's re-proof of every commit ([owner, 2026-12-06](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), 5). All 249 commits of #98, #85, #86 and #87 passed, 236 of them with a map: runs 49751787233, 49752096749, 49752161548, 49757345210. The commits on `main` have the same patches and trees as the proven ones. OPEN: the same 249 under #100's proof (run 49764522281: 19 of 20 jobs green, job 4 lost its runner and must run again); #88, #89 and `asm/pr4c` under #99's; where the coordinator's comparison of plants with touched checks is recorded |
| 5 | The scenario package imports only public packages | **met** | `tools/importcheck/rules.json`'s entry, pinned by `tools/archcheck/scenariorule_test.go`; `archcheck` PASS on `main` (run 49764248548) |
| 6 | Each package keeps its floor from its own unit tests | **met for Go** | `coverage-inclusion` PASS, covered 16, at T4 on each head: 49751641655 (#98), 49756800048 (#85), 49761891461 (#86), 49762942139 (#87), and on `main` (49764248548). OPEN: the open pull requests' heads |
| 7 | Every survey finding has one disposition | **open** | OPEN: the document that lists every G3, G4, G8, G7 and carried finding with its end ([owner, 2026-12-06](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), 8). It needs the tests table, which is not in the repository; the maps name a survey finding only where a body changed or a test went |
| 8 | No net escapes: the nightly `nets` job green on each branch before its merge | **missed for Go; open for Python** | No nightly ran on the branch of #98, #85, #86 or #87 (`nightly.yml`'s run list); `nets-anchors` passed on each head. The last nightly before those merges (49667483542, `main` @ c09ce63b) has `nets` green. OPEN: the first nightly on `main` after e1c7b2e2; one on each Python branch before its merge |
| 9 | No old name left in a live file | **open** | A scan of the Go, Python and live documents finds seven mentions of a file or test that is gone, fixed on `fix/stale-test-file-mentions`, and one in `gate/runner/tests/test_breakit_s11c2.py`, still there on `asm/pr4c` |
| 10 | Every fuzz seed directory names its target | **met** | `gate/runner/tests/test_rows_gofuzz_corpus.py`, in the `pytests-runner` job, green on `main` (49764248548). #100 adds that a moved target takes its seeds with it |

## Test material

*(filled in W0 and W1: the table, the maps, the planted cases)*

## Scope changes

- **2026-12-04, during W0** ([owner](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table)): in — the findings that change a test's body (about 20, each with a plant proof), every history id in test comments (about 845 lines, beyond the 169 G7 ids), `conformance/`'s goleak and nightly race checks. Size ≈ 26 → ≈ 31 SP (inferred); nothing moved out.
- **2026-12-04, during W0, the second batch** ([owner](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table-the-second-batch)): in — history ids in test failure messages and table labels (string edits); the table counts 68 body changes, not about 20. Size ≈ 31 → ≈ 35 SP (inferred); PR 3 may be cut in two before its wave.
- **2026-12-04, the comments PR and table reviews** ([owner](decisions.md#owner-decisions-2026-12-04--s11c-13s-comments-pr-and-the-table-reviews)): in — history ids in production comments (from S1.1c-15); goleak and nightly race rows for validate, event and plan; a fifth pull request for the comment fixes. S1.1c-15 shrinks by the production comments.

- **2026-12-04, design re-review** ([owner](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-re-review-and-the-sprints-size)): W1 measured at ≈ 20 SP (plan ≈ 6); the sprint ≈ 35 → ≈ 49 SP (inferred); TG and TP split before they start; in — the history ids of `docs/language/checks/executor.py` and `test_semantics.py`.
- **2026-12-06, the scope-down** ([owner](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built)): out — the ledger's enforcement (the plant runner's proof mode, the whole-table mode, the committed tests table), the tools' break-it and the dry run; in — a pilot lane (G1), the coordinator's re-run of every commit's proof and listing per pull request, a no-production-change check per pull request; PR 1 squashed by tool area; the refactor is 307 commits in five pull requests. Not built and listed: `testlist`'s wider Python listing (`docs/language/checks/test_semantics.py`), the Python proof's judgement of a literal's `test` key (`testlist` names a wrong one as a lost subtest), the commit order of maps in the re-anchor pairs.

## Findings

The plan check's are in [its §10](s1-1c-13-plan-check.md#10-reviews-of-this-plan-check); the design note's and the table's in their reviews in [docs/reviews](../reviews/). Below, each later blind review. A sha is on `main` unless its pull request is named; "proposed" is the draft's word where no disposition is recorded yet. OPEN: every report below but the first lives only in the sessions' scratch folders; commit them to `docs/reviews/`.

**The tools of PR 1** ([QA](../reviews/s1-1c-13-pr1-qa.md), 2026-12-06), fixed inside #82; the shas are on `s1-1c-13/w1-history`, since #82 was squashed by tool area:

| Finding | Severity | End |
|---|---|---|
| QA-1 and -2, -3, -4, -5, -6, -11 | blocker | fixed, 565e7fba, dbfa3dec, 55892db6, 5c5eeb97, 24f87201, 3ce9c855 |
| QA-7, QA-9 | should-fix, later | fixed, 55426a0c, b5752361 |
| QA-8, QA-10 | should-fix, later | OPEN: no disposition recorded |

**The Go proof** (tools/astequal, tools/archcheck/startupfx):

| Finding | Severity | End |
|---|---|---|
| PR1B-1, -2 | blocker | fixed, e78dbd2e |
| PR1B-3 | blocker | fixed, 3d63ac07 (the owner's 2026-12-10 rule), then replaced by the start-up rule, 7289376d |
| PR1B-4 | should-fix | fixed, d0dbd54e |
| PR1B-9, -10 | later | OPEN: proposed forwarded, S1.1c-15 |
| RULES-1 to -6 | blocker | fixed, b9a90f29, 522b68ea, 38ae0702, 217af825, dbffd919, 7742b573 |
| RULES-7, -8 | later | rejected: the behaviour is right as written, d4dcecaa and a38ca4b8 say why |
| RR-1 to RR-7 | blocker | fixed, 4490bc17, da3e4478, 56e8d4ed, 0a2b0311, 30316f51, 3de8f26e, 4d351afb |
| RR-8 | should-fix | forwarded, S1.1c-15 (owner, 2026-12-13) |
| RR2-1 to -6 | blocker | fixed by the rule that replaced the analysis: 7289376d, 8061d05e, 885655f9 |
| RR2-7 | should-fix | in part: `fmt.Errorf` values accepted; imports with start-up work still refused, the owner's rule |
| QA90-1, -2 | blocker | open on #100: the run-time check stays as a second net, and every test runs alone and shuffled instead (9721b1cc, b5fc6da2; owner, 2026-12-16) |
| QA90-3, -4, -5, -6, -7a | blocker | open on #100: 569a2c0c, f6936494, 772015b2, 9e9c67c0, 251eb96b |
| QA90-7b | should-fix | rejected: a written limit (#100's description) |
| QA90-8 | question | answered: covered by running each test alone (owner, 2026-12-16) |
| QA90-9, -10 | should-fix | open on #100: bbc226e2 and dcf38e57; c518ef86 |
| QA90-11 | later | OPEN: proposed forwarded, S1.1c-15 |
| QA90-12 | later | open on #100: 5cc0aa70, 3618d5ac |
| QA90-13 to -19 | blocker | open on #100: bdf50e92, 9fd3f8db, a039a59e, 08982628, e14e7e84, e45d40d3, ed2c69f1; forwarded past #90 with the owner's consent (2026-12-16) |
| QA90-20 | later | OPEN: proposed forwarded, S1.1c-15 |
| QG2-1 | blocker | open for #100: 7b51f491 on `s1-1c-13/qg2-a`, not pushed |
| QG2-2 to -10 | blocker | OPEN: being fixed before #100 merges; the owner's answer (2026-12-16) is not in decisions.md yet |
| QG2-11, -12 | should-fix, later | OPEN: the same |

**The Python proof and `testlist`** (gate/bench, gate/runner's reach rule):

| Finding | Severity | End |
|---|---|---|
| PR1B-5, -6, -8 | blocker, should-fix, should-fix | fixed, e321f7d6, bcd4af4f, 67d3d39f |
| PR1B-7 | later | fixed, c18083af |
| QA92-1 to -4 | blocker | fixed, 2d29d1e9, fbde2bc3, c18083af, 9b2d784b |
| QA92-5, -8 | should-fix | fixed, 0399f6e6, c18083af |
| QA92-6 | later | fixed, 56abd026 |
| QA92-7, -9, -10, -11 | later | OPEN: no disposition recorded |
| QA93-1, -2, -3, -5, -6, -7 | blocker | open on #99: the pattern is banned (4e235412) and the proof checks the ban on both sides (bd5bb5d7, 8a7657d8); forwarded past #93 with the owner's consent (2026-12-15) |
| QA93-4 | blocker | open on #99: module-wide set-up banned, 4e235412 |
| QA93-8, -9 | should-fix | open on #99: 8a7657d8, d09ba11a |
| QA93-10, -11, -13 | later | OPEN: proposed forwarded, S1.1c-15 |
| QA93-12 | later | open on #99: program text that imports a test or support module is refused, a5cab27e, e43820d2 (owner, 2026-12-15 and 2026-12-16) |
| QA93-14 | later | fixed, 6c35dda4 (the record) |
| QA99-1, -3, -5, -6 | blocker | open for #99: 75c86781, aa52c492, d783d576, 599c57a4 on `s1-1c-13/py-join2`, not pushed |
| QA99-2, -4 | blocker | open for #99: ef7d3a40 and 17d3ffa2 on `s1-1c-13/py-fix-b`, not pushed or joined |
| QA99-7, -12 | should-fix, later | open for #99: 54ce075a, 364549db on `s1-1c-13/py-join2` |
| QA99-8, -9, -10 | should-fix, should-fix, later | open for #99: b4cdb13d (in part; its docstring names the forms it does not see), 865e788a, 5fe12d48 on `s1-1c-13/py-fix-b` |
| QA99-11 | later | open for #99, in part: 359367375 (the removal); OPEN: the split and the refused library calls |

**The gate's processes** (#94, #96):

| Finding | Severity | End |
|---|---|---|
| QA94-1, -2, -3 | blocker, should-fix, should-fix | fixed, 96c221ac, 80955822, 6666bfce |
| QA94-5, -7 | later | fixed, c09ce63b, 5aa09103 |
| QA94-6 | later | rejected: a dead hog fails the run on Linux too, which is right (#96's description) |
| QA94-4, R1 to R5 | later | forwarded, below |
| R6 | should-fix | forwarded, below |

**The Go tests** (#98, #85 to #87):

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
| QA-L-3, QAL2-2 | should-fix | OPEN: `gate/runner/tests/test_breakit_s11c2.py` still names the deleted `tools/archcheck/breakit_s11c2_test.go`, on `main` and on `asm/pr4c` |
| QA-L-4 | later | OPEN: no disposition recorded |
| QA-L-5 | later | rejected: both checks stand before the first changed statement, so no plant is owed |
| QA-L-6, -7, -8 | later | fixed, 16f53afc; beacc42e; the maps as merged prove |
| QAL2-1, -3, -4 | should-fix, later, later | fixed, 54e0bd42 and 96844739 (the harness refuses a timestamp RFC 3339 cannot write, and moved) |
| QAL2-5, -6, -8, -9, -11 | later | fixed, 16f53afc, da2cdae0, a4109933, e1c7b2e2, and the pull requests as merged |
| QAL2-7 | later | fixed, 8a6f2da0, b430bb90; `t0` forwarded, below |
| QAL2-10 | later | OPEN: proposed rejected (a form only; the proof accepts both) |

**The Python tests** (#88, #89, `asm/pr4c`):

| Finding | Severity | End |
|---|---|---|
| ARCH-P-1, -2 | should-fix | OPEN: in part on `asm/pr4c` (support modules for rows, smells, deps, vulndb, parity, install); 12 imports of a test module are left |
| ARCH-P-5, -6 | blocker for exit, should-fix | OPEN: in part on `asm/pr4c`; 16 modules there still carry a history name |
| ARCH-P-3, -7 | should-fix | OPEN: -7's two messages still cite "design §…" on `asm/pr4c`; -3 not checked |
| ARCH-P-4 | should-fix | open: 062a1800 on `asm/pr4c` |
| ARCH-P-8 to -14 | later | OPEN: no disposition recorded |
| QA-P-1 | should-fix | OPEN: the two plants for `test_gorun`'s lambda checks (#88) |
| QA-P-2, -3, -4, -6 | later | recorded: plants keyed, broad or on a neighbour, accepted as such. OPEN: the thread-count-keyed plants shown to the owner |
| QA-P-5 | later | rejected: the owner approved the class of exception (2026-12-04) |
| QA-P-7 | later | forwarded, S1.1c-15 |

**Seen at the close-out:** a nightly whose failed jobs alone are run again cannot turn green: `strict-gate` asks for every job's records under the new attempt's number (`records-lint-2`), and the jobs that passed at first uploaded theirs under `-1`. Runs 49667483542 and 47351544949 are red for it alone after the re-run. OPEN: proposed should-fix, a backlog row.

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
| The stale `t0` in `io/inmemory`: #100 lets the proof accept its removal | OPEN: after #100 |
| `docs/language/checks/test_semantics.py`'s and `tools/astequal/tokenrule_test.go`'s check labels | OPEN: #99's string-only maps make them provable |
| ARCH-G-13 to -21, QA-G-7 to -10, QA-P-7 | S1.1c-15 |
| `PAST_SITES` in `gate/bench/rename_reach.py` (#99) | deleted at this close-out, after the last Python commit is re-proven |

**Names the proof refused, kept as they are** ([owner, 2026-12-07](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built): a refused rename goes to S1.1c-15). Each was looked up on `main` @ e1c7b2e2. First in line: `TestBkEmitOnUnknownStreamCrashesProcess`, whose name says the opposite of what it checks.

| Why | Names |
|---|---|
| `fmt` or `reflect` may read the name | playback: `hpLastLine`, `hpRepeat`, `ldWorld`, `ldEntry`'s `K` and `Kind`, `lvLog`, `lvBody`, `frFar`, `eqState`, `ldBody`, `cnFailWriter`, `cnEndless`, `cnFailing`, `bdStuck`, `frGated`; runtime: `rgCount`, `rgState`, `cgPass`, `cgState`, `qaCounted`; partition: `bkState`, `bkBody`, `bkQuiet`; root: `bkErrWriter` |
| A tool's test data or another file holds the name | `TestBkEmitOnUnknownStreamCrashesProcess`, `TestDrainBarrier`, `TestValidCorpus`, `peoOperandRows`, `fcAB`, `corpus` (conformance), `TestDecodeAllocationBudget`, `TestWalkersMatchTheReference` |
| A production file or a gate driver names it | `TestBaseline` (`gate/baseline/regen.py`), `TestDeterminismGolden` (`gate/registry.json` and two drivers) |
| A test file's method on a production type | `inflightGate.cgRead` |
| Outside what the proof reads, or golden data | `BK_CHILD`, the program name `qa-eq`, the `vsc-f…` program names in `lexer_test.go`, ten case names in `internal/event/order_test.go` |
| OPEN: the reason | `qa` (`internal/expr/helpers_test.go`), `nr1Shape` (`tools/astequal/link_test.go`); the Python lanes' names |

Gone since they were listed: `bkParkCtx` (8a6f2da0), `cvKey`, `TestBreakitActivateRacesRemove` (47b04cdf) and the stale `TestIngestFlagDeclaredStream` timing entry.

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
             ☐ tests on the real code ☐ every breaker's red test committed (OPEN: #99, #100)
Review (G3)  ☐ architecture review of the combined diff: no drift (Go lanes: done, ARCH-G and ARCH-L; OPEN: Python as combined)
             ☐ QA break-it run ☐ every finding fixed, forwarded (owner consent for blockers) or rejected with reason (OPEN: the rows above)
Verify (G4)  ☐ T4 strict-gate / CI exit 0, run complete (#98 49751641655, #85 49756800048, #86 49761891461, #87 49762942139; main @ e1c7b2e2 49764248548; OPEN: the rest)
             ☐ owner's check passed (OPEN)
             ☐ every acceptance line met by its named proof (met: 5, 10, and 6 for Go; 4 for Go by #90's proof; missed for Go: 8; open: 1, 2, 3, 7, 9 and the Python halves)
Exit (G5)    ☐ the pull requests above, ≤ 100 commits each, merged by the owner (OPEN: #88, #89, #99, #100 and the rest)
             ☐ main CI green on the merge commit (OPEN)
             ☐ sprint record + five-line retro ☐ known issues (OPEN: R6) ☐ sprint-plan §Status line
             ☐ documents reconciled (plan + reasons only) ☐ memory updated
             ☐ worktrees removed ☐ points and duration recorded (≈ 49 SP inferred at the design re-review; from 2026-12-04 to OPEN)
             ☐ the row closed in gate/sprints.json as in the plan table (the T2 pin; S1.1c-1)
```

## Retro

### Mini-retro — S1.1c-13 (draft)

1. **Worked —** each Go commit carries its own proof: 249 commits changed 309 Go test files in four pull requests, each re-proven in CI, and no production file changed.
2. **Missed —** the proofs were not sound when the lanes began. PR 1's blind review ran beside the pilot lane, not before it, and every later review of the two proofs found false passes (PR1B, RULES, RR, RR2, QA90 and QG2 in Go; PR1B, QA92, QA93 and QA99 in Python). No real commit was found to use one, but each fix meant proving the recorded commits again.
3. **Missed —** the card's nightly on each branch before its merge ran for none of the four Go pull requests, though S1.1c-12's retro had made the rigs a checklist.
4. **Friction —** #92 and #94 merged before their blind reviews ended; those found four blockers and one, and #93 and #96 had to follow.
5. **Change next sprint** *(1 is agreed; 2 to 4 are proposals for the owner, ground rule 22)* **—**
   1. a proof tool passes its blind review before the work that relies on it starts;
   2. when a second review finds new forms of the same gap, the pattern is banned by a gate rule instead of judged more cleverly: four rounds on start-up order and three on names in strings ended only that way (#90, #99);
   3. a pull request's description lists the card's rigs with each run's id, and the owner is not asked to merge while one is empty;
   4. a pull request that changes a proof or the gate merges only after its blind review has reported.

**Size:** ≈ 26 SP at the plan check, ≈ 49 SP at the design re-review (inferred), against a cap of 2 weeks that ends on 2026-12-18. OPEN: the closing date.
