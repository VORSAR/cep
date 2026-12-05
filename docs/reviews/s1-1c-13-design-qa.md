# S1.1c-13 design note: blind QA review

Reviewed: `docs/sprints/s1-1c-13-design.md` at edcbf56d (1,507 lines), with its settlements taking precedence. I checked it against the plan check v2 (§5 D4–D15, §6, §12), the decisions "S1.1c-13's plan check", "S1.1c-13's W0 table" and decision 4 of "S1.1c-7's plan check", S1.1c-12's design note and `testing.md`. The code was read only: `tools/astequal`, `gate/bench/*`, `gate/runner/*`, `gate/registry.json` and `gate/law.json`. No architecture review was read. GitNexus was not needed: every code claim below was checked with `git grep` or a direct read, as noted in each finding.

**Verdict:** the note is not ready for G1. It has 4 blockers, 13 should-fix findings and 4 later findings. Most of the counter-examples in §6 have a named test with its green twin. The weak point is the main proof of exit criterion 4, in two places:
- **Moves.** As specified, K5 cannot pass on the sprint's own planned moves (DQ-1, DQ-5).
- **Body changes.** The body-change plant proof does not say how a plant is counted, which test it must hit, or where it may be planted. Its rule about references is satisfied whenever a declaration has none, so a careless or hostile lane can weaken a test while every proof stays green (DQ-2, DQ-3, DQ-4).

## Claims I checked myself

| Claim in the note | Result | How |
|---|---|---|
| `breakit_test.go:89` is the only `-test.run=` literal in Go (§2.3) | holds | `git grep '"-test\.run\|"-run' -- '*.go'`: one test hit; the other hit is `tools/astequal/renames.go:360`, which is production code |
| CPython calls `addSubTest` for a passing subtest, with outcome None (§4.3) | holds | ran a probe under python3.15 3.15.2: `(i=0)`, `(i=1)` and `[m]` were all recorded with outcome None |
| The canonical form drops every comment except `//go:` directives (§2.3, §2.9) | holds, with one detail missing | `canon.go:179-189`, `:221-233`: example `// Output:` comments are also kept (`exampleOutputs`); `//nolint` and `//line` are dropped (DQ-8) |
| The root harness is plain `goleak.VerifyTestMain(m)` (§2.4.10) | holds | `main_test.go`. There is no `init`, `var _` or `flag.*` in root test files. playback and parser do have package-level flags (DQ-5) |
| The rows of a move from the root to the scenario package are equal (§2.4.10) | **contradicted** | under settlement 4 the after side runs `race-stress-scenario` and the before side `race-stress-root`. The nightly stress rows are one per package (`race-stress` runtime, `race-stress-playback`, `race-stress-root`, …), and the event package's plain race row is `race-event` (DQ-1) |
| `pytests.py:30` refuses `support_<topic>.py` (§6.5) | not re-checked | — |
| testlist lists Python under `gate/**/test_*.py` only | holds, and it matters | `gate/bench/testlist.py:7`. `docs/language/checks/test_semantics.py` is the one tracked test module outside that pattern (DQ-10) |

## Blockers

### DQ-1 (blocker): K5's rows check compares row ids, so every planned move across packages fails, and the worked example contradicts settlement 4
**Where:** §2.4.8 (`row <id>` items: "R(before, from, N) and R(after, to, N) compared… unequal → 1"); §2.4.10's worked case; settlement 4; plan D5 (3), "equal or listed".

