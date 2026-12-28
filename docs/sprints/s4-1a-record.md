# S4.1a — sprint record

**Sprint:** S4.1a — the pattern engine's seams and its evidence · **Routine:** the full loop · **Size:** 5.5 SP as sized against the 2-week cap · **Branches:** `s4-1/plan`, then one `s4-1a/<job>` per pull request
**What to build, how each item is proven and in what order:** [the plan check](s4-1-plan-check.md), items marked a · **The design:** [s4-1-design.md](s4-1-design.md) · **Process:** [00-sprint-model.md](00-sprint-model.md)

*This record holds the owner's decisions at the gates, measured results, the done-done checklist and the retro. Status stays in code and git.*

---

## Decisions at the gates

**The plan check — the owner, 2026-12-27 and 2026-12-28** ([decisions](decisions.md#owner-decisions-2026-12-27--s41s-plan-check), [decisions](decisions.md#owner-decisions-2026-12-28--s41s-plan-after-an-independent-review)): S4.1 is cut into S4.1a to S4.1d, sequences before missing events; the plan is approved and S4.1a starts, with every job that touches no other job's files run at the same time (13, 14, 16).

## How it runs

| Step | Jobs, each in its own worktree |
|---|---|
| Opening | the coordinator: the four rows, the marker, this record, the not-built entries |
| Together | the writer's move · the new interface methods and `text_invisibles` · E-IDLE-001 for every pattern rule · the reference's corrections · the blind panel on the design (breaker, challenger, architect) |
| Then | the emission stage and the key per input (after the interfaces, which share a file) · the design after the panel (**G1**) |
| After G1 | `AppendCapture`, then `chain`; the close-out |

## Measured results

*(filled as each acceptance line of [the plan check, §7.1](s4-1-plan-check.md#71-acceptance) is met: lines 9, 10 and 11 are this sprint's)*

## Scope changes

None.

## Findings

| # | From | Severity | Finding | Disposition |
|---|---|---|---|---|

## Done-done

```
Sprint S4.1a — the pattern engine's seams and its evidence · routine: full · SP 5.5 · cap 2 weeks
Entry (G0)   ☑ card complete and approved (the plan check; owner, 2026-12-28, 16)
             ☑ dependencies merged, main green (S1.1c-16, #120) ☑ fits the cap, lanes ≤ 8 days
             ☑ plan check reviewed (architect and QA, drafts 2 and 3; an independent review of draft 4) and answered by the owner
             ☑ test material exists, or making it is an item ☑ `gate/current-sprint` set, the opening pull request
Design (G1)  ☐ architecture + the-fool findings resolved ☐ QA testability findings resolved
             ☐ owner decisions recorded ☐ ADRs written for lasting decisions
Build (G2)   ☐ every lane at T2 ☐ T3 combine-check exit 0 (T4 in CI holds it)
             ☐ conformance cases for every construct shipped or changed
             ☐ tests on the real code ☐ every breaker's red test committed
Review (G3)  ☐ architecture review of the combined diff: no drift
             ☐ QA break-it run ☐ every finding fixed, forwarded (owner consent for blockers) or rejected with reason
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

*(at the close)*
