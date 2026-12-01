# S1.1c-12 PR 1 (W1) — QA review

*The blind QA review of W1's combined build in two boxes, each a fresh `qa-expert` agent with a 10-minute box, blind to the architecture review: box 1 on 3ec5e5ac (one-line mutants of sampled rules), box 2 on 520b715a (the areas box 1 did not reach: timing and environment, the shared cases, a break-it). Dispositions: the record and [the owner's rule](../sprints/decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-second-batch) answer 5 (blockers and should-fix fixed now with a test red first; later to S1.1c-15). Condensed as the agents gave them; paths repo-relative.*

**Verdict:** one blocker (WQ2-1), two should-fix, two later; all blockers and should-fix fixed.

Box 1 — mutants of named rules: six killed (the token rule's "renames nothing" in both proofs, whole-word literals, a test function never renamed in both directions, file modes); two survived:
- **WQ-1 — should-fix.** No test refuses a `py` map entry that renames nothing (`py[%d]: %q renames nothing`); removing the check left both proofs' suites green. **Fixed:** a shared invalid-map fixture `py-no-op.json`, red under each proof's mutant; the design note's proving-test cells corrected.
- **WQ-2 — should-fix.** No test puts a literal beside a non-ASCII character that is not a letter (`€`, a no-break space); the Python clause could be dropped unseen and the proofs would disagree. **Fixed:** two shared rule-T cases, red under each proof's mutant; the note's text says "any non-ASCII character".

Box 2:
- **WQ2-1 — blocker (foreign state).** `test_testlist.py`'s git environment was `{**os.environ, **GIT_ENV}`: with `GIT_DIR` or `GIT_INDEX_FILE` set (a hook, `git rebase -x`, a shell) its `git init`/`add`/`commit` acted on that outer repository — shown committing into a stand-in repo. The same copy was in `test_mutate.py` (three) and `test_escapes.py`. **Fixed:** `support.git_env()` drops every inherited `GIT_` variable; `test_an_inherited_git_dir_is_never_written` red first (its sentinel repo received the commit).
- **WQ2-2 — later.** The edit-scope cases' `map.go.json` and `map.py.json` are not checked equal apart from their language entry. **Forwarded** to S1.1c-15.
- **WQ2-3 — later.** No other-files shared case adds a file on the after side. **Forwarded** to S1.1c-15.
- Shared cases: mutating an expectation or a fixture turned both drivers red; no case passes vacuously.
- Not reached in either box: the acceptance lines against the record (the coordinator's, before G4) and a break-it of the combined build (the owner's answer 2 asks one after the layering refactor).
