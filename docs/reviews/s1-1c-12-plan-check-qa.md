# S1.1c-12 plan check — QA review

*The blind QA review of [the plan check](../sprints/s1-1c-12-plan-check.md) v1, by a fresh `qa-expert` agent with the-fool, blind to the architecture review. Each finding's disposition is in the plan check's §10. The report is as the agent gave it; paths are repo-relative and the scratch paths are left out.*

2 blockers, 13 should-fix, 4 later. Re-derived from the three JSONL files and the code at 798a92f5: the status counts 183/44/2/1 (230 ids, G5 1-189 and G6 1-41 each exactly once) hold. 99 non-empty `shared_spelling` holds as a count but not as the claim made about it (RQ-14). 47 holds only as the union of the `nets` fields (RQ-13). 36 = 26 mixed + 10 not-rename holds, but G5-141 (gone) is one of the 36. The lane counts 20/27/18/24/34/40 hold only with G5-8 put in L6, and L6 does not own that file (RQ-12). 66 = 48 + 18 holds by `reach`, but 8 of the 18 stay inside one lane (RQ-17). Nets per W2 lane 8/7/1/1/9/10 hold. 14 Python cross-package findings hold. 15 weak + 2 colliding names hold. G6-38's 28/9 Go files and 8 rules.json lines hold. Every `file:line` in §0 that I opened holds: stats.go:113, both Flush assertions, shard.go:211, router.go:7/:63, errors.go:92, parseerror.go:196, test_api_planted.py:21, archcheck :386/:549/:581-584, cep.go:18, body.go:124, the four test lines, law.json:1431/1459/1517, apidiff.py:1-8, astequal main.go:1-21, testnames.py:1-15. Hindsight memory was not available to this reviewer. GitNexus was used for the nets-anchors flow; `git grep` confirmed every claim.

## Findings

**RQ-1 — blocker. S1's link rule lets lost behaviour through.** The rule "renames each mapped object, and every method the module links to it through an interface it satisfies" (P2: "every interface type in the module") does this when a commit renames both sides. `internal/playback/recorder.go:228` (`r.w.(interface{ Flush() error })`, where `r.w` is the embedder's `io.Writer`, for example a `*bufio.Writer`) and `internal/runtime/recorder.go:269` (`q.rec.(interface{ Flush() error })`, satisfied by `playback.Recorder.Flush`, `recorder.go:227`) are one identical go/types interface. Renaming `Recorder.Flush` under the rule renames both assertions. The runtime still flushes the recorder, but the recorder stops flushing the embedder's writer. The build passes and the proof says equal. The rule also misses methods that satisfy standard-library interfaces checked at run time (`String`, `Error`, `Unwrap`, `Is`, `As`, `Format`, `MarshalJSON`, `Write`): no module interface links them, so renaming one changes `fmt`/`errors`/`json` behaviour and the proof says equal. §6 (8) and (9) test only a commit that *misses* the interface. **Fix:** S1 refuses (exit 2) renaming any method whose name is in the method set of an interface declared outside the module. It also refuses one whose linked interface type is asserted at more than one site, or on a value whose static type is an interface the module does not own. Add §6 cases: `Recorder.Flush` renamed with both assertions → exit 2; a `String()` method renamed → exit 2; an `Error()` method renamed → exit 2.

**RQ-2 — blocker. The Python proof's model (module, class and function scopes plus a string scan) has no rule for dataclass fields or for names printed through `__name__`.** A field rename with one keyword missed, or a class rename that changes printed text, passes. Two shapes:
- Dataclass fields. G5-7 renames dataclass fields `id` (`gate/runner/sprintid.py:43`, `gate/runner/law.py:795`). Calls name fields as keywords: `dataclasses.replace(id, n=0)` (`sprintid.py:59`) and `dataclasses.replace(result, stdout=…)` (`gate/bench/mutate.py:758`). A keyword is not a string, so the string refusal never fires. The generated `__init__` has no `def` in the AST, so §6 Python (7) (a keyword-only `def` parameter) does not cover it. Missed keyword → TypeError only at run time → proof exit 0.
- Printed class names. `type(e).__name__` is printed at `gate/bench/compare.py:269`, `escapes.py:394`, `load.py:237`, `mutate.py:1173`, `gate/run.py:59`, `gate/coverage/main.py:220`. G5-13 renames the `Error` classes of compare, escapes and load, so the output changes with no string spelling the name. Dataclass `repr` prints field names the same way.

