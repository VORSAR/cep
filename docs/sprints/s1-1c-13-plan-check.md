# S1.1c-13 — plan check (v1, 2026-12-04; the tests' level, home and name; the reviews in §10; the owner's answers in §11)

*Step 0 of the sprint model ([§6](00-sprint-model.md#6-the-full-loop)). Drafted read-only against `main` @ 6072b817 (the sprint branch adds only its marker and a decisions record). Every code claim cites `file:line` on that commit; "inferred" marks a reading not proven by a run. Nothing here is an owner decision until the owner answers §11.*

*The scope is decided: [the names before the pattern engine](decisions.md#owner-decisions-2026-11-27--the-names-before-the-pattern-engine), decisions 1, 4, 5 and 7 — every test classified (unit, semantics, scenario), moved to its home and named for what it asserts: the survey's G3, the 30 renames S1.1c-7 carries, G4, and G8's findings in tests; end-to-end scenarios in a public-API-only test package, ADR-0001 amended; each package's coverage floor from its own unit tests; the naming check registered as a row, red first. Also forwarded here: G6-31's cross-package test move and the test names that carry old production names ([S1.1c-12's plan check](decisions.md#owner-decisions-2026-11-29--s11c-12s-plan-check), decision 4; [its card](s1-1c-12-plan-check.md#12-the-card)). The binding input: [the re-cut's §3](s1-1c-recut-plan-check.md#3-binding-input-to-s11c-11s-s11c-12s-and-s11c-13s-plan-checks) and [Appendix A of S1.1c-7's plan check](s1-1c-7-plan-check.md#appendix-a--binding-input-to-s11c-8s-plan-check-the-names-sprint). The owner allowed a split into smaller sprints if needed (2026-12-04); §1 and Q2 weigh it.*

```
Sprint S1.1c-13 — the tests' level, home and name · routine: full, no semantics panel (Q1) · SP ≈ 22 (inferred) · cap 2 weeks
Entry (G0)   ☐ card complete and approved ☐ S1.1c-12 merged (#66, #69, #73; close-out #74), main green (the owner reports main's CI)
             ☐ fits the cap, lanes ≤ 8 days ☐ test material exists, or making it is an item (the table and the tools are W0/W1 items)
             ☑ `gate/current-sprint` set to S1.1c-13 as the first commit (579511a3); the record opens in or after it
             ☐ reviewed by the architect (§10) ☐ reviewed by QA (§10) ☐ answered by the owner (§11)
```

## 0. What the code says that the plan does not (read first)

*Measured by six read-only `refactoring-specialist` agents against a GitNexus index of the sprint tree (one JSON line per test file or finding: M1 the root, runtime, playback, conformance and io Go tests; M2a the other internal Go tests; M2b the tools' Go tests and the proof fixtures; M3 the Python tests; M4 the survey re-check; M5 every reference outside the tests). The coordinator re-checked a sample of the strongest claims by hand (each marked ✓). The JSON lines become the classification table's first columns (§5 D1).*

1. **The sprint touches 531 test files and 4,803 tests, but most of them only by name.** Go: 317 files, 1,496 Test/Fuzz/Benchmark/Example functions (go/ast, `TestMain` excluded). Python: 214 modules, 3,307 tests (unittest's loader), 51 of them proof drivers. **434 files are already unit tests in their own package**; the work is 104 history-named files, 24 files in the wrong home, 19 files that mix levels, 94 Go test files that serve as helper libraries, 27 Python test modules that import another test module, and 51 groups of copied helpers. → §1, §12.
2. **There are almost no end-to-end scenarios to move.** One whole file is a scenario (`snapshot_test.go`, root) and parts of four mixed root files (`breakit_s3_3_1`, `expect_s3_3_2`, `fixround_s3_3_2`, `recording`). `internal/runtime`'s 47 files are all its own unit tests (none imports `cep` or `playback`); the other internal packages and the tools hold none. The scenario package is small. → §5 D6.
3. **Coverage holds without the scenarios, except in `io/inmemory`.** Measured with the pinned go1.27.4, `-cover`, no `-coverpkg` (the `unit` row's way, `gate/runner/rows/unit.py:23`): root 96.0 → 95.8; playback 96.7 → 96.7; **`io/inmemory` 97.1 → 88.2 ✓** when its five tests that drive a real `cep` app (`imApp`, `io/inmemory/inmemory_test.go:51-65`: `TestCloseThenStopDeliversEverything`, `TestEndBatchIsQueuedInOrder`, `TestSinkCollectsCopies`, `TestSourcePumpsUntilClosed`, `TestStopWithoutCloseCounts`) leave. The app is the harness for the source's and sink's own contract. → Q4.
4. **Two root tests cannot become public-only scenarios as written.** `TestRecordingReplaysToTheLiveOutputs` (`recording_test.go`) and `TestBreakitRecordingWithBatchesTablesAndASourceReplays` (`breakit_s3_3_1_test.go:388`) replay through `internal/playback` and `internal/event`; the public API has no replay. → Q5.
5. **Tests that check documents against each other have no level.** `internal/parser/errorcounts_test.go` imports only the standard library ✓ (SPEC Appendix C against `errors.md` and the invalid corpus); `keywords_test.go`'s Appendix B half and `validate/static_test.go`'s corpus and eval-program half call no package logic; `parser/corpus_test.go`'s `TestValidCorpus` and `validate`'s `TestCorpusClean` overlap `conformance/corpus_test.go`'s `TestCorpus`. The fragment tests (`parser/fragment_test.go`, 1,192 lines) need the parser. → Q3.
6. **Some tests sit in the package they do not test.** `internal/playback/breakit_s3_2b_1_race_test.go` calls only `internal/runtime`; two tests of `breakit_s3_2b_1_test.go` belong in runtime and `TestBreakitPartitionKeyNotDropped` in `internal/validate` (it calls only `validate.Check`); `s3_2b_2_errors_test.go` tests runtime's `SendPayload` errors (inferred). `parser/fragment_validator_test.go` asserts `validate.Check`'s codes but needs `parser.FragmentValidatorCases`, an exported helper inside a test file (`internal/parser/fragment_test.go:1057`). G6-31: `runtime.NewIngest` is still called only from other packages' tests ✓ (`internal/playback/ingest_test.go:85`, `:93`; `internal/runtime/coverage_test.go:36`). Python: `gate/term.py`, `wait.py`, `run.py` and `bootstrap.py` are tested from `gate/runner/tests` and `gate/toolchain/tests` (no `gate/tests/` exists); `gate/coverage/tests/test_world.py` and `test_proofs_row.py` test the proofs code; `gate/canary/tests/test_archive_pins.py` duplicates `gate/toolchain/tests/test_archive_pins.py`; `canary/tests/test_workflow.py` tests CI. A Python move changes the row that runs the module, since the rows choose by directory (`gate/registry.json:764`, `:799`, `:831`). → §5 D5, §4.
7. **27 Python test modules import another test module ✓** (39 import statements, by syntax tree; a plain grep finds 21). They borrow base `TestCase`s and worlds: `test_rows_py` (`Base`, `TESTS`, `GOOD`), `test_rows_go` (`RaceRow`), `test_rows_smells` (`World`), `test_parity` (`ParityTest`, `reasons_of`), `test_install` (`InstallTest`), the canary's `Summary`, `test_toolchain_lines` across packages, and the bench's rename helpers. Six `support.py` files already exist; `gate/runner/tests/support.py` is 431 lines. Some borrowers copy a base class method by method so its tests do not run twice (`test_breakit_s3_3_2.py:43`; `test_breakit_fifo.py:87` deletes the imported `TestCase`s); `test_vulns_row.py`'s `Exempt(Scan)` and `UnreadableCopyFile(Scan)` ✓ (`:122`, `:139`) inherit `Scan`'s two tests, which run three times. → §5 D8.
8. **Copied helpers:** Go 11 groups, among them `expectLine`, identical ✓ in `internal/parser/corpus_test.go:24` and `internal/validate/static_test.go:23`; `bkBS` (event, playback); `bkStr` (text, partition); one constant block (clock, partition); a string-`Value` builder retyped about 16 times. Python 29 groups (`commit` six times across the runner's tests; `stamp_time`, `kill_group`, `tool_bin`, `sha256` in two places each). → §5 D2, D8.
9. **The naming tool finds 427 history names in 106 files ✓** (Go 344, Python 83; `gate/runner/testnames.py`, report only, exit 0 by design: "S1.1c-13 registers the row and adds the failing exit", `:12-13`). It misses decision ids in test names (`TestRuleClock_D1_*`, `TestQuiet_D5_*`), review ids (`parser/vsc_known_issues_test.go`'s `TestVSCF1…`), lane ids (`canary/tests/test_f1_*.py`, `test_f1b_*.py`), break-it ids in comments of `archcheck`'s `TestFix*`, `toolchain/tests/test_fix_s11c4.py:55`'s `class Fix`, and subtest strings (it reads none). It flags sprint ids used as test data (`test_aging`, `test_parts`, `test_notbuilt`, `test_known_issues_pin`, `test_suppressions`; drivers `test_aging_planted`, `test_notbuilt_expired`). → §5 D7, Q7.
10. **The survey's lists still stand.** At 6602ee3 three sprints ago; now: G3 255 of 258 live (G3-61, -62 fixed elsewhere; G3-26 gone ✓); G4 233 of 234 live (G4-10 moved by the `test_mutate.py` split); G8 in tests 122 live (the ids are in M4's file); the 30 carried renames all live; S1.1c-12's 57 forwards 55 live. Five proposals no longer fit after S1.1c-12's renames (G4-180 `PlanDriver`, G4-233, G4-220, G4-147, carried G2-133). 169 of G7's 218 comment findings sit in test files, which S1.1c-12's card sent here ("G7: S1.1c-13 in tests") and this sprint's row does not list. → §5 D1, Q6.
11. **What a rename or move must carry, and what catches a miss.** Red at once: `gate/nets.json` (280 nets ✓: 151 name a Go test by `pkg` and `test`, 129 a Python id; the `nets-anchors` row, `gate/bench/nets.py:411-540`); the registry's `-run` names (`gate/runner/rows/gotest.py:25`, `:51`: `TestCorpus`, `TestBaseline`, `TestTripwire`, `TestDeterminismGolden`); the proofs rows' driver lists (the scopes check); `tools/allowlists/ruff.json` (the suppressions row). Red only when run: `gate/timing.json` (29 Go tests, 4 Python ids; the nightly `load` and `stress` rows), the proof drivers' constants (`test_tripwire_planted.py:16`, `test_determinism_macos_planted.py:15`: `internal/playback/s3_2b_2_corpus_test.go` and `determinismPlant`; `test_expect_planted.py:37-38`; `test_regen_baseline.py:30`, `:45`; `gate/baseline/regen.py:248`), at T4. Silent: 10,590 mentions in 201 documents (4 are links), `gate/canary/pin_tests.json`, `ruff.toml`, `gate/runner/rows/suppressions.py:43`, `tools/allowlists/fragments.json`. `gate/law.json` names 62 proof paths with case counts, 6 `go_test` instruments and 30 `_test.go` paths in `code` lists. S1.1c-12's proof scans every tracked file for an old name left behind ([decision 3](decisions.md#owner-decisions-2026-11-29--s11c-12s-plan-check)), which covers the silent kinds. The 447 references in the plant batches are history: the live set is `gate/nets.json` ([S1.1c-11's plan check](decisions.md#owner-decisions-2026-11-27--s11c-11s-plan-check), decision 2). → §5 D10, §8.
12. **The proof fixtures keep their names.** `gate/proofs/internal/{racy,leaky,control,below}` are planted by directory name (`gate/proofs/drivers/support.py:310`) and `racy`'s `TestCount` is named by seven drivers ✓ (`test_race_planted.py:17`, …). None carries a history name; the sprint leaves them as they are. No parity driver has a proof entry with a case count in `gate/law.json` ✓ (`test_parity_version.py` and `test_parity_path.py` appear only in scope lists, `:1341`, `:1360`; `test_parity_hash.py` and `test_parity_missing.py` not at all): an existing [backlog](../product/backlog.md) row, not this sprint's.
13. **The rename tools prove renames, not moves across packages.** `tools/astequal -renames` is type-resolved over every test variant; `gate/bench/renamecheck.py` follows Python module moves (`_module_moves`, `:206`, K4p). `gate/bench/testlist.py` compares the test ids of two revisions with no map (`:1-12`), so a renamed test reads as one removed and one added. A Go test moved to another package changes its package qualifiers, which no mode compares (inferred). → §5 D4, D5.
14. **Size.** ≈ 22 SP (inferred: W0 3; W1 4; W2 6; W3 6; the coordinator's checks 1; the reviews, the break-it and the fix round 2). S1.1c-12 sized 25 SP and closed in five days. → §1, Q2.

## 1. Routine, shape, waves

**The full loop, without the semantics panel** (Q1). Renaming and moving tests changes no detection, emission or ordering, so a panel has nothing to judge; the design step is the classification table, the test-naming section of the guide, the level rule in `testing.md` and the tools' design note, each reviewed blind. The break-it aims at the tools on PR 1, before any rename, and at the moves at step 7.

**One sprint, three pull requests** (Q2). The sprint fits the cap (§0 item 14), and every part of it must land before S4.1 ([re-cut decision 1](decisions.md#owner-decisions-2026-11-27--the-names-before-the-pattern-engine)), so a split into three sprints would add two plan checks and two close-outs without starting S4.1 sooner. If the owner prefers the split, the parts are the waves: ~~S1.1c-13~~ → S1.1c-16 (W0, W1), S1.1c-17 (W2), S1.1c-18 (W3), printed before S4.1.

**Waves** (up to six agents at once, [re-cut decision 8](decisions.md#owner-decisions-2026-11-27--the-names-before-the-pattern-engine); one owner per file per wave; one PR per wave of at most 100 commits; every hook-passed commit pushed, CI runs the tiers on each push):

| Wave | What | PR |
|---|---|---|
| **W0 — design (no code)** | The classification table (D1), the test-naming section and the level rule (D2, D3), the tools' design note (D4–D9), the ADR-0001 amendment text (D6). Blind architecture and QA reviews. **G1:** the owner approves the guide section, the level rule and the table's word index, in one sitting. | — (the documents land with PR 1, #82) |
| **W1 — the tools** | Lane **TG**: the Go move proof (D5) in `tools/astequal`. Lane **TP**: `testlist.py`'s ledger map (D4), the naming tool's failing exit and word list (D7), the Python cross-import check (D8). Lane **TS**: the scenario package's rules (D6). Each red first on §6. Then **the break-it of the tools** on the combined build. | PR 1 (#82) |
| **W2 — the Go tests** | Six lanes in parallel (§4), each renaming and moving inside its own packages; then **W2s**, one serial lane for the moves across packages (D5). | PR 2 |
| **W3 — the Python tests** | Five lanes in parallel (§4); then **W3s**, one serial lane for the moves across directories, the registry's scopes, and the last commits: the naming row and the cross-import check turned on, red first. | PR 3 |

## 2. Seams

**S1 — the classification table (coordinator → every lane).** `docs/sprints/s1-1c-13-tests.json` (the sidecar) and `s1-1c-13-tests.md` (its readable view). One row per test file; one row per test for every renamed, moved or split test and every subtest renamed. Columns: the finding ids (G3, G4, G8, carried, forward), the old path and name, the new path and name, the level, the proof kind (K3, K3s, K4, K4p, K5 — D5), the lane, the wave. Every later tool reads it: the ledger map (S2), the id check, the review.

**S2 — the ledger map (lane TP → TG, every rename lane).** Each rename commit adds a map file under `docs/sprints/s1-1c-13-renames/` in the form S1.1c-12's proofs already read (`gate/bench/rename_map.py`), extended with test ids: `go:<pkg>.<Test>` → `go:<pkg'>.<Test'>`, `py:<id>` → `py:<id'>`. `testlist.py --map <files>` treats a mapped pair as equal and still fails on any unmapped `-`/`+`.

**S3 — the scenario package (lane TS → lanes G1, W2s).** The directory and package name (D6), its import rule in `tools/importcheck/rules.json`, and how `coverage-inclusion` and `apidiff` treat a package with no statements and no exported API. *Stub:* TS's first commit lands the package's `doc.go` and the rule, so W2 lanes build against it.

## 3. Packages — where each new rule lives

| Rule | Where | Extends |
|---|---|---|
| A renamed test is the same test (ledger map) | `gate/bench/testlist.py` | its listing at both revisions (`:1-12`) |
| A Go test moved across packages changes only names and package qualifiers (K5) | `tools/astequal` (a mode beside `-renames`) | the type-resolved rename proof |
| No history name in a test file | `gate/runner/testnames.py` (failing exit) and `gate/testnames.json` (word list) | the report-only matcher |
| No Python test module imports another | a check in the `pytests` rows' scope test, or its own small row (D8) | `gate/runner/rows/scopes.py` |
| The scenario package imports only public packages | `tools/importcheck/rules.json` | the `conformance` entry (`:26`) |
| Every finding id has one disposition; the table and the maps agree | a ledger script on S1.1c-12's model | `gate/bench/renameledger.py` |

## 4. Ownership — one owner per file per wave

| Lane | Owns |
|---|---|
| **TG** (W1) | `tools/astequal/` (its new mode and its tests) |
| **TP** (W1) | `gate/bench/testlist.py`, `gate/bench/rename_map.py`, `gate/runner/testnames.py`, `gate/testnames.json`, the cross-import check and their tests |
| **TS** (W1) | the scenario package's `doc.go`, `tools/importcheck/rules.json`, `tools/archcheck/` if its lists need the package |
| **G1** (W2) | the test files of `.`, `io/`, `io/inmemory/` |
| **G2** (W2) | the test files of `internal/runtime/` |
| **G3** (W2) | the test files of `internal/playback/` |
| **G4** (W2) | the test files of `internal/parser/`, `internal/event/`, `conformance/` |
| **G5** (W2) | the test files of `internal/validate/`, `plan/`, `partition/`, `clock/`, `expr/`, `table/`, `text/`, `model/`, `metrics/` |
| **G6** (W2) | the test files of `tools/astequal/`, `apipartition/`, `archcheck/`, `shape/` |
| **W2s** (serial) | every move across packages (§0 item 6, the scenario moves, the docs checks per Q3, G6-31) |
| **P1** (W3) | `gate/runner/tests/test_rows_*.py` and the support modules they need |
| **P2** (W3) | the other modules of `gate/runner/tests/` |
| **P3** (W3) | `gate/bench/tests/`, `gate/baseline/tests/`, `gate/differential/tests/` |
| **P4** (W3) | `gate/toolchain/tests/`, `gate/canary/tests/`, `gate/ci/tests/`, `gate/hooks/tests/`, `gate/coverage/tests/` |
| **P5** (W3) | `gate/proofs/drivers/` (copied helpers into its `support.py`; no driver is renamed) |
| **W3s** (serial) | moves across directories (`gate/tests/`, `gate/proofs/tests/`, canary → ci and → toolchain), `gate/registry.json` scopes, the naming row and the cross-import check turned on |
| **Coordinator** | `gate/registry.json` and `gate/law.json` outside W3s, the table, the docs; in W2 and W3 each lane edits only the `gate/nets.json` entries whose every path lies in its packages (Q8); an entry spanning two lanes, and every `gate/law.json`, `gate/timing.json` or driver-constant edit, goes to the serial lane |

## 5. Design notes (before code; no panel)

The coordinator writes the table (D1) from the six measurements, refined per test with GitNexus by up to four read-only agents; one design note holds D2–D10. Both are reviewed blind by the architect and QA before G1.

- **D1 — the table.** Every row of §0's measurements, each mixed file split per test, each finding id given one disposition (fixed by a named row, forwarded with a reason, or rejected with a reason); the five stale proposals of §0 item 10 re-proposed under the current production names.
- **D2 — test names (a section of `docs/development/naming.md`).** A test's name states the behaviour it asserts, read in its file: Go `Test<Subject><Behaviour>`, Python `test_<behaviour>` in a class named for the subject. A file is named for the production file or topic it tests (`<file>_test.go`, `test_<module>.py`); shared Go helpers live in `helpers_test.go` or `<topic>_helpers_test.go`, Python's in `support.py` or `support_<topic>.py`. Ids used as test data stay in the bodies, never in names (rule 6).
- **D3 — the level rule (`docs/development/testing.md`'s layers table).** Unit, semantics and scenario as [the re-cut's §3](s1-1c-recut-plan-check.md#3-binding-input-to-s11c-11s-s11c-12s-and-s11c-13s-plan-checks) item 5 states them, with the line M1 drew: a test of one facade call's contract is a unit test; a recording round trip, two apps or a multi-rule concurrency story is a scenario. Plus the answer to Q3.
- **D4 — the ledger map** (S2): the map's form, refusals (a pair mapped twice, a target already listed, a mapped id absent at the before side), and the K3s literal map scoped to one key with subtest lists from `go test -json` (Appendix A item 3).
- **D5 — moves across packages (K5).** Go: the moved declarations equal under the rename map plus a package-qualifier map (`cep.X` ↔ `X`), refusing any other change; the moved test listed at its new id by `testlist.py`. A move that changes more (the two replay tests if Q5 is answered (b), a helper rewritten to the public API) gets the plant proof of [2026-11-20, decision 4](decisions.md#owner-decisions-2026-11-20--s11c-7s-plan-check). Python: `renamecheck.py`'s K4p across directories, and the registry row that runs the module checked by the scopes check.
- **D6 — the scenario package.** Home `conformance/scenario` (the `conformance` import rule is already public-only, `tools/importcheck/rules.json:26`); its package name; its own copy of the root `fc*` helpers it needs; `coverage-inclusion` and `apidiff` with a test-only package; the ADR-0001 amendment and ARCHITECTURE §3. Its name is not `e2e`, which `docs/development/qa-strategy.md:27` reserves for the packaged binary.
- **D7 — the naming row.** `testnames.py`'s failing exit; the word list extended for §0 item 9's misses (decision and review ids in names, lane ids `f1`/`f1b`, `Fix` as a class name), each red first; subtest strings in scope. Registered at W3's end (Q9), with one plant per language and per kind (file, function, method, class, module, subtest), its `gate/law.json` counts and `min_wants` (Appendix A item 5).
- **D8 — the cross-import check** and the support modules: one `support_<topic>.py` per borrowed world (the row worlds, the vulns and deps fixtures, apidiff, the canary's `Summary`), base `TestCase`s with no tests of their own, so nothing is copied method by method and nothing runs twice.
- **D9 — the nets.** Each rename or move commit re-anchors its own nets, the proof holding each re-anchor to the substitution (as [S1.1c-12, decision 5](decisions.md#owner-decisions-2026-11-29--s11c-12s-plan-check)); the nightly nets job runs in CI on each PR's branch before merge.
- **D10 — references outside the code.** Live documents (`docs/development/`, `docs/architecture/` with the ADRs, `docs/product/`) move with each rename; history (sprint records, reviews, plant batches, ledgers, `docs/sprints/history.md`) stays as written at its commit, listed once as the leftover scan's excluded paths. The six dead references in live documents today (`ADR-0005:27`, `ADR-0015:140`, `:158`, `docs/architecture/review/gate-redteam.md:69`, `:81`, `ARCHITECTURE.md:135` already annotated) are fixed in W0's documents.

## 6. Counter-examples (listed before coding; each becomes a test, red first)

**The ledger map (D4).** (1) A test renamed with its pair mapped → equal. (2) The same with the pair unmapped → exit 1 naming both ids. (3) A mapped test whose body also changed → the rename proof exits 1 (testlist alone would pass). (4) Two old ids mapped to one new id → exit 2. (5) A mapped old id that does not exist before → exit 2. (6) A test added in a rename commit → exit 1. (7) A subtest renamed by a K3s literal map → equal; the same literal changed in a second key → exit 1. (8) A Python test moved to another class with a different `setUp` → exit 1 (K4p).

**Moves across packages (D5).** (1) A root test moved to the scenario package with only `cep.` qualifiers added → equal. (2) The same with one statement changed → exit 1. (3) A moved test that now calls an unexported name through a new helper → exit 1. (4) A moved test left behind as a copy → testlist exit 1 (a duplicate at the old id). (5) A Python module moved to a directory no `pytests` row scopes → the scopes check red.

**The naming row (D7).** One red plant per language and kind: a file `breakit_s9_test.go`; a function `TestW2LaneX`; a method `test_pr3_case`; a class `Fix`; a module `test_f1_feed.py`; a subtest `"R2 …"`. One green twin each: a sprint id as data inside a body.

**The cross-import check (D8).** (1) `from gate.runner.tests.test_x import Y` → red. (2) `from gate.runner.tests import test_x` → red. (3) A relative `from .test_x import Y` → red. (4) An import from `support_x` → green.

**The scenario rule (D6).** A scenario test importing `internal/runtime` → `importcheck` red; importing `cep` and `io/inmemory` → green.

## 7. Test plan per lane (the rig proves the line)

| Lane | Acceptance → rig |
|---|---|
| TG, TP, TS | each of §6's cases → its unit test, red first; the break-it of the combined tools on PR 1 |
| G1–G6, W2s | each commit: the rename proof and `testlist.py --map` exit 0 against its parent; `nets-anchors` green; the package's own tests locally; T4 in CI on each push |
| P1–P5, W3s | the same, with `renamecheck.py`; the scopes check after every move |
| Each PR | the nightly on the branch (`gh workflow run nightly.yml --ref <branch>`) before merge: the nets, `load` and `stress` rows read `gate/timing.json`'s test names |

*Verifiers at "done":* a lane's own package tests and the proofs on its commits; T2, T3 and T4 run in CI on the PR, not locally.

## 8. Risks and order

1. **References that go stale only when run** (`gate/timing.json`, the driver constants, §0 item 11). *Mitigation:* T4 in CI on every push; the nightly on the branch before each merge; the leftover scan over every tracked file.
2. **`gate/nets.json` edited by six lanes.** *Mitigation:* D9 and Q8's rule; an entry spanning lanes goes to the serial lane.
3. **Borderline levels** (the facade's lifecycle and deploy tests, the five `imApp` tests). *Mitigation:* D3's line, the table reviewed blind, Q4.
4. **A moved test that changes more than names passes as a move.** *Mitigation:* K5 refuses any other change (§6 D5 cases 2–3); the plant proof for the rest.
5. **Coverage backfill mixed into a rename commit** ([the re-cut's R8](s1-1c-recut-plan-check.md#4-risks)). *Mitigation:* a backfill test lands in its own commit with its plant; only `io/inmemory` needs one, and only if Q4 is answered (b).
6. **The 2027-02-11 expiry of the 13 size exclusions** moves closer with each sprint before S1.1c-14 ([the re-cut's R1](s1-1c-recut-plan-check.md#4-risks)). *Mitigation:* the tripwire at S4.2's G0, unchanged.
7. **Outside the sprint: the 15 `golangci-lint` entries of `tools/allowlists/vulns.json` expire on 2026-12-14** (`:11` to `:123`; known issue S1.1c-5-4, "renewed only by an owner decision"), during this sprint; the `vulns` row turns red then. *Mitigation:* Q10, before the date.

**Order:** W0 → G1 → W1 (TG, TP, TS in parallel) → its break-it → PR 1 → W2 (six lanes) → W2s → PR 2 → W3 (five lanes) → W3s → PR 3 → step 7's review and break-it → the fix round → G4.

## 9. Lane briefs (skeletons; the coordinator adds paths, worktree and the report file)

**Common to all:** your own worktree and branch; the pinned toolchain; write only your owned files (§4); commit early; never push or merge; tests on the real code; no AI attribution; never call anything an owner decision unless the owner made it; comments say what the code does and why, with no dates or sprint, review or decision ids; "done" = your package's own tests and the proofs exit 0 on every commit (read the exit codes yourself); report in your final message; a hard time box of about 30 minutes per job; no open-ended shells.

**TG — the move proof.** *Read:* D5, `tools/astequal`'s `-renames` mode. *Accept:* §6 D5's cases, red first. **TP — the ledger map, the naming exit, the cross-import check.** *Read:* D4, D7, D8. *Accept:* §6's cases for each. **TS — the scenario package's rules.** *Read:* D6. *Accept:* §6's scenario case. **G1–G6, P1–P5 — the renames and moves of one lane.** *Read:* the table's rows for your lane, D2, D9. *Accept:* every row of your lane done or reported; each commit proven. **W2s, W3s — the serial moves.** *Read:* the table's cross-lane rows, D5, D10. *Accept:* the same, plus the scopes check and, for W3s, the two checks turned on red first.

## 10. Reviews of this plan check

*The architect reviewer and the QA agent each read this draft blind (not each other's findings) before it goes to the owner ([§8](00-sprint-model.md#8-reviews-architecture-and-qa-at-every-stage)). Ranked on the [ground rules' scale](../ground-rules.md); each finding gets a disposition here.*

| # | Reviewer | Severity | Finding | Disposition |
|---|---|---|---|---|
| | | | *(after the reviews)* | |

## 11. Questions for the owner (G0)

- **Q1 — The routine.** **(a, recommended) The full loop without the semantics panel,** as S1.1c-12: the design is the table, the guide's test section, the level rule and the tools' note, each reviewed blind; the break-it aims at the tools before any rename. (b) With the panel: nothing semantic to judge. (c) The lighter routine: the sprint moves the public-API tests and the gate's own law files.
- **Q2 — The split.** **(a, recommended) One sprint, three pull requests:** it fits the cap, and every part must land before S4.1 anyway. (b) Three sprints, S1.1c-16 (the tools), -17 (the Go tests), -18 (the Python tests): two more plan checks and close-outs, S4.1 no sooner.
- **Q3 — Where tests that check documents against each other live** (SPEC against `errors.md` or the grammar, §0 item 5). **(a, recommended) In `conformance/`, in files named for the document they check,** when they need no internal package; the fragment tests that need the parser stay in `internal/parser`, named for the documents they read. (b) All in the package whose words they check. (c) A fourth level and package of their own.
- **Q4 — `io/inmemory`'s five tests that drive a real app.** **(a, recommended) They stay as `inmemory`'s own unit tests:** the app is the harness for the source's and sink's contract, and the package keeps 97.1 %. (b) They move to the scenario package, and `inmemory` first gets unit tests that bring it back over 90 % (88.2 % without them).
- **Q5 — The two root tests that replay a recording** (§0 item 4). **(a, recommended) They stay in the root package as unit tests of the recording facade,** renamed for it: the replay checks what the facade wrote. (b) Rewritten as scenarios once a public replay exists (none is planned before S12).
- **Q6 — The 169 comment findings in tests (G7).** **(a, recommended) Fixed in the files this sprint renames or moves;** the rest stay with S1.1c-15. (b) All 169 here. (c) None here.
- **Q7 — Test names that use a sprint id as data** (`test_aging`, `test_parts`, `test_notbuilt` and two drivers, §0 item 9). **(a, recommended) Renamed:** the name says the behaviour ("a forward past the last part is red"), the id stays in the body; the naming rule has no data exception. (b) Kept, with a list of allowed names beside the naming row.
- **Q8 — `gate/nets.json` edited by several lanes in one wave.** **(a, recommended) The same narrow exception as S1.1c-12** ([decision 5](decisions.md#owner-decisions-2026-11-29--s11c-12s-plan-check)): each lane edits only entries whose every path lies in its packages, so every commit is green. (b) The coordinator re-anchors after each lane: red commits in between.
- **Q9 — When the naming row and the cross-import check turn on.** **(a, recommended) At W3's end, each red first,** once every hit is gone; until then each wave reports the hits left. (b) At W1, with a list of paths not yet cleaned that shrinks to empty by G5.
- **Q10 (outside the sprint) — the 15 `golangci-lint` vulnerability entries that expire on 2026-12-14.** **(a, recommended) Check upstream first:** if a `golangci-lint` release built with go1.27.2 or later exists, bump to it in a small PR (a pinned tool's version, rule 3); if none exists, renew the entries for 30 days by decision. (b) Renew now without checking.

## 12. The card

| | |
|---|---|
| **Goal** | Every test is at the level and in the home the level rule names, and its file and name say what it asserts, with no history name; every rename and move is proven to change no test. |
| **Routine · size** | Full, no semantics panel (Q1) · ≈ 22 SP (inferred, §0 item 14) |
| **Depends on** | S1.1c-12 (merged: #66, #69, #73; close-out #74) |
| **In scope** | 1. The classification table (D1). · 2. The test-naming section and the level rule (D2, D3). · 3. The tools: the ledger map, K5, the naming row, the cross-import check, the scenario package's rules (W1). · 4. The Go tests: renamed, moved, helpers in helper files, copies merged (W2, W2s). · 5. The Python tests: renamed, moved, support modules, copies merged (W3, W3s). · 6. ADR-0001 amended; `testing.md`, `naming.md` and the live documents current. |
| **Not in scope** | Production names (S1.1c-12, closed); the proof fixtures' names (§0 item 12); the parity drivers' law entries (backlog); G7 in tests beyond Q6's answer; the survey's other groups (S1.1c-14, S1.1c-15); a public replay API. |
| **Entry criteria** | The standard ones; the owner's answers to §11. |
| **Exit criteria** | The done-done block, plus: 1. Every test file has one row in the table and lives where it says — **proof:** the ledger's table-against-tree check, red first. 2. No history name in a test file — **proof:** the naming row at T2, red first through its plants. 3. No Python test module imports another — **proof:** the cross-import check, red first. 4. Every rename or move commit changes no test — **proof:** the rename proof, K5 and `testlist.py --map` exit 0 over every commit of each PR, listed in the record; the plant proof for each move that changes more. 5. The scenario package imports only public packages — **proof:** `importcheck`, red first. 6. Each package keeps its floor from its own unit tests — **proof:** `coverage-inclusion` at T4 on each PR's head. 7. Every finding id has one disposition — **proof:** the ledger's id check, red first. 8. No net escapes — **proof:** the nightly nets job green in CI on each PR's branch before merge. 9. No old name left in a tracked file outside history — **proof:** the leftover scan exit 0. |
| **Owner's check** | *By reading:* the guide's test section, the level rule, the table's word index, each PR's LAW Δ block, the break-it report. *By running:* the proof on one move commit and on one planted change. |
| **Split line** | PR 1 (W0's documents, W1's tools and their break-it), PR 2 (W2), PR 3 (W3); each ≤ 100 commits, each with a blind architecture and QA review of its combined build. |
