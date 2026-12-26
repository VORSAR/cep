# S1.1c-16 — plan check (approved by the owner, 2026-12-26)

*Step 0 of [the lighter routine](00-sprint-model.md#7-the-lighter-routine). Drafted read-only against `main` @ 18fc30b2. Every code claim cites `file:line` on that commit; "inferred" marks a reading not proven by a run. The owner's answers so far are in [the decisions](decisions.md#owner-decisions-2026-12-26--s11c-16s-scope-before-its-plan-check). The owner approved the plan as written (answer 5).*

```
Sprint S1.1c-16 — a green summary after a re-run, the Mac's lid, and Python 3.15.3 · routine: lighter, one blind review · SP ≈ 3 as sized · cap 2 weeks
Entry (G0)   ☑ card complete and approved ☑ dependencies merged (S1.1c-13, #114), main green on 18fc30b2 (51984770064)
             ☑ fits the cap, one lane ☑ test material exists, or making it is an item
             ☑ `gate/current-sprint` set to S1.1c-16 as the first commit ☑ answered by the owner (§7)
```

SP as sized: A, the summaries after a re-run, 2 · B, the lid switch, 0.5 · C, Python 3.15.3, 0.5. All inferred.

## 0. What the code and the measurements say that the card did not (read first)

1. **Three Linux runners on the Mac would probably make the gate slower, not faster.** On #114's last run (51983229468) the 14 Linux jobs took 36.2 machine-minutes, side by side at GitHub, and the whole gate 6.0 minutes. Three runners need at least 12.3 minutes for that work at the same speed; the speed of the Mac's cores against GitHub's is not measured. In the three red nightlies of 2026-12-24 to 2026-12-26 every Linux job passed. → The owner does not take the Linux part up now; it is in the [backlog](../product/backlog.md).
2. **A record's run id holds the attempt.** `RUN_ID` is `<run>-<attempt>` (`gate/ci/generate.py:42`), and `_judge` in `gate/runner/summarize.py` calls a record of another run id stale. So downloading an earlier attempt's records is not enough: each job's records must be judged against that job's own attempt. → §1.
3. **GitHub gives the attempt for free.** "Jobs that aren't included keep their outputs from the previous attempt, which the newly run jobs can use" ([GitHub's page on re-runs](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs), read 2026-12-26). A job that reports its attempt as an output therefore tells the summary where its records are. → §1.
4. **GitHub's pages do not say whether an earlier attempt's artifacts can be downloaded in a later one,** nor what a job that lost its runner leaves as its output. → The trial run, first in §5's order. *(Answered, 2026-12-27: they can, and a killed job leaves no output; [the record](s1-1c-16-record.md#measured-results).)*
5. **The footer's wall time would span the pause between two attempts,** because it runs from the first record's start to the last one's end (`build_summary`). → §1.
6. **The canary has the same fault in code of its own:** `canary_summary` and `_job_records` in `gate/runner/main.py` read one attempt for every job. → item A covers both (owner).

## 1. Item A — the summaries after a re-run

**The rule.** Each job's rows are read from the attempt that job last ran in, and from no other.

- **The generator** (`gate/ci/generate.py`): every job that uploads records declares the output `attempt: ${{ github.run_attempt }}`. The summary jobs download `records-<job>-${{ needs.<job>.outputs.attempt }}` and pass `toJSON(needs)` in the environment variable `NEEDS`, as the canary's summary already does.
- **The gate's summary** (`gate/runner/summarize.py`): reads each job's attempt and result from `NEEDS`. `--run-id` becomes the run's id without the attempt, and a record must carry `<run>-<its job's attempt>`.
- **The canary's summary** (`gate/runner/main.py`): `_job_records` takes the job's own attempt.
- **One shared reader** of `NEEDS`, in a new module `gate/runner/attempts.py` (pure, no I/O): `attempts(needs: object, jobs: Sequence[str], current: int) -> dict[str, int | str]`, a job's attempt, or the reason it has none.
- **The footer:** the wall time covers the current attempt's records only; the summed time covers every record used.

**It refuses, and each case is a test that is red first:**

| # | Case | Expected |
|---|---|---|
| 1 | Attempt 2 ran `lint` alone and it passed; the other jobs' records are attempt 1's | green |
| 2 | A job ran again and left no records | red, "missing"; never read from attempt 1 |
| 3 | A job ran again, lost its runner and has no `attempt` output | red, naming the job |
| 4 | A job names an earlier attempt, but its result is not `success` | red: a job that did not pass is always run again, so this cannot be a true reading |
| 5 | An attempt that is not a whole number, is below 1, or is above the current attempt | red |
| 6 | `NEEDS` is missing, is not JSON, or lacks a job of the registry | red |
| 7 | Records of another run or another commit, under the right artifact name | red, "stale" |
| 8 | Two records of one row in the attempt that counts | red, "duplicate" |
| 9 | "Re-run all jobs": attempts 1 and 2 are both complete | green, on attempt 2 alone |
| 10 | Case 1 and case 3 through the canary's summary | as for the gate |

`test_a_job_only_from_an_earlier_attempt_is_stale` in `gate/runner/tests/test_summarize.py` asserts today's behaviour. It becomes cases 1 and 4, and the commit says so.

**Reach** (GitNexus, on 18fc30b2): `build_summary`, `_artifacts`, `_downloads` and `_strict_gate` are LOW. `_canary_summary` is **HIGH** by its module count, with one direct caller; its callers are the workflow generator's own, and the `ci-fresh` row holds the generated files to it.

## 2. Item B — the runners switch off when the lid shuts

The owner's choice. It lives in `~/github-runner/runnerctl.py`, on the Mac and outside this repository, so no gate test covers it; the owner's check does.

- `start` also starts a small watcher, and `stop` ends it. The watcher reads macOS's own lid state (`AppleClamshellState`, readable without a password) every two seconds.
- **Lid shut:** it deletes the repository variable `CEP_MACOS_RUNNER`, so new jobs go to GitHub's machines. **Lid open** for 30 seconds, with the runners online: it sets the variable again.
- `status` prints the lid's state and the watcher's.

**What it does not do** (told to the owner with the question): a job already running still fails. A job already waiting for the Mac keeps waiting, up to GitHub's 24 hours. After either, "Re-run failed jobs" should send the job to GitHub's machines, and item A lets that run turn green; the trial run proves whether the re-run reads the variable again.

**The risk:** macOS may sleep before the variable is deleted. The trial measures it with the lid shut by hand. If sleep wins, the watcher asks macOS for its short delay before sleep; if that fails too, the owner is asked again.

## 3. Item C — Python 3.15.3, and ruff 0.17.8

*(ruff added on 2026-12-27, [the owner](decisions.md#owner-decisions-2026-12-27--s11c-16s-build), 1: a commit of its own, from the same candidate.)*

One commit, as [DEVELOPMENT.md](../development/DEVELOPMENT.md) asks for a bump, made from the canary's own candidate. Both interpreters move to one python-build-standalone release, 3.15.2 → 3.15.3 and a newer build of 3.12.16; the newest release seen on 2026-12-26 is 20261215, for all the platforms the gate uses.

- `tools.json`; the table typed by hand in `gate/toolchain/tests/test_manifest.py`; the Python rows of `gate/toolchain/census.md`; the version in `DEVELOPMENT.md`, in `.claude/agents/python-engineer.md` and in the comments that name it.
- The canary's fixtures keep 3.15.2: they are recorded inputs, not pins.

## 4. Acceptance

| # | Line | Proof |
|---|---|---|
| 1 | A run with one failed job turns green when that job alone is run again and passes | case 1, red first; and one real run on a scratch branch, its id in the record |
| 2 | The summary still refuses what it must | cases 2 to 9, one test each, red first |
| 3 | The canary's summary follows the same rule | case 10, red first |
| 4 | The workflows are the generator's output | `gate/ci/tests/test_generate.py` and the `ci-fresh` row |
| 5 | With the lid shut, a new run's macOS jobs go to GitHub's machines; with it open again, to the Mac | the owner's check: two runs, their ids in the record |
| 6 | The gate runs on CPython 3.15.3, and the weekly canary is green | the pull request's gate run; one canary run started by hand on the branch, after the bump |

## 5. Order, owners and review

One lane, one agent at a time. **0. The trial run** (time box: one hour; a scratch branch, never merged): a small workflow that answers §0's point 4 and whether a re-run reads the repository variable again. If an earlier attempt's artifacts cannot be downloaded, item A stops there and the owner is asked. **1.** Item C, so everything after it runs on the new Python. **2.** Item A, test first (python-engineer). **3.** Item B (the coordinator). **4.** One blind review of item A by the QA agent, which did not build it: the summary decides what counts as green. **5.** One fix round, the owner's check, the merge.

**Owner's check.** *By running:* "Re-run failed jobs" on a red run, then its summary; shut the lid for a minute and open it, with `runnerctl.py status` before and after. *By reading:* the LAW Δ block.

## 6. Risks

1. **A false green.** The summary is the one required check, so a wrong reading of an attempt would let a red pull request through. *Mitigation:* every doubt is red (cases 2 to 8), and the blind review looks for a false green first.
2. **The pull request that changes the summary is judged by the changed summary.** *Mitigation:* the review reads the generated workflow's difference, and the scratch run of line 1 includes one job that really fails and stays red.

## 7. Questions for the owner

Answered on 2026-12-26: the Linux jobs are not taken up now; the runners switch off when the lid shuts; the canary's summary is fixed too.

- **Q1: Is this plan approved?** Three items, about 3 points, the lighter routine with one blind review. → **Approve.** *Answered: approved, 2026-12-26.*
