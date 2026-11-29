# S1.1c-11 PR 2 — blind architecture review (W2's combined build)

*Reviewer: a fresh `architect-reviewer`, blind (given the diff `a0ea1afa..e501a248` and the spec — the plan check v2, the design note v3, decisions.md — not the coordinator's conclusions), 2026-11-29, within the owner's 10-minute deadline. Read-only; no GitNexus queries (deadline); no gate run. Verdicts on each finding are the coordinator's, in the [record](../sprints/s1-1c-11-record.md).*

**No blocker. 6 should-fix, 6 later.**

## Findings

| Id | Severity | Where | Finding and failure scenario | Fix proposed |
|---|---|---|---|---|
| W2A-1 | should-fix | `gate/bench/nets.py:704-712` | `_compile_check`'s per-entry fallback (after a package's `check_compiled` raised `Stale`) catches only `mutate.Stale`; each per-entry call re-runs `go list`; a failure or `LIST_TIMEOUT_S` there raises a plain `mutate.Refused`, which neither `judge_all` nor `_judge_main` (catches `Internal`, `OSError`) catches. One stale net in a package plus a transient `go list` on the retry: the nightly dies with a traceback, exit 1, no summary, no `GATE_COVERED`, no `unjudged` verdicts. | Catch `Refused` in the per-entry loop (`unjudged`, "does not list"), or one `go list` per package with a shared cache. |
| W2A-2 | should-fix | `gate/bench/nets.py:836` | `nets.py` calls `mutate._git_ok`, a private name, across modules. | A public helper, or `nets.py` runs `git rev-parse` itself. |
| W2A-3 | should-fix | `gate/bench/nets.py:653` | `ARGS = argparse.Namespace(race=False, cpu=None)` relies on which fields `mutate.run_go` reads today; a later field read crashes the nightly on its first control (`AttributeError`), caught only by tests through the real `run_one`. | A public run-options value in `mutate` used by both. |
| W2A-4 | should-fix | `gate/bench/nets.py:392-399` | `_pkg` copies `mutate.entry`'s package rule (`./` stripping, else the first file's directory): the T2 anchors and the nightly can drift (a false stale or a false clean). | One `mutate.pkg_of(spec)` for both. |
| W2A-5 | should-fix (inferred) | `gate/registry.json` row `nets`; the budget pin | The only full-list wall is the owner's Mac, 886 s; no CI wall yet; the pin checks `budget + 300 <= timeout_s` and the largest group, never the total against the budget. A runner 2–3× slower lands at 1800–2700 s: growth pushes the row to the flaky edge (`not run` fails). | Record the burn-in's walls; pin `budget >=` k × the slowest CI wall, as W1's floor pins. |
| W2A-6 | should-fix (inferred) | `gate/runner/stress.py` `_verdict` | A listed test that skips is not a pass (`0/20`): a timing-list test that skips on Linux makes the stress row red every night. | Confirm the skip rule, or give a skip its own failure line. |
| W2A-7 | later | `gate/bench/nets.py:524-526` | `_check` tells "is not tracked" from other `Stale`s by its message suffix; a text change silently drops check 2's early return (check 3 still catches it). | A `Stale` subclass or attribute. |
| W2A-8 | later | `gate/bench/nets.py:345` | `_TEST_FUNC` is a regex needing `(\w+ \*testing\.T)`: an aliased `testing` import or extra spaces read as a false stale. | — |
| W2A-9 | later | `nets.py` `judge_all` via `mutate.entry` | A dirty working tree gives `net X broken: <path> differs from HEAD`; "broken" names a malformed entry, so the cause misleads (the Makefile says commit first). | A refusal of its own, or a clean-tree check up front. |
| W2A-10 | later | `gate/registry.json` row `load` | `scope ["prod", "test"]`; design §10 says `["test"]` (scope classes are names only). | Record or align. |
| W2A-11 | later (inferred) | rows `load`, `stress`, `nets` | All `exclusive: false`: a local `--tier nightly` without `--job` runs `load`'s hogs beside `nets` and `stress`. Safe in CI (a job each). | — |
| W2A-12 | later | `gate/bench/load.py` `_entry` | Each entry's `-timeout` is the remaining wall less 60 s: a hang in the first entry spends the whole wall and leaves every later entry `not run` (as §10 designs; loud, but one hang hides the night's list). | — |

## Checked and found sound (the reviewer's words, condensed)

`Stale(Refused)` keeps `mutate.main`'s output byte-identical; the eight sites match v3; `changes_from` is the one rule for both halves, D6's reader keeping messages identical. The judge maps every (control × plant × expect); only caught and passes pass, so no overrun, timeout, invalid or unjudged run passes vacuously. D7's coverage is consistent across the four list rows. The budget is checked before each run (`t + 120 + 30`, doubled for a subtest); the control takes its group's largest timeout. SIGTERM: `Terminated` passes `except (Internal, OSError)`, the worktree is removed, `verdicts.txt` is line-buffered. Output order is deterministic. `load --timing` and `stress --timing` follow §10. `load`, `stress` and `nets` each have a nightly job (caps 83, 47, 83 min). PR CI: `nets-anchors` adds 1–6 s to T2's lint job; the proofs job ≈ 240 → 243 s with 48 drivers. `make nets` runs only `--tier nightly --job nets`.
