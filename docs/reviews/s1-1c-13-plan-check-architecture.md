# S1.1c-13 plan check — architecture review

*The blind architecture review of [the plan check](../sprints/s1-1c-13-plan-check.md) v1 (ed7057b4), by a fresh `architect-reviewer` agent with the-fool, blind to the QA review. Paths are repo-relative; measurement files are named M1–M5 as in the plan's §0.*

**Summary:** 2 blockers, 8 should-fix, 5 later. The shape holds: one goal, tools and their break-it before any rename (S1.1c-12's RA-9 lesson applied), Go before Python, the naming row last. Q2's "one sprint, three PRs" is coherent, but the plan has not measured whether PR 2 fits 100 commits (RA-10). The two blockers are proof gaps. First, merges and deletions are in scope with no proof kind, although a recorded decision requires one (RA-1). Second, K5 compares only the moved declarations, so a move can drop a test's leak check, its 20× race stress or its helper's meaning with exit 0 (RA-2). Several moves in §0 item 6, G6-31 among them, collide with `tools/importcheck/rules.json`, an owner-set law, which the plan neither lists nor asks about (RA-3).

**Checked myself:**
- **§0 item 1, re-derived from M1/M2a/M2b/M3:** 531 files (317 Go, 214 Python); 4,803 tests (491 + 400 + 605 + 3,307); 104 history-named; 24 not home; 19 mixed; 94 Go files with shared helpers; 27 Python cross-importers. All hold. One exception: "434 files are already unit tests in their own package". 434 have level `unit`, but only 421 are both `unit` and `home_ok` (RA-13).
- **Item 2:** `internal/runtime` has 47 test files, and none imports `cep` or `internal/playback` (`git grep`).
- **Item 3:** read from M1-coverage.txt, not re-run.
- **Item 6:** checked `runtime.NewIngest`'s callers (GitNexus `context`) and `fragment_test.go:1057`.
- **Item 7:** checked `test_vulns_row.py:122`, `:139`.
- **Item 9:** checked `testnames.txt` (427 hits in 106 files) and `testnames.py:12-13`.
- **Item 11:** `gate/nets.json` holds 280 nets (151 Go, 129 Python). `gate/timing.json` holds 28 Go entries, not 29. `gate/law.json` holds 12 distinct `_test.go` paths in 30 occurrences.
- **Cited lines:** `tools/importcheck/rules.json:26` and `docs/development/qa-strategy.md:27` match.

**GitNexus:** the index of `/Users/ramith/code/cep-s1-1c-13` is 1 commit behind HEAD; HEAD only adds the plan check. Queries used:
- `detect_changes` compare 6072b817: 6 files, docs and the marker, no code symbols. Compared with the worktree's local `main` (798a92f5, stale), the result is meaningless.
- `context NewIngest`: production callers at `internal/runtime/app.go:66`, `sync.go:38`, `:63`; test callers at `internal/playback/ingest_test.go:85`, `:93` and `internal/runtime/coverage_test.go:36` (`package runtime_test`).
- `context FragmentValidatorCases`.
- A cypher query on IMPORTS from `internal/runtime/*_test.go` to `parser`, `validate` or `playback`: zero edges.
- A cypher query on playback's production imports of runtime: `driver.go`, `expect.go`, `recorder.go`.

**Memory:** Hindsight tools were not available in this session, so nothing was searched or used.

## Findings

**RA-1 — blocker. Merges and deletions are in scope, but no proof kind covers them. A recorded decision requires one, and exit criterion 4 covers only "rename or move" commits.** The scope merges copies (§12 In scope 4–5; §0 item 8; D8), and in at least three places it removes test runs or tests:
- D8: "nothing runs twice". `Exempt(Scan)` and `UnreadableCopyFile(Scan)` inherit `Scan`'s two tests (`gate/runner/tests/test_vulns_row.py:122`, `:139`). Those inherited tests run under each subclass's own `setUp` and class attributes, so they may not be pure duplicates (inferred).
- `gate/canary/tests/test_archive_pins.py` duplicates `gate/toolchain/tests/test_archive_pins.py` (§0 item 6).
- The corpus tests overlap (§0 item 5, Q3).

[Decision 4 of 2026-11-20](../sprints/decisions.md) (`decisions.md:1324`, annotated 2026-11-27 "this decision's proof rule for a deleted test or assertion still applies there") requires one plant per removed assertion, red before and red on a remaining test after, or an unchanged covered-statement set. That is K2-del (`s1-1c-7-plan-check.md:436`). The plan never names it. D4's refusal (4), "two old ids mapped to one new id → exit 2", is exactly a merge, so the only proof the plan has refuses the merges it scopes. A merged helper is not a test id, so `testlist.py` cannot see a merge that changes a helper's assertion.

**Fix:**
1. Add the proof kinds to §5 and §12's exit criterion 4, which should read "every commit".
   - **K2-del** for every removed test id or inherited run, entered in the map as `removed` with its proof.
   - **A merge kind** for helpers: the kept copy and every removed copy are equal under the map (`astequal`), and every caller is re-pointed under the map.
2. Add §6 cases:
   - a merged helper whose kept copy differs → exit 1;
   - an inherited test removed with no K2-del entry → exit 1;
   - a removed duplicate whose plant is not red after the merge → exit 1.

**RA-2 — blocker. K5 (D5) compares the moved declarations, but a Go test's meaning also lives in what they resolve to and in the package around them. A move can lose a detection with K5 exit 0.** Four gaps:
- **(a) Referenced declarations.** The moved tests call helpers that stay in the source package and must be copied, not moved:
  - D6 says "its own copy of the root `fc*` helpers".
  - `pbBuild` (`internal/playback/plandriver_test.go:31`) is used by `breakit_s3_2b_1_race_test.go:49` and `breakit_s3_2b_1_test.go:43`, `:101`.
  - M1 notes `qeAttr`/`qeZWSP` and `bkKeyedSrc`/`bkS` are shared with files that stay.

  A copy edited on the way (a weakened `t.Fatalf`) leaves the moved test byte-equal under the qualifier map.
- **(b) The package harness.**
  - The root, `internal/playback`, `internal/runtime` and `io/inmemory` each run `goleak.VerifyTestMain` (`main_test.go:11-12` in the first three, `io/inmemory/main_test.go:10-11`).
  - `conformance` has no `TestMain` (`git grep`), and its import rule allows no goleak (`rules.json` `test_external` lists only `internal/runtime`, `internal/playback`, `""`, `io/*`).
  - Flags (`-baseline-write`, `-update`), `init`, package variables and build tags are package-wide in the same way.
- **(c) The rows that run the test.**
  - The T4 `race` row's completeness check catches a package in no row (`gate/runner/rows/race.py` docstring).
  - The nightly `race-stress-root` (`--repeat=20`) "is neither checked nor counted".
  - `TestTwoInPredicatesAgreeUnderUpserts` (`snapshot_test.go:66`), the one whole scenario file's test, toggles a goroutine against 10,000 sends. After the move it loses goleak and its 20× race stress, silently.
- **(d) Paths relative to the package directory.**
  - `fcExample` reads `"docs/language/examples/" + file` (`helpers_test.go:86`).
  - `errorcounts_test.go:18` joins `"..", ".."`.

  A move must change these literals, which K5 refuses (§6 D5 case 2). Alternatively a helper copy changes them unseen.

The re-cut's §3 item 9 asks for "the moved test runs and passes in its new home". It does not ask that it still runs under the same checks.

**Fix:** K5 must prove four things.
1. **Closure.** Every object the moved declarations resolve to at the after side is the same production object (through the qualifier map) or a test declaration proven equal: moved, or copied (a K5 copy entry).
2. **Harness.** The destination's `TestMain`, `init`, package-level variables, flags and build tags equal the source's, or each difference is listed for the reviewers.
3. **Rows.** The registry rows that run the test (with `--repeat` rows, `gate/timing.json` and the nets' `pkg`) are printed before and after, and are equal or listed.
4. **Paths.** A path literal may change only to name the same repository file from the new directory.

Add one §6 case for each. D6 should give `conformance/scenario` a goleak `TestMain` (a `test_external` entry) and a nightly `--repeat` row, or keep concurrency stories where those rows run.

**RA-3 — should-fix. Several planned moves are forbidden by `tools/importcheck/rules.json`, an owner-set law. §3 lists no rule change and §11 asks nothing.** Four cases:
- **(a) G6-31.** Its forwarded "cross-package test move" (`s1-1c-12-renames.md:276`) is `TestIngestMatchesDriver`. That test's reference side is `playback.Driver`, and its file says why it lives in playback: rules.json "lets playback import runtime and never the reverse (runtime's test files included)" (`internal/playback/ingest_test.go:3-7`). Unexporting `NewIngest` (the finding's other half) also breaks `internal/runtime/coverage_test.go:36` (`package runtime_test`).
- **(b) The moves into runtime.** `breakit_s3_2b_1_race_test.go` and two tests of `breakit_s3_2b_1_test.go` build through `pbBuild` = parser + validate + plan. `internal/runtime` has no `test_imports` entry. No runtime test imports parser or validate today (GitNexus cypher: zero edges). M1's "(no cycle)" is true of Go but not of importcheck.
- **(c) `internal/playback/baseline_test.go`.** M1 classes it `semantics` with home `conformance`, but it imports model, parser, plan, playback and validate. Its `TestBaseline` is pinned by the `baseline`, `determinism` and `determinism-macos` rows and by `gate/baseline/regen.py:248`.
- **(d) The semantics files the plan never reports.** §0 never reports M1/M2a's five `semantics` files, nor that the level rule's semantics home is public-only.

**Fix:**
1. §0 lists every move whose destination's import rule refuses it.
2. One question gives the options for each: widen `rules.json` (runtime's `test_imports` += parser, validate; ARCHITECTURE §3), rewrite with the plant proof, or stay with a reason.
3. G6-31 gets its own options. Recommended: `NewIngest` stays exported as the intended seam for `TestIngestMatchesDriver`, and the finding is closed with that reason.
4. D3 says where a semantics test that needs internal packages lives.

**RA-4 — should-fix. "Copies merged" cannot be done for 9 of the 11 Go copy groups without a new importable package. None is named in §3, owned in §4 or asked about in §11.**
- **The groups.** M2a's groups cross package lines: clock/partition (constant block), event/playback (`bkBS`), parser/validate (`expectLine`), partition/text (`bkStr`), and partition, text, plan, runtime and playback (the string `Value` builders). Only partition's `pnKey`/`str` and archcheck's `wantFindingAll`/`wantOneAll` share a package. Go test files cannot be imported from another package.
- **What a shared package would bring in.** Under `internal/`, it enters `coverage-inclusion`'s scope with a 90 % floor of its own (`gate/coverage/main.py:10`). It must also be listed in ARCHITECTURE §3 (`gate/runner/docsync.py:7`), be added to every user's owner-set `test_imports`, and be added to a race row.
- **D6 adds one more copy** (the `fc*` helpers).

**Fix:** a question, recommendation first:
- **(a)** Cross-package Go copies stay. Each G8 copy finding is rejected with the reason (Go shares test code only through a production package). Same-package copies are merged.
- **(b)** A test-support package (name, home, rules, floor), stubbed by TS in W1.

**RA-5 — should-fix. One owner per file per wave breaks in four places, and several coupled files have no owner.**
- **(a) Law-coupled renames sit in parallel lanes.** §4 sends every `gate/law.json`, `gate/timing.json` and driver-constant edit to the serial lane. The renames that need those edits sit in parallel lanes, and Appendix A item 4 (binding) wants the edit in the same commit. `test_instruments_pin.py`'s "an untracked code path is red" and "a go_test the listing lacks is red" (`:106`, `:116`) turn such a commit red at T2. So does `gotest.py`'s `missing_names` for a renamed `-run` name. The coupled files:

  | Lane | Files whose rename needs a law, registry or driver edit |
  |---|---|
  | G4 | `keywords_test.go` (instrument `docsync-b-keywords`); `fragment_*_test.go` and `parseerror_contract_test.go` (`fragments`); `errorcounts_test.go` (`docsync-d`) |
  | G5 | `validate/docsync_test.go`; `expr/docsync_test.go` |
  | G2 | `runtime/nosleep_test.go` |
  | G3 | `s3_2b_2_corpus_test.go` (`CORPUS_TEST`, `test_tripwire_planted.py:16`); `TestBaseline`, `TestTripwire`, `TestDeterminismGolden` (registry `-run`) |
- **(b) Python borrows cross the P1/P2 line.**
  - P2's `test_breakit_leak.py` and `test_breakit_rows.py` import `Base`, `TESTS`, `GOOD` and `wrapper` from P1's `test_rows_py.py`.
  - P1's `test_rows_smells.py` imports `DESIGN_TOML` from P2's `test_golangci.py` (M3).
  - Both lanes need `gate/runner/tests/support.py`.
  - The runner's `commit` copies all sit in P2 files: `test_apidiff.py:44`, `test_apidiff_breakit.py:16`, `test_breakit_s11c1.py:39`, `test_git.py:21`, `test_lawdelta.py:35`, `test_lawdelta_exemptions.py:77`, `test_parts.py:343`.
- **(c) A shared fixture directory in W1.** Both map loaders read `tools/astequal/testdata/renamemap/` (`gate/bench/tests/test_renamecheck.py:2`). It lies in TG's directory, but TP's extension of S2 needs new fixtures there.
- **(d) Files with no owner:**
  - `gate/bench/renameledger.py` (§3's id check; exit criteria 1 and 7);
  - `gate/bench/rename_nets.py` and `tools/astequal/netsrule.go` (re-anchoring a net whose `pkg`, `test` or `py` moves);
  - `gate/baseline/regen.py:248`;
  - `gate/runner/rows/suppressions.py:43-50`, `tools/allowlists/ruff.json`, `ruff.toml`, `gate/canary/pin_tests.json`;
  - `docs/language/checks/test_semantics.py`, the one Python test module outside `gate/`, run by the `semantics` row;
  - production files whose comments name tests (`internal/parser/lexer.go:21` names `vsc_known_issues_test.go`, a §0 item 9 target; `errors.go:91`; `internal/runtime/runtime.go:180-192`; `recorder.go:88`).

**Fix:**
1. The table's lane column sends every row coupled to a serial-lane file to W2s or W3s, and §4 says so. Alternatively, Q8's narrow exception extends to `law.json` and `timing.json` entries.
2. Add a seam S4, the Python support modules: one owner lands them as stubs with the borrowed names first, then the lanes re-point.
3. Give TP the shared fixtures of S2.
4. Add an owner row for each file in (d). Allow comment-only edits to production files by the renaming lane.

**RA-6 — should-fix. TS's stub commit (`doc.go`) turns T2 and T4 red through files TS does not own.**
- **T2:** docsync requires every package, including one "below a listed directory", to be listed in ARCHITECTURE §3 itself (`gate/runner/docsync.py:7`).
- **T4:** the `race` row checks that every package of `./...` is in exactly one race row. Its list holds `./conformance`, not `./conformance/scenario`.

This is S1.1c-12's RA-7 again. **Fix:** the coordinator lands the ARCHITECTURE §3 line, the race row's pattern and the goleak `test_external` entry before or with TS's first commit, and §4 names them.

**RA-7 — should-fix. D3's line contradicts Q5(a) and strains Q4(a).** D3 says "a recording round trip, two apps or a multi-rule concurrency story is a scenario". Q5(a) keeps `TestRecordingReplaysToTheLiveOutputs`, a recording round trip, and `TestBreakitRecordingWithBatchesTablesAndASourceReplays` in the root as unit tests. A blind table reviewer applying D3 would class them as scenarios. **Fix:** D3 states the rule by subject: what the assertions check decides the level, not the harness. Use the two replay tests and the five `imApp` tests as worked examples.

**RA-8 — should-fix. D10 rewrites ADRs, and the tool it relies on does not enforce the live/history line. §0 item 11 cites a superseded scope for the leftover scan.**
- **ADRs.** D10 has "docs/architecture/ with the ADRs" "move with each rename". Ground rule 4 says "annotate, never rewrite". S1.1c-12's RA-19 was fixed as "annotated with a dated line" (`s1-1c-12-plan-check.md:238`).
- **The tool.** The map's `checked` list accepts any `.md` path (`gate/bench/rename_map.py:837`), so a lane can mark `docs/development/testing.md` as checked and leave the old name. D10's "excluded paths" mechanism does not exist yet.
- **The live list.** It omits `docs/language/` (5 mentions in M5), `README.md` (2) and the live files in `docs/sprints/` (`sprint-plan.md`, `00-sprint-model.md`, templates).
- **The scan's scope.** §0 item 11 cites S1.1c-12's plan-check decision 3, a "scan … in any tracked file". The design G1 decision 3 narrowed it: by object, and "never comments" (`decisions.md:1763`; `gate/bench/rename_scan.py:3`). So the 34 production comments that name tests (M5 kind `prod`) go stale silently. Exit criterion 9 cannot be proven as written.

**Fix:**
1. History is one listed set of files, with its own test. Live is every other tracked file.
2. ADRs get a dated annotation, with the old name kept.
3. TP narrows `_check_checked` to the history set, red first.
4. Each rename commit runs a scan of Go comments for its old names (M5's `prod` list is the start), and the lane fixes the hits.
5. §0 item 11 cites the narrowed scan.

**RA-9 — should-fix. D7 widens the naming row to subtest strings, which a recorded decision keeps manual.** Decision 5 of 2026-11-20 says "File-topic prefixes … and subtest strings stay manual" (`decisions.md:1325`); see also ground rule 4. The plan does not list this as a departure. **Fix:** a question to the owner (with Q7/Q9), or drop subtests from the row and keep them in the table.

**RA-10 — should-fix. The size and the commits per PR behind Q2 are not measured.**
- **The comparison.** The plan sizes ≈ 22 SP (inferred), against S1.1c-12's ≈ 25 SP for 183 live findings. M4 has 695 live rows: Go 425, Python 263, other 7.
- **S1.1c-12's rate.** Its W2 planned 69 rename commits for 172 rows (`s1-1c-12-record.md:141`). Its PR 1 needed a squash from 220 commits to 65 (`:123`).
- **The projection.** At that rate, W2's 425 Go rows are roughly 170 commits (inferred), against a cap of 100. `internal/playback` alone has 115 rows.
- **The rule.** Ground rule 6 and sprint model §3 say "split before entry, never mid-sprint".

**Fix:**
1. From the table, a commit plan per PR: rows per commit, packages × kinds, the serial lanes, and the coordinator's law commits.
2. If PR 2 would pass about 85 commits, split W2 into two PRs now (for example playback + runtime, then the rest) and ask at G0.
3. Restate Q2 with that number. The one-sprint answer still holds if the budget holds.

**RA-11 — later. D6's open questions are already answered by the code.**
- `conformance` is already a test-only package with a `doc.go` ("[no statements]", M1-coverage.txt).
- `coverage-inclusion`'s scope is `./internal/... . ./rule/... ./io/...` (`gate/coverage/main.py:10`), so `conformance/scenario` falls outside it.
- `apidiff`'s package list is fixed (`. ./io ./io/inmemory`).

**Fix:** state these in D6 as the precedent.

**RA-12 — later. §3 leaves the cross-import check's owning package open** ("a check in the pytests rows' scope test, or its own small row"). Sprint model §6 step 0 asks the plan to name it. **Fix:** pick one. Recommended: its own small row, so its `law.json` instrument and plants follow Appendix A item 5 like the naming row.

**RA-13 — later. Numbers.**
- §0 item 1: 421 files, not 434, are unit tests in their own package.
- §0 item 11: `gate/timing.json` has 28 Go entries, not 29.
- §0 item 6: `TestBreakitPartitionKeyNotDropped` also calls `parser.Parse` (`breakit_s3_2b_1_test.go:84`). This is harmless, since validate's `test_imports` allow parser.
- §0 item 6: "`NewIngest` … called only from other packages' tests" holds only outside its package. Production calls it at `internal/runtime/app.go:66` and `sync.go:38`, `:63`.

**Fix:** correct the four.

**RA-14 — later. Lanes rename the proof tools' own tests while running those tools.** G6 renames 50 test files in `tools/astequal`, and P3 renames `gate/bench/tests`. The plan does not carry S1.1c-12's rule (RA-8; record: "each proven by the pinned build on its lane"). **Fix:** §7 and §9 say that every proof run uses a pinned build of PR 1's tip, with its commit recorded.

**RA-15 — later. Q3 hides its effect on the law files.** Option (a) moves `docsync-d`'s `go_test` and proof (`internal/parser.TestErrorCountsMatchTheCatalogue`). It also splits `docsync-b-keywords`: its proof `TestSpecReservedDriftIsSeen` goes to `conformance`, while `TestKeywordsEqualGrammarLark` and `TestKeywordDriftIsSeen` stay (M2a's split). **Fix:** say this in Q3. The owner reads the LAW Δ at the check.

## Pre-mortem (the-fool)

*It is 2026-12-22. S1.1c-13 has failed: PR 2 is reopened, the owner is asked mid-sprint for three law changes, and a goroutine leak escapes into S4.1.*

1. **The scenario move loses its checks.** Likelihood high, impact high.
   - **How it fails:** W2s moves `snapshot_test.go` to `conformance/scenario`. K5 is green: only the copied `fc*` helpers and an import differ. `race` at T4 forces a registry line. No one notices that `race-stress-root`'s 20 runs and goleak's `VerifyTestMain` no longer cover `TestTwoInPredicatesAgreeUnderUpserts`.
   - **Consequence:** S4.1's pattern engine adds a goroutine to the upsert path, the leak is never seen, and the nightly stays green.
   - **Early sign:** a moved test whose new package has no `TestMain`.
   - (RA-2)
2. **W2s stops on the import law.** Likelihood high, impact medium.
   - **How it fails:** W2s's first move into runtime is red at archcheck (runtime's tests may not import parser or validate). G6-31's move cannot be done at all. The serial lane waits for owner answers in the middle of the wave.
   - **Consequence:** the lanes drift from main, and the PR 2 review sees a half-moved tree (finish-or-revert).
   - **Early sign:** the table's W2s rows carry no "import rule" column.
   - (RA-3)
3. **PR 2 overruns the commit cap.** Likelihood medium, impact medium.
   - **How it fails:** 425 Go rows at S1.1c-12's 2.5 rows per commit overrun 100 commits. A second squash is decided mid-sprint, against ground rule 6's "split before starting".
   - **Early sign:** W2's planned commit count, never computed.
   - (RA-10)
4. **The merges arrive unproven.** Likelihood medium, impact high.
   - **How it fails:** P2 folds the copies into `support.py` and drops `Exempt`'s inherited runs. `testlist` reports removed ids, so the lane writes them into the map as "renamed", which the D4 map refuses. The lane splits the commit and the removal lands with no plant. Step 7's QA marks it a blocker under decision 4 of 2026-11-20, after PR 1 and PR 2 have merged.
   - **Early sign:** a W3 commit whose test count drops.
   - (RA-1)
5. **Lanes collide on shared files.** Likelihood medium, impact low.
   - **How it fails:** P1 moves `Base` out of `test_rows_py.py` while P2's borrowers still import it, which is red at T2. G4 renames `errorcounts_test.go`, and the instruments pin is red until W2s edits `law.json`.
   - **Consequence:** CI on every push is red for a day, and red becomes routine (ground rule 11).
   - (RA-5)
6. **The live documents drift.** Likelihood medium, impact low.
   - **How it fails:** rename maps list `docs/development/testing.md` as `checked`, and the ADRs are rewritten inline. The owner's check finds stale names in the guide and rewritten decision records.
   - (RA-8)

**What would make the plan robust:**
- K5 with closure, harness, rows and paths (RA-2);
- the import-rule questions answered at G0 (RA-3, RA-4);
- a commit budget per PR from the table (RA-10);
- K2-del and the merge kind named (RA-1);
- the serial lane defined by coupling, not only by package (RA-5).