**Fix:** a dataclass or NamedTuple field rename also renames every keyword of that spelling in calls to the class, `dataclasses.replace` and `_replace`, and refuses (exit 2) where the call target cannot be bound. A class rename in a module that prints `type(...).__name__`, `__qualname__` or a dataclass repr is refused unless the changed text is listed in `literals`. Add both to §6, red first.

**RQ-3 — should-fix. §6's Go list lacks most of the cases a breaker tries first, and R2's "refuses what it cannot prove" has no test.** Missing:
- method values `x.M` and method expressions `T.M` / `(*T).M`;
- an embedded interface (a method renamed in the inner interface of an outer one);
- generics: no generic code in module packages today, only `tools/apipartition/testdata`, so an instantiated object must be refused (exit 2);
- labels, which have their own namespace;
- struct tags (a renamed field with no tag on a type `encoding/json` reads; `tools/archcheck/main.go:93` decodes into `Rules`, tags on every field today);
- unkeyed struct literals (equal under a field rename);
- a swap inside an `iota` block;
- init order: a file rename (G5-149, `sync.go` → `stepper.go`) reorders `init()` functions and cross-file package-level var initialisation. None exist in production today (`git grep '^func init()'` finds none), so refuse a file rename in a package that has them;
- `//go:embed` and `//go:generate` text (none today; refuse);
- a rename referenced from an external `_test` package *and* from an internal test file of the same directory (`internal/runtime` has 26 external and 21 internal test files; G5-119's `Pending` is used from `internal/partition` tests; G6-31's `internal/playback/ingest_test.go`).

**Fix:** add each as a numbered case with its outcome (exit 0, 1 or 2).

**RQ-4 — should-fix. §6's Python list lacks most of the lens cases.** Missing:
- a property (`@old.setter` spells the name);
- a class attribute shadowed by an instance attribute;
- star-imports, relative imports and module `__getattr__` (none in `gate/` today, so each must be refused with a test);
- string annotations;
- `str.format` / `%` strings that spell an attribute or key (`"{0.old}"`);
- a computed `getattr` (`getattr(args, side + '_label')`, `gate/bench/compare.py:250`), which no whole-word string scan finds;
- a JSON key equal to a field name (G5-7: `e["id"]` beside dataclass field `id`);
- `vars(args)` dict keys compared in tests (`gate/bench/tests/test_mutate.py:1829`).

**Fix:** add each with its outcome. A computed attribute name in a module refuses any attribute rename in that module.

