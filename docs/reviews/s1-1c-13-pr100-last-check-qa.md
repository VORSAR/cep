# S1.1c-13 PR #100 — blind QA last check

*The last blind check of [#100](https://github.com/VORSAR/cep/pull/100): the commits that fixed the findings of [the check of the fixes](s1-1c-13-pr100-recheck-qa.md), 2026-12-17, by a fresh reviewer. Letters: R, a real test or commit is touched; H, an honest commit on ordinary test code would do it; C, contrived. No further check follows, by the owner's answers that evening ([decisions](../sprints/decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), "The proof tools' last findings and where they stop", 3). Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

**Reviewed:** c938d012c..c22c9e4f5, 2026-12-17, 17:14 to 17:48.

"main" is the tool built from cf5520f11. "FAIL then PASS" is `go test` before and after the fixture's commit: the test stopped checking. Unless a finding says otherwise, every false pass below was run that way.

## 1. Merge answer
**Yes, after QD-1, QD-2 and QD-3 are fixed. R 1, H 4, C 3, plus one group of false refusals (QD-9).**
- QD-1, QD-2 and QD-6 are new: main does not have them. QD-3 is new in part.
- The R finding is a crash that ends in exit 2. I found no false pass that touches a real cep test.
- QD-4 and QD-5 are the same on main. They are blockers by rule 15, so leaving them needs the owner's consent.

## 2. The eleven repros on the joined tool: all closed

| | Cases | Exit |
|---|---|---|
| QC-1 | CH1, CH1b, SE, SE2, FA | 2 |
| QC-2 | PF1, PF2, PF4, PF5, PF8 | 2 |
| QC-3 | Y4, Z1 to Z5 | 2 |
| QC-4 | X1 to X4, X6, Z14, W3 | 2 |
| QC-5 | V1 to V4, V6, X8, Z10 | 2 |
| QC-6 | CH2, CH3, CH5, CD5 / TM2 | 2 / 1 |
| QC-7 | E1, E2, E4, Y9 | 2 |
| QC-8 | LP, CW / LP2 | 1 / 2 |
| QC-9 | ED | 2 |
| QC-10 | Y12 | 2 |
| QC-11 | ignout2: the row names TestA and out.log | row exit 1 |

On your interpreter correction: my scripts already used python-3.15.2-f29fe3f13c4f. I ran the QC-11 repro again with it first on PATH and got the same result.

## 3. New findings

### QD-1 blocker, H, NEW: a shared `time.Time` changed through its address
- **Cause:** testmoves_writes_memory.go:140. `isHandle` strips the pointer, so `*time.Time` counts as a value nobody writes. testmoves_writes_uses.go:96 then stops following `&now`. It came with the shared-variable rewrite (4b64b9e08).
- **Smallest repro (S28):** `var now time.Time`; TestA does `p := &now; *p = p.Add(time.Second)`; TestB fails when `!now.IsZero()`.
- **Also:** a helper `advance(&now, d)` (S25), a fake clock `clock{at: &now}` (S26), `json.Unmarshal(b, &now)` (S27), `&e.now` in a shared struct (S28b), `prod.New(&now)` (S28d).
- **Exit:** here 0, main 2, c938d012c 2. FAIL then PASS.
- **Main accepts these two as well:** `set(&ctx)` on a shared context (S28e) and `now.UnmarshalText` (S28f). c938d012c refused S28f.
- **cep:** a text search finds no `*time.Time` and no shared `time.Time` in its test files; its base times are int64.
- **Fix, tried:** let a pointer be a handle only for `testing`, `regexp`, `time.Location` and participle. All eight cases are then refused.

### QD-2 blocker (rule 15, "crash"), R, NEW: nil-pointer panic on a recursive local function
- **Cause:** testmoves_writes_follow.go:210. For `var walk func(*node)`, `givenValues` adds a made-up empty literal that has no type. `takesMemory(nil)` panics at testmoves_writes_calls.go:340.
- **Smallest repro (K1, a safe move):** `var walk func(*node) int; walk = func(n *node) int { … walk(k) … }; walk(tbl)`, with tbl only read. The same inside production code crashes too (N11, N12).
- **Exit:** here 2 with a Go stack trace and no refusal line; main 0; c938d012c 0. `go test` is PASS and PASS.
- **R:** I ran the tool's own follow step over all 2005 tests of the root module. It panics on **27 real tests of tools/astequal**, each through `sharedProvers`. I did not plant a real move of one.
- It fails closed, so it blocks moves and hides no lost check.
- **Fix, tried:** skip a value with no type. K1, N11 and N12 then exit 0, and K2, where the walk writes, is still refused.

### QD-3 blocker, H, NEW in part: what production does with its own variable is ignored when not understood
- **Cause:** testmoves_writes_follow.go:108 drops an unsure use when no test held the value. Line 105 does the same for a function a call made.
- The message of 4b64b9e08 states this choice: such a variable "is judged by the writes that code makes". These cases show writes being lost, the test's and production's own.

| Case | Here | main | c938d012c |
|---|---|---|---|
| S9c `for b := range prod.All() { b.N = 2 }`, an iterator over production's map | 0 | **2** | 2 |
| S9a production copies its registry with `out[k] = b`; the test writes `prod.All()["a"].N = 2` | 0 | 0 | 2 |
| S9b, S9e, S9h, S9j: `out[i] = b`, `maps.Copy`, a map in a struct, an options map | 0 | 0 | 2 |
| S9d, S9f, S9g: `range prod.Each`; production writes through its own copy; a function variable | 0 | 0 | 0 |
| S5, S5b: a production channel or semaphore | 0 | 0 | 0 |
| S6: `var next = ids()`, a counter in a closure | 0 | 0 | 0 |

- All FAIL then PASS.
- **cep has this shape:** `Registry.Register` (internal/expr/registry.go:79) copies `builtins` into a new map, and the tool ignores it for 236 of the 2005 tests. I did not check whether any test writes through it.
- **Fix, not tried:** follow a value put in a local map or slice as held by that local. Refusing every such use would touch those 236 tests.

### QD-4 blocker, H, main too: production opens a relative name the tool cannot name
- **Cause:** testmoves_prodplace.go:209 to 235. When a path's start is not known, nothing is said and the move passes. This rule was not turned round.
- **Smallest repros:**
  - P4b: `var def = Config{Path: "bad.txt"}`, then `os.Stat(def.Path)`
  - P1: `for _, n := range []string{"ok.yaml", "bad.txt"} { os.Stat(n) }`
  - P16b: a golden helper whose "testdata" is in a package-level struct
- **Also:** a package-level map (P4c), the second result of a function (P5d, and P5e with named results and a bare return), a function literal's result (P5, P5b), `cmp.Or` (P21), `strings.ToLower` and `strings.Join` (P2, P2b), a glob list (P19), `filepath.Split` and `filepath.Rel` (P5f, P18).
- **Exit:** 0 on all three tools, FAIL then PASS. These are more shapes of QC-6.
- **cep:** my scan of the tests outside tools/ found no production code that opens a path. I did not go through the tools' 185 path starts one by one.

### QD-5 blocker, H, main too: the moved test opens a relative name that production gives it
- **Cause:** testmoves_ownplace.go:50, `opened`. A path whose value is not known is neither compared nor refused.
- **Repro:** `os.Stat(prod.Name())` (T14a), `os.Stat(prod.Default.Path)` (T14b), `os.Stat(prod.File)` (T14c), a range over `prod.Files` (T14e).
- **Exit:** 0 on all three tools, FAIL then PASS. With a constant (T14d) it is refused.

### QD-6 should-fix, C, NEW: two targets in one assignment, the first a field
- **Cause:** testmoves_writes_uses.go:289. `store` leaves the first target's field name in `w.part`, and the second target is then followed only in that field.
- **Repro (S8):** `s.a, y = two(); y.n = 2`. Also `for s.a, y = range tbl` (S8c).
- **Exit:** here 0, main 2, c938d012c 2. FAIL then PASS.
- **Fix, tried:** restore `w.part` after each target. Both are then refused.

### QD-7 should-fix, C, main too: ranging over a stateful iterator does not count as running it
- testmoves_writes_uses.go:322. `var next = counter()`, where counter returns an `iter.Seq` that counts (S4). Exit 0 on all three, FAIL then PASS. Calling such a function is refused.

### QD-8 should-fix, C, main too: process-wide setters missing from the list
- testmoves_writes_process.go:10. `debug.SetGCPercent`, `runtime.GOMAXPROCS(1)`, `flag.Set("test.short", "true")`, `os.Stdout = nil` (S2d to S2g). Exit 0 on all three, FAIL then PASS.
- cep sets GOMAXPROCS in two tests, and both put it back.

### QD-9 later: new false refusals of ordinary moves
All are PASS and PASS, and main accepts all four.
- **F1:** `prod.OK(tempPath)`, where production has `if p == "" { p = "cep.yaml" }`. Exit 2.
- **F2:** the same with `os.Getwd()` as the default. Exit 2.
- **N5:** a shared read-only fixture given to a fresh registry, `r.m[k] = b`. Exit 2.
- **F3:** the word "sub" given to a pure function, when p has a folder sub. Exit 1.

## 4. What held
- **The join:** on 175 fixtures the joined tool never accepts what either half alone refuses because of its own new rules. I compared with 7c58f8afd (shared variables) and c14f96e29 (paths). The 15 losses against the path branch all come from the rewritten shared-variable half, not from the merge. The crash is in that half too.
- **Result lists for shared variables:** named results with a bare return, two results, a method, a struct result, a result set in a deferred literal, `set(get())` and a literal's named result are all refused. For paths, a single named result is refused; a second result is not (QD-4).
- **The speed work:** nothing it keeps is looked up by a name that another tree could reuse. One prover judged 29 mixed trees forwards and then backwards, and 29 fresh provers judged them again: all verdict texts are the same.
- **Shared variables refused:** generic setter, embedded pointer, channel, context value, mutex, recursive helper, `log.SetFlags`.
- **Text refused:** map keys, a branch, a closure, a later assignment, `strings.Fields`, a literal's bare return.
- **Safe moves accepted:** a shared table with `t.Run`, sorted map keys, a fixture in a production struct, a plain local function.
- **The tried fixes:** the three together are in `qa100c/fixes.diff`. The tool's tests matching Writes, Shared, Library, Reads, TextUse, ProdPlace or Variable pass with them.

## 5. Not checked
- The full tool suite with the tried fixes, and any fix for QD-3, QD-4, QD-5, QD-7 and QD-8.
- The 249 real commits, and whether any of them reaches the crash.
- The race row split, the gate's Python tests, and the order row beyond row3.py.
- Modules other than the root one in my scan (gate/proofs among them).
- GitNexus and the memory bank: not used. A short text search of decisions.md found no recorded decision on QD-3's choice.
- My first shared-prover run, over every fixture, hit its own time limit with no result; the 29-tree run replaces it.

I changed nothing in any worktree, and none of my processes is running. Fixtures are in `qa100c/fx2`, scripts in `qa100c/bin` (s1 to s4, p1, p2), and the cep scan in `qa100c/out_scan2.txt`.
