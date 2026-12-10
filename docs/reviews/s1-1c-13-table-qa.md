# S1.1c-13 W0 classification table: blind QA review

Table: `table/tests-snapshot.json` (4,624 rows). I rebuilt it with `merge.py` keeping `_src`. The rebuild matches the snapshot row for row (0 differences), so the row ids below (`lane:line`, `body-*.jsonl:n`) are the lane files' own lines. Tree: `/Users/ramith/code/cep-s1-1c-13` at b5a40050. Everything was read-only. I ran no Go test; every claim below comes from reading the code. Scripts and working files are in `/private/tmp/claude-501/s/776616265418/scratchpad/s1-1c-13/qa/`.

Overall: no blocker. Where I checked the coupling (timing.json, nets.json, registry `-run`, driver constants, `test_load.py`, `regen.py`, law.json file paths), it is complete, and so are the G7 comment ids. The table is not yet build-ready for four reasons:
- One owner decision is missing from it: failure messages (TQ-1).
- 31 rows that body rows replace are still present and contradict them (TQ-2).
- Five live finding ids have no disposition (TQ-3).
- About a third of the body-change rows still carry unnamed or inferred plants (TQ-5).

## Should-fix

**TQ-1: decision 3 of the second batch (history ids in failure messages, fixed this sprint through `literals`) has no rows.** The table has only two `literals` rows (G2:67 for the self-run selector, G2:109 for the `cd:` prefix) and no row kind for failure-message strings. I scanned test string literals inside `t.Errorf`/`Fatalf`/`errors.New` for history ids and found about 47 genuine Go failure messages. Only three of them sit near any row. Examples:
- `internal/parser/breakit_s11c3_test.go`:45, 58, 76, 99, 112, 143, 160, 177, 192, 210, 226 ("BK-B1:" … "BK-L4:"). G4:278 renames the test at :192 but leaves its message "BK-L3: …".
- `internal/playback/s3_2b_2_recorder_test.go`:223, 229, 304, 415 ("(MUST 9/10)").
- `internal/playback/breakit_s3_2b_2_test.go`:58, 100, 105, 123, 147, 163, 295 ("MUST 14 / review F4", "owner D1", "QA G5").
- `expect_s3_3_2_test.go`:604, 607 ("(S3.3-1-2)"); `alloc_test.go`:149; `lifecycle_test.go`:281.
- `internal/runtime/fixround_test.go`:72; `close_deadline_internal_test.go`:67; `nosleep_test.go`:55; `s3_2b_2_recorder_test.go`:156.
- `internal/parser/keywords_test.go`:152; `fragment_test.go`:77.
- `internal/partition/breakit2_test.go`:127; `rule_test.go`:184, 411.
- `internal/playback/driver_test.go`:120; `s3_2b_2_errors_test.go`:128; `s3_2c_breakit_test.go`:92, 100, 115; `s3_2c_overflow_test.go`:90, 98, 116.
- `internal/expr/s3_2c_breakit_test.go`:122, 178; `internal/event/imports_test.go`:66.

The count is a lower bound: `redrain_test.go`:36 "(design v2 §2, owner F5)" did not match my pattern. Nothing at the combine catches these: §5.9 reports comments only. Fix: add a `literal` row kind (`file:line`, from, to, test id), filled lane by lane, so it becomes the maps' `literals` entries. Keep sprint ids that are test data out of it (naming rule 14; most of the roughly 200 Python hits are data).

**TQ-2: 31 lane rows that a body row "supersedes" are still in the table, and several contradict it.** `merge.py` drops a superseded row only when its id starts with `body-`. These pairs stay as contradictory instructions:
- G5:75 renames `TestStepContract_BatchInvariance` (K4 into walk_frequency_test.go), while body-G456.jsonl:36 (G8-132) removes it.
- G5:328 renames `TestFixRoundS3_2b_1` to one name, while body-G456.jsonl:30 (G3-236) splits it into two other names.
- G5:329 renames a test that body-G456.jsonl:32 (carried-G2-135) folds into `TestANegativeBoundIsEDUR003` as a subtest.
- G5:73 targets `walk_frequency_test.go`, while body-G456.jsonl:34 (G8-129) puts the merged test in `ttl_test.go`.
- G5:56 (`mapsEqual`), G5:218 (`indexByte`) and G4:356 (`vscTokens`) are "merge" rows; their body rows (G8-101, G3-127, G8-127) call the same change a body change.
- K2-del test rows still carry "inferred" twins beside their body rows: G1:78, G1:85, G2:88, G3:94, P2:65, P2:358 to P2:361, P4:71, P4:151.
- The remaining superseded rows are those of G3-5, G3-152, G4-145, G7-218, G8-89, G8-93, G8-94, G8-28, G8-25, and the merged in_scope, failed_lines, run_rows and run_row helpers (full list in my run).

