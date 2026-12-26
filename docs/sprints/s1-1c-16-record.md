# S1.1c-16 — sprint record

**Sprint:** S1.1c-16 — a green summary after a re-run, the Mac's lid, and Python 3.15.3 · **Routine:** the lighter routine, one blind review · **Size:** 3 SP as sized against the 2-week cap · **Branch:** `s1-1c-16/integration` (PR #120)
**What to build, how each item is proven and in what order:** [the plan check](s1-1c-16-plan-check.md) · **Process:** [00-sprint-model.md](00-sprint-model.md#7-the-lighter-routine)

*This record holds the owner's decisions at the gates, measured results, the done-done checklist and the retro. Status stays in code and git.*

---

## Decisions at the gates

**The scope and the plan check — the owner, 2026-12-26** ([decisions](decisions.md#owner-decisions-2026-12-26--s11c-16s-scope-before-its-plan-check)): the Linux jobs on the Mac are not taken up now; the runners switch off when the lid shuts; the canary's summary is fixed too; the plan is approved.

## Measured results

*(filled as each acceptance line of [the plan check, §4](s1-1c-16-plan-check.md#4-acceptance) is met)*

## Scope changes

None.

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
Build (G2)   ☐ the lane at T2 ☐ T3 combine-check exit 0
             ☐ conformance cases for every construct shipped or changed — n/a (no construct)
             ☐ tests on the real code ☐ every breaker's red test committed
Review (G3)  ☐ the blind review of item A (QA) ☐ every finding fixed, forwarded (owner consent for blockers) or rejected with reason
Verify (G4)  ☐ T4 strict-gate / CI exit 0, run complete ☐ owner's check passed
             ☐ every acceptance line met by its named proof
Exit (G5)    ☐ one PR, ≤ 100 commits, merged by the owner
             ☐ main CI green on the merge commit
             ☐ sprint record + five-line retro ☐ known issues ☐ sprint-plan §Status line
             ☐ documents reconciled (plan + reasons only) ☐ memory updated
             ☐ worktrees removed ☐ points and duration recorded
             ☐ the row closed in gate/sprints.json as in the plan table (the T2 pin; S1.1c-1)
```

## Retro

*(at close-out)*
