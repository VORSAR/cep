# S1.1c-16 — sprint record

**Sprint:** S1.1c-16 — a green summary after a re-run, the Mac's lid, and Python 3.15.3 · **Routine:** the lighter routine, one blind review · **Size:** 3 SP as sized against the 2-week cap · **Branch:** `s1-1c-16/integration` (PR #120)
**What to build, how each item is proven and in what order:** [the plan check](s1-1c-16-plan-check.md) · **Process:** [00-sprint-model.md](00-sprint-model.md#7-the-lighter-routine)

*This record holds the owner's decisions at the gates, measured results, the done-done checklist and the retro. Status stays in code and git.*

---

## Decisions at the gates

**The scope and the plan check — the owner, 2026-12-26** ([decisions](decisions.md#owner-decisions-2026-12-26--s11c-16s-scope-before-its-plan-check)): the Linux jobs on the Mac are not taken up now; the runners switch off when the lid shuts; the canary's summary is fixed too; the plan is approved.

**During the build — the owner, 2026-12-27:** ruff moves to 0.17.8 with Python 3.15.3 ([decisions](decisions.md#owner-decisions-2026-12-27--s11c-16s-build), 1). The canary is red while any pinned tool has a newer release, so Python alone could not meet acceptance line 6. Later that day the owner ended the sprint in favour of the engine ([decisions](decisions.md#owner-decisions-2026-12-27--s11c-16s-build), 2): items B and C stay, item A goes to the backlog.

## Measured results

*(filled as each acceptance line of [the plan check, §4](s1-1c-16-plan-check.md#4-acceptance) is met)*

**The trial run** (51989888795, three attempts, each after the first by "Re-run failed jobs"; a scratch branch, deleted). It answers §0's point 4 and the question on the variable:

| Question | What the run showed |
|---|---|
| Can a later attempt download an earlier one's artifacts? | Yes. Attempt 3 read one job's records from attempt 1 and another's from attempt 2, each by the attempt the job's own output names |
| What does a job that ran again leave when it does not finish? | Stopped by its time limit: result `cancelled`, its output names the new attempt. Its runner killed: result `cancelled` and no output at all |
| Does a re-run read the repository variable again? | Yes. The variable was deleted between attempts 1 and 2, and the job moved from the machine it named to the fallback |
| Can GitHub's list of jobs tell which attempt a job ran in? | No. It gives attempt 3 for a job that ran only in attempt 1; the job's output keeps 1 |

**The lid watcher** (item B) is in `~/github-runner/runnerctl.py` and running since 2026-12-27. Eight tests against a pretend lid pass, and its call that sets and deletes a variable was tried on a throwaway one. The real lid was shut in the night of 2026-12-27: the watcher's log has new jobs going to GitHub's machines at 00:20:36, one second before the Mac slept (00:20:37 in its power log), and coming back at 08:18:49. One second is a narrow margin; when sleep wins, the watcher makes the switch the next time the Mac wakes for a moment (inferred).

**The pins** (item C): Python 3.15.2 → 3.15.3 and 3.12.16's build 20261201 → 20261215 (f3ed8d8c), ruff 0.17.6 → 0.17.8 (3dc0dc42). `tools.json` equals the canary's tested candidate byte for byte; each commit passed T2, 33 of 33 records. On the branch the gate is green (52046761145, 16 of 16 jobs), and so is the canary (52046757173, 17 of 17). ruff's output forms are the same, and it finds nothing new in the tree.

## Scope changes

- 2026-12-27: ruff 0.17.6 → 0.17.8 joins item C ([owner](decisions.md#owner-decisions-2026-12-27--s11c-16s-build), 1). Nothing moves out; the size stays 3 SP.
- 2026-12-27: item A, the summaries after a re-run (2 SP), moves out to the backlog ([owner](decisions.md#owner-decisions-2026-12-27--s11c-16s-build), 2). Acceptance lines 1 to 4 go with it, and so does the blind review, which was for item A. The sprint closes at 1 SP.

## Findings

| # | From | Severity | Finding | Disposition |
|---|---|---|---|---|

## Done-done

```
Sprint S1.1c-16 — a green summary after a re-run, the Mac's lid, and Python 3.15.3 · routine: lighter, one blind review · SP 3 · cap 2 weeks
Entry (G0)   ☑ card complete and approved (the plan check; owner, 2026-12-26, 5)
             ☑ dependencies merged, main green (S1.1c-13, #114; 51984770064 on 18fc30b2) ☑ fits the cap, one lane
             ☑ plan check answered by the owner; its reviews n/a (lighter)
             ☑ test material exists, or making it is an item (the trial run) ☑ `gate/current-sprint` set, the first commit (62939802)
Design (G1)  n/a (lighter)
Build (G2)   ☑ the lane at T2 (20261226T183605Z-34a182, 20261226T184501Z-6094e3) ☑ T3 combine-check exit 0 (T4, which holds T3's rows, in CI: 52046761145 on 3dc0dc42)
             ☑ conformance cases for every construct shipped or changed — n/a (no construct)
             ☑ tests on the real code (the pin test, red first) ☑ every breaker's red test committed — n/a (no breaker)
Review (G3)  ☑ the blind review — n/a (it was for item A, which left) ☑ findings: one, forwarded (the fast parity check, backlog)
Verify (G4)  ☑ T4 strict-gate / CI exit 0, run complete (52046761145 on 3dc0dc42)
             ☐ owner's check: the LAW Δ block (tools.json, the marker, the sprint rows), given with the merge of #120
             ☑ acceptance lines: 1 to 4 left with item A; 5 by the watcher's log and the power log, without a run started while the lid was shut; 6 by the gate's run and the canary 52046757173, started by hand on 3dc0dc42: 17 of 17 jobs, no upgrade left, no break
Exit (G5)    ☐ one PR (#120), ≤ 100 commits, merged by the owner
             ☐ main CI green on the merge commit (the owner reports it)
             ☑ sprint record + five-line retro ☑ known issues (none) ☑ sprint-plan §Status line
             ☑ documents reconciled (plan + reasons only) ☑ memory updated
             ☐ worktrees removed (the integration worktree, after the merge) ☑ points and duration recorded (1 SP; 2026-12-26 to 2026-12-27)
             ☑ the row closed in gate/sprints.json as in the plan table (the T2 pin; S1.1c-1)
```

## Retro

1. **Worked — the trial run before any code.** One hour's box answered what GitHub's pages leave open, and the answers are kept for whoever takes item A up.
2. **Worked — the canary's candidate as the source of the pins.** The bump was the tested file, byte for byte.
3. **Missed — the sprint's worth against the engine was not asked at its start.** It was placed before S4.1 on 2026-12-17; the owner cut it twice within a day.
4. **Friction — the Linux part was planned without a measurement.** One look at a run's job times showed that it would slow the gate.
5. **Change next sprint.** Before a sprint that is not about the engine, the plan check's first question is whether it runs at all.
