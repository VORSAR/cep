# S1.1c-13 plan check — QA review

*The blind QA review of [the plan check](../sprints/s1-1c-13-plan-check.md) v1 (ed7057b4), by a fresh `qa-expert` agent, blind to the architecture review. Each finding's disposition goes in the plan check's §10.*

**Verdict: 1 blocker, 13 should-fix, 3 later.** The measurements mostly hold. Four of §0's claims do not, and the plan has four kinds of gap. First, the proofs say "equal" while a gate check loses coverage: a Python stress id that names a whole module or class, the nightly race stress, and subtests. Second, some moves cannot be written as stated: semantics tests that need internal packages cannot go to the public-only `conformance/`, and Go helpers copied across packages cannot be merged inside `_test.go` files. Third, removals have no proof, although decision 4 of 2026-11-20 requires one. Fourth, two binding items are missing (the fuzz seed check, and the comparison of (test, subtest) pairs). The plan also departs from two recorded decisions about the naming row without asking the owner.

**What I re-derived from the JSONL and the code at ed7057b4** (the GitNexus index of this path is 1 commit behind HEAD, and that commit is the plan-check document only):
- **These hold:** 531 files (Go 317, Python 214); 1,496 Go and 3,307 Python tests; levels 434 unit, 51 proof-driver, 19 mixed, 17 support, 5 semantics, 4 fixture, 1 scenario; 24 files not in their home; 104 history-named files and 427 hits; 94 Go files with shared helpers; 27 Python importers (38 statements by my syntax-tree count, against 39 in the plan); G3 255, G4 233, G8 122, 30 carried, 55 forwards live (M4); 280 nets (151 Go, 129 Python); `-run` names at `gotest.py:25`/`:51`; the naming tool's docstring (`testnames.py:11-13`); `expectLine` copied; `test_vulns_row.py:122`/`:139`.
- **The coverage method holds** (M1-coverage.txt). It uses `-cover` with no `-coverpkg`, which is the `unit` row's way (`unit.py:23`), and disabling a test by renaming it is sound. It leaves out parser and validate, so I measured both: validate 98.9 → 98.8 and parser 93.8 → 93.8 with every semantics-half test disabled (exit 0, pinned go1.27.4).
- **A loader walk of all 3,307 Python ids:** no id is listed twice. 4 runs are inherited, all in `test_vulns_row.py`.
- **These do not hold:** the four claims in RQ-2 and RQ-13.

## Findings

**RQ-1 — blocker (§0 item 11, §12 exits 4 and 8). A split or move takes tests out of a Python stress id that names a whole module or class, and every proof stays green.**
- **The coarse ids.** `gate/timing.json`'s `py` list names a whole module, `gate.runner.tests.test_stop_children`, and two classes, `test_clock.RealTimers` and `gate.hooks.tests.test_gitnexus_reindex.Overlap`. Each runs 20 times nightly.
- **The stress harness's rule.** `gate/runner/stress.py:11-13` is red per id only "when the id selects no test", or when a test passed fewer times than its runs.
- **The split.** `test_stop_children.py` is one of the 19 mixed files (M3: level `mixed`), with four subject classes: `Child` :95, `DriverRunProcess` :129, `RowModules` :209 and `StressHarness` :251. Split per D1 into the modules of those subjects, the moved tests leave the module id. The id still selects the tests that remain, so `stress` stays green. `testlist.py --map` reads the moved ids as mapped, so it reads equal. Half the module stops being stressed, and no check notices.
- **§0 item 11 is wrong here.** It classes `timing.json` as "red only when run", which is false for coarse ids. The same holds for any coarse Python id in another list.
- **Fix.**
  1. The ledger, or a T2 test, expands every coarse Python id in `gate/timing.json` (and in `gate/nets.json`) to its set of test ids at both revisions. Through the map, the set after must equal the set before.
  2. Alternatively, the timing entries are re-cut to single tests in their own commit before any split.
  3. Add a §6 case: `StressHarness` moved to another module while `timing.json` keeps the module id → exit 1.

