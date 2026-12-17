# S1.1c-13 PR 1b — blind review of the six proof-tool fixes

*The blind review of the first six fixes of PR 1b (`s1-1c-13/tools-2`, a1ba45be to e0afbf12: the proof tools after PR 1), 2026-12-10, by a fresh reviewer. The Python, `testlist` and parity fixes merged in [#92](https://github.com/VORSAR/cep/pull/92), the Go proof in [#90](https://github.com/VORSAR/cep/pull/90). Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

Two fixes are not ready. **ac90bdba** (moved variables' start-up order) has false passes, and one of them comes from the rule the owner approved. **9ea4d1c3** (added imports in a body change) lets a body change import a unittest harness name. ed6c2ba2, b7ff35bd and b480a139 are sound, and c5e7f2dc has a should-fix gap.

Scope: a1ba45be..e0afbf12, the six fix commits; I read the two docs commits only for the owner's words. The repo was not touched. I ran throwaway tests in a git-archive copy in a scratch folder and deleted it afterwards. I did not use GitNexus, because it indexes the main tree and not this branch. The memory bank was not available in this session.

## Findings

### PR1B-1 — blocker: arrivals split across a destination's two test packages are never ordered against each other
- **Where:** ac90bdba, tools/astequal/testmoves_order.go:65-73. Arrivals are grouped by `unitPair{from unit path, to unit path}`.
- **Input:** p_test has `var t0 = s.Next()` then `var t1 = s.Next()`, where s.Next increments a production counter. The move sends t1 to q/i_test.go (package q) and t0 to q/x_test.go (package q_test). The map's decls are TestA, t0 and t1.
- **Ran it:**
  - On the branch: `differ=[] refused=[]`, so the move is accepted.
  - On ac90bdba^: refused with "package example.com/m/p_test: variable initialisation order differs".
  - Real `go test` on the same shape: before, ok. After, `TestA: a_test.go:14: 2 1`. Package q initialises before q_test, so t0 and t1 swap values.
- **Why it is wrong:** the owner's words are "the arriving variables must initialise in the destination in the order they had in their source package". The destination is one test binary.
- **Fix:** give each variable a place across the whole test binary: internal test unit first, then the `_test` unit, then the InitOrder index. Group arrivals by (from directory, to directory), not by unit. Add this case as a test.

### PR1B-2 — blocker: arrivals from a source's two units lose their order (same cause)
- **Where:** ac90bdba, testmoves_order.go:47-73.
- **Input:** u0 (p/i_test.go, package p) and t0 (p_test) both use `= s.Next()`. Package p initialises first, so u0=1 and t0=2. Both arrive in q/x_test.go (q_test) with t0 declared first.
- **Ran it:** the branch accepts. ac90bdba^ refuses both packages' orders. I did not run this shape under go test; the values swap by Go's package initialisation order.
- **Fix:** the same binary-wide place as PR1B-1, applied on the source side. Add the case as a test.

### PR1B-3 — blocker, needs the owner: the approved rule lets an arrival or departure change a staying variable's start-up value
- **Where:** ac90bdba, testmoves_order.go:32-36. Every arrival's after key leaves both orders, and κ maps a departure's before key onto that same key.
- **Input A (arrival):** q_test keeps `var q0 = s.Next()` in q/b_test.go, and TestQ asserts q0 == 1. The arriving `var t0 = s.Next()` lands in q/a_test.go, which sorts first.
  - Branch: accepted. ac90bdba^: refused.
  - Real go test: TestQ, which the commit never touches, now fails (`q0 = 3` in my combined module; it would be 2 on its own).
- **Input D (departure):** p_test has `t0 = s.Next()` then the staying `t1 = s.Next()`, and TestB asserts t1 == 2. t0 moves out, so t1 becomes 1.
  - Branch: accepted. ac90bdba^: refused.
  - I did not run D under go test.
- **The owner's rule:** the staying variables do keep their order "exactly", as the 2026-12-10 answer 1 says, but their values change. So the approved rule itself allows a false pass, and changing it needs the owner.
- **Options for the owner, in order of accuracy:**
  - (a) Recommended: the moved variables must come last at both ends. Arrivals initialise after every staying variable of the destination binary, and departures initialised after every staying variable of the source binary. Staying initialisers then see the same state as before.
  - (b) Refuse an interleaved arrival or departure only when its initialiser and a later staying initialiser both make a call that is not a builtin or a conversion.
  - (c) Keep the rule and record the limit.
- **Limit of every option:** none of them covers init, TestMain or test-time reads of a moved initialiser's side effects on production state. That gap was already there for moves into new units.

### PR1B-4 — should-fix: a two-name var spec moved whole is refused with a misleading message
- **Where:** ac90bdba. The InitOrder entry is printed as "t0,t1" (tools/astequal/order.go:96-102), but the skip map holds "t0" and "t1" separately (testmoves_order.go:35).
- **Input:** `var t0, t1 = two()` moved from p_test to q_test. 2.4.2 requires moving both names together; two() is copied.
- **Ran it:** refused with "variable initialisation order differs" for both p_test and q_test, though nothing was reordered.
- **Fix:** in kindOrderRefusals, drop an InitOrder entry when every key in it is skipped. Add a test.

### PR1B-5 — blocker: a body change may import a unittest harness name, which changes every test of the module
- **Where:** 9ea4d1c3, gate/bench/rename_pybodies.py:516-548 (`_added_imports`).
- **Why it matters:** unittest reads these names from the module by getattr: suite.py:210 for setUpModule and loader.py:113 for load_tests in the pinned 3.15. An imported function counts. Design §3.6 item 4 says "The harness is refused". The base refused every added import.
- **Ran it:**
  - `from gate.zz.tests.support_a import setUpModule`, with listed test_two calling `setUpModule()`: code 0, printed "import setUpModule added; only changed bodies read it". Nothing else catches this: test ids do not change, and plants cover only listed tests.
  - `load_tests`: code 0. A load_tests returning an empty suite drops every test of the module; testlist's listing would catch that.
  - An imported TestCase subclass (`ExtraTest`): code 0. Its tests start running under module A; testlist "+" lines would catch that.
- **Fix:** refuse an added name in {setUpModule, tearDownModule, load_tests}. Also refuse an added name that resolves in the index to a class, or allow only names that resolve to functions and constants. Add a test for each.

### PR1B-6 — should-fix: a name the changed body shadows counts as read, so an import nothing reads is accepted
- **Where:** 9ea4d1c3, rename_pybodies.py:487-530 (`_occurs`, `only_changed_bodies_read`).
- **Ran it:**
  - `import os` added and `os = 'x'; self.assertTrue(os)` in test_two: code 0, "import os added".
  - The same with a parameter `def test_two(self, os='x')`: code 0.
- **Why it is wrong:** the commit message and AddedImportTest's docstring say "a shadowed name ... and an import nothing reads still differ". The added module's import-time code still runs for every test of the module.
- **Fix:** refuse when a changed body binds the name locally (an assignment, a parameter, a nested def or class, a local import, a comprehension target). Add the two tests.

### PR1B-7 — later: a name read through a string is not an occurrence
- **Where:** 9ea4d1c3, rename_pybodies.py:487.
- **Ran it:** unchanged test_three runs `self.assertNotIn('os', globals())`, and the commit adds `import os` read only by test_two. Code 0, and test_three now fails.
- **Fix:** refuse when the module mentions the name in a string outside the changed regions, or uses globals(), vars() or sys.modules[__name__]. Otherwise record the limit in §3.6.
- **Related, older than these fixes:** on a1ba45be, adding `@unittest.skipIf(True, 'x')` to a listed test is accepted with no line. 9ea4d1c3 extends that freedom to a decorator or default argument reading the new import (ran: `@unittest.skipIf(os.sep, ...)` and `sep=os.sep` both give code 0). Please confirm the ledger treats a skipped listed test as a surviving plant.

### PR1B-8 — should-fix: a dropped support import may still be read by another module or through a string
- **Where:** c5e7f2dc, gate/bench/rename_pymoves.py:417-429 and :452.
- **Ran it** (each gives code 0 on the branch and code 1 "statement 2/3 differs" on a1ba45be):
  - (4a) a staying test reads `globals()['ROOT']`;
  - (4b) a staying test reads `getattr(sys.modules[__name__], 'ROOT', None)` and asserts only when it is not None. After the drop the check is skipped silently;
  - (4c) an unchanged test_b.py does `from gate.zz.tests.test_a import ROOT`. It fails loudly with ImportError on the next run.
- **The same gap existed before:** `_departing_imports` already has it for every other import. Ran on a1ba45be: a dropped `from posixpath import sep` with a staying getattr read gives code 0.
- **Realistic here:** test modules import names from other test modules, for example gate/runner/tests/test_fix_s11c4.py:25 `from gate.runner.tests.test_vulndb import NOW, ROOT, ...`.
- **Fix, for both rules:** before dropping a name, scan the after side's modules for `from <module> import <name>` and `<alias>.<name>` through an import of the module. Refuse when the module mentions the name in a string or uses globals(), vars() or sys.modules[__name__]. Add tests for 4b and 4c.

### PR1B-9 — later: the unknown-program refusal now exempts by scope kind, not by program
- **Where:** b7ff35bd, tools/astequal/testmoves_rows.go:399.
- **What happens:** every row whose scope is not go is exempt. gate/runner/registry.py:16 allows only git, go and go-vet-units, so today only the vet row is exempted, which matches §2.4.8's words. A future go-vet-units row whose program runs go test would be skipped silently.
- **Fix:** exempt by program, by adding gate/runner/rows/vet.py to rowPrograms with kind "".
- I read this one and ran its tests only.

### PR1B-10 — later: slash literals fail safe but can refuse a correct commit, and the message names the wrong subtest
- **Where:** ed6c2ba2, gate/bench/testlist.py:406-427.
- **Ran it:**
  - (1a) A nested `t.Run("a"){t.Run("b")}` beside a literal "a/b" renamed to "c/d", with the nested b lost: refused, which is correct, but the line is `- …TestX/c/d#01` instead of the lost a/b.
  - (1b) The same commit with the nested b kept: refused, though nothing was lost.
  - (1c) Overlapping pairs "a"→"x" and "a/b"→"y": the first pair listed wins, so the commit is refused.
- **Fix:** try the pair with the longest span first. Nothing is needed for safety.

## Verdict per fix
1. **ed6c2ba2 (testlist "/" literals):** sound. No false pass; the multiset compare refuses every wrong mapping I built. Two refusals of correct commits, both on the safe side (PR1B-10).
2. **b7ff35bd (go-scope programs):** sound for today's registry and matches the design. The exemption is broader than it needs to be (PR1B-9).
3. **b480a139 (copied type's methods):** sound. 2.4.2 makes a copied type carry every method, so the type's use is the methods' use. The copied[typ] guard is pinned by TestMethodCopiedWhileItsTypeMovesIsRefused. Only copy-versus-move bookkeeping is at stake, not test behaviour.
4. **c5e7f2dc (re-point drops a support import):** accepts a drop that another module or a string still needs. This is the existing rule's gap extended to one more kind of import (PR1B-8).
5. **ac90bdba (moved vars' start-up order):** not ready.
   - Two false passes go beyond the owner's words (PR1B-1, PR1B-2).
   - One false pass is opened by the approved rule itself and needs the owner (PR1B-3).
   - One correct commit is refused (PR1B-4).
6. **9ea4d1c3 (added imports in a body change):** not ready. An imported harness name changes every test's setup (PR1B-5), and a shadowed name lets an unread import pass (PR1B-6, PR1B-7).

## What I ran and what I only read
- **Ran, Go:** throwaway astequal tests driving compareKindSides on the branch and on ac90bdba^ (cases A, B, C, D and the two-name spec). A real two-side go test module for A and B. The fixes' own tests (`-run 'Arriv|MovedVar|CopiedVar|CopiedType|MethodCopied|GoScopeRow|RowOfAnother'`): ok.
- **Ran, Python:** throwaway cases through `_verdict` for fixes 4 and 6 on the branch, and on a1ba45be for 4a, 4b, 4c, the plain-import baseline and the decorator case. testlist `_subtests` cases 1a, 1b and 1c. The fixes' own suites test_testlist, test_rename_pymoves and test_rename_pybodies: 193 tests OK.
- **Read only:** b7ff35bd beyond its tests; b480a139's soundness argument (I ran its tests, not new cases); cases C and D under real go test; design §2.4, §3.6 and §4.4; decisions.md 2026-12-09 and 2026-12-10.
