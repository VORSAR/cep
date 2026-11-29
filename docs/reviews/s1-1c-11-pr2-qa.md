# S1.1c-11 PR 2 — blind QA review (W2's combined build)

*Reviewer: a fresh `qa-expert`, blind (given the diff `a0ea1afa..e501a248` and the spec — the plan check v2's counter-examples (1)–(24), the design note v3, the ground rules — not the coordinator's conclusions), 2026-11-29, within the owner's 10-minute deadline. It ran `gate.runner.tests.test_timing` (29 tests, exit 0), `nets.py --anchors` on the branch (exit 0, `284 nets, 133 retired, 417 plants, 0 stale; 0.75 s`, `GATE_COVERED 1`) and one scratch experiment for W2Q-3. Verdicts on each finding are the coordinator's, in the [record](../sprints/s1-1c-11-record.md).*

**No blocker. 2 should-fix, 3 later.**

## Findings

| Id | Severity | Where | Finding and failure scenario | Fix proposed |
|---|---|---|---|---|
| W2Q-1 | should-fix | `gate/timing.json:27-28` | The seed lacks the overflow tests' "three neighbours" that the plan check §0 item 9 and design §10 name; the record gives no reason. E.g. `TestCloseStopsAnIdleRecorderItGaveUpOn` (`internal/runtime/recorder_stop_internal_test.go:30`) is not listed. | List the three, or record why not. |
| W2Q-2 | should-fix | `gate/proofs/drivers/test_nets_anchors_planted.py:66-111` | Every case is red; none shows the unchanged world green (`covered 1`, `GATE PASSED`). A regression that stales every subtest net would pass the driver, since each case only matches `n1`'s first line. Partly covered by `RealAnchors` over the real tree. | `test_the_unchanged_world_is_green`. |
| W2Q-3 | later | `gate/runner/timing.py:139-152` | The loader accepts overlapping py ids (a module and its own class) and the pkg `internal//playback`. Shown in a scratch world: `planted.flip` and `planted.flip.C` ran each test twice per run and printed the failure twice. A failure still wins over a pass, so nothing hides; double time, duplicate lines. | Refuse an id that is a dotted prefix of another, and an empty path segment. |
| W2Q-4 | later | `gate/proofs/drivers/test_nets_planted.py` (stale, sibling-subtest cases) | `startswith` where the exact line is knowable: `exit 1: net n1 stale: --find occurs 0 times in internal/clock/clock.go, not exactly once`; `exit 1: net n1 escaped: ./internal/clock TestX/a passes with its plant from docs/sprints/x-plants/A.json#0` (the prefix does not check `TestX/a`). Detection is still sound. | Exact lines. |
| W2Q-5 | later | `gate/bench/tests/test_nets.py:800-1130` | No `judge_all`-level test of an invalid plant (counter-example 8) or a timed-out plant (9); only the pure table and `line()`'s formats. The path printing `mutate.details` for an invalid plant (`nets.py:784-785`) is untested. | Two loop tests. |

## Checked and found sound (the reviewer's words, condensed)

The judge over all 50 combinations (expected values written out), stale overriding; unjudged, not run, stale and broken all fail, so an exhausted budget is red. An empty list gives `GATE_COVERED 0`, so no nightly row passes judging nothing. `--judge` catches `Stale` before `Refused`; one control per target at its nets' largest timeout. `stress --timing` matches `id` or `id.` only; a dead run reads "ran N times". `load --timing`: a renamed test "selects no test", a panic "ran fewer", the wall clock "not run"; the load, stress and nets drivers each carry a green case. The timing loader's refusals and its T2 pin. The timing list against item 9 (only the neighbours missing). The seed: 284 + 133 = 417, 0 stale, every retirement with its reason. **All 20 re-anchored nets sampled against their sources: each the same defect re-anchored** (W0-2-0 and -1 move the defect from the regex's `\s*` to a `not t.levels` guard — the same observable defect, judged acceptable). `RealAnchors` bounds CPU, not wall. `Stale` keeps `main`'s exit 2. The rows' budgets.
