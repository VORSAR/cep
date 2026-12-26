# S1.1c-13 PR #99 — blind QA re-check of the fixes

*The short blind check of the fixes for [#99's review](s1-1c-13-pr99-qa.md), at fa36b3f3e against `main` @ fcbf4e773, 2026-12-17, by a fresh reviewer. Letters: R, a real test or commit is touched; H, an honest commit on ordinary test code would do it; C, contrived. Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

## 1. Merge answer
Yes, #99 may merge if the owner consents to forwarding blocker QB99-1 (rule 16). Findings: R 0, H 4, C 6.
Every original repro of QA99-1 to -7, -9, -10 and -12 is now refused or ends. Main has every false pass below too, so #99 makes none worse.

H: QB99-1 (blocker), QB99-5, -6, -7 (later, false refusals). C: QB99-2, -3 (should-fix), QB99-4, -8, -9, -10 (later).

"0 / 0" = exit of renamecheck.py / testlist.py from the command line on a two-commit repository. "Broken" = the product function returns a wrong value.

## 2. Findings

### QB99-1, blocker, H, on main too: a changed helper is accepted though an unlisted test reaches it through an unchanged member that is read by name alone
gate/bench/rename_pybodies.py:486-503 (`_is_other`), :531 (`by_name`). The fix for QA99-2 asks "who may read this by name" of the changed element only,
not of the unchanged members that call it. A member a listed test also reaches is then nobody else's, so what it calls looks like the listed tests' own.

    def want():                        # the commit changes `return 2` to `return prod.two()`
        return 2
    class OneTest(Base):               # Base.check: self.assertEqual(prod.two(), self.expected())
        def expected(self): return want()
        def test_one(self): self.assertEqual(self.expected(), 2)     # listed
        def test_two(self): self.check()                             # not listed
0 / 0. Broken: test_two FAIL before, OK after. It prints "want changed; only listed tests reach it", which is false. (c2.py)
Nine forms pass in memory, unittest run on both sides of each (v7.py W1-W3, W5-W7; v9.py N1-N3): the member is read through a helper's parameter
(`check(self)` -> `case.expected()`), by `getattr(self, "expected")`, through a local name, or as a class constant; the changed thing may be a function,
a second method or a fixture class. A removal has the same gap, but there the kept test errors (NameError), so it is loud (N4).
Refused: the unlisted test calls the member itself (W4), or the member is defined in the base class (N5).
Why H: an honest edit of a shared helper lists the tests that visibly call it, and the proof agrees. Both halves are ordinary test code.
Why not R: a detector (real7.py) that sees all nine planted forms is silent on 21 of the 25 real body-change commits.
The other 4 (P2-20, P4-11, P5-6, W3s-70) were stopped for the machine's load; by their diffs, which I only read, they add or remove helpers and change none. In the real tests one override is called by its base
(test_proc.py Probe.start) and no test of that class uses the base's caller.
Fix (untried as a patch): count as "other" each member that listed tests reach and that an other reads by name or reaches by an override; repeat until
nothing is added. real7.py `strict` does this.

### QB99-2, should-fix, C, on main too: the reach rule trusts a local named `cls` or `self`, whatever it holds
gate/runner/testreach_shared.py:290. A listed test with `cls = type(self); cls.assertEqual = lambda *a: None` empties the later tests of the class.
0 / 0. Broken: FAIL, then OK. Ruff silent. The same line with `klass` is refused. `cls = OneTest`, `cls = unittest.TestCase`, `cls = prod`,
`for self in (prod,)` and `setattr` in a lambda given `type(self)` pass too. (c1.py, v4.py C1-C7, C10)
Real commit P4-7 (ee39bc8ff) with those two lines added: exit 0, and test_archive_pins_tree_hash_... goes FAIL to ok with manifest.tree_sha256 broken.
Why C: no function of the real tests does this; the three that bind `cls` another way hold a string (scan.py). It stands in a listed test's body, which is reviewed.
Fix (untried): trust the name only where it is the method's first parameter and bound nowhere else in it.

### QB99-3, should-fix, C, on main too: an unlisted test runs a listed one (the gap you named, and wider than named)
gate/bench/rename_pybodies.py:620, :557. `getattr(self, "test_" + name)()`: 0 / 0. Broken: FAIL, then OK. (c1.py)
It needs no computed name. These pass too: `Alias = OneTest` then `Alias.test_one(self)`; a table `(OneTest,)`; a function that returns the class;
`loadTestsFromTestCase(OneTest)`. (v5.py A1-A3, A5, A6) Refused: `OneTest.test_one(self)`, `OneTest("test_one")`, a name spelled whole in a string.
In practice low: the change to the listed test is in the map and has its plants, and the unlisted test only repeats it. The real tests hold no
`self.test_x()`, no computed getattr on self and no TestCase built by name. Nothing is printed. Fix (untried): count a module-level name, or a
function, that hands out the class as naming it.

### QB99-4, later, C, on main too: a function falsely declared `-> str` that hands back a test class (the gap you named)
gate/bench/rename_brings.py:179. 0 / 1: testlist says "- py:gate.zz.tests.support_y.Case.test_m". (c1.py) The gate has no type checker.
In practice nothing today: 10 real test constants have such a value, 4 pass on the declaration alone (BASE_REGISTRY, BASE_LAW, SELECT, MODIFIED),
all text; no such function in gate/ returns a class of its module. (decl.py) Keep testlist beside the proof. Refused: `-> str | None`, `-> "str"`.

### QB99-5, later, H, on main too: a class cannot go together with a helper, mixin or test-free base that only it uses
rename_pybodies.py:593 (a removal has no set-up), :689. Exit 1: "made differs", or "Own differs and no listed test runs in it; list every test it
changes", with no test left to list. (v1.py R10, v8.py G1, G2, G4)
Left behind, the helper cannot go later either: "no listed test reaches it" (v11.py X2; main accepts that one).
Way round: write the helper into the set-up first, then remove the class (X4, passes).

### QB99-6, later, H, NEW: a move is refused when the target declares the moved names in another order
gate/bench/rename_pymoves.py:154-163. Exit 2 for two classes in the other order, or a helper that stood below its class and now stands above it.
Main exit 0. A def or a class with a plain body does not depend on the order. (safe.py S7, v3.py) Way round: keep the source's order.
Fix (untried): compare the order of what runs as the module loads only.

### QB99-7, later, H, NEW: a string that equals a helper's name counts as a use of it
rename_pybodies.py `_names_read`. `{"got": ...}["got"]` in an unlisted test refuses a change of the method `got`. (safe.py S12; main exit 0)
Way round: list that test. The message names the file and line.

### QB99-8, later, C, on main too: a standard mixin calls a helper by a made-up name
`class OneTest(ast.NodeVisitor, unittest.TestCase)`: `visit_Name` is weakened, the unlisted test calls `self.visit(...)`. 0 / 0. Broken: FAIL, then OK.
The helper is printed. No real test class has a second base. (c1.py)

### QB99-9, later, C, new row: import_isolated's guard is found, not followed
gate/runner/testreach_reads.py:444. Four guards that do not guard are silent in product code: under another `if`, in a loop over nothing, in a nested
def, and on one part of a joined name. (rs.py) `load` and `_resolves` held.

### QB99-10, later, C, new row: child runs of a test module the row does not see, and testreach.py does not list
The module name appended to the list, or taken from a `for`; `discover -s <tests>`; `-k`; `["python3", "<test file>"]`. (rs.py)

## 3. What held
- QA99-1, -3, -4, -6: the originals and about 40 variants: walrus, global, del, type alias, a def or import below; a split with its own, another or an extra
  member; class-body walrus, star unpacking, nested class, annotation. No false pass. (v3.py, v6.py)
- QA99-2's originals; 13 unittest hooks on a class or a base, the async ones too. QA99-5: refused, exit 2.
- QA99-7: an added or second lookup, or a changed function, behind a past site is refused. A listed past function that already read a moved constant
  would pass (v10.py P1); the real one reads none.
- QA99-8: -m, file path and type(self) / __class__ are reported; the rest is listed in testreach.py. QA99-9: all three misuses reported.
- QA99-10: 40 lines 0.0 s, 300 lines 2.4 s, 2500 lines exit 2. QA99-12: exit 2.
- QA99-11: a class with its set-up goes; a second, aliased, lambda, imported or inherited test in it is refused. (v1.py)
- Safe commits: 8 of 11 pass: new shared helper and import; set-up added; class removed with set-up and import; class and helper moved; copy; re-point;
  one test removed with its helper; helper method renamed. The three refused are QB99-5, -6 and -7.
- Altered real commits: refused W3s-49 (a moved test loses a case, 1), P4-10 (a kept test loses a check, 1), W3s-43 (another support module, 2),
  P2-22 (Scan.waive emptied, 1). P4-7 as it is passes; altered as in QB99-2 it passes too.

## 4. Not checked
- The 121 real commits (yours). real7.py ran the body-change compare alone on 21 of the 25 body changes, not the reach rule.
  Its detector does not count computed names.
- The real commits ran through rename_verdict in one process, each side's files read by `git cat-file --batch`: the command line did not finish in 6 minutes
  under the machine's load.
- testlist on the altered real commits. The rename, re-anchor and string-only groups. The branch's own tests, the planted drivers, CI.
- GitNexus does not hold this branch; I used grep and the source.
