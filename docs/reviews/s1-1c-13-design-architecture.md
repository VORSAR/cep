# S1.1c-13 design note v1 (edcbf56d): blind architecture review, with a pre-mortem

Reviewer: architect-reviewer, the-fool's pre-mortem stance. Read-only, against `/Users/ramith/code/cep-s1-1c-13` at edcbf56d. I did not read the QA review.
GitNexus: repo `/Users/ramith/code/cep-s1-1c-13`. The index is 9 commits behind HEAD (docs-only commits; every code line cited below was read at HEAD). `impact(compareRenamedSides, upstream)` = **HIGH** (main, run, compareRevisionSides). `impact(unpairedPaths, upstream)` = LOW, d=1 compareRenamedSides.
Memory: not searched, because the Hindsight tools are not available in this session. Every claim below is checked against code or a recorded decision.

## Verdict

**Not ready for G1. 4 blockers, 11 should-fix, 4 later.**

The settlements decide the right things. Two parts of the design are not yet buildable as written:

- **The Go v2 core.** The note says v2 kinds are "appended after v1's steps". The v1 steps refuse or differ on every move, removal and split before `compareV2` is reached.
- **K5's harness and rows checks.** As specified, they refuse moves the owner has already decided on: playback → runtime (answer 9), and root → scenario or conformance under settlement 4.

Two settlements also open gaps:

- **Settlement 4** adds a nightly row that is red on PR 1's branch.
- **Settlements 2, 3 and 8** add map forms that §1.3's loader rules still refuse. With D15 pinning the tools at PR 1's tip, a gap found in W3 cannot be fixed in time.

None of this needs a redesign. Each fix is local and is named below.

## Findings

### Blockers

**DA-1 — `compareV2` cannot run "after v1's steps": the v1 pipeline refuses or differs on every v2 kind first.** (§2 intro, §2.3 "compareV2 … called at the end of compareRenamedSides when … nothing is refused yet", §2.4 worked example, §2.6)

- `compareRenamedSides` calls `judgeOtherFiles` first (`tools/astequal/renamed.go:326-331`). That reaches `unpairedPaths` (`tools/astequal/others.go:189-203`), which refuses every added or deleted path that no `files` or `packages` entry pairs: `<p> is added or deleted and no files or packages entry pairs it`.
- The note's own worked case is `snapshot_test.go` moving whole to `conformance/scenario/…`. The source file is deleted and the destination added, and §1.2 forbids a cross-directory `files` pair. So the case is refused, exit 2, before K5 runs. The same happens to:
  - a `removed` test whose file is deleted;
  - a `changed` split that adds a file.
- If no file is added or deleted, `compareRewritten` (`tools/astequal/compare.go:27-44`) still compares every package holding a changed `.go` file. It prints `<key> differs` for each moved, removed or changed declaration (exit 1), with no notion of the v2 exemptions that §2.4.6, §2.5.4, §2.6.3 and §2.6.2 describe.
- There is also `orderRefusals` (`compare.go:32`). A move changes the order of declarations.

So the promise that "the v1 path stays as it is" for the HIGH-risk function cannot be kept as the note states it. TG will have to put unspecified schema-2 exemptions into `unpairedPaths`, `compareRewritten` and rule T (the `from` → `to` token pair of §2.4.8) by hand.

*Fix:* decide the dispatch in the note.

- Under schema 2, the map's rule-19 group selects the pipeline at `runRenames`/`compareRevisionSides`. The rename group keeps v1's `compareRenamedSides` unchanged.
- move, merge, removal, body change and re-anchor each get their own compare. That compare reuses `checkSide`, `rewriteToSymbolicKeys` and `compareCanon`, with an explicit list of exemptions per kind:
  - which declarations may be absent, added or differ;
  - which added or deleted `_test.go` files are accounted for: every declaration in them is listed in `decls`, `copies`, `removed` or `changed`;
  - whether declaration order is judged.
