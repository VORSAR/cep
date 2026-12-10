# S1.1c-13 — sprint record

**Sprint:** S1.1c-13 — the tests' level, home and name · **Routine:** full, no semantics panel ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-plan-check), 1) · **Size:** ≈ 26 SP as sized against the 2-week cap · **Branch:** `s1-1c-13/integration` (PR #82)
**What to build and how each item is proven:** [the plan check §12](s1-1c-13-plan-check.md#12-the-card) · **How it runs:** [the plan check §1](s1-1c-13-plan-check.md#1-routine-shape-waves) · **Process:** [00-sprint-model.md](00-sprint-model.md)

*This record holds the plan check, the owner's decisions at the gates, every proof as it is made, the done-done checklist and the retro. Status stays in code and git.*

---

## Plan check (step 0)

The full plan is [s1-1c-13-plan-check.md](s1-1c-13-plan-check.md) (v2), drafted read-only from `main` @ 6072b817.
- **Blind reviews of v1** ([architecture](../reviews/s1-1c-13-plan-check-architecture.md): 2 blockers, 8 should-fix, 5 later; [QA](../reviews/s1-1c-13-plan-check-qa.md): 1 blocker, 13 should-fix, 3 later). The three blockers: merges and removals had no proof, though [2026-11-20's decision 4](decisions.md#owner-decisions-2026-11-20--s11c-7s-plan-check) requires one; the move proof compared only the moved code, so a move could drop goleak, a stress row or a helper's meaning; a split empties a coarse stress id in `gate/timing.json` silently. Every finding is dispositioned in v2's §10.
- **What the plan did not know at first** (§0): almost no end-to-end scenarios exist (one whole file and parts of four); the import law forbids most of the moves v1 planned (`conformance` is public-only, runtime's tests import no other internal package, G6-31's test lives in playback by that law); 27 Python test modules import another test module; S1.1c-12's rate puts the Go renames past 100 commits in one pull request.
- **The measurement behind §0:** six read-only agents against a GitNexus index of the sprint tree, one JSON line per test file or finding (531 test files, 4,803 tests; 701 finding rows; 16,132 references outside the tests); the coordinator re-checked the strongest claims by hand and by a run (`io/inmemory` 97.1 % → 88.2 % without its five app-driven tests), and both reviewers re-derived the counts. The JSON lines seed the classification table's first columns.

## Decisions at the gates

**The plan check — the owner, 2026-12-04** ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-plan-check); twelve answers, ten as recommended): the full loop without the semantics panel; one sprint in four pull requests; semantics and document checks that need internal packages stay there; `io/inmemory`'s app-driven tests and the two replay tests stay as unit tests; **all 169 G7 comment findings in tests fixed here (≠ R)**; names with sprint ids as data renamed; **the coordinator re-anchors `gate/nets.json` (≠ R)**; runtime's tests may import parser, validate and plan; G6-31 closed; copies across packages stay; the scenario package gets the root's checks.

**During W0 — the owner, 2026-12-04** ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table); three answers, two as recommended): **the findings that change a test's body are done here, each with a plant proof in its own commit (≠ R)**; `conformance/` gets the root's goleak and nightly race checks; every history id in a test comment is fixed (about 845 lines, a rough scan). The size grows from ≈ 26 to ≈ 31 SP (inferred); W0's commit plan says whether a pull request must be cut again.

**During W0, the second batch — the owner, 2026-12-04** ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table-the-second-batch); seven answers, all as recommended): pytests floors move in the same commit through integer `edits`; `TestRatePurgeStartsFreshAnchor` to plan with `internal/clock` in plan's test imports; history ids in test failure messages and labels fixed as string edits; PR 3 cut in two if its plan passes 85 commits; the weaker race test removed (carried-G2-111 reversed); the `test_semantics.py` comment commit kept; the proofs wrapper's tests in one `gate/proofs/tests/test_row.py`.

**Comments PR and table reviews — the owner, 2026-12-04** ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-comments-pr-and-the-table-reviews); five answers, all as recommended): production comments' history ids fixed here too; comment commits squashed per package; the comment fixes in their own (fifth) PR now; validate, event and plan gain goleak and a 20-run nightly race row; PR 4 may be cut in two.

**W3 floors and the wider early W1 — the owner, 2026-12-04** ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-w3-floors-and-the-wider-early-w1); two answers, both as recommended): W3's lanes stay parallel and the coordinator moves each pytests floor as it picks their commits; the coordinator's first W1 commits (goleak and nightly race rows for conformance, the scenario package, validate, event and plan) and lane TS start before G1.

**Design re-review and the sprint's size — the owner, 2026-12-04** ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-re-review-and-the-sprints-size); four answers, all as recommended): one sprint, with TG split into TG-a and TG-b and TP into TP and TL; every body change carries a plant; `executor.py` and `test_semantics.py` lose their history ids; the merged comments branch is deleted.