**RQ-5 — should-fix. The test-package half of S1 is not proven, but S1 says it is.** S1 says the tool type-checks "test packages included … proven by a scratch program, §0 item 4". The spike (the coordinator's scratch program) runs `go list -export -deps -json ./...` and type-checks `p.GoFiles` only: "21 non-test packages". An external test package that uses identifiers from an internal `_test.go` file needs the `p [p.test]` export data, and a plain-path importer lookup does not pick it. **Fix:** before G1 (§10 rule), extend the spike to `-test` over `internal/runtime`, which mixes internal and external tests. Otherwise mark the claim "inferred" and give lane TG a time-boxed fallback.

**RQ-6 — should-fix. G6-38 (`io/` → `cepio/`) can neither be written in the map nor seen by the public-API check.** The S1 schema has object, file and literal entries but no package move, and P1 keys objects by package path, so every object in `io/` and `io/inmemory` changes key. `api/exports.golden` keys its lines by package *name* (first column: `cep` 79, `cepio` 20, `inmemory` 15), so the move changes no golden line. `gate/runner/rows/apidiff.py:105` reports the moved directory as "new package (absent at the merge base): compatible", and the old `./io` simply leaves the row's arguments. Exit criterion 4's proof cannot fail for the one change that breaks every embedder. **Fix:** add a `packages: [{from, to}]` map entry and a §6 case (a package moved with every importer → exit 0; one importer left on the old path → exit 2). Add to exit 4: the public import paths before and after, matched against the owner's list.

**RQ-7 — should-fix. Acceptance line 4's proof, "golden diff matched line by line against the owner's list", is not mechanical.** Golden lines carry whole signatures, so one rename changes lines that are not on the list. Examples: `WithRecording(w cepio.Writer)` for G6-41; the `AppHandle.Input` signature for G6-2's `InputHandler` (JSONL `text_exposure` of G6-2 and G6-41). **Fix:** the proof applies the approved public map to the old golden and requires byte equality with the new golden. It is a script, shown red on one planted extra line. Show that projected diff to the owner as Q6's test material.

**RQ-8 — should-fix. "Every new name meets the guide" has no proof that can fail, and nothing ties committed names to approved ones.** The stated proof, "the blind reviewers' findings on the table, each dispositioned", passes with zero findings or with every finding forwarded. No check compares the map files' `to` names with the table's approved names. The table need not list locals either (G5-7: "three names for ~29 sites"). **Fix:**
1. A coordinator script: the union of every map file's (object → to) equals the table's approved old → new set exactly, red on a planted mismatch, run at G2 and G4.
2. The table lists every new identifier, locals included.
3. The guide check reruns on the final map union, not only the draft table.

**RQ-9 — should-fix. The id check and the range re-proof are named but not built, owned or tested.**
- The id check has no script, owner or package in §3/§4, and no red-first case.
- "Every rename commit" at G2/G4 is selected by hand, so a rename commit with no map file escapes the re-proof.
- The card's in-scope says "229 findings, each with one disposition"; exit 1 says every G5 and G6 id (230, G5-141 included).

**Fix:**
1. Name the id-check script and its owner; show it red on a missing and on a doubled id.
2. The re-proof walks *every* commit of each PR. Each commit either has a map file and is proven, or belongs to a closed list of non-rename kinds proven by its diff (docs-only, the marker).
3. Make the table 230 rows.

**RQ-10 — should-fix. Non-code edits inside a rename commit have no proof.** Rename commits edit `gate/law.json`, `gate/registry.json`, `tools/importcheck/rules.json`, `gate/nets.json` re-anchors (`find`/`replace`/`patch` text), Makefile and workflow text. The Go and Python proofs compare code; `law` only names the files. A changed registry `timeout_s`, tier or command argument, or a net `replace` text changed beyond the rename, still gives "exit 0" for the commit. **Fix:** the proof diffs every non-code file in the commit. Every changed line must equal its old line with the mapped old → new spellings substituted, plus a `reanchored` marker on nets; anything else is exit 1. Add a §6 case.

**RQ-11 — should-fix. The break-it's "planted behaviour changes, every one exit 1" sets no minimum and contradicts §6.** Three easy plants (`<` → `<=`) would pass the line. Several §6 outcomes are exit 2, not 1. **Fix:** name the planted classes, each planted into a real rename commit:
- an interface-assertion link (RQ-1) and a `String()` method;
- a dataclass keyword and a `type(e).__name__` text (RQ-2);
- a `mock.patch` / `getattr` string and a JSON key;
- a net `replace` text and a registry field (RQ-10);
- a dropped test-table row.

Pass = each exit 1 or 2, none exit 0. The owner reads the count.

**RQ-12 — should-fix. W2 ownership has three gaps.**
- **G5-8 has no owner.** G5-8 (`gate/wait.py`) is counted in L6's 40 (re-derived: 39 owned + G5-8 = 40), but §4 gives L6 only `gate/` subdirectories. No lane owns `gate/wait.py`, `gate/run.py`, `gate/term.py` or `gate/bootstrap.py`.
- **G5-11 cannot be green alone.** G5-11 lands in L6 by `reach: package`, but its own note says "Split+file": the module `gate/bench/gorun.py` sits in `gate/law.json`'s code lists (`:1431`, `:1459`, `:1517`), and §4 gives `gate/law.json` to the coordinator in W2.
- **Live documents have no W2 owner.** R6 says live documents change in the rename commit, but no W2 lane owns `docs/`, so two lanes can edit ARCHITECTURE.md at once (ground rule 17).

**Fix:**
1. Add the top-level `gate/*.py` files to L6, or move G5-8 to W3.
2. Re-class G5-11 as `file` and move it to W3.
3. Say who edits live documents in W2: the coordinator after the combine, or W3.

**RQ-13 — should-fix. "47 of the 284 live nets" undercounts, and Q5's per-lane rule leaves 40 nets with no owner.**
- **The 47 undercounts.** It is the union of the JSONL `nets` fields. G5-149's 12 nets sit in its `text_exposure` (its `nets` field is empty), and only 5 of them are in the 47; `g2-115`, `PR3A-2-P1`, `PR3A-2-P2`, `g10-1-apply-revert` and three more are not. G6-38's `nets` field is empty; its "4 lines" are in 2 nets (`G2-141`, `G2-150`), not 4. The touched set is at least 56.
- **Q5's rule leaves 40 nets with no owner.** Q5 gives each lane the entries "whose `file` lies in its packages". 40 of the 284 nets are patch-form with no `file` key. One of them, `G10-1-revert`, patches `apphandle.go` and `deploy.go`.

**Fix:**
1. Say "at least 56 (47 + 7 + 2)" and "2 nets name io/".
2. Q5's ownership goes by every path the net's mutation names (`gate/bench/nets.py:389-391`, `_paths`).

**RQ-14 — should-fix. The "99" does not measure what §0 item 3 and Q3(b) say.** They state "another declaration in the same package or module is spelled the same". The `shared_spelling` lists also hold:
- comment words (G5-1 "row.go:35 comment word 'what'"; G6-11);
- a prefix (G6-2 "prefix, not a whole word") and a suffix (G6-41 "suffix only");
- a case difference (G6-8);
- standard-library or builtin names (G6-23, G6-38, G5-166);
- test-only locals (G5-2, G5-115).

The real count of declaration matches is lower and unmeasured. **Fix:** drop the number from Q3. The named cases carry the argument alone: G6-34, G5-136 (`router.go:7`/`:63`), G5-170, G5-159, G5-134 and the three type assertions.

**RQ-15 — should-fix. P6's leftover scan has no Go test, and it misses prefix-spelled law.**
- No Go test: §6 covers it only as Python (2). "Unless the map lists it as checked" is an assertion the tool cannot verify.
- Prefix-spelled law: `tools/importcheck/rules.json` fences list identifier *prefixes* (`internal/expr` → `internal/table`: `Version`; tests: `New`, `Table`). A whole-word scan never matches those. A rename that gains a fenced prefix quietly widens the import law.

**Fix:**
1. Add Go cases: an old name left in `gate/proofs/drivers/test_api_planted.py:21`'s string → exit 2; a file listed as checked whose text holds the old spelling inside a string literal → exit 2.
2. The scan also checks old and new names against `rules.json` fence prefixes.

**RQ-16 — later. The test-list comparer cannot prove "a rename commit renames, adds and removes no test" for subtests.** `go test -list` gives top-level tests only (`gate/runner/testnames.py:10`: "Subtest strings stay manual"), and 26 nets target a subtest. **Fix:** narrow the claim to top-level ids. Rely on renamecheck refusing unlisted string changes in test files, where subtest names live.

**RQ-17 — later. Two counts in §0 are slightly off.**
- Eight of W3's 18 "cross-package or file" rows stay inside one lane: G5-7, G5-48, G5-59, G5-62, G5-63, G5-69 and G5-87 in `gate/runner`, and G5-119 (partition → runtime, both L1). "66 cross a lane boundary" overstates, and the serial W3 grows by 8.
- "36 not pure renames" includes G5-141 (gone), so 35 parts go to S1.1c-15/-13.

**Fix:** reword both.

**RQ-18 — later. S1's example map has errors that table writers will copy.**
- It names `github.com/vorsar/cep/internal/sink`, which does not exist; `row.go` (G5-1) is the root package.
- It shows G6-34 as a plain `Table.Snapshot` → `Current` rename, though G6-34 is a split.
- S1 says `<n>.json`; §4 says `<lane>-<n>.json`.

**Fix:** correct the example and pick one path pattern.

**RQ-19 — later. The guide's test material does not show that four writers apply it the same way.** Rule 2 ("one word, one meaning") cannot hold across four separately written groups without a check. **Fix:** after the merge, the coordinator builds an index of new words → meanings across the whole table and resolves any word with two meanings before G1.

Pre-mortem (the-fool), short: the sprint most plausibly fails at G4 because the break-it gets a behaviour change past the proof (RQ-1, RQ-2, RQ-10). Next most likely: the Python refusal rejects most of the 89 Python rows, so the goal goes unmet or lanes fall back to a weaker proof (P4 measures this but sets no threshold). Then: TG overruns on test-package loading (RQ-5).
