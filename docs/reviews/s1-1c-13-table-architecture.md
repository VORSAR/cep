# S1.1c-13 classification table: blind architecture review (pre-mortem stance)

Reviewed: table/tests-snapshot.json (4,624 rows, 187 word_index entries, 3 questions) and OPEN.md items 1-62, against naming.md rules 11-14, testing.md "Where a test lives", plan-check sections 0-4, the design's settlements and sections 2.4, 5.1, 5.3 and 5.8, the three 2026-12-04 S1.1c-13 decision sections, tools/importcheck/rules.json and gate/registry.json at b5a40050 (read-only worktree).
Row references: `rows[i]` is the 0-based index in the snapshot's `rows` list. The lane:line form is not used, because the snapshot does not carry lane line numbers.
Graph: the GitNexus index of the worktree path is 10 commits behind HEAD (only docs commits follow it). `context(TestRatePurgeStartsFreshAnchor)` confirms the test calls partition, `clock.WMAdvance`, `pbBuild` and `ldStr`, and no playback production code.
Memory: the Hindsight tools were not available in this session. No memory was used.

## Verdict

**Not ready for G1.** The table's coverage of existing files is sound: all 531 tracked `_test.go` and `test_*.py` files outside testdata have exactly one file row, with no duplicates. Test names are clean: none of the final test or helper names carries a history word, and all 115 history-prefixed helpers (bk, cv, q2, qe and similar) have a rename row. I checked every cross-package move I could find. None is refused by the import law once the planned law lines land.

Four problems stand in the way:
- Some rows contradict binding owner decisions.
- The proof the moves rely on would refuse every cross-package Go move as the design specifies it.
- Rows coupled to the coordinator's files sit in parallel lanes instead of the serial lanes W2s and W3s.
- The word index fails the name check it is meant to feed, so the check would be red at W3s.

Result: 3 blockers, 9 should-fix, 3 later.

## Findings

### TA-1 (blocker): rows contradict binding owner decisions
- `rows[475]` (G8-138): `TestRatePurgeStartsFreshAnchor` stays in playback (`driver_outputs_test.go`, K4, with an "open" note). The owner's second batch, answer 2, moves it to `internal/plan/body_test.go` as `TestAPurgeClearsTheRateLimitAnchor`, and adds `internal/clock` to plan's `test_imports`. Three related gaps:
  - `questions[0]` still asks the question the owner answered.
  - `questions[1]` (the proofs `test_row.py` question) was answered by answer 7, and the P1 and P4 rows already follow that answer. It should be removed too.
  - No row covers the copies the move needs (`pbBuild`, `ldStr`).
- `rows[54]` and `rows[83]` (the two scenario moves) give rows_after as "race-stress-root widened to ./conformance/scenario, answer 12". Settlement 4 and W0-table answer 2 replaced that widening with a new row, `race-stress-scenario`, and left `race-stress-root` unchanged.
- `rows[56]`, `rows[57]` and the other 12 root→conformance moves (`conformance/move`) record "harness: none … the move loses goleak and race-stress-root x20". That is the option the owner rejected in W0-table answer 2: `conformance/` gets a goleak `TestMain` and `race-stress-conformance` in the coordinator's first W1 commit.
- **Fix:** regenerate these rows from the decisions:
  - `rows[475]` becomes a K5 move from playback to plan, with helper-copy rows and a law row.
  - rows_after name `race-stress-scenario` and `race-stress-conformance`, with goleak present.
  - Remove `questions[0]` and `questions[1]`.

### TA-2 (blocker, inferred because K5 is not built yet; the design text is explicit): K5 as designed refuses every cross-package Go move in the table
- **Row ids:** design section 2.4.8 compares sorted lists of `row <id>` before and after a move, and any inequality exits 1. Settlement 4 made every x20 stress row cover one package. The ids therefore change on every move:
  - root → conformance: `race-stress-root` → `race-stress-conformance` (14 rows)
  - root → scenario: `race-stress-root` → `race-stress-scenario` (`rows[54]`, `rows[83]`)
  - root → io/inmemory: `race-stress-root` → `race-stress-inmemory` (`rows[82]`)
  - playback → runtime: `race-stress-playback` → `race-stress` (`rows[452]`-`rows[454]`, `rows[456]`, `rows[457]`, and the file row `rows[724]`)

  The registry confirms these ids. Case C10 ("TestMoveKeepingItsRowsIsEqual") still assumes the widened registry that settlement 4 dropped.
