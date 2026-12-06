# S1.1c-13 — the design note: proving test renames, moves, merges, removals and body changes (v6.1, W1; after G1)

*W0's design document for [S1.1c-13](s1-1c-13-plan-check.md) ([its record](s1-1c-13-record.md)). It extends [S1.1c-12's rename-proof design note](s1-1c-12-design.md), which stays in force where this note does not replace it, and builds what [the plan check](s1-1c-13-plan-check.md)'s §5 asks for (D4–D15), under the owner's answers of 2026-12-04 ([plan check](decisions.md#owner-decisions-2026-12-04--s11c-13s-plan-check), [W0 table](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table), [second batch](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table-the-second-batch), [design note](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-note), [comments PR](decisions.md#owner-decisions-2026-12-04--s11c-13s-comments-pr-and-the-table-reviews), [early W1](decisions.md#owner-decisions-2026-12-04--s11c-13s-early-w1), [W3 floors](decisions.md#owner-decisions-2026-12-04--s11c-13s-w3-floors-and-the-wider-early-w1)). v2 answered v1's two blind reviews ([architecture](../reviews/s1-1c-13-design-architecture.md), [QA](../reviews/s1-1c-13-design-qa.md)); it was written in two halves (§1, §2, §7 and the Go cases; §3–§6, §9 and the Python and row cases) and joined, the seam between them settled below. v3 answers v2's two blind re-reviews and [the owner's answers to them](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-re-review-and-the-sprints-size). It is a build-ready specification for the W1 lanes (TG-a, TG-b, TP, TL, TR, TS) and the coordinator. Built so far on `s1-1c-13/integration` (PR #82; `git log --oneline origin/main..s1-1c-13/integration`; commits cited by subject, since the branch is rebased on each `main` merge): §6's four early W1 tools (`feat(gate): the pytests rows accept support_<topic>.py …`, `feat(gate): the fuzz seed check …`, `feat(gate): the naming tool exits 1 on a history name …`, `feat(gate): the naming word list catches decision ids …`, `feat(gate): the naming rule reads support.py …`, `feat(gate): the testimports row's wrapper …`, `test(gate): the testimports row's planted driver …`), the naming row's wrapper (`feat(gate): the testnames row's wrapper …`) and driver (`test(gate): the testnames row's planted driver …`), the coordinator's X1 (`feat(gate): conformance's goleak TestMain, …`) and X2 (`feat(gate): goleak TestMains for internal/validate, internal/event and internal/plan, …`), and lane TS's test (`test(tools/archcheck): conformance/scenario imports public packages only …`); everything else is designed, not built. The citations of `tools/astequal/` and `gate/bench/` were read at c21d8642 on `main`; the integration branch now sits on `main` at f9e2849f, after the production-comments PR #84 (QA3-8).*

## Changes from v6

*v6.1 answers the narrow G1 check of v6's blocker fixes (N1 blocker, N2–N6 should-fix, N7 later) and [the owner's 2026-12-05 answers](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch) (the italic note "G1's last blocker and two build findings"), with lane TG-a's notes on the note as built. One line per section; v5's and v6's changes are in git history.*

- **§2 The Go proof:** §2.3: any non-rename kind naming Python refused (as built); §2.3a: the literals-only rule (the owner's answer 3), run patterns split at top-level `|` then `/`, a rename onto `TestMain`; §2.3c: the other files judged after both type checks on cloned lists (N5), `compareRewritten` delegating to an inner function taking `orderSkip`, called with `nil` (N6); §2.6: graph nodes by symbolic key, `reached` holds its start keys, `TestMain` no test; §2.6.3: the bare check excludes a receive, the callable `assertRaises` forms, and counts builtins and conversions as calls (N7); §2.8: step 0, the paths; the open output forms as built; §2.12: TG-a owns `wiring.go`, `renamed.go`, `compare.go` behaviour-preserving (the owner's answer 2), `compareRemovals`/`compareChanged` take `compareMerges`' signature, `assertions.go` created by TG-b.
- **§3 The Python proof:** §3.1's re-point row widens an existing import, shares one statement across entries, and switches a module-form import under its alias (N1, the owner's answer 1).
- **§5 The ledger:** §5.5.4's cases in `test_mutate_runs.py`/`test_mutate_subtests.py` (N2, N3); Python plants read stderr (N4).
- **§8 The cases:** §8.17 (N1's four TR cases, R10b, B10 as built, B11, B12, N4's and N7's cases).

## The coordinator's settlements (read first; where a section below differs, this section wins)

1. **The map's version key is `schema`**, so a version-2 map says `"schema": 2`; a version-1 map from S1.1c-12 still loads (`tools/astequal/rmap.go:227`, `gate/bench/rename_map.py:448`). *(v1's 1, unchanged.)*
2. **`moves` takes Python modules as well as Go directories**: an entry's `from` and `to` are a Go directory (`.` for the root), or a dotted Python module; for Python, `decls` are top-level names, and §3.3's three forms (copy, re-point, base split) are `moves` entries; both loaders validate each language's form with their own messages, and the shared fixtures carry the Python cases. The ledger's commit kinds include the copy (§5.4). **An entry is a Python module move only when BOTH `from` and `to` are two or more dotted identifiers** (`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)+$`), so the Go root `.` never reads as Python; the Python loader uses this test, not "holds a `.` and no `/`" (§1.2, §1.5). *(v1's 2, sharpened.)*
3. **A subtest `literals` entry names its tests under the key `test`**, in `testlist.py`'s id form (§1.2, §2.3a, §3.9; the array form is open point J-1). *(v1's 3.)*
4. **The nightly 20-run race coverage is one row per package** ([owner, design note answer 1](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-note)): `race-stress-conformance` (`./conformance`) and `race-stress-scenario` (`./conformance/scenario`), each with its own planted driver modelled on `test_racestress_root_planted.py`; `race-stress-root`, its driver and `gate/runner/tests/test_rows_go.py`'s one-package pin (`assertStressRowFits`, `:272-291`) stay as they are; the scenario row lands in the first commit after a test moves into the package (§7.6b). Settlement 16 adds three more rows of the same form. *(v1's 4, as the owner answered.)*
5. **A moved test does not take testdata with it**: such a move is refused (§2.4.9), and the table holds none; if one is needed later, `files` may move byte-equal files between `testdata/` folders. *(v1's 5, unchanged.)*
6. **An assertion a body change adds is proven red after only** ([owner, design note answer 2](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-note)): its plant is marked `added`, must be red against the changed test and not caught at the parent, and is allowed only where the proof shows the assertion absent from the old body (§2.6.3, §5.5). A reshaped assertion is not `added`: the plant of the unit it replaces names it as its successor (settlement 18). *(v1's 6, as the owner answered.)*
7. **The ledger's every-commit proof splits across CI jobs**: `testledger.py --prove --commits i:j`, each slice a JSON result, `--collect` judging the tiling (§5.12). *(v1's 7, unchanged.)*
8. **Every pytests and proofs floor moves in the commit that changes the count** ([second batch answer 1](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table-the-second-batch)): in a proven commit by the map's integer `min_wants` edits (registry and law, paired), in a commit with no map by the two lines directly. **Lanes never edit `gate/registry.json` or `gate/law.json`; the coordinator writes each floor (and the map's integer edit) inside the commit that changes the count, as it picks the lane's commits onto the pull request in order** ([owner, W3 floors answer 1](decisions.md#owner-decisions-2026-12-04--s11c-13s-w3-floors-and-the-wider-early-w1)); a lane branch fails the floor pin until its commits are picked. No text of this note routes a count-changing Python commit to a serial lane for its floor alone. The end floors of answer 7 (`pytests` 38, `pytests-runner` 78, `pytests-bench` 31) were counted before PR 1's new modules existed; §6.6 re-derives them from the planned tree. *(v1's 8, updated.)*
9. **The `testnames` row's `min_wants` is 1**, since the verdict applies it at every tier and T0 sees only the staged files (`gate/runner/verdict.py:64`). *(v1's 9, unchanged.)*
10. **An integer edit keeps v1's pointer form**: `{"file", "pointer": "/rows/<i>/min_wants" | "/instruments/<j>/min_wants", "from": <int>, "to": <int>}`; "field `min_wants`" in the Python text means the pointer's last token (§1.2, §1.3 rule 12, §2.3b, §3.7). *(New.)*
11. **K5 judges a moved test's stress coverage by the `--repeat` count and the race kind, and prints each moved test's go timeout before and after without judging it** (§2.4.8). The per-package stress pin (`assertStressRowFits`: each go timeout at least 3 × the row's slowest CI wall) and the nightly run on the branch after the moves are the proof that no moved test times out. This replaces ruling 2's "go timeout no lower than before". *(New; was half A's A-1.)*
12. **Leaving `coverage-inclusion`'s scope is accepted and printed** (§2.4.8's `coverage` line). *(New; was A-2.)*
13. **Every body change carries at least one plant** ([owner, the re-review's answer 2](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-re-review-and-the-sprints-size)): `changed[].proof.plants` is a non-empty array (rule 18.3; fixture `invalid/changed-no-plants.json`), each plant red before and after, an `added` one red after only; v2's no-plant path is withdrawn. **A changed computation beside an untouched assertion is caught:** in every group, plants or not, the ordered sequence of the group's non-assertion statements, with the package-level (module-level) declarations only the group reaches, is compared before and after; when it differs, every **kept** assertion unit of the group (a unit whose canonical text survives) counts as touched and needs its own plant, red at its line before and at its kept twin's line after (§2.6.3, §5.5.2). This form is chosen over a "statement plant" because a statement is not an assertion, so no red can be attributed to it and one broad mutation would satisfy it; and over "the units the statement feeds", because side effects through the engine, a fake or a channel feed assertions with no variable link, so the feeding cannot be computed soundly from the syntax. Its cost is more plants for a change that alters its computation; a change that keeps the sequence pays one plant. **Refined by the owner on v3** ([the G1 questions' closing notes](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch)): the sequence carries each statement's structure (§2.6.3), a kept unit before the first change needs no plant, a plant may change a `testdata/` file, and a unit no mutation can reach comes to the owner as a named exception. **Refined by the owner on v4** ([the final re-review's notes](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch)): every block header — `if`, `for`, `switch` and `case` conditions, a unit's guard headers included — stays in S with its full text, and only a unit's own statement leaves it (§2.6.3); a plant may change any tracked non-test data file the test reads, not only `testdata/` (§5.5.3); the exceptions G8-61, G8-91, G8-97, G8-121, G8-160, G4-195 and G4-210 are approved and recorded in the sprint record, and new ones come to the owner as one batch at the dry run; the body changes needing more than 30 plants (G8-95, G8-38, `run_rows`, G8-60, G8-26, `failure_reasons`, G3-141, G8-131) are dropped, their tests left as they are, and G3-164 stays. **Refined by the owner on v5** (the italic note "The G1 re-review of v5", answer 1): an assertion call that does work — an assertion helper such as `fcDeploy`, or a check whose arguments make a call — stays in S, so a changed argument or a dropped call is a change and later kept checks need plants; only a bare direct check with no call in its arguments leaves S (§2.6.3, §5.5.2). *(v2's 13, replaced.)*
14. **The ledger checks the commit right after a `deferred` first move**: §7.6b's registration commit must follow at once and meet the deferral, else a finding naming both commits (§2.4.8, §5.4). *(New; was A-4.)*
15. **The schema-1 replay compares PR 1's build with the sprint base's build** (`git merge-base HEAD main`, recorded), not with an S1.1c-12 wave's pin (§2.11). *(New; was A-5.)*
16. **The coordinator's first W1 commits are X1 (`feat(gate): conformance's goleak TestMain, …`) and X2 (`feat(gate): goleak TestMains for internal/validate, internal/event and internal/plan, …`), both committed** ([owner, W3 floors answer 2](decisions.md#owner-decisions-2026-12-04--s11c-13s-w3-floors-and-the-wider-early-w1); [comments PR answer 4](decisions.md#owner-decisions-2026-12-04--s11c-13s-comments-pr-and-the-table-reviews)). **X1:** the scenario package's `doc.go` and `TestMain`, `conformance`'s `TestMain`, their import rules and the rules note's sentence, `./conformance/scenario` in the `race` row, `race-stress-conformance` (`--timeout=5m`) with its driver, ARCHITECTURE §3's scenario line and `conformance/` annotation, ADR-0001's annotation (`proofs` 13 → 14). **X2:** goleak `TestMain`s for `internal/validate`, `internal/event` and `internal/plan`, their `test_external` entries, `race-stress-validate` (5m), `race-stress-event` (39m, `timeout_s` 2520), `race-stress-plan` (5m) with a driver each, their walls provisional (one local run × 20), and archcheck's goleak case widened to the five packages whose tests may import goleak (`proofs` 14 → 17). What they lack — X2's ARCHITECTURE annotations and rules-note sentence, and the walls the first nightly measured (run 47351544949: conformance 16.9 s, validate 60.8 s, event 981.9 s, plan 25.3 s; so `race-stress-event` takes `--timeout=50m` and `timeout_s` 3180, the other three keep 5m and 480) — landed as **one** coordinator commit, "test(gate): the new nightly race rows' walls …", with six paths and no `gate/law.json`; it fits no ledger kind and is safe only inside PR 1's range (§7.6, V3-7). Through W1 the ledger walks map commits only, so it never classifies X1, X2 or that commit, and no path-set clause names them (§5.4). Commits on the integration branch are cited by **subject**, since the branch is rebased on each `main` merge and its shas change (V3-8); the W1 lanes pick onto `s1-1c-13/integration` as it stands when each lane starts. *(v2's 16, brought to the built commits.)*
17. **What is built is described as built, by its integration shas** (`git log --oneline origin/main..s1-1c-13/integration`): the pytests rule (`feat(gate): the pytests rows accept support_<topic>.py …`); the fuzz seed check (`feat(gate): the fuzz seed check …`; `pytests-runner` 86 → 87); the naming tool's failing exit (`feat(gate): the naming tool exits 1 on a history name …`), its word list and pin module (`feat(gate): the naming word list catches decision ids …`; 87 → 88) and its scope (`feat(gate): the naming rule reads support.py …`); the cross-import row's module and tests (`feat(gate): the testimports row's wrapper …`; 88 → 89) and its 7-case driver (`test(gate): the testimports row's planted driver …`; `proofs` 11 → 12); the naming row's wrapper with its tests in `gate/runner/tests/test_rows_testnames.py` (`feat(gate): the testnames row's wrapper …`; 89 → 90) and its 10-case driver (`test(gate): the testnames row's planted driver …`; 12 → 13); X1 (13 → 14) and X2 (14 → 17); lane TS's pinning test (`test(tools/archcheck): conformance/scenario imports public packages only …`). The floors on the integration branch before W1's lanes: `pytests-runner` 90, `proofs` 17. *(v2's 17, brought to the branch.)*
18. **A touched assertion's plant may name its successor** (the coordinator, on DV-2): `"successor": "<after file>:<line>"`, an assertion unit the change adds (§5.5.1); that plant's after run must be red at the successor, which is then covered and is not counted `added`; an `added` plant is only for an added unit no plant names as a successor, so a reshaped assertion (a merge of near-copies into a table, a check moved into a helper) is proven red before and after. The parent run of an `added` plant is exact (§5.5.4): on each old test of its group present at the parent, with `find` when it occurs once there, else `parent_find`, else a finding; a group with no old test at the parent has none.
19. **Plant files are accounted for on both proofs** (the coordinator, on DV-3): every plant path a `removed` or `changed` entry names, under `docs/sprints/s1-1c-13-plants/` only (rules 17.3 and 18.3), joins the Go kinds' `accounted` set (§2.3) and the Python groups' accounted set (§3.1), so neither `unpairedPaths` nor `rename_others`' twin refuses it.
20. **A plant is red at its assertion** (the coordinator, on DV-12 and QA2-2): the before run fails at the plant's `assertion` and the after run at its successor, its kept twin, or (with neither) at an assertion of the after target — Go: a `<file>:<line>: ` line in `t.Error`'s form in the target's `-json` output (or a line inside the report span of an assertion helper with no `t.Helper()`); Python: a traceback frame of a `FAIL:` block — never by a panic or an error alone. Two plants of one commit with one mutation and different assertions are refused; a removed test's after target is a test of its own package directory (Go) or of a test module in its directory (Python) (§5.5.3, §5.5.4).
21. **W1 has seven lanes, each within the 8-day cap** (TG-c added in v5 for `reshapes`) ([owner, the re-review's answer 1](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-re-review-and-the-sprints-size)): TG-a (the move and rename proofs), TG-b (removals, merges and body changes), TP (the map loader twin, the test-list comparer and the rows), TL (the ledger and its sidecar, §5), TR (the Python proof) and TS (built); §7.9 holds their files, order and sizes.
22. **The dry run carries one negative row per kind, and the collect checks that each commit ran its kind's proofs** (the coordinator, on QA2-8, §5.12, §9.1); the owner settled its size: one positive row per kind per language, the hardest case of each, plus the negatives (G1 first batch answer 3 and the italic note "The dry run's size"; §9.1).

## 1. The map, version 2

*Extends [S1.1c-12's note §1](s1-1c-12-design.md#1-the-map), which stays in force for every key it defines. Read against `tools/astequal/rmap.go`, `rmapcheck.go` and `gate/bench/rename_map.py` at the sprint base c21d8642 (unchanged on the integration branch). Both loaders are pure (bytes in, a map or one message out), apply the rules below in the order given, and print the same message for the same bytes. The version key is `schema`; "version 2" is `"schema": 2`. **A schema-1 map loads and is proven exactly as S1.1c-12's build does** (§1.3's amendments are gated on schema 2; §2.11's replay proves it). This section is the seam: the Python tools (§3–§5) read every key below as it is written here (§1.5 lists what each reads).*

### 1.1 Where

| Directory | File pattern | Schema |
|---|---|---|
| `docs/sprints/s1-1c-12-renames/` (history; never edited) | `^(TG\|TP\|L[1-6]\|X)-[1-9][0-9]*\.json$` (unchanged) | 1 |
| `docs/sprints/s1-1c-13-renames/` | `^(TG\|TP\|TR\|TS\|G[1-6]\|W2s\|S4\|P[1-5]\|W3s\|X)-[1-9][0-9]*\.json$` | 2 |

`X` is the coordinator (law commits, row registrations, the nets re-anchors of answer 8); `TR` is the Python proof's lane (§7.9). One map per proven commit, added **in** that commit; `<n>` consecutive per lane. A comment-only commit carries no map (§2.9).

Code (both loaders, identical): `renameMapDir`/`renameMapName` (`tools/astequal/renamed.go:371-373`) become a two-row table, and `isRenameMap` (`tools/astequal/wiring.go:68`) matches either row; Python's twin is `MAP_DIRS` in `gate/bench/rename_map.py`:

```go
// mapDirs are the directories rename maps live in, each with its file-name pattern and the schema its maps carry.
var mapDirs = []struct {
	dir    string
	name   *regexp.Regexp
	schema int
}{
	{"docs/sprints/s1-1c-12-renames/", regexp.MustCompile(`^(TG|TP|L[1-6]|X)-[1-9][0-9]*\.json$`), 1},
	{"docs/sprints/s1-1c-13-renames/", regexp.MustCompile(`^(TG|TP|TR|TS|G[1-6]|W2s|S4|P[1-5]|W3s|X)-[1-9][0-9]*\.json$`), 2},
}

// mapDirOf returns the mapDirs row whose dir holds p and whose pattern matches its base name; ok is false for a path
// in neither (a fixture a test loads by its own name), which then may carry schema 1 or 2.
func mapDirOf(p string) (dir string, schema int, ok bool)
```

### 1.2 Schema (version 2)

A v2 map holds every v1 key with v1's meaning (S1.1c-12 §1.2), plus `moves`, `merges`, `removed` and `changed`, plus three widened v1 forms (`literals[].test`, integer `edits`, `checked` narrowed). **A map holds one kind** (§1.3 rule 19); the examples below are one map each.

**A Go move** (K5):

```json
{"schema": 2, "commit": "test(scenario): the upsert race moves to the scenario package",
 "moves": [{"from": ".", "to": "conformance/scenario",
            "decls": ["cep_test.TestTwoInPredicatesAgreeUnderUpserts", "cep_test.fcSnapshotSrc", "cep_test.fcAB"],
            "qualifiers": {},
            "copies": [{"from": "cep_test.fcNew", "to": "conformance/scenario/scenario_test.fcNew"},
                       {"from": "cep_test.fcFuncSink", "to": "conformance/scenario/scenario_test.fcFuncSink"},
                       {"from": "cep_test.fcFuncSink.Write", "to": "conformance/scenario/scenario_test.fcFuncSink.Write"}]}]}
```

**A Python move** (§3.3's three forms; `from`/`to` dotted modules):

```json
{"schema": 2, "commit": "test(runner): the row helpers copied to support_rows",
 "moves": [{"from": "gate.runner.tests.test_rows_go", "to": "gate.runner.tests.support_rows", "decls": [],
            "copies": [{"from": "gate.runner.tests.test_rows_go:wrapper", "to": "gate.runner.tests.support_rows:wrapper"}]}]}
```

A re-point is `"decls": ["wrapper"], "copies": []`; a base split is the copy form with `"split": ["Scan"]`.

**A split that drops inherited runs** (kind "split", §1.3 rule 19):

```json
{"schema": 2, "commit": "test(vulns): Scan's helpers become a test-free base",
 "moves": [{"from": "gate.runner.tests.test_vulns_row", "to": "gate.runner.tests.support_vulns", "decls": [],
            "copies": [{"from": "gate.runner.tests.test_vulns_row:Scan", "to": "gate.runner.tests.support_vulns:Scan"}],
            "split": ["Scan"]}],
 "removed": [{"id": "py:gate.runner.tests.test_vulns_row.Exempt.test_a_scan", "what": "inherited-run",
              "proof": {"plants": ["docs/sprints/s1-1c-13-plants/S4-4.json"]}}]}
```

**A merge**, **a removal**, **a body change**, **a re-anchor**, **an integer floor edit riding a move**:

```json
{"schema": 2, "commit": "test(plan): strValue merges into strV",
 "merges": [{"keep": "internal/plan/plan_test.strV", "drop": ["internal/plan/plan_test.strValue"]}]}

{"schema": 2, "commit": "test(validate): TestValidCorpus is removed; TestCorpusClean covers it",
 "removed": [{"id": "go:github.com/vorsar/cep/internal/validate.TestValidCorpus", "what": "test",
              "proof": {"covered": "unchanged"}}]}

{"schema": 2, "commit": "test(expr): TestCompareNulls splits by operator",
 "changed": [{"id": "go:github.com/vorsar/cep/internal/expr.TestCompareNulls", "finding": "G8-41",
              "into": ["go:github.com/vorsar/cep/internal/expr.TestCompareNulls",
                       "go:github.com/vorsar/cep/internal/expr.TestCompareNullsOrdering"],
              "proof": {"plants": ["docs/sprints/s1-1c-13-plants/G5-7.json"]}},
             {"id": "go:github.com/vorsar/cep/internal/expr.TestCompareNullsOrdering", "finding": "G8-41",
              "proof": {"plants": ["docs/sprints/s1-1c-13-plants/G5-7.json"]}}]}

{"schema": 2, "commit": "chore(nets): re-anchor the nets of the root tests moved to the scenario package",
 "edits": [{"file": "gate/nets.json", "net": "G2-98", "field": "pkg", "from": ".", "to": "conformance/scenario"}]}

{"schema": 2, "commit": "test(runner): the proofs wrapper's tests join gate/proofs/tests/test_row.py",
 "files": [{"from": "gate/runner/tests/test_proofs_row.py", "to": "gate/proofs/tests/test_row.py"}],
 "edits": [{"file": "gate/registry.json", "pointer": "/rows/31/min_wants", "from": 86, "to": 85},
           {"file": "gate/law.json", "pointer": "/instruments/40/min_wants", "from": 86, "to": 85}]}
```

(The pointers in the last example are placeholders for the rows' real indexes.)

**The test object path** (Go; `moves[].decls`, `moves[].copies[].from|to`, `merges[].keep|drop`): `[<dir>/]<package>.<Name>[.<Member>]`.

- `<dir>` is the module-relative directory, absent for the root (`cep_test.fcNew` is in `.`). Parse: split at the **last** `/`; the left part is the dir (none → `.`); the right part splits at its first `.` into `<package>` (the package clause: `cep`, `cep_test`, `runtime`, `runtime_test`) and the rest.
- The rest is one identifier (a package-level func, const, var or type) or `<Type>.<Method>`. No `#local`, no `@k`: only top-level declarations move, are copied or merge.
- No main-module directory holds a `.`, and a package clause or identifier never holds a `/`, so the parse is unambiguous.

**The Python move forms** (`moves[]` entries whose `from` and `to` are both dotted modules): `from`, `to` match `^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)+$` (two or more identifiers; so `.` and every Go directory are not dotted modules: a Go directory holds no `.`, and `.` holds no identifier); `decls` are bare top-level names of `from` (`"wrapper"`, `"Scan"`); each `copies[]` side is `<dotted module>:<name>` with the module equal to the entry's `from` (for `from`) or `to` (for `to`); `split` (optional, Python only) is a non-empty array of class names, each a `copies[].from` name; `qualifiers` is Go's and absent or `{}` here. `decls` may be empty only when `copies` is not.

**Test ids** (`removed[].id`, `changed[].id`, `changed[].into[]`, `literals[].test`): `testlist.py`'s ids (`gate/bench/testlist.py:6`) in the **canonical form** both built loaders hold (rule 17.1, §4.3): `go:<import path>.<Name>`, the import path matching `^github\.com/vorsar/cep(/[A-Za-z0-9._~+-]*[A-Za-z0-9_~+-])*$` (the package's, the external test package folded in, as `go test -list` prints it; never the repo-directory form `go:internal/x.TestY` and never a subtest) and `<Name>` a name `go test` runs as a test; `py:<module>.<Class>.<method>`, three or more dotted identifiers (`TestCase.id()`), the last starting `test`.

**The Python test move** (owner, the map-form gaps answer 1): a `moves` entry whose `to` is a test module (its last element starts `test_`, or it lies under `gate.proofs.drivers`) moves named classes and helpers from one test module to another while `from` stays a module (or is emptied and deleted): `{"from": "gate.runner.tests.test_gomods", "to": "gate.runner.tests.test_deps", "decls": ["BuiltMark"], "qualifiers": {}, "copies": []}`; `copies` stay legal for a helper still used at `from`; `split` is refused. The ids of every test-bearing class in `decls` follow: `py:<A>.C.<m>` → `py:<B>.C.<m>` (§4.3). A module split is several test moves with one `from`; a merge, several with one `to`; so Python needs no reshape key. A class moved method by method is a body change (`changed` with `into`), or the table moves it whole; a class renamed on the way is renamed in place first (rule 19).

**Go `reshapes`** (owner, the map-form gaps answer 2): a rename-group key for declarations moving between the `_test.go` files of **one** package directory, test ids unchanged: `{"schema": 2, "commit": "test(event): s3_2b_2_test.go splits into decode_test.go and object_test.go", "reshapes": [{"dir": "internal/event", "from": ["s3_2b_2_test.go"], "to": ["decode_test.go", "object_test.go"]}]}`; a name in both `from` and `to` of one entry is a file that keeps part of its declarations. Proof: §2.3c.

| Key | Type | Required | Meaning |
|---|---|---|---|
| `schema` | integer | yes | `2` (1 still loads, under `s1-1c-12-renames/` or by fixture) |
| `moves` | array of objects | no | Go: K5, declarations of `_test.go` files moved to another package (another directory, or between `p` and `p_test` of one directory). Python: §3.3's copy, re-point and base split, and §3.3a's test move |
| `reshapes` | array of `{dir, from, to}` | no | Go only, rename group: declarations moved between `_test.go` files of one package directory; `dir` a clean directory (`.` the root), `from` and `to` non-empty arrays of `_test.go` base names (§2.3c) |
| `moves[].from`, `.to` | string | yes | Go: directories, `.` for the root, else clean repo-relative paths, equal only for a move between one directory's internal and external test packages. Python: dotted modules, different |
| `moves[].decls` | array of strings | yes | Go: test object paths, every top-level declaration the commit moves, each named at its **before** place, a type with each of its methods; non-empty. Python: bare names; may be empty only when `copies` is not |
| `moves[].qualifiers` | object, string → string | no (default `{}`) | Go only: per package **name** whose qualification in the moved code changes, its qualifier at the destination, `""` for unqualified |
| `moves[].copies` | array of `{from, to}` | no (default `[]`) | a declaration the moved code needs, copied (it stays at `from`). Go: test object paths, `from` in `moves[].from`, `to` in `moves[].to`; `to` may exist before (a copy an earlier move made, proven again). Python: `<module>:<name>` |
| `moves[].split` | array of strings | no | Python only: the classes of `copies` that are base splits (§3.3) |
| `merges` | array of objects | no | Go helper copies within one package merged |
| `merges[].keep` | test object path | yes | the copy that stays |
| `merges[].drop` | array of test object paths | yes, non-empty | the copies removed; every use re-pointed to `keep` |
| `removed` | array of objects | no | K2-del |
| `removed[].id` | test id | yes | the removed test, or the inherited run's id |
| `removed[].what` | `"test"` or `"inherited-run"` | yes | an inherited run is Python's (§3) |
| `removed[].proof` | `{"plants": [<path>…][, "exceptions": […]]}` or `{"covered": "unchanged"}` | yes | plants: §5's plant files, with owner-approved `exceptions` as `changed`'s (V4-13); covered: §2.7 (Go) or §5.6 (Python), one definition each language |
| `changed` | array of objects | no | a test body changed on purpose (a split, a merged near-copy, dropped cases, inline code swapped for a helper) |
| `changed[].id` | test id | yes | a test whose body differs, or a new test a split or merge makes; each its own entry |
| `changed[].finding` | string | yes | the survey finding the change fixes (`G8-41`) |
| `changed[].into` | array of test ids | no | the successors of a split or merge: the ids that take this test's assertions after (each a `changed` entry of the same map, or this entry's own id when it survives); required when the id is absent after (§2.6) |
| `changed[].proof` | `{"plants": [<path>…]}`, non-empty | yes | one plant per assertion unit the change touches, per kept unit when the group's statement sequence differs, per subtest it loses, and per added unit no plant names as a successor (§2.6.3; §5.5.2); at least one in every case (settlement 13) |
| `literals[].test` | non-empty array of test ids | no (schema 2 only) | the tests that run the literal: one id for a literal inside one top-level test; for a literal in a helper or a package-level table, every test that reaches it (§2.3a) |

**v1 keys, read under v2** (values widened, no other change):

- `go` may rename a **test function** (a top-level `Test`/`Benchmark`/`Fuzz` function of a `_test.go` file, `isTestFunctionName`, `tools/astequal/testfuncs.go:30`) onto a name of the same prefix: K3 (§2.3). Schema 1 keeps the refusal.
- `literals` may stand alone (a string-only commit: history ids in failure messages and table labels, [the second batch](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table-the-second-batch), answer 3).
- `edits` on `gate/nets.json` may name the fields `test`, `subtest`, `pkg` and `py`, and only in a re-anchor map (§2.8); for `subtest` alone, `from` `""` adds the field to a net that has none and `to` `""` drops it (G2-135's re-anchor onto a case of a merged test).
- `edits` on `gate/registry.json` or `gate/law.json` may carry **integer** `from`/`to` on a `pointer` ending `/min_wants` (v1's pointer form, `{"file", "pointer", "from", "to"}`: `/rows/<i>/min_wants` in the registry, `/instruments/<j>/min_wants` in the law; the row id is the object's `id` at that pointer) ([the second batch](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table-the-second-batch), answer 1); the proof pairs each registry edit with the law edit of the same row (§2.3b).
- `checked` paths must be in the history set (§5.9's `HISTORY`); schema 1 keeps S1.1c-12's rule.
- `files` and `packages` keep v1's rules: a `.go` file moves only within its directory; a move across packages is `moves`, never `files`.

### 1.3 Validation, version 2

S1.1c-12's rules 1–13 (its §1.3) run first and unchanged for a schema-1 map. For a schema-2 map they run with the amendments below; the new rules 14–20 run after rule 13, in this order. Every message is `map <path>: <message>`, exit 2.

**Amended (schema 2 only unless it says so).**

- **Rule 2** (both schemas). Top-level keys ⊆ v1's ∪ {`moves`, `merges`, `removed`, `changed`, `reshapes`} → `unknown key "<k>"`. `schema` the integer 1 or 2 → else `schema must be 1 or 2`; a schema-1 map naming any of the five new keys → `<k> needs schema 2`; under a `mapDirs` row (§1.1), the row's schema → else `a map under <dir> is schema <n>`.
- **Rule 4.** `moves`, `merges`, `removed`, `changed` are arrays of objects (`<list> must be an array` / `<list>[<i>]: not an object`) with exactly the keys of §1.2 (`<list>[<i>]: unknown key "<k>"` / `<list>[<i>]: missing "<k>"`). Value types: `from`, `to`, `keep`, `id`, `what`, `finding` strings (`<list>[<i>]: <k> must be a string`); `decls` an array of strings (`moves[<i>]: decls must be an array of strings`); `drop` a non-empty array of strings (`merges[<i>]: drop must be a non-empty array of strings`); `qualifiers` an object of strings (`moves[<i>]: qualifiers must be an object of strings`); `copies` an array of objects with exactly `from`, `to`, strings (`moves[<i>]: copies[<j>]: unknown key "<k>"` / `missing "<k>"` / `<k> must be a string`); `split` a non-empty array of strings (`moves[<i>]: split must be a non-empty array of strings`); `into` a non-empty array of strings (`changed[<i>]: into must be a non-empty array of test ids`); `proof` an object (`<list>[<i>]: proof must be an object`). `literals[<i>].test` a non-empty array of strings (`literals[<i>]: test must be a non-empty array of test ids`; a lone string is refused too, so one form serves every literal); in a schema-1 map `test` stays `literals[<i>]: unknown key "test"`. `edits[<i>].from`/`.to`: both strings, or both integers ≥ 0 (`edits[<i>]: from and to must both be strings or both non-negative integers`); in a schema-1 map an integer stays `edits[<i>]: from must be a string`.
- **Rule 5 (something to prove).** At least one of `go`, `py`, `files`, `packages`, `reshapes`, `moves`, `merges`, `removed`, `changed` non-empty; **or** a non-empty `literals` (a string-only commit); **or** a non-empty `edits` every entry of which names `gate/nets.json` (a re-anchor) → else `nothing to rename`.
- **Rule 6 (one language).** Go: `go`, `packages`, `reshapes`, a `.go` `files` entry, a Go `moves` entry (§1.2's two forms), `merges`, a `go:` id in `removed`/`changed`/`into`/`literals[].test`. Python: `py`, a `.py` `files` entry, a Python `moves` entry, a `py:` id. Both → `a map renames in one language; split the commit` (v1's text). A `moves` entry with one dotted and one non-dotted side → `moves[<i>]: from and to must both be Go directories or both Python modules`.
- **Rule 11 (`checked`).** Schema 2: a `checked` path must match §5.9's `HISTORY` pathspecs → else `checked[<i>]: <p> is live; fix the leftover or keep it` (the message is S1.1c-12's). Schema 1: S1.1c-12's rule, unchanged (any `.md`, or a path under `docs/sprints/` or `docs/reviews/`), so its 79 committed maps, 77 of whose `checked` entries name live files, still load. Both loaders read one pattern list: Go `historyPathspecs` in `rmapcheck.go`, Python `rename_map.HISTORY`, equal to `testledger.HISTORY` by §5.9's pin test (`test_the_history_set_is_the_approved_list`), and to each other by `TestHistoryPathspecsEqualPythons` (§8 A9).
- **Rule 12.** `gate/nets.json` edits: `field` may also be `test`, `subtest`, `pkg` or `py`; a nets edit in a map that is not a re-anchor map (rule 19) → `edits[<i>]: gate/nets.json is edited only in the coordinator's re-anchor map`. A nets edit whose `from` or `to` is `""` names `subtest` → else `edits[<i>]: only subtest is added or dropped by an empty from or to`. Schema 1 keeps `field <f> is not editable in a rename` for `test`, `subtest`, `py`. Integer edits: only on `gate/registry.json` or `gate/law.json` with a pointer whose last token is `min_wants` → else `edits[<i>]: an integer edit changes a min_wants`; no `line` → else `edits[<i>]: an integer edit has no line`; `from` ≠ `to` (v1's text).

**Rule 14 — Go test object paths** (each of a Go entry's `decls[j]`, `copies[j].from`, `copies[j].to`, `keep`, `drop[j]`; `<at>` is `moves[<i>]: decls[<j>]`, `moves[<i>]: copies[<j>]: from`, `… to`, `merges[<i>]: keep`, `merges[<i>]: drop[<j>]`):

1. the dir part is `.`-free and clean → `<at>: "<p>" is not a clean repo-relative path`;
2. the package and every name element are Go identifiers, not `_` → `<at>: "<s>" is not an identifier`;
3. at most one `.` after the package → `<at>: <p> names a member of a member; name the top-level declaration`.

**Rule 15 — Go `moves`.**

1. `from` and `to`: `.` or a clean path → `moves[<i>]: "<p>" is not a clean repo-relative directory`.
2. `decls` non-empty → `moves[<i>]: decls must name what the move moves`.
3. Each `decls[j]` and `copies[j].from` lies in `from`; each `copies[j].to` in `to` → `moves[<i>]: decls[<j>]: <p> is not in <from>` / `moves[<i>]: copies[<j>]: from <p> is not in <from>` / `moves[<i>]: copies[<j>]: to <p> is not in <to>`.
4. No path twice in one move's `decls` → `moves[<i>]: decls[<j>]: <p> listed twice`; none in two moves → `moves[<i>]: decls[<j>]: <p> is moved twice`.
5. A copy's `from` is not a `decls` path → `moves[<i>]: copies[<j>]: <p> is both moved and copied`; no two copies alike → `moves[<i>]: copies[<j>]: listed twice`; no two onto one `to` → `moves[<i>]: copies[<j>]: two objects copy onto <p>`.
6. A `T.M` path is listed only with `T` or another method of `T` in the same list → `moves[<i>]: decls[<j>]: <p> moves a method without its type` (the proof checks the whole method set, §2.4.2).
7. `qualifiers`: keys Go identifiers → `moves[<i>]: qualifiers: "<k>" is not a package name`; values `""` or a Go identifier → `moves[<i>]: qualifiers: "<v>" is not a qualifier`.
8. `from` = `to` (internal ↔ external) needs every `decls` path's package to be one name → `moves[<i>]: decls[<j>]: a move within <from> moves one package's declarations`.
9. `split` → `moves[<i>]: split is Python's`.

**Rule 15a — `merges`** (checked after rule 15, before rule 16; each item in this order):

1. keep or a drop naming a method (`T.M`) → `merges[<i>]: <p> is a method; merge its type's callers by hand`;
2. each drop in keep's directory and package → `merges[<i>]: drop[<j>]: <p> is not in <keep's dir>/<keep's package>`;
3. keep not among its own drops → `merges[<i>]: <keep> is both kept and dropped`;
4. no drop twice in one entry or in two entries → `merges[<i>]: drop[<j>]: <p> is merged twice`.

**Rule 16 — Python `moves`.**

1. `from` ≠ `to` → `moves[<i>]: from and to are the same module`.
2. `decls` and `copies` not both empty → `moves[<i>]: decls and copies are both empty`.
3. Each `decls[j]` a Python identifier (rule 7's test) → `moves[<i>]: decls[<j>]: "<s>" is not an identifier`; none twice → `moves[<i>]: decls[<j>]: <s> listed twice`.
4. Each `copies[j].from` is `<from>:<name>` and each `.to` is `<to>:<name>` with `<name>` a Python identifier → `moves[<i>]: copies[<j>]: from "<s>" is not <from>:<name>` / `… to "<s>" is not <to>:<name>`; no name both in `decls` and `copies` → `moves[<i>]: copies[<j>]: <name> is both moved and copied`; no two copies onto one `to` → `moves[<i>]: copies[<j>]: two objects copy onto <s>`.
5. `qualifiers` absent or `{}` → `moves[<i>]: qualifiers is Go's`.
6. Each `split[k]` names a class that is some `copies[j].from`'s name → `moves[<i>]: split[<k>]: <C> is not copied`; none twice → `moves[<i>]: split[<k>]: <C> listed twice`.
7. **A test move** (`to`'s last element starts `test_`, or `to` is under `gate.proofs.drivers`): `decls` non-empty → `moves[<i>]: a move into a test module names what it moves`.
8. A test move has no `split` → `moves[<i>]: split is a support module's`.
9. A test move's `from` is a test module too → `moves[<i>]: a test move takes tests from a test module` (a support module's names reach a test module only by a re-point).

**Rule 17 — `removed`.**

1. `id` starts `go:` or `py:` → `removed[<i>]: id must start go: or py:`. A `go:` id is `go:<import path>.<Name>`, split at the last `.`: `<Name>` a name `go test` runs as a test (`isTestFunctionName`), not `TestMain` → `removed[<i>]: <id> names no test function`; the import path matches `^github\.com/vorsar/cep(/[A-Za-z0-9._~+-]*[A-Za-z0-9_~+-])*$` → `removed[<i>]: <id> names no package of github.com/vorsar/cep` (so the repo-directory form, a space or a subtest is refused). A `py:` id is three or more dotted identifiers (module, class, method), the last starting `test` → `removed[<i>]: <id> names no test method`. (Both loaders, built: "fix(gate, tools/astequal): both map loaders refuse a test id that is not the canonical form …".)
2. `what` is `test` or `inherited-run` → `removed[<i>]: what must be test or inherited-run`; `inherited-run` only with a `py:` id → `removed[<i>]: an inherited run is Python's`.
3. `proof` has `plants` (with at most `exceptions` beside it, in rule 18.3's form and messages with `removed[<i>]`; V4-13) or exactly `covered` → `removed[<i>]: proof names plants or covered`; `covered` is `"unchanged"` → `removed[<i>]: covered must be "unchanged"`; `plants` a non-empty array of clean paths ending `.json`, each under `docs/sprints/s1-1c-13-plants/`, none twice → `removed[<i>]: plants must be a non-empty array of plant files` / `removed[<i>]: plant "<p>" is not under docs/sprints/s1-1c-13-plants/` / `removed[<i>]: plant "<p>" listed twice`.
4. No id twice → `removed[<i>]: <id> listed twice`.

**Rule 18 — `changed`.**

1. `id` as rule 17.1, with `changed[<i>]` for `removed[<i>]`; each `into[k]` likewise → `changed[<i>]: into[<k>]: <id> names no test function` / `… names no test method`.
2. `finding` non-empty with no whitespace → `changed[<i>]: finding must name one finding id`.
3. `proof` has the key `plants` and at most `exceptions` beside it → `changed[<i>]: proof names plants`; `exceptions`, when present, a non-empty array of objects with exactly `unit` (`<file>:<line>`) and `reason` (a non-empty string) → `changed[<i>]: exceptions[<k>]: reason must be a non-empty string` (and the rule-4 forms for keys; V3-2, §2.6.3); `plants` a non-empty array of clean paths ending `.json`, each under `docs/sprints/s1-1c-13-plants/`, none twice → `changed[<i>]: plants must be a non-empty array of plant files` / `changed[<i>]: plant "<p>" is not under docs/sprints/s1-1c-13-plants/` / `changed[<i>]: plant "<p>" listed twice`. Every body change carries at least one plant (settlement 13); **an exception never stands for that plant** (QA4-16): a group whose every unit is an exception has no legal plan (a plant on an exception unit is a finding, §2.6.3), so such a change comes to the owner with its exceptions or is dropped. A plant may mutate any tracked non-test data file the test reads (the owner's v4 answer 3; §5.5.3). Which units the plants must cover is the ledger's (§5.5.2, §5.5.3).
4. No id twice → `changed[<i>]: <id> listed twice`; an id in both `changed` and `removed` → `changed[<i>]: <id> is also removed` (checked before rule 19).
5. `into`: no id twice → `changed[<i>]: into[<k>]: <id> listed twice`; each `into[k]` is this entry's own id or the id of another `changed` entry of the map → `changed[<i>]: into[<k>]: <id> is not a changed entry of this map`; an entry with `into` whose only element is its own id → `changed[<i>]: into names only <id>; a body change without successors has no into`.

**Rule 19 — one kind per commit.** A map's groups (the accompanying keys `literals`, non-nets `edits` — string edits and integer `min_wants` edits alike — `kept`, `scan`, `text`, `checked` belong to no group and may ride any kind but a re-anchor: a rename or move, a merge, a removal that deletes a whole module, a split, and a body change that adds or empties a module each carry the floor edits of the rows whose file count they change, in the same commit):

| Group | Keys |
|---|---|
| rename | `go`, `py`, `files`, `packages`, `reshapes`; or `literals` alone (a string-only commit) |
| move | `moves`, no entry with `split` |
| split | Python `moves` every entry of which has a non-empty `split`, beside `removed` whose every entry is `inherited-run` |
| merge | `merges` |
| removal | `removed` (outside a split) |
| body change | `changed` |
| re-anchor | `edits`, every entry on `gate/nets.json`, and no other key but `schema` and `commit` |

Two non-empty groups → `<group a> and <group b> in one map; split the commit`, the first two in the table's order (`a rename and a move in one map; split the commit`). A split's `removed` entry that is not `inherited-run` → `removed[<i>]: a split removes inherited runs only`; `moves` and `removed` together where some `moves` entry has no `split` → `a move and a removal in one map; split the commit`. A re-anchor map with any other key → `a re-anchor map holds gate/nets.json edits only`.

The kinds stay apart so that each proof sees one change: a removal is not masked by a move (S1.1c-7's K2-del, "kept apart"); a body change never hides in a rename or move commit ([the W0 table](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table), answer 1); a renamed object is never also moved (§2.4 then needs no rename-and-move case). The split kind is the one exception, because the lost inherited runs are the split's own effect (§3.3).

**The loaders' agreed choices** (both loaders, the Go one in `rmap.go`/`rmapcheck.go`, the Python one in `gate/bench/rename_map.py`; these are the spec, and the fixtures pin them):

- **The order.** Within a rule, items run in the order written, and clauses within an item in the order written (rule 15.5: moved-and-copied, then listed twice, then two onto one, each over the entry's own `copies` only); the first failing clause decides.
- **A map's directory** (rule 2, `mapDirOf`): a path's directory matches a `mapDirs` row when it equals the row's `dir` or ends with `/` + `dir`, and the base name matches the row's pattern in full.
- **`HISTORY`'s glob semantics** (rule 11, `in_history`, `historyPathspecs`): in a `:(glob)` spec `*` and `?` stay within one directory, `**/` matches zero or more directories, a trailing `/**` everything below, `[…]` a class; a plain spec (no `:(glob)`) names a path and covers its subtree.
- **A re-anchor map** (rules 12 and 19): a map whose `edits` are non-empty and all on `gate/nets.json`, and whose groups (`go`, `py`, `files`, `packages`, `reshapes`, `moves`, `merges`, `removed`, `changed`) are all empty. Rule 12 refuses a nets edit in any other map (`edits[<i>]: gate/nets.json is edited only in the coordinator's re-anchor map`); rule 19 checks "a re-anchor map plus another key" (`literals`, `kept`, `scan`, `text`, `checked` included) first, `a re-anchor map holds gate/nets.json edits only`, before the two-groups check.
- **`copies`' shapes** (rule 4): not an array → `moves[<i>]: copies must be an array`; an element not an object → `moves[<i>]: copies[<j>]: not an object`; then `unknown key`, `missing`, `must be a string` as written.
- **Rule 14 with an empty name** (`cep_test.` or `x.`): `<at>: "" is not an identifier`; for copies `<at>` is `moves[<i>]: copies[<j>]: from` or `… to`.
- **Test ids** (rule 17.1): `go:<import path>.<Name>` splits at the last `.`, needs a non-empty path and a test function name other than `TestMain` (`isTestFunctionName`: a prefix then the end or a rune not in Unicode category Ll), else `<id> names no test function`; its import path must match `^github\.com/vorsar/cep(/[A-Za-z0-9._~+-]*[A-Za-z0-9_~+-])*$`, else `<id> names no package of github.com/vorsar/cep`; `py:` needs three or more Python identifiers (module, class, method), the last starting `test`, else `<id> names no test method` (as rule 17.1 and the built loaders, V5-8); any other prefix `id must start go: or py:`.
- **Plants** (rules 17.3, 18.3): the shape first (`plants must be a non-empty array of plant files`: every path clean and ending `.json`), then `plant "<p>" is not under docs/sprints/s1-1c-13-plants/`, then `plant "<p>" listed twice`, each over the paths in order.
- **`<k> needs schema 2`** (rule 2): the keys checked in source order, v1's lists (`literals` with `test`, integer `edits`) first, then `moves`, `merges`, `removed`, `changed`.
- **Rule 6's order:** the language of each key in source order; the first key of the other language decides.
- **Rule 12's orders:** for an integer edit, the file (`an integer edit changes a min_wants`), then `line`, then `from` ≠ `to`; for a nets edit, the map's re-anchor test first, then the field.
- **Mixed split and plain Python moves with no removal** → `a move and a split in one map; split the commit` (rule 19's groups: `move` when some entry has no `split`, `split` when some has one); **a split with no removal** is group `split` (the proof's step 5 then finds no lost id, or names each, §3.4); **a copied method without its type loads** (the proof refuses it: §2.4.4, its receiver type is neither moved nor copied).
- **`finding`** (rule 18.2): "no whitespace" is Go's `unicode.IsSpace` (`\t\n\v\f\r`, space, U+0085, U+00A0, and categories Zs, Zl, Zp).
- **`PY_MODULE`** (`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)+$`) matches the whole string (`fullmatch`).
- **§1.4's compact column** writes every Go declaration path in §1.2's grammar, directory included (`internal/runtime/runtime.TestRouterDrops`, not `runtime.TestRouterDrops`).

**Rule 21 — Go `reshapes`** (schema 2; Go only by rule 6; owner, the map-form gaps answer 2), each item in this order:

1. `dir` `.` or a clean repo-relative directory → `reshapes[<i>]: "<p>" is not a clean repo-relative directory`.
2. `from` and `to` non-empty arrays of strings → `reshapes[<i>]: from and to must be non-empty arrays of file names`; then, per element in order, a name ending `.py` → `reshapes[<i>]: reshapes is Go's; a Python module split is a test move` (checked first, QA5-7); a name that is not a `_test.go` base name with no `/` → `reshapes[<i>]: "<f>" is not a test file name`; a name starting `_` or `.`, which `go` ignores → `reshapes[<i>]: "<f>" is a file go ignores` (V5-7; fixture `invalid/reshapes-ignored-file.json`).
3. No (`dir`, name) twice across all entries' `from` lists, nor across their `to` lists → `reshapes[<i>]: <dir>/<f> listed twice` (keyed on the directory, so two packages' `helpers_test.go` may share a map, V5-9; one name in an entry's `from` and its `to` is a file that keeps part of its declarations).

**Rule 20 — `literals[].test`.** Schema 2: each element as rule 17.1 (`literals[<i>]: test[<k>]: id must start go: or py:` / `… <id> names no test function` / `… names no test method`), none twice (`literals[<i>]: test[<k>]: <id> listed twice`). Whether the ids are exactly the tests that run the literal is the proof's (§2.3a; §3 for Python).

### 1.4 The shared fixtures (`tools/astequal/testdata/renamemap/`; owned by TP, landed first in W1)

TP's first W1 commit lands these files and their `invalid.txt` lines; TG's A-tests (§8 A) and the Python twins (§8.0) read them and are written after it. `valid/*.json` must load; `invalid/*.json` must fail with the message on its line of `invalid.txt` (the harness, `rmap_test.go:79`, `:127`, reads new files unchanged). Each fixture is `"schema": 2` unless it says otherwise.

**Retired and moved.** One v1 fixture now loads: `invalid/schema-2.json` (`"schema": 2` with a plain rename, expecting `schema must be 1`, `invalid.txt:52`) moves byte-equal to `valid/v2-plain-rename.json`, its `invalid.txt` line deleted in the same commit. `invalid/changed-no-plants.json` stays invalid, with rule 18.3's message (settlement 13). The fixture names below are the ones the Python twins read (`LoadMapTest`, §8.0); one name, one file.

| File | Content (compact) | Expect |
|---|---|---|
| `valid/v2-plain-rename.json` | the old `invalid/schema-2.json`'s bytes | loads |
| `valid/v2-move.json` | §1.2's Go move | loads |
| `valid/v2-move-internal-external.json` | `from` = `to` = `internal/runtime`, `decls` `["internal/runtime/runtime.TestRouterDrops"]`, `qualifiers` `{"runtime": "runtime"}` | loads |
| `valid/v2-move-into-package.json` | `internal/playback` → `internal/runtime`, `decls` `["internal/playback/playback_test.TestSendPayloadErrors"]`, `qualifiers` `{"runtime": ""}` | loads |
| `valid/v2-move-with-timing-literal.json` | the playback move plus `literals` `[{"file": "gate/timing.json", "from": "internal/playback", "to": "internal/runtime", "line": 3}]` | loads |
| `valid/v2-pymove-copy.json` | §1.2's Python copy | loads |
| `valid/v2-pymove-repoint.json` | `decls` `["wrapper"]`, `copies` `[]` | loads |
| `valid/v2-split-with-inherited-runs.json` | §1.2's split map (copy with `split`, one inherited-run `removed`) | loads |
| `valid/v2-merge.json` | §1.2's merge | loads |
| `valid/v2-removed-covered.json` | one `go:` id, `covered` | loads |
| `valid/v2-removed-plants.json` | one `py:` id, `test`, one plant under `docs/sprints/s1-1c-13-plants/` | loads |
| `valid/v2-changed-split.json` | §1.2's body change (`into` the old id and one new id) | loads |
| `valid/v2-removed-with-floor-edits.json` | a removal plus registry and law integer `min_wants` edits 46 → 45 (G3-13's whole-module removal shape) | loads |
| `valid/v2-changed-split-with-floor-edits.json` | §1.2's body change plus a pair of integer floor edits | loads |
| `valid/v2-test-rename.json` | `go`: `{"pkg": "github.com/vorsar/cep/internal/runtime_test", "object": "TestBkEmitOnUnknownStreamCrashesProcess", "to": "TestEmitOnAnUnknownStreamIsCounted"}` | loads |
| `valid/v2-literals-only.json` | one `literals` entry, nothing else | loads |
| `valid/v2-literal-test-key.json` | a `literals` entry with `"test": ["go:github.com/vorsar/cep/internal/runtime.TestDrainBarrier"]` | loads |
| `valid/v2-literal-test-list.json` | the same with two `go:` ids | loads |
| `valid/v2-reanchor.json` | §1.2's re-anchor | loads |
| `valid/v2-integer-floor.json` | §1.2's last example | loads |
| `valid/v1-still-loads.json` | `valid/go-minimal.json`'s bytes | loads |
| `valid/v1-checked-live-doc-still-loads.json` | `"schema": 1`, a rename, `checked` `["docs/development/testing.md"]` | loads |
| `invalid/v1-moves.json` | `"schema": 1` with `moves` | `moves needs schema 2` |
| `invalid/v1-literal-test-key.json` | `"schema": 1`, a `literals` entry with `test` | `literals[0]: unknown key "test"` |
| `invalid/v1-integer-edit.json` | `"schema": 1`, a registry `min_wants` edit with integers | `edits[0]: from must be a string` |
| `invalid/v1-nets-test-field.json` | `"schema": 1`, a nets edit on `test` | `edits[0]: field test is not editable in a rename` |
| `invalid/schema-3.json` | `"schema": 3` | `schema must be 1 or 2` |
| `invalid/checked-live-doc.json` | a rename, `checked` `["docs/development/testing.md"]` | `checked[0]: docs/development/testing.md is live; fix the leftover or keep it` |
| `invalid/moves-not-array.json` | `"moves": {}` | `moves must be an array` |
| `invalid/moves-extra-key.json` | `moves[0]` adds `"why"` | `moves[0]: unknown key "why"` |
| `invalid/moves-no-decls.json` | `moves[0]` without `decls` | `moves[0]: missing "decls"` |
| `invalid/moves-empty-decls.json` | Go move, `"decls": []` | `moves[0]: decls must name what the move moves` |
| `invalid/moves-qualifiers-number.json` | `"qualifiers": {"cep": 1}` | `moves[0]: qualifiers must be an object of strings` |
| `invalid/moves-copy-extra-key.json` | `copies[0]` adds `"kind"` | `moves[0]: copies[0]: unknown key "kind"` |
| `invalid/moves-dir-dotdot.json` | `"from": "../x"` | `moves[0]: "../x" is not a clean repo-relative directory` |
| `invalid/moves-path-not-ident.json` | `decls` `["cep_test.9x"]` | `moves[0]: decls[0]: "9x" is not an identifier` |
| `invalid/moves-member-of-member.json` | `decls` `["cep_test.T.M.x"]` | `moves[0]: decls[0]: cep_test.T.M.x names a member of a member; name the top-level declaration` |
| `invalid/moves-decl-elsewhere.json` | `from` `.`, `decls` `["internal/plan/plan_test.TestX"]` | `moves[0]: decls[0]: internal/plan/plan_test.TestX is not in .` |
| `invalid/moves-copy-to-elsewhere.json` | a copy `to` in `from` | `moves[0]: copies[0]: to cep_test.fcNew is not in conformance/scenario` |
| `invalid/moves-decl-twice.json` | one decl twice | `moves[0]: decls[1]: cep_test.fcAB listed twice` |
| `invalid/moves-decl-two-moves.json` | one decl in two moves | `moves[1]: decls[0]: cep_test.fcAB is moved twice` |
| `invalid/moves-moved-and-copied.json` | a copy whose `from` is a decl | `moves[0]: copies[0]: cep_test.fcAB is both moved and copied` |
| `invalid/moves-two-copies-onto-one.json` | two copies, one `to` | `moves[0]: copies[1]: two objects copy onto conformance/scenario/scenario_test.fcNew` |
| `invalid/moves-method-alone.json` | `decls` `["cep_test.fcFuncSink.Write"]` only | `moves[0]: decls[0]: cep_test.fcFuncSink.Write moves a method without its type` |
| `invalid/moves-qualifier-key.json` | `"qualifiers": {"9": ""}` | `moves[0]: qualifiers: "9" is not a package name` |
| `invalid/moves-qualifier-value.json` | `"qualifiers": {"cep": "a.b"}` | `moves[0]: qualifiers: "a.b" is not a qualifier` |
| `invalid/moves-same-dir-two-packages.json` | `from` = `to`, decls in `runtime` and `runtime_test` | `moves[0]: decls[1]: a move within internal/runtime moves one package's declarations` |
| `invalid/moves-go-split.json` | Go move with `"split": ["T"]` | `moves[0]: split is Python's` |
| `invalid/moves-mixed-sides.json` | `from` `gate.runner.tests.test_x`, `to` `gate/runner` | `moves[0]: from and to must both be Go directories or both Python modules` |
| `invalid/pymoves-same-module.json` | `from` = `to` | `moves[0]: from and to are the same module` |
| `invalid/pymoves-empty.json` | `decls` `[]`, `copies` `[]` | `moves[0]: decls and copies are both empty` |
| `invalid/pymoves-decl-not-ident.json` | `decls` `["a.b"]` | `moves[0]: decls[0]: "a.b" is not an identifier` |
| `invalid/pymoves-copy-module.json` | a copy `from` naming another module | `moves[0]: copies[0]: from "gate.x.tests.test_y:wrapper" is not gate.runner.tests.test_rows_go:<name>` |
| `invalid/pymoves-moved-and-copied.json` | `wrapper` in `decls` and a copy of `wrapper` | `moves[0]: copies[0]: wrapper is both moved and copied` |
| `invalid/pymoves-qualifiers.json` | `"qualifiers": {"a": ""}` | `moves[0]: qualifiers is Go's` |
| `invalid/pymoves-split-not-copied.json` | `"split": ["Other"]` | `moves[0]: split[0]: Other is not copied` |
| `invalid/split-removes-a-test.json` | the split map with `"what": "test"` | `removed[0]: a split removes inherited runs only` |
| `invalid/merges-other-package.json` | keep in `plan_test`, drop in `plan` | `merges[0]: drop[0]: internal/plan/plan.strValue is not in internal/plan/plan_test` |
| `invalid/merges-keep-dropped.json` | keep in its own `drop` | `merges[0]: internal/plan/plan_test.strV is both kept and dropped` |
| `invalid/merges-twice.json` | one drop in two merges | `merges[1]: drop[0]: internal/plan/plan_test.strValue is merged twice` |
| `invalid/merges-method.json` | `drop` `["internal/plan/plan_test.T.M"]` | `merges[0]: internal/plan/plan_test.T.M is a method; merge its type's callers by hand` |
| `invalid/removed-bad-prefix.json` | `"id": "TestX"` | `removed[0]: id must start go: or py:` |
| `invalid/removed-not-a-test.json` | `go:…/plan.helper` | `removed[0]: go:github.com/vorsar/cep/internal/plan.helper names no test function` |
| `invalid/removed-testmain.json` | `go:…/plan.TestMain` | `removed[0]: go:github.com/vorsar/cep/internal/plan.TestMain names no test function` |
| `invalid/removed-py-not-test.json` | `py:a.B.setUp` | `removed[0]: py:a.B.setUp names no test method` |
| `invalid/removed-what.json` | `"what": "case"` | `removed[0]: what must be test or inherited-run` |
| `invalid/removed-inherited-go.json` | `go:` id, `inherited-run` | `removed[0]: an inherited run is Python's` |
| `invalid/removed-proof-both.json` | `proof` with `plants` and `covered` | `removed[0]: proof names plants or covered` |
| `invalid/removed-covered-word.json` | `"covered": "same"` | `removed[0]: covered must be "unchanged"` |
| `invalid/removed-plants-empty.json` | `"plants": []` | `removed[0]: plants must be a non-empty array of plant files` |
| `invalid/removed-twice.json` | one id twice | `removed[1]: go:github.com/vorsar/cep/internal/validate.TestValidCorpus listed twice` |
| `invalid/changed-no-proof.json` | `changed[0]` without `proof` | `changed[0]: missing "proof"` |
| `invalid/changed-covered.json` | `"proof": {"covered": "unchanged"}` | `changed[0]: proof names plants` |
| `invalid/changed-plants-not-array.json` | `"proof": {"plants": "x.json"}` | `changed[0]: plants must be a non-empty array of plant files` |
| `invalid/changed-finding-space.json` | `"finding": "G8 41"` | `changed[0]: finding must name one finding id` |
| `invalid/changed-also-removed.json` | one id in `changed` and `removed` | `changed[0]: go:github.com/vorsar/cep/internal/expr.TestCompareNulls is also removed` |
| `invalid/changed-into-unlisted.json` | `into` names an id with no entry | `changed[0]: into[1]: go:github.com/vorsar/cep/internal/expr.TestCompareNullsOrdering is not a changed entry of this map` |
| `invalid/changed-into-self-only.json` | `into` `[<own id>]` | `changed[0]: into names only go:github.com/vorsar/cep/internal/expr.TestCompareNulls; a body change without successors has no into` |
| `invalid/changed-into-empty.json` | `"into": []` | `changed[0]: into must be a non-empty array of test ids` |
| `invalid/literal-test-not-id.json` | `"test": ["TestX"]` | `literals[0]: test[0]: id must start go: or py:` |
| `invalid/literal-test-string.json` | `"test": "go:github.com/vorsar/cep/internal/runtime.TestDrainBarrier"` | `literals[0]: test must be a non-empty array of test ids` |
| `invalid/literal-test-empty.json` | `"test": []` | `literals[0]: test must be a non-empty array of test ids` |
| `invalid/v2-floor-edit-on-a-string-field.json` | an integer edit on `/rows/0/timeout_s` | `edits[0]: an integer edit changes a min_wants` |
| `invalid/v2-floor-edit-not-an-integer.json` | `"from": 86, "to": "85"` | `edits[0]: from and to must both be strings or both non-negative integers` |
| `invalid/integer-edit-line.json` | an integer edit with `"line": 1` | `edits[0]: an integer edit has no line` |
| `invalid/nets-edit-in-a-move.json` | a move and a nets `pkg` edit | `edits[0]: gate/nets.json is edited only in the coordinator's re-anchor map` |
| `invalid/reanchor-with-literals.json` | nets edits and a `literals` entry | `a re-anchor map holds gate/nets.json edits only` |
| `invalid/kinds-rename-move.json` | one `go` and one `moves` entry | `a rename and a move in one map; split the commit` |
| `invalid/kinds-move-changed.json` | `moves` and `changed` | `a move and a body change in one map; split the commit` |
| `invalid/kinds-merge-removal.json` | `merges` and `removed` | `a merge and a removal in one map; split the commit` |
| `invalid/two-languages-v2.json` | a Go `moves` entry and a `py:` `removed` | `a map renames in one language; split the commit` |
| `invalid/changed-no-plants.json` | `"proof": {"plants": []}` (restored: every body change carries at least one plant, settlement 13) | `changed[0]: plants must be a non-empty array of plant files` |
| `invalid/removed-plant-outside-dir.json` | `"plants": ["docs/sprints/x.json"]` | `removed[0]: plant "docs/sprints/x.json" is not under docs/sprints/s1-1c-13-plants/` |
| `invalid/changed-plant-outside-dir.json` | the same on a `changed` entry | `changed[0]: plant "docs/sprints/x.json" is not under docs/sprints/s1-1c-13-plants/` |
| `invalid/merges-not-array.json` | `"merges": {}` | `merges must be an array` |
| `invalid/removed-entry-not-object.json` | `"removed": ["x"]` | `removed[0]: not an object` |
| `invalid/moves-decls-not-strings.json` | `"decls": [1]` | `moves[0]: decls must be an array of strings` |
| `invalid/merges-drop-empty.json` | `"drop": []` | `merges[0]: drop must be a non-empty array of strings` |
| `invalid/moves-split-string.json` | a Python move with `"split": "Scan"` | `moves[0]: split must be a non-empty array of strings` |
| `invalid/changed-into-string.json` | `"into": "go:github.com/vorsar/cep/internal/expr.TestCompareNulls"` | `changed[0]: into must be a non-empty array of test ids` |
| `invalid/removed-proof-not-object.json` | `"proof": []` | `removed[0]: proof must be an object` |
| `invalid/changed-finding-number.json` | `"finding": 41` | `changed[0]: finding must be a string` |
| `invalid/moves-copy-twice.json` | one Go copy listed twice | `moves[0]: copies[1]: listed twice` |
| `invalid/pymoves-decl-twice.json` | `decls` `["wrapper", "wrapper"]` | `moves[0]: decls[1]: wrapper listed twice` |
| `invalid/pymoves-split-twice.json` | `"split": ["Scan", "Scan"]` | `moves[0]: split[1]: Scan listed twice` |
| `invalid/changed-into-twice.json` | one `into` id twice | `changed[0]: into[1]: go:github.com/vorsar/cep/internal/expr.TestCompareNulls listed twice` |
| `invalid/changed-plant-twice.json` | one plant path twice | `changed[0]: plant "docs/sprints/s1-1c-13-plants/G5-7.json" listed twice` |
| `invalid/removed-plant-twice.json` | one plant path twice | `removed[0]: plant "docs/sprints/s1-1c-13-plants/G5-7.json" listed twice` |
| `invalid/changed-twice.json` | one id in two `changed` entries | `changed[1]: go:github.com/vorsar/cep/internal/expr.TestCompareNulls listed twice` |
| `invalid/literal-test-twice.json` | one id twice in `test` | `literals[0]: test[1]: go:github.com/vorsar/cep/internal/runtime.TestDrainBarrier listed twice` |
| `invalid/changed-into-not-a-test.json` | `into` `[<own id>, "go:github.com/vorsar/cep/internal/expr.helper"]` | `changed[0]: into[1]: go:github.com/vorsar/cep/internal/expr.helper names no test function` |
| `invalid/literal-test-not-a-test.json` | `"test": ["go:github.com/vorsar/cep/internal/runtime.helper"]` | `literals[0]: test[0]: go:github.com/vorsar/cep/internal/runtime.helper names no test function` |
| `invalid/moves-path-unclean-dir.json` | `decls` `["internal//plan/plan_test.TestX"]` | `moves[0]: decls[0]: "internal//plan" is not a clean repo-relative path` |
| `invalid/moves-copy-from-elsewhere.json` | a copy whose `from` lies in `to` | `moves[0]: copies[0]: from conformance/scenario/scenario_test.fcNew is not in .` |
| `invalid/pymoves-copy-to-module.json` | a copy `to` naming another module | `moves[0]: copies[0]: to "gate.x.tests.support_y:wrapper" is not gate.runner.tests.support_rows:<name>` |
| `invalid/pymoves-two-copies-onto-one.json` | two copies, one `to` | `moves[0]: copies[1]: two objects copy onto gate.runner.tests.support_rows:wrapper` |
| `invalid/kinds-move-removal.json` | a Go move and a `test` removal | `a move and a removal in one map; split the commit` |
| `invalid/split-beside-a-plain-move.json` | one `split` entry, one plain Python move, inherited-run removals | `a move and a removal in one map; split the commit` |


Two more tests in each language (Go names here; §8.0 names the Python twins): `TestRenameMapCommittedV2MapsLoad` loads every `docs/sprints/s1-1c-13-renames/*.json`, each matching its row's pattern and schema; `TestRenameMapDirDecidesTheSchema` writes a schema-1 map under a temporary `…/s1-1c-13-renames/` and expects `a map under docs/sprints/s1-1c-13-renames/ is schema 2`, and a schema-2 map under `…/s1-1c-12-renames/` and expects `… is schema 1`.

### 1.5 The seam: what each proof and tool reads from the map

*Both halves' seam tables, joined. Every tool of §3–§5 runs from the pinned proof build (D15): the proof worktree at PR 1's tip, its Go binary built there, with the lane repository as the working directory. The rows marked seam 1–5 were the Python side's questions to the map; each is answered by the form given here.*

| Item | The form | Defined in | Read in |
|---|---|---|---|
| map path, schema | `docs/sprints/s1-1c-13-renames/<lane>-<n>.json`, `"schema": 2`; S1.1c-12's schema-1 maps under `docs/sprints/s1-1c-12-renames/` load and prove exactly as before (§2.11's replay) | §1.1, rule 2 | §3, §4, §5 |
| the group (rule 19) | Go `(*renameMap).kind`; Python `rename_map.map_group(rmap) -> str`, one of `"rename"`, `"move"`, `"merge"`, `"removal"`, `"body change"`, `"split"`, `"re-anchor"`; the group selects the compare and the ledger's commit kind | §1.3 rule 19 | §2.3, §3.1, §5.4 |
| seam 1: the split group | Python `moves` every entry of which has a non-empty `split`, beside `removed` entries every one of which is `"what": "inherited-run"`: one group, `"split"`; every other `moves` + `removed` mix refused | §1.2, §1.3 rules 6, 16, 19 | §3.3, §3.4, `map_group` |
| seam 2: integer `edits` | v1's pointer form, `{"file", "pointer": "/rows/<i>/min_wants" \| "/instruments/<j>/min_wants", "from": <int>, "to": <int>}` (settlement 10: "field `min_wants`" is the pointer's last token); a registry edit paired with the law edit of the same row; it rides every kind but a re-anchor (rule 19); the coordinator writes it (settlement 8) | §1.2, §1.3 rules 4, 12, 19, §2.3b | the Python loader's twin; §3.7's floors; §6.6 |
| Python `moves` | an entry is Python when **both** `from` and `to` match `^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)+$` (two or more identifiers; settlement 2), so the Go root `.` never reads as Python; `decls` bare identifiers (top-level names of `from`); `copies[]` `{"from": "<module>:<name>", "to": "<module>:<name>"}`; optional `split: ["<Class>", …]`; `decls` empty only when `copies` is not; `qualifiers` absent or `{}` | §1.2, rules 6, 16 | §3.3, §3.4; Go `isPyModule`, Python `rename_map` |
| seam 3: `literals[].test` | schema 2 only: a non-empty array of test ids — one id for a literal inside one test's body; every test that reaches it for a literal in a helper or a package-level (module-level) table; each proof refuses a `test` that is not what it derives | §1.2, rules 4, 20, §2.3a | §3.9, §4.3, §5.3 (open point J-1) |
| `changed[]` | `id`, `finding`, `proof.plants`, and `into` (the successors of a split or a merge of tests; absent for a change that keeps one test's id); `into` ids are entries of the same map | §1.2, rule 18, §2.6.2 | §3.6, `id_map_of` (old → successors), §4.4's timing rule, §5.5, §5.8's spellings |
| `removed[]` | `id`, `what` (`test` or `inherited-run`), `proof` (`{"plants": […][, "exceptions": […]]}` or `{"covered": "unchanged"}`) | §1.2, rule 17, §2.6.1 | §3.5, §5.5, §5.6 |
| `reshapes[]` | `dir`, `from`, `to` (Go file names of one package directory); test ids unchanged | §1.2, rule 21, §2.3c | `id_map_of` (no id change), §5.8 (each deleted `from` path a spelling), §5.4 (rename kind) |
| Python test move (`moves[]`, `to` a test module) | `from`, `to`, `decls`, `copies` | §1.2, rule 16.7–16.9 | §3.3a, `id_map_of` (`py:<A>.C.<m>` → `py:<B>.C.<m>`), §3.8's pairs, §5.4 (move kind) |
| seam 5: at least one plant | rule 18.3 refuses `"plants": []` on every entry (settlement 13); the ledger requires a plant per touched unit, per kept unit when the group's statement sequence differs, per lost subtest, and per added unit no plant names as its successor | §1.3 rule 18, §2.6.3 | §5.5.2, §5.5.3 |
| seam 4: the assertion units | for a `changed` or `removed` Go map, `astequal -renames` prints with exit 0 too one line per unit (§2.6.3): `astequal: touched <go test id> <file>:<line>` (before side), `astequal: added <go test id> <file>:<line>` (after side), `astequal: kept <go test id> <file>:<line> as <go test id> <file>:<line>` (a unit whose text survives, before → after), each ending ` reported in <file>:<from>-<to>[,<file>:<from>-<to>…]` when the unit calls an assertion helper with no `t.Helper()`; and per group whose statement sequence differs, `astequal: computation <go test id>: <n> statements that are not assertions differ`; the exact forms are pinned by the goldens under `tools/astequal/testdata/lines/` (§2.6.3), and the ledger refuses a line it cannot parse (§5.5.3) | §2.6.1 item 5, §2.6.3 | §5.5's plant matching (Python's computed by the ledger) |
| `race-repeat … deferred` | §2.4.8's line at the first move into a new test package | §2.4.8 | §5.4's deferral check (settlement 14): the next commit is §7.6b's registration |
| the narrowed `checked` | rule 11, schema 2 only; Go `historyPathspecs`, Python `rename_map.HISTORY` | §1.3 rule 11 | §5.9's `HISTORY`, pinned equal |
| comment-only commits | Go: `astequal`'s plain mode, which holds per file the ordered list of directive comments equal (§2.9: the suppression grammar's Go forms, `//line`, `//export`, `//go:build`, `// +build` and the generated-file marker), keeps `//go:` directives, and keeps an Example's `// Output:` / `// Unordered output:` comment as code (`canon.go`'s `exampleOutputs`) | §2.9 | §5.7; §5.11's skip of the suppression grammar |
| covered form | the one Go definition | §2.7 | §5.6 |
| the coordinator's path sets | X1, X2 (§7.6), §7.6b, §7.6c | §7.6–§7.6c | §5.4's row-registration and re-anchor kinds |
| `vcs.revision` of the proof build | `go version -m <proof-bin>` | §2.1 | §5.12's `--collect` |

**Test ids** (one form everywhere: maps, the sidecar, plant files, the tools' output). Go: `go:<import path>.<Name>` as `go test -list` prints the package (the external test package folded into its directory's import path; the root `go:github.com/vorsar/cep.<Name>`; the second module's packages start `github.com/vorsar/cep/gate/proofs/`). Python: `py:<dotted id>` as `unittest.TestCase.id()` gives it. `testlist.canonical_id` (§4.3) refuses any other form, the repo-directory form `go:internal/runtime.TestX` included.

## 2. The Go proof — `tools/astequal`'s new modes

*Extends S1.1c-12's note §2 (the `-renames` mode, its object keys, scope rules, token rule, rules J/N/G/R/T, leftover scan, refusal list). GitNexus (index of this tree): `impact(compareRenamedSides, upstream)` = **HIGH** (`compareRenamed`, `compareRevisionSides`, `run`, `main`); `impact(compareRewritten, upstream)` = **CRITICAL** (also reached from `judgeNets` through `renamedMutantComparer`); `impact(compareRevisionSides, upstream)` = LOW (`runRenames` only). So the design leaves both HIGH and CRITICAL functions untouched and branches one level up, in `compareRevisionSides`: a schema-1 map and a schema-2 rename go through `compareRenamedSides` exactly as today; every other schema-2 kind has its own compare built from v1's parts (§2.3). Every existing test of the package stays green unchanged, except the one fixture §1.4 moves.*

### 2.1 Command lines

```
astequal -renames <map.json> <before-rev> [<after-rev>]     (reads v1 and v2 maps; a v2 map's kind picks the compare, §2.3)
astequal -covered <map.json> <before-rev> [<after-rev>]     (new: K2-del's covered-statement form, §2.7)
astequal <before-rev> [<after-rev>] [<paths>]               (the plain mode: comment-only commits, §2.9)
```

`runMode` (`tools/astequal/main.go:89`) gains `case "-covered": return runCovered(dir, args[1:], stdout, stderr), true`; its usage line `usage: astequal -covered <map.json> <before-rev> [<after-rev>]`, exit 2. The pinned proof build (D15) is S1.1c-12 §2.1's, built from PR 1's tip; a shard's result names its `vcs.revision` as `go version -m <proof-bin>` prints it (§5.12's `--collect`; no new mode).

### 2.2 Files (all `package main`, `tools/astequal/`; no new package, no exported name, no ARCHITECTURE §3 line)

| File | Holds |
|---|---|
| `rmap.go` (edited) | `renameMap` gains `moves []testMove`, `merges []testMerge`, `removed []removedTest`, `changed []changedTest`; `literalEdit` gains `tests []string`; `lawEdit` gains `fromInt, toInt int; isInt bool`; `mapLists` gains the four keys; `topKeysRefusal`, `entrySchema`, `valueTypeRefusal`, `convertMap`, `convertEdits` widened (§1.3 rules 2, 4) |
| `rmapcheck.go` (edited) | rules 5, 6, 11, 12 amended; `historyPathspecs`; `goMovesRefusal`, `pyMovesRefusal`, `mergesRefusal`, `removedRefusal`, `changedRefusal`, `kindsRefusal`, `literalTestsRefusal` (rules 14–20) |
| `testobject.go` (new) | `testObject`, `parseTestObject`, `testID`, `parseTestID`, `isPyModule` |
| `mapdirs.go` (new) | `mapDirs`, `mapDirOf` (§1.1); `renameMapDir`, `renameMapName` deleted, their uses (`isRenameMap`, `loadRenameMap`'s name check) read `mapDirOf` |
| `kinds.go` (new) | `mapKind`, `(*renameMap).kind`, `compareKindSides`, `exemptions`, `compareUnderExemptions`, `judgeKindOtherFiles`, `accountedPaths` (§2.3) |
| `renames.go` (edited) | `compareRevisionSides`: the branch of §2.3 (four lines), and the v2 post-steps for a schema-2 rename |
| `scope.go`, `testfuncs.go` (edited) | `scopeJudgement` gains `schema int`, set by `scopeRefusals` from `m.schema`; `testFunctionRefusal` reads it (§2.3a) |
| `others.go` (edited) | `renamePairs` adds each Go move's differing directory elements (§2.4.8); nothing else |
| `lawfiles.go` (edited) | `(*ruleJFile).applyEdit` handles an integer edit (§2.3b); `minWantsPairRefusals` (new) |
| `runpatterns.go` (new) | the run-pattern rule (§2.3a) |
| `literaltests.go` (new) | the `literals[].test` check (§2.3a) |
| `refgraph.go` (new) | `referenceGraph`, the test-file reference graph with methods counted as their receiver type (§2.6) |
| `harness.go` (new) | `harnessOf`, `packageRelative`, the move harness (§2.4.7) and the removal and body-change harness refusal (§2.6) |
| `assertions.go` (new) | `assertionStatements`, `assertionText`, the touched and added sets (§2.6.3) |
| `directivelist.go` (new) | `directiveComments`, `directiveListDiffers` (§2.9) |
| `testmoves.go` (new) | K5: resolution, closure map κ, pairwise compare, qualifiers, internal/external (§2.4.1–§2.4.6) |
| `testmoves_rows.go` (new) | the row kinds (§2.4.8) |
| `testmoves_paths.go` (new) | path literals and directory-dependent calls (§2.4.9) |
| `merges.go` (new) | the merge kind (§2.5) |
| `removals.go` (new) | the removal and body-change kinds (§2.6) |
| `covered.go` (new) | `runCovered`, `coveredVerdict` (§2.7) |
| `netsrule.go` (edited) | rule N under schema 2: the re-anchor pairs and the every-net-names-a-test check (§2.8) |
| `main.go` (edited) | `runMode`'s `-covered` case; the plain mode's directive-list check (§2.9) |
| `testobject_test.go`, `kinds_test.go`, `runpatterns_test.go`, `literaltests_test.go`, `testmoves_test.go`, `harness_test.go`, `merges_test.go`, `removals_test.go`, `assertions_test.go`, `covered_test.go`, `netsreanchor_test.go`, `directivelist_test.go`, `replay_test.go` (new) | §8's Go cases |

### 2.3 Dispatch: one compare per kind (`kinds.go`, `renames.go`)

```go
// mapKind is a map's one kind (design note §1.3 rule 19). A schema-1 map is kindRename.
type mapKind int

const (
	kindRename     mapKind = iota // go, py, files, packages, or literals alone
	kindMove                      // Go moves
	kindPyMove                    // Python moves: renamecheck's, refused here
	kindSplit                     // Python moves with split and the inherited runs they remove: renamecheck's
	kindMerge                     // merges
	kindRemoval                   // removed
	kindBodyChange                // changed
	kindReanchor                  // edits on gate/nets.json alone
)

// kind returns the map's kind; the loader's rule 19 has already refused a map of two.
func (m *renameMap) kind() mapKind
```

**`compareRevisionSides`** (`renames.go:75`) keeps its loading and, where it now calls `compareRenamedSides(b, a, m, fset)`, branches. The branch sits after `renamesVerdict`'s map load, mode and work-tree checks (`renames.go:46-74`, which hold for every kind) and before any v1 compare, so `judgeOtherFiles` and `unpairedPaths` never see a kind commit: git's diff runs with renames off (`changedPaths`, `typed.go:190-192`, `--no-renames`), so a moved file is a delete plus an add, which `unpairedPaths` (`others.go:189`) refuses with exit 2 — the coordinator's spike ran v1 `-renames` on two real moves and got exactly that:

```go
	if m.schema == 2 && m.kind() != kindRename {
		v, err := compareKindSides(b, a, m, fset)
		if err != nil {
			return verdict{}, renamesErrorAt(err, b, before, revisionName(after))
		}
		nameRevisions(v.refused, before, after)
		return v, nil
	}
```

A schema-2 rename continues down today's path unchanged (`compareRenamedSides`, the leftover scan, `afterTreeRefusals`) but for §2.3c's `reshapes` wiring, and then `renameV2Checks` (§2.3a) appends its lines when nothing is refused. A Python kind (`kindPyMove`, `kindSplit`), or any non-rename kind whose map names Python (a `py:` id in `removed` or `changed`, a Python `moves` entry; as built), reaching astequal → **2** `a Python map is renamecheck's`.

**`compareKindSides`** (`kinds.go`) is the pipeline of every non-rename kind:

```go
// compareKindSides proves a schema-2 map of one kind other than rename: both sides type-checked with one file set, the
// kind's own steps, the other changed files judged by v1's rules with the kind's added and deleted test files taken
// out, the directive lists of the changed Go files, and one canonical compare of every directory holding a changed .go
// file under the kind's exemptions. Refusals print first (exit 2); differing lines are exit 1.
func compareKindSides(before, after side, m *renameMap, fset *token.FileSet) (verdict, error)
```

Steps, in order:

1. `before.fileSet, after.fileSet = fset, fset`; every changed `.go` path ends `_test.go` → else **2** `<kind>: <path> is not a test file; a <kind> changes test files only` (a re-anchor: no `.go` path at all → else **2** `re-anchor: <path> is not gate/nets.json or its map`).
2. `bc, err := checkSide(before, fset)`; `ac, err := checkSide(after, fset)` (`renamed.go:94`; a type error is the error, as today).
3. A `literals` entry on a `.go` file → **2** `literals[<i>]: a Go literal changes only in a rename or string-only commit` (the kind pipeline applies no Go literal; `literals` on a data file, such as `gate/timing.json`, is rule T's in step 4). Then the kind's steps: `compareTestMoves` (§2.4), `compareMerges` (§2.5), `compareRemovals` / `compareChanged` (§2.6), `compareReanchor` (§2.8). Each returns `(ex exemptions, printed, differ, refused []string)`.
4. `others := judgeKindOtherFiles(before, after, m, ex.accounted)` — the v1 judgement of every other changed path (rules T, J, N, the Python-owned and golden refusals), unchanged:

```go
// judgeKindOtherFiles is judgeOtherFiles with the added and deleted _test.go files and the plant files the kind accounts
// for taken out of both sides' changed lists, so unpairedPaths refuses only a path the map does not explain; every other path is judged
// by v1's rule for it.
func judgeKindOtherFiles(before, after side, m *renameMap, accounted map[string]bool) otherFilesJudgement {
	drop := func(p string) bool { return accounted[p] }
	before.changed = slices.DeleteFunc(slices.Clone(before.changed), drop)
	after.changed = slices.DeleteFunc(slices.Clone(after.changed), drop)
	return judgeOtherFiles(before, after, m)
}
```

   A changed path whose v1 kind is rule G (`api/exports.golden`) or rule R (a regenerated golden) → **2** `<kind>: <path> is regenerated only in a rename commit`.
5. `directiveListDiffers` over every changed `.go` file present at both sides (§2.9).
6. `compareUnderExemptions(bc, ac, before, after, ex)`:

```go
// exemptions are what a kind's own steps have proven, so the whole compare skips them: declarations (canonical keys)
// that may be absent after, added after, or differ; the added or deleted _test.go files every declaration of which is
// accounted for; the symbolic-key rewrite of the before side (the move's κ, a merge's drop → keep); and whether go
// test's run order is judged.
type exemptions struct {
	absentAfter, addedAfter, mayDiffer map[string]bool // canonical declaration keys, "<ctx>: <decl key>"
	accounted                          map[string]bool // repo paths
	beforeKey                          func(string) string
	orderSkip                          map[string]bool // test function keys left out of both run orders
}

// compareUnderExemptions is compareRewritten's compare for a schema-2 kind: the directories holding a changed .go file,
// both sides rewritten to symbolic keys (the before side's then passed through ex.beforeKey), the canonical forms with
// the exempt declarations taken out, non-blank imports not compared (each side's type check already holds every import
// used), and compareCanon on the rest; a differing run order of the tests left after ex.orderSkip is a refusal when
// nothing else differs.
func compareUnderExemptions(bc, ac *typeCheckedSide, before, after side, ex exemptions) (differ, refused []string)
```

It calls `comparedPackageDirs(bc, changed, nil)` (`compare.go:62`; no targets, so only the directories holding a changed `.go` file), `rewriteToSymbolicKeys` (`compare.go:96`) with `newSymbolicKeyer(c, map[string]string{})` at both sides, then `remapKeys(b, ex.beforeKey)` (new, `kinds.go`: sets each rewritten identifier's `Name` to `ex.beforeKey(Name)`; `nil` is identity), `canonicalForm` (`compare.go:166`), deletes the exempt keys, deletes every `<ctx>: import …` key whose texts hold no blank or dot import, deletes a directory's head key when every context the head names at the side lacking it is a context whose files are all `accounted`, and runs `compareCanon` (`main.go:251`). The order check is `kindOrderRefusals(b, a, dirs, ex.orderSkip)` (new, `kinds.go`): `orderRefusals`' compare (`order.go:28`) over `(*rewrittenSide).packageOrders` (`order.go:50`, reused) with the skipped keys removed from both sides' lists, message `package <p>: <kind> order differs` as v1's. A differing key prints `<key> differs` and `renamedIdentifierLines` as v1 does. **Nothing of `compareRewritten`, `compareRenamedSides`, `judgeOtherFiles` or `unpairedPaths` changes; the rename path's one change is §2.3c's `reshapes` wiring (TG-a's step 2, in `renamed.go` and `compare.go`).**

The exemptions per kind (each kind's section gives the rules that fill them):

| Kind | `absentAfter` | `addedAfter` | `mayDiffer` | `accounted` (added/deleted `_test.go`) | `beforeKey` | `orderSkip` |
|---|---|---|---|---|---|---|
| move | each moved declaration at its `from` key | each moved declaration at its `to` key; each copy's `to` when absent before | none (moved and copied declarations are compared pairwise, §2.4.6) | a deleted file every declaration of which is in `decls`; an added file every declaration of which is a moved declaration's after place or a copy's `to` | κ (§2.4.4) | the moved test functions (their after keys), so the tests left in `from` and those already in `to` keep their order |
| merge | each `drop` | none | none | a deleted file every declaration of which is a `drop` | each drop's key → keep's | none |
| removal | each removed test and each declaration accepted under §2.6.1 item 3 | none | none | a deleted file every declaration of which is absent under this row; each plant file a `removed` entry names (settlement 19) | identity | the removed tests |
| body change | each listed id absent after; each helper accepted under §2.6.2 item 3 | each listed id absent before; each accepted helper added | each listed test; each accepted helper | an added or deleted file every declaration of which is listed or accepted; each plant file a `changed` entry names (settlement 19) | identity | the listed tests |
| re-anchor | — | — | — | — | — | — (no `.go` file changes) |

**Who uses what** (one line each, for the reviewers): `checkSide`, `rewriteToSymbolicKeys`, `canonicalForm`, `compareCanon`, `orderRefusals`, `renamedIdentifierLines`, `judgeOtherFiles` are reused unchanged; `scopeRefusals`/`testFunctionRefusal` gain the schema (§2.3a); `renamePairs` reads the Go moves (§2.4.8); `(*ruleJFile).applyEdit` handles an integer (§2.3b); `nameRevisions` names the revisions in every kind's refusals.

### 2.3a Schema 2 in the rename kind (`testfuncs.go`, `runpatterns.go`, `literaltests.go`)

**`renameV2Checks`** runs after `compareRenamedSides` (and its leftover scan) for a schema-2 rename when nothing is refused. It type-checks both loaded sides afresh (`checkSide` on `movedSide(b, m)` and on `a`; two more type checks, seconds each), because `compareRenamedSides` has already applied the literals to its before trees and keeps no after check, and leaving it byte-for-byte unchanged is worth the cost:

```go
// renameV2Checks are the schema-2 checks of a rename map: the run patterns, the literals' test keys and the directive
// lists of the changed Go files; it returns printed lines (exit 0 too), differing lines and refusals.
func renameV2Checks(bc, ac *typeCheckedSide, before, after side, m *renameMap) (printed, differ, refused []string)
```

**K3 (`testfuncs.go`).** `scopeJudgement` gains `schema int`, which `scopeRefusals` sets from `m.schema`. `testFunctionRefusal` keeps S1.1c-12's refusal when `schema == 1`. Under schema 2 a test function renamed onto a name of the **same** prefix (`Test` → `Test`, `Benchmark` → `Benchmark`, `Fuzz` → `Fuzz`) is an ordinary rename, proven by v1's compare and scope rules; still refused (exit 2):

- into or out of the test namespace: `<key>: <old> → <to> makes a test out of a helper or a helper out of a test (go test finds tests by name)`;
- a prefix change, or a rename onto `TestMain` (as built): `<key>: <old> → <to> changes what kind of test it is`;
- `TestMain`, and any `Example…` function (go vet ties its name to an identifier): `<key>: <old> is not renamed (TestMain and examples keep their names)`.

A renamed `Fuzz` function's seed directory is §6.3's check; a renamed test named by a net, a registry `-run`, a timing entry or a law `go_test` is the coordinator's coupled row (`literals`/`edits` in the same map, or §2.8's re-anchor).

**`literals[].test` (`literaltests.go`; DA-4, DA-18, DQ-9).** For each `literals` entry located in a `_test.go` file (located as v1 does, `locateGoLiterals`, `compare.go:227`), let D be the top-level declaration that holds it at the before side:

- D is a test function T (`isTestFunctionName`, not `TestMain`): the expected set is `{T's id}`.
- Otherwise (a helper, a method, a package-level table `var`): the expected set is every test function of D's directory (both test packages: one binary) from which D is reachable in the before side's reference graph (§2.6's `referenceGraph`: a use of any object of a declaration is an edge; a method is reached through any use of its receiver type).

Printed for every such entry, with exit 0 too: `subtest <decoded from> -> <decoded to> run by <id>[, <id>…]`. With a `test` key, the key's ids (an array) must equal the expected set → else **2** `literals[<i>]: test names <given>; the literal at <file:line> is run by <expected>`. An empty expected set with a `test` key → **2** `literals[<i>]: no test reaches the literal at <file:line>; drop its test key`. Without a `test` key nothing is judged here (testlist's id map and multiset, §4.3–§4.4, read only entries with one).

**A literals-only map** (the owner's 2026-12-05 answer 3; a string-only commit, rule 19's rename group with `literals` alone): each listed literal edit — the literal located at its place (`locateGoLiterals`), its old text replaced by its new — is itself an allowed change for the token compare, applied to the before side as a rename's literals are; anything else that changed still differs. Cases: B11 `TestLiteralsOnlyMapWithItsListedEditIsEqual` (0) and B12 `TestLiteralsOnlyMapWithAnUnlistedChangeDiffers` (1).

**The run-pattern rule** (`runpatterns.go`; a test that re-runs itself by name). `internal/runtime/breakit_test.go:89` starts its own test binary with `"-test.run=^TestBkEmitOnUnknownStreamCrashesProcess$"`; a rename that misses the literal makes the child select no test, exit 0, and the parent pass while testing nothing. It is the only such literal in the Go tests (`git grep '"-test\.run\|"-run' -- '*_test.go'`: one hit; `tools/astequal/renames.go:360` is production code). The rule runs in every kind that renames or moves a test (rename: `go` entries; move: `moves` with `from` ≠ `to`), over every module unit at the before side:

1. A **run pattern** is a constant string (`types.Info.Types[e].Value` a string constant, so a `+` chain of constants counts and `t.Name()` does not) that is an argument of any call or an element of any composite literal and is `-test.run=<re>` or `-run=<re>`, or the element right after a constant `"-test.run"` or `"-run"` in the same argument list or literal.
2. Split `<re>` as `go test` does: into alternatives at each top-level `|`, each alternative on `/` outside brackets and parentheses (as built); compile each alternative's first element with `regexp.Compile`, a test function being selected when any alternative's first element matches; an error → printed `run pattern at <file:line> does not compile; not judged`.
3. For each renamed or moved test function: when the first element matches the **old** name, the literal must be the `from` of a `literals` entry → else **2** `go[<k>]: the run pattern "<value>" at <file:line> selects <old>; list its rename in literals` (a move: `moves[<i>]: decls[<j>]: …`).
4. When it is listed: S_B, the test functions of the literal's directory (one binary) the first element matches at the before side, each named as the map renames it; S_A the same at the after side with the after literal. S_B ≠ S_A → **1** `run pattern at <file:line>: selects <S_A>, before <S_B>`.

**The test itself** (lane G2, a body-change commit **before** G2's rename of it). In `internal/runtime/breakit_test.go`, `TestBkEmitOnUnknownStreamCrashesProcess`:

1. the child's arguments become `"-test.run=^" + regexp.QuoteMeta(t.Name()) + "$", "-test.count=1", "-test.v"`, so no literal is left to go stale and the later rename carries none;
2. after `CombinedOutput`, whatever `err` is, the parent requires the child to have run this test, before the existing `err` check: `if !childRanTest(out, t.Name()) { t.Fatalf("the child ran no test named %s, so the scenario did not run:\n%s", t.Name(), out) }`;
3. `childRanTest` goes into `internal/runtime/helpers_test.go` (G2's file):

```go
// childRanTest reports whether a child test binary run with -test.v started the test name: its output holds the line
// "=== RUN   <name>" exactly, so a child that selected no test, or another test whose name only begins with name,
// does not count.
func childRanTest(out []byte, name string) bool
```

(split `out` on `\n`; true when a line equals `"=== RUN   " + name`).

The commit's map is `G2-<n>.json` with two `changed` entries: `go:github.com/vorsar/cep/internal/runtime.TestBkEmitOnUnknownStreamCrashesProcess` (its `t.Fatalf` on `childRanTest` is an **added** assertion, §2.6.3) and `go:github.com/vorsar/cep/internal/runtime.TestChildRanTestSeesOnlyTheNamedTestsRunLine` (§8 J1, a new test; every assertion added). Each has one plant file marked `added` ([the design note's answer 2](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-note)): J2's plant replaces the child's pattern with `"-test.run=^TestNoSuchTest$"` (red against the changed test, not caught at the parent, where the assertion is absent); J1's replaces `childRanTest`'s body with `return true` (red against J1). Both plant files edit test files, which §5.5.3 allows only for an `added` plant whose assertion is in that file. The change also alters the child's argument statement, a non-assertion statement, so the statement sequence differs (§2.6.3) and every **kept** unit of `TestBkEmitOnUnknownStreamCrashesProcess` needs a plant of its own, red before and after at its line (settlement 13): each child-side call of an assertion helper (`rtStart`, the two `rtSend`s, `rtDrain` and `rtStats`, as §2.6.3's fixed point finds them; `rtCeiling` asserts nothing and is no unit) and the parent's exit check. A child-side unit's failure line reaches the parent's output through the parent's exit check, whose `t.Fatalf` prints the child's whole output when the child did not panic, and §5.5.4's attribution reads it there; these plants mutate production code (`internal/runtime`), so they need no test-file exception, and each takes a mutation of its own (§5.5.4).

**Comment-only edits stay outside every compare, with three exceptions.** The canonical form drops comments (`canon.go:251`, `stripComments`) except: `//go:` directives (`canon.go:223`, `fileDirectives`); an Example function's `// Output:` / `// Unordered output:` comment, which `exampleOutputs` (`order.go:154`) prints with the declaration in every mode, since both the plain mode and `canonicalForm` go through `sideState.parsed` (`canon.go:165`; pinned today for the rename mode by `TestRenamedExampleOutputChangedUnequal`, `order_test.go:154`, and by §8 H4–H5 for the plain mode and the kinds); and, new, the ordered per-file lists of directive comments (§2.9, the one definition). Every other comment edit in any proven commit is read by the reviewers.

### 2.3b Integer edits (`rmap.go`, `lawfiles.go`)

`lawEdit` gains `isInt bool; fromInt, toInt int` (`convertEdits` fills them from a JSON integer). `(*ruleJFile).applyEdit` (`lawfiles.go:119`), for an integer edit: the value at the pointer (`resolveLawPointer`, `:179`) is a JSON number equal to `fromInt` → set to `toInt`; else **2** `edits[<i>]: <file> <pointer> holds <value>, not <fromInt>`. No token rule applies (there is no text). Then, over all integer edits of the map, `minWantsPairRefusals(beforeRegistry, beforeLaw []byte, edits []lawEdit) []string`: each edit on a registry row's `min_wants` must pair with one edit on the `min_wants` of the law instrument whose `row` is that row's `id`, with equal `from` and `to`, and the reverse → else **2** `edits[<i>]: min_wants of row <id> moves <from> → <to> in gate/registry.json and not in gate/law.json` (or the reverse wording). Whether the new floor is exact is T2's (`test_rows_py.py:133`, `inexact_floors`), at the same commit.

### 2.3c Reshapes: declarations moved between files of one package (`reshape.go`; rule 21)

The rename kind runs, for each `reshapes` entry (owner, the map-form gaps answer 2; prefix `reshapes[<i>]: `), after its own checks and before `unpairedPaths` and `orderRefusals`:

1. **The declarations stay in the entry's files.** Per package clause (`p` and `p_test` apart), the set of canonical declaration keys of the `from ∪ to` files, read from the type-checked side's compiled files (so a file `go` ignores is never one of them, V5-7), is equal at both sides → else **1** `<decl> is in <f> before and in no file of the entry after` (or `<decl> is in <f> after and in no file of the entry before`). Bodies are compared by the package's canonical form as for any rename.
2. **Build context kept.** Each moved declaration's file has the same `fileContext` (build constraints, `GOOS`/`GOARCH` suffixes, cgo) at both sides → else **1** `<decl>: build <b> before; <a> after`.
3. **Harness never moves.** `TestMain`, `init`, `var _ = …` and a flag variable (a package-level `var` whose initialiser calls `flag.*`) stay in their file, since initialisation order follows file order → else **2** `<name> is harness; a reshape does not move it`.
4. **Paths accounted.** A deleted `from` file and an added `to` file are returned in `accounted`; any other added or deleted `_test.go` file is still refused by `unpairedPaths`.
5. **Order.** The moved `Test`/`Benchmark`/`Fuzz`/`Example` functions are returned in `orderSkip` (printed), so the package's test order is judged without them; the package-level variable initialisation order is still judged.

**The seam** (V5-2, QA5-4; the owner's v5 answer 2): TG-a's step-2 stub, TG-c's body:

```go
// compareReshapes proves rule 21's entries of a rename map: each entry's declarations stay in its files with their
// build context and harness in place; it returns the deleted and added files the rename path must not refuse as
// unpaired, and the moved test functions its order check must skip.
func compareReshapes(bc, ac *typeCheckedSide, m *renameMap) (accounted, orderSkip map[string]bool, printed, differ, refused []string)
```

The narrow form, not the kinds pipeline's `exemptions` struct (QA5-4's alternative), because the rename path applies exactly these two exemptions: a struct would carry `mayDiffer`, `absentAfter` and `addedAfter` that the rename path ignores, so a later reshape change setting one would be dropped silently. **The wiring is TG-a's** (step 2, which owns `wiring.go`, `renamed.go` and `compare.go` for it, behaviour-preserving, the owner's 2026-12-05 answer 2): when the map has `reshapes`, the rename path judges the other files **after both type checks** (`judgeOtherFiles` runs at `renamed.go:328`, before `checkSide` at `:334` and `:338`, and `compareReshapes` needs `bc` and `ac`; the early return at `:329-332` is kept), calls `compareReshapes`, and takes the `accounted` paths out of **cloned** changed lists for that judgement only, before `unpairedPaths` (`others.go:189`, called at `renamed.go:393`), as `judgeKindOtherFiles` does; `comparedPackageDirs` (`compare.go:29`) keeps every changed path, so a reshape that deletes one file and adds another in a directory with no other change still has its moved bodies compared (N5; R10b). **The order check** (N6): `compareRewritten` keeps its signature and `typedSides`' shape (it is also called at `netswire.go:154`, with the positional `typedSides{…}` at `:139`, and at `design_scope_test.go:52`, neither in a lane's list); its body becomes one call of a new inner function in `compare.go` that takes `orderSkip` and passes it to the order check, `compareRewritten` calling it with `nil` (today's behaviour) and the reshape path with the skip. With no `reshapes` every call is today's. Case: K15 `TestRenameMapWithReshapesTakesTheReshapeExemptions` (`kinds_test.go`, TG-a; the stub returns a fixed `accounted` and `orderSkip`, and an added file and a reordered test in them pass while one outside them is refused).
6. **Leftovers.** An old file path in other files is not substituted (a split is ambiguous); §5.8 takes each deleted `from` path as a spelling, so every reference (`gate/proofs/drivers/test_tripwire_planted.py:16`'s `CORPUS_TEST`) is a `literals` or `edits` entry of the map.

`testlist.py --map` sees no id change; the ledger reads the commit as **rename**. Cases R1–R8 (§8.15), lane TG-c (§2.12); the Python loader's refusal texts and fixtures, TP.

### 2.4 K5 — a test moved across packages (`testmoves*.go`, `harness.go`)

```go
// compareTestMoves is K5 for every Go moves entry: the declarations resolved at both sides, the closure map κ, the moved
// and copied declarations compared pairwise under it, the qualifiers, the harness, the row kinds and the path literals.
func compareTestMoves(bc, ac *typeCheckedSide, before, after side, m *renameMap) (ex exemptions, printed, differ, refused []string)
```

The steps run in this order for each move `i`; a refusal in a step stops that move's later steps (its lines still print).

**2.4.1 Test files only.** §2.3 step 1. (A `doc.go` or `TestMain` a destination needs lands in an earlier commit: §7 for the scenario package.)

**2.4.2 Resolve at the before side.** Each `decls[j]` and `copies[j].from` names, in a unit compiling directory `from` whose package name is its `pkg`, a top-level object declared in a `_test.go` file:

- none → **2** `moves[<i>]: decls[<j>]: <from> has no object <path>` (`copies[<j>]: from …` likewise);
- declared in a non-test file → **2** `moves[<i>]: decls[<j>]: <path> is declared in <file>, not a test file`;
- a type listed without one of its methods (`types.NewMethodSet` of `T` and `*T`, methods declared in the package) → **2** `moves[<i>]: decls[<j>]: <T> moves without its method <M>` (copies likewise);
- a `var`/`const` spec declaring several names with only some listed → **2** `moves[<i>]: decls[<j>]: <name> shares its declaration with <other>; move both`;
- `TestMain` or an `init` function named in `decls` or as a `copies[j].from` (harness: a move never moves it, §2.4.7) → **2** `moves[<i>]: decls[<j>]: TestMain is harness; a move does not move it` (`copies[<j>]: …`, `init` likewise).

**2.4.3 Resolve at the after side.** Each moved declaration's after place is the package of `to` that declares a top-level object of its name (and member):

- in no package of `to` → **1** `moves[<i>]: <path> is not declared in <to> after the move`;
- in both packages of `to` → **2** `moves[<i>]: decls[<j>]: <name> is declared in both <p> and <p>_test of <to>`;
- still declared at its before place → **1** `moves[<i>]: <path> is still declared at <from> after the move (a duplicate of the test or helper)`;
- each `copies[j].to` declared after, in a `_test.go` file of `to` → else **1** `moves[<i>]: copies[<j>]: <to> is not declared after the move`;
- each `copies[j].from` still declared after and still used there by an unmoved declaration of `from` → else **2** `moves[<i>]: copies[<j>]: <from> has no use left in <from>; move it (decls) instead of copying it`;
- a `copies[j].to` already declared at the before side (a copy an earlier move made) is unchanged by the commit: its before text equals its after text → else **1** `moves[<i>]: copies[<j>]: <to> changes in a move commit; a body change first` (so a copy cannot re-sync a helper the destination's earlier tests already use; 2.4.6 then compares it with `from` as for any copy).

**2.4.4 The closure map κ** (`ex.beforeKey`). Before-side symbolic keys (S1.1c-12 §2.4) map to after-side keys:

- a moved declaration's key, and every key nested under it (`<pkg path>.<Decl>#…`, fields, methods), takes its after place's package path;
- each copy: `from`'s key and the keys under it → `to`'s;
- every production object of a module package and every object outside the module: itself;
- any other **test** object (declared in a `_test.go` file of any unit) that a moved or copied declaration refers to at the before side → **2** `moves[<i>]: decls[<j>]: <path> uses <key> (<file:line>), a test declaration of <dir> that is neither moved nor copied` (this takes in a test-only exported helper of another package's test file, such as `parser.FragmentValidatorCases`, `internal/parser/fragment_test.go:1057`).

**2.4.5 Internal ↔ external, and what the destination can reach.** For each object a moved or copied declaration refers to:

- an **unexported** production object of a package the destination is not → **2** `moves[<i>]: decls[<j>]: <path> uses the unexported <key> (<file:line>), which <to package> cannot reach`;
- a moved declaration's name already declared at the before side in the destination package by an unmoved declaration → **2** `moves[<i>]: decls[<j>]: "<name>" is already declared at <file:line> in <to package>`;
- moving into `package p` brings the moved code into p's scope: an identifier whose binding changes prints a different key and differs at 2.4.6.

**2.4.6 Compare, pairwise.** Each moved and copied declaration is printed at both sides by the canonical form, after `remapKeys` with κ at the before side, with two normalisations, and compared as text, one pair per declaration (its canonical key holds the directory, so the whole compare of §2.3 step 6 exempts it):

1. **qualifiers**: a selector `x.Sel` whose `x` resolves to a `*types.PkgName` (`Info.Uses`, by the identifier's pointer, which the key rewrite keeps) prints as `Sel` alone, so `cep.New` in `package cep_test` and `New` in `package cep` print one key;
2. **path literals** print as `path:<repo path>` (§2.4.9).

Unequal → **1** `astequal: <after path> differs from <before path> moved`, then S1.1c-12's identifier lines and the first differing line of the two texts.

**Qualifier check** (before the normalisation, so it cannot hide an unlisted change): for each moved or copied declaration and each package P it refers to, the qualifier written at each side (`""` unqualified, else the `PkgName`'s spelling). A package whose qualifier set differs must be listed in `qualifiers` under P's name with the after qualifier → else **2** `moves[<i>]: qualifiers: <name> is written <before q or "unqualified"> before and <after q or "unqualified"> after; list it`. A listed name no change matches → **2** `moves[<i>]: qualifiers: "<name>" changes no qualifier`; a listed name two referenced packages share → **2** `moves[<i>]: qualifiers: "<name>" names <n> packages`.

**2.4.7 The harness** (`harness.go`). `go test` builds one binary per directory from the package's files, its internal test files and its external test package, and runs every test under that binary's `TestMain`. For a directory `d` at a side, **H(d)** is computed over `d`'s `_test.go` files, every text printed with **package-relative keys** (`packageRelative(text, pkgPath)`: each occurrence of the declaring unit's package path at the start of a symbolic key, `<pkg path>.` and `<pkg path>_test.`, replaced by `§.`, so `goleak.VerifyTestMain(m)` prints `…§.TestMain#m@1` in the root and in the scenario package alike):

- `testmain`: the canonical text of `TestMain`, or `absent`;
- `init`: the multiset of canonical texts of `init` functions;
- `blank vars`: the multiset of canonical texts of package-level `var _ = …` specs;
- `flags`: for each package-level var whose initialiser is a call to `flag.Bool`, `flag.String`, `flag.Int`, `flag.Int64`, `flag.Uint`, `flag.Float64`, `flag.Duration`, `flag.Func`, `flag.Var` or a `flag.*Var` form, or a package-level `flag.*Var(&x, …)` statement in an `init`: the var's object and the call's canonical text (flag name, default, usage).

And per moved declaration and per copy (the `from` before, the `to` after), `build`: its file's `//go:build` line (or `none`) and the GOOS/GOARCH suffixes of its file name (`fileContext`, `canon.go:88`).

Checks, each a **1** with one line per difference unless it says 2:

1. **testmain, init, blank vars, equal or stricter.** H(`from`, before) and H(`to`, after) have equal `testmain`, `init` and `blank vars`, with one allowance → else `harness <from> -> <to>: <part>: before <text>; after <text>` (the plan check's §6 moves 5: `harness . -> internal/x: testmain: before goleak.VerifyTestMain(m); after absent`). **The allowance** (stricter): `from`'s `testmain` is `absent` and `to`'s is exactly one statement `goleak.VerifyTestMain(m)` (callee `go.uber.org/goleak.VerifyTestMain`, one argument, the parameter, no options) → printed with exit 0 `harness <from> -> <to>: adds goleak's VerifyTestMain (stricter)`. A move between one directory's two test packages (`from` = `to`) has one binary: this check is equal by construction.
2. **flags, only those the moved code reads.** For each flag var a moved or copied declaration refers to (directly, or through a declaration κ maps; by object): the var itself must be moved or copied (κ already refuses otherwise), and its flag call's canonical text after equals before → else `harness <from> -> <to>: flag <name>: before <text>; after <text>`. A flag of `from` that no moved or copied code reads is not compared (playback's `-baseline-write`, `internal/playback/baseline_test.go:52`, and `-update`, `s3_2b_2_corpus_test.go:283`, stay out of every playback → runtime move). A destination that already registers a flag of the same name → **2** `harness <to>: flag <name> is registered twice after the move` (the binary would panic at start).
3. **A move commit changes no harness.** H(`to`, before) = H(`to`, after) and H(`from`, before) = H(`from`, after), each without the `flags` entries of the moved and copied flag vars (check 2 judges those; `testmain`, `init` and `blank vars` are never exempt, and 2.4.2 refuses moving `TestMain` or an `init`) → else `harness <dir>: <part> changed in a move commit`.
4. each moved declaration's and each copy's `build` equal at both sides → else `harness <path>: build: before <x>; after <y>` (a copy placed under a build constraint its source lacks would be type-checked under one build context only).

A production file's `init` is not part of H: a package's `init` runs in every binary that imports it, and the moved code's references to production objects are judged by κ and 2.4.5.

**2.4.8 The row kinds** (`testmoves_rows.go`; DA-2, DQ-1, DQ-15, and the coordinator's spike on two real moves). For a moved test function N (a `decls` path whose name `isTestFunctionName`, `TestMain` excluded) in directory `d` at a side, **R(side, d, N)** is the sorted list of the items below, read from `gate/registry.json`, `gate/timing.json`, `gate/law.json` and `gate/nets.json` at that side (each read as rule J reads it, duplicate keys refused). **Only rows that run the test or act on its file are compared**: a row whose scope merely matches the package but which never runs N (`apidiff`, `apipartition`, `clockgolden`, `docsync`, `baseline`, `determinism`, `determinism-macos`, `tripwire` for a test their `-run` does not select) is not an item. **The programs are closed:** a `go`-scope row (`expected_scope[0]` `go`) whose program — the script after `python3.15 … ` or the tool after `go run` — is not one of `gate/runner/rows/race.py`, `unit.py`, `cpu.py`, `gotest.py` (items below), `gate/coverage/main.py` (printed, below), `gate/runner/rows/apidiff.py`, `gate/runner/rows/docsync.py` or `./tools/apipartition` (no item: they run no test) → **2** `rows: <row id> runs <program>, which K5 does not know; add it to the item table`, so a new test-running row cannot be missed silently. A `go` package argument is matched by **expanding it with `go list <arg>` at that side** (in the side's tree, with the pinned toolchain, as the adapter's other `go list` calls run; `./...` and `./x/...` expand to the packages the go command runs, so `testdata/`, `_x/` and the nested `gate/proofs` module are out), and `d` matches when its import path is among them. Each item carries the row's `tiers`.

| Item | When | Compared |
|---|---|---|
| `race tiers=<t>` | a `race.py` row with no `--repeat` whose packages hold `d` | present before ⇒ present after, its tiers ⊇ before's |
| `race-repeat count=<n> tiers=<t>` | a `race.py` row with `--repeat=<n>` whose packages hold `d` | present before ⇒ present after with `count` ≥ before's (the largest when several rows hold `d`) and tiers ⊇ before's |
| `unit tiers=<t>` | a `unit.py` row whose packages hold `d` | present before ⇒ present after, tiers ⊇ |
| `cpu tiers=<t>` | a `cpu.py` row (`go test -count=1 -cpu=1`, then `-cpu=4`, over its packages; `gate/runner/rows/cpu.py`) whose packages hold `d` | present before ⇒ present after, tiers ⊇ |
| `gotest <row id>` | a `gotest.py` row whose `-run` first element (split as §2.3a item 2) matches N and whose package holds `d` | by id: a coupled row; equal sets before and after (the coordinator's commit moves the row's package in the same map, by `edits` under rule J) |
| `file <row id>` | a registry row with a `git` `expected_scope` whose pathspecs (`:(glob)` rules) hold the moved declaration's **file**: `testhygiene` (lints every `_test.go`), `fuzz-parser`/`fuzz-decoder` (each names its fuzz file) | by id: equal sets; the moved file's after path must be in the same rows |
| `timing count=<c> timeout_s=<t>` | a `gate/timing.json` `go` entry with `pkg` = `d` (`.` the root) and `test` = N | equal |
| `law <instrument id>` | a `gate/law.json` instrument whose `go_test` is `<d>.<N>` | equal sets |
| `net <id>` | a `gate/nets.json` net with `pkg` = `d` and `test` = N | printed only (below) |

Printed, never a difference:

- **the go timeout of each `race-repeat` row**, `race-repeat timeout: before <m>m (<row>), after <m'>m (<row'>)`, `<m>` the row's `--timeout` or `race.py`'s `STRESS_TIMEOUT_MIN` (25, `gate/runner/rows/race.py:37`). The source row's timeout is the source package's budget, not the moved test's: playback's `race-stress-playback` runs `--timeout=55m` for its slow replay tests, and a test moved to runtime's 25-minute `race-stress` needed 4.7 s for 20 race runs in the spike. Not judged (settlement 11): the proof that no moved test times out is the per-package stress pin, `test_rows_go.py`'s `assertStressRowFits` (`:272-291`) with `RaceStressBudget` (each go timeout at least 3 × the row's slowest CI wall, `SLOWEST_CI_S`, `:44`), and the nightly run on the branch after the moves; a misfit fails there loudly, never silently.
- **leaving `coverage-inclusion`'s scope** (settlement 12), `coverage: coverage-inclusion measured <from> with this test before and does not measure <to>`: accepted, because the plan accepts the root's 96.0 → 95.8 for the moves to the scenario package (plan §0 item 4; exit criterion 6) and `unit.py:23` measures each package by its own tests (no `-coverpkg`); the row's floor at the commit (T2) decides.

R(before, `from`, N) against R(after, `to`, N), without the `net` items: any item failing its comparison → **1** `rows go:<from import path>.<N> -> go:<to import path>.<N>: <item>: before <list>; after <list>` (the plan check's §6 moves 6: a move from the root to a package no `--repeat` row runs loses `race-repeat`). The `net` items are printed, never a difference, because the coordinator re-anchors `gate/nets.json` after the lane ([answer 8](decisions.md#owner-decisions-2026-12-04--s11c-13s-plan-check); §2.8): `re-anchor: net <id> names go:<from>.<N>; it must name go:<to>.<N>`.

**The first move into a new test package** (answer 1: the scenario package's row lands in the first commit after a test moves into it, so no nightly runs it empty). When `to` held no test function other than `TestMain` at the before side (`isTestFunctionName` counts `TestMain`, `tools/astequal/testfuncs.go:28-38`, and X1 gave `conformance/scenario` its goleak `TestMain`) and the only failing item is `race-repeat` (none after), the item is **deferred**, not a difference: printed with exit 0, `rows go:<from>.<N> -> go:<to>.<N>: race-repeat count=<n> tiers=<t> deferred: <to> has no --repeat row yet; the next commit registers one`. The ledger (§5.4, settlement 14) holds the deferral: the commit right after it on the branch must be a row-registration commit that adds a `race.py --repeat=<n'>` row, `<n'>` ≥ `<n>`, tiers ⊇ `<t>`, whose packages are exactly `./<to>` → else a finding naming both commits. A deferral at any other move, or for any other item, is a difference as above.

Under [the design note's answer 1](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-note) each moved test's stress row is its destination package's own: a root → `conformance/scenario` move holds `race-repeat count=20 tiers=[nightly]` before (`race-stress-root`) and after (`race-stress-scenario`, §7.3; at the first move, deferred); a root → `conformance` move likewise (`race-stress-conformance`); a playback → runtime move holds `count=20` before (`race-stress-playback`) and after (`race-stress`), its timeouts 55m and 25m printed.

A timing or law entry naming a moved test moves in the **same** commit: `gate/timing.json` by a `literals` entry under rule T, `gate/law.json` and a coupled registry row by `edits` under rule J. For that, **`renamePairs`** (`others.go:432`) adds, for each Go move with `from` ≠ `to`, the differing elements of the two directories (`addDifferingElements(from, to, "/", add)`, as it does for `packages`), so `"internal/playback"` → `"internal/runtime"` passes the token rule; a schema-1 map has no moves, so its pairs are unchanged. A move from or to the root (`.` against a path of another depth) pairs nothing: no `gate/timing.json` entry and no `go_test` names a root test today (timing: 25 playback and 3 runtime entries), and one that appears is refused by rule T or J with its own message.

**2.4.9 Paths and the directory** (`testmoves_paths.go`). A string literal in a moved or copied declaration is **path-shaped** when its decoded value starts `./` or `../`, is `.` or `..`, is `testdata` or starts `testdata/`, or holds a `/` and `path.Join(<dir>, value)` names a tracked file or directory at that side. A bare word is never path-shaped, though it may equal a directory entry (`"io"`, `"api"`, `"docs"`, `"gate"` at the root): reading it as a path would print `path:io` against `path:conformance/scenario/io` and differ falsely (the spike's finding); a test that opens a bare relative name reads the working directory, which is the package's directory under `go test`, and is caught by the directory-dependent-call arm only when it calls one of the functions below — a known limit, stated. It prints as `path:<path.Clean(path.Join(<dir>, value))>` in the pairwise compare (`<dir>` `from` before, `to` after):

- `"../../docs/language"` moved to a directory of another depth, unchanged → **1**; rebased → equal;
- a value naming a path under `<from>/testdata/` → **2** `moves[<i>]: decls[<j>]: <path> reads <from>/testdata/<rest> (<file:line>); a moved test does not take testdata with it` (the coordinator's settlement: such a move is refused; the table holds none);
- a call to `os.Getwd`, `os.Chdir`, `filepath.Abs`, `runtime.Caller`, `runtime.Callers` or `os.DirFS` → **2** `moves[<i>]: decls[<j>]: <path> calls <func> (<file:line>), whose result depends on the package's directory`;
- a `//go:embed` directive in a moved declaration's file → **2** `moves[<i>]: decls[<j>]: <file> embeds files; a move cannot carry them`.

**2.4.10 What K5 prints at exit 0.** `astequal: <n> declarations moved, <c> copied, <k> tests; harness, rows and paths equal`, after the `harness … adds goleak…`, `re-anchor: …` and `subtest …` lines.

**Worked: the plan check's §6 moves 1, under answer 1.** `snapshot_test.go` (`package cep_test`) moves whole to `conformance/scenario/snapshot_test.go` (`package scenario_test`) with §1.2's map: `decls` the test, `fcSnapshotSrc`, `fcAB`; `copies` the twelve root helpers it reaches: `fcAt`, `fcT0` (through `fcAt`), `fcCeiling`, `fcCeilingDur` (through `fcCeiling`), `fcNew`, `fcNow` (`helpers_test.go:27`, through `fcNew` at `:41`), `fcDeploy`, `fcInput`, `fcSend`, `fcSink`, `fcStart`, `fcStop` (the coordinator's spike found `fcNow` missing from v1's list; without it §2.4.4 refuses with exit 2 naming it). Both sides write `cep.`/`cepio.`/`inmemory.`, so `qualifiers` is `{}`. `snapshot_test.go` is deleted and `conformance/scenario/snapshot_test.go` added: both accounted (every declaration moved or a copy's `to`; the helper copies sit in `conformance/scenario/helpers_test.go`, added and accounted the same way), so `unpairedPaths` never sees them. The harness: `testmain` `§.TestMain#m@1`'s goleak call on both sides, which holds only after §7.6's commit added the scenario package's `TestMain` (a move before it would rightly print `testmain: … after absent`); no flag is read. The rows: `race tiers=[T4]`, `race-repeat count=20 tiers=[nightly]` (before `race-stress-root`; after none yet, so **deferred**: this is the first move into the package, and §7.6b's commit follows), `unit`, `file testhygiene` on both sides; the timeouts and leaving `coverage-inclusion` printed. No literal is path-shaped. Moved from an internal `package cep` file instead, the same body gains `cep.` before each root object: `qualifiers` `{"cep": "cep"}` → equal; `{}` → 2.

### 2.5 The merge kind (`merges.go`, D11)

```go
// compareMerges proves each merges entry: every dropped copy equal to the kept one, the dropped copies gone after, the
// kept copy unchanged, and every other compared declaration equal with each use of a dropped copy read as a use of the
// kept one.
func compareMerges(bc, ac *typeCheckedSide, before, after side, m *renameMap) (ex exemptions, printed, differ, refused []string)
```

1. **Resolve** keep and each drop at the before side as §2.4.2 does (a package-level func, const or var of a `_test.go` file; a type → **2** `merges[<i>]: <path> is a type; merge it in a rename commit`).
2. **The copies are equal.** Each drop's declaration, printed with its own key replaced by keep's (and the keys under it likewise), equals keep's printed declaration at the before side → else **1** `merges[<i>]: <drop> differs from <keep>` with the first differing line (the plan check's §6 merges 2).
3. **After.** Each drop not declared → else **1** `merges[<i>]: <drop> is still declared after the merge`; keep declared and equal to its before text → else **1** `merges[<i>]: <keep> changed in a merge commit`.
4. **The callers.** Each drop is treated as a v1 rename onto keep's spelling for S1.1c-12 §2.4a's scope rules 2 and 3 → **2** `merges[<i>]: "<keep name>" is declared at <file:line> <in a scope inside | in a scope enclosing> a use of <drop>`; rule 1 is skipped for the keep object itself. `ex.beforeKey` maps each drop's key to keep's, so the whole compare (§2.3 step 6) reads a re-pointed caller as unchanged; a caller left on a drop does not type-check after (exit 2, v1's `type-check …`); a caller changed in any other way differs (exit 1).

### 2.6 Removals and body changes (`removals.go`, `refgraph.go`, `assertions.go`, `harness.go`)

**The reference graph** (`refgraph.go`; DQ-3). Over the test files of the compared directories at one side: a node per top-level declaration (a method its own node); an edge D → E when D's body or type uses an object E declares (`Info.Uses`); and **a method's node is reached through any use of its receiver type** (a conversion, a composite literal, a declaration's type, a type assertion, a method value): for every edge D → T where T is a type, D → each method of T and `*T`. So `fcFuncSink.Write`, which the engine calls through `cepio`'s sink interface and no test file calls directly (`helpers_test.go:240`, the root package; `git grep 'fcFuncSink).Write('` finds nothing), is reached by every test that builds an `fcFuncSink`.

```go
// referenceGraph is the test files' top-level declarations of one side and the uses between them, a method reached
// through its receiver type; reachers returns every test function from which a declaration is reachable.
type referenceGraph struct{ /* nodes by canonical key, edges */ }

func newReferenceGraph(c *typeCheckedSide, dirs map[string]bool) *referenceGraph
func (g *referenceGraph) reachers(key string) []string // test function keys, sorted

// reached returns every declaration reachable from the given keys, a method reached through any use of its
// receiver type; TG-b's assertion-helper fixed point and the cut's call rule read it (§2.6.3).
func (g *referenceGraph) reached(from ...string) map[string]bool
```

`reached` is the forward closure TG-b needs (V4-9), delivered in TG-a's step 3 with its own case (`TestReachedFollowsAReceiverTypeToItsMethods`, `refgraph_test.go`). As built: the graph's nodes are keyed by **symbolic key** (`rewriteToSymbolicKeys`' keys), and TG-b maps its canonical keys onto them; `reached` includes its start keys; `reachers` never counts `TestMain` as a test.

**The harness in a removal or body change** (DQ-3, ruling 3): in every compared directory, H(d) (§2.4.7, all four parts, every flag) is equal at both sides → else **2** `<removal|body change>: harness <d>: <part> changes; a removal or body change keeps the harness`.

#### 2.6.1 `removed` (K2-del's declaration side; what the removal kept is §2.7's or §5's)

For each `go:` entry:

1. at the before side, a top-level test function of that name in a `_test.go` file of the id's package directory → else **2** `removed[<i>]: <id> is not a test at <before-rev>`;
2. at the after side, absent → else **1** `removed[<i>]: <id> is still declared`;
3. `ex.absentAfter` holds the removed declarations and the closure of what only they used: any other test-file declaration absent after is accepted only when, at the before side, every node that reaches it in the reference graph is a removed declaration or another declaration accepted this way; each is printed `removed with <id>: <key>`; any other absent or changed declaration differs (exit 1, the whole compare);
4. a test of a compared package absent after and not in `removed` → **1** `<id> is removed and the map does not list it`;
5. **assertion units**: every assertion unit of the removed test's before body, and of the declarations removed with it (item 3), is printed `touched <id> <file>:<line>` (§2.6.3), so the ledger matches plants to them (§5.5.2).

#### 2.6.2 `changed`

1. Each listed `go:` id present at the before side, the after side, or both → else **2** `changed[<i>]: <id> is at neither side`. An id present before and absent after needs `into` → else **2** `changed[<i>]: <id> is gone after and names no successors; a test removed is a removed entry`. Each `into` id present after → else **1** `changed[<i>]: into: <id> is not a test after`.
2. A differing, added or absent **test function** of a compared directory is accepted (`ex.mayDiffer`, `absentAfter`, `addedAfter`) only when it is listed; printed `changed <id> (<finding>): plants <n>` → else **1** `<id> differs and changed does not list it`.
3. A differing, added or absent **non-test** declaration of a `_test.go` file (a helper the change adds, edits or drops; a method of a fake) is accepted only when every test function that reaches it in the reference graph, at either side, is listed → else **1** `<key> differs and is used by <unlisted test> (<file:line>); list every test it changes`.
4. Each plant path is a tracked file at the after side → else **2** `changed[<i>]: plant <p> is not in the commit`. Running the plants is §5's.

#### 2.6.3 Assertion units (`assertions.go`; §5.5.2's definition, printed for the ledger, which cannot type-check Go)

An **assertion call** is a call to `Error`, `Errorf`, `Fatal`, `Fatalf`, `Fail` or `FailNow` on a value of type `*testing.T`, `*testing.B`, `*testing.F` or `testing.TB` (the selection's method is `testing`'s, so the methods `*testing.common` promotes count), or a call to an **assertion helper**: a function or method declared in a `_test.go` file of the compared directories, one of whose parameters has one of those types, and whose body holds an assertion call directly or through other assertion helpers (a fixed point over the reference graph; each call site counts once). A helper that takes `t` and never fails it (`rtCeiling`, `internal/runtime/helpers_test.go:46`, only registers a cleanup) is no assertion helper; a call to it is an ordinary statement, so no plant can be asked of it. An **assertion unit** is the statement holding the call together with its **guard**: the headers of every enclosing `if` (with the branch taken, `then` or `else`), `switch` and its `case` list, `for`, `range` and `select` case, up to the top-level declaration's body (a function literal, such as `t.Run`'s, adds no header and does not stop the walk). Its **canonical text** is the statement's and each header's canonical text (`rewriteToSymbolicKeys`' keys), keys printed decl-relative (the enclosing declaration's prefix `<decl key>#` replaced by `§#`) and package-relative (§2.4.7), positions out. So `if got != want { t.Fatalf(…) }` and `if false { t.Fatalf(…) }` are different units, and one unit in `TestA` and in its successor `TestA2` has one text.

**The report span.** `go test` reports a failure inside an assertion helper at the helper's line, unless the helper's body begins with `<param>.Helper()` (then at its caller's). For a unit whose call reaches, through assertion helpers, one whose body does not begin so, the Go proof prints that helper declaration's line span `<file>:<from>-<to>` after the unit; the ledger accepts a failure reported inside a printed span as the unit's (§5.5.4).

**Split groups** (§4.4): an id with its `into` successors, the olds of a merge of tests with their common successor, or a plain changed id alone. For a group with old tests O and after tests N, each side also takes the helpers accepted under §2.6.2 item 3 (only listed tests reach them):

- **touched**: a unit of O's before bodies (and their accepted helpers') whose canonical text is in none of N's after bodies (and theirs);
- **added**: a unit of N's after bodies (and their accepted helpers') whose canonical text is in none of O's before bodies (and theirs);
- **kept**: every other unit. A before unit is kept when some after unit has its text; it is not tied to one index (V3-4): its plant's after run may be red at **any** after unit of the same text that no other plant of the group claims, so a split whose successors' id order differs from source order is not refused. A text with more before units than after leaves the extra before units touched (the last ones in source order); one with more after units, the extra after units added.

For a `removed` entry every unit of the removed test's before body, and of the declarations removed with it, is touched.

**The statement sequence, with its structure** (settlement 13 as [the owner's v3 re-review answer 1](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch) refines it; V3-1, V3-5, QA3-11). For every group, whatever its plants, the Go proof compares S(before) with S(after). Each element of S is a pair (**path**, **text**):

- **What counts** (the owner's v4 answer 1, V4-1; the owner's v5 answer 1, V5-1): every statement — every block header, **a unit's guard headers included, with its full text**, and **an assertion unit's own statement too**, unless that statement is a **bare check**: an expression statement whose call is directly `t.Error`, `Errorf`, `Fatal`, `Fatalf`, `Fail` or `FailNow` on the test's `*testing.T`/`B`/`F`/`TB` value and whose arguments hold no call and no channel receive (Python: an expression statement `self.assert*(…)` or `self.fail(…)` whose arguments hold no call, and never the callable forms `self.assertRaises(E, f, …)`, `assertRaisesRegex(E, r, f, …)` or `assertWarns(W, f, …)`, which call `f`); a builtin call (`len(x)`) and a conversion count as calls (the conservative reading; N7). So an assignment from an assertion helper (`h := fcDeploy(t, ctx, r, "app", src)`, `helpers_test.go:94`), an assertion-helper call with effects (`fcSend(t, ctx, in, fill)`, `:153`), `t.Fatalf("%v", f(x))`, `self.assertEqual(run(cfg), 0)` and a call passing `self` are elements of S as well as units, and a changed argument or a dropped call both touches the unit and changes S, so `computation` is printed and the later kept units need plants (F38, F38b); a reworded `t.Fatalf` message with no call in it changes no element of S (F38c). Every simple statement (assignment, short variable declaration, `var`/`const` declaration, expression statement, `go`, `defer`, `return`, send, increment or decrement), every branch statement (`break`, `continue`, `goto`, `fallthrough`, each with its label), every label of a labeled statement, every empty statement, and every `if`, `switch`, type switch, `for`, `range` and `select` header — plus each `case` clause's list (`case fast:`, `default:`) and each `select` comm clause, as elements of their own. A guard header changed around a unit therefore both touches the unit (its canonical text holds the header) and changes S, so `computation` is printed and the group's kept units need their plants: `if c.send {` → `if c.send && !c.slow {` around `rt.Send(c.ev)` and a unit, ahead of a later kept `if n := rt.Dropped(); n != 0 { t.Fatalf(…) }`, makes that later unit need its plant (F36).
- **The path** of an element is rooted at its body, `test#<k>` for the k-th body of the group's order (V4-17; a helper `helper#<k>`, a package-level declaration `pkg`), so a statement moved from one test of a split into another changes S, then the chain of its enclosing headers up to that body, each with the branch taken: `if#k:then` / `if#k:else`, `switch#k:case#j` (the j-th clause), `for#k:body`, `range#k:body`, `select#k:case#j`, and `func#k:body` for a function literal (k counts that header kind in the body, in source order). So a statement moved into `if verbose { … }`, a `continue` added at the top of a loop body and `case fast:` changed to `case slow:` each change S.
- **The text** is the element's canonical text (keys decl-relative and package-relative, positions out, as for units), with **each function literal's body replaced by the placeholder `func(…){…}`** in the containing statement's text; the literal's statements are walked in place under the path element `func#k:body`. So an assertion reworded inside a `t.Run` closure changes no element of S (F28b), and a statement changed inside a callback changes exactly its own element.
- **The order:** O's bodies in O's id order (N's in `into` order), each in source order; then the accepted helpers in key order; then every package-level `var`, `const` and `type` declaration of a `_test.go` file that only the group's tests reach (a `cases` table) in key order, each with the path `pkg`.

Order counts, so swapped statements differ; a helper's body is not inlined at its call sites, so code moved into a helper differs too. When S(before) ≠ S(after) the proof prints `computation`, and the **kept** units of the group need plants, but for the cut below.

**The cut: kept units before the first difference need no plant** (the owner's v3 re-review answer 2; V3-2). Let d be the first index at which S(before) and S(after) differ, units included as elements of their own in their source places (a touched unit is a difference). A kept unit whose index is below d needs no plant when it lies in no function literal, no `defer`, no loop whose body holds an element at or after d (a later statement of the loop runs before the unit's next iteration), and the body holds no `goto` and no label: every statement it depends on is unchanged up to it. The Go proof prints such a unit as `kept … (before the first change)`, and the ledger asks no plant of it. Every other kept unit needs a plant, red at its line before and at a same-text unit after (the pairing below).

**Where a difference counts, for the cut** (the Python plant inventory's readings, adopted and made general so the cut stays sound):

- **A cleanup counts where it runs; its arguments where they are evaluated** (V4-2 b). A changed statement inside a cleanup's function — a deferred function literal's body, a `t.Cleanup(…)` or `self.addCleanup(…)` callback's body, and the deferred or registered call itself — counts at the point the cleanup runs, not where it is registered. Go: at the end of the function or function literal that registered it (the test body, so after every unit of the body; or a `t.Run` closure, so at that subtest's end, before the units of later subtests or loop iterations — conservative for a parallel subtest, which ends later). Python: `self.addCleanup` runs at the test method's end, after `tearDown`, wherever it is registered, a `with self.subTest(…)` block included, so a Python cleanup's change counts after every unit of the method (V4-14, QA4-6). The arguments of `defer f(g())`, `t.Cleanup(h())` or `self.addCleanup(f, g())` are evaluated at once, so a changed argument counts at the registering statement's own place (F34c). A unit inside the cleanup itself is never before the first change.
- **A use counts at the changed code it reaches** (V4-2 a). A statement — a unit or not — that **reaches**, in the reference graph (any use: a call, a conversion, a composite literal, a declaration's type; a method through any use of its receiver type, §2.6), a declaration whose body holds a difference, or that uses a package-level declaration that differs (a `cases` table), counts as a difference at its own place (`referenceGraph.reached`, §2.6). So `sink := &fcFuncSink{…}` counts at its place when `fcFuncSink.Write`, which the engine calls through an interface, changed (F35c), and a kept unit after it needs its plant. Python reads the same reach through `rename_pybodies.reached_helpers` (§3.6), one function for TR's acceptance and TL's sequence (V4-3). So a kept unit that calls an assertion helper holding the first difference counts as at the difference, and a kept unit after `x := build(t)` with `build` changed needs its plant though the call's text is unchanged (S lists helpers after the bodies, so without this rule the cut would pass it).

**A unit no mutation can reach** (V3-2 iii). A kept or touched unit whose check no repository mutation can fail (`if err := os.WriteFile(…); err != nil { t.Fatal(err) }`; `self.assertEqual(git(…).returncode, 0)`) may be listed by the map as an exception, `"proof": {"plants": [...], "exceptions": [{"unit": "<file>:<line>", "reason": "<why no mutation reaches it>"}]}` (rule 18.3; a `removed` entry's or an inherited run's plants proof too, rule 17.3, V4-13); the ledger accepts it only when the sprint record's table `## Owner-approved plant exceptions` holds the row `| <map path> | <file>:<line> | <reason> | <decision link> |` at `<head>` (the owner approves each by name), else `<changed|removed> <id>: exception <file>:<line> has no owner approval in the record`, and only when `<decision link>` is a link to `decisions.md#<anchor>` whose anchor is the slug of a heading of `docs/sprints/decisions.md` at `<head>` (V4-16; the slug as GitHub writes it, QA5-9: lower-cased, every character but a letter, a digit, a space, `-` and `_` dropped, each space made `-`, so "Owner decisions, 2026-12-04 — S1.1c-13's G1 questions, the first batch" is `owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch`, pinned by `test_decision_slug_of_a_real_heading`), else `<changed|removed> <id>: exception <file>:<line>: the record's decision link <link> names no decision`. An exception on an added unit, or on a unit some plant covers, is a finding (`exception <file>:<line> is not a kept or touched unit without a plant`). Approved so far (the owner's v4 answer 4, the record's table): G8-61 (git's own exit status and tracked-file lists), G8-91 (the real tool cache), G8-97 (manifest checks behind an earlier check), G8-121 (`TestBindPlaceholders` reads test code only), G8-160, G4-195 and G4-210 (schema-builder calls reached first by an earlier identical call); a new one goes to the owner in one batch at the dry run (§9.1 step 5). An exception never replaces the entry's one plant (rule 18.3). A plant may mutate any tracked non-test data file the test reads (§5.5.3).

**A test with no assertion unit** (QA3-13; the owner's answer, as recommended). An Example's unit is its `// Output:` or `// Unordered output:` comment block (its text the comment's lines, its line the comment's first), printed with the mark ` (example output)`; it is red when the Example fails by an output mismatch — `go test -json` then prints, for that Example, a `--- FAIL: <name>` frame, an output event holding exactly `got:` and one holding exactly `want:` (no `file:line:`; captured from go1.27.4, §5.5.4) — and never by a panic (QA4-9 d). A test function whose body holds no assertion call (it checks only that nothing panics or leaks) is its own unit, its line the function's declaration line, printed with the mark ` (whole test)`, red when that test fails — for this unit alone a planted panic counts as red. Python: a test method with no assertion call is its own unit likewise. Cases: Go F31 `TestExampleOutputIsItsUnit`, F32 `TestTestWithNoAssertionIsItsOwnUnit`; Python `test_python_test_with_no_assertion_is_its_own_unit`.

The Go proof prints, with exit 0 too, these lines, for the ledger to match plants against (§5.5.3):

```
astequal: touched <go test id> <file>:<line>[ reported in <spans>]                              (before side; <id> the old test)
astequal: added <go test id> <file>:<line>[ reported in <spans>]                                (after side; <id> the test it is in)
astequal: kept <go test id> <file>:<line> as <file>:<line>[,<file>:<line>…][ reported in <spans>][ (before the first change)]   (before → every after unit of its text, in any after test)
astequal: computation <go test id>: <n> statements that are not assertions differ               (<id> the group's first; <n> the multiset difference both ways, at least 1 for a reorder)
```

`<spans>` is `<file>:<from>-<to>`, several joined by `,`. A `touched`, `added` or `kept` line ends ` (example output)` or ` (whole test)` for §2.6.3's two units with no assertion call (after any other suffix). The `as` list names places only (V4-6): the same-text after units may sit in different successors, and a plant's `after` names its test. **The goldens** (QA2-7, QA4-7, V4-6): `tools/astequal/testdata/lines/units.txt` (TG-b; the lines of F14, F15, F16b, F20, F26, F31, F32, F33, F34 and F36: every line form, the multi-place `as` list, both no-assertion marks and the cut's mark) and `tools/astequal/testdata/lines/deferred.txt` (TG-a; C34's deferral line, §2.4.8) hold the exact lines the printers write; `TestProofLinesMatchTheGolden` (`assertions_test.go`, for `units.txt`) and `TestDeferredLineMatchesTheGolden` (`testmoves_test.go`, for `deferred.txt`; V3-11: every `tools/astequal` test file is `package main`, so one name cannot serve both) compares the printers' output for those cases with them byte for byte, and the ledger's `test_proof_lines_golden_parse` (§8.7) parses every line of both files, so a format drift on either side is red.

v2's empty-plant check is withdrawn with the empty-plant path (settlement 13): rule 18.3 refuses `"plants": []`, the Go proof judges no plant count, and the ledger judges the plants against the printed lines.

### 2.7 K2-del's covered-statement form for Go — `astequal -covered` (`covered.go`)

The one definition of Go's covered form (§5.6 refers to it). For each `removed` entry with a `go:` id and `"covered": "unchanged"` (none → **2** `the map has no Go removal with a covered proof`), grouped by package directory `d`:

1. **Only tests changed.** Every changed `.go` path ends `_test.go` → else **2** `covered: <path> is not a test file; a removal changes test files only`.
2. **Run.** In each side's throwaway worktree (S1.1c-12 §2.13's adapter; the after side may be the work tree), **twice**: `go test -count=1 -covermode=set -coverpkg=./... -coverprofile=<tmp>/<side>-<k>.out ./<d>` (`.` for the root), from the module root, the pinned toolchain on PATH. A non-zero exit → **2** `covered: go test ./<d> at <rev>: exit <n>: <last 20 lines of output>`.
3. **Parse** each profile: first line `mode: set`, then `<import path>/<file>:<l1>.<c1>,<l2>.<c2> <stmts> <count>`; the covered set is {(`<repo path>`, `<l1>.<c1>,<l2>.<c2>`) : count > 0}. A line that does not parse → **2** `covered: <profile>:<line>: not a cover profile line`.
4. **Stable.** The two runs of one side give the same set → else **2** `covered: <d>: the covered set differs between two runs at <rev> (<n> blocks); the covered-statement form cannot prove this removal; use plants`.
5. **Equal.** before = after → **0** `astequal: covered: <d>: <n> blocks covered at both sides`. Else **1**, one line per block, lost first: `astequal: covered: <d>: - <file>:<span>` / `+ <file>:<span>`.

```go
// coveredVerdict compares the covered sets of one package's tests: two profiles per side, each set taken from the
// blocks with a count above zero; an unstable side is refused, unequal sides differ.
func coveredVerdict(dir string, before, after [2][]byte, module string) (differ, refused []string)
```

`runCovered` is the adapter (`exec.Command("go", …)`, `cmd.Dir` the worktree, `context.WithTimeout` of 15 minutes per run; a timeout → **2** `covered: go test ./<d> at <rev>: timed out after 15m`); it calls `runCoveredWith(dir string, args []string, stdout, stderr io.Writer, timeout time.Duration) int` with 15 minutes, so E17 can pass one second. **The form's limit** (QA2-17): it proves the removed test's statements are still run, not that its assertions survive; a removal whose assertions are lost while other tests run the same lines passes, so the removal's table row names, in `why`, the test that keeps each of its assertions, and review checks it.

### 2.8 Rule N under test ids — the coordinator's re-anchor (`netsrule.go`, D9, answer 8)

A lane's rename or move commit leaves a net naming the old test stale (`nets-anchors` red on the commits between); the coordinator's next commit re-anchors it. **The re-anchor commit's shape** (the ledger's one re-anchor kind, §5.4): it changes `gate/nets.json` and adds one map `X-<n>.json` that is a re-anchor map (§1.3 rule 19), and nothing else. Its proof is `astequal -renames <map> <parent> <sha>` for the Go fields (`compareReanchor`, below) and `gate/bench/rename_nets.py` for the `py` fields (§3.8). TG owns `tools/astequal/netsrule.go` only; `rename_nets.py` is lane TR's. **Every nets edit goes into the coordinator's re-anchor commit after the lane** (rule 12): a lane's rename or move map never carries a `gate/nets.json` edit, even one a table row lists beside the rename (a `law_edit` row placing net `g2-111`'s edit in a rename commit is a table fault, moved to the re-anchor).

0. **The paths** (as built): a changed path other than `gate/nets.json` and maps under `docs/sprints/s1-1c-13-renames/` → **2**, naming the path (a re-anchor changes nothing else; the ledger's §5.4 shape is the same rule on the commit).
1. **The pairs.** Every schema-2 map tracked at the before side under `docs/sprints/s1-1c-13-renames/` (all of them, composed in commit order by `git log --diff-filter=A`; no "since the previous re-anchor" cut, so a net left stale across two re-anchors is still followed) gives pairs: a `go` entry renaming a test function, (`<dir>`, old) → (`<dir>`, `to`); a Go `moves` test declaration, (`from`, N) → (`to`, N); a `literals` entry with a `test` key, a subtest pair (decoded `from` → decoded `to`) under each of its tests; a `changed` entry with `into`, (`<dir>`, old) → (`<dir>`, each successor). Chains compose (a rename then a move gives (`d`, old) → (`d'`, new); a split then a rename follows each branch).
2. **Each edit is a pair.** For each net an `edits` entry changes, its (`pkg`, `test`[, `subtest`]) before and after the edits must be (x, y) for a composed pair x → y → else **2** `edits[<i>]: net <id>: go:<pkg>.<test> -> go:<pkg'>.<test'> is not a rename, move or split of a committed map`. Fields `test`, `subtest`, `pkg` take only such edits; every other field keeps v1's rule N. **A re-anchor onto a case of a merged test** (the nets re-anchor plan's G2-135: `TestBreakitANegativeDurationOverrideInABoundSlotIsRefused` becomes the case `a negative rate-limit override` of `TestANegativeBoundIsEDUR003`): when the composed pair comes from a `changed` entry with `into` (a merge or split), the edits may also set, change or drop `subtest` (rule 12's `""` forms), and the check is then on (`pkg`, `test`) alone; under a rename, move or K3s pair a `subtest` edit stays judged as written (a K3s pair's decoded literals). Whether the successor runs that subtest is run-time: the nightly nets job on the branch (exit criterion 8) runs the net's target `<test>/<subtest>`, and a subtest the successor does not run selects nothing, which `nets.py`'s control names. Cases G9 `TestReanchorOntoACaseOfAMergedTestSetsItsSubtest` (0) and G10 `TestReanchorSettingASubtestOnAPlainRenameIsRefused` (2), TG-a.
3. **Every Go net names a test after.** For every net with `pkg` and `test` at the after side, `test` is a top-level test function of a `_test.go` file of directory `pkg` (the after side's type check) → else **1** `net <id>: go:<pkg>.<test> names no test at the after side`. A re-anchored net onto a split successor must still be caught by its new target: the nightly nets job on the branch judges that (exit 8).

```go
// compareReanchor is rule N's schema-2 part: the pairs of every committed schema-2 map, each nets edit checked to be one,
// and every Go net naming a test at the after side.
func compareReanchor(bc, ac *typeCheckedSide, before, after side, m *renameMap) (ex exemptions, printed, differ, refused []string)
```

### 2.9 Comment-only commits, and the directive lists (`directivelist.go`, `main.go`)

A commit that changes only comments in `.go` files (the G7 findings in tests, history ids in comments) carries no map. Its proof is the plain mode, `astequal <parent> <commit>`: every Go file the diff names compared with comments stripped and `//go:` directives and Example output comments kept, and now also the directive lists. **The directive lists** (DQ-8, DA-14, QA2-6): for each Go file at a side, the ordered list of its comments that the suppression grammar or a tool reads, each as its text with trailing spaces trimmed: a `//` comment whose text right after `//` starts `nolint`, `revive:`, `nosec`, `#nosec`, `gosec:`, `gocyclo:`, `line `, `export ` or `go:build`, or right after `// ` starts `nolint`, `revive:`, `nosec`, `#nosec`, `gosec:`, `gocyclo:` or `+build`; and a line comment that starts `// Code generated ` and ends ` DO NOT EDIT.` (`gate/runner/suppressions.py`'s `GENERATED`; linters skip such a file). The list is `gate/runner/suppressions.py`'s `PREFILTER` without its Python-only entries (`fmt:`, `noqa`, `yapf:`, `isort:`), read as prefixes rather than substrings so an ordinary comment holding "line " is not one; `TestDirectivePrefixesCoverTheSuppressionPrefilter` (§8 H10) reads `PREFILTER` from the Python file (a small AST read of the tuple, as A9 reads `HISTORY`) and fails when an entry other than those four has no prefix here.

```go
// directivePrefixes are the comment starts the suppression grammar, the linters, the compiler or cgo read, matched
// right after "//" (and the first group also after "// "); a comment starting with one is a directive comment.
var directivePrefixes = []string{"nolint", "revive:", "nosec", "#nosec", "gosec:", "gocyclo:", "line ", "export ", "go:build"}

// directiveComments lists a Go file's directive comments in source order: those starting with a directivePrefixes
// entry, "// +build" lines and the generated-file marker, which change what a linter, the compiler or cgo does though
// go/ast reads them as comments.
func directiveComments(file *ast.File) []string

// directiveListDiffers returns one line per file whose directive comments differ between the sides.
func directiveListDiffers(before, after map[string]*ast.File) []string
```

A difference is **1** `astequal: <file>: directive comments differ: before [<list>]; after [<list>]`. The plain mode (`run`, `main.go:55`) runs it over every file it compares; every schema-2 kind runs it (§2.3 step 5); a schema-2 rename runs it in `renameV2Checks`. A schema-1 map does not (S1.1c-12's verdicts unchanged); the plain mode's verdict changes only where a directive comment changed, which is stricter. The suppression grammar's fields (`// PERMANENT reason="…" ref=… sprint=…` after a `//nolint`, `gate/runner/suppressions.py:52`; `internal/runtime/breakit_test.go:80`) are part of the `//nolint` comment's text, so a history-id fix that edits them differs here; §5.11 skips them as data that stays.

**Output forms left open, as built** (TG-a's choices, now the spec): an empty set in a printed line reads `holds nothing`; a `literals` entry no test reaches prints `subtest <from> -> <to> run by no test`; a directive list is printed Go-quoted (`before ["//nolint:x"]; after []`).

### 2.10 The new refusals and differences, in one list

All lines start `astequal: `; refusals print, then `astequal: refused`, exit 2.

- Map: §1.3 rules 2, 4–6, 11, 12, 14–20.
- Dispatch: `a Python map is renamecheck's`; `<kind>: <path> is not a test file; …`.
- K3: `… makes a test out of a helper or a helper out of a test …` · `… changes what kind of test it is` · `… is not renamed (TestMain and examples keep their names)`.
- Literal tests: `literals[<i>]: test names …; the literal at … is run by …` · `literals[<i>]: no test reaches the literal …`.
- Run patterns: `… selects <old>; list its rename in literals` (2) · `run pattern at …: selects …, before …` (1).
- Integer edits: `edits[<i>]: <file> <pointer> holds …` · `edits[<i>]: min_wants of row <id> moves … and not in …` (2).
- K5: 2.4.1–2.4.9 (2 for what the proof cannot judge or the map does not describe; 1 for a moved test that checks or runs differently).
- Merges §2.5; removals and body changes §2.6 (harness 2; the units, `kept` and `computation` lines printed with exit 0); covered §2.7; re-anchor §2.8; directive lists §2.9.

### 2.11 Acceptance before PR 1 merges (rulings 1 and 5)

Both are coordinator procedures on PR 1's combined tip, run once in W1's combine and again in PR 1's break-it (TG's, and TP/TR's); their command lines and results go into the record. §3.0 and §9.0 point here.

**Real moves, one of each shape** (DA-1, DA-2's pre-mortem; ruling 1). On a scratch branch from PR 1's combined tip (local, never pushed to the PR, deleted after the record holds the result), the coordinator makes, from the table's planned rows, each as its own commit with its map written as the lane will write it: (a) root → `conformance/scenario`: `snapshot_test.go` whole, its twelve helpers copied (§2.4.10's map), on top of X1 (§7.6), expecting the `race-repeat … deferred` line; (a′) at once after it, §7.6b's registration commit (settlement 14 requires it); (b) `internal/playback` → `internal/runtime`: one of answer 9's three files, K5, `qualifiers` `{"runtime": ""}`, the moved tests reading no playback flag, its timing entries moved by `literals`; (c) a Python module to `gate/tests/`: `gate/runner/tests/test_run_guard.py`, K4p with its `REPO` rebased (§3.2) and `gate/tests/__init__.py` added. Then, so the newest proofs meet real commits before PR 1 merges (DV-8, QA2-18): (d) G2's `breakit_test.go` body change (§2.3a) with its two `added` plants and the kept units' plants, the plant runner's control and parent runs exercised; (e) the decided removal of `TestActivateRacingRemoveOfAnInactiveApp` (`internal/runtime/lifecycle_races_internal_test.go:41`; [second batch answer 5](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table-the-second-batch)) with its plants, the after target `TestBreakitActivateRacesRemove` in the same directory; (f1) one S4 copy into `gate/runner/tests/support_rows.py`; (f2) the `Scan` split of `gate/runner/tests/test_vulns_row.py` with its inherited-run plants. And (V3-9, QA3-1, QA3-6): (g) G3-164's body change — the 23 `bkFault`/`bkClean` calls made a `t.Run` table ([G1 questions answer 2](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch)) — with its 23 plants, each `after` naming its case's `subtest` (successor plants and kept-unit plants with `computation`); (h) a body change that drops a table case, its lost-subtest plant caught in its subtest; (i) a real merge (`internal/plan`'s `strValue` into `strV`); (j) a schema-2 K3 rename of a test a net names, then (k) the coordinator's re-anchor of that net; (l) a covered removal when the table plans one — the table plans none (no row's proof is `covered`; QA4-15), so (l) is recorded as none planned, and the covered form meets a commit only in the dry run's synthetic rows (§9.1). Each is proven with PR 1's build — the Go maps by `astequal -renames <map> HEAD~1 HEAD`, the Python maps by `renamecheck.py`, each with `testlist.py --map` — and all together by `testledger.py <tip> <scratch-head> --through W3 --rows acceptance.json --astequal <bin> --prove --commits 0:<n> --out acc.json` (`--through W3` because (c), (f1) and (f2) are W3 rows; `acceptance.json` names each commit by its row key or, for a coordinator commit, by `commit:<subject>`, QA3-2), then `testledger.py --collect <tip> <scratch-head> acc.json --rows acceptance.json --proof-build <PR 1's tip>` (`--proof-build` stands in for the sidecar's `proof_build`, which is null until PR 1 merges); the expected exit of each is 0. **Negative twins** of (a), (d), (e), (g) and (h), each on its own branch from the tip and proven alone (QA3-4), must each give exactly its expected finding: (a) with one statement changed, **followed on its branch by (a′)** so a deferral the move opens is met and the move's commit holds one finding only (QA4-2); (d) with a kept unit unplanted; (e) with its plant red by a panic; (g) with one case's plant naming another case's subtest; (h) with the lost-subtest plant failing in another subtest. **Each twin's commands** (QA4-2, V4-10): its own rows file, `<twin>.json` = `{"schema": 1, "rows": {"commit:<the twin's subject>": {"expect": "<its finding>"}}}` (for (a)'s twin also `"commit:<(a′)'s subject>": {"expect": "pass"}`), then `testledger.py <tip> <twin-head> --through W3 --rows <twin>.json --astequal <bin> --prove --commits 0:<m> --out <twin>-result.json` (exit 1, printing its finding; a slice's exit is never the verdict) and `testledger.py --collect <tip> <twin-head> <twin>-result.json --rows <twin>.json --proof-build <PR 1's tip>` (expected exit 0: the expected finding met, nothing else). The record holds each twin's two commands and exits. Expected for the positives: exit 0 from both commands, each proof printing its group's exit-0 line, every plant caught at its assertion, (a′) meeting (a)'s deferral (the coordinator's spike ran K5's checks by hand on (a) and on a playback → runtime move and found them equal under §2.4's rules as now written: 166–192 ms to type-check 52 units a side, 2–5 ms for K5's checks; `go list` and the worktrees dominate, about 5.7 s for v1's `-renames` end to end). A refusal is a tool finding of PR 1, fixed in PR 1 before it goes to the owner.

**Schema-1 replay** (DA-5, DQ-7; ruling 5; settlement 15). For each of the 79 maps under `docs/sprints/s1-1c-12-renames/`, the commit `c` that added it (`git log --diff-filter=A --format=%H -- <map>` on `main`) is proven twice: by the build of the sprint's base (`git merge-base HEAD main`, recorded) and by PR 1's build — `astequal -renames <map> <c>^ <c>` for a Go map, `renamecheck.py <map> <c>^ <c>` for a Python map — and the two exit codes and stdouts must be byte-equal. Any difference is a PR 1 finding (should-fix at least; a changed verdict is a blocker). The record holds the table: map, exit at each build, `equal`/`differs`. The question is whether PR 1 changed a schema-1 verdict, and the base build is the last S1.1c-12 proof; a base-build verdict that differs from what S1.1c-12's record shows is a separate finding about S1.1c-12's history, recorded, not PR 1's. A pinned test holds the Go half in the tree: `TestSchemaOneVerdictsUnchanged` (§8 A10) proves the S1.1c-12 fixture maps of `testdata/renamemap/valid/` under both the v1 path and the dispatcher and expects identical verdicts; `test_a_schema_1_map_takes_the_v1_compare_unchanged` (§8.2) is its Python twin.

**The Python half of the replay** (DV-16): `renamecheck.py` runs from a worktree at the base (`git worktree add <tmp> <base>`), the base taken from a freshly fetched `origin/main` (`git fetch origin main` then `git merge-base HEAD origin/main`), its sha recorded; PR 1's half from the proof worktree.

**The comments pull requests, re-proven** (QA2-12, QA3-8). Both were rebase-merged to `main` before §2.9's directive lists existed: the test-comments PR #83, `6072b817..c21d8642` (its last commit "test(gate): re-anchor six nets whose hunks quote comments the comment commits rewrote …"), and the production-comments PR #84, `c21d8642..f9e2849f` (its last commit "test(docs/language/checks): comments say what the tests do, without history ids"; 31 commits, among them `.githooks/pre-commit`, `go.mod`, `gate/proofs/go.mod` and the nets re-anchor "test(gate): re-anchor net G2-5 …"). `main` is never rewritten, so its shas stand. The coordinator runs `testledger.py --comment-commits 6072b817 f9e2849f --astequal <bin>` (§5.7) with PR 1's build and records its output and exit; `--comment-commits` selects every commit whose paths are all `.go` files, `.py` files, files whose first line is a Python shebang (`#!` naming `python`), or `go.mod` files (QA4-8), proves a shebang file as Python and `go.mod` by a comment-only rule (the non-comment lines and every `// indirect` marker equal); a finding is a PR 1 finding, dispositioned before PR 1 goes to the owner. Expected (the range read with `git diff-tree`: 86 commits; the only other paths are `gate/nets.json` in c21d8642 and c848598d): `testledger: comment-commits: 84 proven, 2 skipped (test(gate): re-anchor six nets whose hunks quote comments the comment commits rewrote …, test(gate): re-anchor net G2-5, whose hunk quotes a …)`, exit 0; the hook commit (`docs(.githooks): …`) and the `go.mod` commit (`docs(go.mod, gate/proofs/go.mod): …`) are among the proven. The sprint base is `main` at f9e2849f.

### 2.12 Lanes TG-a and TG-b (the owner's split)

TG splits before it starts ([owner, the re-review's answer 1](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-re-review-and-the-sprints-size)); one owner per file throughout, sizes read at 1 SP ≈ 1 lane-day, the pace v2 used and the owner took as it is (no SP-to-day rate is recorded; the record holds the measured pace).

- **TG-a, the move and rename proofs (≈ 6.75 SP).** Owns `rmap.go`, `rmapcheck.go` (from TP's v5 pick), and, for the reshape wiring only and behaviour-preserving (the owner's 2026-12-05 answer 2: every existing test stays green, `compareRewritten` only delegates to the new inner function with no skip list, and the schema-1 replay re-proves the old maps), `wiring.go` (`isRenameMap`, which reads `mapDirOf`; GitNexus HIGH), `renamed.go` (`judgeOtherFiles` in `compareRenamedSides`; HIGH) and `compare.go` (`compareRewritten`; CRITICAL), `testobject.go`, `mapdirs.go`, `kinds.go`, `renames.go`, `scope.go`, `testfuncs.go`, `others.go`, `lawfiles.go`, `runpatterns.go`, `literaltests.go`, `refgraph.go`, `harness.go`, `testmoves.go`, `testmoves_rows.go`, `testmoves_paths.go`, `directivelist.go`, `netsrule.go`, `main.go`, `testdata/lines/deferred.txt`, and §8 A, K (but K3, K4, K9, K13, K14), B, C, G, H. **The loaders were built before G1 by TP** ([the italic note "TP's first steps start before G1"](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-re-review-and-the-sprints-size); "feat(tools/astequal): the rename map's schema 2 loader …", "feat(gate): the rename map's schema 2 in the Python loader …", and the canonical-id fix "fix(gate, tools/astequal): both map loaders refuse a test id that is not the canonical form …"); **TP lands the v5 delta of both loaders in its fixture pick** (V5-6: the fixtures, `rename_map.py`'s delta and `rmap.go`/`rmapcheck.go`'s delta, as one pick of TP's commits, so the fixture walk of `rmap_test.go` and `LoadMapTest` are never red on the picked branch: rules 12's `""` subtest forms, 16.7–16.9, 17.3's and 18.3's `exceptions`, 21, and the new fixtures' messages); **after that pick `rmap.go`, `rmapcheck.go` and `rmap_test.go` pass from TP to TG-a** (V4-8), recorded in the record's hand-off list, and `rename_map.py` stays TP's. Order, after that pick: 1. (none; the loader delta is TP's); 2. the dispatch (§2.3, K): `kinds.go` calls `compareMerges`, `compareRemovals`, `compareChanged` and `main.go`'s `-covered` case calls `runCovered`, and the rename path is wired to `compareReshapes` (§2.3c's seam: TG-a owns `renamed.go` and `compare.go` for this wiring, with K15), so this commit also adds `merges.go`, `removals.go`, `covered.go` and `reshape.go` holding only those signatures — `compareRemovals` and `compareChanged` take `compareMerges`' signature, `(bc, ac *typeCheckedSide, before, after side, m *renameMap) (ex exemptions, printed, differ, refused []string)` — each body refusing `<kind> is not built` (exit 2); from that commit on the first three files are TG-b's and `reshape.go` is TG-c's, and `assertions.go`, which no TG-a file calls, is created by TG-b (as built); 3. `refgraph.go` with `reached` and its case, and `harness.go`'s `harnessOf`/`packageRelative` (TG-b and TG-c read them); 4. K3, run patterns, literal tests (B); 5. integer edits (§2.3b); 6. K5 (C); 7. the re-anchor (G, with G9 and G10); 8. the directive lists (H). Sizes: dispatch and stubs 1.5, the reshape wiring and K15 0.5 (V5-2), refgraph with `reached` and harness 0.75, K3/patterns/literals 0.5, integer edits 0.5, K5 2, re-anchor with the subtest edit and directives 0.75: ≈ 6.5 SP, plus the `reshapes` stub 0.25: ≈ 6.75 SP (the loader delta's 0.5 moved to TP, V5-6). **The hand-off:** the five stub files pass from TG-a once, at TG-a's step 2, and TG-a never edits them again; one owner at a time.
- **TG-b, removals, merges and body changes (≈ 4.25 SP).** Owns `merges.go`, `removals.go`, `assertions.go`, `covered.go` (after TG-a's step 2), `testdata/lines/units.txt`, and §8 D, E, F and K3, K4, K9, K13, K14 (in `removals_test.go`; K13 and K14 pass only once `compareRemovals` and `compareChanged` exist, so they are TG-b's, V4-7). Order, after TG-a's step 3: 1. merges (D); 2. removals with the harness refusal, plant files accounted and exceptions (E1–E5, E12–E14, K3, K9, K13, K14); 3. assertion units, `kept`, the statement sequence with every header's text, the cut with its reach and cleanup rules, the report spans and the golden (F, F28–F37); 4. the body-change kind (F1–F11, K4); 5. the covered form (E6–E11, E15–E17). Sizes: merges 0.5, removals 1, units and sequence 2.25 (v5's headers, reach and marks; v6's unit statements in S, V5-1), covered 0.5: ≈ 4.25 SP.
- **TG-c, reshapes (≈ 1.5 SP; new in v5, owner, the map-form gaps answer 2).** A new lane for new work, so no running lane is split (ground rule 6). Owns `reshape.go` (after TG-a's step 2) and `reshape_test.go` (R1–R8, §8.15). Order, after TG-a's step 3: §2.3c's steps 1–6, red first; it fills `compareReshapes` (§2.3c's seam) and edits no other file: TG-a's step 2 wires the rename path to drop its `accounted` paths before `unpairedPaths` and to pass its `orderSkip` to the order check (V5-2), so R1, R2 and R8 turn green in TG-c's own file.

## 3. The Python proof — `gate/bench/renamecheck.py` and its rule modules (lane TR)

*S1.1c-12's note §3 stands for every schema-1 map and for the rename group of a schema-2 map. Lane **TR** owns `gate/bench/renamecheck.py`, `rename_paths.py` (new), `rename_pymoves.py` (new), `rename_pybodies.py` (new), `rename_nets.py`, and their tests `test_renamecheck*.py`, `test_rename_paths.py`, `test_rename_pymoves.py`, `test_rename_pybodies.py`, `test_rename_nets.py` (TR takes `rename_nets.py` from TG's plan-check row; TG keeps `tools/astequal/netsrule.go`). Each new rule module imports `rename_map`, `rename_scopes` and `rename_pairing` only, never `renamecheck`; `ImportGraphTest` and `FreshImportTest` (`gate/bench/tests/test_renamecheck.py`) gain the three. TR starts after TP's two first commits: the shared fixtures, then `rename_map.py`'s v2 loader (§6.7).*

### 3.0 Schema 1 unchanged, and the replay

Every step below runs only for a schema-2 map; a schema-1 map takes `renamecheck.compare` exactly as at c21d8642. The cross-directory path rule (§3.2) is schema-2 only too, so a schema-1 `files` pair across directories keeps S1.1c-12's verdict.

**The replay** (a W1 acceptance item, repeated in TP/TR's break-it) is §2.11's schema-1 replay, one procedure for both languages: every S1.1c-12 map commit re-proven by PR 1's build and by the sprint base's build (`git merge-base HEAD main`, recorded; settlement 15), exit code and stdout byte-equal.

### 3.1 The dispatch

`rename_verdict` (`renamecheck.py:823`) loads the map as today, then dispatches on `rename_map.map_group(rmap)` (schema 2) — the group decides the pipeline, so the rename pipeline carries no exemption for any other kind:

| Group | Compare | What it refuses before comparing |
|---|---|---|
| schema 1, or `rename` | `compare` (`renamecheck.py:61`) unchanged; under schema 2 it also runs §3.2's path rule for every `files` pair whose directories differ, accounts for an added `__init__.py` holding at most a docstring in a directory that exists only at the after side and receives a moved module (`pytests.py:94`'s `missing_init` needs it), and runs §3.9's `test` check | as today |
| `move` (Python) | `rename_pymoves.compare_moves`, routing each entry by its form: a copy or a re-point to §3.3, a test move (`to` a test module, rule 16.7) to `compare_test_moves` (§3.3a); one map may mix them, each entry judged by its own form (QA5-10) | §3.3, §3.3a |
| `split` | `rename_pymoves.compare_split` | §3.4 |
| `removal` (`py:` ids) | `rename_pybodies.compare_removed` | §3.5 |
| `body change` (`py:` ids) | `rename_pybodies.compare_changed` | §3.6 |
| `re-anchor` | `rename_nets.compare_reanchor` (the `py` fields) | §3.8 |
| `move`/`merge` (Go), `removal`/`body change` with `go:` ids | refused, `GO_MAP_REFUSAL` (today's text: `the map renames Go objects; run astequal -renames`) | — |

Each new compare reuses, unchanged: `rename_scopes.index_modules`, `_canonical_forms` (`:305`, with `spellings` `{}` and its `moves` argument carrying the entry's module pairs), `_first_difference`, `_directive_comment_difference` (`:384`), `rename_others.judge_other_files` (so `edits` and `literals` on law files take rule J and rule T exactly as in a rename), `_mode_refusals` and `_load_after_map`. Each takes, per kind, an explicit **exemption list** (ruling 1); everything not on it is compared as in a rename, order included:

| Kind | May be absent after | May be added after | May differ | Added or deleted `.py` files accounted for | Order judged |
|---|---|---|---|---|---|
| move: copy | — | each copy's `to` object | — | a new module `S` whose every top-level statement is a copy's `to`, an import, `__all__` or the module docstring | yes, except within a new `S` (its copies are compared by name) |
| move: re-point | each `decls` object at `from` | in `from` and in each borrower, exactly one `from <to> import <the decls names it uses>` (the owner's v5 answer 2, V5-3: `test_rows_go.py:61` defines `wrapper` and its own tests use it at `:91`, `:142`, `:192`, `:511`) | each import statement that imports a `decls` name from `from` (re-pointed to `to`), and a borrower's `from <from> import …` that loses exactly the re-pointed `decls` names and nothing else; and (N1, the owner's 2026-12-05 answer 1): (a) an existing `from <to> import …` of `from` or of a borrower that gains exactly the re-pointed `decls` names it uses and nothing else, in which case no statement is added (ruff's `I001`, pinned 0.17.6 with `ruff.toml`, allows one statement per module: `test_rows_go.py` re-points its own names to `support_rows` and borrows `unsound`, `:24`, re-pointed there too; `test_rows_smells.py` likewise with `DESIGN_TOML`, `:24`); (b) with several entries sharing one `to` in one commit, a module's one added or widened statement carries the union of those entries' names; (c) a borrower's module-form import of `from` (`import <from>` or `from <pkg> import <leaf>`, with its alias) becomes the same form naming `to` with the same alias when every attribute read through it is a re-pointed `decls` name (`test_renamecheck_design.py:12`, `… as cli_harness`), else it is kept and one same-form import of `to` is added (`test_rename_glob_scan.py:8`, `test_rename_glob_cover.py:12`) | none | yes, with the deleted objects and every added, widened or switched import taken out |
| move: test move (§3.3a) | each `decls` name at `from` | each `decls` name and each copy's `to` at `to` | — | `from` deleted and `to` added as §3.3a item 5 says | yes, without the moved names (V5-4) |
| split | — | `S:C` for each split class `C` (a copy) | `A:C` (§3.4's form only); each borrower's class bases (§3.4) | a new `S` as for a copy | yes |
| removal | each listed test method; a listed class whose every test is listed; each helper only removed tests reach (§3.5) | — | — | a deleted test module whose every test is listed and whose other statements are helpers only those tests reach; each plant file the map names, under `docs/sprints/s1-1c-13-plants/` (settlement 19) | yes |
| body change | each listed id absent after (a split's old id) and each helper only it reached | each listed id absent before (an `into` successor, a new test) and each helper only listed tests reach | each listed test's body (replaced by `pass` at both sides) and each helper only listed tests reach | a new test module whose every test is a listed id and whose other statements are helpers only listed tests reach; each plant file the map names, under `docs/sprints/s1-1c-13-plants/` (settlement 19; `rename_others.unpaired_paths`, `gate/bench/rename_others.py:325-335`, takes the accounted set out first, as Go's `judgeKindOtherFiles` does) | yes, over the statements not exempted |

"Only listed tests reach" is §3.6's reference rule, the harness refused first.

`Verdict` gains `rows: tuple[str, ...] = ()` (§3.7, printed after `checked` as `renamecheck: rows <line>`) and `group: str = "rename"`; the exit-0 count line names the group: `<n> modules, <s> statements equal; <group>: <k> objects` for every group but `rename`, whose line is today's.

### 3.2 K4p across directories: `__file__` paths rebased (schema 2)

**The problem.** A module that builds a path from its own location — `REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))` in `gate/runner/tests/test_run_guard.py:17`, `gate/canary/tests/test_workflow.py:12`, `gate/canary/tests/test_commands.py:19` and 22 more test modules; `pathlib.Path(__file__).parents[3]` in `gate/bench/tests/test_renamecheck.py:27`; `pathlib.Path(__file__).parent / "testdata" / …` in `test_rename_glob.py:11` — reads the same text at a new depth and names another directory. K4p compares text, so today it says equal.

**The rule** (schema 2; the rename group's `files` pairs `p → p'` with `posixpath.dirname(p) != posixpath.dirname(p')`, and §3.3's moves whose two modules lie in different directories): in every moved module, and in every module that reads `<moved module>.__file__` (`gate/bench/tests/test_nets.py:496` reads `nets.__file__`), every *path expression* is evaluated to the repository path it names, at the before side from the module's before path and at the after side from its after path. The canonical form replaces each maximal path expression with the call `__repo_path__("<target>")`; the before side's target is first passed through the map's `files` moves (a target equal to a moved file's `from` becomes its `to`). The compare then decides: equal only if every path names the same repository file or directory, or the moved file's new self, and all other code is equal. A pair within one directory keeps S1.1c-12's behaviour.

**Path expressions** (`rename_paths.evaluate(node: ast.expr, here: str, names: Mapping[str, str], side_paths: Mapping[str, str]) -> str | None`; `here` the module's repo-relative path; `names` the path names in scope; `side_paths` dotted module → path at this side; returns the target, or None when `node` is not a path expression):

| Form | Value |
|---|---|
| `__file__` (the module's own; a name never rebound in the module) | `here` |
| `M.__file__`, `M` bound by an import to a repo module | `side_paths[M]` |
| `os.path.abspath(x)`, `os.path.realpath(x)`, `os.path.normpath(x)`, `os.fspath(x)`, `str(x)`, `pathlib.Path(x)`, `Path(x)` (bound by `from pathlib import Path`), `x.resolve()`, `x.absolute()` | `x`'s value |
| `os.path.dirname(x)`, `x.parent` | the parent of `x` |
| `x.parents[k]`, `k` an integer constant ≥ 0 | the (k+1)-th parent of `x` |
| `os.path.join(x, s1, …)`, `x / s`, `x.joinpath(s1, …)`, every `s` a string constant without a leading `/` | `x` joined with the constants, normalised (`..` resolved) |
| a name bound exactly once in its scope (by `symtable`) to a path expression (`REPO`, `HERE`, `GATE`, `TESTDATA`, `root` in `test_rename_nets.py:670`) | the value of its binding |

A target is repo-relative and normalised (`""` the repository root); above the root it is written `"../<rest>"` (so `test_run_guard.py` moved to `gate/tests/` with four `dirname()` calls names `".."`, and differs from the before side's `""`). Path names follow S1.1c-12's §3.3 scope rules (a name bound twice, or bound in a loop, is not a path name).

**Refusals (exit 2):**
- `files[<i>]: <module>:<line>: __file__ is used in a form the proof does not evaluate; a move across directories needs the plant proof` — `__file__` of a moved module (its own, or `M.__file__` elsewhere) used other than as the innermost operand of a path expression (`__file__.rsplit("/", 1)`, `f"{__file__}"`, `__file__[:-3]`, a call that is not a form above). For a §3.3 move the prefix is `moves[<i>]:`.
- `files[<i>]: <module>:<line>: <name> holds a path and is bound more than once; the proof cannot tell which value a read sees` — a path name rebound (assigned twice, augmented, deleted, or `global`-assigned in a function).
- `files[<i>]: <module>:<line>: an absolute path in a path expression`.

**What it does not do.** A path built from the working directory (`os.getcwd()`, a relative string opened directly) does not depend on the module's depth: every Python row runs with the repository root as the working directory (`gate/runner/rows/__init__.py`, the shim). A dotted module name in a string is S1.1c-12's §3.6 string rule and §5.8's selector check.

```python
@dataclasses.dataclass(frozen=True)
class PathUse:
    module: str          # dotted module
    line: int
    col: int
    target: str          # repo-relative, normalised; "../x" above the root

def path_uses(module: rename_scopes.PyModule, here: str, side_paths: Mapping[str, str]) -> tuple[list[PathUse], list[str]]: ...
    # every maximal path expression of the module and its refusal lines
def path_refusals(before: dict[str, rename_scopes.PyModule], after: dict[str, rename_scopes.PyModule],
                  rmap: rename_map.RenameMap) -> list[str]: ...
def rebased_targets(before: dict[str, rename_scopes.PyModule], after: dict[str, rename_scopes.PyModule],
                    rmap: rename_map.RenameMap) -> tuple[dict[tuple[str, int, int], str], dict[tuple[str, int, int], str]]: ...
    # (before side, after side): (module, line, col) -> target, the before targets passed through the files moves
```

`_canonical_forms` takes one more keyword argument, `paths: Mapping[tuple[str, int, int], str] = {}`; its default keeps every existing caller's output byte-equal.

### 3.3 Python moves: the copy and the re-point (group `move`)

**The shape** (plan §2 S4). The S4 owner lands each `support_<topic>.py` holding copies of the names test modules borrow, re-pointing nothing (the **copy**); each lane then re-points its imports to the support module and deletes the borrowed definitions (the **re-point**). A base `TestCase` that holds tests and is borrowed is split (§3.4). Forms (ruling 4):

| Form | The commit | The map's `moves` entry |
|---|---|---|
| copy (S4) | adds or extends `S` with copies of names of test modules; nothing else changes | `{"from": "<A>", "to": "<S>", "decls": [], "qualifiers": {}, "copies": [{"from": "<A>:<X>", "to": "<S>:<X>"}, …]}`, one entry per source module `A` |
| re-point (P1–P5) | changes `from <A> import X` → `from <S> import X` in the borrowing modules and deletes `A:X` | `{"from": "<A>", "to": "<S>", "decls": ["X", …], "qualifiers": {}, "copies": []}` |

**Equality under a move** (`rename_pymoves.compare_moves(before: dict[str, str], after: dict[str, str], rmap: rename_map.RenameMap, changed: frozenset[str]) -> renamecheck-shaped (refused, differ, printed)`): for a copy, `S:X`'s canonical form (S1.1c-12 §3.2, docstrings removed unless the module reads them) at the after side must equal `A:X`'s at the before side after every reference to a name `A:Y` with `Y` in the entry's `decls` or copies is rewritten to `S:Y`, and path expressions rebased (§3.2) when `A` and `S` lie in different directories. For a re-point, `S:X` exists at both sides and is unchanged, `A:X` is absent after, each re-pointed import statement differs only in its module, and **`S:X`'s canonical form equals `A:X`'s before form** under the same rewrite as the copy's (the owner, the map-form gaps answer 3): a helper changed between its copy and its re-point, or a re-point onto a same-named helper the copy did not come from, is exit 1 `moves[<i>]: <S>:<X> is not a copy of <A>:<X>: <label>`. **The closure:** every other name `X`'s body reaches must resolve, at both sides, to the same repository object (a production import, a standard-library name, or a name of `S`); `A:X` may not refer to an `A` name that does not move.

**Refusals and differences** (prefix `moves[<i>]: `):
- exit 2 `<A>:<X> refers to <A>:<Y>, which does not move; add it to decls or copies` (the closure);
- exit 1 `<S>:<X> is not a copy of <A>:<X>: <first differing statement label>` (a copy weakened on the way);
- exit 2 `<S> imports the test module <A>` (a support module importing a test module, D8);
- exit 1 `a re-point leaves <A>:<X> in place` (two live copies);
- exit 1 `<A>:<X> is deleted but <file>:<line> still imports it from <A>`;
- exit 2 `<from> and <to> are not Python modules of this map's side` (`A` not a tracked `.py` module at both sides; `S` not one at the after side for a copy, at both for a re-point);
- exit 2 `<S>:<X> exists before the copy; a copy adds a name` (a copy onto an existing name; S1.1c-12's rename collision);
- exit 2 `copies[<j>]: <A>:<X> copies onto <S>:<Y>; rename it in place first` (a copy whose two names differ; the rename-in-place series below);
- exit 1 `<module>: <label> differs` for any statement outside the exemption list (§3.1).

**A copy keeps the name; a name changes in place first.** About 17 borrowed names land in `support_rows.py` and the bench's support module under new names (`Base` → `PythonRowsTest`, `GOOD` → `PASSING_MODULE`, the two `wrapper`s → `files_wrapper` and `go_wrapper`, the two `scan`s, `Scan` → `ScanWorld`). Rule 19 keeps a rename out of a move commit, and §3.3's equality is a name-for-name compare, so a copy never renames. The S4 step is three commit series, in this order, before any P lane runs (the S4 owner owns the owning test modules for its step):
1. **Rename in place** — one commit per owning test module (or per set of modules a name is imported across): a schema-2 map of the rename group, `py` entries `{"module": "<A>", "object": "<old>", "to": "<new>"}` with `literals`/`kept` as S1.1c-12 needs, renaming the definition and every importer and use (S1.1c-12's Python rename proof, `renamecheck.compare`, plus `testlist.py --map`: a renamed class that holds tests, `Scan`, maps its ids `py:<A>.Scan.<m>` → `py:<A>.ScanWorld.<m>`; a borrower's inherited ids keep the borrower's class name and do not change). Two same-named helpers in two modules (`wrapper`) are two entries of different modules, each onto its own new name.
2. **Copy** (§3.3's form): `copies` `{"from": "<A>:<new>", "to": "<S>:<new>"}`; the split (§3.4) of a renamed base uses its new name.
3. **Re-point** (the P lanes): `from <A> import <new>` → `from <S> import <new>`.

The ledger reads series 1 as **rename** commits (§5.4); the sidecar's helper rows for these names carry `proof` `K3` for step 1 and `copy` for step 2, two rows keyed by the old and the new name.

**Why the test ids hold.** A copy adds no test (a support module is never loaded as a test module; its classes are test-free bases or plain helpers, and §6.5's widened pytests rule admits it). A re-point keeps every test id of `A` and of each borrower.

### 3.3a The Python test move (group `move`; `rename_pymoves.compare_test_moves`)

The owner's map-form gaps answer 1: a `moves` entry whose `to` is a test module (rule 16.7) moves named classes and helpers between test modules, their ids following (§4.3). Proof (prefix `moves[<i>]: `):

1. **Declared where it says.** Each `decls` name is a top-level name of `<A>` before → else exit 2 `decls[<j>]: <X> is not declared in <A>`; absent from `<A>` after → else exit 1 `<A>:<X> is still declared after the move`; absent from `<B>` before → else exit 2 `decls[<j>]: <X> is already declared in <B>`; present in `<B>` after.
2. **Equal in its new home.** `<B>:<X>` after equals `<A>:<X>` before under §3.3's copy rewrite (references to moved and copied names rewritten, docstrings as there, §3.2's paths rebased when the directories differ) → else exit 1 `<B>:<X> is not a copy of <A>:<X>: <label>`.
3. **The closure** as §3.3; a moved class whose base is an unmoved class of `<A>` → exit 2 `<A>:<X> refers to <A>:<Y>, which does not move; add it to decls or copies`.
4. **The harness**, Go §2.4.7's two checks (V5-5 a): the harness H — `setUpModule`, `tearDownModule`, `load_tests`, module-level `addModuleCleanup` calls and module-level expression statements, **the module docstring excluded** — of `<A>` before equals `<B>`'s after (the moved tests meet the harness they had), and each of `<A>` and `<B>` keeps its own H from before to after (a deleted `<A>` or a new `<B>` has none at the side it lacks) → else exit 1 `harness <A> -> <B>: <name>: before <t>; after <t>`. Only `docs/language/checks/test_semantics.py:13` holds such a statement today (`sys.path.insert`), and no planned move takes it.
5. **Paths accounted.** `<A>` may be deleted when every top-level statement of it is some entry's decl, an import or the docstring; `<B>` may be added when it holds only moved decls, copies, imports and a docstring; both join the accounted set (settlement 19's mechanism).
6. **Order** is judged on the other statements of both modules, as in a rename.

The rows that run the modules (§3.7, with the test move's pair) and the floors (settlement 8) apply unchanged: a new or deleted module moves a `pytests` count in the same commit. A test move from a pytests module into `gate.proofs.drivers` changes the row kind and so never passes §3.7; the table plans none (no row's new id is under `gate.proofs.drivers` with an old id elsewhere; checked on the scratch table). Every other statement of `<A>` and `<B>` is compared as in a rename (§3.1's test-move row), so an unmoved test of either module changed in the same commit differs (V5-4). Cases: §8.15's Python test-move rows (TR) and loader fixtures (TP).

### 3.4 The base split and the inherited runs it removes (group `split`)

A borrowed base `A:C` that holds tests (`Scan` in `gate/runner/tests/test_vulns_row.py`, borrowed by `Exempt(Scan)` and `UnreadableCopyFile(Scan)`, plan §0 item 9) becomes a test-free `S:C` and a test-holding `A:C(S.C)`; each borrower that subclassed `A:C` (and so ran its tests a second time) subclasses `S:C` after and loses those inherited ids. One commit, one map (ruling 8):

```json
{"schema": 2, "commit": "…",
 "moves": [{"from": "gate.runner.tests.test_vulns_row", "to": "gate.runner.tests.support_vulns", "decls": [], "qualifiers": {},
            "copies": [{"from": "gate.runner.tests.test_vulns_row:Scan", "to": "gate.runner.tests.support_vulns:Scan"}], "split": ["Scan"]}],
 "removed": [{"id": "py:gate.runner.tests.test_vulns_row.Exempt.test_a_scan", "what": "inherited-run",
              "proof": {"plants": ["docs/sprints/s1-1c-13-plants/W3s-4.json"]}}, …]}
```

The split class is listed in `copies` as well as in `split` (§1.3 rules 16.2 and 16.6 refuse a `split` naming no copy).

**`rename_pymoves.compare_split`**, for each split class `C` of entry `i`:
1. `S:C`'s body equals `A:C`'s before body without its `test*` methods, in order; `S:C`'s bases equal `A:C`'s before bases → else exit 1 `moves[<i>]: split <C>: <what differs>`.
2. `A:C`'s after body equals its before `test*` methods, in order, plus its docstring; its bases are exactly `(S.C,)` or `(C,)` with `C` bound by `from <S> import C` → else exit 1 `moves[<i>]: split <C>: <what differs>`.
3. A `setUp`, `setUpClass`, `tearDown`, `tearDownClass` or class attribute left in `A:C` after → exit 2 `moves[<i>]: split <C>: <name> stays in the test module; a split moves every statement but the tests`.
4. **The borrowers.** Every class `B` at the before side whose bases name `A:C` (in `A` or any module importing it) either keeps `A:C` or changes exactly that base to `S:C` (`S.C`, or `C` imported from `S`), its body unchanged → else exit 1 `split <C>: <module>.<B>: <what differs>`. For a borrower that changes base, every before id `py:<module>.<B>.<m>` with `m` a test method of `A:C` (not overridden in `B`) is an inherited run the split removes.
5. **Every inherited run listed.** The set of step 4's lost ids equals the map's `removed` ids, each `"what": "inherited-run"` → else exit 1 `split <C>: <id> is no longer run and removed does not list it` / exit 2 `removed[<j>]: <id> is not an inherited run this split removes`.
6. Everything else is compared as a copy (§3.3's closure and refusals for `S:C`).

The `removed` entries' plant proofs (one per assertion the inherited run held, red at the parent on the inherited run and at the commit on the test that keeps the case, usually `A.C.<m>` itself) are §5.5's. A borrower whose own tests depended on the inherited methods' side effects is a body change, not a split: it differs at step 4.

### 3.5 Removals (group `removal`, `py:` ids; `rename_pybodies.compare_removed`)

For each `removed` entry with `"what": "test"`:
1. At the before side, `py:<M>.<C>.<m>` is a test method (`m` starts `test`) of class `C` of test module `M` → else exit 2 `removed[<i>]: <id> is not a test at the before side`.
2. At the after side, `C` no longer defines `m`, and no base supplies it → else exit 1 `removed[<i>]: <id> is still a test after`.
3. **What may go with it** (the closure): a helper (a top-level def, a class, a module-level assignment, a method of a non-test class) absent or differing at the after side is accepted only when, at the before side, every reference to it lies inside removed tests or other helpers accepted this way; a method's references count as its class's references (an instantiation, a subclassing, a use of the class name), so a fake's method is "used by" every test that builds the fake. Each is printed `removed with <id>: <module>.<name>`; any other absent or differing statement → exit 1 `<module>: <label> differs`.
4. **The harness is refused** (ruling 3): any differing, added or absent `setUpModule`, `tearDownModule`, `load_tests`, module-level expression statement (a call run for its effect), `unittest.addModuleCleanup` call, or, in a class holding a test that is not removed, `setUp`, `tearDown`, `setUpClass`, `tearDownClass`, `addClassCleanup` → exit 2 `<module>: <name> is harness; a removal does not change it`.
5. **Every lost id listed.** A test id of a compared module present before and absent after, not listed → exit 1 `<id> is removed and the map does not list it`.

An `inherited-run` entry outside a split map is refused (exit 2 `removed[<i>]: an inherited run is removed only by the split that causes it`); its only cause is a base change, which §3.4 proves.

### 3.6 Body changes (group `body change`, `py:` ids; `rename_pybodies.compare_changed`)

1. Each listed id is at the before side, the after side, or both (a split's old id may be gone after; an `into` successor or a new test absent before) → else exit 2 `changed[<i>]: <id> is at neither side`.
2. **The compare.** At both sides, the body of every listed test is replaced by `pass`; a listed test present at one side only is compared as absent at the other. Every other statement of every changed module is compared as in a rename (canonical form, directive comments, order) with the exemptions of §3.1's table.
3. **Helpers.** A differing, added or absent helper is accepted only when every reference to it at both sides lies inside listed tests (a method's references counting as its class's, as in §3.5) → else exit 1 `<module>.<name> differs and is used by <unlisted test or helper> (<file>:<line>); list every test it changes`. The reach is one pure function, `rename_pybodies.reached_helpers(modules: Mapping[str, str], roots: Collection[str]) -> frozenset[str]` (every module-level name and method reachable from the roots, a method through any use of its class), which the ledger imports for §5.5.2's S and the cut's reach rule, so TR's acceptance and TL's sequence read one reach (V4-3).
4. **The harness is refused**, as §3.5 item 4, with `a body change does not change it`.
5. A changed path that is not a test module or support module → exit 2 `changed: <path> is not a test file; a body change changes test files only`.
6. A test whose body differs and is not listed → exit 1 `<module>: <Class.method> differs and changed does not list it`.

What the change kept is §5.5's (the plants, and the touched assertion units the ledger computes); the (test, subtest) multisets are testlist's (§4.4). In a rename or move commit a differing test body is exit 1 as today.

### 3.7 The rows that run a moved module (kinds, not ids)

For each moved module `p → p'` (a cross-directory `files` pair, a module a §3.3 or §3.4 commit creates, and **each test move's `from` path → `to` path, `to` created or not**, V5-5 b; so a class moved into a module no pytests row runs is a difference here, not only at run time), the **row kinds** of each side are read from that side's `gate/registry.json`: every row whose git `expected_scope` (S1.1c-12's `:(glob)` rules: `**` crosses `/`, `*` does not; `:(glob,exclude)` removes; a plain pathspec names one path) holds the path, matched against that side's tracked list. A row's kind is its family for the wrapper families — `pytests` (rows running `gate/runner/rows/pytests.py`), `proofs` (`gate/proofs/row.py`) — and its id for every other row (`pyfloor`, `ruff`, `suppressions`, `semantics`, and from W3s `testnames`, `testimports`).

**`runner_rows(before_registry: str, after_registry: str, before_tracked: Sequence[str], after_tracked: Sequence[str], moved: Mapping[str, str]) -> tuple[list[str], list[str]]`** returns (printed, differ):
- printed, always: `renamecheck: rows <p> -> <p'>: <kind>: <before row ids> -> <after row ids>` per kind (`rows gate/runner/tests/test_x.py -> gate/tests/test_x.py: pytests: pytests-runner -> pytests`);
- differ (exit 1), the two sides' kind multisets unequal: `rows <p> -> <p'>: before [<kinds>]; after [<kinds>]` (a move out of every pytests row; a pyfloor module moved without the `edits` entry that re-points `pyfloor`'s `expected_scope` and its law pointer, rule J);
- differ (exit 1), a kind held by two rows at the after side: `rows <p'>: <kind> rows <a> and <b> each run it`.

**The floors** (every Python group, the rename group under schema 2 included). For each row of the two exact-floor families (`pytests`, `proofs`), the number of tracked files its scope lists is counted at both sides (`inexact_floors`' count, `test_rows_py.py:133`). A row whose count changes needs an integer `edits` entry on its `min_wants` in `gate/registry.json` and on its instrument in `gate/law.json`, `from` the before count and `to` the after count → else exit 1 `floors: <row>: its scope lists <a> files before and <b> after, and no edit moves its min_wants`; an edit whose `to` is not the after count → exit 1 `edits[<i>]: <row> min_wants <to>, but its scope lists <b> tracked files after`. So a removal that deletes a whole module (G3-13), a split or body change that adds one, and a move between rows each carry their floor, and the proof, not only T2, sees a missing one. The coordinator writes these edits as it picks the lane's commit (settlement 8, §6.6), and the proof runs on the picked commit; a lane's commit before it is picked fails here as it fails the floor pin.

The scopes check (`gate/runner/rows/scopes.py`, `pytests.py:56`) stays the run-time net. `gate/timing.json`'s coarse ids are §4.5's; Python nets, §3.8.

### 3.8 Re-anchoring Python nets (`rename_nets.compare_reanchor`)

A lane's rename or move of a Python test leaves `gate/nets.json`'s `py` field stale; the coordinator's re-anchor commit (`X-<n>.json`, `edits` only, all on `gate/nets.json`, plus the file itself; §5.4) fixes it. `rename_nets.py` today edits only `MUTATION_FIELDS` and `guards` (`rename_nets.py:15-16`). Under schema 2 it gains `py` for a re-anchor map; the Go fields (`test`, `subtest`, `pkg`) are judged by `astequal -renames` on the same map (§2.8), and each proof prints the other language's edits as `re-anchor: net <id>: <field> judged by <the other proof>` without judging them.

1. **The pairs.** `testlist.id_map_of` over every schema-2 map tracked at the before side under `docs/sprints/s1-1c-13-renames/`, in commit order (the whole sprint's maps, so a re-anchor may come after any number of lane commits; a net already re-anchored names the new id and needs no edit): every `renamed` pair `py:x → py:y` (renames, `files` moves, class renames, composed along chains), and every `changed` entry's `into` pair `py:x → py:s` for each successor `s` (ruling 7).
2. **Each edit is a pair.** For each `edits` entry on field `py` of net `<id>`: its `from` → `to` must be a pair of step 1 → else exit 2 `edits[<i>]: net <id>: py:<from> -> py:<to> is not a rename, move or split of a committed map`.
3. **Every Python net names a test after.** For every net at the after side with a `py` field, `py:<value>` is in the after side's Python listing (`testlist.py_ids` in a `mutate.Worktrees` worktree at the after revision; the adapter passes the set in) → else exit 1 `net <id>: py:<value> names no test at the after side`. This turns a stale net left out of the re-anchor red in the proof, not only in `nets-anchors`.
4. Every other field keeps rule N (exactly equal, or the path forms and edits for the mutation fields).

```python
def compare_reanchor(before: bytes, after: bytes, rmap: rename_map.RenameMap, pairs: Mapping[str, frozenset[str]],
                     after_py_ids: Collection[str]) -> tuple[list[str], list[str]]: ...   # (differ, refused)
```

Whether a re-anchored net is still caught by its new target is the nightly `nets` job's (answer 8); the proof judges the edit, not the catch.

### 3.9 The K3s `test` key in Python (ruling 4)

Under schema 2, a `literals` entry in a `test_*.py` or support module may carry `test`; then the literal is a subtest name. renamecheck derives the tests that run it: the literal lies in method `m` of class `C` of module `M` with `m` a test method → `py:M.C.m`; else (a module-level or class-level table, a helper) every test method whose body reaches the declaration holding the literal (references followed through the module and the support modules it imports; a method's references counting as its class's). The derived set must equal the key's (an array of one test id or more, §1.3 rules 4 and 20; open point J-1) → else exit 2 `literals[<i>]: test names <given>, but the literal is run by <derived>`. A `test` on a literal outside a test or support module → exit 2 `literals[<i>]: test is for a subtest literal of a test file`.

## 4. The test-list comparer — `gate/bench/testlist.py`, with maps, subtests and coarse ids (lane TP)

### 4.1 Command line

```
python3.15 -I -B <proof-worktree>/gate/bench/testlist.py <before-rev> <after-rev> [--map <map.json>]... [--no-subtests]
```

With no `--map`, S1.1c-12's behaviour is unchanged (its tests stay green), except the listing's wider Python scope (§4.2). Each `--map` is read with `rename_map.load_map` at `<after-rev>`; several compose in the order given (a later map's `from` reads the earlier map's result), which the ledger uses to judge a range. `--no-subtests` skips §4.4 and is used only by the dry run's first pass (§9), never in a proof. Exit codes and prefixes as today: 0 equal, 1 one line per finding, 2 a listing or run that could not be made, or a map the comparer refuses.

### 4.2 The listing (ruling 11)

`py_ids` (`testlist.py:121`) lists every tracked `test_*.py` of the worktree outside any `testdata/` directory (`git ls-files -z -- ':(glob)**/test_*.py' ':(glob,exclude)**/testdata/**'`), not only `gate/**`: today that adds `docs/language/checks/test_semantics.py` (`git ls-files '*test_*.py' | grep -v ^gate/` returns exactly it), loaded by its dotted name `docs.language.checks.test_semantics` (implicit namespace packages; `docs/` holds no `__init__.py`). The module docstring's "every tracked gate/**/test_*.py" says the new scope. `go_ids` is unchanged.

### 4.3 The id map (pure)

```python
GO_MODULES = (("", "github.com/vorsar/cep"), ("gate/proofs", "github.com/vorsar/cep/gate/proofs"))
TEST_FUNC = re.compile(r"(Test|Fuzz|Benchmark|Example)(?![a-z])\w*")   # go test's rule: the letter after the prefix is not lower case

def canonical_id(test_id: str) -> str: ...
    # the id itself when it is "go:<import path>.<Name>" (the import path matching
    # ^github\.com/vorsar/cep(/[A-Za-z0-9._~+-]*[A-Za-z0-9_~+-])*$, Name a name go test runs as a test) or
    # "py:<module>.<Class>.<method>" (three or more dotted identifiers, the last starting "test"); raises
    # Failure("not a test id: <id>") for anything else, as rule 17.1 refuses it in both loaders

@dataclasses.dataclass(frozen=True)
class IdMap:
    renamed: Mapping[str, str]                          # canonical old id -> new id (renames and moves)
    removed: Mapping[str, str]                          # canonical id -> "test" | "inherited-run"
    changed: frozenset[str]                             # every id a changed entry names
    successors: Mapping[str, frozenset[str]]            # a changed id with into -> its successors (ruling 7)
    literals: Mapping[str, tuple[tuple[str, str], ...]] # canonical test id -> (old subtest literal, new) pairs, K3s

def id_map_of(maps: Sequence[tuple[str, rename_map.RenameMap]], before_ids: Collection[str]) -> IdMap: ...
def compare_ids(before: Sequence[str], after: Sequence[str], idmap: IdMap) -> tuple[list[str], list[str]]: ...
```

**`id_map_of`** derives each map's id changes, then composes them in order:
- `go` entry, `object` a top-level name matching `TEST_FUNC`, in package `pkg` (an external test package `p_test` reads as `p`'s import path, as `go test -list` prints it): `go:<pkg>.<object>` → `go:<pkg>.<to>`.
- Go `moves` entry: every `decls` name matching `TEST_FUNC`: `go:<import path of from>.<Name>` → `go:<import path of to>.<Name>`.
- `py` entry on a test module (a `test_*` module, or a proof driver): a class `C` → every before id `py:<module>.C.<m>` → `py:<module>.<to>.<m>`; a method `C.m`, `m` starting `test` → `py:<module>.C.m` → `py:<module>.C.<to>`.
- `files` `.py` pair: every before id under the old dotted module → the same id under the new module.
- Python `moves` (copy, re-point, split): no id changes; a split's `removed` entries are removals. A **test move** (§3.3a): for each class `C` in `decls` that holds tests, every before id `py:<from>.C.<m>` → `py:<to>.C.<m>`.
- `reshapes` (Go): no id changes (a Go id holds no file).
- `removed`: the id, with its `what`.
- `changed`: every id; with `into`, `successors[id] = into`.
- `literals` with `test`: `(from, to)` of the literal's contents, for each id the key names.

**Refusals (exit 2), each `testlist: map <path>: <text>`:** `<old1> and <old2> both map onto <new>`; `<id> is not a test at <before-rev>` (a mapped, removed or changed old id absent before, unless it is a changed id absent before: a successor or a new test); `<id> is renamed and removed`; `<id> is changed and renamed; a body change is its own commit`; `changed <id>: into <s> is not a changed entry of this map` (a successor must be listed itself).

**`compare_ids`** maps every before id through `renamed` (an id absent from it maps to itself), drops the `removed` ids, then for each changed id `x` with successors: drops `x` from the before side unless `x ∈ successors[x]` (a split that keeps the old id), and requires each successor present after. It returns (removed, added) as `diff_ids` does on the rest, with every listed changed id taken out of `added` (a successor or a new test) and out of `removed` (a split's old id). Findings (exit 1): an unmapped `-` or `+` names the id; `testlist: changed <x> is still present; into does not keep it` (old id present after, not among its successors); `testlist: changed <x>: successor <s> is missing`; `testlist: changed <id> is missing` (a listed id with no `into`, absent after: a body change keeps its test).

### 4.4 The (test, subtest) multisets (ruling 10)

**Which tests run.** At both sides: every test of each Go package that holds a `_test.go` file the commit changes (the whole package: `go test -json -count=1 <pkg>` with no `-run`), plus each mapped test's package at the other side; and every Python test module the commit changes, every test module that imports (directly or through other modules) a changed support module or test module, and each mapped module at the other side. This sees a subtest literal held in a helper in another file (`FragmentValidatorCases`, `internal/parser/fragment_test.go:1059`, used by `fragment_fixes_test.go:82`) and a `subTest` loop in a support base. The root package's run takes about a minute.

**Go.** Per package, `go test -json -count=1 <pkg>` with the gate's Go environment, `-timeout` the package's `gate/registry.json` unit timeout; the root module and `gate/proofs` as today's listing. The multiset is every `Test` field of an event whose `Action` is `"run"` (`TestX`, `TestX/sub`, `TestX/sub/deeper`). A test that fails or is skipped at either side → exit 2 `testlist: <id> did not pass at <rev>: <first output line>` (a skip would hide a subtest set).

**Python.** One run per side in the worktree: `python3.15 -I -B -c PY_SUBTEST_PROGRAM <result-file> <dotted module>...`, which loads each module with `unittest.defaultTestLoader.loadTestsFromName`, runs the suite with a result class that records `test.id()` at `startTest` and `subtest.id()` at every `addSubTest` call (CPython calls it for a passing subtest too, with `outcome` None), and writes `{"ran": [...], "failed": [...]}`. A failure or error → exit 2 as for Go. **The Python sub path, defined once** (QA4-5, V4-5): the text after `<test id> ` in `subtest.id()`, verbatim — unittest's `_subDescription()`: `[<msg>]`, `(<k>=<v!r>, …)`, or both joined by one space (`[case a] (n=1)`), or `(<subtest>)` when neither is given. A Python subtest element is `py:<test id>/<sub path>` (split at the first `/`, since a test id holds none); testlist's `lost`/`gained` lines, a plant's `subtest:` assertion and `after` `subtest`, and `failed_at` (§5.5.4) all use these bytes.

**Under the map.** Go rewrites a subtest name before printing it: `mutate.go_rewrite` (`gate/bench/mutate.py:305`) is that function, reused. The before multiset is mapped: the top level through `renamed`; a level equal to `go_rewrite(from)` of a K3s pair of that test, any `#NN` suffix kept, becomes `go_rewrite(to)`. Python subtest ids map their test id prefix the same way, and a K3s pair replaces the `[<msg>]` or `(<k>=<v>)` text it names.

**The verdict.**
- In a rename, move, merge, removal, split or re-anchor commit: the mapped before multiset (minus removed tests' elements) must equal the after multiset; a difference is exit 1, one line per element, `testlist: - <id>/<subtest>` / `testlist: + <id>/<subtest>`.
- In a body-change commit: outside the listed tests, as above. For the listed tests, per **split group** (an id with its successors, a merge's olds with their common successor, a plain changed id alone), the sub-paths below the top level are compared as multisets: before (the group's old tests) against after (its successors or the id itself). A difference is printed, exit 0, `testlist: lost <old id>/<sub path>` / `testlist: gained <new id>/<sub path>`; the ledger requires a plant for each lost element (§5.5.2), since a dropped table case leaves every assertion statement unchanged.

### 4.5 The coarse ids of `gate/timing.json` and `gate/nets.json`

**What a coarse id is.** `gate/timing.json`'s `py` list names a whole module (`gate.runner.tests.test_stop_children`), two classes (`gate.runner.tests.test_clock.RealTimers`, `gate.hooks.tests.test_gitnexus_reindex.Overlap`) and a method; its `go` list (28 entries) names top-level tests, each running its subtests; `gate/nets.json`'s Go nets name a test with or without a `subtest`, its 129 Python nets a method. Each entry selects a set of tests; a split that empties part of it is green in every row (`gate/runner/stress.py:11-13` is red only when the id selects nothing).

**`expand_entries(timing: str, nets: str, ids: Collection[str], subtests: Mapping[str, Collection[str]]) -> dict[str, frozenset[str]]`** (pure) — entry key → the set it selects at one side: `timing:py:<id>` → every listed Python id equal to `<id>` or under `<id>.`; `timing:go:<pkg>.<test>` → `{go:<import path>.<test>}`; `nets:<net id>` → for Go, the test, or with `subtest` the elements under `<test>/<subtest>` (§4.4's multiset); for Python, the method.

**The rule.** For `gate/timing.json`, the after entry that corresponds to a before entry is the one with the mapped id (through `renamed` at module, class or method level). Its after set must equal the before set mapped through the id map — each changed id with successors replaced by **all** its successors, removed ids dropped. Findings (exit 1): `testlist: gate/timing.json <id>: selects <n> tests after, not the <m> mapped from before: - <lost id>` (one line per lost id: `StressHarness` moved out of `test_stop_children` while the file keeps the module id; a split of a timed test keeping its old id while `TestA2` is not timed); `testlist: gate/timing.json <id>: no entry after; its tests lose the stress row`. For `gate/nets.json` only the before side is read (the coordinator re-anchors after the lane, answer 8): every element of a before net's mapped set (a split's old id mapped to its successors) must exist at the after side, `testlist: gate/nets.json <net id>: <id> selects no test after the map`; whether the re-anchor itself is right is the nets proof's (§3.8; §2.8).

### 4.6 Adapter, cost and tests

`compare_revisions(before: str, after: str, maps: Sequence[str], subtests: bool) -> tuple[int, list[str]]`: the listing (`ids_at_revision`), `id_map_of`, `compare_ids`, §4.4's runs in the same `mutate.Worktrees`, then §4.5. The listing costs 4–10 s a side (S1.1c-12 note §4); §4.4 runs whole packages and modules the commit touches. The pure functions are tested on in-memory lists; one adapter test per language on a temporary repository, as `gate/bench/tests/test_testlist.py` does today.

## 5. The test ledger — `gate/bench/testledger.py`, and its sidecar (lane TL)

*A new script on `gate/bench/renameledger.py`'s model: pure checks over parsed inputs, an adapter of `git show`, `git rev-list`, `git diff-tree`; exit 0 all hold, 1 one finding per line, 2 an input it cannot read (sidecar, map, plant file, slice result) or a git, worktree or tool failure. It imports `gate.bench.gorun`, `mutate`, `nets`, `rename_map`, `rename_pybodies` (`reached_helpers` alone, V4-3) and `testlist`; nothing imports it. `renameledger.py` stays unchanged. Every line starts `testledger: `.*

```
python3.15 -I -B <proof-worktree>/gate/bench/testledger.py <base> <head> --through <W1|W2|W3> --astequal <proof-bin> \
    [--rows <sample.json>] [--prove --commits <i>:<j> --out <result.json>]
python3.15 -I -B <proof-worktree>/gate/bench/testledger.py --collect <base> <head> <result.json>... [--rows <sample.json>] [--proof-build <40 hex>]
python3.15 -I -B <proof-worktree>/gate/bench/testledger.py --slice <k>/<N> <base> <head>
python3.15 -I -B <proof-worktree>/gate/bench/testledger.py --render <sidecar> <out.md>
python3.15 -I -B <proof-worktree>/gate/bench/testledger.py --comment-ids <head> [--since <record.md>]
python3.15 -I -B <proof-worktree>/gate/bench/testledger.py --comment-commits <base> <head> --astequal <proof-bin>
```

The commits of a range are indexed `0 … n-1` in `git rev-list --reverse --first-parent <base>..<head>` order. Without `--prove` the ledger runs checks 1–8 on shapes and data (no proof, no plant; the listing of check 8 is the costliest step, 4–10 s a side). `--prove` runs, in addition, every proof of the commits `i … j-1` (§5.4) and writes the slice result (§5.12); the findings are printed as well. `--slice` prints `i:j` for the k-th of N even slices (`i = ⌊(k-1)·n/N⌋`, `j = ⌊k·n/N⌋`). `--comment-ids` runs §5.11 alone. `--rows <sample.json>` (the dry run's mode, §9.1) restricts checks 3 and 8 to the rows the file lists, `{"schema": 1, "rows": {"<row key or commit:<subject>>": {"expect": "pass" | "<expected finding>"}}}` — a key is a sidecar row key or, for a commit with no row (a coordinator's registration, a docs commit, a turn-on), `commit:<its subject>`, and each key names exactly one commit of the range (the one whose map lists the row, or whose subject it is). `--collect … --rows <file>` judges them from the slice results (QA3-3): a `pass` key's commit has no finding; an expected finding is a substring of exactly one finding line of its key's commit, and that commit has no other finding (`dry: <key>: expected "<f>", got <findings>`); a negative row's finding is then not a collect finding, so the collect's exit is the verdict. `--proof-build <sha>` (QA4-3) stands in for the sidecar's `proof_build` and is accepted only while that is `null` (PR 1's acceptance, before PR 1 merges) → else exit 2 `testledger: --proof-build is for a sidecar with no proof_build; the sidecar names <sha12>`; `ledger.yml` never passes it. A `--rows` key that names no commit of `<base>..<head>`, or two, is a collect finding `dry: <key>: names <n> commits of <base>..<head>` (QA4-1). `--comment-commits` runs §5.7 on every commit of the range whose paths are all `.go` files, `.py` files, files whose first line is a Python shebang, or `go.mod` files (QA4-8), prints `testledger: comment-commits: <n> proven, <k> skipped (<subjects of the others>)`, and exits 1 on a finding (QA2-12).

### 5.1 The sidecar — `docs/sprints/s1-1c-13-tests.json`

Written from the classification table in W0 and changed in the same commit as every table edit; the view `docs/sprints/s1-1c-13-tests.md` is rendered from it by `--render` (check 2 is byte equality). Schema:

```json
{"schema": 1,
 "proof_build": null,
 "topics": [{"word": "lifecycle", "why": "the app lifecycle tests of the root package"}],
 "rows": [
  {"kind": "file", "old_path": "…", "new_path": "…", "level": "unit|semantics|scenario", "proof": "none|K4|K4p|K5|merge|split",
   "ids": ["G3-12"], "why": "…", "lane": "G1", "wave": "W2", "pr": 2, "commit_group": "root/rename"},
  {"kind": "test", "old_id": "go:…|null", "new_id": "go:…|py:…|null", "old_file": "…|null", "new_file": "…|null", "level": "…",
   "proof": "none|K3|K3s|K4|K4p|K5|K2-del|merge|changed", "ids": [], "asserts": "…", "coupled": ["<file>:<line>"],
   "rows_before": ["race-stress-root"], "rows_after": ["race-stress-scenario"], "lane": "…", "wave": "…", "pr": 2, "commit_group": "…"},
  {"kind": "subtest", "old": "<test id>/<literal>", "new": "<test id>/<literal>", "where": "<file>:<line>", "ids": [], "lane": "…", "wave": "…", "pr": 2},
  {"kind": "helper", "old": "…", "new": "…", "old_file": "…", "new_file": "…", "proof": "K3|K4|K4p|merge|copy|repoint|split", "callers": 3, "ids": [], "lane": "…", "wave": "…", "pr": 2},
  {"kind": "comment", "where": "<file>:<line>", "ids": ["G7-12"], "fix": "…|delete", "why": "…", "lane": "…", "wave": "…", "pr": 2},
  {"kind": "disposition", "id": "G3-12", "disposition": "fixed by <row key>|rejected: <reason>|forwarded: <sprint>: <reason>|gone: <reason>"}
 ]}
```

- `proof_build`: `null` until PR 1 merges; then the 40-hex commit of PR 1's tip on `main`, set by the coordinator in PR 2's first commit. `--collect` holds every slice to it (§5.12).
- `topics`: a copy of `gate/testtopics.json`'s `topics` (§5.10), checked equal.
- A test row: `new_id: null` with `K2-del` is a removal; `proof: changed` a body change; a split is one `changed` row per successor with the same `old_id` (the set of their `new_id` is the map's `into`); a new test a body change adds has `old_id: null`.
- **v4's schema choices** (§5.1): a split successor's row key is `test:<old_id>><new_id>` (old id, `>`, new id), and a `fixed by` names it so; a row already landed in another pull request carries `"done_in": "#83"` (or `"#84"`) with `pr` and `wave` null, and check 3 reads its map on `<base>`; `file.level` also takes `mixed`, `proof-driver`, `support` and `fixture`; `test.level` also `proof-driver`; `helper.proof` also `K5`; a file whose tests are all removed has `proof: none` and `new_path: null`. `parse_sidecar` refuses `done_in` not `#<digits>` (`row <i>: done_in must be a pull request #<n>`) and `done_in` beside a non-null `pr` or `wave` (`row <i>: a done row has no pr or wave`).
- **A comment row is keyed by its place** (ruling 20): `where` is `<file>:<line>` at the sprint's base; `ids` lists the G7 ids it fixes, or `[]` for a history id beyond the survey's 169. **Row keys** (what a `fixed by` names): `file:<old_path>`, `test:<old_id or new_id when old_id is null>`, `subtest:<old>`, `helper:<old_file>:<old>`, `comment:<where>`.

**`parse_sidecar(text: str) -> Sidecar`** refuses (exit 2), the first failing rule deciding, each `testledger: sidecar: <text>`: not JSON or a duplicate key (`rename_map`'s strict decoder); top level not exactly `schema` 1, `proof_build` (null or 40 lower-case hex), `topics`, `rows`; a row whose `kind` is not one of the six (`row <i>: kind "<k>" unknown`); a row missing a field of its kind or holding another (`row <i>: missing "<f>"` / `row <i>: unknown key "<f>"`); a value of the wrong type (`row <i>: <f> must be <type>`); an enumerated field out of its set (`row <i>: <f> "<v>" is not one of <set>`); two rows with one key (`row <i>: <key> listed twice`); an id not canonical (§4.3, `row <i>: <id> is not a test id`); a test row with both ids null (`row <i>: a test row names an old or a new id`).

### 5.2 Check 1 — the finding ids

The universe is a constant, `FINDING_IDS: Mapping[str, tuple[str, ...]]`, written once in W1 from M4 and the survey's lists, per group: `G3` (258 ids; G3-26, -61, -62 are gone and need a `gone:` disposition), `G4` (234), `G8` (the 122 in tests), `G7` (the 169 in tests), `carried` (the 30 renames S1.1c-7 carries), `forward` (S1.1c-12's 57, 55 live). A T2 test pins each group's count.

Findings: `id <id> missing` (no disposition row) · `id <id> doubled` · `id <id>: not a finding id of this sprint` · `id <id>: disposition "<d>" is not fixed by, rejected:, forwarded: or gone:` · `id <id>: rejected without a reason` · `id <id>: forwarded without a sprint and a reason` · `id <id>: fixed by <key>, which is no row` · `id <id>: fixed by <key>, which does not list it in ids` · `row <key>: <id> has no disposition row`. A comment row with `ids: []` is no finding row and needs no disposition; the G7 ids stay judged as above.

### 5.3 Checks 2 and 3 — the sidecar against its view and against the maps

**Check 2.** The committed view equals `--render`'s output for the committed sidecar: `table: not what --render writes from the sidecar; re-render it`.

**Check 3.** The maps of `<base>..<head>`, with those already on `<base>` (an earlier wave's pull request proved its own), against the sidecar rows of waves at most `--through`:
- **Test ids.** `testlist.id_map_of` over every map gives `renamed`, `removed`, `changed` and `successors`. The sidecar's test rows give the same: `old_id → new_id` with `proof` not `K2-del` or `changed` a rename or move; `new_id: null` with `K2-del` a removal; `proof: changed` a body change, the rows sharing an `old_id` giving its successors. Each must equal: `sidecar <old_id>: → <new_id> has no map` / `map <path>: <old> → <new> is not in the sidecar` / `sidecar <old_id>: removed has no removed entry` / `map <path>: removed <id> is not in the sidecar` / `sidecar <old_id>: changed has no changed entry` / `map <path>: changed <id> is not in the sidecar` / `sidecar <old_id>: successors <set> are not the map's into <set>`.
- **Subtests.** Each subtest row has a K3s `literals` entry whose `test` names the row's test id and whose `from`/`to` are the row's literals: `sidecar subtest <old>: no literals entry` / `map <path>: literals <file>:<line> renames a subtest no row lists`.
- **Files.** Each file row with `new_path ≠ old_path` and proof `K4`/`K4p` is a `files` entry; `K5` a Go `moves` entry carrying its tests; `merge` its tests' rows; `split` a `split` map naming the module: `sidecar file <old_path>: → <new_path> has no map` / `map <path>: files <from> → <to> is not in the sidecar`.
- **Helpers.** Each helper row is a `go`/`py` rename (`K3`), a `files` or Go `moves` entry (`K4`, `K4p`), a `merges` entry (`merge`), a Python `moves` copy (`copy`), a re-point (`repoint`) or a split (`split`): the same two directions of finding.
- Each map's `commit` equals its commit's subject: `map <path>: commit "<c>" is not the subject of <sha12>`.

### 5.4 Check 4 — every commit

Each commit is exactly one kind, decided from its changed paths and its map; anything else is `commit <sha12> "<subject>": not a kind the ledger knows`. Through W1 only commits adding a map are walked (PR 1's tools are code; S1.1c-12's rule). A commit adding two maps: `commit <sha12> "<subject>": adds <n> maps`.

| Kind | Shape (the commit's paths, its map) | `--prove`: each proof at the pinned build, each must exit 0 |
|---|---|---|
| **rename** | one map, group `rename` | Go map: `<proof-bin> -renames <map> <parent> <sha>`; Python map: `renamecheck.py <map> <parent> <sha>`; `testlist.py <parent> <sha> --map <map>` |
| **move** | one map, group `move` (Go K5, or Python copy, re-point or test move) | as rename (the proof dispatches on the group: §2, §3.1) |
| **merge** | one map, group `merge` | as rename |
| **removal** | one map, group `removal` | as rename; each entry's K2-del proof: its plants (§5.5) or its covered form (§5.6) |
| **body change** | one map, group `body change`; paths ⊆ the listed tests' test and support files, a new test module holding only listed ids, the map, the plant files it names, and `gate/registry.json`/`gate/law.json` when the map has integer `edits` | as rename; every entry's plants (§5.5) |
| **split** | one map, group `split` | `renamecheck.py`, `testlist.py --map`; the removed inherited runs' plants (§5.5) |
| **re-anchor** | paths exactly `gate/nets.json` and one `X-<n>.json` whose group is `re-anchor` | `<proof-bin> -renames <map> <parent> <sha>` (Go fields) **and** `renamecheck.py <map> <parent> <sha>` (`py` fields, §3.8) |
| **comment** | no map; every changed `.go` and `.py` file's change is comment- or docstring-only (§5.7); other paths only the sidecar and its view | §5.7 |
| **law** | paths ⊆ `LAW_PATHS`: `gate/registry.json`, `gate/law.json`, `gate/timing.json`, `gate/testtopics.json`, `tools/importcheck/rules.json`, `docs/architecture/ARCHITECTURE.md`, `:(glob)docs/architecture/adr/*.md`, any other `.md` | none, but for `gate/timing.json` (DV-14): a law commit changing it runs `testlist.py <parent> <sha>` (no map, §4.5's rule with an empty id map), and any selection an entry loses is a finding; the LAW Δ is the owner's |
| **row registration** | paths ⊆ `gate/registry.json`, `gate/law.json`, `:(glob).github/workflows/*.yml`, `gate/runner/tests/test_rows_go.py`, `gate/runner/tests/test_rows_py.py`, the drivers the commit's added instruments list in `proofs`, any `.md`; at least one instrument added | pure: each added instrument's `lands_in` is `"S1.1c-13"`; each changed driver is a `proofs[].path` of an added instrument → else `commit <sha12>: <driver> is no proof of an instrument this commit adds`. **Only additions** (DV-7): the registry's and the law's rows and instruments at the commit, with the added ones taken out, equal the parent's, except `race`'s `command` and `expected_scope` (row and instrument) gaining packages and `proofs`' `min_wants` (row and instrument) equal to the drivers its scope lists at the commit → else `commit <sha12>: <file>: a row registration changes <row id>`; `test_rows_go.py` at the commit, with each `SLOWEST_CI_S` entry and `RaceStressBudget` method naming an added row removed and each added row id removed from every list of strings, has the parent's `ast.dump` → else `commit <sha12>: gate/runner/tests/test_rows_go.py: a row registration changes more than its rows' entries`; an added `--repeat` row is `blocking` true → else `commit <sha12>: <row id>: a stress row registered non-blocking`; each workflow equal to `gate/ci/generate.py`'s output at the commit → else `commit <sha12>: <workflow>: not what generate.py writes` (V3-6) |
| **stress wall** (QA2-11) | paths ⊆ `gate/registry.json`, `gate/runner/tests/test_rows_go.py`, `:(glob).github/workflows/*.yml`, any `.md`; no instrument added (the law instrument holds no timeout, V3-7) | pure: `test_rows_go.py`'s `ast.dump` equal but for `SLOWEST_CI_S` values of existing keys; the registry equal but for a `race.py --repeat` row's `--timeout=<m>m` and its `timeout_s` → else `commit <sha12>: a stress-wall commit changes more than walls and stress timeouts`; each workflow equal to `gate/ci/generate.py`'s output at the commit → else `commit <sha12>: <workflow>: not what generate.py writes` (V3-6) |
| **turn-on** (W3s) | paths ⊆ `gate/registry.json`, `gate/law.json`, `gate/proofs/drivers/test_testnames_planted.py`, `gate/proofs/drivers/test_testimports_planted.py`, `gate/bench/tests/test_testledger.py`, any `.md`; the registry and law gain exactly `testnames` and `testimports` | pure: each driver's diff removes the `ROW_SPEC` assignment and its uses and adds only `support.registry_row(ROW)` calls in their place → else `commit <sha12>: <driver>: the turn-on changes more than ROW_SPEC`; `test_testledger.py`'s diff adds only the `TreeNames` class; `testlist.py <parent> <sha>` (no map) whose `+` lines are only `TreeNames`' ids; the registry's and law's rows and instruments, less `testnames` and `testimports`, equal the parent's → else `commit <sha12>: <file>: the turn-on changes <row id>` (QA3-14) |
| **docs** | every path ends `.md`, or is the sidecar beside its view | — |
| **marker** | paths ⊆ `gate/current-sprint`, `gate/sprints.json` | — |

The coordinator's commits by kind (X1, X2 and the walls commit are walked by no ledger run, settlement 16; V4-15): the re-anchors (**re-anchor**); the `test_imports` entries of answer 9 and of the second batch's answer 2, topic additions, timing or registry edits that ride no map (**law**); the scenario package's nightly row after the first move into it (**row registration**: registry, law, `test_racestress_scenario_planted.py`, `test_rows_go.py`, `nightly.yml`, the record); the two rows' turn-on (**turn-on**); the sidecar, view and record (**docs**); the sprint marker (**marker**). A coordinator commit that fits none is split until each part fits one.

A body-change commit that changes a path its shape does not list: `commit <sha12> "<subject>": a body-change commit changes only the tests it lists`.

**The deferral check** (settlement 14; §2.4.8). Under `--prove`, a move commit whose Go proof prints a `rows go:<from>.<N> -> go:<to>.<N>: race-repeat count=<n> tiers=<t> deferred: …` line opens a deferral (`Deferral(to: str, count: int, tiers: tuple[str, ...])`, parsed from that line). The commit right after it on the range (index k+1, read from git whatever the slice) must be a **row-registration** commit that adds a `race.py --repeat=<n'>` row, `<n'>` ≥ `<n>`, tiers ⊇ `<t>`, whose packages are exactly `./<to>` (read from the registry at both commits) → else `commit <sha12> "<subject>": defers race-repeat for <to>, and the next commit <sha12'> "<subject'>" does not register a --repeat row of count at least <n> and tiers <t> over exactly ./<to>`; a deferring commit that is the range's last → `commit <sha12> "<subject>": defers race-repeat for <to>, and no commit follows it in <base>..<head>`. A deferral line at a move whose `to` held a test before is the Go proof's own difference (exit 1), not the ledger's.

### 5.5 Plants — removed tests, body changes and inherited runs (ruling 6, decision 4)

#### 5.5.1 The plant file

Each path a `removed` or `changed` entry's `proof.plants` names is a plant file under `docs/sprints/s1-1c-13-plants/`, added in the same commit:

```json
{"schema": 1,
 "plants": [
  {"id": "G5-7#0", "assertion": "internal/expr/compare_test.go:88",
   "file": "internal/expr/compare.go", "find": "…", "replace": "…",
   "before": {"pkg": "internal/expr", "test": "TestCompareNulls"},
   "after": {"pkg": "internal/expr", "test": "TestCompareNullsOnBothSides"},
   "timeout": "120s"},
  {"id": "G2-3#1", "assertion": "internal/runtime/breakit_test.go:95", "added": true,
   "file": "internal/runtime/breakit_test.go", "find": "\"-test.run=^\" + regexp.QuoteMeta(t.Name()) + \"$\"",
   "replace": "\"-test.run=^TestNoSuchTest$\"",
   "parent_find": "\"-test.run=^TestBkEmitOnUnknownStreamCrashesProcess$\"",
   "after": {"pkg": "internal/runtime", "test": "TestBkEmitOnUnknownStreamCrashesProcess"},
   "timeout": "120s"}
 ]}
```

Keys: `id` (one printable token, unique in the file); `assertion` (`<file>:<line>` of the before-side assertion unit it targets, the after side's for an `added` plant; or `subtest:<test id>/<sub path>` for a lost subtest, §5.5.2); the mutation, `file`+`find`+`replace` or `patch` (mutate's forms, `gate/bench/mutate.py`); `before` and `after`, each `{"pkg", "test"[, "subtest"]}` (Go) or `{"py"[, "subtest"]}` (Python, the sub path of §4.4) — an `after` `subtest` (Go: the case name as `go test -json` escapes it; Python: the sub path's bytes) makes the after red count only when that subtest fails, for a body change that rewrites separate calls into a `t.Run` table, where every case fails at one line (§5.5.4; G3-164's shape); `timeout` (a Go duration, default `120s`); `added` (optional, `true` only), with no `before`; `successor` (optional, a non-added plant on a touched unit only: `<file>:<line>` of the after-side unit the change adds in its place, settlement 18); `parent_find` (optional, an `added` plant's `find` text at the parent, the `replace` the same, only with the `find` form).

`parse_plants(text: str) -> list[Plant]` refuses (exit 2), each `testledger: plant file <path>: <text>`: not JSON or a duplicate key; top level not exactly `schema` 1 and `plants` (a non-empty array); `plant <k>: unknown key "<f>"` / `missing "<f>"`; `plant <k>: the mutation is file, find and replace, or patch` ; `plant <k>: an added plant has no before target` / `plant <k>: before is missing; only an added plant has none`; `plant <k>: parent_find is for an added plant with a find`; `plant <k>: id <id> listed twice`; a target that is neither form (`plant <k>: <side> names a Go test (pkg, test) or a Python id (py)`). The mutation's `file` is any tracked file but a test file (§5.5.3): code, or any non-test data file the test reads, `testdata/` or not (the owner's v4 answer 3; a plant runs only in a scratch worktree).

#### 5.5.2 What a plant must cover: the assertion units

An **assertion call** is, in Go, a call to `Error`, `Errorf`, `Fatal`, `Fatalf`, `Fail` or `FailNow` on a value of type `*testing.T`, `*testing.B`, `*testing.F` or `testing.TB`, or a call to a function or method with a parameter of one of those types (a helper); in Python, `self.assert*(…)`, `self.fail(…)`, a call that passes `self` as an argument, or `self.<m>(…)` where `<m>` resolves in the class's bases (within the module and the support modules it imports) to a method that holds an assertion call, transitively. An **assertion unit** is the statement holding the call together with its **guard**, the headers of every enclosing `if`, `elif`/`else`, `switch`/`case`, `for`/`range`, `select`, `with` (so `with self.subTest(…)`) and `except` clause up to the function body, printed in canonical form (Go: astequal's keys; Python: `ast.dump` of the statement and each header, names rewritten as in a rename's canonical form).

For a `changed` split group (§4.4) with old tests O and after tests N (successors, or the kept id), and the helpers only those tests reach (§3.6's rule):
- **touched**: a unit of O's before bodies (or those helpers') whose canonical text is in none of N's after bodies (or those helpers');
- **added**: a unit of N's after bodies whose canonical text is in none of O's before bodies;
- **lost subtests**: testlist's `lost <old id>/<sub path>` lines for the group (§4.4).

For a `removed` entry (`test` or `inherited-run`): every unit of the removed test's before body is touched (nothing of it survives), and so is every subtest it ran. Go's units come from the Go proof's `touched` and `added` lines (seam 4); Python's the ledger computes (`assertion_units(module_text: str, qualname: str, support: Mapping[str, str]) -> list[Unit]`).

Every `changed` entry carries at least one plant (rule 18.3; settlement 13). The plants must cover: each **touched** unit (a non-added plant whose `assertion` names it); each **kept** unit not before the first change (§2.6.3's cut), when the group's sequence differs (Go: the `computation` line; Python: `statement_sequence` of the group's before and after bodies differs); each **lost subtest**; and each **added** unit no plant names as its `successor` (an `added` plant); less the owner-approved exceptions (§2.6.3). **The definitions are §2.6.3's, one for both languages** (V3-12): an assertion helper must hold an assertion call; a statement's text holds a function literal's body (a nested `def` or `lambda` in Python) as a placeholder, walked in place; every statement kind counts — in Python `break`, `continue`, `raise`, `pass`, `return`, and the `else` clauses of `for`, `while` and `try`, `finally`, and each `match` case pattern as path elements (`for#k:else`, `try#k:finally`, `match#k:case#j`); statements under an assertion `with` (`with self.assertRaises(…):`, `assertRaisesRegex`, `assertWarns`, `assertLogs`, `assertNoLogs`) belong to that unit, whose canonical text is the whole `with` statement, body included (QA2-4), and the body is **also walked into S** under the path element `with#k:body` (the owner's v5 answer 1, V5-1), so a changed or dropped statement in it changes S; a unit's own statement is in S unless it is a bare `self.assert*(…)`/`self.fail(…)` expression whose arguments hold no call (§2.6.3); a `with self.subTest(…)` is a guard header, its body in S; every block header (`if`/`elif`, `for`, `while`, `with`, `try`/`except`, `match`) is an element of S with its text, a unit's guard headers included (the owner's v4 answer 1; `test_python_guard_header_changed_around_a_statement_changes_the_sequence`). Python's S is `statement_sequence(module_text, qualname, support) -> tuple[tuple[str, str], ...]` (path, `ast.dump` with names rewritten as for units), and its cut, kept pairing and test-with-no-unit rule are §2.6.3's. A group with nothing to cover still needs its one plant, on any kept unit. So `got = f(x)` → `got = g(x)` ahead of an unchanged `self.assertEqual(got, want)` makes that kept unit need its own plant, red at its line before and after. **Python check helpers** (the plant inventory): a call to a pinned **check helper** — a function that raises an exception the tests treat as a check failure when its condition is false — is an assertion unit, though it takes no `self` and calls no `self.assert*`; its red is that exception raised at the unit's line (§5.5.4). The pinned list is `testledger.CHECK_HELPERS = (("gate.wait.until", "gate.wait.WaitTimeout"), ("gate.wait.get", "gate.wait.WaitTimeout"))` (`gate/wait.py:15`, `:25`, `:47`), each matched by the callee's resolved name (`wait.until`, `from gate.wait import until`); a helper added to the list is a law-reviewed change of `testledger.py`, pinned by `test_check_helpers_are_the_pinned_list`. So `gate/bench/tests/test_gorun.py`'s `SecondInterruptInTheGrace` (`:282`), whose checks are `wait.until` calls, has units.

#### 5.5.3 The findings

For each `changed` entry, and each `removed` entry whose proof is `plants` (a `covered` entry is §5.6's alone; DV-11), prefix `changed <id>: ` / `removed <id>: `:
- `touched assertion <file>:<line> has no plant` — a touched unit no non-added plant names;
- `kept assertion <file>:<line> has no plant; the change alters <n> statements that are not assertions` — a kept unit, when the statement sequence differs;
- `lost subtest <id>/<path> has no plant` — likewise for a lost subtest;
- `added assertion <file>:<line> has no plant` — an added unit no `added` plant names and no plant names as its successor;
- `plant <pid>: <assertion> is not an assertion unit of this change` — a non-added plant on a unit that is neither touched nor kept;
- `plant <pid>: successor <file>:<line> is not an assertion the change adds` — `successor` only on a touched unit's plant, naming an added unit (settlement 18);
- `plant <pid>: added, but <file>:<line> is not an assertion the change adds` — `added` only for a unit absent before and present after;
- `plant <pid>: before <target> is not <old ids>` / `plant <pid>: after <target> is not <after ids>` — targets are the group's ids: `before` one of O, `after` one of N; for a `removed` entry, `before` the removed id and `after` a test present at the commit, not removed, of the removed test's package directory (Go) or of a test module in its directory (Python) → else `plant <pid>: after <target> is not a test of <dir>` (DV-12);
- `plant <pid>: successor <file>:<line> is not an assertion the change adds` also when `successor` is on an `added` plant or on a kept unit's plant (QA3-16);
- `plant <pid>: the same mutation as plant <pid'> covers another assertion` — two distinct plants of one commit whose mutated files are equal **canonically** (Go: the mutated file's `gofmt` output with comments stripped; Python: `ast.dump` of the mutated module; V3-3, QA3-12), keyed on (mutation, after line): one mutation may cover several before units only when they share one successor or kept twin after; inherited runs of one method share theirs;
- `plant <pid>: <file> is a test file; a plant mutates the code a test checks` (exit 2) — the mutation's file is a `_test.go` file, a `test_*.py` module or a support module, unless the plant is `added` and its `assertion` lies in that file (the self-run check's shape); any other tracked file — production code, a file under `testdata/`, or any non-test data file the test reads (`gate/registry.json`, a fixture JSON) — may be mutated (the owner's v4 answer 3);
- `exception <file>:<line> is not a kept or touched unit without a plant` and the two record findings of §2.6.3, on a `changed` or a `removed` entry;
- `plant file <path> does not exist at <sha12>`;
- (exit 2) `proof line "<line>" does not parse` — a Go proof line that starts `astequal: touched `, `astequal: added `, `astequal: kept ` or `astequal: computation `, or starts `astequal: rows ` and holds ` deferred: `, that the parser cannot read (matched at the line's start, QA3-18, so a subtest literal holding "kept" is not one; QA2-7);
- the run findings of §5.5.4.

#### 5.5.4 The runner

```python
@dataclasses.dataclass(frozen=True)
class PlantRun:
    plant: str           # the plant's id
    rev: str             # 40 hex
    target: str          # nets.target_name's form
    control: str         # mutate outcome
    outcome: str         # mutate outcome, "" when the control is not green
    word: str            # nets.judge's word
    at: tuple[str, ...]  # the failure places failed_at read, "<file>:<line>" (§5.12's results[].plants[].at)

def run_plants(plants: Sequence[Plant], parent: str, sha: str, trees: mutate.Worktrees, scratch: str) -> list[PlantRun]: ...
```

Each plant becomes a `mutate.Entry` through `mutate.entry(spec, plant.timeout, expect=True)`: `spec` holds the mutation, `old_test`/`old_subtest`/`old_py` from `before`, `new_…` from `after`, `pkg` from the Go target, `old_rev` the parent, `new_rev` the commit, so the mutation must occur exactly once at both revisions (mutate's own refusal otherwise, a finding `plant <pid>: <mutate's message>`). An `added` plant's entry has `old_rev` = `new_rev` = the commit; with `parent_find`, a second entry plants `parent_find` → `replace` at the parent on the entry's old id. Go entries pass `mutate.check_compiled` first. Then, per (revision, target), as `gate/bench/nets.py`'s `judge_all` does: the **control**, `mutate.run_side(e, side, mutate.run_args(), scratch, trees, rev, (), raw=True)`, and, when it is green, the **plant**, `mutate.run_side(…, rev, changes, raw=True)`; the word is `nets.judge(control, plant, expect)` with `expect` `"caught"` for the parent's `before` run and the commit's `after` run, and `"passes"` for an added plant's parent run.

Findings: `plant <pid>: <nets.control_reason(target, control, timeout)> at <rev12>` (a control not green: red anyway proves nothing); `plant <pid> is not caught by <target> at <rev12>`; `plant <pid>: added, but caught by <target> at <parent12>; the assertion is not new`. An added plant without `parent_find` whose mutation does not occur at the parent is judged at the commit alone, the static rule of §5.5.3 standing for its newness.

**Attribution** (settlement 20; QA3-1, QA3-12, V3-14, QA3-22; QA4-4, QA4-14, V4-4). **The raw events** (QA5-1; the owner's v5 answer 3). Today `mutate._go` runs `go test -json -count=1 -v -run …` (`gate/bench/mutate.py:907`), and `run_go` hands back `shown(result)` (`:902`, `:744-757`), plain text without `Action`, `Test` or `OutputType`; under `-v` go1.27.4 writes no `OutputType: "error"` event at all (QA5's probe on mutate's exact argv: 0 with `-v`, 2 without). So lane TL changes `gate/bench/mutate.py` (it owns the file for this change, §6.7), red first: `run_side`/`run_go` take a keyword `raw: bool = False`; with `raw=True` only, `_go` runs `go test -json` WITHOUT `-v` (go1.27.4 still writes every `run` action and the `=== RUN` frames, which `runs`, `ran` and `judge_go` read) and the returned result's `stdout` is that run's stdout unchanged (Python runs are unchanged either way). With `raw=False`, the default every existing caller keeps, `_go` still passes `-v` and the result is today's `shown` output byte for byte (the owner, 2026-12-05: only the new raw path drops `-v`, so the CRITICAL blast radius of `run_side` — 2 direct callers; `main`, `batch`, `single`, `expect` and `repeat` — stays unchanged). Cases, each red first, in the existing modules (N3; `test_mutate.py` was split on `main`, and a new module would move `pytests-bench`'s floor): `gate/bench/tests/test_mutate_runs.py` (beside its argv pin, `:122`), and `test_mutate_subtests.py` (`:97`) where the probe's argv is pinned: `test_a_raw_go_run_has_no_v_and_keeps_its_run_events`, `test_run_side_raw_returns_the_json_events`, and `test_a_default_go_run_keeps_v_and_its_shown_output` (the existing paths unchanged). TL runs `impact` on `_go`, `run_go` and `run_side` before the edit; the coordinator re-runs the nightly `nets` job on the branch after it. `run_plants` calls `run_side(…, raw=True)` and passes `failed_at` the stream that holds the failures (N4): for Go the raw stdout (the `-json` events); for Python the run's **stderr**, where pyshim's `TextTestRunner(stream=sys.stderr)` (`gate/runner/pyshim.py:96`) writes the `FAIL:`/`ERROR:` blocks, as `judge_py` reads it; `failed_at`'s docstring names the stream.

`failed_at(language: str, output: str, worktree: str) -> Failures` (pure) reads the run's **raw** output (Go: the run's stdout, the `-json` events, one JSON object a line; Python: the run's stderr, N4), `Failures(lines: frozenset[tuple[str, int]], subtests: frozenset[str], examples: frozenset[str], panicked: bool)`. **Go**, read from the `-json` events as go1.27.4 writes them (captured, not hand-written: `gate/bench/tests/testdata/testledger/gojson/*.jsonl`, each from **mutate's exact argv** after the change, `go test -json -count=1 -run <pattern> -timeout <t> ./<pkg>` with `_go_env`, on probe packages — a failing table case, a `t.Logf` beside a `t.Errorf`, a multi-line message holding a child's failure, a failing Example, a panic): a failure line is an `Action: "output"` event with `OutputType: "error"` whose `Output` matches `^\s+(\S+\.go):(\d+): ` (`t.Error`'s form); `lines` holds each such (file base name, line), and, for a child process's failure printed inside the parent's message, each match of the same pattern in that event's `OutputType: "error-continue"` events; a `t.Logf` line (no `OutputType`), a frame line and a panic's stack line (`\t/abs/x_test.go:95 +0x1d`) never count. A **Test fails** when it has an `Action: "fail"` event and an error event of that same `Test` (a `fail` event carries no `Output`); `subtests` holds every failing `Test` below the top level (`TestX/sub`, `TestX/sub/deeper`), so a failure is the subtest's own. `examples` holds every Example with an `Action: "fail"` event and output events of that `Test` reading exactly `got:` then `want:`, and no panic. **Python**, every (repo path, line) of a `File "<path>", line <n>` frame inside a `FAIL:` block, the worktree prefix stripped from `<path>` (an `ERROR:` block does not count, except that a check helper's unit, above, is caught by an `ERROR:` block whose exception is that helper's pinned class, `gate.wait.WaitTimeout`, with a frame at the unit's line — never by any other error), and in `subtests` every subtest a `FAIL:` block's header names: the header is `FAIL: <method> (<test id>) <sub path>`, its sub path read in §4.4's form. **A Python plant must fail exactly one unittest failure** (QA5-3): `mutate.judge_py` (`mutate.py:760-772`) is red only when pyshim reports `failed: 1 failures, 0 errors` and unittest ran 1 test, so a plant that fails two subtests, or a failure beside an error, is `invalid`; a table-case or lost-subtest plant must break exactly one case. **A check helper's plant is judged directly** (QA5-3): a `WaitTimeout` is a unittest error, which `judge_py` and `nets._PLANT` (`nets.py:239-244`) read as `invalid`, never `caught`; so for a plant whose `assertion` is a check-helper unit, `run_plants` judges the plant run itself: caught when the exit is 1, pyshim reports `failed: 0 failures, 1 errors`, unittest ran 1 test, and the one `ERROR:` block's exception is the helper's pinned class with a frame at the unit's line; any other shape is `plant <pid> is not caught by <target> at <rev12>` or the attribution finding. Cases (TL, through `run_plants` on a real pyshim run): `test_wait_until_plant_caught_by_its_wait_timeout_on_a_real_run_passes` (0) and `test_wait_until_plant_raising_value_error_is_named` (1). The `before` run of a non-added plant is **caught** only when its `assertion`'s line (or a line inside one of the unit's printed report spans) is in `lines`; for a lost subtest (`assertion: "subtest:<test id>/<sub path>"`) only when `<test>/<sub path>` is in `subtests`. With an `after` `subtest` (a table's case), the after run counts only when `<after test>/<subtest>` is in `subtests` and its failure line is the target line (G3-164's 23 plants, run-verified). The `after` run only when the successor's line, a same-text kept unit's line no other plant claims, or — with neither — any assertion line of the after target is in `lines`. An `added` plant's commit run at its own `assertion`; for a self-run test's `added` plant (its assertion in the parent, the failure reached through a child), the parent's own line must be in `lines` too (V3-14). A test with no assertion unit (§2.6.3, the ` (whole test)` mark) is caught when that test fails, a panic included; an Example's unit (the ` (example output)` mark) only when the Example is in `examples`, never by a panic. Else `plant <pid>: <target> at <rev12> failed, but not at <file>:<line> (it failed at <lines>, or by a panic or an error)`.

**The limit, stated** (QA2-2, V3-3): with `t.Errorf`-style tests a broad mutation fails at every line, so attribution cannot tell a targeted plant from a broad one; one mutation per assertion narrows it, and **plant specificity is a review item**: the record holds a line per body-change commit, `| <map> | plants reviewed for specificity: <reviewer> |`, and the break-it names it as a check.

**The parent run of an `added` plant** (settlement 18): for each old test of the plant's group (O) present at the parent, the plant is applied there with `find` when it occurs exactly once in `file` at the parent, else with `parent_find` when the plant has it and it occurs exactly once, else the finding `plant <pid>: added, but neither find nor parent_find occurs once in <file> at <parent12>`; each such run must pass (`expect` `"passes"`), else `plant <pid>: added, but caught by <target> at <parent12>; the assertion is not new`. A group with no old test at the parent (a new test) has no parent run; the static rule of §5.5.3 stands for its newness.

### 5.6 The covered form of a removal (ruling 16)

**Go:** `<proof-bin> -covered <map> <parent> <sha>` (§2.7: before against after, twice per side, an unstable side refused), exit 0. The ledger defines nothing else.

**Python** (`{"covered": "unchanged"}` on a `py:` entry): the production modules are every tracked `gate/**.py` that is not a `test_*.py` module, a support module, or under a `tests/` or `testdata/` directory. In each side's worktree, **twice**: `python3.15 -I -B -c PY_COVERED_PROGRAM <result> <module>…` runs the test modules that held the removed ids at the parent (at the commit, the same modules, or their mapped names) under `trace.Trace(count=True, trace=False)` and writes the sorted executed `(path, line)` pairs of the production modules. The two runs of a side must be equal → else `removed <id>: the covered set differs between two runs at <rev12> (<n> lines); the covered form cannot prove this removal; use plants`. Then before = after → else one line per difference, `removed <id>: the covered set changes: -<file>:<line>` (lost first) / `+<file>:<line>`.

### 5.7 Check 5 — comment commits change only comments and docstrings (ruling 9)

**Python** (`comment_only_py(before: str, after: str) -> str`, "" when it holds): `ast.dump(tree, include_attributes=False)` of both sides equal after `renamecheck._remove_docstrings`, unless the module reads docstrings (`renamecheck._reads_docstrings`: then they are code); and `renamecheck._directive_comments` equal as ordered lists (the shebang, the coding line, `noqa`, `type:`, `pragma`, `fmt:`, `isort:`, `ruff:`, `mypy:`, `pyright:`, and every suppression pattern of `gate/runner/suppressions.py`'s `PREFILTER` but `line `).

**Go**: each changed `.go` file through `<proof-bin> <parent> <sha> <file>` (the plain mode), which compares with comments stripped, holds per file the ordered list of directive comments of §2.9 equal (the one definition; V3-12, QA3-17), and keeps an Example function's `// Output:` and `// Unordered output:` comment groups as code (`canon.go`'s `exampleOutputs` keeps them today; §8 H5 pins it with a test). Its exit 1 or 2 is a finding with the proof's first line.

Findings: `commit <sha12>: <file>: not a comment-only change: <first differing statement or the proof's line>` / `commit <sha12>: <file>: a directive comment changed`. A comment commit holding any path other than `.go`, `.py`, the sidecar and its view is not this kind.

### 5.8 Check 6 — no selector left stale (the test-id leftover check)

*A string that spells a test id selects that test at run time: `internal/runtime/breakit_test.go:89` re-runs itself with `"-test.run=^TestBkEmitOnUnknownStreamCrashesProcess$"`. S1.1c-12's leftover scan reads Python strings for Python objects only (`gate/bench/rename_scan.py:1-5`), so `gate/bench/tests/test_nets.py:34` and `:106`, which spell the Go test `TestBreakitActivateRacesRemove`, are outside it.*

**The spellings** (`testlist.selector_spellings(old: str, new: Collection[str], before_ids: Collection[str], after_ids: Collection[str]) -> list[Spelling]`, pure; `after_ids` decides whether a module or class is emptied; `Spelling(text: str, kind: str, near: str | None)`; `new` empty for a removal), for every id a commit renames, moves or removes, **and every changed id absent after** (a split's old id; its successors are the new spellings):
- Go `go:<path>.<Name>`, renamed or gone: `Name` as a whole word (no `[A-Za-z0-9_]` either side). When another package has a test of the same `Name` at the before side, the spelling carries `near` = the package's repo directory, and a hit counts only in a file that also spells that directory (`./<dir>`, `<dir>`, or the import path).
- Go, moved (package changes, name kept): `Name` with `near` = the old directory, a hit counting only where the same JSON object or array, or else the same physical line, also spells the old directory (`gate/baseline/regen.py:248`'s form, `gate/timing.json`'s and `gate/nets.json`'s `{"pkg", "test"}` objects, a registry `command` array).
- Go subtest (K3s): `<Name>/<go_rewrite(old literal)>`, and in `gate/nets.json` a net with `test: <Name>` and a `subtest` whose first level is the old literal.
- Python `py:<M>.<C>.<m>`: the coarsest name the commit **empties** is spelled (the nets re-anchor plan's G2-42, G2-44, G2-47: a module or class that keeps other tests keeps its name, and a net naming one of those tests is no stale selector). If `M` moves or is renamed whole — no id at the after side starts `<M>.` — `M` as a dotted token (not preceded by `[\w.]`, not followed by `\w`) and its path (`/` for `.`, plus `.py`); else if `<M>.<C>` is emptied the same way (the class moved or renamed whole), `<M>.<C>` as a dotted token; else (`M` or `C` keeps other tests, or `m` changes or goes) `<M>.<C>.<m>` as a dotted token, and `m` alone as a whole word when no other Python test at the before side has the method name `m`. A coarse id that names a module losing some of its tests (`gate/timing.json`'s module ids) is §4.5's, not this check's.
- Go `reshapes`: each deleted `from` path, as its repo path and its base name (`near` its directory).
- Python test move (§3.3a): for each moved or copied name `X`, `<from>.<X>` as a dotted token (a `mock.patch("<from>.<X>")` string would hit `<from>`'s copy or nothing; none exists in the tracked test modules today, V5-10).

**Where.** Every tracked file at the commit's after side that is not in the history set (§5.9), whole contents (code, strings, comments, JSON, YAML, Makefile, Markdown), except the commit's own map, its plant files, the sidecar and its view.

**The verdict.** Each hit is a finding unless the commit's map lists it as a `kept` entry (S1.1c-12's §1.2 form `{file, line, index, text}`), or the file is in the annotated set (§5.9) and the hit's paragraph holds an annotation naming a new spelling (or `removed`): `<file>:<line>: <spelling> selects the old test <old id>; rename it, keep it with a kept entry, or annotate it`. Hits in `gate/nets.json` are deferred (answer 8): they must be gone at the next re-anchor commit and at `<head>`: `gate/nets.json:<line>: <spelling> still selects <old id> after the re-anchor <sha12>`. A sharded run reads the whole range for this (§5.12).

**What runs another test by id today** (`git grep` at the sprint's base): `gate/proofs/drivers/test_pyfloor.py:16` (`MODULE = "gate.toolchain.tests.test_install"`, in the shim's argv at `:54`); `gate/canary/pin_tests.json` (four ids under `gate.toolchain.tests.test_manifest` and `test_toolchain_lines`); `gate/timing.json`'s four `py` ids (`gate/runner/stress.py:159`) and 28 `go` entries; `gate/nets.json`'s 129 `py` ids and 151 Go nets (`gate/bench/mutate.py`); fixture strings spelling real ids in the canary's tests (`gate/canary/tests/test_commands.py:20-21`, `test_f1b_pin_tests.py:11-12`, `test_breakit_s11c4.py:10`, `test_breakit2_s11c4.py:11`, `test_fix_s11c4.py:20`, `test_sort.py:13`, `test_summary.py:104`, `:120`) and `gate/bench/tests/test_nets.py:34`, `:106`; Go: `internal/runtime/breakit_test.go:89`, `gate/baseline/regen.py:248` (`-run ^TestBaseline$ ./internal/playback`), the registry's `gotest.py -run` rows. Each is a hit when its test is renamed, moved, removed or split away.

### 5.9 Check 7 — the history set, the annotated set, and `checked` (ruling 5)

**The history set** (D10; approved at G1), a constant `HISTORY` of git pathspecs:

```
:(glob)docs/sprints/s[0-9]*.md        every sprint's plan check, design notes, record and table
:(glob)docs/sprints/s[0-9]*.json      every sprint's sidecar
:(glob)docs/sprints/s[0-9]*/**        plant batches and rename maps
docs/sprints/history.md
docs/sprints/decisions.md             recorded decisions, annotated, never rewritten (ground rule 4)
:(glob)docs/reviews/**
```

Every other tracked file is **live**. **The annotated set**: `:(glob)docs/architecture/adr/*.md`, `:(glob)docs/architecture/review/*.md`; an annotation is the text `*(annotated YYYY-MM-DD:` in the same paragraph as the old name, naming the new spelling or `removed`.

**The narrowed `checked`, schema 2 only.** A schema-2 map's `checked` path must be in the history set: §1.3's rule 11, amended for schema 2 (§1.3 writes it; message `checked[<i>]: <p> is live; fix the leftover or keep it`). A schema-1 map keeps S1.1c-12's rule (any `.md`, `rename_map.py:837`), so the 77 live `checked` entries of S1.1c-12's committed maps still load and `TestRenameMapCommittedMapsLoad` (`rmap_test.go:205`) and `test_committed_maps_load` (`test_renamecheck.py:155`) stay green. TP's fixture commit adds `invalid/checked-live-doc.json` (schema 2, `checked` `["docs/development/testing.md"]` → `checked[0]: docs/development/testing.md is live; fix the leftover or keep it`) and `valid/v1-checked-live-doc-still-loads.json` (schema 1, the same `checked`). `test_the_history_set_is_the_approved_list` asserts `testledger.HISTORY` equals the list above and `rename_map`'s schema-2 patterns equal it.

### 5.10 Check 8 — the table against the tree, and the naming rule (D13, ruling 18)

Pure functions over the sidecar, the tracked list at `<head>`, the listing and the topics:
- **Every test file has a row, where it says.** The tracked `*_test.go`, `test_*.py`, `support.py` and `support_<topic>.py` files at `<head>` outside any `testdata/` equal the file rows' `new_path` (waves at most `--through`; later waves' files at their `old_path`): `tree <path>: no file row` / `row file:<old_path>: <new_path> is not in the tree`.
- **Every test id at the head is the table's.** testlist's listing at `<head>` (§4.2's scope, `docs/language/checks/test_semantics.py` included) equals the listing at `<base>` mapped through the sidecar's test rows: `tree <id>: not the table's new id` / `row test:<key>: <new_id> is not a test at <head>`.
- **Every file is named for a production file or a listed topic** (`name_faults(tracked: Sequence[str], topics: Collection[str], registry_rows: Collection[str]) -> list[str]`): `X_test.go` needs `X.go` in its directory, or `X` (for `X_<word>_test.go`, `X`) in the topics, or `helpers_test.go`, `<topic>_helpers_test.go` with `<topic>` listed, `main_test.go` (goleak's `TestMain`), `doc_test.go`: `name <path>: <X> names no file of its directory and no listed topic`. `test_X.py` in `<pkg>/tests/` needs `<pkg>/X.py`, `<pkg>/X/`, or `X` in the topics; a proof driver `test_<row>_*.py` needs `<row>` to be a registry row id: `name <path>: <X> names no module of <pkg> and no listed topic`. **The owner's five more forms** ([G1 questions answer 6](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch)): Python `test_<module>_<words>.py` (`<module>` a module of `<pkg>`), `test_<sub>_<mod>[_<words>].py` (`<pkg>/<sub>/<mod>.py`), `test_support[_<topic>].py` (the tests of `support[_<topic>].py`), a driver named for its registry row; Go `helpers_internal_test.go` and `example_test.go`. **The loose reading** (the owner): a test file name starts with a module name (Go: a file of its directory) or a listed topic, and any further words after it are free — checked only for history ids by the `testnames` row, as Go's `X_<word>_test.go` already works; no listed topic is required after the module. The word index holds **123 topics** (`gate/testtopics.json`; `testimports` dropped, since its module names it), complete and minimal under this reading.
- **The topics are live** (ruling 18). The topics live in `gate/testtopics.json`, `{"schema": 1, "topics": [{"word": "<snake_case>", "why": "<one line>"}]}`, built in W1 by the coordinator's pick from the table's word index of 123 topics ([G1 questions answer 6](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch); `testimports` dropped) and pinned by `gate/runner/tests/test_testnames_schema.py` (class `TopicsFile`, and a `Faults` class); changed afterwards by the coordinator (a **law** path, §5.4). TL's `name_faults` reads it and builds the name forms above. During the sprint the sidecar's `topics` must equal it: `sidecar topics: not gate/testtopics.json's at <head>`.

Through PR 1–3 the check judges the rows of waves at most `--through`. At W3s, red first, the turn-on commit adds `gate/bench/tests/test_testledger.py::TreeNames`, which outlives the sprint: `test_every_test_file_is_named_for_a_module_or_a_listed_topic` (reads `gate/testtopics.json`, never the sidecar) and `test_every_topic_names_a_tracked_test_file` (each word names at least one tracked test file — the one thing `test_testnames_schema.py`'s pin cannot check, since it reads the file alone; the pin stays and holds the schema, the word form and no word twice).

### 5.11 Report — history ids left in test comments (`--comment-ids`; rulings 9 and 20)

Report-only (W0 answer 3: a scan at the combine lists any left). Reads every comment and docstring of the tracked test files and support modules at `<head>` (Go `//` and `/* */` comments by `go/scanner`'s rules as the plain mode reads them; Python `tokenize` `COMMENT` tokens and docstrings) and prints `<file>:<line>: <id kind>: <text>` per match of: sprint ids (`\bS\d+(?:\.\d+)+[a-z]?(?:-\d+)?\b`, and the token forms of `gate/testnames.json`'s `sprint id` rule), review and fix-round words (`\bbreak[- ]?its?\b`, `\bfix[- ]rounds?\b`, `\bretro\b`), decision ids (`\bD\d+\b`), finding ids (`\b(?:G\d+[a-z]?|RA|RQ|DA|DQ|NR|WA|BA|PR\d+Q)-\d+\b`, `\b(?:QB|QA|BK|PQ|PA|CV)\d+\b`), wave and lane ids (`\bW\d[a-z]?\b`, `\blane [A-Z]\d?\b`), and owner dates (`\b20\d\d-\d\d-\d\d\b`).

**Skipped, as data that stays:** on a Go comment holding a `//nolint` directive (`suppressions.HONOURED`), the value of each metadata field of the suppression grammar (`suppressions.KEYS`: `reason=`, `ref=`, `sprint=`, `expiry=`, `issue=`), which `gate/runner/suppressions.py`'s `METADATA` requires (29 lines in test files, e.g. `internal/runtime/breakit_test.go:80`); and every Python comment holding `# noqa` (`suppressions.NOQA`) or `# fmt: skip` (`suppressions.SKIPS`). The lane briefs say the same.

**The baseline.** The record keeps the reviewed non-hits in a table under the heading `## Reviewed history-id hits`, one row `| <file> | <line text> | <reason> |`. `--comment-ids <head> --since <record.md>` prints only hits whose (file, line text) is not in it, keyed by text so a moved line stays reviewed. Exit 0 with the count line `testledger: <n> history ids in test comments, <r> reviewed before (report only)`. A hit the reviewer confirms is a comment row of the sidecar (keyed `comment:<file>:<line>`, `ids` `[]` beyond the 169), fixed in a comment commit.

### 5.12 The every-commit proof in slices, and the collect (ruling 15)

**A slice.** `--prove --commits i:j --out <result.json>` proves commits `i … j-1` of the range; checks that span commits (§3.8's pairs over every map before the commit, §5.8's deferred `gate/nets.json` hits, check 3's maps on the base, §5.4's deferral check on the commit after a slice's last) read the whole range, whatever the slice. It writes:

```json
{"schema": 1, "base": "<40 hex>", "head": "<40 hex>", "commits": "<i>:<j>", "n": 123,
 "proof_bin_revision": "<40 hex>", "proof_bin_modified": false, "tools_revision": "<40 hex>", "tools_clean": true,
 "results": [{"index": 17, "sha": "<40 hex>", "kind": "move",
              "proofs": [{"argv": ["…"], "exit": 0}],
              "plants": [{"plant": "G5-7#0", "rev": "<40 hex>", "target": "…", "control": "green", "outcome": "red", "word": "caught", "at": ["compare_test.go:88"]}],
              "findings": []}]}
```

`results[].plants` (QA3-7) holds every plant run; the collect requires, for each plant a body-change, removal or split commit's map names, its before (or, for an `added` plant, its parent and commit) and after runs, and re-derives each commit's kind from its paths and map (pure, `commit_kind`) rather than trusting the slice's `kind`: `collect: commit <k> (<kind>): plant <pid> has no <before|after|parent> run`.

`proof_bin_revision` and `proof_bin_modified` come from `go version -m <proof-bin>` (its `build	vcs.revision=` and `build	vcs.modified=` lines; a binary without them is exit 2, `the proof binary carries no vcs.revision; build it from the pinned worktree`); `tools_revision` from `git -C <proof-worktree> rev-parse HEAD`, `tools_clean` from an empty `git -C <proof-worktree> status --porcelain`. The slice exits 1 when any commit has a finding.

**The collect.** `--collect <base> <head> <result.json>…` reads every slice (an unreadable one is exit 2) and the sidecar's `proof_build` at `<head>`. Findings (exit 1): `collect: commits <a>:<b> are in no slice` · `collect: commit <k> is in two slices` · `collect: <file> is for base <x>, not <base>` · `collect: <file> is for head <x>, not <head>` · `collect: <file>: n <m>, not the range's <n>` · `collect: <file>: commit <k> is <sha12>, not <sha12 at k>` · `collect: <file> proved with <rev12>, not the pinned build <proof_build12>` (either revision) · `collect: <file>: the proof build was modified` · `collect: <file>: the proof tools' tree was not clean` · `collect: the sidecar has no proof_build` · `collect: commit <k> (<kind>): <proof> did not run` (each result's `proofs` argv against §5.4's third column for its `kind`: a body change without its plant runs, a move without `testlist.py --map`, QA2-8) · and every slice's findings, as written. Exit 0 when the slices tile `0:n` exactly, at one base and head, all at the pinned build, with no finding.

**The CI job** (the coordinator's: `gate/ci/generate.py` and the workflow it writes, held by `ci-fresh`). A generated `.github/workflows/ledger.yml`, `workflow_dispatch` with inputs `base`, `head` and an optional `rows` (QA4-1; the text of a `--rows` file, empty by default): jobs `ledger-1` … `ledger-8`, each checking out `head` with full history, building the proof at the sidecar's `proof_build` in a worktree (`go build -o <bin> ./tools/astequal` there), writing a non-empty `rows` to a file passed as `--rows` to the slice, running `--slice k/8` then `--prove --commits <i:j> --out ledger-k.json`, and uploading the result whatever the slice's exit (`if: ${{ !cancelled() }}` on the upload step); then `ledger-collect`, needing all eight and running `if: ${{ !cancelled() }}` (a slice exits 1 on any finding, a dry-run negative's included), downloading them and running `--collect`, with `--rows` when `rows` is given. **Its exit is the verdict**: the every-commit proof of exit criterion 4; the record holds its run id per pull request. **Each of PR 2–4 also records** (QA2-11, QA2-18): one full nightly run on its branch after its last move, its run id and each `race-stress-*` row's wall, before merge; a destination row's `SLOWEST_CI_S` entry is re-measured from that run in a **stress-wall** commit (§5.4) when its wall grew; and the nightly `nets` job's run id (exit criterion 8). It lands in the coordinator's commit before PR 2's first proof run; the dry run (§9) measures one slice's wall.

### 5.13 Functions (`gate/bench/testledger.py`)

```python
SIDECAR = "docs/sprints/s1-1c-13-tests.json"
TABLE = "docs/sprints/s1-1c-13-tests.md"
TOPICS = "gate/testtopics.json"
MAPS = "docs/sprints/s1-1c-13-renames/"
PLANTS = "docs/sprints/s1-1c-13-plants/"
HISTORY: tuple[str, ...]                     # §5.9, git pathspecs
CHECK_HELPERS: tuple[tuple[str, str], ...]   # §5.5.2: (resolved callee, exception class), pinned
ANNOTATED: tuple[str, ...]                   # §5.9
LAW_PATHS: tuple[str, ...]                   # §5.4
FINDING_IDS: Mapping[str, tuple[str, ...]]   # §5.2

def parse_sidecar(text: str) -> Sidecar: ...                                   # §5.1, raises Unreadable
def parse_plants(path: str, text: str) -> list[Plant]: ...                      # §5.5.1, raises Unreadable
def parse_topics(text: str) -> tuple[str, ...]: ...                             # §5.10, raises Unreadable
def render(sidecar: Sidecar) -> str: ...
def check_ids(sidecar: Sidecar) -> list[str]: ...                              # §5.2
def check_view(sidecar: Sidecar, view: str) -> list[str]: ...                  # §5.3 check 2
def check_maps(sidecar: Sidecar, maps: Mapping[str, rename_map.RenameMap], added: Mapping[str, tuple[str, str]],
               on_base: Mapping[str, rename_map.RenameMap], through: str, before_ids: Collection[str]) -> list[str]: ...
def commit_kind(changes: Sequence[tuple[str, str]], rmap: rename_map.RenameMap | None, diffs: Mapping[str, str],
                registry_after: str, law_after: str, law_before: str) -> tuple[str, list[str]]: ...  # §5.4: kind, findings
def assertion_units(module_text: str, qualname: str, support: Mapping[str, str]) -> list[Unit]: ...  # §5.5.2, Python
def statement_sequence(module_text: str, qualname: str, support: Mapping[str, str]) -> tuple[tuple[str, str], ...]: ...
    # §5.5.2, Python: (path, text) of every element of S — every statement but a unit's own, every header with its
    # text — of a test and the helpers rename_pybodies.reached_helpers gives
def deferral_findings(sha: str, subject: str, deferred: Sequence[Deferral], next_commit: tuple[str, str, str, str] | None) -> list[str]: ...
    # §5.4, pure: next_commit is (sha, subject, registry at its parent, registry at it), None when none follows
def plant_findings(entry_id: str, group: SplitGroup, units: Units, lost: Sequence[str], plants: Sequence[Plant],
                   exceptions: Sequence[Exception_], approved: Collection[tuple[str, str]], decision_anchors: Collection[str],
                   is_test_file: Callable[[str], bool]) -> list[str]: ...  # §5.5.3, pure; units carry the cut's mark and
    # the example/whole-test marks; approved is the record's (map path, unit) rows; decision_anchors decisions.md's headings
def run_plants(plants: Sequence[Plant], parent: str, sha: str, trees: mutate.Worktrees, scratch: str) -> list[PlantRun]: ...
def run_findings(runs: Sequence[PlantRun]) -> list[str]: ...                   # §5.5.4, pure
def failed_at(language: str, output: str, worktree: str) -> Failures: ...     # §5.5.4, pure: lines, subtests, examples, panicked
def comment_commit_findings(repo: str, base: str, head: str, astequal: str) -> tuple[list[str], list[str]]: ...  # §5.4's --comment-commits: (findings, skipped subjects)
def dry_findings(rows: DryRows, results: Sequence[CommitResult], row_commits: Mapping[str, Sequence[int]]) -> list[str]: ...
    # §9.1's --rows, pure: a key naming 0 or 2+ commits, an expected finding missing or beside another, a pass key's
    # commit with a finding
def covered_findings(entry_id: str, before: tuple[frozenset, frozenset], after: tuple[frozenset, frozenset],
                     revs: tuple[str, str]) -> list[str]: ...                   # §5.6 Python, pure
def comment_only_py(before: str, after: str) -> str: ...                       # §5.7
def comment_only_go(astequal: str, parent: str, sha: str, files: Sequence[str]) -> list[str]: ...
def stale_selectors(texts: Mapping[str, str], spellings: Sequence[testlist.Spelling], kept: Sequence[rename_map.KeptString],
                    history: Callable[[str], bool], annotated: Callable[[str], bool]) -> list[str]: ...  # §5.8
def in_pathspecs(path: str, pathspecs: Sequence[str]) -> bool: ...            # git's :(glob) rules, pure
def check_tree(sidecar: Sidecar, tracked: Sequence[str], head_ids: Collection[str], base_ids: Collection[str],
               registry_rows: Collection[str], topics: Collection[str], through: str) -> list[str]: ...  # §5.10
def name_faults(tracked: Sequence[str], topics: Collection[str], registry_rows: Collection[str]) -> list[str]: ...
def comment_history_ids(path: str, text: str) -> list[tuple[int, str, str]]: ...   # §5.11: (line, kind, text)
def reviewed_hits(record: str) -> frozenset[tuple[str, str]]: ...              # §5.11, the record's table
def slice_bounds(k: int, n_slices: int, n: int) -> tuple[int, int]: ...        # §5.12
def collect_findings(slices: Sequence[SliceResult], base: str, head: str, shas: Sequence[str],
                     proof_build: str | None, kinds: Sequence[str], plants_named: Mapping[int, Sequence[Plant]],
                     rows: DryRows | None) -> list[str]: ...  # §5.12, pure: kinds are commit_kind's, re-derived by the
    # adapter from each commit's paths and map (QA3-7); proof_build the sidecar's, or --proof-build's while it is null
def ledger_findings(repo: str, base: str, head: str, through: str, astequal: str,
                    prove: tuple[int, int] | None) -> tuple[list[str], SliceResult | None]: ...
```

## 6. The new rows and checks

*Each lands red first on its §8 cases. The two rows are registered at the combine (W3s), red first on the real tree, as decided (2026-11-20 decisions 5 and 6; D7, D8): lane TP lands their code, word list, plants and drivers in PR 1, each driver reading a literal `ROW_SPEC` equal to the registry entry below; W3s's **turn-on** commit (§5.4) adds the registry and law entries and switches each driver to `support.registry_row(ROW)` (deleting `ROW_SPEC`). A new driver falls inside the `proofs` row's glob, and a new test module inside a pytests row's: each moves that row's exact floor in the same commit (§6.6). Four of these tools were built before G1 ([early W1](decisions.md#owner-decisions-2026-12-04--s11c-13s-early-w1)) on the integration branch (PR #82): §6.1's tool changes, §6.2's row module and driver, §6.3 and §6.5; the sections below describe them as built (settlement 17) and the rest as designed. Anything G1 changes in them is applied test-first afterwards.*

### 6.1 The `testnames` row (D7)

**The tool** (`gate/runner/testnames.py`, a leaf, standard library only; built, as below):
- **Scope** (built, `feat(gate): the naming rule reads support.py …`). `in_scope(path)` reads a `*_test.go`, or a base name matching one of `PY_SCOPE = ("test_*.py", "support.py", "support_*.py")` (`fnmatch.fnmatchcase`), with no `testdata` directory on its path (RQ-6 a). The golden `scope` rows of `gate/runner/testdata/testnames/golden.json` pin it: `gate/runner/tests/support.py`, `gate/x/tests/support_rows.py` and `gate/proofs/drivers/support.py` in; `gate/x/tests/testdata/support.py`, `gate/x/tests/supports.py` and `gate/runner/testnames.py` out. With no paths, `main` reads every tracked file in scope from the working directory's git index.
- **Exit** (built, `feat(gate): the naming tool exits 1 on a history name …`). `testnames.py [--report] [--json <out>] [<path>...]`: one line per hit, sorted (`<path>:<line>: <kind> <name>: <rule ids>`), then the count line `testnames: <f> files, <n> names; <h> hits in <k> files`; exit 1 when there is a hit, 0 when there is none. `--report` lists the same lines and keeps exit 0 with hits, its count line ending ` (report only)`: the survey's form. A file or word list it cannot read, a Python file that does not parse and a git failure exit 2, with `error: …` as the last line. `report(paths, rules, *, report_only=False) -> tuple[list[str], list[Hit]]` returns the lines (the count line last) and the hits. The module docstring says what the code does.
- **The word list** (`gate/testnames.json`, schema 1 unchanged; built, `feat(gate): the naming word list catches decision ids …`), each new or widened rule red first on new rows of `gate/runner/testdata/testnames/golden.json`:

| Rule id | Pattern (whole run of tokens) | Catches | Change |
|---|---|---|---|
| `sprint id`, `review step`, `lane or wave` | unchanged | | |
| `review id with a digit` | `(?:qb\|qa\|bk\|pa\|pq\|cv\|cvi\|cg\|ar\|br\|ra\|rq\|da\|dq\|nr\|ba\|wa\|vscf\|pr\|f\|g\|r\|h\|w)\d+[a-z]?` | `TestVSCF1…`, `test_f1_feeds`, `test_pr3_case`, `pecG1Rows`, `test_w1_…` | widened |
| `review-role or sprint-shorthand prefix` | `bk\|qa\|qb\|pq\|pa\|cv\|cvi\|cn\|q2\|pb\|vsc` | `vsc_known_issues`, `vscRule` | `vsc` added |
| `decision id` | `d\d+(?:_\d+)?` | `TestRuleClock_D1_…`, `TestQuiet_D5_…`, `d1_test.go` | new |
| `review word alone` | `^(?:fix\|fixes\|review\|reviews)$` | `class Fix` (`gate/toolchain/tests/test_fix_s11c4.py:55`) | new; a whole name only |

**Measured on the sprint tree** (`testnames.py`'s own `names`, `tokens` and `match` over every tracked `*_test.go`, `test_*.py`, `support.py`, `support_*.py` outside `testdata`): 537 files, 10,385 names; today's list 427 hits in 106 files; the extended list **477 hits in 124 files** (+50: decision id 14, review id with a digit 23, `vsc` 8, review word alone 5), among them data-named constants (`F10`, `F09`, `R10`, `R09` in `gate/baseline/tests/test_regen.py`; `D0`, `D1`, `REVIEW` in `gate/runner/tests/test_parts.py`; `D1`, `D2`, `NOT_D2`, `ONLY_D2` in `test_rows_py.py`; `FIX` in `gate/coverage/tests/test_main.py` and `gate/proofs/drivers/test_cifresh_planted.py`; `fix` in `gate/runner/tests/support.py`). Each is a table row (answer 7) or, for a word the owner reads as plain English at G1, a narrowed pattern with its golden rows. The measurement stands for the built list (settlement 17). D7's T0 run repeats it on the branch before G1.

**The wrapper** `gate/runner/rows/testnames.py` (built, `feat(gate): the testnames row's wrapper …`; its tests are `gate/runner/tests/test_rows_testnames.py`, §8.8b, a module of its own, `pytests-runner` 89 → 90). `main(argv)`: `rows.start()`; for each path of the list file `argv[1]`, sorted (`rows.show` each), opens it (`open(path, "rb")`): an `OSError` is the failure line `<path>: cannot be read: <strerror>`, placed first, and the path is not counted; the readable paths go to `testnames.report(readable, testnames.load_rules(testnames.WORDS))`; a `testnames.Fault`, `OSError` or `ValueError` there (a Python file that does not parse, a file not UTF-8, a refused word list) is one failure line, its message, with `rows.covered(0)`, since the tool stops at it; else `rows.covered(len(readable))` and `rows.finish([*unreadable, *lines[:-1]])` (the hits in the tool's order, the count line never one).

**Registry entry** (turn-on):

```json
{"id": "testnames", "job": "lint", "tiers": ["T0", "T1", "T2", "T3", "T4"], "blocking": true, "timeout_s": 120, "needs": [],
 "scope": ["test", "tools", "proofs"],
 "expected_scope": ["git", ":(glob)**/*_test.go", ":(glob)**/test_*.py", ":(glob)**/support.py", ":(glob)**/support_*.py", ":(glob,exclude)**/testdata/**"],
 "min_wants": 1, "lands_in": "S1.1c-13", "exclusive": false,
 "command": ["python3.15", "-I", "-B", "-X", "utf8", "gate/runner/rows/testnames.py", "{files}"]}
```

`min_wants` is 1 (settlement 9): the T0 runner cuts a git scope to the staged paths (`gate/runner/scope.py:65`) and `verdict.decide` applies `min_wants` at every tier (`gate/runner/verdict.py:64`); a narrowed scope is caught by `covered ≠ expected` and the instrument's pinned `expected_scope`.

**Law instrument** (turn-on; `gate/testnames.json` is in `code`, so a word-list change shows in the LAW Δ):

```json
{"id": "testnames", "row": "testnames", "lands_in": "S1.1c-13",
 "code": ["gate/runner/rows/__init__.py", "gate/runner/rows/testnames.py", "gate/runner/testnames.py", "gate/runner/workers.py", "gate/term.py", "gate/testnames.json"],
 "proofs": [{"path": "gate/proofs/drivers/test_testnames_planted.py", "cases": 10}],
 "tiers": ["T0", "T1", "T2", "T3", "T4"], "min_wants": 1,
 "expected_scope": ["git", ":(glob)**/*_test.go", ":(glob)**/test_*.py", ":(glob)**/support.py", ":(glob)**/support_*.py", ":(glob,exclude)**/testdata/**"]}
```

**Plants** (built, `test(gate): the testnames row's planted driver …`, `proofs` 12 → 13; `gate/proofs/drivers/test_testnames_planted.py`, reading a literal `ROW_SPEC` equal to the registry entry until the turn-on, as §6.2's driver does; `TestNamesPlanted(support.DriverTest)`, world `copy_gate()`; each red case asserts `exit 1: <the hit line>` exactly): as built (QA2-15): a Go file, test and helper; a Python module, class, method, helper and a support module's class (ruling 21's helper in each language); a green twin; and the T0 case — ten cases, §8.9. A Go type and a Go method plant are not in it (later; listed in §8.13).

**The word-list pin** (built, `feat(gate): the naming word list catches decision ids …`: a module of its own, `gate/runner/tests/test_testnames_rule.py`, class `WordList(support.GateTest)`; it moved `pytests-runner` 87 → 88). `PREFIXES = ("bk", "qa", "qb", "pq", "pa", "cv", "cvi", "cn", "q2", "pb")`; `NAMING_RULE_SAMPLES`, written by hand from the rule, never read from the list it checks: one sample per token of 2026-11-20 decision 5 (`s1_1c_7`, `S3_2b_1`; `breakit`, `fix_round`; `lane_a`, `wave2`; `qb3`, `bk2`; `<prefix>_world` for each of `PREFIXES`; `BkWorld`), plus one per extension (`TestRuleClock_D1_X`, `TestVSCF1X`, `test_pr3_case`, `test_f1_feeds`, `test_f1b_feeds`, `TestF3Holds`, `test_r2_holds`, `TestH1Holds`, `vscRule`, `Fix`); `MISSED_WITHOUT`, what a list without each prefix misses (its own `<prefix>_world`, and `BkWorld` too once `bk` is gone). `unmatched(rules) -> list[str]` returns the samples no rule matches, in the samples' order. `test_every_token_of_the_naming_rule_is_matched` asserts `unmatched` of the committed list is empty; `test_a_word_list_without_one_prefix_misses_its_sample` drops each prefix from the committed prefix rule in turn (a subtest per prefix) and expects exactly `MISSED_WITHOUT[prefix]`.

### 6.2 The cross-import row (D8)

**The row's module** (built, `feat(gate): the testimports row's wrapper …`: the tool and the wrapper are **one** module, `gate/runner/rows/testimports.py`; there is no `gate/runner/testimports.py`). It imports `gate.runner.rows` and the standard library only.

```python
TEST_MODULE = re.compile(r"test_\w*")            # the last dotted part of a test module's name
BORROW = "borrow from a support module"
MODULE, FILE = "module", "file"
# The dynamic forms by the name called: (form, the argument's position, its keyword, whether it names a module or a
# file); matched on the last part of the callee, so importlib.import_module and an imported import_module agree.
CALLS = {
    "import_module": ("import_module", 0, "name", MODULE),
    "__import__": ("__import__", 0, "name", MODULE),
    "spec_from_file_location": ("loader", 1, "location", FILE),
    "SourceFileLoader": ("loader", 1, "path", FILE),
    "run_path": ("runpy", 0, "path_name", FILE),
    "run_module": ("runpy", 0, "mod_name", MODULE),
}

@dataclasses.dataclass(frozen=True, order=True)
class TestImport:
    line: int
    form: str        # "import", "from-module", "from-name", "relative", "import_module", "__import__", "loader", "runpy"
    target: str      # the dotted name or path as written (relative: with its dots; a folded constant: its value)

def is_test_module(dotted: str) -> bool: ...       # the last dotted part matches TEST_MODULE
def is_test_file(path: str) -> bool: ...           # a .py file whose name without .py matches TEST_MODULE
def constant_text(node: ast.expr) -> str | None: ...   # a str constant, a + of constants, an f-string of constants
                                                       # (no conversion, no format spec); None for anything computed
def test_imports(path: str, text: str) -> list[TestImport]: ...  # sorted; SyntaxWarning ignored while parsing;
                                                                  # a SyntaxError raised
def failure_lines(path: str, text: str) -> list[str]: ...
    # "<path>:<line>: <form> imports the test module <target>; borrow from a support module", or the one line
    # "<path>: does not parse: <msg> (line <n>)", <n> 0 when the SyntaxError carries no line
def main(argv: list[str]) -> int: ...
```

**Red forms** (every one built): `import a.b.test_x` [`as y`] (`import`); `from a.b.test_x import Y` (`from-module`); `from a.b import test_x` [`as y`] (`from-name`; `gate/bench/tests/test_rename_glob_cover.py:12`, `gate/baseline/tests/test_breakit_s3_3_2.py:15`); `from .test_x import Y`, `from . import test_x`, at any number of dots (`relative`); `importlib.import_module(<c>)`, `__import__(<c>)` with `constant_text(<c>)`'s last dotted part matching `TEST_MODULE` (`import_module`, `__import__`); `importlib.util.spec_from_file_location(_, <c>)`, `importlib.machinery.SourceFileLoader(_, <c>)` (`loader`) and `runpy.run_path(<c>)` with a constant naming a `test_*.py` file, `runpy.run_module(<c>)` with a constant naming a test module (`runpy`); the argument found by position or by its keyword. A support module importing a test module is the same failure; its path shows which it is. **Not judged:** a computed name (`importlib.import_module(".".join(parts))`; `gate/runner/tests/test_timing.py:226` imports each timing id's module by a computed name to check it resolves); the module docstring states the limit.

**The wrapper** (`main`): `rows.start()`; for each path of the list file `argv[1]` (`rows.read_list`, shown by `rows.show`), sorted: an unreadable file is the line `<path>: cannot be read: <strerror>` and is not counted; else it is read, counted, and its `failure_lines` added. `rows.covered(<the number of files actually read>)`; `rows.finish(sorted(lines))`.

**Registry entry** (turn-on):

```json
{"id": "testimports", "job": "lint", "tiers": ["T0", "T1", "T2", "T3", "T4"], "blocking": true, "timeout_s": 120, "needs": [],
 "scope": ["tools", "proofs", "docs"],
 "expected_scope": ["git", ":(glob)gate/**/tests/*.py", ":(glob)gate/proofs/drivers/*.py", ":(glob)docs/language/checks/*.py"],
 "min_wants": 1, "lands_in": "S1.1c-13", "exclusive": false,
 "command": ["python3.15", "-I", "-B", "-X", "utf8", "gate/runner/rows/testimports.py", "{files}"]}
```

**Law instrument** (turn-on): `{"id": "testimports", "row": "testimports", "lands_in": "S1.1c-13", "code": ["gate/runner/rows/__init__.py", "gate/runner/rows/testimports.py", "gate/runner/workers.py", "gate/term.py"], "proofs": [{"path": "gate/proofs/drivers/test_testimports_planted.py", "cases": 7}], "tiers": ["T0", "T1", "T2", "T3", "T4"], "min_wants": 1, "expected_scope": <the row's>}`.

**The driver** (built, `test(gate): the testimports row's planted driver …`; it moved `proofs` 11 → 12): `gate/proofs/drivers/test_testimports_planted.py`, `TestImportsPlanted(support.DriverTest)`, `ROW = "testimports"`; until the turn-on it reads a literal `ROW_SPEC` equal to the registry entry above (`self.world.run(registry=self.world.registry(ROW_SPEC))`); the turn-on commit swaps it for `support.registry_row(ROW)` (§5.4). The world: `gate/x/tests/` holding `__init__.py`, `support_x.py`, `test_y.py` and the plant `test_z.py` (`FILES = 4`). Seven cases (§8.10): the six red forms, one plant each, each red with the failure line exactly, and one green twin.

### 6.3 The fuzz seed check (D12)

Built (`feat(gate): the fuzz seed check …`; it moved `pytests-runner` 86 → 87). The functions live in `gate/runner/rows/gofuzz.py` (a `code` path of `fuzz-parser` and `fuzz-decoder`: the change shows in the LAW Δ; no new row or instrument); the check is **not part of the fuzz row**: a T2 test runs it over the tracked tree (`RealTree`, below). go reads a target's seeds only from `testdata/fuzz/<Target>/`, so every such directory must name a fuzz target go lists in its package; a target renamed without its directory would leave the seeds unread while the row stays green.

```python
SEED_DIR = re.compile(r"(?:(.+)/)?testdata/fuzz/([^/]+)/[^/]+")  # <package dir>/testdata/fuzz/<Target>/<seed file>
LISTED_NAME = re.compile(r"Fuzz\w*")
LIST_PACKAGE_LINE = re.compile(r"(ok|\?)\s+\S+(?:\s.*)?")       # go test's closing line for a package
NO_SEEDS = "testdata/fuzz: no tracked seed directory; a check of zero directories is a failure"

def seed_targets(tracked: Sequence[str]) -> dict[str, set[str]]: ...
    # package dir ("." for the root) -> the target names its tracked seed directories name
def missing_targets(seeds: Mapping[str, set[str]], listed: Mapping[str, set[str]]) -> list[str]: ...
    # one line per seed directory whose target its package does not list, sorted:
    # "<dir>/testdata/fuzz/<T>: no fuzz target <T> in ./<dir>; rename the seed directory with its target"
    # (the root: "testdata/fuzz/<T>: no fuzz target <T> in .; rename the seed directory with its target")
def listed_names(stdout: str) -> set[str]: ...
    # strict parse of `go test -list '^Fuzz'` for one package: the names before its closing `ok` line; a `?` line
    # closes a package with no test files (no name); any other line, a line after the closing line, a `?` line after
    # names, or no closing line raises ValueError
def seed_failures(root: str, tracked: Sequence[str], out_dir: str, env: Mapping[str, str]) -> list[str]: ...
    # every tracked seed directory against the targets go lists, sorted; [NO_SEEDS] when there is none
```

`seed_failures` runs `go test -list '^Fuzz' <./dir or .>` once per package that has seeds, in `root` with `env` (the gate's Go environment: the pinned go first on PATH), its output in files under `out_dir`, in the caller's process group (as every row's tool, so the runner's watchdog reaches it); never a regular expression over source (`tools/archcheck/archcheck_test.go:1026` declares a `FuzzX` as a fixture). A package go cannot list is the line `./<dir>: go test -list exit <n>: <go's first line that is not a "# <package>" header>`; a listing `listed_names` refuses is `./<dir>: go test -list: <its message>`. **Zero tracked seed directories is a failure** (`NO_SEEDS`): a check that saw nothing proves nothing. Today the tree holds one package with seeds, `internal/event`, one directory `FuzzDecode/`.

The tests are a module of their own, `gate/runner/tests/test_rows_gofuzz_corpus.py` (§8.11): `SeedCheck` (a module of the test's own, with the real go), `RealTree` (the repository at the checked-out commit) and `SeedTargets` (the pure parts).

### 6.4 The test-file name check (D13)

The pure functions are §5.10's (TL); the topics live in `gate/testtopics.json` (built in W1 by the coordinator's pick, pinned by `test_testnames_schema.py`; a law path afterwards). The lasting T2 tests, `TreeNames` in `gate/bench/tests/test_testledger.py`, are added by the turn-on commit at W3s, red first.

### 6.5 Support modules in the pytests rows (W1, lane TP)

`gate/runner/rows/pytests.py:30` admits only `__init__.py` and `support.py` beside the test modules of a `tests` directory and names any other file at `:79-82`, so S4's `support_rows.py`, `support_vulns.py`, `support_apidiff.py` and naming rule 13's `support_<topic>.py` would be red in every pytests row. TP's change, red first:

```python
ALLOWED_IN_TESTS = frozenset({"__init__.py", "support.py"})
SUPPORT_MODULE = re.compile(r"support_[a-z][a-z0-9]*(?:_[a-z0-9]+)*\.py")   # support_<topic>.py, the topic in snake case
...
elif "tests" in path.split("/")[:-1] and not name.startswith("test_") and name not in ALLOWED_IN_TESTS \
        and not SUPPORT_MODULE.fullmatch(name):
    found.append(f"{path}: not a test module: a tests directory holds test_*.py, __init__.py, support.py and support_<topic>.py")
```

`pytests.py` is a `code` path of the three pytests instruments (LAW Δ). Every test pinning the old message changes in the same commit. Built as written (`feat(gate): the pytests rows accept support_<topic>.py …`); its cases are §8.12's.

### 6.6 The floors: every count moves in the commit that changes it (ruling 13, settlements 8 and 17)

`test_rows_py.py`'s `inexact_floors` (`:133`) holds each pytests row's `min_wants` equal to the test modules its scope lists (`test_each_row_of_test_modules_has_the_number_it_lists_as_its_floor`, `:576`) and each proofs row's to its drivers (`test_each_proofs_row_has_the_number_of_drivers_it_lists_as_its_floor`, `:725`), so a floor one off either way is red at T2. Every commit that adds, removes, merges or moves a test module or driver therefore moves the floors of the rows it leaves and joins **in that commit**, in `gate/registry.json` (the row) and `gate/law.json` (the instrument), equal:
- in a proven commit (W2, W3), by the map's integer `edits` on `min_wants` (answer 1 of the second batch; seam 2), on a move, merge, removal, split or body change alike — v1's adjacent-commit option is withdrawn (a lowered floor ahead of the move is red at `:576`);
- in a commit with no map (PR 1's code commits; the coordinator's X1, X2 and §7.6b), by the same two lines edited directly.

**Who writes it** (settlement 8; [owner, W3 floors answer 1](decisions.md#owner-decisions-2026-12-04--s11c-13s-w3-floors-and-the-wider-early-w1)). Lanes never edit `gate/registry.json` or `gate/law.json`, in any wave. The coordinator picks each lane's commits onto the pull request in order and, in every picked commit that changes a row's count, recounts the row's scope in that commit's tree and writes the floor — and, in a proven commit, the map's integer `min_wants` edits — inside the same commit, so every commit stays exact and is proven by its hook and CI. A lane branch fails the floor pin (and §3.7's floors check) until its commits are picked; the lane's own runs read that one failure as expected. The early W1 tools' floors were moved this way as each commit was picked. W3's Python lanes stay parallel; no count-changing commit goes to the serial lane for its floor alone.

**The floors are derived, never written as fixed numbers.** A row's floor at a commit is the number of tracked files its scope lists in that commit's tree (`listed_files`, `test_rows_py.py`), so each commit's `edits` carry `from` = the parent's count and `to` = the commit's.

**PR 1's new modules and drivers** (each moves its row by +1 in its own commit, registry row and law instrument both; the value written is the count at that commit, re-derived at the combine from the order the commits land in):

| Commit (lane) | File added | Row and instrument | State on the integration branch |
|---|---|---|---|
| TP (`feat(gate): the fuzz seed check …`) | `gate/runner/tests/test_rows_gofuzz_corpus.py` | `pytests-runner` +1 | built, 86 → 87 |
| TP (`feat(gate): the naming word list catches decision ids …`) | `gate/runner/tests/test_testnames_rule.py` | `pytests-runner` +1 | built, 87 → 88 |
| TP (`feat(gate): the testimports row's wrapper …`) | `gate/runner/tests/test_rows_testimports.py` | `pytests-runner` +1 | built, 88 → 89 |
| TP (`test(gate): the testimports row's planted driver …`) | `gate/proofs/drivers/test_testimports_planted.py` | `proofs` +1 | built, 11 → 12 |
| TP (`feat(gate): the testnames row's wrapper …`) | `gate/runner/tests/test_rows_testnames.py` | `pytests-runner` +1 | built, 89 → 90 |
| TP (`test(gate): the testnames row's planted driver …`) | `gate/proofs/drivers/test_testnames_planted.py` | `proofs` +1 | built, 12 → 13 |
| X1 (`feat(gate): conformance's goleak TestMain, …`) | `gate/proofs/drivers/test_racestress_conformance_planted.py` | `proofs` +1 | built, 13 → 14 |
| X2 (`feat(gate): goleak TestMains for internal/validate, internal/event and internal/plan, …`) | `gate/proofs/drivers/test_racestress_validate_planted.py`, `…_event_planted.py`, `…_plan_planted.py` | `proofs` +3 | built, 14 → 17 |
| TP | `gate/bench/tests/test_rename_map.py` | `pytests-bench` +1 | to build |
| TL | `gate/bench/tests/test_testledger.py` | `pytests-bench` +1 | to build |
| TR | `gate/bench/tests/test_rename_paths.py` | `pytests-bench` +1 | to build |
| TR | `gate/bench/tests/test_rename_pymoves.py` | `pytests-bench` +1 | to build |
| TR | `gate/bench/tests/test_rename_pybodies.py` | `pytests-bench` +1 | to build |
| §7.6b (W2s) | `gate/proofs/drivers/test_racestress_scenario_planted.py` | `proofs` +1 | to build |


**The end floors, re-derived** (settlement 17). The owner's end floors of answer 7 (`pytests` 38, `pytests-runner` 78, `pytests-bench` 31) were counted on the tree before PR 1's modules existed. The end floor of each row is its scope's count on the **planned end tree**: the sprint base, plus PR 1's new modules and drivers above, plus every add, merge, move and removal the table plans. With the table's planned changes as answer 7 counted them, PR 1 adds `pytests-runner` +4 (built: the fuzz seeds, the pin, the cross-import tests and the wrapper's tests) and `pytests-bench` +5 to those numbers: `pytests` 38, `pytests-runner` 82, `pytests-bench` 36 (inferred: the table's later moves of these new modules, if any, move them again). The coordinator derives the final values from the sidecar when the table is final, records them in the record, and tells the owner, since they replace recorded numbers (open point H-B2).

`gate/tests/` (lane P2's three moves) needs `gate/tests/__init__.py` in the commit that creates it (`pytests.py:94`'s `missing_init`); §3.1's rename row accounts for it.

### 6.7 Lanes TP, TL and TR (ruling 14, the owner's split), sizes and order

| Lane | Owns (W1) | Order | Size (inferred) |
|---|---|---|---|
| **TP** | `tools/astequal/testdata/renamemap/` (the shared fixtures), `gate/bench/rename_map.py` (the v2 loader twin), `gate/bench/testlist.py`, `gate/runner/testnames.py`, `gate/testnames.json`, `gate/runner/rows/testnames.py`, `gate/runner/rows/testimports.py`, `gate/runner/rows/gofuzz.py`, `gate/runner/rows/pytests.py`, the two drivers, and their tests (`test_testlist.py`, `test_rename_map.py` new, `test_testnames.py`, `test_testnames_rule.py`, `test_rows_testnames.py`, `test_rows_testimports.py`, `test_rows_gofuzz_corpus.py`, `test_rows_py.py`'s support-name cases); never `gate/registry.json` or `gate/law.json` (settlement 8). Built: §6.1–§6.3, §6.5 (settlement 17) | 1. the fixtures (§1.4), first, so TG-a, TG-b, TR and TL build against them, with v5's (the test move, `reshapes`, `exceptions` on removals, the `""` subtest edit), **in one pick with both loaders' v5 delta** (`rename_map.py` and `rmap.go`/`rmapcheck.go`: rules 12, 16.7–16.9, 17.3, 18.3, 21; V5-6), so no picked commit leaves a fixture walk red; after the pick `rmap.go`, `rmapcheck.go` and `rmap_test.go` pass to TG-a (V4-8); 2. (folded into 1); 3. testlist (§4, `selector_spellings` with `after_ids`, the test move's ids, the Python sub path); 4. the cases v3 adds to the built rows (§8.13) | ≈ 5.25 SP (v4's 3.5, less the built loader's 0.5, plus the test move's loader and fixtures 0.5, its ids 0.25, `reshapes`' refusals and fixtures 0.25, the sub path and `after_ids` 0.5, the v5 fixtures 0.5, the Go loader's v5 delta 0.5 from TG-a, V5-6) |
| **TL** | `gate/bench/testledger.py`, `gate/bench/tests/test_testledger.py` (new); `gate/bench/mutate.py`, `gate/bench/tests/test_mutate_runs.py` and `test_mutate_subtests.py` for §5.5.4's raw-events change only (QA5-1, N3; one owner while TL holds it); `name_faults` reads `gate/testtopics.json` (built) and builds §5.10's name forms | 1. what reads no other lane's code: the sidecar parse, render, check 1–2, slices, collect with `--rows` and `--proof-build`, comment ids, the comment-commits mode; 2. after TP's step 1 **and TG-b's step 3** (`units.txt`, V4-15) and TR's `reached_helpers`: kinds, plants (§5.5) with the proof lines' golden parse and the captured `-json` goldens; 3. after TP's step 3: check 3, 6, 8 and the deferral | ≈ 5.75 SP (v5's per-Test attribution, Example and marks, exceptions on removals, the record's decision link, the dry-run collect: 0.75; v6's `mutate.py` change with its red-first cases 0.5, the check-helper judge 0.25, the Python unit statements and assertion-`with` bodies in S 0.25) |
| **TR** | `gate/bench/renamecheck.py`, `rename_paths.py`, `rename_pymoves.py`, `rename_pybodies.py`, `rename_nets.py`, their tests | after TP's 1–2: the dispatch (§3.1) with the schema-1 tests unchanged; §3.2; §3.3 with the re-point's equality; §3.3a, the test move; §3.4; §3.5–§3.6 with `reached_helpers` (TL imports it, so it lands early in this step); §3.8 (with the test move's pairs); §3.9 | ≈ 6.25 SP (v4's 4, plus the test move 1.5, the re-point's equality 0.25, `reached_helpers` shared 0.25; v6's re-point imports and the test move's exemption row 0.25) |

Every lane is at most ≈ 6.75 SP (TG-a), within the 8-day cap at the pace of §2.12 (ground rule 6); v5's new Go work is a new lane (TG-c) rather than a split of a running one. `test_renamecheck.py` stays TR's alone: its `LoadMapTest` (`:111`) already reads every fixture under `valid/` and `invalid/` without an edit, so TP's new fixtures run there unchanged, and TP's new loader tests go to the new `test_rename_map.py`.

## 7. The scenario package, and the coordinator's commits

*D6, answers 3–5 and 12 of the plan check as [the design note's answer 1](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-note) changes them (one nightly race row per package; `race-stress-root` and the one-package pin unchanged; the scenario package's row lands in the first commit after a test moves into it), [the W0 table's answer 2](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table) (`conformance/` gets the root's checks), [the comments PR's answer 4](decisions.md#owner-decisions-2026-12-04--s11c-13s-comments-pr-and-the-table-reviews) (`internal/validate`, `internal/event` and `internal/plan` get a goleak `TestMain` and a nightly row each, X2) and [the W3 floors answer 2](decisions.md#owner-decisions-2026-12-04--s11c-13s-w3-floors-and-the-wider-early-w1) (X1, X2 and lane TS start before G1). Read against `tools/archcheck/main.go`, `gate/runner/rows/race.py`, `gate/runner/docsync.py`, `gate/coverage/main.py`, `gate/registry.json`, `gate/law.json`, `gate/runner/tests/test_rows_go.py` and `test_rows_py.py` on the integration branch.*

### 7.1 The package

- **Path and name:** `conformance/scenario`, `package scenario`; tests in `package scenario_test` (external, so every public object is written qualified, as in the root's `cep_test` files). Not `e2e`, which `docs/development/qa-strategy.md:27` keeps for the packaged binary.
- **`conformance/scenario/doc.go`** holds the package clause and its comment only (no statement, so it adds nothing to any coverage count):

```go
// Package scenario tells whole stories through the public API: each test deploys rule apps through package cep,
// drives them through the io connectors and checks what a user of the engine sees. It imports public packages only,
// nothing imports it, and its tests are the package.
package scenario
```

- **`conformance/scenario/main_test.go`**:

```go
package scenario_test

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain fails the package's tests when a goroutine outlives them: every runtime a scenario starts is closed, and
// Close stops every goroutine the engine started.
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
```

- **`conformance/main_test.go`**: the same file with `package conformance_test` and the same comment. Before the commit, `go test -count=1 ./conformance` must exit 0 with it; a goroutine it finds is a correctness finding that stops the line (ground rule 11), never an option to goleak.
- **File names inside:** one file per story, named for it (D2: `<topic>_test.go`); shared helpers in `helpers_test.go`, each a K5 copy of the root `fc*` helper it came from (D6; [the plan check's answer 11](decisions.md#owner-decisions-2026-12-04--s11c-13s-plan-check) keeps copies across packages).
- **Until the first move the package has no test.** `go test ./...` prints `testing: warning: no tests to run` for it and passes; the `unit` and `race` rows run other packages in the same invocation, so they see `run` events and pass (`gate/runner/rows/unit.py:46-47` fails only a whole run with none). A one-package `--repeat` row would see none and fail `no test ran`, so `race-stress-scenario` is not registered until a test is in the package (§7.3, §7.6b).

### 7.2 Its import rule (`tools/importcheck/rules.json`)

| Key | Entry added |
|---|---|
| `imports` | `"conformance/scenario": ["", "rule", "io", "io/*"]` |
| `test_external` | `"conformance/scenario": ["go.uber.org/goleak"]`, `"conformance": ["go.uber.org/goleak"]` (X1); `"internal/validate"`, `"internal/event"`, `"internal/plan"`: `["go.uber.org/goleak"]` each (X2) |
| `external`, `fences`, `test_imports`, `test_fences` | none for any of these packages |

The `note` string gains one sentence (data, read by people): `conformance/scenario holds the end-to-end scenarios and imports public packages only, as conformance does; the tests of both may import goleak.` X2 adds: `The tests of internal/validate, internal/event and internal/plan may import goleak for their TestMain.`

`archcheck` reports every file of a directory with no `imports` entry (`tools/archcheck/main.go:474-478`: `imports: <dir> is not in tools/importcheck/rules.json: add it there`), so the `imports` entry lands in the coordinator's commit with `doc.go`; TS lands the test that pins it (§7.7). `tools/archcheck/main.go`'s `key` finds the entry by exact directory (`:382-394`): no `conformance/*` pattern exists or is added.

### 7.3 Its rows

**The plain race row** (`gate/registry.json` row `race`, T4): `./conformance/scenario` is added to its `command` (after `./conformance`) and its `expected_scope`, and to the `race` instrument's `expected_scope` in `gate/law.json` (W1, §7.6). Without it the race wrapper fails every run naming the package with `UNRACED` (`gate/runner/rows/race.py:47-50`).

**The nightly `--repeat` rows, one package each** ([answer 1](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-note)).

| Row | Lands | Command after `race.py` | `expected_scope` | `timeout_s` |
|---|---|---|---|---|
| `race-stress-root` | — (unchanged) | `--repeat=20 --timeout=5m .` | `["go", "."]` | 480 |
| `race-stress-conformance` | W1, §7.6 | `--repeat=20 --timeout=<Mc>m ./conformance` | `["go", "./conformance"]` | `Mc × 60 + 60 + 120` |
| `race-stress-validate` | W1, X2 (§7.6) | `--repeat=20 --timeout=<Mv>m ./internal/validate` | `["go", "./internal/validate"]` | `Mv × 60 + 60 + 120` |
| `race-stress-event` | W1, X2 (§7.6) | `--repeat=20 --timeout=<Me>m ./internal/event` | `["go", "./internal/event"]` | `Me × 60 + 60 + 120` |
| `race-stress-plan` | W1, X2 (§7.6) | `--repeat=20 --timeout=<Mp>m ./internal/plan` | `["go", "./internal/plan"]` | `Mp × 60 + 60 + 120` |
| `race-stress-scenario` | W2s, §7.6b, the commit right after the first move into the package | `--repeat=20 --timeout=<Ms>m ./conformance/scenario` | `["go", "./conformance/scenario"]` | `Ms × 60 + 60 + 120` |

Each new row's other fields copy `race-stress-root`'s (`job` its own id, `tiers` `["nightly"]`, `blocking` true, `needs` `[]`, `scope` `["prod", "test"]`, `min_wants` 0, `exclusive` false), with `lands_in` `"S1.1c-13"`; they go right after `race-stress-root` in the file, in the order `race-stress-conformance`, `race-stress-validate`, `race-stress-event`, `race-stress-plan`, `race-stress-scenario`. `race-event` (T4, plain `race.py ./internal/event`) stays as it is. `timeout_s` follows the pin's arithmetic for one package (`test_rows_go.py:268`, `assertStressRowFits`: the go timeout plus cmd/go's kill margin plus the build-and-report headroom). **The go timeout is `--timeout=5m` and `timeout_s` 480 (`race-stress-root`'s), unless the measurement below needs more.** Mc, Mv, Me, Mp and Ms are measured: the coordinator runs `go test -race -count=20 ./conformance` (W1, X1), the same over `./internal/validate`, `./internal/event` and `./internal/plan` (W1, X2) and `go test -race -count=20 ./conformance/scenario` (at §7.6b's commit, the moved tests in it) with the pinned toolchain, records each wall in the sprint record, and sets M to the whole minutes of 3 × that wall rounded up, at least 5 (`test_rows_go.py:40-42`, `RaceStressBudget`: each go timeout at least 3 × the row's `SLOWEST_CI_S` entry); the first nightly on the branch replaces the local wall with CI's in `SLOWEST_CI_S`. **Measured** (DV-19): X1 and X2 wrote provisional walls (one local `go test -race -count=1` wall × 20; X2's message: validate 89 s, event 776 s, plan 42 s; event's go timeout 39m, `timeout_s` 2520). The first nightly on the branch, run 47351544949, measured the 20-run walls: `race-stress-conformance` 16.9 s, `race-stress-validate` 60.8 s, `race-stress-event` 981.9 s, `race-stress-plan` 25.3 s. So `race-stress-event` needs `--timeout=50m` and `timeout_s` 3180 (3 × 981.9 s = 49.1 min, rounded up; 50 × 60 + 60 + 120); the other three keep `--timeout=5m` and 480. The coordinator's stress-wall commit (§5.4, §7.6) writes these walls into `SLOWEST_CI_S` and event's timeout into `gate/registry.json`, `gate/law.json` (its `expected_scope` is unchanged; only the row's command and `timeout_s` move) and the regenerated `.github/workflows/nightly.yml`, and the record holds the run id and walls.

**The pin stays.** `assertStressRowFits` (`test_rows_go.py:272-291`) keeps every `--repeat` row to one package. `gate/runner/tests/test_rows_go.py` gains, per new row, in its commit: a `SLOWEST_CI_S` entry (`"race-stress-conformance": <wall>`, `"race-stress-validate"`, `"race-stress-event"`, `"race-stress-plan"`, `"race-stress-scenario": <wall>`); the row's id in the id list at `:463-464`, in registry order; and one test beside `test_race_stress_root_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s` (`:298`):

```python
    def test_race_stress_conformance_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress-conformance", "./conformance")

    def test_race_stress_validate_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress-validate", "./internal/validate")

    def test_race_stress_event_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress-event", "./internal/event")

    def test_race_stress_plan_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress-plan", "./internal/plan")

    def test_race_stress_scenario_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress-scenario", "./conformance/scenario")
```

**The law instruments** (`gate/law.json`): `race-stress-conformance`, `race-stress-validate`, `race-stress-event`, `race-stress-plan` and `race-stress-scenario`, each copying `race-stress-root`'s `code` list, `tiers` `["nightly"]`, `min_wants` 0, its row's `expected_scope`, and one proof `{"path": "gate/proofs/drivers/test_racestress_<conformance|validate|event|plan|scenario>_planted.py", "cases": 1}`. `race-stress-root`'s instrument is unchanged.

**The drivers** (each modelled on `gate/proofs/drivers/test_racestress_root_planted.py`: the world holds the race row's own racy package, `gate/proofs/internal/racy`, copied into the row's one directory; the run through the real row at the nightly tier is red naming `TestCount`, and go ran it 20 times):

- `gate/proofs/drivers/test_racestress_conformance_planted.py`: `ROW = "race-stress-conformance"`; `racy.go` and `racy_test.go` copied to `conformance/`; `REASON = "exit 1: github.com/vorsar/cep/gate/proofs/conformance: TestCount"`; class `RaceStressConformancePlanted`, test `test_the_race_stress_conformance_row_catches_a_planted_race_in_the_conformance_package`; the 20-runs assertion as the root's.
- `gate/proofs/drivers/test_racestress_scenario_planted.py`: `ROW = "race-stress-scenario"`; copied to `conformance/scenario/`; `REASON = "exit 1: github.com/vorsar/cep/gate/proofs/conformance/scenario: TestCount"`; class `RaceStressScenarioPlanted`, test `test_the_race_stress_scenario_row_catches_a_planted_race_in_the_scenario_package`.
- `gate/proofs/drivers/test_racestress_validate_planted.py`, `…_event_planted.py`, `…_plan_planted.py` (X2), each modelled on `test_racestress_partition_planted.py` (`copy_gate()`, `copy_proofs_module()`, the racy package copied to `internal/<pkg>/`): `ROW = "race-stress-<pkg>"`; `REASON = "exit 1: github.com/vorsar/cep/gate/proofs/internal/<pkg>: TestCount"`; class `RaceStress<Pkg>Planted` (`Validate`, `Event`, `Plan`), test `test_the_race_stress_<pkg>_row_catches_a_planted_race_in_internal_<pkg>`.

Each driver is written red first: run against a registry whose row is absent (`support.registry_row` raises) and against one whose command names another package (green: the planted race is not reached), then green against the real row.

**The drivers' proofs row and its floor** (DA-9; ruling 13; §6.6). A new file under `gate/proofs/drivers/test_*.py` falls into the `proofs` row's glob (`:(glob)gate/proofs/drivers/test_*.py` minus the exclusions of the drivers the `proofs-N` rows name), and `test_each_proofs_row_has_the_number_of_drivers_it_lists_as_its_floor` (`test_rows_py.py:725`) and `wrong_floors` (`:91`) hold its `min_wants` to the exact number of drivers it lists. So each race-stress driver lands in the `proofs` row, and **its commit moves `proofs`' `min_wants` by +1**, in `gate/registry.json` (the row) and `gate/law.json` (the instrument `proofs`), equal:

| Driver | Commit | `proofs` `min_wants` |
|---|---|---|
| `test_racestress_conformance_planted.py` | X1, §7.6 (W1) | +1 |
| `test_racestress_validate_planted.py`, `…_event_planted.py`, `…_plan_planted.py` | X2, §7.6 (W1) | +3 |
| `test_racestress_scenario_planted.py` | §7.6b (W2s) | +1 |

**The floors are derived, never written as fixed numbers** (§6.6): the value each commit writes is the number of drivers the row's scope lists in that commit's tree (`listed_files`, `test_rows_py.py`), which depends on where TP's two drivers (`proofs` +1 each, §6.6: built at 11 → 12 and 12 → 13) land in the commit order; the coordinator writes the count at the commit and re-derives it at the combine. These are coordinator commits with no map, so the floor moves as a direct edit of both files, and the commit's T2 run (the exact-floor tests) proves it. Each race-stress driver adds 20 race runs of one small package to `proofs`' wall; if the measured wall would take `proofs` past its `timeout_s` of 600 s (the proofs rows' budget test), the coordinator moves the driver to a `proofs-N` row instead (that row's pathspec and +1, `proofs`' exclusion, its floor unchanged) and records why.

**The workflow:** `.github/workflows/nightly.yml` (and any workflow the generator writes for the proofs rows) is regenerated with `make ci-workflow` (`gate/ci/generate.py`) in the same commit; the `ci-fresh` row fails a tracked file that differs. Each new job's cap follows the generator's rule (`generate.py:278-279`).

### 7.4 Coverage and the API

- **`coverage-inclusion`**: its scope is the fixed tuple `("./internal/...", ".", "./rule/...", "./io/...")` (`gate/coverage/main.py:35`); `.` matches the root package alone, so neither `conformance` nor `conformance/scenario` is in it. No change, and `doc.go` has no statement. Each package keeps its floor from its own unit tests (exit criterion 6): only the root loses tests to the scenario package, measured 96.0 → 95.8 (plan §0 item 4). K5 prints this per moved test (§2.4.8's `coverage` item).
- **`apidiff`** and `api/exports.golden`: the row's package list is fixed (`.`, `./io`, `./io/inmemory`); `conformance/scenario` exports nothing. No change.
- **`unit`** (`./...`) runs it; the **`conformance`** row (`-run ^TestCorpus$ ./conformance`) does not, and needs no change.

### 7.5 The documents

- **ARCHITECTURE §3** (`docs/architecture/ARCHITECTURE.md:128`): a new line after `conformance/`, which `docsync` needs (a package below a listed directory is listed itself, `gate/runner/docsync.py:7-8`):
  `conformance/scenario/                     the end-to-end scenarios: whole stories told through the public API (test-only package; imports "", rule, io and io/* only, and nothing imports it; goleak TestMain; raced by the race row and, ×20, by the nightly race-stress-scenario)`.
  The `conformance/` line keeps its text with an annotation appended: `*(annotated <the commit's date>: a goleak TestMain, and the nightly race-stress-conformance runs it ×20)*`. The scenario line names `race-stress-scenario` from W1, before the row exists: `docsync` does not read row ids, and the row lands in W2s before PR 2 merges.
- **X2's annotations**: the §3 lines of `internal/validate/`, `internal/event/` and `internal/plan/` keep their text with `*(annotated <the commit's date>: a goleak TestMain, and the nightly race-stress-<pkg> runs it ×20)*` appended.
- **ADR-0001** (`docs/architecture/adr/ADR-0001-module-and-package-layout.md`): a dated annotation naming the scenario package, its import rule and why (a scenario's assertions span the public API, D3), the old text kept.

### 7.6 The coordinator's first W1 commits (`X1`, `X2`), as committed, and `X3`

X1 (`feat(gate): conformance's goleak TestMain, …`) and X2 (`feat(gate): goleak TestMains for internal/validate, internal/event and internal/plan, …`) are committed on the integration branch (settlement 16), each with no map; T2 ran locally before each, T4, the proofs rows and the nightly in CI. The tables below are their path sets as built (`git show --stat`).

**X1, `feat(gate): conformance's goleak TestMain, …`** (`proofs` 13 → 14):

| # | File | Change |
|---|---|---|
| 1 | `conformance/scenario/doc.go` | new (§7.1) |
| 2 | `conformance/scenario/main_test.go` | new, a goleak `TestMain` |
| 3 | `conformance/main_test.go` | new, a goleak `TestMain` |
| 4 | `tools/importcheck/rules.json` | `imports["conformance/scenario"]`; `test_external["conformance/scenario"]` and `test_external["conformance"]`; the note's sentence ("conformance/scenario holds the end-to-end scenarios and imports public packages only, as conformance does; the tests of both may import goleak.") |
| 5 | `gate/registry.json` | `race`: `./conformance/scenario` in `command` and `expected_scope`; `race-stress-conformance` new (`--repeat=20 --timeout=5m ./conformance`, `timeout_s` 480); `proofs`' `min_wants` 13 → 14 |
| 6 | `gate/law.json` | the same on the instruments `race`, `race-stress-conformance` (new), `proofs` |
| 7 | `gate/proofs/drivers/test_racestress_conformance_planted.py` | new (§7.3) |
| 8 | `gate/runner/tests/test_rows_go.py` | `SLOWEST_CI_S["race-stress-conformance"]` (5.7, provisional), the id list, `test_race_stress_conformance_…` |
| 9 | `.github/workflows/nightly.yml` | regenerated |
| 10 | `docs/architecture/ARCHITECTURE.md` | §3's `conformance/scenario/` line and the `conformance/` annotation (`ARCHITECTURE.md:128-129`) |
| 11 | `docs/architecture/adr/ADR-0001-module-and-package-layout.md` | the annotation (§7.5) |

**X2, `feat(gate): goleak TestMains for internal/validate, internal/event and internal/plan, …`** (`proofs` 14 → 17):

| # | File | Change |
|---|---|---|
| 1 | `internal/validate/main_test.go` | new: `package validate_test`, a goleak `TestMain` |
| 2 | `internal/event/main_test.go` | new, the same in `package event_test` |
| 3 | `internal/plan/main_test.go` | new, the same in `package plan_test` |
| 4 | `tools/importcheck/rules.json` | `test_external["internal/validate"]`, `["internal/event"]`, `["internal/plan"]`, each `["go.uber.org/goleak"]` |
| 5 | `tools/archcheck/archcheck_test.go` | `TestImports`' goleak case widened: the tests of `internal/runtime`, `playback`, `validate`, `event` and `plan` may import goleak, their production code may not, and `internal/parser`'s tests may not |
| 6 | `gate/registry.json` | `race-stress-validate` (5m, 480), `race-stress-event` (39m, 2520), `race-stress-plan` (5m, 480) new; `proofs`' `min_wants` 14 → 17; `race-event` unchanged |
| 7 | `gate/law.json` | the same on the three new instruments and `proofs` |
| 8 | `gate/proofs/drivers/test_racestress_validate_planted.py`, `…_event_planted.py`, `…_plan_planted.py` | new (§7.3) |
| 9 | `gate/runner/tests/test_rows_go.py` | `SLOWEST_CI_S` for the three (89, 776, 42: provisional, one local run × 20); the id list; three `assertStressFits` tests |
| 10 | `.github/workflows/nightly.yml` | regenerated |

**The walls commit, as committed** (V3-7): X3 and the stress-wall commit landed as **one** commit, "test(gate): the new nightly race rows' walls from the branch's first nightly (run 47351544949) - …", with six paths: `.github/workflows/nightly.yml`, `docs/architecture/ARCHITECTURE.md` (the §3 annotations of `internal/validate/`, `internal/event/`, `internal/plan/`), `docs/sprints/s1-1c-13-record.md` (the walls), `gate/registry.json` (`race-stress-event` `--timeout=39m` → `50m`, `timeout_s` 2520 → 3180), `gate/runner/tests/test_rows_go.py` (the measured `SLOWEST_CI_S`) and `tools/importcheck/rules.json` (the note's sentence); no `gate/law.json` (the instrument holds no timeout). It fits **no ledger kind** (law excludes `test_rows_go.py` and the workflow; stress wall excludes `rules.json` and `ARCHITECTURE.md`), and that is safe only because it lies in PR 1's range, where `--through W1` walks map commits only; it must never sit in a W2 or W3 range (a dry branch is cut from `main` after PR 1 merges, so it does not). The stress-wall kind stays for PR 2–4's re-measures (§5.12).

### 7.6b The coordinator's W2s commit: `race-stress-scenario`

Right after the first commit that moves a test into `conformance/scenario` — a K5 commit, which the Go commit plan puts in W2s (inferred from the review; the plan is W0's) — whose K5 proof prints the `race-repeat … deferred` line of §2.4.8, and before any other commit of the branch (QA2-20). **Its path set:**

| # | File | Change |
|---|---|---|
| 1 | `gate/registry.json` | `race-stress-scenario` new; `proofs`' `min_wants` +1, derived as in §7.6 (§7.3) |
| 2 | `gate/law.json` | the same on `race-stress-scenario` (new) and `proofs` |
| 3 | `gate/proofs/drivers/test_racestress_scenario_planted.py` | new (§7.3) |
| 4 | `gate/runner/tests/test_rows_go.py` | `SLOWEST_CI_S["race-stress-scenario"]`, the id list, `test_race_stress_scenario_…` (§7.3) |
| 5 | `.github/workflows/nightly.yml` | regenerated |
| 6 | `docs/sprints/s1-1c-13-record.md` | the measured wall and Ms |

The ledger checks that this commit meets the deferral (§2.4.8: a `--repeat` row of count at least 20 and tiers holding `nightly`, whose packages are exactly `./conformance/scenario`).

### 7.6c The coordinator's other commits, and their path sets

For the ledger's kinds (§5.4); each is one commit, no lane file in it.

| Commit | When | Path set |
|---|---|---|
| runtime's tests may import parser, validate and plan ([plan check answer 9](decisions.md#owner-decisions-2026-12-04--s11c-13s-plan-check)) | before G2's first playback → runtime move | `tools/importcheck/rules.json` (`test_imports["internal/runtime"]`), `docs/architecture/ARCHITECTURE.md` (§3 annotation) |
| plan's tests may import clock ([second batch answer 2](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table-the-second-batch)) | before the move of `TestRatePurgeStartsFreshAnchor` | `tools/importcheck/rules.json` (`test_imports["internal/plan"]`), `docs/architecture/ARCHITECTURE.md` |
| — | — | **Order.** §7.6's commit lands before any move into `conformance/` or `conformance/scenario` (the moved tests' binary needs its goleak `TestMain`, else K5's harness check 1 rightly prints `testmain: … after absent`); answer 9's `test_imports` commit lands before G2's first playback → runtime move (the `pbBuild` copy imports `internal/parser` and `internal/validate`); the plan/clock commit before `TestRatePurgeStartsFreshAnchor`'s move; X2 before any move into `internal/validate`, `internal/event` or `internal/plan` (the moved tests' binaries need their goleak `TestMain`). K5 sees no import edge against the rules; `archcheck` does, at T0, so a move landed first is red there. |
| a nets re-anchor (§2.8) | after a lane's commits that stale nets, at the combine | `gate/nets.json`, `docs/sprints/s1-1c-13-renames/X-<n>.json` |
| a coupled row's move or rename (W2s rows) | in place of the lane's commit for a test a `gotest -run` row, a timing entry or a law `go_test` names | a map commit (move or rename kind), proven as any; the registry/law/timing edits ride in its `literals`/`edits` |
| a floor move (settlement 8) | inside every picked lane commit that changes a pytests or proofs row's count | `gate/registry.json`, `gate/law.json` (and the commit's map's integer `edits`), written into the lane's commit as the coordinator picks it (§6.6); not a commit of its own |
| the two naming and cross-import rows turned on (W3s) | the combine of PR 4 | §6 (`gate/registry.json`, `gate/law.json`, the two drivers, the D13 test) |
| the sharded `--prove` job | PR 1 (§5.12's `--commits`/`--collect`) | `gate/ci/generate.py`, the workflow it writes, `gate/ci/tests/…` |

### 7.7 Lane TS, after the commit

TS owns `tools/archcheck/scenariorule_test.go` (new), red first (§8 I):

- `TestScenarioRuleImportsOnlyPublicPackages` loads `../importcheck/rules.json` with `LoadRules` and asserts: `imports["conformance/scenario"]` ⊆ {`""`, `rule`, `io`, `io/*`}; no `test_imports`, `external`, `fences` or `test_fences` entry for it; `test_external["conformance/scenario"]` = `["go.uber.org/goleak"]`. Its failure message: `conformance/scenario may import public packages only (ARCHITECTURE §3, ADR-0001); <what differs>`. The check is a function `scenarioRuleFaults(r *Rules) []string` so the red-first case can run it on a widened copy.
- the import cases through `checkWith` and the real rules (§8 I).

TS edits `rules.json` only if the pinning test shows the coordinator's entry wrong; the file has one owner per wave (the coordinator's X1 lands before TS's test). Size: 1 SP.

### 7.8 What moves into it (the K5 commits, W2s)

`snapshot_test.go` whole, and the scenario parts of `breakit_s3_3_1_test.go`, `expect_s3_3_2_test.go`, `fixround_s3_3_2_test.go` and `recording_test.go` that the table classes as scenarios (D3; answers 4 and 5 keep the replay tests and `imApp`'s five tests where they are). Each lands after §7.6's commit and is a K5 commit (§2.4) with the root helpers it reaches as `copies`; a test whose split is a body change is a `changed` commit first (§2.6), then the move. The first of them is followed at once by §7.6b. The worked case is §2.4.10's.

### 7.9 The W1 lanes (ruling 14's split)

| Lane | Owns | Size |
|---|---|---|
| TG-a | §2.12: the move and rename proofs of `tools/astequal` (the Go loader from TP's v5 pick), the reshape wiring in `wiring.go`, `renamed.go` and `compare.go`, behaviour-preserving (K15, R10b's path), §8 A, K (but K3, K4, K9, K13, K14), B, C, G, H | ≈ 6.75 SP |
| TG-b | §2.12: merges, removals, assertion units, body changes, the covered form; §8 D, E, F, K3, K4, K9, K13, K14 | ≈ 4.25 SP |
| TG-c | §2.12: `reshapes` (§2.3c), R1–R8 | ≈ 1.5 SP |
| TP | §6.7: the shared fixtures with both loaders' v5 delta (its **first** pick), `testlist.py`, the rows (built) | ≈ 5.25 SP |
| TL | §6.7: `testledger.py` and its tests (§5), `mutate.py`'s raw-events change; it reads `gate/testtopics.json` (built) | ≈ 5.75 SP |
| TR | §6.7: the Python proof (§3), the test move and the re-point's equality and imports | ≈ 6.25 SP |
| TS | §7.7 (built, `test(tools/archcheck): conformance/scenario imports public packages only …`) | 1 SP |

TG-a, TR and TL start after TP's fixture commit (TR and TL's plant steps after TP's loader); TG-b after TG-a's dispatch and harness steps. No lane edits `gate/registry.json` or `gate/law.json` (settlement 8). Up to 15 agents at once (the owner's latest limit, recorded in `decisions.md`); one owner per file throughout. **The critical path** (V3-13, V5-12; inferred): TG-a's steps 2–3 (about 2.75 days, with the reshape wiring), then TG-b's steps 1–3 (about 3.75 days; step 3 writes `units.txt`), then TL's plant step (about 1.5 days), so about 8 days with no slack. To keep a margin, TL writes its proof-line parser and `test_proof_lines_golden_parse` in step 1 against lines drafted from §2.6.3's forms, and the test reads TG-b's `units.txt` when it lands, so TL's plant step needs only the plant runs after TG-b's step 3 (about 7.25 days). TR's 6.25 SP runs beside it; every lane stays under the 8-day cap. Files that change hands are sequential, never shared: `rmap.go`, `rmapcheck.go` and `rmap_test.go` (TP → TG-a after TP's v5 pick, V4-8, V5-6), `gate/bench/mutate.py`, `test_mutate_runs.py` and `test_mutate_subtests.py` (TL for the raw-events change; no other W1 lane edits them), the four stubs (TG-a → TG-b) and `reshape.go` (TG-a → TG-c), `gate/testtopics.json` (built by the coordinator's pick in W1; later law commits), `test_rows_py.py` (TP in W1; coordinator registrations in W2s).

## 8. Every case as a named test, in the order to write them

*The Go cases (lettered A–K, by lane TG, with I lane TS's and J lane G2's) come first; the Python and row cases (8.0–8.12, lanes TP and TR) follow. The two groups are written in parallel.*

*Every case is written first and run red against the tree before the code it tests (ground rule 9); "red" names what the test sees before its code lands. Go cases build in-memory sides the way `renamed_test.go` does (`side` values with `exportImporter`), through one new helper in `testmoves_test.go`:*

```go
// moveSides builds a before and an after side from file maps (repo path → source), each with its units as go list
// would give them for the fixture module, the changed paths the two maps differ in, and the tracked paths; the JSON
// files of gate/ a case needs are entries of the maps too.
func moveSides(t *testing.T, before, after map[string]string) (side, side, *token.FileSet)
```

**Order:** A (the loader) → K (dispatch) → B (K3, run patterns, literal tests) → C (K5) → D (merges) → E (removals, covered) → F (body changes, assertions) → G (re-anchor) → H (comment-only, directive lists) → I (the scenario rule, lane TS) → J (the self-running test, lane G2). A, K (but K3, K4, K9), B, C, G and H are lane TG-a's, D, E, F and K3, K4, K9 lane TG-b's (A's fixtures TP's, §1.4; §2.12); the TG break-it runs on A–H's combined build.

### A. The map, version 2 (`tools/astequal/rmap_test.go`; Python twins in §8.0 read the same fixtures)

| # | Test | Red before | Green when |
|---|---|---|---|
| A1 | `TestRenameMapValidFixturesLoad` (existing) over §1.4's `valid/` files | `unknown key "moves"` and the like | every v2 fixture loads |
| A2 | `TestRenameMapInvalidFixturesRefused` (existing) over §1.4's `invalid/` files | messages differ | each message equals its line in `invalid.txt` (the retired `schema-2.json` line gone) |
| A3 | `TestRenameMapCommittedV2MapsLoad` | no test | every map under `docs/sprints/s1-1c-13-renames/` loads with schema 2 and its pattern; a misnamed `G7-1.json` in a temporary copy is named |
| A4 | `TestRenameMapDirDecidesTheSchema` | no `mapDirs` | §1.4's two cross-placed maps refused with their messages |
| A5 | `TestTestObjectPathParses` (`testobject_test.go`) | no parser | `cep_test.fcNew` → {`.`, `cep_test`, `fcNew`, ``}; `conformance/scenario/scenario_test.fcFuncSink.Write` → {`conformance/scenario`, `scenario_test`, `fcFuncSink`, `Write`}; `x` → not ok; `a/b/` → not ok |
| A6 | `TestTestIDParses` | no parser | `go:github.com/vorsar/cep/internal/plan.TestX` → {go, `github.com/vorsar/cep/internal/plan`, `TestX`}; `py:a.B.test_c` → {py, …}; `TestX` → not ok |
| A7 | `TestPyModuleFormIsTellable` | no `isPyModule` | `gate.runner.tests.test_x` → true; `.`, `conformance`, `conformance/scenario`, `gate/proofs`, `a.`, `.a` → false |
| A8 | `TestCommittedSchemaOneMapsStillLoad` (existing `TestRenameMapCommittedMapsLoad`, `rmap_test.go:205`, unchanged) | — (green throughout: the guard against the `checked` narrowing reaching schema 1) | all 79 load |
| A9 | `TestHistoryPathspecsEqualPythons` | no `historyPathspecs` | Go's list equals the literal list of §5.9, the list `rename_map.HISTORY` holds (read from `gate/bench/rename_map.py` by a small AST read of the tuple) |
| A10 | `TestSchemaOneVerdictsUnchanged` (`replay_test.go`) | no dispatcher | for each `valid/` fixture with `"schema": 1` and a fixture side pair, the verdict through `compareRevisionSides`'s branch equals `compareRenamedSides`'s, line for line; the case count pinned (`schemaOneReplayCases`, at least 1), so an empty set is red |

### K. Dispatch (`kinds_test.go`)

| # | Test | Expect |
|---|---|---|
| K1 | `TestMoveOfAWholeFileIsNotRefusedAsUnpaired` | a test file deleted at `from` and added at `to`, both accounted → no `is added or deleted and no files or packages entry pairs it` line; exit 0 (v1 refused it: the line is the red) |
| K2 | `TestMoveAddingAnUnaccountedFileIsRefused` | the same plus an added `x_test.go` holding an unlisted helper → 2, `x_test.go is added or deleted and no files or packages entry pairs it` |
| K3 | `TestRemovalDeletingItsTestsFileIsNotRefusedAsUnpaired` | a removal deleting the file of its only test → 0 |
| K4 | `TestSplitAddingAFileIsNotRefusedAsUnpaired` | a `changed` split putting the successor in a new file → 0 |
| K5 | `TestMoveReorderingTestsIsNotAnOrderRefusal` | a move whose source file's remaining tests change run order only by the moved test's absence → 0 (v1: `package …: Test function order differs`) |
| K6 | `TestMoveChangingAnUnlistedDeclarationDiffers` | a move that also edits an unmoved helper of `from` → 1, `<key> differs` |
| K7 | `TestSchemaTwoRenameTakesTheV1Path` | a schema-2 `go` rename gives the same lines as its schema-1 twin plus `renameV2Checks`' lines |
| K8 | `TestPythonMapReachingAstequalIsRefused` | a Python `moves` map → 2, `a Python map is renamecheck's` |
| K9 | `TestKindCommitChangingProductionIsRefused` | a removal map whose commit edits a production `.go` file → 2, `removal: <path> is not a test file; a removal changes test files only` |
| K10 | `TestBlankImportChangeInAKindCommitDiffers` | a move that drops a `_ "x"` import from an unmoved file → 1 |
| K11 | `TestIntegerFloorEditPairedIsEqual` / `…UnpairedIsRefused` | a move carrying registry and law `min_wants` edits 86 → 85 → 0; the law edit missing → 2, `edits[0]: min_wants of row pytests-runner moves 86 → 85 in gate/registry.json and not in gate/law.json` |
| K12 | `TestIntegerEditAgainstAnotherValueIsRefused` | `from` 86 where the file holds 85 → 2, `edits[0]: gate/registry.json /rows/…/min_wants holds 85, not 86` |

### B. K3 under schema 2, run patterns, literal tests (`runpatterns_test.go`, `literaltests_test.go`, `renamed_test.go` additions)

| # | Test | Expect |
|---|---|---|
| B1 | `TestV2TestRenameOfTheSameKindIsCompared` | v2 map `TestOld → TestNew`, body equal → 0 |
| B2 | `TestV2TestRenameWithABodyChangeDiffers` | the same rename with one statement changed → 1 |
| B3 | `TestV1MapStillRefusesATestRename` | schema 1, the same rename → 2, `renames a test function (go test finds tests by name)` |
| B4 | `TestV2RenameOutOfTheTestNamespaceIsRefused` | `TestX → checkX` → 2, `makes a test out of a helper or a helper out of a test` |
| B5 | `TestV2RenameAcrossTestKindsIsRefused` | `TestX → BenchmarkX` → 2, `changes what kind of test it is` |
| B6 | `TestV2TestMainAndExamplesAreNotRenamed` | `TestMain → TestMainX`, `ExampleNew → ExampleNewApp` → 2 each |
| B7 | `TestV2SubtestLiteralPrintsItsTest` | a `literals` entry inside `TestT`'s `t.Run("old", …)` → 0, `subtest old -> new run by go:<pkg>.TestT` |
| B8 | **`TestRunPatternLiteralLeftStaleIsRefused`** | `TestOld` re-runs itself with `"-test.run=^TestOld$"`; the map renames it with no `literals` entry → 2, `go[0]: the run pattern "-test.run=^TestOld$" at x_test.go:<line> selects TestOld; list its rename in literals` |
| B9 | `TestRunPatternListedSelectsTheRenamedTest` | the same with the `literals` entry → 0 |
| B10 | `TestRunPatternListedButSelectingAnotherSetDiffers` | a prefix pattern, as built: the before literal `^TestOld` listed with the after literal `^TestNe`, which also selects `TestNeighbour` → 1, `run pattern at …: selects [TestNeighbour TestNew], before [TestNew]` |
| B11 | `TestRunPatternFormsAreFound` | the three forms, a `+` chain of constants, and `t.Name()` (not a pattern) |
| B12 | `TestRunPatternThatDoesNotCompileIsNotJudged` | `"-run=("` → 0 with the `not judged` line |
| B13 | `TestLiteralTestKeyNamingTheEnclosingTestIsEqual` | `"test": ["go:<pkg>.TestT"]` for a literal in `TestT` → 0 |
| B14 | `TestLiteralTestKeyNamingAnotherTestIsRefused` | `"test": ["go:<pkg>.TestU"]` → 2, `literals[0]: test names go:<pkg>.TestU; the literal at x_test.go:<line> is run by go:<pkg>.TestT` |
| B15 | `TestLiteralInAPackageTableNamesEveryTestThatRunsIt` | a `var cases = []struct{name string}{{"old"}}` used by `TestA` (in another file) and `TestB` through a helper; `"test": [TestA, TestB]` → 0; `[TestA]` → 2 naming both |
| B16 | `TestLiteralInAHelperReachedThroughAFakeMethodNamesItsTests` | the literal in a method of a fake built by `TestA` → `test` `[TestA]` → 0 |
| B17 | `TestLiteralNoTestReachesWithATestKeyIsRefused` | a literal in a flag's usage string with a `test` key → 2, `no test reaches the literal …` |

### C. K5 (`testmoves_test.go`, `harness_test.go`)

| # | Test | Plan case | Expect |
|---|---|---|---|
| C1 | `TestMoveFromExternalTestPackageWithQualifiersKeptIsEqual` | moves 1 | a `cep_test` test moved to `scenario_test`, its helpers copied, `qualifiers` `{}`, each side's registry giving `race-repeat count=20 tiers=[nightly]` → 0 |
| C2 | `TestMoveOutOfThePackageWithCepQualifiersAddedIsEqual` | moves 1 | a `package cep` test moved with `cep.` added, `{"cep": "cep"}` → 0 |
| C3 | `TestMoveWithOneStatementChangedDiffers` | moves 2 | → 1, `<after path> differs from <before path> moved` |
| C4 | `TestMoveWithAWeakenedHelperCopyDiffers` | moves 3 | the copy of `fcStart` without its `t.Fatalf` → 1 |
| C5 | `TestMoveThatLeavesTheTestBehindDiffers` | moves 4 | → 1, `still declared at . after the move (a duplicate …)` |
| C6 | `TestMoveIntoABinaryWithoutGoleakListsTheHarness` | moves 5 | → 1, `harness . -> <to>: testmain: before goleak.VerifyTestMain(m); after absent` |
| C7 | `TestMoveIntoABinaryThatAddsGoleakIsAllowed` | moves 5's twin | → 0 with `adds goleak's VerifyTestMain (stricter)` |
| C8 | `TestMoveChangingAHarnessDiffers` | — | the commit edits the destination's `TestMain` → 1, `harness <to>: testmain changed in a move commit` |
| C9 | `TestMoveThatLosesItsRepeatRowListsTheRows` | moves 6 | a root test moved to `internal/x`, which held tests before and has no `--repeat` row → 1, `rows …: race-repeat: before [count=20 tiers=[nightly]]; after []` |
| C10 | `TestMoveKeepingItsRowKindsIsEqual` | moves 6's twin | `internal/x` has its own `--repeat=20 --timeout=5m` row → 0 |
| C11 | `TestMoveOfATimedTestMovesItsTimingEntry` | — | a `gate/timing.json` entry moved by a `literals` entry (`"internal/a"` → `"internal/b"`, paired by `renamePairs`) → 0; left behind → 1 |
| C12 | `TestMoveNamedByANetPrintsTheReanchor` | answer 8 | a net naming the moved test, unchanged → 0 with `re-anchor: net <id> names …` |
| C13 | `TestMoveWithAnUnrebasedPathLiteralDiffers` | moves 7 | → 1 |
| C14 | `TestMoveWithARebasedPathLiteralIsEqual` | moves 7's twin | → 0 |
| C15 | `TestMoveReadingTestdataIsRefused` | — | → 2, `… a moved test does not take testdata with it` |
| C16 | `TestMoveCallingADirectoryDependentFunctionIsRefused` | — | `os.Getwd()` → 2 |
| C17 | `TestMoveIntoTheExternalTestPackageKeepingAnUnexportedNameIsRefused` | moves 9 | → 2, `uses the unexported …shard …, which runtime_test cannot reach` |
| C18 | `TestMoveIntoTheExternalTestPackageWithQualifiersOnlyIsEqual` | moves 9's twin | → 0 |
| C19 | `TestMoveIntoTheInternalPackageDroppingQualifiersIsEqual` | — | `playback_test` → `package runtime`, `{"runtime": ""}` → 0 |
| C20 | `TestMoveWithAnUnlistedQualifierChangeIsRefused` | — | → 2 |
| C21 | `TestMoveWithAQualifierThatChangesNothingIsRefused` | — | → 2 |
| C22 | `TestMoveUsingATestDeclarationNeitherMovedNorCopiedIsRefused` | — | → 2 |
| C23 | `TestMoveOfATypeWithoutItsMethodIsRefused` | — | → 2 |
| C24 | `TestCopyWithNoUseLeftIsRefused` | — | → 2 |
| C25 | `TestCopyMadeByAnEarlierMoveIsProvenAgain` · `TestCopyChangingAnExistingToIsRefused` (DV-4) | — | an existing `to` equal before and after, and equal to `from` → 0; the commit changes the existing `to` → 1, `moves[0]: copies[0]: <to> changes in a move commit; a body change first` |
| C26 | `TestMoveOfASelfRunningTestKeepsItsPattern` | — | → 0 |
| C27 | `TestHarnessKeysArePackageRelative` | — | the root's and the scenario package's goleak `TestMain`s print one text → 0 |
| C28 | `TestMoveBetweenTwoPackagesEachWithItsOwnRepeatRowIsEqual` (DQ-1) | — | `race-stress-a` (`./a`), `race-stress-b` (`./b`), each `--repeat=20 --timeout=5m`; a test moved a → b → 0 |
| C29 | `TestMoveOntoAWeakerRepeatRowDiffers` | — | b's `--repeat=5` against a's 20 → 1, `race-repeat` |
| C29a | `TestMoveOntoARepeatRowWithALowerTimeoutIsEqual` | — | a's `--timeout=55m`, b's default 25m, count 20 both → 0 with the `race-repeat timeout: before 55m …, after 25m …` line (playback → runtime's shape) |
| C29b | `TestRowsThatDoNotRunTheTestAreNotCompared` | — | a `gotest -run ^TestBaseline$ ./a` row and a `go`-scope row running `gate/runner/rows/apidiff.py` (a known program that runs no test) over `./a` before only → 0, no item for either; C42's green twin (QA3-15) |
| C30 | `TestMoveOutOfABinaryWithAnUnreadFlagIsEqual` (DQ-5) | — | a has `var update = flag.Bool("update", …)`, the moved test does not read it → 0 |
| C31 | `TestMoveOfATestReadingAFlagTheDestinationLacksIsRefused` | — | the moved test reads `*update`, the flag var neither moved nor copied → 2 (κ: `uses … a test declaration of a that is neither moved nor copied`); copied with another default → 1, `flag update` |
| C32 | `TestMoveOutOfTheHygieneRowsScopeListsTheRows` (DQ-15) | — | a test moved into `bench/x` → 1, `file testhygiene: before [testhygiene]; after []` |
| C33 | `TestPackagePatternsAreExpandedNotMatchedAsText` | — | a row naming `./...` does not hold a `testdata/` or `_x/` directory; a fake `go list` returns the expansion |
| C34 | `TestFirstMoveIntoANewTestPackageDefersItsRepeatRow` | answer 1 | `to` with no test but a goleak `TestMain` before (DV-6) and no `--repeat` row → 0 with `race-repeat … deferred`, the line equal to `testdata/lines/deferred.txt`; `to` holding a test before → 1 |
| C35 | `TestMoveOutOfCoverageScopePrintsIt` | — | a root test moved to `conformance/scenario` → 0 with the `coverage: coverage-inclusion …` line |
| C36 | `TestMoveKeepingADirectiveListIsEqual` / `TestMoveAddingANolintDiffers` | — | an unmoved file gains `//nolint:x` → 1, `directive comments differ` |
| C37 | `TestBareWordEqualToADirectoryIsNotAPath` | the spike | a root test using `"io"` moved to `conformance/scenario` → 0; `"io/x.txt"` (a tracked path) unchanged → 1 |
| C38 | `TestPlaybackMoveIgnoresTheFlagsItDoesNotRead` | the spike | playback's two flags, a moved test reading neither → 0 |
| C39 | `TestMoveOfTestMainIsRefused` (DV-5) | — | `cep_test.TestMain` in `decls` → 2, `moves[0]: decls[0]: TestMain is harness; a move does not move it`; an `init` likewise |
| C40 | `TestMoveOutOfTheCpuRowsPackagesListsTheRows` · `TestMoveKeepingTheCpuRowIsEqual` (QA2-5) | — | a test moved from `internal/x` (a `cpu.py ./internal/...` row) to `.` → 1, `cpu`; to `internal/y` → 0 |
| C41 | `TestCopyUnderABuildConstraintDiffers` (QA2-5) | — | a copy placed in a `//go:build !race` file whose source has none → 1, `harness <path>: build: …` |
| C42 | `TestGoScopeRowWithAnUnknownProgramIsRefused` (QA2-5) | — | a `go`-scope row running `gate/runner/rows/other.py` over `./a` → 2, `rows: <id> runs gate/runner/rows/other.py, which K5 does not know; add it to the item table` |
| C43 | `TestMoveOfAnAbsentDeclarationIsRefused` | — | → 2, `has no object` |
| C44 | `TestMoveOfAProductionDeclarationIsRefused` | — | → 2, `is declared in <file>, not a test file` |
| C45 | `TestMoveOfOneNameOfASharedSpecIsRefused` · `TestMoveOfEveryNameOfASharedSpecIsEqual` | — | → 2, `shares its declaration … move both` · 0 |
| C46 | `TestMoveDeclaredInBothDestinationPackagesIsRefused` | — | → 2 |
| C47 | `TestCopyNotDeclaredAfterDiffers` | — | → 1, `copies[0]: <to> is not declared after the move` |
| C48 | `TestMoveOntoANameTheDestinationDeclaresIsRefused` | — | → 2, `is already declared at …` |
| C49 | `TestQualifierNamingTwoPackagesIsRefused` | — | → 2, `names 2 packages` |
| C50 | `TestMoveRegisteringAFlagTwiceIsRefused` | — | → 2, `flag update is registered twice after the move` |
| C51 | `TestMoveChangingABuildConstraintDiffers` | — | → 1, `build` |
| C52 | `TestMoveOfALawNamedTestMovesItsInstrument` · `…LeavingItsInstrumentDiffers` · `TestMoveOfAGotestRowsTestMovesTheRow` · `…LeavingTheRowDiffers` | — | 0 · 1 · 0 · 1 (`law`, `gotest` items) |
| C53 | `TestMoveFromAnEmbeddingFileIsRefused` | — | → 2, `embeds files; a move cannot carry them` |

The plan check's §6 moves 8 and 11 are Python (§8.2, §8.3). Its §6 moves 10 is case I3 below (archcheck).

### D. Merges (`merges_test.go`)

| # | Test | Plan case | Expect |
|---|---|---|---|
| D1 | `TestMergeOfEqualCopiesIsEqual` | — | `strValue` dropped onto an equal `strV`, callers re-pointed → 0 |
| D2 | `TestMergeWhoseKeptCopyDiffersDiffers` | merges 2 | → 1, `merges[0]: …strValue differs from …strV` |
| D3 | `TestMergeLeavingADroppedCopyDiffers` | — | → 1 |
| D4 | `TestMergeChangingTheKeptCopyDiffers` | — | → 1 |
| D5 | `TestMergeOntoANameACallerShadowsIsRefused` | — | → 2 |
| D6 | `TestMergeOfATypeIsRefused` | — | → 2 |
| D7 | `TestMergeDeletingAFileOfDropsOnlyIsNotRefusedAsUnpaired` | — | → 0 |

### E. Removals (`removals_test.go`, `covered_test.go`)

| # | Test | Plan case | Expect |
|---|---|---|---|
| E1 | `TestRemovedTestAbsentAfterIsEqual` | merges 1 (Go) | `TestDup` listed and gone, its only helper gone too → 0 with `removed with go:…TestDup: <helper key>` and one `touched go:…TestDup <file>:<line>` line per unit of both |
| E2 | `TestTestRemovedWithoutAnEntryDiffers` | merges 1 (Go) | → 1, `<id> is removed and the map does not list it` |
| E3 | `TestRemovedTestStillDeclaredDiffers` | — | → 1 |
| E4 | `TestRemovedIDThatIsNoTestBeforeIsRefused` | — | → 2 |
| E5 | `TestRemovalTakingAHelperOtherTestsUseDiffers` | — | → 1 |
| E6 | `TestCoveredSetUnchangedIsEqual` (`coveredVerdict`) | K2-del covered | → 0 |
| E7 | `TestCoveredSetLosingABlockDiffers` | K2-del covered | → 1, `- <file>:<span>` |
| E8 | `TestCoveredSetUnstableIsRefused` | PQ2-S9 | → 2 |
| E9 | `TestCoveredProfileLineThatDoesNotParseIsRefused` | — | → 2 |
| E10 | `TestCoveredRemovalChangingProductionIsRefused` | — | → 2 |
| E11 | `TestCoveredRunsGoTestTwicePerSide` (adapter, a fake `go` on PATH) | — | the four command lines |
| E12 | `TestRemovalDroppingAnInitIsRefused` (DQ-3) | — | the removal also deletes `func init()` from a test file → 2, `removal: harness <d>: init changes; …` |
| E13 | `TestRemovalDroppingABlankVarIsRefused` (DQ-3) | — | `var _ = register()` deleted → 2 |
| E14 | `TestRemovalDroppingAFakeMethodOtherTestsReachDiffers` | — | the removed test's file holds `fake.Write`; unlisted `TestB` builds a `fake` → 1, naming `TestB` |
| E15 | `TestCoveredWithNoCoveredRemovalIsRefused` | — | → 2, `the map has no Go removal with a covered proof` |
| E16 | `TestCoveredGoTestFailingIsRefused` (a fake `go` exiting 1) | — | → 2, `covered: go test ./<d> at <rev>: exit 1: …` |
| E17 | `TestCoveredRunTimingOutIsRefused` (a fake `go` that sleeps; `runCoveredWith`'s timeout 1 s) | — | → 2, `covered: go test ./<d> at <rev>: timed out after 1s` |

### F. Body changes and assertions (`removals_test.go`, `assertions_test.go`)

| # | Test | Expect |
|---|---|---|
| F1 | `TestBodyChangeOfAListedTestIsAccepted` | the listed test's body differs → 0, `changed <id> (G8-41): plants 1` and its `touched`/`added` lines |
| F2 | `TestBodyChangeOfAnUnlistedTestDiffers` | → 1, `<id> differs and changed does not list it` |
| F3 | `TestBodyChangeTouchingAHelperOtherTestsUseDiffers` | → 1, naming the unlisted user |
| F4 | `TestBodyChangeAddingAHelperOnlyItUsesIsAccepted` | → 0 |
| F5 | `TestSplitListingEveryNewIDIsAccepted` | `TestA` into `TestA1`, `TestA2`, all three listed, `into` on `TestA` → 0 |
| F6 | `TestSplitWithAnUnlistedNewIDDiffers` | → 1 |
| F7 | `TestChangedPlantMissingFromTheCommitIsRefused` | → 2 |
| F8 | `TestBodyChangeInARenameMapDiffers` | → 1 |
| F9 | `TestBodyChangeEditingAnInterfaceCalledFakeMethodDiffers` (DQ-3) | listed `TestA`; the commit edits `fake.Write`; unlisted `TestB` builds a `fake` → 1, naming `TestB` |
| F10 | `TestBodyChangeAddingAnInitIsRefused` (DQ-3) | → 2 |
| F11 | `TestChangedIDGoneAfterWithoutSuccessorsIsRefused` (DQ-4) | `TestA` absent after, no `into` → 2, `… is gone after and names no successors; a test removed is a removed entry` |
| F12 | `TestAssertionCallsAreFound` | table: `t.Errorf`, `t.Fatal` on a `testing.TB`, `b.Fatalf`, `f.Fail`, a helper call `check(t, …)`, one inside `t.Run`'s closure; `fmt.Errorf` and `log.Fatal` are not |
| F13 | `TestAssertionUnitHoldsItsGuard` | `if got != want { t.Fatalf(…) }` and `if false { t.Fatalf(…) }` are different units; the same unit in `TestA` and `TestA2` has one text; a `switch`/`case` and a `range` header are in the guard |
| F14 | `TestSplitDroppingAnAssertionPrintsItTouched` | `TestA`'s three units, `TestA2` takes two → 0 with one `touched go:…TestA <file>:<line>` line (§8.7's `test_changed_split_dropping_an_assertion_without_its_plant_is_named` reads it) |
| F15 | `TestAssertionAddedAfterPrintsAdded` | J2's shape → one `added go:…TestBkEmitOnUnknownStreamCrashesProcess <file>:<line>` line |
| F16 | `TestKeptUnitsArePairedInSourceOrder` | two `if err != nil { t.Fatal(err) }` units before, one after → 0 with one `kept … as …` line and one `touched` line |
| F17 | `TestAHelperThatNeverFailsItsTestIsNoAssertionHelper` | a call of an `rtCeiling`-shaped helper (cleanup only) is no unit, and changing it prints `computation`; a helper calling `t.Fatalf` makes its call a unit |
| F18 | `TestUnitMovedIntoANewHelperIsTouchedAndAdded` | a unit moved from `TestA` into a new helper only `TestA2` reaches → the old unit `touched`, the helper's unit and the call `h(t, …)` `added`, and `computation` printed |
| F19 | `TestChangedComputationAheadOfAKeptUnitPrintsComputation` | `got := f(x)` → `got := g(x)` ahead of an unchanged `if got != want { t.Fatalf(…) }` → 0 with `kept …` and `computation …: 2 statements that are not assertions differ` |
| F20 | `TestChangedComputationBesideATouchedUnitPrintsEveryKeptUnit` (DV-1) | U1 reworded, U2 untouched, `got2 := parse("b")` → `got2 := 2` → 0 with `touched` U1, `added` U1′, `kept` U2, `computation` (the ledger's `test_changed_computation_beside_a_planted_unit_needs_a_plant_on_every_kept_unit` reads it) |
| F21 | `TestStatementsSwappedPrintComputation` (QA2-3) | `send(e1); send(e2)` → `send(e2); send(e1)` ahead of an unchanged unit → `computation` |
| F22 | `TestDroppedRowOfAPackageTablePrintsComputation` (QA2-3) | a package-level `cases` table only the group reaches loses a row, looped without `t.Run` → `computation` |
| F23 | `TestChangedIDAtNeitherSideIsRefused` | → 2, `changed[0]: <id> is at neither side` |
| F24 | `TestIntoNamingNoTestAfterDiffers` | → 1, `changed[0]: into: <id> is not a test after` |
| F25 | `TestMergeOfNearCopiesIntoATablePrintsTouchedAndAddedUnits` (DV-2) | `TestA`, `TestB` merged into a table `TestAB` → each old unit `touched`, the loop's unit `added`, `computation` |
| F26 | `TestReportSpanOfAHelperWithoutTHelperIsPrinted` | a unit calling `check(t, …)` whose body does not begin with `t.Helper()` → ` reported in x_test.go:<from>-<to>`; with it → no span |
| F27 | `TestProofLinesMatchTheGolden` | the printers' lines for F14, F15, F16b, F20, F26, F31, F32, F33, F34 and F36 equal `testdata/lines/units.txt` byte for byte |

A `changed` entry with no `proof` is refused by fixture `invalid/changed-no-proof.json`, one with `"plants": []` by `invalid/changed-no-plants.json` (A2; settlement 13). The plant runs (red before, red after, `added` red after only, the control run, the attribution) are §5.5.4's cases (§8.7).

### G. The re-anchor (`netsreanchor_test.go`)

| # | Test | Expect |
|---|---|---|
| G1 | `TestReanchorOfARenamedTestsNetIsEqual` | a committed `G3-1.json` renames `TestOld → TestNew`; `X-2.json` edits the net's `test` → 0 |
| G2 | `TestReanchorOfAMovedTestsNetIsEqual` | a committed move; the net's `pkg` edited → 0 |
| G3 | `TestReanchorNotARenameOfACommittedMapIsRefused` | → 2 |
| G4 | `TestNetNamingNoTestAfterDiffers` | → 1, `names no test at the after side` |
| G5 | `TestV1MapStillRefusesANetTestEdit` | fixture `invalid/v1-nets-test-field.json` → 2 |
| G6 | `TestReanchorOntoASplitSuccessorIsEqual` (DQ-4) | a committed `changed` with `into` `[TestA, TestA2]`; the net moved to `TestA2` → 0 |
| G7 | `TestReanchorOntoATestOutsideTheSplitIsRefused` (DQ-4) | the net moved to `TestB` → 2 |
| G8 | `TestReanchorFollowsAPairFromBeforeAnEarlierReanchor` | the rename's map is two re-anchors old → 0 |

### H. Comment-only commits and directive lists (`astequal_test.go`, `directivelist_test.go`)

| # | Test | Expect |
|---|---|---|
| H1 | `TestCommentOnlyEditOfATestFileIsEqual` | the plain mode over a `_test.go` file whose comments lost a history id → 0 |
| H2 | `TestDirectiveEditIsNotCommentOnly` | a `//go:build` line changed → 1 |
| H3 | `TestCommentEditInsideAMoveIsNotADifference` | C1 with a comment rewritten in the moved test → 0 |
| H4 | `TestNolintAddedInACommentCommitDiffers` (DQ-8) | the plain mode, a `//nolint:errcheck` added → 1, `directive comments differ` |
| H5 | `TestExampleOutputEditInACommentCommitDiffers` (DA-11) | the plain mode, `// Output: 1` → `// Output: 2` → 1; the output comment deleted → 1 |
| H6 | `TestExampleOutputEditInsideAMoveDiffers` | a moved `Example_embed` with its output edited → 1 |
| H7 | `TestSuppressionMetadataEditDiffers` | `//nolint:x // PERMANENT reason="r" ref=a sprint=S1` → `… sprint=` removed → 1 |
| H8 | `TestReviveDirectiveAddedInACommentCommitDiffers` (QA2-6) | the plain mode, `//revive:disable` added → 1, `directive comments differ` |
| H9 | `TestGeneratedMarkerAddedDiffers` (QA2-6) | `// Code generated by x. DO NOT EDIT.` added → 1; an ordinary comment holding "line " edited → 0 |
| H10 | `TestDirectivePrefixesCoverTheSuppressionPrefilter` (QA2-6) | reads `PREFILTER` from `gate/runner/suppressions.py`; every entry but `fmt:`, `noqa`, `yapf:`, `isort:` has a prefix in `directivePrefixes` (`Code generated` the marker) |

### I. The scenario rule (lane TS, `tools/archcheck/scenariorule_test.go`)

| # | Test | Plan case | Red before | Green when |
|---|---|---|---|---|
| I1 | `TestScenarioRuleImportsOnlyPublicPackages` | scenario 2 | its sub-test `a widened entry is named` runs `scenarioRuleFaults` on the real rules with `internal/playback` appended and expects a fault; red until `scenarioRuleFaults` exists | the committed entry has no fault; the widened copy has exactly `conformance/scenario may import public packages only (ARCHITECTURE §3, ADR-0001); internal/playback is not public` |
| I2 | `TestScenarioTestImportingInternalRuntimeIsRed` | scenario 1 | — | `checkWith` on `conformance/scenario/x_test.go` importing `internal/runtime` → `imports: conformance/scenario may not import internal/runtime` |
| I3 | `TestConformanceTestImportingPlaybackIsRed` | moves 10 | — | the same for `conformance/x_test.go` importing `internal/playback` |
| I4 | `TestScenarioTestImportingTheFacadeAndInmemoryIsGreen` | scenario 3 | — | `cep`, `io/inmemory` and goleak → no finding |
| I5 | `TestScenarioProductionFileImportingGoleakIsRed` | — | — | `conformance/scenario/x.go` importing goleak → `may not import the third-party package` |

I2–I5 pass on the coordinator's commit; they pin it, and each was checked red by planting the import into a copy of the rules without the entry.

### J. The test that re-runs itself (lane G2, `internal/runtime`)

| # | What | Expect |
|---|---|---|
| J1 | `TestChildRanTestSeesOnlyTheNamedTestsRunLine` (`internal/runtime/helpers_test.go`, `package runtime_test`, beside `childRanTest`) | table: `testing: warning: no tests to run\nPASS\n` → false; `=== RUN   TestOther` → false; `=== RUN   TestXY` for `TestX` → false; `=== RUN   TestX` → true. Red: `childRanTest` does not exist |
| J2 | the `added` plant of §2.3a (§5.5.4's runner) | child pattern `^TestNoSuchTest$`: at the parent the parent passes (not caught: the assertion is absent there), at the commit the parent fails `the child ran no test named …`; the control run (no plant) green |
| J3 | B8 above | the stale literal refused |

*The Python and row cases (lanes TP and TR). Each red first (written and run red before its code), each refusal with its green twin. Exit codes are the tool's; "red"/"green" are a row's verdict. The § numbers in "Case" are the plan check's §6 counter-examples. The Go cases are above. Order: 8.0 (TP's fixtures and loader) → 8.1 (testlist) → TR's 8.2–8.6 in parallel with TP's 8.7–8.12.*

### 8.0 The loader twin — `gate/bench/tests/test_rename_map.py` (TP, new; the fixtures run through `test_renamecheck.py`'s `LoadMapTest` unchanged)

| Test | Case | Exit |
|---|---|---|
| `test_committed_v2_maps_load` | every `docs/sprints/s1-1c-13-renames/*.json` loads with schema 2 and its pattern; a misnamed `G7-1.json` in a temporary copy is named | — |
| `test_the_map_directory_decides_the_schema` | a schema-1 map under a temporary `…/s1-1c-13-renames/` and a schema-2 map under `…/s1-1c-12-renames/`, each refused with its message | 2 · 2 |
| `test_each_group_is_named` | `map_group` over one fixture per group, `split` included | — |
| `test_a_python_move_and_a_go_move_are_told_apart` | `from`/`to` `gate.runner.tests.test_x` → Python; `conformance` → Go | — |
| fixtures (through `LoadMapTest`): `valid/v2-removed-with-floor-edits.json`, `valid/v2-changed-split-with-floor-edits.json`, `valid/v2-split-with-inherited-runs.json`, `invalid/changed-no-plants.json` (seam 5), `invalid/v2-floor-edit-not-an-integer.json`, `invalid/v2-floor-edit-on-a-string-field.json` | integer `edits` beside `removed` and `changed` (seam 2), the split group (seam 1) | loads · loads · loads · 2 · 2 · 2 |

### 8.1 The comparer — `gate/bench/tests/test_testlist.py` (TP)

| # | Test | Case | Exit |
|---|---|---|---|
| 1 | `test_canonical_id_keeps_an_import_path_id` · `test_canonical_id_refuses_a_directory_id` | `go:github.com/vorsar/cep/internal/runtime.TestX`; `go:internal/runtime.TestX` | 0 · 2 |
| 2 | `test_renamed_test_with_its_pair_mapped_is_equal` | comparer 1 | 0 |
| 3 | `test_renamed_test_without_its_pair_names_both_ids` | comparer 2 | 1 |
| 4 | `test_two_old_ids_onto_one_new_id_are_refused` | comparer 4 | 2 |
| 5 | `test_mapped_old_id_absent_before_is_refused` | comparer 5 | 2 |
| 6 | `test_test_added_in_a_rename_commit_is_named` | comparer 6 | 1 |
| 7 | `test_go_test_moved_by_a_moves_entry_maps_its_package` · `test_go_test_moved_without_its_entry_is_named` | | 0 · 1 |
| 8 | `test_python_module_moved_maps_every_id_under_it` · `test_renamed_class_holding_tests_maps_its_ids_and_keeps_its_borrowers` | `files` `.py` pair across directories; `Scan → ScanWorld` in place, `Exempt(Scan)`'s inherited ids unchanged | 0 · 0 |
| 9 | `test_removed_inherited_run_with_its_entry_is_equal` · `test_removed_inherited_run_without_its_entry_is_named` | merges 1 (`Exempt(Scan)`) | 0 · 1 |
| 10 | `test_split_listed_with_into_is_equal` · `test_split_without_a_changed_entry_is_named` · `test_changed_and_renamed_id_is_refused` · `test_split_old_id_present_after_without_into_keeping_it_is_named` · `test_split_successor_missing_after_is_named` · `test_into_naming_an_id_the_map_does_not_list_is_refused` | ruling 7 | 0 · 1 · 2 · 1 · 1 · 2 |
| 11 | `test_merge_of_two_tests_into_one_is_equal` · `test_new_test_listed_in_changed_is_equal` | `TestA`, `TestB` into `[TestA]`; J1's shape | 0 · 0 |
| 12 | `test_k3s_literal_renames_one_subtest_is_equal` · `test_same_literal_changed_in_a_second_test_is_named` | comparer 7 | 0 · 1 |
| 13 | `test_k3s_literal_in_a_package_level_table_maps_each_test_that_runs_it` | DA-18's shape | 0 |
| 14 | `test_moved_table_test_running_one_subtest_fewer_is_named` · `test_moved_table_test_with_the_same_subtests_is_equal` | comparer 8 | 1 · 0 |
| 15 | `test_subtest_literal_renamed_in_a_helper_file_is_seen` | `t.Run` in `helpers_test.go`, unmapped then mapped | 1 · 0 |
| 16 | `test_subtest_loop_in_a_support_base_renamed_is_seen` | a `subTest` loop in `support_x.py`'s base | 1 |
| 17 | `test_body_change_dropping_a_table_case_prints_the_lost_subtest` · `test_body_change_keeping_every_case_prints_nothing_lost` | §4.4's split groups | 0 with `lost …` · 0 |
| 18 | `test_go_subtest_names_follow_go_rewrite_and_ordinals` | `"a b"` → `a_b`, `#01` kept through the map | 0 |
| 19 | `test_python_passing_subtests_are_recorded` · `test_python_subtest_dropped_by_a_move_is_named` | `addSubTest` with outcome None | 0 · 1 |
| 20 | `test_a_test_that_fails_at_either_side_exits_2` | | 2 |
| 21 | `test_class_moved_out_of_a_timing_module_id_is_named` | comparer 9 (`StressHarness`) | 1 |
| 22 | `test_timing_module_id_renamed_with_its_module_is_equal` · `test_timing_entry_dropped_is_named` | | 0 · 1 |
| 23 | `test_split_of_a_timed_test_keeping_its_old_id_is_named` · `test_split_with_every_successor_timed_passes` | DQ-4 | 1 · 0 |
| 24 | `test_net_judged_from_the_before_side_while_stale_is_equal` · `test_net_target_gone_after_the_map_is_named` · `test_net_on_a_split_old_id_mapped_to_its_successors_is_equal` | answer 8's window | 0 · 1 · 0 |
| 25 | `test_semantics_checks_module_is_listed` · `test_a_test_removed_from_the_semantics_checks_is_named` | ruling 11 (`docs.language.checks.test_semantics`) | 0 · 1 |
| 26 | `test_no_map_keeps_the_old_comparison` | S1.1c-12's behaviour | 0 / 1 |
| 27 | `test_adapter_go_rename_with_its_map_exits_0` · `test_adapter_python_move_with_its_map_exits_0` *(adapter)* | a temp repo, one commit each | 0, 0 |

### 8.2 The dispatch and paths — `test_renamecheck.py` additions, `gate/bench/tests/test_rename_paths.py` (TR, new)

| Test | Case | Exit |
|---|---|---|
| `test_each_group_selects_its_compare` (`test_renamecheck.py`) | one in-memory map per group; the compare called is the table's | — |
| `test_a_schema_1_map_takes_the_v1_compare_unchanged` | every S1.1c-12 fixture case of `testdata/renamecheck/` re-run: verdicts byte-equal | — |
| `test_a_go_kind_under_renamecheck_is_refused` | a Go `moves` map | 2 |
| `test_run_guard_moved_with_repo_unchanged_is_unequal` · `test_run_guard_moved_with_repo_rebased_is_equal` | moves 8 (`test_run_guard.py` → `gate/tests/`, four then three `dirname()` calls) | 1 · 0 |
| `test_pathlib_parents_index_rebased_is_equal` · `test_pathlib_parents_index_kept_is_unequal` | `Path(__file__).parents[3]` → `[2]` | 0 · 1 |
| `test_testdata_path_follows_its_moved_file_is_equal` | `Path(__file__).parent / "testdata" / "x.json"`, `files` moving the JSON too | 0 |
| `test_module_reading_another_modules_file_follows_its_move_is_equal` | `nets.__file__` | 0 |
| `test_move_to_another_directory_at_the_same_depth_is_equal` | `gate/canary/tests/` → `gate/ci/tests/` | 0 |
| `test_file_used_in_a_form_the_proof_does_not_evaluate_is_refused` | `__file__.rsplit("/", 1)[0]` | 2 |
| `test_path_name_bound_twice_in_a_moved_module_is_refused` | `REPO = …; REPO = …` | 2 |
| `test_move_within_one_directory_keeps_the_old_rule` | S1.1c-12 §3.7 | 0 |
| `test_a_schema_1_map_moving_across_directories_keeps_its_verdict` | the run-guard move under schema 1 | 0 (as at c21d8642) |
| `test_an_empty_init_of_the_new_directory_is_accounted` · `test_an_init_with_code_is_not` | `gate/tests/__init__.py` | 0 · 2 |

### 8.3 Moves and splits — `gate/bench/tests/test_rename_pymoves.py` (TR, new)

| Test | Case | Exit |
|---|---|---|
| `test_copy_into_a_support_module_is_equal` | S4's copy | 0 |
| `test_copy_weakened_on_the_way_is_unequal` | an `assert…` dropped (moves 3, Python) | 1 |
| `test_copy_referring_to_a_name_that_stays_is_refused` | the closure | 2 |
| `test_copy_onto_an_existing_name_is_refused` | | 2 |
| `test_copy_into_another_directory_rebases_its_paths` · `…_with_an_unrebased_path_is_unequal` | §3.2 under a move | 0 · 1 |
| `test_repoint_with_the_definition_deleted_is_equal` | a lane's re-point | 0 |
| `test_repoint_leaving_the_definition_in_place_is_unequal` | moves 4, Python | 1 |
| `test_deleted_definition_still_imported_from_the_test_module_is_unequal` | | 1 |
| `test_support_module_importing_a_test_module_is_refused` | | 2 |
| `test_copy_onto_another_name_is_refused` | `Base` copied as `PythonRowsTest` | 2 |
| `test_rename_in_place_then_copy_keeps_the_new_name` | S4's series: a rename map `Base → PythonRowsTest` in `A` with its importers (rename group, 0), then the copy of `A:PythonRowsTest` (0) | 0 · 0 |
| `test_two_same_named_helpers_renamed_apart_in_place` | `wrapper` in two modules → `files_wrapper`, `go_wrapper` | 0 |
| `test_base_split_is_equal` · `test_base_split_leaving_setup_in_the_test_module_is_refused` · `test_base_split_with_a_changed_method_is_unequal` | | 0 · 2 · 1 |
| `test_inherited_run_removed_by_rebasing_on_a_split_base_is_equal` | `Exempt(Scan)` → `Exempt(support_vulns.Scan)`, its ids `removed` | 0 |
| `test_rebase_dropping_an_own_test_is_unequal` | the borrower's body changes too | 1 |
| `test_inherited_runs_lost_without_removed_entries_are_named` | | 1 |
| `test_removed_inherited_run_the_split_does_not_cause_is_refused` | | 2 |
| `test_test_moved_across_directories_into_a_class_with_another_setup_is_unequal` | comparer 10 | 1 |
| `test_module_moved_out_of_every_pytests_row_is_unequal` | moves 11, the static form (kinds `[pytests]` → `[]`) | 1 |
| `test_module_moved_from_the_runner_tests_to_gate_tests_prints_its_rows` | `pytests: pytests-runner -> pytests` | 0 |
| `test_pyfloor_module_moved_without_its_scope_edit_is_unequal` · `…_with_its_edit_is_equal` | | 1 · 0 |

The run-time form of moves 11 is `gate/runner/tests/test_rows_py.py::…test_a_module_moved_where_no_row_scopes_it_is_named` (red), twin `test_a_module_moved_into_another_rows_scope_passes` (P1's file, W3; listed here for the dry run).

### 8.4 Removals and body changes — `gate/bench/tests/test_rename_pybodies.py` (TR, new)

| Test | Case | Exit |
|---|---|---|
| `test_removed_test_with_its_only_helper_is_equal` | | 0, `removed with …` |
| `test_removed_test_still_defined_is_unequal` | | 1 |
| `test_removal_dropping_a_helper_another_test_uses_is_unequal` | | 1 |
| `test_test_removed_without_an_entry_is_named` | merges 1, Python | 1 |
| `test_removal_changing_setupmodule_is_refused` · `test_removal_dropping_a_module_level_call_is_refused` | ruling 3 | 2 · 2 |
| `test_inherited_run_removed_outside_a_split_is_refused` | | 2 |
| `test_removal_deleting_a_whole_module_with_its_floor_edits_is_equal` | G3-13's shape: `gate/canary/tests/test_breakit_s11c4.py` deleted, `pytests` −1 in registry and law | 0 |
| `test_removal_deleting_a_whole_module_without_a_floor_edit_is_unequal` | the same, no edit | 1, `floors: pytests: …` |
| `test_floor_edit_to_a_count_the_scope_does_not_list_is_unequal` | `to` one off | 1 |
| `test_split_adding_a_module_with_its_floor_edit_is_equal` | a `changed` split into a new test module, `pytests-runner` +1 | 0 |
| `test_changed_test_body_listed_is_equal` | | 0 |
| `test_body_change_outside_the_changed_tests_is_unequal` · `test_unlisted_test_body_changed_is_named` | | 1 · 1 |
| `test_body_change_editing_a_fake_method_another_test_builds_is_unequal` | ruling 3 (a method's references are its class's) | 1 |
| `test_body_change_adding_a_module_level_call_is_refused` · `test_body_change_editing_setup_of_a_class_with_an_unlisted_test_is_refused` | ruling 3 | 2 · 2 |
| `test_split_into_a_new_module_listing_every_test_is_equal` | | 0 |
| `test_body_change_in_a_production_module_is_refused` | | 2 |
| `test_mapped_test_whose_body_changed_is_unequal` | comparer 3, Python (a rename map) | 1 |

### 8.5 Python nets — `gate/bench/tests/test_rename_nets.py` additions (TR; the Python twins of §8's G1–G4)

| Test | Case | Exit |
|---|---|---|
| `test_reanchor_of_a_renamed_python_tests_net_is_equal` | a committed map renames `C.test_a → C.test_b`; the re-anchor edits `py` | 0 |
| `test_reanchor_of_a_moved_python_module_net_is_equal` | a committed `files` move | 0 |
| `test_reanchor_of_a_python_net_onto_an_unmapped_id_is_refused` | | 2 |
| `test_python_net_naming_no_test_after_differs` | a stale net left out | 1 |
| `test_reanchor_onto_a_split_successor_is_equal` · `test_reanchor_onto_a_test_outside_the_split_is_refused` | ruling 7 | 0 · 2 |
| `test_reanchor_go_fields_are_left_to_the_go_proof` | a `test` edit printed, not judged | 0 |
| `test_schema_1_map_still_refuses_a_py_edit` | `field py is not editable in a rename` | 2 |

### 8.6 The K3s `test` key — `test_renamecheck.py` additions (TR)

| Test | Case | Exit |
|---|---|---|
| `test_literal_test_key_naming_its_enclosing_method_is_equal` · `test_literal_test_key_naming_another_test_is_refused` | | 0 · 2 |
| `test_table_literal_test_key_listing_every_test_that_runs_it_is_equal` · `…_missing_one_test_is_refused` | DA-18 | 0 · 2 |
| `test_test_key_on_a_literal_of_a_production_module_is_refused` | | 2 |

### 8.7 The ledger — `gate/bench/tests/test_testledger.py` (TL, new)

| Test | Case | Exit |
|---|---|---|
| `test_complete_sidecar_view_maps_and_commits_exit_0` | green | 0 |
| `test_sidecar_row_of_an_unknown_kind_is_refused` · `…_missing_a_field_…` · `test_sidecar_key_listed_twice_is_refused` · `test_sidecar_proof_build_not_a_commit_id_is_refused` | §5.1 | 2 ×4 |
| `test_finding_id_universe_counts` | G3 258, G4 234, G8 122, G7 169, carried 30, forward 57 | — |
| `test_missing_id_is_named`, `test_doubled_id_is_named`, `test_fixed_by_a_row_that_does_not_list_it_is_named`, `test_rejected_without_a_reason_is_named`, `test_g7_id_in_tests_without_a_disposition_is_named` · `test_comment_row_beyond_g7_with_no_ids_needs_no_disposition` | §5.2 | 1 ×5 · 0 |
| `test_view_not_rendered_from_the_sidecar_is_named` · `test_rendered_view_passes` | check 2 | 1 · 0 |
| `test_sidecar_rename_without_a_map_is_named`, `test_map_rename_not_in_the_sidecar_is_named`, `test_subtest_row_without_its_literal_is_named`, `test_removed_row_without_its_entry_is_named`, `test_changed_row_without_its_entry_is_named`, `test_split_successors_not_the_maps_into_are_named`, `test_helper_merge_without_its_entry_is_named`, `test_repoint_helper_without_its_entry_is_named` | check 3 | 1 ×8 |
| `test_commit_of_no_known_kind_is_named` · `test_commit_adding_two_maps_is_named` · `test_body_change_commit_with_another_path_is_named` | §5.4 | 1 ×3 |
| `test_reanchor_commit_with_its_map_is_its_own_kind` · `test_reanchor_commit_runs_both_proofs` | DQ-11; a fake proof binary and renamecheck recording argv | 0 · 0 |
| `test_row_registration_commit_passes` · `test_driver_edit_outside_a_registration_is_named` | DQ-11 | 0 · 1 |
| `test_turn_on_swapping_row_spec_only_passes` · `test_turn_on_changing_a_driver_beyond_row_spec_is_named` | DA-8 | 0 · 1 |
| `test_docs_commit_passes` · `test_marker_commit_passes` · `test_law_commit_passes` · `test_topics_edit_is_a_law_commit` | | 0 ×4 |
| `test_plant_file_unknown_key_is_refused` · `test_added_plant_with_a_before_target_is_refused` · `test_plant_without_before_and_not_added_is_refused` | §5.5.1 | 2 ×3 |
| `test_changed_split_dropping_an_assertion_without_its_plant_is_named` | DQ-2 | 1 |
| `test_changed_plant_targeting_another_test_after_is_named` | DQ-2 | 1 |
| `test_changed_plant_whose_target_is_red_without_it_is_named` | DQ-2, the control | 1 |
| `test_plant_in_a_test_file_is_refused` · `test_added_plant_in_the_test_file_holding_its_assertion_passes` | DQ-2 | 2 · 0 |
| `test_added_plant_caught_before_is_named` · `test_added_plant_red_after_only_passes` | decision 2; J2's twin | 1 · 0 |
| `test_added_plant_on_an_assertion_present_before_is_named` | a weakened assertion relabelled added | 1 |
| `test_added_assertion_without_a_plant_is_named` | | 1 |
| `test_lost_subtest_without_a_plant_is_named` · `test_body_change_with_nothing_to_cover_and_one_plant_on_a_kept_unit_passes` | ruling 6; settlement 13 | 1 · 0 |
| `test_changed_computation_beside_a_planted_unit_needs_a_plant_on_every_kept_unit` · `…_with_every_kept_unit_planted_passes` | DV-1 (F20's lines from a fake proof binary); Python twin `test_python_changed_computation_needs_a_plant_on_every_kept_unit` | 1 · 0 |
| `test_reshaped_assertion_covered_by_its_successor_plant_passes` · `test_successor_naming_an_unchanged_unit_is_named` · `test_merge_of_near_copies_into_a_table_is_proven_by_successor_plants` | DV-2 | 0 · 1 · 0 |
| `test_plant_red_by_a_panic_is_named` · `test_plant_caught_before_at_another_line_is_named` · `test_plant_caught_at_its_line_through_a_helper_span_passes` · `test_two_plants_with_one_mutation_are_named` · `test_inherited_runs_sharing_one_assertion_and_mutation_pass` | DV-12, QA2-2 | 1 · 1 · 0 · 1 · 0 |
| `test_removed_plant_after_target_in_another_package_is_named` · `test_removed_covered_entry_needs_no_plant` | DV-12, DV-11 | 1 · 0 |
| `test_added_plant_parent_run_uses_parent_find_when_find_is_absent` · `test_added_plant_with_neither_find_at_the_parent_is_named` | settlement 18 | 0 · 1 |
| `test_assert_raises_body_changed_is_touched` · `test_assert_raises_body_unchanged_is_kept` | QA2-4 | — |
| `test_proof_lines_golden_parse` · `test_deferred_line_that_does_not_parse_is_refused` · `test_two_deferrals_in_one_commit_need_both_rows` · `test_deferral_met_across_a_slice_boundary_passes` | QA2-7 | — · 2 · 1 · 0 |
| `test_deferred_first_move_followed_by_its_registration_passes` · `test_deferred_first_move_followed_by_another_commit_is_named` · `test_deferred_first_move_registering_a_weaker_row_is_named` · `test_deferred_first_move_as_the_last_commit_is_named` · `test_deferral_read_across_a_slice_boundary` | settlement 14 (a fake proof binary printing the `deferred` line) | 0 · 1 · 1 · 1 · 1 |
| `test_python_assertion_units_include_the_guard` | `if x: self.assertEqual(…)` with `x` changed → touched | — |
| `test_removed_run_with_plants_caught_before_and_after_passes` · `test_removed_plant_not_caught_by_a_remaining_test_is_named` | merges 1, merges 3 | 0 · 1 |
| `test_removed_covered_set_unchanged_passes` · `test_removed_covered_set_changed_is_named` · `test_removed_covered_set_unstable_is_named` | §5.6, two runs per side | 0 · 1 · 1 |
| `test_go_covered_removal_runs_astequal_covered` | a fake proof binary recording argv | 0 |
| `test_comment_only_go_commit_runs_the_plain_mode_and_passes` · `…_whose_plain_mode_exits_1_is_named` · `…_exits_2_is_named` | §5.7 | 0 · 1 · 1 |
| `test_docstring_only_python_commit_passes` · `test_docstring_change_in_a_module_that_reads_docstrings_is_named` · `test_python_noqa_comment_changed_is_named` | §5.7 | 0 · 1 · 1 |
| `test_go_self_rerun_pattern_left_stale_is_named` · `test_go_self_rerun_pattern_renamed_passes` | `breakit_test.go:89` | 1 · 0 |
| `test_go_test_name_left_in_a_python_fixture_string_is_named` · `…_kept_…_passes` | `test_nets.py:34` | 1 · 0 |
| `test_python_driver_running_a_renamed_module_by_dotted_id_is_named` · `…_new_dotted_id_passes` | `test_pyfloor.py:16` | 1 · 0 |
| `test_canary_pin_id_left_on_a_renamed_method_is_named` | `gate/canary/pin_tests.json` | 1 |
| `test_moved_go_test_with_its_old_package_on_the_same_line_is_named` | `regen.py:248` | 1 |
| `test_registry_run_pattern_naming_a_split_old_id_is_named` | DQ-4 | 1 |
| `test_stale_net_selector_before_the_reanchor_passes` · `…_after_the_reanchor_is_named` | answer 8 | 0 · 1 |
| `test_old_test_name_planted_in_testing_md_is_named` · `test_old_test_name_in_a_sprint_record_passes` | history set 1 | 1 · 0 |
| `test_old_test_name_in_an_adr_without_an_annotation_is_named` · `…_with_its_annotation_passes` | the annotated set | 1 · 0 |
| `test_the_history_set_is_the_approved_list` | §5.9, with the fixtures `invalid/checked-live-doc.json` and `valid/v1-checked-live-doc-still-loads.json` (history set 2) | — |
| `test_test_file_without_a_row_is_named`, `test_head_id_not_the_tables_new_id_is_named`, `test_breakit_test_go_named_for_no_file_or_topic_is_named` · `test_file_named_for_its_production_file_passes`, `test_file_named_for_a_listed_topic_passes`, `test_helpers_test_go_passes` | §5.10 | 1 ×3 · 0 ×3 |
| `test_sidecar_topics_not_the_topics_file_are_named` | ruling 18 | 1 |
| `test_comment_history_ids_are_listed_and_exit_0` · `test_comment_ids_skip_the_suppression_grammar` · `test_comment_ids_since_the_record_print_only_new_hits` | §5.11 | 0 · 0 (0 hits on `//nolint:x // PERMANENT reason="…" ref=G3-1 sprint=S1.1c-5`) · 0 |
| `test_slice_bounds_tile_the_range` | `slice_bounds(k, 8, n)` for n 0, 7, 8, 123 | — |
| `test_collect_of_a_complete_tiling_passes` · `test_collect_with_a_gap_between_slices_is_named` · `test_collect_with_overlapping_slices_is_named` · `test_collect_for_another_head_is_named` · `test_collect_with_another_proof_build_is_named` · `test_collect_with_a_modified_build_is_named` · `test_collect_before_the_proof_build_is_recorded_is_named` | §5.12 | 0 · 1 ×6 |
| `test_prove_reads_the_whole_range_for_a_deferred_net_hit` | a slice holding only the re-anchor still sees the lane commit's hit | 1 |
| `TreeNames.test_every_test_file_is_named_for_a_module_or_a_listed_topic` · `TreeNames.test_every_topic_names_a_tracked_test_file` | added by the turn-on commit, red first; the topics file's schema stays `test_testnames_schema.py`'s | — |

### 8.8 The naming tool — `gate/runner/tests/test_testnames.py` and `test_testnames_rule.py` (TP; built)

| Test | Case |
|---|---|
| golden rows (via `test_every_golden_name_gets_the_verdict_its_row_names`) | `TestRuleClock_D1_NoSealedInstant` → decision id; `TestVSCF1PragmaUnchanged` → review id with a digit; `vscRule` → prefix; `test_pr3_case`, `test_f1_feeds` → review id with a digit; `Fix` → review word alone; green `test_the_refusal_names_the_fix`, `TestUTF8Decodes`, `TestInt64Range` |
| `test_support_modules_are_in_scope` (golden `scope` rows) | `gate/x/tests/support_rows.py`, `gate/proofs/drivers/support.py` in; `gate/x/tests/testdata/support.py` out |
| `test_main_exits_1_on_a_hit` · `test_main_exits_0_on_a_clean_tree` · `test_report_keeps_exit_0_with_hits` | the failing exit (built) |
| `gate/runner/tests/test_testnames_rule.py`: `WordList.test_every_token_of_the_naming_rule_is_matched` · `WordList.test_a_word_list_without_one_prefix_misses_its_sample` | built (§6.1's pin): the second drops each prefix in turn (a subtest each) and expects exactly `MISSED_WITHOUT[prefix]` (`["cn_world"]` without `cn`; `["bk_world", "BkWorld"]` without `bk`) |

### 8.8b The naming row's wrapper — `gate/runner/tests/test_rows_testnames.py` (TP; built, `feat(gate): the testnames row's wrapper …`)

| Test | Case | Verdict |
|---|---|---|
| `test_the_row_reads_every_file_of_its_scope` | clean files | green, `covered` the files read |
| `test_every_hit_is_named_in_the_tools_order` | hits in two files | red, the hit lines in the tool's order, no count line |
| `test_a_file_that_does_not_parse_is_one_failure_line_and_covers_nothing` | a Python file that does not parse | red, one line, `covered 0` |
| `test_a_listed_file_that_cannot_be_read_is_named_and_not_counted` | an unreadable listed file | red, `<path>: cannot be read: <strerror>` first, not counted |
| `test_a_word_list_the_tool_refuses_is_one_failure_line_and_covers_nothing` | a refused word list | red, one line, `covered 0` |

### 8.9 The `testnames` row's plants — `gate/proofs/drivers/test_testnames_planted.py` (10 cases)

| Case | Plant | Verdict |
|---|---|---|
| `test_a_go_file_named_for_a_sprint_is_red` | `internal/x/breakit_s3_2_test.go` (`package x`, one clean test) | red, `…:1: file breakit_s3_2: review step, sprint id` |
| `test_a_go_test_named_for_a_wave_and_lane_is_red` | `func TestW2LaneX(t *testing.T) {}` | red |
| `test_a_go_helper_named_for_a_review_role_is_red` | `func bkStr() string` in a `_test.go` file | red |
| `test_a_python_method_named_for_a_pull_request_is_red` | `def test_pr3_case(self)` | red |
| `test_a_python_class_named_fix_is_red` | `class Fix(unittest.TestCase)` | red |
| `test_a_python_helper_named_for_a_review_id_is_red` | module-level `def _qb3_world()` in a test module | red |
| `test_a_python_module_named_for_a_lane_is_red` | `gate/x/tests/test_f1_feed.py` | red |
| `test_a_support_module_holding_a_history_named_class_is_red` | `gate/x/tests/support_world.py` with `class BkWorld` | red |
| `test_a_sprint_id_as_data_inside_a_body_is_green` | Go `t.Log("S1.1c-13")` and a const inside a function; Python `"s1_1c_13"` inside a method | green, `covered <n>` |
| `test_a_staged_history_named_file_is_refused_at_t0` | the Go file plant staged, `world.run(tier="T0")` | red at T0 |

### 8.10 The cross-import row — `gate/runner/tests/test_rows_testimports.py` (TP, new; built) and its plants

Built (`feat(gate): the testimports row's wrapper …`, `test(gate): the testimports row's planted driver …`), 22 tests in two classes.

| Test (class `Forms`, the pure functions) | Form | Verdict |
|---|---|---|
| `test_from_a_test_module_import_a_name_is_named` | `from gate.runner.tests.test_x import Y` | red |
| `test_from_a_tests_package_import_a_test_module_is_named` | `from gate.runner.tests import test_x` | red |
| `test_import_a_test_module_as_an_alias_is_named` | `import gate.runner.tests.test_x as tr` | red |
| `test_import_of_a_test_module_is_named` | `import gate.runner.tests.test_x` | red |
| `test_relative_import_of_a_test_module_is_named` · `test_a_relative_import_of_a_support_module_passes` | `from .test_x import Y`, `from . import test_x`; `from .support_x import Y` | red · green |
| `test_support_module_importing_a_test_module_is_named` | `support_x.py`: `from gate.runner.tests.test_y import Z` | red |
| `test_import_module_of_a_constant_test_name_is_named` · `test_import_module_of_a_folded_constant_is_named` · `test_import_module_of_an_f_string_of_constants_is_named` | `importlib.import_module("gate.runner.tests.test_x")`; `"gate.runner.tests." + "test_x"`; an f-string of constants | red ×3 |
| `test_dunder_import_of_a_constant_test_name_is_named` | `__import__("gate.runner.tests.test_x")` | red |
| `test_a_loader_of_a_test_file_is_named` | `spec_from_file_location`, `SourceFileLoader` on a `test_*.py` path | red |
| `test_runpy_of_a_test_module_is_named` | `runpy.run_path`, `runpy.run_module` | red |
| `test_import_from_a_support_module_passes` · `test_dynamic_imports_of_constant_support_names_pass` | `from gate.runner.tests.support_rows import Base`; the dynamic forms on support names | green · green |
| `test_import_module_of_a_computed_name_is_not_judged` | `importlib.import_module(".".join(parts))` | green |
| `test_a_file_that_does_not_parse_is_named_with_its_line` · `test_an_invalid_escape_is_not_a_parse_failure` | a SyntaxError; a `SyntaxWarning`-only escape | the parse line · no line |

| Test (class `Wrapper`, the row through `main`) | Verdict |
|---|---|
| `test_the_row_reads_every_file_of_its_scope` | green, `covered` the files read |
| `test_every_hit_is_named_in_order` | red, the lines sorted |
| `test_a_file_that_does_not_parse_is_red` | red, `<path>: does not parse: <msg> (line <n>)` |
| `test_a_listed_file_that_cannot_be_read_is_red_and_not_counted` | red, `<path>: cannot be read: <strerror>`, not counted |

`gate/proofs/drivers/test_testimports_planted.py` (7 cases, built): `test_from_a_test_module_import_a_name_is_red`, `test_from_a_tests_package_import_a_test_module_is_red`, `test_import_a_test_module_as_an_alias_is_red`, `test_relative_import_of_a_test_module_is_red`, `test_support_module_importing_a_test_module_is_red`, `test_import_module_of_a_constant_test_name_is_red` (each red with the failure line exactly) and `test_an_import_from_a_support_module_is_green` (`covered <n>`); the row read from its literal `ROW_SPEC` until the turn-on.

### 8.11 The fuzz seeds — `gate/runner/tests/test_rows_gofuzz_corpus.py` (TP, new; built)

Built (`feat(gate): the fuzz seed check …`), 14 tests in three classes; a module of its own, so it moved `pytests-runner` 86 → 87 (v1 put the cases in `test_rows_gofuzz.py`).

| Test | Case | Verdict |
|---|---|---|
| `SeedCheck.test_seed_directory_left_after_its_target_was_renamed_is_named` | fuzz seeds 1 (`FuzzDecode/` left after `FuzzDecodeEvent`), real go in a module of the test's own | `internal/event/testdata/fuzz/FuzzDecode: no fuzz target FuzzDecode in ./internal/event; rename the seed directory with its target` |
| `SeedCheck.test_seed_directory_renamed_with_its_target_passes` | fuzz seeds 2 | none |
| `SeedCheck.test_seed_directory_in_a_package_with_no_fuzz_target_is_named` · `…_with_no_test_file_is_named` | | the same line · the same line |
| `SeedCheck.test_a_package_go_cannot_list_is_named_with_the_reason` | a `_test.go` file that does not parse | `./internal/event: go test -list exit 1: internal/event/event_test.go:5:…` |
| `SeedCheck.test_no_seed_directory_is_a_failure_as_zero_is` | no tracked seed | `[NO_SEEDS]` |
| `RealTree.test_every_seed_directory_names_a_fuzz_target_of_its_package` | the repository at the checked-out commit, `go test -list '^Fuzz'` | none |
| `SeedTargets.test_a_seed_file_names_its_package_directory_and_its_target` · `test_no_seed_file_gives_no_package` · `test_every_missing_target_is_named_in_sorted_order` · `test_every_listed_target_names_nothing` | `seed_targets`, `missing_targets` | — |
| `SeedTargets.test_a_root_seed_directory_is_named_with_the_root_as_dot` (to add: the code renders the root `testdata/fuzz/X: no fuzz target X in .; rename the seed directory with its target`, and no case pins it yet) | the root package | the line |
| `SeedTargets.test_the_names_go_lists_before_its_ok_line_are_read` · `test_a_package_with_no_test_files_lists_no_name` · `test_a_line_go_test_list_does_not_print_is_refused` | `listed_names`' strict parse | a set · empty · `ValueError` |

### 8.12 The pytests rows' support names — `gate/runner/tests/test_rows_py.py` (TP, W1; built)

| Test | Case | Verdict |
|---|---|---|
| `test_a_support_module_with_a_topic_is_allowed_in_tests` | `gate/x/tests/support_rows.py` | green |
| `test_another_helper_module_in_tests_is_named` | `gate/x/tests/helpers.py` | red, the new message |
| `test_a_support_name_without_a_snake_case_topic_is_named` | `support-.py`, `support_.py`, `support_Rows.py` | red ×3 |

### 8.13 The arms v2 left without a case (QA2-9), and the laters taken

Each is written red first by the lane that owns its file (ground rule 9). The Go K5 arms are C39–C53, the covered arms E15–E17, the body-change arms F23–F24, the map's type and duplicate arms §1.4's fixtures (A2).

| Lane, file | Test | Case | Exit |
|---|---|---|---|
| TR, `test_rename_pybodies.py` | `test_removed_id_not_a_test_before_is_refused` | §3.5 item 1 | 2 |
| TR, `test_rename_pybodies.py` | `test_changed_id_at_neither_side_is_refused` | §3.6 item 1 | 2 |
| TR, `test_rename_pybodies.py` | `test_removal_with_plant_files_is_not_refused_as_unpaired` · `test_body_change_with_plant_files_is_not_refused_as_unpaired` | settlement 19 | 0 · 0 |
| TR, `test_rename_pymoves.py` | `test_two_rows_of_one_kind_running_a_module_are_named` | §3.7 | 1 |
| TL, `test_testledger.py` | `test_row_registration_landing_in_another_sprint_is_named` | §5.4 | 1 |
| TL, `test_testledger.py` | `test_row_registration_changing_an_existing_row_is_named` · `test_row_registration_widening_race_and_moving_the_proofs_floor_passes` · `test_row_registration_of_a_non_blocking_stress_row_is_named` | DV-7 | 1 · 0 · 1 |
| TL, `test_testledger.py` | `test_stress_wall_commit_passes` · `test_stress_wall_commit_changing_a_command_beyond_its_timeout_is_named` | QA2-11 | 0 · 1 |
| TL, `test_testledger.py` | `test_law_commit_dropping_a_timed_test_from_gate_timing_json_is_named` · `test_law_commit_moving_a_timing_entry_with_its_test_passes` | DV-14 | 1 · 0 |
| TL, `test_testledger.py` | `test_turn_on_adding_more_than_tree_names_to_the_ledger_tests_is_named` · `test_turn_on_listing_ids_beyond_tree_names_is_named` | §5.4 turn-on | 1 · 1 |
| TL, `test_testledger.py` | `test_plant_before_target_outside_the_old_ids_is_named` · `test_plant_on_a_unit_the_change_does_not_touch_is_named` · `test_plant_file_absent_at_the_commit_is_named` | §5.5.3 | 1 · 1 · 1 |
| TL, `test_testledger.py` | `test_collect_of_a_body_change_without_its_plant_runs_is_named` · `test_collect_of_a_move_without_testlist_is_named` | QA2-8 | 1 · 1 |
| TL, `test_testledger.py` | `test_dry_rows_mode_judges_only_the_sampled_rows` · `test_dry_negative_row_with_its_expected_finding_passes` · `test_dry_negative_row_without_its_finding_is_named` | QA2-8 | 0 · 0 · 1 |
| TL, `test_testledger.py` | `test_comment_commits_mode_proves_each_comment_commit_and_lists_the_others` · `…_with_a_directive_changed_is_named` | QA2-12 | 0 · 1 |
| TP, `test_testlist.py` | `test_subtest_loop_in_a_support_base_renamed_with_its_literal_is_equal` | §8.1 #16's green twin | 0 |
| TP, `test_rows_gofuzz_corpus.py` | `SeedTargets.test_a_line_after_the_closing_line_is_refused` · `SeedTargets.test_a_question_line_after_names_is_refused` | `listed_names`' two arms | `ValueError` ×2 |
| TP, `test_rows_gofuzz_corpus.py` | `SeedCheck.test_a_listing_go_prints_out_of_form_is_named` (a fake `go` on PATH printing a stray line) | `./<dir>: go test -list: <message>` | the line |
| TP, `test_rows_gofuzz_corpus.py` | `SeedCheck.test_a_root_seed_directory_without_its_target_is_named` (real go, a module of the test's own with a root seed) | `testdata/fuzz/X: no fuzz target X in .; rename the seed directory with its target` | the line |
| TP, `test_rows_testimports.py` | `test_dunder_import_with_a_fromlist_of_a_test_module_is_named` (QA2-14) | `__import__("gate.x.tests", fromlist=["test_y"])`: `_dynamic` reads `fromlist` too | red |
| TP, `test_testimports_planted.py` | `test_a_staged_test_module_import_is_refused_at_t0` (QA2-14; the instrument's `cases` 7 → 8 at the turn-on) | T0 | red |
| TP, `test_testnames_rule.py` | `WordList.test_the_prefixes_are_the_rules_alternatives` (QA2-15) | `PREFIXES` equals the prefix rule's alternatives in `gate/testnames.json` | — |
| TG-a, `replay_test.go` | A10 pins its case count (QA2-16): `schemaOneReplayCases` equals the number of `valid/` schema-1 fixtures with a side pair, and is at least 1 | — | — |

Left as later (not in W1): a Go type and a Go method plant in the naming driver (QA2-15).

### 8.14 The cases v4 adds (V3-1–V3-14, QA3-1–QA3-22)

Each red first by the lane that owns its file.

| Lane, file | Test | Case | Exit |
|---|---|---|---|
| TG-b, `assertions_test.go` | F28 `TestBreakBeforeAKeptUnitPrintsComputation` | `continue` added at the top of a loop body ahead of a kept unit (V3-1) | `computation` |
| TG-b, `assertions_test.go` | F28b `TestAssertionRewordedAloneDoesNotPrintComputation` · `…InsideATRunClosure…` | a reworded assertion, alone and inside `t.Run`'s closure, the rest unchanged (QA3-11's green twin; the literal's body is a placeholder) | no `computation` ×2 |
| TG-b, `assertions_test.go` | F29 `TestStatementMovedIntoABranchPrintsComputation` | `rt.Send(good)` moved into `if verbose { … }` (V3-1's counter-example) | `computation` |
| TG-b, `assertions_test.go` | F30 `TestCaseListChangedPrintsComputation` | `case fast:` → `case slow:` | `computation` |
| TG-b, `assertions_test.go` | F16b `TestKeptUnitsPairWithAnySameTextUnitAfter` | two `if err != nil { t.Fatal(err) }` units, the successors' id order reversed (V3-4) | `kept … as <line>,<line>` |
| TG-b, `assertions_test.go` | F33 `TestKeptUnitBeforeTheFirstChangeNeedsNoPlant` · `…InsideALoopHoldingTheChangeNeedsOne` · `…InADeferNeedsOne` | the cut (V3-2) | `(before the first change)` · no mark · no mark |
| TG-b, `assertions_test.go` | F31 `TestExampleOutputIsItsUnit` · F32 `TestTestWithNoAssertionIsItsOwnUnit` | QA3-13 | a unit each |
| TL, `test_testledger.py` | `test_wait_until_call_is_a_unit_caught_by_its_wait_timeout` · `test_wait_until_unit_red_by_another_error_is_named` · `test_check_helpers_are_the_pinned_list` · `test_cleanup_change_counts_where_it_runs` · `test_cleanup_registered_in_a_subtest_counts_at_the_methods_end` (v5: a kept unit after the `with self.subTest` block, before the method's end, needs no plant; V4-14, QA4-6) · `test_kept_unit_after_a_call_into_a_changed_helper_needs_a_plant` | the plant inventory's check helpers and readings | 0 · 1 · — · 0 · 0 · 1 |
| TG-b, `assertions_test.go` | F34 `TestDeferredChangeCountsAfterEveryUnit` · F35 `TestCallIntoAChangedHelperCountsAsTheDifference` | the readings, Go | `(before the first change)` · no mark |
| TG-a, `testmoves_test.go` | `TestDeferredLineMatchesTheGolden` | `deferred.txt` (V3-11) | — |
| TG-a, `kinds_test.go` | K13 `TestRemovalAndBodyChangeWithTheirPlantFilesAreNotRefusedAsUnpaired` · K14 `TestUnnamedFileUnderThePlantsDirectoryIsRefusedAsUnpaired` | QA3-10 | 0 · 2 |
| TG-a, `testmoves_test.go` | C8b `TestMoveDeletingAnInitAtTheSourceDiffers` · C41b `TestCopyUnderTheSameConstraintAsItsSourceIsEqual` | QA3-16 | 1 · 0 |
| TR, `test_rename_pybodies.py` | `test_unnamed_plant_directory_file_is_refused_as_unpaired` | QA3-10 | 2 |
| TL, `test_testledger.py` | `test_python_break_before_a_kept_unit_changes_the_sequence` · `test_python_statement_moved_into_a_branch_changes_the_sequence` · `test_python_else_clause_changed_changes_the_sequence` · `test_python_swapped_statements_need_kept_plants` · `test_python_dropped_row_of_a_module_table_needs_kept_plants` · `test_python_changed_computation_with_every_kept_unit_planted_passes` · `test_python_helper_that_never_asserts_is_no_unit` · `test_python_statements_under_assert_raises_belong_to_the_unit` · `test_python_test_with_no_assertion_is_its_own_unit` | V3-1, V3-5, QA3-11, QA3-13, QA3-16 | — |
| TL, `test_testledger.py` | `test_lost_subtest_plant_caught_in_its_subtest_passes` · `test_lost_subtest_plant_failing_in_another_subtest_is_named` · `test_table_case_plant_after_in_its_subtest_passes` · `…in_another_subtest_is_named` | QA3-1; the table-case `after` subtest | 0 · 1 · 0 · 1 |
| TL, `test_testledger.py` | `test_successor_plant_red_after_elsewhere_is_named` · `test_kept_plant_red_after_at_another_line_is_named` · `test_added_plant_red_at_the_commit_elsewhere_is_named` · `test_python_plant_red_by_an_error_is_named` · `test_failed_at_reads_a_child_failure_inside_the_parents_message` · `test_failed_at_ignores_panic_stack_lines` · `test_failed_at_strips_the_worktree_prefix` · `test_self_run_added_plant_needs_the_parents_own_line` · `test_two_plants_differing_only_in_whitespace_are_named` · `test_one_mutation_covering_units_with_one_successor_passes` | QA3-12, QA3-22, V3-3, V3-14 | 1 · 1 · 1 · 1 · — · — · — · 1 · 1 · 0 |
| TL, `test_testledger.py` | `test_kept_unit_before_the_first_change_needs_no_plant` · `test_owner_exception_in_the_record_passes` · `test_exception_without_the_owners_approval_is_named` · `test_plant_mutating_a_testdata_file_passes` | V3-2 | 0 · 0 · 1 · 0 |
| TL, `test_testledger.py` | `test_successor_on_an_added_plant_is_named` · `test_successor_on_a_kept_units_plant_is_named` · `test_added_plant_parent_run_over_two_old_tests_caught_on_one_is_named` · `test_python_removed_plant_after_target_outside_its_directory_is_named` · `test_unparsable_touched_kept_and_computation_lines_are_refused` · `test_subtest_literal_holding_kept_is_not_a_proof_line` | QA3-16, QA3-18 | 1 · 1 · 1 · 1 · 2 · 0 |
| TL, `test_testledger.py` | `test_row_registration_changing_test_rows_go_beyond_its_rows_is_named` · `test_stress_wall_changing_test_rows_go_beyond_walls_is_named` · `test_workflow_not_what_generate_py_writes_is_named` · `test_turn_on_changing_another_row_is_named` | QA3-16, V3-6, QA3-14 | 1 · 1 · 1 · 1 |
| TL, `test_testledger.py` | `test_collect_with_rows_judges_negative_rows_from_slice_results` · `test_collect_with_rows_negative_finding_on_another_commit_is_named` · `test_collect_of_a_body_change_with_every_plant_run_passes` · `test_collect_rederives_the_kind` | QA3-3, QA3-7 | 0 · 1 · 0 · 1 |
| TL, `test_testledger.py` | `test_comment_commits_prove_a_shebang_hook_as_python` · `test_comment_commits_go_mod_comment_only_passes` · `test_comment_commits_go_mod_indirect_marker_changed_is_named` | QA3-8 | 0 · 0 · 1 |
| TL, `test_testledger.py` | `test_split_successor_row_key_is_old_then_new` · `test_done_row_with_a_pr_is_refused` · `test_file_row_with_every_test_removed_has_no_new_path` | §5.1's v4 schema | — · 2 · — |
| TP, `test_rows_gofuzz_corpus.py` | one name for the root seed case: `SeedTargets.test_a_root_seed_directory_is_named_with_the_root_as_dot` (§8.13's `SeedCheck` name dropped; QA3-20) | — | the line |
| TP, fixtures (§1.4) | `invalid/copies-element-not-string.json` (`moves[0]: copies[0]: from must be a string`), `invalid/copies-missing-to.json` (`moves[0]: copies[0]: missing "to"`), `invalid/removed-not-array.json` (`removed must be an array`), `invalid/changed-not-array.json` (`changed must be an array`), `invalid/changed-exception-no-reason.json` (`changed[0]: exceptions[0]: reason must be a non-empty string`), `valid/v2-changed-exception.json` | QA3-21, V3-2 | 2 ×5 · loads |

QA3-19 (checks 1–8 repeated per slice): the collect de-duplicates identical finding lines across slices; `test_collect_reports_a_range_finding_once` (TL).

### 8.15 The cases v5 adds (V4-1–V4-17, QA4-1–QA4-16, the owner's v4 answers, the map-form gaps, the nets re-anchor plan)

Each red first by the lane that owns its file. One table, grouped by lane, so later findings add rows.

| Lane, file | Test | Case | Exit |
|---|---|---|---|
| TG-b, `assertions_test.go` | F36 `TestGuardHeaderChangedAroundAStatementPrintsComputation` | `if c.send {` → `if c.send && !c.slow {` around `rt.Send(c.ev)` and U1, ahead of a later U2 (V4-1, the owner's v4 answer 1) | `touched` U1, `added` U1′, `computation`, U2 `kept` with no mark |
| TG-b, `assertions_test.go` | F33d `TestKeptUnitBeforeTheFirstChangeInATRunClosureNeedsOne` · F33e `TestKeptUnitBeforeTheFirstChangeInABodyWithAGotoNeedsOne` · F33f `…InABodyWithALabelNeedsOne` | the cut's literal, `goto` and label arms (QA4-6) | no mark ×3 |
| TG-b, `assertions_test.go` | F34b `TestCleanupInATRunClosureCountsAtTheSubtestsEnd` · F34c `TestChangedDeferArgumentCountsAtTheDefer` | a kept unit ahead of the `t.Run`, one after it; `defer f(g())` with `g()` changed ahead of a kept unit (QA4-6, V4-2 b) | `(before the first change)` · no mark · no mark |
| TG-b, `assertions_test.go` | F35b `TestUseOfAChangedPackageTableCountsAsTheDifference` · F35c `TestKeptUnitAfterBuildingAFakeWhoseMethodChangedNeedsAPlant` | a top-level use of a changed `cases` table; `sink := &fcFuncSink{…}` with `fcFuncSink.Write` changed (QA4-6, V4-2 a) | `(before the first change)` before it, no mark after · no mark |
| TG-b, `assertions_test.go` | F37 `TestStatementMovedAcrossTestsOfASplitPrintsComputation` | a statement moved from `TestA1`'s body to `TestA2`'s (V4-17, `test#<k>`) | `computation` |
| TG-b, `removals_test.go` | K13, K14 (moved from TG-a, V4-7); `TestRemovalWithAnExceptionLoads` | rule 17.3's `exceptions` (V4-13) | 0 · 2 · 0 |
| TG-a, `refgraph_test.go` | `TestReachedFollowsAReceiverTypeToItsMethods` | `reached` (V4-9) | — |
| TG-a, `netsreanchor_test.go` | G9 `TestReanchorOntoACaseOfAMergedTestSetsItsSubtest` · G10 `TestReanchorSettingASubtestOnAPlainRenameIsRefused` | G2-135's shape (§2.8) | 0 · 2 |
| TG-a, `rmap_test.go` | the v5 fixtures through the fixture walk | below | — |
| TG-c, `reshape_test.go` | R1 `TestReshapeSplittingAFileIsEqual` · R2 `TestReshapeMergingFilesIsEqual` · R3 `TestReshapeLosingADeclarationDiffers` · R4 `TestReshapeChangingABuildConstraintDiffers` · R5 `TestReshapeMovingTestMainIsRefused` · R6 `TestReshapeMovingAnInitIsRefused` · R7 `TestReshapeLeavingAnUnlistedNewFileIsRefusedAsUnpaired` · R8 `TestReshapeSkipsMovedFunctionsInTheOrder` | §2.3c steps 1–5 | 0 · 0 · 1 · 1 · 2 · 2 · 2 · 0 |
| TR, `test_rename_pymoves.py` | `test_test_move_of_a_whole_class_is_equal` · `test_test_move_weakening_a_class_is_named` · `test_test_move_leaving_the_class_in_place_is_named` · `test_test_move_onto_an_existing_name_is_refused` · `test_test_move_with_a_base_left_behind_is_refused` · `test_test_move_changing_setupmodule_is_named` · `test_test_move_emptying_and_deleting_its_module_is_accounted` · `test_module_split_as_two_test_moves_is_equal` | §3.3a | 0 · 1 · 1 · 2 · 2 · 1 · 0 · 0 |
| TR, `test_rename_pymoves.py` | `test_repoint_of_a_helper_changed_since_its_copy_is_named` · `test_repoint_equal_to_its_copy_passes` | §3.3's equality (the owner's map-form answer 3) | 1 · 0 |
| TR, `test_rename_pybodies.py` | `test_reached_helpers_follows_a_class_to_its_methods` | V4-3, the function TL imports | — |
| TP, fixtures (§1.4) | `valid/v2-test-move.json`, `invalid/test-move-no-decls.json` (`moves[0]: a move into a test module names what it moves`), `invalid/test-move-with-split.json` (`moves[0]: split is a support module's`), `invalid/test-move-from-a-support-module.json` (rule 16.9), `valid/v2-reshapes.json`, `invalid/reshapes-python-name.json`, `invalid/reshapes-not-a-test-file.json`, `invalid/reshapes-name-twice.json`, `invalid/reshapes-schema-1.json` (`reshapes needs schema 2`), `valid/v2-removed-exception.json`, `valid/v2-reanchor-subtest-added.json`, `invalid/reanchor-empty-from-on-test.json` (rule 12) | rules 12, 16.7–16.9, 17.3, 21 | loads · 2 ×3 · loads · 2 ×4 · loads · loads · 2 |
| TP, `test_testlist.py` | `test_test_move_maps_each_moved_class_ids` · `test_python_sub_path_is_the_subtest_ids_tail` (`[case a] (n=1)`, `[msg]`, `(n=1)`, `(<subtest>)`) · `test_module_keeping_other_tests_is_no_stale_selector` · `test_module_renamed_whole_leaves_its_dotted_name_stale` · `test_class_moved_whole_is_spelled_as_module_and_class` · `test_reshape_deleted_path_is_a_spelling` | §4.3, §4.4, §5.8 (the nets plan's G2-42, G2-44, G2-47) | — · — · 0 · 1 · 1 · 1 |
| TL, `test_testledger.py` | `test_failed_at_reads_a_failing_subtest_from_captured_go_json` · `test_failed_at_ignores_a_logf_line` · `test_failed_at_reads_a_childs_line_from_error_continue` · `test_example_output_unit_caught_by_an_output_mismatch_passes` · `test_example_output_unit_red_by_a_panic_is_named` · `test_test_with_no_assertion_caught_by_a_panic_passes` | §5.5.4 on the captured go1.27.4 goldens (QA4-4, QA4-14, QA4-9 d, V4-4) | — · — · — · 0 · 1 · 0 |
| TL, `test_testledger.py` | `test_python_lost_subtest_plant_caught_in_its_subtest_passes` · `…failing_in_another_subtest_is_named` · `test_python_table_case_plant_after_in_its_msg_subtest_passes` · `…in_another_subtest_is_named` | the Python twins, one in the `[msg]` form (QA4-5, V4-5) | 0 · 1 · 0 · 1 |
| TL, `test_testledger.py` | `test_python_guard_header_changed_around_a_statement_changes_the_sequence` · `test_python_kept_unit_in_a_loop_holding_the_change_needs_a_plant` · `test_python_kept_unit_in_a_nested_def_needs_a_plant` · `test_python_kept_unit_after_building_a_fake_whose_method_changed_needs_a_plant` · `test_python_changed_addcleanup_argument_counts_at_its_place` | V4-1, QA4-6, V4-2 | — · 1 · 1 · 1 · 1 |
| TL, `test_testledger.py` | `test_exception_on_an_added_or_planted_unit_is_named` · `test_exception_whose_decision_link_names_no_decision_is_named` · `test_removed_entry_exception_in_the_record_passes` · `test_kept_plant_red_after_at_another_same_text_line_passes` · `test_two_kept_plants_red_only_at_one_same_text_line_are_named` · `test_self_run_added_plant_with_the_parents_own_line_passes` · `test_wait_until_unit_red_at_another_wait_until_line_is_named` · `test_done_in_not_a_pull_request_number_is_refused` · `test_plant_mutating_a_non_test_data_file_passes` | QA4-9 a–c, e, f; V4-13, V4-16; the owner's v4 answer 3 | 1 · 1 · 0 · 0 · 1 · 0 · 1 · 2 · 0 |
| TL, `test_testledger.py` | `test_python_file_named_for_a_module_and_free_words_passes` · `test_python_file_named_for_a_sub_package_module_passes` · `test_support_tests_named_for_their_support_module_pass` · `test_driver_named_for_its_registry_row_passes` · `test_helpers_internal_test_go_passes` · `test_example_test_go_passes` · `test_driver_named_for_no_registry_row_is_named` · `test_sub_package_form_naming_no_module_is_named` | check 8's five forms, the loose reading (QA4-9 g) | 0 ×6 · 1 · 1 |
| TL, `test_testledger.py` | `test_dry_key_naming_no_commit_is_named` · `test_dry_key_naming_two_commits_is_named` · `test_dry_negative_row_with_a_second_finding_on_its_commit_is_named` · `test_collect_with_proof_build_while_the_sidecar_has_none_passes` · `…while_the_sidecar_has_one_is_refused` · `test_comment_commits_range_counts_a_hook_only_commit_as_proven` | QA4-1, QA4-2, QA4-3, QA4-8 | 1 · 1 · 1 · 0 · 2 · 0 |
| TL, `test_testledger.py` | `test_proof_lines_golden_parse` widened: every line of `units.txt` (the marks, the multi-place `as` list) | QA4-7, V4-6 | — |
| coordinator, `gate/ci/generate.py` tests | `ledger.yml`'s `rows` input reaches every slice and the collect; the collect runs when a slice exits 1 | §5.12 | — |

### 8.16 The cases v6 adds (V5-1–V5-12, QA5-1–QA5-10, the owner's v5 answers)

Each red first by the lane that owns its file; later findings add rows.

| Lane, file | Test | Case | Exit |
|---|---|---|---|
| TG-b, `assertions_test.go` | F38 `TestChangedArgumentOfAnAssertionHelperCallPrintsComputation` · F38b `TestDroppedAssertionHelperCallPrintsComputation` · F38c `TestRewordedFatalfMessagePrintsNoComputation` | `fcSend(t, ctx, in, slowRow)` → `fastRow` ahead of a kept unit; that call dropped; a `t.Fatalf` message reworded with no call in its arguments (V5-1, the owner's v5 answer 1) | `computation`, the kept unit with no mark · the same · no `computation` |
| TG-a, `kinds_test.go` | K15 `TestRenameMapWithReshapesTakesTheReshapeExemptions` | the stub returns a fixed `accounted` and `orderSkip`: an added file and a reordered test in them pass, one outside them is refused (V5-2) | 0 · 2 |
| TG-c, `reshape_test.go` | R9 `TestReshapeMovingAFlagVariableIsRefused` · R10 `TestReshapeChangingAMovedBodyDiffers` · R11 `TestReshapeOntoAFileGoIgnoresIsRefused` | step 3's flag arm; a moved test's body changed; a `to` named `_x_test.go` (QA5-8, V5-7) | 2 · 1 · 2 |
| TR, `test_rename_pymoves.py` | `test_repoint_with_the_source_module_still_using_the_helper_is_equal` · `test_repoint_splitting_a_borrowers_import_is_equal` · `test_repoint_adding_an_import_of_another_name_is_unequal` | §3.1's re-point row (V5-3, the owner's v5 answer 2) | 0 · 0 · 1 |
| TR, `test_rename_pymoves.py` | `test_test_move_changing_an_unmoved_test_of_the_destination_is_unequal` · `test_test_move_into_a_module_no_pytests_row_runs_is_unequal` · `test_test_move_changing_the_source_modules_harness_is_unequal` · `test_test_move_mixed_with_a_copy_routes_each_entry` | V5-4, V5-5, QA5-10 | 1 · 1 · 1 · 0 |
| TL, `test_mutate_runs.py` (and `test_mutate_subtests.py` where the probe's argv is pinned) | `test_a_raw_go_run_has_no_v_and_keeps_its_run_events` · `test_run_side_raw_returns_the_json_events` · `test_a_default_go_run_keeps_v_and_its_shown_output` | §5.5.4's raw events; only the raw path drops `-v` (the owner, 2026-12-05; N2, N3) | — · — · — |
| TL, `test_testledger.py` | `test_run_plants_catches_a_go_plant_at_its_line_on_a_real_module` · `test_run_plants_catches_a_go_plant_at_another_line_is_named` | a temporary module, a real `go test` through `run_plants` (QA5-1) | 0 · 1 |
| TL, `test_testledger.py` | `test_wait_until_plant_caught_by_its_wait_timeout_on_a_real_run_passes` · `test_wait_until_plant_raising_value_error_is_named` · `test_python_plant_failing_two_subtests_is_invalid` | a real pyshim run (QA5-3) | 0 · 1 · 1 |
| TL, `test_testledger.py` | `test_python_changed_argument_of_a_self_passing_helper_changes_the_sequence` · `test_python_changed_assert_raises_body_changes_the_sequence` · `test_python_changed_call_inside_an_assert_changes_the_sequence` · `test_python_reworded_assert_message_keeps_the_sequence` | V5-1's Python twins | 1 · 1 · 1 · 0 |
| TL, `test_testledger.py` | `test_decision_slug_of_a_real_heading` | QA5-9's slug rule on "Owner decisions, 2026-12-04 — S1.1c-13's G1 questions, the first batch" | — |
| TP, `test_testlist.py` | `test_test_move_spells_each_moved_name_under_its_old_module` | V5-10 | 1 |
| TP, fixtures (§1.4) | `invalid/reshapes-ignored-file.json` (`reshapes[0]: "_x_test.go" is a file go ignores`), `valid/v2-reshapes-two-dirs-one-name.json` (V5-9), and `invalid/reshapes-python-name.json` now pinned to `reshapes is Go's; a Python module split is a test move` (QA5-7) | rule 21 | 2 · loads · 2 |

### 8.17 The cases v6.1 adds (the narrow check's N1–N7, the owner's 2026-12-05 answers)

| Lane, file | Test | Case | Exit |
|---|---|---|---|
| TR, `test_rename_pymoves.py` | `test_repoint_widening_an_existing_import_of_the_destination_is_equal` · `test_repoint_widening_an_existing_import_with_another_name_is_unequal` · `test_two_repoints_into_one_module_share_one_import_statement` · `test_repoint_of_a_module_form_borrower_is_equal` | §3.1's re-point row, N1 (a)–(c) | 0 · 1 · 0 · 0 |
| TG-c, `reshape_test.go` | R10b `TestReshapeOfAWholeFileChangingAMovedBodyDiffers` | the directory holds only the deleted `from` and the added `to`; a moved body changed (N5: `comparedPackageDirs` keeps the directory) | 1 |
| TG-a, `renamed_test.go` | B11 `TestLiteralsOnlyMapWithItsListedEditIsEqual` · B12 `TestLiteralsOnlyMapWithAnUnlistedChangeDiffers` | §2.3a's literals-only rule (the owner's answer 3) | 0 · 1 |
| TL, `test_mutate_runs.py` | the three raw-events cases of §8.16 (N2, N3) | — | — |
| TL, `test_testledger.py` | `test_failed_at_reads_python_failures_from_stderr` | N4 | — |
| TG-b, `assertions_test.go` | F38d `TestCheckWithAReceiveInItsArgumentsStaysInTheSequence`; TL `test_python_callable_form_assert_raises_stays_in_the_sequence` | N7 | `computation` · 1 |

## 9. The dry run (D14; rulings 1 and 17)

*The pinned proofs over planned rows, run before the rows exist in a lane, so a row the tools refuse is dispositioned before its wave, not discovered in it. The coordinator runs it; no lane writes these commits.*

### 9.0 PR 1's acceptance moves (before PR 1 goes to the owner)

§2.11 holds the procedure, (a)–(l), the negative twins and their commands (QA4-11, V4-15); a refusal is a tool finding fixed in PR 1 before it goes to the owner.

### 9.1 Before W2 and before W3

1. **Branch.** `s1-1c-13-dry-w2` (later `-w3`) from the wave's base on `main` after the previous PR merged, with the sidecar's `proof_build` set. The dry-run branches may be pushed so CI runs `ledger.yml` on them, never merged and deleted afterwards ([G1 first batch answer 4](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch)); else the slices run locally one after another (`--slice k/8`, then `--collect`).
2. **The sample** ([the owner's answer](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch), replacing "one per kind and package", which measured 139 pairs and 149 commits). **One positive per kind per language, the hardest case of each**: Go — a K3 rename of a test a net names; a K3s subtest literal in a package-level table; a K4 `files` move; K5 into the scenario package with its copies (the first move, followed by the scenario row's registration); a merge; a removal with plants; a covered removal; a split body change with successor plants and kept-unit plants; a table rewrite with case subtests (G3-164's shape). Python — a K4p move across directories; a copy into a support module; a re-point; the `Scan` split with its inherited runs; a removal with plants; a body change with kept-unit plants. v6 adds (QA5-2): Go — a `reshapes` split of a file, `internal/event`'s `s3_2b_2_test.go` (the hardest planned); Python — a test move, `test_gomods`' `BuiltMark` → `test_deps`. About 17 positives. **And the coordinator's commits that have no sidecar row**, each a positive: the `race-stress-scenario` registration, one Go and one Python re-anchor, a law `test_imports` commit, a floor edit riding a split, a Go comment commit, and the turn-on (W3). The coordinator writes them as real commits with real maps and plant files, in the planned order, keyed in the `--rows` file by row key or `commit:<subject>`. With the negatives of 2a (32 on their own branches, one or two commits each), the dry run is about 60 commits or a little more: every positive and negative is kept ([the owner's PR 4 cut and dry-run note](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch), answer 2; R-1 settled).
2a. **The negative rows** (QA2-7, QA2-8, V3-10, QA3-4, QA3-5). Each negative commit sits **on its own branch from the dry base** and is proven alone (one `--prove` slice), so it changes no state a positive row builds on (only one first move into `conformance/scenario` exists, and a negative registration would leave the registry changed). Each is keyed in the `--rows` file by `commit:<subject>` with its expected finding, and the collect judges them (§5's `--rows`). One per kind and per new rule: a move with one statement changed (`differs from … moved`); a rename of a test whose body changed (`differs`); a merge whose dropped copy differs (`differs from`); a split dropping an assertion without its plant (`touched assertion … has no plant`); a body change altering a computation beside a kept unit with no plant (`kept assertion … has no plant`); a statement moved into a never-taken branch ahead of a kept unit with no plant (`kept assertion … has no plant`, V3-1); a removal whose plant is red by a panic (`failed, but not at …`); a removal whose after target lies in another package (`is not a test of`); a plant whose `successor` names a kept unit (`is not an assertion the change adds`); two plants with one mutation (`the same mutation`); an `added` plant whose assertion exists at the parent (`the assertion is not new`); a covered removal that loses a block (`covered: … -`); a re-anchor edit that is no committed pair (`is not a rename, move or split of a committed map`); a Python copy dropping an `assert…` (`is not a copy of`); a Python body change with a kept unit unplanted (`kept assertion … has no plant`); a split whose inherited run is not listed (`is no longer run and removed does not list it`); a first move into the scenario package followed by a docs commit (`defers race-repeat …`); a comment commit adding `//nolint` (`a directive comment changed`); a row registration changing an existing row (`a row registration changes …`); a law commit dropping a timing entry (`selects`); a stress-wall commit adding `continue-on-error` to the workflow (`not what generate.py writes`, V3-6); a turn-on changing another row (`the turn-on changes`). v5 adds six (V4-1, V4-11, QA4-10): a guard header narrowed around a send ahead of a kept unit left unplanted (`kept assertion … has no plant`; the owner's v4 answer 1); a kept unit after a call into a changed helper, unplanted (`kept assertion … has no plant`); a kept unit inside a loop holding the change, unplanted (`kept assertion … has no plant`); an exception with no record row (`has no owner approval in the record`); a Python removal whose plant is red by an `ERROR:` block (`failed, but not at …`); a `wait.until` unit red by another exception (`failed, but not at …`). v6 adds four (V5-1, QA5-2): a send dropped through an assertion helper (`fcSend`) ahead of a later kept unit left unplanted (`kept assertion … has no plant`; the owner's v5 answer 1); a reshape whose moved test's body changed (`differs`); a test move weakening a class (`is not a copy of`); a re-point onto a helper changed since its copy (`is not a copy of`). The first move's negative is followed on its branch by its registration commit (keyed `pass`), so its commit holds one finding (QA4-2). **The covered rows are synthetic** (QA4-15): the table plans no covered removal, so the covered positive and negative prove a planned removal row by `"covered": "unchanged"` on the dry branch only, and the record says so.
3. **Commands, per branch** (QA4-1, V4-10). Each branch has its own rows file: the positive branch's names its positives and the coordinator's commits (`pass`); each negative branch's names its negative commit with its expected finding (and any `pass` commit before or after it on that branch). Per branch: `testledger.py <base> <branch-head> --through <W2|W3> --astequal <pinned-bin> --rows <branch rows>` (shapes, check 1–8), then `--prove` over every commit of the branch (`ledger.yml` with its `rows` input, or the local slices) and `--collect <base> <branch-head> <results>… --rows <branch rows>`. A slice exits 1 on any finding and is not the verdict. **The verdict is that every branch's collect exits 0**; the record holds one line per branch: branch, head, rows file, the collect's command and exit.
4. **The record.** A section `## The dry run before W2` (and `W3`) in `docs/sprints/s1-1c-13-record.md`: one row per planned row, `| row key | kind | package | dry commit | proofs run | exit codes | plants | wall s | verdict | disposition |` (`plants`: the group's plant count, so the cost of kept-unit plants is measured per group, V3-2); below it the wall of one slice and of each `-covered` run (the covered form's cost, §2.7), and the collect's exit.
5. **Dispositions.** New plant exceptions the dry run finds go to the owner as one batch (the owner's v4 answer 4). Every row whose verdict is not the plan's (a refusal, a difference, a plant not caught) is dispositioned before the wave: **fixed in the plan** (the row rewritten — e.g. a move that needs a body change first becomes two rows; a weakened copy found is a finding of its own), **forwarded** (to a named later sprint, with the owner's consent when it is a blocker, ground rule 16), or **rejected with a reason**. The sidecar changes in the same docs commit (a rewritten row, or a `disposition` row: `forwarded: <sprint>: <reason>` / `rejected: <reason>`), so check 1 and check 3 hold the dispositions. A refusal caused by a tool fault is a correctness finding: the line stops (ground rule 11), the fix lands as a PR 1 follow-up with a new pinned build, and the owner is told.
6. **After.** The scratch branch is deleted (local; a pushed one by asking). The wave starts only when the record's table has no row without a verdict and a disposition.

## Open points

*Settled since v1 (no longer open): v1's A1–A8 and B-1–B-7 (the `schema` key; the seam's widened values; testdata; the per-package race rows; the relayed answers, now recorded; one kind per commit; the added assertion's plant; the covered form's cost, measured by §9; Python `moves`; the `test` key; one test-id form; assertion units for both languages; integer `edits`; slices). Half A's v2 points A-1 to A-5 are settlements 11–15; half B's v2 H-B1 (floor lines in lane commits) is settlement 8. Half A's v2 note A-6 stands as written: no memory page was used, and every decision cited is in `docs/sprints/decisions.md`.*

- **B-8 — data-named constants hit by the extended word list** (§6.1's measurement): 50 more names, some of them test data (`F10`, `R10`, `D1`). The owner reads the word index at G1; a pattern narrowed there changes its golden rows and the pin's samples.
- **H-B2 — answer 7's end floors.** §6.6 re-derives them (`pytests` 38, `pytests-runner` 82, `pytests-bench` 36, inferred from PR 1's modules alone); the coordinator derives the final values from the sidecar when the table is final, records them, and tells the owner, since they replace recorded numbers. Recommended: record them at G1 with the table.
- **H-B3 — settled:** the dry-run branches may be pushed, never merged, deleted afterwards ([G1 first batch answer 4](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch)).
- **H-B4 — W1's size.** Settled by [the owner's answer 1](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-re-review-and-the-sprints-size): TG-a, TG-b, TP, TL, TR, TS (§2.12, §6.7, §7.9).
- **H-B5 — the turn-on commit holds the `TreeNames` tests.** They outlive the sprint and are red first on the real tree only once the two rows' files are named right; landing them in the turn-on commit keeps the ledger's kinds closed (§5.4). Recommended as written.
- **J-1 — `literals[].test`: always an array, or a string for one test?** The two halves disagreed and no settlement decides it. The map's half (§1.2, rule 4, rule 20, fixture `invalid/literal-test-string.json`) writes a non-empty array always ("one form serves every literal") and calls it the coordinator's ruling; the Python half (§3.9, its v1 seam 3) read a string for a literal inside one test's body and an array otherwise. This note's body follows the map's form, which the loaders own, and §3.9 is edited to match. Recommended: keep the array always (one form; the loader refuses a lone string, so no proof sees two shapes); the coordinator confirms it is its ruling, or the owner decides.
- **J-2 — settled:** the four W1 modules were renamed for their modules and a listed topic (the commit "test(gate): the W1 test modules named for their modules …"; [G1 questions answer 7](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch)).
- **J-3 — the row-registration kind's paths.** Settled: the X1/X2 path-set clause is dropped (settlement 16); through W1 the ledger walks map commits only, and §7.6b's commit fits the row-registration shape as written.
- **D-1 — settled:** a sample, one positive row per kind per language plus the negatives ([G1 first batch answer 3](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch) and the italic note "The dry run's size").
- **R-1 — settled:** the dry run keeps every positive and negative, about 60 commits (the owner's italic note "PR 4's cut, the dry run's size and the unwritable tidy-ups", answer 2); v6's six rows bring it a little above (QA5-5).

## What the code shows the plan check (v2) has wrong

1. **D4, "the (test, subtest) multiset from `go test -json` and the loader":** unittest's loader cannot see `subTest`; Python subtests appear only when the tests run (a result's `addSubTest`, called for passing subtests too). §4.4 runs them.
2. **D4 and §0 item 13, "coarse ids of `gate/nets.json`":** all 129 Python nets name a method; the coarse Python ids are `gate/timing.json`'s three. A Go net with no `subtest` is the one coarse net form.
3. **§2 S4 and naming rule 13:** `gate/runner/rows/pytests.py:30` refuses `support_<topic>.py` in a tests directory (§6.5 fixes it in W1).
4. **D7, the row "from T0" with `min_wants`:** the verdict applies `min_wants` at T0, where the scope is the staged files, so the naming row's floor is at most 1 (§6.1).
5. **D8, "`importlib.import_module` of a `test_*` name":** `gate/runner/tests/test_timing.py:226` imports test modules by a computed name; only constant names can be judged.
6. **D10, "each rename commit runs a scan of Go comments for its old test names":** §5.8 reads whole files in every language, which covers it; the comment form alone would miss `gate/bench/tests/test_nets.py:34` and `internal/runtime/breakit_test.go:89`.
7. **D11, "a merged helper … every caller re-pointed":** in Python, S4's copy leaves two live copies until a lane's re-point; the plan's "every commit holds" needs the copy form (§3.3).
8. **Exit criterion 1 and D13, "every test":** `testlist.py:7` lists `gate/**/test_*.py` only; `docs/language/checks/test_semantics.py` is outside it (§4.2 widens it).
9. **§4's W1 lanes, "new drivers inside the proofs glob, so no proofs row changes":** each pytests and proofs row's floor is exact (`test_rows_py.py:133`, `:576`, `:725`), so every new module or driver moves a floor in its own commit (§6.6).

## As built in W1 (where the code settles what this note left open)

The code wins where it and this note disagree (ground rule 21); these lines say where W1's code settled a point.

- **§1.2, rule 16.7:** a Python module is a test module only when its file name starts `test_` (the owner, 2026-12-05); `gate/proofs/drivers/support.py` is a support module.
- **§1.3, rules 12 and 15a, message order:** both loaders check a nets edit's field before its re-anchor test, and a merge's method clause after the package clause; shared fixtures pin that order.
- **§2.3, §2.4.4, κ:** the whole compare reads the before side through κ restricted to the moved declarations; the pairwise compare reads the full κ, copies included (a copy's `from` stays used at `from`). Exemptions are filled by object and turned into canonical keys inside the compare.
- **§2.3, step 5:** every kind runs the directive-list compare over its changed `.go` files present at both sides, as the rename path does.
- **Rule T under a literals-only map:** each listed data-file literal edit is itself the allowed change, as ruling 2 makes each listed Go literal edit.
- **§3.5, §3.6:** an import, or a name in one, that nothing in the module uses after a removal or body change may be dropped and is printed; every other import change differs (the owner, 2026-12-05).
- **§5.1, the view:** the counts first, then one table per row kind with that kind's own fields as columns, rows in the sidecar's order (the owner, 2026-12-05).
- **§5.2, check 1:** the finding ids are the sidecar's own, so `row <key>: <id> has no disposition row` and `id <id>: not a finding id of this sprint` cannot fire and are not built; a missing disposition prints `id <id> missing` once.
- **§4.3:** `id_map_of` takes the before revision as a keyword (its refusal names it); `successor_findings` and `mapped_verdict` hold the changed-id findings; a `packages` entry maps every test id under its old import path to the new one.
- **§4, lanes:** `refgraph.go`, `literaltests.go`, `runpatterns.go`, `testfuncs.go` and `directivelist.go` pass from TG-a to TG-d for the W1 code review's fixes, then back; one owner at a time.
- **§2.2, the reference graph:** each name of a var or const spec is its own node, with its own type and value (an implicit const repetition takes the preceding values); a literal's runners are the tests reaching the name whose part holds it.
- **§2.3a, run patterns:** renamed tests are matched by (directory, name); an unlisted pattern in a directory with a renamed test is compared before and after; a pattern spelled through a named constant is listed by that constant's literal.
- **§2.9, directive lists:** the generated marker is matched untrimmed, and a block-comment marker line before the package clause and `/*line …*/` are listed too.
- **§2.5, removals:** an absent declaration goes with a removed test when a removed test reaches it and nothing kept reaches it (a type and its methods reach each other); `coveredVerdict` takes the revisions and prints its count line.
- **§3.2:** `__file__` passes only as a binding's whole value or inside an evaluated path form; any other use (`open(__file__)`, slicing, f-strings) is refused.
- **§3.7:** `runner_rows` and the floors check live in `gate/bench/rename_rows.py`, tested by `test_rename_rows.py`.
- **§5.5.2:** a unit's line is the first line of the statement holding the assertion call; plants and exceptions name that line.
- **§1, rules 17.3/18.3, and §2.6.3, exceptions:** an exception may name `successor`, `<file>:<line>` at the after side, the unit that replaces the excepted one with the same check; that added unit is then neither an `added` unit needing a plant nor a ledger finding (the owner, 2026-12-06).
- **§5.5.4, check helpers:** a unit whose assertion call reaches a pinned check helper (gate.wait.until, gate.wait.get), directly or through self methods, is judged by the direct rule: exit 1, 0 failures and 1 error, the pinned class with a frame at the unit's line.
- **§5.1, the sidecar (the owner, 2026-12-06):** a new file's row has `old_path` null; every test row is keyed `<old id>><new id>` (a rename and a body change of one test are two rows); `pr` is the label "1a", "1b", "2", "3a", "3b", "4a" or "4b".
- **After the freeze (the owner's 2026-12-06 answers; each change test first):**
  - **§3.1, rule J in Python:** a listed integer edit of a row's `min_wants` is applied as the Go proof applies it, and a registry edit pairs with its law instrument's.
  - **§3.7:** `rename_rows.runner_rows` and `floor_differences` run for every schema-2 Python map that is not refused.
  - **Python test renames:** under schema 2 a test method or TestCase class may take a new name that keeps it a test; a def renamed across the `test` prefix is refused (`changes whether it is a test`). Schema 1 refuses every test rename, as before.
  - **§3.3, §3.3a, move imports:** by name within an import statement, the source drops what only the leaving objects read and nothing reads after; the destination gains what only the arrived objects read.
  - **§3.5, §3.6:** a helper's users are found in every module of the side; a removal's helper is exempt only when it is absent after; each class inheriting a listed test method without overriding it must be listed (`changed`) or is named (`removed`).
  - **§3.2:** a moved module reading its location through `__spec__`, `__loader__`, `__path__`, `inspect.getfile` and its kin, `importlib.resources.files` or a computed module's `__file__` is refused.
  - **§2.6, body changes in Go:** a changed helper that TestMain, a test-file `init` or a package-level var's initialiser reaches differs; a listed test another, unlisted test calls is named.
  - **§2.4, moves in Go:** the harness compare covers the helpers the harness reaches, by body; a literal passed first to `os.Open`, `ReadFile`, `Stat`, `Lstat` or `ReadDir` is a path in its package directory; a moved Example's output comment is compared; a declaration is found by where it starts.