**RQ-2 — should-fix (§0 items 2 and 5, Q3, D1, D6). Most of the semantics moves into `conformance/` cannot be written as stated.**
- **The rule.** `conformance` is public-only: `tools/importcheck/rules.json` has `"conformance": ["", "rule", "io", "io/*"]`. `archcheck` checks the imports of `_test.go` files too (`tools/archcheck/main.go:439-441`, `:473-490`).
- **The rows that feed the table propose `conformance` for files that import internal packages:**
  - `internal/playback/baseline_test.go` imports model, parser, plan, playback and validate. Its `TestBaseline` is pinned by `regen.py:248` and by the `baseline` and `determinism` rows.
  - `TestDeterminismGolden` (`s3_2b_2_corpus_test.go`) imports event, plan, playback and runtime.
  - `internal/parser/corpus_test.go` imports model and parser.
  - `validate/static_test.go`'s corpus half.
  - `keywords_test.go`'s Appendix B half.
- **§0 item 5's "call no package logic" is contradicted twice:**
  - `TestCorpusClean`, `TestGeneratedEvalFindings` and `TestRev5EvalProgramsCheckClean` call `findings` (`static_test.go:35-50`), which runs `parser.Parse` and the package's own `Check` (`:45`).
  - `TestSpecAppendixBListsEveryReservedWord` compares SPEC with `keywordList` (`keywords_test.go:150`). That is the parser's unexported production variable (`internal/parser/keywords.go:10`), so the test cannot leave `package parser` without a rewrite.
- **Only one file qualifies.** `errorcounts_test.go` is the only stdlib-only one, so Q3(a)'s "when they need no internal package" holds for it alone.
- **Fix.**
  1. Correct §0 item 5.
  2. Widen Q3 to cover semantics tests that need internal packages. Option (a): they stay in the wiring package, in files named for the document or clause. Option (b): `conformance` gets `test_imports`, which is a law change and weakens D6's premise.
  3. Add a §6 case: a test moved to `conformance` that imports `internal/playback` → `archcheck` red.
  4. Run the moves through the 2026-12-03 rule (see RQ-12).

**RQ-3 — should-fix (§12 exit 4, D4, D5; binding: re-cut §3 item 9). The comparer cannot see subtests, and K5/K4p read a move that breaks relative paths as "equal".**
- **No subtests.** `testlist.py` lists top-level ids only: `go test -list '.*' ./...` (`:5-7`, `:112`) and `TestCase.id()`. Item 9 requires "the same multiset of (test, subtest) before and after through the ledger" for every move. D4 gives subtest lists only to K3s keys.
- **Go paths.** K5 accepts "only names and package qualifiers", but a move to another directory depth changes what a relative path literal reads:
  - Today the literal `"../../docs/language"` appears in `validate/static_test.go:20`, `parser/corpus_test.go:17`, `baseline_test.go:33-35` and `keywords_test.go:42`/`:140`.
  - From `conformance/` (depth 1) it points outside the repository.
  - Validate's `glob` returns zero files without failing (`static_test.go:102-113`). Today's callers count their files, so they would fail. A moved test that loops over such a glob with no count passes with zero subtests (inferred; I found no such test among the planned movers).
- **Python paths.** `test_run_guard.py:17`, `canary/tests/test_workflow.py:12` and `test_commands.py:19` compute `REPO` with four `dirname()` calls. Moved to `gate/tests/` (depth 2), `REPO` becomes the repository's parent. K4p compares module text and says equal.
- **The bind.** If the literal is fixed, K5/K4p refuse the move and each one costs a plant proof.
- **Fix.**
  1. K5 and K4p rebase relative path literals and `__file__` chains by the move's depth difference and show the rebased form. Otherwise they refuse (exit 2) any moved declaration that holds one.
  2. `testlist --map` compares the `go test -json` (test, subtest) multiset for every moved or split test.
  3. Add §6 cases: `TestCorpusClean` moved to `conformance` with `languageDocs` unchanged → exit 1; `test_run_guard.py` moved to `gate/tests/` with `REPO` unchanged → exit 1; a moved table test that runs one subtest fewer → exit 1.

