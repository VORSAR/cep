# S1.1c-13 — the design note: proving test renames, moves, merges, removals and body changes (v1, W0; for G1)

*W0's design document for [S1.1c-13](s1-1c-13-plan-check.md) ([its record](s1-1c-13-record.md)). It extends [S1.1c-12's rename-proof design note](s1-1c-12-design.md), which stays in force where this note does not replace it, and builds what [the plan check](s1-1c-13-plan-check.md)'s §5 asks for (D4–D15), under the owner's answers of 2026-12-04 ([plan check](decisions.md#owner-decisions-2026-12-04--s11c-13s-plan-check), [W0 table](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table)). Written in two halves by two authors in parallel: half A (§1, §2, §7, §8's Go cases) and half B (§3–§6, §8's Python and row cases); the coordinator settled the seam between them below. It is a build-ready specification for the W1 lanes (TG, TP, TS) and the coordinator; nothing here is built yet.*

## The coordinator's settlements (read first; where a section below differs, this section wins)

1. **The map's version key is `schema`**, so a version-2 map says `"schema": 2`; a version-1 map from S1.1c-12 still loads (`tools/astequal/rmap.go:227`, `gate/bench/rename_map.py:448`).
2. **`moves` takes Python modules as well as Go directories** (half B's open point B-2): an entry's `from` and `to` are a Go directory, or a dotted Python module; for Python, `decls` are top-level names, and §3.3's three forms (copy, re-point, base split) are `moves` entries; both loaders validate each language's form with their own messages, and the shared fixtures gain the Python cases. The ledger's commit kinds include **copy** (§5.4).
3. **A subtest `literals` entry names its test under the key `test`** (half B's B-3), in `testlist.py`'s id form.
4. **The nightly 20-run race coverage of the moved tests is two new rows, one package each**, not a widened root row: `race-stress-conformance` (`./conformance`) and `race-stress-scenario` (`./conformance/scenario`), each with its own planted driver modelled on `test_racestress_root_planted.py`; `race-stress-root`, its driver and `gate/runner/tests/test_rows_go.py`'s one-package pin (`:268-287`) stay as they are. This replaces §7.3's widening of `race-stress-root` and the pin change it needs; the rest of §7 holds.
5. **A moved test does not take testdata with it** (half A's A3): such a move is refused, and the table holds none; if one is needed later, `files` may move byte-equal files between `testdata/` folders.
6. **An assertion a body change adds is proven red after only** (half A's A7): the self-run check of `internal/runtime/breakit_test.go:89` adds an assertion, so its plant (the stale `-test.run` literal) is red against the changed test; there is no "before" to be red against. §5.4 accepts a `changed` entry's plant for an added assertion on that condition alone.
7. **The ledger's every-commit proof splits across CI jobs** (B-7): `testledger.py --prove --commits i:j`, so one pull request's commits are proven in parallel jobs.
8. **The pytests rows' floors move in the same commit as the merge or move that changes them** (B-6; [owner, 2026-12-04](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table-the-second-batch), answer 1): the map's `edits` may change an integer `min_wants` (both loaders; a fixture each for an integer edit and for a non-integer value refused), so every commit stays green. The final floors: `pytests` 38, `pytests-runner` 78, `pytests-bench` 31 (answer 7).
9. **The `testnames` row's `min_wants` at T0** is at most 1, since the verdict applies it at every tier and T0 sees only the staged files (`gate/runner/verdict.py:64`).

## 1. The map, version 2

*Extends [S1.1c-12's note §1](s1-1c-12-design.md#1-the-map), which stays in force for every key it defines. Read against `tools/astequal/rmap.go`, `rmapcheck.go` and `gate/bench/rename_map.py` at e4fc4f43. Both loaders are pure (bytes in, a map or one message out), apply the rules below in the order given, and print the same message for the same bytes. The existing key is `schema`; "version 2" below is `"schema": 2` (open point A1).*

### 1.1 Where

| Directory | File pattern | Schema |
|---|---|---|
| `docs/sprints/s1-1c-12-renames/` (history; never edited) | `^(TG\|TP\|L[1-6]\|X)-[1-9][0-9]*\.json$` (unchanged) | 1 |
| `docs/sprints/s1-1c-13-renames/` | `^(TG\|TP\|TS\|G[1-6]\|W2s\|S4\|P[1-5]\|W3s\|X)-[1-9][0-9]*\.json$` | 2 |

`X` is the coordinator (law commits, the nets re-anchors of answer 8). One map per proven commit, added **in** that commit; `<n>` consecutive per lane. A comment-only commit carries no map (§2.9).

Code changes (both loaders, identical): `renameMapDir`/`renameMapName` (`tools/astequal/renamed.go:371-373`) become a two-row table

```go
// mapDirs are the directories rename maps live in, each with its file-name pattern and the schema its maps carry.
var mapDirs = []struct {
	dir    string
	name   *regexp.Regexp
	schema int
}{
	{"docs/sprints/s1-1c-12-renames/", regexp.MustCompile(`^(TG|TP|L[1-6]|X)-[1-9][0-9]*\.json$`), 1},
	{"docs/sprints/s1-1c-13-renames/", regexp.MustCompile(`^(TG|TP|TS|G[1-6]|W2s|S4|P[1-5]|W3s|X)-[1-9][0-9]*\.json$`), 2},
}
```

`isRenameMap` (`wiring.go:68`) matches either row; Python's twin is `MAP_DIRS` in `rename_map.py`. The schema check of rule 2 uses the row the map's path falls in (a path in neither, as when a test loads a fixture by its own name, accepts 1 or 2).

### 1.2 Schema (version 2)

A v2 map holds every v1 key with v1's meaning (S1.1c-12 §1.2), plus `moves`, `merges`, `removed` and `changed`. Example (one commit's map would hold only one kind; §1.3 rule 19):

```json
{
  "schema": 2,
  "commit": "test(scenario): the upsert race moves to the scenario package",
  "moves": [
    {
      "from": ".",
      "to": "conformance/scenario",
      "decls": ["cep_test.TestTwoInPredicatesAgreeUnderUpserts", "cep_test.fcSnapshotSrc", "cep_test.fcAB"],
      "qualifiers": {},
      "copies": [
        {"from": "cep_test.fcNew", "to": "conformance/scenario/scenario_test.fcNew"},
        {"from": "cep_test.fcFuncSink", "to": "conformance/scenario/scenario_test.fcFuncSink"},
        {"from": "cep_test.fcFuncSink.Write", "to": "conformance/scenario/scenario_test.fcFuncSink.Write"}
      ]
    }
  ],
  "merges": [{"keep": "internal/plan/plan_test.strV", "drop": ["internal/plan/plan_test.strValue"]}],
  "removed": [
    {"id": "go:github.com/vorsar/cep/internal/validate.TestValidCorpus", "what": "test", "proof": {"covered": "unchanged"}},
    {"id": "py:gate.runner.tests.test_vulns_row.Exempt.test_a_scan", "what": "inherited-run", "proof": {"plants": ["docs/sprints/s1-1c-13-plants/W3s-4.json"]}}
  ],
  "changed": [
    {"id": "go:github.com/vorsar/cep/internal/expr.TestCompareNulls", "finding": "G8-41", "proof": {"plants": ["docs/sprints/s1-1c-13-plants/G5-7.json"]}}
  ]
}
```

**The test object path** (new; `moves[].decls`, `moves[].copies[].from|to`, `merges[].keep|drop`): `[<dir>/]<package>.<Name>[.<Member>]`.

- `<dir>` is the module-relative directory; absent for the root (`cep_test.fcNew` is in `.`). Parse: split at the **last** `/`; the left part is the dir (none → `.`); the right part splits at its first `.` into `<package>` (the package clause the declaration is in: `cep`, `cep_test`, `runtime`, `runtime_test`) and the rest.
- The rest is one identifier (a package-level func, const, var or type) or `<Type>.<Method>` (a method; two identifiers). No `#local`, no `@k`: only top-level declarations move, are copied or merge.
- No main-module directory holds a `.`, and a package clause or identifier never holds a `/`, so the parse is unambiguous.

**Test ids** (`removed[].id`, `changed[].id`) are `testlist.py`'s ids (`gate/bench/testlist.py:6`): `go:<import path>.<Name>` (the package's import path, the external test package folded in, as `go test -list` prints it) and `py:<TestCase.id()>`.

| Key | Type | Required | Meaning |
|---|---|---|---|
| `schema` | integer | yes | `2` (1 still loads, under `s1-1c-12-renames/` or by fixture) |
| `moves` | array of objects | no | K5: declarations of `_test.go` files moved to another package (another directory, or between `p` and `p_test` of one directory) |
| `moves[].from`, `.to` | string | yes | directories, `.` for the root, else clean repo-relative paths; equal only for a move between a directory's internal and external test packages |
| `moves[].decls` | array of test object paths | yes, non-empty | every top-level declaration the commit moves, each named at its **before** place; a type lists each of its methods too |
| `moves[].qualifiers` | object, string → string | no (default `{}`) | per package **name** whose qualification in the moved code changes: its qualifier at the destination, `""` for unqualified (`{"cep": "cep"}`: a move out of `package cep`; `{"runtime": ""}`: a move into `package runtime`) |
| `moves[].copies` | array of `{from, to}` | no | K5 copies: a test declaration of `from`'s directory the moved code needs, copied (it stays at `from`); `from` names it at the before side in `moves[].from`, `to` at the after side in `moves[].to`; `to` may already exist before (a copy an earlier move made, proven again here) |
| `merges` | array of objects | no | helper copies within one package merged |
| `merges[].keep` | test object path | yes | the copy that stays |
| `merges[].drop` | array of test object paths | yes, non-empty | the copies removed; every use of each is re-pointed to `keep` |
| `removed` | array of objects | no | K2-del |
| `removed[].id` | test id | yes | the removed test, or the inherited run's id |
| `removed[].what` | `"test"` or `"inherited-run"` | yes | an inherited run is Python's (half B, §3/§5) |
| `removed[].proof` | `{"plants": [<path>…]}` or `{"covered": "unchanged"}` | yes | plants: §5's plant files, one per removed assertion; covered: §2.7 (Go) |
| `changed` | array of objects | no | a test body changed on purpose (a split, a merged near-copy, a dropped case, inline code swapped for a helper) |
| `changed[].id` | test id | yes | a test whose body differs; a split lists the old id and each new id, each its own entry |
| `changed[].finding` | string | yes | the survey finding the change fixes (`G8-41`) |
| `changed[].proof` | `{"plants": [<path>…]}` | yes | one plant per assertion the change touches, red against the test before **and** red against the changed test after (2026-11-20 decision 4's form; run by §5) |

**v1 keys, read under v2** (no new key; values widened):

- `go` may rename a **test function** (a top-level `Test`/`Benchmark`/`Fuzz` function of a `_test.go` file, `isTestFunctionName`, `tools/astequal/testfuncs.go:30`) onto a name of the same prefix: K3. §2.3 states the rule; v1 maps keep the refusal.
- `literals` in a `_test.go` file is K3s: each entry lies inside exactly one top-level declaration (the "one key" of Appendix A item 3), which the proof prints (§2.3).
- `edits` on `gate/nets.json` may also name the fields `test`, `subtest` and `py` (the coordinator's re-anchor, §2.8).
- `files` and `packages` keep v1's rules (a `.go` file moves only within its directory: moves across packages are `moves`, never `files`).

### 1.3 Validation, version 2

S1.1c-12's rules 1–13 (its §1.3) run first and unchanged, except where amended here. Every message is `map <path>: <message>`, exit 2. The new rules run after rule 13, in this order.

**Amended.**

- **Rule 2.** Top-level keys ⊆ v1's ∪ {`moves`, `merges`, `removed`, `changed`}; a v1 map (schema 1) naming any of the four → `<k> needs schema 2`. `schema` the integer 1 or 2 → else `schema must be 1 or 2`; under a `mapDirs` row, the row's schema → else `a map under <dir> is schema <n>`.
- **Rule 4.** `moves`, `merges`, `removed`, `changed` are arrays of objects (`<list> must be an array` / `<list>[<i>]: not an object`), with exactly the keys of §1.2 (`<list>[<i>]: unknown key "<k>"` / `<list>[<i>]: missing "<k>"`). Value types: `from`, `to`, `keep`, `id`, `what`, `finding` strings (`<list>[<i>]: <k> must be a string`); `decls`, `drop` non-empty arrays of strings (`<list>[<i>]: <k> must be a non-empty array of strings`); `qualifiers` an object whose values are strings (`moves[<i>]: qualifiers must be an object of strings`); `copies` an array of objects with exactly `from`, `to` (`moves[<i>]: copies[<j>]: unknown key "<k>"` / `missing "<k>"` / `<k> must be a string`); `proof` an object (`<list>[<i>]: proof must be an object`).
- **Rule 5 (something to prove).** At least one of `go`, `py`, `files`, `packages`, `moves`, `merges`, `removed`, `changed` non-empty, **or** (schema 2) a non-empty `edits` every entry of which names `gate/nets.json` (a re-anchor map) → else `nothing to rename`.
- **Rule 6 (one language).** `moves` and `merges` make the map Go; a `removed` or `changed` id makes it Go (`go:`) or Python (`py:`); both → `a map renames in one language; split the commit` (v1's text).
- **Rule 12.** Under schema 2, a `gate/nets.json` edit's `field` may also be `test`, `subtest` or `py`; under schema 1 they stay `field <f> is not editable in a rename`.

**Rule 14 — test object paths** (each of `decls[j]`, `copies[j].from`, `copies[j].to`, `keep`, `drop[j]`; `<at>` is `moves[<i>]: decls[<j>]`, `moves[<i>]: copies[<j>]: from`, `… to`, `merges[<i>]: keep`, `merges[<i>]: drop[<j>]`):

1. the dir part is `.`-free and clean (`<at>: "<p>" is not a clean repo-relative path`);
2. the package and every name element are Go identifiers, not `_` (`<at>: "<s>" is not an identifier`);
3. at most one `.` after the package (`<at>: <p> names a member of a member; name the top-level declaration`).

**Rule 15 — `moves`.**

1. `from` and `to`: `.` or a clean path → `moves[<i>]: "<p>" is not a clean repo-relative directory`.
2. Each `decls[j]` and `copies[j].from` lies in `from`; each `copies[j].to` lies in `to` → `moves[<i>]: decls[<j>]: <p> is not in <from>` / `moves[<i>]: copies[<j>]: from <p> is not in <from>` / `moves[<i>]: copies[<j>]: to <p> is not in <to>`.
3. No path twice in one move's `decls` → `moves[<i>]: decls[<j>]: <p> listed twice`; none in two moves → `moves[<i>]: decls[<j>]: <p> is moved twice`.
4. A copy's `from` is not a `decls` path → `moves[<i>]: copies[<j>]: <p> is both moved and copied`; no two copies alike → `moves[<i>]: copies[<j>]: listed twice`; no two onto one `to` → `moves[<i>]: copies[<j>]: two objects copy onto <p>`.
5. A method path's type is listed in the same list when the type is → `moves[<i>]: decls[<j>]: <T> moves without its method <p>` is the proof's (it needs the source); the loader checks only that a `T.M` path is not listed without some path `T` or another method of `T` in the same list → `moves[<i>]: decls[<j>]: <p> moves a method without its type`.
6. `qualifiers`: each key a Go identifier → `moves[<i>]: qualifiers: "<k>" is not a package name`; each value `""` or a Go identifier → `moves[<i>]: qualifiers: "<v>" is not a qualifier`.
7. `from` = `to` (an internal ↔ external move) needs every `decls` path's package to be one name (`p` or `p_test`) → `moves[<i>]: decls[<j>]: a move within <from> moves one package's declarations`.

**Rule 16 — `merges`.**

1. `keep` and every `drop[j]` share the dir and the package → `merges[<i>]: drop[<j>]: <p> is not in <dir>/<package>`.
2. `keep` not among `drop` → `merges[<i>]: <p> is both kept and dropped`.
3. No `drop` path twice anywhere, and no path both kept in one merge and dropped in another → `merges[<i>]: drop[<j>]: <p> is merged twice`.
4. Methods do not merge → `merges[<i>]: <p> is a method; merge its type's callers by hand`.

**Rule 17 — `removed`.**

1. `id` starts `go:` or `py:` → `removed[<i>]: id must start go: or py:`. A `go:` id is `go:<import path>.<Name>` with `<Name>` (after the last `.`) a test function name (`isTestFunctionName`, `TestMain` excluded) → `removed[<i>]: <id> names no test function`. A `py:` id is dotted identifiers whose last element starts `test` → `removed[<i>]: <id> names no test method`.
2. `what` is `test` or `inherited-run` → `removed[<i>]: what must be test or inherited-run`; `inherited-run` only with a `py:` id → `removed[<i>]: an inherited run is Python's`.
3. `proof` has exactly one key, `plants` or `covered` → `removed[<i>]: proof names plants or covered`; `covered` is the string `unchanged` → `removed[<i>]: covered must be "unchanged"`; `plants` a non-empty array of clean paths ending `.json`, none twice → `removed[<i>]: plants must be a non-empty array of plant files` / `removed[<i>]: plant "<p>" listed twice`.
4. No id twice → `removed[<i>]: <id> listed twice`.

**Rule 18 — `changed`.**

1. `id` as rule 17.1, with `changed[<i>]` for `removed[<i>]`.
2. `finding` non-empty with no whitespace → `changed[<i>]: finding must name one finding id`.
3. `proof` has exactly the key `plants` → `changed[<i>]: proof names plants`; plants as rule 17.3 (`changed[<i>]: plants must be a non-empty array of plant files`, `changed[<i>]: plant "<p>" listed twice`).
4. No id twice → `changed[<i>]: <id> listed twice`; an id in both `changed` and `removed` → `changed[<i>]: <id> is also removed`.

**Rule 19 — one kind per commit.** Each non-empty group below excludes the others; the first two found name the message:

| Group | Keys |
|---|---|
| rename | `go`, `py`, `files`, `packages` (with `literals`, `kept`, `scan`, `text`, `checked`, `edits`) |
| move | `moves` |
| merge | `merges` |
| removal | `removed` |
| body change | `changed` |
| re-anchor | `edits` alone, all on `gate/nets.json` |

→ `<group a> and <group b> in one map; split the commit` (`a rename and a move in one map; split the commit`). The kinds stay apart so that each proof sees one change: a removal is not masked by a move (S1.1c-7's K2-del, "kept apart"), a body change never hides in a rename or move commit (the owner's answer relayed 2026-12-04, open point A6), and a renamed object is never also moved (§2.4 then needs no rename-and-move case). `literals` and `edits` may accompany a move (path rebasing in other files; timing and law entries, §2.4.8).

### 1.4 The shared fixtures (added; `tools/astequal/testdata/renamemap/`, owned by TP)

`valid/*.json` must load, `invalid/*.json` must fail with the message on its line of `invalid.txt` (the v1 harness, `rmap_test.go:79`, `:127`, reads new files unchanged). Each fixture is `"schema": 2` unless it says otherwise.

| File | Content (compact) | Expect |
|---|---|---|
| `valid/v2-move.json` | §1.2's `moves` entry | loads |
| `valid/v2-move-internal-external.json` | `moves`: `from` = `to` = `internal/runtime`, `decls` `["runtime.TestRouterDrops"]`, `qualifiers` `{"runtime": "runtime"}` | loads |
| `valid/v2-move-into-package.json` | `moves`: `internal/playback` → `internal/runtime`, `decls` `["playback_test.TestSendPayloadErrors"]`, `qualifiers` `{"runtime": ""}` | loads |
| `valid/v2-merge.json` | §1.2's `merges` | loads |
| `valid/v2-removed-covered.json` | `removed`: one `go:` id, `covered` | loads |
| `valid/v2-removed-plants.json` | `removed`: one `py:` id, `inherited-run`, one plant | loads |
| `valid/v2-changed-split.json` | `changed`: an old id and two new ids, one finding, one plant each | loads |
| `valid/v2-test-rename.json` | `go`: `{"pkg": "github.com/vorsar/cep/internal/runtime_test", "object": "TestBkEmitOnUnknownStreamCrashesProcess", "to": "TestEmitOnAnUnknownStreamIsCounted"}` | loads |
| `valid/v2-reanchor.json` | `edits` only: `{"file": "gate/nets.json", "net": "G2-98", "field": "test", "from": "TestTripwire", "to": "TestTripwireHoldsTheBudget"}` | loads |
| `valid/v1-still-loads.json` | `valid/go-minimal.json`'s bytes | loads |
| `invalid/v1-moves.json` | `"schema": 1` with `moves` | `moves needs schema 2` |
| `invalid/schema-3.json` | `"schema": 3` | `schema must be 1 or 2` |
| `invalid/moves-not-array.json` | `"moves": {}` | `moves must be an array` |
| `invalid/moves-extra-key.json` | `moves[0]` adds `"why"` | `moves[0]: unknown key "why"` |
| `invalid/moves-no-decls.json` | `moves[0]` without `decls` | `moves[0]: missing "decls"` |
| `invalid/moves-empty-decls.json` | `"decls": []` | `moves[0]: decls must be a non-empty array of strings` |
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
| `invalid/changed-no-plants.json` | `"proof": {"plants": []}` | `changed[0]: plants must be a non-empty array of plant files` |
| `invalid/changed-finding-space.json` | `"finding": "G8 41"` | `changed[0]: finding must name one finding id` |
| `invalid/changed-also-removed.json` | one id in `changed` and `removed` | `changed[0]: <id> is also removed` (checked before rule 19) |
| `invalid/kinds-rename-move.json` | one `go` and one `moves` entry | `a rename and a move in one map; split the commit` |
| `invalid/kinds-move-changed.json` | `moves` and `changed` | `a move and a body change in one map; split the commit` |
| `invalid/kinds-removal-merge.json` | `merges` and `removed` | `a merge and a removal in one map; split the commit` |
| `invalid/v1-nets-test-field.json` | `"schema": 1`, a nets edit on `test` | `edits[0]: field test is not editable in a rename` |
| `invalid/two-languages-v2.json` | `moves` and a `py:` `removed` | `a map renames in one language; split the commit` |

Two more tests in each language (Go names here; half B names the Python twins): `TestRenameMapCommittedV2MapsLoad` loads every `docs/sprints/s1-1c-13-renames/*.json`, each matching its row's pattern and schema; `TestRenameMapDirDecidesTheSchema` writes a schema-1 map under a temporary `…/s1-1c-13-renames/` and expects `a map under docs/sprints/s1-1c-13-renames/ is schema 2`, and a schema-2 map under `…/s1-1c-12-renames/` and expects `… is schema 1`.

## 2. The Go proof — `tools/astequal`'s new modes

*Extends S1.1c-12's note §2 (the `-renames` mode, its object keys, scope rules, token rule, rules J/N/G/R/T, leftover scan, refusal list), which every v2 map still goes through. The code graph (GitNexus, index of the sprint tree, 6 commits behind HEAD, docs-only) rates `compareRenamedSides` (`tools/astequal/renamed.go:325`) **HIGH** upstream: `compareRenamed`, `compareRevisionSides`, `run` and `main` reach it. So the v1 path stays as it is: every new step runs only for a schema-2 map, after v1's steps, and every existing test of the package stays green unchanged.*

### 2.1 Command lines

```
astequal -renames <map.json> <before-rev> [<after-rev>]     (unchanged; reads v1 and v2 maps)
astequal -covered <map.json> <before-rev> [<after-rev>]     (new: K2-del's covered-statement form, §2.7)
astequal <before-rev> [<after-rev>] [<paths>]               (unchanged: the comment-only commit's proof, §2.9)
```

`runMode` (`main.go:96`) gains `case "-covered": return runCovered(dir, args[1:], stdout, stderr), true`. Usage for the new mode: `usage: astequal -covered <map.json> <before-rev> [<after-rev>]`, exit 2. The pinned proof build (D15) is S1.1c-12 §2.1's, built from PR 1's tip.

### 2.2 Files (all `package main`, `tools/astequal/`; no new package, no exported name, no ARCHITECTURE §3 line)

| File | Holds |
|---|---|
| `rmap.go` (edited) | `renameMap` gains `moves []testMove`, `merges []testMerge`, `removed []removedTest`, `changed []changedTest`; `schema` 1 or 2; `convertMap` fills them; `mapLists` gains the four keys |
| `rmapcheck.go` (edited) | rules 2, 4, 5, 6, 12 amended; `testObjectRefusal`, `movesRefusal`, `mergesRefusal`, `removedRefusal`, `changedRefusal`, `kindsRefusal` (rules 14–19) |
| `testobject.go` (new) | `testObject`, `parseTestObject`, `testID`, `parseTestID` |
| `renamed.go`, `wiring.go` (edited) | `mapDirs` (§1.1); `compareRenamedSides` calls `compareV2` (§2.3) after its v1 steps when `m.schema == 2` |
| `testfuncs.go` (edited) | `testFunctionRefusal` allows a same-prefix test rename under schema 2 (§2.3) |
| `runpatterns.go` (new) | the run-pattern rule (§2.3) |
| `testmoves.go` (new) | K5's resolution, closure map, compare, qualifiers, internal/external (§2.4.1–§2.4.6) |
| `testmoves_harness.go` (new) | the harness (§2.4.7) |
| `testmoves_rows.go` (new) | the rows (§2.4.8): reads `gate/registry.json`, `gate/timing.json`, `gate/law.json`, `gate/nets.json` at both sides |
| `testmoves_paths.go` (new) | the path literals and directory-dependent calls (§2.4.9) |
| `merges.go` (new) | the merge kind (§2.5) |
| `removals.go` (new) | K2-del's declaration side in `-renames`, and `changed` (§2.6) |
| `covered.go` (new) | `runCovered` and its pure core (§2.7) |
| `netsrule.go` (edited) | rule N's test fields under schema 2 (§2.8) |
| `testobject_test.go`, `runpatterns_test.go`, `testmoves_test.go`, `merges_test.go`, `removals_test.go`, `covered_test.go`, `netsreanchor_test.go` (new) | §8's Go cases |

### 2.3 Schema 2 in the existing core

**Types** (`testobject.go`, `rmap.go`):

```go
// testObject is a parsed test object path, [<dir>/]<package>.<Name>[.<Member>] (design note §1.2): dir is "." for the
// root, pkg the package clause the declaration is in, name the top-level name, member a method's name or "".
type testObject struct {
	dir, pkg, name, member string
}

// parseTestObject splits a test object path at its last '/' and then at the first '.'; ok is false when the path does
// not have that shape (rule 14 then names the fault).
func parseTestObject(s string) (o testObject, ok bool)

// String is the path as written: "<dir>/<pkg>.<name>[.<member>]", the dir left out for the root.
func (o testObject) String() string

// testMove is one moves[] entry; qualifiers maps a package name to its qualifier at the destination, "" for none.
type testMove struct {
	from, to   string
	decls      []testObject
	qualifiers map[string]string
	copies     []testCopy
}

// testCopy is one moves[].copies[] entry.
type testCopy struct{ from, to testObject }

// testMerge is one merges[] entry.
type testMerge struct {
	keep testObject
	drop []testObject
}

// removedTest is one removed[] entry: covered is true for {"covered": "unchanged"}, else plants holds the plant files.
type removedTest struct {
	id, what string
	plants   []string
	covered  bool
}

// changedTest is one changed[] entry.
type changedTest struct {
	id, finding string
	plants      []string
}

// testID is a parsed test id: lang "go" or "py"; for go, pkg the import path and name the function's name.
type testID struct{ lang, pkg, name string }

// parseTestID parses "go:<import path>.<Name>" (split at the last '.') or "py:<dotted id>".
func parseTestID(s string) (testID, bool)
```

Python's twins (`rename_map.py`, TP): frozen dataclasses `TestObject`, `TestMove`, `TestCopy`, `TestMerge`, `RemovedTest`, `ChangedTest` with the same fields, `parse_test_object`, `parse_test_id`.

**`compareV2`** (`renamed.go`), called at the end of `compareRenamedSides` when `m.schema == 2` and nothing is refused yet:

```go
// compareV2 runs the schema-2 checks the map's one kind needs (design note §1.3 rule 19) over the two type-checked
// sides: the run patterns for every map; K5 for moves; the merge kind for merges; the removed declarations for
// removed; the changed tests for changed. It returns differing lines (exit 1) and refusals (exit 2).
func compareV2(bc, ac *typeCheckedSide, before, after side, m *renameMap) (differ, refused []string)
```

A move, merge, removal or body-change map renames no object, so v1's "nothing was compared" refusal does not fire (it needs `go` entries); the canonical compare of §2.4 item 4 still runs over every package holding a changed `.go` file, with the kind's own exemptions below, so **any other change in any compared package is a difference**.

**K3 under schema 2 (`testfuncs.go`).** `testFunctionRefusal` stays for schema 1. Under schema 2 a test function renamed onto a name with the **same** prefix (`Test` → `Test`, `Benchmark` → `Benchmark`, `Fuzz` → `Fuzz`) is an ordinary rename, proven by v1's compare and scope rules; still refused, with these texts:

- a rename into or out of the test namespace: `<key>: <old> → <to> makes a test out of a helper or a helper out of a test (go test finds tests by name)`;
- a prefix change: `<key>: <old> → <to> changes what kind of test it is`;
- `TestMain`, and any `Example…` function (go vet ties its name to an identifier): `<key>: <old> is not renamed (TestMain and examples keep their names)`.

A renamed `Fuzz` function's seed directory is D12's check (half B §6), and a renamed test named by a net, a registry `-run`, a timing entry or a law `go_test` is the coordinator's coupled row (§1.3 rule 19's `edits`, or §2.8's re-anchor).

**K3s.** A `literals` entry in a `_test.go` file is located as v1 does (§2.8 of S1.1c-12); the proof prints, with exit 0 too, `subtest <go test id> <decoded from> -> <decoded to>` naming the enclosing top-level declaration's test id (`go:<import path>.<Func>`, the function the literal lies in, whatever its kind). `testlist.py --map` (half B §4) reads the (test, subtest) multisets; this line is for the reviewers and the table.

**The run-pattern rule** (`runpatterns.go`; a test that re-runs itself by name). `internal/runtime/breakit_test.go:89` starts its own test binary with `"-test.run=^TestBkEmitOnUnknownStreamCrashesProcess$"`; a rename that misses the literal makes the child select no test, exit 0, and the parent (which checks only that the child survived) pass while testing nothing. It is the only such literal in the Go tests today (`git grep '"-test\.run='`: one hit). The rule, over every module unit at the before side:

1. A **run pattern** is a constant string argument (`types.Info.Types[e].Value` a string constant, so a `+` chain of constants counts and a value built from `t.Name()` does not) of any call, or element of any composite literal, that is either `-test.run=<re>` or `-run=<re>` (the regexp after `=`), or the element right after a constant `"-test.run"` or `"-run"` in the same argument list or literal (the regexp itself).
2. Split `<re>` as `go test` does (`testing`'s `splitRegexp`: on `/` outside brackets and parentheses); compile the first element with `regexp.Compile` (an error → the pattern is skipped and printed `run pattern at <file:line> does not compile; not judged`).
3. For each test function the map renames (a `go` entry) or moves to another directory (a `moves` entry with `from` ≠ `to`; a move between one directory's two test packages keeps the binary and is not judged here): when the first element matches the **old** name, the literal holding the pattern must be the `from` of a `literals` entry → else **exit 2**: `go[<k>]: the run pattern "<value>" at <file:line> selects <old>; list its rename in literals` (for a move: `moves[<i>]: decls[<j>]: …`).
4. When it is listed: let S_B be the set of test functions of the literal's directory (both test packages: one binary) whose names the first element matches at the before side, each renamed under the map; S_A the same at the after side with the after literal. S_B ≠ S_A → **exit 1**: `run pattern at <file:line>: selects <S_A>, before <S_B under the map>`.

The leftover scan (S1.1c-12 §2.10) already searches a renamed object's declaring package's string tokens for its bare spelling; this rule does not depend on that scope and names the fault.

**The test itself** (lane G2, one commit **before** G2's rename of the test, its own commit with its own plant; a body change, not a K2-del: nothing is removed). In `internal/runtime/breakit_test.go`, `TestBkEmitOnUnknownStreamCrashesProcess` (G2 renames it after this commit):

1. the child's arguments become `"-test.run=^" + regexp.QuoteMeta(t.Name()) + "$", "-test.count=1", "-test.v"` — no literal is left to go stale, so the later rename carries none;
2. after `CombinedOutput`, whatever `err` is, the parent requires the child to have run this test: `if !childRanTest(out, t.Name()) { t.Fatalf("the child ran no test named %s, so the scenario did not run:\n%s", t.Name(), out) }`, before the existing `err` check;
3. `childRanTest` goes into `internal/runtime/helpers_test.go` (G2's file):

```go
// childRanTest reports whether a child test binary run with -test.v started the test name: its output holds the line
// "=== RUN   <name>" exactly, so a child that selected no test, or another test whose name only begins with name,
// does not count.
func childRanTest(out []byte, name string) bool
```

(split `out` on `\n`; true when a line equals `"=== RUN   " + name`).

The commit is a `changed` map (`G2-<n>.json`: `changed` `[{"id": "go:github.com/vorsar/cep/internal/runtime.TestBkEmitOnUnknownStreamCrashesProcess", "finding": "<the table's id for it>", "proof": {"plants": [<one plant file>]}}]`). The plant (§5's form) replaces the child's pattern with `"-test.run=^TestNoSuchTest$"`: against the test before the commit it is **not** red (the gap, recorded), so decision 4's "red before" cannot hold for this assertion — the assertion is new, not changed. The plant proof for a **new** assertion is therefore: red against the test after, and the test after green without it; §5 records this as an added assertion (open point A7). The same commit adds §8 J1's unit test of `childRanTest`, a new test id, so it is a second `changed` entry with its own plant (`childRanTest` returning true for any output: J1 red).

**Comment-only edits stay outside every compare.** The canonical form drops every comment except `//go:` directives (`canon.go:251`, `stripComments`; S1.1c-12 §2.7), so a comment edit inside a rename, move, merge, removal or body-change commit is never a difference, and is read by the reviewers, not proven. The history ids in test comments (about 845 lines, all 169 G7 findings in tests, answer 6) go in **comment-only commits** proven by §2.9. A `//go:` directive is not a comment here: a changed directive differs.

### 2.4 K5 — a test moved across packages (`testmoves*.go`)

```go
// compareTestMoves is K5 for every moves entry: the declarations resolved at both sides, the closure map, the moved and
// copied declarations compared under it, the qualifiers, the harness, the rows and the path literals. differ lines are
// exit 1, refused lines exit 2.
func compareTestMoves(bc, ac *typeCheckedSide, before, after side, m *renameMap) (differ, refused []string)
```

The steps run in this order for each move `i`; a refusal in a step stops that move's later steps (its lines still print).

**2.4.1 Test files only.** Every changed `.go` path ends `_test.go` → else **2**: `moves: <path> is not a test file; a move changes test files only`. (A `doc.go` or `TestMain` a destination needs lands in an earlier commit: §7.6 for the scenario package.)

**2.4.2 Resolve at the before side.** Each `decls[j]` and `copies[j].from` names, in a unit compiling directory `from` whose package name is its `pkg`, a top-level object declared in a `_test.go` file:

- none → **2** `moves[<i>]: decls[<j>]: <from> has no object <path>` (`copies[<j>]: from …` likewise);
- declared in a non-test file → **2** `moves[<i>]: decls[<j>]: <path> is declared in <file>, not a test file`;
- a type listed without one of its methods (`types.NewMethodSet` of `T` and `*T`, methods declared in the package) → **2** `moves[<i>]: decls[<j>]: <T> moves without its method <M>` (copies likewise);
- a `var`/`const` spec declaring several names (`var a, b = f()`) with only some listed → **2** `moves[<i>]: decls[<j>]: <name> shares its declaration with <other>; move both`;
- a `go` entry of the same map naming the object cannot occur (rule 19).

**2.4.3 Resolve at the after side.** Each moved declaration's after place is the package of directory `to` that declares a top-level object of its name (and member):

- in no package of `to` → **1** `moves[<i>]: <path> is not declared in <to> after the move`;
- in both packages of `to` (internal and external test package each declare it) → **2** `moves[<i>]: decls[<j>]: <name> is declared in both <p> and <p>_test of <to>`;
- still declared at its before place (same directory and package) → **1** `moves[<i>]: <path> is still declared at <from> after the move (a duplicate of the test or helper)` (§6 moves 4);
- each `copies[j].to` declared at the after side, in a `_test.go` file of `to` → else **1** `moves[<i>]: copies[<j>]: <to> is not declared after the move`;
- each `copies[j].from` still declared at the after side, and still used there by a declaration of `from` that is not moved → else **2** `moves[<i>]: copies[<j>]: <from> has no use left in <from>; move it (decls) instead of copying it`.

**2.4.4 The closure map κ.** Before-side symbolic keys (S1.1c-12 §2.4) map to after-side keys:

- a moved declaration's key, and every key nested under it (`<pkg path>.<Decl>#…`, its fields and methods), takes its after place's package path (the before package path replaced by the after one; the rest of the key unchanged);
- each copy: `from`'s key and the keys under it → `to`'s;
- every production object of a module package (declared in a non-`_test.go` file) and every object outside the module: itself;
- any other **test** object (declared in a `_test.go` file of any unit) that a moved or copied declaration refers to at the before side → **2** `moves[<i>]: decls[<j>]: <path> uses <key> (<file:line>), a test declaration of <dir> that is neither moved nor copied`. This takes in a test-only exported helper of another package's test file, such as `parser.FragmentValidatorCases` (`internal/parser/fragment_test.go:1057`), which a test moved to another package cannot reach.

**2.4.5 Internal ↔ external, and what the destination can reach** (D5 (5)). For each object a moved or copied declaration refers to:

- an **unexported** production object of a package the destination is not (a move out of `package p` into `p_test` or another package) → **2** `moves[<i>]: decls[<j>]: <path> uses the unexported <key> (<file:line>), which <to package> cannot reach` (§6 moves 9);
- a moved declaration's name already declared at the before side in the destination package by a declaration that is not moved → **2** `moves[<i>]: decls[<j>]: "<name>" is already declared at <file:line> in <to package>`;
- moving into `package p` brings the moved code into p's package scope: any identifier whose binding changes there (a local that now shadows, a name now resolving to p's object) prints a different key and differs at 2.4.6 (exit 1).

**2.4.6 Compare.** Each moved and copied declaration is printed at both sides by astequal's canonical form (`compare.go`'s `rewriteToSymbolicKeys` and `nodeText`), with three normalisations, then compared as text, one pair per declaration (not by astequal's file-context key, which holds the directory):

1. every identifier prints its key, the before side's through κ;
2. **qualifiers**: a selector `x.Sel` whose `x` resolves to a `*types.PkgName` prints as `Sel`'s key alone, so `cep.New` in `package cep_test` and `New` in `package cep` print one key;
3. **path literals** print as `path:<repo path>` (§2.4.9).

Unequal → **1**: `astequal: <after path> differs from <before path> moved`, then S1.1c-12's identifier lines (`<file:line:col>: <spelling> resolves to <after key>, before <before key through κ>`) and, for a statement, the first differing line of the two texts. §6 moves 2 (one statement changed) and 3 (a helper copy with a `t.Fatalf` dropped: the copy's pair differs) land here.

**Qualifier check** (after the compare, so the normalisation cannot hide an unlisted change): for each moved or copied declaration and each package P it refers to, the qualifier written at each side (`""` for an unqualified use, else the `PkgName`'s spelling). A package whose qualifier set differs between the sides must be listed in `qualifiers` under P's **name** (`types.Package.Name()`) with the after side's qualifier → else **2** `moves[<i>]: qualifiers: <name> is written <before q or "unqualified"> before and <after q or "unqualified"> after; list it`. A listed name no package's change matches → **2** `moves[<i>]: qualifiers: "<name>" changes no qualifier`. A listed name two referenced packages share → **2** `moves[<i>]: qualifiers: "<name>" names <n> packages`.

**2.4.7 The harness** (`testmoves_harness.go`). `go test` builds one binary per directory from the package's files, its internal test files and its external test package, and runs every test in it under that binary's `TestMain`. For a directory `d` at a side, H(d) is:

- `testmain`: the canonical text of the `TestMain` declared in any of `d`'s `_test.go` files, keys printed, or `absent`;
- `init`: the multiset of canonical texts of `init` functions in `d`'s `_test.go` files;
- `blank vars`: the multiset of canonical texts of package-level `var _ = …` specs in `d`'s `_test.go` files (an initializer run for its effect);
- `flags`: the sorted names of every `flag.Bool`, `flag.String`, `flag.Int`, `flag.Duration`, `flag.Var`, `flag.*Var` call at package level in `d`'s `_test.go` files, as `name=<default text>`;

and, per moved declaration, `build`: its file's `//go:build` line (or `none`) and the GOOS/GOARCH suffixes of its file name (astequal's `fileContext`, `canon.go:88`).

Checks, each a **1** with one line per difference:

1. H(`from`, before) without the moved declarations' own `flags` = H(`to`, after) without them, **except** the one allowance below → else `harness <from> -> <to>: <part>: before <text>; after <text>` (§6 moves 5: a destination with no goleak `TestMain` → `harness . -> internal/x: testmain: before goleak.VerifyTestMain(m); after absent`).
2. H(`to`, before) = H(`to`, after) and H(`from`, before) = H(`from`, after) except the moved declarations: a move commit changes no harness → else `harness <dir>: <part> changed in a move commit`.
3. each moved declaration's `build` equal at both sides → else `harness <path>: build: before <x>; after <y>`.

**The allowance** (a stricter harness): when `from`'s binary has no `TestMain` and `to`'s is exactly one statement `goleak.VerifyTestMain(m)` (the callee `go.uber.org/goleak.VerifyTestMain`, one argument, the parameter, no options), the `testmain` part is not a difference; printed with exit 0: `harness <from> -> <to>: adds goleak's VerifyTestMain (stricter)`. goleak only adds a failure, so nothing the test checked is lost. (A move from `conformance`, which gets the same `TestMain` in §7.6, needs it only for commits before that.)

**2.4.8 The rows** (`testmoves_rows.go`). For a moved test function N (a `decls` path whose name `isTestFunctionName`, `TestMain` excluded) in directory `d` at a side, R(side, d, N) is the sorted list of:

- `row <id>` for each `gate/registry.json` row whose command runs `gate/runner/rows/race.py`, `unit.py` or `gotest.py`, whose package arguments (after the wrapper, not starting `-`, the value after `-run` excepted) match `d` (`./...` every directory; `./x/...` `x` and below; `./x` exactly; `.` the root) and whose `-run` value, when present, has a first element (split as §2.3 item 2) matching N — the race, the `--repeat` stress, the unit and the single-test rows alike;
- `timing count=<c> timeout_s=<t>` for each `gate/timing.json` `go` entry with `pkg` = `d` (`.` for the root) and `test` = N;
- `law <instrument id>` for each `gate/law.json` instrument whose `go_test` is `<d>.<N>`;
- `net <id>` for each `gate/nets.json` net with `pkg` = `d` and `test` = N.

Each JSON file is read at both sides as rule J reads it (duplicate keys refused). R(before, `from`, N) and R(after, `to`, N) are compared **without the `net` items**: unequal → **1** `rows go:<from import path>.<N> -> go:<to import path>.<N>: before <list>; after <list>` (§6 moves 6: a move from the root to a package no `--repeat` row runs loses `row race-stress-root`). The `net` items are printed, never a difference, because the coordinator re-anchors `gate/nets.json` after the lane (answer 8; §2.8): `re-anchor: net <id> names go:<from>.<N>; it must name go:<to>.<N>`.

A timing or law entry naming a moved test moves in the **same** commit (`gate/timing.json` by `literals` under rule T; `gate/law.json` by `edits` under rule J), which makes the row a W2s row (plan §4). For that, a v2 `moves` entry adds one pair to the token rule (S1.1c-12 §2.8): a decoded string value equal to `from` may become `to` (`"internal/playback"` → `"internal/runtime"`), and the moved test's name is unchanged so needs no pair. A value naming a test that did not move and changes is a rule T or J difference as before.

**2.4.9 Paths and the directory** (`testmoves_paths.go`, D5 (4)). A string literal in a moved or copied declaration is **path-shaped** when its decoded value starts `./` or `../`, or is `testdata` or starts `testdata/`, or `path.Join(<dir>, value)` names a tracked file or directory at that side (`.` included: it names the directory). Such a literal prints as `path:<path.Clean(path.Join(<dir>, value))>` in the compare (`<dir>` `from` at the before side, `to` at the after side), so:

- `"../../docs/language"` moved from `internal/validate` to a directory of another depth, unchanged, prints another repo path → **1** (§6 moves 7); rebased to name `docs/language` from the new directory → equal;
- a value naming a path under `<from>/testdata/` → **2** `moves[<i>]: decls[<j>]: <path> reads <from>/testdata/<rest> (<file:line>); a testdata file does not move under this map` (open point A3);
- a call to `os.Getwd`, `os.Chdir`, `filepath.Abs`, `runtime.Caller`, `runtime.Callers` or `os.DirFS` in a moved or copied declaration → **2** `moves[<i>]: decls[<j>]: <path> calls <func> (<file:line>), whose result depends on the package's directory`;
- a `//go:embed` directive in a moved declaration's file → **2** `moves[<i>]: decls[<j>]: <file> embeds files; a move cannot carry them`.

**2.4.10 What K5 prints at exit 0.** `astequal: <n> declarations moved, <c> copied, <k> tests; harness, rows and paths equal`, after the `harness … adds goleak…`, `re-anchor: …` and `subtest …` lines.

**Worked: §6 moves 1.** `snapshot_test.go` (`package cep_test`) moves whole to `conformance/scenario/scenario_test.go` (`package scenario_test`) with the map of §1.2: `decls` the test, `fcSnapshotSrc` and `fcAB`; `copies` each root helper it reaches (`fcAt`, `fcT0`, `fcCeiling`, `fcCeilingDur`, `fcNew`, `fcDeploy`, `fcInput`, `fcSend`, `fcSink`, `fcStart`, `fcStop`, and those they reach, the closure the proof names when one is missing). Both sides already write `cep.`/`cepio.`/`inmemory.`, so `qualifiers` is `{}`. The harness is equal (`goleak.VerifyTestMain(m)` in both binaries, §7.6), the rows are `row race`, `row unit`, `row race-stress-root` on both sides (§7.3 widens it), and no literal is path-shaped → exit 0. Moved from an internal `package cep` file instead, the same body gains `cep.` before each root object: `qualifiers` `{"cep": "cep"}` → exit 0; with `qualifiers` `{}` → exit 2.

### 2.5 The merge kind (`merges.go`, D11)

```go
// compareMerges proves each merges entry: every dropped copy equal to the kept one, the dropped copies gone after,
// the kept copy unchanged, and every other compared declaration equal with each use of a dropped copy read as a use of
// the kept one.
func compareMerges(bc, ac *typeCheckedSide, before, after side, m *renameMap) (differ, refused []string)
```

1. **Resolve** keep and each drop at the before side as §2.4.2 does (a package-level func, const or var of a `_test.go` file; a type → **2** `merges[<i>]: <path> is a type; merge it in a rename commit` — its methods and fields would need a link set).
2. **The copies are equal.** Each drop's declaration, printed with its own key replaced by keep's (and the keys under it likewise), equals keep's printed declaration at the before side → else **1** `merges[<i>]: <drop> differs from <keep>` with the first differing line (§6 merges 2).
3. **After.** Each drop is not declared → else **1** `merges[<i>]: <drop> is still declared after the merge`; keep is declared and its text equals its before text → else **1** `merges[<i>]: <keep> changed in a merge commit`.
4. **The callers.** Each drop is treated as a v1 rename onto keep's spelling for S1.1c-12 §2.4a's scope rules 2 and 3 (a scope inside or enclosing a re-pointed use declares keep's spelling) → **2** `merges[<i>]: "<keep name>" is declared at <file:line> <in a scope inside | in a scope enclosing> a use of <drop>`; rule 1 (the same scope declares it) is skipped for the keep object itself. Then the canonical compare of every package holding a changed `.go` file runs with each drop's key read as keep's at the before side: a caller left on a drop does not type-check after (exit 2, v1's `type-check …`); a caller changed in any other way differs (exit 1).

### 2.6 Removals and body changes in `-renames` (`removals.go`)

**`removed` (K2-del's declaration side; the proof of what the removal kept is §2.7 or §5's plants).** For each `go:` entry:

1. at the before side, a top-level function of that name in a `_test.go` file of the id's package directory → else **2** `removed[<i>]: <id> is not a test at <before-rev>`;
2. at the after side, absent → else **1** `removed[<i>]: <id> is still declared`;
3. the compare treats the removed declaration's absence as expected; any other test-file declaration absent at the after side is accepted only when, at the before side, every reference to it lies inside removed declarations or other declarations accepted this way (the closure of what only the removed tests used); each is printed `removed with <id>: <key>`; any other absent or changed declaration differs (exit 1);
4. a test of a compared package absent at the after side and not in `removed` → **1** `<id> is removed and the map does not list it` (§6 merges 1, Go's half; an inherited run is Python's, half B §3/§5).

**`changed` (the owner's answer relayed 2026-12-04: body changes in this sprint, each with plants).**

1. Each listed `go:` id present at the before side, the after side, or both (a split's old id may be gone after; a new id absent before) → else **2** `changed[<i>]: <id> is at neither side`.
2. The canonical compare runs over every package holding a changed `.go` file. A differing or added or absent **test function** is accepted only when it is listed; printed `changed <id> (<finding>): plants <n>` → else **1** `<id> differs and changed does not list it` (the Go proof refuses a body difference unless the test is listed).
3. A differing, added or absent **non-test** declaration of a `_test.go` file (a helper the change adds, edits or drops) is accepted only when every reference to it at both sides lies inside listed tests → else **1** `<key> differs and is used by <unlisted test or helper> (<file:line>); list every test it changes`. A production file changed → **2** `changed: <path> is not a test file; a body change changes test files only`.
4. Each plant path is a tracked file at the after side → else **2** `changed[<i>]: plant <p> is not in the commit`. Running the plants (red against the test before **and** red against the changed test after; one per assertion the change touches) is §5's, with `gate/bench/mutate.py`'s worktrees; the Go proof does not run them.

### 2.7 K2-del's covered-statement form for Go — `astequal -covered` (`covered.go`)

For each `removed` entry with a `go:` id and `"covered": "unchanged"` (none → **2** `the map has no Go removal with a covered proof`), grouped by package directory `d`:

1. **Only tests changed.** Every changed `.go` path ends `_test.go` → else **2** `covered: <path> is not a test file; a removal changes test files only` (so every production block keeps its position).
2. **Run.** In each side's throwaway worktree (S1.1c-12 §2.13's adapter; the after side may be the work tree), **twice**: `go test -count=1 -covermode=set -coverpkg=./... -coverprofile=<tmp>/<side>-<k>.out ./<d>` (`.` for the root), from the module root, the environment the adapter already gives `go` (the pinned toolchain on PATH). A non-zero exit → **2** `covered: go test ./<d> at <rev>: exit <n>: <last 20 lines of output>`.
3. **Parse** each profile with the standard library: first line `mode: set`, then `<import path>/<file>:<l1>.<c1>,<l2>.<c2> <stmts> <count>`; the covered set is {(`<repo path>`, `<l1>.<c1>,<l2>.<c2>`) : count > 0}, the repo path the import path with the module prefix removed. A line that does not parse → **2** `covered: <profile>:<line>: not a cover profile line`.
4. **Stable.** The two runs of one side give the same set → else **2** `covered: <d>: the covered set differs between two runs at <rev> (<n> blocks); the covered-statement form cannot prove this removal; use plants` (S1.1c-7's PQ2-S9: it must match over two runs).
5. **Equal.** before = after → **0**: `astequal: covered: <d>: <n> blocks covered at both sides`. Else **1**, one line per block: `astequal: covered: <d>: - <file>:<span>` (lost) / `+ <file>:<span>` (gained), lost first.

The pure core takes the four profiles' bytes:

```go
// coveredVerdict compares the covered sets of one package's tests: two profiles per side, each set taken from the
// blocks with a count above zero; an unstable side is refused, unequal sides differ.
func coveredVerdict(dir string, before, after [2][]byte, module string) (differ, refused []string)
```

`runCovered` is the adapter (`exec.Command("go", …)` with `cmd.Dir` the worktree; `context.WithTimeout` of 15 minutes per run, a timeout → **2** `covered: go test ./<d> at <rev>: timed out after 15m`).

### 2.8 Rule N under test ids — the coordinator's re-anchor commit (`netsrule.go`, D9, answer 8)

A lane's rename or move commit leaves a net that names the old test stale (`nets-anchors` red on the lane commits between); the coordinator's next commit, `X-<n>.json`, re-anchors them. It is a re-anchor map (§1.3 rule 19): `edits` only, all on `gate/nets.json`.

1. **The pairs the re-anchor follows.** Every schema-2 map tracked at the before side under `docs/sprints/s1-1c-13-renames/` gives pairs: a `go` entry renaming a test function, (`<dir>`, old) → (`<dir>`, `to`); a `moves` test declaration, (`from`, N) → (`to`, N); a `literals` entry in a `_test.go` file, a subtest pair (decoded `from` → decoded `to`). Chains compose (a rename then a move gives (`d`, old) → (`d'`, new)).
2. **Each edit is a pair.** For each net an `edits` entry changes, its (`pkg`, `test`[, `subtest`]) before and after the edits must be (x, y) for a composed pair x → y → else **2** `edits[<i>]: net <id>: go:<pkg>.<test> -> go:<pkg'>.<test'> is not a rename or move of a committed map`. Fields `test`, `subtest`, `pkg` take only such edits; every other field keeps v1's rule N (exactly equal, or path forms and edits for the mutation fields).
3. **Every Go net names a test after.** For every net at the after side with `pkg` and `test`, `test` is a top-level test function of a `_test.go` file of directory `pkg` (from the after side's type check) → else **1** `net <id>: go:<pkg>.<test> names no test at the after side`. This is how a stale net left out of the re-anchor turns the proof red, not only `nets-anchors`.

`gate/bench/rename_nets.py` applies the same three steps to a net's `py` field with the Python id pairs (half B §3 gives them); TG owns both files (plan §4).

### 2.9 Comment-only commits

A commit that changes only comments in `.go` files (the G7 findings in tests, history ids in comments, D10's comment-scan fixes) carries no map. Its proof is the plain mode, `astequal <parent> <commit>`: every Go file the diff names compared with comments stripped and `//go:` directives kept → exit 0 means no syntax tree changed. The ledger (half B §5) runs it for every map-less commit touching `.go` files; a non-Go file in such a commit is read by the reviewers.

### 2.10 The new refusals and differences, in one list

All lines start `astequal: `; refusals print, then `astequal: refused`, exit 2.

- Map: §1.3 rules 2, 4–6, 12, 14–19.
- K3: `<key>: <old> → <to> makes a test out of a helper or a helper out of a test …` · `… changes what kind of test it is` · `<key>: <old> is not renamed (TestMain and examples keep their names)`.
- Run patterns: `go[<k>]: the run pattern "<value>" at <file:line> selects <old>; list its rename in literals` (2) · `run pattern at <file:line>: selects <set>, before <set>` (1).
- K5: 2.4.1–2.4.9 as written (2 for what the proof cannot judge or the map does not describe; 1 for a moved test that checks or runs differently).
- Merges: §2.5 items 1–4. Removals and body changes: §2.6. Covered: §2.7. Re-anchor: §2.8.

## Half B — what it reads from the seam (read before §3)

*Half B builds on §1's map, `"schema": 2`, exactly as half A's §1 gives it, plus the owner's two answers of 2026-12-04 that the coordinator relayed during W0: test bodies may change in this sprint, each through a `changed` entry with a plant proof; and every history id in a test comment is fixed in this sprint. Where half B needs something the seam does not give, it says so here and in "Open points (half B)". Every tool below runs from the pinned proof build (D15; S1.1c-12's note §3.1 "the pinned build"), with the lane repository as the working directory.*

| Seam item | What half B reads | Where |
|---|---|---|
| map path | `docs/sprints/s1-1c-13-renames/<lane>-<n>.json`, named by §1.1's pattern | §4, §5 |
| schema | every map half B's tools write or read in this sprint carries `"schema": 2`; a `"schema": 1` map (S1.1c-12's, `docs/sprints/s1-1c-12-renames/`) still loads (`tools/astequal/rmap.go:227`, `gate/bench/rename_map.py:448`) | §4.1, §5.3 |
| `go`, `py` | a `go` entry whose `object` is a package-level function named `Test…`, `Fuzz…`, `Benchmark…` or `Example…` renames a Go test id; a `py` entry whose `object` is a class or a `test*` method of a class in a `test_*.py` module renames a Python test id | §4.2 |
| `files` | a `.py` pair renames or moves a module (K4p), within or across directories | §3.2, §4.2 |
| `literals` (K3s) | an entry scoped to one test carries that test's id; half B calls the key `test` | open point B-3 |
| `moves` | Go: `decls` that are test functions move their ids from `from`'s package to `to`'s | §4.2 |
| `merges` | helpers only: no test id changes | §5.3 |
| `removed` | `id`, `what` (`test` or `inherited-run`), `proof` (`{"plants": [...]}` or `{"covered": "unchanged"}`) | §4.2, §5.4 |
| `changed` (owner, 2026-12-04) | `[{"id": "<test id>", "finding": "<finding id>", "proof": {"plants": ["<path>"...]}}]`; a split lists the old id and every new id; a merge of tests lists every old id and the new id | §3.4, §4.2, §5.4 |
| one kind per commit | §1.3's rule 19: a map holds one kind of change, so a `changed` map holds nothing that renames or moves; both loaders refuse the mix, and half B relies on it | §3.4, §5.4 |
| comment-only commits | proven by `tools/astequal`'s plain mode (comments outside every compare; half A, §2) for Go files | §5.5 |
| Python definition moves | **not in the seam.** S4 copies borrowed names into support modules, and the lanes re-point and delete: half B needs a Python form of `moves` | §3.3, open point B-2 |

**Test ids** (half A's §1, the same form everywhere: maps, the sidecar, the tools' output). Go ids are `testlist.py`'s, `go:<import path>.<Name>` (`go:github.com/vorsar/cep/internal/runtime.TestDrainBarrier`; the root package is `go:github.com/vorsar/cep.<Name>`; the second module's packages start `github.com/vorsar/cep/gate/proofs/`). Python ids are `py:<dotted id>` as `unittest.TestCase.id()` gives them. `testlist.canonical_id` (§4.2) checks an id has this form and refuses any other, the repo-directory form `go:internal/runtime.TestX` included.

## 3. The Python proof — `gate/bench/renamecheck.py`, extended

*S1.1c-12's note §3 stands; this section adds four rules and changes nothing it decided. New code goes in two new rule modules under the layering of S1.1c-12's §3.1 annotation (each imports `rename_map` and `rename_scopes` only; neither imports `renamecheck`): `gate/bench/rename_paths.py` (§3.2) and `gate/bench/rename_pymoves.py` (§3.3). `renamecheck.compare` calls them; `ImportGraphTest` and `FreshImportTest` (`gate/bench/tests/test_renamecheck.py`) gain both modules.*

### 3.1 What changes in `renamecheck.compare`

In this order, before the canonical compare (`renamecheck.py:61`):

1. `refused += rename_paths.path_refusals(before_index, after_index, rmap)` (§3.2's refusals).
2. `refused += rename_pymoves.move_refusals(before_index, after_index, rmap)` (§3.3's refusals).
3. `refused += changed_refusals(rmap)` (§3.4: a `changed` id must be a Python test id; the loader's rule 19 already keeps a `changed` map free of renames and moves).
4. The canonical forms (`_canonical_forms`, `renamecheck.py:305`) take two more inputs: `paths: dict[tuple[str, int, int], str]` (§3.2: each evaluated path expression's node position → its target), and `skip: frozenset[str]` (§3.4: the qualified names of the `changed` tests whose bodies are not compared). `_compared_modules` (`:255`) pairs §3.3's source and destination modules as it pairs a `files` move.
5. After the compare, when nothing differs: `rows = rename_pymoves.runner_rows(before_registry, after_registry, before_tracked, after_tracked, moved_paths)` (§3.5), printed and judged.

`Verdict` gains one field, `rows: tuple[str, ...] = ()`, printed after `checked` as `renamecheck: rows <line>`.

### 3.2 K4p across directories: `__file__` paths rebased

**The problem** (§0 item 8; RQ-3). A module that builds a path from its own location — `REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))` in `gate/runner/tests/test_run_guard.py:17`, `gate/canary/tests/test_workflow.py:12`, `gate/canary/tests/test_commands.py:19` and 22 more test modules; `pathlib.Path(__file__).parents[3]` in `gate/bench/tests/test_renamecheck.py:27`; `pathlib.Path(__file__).parent / "testdata" / …` in `test_rename_glob.py:11` — reads the same text at a new depth and names another directory. K4p compares text, so today it says equal.

**The rule.** For every `files` pair `p → p'` whose directories differ (`posixpath.dirname(p) != posixpath.dirname(p')`), and for every module that reads `<moved module>.__file__` (`gate/bench/tests/test_nets.py:496` reads `nets.__file__`), every *path expression* is evaluated to the repository path it names, at the before side from `p` and at the after side from `p'`. The canonical form replaces each maximal path expression with the call `__repo_path__("<target>")`; the before side's target is first passed through the map's `files` moves (a target equal to a moved file's `from` becomes its `to`). The existing compare then decides: equal only if every path names the same repository file or directory, or the moved file's new self, and all other code is equal. A pair within one directory keeps S1.1c-12's behaviour (no evaluation; its `__file__` reads still name the module itself, and §3.7 of that note already holds the rest).

**Path expressions** (`rename_paths.evaluate(node: ast.expr, here: str, names: Mapping[str, str]) -> str | None`; `here` the module's repo-relative path; `names` the path names in scope; returns the target or None when `node` is not a path expression):

| Form | Value |
|---|---|
| `__file__` (the module's own; a name never rebound in the module) | `here` |
| `M.__file__`, `M` bound by an import to a repo module | that module's path at that side |
| `os.path.abspath(x)`, `os.path.realpath(x)`, `os.path.normpath(x)`, `os.fspath(x)`, `str(x)`, `pathlib.Path(x)`, `Path(x)` (bound by `from pathlib import Path`), `x.resolve()`, `x.absolute()` | `x`'s value |
| `os.path.dirname(x)`, `x.parent` | the parent of `x` |
| `x.parents[k]`, `k` an integer constant ≥ 0 | the (k+1)-th parent of `x` |
| `os.path.join(x, s1, …)`, `x / s`, `x.joinpath(s1, …)`, every `s` a string constant without a leading `/` | `x` joined with the constants, normalised (`..` resolved) |
| a name bound exactly once in its scope (by `symtable`) to a path expression, at module level or in a function (`REPO`, `HERE`, `GATE`, `TESTDATA`, `root` in `test_rename_nets.py:670`) | the value of its binding |

A target is repo-relative and normalised (`""` is the repository root). A target above the root is written `"../<rest>"` (so `test_run_guard.py` moved to `gate/tests/` with four `dirname()` calls names `".."`, the repository's parent, and differs from the before side's `""`). Path names follow the scope rules of S1.1c-12's §3.3 (a name bound twice, or bound in a loop, is not a path name).

**Refusals (exit 2), each with its text:**

- `__file__` of a moved module (its own, or `M.__file__` read elsewhere) used other than as the innermost operand of a path expression — `__file__.rsplit("/", 1)`, `f"{__file__}"`, `__file__[:-3]`, a call to a function that is not a form above: `files[<i>]: <module>:<line>: __file__ is used in a form the proof does not evaluate; a move across directories needs the plant proof`.
- A path name rebound (assigned twice, augmented, deleted, or `global`-assigned in a function) in a moved module: `files[<i>]: <module>:<line>: <name> holds a path and is bound more than once; the proof cannot tell which value a read sees`.
- A string constant passed to a path form that is absolute (`"/x"`): `files[<i>]: <module>:<line>: an absolute path in a path expression`.

**What it does not do.** A path built from the working directory (`os.getcwd()`, a relative string opened directly) is not depth-dependent: every Python row runs with the repository root as the working directory (`gate/runner/rows/__init__.py`, the shim), so such a path is unchanged by a move. A dotted module name in a string (`"gate.runner.tests.test_x"`) is S1.1c-12's §3.6 string rule (a `literals` or `kept` entry) and §5.6's selector check.

**Functions (`gate/bench/rename_paths.py`):**

```python
@dataclasses.dataclass(frozen=True)
class PathUse:
    module: str          # dotted module
    line: int
    col: int
    target: str          # repo-relative, normalised; "../x" above the root

def path_uses(module: rename_scopes.PyModule, here: str, side_paths: Mapping[str, str]) -> tuple[list[PathUse], list[str]]: ...
    # every maximal path expression of the module and the refusal lines; side_paths: dotted module -> path at this side
def path_refusals(before: dict[str, rename_scopes.PyModule], after: dict[str, rename_scopes.PyModule], rmap: rename_map.RenameMap) -> list[str]: ...
def rebased_targets(before: dict[str, rename_scopes.PyModule], after: dict[str, rename_scopes.PyModule], rmap: rename_map.RenameMap) -> tuple[dict[tuple[str, int, int], str], dict[tuple[str, int, int], str]]: ...
    # (before side, after side): (module, line, col) -> target, the before targets passed through the files moves
```

### 3.3 Support-module moves (S4 and the lanes' re-points)

**The shape the plan gives** (§2 S4; the Python table brief's layout). The S4 owner lands each `support_<topic>.py` with copies of every borrowed name and re-points nothing; the lanes then re-point their imports to the support module and delete the borrowed definitions. A base `TestCase` that holds tests and is borrowed becomes a test-free base in the support module, its tests staying in their own module. Three commit forms follow, each with one map:

| Form | The commit | The map (open point B-2: a Python form of `moves`) |
|---|---|---|
| **copy** (S4) | adds `support_<topic>.py` holding copies of names of test modules; nothing else changes | `moves: [{"from": "<test module, dotted>", "to": "<support module, dotted>", "decls": [], "qualifiers": {}, "copies": [{"from": "<module>:<name>", "to": "<module>:<name>"}…]}]` |
| **re-point** (lanes P1–P5) | changes imports `from <A> import X` → `from <S> import X` and deletes `A:X` | `moves: [{"from": "<A>", "to": "<S>", "decls": ["X", …], "qualifiers": {}, "copies": []}]` |
| **base split** (S4) | a borrowed base class `A:C` with tests becomes `S:C` (every statement of `C` but its `test*` methods) and `A:C` becomes `class C(S.C)` holding only its `test*` methods | the copy form, with the entry's `"split": ["C"]` |

**Equality under a move** (`rename_pymoves`): for a copy or a re-point, the object `S:X`'s canonical form (S1.1c-12's §3.2, docstrings removed) must equal `A:X`'s after every reference to a name `A:Y` with `Y` in the entry's `decls` or `copies` is rewritten to `S:Y`. Every other name `X`'s body reaches must resolve, on both sides, to the same repo object (a production import, a standard-library name) — the closure: `A:X` may not refer to an `A` name that does not move (`S` would then have to import from a test module, which the cross-import row refuses).

**Refusals (exit 2):**
- `moves[<i>]: <A>:<X> refers to <A>:<Y>, which does not move; add it to decls or copies` (the closure).
- `moves[<i>]: <S>:<X> is not a copy of <A>:<X>: <first differing statement>` — exit 1, not 2: a difference, listed in `differ` (case: a copy weakened on the way).
- `moves[<i>]: <S> imports the test module <A>` (a support module importing a test module, D8).
- `moves[<i>]: a re-point leaves <A>:<X> in place` (a re-point commit that does not delete the definition: two live copies) and `moves[<i>]: <A>:<X> is deleted but <file>:<line> still imports it from <A>`.
- `moves[<i>]: <from> and <to> are not Python modules of this map's side` (a `from` or `to` that is not a tracked `.py` module at its side: `A` at both sides, `S` at the after side for a copy and at both for a re-point).
- Base split: `S:C`'s body must equal `A:C`'s before body without its `test*` methods, in order; `A:C`'s after body must equal its before `test*` methods, in order, plus its docstring; `A:C`'s after bases must be exactly `(S.C,)` (a name bound to `S:C`), and `S:C`'s bases `A:C`'s before bases. Any other change: `moves[<i>]: split <C>: <what differs>` (exit 1). A `setUp`, `setUpClass` or class attribute left in `A:C` after a split: `moves[<i>]: split <C>: <name> stays in the test module; a split moves every statement but the tests` (exit 2).

**Why the test ids hold.** A copy adds no test (a support module is never loaded as a test module; its classes are test-free bases or plain helpers, and §6.5's widened pytests rule admits it). A re-point keeps every test id of `A`. A split keeps every `A.C.test_*` id (the method resolution order puts `A.C`'s tests before `S.C`'s helpers, which hold no tests). A borrower that subclassed `A:C` before (and so ran its tests a second time) subclasses `S:C` after and loses those inherited ids: each is a `removed` entry with `"what": "inherited-run"` (§5.4).

### 3.4 Test bodies (`changed`)

**The rule.** A commit whose map has a `changed` entry is a body-change commit: by §1.3's rule 19 the map holds only `changed` entries (and, for a split or a merge of tests, the `changed` entries of every old and new id) — no `go`, `py`, `files`, `moves`, `merges`, `removed` or `literals` entry; the loader refuses a mix with rule 19's message (half A), before renamecheck runs. In such a commit the canonical compare replaces the body of every test the `changed` entries name, at both sides, with `pass`, and a test that exists at one side only is compared as absent at the other only when its id is listed; every other statement of every changed module must be equal. A difference elsewhere is exit 1, `<module>: <label> differs; a test body changes only through a changed entry`. The plants are run by the ledger (§5.4), not here.

**`changed_refusals(rmap: rename_map.RenameMap) -> list[str]`** — `changed[<i>]: <id> is not a Python test id` for a `go:` id in a map renamecheck proves (one language per map, S1.1c-12's rule 6); a Go `changed` map is half A's proof's.

In a rename or move commit (no `changed`), a test whose body differs at all is exit 1 as today (`<module>: <Class.method> differs`).

### 3.5 The row that runs a moved module

Rows choose test modules by directory pathspecs (`gate/registry.json`: `pytests` `:(glob)gate/**/test_*.py` minus `gate/proofs/drivers/**`, `gate/bench/**`, `gate/runner/**`; `pytests-runner` `gate/runner/**`; `pytests-bench` `gate/bench/**`; `pyfloor` five named files; the five `proofs*` rows by driver path), and `gate/timing.json`'s `py` ids choose what the nightly `stress` row runs. A move to another directory may change the row (a move out of `gate/runner/tests/` to `gate/tests/` goes from `pytests-runner` to `pytests`), which is expected; what must not happen is a module that no row runs, two rows run, or a narrower row family.

**`runner_rows(before_registry: str, after_registry: str, before_tracked: Sequence[str], after_tracked: Sequence[str], moved: Mapping[str, str]) -> tuple[list[str], list[str]]`** — for each moved module path `p → p'`, the rows of each wrapper (`gate/runner/rows/pytests.py`, `gate/runner/rows/pyfloor.py`, `gate/proofs/row.py`) whose `expected_scope` pathspecs, matched against the tracked list of that side with `fnmatch` under git's `:(glob)` rules (`**` crosses `/`, `*` does not; `:(glob,exclude)` removes), hold the path. Returns (printed lines, refusal lines):
- printed: `renamecheck: rows <p'>: <wrapper short name> <before rows> -> <after rows>` for every wrapper where either side holds it (`pytests pytests-runner -> pytests`).
- refused (exit 2): `rows: <p'>: no <wrapper> row runs it after the move` when the before side had one; `rows: <p'>: <wrapper> rows <a> and <b> each run it`; `rows: <p'>: pyfloor ran it before the move and does not after; edit the pyfloor row's expected_scope in this commit` (pyfloor names files, so a move must carry an `edits` entry on the registry and law pointers, as S1.1c-12's rule J).

The scopes check (`gate/runner/rows/scopes.py`, `pytests.py:56`) stays the run-time net: at T2 every pytests row names a module that no row runs. `gate/timing.json`'s coarse ids are §4.4's.

## 4. The test-list comparer — `gate/bench/testlist.py`, with maps, subtests and coarse ids

### 4.1 Command line

```
python3.15 -I -B <proof-worktree>/gate/bench/testlist.py <before-rev> <after-rev> [--map <map.json>]... [--no-subtests]
```

With no `--map`, the behaviour of S1.1c-12's note §4 is unchanged (the existing tests stay green). Each `--map` is read with `rename_map.load_map` at `<after-rev>` (a path in `docs/sprints/s1-1c-13-renames/` or `s1-1c-12-renames/`); several maps compose in the order given (a later map's `from` reads the earlier map's result), which the ledger uses to judge a whole range. `--no-subtests` skips §4.3 (the dry run's first pass only; never in a proof). Exit codes and line prefixes as today: 0 equal, 1 one line per finding, 2 a listing or run that could not be made, or a map the comparer refuses.

### 4.2 The id map (pure)

```python
GO_MODULES = (("", "github.com/vorsar/cep"), ("gate/proofs", "github.com/vorsar/cep/gate/proofs"))
TEST_FUNC = re.compile(r"(Test|Fuzz|Benchmark|Example)(?![a-z])\w*")   # go test's own rule: the letter after the prefix is not lower case

def canonical_id(test_id: str) -> str: ...
    # the id itself when it is "go:<import path>.<Name>" (the import path under one of GO_MODULES' module paths, Name
    # matching TEST_FUNC) or "py:<dotted id>"; raises Failure("not a test id: <id>") for anything else, a repo-directory
    # Go id included

@dataclasses.dataclass(frozen=True)
class IdMap:
    renamed: Mapping[str, str]                          # canonical old id -> canonical new id (renames and moves)
    removed: Mapping[str, str]                          # canonical id -> "test" | "inherited-run"
    changed: frozenset[str]                             # every id a changed entry names (old and new)
    literals: Mapping[str, tuple[tuple[str, str], ...]] # canonical test id -> (old subtest literal, new) pairs, K3s

def id_map_of(maps: Sequence[tuple[str, rename_map.RenameMap]], before_ids: Collection[str]) -> IdMap: ...
def compare_ids(before: Sequence[str], after: Sequence[str], idmap: IdMap) -> tuple[list[str], list[str]]: ...
```

**`id_map_of`** derives the id changes of each map, then composes them in order:
- `go` entry, `object` a package-level name matching `TEST_FUNC`, in package `pkg` (the entry's `pkg`; an external test package `p_test` reads as `p`'s import path, since `go test -list` prints `p`'s): `go:<pkg>.<object>` → `go:<pkg>.<to>`.
- `moves` (Go) entry: every `decls` name matching `TEST_FUNC`: `go:<import path of from>.<Name>` → `go:<import path of to>.<Name>` (renamed too when a `go` entry of the same map renames it).
- `py` entry on a test module (`module` is a `test_*` module of a `tests` package, or a proof driver): a class `C` → every before id `py:<module>.C.<m>` → `py:<module>.<to>.<m>`; a method `C.m` with `m` starting `test` → `py:<module>.C.m` → `py:<module>.C.<to>`.
- `files` `.py` pair: every before id under the old dotted module → the same id under the new module.
- Python `moves` (§3.3): none (a copy or re-point changes no test id; a split keeps the ids).
- `removed`: the id, with its `what`.
- `changed`: every id listed.
- `literals` with a `test` key: `(from, to)` of the string literal's contents, for that test.

**Refusals (exit 2), each `testlist: map <path>: <text>`:** two old ids onto one new id — `<old1> and <old2> both map onto <new>` (§6 comparer 4); a mapped, removed or changed old id absent before — `<id> is not a test at <before-rev>` (comparer 5); an id both renamed and removed — `<id> is renamed and removed`; a `changed` id that is also renamed or moved — `<id> is changed and renamed; a body change is its own commit`.

**`compare_ids`** maps every before id through `renamed` (an id absent from it maps to itself) and drops the `removed` ids; it then drops every id in `changed` from both sides (a split's old and new ids, a merge's), and returns (removed, added) as today's `diff_ids` does on the rest. An unmapped `-` or `+` is exit 1 naming the id (comparer 2 names both ids; comparer 6, a test added in a rename commit, is a `+`). A `changed` id that is not where its entry says (an old id present after, a new id absent after) is exit 1: `testlist: changed <id> is still present` / `testlist: changed <id> is missing`.

### 4.3 The (test, subtest) multisets

**Which tests.** At both sides, the comparer runs: every test whose id the map renames or moves (`renamed`'s keys at the before side, values at the after side); every test a K3s `literals` entry names; and every test declared in a `_test.go` or `test_*.py` file the commit changes, so a literal changed in a test the map does not name is seen (§6 comparer 7's second key). A `changed` test is not run (its plants prove it).

**Go.** Per package, one `go test -json -count=1 -run '^(<A>|<B>|…)$' <pkg>` with the gate's Go environment (each name `re.escape`d, `-timeout` the package's own `gate/registry.json` unit timeout; the root module and `gate/proofs` as today's listing). The multiset is every `Test` field of an event whose `Action` is `"run"`: `TestX` and `TestX/sub`, `TestX/sub/deeper`. A test that fails or is skipped at either side is exit 2: `testlist: <id> did not pass at <rev>: <first output line>` (a rename commit never changes an outcome; a skip would hide a subtest set).

**Python.** One run per side in the worktree: `python3.15 -I -B -c PY_SUBTEST_PROGRAM <result-file> <id>...`, which loads each id with `unittest.defaultTestLoader.loadTestsFromName`, runs the suite with a result class that records `test.id()` at `startTest` and `subtest.id()` at every `addSubTest` call (CPython calls it for a passing subtest too, with `outcome` None), and writes `{"ran": [...], "failed": [...]}`. A failure or error is exit 2 as for Go.

**The subtest names under the map.** Go rewrites a subtest name before printing it (spaces become `_`, a non-printable rune is quoted, a repeated name gets `#01`, `#02`): `go_subtest_name(literal: str) -> str` reproduces `testing.rewrite` (`gate/bench/mutate.py:305`'s `go_rewrite` is that function; reuse it). The before multiset is mapped: the top level through `renamed`; a level equal to `go_subtest_name(from)` of a K3s pair of that test, with any `#NN` suffix kept, becomes `go_subtest_name(to)`. Python subtest ids map their test id prefix the same way, and a K3s pair replaces the `[<msg>]` or `(<k>=<v>)` text it names.

**The verdict.** The mapped before multiset must equal the after multiset: a difference is exit 1, one line per element, `testlist: - <id>/<subtest>` or `testlist: + <id>/<subtest>` (comparer 8: a moved table test that runs one subtest fewer).

### 4.4 The coarse ids of `gate/timing.json` and `gate/nets.json`

**What a coarse id is.** `gate/timing.json`'s `py` list names a whole module (`gate.runner.tests.test_stop_children`) and two classes (`gate.runner.tests.test_clock.RealTimers`, `gate.hooks.tests.test_gitnexus_reindex.Overlap`); its `go` list names top-level tests, each of which runs its subtests; `gate/nets.json`'s Go nets name a test (with or without a `subtest`), its Python nets a method. Each such entry selects a set of tests; a split that empties part of it is green in every row (`gate/runner/stress.py:11-13` is red only when the id selects nothing).

**`expand_entries(timing: str, nets: str, ids: Collection[str], subtests: Mapping[str, Collection[str]]) -> dict[str, frozenset[str]]`** (pure) — entry key → the set it selects at one side: `timing:py:<id>` → every listed Python id equal to `<id>` or under `<id>.`; `timing:go:<pkg>.<test>` → `{go:<import path>.<test>}`; `nets:<net id>` → for Go, the test, or with `subtest` the subtests under `<test>/<subtest>` (by §4.3's multiset); for Python, the method.

**The rule.** At both sides the comparer reads both files and expands every entry. For `gate/timing.json`, the after entry that corresponds to a before entry is the one with the mapped id (the id itself, through `renamed` at module, class or method level); its after set must equal the before set mapped through the id map, minus `removed` ids and `changed` ids. A difference is exit 1: `testlist: gate/timing.json <id>: selects <n> tests after, not the <m> mapped from before: - <lost id>` (one line per lost id; comparer 9: `StressHarness` moved out of `test_stop_children` while the file keeps the module id). A before entry with no corresponding after entry: `testlist: gate/timing.json <id>: no entry after; its tests lose the stress row`. For `gate/nets.json`, only the before side is read (the coordinator re-anchors nets after a lane's commits, answer 8, so the after file may be stale between): every element of a before net's mapped set must exist at the after side — `testlist: gate/nets.json <net id>: <id> selects no test after the map` — and whether the re-anchor itself is right is the nets proof's (half A, §2; `gate/bench/rename_nets.py`).

### 4.5 Adapter, cost and tests

`compare_revisions(before: str, after: str, maps: Sequence[str], subtests: bool) -> tuple[int, list[str]]`: the listing as today (`ids_at_revision`), then `id_map_of`, `compare_ids`, then §4.3's runs in the same worktrees (`mutate.Worktrees`), then §4.4. The listing costs 4–10 s a side (S1.1c-12 note §4); §4.3 runs only the named tests (a typical lane commit touches one package; the root package's tests take about a minute under `-count=1`). The pure functions are tested on in-memory lists; one adapter test per language on a temp repository, as `gate/bench/tests/test_testlist.py` does today.

## 5. The test ledger — `gate/bench/testledger.py`, and its sidecar

*A new script on `gate/bench/renameledger.py`'s model (pure checks over parsed inputs; an adapter of `git show`, `git log`, `git diff-tree`; exit 0 all hold, 1 one finding per line, 2 an input it cannot read or a git, worktree or tool failure). It imports `gate.bench.gorun`, `mutate`, `rename_map` and `testlist`; nothing imports it. `renameledger.py` is S1.1c-12's and stays unchanged.*

```
python3.15 -I -B <proof-worktree>/gate/bench/testledger.py <base> <head> --through <W1|W2|W3> \
    --astequal <proof-bin> [--prove] [--comment-ids]
```

`--prove` runs every commit's proofs (§5.4); without it the ledger checks shapes and data only (seconds, for T2-speed runs on a branch). `--comment-ids` runs §5.9's report alone. The prefix of every line is `testledger: `.

### 5.1 The sidecar — `docs/sprints/s1-1c-13-tests.json`

Written from the classification table in W0 and changed in the same commit as every table edit; the Markdown view `docs/sprints/s1-1c-13-tests.md` is **rendered from it** by `testledger.py --render <sidecar> <out.md>` (so the check of §5.3 is byte equality, not a parse of a Markdown table). Schema:

```json
{"schema": 1,
 "topics": [{"word": "lifecycle", "why": "the app lifecycle tests of the root package"}],
 "rows": [
  {"kind": "file", "old_path": "…", "new_path": "…", "level": "unit|semantics|scenario", "proof": "none|K4|K4p|K5|merge|split",
   "ids": ["G3-12"], "why": "…", "lane": "G1", "wave": "W2", "pr": 2, "commit_group": "root/rename"},
  {"kind": "test", "old_id": "go:…", "new_id": "go:…|py:…|null", "old_file": "…", "new_file": "…|null", "level": "…",
   "proof": "none|K3|K3s|K4|K4p|K5|K2-del|merge|changed", "ids": [], "asserts": "…", "coupled": ["<file>:<line>"],
   "rows_before": ["race-stress-root"], "rows_after": ["race-stress-scenario"], "lane": "…", "wave": "…", "pr": 2, "commit_group": "…"},
  {"kind": "subtest", "old": "<test id>/<literal>", "new": "<test id>/<literal>", "where": "<file>:<line>", "ids": [], "lane": "…", "wave": "…", "pr": 2},
  {"kind": "helper", "old": "…", "new": "…", "old_file": "…", "new_file": "…", "proof": "K3|K4|K4p|merge|copy", "callers": 3, "ids": [], "lane": "…", "wave": "…", "pr": 2},
  {"kind": "comment", "id": "G7-12", "where": "<file>:<line>", "fix": "…|delete", "why": "…", "lane": "…", "wave": "…", "pr": 2},
  {"kind": "disposition", "id": "G3-12", "disposition": "fixed by <row key>|rejected: <reason>|forwarded: <sprint>: <reason>|gone: <reason>"}
 ]}
```

The row kinds and their fields are the table brief's (`table/BRIEF.md`), plus `lane`, `wave` (W1, W2, W3) and `pr` (1–4) on every row but `disposition`. A test row with `new_id: null` is a removal (`proof: K2-del`); a test row with `proof: changed` is a body change (owner, 2026-12-04). **Row keys** (what a `fixed by` names): `file:<old_path>`, `test:<old_id>`, `subtest:<old>`, `helper:<old_file>:<old>`, `comment:<id>`.

**`parse_sidecar(text: str) -> Sidecar`** refuses (exit 2), first failing rule deciding, each `testledger: sidecar: <text>`: not JSON / duplicate key (the strict decoder of `rename_map`); top level not `{"schema": 1, "topics": [...], "rows": [...]}`; a row whose `kind` is not one of the six (`row <i>: kind "<k>" unknown`); a row missing a field of its kind or holding another (`row <i>: missing "<f>"` / `row <i>: unknown key "<f>"`); a value of the wrong type (`row <i>: <f> must be <type>`); an enumerated field out of its set (`row <i>: <f> "<v>" is not one of <set>`); two rows with one key (`row <i>: <key> listed twice`); an id not canonical (§4.2, `row <i>: <id> is not a test id`).

### 5.2 Check 1 — the finding ids

The universe is a constant of the script, `FINDING_IDS: Mapping[str, tuple[str, ...]]`, written once in W1 from M4 and the survey's lists, per group: `G3` (258 ids; G3-26, -61, -62 are gone and need a `gone:` disposition), `G4` (234), `G8` (the 122 in tests), `G7` (the 169 in tests), `carried` (the 30 renames S1.1c-7 carries), `forward` (S1.1c-12's 57, 55 live). A T2 test pins the count of each group.

Findings: `id <id> missing` (no disposition row) · `id <id> doubled` · `id <id>: not a finding id of this sprint` · `id <id>: disposition "<d>" is not fixed by, rejected:, forwarded: or gone:` · `id <id>: rejected without a reason` · `id <id>: forwarded without a sprint and a reason` · `id <id>: fixed by <key>, which is no row` · `id <id>: fixed by <key>, which does not list it in ids` (the row must carry the id) · `row <key>: <id> has no disposition row` (an id carried by a row with no disposition).

### 5.3 Checks 2 and 3 — the sidecar against its view and against the maps

**Check 2.** The committed `docs/sprints/s1-1c-13-tests.md` equals `--render`'s output for the committed sidecar: `table: not what --render writes from the sidecar; re-render it`.

**Check 3.** The maps in `<base>..<head>`, with those already on `<base>` (S1.1c-12's annotated rule: an earlier wave's PR proved its own), against the sidecar rows whose wave is at most `--through`:
- **Test ids.** `testlist.id_map_of` over every map gives `renamed`, `removed` and `changed`. The sidecar's test rows give the same: a row `old_id → new_id` with `proof` not `K2-del` or `changed` is a rename or move; `new_id: null` with `K2-del` a removal; `proof: changed` a body change (for a split, one row per new id with the same `old_id`). Each must equal: `sidecar <old_id>: → <new_id> has no map` / `map <path>: <old> → <new> is not in the sidecar` / `sidecar <old_id>: removed has no removed entry` / `map <path>: removed <id> is not in the sidecar` / likewise for `changed`.
- **Subtests.** Each subtest row has a K3s `literals` entry (its test key equal to the row's test id; its `from`/`to` the literals): `sidecar subtest <old>: no literals entry` / `map <path>: literals <file>:<line> renames a subtest no row lists`.
- **Files.** Each file row with `new_path ≠ old_path` and proof `K4`/`K4p` is a `files` entry; with `K5`, a Go `moves` entry carrying it; with `merge`, its tests' rows: `sidecar file <old_path>: → <new_path> has no map` / `map <path>: files <from> → <to> is not in the sidecar`.
- **Helpers.** Each helper row is a `go`/`py` rename (`K3`), a `files` or `moves` entry (`K4`, `K4p`), a `merges` entry (`merge`), or a Python `moves` copy (`copy`): the same two directions of finding.
- Each map's `commit` equals its commit's subject (S1.1c-12's rule): `map <path>: commit "<c>" is not the subject of <sha12>`.

### 5.4 Check 4 — every commit

Each commit of `<base>..<head>` is exactly one of these kinds, decided from its changed paths and its map; anything else is `commit <sha12> "<subject>": not a kind the ledger knows`. Through W1 only the commits that add a map are walked (PR 1's tools are code; S1.1c-12's rule).

| Kind | Shape | With `--prove`, the proof run at the pinned build (each must exit 0) |
|---|---|---|
| **rename or move** | adds exactly one map with no `changed` entry | Go map: `<proof-bin> -renames <map> <parent> <sha>` and, where it has `moves`/`merges`/`removed`, §2's modes (half A); Python map: `renamecheck.py <map> <parent> <sha>`; both: `testlist.py <parent> <sha> --map <map>`; each `removed` entry: its K2-del proof (below) |
| **body change** | adds exactly one map holding only `changed` entries; changes only the test files of those ids and the map | `testlist.py <parent> <sha> --map <map>` (ids), the Python proof on Python files (§3.4: everything but the listed bodies equal), §2's equivalent for Go (half A); each `changed` entry's plants (below) |
| **comment** | no map; every changed file is a `.go` or `.py` file whose change is comment- or docstring-only (§5.5) | §5.5: Python files by the ledger's pure check, Go files by `tools/astequal`'s plain mode (half A, §2) |
| **nets re-anchor** | changes only `gate/nets.json` | the nets proof over the maps since the previous re-anchor (half A, §2; D9) |
| **law** | changes only `gate/registry.json`, `gate/law.json`, `gate/timing.json`, `tools/importcheck/rules.json`, `docs/architecture/ARCHITECTURE.md`, `.md` files (the coordinator's commits; read through the LAW Δ block) | none here; the PR's LAW Δ is read by the owner |
| **docs** | every path ends `.md`, or is the sidecar beside its rendered view | — |
| **marker** | only `gate/current-sprint` and `gate/sprints.json` | — |

A commit adding two maps: `commit <sha12> "<subject>": adds <n> maps`. A body-change commit that changes a path other than its tests' files and its map: `commit <sha12> "<subject>": a body-change commit changes only the tests it lists` (the map itself holds one kind of change by §1.3's rule 19).

**K2-del proof of a `removed` entry** (2026-11-20 decision 4). `{"plants": [<path>...]}`: each path is a plant file under `docs/sprints/s1-1c-13-plants/`, `{"schema": 1, "plants": [{"id": "<plant id>", "file": "…", "find": "…", "replace": "…" | "patch": "…", "before": {"pkg": "…", "test": "…"[, "subtest": "…"]} | {"py": "…"}, "after": {…}, "timeout": "120s"}]}` — one plant per assertion of the removed test or run. Each plant is applied, through `gate.bench.mutate` as `gate/bench/nets.py` does (`mutate.changes_from`, `mutate.target`), at the parent with its `before` target (the removed test or run) and at the commit with its `after` target (a remaining test): both must be **caught** (red). Findings: `removed <id>: plant <plant id> is not caught by <before target> at <parent>` / `… not caught by <after target> at <sha>` (§6 merges 3) / `removed <id>: plant file <path> does not exist at <sha>` / `removed <id>: <n> plants for <m> assertions` (for a Python body, `m` counts its calls to `self.assert*` and `self.fail`, a helper call counting once; Go's count is half A's; open point B-5). `{"covered": "unchanged"}`: Go — `go test -count=1 -coverprofile` of the package's tests at the parent with and without the removed test (`-skip '^<Test>$'`), the sets of covered blocks (count > 0) equal (half A, §2, owns the Go form); Python — the executed lines of the production modules (every tracked `gate/**.py` that is not a test or support module), recorded with the standard library's `trace.Trace(count=True, trace=False)` over the module's suite at the parent with and without the removed id, equal: `removed <id>: the covered set changes: +<file>:<line>` / `-<file>:<line>`.

**Plants of a `changed` entry** (owner, 2026-12-04). The same plant files, with `before` the test's old id and `after` the test's new id (for a split, each new id that takes the assertion): each plant caught at the parent by the old test and at the commit by the new one: `changed <id>: plant <plant id> is not caught by <target> at <rev>`. A `changed` entry with no plant: `changed <id>: no plant; a body change needs one per changed assertion`.

### 5.5 Check 5 — comment commits change only comments and docstrings

*(Owner, 2026-12-04: every history id in a test comment is fixed in this sprint, about 845 lines across test files and support modules. Comment-only edits are outside both proofs' compare, so this check stands in for them.)*

**Python** (`comment_only_py(before: str, after: str) -> str`, "" when it holds): `ast.dump(tree, include_attributes=False)` of both sides equal after S1.1c-12's docstring removal (`renamecheck._remove_docstrings`), unless the module reads docstrings (`renamecheck._reads_docstrings`: then docstrings count as code); and the directive comments (`renamecheck._directive_comments`: `noqa`, `type:`, `pragma`, `fmt:`, `isort:`, `ruff:`, `mypy:`, `pyright:`, the coding line) equal as lists.

**Go**: the commit's Go files are proven by `tools/astequal`'s plain mode (half A, §2: comments are outside every compare), run by the ledger as `<proof-bin> <plain-mode arguments of §2> <parent> <sha>` on each changed `.go` file; its exit 1 or 2 is the finding below with the proof's first line. Whether a directive comment (`//go:`, `//nolint`, `//line`) counts as code is that mode's rule, not the ledger's.

Findings: `commit <sha12>: <file>: not a comment-only change: <first differing token or statement>` / `commit <sha12>: <file>: a directive comment changed`. The check reads only `.go` and `.py` files; a comment commit with any other path (other than the sidecar and its view, which a G7 fix updates) is not this kind.

### 5.6 Check 6 — no selector left stale (the test-id leftover check)

*(Coordinator, during W0. A string that spells a test id selects that test at run time: `internal/runtime/breakit_test.go:89` re-runs itself with `"-test.run=^TestBkEmitOnUnknownStreamCrashesProcess$"`, so a missed rename makes the child select nothing and pass. S1.1c-12's leftover scan is by object and reads Python strings only for Python objects (`gate/bench/rename_scan.py:1-5`), so `gate/bench/tests/test_nets.py:34` and `:106`, which spell the Go test `TestBreakitActivateRacesRemove` that lane G2 renames, are outside it.)*

**The spellings** (`testlist.selector_spellings(old: str, new: str | None, before_ids: Collection[str]) -> list[Spelling]`, pure; `Spelling(text: str, kind: str, near: str | None)`):
- Go `go:<path>.<Name>`, renamed (`Name` changes) or removed: `Name` as a whole word (no `[A-Za-z0-9_]` either side). When another test of another package has the same `Name` at the before side, the spelling carries `near` = the package's repo directory, and a hit counts only in a file that also spells that directory (`./<dir>`, `<dir>`, or the import path).
- Go, moved (package changes, name kept): `Name` with `near` = the old directory, a hit counting only where the same JSON object or array, or else the same physical line, also spells the old directory (`gate/baseline/regen.py:248`'s form, `gate/timing.json`'s and `gate/nets.json`'s `{"pkg", "test"}` objects, a registry `command` array).
- Go subtest (K3s): `<Name>/<go_subtest_name(old literal)>` and, in `gate/nets.json`, a net with `test: <Name>` and a `subtest` whose first level is the old literal.
- Python `py:<M>.<C>.<m>`: if `M` changes (module renamed or moved), `M` as a dotted token (not preceded by `[\w.]`, not followed by `\w`) and its path `M` with `/` for `.` plus `.py`; else if `C` changes, `<M>.<C>` as a dotted token; else if `m` changes, `<M>.<C>.<m>` as a dotted token, and `m` alone as a whole word when no other Python test at the before side has the method name `m`. A removed id: the same spellings of the id itself.

**Where.** Every tracked file at the commit's after side that is not in the history set (§5.7), whole contents (code, strings, comments, JSON, YAML, Makefile, Markdown), except the commit's own map and the sidecar and its view.

**The verdict.** Each hit is a finding unless the commit's map lists it as a `kept` entry (S1.1c-12's §1.2 source form `{file, line, index, text}`; `kept` carries the reason in review), or the file is in the annotated set (§5.7) and the hit's paragraph holds an annotation naming the new spelling (or `removed`): `<file>:<line>: <spelling> selects the old test <old id>; rename it, keep it with a kept entry, or annotate it`. Hits in `gate/nets.json` are deferred, by answer 8: they must be gone at the next commit that changes `gate/nets.json` (the coordinator's re-anchor) and at `<head>`: `gate/nets.json:<line>: <spelling> still selects <old id> after the re-anchor <sha12>`.

**What runs another test by id today** (the coordinator's question, by `git grep` at the sprint's base): a Python driver passes a dotted test module to a subprocess — `gate/proofs/drivers/test_pyfloor.py:16` (`MODULE = "gate.toolchain.tests.test_install"`, in the shim's argv at `:54`); the canary matches failures by id in `gate/canary/pin_tests.json` (four ids under `gate.toolchain.tests.test_manifest` and `test_toolchain_lines`); `gate/timing.json`'s four `py` ids (loaded by name, `gate/runner/stress.py:159`); `gate/nets.json`'s 129 `py` ids (run by `gate/bench/mutate.py`). Strings that spell a real test id as fixture data: the canary's tests (`gate/canary/tests/test_commands.py:20-21`, `test_f1b_pin_tests.py:11-12`, `test_breakit_s11c4.py:10`, `test_breakit2_s11c4.py:11`, `test_fix_s11c4.py:20`, `test_sort.py:13`, `test_summary.py:104`, `:120`) and `gate/bench/tests/test_nets.py:34`, `:106`. Go: `internal/runtime/breakit_test.go:89` (the self re-run), `gate/baseline/regen.py:248` (`-run ^TestBaseline$ ./internal/playback`), the registry's `gotest.py -run` rows. No Python test runs another by `python -m unittest <id>` or `loadTestsFromName` of a tracked test id (the hits of `loadTestsFromName` are in `gate/runner/stress.py` and `gate/bench/testlist.py`, which load ids they are given). Every one of these is a §5.6 hit when its test is renamed, moved or removed.

### 5.7 Check 7 — the history set, the annotated set, and `checked`

**The history set** (D10; approved at G1): the files whose old names stay as they were written. As git pathspecs, a constant `HISTORY` of the ledger:

```
:(glob)docs/sprints/s[0-9]*.md        every sprint's plan check, design notes, record and table
:(glob)docs/sprints/s[0-9]*.json      every sprint's sidecar (s1-1c-12-renames.json, s1-1c-13-tests.json)
:(glob)docs/sprints/s[0-9]*/**        plant batches and rename maps (s1-1c-7-plants/, s1-1c-12-plants/, s1-1c-12-renames/, s1-1c-13-renames/, s1-1c-13-plants/)
docs/sprints/history.md
docs/sprints/decisions.md             recorded decisions, annotated, never rewritten (ground rule 4)
:(glob)docs/reviews/**
```

Every other tracked file is **live** — `docs/sprints/README.md`, `00-sprint-model.md`, `sprint-plan.md`, `docs/development/**`, `docs/language/**`, `docs/architecture/**`, `README.md`, every source, data and law file. **The annotated set**, live files that keep an old name beside a dated annotation instead of a rewrite: `:(glob)docs/architecture/adr/*.md` and `:(glob)docs/architecture/review/*.md`. An annotation is the text `*(annotated YYYY-MM-DD:` in the same paragraph (the lines between blank lines) as the old name, and it names the new spelling (or the word `removed`).

**The narrowed `checked`.** A map's `checked` path must be in the history set (S1.1c-12 accepted any `.md`, `rename_map.py:837`, RA-8). Both loaders apply it as §1.3's rule 11 (half A writes the rule; its patterns are exactly `HISTORY`, with the message `checked[<i>]: <p> is live; fix the leftover or keep it`, unchanged), and a T2 test holds the list: `test_the_history_set_is_the_approved_list` asserts `testledger.HISTORY` equals the literal list above and that `rename_map`'s patterns equal it.

### 5.8 Check 8 — the table against the tree and the naming rule (D13)

Pure functions over the sidecar, the tracked list at `<head>` and the listing:
- **Every test file has a row, where it says.** The tracked files at `<head>` that are `*_test.go`, `test_*.py`, `support.py` or `support_<topic>.py`, outside any `testdata/` directory, equal the sidecar's file rows' `new_path` (rows of waves at most `--through`; files of later waves at their `old_path`): `tree <path>: no file row` / `row file:<old_path>: <new_path> is not in the tree`.
- **Every test id at the head is the table's.** The listing at `<head>` (testlist's) equals the listing at `<base>` mapped through the sidecar's test rows: `tree <id>: not the table's new id` / `row test:<old_id>: <new_id> is not a test at <head>`.
- **Every file is named for a production file or a listed topic.** `X_test.go` needs `X.go` in its directory, or `X` (or, for `X_<word>_test.go`, `X`) in `topics`, or the shared-helper names `helpers_test.go`, `<topic>_helpers_test.go` with `<topic>` listed, or `main_test.go` (goleak's `TestMain`), or `doc_test.go`: `name <path>: <X> names no file of its directory and no listed topic`. `test_X.py` in `<pkg>/tests/` needs `<pkg>/X.py`, `<pkg>/X/` (a subpackage), or `X` in `topics`; a proof driver `test_<row>_*.py` needs `<row>` to be a registry row id: `name <path>: <X> names no module of <pkg> and no listed topic`.

Through PR 1–3 the check judges the rows of waves at most `--through`; the T2 test that judges the whole tree (`test_every_test_file_is_named_for_a_module_or_a_listed_topic`) is added at W3s, red first, beside the two rows turned on.

### 5.9 Report — history ids left in test comments (`--comment-ids`, at the combine)

*(Owner, 2026-12-04: report-only unless a reviewer confirms each hit.)* Reads every comment and docstring of the tracked test files and support modules at `<head>` (Go: `//` and `/* */` comments by the state machine of §5.5; Python: `tokenize` `COMMENT` tokens and docstrings) and prints `<file>:<line>: <id kind>: <text>` for each match of: sprint ids (`\bS\d+(?:\.\d+)+[a-z]?(?:-\d+)?\b`, and the token forms of `gate/testnames.json`'s sprint-id rule), review and fix-round words (`\bbreak[- ]?its?\b`, `\bfix[- ]rounds?\b`, `\bretro\b`), decision ids (`\bD\d+\b`), finding ids (`\b(?:G\d+[a-z]?|RA|RQ|DA|DQ|NR|WA|BA|PR\d+Q)-\d+\b`, `\b(?:QB|QA|BK|PQ|PA|CV)\d+\b`), wave and lane ids (`\bW\d[a-z]?\b`, `\blane [A-Z]\d?\b`), and owner dates (`\b20\d\d-\d\d-\d\d\b`). It exits 0 with its count line `testledger: <n> history ids in test comments (report only)`; the reviewer confirms each hit, and a confirmed hit is a comment row of the sidecar fixed in a comment commit. The list's lines are recorded in the PR's record.

### 5.10 Functions (`gate/bench/testledger.py`)

```python
SIDECAR = "docs/sprints/s1-1c-13-tests.json"
TABLE = "docs/sprints/s1-1c-13-tests.md"
MAPS = "docs/sprints/s1-1c-13-renames/"
PLANTS = "docs/sprints/s1-1c-13-plants/"
HISTORY: tuple[str, ...]                     # §5.7, git pathspecs
ANNOTATED: tuple[str, ...]                   # §5.7
FINDING_IDS: Mapping[str, tuple[str, ...]]   # §5.2

def parse_sidecar(text: str) -> Sidecar: ...                                   # §5.1, raises Unreadable
def render(sidecar: Sidecar) -> str: ...                                       # the .md view
def check_ids(sidecar: Sidecar) -> list[str]: ...                              # §5.2
def check_view(sidecar: Sidecar, view: str) -> list[str]: ...                  # §5.3 check 2
def check_maps(sidecar: Sidecar, maps: Mapping[str, rename_map.RenameMap], added: Mapping[str, tuple[str, str]],
               on_base: Mapping[str, rename_map.RenameMap], through: str, before_ids: Collection[str]) -> list[str]: ...
def commit_kind(changes: Sequence[tuple[str, str]], rmap: rename_map.RenameMap | None, through: str) -> str: ...  # §5.4
def comment_only_py(before: str, after: str) -> str: ...                       # §5.5
def comment_only_go(repo: str, astequal: str, parent: str, sha: str, files: Sequence[str]) -> list[str]: ...  # §5.5, astequal's plain mode
def stale_selectors(texts: Mapping[str, str], spellings: Sequence[testlist.Spelling], kept: Sequence[rename_map.KeptString],
                    history: Callable[[str], bool], annotated: Callable[[str], bool]) -> list[str]: ...  # §5.6
def in_pathspecs(path: str, pathspecs: Sequence[str]) -> bool: ...            # git's :(glob) rules, pure
def check_tree(sidecar: Sidecar, tracked: Sequence[str], head_ids: Collection[str], base_ids: Collection[str],
               registry_rows: Collection[str], through: str) -> list[str]: ...   # §5.8
def comment_history_ids(path: str, text: str) -> list[str]: ...                # §5.9
def ledger_findings(repo: str, base: str, head: str, through: str, astequal: str, prove: bool) -> list[str]: ...
```

## 6. The new rows and checks

*Each lands red first on its §8 cases. The two rows are registered at the combine (W3s), red first on the real tree, as decided (2026-11-20 decisions 5 and 6; Appendix A item 5; D7, D8): lane TP lands their code, word list, plants and drivers in PR 1, the drivers reading a literal `ROW_SPEC` equal to the registry entry below; W3s's commit adds the registry and law entries and switches each driver to `support.registry_row(ROW)` (deleting `ROW_SPEC`), so the driver proves the registered row from then on. A new driver falls inside the `proofs` row's glob (`gate/registry.json`, `proofs`: `gate/proofs/drivers/test_*.py` minus its excludes), so no proofs row changes.*

### 6.1 The `testnames` row (D7)

**The tool** (`gate/runner/testnames.py`, a leaf, standard library only):
- **Scope.** `in_scope(path)` also admits `support.py` and `support_<topic>.py` (the support-module name of §6.5's rule), outside `testdata` (RQ-6 a). The proof drivers' `gate/proofs/drivers/support.py` is in.
- **Exit.** `main` exits 1 when there is a hit (one line per hit, sorted, then the count line `testnames: <f> files, <n> names; <h> hits in <k> files`), 0 with none, 2 as today. `--report` keeps today's exit 0 with hits (the count line ends `(report only)`), for the table writers and the T0 measurement. The module docstring's "S1.1c-13 registers the row and adds the failing exit" is replaced by what the code does.
- **The word list** (`gate/testnames.json`, schema 1 unchanged), extended for §0 item 11's misses; each new or widened rule red first on new rows of the golden table (`gate/runner/testdata/testnames/golden.json`, `names`, numbered after its last row):

| Rule id | Pattern (whole run of tokens) | Catches | Change |
|---|---|---|---|
| `sprint id` | unchanged | | |
| `review step` | unchanged | | |
| `lane or wave` | unchanged | | |
| `review id with a digit` | `(?:qb\|qa\|bk\|pa\|pq\|cv\|cvi\|cg\|ar\|br\|ra\|rq\|da\|dq\|nr\|ba\|wa\|vscf\|pr\|f\|g\|r\|h\|w)\d+[a-z]?` | `TestVSCF1…`, `test_f1_feeds`, `test_pr3_case`, `pecG1Rows`, `test_w1_…` | widened |
| `review-role or sprint-shorthand prefix` | `bk\|qa\|qb\|pq\|pa\|cv\|cvi\|cn\|q2\|pb\|vsc` | `vsc_known_issues`, `vscRule` | `vsc` added |
| `decision id` | `d\d+(?:_\d+)?` | `TestRuleClock_D1_…`, `TestQuiet_D5_…`, `d1_test.go` | new |
| `review word alone` | `^(?:fix\|fixes\|review\|reviews)$` | `class Fix` (`gate/toolchain/tests/test_fix_s11c4.py:55`) | new; a whole name only, so `test_the_refusal_names_the_fix` is not hit |

**Measured on the sprint tree** (this note, `gate/runner/testnames.py`'s own `names`, `tokens` and `match` over every tracked `*_test.go`, `test_*.py`, `support.py` and `support_*.py` outside `testdata`): 537 files, 10,385 names; today's list 427 hits in 106 files; the extended list **477 hits in 124 files** (+50: decision id 14, review id with a digit 23, the `vsc` prefix 8, review word alone 5). The added hits include data-named constants (`gate/baseline/tests/test_regen.py`'s `F10`, `F09`, `R10`, `R09`; `gate/runner/tests/test_parts.py`'s `D0`, `D1`, `REVIEW`; `test_rows_py.py`'s `D1`, `D2`, `NOT_D2`, `ONLY_D2`; `FIX` in `gate/coverage/tests/test_main.py` and `gate/proofs/drivers/test_cifresh_planted.py`; `gate/runner/tests/support.py`'s `fix`). Each is a table row (answer 7: an id used as data is renamed for the behaviour, the id kept in the body) or, for a word the owner reads as plain English, a narrowed pattern, at G1. The T0 run of D7 repeats this measurement on the branch before G1 and records it.

**The wrapper** `gate/runner/rows/testnames.py`:

```python
"""The testnames row: no test file, test module or support module is named for a sprint, review, lane, wave,
decision or finding id. Each hit of gate/runner/testnames.py's word list over the row's files is a failure line;
GATE_COVERED counts the files read."""
def main(argv: list[str]) -> int:
    row_dir = rows.start()
    paths = [rows.show(p) for p in rows.read_list(argv[1])]
    lines, hits = testnames.report(paths, testnames.load_rules(testnames.WORDS))   # a Fault or ValueError: one failure line, covered 0
    rows.covered(len(paths))
    return rows.finish(lines[:-1])                                                   # the hit lines, without the count line
```

**Registry entry** (W3s):

```json
{"id": "testnames", "job": "lint", "tiers": ["T0", "T1", "T2", "T3", "T4"], "blocking": true, "timeout_s": 120, "needs": [],
 "scope": ["test", "tools", "proofs"],
 "expected_scope": ["git", ":(glob)**/*_test.go", ":(glob)**/test_*.py", ":(glob)**/support.py", ":(glob)**/support_*.py", ":(glob,exclude)**/testdata/**"],
 "min_wants": 1, "lands_in": "S1.1c-13", "exclusive": false,
 "command": ["python3.15", "-I", "-B", "-X", "utf8", "gate/runner/rows/testnames.py", "{files}"]}
```

`min_wants` is 1, not the file count: at T0 the runner cuts a git scope to the staged paths (`gate/runner/scope.py:65`) and `verdict.decide` applies `min_wants` at every tier (`gate/runner/verdict.py:64`), so a commit that stages one test file covers 1; a narrowed scope is caught by `covered ≠ expected` and by the instrument's pinned `expected_scope` (as `archcheck`'s, `min_wants` 1 at T0).

**Law instrument** (W3s; `gate/testnames.json` joins the instrument's `code`, so a word-list change is in the LAW Δ):

```json
{"id": "testnames", "row": "testnames", "lands_in": "S1.1c-13",
 "code": ["gate/runner/rows/__init__.py", "gate/runner/rows/testnames.py", "gate/runner/testnames.py", "gate/runner/workers.py", "gate/term.py", "gate/testnames.json"],
 "proofs": [{"path": "gate/proofs/drivers/test_testnames_planted.py", "cases": 8}],
 "tiers": ["T0", "T1", "T2", "T3", "T4"], "min_wants": 1,
 "expected_scope": ["git", ":(glob)**/*_test.go", ":(glob)**/test_*.py", ":(glob)**/support.py", ":(glob)**/support_*.py", ":(glob,exclude)**/testdata/**"]}
```

**Plants** (`gate/proofs/drivers/test_testnames_planted.py`, class `TestNamesPlanted(support.DriverTest)`, its world: `copy_gate()`; each red case asserts the row red with `exit 1: <the hit line>` and the hit line exactly): one per language and kind of D7, a green twin, and the T0 case — see §8.6.

**The word-list pin** (`gate/runner/tests/test_testnames.py`, new class `WordList`): `NAMING_RULE_SAMPLES`, one sample name per token of 2026-11-20 decision 5 (`s1_1c_7`, `S3_2b_1` sprint ids; `breakit`, `fix_round` review steps; `lane_a`, `wave2`; `qb3`, `bk2`; and each prefix `bk`, `qa`, `qb`, `pq`, `pa`, `cv`, `cvi`, `cn`, `q2`, `pb` as `<prefix>_world`), plus one per extension (`TestRuleClock_D1_X`, `TestVSCF1X`, `test_pr3_case`, `test_f1_feeds`, `Fix`). `unmatched(rules) -> list[str]` returns the samples no rule matches; the test asserts it is empty for the committed list, naming each sample it misses (RQ-6 d).

### 6.2 The cross-import row (D8)

**The tool** `gate/runner/testimports.py` (a leaf, standard library only, like `testnames.py`):

```python
TEST_MODULE = re.compile(r"test_\w*")            # the last dotted part of a test module's name
@dataclasses.dataclass(frozen=True)
class TestImport:
    line: int
    form: str        # "import", "from-module", "from-name", "relative", "import_module", "__import__", "loader", "runpy"
    target: str      # the dotted name or path as written (relative: with its dots)
def constant_text(node: ast.expr) -> str | None: ...   # a str constant, a + of constants, an f-string of constants
def test_imports(path: str, text: str) -> list[TestImport]: ...
def failure_lines(path: str, text: str) -> list[str]: ...   # "<path>:<line>: <form> imports the test module <target>; borrow from a support module"
```

**Red forms** (every one in the tree today except the last three; RQ-7): `import a.b.test_x` and `import a.b.test_x as y` (`form "import"`); `from a.b.test_x import Y` (`from-module`); `from a.b import test_x` and `from a.b import test_x as y` (`from-name`: an imported name matching `TEST_MODULE`; `gate/bench/tests/test_rename_glob_cover.py:12`, `gate/baseline/tests/test_breakit_s3_3_2.py:15`); `from .test_x import Y` and `from . import test_x` (`relative`); `importlib.import_module(<c>)` and `__import__(<c>)` with `constant_text(<c>)` whose last dotted part matches `TEST_MODULE`; `importlib.util.spec_from_file_location(_, <c>)`, `importlib.machinery.SourceFileLoader(_, <c>)`, `runpy.run_path(<c>)`, `runpy.run_module(<c>)` with a constant naming a `test_*.py` file or module (`loader`, `runpy`). A support module importing a test module is the same failure (its path shows it). **Not judged:** a non-constant argument — `gate/runner/tests/test_timing.py:226` imports each `gate/timing.json` id's module by computed name to check it resolves, which is not borrowing; the module docstring states the limit.

**The wrapper** `gate/runner/rows/testimports.py`: reads `files.nul`; a file that does not parse is a failure line `<path>: does not parse: <msg> (line <n>)`; `rows.covered(len(paths))`; `rows.finish(sorted(lines))`.

**Registry entry** (W3s):

```json
{"id": "testimports", "job": "lint", "tiers": ["T0", "T1", "T2", "T3", "T4"], "blocking": true, "timeout_s": 120, "needs": [],
 "scope": ["tools", "proofs", "docs"],
 "expected_scope": ["git", ":(glob)gate/**/tests/*.py", ":(glob)gate/proofs/drivers/*.py", ":(glob)docs/language/checks/*.py"],
 "min_wants": 1, "lands_in": "S1.1c-13", "exclusive": false,
 "command": ["python3.15", "-I", "-B", "-X", "utf8", "gate/runner/rows/testimports.py", "{files}"]}
```

(`gate/**/tests/*.py` holds `gate/tests/*.py` too: `**` matches no directory as well. T0 to T4 as `ruff`: the check parses each staged file once; the plan names no tier, so this is the note's choice for G1, as the naming row's.)

**Law instrument** (W3s):

```json
{"id": "testimports", "row": "testimports", "lands_in": "S1.1c-13",
 "code": ["gate/runner/rows/__init__.py", "gate/runner/rows/testimports.py", "gate/runner/testimports.py", "gate/runner/workers.py", "gate/term.py"],
 "proofs": [{"path": "gate/proofs/drivers/test_testimports_planted.py", "cases": 7}],
 "tiers": ["T0", "T1", "T2", "T3", "T4"], "min_wants": 1,
 "expected_scope": ["git", ":(glob)gate/**/tests/*.py", ":(glob)gate/proofs/drivers/*.py", ":(glob)docs/language/checks/*.py"]}
```

### 6.3 The fuzz seed check (D12)

In `gate/runner/rows/gofuzz.py` (a `code` path of the `fuzz-parser` and `fuzz-decoder` instruments: the change shows in the LAW Δ; no new row, no new instrument):

```python
SEED_DIR = re.compile(r"(?:(.+)/)?testdata/fuzz/([^/]+)/[^/]+")   # <package dir>/testdata/fuzz/<Target>/<seed file>

def seed_targets(tracked: Sequence[str]) -> dict[str, set[str]]: ...
    # package dir ("." for the root) -> the target names that have a tracked seed directory
def missing_targets(seeds: Mapping[str, set[str]], listed: Mapping[str, set[str]]) -> list[str]: ...
    # "<dir>/testdata/fuzz/<Target>: no fuzz target <Target> in ./<dir>; rename the seed directory with its target", sorted
```

`listed` comes from Go itself, never from a regular expression over source (`tools/archcheck/archcheck_test.go:1026` declares a `FuzzX` as archcheck's own fixture): `go test -list '^Fuzz' ./<dir>` per package that has seeds, with the gate's Go environment, the names it prints before its `ok` line. The T2 test `gate/runner/tests/test_fuzz_seeds.py` runs it on the real tree (today one package, `internal/event`, one directory `FuzzDecode/`) and holds the pure functions to §6's two cases.

### 6.4 The test-file name check (D13)

The pure functions are §5.8's, in the ledger; the T2 test that judges the whole tree is added at W3s, red first, beside the two rows: `gate/bench/tests/test_testledger.py::TreeNames.test_every_test_file_is_named_for_a_module_or_a_listed_topic`, reading the committed sidecar's `topics`.

### 6.5 Support modules in the pytests rows (W1, lane TP)

`gate/runner/rows/pytests.py:30` admits only `__init__.py` and `support.py` beside the test modules of a `tests` directory and names any other file at `:79-82`, so `support_rows.py`, `support_vulns.py` and `support_apidiff.py` (S4) and naming rule 13's `support_<topic>.py` would be red in every pytests row the moment S4 lands them. TP's W1 change, red first:

```python
ALLOWED_IN_TESTS = frozenset({"__init__.py", "support.py"})
SUPPORT_MODULE = re.compile(r"support_[a-z][a-z0-9]*(?:_[a-z0-9]+)*\.py")   # support_<topic>.py, the topic in snake case
...
elif "tests" in path.split("/")[:-1] and not name.startswith("test_") and name not in ALLOWED_IN_TESTS \
        and not SUPPORT_MODULE.fullmatch(name):
    found.append(f"{path}: not a test module: a tests directory holds test_*.py, __init__.py, support.py and support_<topic>.py")
```

`pytests.py` is a `code` path of the `pytests`, `pytests-runner` and `pytests-bench` instruments (LAW Δ). Every test that pins the old message text changes with it, in the same commit.

### 6.6 The pytests rows' floors as modules move

`pytests-runner`'s `min_wants` is 86, exactly today's tracked test modules under `gate/runner/**`; lane P2 removes 8 modules and moves 3 to the new `gate/tests/` (which `pytests`'s `:(glob)gate/**/test_*.py` already scopes, and which needs `gate/tests/__init__.py` in the commit that creates it: `pytests.py:94`'s `missing_init`). Every merge, removal or move of a test module changes the floors of the rows it leaves and joins (`gate/registry.json` and the instrument's `min_wants` in `gate/law.json`, both) to the new exact counts. These are the coordinator's files, changed by W3s. The coordinator's message asks for the floors to move in the same commit as each merge or move; under S1.1c-12's proofs that commit cannot be proven, because a map's `edits` reach string values only (§1.3 rule 12) and rule J reads a changed integer as a difference (exit 1). This note's recommendation, open point B-6: a floor that falls moves in a law commit just before the move (`covered` still equals the larger scope, so `covered ≥ min_wants` holds), and a floor that rises moves in a law commit just after it; every commit stays green and each move commit stays provable.

## 7. The scenario package, and the coordinator's first W1 commit

*D6, answers 3–5 and 12, and the owner's answer relayed 2026-12-04 that `conformance/` gets the root's checks too (open point A5). Read against `tools/archcheck/main.go`, `gate/runner/rows/race.py`, `gate/runner/docsync.py`, `gate/coverage/main.py`, `gate/registry.json`, `gate/law.json` and `gate/runner/tests/test_rows_go.py` at e4fc4f43.*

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
- **File names inside:** one file per story, named for it (D2: `<topic>_test.go`); shared helpers in `helpers_test.go`, each a K5 copy of the root `fc*` helper it came from (D6; Q13 keeps copies across packages).
- **An empty package passes:** with `TestMain` and no test, `go test` prints `testing: warning: no tests to run` and the package passes; the `unit` and `race` rows fail only a whole run with no `run` event (`gate/runner/rows/unit.py:46-47`), and the other packages always run tests.

### 7.2 Its import rule (`tools/importcheck/rules.json`)

| Key | Entry added |
|---|---|
| `imports` | `"conformance/scenario": ["", "rule", "io", "io/*"]` |
| `test_external` | `"conformance/scenario": ["go.uber.org/goleak"]`, `"conformance": ["go.uber.org/goleak"]` |
| `external`, `fences`, `test_imports`, `test_fences` | none for either package |

The `note` string gains one sentence (data, read by people): `conformance/scenario holds the end-to-end scenarios and imports public packages only, as conformance does; the tests of both may import goleak.`

**What the code shows (plan S3 corrected):** S3 has the coordinator land the `test_external` entry and TS land "its import rule" later. `archcheck` reports every file of a directory with no `imports` entry (`tools/archcheck/main.go:474-478`: `imports: <dir> is not in tools/importcheck/rules.json: add it there`), so `doc.go` without the `imports` entry turns `archcheck` red at T0. The `imports` entry therefore lands in the coordinator's commit with `doc.go`; TS lands the test that pins it (§7.7), written red first against a copy of the rules with the entry widened.

`tools/archcheck/main.go`'s `key` finds the entry by exact directory (`:382-394`): no `conformance/*` pattern exists or is added, so a later `conformance/x` is red until it is listed.

### 7.3 Its rows

**The plain race row** (`gate/registry.json` row `race`, T4): `./conformance/scenario` is added to its `command` (after `./conformance`) and its `expected_scope`, and to the `race` instrument's `expected_scope` in `gate/law.json`. Without it the race wrapper fails every run naming the package with `UNRACED` (`gate/runner/rows/race.py:47-50`): every package of `./...` is in exactly one plain race row.

**The nightly `--repeat` rows.**

| Row | Command after `race.py` | `expected_scope` | `timeout_s` |
|---|---|---|---|
| `race-stress-root` (widened, answer 12) | `--repeat=20 --timeout=5m . ./conformance/scenario` | `["go", ".", "./conformance/scenario"]` | 840 = 2 × (5 × 60 + 60) + 120 |
| `race-stress-conformance` (new) | `--repeat=20 --timeout=<M>m ./conformance` | `["go", "./conformance"]` | M × 60 + 60 + 120 |

`race-stress-conformance`'s other fields copy `race-stress-root`'s (`job` its own id, `tiers` `["nightly"]`, `blocking` true, `needs` `[]`, `scope` `["prod", "test"]`, `min_wants` 0, `exclusive` false) with `lands_in` `"S1.1c-13"`; it goes right after `race-stress-root` in the file. **M** is measured: the coordinator runs `go test -race -count=20 ./conformance` with the pinned toolchain, records the wall in the sprint record, and sets M to the whole minutes of 3 × that wall rounded up, at least 5 (`test_rows_go.py:47`'s rule: each go timeout at least 3 × the slowest run); the first nightly on the branch replaces the local wall with CI's.

**What the code shows (the widening needs a pin changed):** `test_rows_go.py`'s `assertStressRowFits` (`:268-287`) holds every `--repeat` row to **exactly one package** ("as go's -timeout bounds one test binary"), so the widened `race-stress-root` is red at T2 without this change:

```python
    def assertStressRowFits(self, row, packages, *, own_timeout=True):
        """A race-stress row: race.py, --repeat, its packages (its expected scope too), and its go timeout — its own
        --timeout, or the stress timeout without one — with both margins inside its timeout_s for each package, since
        go's -timeout bounds one test binary and the binaries may run one after another."""
        ...
        self.assertEqual([a for a in after if not a.startswith("-")], list(packages), f"{row.id}: its packages")
        ...
        need_s = len(packages) * (minutes * 60 + GO_KILL_MARGIN_S) + STRESS_HEADROOM_S
```

`assertStressFits(row_id, *packages, own_timeout=True)` passes them on; `test_race_stress_root_…` asserts `(".", "./conformance/scenario")`; a new `test_race_stress_conformance_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s` asserts `("./conformance",)`; `SLOWEST_CI_S` gains `"race-stress-conformance": <wall>`; the id list at `:463-464` gains `"race-stress-conformance"` in registry order. (The other way, a row of its own for the scenario package, keeps the one-package pin; open point A4.)

**The law instruments** (`gate/law.json`): `race-stress-root`'s `expected_scope` follows the row, and its proof `gate/proofs/drivers/test_racestress_root_planted.py` gets a second case (`cases` 2); `race-stress-conformance` is a new instrument copying `race-stress-root`'s `code` list, `tiers` `["nightly"]`, `min_wants` 0, its `expected_scope`, and the proof `gate/proofs/drivers/test_racestress_conformance_planted.py` with `cases` 1.

**The drivers.**

- `test_racestress_root_planted.py`: the world must hold both packages the row names, or `go test` fails on the missing directory. Case 1 (renamed for what it shows) copies `racy` to the root as now and `gate/proofs/internal/control/{control.go,control_test.go}` to `conformance/scenario/`; red with `exit 1: github.com/vorsar/cep/gate/proofs: TestCount`, 20 runs. Case 2 copies `control` to the root and `racy` to `conformance/scenario/`; red with `exit 1: github.com/vorsar/cep/gate/proofs/conformance/scenario: TestCount`, 20 runs — the proof that the widening reaches the scenario package.
- `test_racestress_conformance_planted.py` (new, modelled on the root's): `racy` copied to `conformance/`; red with `exit 1: github.com/vorsar/cep/gate/proofs/conformance: TestCount`, 20 runs.

**The workflow:** `.github/workflows/nightly.yml` is regenerated with `make ci-workflow` (`gate/ci/generate.py`); the `ci-fresh` row fails a tracked file that differs. The new job's cap follows the generator's rule (`generate.py:278-279`).

### 7.4 Coverage and the API

- **`coverage-inclusion`**: its scope is the fixed tuple `("./internal/...", ".", "./rule/...", "./io/...")` (`gate/coverage/main.py:35`); `.` matches the root package alone, so neither `conformance` nor `conformance/scenario` is in it. No change, and `doc.go` has no statement either way. Each package keeps its floor from its own unit tests (exit criterion 6): only the root loses tests to the scenario package, measured 96.0 → 95.8 (plan §0 item 4).
- **`apidiff`** and `api/exports.golden`: the row's package list is fixed (`.`, `./io`, `./io/inmemory`, in its command and `expected_scope`); `conformance/scenario` exports nothing (its one file declares nothing). No change.
- **`unit`** (`./...`) runs it; the **`conformance`** row (`-run ^TestCorpus$ ./conformance`) does not, and needs no change.

### 7.5 The documents

- **ARCHITECTURE §3** (`docs/architecture/ARCHITECTURE.md:128`): a new line after `conformance/`, which `docsync` needs (a package below a listed directory is listed itself, `gate/runner/docsync.py:7-8`):
  `conformance/scenario/                     the end-to-end scenarios: whole stories told through the public API (test-only package; imports "", rule, io and io/* only, and nothing imports it; goleak TestMain; raced by the race row and, ×20, by the nightly race-stress-root)`;
  and the `conformance/` line keeps its text with an annotation appended: `*(annotated <the commit's date>, S1.1c-13: a goleak TestMain, and the nightly race-stress-conformance runs it ×20)*`.
- **ADR-0001** (`docs/architecture/adr/ADR-0001-module-and-package-layout.md`): a dated annotation naming the scenario package, its import rule and why (a scenario's assertions span the public API, D3), the old text kept.

### 7.6 The coordinator's first W1 commit, file by file

One commit with no map (it renames nothing; the ledger, half B §5, reads it as a law commit). T2 runs locally on the pinned toolchain before the push; T4, the proofs job and the nightly run in CI on the branch.

| # | File | Change |
|---|---|---|
| 1 | `conformance/scenario/doc.go` | new (§7.1) |
| 2 | `conformance/scenario/main_test.go` | new (§7.1) |
| 3 | `conformance/main_test.go` | new (§7.1); `go test -count=1 ./conformance` green first |
| 4 | `tools/importcheck/rules.json` | `imports["conformance/scenario"]`; `test_external["conformance/scenario"]` and `test_external["conformance"]`; the note's sentence (§7.2) |
| 5 | `gate/registry.json` | `race`: `./conformance/scenario` in `command` and `expected_scope`; `race-stress-root` widened, `timeout_s` 840; `race-stress-conformance` new (§7.3) |
| 6 | `gate/law.json` | `race`'s `expected_scope`; `race-stress-root`'s `expected_scope` and proof `cases` 2; `race-stress-conformance` new (§7.3) |
| 7 | `gate/proofs/drivers/test_racestress_root_planted.py` | the scenario package in the world; case 2 (§7.3) |
| 8 | `gate/proofs/drivers/test_racestress_conformance_planted.py` | new (§7.3) |
| 9 | `gate/runner/tests/test_rows_go.py` | `assertStressRowFits(row, packages)`, the two row tests, `SLOWEST_CI_S`, the id list (§7.3) |
| 10 | `.github/workflows/nightly.yml` | regenerated, `make ci-workflow` |
| 11 | `docs/architecture/ARCHITECTURE.md` | §3's new line and the annotation (§7.5) |
| 12 | `docs/architecture/adr/ADR-0001-module-and-package-layout.md` | the annotation (§7.5) |
| 13 | `docs/sprints/s1-1c-13-record.md` | `race-stress-conformance`'s measured wall and M |

Answer 9's `test_imports` entry for `internal/runtime` (parser, validate, plan) and its ARCHITECTURE §3 annotation are a separate coordinator law commit before G2's moves, not this one (a different rule, a different proof).

### 7.7 Lane TS, after the commit

TS owns `tools/archcheck/scenariorule_test.go` (new), red first (§8 I):

- `TestScenarioRuleImportsOnlyPublicPackages` loads `../importcheck/rules.json` with `LoadRules` and asserts: `imports["conformance/scenario"]` ⊆ {`""`, `rule`, `io`, `io/*`}; no `test_imports`, `external`, `fences` or `test_fences` entry for it; `test_external["conformance/scenario"]` = `["go.uber.org/goleak"]`. Its failure message names the entry and the rule: `conformance/scenario may import public packages only (ARCHITECTURE §3, ADR-0001); <what differs>`. The check is a function `scenarioRuleFaults(r *Rules) []string` so the red-first case can run it on a widened copy.
- the import cases through `checkWith` and the real rules (§8 I).

TS edits `rules.json` only if the pinning test shows the coordinator's entry wrong; the file then has one owner per wave (the coordinator's commit lands before W1's lanes start).

### 7.8 What moves into it (lane G1, then W2s)

`snapshot_test.go` whole, and the scenario parts of `breakit_s3_3_1_test.go`, `expect_s3_3_2_test.go`, `fixround_s3_3_2_test.go` and `recording_test.go` that the table classes as scenarios (D3; answers 4 and 5 keep the replay tests and `imApp`'s five tests where they are). Each is a K5 commit (§2.4) with the root helpers it reaches as `copies`; a test whose split is a body change is a `changed` commit first (§2.6), then the move. The worked case is §2.4.10's.

## 8. The cases as named tests, in the order to write them (Go half; half B writes the Python and row cases)

*Every case is written first and run red against the tree before the code it tests (ground rule 9); "red" names what the test sees before its code lands. Go cases build in-memory sides the way `renamed_test.go` does (`side` values with `exportImporter`), through one new helper in `testmoves_test.go`:*

```go
// moveSides builds a before and an after side from file maps (repo path → source), each with its units as go list
// would give them for the fixture module, the changed paths the two maps differ in, and the tracked paths; the JSON
// files of gate/ that a case needs are entries of the maps too.
func moveSides(t *testing.T, before, after map[string]string) (side, side, *token.FileSet)
```

**Order:** A (the loader) → B (K3 and run patterns) → C (K5) → D (merges) → E (removals, covered) → F (changed) → G (re-anchor) → H (comment-only) → I (the scenario rule, lane TS) → J (the self-running test, lane G2). A–H are lane TG's (A's fixtures TP's, §1.4); TG's break-it (plan §1) runs on A–H's combined build.

### A. The map, version 2 (`tools/astequal/rmap_test.go`; Python twins in half B §8 read the same fixtures)

| # | Test | Red before | Green when |
|---|---|---|---|
| A1 | `TestRenameMapValidFixturesLoad` (existing) over §1.4's new `valid/` files | `unknown key "moves"` and the like | every v2 fixture loads |
| A2 | `TestRenameMapInvalidFixturesRefused` (existing) over §1.4's new `invalid/` files | messages differ | each message equals its line in `invalid.txt` |
| A3 | `TestRenameMapCommittedV2MapsLoad` | no test | every map under `docs/sprints/s1-1c-13-renames/` loads with schema 2 and its pattern; a misnamed `G7-1.json` in a temporary copy is named |
| A4 | `TestRenameMapDirDecidesTheSchema` | no `mapDirs` | §1.4's two cross-placed maps refused with their messages |
| A5 | `TestTestObjectPathParses` (`testobject_test.go`) | no parser | table: `cep_test.fcNew` → {`.`, `cep_test`, `fcNew`, ``}; `conformance/scenario/scenario_test.fcFuncSink.Write` → {`conformance/scenario`, `scenario_test`, `fcFuncSink`, `Write`}; `x` → not ok; `a/b/` → not ok |
| A6 | `TestTestIDParses` | no parser | `go:github.com/vorsar/cep/internal/plan.TestX` → {go, `github.com/vorsar/cep/internal/plan`, `TestX`}; `py:a.B.test_c` → {py, …}; `TestX` → not ok |

### B. K3 under schema 2, and run patterns (`runpatterns_test.go`, `renamed_test.go` additions)

| # | Test | Expect |
|---|---|---|
| B1 | `TestV2TestRenameOfTheSameKindIsCompared` | v2 map `TestOld → TestNew`, body equal → 0 (§6 comparer 1's Go side) |
| B2 | `TestV2TestRenameWithABodyChangeDiffers` | the same rename with one statement changed → 1 (§6 comparer 3's Go side) |
| B3 | `TestV1MapStillRefusesATestRename` | schema 1, the same rename → 2, `renames a test function (go test finds tests by name)` |
| B4 | `TestV2RenameOutOfTheTestNamespaceIsRefused` | `TestX → checkX` → 2, `makes a test out of a helper or a helper out of a test` |
| B5 | `TestV2RenameAcrossTestKindsIsRefused` | `TestX → BenchmarkX` → 2, `changes what kind of test it is` |
| B6 | `TestV2TestMainAndExamplesAreNotRenamed` | `TestMain → TestMainX`, `ExampleNew → ExampleNewApp` → 2 each |
| B7 | `TestV2SubtestLiteralPrintsItsTest` | a `literals` entry inside `TestT`'s `t.Run("old", …)` → 0, line `subtest go:<pkg>.TestT old -> new` |
| B8 | **`TestRunPatternLiteralLeftStaleIsRefused`** (the coordinator's case) | a fixture shaped as `breakit_test.go:89`: `TestOld` re-runs itself with `"-test.run=^TestOld$"`; the map renames `TestOld → TestNew` with no `literals` entry → 2, `go[0]: the run pattern "-test.run=^TestOld$" at x_test.go:<line> selects TestOld; list its rename in literals` |
| B9 | `TestRunPatternListedSelectsTheRenamedTest` | the same with the `literals` entry `TestOld` → `TestNew` → 0 |
| B10 | `TestRunPatternListedButSelectingAnotherSetDiffers` | listed, but the after literal is `^TestNe$` (matches nothing) → 1, `run pattern at …: selects [], before [TestNew]` |
| B11 | `TestRunPatternFormsAreFound` | table over the three forms (`"-test.run=…"`, `"-run=…"`, `"-run", "…"`), a `+` chain of constants, and a value built from `t.Name()` (not a pattern) |
| B12 | `TestRunPatternThatDoesNotCompileIsNotJudged` | `"-run=("` → 0 with the `not judged` line |

### C. K5 (`testmoves_test.go`)

| # | Test | Plan case | Expect |
|---|---|---|---|
| C1 | `TestMoveFromExternalTestPackageWithQualifiersKeptIsEqual` | moves 1 | a `cep_test` test moved to `scenario_test`, its helpers copied, `qualifiers` `{}` → 0 |
| C2 | `TestMoveOutOfThePackageWithCepQualifiersAddedIsEqual` | moves 1 | a `package cep` test moved to `scenario_test` with `cep.` added and `qualifiers` `{"cep": "cep"}` → 0 |
| C3 | `TestMoveWithOneStatementChangedDiffers` | moves 2 | → 1, `<after path> differs from <before path> moved` |
| C4 | `TestMoveWithAWeakenedHelperCopyDiffers` | moves 3 | the copy of `fcStart` without its `t.Fatalf` → 1, naming the copy |
| C5 | `TestMoveThatLeavesTheTestBehindDiffers` | moves 4 | the test copied, not moved → 1, `still declared at . after the move (a duplicate …)` |
| C6 | `TestMoveIntoABinaryWithoutGoleakListsTheHarness` | moves 5 | root (goleak) → a directory with no `TestMain` → 1, `harness . -> <to>: testmain: before goleak.VerifyTestMain(m); after absent` |
| C7 | `TestMoveIntoABinaryThatAddsGoleakIsAllowed` | moves 5's twin | no `TestMain` → goleak-only `TestMain` → 0 with `adds goleak's VerifyTestMain (stricter)` |
| C8 | `TestMoveChangingAHarnessDiffers` | — | the commit edits the destination's `TestMain` → 1, `harness <to>: testmain changed in a move commit` |
| C9 | `TestMoveThatLosesItsRepeatRowListsTheRows` | moves 6 | fixture registry: `race-stress-root` runs `.` only; a root test moved to `internal/x` → 1, `rows …: before [row race row race-stress-root row unit]; after [row race row unit]` |
| C10 | `TestMoveKeepingItsRowsIsEqual` | moves 6's twin | the registry widened in the fixture → 0 |
| C11 | `TestMoveOfATimedTestMovesItsTimingEntry` | — | a `gate/timing.json` entry moved by a `literals` entry (`"internal/a"` → `"internal/b"`) → 0; left behind → 1 |
| C12 | `TestMoveNamedByANetPrintsTheReanchor` | answer 8 | a net naming the moved test, unchanged → 0 with `re-anchor: net <id> names …` |
| C13 | `TestMoveWithAnUnrebasedPathLiteralDiffers` | moves 7 | `TestCorpusClean`'s shape: `"../../docs/language"` moved one level deeper, unchanged → 1 |
| C14 | `TestMoveWithARebasedPathLiteralIsEqual` | moves 7's twin | rebased to `"../../../docs/language"` → 0 |
| C15 | `TestMoveReadingTestdataIsRefused` | — | `"testdata/x.cep"` → 2, `reads <from>/testdata/x.cep …; a testdata file does not move under this map` |
| C16 | `TestMoveCallingADirectoryDependentFunctionIsRefused` | — | `os.Getwd()` in the moved test → 2 |
| C17 | `TestMoveIntoTheExternalTestPackageKeepingAnUnexportedNameIsRefused` | moves 9 | `package runtime` → `runtime_test` (from = to) using `runtime.shard` → 2, `uses the unexported …shard …, which runtime_test cannot reach` |
| C18 | `TestMoveIntoTheExternalTestPackageWithQualifiersOnlyIsEqual` | moves 9's twin | the same move using exported names only, `qualifiers` `{"runtime": "runtime"}` → 0 |
| C19 | `TestMoveIntoTheInternalPackageDroppingQualifiersIsEqual` | — | `playback_test` → `package runtime` with `runtime.` dropped, `qualifiers` `{"runtime": ""}` → 0 |
| C20 | `TestMoveWithAnUnlistedQualifierChangeIsRefused` | — | C2 with `qualifiers` `{}` → 2, `qualifiers: cep is written unqualified before and cep after; list it` |
| C21 | `TestMoveWithAQualifierThatChangesNothingIsRefused` | — | `qualifiers` `{"io": "cepio"}` with no such change → 2 |
| C22 | `TestMoveUsingATestDeclarationNeitherMovedNorCopiedIsRefused` | — | a helper used but not listed → 2, naming it; the shape of `parser.FragmentValidatorCases` |
| C23 | `TestMoveOfATypeWithoutItsMethodIsRefused` | — | `fcFuncSink` listed, `fcFuncSink.Write` not → 2 |
| C24 | `TestMoveCommitChangingProductionIsRefused` | — | a production file edited in a move map → 2 |
| C25 | `TestCopyWithNoUseLeftIsRefused` | — | a copy whose source no unmoved declaration uses after → 2, `move it (decls) instead of copying it` |
| C26 | `TestCopyMadeByAnEarlierMoveIsProvenAgain` | — | the copy's `to` exists before and equals the source → 0; differs → 1 |
| C27 | `TestMoveOfASelfRunningTestKeepsItsPattern` | — | a test re-running itself, moved whole with its literal → 0 (§2.3's rule does not judge an unchanged name) |

§6 moves 8 and 11 are Python (half B §8). §6 moves 10 is case I3 below (archcheck).

### D. Merges (`merges_test.go`)

| # | Test | Plan case | Expect |
|---|---|---|---|
| D1 | `TestMergeOfEqualCopiesIsEqual` | — | `strValue` dropped onto an equal `strV`, callers re-pointed → 0 |
| D2 | `TestMergeWhoseKeptCopyDiffersDiffers` | merges 2 | `strV` and `strValue` differ by one statement → 1, `merges[0]: …strValue differs from …strV` |
| D3 | `TestMergeLeavingADroppedCopyDiffers` | — | `strValue` still declared after → 1 |
| D4 | `TestMergeChangingTheKeptCopyDiffers` | — | `strV` edited in the merge commit → 1 |
| D5 | `TestMergeOntoANameACallerShadowsIsRefused` | — | a caller with a local `strV` → 2 |
| D6 | `TestMergeOfATypeIsRefused` | — | → 2, `is a type; merge it in a rename commit` |

### E. Removals (`removals_test.go`, `covered_test.go`)

| # | Test | Plan case | Expect |
|---|---|---|---|
| E1 | `TestRemovedTestAbsentAfterIsEqual` | merges 1 (Go) | `TestDup` listed and gone, its only helper gone too → 0 with `removed with go:…TestDup: <helper key>` |
| E2 | `TestTestRemovedWithoutAnEntryDiffers` | merges 1 (Go) | `TestDup` gone, `removed` empty in a removal map listing another test → 1, `<id> is removed and the map does not list it` |
| E3 | `TestRemovedTestStillDeclaredDiffers` | — | → 1 |
| E4 | `TestRemovedIDThatIsNoTestBeforeIsRefused` | — | → 2 |
| E5 | `TestRemovalTakingAHelperOtherTestsUseDiffers` | — | → 1 |
| E6 | `TestCoveredSetUnchangedIsEqual` (`coveredVerdict`) | K2-del covered | four profiles, equal sets → 0 |
| E7 | `TestCoveredSetLosingABlockDiffers` | K2-del covered | after lacks one block → 1, `- <file>:<span>` |
| E8 | `TestCoveredSetUnstableIsRefused` | PQ2-S9 | the two before runs differ → 2, `the covered set differs between two runs …; use plants` |
| E9 | `TestCoveredProfileLineThatDoesNotParseIsRefused` | — | → 2 |
| E10 | `TestCoveredRemovalChangingProductionIsRefused` | — | → 2 |
| E11 | `TestCoveredRunsGoTestTwicePerSide` (adapter, a fake `go` on PATH as `test_rows_go.py` does with its wrapper) | — | the four command lines `go test -count=1 -covermode=set -coverpkg=./... -coverprofile=… ./<d>` |

§6 merges 1's Python half (an inherited run) and merges 3 (a removed duplicate whose plant is not red on a remaining test) run through §5's plant runner (half B §8).

### F. Body changes (`removals_test.go`)

| # | Test | Expect |
|---|---|---|
| F1 | `TestBodyChangeOfAListedTestIsAccepted` | v2 `changed` map, the listed test's body differs → 0, `changed <id> (G8-41): plants 1` (the green twin) |
| F2 | `TestBodyChangeOfAnUnlistedTestDiffers` | a second test's body differs too → 1, `<id> differs and changed does not list it` |
| F3 | `TestBodyChangeTouchingAHelperOtherTestsUseDiffers` | a shared helper edited → 1, naming the unlisted user |
| F4 | `TestBodyChangeAddingAHelperOnlyItUsesIsAccepted` | inline code swapped for a new helper used only by the listed test → 0 |
| F5 | `TestSplitListingEveryNewIDIsAccepted` | `TestA` split into `TestA1`, `TestA2`, all three listed → 0 |
| F6 | `TestSplitWithAnUnlistedNewIDDiffers` | `TestA2` not listed → 1 |
| F7 | `TestChangedPlantMissingFromTheCommitIsRefused` | → 2, `changed[0]: plant <p> is not in the commit` |
| F8 | `TestBodyChangeInARenameMapDiffers` | a body change under a rename map → 1 (a body change never rides a rename) |

"Changed without plants → refused" is fixtures `invalid/changed-no-proof.json`, `invalid/changed-no-plants.json` (A2). "A plant not red after → 1" is §5's plant runner (half B §8, its Go-plant case).

### G. The re-anchor (`netsreanchor_test.go`)

| # | Test | Expect |
|---|---|---|
| G1 | `TestReanchorOfARenamedTestsNetIsEqual` | a committed `G3-1.json` renames `TestOld → TestNew`; `X-2.json` edits the net's `test` → 0 |
| G2 | `TestReanchorOfAMovedTestsNetIsEqual` | a committed move; the net's `pkg` edited → 0 |
| G3 | `TestReanchorNotARenameOfACommittedMapIsRefused` | `test` edited to a name no map gives → 2 |
| G4 | `TestNetNamingNoTestAfterDiffers` | a stale net left out of the re-anchor → 1, `names no test at the after side` |
| G5 | `TestV1MapStillRefusesANetTestEdit` | fixture `invalid/v1-nets-test-field.json` through the core → 2 |

### H. Comment-only commits (`astequal_test.go` additions)

| # | Test | Expect |
|---|---|---|
| H1 | `TestCommentOnlyEditOfATestFileIsEqual` | the plain mode over a `_test.go` file whose comments lost a history id → 0 |
| H2 | `TestDirectiveEditIsNotCommentOnly` | a `//go:build` line changed → 1 |
| H3 | `TestCommentEditInsideAMoveIsNotADifference` | C1 with a comment rewritten in the moved test → 0 |

### I. The scenario rule (lane TS, `tools/archcheck/scenariorule_test.go`)

| # | Test | Plan case | Red before | Green when |
|---|---|---|---|---|
| I1 | `TestScenarioRuleImportsOnlyPublicPackages` | scenario 2 | its sub-test `a widened entry is named` runs `scenarioRuleFaults` on the real rules with `internal/playback` appended to the entry and expects a fault; red until `scenarioRuleFaults` exists | the committed entry has no fault; the widened copy has exactly `conformance/scenario may import public packages only (ARCHITECTURE §3, ADR-0001); internal/playback is not public` |
| I2 | `TestScenarioTestImportingInternalRuntimeIsRed` | scenario 1 | — (the coordinator's entry already holds) | `checkWith` on `conformance/scenario/x_test.go` importing `internal/runtime` → one finding `imports: conformance/scenario may not import internal/runtime` |
| I3 | `TestConformanceTestImportingPlaybackIsRed` | moves 10 | — | the same for `conformance/x_test.go` importing `internal/playback` |
| I4 | `TestScenarioTestImportingTheFacadeAndInmemoryIsGreen` | scenario 3 | — | `cep`, `io/inmemory` and goleak in a scenario test file → no finding |
| I5 | `TestScenarioProductionFileImportingGoleakIsRed` | — | — | `conformance/scenario/x.go` importing goleak → `may not import the third-party package` |

I2–I5 pass on the coordinator's commit; they pin it (a later edit that loosens the rule turns them red), and each was checked red by planting the import into a copy of the rules without the entry.

### J. The test that re-runs itself (lane G2, `internal/runtime`)

| # | What | Expect |
|---|---|---|
| J1 | `TestChildRanTestSeesOnlyTheNamedTestsRunLine` (`internal/runtime/helpers_test.go`, `package runtime_test`, beside `childRanTest`) | table: output `testing: warning: no tests to run\nPASS\n` → false; `=== RUN   TestOther` → false; `=== RUN   TestXY` for name `TestX` → false; `=== RUN   TestX` → true. Red: `childRanTest` does not exist |
| J2 | the plant of §2.3's body change (§5's plant file, run by §5's runner) | child pattern `^TestNoSuchTest$`: before the change the parent passes (the gap, recorded); after it the parent fails with `the child ran no test named …` (red: child ran zero tests → parent fails) |
| J3 | B8 above | the stale literal refused by the proof |

## 8. Every Python and row case as a named test, in the order to write them

*Each red first (the test written and run red before the code), each refusal with its green twin. Exit codes in brackets are the tool's; "red"/"green" are a row's verdict. The §6 numbers are the plan check's counter-examples. Half A's §8 holds the Go cases (comparer 3 for Go, moves 1–7, 9, 10, merges 2, the scenario rule).*

### 8.1 The comparer — `gate/bench/tests/test_testlist.py` (lane TP, first)

| # | Test | Case | Exit |
|---|---|---|---|
| 1 | `test_canonical_id_keeps_an_import_path_id` · `test_canonical_id_refuses_a_directory_id` | `go:github.com/vorsar/cep/internal/runtime.TestX`; `go:internal/runtime.TestX` | 0 · 2 |
| 2 | `test_renamed_test_with_its_pair_mapped_is_equal` | §6 comparer 1 | 0 |
| 3 | `test_renamed_test_without_its_pair_names_both_ids` | comparer 2 | 1 |
| 4 | `test_two_old_ids_onto_one_new_id_are_refused` | comparer 4 | 2 |
| 5 | `test_mapped_old_id_absent_before_is_refused` | comparer 5 | 2 |
| 6 | `test_test_added_in_a_rename_commit_is_named` | comparer 6 | 1 |
| 7 | `test_go_test_moved_by_a_moves_entry_maps_its_package` · twin `test_go_test_moved_without_its_entry_is_named` | | 0 · 1 |
| 8 | `test_python_module_moved_maps_every_id_under_it` | `files` `.py` pair across directories | 0 |
| 9 | `test_removed_inherited_run_with_its_entry_is_equal` · `test_removed_inherited_run_without_its_entry_is_named` | §6 merges 1 (`Exempt(Scan)` shape) | 0 · 1 |
| 10 | `test_split_listed_in_changed_is_equal` · `test_split_without_a_changed_entry_is_named` · `test_changed_and_renamed_id_is_refused` · `test_changed_old_id_still_present_is_named` | owner, 2026-12-04 | 0 · 1 · 2 · 1 |
| 11 | `test_k3s_literal_renames_one_subtest_is_equal` · `test_same_literal_changed_in_a_second_test_is_named` | comparer 7 | 0 · 1 |
| 12 | `test_moved_table_test_running_one_subtest_fewer_is_named` | comparer 8 | 1 |
| 13 | `test_go_subtest_names_follow_go_rewrite_and_ordinals` | `"a b"` → `a_b`, a repeated name `#01` kept through the map | 0 |
| 14 | `test_python_passing_subtests_are_recorded` · `test_python_subtest_dropped_by_a_move_is_named` | `addSubTest` with outcome None | 0 · 1 |
| 15 | `test_a_test_that_fails_at_either_side_exits_2` | | 2 |
| 16 | `test_class_moved_out_of_a_timing_module_id_is_named` | comparer 9 (`StressHarness` out of `test_stop_children`) | 1 |
| 17 | `test_timing_module_id_renamed_with_its_module_is_equal` · `test_timing_entry_dropped_is_named` | | 0 · 1 |
| 18 | `test_net_judged_from_the_before_side_while_stale_is_equal` · `test_net_target_gone_after_the_map_is_named` | answer 8's window | 0 · 1 |
| 19 | `test_no_map_keeps_the_old_comparison` | S1.1c-12's behaviour | 0 / 1 |
| 20 | `test_adapter_go_rename_with_its_map_exits_0` · `test_adapter_python_move_with_its_map_exits_0` *adapter* | a temp repo, one commit each | 0, 0 |

### 8.2 The Python proof — paths (`gate/bench/tests/test_rename_paths.py`, new)

| Test | Case | Exit |
|---|---|---|
| `test_run_guard_moved_with_repo_unchanged_is_unequal` | §6 moves 8 (`test_run_guard.py` → `gate/tests/`, four `dirname()` calls kept) | 1 |
| `test_run_guard_moved_with_repo_rebased_is_equal` | three `dirname()` calls after | 0 |
| `test_pathlib_parents_index_rebased_is_equal` · `test_pathlib_parents_index_kept_is_unequal` | `Path(__file__).parents[3]` → `[2]` | 0 · 1 |
| `test_testdata_path_follows_its_moved_file_is_equal` | `Path(__file__).parent / "testdata" / "x.json"` with `files` moving the JSON too | 0 |
| `test_module_reading_another_modules_file_follows_its_move_is_equal` | `nets.__file__` shape | 0 |
| `test_move_to_another_directory_at_the_same_depth_is_equal` | `gate/canary/tests/` → `gate/ci/tests/` | 0 |
| `test_file_used_in_a_form_the_proof_does_not_evaluate_is_refused` | `__file__.rsplit("/", 1)[0]` in a moved module | 2 |
| `test_path_name_bound_twice_in_a_moved_module_is_refused` | `REPO = …; REPO = …` | 2 |
| `test_move_within_one_directory_keeps_the_old_rule` | S1.1c-12 §3.7 | 0 |

### 8.3 The Python proof — support modules, bodies, rows (`gate/bench/tests/test_rename_pymoves.py`, new; `test_renamecheck.py`)

| Test | Case | Exit |
|---|---|---|
| `test_copy_into_a_support_module_is_equal` | S4's copy | 0 |
| `test_copy_weakened_on_the_way_is_unequal` | an `assert…` dropped in the copy (the Python form of §6 moves 3) | 1 |
| `test_copy_referring_to_a_name_that_stays_is_refused` | the closure | 2 |
| `test_repoint_with_the_definition_deleted_is_equal` | a lane's re-point | 0 |
| `test_repoint_leaving_the_definition_in_place_is_refused` | two live copies (the Python form of §6 moves 4) | 2 |
| `test_deleted_definition_still_imported_from_the_test_module_is_refused` | | 2 |
| `test_support_module_importing_a_test_module_is_refused` | | 2 |
| `test_base_split_is_equal` · `test_base_split_leaving_setup_in_the_test_module_is_refused` · `test_base_split_with_a_changed_method_is_unequal` | | 0 · 2 · 1 |
| `test_changed_test_body_listed_is_equal` · `test_body_change_outside_the_changed_tests_is_unequal` · `test_changed_beside_a_rename_is_refused` | owner, 2026-12-04 | 0 · 1 · 2 |
| `test_mapped_test_whose_body_changed_is_unequal` | §6 comparer 3, Python | 1 |
| `test_test_moved_across_directories_into_a_class_with_another_setup_is_unequal` | §6 comparer 10 | 1 |
| `test_module_moved_where_no_pytests_row_runs_it_is_refused` | §6 moves 11, the static form | 2 |
| `test_module_moved_from_the_runner_tests_to_gate_tests_prints_its_rows` | `pytests-runner -> pytests` | 0 |
| `test_pyfloor_module_moved_without_its_scope_edit_is_refused` | | 2 |

The run-time form of §6 moves 11 (the scopes check red on a module no row runs) is a pytests row case: `gate/runner/tests/test_rows_py.py::…test_a_module_moved_where_no_row_scopes_it_is_named` (red), with twin `test_a_module_moved_into_another_rows_scope_passes`.

### 8.4 The ledger — `gate/bench/tests/test_testledger.py` (new)

| Test | Case | Exit |
|---|---|---|
| `test_complete_sidecar_view_maps_and_commits_exit_0` | green | 0 |
| `test_sidecar_row_of_an_unknown_kind_is_refused`, `test_sidecar_row_missing_a_field_is_refused`, `test_sidecar_key_listed_twice_is_refused` | §5.1 | 2 ×3 |
| `test_finding_id_universe_counts` | G3 258, G4 234, G8 122, G7 169, carried 30, forward 57 | — |
| `test_missing_id_is_named`, `test_doubled_id_is_named`, `test_fixed_by_a_row_that_does_not_list_it_is_named`, `test_rejected_without_a_reason_is_named`, `test_g7_id_in_tests_without_a_disposition_is_named` | §5.2 (exit criterion 7) | 1 ×5 |
| `test_view_not_rendered_from_the_sidecar_is_named` · `test_rendered_view_passes` | §5.3 check 2 | 1 · 0 |
| `test_sidecar_rename_without_a_map_is_named`, `test_map_rename_not_in_the_sidecar_is_named`, `test_subtest_row_without_its_literal_is_named`, `test_removed_row_without_its_entry_is_named`, `test_changed_row_without_its_entry_is_named`, `test_helper_merge_without_its_entry_is_named` | §5.3 check 3 | 1 ×6 |
| `test_commit_of_no_known_kind_is_named`, `test_commit_adding_two_maps_is_named`, `test_body_change_commit_with_a_rename_is_named` · twins `test_docs_commit_passes`, `test_marker_commit_passes`, `test_law_commit_passes`, `test_nets_reanchor_commit_is_its_own_kind` | §5.4 | 1 ×3 · 0 ×4 |
| `test_removed_run_with_plants_caught_before_and_after_passes` | §6 merges 1 | 0 |
| `test_removed_plant_not_caught_by_a_remaining_test_is_named` | §6 merges 3 | 1 |
| `test_removed_covered_set_unchanged_passes` · `test_removed_covered_set_changed_is_named` | the Python covered form | 0 · 1 |
| `test_changed_plant_caught_before_and_after_passes` · `test_changed_plant_not_caught_after_is_named` · `test_changed_entry_without_a_plant_is_named` | owner, 2026-12-04 | 0 · 1 · 1 |
| `test_comment_only_go_commit_runs_the_plain_mode_and_passes` · `test_go_comment_commit_whose_plain_mode_exits_1_is_named` · `test_go_comment_commit_whose_plain_mode_exits_2_is_named` | §5.5, a fake proof binary recording its argv | 0 · 1 · 1 |
| `test_docstring_only_python_commit_passes` · `test_docstring_change_in_a_module_that_reads_docstrings_is_named` · `test_python_noqa_comment_changed_is_named` | §5.5 | 0 · 1 · 1 |
| `test_go_self_rerun_pattern_left_stale_is_named` · twin `test_go_self_rerun_pattern_renamed_passes` | `breakit_test.go:89`'s `-test.run=^Old$` | 1 · 0 |
| `test_go_test_name_left_in_a_python_fixture_string_is_named` · twin `test_go_test_name_kept_in_a_python_fixture_string_passes` | `test_nets.py:34`'s shape; the twin with a `kept` entry | 1 · 0 |
| `test_python_driver_running_a_renamed_module_by_dotted_id_is_named` · twin `test_python_driver_running_the_new_dotted_id_passes` | `test_pyfloor.py:16`'s `MODULE` passed in the shim's argv, the module renamed (the coordinator's case) | 1 · 0 |
| `test_canary_pin_id_left_on_a_renamed_method_is_named` | `gate/canary/pin_tests.json` | 1 |
| `test_moved_go_test_with_its_old_package_on_the_same_line_is_named` | `regen.py:248`'s shape | 1 |
| `test_stale_net_selector_before_the_reanchor_passes` · `test_stale_net_selector_after_the_reanchor_is_named` | answer 8 | 0 · 1 |
| `test_old_test_name_planted_in_testing_md_is_named` | §6 history set 1 | 1 |
| `test_old_test_name_in_a_sprint_record_passes` | history | 0 |
| `test_old_test_name_in_an_adr_without_an_annotation_is_named` · `test_old_test_name_in_an_adr_with_its_annotation_passes` | the annotated set | 1 · 0 |
| `test_the_history_set_is_the_approved_list` | §5.7; with half A's loader fixture `invalid/checked-live-doc.json` (§6 history set 2) | — |
| `test_test_file_without_a_row_is_named`, `test_head_id_not_the_tables_new_id_is_named`, `test_breakit_test_go_named_for_no_file_or_topic_is_named` · twins `test_file_named_for_its_production_file_passes`, `test_file_named_for_a_listed_topic_passes`, `test_helpers_test_go_passes` | §5.8, RQ-11 | 1 ×3 · 0 ×3 |
| `test_comment_history_ids_are_listed_and_exit_0` | §5.9, report only | 0 |

### 8.5 The naming tool — `gate/runner/tests/test_testnames.py`

| Test | Case |
|---|---|
| golden rows (via `test_every_golden_name_gets_the_verdict_its_row_names`) | `TestRuleClock_D1_NoSealedInstant` → decision id; `TestVSCF1PragmaUnchanged` → review id with a digit; `vscRule` → prefix; `test_pr3_case`, `test_f1_feeds` → review id with a digit; `Fix` → review word alone; green rows `test_the_refusal_names_the_fix`, `TestUTF8Decodes`, `TestInt64Range` |
| `test_support_modules_are_in_scope` (golden `scope` rows) | `gate/x/tests/support_rows.py`, `gate/proofs/drivers/support.py` in; `gate/x/tests/testdata/support.py` out |
| `test_main_exits_1_on_a_hit` · `test_main_exits_0_on_a_clean_tree` · `test_report_keeps_exit_0_with_hits` | the failing exit |
| `WordList.test_every_token_of_the_naming_rule_is_matched` · `WordList.test_a_word_list_without_one_prefix_misses_its_sample` | RQ-6 d; the second runs `unmatched` on a list with `cn` removed and expects `["cn_world"]` |

### 8.6 The `testnames` row's plants — `gate/proofs/drivers/test_testnames_planted.py` (8 cases)

| Case | Plant | Verdict |
|---|---|---|
| `test_a_go_file_named_for_a_sprint_is_red` | `internal/x/breakit_s9_test.go` (`package x`, one clean test) | red, `…:1: file breakit_s9: review step, sprint id` |
| `test_a_go_test_named_for_a_wave_and_lane_is_red` | `func TestW2LaneX(t *testing.T) {}` | red |
| `test_a_python_method_named_for_a_pull_request_is_red` | `def test_pr3_case(self)` | red |
| `test_a_python_class_named_fix_is_red` | `class Fix(unittest.TestCase)` | red |
| `test_a_python_module_named_for_a_lane_is_red` | `gate/x/tests/test_f1_feed.py` | red |
| `test_a_support_module_holding_a_history_named_class_is_red` | `gate/x/tests/support_world.py` with `class BkWorld` | red |
| `test_a_sprint_id_as_data_inside_a_body_is_green` | the green twins: Go `t.Log("S1.1c-13")` and a const inside a function; Python `"s1_1c_13"` inside a method | green, `covered <n>` from the row's own pathspecs |
| `test_a_staged_history_named_file_is_refused_at_t0` | the Go file plant staged, `world.run(tier="T0")` | red at T0 |

### 8.7 The cross-import row — `gate/runner/tests/test_testimports.py` and its plants

| Test (tool) | Form | Verdict |
|---|---|---|
| `test_from_a_test_module_import_a_name_is_named` | `from gate.runner.tests.test_x import Y` | red |
| `test_from_a_tests_package_import_a_test_module_is_named` | `from gate.runner.tests import test_x` | red |
| `test_import_a_test_module_as_an_alias_is_named` | `import gate.runner.tests.test_x as tr` | red |
| `test_relative_import_of_a_test_module_is_named` | `from .test_x import Y` | red |
| `test_support_module_importing_a_test_module_is_named` | `support_x.py`: `from gate.runner.tests.test_y import Z` | red |
| `test_import_module_of_a_constant_test_name_is_named` · `test_import_module_of_a_folded_constant_is_named` | `importlib.import_module("gate.runner.tests.test_x")`; `"gate.runner.tests." + "test_x"` | red, red |
| `test_import_from_a_support_module_passes` | `from gate.runner.tests.support_rows import Base` | green |
| `test_import_module_of_a_computed_name_is_not_judged` | `importlib.import_module(".".join(parts))` (`test_timing.py:226`'s shape) | green |

`gate/proofs/drivers/test_testimports_planted.py` (7 cases): the first six red forms, one plant each, red with the line exactly; and the green twin (an import from `support_x`), `covered <n>`.

### 8.8 The fuzz seeds — `gate/runner/tests/test_fuzz_seeds.py`

| Test | Case | Verdict |
|---|---|---|
| `test_seed_directory_left_after_its_target_was_renamed_is_named` | §6 fuzz seeds 1 (`FuzzDecode` renamed, `testdata/fuzz/FuzzDecode/` left) | named |
| `test_seed_directory_renamed_with_its_target_passes` | §6 fuzz seeds 2 | none |
| `test_every_seed_directory_names_a_fuzz_target_of_its_package` | the real tree, `go test -list '^Fuzz'` | none |

### 8.9 The pytests rows' support names — `gate/runner/tests/test_rows_py.py` (TP, W1)

| Test | Case | Verdict |
|---|---|---|
| `test_a_support_module_with_a_topic_is_allowed_in_tests` | `gate/x/tests/support_rows.py` | green |
| `test_another_helper_module_in_tests_is_named` | `gate/x/tests/helpers.py` | red, the new message |
| `test_a_support_name_without_a_snake_case_topic_is_named` | `support-.py`, `support_.py`, `support_Rows.py` | red ×3 |

## Open points (half A)

- **A1 — the version key.** The brief says `"version": 2`; both loaders already read `"schema"` (`rmap.go:227`, `rename_map.py:448`) and every committed map carries it. This half writes `"schema": 2`. Smallest change if `version` is wanted: rule 2 reads `version` for v2 and refuses `schema` beside it — not recommended (two keys for one fact). Half B must use the same key.
- **A2 — the seam's values widened, no key added.** `edits` on `gate/nets.json` may name `test`, `subtest`, `py` under schema 2 (§2.8); a `moves` entry adds its `from` → `to` as one token-rule pair (§2.4.8); a test object path gets its own grammar (§1.2) because `merges` has no directory field. Half B's ledger reads the same.
- **A3 — testdata does not move.** A moved test that reads its package's `testdata/` is refused (§2.4.9): the seam's `files` moves only `.go` and `.py` files, and a moved non-Go file is refused today (`renamed.go`'s `judgeChangedPath`). Smallest change if the table needs one: a `files` entry may pair two paths under `testdata/` directories when the bytes are equal, and the path check maps `<from>/testdata/x` through it. The table (D1) shows whether any planned move needs it.
- **A4 — the widened stress row.** Answer 12 widens `race-stress-root`; the one-package pin of `test_rows_go.py:268-287` is changed with it (§7.3), and the row's cap doubles to 840 s. The other way keeps the pin: a `race-stress-scenario` row of its own. The relayed answer about `conformance` ("a nightly --repeat=20 race row covering ./conformance (and ./conformance/scenario)") can also be read as one new row for both packages with `race-stress-root` unchanged. This half writes answer 12 as recorded plus a `race-stress-conformance` row for `./conformance`; the coordinator confirms the reading with the owner and records it in `decisions.md`.
- **A5 — the two relayed answers** (`changed` with plants; `conformance` gets goleak and a stress row) are not yet in `decisions.md`; this half writes them as the coordinator relayed them, and calls neither an owner decision.
- **A6 — rule 19 is stricter than the seam states:** one kind per commit. It follows S1.1c-7's "kept apart" for removals and the relayed answer for body changes; it also keeps a rename and a move of one object out of one commit, so K5 never has to compose the two.
- **A7 — a new assertion's plant.** Decision 4's form (red before and red after) fits a changed or removed assertion. §2.3's fix adds an assertion; its plant can be red only after. §5 must accept "added" as a plant outcome (red after, green without the plant), or the coordinator asks the owner.
- **A8 — `-covered` cost.** Four runs of a package's tests with `-coverpkg=./...` (the root about a minute each, inferred); the dry run (D14) measures it on one planned removal.

## Open points (half B)

1. **B-1 — settled.** The key is `schema` (`tools/astequal/rmap.go:227`, `gate/bench/rename_map.py:448`); this sprint's maps carry `"schema": 2`.
2. **B-2 — Python definition moves have no map form in the seam.** S4's copies, the lanes' re-points and the base split need `moves` for Python: `from`/`to` dotted modules, `decls` top-level names, `qualifiers` `{}`, `copies` `<module>:<name>` pairs, and an optional `split: ["<Class>"]`. Without it, S4 and every re-point commit is unprovable (a definition moved between two existing modules is not a `files` move). §1's validation and fixtures would add the Python form.
3. **B-3 — the K3s literal's test key.** Half B calls it `test` (a canonical test id). If §1 names it differently, only `id_map_of` and §5.3's subtest check change.
4. **B-4 — settled.** Test ids are `testlist.py`'s `go:<import path>.<Name>` and `py:<id>` everywhere (half A's §1); `canonical_id` refuses any other form.
5. **B-5 — plants per assertion.** "One plant per removed assertion" needs an assertion count: the ledger counts, in the removed or changed Python body, calls to `self.assert*` and `self.fail` (a helper call counts once); Go's count is half A's. A test whose assertions live in a helper is judged by the reviewers.
6. **B-6 — the floors' commit.** The coordinator asks for the pytests rows' `min_wants` to move in the same commit as each merge or move; S1.1c-12's `edits` reach only string values and rule J reads a changed integer as exit 1. Either the floor moves in an adjacent law commit (recommended, §6.6) or §1 lets `edits` change an integer pointer.
7. **B-7 — the ledger's `--prove` cost.** S1.1c-12 proved each commit on CI from throwaway branches (`s1-1c-12-record.md`, W3). `--prove` runs, per rename commit, the proof plus `testlist.py --map` (two listings, 4–10 s a side, plus the named tests' runs) and each plant; at about 100 commits a PR that is hours. Recommended: a `--commits <i>:<j>` slice option so CI shards one PR's commits over jobs, each recording the pinned build's commit.
8. **B-8 — data-named constants hit by the extended word list** (§6.1's measurement): 50 more names, some of them test data (`F10`, `R10`, `D1`). The owner reads the word index at G1; a pattern narrowed there changes its golden rows.

## What the code shows the plan check (v2) has wrong, for half B

1. **D4, "the (test, subtest) multiset from `go test -json` and the loader":** unittest's loader cannot see `subTest`; Python subtests appear only when the tests run (a result's `addSubTest`, called for passing subtests too). §4.3 runs them.
2. **D4 and §0 item 13, "coarse ids of `gate/nets.json`":** all 129 Python ids in `gate/nets.json` name a method (six dotted parts each); the coarse Python ids are only `gate/timing.json`'s three. A Go net naming a test without a `subtest` is the one coarse net form (it runs every subtest).
3. **§2 S4 and naming rule 13:** `gate/runner/rows/pytests.py:30` refuses `support_<topic>.py` in a tests directory (the coordinator's finding; §6.5 fixes it in W1).
4. **D7, the row "from T0" with `min_wants`:** the verdict applies `min_wants` at T0, where the scope is the staged files, so the naming row's `min_wants` can be at most 1 (§6.1).
5. **D8, "`importlib.import_module` of a `test_*` name":** `gate/runner/tests/test_timing.py:226` imports test modules by a computed name to check the timing ids; only constant names can be judged, or the row is red on a pin test.
6. **D10, "Each rename commit runs a scan of Go comments for its old test names":** §5.6's selector check reads whole files, comments included, in every language, so it covers that scan; the comment form alone would miss `gate/bench/tests/test_nets.py:34` (a Go test name in a Python string) and `internal/runtime/breakit_test.go:89` (a `-test.run` pattern in a Go string).
7. **D11, "a merged helper ... every caller re-pointed":** in Python the S4 copy step leaves two live copies between S4 and a lane's re-point; the plan's ledger rule "every commit holds" needs the copy kind of §3.3 (open point B-2).
