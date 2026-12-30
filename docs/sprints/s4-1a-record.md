# S4.1a — sprint record

**Sprint:** S4.1a — the pattern engine's seams and its evidence · **Routine:** the full loop · **Size:** 9.25 SP as sized against the 2-week cap (5.5 at the opening; 3.75 added by [the owner, 2026-12-30](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design)) · **Branches:** `s4-1/plan`, then one `s4-1a/<job>` per pull request
**What to build, how each item is proven and in what order:** [the plan check](s4-1-plan-check.md), items marked a · **The design:** [s4-1-design.md](s4-1-design.md) · **Process:** [00-sprint-model.md](00-sprint-model.md)

*This record holds the owner's decisions at the gates, measured results, the done-done checklist and the retro. Status stays in code and git.*

---

## Decisions at the gates

**The plan check — the owner, 2026-12-27 and 2026-12-28** ([decisions](decisions.md#owner-decisions-2026-12-27--s41s-plan-check), [decisions](decisions.md#owner-decisions-2026-12-28--s41s-plan-after-an-independent-review)): S4.1 is cut into S4.1a to S4.1d, sequences before missing events; the plan is approved and S4.1a starts, with every job that touches no other job's files run at the same time (13, 14, 16).

**After the blind panel on the design — the owner, 2026-12-30** ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design)): in this sprint, a stream is quiet when its time does not move, a live record dated over an hour ahead is refused, a null test covers its own element only, and the intake's nesting limit leaves room for evidence. In S4.1b, five public numbers, tests that count the work, and an `expect` block that fails on a lost alert. In S4.1d, the shared part of a condition evaluated once. In S5.1, an oversized alert sent again without its evidence.

**G1, the design — the owner, 2026-12-30** ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 9 to 12): approved, after an independent review the owner asked for. With it: the clock of a quiet stream never runs ahead of real time; the validator finds an empty value inside an absence wherever it can turn the result; and how far a record may move the clock ahead is settled before S4.1b starts.

## How it runs

| Step | Jobs, each in its own worktree |
|---|---|
| Opening | the coordinator: the four rows, the marker, this record, the not-built entries |
| Together | the writer's move · the new interface methods and `text_invisibles` · E-IDLE-001 for every pattern rule · the reference's corrections · the blind panel on the design (breaker, challenger, architect) |
| Then | the emission stage and the key per input (after the interfaces, which share a file) · the design after the panel (**G1**) |
| Added on 2026-12-30 | the clock's quiet rule · the refusal of a record dated too far ahead · the null check per element · the intake's nesting limit |
| After G1 | together: `AppendCapture`, then `chain` · the limit on a quiet stream's clock, in the open pull request of the quiet rule · the empty value wherever it can turn the result. Then the close-out |

## Measured results

*(filled as each acceptance line of [the plan check, §7.1](s4-1-plan-check.md#71-acceptance) is met: lines 9, 10 and 11 are this sprint's)*

## Scope changes

| Date | Change | Points | Who |
|---|---|---|---|
| 2026-12-30 | four correctness fixes the panel led to: the clock's quiet rule (1), the refusal of a live record dated more than an hour ahead (1), the null check per element (0.5), the intake's nesting limit (0.25) | +2.75 | [the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 1, 2, 5 and 8 |
| 2026-12-30 | the limit on a quiet stream's clock (0.25); an empty value inside an absence found wherever it can turn the result (0.75) | +1 | [the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 9 and 10 |

## Findings

The blind panel's findings on the design (29 lines, some raised by two reviewers), each with where it went: [the design note](s4-1-design.md#what-the-blind-panel-changed). None is a blocker. A further review before G1, asked for by the owner, read what the panel had changed: no blocker, and its corrections are in the same section of the note.

| # | From | Severity | Finding | Disposition |
|---|---|---|---|---|

## Done-done

```
Sprint S4.1a — the pattern engine's seams and its evidence · routine: full · SP 9.25 · cap 2 weeks
Entry (G0)   ☑ card complete and approved (the plan check; owner, 2026-12-28, 16)
             ☑ dependencies merged, main green (S1.1c-16, #120) ☑ fits the cap, lanes ≤ 8 days
             ☑ plan check reviewed (architect and QA, drafts 2 and 3; an independent review of draft 4) and answered by the owner
             ☑ test material exists, or making it is an item ☑ `gate/current-sprint` set, the opening pull request
Design (G1)  ☑ architecture + the-fool findings resolved ☑ QA testability findings resolved
             ☑ owner decisions recorded ☑ ADRs written for lasting decisions (ADR-0004, ADR-0011 and ADR-0013 annotated)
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