**RQ-4 — should-fix (§12 exit 4, D4, D8, scope item 4/5). Merges, de-duplications and dropped overlaps have no proof, and the ledger's own refusals reject them.**
- **What the plan removes:**
  - D8's "nothing runs twice" removes 4 ids. `Exempt(Scan)` and `UnreadableCopyFile(Scan)` each inherit `Scan`'s two tests (`test_vulns_row.py:94`, `:101`) and override no `setUp`. My loader walk found these 4 inherited runs and no others.
  - `canary/tests/test_archive_pins.py` (3 tests) merges into toolchain's file of the same name.
  - §0 item 5 calls `TestValidCorpus` and `TestCorpusClean` overlaps of `TestCorpus`.
  - "Copies merged" applies to the 40–51 helper groups.
- **Why the proof rejects them.** Each removal is a `testlist: -` with nothing to map it to. D4 refuses two old ids onto one (exit 2) and an unmapped `-` (exit 1).
- **What binds here.** Decision 4 of 2026-11-20 still applies, per its own annotation: a deleted test needs "one plant per assertion … or an unchanged covered-statement set". Exit 4 covers only "rename or move" commits.
- **Fix.**
  1. Add a ledger entry kind `removed: <id>`, carrying its decision-4 proof (the plants, or the covered-statement set before and after).
  2. Name it in exit 4.
  3. Add §6 cases: an id removed with its proof → 0; without one → 1; a helper merged whose two copies differ → refused.

**RQ-5 — should-fix (scope item 4, D2, D6, §0 item 8). Most Go copied helpers cross packages, and `_test.go` code cannot be shared across packages.**
- **Which groups.** 9 of M2a/M2b's 12 Go entries span packages: clock/partition constants; `bkBS` in event and playback; `expectLine` in parser and validate; `bkStr` in partition and text; `str`/`pqStr`/`rtStr`/`xpStr` across partition, text, plan, runtime and playback. Only `pnKey`/`str` (partition) and archcheck's `wantFindingAll` share a package.
- **Why they cannot merge as planned.** The plan itself notes that test-file identifiers cannot be imported (§0 item 6, `FragmentValidatorCases`). D2's `helpers_test.go` is per package. Merging across packages needs a new non-test package. That means a `rules.json` entry and ARCHITECTURE §3, both law changes, and the package enters `coverage-inclusion`'s `./internal/...` scope with a 90 % floor from its own tests.
- **D6 adds copies.** The scenario package gets "its own copy of the root `fc*` helpers". No proof kind says how a copied helper is shown equal to its source.
- **Fix.**
  1. Ask the owner: one name per helper with per-package copies kept, or a shared test-support package (a law change).
  2. D5 proves a copied helper by K5 against its source declaration.
  3. Add a §6 case: a copy that differs in one statement → exit 1.

**RQ-6 — should-fix (§12 exit 2, D7, Q9). The naming row covers less than exit 2 claims, and D7 departs from two recorded decisions without asking the owner.**
- (a) **Support modules are outside its scope.** With no paths, `testnames.py` reads tracked `*_test.go` and `test_*.py` only (`:11`, `:135-139`). D8 moves the borrowed worlds into `support_<topic>.py`, so a history-named class moved there escapes the row (six `support.py` exist today). When I passed two support files as paths, it read them (140 names).
- (b) **Subtest strings.** Decision 5 of 2026-11-20 says "File-topic prefixes (…) and subtest strings stay manual". D7 puts subtest strings in the row's scope, and §6 plants `"R2 …"`, with no question in §11 (ground rule 4). Exit 2 also offers no proof for the parts that stay manual.
- (c) **The tier.** Decision 6 of 2026-11-20 registers the row "from T0, red first". Exit 2 says "at T2". The 2026-11-15 rule (a new row meets its real tool at every tier, the T0 hook included, before G1) has no step for the extended word list.
- (d) **The word list.** Nothing pins `gate/testnames.json` to decision 5's tokens (sprint ids, review steps, lane and wave words, review ids with a digit, and `bk`, `qa`, `qb`, `pq`, `pa`, `cv`, `cvi`, `cn`, `q2`, `pb`). A list that drops one passes every plant (the 2026-11-14 rule: a committed data file is loaded by a test).
- **Fix.**
  1. The row's scope includes every `support*.py` and `gate/proofs/drivers/support.py`, with a plant in a support module.
  2. A question to the owner (Q11): subtest strings automatic or manual. If manual, exit 2 names the manual proof: a listing of every subtest literal in the table.
  3. Register the row from T0 as decided, or ask the owner.
  4. Run the extended list on the real tree at T0 before G1.
  5. Add a T2 test that loads `gate/testnames.json` and asserts every token of decision 5, red when one is removed.

