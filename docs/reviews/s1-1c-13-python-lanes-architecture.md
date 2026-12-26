# S1.1c-13's Python lanes — blind architecture review

*The blind architecture review of the four Python lanes' tests (p1 to p4), 2026-12-10, by a fresh reviewer. They merged in [#88](https://github.com/VORSAR/cep/pull/88); [#102](https://github.com/VORSAR/cep/pull/102), [#105](https://github.com/VORSAR/cep/pull/105) and [#107](https://github.com/VORSAR/cep/pull/107) go on from there. Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

Reviewed trees, all branched from 0cf90396:
- p1 7a611f57 (S4, then P1)
- p2 5e3c1124 (read in full at 67b5697e; the one later commit removes a test in test_breakit_s11c2.py and was not read)
- p3 de8699c3 (gate/ tree identical to 689b893b)
- p4 e860c5e4

Method: AST inventories of every test and support module at the base and at each tip; the repo's own naming tool (`gate/runner/testnames.py --report`, run per file); an AST cross-import scan; a unittest-loader run of each tip that lists every test function run under more than one id; the rename maps and plants of each lane; then reading the modules each of those pointed at.

Tool notes:
- The GitNexus index covers the main checkout, not the lane tips. It lacks support_vulns.py, test_rows_race.py and test_fifo_at_a_hashed_path.py. A Cypher IMPORTS query on it confirms the base's 24 test-to-test import edges.
- The memory bank was not available in this session.

Headline numbers:
- **Naming-tool hits.** gate/runner/tests 58 -> 12 once P1 and P2 are combined. bench, baseline and proofs 21 -> 11. canary, toolchain and coverage 30 -> 9, all of them file names.
- **Inherited double runs.** 2 -> 0 (P2 fixed the vulns Scan).
- **Modules importing a test module.** 27 -> 24 after all four lanes.

## Findings

