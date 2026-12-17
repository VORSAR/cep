# S1.1c-13 PR #100 — blind QA re-check of the fixes

*The short blind check of the fixes for [#100's review](s1-1c-13-pr100-qa.md), at c938d012c, 2026-12-17, by a fresh reviewer. Letters as in that review. Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

**Reviewed:** c938d012c, the 22 commits after 4980404f6. "main" below is cf5520f11's tool, built beside it.

## 1. Merge answer
**Fix QC-1 and QC-2 first, then merge. R 0, H 6, C 5.** Those two are new: main refuses them and this branch accepts them. The other H findings are on main too. Of the C findings, QC-8 and QC-9 are new.
All twelve QG2 repros are closed. cep's own tests at c938d012c hold none of the code below.

"FAIL then PASS" is go test before and after the commit: the moved or the staying test stopped checking.
Fixture: module example.com/m, TestA moves from p to q. Every case below is exit 0 here. No suggested fix has been tried.

## 2. Findings

### QC-1 blocker, H, NEW: a path given to t.Chdir, t.Setenv or f.Add counts as a message
- Where: testmoves_byname.go, textArgs, `case "testing"`: it returns every argument of every function of package testing but Run. From the QG2-12 fix.
- Repro (bin/o2.py CH1, CH1b, SE, SE2, FA). p/testdata/cfg/bad.txt stays behind:
  - `t.Chdir("testdata/cfg"); if prod.HasBad() { t.Fatal("ran") }`
  - `t.Setenv("CFG", "testdata/cfg"); if prod.FromEnv() { t.Fatal("ran") }`
  - `f.Add("testdata/cfg/bad.txt")` with a fuzz body that opens its argument
- Branch exit 0, FAIL then PASS. Main exit 2 ("reads p/testdata/cfg ... does not take testdata with it"), or exit 1 for "./sub". os.Setenv with the same text is refused on both.
- H: t.Chdir and t.Setenv with a testdata path are ordinary Go. cep has no t.Chdir; its t.Setenv calls set PATH and TMPDIR only.
- Fix: name the message functions (Error, Errorf, Fatal, Fatalf, Log, Logf, Skip, Skipf) instead of excluding Run.

### QC-2 blocker, H, NEW: production that opens the folder by os.DirFS or a command does not count as opening a file
- Where: testmoves_byname.go, opensFile: it knows openedArgs and fileLibraries, not os.DirFS, exec.Command or Cmd.Dir. So "testdata/cfg" in the moved test is plain text and stays equal.
- Repro (bin/o3.py PF1, PF2, PF4, PF5, PF8): `if prod.Has("testdata/cfg") { t.Fatal("ran") }`, where Has does `fs.Stat(os.DirFS(d), "bad.txt")`, or sets `c.Dir = d`, or runs `exec.Command("ls", d)`.
- Branch exit 0, FAIL then PASS. Main exit 2 on all five. With os.Open in Has (PF3) both refuse.
- H: cep's tools have this shape (tools/archcheck/startupfx/load.go:106, `cmd.Dir = dir`). That package also calls parser.ParseFile, and its fixtures are copied to a temporary folder, so I count no R. I read that and did not plant a move there.
- Fix: count directoryFuncs, exec.Command and exec.CommandContext in opensFile. Or keep main's rule that "testdata/...", "./..." and "../..." are paths unless the code only compares or prints them.

### QC-3 blocker, H, main too: a write through a slice of a shared array is not seen
- Where: testmoves_writes_alias.go, mentioned: it stops at a name whose type holds no reference, and `tbl[:]` takes the array's address.
- Repro (bin/w2.py Y4; bin/w3.py Z1 to Z5): `var tbl = [2]int{1, 1}`; TestA does `s := tbl[:]; s[0] = 2`. Also copy(tbl[:], ...), binary.BigEndian.PutUint32(tbl[:], ...), slices.Sort(tbl[:]), a helper given tbl[:], and an array field of a shared struct.
- Exit 0 on both, FAIL then PASS. `p := &tbl` is refused (Z6).
- cep: none of the 165 package-level variables of its test files is an array that a test slices.
- Fix: in mentioned, treat a SliceExpr over an array as `&` is treated.

### QC-4 blocker, H, main too: a shared fake behind an interface hides its writer
- Repro (bin/w2.py X1 to X4, X6; bin/w3.py Z14; bin/w1.py W3): `var shared = env{clk: &fake{1}}` with clk an interface of the test file; TestA calls shared.clk.Add(1); TestB reads shared.clk.Now(). Also a constructor, a String method that counts, and a production type behind a test file's interface or constraint.
- Exit 0 on both, FAIL then PASS. The same variable with its own type (Z16), or with production's interface (Z15), is refused.
- Where, as I read it: testmoves_writes_read.go, variable, does not list the type an initialiser makes, so the fake's methods are never judged. testmoves_writes_alias.go, given, returns at once for a test file's interface, so production's methods behind it are not either.
- cep: no shared fake in its test files today.
- Fix: list the types an initialiser names, and judge the production methods an interface of a test file may run.

### QC-5 blocker, H, main too: what a visitor hands to its callback is not followed
- Repro (bin/w1.py V1 to V4, V6; bin/w2.py X8; bin/w3.py Z10): `reg.Each(func(b *prod.Box) { b.N = 2 })` on a shared reg. Also prod.Walk(reg, f), reg.Each(prod.Set), a map of slices, production running the function in its own field, and a generic test helper `each(tbl, f)`.
- Exit 0 on both, FAIL then PASS. A production function over a flat map with a literal callback is refused (V5).
- Where: bindLiterals looks at arguments one level deep and never at the receiver; runsGiven returns at once for the module's own functions.
- Fix: for a call that is given a function, pass all that the receiver and the other arguments hold to the function's parameters.

### QC-6 blocker, H, main too: production that reads its own working directory
- Repro (bin/o1.py CH2, CH3, CH5; bin/o2.py CD5; bin/m1.py TM2): the test calls production that runs os.Stat("bad.txt"), os.Getwd, or a command with no Dir. TM2 is the same from a TestMain.
- Exit 0, FAIL then PASS. Main's tool accepts all five too.
- cep's production calls no os.Getwd. This is close to your known limit for os.Args, so it may belong on that list.

### QC-7 blocker, C, main too: a shared error changed through a local, a wrap or production
- Repro (bin/w1.py E1, E2, E4; bin/w2.py Y9): `err := errX; if e, ok := err.(*myErr); ok { e.n = 2 }`; errors.As of fmt.Errorf("%w", errX). Exit 0 on both, FAIL then PASS. Without the local it is now refused, and main accepts it (E0, E5).
- Y9 is close to your known limit on errors in production. Fix: let a local that takes an error variable hold it.

### QC-8 should-fix, C, NEW: two functions that open a path are not listed
- exec.LookPath("./bad.sh"), exec.LookPath("testdata/...") and os.Chown("./bad.txt", ...) (bin/o2.py LP, LP2, CW). Branch exit 0, FAIL then PASS; main exit 1 or 2. Fix: add them, and os.Lchown, to openedArgs.

### QC-9 should-fix, C, NEW: text edited in code that opens another file by name
- bin/o1.py ED: `want := "bad.txt"` becomes `"../p/bad.txt"` and is only compared. Exit 0, FAIL then PASS. Main exit 1. In code that opens nothing it is refused here too (ED2).

### QC-10 should-fix, C, main too: os.Setenv in a moved test
- bin/w2.py Y12: TestA sets a variable and never clears it; TestB checks only when it is set. Exit 0 on both, FAIL then PASS.

### QC-11 later, C: the order row misses an ignored file outside every package
- bin/row3.py ignout2: TestA writes ../out.log, which git ignores; TestB needs it and is slower. Row exit 0, GATE_COVERED 1. The module's text says ignored files are no finding unless a run is seen writing them, so this is documented in part.

## 3. What held
- **Repros:** QG2-1 to -5 and -8 to -10 refused; -6, -7 and -11 red; -12 as decided (a dot, an unchanged "./bad" and a left-behind go:generate line pass; the edited one is refused). testlist passes TL4 (a plain loop), which astequal now refuses.
- **Unexported names:** nine variants refused. **Commands:** CD1 to CD4, CD6 and CD7 refused. **Extra methods:** one added by the commit and one from an embedded type refused. **TestMain:** os.Executable and PkgPath refused.
- **File names:** _a_test.go, .a_test.go, a_test_js.go and a production _windows.go refused; a_unix_test.go accepted, rightly.
- **Safe moves:** seven ordinary ones exit 0. Main refuses two of them (S2, S6).
- **Real moves:** W2s-34, W2s-3, W2s-61 and W2s-46 exit 0. Seven wrong copies of W2s-34, -3 and -61 refused.
- **Order row:** numbers in names, lost or extra subtests, a skipped subtest, an example that leans, a suite run twice, a hidden name, a file in another package or in an ignored folder: all red. A clean package with changing subtest names is green. KILL of the process, KILL of its group, and TERM each left no process and no folder.
- **Documented and as described:** a plain loop (loop) and a subtest name that differs in numbers only (swap) pass.

## 4. Not checked
- All 249 real commits and the whole order row, as you asked. Older cep commits for the code of QC-1 to QC-5: I looked at c938d012c only.
- testlist and the order row on the new cases. A package of over 60 tests in the row (my case did not compile).
- A real Linux machine, -race, the planted proofs, the law and registry entries, and the repository's own test suites.
- Any suggested fix.
- GitNexus and the memory bank: I used neither. I searched decisions.md and the docs by text for recorded limits and found none that cover these.