**RQ-7 — should-fix (§6 cross-import cases, §12 exit 3). The cross-import check's cases miss the forms already in the tree and the one D8 makes easy.**
- **A plain import.** `test_breakit_s3_3_2.py` imports `test_regen` as a module alias (M3: "module as tr"). §6 (2) covers `from pkg import test_x` but not `import gate.x.tests.test_y as tr`.
- **Laundering.** No case covers a support module that imports a test module, which D8's moves make easy. No support module does so today (my syntax-tree count: 0).
- **Dynamic imports.** No case covers `importlib.import_module("…test_x")`.
- **Scope.** Re-cut item 5 says `gate/**/tests/test_*.py`. The proof drivers (`gate/proofs/drivers/test_*.py`) and `docs/language/checks/test_semantics.py` are neither in nor out.
- **Fix.** Add each as a case with its outcome: plain import → red; support module importing a test module → red; dynamic import of a `test_*` name → red, or refused (exit 2). State the scope as the set of files.

**RQ-8 — should-fix (§12 exit 5, §4 lane TS). The lane that writes the scenario package's import rule can widen it, and exit 5 stays green.**
- **The gap.** TS owns `tools/importcheck/rules.json`. An entry `"conformance/scenario": [..., "internal/playback"]`, or a `test_imports` entry for it, passes `importcheck`. A rule this loose is the easy answer for Q5(b)'s replay tests. The red-first case proves the tool, not the committed entry.
- **Fix.** A T2 test loads the committed `rules.json`. It requires the scenario package's imports to be a subset of `{"", "rule", "io", "io/*"}`, with no `test_imports` and nothing in `test_external` but goleak. It goes red on a planted extra import.

**RQ-9 — should-fix (§0 item 11, S3, §4). A new package must join the race row, and moved concurrency tests silently lose the nightly 20-run race stress.**
- **The T4 red.** `gate/runner/rows/race.py:47-50` (`UNRACED`) requires every package of the tree in exactly one race row's command and `expected_scope`, and in its `law.json` instrument. TS's `doc.go` stub (S3) therefore turns `race` red at T4 on PR 1. §4 gives no W1 lane `gate/registry.json` or `gate/law.json`, and §0 item 11 does not list the race rows.
- **The silent loss.** The `--repeat` rows are outside that check (`plain_rows`, "without --repeat"), and they name packages: `race-stress-root` (`.`, ×20), `race-stress-inmemory`, `race-stress-playback` (×20, 55 m), `race-stress` (runtime, 25 m default). Some moved tests run once at T4 instead of 20 times nightly, and nothing reports it:
  - `TestBreakitAddWhileAnotherAppDrains` (`breakit_s3_3_1_test.go:671`), a two-app story bound for the scenario package;
  - the 11 expect-block tests bound for `conformance`.
- **Changed walls.** Playback's tests that move to runtime join a stress row with another timeout.
- **Fix.**
  1. §0 item 11 lists the race rows.
  2. The coordinator adds the scenario package to the race row in TS's stub commit.
  3. The table records, for each moved Go test, its race and stress rows before and after.
  4. A move that loses a stress row is a question for the owner (a stress row for the scenario package, or the test stays).

**RQ-10 — should-fix (binding: re-cut §3 item 4). The fuzz seed corpus check is missing.**
- **The binding item.** Item 4 requires "a check, red first, that every `testdata/fuzz/<Name>` directory names an existing `Fuzz<Name>` in its package". No such check exists. `gofuzz.py:39` only locates the directory for crashers, and §3–§12 do not mention it.
- **What a rename breaks.** `internal/event/testdata/fuzz/FuzzDecode/3de82d51f677fb17` is the only tracked seed (M5 `fuzz-corpus`). Rename or move `FuzzDecode` and `go test` stops reading that seed. The `unit` row stays green, and the `fuzz-decoder` row's scope names the file, not the target (`registry.json:1470`).
- **Fix.** An item for lane TP, red first: a seed directory with no matching `Fuzz` function in its package → red; one that matches → green.