- **Harness:** section 2.4.7 refuses losing goleak, and its only allowance is for a stricter harness. Three moves go from playback (goleak plus `race-stress-playback`) to packages with no goleak `TestMain` and no x20 row:
  - `rows[455]` to `internal/validate/bounds_test.go`
  - `rows[501]` to `internal/event/schema_test.go`
  - the owner-settled plan move (TA-1)

  The table's own rows_after for `rows[455]` and `rows[501]` show the loss, but don't list it as one.
- **Fix:**
  - (a) Add `moves[].rows` to map v2: before-row → after-row pairs, validated like `qualifiers`. Each pair must use the same wrapper (`race.py`) and the same `--repeat`, and the after-row's scope must hold `to`. Add fixtures for both directions and a twin to C10.
  - (b) The three moves into packages with no goleak or x20 row need an owner decision, asked now. Options in order:
    - give validate, event and plan a goleak `TestMain` (import-law lines) plus x20 rows;
    - accept a listed loss for tests whose closure starts no goroutine (all three are single-goroutine checks), as a named K5 allowance;
    - keep them in playback against the level rule.

  Raise this before the dry run, not at it.

### TA-3 (blocker): the serial lanes are not routed, and exact floors set by parallel lanes cannot combine green
Plan section 4 gives W2s and W3s every row coupled to law.json, registry.json, timing.json, a driver constant, regen.py, suppressions.py, ruff.toml or pin_tests.json, and every move across packages or directories. In the table, only P1 (34 rows, `W3s/move-across-directories`) and the Python twins of Go renames (P3 `rows[2882]`, P5 `rows[3516]`-`rows[3531]`) carry W2s or W3s. No Go-lane row does.