**ARCH-P-1 — should-fix (it becomes a blocker when W3s turns on the cross-import row) — S4 is mostly not done.**
- **Where.** The S4 step on p1: gate/*/tests/support*.py.
- **What landed.** support_vulns.py, and the bench lookup and command-line helpers.
- **What did not land.** Plan §2 S4 and design §3.3 ("before any P lane runs") also list:
  - support_rows: test_rows_py's `Base`/`GOOD`/`TESTS`/`wrapper`/`unsound`, to be renamed PythonRowsTest, PASSING_MODULE, files_wrapper and go_wrapper; test_rows_go's `RaceRow`; test_rows_smells' `World` with its helpers and constants; test_golangci's `DESIGN_TOML`;
  - apidiff (test_apidiff: BASE, GOLDEN, IDENTITY, real, throwaway_module, wrapper);
  - the deps fixtures (test_deps: entry, listing, CTX; test_deps_rows: FakeRun);
  - the vulndb fixtures (test_vulndb: NOW, ROOT, SHA, member_db, semver, stamp, entry);
  - `Scan` -> support_vulns as `ScanWorld`;
  - toolchain: InstallTest, Exec, ParityTest, RECOVER, RUN_ID, reasons_of, write_file, and test_vulndb_fetch's fixtures;
  - the canary `Summary` world;
  - coverage `CLASSES`;
  - bench: test_rename_scan's and test_rename_editscope's helpers;
  - the baseline regen harness.
- **The 24 modules that still import a test module.**
  - runner: test_apidiff_breakit, test_pytests_stop, test_row_scopes, test_breakit_s11c4, test_fix_s11c4, test_rows_go, test_rows_race, test_rows_race_timeout, test_rows_smells, test_rows_smells_exclusions, test_rows_smells_findings, test_vulns_row;
  - bench: test_rename_glob_cover, test_rename_glob_scan;
  - baseline: test_breakit_s3_3_2;
  - toolchain: test_breakit_archive, test_fifo_at_a_hashed_path, test_breakit_s11c4, test_fix_s11c4, test_parity_handoff, test_tree_digest;
  - canary: test_breakit2_s11c4, test_fix_s11c4 (which also imports gate.toolchain.tests.test_toolchain_lines);
  - coverage: test_main.
- **Workarounds still in place.**
  - Methods borrowed one by one: test_breakit_s3_3_2.Main, canary test_breakit2_s11c4.Summary, `scan = base.Scan.scan` in runner test_breakit_s11c4 and test_fix_s11c4.
  - `del Exec, InstallTest, ParityTest` (test_fifo_at_a_hashed_path.py:88) and `del InstallTest` (test_breakit_archive.py:63).
- **Rule.** Naming rule 13 and D8: a test module never imports another test module.
- **Fix.** Plan §4 defines W3s as coupled rows plus moves across directories, so this is not in its scope. Give it an owner before the cross-import row turns on: a second S4 pass, then re-points, with the design's names. Otherwise W3s's row count grows by about 60 names.

**ARCH-P-2 — should-fix — The vulns fixtures are split between a support module and a test module.**
- **Where.** support_vulns.py:11 `NOW`; test_vulndb.py:38 `NOW`; test_fix_s11c4.py:22-27 (p1 tip).
- **What is wrong.**
  - `support_vulns.NOW` and `test_vulndb.NOW` are the same instant, defined twice.
  - test_fix_s11c4 imports `stamp_time`, `loaded`, `osv`, `db_members` and `zip_of` from support_vulns, but `NOW`, `ROOT`, `SHA`, `member_db`, `semver`, `stamp` and `entry` from test_vulndb, and `entry` and `listing` from test_deps.
- **Rule.** Rule 13; no duplicated helpers.
- **Fix.** Move test_vulndb's shared fixtures into support_vulns (or a support_vulndb) and keep one `NOW`.

**ARCH-P-3 — should-fix — P5's two new driver support helpers each have one user, while exact copies remain.**
- **Where.** gate/proofs/drivers/support.py: `commit_and_run`, used by test_cifresh_planted only; `tool_executable`, used by test_api_planted only.
- **The copies left behind.**
  - test_docsync_planted.py:26-28 `run_row` is `commit_and_run(self.world, ROW)`.
  - test_expect_planted.py:47-49 `go()` is `tool_executable("go")`.
  - test_regen_baseline.py:66-68 `go_bin()` is the same path minus the command.
- **Rule.** Rule 13: a support module holds helpers shared by more than one module. A merge that leaves its copies is not a merge.
- **Fix.** Re-point the copies (a body change with plants), or keep each helper local to its one driver.

**ARCH-P-4 — should-fix — A misleading alias.**
- **Where.** test_rows_ruff.py:15, `from gate.runner.rows import suppressions as row` (P1-1 renamed it `suppressions_row` -> `row`).
- **What is wrong.** `row` names the suppressions row's module (`row.ruff_pin`, `row.RUFF_PINNED`, :305 and :311). The module tests the ruff row, and every class in it also calls `self.row(...)`, GateTest's row builder.
- **Rule.** Rules 1, 4 and 7.
- **Fix.** Name it `suppressions_row` again (or `suppressions`).

**ARCH-P-5 — blocker for exit, left for W3s (the lanes could not move these) — Tests in a home that hides what they test.**
- coverage/tests/test_world.py, `World`: tests gate/proofs/drivers/support.py's world.
- coverage/tests/test_proofs_row.py, `ProofsRow`: tests gate/proofs/row.py.
- canary/tests/test_archive_pins.py, `ArchivePinsAgainstTheInstaller`: tests gate.toolchain.install.archive_pins. Two of its three tests repeat toolchain/tests/test_archive_pins.py's:
  - `test_archive_pins_equal_the_installers_tree` repeats `..._published_tree`;
  - `test_rejected_archive_leaves_no_temp_dir` repeats `..._no_temporary_directory`.
- canary/tests/test_fix_s11c4.py: tests gate.runner.main's reading of failure blocks.
- runner/tests/test_rows_smells_findings.py, `GoFilesCovered`: unit tests of golangci.go_files and golangci.covered ("pure"), while test_golangci.py exists.
- runner/tests/test_term.py and test_wait.py: they test gate/term.py and gate/wait.py.
- **Rule.** testing.md, "Where a test lives": a unit test lives in its package, in the file named for what it tests.
- **Fix.** Confirm each has a W3s row. Plan §4 names gate/tests/, gate/proofs/tests/, canary -> ci and canary -> toolchain, but not coverage -> gate/proofs/tests; add that. The canary archive_pins move is a merge with its toolchain twin.

**ARCH-P-6 — should-fix, left for W3s — 19 modules are still named for a sprint, a review step or a lane.**
- **The modules.**
  - runner: test_apidiff_breakit, test_breakit2_s11c4, test_breakit_s11c1, test_breakit_s11c2, test_breakit_s11c4, test_deps_lane_d, test_fix_s11c4, test_law_lane_d;
  - bench: test_renamecheck_fixround (72 tests of renamecheck's compare);
  - baseline: test_breakit_s3_3_2;
  - canary: test_breakit2_s11c4, test_f1_candidate, test_f1_feeds, test_f1b_summary, test_fix_s11c4;
  - toolchain: test_breakit_archive, test_breakit_s11c3, test_breakit_s11c4, test_fix_s11c4.
- **What is wrong.** Most mix subjects. For example, runner test_breakit_s11c1 holds DocLine (law), DirectoryEntryLiveness (lawdelta), Dirty (git) and LoadModules (deps). test_fix_s11c4 mixes the vulns row, vulndb and the deps tidy line.
- **What the lanes did.** They named classes to match their merge targets: baseline Format, Main and RunTier1 (test_regen's); canary Summary (test_summary's and test_commands'); runner Dirty (test_git's); toolchain FetchRefusals (next to test_vulndb_fetch's Fetch). That looks deliberate.
- **Rule.** Rules 6 and 12.
- **Fix.** W3s merges these into their subjects' modules. Modules that only need a file rename (test_f1_candidate, test_f1_feeds, test_f1b_summary, test_renamecheck_fixround) could be renamed in place.

**ARCH-P-7 — should-fix — Failure messages cite a design section.**
- test_gomods.py:236: `"design §2.7: the tool lines are read, not one constant"`.
- test_suppressions.py:860: `"ENABLED is removed as a constant (design §4.2)"`.
- "design" names no document, and the rest of each message already says why.
- **Fix.** Drop the citation.
- **Later, same issue in docstrings and comments.** gate/bench/tests docstrings cite "the design note's §3.x": test_rename_pymoves :53 :124 :258 :403 :466; test_rename_pybodies :152 :229; test_rename_paths :46 :115; test_rename_rows :1; test_renamecheck :863 :874; test_renamecheck_cli :407; test_renamecheck_compare :306; test_rename_nets :791; test_rename_map :1. With several design notes in docs/sprints, "the design note" is ambiguous; state the rule in words.
- **Check at the combine.** test_breakit_s11c2.py:208's docstring names tools/archcheck/breakit_s11c2_test.go, which the Go waves may rename.

**ARCH-P-8 — later — Classes named for a behaviour, not a subject.**
- **Rule.** Rule 11: `test_<behaviour>` in a class named for the subject.
- **P2.** TodayIsTheUtcDate, UnjudgeableEntriesAreNamed, PrintedPartsAgeOnlyUndecided, CheckPrefixesEachFault, T0NeedsAGitScope, RuffBansEveryReapAndIgnoreSpelling, PyfloorScopeCannotShrinkUnseen, StoppedPytestsRowLeavesNoHelper, ModuleRunByNoRow, EntriesReadUnderADecompressionBomb, VulnsRowOnHostileCopies, DirectoryEntryLiveness.
- **P4.** ArchivePinsAgainstTheInstaller.
- **Mixed within one module.** test_aging has AgeRule and ForwardRule beside TodayIsTheUtcDate. P3 and P4 otherwise chose subject names (Format, Main, ParityFifo, StampWriteFailure).
- **Misleading.** test_summarize.BuildSummary: its subject is the `summarize` command, and no build function exists.
- **Stutters.** test_gomods.GomodsRun; test_vulns_row.VulnsScan.
- **Says nothing.** test_fix_s11c4.FindingsEdgeCases ("EdgeCases").
- **Fix.** Subject names on classes, behaviour on methods.

**ARCH-P-9 — later — Test names that say the subject but not what is asserted.**
- **Rule.** Rule 11.
- **Measured.** Test names of three words or fewer after `test_`: P2's modules 97, P3's 52, P4's 8, P1's 6.
- **Examples.**
  - test_law.Delta: test_edges, test_registry, test_exports, test_deps, test_ceilings, test_baseline, test_notbuilt, test_tools, test_marker, test_sprints, test_law;
  - test_law_kinds: KnownIssues.test_added, test_removed, test_forward;
  - test_law_lane_d: GoMod.test_unchanged;
  - test_allowlists: Load.test_rules, test_keys, test_schema, test_note;
  - test_rows_go: Unit.test_passing_packages and Cpu.test_passing_packages; test_rows_race: Race.test_passing_packages;
  - bench test_nets: Load.test_lists, test_expect, test_the_target; Lines.test_message_lines;
  - canary test_archive_pins: test_installer_stamp_unchanged.
- **Garbled renames.**
  - test_lawdelta_exemptions.Exemptions.test_an_added_list_names_six_entries_then_and_k_more (P2-2).
  - canary test_f1b_summary.SummaryChoices.test_the_sorts_breaks_follow_the_job_breaks_in_the_order_given (P4-3; "sorts" reads as a verb).
- **A name that claims what the test does not do.** toolchain test_install.py:626 `test_one_flipped_byte_is_refused_and_the_runner_never_starts` writes b"X" at offset 0, which is not a flip (rule 7).

**ARCH-P-10 — later (may be refused renames) — Id-shaped names and literals left beside renamed siblings.**
- test_rows_py `D2` (the second driver's path; its siblings became FIRST_DRIVER, DRIVERS_BUT_THE_SECOND, SECOND_DRIVER_ONLY).
- test_parts `REVIEW` (beside `IN_DECISIONS`).
- `test_the_marker_at_s4_2_expires_the_same_three` in both test_notbuilt.py:107 and drivers/test_notbuilt_expired.py:83, while s4_1 and s9_2 were renamed.
- test_known_issues_pin `test_s1_1c_10_does_not_match_s1_1c_1`.
- test_regen `F10`, `F09`, `R10`, `R09`.
- drivers: test_differential_swap `T09` and `G01` (EX10 was renamed); test_expect_planted `INDENT_07_36` and `LAST_LINE_09`.
- test_testledger `test_g7_…` (twice) and `test_breakit_test_go_named_…`.
- Literals: the thread name "qb3-call" (test_fifo_at_a_hashed_path.py:27) and the temp prefix "breakit-" (toolchain test_breakit_s11c4.py:14).
- **Rules.** Rules 5, 6 and 14.

**ARCH-P-11 — later — The same helper defined in many modules.**
- **Where.** 8 `commit(self, message)` copies and 10 `IDENTITY` constants across runner tests: test_breakit_s11c1 ×2, test_apidiff, test_apidiff_breakit, test_git, test_lawdelta, test_lawdelta_exemptions, test_parts.
- **New copy.** P2-3 added one: `Dirty.commit`, the same as `DirectoryEntryLiveness.commit` in the same module.
- **Bench support.** It holds two git environment policies (`GIT_ENV`/`git_env()` and `RENAMECHECK_GIT_ENV`) and two schema-1 map builders (`rename_map_of` and `_rename_map`, the second used only by `lookup_refusals_of`).
- **Rule.** Rule 13.
- **Fix.** Add `GateTest.commit` in support. Merge Dirty into test_git.Dirty (W3s) so the new copy goes. Merge the bench pairs (a body change).

**ARCH-P-12 — later — Base names the design meant to replace are still in place.**
- bench support.Base: the mutate tool's repository world, used by test_mutate_*.
- test_rows_py.Base: the design planned PythonRowsTest.
- test_vulns_row: after P2-22, `Scan` (a world with no tests) sits beside `VulnsScan` (its tests). The design planned `Scan` -> `ScanWorld`. As it stands, the subject's name is on the world and the tests carry a stuttered name.
- **Rules.** Rules 1 and 13.
- **Fix.** Use the design's names in the S4 pass (ARCH-P-1).

**ARCH-P-13 — later — Module names and topic text in gate/runner/tests.**
- **test_row_scopes.py (P2).** It breaks the directory's `test_rows_<module>` form for gate/runner/rows/<module>.py, which test_rows_gotest, test_rows_race and test_rows_testimports follow. Its second class, PyfloorScopeCannotShrinkUnseen, tests pyfloor's floor, not scopes.
- **Two RealClock classes.** test_real_clock.RealClock (a run under real timers) and test_clock.RealClock (clock.REAL) share a name but have different subjects.
- **Stale topic text.** gate/testtopics.json's "gomods" why still says "the register's built mark is checked" after P2-17 moved BuiltMark to test_deps.py.
- **Rules.** Rules 7 and 12.

**ARCH-P-14 — later (process) — Files edited outside the owning lane.**
- **Where.** P1 edited P2-owned test_breakit_s11c4, test_fix_s11c4, test_vulns_row and test_parts, and P3-owned test_rename_lookups, test_rename_printed, test_renamecheck_cli, test_renamecheck_design and test_renamecheck_fixround.
- **What is wrong.** S4-3, S4-4, S4-6 and S4-7 are re-points, which plan §2 S4 gives to the P lanes ("re-points nothing").
- **Impact.** None today: `git merge-tree` of p1×p2, p1×p3 and p2×p4 is clean. Re-check after the remaining P2 commits.

## Structure checks

- **Inherited double runs: none at any tip.** At the base, test_vulns_row's `Exempt(Scan)` and `UnreadableCopyFile(Scan)` re-ran Scan's two tests (3 runs each). P2-22 fixed it.
- **Support modules.**
  - None imports a test module.
  - support_vulns is used by 3 modules, holds helpers only, and has a topic name.
  - The bench support additions are used by more than one module, apart from the duplicates in ARCH-P-11.
  - The drivers' support gained two single-user helpers (ARCH-P-3).
- **docs/language/checks/test_semantics.py is unchanged at p3's tip.** 05942ba7 and its fixup 293e167c cancel out, and P5-3.json is gone. The file is W3s's anyway.

## Verdict per directory

- **gate/runner/tests** (P1 7a611f57, P2 5e3c1124): naming-tool hits 58 -> 12 and the double runs are fixed. 8 history-named modules, 12 modules importing a test module, one misleading alias (ARCH-P-4) and two misplaced classes (GoFilesCovered, RuffPin) remain, mostly for S4 or W3s.
- **gate/bench/tests** (S4 on p1, P3 de8699c3): S4 removed 2 of the 4 test-module imports. test_renamecheck_fixround.py is still history-named, and the support module has duplicate helpers.
- **gate/baseline/tests** (P3): classes are named for their subjects, ready for a W3s merge into test_regen. The module name, the method-by-method borrowing and F10/F09/R10/R09 remain.
- **gate/differential/tests**: unchanged; nothing found.
- **gate/proofs/drivers** (P5 on p3): test and constant names are cleaned. Two new support helpers have one user each, and their copies remain (ARCH-P-3).
- **gate/toolchain/tests** (P4 e860c5e4): names are cleaned. 4 history-named modules remain, and 6 modules borrow InstallTest/ParityTest/fetch fixtures from test modules because no support module holds them.
- **gate/canary/tests** (P4): 5 history-named modules remain. test_archive_pins.py tests toolchain code and repeats its tests, and test_fix_s11c4 tests runner.main; both are for W3s.
- **gate/ci/tests and gate/hooks/tests** (P4): clean.
- **gate/coverage/tests** (P4): test_world.py and test_proofs_row.py are in the wrong home (W3s), and test_main borrows CLASSES from test_classify.