**G1 questions, the first batch — the owner, 2026-12-04** ([decisions](decisions.md#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch); eight answers, seven as recommended): every kept assertion beside changed code planted; **G3-164 rewritten with 23 plants (≠ R)**; the dry run a sample plus negative rows, its branches pushed; naming rules 11–14 and the level rule approved; five name forms and 124 topics; the four W1 test modules renamed; about 50 data-named constants renamed.

**G1 passed — 2026-12-05** (the owner's rule: no blocker after the last fix; [decisions](decisions.md)): the design note v6.1 after five blind review rounds (v1–v5 architecture and QA; a narrow check of v6's four blocker fixes; its one blocker N1 fixed in v6.1 by the owner's answer). Every blocker went to the owner; the should-fix findings are fixed in the note. Lasting rules: docs/development/naming.md (rules 11–14) and testing.md ("Where a test lives"), approved at G1.

**Outside the sprint, the same day:** the 15 `golangci-lint` entries of `tools/allowlists/vulns.json` (expiry 2026-12-14) are not renewed now; upstream's latest release is still v2.15.0.

**At G0 — 2026-12-04:** the marker commit 579511a3; main's CI green on #81's merge 6072b817 (the owner's report).

## How it runs

As [the plan check §1](s1-1c-13-plan-check.md#1-routine-shape-waves): W0 (the table, its commit plan and the design note; G1) → W1 (TG, TP, TS) and its break-it → PR 1 (#82) → the dry run → W2 (six lanes) and W2s → PR 2, PR 3 → S4, W3 (five lanes) and W3s → PR 4. Up to six agents at once.

## Measured results

*(filled as the waves land: each acceptance line's proof, as a number)*

- **The new nightly race rows' walls** (20 race runs of one package, the first nightly on the branch, run 47351544949; the local provisional walls in brackets): race-stress-conformance 16.9 s (5.7), race-stress-validate 60.8 s (89), race-stress-event 981.9 s (776), race-stress-plan 25.3 s (42). Each go timeout is at least 3 × its wall: event's rises from 39m to 50m (timeout_s 3180); the others keep 5m (480). The run's `pytests` job was never given a macOS runner (GitHub's capacity notice), so its failed jobs were re-run.

## Test material

*(filled in W0 and W1: the table, the maps, the planted cases)*

## Scope changes

- **2026-12-04, during W0** ([owner](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table)): in — the findings that change a test's body (about 20, each with a plant proof), every history id in test comments (about 845 lines, beyond the 169 G7 ids), `conformance/`'s goleak and nightly race checks. Size ≈ 26 → ≈ 31 SP (inferred); nothing moved out.
- **2026-12-04, during W0, the second batch** ([owner](decisions.md#owner-decisions-2026-12-04--s11c-13s-w0-table-the-second-batch)): in — history ids in test failure messages and table labels (string edits); the table counts 68 body changes, not about 20. Size ≈ 31 → ≈ 35 SP (inferred); PR 3 may be cut in two before its wave.
- **2026-12-04, the comments PR and table reviews** ([owner](decisions.md#owner-decisions-2026-12-04--s11c-13s-comments-pr-and-the-table-reviews)): in — history ids in production comments (from S1.1c-15); goleak and nightly race rows for validate, event and plan; a fifth pull request for the comment fixes. S1.1c-15 shrinks by the production comments.

- **2026-12-04, design re-review** ([owner](decisions.md#owner-decisions-2026-12-04--s11c-13s-design-re-review-and-the-sprints-size)): W1 measured at ≈ 20 SP (plan ≈ 6); the sprint ≈ 35 → ≈ 49 SP (inferred); TG and TP split before they start; in — the history ids of `docs/language/checks/executor.py` and `test_semantics.py`.
- **2026-12-06, the scope-down** ([owner](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built)): out — the ledger's enforcement (the plant runner's proof mode, the whole-table mode, the committed tests table), the tools' break-it and the dry run; in — a pilot lane (G1), the coordinator's re-run of every commit's proof and listing per pull request, a no-production-change check per pull request; PR 1 squashed by tool area; the refactor is 307 commits in five pull requests. Not built and listed: `testlist`'s wider Python listing (`docs/language/checks/test_semantics.py`), the Python proof's judgement of a literal's `test` key (`testlist` names a wrong one as a lost subtest), the commit order of maps in the re-anchor pairs.

## Findings

The plan check's are in [its §10](s1-1c-13-plan-check.md#10-reviews-of-this-plan-check).

| # | From | Severity | Finding | Disposition |
|---|---|---|---|---|

## Done-done

```
Sprint S1.1c-13 — the tests' level, home and name · routine: full, no panel · SP ≈ 26 · cap 2 weeks
Entry (G0)   ☑ card complete and approved (the plan check §12; decisions 2026-12-04)
             ☑ dependencies merged, main green (S1.1c-12 merged #66, #69, #73, close-out #74; main green on 6072b817, the owner's report)
             ☑ fits the cap, lanes ≤ 8 days (≈ 26 SP; four pull requests)
             ☑ plan check reviewed (architect, QA) and answered by the owner
             ☑ test material exists, or making it is an item (the table and the tools are W0/W1 items)
             ☑ `gate/current-sprint` set, the first commit (579511a3)
Design (G1)  ☑ architecture + the-fool findings resolved ☑ QA testability findings resolved
             ☑ owner decisions recorded ☐ ADRs written for lasting decisions (none written: the lasting rules are naming.md and testing.md; the owner to confirm at G5)
Build (G2)   ☐ every lane at T2 ☐ T3 combine-check exit 0
             ☐ conformance cases for every construct shipped or changed
             ☐ tests on the real code ☐ every breaker's red test committed
Review (G3)  ☐ architecture review of the combined diff: no drift
             ☐ QA break-it run ☐ every finding fixed, forwarded (owner consent for blockers) or rejected with reason
Verify (G4)  ☐ T4 strict-gate / CI exit 0, run complete ☐ owner's check passed
             ☐ every acceptance line met by its named proof
Exit (G5)    ☐ four PRs (the owner's choice), ≤ 100 commits each, merged by the owner
             ☐ main CI green on the merge commit
             ☐ sprint record + five-line retro ☐ known issues ☐ sprint-plan §Status line
             ☐ documents reconciled (plan + reasons only) ☐ memory updated
             ☐ worktrees removed ☐ points and duration recorded
             ☐ the row closed in gate/sprints.json as in the plan table (the T2 pin; S1.1c-1)
```

## Retro

*(at G5)*
