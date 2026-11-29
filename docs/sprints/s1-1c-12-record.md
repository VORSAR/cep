# S1.1c-12 — sprint record

**Sprint:** S1.1c-12 — the production names · **Routine:** full, no semantics panel ([decisions](decisions.md#owner-decisions-2026-11-29--s11c-12s-plan-check), 1)
**What to build and how each item is proven:** [the plan check §12](s1-1c-12-plan-check.md#12-the-card) · **How it runs:** [the plan check §1](s1-1c-12-plan-check.md#1-routine-shape-waves) · **Process:** [00-sprint-model.md](00-sprint-model.md)

*This record holds the plan check, the owner's decisions at the gates, every proof as it is made, the done-done checklist and the retro. Status stays in code and git.*

---

## Plan check (step 0)

The full plan is [s1-1c-12-plan-check.md](s1-1c-12-plan-check.md) (v2), drafted read-only from `main` @ 798a92f5.
- **Blind reviews of v1** ([architecture](../reviews/s1-1c-12-plan-check-architecture.md), [QA](../reviews/s1-1c-12-plan-check-qa.md)): one blocker shared by both — the proof compared only Go and Python syntax, so a rename commit could change a law, net or golden file unexamined — and QA's other, a renamed method linked across the module's edge and Python's dataclass fields and printed class names; every finding dispositioned in v2's §10.
- **What the plan did not know at first** (§0):
  - the rename proof Appendix A requires was never built: `astequal` keys declarations by name, so a rename is unequal by construction;
  - a name's spelling cannot tell the right declaration from the wrong one (`Raw` on two types; `Table.Snapshot` beside the type `Snapshot`), and three type assertions compile whatever a method is called — one of them on the embedder's writer;
  - the standard library's type checker covers the module and all 29 test variants with no new dependency, in seconds (`go list -export -deps -test` 2 s; `go test -list` 10 s cold, 964 top-level tests);
  - 35 findings carry a part that is not a rename; at least 56 of the 284 live nets name something the renames change.
- **The measurement behind §0:** three read-only agents, one JSON line per finding (230), GitNexus first and `git grep` where the graph had no answer; the coordinator checked a sample of the strongest claims and both reviewers re-derived the counts. The JSON lines seed the rename table's first columns in W0.

## Decisions at the gates

**The plan check — the owner, 2026-11-29** ([decisions](decisions.md#owner-decisions-2026-11-29--s11c-12s-plan-check); seven answers, all as recommended): the full loop without the semantics panel; a naming guide first; a type-resolved rename proof that examines every changed file, Appendix A's syntactic map replaced and annotated; renames, splits, moves and unexports, the other parts forwarded to S1.1c-15 (G6-31 to S1.1c-13); each lane re-anchors its own nets (a narrow exception to ground rule 17); the public names answered at G1 as one list; the card approved, G0 started.

**At G0 — 2026-11-29:** main's CI green on #64's merge 24b97361 (the owner's report); on #65's docs-only merge 798a92f5 the owner reports.

## Done-done

```
Sprint S1.1c-12 — the production names · routine: full, no semantics panel · SP ≈ 25 (inferred) · cap 2 weeks
Entry (G0)   ☑ card complete and approved (the plan check §12; the owner's answers)
             ☑ dependencies merged, main green (S1.1c-11 merged, #63–#65; main's CI on 24b97361 green, the owner's report; on 798a92f5 the owner reports)
             ☑ fits the cap, lanes ≤ 8 days (§1, §12: four waves, the largest lane ≈ 6 SP)
             ☑ plan check reviewed (architect, QA) and answered by the owner
             ☑ test material exists, or making it is an item (the table, the maps and every proof's cases are W0/W1 items, §6–§7)
             ☑ `gate/current-sprint` set, the first commit (cfa2fca5; the record opened after it)
Design (G1)  ☐ architecture + the-fool findings resolved ☐ QA testability findings resolved
             ☐ owner decisions recorded (the guide, the word index, the public list) ☐ ADRs written for lasting decisions
Build (G2)   ☐ every lane at T2 ☐ T3 combine-check exit 0 (before each integration push for a PR)
             ☐ conformance cases for every construct shipped or changed — n/a (no construct)
             ☐ tests on the real code ☐ every breaker's red test committed
             ☐ the break-it of the proof on PR 1's combined build, every planted change exit 1 or 2
Review (G3)  ☐ architecture review of each PR's combined build: no drift
             ☐ QA break-it run ☐ every finding fixed, forwarded (owner consent for blockers) or rejected with reason
Verify (G4)  ☐ T4 strict-gate / CI exit 0, run complete ☐ the pinned proofs over every commit of each PR ☐ `make nets` exit 0 on each rename PR
             ☐ owner's check passed ☐ every acceptance line met by its named proof
Exit (G5)    ☐ three PRs, ≤ 100 commits each, merged by the owner
             ☐ main CI green on the merge commits
             ☐ sprint record + five-line retro ☐ known issues ☐ sprint-plan §Status line
             ☐ documents reconciled (plan + reasons only) ☐ memory updated
             ☐ worktrees removed ☐ points and duration recorded
             ☐ the row closed in gate/sprints.json as in the plan table (the T2 pin; S1.1c-1)
```

## Proofs as made

*Each proof goes in as it is made (sprint model §10).*

**G0 — 2026-11-29, on 3e759dcc** (the marker moved, so the `proofs` row ran alone before the next gate: [§10 rule](00-sprint-model.md#10-the-quality-bar) of 2026-11-12):
- T2 `make check` exit 0 (run 20261129T125609Z-95c12d, wall 238.6 s).
- `--tier T4 --job proofs` exit 0 (run 20261129T130008Z-066350; `proofs` covered 48, 256.5 s).