- Name the exact v1 helpers that gain a schema-2 parameter (rule T's extra pair). Add a test per kind showing the v1 refusal no longer fires.

**DA-2 — K5's harness and rows checks refuse the owner's decided moves.** (§2.4.7 check 1, §2.4.8; answer 9; settlement 4)

- **Rows by id.** R(side, d, N) lists row *ids*, and before and after must be equal. Today:
  - playback runs under `race-stress-playback` and runtime under `race-stress` (`gate/registry.json`: `race.py --repeat=20 ./internal/playback` / `./internal/runtime`);
  - settlement 4 puts the scenario package under `race-stress-scenario` and conformance under `race-stress-conformance`, while the root stays under `race-stress-root`.

  So every playback → runtime move (answer 9's three files) and every root → scenario or conformance move (D6, W0 answer 2) is exit 1, `rows … before [… row race-stress-playback …]; after [… row race-stress …]`. This includes the note's own worked example, which still assumes the widened `race-stress-root`.
- **Whole-directory harness.** Check 1 requires H(from, before) = H(to, after), minus only the moved code's own flags. Playback's binary defines `-baseline-write` (`internal/playback/baseline_test.go:52`) and `-update` (`s3_2b_2_corpus_test.go:283`); runtime's defines none. So every answer-9 move is exit 1 on `flags`, although the moved tests read neither flag.
- **TestMain keys.** "The canonical text of the TestMain … keys printed" cannot be equal across directories either. A local's key carries the declaring package path (`tools/astequal/symkey.go:82-85`, `:208`: `<pkg path>.<Decl>#<name>@n`). So `goleak.VerifyTestMain(m)` prints `…/cep_test.TestMain#m@1` in the root and `…/conformance/scenario_test.TestMain#m@1` in the scenario package.

*Fix:*

- **Rows:** compare row *properties*, not ids. That means:
  - plain race (yes/no);
  - a `--repeat` count ≥ before, with a go timeout ≥ before's measured need;
  - `unit`;
  - each `gotest -run` row that selects N, with its flags.
- **Harness:** the destination's TestMain, `init` functions and blank vars must equal the source's or be stricter (the goleak allowance), printed with package-relative keys (the declaring package path replaced by a placeholder). Flags are required only for the flags the moved or copied declarations reference (by object), with equal defaults. Ignore source flags nothing moved reads.
- Add C-cases: playback → runtime with `-update` unused → 0; with `-update` read → 1.

**DA-3 — Settlement 4's `race-stress-scenario` is red from the coordinator's first W1 commit until PR 2, so PR 1's nightly fails.** (settlement 4, §7.1 "An empty package passes", §7.6, plan §7 and exit 8)

- The scenario package holds only `TestMain` until G1's first move in W2.
- `race.py` judges with `unit.judge` (`gate/runner/rows/race.py:162`), which fails a run with no `run` event: `no test ran` (`gate/runner/rows/unit.py:46-47`). §7.1's "an empty package passes" is true only for rows that also run other packages (`race`, `unit`). A one-package `--repeat` row has nothing else.
- The plan requires the nightly on each PR's branch before merge (§7) and exit 8, so PR 1 cannot merge green. Ground rule 11 would stop the line.
- M (the go timeout) for that row cannot be measured on an empty package, and §7.3 defines M only for `race-stress-conformance`.

*Fix:* the W1 commit keeps `doc.go`, the goleak `TestMain`s, the `race` row entry, the import rules and the docs. The `race-stress-scenario` row, its instrument, driver, `SLOWEST_CI_S` entry, `test_rows_go.py` test and regenerated `nightly.yml` land in a W2s coordinator commit right after the first move into `conformance/scenario`, with M measured on the moved tests (`TestTwoInPredicatesAgreeUnderUpserts` races 10,000 sends ×20). `race-stress-conformance` can land in W1, since `./conformance` has `TestCorpus`.

**DA-4 — Three settlements add map forms that §1.3's rules still refuse, and D15 pins the loaders at PR 1's tip.** (settlements 2, 3, 8; §1.3 rules 4, 6, 12, 14; §3.3; B-2, B-3, B-6)

- **Python `moves` (settlement 2).** No validation rule, message or fixture is written, and the rules as written refuse §3.3's three forms:
  - rule 6: "`moves` and `merges` make the map Go" (design :122);
  - rule 4: `decls` must be non-empty (:120), but the copy form has `"decls": []` (:632);
  - rule 4: `"split"` is not a §1.2 key (:86-104), so `moves[0]: unknown key "split"`;
  - rule 14: `<module>:<name>` and a bare `X` are not test object paths.

  Nothing says how a loader tells a Go directory from a dotted module (a one-part name such as `conformance` is both).
- **`literals[].test` (settlement 3).** Both loaders' `literals` schema is `file, from, to` plus optional `line` (`tools/astequal/rmap.go:309-310`; Python's twin), so `test` is `unknown key`. No proof checks that `test` names the test the literal lies in. §2.3 prints the enclosing declaration but compares nothing.
- **Integer `edits` (settlement 8, recommended option).** These are undefined in rule 12 and rule J (S1.1c-12's `edits` reach string values only, as the note's own §6.6 says).

Every S4 copy, every P-lane re-point and base split, and every subtest rename lands in W2 or W3, after the tools are pinned (D15). A W3 commit that the PR-1 loader refuses means re-pinning the build mid-sprint or leaving the commit unproven, so exit 4 fails.

*Fix (before G1):*

- **Python `moves`:** amend rules 4, 6, 14 and 15. A suggested form:
  - an entry whose `from`/`to` hold a `.` and no `/` is Python;
  - Python `decls` are bare identifiers;
  - `copies` are `module:name`;
  - `split` is optional (Python only);
  - `decls` may be empty only when `copies` is not.
- **`literals[].test`:** add it, schema 2 only, a canonical test id. Each proof refuses a `test` that is not the top-level test (Go) or the test method (Python) enclosing the literal.
- **Integer `edits`:** if the owner picks them, write them on `min_wants` pointers of `gate/registry.json` and `gate/law.json`, equal on both files.
- Add valid and invalid fixtures for each. They are shared, so both loaders stay identical.

### Should-fix

**DA-5 — "S1.1c-12's proofs give the same verdicts on schema-1 maps" is neither guaranteed nor tested; two concrete regressions.** (§2 intro, §1.3, §5.7)

1. **The `checked` narrowing.** §5.7 narrows `checked` to `HISTORY` in "both loaders … as §1.3's rule 11", with no schema gate, and half A's §1.3 never amends rule 11. S1.1c-12's committed maps hold **77** `checked` entries naming live files: for example `L6-5.json` lists `docs/development/DEVELOPMENT.md` and two ADRs, and `X-16.json` lists `docs/ground-rules.md` and `docs/sprints/00-sprint-model.md` (checked with a short script over `docs/sprints/s1-1c-12-renames/*.json`). Today's rule accepts any `.md` (`rmapcheck.go:271-286`, `rename_map.py:837`). Applied to schema 1, `TestRenameMapCommittedMapsLoad` (`rmap_test.go:205`) turns red and S1.1c-12's history can no longer be re-proven.
2. **The `schema-2.json` fixture.** `invalid/schema-2.json` (`"schema": 2`, a plain rename) expects `schema must be 1` (`testdata/renamemap/invalid.txt:52`). Under v2 it loads, so the existing A2 test goes red, contrary to "every existing test of the package stays green unchanged".
3. **No replay.** No test proves that v1 verdicts are unchanged.

*Fix:*

- Gate the `checked` narrowing on schema 2.
- Move or rewrite `invalid/schema-2.json` explicitly in §1.4.
- Add a W1 acceptance item, repeated in the break-it: re-prove every S1.1c-12 map commit (79 maps) with PR 1's build and diff exit code and stdout against S1.1c-12's pinned build. Any difference is a finding.

**DA-6 — Two settlements depart from recorded owner decisions, and the body was not brought in line with them.** (settlements 4 and 6; ground rules 1 and 4)

- **Settlement 4** keeps `race-stress-root` unchanged and adds two one-package rows. Answer 12 of the plan-check decisions says "the nightly `race-stress-root` widened". W0 answer 2 says "a nightly `--repeat=20` race row over `./conformance` and `./conformance/scenario`".
- **Settlement 6** accepts "red after only" for an added assertion. W0 answer 1 says "red against the test before and against the changed test after".

Both may be right, but they are owner calls (ground rule 1), and A4 and A5 themselves say "the coordinator confirms … with the owner". Meanwhile the body still builds the overridden design:

- §7.3's table, its `assertStressRowFits(packages)` change and its driver case 2;
- the ARCHITECTURE line in §7.5 ("×20, by the nightly race-stress-root");
- §7.6 rows 5-9;
- the §2.4 worked example;
- §6.6 and B-6, which recommend the option settlement 8 does not.

This note is meant as a build-ready spec for weaker builders, and it leaves them to reconcile nine places by hand. Settlement 6 also has no plant-file marker, so §5.4 as written reports J2 as `not caught … at <parent>`. Nothing stops a weakened assertion from being labelled "added".

*Fix:* put settlements 4 and 6 to the owner at G1, each with options, and record the answers. Then:

- rewrite the overridden sections and delete the dead text;
- give a plant an explicit `"added": true` with no `before` target, allowed only when the proof shows the assertion's call site is absent from the before body (Go: no call at that statement; Python: no `assert*` with that text).

**DA-7 — No assertion count for Go, so "one plant per assertion touched" cannot be enforced for Go `changed` or `removed`.** (B-5 is open; half A never answers it; §2.6, §5.4)

An author can list a test in `changed`, rewrite its whole body and supply one plant, and the Go side passes it. This is exactly the hole the owner's W0 answer 1 closes for the roughly 20 body changes.

*Fix:* define Go's count:

- calls in the before declaration to `Error`, `Errorf`, `Fatal`, `Fatalf`, `Fail` or `FailNow` on a `*testing.T`, `*testing.B`, `*testing.F` or `testing.TB` value, plus each call to a test helper taking `testing.TB` (each helper counted once);
- for `changed`, count only the calls whose canonical statement does not survive unchanged in the after body.

The ledger then requires plants ≥ that count, as Python's does.

**DA-8 — The ledger's commit kinds do not match the coordinator's commits.** (§2.8 vs §5.4)

- **The re-anchor commit.** §2.8 makes it carry `X-<n>.json` (an `edits`-only map), but §5.4's "nets re-anchor" kind is "changes only `gate/nets.json`". With the map added, the commit falls into "rename or move" and runs `-renames` or `renamecheck` on a map whose language rule 6 cannot decide.
- **The pairs.** §2.8 takes them from "every schema-2 map tracked at the before side"; §5.4 says "maps since the previous re-anchor".
- **Unknown kinds.** The W3s turn-on commit (registry, law, the two drivers' `ROW_SPEC` → `support.registry_row`, the D13 test) and any coordinator commit touching a driver, `test_rows_*.py` or `nightly.yml` fit no kind: `not a kind the ledger knows`.

*Fix:*

- One definition: a re-anchor commit is `gate/nets.json` plus one X map with `edits` only. The ledger runs `-renames` for the Go fields and `rename_nets.py` for the `py` fields.
- Settle the "since the previous re-anchor" question.
- Add a "turn-on" kind with a pure check that each driver's diff only swaps `ROW_SPEC` for `registry_row`.
- List the coordinator's other path sets explicitly.

**DA-9 — New drivers break the `proofs` row's exact floor; the note says "no proofs row changes".** (§6 intro, §7.6)

`test_rows_py.py:725` (`test_each_proofs_row_has_the_number_of_drivers_it_lists_as_its_floor`) holds `proofs`' `min_wants` (11 today, 11 listed) equal to the drivers its glob lists. Every new driver in that glob goes red at T2 unless the floor moves in `gate/registry.json` and `gate/law.json`, which are the coordinator's files:

- TP's `test_testnames_planted.py` and `test_testimports_planted.py` (PR 1);
- the coordinator's race-stress drivers.

So TP's driver commits are red. Each new race-stress driver also adds a ×20 race run to `proofs`' wall (inferred).

*Fix:* name the floor change in §7.6 rows 5-6. Pair TP's driver commits with a coordinator floor change in the same commit at the combine, or land the drivers in the coordinator's commit. Consider placing the race-stress drivers in a balanced `proofs-N` row.

**DA-10 — Unowned files, and the size of W1.** (plan §4; §3; ground rules 6 and 17)

`gate/bench/renamecheck.py`, the new `rename_paths.py` and `rename_pymoves.py`, and their tests have no owner, either in the plan's §4 or in the note. TP already carries:

- the `rename_map` v2 twin;
- `testlist` (maps, subtest runs, coarse ids);
- `testledger` (nine checks, render, plant runner, a covered form by `trace`);
- the `testnames` and `testimports` rows;
- `gofuzz`, `pytests` and the fixtures.

That is far above the plan's W1 estimate (6 SP) and likely past the 8-day lane cap (inferred). TG's A-tests also need TP's fixtures first, an order that is not stated.

*Fix:* add a W1 lane for the Python proof (renamecheck, rename_paths, rename_pymoves), or split TP into a ledger lane and a rows lane. Re-size W1 and tell the owner at G1. Order TP's fixture commit first.

**DA-11 — The comment-only proof cannot see a change to an Example's `// Output:` comment.** (§2.3 "Comment-only edits stay outside every compare", §2.9, §5.5)

`example_test.go:61` holds `// Output:` for `Example_embed`; it is that test's expected output. Editing it changes what the test asserts, and deleting it turns the example into compile-only. The plain mode, K5 and `changed` all strip it (`canon.go:251`), and the comment commits fix about 845 comment lines.

*Fix:* the canonical form keeps an Example function's `Output:`/`Unordered output:` comment group as code, in every mode. This only makes the proof stricter, and a test pins it.

**DA-12 — `--prove` across every commit (settlement 7) is not designed.**

- There is no `--commits` option in the §5 command line or in §5.10.
- There is no CI job or owner for it (the `gate/ci/generate.py` workflow is the coordinator's).
- Cross-commit state is not addressed: §5.6's "gone at the next commit that changes `gate/nets.json`", §2.8's pairs, and check 3's maps already on the base.

Cost (inferred): about 300 commits over PRs 2-4. Each is a type check of both sides, two listings of 4-10 s, runs of the named tests (the root about 1 min), plants through `mutate` worktrees, and four `-covered` runs per Go removal. That is hours of CI per PR.

*Fix:* specify the semantics: a shard proves commits i..j but reads the whole range's maps and state. Specify a generated `workflow_dispatch` job with N shards, each logging the pinned build's commit, owned by the coordinator. Measure one shard in the dry run.

**DA-13 — Two definitions of the Go covered proof, and none of stability for Python.**

§5.4 describes Go's covered form as the parent run with and without `-skip '^<Test>$'`. §2.7 runs parent against commit, twice each side, with a stability check (PQ2-S9). Python's `trace` form has no two-run stability check.

*Fix:* §5.4 refers to §2.7 alone. The Python form runs twice per side and refuses an unstable set.

**DA-14 — "Every history id in a test comment" collides with required suppression metadata.** (W0 answer 3, §5.9)

29 `//nolint` lines in test files carry `// PERMANENT reason="…" ref=… sprint=S…`, which `gate/runner/suppressions.py:52` requires. Example: `internal/runtime/breakit_test.go:80`. §5.9's patterns (sprint ids, dates) list every one of them. A lane "fixing" them turns the suppressions row red.

*Fix:* exclude the metadata fields of suppression comments from §5.9 and from the lanes' briefs, or ask the owner whether `sprint=`/`ref=` metadata counts as a history id.

**DA-15 — D14's dry run has no mechanism.**

The note claims to build D4-D15, but the dry run appears only in passing (:674, A8). The proofs need commits, and the rows are only planned.

*Fix:* say what the dry run is: either a coordinator procedure on a throwaway branch applying the planned rows of each kind, at least one per kind and package, or a reduced sample. Say what result counts as a refusal to disposition.

### Later

**DA-16 — §6.6 and B-6 claim that adjacent law commits keep every commit green.** `inexact_floors` (`test_rows_py.py:133`, `:576`) makes the lowered-floor commit red. Settlement 8 says so, but the text was not corrected. Settlement 8's option 1 also cannot reach whole-module *removals*, because rule 19 does not let `edits` ride a removal map. *Fix:* correct §6.6 and give removals the adjacent-commit path explicitly.

**DA-17 — The sidecar has no id form for comment fixes beyond the survey's 169** (about 676 lines). A `comment` row needs a G7 `id`, and §5.2 refuses ids outside `FINDING_IDS`. *Fix:* key comment rows by `<file>:<line>` with `ids: []`.

**DA-18 — A K3s literal held in a package-level table** (inferred to occur in table-driven tests) lies in a declaration that is not a test, so the `test` key (DA-4) cannot name a canonical test id, and `canonical_id` refuses it. *Fix:* let `test` be a list of the tests that run the table, which the proof derives from references.

**DA-19 — Two citation slips.** `runMode` is at `main.go:89` (not :96), and `assertStressRowFits` is at `test_rows_go.py:266`.

### Claims I checked myself (held)

- `schema` key: `rmap.go:221-230`, `rename_map.py:443-451`.
- `renameMapDir` and its name pattern: `renamed.go:371-373`.
- `isRenameMap`: `wiring.go:68`.
- `ALLOWED_IN_TESTS` and its message: `pytests.py:30`, `:79-82`.
- `UNRACED`: `race.py:47-50`.
- `min_wants` at every tier: `verdict.py:64`.
- The T0 scope cut, with `NothingStaged` for empty scopes: `scope.py:65`.
- archcheck's exact-directory key and the missing-entry report: `main.go:382-394`, `:473-478`.
- The one-package pin: `test_rows_go.py:266-287`.
- The single `-test.run=` literal: `breakit_test.go:89`.
- `checked` accepts any `.md`: `rename_map.py:837`.
- Coverage scope: `coverage/main.py:35`.
- The four goleak TestMains are exactly `goleak.VerifyTestMain(m)`.

## Pre-mortem: it is two weeks later and the sprint failed. Why?

1. **"The tools merged, and the first move was refused."** *(DA-1, DA-2; likely, severe.)* PR 1 merges after the break-it, which used synthetic fixtures. The dry run applies `snapshot_test.go`'s move and gets `added or deleted and no files or packages entry pairs it`. TG had patched `compareRewritten` by hand to get C1 green, so the playback → runtime moves now fail on `flags` and `race-stress-playback`. D15 forbids re-pinning without a new PR, and W2s stalls. *Mitigation:* DA-1's per-kind pipeline; DA-2's property rows and relevance-scoped harness; a dry run of one real move of each shape (root → scenario, playback → runtime, internal ↔ external) as a PR 1 acceptance test, not after it.
2. **"PR 1 could not merge: the nightly was red."** *(DA-3; certain as written.)* `race-stress-scenario` fails with `no test ran` on every nightly until PR 2. *Mitigation:* land the row with the first moved test.
3. **"W3 was unprovable."** *(DA-4; likely.)* S4's copy map fails `moves[0]: decls must be a non-empty array of strings`. Re-points fail rule 6, and subtest renames fail `unknown key "test"`. The pinned build cannot change. *Mitigation:* write and fixture the Python forms before G1.
4. **"S1.1c-12's history broke."** *(DA-5; certain if rule 11 is applied as §5.7 says.)* `TestRenameMapCommittedMapsLoad` goes red on 77 live `checked` entries. Someone "fixes" it by editing S1.1c-12's maps, which the note itself calls history that is never edited. *Mitigation:* the schema gate plus the replay test.
5. **"A weakened test passed every proof."** *(DA-7, DA-11, DA-6's "added" marker; plausible, silent.)* A Go body change rewrites a table test with one plant. Or a comment commit edits `// Output:`. Or a dropped assertion is relabelled "added". *Mitigation:* the Go assertion count, the Output comment kept as code, and the "added" plant gated by absence before.
6. **"The lanes built two different designs."** *(DA-6; likely.)* The coordinator built §7.6's widened `race-stress-root` and changed the one-package pin, while TG built settlement 4's rows. They meet at the combine. *Mitigation:* fold the settlements into the body and delete the dead text before W1.
7. **"The ledger ran for a day."** *(DA-12; plausible.)* `--prove` over about 120 commits of PR 2 runs serially, because nobody built the shards. *Mitigation:* a generated sharded job, measured in the dry run.

## Recommended order of fixes before G1

DA-1, DA-2, DA-4 and DA-3, in one design pass by half A's author with the coordinator. Then DA-5's gate and replay test, DA-6's owner questions with the body rewrite, and DA-8 through DA-10. Re-review only the changed sections, blind.