G1:86 (`TestSendRowAllocationsAboveSend`) is labelled `K2-del` with `new_id` equal to its old id, but the test is not removed (G8-1 swaps in `fcPlan`). Check 3 of design §5.3 would then demand a `removed` entry that never comes.

Fix: make `merge.py` drop any row named in `supersedes`, whatever its id. Re-run it and confirm no test id has both a rename row and a removal or fold row. Relabel G1:85 and G1:86 as `changed`. Write every removed test's `new_id` as null; today the forms are "(removed)", None, "removed" and "-" (G1:78, G2:66, G3:84, P2:65).

**TQ-3: five live finding ids have no disposition, and two need a `gone:` disposition.** `merge.py`'s docstring says it checks that "every M4 id [is] covered", but the code does not. Missing:
- `fwd-G5-18-tests`: `test_escapes.Declarations`. The production rename landed: `escapes.py:252` is now `declared_param_names`.
- `fwd-G5-45-tests`: `test_allowlists.Fields` and the helper `fields` at :60. The production rename landed: `allowlists.py:206` is now `field_faults`.
- `fwd-G6-23-tests`: `TestNotBuiltIsUnsupported` (`expect_facade_s3_3_2_test.go:69`). `ErrUnsupported` landed (`deploy.go:71`). G4-149 covers only `TestBuildRefusesNotBuilt`.
- `fwd-G5-123-tests`: not landed (`expect.go:228` is still `value`). OPEN item 26 says forward it, but no row does.
- `fwd-G7-tests`: has no disposition row.
- `G3-26` and `fwd-known-issues` are "gone" and need `gone:` (design §5.2).
- `G3-61` and `G3-62` say "fixed by S1.1c-12", which names no row, so §5.2 check 1 would flag "which is no row".

Fix: add the dispositions. For the three whose production names landed, rename the tests here (test rows), or forward them with a reason. Make `merge.py` check M4 coverage as its docstring promises.

**TQ-4: one plant targets a line that does not exist.** body-G123.jsonl:34 (G8-149) plants `internal/playback/reader.go:485-486`, but `reader.go` has 261 lines; the cite comes from the test's stale doc comment. The check lives in `internal/playback/records.go:367-368` (`if present(eBatch) && vals[eBatch].Str == "" { return r.fault("an empty batch id") }`). Fix: retarget the plant there. The twin `TestReaderChecksAnEventsKeys/a present but empty batch` (`reader_refusals_internal_test.go:399`) does exist.

**TQ-5: 29 changed rows are still `open`, and about 17 name no production line or an inferred one.**
- The plant is only a package or an inferred site:
  - G8-1: two plants, "plan.Build's first error return" and "AppendEvent's first attribute write".
  - G8-174, G3-127, carried-G2-65, G8-merge-files_in_scope, G8-26.
- The plant is inferred:
  - G8-161 (third plant), G8-110, G8-127, G8-132 (both plants).
  - G8-177, G8-131, G8-96, G8-25.
  - failure_reasons, run_rows, commit_and_run.
- semantics-labels: 22 checks, no plant designed. OPEN item 58 rules review-only; the row still says `open`.

Several rows have fewer plants than assertions with no ruling given: G8-15 (7 assertions, 1 plant), G8-merge-failure_reasons (4 and 1), G8-61 (5 and 3), G8-70 (4 and 3), G8-38 (6 and 5), G8-90 (11 and 8), G8-95 (12 and 9), G8-97 (3 and 2), G8-60 (3 and 2), G8-26 (3 and 2), G4-189 (3 and 2), G8-1 (4 and 3). Rulings 53 and 58 explain some of these (fixture-only and toolchain assertions); the rest are unexplained (inferred).