**Evidence:**
- `gate/registry.json` has one `--repeat=20` row per package: `race-stress` (`./internal/runtime`), `race-stress-playback`, `race-stress-root`, `race-stress-inmemory`, `race-stress-partition`. It also has a separate plain race row for `./internal/event` (`race-event`).
- So every move that answer 9 plans (playback → runtime) prints `before [... row race-stress-playback ...]; after [... row race-stress ...]` and exits 1.
- Under settlement 4, every root → `conformance/scenario` move gives `race-stress-root` before and `race-stress-scenario` after, and every root → `conformance` move gives `race-stress-conformance` after. Both exit 1.
- The worked case of §2.4.10 ("`row race-stress-root` on both sides (§7.3 widens it)") is the very reading that settlement 4 overrides.
- C9 and C10 build their own fixture registries, so they pass while the real moves fail.
- The plan's "or listed" has no form in the map: no key lets a lane list a row difference. A lane blocked here can only edit the registry inside a move commit, which mixes a law change into a move.

**Fix:**
- Compare row kinds, not row ids:
  - `race` with no `--repeat`;
  - `race --repeat=<n>`, with the `--timeout`/`timeout_s` budget judged separately against the timing rule;
  - `unit`;
  - `gotest -run <first element>`, by id, because those rows select by name and are coupled rows.
- Rewrite §2.4.10 under settlement 4.
- Add C28 `TestMoveBetweenTwoPackagesEachWithItsOwnRepeatRowIsEqual`: a fixture registry with `race-stress-a` (`./a`) and `race-stress-b` (`./b`), a test moved from a to b, expected exit 0. Its twin is C9 (b has no `--repeat` row, expected exit 1).
- Add C29: b's `--repeat=5` against a's `--repeat=20`, expected exit 1.

### DQ-2 (blocker): the plant proof for body changes (`changed`) cannot be run or judged as written
**Where:** settlement 6; §1.2 (`changed[].proof`); §2.3 "the test itself"; §2.6 `changed` item 4; §5.4 "Plants of a changed entry"; §8 J2; open points A7 and B-5. The binding decision is W0 table decision 1: "one plant per assertion it touches, red against the test before and against the changed test after".

There are five gaps. Each lets every proof stay green while a test is weakened, or makes the proof impossible to run.
1. **No marker for an added assertion.** The plant file schema in §5.4 requires a `before` target, and the ledger catches a plant "at the parent by the old test and at the commit by the new one". Settlement 6 says that a plant for an added assertion is judged after only, but no field tells the ledger which plants those are. J2's plant (`^TestNoSuchTest$`) is therefore a finding under §5.4 as written. Without a check, a lane can also label a weakened assertion as "added" and skip the before-side check.
2. **No count of the touched assertions for `changed`.** §5.4 counts plants against assertions for `removed` only (`<n> plants for <m> assertions`). For `changed`, the only finding is "no plant". A split of a test with 10 assertions that drops 3 of them, with one plant caught at both sides, passes. "Dropped cases", one of the owner's own examples, is exactly this shape.
3. **The targets are not checked against the entry.** §5.4 describes `before` as the old id and `after` as the new id, but no finding refuses a plant whose `after` target is some other test. The changed test can then be weakened while an unrelated test catches the plant.
4. **No control run.** `gate/bench/nets.py:256-296` judges every plant against a control: the target must be green without the plant, and "invalid" covers a build failure, a skip or no run. §5.4 has no control. §4.3 also says "a changed test is not run (its plants prove it)", so the new test is never shown to be green before its plant turns it red. "Red" can then mean "red anyway".
5. **Plants may edit test files.** `mutate.py` refuses only files that the test build does not compile (`mutate.py:56-60`, `:873-890`). `_test.go` files are compiled, so a plant like `find: "func helper(t *testing.T) {"` / `replace: "...{ t.FailNow()"` is "caught" at both sides by any test that uses the helper. It is red for the wrong reason. J2's plant does edit the test file, so the design does need an exception, but only for that case.

