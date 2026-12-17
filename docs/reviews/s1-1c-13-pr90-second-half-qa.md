# S1.1c-13 PR #90 — blind QA break-it review, second half

*The second half of the [blind QA review of #90](s1-1c-13-pr90-qa.md), at 5a1c9b48e, 2026-12-16. Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

**Reviewed:** s1-1c-13/tools-2b at 5a1c9b48e, on main c09ce63bb. Time used: 12:51 to 13:36.

## Answer for the merge
**Nothing I found blocks merging #90.**
- **cep's real code:** no finding touches it. #90 changes no Go file outside tools/.
- **The start-up rule holds**, and the precondition rests on it soundly for cep's code. One narrow gap in what the proof concludes from the rule (QA90-17) has no instance in cep.
- **Real maps:** no wrong verdict on the 25 I ran, out of 236. Five exited 2, all rightly: the map was stale. The current asm branches already carry the corrections.
- **One finding should be fixed before any further move is proven: QA90-13.** A move may change `xs[1:]` to `xs[:1]` and the tool accepts it. That code is already on main; #90 does not add it. I checked the nine real moves for it separately and found no such change.

## New findings
By the brief's definition every false pass is a blocker. None is a reason to hold #90. Each was run with go test on both layouts unless it says otherwise. The fixture shape is the one in review.md: TestA moves from p to q. No fix has been tried.

### QA90-13: blocker, already on main. The comparison of a moved declaration leaves out part of its syntax
- **Where:** testmoves_compare.go:327 (`unqualifiedText`) and its `tokenOf`. It prints each node's type and one token, not which child is which.
- **SX1:** p has `for _, x := range xs[1:] { if x > 1 { t.Fatal(x) } }`; q has `xs[:1]`. Exit 0. Before FAIL, after PASS, so the test silently stops checking.
- **SX3:** `type my = int` becomes `type my int`. Exit 0. Before FAIL, after PASS.
- **SX15:** the same slice change inside a copied helper. Exit 0 (no go test run).
- **SX16:** `case <-c:` becomes `default: <-c;`. Exit 0 (no go test run).
- **Scope:** moves and copies only. The same slice change is caught in a rename, a reshape, a merge, and in a test that stays.
- **cep's real maps: not touched.** My own program compared these parts for every declaration the nine moves carry. 147 of 149 are equal; the other two are W2s-46's stale names. A planted change proves the program sees the difference.
- **Fix:** print the declaration with go/printer or ast.Fprint after the rewrite, as the merge proof does.

### QA90-14: blocker. A moved or renamed fuzz target silently loses its seed corpus
- **SF1 (move):** FuzzA moves to q; p/testdata/fuzz/FuzzA/s1 stays. Exit 0. Before FAIL on seed s1, after PASS.
- **SF10 (rename):** FuzzA becomes FuzzB; the corpus keeps its old directory. Exit 0. Before FAIL, after PASS.
- **The right commit is refused:** moving or renaming the corpus with its target exits 2 (SF11, SF12).
- **cep's real maps: not touched.** FuzzDecode has one committed seed; target and seed are still together on both final trees, and no map moves or renames a cep fuzz target.
- **Fix:** refuse a move or rename of a fuzz target that has a corpus directory, until corpus files can be paired.

### QA90-15: blocker. A constant that uses `iota`, or repeats the line above, changes value unseen
- **SF4 (move), SF5 (copy):** `const ( zero = 0; rounds = iota )` gives 1. In q, `const rounds = iota` gives 0. `for range rounds` then runs no check. Exit 0. Before FAIL, after PASS.
- **SF5d:** `rounds` written with no value lands in another group. Same result.
- **MG4 (merge):** merging two constants whose text is equal but whose position differs. Same result.
- **cep's real maps: not touched.** Two maps touch such lines, G5-3 and G6-1. Both are reshapes, which do compare the position (SF5c is caught).
- **Fix:** compare the constants' values, which the type checker already has.

### QA90-16: blocker. A `//go:noinline` is dropped by a move
- **SF6:** a moved helper loses `//go:noinline`. Exit 0. Before PASS, after FAIL (its allocation count becomes 0).
- **cep's real maps: not touched.** No `//go:` line differs in any of the 236 commits, and cep's test files hold none.
- **Fix:** compare the declaration's `//go:` lines, together with QA90-4.

### QA90-17: blocker by definition. A parser definition's method can read a variable the proof does not know about
- **Where:** testmoves_order.go:40 (`skipArrivals` says neither value depends on the other's place).
- **PD4:** `var parser = participle.MustBuild[G](participle.Lexer(def{}))`, where `def.Symbols` reads `extra`. q already holds `extra` in z_test.go, and the parser lands in c_test.go, before it. Exit 0. Before PASS, after the binary panics at start-up.
- **Caught:** the same thing done by splitting a file (PD1).
- **cep's real code: the type exists, the failing shape does not.** `definition.Symbols` in internal/parser/lexer.go:52 reads `rules`. But `rules` is in a production file, which starts before every test file, and I found no test file with a package-level parser.
- **Fix:** refuse a definition whose method reads a package variable. That also removes the `dispatched` code. cep's `definition` would then have to read its own embedded lexer instead of `rules`, which is a production change and so the owner's call.

### QA90-18: blocker by definition. Two TestMains look equal although each calls its own package's function
- **Where:** testmoves_harness.go:73 compares package-relative text (harness.go:170).
- **TM1, TM2:** p and q both have `func TestMain(m *testing.M) { Setup(); os.Exit(m.Run()) }`, but p.Setup and q.Setup differ. Exit 0. TM1: before PASS, after FAIL. TM2: before FAIL, after PASS.
- **cep's real code: not touched.** Nine of its TestMains call only goleak. The one in tools/apipartition calls only the standard library.
- **Fix:** compare a production function by its full name.

### QA90-19: blocker by definition, rare. A method that a test file gives a production type
- **SF7:** p/export_test.go adds `func (T) Check() bool`. The moved test asks for it through an interface; in q the method is absent and the check is skipped. Exit 0. Before FAIL, after PASS.
- **cep's real code: not touched.** It has two such methods, `inflightGate.cgRead` and `Decoder.valueReference`. Both are unexported, so no other package can ask for them.

### QA90-20: later
- **Worktrees:** if a run is killed while git is still adding its worktree, and the temporary folder is then cleared, every later run in that repository exits 2 until the entry is unlocked. It is never a wrong pass. Fix: `--force` twice.
- **Slots:** a killed run leaves its slot folder for good. I saw 28 `astequal-wt-*` folders in the shared temporary folder with no astequal process running.
- **GR3:** a law.json `proofs[].test` left behind by a move is accepted. On both final trees all 197 test names in the gate's data still resolve.
- **MM1 (over-refusal):** one map whose two moves copy the same helper to two packages is refused. Each real Go move map has one move.
- **CG4:** a library's start-up work behind the `race` build tag is not seen (exit 0). I did not run it under `-race`.

### A silent case already in your follow-up
- **SF8:** a moved test that checks every file of `filepath.Glob("*.go")` passes in q although p holds the banned text. Exit 0. Before FAIL, after PASS. Please make sure QA90-7a's fix covers it.

## Your list, item by item
1. **Worktree reuse: sound.**
   - 24 runs in six rounds of four at once, with right and wrong commits mixed: every verdict right.
   - 10 runs after kills at five moments, and 2 after the folder was wiped: every verdict right.
   - Making the slot folder is atomic, and every go test the tool runs uses `-count=1`, so no cached result is replayed.
   - **`net`:** a move that brings it is refused as a macOS and as a Linux build. On Linux the reason is its cgo files.
2. **Silent false passes:** QA90-13 to -15, -18, -19 and SF8.
3. **TestMain:** QA90-18. A TestMain on one side only is refused. A benchmark, examples and a fuzz target without a corpus move correctly, and a lost or changed output comment is caught. I did not test them as the staying test, since the owner's run-alone check covers that.
4. **Several moves, one directory, qualifiers, generics, function values:**
   - Caught: a qualifier naming another package, another instantiation, a changed function in a table, a different helper already at the destination, and a production function of the same name.
   - Accepted correctly: p to p_test, two tests swapping packages, a generic helper, a table of functions.
5. **cgo inside a library:** refused in all three forms (an init in a cgo file, a C constructor, a `cgo` build tag). **Parser definitions:** QA90-17.
6. **Gate rows left behind:** timing.json, law.json `go_test` and a registry `-run` row are caught; a net is printed for re-anchoring; law.json `proofs[].test` is not (GR3).
7. **`fragEntries` and `rwRow` are not written at run time.** I compared both before and after the tests that use them, in a second pass after the first had ended. The static check over-reports them.
8. **The start-up rule:**
   - 100 more forms, 213 in all: none with an effect got through.
   - 4,978 calls, one for nearly every exported function and method of the standard library: 3,450 refused. I read the other 1,528 by name and found no effect in a build without cgo. `plugin.Open` passes only because it is a stub there.
   - The same calls as a Linux build: nothing more passes.
   - 121 calls into cep's other dependencies: 69 refused, the rest read or compute.
   - The archcheck program with the row's own file scope: exit 0 on the tip, asm/pr3a and asm/pr3b, as macOS and Linux builds. Three planted effects each turned it red.

## Real maps I ran (25 of 236, asm branches as of 12:52)
- **Nine Go moves:** eight exit 0. Seven of those ran as a Linux build only on this tip, and W2s-34 on macOS. W2s-46 exits 2 on both: it names `rtMin` and `rtSec`, which ddb5ce232 renamed.
- **Sixteen others, at least one of each kind, on macOS:** twelve exit 0. G6-6, G6-10, W2s-14 and W2s-40 exit 2, because #90 itself moved lines that the maps name by number in tools/archcheck/main.go, gate/law.json and test_archcheck_planted.py.
- **All five are corrected on the current asm branches.** I read the maps there but did not re-run them.
- A rough text check of all 902 line-numbered entries in the 236 maps found only those four out of place.

## NOT checked
1. The other 211 real maps with the tool on this tip.
2. The five corrected maps, re-run.
3. Anything on a real Linux machine; I only built for Linux.
4. The race build, including CG4.
5. Benchmarks, fuzz targets and examples as the staying test.
6. Real commits for GR3: I checked the final trees, not each commit.
7. The Python map kinds, which are renamecheck's.
8. SX15 and SX16 with go test.
9. Any suggested fix.

## Housekeeping
- My copies, clone, fixtures and builds are deleted, and nothing of mine is running.
- The scripts stay in qa90/bin.
- The folder qa90/fx is not mine: someone made it at 12:08 today by running my scripts, so I left it.
