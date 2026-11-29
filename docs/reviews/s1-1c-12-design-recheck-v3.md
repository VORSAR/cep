# S1.1c-12 design — re-check of the note v3

*A narrow blind re-check of the rename-proof design note v3, by a fresh `qa-expert` agent; its bypass was run as code. Each finding's disposition is in [the design note](../sprints/s1-1c-12-design.md)'s opening tables (v2 to v4). The report is as the agent gave it; paths are repo-relative and scratch paths are left out.*

`main` @ 798a92f5. Facts checked with git grep (GitNexus not used). Demo: `scratchpad/recheck-v3/{before,after}`. There are 2 new blockers.

- NR-1: closed. Rule 6 now checks every module type against I* (:304). Bypass: none found.
- NR-2: closed. Whole directives are parsed (:349). Bypass: none found.
- NR-3: closed (:354). Bypass: none found.
- NR-4: closed, mooted (:482). Bypass: none found.
- NR-5: closed. Both spellings are tested (:492). Bypass: none found.
- NR-6/DQ-5: closed, mooted (:490). But see NR2-2.
- The owner's other rules: closed (:486, :492).
- DQ-6: closed (:546).
- DA-5 gap: closed (:544).
- DA-4: closed (:294).
- Fixed-set scope: partly. The soundness claim (:397) is false. A net that plants into an importer's file spells an exported member bare (`x.Pending`), and that file is outside both (i) and (ii). It is not silent: a stale find raises `Stale` (`gate/bench/mutate.py:546`), and a plant that does not build is `invalid`. So it fails in the nets job, not in the proof. Should-fix: extend (i) to every net whose `_paths` file holds a reference to the object. Bypass that exits 0 and stays silent: none found.
- Test-failure text: closed (:411). Only the `testing` types can implement `testing.TB`, and the gate reads `Output` only for diagnostics (`gate/bench/load.py:103-111`). Bypass: none found.
- DA-14 json reach: open. See NR2-1. Also, `encoding/json/v2` (imported by `internal/parser/fragment_test.go:4`) is not "encoding/json", and its entry points are not on the list. That is latent: the fields there are tagged today.
- `kept` keys: closed (:119, :138, :352-353).
- Sidecar `checked`: closed (:539).
- G5-28: closed (:476).
- `packages`: closed (:376, :539).
- PEP 709: closed (:476). But see NR2-2.

**NR2-1 — blocker. The json reach rule drops every value stored through a standard-library container.** §2.11 (:410) says an argument to a standard-library function outside encoding/*, slog, expvar and templates "is not a destination". But `atomic.Value.Store`, `context.WithValue`, `sync.Map.Store`, `sync.Pool.Put` and `heap.Push` all store an `any` value that is later passed to `json.Marshal`.

Construction:
```go
box.Store(T{F: 1}); b, _ := json.Marshal(box.Load())
ctx := context.WithValue(bg, key{}, T{F: 2}); json.Marshal(ctx.Value(key{}))
```
The rename `T.F → Renamed` exits 0: there is no `%+v`, and the "other reflective import" row does not list json. The output changes from `{"F":1} {"F":2}` to `{"Renamed":1} {"Renamed":2}` (I ran it on go1.27.4). Today's tree has no instance. The closure also says "over fields" only: slice, array, map and pointer elements are not stated (compare :407).

**Fix:** treat an argument to any standard-library function whose parameter is an interface as a destination, except for a closed list of functions that do not store the value (`fmt` print functions, the testing failure methods). Close the reach over pointers, slices, arrays and maps. Add `TestRenamedJSONFieldThroughStdlibContainerRefused` and `TestRenamedJSONFieldInSliceElementRefused`.

**NR2-2 — blocker. §6 still asks for exit 0 on shapes the owner's decision refuses.** Tests are the spec, so a builder that turns these green breaks the decision:
- :670 `test_exception_class_with_printed_text_listed_is_equal` (exit 0) and :678 `test_exception_caught_by_name_before_printing_handler_is_equal` (0) both rename an exception class.
- :685 lists DQ-5's tests, with the twin `…caught_by_name_before_traceback_is_equal` (0).
- :681 `test_lambda_parameter_by_ordinal_is_equal` (0) contradicts :486.
- :680 and :683 keep the extension-(a) tests, `…despite_shared_spelling_is_equal` and `…used_only_as_self_attr_is_equal` (0).

:654 withdraws some of these, but the tables still list them. :681's comprehension ordinal tests also predate PEP 709.

**Fix:** delete these rows from §6, or flip them to exit 2. Make :654 name every withdrawn test.

**§6 tests missing for v3 refusals:** NR2-1's two tests; a module name whose new spelling alone matches a `getattr` pattern; `methodcaller`, `setattr` and `delattr` as lookups.
