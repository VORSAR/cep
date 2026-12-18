# S1.1c-13 PR #108 — blind QA review, addendum

*The addendum to [the blind QA review of #108](s1-1c-13-pr108-qa.md): the same reviewer's re-run on the pinned Python build, with the worktree still at cac19d1ab, 2026-12-17. Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

**The merge answer stands.** Yes, after QE-1 and QE-2 are fixed, or with the owner's consent to forward them. Findings are still R 2, H 2, C 3. My first report otherwise holds, with the corrections below.

**The build.** My first run used `python-3.15.2-285a6b924713`, the wrong one. I reran on `python-3.15.2-f29fe3f13c4f`, with the worktree still at cac19d1ab. No exit code changed. None of my results was a red test caused by the interpreter or the toolchain check.

## Rerun on the right build
| What | Here | Main |
|---|---|---|
| Old repros and my own in-memory shapes (12 scripts) | same as before | same as before |
| QE-1, `check = check`, command line | 0 | 0 |
| QE-1 on the real tree (`ROWS`, 33 tests listed) | 0 | 0 |
| QE-2, `ta.want()`, command line | 0 | 0 |
| QE-3, import in a class body, command line | 0 | 0 (in memory) |
| QE-4, real `Main` test, all 9 tests listed | 1 | 0 |
| QE-6, product code that computes the name, in memory | 0 | 0 |

- **QE-1's loss is confirmed again:** with `render_canary` broken, the unlisted `Canary` test goes from FAIL to OK.
- **The trial fix gives the same results:** it closes all ten QE-1 forms and the two QE-2 forms B1 and B2, but not QE-3. I have not run it on the `ta.want()` form, the real tree or the real commits.

## Corrections to the first report
- **Old repros on main:** the three command-line repros I marked "not rerun" (QB99-1, -2 and -3) all exit 0 on main. Here they exit 1, 2 and 1.
- **Run time of W3s-70:** I had no figure for this branch. It is 42.6 s of CPU here and 41.0 s on main, both exit 0. Run time is still unchanged.
- **"20 ordinary changes" should be 19.** In case 20 of q7.py my own edit changed both tests, so its refusal on both sides is correct. No finding depends on it.
- **One rule broken:** in the first run, two heavy commands overlapped for about a minute (`alone.py` and the W3s-70 timing). The W3s-70 figures above come from the rerun, with no other heavy command of mine running.

## Not rerun on the right build
- The P4-7 and P2-22 timings.
- The scans of the real code: `hist.py`, `reexp.py`, `reexp2.py` and `alone.py`.
- `both.py`, which is my evidence that the other eight tests in QE-4 are refused too.

The worktree is unchanged and none of my processes is running. The rerun ended about two minutes past the 40-minute box.