G8-1's first plant is caught at the tests' earlier `fcDeploy`, not at the touched `Fatal` checks (the row says so). That proves the test goes red, not that the touched assertion does.

Fix: before G1, give every changed row one of three:
- a `file:line` plus find/replace text;
- an explicit "no plant" ruling (53, 58 or 45) per assertion;
- an `assertions` versus `plants` reconciliation.

Rows that cannot be named go to the dry run as a listed open item, not as a silent `open`.

**TQ-6: rows that contradict recorded owner decisions.**
- G3:33 `TestRatePurgeStartsFreshAnchor` stays in playback (`driver_outputs_test.go`) and is `open`; disposition G8-138 says "open". The second batch's answer 2 moves it to `internal/plan/body_test.go` beside its sibling, with `internal/clock` added to plan's `test_imports` (`tools/importcheck/rules.json`). Fix: make it a K5 row (new name, file, the rules.json coupling, rows_after: plan has race, no race-stress row) and set the disposition to fixed.
- G1:57 to G1:74 and G1:80 (15 tests moving to `conformance/`) still say "the move loses goleak and race-stress-root x20". G1:55 and G1:84 say "race-stress-root … widened to ./conformance/scenario". Decision 2 of the W0 table and settlement 4 replace both: a conformance goleak `TestMain`, plus new `race-stress-conformance` and `race-stress-scenario` rows, with `race-stress-root` unchanged. A builder following G1:55 or G1:84 would widen the root row and break `test_rows_go.py:268-287`. Fix: rewrite rows_after.
- P2:202 (`registry:pytests-runner.min_wants`, open) says the floor drops to 75. Answer 7 fixes the end floors at `pytests` 38, `pytests-runner` 78 and `pytests-bench` 31. Fix: align the row and close it.
- carried-G2-52 (P2:585 and body-P123b.jsonl:24) is still `open`, although OPEN item 51 recommends rejecting it. The carried-G2-111 body row's `open` still asks the coordinator to confirm the direction that answer 5 settled. Fix: close both.

**TQ-7: G8-6 moves one test and creates in-package copies.** G1:83 moves `TestInmemorySinkCopiesCanonical` to `io/inmemory`. G1:157 to G1:170 K5-copy 14 `fc*` helpers into `io/inmemory/facade_helpers_test.go`. Their own note says `fcCeiling` duplicates `imCeiling` (renamed `testCtx` by G1:179); `fcT0` and `fcRow` duplicate `t0` and `keyRow` as well. That creates copies within one package, which answer 11 says are merged, and adds a `facade` topic file to the word index for one test. OPEN item 23 already recommends keeping it in the root. Fix: keep it in the root (G8-6 rejected for its cost), or merge the copies, each with a plant.

**TQ-8: a stronger assertion added to a kept test is not its own changed entry.** body-G123b.jsonl:25 (G4-189) adds a new `Send`-after-first-`Drain` check to the kept `TestCvFailedRedrainKeepsTheInputEnded` (`redrain_test.go`, after :30, with later sends shifted to `rtAt(3)`). But the row's `ids` list only the removed test. Settlement 6 requires a "red after only" plant on the kept test's new assertion, as its own `changed` entry. Fix: split it into a K2-del entry (the removal) and a changed entry (`redrain_test.go`, red after only). The same split applies to G3-215's self-run check, which is already shaped right in body-G123.jsonl:9.

**TQ-9: commit order is implicit for one plant's after target.** G3-223's after target is `TestValidateAppRefusesEachMalformedRule/schema stream`. G2:88 instead names `…MalformedPart` (the G2:125 rename), and G4-210 (body-G123.jsonl:14) rewrites that same `schema stream` case into its own edit. Which test id the plant must be caught by depends on whether the removal lands before or after G2:125 and G4-210. Fix: name the order, or give the after target per commit.

## Later

- **TQ-10:** `tools/shape/shape_test.go:190` names "the parser's TestLoweringCodes", which G4:309 renames. No row lists that coupling. Add a comment row, or a coupled entry on G4:309.
- **TQ-11:** two lanes create the same new file, `gate/tests/__init__.py` (P2:201 and P4:213; ground rule 17: one owner per file). Keep one.
- **TQ-12:** the self-run plant on G3-215 (`internal/runtime/shard.go:59`, letting stream 7 through) is "inferred: the router panics". The dry run must show the child really exits non-zero, otherwise the existing assertion has no proven plant. Mark it inferred until then.

