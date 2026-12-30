# S4.1b — sprint record

**Sprint:** S4.1b — sequences: the kill switch fires in playback · **Routine:** the full loop · **Size:** 13 SP as sized against the 2-week cap · **Branches:** one `s4-1b/<job>` per pull request
**What to build, how each item is proven and in what order:** [the plan check](s4-1b-plan-check.md) · **The design:** [s4-1-design.md](s4-1-design.md) · **Process:** [00-sprint-model.md](00-sprint-model.md)

*This record holds the owner's decisions at the gates, measured results, the done-done checklist and the retro. Status stays in code and git.*

---

## What the sprint builds

A rule that names one event after another, `every read = … -> egress = … within 5 min`, deploys, matches and alerts, in a replay and live. Examples 01, the agent kill switch, and 08, the session flow, are the two shipped rules that run from here on. With it: the refusal of a condition or a `chain` that reads a step out of its order, three public counters, an `expect` block that fails when an alert could not be made, and the language texts (SPEC revision 16). A group (`and` between steps) and a timed absence (`and not … for`) stay refused by name: the absence is S4.1c's, the group S4.2's.

## Decisions at the gates

**The plan check — the owner, 2026-12-30** ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 21 to 24): approved after two blind reviews. The tests that count the matcher's work move to S4.1c, `UnfiredTimers` counts only alerts that were still waiting for time, and the sprint starts once #138, #140 and #141 are merged. What S4.1b and S4.1c each build was settled the same day (17 to 19), and the design was approved in S4.1a (12).

**During the build — the owner, 2026-12-30:** one agent works on the survey findings beside the jobs (25), and a lost alert fails the `expect` block of every rule, a plain one too (26).

## The pull requests

Each is on `main` directly; [the plan check, §2](s4-1b-plan-check.md#2-the-pull-requests) has what each one tests and which waits for which.

| Pull request | Job | What it holds |
|---|---|---|
| #142, #154 | — | the plan check; the plan after the first reviews, and decisions 25 and 26 |
| #143 | b6 | examples 01 and 08 in their final form, and the baseline's block key for a rule over several streams |
| #144 | b1 | a live run and its replay compared on every counter; three new counters; the verdict of an `expect` block on a lost alert |
| #145 | b2 | the skeleton of `internal/pattern` |
| #146 | b5 | generated logs of sequences, with the reference's results |
| #147 | b3 | E-PAT-007, E-PAT-008 and the language texts |
| #148, #152 | b7, b8 | the registry of pattern cases, 36 rows and 30 |
| #149 | b4 | three functions lifted out of the plain rule's body |
| #150, #157 | b9, b10 | the matcher; its counters, and the events it lets go of |
| #151 | b11 | the plan's pattern body, behind the refusal |
| #155 | b12, its first part | what `UnfiredTimers` counts |
| #153, #156 | — | survey findings, beside the jobs |

Not opened when this record was: the rest of b12 (core, body and partition together), b13 (sequences on, with this record and the marker), b14a and b14b (live runs, and the generated logs compared), b15 (what the break-it leaves, and the close-out).

## Measured results

*(filled as each acceptance line of [the plan check, §3](s4-1b-plan-check.md#3-acceptance) is met)*

## Scope changes

| Date | Change | Who |
|---|---|---|
| 2026-12-30 | an agent for the survey findings, on top of the points | [the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 25 |
| 2026-12-30 | the verdict on a lost alert holds for every rule, not only for one with a sequence | [the owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 26 |

## Findings

| # | From | Severity | Finding | Disposition |
|---|---|---|---|---|

## Done-done

```
Sprint S4.1b — sequences: the kill switch fires in playback · routine: full · SP 13 · cap 2 weeks
Entry (G0)   ☑ plan check approved (the owner, 2026-12-30, 24) ☑ dependencies merged: S4.1a closed, #138, #140 and #141
             ☐ main green (the owner reports it) ☑ fits the cap ☑ test material: making it is b5 to b8
             ☑ plan check reviewed by the architect and by QA ☑ `gate/current-sprint` set, with this record
Design (G1)  ☑ approved in S4.1a (the owner, 2026-12-30, 12)
Build (G2)   ☐ every job at T2 ☐ T4 in CI on every pull request
             ☐ conformance cases for every construct shipped or changed
             ☐ tests on the real code ☐ every breaker's red test committed
Review (G3)  ☐ architecture review of the combined diff: no drift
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

*(at the close)*