Coupled rows that sit in lane-local groups:
- G3: `playback/coupled`, 23 rows (timing.json plus P3's `gate/bench/tests/test_load.py`; e.g. `rows[458]`, `rows[523]`, `rows[526]`).
- G4: `rows[1076]` and `rows[1081]` (law.json:205, :1920).
- G5:
  - `rows[1456]`, `rows[1457]` (law.json:1896)
  - `rows[1580]` (fragments.json)
- G2:
  - `rows[220]`, `rows[289]`
  - `rows[258]` is in `runtime/rename`, while its twin P3 `rows[2882]` says `W2s/runtime-rename`. The two rows disagree on the commit group for the same change.
- G6: `rows[1803]`-`rows[1806]` (P2's `test_breakit_s11c2.py`).
- P2: `rows[2487]` touches registry:188, law:408, suppressions.py:43, ruff.toml:14 and P1's `test_rows_py.py:831`.
- P4:
  - `rows[3113]` touches registry:189, law:409, suppressions.py:45, ruff.toml:16.
  - `rows[3128]` touches the pytests `min_wants`.

Moves across directories that run in parallel lanes: P2 `gate/tests/py-move` (32 tests), and P4's `tests/move`, `proofs/move`, `ci/move` and canary → toolchain moves. P2 (`rows[2499]`) and P4 (`rows[3155]`) both create `gate/tests/__init__.py`, and P4's move only works after P2's commit: an ordering dependency inside a parallel wave.

Settlement 8 and second-batch answer 1 set exact floors in the same commit as each move. Exact floors set by parallel lanes do not commute: each lane counts from its own base, so the combined head is red. That breaks "every commit stays green".

**Fix:** give every coupled row and every cross-package or cross-directory move an explicit lane (W2s or W3s) and an order, as P1 already does. Make one row own `gate/tests/__init__.py`. Have the ledger refuse a parallel-lane commit that touches a coordinator file.

### TA-4 (should-fix): the table does not match the sidecar schema (design 5.1), so `parse_sidecar` and checks 3 and 8 will refuse or misjudge it
- No row carries `wave` or `pr`, although section 5.1 requires both on every row except disposition.
- New and removed files are written in many different ways:
  - Placeholder old paths for new files: "(new)" (11 rows), None (16), "-" (2).
  - Old path set to the new path for G4's 15 new files (`rows[899]`-`rows[1049]`).
  - New paths "(deleted)", "internal/playback/split" (`rows[757]`), pipe-joined (`rows[2786]`) and "+"-joined (`rows[3134]`).
  - A split-away file keeps `new_path == old_path` in G4, G6 and P1 (`rows[868]`, `rows[1040]`, `rows[1733]`, `rows[1754]`). Check 8 would read those files as still in the tree.
- Values outside the enumerations:
  - level: mixed ×4, proof-driver ×71, support ×28, fixture ×4, none ×2
  - proof: `K4p+K3` ×12, `plant` ×1
- Removals are written three ways:
  - 9 as `changed` with empty `new_ids` (`rows[3627]`, `[3634]`, `[3637]`, `[3653]`, `[3658]`, `[3659]`, `[3660]`, `[3736]`, `[3737]`);
  - 15 as K2-del test rows;
  - one with `new_id: "removed"` (`rows[526]`).

  Owner answer 5 calls the carried-G2-111 removal (`rows[3660]`) K2-del, but the table writes it as `changed`. Check 3 separates `removed` from `changed`.
- **Fix:** one writer that normalises every form:
  - new file → `old_path: null`
  - removed file → `new_path: null` plus `split_to`
  - removal → test row with `new_id: null` and `proof: K2-del`
  - widen or map the enumerations; derive `wave` and `pr` from the lane and the serial routing

  Then run `parse_sidecar` and check 8's pure functions on the snapshot before G1.

### TA-5 (should-fix): file-row coverage outside the 531
Check 8 (design 5.8) counts `support.py` and `support_<topic>.py` as test files.
- Four tracked support modules have no file row: gate/bench/tests/support.py, gate/canary/tests/support.py, gate/coverage/tests/support.py and gate/toolchain/tests/support.py.
- New destination files with no file row:
  - `io/inmemory/facade_helpers_test.go` (`rows[156]`-`rows[169]`)
  - `internal/plan/body_helpers_test.go` (`rows[1433]`-`rows[1436]`)
  - `gate/runner/tests/support_rows.py`, `support_vulns.py` (S4)
  - `gate/runner/tests/test_rows.py` (`rows[2185]`), `test_rows_pyfloor.py` (`rows[2186]`…)
  - `gate/bench/tests/test_rename_pairing.py` (`rows[2863]`)
  - `test_rename_scopes.py` (appears only inside the pipe-joined `rows[2786]`)

**Fix:** add one file row each. Generate file rows from the union of every destination path, so none can be missed.

### TA-6 (should-fix): the word index is neither complete nor minimal for check 8, and its form differs from the sidecar's `topics`
I ran section 5.8's naming rule over every destination path.
- **About 55 names fail:**
  - Python:
    - 16 `test_rows_*.py`: `rows/X.py` is a subpackage module, which the Python form does not map.
    - `test_mutate_{inputs,modes,runs,subtests}`, `test_rename_glob_{cover,scan,strings}`, `test_renamecheck_{cli,compare,design}`.
    - `hooks/test_hooks`, `coverage/test_row` and `test_fixtures`, `proofs/test_world`, `runner/test_support`.
    - The toolchain splits (`test_tree_digest`, `test_parity_handoff`, …).
  - Go:
    - names with two suffixes: `*_bench_internal`, `*_helpers_internal` (runtime and playback);
    - `facade_helpers` (io/inmemory), `registry_model` and `walk_property` (clock), `tripwire` (playback), `fragment` (parser), `static` (validate).
- **17 rows claim a topic the index never lists:** e.g. "word index: world" (`rows[3154]`), smells_findings (`rows[2029]`), race_timeout (`rows[2032]`), fixtures (`rows[3149]`).
- **39 entries are redundant**, because X.go or the X_<word> form already passes: decode_*, object_*, rfc3339_*, scanner_*, recorder_*, lifecycle_*, drain_holds, others_shared, and the Python X_<word> ones.
- **Topics are global:** the sidecar's `topics` are bare words, so the table's `dir` and `files` fields are decorative. Broad words such as check, set, range, order, program, live and harness license any directory. Five names pass only because another directory lists the word: playback's corpus_helpers, determinism and recording_stamps; validate's corpus; and rows_go, whose `dir` is None.
- **Fix:**
  - Generate the index by running the 5.8 pure function over the planned final tree.
  - Add rule forms rather than list entries:
    - Go `_internal` / `_bench` suffixes, including combined;
    - Python `test_<sub>_<mod>.py` → `<pkg>/<sub>/<mod>.py`;
    - `test_support.py` for a tests-directory `support.py`.
  - Drop the redundant entries, so the owner approves roughly 60 real topics at G1.
  - Either add `dir` to the sidecar's `topics` and scope check 8 by directory, or record that topics are global on purpose.

### TA-7 (should-fix): history names in disguise
- The index itself is mostly real topics. othersfix and design_others are split away (`rows[1754]`, `rows[1733]`), and `others` is a production file (`tools/astequal/others.go`), so `others_shared` is acceptable, though redundant.
- What remains:
  - `gate/bench/tests/test_renamecheck_design.py` stays as is (`rows[2781]`, proof none). "design" is the S1.1c-12 design note, and the name also fails check 8.
  - P3's note `rows[2939]` leaves class names built on rule letters (RuleJTwinsTest, RuleNWiredTest…) as an open row.
- **Fix:** rename `test_renamecheck_design.py` for what it tests, renamecheck's moved-module strings (a topic, or fold it into `test_renamecheck.py`). Decide the rule-letter names at G1: keep them if the production code names rules J, N and T; otherwise rename them for the behaviour.

### TA-8 (should-fix): G1's moves create 55 new cross-package helper copies, 14 of them for one test and near-copies inside io/inmemory
- The copies: 21 into conformance/expect_helpers_test.go, 20 into conformance/scenario/helpers_test.go and 14 into io/inmemory/facade_helpers_test.go (`rows[117]`-`rows[169]`).
- Decision 11 kept existing copies; it does not ask for new ones.
- In io/inmemory the 14 fc* copies, all for `rows[82]` (G8-6), sit beside the package's own helpers that do the same jobs. That makes near-copies inside one package, which decision 11 says to merge:

  | io/inmemory's own helper (after rename) | fc* copy |
  |---|---|
  | imT0 → t0 | fcT0 |
  | imCeiling → testCtx | fcCeiling |
  | imRow → keyRow | fcRow |
  | imSrc → forwardProgram | fcFwdSrc |
  | imApp → deployForward | fcDeploy |

- **Fix:** take OPEN 23's alternative. Write `rows[82]` as a `changed` row on io/inmemory's own helpers, with a plant on sink.go's Canonical copy (the level rule and decision 4 place it in io/inmemory). Or keep it in the root with the cost as the reason. Either way, no facade_helpers_test.go.

### TA-9 (should-fix): K5 closure gaps and an open level contradiction
- **Missing copies:** `rows[724]` says the race test needs `ldT0` and `ldStr`, and the source uses them at breakit_s3_2b_1_race_test.go:53, :71, :73, :83 and :87. Yet no helper row copies either into runtime, and `rtSec`, named in `rows[552]`'s note, has no row either. The rows that do exist are `rows[551]` (ldRFC) and `rows[552]` (ldMin).
- **Open level question:** `rows[758]` keeps `s3_2b_2_errors_test.go` in playback as `live_error_semantics_test.go`, while its own `why` says the subject is runtime's `SendPayload`. `questions[2]` is still open.
  - Inferred: the move depends on whether the closure of the q2* helpers reaches playback. helpers_s3_2b_2_test.go calls `playback.AppendEvent` and `playback.NewDriverWithOutputs`; `q2Start` itself uses only runtime.
- **Fix:**
  - Add the missing copy rows.
  - Answer `questions[2]` before G1, with the closure listed.

### TA-10 (should-fix): the PR split
- **Moves into PR 3's packages from a PR 2 lane:** G3 moves tests into internal/event (`rows[501]`) and internal/validate (`rows[455]`), and the owner-settled plan move does the same.
- **Two writers on one file in one wave:** G4 edits `internal/event/schema_test.go` in 30 rows of the same parallel wave as G3's move into it.
- **Fix:** land these three moves in PR 3's W2s, in PR 3a for validate and plan and 3b for event if the cut happens. They stack correctly on PR 2.
- G1's conformance moves only create new files, so they are fine in PR 2's W2s.
- **No commit plan with counts** (inferred): PR 3 ≈ 55 groups, plus comment, literal, re-anchor and law commits, comes to about 75-85, near the cut line. PR 4 ≈ 65 groups, plus comment, S4, floor and row turn-on commits, likely passes 85. Answer 4 only allows cutting PR 3.
- **Fix:** produce counts per PR before G1, and ask the owner about PR 4 now if it passes 85.

### TA-11 (should-fix): the law commits the moves depend on are not in the table
None of these is a row, and none has an order relative to the moves that need it:
- runtime's `test_imports` (parser, validate, plan; answer 9) must come before G3's `runtime/move`;
- plan + clock (second batch, answer 2);
- conformance's goleak `test_external` entry and its `TestMain`, plus `race-stress-conformance` and `race-stress-scenario` (W0-table answer 2, settlement 4);
- the scenario package's `imports` entry (OPEN 31);
- the `fragments` code list (OPEN 17).

**Fix:** add coordinator rows with "before" edges to the commit groups that need them.

### TA-12 (should-fix): the history-comment scope is not in the table
W0-table answer 3 has every history id in test comments fixed, lane by lane. The table holds 536 comment rows against the roughly 845 estimated. P3's 116 are only a note (`rows[2940]`) pointing at a scratchpad file (/private/tmp/claude-501/s/776616265418/scratchpad/s1-1c-13/table/p3_hist.txt). That file will not reach the sidecar or the repo.

**Fix:** turn them into comment rows, per file with a line list if needed. Treat the combine scan (section 5.9) as the safety net, not the plan.

### TA-13 (later): label edits and the Go comments that quote them
The test_semantics.py label edits (W3s, PR 4) are quoted in G5's Go comments (`rows[3540]`, `rows[3546]`, `rows[3553]`: internal/clock/harness_test.go:169, :210, :306 and internal/plan/body_test.go:238). Those comment edits must land in the W3s label commit, not in G5's PR 3, or the comments will quote labels that do not exist yet.

### TA-14 (later): small inconsistencies
- The same concept is spelled `hotpath` (runtime) and `hot_path` (playback).
- `rows[2753]` is in lane P2 while its `owner_lane` is TP (a W1 production edit).

### TA-15 (later): commit-group names have no canonical form
Examples: `runtime/move` beside `internal/runtime/body-…`, `event/move` beside `internal/event/move`, and the values `none`, `W2s` and `W3s`. The ledger's commit kinds and check 3 need one form.

## Pre-mortem (it is two weeks later and the sprint failed; why)
1. **The dry run refuses about 26 Go moves** (TA-2). K5's row-id compare meets the one-package stress rows. The fix is a mid-wave K5 change (a scope change under ground rule 7), and W2s stalls. Mitigation: settle `moves[].rows` and the three goleak-losing moves now.
2. **The W3 combine is red** (TA-3). P2 and P4 each set exact pytests floors and edit registry, law, suppressions and ruff from their own base. The coordinator hand-merges, and "every commit green" can no longer be proven. Mitigation: route those rows through W3s.
3. **The naming check is red at the end** (TA-6). W3s turns on `test_every_test_file_is_named_for_a_module_or_a_listed_topic` and it fails on about 55 names. Under time pressure the index gets stuffed with file names, and history names come back as "topics". Mitigation: generate the index from the check now, and add the rule forms.
4. **Stale rows undo owner decisions** (TA-1). Lanes run the rows as written: the rate-limit test stays in playback, and conformance "loses goleak" as if accepted. Reviewers catch it at PR review, and the work is redone. Mitigation: regenerate the stale rows before G1.
5. **PR 4 passes 85 commits mid-wave** (TA-10). No cut is authorised for it, so the owner is asked during W3. Mitigation: produce the commit plan with counts now.