**Fix:**
1. The plant file gains `"assertion": "<file>:<line>"`, the before-side assertion statement it targets, and an optional `"added": true` with no `before`.
2. The ledger computes the touched assertions: `t.Error*`/`Fatal*`/`Fail*` and `self.assert*`/`fail` call statements of the before body whose canonical text is absent from every listed after body.
3. It requires each touched assertion to be named by a plant with `before`.
4. It allows `added` plants only for assertion statements absent before and present after, and requires them not caught at the parent.
5. It refuses a plant whose `before`/`after` targets are not the entry's old id and new ids.
6. It runs a control per target and revision, as `nets.judge` does.
7. It refuses a plant `file` that is a `_test.go` file or a test or support module, unless the plant is `added` and its assertion is in that file (J2's shape).

Named tests in `test_testledger.py`:
- `test_changed_split_dropping_an_assertion_without_its_plant_is_named` (1)
- `test_changed_plant_targeting_another_test_after_is_named` (1)
- `test_changed_plant_whose_target_is_red_without_it_is_named` (1)
- `test_plant_in_a_test_file_is_refused` (2)
- `test_added_plant_caught_before_is_named` (1)
- `test_added_plant_red_after_only_passes` (0, J2's twin)

### DQ-3 (blocker): the reference rule for removals and body changes is satisfied by declarations nobody references, so a harness change rides along
**Where:** §2.6 `changed` item 3 ("accepted only when every reference to it at both sides lies inside listed tests"); §2.6 `removed` item 3 ("accepted only when, at the before side, every reference to it lies inside removed declarations").

**Evidence:** a declaration with no references passes both rules:
- `func init()` in a `_test.go` file;
- a blank `var _ = f()` (run for its effect);
- a `flag.*` registration;
- a method of a test fake that the engine calls only through an interface.

The last case is real: `fcFuncSink.Write` (`helpers_test.go:240`) is never called directly from a test file (the `git grep` for `fcFuncSink).Write(` finds nothing), because the engine calls it through `cepio`'s sink interface. Under go/types, `Info.Uses` records the interface method, not the concrete one (this follows from how go/types works; I did not run it). So:
- A body-change commit can make `fcFuncSink.Write` drop events, and every unlisted root test that uses the sink silently checks less.
- A removal commit can delete an `init` or a blank var that set up the binary.

§2.4.7's harness check, the one place that compares `init` and blank vars, runs only for moves.

**Fix:**
- In `changed` and `removed` commits, refuse with exit 2 any differing, added or absent `init`, blank `var _`, package-level `flag.*` or `TestMain`.
- Count a method's references as its receiver type's references (any use of the type, a conversion or a composite literal), so `fcFuncSink.Write` is "used by" every test that builds an `fcFuncSink`.
- Run §2.4.7's H(d) equality on both sides of every `changed` and `removed` commit.
- Tests:
  - F9 `TestBodyChangeEditingAnInterfaceCalledFakeMethodDiffers`: the listed test is `TestA`, the commit edits `fake.Write`, unlisted `TestB` builds a `fake`; expected exit 1, naming `TestB`.
  - F10 `TestBodyChangeAddingAnInitIsRefused`: expected exit 2.
  - E12 `TestRemovalDroppingAnInitIsRefused`: expected exit 2.
  - E13 `TestRemovalDroppingABlankVarIsRefused`: expected exit 2.

### DQ-4 (blocker): `changed` ids are taken out of every coarse-id, selector and net check, so a split test leaves its stress, net and selector entries behind (RQ-1 reopened for splits)
**Where:**
- §4.4: "its after set must equal the before set mapped…, minus `removed` ids and `changed` ids".
- §4.2: `compare_ids` "drops every id in `changed` from both sides".
- §2.8 item 1: pairs come only from `go` renames, `moves` and `literals`.
- §5.6: spellings only for "renamed, moved or removed".

**Evidence:** `gate/timing.json` holds 28 Go entries by `{pkg, test}`, for example `internal/playback.TestLiveEqualsReplay`. Take a split that keeps the old id as one half (`TestA` keeps one assertion, `TestA2` takes the rest, both listed in `changed`):
- It passes §4.4: both sets are empty after the subtraction.
- `load` stays green: `TestA` still selects a test.
- `TestA2` never runs under stress. This is the silent loss that the plan check's blocker RQ-1 was about.

A net naming a split or removed test has no pair to re-anchor to, so §2.8 item 2 refuses every re-anchor. That makes the planned work impossible to finish (it fails loudly; it does not slip through). A `-run ^TestA$` in the registry or a driver is never spelled by §5.6.

**Fix:**
- `changed` entries for a split or merge name their successors: `"into": [<new ids>]`, checked against the entries of the same map.
- `id_map_of` maps old → {successors}.
- §4.4 requires the after timing entries to select every successor.
- §2.8's pairs include old → each successor, and a re-anchored net must still be caught by its new target; the nightly nets job judges that.
- §5.6 spells a changed old id that is absent after.
- Tests:
  - `test_split_of_a_timed_test_keeping_its_old_id_is_named` (1)
  - `test_split_with_every_successor_timed_passes` (0)
  - G6 `TestReanchorOntoASplitSuccessorIsEqual` (0)
  - G7 `TestReanchorOntoATestOutsideTheSplitIsRefused` (2)
  - `test_registry_run_pattern_naming_a_split_old_id_is_named` (1)

## Should-fix

### DQ-5 (should-fix): the harness compares flags that the moved code never reads, so every planned playback → runtime move fails
**Where:** §2.4.7, check 1 ("H(`from`, before) without the moved declarations' own flags = H(`to`, after)").

**Evidence:** `internal/playback/baseline_test.go:52` declares `var baselineWrite = flag.String("baseline-write", …)` and `s3_2b_2_corpus_test.go:283` declares `var update = flag.Bool("update", …)`. Neither file moves (answer 9 moves only the three files that test runtime). runtime has neither flag, so check 1 prints `flags: before [baseline-write=…, update=false]; after []` and exits 1 on every move. Parser's `golden_test.go:15` `update` flag has the same effect on any move out of parser. `TestMain`, `init` and blank vars run for every test in the binary; a flag matters only to the code that reads it.

**Fix:** compare `flags` restricted to the flags that the moved and copied declarations reference, directly or through κ, and keep `testmain`, `init` and `blank vars` whole.
- C30 `TestMoveOutOfABinaryWithAnUnreadFlagIsEqual` (0).
- C31 `TestMoveOfATestReadingAFlagTheDestinationLacksDiffers` (1).

### DQ-6 (should-fix): removing a Python test or inherited run has no compare rule, and the only four inherited runs cannot be proven
**Where:** §3.1 (renamecheck gains path, move and `changed` rules only); §3.3 ("A borrower … subclasses `S:C` after and loses those inherited ids: each is a `removed` entry"); §1.3 rule 19; §1.2's `removed` example `…test_vulns_row.Exempt.test_a_scan`.

**Evidence:**
- renamecheck has no rule for `removed`: a deleted method, or a changed class base, reads as an ordinary difference (exit 1).
- `Exempt(Scan)` and `UnreadableCopyFile(Scan)` (plan §0 item 9) borrow `Scan` from their own module. Dropping the inherited runs needs a test-free base and a changed class base inside one module, and no map kind carries that.
- The base-split form (§3.3) is a `moves` copy into a support module. The lost inherited ids then need `removed` entries, and rule 19 refuses `moves` and `removed` together in one map.

**Fix:**
- Specify `removed` in renamecheck: listed methods are absent after; for `inherited-run`, the class's base list may change only to a test-free base proven by a move or split in an earlier commit; everything else must be equal.
- Allow the split commit's map to carry the `removed` inherited-run entries it causes, as one kind: "split".
- Tests:
  - `test_inherited_run_removed_by_rebasing_on_a_split_base_is_equal` (0)
  - `test_rebase_dropping_an_own_test_is_unequal` (1)
  - `test_inherited_runs_lost_without_removed_entries_are_named` (1)

### DQ-7 (should-fix): the narrowed `checked` rule has no rule or fixture on the Go side, and applied to every schema it breaks S1.1c-12's committed maps
**Where:** §5.7 ("Both loaders apply it as §1.3's rule 11 (half A writes the rule …)"); §8.4's `invalid/checked-live-doc.json`. §1.3 amends rules 2, 4, 5, 6 and 12 only, and §1.4 lists no `checked-live-doc` fixture (`grep` finds it only at :1420).

**Evidence:** the committed `docs/sprints/s1-1c-12-renames/*.json` maps list as `checked` live files under §5.7's definition, among them `README.md`, `docs/development/testing.md`, `naming.md` (five times), `ARCHITECTURE.md`, `docs/language/*.md` and `.claude/agents/*.md`. These maps are loaded by `TestRenameMapCommittedMapsLoad` (`rmap_test.go:205`) and `test_committed_maps_load` (`test_renamecheck.py:155`). If the rule is applied to every schema, both tests turn red. §6's history-set counter-example 2 therefore has no test on the Go side.

**Fix:**
- Add rule 11 to §1.3, for schema 2 only.
- Add the fixtures `invalid/checked-live-doc.json` (`checked[0]: docs/development/testing.md is live; fix the leftover or keep it`) and `valid/v1-checked-live-doc-still-loads.json`.
- Name the test of the Go twin.

### DQ-8 (should-fix): the Go comment-only proof drops `//nolint`, while Python's keeps `noqa`; history-id fixes collide with the suppression grammar
**Where:** §2.9; §5.5 ("whether a directive comment (`//go:`, `//nolint`, `//line`) counts as code is that mode's rule"); §5.9.

**Evidence:**
- `canon.go:221-233` keeps only `//go:` comments, so a comment commit, or a comment inside any proven commit, can add `//nolint:<linter>` to a test file and the proof stays equal. Python's twin holds `noqa`, `type:` and the other directive comments equal (`renamecheck.py:362`).
- 16 Go test files carry `//nolint:… // PERMANENT reason=… ref=… sprint=S1.1c-5`, for example `internal/runtime/breakit_test.go:80`, `:90` and `breakit_s3_3_1_test.go:516`.
- §5.9's sprint-id regular expression lists every one of them as a history id to fix. Removing `sprint=` breaks the suppressions grammar (`gate/runner/rows/suppressions.py:1-10`).
- Whether a new, well-formed `//nolint` is caught by the suppressions row is my reading (not proven).

**Fix:**
- The comment-only check, and every compare, holds the ordered list of `//nolint`, `//line`, `//export` and `// +build` comments equal per file, as Python's `_directive_comments` does.
- §5.9 skips the suppression grammar's `ref=`/`sprint=` fields in Go and in `# noqa`/`# fmt: skip` lines, and the table records them as data that stays.
- Tests: H4 `TestNolintAddedInACommentCommitDiffers` (1); `test_comment_ids_skip_the_suppression_grammar` (0 hits on a fixture line).

### DQ-9 (should-fix): subtest names built in another declaration or another file are not seen
**Where:** §4.3 ("every test declared in a `_test.go` or `test_*.py` file the commit changes"); §2.3 K3s (the literal's test id is "the function the literal lies in, whatever its kind"); §5.3's subtest check (the `test` key equal to the row's test id).

**Evidence:**
- A `t.Run("decode", …)` inside a helper in `helpers_test.go`, or a table entry `{name: "x"}` in a package-level `var` used by a test in another file: the changed file declares no test, so no test runs and the multiset is never compared.
- The K3s `test` key of such a literal names a helper or var, not a test, so §5.3 cannot match it to a subtest row.
- Python's equivalent is a `subTest` loop in a support-module base class.
- The cross-file use exists today: `FragmentValidatorCases` is declared in `fragment_test.go:1059` and used by `fragment_fixes_test.go:82`.

**Fix:**
- Run every test of each Go package that has a changed `_test.go` file, and every test module that imports a changed support module. The root takes about a minute.
- A K3s `test` key names the test or tests that run the literal: every test reaching its declaration.
- Tests:
  - `test_subtest_literal_renamed_in_a_helper_file_is_seen` (1 when unmapped, 0 when mapped)
  - `test_subtest_loop_in_a_support_base_renamed_is_seen` (1)

### DQ-10 (should-fix): the comparer and D13 do not see `docs/language/checks/test_semantics.py`
**Where:** §4 and §5.8; plan §4 W3s owns this file; D8's scope includes `docs/language/checks/*.py`.

**Evidence:** `testlist.py:7` lists only "every tracked gate/**/test_*.py". `git ls-files '*test_*.py' | grep -v ^gate/` returns exactly `docs/language/checks/test_semantics.py`. A renamed or deleted test there is neither a `-` nor a `+`, and "every test id at the head is the table's" cannot see it either.

**Fix:** widen the Python listing to `:(glob)**/test_*.py` outside `testdata/` (or add the semantics directory explicitly), with `test_a_test_removed_from_the_semantics_checks_is_named` (1).

### DQ-11 (should-fix): the ledger's commit kinds disagree with the note's own commits
**Where:** §5.4's kinds table; §2.8; §6's W3s registration; §8.4's `test_nets_reanchor_commit_is_its_own_kind`.

**Evidence:**
- **Re-anchor commits.** §2.8 has the coordinator's re-anchor commit add `X-<n>.json` and prove it with `-renames` under rule N. §5.4's re-anchor shape is "changes only `gate/nets.json`", and its proof is "the nets proof over the maps since the previous re-anchor". A re-anchor commit with a map is a "rename or move" commit under §5.4, and one without a map cannot be proven by §2.8.
- **Row registration.** W3s's registration commit changes `gate/registry.json`, `gate/law.json` and both drivers (`ROW_SPEC` → `support.registry_row`). It is not a law commit (it touches drivers), and no other kind fits, so check 4 reports "not a kind the ledger knows" on PR 4.

**Fix:**
- One re-anchor shape: a map plus `gate/nets.json`, proven by §2.8.
- A "row registration" kind: registry, law and the drivers the law lists for the new instruments.
- Tests: `test_reanchor_commit_with_its_map_is_its_own_kind` (0); `test_row_registration_commit_passes` (0); `test_driver_edit_outside_a_registration_is_named` (1).

### DQ-12 (should-fix): exit criterion 4's every-commit proof has no defined runner and no check that it covered the PR
**Where:** settlement 7; §5 ("`--prove`"); open point B-7; D15.

**Evidence:**
- Without `--prove` the ledger checks shapes only. The plants and astequal runs happen only under `--prove --commits i:j`, which is split over CI jobs that no section names: no workflow, generator entry, row or record format.
- Nothing checks that the slices cover `0:n` with no gap, that they ran at the PR's head, or that `<proof-bin>` is the pinned build of PR 1's tip. A `changed` entry whose plants never ran stays invisible.

**Fix:**
- Each slice writes a JSON result: base, head, `i:j`, the proof binary's `vcs.revision` (from `debug.ReadBuildInfo`), and each commit's proofs with their exit codes.
- `testledger.py --collect <results…>` fails unless the slices cover `0:n` exactly, every slice ran at the same head, and the revision equals the recorded PR 1 tip.
- Name the CI job and its generator change.
- Tests: `test_collect_with_a_gap_between_slices_is_named`, `test_collect_for_another_head_is_named` and `test_collect_with_another_proof_build_is_named` (1 each); `test_collect_of_a_complete_tiling_passes` (0).

### DQ-13 (should-fix): D14, the dry run, is not specified
**Where:** plan D14 and §1's order. The note mentions the dry run only in passing (§4.1's `--no-subtests`, A8).

**Evidence:** nothing in the note says:
- how planned rows are proven before they exist (throwaway commits on a scratch branch?);
- which proofs run;
- what is recorded;
- how a refused row is dispositioned and where.

**Fix:** a short section covering the scratch-branch procedure, the commands (the ledger with `--prove` over that branch), the record's table of planned rows against verdicts, and the disposition column checked by `check_maps` (refused rows forwarded or rejected with a reason).

### DQ-14 (should-fix): re-anchoring Python nets has one sentence and no named tests
**Where:** §2.8's last line ("`gate/bench/rename_nets.py` applies the same three steps to a net's `py` field"). §8 G1–G5 are Go only.

**Evidence:** there are 129 Python nets (plan §0 item 13), and W3 renames many Python tests. `rename_nets.py` today holds `MUTATION_FIELDS`/`EDITABLE_FIELDS` without `py` (`rename_nets.py:15-16`).

**Fix:** a §3 subsection specifying the pairs (from `testlist.id_map_of`), the edit rule, and "every Python net names a test after" (by the loader). Add Python twins of G1–G4 in `test_rename_nets.py`, among them `test_reanchor_of_a_python_net_onto_an_unmapped_id_is_refused` (2) and `test_python_net_naming_no_test_after_differs` (1).

### DQ-15 (should-fix): a move can leave the scope of a lint or fuzz row unseen, and `./...` is matched as text
**Where:** §2.4.8 (only the `race.py`, `unit.py` and `gotest.py` wrappers; "`./...` every directory").

**Evidence:**
- `testhygiene` scopes `**/*_test.go` minus `bench/**` and `gate/proofs/**` (registry). A move into `bench/x` keeps `row unit` and loses the ban on `time.Sleep`, unseen (my reading).
- The fuzz rows (`gofuzz.py`) and `coverage-inclusion` are not compared either.
- `./...` matched by string prefix counts a `testdata/` or `_x/` directory, and the nested `gate/proofs` module, which `go test ./...` never runs.

**Fix:**
- R(side, d, N) includes every registry row whose `expected_scope` holds the moved file, as §3.5 does for Python.
- Package patterns are expanded with `go list <pattern>` at that side.
- C32 `TestMoveOutOfTheHygieneRowsScopeListsTheRows` (1).

### DQ-16 (should-fix): settlement 4 differs from both recorded owner answers, and §7 was not rewritten to match
**Where:**
- Settlement 4.
- Answer 12 of "S1.1c-13's plan check": "the nightly `race-stress-root` widened to run it".
- W0 table decision 2: "a nightly `--repeat=20` race row over `./conformance` and `./conformance/scenario`".
- §7.3, §7.5, §7.6 rows 5–7 and 9.

**Evidence:**
- Settlement 4 creates two rows, one per package, and leaves `race-stress-root` unchanged. Neither recorded answer says this, and ground rule 4 keeps recorded decisions in force until the owner changes them (A4 already asks the coordinator to confirm with the owner).
- §7.6's file table still widens `race-stress-root` and changes `test_rows_go.py`'s pin.
- The ARCHITECTURE §3 line in §7.5 says "×20, by the nightly race-stress-root".
- Only `race-stress-conformance`'s driver is specified. `race-stress-scenario`'s driver and its `test_rows_go` test are missing (`grep race-stress-scenario` finds only settlement 4 and the sidecar example).

**Fix:**
- Take settlement 4 to the owner as a change to answer 12, recorded in `decisions.md`.
- Rewrite §7.3, §7.5 and §7.6 under it.
- Specify `test_racestress_scenario_planted.py`, red with `exit 1: …/gate/proofs/conformance/scenario: TestCount`.
- Add `test_race_stress_scenario_repeats_…_fits_its_timeout_s`.

### DQ-17 (should-fix): the lasting T2 file-name check reads its topics from a history file
**Where:** §5.8; §6.4 (`test_every_test_file_is_named_for_a_module_or_a_listed_topic` reads "the committed sidecar's topics"); §5.7 (`docs/sprints/s[0-9]*.json` is history).

**Evidence:** after S1.1c-13, every new test file named for a topic needs an edit to `docs/sprints/s1-1c-13-tests.json`, a file the history set says "stays as written". Either the T2 test goes red on the next sprint's first new topic, or a history file is edited.

**Fix:** keep the word index in a live file (for example `gate/testtopics.json`, or the word index of `naming.md` parsed by the test), with the sidecar holding a copy checked equal during the sprint.

## Later

### DQ-18 (later): the naming row's plants include no Go helper and no Python helper function
**Where:** §8.6. Decision 5 of 2026-11-20 covers "file, test, class, method and helper names".

**Fix:** add `test_a_go_helper_named_for_a_review_role_is_red` (`func bkStr()` in a `_test.go` file) and a Python module-level `def _qb3_world()` plant. Cases become 10 in the law entry.

### DQ-19 (later): the history-id report has no recorded baseline
**Where:** §5.9 (exits 0 always; "the reviewer confirms each hit").

**Evidence:** W0 decision 3 ("a scan at the combine lists any left") is met by a list. Without a recorded list of reviewed non-hits, a second run at PR 4 cannot tell a new id from one already judged.

**Fix:** the record keeps the reviewed non-hits (file, line text, reason). `--comment-ids --since <record>` prints only hits not in it, still with exit 0.

### DQ-20 (later): two specifications of Go's covered-statement form
**Where:** §2.7 (before rev against after rev, twice each) versus §5.4 ("at the parent with and without the removed test (`-skip '^<Test>$'`)").

**Fix:** §5.4 refers to §2.7 alone.

### DQ-21 (later): the comparer's subtest check has no Go green twin
**Where:** §8.1 #12 (comparer 8, exit 1 only).

**Fix:** add `test_moved_table_test_with_the_same_subtests_is_equal` (0).

## The §12 exit criteria: can each proof fail?

| Exit | Proof in the note | Can it fail? | What a careless or hostile lane can still do |
|---|---|---|---|
| 1 Table, home, ids, names | §5.8 in the ledger; T2 file-name test at W3s | yes | DQ-10 (test_semantics.py unseen); DQ-17 (topics in a history file) |
| 2 No history name | `testnames` row (8 plants); word-list pin | yes | a history-named helper (DQ-18); subtest strings are left to review, as decided |
| 3 No test-module import | `testimports` row (7 plants) | yes | non-constant forms are outside the row by design (§6.2, stated) |
| 4 Every commit keeps checks and runners | ledger check 4 under `--prove` | **as specified, no** | DQ-1, DQ-2, DQ-3, DQ-4, DQ-5, DQ-6, DQ-9, DQ-11, DQ-12 |
| 5 Scenario imports public only | importcheck plus I1–I5 | yes | — |
| 6 Coverage floors | `coverage-inclusion` at T4 | yes | — |
| 7 Every finding id has one disposition | §5.2 with pinned counts | yes | — |
| 8 No net escapes | nightly nets job on the branch | yes | Python nets rest on DQ-14; splits on DQ-4 |
| 9 No old name in a live file | §5.6 plus §5.7 | partly | DQ-4 (split ids not spelled); DQ-7 (`checked` rule not built) |
| 10 Fuzz seeds | §6.3's T2 test | yes | — |

## The §6 counter-examples against §8's tests

- Every case of comparer 1–10, moves 1–11, merges 1–3, naming, cross-import, scenario rule and fuzz seeds has a named test with the right expected exit.
- Each refusal has a green twin, except comparer 8 on the Go side (DQ-21).
- History set 2 (a `checked` entry naming a live document) relies on a fixture and a rule that half A does not define (DQ-7).
- Moves 1 (C1, C2) passes only against a fixture registry. Against the real registry under settlement 4 it exits 1 (DQ-1).