**RQ-11 — should-fix (§12 exit 1, D2, D3; binding: re-cut §3 item 10). Exit 1 checks the tree against the table, never the table against the rule, so a careless table passes.**
- **No check of the rule.** Re-cut item 10 says every root test file is "a unit test of a facade file". D2 says a file is named for the production file or topic it tests. Neither has a check that can fail; only the blind review stands behind them. S1.1c-12's QA RQ-8 found the same gap for its names.
- **No check of test names.** §3 lists "the table and the maps agree", but no exit line names that check for test names (exit 1 checks files, exit 7 finding ids).
- **The file set is undefined.** It is 317 Go files measured against 318 tracked. `tools/apipartition/testdata/fixture/fixture_test.go` is in no M file.
- **Fix.**
  1. A T2 check: every `X_test.go` has an `X.go` in its directory, or its topic is in the table's word index (approved at G1). Every `test_X.py` names a module of the package it tests, or a listed topic. It goes red on a planted `breakit_test.go`.
  2. Exit 1 adds: every test id at the head equals the table's new id.
  3. Exit 1 states its file set (testdata in or out).

**RQ-12 — should-fix (§8 order, §7; the 2026-12-03 rule "a refactoring wave plans only the rows its proof can prove").**
- **The gap.** The tools land in W1, and W2/W3 start straight after PR 1. No step dry-runs K5, `testlist --map` and `renamecheck` over every planned W2/W3 row, so a row they refuse is forwarded at the plan, not mid-wave.
- **Rows that may be refused today:** RQ-2's semantics moves, RQ-3's path literals, RQ-4's removals, RQ-5's merges, and the `imApp` tests.
- **Fix.** Add a step between PR 1 and W2 (and before W3): the dry run over the whole table. Refused rows are dispositioned before the wave, and the run is recorded.

**RQ-13 — should-fix (§0 items 1, 6, 11). Claims the measurements or the code contradict.** (The `434` count alone would be a later.)
1. **"434 files are already unit tests in their own package".** 434 counts every `unit` row. 13 of them are not in their home (`home_ok: false`), so 421 are.
2. **"51 groups of copied helpers" (item 1) against "Go 11 … Python 29" (item 8, 40).** The JSONL has 12 Go entries (M2a 11, M2b 1) and 51 Python entries in 40 files.
3. **"`gate/timing.json` (29 Go tests, 4 Python ids)".** The file holds 28 Go entries (28 distinct), and M5 has 32 in all.
4. **"G6-31: `runtime.NewIngest` is still called only from other packages' tests ✓".** Two problems:
   - The function is also called from runtime's production code: `internal/runtime/app.go:66` (`newAppState`), `sync.go` (`NewSync`, `Sync.Begin`). GitNexus `context` confirms it.
   - `coverage_test.go` is runtime's own external test (`package runtime_test`).
   - The outside callers are tests, but unexporting needs `coverage_test.go` moved into the internal test package too, and the plan does not say so.

**RQ-14 — should-fix (§12 exit 9, D10). The leftover scan's exclusions are not pinned.**
- **The gap.** "History … listed once as the leftover scan's excluded paths". An exclusion wide enough to cover `docs/**` keeps exit 9 green with stale live documents.
- **Fix.** The excluded paths are written in the design note and approved at G1. A planted old test name in `docs/development/testing.md` shows the scan red.

**RQ-15 — later (§6 D5).** There is no case for a move between one directory's internal and external test packages (`package runtime` ↔ `runtime_test`). Such a move adds or drops qualifiers and loses unexported access. G6-31 needs exactly this move (RQ-13 point 4). **Fix:** add the case. A move to the external package that keeps an unexported name → exit 2; qualifiers only → exit 0.

**RQ-16 — later (§12 exits 4 and 7, Q6).**
- **Exit 4's "listed in the record".** Exit 4 should name `renameledger.py`'s every-commit check (check 6, `renameledger.py:9`) as the proof. Commits picked by hand, with results listed in the record, are not that proof.
- **Exit 7 and Q6.** Under Q6(a), exit 7's id check must include the G7 test ids this sprint takes. It names no groups.

**RQ-17 — later (§0 item 3).** The coverage claim leaves out parser and validate, which Q3's moves affect. My measurement shows it holds: validate 98.9 → 98.8, parser 93.8 → 93.8. Parser's margin over the 90 % floor is 3.8 points. **Fix:** add both lines to §0 item 3.
