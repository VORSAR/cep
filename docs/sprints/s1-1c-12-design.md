# S1.1c-12 — the rename-proof design note (v4; W0's third document, approved at G1)

*Written in W0 by a fresh `refactoring-specialist` from [the plan check](s1-1c-12-plan-check.md) §2 S1 and §5, revised after the blind [architecture](../reviews/s1-1c-12-design-architecture.md) and [QA](../reviews/s1-1c-12-design-qa.md) reviews (v2, its table in the appendix), the [v2 re-check](../reviews/s1-1c-12-design-recheck.md) and the owner's strict Python decision (v3), and the [v3 re-check](../reviews/s1-1c-12-design-recheck-v3.md) (v4). The owner's G1 answers are in [decisions](decisions.md#owner-decisions-2026-11-29--s11c-12s-design-g1). Scripts named `meas/…`, `w0/…` or `proof-note-v<n>.md` below are W0's scratch tools and drafts, not in the repository; their results are quoted here.*

*(Annotated 2026-12-01: W1's fix round added and changed rules in §2 and §3; [the annotation at the end](#annotation-2026-12-01--the-fix-rounds-rules-w1) lists each with its test and the break-it id it closes.)*

*v3 is v2 with the changes below; v2's own table of DA/DQ dispositions stays valid where v3 does not replace it (`proof-note-v2.md`, its opening table). Every v3 change has a named §6 test written red first, and each refusal its green twin (§6, "v3 tests"). Nothing here is an owner decision except the one quoted in §3 as the owner gave it.*

## v4 — what changed (three items)

| Item | v4 change | Section | Tests (red · green twin) |
|---|---|---|---|
| NR2-1 (blocker): json reach | v3's reach closure is replaced by the **strict rule**, matching the owner's strict Python decision: in every production unit importing `encoding/json`, `encoding/json/v2`, `encoding/xml` or `encoding/gob`, renaming an exported field with no explicit name tag for that encoding is refused when the unit references the field's struct type at all (directly or as a pointer, slice, array, map, channel element or another struct's field, transitively). No flow is modelled. Test units exempt (an encoding effect only a test sees is loud at T2; regenerated goldens are `text`'s) | §2.11, §7 | `TestRenamedJSONFieldThroughStdlibContainerRefused`, `TestRenamedJSONFieldInSliceElementRefused`, `TestRenamedFieldTypeReferencedInJSONUnitRefused`, `TestRenamedJSONFieldThroughAnyRefused`, `TestRenamedEmbeddedInterfaceFieldReachedByJSONRefused` · `TestRenamedJSONTaggedFieldEqual`, `TestRenamedJSONOnlyInTestUnitEqual` |
| NR2-2 (blocker): §6 against the strict decision | Every exit-0 test of a shape the owner's decision refuses is deleted or flipped to exit 2; the withdrawal list names every withdrawn test; the comprehension tests follow PEP 709; the missing lookup tests added (`methodcaller`, `setattr`, `delattr`; a module name whose new spelling alone matches a `getattr` pattern) | §6 | flipped: `test_exception_class_with_printed_text_listed_is_refused`, `test_exception_caught_by_name_before_printing_handler_is_refused`, `test_lambda_parameter_by_ordinal_is_refused`; added: `test_methodcaller_non_literal_refuses_member_rename`, `test_setattr_non_literal_refuses_member_rename`, `test_delattr_non_literal_refuses_member_rename`, `test_module_name_whose_new_spelling_alone_matches_getattr_pattern_is_refused` · `test_module_name_outside_getattr_pattern_is_equal`, `test_generator_local_by_ordinal_is_equal`, `test_list_comprehension_local_is_the_functions_local_is_equal` |
| Fixed-set scope (should-fix) | (i) also takes every net any of whose `_paths` files references the object at the before side (a net planting into an importer spells an exported member bare) | §2.10 | `TestRenamedLeftInNetPlantingImporterFileRefused` · `TestRenamedNetPlantingNonReferencingFileEqual` |

**The strict json rule's refusals on today's tree** (`w0/jsonrule/main.go`: the production units importing an encoding package type-checked with the standard library's checker; every struct type each references, closed over pointer, slice, array, map, channel and struct-field elements; every sidecar Go entry `Type.Field` matched against them by package and type):

| Unit (encodings) | Struct types referenced |
|---|---|
| `internal/model` (json) | 41 |
| `internal/validate` (json) | 45 |
| `tools/archcheck` (json, json/v2) | 76 |
| `tools/shape` (json) | 45 |

Ten sidecar field entries name a type one of these units references; **two are refused** (the other eight are unexported fields or carry an explicit name tag):
- **G5-178 `tools/archcheck.Lists.Tests` → `TestHygiene`**: untagged, and `Lists` is referenced by `tools/archcheck` (json and json/v2). By reading, `Lists` is **not** decoded by field name: `LoadLists` fills it from `listFile` values (`json:"rule"`, `json:"entries"`, `tools/archcheck/main.go:122-139`) and `main.go:296` reads `lists.Tests`; no encoder sees `Lists`. The strict rule refuses it anyway (no flow is modelled).
- **G6-37 `internal/validate.Entry.Later` → `PlannedIn`**: untagged, and `Entry` (`internal/validate/catalog.go:5`) is referenced by `internal/validate`, whose `expects.go` imports `encoding/json` only for `json.Valid` (`:192`). By reading, no encoder sees `Entry`; the strict rule refuses it anyway.

No sidecar entry renames a field of `internal/model` or `tools/shape`. Both refusals are the strict rule's cost, stated for the owner at G1: the row is split (the field part rejected) or the field gains an explicit tag in a separate, test-first commit (a tag is not a rename).


## v3 — each item and where it is fixed

| Item | What v3 does | Section | Tests (red · green twin) |
|---|---|---|---|
| NR-1 (Go) | Interface satisfaction compared over **every** module type for every interface whose method set the map changes (or that a renamed receiver satisfies, or that spells an old or new name) | §2.4a rule 6 | `TestRenamedInterfaceMethodOntoUnlinkedTypesMethodRefused` · `TestRenamedInterfaceMethodNoOtherSatisfierEqual` |
| NR-2 | Whole format directives parsed (Go `%[n]` index, flags, width, precision, `*`; Python `%(key)` flags width precision length conversion; `{field!conv:spec}`); a differing run anywhere inside one refuses; the Python `(key)` and the format field name are the only identifier slots | §2.8 | `TestRenamedLiteralArgIndexVerbRunRefused`, `TestRenamedLiteralPrecisionVerbRunRefused`, `test_literal_percent_mapping_type_run_is_refused`, `test_format_spec_run_is_refused` · `TestRenamedLiteralRunOutsideDirectiveEqual`, `test_literal_percent_mapping_key_rename_is_equal`, `test_format_field_name_rename_is_equal` |
| NR-3 | A `kept` string is refused in any module that performs a non-literal lookup (the owner's rule) *(Annotated 2026-12-01: the Python proof's rule only; a Python lookup cannot name a Go object — [owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-fourth-batch), answer 2)* | §2.8 | `test_kept_string_reaching_patch_object_through_a_name_is_refused`, `test_kept_string_in_module_with_non_literal_getattr_is_refused` · `test_kept_string_in_module_without_lookup_is_equal` |
| NR-4 | Mooted: extension (a) is dropped (the owner's decision); a shared spelling always refuses | §3 preamble, §3.4 | `test_shared_spelling_attribute_rename_is_refused` · `test_unshared_attribute_rename_is_equal` |
| NR-5 | Closed: both spellings tested against every non-literal lookup's literal prefix/suffix; lookups now include `patch.object`, `patch.multiple(**)`, `attrgetter`, `methodcaller` | §3.6 | `test_rename_onto_getattr_pattern_is_refused`, `test_rename_off_getattr_pattern_is_refused`, `test_attrgetter_non_literal_refuses_member_rename`, `test_patch_multiple_double_star_refuses_member_rename` · `test_rename_outside_both_patterns_is_equal` |
| NR-6, DQ-5 | Mooted: no `BaseException` subclass is renamed this sprint, so no printer (thread excepthook, `raise err`, traceback, logging …) needs modelling | §3 preamble, §3.6 | `test_exception_class_rename_is_refused` · `test_non_exception_class_rename_is_equal` (v2's DQ-5 tests are replaced by these) |
| The owner's other strict rules | Top-level name not renamed under a non-literal `patch.object(<module>, …)`/getattr on its module; lambda parameters refused | §3.5, §3.6 | `test_module_name_with_non_literal_patch_object_is_refused`, `test_module_name_with_non_literal_getattr_on_module_is_refused`, `test_lambda_parameter_rename_is_refused` · `test_module_name_with_literal_patch_object_listed_is_equal`, `test_generator_local_by_ordinal_is_equal` |
| DQ-6 (partial) | Ledger check 4 runs rule G's per-object projection through the pinned Go build (`-project-golden`), never spelling | §5 check 4 | `test_projected_golden_missing_entry_is_named`, `TestProjectGoldenModeMissingEntryUnequal` · `test_projected_golden_same_spelled_other_object_passes` (G6-40's shape), `TestProjectGoldenModeSameSpelledEqual` |
| DA-5 gap | Ledger check 2 compares dispositions too | §5 check 2 | `test_table_disposition_differs_from_sidecar_is_named` · `test_table_disposition_matches_sidecar_passes` |
| DA-4 | The departure line written into §2.4a itself | §2.4a | — (text) |
| Fixed-set scope | Nets by `_paths`/`pkg`/test module in the declaring directory or module; drivers that spell a path in that directory or the import path; qualified and receiver-form needles stay repo-wide; string tokens and identifiers only, never comments | §2.10 | `TestRenamedLeftInNetPlantingDeclaringDirRefused`, `TestRenamedLeftInDriverNamingPackageFileRefused`, `TestRenamedReceiverFormInUnscopedDriverRefused` · `TestRenamedLeftInNetOutsideDeclaringDirEqual`, `TestRenamedDriverNamingNoPackageFileEqual`, `TestRenamedCommentSpellingIgnoredEqual` |
| Test failure text (Go) | `%+v`/`%#v`/`%T` and DA-14 exempt direct arguments of `*testing.T/B/F`/`testing.TB` failure and log methods (callee resolved statically) | §2.11 | `TestRenamedFieldPrintedInTestHelperSprintfRefused`, `TestRenamedFieldPrintedInProductionPlusVRefused` · `TestRenamedFieldPrintedInTestErrorfEqual` |
| DA-14 / embedded interfaces | Superseded in v4 by the strict json rule (§2.11); the scratch proof of embedded-field naming stands | §2.11 | see v4 |
| `kept` keys | Nets: net + field + occurrence index + context; identical tokens on one line by index; `kept` beside `edits` on one value (G5-43's `start`); Go/Python lines are before-side, matched through the diff | §1.2, §2.8 | `TestRenamedNetOccurrenceNeitherEditedNorKeptRefused`, `TestRenamedNetKeptIndexChangedUnequal`, `TestRenamedKeptIdenticalTokensWrongIndexRefused` · `TestRenamedNetKeptByIndexEqual`, `TestRenamedNetKeptAndEditsOnOneValueEqual`, `TestRenamedKeptBeforeLineAfterRewrapEqual` |
| Sidecar `checked` | Added to the sidecar, documents only | §5 | `test_sidecar_checked_not_a_document_is_named` · `test_sidecar_checked_document_passes` |
| G5-28 | A row renaming its own module writes entries with the before-side module name | §3.3 | `test_module_renaming_row_with_after_module_name_is_refused` · `test_module_renaming_row_uses_before_module_name_is_equal` |
| `packages` | A `packages` pair is a token-rule pair; path forms anchor to `github.com/vorsar/cep/io` and repo-relative `io/…`, never the standard library's `"io"`; the ledger derives sub-package moves from the prefix | §2.8, §5 | `TestRenamedStdlibIoImportChangedUnequal`, `test_subpackage_move_not_under_prefix_is_named` · `TestRenamedPackagesPairInLiteralEqual`, `test_subpackage_move_derived_from_prefix_passes` |
| PEP 709 scopes | List/set/dict comprehensions share the function's scope; generators and lambdas are child scopes; §3.3's example fixed | §3.3 | `test_ambiguous_generator_and_function_local_is_refused` · `test_list_comprehension_local_is_the_functions_local_is_equal` |

## v3 — the numbers

**Python under the strict rules** (`meas/p4v3.py`, run on the table writers' pass-2 sidecar entries: 87 Python rows carry `py` entries or `.py` file moves). **10 rows have a refused part; 3 are refused whole.**

| Row | Refused (entries refused / entries) | Rule |
|---|---|---|
| G5-10 | `_object`, `_ts`, `_read_dir`, `_sources`, `fresh_run` (5/5, whole row) | a top-level name looked up non-literally on its module: `hasattr(regen, name)`, `gate/baseline/tests/test_regen.py:286` |
| G5-13 | `Error` in compare, escapes, load (3/3, whole row) | exception class |
| G5-50 | `Failed` (1/1, whole row) | exception class |
| G5-39 | `Failure` (1/6) | exception class |
| G5-95 | `Redirected` (1/3) | exception class |
| G5-74 | `Checker.why`, `Checker.cache` (2/4) | shared attribute spelling (`gate/runner/deps.py` `Entry.why`; `gate/proofs/drivers/test_smells_planted.py` `SmellsPlanted.cache`), extension (a) dropped |
| G5-7 | `main#id` (1/18) | the lambda parameter at `gate/runner/rows/aging.py:88` |
| G5-27 | 19 `kept` strings in `gate/bench/mutate.py` | `kept` in a module with a non-literal lookup (`getattr(args, key)`, `mutate.py:699`) — the entries whose old spellings those strings keep cannot pass as mapped |
| G5-71 | 1 `kept` string in `gate/bench/mutate.py` | as G5-27 |
| G5-48 | 2 `kept` strings in `gate/runner/tests/test_aging.py` | `kept` in a module with a non-literal lookup (`:476`, `run_row`) |

Already rejected by the writers before v3, so not counted again: G5-16's `Allocs.count`, G5-24 (`Result.exit`), G5-30 (`_Offer.key`), G5-7's two dataclass fields `id`. The script also flagged G5-9's `classify.verdict#cls` (a parameter of the nested function `verdict`) because `verdict` is spelled as a value at `gate/baseline/regen.py:318-319`; by reading, that is `main`'s local string `verdict`, a different object, so the built rule (which resolves objects) passes it. Six modules perform a non-literal lookup today: `gate/baseline/tests/test_regen.py`, `gate/bench/compare.py`, `gate/bench/mutate.py`, `gate/runner/teeth.py`, `gate/runner/tests/test_aging.py`, `gate/runner/tests/test_timing.py`. Limits: an `ast` index (objects resolved by module and import, not a full call graph); the built rule is the exact count.

**Go rows that return under the test-failure exemption** (`meas/testfail.py` over T1's 379 `%+v`/`%#v`/`%T` hits, `w0/t1v2-fmtverbs.txt`; a hit counts as exempt when it is a direct argument of a testing failure or log method): **8 of the 10 rows return** — G6-3 (7 hits, all failure text), G6-5 (3), G6-28 (17), G6-29 (4), G6-33 (5), G6-27's field (1), G5-119's `Instance.pending` (1), G5-144 (1). **G6-8 stays refused:** 22 of its 25 hits are failure text, but 3 are `fmt.Sprintf` calls in test helpers whose strings are passed on later (`internal/event/oracle_test.go:369`, `:400`, `:413`), and the exemption does not follow that flow. **G6-21's `TimerFree`** has no fmt-verb hit; its question is json (DA-14): the test doubles in `internal/partition` and `internal/runtime` sit in units without `encoding/json` (allowed), while the root package's and `internal/playback`'s test units import it, so the built rule's json-reach closure decides there (not measured here). The hit classifier is a line-level match on receivers named `t`, `b`, `f`, `tb`; the built rule resolves the callee.


## 0. Measurements made for this note

| What | Result | How |
|---|---|---|
| Python unittest listing, whole tree | **182 test modules, 2,470 ids, 0.45 s wall** (0.38 s on a fresh `git archive` copy with no `__pycache__`; that copy lost one module, `gate/runner/tests/test_breakit_s11c2.py`, which reads a file outside `gate/` at import) | `meas/listpy.py`: `unittest.defaultTestLoader.loadTestsFromName` per tracked `gate/**/test_*.py`, one process |
| Leftover-scan noise, whole tree, whole word | 354 distinct old spellings in the survey rows; by hit lines: 84 with 1–9, 113 with 10–99, 96 with 100–999, **61 with ≥ 1,000**. `name` 6,328 lines / 762 files; `id` 5,166 / 476; `check` 4,117 / 571; `out` 3,833 / 590; `key` 3,558 / 542; `value` 1,629 / 395; `Error` 552 / 183; `Pending` 54 / 26; `Raw` 25 / 17 (of 1,403 tracked text files) | `meas/p6noise.py`, `git grep -I -w -c -F` at HEAD |
| The same names by file kind | `name`: Go lines with it inside a quoted string 191, Python 542, JSON/golden/testdata 853, Markdown 1,714. `id`: 69 / 504 / 2,436 / 1,129. `value`: 88 / 74 / 63 / 710. `out`: 100 / 180 / 61 / 1,037. `key`: 356 / 189 / 253 / 1,369. `check`: 15 / 147 / 112 / 3,038 | `git grep -w` per pathspec, a quoted-string regex per line |
| P4 v3 (the owner's strict rules, on the writers' pass-2 entries) | **10 of 87 rows have a refused part, 3 whole** (the v3 numbers at the top) | `meas/p4v3.py` |
| P4 v2 (superseded) | 5 of 89 rows: G5-7, G5-16, G5-24, G5-30, G5-77 | `meas/p4v2.py` |
| P4 v1 (the plan's drafted rules) | **with import resolution: 11 of 89 rows refuse at least one name** (G5-7, -9, -13, -16, -22, -24, -30, -69, -74, -85, -94; by reason, names: class name printed 7, computed attribute name 6, shared attribute spelling 6). **Without: 37 of 89** (26 more: G5-12, -26, -27, -35, -37, -42..-48, -52, -56, -57, -60, -62, -64, -68, -71, -72, -78, -87, -89, -91, -93; names: shared attribute spelling 41, computed attribute name 18, class name printed 7) | `meas/p4.py`: an `ast` index of all 336 tracked `.py` files; rules of §3 applied heuristically (see §3.9 for its limits) |
| Python facts the rules rest on | star-imports 0, relative imports 0, module `__getattr__` 0; modules with a computed attribute name 5 (`gate/bench/compare.py`, `gate/bench/mutate.py:699`, `gate/runner/teeth.py:523`, `gate/baseline/tests/test_regen.py:286`, `gate/runner/tests/test_timing.py:231`); modules reading `__name__`/`__qualname__` 28 | same |
| Go facts | no `func init()`, no `//go:embed`, no `//go:generate` in tracked Go; production imports of `reflect` / `encoding/json`: `internal/model/canonical.go` (both), `internal/validate/validate.go` (reflect), `internal/validate/expects.go`, `tools/archcheck/main.go`, `tools/shape/main.go` (json) | `git grep` |
| The type checker on the whole module | 21 packages + 29 test variants type-check with the standard library only; `go list -export -deps -test` 2 s; `go test -list '.*' ./...` 10 s cold, 4 s warm | the plan check §0 item 4 (not re-run here) |

## 1. The map

### 1.1 Where

`docs/sprints/s1-1c-12-renames/<lane>-<n>.json` — `<lane>` one of `TG`, `TP`, `L1`..`L6`, `X`; `<n>` a decimal ≥ 1 without leading zeros, consecutive per lane. One map per rename commit, added **in** that commit. Pattern (both loaders and `renameledger.py` use it): `^(TG|TP|L[1-6]|X)-[1-9][0-9]*\.json$`.

### 1.2 Schema (version 1)

```json
{
  "schema": 1,
  "commit": "<the subject line of the commit that adds this file>",
  "go": [
    {"pkg": "github.com/vorsar/cep/internal/text", "object": "IngestFlags", "to": "HasInvisibles"},
    {"pkg": "github.com/vorsar/cep", "object": "row.what", "to": "ownerLabel"},
    {"pkg": "github.com/vorsar/cep", "object": "row.put#what", "to": "setter"},
    {"pkg": "github.com/vorsar/cep/internal/runtime", "object": "drain#n@2", "to": "fired"},
    {"pkg": "github.com/vorsar/cep/internal/plan", "object": "Anchor", "to": "anchorPoint", "unexport": true}
  ],
  "py": [
    {"module": "gate.bench.mutate", "object": "tail", "to": "output_tails"},
    {"module": "gate.bench.compare", "object": "Allocs.count", "to": "allocs_per_op"},
    {"module": "gate.bench.escapes", "object": "check#old", "to": "heap_before"}
  ],
  "files": [{"from": "internal/runtime/sync.go", "to": "internal/runtime/stepper.go"}],
  "packages": [{"from": "io", "to": "cepio"}],
  "literals": [{"file": "internal/parser/parseerror.go", "line": 196, "from": "\"PosElem\"", "to": "\"PositiveElem\""}],
  "edits": [
    {"file": "gate/nets.json", "net": "<net id>", "field": "find", "from": "w.what", "to": "w.ownerLabel"},
    {"file": "gate/nets.json", "net": "<net id>", "field": "guards", "from": "row.what", "to": "row.ownerLabel"}
  ],
  "kept": [{"file": "gate/runner/law.py", "line": 722, "index": 1, "text": "\"id\""}, {"file": "gate/nets.json", "net": "<id>", "field": "replace", "index": 0, "context": "…start = time.monotonic()…"}],
  "scan": ["gate/proofs/drivers/test_api_planted.py"],
  "text": [{"file": "internal/parser/testdata/golden/x.golden", "test": "TestGolden", "flag": "-update", "why": "error text names the type"}],
  "checked": ["docs/sprints/s1-1c-7-record.md"]
}
```

| Key | Type | Required | Meaning |
|---|---|---|---|
| `schema` | integer | yes | `1` |
| `commit` | string | yes | the subject line of the commit that adds the map; `renameledger.py` checks it (§5) |
| `go` | array of objects | no (default `[]`) | Go identifier renames |
| `go[].pkg` | string | yes | the import path of the package declaring the object (the non-test path; an object declared in an external test package `p_test` uses `p_test`'s path: `<path>_test`) |
| `go[].object` | string | yes | `Name` (package level) · `Type.Member` (method or field; a field of a nested anonymous struct: `Type.outer.inner`) · `Func#local` · `Type.Method#local` (a parameter, result, local const/var/type, or a closure's local, of that top-level declaration) · `Func#T.f` / `Func#T@<k>.f` (a field or method of a type `T` declared inside the function, DA-11; `internal/model/canonical.go:83` is the production case) · any `#local` may end `@<k>` (k ≥ 1): the k-th object of that spelling declared in the declaration, in source order (P1). **Every object linked to a mapped one (P2 methods, P3 embedded fields) is its own entry** (v2: a derived link missing from the map is exit 2) |
| `go[].to` | string | yes | the new spelling of the object's last element |
| `go[].unexport` | `true` | no | present only on an exported → unexported rename |
| `py` | array | no | Python renames |
| `py[].module` | string | yes | the dotted module of a tracked `.py` file (`gate.bench.mutate`; a package's `__init__.py` is the package's dotted name) |
| `py[].object` | string | yes | a dotted scope path from the module: `name` (module level) · `Class.member` (method, class attribute, field, or instance attribute set as `self.member`) · `func.inner` / `Class.method.inner` (a nested def or class) · `<scope path>#local[@k]` (a parameter or local of the last function in the path, **its nested comprehension, generator-expression and lambda scopes included**; `@k` the k-th binding scope of that spelling among the function's own scope and those nested scopes, in source order — required when more than one holds the spelling, as in Go) |
| `py[].to` | string | yes | the new spelling of the last element |
| `files` | array | no | file renames (K4 for `.go`, K4p for `.py`): `from`, `to`, repo-relative |
| `packages` | array | no | Go package directory moves: `from`, `to`, repo-relative directories |
| `literals` | array | no | every string-literal edit the commit makes on purpose, in source files: `file` (the after-side path), `line` (the 1-based before-side line where `from` starts; required when `from` occurs more than once in the file, optional otherwise), `from`, `to` (source text; `from` lies inside one string-literal token, or is the whole token with its quotes, and `to` keeps it one token of the same kind) |
| `edits` | array | no | every edit the commit makes to a law or data JSON file that the path forms of a `files`/`packages` entry do not produce: `file` (`gate/nets.json`, `gate/law.json`, `gate/registry.json`, `tools/importcheck/rules.json`); for `gate/nets.json`, `net` (the net's `id`) and `field` (one of `find`, `replace`, `patch`, `file`, `pkg`, `guards`); for the others, `pointer` (an RFC 6901 JSON pointer to a string value); `from`, `to` (`from` found exactly once in that string value; optional `line`, 1-based within the value, when it occurs more than once). Emitted by the table writers from each row's couplings into the sidecar (§5); the lane copies them into the map |
| `kept` | array | no | every occurrence of an old spelling inside a string that the commit keeps on purpose (DQ-2; v3 forms, §2.8): in a source file `{file, line, index, text}` — `line` the **before-side** line, matched through the source diff; `index` the 0-based occurrence among identical string tokens on that line; in `gate/nets.json` `{file, net, field, index, context}` — the 0-based whole-word occurrence in that field's value, `context` a snippet for the reviewers. Refused in a module that performs a non-literal lookup (NR-3) |
| `scan` | array of strings | no | the row's couplings (DQ-8): tracked paths the leftover scan's string search covers besides its fixed set (§2.10); filled from the row's couplings in the sidecar and checked by `renameledger.py` against it |
| `text` | array | no | every Go-owned golden or testdata file the commit changes: `file`, `test` (the top-level Go test that regenerates it), `flag` (the regeneration flag, default `-update`), `why`. v2: no net is ever exempt (`gate/nets.json#…` is refused, DA-7), and a Python-owned file is refused (open point 4) |
| `checked` | array of strings | no | **documents only** (DQ-2, DA-8): paths ending `.md`, or under `docs/sprints/**` or `docs/reviews/**` (closed records, reviews, plant JSON, ADRs annotated not rewritten), whose old spellings the leftover scan reports but does not refuse; a source, net, law or driver file is never `checked` — its occurrences are fixed or `kept` one by one |

### 1.3 Validation (both loaders, identical messages)

The loader is pure: bytes in, a map or one error out. Every error is `map <path>: <message>` and exits 2. Rules, in this order (the first failing rule decides):

1. The bytes are UTF-8 JSON; one top-level object; no duplicate key at any depth → `not JSON: <decoder message>` / `the top level is not an object` / `duplicate key "<k>"`.
2. Top-level keys ⊆ {schema, commit, go, py, files, packages, literals, edits, kept, scan, text, checked} → `unknown key "<k>"`. `schema` present and the integer 1 → `schema must be 1`.
3. `commit` a non-empty string with no newline → `commit must be one non-empty line`.
4. Each list key, when present, is an array of objects (an array of strings for `checked`) with exactly the keys of §1.2 (required present, no other) → `<list>[<i>]: unknown key "<k>"` / `<list>[<i>]: missing "<k>"` / `<list>[<i>]: <k> must be a string`. `unexport`, when present, is `true` → `go[<i>]: unexport must be true when present`.
5. Something to rename: at least one of `go`, `py`, `files`, `packages` non-empty → `nothing to rename`.
6. One language: `go` or `packages` or a `.go` entry of `files` makes the map Go; `py` or a `.py` entry of `files` makes it Python; both → `a map renames in one language; split the commit`. A `files` entry not ending `.go` or `.py` → `files[<i>]: only .go and .py files are renamed`.
7. Identifiers: every element of `object` (split on `.`, then the `#local` part, then `@k`) and `to` is an identifier — Go: `go/token.IsIdentifier` and not `_`; Python: `str.isidentifier()`, not `keyword.iskeyword`, not `_` → `<list>[<i>]: "<s>" is not an identifier`. `to` has no `.` → `<list>[<i>]: to renames one element; "<to>" is dotted`. `@k`: k a decimal ≥ 1 without leading zeros → `<list>[<i>]: @<k> is not a declaration ordinal`.
8. Not a no-op: `to` ≠ the object's last element → `<list>[<i>]: "<to>" renames nothing`.
9. One-to-one: no two entries with the same (`pkg`|`module`, `object`) → `<list>[<i>]: <object> is mapped twice`; no two entries with the same (`pkg`|`module`, the object's parent, `to`) — the parent is `object` without its last element, so two locals of one function onto one name and two fields of one type onto one name both fail → `<list>[<i>]: two objects map onto <parent>.<to>`. A swap (`a`→`b`, `b`→`a`) passes.
10. Exportedness (Go only; exported = first rune upper case, `unicode.IsUpper`): old exported and `to` unexported without `unexport` → `go[<i>]: <object> → <to> unexports; flag it "unexport": true`; `unexport` with old unexported or `to` exported → `go[<i>]: unexport set, but <object> → <to> does not unexport`; old unexported and `to` exported → `go[<i>]: <object> → <to> exports a name; a rename never adds to the API`. A `#local` with an upper-case first letter changes nothing visible, so rule 10 skips locals.
11. Paths (`files`, `packages`, `literals[].file`, `text[].file` before `#`, `checked`): repo-relative, `/`-separated, no empty, `.` or `..` element, no leading `/`, no trailing `/` → `<list>[<i>]: "<p>" is not a clean repo-relative path`. `files`: `from` ≠ `to`, same extension; a `.go` pair in one directory (K4 is a move within one package) → `files[<i>]: a Go file moves only within its directory` (DA-21). `packages`: `from` ≠ `to`; neither inside the other. `checked`: no duplicates → `checked: "<p>" listed twice`; a path that does not end `.md` and is not under `docs/sprints/` or `docs/reviews/` → `checked[<i>]: <p> is live; fix the leftover or keep it` (DQ-2, DA-8). `scan`: clean paths, no duplicates → `scan: "<p>" listed twice`. `kept` (v3 forms, §2.8): a source entry has exactly `file`, `line` (integer ≥ 1), `index` (integer ≥ 0), `text` (non-empty); a `gate/nets.json` entry has exactly `file`, `net`, `field` (one of find, replace, patch, guards, test, subtest, py, file, pkg), `index`, `context` → `kept[<i>]: missing "index"` / `kept[<i>]: a nets.json kept names net, field and index, not a line`; no two entries alike → `kept[<i>]: listed twice`.
12. `literals`: `from` ≠ `to` (→ `literals[<i>]: from and to are the same`), both non-empty; `line`, when present, an integer ≥ 1 (→ `literals[<i>]: line must be a positive integer`); no two entries with the same (`file`, `line`, `from`) (→ `literals[<i>]: listed twice`). `edits`: `file` one of the four law files (→ `edits[<i>]: <file> is not a law or data file`); `net` and `field` exactly for `gate/nets.json`, `pointer` exactly for the others (→ `edits[<i>]: a nets.json edit names net and field` / `edits[<i>]: <file> edits name a pointer`); `field` in {find, replace, patch, file, pkg, guards} (→ `edits[<i>]: field <f> is not editable in a rename`); `from` ≠ `to`. (Where each is found, and the token rule, are the proof's checks, §2.8, §2.9.)
13. `text`: `test` and `why` non-empty (→ `text[<i>]: test must be non-empty` / `why must be non-empty`); a `file` containing `#` → `text[<i>]: a net is never exempt; list its edits` (DA-7); a `.py` file, or a file under `gate/` → `text[<i>]: <file> is Python-owned; no Python test regenerates a file` (open point 4).

### 1.4 The shared fixtures

`tools/astequal/testdata/renamemap/` (lane TG writes them in its first commit, §2 stub; Go's tool ignores `testdata`; the Python loader's tests read them by path from the repo root). `valid/*.json` must load; `invalid/*.json` must fail with exactly the message on its line in `invalid.txt` (`<file name><TAB><message without the "map <path>: " prefix>`). A third test in each language loads every committed `docs/sprints/s1-1c-12-renames/*.json` and asserts each name matches §1.1's pattern (a §10 rule of 2026-11-14).

| File | Content (compact) | Expect |
|---|---|---|
| `valid/go-minimal.json` | `{"schema":1,"commit":"refactor(text): IngestFlags -> HasInvisibles","go":[{"pkg":"github.com/vorsar/cep/internal/text","object":"IngestFlags","to":"HasInvisibles"}]}` | loads |
| `valid/go-full.json` | the §1.2 example without `py` | loads |
| `valid/py-full.json` | the §1.2 example's `py` entries, `files` `gate/bench/gorun.py`→`gate/bench/proc.py`, a `literals` entry in `gate/bench/tests/test_nets.py`, `checked` | loads |
| `valid/swap.json` | `go`: `p.a`→`b`, `p.b`→`a` | loads |
| `valid/local-ordinal.json` | `go`: `object` `F#x@2` → `y` | loads |
| `valid/unexport.json` | `go`: `Anchor`→`anchorPoint`, `"unexport":true` | loads |
| `valid/packages.json` | `packages`: `io`→`cepio`, with `literals` in `gate/proofs/drivers/test_api_planted.py` | loads |
| `valid/local-type-member.json` | `go`: `object` `encode#field.name` → `label` (DA-11) | loads |
| `valid/kept-scan.json` | the §1.2 `kept` and `scan` | loads |
| `invalid/not-json.json` | `{"schema":1,` | `not JSON: ...` (the prefix only is compared: `not JSON:`) |
| `invalid/array.json` | `[]` | `the top level is not an object` |
| `invalid/duplicate-key.json` | `{"schema":1,"schema":1,...}` | `duplicate key "schema"` |
| `invalid/unknown-key.json` | adds `"law":[]` | `unknown key "law"` |
| `invalid/schema-2.json` | `"schema":2` | `schema must be 1` |
| `invalid/commit-empty.json` | `"commit":""` | `commit must be one non-empty line` |
| `invalid/entry-extra-key.json` | `go[0]` has `"kind":"func"` | `go[0]: unknown key "kind"` |
| `invalid/entry-missing-to.json` | `go[0]` without `to` | `go[0]: missing "to"` |
| `invalid/unexport-false.json` | `"unexport":false` | `go[0]: unexport must be true when present` |
| `invalid/nothing.json` | only `checked` | `nothing to rename` |
| `invalid/two-languages.json` | one `go`, one `py` entry | `a map renames in one language; split the commit` |
| `invalid/file-ext.json` | `files`: `a.md`→`b.md` | `files[0]: only .go and .py files are renamed` |
| `invalid/not-ident.json` | `to`: `"9lives"` | `go[0]: "9lives" is not an identifier` |
| `invalid/py-keyword.json` | `py` `to`: `"class"` | `py[0]: "class" is not an identifier` |
| `invalid/to-dotted.json` | `to`: `"a.b"` | `go[0]: to renames one element; "a.b" is dotted` |
| `invalid/ordinal-zero.json` | `F#x@0` | `go[0]: @0 is not a declaration ordinal` |
| `invalid/no-op.json` | `IngestFlags`→`IngestFlags` | `go[0]: "IngestFlags" renames nothing` |
| `invalid/mapped-twice.json` | two entries for `p` `a` | `go[1]: a is mapped twice` |
| `invalid/two-onto-one.json` | `p.a`→`c`, `p.b`→`c` | `go[1]: two objects map onto c` (parent empty: printed as the bare name) |
| `invalid/unexport-unflagged.json` | `Anchor`→`anchor` | `go[0]: Anchor → anchor unexports; flag it "unexport": true` |
| `invalid/unexport-wrong.json` | `anchor`→`anchorPoint` with `unexport` | `go[0]: unexport set, but anchor → anchorPoint does not unexport` |
| `invalid/exports.json` | `row`→`Row` | `go[0]: row → Row exports a name; a rename never adds to the API` |
| `invalid/path-dotdot.json` | `checked`: `["docs/../x.md"]` | `checked[0]: "docs/../x.md" is not a clean repo-relative path` |
| `invalid/go-file-moves-dir.json` | `files`: `internal/a/x.go`→`internal/b/x.go` | `files[0]: a Go file moves only within its directory` |
| `invalid/checked-twice.json` | `checked` lists one path twice | `checked: "<p>" listed twice` |
| `invalid/literal-same.json` | `literals[0]` `from` = `to` | `literals[0]: from and to are the same` |
| `invalid/literal-line-zero.json` | `literals[0]` `"line": 0` | `literals[0]: line must be a positive integer` |
| `invalid/literal-twice.json` | two `literals` with one file, line and `from` | `literals[1]: listed twice` |
| `invalid/edit-id.json` | `edits[0]`: `{"file":"gate/nets.json","net":"g2-120","field":"id",…}` | `edits[0]: field id is not editable in a rename` |
| `invalid/edit-other-file.json` | `edits[0].file` = `Makefile` | `edits[0]: Makefile is not a law or data file` |
| `valid/literal-lines.json` (valid) | two `literals` entries, `"fresh_run"` at lines 43 and 302 of `gate/baseline/tests/test_regen.py` | loads |
| `valid/edits.json` (valid) | the §1.2 `edits` (a `find` and a `guards` edit) | loads |
| `invalid/net-text.json` | `text`: `{"file":"gate/nets.json#G2-141","test":"nets-anchors","why":"x"}` | `text[0]: a net is never exempt; list its edits` |
| `invalid/text-python.json` | `text[0].file` = `gate/bench/tests/testdata/x.txt` | `text[0]: gate/bench/tests/testdata/x.txt is Python-owned; no Python test regenerates a file` |
| `invalid/checked-source.json` | `checked`: `["gate/runner/law.py"]` | `checked[0]: gate/runner/law.py is live; fix the leftover or keep it` |
| `invalid/checked-nets.json` | `checked`: `["gate/nets.json"]` | `checked[0]: gate/nets.json is live; fix the leftover or keep it` |
| `invalid/kept-line-zero.json` | `kept[0].line` = 0 | `kept[0]: line must be a positive integer` |
| `invalid/scan-twice.json` | `scan` lists one path twice | `scan: "<p>" listed twice` |
| `invalid/to-not-string.json` | `go[0].to` = 3 | `go[0]: to must be a string` (DQ-11) |
| `invalid/ordinal-leading-zero.json` | `F#x@01` | `go[0]: @01 is not a declaration ordinal` |
| `invalid/files-same.json` | `files`: `a.go`→`a.go` | `files[0]: from and to are the same` |
| `invalid/files-ext.json` | `files`: `a.go`→`a.py` | `files[0]: from and to differ in extension` |
| `invalid/packages-nested.json` | `packages`: `io`→`io/x` | `packages[0]: from and to are nested` |
| `invalid/edit-nets-no-field.json` | a nets.json edit without `field` | `edits[0]: a nets.json edit names net and field` |
| `invalid/edit-pointer-names-net.json` | a registry edit with `net` | `edits[0]: gate/registry.json edits name a pointer` |
| `invalid/text-empty-test.json` | `text[0].test` = `""` | `text[0]: test must be non-empty` |
| `invalid/text-empty-why.json` | `text[0].why` = `""` | `text[0]: why must be non-empty` |

## 2. The Go proof — `tools/astequal`'s rename mode

### 2.1 Command line

```
astequal -renames <map.json> <before-rev> [<after-rev>]
```

`run` (`tools/astequal/main.go`) dispatches when `args[0] == "-renames"` to `runRenames(dir, args[1:], stdout, stderr) int`; the existing usage is unchanged and its tests stay as they are. No `flag` package (the existing tool has none). With no `<after-rev>`, the after side is the work tree at `dir`. **The pinned build** (plan S1): `go -C <proof-worktree> build -o <bin> ./tools/astequal` once from PR 1's tip in its own worktree, then `<bin> -renames <map> <parent> <commit>` with the lane's repo as the working directory; the lane report records `<bin>`'s commit (`git -C <proof-worktree> rev-parse HEAD`).

### 2.2 Files (all in `package main`, `tools/astequal/`; no new package, no exported name, no ARCHITECTURE §3 line)

| File | Holds |
|---|---|
| `rmap.go` | `renameMap` and its entry types; `loadMap(name string, data []byte) (*renameMap, error)` (§1.3) |
| `rmap_test.go` | the shared fixtures; every committed map |
| `renamed.go` | the pure core: `compareRenamed` (§2.3) |
| `objkey.go` | symbolic object keys (P1, §2.4) |
| `link.go` | method links and the module-edge refusal (P2), embedded fields (P3) |
| `reflective.go` | the reflective-consumer rules (P7) |
| `others.go` | every non-Go changed file: the path forms, `edits` and the token rule, rules J/N/G/R/T, `literals` in other-language files, the leftover scan (P6); a pure core over byte maps |
| `typed.go` | the adapter: git, throwaway worktrees, `go list -export -deps -test -json`, the gc importer for non-module packages, `go test -run` for `text` entries |
| `renames.go` | `runRenames`: argument parsing, calling the adapter and the core, printing, the exit code |
| `renamed_test.go`, `others_test.go`, `typed_test.go` | §6's Go cases (§6 below) |
| `canon.go` (edited) | `sideState.file` split: `parse(name, body) (*ast.File, *token.FileSet, error)` and `(*sideState).parsed(name string, fset *token.FileSet, file *ast.File, size int)`, so the rename mode feeds rewritten syntax trees to the same canonical form. The existing `canonical(files)` keeps its signature and behaviour; `astequal_test.go` is unchanged and green |
| `main.go` (edited) | the dispatch line in `run`; `compareSources` keeps its signature, its loop moves into `compareCanon(b, a map[string]string) (differ []string, decls int)` which both modes call |

### 2.3 The pure core

```go
// unit is one type-check: a package or one of its test variants, as go list -test names it.
type unit struct {
	path      string            // import path without the variant suffix ("github.com/vorsar/cep/internal/runtime"; "…/runtime_test" for an external test package)
	variant   string            // go list's ImportPath ("…/runtime", "…/runtime [….test]", "…/runtime_test [….test]")
	files     []string          // repo-relative paths of the Go files it compiles, sorted by name (the go command's order)
	importMap map[string]string // go list's ImportMap: an import path → the variant it resolves to
}

// side is one revision as the core sees it: every tracked file it reads, and the module's units.
type side struct {
	files    map[string][]byte // repo-relative path → bytes: every Go file of every unit, every changed file, every file the leftover scan reads
	units    []unit            // module units only (the main module; gate/proofs is a second module, see §2.10)
	external types.Importer    // standard library and third-party packages (participle): the adapter's gc importer over go list's export data; tests use importer.ForCompiler(fset, "source", nil)
	module   string            // "github.com/vorsar/cep"
	changed  []string          // repo-relative paths git diff names between the two sides (renames off), both sides' names
}

// verdict is the core's answer. Exit 2 when refused is non-empty, else 1 when differ is non-empty, else 0.
type verdict struct {
	refused []string // one line each, §2.12's texts
	differ  []string // one line each: a differing key, a differing line, or an identifier whose object changed
	linked  []string // "linked <before key> -> <to>": renames the core derived (P2, P3), printed with exit 0 too
	checked []string // "checked <path>:<line>: <old spelling>": leftover hits in checked files, printed, never refused
	files, decls, idents, renamed int
}

func compareRenamed(before, after side, m *renameMap, fset *token.FileSet) (verdict, error)
```

`compareRenamed` type-checks each side itself, module packages from source (the scratch programs read module packages from export data; checking them from source keeps every object's exact column, so within one side two units' objects for one declaration are merged by exact position, not by line). The core checks units in import order (a unit's module imports resolve, through its `importMap`, to the `*types.Package` the core already checked for that variant; anything else goes to `external`). An error (a type error, an import cycle, a unit whose file is missing from `files`) is returned as `error` → exit 2. The core never touches git, the disk or a process.

### 2.4 The object key (P1)

Objects are per type-check, and a rename changes spellings, columns and sometimes lines, so neither pointer nor position matches across the two sides. **Each side maps every object to a side-independent symbolic key; the before side's keys are computed after applying the map; the canonical forms print each identifier as its object's key.**

1. **Within one side**, one declaration reached from several units (the package, its in-package test variant, the external test package's import of that variant, another package's import of the plain package) is one object: key it by (declaring package path, declaration `token.Position` with file, line **and column**) — exact because every module unit is checked from source with one `token.FileSet` and one parse per file. (The scratch `refs` program keyed by package, name, file and line because export data drops the column; the core does not use export data for module packages.)
2. **The symbolic key** of an object:
   - package level: `<pkg path>.<Name>`;
   - a method: `<pkg path>.<Recv base type name>.<M>`; a method of a named interface: `<pkg path>.<Iface>.<M>`;
   - a field: `<pkg path>.<Type>.<f>`; a field of an anonymous struct nested in a type: `<pkg path>.<Type>.<f>.<g>`; an embedded field's name is its type's name (go/types: `Var.Embedded()`);
   - a method of an anonymous interface or a field of an anonymous struct inside a function: `<pkg path>.<Decl>#<k>.<M>` where `<Decl>` is the enclosing top-level declaration's key (`Func`, `Type.Method`) and `<k>` the ordinal of that type literal in it, in source order;
   - a field or method of a **named type declared inside a function** (DA-11; 20 such types in the tree, one in production at `internal/model/canonical.go:83`): `<pkg path>.<Decl>#<T>@<k>.<f>`, k the ordinal of declarations of the spelling `T` in the declaration (the map may write `Func#T.f` when k = 1 is the only one);
   - a parameter, result, local, or closure local: `<pkg path>.<Decl>#<name>@<k>`, k the ordinal of declarations **of that spelling** within the top-level declaration, in source order (a `:=` that redeclares nothing new is not a declaration; a `range`, `switch x :=` or type-switch symbol counts once per clause, as go/types' `Implicits` gives one object per case clause, each a declaration at the clause);
   - a label: `<pkg path>.<Decl>:<label>` (labels are refused when mapped, §2.11);
   - a package name: `import "<path>"` plus the local name;
   - predeclared: `universe.<name>`; non-module: `<path>.<…>` as above from the object's own package (no positions).
3. **On the before side**, the mapped objects (and the derived links, P2/P3) take their `to` spelling *first*; the ordinals `@k` of locals are then counted over the new spellings. A pure rename keeps declaration order, so the ordinals line up with the after side's.
4. **The canonical form**: the core copies each changed package's files' syntax trees, sets every resolved `*ast.Ident`'s `Name` to its object's symbolic key (the before side with the map applied), and passes the trees to astequal's `parsed` (comments stripped, strings folded, directives kept, declarations keyed). An identifier with no object (the package clause, `_`) keeps its spelling. The two sides are compared with `compareCanon`, package by package, for **every package that holds a changed `.go` file and every module package that imports, directly or transitively, a package declaring a renamed or linked object** (DA-1: a promoted selector in an untouched importer can change its binding), all units' files included. The type check already covers every unit, so the extra compare costs printing only.

**Worked: the swap** (`a` ↔ `b`, package level, map `p.a→b`, `p.b→a`). Before: `var a = 1; var b = 2; func f() int { return a - b }`. Before keys after the map: `a`'s object is `p.b`, `b`'s is `p.a`; `f` prints `return p.b - p.a`. After, done consistently: `var b = 1; var a = 2; func f() int { return b - a }` prints `return p.b - p.a`; the declarations key as `var p.b` (= 1) and `var p.a` (= 2) on both sides → **equal, exit 0**. With one reference missed (`return a - a`): after prints `p.a - p.a` → `f` differs → **exit 1**, naming `func p.f` and the identifier (`p.go:3:22: a resolves to p.a, before p.b`).

**Worked: two locals of one spelling in sibling scopes.** `func F() { { x := 1; use(x) }; { x := 2; use(x) } }`, map `F#x@2 → y`. Before: the first `x` is `F#x@1`; the second takes `y` and is `F#y@1`. After: `{ x := 1; use(x) }; { y := 2; use(y) }` → `F#x@1`, `F#y@1` → **equal**. `F#x` without `@` → the core finds two objects → **exit 2**, `go[0]: F#x names 2 objects; add @1 or @2`. Capture: `func F(){ x := 1; { y := 2; _ = x + y } }`, map `F#x→y` → `y` is declared in a scope inside `x`'s → **exit 2** (§2.4a, rule 2); were it let through, the inner `x` use would print `F#y@2` after and `F#y@1` before → exit 1.

**Worked: one object from an in-package and an external test package.** `internal/runtime`'s `Pending` (G5-119's shape) is declared in a `runtime` file and used from `shard.go:211`, from an in-package `_test.go` file and from `runtime_test`. Units: `…/runtime`, `…/runtime [….test]` (files + in-package test files), `…/runtime_test [….test]` (imports the `[….test]` variant through its `importMap`), and `…/partition` (imports the plain package). The declaration's position is one, so all four units' objects merge into one; its key is `github.com/vorsar/cep/internal/runtime.<Type>.Pending` from every use; every use in every unit's files is rewritten. (This is the scratch `typespike/tests` program's proven loading — `ImportMap` steering each import to the test variant — checked from source.)

### 2.4a The new-name refusal, by scope (Appendix A's refusal, read through the type checker)

Appendix A refuses "a new name already spelled anywhere in the directory's test binary". It was written for a spelling map, where a package-wide spelling check was the only way to be sure no binding changes. Read literally on the type-resolved proof, it refuses ordinary names: T1 measured `tokens`, `outputs`, `counts`, `tables`, `src`, `recording`, `step`, `ingest`, `admission`, `rest` and `dispatch` each already spelled as some other identifier in their package (the coordinator checked it on the code). **The rule below refuses every place where a new spelling can meet another declaration that an identifier could bind to, and nothing else.** Go binds an unqualified identifier only through its enclosing scope chain, and a selector only through its operand's type (`go/types`: `Scope.LookupParent`, `LookupFieldOrMethod`). So a declaration of the same spelling in a scope that is neither an ancestor nor a descendant of the renamed object's scope, or a selector name on an unrelated type, can never bind a reference to the renamed object, and the renamed object can never bind one of theirs. That is Appendix A's intent: no capture, no shadowing, no rename onto an existing or a predeclared name. Only the set checked is narrower.

**Departure (DA-4(a)), stated here:** this rule replaces Appendix A's "a new name already spelled anywhere in the directory's test binary" (decision 3 keeps Appendix A's refusals; the plan check's §1 says "Kept, all four"). It is a departure from that wording, put to the owner at G1 by the coordinator with T1's 11 measured names; until the owner answers, the plan check's §1 carries the row and this rule is what TG builds.

Definitions, over the before side **with the whole map applied** (every mapped and linked object already carries its `to` spelling, so a swap or a chain is judged on its result). O is a renamed object, N its new spelling, S = `O.Parent()` (the scope that declares it; for a package-level O, the package scope **of every unit that compiles the package**, so the in-package test files count; an external test package `p_test` sees O only as `p.N`, a selector, and is checked by rule 5 only). A declaration "of N" is any object other than O whose spelling under the map is N.

1. **Same scope.** S declares N → refused. (Two package-level objects, two parameters of one function, a function and a type of one package.)
2. **A scope inside S declares N** (any descendant of S: the file scopes with their imports, function, block, `if`/`for`/`switch`/`case` scopes, function literals, in every unit) → refused, whether or not O is referenced there. (A reference to O inside that scope would bind to the inner N: capture. Refusing every such declaration, not only those with an affected reference, is the conservative reading Appendix A asks for.)
3. **A scope enclosing S, inside the module, declares N** (for a local O: its enclosing blocks, function, the file scope's imports, the package scope of every unit of the package) → refused, whether or not N is referenced inside S. (A reference to the outer N inside S would now bind to O: shadowing.)
4. **Predeclared.** `types.Universe.Lookup(N) != nil` → refused (Appendix A, kept, though shadowing a predeclared name is legal Go).
5. **Selectors.** For a field or method O of type T (each member of O's link set, P2/P3, for its own type): N is a field or method of T or `*T` at any embedding depth (`types.LookupFieldOrMethod(T, true, pkg, N)` and with `*T`); or a type E in any module unit embeds T (directly or through embedded fields) and E reaches N **at any depth** by a path that does not go through O (DA-1: at a smaller or equal depth the promoted `e.N` would resolve elsewhere or become ambiguous; at a greater depth every existing `e.N` would now bind to O — capture) → refused. For a package-level O, `p.N` as a selector from another package is checked by rule 3's package scope (N is declared there or not).

6. **Interface satisfaction (DQ-1 = DA-2, NR-1).** Let I* be every module interface whose method set the map changes (a renamed or linked interface method) plus every module interface that any renamed or linked receiver satisfies before or after. For **every** module type R (each named non-interface type of every unit, as T and `*T`, embedders included) and every interface I in I* ∪ {every module interface whose method names include an old or new spelling of the map}, `types.Implements(R, I)` must be the same before (under the map: each interface's and each type's method names taken with every mapped and linked spelling) and after. NR-1's shape is caught here: `Labeler.Label → Name` with `T.Label → Name` makes the unlinked `U` (which already had `Name`) newly satisfy `Labeler`. A difference → refused, naming the pair and every site that tests it: `go[<i>]: <key> → <to> makes <R> satisfy <I>, tested at <file:line>` / `… makes <R> stop satisfying <I>, tested at <file:line>`. A pair no site tests is reported the same way (a later caller could). The cost is one `types.Implements` per (type, interface) pair of I*, over every unit: thousands of calls, milliseconds.
7. **Example functions (DQ-16).** An old or new spelling named by an `Example<Ident>`, `Example<Ident>_<Method>` or `Example_<suffix>` test function of the package (go vet ties the name to the identifier) → refused: `go[<i>]: Example<…> at <file:line> names <old|to>; a test rename is S1.1c-13's`. None names a mapped object today (only `Example_embed` and archcheck's `ExampleX`).

Every refusal names the other declaration: `go[<i>]: "<N>" is declared at <file:line> <in the same scope as | in a scope inside | in a scope enclosing> <key>` · `go[<i>]: "<N>" is predeclared` · `go[<i>]: <Type>.<N> already exists (<file:line>)` · `go[<i>]: <Embedder>.<N> at <file:line> would hide the promoted <key>`. **The symbolic-key compare is a second net:** a binding change that slipped past this rule prints a different key at the after side (exit 1).

**Chains and swaps are allowed.** A chain in one map (`nullErr → nullFault` while the old `nullFault → nullFaultX`) and a swap (`a → b`, `b → a`) are consistent renamings: the rules above look at spellings under the whole map, so the old `nullFault` no longer spells `nullFault` and does not collide. The loader's one-to-one rule (§1.3, rule 9) still refuses two objects onto one name. A chain split across two commits is two maps, each proven against its own parent; the first commit's `nullErr → nullFault` is refused there (rule 1) unless the second rename comes first.

**Worked, on this tree** (the three real collisions T1 found, the coordinator verified):

| Rename | Rule | Verdict |
|---|---|---|
| any object of `internal/event` (a package-level name, or a local of any function in the package) to `skipSpace` | `skipSpace` is a package function (`internal/event/object.go:114`): for a package-level O, rule 1; for a local, rule 3 (the package scope encloses every function) | **refused**: `"skipSpace" is declared at internal/event/object.go:114 in the same scope as` / `in a scope enclosing <key>` |
| a package-level object of `internal/event` to `typeFault` | `typeFault := func(…)` is a local closure in a test function (`internal/event/value_operands_test.go:83`), in a scope inside the package scope of the `internal/event [internal/event.test]` unit: rule 2 | **refused**: `in a scope inside <key>` |
| a parameter or local of `pragmaRest` (`internal/parser/lexer.go:181`) to `toks` | `toks, err := relex(…)` (`lexer.go:192`) declares `toks` in the `if rest := …` block inside `pragmaRest`'s function scope: rule 2 | **refused**: `"toks" is declared at internal/parser/lexer.go:192 in a scope inside <key>` |
| a field `T.f → tables` in a package where some function G has a local `tables` | a field is in no scope; rule 5 finds no `tables` in T's field or method set at any depth, nor in a type embedding T; G's local is not on any scope chain of a selector | **allowed** |
| a local `F#y → tables` where another function G of the package has a local `tables` | G's scope is neither an ancestor nor a descendant of F's; no `tables` in F, its blocks, its file's imports or the package scope | **allowed** |

**The same rule for Python**, over `symtable` scopes: S is O's scope; rule 2 covers nested function, lambda and comprehension scopes (a class scope does not enclose its methods, as Python resolves names); rule 3 covers enclosing function scopes, the module scope and the module's imports; rule 4 is `builtins`; a Python function's local is local throughout the function, so any assignment of N anywhere in S counts under rule 1. Members follow §3.4 (an attribute has no scope).

### 2.5 Methods linked through interfaces, and the module's edge (P2)

Algorithm, over the before side's checked units:

1. **Interfaces.** Collect every interface type the module mentions: every named interface declared in a module unit, and every interface literal appearing anywhere in module files (`types.Info.Types` entries whose type's underlying is `*types.Interface`), each with the positions where it is used as a **type-assertion or type-switch target** (`*ast.TypeAssertExpr`, type-switch case types) and the static type of that assertion's operand.
2. **Concrete types.** Every named non-interface type declared in a module unit, `T` and `*T`.
3. **The link relation.** For a mapped method `X.M` (X concrete or interface): the link set L is the connected component, under "share a method object or must share a name", of: X.M; every interface I of step 1 with a method M such that some T in L's receivers satisfies I (`types.Implements(T, I)` or `types.Implements(*T, I)`), joined with I.M; every concrete T of step 2 whose method set has M and which satisfies some I already in L; embedded interfaces share method objects (go/types gives the embedded method's `*types.Func`), so no extra step. Iterate to a fixed point.
4. **Linked objects are listed, and checked (v2, open point 3).** Every member of L must be an entry of the map with the same `to`; a member missing → exit 2: `go[<i>]: <key> is linked to <member key> (<why>); add it to the map with the same to`. So the table, the sidecar, the maps and the ledger see one set. Case 8 becomes exit 2 (the plan check's §6 case 8 changes with it: the coordinator records it). The real interface is `plan.Counted`, `Stats() Stats` (`internal/plan/plan.go:73`, DA-21).
5. **The module's edge — exit 2**, before any compare, when for any member of L:
   - (a) a type in L's receivers satisfies, before or after the rename (with M, or with the new name in place of M), an interface declared **outside** the module that has M or `to` among its methods — every interface in every non-module package the type-check loaded (the standard library and participle), plus the universe's `error`;
   - (b) an interface in L is the target of an assertion (step 1) whose operand's static type is an interface declared outside the module, or the empty interface (`any`, `interface{}`) — the operand can hold a value whose type the module does not own (`internal/playback/recorder.go:228`: `r.w.(interface{ Flush() error })`, `r.w` an `io.Writer`; the identical literal at `internal/runtime/recorder.go:269` joins L through `playback.Recorder`, so renaming `Recorder.Flush` is refused);
   - (c) M or `to` is one of the names the standard library calls by name at run time: `String`, `GoString`, `Format`, `Error`, `Unwrap`, `Is`, `As`, `MarshalJSON`, `UnmarshalJSON`, `MarshalText`, `UnmarshalText`, `MarshalBinary`, `UnmarshalBinary` (most also match (a); the list holds them even where no loaded interface declares them, e.g. `Unwrap() []error`).
   Message: `go[<i>]: <key> is linked to <ext> outside the module (<reason>); a type the module does not own can be asked for <M>` with `<reason>` one of `satisfies <iface>`, `asserted on <operand type> at <file:line>`, `<M> is called by name at run time by fmt or errors`.

### 2.6 Embedded fields (P3)

When a mapped type `T` → `U` (or a type derived by a package move) is embedded in a struct S (a field with `Embedded()` whose type is `T`, `*T`, `pkg.T` or `*pkg.T`), the embedded field `S.T` is linked to it and must be its own map entry `S.T → U` (missing → exit 2, as §2.5 step 4). Every identifier whose object is that field — explicit selectors `x.T`, keyed composite-literal keys `T: …` — prints the derived key. Promoted selectors `x.f` through the embedded field name no identifier spelled `T`; their objects are `T`'s members and their keys do not change. A new name `U` that would be shadowed or would shadow at another embedding depth (S also has a field or method `U`, or promotes one) is refused by §2.4a's rule 5, and any change of what `x.f` resolves to shows as a key change (exit 1). G6-21's `NoTimers`, embedded in plan's `state` and `twState`: renaming the type renames both embedded fields and every `s.NoTimers` selector, as derived renames.

### 2.7 Comments (P5)

The canonical form drops every comment except `//go:` directives (as astequal does: `stripComments`, `fileDirectives`). A doc comment naming a renamed identifier is updated in the same commit by the lane and read by the reviewers, not proven. Comments are not scanned by P6. A `//go:embed` or `//go:generate` line in a package the map touches that spells an old identifier or a renamed file's base name → exit 2 (none exist today).

### 2.8 String literals (`literals`, `kept`) and the token rule

**Locating.** For each `literals` entry in a `.go` file: the occurrence is `from` starting on `line` (when given; exactly one occurrence must start on that line) or the file's only occurrence (when `line` is absent; more than one → exit 2, `literals[<i>]: "<from>" occurs <n> times in <file>; give its line`). The occurrence must lie inside one STRING token of the before file (`go/scanner`: the token's span contains the occurrence's span), else exit 2 (`literals[<i>]: "<from>" at <file:line> is not inside one string literal`); after replacing it with `to`, that token must still scan as one STRING token and the file's token sequence must be otherwise unchanged, else exit 2 (`literals[<i>]: "<to>" does not keep one string literal`). Repeats are several entries, one per line (`"fresh_run"` at `gate/baseline/tests/test_regen.py:43` and `:302`; `from gate.bench import gorun\n` inside four child-source strings of `test_gorun.py`).

**The token rule (DA-3, NR-2), stated here and applied to every `literals` and every `edits` entry.** Decode the whole string token before and after (`strconv.Unquote`; Python `ast.literal_eval` of the token, f-string constant parts decoded as Python does). On the **decoded values**, first mark the **format directives** in full: Go `fmt` directives `%` [flags `+-# 0`] [`[n]` argument index] [width or `*` or `[n]*`] [`.` precision or `.*` or `.[n]*`] [`[n]`] verb (and `%%`); Python `%`-directives `%` [`(key)`] [flags `#0- +`] [width or `*`] [`.` precision] [length `hlL`] conversion (and `%%`); Python `str.format` fields `{` field-name [`!` conversion] [`:` format-spec] `}` (and `{{`, `}}`). Then split into identifier runs (`[A-Za-z_][A-Za-z0-9_]*`) and the text between. The two must have the same number of runs; the text between must be equal **ignoring spaces, tabs and line breaks** (DA-9) *(amended 2026-11-30, W1 — [owner](decisions.md#owner-decisions-2026-11-30--during-s11c-12s-w1), decision 2: inside a format directive the text must be equal byte for byte, spacing included)*; every run that differs must be an old → new pair of this map (an entry's last element and its `to`, a moved module's dotted part, or a `packages` pair's path element). **A differing run is refused when it lies anywhere inside a format directive** (NR-2: `"%[1]d"` → `"%[1]delay"` under `d → delay` prints `5elay`; `"%(k)s"` → `"%(k)step"` prints `vtep`), **with one exception: the `(key)` mapping name of a Python `%`-directive, and the field name of a `str.format` field, are identifier slots** (a key or attribute named by the map renames there); and when the character before it is `\\` (an escape). Refusals: `literals[<i>]: "<from>" → "<to>" is not a rename under this map (<reason>)` with `<reason>` one of `runs differ in number`, `text between runs differs`, `<a> → <b> is not a pair of the map`, `run after \\`, `run inside a format directive <directive>`. An edit that changes a word rather than an identifier (G6-23's message) fails the token rule: **message changes are forwarded by default** (DA-16; §5's optional closed-list kind).

**`kept` (DQ-2, NR-3, v3 keys).** Each entry names one occurrence of an old spelling inside a string that the commit keeps on purpose:
- **in a Go or Python source file:** `{file, line, index, text}` — `line` is the **before-side** line (matched to the after side through the source diff, so a re-wrapped line still finds it), `index` the 0-based occurrence among identical string tokens on that line (`kept` for one of two `"id"` tokens on `gate/runner/law.py:722`), `text` the token's source text. The token must exist unchanged at the mapped after line and lie inside one string token.
- **in `gate/nets.json`:** `{file: "gate/nets.json", net, field, index, context}` — `net` the net's id, `field` one of `find`, `replace`, `patch`, `guards`, `test`, `subtest`, `py`, `file`, `pkg`, `index` the 0-based whole-word occurrence of the old spelling in that field's value (counted on the before side), `context` a short snippet around it for the reviewers (not matched). No line, no whole-token text (a net value is not a token). **`kept` and `edits` may name the same net value** (G5-43's `start`): the `edits` change the occurrences they list; the `kept` entries assert that each other listed occurrence is unchanged; an occurrence of the old spelling in a reached net value that is neither edited nor kept is a leftover (§2.10).
- **Refused (NR-3, the owner's strict rule):** a `kept` string in **any module that performs a non-literal attribute lookup** — `getattr`/`setattr`/`hasattr`/`delattr`, `mock.patch.object`, `patch.multiple` with `**`, `operator.attrgetter`/`methodcaller`, with a name that is not a string literal — whatever the name's source (a kept `NAME = "restart"` passed on as `patch.object(gitnexus_reindex, NAME, create=True)` is the shape): `kept[<i>]: <file> performs a non-literal lookup at <file:line>; a kept string there could name the renamed object`. And still, as v2: a kept string written inside such a call refuses. Six modules perform one today (`gate/baseline/tests/test_regen.py`, `gate/bench/compare.py`, `gate/bench/mutate.py`, `gate/runner/teeth.py`, `gate/runner/tests/test_aging.py`, `gate/runner/tests/test_timing.py`); the writers' `kept` entries hit three rows (§v3 numbers).

**Other-language files.** A source file of the other language changed under a map (a Go map changing `gate/proofs/drivers/test_api_planted.py:21`) is checked by rule T (§2.9): its bytes after equal its bytes before with its `literals` entries applied, each located by bytes and `line`, each passing the token rule on the text between its quotes; no tokenizer of the other language.

### 2.9 Every other changed file

Each path git diff names (renames off; both sides' paths) is examined by exactly one rule, chosen by path:

| Path | Rule |
|---|---|
| `*.go` in the main module | §2.3–§2.8 |
| `*.go` under `gate/proofs/` (second module) | rule T (no Go rename reaches it today, plan §0 item 4) |
| a Python-owned golden or testdata file | exit 2: `<file> is Python-owned; no Python test regenerates a file` (open point 4) |
| `gate/nets.json` | rule N |
| `gate/law.json`, `gate/registry.json`, `tools/importcheck/rules.json` | rule J |
| `api/exports.golden` | rule G |
| a `text` entry's file | rule R |
| `*.md` | allowed; listed in the output as `read by the reviewers: <path>` |
| `docs/sprints/s1-1c-12-renames/<this map>` | the map itself: added in this commit, nothing else |
| any other path (`.py` and any other source of the other language, YAML, Makefile, other JSON, testdata, `.txt`) | rule T |
| an added or deleted path not paired by `files` or `packages` (the map excepted) | exit 2: `<path> is added or deleted and no files or packages entry pairs it` |

**The path forms P.** The only automatic substitution in other files, and only on whole path-shaped string values: for each `files` entry, a value equal to `from` or starting with `from` followed by `/`, `:` or `#`; for a `.py` file also its dotted module (`gate.bench.gorun`) as a whole value or a prefix followed by `.`; for each `packages` entry, a value equal to `from`, `./from`, `<module>/from`, or starting with one of these followed by `/`. A value that merely contains the old path inside prose is not substituted. Identifier spellings are **never** substituted automatically (the table writers measured whole-word substitution rewriting prose and other objects: `add`, `at`, `item`, `send`, `bad`, `code`, `name`, `pos`, `value`, `as`, `find`, `step`; g2-120's guards "admStream 0"; `covered` in G2-20's guards, in an `Outcome` field `covered=0` inside a patch and in retired reasons; `generated` in G2-38's `"generated"`; `row` in 7 `"file": "row.go"` values; G5-1's split `what`). Each identifier edit is an `edits` entry under the token rule (§2.8). **An `edits` entry whose change the path forms already make is refused** (DQ-7): `edits[<i>]: the path forms already make this change`.

- **Rule J (`gate/law.json`, `gate/registry.json`, `tools/importcheck/rules.json`).** Both sides parse as JSON (duplicate keys refused). The after value must equal the before value with P applied to path-shaped string values and to `rules.json`'s path-shaped object keys, then the file's `edits` applied (each `from` found exactly once in the value at its `pointer`, or on its `line` within it, each passing the token rule). Numbers, booleans, nulls, array order and key sets equal. A difference → exit 1: `<file>: <JSON pointer>: <before> → <after>, want <projected>`; an edit not found → exit 2: `edits[<i>]: "<from>" not found in <file> <pointer>`; an edit failing the token rule → exit 2.
- **Rule N (`gate/nets.json`).** Entry by entry in file order (the same ids, the same order); `retired` exactly equal. Per net: `id`, `from`, `timeout`, `expect`, `test`, `subtest`, `py` exactly equal (they name the plant, its limits and tests; S1.1c-12 renames no test, re-cut decision 7); `file` and `pkg` take P and then their `edits`; `find`, `replace`, `patch` and `guards` take P (a patch's `--- a/` and `+++ b/` paths) and then their `edits`, each under the token rule (**DA-7: `guards` goes through `edits`; no net is ever exempt**; a guards sentence that is history and names no live object is simply not edited); `"reanchored": true` may be added, and must be added when any mutation field changed; a hunk header `@@ -a,b +c,d @@` may differ in `a` and `c`, and in `b` and `d` exactly as the source diff changes the line count of the hunk's old block (DA-9). Three ties hold every re-anchor to the rename:
  1. **The anchor is the renamed source.** For a net whose `find` (or a hunk's old block) changed, the before text occurs exactly once in its file at the before side, the after text exactly once in its (possibly moved) file at the after side, starting on the line the source diff maps the before occurrence to.
  2. **The mutant is the renamed mutant (DQ-10).** The core builds the before mutant (the before net's mutation applied to the before source file, as `gate/bench/mutate.py`'s `parse_patch`/find-replace does) and the after mutant (the after net's mutation applied to the after source), then runs the rename compare (§2.3) on the two mutated packages with the same map: they must be equal. So a `replace` or a `+` line that renames by spelling onto the wrong object (G5-1: the parameter `what` turned into `ownerLabel`) differs by object key → exit 1: `net <id>: the after mutant is not the before mutant renamed (<differing key>)`. A mutant that does not type-check on either side is compared syntactically under the same keys where it resolves, and refused where it does not (`net <id>: the mutant does not type-check at <side>; prove it by nets-anchors and list it for the reviewers` — exit 2, the net then needs its own coordinator commit). For a Python file's net, `renamecheck.py` does the same with its own core.
  3. **Every change is listed.** A net changed without its `edits` → exit 1 naming the net and field; an `edits` entry for a net or field that did not change → exit 2 (`edits[<i>]: listed but <net>.<field> is unchanged`).
- **Rule G (`api/exports.golden`) — projected per object (DQ-6 = DA-15, open point 5).** The golden is a list of **entries** (`tools/apipartition/main.go:7`: "one entry per exported declaration, sorted: `<package> <ident> <kind> <signature>`", a multi-line signature continuing on following lines). Two checks. (1) **Regenerated:** in the after worktree, `go run ./tools/apipartition --write <tmp golden> <the apidiff row's package dirs, from gate/registry.json>` writes a file byte-equal to the committed golden (else exit 2: `api/exports.golden is not what apipartition --write writes`); this alone proves the order is apipartition's. (2) **Projected by object:** the core knows, from the before side's type check, the declaration of every golden entry (package name + ident → object). The projection of the before golden: (a) the entry whose declaration is a mapped object gets its `<ident>` (and the declared name inside `<signature>`) renamed; (b) in every entry's `<signature>`, only the identifiers whose type-checked object is mapped or linked are renamed — a parameter or receiver local only inside the entry of the function that declares it (G6-2's receiver `h → in` at golden :57-58), a type name wherever the signature references that type object; same-spelled other objects are untouched (G6-40: 17 entries spell `String`, `Int`, `Float`, `Bool`, `Timestamp`, `Duration` or `Object` as other objects — the `reader.*` methods :106-114, `RowReader` :148-154, `TickEvery time.Duration` :18, the `Timestamp int64` fields :143 and :190); (c) an entry whose ident becomes unexported (an `unexport` entry) is dropped; (d) a `packages` move changes no entry (the column is the package name). The projected entries and the after entries are compared as **sorted multisets** (no sort key is re-implemented; check (1) fixes the order); a difference → exit 1 naming each entry missing or extra. The signature tokens are matched by re-type-checking nothing: each entry's signature is the printed declaration, so the core prints the before declaration with its idents rewritten (the canonical rewrite of §2.4 item 4, printed with `go/printer` in apipartition's form) — TG pins the printing form against apipartition in its first test.
- **Rule R (`text`).** The adapter runs, in the after side's throwaway worktree, `go test -run '^<test>$' <flag> ./<the file's package dir>` (the dir is the nearest parent holding Go files), then requires `git status --porcelain` to show no change: the committed after file is exactly what its test regenerates. A failure → exit 2: `text[<i>]: <file> is not what <test> <flag> writes`. A changed golden or testdata file not in `text` → exit 2: `<file> changed and is not in text (a golden is regenerated only with its test named)`.
- **Rule T (text).** The after bytes must equal the before bytes with the file's `literals` entries applied, each located by its `line` or found exactly once; no other change → exit 1 naming the first differing line. A file changed under rule T with no `literals` entry → exit 2: `<path> changed and is neither compared nor listed`.

### 2.10 The leftover scan (P6) — by object, not by spelling

Run at the after side. Spelling alone cannot work: the whole-tree noise (§0: `name` 762 files, `id` 476, `check` 571; T3/T4: `name` 759, `row` 596, `id` across 8 modules); a module/function stutter keeps the old spelling as the module's own name in every import and in law and registry paths (G5-46 `anchors.anchors`, G5-47 `git.git`, G5-86 `stress.stress`, `summarize.summarize`); a kept parameter can share a renamed function's spelling in the same file (G5-33's `unmeasured=`). So the needles are the object's own spellings, searched where the object can be named. (This narrows plan S1's "an old name still spelled anywhere in the tracked tree" and decision 3's "a scan for old names left in any tracked file": DA-4(b) — the coordinator adds the departures row and asks the owner, with these numbers.)

| Needle | Searched in | For |
|---|---|---|
| **Qualified spellings**: Go `<pkgname>.<Name>`, `<Type>.<Member>`, `<pkgname>.<Type>.<Member>`, `(*<Type>).<M>`, **and the receiver forms `*<Type>) <M>(` and `<Type>) <M>(`** (DA-6: Go source spelled in a driver, `func (a *AppHandle) Start(` at `gate/proofs/drivers/test_api_planted.py:21`); Python `<module>.<name>` under every alias the module is imported as, the dotted path `gate.x.m.name`, `<Class>.<member>`; a moved file's old path; a moved package's old path forms | every tracked text file | every mapped object |
| **The bare old spelling inside string tokens and identifiers** (Go STRING tokens; Python string constants, f-string constant parts, bytes; JSON string values; never comments — comments are P5's, reviewed) | **the fixed set, scoped by object (v3)**: (i) every net whose mutation names a path (`gate/bench/nets.py`'s `_paths`: its `file`, or each `+++ b/` path of its `patch`) in the declaring package's directory — or, for Python, the declaring module's file — or whose `pkg` (Go) or test module (`py`) lies there, **and (v4) every net any of whose `_paths` files holds a reference to the object at the before side** (a net planting into an importer's file can spell an exported member bare, `x.Pending`); (ii) every file under `gate/proofs/drivers/**` that spells, as a string, a path in that directory (or the module's file) or the package's import path — a planting driver must name the file it plants into; **plus** the files that hold a reference to the object at the before side (type-checked for Go; import-resolved for Python), the declaring package's or module's files, and the map's `scan` paths (DQ-8) | every mapped object; a `#local`: the enclosing declaration only (plus the fixed set) |
| **The bare old spelling, whole word, anywhere** | every tracked text file, Markdown included (open point 8) | only a **distinctive** old name |

*(Annotated 2026-11-30, W1, the coordinator's reading for both proofs: in a non-Go text file the qualified needles and the distinctive spellings search the whole text, `#` comments included; only the bare string needle stays outside comments; Go comments in `.go` files are never scanned (§2.7). Recorded in the sprint record.)*

**Why the scoped fixed set still catches `gate/proofs/drivers/test_api_planted.py`'s `func (a *AppHandle) Start(` (DA-6):** twice over. The receiver-form needle `*AppHandle) Start(` is qualified and searched repo-wide, so the stale signature string is a hit whatever the scope. And the driver is in the root package's fixed set by (ii): it spells `APPHANDLE = "apphandle.go"` (a path in the root package's directory) and `PACKAGES = (".", "./io", "./io/inmemory")` (`:18-21`). **The scope is sound** because a string in a net or a driver can affect the renamed object only by being planted into, or matched against, source that spells it: a net plants only into the paths `_paths` names, and v4's (i) takes every net whose paths include the declaring package or any file that references the object; a driver plants or matches only into files it names. **Measured cost it removes** (the table writers' pass-2): the unscoped v2 set gave T2b 750 `kept` entries, T1 about 3,700 hits (G5-126's `c` alone 1,730), T4 805 (G5-40's `c`/`d` in 552 net values).

**Distinctive, decided mechanically:** an old spelling is distinctive when, at the before side, every identifier token of that spelling in every tracked Go and Python file resolves to the mapped object (or to an object linked to it) — no other declaration in either language, no field, method, local, parameter, import alias or keyword argument shares it. The proof prints `distinctive: <spelling>` or `scoped: <spelling> (<n> other declarations)` for each entry.

**A hit** is refused (exit 2: `leftover <path>:<line>: "<old>" (<qualified|string|distinctive>)`) unless the occurrence is a `kept` entry (§2.8) or the file is `checked` (documents only, §1.3 rule 11; printed as `checked …`). Comments are not searched by the string needle; Markdown takes the qualified and distinctive needles. **Measured in TG's and TP's first commits (open point 1):** the hits of this scan on G5-7, G5-27, G5-41 and G6-18 at today's tree, by needle; each hit is fixed, `kept`, or (documents only) `checked`; the counts go to the record for G1; no split ceiling. **`tools/importcheck/rules.json` fences:** for an exported object of package P, if a fence for an importer of P lists a prefix that the old or the new spelling starts with, and the other does not → exit 2: `go[<i>]: <old> → <to> crosses the import fence <importer> → <P> prefix "<prefix>"`. **`--job proofs`** runs for every W3 commit and for any W2 commit whose scan touches `gate/proofs/drivers/**` (DA-6; the plan check's §7 changes with it — the coordinator).

### 2.11 Reflective consumers (P7)

| Consumer | Reaches | Rule | Exit |
|---|---|---|---|
| `internal/model`'s canonical encoder (`canonical.go:34-70`, `reflect`) | field names of every type reachable from `model.App` through fields, slices, pointers and maps → bytes | a field rename on a reachable type: refused | 2 |
| `internal/validate`'s `copyValue` (`validate.go:148-154`) | fields by position | allowed | — |
| participle (`internal/parser` grammar types) | type names → user errors through `productionWords` (`errors.go:92`, `rulewords.go:92-98`) and `expects("<Type>")` literals; field names read, never printed; `Pos`, `EndPos`, `Tokens` filled by name | a grammar type rename needs a `literals` entry whose `from` is `"<Old>"` in `internal/parser/rulewords.go` and every `expects("<Old>")` literal; missing → a difference (exit 1: `participle type <Old> renamed; productionWords key "<Old>" unchanged`). A field rename: allowed, except onto or off `Pos`, `EndPos`, `Tokens` | 1 / 2 |
| `encoding/json`, `encoding/json/v2`, `encoding/xml`, `encoding/gob` — **the strict rule (v4, NR2-1)**; production units importing one today: `internal/model` (`canonical.go`), `internal/validate` (`expects.go`), `tools/archcheck` (`main.go`; json and json/v2), `tools/shape` (`main.go`) | exported field names → keys (an embedded struct field is flattened; an embedded interface field is keyed by its type name — proven by `w0/jsonspike/main.go`, go1.27.4) | **No flow is modelled.** In every **production** unit (its non-`_test.go` files) that imports one of these encodings, renaming an **exported field with no explicit name tag for that encoding** (`json:"name"`, `xml:"name"`; gob has no tags, so every exported field) is refused when the unit references the field's struct type **at all** — in any expression, declaration or signature, directly or as the element of a pointer, slice, array, map or channel, or as another referenced struct's field type (closed transitively): `go[<i>]: <key> is an untagged field of <T>, which <unit> (imports <encoding>) references; a rename can change encoded keys`. This replaces v3's json-reach closure, which missed values stored through standard-library containers (`atomic.Value.Store`, `context.WithValue`, `sync.Map.Store`, `sync.Pool.Put`, `heap.Push`, NR2-1, run by the re-check). **Test units are exempt:** an encoding effect visible only to a test is loud at T2 (a compared key fails the test), not silent; a golden a test regenerates is already governed by `text` (rule R). A tagged field (`json:"x"` naming it): allowed. Measured refusals on today's tree: §v4 | 2 |
| `fmt` with `%+v`, `%#v`, `%T` (constant format strings) | field names (`%+v`, `%#v`), type names (`%T`, `%#v`) | a rename of a field or type whose value reaches such a verb in a module unit: refused; a non-constant format with an argument of the type: refused. *(Annotated 2026-11-30, W1, the coordinator's reading, recorded in the sprint record: an argument whose static type is a non-empty interface reaches every module type (any unit) that implements it, and their fields transitively; the empty interface reaches the printing unit's referenced types; `%T` names exactly what fmt prints — a named type's name, a struct literal's field names.)* **Exempt (v3): an argument to a testing failure or log method** — `Errorf`, `Fatalf`, `Logf`, `Error`, `Fatal`, `Log`, `Skipf`, `Skip` whose callee resolves statically (`types.Info.Selections`) to a method of `*testing.T`, `*testing.B`, `*testing.F` or `testing.TB`: the name reaches only a failing test's message, as the reflect-in-test row already allows. A `fmt.Sprintf` in a test helper whose string is later passed to such a method is **not** exempt (the flow is not followed) | 2 |
| any other `reflect`, `encoding/gob`, `encoding/xml`, `text/template`, `html/template` import in a **non-test** file of a unit that refers to the renamed object (the table above names every such file today: `internal/model/canonical.go`, `internal/validate/validate.go`, `internal/validate/expects.go`, `tools/archcheck/main.go`, `tools/shape/main.go`) | unknown | refused (a reflective consumer added later is caught here) | 2 |
| `reflect` in a test file (today `nomodel_test.go` in the root package, `fcWalk` at `:14`; and `reflect.DeepEqual` users) | values, and names that reach only failure text (`t.Errorf`, `t.Fatalf`) | allowed by consumer: refused only when the test compares a reflected name (`reflect.Type.Name()`, `StructField.Name`, `Method(i).Name`) with a string, a `switch` case or a map key that spells an old name — then that literal is a `literals` entry, else exit 1 (the compare differs) or exit 2 (leftover). Such names in failure text change only the message of a failing test | 0 / 1 / 2 |

Message: `go[<i>]: <key> is read by name by <consumer> (<file:line>)`.

### 2.12 The refusals (exit 2) — complete list and texts

All lines start `astequal: `; every refusal is printed (not only the first), then `astequal: refused` and exit 2.

1. Map errors (§1.3): `map <path>: <message>`.
2. `go[<i>]: <pkg> has no object <object>` · `go[<i>]: <object> names <n> objects; add @1 … @<n>`.
3. `go[<i>]: "<to>" is predeclared` (`types.Universe.Lookup`).
4. The new-name refusal by scope (§2.4a): `go[<i>]: "<N>" is declared at <file:line> in the same scope as | in a scope inside | in a scope enclosing <key>`; `go[<i>]: <Type>.<N> already exists (<file:line>)`; `go[<i>]: <Embedder>.<N> at <file:line> would hide the promoted <key>`.
5. P2 edge (§2.5), a missing linked entry (§2.5 step 4), interface satisfaction (§2.4a rule 6), an `Example` function (§2.4a rule 7), P7 (§2.11), the fence (§2.10).
6. `go[<i>]: <key> is a label` · `go[<i>]: <key> is a generic type or function, or a member of one` (any object with type parameters, or a method of a generic type; none in module packages today) · `go[<i>]: <key> is a type alias`.
7. `files[<i>]: <dir> has init functions` · `files[<i>]: renaming <from> reorders package initialisation (<key> now before <key>)` (`types.Info.InitOrder` compared by key between the sides) · `files[<i>]: a //go:embed or //go:generate line names <base>`.
8. `packages[<i>]: <to> already exists at <before-rev>`; an importer left on the old path fails the after side's `go list` → line 10.
9. `literals[<i>]: …` and the token rule (§2.8); `kept[<i>]: …` (§2.8); `edits[<i>]: …` incl. `the path forms already make this change` (§2.9 rules J, N); `net <id>: the mutant does not type-check …` (§2.9 rule N); `text[<i>]: …` (§2.9); `<path> changed and is neither compared nor listed`; `<path> is added or deleted and no files or packages entry pairs it`; leftover hits (§2.10).
10. Broken: `go list at <rev>: <stderr>`, `type-check <variant> at <rev>: <error>`, `git …: …`, `the map renames Go objects but no .go file differs between <before> and <after>; nothing was compared`, `the map is not in the commit` (the map file must be added at the after side).

**Exit 1**: one line per difference: `astequal: <key> differs`, then the identifier lines `astequal: <file:line:col>: <spelling> resolves to <after key>, before <before key under the map>` (capture shows here), and the J/N/G/T lines. **Exit 0**: `astequal: <files> files, <decls> declarations, <idents> identifiers equal; <renamed> objects renamed (<linked> linked)`, with the `linked`, `checked` and `read by the reviewers` lines before it.

### 2.13 The adapter (`typed.go`)

1. `git rev-parse --verify <rev>^{commit}` for each side; the map is read from the after side (`git show <after>:<map>` or the work tree).
2. Each revision side is materialised in a throwaway worktree (`git worktree add --detach <tmp>/wt <rev>`, removed with `git worktree remove --force` and the temp dir in a `defer`, as `gate/bench/mutate.py`'s `Worktrees` does; the after side of a work-tree run is the work tree itself).
3. In each: `go list -export -deps -test -json ./...` (the scratch programs' command; `-export` builds export data for non-module packages). Module units are the entries whose `ImportPath` starts with the module path and does not end `.test`, read with `GoFiles` (the scratch programs' filter); external is `importer.ForCompiler(fset, "gc", lookup)` with `lookup` opening `Export` by import path after the unit's `ImportMap`.
4. `changed`: `git diff --name-only --no-renames -z <before> <after>`.
5. `files`: every Go file of every unit, every changed path, every file §2.10 reads (`git ls-files -z` at the after side for the scan set), by `git show` (or the worktree).
6. Rule R's `go test` runs in the after worktree.

## 3. The Python proof — `gate/bench/renamecheck.py`

**The owner's decision (2026-11-29), as given:** "the Python proof is STRICT, NO CARVE-OUTS — Python exception classes (any BaseException subclass) are not renamed this sprint; v2's class-private extension (a) is dropped (an attribute whose spelling another class or object shares is refused, as v1); an attribute rename is refused where any computed attribute access (getattr/setattr/hasattr/delattr, `mock.patch.object`, `patch.multiple`, `operator.attrgetter`/`methodcaller`, with a non-literal name) could reach its class or its hierarchy, checking BOTH the old and the new spelling against any literal prefix/suffix (NR-5); a `kept` string is refused in any module that performs such a non-literal lookup (NR-3); a top-level name of a module is not renamed when a non-literal `patch.object(<module>, <name>)` or getattr on that module exists (T3: gate/runner/tests/test_aging.py `run_row`, :476); lambda parameters are refused. Holes close by construction; the cost (refused rows) goes to the owner."

**How the strict rules close v2's open Python holes:** NR-4 (an instance of a class-private attribute's class escaping unbound) is **mooted**: extension (a) is gone, so a shared spelling always refuses. NR-5 (a rename *onto* a computed pattern) is **closed**: both spellings are tested against every non-literal lookup's literal prefix and suffix (§3.6). NR-6 (thread excepthooks; `raise err`) and DQ-5's remaining printers are **mooted**: no `BaseException` subclass is renamed, so no printer of an exception's class name needs modelling (§3.6). NR-3 is **closed** by refusing `kept` in any module with a non-literal lookup (§2.8).

### 3.1 Command line and shape

`python3.15 -I -B <proof-worktree>/gate/bench/renamecheck.py <map.json> <before-rev> [<after-rev>]`, with the lane repo as the working directory (DA-10). Standard library only; it imports nothing from `gate` (a leaf, like `gate/runner/testnames.py`). *(Annotated 2026-12-01, PR 1's review WA-3 and [the owner's decision](decisions.md#owner-decisions-2026-12-01--s11c-12s-pr-1-review) answer 2: as built the proof is layered, and every `gate.bench` import runs one way. `rename_map` is the leaf (the map and its JSON reading; it imports nothing from `gate`); `rename_scopes` holds the index and name resolution and imports `rename_map` alone; the rule modules (`rename_*.py`) sit in layers above them and never import `renamecheck` (`rename_repo` holds the proof's view of the repo and imports `rename_scopes` alone: `Repo`, `Site` and their helpers, which `rename_escapes` and `rename_members` read, and `RepoClasses` with the receiver walk, which `rename_printed` and `rename_lookups` read; `rename_editscope` holds `scan_refusals` above `rename_scan`); `renamecheck` is the orchestrator (`compare`, the canonical forms, the CLI) and imports them at its top. Rule N's tie-2 compare is passed in as a callable (`renamecheck.compare_mutant_sides`, through `rename_others` and `rename_nets.PythonCompare`); `renamecheck`'s script-run `renamecheck as package_copy` import is its one self-import. A test builds the import graph from each module's AST and pins it acyclic (`ImportGraphTest`); another imports each module first in a fresh interpreter (`FreshImportTest`). Every import stays inside the pinned tree, so the pinned-tree rule holds.)* **The pinned build** is the proof worktree at PR 1's tip (the same worktree as the Go proof's binary); every lane report records `git -C <proof-worktree> rev-parse HEAD` beside each result. `testlist.py` and `renameledger.py` run the same way (`<proof-worktree>/gate/bench/<tool>.py`), so their `gate` imports (`sys.path.insert(0, <root from __file__>)`, `gate/bench/mutate.py:96`) resolve to the pinned tree, never to a lane's renamed `mutate.py`. Exit codes and line formats as §2.12 with the prefix `renamecheck: `. The pure core:

```python
@dataclasses.dataclass(frozen=True)
class Verdict:
    refused: tuple[str, ...]
    differ: tuple[str, ...]
    linked: tuple[str, ...]
    checked: tuple[str, ...]
    modules: int
    statements: int
    renamed: int

def load_map(name: str, data: bytes) -> RenameMap: ...   # §1.3; raises MapError(message)
def compare(before: dict[str, str], after: dict[str, str], rmap: RenameMap, changed: frozenset[str]) -> Verdict: ...
```

`before`/`after`: repo-relative path → text for every tracked `.py` file plus every changed file and every file the scan reads. The adapter is `git show`, `git ls-files -z`, `git diff --name-only --no-renames -z`; no worktree (Python needs no build).

### 3.2 Canonical form (K3)

Per module: `ast.parse`; docstrings removed (the first statement of a module, class or function body when it is an `Expr` of a `str` `Constant`); every binding and reference rewritten to its symbolic key (§3.3; the before side under the map); `ast.dump(tree, include_attributes=False)`. Modules are compared whole and in statement order (Python module and class bodies execute in order, so no reordering is a rename); a difference names the module and the first differing top-level statement (`def`/`class` name, or `statement <k>`). Comments are not in the tree. A `files` (K4p) entry compares the before module under its after path.

### 3.3 Scopes and keys

`symtable.symtable(source, path, "exec")` (standard library) classifies every name per scope (local, parameter, global, nonlocal, free, imported) — Python's own rules: class scopes do not enclose their methods, and **under Python 3.15 (PEP 709, since 3.12) list, set and dict comprehensions are inlined into the enclosing function's scope**, while generator expressions and lambdas are child scopes. Keys: `<module>:<name>` (module level), `<module>:<Class>.<member>`, `<module>:<scope path>#<local>@<k>` — `k` counts the **binding scopes** of that spelling among the function's own scope (comprehension targets included, since they share it) and its generator-expression and lambda child scopes, in source order. So G5-7's `id` in the list comprehensions at `gate/runner/knownissues.py:184-185` is the function's own local (one object each per function, not a child scope); the generator at `gate/runner/sprintid.py:232` is a child scope (`@2` when the function also binds `id`); the lambda parameter at `gate/runner/rows/aging.py:88` is a child scope and **refused** (lambda parameters are not renamed, the owner's strict decision). A nested `def` or `class` is a path element of its own; the map may drop `@k` when the spelling has one binding scope in the function. A name bound by `import`/`from … import` resolves to the imported repo module or object (`from gate.bench import mutate` → `gate.bench.mutate`; `from gate.bench.mutate import tail` → `gate.bench.mutate:tail`); a non-repo import keeps its spelling. **A row that renames its own module** (G5-28, `gate/canary/sort.py` → `triage.py`) writes its `py` entries with the **before-side** module name (`gate.canary.sort`); the `files` entry carries the move.

### 3.4 Attribute access

`X.attr` resolves, in order: (1) X a name bound to a repo module M by an import → `M:attr` (**module-qualified access, resolved through the import**); (2) X a name bound to a repo class C (or `self`/`cls`, the first parameter of a method of C) → `C.attr` through C's repo bases in MRO order, when some class there defines `attr` (a `def`, a class-body assignment or annotation, or `self.attr = …` in a method); (3) anything else: unresolved, `?.attr`. A member rename `C.m` renames every definition of `m` in C and its repo subclasses that override it (printed `linked`), every access that resolves to it, and **every unresolved `?.m`**; it is **refused** (exit 2: `py[<i>]: <key>: the attribute "<m>" is also spelled by <owner>; nothing types it apart`) when the spelling `m` has any other owner: another repo class's member or instance attribute, a repo module-level name ever reached through an unresolved base, or an attribute of a builtin type or of a class in a standard-library module the repo imports (P4's measured set).

**No class-private extension (the owner's strict decision):** v2's extension (a) is dropped. A member whose spelling any other repo class or object, or a builtin or imported-stdlib class, shares is refused, as v1. G5-74's `Checker.why` and `.cache` are refused (`why` is a member of `gate/runner/deps.py`'s `Entry`; `cache` of `gate/proofs/drivers/test_smells_planted.py`'s `SmellsPlanted`). Extension (b) (a receiver annotated with the class) stays out: annotations are not checked at run time and the gate runs no Python type checker.

### 3.5 Dataclass and NamedTuple fields; keywords

A field of a `@dataclass` (any decorator spelled `dataclass` or `dataclasses.dataclass`, called or not) or a `NamedTuple` subclass renames with: every `m=` keyword in a call whose callee resolves to the class; every `m=` keyword in every `dataclasses.replace(…)` and `…._replace(…)` call in the repo (their target class is not bound statically). Refused (exit 2) when another repo dataclass or NamedTuple has a field `m` and a `replace`/`_replace` call carries `m=` (`py[<i>]: <key>: replace(…, <m>=…) at <file:line> cannot be bound to a class`), when a call to an unresolved callee carries `m=` (`cls(…)`, `type(x)(…)`), or when the class reaches `dataclasses.asdict`, `astuple` or `fields` in a module that refers to it (field names become data). A parameter rename `f#p` renames `p=` keywords at every call whose callee resolves to `f`; for a method, at every `?.f(p=…)` call when `f`'s spelling has one owner. **Refused (DA-12)** when `f` (resolved by object: its module's own name, an import of it, or `<module alias>.f`) is referenced anywhere other than as a direct callee — a dispatch table, `functools.partial`, `map(f, …)`, a default argument, `patch.object(module, "f", …)` — or when, for a method, any call with an unresolved callee spelled `.f(…)` passes `p=` or `**`: `py[<i>]: <key>: <f> is used as a value at <file:line>; a keyword call through it cannot be bound`. (Today: G5-77's `d`, a parameter of `_identity`, which `map(_identity, base)` passes as a value at `gate/runner/rows/lawdelta.py:112`.) **Lambda parameters are refused** (the owner's strict decision): `py[<i>]: <key> is a lambda parameter; lambda parameters are not renamed this sprint`.

### 3.6 Printed names, computed names, hooks, CLI, strings

- **Exception classes are not renamed (the owner's strict decision).** A rename of any class that derives from `BaseException` (through repo bases, or from a standard-library exception) is refused: `py[<i>]: <key> is an exception class; exception classes are not renamed this sprint`. So no printer of an exception's name — `type(e).__name__`, `e.__class__.__name__`, `repr`/`!r`/`%r`, `traceback.*`, `logging.exception`, unittest's `_exc_info_to_string`, a formatted container, the default excepthook, a thread's excepthook (`threading.excepthook`, NR-6(a): `gate/runner/scheduler.py:221`, `:274`, `:383` start threads), a re-raise through a variable (NR-6(b)) — needs modelling, and DQ-5 and NR-6 close by construction. Refused today: G5-13 (`Error` ×3), G5-39's `Failure`, G5-50's `Failed`, G5-95's `Redirected`.
- **Printed values (DQ-9), unchanged from v2 for non-exception classes:** a module that formats `type(x).__name__`, `x.__class__.__name__`, `repr(x)`, `str(x)`, `print(x)`, `{x}`, `{x!r}` or `%r`/`%s` of a value `x` whose bound or annotated type can be the class refuses a rename of that class and, for a dataclass or NamedTuple, of its fields, unless the printed text is a `literals` entry.
- **Computed attribute names (the owner's strict rule, NR-5).** A **non-literal lookup** is `getattr`/`setattr`/`hasattr`/`delattr` whose name argument is not a string literal, `mock.patch.object(<target>, <name>)` with a non-literal name, `patch.multiple(<target>, **…)`, and `operator.attrgetter(<name>)`/`methodcaller(<name>)` with a non-literal name. Its literal parts give a pattern: `<expr> + "<suffix>"`, `"<prefix>" + <expr>`, an f-string's leading or trailing constant; none → every spelling. **A member rename `C.m → n` is refused when the old `m` or the new `n` matches the pattern of any non-literal lookup that could reach C or its hierarchy** — a lookup on `self`/`cls` in a method of C, of a repo base of C, or of a repo subclass of C; a lookup on a name bound to C or such a class; an `attrgetter`/`methodcaller` (no receiver) or a lookup on a receiver of unknown type in any module that refers to C or its hierarchy: `py[<i>]: <key> (<m> or <n>) may be reached by a non-literal lookup at <file:line>`. **A top-level name of a module is not renamed** when a non-literal `patch.object(<module>, <name>)` or a non-literal `getattr`/`hasattr`/`setattr`/`delattr` on that module (the receiver bound to it by an import) exists anywhere, with either spelling matching the pattern (T3: `gate/runner/tests/test_aging.py`'s `run_row` at `:476`; `hasattr(regen, name)` at `gate/baseline/tests/test_regen.py:286` refuses G5-10's five names): `py[<i>]: <key> may be looked up on its module at <file:line>`. A lookup on an argparse `Namespace` (`args` from `parse_args()`) reaches only its `dest`s, which a rename never changes.
- **Hooks and dunders.** Renaming a method onto or off a dunder, or a method that overrides a method of a standard-library base in the class's MRO (`setUp`, `tearDown`, `setUpClass`, `run`, `emit`, `handle`, …, found by looking the name up on the stdlib bases), is refused: `py[<i>]: <key> overrides <base>.<m>`.
- **argparse.** An attribute whose spelling is a `dest` (explicit, or derived from the long flag) of an `add_argument` in a module that refers to the owner is refused; a changed flag or `dest` string is refused even if listed: `a CLI change is not a rename`. `vars(args)` keys compared in a test are strings and follow the string rule.
- **Strings.** Every string constant (f-string constant parts included, bytes included) in the compared modules that spells an old name under §2.10's scoping (module-level: in the defining module and every module that refers to it; member: likewise; local: in the function), and every `__all__` entry, `%`/`str.format` field (`"{0.old}"`, `"%(old)s"`), `mock.patch("gate.x.old")` target and JSON key spelling an old name, must be a `literals` entry (changed), a `kept` entry (unchanged on purpose, §2.8), or in a `checked` document; else exit 2.
- **Refused outright:** a star-import, a relative import, or a module `__getattr__` in any module that refers to a renamed object (none today); a module rename whose module is named in a law or registry string that neither the path forms nor an `edits` entry covers (rule J; the path forms reach `gate/law.json`'s `code` lists and `gate/registry.json`'s scopes).

### 3.7 K4p: a module rename

A `files` entry `gate/bench/gorun.py` → `gate/bench/proc.py`: every import of the old module, every dotted spelling in strings (under `literals`) and in law files (rule J's dotted and path substitution) changes; the module's classes compare with their context: bases, `setUp`, `tearDown`, `setUpClass`, `tearDownClass`, class-body assignments — all in the class's canonical form, so a method moved into a class with a different `setUp` differs (exit 1). The pytests row's discovery (`gate/runner/rows/pytests.py`) and `gate/registry.json` scopes see the new path; a `tests/test_<old>.py` keeps its name (no test renames this sprint).

### 3.8 Other changed files

Rules J, N, G, R, T of §2.9, the same texts with `renamecheck: `; one shared fixture set `gate/bench/tests/testdata/renamecheck/others/` holds before/after/map triples with the expected verdict line, read by `others_test.go` too (one rule, two implementations, one fixture set — as the map loaders). A `text` entry for a Python-owned file is refused (open point 4: no Python test regenerates a file today; model it when one first does). The mutant-pair tie of rule N (§2.9, DQ-10) runs on `renamecheck.py`'s own core for nets whose files are Python.

### 3.9 P4 — refusals in numbers (re-measured under the owner's strict rules, v3)

See the v3 numbers at the top of this note: **10 of the 87 Python rows with entries have a refused part, 3 refused whole** (G5-10, G5-13, G5-50); v2's 5-row count and v1's 11 and 37 were measured under rules that no longer apply. **How a refused row is done:** split into its provable entries, or rejected in the table with the reason; never forced. The count goes to the owner at G1.


## 4. The test-list comparer — `gate/bench/testlist.py`

`python3.15 -I -B <proof-worktree>/gate/bench/testlist.py <before-rev> <after-rev>`, with the lane repo as the working directory (DA-10: its `mutate.Worktrees` import then resolves to the pinned tree).

- **Core:** `diff(before: Sequence[str], after: Sequence[str]) -> tuple[list[str], list[str]]` — the removed and added ids, sorted; pure.
- **Adapter:** `with mutate.Worktrees() as trees:` (imported from `gate/bench/mutate.py`), `wt = trees.at(rev, ())` per revision. In each: (1) `go test -list '.*' ./...` with the gate's Go environment, and the same with `-C gate/proofs` (the second module): each output line that is not `ok  <pkg> …` / `?  <pkg> …` is a test name of the next `ok` line's package → id `go:<pkg>.<Test>`; (2) the Python listing, run as `python3.15 -I -B -c <program>` with the worktree as the working directory: `git ls-files -z -- gate` → every `test_*.py`, `unittest.defaultTestLoader.loadTestsFromName(<dotted>)`, the suite walked to `TestCase.id()` → `py:<id>`; a module that fails to import is a listing failure.
- **Exit 0** equal lists, printing `testlist: <go> Go and <py> Python tests equal`; **exit 1** one line per id, `testlist: - <id>` / `testlist: + <id>`; **exit 2** a non-zero `go test -list`, an unparsable line, an import error, a git or worktree failure, or an empty list at either side.
- **Wall:** the Python listing, measured once: 0.45 s for 182 modules and 2,470 ids (§0). The Go listing: 10 s cold, 4 s warm per side (plan §0 item 4); worktree paths change per run, so the first run of a session is cold (`mutate.Worktrees` keeps one worktree per revision for the run).
- It proves top-level ids only; subtest names are string literals, which the proofs refuse to change unlisted.

## 5. `gate/bench/renameledger.py` (coordinator) and the sidecar

**The sidecar (DA-5): `docs/sprints/s1-1c-12-renames.json`**, written in W0 from the table and changed in the same commit as every table edit. The ledger reads only it (the Markdown table is for people).

```json
{"schema": 1,
 "rows": [
   {"id": "G5-1", "disposition": "rename", "parts": ["rename"], "wave": "W2", "lane": "L4",
    "entries": [{"lang": "go", "pkg": "github.com/vorsar/cep", "object": "row.what", "to": "ownerLabel"},
                {"lang": "go", "pkg": "github.com/vorsar/cep", "object": "row.put#what", "to": "setter"}],
    "files": [], "packages": [], "scan": ["gate/nets.json"],
    "edits": [{"file": "gate/nets.json", "net": "<id>", "field": "find", "from": "w.what", "to": "w.ownerLabel"}],
    "forward": null, "reason": null},
   {"id": "G5-141", "disposition": "gone", "parts": [], "wave": null, "lane": null, "entries": [], "files": [],
    "packages": [], "scan": [], "edits": [], "forward": null, "reason": "gone at HEAD (internal/runtime/drain.go)"}
 ]}
```

`disposition` ∈ {rename, split, file, package, unexport, rejected, forwarded, gone}; `parts` lists the row's parts, each ∈ {rename, split, file, package, unexport, forwarded, rejected} (a row "rename + forward" is `disposition: split`, `parts: ["rename", "forwarded"]`); `forward` names the destination sprint of a forwarded part (S1.1c-13, S1.1c-15); `reason` is required for rejected, gone and every forwarded part; `wave` ∈ {W1, W2, W3, null}; `lane` ∈ {TG, TP, L1..L6, X, null}; `entries` (with `lang` ∈ {go, py} and `pkg` or `module`), `files`, `packages`, `scan`, `edits` use the map's forms (§1.2); every linked object is an entry (§2.5 step 4). **v3:** each record also carries `checked` (documents only, as the map's) and `kept` (the map's v3 forms); a `packages` pair is written with repo-relative directories (`{"from": "io", "to": "cepio"}`) and the ledger derives every sub-package move from the prefix (`io/inmemory` → `cepio/inmemory`); **path forms anchor to `github.com/vorsar/cep/io` and repo-relative `io/…`, never to the standard library's `"io"`** (an import spec `"io"` or a value `"io"` that is not path-shaped under §2.9's P is never substituted). A `packages` pair also counts as a token-rule pair (its path elements).

`python3.15 -I -B <proof-worktree>/gate/bench/renameledger.py <base> <head> --through <W1|W2|W3>`. Pure core over the sidecar, the table's ids and new names, the maps and the two goldens; adapter `git show`/`git log`. Exit 0 all hold; 1 a finding, one line each; 2 an unreadable sidecar, table, map or git failure. **Seven checks:**

1. **Ids.** The sidecar has exactly one record per id G5-1..G5-189 and G6-1..G6-41 (230), each `disposition` in the closed set, `parts` consistent with it, `reason`/`forward` present where required → `id <id> missing` / `id <id> doubled` / `id <id>: disposition "<d>" unknown` / `id <id>: rejected without a reason` / `id <id>: forwarded part without a destination`.
2. **Sidecar against the table.** The Markdown table lists the same ids **with the same disposition** (the table's Disposition cell, read through a fixed mapping of its words to the closed set, must equal the sidecar's `disposition` and `parts`: a sidecar `rename` on a row the table rejects is a finding — DA-5's gap), and every new name the sidecar's `entries` give appears in that row's Old → new cell, and no backticked new name in the cell is missing from the entries → `table <id>: disposition <t> but the sidecar says <s>` / `table <id>: <name> not in the sidecar` / `sidecar <id>: <to> not in the table`.
3. **Maps against the sidecar.** The union of every committed map's `go`, `py`, `files`, `packages` and `edits` in `<base>..<head>` equals the sidecar's for the rows whose wave ≤ `--through` → `map <file>: <entry> is not in the sidecar` / `sidecar <id>: <entry> has no map`. Each map's `commit` equals its commit's subject → `map <file>: commit "<c>" is not the subject of <sha>`.
4. **The projected golden — per object, with the type check (DQ-6).** The ledger does not project by spelling: it runs the Go proof's projection (§2.9 rule G check 2) through the pinned build, `<proof-bin> -project-golden <sidecar> <base> <head>`, which type-checks `<base>`, applies the sidecar's approved public entries per object (declaring entry's ident; signature identifiers by type-checked object; parameter and receiver locals only inside their own entry; unexports drop entries) and compares the projected and head goldens as sorted multisets; the head golden must also be what `go run ./tools/apipartition --write` writes at `<head>` → `golden: entry missing <e>` / `golden: entry extra <e>` / `golden: not what apipartition --write writes`. (`-project-golden` is a third mode of `tools/astequal`, in `others.go`, sharing rule G's code.)
5. **The import paths.** The public package import paths (`go list ./...` at both revisions, minus `internal/`, `tools/`, `gate/`) differ exactly by the sidecar's approved `packages` → `import path <p> changed and the sidecar does not name it`.
6. **Every commit.** Each commit in `<base>..<head>` either adds exactly one map file (and is proven by it), or is on the closed list of non-rename kinds: **(a) docs only**: every changed path ends `.md`, or is the sidecar beside a table edit; **(b) the marker**: only `gate/current-sprint` and `gate/sprints.json`. **Optional kind (c), only if the owner pulls a message change into this sprint (DA-16; by default every message part is forwarded to S1.1c-15):** "message, with its test": the commit changes exactly one user-visible string in one source file and one test that asserts it, its subject names the sidecar row, and the test failed first at its parent (the record carries the red run). Anything else → `commit <sha> "<subject>": no map and not a docs or marker commit`. The check runs over PR 2's and PR 3's ranges; in PR 1 only the commits carrying a map (G5-181..185) are walked.
7. **Scan paths.** Every map's `scan` equals the union of its rows' `scan` in the sidecar (DQ-8) → `map <file>: scan <p> is not the row's coupling` / `sidecar <id>: coupling <p> missing from the map's scan`.

## 6. Every §6 case as a named test, in the order to write them

Go tests are in `tools/astequal/` and use in-memory `side`s (a helper `module(t, pairs...)` builds units from path/source pairs with `go list`'s variant naming, the external importer `importer.ForCompiler(fset, "source", nil)`), except where marked *adapter* (a temp git repo, as the existing adapter tests do). Each test is written red first.

**Map loaders** (`rmap_test.go` / `gate/bench/tests/test_renamecheck.py`): `TestRenameMapValidFixturesLoad` / `test_valid_map_fixtures_load` (green case) · `TestRenameMapInvalidFixturesRefused` / `test_invalid_map_fixtures_refused` (each fixture's message) · `TestRenameMapCommittedMapsLoad` / `test_committed_maps_load`.

**The Go proof** (exit in brackets):

| § 6 | Test | Input (before → after; map) | Exit |
|---|---|---|---|
| 0 | `TestRenamedConsistentWithBothTestPackagesEqual` | `p.Old` used from `p/a.go`, `p/a_test.go` (package p), `p/b_test.go` (package p_test); all renamed `New`; map `p.Old→New` | 0 |
| 1 | `TestRenamedCaptureRefused` | `F#x→y` where an inner block declares `y` | 2 |
| 2 | `TestRenamedShadowsPackageNameRefused` | local `v→helper` where package-level `helper` is used in that scope | 2 |
| 3 | `TestRenamedMethodNotFunctionEqual` | method `T.run` and func `run`; only `T.run→step` mapped; func unchanged | 0 |
| 4 | `TestRenamedOntoExistingRefused`, `TestRenamedOntoPredeclaredRefused` | `a→b` with `b` declared; `a→len` | 2, 2 |
| 5 | `TestRenamedTwoOntoOneRefused` | map `a→c`, `b→c` (loader) | 2 |
| 6 | `TestRenamedSwapEqual`, `TestRenamedSwapMissedReferenceUnequal` | §2.4's swap; one use missed | 0, 1 |
| 7 | `TestRenamedOldObjectStillPresentUnequal` | `Old→New` mapped; after keeps `Old` beside `New` | 1 |
| 8 | `TestRenamedConcreteMethodMissesModuleInterfaceRefused` | `type Counted interface{ Stats() Stats }` (the real `internal/plan/plan.go:73`), `x.(Counted)` on a module interface operand; `T.Stats→Snapshot` mapped, `Counted.Stats` not in the map | 2 (v2: a linked object missing from the map) |
| 9 | `TestRenamedFlushThroughWriterAssertionRefused` | `Recorder.Flush`; `w.(interface{ Flush() error })` with `w io.Writer`; both renamed | 2 |
| 10 | `TestRenamedOntoStringRefused`, `TestRenamedOffErrorRefused`, `TestRenamedOffUnwrapRefused` | `T.Name→String`; `E.Error→Message`; `E.Unwrap→Cause` | 2 ×3 |
| 11 | `TestRenamedMethodValueAndExpressionEqual`, `TestRenamedEmbeddedInterfaceMethodEqual` | `x.M`, `T.M`, `(*T).M` uses; inner interface embedded in outer | 0, 0 |
| 12 | `TestRenamedEmbeddedTypeWithSelectorsEqual`, `TestRenamedEmbeddedSelectorMissedUnequal` | type `NoTimers` embedded in `state`, `twState`; one `s.NoTimers` missed | 0, 1 |
| 13 | `TestRenamedKeyedLiteralFieldEqual`, `TestRenamedUnkeyedLiteralEqual` | `T{f: 1}`; `T{1}` | 0, 0 |
| 14 | `TestRenamedCanonicalEncoderFieldRefused`, `TestRenamedUntaggedJSONFieldRefused`, `TestRenamedTaggedJSONFieldEqual` | a field reachable from a `reflect` walker named like `canonical.go`; `json.Unmarshal` into an untagged / tagged struct | 2, 2, 0 |
| 15 | `TestRenamedGrammarTypeWithKeyEqual`, `TestRenamedGrammarTypeKeyMissedUnequal` | a participle-shaped grammar type with a `productionWords` map literal and `expects("Old")` | 0, 1 |
| 16 | `TestRenamedUnlistedLiteralUnequal`, `TestRenamedListedLiteralEqual` | a string changed; listed and found once | 1, 0 |
| 17 | `TestRenamedUnflaggedUnexportRefused`, `TestRenamedFlaggedUnexportEqual` | `Anchor→anchor` | 2, 0 |
| 18 | `TestRenamedFileRenamedAndEditedUnequal`, `TestRenamedFileInPackageWithInitRefused` | `files` with a body change; a package with `func init()` | 1, 2 |
| 19 | `TestRenamedPackageMovedEqual` *adapter*, `TestRenamedPackageImporterLeftRefused` *adapter* | `io`→`cepio` with all importers; one left | 0, 2 |
| 20 | `TestRenamedBesideBehaviourChangeUnequal` | rename plus `<`→`<=` | 1 |
| 21 | `TestRenamedIotaSwapUnequal` | `const (A = iota; B)` swapped names | 1 |
| 22 | `TestRenamedLabelRefused`, `TestRenamedGenericRefused`, `TestRenamedEmbedNamesFileRefused` | a mapped label; a generic func; `//go:embed old.txt` with `files` | 2 ×3 |
| 23 | `TestRenamedNetReplaceBeyondSubstitutionUnequal`, `TestRenamedRegistryTimeoutChangedUnequal`, `TestRenamedLawCodeChangedUnequal` | rule N/J over in-memory JSON | 1 ×3 |
| 24 | `TestRenamedGoldenNotInTextRefused` | a `testdata/*.golden` changed, no `text` | 2 |
| 25 | `TestRenamedLeftInDriverStringRefused`, `TestRenamedLeftInDiffStringRefused`, `TestRenamedLeftInCheckedFileEqual` | old name in a `.py` string spelling Go source; in a string of a changed `.go` file; in a `checked` `.md` | 2, 2, 0 |
| 26 | `TestRenamedGainsFencePrefixRefused` | an exported rename into a `rules.json` fence prefix | 2 |
| 27 | `TestRenamedTypeErrorRefused`, `TestRenamedListingFailureRefused` *adapter*, `TestRenamedNothingComparedRefused` *adapter* | a side that does not type-check; a broken `go list`; a range with no Go change | 2 ×3 |
| — | `TestRenamedSiblingScopeOrdinalEqual`, `TestRenamedAmbiguousLocalRefused` | §2.4's sibling scopes; `F#x` without `@` | 0, 2 |
| — | `TestRenamedOntoPackageFunctionRefused` | a local renamed to the package function `skipSpace` (the `internal/event/object.go:114` shape) | 2 |
| — | `TestRenamedOntoTestClosureRefused` | a package-level name renamed to `typeFault`, a closure local in an in-package test function (`value_operands_test.go:83` shape) | 2 |
| — | `TestRenamedOntoInnerBlockLocalRefused` | a parameter renamed to `toks` with an inner `toks, err := …` block (`lexer.go:192` shape) | 2 |
| — | `TestRenamedFieldOntoUnrelatedLocalSpellingEqual`, `TestRenamedLocalOntoOtherFunctionsLocalEqual` | field → `tables` beside a local `tables` in another function; local → `tables` beside another function's `tables` | 0, 0 |
| — | `TestRenamedFieldOntoPromotedNameRefused` | `T.f → g` where a type embedding T declares `g` | 2 |
| — | `TestRenamedChainEqual` | `nullErr → nullFault`, `nullFault → nullFaultX` in one map | 0 |
| — | `TestRenamedRepeatedLiteralByLineEqual`, `TestRenamedRepeatedLiteralWithoutLineRefused`, `TestRenamedLiteralEditLeavesStringRefused` | `"fresh_run"`-shaped repeats with `line`; without; a `to` that closes the string | 0, 2, 2 |
| — | `TestRenamedNetEditListedEqual`, `TestRenamedNetEditUnlistedUnequal`, `TestRenamedNetEditNotARenameRefused`, `TestRenamedNetAnchorNotTiedToSourceUnequal`, `TestRenamedNetGuardsChangedUnequal` | an `edits` entry for a net's `find` on the renamed source line; the change without the entry; an edit that changes a non-identifier run; an after `find` found elsewhere than the mapped line; `guards` rewritten | 0, 1, 2, 1, 1 |
| — | `TestRenamedRegistryEditListedEqual`, `TestRenamedPathFormSubstitutedEqual` | a registry pointer edit; a `files` move reaching a law `code` path | 0, 0 |
| — | `TestRenamedGoldenEntryMovesEqual`, `TestRenamedGoldenNotRegeneratedRefused` *adapter* | a rename that re-sorts two multi-line entries; a golden edited by hand | 0, 2 |
| — | `TestRenamedDistinctiveLeftInDocRefused`, `TestRenamedCommonNameLeftOutsideReachEqual`, `TestRenamedStutterModuleNameKeptEqual` | `defaultFactory` left in a live `.md`; `name` in an unrelated file's string; (Python, mirrored in TP) `anchors.anchors` → `anchors.check`, the module name kept | 2, 0, 0 |
| — | `TestRenamedReflectNameInFailureTextEqual`, `TestRenamedReflectNameComparedRefused` | a test printing `StructField.Name` in `t.Errorf`; a test comparing it with `"Old"` | 0, 2 |
| — | `TestRenamedNetGuardsLeftAloneEqual`, `TestRenamedNetTestFieldChangedUnequal`, `TestRenamedNetRetiredReasonChangedUnequal` | rule N: a net's `find` edited by `edits`, `guards` unchanged; a `test` field changed; a `retired` reason changed | 0, 1, 1 |
| — | `TestRenamedNetReanchoredByEditsEqual`, `TestRenamedNetChangedWithoutReanchoredUnequal`, `TestRenamedGoldenProjectedEqual` | rule N with `edits` and `reanchored`; the same without `reanchored`; rule G | 0, 1, 0 |

**v2 Go tests (each red first; each refusal with its green twin, DQ-11):**

| Finding | Test (refusal) | Exit | Green twin | Exit |
|---|---|---|---|---|
| DQ-1/DA-2 | `TestRenamedNewNameSatisfiesModuleInterfaceRefused` (`T.Name→Label` beside `v.(Labeler)`) · `TestRenamedNewNameLosesModuleInterfaceRefused` · `TestRenamedPromotedMethodSatisfiesInterfaceRefused` (the embedder gains it) | 2 ×3 | `TestRenamedMethodKeepsSatisfactionSetEqual` (the interface renamed with it) | 0 |
| DA-1 | `TestRenamedFieldOntoDeeperPromotedNameRefused` · `TestRenamedCaptureInUnchangedPackageUnequal` (rule 5 switched off in the test to show the compare reaches the untouched importer) | 2, 1 | `TestRenamedFieldNoPromotedCollisionEqual` · `TestRenamedUnchangedImporterComparedEqual` | 0, 0 |
| DA-3 | `TestRenamedListedLiteralNotARenameRefused` · `TestRenamedLiteralEscapeRunRefused` (`"\n"`→`"\fired"`) · `TestRenamedLiteralFormatVerbRunRefused` (`"%d"`→`"%delay"`) · `TestRenamedMessageChangeRefused` (G6-23's shape) | 2 ×4 | `TestRenamedListedLiteralRenameEqual` · `TestRenamedLiteralRewrappedEqual` (DA-9) | 0, 0 |
| DQ-2/DA-8 | `TestRenamedCheckedSourceFileRefused` (loader) · `TestRenamedKeptStringChangedRefused` · `TestRenamedKeptPatchObjectRefused` (a kept `patch.object(module, "old")`) | 2 ×3 | `TestRenamedKeptStringEqual` · `TestRenamedCheckedDocumentEqual` | 0, 0 |
| DQ-6/DA-15 | `TestRenamedGoldenProjectionMissingEntryUnequal` · `TestRenamedGoldenNotRegeneratedRefused` *adapter* | 1, 2 | `TestRenamedGoldenSameSpelledOtherObjectEqual` (G6-40's shape) · `TestRenamedGoldenReceiverRenameEqual` (G6-2's `h → in`) · `TestRenamedGoldenParameterRenameEqual` · `TestRenamedGoldenUnexportDropsEntryEqual` | 0 ×4 |
| DQ-7 | `TestRenamedEditPathFormsAlreadyMakeRefused` | 2 | `TestRenamedPathFormSubstitutedEqual` | 0 |
| DQ-8/DA-6 | `TestRenamedLeftInCouplingFileRefused` (a `scan` path) · `TestRenamedLeftInDriverReceiverFormRefused` (`*AppHandle) Start(` in a driver string) · `TestRenamedLeftInNetsStringRefused` | 2 ×3 | `TestRenamedCouplingFileUpdatedEqual` | 0 |
| DQ-10 | `TestRenamedNetMutantOntoSameSpelledObjectUnequal` (G5-1's `what`) · `TestRenamedNetMutantNotTypeCheckingRefused` | 1, 2 | `TestRenamedNetMutantRenamedEqual` | 0 |
| DA-7 | `TestRenamedNetTextEntryRefused` (loader) · `TestRenamedNetGuardsEditNotARenameRefused` | 2, 2 | `TestRenamedNetGuardsEditEqual` (G5-58's shape) | 0 |
| DA-9 | `TestRenamedNetHunkCountNotFromSourceUnequal` | 1 | `TestRenamedNetRewrappedAnchorEqual` · `TestRenamedNetHunkCountFollowsSourceEqual` | 0, 0 |
| DA-11 | `TestRenamedLocalTypeMemberAmbiguousRefused` | 2 | `TestRenamedLocalTypeMemberEqual` (the `canonical.go:83` shape) | 0 |
| NR2-1 (v4 json rule) | `TestRenamedJSONFieldThroughStdlibContainerRefused` (`atomic.Value.Store` then `json.Marshal(box.Load())`), `TestRenamedJSONFieldInSliceElementRefused` (a `[]T` referenced), `TestRenamedFieldTypeReferencedInJSONUnitRefused` (T referenced, never converted), `TestRenamedJSONFieldThroughAnyRefused` | 2 ×4 | `TestRenamedJSONTaggedFieldEqual`, `TestRenamedJSONOnlyInTestUnitEqual` | 0, 0 |
| DA-21 / OP3 | `TestRenamedConcreteMethodMissesModuleInterfaceRefused` (case 8, now exit 2, `Stats() Stats`) · `TestRenamedLinkedEmbeddedFieldMissingRefused` | 2, 2 | `TestRenamedConcreteMethodWithInterfaceListedEqual` | 0 |
| DQ-16 | `TestRenamedNamedByExampleRefused` | 2 | `TestRenamedNotNamedByExampleEqual` | 0 |
| DQ-11 | `TestRenamedNoSuchObjectRefused` · `TestRenamedTypeAliasRefused` · `TestRenamedFileReordersInitRefused` · `TestRenamedPackageTargetExistsRefused` *adapter* · `TestRenamedMapNotInCommitRefused` *adapter* · `TestRenamedAddedPathUnpairedRefused` · `TestRenamedRuleTUnlistedRefused` · `TestRenamedTextNotRegeneratedRefused` *adapter* · `TestRenamedEditNotFoundRefused` · `TestRenamedEditListedUnchangedRefused` · `TestRenamedFmtPlusVFieldRefused` · `TestRenamedOtherReflectImportRefused` · `TestRenamedGainsOutsideInterfaceRefused` (`T.Foo → Write`) | 2 ×13 | `TestRenamedObjectFoundEqual` · `TestRenamedFileNoInitEqual` · `TestRenamedPackageMovedEqual` *adapter* · `TestRenamedAddedPathPairedEqual` · `TestRenamedRuleTListedEqual` · `TestRenamedTextRegeneratedEqual` *adapter* · `TestRenamedFmtPlusVOtherTypeEqual` · `TestRenamedReflectListedConsumerEqual` · `TestRenamedNoOutsideInterfaceEqual` | 0 ×9 |
| DQ-11 (loader) | every v2 invalid fixture of §1.4, through `TestRenameMapInvalidFixturesRefused` / `test_invalid_map_fixtures_refused` | 2 | every valid fixture, through `…ValidFixturesLoad` | 0 |
| DQ-11 (`others/`) | the shared set `gate/bench/tests/testdata/renamecheck/others/` (read by `others_test.go` and `test_renamecheck.py`), one before/after/map triple per rule with its verdict line: `j-edit-ok` (0), `j-edit-not-found` (2), `j-number-changed` (1), `n-find-edit-ok` (0), `n-guards-edit-ok` (0), `n-unlisted-change` (1), `n-listed-unchanged` (2), `n-reanchored-missing` (1), `n-hunk-count-ok` (0), `n-mutant-wrong-object` (1), `g-same-spelled-ok` (0), `g-extra-entry` (1), `t-literal-ok` (0), `t-unlisted` (2), `edit-path-forms-already` (2) | as named | — | — |

**v3 tests (each red first; each refusal with its green twin).** Go, in `tools/astequal/`:

| Item | Red | Exit | Green twin | Exit |
|---|---|---|---|---|
| NR-1 | `TestRenamedInterfaceMethodOntoUnlinkedTypesMethodRefused` (`Labeler.Label→Name`, `T.Label→Name`, unlinked `U.Name`, `v.(Labeler)`) | 2 | `TestRenamedInterfaceMethodNoOtherSatisfierEqual` | 0 |
| NR-2 | `TestRenamedLiteralArgIndexVerbRunRefused` (`"%[1]d"`→`"%[1]delay"`), `TestRenamedLiteralPrecisionVerbRunRefused` (`"%.*d"`) | 2, 2 | `TestRenamedLiteralRunOutsideDirectiveEqual` | 0 |
| Fixed-set scope | `TestRenamedLeftInNetPlantingDeclaringDirRefused`, `TestRenamedLeftInNetPlantingImporterFileRefused` (v4), `TestRenamedLeftInDriverNamingPackageFileRefused`, `TestRenamedReceiverFormInUnscopedDriverRefused` | 2 ×4 | `TestRenamedLeftInNetOutsideDeclaringDirEqual`, `TestRenamedNetPlantingNonReferencingFileEqual` (v4), `TestRenamedDriverNamingNoPackageFileEqual`, `TestRenamedCommentSpellingIgnoredEqual` | 0 ×4 |
| Test failure text | `TestRenamedFieldPrintedInTestHelperSprintfRefused`, `TestRenamedFieldPrintedInProductionPlusVRefused` | 2, 2 | `TestRenamedFieldPrintedInTestErrorfEqual` | 0 |
| DA-14 (embedded interface) | `TestRenamedEmbeddedInterfaceFieldReachedByJSONRefused` (a type embedding the renamed interface, referenced by a json production unit) | 2 | `TestRenamedJSONOnlyInTestUnitEqual` (above) | 0 |
| `kept` keys | `TestRenamedNetOccurrenceNeitherEditedNorKeptRefused`, `TestRenamedNetKeptIndexChangedUnequal`, `TestRenamedKeptIdenticalTokensWrongIndexRefused` | 2, 1, 2 | `TestRenamedNetKeptByIndexEqual`, `TestRenamedNetKeptAndEditsOnOneValueEqual` (G5-43's `start`), `TestRenamedKeptBeforeLineAfterRewrapEqual` | 0 ×3 |
| `packages` | `TestRenamedStdlibIoImportChangedUnequal` (an `import "io"` touched by a path form) | 1 | `TestRenamedPackagesPairInLiteralEqual` | 0 |
| DQ-6 | `TestProjectGoldenModeMissingEntryUnequal` | 1 | `TestProjectGoldenModeSameSpelledEqual` (G6-40's shape) | 0 |
| loader (v3 fixtures) | `invalid/kept-net-no-index.json` → `kept[0]: missing "index"`; `invalid/kept-net-and-line.json` → `kept[0]: a nets.json kept names net, field and index, not a line` | 2 | `valid/kept-v3.json` (a source `kept` with `index`, a nets `kept` with `context`) | 0 |

Python (`gate/bench/tests/test_renamecheck.py`), the owner's strict rules and NR-2/-3/-5:

| Item | Red | Exit | Green twin | Exit |
|---|---|---|---|---|
| NR-2 | `test_literal_percent_mapping_type_run_is_refused` (`"%(k)s"`→`"%(k)step"`), `test_format_spec_run_is_refused` | 2, 2 | `test_literal_percent_mapping_key_rename_is_equal`, `test_format_field_name_rename_is_equal` | 0, 0 |
| NR-3 | `test_kept_string_reaching_patch_object_through_a_name_is_refused`, `test_kept_string_in_module_with_non_literal_getattr_is_refused` | 2, 2 | `test_kept_string_in_module_without_lookup_is_equal` | 0 |
| NR-4 (mooted) | `test_shared_spelling_attribute_rename_is_refused` (v2's class-private shape) | 2 | `test_unshared_attribute_rename_is_equal` | 0 |
| NR-5 | `test_rename_onto_getattr_pattern_is_refused`, `test_rename_off_getattr_pattern_is_refused`, `test_attrgetter_non_literal_refuses_member_rename`, `test_methodcaller_non_literal_refuses_member_rename` (v4), `test_setattr_non_literal_refuses_member_rename` (v4), `test_delattr_non_literal_refuses_member_rename` (v4), `test_patch_multiple_double_star_refuses_member_rename`, `test_module_name_whose_new_spelling_alone_matches_getattr_pattern_is_refused` (v4) | 2 ×8 | `test_rename_outside_both_patterns_is_equal`, `test_module_name_outside_getattr_pattern_is_equal` (v4) | 0, 0 |
| NR-6, DQ-5 (mooted) | `test_exception_class_rename_is_refused` | 2 | `test_non_exception_class_rename_is_equal` | 0 |
| module lookups | `test_module_name_with_non_literal_patch_object_is_refused`, `test_module_name_with_non_literal_getattr_on_module_is_refused` | 2, 2 | `test_module_name_with_literal_patch_object_listed_is_equal` | 0 |
| lambda, PEP 709 | `test_lambda_parameter_rename_is_refused`, `test_ambiguous_generator_and_function_local_is_refused` | 2, 2 | `test_generator_local_by_ordinal_is_equal`, `test_list_comprehension_local_is_the_functions_local_is_equal` | 0, 0 |
| G5-28 | `test_module_renaming_row_with_after_module_name_is_refused` | 2 | `test_module_renaming_row_uses_before_module_name_is_equal` | 0 |

**Withdrawn from §6 (v4, NR2-2; each tested a rule the owner's strict decision removed, so none is to be written):** `test_class_private_attribute_renamed_despite_shared_spelling_is_equal`, `test_class_private_attribute_used_only_as_self_attr_is_equal`, `test_class_private_attribute_read_through_dict_is_refused`, `test_bound_method_escape_refuses_class_private_rename`, `test_self_formatted_refuses_class_private_rename` (extension (a), DQ-3/DA-13); `test_exception_reaching_traceback_print_is_refused`, `test_exceptions_in_a_formatted_list_are_refused`, `test_exception_reaching_logging_exception_is_refused`, `test_exception_propagating_out_of_main_is_refused`, `test_exception_dunder_class_name_is_refused`, `test_exception_caught_by_name_before_traceback_is_equal` (DQ-5's printers); `test_comprehension_local_by_ordinal_is_equal`, `test_ambiguous_comprehension_local_is_refused` (pre-PEP 709 scopes; replaced by the generator and list-comprehension tests); Go: `TestRenamedJSONFieldNeverConvertedEqual`, `TestRenamedEmbeddedInterfaceFieldNoJSONPathEqual`, `TestRenamedFieldConvertedToAnyForFmtOnlyEqual` (v3's json reach). **Flipped to exit 2:** `test_exception_class_with_printed_text_listed_is_refused`, `test_exception_caught_by_name_before_printing_handler_is_refused`, `test_lambda_parameter_by_ordinal_is_refused`. The coordinator's checks gain `test_table_disposition_differs_from_sidecar_is_named` / `test_table_disposition_matches_sidecar_passes`, `test_projected_golden_missing_entry_is_named` / `test_projected_golden_same_spelled_other_object_passes`, `test_sidecar_checked_not_a_document_is_named` / `test_sidecar_checked_document_passes`, `test_subpackage_move_not_under_prefix_is_named` / `test_subpackage_move_derived_from_prefix_passes`.


**The Python proof** (`gate/bench/tests/test_renamecheck.py`):

| § 6 | Test | Exit |
|---|---|---|
| 0 | `test_module_level_rename_reached_through_imports_with_listed_patch_object_is_equal` | 0 |
| 1 | `test_method_whose_attribute_another_class_spells_is_refused` | 2 |
| 2 | `test_mock_patch_string_left_behind_is_refused` | 2 |
| 3 | `test_getattr_with_old_name_unlisted_is_refused`, `test_attribute_of_a_computed_receiver_is_refused` | 2, 2 |
| 4 | `test_module_rename_with_importers_and_law_lists_is_equal`, `test_module_rename_with_one_unlisted_string_is_refused` | 0, 2 |
| 5 | `test_docstring_only_change_is_ignored` | 0 |
| 6 | `test_added_skip_is_unequal`, `test_changed_class_body_statement_is_unequal` | 1, 1 |
| 7 | `test_keyword_only_parameter_with_one_call_keyword_missed_is_unequal` | 1 |
| 8 | `test_dataclass_field_with_replace_keyword_missed_is_unequal`, `test_dataclass_field_with_unbound_call_target_is_refused` | 1, 2 |
| 9 | `test_exception_class_reaching_type_name_print_is_refused`, `test_exception_class_with_printed_text_listed_is_refused` (v4: flipped; exception classes are not renamed) | 2, 2 |
| 10 | `test_property_with_setter_renamed_is_equal`, `test_property_with_setter_missed_is_unequal` | 0, 1 |
| 11 | `test_class_attribute_shadowed_by_instance_attribute_is_refused` | 2 |
| 12 | `test_name_in_dunder_all_unlisted_is_refused`, `test_name_in_fstring_unlisted_is_refused`, `test_name_in_format_field_unlisted_is_refused`, `test_json_key_equal_to_field_unlisted_is_refused` | 2 ×4 |
| 13 | `test_star_import_is_refused`, `test_relative_import_is_refused`, `test_module_getattr_is_refused` | 2 ×3 |
| 14 | `test_argparse_dest_rename_is_refused`, `test_vars_args_key_compared_in_test_is_refused` | 2, 2 |
| 15 | `test_method_moved_into_class_with_different_setup_is_unequal`, `test_renamed_hook_is_refused` | 1, 2 |
| 16 | `test_capture_is_refused`, `test_shadowing_is_refused`, `test_swap_is_equal`, `test_swap_with_missed_reference_is_unequal`, `test_rename_onto_existing_name_is_refused`, `test_two_onto_one_is_refused`, `test_old_name_still_present_is_unequal`, `test_chain_in_one_map_is_equal` | 2, 2, 0, 1, 2, 2, 1, 0 |
| — | `test_exception_caught_by_name_before_printing_handler_is_refused` (v4: flipped), `test_plain_dataclass_in_printing_module_is_equal`, `test_class_printed_outside_except_binding_is_refused` | 2, 0, 2 |
| — | `test_module_function_beside_computed_args_attribute_is_equal`, `test_member_of_class_reached_by_computed_name_is_refused` | 0, 2 |
| — | `test_escaping_instance_attribute_with_shared_spelling_is_refused` | 2 |
| — | `test_lambda_parameter_by_ordinal_is_refused` (v4: flipped), `test_generator_local_by_ordinal_is_equal`, `test_list_comprehension_local_is_the_functions_local_is_equal`, `test_ambiguous_generator_and_function_local_is_refused` (PEP 709: a list/set/dict comprehension target is the function's own local; a generator expression or lambda is a child scope) | 2, 0, 0, 2 |
| — | `test_repeated_literal_by_line_is_equal`, `test_stutter_module_name_kept_is_equal` | 0, 0 |
| DQ-4 | `test_subclass_method_reached_by_base_getattr_is_refused` · twin `test_subclass_method_outside_getattr_pattern_is_equal` | 2 · 0 |
| DQ-9 | `test_annotated_instance_printed_refuses_class_rename` · twin `test_repr_of_a_string_does_not_refuse_class_rename` | 2 · 0 |
| DA-12 | `test_parameter_of_function_used_as_value_is_refused`, `test_parameter_passed_through_double_star_to_method_is_refused` · twin `test_parameter_of_directly_called_function_is_equal` | 2, 2 · 0 |
| DA-3 (Python twins) | `test_listed_literal_not_a_rename_is_refused`, `test_literal_escape_run_is_refused`, `test_literal_percent_verb_run_is_refused`, `test_format_field_run_is_refused` · twin `test_listed_literal_rename_is_equal` | 2 ×4 · 0 |
| DQ-2 (Python twins) | `test_checked_source_file_is_refused`, `test_kept_patch_object_string_is_refused` · twins `test_kept_string_is_equal`, `test_checked_document_is_equal` | 2, 2 · 0, 0 |
| DQ-10 (Python) | `test_net_mutant_onto_same_spelled_object_is_unequal` · twin `test_net_mutant_renamed_is_equal` | 1 · 0 |
| OP4 | `test_text_entry_for_python_owned_file_is_refused` (loader) | 2 |

**The test-list comparer** (`gate/bench/tests/test_testlist.py`): `test_equal_lists_exit_0` (0) · `test_renamed_test_is_named` (1) · `test_added_test_is_named` (1) · `test_removed_test_is_named` (1) · `test_package_that_does_not_build_exits_2` (2) — the first four on the pure `diff` plus one adapter test on a temp repo; the last on the adapter.

**The coordinator's checks** (`gate/bench/tests/test_renameledger.py`): `test_complete_sidecar_table_and_maps_exit_0` (0) · `test_missing_id_is_named`, `test_doubled_id_is_named`, `test_unknown_disposition_is_named`, `test_rejected_without_reason_is_named`, `test_forwarded_part_without_destination_is_named` (1 ×5) · `test_table_name_not_in_sidecar_is_named`, `test_sidecar_name_not_in_table_is_named` (1, 1) · `test_map_entry_not_in_sidecar_is_named`, `test_sidecar_entry_without_map_is_named`, `test_map_commit_not_the_subject_is_named` (1 ×3) · `test_planted_extra_golden_entry_is_named`, `test_golden_not_regenerated_is_named` (1, 1) · `test_unlisted_import_path_change_is_named` (1) · `test_commit_without_map_outside_closed_list_is_named` (1) · green twins per closed-list kind: `test_docs_only_commit_passes`, `test_marker_commit_passes`, `test_sidecar_with_table_edit_passes` (0 ×3) · `test_map_scan_not_the_rows_coupling_is_named` (1) · twin `test_map_scan_equal_to_coupling_passes` (0).

## 7. What stays out (refused, not modelled), and why

| Out | Why |
|---|---|
| Generic types and functions, their members, instantiated objects | none in module packages today; their method sets and instantiation identity need a model the proof does not need |
| Labels | their own namespace; no finding renames one |
| Type aliases | an alias and its target share the type; G5-64 (delete an alias) is forwarded |
| File renames in a package with `init` functions or reordered initialisation | file order decides `init` order and initialisation order among independent variables |
| `//go:embed`, `//go:generate` naming a renamed file | build-time text, none today |
| Methods a type outside the module can be asked for; run-time-named methods | no static view of every caller (P2) |
| Fields and types a reflective consumer reads by name, outside P7's allow rows | behaviour through names, not syntax |
| A field of a struct type a production json/xml/gob unit references (untagged) | no flow is modelled (stdlib containers carry values to encoders); refused unless tagged (v4) |
| Python (the owner's strict decision): every `BaseException` subclass; lambda parameters; a top-level name looked up non-literally on its module; a `kept` string in a module with a non-literal lookup; an attribute spelled by two owners; a computed attribute name that can reach it; star/relative imports, module `__getattr__`; hooks and dunders; `argparse` flags and `dest`s; dataclass fields passed to `asdict`/`fields` | no types tell them apart, or the name is the interface |
| Subtest renames (K3s) | S1.1c-13 renames tests; a subtest string is a literal, refused unlisted |
| Python goldens regenerated by a test | none listed today (open point 4) |
| Cross-language maps | one language per map (§1.3 rule 6): each proof proves its own syntax; the other language's files change only by `literals` |
| Message changes (G6-6, G6-23) | a reworded user-visible string is not a rename (the token rule refuses it): forwarded to S1.1c-15 by default; if the owner pulls one in, it is its own test-first commit of §5's optional kind (c) (DA-16) |
| Python-owned goldens | refused; modelled when a Python test first regenerates a file |
| Cross-language twins | `gate/differential/shapes.py`'s `operand` mirrors `tools/shape`'s (G5-187): each proof proves its own side; that the two names still match is the table's coupling, two commits (one per language), checked by the reviewers. No rule change |

## Open points

*v4: G6-8's test-fmt scope (open point 1) and the NR-3 reading (open point 3) stay open options for the owner at G1. The strict json rule refuses G5-178's `Lists.Tests` and G6-37's `Entry.Later` although, by reading, neither type reaches an encoder (§v4 numbers); that cost is the rule's, stated for the owner.*

*v1's nine open points stay settled as in v2. v3's unsettled items:*

1. **G6-8 under the test-failure exemption.** 3 of its 25 fmt hits are `fmt.Sprintf` in test helpers (`internal/event/oracle_test.go:369`, `:400`, `:413`) whose strings are reported later; the exemption covers direct arguments only, so G6-8 stays refused. The alternative is to exempt every `fmt` use in a `_test.go` file: a test file never reaches the production binary, and a renamed field name in a string a test compares turns that test red at T2 (loud, not silent). That is a wider exemption than the one asked for; it is the coordinator's call.
2. **`TimerFree` (G6-21) in the root package's and `internal/playback`'s test units** is decided by the json-reach closure of the built rule; not measured here.
3. **The three `kept`-in-a-lookup-module rows (G5-27, G5-48, G5-71)** are refused as the strict rule reads. The `kept` strings in `gate/bench/mutate.py` sit beside a lookup on `args` (an argparse `Namespace`) whose names are `dest`s; the rule as given does not exempt that receiver. If the owner reads "such a non-literal lookup" as one that "could reach the class or its hierarchy" (the attribute rule's own scope), those rows return; as quoted, they do not.
4. **Mutants that do not type-check** (v2's open point 1) and **rule 6's untested pairs** (v2's open point 2) stand.

## Appendix — v2's table of the design reviews' findings (still valid where v3 and v4 do not replace it)

*Both blind reviews (architecture DA-1..23, QA DQ-1..16) and the coordinator's directions on v1's open points. Every fix has its named §6 test, red first, and a green twin where it is a refusal (§6's "v2" tables).*

| Id | Severity | What changed | Where |
|---|---|---|---|
| DQ-1 = DA-2 | blocker | A new method name that makes a type newly satisfy, or stop satisfying, a module interface is refused: satisfaction sets of T, `*T` and every embedder compared before (under the map) and after; exit 2 naming the pair and each site that tests it | §2.4a rule 6; §6 v2 Go |
| DA-1 | blocker | Rule 5 refuses a promoted-name collision at **any** depth; the compare covers every module package that imports (transitively) a package declaring a renamed or linked object | §2.4 item 4, §2.4a rule 5 |
| DA-3 | blocker | The token rule stated in §2.8 and §2.12, on the **decoded** string value; a differing run after `\`, `%` or a %-verb flag/width, or inside a `str.format` field spec, is refused | §2.8, §2.9, §2.12 |
| DQ-2 + DA-8 | blocker / should-fix | A per-occurrence `kept: [{file, line, text}]` key; `checked` limited to documents (`.md`, `docs/sprints/**`, `docs/reviews/**`); a kept string that looks the object up by name (`patch.object`, `getattr`, `hasattr`, `patch("…")`) is still refused | §1.2, §1.3 rule 11, §2.8, §2.10 |
| DQ-3 + DA-13 | blocker | Extension (a): every use of `self` is `self.<attr>` or a direct call of the class's own method; `__dict__`, `vars`, `__slots__`, formatting `self`, `copy`/`pickle`/`asdict`, a bound-method escape all refuse | §3.4 |
| DQ-4 | blocker | A computed name through `self`/`cls` reaches the class, its repo bases and every repo subclass | §3.6 |
| DQ-5 | blocker | Every printer: `type(e).__name__`, `e.__class__.__name__`, `repr`/`!r`/`%r`, `traceback.*`, `logging.exception`, unittest's `_exc_info_to_string`, a formatted container of exceptions, the default excepthook for a class that can propagate out of `main` | §3.6 |
| DQ-6 + DA-15 | blocker / should-fix | The golden projected **per object** (declaring entry's ident; signature identifiers by type-checked object; parameter/receiver locals only in their own entry; unexports drop entries); compared as sorted multisets; check (1) the regenerated file | §2.9 rule G, §5 check 4 |
| DA-4 | blocker | The two narrowings (§2.4a scope rule; §2.10 scan by object) are marked as departures in the text; the departures rows and the owner's question are the coordinator's | §2.4a, §2.10 (text); plan check §1 (coordinator) |
| DA-5 | blocker | The sidecar `docs/sprints/s1-1c-12-renames.json` defined (closed disposition set incl. `gone`, parts, wave, lane, entries, files, packages, scan, edits); the ledger reads only it, plus a check that sidecar and table list the same ids and new names | §5 |
| DQ-7 | should-fix | The §1.2 example fixed (a `find` and a `guards` edit); a new refusal `edits[<i>]: the path forms already make this change` with its fixture and test | §1.2, §2.9, §6 |
| DQ-8 | should-fix | `scan: [path]` in the map, filled from the row's couplings, checked by the ledger against the sidecar (check 7) | §1.2, §2.10, §5 |
| DQ-9 | should-fix | The non-except printer arm limited to values whose bound or annotated type can be the class | §3.6 |
| DQ-10 | should-fix | Each net's mutant pair proven as a rename: both mutations applied to their sides' sources, the core run with the same map, equal required | §2.9 rule N tie 2, §3.8 |
| DQ-11 | should-fix | Every refusal and loader message has a named test with a green twin; the `others/` fixture set's cases listed | §1.4, §6 v2 tables |
| DQ-16 | later | A rename an `Example<Ident>` function names is refused | §2.4a rule 7 |
| DA-6 | should-fix | The string search always covers `gate/proofs/drivers/**` and every string of `gate/nets.json`; the receiver forms `*<Type>) <Method>(` searched as qualified spellings; `--job proofs` for every W3 commit | §2.10 |
| DA-7 | should-fix | Picked: `guards` goes through `edits` under the token rule; no net is ever exempt (`gate/nets.json#…` in `text` refused) | §1.2, §1.3 rule 13, §2.9 rule N |
| DA-9 | should-fix | The text between runs compared ignoring spaces, tabs and line breaks; hunk counts `b`/`d` follow the source diff | §2.8, §2.9 rule N |
| DA-10 | should-fix | Every Python proof runs as `python3.15 -I -B <proof-worktree>/gate/bench/<tool>.py` with the lane repo as cwd; the report records the proof worktree's commit | §3.1, §4, §5 |
| DA-11 | should-fix | Key `<Decl>#<T>@<k>.<f>` and map form `Func#T.f` for a member of a local named type (`internal/model/canonical.go:83`) | §1.2, §2.4 |
| DA-12 | should-fix | A parameter rename is refused when the function is referenced other than as a direct callee, or an unresolved call passes `p=` or `**` | §3.5 |
| DA-14 | should-fix | In a unit importing `encoding/json`, an untagged exported field of a type converted to an interface anywhere in that unit is refused | §2.11 |
| DA-16 | should-fix | Message changes forwarded by default; the closed-list kind "message, with its test" specified as the option if the owner pulls one in | §2.8, §5 check 6, §7 |
| DA-21 | later | Case 8 uses the real `Stats() Stats`; the go-file-moves-dir message reads as a refusal | §1.3 rule 11, §1.4, §2.5, §6 |
| OP1–OP9 | — | Settled as directed (OP6 re-measured below) | Open points |
| DQ-12..15, DA-17..20, DA-22, DA-23 | — | Not this note's (the table, the guide, the plan check): the coordinator | — |

## Annotation, 2026-12-01 — the fix round's rules (W1)

*Annotated, not rewritten: the rules the W1 fix round added to or changed in §2 and §3, after the first break-it (12 escapes), the audit of §6's named tests, the second break-it and a short re-break; each closes the id in its last column, and each has a test that was red first. The code wins where this table and it disagree. The owner's answers are in [decisions.md](decisions.md) under 2026-12-01; the sprint record holds the proofs.*

### The Go proof (tools/astequal -renames)

Read from the code (all files under `tools/astequal/`). Owner links: [break-it fixes](decisions.md#owner-decisions-2026-12-01--s11c-12s-break-it-fixes), [second batch](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-second-batch), [third batch](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-third-batch), [fourth batch](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-fourth-batch), [fifth batch](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-fifth-batch). Every rule below TIGHTENS unless marked; the five tightenings are [owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-break-it-fixes) answer 3, the "close everything" rules [owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-third-batch) answer 1.

#### §2.8 token rule and literals

| # | Kind | Rule | Where | Proving test | Closes |
|---|---|---|---|---|---|
| G-1 | TIGHTENS | An edit with no run where before ≠ after is refused: `renames nothing`. Check order: runs differ in number → renames nothing → text between runs → spacing inside a directive → each run. | tokenrule.go `applyTokenRule` | TestTokenRuleRenamesNothingRefused | P-E4 |
| G-2 | TIGHTENS (changes DA-9 outside directives) | Outside directives, text between runs is compared with each maximal run of space/tab/CR/LF collapsed to one space (no longer removed): amount may change, presence may not: `text between runs differs`. Inside a directive spacing stays exact. | tokenrule.go `applyTokenRule` | TestTokenRuleSpacingPresenceRefused, TestTokenRuleSpacingAmountIsOk, TestTokenRuleSpacingPresenceInsideDirectiveRefused | P-E4 |
| G-3 | TIGHTENS | A map entry whose old and new spelling are equal is refused at load: `go[%d]: %q renames nothing` (and `py[%d]: …`). | rmapcheck.go | TestRenameMapInvalidFixturesRefused (shared fixtures `no-op.json`, `py-no-op.json`) | P-E4 |
| G-4 | TIGHTENS | A `literals` entry is located at whole words only: an occurrence counts only when the bytes on each side of each end are not both identifier bytes (ASCII letter, digit, `_`, byte ≥ 0x80). None left: `literals[%d]: "%s" at %s is part of a longer word`. | others.go `locateLiteral` | TestLocateLiteralWholeWords, TestRenamedLiteralInsideLongerWordRefused, TestRenamedGoLiteralInsideLongerWordRefused, the shared cases `t-bound-non-letter-before` and `-after` · TestRenamedLiteralWholeWordEqual | F-BOUND |
| G-5 | TIGHTENS | A `literals` entry whose string token is a struct field's tag is refused: `literals[%d]: %s:%d is a struct tag; a rename never edits one`. | compare.go (line 299), structtag.go | TestRenamedLiteralOnStructTagRefused · TestRenamedLiteralBesideStructTagEqual, TestLookupStructTagMatchesReflect | G-E1 class |
| G-6 | LOOSENS (makes a correct move provable; refuses nothing the note allowed) | A Go file move pairs its differing path elements without the `.go` extension in the token rule, so a literal renaming the old base name to the new one is a rename. | tokenrule.go `addFileMoveElements` | TestRenamesMovedFileBaseNameLiteral | E-1 open item 1 |
| G-7 | TIGHTENS | A `kept` entry in a `.py` file names the whole string token (prefix, quotes, fields, all lines); `index` counts identical whole tokens on the line. | scankept.go, pystrings.go `pythonStringTokens` | TestKeptPythonWholeToken, TestKeptPythonIdenticalTokensByIndex, TestKeptPythonEntryNamingNoTokenRefused | F-KEPT-PY |

#### §2.8/§2.10 edit scope (new file editscope.go)

| # | Kind | Rule | Where | Proving test | Closes |
|---|---|---|---|---|---|
| G-8 | ADDS | Each renamed run of every `literals[i]` and `edits[i]` (gate/nets.json included) must be covered, at its place in the before file, by a needle of a map object with that old→new pair: a qualified needle covering it, a distinctive bare needle, or the bare needle applying there exactly as the scan applies it (same fixed set, same segments). Else: `"%s" → "%s" is outside the leftover scan of %s (not qualified, not distinctive, %s not in its fixed set)`, prefixed `literals[<i>]: <file>:<line>: ` or `edits[<i>]: <file> <pointer>: ` (nets: `edits[<i>]: gate/nets.json <net> <field>: `). | editscope.go `editScopeRefusals` | TestEditScopeLiteralOutsideFixedSetRefused, TestEditScopeLawEditOutsideFixedSetRefused, TestEditScopeNetEditOutsideFixedSetRefused · TestEditScopeLiteralInReferencingFileEqual, TestEditScopeLiteralOfDistinctiveSpellingEqual, TestEditScopeQualifiedLiteralEqual, TestEditScopeLawEditInScanListEqual | G-E1, G-E3 |
| G-9 | ADDS | A run whose pair comes from a `files`/`packages` move is covered only inside an occurrence of the move's old path form whose new form stands at the same place in the after text. Else: `"%s" → "%s" is outside the leftover scan of the %s move %s → %s (not inside an old path form that the edit turns into the move's new form)`. | editscope.go (`moveCovers`, `pairingMove`) | TestEditScopeMovedPathRuns, TestEditScopeMovedFileLawEditEqual | F-SCOPE-PATHS |
| G-10 | ADDS | A `.py` literal's runs are judged with the bare needle applying in string tokens only (G-15). | editscope.go | TestEditScopePythonLiteral | F-SCANPY |

#### §2.9 every other changed file, rule R, rule N, modes

| # | Kind | Rule | Where | Proving test | Closes |
|---|---|---|---|---|---|
| G-11 | TIGHTENS ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-break-it-fixes) answer 1) | In a rename commit a changed `.md` whose repo path the before side holds as the whole or part of a Go string token, a Python string that is not a docstring, or a JSON string value (escapes decoded; the rename maps and sidecar excluded; comments never) is rule T, not "read by the reviewers". Docs-only commits unchanged. | others.go `changedFileRules`, mdstrings.go; renamed.go `judgeOtherFiles` | TestChangedMarkdownReadByCodeIsRuleT, TestChangedMarkdownReadByCodeThroughAnEscape, TestChangedMarkdownReadByCodeFromTheAfterSide, TestRenamedMarkdownReadByCodeComparedEndToEnd | P-E3, F-MD-PY, F-OTHERS |
| G-12 | TIGHTENS | Rule R: the named test must exist (`go test -list`): `text[%d]: %s is not a test of %s`; the file is written from its before bytes and the test run `-count=1 -v -run '^<test>$'` must print `--- PASS`: `text[%d]: <test> did not run[: <first output line>]`; the after bytes and `git status --porcelain` must match after the run (`text[%d]: %s is not what %s writes`); the after bytes are always restored (`text[%d]: %s could not be put back: %v`). | renames.go `textRegenerationRefusal` | TestRuleRMissingTestRefused, TestRuleRTestThatDoesNotWriteRefused, TestRuleRFlagLeftOutRefused, TestRuleRSkippedTestRefused · TestRuleRRegeneratedFromBeforeEqual, TestRuleRFileNewAtTheAfterSideEqual | G-E2 |
| G-13 | ADDS | A `text` entry with the work tree as after side is refused: `text[%d]: rule R needs a committed after side`. | modes.go | TestRenamesTextEntryInWorkTreeRefused | D-TEXT |
| G-14 | ADDS | A changed path whose git mode changes (100644/100755/120000) is refused: `%s: its mode changed (%s → %s); a rename never changes one`; added or deleted files keep their refusal through the CLI. | modes.go `modeRefusals` | TestRenamesExecutableBitAddedRefused, TestRenamesExecutableBitOfARenamedGoFileRefused, TestRenamesFileMadeSymbolicLinkRefused, TestRenamesDeletedOrAddedFileKeepsItsRefusal | D-MODE |
| G-15a | TIGHTENS | Rule N: a nets `patch` edit is judged on: text outside the hunks, then per hunk its header context (raw text after the closing `@@`, leading space kept, numbers out), its old block, its new block, joined with `\n`. | netspatch.go | TestNetsPatchTokenRuleReadsHunkContext, TestNetsPatchTokenRuleKeepsBlocksApart, TestNetsPatchTokenTextJoinsWithNewlines, TestNetsPatchTokenTextLeavesOutHunkNumbers, TestRenamedNetHunkContextEditJudged | F-NETS |
| G-15b | TIGHTENS (fixes a false refusal and an escape) | Rule N's mutant compare and an object's fixed set read the before side under the map's moves; mutants are type-checked on the compare's own file set. | netswire.go, scanset.go | TestRenamedNetMutantUnderAMoveEqual, TestRenamedNetMutantUnderAMoveNotRenamedUnequal, TestRenamedFixedSetOfAMovedPackageHoldsItsNetsAndDrivers, TestRenamedNetMutantBesideAnExternalTestPackageEqual | D-MOVES-2 items 2–3, G5-149 |

#### §2.3–§2.5 compare: moves, order, unbuilt files

| # | Kind | Rule | Where | Proving test | Closes |
|---|---|---|---|---|---|
| G-16 | ADDS (built to the note's §6 cases 18–19) | A `packages` move and a Go file moved within its directory are compared (units paired across the move); a moved file's mode is compared. | moves.go, order.go | TestRenamedPackageMovedCoreEqual, TestRenamedPackageMovedPartlyRefused, TestRenamedPackageTargetHeldBeforeRefused, TestRenamedPackagesPairInLiteralEqual, TestRenamedStdlibIoImportChangedUnequal, TestRenamedFileNoInitEqual, TestRenamedFileRenamedAndEditedUnequal, TestRenamedFileInPackageWithInitRefused, TestRenamedFileReordersInitRefused | D-MOVES |
| G-17 | ADDS | Per package, under the rename: `types.Info.InitOrder`, the init functions' order, and Test/Benchmark/Fuzz/Example order (file name, then source order; an example without output never runs) are compared: `package %s: %s order differs` (kinds: variable initialisation, Test, Benchmark, Fuzz, Example function); an example's `// Output:` / `// Unordered output:` comment is a directive comment. | order.go `orderRefusals`, `exampleOutput` | TestRenamedVariableInitialisationOrderSwappedRefused, TestRenamedInitFunctionsSwappedUnequal, TestRenamedTestFunctionOrderRefused, TestRenamedExampleOutputChangedUnequal · TestRenamedDeclarationsMovedWithoutInitOrderChangeEqual | D-ORDER |
| G-18 | ADDS | A changed, moved or move-added `.go` file of the module that no unit on either side compiles (another platform, unmet `//go:build`, left out by go list) is refused, never skipped: `<path>: no package built on this platform holds it; the proof cannot compare it`. Files another rule judges (rule T: gate/proofs, gate/bench, testdata) keep it. | unbuilt.go `unbuiltRefusals` | TestRenamesUnbuiltFileChangedRefused, TestRenamesFileLeavingTheBuildRefused, TestRenamesUnbuiltFileMovedRefused, TestRenamedMovedFileNoUnitCompilesRefused · TestRenamesUnbuiltFileUnchangedEqual, TestRenamesOtherRulesKeepTheirGoFiles | D-MOVES-2 item 1 |
| G-19 | ADDS | A package-level func in a `_test.go` file whose old or new name is a test name (`Test`, `Benchmark`, `Fuzz`, `Example`, then end or a non-lower-case rune; `TestMain` included) is refused: `<key>: %s → %s renames a test function (go test finds tests by name)`. | testfuncs.go, scope.go | TestScopeTestFunctionRenameRefused, TestScopeHelperRenamedToTestRefused, TestScopeBenchmarkFuzzExampleMainRenameRefused · TestScopeNotTestFunctionRenameAllowed | G-E4 |

#### §2.7 / §2.12 item 7 directives

| # | Kind | Rule | Where | Proving test | Closes |
|---|---|---|---|---|---|
| G-20 | ADDS | A `//go:embed` or `//go:generate` line naming a moved file (a glob a moved file enters or leaves counts) or an old identifier is refused: `files[%d]: a //go:embed or //go:generate line names %s` / `go[%d]: a //go:embed or //go:generate line names %s`, printed once. Every tracked `.go` file of the side is read as bytes, type-checked or not. | directives.go `directiveRefusals` | TestRenamedEmbedNamesFileRefused, TestRenamedGenerateNamesFileRefused, TestRenamedDirectiveGlobMovedFileRefused, TestRenamedGenerateNamesIdentifierRefused, TestRenamedUnbuiltDirectiveNamesFileThroughCLIRefused, TestRenamedUnbuiltDirectiveNamesIdentifierThroughCLIRefused · TestRenamedGenerateInOtherPackageEqual | D-AUDIT G2, F-UNBUILT-DIRECTIVE |

#### §2.10 leftover scan

| # | Kind | Rule | Where | Proving test | Closes |
|---|---|---|---|---|---|
| G-21 | ADDS | Each `packages` move adds a bare needle, its `from` as one whole word, kind string, applying only in the map's `scan` paths, never distinctive; the fixed set always includes `scan`, Go targets or not. One helper gives a move's path forms to the needles and the edit scope. | scan.go, wiring.go `scanFixedSet`, editscope.go | TestPackageMoveBareStringLeftInScanListRefused, TestPackageMoveBareLiteralOutsideScanListRefused, TestPackageMoveBareNeedleOnlyInScanList · TestPackageMoveBareEditInScanListEqual, TestPackageMoveBareLiteralInScanListEqual | F-PKG (G6-38) |
| G-22 | LOOSENS (the coordinator's ruling restores §2.10's approved text) | In a `.py` file the bare needle applies inside string tokens only (f-string fields read as code; docstrings included); qualified and distinctive needles still search the whole text; an unreadable `.py` is searched line by line. | scanpython.go, pystrings.go | TestBareInPythonStringRefused, TestBareInPythonFieldStringRefused, TestQualifiedInPythonTextRefused, TestUnreadablePythonSearchedByLine · TestBarePythonCodeNotSearched | F-SCANPY |
| G-23 | ADDS | A moved file's old base name (with extension) in any non-Markdown text file's strings is a leftover when it is the whole token, a path whose leading folders end with the old directory, or a path whose leading part is computed. The spelled directory drops one trailing `/`, one leading `/`, a leading `./`; empty and `.` segments are dropped and each `..` takes back the segment before it; a `..` above what the string spells leaves it unknown (agrees with every directory). Another directory, a longer name, a comment: no hit. | scanmoves.go `baseNameOccurrences`, `spelledDirectory`, `knownDirectory` | TestBaseNameOccurrences (the shared `base_names.json`), TestRenamesMovedFileBaseNameLeftRefused, TestRenamesMovedFileBaseNameComputedPrefixRefused · TestRenamesMovedFileBaseNameNeighboursEqual, TestRenamesMovedFileBaseNameKeptEqual | E-1, E-RB2G-1 |
| G-24 | TIGHTENS (both proofs) | Strings are decoded as the language reads them: a docstring is what Python's ast says; `\N{NAME}` stands for any one character; an f-string is decoded whole; a JSON text is read token by token, one value or not; a `.py` file that is not Python is searched whole. | pystrings.go, mdstrings.go | TestDecodedPythonStrings, TestJSONTexts | D-MD |
| G-28 | ADDS ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-pr-1-review) answer 1) | A moved `.go` file's old stem (its base name without `.go`), when the stem changes, is a leftover needle of kind string: a whole token bounded by bytes outside the path-name set (so `router_in.go` and `router_in_test` are no stem hit), whose spelled directory agrees with the old directory as G-23 reads it, in the bare string segments the base-name needle searches (a Go import path is none: `import "sync"` is no hit for a `sync.go` move); unless kept: `leftover <file>:<line>: "<stem>" (string)`. The edit scope covers a literal renaming the stem where the scan reports it (`moveCovers` reads occurrences as the scan does, for the base name too). The Python proof has no such rule: a Python map never moves a Go file. | scanmoves.go `stemForm`, scan.go `movePathForms`, editscope.go `moveCovers` | TestRenamesMovedFileStemLeftRefused · TestRenamesMovedFileStemNeighboursEqual, TestRenamesMovedFileStemBaseNameOnce, TestRenamesMovedFileStemImportPathEqual, TestRenamesMovedFileStemKeptEqual, TestRenamesMovedFileStemLiteralEqual | PR 1 review WA-2 |

#### §2.11 reflective consumers

| # | Kind | Rule | Where | Proving test | Closes |
|---|---|---|---|---|---|
| G-25 | ADDS ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-fifth-batch) answer 1: strict) | A renamed type, field or method is refused while a string in a test of a package in the test's import closure that reads names through `reflect` spells its old name, kept or not: `go[%d]: %s.%s is read by name by <file>:<line>`. | reflective.go | TestRenamedReflectNameComparedRefused, TestRenamedReflectNameComparedInOtherTestFileRefused, TestRenamedReflectTypeAndMethodNameComparedRefused, TestRenamedReflectNameComparedThroughCLIRefused · TestRenamedReflectNameNotComparedEqual, TestRenamedReflectNameUnreachableEqual, TestRenamedReflectNameImportPathEqual | D-AUDIT G4 |
| G-26 | ADDS | A renamed grammar type whose `productionWords` key or `expects` argument is left is a difference (exit 1), whatever `kept` says: `participle type <T> renamed; <text> unchanged`. | reflective.go `grammarTypeNamesLeft` | TestGrammarTypeNamesLeft, TestRenamedGrammarTypeKeyMissedUnequal, TestRenamedGrammarTypeKeyMissedThroughCLIUnequal | D-AUDIT G3 |
| G-27 | ADDS (tests only) | The ten reflective refusals run through compareRenamed under the note's names and go red when `reflectiveRefusals`' call is removed. | design_reflective_test.go | TestRenamedJSONFieldThroughStdlibContainerRefused, TestRenamedJSONFieldInSliceElementRefused, TestRenamedFieldTypeReferencedInJSONUnitRefused, TestRenamedJSONFieldThroughAnyRefused, TestRenamedUntaggedJSONFieldRefused, TestRenamedEmbeddedInterfaceFieldReachedByJSONRefused, TestRenamedFmtPlusVFieldRefused, TestRenamedFieldPrintedInProductionPlusVRefused, TestRenamedOtherReflectImportRefused, TestRenamedCanonicalEncoderFieldRefused | D-AUDIT Finding 1 |

NR-3 (§2.8 kept strings and computed lookups) is the Python proof's alone: [owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-fourth-batch) answer 2; the Go proof has no such rule.

#### Spec and code differ

1. F-SCOPE gives one refusal text; the code has a second for a run paired by a move (G-9).
2. D-TEXT's refusal lives in modes.go, not renames.go.

### The Python proof (gate/bench/renamecheck.py, rename_*.py)

Read from the code (the code wins). File paths are under gate/bench/; tests are under
gate/bench/tests/. ADD = new rule; TIGHTEN = refuses more; LOOSEN = refuses less. Anchors:
[break-it fixes](decisions.md#owner-decisions-2026-12-01--s11c-12s-break-it-fixes),
[second](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-second-batch),
[third](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-third-batch),
[fourth](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-fourth-batch),
[fifth](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-fifth-batch).

#### §2.8 / §3.6 the token rule and string literals (rename_pairing.py, rename_strings.py, renamecheck.py)

| # | Kind | Rule | Where | Test | Closes |
|---|---|---|---|---|---|
| 1 | TIGHTEN ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-break-it-fixes) 3) | An edit whose pairs rename no run is refused: `"renames nothing"`; a map entry whose `to` equals its old spelling: `py[{i}]: {to} renames nothing`. | rename_pairing.py `token_rule`; renamecheck.py (the map's `py[]` check) | test_rename_strings `test_renames_nothing_is_refused`; test_renamecheck `test_invalid_map_fixtures_refused` (shared fixture `py-no-op.json`) | P-E4 |
| 2 | TIGHTEN ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-break-it-fixes) 3; changes DA-9 outside directives) | Spacing may change in amount, never in presence, between runs; inside a format directive any spacing change is refused: `"text inside a format directive differs " + <directive>`. | rename_pairing.py `token_rule`, `_spacing_inside_directive_refusal` | `test_spacing_presence_changed_is_refused`, `test_spacing_inside_directive_refused`, `test_spacing_outside_directive_is_ok` | P-E4 (F-TOK rule 2) |
| 3 | TIGHTEN | A `.py` `literals` entry is applied to the before text (on a compare-only copy) before the canonical forms are built; a literal leaving the module unparsable is refused. | renamecheck.py `_canonical_forms` path | test_renamecheck_fixround `test_literal_matching_the_after_string_is_equal`, `test_literal_whose_to_is_not_the_after_string_differs`, `test_literal_leaving_the_module_unparsable_is_refused` | F1 |
| 4 | TIGHTEN | A literal inside a longer word is no occurrence (word characters: ASCII letters, digits, `_`, any non-ASCII character). | rename_strings.py | `test_the_end_of_a_longer_word_is_refused`, `test_a_word_with_a_non_ascii_letter_is_refused`, `test_part_of_a_longer_word_of_a_python_string_is_refused`; shared cases `t-bound-non-letter-before`, `t-bound-non-letter-after` (`€`, a no-break space) | F-BOUND |
| 5 | TIGHTEN | Positions count lines by `\n` only, as tokenize does. | rename_strings.py `_line_starts`; renamecheck.py `_directive_comments` | `test_a_leftover_after_a_line_separator_in_a_comment_is_refused`, `test_a_context_line_holding_a_form_feed_or_a_line_separator_applies` | F-LINES |
| 6 | ADD (parity with Go) | A `.py` kept entry's `text` is one whole string token; an f-string or t-string is one token with its fields and all its lines; `index` counts identical whole tokens starting on the line. A text that is no whole token: `kept[{i}]: "{text}" names no string token at {file}:{line}`; a changed token: `kept[{i}]: "{text}" is not unchanged at {file}:{line}`. | rename_strings.py `_kept_refusals`, `_inside_kept_token`; rename_scan.py `_kept_token`, `_string_tokens_on_line` | `test_kept_whole_fstring_is_equal`, `test_kept_whole_fstring_continued_on_the_next_line_is_equal`, `test_kept_whole_fstring_changed_is_refused`, `test_kept_fstring_constant_part_is_refused`, `test_kept_identical_fstrings_by_index`, `test_kept_multiline_triple_quoted_fstring_is_equal` | KEPT-FSTRING (FR-2) |
| 7 | TIGHTEN | A listed `literals` entry that is an argparse flag, dest or choice is refused: `literals[{i}]: "{from}" at {at} is an argparse flag, dest or choice; …`; a renamed object whose spelling is an argparse dest: `py[{i}]: {key}: "{dest}" is an argparse dest; a CLI change is not a rename`. | rename_strings.py (line 374); rename_lookups.py `argparse_cli_strings`, `_argparse_dest` | `test_changed_argparse_flag_dest_or_choice_listed_is_refused`, `test_argparse_dest_rename_is_refused`, `test_argparse_help_or_prog_listed_is_equal` | D-AUDIT-PY P3 |

#### §3.2 canonical form: comments and docstrings (renamecheck.py)

| # | Kind | Rule | Where | Test | Closes |
|---|---|---|---|---|---|
| 8 | TIGHTEN | Comments Python or a tool reads are compared: line-1 `#!`, the PEP 263 coding line, `noqa`, `type: ignore`, the `ruff:`/`mypy:`/`pyright:` forms and gate/runner/suppressions.py's grammar; a directive holding the renamed name may be renamed; prose comments stay free. | renamecheck.py `_directive_comments`, `_directive_comment_difference` | test_renamecheck_fixround `test_coding_comment_added_differs`, `test_shebang_changed_differs`, `test_noqa_removed_differs`, `test_type_ignore_added_differs`, `test_suppression_comment_changed_differs`, `test_directive_spacing_changed_differs`, `test_directive_holding_the_renamed_name_renamed_is_equal`, `test_prose_comment_changed_is_equal` | P-E1 |
| 9 | TIGHTEN | Docstrings are compared in a module that reads them (`__doc__`, `short_description`-style reads, `inspect.getdoc`); removed only where none is read. | renamecheck.py `_reads_docstrings`, `_remove_docstrings`, `_without_docstring` | `test_module_reading_dunder_doc_differs`, `test_module_reading_short_description_differs`, `test_module_calling_inspect_getdoc_differs`, `test_module_never_reading_docstrings_is_equal` | P-E2 |

#### §3.3 scopes and keys (renamecheck.py)

| # | Kind | Rule | Where | Test | Closes |
|---|---|---|---|---|---|
| 10 | LOOSEN (a module was an internal error) | Every scope lookup descends through a PEP 695 type-parameter scope; a type parameter binds names under the scope rules; renaming a parameter, local or module function to a type parameter it is used under is refused. | rename_scopes.py `type_parameter_scopes` | test_renamecheck_fixround `test_generic_function_renamed_is_equal` … `test_generic_function_local_use_left_differs` (10 tests), `test_parameter_renamed_to_its_functions_type_parameter_is_refused`, `test_method_local_renamed_to_its_classs_type_parameter_is_refused`, `test_module_function_renamed_to_a_type_parameter_it_is_used_under_is_refused` | FR-3 (gate/wait.py `until[T]`) |
| 11 | TIGHTEN | An annotation scope reads its type parameters, then its class's names, then the enclosing functions and the module (a type alias's value, type parameters' bounds, constraints and defaults, a generic class's bases and keywords); a lambda or comprehension there is refused (`py: {a lambda|…} in …`). | rename_scopes.py `_annotation_scope_parts`, `_ReferenceWalk._annotation_scope` (`Unresolved(name, "type parameter")`) | `test_class_uses_kept_and_module_bound_renamed_is_equal`, `test_module_bound_left_differs`, `test_a_class_use_renamed_to_the_module_name_differs`, `test_the_generic_base_and_method_annotation_renamed_to_the_module_name_differ`, `test_a_class_type_alias_s_type_parameter_is_not_the_module_name`, `test_every_form_in_every_place_is_refused`, `test_a_lambda_in_a_generic_class_s_bases_is_refused`, `test_a_lambda_outside_an_annotation_scope_is_compared` | fix round (type-alias lambda internal error, six escapes) |
| 12 | TIGHTEN | P-CLASSCOMP: a list/set/dict comprehension in a class body (inlined, PEP 709) reading a class-bound name is refused: `py: a comprehension in a class body at {path}:{line} reads "{name}", a name …`; inside it a nested generator expression's first iterable and a lambda's defaults/kw-defaults are the comprehension's reads; a lambda or generator expression is refused only where its own scope spells a comprehension-bound name: `py: {form} in a comprehension in a class body at {path}:…`. | rename_scopes.py `_class_comprehension_refusals`, `_inner_reads` | `test_a_class_name_read_inside_is_refused`, `test_a_lambda_reading_the_comprehension_s_name_is_refused`, `test_a_lambda_body_name_following_a_module_rename_is_refused`, `test_the_first_iterable_and_the_comprehension_s_own_names_are_compared` | fix round G; RB2-P E-1, E-2 |

#### §3.4 / §3.5 attributes, members, keywords (rename_members.py, renamecheck.py)

| # | Kind | Rule | Where | Test | Closes |
|---|---|---|---|---|---|
| 13 | TIGHTEN | A renamed field's keyword is rewritten only in `dataclasses.replace` (resolved through imports) and `._replace`; elsewhere `replace(…, {spelling}=…) at {path}:{line} cannot be bound to a class` is refused. | rename_members.py `_is_record_replace`; rename_repo.py `qualified_name` | test_renamecheck_fixround `test_repo_replace_keyword_renamed_with_the_field_differs`, `test_repo_replace_keyword_kept_with_the_field_renamed_is_equal`, `test_named_tuple_replace_keyword_is_still_rewritten`, `test_imported_replace_keyword_renamed_is_equal`, `test_imported_replace_keyword_kept_differs` | E8, F2 |
| 14 | TIGHTEN ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-break-it-fixes) 2) | Every module spelling a renamed member's old name as an attribute or call keyword is compared, importing its module or not; a class pattern's keyword is renamed with its member. | renamecheck.py `_compared_modules` | `test_attribute_kept_in_a_module_importing_nothing_differs`, `test_member_renamed_in_a_module_importing_nothing_is_equal`, `test_replace_keyword_kept_in_a_module_importing_nothing_differs`, `test_pattern_keyword_kept_differs`, `test_pattern_keyword_renamed_is_equal`, `test_own_parameter_keyword_of_the_same_spelling_is_compared_and_equal` | P-E9 |
| 15 | TIGHTEN | An unresolved `?.m` a run-time object may own blocks the rename of `m`, for the old and the new spelling; run-time owners include `NamedTuple(…)`, `Enum(…)` and three-argument `type(…)`: `py[{i}]: {key}: an unresolved ?.{name} may belong to {where} ({path}:{line})…`. | rename_members.py (line 363) | test_rename_members DynamicOwnerTest: `test_three_argument_type_is_refused`, `test_simple_namespace_keyword_is_refused`, `test_namedtuple_field_is_refused`, `test_getattr_string_is_refused` · `test_one_argument_type_is_equal`, `test_unresolved_access_without_dynamic_owner_is_equal` | P-E6, P-E6b |
| 16 | ADD ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-break-it-fixes) 3) | No test is renamed: a `unittest.TestCase` subclass, or a function/method in a `test*.py` module: `py[{i}]: {key}: {old} → {new} renames a test (unittest finds tests by name)`. | rename_members.py (line 251) | `test_test_method_renamed_away_is_refused`, `test_non_test_method_of_testcase_renamed_is_equal` | G-E4's twin (F-TEST) |
| 17 | LOOSEN (correct renames proved) / TIGHTEN | A correct rename reached through a module that imports the object again (one or two hops, aliases) is equal; an importer or user whose own name takes the new spelling differs; a call's keyword through a re-import is renamed with its parameter or field, and differs where the re-import is uncertain. | rename_scopes.py `reimport_targets`, `reimported_spellings` | test_renamecheck_fixround `test_attribute_through_one_reimport_renamed_is_equal` … `test_keyword_of_a_call_through_an_uncertain_reimport_differs` (17 tests) | D-REIMPORT |
| 18 | TIGHTEN ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-fourth-batch) 1) | A renamed module-level function or class is refused while any attribute of its old name has a receiver the proof cannot type: `py[{i}]: {key}: x.{old} at {path}:{line} has a receiver the proof cannot type; it may be this …`; and while any of its new name does (PR 1 review WA-7, [the owner's answer 4](decisions.md#owner-decisions-2026-12-01--s11c-12s-pr-1-review)): `… x.{new} at {path}:{line} … after the rename it may be this object`; parameters and locals are exempt. | rename_members.py `_untyped_refusals`; rename_repo.py `Repo.untyped_attributes` | `test_old_name_left_on_an_untyped_receiver_is_refused`, `test_new_name_on_an_untyped_receiver_is_refused`, `test_rename_with_no_untyped_old_attribute_is_equal`, `test_parameter_and_local_renames_ignore_untyped_attributes` | D-AUDIT-PY P2 |
| 39 | TIGHTEN | A lookup never imports a standard-library module whose import runs code: any `__main__` module, `antigravity`, `this`, `idlelib`, `turtledemo`, `test` (one list for both lookups); such a name stays unresolved. | rename_scopes.py `importable_stdlib`; rename_repo.py `stdlib_module`; rename_lookups.py `_stdlib_object` | test_rename_members `test_a_module_whose_import_runs_code_is_never_imported` · `test_a_plain_module_is_still_read` | PR 1 review WA-1 |

#### §3.6 escapes and run-time forms (rename_escapes.py, rename_members.py)

| # | Kind | Rule | Where | Test | Closes |
|---|---|---|---|---|---|
| 19 | TIGHTEN ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-second-batch) 2; replaces "call keyword only") | A renamed parameter is refused when its function can escape as a value: a decorated function or class, a bound method used as a value, a class used as a value (for `__init__`/`__new__` and dataclass fields), a returned `cls`, a module used as a value: `py[{i}]: {key}: a keyword to {function} may reach it through {shape} ({path}:{line}); …`. | rename_escapes.py `parameter_escapes`, `class_escapes`; rename_members.py `_escape_refusal` | test_rename_escapes `test_decorated_function_is_refused` … `test_cls_only_called_and_passed_to_new_is_equal` | P-PARAM |
| 20 | TIGHTEN ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-second-batch) 3) | A member rename is refused while the tree builds members at run time in a form the proof does not read (`make_dataclass`, `types.new_class`, a repo `Enum` subclass's functional call, `type` with a computed/unpacked namespace, metaclass calls, `type.__new__`, `super().__new__` of a metaclass, a namespace from a mapping, an `object_hook`): `py[{i}]: {key}: the tree builds members at run time at {path}:{line} ({form}); the proof cannot read …`. The builders are named as strings so the proof's own modules hold no unread form. | rename_escapes.py `unread_forms`; rename_members.py (line 367) | `test_make_dataclass_is_refused` … `test_object_hook_is_refused`, `test_the_proof_s_own_modules_hold_no_unread_form` | P-FORMS |
| 21 | TIGHTEN ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-third-batch) 1) | A keyword that may reach the function through its name as a string (`getattr`, `methodcaller`, `attrgetter`, a class named as a string), a name reader used as a value, a module's `__dict__`, an untyped object's call, a literal `**` mapping or a set/comprehension of names is refused. | rename_escapes.py; rename_members.py | `test_getattr_of_the_name_is_refused`, `test_methodcaller_of_the_name_is_refused`, `test_name_reader_used_as_a_value_is_refused`, `test_class_named_as_a_string_is_refused`, `test_module_s_dict_is_refused`, `test_literal_mapping_spelling_the_new_name_is_refused`, `test_names_in_a_set_or_comprehension_are_refused` | D-ESCAPE |
| 22 | TIGHTEN | A call keyword through a name bound as a value is refused: `py[{i}]: {key}: {name} is used as a value at {path}:{line}; a keyword call through it cannot be bound`; `ast.unparse(node)` making field names data is refused (`… makes the field names data`). | rename_members.py (lines 566, 629) | test_rename_escapes `test_namedtuple_used_as_a_value_is_refused` | D-ESCAPE |

#### §3.6 printed names and value uses (rename_printed.py, rename_lookups.py)

| # | Kind | Rule | Where | Test | Closes |
|---|---|---|---|---|---|
| 23 | TIGHTEN | A class or function printed by its own name is refused: `py[{i}]: {key}: its name is printed at {at}`. | rename_lookups.py (line 113); rename_printed.py `printed_at` | test_rename_printed `test_class_printed_by_its_own_name_is_refused`, `test_function_printed_by_its_own_name_is_refused` | E7 |
| 24 | TIGHTEN | Also printed: an object defined inside the renamed class/function (incl. a lambda, `__qualname__`, `repr`), a bound method (inherited, or of a standard-library base), an alias (every binding form), another module's re-import of it, a value typed through an annotation alias. | rename_printed.py `_printed_values`, `_printed_parts`, `_printed_object`, `_printed_definition` | `test_nested_object_printed_inside_its_renamed_class_is_refused`, `test_lambda_printed_names_the_function_or_class_around_it`, `test_every_way_an_alias_is_bound_is_refused`, `test_name_imported_again_by_another_module_printed_is_refused`, `test_value_typed_through_an_annotation_alias_printed_is_refused` | P-E7b |
| 25 | TIGHTEN | Also printed: `type(w)` / `w.__class__` of an instance, an element of a printed display, a value spread into one call, `getattr` reads, a class body's `__qualname__`, a generator or coroutine, a method's `__class__` cell or `super`, a dunder call, a class's `__dict__`, an `attrgetter`, an untyped receiver's method. | rename_printed.py | `test_class_of_an_instance_printed_is_refused`, `test_element_of_a_printed_display_is_refused`, `test_class_body_read_of_qualname_is_refused`, `test_generator_or_coroutine_printed_is_refused`, `test_class_cell_printed_in_a_method_is_refused`, `test_super_printed_is_refused`, `test_dunder_call_of_an_instance_is_refused`, `test_dictionary_of_a_class_printed_is_refused`, `test_name_read_by_attrgetter_is_refused`, `test_method_of_an_untyped_receiver_printed_is_refused` | P-PRINT3, D-VALUE |
| 26 | TIGHTEN ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-third-batch) 2) | A renamed class or function (module-level, nested or method) used as a value anywhere, test files included, is refused: `py[{i}]: {key}: used as a value at {at}; its name may be printed` (incl. a `:=` bound in an `isinstance` class or an except type, a name bound to its attribute). | rename_lookups.py (line 115); rename_escapes.py `value_uses` | `test_class_or_function_used_as_a_value_is_refused`, `test_value_use_that_prints_nothing_is_refused`, `test_method_read_and_not_called_is_refused`, `test_class_or_function_used_but_not_as_a_value_is_equal`, `test_module_level_assignment_is_refused_as_a_value_use` | D-VALUE |
| 27 | LOOSEN (bug: every member rename was refused) | The printed-name rule holds the open builtin classes by name, so the proof's own code holds no run-time form. | rename_printed.py | test_rename_escapes `test_the_proof_s_own_modules_hold_no_unread_form` | FR-1 |

#### §3.7 / §2.10 leftovers in strings and files (rename_strings.py, rename_scan.py)

| # | Kind | Rule | Where | Test | Closes |
|---|---|---|---|---|---|
| 28 | TIGHTEN | The string scan searches a module that only imports the renamed object, and a moved module under its new name. | rename_strings.py | test_rename_editscope `test_a_string_of_the_moved_module_itself_scanned_by_its_new_path_is_a_rename` | (fix round C3) |
| 29 | TIGHTEN | A moved module's bare name (base name without `.py`) is a needle in the map's `scan` list, in strings and files alike. | rename_scan.py `moved_module_needles`, `needles` | `test_left_in_a_scanned_file_is_refused`, `test_left_in_a_file_not_scanned_is_equal` | F-PKG-PY |
| 30 | TIGHTEN ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-third-batch) 1) | A moved module's dotted name, old path and import source text, and an object's qualified spellings (module.name under any alias, Class.member), left in ANY `.py` string are refused unless listed or kept: entry prefix `py[{i}]: {module}:{object}` / `files[{i}]: {from}`. | rename_strings.py `_qualified_pattern`, `spelled_offsets` (line 227–233) | `test_object_qualified_spelling_left_in_an_unrelated_module_is_refused` | D-AUDIT-PY P1 |
| 31 | TIGHTEN | E-1: a moved file's old base name is a leftover in every non-Markdown file's strings as the whole token, after folders that end with the old directory (whatever precedes them), or after a computed part; another directory's file of the same name is no hit; a JSON key or Markdown is no hit. The spelled directory trims one trailing `/`, one leading `/`, then `./`; its empty and `.` segments drop and each `..` takes back the segment before it; a `..` above what is spelled leaves the directory unknown (a hit). | rename_scan.py `base_name_needles`, `base_name_occurrences`, `_spelled_directory`, `_known_directory`; rename_strings.py `_base_name_offsets` | test_rename_scan `test_base_name_occurrences_match_the_shared_table` (`testdata/renamecheck/base_names.json`, read by both proofs), `test_base_name_left_in_json_value_is_refused`, `test_base_name_of_another_directory_key_or_markdown_is_no_hit`, `test_base_name_kept_is_equal`, `test_the_same_name_in_another_directory_is_no_rename` | E-1, E-RB2G-1 |

#### §2.8 / §3.8 the edit scope (rename_editscope.py) — ADD ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-break-it-fixes) 3)

| # | Kind | Rule | Where | Test | Closes |
|---|---|---|---|---|---|
| 32 | ADD | A map's edit (a `.py` literal, a text entry, a law-file or nets value, a YAML line) may change only what the leftover scan would flag (`rename_strings.spelled_offsets` for `.py` strings, `rename_scan` for other files); a gate/nets.json value is searched as its net's, any other law file's value as the file's. | rename_editscope.py `edit_scope_refusals` | test_rename_editscope (20 tests, e.g. `test_a_python_string_of_a_file_not_scanned_is_refused`, `test_a_docstring_of_the_declaring_module_is_refused`, `test_a_line_of_a_yaml_file_not_scanned_is_refused`) | G-E1, G-E3, P-E5 (F-SCOPE) |
| 33 | LOOSEN (needed by #31) | A non-`.py` literal renaming a moved file's old base name is inside the edit scope where the leftover scan reports that base name; still refused for another directory's file of the same name. | rename_editscope.py `_base_name_covers` | `test_another_directorys_file_of_the_same_name_is_refused`; the shared edit-scope cases (`others/cases.json`) | E-1 |
| 34 | ADD (parity) | The Python token rule pairs a Go file move's differing path elements as the Go proof does (`router_in.go` → base-name pair); a move to another extension pairs nothing. | rename_pairing.py | test_renamecheck_fixround `test_go_file_move_pairs_its_base_name`, `test_move_to_another_extension_pairs_nothing` | E-1 parity |

#### §3.8 other changed files, nets, law files (rename_others.py, rename_nets.py, rename_lawfiles.py, renamecheck.py)

| # | Kind | Rule | Where | Test | Closes |
|---|---|---|---|---|---|
| 35 | TIGHTEN ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-break-it-fixes) 1) | In a rename commit a changed `.md` whose repo path a before-side Python string (not a docstring), Go string or JSON value holds (escapes decoded) is judged by rule T; a deleted one is refused. | rename_others.py `markdown_read_by_code`, `_docstring_spans`, `_decoded_*_escape` | test_rename_others `test_markdown_named_by_a_string_of_the_code_is_rule_t` … `test_deleted_markdown_the_code_reads_is_refused` (10 tests) | P-E3 |
| 36 | TIGHTEN | A nets patch edit is judged on each hunk header's context too: token text = header context (after the closing `@@`, leading space kept, numbers out), old block, new block, joined by one `\n`. | rename_nets.py `_patch_token_text`, `_hunk_counts` | test_rename_nets `test_header_context_rename_is_equal`, `test_header_context_edit_not_a_pair_is_refused`, `test_token_text_joins_parts_with_a_newline`, `test_token_text_leaves_header_numbers_out` | F-NETS |
| 37 | TIGHTEN | A path whose git mode changes is refused: `{path}: its mode changed ({old} → {new}); a rename never changes one`. | renamecheck.py `_mode_refusals` | test_renamecheck_cli `test_cli_exec_bit_changed_exit_2`, `test_cli_file_turned_into_a_symlink_exit_2` | D-MODE |
| 38 | TIGHTEN | The ledger's check 3 holds a map's literals and text entries to the reviewed sidecar too; every committed sidecar row loads through the proof's loader. | renameledger.py; tests | test_renameledger `test_map_literal_not_in_sidecar_is_named`, `test_map_text_not_in_sidecar_is_named`, `test_every_committed_row_loads_as_a_map` | G-E1, G-E2; [third](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-third-batch) 3 |

#### Tests only (no rule change)

- F-SAMPLES ([owner](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-fifth-batch) 2): the proof tests' samples spell invented modules under `gate/zz`.
- D-AUDIT-PY PYGAP-1 item 5: four of the five untested design names tested; a further test covers the note's module rename with importers and law lists.
- Shared fixtures stored as `.py.txt`; D-MD's shared one-line def.

#### Spec and code differ

1. P-E9's parameter half ("a renamed parameter through call keywords only") is replaced by P-PARAM (#19), per the owner's second batch, answer 2; the code holds P-PARAM.
