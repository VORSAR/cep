# S4.1b-2 — sprint record

**Sprint:** S4.1b-2 — the engine keeps its promises at its edges · **Routine:** the full loop · **Size:** 10 SP · **Branches:** one `s4-1b-2/<job>` per pull request
**What to build, how each item is proven and in what order:** [the plan check](s4-1b-2-plan-check.md) · **Process:** [00-sprint-model.md](00-sprint-model.md)

*This record holds the owner's decisions at the gates, measured results, the done-done checklist and the retro. Status stays in code and git.*

---

## What the sprint fixes

Seventeen faults that a code review found around the sequences of S4.1b: in a replay, at the inputs, and when an app or the engine stops. [The plan check, §1](s4-1b-2-plan-check.md#1-why-and-what-the-sprint-fixes) has each one with what was seen of it.

## Decisions at the gates

**The code review's faults — the owner, 2027-01-01 and 2027-01-02** ([decisions](decisions.md#owner-decisions-2027-01-01--the-faults-the-code-review-of-s41b-found), 1 to 6): this sprint comes before S4.1c, with up to six agents at once; `cepio.OpeningSource`; one report from every successful `Stop`; outputs dated outside the years 0 to 9999 in S4.1c; emoji codes in a pull request of their own; a stop that a source merely noticed is no source error.

**The plan check — the owner, 2027-01-02:** approved, after an architecture and a QA review and five rounds with the independent reviewer, and #177 merged by the owner ("approved, merged 177. go parallel").

## The pull requests

Each is on `main` directly; [the plan check, §2](s4-1b-2-plan-check.md#2-the-pull-requests) has the files, the order and who reviews what.

| Pull request | Job | What it holds |
|---|---|---|
| #177 | — | the plan check, the owner's answers, the row in the sprint plan |

## Measured results

*(filled as each acceptance line of [the plan check, §4](s4-1b-2-plan-check.md#4-acceptance) is met)*

## Scope changes

| Date | Change | Who |
|---|---|---|
| 2027-01-02 | F39, a normal stop that reports a source error, found by the plan's architecture review | [the owner](decisions.md#owner-decisions-2027-01-01--the-faults-the-code-review-of-s41b-found), 6 |

## Findings

The findings of the plan's reviews are in [the plan check, §8](s4-1b-2-plan-check.md#8-where-the-reviews-findings-went).

| # | From | Severity | Finding | Disposition |
|---|---|---|---|---|

## Done-done

```
Sprint S4.1b-2 — the engine keeps its promises at its edges · routine: full · SP 10 · cap 2 weeks
Entry (G0)   ☑ plan check approved (the owner, 2027-01-02) ☑ dependencies merged: S4.1b closed, #176
             ☑ main green (`6baf2e60f`, and the nightly on the commit before it) ☑ fits the cap ☑ test material: each job writes its own
             ☑ plan check reviewed by the architect and by QA ☑ `gate/current-sprint` set, with this record
Design (G1)  ☑ in the plan check, §3: agreed with the independent reviewer, tried once as a throw-away
Build (G2)   ☐ every job at T2 ☐ T4 in CI on every pull request
             ☐ tests on the real code ☐ every fault's red test committed
Review (G3)  ☐ blind review of P1, P4a, P4b, P6a, P6b, P6c ☐ architecture review of the combined diff: no drift
             ☐ QA break-it run ☐ every finding fixed, forwarded (the owner's consent for the worst) or rejected with reason
Verify (G4)  ☐ T4 strict-gate / CI exit 0, run complete ☐ owner's check passed
             ☐ every acceptance line met by its named proof
Exit (G5)    ☐ every PR of the plan check's list, ≤ 100 commits each, merged by the owner
             ☐ main CI green on the merge commit
             ☐ sprint record + five-line retro ☐ known issues ☐ sprint-plan §Status line
             ☐ documents reconciled (plan + reasons only) ☐ memory updated
             ☐ worktrees removed ☐ points and duration recorded
             ☐ the row closed in gate/sprints.json as in the plan table
```

## Retro
