# S1.1c-12 PR 2 (W2) — QA review

*The blind QA review of W2's combined build (`90f9f503..s1-1c-12/w2` at fb1415a9, before W2 was rebased onto main), by a fresh `qa-expert` agent with a 15-minute box, blind to the architecture review. Its question: can a rename have changed what a test checks, or hidden a stale reference, while every proof stayed green? Dispositions: [the owner's answers](../sprints/decisions.md#owner-decisions-2026-12-02--s11c-12s-w2-review-and-fix-round) and the fix round ([record](../sprints/s1-1c-12-record.md)).*

**Verdict:** no blockers; one should-fix, three later. No rename changed what a test checks.

**Checked:** every test that reads a name at run time — the Go stack-frame matchers (`rsRouters`, `rsSelectAt`, `ldParked`/`ldInWait`, the recorder's), reflect walkers, and every Python `patch`/`setattr`/`getattr`/`hasattr`/`__name__` call with a quoted name — sees no renamed name; every `kept` entry against its own map's old names; every wrap and re-flow (no string value a test or net compares changed); all 284 nets (find/replace occur once, the 40 patch nets apply with the project's own applier; the 10 re-anchored nets keep their mutants); no test function renamed or lost.

- **WQ3-1 — should-fix.** L3-3 kept four failure messages naming the renamed function (`"diverge = %q …"`), while other lanes renamed theirs as literals. **Owner:** rename them now; **fixed** in L3-3 as literals.
- **WQ3-2 — later.** L3-6 keeps `internal/text/testdata/gen_invisibles.py`'s docstring naming `text.UnicodeTables`. **Rejected for W2:** the pinned proof refuses any edit to a golden's generator in a rename commit ("a golden is regenerated only with its test named"); **forwarded** to S1.1c-15, to change with the golden.
- **WQ3-3 — later.** Comments still naming renamed objects: `expect_engine_faults_test.go:13`, `tools/astequal/golden.go:323`, `tools/archcheck/main.go:328-330`. **Fixed** in L3-3, L4-1 and L4-3.
- **WQ3-4 — later.** Some `kept` entries' `context` text predates an edit an earlier commit made to the same line. **Rejected (no change):** each map is proven against its own parent, so its context is the text as it stood then; the record says so.

**Not covered (time box):** building each mutant and running its test (T4's nets job does); comparing `go test -list` output before and after (`testlist.py` does, per commit).