## Checked and found sound

- **G7.** Every one of the 170 G7 ids in test files has exactly one disposition. The 48 G7 ids without a row are all production files (`cep.go`, `Makefile`, `grammar.lark`, and so on), which I checked against g7.md's locations. No disposition conflicts (`merge.py`: 0 problems).
- **Coupling.** I grepped every renamed or moved test name (1,306 names) across `gate/**/*.json`, `tools/**`, `gate/**/*.py`, `.github` and `Makefile`. The only references no row lists are TQ-10's comment and name collisions (`TestImports` struct fields, same-named methods in other modules, nets.json `TestRunExitCodes`, whose test keeps its name).
  - Registry `-run` selectors: `TestBaseline` (G3:74), `TestTripwire` (G3:79), `TestDeterminismGolden` (G3:80). `TestCorpus` keeps its name.
  - timing.json and `test_load.py`: G3:84's removal, P2:165 and P2:286.
  - Driver constants: `test_tripwire_planted.py`:20, `test_determinism_macos_planted.py`:19-20.
  - `regen.py`:248.
  - law.json fragment paths: G4:283 and G4:288 (`gate/law.json`:205, 209 and 1920-1921).
  - `test_nets.py`:34 and :106: P3:129.
- **Nothing stops running.** Every Python module move lands inside some pytests row; only three P2 modules move from `pytests-runner` to `pytests`, matching answer 7. Every Go cross-package move keeps `unit` and `race`, except `conformance/scenario`, which the plan adds. The moves from playback to runtime trade `race-stress-playback` for `race-stress` (x20).
- **No collisions.** No new test id collides with an existing test in its package. The duplicated new ids are rename-then-body chains (G1:59 with body-G123.jsonl:1, G2:73 with body-G123b.jsonl:19, and so on).
- **Plants read against the code (20 rows).** The production line exists and the mutation reaches the named assertion before and after:
  - G3-5 (`cep.go:23`, `diagnostic.go:25`/:27).
  - G8-4: `runtime.go:24` (twin `fixround_s3_3_1_test.go:22`); `r.rt.Closed()` exists (`internal/runtime/requests.go:112`) with twins at `breakit_s3_3_1_test.go`:282 and :285; `deploy.go:24`.
  - G3-223 (`build.go:104`; twin case `build_validate_internal_test.go:61`).
  - G4-191 (`boundary.go:212`; twin :113).
  - G8-158 (`ingest.go:63`, `c.overrides++` at :60-62; `qeCheckFlags` wants 2).
  - G4-189 (`requests.go:46`/:51; `redrain_test.go:33`/:36).
  - G8-68 (`anchors.py:50`; twin `test_anchors.py:131`).
  - G8-46 (`sprintid.py:199`), G8-38 (`git.py:30`), G8-63 (`scheduler.py:348`).
  - G3-13 (`canary/sort.py:59`), G8-21 (`NEEDS_HISTORY`, `generate.py:77`).
  - G8-82 (`suppressions.py:224`), G8-74 (`teeth.py:440`), G8-61 (`aging.py:42`).
  - files_in_scope (`rows/aging.py:51`).
  - G8-90 (`install.py:377`/:382), G8-92 (`install.py:113`).
  - G3-168 (`driver.go:144-145`), G8-161 (`ingest.go:68-69`).

  An automated check placed 67 of the 79 backtick-form plants at their named lines; the rest were the multi-line cases I read by hand, and TQ-4.
- **Renamed tests' names (40 sampled: 26 Go, 14 Python) state what their assertions check.** Examples: G4:72, G2:116, G6:77, G1:64, G1:96, G5:200, G1:82, G5:80, G5:22, G5:262, G5:29, G5:85, G5:299, G3:4, G3:1, G5:121, G5:34, G6:63, G5:336, G3:2, P2:266, P2:331/10, P2:330/8, P2:329/6, P5:58, P1:63, P2:16, P2:220. Weak but acceptable:
  - P4:77: its `asserts` field only restates the name.
  - P2:264: the name leans on the function name `language_of`.
  - G2:116: the name keeps the half "every output delivered" but drops "nothing after the flush", although its single `n == 50` check asserts both.
