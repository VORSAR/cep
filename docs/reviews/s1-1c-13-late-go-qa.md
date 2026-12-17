# S1.1c-13's late Go commits — blind QA review

*The blind QA review of the last 60 Go commits of PR 2, PR 3a and PR 3b, 2026-12-13, by a fresh reviewer. They merged in [#98](https://github.com/VORSAR/cep/pull/98), [#85](https://github.com/VORSAR/cep/pull/85), [#86](https://github.com/VORSAR/cep/pull/86) and [#87](https://github.com/VORSAR/cep/pull/87); the [review of the fixes](s1-1c-13-late-go-fixes-qa.md) followed. Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

Reviewer: QA, blind. Scope: the 60 commits in late-go-commits.txt (pr2 33, pr3a 11, pr3b 16). Read only; no checkout, commit, branch or worktree.

## Note first: the branches moved during the review

origin/s1-1c-13/pr2, pr3a and pr3b were pushed again while the review ran (reflog: pr2 583ebd8a -> 0288909a at 00:16:46, pr3a 8ca24644 -> e4809fac at 00:17:40, pr3b 943a2d41 -> 49f1d580 at 00:19:05). I checked: all 60 listed commits have the same `git patch-id --stable` in the new branches, and the new heads differ from the reviewed heads only in tools/astequal/* and gate/toolchain/parity.py (+ its test), so the base was rebased onto new tool fixes. The findings below hold for both the listed SHAs and the new heads. Line numbers are at the listed SHAs.

## Findings

### QA-L-1 - should-fix - db5b33e2 (with 27f76f08): the scenario row's budget pin is out of step with its package
- Before: gate/runner/tests/test_rows_go.py:55 at db5b33e2 `"race-stress-scenario": 4.4`, under a comment saying a row no nightly has run yet "holds a local wall (its package's go test -race on the pinned go)". The commit body says "4.4 s for 20 runs".
- After: 27f76f08 moves TestTwoInPredicatesAgreeUnderUpserts into conformance/scenario. The pin stays 4.4 at pr2's head.
- Evidence (ran, pr2 583ebd8a archive): `go test -race -count=20 -timeout 5m ./conformance/scenario` gives ok 23.251 s (wall 25.5 s). `-run '^TestAnAppRunsWhileAnotherDrainsOnAHeldSink$'` alone gives 1.704 s. So the package's local wall is about 5x the pin from 27f76f08 on.
- Impact: nothing turns red. The go -timeout 5m is still at least 3 x 23.3 s, and timeout_s 480 = 300 + 60 + 120 does not depend on the pin. But the budget's input is now wrong, and the comment's claim about it is false at the head.
- Fix: put the package's wall back in the pin in the commit that adds the second test (27f76f08), or in a follow-up gate commit.

### QA-L-2 - should-fix - 401b879a and b0aa9e4f: two test names and their failure messages claim a refusal the tests do not assert
- 401b879a: TestBreakitSendBatchIDBeyondTheLine -> TestSendRefusesABatchIDLongerThanARecordingLine (the old name was neutral), and TestBreakitTableWriteBeyondTheLineIsRefused -> TestTableWriteRefusesARowLongerThanARecordingLine. Both are in internal/playback/recording_limits_test.go (TableWrite :111, Send :152, at pr2).
- b0aa9e4f: their messages now end "; want TableWrite to refuse it" (recording_limits_test.go:121) and "; want Send to refuse it" (:161).
- What the tests assert: only `if rs := res.stats.Recording[0]; err == nil && rs.Failed` (:120, :160). The doc comments say "is refused by TableWrite, or the recording holds it" and "is refused, or the recording holds it". So a change that drops Send's or TableWrite's line bound passes green, as long as the recorder copes, under a name that says the call refuses.
- This breaks naming rule 11 (a name states the behaviour it asserts). Its sibling TestAPayloadWhoseCleanedTextOutgrowsTheLineIsRejectedOrReplays, renamed in the same commit, shows the "...Or..." form.
- Where the names came from: the survey proposed them (G3-180 and G3-182 in docs/reviews/s1-1c-7-survey-findings.md:397 and :399). I found no owner decision that fixes these two names.
- Fix: name and word them for the disjunction (for example ...IsRefusedOrRecorded / ...NeverEndsTheRecording; "want it refused or recorded whole"). Or, if refusal is the contract, strengthen the assertion to err != nil. That is a behaviour change, so test-first with a plant.

### QA-L-3 - should-fix - 9f98a926: a docstring now names a deleted file
- 9f98a926 deletes tools/archcheck/breakit_s11c2_test.go.
- gate/runner/tests/test_breakit_s11c2.py:208-210 (class TeethCountsWhatRuns) still says "The Go side is tools/archcheck/breakit_s11c2_test.go." I verified this at pr2, pr3a, pr3b, and also pr4a and pr4b, so no later PR fixes it.
- The Go side, the build-constraint `-cases` checks first written as TestBreakitCasesBuildConstrainedFile, now lives in tools/archcheck/main_test.go as TestCasesCountsNoCaseOfAFileGoMayNotCompile (:1354, in the "Build constraints, live verdicts, unused targets and the generated marker" block at :1346).
- The comment is false. It is not in a commit in scope, but 9f98a926 made it false.

### QA-L-4 - later - cdb2bfe4: the closed-runtime table's call order is now fixed
- Before: internal/runtime/lifecycle_test.go:224-239 (cdb2bfe4^) ranged over a map, so the ten entry points ran in a random order each run.
- After: helpers_test.go:440-463 checkEveryEntryPointErrClosed uses a slice in a fixed order (Add ... Remove last).
- Every entry point is still asserted ErrClosed, and plant G2-30#0 names the test before and after (I did not run the plant). The fixed order is deterministic, as the testing rules want. What is lost is the incidental check that no order of calls on a closed runtime (for example Remove before Activate) changes what a later call returns.
- Also: Add now gets runtime.App{} instead of lcApp(t). This is stricter: it pins that the closed check comes before validation, and lifecycle.go:48 does check that first. No loss.

### QA-L-5 - later (question) - cdb2bfe4: possible plant gap inside the 20-try loop
- The added loop (shutdown_test.go:109-113 after) sits inside the try loop. From the second try on, the kept assertions "Close during traffic" (before :101 / after :103) and "second Close" (before :105 / after :107) run after it.
- G2-30.json plants :89, :108 (the goroutine check) and the added :111, but not :101 or :105.
- No check is lost: those lines are unchanged and act on a new runtime each try. Whether the owner's 2026-12-04 rule ("every assertion kept beside changed non-assertion code carries its own plant") reaches them depends on astequal's cut for loops. I did not run astequal, so the coordinator should compare its units listing with the plant file.

### QA-L-6 - later - a740aeae, 12f25f6f: the import rules' note is incomplete
- tools/importcheck/rules.json "note" gives the owner decision behind each test_imports entry (2026-11-04, 11-06, 11-13). It does not mention the two new ones: runtime -> parser/validate/plan (plan check, answer 9) and plan -> clock (W0 second batch, answer 2).
- ARCHITECTURE.md §3 is annotated for both. The note is incomplete, not false.

### QA-L-7 - later - 07edc36c: testing.md names the old home of the drain-wait helper
- 07edc36c moves fcAwaitDrainRan from the root's helpers_test.go to conformance/scenario/helpers_test.go. At the heads it is defined only in conformance/scenario/helpers_test.go:64.
- docs/development/testing.md:5 (a standard this sprint reads) still says "the first specific one is `fcAwaitDrainRan` in the root package's `helpers_test.go`". That line sits in a dated "What exists (2026-11-06)" note, so it is historical in form. But the doc is live, and the code now says otherwise.
- docs/product/known-issues.md:9 ("The test helper `fcAwaitDrainRan` reads `AfterDrain`, so it moves with the fix") names no path, so it is still true.
- Fix: annotate testing.md:5 with the helper's new home (ground rule 4: annotate, do not rewrite).

### QA-L-8 - later - 7360357b, 5b4f99c5, 8c1a6d23: four reshape maps do not use the design's form for a file that keeps declarations
- docs/sprints/s1-1c-13-design.md:148 says a file named in both `from` and `to` of a reshape is a file that keeps part of its declarations.
- These maps list a file only in `from`, although the file stays and keeps declarations:
  - W2s-18 (7360357b): internal/playback/expect_test.go.
  - W2s-65 (5b4f99c5): internal/parser/fragment_rules_test.go.
  - W2s-71 (8c1a6d23): internal/parser/fragment_test.go and fragment_research_test.go.
- Nothing is lost:
  - My per-commit function check finds no lost test.
  - 8c1a6d23 has 37 top-level funcs in its from-files before, and 37 after across the from-files and the five new files.
- I did not run astequal to see whether it reads these maps as the design means.

## Checked and found sound (verified)
- db5b33e2:
  - registry row race-stress-scenario (nightly, blocking, timeout_s 480, --repeat=20 --timeout=5m ./conformance/scenario) matches its siblings field for field.
  - law instrument: the same 7 code files as every race-stress row; proof driver with 2 cases; min_wants 0; expected_scope matches.
  - nightly.yml: job with timeout-minutes 21 like the siblings; strict-gate needs and artifact download added.
  - test_rows_go.py: budget test and wrapper list added.
  - proofs floor 17 -> 18 = 58 driver modules - 40 excluded.
  - The planted driver mirrors the plan and validate rows' drivers (red names TestCount after 20 runs; green TestSign after 20 runs).
  - The row lands right after the first move into the package (07edc36c), as owner decision 2026-12-04 (design note, answer 1) says. The deferred line in tools/astequal/testdata/lines/deferred.txt matches.
- a740aeae and 12f25f6f: each adds one test_imports line, both decided by the owner on 2026-12-04 (plan check answer 9; W0 second batch answer 2). Runtime's tests still cannot import playback (not in imports or test_imports). Plan's production imports do not include clock; the allowance is for tests only. ARCHITECTURE.md is annotated.
- 9e6f62aa: the fragments instrument's code list and law "paths" gain the five fragment_*_helpers_test.go files that 8c1a6d23 created, which is every file the reshape created. The proofs TestEveryQuotedRuleFragmentParses (fragment_test.go:59) and TestTheRegistersValidatorEntriesFailAtTheValidator (fragment_validator_test.go:36) still sit in the files law names.
- Nets re-anchors (c9e00f28, 6499e3b1, 95ba05a1, ad31ae88): each names the renamed test in the right package. The one-commit stale windows (6a604dbd, 98691131, c2c0a99f, befb88f9) are what the owner's 2026-12-08 answer 2 allows.
- 0ca30b94: law proofs/0/test renamed; the kept old name at law.json:1997 is internal/validate's own TestDocsyncSeesPlantedDrift, which still exists.
- 98691131 and 8cecec04: the tripwire row's -run is renamed. Both determinism/tripwire drivers' anchor string and file path match the tree at each of 98691131, db3361bc and 8cecec04.
- 943a2d41 (body change):
  - The floor rises 21 -> 45. I counted 45 = 10 + 2 + 12 + 16 + 5 .cep files in the five corpus patterns.
  - It adds an empty-pattern check.
  - Plants cover every assertion of the three tests: corpus_test.go :66 and :69; golden_test.go :27, :32 and :60; trivia_test.go :32, :36 and :45; three "added" plants.
  - The exceptions (corpus_test.go:60, corpus_helpers_test.go:18 and :23, golden_test.go:23, :47, :50 and :56, trivia_test.go:27) are all in the owner's 2026-12-10 answer 4 (and 2026-12-09 answer 7).
- 8ca24644 (body change): buildChecked = checkedModel + tryBuild. It makes the same parse, Check, panic and error/nil checks as the copied buildProgram. The plants cover the old helper's four assertions and the test's.
- cdb2bfe4: adds checks, as covered in QA-L-4 and QA-L-5.
- No production .go file changes in any of the 60 commits. No touched test file carries a build tag.
- No test function is lost. A per-commit script compared every Test/Fuzz/Benchmark/Example function before and after each of the 60 commits, through each commit's own go renames and moves. Every one maps to a function after, and no commit changes the count. Its one hit was an artifact: 0ca30b94's expr rename reached validate's same-named test, which is kept.
- Gate data per head:
  - Every registry -run name, law proof test/go_test, law code and paths entry, nets test and nets pkg resolves at pr2, pr3a and pr3b.
  - Every gate/timing.json entry resolves at each of the 60 commits.
  - Per commit (a script over registry -run names, law proofs/go_test/code/paths, and nets test+pkg, at each of the 60 commits): the only stale entries are the four expected one-commit nets windows, each fixed by the next commit:
    - 6a604dbd: g2-111.
    - 98691131: G2-98.
    - c2c0a99f: G2-90a and G2-90b by name.
    - befb88f9: G2-90a and G2-90b by package.
    The owner's 2026-12-08 answer 2 allows these windows. Nothing else is stale.
  - timing.json changes across the scope are 11 renames, with count and timeout_s unchanged.
- Moves keep their rows:
  - root -> conformance/scenario: race T4 + race-stress-scenario.
  - root -> io/inmemory: race + race-stress-inmemory.
  - root -> conformance: race + race-stress-conformance. The conformance row's `-run ^TestCorpus$` keeps test_expect_planted's ran/failed lists exact.
  - playback -> runtime: race + race-stress.
  - playback -> validate, plan, event: race + their race-stress rows.
  - Every destination has the same goleak.VerifyTestMain harness.
- Copies: plan's t0 equals playback's ldT0 (10:00), and runtime's rtT0 likewise. Comments in moved files (scenario apps/table_snapshot, runtime program_helpers/sync_*/concurrency, inmemory headers, validate bounds_test, f6eb32f3's two file names) say true things.

## Note (pre-existing, not caused by a commit in scope)
- The comment "the case count is what the teeth pin" was on TestFragmentRules (fragment_rules_test.go:164 at 5b4f99c5^). 5b4f99c5 carries it to TestCheckMarkdownReportsEachRulesFault (fragment_markdown_test.go:40). I found no pin of fragCases' count in gate/ or tools/, before or after; law.json lists fragment_rules_test.go only as code. If no pin exists, the comment was already untrue before this sprint. Not verified further.

## What I ran (all in git-archive copies in a scratch folder; trees untouched)
- pr2 (583ebd8a):
  - `go test -count=3` and `-race -count=2` of the five tests 3eb5654d moved to internal/runtime, plus the two cdb2bfe4 tests: exit 0.
  - `go test -count=3 ./internal/runtime`: exit 0 (9.9 s).
  - `go test -race -count=20 ./conformance/scenario`: ok 23.25 s; the drain test alone 1.70 s.
- pr3a (archive taken about 00:19, after the head moved to e4809fac; the test files are the same either way): `go test -count=1` of the moved purge, partition, expect-mistake and docsync tests in ./internal/plan, ./internal/validate and ./internal/expr: exit 0.
- pr3b (archive taken about 00:19, around the push of 49f1d580; the test files are the same either way):
  - `go test -count=1 ./conformance ./tools/archcheck ./internal/event ./internal/parser`: exit 0.
  - `go test -race -count=20 ./conformance`: ok 10.19 s (pin 16.9 from CI; fine).
- The archive copies were deleted after the runs.
- Read only: everything else (diffs, maps, plant files, gate JSON, decisions.md 2026-12-04 to 2026-12-10). I did not run astequal, renamecheck, testlist, the plant runner or any proofs driver.
- Tools I did not use: the memory bank's search (not available in this session), and the GitNexus graph. The graph indexes the main checkout, not these branches, so I read the commits with git directly.
