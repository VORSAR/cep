# Owner decisions — complex-events-engine

**What this is:** the dated record of every owner decision that changed the plan, the scope or a design, oldest first. Moved word for word from [sprint-plan.md](sprint-plan.md) §5 on 2026-11-06; the section headings are unchanged, so their anchors are too. A sprint's record says which decisions it carried out, and its design note applies them. A changed decision is annotated in place, never rewritten ([ground rule 4](../ground-rules.md)).

**Read only what you need.** Use the index to jump to one section. Before a sprint's plan check, read the sections its card and the previous sprint's record cite, not the whole file. In the moved text, "§5" means this file, a card anchor means [sprint-plan.md](sprint-plan.md) (open cards) or [history.md](history.md) (closed cards).

**Adding a decision:** append a section "Owner decisions, YYYY-MM-DD — <occasion>" at the end, numbered, with "≠ R" where the answer differs from the recommendation, and add its row to the index.

## Index

| Date | Occasion |
|---|---|
| 2026-11-01 | [Phase 1 architecture ratification](#owner-decisions-2026-11-01--phase-1-architecture-ratification) |
| 2026-11-01 | [foundation adversarial review (gate red-team + consistency review)](#owner-decisions-2026-11-01--foundation-adversarial-review-gate-red-team--consistency-review) |
| 2026-11-01 | [Phase 1 decomposition (scoping choices; the decomposition as a whole is not yet approved)](#owner-decisions-2026-11-01--phase-1-decomposition-scoping-choices-the-decomposition-as-a-whole-is-not-yet-approved) |
| 2026-11-02 | [decomposition review (architecture + QA reviews of v1)](#owner-decisions-2026-11-02--decomposition-review-architecture--qa-reviews-of-v1) |
| 2026-11-02 | [decomposition approval](#owner-decisions-2026-11-02--decomposition-approval) |
| 2026-11-02 | [answered ahead of S1.1's plan check](#owner-decisions-2026-11-02--answered-ahead-of-s11s-plan-check) |
| 2026-11-02 | [recalibration (v3)](#owner-decisions-2026-11-02--recalibration-v3) |
| 2026-11-02 | [S1.1a plan check (G0)](#owner-decisions-2026-11-02--s11a-plan-check-g0) |
| 2026-11-02 | [the Vorsar name (during S1.1a-1's design step)](#owner-decisions-2026-11-02--the-vorsar-name-during-s11a-1s-design-step) |
| 2026-11-02 | [S1.1a-1 design review (toward G1)](#owner-decisions-2026-11-02--s11a-1-design-review-toward-g1) |
| 2026-11-03 | [S1.1a-1 review and break-it (step 7)](#owner-decisions-2026-11-03--s11a-1-review-and-break-it-step-7) |
| 2026-11-03 | [S1.1a-2 plan check (G0)](#owner-decisions-2026-11-03--s11a-2-plan-check-g0) |
| 2026-11-04 | [S1.1b slimmed (toward engine code)](#owner-decisions-2026-11-04--s11b-slimmed-toward-engine-code) |
| 2026-11-04 | [S1.2 cut to the model kernel and spec rev 3](#owner-decisions-2026-11-04--s12-cut-to-the-model-kernel-and-spec-rev-3) |
| 2026-11-04 | [S2.1, the parser: participle v2 (≠ ADR-0002's goyacc)](#owner-decisions-2026-11-04--s21-the-parser-participle-v2--adr-0002s-goyacc) |
| 2026-11-04 | [S2.2a runs in full](#owner-decisions-2026-11-04--s22a-runs-in-full) |
| 2026-11-04 | [S2.2a's gate shapes](#owner-decisions-2026-11-04--s22as-gate-shapes) |
| 2026-11-04 | [S2.2a closed; S2.2b's plan check](#owner-decisions-2026-11-04--s22a-closed-s22bs-plan-check) |
| 2026-11-04 | [S2.2b's design](#owner-decisions-2026-11-04--s22bs-design) |
| 2026-11-04 | [S2.2b closed; S3.1's plan check](#owner-decisions-2026-11-04--s22b-closed-s31s-plan-check) |
| 2026-11-04 | [S3.1-1's clock (after two architecture reviews)](#owner-decisions-2026-11-04--s31-1s-clock-after-two-architecture-reviews) |
| 2026-11-04 | [S3.1-2's plan check](#owner-decisions-2026-11-04--s31-2s-plan-check) |
| 2026-11-04 | [S3.1-2's design (after the architecture review)](#owner-decisions-2026-11-04--s31-2s-design-after-the-architecture-review) |
| 2026-11-04 | [S3.1-2's break-it](#owner-decisions-2026-11-04--s31-2s-break-it) |
| 2026-11-05 | [S3.2a's plan check](#owner-decisions-2026-11-05--s32as-plan-check) |
| 2026-11-05 | [S3.2a-1's design (after the architecture review)](#owner-decisions-2026-11-05--s32a-1s-design-after-the-architecture-review) |
| 2026-11-05 | [S3.2a-1's break-it](#owner-decisions-2026-11-05--s32a-1s-break-it) |
| 2026-11-05 | [S3.2a-2's plan check](#owner-decisions-2026-11-05--s32a-2s-plan-check) |
| 2026-11-05 | [S3.2a-2's break-it](#owner-decisions-2026-11-05--s32a-2s-break-it) |
| 2026-11-05 | [the nightly build and CI's coverage](#owner-decisions-2026-11-05--the-nightly-build-and-cis-coverage) |
| 2026-11-05 | [branch protection](#owner-decisions-2026-11-05--branch-protection) |
| 2026-11-05 | [S3.2a-2's design (after the architecture review)](#owner-decisions-2026-11-05--s32a-2s-design-after-the-architecture-review) |
| 2026-11-06 | [S3.2b's plan check](#owner-decisions-2026-11-06--s32bs-plan-check) |
| 2026-11-06 | [S3.2b-1's design (after the architecture review)](#owner-decisions-2026-11-06--s32b-1s-design-after-the-architecture-review) |
| 2026-11-06 | [S3.2b-1's review and break-it](#owner-decisions-2026-11-06--s32b-1s-review-and-break-it) |
| 2026-11-06 | [the docs restructure](#owner-decisions-2026-11-06--the-docs-restructure) |
| 2026-11-06 | [the code graph re-indexes itself](#owner-decisions-2026-11-06--the-code-graph-re-indexes-itself) |
| 2026-11-06 | [S3.2b-2's plan check](#owner-decisions-2026-11-06--s32b-2s-plan-check) |
| 2026-11-06 | [S3.2b-2's design (after the architecture review)](#owner-decisions-2026-11-06--s32b-2s-design-after-the-architecture-review) |
| 2026-11-06 | [S3.2b-2's review and break-it](#owner-decisions-2026-11-06--s32b-2s-review-and-break-it) |
| 2026-11-06 | [the open items after S3.2b-2](#owner-decisions-2026-11-06--the-open-items-after-s32b-2) |
| 2026-11-06 | [S3.2c's plan check](#owner-decisions-2026-11-06--s32cs-plan-check) |
| 2026-11-07 | [S3.2c's review and break-it](#owner-decisions-2026-11-07--s32cs-review-and-break-it) |
| 2026-11-07 | [S3.2c's close-out](#owner-decisions-2026-11-07--s32cs-close-out) |
| 2026-11-07 | [S3.3's plan check](#owner-decisions-2026-11-07--s33s-plan-check) |
| 2026-11-07 | [S3.3-1's design (after the panel)](#owner-decisions-2026-11-07--s33-1s-design-after-the-panel) |
| 2026-11-08 | [S3.3-1's review and break-it](#owner-decisions-2026-11-08--s33-1s-review-and-break-it) |
| 2026-11-08 | [S3.3-1's close-out](#owner-decisions-2026-11-08--s33-1s-close-out) |
| 2026-11-08 | [S3.3-2's plan check](#owner-decisions-2026-11-08--s33-2s-plan-check) |
| 2026-11-09 | [cep-vscode's findings VSC-F1 to VSC-F4](#owner-decisions-2026-11-09--cep-vscodes-findings-vsc-f1-to-vsc-f4) |
| 2026-11-09 | [after PR #25's merge](#owner-decisions-2026-11-09--after-pr-25s-merge) |
| 2026-11-09 | [after PR #26's merge](#owner-decisions-2026-11-09--after-pr-26s-merge) |
| 2026-11-09 | [after PR #27's merge: merged fix branches](#owner-decisions-2026-11-09--after-pr-27s-merge-merged-fix-branches) |
| 2026-11-09 | [S3.3-2's design, after the panel](#owner-decisions-2026-11-09--s33-2s-design-after-the-panel) |
| 2026-11-10 | [S3.3-2's review and break-it](#owner-decisions-2026-11-10--s33-2s-review-and-break-it) |
| 2026-11-10 | [S3.3-2's close-out](#owner-decisions-2026-11-10--s33-2s-close-out) |
| 2026-11-10 | [after PR #29's merge: merged close-out docs branches](#owner-decisions-2026-11-10--after-pr-29s-merge-merged-close-out-docs-branches) |
| 2026-11-10 | [S1.1c's scope, before its plan check](#owner-decisions-2026-11-10--s11cs-scope-before-its-plan-check) |
| 2026-11-11 | [S1.1c-1's plan check](#owner-decisions-2026-11-11--s11c-1s-plan-check) |
| 2026-11-11 | [S1.1c-1's design, after the reviews](#owner-decisions-2026-11-11--s11c-1s-design-after-the-reviews) |
| 2026-11-11 | [during S1.1c-1's build](#owner-decisions-2026-11-11--during-s11c-1s-build) |
| 2026-11-11 | [S1.1c-1's fix round](#owner-decisions-2026-11-11--s11c-1s-fix-round) |
| 2026-11-11 | [the recorder flake found at S1.1c-1's T2](#owner-decisions-2026-11-11--the-recorder-flake-found-at-s11c-1s-t2) |
| 2026-11-11 | [the GitNexus hook](#owner-decisions-2026-11-11--the-gitnexus-hook) |
| 2026-11-11 | [the left-running flake at S1.1c-1's T4](#owner-decisions-2026-11-11--the-left-running-flake-at-s11c-1s-t4) |
| 2026-11-11 | [S1.1c-1's close-out](#owner-decisions-2026-11-11--s11c-1s-close-out) |
| 2026-11-11 | [the rest of S1.1c, cut in two](#owner-decisions-2026-11-11--the-rest-of-s11c-cut-in-two) |
| 2026-11-12 | [S1.1c-2's plan check](#owner-decisions-2026-11-12--s11c-2s-plan-check) |
| 2026-11-12 | [S1.1c-2's design, after the reviews](#owner-decisions-2026-11-12--s11c-2s-design-after-the-reviews) |
| 2026-11-12 | [the left-running flake's root (S1.1c-1-1)](#owner-decisions-2026-11-12--the-left-running-flakes-root-s11c-1-1) |
| 2026-11-12 | [S1.1c-2's review and break-it](#owner-decisions-2026-11-12--s11c-2s-review-and-break-it) |
| 2026-11-12 | [S1.1c-2's close-out](#owner-decisions-2026-11-12--s11c-2s-close-out) |
| 2026-11-12 | [S1.1c-3's plan check](#owner-decisions-2026-11-12--s11c-3s-plan-check) |
| 2026-11-12 | [S1.1c-3's design, after the reviews](#owner-decisions-2026-11-12--s11c-3s-design-after-the-reviews) |
| 2026-11-13 | [during S1.1c-3's build](#owner-decisions-2026-11-13--during-s11c-3s-build) |
| 2026-11-13 | [S1.1c-3's review and break-it](#owner-decisions-2026-11-13--s11c-3s-review-and-break-it) |
| 2026-11-13 | [S1.1c-3's close-out](#owner-decisions-2026-11-13--s11c-3s-close-out) |
| 2026-11-13 | [S1.1c-4's plan check](#owner-decisions-2026-11-13--s11c-4s-plan-check) |
| 2026-11-13 | [S1.1c-4's design, after the reviews](#owner-decisions-2026-11-13--s11c-4s-design-after-the-reviews) |
| 2026-11-13 | [during S1.1c-4's build](#owner-decisions-2026-11-13--during-s11c-4s-build) |
| 2026-11-13 | [S1.1c-4's review and break-it](#owner-decisions-2026-11-13--s11c-4s-review-and-break-it) |
| 2026-11-14 | [S1.1c-4's owner's check](#owner-decisions-2026-11-14--s11c-4s-owners-check) |
| 2026-11-14 | [S1.1c-4's close-out](#owner-decisions-2026-11-14--s11c-4s-close-out) |
| 2026-11-14 | [the proof-world speed-up's measurement](#owner-decisions-2026-11-14--the-proof-world-speed-ups-measurement) |
| 2026-11-14 | [the proof-world speed-up's design reviews](#owner-decisions-2026-11-14--the-proof-world-speed-ups-design-reviews) |
| 2026-11-14 | [S1.1c-5's plan check](#owner-decisions-2026-11-14--s11c-5s-plan-check) |
| 2026-11-14 | [S1.1c-5's design, before its reviews](#owner-decisions-2026-11-14--s11c-5s-design-before-its-reviews) |
| 2026-11-14 | [S1.1c-5's design, after the reviews](#owner-decisions-2026-11-14--s11c-5s-design-after-the-reviews) |
| 2026-11-14 | [during S1.1c-5's W0](#owner-decisions-2026-11-14--during-s11c-5s-w0) |
| 2026-11-14 | [four known issues placed](#owner-decisions-2026-11-14--four-known-issues-placed) |
| 2026-11-14 | [during S1.1c-5's W1](#owner-decisions-2026-11-14--during-s11c-5s-w1) |
| 2026-11-14 | [during S1.1c-5's W2](#owner-decisions-2026-11-14--during-s11c-5s-w2) |
| 2026-11-14 | [S1.1c-5's review and break-it](#owner-decisions-2026-11-14--s11c-5s-review-and-break-it) |
| 2026-11-15 | [S1.1c-5's T4: a flake found](#owner-decisions-2026-11-15--s11c-5s-t4-a-flake-found) |
| 2026-11-15 | [S1.1c-5's close-out](#owner-decisions-2026-11-15--s11c-5s-close-out) |
| 2026-11-15 | [S1.1c-6's scope, before its plan check](#owner-decisions-2026-11-15--s11c-6s-scope-before-its-plan-check) |
| 2026-11-15 | [S1.1c-6's plan check](#owner-decisions-2026-11-15--s11c-6s-plan-check) |
| 2026-11-15 | [S1.1c-6 re-cut after the spike](#owner-decisions-2026-11-15--s11c-6-re-cut-after-the-spike) |
| 2026-11-16 | [S1.1c-6's design (G1)](#owner-decisions-2026-11-16--s11c-6s-design-g1) |
| 2026-11-16 | [during S1.1c-6's lane V: E-GRAPH-001 reached from source](#owner-decisions-2026-11-16--during-s11c-6s-lane-v-e-graph-001-reached-from-source) |
| 2026-11-17 | [during S1.1c-6's lane R](#owner-decisions-2026-11-17--during-s11c-6s-lane-r) |
| 2026-11-18 | [during S1.1c-6's lane R, sub-lane R2b](#owner-decisions-2026-11-18--during-s11c-6s-lane-r-sub-lane-r2b) |
| 2026-11-18 | [a refactor's large slowdown triggers an architecture review](#owner-decisions-2026-11-18--a-refactors-large-slowdown-triggers-an-architecture-review) |
| 2026-11-18 | [the architecture review of lane E's walkers and scanner](#owner-decisions-2026-11-18--the-architecture-review-of-lane-es-walkers-and-scanner) |
| 2026-11-18 | [during S1.1c-6's lane R, sub-lane R3c](#owner-decisions-2026-11-18--during-s11c-6s-lane-r-sub-lane-r3c) |
| 2026-11-18 | [the review of (*Decoder).value, and the scanner's \\u cost](#owner-decisions-2026-11-18--the-review-of-decodervalue-and-the-scanners-u-cost) |
| 2026-11-19 | [the scanner's string reader: the variant](#owner-decisions-2026-11-19--the-scanners-string-reader-the-variant) |
| 2026-11-19 | [during S1.1c-6's lane Q](#owner-decisions-2026-11-19--during-s11c-6s-lane-q) |
| 2026-11-19 | [the review of lane P's encoder, recorder and replay path](#owner-decisions-2026-11-19--the-review-of-lane-ps-encoder-recorder-and-replay-path) |
| 2026-11-19 | [the gate's process runner](#owner-decisions-2026-11-19--the-gates-process-runner) |
| 2026-11-19 | [S1.1c-6's review and break-it](#owner-decisions-2026-11-19--s11c-6s-review-and-break-it) |
| 2026-11-19 | [S1.1c-6's T4 and the owner's check](#owner-decisions-2026-11-19--s11c-6s-t4-and-the-owners-check) |
| 2026-11-20 | [S1.1c-6's close-out](#owner-decisions-2026-11-20--s11c-6s-close-out) |
| 2026-11-20 | [S1.1c-7's survey](#owner-decisions-2026-11-20--s11c-7s-survey) |
| 2026-11-20 | [S1.1c-7's plan check](#owner-decisions-2026-11-20--s11c-7s-plan-check) |
| 2026-11-20 | [S1.1c-7's design (G1)](#owner-decisions-2026-11-20--s11c-7s-design-g1) |
| 2026-11-21 | [S1.1's pull requests](#owner-decisions-2026-11-21--s11s-pull-requests) |
| 2026-11-21 | [S1.1c-7's PR 1 review](#owner-decisions-2026-11-21--s11c-7s-pr-1-review) |
| 2026-11-21 | [main's red nightly and PR 1's CI](#owner-decisions-2026-11-21--mains-red-nightly-and-pr-1s-ci) |
| 2026-11-21 | [after PR #52 and #53 merged](#owner-decisions-2026-11-21--after-pr-52-and-53-merged) |
| 2026-11-22 | [CI coverage](#owner-decisions-2026-11-22--ci-coverage) |
| 2026-11-22 | [G2-24's code lists](#owner-decisions-2026-11-22--g2-24s-code-lists) |
| 2026-11-22 | [the recorder's starvation and C7's timing](#owner-decisions-2026-11-22--the-recorders-starvation-and-c7s-timing) |
| 2026-11-22 | [PR 2's remaining steps](#owner-decisions-2026-11-22--pr-2s-remaining-steps) |
| 2026-11-22 | [the MVP-first re-plan](#owner-decisions-2026-11-22--the-mvp-first-re-plan) |
| 2026-11-22 | [ruff 0.17.6](#owner-decisions-2026-11-22--ruff-0176) |
| 2026-11-22 | [PR 2's review](#owner-decisions-2026-11-22--pr-2s-review) |
| 2026-11-22 | [the Drain fix's design](#owner-decisions-2026-11-22--the-drain-fixs-design) |
| 2026-11-22 | [the starvation fix under load](#owner-decisions-2026-11-22--the-starvation-fix-under-load) |
| 2026-11-25 | [PR 2's re-check](#owner-decisions-2026-11-25--pr-2s-re-check) |
| 2026-11-25 | [the Python builds 20261124](#owner-decisions-2026-11-25--the-python-builds-20261124) |
| 2026-11-25 | [W3's start](#owner-decisions-2026-11-25--w3s-start) |
| 2026-11-27 | [PR 3's review](#owner-decisions-2026-11-27--pr-3s-review) |
| 2026-11-27 | [the names before the pattern engine](#owner-decisions-2026-11-27--the-names-before-the-pattern-engine) |
| 2026-11-27 | [S1.1c-11's plan check](#owner-decisions-2026-11-27--s11c-11s-plan-check) |
| 2026-11-28 | [S1.1c-11's design (G1)](#owner-decisions-2026-11-28--s11c-11s-design-g1) |
| 2026-11-28 | [S1.1c-11's PR 1 review](#owner-decisions-2026-11-28--s11c-11s-pr-1-review) |
| 2026-11-29 | [S1.1c-11's PR 2 review](#owner-decisions-2026-11-29--s11c-11s-pr-2-review) |
| 2026-11-29 | [S1.1c-11's close-out](#owner-decisions-2026-11-29--s11c-11s-close-out) |
| 2026-11-29 | [S1.1c-12's plan check](#owner-decisions-2026-11-29--s11c-12s-plan-check) |
| 2026-11-29 | [S1.1c-12's design (G1)](#owner-decisions-2026-11-29--s11c-12s-design-g1) |
| 2026-11-30 | [During S1.1c-12's W1](#owner-decisions-2026-11-30--during-s11c-12s-w1) |
| 2026-12-01 | [S1.1c-12's PR 1 size](#owner-decisions-2026-12-01--s11c-12s-pr-1-size) |
| 2026-12-01 | [S1.1c-12's break-it fixes](#owner-decisions-2026-12-01--s11c-12s-break-it-fixes) |
| 2026-12-01 | [S1.1c-12's W1, the second batch](#owner-decisions-2026-12-01--s11c-12s-w1-the-second-batch) |
| 2026-12-01 | [S1.1c-12's W1, the third batch](#owner-decisions-2026-12-01--s11c-12s-w1-the-third-batch) |
| 2026-12-01 | [S1.1c-12's W1, the fourth batch](#owner-decisions-2026-12-01--s11c-12s-w1-the-fourth-batch) |
| 2026-12-01 | [S1.1c-12's W1, the fifth batch](#owner-decisions-2026-12-01--s11c-12s-w1-the-fifth-batch) |
| 2026-12-01 | [S1.1c-12's PR 1 review](#owner-decisions-2026-12-01--s11c-12s-pr-1-review) |
| 2026-12-02 | [S1.1c-12's W2](#owner-decisions-2026-12-02--s11c-12s-w2) |
| 2026-12-02 | [S1.1c-12's W2 review and fix round](#owner-decisions-2026-12-02--s11c-12s-w2-review-and-fix-round) |
| 2026-12-02 | [the recorder's wait at a full queue](#owner-decisions-2026-12-02--the-recorders-wait-at-a-full-queue) |
| 2026-12-02 | [the proof fixes before W3](#owner-decisions-2026-12-02--the-proof-fixes-before-w3) |
| 2026-12-02 | [W3 starts; the plan kept](#owner-decisions-2026-12-02--w3-starts-the-plan-kept) |
| 2026-12-02 | [W3's common-word names; comments in new code](#owner-decisions-2026-12-02--w3s-common-word-names-comments-in-new-code) |
| 2026-12-02 | [W3's proof bug](#owner-decisions-2026-12-02--w3s-proof-bug) |
| 2026-12-02 | [W3's io package](#owner-decisions-2026-12-02--w3s-io-package) |
| 2026-12-03 | [PR 3's review](#owner-decisions-2026-12-03--pr-3s-review) |
| 2026-12-03 | [S1.1c-12's close-out](#owner-decisions-2026-12-03--s11c-12s-close-out) |
| 2026-12-03 | [the gate's wall time](#owner-decisions-2026-12-03--the-gates-wall-time) |
| 2026-12-04 | [the nightly's red race-stress](#owner-decisions-2026-12-04--the-nightlys-red-race-stress) |
| 2026-12-04 | [pushing commits and pull requests](#owner-decisions-2026-12-04--pushing-commits-and-pull-requests) |
| 2026-12-04 | [sharing the machine's CPUs between rows](#owner-decisions-2026-12-04--sharing-the-machines-cpus-between-rows) |
| 2026-12-04 | [the rest of the wall-time work](#owner-decisions-2026-12-04--the-rest-of-the-wall-time-work) |
| 2026-12-04 | [S1.1c-13's plan check](#owner-decisions-2026-12-04--s11c-13s-plan-check) |
| 2026-12-04 | [S1.1c-13's W0 table](#owner-decisions-2026-12-04--s11c-13s-w0-table) |
| 2026-12-04 | [S1.1c-13's W0 table, the second batch](#owner-decisions-2026-12-04--s11c-13s-w0-table-the-second-batch) |
| 2026-12-04 | [S1.1c-13's design note](#owner-decisions-2026-12-04--s11c-13s-design-note) |
| 2026-12-04 | [S1.1c-13's comments PR and the table reviews](#owner-decisions-2026-12-04--s11c-13s-comments-pr-and-the-table-reviews) |
| 2026-12-04 | [S1.1c-13's early W1](#owner-decisions-2026-12-04--s11c-13s-early-w1) |
| 2026-12-04 | [S1.1c-13's W3 floors and the wider early W1](#owner-decisions-2026-12-04--s11c-13s-w3-floors-and-the-wider-early-w1) |
| 2026-12-04 | [S1.1c-13's design re-review and the sprint's size](#owner-decisions-2026-12-04--s11c-13s-design-re-review-and-the-sprints-size) |
| 2026-12-04 | [S1.1c-13's G1 questions, the first batch](#owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch) |
| 2026-12-12 | [outside the sprint: the linter's advisory and the macOS runners](#owner-decisions-2026-12-12--outside-the-sprint-the-linters-advisory-and-the-macos-runners) |
| 2026-12-26 | [S1.1c-13's close-out](#owner-decisions-2026-12-26--s11c-13s-close-out) |
| 2026-12-26 | [S1.1c-16's scope, before its plan check](#owner-decisions-2026-12-26--s11c-16s-scope-before-its-plan-check) |
| 2026-12-27 | [S1.1c-16's build](#owner-decisions-2026-12-27--s11c-16s-build) |
| 2026-12-27 | [S4.1's plan check](#owner-decisions-2026-12-27--s41s-plan-check) |
| 2026-12-28 | [S4.1's plan after an independent review](#owner-decisions-2026-12-28--s41s-plan-after-an-independent-review) |
| 2026-12-30 | [after the blind panel on S4.1's design](#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design) |
| 2027-01-01 | [the faults the code review of S4.1b found](#owner-decisions-2027-01-01--the-faults-the-code-review-of-s41b-found) |
| 2027-01-02 | [the lifecycle before the connectors](#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors) |
| 2027-01-02 | [S4.1b-2's close](#owner-decisions-2027-01-02--s41b-2s-close) |
| 2027-01-02 | [S4.1b-3's plan](#owner-decisions-2027-01-02--s41b-3s-plan) |

## The decisions

*Owner decisions that change this plan are recorded here as dated sections ("Owner decisions, YYYY-MM-DD — <occasion>"), numbered, with "≠ R" where the answer differs from the recommendation. A changed decision is annotated, never rewritten.*

### Owner decisions, 2026-11-01 — Phase 1 architecture ratification

1. **Architecture baseline ratified with conditions** (docs/architecture/, 14 ADRs *(annotation 2026-11-01: written before ADR-0015 was authored the same day; the baseline is 15 ADRs — ground rule 4, annotated not rewritten)*, three review rounds): the ratification binds three additions before S1 — (a) every ARCHITECTURE.md constraint and named code smell is **enforced at build time** (violation = failed build, starting at the pre-commit hook); (b) a QA and test-automation strategy that prevents architectural debt; (c) the build is **hostile** — effectively impossible to code against by hand, modeled on enforcement machinery the owner has proven in prior projects (studied, not named). Tracked as ADR-0015 + docs/development/qa-strategy.md.
2. **Dependencies approved:** `golang.org/x/tools` (goyacc, build-time), `golang.org/x/text` (runtime), `golang.org/x/perf` (benchstat, build-time). Everything else in-repo per ADR-0009. *(annotated 2026-11-04: goyacc dropped for participle v2, approved by the owner at S2.1; `x/tools` not yet used)*
3. **cepd config = JSON** (stdlib-only; roadmap's draft YAML amended).
4. **SPEC v0.1 rev 2 approved:** expect blocks gain `given table <Name> [rows]`; regex `_ci` defined as RE2 folding. Applied, grammar re-verified green.

### Owner decisions, 2026-11-01 — foundation adversarial review (gate red-team + consistency review)

Round-4 review of ADR-0015 + qa-strategy.md + post-ratification drift: 49 verified findings (15 blocker / 25 should-fix / 9 later), all dispositioned in [gate-redteam.md](../architecture/review/gate-redteam.md#dispositions-2026-11-01-post-review-revision--every-finding-per-ground-rule-16) and [foundation-consistency.md](../architecture/review/foundation-consistency.md#dispositions-2026-11-01-post-review-revision--every-finding-per-ground-rule-16); none rejected.

1. **Derived streams deferred:** v0.1 rejects a rule consuming another rule's output stream (silent-drop watermark bug otherwise; nothing in the MVP uses chaining). The min-over-live-instances merge is recorded as the Phase-2 design (ADR-0004 §6). The error code lands in the **spec rev-3 batch at S1's plan check**, together with the forwarded RC8.1 code (cross-stream partition-key type mismatch) — the one open item.
2. **Dependencies approved (≠ R):** `go.uber.org/goleak` (test-only, MIT) and `golang.org/x/exp/apidiff` (build-time, BSD-3); `x/tools` scope widened to go/analysis + analysistest. Recommendation was in-repo equivalents; owner chose the proven tools. ADR-0009 amended.
3. **Hostility bar reworded + residue accepted:** the bar is "every freestyle shortcut is either mechanically red or a named loud row at merge" (not "impossible to code against"); the seven review-only constraints are recorded verbatim in ADR-0015 §3.6 and accepted knowingly.
4. **LAW Δ adopted:** `gate/law.json` manifest + a mandatory LAW Δ block at the top of every gate summary + the standing owner-check line "LAW Δ block read and intended" (sprint model §8 step 10). Closes the review's root finding: gate law is agent-writable, so law changes must be structurally loud at merge.

### Owner decisions, 2026-11-01 — Phase 1 decomposition (scoping choices; the decomposition as a whole is not yet approved)

1. **`cep fmt` stays in Phase 1 (≠ R).** Recommendation was to move the formatter to the backlog and surface inherited stream timing through `cep validate` instead; the owner kept the full formatter. **Placed in S6 with the CLI it belongs to** (recommended, accepted) — S2.1 is at the cap; S2.1's lexer keeps comments as positioned trivia so the printer needs no lexer rework.
2. **The formatter always writes the generated timing comment** on every rule (recommended, accepted): the 9 corpus examples are regenerated once by `cep fmt` in S6 (a spec-corpus change, LAW Δ-visible); a new gate row `fmtcheck` makes a stream-timing edit without a re-format red. The SPEC §9 clarification joins the spec rev-3 batch at S1's plan check; the comment's exact format is designed in S6.
3. **Kill-switch vertical first** (recommended, accepted): S4 patterns → S5 live → S6 parity, then text and windows.
4. **Full three-reviewer design panel for every window sprint (≠ R).** Recommendation was one breaker for sort/batch/delay with the panel for cron only; the owner chose maximum scrutiny for all four kinds (S8, S9).
5. **Attack gallery: "six or more" (≠ R).** Recommendation was exactly five. Applied as **all seven attacks the attack review classes MVP-expressible** (A2, A4, A5, A6(a), A7, A10, A13) — *the coordinator's reading of "six or more"; the owner may correct it*. S11 grows to 13 SP with a split line.

*Annotations 2026-11-02 (decomposition v2, after the architecture and QA reviews — placement only; the decisions stand):* decision 1's "S6" is now **S6.2** (S6 split into S6.1 builder/CLI and S6.2 formatter). Decision 2's SPEC §9 sentence moves from the S1 rev-3 batch to **S6.2**, landing together with the comment's format and the corpus regeneration (architecture review DA-19); `fmtcheck`'s scope excludes the unparseable invalid corpus, recorded evaluation files, testdata and proofs (DA-06/DQ-12). Decision 3's "S4 → S5 → S6" is now S4.1/S4.2 → S5.1 → S6.1. Decision 4's "S8, S9" is now S8, S9.1 (cron) and S9.2 (delay).

### Owner decisions, 2026-11-02 — decomposition review (architecture + QA reviews of v1)

57 findings (architecture 22 — 7 blocker / 10 should-fix / 5 later; QA 35 — 15 / 17 / 3), all verified against the documents and dispositioned in [phase1-decomposition-architecture.md](../reviews/phase1-decomposition-architecture.md#dispositions-2026-11-02--every-finding-per-ground-rule-16) and [phase1-decomposition-qa.md](../reviews/phase1-decomposition-qa.md#dispositions-2026-11-02--every-finding-per-ground-rule-16). Six needed the owner; all six answers matched the recommendation.

1. **`io` split** (recommended, accepted): `io` (package `cepio`) becomes a leaf package holding only the connector contracts; each built-in connector is its own sub-package (`io/http`, `io/stdin`, `io/inmemory`, `io/smtp`, `io/log`, `io/jsonmap`, `io/textmap`) importing `cep` and `io`. `cep → io` is an edge; `io → cep` is not — the Go import cycle (DA-04) is gone. Sink flusher goroutines move into `internal/runtime`. ARCHITECTURE §3, ADR-0001 and ADR-0008 annotated.
2. **Example test material inside the example files** (recommended, accepted): each example gains fire-path and near-miss expect blocks, authored by QA in the sprint that turns it green, outputs derived independently before the engine runs; a spec-corpus change visible in LAW Δ.
3. **`late events allow` removed for v0.1** (recommended, accepted): digests drop late events like every rule; per-window late handling arrives in Phase 2. Spec rev 3 (S1.2) revises E-LATE-002 and example 02, and pins cron admission to SPEC §6.1 — the Python reference executor, which admitted late events into open buckets, is aligned and a red-first harness check added.
4. **Keyword sets over a table operand supported, live** (recommended, accepted): the matcher rebuilds when the table changes; the next event sees the new terms (S7). ADR-0007 §5 annotated.
5. **`text_invisibles` is engine-owned** (recommended, accepted): the engine always computes it; a payload value is ignored, overwritten and counted — closes the spoofing bypass without letting an attacker get events dropped. Spec rev 3 (S1.2); built and tested in S3.2, re-proven in S7.
6. **`time arrival` supported** (recommended, accepted): the engine stamps events at ingest; playback replays the recorded stamp (S3.2).

### Owner decisions, 2026-11-02 — decomposition approval

1. **Phase 1 decomposition v2 approved** (recommended, accepted): 20 sprints, 240 SP, forecast 40–60 weeks, re-forecast at S1.2's and S3.3's G5. Sprint model §9 phase entry 1 holds; each sprint still passes its own G0.
2. **Attack gallery = seven examples confirmed** (recommended, accepted): the coordinator's reading of 2026-11-01 decision 5 ("six or more") is confirmed — all seven MVP-expressible attacks.
3. **Partition keys of different types across streams are rejected at deploy** (recommended, accepted — pre-mortem RC8.1, the last open rev-3 item): the error names both streams and both types; a text `"5"` and a number `5` never silently form two instances. Lands in spec rev 3 (S1.2) and the validator (S2.2).
4. **Commit and push** the plan, the reviews and the annotations (recommended, accepted).

### Owner decisions, 2026-11-02 — answered ahead of S1.1's plan check

1. **Import rules are strict** (recommended, accepted): the per-package import lists in ARCHITECTURE §3 (rules 3, 4, 6 and the exception table) are exhaustive — only listed connections are allowed; every new edge is a `rules.json` change visible in the LAW Δ block (architecture review DA-11's known edges are added in the sprints that need them).
2. **`conformance/` uses the public API only; `bench/` may import internal packages** (recommended, accepted): nothing imports either. Conformance proves the real product path; benchmarks can time internal stages for `allocgate` and ADR-0010 §8.
3. **Toolchain = newest stable** (recommended, accepted): the newest stable Go release that the pinned golangci-lint supports, verified and pinned on S1.1's first day; later bumps are deliberate commits that also fix what the new version finds.
4. **Go specialist = our own agent + the JetBrains skill** (recommended, accepted): `.claude/agents/go-engineer.md` carries the project's rules and runs JetBrains' `use-modern-go` skill (the `modern-go-guidelines` plugin the owner installed 2026-10-31 — a style skill, not an agent) before editing any Go file; where the two conflict, the gate wins.
5. **Agents always inherit the session's model** (owner's own answer, replacing both offered options): every agent definition uses `model: inherit`; no cheaper model for any lane.
6. **Branch protection: now, plus the required check in S1.1** (recommended, accepted): the owner blocks force-pushes and deletion of `main` now; once S1.1's CI has run once, the gate's summary check is added as required before S1.1 merges.
7. **Code coverage starts in S1.1 at a 90% floor (≠ R on the level).** Recommendation was to move `coverage-inclusion` into S1.1 (accepted) at the ratified 85%; the owner raised the per-package floor to **90%** (amends the 2026-11-01 ratification's 85% — ADR-0015 §2 and §4 and qa-strategy §4 annotated). Scope is unchanged (`internal/*` + the public packages incl. the `io/*` built-ins; generated files excluded; no waiver within scope). S1.1 grows; its plan check confirms the cap or applies the split line.
8. **Build and tests run in parallel wherever they can** (owner requirement): the gate runs independent rows concurrently (respecting `needs`), with only timing-sensitive rows marked `exclusive`; Go builds and tests parallelise across and within packages over a shared cache; CI runs its jobs concurrently with cached modules and builds. The summary stays deterministic (registry order) and reports the time saved. ADR-0015 §1.1 (new `exclusive` row field) and DEVELOPMENT.md amended; proven in S1.1 (exit lines 11–12).

### Owner decisions, 2026-11-02 — recalibration (v3)

1. **v3 approved** (recommended, accepted): every card re-estimated item by item against two anchors (`internal/event` = 1 point; the pattern-engine core = 5) with the fixed per-sprint process outside the points; at most 13 points per sprint. Ten of v2's twenty cards were over the cap; v3 has **23 sprints, ~270 points, forecast 46–69 weeks**, re-forecast at S1.2's and S3.3's G5. No item added or removed. Also moved by the first-subject rule: `puritycheck` and `globalscheck` to S1.1b (their first subject, `internal/event`, exists from S1.1a); the full docs for the shipped subset to S12 (so they cover every construct and the gallery).
2. **Commit and push** (recommended, accepted).

### Owner decisions, 2026-11-02 — S1.1a plan check (G0)

The plan check ([s1-1a-plan-check.md](s1-1a-plan-check.md), v2) was reviewed blind by the architect reviewer (31 findings) and QA (36), all dispositioned there, none rejected. Asked in plain language with pros and cons; recommendation first.

1. **The gate's tooling is stdlib Python, not shell and not Go (≠ R:** a Go runner was recommended). This covers the runner, summary, installer, parity, coverage, hooks and CI generator. A system `python3` (3.9 or newer) only bootstraps the pinned interpreter. The owner's standing preference is Python over shell for every utility script.
2. **The pinned interpreter is CPython 3.15.2** (owner: "latest and greatest"), the python-build-standalone build of 2026-10-26.
3. **S1.1a is split into S1.1a-1 and S1.1a-2** (recommended, accepted). Re-sized for Python, it was about 15 points. The card's split line would have overloaded S1.1b, which is full.
4. **The pre-commit hook refuses an unformatted file and prints the fix** (recommended, accepted). This annotates ADR-0015 §3.1 and DEVELOPMENT.md's T0 row, which said auto-fix.
5. **At T0 only, a check whose staged scope is empty shows SKIP** (recommended, accepted). Docs-only commits pass; everywhere else, zero is a failure.
6. **No three-reviewer design panel for S1.1a** (recommended, accepted). The design note gets the architect + the-fool and QA review.
7. **Build agents write the gate's code; the coordinator reviews it, with a human gate wherever the coordinator is uncertain (≠ R:** the owner's own wording). The recommendation was that the owner read the whole gate diff in place of LAW Δ. This annotates ADR-0015 §1.4 for this sprint.
8. **A Python build agent, `.claude/agents/python-engineer.md`** (`model: inherit`; recommended, accepted).
9. **ruff 0.17.3 pinned** (MIT, build-time) to format and lint the gate's Python, with a ban on `time.sleep` outside the wait helper. The gate's Python has no statement-coverage floor, accepted as residue (recommended, accepted; ADR-0015 §3.6, ADR-0009 annotated).
10. **The coordinator builds a minimal runner before wave 1 (≠ R), as a throwaway scaffold (≠ R).** The recommendations were stand-in checks for wave 1, then a seed that Lane A grows. The scaffold is deleted when Lane A's runner lands.
11. **Defaults.**
    - **Accepted as recommended:** Go 1.27.3 and golangci-lint v2.15.0 (in `tools.json` now); `go.mod` says `go 1.27.0`; no coverage waivers until S1.1b; the shared tool cache `~/.cache/complex-events-engine/tools`; run output in a git-ignored `.gate/runs/<run_id>/`; the workflow generated from `registry.json`; platforms darwin-arm64 and linux-amd64.
    - **Hooks (≠ R):** `make check` refuses to run until the hooks are on; CI turns them on too. The recommendation was `make setup` once.
    - **CI image (≠ R):** `ubuntu-latest`. The recommendation was a pinned `ubuntu-24.04`. *Consequence, stated:* GitHub moves `latest` on its own schedule, so a CI change can arrive with no commit of ours; the summary records the image version on every run.
12. **The S1.1a-1 and S1.1a-2 cards approved** (recommended, accepted); S1.1a-1 passed G0.

### Owner decisions, 2026-11-02 — the Vorsar name (during S1.1a-1's design step)

1. **The module path is `github.com/vorsar/cep` (owner: "package names should reflect vorsar").** Asked with three options; the owner chose the shorter branded path, then the exact path as recommended. This reverses the brainstorm's decision 5 for the module and repository names, and the brainstorm, ADR-0001 §1 and ARCHITECTURE §3 are annotated. Go package names stay short: `cep` at the root, `rule`, `cepio`, `internal/*`.
2. **The GitHub repository `VORSAR/complex-events-engine` is renamed `VORSAR/cep`, using the `gh` CLI** (the owner chose the CLI over the web settings). GitHub redirects the old URL, and the `protect-main` ruleset stays with the repository.
3. **The gate's local names follow it** (as recommended): the tool cache is `~/.cache/vorsar/cep/tools`, overridable by `VORSAR_CEP_TOOLS_CACHE`, and every gate environment variable has the prefix `VORSAR_CEP_`. This amends item 11's cache path above. **Done 2026-11-02:** the repository is `VORSAR/cep`, the ruleset `protect-main` is still active, and the local remote is updated.

### Owner decisions, 2026-11-02 — S1.1a-1 design review (toward G1)

The design note ([s1-1a-gate-design.md](s1-1a-gate-design.md)) was reviewed blind. The architect + the-fool found 24 issues (4 blocker / 14 should-fix / 6 later); QA's review was still running when the owner answered. Asked with options, pros and cons; every answer as recommended.

1. **(b+) for ARCHITECTURE §4's two zero-value traps.** `TInvalid` becomes the zero `Type`. `Schema`'s fields become private behind one validating constructor, `NewSchema`, read through accessors. §4 is annotated at G1.
2. **"The time attribute must be a timestamp" becomes a coded deploy error in S1.2's spec rev 3** (new item (j); scope added to S1.2 by owner decision). `NewSchema` enforces the same rule internally meanwhile.
3. **Wave 1's scaffold runs its own short check list** of plain commands the coordinator writes, under the pinned Python with process-group cleanup. The real registry arrives with Lane A's runner at combine-W1, and the scaffold and its list are deleted.
4. **`make check` (and every gate target) installs any missing pinned tools first.** Exit line 1 holds as written.
5. **The gate's Python never silences ruff inline.** ruff runs with `--ignore-noqa`, and the only exceptions are per-file entries in the coordinator-owned `ruff.toml`.
6. **Unpinned residue accepted:** git, make, and the system `python3` that only starts the installer. `CGO_ENABLED=0` for every row, so Go never calls a C compiler; S3.2b's race-detector row turns it on for that row alone. This is added to ADR-0015 §3.6 as residue item 9.
7. **A focused re-check before G1:** one fresh agent probes the revised sections and the blocker fixes against the real tools.
8. **The coordinator renamed the repository with `gh`** (done and verified, above).
9. **The installer's minimum Python is 3.12, verified by a pinned CPython 3.12.16** (recommended, accepted; asked after QA's review showed that the `ast` 3.9 check accepts newer syntax, and that no pinned 3.9 build exists). Apple's built-in 3.9.6 is refused, with the fix text. The bootstrap's own tests run under the pinned 3.12.16, the fifth pinned tool.
10. **G1 approved for S1.1a-1** (recommended, accepted) on design note v2.1, after the focused re-check. That re-check found 3 more blockers, which were fixed and re-verified.
11. **Parity re-hashes whole tool trees at T2 and above, and executables only at commit or push** (recommended, accepted), through a pinned `tree_sha256` per tool.

### Owner decisions, 2026-11-03 — S1.1a-1 review and break-it (step 7)

The combined build was reviewed blind:
- **Architect + the-fool:** 0 blocker / 4 should-fix / 10 later.
- **QA break-it:** 2 blocker / 2 should-fix / 6 later. Red tests are committed for 6 of them.

The coordinator re-verified the blockers' red tests. All four answers below match the recommendations.

1. **Fix-round scope:**
   - Fix both blockers (QB1: test modules no row runs; QB3: a FIFO in the cache hangs parity) and every should-fix item.
   - Also fix the cheap later items: a truncated archive accepted; a parity record cut at 300 characters; the registry used not recorded; Ctrl-C before the scheduler starts; the `make` exit-code doc note.
   - Move later-sprint items to their sprints: the nested `go.mod` check and the scope-class map → S1.1b; the hook scopes → S1.1a-2. The rest go to known issues with reasons.
   - Leftover-process risk that the fix cannot remove (e.g. a SIGKILL of the runner itself) is recorded as accepted residue.
2. **A red row's summary shows its first failure line,** and the summary prints the run's directory.
3. **A skipped Go test fails the `unit` row,** as Python skips already fail `pytests` ("a skip is never green"). S1.2's skip grammar may later admit only the named `not-implemented(S<n>)` form.
4. **Every record carries a `blocking` field.**
5. **The coordinator makes the fix round itself, in the main session** (later the same day; ≠ the plan check's "agents write gate code; the coordinator reviews"). The fix agents had stalled after rate limits. Each fix is test-first, with one commit per finding.
6. **No separate review of the fix round** (≠ R: a fresh QA reviewer was recommended, because the coordinator wrote the fixes and ground rule 14 says nobody reviews their own work). The fixes stand on their tests, each seen red first, and on the three green tiers.

### Owner decisions, 2026-11-03 — S1.1a-2 plan check (G0)

The plan check ([s1-1a-2-plan-check.md](s1-1a-2-plan-check.md), v2) was reviewed blind by the architect (2 blocker, 6 should-fix, 6 later) and QA (2 blocker, 13 should-fix, 1 later). Both reviews' blockers changed the design: a commit is checked by its own gate, in a tree outside the work tree. All four answers match the recommendations.

1. **The card is re-sized from 5 to about 10 points** (items 3.5 → 5.5): T0/T1 support in the runner, the checked tree, a `pre-merge-commit` hook and CI's record checks. It stays one sprint, under the cap.
2. **The coordinator builds the sprint in the main session.** Fresh, time-boxed agents write QA's red tests first and do the step-7 review.
3. **CI may use four GitHub Actions, and only these:** `checkout`, `cache`, `upload-artifact`, `download-artifact`, each pinned by commit SHA (MIT-licensed). They are the project's first outside dependencies.
4. **A commit runs only the fast checks on its staged files** (parity's executables, `gofmt`, `ruff`); `pyfloor` runs at push.
5. **The hooks check in place, with a guard** (2026-11-04, as recommended in a follow-up question; replaces plan v2's separate checked tree as "overkill" for a convenience check). A staged file with unstaged changes is refused; a push of anything but a clean HEAD is left to CI. The size falls to about 8 SP.
6. **G1: "implement this fast and get it over"** (2026-11-04): the owner approved the design (gate design §12) and asked for speed.
7. **No step-7 review or break-it for this sprint** (2026-11-04; ≠ item 2 and the sprint model's step 7): "we don't need to break it as per say. there are utility stuff." The stopped reviewer had reported nothing. CI's green run and the proofs stand in.

### Owner decisions, 2026-11-04 — S1.1b slimmed (toward engine code)

1. **S1.1b keeps only the checks engine code needs from its first line** (as recommended; the owner wants engine code fast): the import law, the clock rule, goroutines/channels/sync/I-O/unsafe, and package-level vars. Built as one standard-library Go program, `tools/archcheck`, with `tools/importcheck/rules.json` and one gate row, `archcheck` (no new dependency). About 5 points.
2. **The rest of S1.1b moves to a later sprint, S1.1c,** sized at its own G0: `law.json`/`lawdelta` and the LAW Δ block, registry-lint, `todocheck`, `testhygiene`, the teeth meta-test, golangci-lint `smells` + `nolintlint`, and the suppressions checker with the allowlist grammar. Until then, a package-level var outside the four allowed forms has no allowlist: it is red.
3. **"Don't make this overly complicated":** one plan in the record, no plan reviews, no step-7 review (utility code, as for S1.1a-2).

### Owner decisions, 2026-11-04 — S1.2 cut to the model kernel and spec rev 3

1. **S1.2 = `internal/model` (the IR and its canonical JSON) + spec rev 3** (≠ R: the recommendation was the model kernel alone, with spec rev 3 just before the validator sprint). The owner kept spec rev 3 beside the model because the model's fields are named after spec clauses.
2. **The gate extras move to S1.1c:** the dependency-allowlist, licence and `govulncheck` checks, the build-tag law, the weekly canary, the sprint-id grammar with `gate/current-sprint` and the `todocheck` forms, and `docsync` (a) and (d).

### Owner decisions, 2026-11-04 — S2.1, the parser: participle v2 (≠ ADR-0002's goyacc)

1. **The engine parser is built on `github.com/alecthomas/participle/v2` v2.1.4** (MIT; two helper modules in its graph), the project's first library dependency, after a time-boxed spike the owner asked for ([participle-spike.md](../language/research/participle-spike.md)): the whole grammar in about 250 lines of struct tags, the corpus exact (21 valid, 24 invalid) at lookahead 1, positions in runes, trivia round-tripping, 22 of 24 error codes mapped with one misreported position to repair. Chosen over a hand-written parser (no dependency, exact errors, 4–5× the code) and goyacc (a generated file, `x/tools`, the hardest error path). ADR-0002 is annotated, not rewritten: no `.y` grammar, no generated parser, no `freshness` row for it; the keyword table is pinned to `grammar.lark` by a test instead of a generator.
2. **S2.1 runs slim**, like S1.1b and S1.2: the card's items 1, 3, 4 and 5 (lexer with trivia, grammar and lowering, the error map with positions and fix text, QA's hand-derived `@ line:col` on the invalid corpus); item 2 (`kwgen`) becomes the pinning test; item 6 (`freshness`) is moot.

### Owner decisions, 2026-11-04 — S2.2a runs in full

1. **S2.2a as planned, all seven items (10.5 points)** (≠ R: the recommendation was the expression engine plus the grammar differential, about 7 points, with the fuzz target and nightly workflow, `docsync` (b) and (c) and `allocgate` deferred). The owner chose the full card.

### Owner decisions, 2026-11-04 — S2.2a's gate shapes

1. **`tools.json` gains a `python-package` kind** (as recommended): an entry with no command, for a pure-Python library the gate's Python side needs. Parity checks its version by importing it under the pinned CPython, and hashes its files and whole tree as for any tool. First use: `lark` 1.3.1 (MIT, the normative grammar's engine) for the grammar differential.
2. **The registry gains a `nightly` tier** (as recommended): rows marked `nightly` run only in a second generated workflow, scheduled and runnable by hand, never on pull requests; `summarize` judges them as it judges T4. First use: the parser fuzz row.
3. **Advisory aging for the fuzz row, for now** (as recommended): a crash makes the nightly run red and uploads the crashing input; the owner commits it as a regression test, which blocks every run from then on; the two-sprint clock of ADR-0015 §3.9 is a note in known-issues until the gate has persistent advisory state (planned with S1.1c's LAW Δ work). *(Annotated 2026-11-05, owner: the CI review found both fuzz rows registered non-blocking, so a crash read WARN and the nightly stayed green, against this decision. They are now blocking, and a test holds every nightly-only row blocking; nightly rows never run on a pull request, so only the nightly's verdict changes.)*
4. **The `expr → model` import edge is allowed, fenced** (as recommended, after the adversarial review the owner asked for: [s2-2a-expr-model-edge.md](../reviews/s2-2a-expr-model-edge.md)). ADR-0011's design has `expr.Build` take a `model.Expr`, which its own import list forgot; the edge points downward (both are L0 data) and every alternative is a converter or mirror tree of 160–400 lines. The exception-table row reads "expr reads `model.Expr` only"; `rules.json` fences the edge to the model's expression types (`Expr`, `ExprKind`, `Literal`, `LiteralKind`, `TextOperand`) and `archcheck` enforces the fence; Build's contract: names come only from the planner's scope, `${param}` is resolved before Build, tables are handed in by the planner.

### Owner decisions, 2026-11-04 — S2.2a closed; S2.2b's plan check

1. **S2.2a's two deviations are accepted** (as recommended): `docsync` (c) and `allocgate` stay Go tests run by the `unit` row; the differential's corpus count is 63.
2. **S2.2b runs slim, with an architecture review** (≠ R: the recommendation was slim with QA's tests first and no reviews): QA writes the test programs first and independently, from the spec and not from the build; an architecture reviewer reviews the design note before the build; the coordinator builds in the main session; no build lanes.
3. **A stream with no `@source` can mark batches** (as recommended): its connector is chosen at deployment, and the replay log carries batch boundaries (SEMANTICS §10). `E-WIN-002` fires only when `@source` names a connector type that cannot mark batches. Example 04 and eval file t07 stay as written.
4. **A `string` param in a keyword-set slot is a comma-separated list** (as recommended): split at each comma, trim surrounding spaces; an empty item is `E-PARAM-001`. A term containing a comma needs a table operand. SPEC §4.1 gains this one-line clarification.

### Owner decisions, 2026-11-04 — S2.2b's design

After the architecture review and QA's test programs ([s2-2b-design.md](s2-2b-design.md) v2):

1. **Positions live on the model nodes** (A1, as recommended; the model's doc had said "in a side table"): fields of type `model.Pos`, filled by the lowering and skipped by `MarshalCanonical`, so the canonical JSON and the goldens do not change. `TestMarshalCanonicalNoPositions` is rewritten to pin that; ADR-0003 §1 is annotated; Apps compare by canonical JSON only.
2. **Which code fires for a stream with a time clause that a rule inserts into depends on its use** (A2, as recommended): read by a rule or carrying `@source` → `E-GRAPH-002` at the insert target; otherwise → `E-TIME-002` at its `time`. Never both.
3. **Test files of `internal/validate` may import `internal/parser`** (A4, as recommended): `rules.json` gains `test_imports`, enforced by `archcheck`; production code stays forbidden.
4. **`E-WIN-002` is unreachable in v0.1** (as recommended): every built-in source punctuates; errors.md says so, and a unit test over a planted entry proves the check.
5. **`E-TBL-001` also covers a keyword-set operand naming a table with more than one column** (as recommended).

### Owner decisions, 2026-11-04 — S2.2b closed; S3.1's plan check

1. **S3.1 runs as S2.2b did, plus a QA break-it of the clock** (≠ the card's full loop; as recommended): QA's tests first and independent; an architecture review of the design note; the build in the main session; then one QA agent tries to break the finished clock.
2. **S3.1 is split along its card's line** (≠ R: the recommendation was one sprint, one PR): **S3.1-1** = items 1, 2 (the clock service and the metrics counters); **S3.1-2** = items 3–6 (tables and membership, the text flags, the decoder, the purity exceptions). Two sprints, two PRs, one at a time.

### Owner decisions, 2026-11-04 — S3.1-1's clock (after two architecture reviews)

The design review ([s3-1-1-design-architecture.md](../reviews/s3-1-1-design-architecture.md)) showed ADR-0004's interface, the reference executor and SEMANTICS disagreeing; the owner chose, each time, the most accurate option, then had their architectural impact reviewed ([s3-1-1-decisions-architecture.md](../reviews/s3-1-1-decisions-architecture.md)) and settled what that review raised:

1. **Walk forward in time.** When a rule's clock advances, its pending work is done in event-time order: everything at an instant before anything later; within one instant, released events, then the timers due then, then the strict deadlines (the `within` discard, the TTL purge) once the clock is past it. Results no longer depend on how far one advance jumps. Replaces ADR-0004 §2's three steps; the reference executor is corrected (it dropped stale partials only at the end of a jump).
2. **One clock per rule (per shard), shared by its keys**, so a key first seen late starts at the rule's current time (ADR-0004 §1 gave each key its own clock from −∞).
3. **Timers fire on time when every input is quiet** (SEMANTICS §2.1's pin of 2026-11-01 holds; ADR-0004 §4's "an idle stream leaves the min" goes): a quiet stream's contribution moves forward.
4. **A match completes at its last event** when every absence deadline is already behind that event; only a match waiting out an absence window completes by timer (ADR-0013 §3).
5. **A quiet stream's clock runs from its own last event time at wall-clock speed** (≠ "the wall clock minus its bound", which loses a lagging source's events after every quiet spell): its floor = last event time + wall time elapsed since that event arrived − its bound, monotone; a stream that never sent anything starts from the deployment's start time. Wall time enters only through idle ticks that queue behind the events in the runtime's intake.
6. **Fail-closed when every source is down** (product decision): silence is silence, the alert fires on time; a per-source "no data" counter shows which source went quiet.
7. **Seal the instant:** once a key's timers at an instant have fired, a later-arriving event at that instant for that key is construct-late — dropped and counted — so live and replay differ only as counted drops (SEMANTICS §2.1).
8. **Skip-past-last compares in §2.2 order** `(ts, stream id, seq)`, not by timestamp alone (SEMANTICS §6.5): a partial that began after the completed match's last event survives, however the match completed.

### Owner decisions, 2026-11-04 — S3.1-2's plan check

S3.1-2 runs S3.1's routine (owner, above). All eight as recommended:

1. **A `timestamp` attribute arrives as RFC 3339 text** (the replay log's form): any UTC offset is converted to UTC; digits finer than a millisecond are rounded down to the millisecond; a JSON number is an event error.
2. **A `duration` attribute arrives as integer milliseconds**, under an `int` attribute's rules (no fraction or exponent, the full int64 range).
3. **An `object` attribute is a JSON object or array**, kept as its original JSON text and passed through; any other JSON type is an event error.
4. **A repeated key: the last one wins** (as `encoding/json`, `JSON.parse` and Python's `json`).
5. **The Unicode tables must match exactly**: the Go toolchain's `unicode.Version` equals x/text's `norm.Version` (≠ ADR-0007 §2's "major version", annotated there). Both are 17.0.0 with Go 1.27.3 and x/text v0.43.0.
6. **That check is a Go test in `internal/text`**, run by the `unit` row (as `docsync` and `allocgate`).
7. **The decoder's fuzz target runs in a second nightly row**, `fuzz-decoder`, shaped like `fuzz-parser`.
8. **Malformed UTF-8 in a JSON string becomes U+FFFD**, as `encoding/json` does; whether it also sets `text_invisibles` is decided in S7, with the rest of the text pipeline.

### Owner decisions, 2026-11-04 — S3.1-2's design (after the architecture review)

The review ([s3-1-2-design-architecture.md](../reviews/s3-1-2-design-architecture.md): 3 blockers, 12 should-fix, 9 later) and QA's notes on the decoder raised four questions, all answered as recommended; a fifth came from QA's tests at the build ([s3-1-2-design.md](s3-1-2-design.md) v2 places every finding):

1. **An event reads the tables as they were when it arrived** (review F1): the table state at its ingest position (intake order live, log position in replay), the same for every rule and shard that evaluates it, however long it waits in the reorder buffer. A change made after it arrived never decides it. SEMANTICS §4 is annotated; how the runtime carries the snapshot through the buffer is S3.2a's design.
2. **NaN and ±Inf are fixed in this sprint** (review F3, a defect older than S3.1-2; +0.5 point): any cast or arithmetic whose float result is NaN or ±Inf is an expression error, as ADR-0005 §3 says, test first.
3. **An `optional` or `object` primary-key column becomes a deploy error with a new code, built in S3.3** (review R3/F14): a SPEC v0.1 change-log entry there. Until then `internal/table` refuses an `object` key at creation and a null key value at write.
4. **Timestamps are read by a strict RFC 3339 reader** (review F5, QA A1; refines P1): exactly the standard's grammar — lowercase `t` and `z` accepted; a leap second `:60` read as the last millisecond of that minute; a comma fraction, `+24:00` and a one-digit hour are event errors. Hand-written in `internal/event`, which does not import `time`.
5. **Fences bind production code; a narrow override lets tests build fixtures** (≠ R: the recommendation was to check fences on production files only, as purity and globals are): `rules.json` gains `test_fences`, the twin of `test_imports` — `internal/expr`'s tests may also use `table.New` and `table.Table`, which exit 4's snapshot test needs; every other fence, the model one included, still binds expr's tests.

### Owner decisions, 2026-11-04 — S3.1-2's break-it

The break-it ([s3-1-2-breakit-qa.md](../reviews/s3-1-2-breakit-qa.md): 4 blockers, 3 should-fix) found two defects older than S3.1-2 in `internal/expr`:

1. **Both are fixed in this sprint's fix round** (as recommended; +0.5 point): an out-of-range float-to-int `cast` is a runtime error, not a machine-dependent value (B4, a replay-determinism blocker), and `math:round` is exactly half-up (B6).

### Owner decisions, 2026-11-05 — S3.2a's plan check

All four as recommended; the plan check's readings are under the S3.2a card:

1. **S3.2a runs S3.1's routine** (≠ the card's full loop): QA's tests first and independent; an architecture review of the design note; the build in the main session; a QA break-it aimed at races, deadlocks and full mailboxes.
2. **S3.2a is split along its card's line:** S3.2a-1 = items 1, 2 (the replay format layer and partitions; exits 1, 2, 4); S3.2a-2 = item 3 (the runtime core; exit 3). Two sprints, two PRs, one at a time. Why: the concurrent runtime gets its own design review and break-it, and one PR of 11.5 points would likely pass the 100-commit limit (S3.1-2: 73 commits for 8 points).
3. **S1.1c runs right after S3.3:** after the clock freeze, before the pattern engine. §3's table gains its row; it is sized at its own G0.
4. **A re-forecast now:** §3's forecast paragraph is annotated; the next stays at S3.3's G5.

### Owner decisions, 2026-11-05 — S3.2a-1's design (after the architecture review)

The review ([s3-2a-1-design-architecture.md](../reviews/s3-2a-1-design-architecture.md): 1 blocker, 8 should-fix, 4 later) and the design's own questions (O1–O6) gave seven decisions. On D1 and D3 the owner asked first which option is algorithmically correct, then chose it. [s3-2a-1-design.md](s3-2a-1-design.md) v2 places every finding.

1. **D1 — an instant is finalized only once the construct clock is past it** (review F1; as recommended after the re-ask). Its events are released, and its timers of every kind fire, only when `clock > t`. Why: a watermark W promises only that nothing before W will still arrive, so an event exactly at W can still come.
   - **Results:** an event exactly at a deadline always defeats it (SPEC §6.4); same-millisecond events from different streams always go in declared order (SEMANTICS §2.2); when a walk runs, how messages are batched and how many shards there are never change a result (ADR-0010 §2 holds by construction).
   - **The seal goes:** S3.1-1's D7 seal is no longer needed and is retired.
   - **Cost, accepted:** the newest instant waits for the next event on every input, or a quiet stream's idle tick, so a match that completes on an event on a quiet stream waits up to `idle after`. Timer-driven alerts are unaffected.
   - **Scope:** this is an older defect in S3.1-1's merged clock and the reference executor, fixed in this sprint, oracle and tests first (about +2 points).
2. **D2 — an event line carries `ts` only when its stream has no time attribute** (O1, as recommended): a `time arrival` source, or a derived output. An event-time stream's time is its attribute alone.
3. **D3 — the format defines recording records now** (O2, as recommended after the re-ask): a recording carries the deployment's start, each event's arrival time, every idle tick, and a final stop record.
   - The driver applies them as live ingest does, in place of the virtual clock and +∞.
   - A log without them is a fixture, with the virtual clock and +∞ at the end.
   - S3.2b's recorder writes them. About +1 point.
4. **D4 — an `object` value is cleaned when decoded** (O3 + review F6, as recommended): whitespace between tokens is removed, member order kept, and malformed UTF-8 is replaced with U+FFFD, as P8 does for strings. Every reader then sees one form, and a log line never breaks. A change to S3.1-2's decoder, about +0.5 point.
5. **D5 — a timer sees the tables as at the arrival whose processing fired it** (O4 + review F2, as recommended). Every message that can trigger a walk (an event, another shard's advance, a tick) carries the router's snapshot, so the shard count never changes what a timer reads.
6. **D6 — replay streams and stops at the first fault** (O6; ≠ R twice: the recommendation was to check the whole log first, with a payload fault as an event error).
   - Steps run as lines are read; the first fault stops the replay at its line, and steps already delivered stand.
   - A fault is any of: an envelope fault, a wrong-typed field, a bad table record, or a payload that fails its stream's schema.
   - Live ingest still treats a payload fault as an event error.
7. **D7 — an `object` partition key becomes a deploy error with a new code in S3.3** (O5, as recommended), beside S3.1-2's D3 table-key error. Until then `partition` refuses it when a rule is created.

### Owner decisions, 2026-11-05 — S3.2a-1's break-it

The break-it ([s3-2a-1-breakit-qa.md](../reviews/s3-2a-1-breakit-qa.md): 0 blockers, 2 should-fix, 1 later) raised one owner question:

1. **K2 — a timestamp is refused at decode when its UTC instant is outside RFC 3339's years** (as recommended). An offset could carry a timestamp outside 0000–9999 once read in UTC (`0000-01-01T00:00:00+00:01` is 31 December of year −1), and the encoder then refused it. Live ingest makes such an event an event error; a replay log makes it a fault (D6).
2. **A flaky gate test is fixed in this sprint** (as recommended; ground rule 11). T4 failed once on S1.1a-1's `test_breakit_leak` (break-it QB4) under load. The cause, proven by delaying the module by 3 s, is a race in the test's own planted module: its helper reported "running" before the test registered the kill cleanup. The helper now writes its start byte only after a go-ahead that follows the cleanups. No gate code changed.

### Owner decisions, 2026-11-05 — S3.2a-2's plan check

S3.2a-2 runs S3.1's routine and follows the S3.2a split (owner, S3.2a's plan check). Both answers as recommended:

1. **The stop-and-drain mechanism is built in S3.2a-2.** This is ADR-0012 §3's drain barrier: the shard's drain message, every outbox handed off, the sink queues flushed, repeated to a fixpoint. It sits in the runtime core, under the same design review and break-it as the rest of the concurrency code; S3.3's `AppHandle.Stop` wraps it. About 1 point moves: S3.2a-2 6 → 7, S3.3 13 → 12.
2. **One single-threaded ingest step** in `internal/runtime` serves the live router and the replay driver (review R4 of S3.2a-1's design): Seq, the table snapshot, the stream registry, then the virtual floor or the ticks. S3.2a-1's driver is refactored to call it, so live and replay cannot drift. About +0.5 point.

### Owner decisions, 2026-11-05 — S3.2a-2's break-it

The break-it ([s3-2a-2-breakit-qa.md](../reviews/s3-2a-2-breakit-qa.md): 1 blocker, 1 should-fix, 3 later) raised one question:

1. **A retried `Drain` waits for the same flush** (as recommended). A second `Drain` of an already-drained app waits for the first drain's flush markers, under its own deadline, and returns the same result. A retry after a timeout then means "finish waiting", which S3.3's `Stop` needs; it used to return `ErrDrained` at once.

### Owner decisions, 2026-11-05 — the nightly build and CI's coverage

The nightly workflow's first scheduled run failed. Its fuzz rows passed, but its summary job found no records. `actions/download-artifact` with a `pattern` puts each artifact in its own directory only when more than one matches, and the nightly has one job. This is a latent defect of S2.2a's workflow generator. Both answers as recommended:

1. **A small separate PR now** (ground rule 11, stop the line): the generator downloads each job's artifact by name into its own `records-<job>-<attempt>/` directory, test-first. The nightly is proven by a run by hand on the branch. The PR also carries S3.2a-2's close-out.
2. **The race row is pulled forward from S3.2b into that PR:**
   - `go test -race ./...` on every PR, with cgo on for that row alone (ADR-0015 §3.6, residue item 9), and its planted-race proof;
   - a nightly row that runs `internal/runtime` 20 times under `-race`.

   goleak and the second OS stay in S3.2b (its item 7 shrinks to goleak and the tripwire; item 8 is unchanged). About +1 point.

### Owner decisions, 2026-11-05 — branch protection

1. **No required status check on `main`** (owner: "lets not do branch protection"; it had been open since the roadmap review of 2026-11-04). The `protect-main` ruleset (deletion and force-push blocked, 2026-11-02) stays as it is. The planned addition of `strict-gate` as a required check (S1.1a, "Still open for the owner") is dropped: the owner merges by hand after CI, and reports main's CI.

### Owner decisions, 2026-11-05 — S3.2a-2's design (after the architecture review)

The review ([s3-2a-2-design-architecture.md](../reviews/s3-2a-2-design-architecture.md): 2 blockers, 15 should-fix, 5 later) raised three owner questions, all answered as recommended; [s3-2a-2-design.md](s3-2a-2-design.md) v2 places every finding:

1. **F14 — table writes join the intake.** A live table write enters the same queue as events, and the router applies it in order, so an event never sees a write made after it arrived, and a recording can hold every write at its place. The write call waits until the router has applied it; S3.3's `Table` API uses this path. SEMANTICS §4's "intake order live" now includes writes.
2. **F5 — a drain ends the app's input.** After its drain, `Send`, ticks and table writes for that app are refused, and its state stays readable. This matches Stop = stop sources, drain, detach (ADR-0012 §3), and a recording's stop record is always its last. S3.3's `Start` after `Stop` builds a fresh app.
3. **F10 — a body's panic resets that key**, as a purge does. Its state and timers go; its buffered events stay and start it fresh. The panic is counted, and the walk continues for every other key. `partition` recovers it, so its invariants hold (ADR-0012 §6 annotated).

### Owner decisions, 2026-11-06 — S3.2b's plan check

Seven questions, asked in plain language with the options ranked by the accuracy of what a rule detects; all seven as recommended. The readings are under the S3.2b card.

1. **A plain filter rule's alert goes out as soon as its stream accepts the event** (Q1). Before, every rule waited for its stream's clock to pass the event, which patterns need and a filter does not.
   - **Why:** a lone alert on a quiet stream could wait for the next event, hours later (example 07: a grant at 10:00, the next at 13:00, the 10:00 alert at 13:00). An accepted event is never dropped, and replay gives the same alerts as live.
   - **Cost, accepted:** a rate limit compares event times in arrival order. When two events for one key arrive out of order inside one interval, one alert can stand where the written rule gives two: with `first every 10 min`, 10:11 then 10:00 arriving give one alert.
   - **Rejected:** waiting only on rate-limited rules — exact, but late by the stream's lateness allowance, it needs `idle after` on their streams (a language change), and an event arriving late after a quiet spell is dropped; waiting always, as before.
   - The idle-key purge stays on the clock; the deploy check (TTL ≥ every rate-limit interval) means a purge never changes an alert. SEMANTICS §8 and SPEC §5.1 are annotated with S3.2b-1's design. About +0.5 point.
2. **S3.2b runs S3.1's routine and splits along its card's line** (Q2): S3.2b-1 (items 1, 2, 6, 9; about 7 points), then S3.2b-2 (items 3–5, 7, 8 and the recorder; about 6). Why: each half gets its own design review and break-it. As one sprint it would fit the 100-commit limit (PRs #10 and #11: 41 and 26 commits), so that is not the reason.
3. **`text_invisibles` can be read on every stream, and a declaration of it other than a non-optional `bool` is a deploy error, E-TYPE-001 at the declaration** (Q3, review F6 and F7 of S3.1-2). The engine's own flag is the one value read. Today an undeclared read is E-NAME-001, and a wrong-typed declaration slips through and can make a rule silently never match. A language change: SPEC's change log and an invalid example, in S3.2b-2.
4. **Exit 8's zero allocations cover every per-event stage** (the ingest step, the key, the clock, the filter, the rate limit), measured on the one-thread replay path (Q4). The live hand-off from the router to a shard gets a measured per-event budget as a tripwire, and ADR-0010 §1 gets a dated note. Rejected: reusing hand-off buffers across goroutines, the bug class ADR-0010 §4 rejects for events.
5. **The second OS of the determinism proof is macOS** (Q5): free for a public repo, a different OS and processor from Linux CI, and the toolchain already installs there.
6. **`go.uber.org/goleak` v1.3.0** (Q6; approved 2026-11-01, ADR-0015) enters `go.mod` in S3.2b-2, test-only, MIT. Its own tests' modules enter `tools/deps-allowlist.json` as "goleak's graph": testify v1.8.0 (MIT), go-spew v1.1.1 (ISC), go-difflib v1.0.0 (BSD-3), yaml.v3 v3.0.1 (MIT and Apache-2). A scratch module showed `go.mod` gains goleak alone.
7. **The tripwire's advisory ceilings** (Q7; ADR-0015 §3.11): partial-count `none` until patterns exist (S4.1); sink-depth 1,024, the sink queue's capacity; drained_pending 0, since a filter rule holds no timers. The outbox ceiling stays blocking at 65,536.

### Owner decisions, 2026-11-06 — S3.2b-1's design (after the architecture review)

The review ([s3-2b-1-design-architecture.md](../reviews/s3-2b-1-design-architecture.md): 2 blockers, 7 should-fix, 3 later, each proven with a scratch program) and QA's test material raised six questions, asked in plain language with the options ranked by accuracy. [s3-2b-1-design.md](s3-2b-1-design.md) v2 places every finding.

0. **`plan`'s tests may read `.cep` programs through the parser and the validator, and `playback`'s through the parser** (as recommended): test files only, in `tools/importcheck/rules.json`'s `test_imports`. Tests then run the real rule text, not a hand-written copy of the parser's output.
1. **D1 — a plain rule forgets a key on its own stream's time** (review F2, as recommended). Its keys purge on the stream's admission watermark (and at the drain and the end), never on the floors that idleness or the virtual clock raise.
   - **Why:** in a replay with two streams, or live after a stream goes quiet, the rule clock can already be past an accepted event; purging on it re-opened a suppression. With `first every 5 min`, grants for one account stamped 08:30 and 08:32 on a stream lagging another at 10:00 gave two alerts; the rule gives one.
   - **Cost, accepted:** on a quiet stream keys stay until its next event or the stop.
   - **Rejected:** starting the expiry from the rule clock (fewer duplicates, some remain); accepting duplicates.
2. **D2 — example 07 is limited per tenant** (review O2, as recommended): `partition by tenantId of ConsentGrants`. A tenant's alert no longer silences another tenant's for 5 minutes. Examples 05 and 09 keep showing a shared limit; the corpus gains its only partitioned plain rule. A spec-corpus change.
3. **D3 — a derived stream's `ts` declared as anything but `timestamp` is a deploy error with a code** (review F9 and O3, as recommended): E-TYPE-001 at the attribute. The engine fills `ts` with the output time, which a text or number field cannot hold. A language change.
4. **D4 — a select that can be null, bound to a non-optional output attribute, is a deploy error** (review F9; ≠ R: the recommendation was to send the alert with the field empty and warn at deploy). The author wraps it in `coalesce(...)` or declares the attribute optional. Output fields always honour their declaration, and no alert is lost at run time. A new code, E-NULL-003, and a language change; no corpus program is rejected (read 2026-11-06).
5. **D5 — D3 and D4 land in S3.2b-1** (as recommended): the planner relies on them, so it never sees those cases. S3.2b-1 grows from about 7 to about 10 points: D3 and D4 +2, D1 +0.5, the review's other fixes about +0.5.

Not an owner decision, recorded for the record: the rate anchor lives in the body's per-key state, as ADR-0006 §2's 2026-11-05 annotation (from S3.2a-1's design v2) already records; design v1 had moved it without saying so (review F5).

### Owner decisions, 2026-11-06 — S3.2b-1's review and break-it

The combined-build review ([s3-2b-1-combined-architecture.md](../reviews/s3-2b-1-combined-architecture.md): 0 blockers, 3 should-fix, 6 later) and the QA break-it ([s3-2b-1-breakit-qa.md](../reviews/s3-2b-1-breakit-qa.md): 1 blocker, 2 later) raised three questions, asked in plain language with the options ranked by accuracy:

1. **Multi-part partition keys are supported** (break-it B1; ≠ R: the recommendation was to refuse a stream keyed twice and put multi-part keys in the backlog). `partition by k of S, j of S` passed the validator and the planner kept only the last key, so different (k, j) pairs merged and alerts were lost. Each combination of key parts is its own key: its own rate limit, state and expiry; a null in any part drops the event for that rule, counted; parts may differ in type, matched position by position across streams.
   - **Syntax: grouped per stream, `(k, j) of S`** (as recommended), so a swapped pairing between two streams is visible at review. Naming one stream twice is then a deploy error pointing to that form.
   - **No limit on the number of parts** (≠ R: the recommendation was up to 4, keeping keys fixed-size and routing allocation-free). The single-part key, the common case, stays allocation-free; a multi-part key may allocate.
   - **Until then (as recommended): S3.2b-1 refuses a stream named twice with E-PART-004**, so no alert is lost in between; the rule stays once grouped keys arrive.
   - **The owner: "make sure what I decided is implemented in near future. don't drop anything."** Multi-part keys are S3.2b-2's, with their language-design step first.
2. **D3's error points at the `ts` attribute itself** (combined review C2; ≠ R: the recommendation was to keep the stream's declaration line and annotate D3). Model attributes gain a source position, and the stored model goldens are regenerated. S3.2b-2; until then the error names `ts` at the stream's declaration.
3. **The sprint's work is split into parts of about 10 points each** (the owner, answering where multi-part keys land). S3.2b-1 = what is built plus this fix round, about 10.5. S3.2b-2 = its own items (about 6) plus multi-part keys (about 2.5) plus D3's position (about 1), about 9.5.

*Id mapping for the records above (annotation, 2026-11-02):* v2's S1.1 → v3's S1.1a (runner, CI, coverage, event kernel) + S1.1b (analyzers, LAW Δ) — so "S1.1" in the coverage and parallel-run decisions above means S1.1a, and their exit lines are S1.1a's exits 3, 4 and 6; v2's S2.1 differential → S2.2a; v2's S2.2 → S2.2a (expressions) + S2.2b (validator); v2's S3.1 playback format → S3.2a; v2's S3.2 → S3.2a (runtime core) + S3.2b (replay loop, errors, arrival, flags); v2's rate limiting → S3.2b; v2's S4.1 and-groups, live quiet key and drain → S4.2.

### Owner decisions, 2026-11-06 — the docs restructure

Asked to bring the docs up to date so that old information is read only when it is needed, with links backward and forward. As recommended unless marked.

1. **The sprint plan holds only the live plan.** Closed cards and the old status lines move word for word to [history.md](history.md), the owner's decisions to this file. At close-out the closed card moves there and the status line is replaced, the old one appended to history's log.
2. **Every point-in-time document opens with a "Historical" line** naming what supersedes it and linking its siblings and the sprints before and after.
3. **Stale status is rewritten; a changed decision is annotated** (ground rule 4).
4. **The changes land as their own PR now** (≠ R: the recommendation was to ride S3.2b-2's PR), together with S3.2b-1's close-out commit; S3.2b-2 starts from `main` after it merges.
5. **Known issue S2.2a-1 is closed:** the fuzz rows are blocking since PR #13, and fuzzing nightly is the chosen schedule, not a defect.
6. **The one-module check** ([ADR-0001](../architecture/adr/ADR-0001-module-and-package-layout.md) §1) **joins S1.1c's list.**
7. **SPEC §0 names its current revision**, rev 4; the language is unchanged.
8. **Three lasting rules from retros join the sprint model** ([§10](00-sprint-model.md#10-the-quality-bar)): a design claim about a library's behaviour is proven by a scratch program before review (S3.1-2); a sprint that adds a CI workflow runs it once by hand and reads its summary (S3.2a-2); a guard test counts only once it is shown red with the line it guards removed (S3.2b-1).
9. **The docs link checker becomes a gate row in this PR** (≠ R: the recommendation was S1.1c): `doclinks`, at T1–T4, fails on any relative link or `#anchor` in a tracked Markdown file that does not resolve.

### Owner decisions, 2026-11-06 — the code graph re-indexes itself

Asked to make sure `gitnexus analyze` runs automatically when the code changes.

1. **Nothing at OS level** (≠ R: a macOS launchd job watching `.git/logs/HEAD` was proposed first; the next recommendation was git hooks in `.githooks`). No launchd, systemd or cron job.
2. **A Claude Code hook keeps the index at HEAD**, as recommended: [`gate/hooks/gitnexus_reindex.py`](../../gate/hooks/gitnexus_reindex.py), registered in `.claude/settings.json` for every prompt and for every Bash call that runs git. When HEAD differs from the commit the GitNexus registry records, it starts `gitnexus analyze --index-only` in the background. A `git pull` in the owner's own terminal is picked up at the next prompt, before the graph is used.

### Owner decisions, 2026-11-06 — S3.2b-2's plan check

The owner released the sprint the same day ("lets resume the work in current sprint"). Three questions, asked in plain language with the options ranked by the accuracy of what a rule detects and what a replay reproduces; all three as recommended. The readings are under the S3.2b card.

1. **A recording keeps a rejected live event as a "rejected" line** (Q1). Live, a payload that fails its stream's schema is dropped and counted (SEMANTICS §10). The recorder writes a line naming the stream, the arrival stamp and the reason; replay counts it and skips it, so replaying a recording gives the live run's alerts and its error counts. A format change: a record kind beside S3.2a-1's D3 records, about +0.5 point.
   - **Why:** SEMANTICS §10 lets live and replay differ only in counted construct-late drops.
   - **Rejected:** leaving it out (the same alerts, but the replay's error count lower than live's); writing the payload as received (replay stops at its line under S3.2a-1's D6, so every alert after it is not reproduced).
2. **When the recording cannot be written, detection goes on** (Q2). The recording stops at the failure; the engine counts the failure and reports where the recording broke. No alert is lost; the recording is incomplete from that point.
   - **Rejected:** pausing intake until the recording can be written (alerts late, sources blocked, possibly for hours); stopping the app (every alert after the failure lost).
3. **Grouped partition keys have one spelling** (Q3). A single key is written without brackets, `k of S`; a group is two or more different attributes in brackets, `(k, j) of S`; every stream in one clause names the same number of parts. `(k) of S`, an attribute named twice in one group, and a part-count mismatch between streams are each a deploy error whose message shows the valid form. Each gets its code, its entry in SPEC rev 5's change log and an invalid example.
   - **Why:** SPEC's "one way only" rule: one spelling is easier for a generator to write and a reviewer to read. Detections are the same either way.
   - **Rejected:** accepting `(k)` as `k` and an attribute repeated in a group as named once. A part-count mismatch is an error under either option: positions cannot be matched.

### Owner decisions, 2026-11-06 — S3.2b-2's design (after the architecture review)

The review ([s3-2b-2-design-architecture.md](../reviews/s3-2b-2-design-architecture.md): 2 blockers, 10 should-fix, 8 later, each behaviour claim proven by a scratch program; the coordinator re-ran the proofs on a fresh copy) raised three questions, and the answers raised two more. Asked in plain language with the options ranked by accuracy. [s3-2b-2-design.md](s3-2b-2-design.md) v2 places every finding.

1. **The Go entry points refuse every value a recording cannot copy exactly** (review F1; ≠ R: the recommendation refused broken values and tidied harmless ones). A typed event is refused with an error to its caller when its time field differs from its timestamp attribute, a string holds malformed UTF-8, an object's text is not valid JSON already in its compact form, or a timestamp is outside the years 0000–9999. Nothing is changed silently; a recording always replays to the live run's alerts.
2. **When the recording falls behind, it stops; detection never waits** (review F2, as recommended). The recorder writes on its own goroutine behind a bounded queue; a full queue ends the recording, counted and reported with the record where it stopped, as a write error does (S3.2b-2's Q2). **The owner added: a product setting turns recording off entirely.** *(annotated 2026-12-02: at a full queue the router now waits at most 100 ms per record for the recorder goroutine to take one; a recorder that takes none in that time ends the recording as before, and one that keeps taking records paces detection; [the recorder's wait at a full queue](#owner-decisions-2026-12-02--the-recorders-wait-at-a-full-queue).)*
3. **A recording keeps each payload as sent**, its whitespace removed, undeclared fields included (review question C, note open point 4; ≠ R: the recommendation recorded declared fields plus counts). Replay decodes the same bytes and so counts unknown fields and flag overrides exactly. Recordings can hold fields no rule reads.
4. **Recording is off unless turned on** (≠ R: the recommendation was on unless turned off). A deployment that says nothing records nothing; the setting is the deployment's (S3.3's `Deploy`, then `cepd`).
5. **S3.2b-2 stays one sprint** (as recommended): about 12.5 points after the review's fixes and these answers, under the 13-point cap. The gate checks land with the code they guard.

Not owner decisions, recorded for the record: the tripwire keeps a ceiling per metric with an optional per-rule override, so every metric and rule pair has a ceiling as ADR-0015 §3.11 requires (review F10, question D); the review's F19 (skip ticks for apps with no idle stream) is rejected, since a caller's tick raises the stamp that later `time arrival` events take.

### Owner decisions, 2026-11-06 — S3.2b-2's review and break-it

The combined-build review ([s3-2b-2-combined-architecture.md](../reviews/s3-2b-2-combined-architecture.md): 1 blocker, 3 should-fix, 3 later) and the QA break-it ([s3-2b-2-breakit-qa.md](../reviews/s3-2b-2-breakit-qa.md): 4 blockers, 3 should-fix, 1 later; two blockers the review's too) raised two questions, asked in plain language; both as recommended. The coordinator re-ran every behaviour finding: all reproduce.

1. **Stopping an app waits for its recording only until the stop's deadline** (review C4). If the recording has not finished by then — a stuck disk — it is marked failed and the stop still reports success, every alert having gone out. Rejected: not waiting at all (the recording's status not final when the stop returns); today's behaviour (the stop fails with a timeout although detection did not).
2. **The per-rule burst gauge (`RuleStats.OutboxHigh`) is left out of the live-equals-replay check** (break-it S3). It measures what one worker holds at once — a capacity mark, like the queue high-water marks — so it depends on the number of shards; alerts and every detection counter must still match exactly, and the runaway-rule ceiling keeps working per worker. Rejected: counting it across all workers (more bookkeeping on the hot path).

### Owner decisions, 2026-11-06 — the open items after S3.2b-2

Asked for the decisions open for the owner; four questions in plain language, all answered as recommended.

1. **Two lasting rules join the sprint model** ([§10](00-sprint-model.md#10-the-quality-bar)), both from S3.2b-2's retro: a fix round's changes run under the race detector before T4 (a fix there made a data race found only at T4); a sprint that adds a CI job opens its PR as a draft to get that job's first run, and marks it ready after reading it (the gate workflow runs on pull requests only). *(Changed 2026-12-04, the second rule: every PR opens at the branch's start as a normal PR, not a draft — [owner, 2026-12-04](#owner-decisions-2026-12-04--pushing-commits-and-pull-requests).)*
2. **The spec-cleanup pass runs now, before S3.3**, as sprint S3.2c: the five contradictions of known issue S2.2b-1, the two notes of the grouped-key evaluation, and integer overflow (S3.2b-1-1). Why: the spec rule writers and generators read is made consistent before more is built on it, and overflow is a correctness bug, which ground rule 10 keeps open no longer than 30 days. Rejected: inside S3.3 (at its cap); before the release (overflow open for weeks).
3. **Integer overflow is an expression error for that rule** (known issue S3.2b-1-1): as division by zero is, the event is dropped for that rule only and counted; other rules see it. No rule acts on a wrong number. Rejected: clamping to the largest value (a selected value is wrong); wrapping, documented (a huge product turns negative and the alert is missed). A language change: SPEC's change log and a test, in S3.2c.
4. **S3.2b-2's close-out goes out as a small docs PR now**, so main's status line is current, and the merged branch `s3-2b-2/integration` is deleted from GitHub.

### Owner decisions, 2026-11-06 — S3.2c's plan check

Three questions, asked in plain language; all three as recommended. The readings are under the S3.2c card.

1. **S3.2c's card is approved as written:** the language documents agree with each other and with the code, every reserved word is listed in the spec, and integer overflow never yields a wrong value. About 3 points. Out of scope: overflow in the aggregates (S8, when they exist) and timestamps past year 9999 in outputs (S5.1's sink encoding). *(Annotated 2026-11-07, owner, [S3.2c's review and break-it](#owner-decisions-2026-11-07--s32cs-review-and-break-it), 2: a timestamp **outside years 0000–9999** in an output — before year 0000 as well as past 9999.)*
2. **The routine: QA's tests first, one review, a break-it.** A one-page design note and the build; one architecture review of the design and the code together; a short QA break-it on overflow; one fix round (run under the race detector before T4); the full gate. Rejected: the full loop (a design review before the build, for one rule applied to nine operations); the lighter routine (nobody trying the overflow boundaries).
3. **The overflow rule covers every 64-bit operation:** ints, durations and timestamps alike — `+`, `-`, `*`, `/` (the smallest int divided by −1) and unary `-` on ints, `abs`, duration ± duration, duration × int, int × duration, duration / int, unary `-` on a duration, timestamp ± duration. An overflow is an expression error for that rule, counted. Rejected: ints only (a wrapped duration or timestamp can flip a comparison).

### Owner decisions, 2026-11-07 — S3.2c's review and break-it

The combined review of the design and the code ([s3-2c-combined-architecture.md](../reviews/s3-2c-combined-architecture.md): 0 blockers, 3 should-fix, 4 later; the overflow code correct, every finding in the documents) and the QA break-it ([s3-2c-breakit-qa.md](../reviews/s3-2c-breakit-qa.md): 0 blockers, 1 should-fix, 1 later) raised three questions, asked in plain language. The coordinator re-checked every finding: all hold.

1. **The spec lists exactly the arithmetic the engine does, and `timestamp − timestamp → duration` is built now** (review R2; ≠ R: the recommendation struck it from SEMANTICS and left it for later). SPEC §5.10 gains `int × duration`, `duration / int` and unary `-` (int, float, duration), which the engine already accepts, and `timestamp − timestamp → duration`, new in rev 6, checked for overflow like every other 64-bit operation. Rejected: leaving the spec behind the engine as a known issue.
2. **The S5.1 forward covers both ends: a timestamp outside years 0000–9999 in an output** (review R3; as recommended). `timestamp − duration` can land before year 0000 as easily as `timestamp + duration` past 9999, and neither is RFC 3339. Rejected: past 9999 only.
3. **The smallest int, −9223372036854775808, is a literal a rule can write** (break-it K2; ≠ R: the recommendation forwarded it to a later language sprint). A minus sign written directly before an integer literal belongs to it where the number fits only with its sign — a param default and an expression alike; the grammar is unchanged. Rejected: a known issue with `-9223372036854775807 - 1` as the expression's workaround and none for a param default.

### Owner decisions, 2026-11-07 — S3.2c's close-out

Two questions, asked in plain language; both as recommended.

1. **The close-out lands as its own small docs PR, and the merged remote branch `s3-2c/integration` is deleted.** Rejected: the close-out riding S3.3's PR (main's status line stale until then).
2. **A lasting rule: a test parses every rule fragment the language documents quote** (S3.2c's retro, from review R1: a correction wrote `-> and not` into SEMANTICS, which the grammar refuses). The rule joins the sprint model now; the test, about half a point, joins S1.1c, the gate-extras sprint after S3.3. Rejected: building it in S3.3 (a full card); not adopting it (a wrong form reaches main whenever a sprint has no review of its documents).

### Owner decisions, 2026-11-07 — S3.3's plan check

Five questions, asked in plain language; three as recommended. The readings are under the S3.3 card.

1. **S3.3 runs in two parts** (as recommended): with the runtime's per-app lifecycle (reading 1) and the forwards on the card (reading 6), it comes to about 15 points, over the 13-point cap. **S3.3-1, about 8 points:** the public facade `cep` (`Runtime`, `Config`, `Deploy`, `AppHandle` `Start`/`Stop`/`Undeploy`, `Runtime.Close` in reverse deploy order, several apps in one running engine, `Input` with `SendRow` only, the `Table` API, `BuildInfo`), the connector contracts (`io`, package `cepio`) with `io/inmemory`, the API gate (item 5), D3's and D7's deploy errors, `Deploy`'s recording setting, `Deploy` not mutating the checked model. **S3.3-2, about 7 points:** the expect sandbox, the conformance runner with E-EXP-001 and the six planted proofs, an unknown attribute in an expect block a fault, `gate/regen-baseline` and the Tier-2 baselines, the clock freeze. Between the two merges, `Deploy` does not run expect blocks. Rejected: one sprint at about 15 (over the cap); one sprint with the baselines moved to S4.1 (the corpus outputs unlocked until then).
2. **The export check and the clock freeze are gate checks of their own now** (as recommended): `apipartition` turns the gate red on any change to the public API until `api/exports.golden` is updated; a clock-golden row turns it red on any change to `internal/clock`'s exported signatures until `api/clock.golden` is updated. S1.1c's LAW Δ block lists both when it is built. Rejected: building the LAW Δ block in S3.3 (about +2 points); moving both to S1.1c (the first public API and the clock contract unguarded for a sprint, and the clock no longer freezing at S3.3).
3. **`apidiff` runs now as well as the export list** (≠ R: the recommendation kept the export list alone until the first release). `golang.org/x/exp`'s `apidiff` compares the public API against the merge base at T4 and labels each change compatible or breaking. **A new build-time dependency, approved:** `golang.org/x/exp`, pinned in `go.mod` and `tools/deps-allowlist.json` (approved in principle in ADR-0009 on 2026-11-01). Rejected: the export list alone until v0.1.0.
4. **An expect block's lists interleave by time** (as recommended; material gap M1). Within one `given` list, the written order is the arrival order, even where its times go backwards (example 07's last block). Across lists, the next event is the earliest head of any list, each list keeping its own order; a tie goes to the list written first. Rejected: list by list as written (a whole stream arriving after another, which never happens live).
5. **S3.3-1 runs the full loop with the design panel** (≠ R: the recommendation was S3.2b-2's routine, one architecture review of the design). QA's tests first and independent; a design note, reviewed by the sprint model's blind three-reviewer panel (a breaker re-implementing from the sources, a challenger measuring the alternatives, the architect with the-fool) and then QA for testability; the build in the main session; the architecture review of the combined build and a QA break-it; one fix round under the race detector; T4. At most two agents at once (ground rule 17), so the panel runs in two waves. Rejected: S3.2b-2's routine; S3.2c's lighter one.

### Owner decisions, 2026-11-07 — S3.3-1's design (after the panel)

The blind panel on the design note v1 — the breaker ([s3-3-1-design-breaker.md](../reviews/s3-3-1-design-breaker.md): 2 blockers, 10 should-fix, 2 later), the challenger ([s3-3-1-design-challenger.md](../reviews/s3-3-1-design-challenger.md): 1 blocker, 4 should-fix, 3 later), the architect with the-fool ([s3-3-1-design-architecture.md](../reviews/s3-3-1-design-architecture.md): 2 blockers, 15 should-fix, 7 later) — and QA on testability ([s3-3-1-design-qa.md](../reviews/s3-3-1-design-qa.md): 1 blocker, 10 should-fix, 4 later; a 41-row test table). The coordinator verified every finding named below against the source. Seven questions, asked in plain language with the options ordered by the accuracy of the software; six as recommended.

1. **A stopped app stays stopped; to run it again, deploy it again** (architect A5; as recommended). `Start` after `Stop` is `ErrStopped`. *Annotates F5 of S3.2a-2 (2026-11-05, "S3.3's `Start` after `Stop` builds a fresh app"): the fresh app is the caller's second `Deploy`, so its empty tables, fresh counters and new recording are explicit.* Rejected: `Start` rebuilding a fresh app under the same handle (a reset nobody can see).
2. **A table's starting rows can be given at deploy time** (architect A4; as recommended): `WithTableRows`, applied at `Start` after the recording's header and before any source opens, so the first event never reads an empty table. Rejected: filling after `Start` with the gap documented (a false alert, or a missed one, in the first milliseconds). *(Annotated 2027-01-02, [owner](#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 9: "before any source opens" now reads: before any source emits. A source is prepared before the rows are written, so that a start which cannot get its port fails before anything is written.)*
3. **A failed delivery is retried by the destination, never by the engine** (architect A7; as recommended): the engine's flusher counts and drops, as built since S3.2a-2; S5.1's HTTP sink retries with backoff itself. *Annotates ADR-0008 §2 and SEMANTICS §10's "retry with backoff per sink config".* Rejected: the engine's flusher retrying every destination (a slow destination holds its stream's queue; one retry rule for all).
4. **Each output's canonical text is a fresh copy the destination may keep** (challenger C3; ≠ R: the recommendation was a method writing into the destination's own buffer). `OutEvent.Canonical []byte` is allocated per output. One allocation and about 13% on the encoding step; nothing to keep by accident. Rejected: the shared buffer valid only during `Write` (a destination keeping it reads the next output's text under the old one's name).
5. **A connector named in the rule file but not yet built is refused at deploy, unless the Go program binds its own for that stream, which replaces it** (QA F9, architect P2; as recommended). The message names the connector and the sprint that builds it. Example 01's `@sink(type = 'http', …)` deploys in tests and in the owner's check by attaching an in-memory destination; S3.3-2's expect sandbox never opens connectors and ignores the annotations. *(Annotated 2026-11-08, the build: example 01 itself cannot deploy before S4.1 — its pattern body is not built — so the test carries its annotation on a plain-rule program; the owner's check uses example 09.)* Rejected: deploying with a warning (an app that looks healthy and delivers nothing); deploying silently.
6. **The batch-close signal is recorded now** (breaker S7; as recommended; the challenger, the architect and QA recommended waiting for S8). The recording format already defines the `batch_end` record (`internal/playback/reader.go`, `driver.go`); the runtime writes it from this sprint, so every recording carries the punctuations SEMANTICS §10 names, and a replay against a later group rule gives the live answer. About a quarter point. Rejected: accepting and counting the signal without recording it.
7. **`apidiff` turns the gate red only when the public list did not change with the code** (as recommended): an incompatible change with `api/exports.golden` updated in the same change passes, the report printed for the PR. Rejected: red on every incompatible change until the first release (an override per deliberate change, no added safety before a release).

**Decided as recommended by the panel, unless the owner objects** (the coordinator; each in the design note v2): one allocation per `SendRow` above `runtime.Send`'s, the values slice the engine keeps (every reviewer's blocker); the app list copy-on-write behind an atomic pointer; shards build and free their own per-app state on `mAdd`/`mRemove`, with rollback; sink queues never closed (a last marker ends the flusher); the runtime, not the facade, starts and stops a source's goroutine (`archcheck` forbids `go` in `cep`); `Drain` of a never-started app returns at once; a per-app stop quiets the ticks before cancelling the sources (D3 of S3.1-1 honoured); `AttrType` on `RowWriter` and `RowReader` now; `ConnectorFactory`/`WithConnectors` now; `Deploy(ctx, name, src string, …)` kept; functional options kept, a repeated one a deploy error; `Table.Upsert`/`Delete` variadic, `Load` a multi-row upsert; `Stats.Sinks` per binding; `ErrStarted`; the facade never imports `internal/model` (the law's `""` row drops it); `apipartition` prints with positions cleared, exported fields only, every exported method whatever its receiver, and refuses an embedded field in an exported type; `apidiff` per package with the verdict read from its report text, a missing merge base a pass that says so. **A dependency surface the owner should see:** the approved `golang.org/x/exp` tool brings `golang.org/x/mod`, `x/sync` and `x/tools` into `go.mod` (four pinned, build-time) and ten more modules into its graph, never built (`x/net`, `x/sys`, `x/telemetry`, `go-cmp`, `goldmark`, `x/tools/go/expect`, `x/tools/go/packages/packagestest`, …); all listed in `tools/deps-allowlist.json`.

### Owner decisions, 2026-11-08 — S3.3-1's review and break-it

The architecture review of the combined build ([s3-3-1-combined-architecture.md](../reviews/s3-3-1-combined-architecture.md): 1 blocker, 5 should-fix, 5 later) and the QA break-it ([s3-3-1-breakit-qa.md](../reviews/s3-3-1-breakit-qa.md): 6 blockers, 6 should-fix, 3 later) raised two questions, asked in plain language with the options ordered by the accuracy of the software; one as recommended. The coordinator re-ran every red test and the review's race program: all reproduce.

1. **An app's clock starts at `Start`** (review S1; as recommended). No idle tick reaches a deployed app until it is started, so its time cannot move before its starting table rows are loaded, and a slow `Start` can never produce a false "nothing happened" alert once S4.1's absences arrive. Rejected: the clock running from `Deploy` (ticks recorded before the tables exist).
2. **A source that panics is not recovered: it ends the process** (break-it, blocker 4's question; ≠ R: the recommendation caught it as a sink's panic is caught and reported it in the stop report). A source's programming error stays impossible to miss. The two crashes the break-it found are fixed at their roots instead: `inmemory.Source` survives a second `Open` (a redeploy reusing it), and `Deploy` refuses a `ConnectorFactory` that returns no connector without an error. Rejected: recovering a panicking source and reporting it.

### Owner decisions, 2026-11-08 — S3.3-1's close-out

Three questions, asked in plain language; all as recommended.

1. **The close-out lands as its own small docs PR.** Rejected: riding S3.3-2's PR (main's status line stale until then).
2. **The sprint's branches are deleted, local and remote** (`s3-3-1/integration`, `s3-3-1/qa`, `s3-3-1/qa2`, `s3-3-1/breakit`; every commit on them is on `main` by patch, checked with `git cherry`). Rejected: deleting the local ones only; keeping all.
3. **A lasting rule: a gate row that passes when its input is missing gets a test, red first, that the CI job supplies that input** (S3.3-1's retro: the `apidiff` row passed with nothing compared in CI's one-commit checkout, found only after T4; `ci-fresh` proves the workflow is regenerated, not that each row has what it needs). The rule joins the sprint model now. Rejected: leaving it a retro note.

### Owner decisions, 2026-11-08 — S3.3-2's plan check

Three questions, asked in plain language and asked twice (the first wording was too abstract; the second, with a worked example each, gave the same three answers); one as recommended. The readings are under the S3.3 card.

1. **An expect block runs with the deployment's param values, and a different result refuses the deploy** (≠ R: the recommendation ran the blocks with the file's defaults and warned when the deployment's values changed a block's result). The sandbox runs the plan that will be deployed; an override that changes what a block asserts (example 09's `${lookback}` at 2 h instead of 1 h: one alert where the block expects two) cannot be deployed without editing the block. No warning code. Rejected: the defaults plus a warning (+0.25 point); the defaults only (an override never compared with the blocks).
2. **A mistake inside an expect block is its own deploy error, found before any block runs** (as recommended): a `given` or `then` naming an unknown stream or table, a field its stream or table does not have, or a value of the wrong type → a new static code beside E-EXP-001 (named in the design), at the mistake's position: one new entry in `errors.md` and a line in SPEC's change log, no grammar change (the owner asked why the language changes; it does not: its error list gains a code). Confirmed when asked again. It closes S3.2a-1's break-it forward (an unknown attribute in a hand-written block read as null). Rejected: reporting it as E-EXP-001 (a wrong rule and a wrong example would read alike).
3. **S3.3-2 runs the full loop with the design panel** (≠ R: the recommendation was one architecture review of the design). As S3.3-1: QA's tests first and independent; a design note; the blind panel (breaker, challenger, the architect with the-fool) in two waves of at most two agents, then QA for testability; the owner's decisions; the build in the main session, test-first; T2, T3; the architecture review of the combined build and a QA break-it; one fix round under the race detector; T4; one PR. Rejected: one architecture review of the design (S3.2b-2's routine); the lighter routine (S3.2c's).

### Owner decisions, 2026-11-09 — cep-vscode's findings VSC-F1 to VSC-F4

cep-vscode's sprint S1 found four defects in cep and marked them forwarded to cep's known issues, which they had not reached. The owner directed the fix; two questions were asked in plain language, both answered as recommended.

1. **The four are recorded in [known issues](../product/known-issues.md), then fixed at once in their own PR from `main`, outside a sprint** (the owner's direction). The fix ran tests first (one red run), an architecture review and a QA break-it of the diff, one fix round, T4's lint and test jobs locally, and the full T4 in the PR's CI. The review found two older disagreements between `grammar.lark` and the engine (known issues VSC-R1 and VSC-R2), left for the owner to place.
2. **A backticked name takes `grammar.lark`'s form: an ASCII letter or `_` first, then ASCII letters, digits, `_ - .` and spaces; any other backticked name is `E-SYN-001` at its opening backtick** (VSC-F2; SPEC rev 8). The engine's lexer and `grammar.ebnf` change to match. Rejected: a digit first allowed (a new form in all three places); the engine's loose form everywhere (empty and all-space names).
3. **E-STR-001's message names the quote the string opened with, and the catalogue's title says "one-line string"** (VSC-F4). Rejected: one neutral message for both quotes.

### Owner decisions, 2026-11-09 — after PR #25's merge

Two recommendations, both accepted ("do 1, 2").

1. **The merged branch `fix/vsc-known-issues` is deleted, local and remote** (every commit on `main` by patch, checked with `git cherry`).
2. **Known issues VSC-R1 and VSC-R2 are fixed at once, in their own PR from `main`**: `grammar.lark` ignores a BOM only where it opens the file and reads every keyword as a whole word, with a counter-example file each (three in all), as SPEC §2.1 and the engine already had (SPEC rev 9). Rejected: leaving them for a language sprint.

### Owner decisions, 2026-11-09 — after PR #26's merge

Two questions, asked in plain language with a timeline of the failure; both answered as recommended.

1. **The merged branch `fix/lark-bom-keyword-boundary` is deleted, local and remote** (every commit on `main` by patch).
2. **The flaky `TestBreakitAddWhileAnotherAppDrains` is fixed now, in its own small PR**: first a test that forces the unlucky timing every time, then the fix; how `Undeploy` behaves would come back to the owner if the fault were the program's. It was the test's: a `Stop` cancelled before its drain ran is undone, and `Undeploy` of the still-running app then waits for the held sink until its deadline, as design s3-3-1 §3.5 and §3.6 say. The test now waits for the drain to have run before cancelling, and a new test pins the forced timing. That wait first polled without a pause, and the stress runs then stalled about 1 pair in 10 with `GOMAXPROCS=1`: the polling goroutine, the router and the shard handed the one processor to each other and starved every other goroutine, the Stop included (6.4 million passes in 20 s, the dump's other goroutines runnable). **The owner chose to investigate that stall before shipping** (as recommended; rejected: a test-only hook to signal the stop, and parking it). An exact copy of the two tests with a dump from inside the loop found it; the wait now yields on every pass (no clock read). Rejected for the first question: folding it into S3.3-2 (unrelated, and CI stays flaky meanwhile); a known-issues row for later (ground rule 11).
3. **Known issue S3.3-1-3 stays forwarded to S8** (the QA review's question on ground rule 10; as recommended): a batch end refused in the stop's window yet counted and recorded is a misleading counter until S8 builds batch windows, not a wrong detection. The test helper that relies on today's behaviour names the trap, and so does the row. Rejected: fixing it in this PR (the helper needs a new signal first, a day more and a second review); a separate small PR within 30 days. *(Annotated 2027-01-02, [owner](#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 4: brought forward to S4.1b-3, where a refused input is counted and never queued or recorded.)*

### Owner decisions, 2026-11-09 — after PR #27's merge: merged fix branches

One question, asked after the third fix PR of the day; as recommended.

1. **A standing authorisation under ground rule 3: once the owner has merged a fix PR and the coordinator has checked that every commit of its branch is on `main` by patch (`git cherry main <branch>` empty), the coordinator deletes the branch, local and remote, without asking.** Sprint branches stay with the sprint model's close-out. Rejected: asking each time; keeping merged branches.

### Owner decisions, 2026-11-09 — S3.3-2's design, after the panel

Eight questions, asked in plain language with a worked example each, after the blind panel (breaker, challenger, the architect with the-fool) reviewed [design v1](s3-3-2-design.md); seven as recommended. The QA testability agent was stopped by the owner, and the owner directed the coordinator to do that review ("you do it"), a departure from ground rule 14 recorded in [the record](s3-3-2-record.md).

1. **`Deploy` marks "not built yet" with Go's standard `errors.ErrUnsupported`**, wrapped beside the plan's own error; the conformance runner tests `errors.Is(err, errors.ErrUnsupported)`. No new public name. Rejected: a public `cep.ErrNotBuilt` (dead after S12); matching the error's words.
2. **E-EXP-002 refuses every mistake the panel found, not only unknown names and wrong types:** a missing or `null` value for a required field, the time attribute always (live refuses an event without a time, whatever `optional` says); `null` in a then-record for a required output attribute; a field written twice; a `given` or `then` naming a stream or table its rule does not use; one stream given twice (SPEC §6.8: one list per input stream); a `time arrival` stream given events; a given record setting the engine-owned `text_invisibles`. About +0.25 point. Rejected: only what prevents a false pass or a crash; only decision 2's wording of 2026-11-08.
3. **E-EXP-001 points at the expected record that did not come out**, or at `then` for an output the then-list does not have; one diagnostic per failing block. Rejected: at the block's `expect`.
4. **A Tier-2 baseline recognises an example by its content, not its position:** a new example is recorded as an addition; a removed one is recorded only when its corpus file changed; one gone with its file unchanged is refused. Rejected: by position (an insertion refuses every later example).
5. **After a SPEC revision, a changed value is recorded only for the examples the person names** (`ACCEPT=…`); any other changed value is refused as unexplained. Rejected: every changed value recorded after any revision.
6. **The rule that a "not built yet" corpus file turns red once its sprint arrives is built in S1.1c**, with the current-sprint marker S1.1c owns; S3.3-2 lists each file under the sprint the plan's corpus map gives it and checks the exact construct it stops on. Rejected: a marker built now (overlapping S1.1c's).
7. **The language refuses `optional` on a stream's time attribute now** (≠ R): a second reason under E-TIME-003, a SPEC change-log line (rev 10), about +0.25 point. The recommendation left it to a later language cleanup, since live ingest and E-EXP-002 already refuse an event without a time.
8. **S3.3-2 stays one sprint, re-sized at about 9.75 points** (7.5 + the panel's fixes + 2 + 7). Rejected: splitting the `Close` fix (S3.3-1-2) into its own PR.

### Owner decisions, 2026-11-10 — S3.3-2's review and break-it

One question, asked in plain language with a worked example after the combined review (R-S2) and the break-it (Q-S5) found the same gap: a rule reading a stream with a required `object` attribute could carry no passing expect block (no literal is an object; leaving a required field out or writing `null` is E-EXP-002, decision 2 of 2026-11-09).

1. **An `object` field in an expect block takes a string holding its JSON text, now** (≠ R: the recommendation kept the refusal with a clearer message and left object values to a later language sprint). The string must be one JSON object or array; it is stored as the Go boundary stores an object (compact, member order kept); a then-record compares the object by that text; a string that is not one JSON object or array is E-EXP-002 at the value. No grammar change: a string literal already exists (SPEC rev 10's change-log line). Rejected: letting a block leave a required object out (an event live ingest refuses).

### Owner decisions, 2026-11-10 — S3.3-2's close-out

Three questions after PR #28's merge; all as recommended.

1. **The close-out goes up as its own docs PR** (`docs/s3-3-2-close-out`), as S3.3-1's did.
2. **The sprint's branches are deleted** — `s3-3-2/integration` local and remote, `s3-3-2/qa` and `s3-3-2/qa-py` local — every commit on `main` by patch (`git cherry`).
3. **Two lasting rules from the retro:** a proof that runs at T4 only meets the real build before T4 (sprint model §10; S3.3-2's regen proof first ran at T4 and exposed a gap in the baseline key late); a test about goroutines counts those started since a snapshot by their ids, never the process's total (testing.md, rule 2; S3.3-1's `TestAddStartsNoGoroutine` flaked on main's CI as an unrelated goroutine exited).


### Owner decisions, 2026-11-10 — after PR #29's merge: merged close-out docs branches

1. **A merged sprint close-out docs branch (`docs/sN-N-close-out`) is deleted like a merged fix branch** — local and remote, without asking, once `git cherry main` shows every commit on `main`. Extends the rule of 2026-11-09 (after PR #27). Sprint branches still follow the sprint model's close-out.

### Owner decisions, 2026-11-10 — S1.1c's scope, before its plan check

Asked after a three-seat review of the S1.1c list read against `main` 9cd4188 — architecture with the-fool's pre-mortem, QA, product, each blind to the others — over the coordinator's inventory of the seventeen items the earlier decisions place in S1.1c ([inventory](../reviews/s1-1c-scope-inventory.md), [synthesis](../reviews/s1-1c-scope-synthesis.md), [architecture](../reviews/s1-1c-scope-architecture.md), [QA](../reviews/s1-1c-scope-qa.md), [product](../reviews/s1-1c-scope-product.md)). The review found the list complete but unbuildable as written: about 13.25 points; three instruments with no subject in the code; two red on landing by construction (ADR-0015 §2's instrument-id pin names ids never built as named; the strict golangci set has 271 findings in 44 production files and nine files over 500 lines); two needing network or GitHub state the gate has none of; and `docsync` (d) red today (SPEC §9 says 67 codes, errors.md has 68). **The owner set the ranking rule first: options are ordered by what improves accuracy, code health, best practice and layered architecture — "hostile build (which prevents bad code, tech-debt) + good layered architecture"; time taken and story points are not criteria.** All eight as recommended under that ranking.

1. **The golangci-lint `smells` set lands strict, fixed and loud:** the full ADR-0015 §2 set, made green by fixing the code — the long lines reflowed, the `gocritic` findings fixed, the oversize files split by concern (`internal/runtime/runtime.go` into router, shards and mailbox files, and the others likewise), functions simplified where that is clearer. Every genuine exception (an interpreter switch, the decoder's hot path) is a PERMANENT allowlist entry with `ref=` to its ADR, so the suppressions checker and the one allowlist grammar (`tools/allowlists/*.json`, ADR-0015 §3.10) land in the same sprint. Rejected: a ratchet of today's maxima (debt recorded, not paid); behavioural linters only; forwarding the row and unpinning the tool.
2. **The rule-fragment test parses fenced and inline fragments with the real grammar:** SPEC's fences tagged; a marker for inline rule fragments in SEMANTICS and SPEC; fragment entry points in `internal/parser` (pattern body, predicate, clause). Rejected: a wrapping template (placeholders defeat it); the fenced half alone (it would not catch the `-> and not` incident that made the rule).
3. **Everything buildable is built now, and S1.1c is split before G0** (ground rule 6): **S1.1c-1** = `gate/current-sprint` and the not-built expiry, `gate/law.json` + `lawdelta` + the LAW Δ block, the dependency-allowlist, licence and one-module checks, the error-code counts (`docsync` (d)); **S1.1c-2** = the strict lint set with the suppressions checker and the allowlist grammar, the `testhygiene` fence, the fragment test, `docsync` (a), registry-lint and the teeth meta-test, `govulncheck` as a nightly blocking row whose network failure is a named red, the advisory-aging row and the weekly canary workflow (decision 6). Two PRs, one at a time, both before S4.1. The subject-less nets — `todocheck`'s basic form, the build-tag law — wait for their first subject (ADR-0015 §2.2). Rejected: a follow-up card before S4.1; a public-repo card before S12; Phase 5. *(Annotated 2026-11-12, [S1.1c-3's plan check](#owner-decisions-2026-11-12--s11c-3s-plan-check), decision 5: the vulnerability scan runs at T4 as well as nightly)*
4. **The LAW Δ block carries a semantic delta per structured law file** — `rules.json: +1 edge expr → runtime`, `registry.json: +1 row …`, `exports.golden: +3 exports`, `deps-allowlist: +1 module`, `tripwire.json: outbox …`, `baseline: n blocks re-recorded` — and flags the language and architecture documents "changed — owner decision required"; one small parser per structured file, each with a planted-edit proof. Rejected: paths, line counts and flags only.
5. **Registry-lint and the teeth meta-test are rebuilt against the as-built gate:** the instrument-id pin in `gate/law.json` lists the real rows with their tiers and `lands_in`, asserted present and blocking; every row's `min_wants` is counted against its real fixture (archcheck's planted cases, the proof drivers), so weakening a fixture or demoting a row is red; ADR-0015 §2 and §3.8 are annotated to the as-built names. Rejected: the id pin alone; dropping both.
6. **Advisory aging over the known-issues file, and a loud weekly canary:** the persistent advisory state is the tracked known-issues file — a T4 row turns red when an advisory entry's first-seen sprint is more than two closed sprints back (the sprint plan's ✓ marks are the clock) without an owner-decision annotation; the canary is a weekly workflow that installs the latest tools and runs the gate, whose failure is a red run GitHub mails the owner, who files the known issue by hand. No issues API, no write permission, no store. Meets decision 3 of 2026-11-04 (S2.2a's gate shapes). Rejected: the canary without aging; dropping both.
7. **S1.1c runs the full loop without the semantics panel:** the plan check reviewed by the architect and QA; a build-ready design note reviewed by the architect with the-fool and by QA for testability; the build in lanes; a combined-build architecture review and a QA break-it aimed at the gate itself — silent passes, empty scopes, no merge base, a stale marker, a forged law edit. Rejected: the lighter routine with one review; S1.1b's no-review precedent.
8. **A forgotten marker bump is red:** a T2 test fails when `gate/current-sprint` is not the first sprint-plan row without ✓, and the sprint model's G0 gains "bump `gate/current-sprint`" as the first commit of every sprint branch, by the coordinator (a LAW Δ). Rejected: the expiry reading the plan's table directly (a Markdown table as machine-read law); the checklist line alone. *(annotated 2026-11-27: the rule as built read a marker's row only, so it held only while the open `S1.1c` umbrella was the first open row; it now places the marker by position and allows the closed row just before the first open row until that row's sprint record exists, so a forgotten bump is still red at T2 from the next G0's record on — [the names before the pattern engine](#owner-decisions-2026-11-27--the-names-before-the-pattern-engine), decision 6.)*
9. **Carried from the review as constraints on the plan check, no question asked:** the not-built expiry runs in a T4-only `gotest` row with T2 unit tests of a pure function over the plan table's row order (S3.3 < S1.1c < S4.1; a part such as S3.3-2 belongs to its row), a missing or unparseable marker fails, and `conformance/corpus_test.go`'s `notBuilt` map (or the file it moves to) is a law path; `lawdelta` runs at T1–T4 in the `lint` job (the one with the merge base) and **fails** when there is no merge base — never the silent pass of the `apidiff` row — and `main`'s own run says to read the PR's; the block is the summary renderer's own output, carried into CI's aggregated summary from the row's record; the licence check reads each module's LICENSE from the module cache; the count test fixes SPEC §9's "67 codes" on landing.

### Owner decisions, 2026-11-11 — S1.1c-1's plan check

The plan check ([s1-1c-1-plan-check.md](s1-1c-1-plan-check.md), v1 at 2dd3c13) was reviewed blind by the architect ([review](../reviews/s1-1c-1-plan-check-architecture.md): 1 blocker, 7 should-fix, 5 later) and QA ([review](../reviews/s1-1c-1-plan-check-qa.md): 2 blockers, 6 should-fix, 4 later). Both found the same two blockers, which the coordinator confirmed against the code: the `unit` row runs every Go test at T2 (`gate/runner/rows/unit.py`), so a Go expiry test cannot be T4-only; and the dependency check as drafted is red on the real tree — `github.com/kr/pretty` and `gopkg.in/check.v1` (yaml.v3's test graph, through goleak in the proofs module) are in the module graph and in no allowlist entry, and nine graph-only modules have no source on disk. Eight questions, asked with options ranked by code health (the owner's rule of 2026-11-10); all as recommended.

1. **One `deps` row with three named checks** (allowlist, licence, one-module), each with its own planted case and failure text. Rejected: three rows for one reading of the module graph.
2. **The not-built list is data:** `conformance/notbuilt.json`, a law path read by the Go conformance test, the Python expiry row and the LAW Δ parser, so a relabel is a one-line entry in the block. Rejected: the Go map kept and listed as a law path.
3. **On `main`'s own CI run the block says `LAW Δ: HEAD is main — read the PR run` and the row passes**, keyed on merge base == HEAD, never on a branch name. Rejected: diffing against `HEAD~1`, which after a rebase-merge shows one commit's delta.
4. **Licence by fingerprint for imported modules, the allowlist's field must agree; field plus liveness for graph-only modules** (no source on disk by design); stated plainly in the record. Rejected: the field alone for every module.
5. **The order of work:** the coordinator's law commit first (the marker, `gate/sprints.json`, `gate/law.json`, `conformance/notbuilt.json`, the three registry rows with stubs that fail by name, the allowlist), then QA's proofs alone, then the LAW Δ lane beside the grammar/expiry lane, then the Go loader and counts lane beside the `deps` lane. Rejected: the LAW Δ lane last.
6. **The not-built expiry is a Python gate row** (`gate/runner/rows/notbuilt.py`, T4 by the registry's tier rule), with the sprint-id grammar and the order in `gate/runner/sprintid.py`, pure, unit-tested by `pytests` at T2 — the one implementation the LAW Δ parsers and S1.1c-2's `todocheck` reuse; Go keeps a ten-line loader so `TestCorpus` reads the same file. Rejected: Go with `-skip` in the `unit` row, a `tools/importcheck/rules.json` entry and an ARCHITECTURE §3 annotation.
7. **The gate reads the sprint order from a law file, `gate/sprints.json`** (the plan table's rows in printed order with their closed marks), pinned to `sprint-plan.md`'s table by a T2 test, with `gate/current-sprint` pinned to its first open row — the pattern of `tools/importcheck/rules.json` ↔ ARCHITECTURE §3. Rejected: parsing the Markdown table at T4 (the concern of decision 8, 2026-11-10). *(annotated 2026-11-27: "its first open row" now allows the between-sprints state, the closed row just before the first open row, until that row's record exists — [the names before the pattern engine](#owner-decisions-2026-11-27--the-names-before-the-pattern-engine), decision 6.)*
8. **`github.com/kr/pretty` (MIT) and `gopkg.in/check.v1` (BSD-2-Clause) are approved as graph-only allowlist entries**, dated today: every module in either tracked module's graph is listed. Rejected: exempting the proofs module's graph.

Carried without a question, from the reviews (the plan check v2 §10 places each): the LAW Δ row writes its block to `law.txt` in its row directory and the scheduler carries it into the record, every record carrying a `law` field (CI's `summarize` requires equal keys); the row is `blocking: true`, a delta of any size passes, and it fails only when it cannot read (no merge base, an untracked listed path, a parser crash) — ADR-0015 §1.3's "never blocking" is annotated to that; the block has five texts (the block, `none`, `HEAD is main`, `FAILED — see the lawdelta row`, `not run — the lawdelta row is not in this registry`); a `doc` line names the first changed heading so the flag never becomes wallpaper; proof worlds name their branches explicitly; `gate/sprints.json` entries and `notbuilt.json` entries name rows, never parts.

### Owner decisions, 2026-11-11 — S1.1c-1's design, after the reviews

The design note ([s1-1c-1-design.md](s1-1c-1-design.md) v1 at fef1c03) was reviewed blind by the architect with the-fool ([review](../reviews/s1-1c-1-design-architecture.md): 1 blocker, 7 should-fix, 4 later) and by QA for testability ([review](../reviews/s1-1c-1-design-qa.md): 1 blocker, 14 should-fix, 7 later); the coordinator verified every claim that changes the design against the code (no `go mod download` in CI's setup and no `needs` between the `lint` job's rows; `git diff --numstat -z` prints a rename as an empty path and two names; `go mod graph` holds `go` and `toolchain` nodes; Python's `$` accepts a trailing newline; SPEC's heading is `## 9. Canonical form`; every G0 file carries a `note` key). Seven questions, options ranked by code health; all as recommended. The rest of the findings are design-text fixes placed in v2 §10.

1. **CI warms the module cache by a generated setup step:** `gate/ci/generate.py` gains `NEEDS_MODULES = frozenset({"deps"})` beside `NEEDS_HISTORY`; a job holding such a row runs `go mod download all` in `.` and in `gate/proofs` before any row; the `deps` row itself stays offline (`GOPROXY=off`); a test pins the step. Rejected: `deps` at T4 after `apidiff` (no T2/T3 check, still a race); the row fetching for itself (breaks the offline rule for rows).
2. **The block names uncommitted law edits:** at a local tier, when `git status --porcelain -- <law paths>` is non-empty, the block ends with `LAW Δ: <n> law files have uncommitted edits (not shown)`; the row still passes. Rejected: commits only.
3. **A document's line prints `§<n>` for a heading that starts with a number, else the heading's text, and `(first of <k> hunks)` when the file has more than one changed region.** Rejected: the heading text only, first hunk only.
4. **The `code` and `workflow` kinds are grouped last, one line per manifest entry** (`gate/runner/: 7 files +120/−40`); the law data files and the documents keep one line each, first. Rejected: one line per file in path order.
5. **CI's record check also requires `record["schema"] == records.SCHEMA`**, and a mismatch reads `malformed: schema 1, expected 2`. Rejected: keys only.
6. **A `✓` anywhere but a plan row's id cell is an error** in `plan_rows` (`sprint-plan.md line 61: ✓ outside the id cell`). Rejected: the first cell only.
7. **The `tool golang.org/x/exp/cmd/apidiff` directive and its four `x/*` requires move from `go.mod` to `gate/proofs/go.mod`** (a coordinator item in W2): an embedder's module graph then holds only participle, x/text and goleak-as-test-only; `apidiff.py` runs the tool from `gate/proofs`; the four allowlist entries and ADR-0009 §2 say so. Rejected: leaving them in `go.mod`.

### Owner decisions, 2026-11-11 — during S1.1c-1's build

One question, after decision 7 of the design was applied: with the apidiff tool moved to `gate/proofs/go.mod`, the engine's module selects `golang.org/x/mod` and `golang.org/x/tools` at the versions `x/text` requires (v0.41.0, v0.51.0) while the proofs module builds the tool at v0.42.0 and v0.52.1, and the new `deps` row reports the split. A correction went with the question: `x/text` requires `x/mod`, `x/sync` and `x/tools` on its own, so every embedder carries them whatever the gate does; the move removes `x/exp` only.

1. **Align by pinning** (as recommended): `go.mod` keeps `golang.org/x/mod` and `golang.org/x/tools` as indirect requires at the tool's versions, with a comment saying why; one version of a module across the repository's two modules. `go mod tidy` drops the pins, and the `deps` row's two-version line then goes red — loud, by design. Rejected: approving each module at each version in the allowlist (a looser schema and two stale-version approvals); reverting the move.

### Owner decisions, 2026-11-11 — S1.1c-1's fix round

Three questions after the combined review ([architecture](../reviews/s1-1c-1-combined-architecture.md)) and the break-it ([QA](../reviews/s1-1c-1-breakit-qa.md)); all as recommended, ranked by code health.

1. **`gate/law.json` lists the six as-built law paths as `code`:** `tools/archcheck/`, `gate/ci/`, `gate/proofs/drivers/`, `ruff.toml`, `go.mod`, `gate/proofs/go.mod` (the ADRs name each as law; this sprint's dependency move was invisible in the block). A `gomod` kind with require/replace/tool one-liners follows in S1.1c-2. Rejected: the two module files only; leaving the manifest as is.
2. **A `replace` directive is red unless the module's allowlist entry approves exactly its target** by an optional `replace` field — a seventh, optional key. The proof driver's world approves its `../planted`. Rejected: always red (the driver would need a world-local module cache); report only.
3. **The block's uncommitted-edits line counts a rename once and counts an untracked file** under a law path (a new file there is a law edit the commits do not show). Rejected: untracked ignored.

### Owner decisions, 2026-11-11 — the recorder flake found at S1.1c-1's T2

T2 on the fix round went red on one test this sprint never touched: `internal/playback` `TestARecordingThatOverflowsStaysReadable` (S3.2b-2), 50 of 50 green alone, red once under a full T2's load with `Records: 0` while the file held all 64 lines. Root (verified in the code, fix branch `fix/recorder-drain-stats`): after a queue-full stop the router queues no stop marker, so `Drain` had nothing of the recording to wait for and returned before the recorder wrote its queued records; `Stats` before `Close` raced the flush. Three questions; all as recommended.

1. **Fix the root first, in its own PR** (ground rule 11: a flake stops the line and is fixed at the root, never retried): a test that forces the timing, then the fix; the owner merges it before S1.1c-1, which rebases. Rejected: a known issue with the owner's consent and a rerun; the fix inside the sprint's PR.
2. **One rule for live and stopped recordings:** `Drain` waits for a stopped recording's already-queued records as it waits for a live one, until its deadline (the decision of 2026-11-06 made no exception); after `Drain`, `Stats` counts exactly what was written. The older test that encoded "a stalled recording must not hold the drain" gets its own short drain deadline, as its sibling already had. Rejected: a stopped recording never holds the drain (the flaky test's contract would change instead of the engine).
3. **At the drain's deadline a stopped recording still flushing is marked incomplete**, as a live one is — the drain succeeds, the error names the deadline, `Records` counts what was written at the cut; `Close` still waits for the goroutine. Rejected: keeping the "queue full" message while the goroutine finishes.

### Owner decisions, 2026-11-11 — the GitNexus hook

Every commit in the main checkout runs `gate/hooks/gitnexus_reindex.py`, and every reindex — the hook's incremental one or a forced one — leaves an open GitNexus MCP server serving a stale handle (the incremental run also failed to build the full-text index on 2026-11-10); the coordinator restarted the servers by hand six times in two days.

1. **The hook restarts the servers after a forced reindex** (as recommended): it reindexes with `--force` (a full rebuild, about ten seconds) and then sends TERM to every `gitnexus mcp` process that is a child of a Claude Code process on this machine; the clients restart them on the next call. Its test plants a fake server process in a world. A small fix PR of its own, after S1.1c-1 merges. Rejected: `--force` alone (the stale handle stays); leaving it as is.

### Owner decisions, 2026-11-11 — the left-running flake at S1.1c-1's T4

T4 on the rebased branch failed once on one proof case: inside its world the `lawdelta` row was judged `left running processes`. About 75 targeted runs (alone, four in parallel, all 14 cores pinned, under a probe that names survivors) never repeated it; the row starts nothing that can outlive it and git starts no child (traced). The verdict's one source is the runner's group probe, which counts two answers alike — the group still exists, or EPERM, which macOS gives for a member caught mid-exit — and the run kept no record of which.

1. **Make the check name its cause, then a fresh T4** (as recommended): after a positive probe the runner records which answer fired and the group's members, in the row's reason and a `left_running.txt` in its folder; what counts as a failure is unchanged, so nothing is masked. The flake is known issue S1.1c-1-1, forwarded with the owner's consent; its root is fixed on its next occurrence, which now explains itself. *(Annotated 2026-11-12: it recurred at S1.1c-2's lane A T2 with `EPERM: no member listed`; the cause was proven — macOS answers EPERM for a process group whose only members are zombies — and the root was fixed in its own PR: [decisions, 2026-11-12](#owner-decisions-2026-11-12--the-left-running-flakes-root-s11c-1-1).)* Rejected: hunting further before anything ships (hours, no guarantee); waiting briefly for a process mid-exit before declaring it left (changes the rule without proof of the cause, could hide a short-lived real leftover).

### Owner decisions, 2026-11-11 — S1.1c-1's close-out

Two questions after PR #31's merge; both as recommended.

1. **The sprint's branches are deleted** — `s1-1c/integration` local and remote, the six lane branches local — every commit on `main` by patch, and the one QA commit split when it landed has all its files there too.
2. **The close-out goes up as its own docs PR** (`docs/s1-1c-1-close-out`), as at S3.3-1 and S3.3-2.

### Owner decisions, 2026-11-11 — the rest of S1.1c, cut in two

Measured on `main` fd274e4 with the full ADR-0015 §2 lint set and the pinned golangci-lint v2.15.0: 308 findings in production code across 46 files — 186 long lines, 79 functions over cyclomatic 10, 15 `panic`s outside an allowlist, 12 `fmt.Print*` (most in the gate's own programs under `tools/`), 9 files over 500 lines (`internal/runtime/runtime.go` 1,536), 6 `gocritic`, 1 over five parameters — and, in tests (exempt from the complexity, length and parameter limits by §2.1), 724 long lines, 27 `panic`s, 17 unchecked errors, 6 `os.Getenv`, 2 `gocritic`. The 79 complexity refactors fall mostly in `internal/validate`, `internal/runtime` and `internal/playback`.

1. **The rest of S1.1c is two sprints, the instruments first** (as recommended): **S1.1c-2** = the instruments — the suppressions checker and the one allowlist grammar, the `testhygiene` fence, the rule-fragment test on the real grammar, `docsync` (a), registry-lint and the teeth meta-test rebuilt as-built, `govulncheck` nightly, advisory aging and the weekly canary, and the three forwards from S1.1c-1 (a `gomod` kind for the LAW Δ block, a version check for graph-only modules, up to three headings per document line); **S1.1c-3** = the strict lint set, fixed and loud (decision 1 of 2026-11-10), with its fix wave, test-first behind the conformance, determinism and coverage nets — its own plan check, which may split it again by package. The order is forced: S1.1c-3's genuine exceptions need the allowlist grammar S1.1c-2 builds. The ids follow the sprint-id grammar, which has no letter after a `-<n>` part. Rejected: the lint set first; one sprint (over the 13-point cap).

### Owner decisions, 2026-11-12 — S1.1c-2's plan check

The plan check ([s1-1c-2-plan-check.md](s1-1c-2-plan-check.md), v2 at b7e36ab) was preceded by two read-only research runs ([govulncheck and the canary](../reviews/s1-1c-2-research-vuln-canary.md); [the rule fragments](../reviews/s1-1c-2-research-fragments.md)) and reviewed blind by three seats at the owner's request ("full panel review, considering the scope holistically on what we have done in this project up to now"): architecture with the-fool ([review](../reviews/s1-1c-2-plan-check-architecture.md): 1 blocker, 15 should-fix, 14 later), QA ([review](../reviews/s1-1c-2-plan-check-qa.md): 1 blocker, 16 should-fix, 7 later) and product ([review](../reviews/s1-1c-2-plan-check-product.md): 1 blocker, 11 should-fix, 7 later). The coordinator verified every claim that changes the plan against the code: two `time.After` waits in `io/inmemory` make a sleep fence red on landing; the `-> and not` incident was written in placeholders; `parseError` keys error codes on grammar production names; the corpus is 73 files; `-scan module` is red on `main` for GO-2026-6859; five known issues are past two closed rows without a decision; the re-forecast due at S3.3's G5 was not made. Nineteen questions in four batches, options ranked by code health; seventeen as recommended, two ≠ R.

1. **S1.1c-2 is split before G0** (as recommended; ground rule 6: about 16.25 points after the reviews against the 13 cap): **S1.1c-2** = the one allowlist grammar and the suppressions row, archcheck's named exceptions read from the lists and the `testhygiene` row (the two `time.After` waits rewritten first), `docsync` (a), the teeth (`law.json`'s `instruments`, the strength-counting pin, the planted proofs of decision 10, the law catch-alls, the coverage floor as the registry's argument), `gate/known-issues.json` and its pin, S1.1c-1's three forwards, and BA13; **S1.1c-3** = the rule-fragment test, `govulncheck` nightly, advisory aging with expiring forwards, the weekly canary, BA10 and QB10; the strict lint set and its fix wave become **S1.1c-4**. Rejected: one sprint over the cap. *(Amended 2026-11-12, [S1.1c-3's plan check](#owner-decisions-2026-11-12--s11c-3s-plan-check), decision 1: S1.1c-3 split again before G0 — S1.1c-3 the documents and the clocks, S1.1c-4 the scans; the strict lint set and its fix wave are S1.1c-5)*
2. **One channel for what the owner reads at merge** (as recommended): the allowlists and the known-issues data get their own LAW Δ kinds — each changed entry one line by name — and the block's last line is `exemptions: <n> in code, <m> listed (+<d> this diff)`; a list that did not change prints nothing; no new record field, no schema move. Rejected: a notes area under the block (a record-format change; every list printed every run).
3. **Go 1.27.3 → 1.27.4 in its own small PR before S1.1c-3's G0, Go only** (as recommended): GO-2026-6859 (net/http) is fixed in 1.27.4; ruff 0.17.4 and the newer CPython builds stay for the weekly canary to find. Rejected: the bump inside a sprint; a dated exemption.
4. **The four SEMANTICS corrections are approved as worded** (as recommended), landed in their own commit, apart from the fragment markers, when the fragment test lands (S1.1c-3); meaning unchanged, the written form matching SPEC: `:98` `any of ["ignore previous"]` → `text contains_any_ci('ignore previous')`; `:128` `not HumanApprovals for 5 min` → `and not HumanApprovals[sessionId == read.sessionId] for 5 min`; `:136` `late: drop` → `late events drop`; `:180` `first every 10 min` → `output first every 10 min`.
5. **Every known issue ages, and the five overdue entries are triaged** (as recommended): **BA13** is fixed in S1.1c-2 (a module under test can fake the shim's pass beneath the proofs the new pin counts); **BA10** and **QB10** are fixed in S1.1c-3, with the clock; **BA9** keeps its rule (merge each copy when its file changes); **S2.2b-2** stays forwarded to S6.1 (the Go builder). Two gaps go to the backlog: a check of ground rule 10's 30 days for correctness bugs, and the Python sleep ban's narrowness (ruff bans `time.sleep` only; `docs/language/checks/` is not linted). Rejected: only entries marked advisory age. *(Amended 2026-11-12, [S1.1c-3's plan check](#owner-decisions-2026-11-12--s11c-3s-plan-check), decision 9: the 30-day check of ground rule 10 is built in S1.1c-3, in the aging row; the Python sleep ban's narrowness stays in the backlog)*
6. **A forward expires** (as recommended): each known issue names the sprint it is forwarded to and is red once that sprint's row closes with the issue open (the not-built list's rule). Rejected: a decision link alone. *(Amended 2026-11-12, [S1.1c-3's plan check](#owner-decisions-2026-11-12--s11c-3s-plan-check), decision 8: a forward to a sprint part expires once the sprint marker passes that part)*
7. **The fragment test is strict, errors.md included** (as recommended): every rule-like snippet in SPEC, SEMANTICS and errors.md carries an invisible marker; literal snippets parse as written; placeholder snippets parse after a fixed table binds each placeholder; the machine, not the author, decides which spans must parse (a `text` marker on a span whose tokens are all grammar or bindable placeholders is red). Not the wrapping template rejected on 2026-11-10: nothing is wrapped around the snippet. Rejected: SPEC and SEMANTICS only; literal snippets only. *(Annotated 2026-11-12, [S1.1c-3's plan check](#owner-decisions-2026-11-12--s11c-3s-plan-check), decision 2: angle placeholders are bound too, and documented-invalid snippets are a named register)*
8. **A dated exemption** (as recommended) is red at T4 and the nightly once past, shows a countdown at earlier tiers, lies at most 90 days ahead, and names a known issue (`issue` resolves to an id in `gate/known-issues.json`, so it ages to the owner). Rejected: red at every tier; a free issue number.
9. **The anti-weakening pin reaches the gate's own proof files and dedicated test files only** (as recommended); engine test files stay ordinary. Rejected: every file holding a proof (about 22 engine test files as law).
10. **All eight rows without a planted proof get one** (**≠ R**: the recommendation planted four — `vet`, `ci-fresh`, `fuzz-parser`, `fuzz-decoder` — and named the reused proof for the other four): `determinism-macos`, `race-stress`, `archcheck` and `proofs` get planted proofs of their own too, in S1.1c-2. Rejected: four planted and four exempt; all exempt.
11. **No emails: the owner checks the scheduled runs by hand** (**≠ R**, the owner's words: "no emails, I will check manually"; the recommendation confirmed the Actions email setting, added a runbook paragraph to DEVELOPMENT.md and a G0 line reading the last nightly and weekly runs). The plan relies on no notification; the canary's summary still opens with the available upgrades.
12. **The nightly scan is red for any known vulnerability in anything the repository uses**, the standard library at the pinned Go included, whether or not the code calls it (`-scan module`; as recommended). Rejected: red only when a vulnerable function is reachable. *(Amended 2026-11-12, [S1.1c-3's plan check](#owner-decisions-2026-11-12--s11c-3s-plan-check), decision 4: the rule stands; `-scan module` does not reach it (test-only and gate-tool modules), so the gate reads the vulnerability database itself)* *(Amended 2026-11-13, [S1.1c-4's plan check](#owner-decisions-2026-11-13--s11c-4s-plan-check), decisions 1 and 5: a module the register marks never built is named, not red; the pinned Go tools' build information is read from S1.1c-5)*
13. **Known-issue ages live in `gate/known-issues.json`**, a law file pinned to the Markdown table (as recommended; the sprint-order pattern).
14. **`golang.org/x/vuln` joins `gate/proofs/go.mod` as a `tool`** (as recommended; ground rule 3): v1.9.0, BSD-3-Clause, with `github.com/google/go-cmdtest` and `github.com/google/renameio` (Apache-2.0, graph-only) approved in the allowlist, and `go.mod` taking `golang.org/x/telemetry v0.0.0-20261010193011-f71dc92da45e // indirect` so both modules select one version. Nothing new is compiled into the engine. *(Superseded 2026-11-12, [S1.1c-3's plan check](#owner-decisions-2026-11-12--s11c-3s-plan-check), decision 4: x/vuln is not added)*
15. **ARCHITECTURE §3 lists every Go package in the module** (as recommended), the gate's three Go programs included.
16. **ruff's six waivers move to `tools/allowlists/ruff.json`** in the one grammar, checked both ways against `ruff.toml`; each `# fmt: skip` keeps a short reason on its line and is counted (as recommended). Rejected: metadata in TOML comments; the waivers left as they are.
17. **The dependency register stays its own file and gains `sprint` and `ref`** (the decision that approved each module), checked by the same validators (as recommended). Rejected: unchanged; converted to the one grammar.
18. **The weekly canary also runs on a pull request that changes `gate/canary/` only** (as recommended), so S1.1c-3's PR gives it its first run.
19. **The whole-program `-> and not` is refused E-PAT-005 at the `and`**, an existing code, with a counter-example file under `docs/language/invalid/` (as recommended); the catalogue and its counts are unchanged. *(Amended 2026-11-12, [S1.1c-3's plan check](#owner-decisions-2026-11-12--s11c-3s-plan-check), decision 3: E-PAT-005's rule and fix text also name this form)*

Carried without a question (each follows an ADR or a recorded decision): the sleep fence excludes `gate/proofs/` (ADR-0015 §2.1); the clock exception for `internal/window/cron.go` is dropped until S9.1 builds the file (ADR-0015 §2.2); `gate/`, `tools/`, `.githooks/`, `Makefile` and the language corpus join the law manifest whole (ADR-0015 §1.3); the coverage floor becomes the registry's argument. Before S1.1c-2's G0 the coordinator re-annotates the forecast (due at S3.3's G5, not made).

### Owner decisions, 2026-11-12 — S1.1c-2's design, after the reviews

The design note ([s1-1c-2-design.md](s1-1c-2-design.md) v1 at 0d6ac6c) was reviewed blind by the architect with the-fool ([review](../reviews/s1-1c-2-design-architecture.md): 4 blockers, 14 should-fix, 13 later) and by QA for testability ([review](../reviews/s1-1c-2-design-qa.md): 4 blockers, 10 should-fix, 5 later). Both found that v1's recognisers and strength rule were written from expectation rather than measured: `tokenize` gives one comment token per line; the pinned ruff honours skip forms v1 missed; the pinned golangci-lint honours `// nolint:x` and `///nolint:x`; v1's strength rule was red on eight real drivers and green on a hollowed one. The coordinator re-ran the tool claims; v2 measures every recogniser and rule first and pins the tables in tests. Two questions; both as recommended.

1. **Each added or removed in-code exemption is named in the LAW Δ block** (as recommended): when the count of `//nolint` directives and `# fmt: skip` markers changes, the block names each one — path, line, linter, kind, sprint and `ref` — capped like other lists. Rejected: the count alone (S1.1c-4's bulk waivers would arrive as one number).
2. **BA13 closes as fixed for the accidental forge, and the deliberate forge is a named residue** (as recommended): the shim's result goes through a report file only the runner reads; a test module that writes that file itself remains possible and is named in ADR-0015 §3.6's review-only residue — every test module is a law path, so such a module is a named LAW Δ line — with a planted case documenting it. Rejected: BA13 kept open, narrowed.

### Owner decisions, 2026-11-12 — the left-running flake's root (S1.1c-1-1)

The flake recurred on 2026-11-12 and named its cause, as the decision of 2026-11-11 arranged: `left_running.txt` read `the group exists but may not be signalled (EPERM): no member listed (gone before it could be named)`. The cause, proven on this Mac (Darwin 25.6.0, three trials of three): `killpg(pgid, 0)` on a process group whose only member is a zombie (exited, not yet reaped by its parent) answers EPERM, `ps` lists that member with state `Z`, and once it is reaped the answer is ESRCH. Linux answers that such a group exists. The runner's probe counted either answer as left running, so a member caught mid-exit (an orphan awaiting launchd) read as a leftover. One question; as recommended.

1. **Fixed at the root in its own small PR before the current sprint continues** (`fix/zombie-group-probe`): a group whose members are all zombies, or that has no member by the time `ps` looks, counts as finished; a group with any live member is still left running (red, killed and named as before); a `ps` that fails stays red, never a silent pass. Known issue S1.1c-1-1 leaves the list. Rejected: fixing it inside the sprint; investigating further first.

### Owner decisions, 2026-11-12 — S1.1c-2's review and break-it

The combined build (`s1-1c-2/integration` @ e7b5d89, T3 green) was reviewed blind by the architect ([review](../reviews/s1-1c-2-combined-architecture.md): 0 blockers, 5 should-fix, 4 later) and broken by QA ([break-it](../reviews/s1-1c-2-breakit-qa.md): 4 blockers, 7 should-fix, 2 later, each a committed red test). The coordinator re-ran the break-it's tests (36 Python subtests and 4 Go tests red) and re-checked its headline claim against the pinned ruff (`# fmt:  skip` with two spaces keeps the layout). Four questions; all as recommended.

1. **BA13's second route is closed and the residue note corrected** (as recommended): the shim binds its test runner and result class before importing the module and cross-checks the tests it ran against the tests the module defines; ADR-0015 §3.6's residue names what remains — a module that deliberately writes the report file itself or rewires the shim's internals — and states that it shows in the grouped `gate/runner/` LAW Δ line, not by name (correcting decision 2 of "S1.1c-2's design, after the reviews", which said "a named LAW Δ line"). Rejected: correcting the note only.
2. **A PERMANENT exemption's `ref` resolves only into `docs/architecture/adr/` or `docs/sprints/decisions.md`** (as recommended), so every permanent exemption traces to a recorded decision; the six `tools/allowlists/ruff.json` entries now cite decision 5 of "2026-11-02 — S1.1a-1 design review (toward G1)" ("the only exceptions are per-file entries in the coordinator-owned `ruff.toml`"). Rejected: rewording the policy to any tracked document's heading.
3. **The generated-code marker is closed now** (as recommended; it predates this sprint): archcheck and the coverage tool accept `// Code generated … DO NOT EDIT.` only before the package clause (Go's own rule), and every generated file must be listed by name in a new list in the one grammar (empty today). Rejected: forwarding it to the backlog.
4. **One batched fix round, about 13 of 13 points** (as recommended): every blocker and should-fix item fixed test-first; gosec's `#nosec` waiver form forwarded to S1.1c-4 (no linter is enabled before then); the cheap later items fixed; the `gomod` kind's `godebug`/`exclude`/`retract` lines and the shared context builder to the backlog. Rejected: blockers only, should-fix items forwarded to S1.1c-3. *(Amended 2026-11-12, [S1.1c-3's plan check](#owner-decisions-2026-11-12--s11c-3s-plan-check), decision 1: `#nosec` goes to S1.1c-5, the lint set's new id)*

### Owner decisions, 2026-11-12 — S1.1c-2's close-out

At the push (G4) and after PR #35's merge; four questions.

1. **The PR opened ready for review, not as a draft** (≠ R): the sprint model's draft rule (§10) asks for a draft when a sprint adds a CI job, and this sprint adds the nightly `lint` job (`suppressions` at the nightly tier); its first run is the next scheduled nightly, which the owner checks by hand (plan check, decision 11).
2. **The sprint's branches and worktrees are deleted** (as recommended) — `s1-1c-2/integration` local and remote, the nine lane branches local, their worktrees — every commit on `main` by patch; the lanes' six unmatched commits are earlier copies of commits that landed with the same message and contents after the rebase onto #34.
3. **The close-out goes up as its own docs PR** (`docs/s1-1c-2-close-out`), as at S3.3-1, S3.3-2 and S1.1c-1 (as recommended).
4. **Two lasting rules from the retro** (as recommended): a commit that moves the sprint marker, changes a row's `min_wants` or changes a file a proof's world copies runs the `proofs` row before the next gate (sprint model §10 — W0-F1 and FX-2 were seen first at T4); a gate row that starts one process per input has a test that its process count does not grow with its inputs (testing.md, rule 2 — FX-4).

### Owner decisions, 2026-11-12 — S1.1c-3's plan check

The plan check ([s1-1c-3-plan-check.md](s1-1c-3-plan-check.md), v2 at b5ef589) was preceded by two read-only re-measures on `main` c87942d ([fragments](../reviews/s1-1c-3-research-fragments.md); [vulnerabilities and the canary](../reviews/s1-1c-3-research-vuln-canary.md)) and reviewed blind by the architect with the-fool ([review](../reviews/s1-1c-3-plan-check-architecture.md): 2 blockers, 9 should-fix, 9 later) and QA ([review](../reviews/s1-1c-3-plan-check-qa.md): 2 blockers, 11 should-fix, 7 later); a third run re-measured the fragment rule with angle placeholders bound ([R-F3](../reviews/s1-1c-3-research-fragments-angle.md)). The coordinator verified each claim that changes the plan: the fragment rule as decided turns 63 spans red on landing (59 beyond decision 4's four); v1's narrowed detector would have stopped checking 47 spans; `cep-invalid` and unbound angle placeholders let the incident pass; `govulncheck -scan module` reaches neither test-only nor gate-tool modules; S3.3-1-3 was ruled not a correctness bug on 2026-11-09; "S1.1c-4" names the lint set in code, tests and decisions. Ten questions in four batches and five to confirm; all as recommended.

1. **S1.1c-3 is split before G0, the scans first** (as recommended; ground rule 6: about 13 points against the 13 cap, S1.1c-2 having grown 44% from plan to build): **S1.1c-3** = the documents and the clocks — the rule-fragment test, advisory aging with the part rule and the 30-day clock, BA10, QB10 (about 8.25); **S1.1c-4** = the scans — the vulnerability scan and the weekly canary (about 4.75), with a plan check of its own, short where nothing moved, reviewed by the architect and QA; the strict lint set and its fix wave become **S1.1c-5**. Decision 1 of "S1.1c-2's plan check" and decision 4 of "S1.1c-2's review and break-it" are annotated; S1.1c-3's G0 commit renames "S1.1c-4" to "S1.1c-5" in the `suppressions` message, its three tests and two documents. Rejected: the scans after the lint set as S1.1c-5 (no renumbering; the scan waits behind the lint wave); one sprint.
2. **The fragment rule stays as decided, its two gaps are closed, and every red snippet is fixed in the documents** (as recommended): angle placeholders (`<duration>`, `<Stream>`, …) are bound from a closed table and parsed, an unknown name is red; `text` is legal only for a span holding a character the grammar has no token for, and is still red for the incident's shape; each documented-invalid snippet is listed by name with the stage it must fail at (grammar, lowering, or the validator test that refuses it); the twelve clauses with no production get entry points, so the pinned Fix lines keep their text; the real mistakes and the prose are rewritten, meaning unchanged, with SEMANTICS's header changed to say its code-looking snippets are rule text once placeholders are filled. The owner approves the approach now and reads the full before/after list in the design note at G1 (SEMANTICS's `every D` among them: listed as a wrong example or un-quoted). Rejected: not counting type names, units and operator names (47 spans unchecked, 34 of them rule text); a reasoned prose marker.
3. **E-PAT-005's rule and fix text also name the `-> and not` form** (as recommended): errors.md and the identical engine text, e.g. "anchor the absence on a positive event, written `… and not S[…] for D` straight after a step with no `->` before it, or use a cron window with a count"; the code, the catalogue's size and its counts unchanged; cep-vscode is told. Rejected: the text unchanged.
4. **The vulnerability scan reads the database itself** (as recommended): every module either build list selects (tests and gate tools included), the standard library and the `toolchain` module at the pinned Go, matched over the database's version ranges and held to govulncheck by a permanent table of real entries at every range edge; x/vuln is not added (decision 14 of "S1.1c-2's plan check" superseded; decision 12's rule kept). Rejected: govulncheck run three ways (four modules; an unimported vulnerable package of a gate tool unreported); `-scan module` alone. *(Amended 2026-11-13, [S1.1c-4's plan check](#owner-decisions-2026-11-13--s11c-4s-plan-check), decision 1: a finding is red unless the dependency register marks its module never built, then named and green; the pinned Go tools' own build information is read from S1.1c-5, decision 5)*
5. **The scan runs at T4 as well as nightly** (as recommended): every PR's CI fetches the database; a local strict gate uses a copy at most 7 days old (`make vulndb`) and is red, by name, without one; a PR turned red by a new advisory is unblocked with a dated exemption tied to a known issue (decision 8). Rejected: nightly only (decision 3 of 2026-11-10, annotated).
6. **The weekly canary sorts its reds by failure text** (as recommended): a named pin test failing only on a version string is listed as "pins to update" and does not fail the run; the same test failing on a hash, and any other red, fails it, named; keyed by exact test ids. Rejected: the canary rewriting the pins; the pin test reading `tools.json`.
7. **S1.1c-4's PR opens as a draft, and its branch is pushed once before the PR** for one nightly dispatched by hand, its database date quoted; the canary's first run comes from the draft PR (as recommended; sprint model §10). Rejected: a ready PR with no early push.
8. **A forward to a sprint part expires once the sprint marker passes that part** (as recommended; decision 6 of "S1.1c-2's plan check" annotated): the part order lives in `sprintid`, shared with the allowlists' check. Rejected: as decided, the whole row's close.
9. **Ground rule 10's 30-day check is built now, in the aging row** (as recommended; decision 5 of "S1.1c-2's plan check" annotated): each known issue gains `correctness` and `opened`; a correctness issue open more than 30 days is red at T4 and nightly; a correctness bug is a wrong or missed detection, a wrong emitted value, lost state, or a replay that differs; none of the eight open entries is one (S3.3-1-3 stays as ruled on 2026-11-09, decision 3 after PR #26's merge), so the clock lands green. Rejected: the backlog.
10. **BA10 is fixed by moving parity's tree hash into a plain separate process** with a time cap of its own, which the gate does not wait for at exit and a stop ends (as recommended): the known issue's "cancel flag per file" is replaced, a flag being unable to reach a read already stuck; proven first by a test that plants a stuck read. Rejected: the cancel flag.

Confirmed as recommended: (a) a syntax error's generic message names what was expected in rule words, never an internal grammar name (cep-vscode is told); (b) each documented wrong example is listed with the stage it must fail at; (c) a known issue may have no forward sprint only when a decision names it (BA9), and the three S3.3-2 entries age until decided; (d) two older findings go to known issues at S1.1c-3's G0, forwarded to S1.1c-4: neither Go module is `go mod tidy`-clean, and CI's `go mod download all` writes lines into the root `go.sum`; (e) decision 5's Python sleep-ban gap is written into the backlog (its 30-day gap is now decision 9's work). *(Annotated at S1.1c-3's G0, 2026-11-12: (d)'s two findings are known issues S1.1c-3-1 and S1.1c-3-2, both forwarded to S1.1c-4)*

### Owner decisions, 2026-11-12 — S1.1c-3's design, after the reviews

The design note ([s1-1c-3-design.md](s1-1c-3-design.md), v2 at 125819d) was reviewed blind by the architect with the-fool ([review](../reviews/s1-1c-3-design-architecture.md): 1 blocker, 15 should-fix, 11 later) and by QA for testability ([review](../reviews/s1-1c-3-design-qa.md): 0 blockers, 16 should-fix, 8 later); every finding is placed in the note's §9, the blocker (a fence of any tag but `cep` went unread, so the `-> and not` incident could return through a ```` ```text ```` fence) fixed in place. Four questions at G1; three as recommended, one ≠ R.

1. **The corrections list is approved as recommended** (the note's §5): decision 4's four, SEMANTICS's header, the 24 real mistakes rewritten to forms the grammar accepts, the 23 prose spans rewritten as prose, the 12 spans kept word for word through new entry points; SEMANTICS:178 `every D` and SEMANTICS:124's quoted wrong form `→ not B for D` listed as named wrong examples (their text unchanged); SPEC:38 `timestamp '<ISO-8601>'` unchanged and bound green; SPEC:284's history line reworded. Rejected: un-quoting the two listed spans.
2. **The two E-PAT-005 messages as proposed** (as recommended): `an absence follows its step directly: drop the -> before and not` for `-> and not`; `an absence is written and not, straight after its step: write and not instead of -> not` for `-> not`. Rejected: one shorter message.
3. **F3 is fixed now, in lane B** (as recommended): a bare number where a duration belongs outside the rule body (`watermark bounded 1`, `idle after 5`, `window delay(5)`) gets E-DUR-001 at the number, not E-SYN-001 at an earlier token. Rejected: a known issue.
4. **F5 and F7 are fixed now, in lane B** (**≠ R**; the recommendation forwarded both as known issues): `-> ->` and a trailing `->` no longer read "within comes before ->" — they get E-PAT-005 `a step must follow ->` at the token after the `->` (an existing code; the catalogue unchanged); a broken filter such as `S[a == ]` is placed at the `]`. Lane B grows to about 6.5 points and the sprint to about 9.75 items against the 13 cap.

### Owner decisions, 2026-11-13 — during S1.1c-3's build

Two questions met while landing the corrections and markers on the integration branch; both as recommended.

1. **SPEC §4.4's rule template is written with its placeholders in ⟨⟩** (as recommended; SPEC's own notation, as in `⟨rule-decl⟩`): `rule ⟨Name⟩`, `intent ⟨'one sentence'⟩`, `[partition by ⟨k⟩ of ⟨S⟩, … ttl ⟨D⟩]`, `[expect given ⟨…⟩ then ⟨…⟩]`, `[todo ⟨'open question'⟩]`, `select ⟨item⟩ [as ⟨name⟩], …`, `[output first every ⟨D⟩]`, `insert into ⟨Target⟩;` — meaning unchanged, and every line of the ```` ```text ```` fence stays checked (8 of its 12 lines were rule words only). Rejected: judging a text fence as a whole.
2. **E-PART-001's and E-PART-002's fix texts users see stay word for word** (as recommended; decision 2 of "S1.1c-3's plan check" kept such texts): the two approved errors.md edits of those Fix lines are reverted — they are pinned verbatim to `internal/validate`'s catalogue, which the research's pinned-line list missed — and the fragment test's placeholder table learns two notations instead: a list continued with a bare `…` before `ttl`, and a clause shown with its leading comma. Rejected: changing the two diagnostics.

### Owner decisions, 2026-11-13 — S1.1c-3's review and break-it

The combined build (`s1-1c-3/integration` @ 523cc39; T2 and T3 exit 0, `proofs` alone PASS 37) was reviewed blind by the architect with the-fool ([review](../reviews/s1-1c-3-combined-architecture.md): 1 blocker, 5 should-fix, 7 later) and broken by QA ([break-it](../reviews/s1-1c-3-breakit-qa.md): 2 blockers, 7 should-fix, 4 later, each a committed red test on `s1-1c-3/breakit`). The coordinator re-ran the break-it's tests (11 Go, 4 Python red) and confirmed the shared blocker in the code (a failed binding sets `notation`, so an unknown placeholder made `text` legal). Eight questions; all as recommended.

1. **One batched fix round: every blocker and should-fix fixed test-first, plus the cheap later items** (as recommended): `parity.check`'s `spawn` and `scratch` required; the finished tree child forgotten by the parity group; the parity-group cleanup on any early end of `run`; a `cep-invalid` span must fail at every kind; a doubled leading comma not bound away; `opened` dates taken in UTC. Two later items to the backlog: one source for the marker forms; checking that a validator entry's cited test exists. Rejected: blockers and should-fix only; blockers only.
2. **The generic syntax message names only what comes next, in rule words** (as recommended): `unexpected token "x"; expected a duration` — the full grammar set dropped. Rejected: the full set made readable; leaving it as built.
3. **`-> and S[…]` gets E-PAT-005 "a step must follow ->"** at the token after the `->`, like `-> ->` and a trailing `->` (as recommended; extends decision 4 of "S1.1c-3's design, after the reviews"). Rejected: leaving today's E-ORD-001.
4. **SPEC §4.4's template line `from <body>` is written `from ⟨body⟩`** (as recommended; extends decision 1 of "during S1.1c-3's build"). Rejected: adding `<body>` to the placeholder table.
5. **Table-driven Go test cases stay uncounted, a named residue** (as recommended): the fragment test's QA tables are law paths, so any edit is a LAW Δ line by file; counting their rows needs the teeth's case counter rebuilt (backlog). Rejected: building the counting now. *(This decision supplies the owner acceptance ADR-0015 §3.6's 2026-11-13 annotation, item (d), had claimed without one — review CA-S4.)*
6. **The tree-hash cap stays 300 s and is re-sized in S1.1c-4** (as recommended): known issue S1.1c-3-3 forwarded to S1.1c-4, whose draft PR runs CI on both systems and reads cold parity times; item (f) leaves ADR-0015 §3.6's residue. Rejected: accepting the warm figures as residue. *(Annotated 2026-11-13, [S1.1c-4's plan check](#owner-decisions-2026-11-13--s11c-4s-plan-check), decision 3: the cap is ten times the slowest measured parity run, 120 s on the first figures)*
7. **Go code in a ```` ```go ```` fence is a named residue** (as recommended): it is not parsed as rule text; the `-> and not` shape is still checked there. Rejected: checking the Go snippets now.
8. **The test-only import edge `internal/parser → internal/validate` is confirmed** (as recommended; the validator re-run of listed wrong examples; an external test package, no cycle); the rules file's note cites this decision. Rejected: moving the test into `internal/validate`.

### Owner decisions, 2026-11-13 — S1.1c-3's close-out

After PR #38's merge (rebase; `main` 1fec29a); four questions.

1. **`main`'s CI is green on the merge commit 1fec29a** (the owner's report).
2. **The sprint's branches and worktrees are deleted** (as recommended): `s1-1c-3/integration` local and remote, the eight lane, QA, break-it, fix and owner's-check branches local, their worktrees — every commit on `main` by patch, the four squashed on combine (the aging driver's two; fix lane E's two) by content.
3. **The close-out goes up as its own docs PR** (`docs/s1-1c-3-close-out`), as at S3.3-1, S3.3-2, S1.1c-1 and S1.1c-2 (as recommended).
4. **One lasting rule from the retro** (as recommended): a documentation-correction list is dry-run against every test that reads those documents before the owner approves it (sprint model §10).
5. **The commit-budget rule is not taken** (**≠ R**: the recommendation had the plan check state the sprint's commit budget against the 100-per-PR limit and the lanes squashed into topical commits on combine).

### Owner decisions, 2026-11-13 — S1.1c-4's plan check

The plan check ([s1-1c-4-plan-check.md](s1-1c-4-plan-check.md), v2 at 41d32e4) was drafted short where nothing moved and reviewed blind by the architect with the-fool ([review](../reviews/s1-1c-4-plan-check-architecture.md): 1 blocker, 10 should-fix, 8 later) and by QA ([review](../reviews/s1-1c-4-plan-check-qa.md): 2 blockers, 12 should-fix, 5 later). The coordinator verified each claim that changes the plan: with the database of 2026-11-11 the scan as decided is red on landing (x/net v0.61.0 GO-2026-6860 and GO-2026-6866, goldmark v1.4.13 GO-2026-5320 — modules only x/tools' `go.mod` names, which nothing compiles); upstream paused 8.1, 10.9 and 14.1 days since July; parity's CI times are recorded (warm); the deps row's `-e` fails open; `introduced "0"` is minus infinity; golangci-lint v2.15.0 is built with go1.27.0. Five questions and eight to confirm; all as recommended.

1. **The scan reads every module either build list selects and fails closed** (as recommended): a finding is red unless the dependency register marks its module never built — a field a check reads, added to the register's format, the 16 modules measured never built marked at the build, each a LAW Δ line — and such findings are named in the row's reason (id, module, version, fixed-in) and stay green; the `deps` row is red when a module marked never built is compiled; every package load error is red in both rows. Decision 4 of "S1.1c-3's plan check" and decision 12 of "S1.1c-2's plan check" annotated. Rejected: the gate computing the compiled set on each run; every selected module red as decided (three dated exemptions on day one, or pins for modules nothing builds).
2. **The database's age is the copy's** (as recommended): red when the local copy was fetched more than 7 days ago (CI fetches on every run; `make vulndb` locally); the database's own `modified` is quoted on every run and red after 30 days without a change; an outage or a stalled source is unblocked by a dated exemption for the database itself, tied to a known issue. Rejected: the database's own date at 7 days (every PR red about 12 days since July); the copy's age only.
3. **The tree-hash cap is ten times the slowest measured parity run** (as recommended; S1.1c-3-3): 120 s on the first figures (CI, trees warm: Linux 2.9–4.8 s, macOS 5.1–10.4 s); the design adds the `proofs` job's nested parity and a `stress.py` run first and raises it if they are slower; a test holds the ratio. Decision 6 of "S1.1c-3's review and break-it" annotated. Rejected: 60 s; keeping 300 s.
4. **The agreement table's real database entries are committed unmodified with a notice** (as recommended): the source (vuln.go.dev, golang/vulndb), the licence (CC-BY-4.0) and the day fetched. Rejected: synthetic entries; fetching during the test.
5. **The pinned Go tools' own build information is read by the scan from S1.1c-5** (as recommended), the sprint that first runs golangci-lint: its findings red like any module, with dated exemptions while no fixed release exists; until then the row's reason names it as not yet read, and ruff and CPython as outside the Go database. Rejected: now (15 dated exemptions on day one for a tool nothing runs); listed, never red; never read.

Confirmed as recommended: (a) the root keeps its two recorded pins (S1.1c-1's design 7) and the tidy check allows exactly that difference; `gate/proofs` is made tidy; (b) the database's zip is read in place, never unpacked; (c) the weekly canary is its own generated workflow outside the tiers — every T4 job on both systems under one candidate, caches restored never saved, the read-only token on the feeds step only; (d) a vulnerability exemption is always temporary, with an expiry and a known issue, naming one advisory in one module; (e) govulncheck is used once, outside the repository, to measure the agreement table; (f) the canary is a weekly report, not a required check: its red on `main` is not "red main" under ground rule 11; (g) `actions/cache/restore`, from the pinned `actions/cache`, falls under decision 3 of "S1.1a-2 plan check (G0)"; (h) the card is re-sized from 8 to 13 (items about 7.75), S1.1c-3-3 named in its item 3, and its acceptance line 1 reworded to decisions 1 and 2.

### Owner decisions, 2026-11-13 — S1.1c-4's design, after the reviews

The design note ([s1-1c-4-design.md](s1-1c-4-design.md), v2 at df24a18) was reviewed blind by the architect with the-fool on v1 ([review](../reviews/s1-1c-4-design-architecture.md): 3 blockers, 14 should-fix, 7 later) and by QA for testability on v1.1 ([review](../reviews/s1-1c-4-design-qa.md): 1 blocker, 13 should-fix, 5 later); every finding is placed in the note's §8, the coordinator having verified each claim that changed the design (the loader's missing `dir` and per-module versions; the installer's stamp sealed with the tree; an offline `go mod tidy -diff` exiting 1 with nothing on stdout; the canary's per-tool url and `strip` forms). Three questions at G1 and one confirmation; all as recommended.

1. **The weekly canary tries only patch releases on each tool's pinned line** (as recommended): a newer line (a new minor of golangci-lint or ruff, a new Go) is listed in the summary, never tried. Rejected: trying the newest stable release whatever its line.
2. **The canary runs the T4 jobs exactly as the gate runs them** (as recommended; clarifies confirm (c) of "S1.1c-4's plan check"): the four Linux jobs and the macOS determinism job, which installs every candidate tool and checks its parity on macOS. Rejected: every job on both systems.
3. **The `deps` row's `go.sum` line runs at every T4, local and CI alike** (as recommended; S1.1c-3-2): a tracked `go.sum` that differs from `HEAD` at T4 is red, naming the file — a local strict gate on an uncommitted `go.sum` included; DEVELOPMENT.md's T4 line says so. Rejected: only when the runner is given `--commit`; no row line.

Confirmed as recommended: the card's acceptance line 2 names as its proof `test_gomods.py`'s load-level test and the `test_deps_planted.py` tool-line case (`test_deps.py` cannot see the wiring); the card's in-scope line names `tools/allowlists/vulns.json`.

### Owner decisions, 2026-11-13 — during S1.1c-4's build

1. **More than two agents at once, by the owner's word, for this wave** (≠ the sprint model's "at most two at once unless the owner says otherwise", §6 step 4 and §11; ground rule 17's limit lifted by the owner, not changed): an explicit one-time instruction let a third agent run beside lane E1 and QA's W0c — lane E2a, the part of lane E2 that shares no file with E1 (the generator's steps, `gate/proofs` tidy, the download step's form, the cap); a second instruction let a fourth run — lane F1, the canary's code, beginning with the measurement of its pin reds. Lane E2's two lines in `rows/deps.py` (E1's file this wave) wait as lane E2b. Not a standing rule: the next wave returns to two unless the owner says otherwise.
2. **CI's module download is `go mod download all` followed by restoring both `go.sum` files** (as recommended; S1.1c-3-2): lane E2a measured the design's three forms in an empty module cache — none both leaves `go.sum` unchanged and lets every offline `go` read run (`go mod download` and `go list -deps -test ./... tool` leave `go list -m all` and `go mod tidy -diff` unable to run offline; `GOFLAGS=-mod=readonly` does not stop `go mod download all` writing `go.sum`); form D, `go mod download all` then `git checkout -- go.sum gate/proofs/go.sum`, gives exit 0 on every offline read on both platforms, and the T4 `go.sum` line proves nothing was left behind. Rejected: an online `go mod tidy -diff` step (it exits 1 by design in the root, so the step would hide a network failure); a scratch `-modfile` (not measured); leaving the known issue open.
3. **A test pins both `go.mod` toolchain lines to `tools.json`'s Go, added now in lane E2b** (as recommended): lane F1 found that no check compares them, so a Go bump could leave either stale with nothing red (about 0.25 points, inside the card's 13). Rejected: the backlog.

### Owner decisions, 2026-11-13 — S1.1c-4's review and break-it

The combined build (`s1-1c-4/integration` @ 1b06251, pushed; draft PR #40; T3 exit 0, the `proofs` row alone 38/38) was reviewed blind by the architect with the-fool ([review](../reviews/s1-1c-4-combined-architecture.md): 1 blocker, 3 should-fix, 9 later) and broken by QA ([break-it](../reviews/s1-1c-4-breakit-qa.md): 2 blockers, 3 should-fix, 1 later, each a committed red test on `s1-1c-4/breakit`); the coordinator re-ran the six red tests (each red for its reason) and confirmed the architect's three should-fix claims in the code. The PR's CI ran: the nightly and the canary's first run as designed; one `race`-row red on an S3.2b-2 runtime test. Five answers; all as recommended.

1. **The flaky `TestSinkHighIsTheLongestQueue` is fixed at its root in its own PR from `main` first** (as recommended; ground rule 11; as with #30 and #34): the test released the held sink before its queue had filled (reproduced 37 of 200 at `-cpu 2` under `-race`); the fix waits, bounded and without sleeping, for the queue to fill; the runtime unchanged; PR #41. The sprint branch rebases onto `main` after it merges. Rejected: fixing it in this sprint's fix round.
2. **One batched fix round: every blocker and should-fix fixed test-first, plus the cheap later items** (as recommended): the corrupt-member crash (BK-B1, CA-B1); the replacement also in the build list (BK-B2); a malformed `withdrawn` (BK-S1); the fetch's stamp write outside its failure handler (BK-S2, CA-L8); a canary record red for a reason other than its exit code (BK-S3, CA-L6's reason half); a Go patch upgrade filed as a break (CA-S1); an upstream format change reddening every PR with no exemption path (CA-S2); ADR-0015 and DEVELOPMENT.md as built (CA-S3); and the cheap laters — UTC calendar days (BK-L1), "no stamp" beside a zip as an integrity fault (CA-L5), one fault for an unparseable Go version (CA-L9), the tidy line keyed on the exit code (CA-L3), the candidate's docstring (CA-L7). To the backlog: the canary's commands out of `main.py` (CA-L2), the toolchain-to-runner import (CA-L1), pins keyed by row (CA-L6's other half), the `vulns` row's own one-version and never-built checks (CA-L4). Rejected: blockers and should-fix only; blockers only.
3. **`make vulndb` refuses any redirect off https** (as recommended; raised by QA's break-it): the vulnerability database carries no digest, so a downgrade redirect could serve a doctored copy; any non-https hop fails the fetch, named, the old copy kept and `fetch-error.txt` written. Rejected: leaving it.
4. **A canary break ages through a known issue** (as recommended; review CA-S3): a break the weekly canary reports two weeks running is filed as a known issue by the coordinator, so the aging row ages it (ADR-0015 §3.9's "nothing yellow becomes wallpaper"); ADR-0015 §3.2 and §3.9 are annotated with the canary as built. Rejected: the canary as a report that never ages.
5. **The flake-fix PR is pushed and opened** (PR #41, ready for review).

### Owner decisions, 2026-11-14 — S1.1c-4's owner's check

After the fix round (combined at 35526c0; T4 exit 0) and PR #41's merge (main 2a3a3af, the sprint branch rebased onto it). Three answers; all as recommended.

1. **The owner's check passes** (G4): in a scratch clone of 5585072 with its own database copy — x/text at v0.40.0 red, `vulns: GO-2026-6629 golang.org/x/text v0.40.0: fixed in 0.41.0`; x/text marked never built red in `deps`; the copy's stamp eight days back red naming `make vulndb`; an uncommitted `go.sum` line red at T4; the restored tree green; the nightly on the branch (its database date) and the canary's first summary read from the record.
2. **The rebased sprint branch is force-pushed** (`--force-with-lease`) to update PR #40.
3. **The `proofs` row's margin is read on the push's CI run first** (as recommended): over 480 s (80% of its 600 s cap) and the 31-case vulns driver is split in two by concern before #40 is marked ready; otherwise the margin is recorded as a known issue to watch. Rejected: splitting the driver now; raising the cap to 900 s.

### Owner decisions, 2026-11-14 — S1.1c-4's close-out

After PR #40's CI (gate green; the canary's summary pins only, no breaks; the `proofs` row 480.0 s of its 600 s cap) and its merge (rebase, `main` 9b923ab). Eight answers; all as recommended.

1. **The tool upgrade is taken, in its own small PR after S1.1c-4** (as recommended): `tools.json` to ruff 0.17.5 and python-build-standalone 20261110 for python 3.15.2 and python-floor 3.12.16, hashed with the installer's own code as #37 was, the pin test and the census updated; the canary's red T4 jobs then green until the next upgrade. Rejected: the canary's checks turned green while pins lag; nothing.
2. **The proof worlds reuse the outer run's tool check** (as recommended; the `proofs` row is limited by total work — 38 drivers, 1,320 s of work on a 4-core runner — most of it each nested gate run re-hashing every tool tree): the `proofs` row hands the tree digests it has just verified to its own nested runs, for that run only; an unchanged sealed tree is not re-hashed; the parity proofs still hash for real; measured first; ADR-0015 §3.2's "verified every run" annotated. This replaces decision 3 of "S1.1c-4's owner's check" (splitting the vulns driver), whose premise — that the slowest driver sets the row's time — the CI records disproved. Rejected: unit-level cases out of the drivers; a larger runner; a 900 s cap.
3. **#40 merges now; the speed-up follows as its own PR** (as recommended), beside the tool upgrade. Rejected: the speed-up inside S1.1c-4 first.
4. **`main`'s CI is green on the merge commit 9b923ab** (checked by the coordinator at the owner's request: run 43488210685, every job).
5. **The sprint's branches and worktrees are deleted** (as recommended, after the coordinator's check): `s1-1c-4/integration` local and remote, `qa`, `e1`, `e2`, `e2b`, `f1`, `f1b`, `f2`, `breakit`, `breakit2`, `fix-p`, `fix-c` local, and their worktrees — every commit on `main` by patch.
6. **The close-out goes up as its own docs PR** (`docs/s1-1c-4-close-out`), as for the last four sprints (as recommended).
7. **One lasting rule from the retro** (as recommended): a committed data file that code parses is loaded by a test (sprint model §10). Rejected: measuring a T4-only row against its cap at G2 (the speed-up addresses the cause); both.
8. **The order after S1.1c-4:** the proof-world speed-up and the tool upgrade, then S1.1c-5's plan check (the status line).

### Owner decisions, 2026-11-14 — the proof-world speed-up's measurement

After measuring the `proofs` job on `main` ef6731f (one local run, 488 s): the 38 drivers start 133 nested gate runs, 120 of them at T2–T4 with the full-tree tool check, and those checks took 1,276 s of the nested runs' 1,902 s (67%); one check is 4.5 s on a quiet machine (4 s of it the tree hash), 12.6 s at the median under the row's own load; reading every tool file's details (name, type, mode, size, inode, modification and change times) takes 0.2 s for all 21,335. The run also showed the `ruff` row names no file for a finding past line 9. Three answers; all as recommended.

1. **The speed-up follows a reviewed design in a small PR** (as recommended): a short design note — how the outer run hands its verified tree digests to the `proofs` row's nested runs, and how a forged or stale hand-off is caught — reviewed blind by an architect and a QA break-it before any code; then built test-first, T4, the owner's check. Rejected: the full sprint loop; building first with one review of the finished PR.
2. **A tree is "unchanged" when every file's details match** (as recommended): the name, type, mode, size, inode, modification and change times of every entry are what the outer run saw when it hashed the tree; any difference means a real hash. Rejected: reuse by path alone for the run.
3. **The `ruff` row's naming fix goes first, in its own small PR from `main`** (as recommended), test-first with the pinned ruff's real output on lines 9, 10 and 100. Ruff pads `-->` to its line-number gutter and the row's pattern allowed one space, so a finding past line 9 named no file, or, beside a named one, dropped out of the failure lines silently (the row stayed red). Rejected: inside the speed-up PR; the backlog.

### Owner decisions, 2026-11-14 — the proof-world speed-up's design reviews

After the blind architect and QA break-it reviews of the design note's first draft: one blocker, the same in both (the four parity proofs link five tools to the real trees, so they would have taken them from the hand-off and hashed none for real), fixed in the second draft with every other finding. Four answers; all as recommended.

1. **Three local ways past the nested check are accepted as named residue in ADR-0015 §3.6** (as recommended): writes through a writable shared memory mapping opened before the outer hash (they move no time until flushed or closed, reproduced on APFS); a misbehaving row rewriting the hand-off during a local all-jobs run; a hand-written hand-off. Each needs deliberate setup on the developer's own machine; every exec file is still content-hashed in every nested run, the next run's outer check and every CI job hash for real, and the parity line names any reuse. Rejected: dropping the speed-up.
2. **The hand-off travels as a command-line option, `gate/run.py --parity-handoff <path>`** (as recommended), passed only by the proof driver: it cannot be inherited, set by a shell profile or by an earlier CI step, and a test holds the generated workflows and the Makefile free of it. Rejected: an environment variable dropped from every row's environment.
3. **The reuse is named in the parity reason** (as recommended; both reviewers' choice): `covered 6; 6 trees taken from run <run id>`, unchanged `covered 6` when nothing was taken, and never on a failure. Rejected: a new record field and a summary line (a records-schema change).
4. **Naming the four parity proof drivers in `gate/law.json` goes to the backlog** (as recommended): an existing gap, not made by this change, that needs the law pin to accept the built-in parity step. Rejected: naming them in the speed-up's PR.

### Owner decisions, 2026-11-14 — S1.1c-5's plan check

The plan check ([s1-1c-5-plan-check.md](s1-1c-5-plan-check.md), v2) was preceded by a read-only re-measure on `main` d4b028f ([research](../reviews/s1-1c-5-research-lint.md)). The re-measure wrote ADR-0015 §2's set exactly and found 417 non-test findings and 969 in tests. The 308 of 2026-11-11 had undercounted through three golangci-lint defaults, and the whole wave comes to about 56–68 lane-days. v1 was reviewed blind by architecture with the-fool ([review](../reviews/s1-1c-5-plan-check-architecture.md): 4 blockers, 14 should-fix, 6 later) and QA ([review](../reviews/s1-1c-5-plan-check-qa.md): 5 blockers, 12 should-fix, 5 later). The coordinator verified every claim that changed the plan:
- the not-built expiry refuses a part (`gate/runner/notbuilt.py:60-61`);
- `//gocyclo:ignore` silences gocyclo in the pinned binary;
- `io.RowWriter`'s `Set*` methods return nothing.

Ten answers, all as recommended.

1. **The cut: the whole tree strict now for lll, errcheck, gocritic, forbidigo and nolintlint; the size family (gocyclo, funlen, file length, params) by package** (as recommended; the architecture review's option).
   - Each package not yet clean for the size family is a TEMP exclusion in the one grammar, tied to a known issue forwarded to the part that cleans it: S1.1c-6, -7 or -8.
   - A new part-level check reds the exclusion when the marker reaches its part. A forward moves only by an owner decision, and never past S1.1c-8. An exclusion that waives nothing is red. *(annotated 2026-11-15: re-cut at S1.1c-5's close to one part, so never past S1.1c-6 — [the close-out](#owner-decisions-2026-11-15--s11c-5s-close-out), decision 1)* *(annotated 2026-11-15: never past S1.1c-7, with S1.1c-5-3's forward — [the re-cut after the spike](#owner-decisions-2026-11-15--s11c-6-re-cut-after-the-spike))* *(annotated 2026-11-20: never past S1.1c-9, with S1.1c-5-3's forward — [S1.1c-7's plan check](#owner-decisions-2026-11-20--s11c-7s-plan-check), decision 1)*
   - This annotates decision 1 of 2026-11-10 ("fixed and loud") and ADR-0015 §2.2 ("nothing is grandfathered"): the size family's debt is held to dated parts, not recorded as maxima.
   - Rejected: every rule by package; fixing everything first and landing the row last.
2. **The later sprints are re-cut at S1.1c-5's close** (as recommended), from the fix rate the first packages measure (`table`, `clock`, `io/inmemory`, `shape`). runtime and validate come next, behind a performance net; `tools/archcheck` sits behind the `proofs` row. `internal/runtime` splits into files, not packages. Rejected: fixing the order now (the reviews sized S1.1c-6 at about 16 lane-days, over the cap).
3. **The canonical encoder keeps `reflect`** (as recommended): a PERMANENT in-code waiver with `ref=ADR-0003`, the encoder moved to its own file. It is a generic walk that cannot drift from the IR, and today only tests call it. Rejected: a typed encoder.
4. **Rules on tests** (as recommended): tests are exempt from lll (the `smells` row's "(prod scope only)") and from the `reflect` pattern. The panic and `os.Getenv` patterns stay on tests: the golden-update switches become a test flag, and the planted panics and child-process markers become PERMANENT in-code waivers. ADR-0015 §2.1 is annotated. Rejected: every forbidigo pattern exempt in tests; every rule on tests.
5. **All 15 production panics stay, as PERMANENT in-code waivers each naming its invariant, `row.go:73` included** (as recommended). The public `io.RowWriter` contract requires that panic (the s3-3-1 design's MUST 14). Rejected: changing `RowWriter`'s eight methods (a public API break).
6. **Decision 1's named exceptions are refactored too, behind pinned benchmarks and `AllocsPerRun`** (as recommended). A hot-path function stays whole, as a PERMANENT waiver, only where its benchmark shows the split costs time or allocations, with the measurement as the evidence. Rejected: naming them exceptions up front.
7. **Every waiver form except `//nolint` with its metadata is refused** (as recommended), from a census of every enabled linter's directives in the first wave (`//revive:…`, `#nosec`, `//gocyclo:ignore`, `//nolint:all` and the rest). lll's skip of `//go:generate` lines is named residue. Rejected: accepting them as waivers held to the same metadata.
8. **The tool scan's 15 advisories are dated exemptions, and the Go-built tools are declared** (as recommended).
   - The exemptions are scoped to `golangci-lint`, last 30 days, sit under one known issue, and are renewed only by an owner decision, until a release built with Go ≥ 1.27.4 ships. *(Annotated 2026-12-12: v2.16.0, built with go1.27.4, clears the 15 and replaces v2.15.0; six exemptions, for the advisories fixed in Go 1.27.5, stay under the same known issue until a release built with Go ≥ 1.27.5 ships, [outside the sprint](#owner-decisions-2026-12-12--outside-the-sprint-the-linters-advisory-and-the-macos-runners), answers 1 and 3.)*
   - `toolchain` is never checked for a binary.
   - `tools.json` gains `"go_built": true` (a format change).

   Rejected: probing every tool with `go version -m`.
9. **errcheck's built-in exclusions are kept, written out in the pinned config** (as recommended). Rejected: switching them off.
10. **Confirmed** (as recommended):
    - `fmt.Print*` is allowed in package-main tools;
    - the config is `.golangci.json`, so no YAML dependency *(annotated 2026-11-14: changed to `.golangci.toml` — [the design, before its reviews](#owner-decisions-2026-11-14--s11c-5s-design-before-its-reviews), decision 1)*;
    - lint runs under both `GOOS=linux` and `darwin`;
    - lll counts a tab as one column, and funlen counts comment lines;
    - the ruff pin is a fixed list of `ruff.toml` keys and values.

### Owner decisions, 2026-11-14 — S1.1c-5's design, before its reviews

The design note's first draft measured that golangci-lint v2.15.0 reads a JSON config's numbers as floats. revive, the only linter with ADR-0015 §2's file-length (500) and parameter (5) limits, refuses them: `setup revive: cannot configure rule: "argument-limit": invalid value…`. golangci-lint then reports "0 issues", so neither limit would ever fire. The coordinator reproduced it. The same settings in TOML report a six-parameter function and pass five. One answer, as recommended.

1. **The lint config is `.golangci.toml`** (as recommended). Python's standard library reads TOML (`tomllib`, in both pinned interpreters), so there is no new dependency, and the gate pins the parsed document whole as decided. This replaces decision 10's confirm of `.golangci.json` (S1.1c-5's plan check). Rejected: JSON without revive's two limits (against ADR-0015 §2's set); YAML with a new dependency (ground rules 3 and 20).

### Owner decisions, 2026-11-14 — S1.1c-5's design, after the reviews

The design note v1 ([s1-1c-5-design.md](s1-1c-5-design.md)) was reviewed blind:
- architecture with the-fool ([review](../reviews/s1-1c-5-design-architecture.md)): 1 blocker, 9 should-fix, 6 later;
- QA for testability ([review](../reviews/s1-1c-5-design-qa.md)): 3 blockers, 13 should-fix, 5 later, plus the finished test table.

The coordinator verified the claims that changed the design: the T0 run's "waives nothing" step (design §2.3 step 8 against §2.7); and the restore source of BK-S4's tests, which is `96b76f4` on `main`, while `fc944ef` is a pre-rebase hash.

Three answers, all as recommended.

1. **A size exclusion's deadline is enforced mechanically** (as recommended; QA's design). The `aging` row compares each exclusion's forward (its issue's part) at the merge base with now. A later part is red at T4 and nightly unless a decisions.md section names the moved id, and a missing merge base at T4 is red. Rejected: the LAW Δ line alone, which is loud but never red.
2. **Printing S1.1c-5 to S1.1c-8 as rows, and the aging it starts** (as recommended):
   - This section names the four known issues the sprint opens, each forwarded as the design note §3.3 sets:
     - S1.1c-5-1, the size family's debt for S1.1c-6;
     - S1.1c-5-2, for S1.1c-7;
     - S1.1c-5-3, for S1.1c-8;
     - S1.1c-5-4, the tool scan's 15 advisories.
   - A test pins which ids aging would name red at S1.1c-7's close. *(annotated 2026-11-15: S1.1c-7 and S1.1c-8 dropped at S1.1c-5's close, S1.1c-5-2 and S1.1c-5-3 forwarded to S1.1c-6; the test pins the same clock point, three closed rows after S1.1c, now S4.1's close — [the close-out](#owner-decisions-2026-11-15--s11c-5s-close-out), decision 1)*
   - The coordinator brings S3.3-2-1, S3.3-2-2, S3.3-2-3 and S1.1c-3-4 to the owner for a decision before then.

   Rejected: deciding all eight now.
3. **`log.Print*` is not added to the forbidden calls; it goes to the backlog** (as recommended): it is not in ADR-0015 §2's set, and there are no uses in library code today. Rejected: adding it now.

### Owner decisions, 2026-11-14 — during S1.1c-5's W0

W0's import-closure test (design §8 L.1, from the architecture review's DA-S5) found that almost every row instrument's `code` list in `gate/law.json` misses modules it imports. Most misses are two shared helpers every row imports, `gate/term.py` and `gate/runner/workers.py`; a few are real (lawdelta, vulns and coverage-inclusion each lack modules they use). One answer, as recommended.

1. **The closure test holds the four instruments this sprint builds or changes** (`aging`, `smells`, `suppressions`, `vulns`), each fixed here. **The other instruments' gaps go to the backlog** as one item with the measured list (ground rule 7). Rejected: widening all 30 instruments' code lists in this sprint. *(annotated 2026-11-20: the other instruments' gaps leave the backlog; S1.1c-7 completes every instrument's `code` list and the closure test judges them all — [S1.1c-7's plan check](#owner-decisions-2026-11-20--s11c-7s-plan-check), decision 10)*

### Owner decisions, 2026-11-14 — four known issues placed

Brought early, during S1.1c-5's W1. Printing S1.1c-5 to S1.1c-8 as rows would have turned the four undecided known issues red at S1.1c-7's close (S1.1c-5's design after the reviews, decision 2). Four answers, all as recommended.

1. **S3.3-2-1 goes to S5.1** (as recommended). It is the `Start` that races `Close` and returns `ErrStopped` or `ErrUndeployed` instead of `ErrClosed`. S5.1 runs apps live, where start/stop timing is real. There, a step after `Activate` that fails while the runtime is closing returns `ErrClosed`, held by a test seam that pauses `Start` between its steps. Rejected: a small PR now; accepting it as residue.
2. **S3.3-2-2 is fixed now, in its own tiny PR** (as recommended). The gap is the missing `.gitattributes`. The fix is a `.gitattributes` forcing LF for `*.cep` and the conformance baselines; the gate check on `git check-attr eol` waits for the first Windows build. Rejected: forwarding it to S12; accepting Linux/macOS only.
3. **S3.3-2-3: an `expect` block that tests nothing is refused, in S6.2** (as recommended). This covers a block with no given event, or one whose given events are all dropped as stream-late. S6.2 is the next language sprint: the refusal is a deploy error with its own code, designed with the language-design skill. Rejected: a warning only; leaving it.
4. **S1.1c-3-4 goes to S6.2** (as recommended). It is the syntax hint that names only the first expected item. In S6.2, E-SYN-001's hint names the likeliest item, pinned by contract rows for the three known cases. Rejected: S4.1 (at its cap); accepting it as is.

### Owner decisions, 2026-11-14 — during S1.1c-5's W1

Two questions raised by the lanes' reports. Two answers, as recommended.

1. **The `smells` row runs golangci-lint with `--allow-parallel-runners`** (as recommended). golangci-lint takes a machine-wide lock, and a second run at the same moment exits 3 ("parallel golangci-lint is running"), measured by lane A when the planted cases ran concurrently. Each planted world already has its own fresh cache, and golangci-lint's cache is the Go build-cache format, which is built for concurrent use. Rejected: `--allow-serial-runners`, which would queue every lint on the machine.
2. **The `vulns` row counts `tools.json` once, whatever it declares** (as recommended). Covered is the six database and module files plus `tools.json`, against the scope's seven. The binary scan is proven by its four planted cases, and a unit test on the real `tools.json` keeps golangci-lint declared. The planted cases stay independent of golangci-lint's own build list. This changes design §6's "6 + 1 per declared binary" and the W0 test `test_covered_counts_each_declared_binary`. Rejected: test worlds declaring golangci-lint by default, which ties planted cases to the tool's build on every upgrade.

### Owner decisions, 2026-11-14 — during S1.1c-5's W2

Two questions from lanes C2 and D. Two answers, as recommended.

1. **A waiver that runs past 120 columns also names `lll`** (as recommended): `//nolint:forbidigo,lll // PERMANENT reason=… ref=… sprint=…`. A PERMANENT waiver's reason, its `ref` (about 70 characters) and its sprint do not fit in 120 columns. Naming `lll` keeps the waiver explicit on its own line, and nolintlint checks that `lll` is really used there, so it cannot sit on a short line. DEVELOPMENT.md's waiver policy says so. Rejected: an lll exclusion for every line carrying a `//nolint`, which would let a long code line with any waiver escape the line limit.
2. **Tests are exempt from the `fmt.Print*` pattern** (as recommended). ADR-0015 §2 bans it "in library code", tests are not library code, and a godoc Example must print to stdout for its `// Output:` check. This is one exclusion rule for `_test.go` files, as decision 4 of the plan check made for `reflect`, and ADR-0015 §2.1 is annotated. Rejected: per-line waivers on the Examples.

### Owner decisions, 2026-11-14 — S1.1c-5's review and break-it

After step 7 on the combined branch (c6deb91, T3 green):
- architecture with the-fool ([review](../reviews/s1-1c-5-combined-architecture.md)): no blocker, 4 should-fix, 2 later;
- the QA break-it ([report](../reviews/s1-1c-5-breakit-qa.md)): 1 blocker, 3 should-fix, 3 later.

The coordinator verified the blocker: `aging.decided` (`gate/runner/aging.py:32-37`) accepts a heading of any tracked Markdown file. Three answers, all as recommended.

1. **Only a `docs/sprints/decisions.md#…` section counts as a decision**, for the part-level check's forward moves and for the aging row's older rule 1 alike (as recommended; BK-B1). Every open known issue's decision already points there. Rejected: decisions.md and the ADRs; narrowing the deadline check only.
2. **Each size exclusion is capped at the number of findings it drops today** (as recommended; the pre-mortems' first path, BK-L3).
   - A new over-long or over-complex function in an excluded package is red.
   - A count below the cap is fine.
   - A cap is raised only by an owner decision, which the part-level check holds as it holds a forward move.

   No new debt is taken on during the transition; the old debt is still paid on its schedule. Rejected: printing the change in LAW Δ only; no guard.
3. **The canonical encoder keeps its per-line waivers** (as recommended; CA-L2): every `reflect` line, including any future one, needs its own visible waiver. Rejected: one pinned exclusion rule for `internal/model/canonical.go`.

### Owner decisions, 2026-11-15 — S1.1c-5's T4: a flake found

T4 on the fixed branch was red once in `gate/runner/tests/test_stop_children.py`: "the child started in its own session is still running 20s after its parent was stopped". It passed 5 times out of 5 alone and 19 times out of 20 under the stress harness.

The root cause is pre-existing; neither the test nor `run_process` changed in S1.1c-5. A first TERM raised between the child's spawn and `run_process` holding it left `proc` unset, so the cleanup stopped nothing and the child, in a session of its own, was orphaned. `gate/term.py`'s popen already covered a stop inside Popen's own start-up, but not this window. One answer, which differs from the recommendation.

1. **The fix goes inside the sprint** (≠ R; the recommendation was its own small PR from main first, as #41 at S1.1c-4). `term.critical()` holds a first TERM until the block ends, and `run_process` and the stress harness's hogs start their child inside it. It is proven red first by `test_term.Critical` and by `test_stop_children`'s forced race, in which popen is made slow after the spawn. Rejected: a separate PR merged before the sprint.

A second pre-existing flake followed on the next T4. `test_parity`'s real-go tests set `HOME` to their temp world, and Go's telemetry wrote counters there (perhaps from a detached child), which under load raced the world's removal ("Directory not empty"). `GOTELEMETRY=off` is not honoured, and `GOTELEMETRYDIR` is not a full override (measured).

2. **That fix goes inside the sprint too** (as recommended this time, following answer 1): the RealCache tests run the pinned `go telemetry off` in their world before any probe, held by `test_a_probe_of_the_real_go_leaves_no_telemetry_in_the_world`. The canary's version probe needs no guard: its `HOME` is the run's scratch, which nothing removes during the run. Rejected: a separate PR from main.

### Owner decisions, 2026-11-15 — S1.1c-5's close-out

After PR #47's CI (every job green) and its merge (rebase, `main` f7f005c, 96 commits). Four answers, all as recommended.

1. **The re-cut: one more part, S1.1c-6, cleans all 139 size findings** (as recommended; the plan check's decision 2).
   - Lane D measured about 0.85 minutes per finding on the first packages. The 139 left (gocyclo 110, funlen 19, file length 8, parameters 2, in 12 packages) fit one 13-point sprint with its reviews.
   - S1.1c-7 and S1.1c-8 leave the plan's table and `gate/sprints.json`.
   - The known issues S1.1c-5-2 and S1.1c-5-3 move earlier, from S1.1c-7 and S1.1c-8 to S1.1c-6, and their `decision` names this section.
   - The part-level check's bound follows: never past S1.1c-6 (`LAST_PART` in `gate/runner/parts.py`). Decision 1 of the plan check is annotated.
     *(annotated 2026-11-15: the bound moves to S1.1c-7 with S1.1c-5-3's forward — [the re-cut after the spike](#owner-decisions-2026-11-15--s11c-6-re-cut-after-the-spike))* *(annotated 2026-11-20: the bound moves to S1.1c-9 — [S1.1c-7's plan check](#owner-decisions-2026-11-20--s11c-7s-plan-check), decision 1)*

   Rejected: two parts (runtime and validate, then the rest); keeping three.
   *(annotated 2026-11-15: S1.1c-7 is printed again with another scope, the sprint-named test files; the size findings stay S1.1c-6's alone — [S1.1c-6's scope](#owner-decisions-2026-11-15--s11c-6s-scope-before-its-plan-check), decision 1)*
2. **One lasting rule from the retro** (as recommended): a sprint that adds or changes a gate row runs its real tool, with the decided config, on the real tree, at every tier it lands in (the T0 hook on a staged change included), before G1 (sprint model §10). Rejected: stressing heavy T4 rows before the push; both.
3. **The sprint's branches and worktrees are deleted** (as recommended, after the coordinator's check): `s1-1c-5/integration` local and remote; `w0-ac`, `w0-b`, `lane-a`, `lane-b`, `lane-c`, `lane-c2`, `lane-d`, `fix-p` and `fix-g` local; their worktrees and the measuring worktree. Every commit is on `main` by patch except two pre-rebase copies on five lane branches (the W0a law commit and the four known issues placed): `main` holds their rebased copies, which differ only by the S3.3-2-2 row that #46 removed.
4. **The close-out goes up as its own docs PR** (`docs/s1-1c-5-close-out`), as for the last five sprints (as recommended).

### Owner decisions, 2026-11-15 — S1.1c-6's scope, before its plan check

Asked while the plan check was being drafted (the owner's question: are the oddly named files fixed too, and is the logic placed where it belongs?). The coordinator measured first: 64 of the 201 Go test files and about 20 Python gate tests are named after the sprint or review step that wrote them (`breakit_s3_3_1_test.go`, `fixround_s3_2b_1_test.go`, `s3_2b_2_corpus_test.go`, `test_breakit_s11c4.py`); no production file is. Two answers, both as recommended.

1. **The sprint-named test files get their own part, S1.1c-7, right after S1.1c-6 and before S4.1** (as recommended). *(annotated 2026-11-20: the names work is S1.1c-8; S1.1c-7 fixes correctness first — [S1.1c-7's plan check](#owner-decisions-2026-11-20--s11c-7s-plan-check), decision 1)*
   - Every sprint- or process-named test file (Go and the gate's Python) has its tests moved into the file named for the behaviour they test, and a check refuses a sprint id or a process word in a file name from then on.
   - Each move is proven by the AST-equality check and an identical list of tests before and after.
   - S1.1c-7 is printed as a row after S1.1c-6 (`gate/sprints.json` and the plan's table) at S1.1c-6's G0; it gets its own plan check. Tests written in S1.1c-6 are already named for what they test.
   - Rejected: inside S1.1c-6's lanes (the card grows past the 13-point cap); a rule for new files only.
2. **Logic in the wrong package moves to the package it belongs in, each move approved by the owner** (as recommended).
   - S1.1c-6 splits each big production file into files named by concern, under a file map per package that the architect reviews.
   - The design note lists every function the architect finds in the wrong package and where it belongs. Each move across packages needs the owner's yes at the design (G1): it changes an internal API and crosses lanes.
   - Rejected: within a package only, with moves across packages to the backlog.

### Owner decisions, 2026-11-15 — S1.1c-6's plan check

After [the plan check](s1-1c-6-plan-check.md) v2 and its blind reviews ([architecture](../reviews/s1-1c-6-plan-check-architecture.md), [QA](../reviews/s1-1c-6-plan-check-qa.md)). Six answers (the plan check's Q3–Q8; Q1 and Q2 are [the scope answers](#owner-decisions-2026-11-15--s11c-6s-scope-before-its-plan-check)), all as recommended.

1. **When a split "costs" on a hot path** (Q3; this makes decision 6 of [S1.1c-5's plan check](#owner-decisions-2026-11-14--s11c-5s-plan-check) operational).
   - Allocations decide first, exactly: allocations equal (`AllocsPerRun` pins and `-benchmem`) and no new heap escape in the function (a `-gcflags=-m=2` diff).
   - Time second: two prebuilt test binaries, ten interleaved pairs at `-test.cpu=1 -test.benchtime=1s`, measured by the coordinator with nothing else running. A split costs time only if the slowdown is both significant (Mann–Whitney, p < 0.05, a small stdlib-Python comparer with its own tests) and larger than 2 % on the median, re-run once before the verdict stands.
   - Applied to each leaf function at its split, and to each hot path end to end, `main` against the combined branch, before T4.
   - Rejected: the stricter interval (p < 0.01, the shift's range wholly above +3 %); the median alone over 20 pairs at 3 %; lane D's overlapping ranges.
   *(annotated 2026-11-16: a whole path, `main` against the finished branch, may be up to 5 % slower — [S1.1c-6's design (G1)](#owner-decisions-2026-11-16--s11c-6s-design-g1), decision 5)*
2. **The coverage bar before a split** (Q4). Each function to be split reaches 100 % of its blocks from its own package's tests. Each operand of a compound condition has its case. One mutation is shown red per new test and per control transfer the split moves across a helper boundary. Any block left short is listed in the design with its reason (an invariant panic, or reachable only by scheduling and covered by a named stress test) and reviewed at G1. Rejected: 100 % over all tests; the hot path and lifecycle only; the package floor only.
   *(annotated 2026-11-16: a third reason for a block left short, "defensive: guaranteed by <the named contract>", with a guard test; and how a mutation counts — [S1.1c-6's design (G1)](#owner-decisions-2026-11-16--s11c-6s-design-g1), decisions 3 and 4)*
3. **The exclusion machinery stays dormant through S1.1c-6 and is retired in S1.1c-7** (Q5): `smells.json`, the `smells` allowlist rule, `parts.py`, the row's cap and liveness steps and their planted cases, and the docs that describe them. Rejected: retiring it in S1.1c-6; keeping it forever. *(annotated 2026-11-20: retired in S1.1c-9 — [S1.1c-7's plan check](#owner-decisions-2026-11-20--s11c-7s-plan-check), decision 1)*
4. **The runs that are red by construction** (Q6). From the G0 marker until the last size entry goes, T4, the nightly tier and the `proofs` row are red by S1.1c-5's part-level deadline. Each required run is still made. Before the last removal, it is recorded as "red as expected" only when its failed lines are exactly `aging`'s "has reached its part S1.1c-6" lines for the entries still present and `test_aging_planted.py`'s five cases, quoted in the record; it is never called green. The first green run follows the last removal. Rejected: reworking the aging proof so it stops reading the live list; skipping the runs until the last lane.
5. **A function that resists a safe split and is not on a hot path** (Q7) is split anyway behind extra nets: the lifecycle tests at `-cpu 1,4`, `race -count=3`, the nightly `race-stress`, and the known issues' behaviour pinned. If the lane still cannot, it stops and the owner decides then. Rejected as defaults: moving that issue's forward to S1.1c-7 (a gate change); a PERMANENT waiver outside decision 6.
6. **Confirmed** (Q8):
   - the 38 hot-path functions, with path benchmarks for the runtime's goroutine loops and leaf benchmarks elsewhere;
   - a time-boxed spike before G0 (`ingest` and `parseRFC3339`, findings only), whose projection decides "fits the cap"; lanes R, V and A as sub-lanes;
   - one PR within the counted budget of at most 100 commits (two PRs would leave entries red on `main`);
   - the `proofs` and nightly schedule of the plan check's §7;
   - the placement candidates as the design's starting list, each move still decided at G1: the three literal-to-value conversions merged into one `model` function; the recording line's size arithmetic to the backlog; `tools/archcheck` split into files inside package main; the two `validateApp` functions, `Deploy` and `bind` staying where they are.

### Owner decisions, 2026-11-15 — S1.1c-6 re-cut after the spike

After [the spike](../reviews/s1-1c-6-spike.md) (decision 6 of [S1.1c-6's plan check](#owner-decisions-2026-11-15--s11c-6s-plan-check)). With the nets decided at the plan check, the lane work projects at about 18 agent-hours, against the roughly 2 hours (139 × 0.85 minutes) that [S1.1c-5's close-out](#owner-decisions-2026-11-15--s11c-5s-close-out) re-cut assumed from lane D's rate; the whole is about one and a half to two times S1.1c-5, over the 13-point cap. One answer, as recommended.

1. **Two parts, cut by known issue** (as recommended).
   - **S1.1c-6** cleans the packages of S1.1c-5-1 and S1.1c-5-2: `internal/runtime`, `internal/validate`, `internal/event`, `internal/parser`, `internal/plan`, `internal/playback` (91 findings; all the concurrency; 31 of the 38 hot-path functions).
   - **S1.1c-7** cleans the packages of S1.1c-5-3: the root package, `internal/expr`, `internal/model`, `internal/partition`, `tools/apipartition`, `tools/archcheck` (48 findings), with its scope of [2026-11-15](#owner-decisions-2026-11-15--s11c-6s-scope-before-its-plan-check) (the sprint-named test files and the naming check) and of the plan check's decision 3 (retiring the exclusion machinery). *(annotated 2026-11-20: these packages and the retirement are S1.1c-9's, the names S1.1c-8's — [S1.1c-7's plan check](#owner-decisions-2026-11-20--s11c-7s-plan-check), decision 1)*
   - **S1.1c-5-3's forward moves from S1.1c-6 to S1.1c-7**, and its `decision` names this section. The part-level bound moves with it: `LAST_PART` becomes S1.1c-7 (`gate/runner/parts.py`), a gate change made red first at S1.1c-6's G0 and smoke-tested on the real tree at the `aging` row's tiers before G1 (sprint model §10). *(annotated 2026-11-20: forward and `LAST_PART` move to S1.1c-9 — [S1.1c-7's plan check](#owner-decisions-2026-11-20--s11c-7s-plan-check), decision 1)*
   - `tools/archcheck` stays last, behind its proofs (decision 2 of [S1.1c-5's plan check](#owner-decisions-2026-11-14--s11c-5s-plan-check)).
   - Rejected: three parts, one per issue (the sprint-named test files to S1.1c-9); one part of about 20 points over the cap.

### Owner decisions, 2026-11-16 — S1.1c-6's design (G1)

After [the design note](s1-1c-6-design.md) v2 and its blind reviews ([architecture](../reviews/s1-1c-6-design-architecture.md), with the-fool; [QA](../reviews/s1-1c-6-design-qa.md)). Eight answers; two differ from the recommendation (≠ R). Q3 and Q5 were asked a second time with the code and the meaning of the measurement spelled out.

1. **The literal-to-value merge: validate and plan only** (Q1, as recommended). One `model.LitValue` (with `LitType`, `litPayload`) in a new `internal/model/literal.go`, called by validate's `fits` and plan's `value`, written by a `go-engineer` (lane M) before lanes V and Q, proven over every literal kind × type pair (9 × 9, the unknowns included; `(LitParam, TInvalid)` → false). `expr.literalNode` stays as it is, so the 2026-11-04 fence on expr's use of `model` ("expr reads `model.Expr` only") is untouched. Rejected: all three with the fence amended; no merge.
2. **W0 builds four small tools in `gate/bench/`, test first, before the lanes** (Q2, as recommended): the benchmark comparer (exact two-sided Mann–Whitney conditional on ties, ABBA order, a fixed-iteration allocation pass, an A/A check), the per-function escape check (`leaking param` lines a diagnostic), the mutation runner (builds through `-overlay`, never writes a tracked file, counts only a named `--- FAIL`) and the load runner (CPU hogs for stress runs). `astequal`'s rename map is not built (the merge is not a move). Rejected: only the comparer; no tools.
3. **A block no test can reach is kept, with a guard test** (Q3, as recommended): a third reason for a block left short, "defensive: guaranteed by <the named contract>", the code unchanged, each spot listed in the design with its contract and a test that fails if the contract changes (e.g. every error the decoder returns is a `*event.DecodeError`); removing them goes to the backlog. A block reached by calling the function directly in its own package's tests meets decision 2 of the plan check as it stands. Rejected: turning them into panics; deleting them now.
4. **A mutation counts only as a real named failure** (Q4, as recommended): the mutant builds and its one designated test reports `--- FAIL`, including at the test's own context deadline; `go test`'s `-timeout` backstop ("timeout") and a build or vet failure ("invalid") do not count; a scheduling-dependent mutant runs 20 times under load and is reported k/20, and one caught in none is named "reasoned, not proven"; an equivalent mutant is listed with its argument beside a different mutation of the same transfer that is caught; each transfer's mutation is shown caught at the nets commit and again at the split commit. Rejected: no deadline reds.
5. **A whole path may be up to 5 % slower** (Q5, ≠ R; asked again after the measurement was explained: the CPU cost of processing one event on one core — added latency per event and lower peak throughput per core, not queueing latency or multi-core throughput). Each split still meets decision 1 of the plan check (2 %). Each path benchmark, `main` against the finished branch, is accepted when its slowdown is not significant or its median is at most 5 % slower, with allocations equal; above that, the split with the largest measured share is restored whole with its waiver and the path re-measured, and if still above, it comes to the owner. Recommended was holding the path to 2 % too.
6. **The one reordering is accepted** (Q6, as recommended): `runtime.build` defaults `RecordQueue` before the validate loop (unobservable; verified by both reviews).
7. **The latent panic at `internal/parser/parse.go:363` is fixed in this sprint** (Q7, ≠ R; a scope change): `firstExpected` on a notation that is only whitespace (e.g. `"\t"`) indexes an empty `strings.Fields` result. It is fixed in lane Q, in its own commit before the parser's splits, with its test shown red first (ground rule 9). Recommended was the backlog.
8. **Confirmed** (Q8, as recommended): the parser's 4-field `failSite`; `cleanObject` and `CleanLen` at cyclomatic exactly 10; the sub-lane cut at the spike's rates and the commit budget (now at most 98 of 100, with the squash rule for non-hot split commits); and the design's backlog items, added to [the backlog](../product/backlog.md).

### Owner decisions, 2026-11-16 — during S1.1c-6's lane V: E-GRAPH-001 reached from source

Lane V's nets (sub-lane V1, the mutation follow-up) found a program the validator answers against the language spec. SPEC §3.3 and `docs/language/errors.md` (E-GRAPH-001) say E-GRAPH-001 is unreachable in v0.1 because E-GRAPH-004 rejects every rule that reads a derived stream; but a rule poisoned by a name finding (an unknown sort attribute, `internal/validate/names.go:105`) is skipped by the derived-read pass (`graph.go:61`), so a rule that reads its own output gets E-NAME-001 and E-GRAPH-001 ("rules A -> A form a cycle") instead of E-NAME-001 and E-GRAPH-004. The program is refused either way. Pinned as it stands by `TestEachConditionOperandDecides/cycle_through_a_poisoned_rule`.

1. **Fixed in this sprint** (as recommended; a scope change): lane V adds one commit after its splits, its test shown red first (ground rule 9): a rule that reads a derived stream gets E-GRAPH-004 whatever else poisons it, and E-GRAPH-001 stays unreachable in v0.1 as the spec says. The pinning row changes in that commit, as the behaviour it pins does. Rejected: a known issue fixed later (the engine and the spec would disagree meanwhile); changing the spec instead (the docs would bend to the code).
2. **The statements no test watches are covered now** (as recommended; asked after lane V's splits): the mutation runs of sub-lanes V2 and V3 found 12 places in the validator where a change breaks no test, at the nets commit as on the split code (each shown green on the original code too, so no split changed behaviour). Lane V adds their tests in one test-only commit after its splits, each new row shown catching its mutation, or a code-cited argument where none can. Rejected: the backlog (the gaps would stay open and a later sprint would rebuild the context). The commit projection at its maxima reaches the 100-commit cap; it is recounted at combine and the squash rule applied if needed.
3. **A cycle through an undeclared stream is silenced in the same fix** (as recommended; asked when lane V's fix showed a second path): with no stream `X` declared, `rule A from X select k insert into X;` gave E-NAME-001 twice and E-GRAPH-001, a knock-on of the unknown name. The cycle check stays quiet when a rule in the cycle already has a name finding (an unknown source or target), so only the E-NAME-001 findings remain and E-GRAPH-001 is unreachable in v0.1 as SPEC §3.3 says; it goes into lane V's fix commit, still one commit. The line that reports E-GRAPH-001 cannot run in v0.1 (kept for Phase 2's rule chaining, owner 2026-11-01), so it is listed as unreachable with a test pinning the quiet case. Rejected: changing the spec (a knock-on finding for one defect); a known issue later.

### Owner decisions, 2026-11-17 — during S1.1c-6's lane R

1. **`Activate`'s and `Drain`'s removed-app checks are defensive, guarded by the router** (as recommended; asked after sub-lane R1b's nets): `internal/runtime/lifecycle.go:99` and `:190` run only when a Remove lands between `appOf`'s load and the phase switch, a window a few instructions wide that 6,400 stress rounds never hit; dropping either changes nothing observable, since the router refuses a removed app itself (the ingest tombstone check and iDrain's `ErrRemoved`), and both dropped-check mutants were caught 0 of 20 times under load. They take G1 decision 3's reason, "defensive: guaranteed by the router's refusal of a removed app", with the router tests that pin that refusal as their guard tests; the code is unchanged; removing them joins the backlog's item for the defensive checks no test can reach. Rejected: a test seam between the lookup and the check (a production change in a refactor, and the mutant would still be equivalent); leaving them listed as scheduling-only (it names a stress test that never reaches them).
2. **The comparer leaves out only bytes per operation that are not stable** (as recommended; asked after sub-lane R1c's benchmarks): `BenchmarkSendPath/emitting` (the take-to-sink path) gives 2082 and 2140 B/op on two runs of one binary with equal allocations per operation (3 = 3), because how many events batch into a hand-off depends on scheduling, so decision 1's exact bytes check could never pass for it. `gate/bench/compare.py` always compares allocations per operation exactly; it compares bytes per operation exactly when each side's own repeated runs agree, and otherwise prints each side's range and leaves bytes out of that benchmark's verdict, saying so on its line; the `AllocsPerRun` pins stay exact. Rejected: dropping the benchmark (no time measure of the output path); judging it for time only by name.

### Owner decisions, 2026-11-18 — during S1.1c-6's lane R, sub-lane R2b

1. **The route loop's "keep going" step gets a test now** (as recommended; asked after sub-lane R2b's commit 8): the split moved `route`'s `continue` after a successful head send into `sendHead`'s `return true` and `route`'s own `continue`. Its mutation (the router exits after its first head) shows only as a hang: every test then waits inside `Add`, whose wait for the router's answer ignores its context by design (`internal/runtime/lifecycle.go:60-63`, review S2), so `go test`'s backstop fires, a "timeout" that decision 4 of the G1 decisions does not count, at the nets commit as at the split. Lane R adds one test-only commit after its last split: a test that runs `Add` on its own goroutine and fails at its own deadline, with a message, when the router stops answering, so the mutation shows as a named failure; each mutation it catches is shown red. Rejected: listing the step "reasoned, not proven" (a moved step left without a counted proof).
2. **`broadcast`'s new parameter is no cost, and the escape tool is fixed to match the rule** (≠ R; recommended was recording the reading only): `func (rt *router) broadcast(m message)` (design §4 item 6) makes `gate/bench/escapes.py` exit 1 with "new leak of (*router).broadcast's own parameter: leaking param: m". `m` carries the same two pointers (`adv`, `tables`) that leaked before into the same call; no heap line was added (781 = 781), the allocation pin reads 0, and the callers' leak lines are unchanged. Under design §2.4 step 2 a `leaking param` line counts "only when a parameter the original function already had now leaks where it did not", so this is no cost. The tool is changed, test first, to count a leak of the original function's own parameter only for a parameter that function had at the before revision, so it agrees with the rule (lane Q's plan has one more signature change). Rejected: keeping the six-parameter signature (the argument-limit finding would need a permanent waiver).
3. **Timing runs continue with the owner's applications open** (as recommended): before and after alternate (ABBA), so both sides see the same load, and each session's A/A run shows the noise level. Rejected: re-running every borderline result (longer runs); quieting the machine before each run (an interruption at each hot hand-back).

### Owner decisions, 2026-11-18 — a refactor's large slowdown triggers an architecture review

Asked by the owner during S1.1c-6's build, after lane E's `isSpace` split cost `CleanLen` +23.9 % and `CleanObject` +13.2 % (both restored with PERMANENT waivers by decision 1 of S1.1c-6's plan check and design §2.4 step 5). A new rule, recorded as [ground rule 13a](../ground-rules.md); the existing rules stand beside it (a split more than 2 % slower is restored with its waiver; a path more than 5 % slower has its largest share restored).

1. **The trigger** (as recommended): a split's own benchmark or a path benchmark at least 5 % slower on the median than the code before the refactor, significant (Mann–Whitney p < 0.05) and confirmed by the re-run decision 1 already requires. Rejected: a path-only trigger (a large local cost such as `CleanLen`'s can hide inside a path that moves little); any single run (noise moves some benchmarks 2–4 % between sessions).
2. **The function stays unsplit and the lane waits on it** (≠ R; recommended was restoring first and reviewing alongside): when the trigger fires, the function is kept whole (within its package's size cap while the lane is open), an architecture review of its area (the repo's `architect-reviewer` with `the-fool`) seeks a better design or algorithm and brings the owner options with pros, cons and a recommendation, and the lane does not hand back that package until the owner has decided; the chosen design replaces the split directly. Rejected: restore with a waiver and review alongside (waiver churn).
3. **This sprint's two cases are reviewed now** (as recommended): `cleanObject` and `CleanLen` (lane E, already kept whole in c54fe6c), studied with `compactAndValid`; the review takes one of the two agent slots when one frees.
4. **Where it is written** (as recommended): here, in the ground rules (13a, so rules 14–22 keep their numbers), and as an annotation of S1.1c-6's design §2.4.

### Owner decisions, 2026-11-18 — the architecture review of lane E's walkers and scanner

Ground rule 13a's first review ([the review](../reviews/s1-1c-6-event-walkers-review.md), the repo's `architect-reviewer` with `the-fool`; its prototypes checked by the coordinator: each changes one file, passes the event suite with the review's differential tests, and is lint-clean). Its numbers are indicative (other agents were running); the chosen designs are re-measured alone before lane E hands back.

1. **The object walkers become one run walker** (as recommended, prototype P7): `cleanRun` reads the bytes the stored form keeps as they are and stops at the first it does not (whitespace outside a string, a malformed byte inside one), with two 256-entry tables (`jsonSpace`, `strPlain`) and an inlined whitespace-run skip; `compactAndValid`, `CleanLen` and `cleanObject` become its callers (cyclomatic 1, 4, 4; the walker 9), the PERMANENT waivers go. This reverses design §6 E.2.2's "no shared walker" (annotated there): no per-byte callback, a per-run return. Rejected: a lookup table alone (three copies of the cleaning rules, two functions at the limit); keeping them whole with waivers.
2. **The scanner's member name is read once, and `str` loops with its index in a register** (as recommended, prototype S11): one `name` reader for `object` and `top` (`member` and `colon` removed), `str` over locals with a `strByte` table and only the `\u` check out of line (`unicodeEscape`); `object` 9, `top` 8, `str` 9. Rejected: cutting `object` at its separator (`object` at the limit, two copies of the name rule); keeping them whole with waivers.
3. **Decision 1's 2 % bar stays as it is** (≠ R; recommended was placement controls for leaf verdicts between 2 % and 5 % on benchmarks under ~200 ns): the review measured that moving unchanged code alone shifts `BenchmarkScannerValue` (~92 ns) by 3–4 % (p = 1.1e-05); the bar is not changed, and `routeKey`'s restore stands.
4. **The redesigns land behind new nets** (as recommended): one test-only commit first, the owner's exception to the frozen nets, holding a differential test that runs the new walkers and scanner against verbatim copies of today's on generated inputs (shown red first against a planted difference) and four benchmarks (a heavily indented object, an escape-dense string, a `\u`-dense string, a document with many members); then the two redesign commits. Rejected: building on the existing nets only.

### Owner decisions, 2026-11-18 — during S1.1c-6's lane R, sub-lane R3c

1. **`Close`'s in-flight deadline guard gets a test now** (as recommended): in `shutDown`, `if first == nil` keeps `Close` from draining and removing apps after its in-flight wait met its deadline; replacing it with `true` was caught 0 of 20 times under load at the nets commit and at the split, since only a race shows it. Design §4 item 15 called the guard a pure read; it is needed for correct behaviour. Lane R adds one test-only commit, the owner's exception to the frozen nets: a `Close` whose in-flight wait meets its deadline sends no Drain or Remove (counted through the existing `removeFault` hook while an `Add` is held), so the mutant shows as a named failure. Rejected: listing it "reasoned, not proven".

### Owner decisions, 2026-11-18 — the review of (*Decoder).value, and the scanner's \u cost

`(*Decoder).value`'s split (design §6 E.2.4) cost `BenchmarkDecoderValue` +37.0 % then +37.2 %, so ground rule 13a kept it whole and a second review ran ([the review](../reviews/s1-1c-6-decoder-value-review.md)): `Value` (9 fields, 88 bytes) is over the compiler's 4-field register limit, so each helper boundary that hands a `Value` over stores, copies and reloads it. The coordinator re-measured its recommended option alone.

1. **`value` is rebuilt as option O1, with an exception to decision 1 of the plan check for this one function** (as recommended): small readers return the plain Go value and `value` fills its named result once; cyclomatic 28 to 10, no waiver, identical results (a differential test against a verbatim copy of today's `value`, 13,608 exhaustive and 300,000 random cases, kept permanently). Measured alone: `BenchmarkDecoderValue` +5.85 %, then +4.68 % (p = 1.1e-05; a placement control level at −0.4 %), a whole 16-attribute `Decode` −1.1 %, then −1.0 % (not significant). The exception covers this leaf cost; the comments on `value` carry the two habits the speed rests on (the named result, a reader's zero on a fault). Rejected: keeping `value` whole under a PERMANENT waiver.
2. **The scanner's new string reader stays on the lane branch while one variant is tried** (as recommended): S11 (the review's decision 2 of the earlier section) measured faster everywhere (documents −11 %, escape-dense strings −36 % and −39 %, `ScannerValue` −3 % to −4 %) except strings dense with `\u` escapes, +21.2 % then +21.9 %, because each `\u` escape is a call. Ground rule 13a fired on `str`. One variant that keeps `\u` inline is prototyped and measured alone; the owner then chooses: the variant if it is slower nowhere, otherwise S11 with a written exception for `\u`-dense text. Nothing reaches `main` before the sprint's single merge. Rejected: restoring the old reader first (the common case would lose its gain meanwhile, for more churn); accepting S11 as it is without trying the variant. *(annotated 2026-11-19: measured, the variant is slower nowhere than the code before the sprint but up to 3 % slower than S11 on `ScannerValue`; the owner chose the variant — [2026-11-19](#owner-decisions-2026-11-19--the-scanners-string-reader-the-variant))*

### Owner decisions, 2026-11-19 — the scanner's string reader: the variant

The variant of the previous section's decision 2 keeps S11's register loop and `strByte` fast path and checks a `\u` escape's four hex digits inline (`isHex4`, which inlines, over a written-out `hexDigit` table); its two faults move to `unicodeFault`, called only on a fault, with every offset and text as before. `str` and each helper are at cyclomatic ≤ 10 with no waiver; the `internal/event` suite and the differential test against the pre-S11 scanner pass. Measured alone on mains power, an A/A run clean before and after:

- against the reader before this sprint (`24da7fb`), two runs, slower nowhere: documents −11.4 %, −11.8 %; escape-dense strings −36.6 %, −35.4 %; `\u`-dense strings −37.5 %, −40.4 %; many members −9.6 %, −9.7 %; `ScannerValue` −0.6 %, −1.0 % (not significant); faults level;
- against S11 (`4d85258`): `\u`-dense strings −49.6 %, −49.8 %; documents −0.9 %, −2.0 %; `ScannerValue` +1.5 % (p = 0.043, under the 2 % bar), then +3.1 % (p = 1.1e-05); the rest not significant. A placement control of S11 against itself read `ScannerValue` +1.4 % (p = 0.075).

1. **The variant replaces S11 on lane E** (as recommended): slower nowhere than the code before the sprint, so ground rule 13a needs no exception; against S11 it gives back up to 3 % on small single values (about 2–3 ns) for half the time on `\u`-dense text. Recorded as the owner's choice because the rule of the previous section asked for a variant slower nowhere than either version. Rejected: S11 with a written exception for `\u`-dense text (+22 % against the code before the sprint); measuring `ScannerValue` a third time first.

### Owner decisions, 2026-11-19 — during S1.1c-6's lane Q

1. **An unknown key attribute gets a test wherever it is written** (as recommended): `keyAttrs`' start index `attrs[p] = -1` changed to `0` survived the nets at their commit and at the split, since the one unknown-attribute row wrote a declared attribute at index 0 first, so the unknown one read as "named twice" with the same message. Lane Q adds one test-only commit after plan's last split, the owner's exception to the frozen nets: the unknown attribute alone, first, and after a non-zero index, shown red on that mutant at the nets commit's code and at the split. Rejected: recording it as a known gap.
2. **The filter's null test keeps its row with a payload set** (as recommended): `TestFilterNullDropsTheEvent` builds a null bool that still holds `true`, off event.go's rule that a null carries no payload, so that `if v.Null || !v.B`'s `v.Null` stays tested (its comment says a null decides by its flag alone). Rejected: removing the row and listing the operand as untestable by design.

### Owner decisions, 2026-11-19 — the review of lane P's encoder, recorder and replay path

Ground rule 13a fired on two of lane P's splits, measured alone and confirmed by the re-run: `AppendValue` (880541c) `BenchmarkAppendValue/object` +44.9 % then +45.5 % (`/float` +6.2 % then +5.0 %), and `(*Recorder).Table` (dd6bb8d) `BenchmarkRecorderTable/delete` +6.9 % then +7.2 % (`/put` +5.5 % then +4.6 %; the lane's path `/put` +6.7 %). `readLine`'s commit (c61d7ef) read `BenchmarkReplayLine` +3.4 % to +6.5 % in both runs, while `BenchmarkReadLine` stayed level and the lane's path at its end showed no replay cost. The third rule-13a review ([the review](../reviews/s1-1c-6-playback-review.md), the repo's `architect-reviewer` with `the-fool`; the coordinator checked its prototypes: each passes the playback suite, every allocation pin and a differential test against a verbatim copy of the whole function, and is lint-clean) found one cause for both: each helper took the whole `event.Value` (88 bytes) or `plan.Table` (64 bytes) by value, where design §8 P.2 asked for the one field it needs, so every value or row stored and reloaded the struct across a call. Its timings counted instructions and cycles (the machine was loaded and on battery); the chosen designs are re-measured alone before lane P hands back.

1. **`AppendValue` takes option V1, with an exception to decision 1 of the plan check for its residual cost** (as recommended): the helpers take only their field (`appendFloat(dst, f float64)`, `appendTimestamp(dst, ms int64)`, `appendObject(dst, obj any)`), and `appendObject`'s refusal is built out of line in `objectError` so that `appendObject` inlines (cost 78 of 80); indicatively objects +3 %, floats +3 %, every other kind level, byte-identical output over 2,000,000 generated values. Rejected: keeping `AppendValue` whole under a PERMANENT waiver.
2. **`(*Recorder).Table` takes option T1** (as recommended): its row loop moves whole into `(*Recorder).tableRows(name, opName string, cols []event.Attr, rows [][]event.Value) error`, called once per `Table` call; `Table` keeps the range check and builds the delete row's key columns (E4); the op is written as `{"op":"` + opName + `","row":{` instead of through `appendString`, since `opName` is only "put" or "delete" (a comment says so); indicatively 7-12 % faster than the whole function, byte-identical over 300,000 generated writes. Rejected: the same move without the op change (+2-4 %); keeping `Table` whole under a PERMANENT waiver.
3. **`readLine`'s split stands** (as recommended): a placement control, `dd6bb8d`'s code unchanged with one unused function putting `Next` and `readLine` at `c61d7ef`'s addresses, is as slow as `c61d7ef` on the replay lines, with the same instructions per line; so the cost is code placement, and the lane's path at its end is level. Rejected: keeping `readLine` whole under a PERMANENT waiver.
4. **T1's op write is no cost under the escape rule** (as recommended): its `b = append(b, opName...)` reads `escapes to heap` in `tableRows`, a line the group did not have (`escapes.py` exit 1, the package 670 to 672 lines with its `append` summary); it is the same bytes appended to the same buffer that `appendString` appended before, the six neighbouring appends carry the same line, and the allocations stay equal (`TestRecorderTableAllocatesNothingPerRow`: 0 per row). Rejected: writing the op through `appendString` again (the review's T2, +2-4 %).

### Owner decisions, 2026-11-19 — the gate's process runner

Found while fixing `test_gorun`'s limit case (a test that raced the child's start-up under load; fixed in the test, red first under 140 CPU hogs): in `gate/bench/gorun.py` `run()`, the child is started inside `term.critical()` before the `try` whose handler stops the child's group, so a stop that lands while the child starts is raised after the block, outside that `try`, and the child's group keeps running, against the module's contract.

1. **Fixed in this sprint** (as recommended; a scope change): one commit on the sprint branch, its test shown failing first, in the shape `gate/proofs/drivers/support.py`'s `run_process` already uses. Rejected: a known issue forwarded to a later sprint.

### Owner decisions, 2026-11-19 — S1.1c-6's review and break-it

The blind architecture review (the repo's `architect-reviewer` with `the-fool`) and the QA break-it (`qa-expert` with `the-fool`) of the combined build at 0f533a0 found no blocker and no engine behaviour change: the break-it ran `main` and the branch side by side on 1,141,815 mutated programs, 788,300 decoder inputs, 15,000 recordings and 1,800 live deployments, and every output agreed but the decided changes. Their findings, checked by the coordinator, are in [the architecture review](../reviews/s1-1c-6-combined-architecture.md) and [the break-it](../reviews/s1-1c-6-breakit-qa.md).

1. **The expr fence is tightened in this sprint** (as recommended; CA-S1): `tools/importcheck/rules.json` allows `internal/expr` the `Literal` prefix and the exact `LitX` constants instead of the `Lit` prefix, which admitted lane M's `model.LitValue` and `model.LitType` against the decision of 2026-11-04 ("expr reads `model.Expr` only"); a planted archcheck test shows `model.LitValue` in expr red. Rejected: a known issue for S1.1c-7.
2. **Both gate-tool defects are fixed in this sprint** (as recommended; BK-S1, BK-L1, BK-L2, CA-L4): `gate/bench/load.py` counts a test that started and never finished as a failure and shows the binary's panic lines, and `gate/bench/gorun.py` sends its final group kill from a `finally`, so neither a stop after the leader exits nor a second interrupt in the grace leaves the group running; each made green against the break-it's red test. Rejected: fixing `load.py` only; the backlog.
3. **The 100-commit cap is met without rewriting the pushed branch** (as recommended; CA-S3): the combine rows (the two issue closures, the ADR and known-issue updates) and the close-out documents are folded into as few commits as possible. Rejected: squashing earlier commits by a force-push, which would break the commit ids the record cites.
4. **The cited baselines are kept by archive tags; the other two later items go to the known issues** (as recommended): lightweight tags `archive/s1-1c-6/<id>` are pushed for the baseline commits the decisions, the record and the test comments cite that are not on the merged branch (CA-L1); no check yet pins the inlining the redesigns rely on (CA-L2) and the permanent differential tests double the event package's race time (CA-L3), both recorded as known issues for a later sprint (S1.1c-6-1 and S1.1c-6-2), the race time watched at T4. Rejected: leaving the baselines on local branches only.

### Owner decisions, 2026-11-19 — S1.1c-6's T4 and the owner's check

The first full T4 of the fixed branch, at c6660f3 (run 20261119T112928Z-774605), failed on one row: `proofs` timed out after its 600 s cap, run beside the `race` row (453 s); alone it took 227.7 s, 239.7 s and 242.4 s, and CI runs it as a job of its own. During the owner's check the owner found test files in `internal/runtime` named after a sprint (`breakit_s3_3_1_test.go`, `fixround_s3_2b_1_test.go`, `goroutines_s3_3_2_test.go`). Across the tree, 84 test files (64 Go, 20 Python) are named after a sprint (63) or only after a review step or a lane (21: `breakit_test.go`, `breakit2_test.go`, `fixround_test.go`, `test_breakit_rows.py`, `test_law_lane_d.py`), and a name search finds 107 test functions named the same way (`TestBreakit…`). S1.1c-6 itself added one, `TestBreakitExprFenceLitPrefix` in `tools/archcheck/breakit_test.go` (b20a496), and renamed three gate tests to the new sprint's id (`test_parts.py`'s `test_the_bound_is_s1_1c_7` and `test_a_forward_past_s1_1c_7_is_red`, `test_aging.py`'s `PrintedParts.test_at_s1_1c_7s_close_aging_names_exactly_the_undecided`), against the plan check's brief (a new test named for what it tests, never for a sprint).

1. **`proofs` runs alone at T4** (as recommended): the row is `exclusive` in `gate/registry.json` (544bf94), so the local scheduler starts nothing beside it, as CI's own job runs it; the 600 s cap is unchanged. Rejected: running T4 job by job with no gate change (the full local T4 stays red under that load); raising the cap (a wider margin that still depends on what runs beside it).
2. **The four test names S1.1c-6 added or renamed go to S1.1c-7 with the rest** (as recommended; OC-1): one review renames every test by one rule, and the sprint's last commit under the cap stays free for a CI fix. Rejected: renaming them in S1.1c-6 (commit 99, leaving none under the cap). *(annotated 2026-11-20: every rename goes to S1.1c-8 — [S1.1c-7's plan check](#owner-decisions-2026-11-20--s11c-7s-plan-check), decisions 1 and 8)*
3. **S1.1c-7 is widened, the test names first** (as recommended): an architecture and QA review of every test file and test function by what it tests, each moved or renamed into the package and file that own the code it tests, and a gate check refusing sprint ids, review steps (`breakit`, `fixround`) and lane names in test file and test function names; all before S1.1c-7's size limits, and S1.1c-7 resized at its plan check. Rejected: sprint ids in file names only (the plan's line as written); a sprint of its own before S1.1c-7. *(annotated 2026-11-20: superseded by the whole-code survey and the re-cut: S1.1c-7 fixes correctness, S1.1c-8 the names and the check — [the survey](#owner-decisions-2026-11-20--s11c-7s-survey), [S1.1c-7's plan check](#owner-decisions-2026-11-20--s11c-7s-plan-check), decision 1)*

### Owner decisions, 2026-11-20 — S1.1c-6's close-out

After PR #49's merge (rebase, `main` 54c45dc, 99 commits; `main`'s CI green on the merge commit, the owner reported). Four answers.

1. **Each proof goes into the record as it is made** (as recommended; from the retro): a split's decision-1 verdict, a coverage re-derivation, an `astequal` result or any other proof an acceptance line names is written into the sprint record, with the commit it measured and its numbers, in the session that makes it; the combined review (G3) starts only when every proof made so far has its row (sprint model §10). The owner's check's verifier found four such proofs missing at G4, rebuilt from scratch logs.
2. **Timing runs on mains power only** (offered beside the first and chosen; from the retro): a benchmark comparison checks the power source before and after its session, and a session on battery is discarded, never used for a verdict; a gate run's pass or fail on battery stands (sprint model §10).
3. **The sprint's branches and worktrees are deleted** (as recommended, after the coordinator's check): `s1-1c-6/integration` local and remote, the 32 other local `s1-1c-6/*` branches (the lanes', the fixes', W0's, the combined branch and the pre-squash and pre-rebuild copies), `breakit/s1-1c-6`, and the 18 worktrees. Every commit the record, the decisions and the reviews cite stays reachable: the sprint branch's through GitHub's `refs/pull/49/head` (`main` holds their rebased copies), the rest through the 31 `archive/s1-1c-6/*` tags, which stay. Rejected: deleting only the branches whose every commit is on `main`; keeping every branch.
4. **The close-out goes up as its own docs PR** (`docs/s1-1c-6-close-out`), as for the last six sprints (as recommended). Rejected: folding it into S1.1c-7's PR.

### Owner decisions, 2026-11-20 — S1.1c-7's survey

At S1.1c-7's start, before its plan check. The owner asked for every source file to be read for weak names and bad code, and set the standard in these words: "look at naming best practices based on the intent of the logic, where its being used, usecase, layer etc. don't put dump names period!" and "we cannot have a test named after a sprint". Eight answers.

1. **S1.1c-7 in two parts, the names first** (as recommended; asked before the survey). *(annotated 2026-11-20: superseded by decision 6 and then by [S1.1c-7's plan check](#owner-decisions-2026-11-20--s11c-7s-plan-check), decision 1)*
2. **Every source file is read, as the sprint's first step,** by fresh `refactoring-specialist` agents under one brief, each name judged by its intent, use sites, use case and layer, with GitNexus required for every production name reported. Result: [the survey](../reviews/s1-1c-7-survey.md), 650 files and 1,442 findings in twelve groups, [every finding](../reviews/s1-1c-7-survey-findings.md) by a stable id.
3. **Up to six agents at once, for this read-only survey only** (as recommended): an exception to ground rule 17's two, which stands for every other job.
4. **The agents report everything they see as wrong,** with no fixed list. The size limits are left out, being S1.1c-5-3's.
5. **The owner places each group of findings at the plan check** (as recommended).
6. **Every rename of an exported name needs the owner's yes** (as recommended).
7. **The placement: three parts, correctness first** (as recommended): S1.1c-7 = G10, G7a, G2, G3 and the naming check; S1.1c-8 = G4 to G9 and G11; S1.1c-9 = the size findings and the exclusion machinery's retirement; then S4.1. *(annotated 2026-11-20: re-cut into four at [the plan check](#owner-decisions-2026-11-20--s11c-7s-plan-check), decision 1)*
8. **The three gate holes (G1) go up at once as a small fix PR** (as recommended): archcheck's globals check (`clear`, a reassigned sentinel or Must value) and the git helpers' exit codes. Merged as PR #51 (`main` a2a63be, 5b4ddac). **Both survey documents are committed under `docs/reviews/`** with the plan check (as recommended).

### Owner decisions, 2026-11-20 — S1.1c-7's plan check

After [the plan check](s1-1c-7-plan-check.md) v1 to v3 and three rounds of blind reviews ([architecture](../reviews/s1-1c-7-plan-check-architecture.md), [QA](../reviews/s1-1c-7-plan-check-qa.md)). Twelve answers.

1. **The programme is re-cut into four, correctness first** (as recommended; the 443 findings of the survey's decision 7 need about 97 commits before a fix round, against the cap of 100).
   - **S1.1c-7** fixes correctness: G10's 22 open findings (G10-6 is G1-1, fixed in PR #51), G7a's 6, G2's 156 and G3-72.
   - **S1.1c-8** fixes the names: G3's other 257, the renames S1.1c-7 carries (decision 8), the naming check registered as a row, and the rename proof tools.
   - **S1.1c-9** cleans the size findings of known issue S1.1c-5-3 (the root package, `internal/expr`, `internal/model`, `internal/partition`, `tools/apipartition`, `tools/archcheck`: 48 findings) and retires the exclusion machinery, before its 13 TEMP entries expire on 2027-02-11.
   - **S1.1c-10** takes the rest (996 findings), sized at its own plan check.
   - **S1.1c-5-3's forward moves from S1.1c-7 to S1.1c-9,** and its `decision` names this section. `LAST_PART` (`gate/runner/parts.py`) and the 13 reasons in `tools/allowlists/smells.json` move with it, at S1.1c-7's G0, red first.
   - Rejected: the same split with the size work last; one sprint of 443.
   - *(annotated 2026-11-27: S1.1c-8, -9 and -10 are struck, never reused. The names, with every test's level and home, run before S4.1 as S1.1c-12 (production names) and S1.1c-13 (the tests), after the nets sprint S1.1c-11; S1.1c-9's size work and S1.1c-5-3's forward move to S1.1c-14 after S4.2, with `LAST_PART`; the rest is S1.1c-15, before S12 — [the names before the pattern engine](#owner-decisions-2026-11-27--the-names-before-the-pattern-engine), decisions 1, 3 and 5.)*
2. **No sizing spike; S1.1c-7 is sized from S1.1c-6's rate** (not the recommendation, a half-day spike): about 39 SP, about 12 days.
3. **The design notes decide behaviour that no design decides, and the text users see** (not the recommendation, which brought them to the owner at G1): each with its input, the candidate outcomes, the reason and, for text, a dry run through the tests that pin it; checked by the blind reviewers; recorded as the note's choice. Rejected: the owner at G1; the owner for two cases only.
4. **A test is deleted only with proof; other non-simple changes wait** (as recommended): a deleted test or a removed assertion needs one plant per assertion, caught by it before and by a remaining test after, or an unchanged covered-statement set. Merging or splitting tests, moving tests between packages (`_test` and internal included) and splitting the replay corpus file go to the later duplication-and-placement work. Rejected: all now; none now. *(annotated 2026-11-27: moving tests to their home, and G8's other findings in tests, now run in S1.1c-13 before S4.1; this decision's proof rule for a deleted test or assertion still applies there — [the names before the pattern engine](#owner-decisions-2026-11-27--the-names-before-the-pattern-engine), decision 1.)*
5. **The naming rule is the wide one** (not the recommendation, which left out the prefixes): sprint ids, review steps, lane and wave words, review ids with a digit (`qb3`, `bk2`), and the review-role and sprint-shorthand prefixes `bk`, `qa`, `qb`, `pq`, `pa`, `cv`, `cvi`, `cn`, `q2`, `pb` as whole tokens, in file, test, class, method and helper names: 429 names in 105 files at 5b4ddac. File-topic prefixes (`cg`, `ld`, `hp`, `rs`, `im`, `ep`, `pe`, `cd`) and subtest strings stay manual.
6. **One Python tool checks both languages' test names, from one word list** (as recommended). S1.1c-7 builds it report-only; S1.1c-8 registers it as a row from T0, red first. Rejected: extending `archcheck -tests` and the `pytests` row.
7. **A weighted, seeded spot-check after each wave** (as recommended): every behaviour fix, deletion and comment-only fix, at least a quarter of each lane's other test fixes (at least five), drawn by a hash of the wave's commit; one failure re-checks that lane's fixes of that kind. Rejected: a flat 10 %; none.
8. **S1.1c-7 renames no existing test** (as recommended): a rename a finding proposes, alone or beside a stronger assertion, goes to S1.1c-8, where its proof is built. A test whose assertion G0's re-cut must change gets a name for what it asserts in that commit. Rejected: a small rename checker built in S1.1c-7.
9. **G10-22 and G10-15 are decided by the design notes** (as recommended): both are in internal packages, outside the `apidiff` row's scope. This replaces the answer, given on a wrong premise, that brought them to the owner under ground rule 3.
10. **G2-24 is fixed in full** (as recommended): every instrument's `code` list in `gate/law.json` is completed and the closure test judges every instrument. This replaces the backlog item of [2026-11-14, during S1.1c-5's W0](#owner-decisions-2026-11-14--during-s11c-5s-w0), decision 1. Rejected: listing the known gaps by name.
11. **The 15 TEMP entries of `tools/allowlists/vulns.json` that expire on 2026-12-14** (golangci-lint v2.15.0 built with go1.27.0): the coordinator first looks for a golangci-lint release built on Go 1.27.4 or later, bumped by a small fix PR with the owner's yes. If there is none, the owner renews them by decision before the date (as recommended). Rejected: building golangci-lint from source with the pinned Go; renewing now. *(Annotated 2026-12-12: v2.16.0, built with go1.27.4, is that release; the 15 entries go with the bump, [outside the sprint](#owner-decisions-2026-12-12--outside-the-sprint-the-linters-advisory-and-the-macos-runners), answer 1.)*
12. **The card is approved and G0 starts; `s1-1c-7/integration` is pushed as it grows** (as recommended).

### Owner decisions, 2026-11-20 — S1.1c-7's design (G1)

After the nine design notes ([the coordination record](s1-1c-7-design-coordination.md) lists them), their blind reviews ([architecture](../reviews/s1-1c-7-design-architecture.md) in two parts, with the-fool; [QA](../reviews/s1-1c-7-design-qa.md) in two passes) and two pre-checks of their plants against the code. Five answers, all as recommended except the first, which the owner gave unasked.

1. **Up to six agents at once for every S1.1 job, until S1.1 closes** (the owner's instruction, given while the design notes were written; earlier the same day six were allowed for the design notes only). Ground rule 17's two return when the S1.1 row closes. One owner per file, a fresh agent per job, the coordinator's check of every hand-back, and one heavy gate run at a time all stay. *(annotated 2026-11-27: this holds for every S1.1c row wherever it sits, S1.1c-14 and S1.1c-15 after S4.2 included; S4.x and the later sprints run under rule 17 as written — [the names before the pattern engine](#owner-decisions-2026-11-27--the-names-before-the-pattern-engine), decision 8.)*
2. **G10-20's leftover logic window becomes known issue S1.1c-7-1** (correctness: no), forwarded to S1.1c-10. Fixing the data race (the unlocked read of `waited`) leaves a window where a Drain whose quiet step failed can put the app's phase back to active after another Drain has begun draining; the draining flag still refuses input, so nothing is lost. Rejected: the backlog; fixing it now in lane E1, which is at its commit ceiling. *(annotated 2026-11-22: closed in S1.1c-7 by the Drain fix, [the Drain fix's design](#owner-decisions-2026-11-22--the-drain-fixs-design). The claim that the draining flag still refuses input was wrong once the live Drain met its deadline on a stuck run: the app then kept taking input, PR 2's review finding PR2Q-1.)*
3. **Known issue S3.3-1-3 stays at S8**; E1's design recommends one rule for all input after a drain (no drained batch end queued) as its fix, and that recommendation is recorded in its row. S1.1c-7 fixes only the part no design decides: a derived stream's batch end after the drain no longer reaches the recording. Rejected: pulling S3.3-1-3 into S1.1c-7. *(Annotated 2027-01-02, [owner](#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 4: brought forward to S4.1b-3, with that one rule.)*
4. **G10-1 is fixed with option B**: an app's starting rows travel in `runtime.App.Loads` and are applied in the router's activation step, so a Start that fails before the activation changes nothing and may be retried. Its cost, accepted: three commits across three lanes (E1's runtime seam with `App.Loads` and `TableLoad`, a new `(*table.Table).Check` in its own commit before wave 2, E2's facade half), each app's recording queue sized at its RecordQueue plus its starting rows, and the starting rows checked at Add. Rejected: option F (the facade alone), which leaves a concurrent Send able to see a table before its starting rows and lets Start block past its deadline.
5. **The build runs W0 with four agents** (mutate.py's contract and the bench fixes; the naming tool; W0-go's tool tests; `table.Check`), **then lanes A1, B, E1 and A2 together, then E2 and CD**, with the stratified spot-check after each wave. Rejected: the plan's five waves of two.

The design notes' own choices (undecided behaviour, user text, the recording queue's size, G2-107's narrowed header) are listed in the coordination record as the notes' or the coordinator's choices, not as owner decisions.

### Owner decisions, 2026-11-21 — S1.1's pull requests

During S1.1c-7's W0, the owner said the sprint can use more than one pull request. Three answers followed, all as recommended.

1. **One pull request per wave.** S1.1c-7 has three:
   - PR 1: the plan check, the design notes and W0 (the proof tools, the naming tool, W0-go's tool tests, `table.Check`);
   - PR 2: the four lanes of W1 and W2 (A1, A2, B, E1);
   - PR 3: W3 (E2, CD), T4 and G5.

   Lanes that depend on each other land in the same pull request: A1's G3-72 edit to an A2 driver, and E1's C7 before E2.

   Rejected: one pull request per lane, which forces a merge order across those couplings; two pull requests, the second about 60 commits with one late review.
2. **The rule holds for all of S1.1** (S1.1c-7 to S1.1c-10): each pull request at most 100 commits, with linear history. Ground rule 19's text is unchanged. This decision overrides its "one sprint = one PR" until the S1.1 row closes, as decision 1 of [S1.1c-7's design (G1)](#owner-decisions-2026-11-20--s11c-7s-design-g1) does for rule 17. The plan check's commit cap and running total apply per pull request.

   Rejected: S1.1c-7 only; changing rule 19 for good. *(annotated 2026-11-27: "S1.1c-7 to S1.1c-10" now reads every S1.1c row, S1.1c-11 to S1.1c-15, wherever it sits; S4.x and the later sprints run under rule 19 as written — [the names before the pattern engine](#owner-decisions-2026-11-27--the-names-before-the-pattern-engine), decision 8.)*
3. **Each pull request passes T2 and T4** (the proofs and lint jobs) **and a blind architecture and QA review of its combined build**, whose findings are fixed before the pull request reaches the owner. The whole-engine break-it stays at G5.

   Rejected: the gate alone for each pull request, with one combined review at G5.

### Owner decisions, 2026-11-21 — S1.1c-7's PR 1 review

W0's seeded spot-check and PR 1's two blind reviews (architecture, QA) are recorded in the [sprint record](s1-1c-7-record.md). Four answers, all as recommended, and one standing instruction.

1. **mutate.py has one way of running.** Every Go run, in every mode (single, plain batch, `--repeat`, `--race`, `--cpu`), runs in a throwaway worktree at the commit, with the plant committed, as `--py` and `--expect` already did. The overlay path is deleted, and a plant in a `.go` file the test's build never compiles is refused before any build.
   - This closes PR1A-1, PR1A-2, PR1Q-7 and PR1Q-11.
   - It supersedes design-W0's "plain and single modes keep the overlay" and the plan check §2's "Go applies it through the overlay".
   - Rejected: keeping the overlay and adding refusals (three ways of running, and a dirty check whose scope is a judgement call).
2. **G2-17's aging test keeps reading the live plan.** It is the one check of [S1.1c-5's design, after the reviews](#owner-decisions-2026-11-14--s11c-5s-design-after-the-reviews), decision 2, on the real files. Its witness becomes made-up issues, so closing known issues cannot turn it red. The plan check §12's "read fixtures" is annotated.
   - Rejected: a fixture-only test, which would leave the real plan unchecked until the close itself.
3. **W1+W2's lanes start alongside PR 1's review.** Every lane proof is re-run on the fixed tool when its commits are picked.
   - Rejected: holding the lanes until the review is fixed.
4. **The fix round's later items are fixed, not deferred:**
   - PR1A-4's depth-2 forge, by judging Go runs from `go test -json` actions;
   - the re-check's three later items.
5. **Standing instruction (the owner, unasked): "accuracy of the software matters more than speed of delivery, always."** The coordinator serialises heavy, load and timing runs on a quiet machine, re-runs every proof on the integration branch, and re-checks fixes to CRITICAL-rated code before the owner sees them.

### Owner decisions, 2026-11-21 — main's red nightly and PR 1's CI

The owner reported two failed CI runs: main's scheduled nightly (44896088970, at 5b4ddac) and PR #52's first run (44907887725). Both were diagnosed in the [sprint record](s1-1c-7-record.md). Two answers, both as recommended.

1. **Main's nightly gets a separate small fix PR (#53),** not a commit in PR #52.
   - **Cause:** `race-stress` ran `go test -race -count=20 ./internal/runtime` with no `-timeout`, so Go's 10-minute default covered all 20 repeats: 519.8 s one night, 601 s the next. It was not a hang.
   - **The fix:** `-timeout 25m` under `--repeat`, pinned inside the row's `timeout_s` by a test reading the registry.
   - The fix PR passed T2, T4 and a blind architecture and QA review, under [S1.1's pull requests](#owner-decisions-2026-11-21--s11s-pull-requests).
   - Rejected: folding it into PR #52, which would keep main red until PR #52 merges and widen PR 1's scope.
2. **F6 is pushed to PR #52.** PR #52's Linux `test` job failed because `go list -race` needs cgo and the gate pins `CGO_ENABLED=0`. Under `--race`, mutate.py now runs go with cgo on, as the gate's race row does.
   - Rejected: building F6 and asking again before the push.

### Owner decisions, 2026-11-21 — after PR #52 and #53 merged

PR #52 and #53 landed by rebase-merge, so their commits have new ids on main. Three answers, two as recommended.

1. **The integration branch is force-pushed to its rebase onto main,** once the running load checks had finished, with a lease. Nothing on main is rewritten. The old head stays in the local backup branch `s1-1c-7/integration-pre-rebase`. [`commit-map.json`](s1-1c-7-plants/commit-map.json) maps the old commit ids to the new.
   - Rejected: pushing the rebased branch under a new name, which leaves two integration branches.
2. **The merged branches are deleted:** `s1-1c-7/pr-1`, local and on GitHub, and the local lane branches `w0-py-a`, `w0-py-b`, `w0-go`, `table-check` and `pr1-fix`. Each was checked against main with `git cherry` first.
   - Rejected: deleting `pr-1` only, or keeping all of them until the sprint closes.
3. **PR #53's two later items are fixed in S1.1c-7 now (≠ R),** not put in the backlog:
   - race.py reads `--repeat` once, in its parse loop (FRT-A-2);
   - it refuses a count below 1 before go runs (FRT-Q-3).

   The fix is de42f64 on the integration branch. It was built test-first, had a narrow re-check by PR #53's reviewers, and goes in PR 2. The recommendation was the backlog, since neither item gives a wrong verdict.

### Owner decisions, 2026-11-22 — CI coverage

Asked how CI could take over part of PR 2's verification, the owner asked instead for a review of what CI and the nightly cover, and for more coverage. The coordinator's review: [s1-1c-7-ci-coverage-review.md](../reviews/s1-1c-7-ci-coverage-review.md). Three answers.

1. **A CI-coverage sprint with all four packages (C and D ≠ R).** The recommendation was A and B.
   - **A, test-strength re-checks:**
     - a nightly row re-runs the committed plant batches against HEAD;
     - a plant whose code has moved is reported as stale, never as a pass.
     - *(annotated 2026-11-27: the nightly runs a maintained live set, `gate/nets.json`, seeded from the committed batches, each plant a net or retired with a reason; each test runs once without its plant first; a fast T2 check reds the PR that leaves a net stale — [S1.1c-11's plan check](#owner-decisions-2026-11-27--s11c-11s-plan-check), decision 2.)*
   - **B, deeper concurrency:**
     - race-stress for `internal/playback`, `internal/partition`, the root package and `io/inmemory`;
     - a `-cpu 1,4` pass over `internal/...`;
     - a nightly load row for the tests the sprints flagged as timing-sensitive;
     - `stress.py` for the gate's threaded Python tests;
     - the nightly split into parallel jobs.
   - **C, wider inputs and gate coverage:**
     - fuzz targets, the playback recording reader first, then the expression and validation inputs;
     - real fuzzing of archcheck's target;
     - coverage floors for `tools/` (Go) and `gate/` (Python), set after a measured baseline.
   - **D, platform and performance:**
     - a nightly macOS run of the test job;
     - a nightly benchmark record, kept as an artifact with no pass or fail.
2. **Its own sprint, right after S1.1c-7 and before S1.1c-8,** as recommended. S1.1c-8 and S1.1c-9 are broad refactors that need the stronger nets first. *(annotated 2026-11-22: re-planned the same day. A, B and D's macOS job run as a short sprint after S1.1c-7; C's fuzz targets go with the sprints that add the inputs; D's benchmark record moves into S10. See [the MVP-first re-plan](#owner-decisions-2026-11-22--the-mvp-first-re-plan).)* *(annotated 2026-11-27: that sprint is S1.1c-11, before the names — [the names before the pattern engine](#owner-decisions-2026-11-27--the-names-before-the-pattern-engine), decisions 2 and 5.)*
   - The sprint's id, its row in `gate/sprints.json` and its row in sprint-plan §3 are set at its own plan check.
   - The reason: inserting a part before S1.1c-8 changes the printed order that `aging` reads.
3. **Long-running tests run in the nightly; PR CI stays quick** (the owner's principle, stated after the answers).
   - The nightly holds concurrency stress, load runs, fuzzing, the plant re-checks, the macOS test run and benchmarks, so that opening and merging a pull request stays easy.
   - **Target:** PR CI's wall time is no longer than today's, about 10 minutes (gate #115 on main: 9m55s).
   - The sprint's plan check reviews whether any current PR job belongs in the nightly instead.

### Owner decisions, 2026-11-22 — G2-24's code lists

G2-24 (S1.1c-7's plan check, Q10) makes `test_instruments_pin.py` judge every instrument's `code` list in `gate/law.json` against its row module's import closure. Two answers, one as recommended.

1. **The strict rule (≠ R):** an instrument's `code` list is exactly its import closure, with no exceptions.
   - `gate/runner/pyshim.py` leaves the lists of pyfloor, pytests and proofs. Those rows start it by path; none imports it.
   - It stays a law path (`gate/runner/` is in `paths`), so LAW Δ still shows any change to it.
   - The recommendation was to keep it listed, with one named exception in the test for a module a row starts by path. Its cost was a hand-kept list of three rows.
2. **G2-24 goes in PR 2,** as recommended, so PR 2's spot-check and blind review cover it.
   - Rejected: holding it for PR 3, which would keep PR 2 exactly W1 and W2 but leave G2-24 waiting a wave.

### Owner decisions, 2026-11-22 — the recorder's starvation and C7's timing

Found while timing E1's C7, and already on main: with one CPU (`GOMAXPROCS=1`), a caller that runs `TableWrite` in a tight loop starves the app's recorder goroutine. The recording stops early with "recording queue full"; detection goes on, but the replay log is cut short. With 2 or more CPUs the recorder keeps up, and `Send`, which does not wait for a reply, is not affected. Evidence in the [sprint record](s1-1c-7-record.md). Two answers, both as recommended.

1. **The starvation is fixed in S1.1c-7, in PR 2,** before PR 2's review.
   - The full loop applies: a design note that confirms the cause on one CPU, blind reviews, a test that fails first on one CPU, the fix, timings on the per-event path, and load runs.
   - Rejected: the fix in PR 3, which ships PR 2 with the weakness; a known issue for a later sprint, the default for new work under ground rule 7.
2. **C7's table-write path is timed with no recorder.** `BenchmarkTableWritePath` runs on an app without a recording, so compare.py judges it at one CPU like every other benchmark. A recorded variant comes with the starvation fix. *(annotated 2026-12-02: [the recorder's wait at a full queue](#owner-decisions-2026-12-02--the-recorders-wait-at-a-full-queue).)*
   - Rejected: keeping the recorder and timing on all CPUs, outside compare.py's one-CPU method (S1.1c-6), for a noisier verdict.

### Owner decisions, 2026-11-22 — PR 2's remaining steps

The owner asked whether the remaining steps were worth their time for the MVP. Three answers, two as recommended.

1. **The starvation fix stays in PR 2 (≠ R).** Asked again, the owner kept [the earlier answer](#owner-decisions-2026-11-22--the-recorders-starvation-and-c7s-timing). The recommendation this time was a known issue with a forward, since the weakness is old, narrow and never affects detection.
2. **W1 and W2 skip their spot-check** (plan check §7.6). *(annotated 2026-11-22, later the same day: the owner asked for the work in hand to go out as pull requests at once. PR 2 opens before its blind review and before the starvation fix; its body lists both as open.)* The coordinator had already re-run every lane proof in full on the integration branch ([the record](s1-1c-7-record.md)), so a sampled re-run adds little. PR 2 keeps its blind architecture and QA review, the fix round, T2 and T4.
   - Rejected: keeping both; T2 and T4 only, which breaks [one review per pull request](#owner-decisions-2026-11-21--s11s-pull-requests).
3. **The coordinator drafts an MVP-first re-plan** of what follows PR 2 (W3, the CI-coverage sprint, S1.1c-8 to -10), for the owner to decide on. Nothing changes until then.

### Owner decisions, 2026-11-22 — the MVP-first re-plan

The owner asked whether the work ahead of the MVP's features was worth its time. The plan then put five blocks before S4.1: the rest of S1.1c-7, the CI-coverage sprint, and S1.1c-8, -9 and -10. The coordinator drafted a re-plan. Two answers, both as recommended.

1. **MVP first.** After PR 2, the order is:
   1. S1.1c-7's W3 (lanes E2 and CD), whole, then PR 3 and the close. W3 holds five behaviour defects and makes 43 tests truthful in the packages the pattern engine changes next.
   2. A short nightly-nets sprint: the CI-coverage sprint's packages A and B, and D's macOS job.
   3. S4.1 and S4.2, the pattern engine.
   4. The MVP's later sprints, S5.1 to S12, with the debt slices of decision 2 between them.

   C's fuzz targets go with the sprints that add the inputs, and D's benchmark record moves into S10, which owns benchmarks.
   - Rejected: the same without the nets sprint; the plan as it stood, about 5 to 7 weeks before any MVP feature; stopping S1.1c-7 after PR 2, which leaves five known behaviour defects open.
   - *(annotated 2026-11-27: the names now run between the nets sprint and S4.1, as S1.1c-12 and S1.1c-13; the nets sprint is S1.1c-11 — [the names before the pattern engine](#owner-decisions-2026-11-27--the-names-before-the-pattern-engine), decisions 1, 2 and 5.)*
2. **The survey's technical debt is all fixed before v0.1.0, in slices.** Each package's findings are fixed right after the MVP sprints that reshape it, so the cleanup lands on final code:
   - after S4.2: the size limits (S1.1c-9's scope, before its exemptions expire on 2027-02-11), the survey's findings in the pattern engine's packages, and the behaviour leftovers S1.1c-7 forwards to S1.1c-10;
   - before S6.1, the Go API sprint: the public names, approved one by one;
   - before S12: the test renames (S1.1c-8's scope) and whatever is left.
   - Rejected: one debt block before S12; all of it before S4.1.
   - *(annotated 2026-11-27: the public names and the test renames move before S4.1 (S1.1c-12, S1.1c-13); the slice after S4.2 is S1.1c-14, with S1.1c-7-2 and S1.1c-7-3 forwarded there; what is left is S1.1c-15, before S12 — [the names before the pattern engine](#owner-decisions-2026-11-27--the-names-before-the-pattern-engine), decisions 1, 3 and 5.)*

**The re-cut is not made yet.** `gate/sprints.json`, sprint-plan §3, the known issues' forwards and the parts' bound move in one commit at a plan check after PR 2, as at S1.1c-7's G0. Until then the printed order stands. *(annotated 2026-11-27: made at [the re-cut plan check](s1-1c-recut-plan-check.md) — [the names before the pattern engine](#owner-decisions-2026-11-27--the-names-before-the-pattern-engine).)*

### Owner decisions, 2026-11-22 — ruff 0.17.6

PR #54's `canary` workflow went red on pins only: ruff 0.17.6 was released on 2026-11-19, and the one failing test pins `tools.json`'s versions. The `ruff` row itself passed on 0.17.6. One answer, as recommended.

1. **The upgrade is taken now, in its own small pull request (#55, merged the same day),** by the method of [2026-11-14](#owner-decisions-2026-11-14--s11c-4s-close-out): the candidate's pins, each archive's sha256 checked against GitHub's published digest, the tree and executable hashes re-taken with the installer's own code, the pin test red first.
   - Rejected: after PR #54 merges, or not yet. Either leaves main's Monday canary red.

### Owner decisions, 2026-11-22 — PR 2's review

PR #54's blind reviews ([architecture](../reviews/s1-1c-7-pr2-architecture.md), [QA](../reviews/s1-1c-7-pr2-qa.md)) found no blocker in the pull request's own changes. They found two more race windows in `Drain`'s revert, both already on main, and two tests missing on new code. The starvation fix's [design note](s1-1c-7-design-starvation.md) was ready the same hour. Three answers, all as recommended.

1. **`Drain`'s three race windows are fixed in PR 2, together.** They share one cause: a failed Drain puts the app's phase back from a stale snapshot.
   - The windows:
     - known issue S1.1c-7-1;
     - PR2A-1: a Start that succeeds while the app then refuses all input;
     - PR2Q-1: a Stop that fails while the app keeps taking input. The known issue's text, "nothing is lost", is wrong for this case.
   - One rule for the phase after a failed Drain, designed with a prototype, then built test-first from the reviewers' failing tests.
   - Rejected: fixing PR2A-1 alone; forwarding all three with the known issue's text corrected.
2. **The starvation fix's design is approved as recommended.** *(annotated 2026-11-22: its waiting flag dropped after the load runs, [the starvation fix under load](#owner-decisions-2026-11-22--the-starvation-fix-under-load).)*
   - At a full queue whose recorder goroutine is waiting for the processor, the router yields at most twice and offers the record again. A recorder that is behind still ends the recording at once, so detection never waits for the recording.
   - The old defect the note found, one `TableWrite` with more rows than the queue ending the recording at any CPU count, becomes known issue S1.1c-7-2, for the debt slice after S4.2.
   - `Config.RecordQueue`'s doc says that a very small queue can end a recording under bursts.
   - Rejected: yielding until the recorder has run, which makes detection wait; yielding at any full queue with no flag, which lets a slow recorder pace the router.
3. **One short QA pass covers the lanes the reviews did not reach:** A1, A2, B and G2-24. The first QA review was cut at 16 of its 45 minutes by the owner's deadline.
   - Rejected: accepting those lanes on the coordinator's re-runs and green CI alone.

### Owner decisions, 2026-11-22 — the Drain fix's design

The [design note](s1-1c-7-design-drain.md) for `Drain`'s race windows came with a prototype. It found two more windows of the same cause, so the fix closes five. Its rule: a Drain holds the app's phase at draining, the holds are counted, and when the last Drain that queued nothing gives up, the phase is put back to what the router holds the app as at that moment, not to a snapshot. *(annotated 2026-11-25: the restore now reads what Activate has finished, not the router's mark, so the input never opens before the app's goroutines run, [PR 2's re-check](#owner-decisions-2026-11-25--pr-2s-re-check).)* Two answers, both as recommended.

1. **The simpler form of the restore.** When a failed Drain puts a running app back, the phase may read inactive for an instant before it reads active. A `Send` landing in that instant is refused with `ErrInactive` where it would have been `ErrDrained`; it was refused in that window before the fix too. Every line of this form is pinned by a test that fails when the line is broken.
   - Rejected: the form with a second read, whose extra branch no test can turn red.
2. **An Activate that arrives while a doomed Drain is in flight keeps answering `ErrDrained`,** recorded as known issue S1.1c-7-3 for the debt slice after S4.2. It is older than the fix, and a repeated Activate succeeds.
   - Rejected: fixing it now, which adds a wait inside Activate and needs its own design.

### Owner decisions, 2026-11-22 — the starvation fix under load

The fix as approved yields only when the recorder goroutine's `waiting` flag says it has not had the processor. Under CPU load, with 28 hog processes, its one-CPU test passed 34 to 37 of 50 runs, and 18 of 50 under `-race`. The flag reads a recorder paused in the middle of a record as busy, so the router ends the recording instead of giving it a turn.
- Raising the yield bound to 4, 8, 16 or 32 did not help, nor did turning Go's signal-based preemption off.
- With the flag's condition removed and the bound at 2: 50 of 50, with and without `-race`.

Two answers, one as recommended.

1. **The flag is dropped: at a full queue the router yields at most twice and offers the record again, whatever the recorder is doing.** *(annotated 2026-12-02: the yields are gone; the router waits on the queue up to 100 ms, [the recorder's wait at a full queue](#owner-decisions-2026-12-02--the-recorders-wait-at-a-full-queue).)*
   - A Recorder blocked on disk or network is not runnable, so the two yields return at once and the recording ends, as before.
   - A runnable recorder, paused or slow because it computes, gets at most two turns per full queue. On one CPU detection then shares the processor with it instead of the recording ending; on two or more, the router's extra wait is at most two brief yields per record.
   - Rejected: taking the fix out of PR 2 and recording the weakness as a known issue. Keeping the flag was not offered: its test fails under load, which ground rule 11 does not allow.
2. **The bound stays at 2 (≠ R).** *(annotated 2026-12-02: the yields are gone; the router waits on the queue up to 100 ms, [the recorder's wait at a full queue](#owner-decisions-2026-12-02--the-recorders-wait-at-a-full-queue).)*
   - The load runs of the one-CPU test with 28 hog processes:
     - at 2, built as committed in 86aea25: one failure in about 850 runs. It came in a run of 50 on battery (49 of 50), then 50 of 50 under `-race`, 150 of 150 and 600 of 600.
     - at 8: none in about 800.
     - The difference is not significant either way.
   - A yield costs only at a full queue and stops as soon as the record fits. A Recorder blocked on disk or network makes each yield return at once.
   - The residual risk, stated in the [sprint record](s1-1c-7-record.md): under extreme load on one CPU, a recording can still, very rarely, end at a full queue, as it could on main before the fix. Detection never waits.
   - The recommendation was 8, for more turns when other goroutines (GC workers, the sink's flusher) queue ahead of the recorder. Its cost: the guard test and the plants move to 8, and a load re-check.

### Owner decisions, 2026-11-25 — PR 2's re-check

Fresh blind reviewers re-checked the fix round, 730fa8e..86aea25 ([architecture](../reviews/s1-1c-7-pr2-architecture.md#re-check-of-the-fix-round-2026-11-25), [QA](../reviews/s1-1c-7-pr2-qa.md#re-check-of-the-fix-round-2026-11-25)). They found no blocker, and one new gap in the Drain fix itself. The coordinator reproduced it: 3 of 3 at 86aea25, absent at 730fa8e. Two answers, both as recommended.

1. **RCA-1 is fixed in PR 2: a failed Drain opens an app's input only once Activate has started the app's goroutines.**
   - The gap: Activate is between the router's yes and its last step, which starts the sink flushers and the recorder. A Drain whose deadline had passed gives up in that instant. `restorePhase` read the router's `started`, so input opened before the goroutines ran.
     - Usually the events wait and are delivered a moment later.
     - If Close gives up at its deadline in that instant, outputs of Sends that returned nil are never delivered.
     - A burst bigger than the recording queue in that instant ends the recording.
   - The fix: Activate marks the app once its goroutines run, and the restore reads that mark. Activate's documented order, "starts … then opens its input", holds again.
   - Rejected:
     - keeping the code, with Activate's doc reworded and the two edges as a known issue;
     - forwarding it whole as a known issue.
2. **The six small findings are fixed now.**
   - RCQ-1: a test for the record count in the queue-full text.
   - RCA-2, RCA-3 (also RCQ-4): three comments that overstated the bounds on the yields and on a Drain's lock wait.
   - RCQ-2, RCQ-3: two tests that hung instead of failing when the code they guard breaks.
   - Rejected:
     - fixing RCQ-1 and the comments, and forwarding the two hanging tests;
     - fixing RCQ-1 alone.

### Owner decisions, 2026-11-25 — the Python builds 20261124

#54's canary went red on the pin test alone. python-build-standalone had published new builds of both pinned Pythons:
- the same versions, CPython 3.15.2 and 3.12.16;
- libffi, sqlite, zstd and expat updated;
- no security fix listed.

One answer, as recommended.

1. **A small pull request now, like #55.** #56 moved both Pythons from build 20261110 to 20261124 by the method of 71eb0fd8:
   - each archive's sha256 checked against GitHub's published digest;
   - the tree and executable hashes taken with the installer's own code;
   - the census rows re-taken.

   Merged 2026-11-25 (cc2c2c1).
   - Rejected:
     - keeping the old builds, which leaves the canary red wherever it runs;
     - taking the upgrade into PR 3.

### Owner decisions, 2026-11-25 — W3's start

W3 (lanes E2, CD1 and CD2) started from main at cc2c2c1 after #54 and #56 merged, three lanes at once. Two answers, one as recommended.

1. **The recording queue's cost per starting row is fixed in PR 3: the queue is released at Undeploy (≠ R).**
   - PR 2's review measured it (PR2A-3, PR2Q-10): 208 bytes per starting row, reserved at Deploy for a recorded app and kept for the app's life, and after Remove until Close, because the tombstone keeps the recorder's queue. About 198 MiB per million starting rows.
   - The fix: a coordinator commit in PR 3, by a fresh builder, test-first, with its load run; PR 3's blind reviews cover it. The reservation at Deploy stays.
   - The recommendation was a sentence on `Config.RecordQueue`'s doc now and a known issue for the debt slice after S4.2, with no engine change in W3's wave.
   - Rejected: nothing now.
2. **W3's spot-check is skipped, as W1's and W2's were,** as recommended. The coordinator re-runs every lane proof at the combined head, and PR 3's blind architecture and QA reviews are the independent check.
   - Rejected: keeping it, about an hour and one agent.

Also settled by the coordinator from the design, not a decision: PR2A-2 and PR2Q-5 (who owns the starting rows after Add) are met by E2-1's construction. Deploy builds the rows, hands them to Add and keeps no reference; `AppHandle.tableRows` goes.

### Owner decisions, 2026-11-27 — PR 3's review

Three fresh blind reviewers read W3 at 4ab0d26b: architecture, and QA in two halves by lane. None found a blocker.
- They found 8 should-fix gaps, all in W3's tests. The coordinator confirmed each one with a plant that no test catches.
- They found 2 stale test docs and 3 small later items.
- The architecture review found one older leak.

Three answers, all as recommended.

1. **The fix round covers every finding in W3's own work:**
   - the 8 should-fix test gaps (PR3Q-1, -2, -3, -20, -21, -22 and PR3A-1), each red first on its plant;
   - the 2 stale docs (PR3Q-4, the same line as PR3A-3);
   - the 3 later items: a test for Start's retry after an early failure (PR3Q-5); a check that the gate's not-built copy matches `conformance/notbuilt.json` (PR3Q-23); and a sentence beside the guard that the queue's release relies on (the architecture review's pre-mortem).
   - Rejected: the should-fix items and the docs only, with the 3 later items forwarded to the debt slice.
2. **The older leak is fixed in PR 3, design first (PR3A-2).** After Undeploy, the removed app's record keeps its tables, so their rows stay in memory until Close. The fix:
   - a short design note, because a caller-side table-write check can still read the tables then;
   - a fresh builder, test-first;
   - a re-check.

   It matches the queue's release of 2026-11-25.
   - Rejected: a known issue for the debt slice after S4.2.
3. **PR 3 is pushed and opened once the fix round is verified and T2, T4 lint and T4 proofs are green.** The new branch is `s1-1c-7/pr-3`, pushed with no force. The sprint-close docs then go onto the same pull request before the owner merges.
   - Rejected: asking again at that point.

### Owner decisions, 2026-11-27 — the names before the pattern engine

At the start of the re-cut plan check ([the plan check](s1-1c-recut-plan-check.md)), the owner asked that the naming fixes come before S4.1, "horrible otherwise". The owner then added two points: tests belong in the packages they test, and end-to-end scenarios are treated and placed apart from unit tests. The coordinator brought a strategy as four questions. Four answers, all as recommended.

1. **Every name, and every test's home, is fixed before S4.1.** Each test gets its level, its home and its name in one pass. The scope:
   - the survey's G3, the history names in tests: 425 in 105 test files on main 82c80be9, by the naming tool (`gate/runner/testnames.py`);
   - the 30 renames S1.1c-7 carries ([the record](s1-1c-7-record.md), its carried-renames table);
   - G4, the other weak names in tests (234);
   - G5, the weak names in internal production code (189);
   - G6, the public names (41), each with the owner's yes, as decided at [S1.1c-7's survey](#owner-decisions-2026-11-20--s11c-7s-survey);
   - G8's findings in tests (121): tests and fixtures in the wrong package or file, test modules used as fixture libraries, and copied test helpers.
   - Rejected: every name with the test moves only, the copied helpers later; names and homes only in the packages S4.x builds on.
2. **The nets sprint runs first,** then the names. Its package A re-runs the committed plant batches at HEAD every night and reports a stale one, and the plant batches name tests (for example `TestBreakitActivateRacesRemove` in [E1-C3.json](s1-1c-7-plants/E1-C3.json)), so it catches a plant that a rename breaks.
   - Rejected: the names first.
3. **The rest of the debt stays where [the MVP-first re-plan](#owner-decisions-2026-11-22--the-mvp-first-re-plan) put it, less the names:**
   - after S4.2: the size limits (known issue S1.1c-5-3, before its 13 TEMP exclusions expire on 2027-02-11), the survey's other findings in the pattern engine's packages, and known issues S1.1c-7-2 and S1.1c-7-3;
   - before S12: comments, dead code, duplication in production code and the rest.

   The re-plan's slice "before S6.1, the public names" goes: the public names are in decision 1.
   - Rejected: changing that placement.
4. **End-to-end scenarios live in a test-only package of their own,** which imports only the public packages (`cep`, `io/...`), enforced by `archcheck`. Each package's coverage floor still comes from its own unit tests, as today (the `unit` row passes no `-coverpkg`); a package that drops below it when its scenarios move out gets the unit tests it was missing. ADR-0001 is amended for the new package; its text is written in the names sprint's design.
   - Rejected: the same package with the scenarios' coverage counted toward the packages they run through; scenarios left in their package in named files.

Then [the plan check](s1-1c-recut-plan-check.md) v1, its blind reviews ([architecture](../reviews/s1-1c-recut-plan-check-architecture.md), [QA](../reviews/s1-1c-recut-plan-check-qa.md); no blocker, every finding dispositioned in its §5) and v2. Five more answers at its G0, all as recommended.

5. **New sprint ids; the old ones struck, never reused.** S1.1c-11 the nightly nets; S1.1c-12 the production names; S1.1c-13 the tests' level, home and name; then S4.1 and S4.2; S1.1c-14 after S4.2; S1.1c-15 before S12. ~~S1.1c-8~~, ~~S1.1c-9~~ and ~~S1.1c-10~~ stay struck in the plan with pointers, so S1.1c-7's record, its ledger and the decisions that name them keep their meaning. A later split strikes the row and takes the next free numbers, with a pointer.
   - **The forwards:** known issues S1.1c-5-3, S1.1c-7-2 and S1.1c-7-3 move to S1.1c-14, and the parts' bound (`LAST_PART`) becomes S1.1c-14. The 13 TEMP size exclusions keep their expiry, 2027-02-11.
   - Rejected: renumbering in order, reusing S1.1c-8 to -10; keeping the old ids with new ones out of numeric order.
6. **The marker rule is fixed, red first, with a record guard, and the `S1.1c` umbrella closes in the same commit.** The marker matches at the first open row, or on the closed row printed just before it while the first open row has no sprint record yet. A forgotten bump stays red at T2 from the next sprint's record on, as [2026-11-10's decision 8](#owner-decisions-2026-11-10--s11cs-scope-before-its-plan-check) wants; G0 opens the record in the marker commit or after it. The umbrella's two unbuilt nets, `todocheck`'s basic form and the build-tag law, go to the backlog, still built with their first subject.
   - Rejected: the rule without the record guard (a forgotten bump caught only at the close-out); re-opening and closing the umbrella by hand.
7. **The production names first (S1.1c-12), then the tests (S1.1c-13),** so each test is named once, after the final production names. This replaces the "tests first" of decision 1's option text.
   - Rejected: the tests first.
8. **The S1.1 rules hold for every S1.1c row wherever it sits:** up to six agents at once, and one pull request per wave of at most 100 commits, S1.1c-14 and S1.1c-15 included. S4.x and the later sprints run under ground rules 17 and 19 as written.
   - Rejected: ending them when S1.1c-13 closes.
9. **The re-cut lands as its own small pull request now,** after its T2, T4 and counter-proof runs; the marker stays S1.1c-7 until S1.1c-11's G0.
   - Rejected: inside S1.1c-11's G0 commit.

### Owner decisions, 2026-11-27 — S1.1c-11's plan check

After [the plan check](s1-1c-11-plan-check.md) v1 and its blind reviews ([architecture](../reviews/s1-1c-11-plan-check-architecture.md), [QA](../reviews/s1-1c-11-plan-check-qa.md); one blocker shared by both, a net judged caught with no control run; every finding dispositioned in v2's §10). Before the questions, the owner confirmed the order (the nets first, then the names) and asked for the low-hanging fruits first. Six answers, all as recommended.

1. **The lighter routine, with one design note and blind reviews:** the design note on the nets runner reviewed blind before code, and a blind architecture and QA review of each pull request's combined build; no semantics panel, no separate break-it.
   - Rejected: the full loop.
2. **The nets are a maintained live set, `gate/nets.json`,** not the committed batches re-run in place. This changes the letter of [2026-11-22's package A](#owner-decisions-2026-11-22--ci-coverage), annotated there.
   - Each of the 413 committed plants and the four standalone diffs becomes a net or is retired with a reason; a net records its polarity (`caught`, or `passes` for a tolerance plant) and its subtest.
   - Each test runs once without its plant before its nets are judged; a net counts as caught only after that control is green.
   - A fast T2 check, with no builds, reds the pull request that leaves a net stale; that pull request re-anchors the net or retires it with a reason. Rename pull requests also run the whole nets row before merge.
   - Every committed plant is a net or a retirement (a T2 check), and each later sprint's plants join at its close.
   - Rejected: a per-plant runner over the committed batches in place; each batch pinned to its recorded commit and mapped to HEAD through the ledger.
3. **The macOS test job is the test job's rows at the nightly tier, run on a macOS runner;** the generator keys its runners by tier and job. No duplicated rows. *(Annotated 2026-12-03: the gate's Python tests left the test job for three jobs of their own, `pytests`, `pytests-runner` and `pytests-bench`, and each also runs on macOS at night; see [the gate's wall time](#owner-decisions-2026-12-03--the-gates-wall-time).)*
   - Rejected: nine duplicated `*-macos` rows.
4. **PR CI accepts the small growth:** the T2 anchor check and the new proof drivers, each measured, with no CPU hogs in the proofs world; nothing moves out of PR CI.
   - Rejected: also moving `determinism-macos` to the nightly.
5. **The nets row gets a bounded exception** to testing.md rule 2 ([2026-11-12](#owner-decisions-2026-11-12--s11c-2s-close-out)): one worktree, one control run per distinct test, per-net timeouts measured on the CI runner, a loop that stops cleanly when its time budget runs out; it runs nightly and on rename pull requests only.
   - Rejected: sharding the nets into many rows, each with a pinned process count.
6. **Burn-in: three consecutive green dispatched nightlies before each of the sprint's two pull requests merges,** each run's id and job times in the record.
   - Rejected: one.

Then, at G0 (the owner, the same day, three answers, all as recommended): main's CI on 9b62eedf is green (the owner's report).
7. **Lane C starts now, beside the design note:** it barely depends on the note, and its row budgets are measured inside the lane; lane M and wave 2 wait for the note's blind review.
   - Rejected: the design note first.
8. **`s1-1c-11/integration` is pushed as it grows,** without force, after each verified step; no pull request until a wave is done. The dispatched nightlies of the burn-in run on it.
   - Rejected: asking before each push.

### Owner decisions, 2026-11-28 — S1.1c-11's design (G1)

The design note ([s1-1c-11-design.md](s1-1c-11-design.md)) was written by a fresh agent and reviewed blind ([architecture](../reviews/s1-1c-11-design-architecture.md), [QA](../reviews/s1-1c-11-design-qa.md)). Both reviews found one blocker: the control ran with its first net's timeout, so a clean run could time out and leave its nets unjudged every night. Every finding is folded into the note's v2. That same day the owner cut every agent's time box to 10 minutes. Three answers, all as recommended.

1. **The seven committed plants that target the removed `waiting` flag are retired** (starve-2 ×5, starve-4 ×2), with the reason "their target, the waiting flag, was removed in 86aea25".
   - Rejected: writing new plants for the same tests.
2. **One pure rule is shared by the nightly and the PR check:** `changes_from(spec, read)` is extracted inside `gate/bench/mutate.py`; the nightly reads files at HEAD, the T2 `nets-anchors` row reads the working tree, so the two cannot disagree.
   - Rejected: making `_occurrences` public and re-implementing the rest; calling `changes_of` from the PR check (about 19 s, and an uncommitted edit read as a refusal).
3. **The 117 controls are listed under `retired`,** each with the reason "a control: folded into the judge", which keeps [S1.1c-11's plan check](#owner-decisions-2026-11-27--s11c-11s-plan-check), decision 2, to the letter: every committed plant is a net or a retirement, and the inflow check is uniform.
   - Rejected: leaving the controls out by rule, with decision 2 annotated.

### Owner decisions, 2026-11-28 — S1.1c-11's PR 1 review

W1 (lanes C and M, the aging-history fix and the playback budget) passed three consecutive dispatched nightlies; its combined build was reviewed blind ([architecture](../reviews/s1-1c-11-pr1-architecture.md), [QA](../reviews/s1-1c-11-pr1-qa.md); no blocker). Three answers, all as recommended.

1. **A floor pin and more margin:** a T2 test that each new row's go timeout is at least three times its slowest recorded CI run (a table of measured seconds beside the budget pins, from the burn-in runs), and `race-stress-playback` raised to `--timeout=55m`, `timeout_s` 3480 (3.4 × its slowest run, 976.4 s).
   - Rejected: the floor pin alone at 49m (3.01×); neither, checking budgets by hand at each burn-in.
2. **`pytests`' `timeout_s` 900 → 1200,** three times its slowest macOS nightly run (400.4 s); the PR watchdog loosens with it (a cap, not a time).
   - Rejected: a nightly-only budget per row; accepting 2.25×.
3. **Every finding in W1's own work is fixed before PR 1 opens,** each red first: the package-exists check for every nightly row (WA-1), the record's missing burn-in columns (WQ-1), the `-cpu 4` pass shown green in the cpu driver (WQ-4), the CPU-count precondition (WQ-5), one package per race-stress row (WA-4, WQ-6), the cpu pin's wording (WA-3), the design's test names mapped (WQ-8), the `--timeout` reaching go (WQ-7), and the needs-history set derived from the code (WA-5).
   - Rejected: the should-fix items only, the later ones to the backlog.

Then, after the fix round (green on T2, the T4 lint job and the proofs job), two more answers, both as recommended.
4. **One confirming nightly on the final head, then PR 1** (the fix round had widened two timeouts and changed `nightly.yml`'s caps since the burn-in).
   - Rejected: opening PR 1 at once; three more consecutive nightlies.
5. **`pytests`' watchdog to 1320 s, pinned:** the confirming nightly (run 46124883543, green) ran `pytests` on macOS in 418.6 s, a new slowest, so 1200 s was 2.87×; 1320 s is 3.15×, and a T2 pin holds the watchdog at three times the slowest recorded macOS run.
   - Rejected: opening PR 1 with 1200 s.

### Owner decisions, 2026-11-29 — S1.1c-11's PR 2 review

W2 (lanes A and L: the nets, the timing list, the `load`, `stress`, `nets-anchors` and `nets` rows) was reviewed blind at e501a248 ([architecture](../reviews/s1-1c-11-pr2-architecture.md): no blocker, 6 should-fix, 6 later; [QA](../reviews/s1-1c-11-pr2-qa.md): no blocker, 2 should-fix, 3 later); burn-in nightly 1 (run 46222786584) green on the same head. Three answers.

1. **Every finding is fixed now, all 17, each red first** (≠ R): W2A-1 to -12 and W2Q-1 to -5, the three laters the recommendation would have rejected included — W2A-8 (the anchor check's test declaration matched beyond `(\w+ \*testing\.T)`), W2A-11 (the nightly rows' sharing of a machine outside CI), W2A-12 (one hung timing entry spending the whole load wall).
   - Recommended: the should-fix and six cheap laters fixed, W2A-8, -11 and -12 rejected with reasons. Rejected: the should-fix only, the laters to S1.1c-15.
2. **The overflow tests' three neighbours are the recording queue's family** (W2Q-1): `TestCloseStopsAnIdleRecorderItGaveUpOn`, `TestRecorderQueueFullEndsTheRecording` and `TestARecordingThatFallsBehindStops`, count 10 each, beside the two named overflow tests.
   - Rejected: keeping the two named tests and recording why.
3. **Design D7 stands:** a list row (`nets`, `nets-anchors`, `load`, `stress`) prints `GATE_COVERED 1` for the one list it judged, `0` for an empty list, as `lawdelta` does; its summary line keeps the real counts.
   - Rejected: an `expected_scope` kind that counts a JSON list's entries (a gate format change).

### Owner decisions, 2026-11-29 — S1.1c-11's close-out

After PR #63's and PR #64's merges (rebase, `main` a0ea1afa and 24b97361; `main`'s CI green on both merge commits and main's first scheduled nightly green, the owner reported). Four answers.

1. **The close-out goes up as its own docs PR** (`s1-1c-11/close-out`), as for the sprints before (as recommended).
   - Rejected: holding it while the owner reads the record first.
2. **Every gate row's proof driver carries a green case beside its red ones** (from the retro): a driver of red cases only passes for a row that can never pass. At S1.1c-11 four list rows reached the branch unable to pass a clean run (design D7), and no driver noticed (sprint model §10).
3. **A test asserts only on resources it owns** (from the retro): its own temporary directory or path, never the machine's shared one. At S1.1c-11 a SIGTERM test diffed the system temp dir and failed T2 on a `test_mutate` worktree made beside it (sprint model §10).
4. **An integration branch is pushed for a burn-in or a pull request only after T3 exits 0** (from the retro), as DEVELOPMENT.md's tier table already says. At S1.1c-11 T3 first ran at G5, on `main` (sprint model §10). *(Changed 2026-12-04: the branch is pushed from its start, every commit that passed its hook; T3's checks run in the PR's CI — [owner, 2026-12-04](#owner-decisions-2026-12-04--pushing-commits-and-pull-requests).)*

### Owner decisions, 2026-11-29 — S1.1c-12's plan check

After [the plan check](s1-1c-12-plan-check.md) v1 and its blind reviews ([architecture](../reviews/s1-1c-12-plan-check-architecture.md), [QA](../reviews/s1-1c-12-plan-check-qa.md); one blocker shared by both — the proof compared only Go and Python syntax, so a rename commit could change a law, net or golden file unexamined — and QA's other, a renamed method linked across the module's edge and Python's dataclass fields and printed class names; every finding dispositioned in v2's §10). Seven answers, all as recommended.

1. **The full loop without the semantics panel:** the design step is the naming guide, the rename table and the rename-proof design note, each reviewed blind; the break-it aims at the proof on PR 1's combined build, before any rename, and at the renames at step 7.
   - Rejected: the full loop with the panel; the lighter routine.
2. **A naming guide first** ([the re-cut's §3](s1-1c-recut-plan-check.md#3-binding-input-to-s11c-11s-s11c-12s-and-s11c-13s-plan-checks), item 3): one page, `docs/development/naming.md`; the table applies it, the reviewers check every new name against it, and the owner approves it at G1.
   - Rejected: no guide.
3. **A type-resolved rename proof that examines every changed file:** Go names resolved by the standard library's type checker (`go list -export -deps -test` and the gc importer; no new dependency), as a second mode of `tools/astequal`; a Python proof, `gate/bench/renamecheck.py`, that resolves module names through their imports and refuses what it cannot tell apart; law, nets and golden files compared line by line under the rename map; a scan for old names left in any tracked file; equal top-level test lists (`gate/bench/testlist.py`); T2; the nets row before each rename PR merges. This replaces [Appendix A](s1-1c-7-plan-check.md#appendix-a--binding-input-to-s11c-8s-plan-check-the-names-sprint)'s syntactic map; its refusals and counter-examples are kept, and the plan check's §1 lists each departure.
   - Rejected: a spelling map over `astequal`, with type resolution only on a shown gap (the plan check's §0 shows it); type resolution through `x/tools/go/packages` (it widens an approval given for the `apidiff` row only).
4. **Every finding gets a disposition; the sprint makes renames, splits, file, module and package renames, and unexports** (an exportedness change the map flags, proven by the same tool). The parts that are not renames go to S1.1c-15 with their ids — G6-7's removal, G6-10's `String()`, G6-12, G6-15, G5-64's alias, and the merges, signature changes, comments and behaviour fixes inside the 26 mixed findings; G6-31 goes to S1.1c-13, where its cross-package test moves.
   - Rejected: renames only; everything the findings propose.
5. **Each rename commit re-anchors its own nets,** so every commit is green: in the parallel wave each lane edits only the `gate/nets.json` entries every path of whose mutation lies in its packages (an entry spanning two lanes goes to the serial wave), and the proof holds every re-anchor to the rename's substitution. A narrow exception to [ground rule 17](../ground-rules.md)'s one owner per file, for this file in this sprint.
   - Rejected: the coordinator re-anchoring after each lane (red commits in between); one rename lane at a time.
6. **The public names are answered at G1, as one list,** with the guide: the 41 G6 findings and every other row whose rename changes `api/exports.golden`, each with its new name, the call site before and after, a recommendation (rename, keep or forward) and the projected golden diff; G6-38 (`io/` → `cepio/`) flagged as the one that moves an import path for every embedder.
   - Rejected: answering now, from the survey's proposals (15 weak, 2 colliding).
7. **The card is approved and G0 starts;** `s1-1c-12/integration` is pushed after each verified step, and for a pull request only after T3 exits 0. Main's CI is green on #64's merge 24b97361 (the owner's report, 2026-11-29); on #65's docs-only merge 798a92f5 the owner reports.

### Owner decisions, 2026-11-29 — S1.1c-12's design (G1)

W0's three documents — the naming guide, [the rename table](s1-1c-12-renames.md) (with its sidecar `s1-1c-12-renames.json`) and [the rename-proof design note](s1-1c-12-design.md) — after blind architecture and QA reviews ([architecture](../reviews/s1-1c-12-design-architecture.md): 5 blockers, 14 should-fix, 4 later; [QA](../reviews/s1-1c-12-design-qa.md): 6 blockers, 8 should-fix, 2 later) and two narrow blind re-checks of the note's fixes ([v2](../reviews/s1-1c-12-design-recheck.md): 6 new blockers; [v3](../reviews/s1-1c-12-design-recheck-v3.md): 2 new blockers), each run as code where it could be. Every finding is dispositioned in the note's opening tables (v2 to v4). Nine answers, all as recommended.

1. **The Python rename proof is strict, with no carve-outs** (asked during W0, after the v2 re-check found four bypasses, each in a carve-out): no Python exception class is renamed this sprint; an attribute whose spelling another class or object shares is not renamed; an attribute rename is refused where any lookup by a computed name (`getattr`, `setattr`, `hasattr`, `delattr`, `mock.patch.object`, `patch.multiple`, `operator.attrgetter`, `methodcaller`) can reach its class or hierarchy, under the old or the new spelling; a module's top-level name is not renamed when such a lookup is done on the module; lambda parameters are not renamed. The cost, the parts left unrenamed, is forwarded with reasons (decision 9).
   - Rejected: patching each carve-out's holes as reviews find them; Python renames proven by the tests alone.
2. **The naming guide is approved**: [docs/development/naming.md](../development/naming.md), ten rules, rule 1 judging where rules meet.
   - Rejected: none offered.
3. **Two rules of the plan check's decision 3 are narrowed** (departures, the plan check's §1 annotated): the refusal of "a new name already spelled in the test binary" is applied by scope (the same or an enclosing scope, the same type's fields and methods, predeclared names), which still refuses the real clashes found (`skipSpace`, `typeFault`, `toks`); the leftover scan searches by object (qualified and receiver forms repo-wide; bare spellings in strings and identifiers of the files that reference the object, the nets and proof drivers that touch its package, and the row's couplings; never comments), because a bare spelling scan finds `name` on 6,328 lines.
   - Rejected: the letter, package-wide and repo-wide by spelling.
4. **Formatting inside `_test.go` files never blocks a Go rename**: a field name that reaches only test output changes no product behaviour, and a test that compares such text turns red at T2. The strict json rule (the note's §2.11) applies to production units only.
   - Rejected: exempting only direct arguments of the testing failure methods.
5. **A kept string is refused in any module that performs a lookup by a computed name** (the literal reading of decision 1).
   - Rejected: refusing only where the lookup could reach the renamed name.
6. **The public names are approved as recommended** ([the rename table](s1-1c-12-renames.md), its public section): among them `Info` → `BuildInfo` with `BuildInfo()` → `ReadBuildInfo()`, `AppHandle` → `App`, `InputHandler` → `StreamInput`, `RecordingStats.Err` → `FailReason`, `StopReport.DrainedPending` → `UnfiredTimers`, `ErrInactive` → `ErrNotStarted`, `ErrConnectorNotBuilt` → `ErrConnectorUnsupported`, `inmemory.Sink.Drain` → `Received`, `cepio`'s type and mode constants prefixed (`TypeString`, `ModeAppend`, …), `cepio.Writer` → `RecordingWriter`, and the internal exported names; the 71 grammar types of `internal/parser` stay exported; `Table.Load`'s removal, `DecodeReason.String()`, `Value`'s one-letter fields and the built-ins registry go to S1.1c-15, `NewIngest` to S1.1c-13.
   - Rejected: one question per name.
7. **`io/` moves to `cepio/` now** (G6-38, in W3): the package keeps its name `cepio`, so ADR-0001's reason (no clash with the standard library's `io`) still holds; ADR-0001 and ADR-0008 are annotated.
   - Rejected: keeping `io/` and its alias.
8. **The message changes of G6-6 and G6-23 ("not built yet" → "not supported by this release") go to S1.1c-15**, each as its own test-first commit; the renames happen here.
   - Rejected: changing the messages in this sprint.
9. **Everything found beside the survey, and every part the strict rules refuse, goes to S1.1c-15 with its reason**: the unused `errNotBuilt` in `cep.go` (its text carries a sprint id); `runtime.RecordingStats.Err`; `gate/differential/shapes.py`'s `operand` beside the renamed Go twin; the json-refused fields `Lists.Tests` (G5-178) and `Entry.Later` (G6-37); and the Python parts of decision 1.
   - Rejected: pulling them into this sprint.

### Owner decisions, 2026-11-30 — during S1.1c-12's W1

Three answers while W1 builds the proof tools, all as recommended.

1. **`test_load`'s hung-entry test is fixed in this sprint**, as one test-first commit: it keeps the proof that the entry's 2 s cap is the one passed (`-timeout 2s`, go's own panic first, the next entry still run) and drops its 8 s wall bound, which measures the machine (testing.md rule 2). An S1.1c-12 T2 run on a loaded machine took 10.8 s; alone the test passes at 3.1 s.
   - Rejected: forwarding it to S1.1c-15 and running T2 only on a quiet machine meanwhile.
2. **The token rule compares spacing exactly inside a format directive** (a `%`-directive or a `{…}` field): the design note's DA-9 rule ignored spacing everywhere between identifier runs, so `"%d"` → `"% d"` (the space flag, which changes printed output) passed as a rename. Outside directives DA-9 stands. The rule only refuses more. *(Changed 2026-12-01, "S1.1c-12's break-it fixes" 3: outside directives spacing may change in amount, never in presence.)*
   - Rejected: the note's text as approved.
3. **One naming pass over W1's new code before the proof's break-it**: every new name in the proof tools is checked against [the naming guide](../development/naming.md) and renamed where it breaks a rule; these are new names, so no rename-table row.
   - Rejected: renaming as each job lands; leaving them to the PR 1 review.

### Owner decisions, 2026-12-01 — S1.1c-12's PR 1 size

1. **PR 1 gets under 100 commits by squashing fix-ups:** before the PR, each follow-up or fix commit is folded into the feature commit it completes, on the local unpushed W1 commits only; the five G5 rename commits stay as they are (each map names its commit's subject); every commit stays green and the history linear. (PR 1 counted 117 commits from main: 6 from G0/G1 and 111 from W1.)
   - Rejected: splitting PR 1 in two; squash-merging on GitHub.

### Owner decisions, 2026-12-01 — S1.1c-12's break-it fixes

Three answers during the fix round of the rename proof's break-it (12 escapes, each a blocker), all as recommended. The changes of answers 1 and 3 were built before they were asked; answer 1's was kept off until the answer.

1. **A Markdown file that code or the gate reads is data in a rename commit** (design note §2.9 listed every `.md` for the reviewers): a changed `.md` whose repo path a Go string, a Python string (not a docstring) or a JSON value holds is compared under rule T. Docs-only commits stay as they are, because they claim no rename.
   - Rejected: refusing those files in docs-only commits too (it blocks this file's and the sprint plan's normal updates); §2.9 as approved.
2. **The Python proof also compares modules that use a renamed name without importing the module that declares it**: for a member, every module spelling its old name as an attribute or a call keyword; for a parameter, as a call keyword only (what that adds is measured first).
   - Rejected: members only; every spelling of any kind (about 1,005 extra compares, about 853 of them unresolved).
3. **Five tightenings of the approved design**: an edit renames something, and spacing is not added or removed between words (this changes DA-9 outside directives, and with it 2026-11-30's answer 2); a literal or law-file edit changes an old name only where the leftover scan would flag it, and never a struct tag; no test is renamed; a `text` file is rewritten by the named test from its before bytes; in Python, directive comments, docstrings a module reads, printed names and run-time objects are checked. Each only refuses more; some W2 and W3 rows may need more listed edits or `scan` entries.
   - Rejected: deciding at the PR 1 review; discussing one or more first.

### Owner decisions, 2026-12-01 — S1.1c-12's W1, the second batch

Six answers on the rest of the fix round and on PR 1; the first is not the one recommended (stop before the push), the others are as recommended.

1. **PR 1 may be pushed and opened without another question, under conditions:** the reviews end with no open blocker, and T2 and T4 are green. It is never merged by anyone but the owner.
   - Rejected: stopping before the push; stopping before the reviews.
2. **The Python proof refuses a renamed parameter whose function can escape as a value in one of three shapes** — a decorated function, a bound method used as a value, a class used as a value. This replaces "as a call keyword only" in "S1.1c-12's break-it fixes" 2: the measurement showed that comparing more modules cannot tell which function a callback is. The 19 planned parameter rows are measured first; a refused row is reported, never dropped.
   - Rejected: rewriting every unresolved call's keyword; leaving it.
3. **A member rename is refused while the tree holds a run-time form the proof does not read** (`dataclasses.make_dataclass`, `types.new_class`, a call of a repo `Enum` subclass that makes members, and the like), whatever names it builds.
   - Rejected: judging each form exactly; forwarding them to S1.1c-15.
4. **The sidecar's mechanical mistakes are corrected**: only `index`, `line`, a kept string's `text`, and `scan`; never a name, a disposition or a wave. Every changed row is listed in the record; an entry the code does not settle stays as it is and is listed.
   - Rejected: leaving it to each W2 and W3 lane; showing the diff first.
5. **The PR 1 review's blockers and should-fix findings are fixed, each with a test that failed first**; a later finding goes to S1.1c-15 with its reason; a finding that needs a design change or an owner's decision stays open and is listed.
   - Rejected: fixing polish too; blockers only.
6. **Nine `kept` entries are added**: four in G5-109, G5-127 and G5-148 (the line holds the listed string twice) and five in G5-38 (the word `main` in `gate/law.json`). G6-38's four unlisted leftovers decide what `archcheck` checks and wait for W3 and the owner.
   - Rejected: adding none; deciding G6-38's four as well.

### Owner decisions, 2026-12-01 — S1.1c-12's W1, the third batch

1. **W1 ends by closing everything:** every escape found or probed in the rename proofs is fixed before PR 1, in shapes the repo does not hold today too. Not as recommended (a cap: fix only what a planned row can hit, the rest as one list for consent).
   - Rejected: the cap; no new fixes.
2. **The Python proof refuses a renamed class or function that is used as a value** (rather than only called), in test files too, as recommended. It refuses three planned rows, G5-28, G5-43 and G5-46; per row the owner decides between reworking the test use in W2 and forwarding to S1.1c-15.
   - Rejected: leaving it with consent; not counting test files.
3. **The sidecar's `gate/nets.json` entries are fixed, and a guard is added**, as recommended (the question was asked again, ordered by technical debt): the 77 entries the code settles are converted, the 29 that keep nothing are removed (27, and G5-126's two), and a test, red first, loads every row through the proof's loader. A row that still does not load is listed.
   - Rejected: no guard; keying a kept string by its content instead of a line; leaving it to the W2 lanes.

### Owner decisions, 2026-12-01 — S1.1c-12's W1, the fourth batch

Two answers after measuring them, both as recommended.

1. **The Python proof refuses a renamed function or class while any untyped `x.<old>` exists in the tracked Python code** (gap P2 of the Python audit: `m = work` then `m.run_row()` left on the old name proved equal). Measured: 15 more of the 80 planned Python rows are refused, many because an unrelated object shares the spelling; each is reworked in W2 or forwarded, the owner's call per row. Planned row G5-33 has the shape today (`self.sort.unmeasured`).
   - Rejected: full accept-only (strings, docstrings and lookup facilities too: about 48–56 more rows); only in modules that refer to the object (4 rows; misses a module passed as a parameter); keep listing shapes.
2. **Design note §2.8's kept-string rule for `mock.patch.object` and computed lookups (NR-3) is the Python proof's alone:** a Python lookup cannot name a Go object, and the Go audit could not make a wrong Go rename pass through it. The note is annotated; the Go proof gets no such rule.
   - Rejected: building it in the Go proof too.

### Owner decisions, 2026-12-01 — S1.1c-12's W1, the fifth batch

Three answers after measuring them, all as recommended.

1. **The Go proof's reflect-name rule stays strict** (gap G4 of the Go audit): a renamed type, field or method is refused while any string in the tests of a package that reads names through `reflect` spells its old name. Measured with the proof's own code it refuses 13 planned Go rows (G5-102, G5-120, G5-125, G5-127, G5-132, G5-135, G5-138, G5-139, G5-145, G5-151, G6-4, G6-8, G6-29); per row in W2 the owner chooses between reworking the test's strings first and forwarding the row.
   - Rejected: narrowing it to the reading function and the helpers it calls; to the reading function only.
2. **The Python proof's own tests stop using real module and object names as sample data**: their samples become invented names, in W1, before the proof is frozen, so no sidecar entry is needed for them (88 hits in G5-11, G5-28 and G5-82).
   - Rejected: listing the 88 hits as kept in the sidecar.
3. **G5-69 gains one literals entry** in the sidecar: the child-process source string at `gate/runner/tests/test_parity_stop.py:32` names `gate.runner.main:Deps`, and the child would fail after the rename.
   - Rejected: leaving it to the W2 lane.

### Owner decisions, 2026-12-01 — S1.1c-12's PR 1 review

Four answers on the blind PR 1 reviews' findings that needed the owner ([architecture](../reviews/s1-1c-12-pr1-architecture.md) WA-2, WA-3, WA-4, WA-7); three as recommended, one not.

1. **A moved Go file's stem is a needle in both proofs, with no exceptions** (WA-2): a string that holds a moved `.go` file's base name without its extension as a whole token is a leftover unless kept, so a path built from the stem (`"router_in" + ".go"`) cannot go stale unseen. Measured on the planned rows: G5-149's three stems have no hit; G6-30's stem `sync` has five (the standard-library package's name in test import lists), kept in W3.
   - Rejected: skipping a stem that is also a package name; forwarding to S1.1c-15 with a hand-run grep per move.
   - *(Annotated 2026-12-01, the coordinator: built in the Go proof only — a Python map never moves a Go file: its loader reads any map moving a `.go` file as a Go map and refuses it, so the Python proof never judges such a move. A Go import spec's path names a package, never a file, so it is no stem hit; G6-30's five hits were measured without import specs.)*
   - *(Corrected the same night, the owner re-asked on the real count: G6-30's stem `sync` has 60 hits, not five (the first count missed strings like `"sync/atomic"`; 19 are only `"sync/…"` package paths, 41 hold a whole `"sync"`), all the standard-library package, never the file. The owner keeps the rule strict: G6-30 lists the 60 as kept in W3. Rejected: skipping a stem followed by `/` (41 kept); skipping standard-library package names (no kept entries, a computed `"sync" + ".go"` unseen).)*
2. **The Python proof's import cycles are refactored now, in W1** (WA-3), before the proof files freeze: the shared core moves into one leaf module the rule modules import, and the two pairs that import each other are layered. The refactored build is broken again before PR 1.
   - Rejected (the coordinator's recommendation): forwarding the refactor to S1.1c-15 and keeping the build the break-its proved.
3. **Three names in W1's own proof code are renamed in W1** (WA-4), each by a rename commit with its map, proven by the pinned build as G5-181..185 were: `exportedness` → `exportednessRefusal`, `editTarget` → `editTargetRefusal`, and the type-check uses of `checked` → `typeChecked` (the map key `checked` stays: it is a format). The rule-letter names (`compareRuleJ`, …) go to S1.1c-15.
   - Rejected: forwarding all of them to S1.1c-15.
   - *(Corrected by the owner the same night: `exportednessRefusal` is taken — it is the map-level check that calls `exportedness` per entry — so the per-entry function becomes `exportednessRefusalFor`; and all six type-check names are renamed, not three: `checkedSide` → `typeCheckedSide`, `checkedUnit` → `typeCheckedUnit`, the local and the `unitImporter` field `checked` → `typeChecked`, `beforeChecked`/`afterChecked` → `beforeTypeChecked`/`afterTypeChecked`.)*
   - *(Narrowed by the owner the same night: the field `unitImporter.checked` keeps its name and is forwarded to S1.1c-15 — the Go proof's §2.11 fmt row refuses its rename, falsely: a non-empty interface is read as holding every implementing type the module references, so `tools/archcheck`'s `fmt.Sprintf(format, args...)` reaches `astequal.unitImporter` through `go/ast.Node` … `go/types.Importer`, though no program links both. Measured over every W2/W3 Go entry, a program-aware reach (a type only where some program links it with the printing unit) frees this one entry and none of the 92 the row refuses; the fix (seven tests, fallbacks for plugins, build tags and the second module) goes to S1.1c-15 with it. G5-192 renames the other five names.)*
4. **The untyped-attribute rule checks the new spelling too** (WA-7): a renamed module-level function or class is refused while an attribute of its old *or new* name has a receiver the proof cannot type; its cost on the planned rows is measured and each newly refused row reported.
   - Rejected: the old spelling only (the fourth batch's text, which this extends).
5. **A moved file's name in a pattern or a fragment is a leftover** (the re-break of the refactored build, escape RB3-G P2: moving `router_out.go` changed what a test's `filepath.Glob("*_out.go")` returns, and the proof passed it): a string holding a glob pattern is matched against each moved file's old and new names — a file entering or leaving its match is a leftover — and a name fragment at a word boundary (`"_out.go"`, `"router_"`) that the old name has and the new lacks is a leftover, unless kept. Listings that use no string (`os.ReadDir`, `filepath.WalkDir`) are named a known limit in the design note. Measured: no string in today's tree is affected by the four planned Go moves.
   - Rejected: glob patterns only (fragments a known limit); a known limit only.
   - *(Annotated, the coordinator: the escape was found in the Go proof; the Python proof's `.py` file moves have the same class, so the rule is built in both, under [the third batch](#owner-decisions-2026-12-01--s11c-12s-w1-the-third-batch)'s "close every escape found or probed".)*
6. **A pattern or listing built at run time is a known limit** (the targeted re-check RC-1, escape E1: `filepath.Glob("*_" + kind + ".go")` changed after moving `router_in.go` and the proof passed it — no single string piece matches; the planted test failed, so the gate's tests caught it). The design note names run-time-built patterns, fragments and listings beside the string-less listings; the backstop is the gate's tests, run before and after every rename PR. Measured: the two directory listings in the planned file moves' package (`internal/runtime`) read file contents, not names.
   - Rejected: stem pieces as fragments (`"in"`, `"out"`: about 185 kept entries for G5-149); refusing a file move while its package lists its own directory or builds a pattern at run time (refuses G5-149 and G6-30 today).

### Owner decisions, 2026-12-02 — S1.1c-12's W2

Six answers before W2 starts, all as recommended.

1. **One rename commit per package** (or Python module), not per package × kind: measured, W2's 173 rows make 68 package commits, against 102 by package × kind (over PR 2's 100-commit cap). Each commit is proven by its own map.
   - Rejected: package × kind with PR 2 split in two.
2. **Each W2 commit is proven by the pinned proof (exit 0), `testlist.py` (exit 0) and its package's own tests; T2 runs on each lane's batch head on a quiet machine, then T2, T3 and T4 on W2's combined head** (the plan check §7 asked T2 after every commit: 68 serial runs while six lanes wait; the proof already holds each commit to a pure rename).
   - Rejected: T2 after every commit.
3. **PR 1's merged branch `s1-1c-12/integration` is deleted** (local and remote; nothing in it missing from main); W2 works on `s1-1c-12/w2` from main.
   - Rejected: keeping it until the sprint closes.
4. **The rename ledger is fixed in a small PR to main before W2** (measured: run from PR 2's base, the eight W1 rows had no map, their maps being added before that base; run from the sprint's start, check 6 found 61 W1 code commits): the maps the base already holds count with those the PR adds, each still held to the sidecar. PR 2 stays rename and docs commits only, as check 6 wants.
   - Rejected: the fix inside PR 2 with a tooling exception to check 6; teaching check 6 to skip commits before the previous wave's last map.
5. **A W2 row the proof refuses under a rule the owner kept strict is forwarded to S1.1c-15 by default** (measured earlier: about 18 Python rows under the untyped `x.old` rule, G5-28, G5-43 and G5-46 used as a value, 13 Go rows under the reflect-name rule; some are W3 rows): the lane renames the rest of its package, and the table forwards the refused row or part with the proof's refusal line as its reason, each listed in the record; the owner may pull any row back. A W2 commit is a pure rename, so no lane reworks code to make a row provable.
   - Rejected: asking the owner per row while the rows wait.
6. **A package of more than six W2 rows is split into rename commits of at most six rows** (`internal/runtime` 19, `internal/parser` 15, `internal/playback` 11, `tools/archcheck` 11, `internal/validate` 10, `gate.bench.escapes` 7): 69 rename commits in all, under PR 2's cap, so each lane job stays inside the agents' 10-minute box; each commit is still proven by its own map.
   - Rejected: one commit per package with a longer box for those six jobs.

### Owner decisions, 2026-12-02 — S1.1c-12's W2 review and fix round

Eleven answers on W2's findings, its blind reviews and main's red nightly: ten as recommended, the last the owner's own.

1. **Test failure messages that name a renamed function are renamed now, as literals** (G5-126's four `"diverge = %q …"` messages; G5-117 and G5-179 had already done so; the reviews' WQ3-1 and WA2-9).
   - Rejected: leaving every test message to S1.1c-13.
2. **A refused row's provable names land in W3 as a split row, its refused name forwarded as a part** (G5-39, G5-43, G5-20, G5-26; answer 5 says "the refused row or part"; WA2-2).
   - Rejected: confirming whole-row forwarding.
3. **The proof's three defects found in W2 are fixed test-first in one small PR before W3:** the Go proof cannot match a `kept` entry in a JSON file other than `gate/nets.json` (line-relative offsets against file offsets); nothing refuses a `kept` string that names a Go stack frame tests read; a refused mutant compare is reported as "the mutant does not parse", hiding its lines.
   - Rejected: fixing only the first two; forwarding all three to S1.1c-15.
4. **Rows whose old name is a common word are forwarded to S1.1c-15** (G5-68 `JSON`: 378 leftovers; G5-148 `ingest`: 325; G5-91 `install`: 42; G5-41 `restart`, also the grammar's rule name, unquoted in live law files).
   - Rejected: proving them now with hundreds of hand-listed kept and checked entries.
5. **G5-146 comes back in W2's fix round with its stack-frame string moved as a literal** (`"(*Runtime).requestQueued("`, which ldInWait matches against goroutine stacks: kept while the method was renamed, it would have silently weakened the lifecycle deadline tests).
   - Rejected: leaving it forwarded.
6. **G5-9 is forwarded to S1.1c-15** (`change_class` re-wraps a line that net G2-5's hunk anchors).
   - Rejected: a shorter name now.
7. **Main's red nightly (46740867390) stops the line, and its stress flake's cause is fixed in production too:** a TERM taken just before a blocking wait is slept through; `run_process`, `gorun.run` and the rows' `run_modules` now wait in 0.1 s slices (#68).
   - Rejected: a second PR for the production waits; forwarding them.
8. **Every test fixture that waited in `signal.pause()` for a Python handler is fixed in the same PR** (seven, by one shared wakeup-pipe wait).
   - Rejected: forwarding them to S1.1c-13.
9. **The fix PR is pushed and opened once its tests, the nightly stress row, T2 and T4 exit 0**, squashed to one test-plus-fix commit.
10. **Main's nightly is run by `workflow_dispatch` after the fix merges, and the owner reports it.**
   - Rejected: re-running the failed jobs before the fix.
11. **The re-proof of W2's rename commits where they sit runs on CI, one job per commit, from a temporary workflow on a throwaway branch that is deleted once it has run** (the owner's own answer: locally the 56 checks take about two hours, each compiling the tree again in fresh paths; `-trimpath` cannot reach the proofs, which set `GOFLAGS` empty on purpose).
   - Rejected: the full local run alone; re-proving only the commits judged able to change.

### Owner decisions, 2026-12-02 — the recorder's wait at a full queue

A stop-the-line fix (design: [s1-1c-12-design-recorder-wait.md](s1-1c-12-design-recorder-wait.md)). `TestRecorderGetsATurnAtOneCPU` failed under `-race` on an overloaded machine (local T4 on 2026-12-02; a spike measured 2 of 70 runs under a CPU hog, 0 of 1,274 idle). A trace showed why: at a full queue the router's two yields went to other goroutines while the recorder sat ready — Go does not choose who runs next, and the race build shuffles the run queue. Seven answers, all as recommended.

1. **At a full queue the router waits for the recorder to take a record, up to a deadline D** (option A). While it waits it is not runnable, so a ready recorder always runs first, whatever the scheduler picks. D2 of S3.2b-2's design changes from "never blocks, at most two yields per record" to "waits at most D at a full queue". A Recorder that keeps taking records, however slowly, now paces detection; one that takes none ends the recording after D, once.
   - Rejected: B (more yields: a lower failure rate, not a fix); C (a scheduled-since counter: still a count of scheduler chances; S1.1c-7's waiting flag failed 34–37 of 50 under load); D (keep two yields and narrow the test: removes the red, not the lost recordings).
2. **D = 100 ms.**
   - Rejected: 20 ms (a ready recorder starved by the OS can still miss it); 1 s (a stuck Recorder pauses all detection for a second).
3. **The deadline is read from an injected timer handle**, so both proofs are deterministic: with a clock that never moves the starvation test cannot fail; a Recorder held inside its call plus one clock advance ends the recording exactly once.
4. **The signal is the queue's own send:** the router parks on its send to the full queue; the recorder's next take moves the record into the freed slot and wakes it. No extra channel, no added work per record.
   - Rejected: a separate one-slot "took one" channel.
5. **Close during a wait ends the recording with today's queue-full text.**
   - Rejected: a new text for this case.
6. **The nets change as the design lists them** (`gate/nets.json`, a law path): 8 retired with the yields, 3 re-anchored, 4 new on the wait.
7. **A replay (`Sync`) given a Recorder waits like a live run** (no caller gives it one).
   - Rejected: refusing a Recorder in `NewSync`.

### Owner decisions, 2026-12-02 — the proof fixes before W3

Three answers while the proof fixes were built, all as recommended (the fixes themselves: the owner's answer 3 of [W2's review and fix round](#owner-decisions-2026-12-02--s11c-12s-w2-review-and-fix-round)).

1. **The kept-frame rule also refuses a closure frame of a renamed function or method, and every method frame of a renamed type** (`"(*T).m.func1("`; G5-145's `"(*recQ).run("` when `recQ` is renamed).
   - Rejected: the type rename only; forwarding both to S1.1c-15.
2. **It also refuses `created by <frame>`**, the stack's line for a goroutine's creator, which prints no `(`.
   - Rejected: leaving it to S1.1c-15.
3. **The proof-fix PR is pushed and opened once its commits pass locally; CI runs T4.**

### Owner decisions, 2026-12-02 — W3 starts; the plan kept

Two answers after a review of the code's quality the owner asked for (the coordinator's view: the engine's code is sound and well tested; the risks are comments that tell the project's history instead of the code, a toolset larger than the engine, and polish ahead of the pattern engine).

1. **The plan stands: W3 now, then S1.1c-13 whole, then S4.1** (the owner: "lets stick to the plan as of now. start W3").
   - Rejected: taking only S1.1c-13's test-placement parts (the public-API scenario package, the naming check) before S4.1 and its bulk renames after S4.2 (the coordinator's recommendation).
2. **Later, when the owner places them: a smaller toolset, and comments that describe the code itself, not dates, sprints or reviews** (the owner: "eventually I want to trim down on tooling and improve the code comments (so that it talks naturally about the code it self not about dates/time/sprints"). Both are in the [backlog](../product/backlog.md) with the measurements at main 99f282e5.

### Owner decisions, 2026-12-02 — W3's common-word names; comments in new code

Two answers, both as recommended.

1. **In W3, a name whose leftovers are the plain English word is forwarded to S1.1c-15, whatever their count; the rest of its row is renamed now** (W2's answer 4 applied to all of W3). X-1's first proof found them in prose such as "the deps row's proofs": `row` 137 leftovers, `names` 28, `engine` 11, `what` 7; so G5-1, G5-2 and G5-4 go forward whole and G5-5's `row` as a part. Every hand-written exemption is a place a real leftover could hide.
   - Rejected: forwarding only names with more than about 20 leftovers and hand-listing exemptions for the rest; hand-listing every exemption (about 190 for X-1 alone).
2. **New and rewritten comments describe the code itself from now on**: what it does and why, in plain words, with no dates and no sprint, review, lane or decision ids (those belong in commit messages, the records and this file). A code rule in [DEVELOPMENT.md](../development/DEVELOPMENT.md#code-rules) and a line in every agent brief. The older comments wait for the [backlog](../product/backlog.md) item. A rename that only respells a name inside an old comment leaves the rest of that comment as it is.
   - Rejected: waiting for the backlog item.

### Owner decisions, 2026-12-02 — W3's proof bug

Three answers while W3 ran: the first two the owner's own words, the third as recommended.

1. **W3 runs in parallel lanes** (the owner: "can you go parallel?"), not as the plan check's one serial lane X: six lane worktrees, each commit made on its lane and cherry-picked onto `s1-1c-12/w3` in order, rows that depend on each other kept in one lane. The proof checks every commit where it sits.
2. **The proofs and the tests run on CI, in discardable jobs** (the owner: "offload testing and proof etc to CI (with discardable CI jobs)"): the lanes rename, build, lint and commit; the coordinator pushes each batch of picked commits as a throwaway branch whose tip adds a temporary workflow (one job per commit: the pinned proof, `testlist.py`, nets-anchors and the changed packages' tests; one job T2 at the batch's head), reads the results and deletes the branch. A refused commit leaves `s1-1c-12/w3` and its rows follow the owner's earlier answers.
3. **G6-4 (`AppHandle` → `App`) and G5-3 are forwarded to S1.1c-15**: the pinned proof refuses a rename inside a Go code patch that a net stores, reading a Go composite literal's braces (`map[string]int{}`) as a Python format field. The refusal is false but safe (it blocks, it never passes a wrong rename); S1.1c-15 fixes the proof and renames both.
   - Rejected: a proof-fix PR before the rest of W3 (more tooling mid-wave).

### Owner decisions, 2026-12-02 — W3's io package

One answer, as recommended.

1. **G6-38 (the package move `io/` → `cepio/`) is forwarded to S1.1c-15**: a coverage test lists sample packages in sorted order, and `cepio` sorts before `internal`, so the move reorders the test's expected list — a change, not a rename, which the proof refuses. The three other leftovers the W1 probe found stay as they are (two subtest names; Go's own `io` package in archcheck's boundary rule). The public package keeps the name `io` until S1.1c-15, still before `v0.1.0`.
   - Rejected: one test-only commit in PR 3 first (an exception to its renames-and-docs-only rule), then the move.

### Owner decisions, 2026-12-03 — PR 3's review

One answer on the blind architecture review's WA3-3, as recommended; every other finding is fixed or forwarded under earlier answers ([the architecture review](../reviews/s1-1c-12-pr3-architecture.md), [the QA review](../reviews/s1-1c-12-pr3-qa.md)).

1. **G6-40 is forwarded whole to S1.1c-15**: its `Invalid` and `Append` were forwarded as common English words, which left the public `cepio` constants half renamed (`Invalid` beside `TypeString`, `Append` beside `ModeChangelog`); all ten now rename together in S1.1c-15, so main never shows a mixed public enumeration. `Writer` → `RecordingWriter` (G6-41) stays in PR 3.
   - Rejected: keeping the split until S1.1c-15.

### Owner decisions, 2026-12-03 — S1.1c-12's close-out

Four answers, all as recommended.

1. **Two standing rules from the retro join the sprint model's quality bar** (§10): before a refactoring wave starts, its proof (or a dry run of it) runs over every planned row and the plan holds only the provable ones; the card's acceptance rigs are a checklist the coordinator ticks, each with its run's id, before asking the owner to push a pull request. *(Changed 2026-12-04: pushing is not asked; the rigs are ticked before the owner is asked to merge — [owner, 2026-12-04](#owner-decisions-2026-12-04--pushing-commits-and-pull-requests).)*
   - Rejected: only the checklist; neither.
2. **The rename proof's three defects are known issues forwarded to S1.1c-15**, none a correctness bug (the first two only refuse, the third can only switch off a check): **S1.1c-12-1**, a Go composite literal's braces in a Go patch a net stores are read as a Python format field (the false refusal of G5-3 and G6-4); **S1.1c-12-2**, a regular expression such as `r"\s*"` is read as a glob whose match a file move changes (the false refusal of G5-49's and G5-28's moves); **S1.1c-12-3**, a new `"reanchored": true` is accepted on a net whose mutation fields did not change (PR 3's QA review, WQ3-1).
   - Rejected: recording them in the record only.
3. **Main's CI is green on PR 2's and PR 3's merge commits, and the owner's check is done** (the owner's report).
4. **The close-out is pushed as its own pull request; after it merges, the sprint's leftover branches are deleted** (the merged remote `s1-1c-12/w3`; the local lane, integration and backup branches, whose work is on main).

### Owner decisions, 2026-12-03 — the gate's wall time

The pull-request gate had grown from about 2.5 minutes (early November) to about 7 (CI run 47035393773: `pytests` 378 s, `race` 381 s, `proofs` 271 s, `unit` 186 s on 4-vCPU runners), nearly all of it between 2026-11-28 and 2026-12-03 with the rename tooling (`tools/astequal`, `gate/bench`). Ten answers, the last word on each; the earlier answers of the same day they replace are named under Rejected. Answers 7 to 10 followed the blind reviews of the finished diff, each as recommended.

1. **The speed-up is an exception pull request, like a fix, before any other work; the planned order then resumes with S1.1c-13** (the owner: "this CI work is only a exception to the planned work. so keep the original plan and prceed after this work."). No sprint row, plan check or design note: a brief per lane, tests first, T2 and T4 green, one blind architecture and QA review of the finished diff, the owner merges.
   - Rejected: a sprint of its own, S1.1c-16, with the full loop (the first answer, withdrawn when the owner said "most of the time we spent is on boiler-plate work than actual product building/ coding").
2. **Scope, the small version, with no test removed:** the `tools/astequal` tests read the standard library from export data listed once per test binary; every CI job has its own Go cache key; the gate's Python tests run in two rows and two jobs, `pytests` and `pytests-bench` (`gate/bench`), each checking that every tracked test module is in exactly one such row's scope; `gate/bench/tests/test_mutate.py` is split in four modules and its 67 nets name the tests' new modules.
   - Rejected: the five-part version (also `race` and `proofs` in two jobs each, a guard row with a planted proof for the splits, each slow row's watchdog capped at three times its measured wall, a target of "typical under 3 minutes" on free runners); dropping `astequal` from the race row, path-filtered runs and Go's test-result cache, which trade coverage. *(Annotated the same day: the `race` and `proofs` rows were divided and a time goal set after the first CI run, answers 11 to 14.)*
3. **`test_rows_go.py` and `test_rows_smells.py` are split too** (the owner: "add test_rows_go and test_rows_smells split too"), so a local T2 is not held by one slow module: the `pytests` rows run one process per module and cannot finish before their slowest one.
4. **The two rows are the same at every tier, and both jobs run on macOS in the nightly**, as the test job does (the 2026-11-27 answer on the macOS test job, annotated there). *(Annotated the same day: the rows became three, answer 11; the rule holds for each.)*
5. **Free runners only.**
6. **Planned sprints keep all three review stages and their paperwork as they are.**
   - Rejected: fewer review stages; lighter records.
7. **A job's Go cache is saved by runs on main only; pull requests restore main's and save none** (the architecture review's A1). The store stays under its 10 GB limit and main's caches are never pushed out by a pull request's; the cost is that a long pull request rebuilds what it changed on every push. The coordinator compares the second push of the next real pull request with run 47035393773 and reports. *(Annotated 2026-12-04: the comparison is dropped, [the rest of the wall-time work](#owner-decisions-2026-12-04--the-rest-of-the-wall-time-work), answer 1.)*
   - Rejected: every push saving (about eight caches a push fill the store in a few pushes).
8. **The `pytests` row's floor is exact, 132, as the other two floors of this change are** (30 and 49; the reviews' A5 and L2): a test module that stops running in the row needs a visible edit in the registry and its instrument. *(Annotated the same day: the rows were divided, answers 11 to 16, and every floor stays exact: 46, 86 and 30 test modules; 11, 10, 10, 10 and 10 drivers.)*
   - Rejected: keeping 82, the count measured when the floor was set.
9. **Two findings this change did not cause go forward:** the `test_parity` failure seen once in one lane's T2 (the system refused to start a fixture interpreter; not repeated in 800 tries) gets its own small fix pull request next, so the probe's failure names its cause; a mutant in `tools/astequal`'s `objectID` that no test catches, on main as well, goes to the [backlog](../product/backlog.md).
   - Rejected: the parity fix in this pull request; both to the backlog.
10. **No code change for a local run's speed:** on the owner's machine T2 took 231 s with each row using every CPU and 193 s with `VORSAR_CEP_WORKERS=7` (one run each); the owner sets it.
   - Rejected: the gate sharing the CPU count between rows that run together, in this pull request or as a change after it; a backlog note.

*(Annotated 2026-12-03, after the pull request's first CI run, 47067405611: green in 6 min 9 s against 7 min 9 s, with `proofs` 5 min 50 s, `race` 3 min 23 s and `pytests` 3 min 11 s. Five more answers follow; answers 11 to 14 bring back part of what answer 2 rejected.)*

11. **The whole run is to finish in under 3 minutes, in this pull request** (the owner, on the first run: "taking more than 3min"; "split proofs too"). The proof drivers run in three rows and jobs, the race detector in two, and the gate's test modules in three: `pytests-runner` runs those under `gate/runner/`, at the same tiers as the other two and on macOS at night.
   - Rejected: splitting `proofs` alone and reading `race` with a warm cache before deciding (the recommendation); no time goal.
12. **`proofs` is three rows, `proofs`, `proofs-2` and `proofs-3`.** The run's records hold 1,022 s of driver work on a 4-vCPU runner: two jobs come out near 3 min 5 s each, three near 2 min 10 s, and the largest driver alone is 106 s. *(Annotated the same day: five rows, answer 16.)*
   - Rejected: two rows (the first answer, changed when its estimate missed answer 11).
13. **The drivers are divided by a list of names in the registry; no file moves.** `proofs-2` and `proofs-3` name theirs and `proofs` runs every other one, so a new driver runs without an edit. Each proofs row checks that every tracked driver is in exactly one of them, and the rows of test modules name a driver that no proofs row lists. *(Annotated the same day: `proofs-2` to `proofs-5` name theirs, answer 16; and a new driver needs its row's floor raised, answer 19.)*
   - Rejected: a second folder of drivers.
14. **`race` is two rows by package.** `race-event` races `internal/event`, which took 163 s in the run and sets the job's length, since one package cannot be divided between jobs; `race` races the other twenty by name. Each checks, before `go test` starts, that every package of the tree is in exactly one of them.
15. **These changes go to the same pull request:** built tests first, T4 green, pushed so that the run shows the times, and one blind architecture and QA review of the new commits before the owner merges (the owner: "if this is a mechanical refactoring (no logic change), then send the push directly to see how it turns out"; a new row needs a planted proof and its own checks, so it was not).
   - Rejected: a pull request of its own after this one merges; no review of the new commits.

*(Annotated 2026-12-03, after the second CI run, 47076219739: green in 4 min 24 s, with `proofs-3` 3 min 47 s and `pytests-runner` 3 min 10 s. The owner merged #75 at that state (main 586ce298), before the blind reviews of its last ten commits came back; they found no blocker, and their findings are fixed in the pull request that follows. Three more answers.)* *(Annotated the same day: fixed or forwarded. One later finding, the race wrapper's own copy of the registry reading, went to the [backlog](../product/backlog.md), forwarded by the coordinator; no answer here holds it.)*

16. **One more round toward answer 11, to about 2 min 50 s:** the proof drivers in five rows (`proofs` to `proofs-5`), and the `test_rows_*` modules of `gate/runner/tests/` in a row of their own, `pytests-rows`, at the same tiers as the other three and on macOS at night. The estimates under answer 12 came from a job that ran every driver together; drivers grouped by weight slow each other on a 4-vCPU runner (1,243 s of driver work in the second run against 1,022 s in the first), so the five rows are balanced from the second run's records. A run under 3 minutes needs every job done in about 2 min 20 s, since the closing job adds about 35 s; runner speed varies by about a fifth, so some runs will pass 3 minutes. *(Annotated the same day: the five proofs rows are in the second pull request; `pytests-rows` waits, answer 18.)* *(Annotated 2026-12-04: `pytests-rows` is not built, [the rest of the wall-time work](#owner-decisions-2026-12-04--the-rest-of-the-wall-time-work), answer 2.)*
   - Rejected: stopping at 4 min 24 s; one new row only (about 3 min 20 s).
   - Not built, on the coordinator's finding: the closing job fetching every job's records in one step. At its pinned version the download action unpacks a lone matching artifact without its directory, so a run in which one job alone uploaded would report that job's rows as missing; the step per job stays, at about 15 s.
17. **The three largest drivers stay whole** (`test_hook_commit`, `test_smells_planted` and `test_vulns_planted`: 126 s, 115 s and 86 s in the second run), each in a different proofs row. Split in two files, the halves would share the helpers that assert the red verdict, and the law's teeth read a verdict only in the driver's own file.
   - Rejected: teaching the teeth to read a helper module beside the driver, in this pull request (the owner decides from the next run's times whether it is worth a change of its own); a copy of the helpers in each half.
18. **The second pull request ships without `pytests-rows`; the root is fixed next, then the row goes in.** With the fourth row built, a full local T4 at default settings was red from its own load: every row that runs beside others starts one worker per CPU, so four rows of test modules, the race rows and the rest ask for several times the machine's CPUs, and a subprocess in `test_rows_smells` crossed its 60 s cap. The row alone passed in 75 s; the same T4 with 7 workers a row passed, with that module at 178 s against 65 s alone. CI is not affected: each job has a runner of its own. The order: the second pull request with the review fixes and the five proofs rows (the longest job stays `pytests-runner`, about 3 min 10 s); then a small change of its own in which the gate shares the machine's CPUs between the rows it runs together, tests first, with a full T4 at default settings green; then `pytests-rows`. *(Annotated 2026-12-04: the CPU sharing is in (#80); `pytests-rows` is not built, [the rest of the wall-time work](#owner-decisions-2026-12-04--the-rest-of-the-wall-time-work), answer 2.)*
   - Rejected: fixing the root in the second pull request (it would grow into a change of how the runner schedules every row); shipping as built, with local runs set to 7 workers (a plain `make strict-gate` on a fresh checkout could go red from its own load).

*(Annotated 2026-12-03, after #76: the owner merged it (main 9c6242a3) while its own CI run still waited for a macOS runner, so the closing job had not run (the other 13 jobs were green), and before its blind reviews came back. In that run `proofs-4` took 3 min 45 s, the other four proofs jobs between 1 min 23 s and 2 min 7 s, and `pytests-runner` 2 min 27 s. `proofs-4` and `proofs-5` were new job names with no Go cache yet, and every driver in `proofs-4` ran about 1.6 times slower than in the run before; whether the missing cache explains it is not shown, since the row is also the slowest locally. The reviews found no blocker. Three more answers.)*

19. **The floor of each proofs row and of each row of test modules is held exact by a test:** it equals the number of tracked files the row's scope lists. Both reviews of #76 found that a floor was only a minimum: a driver added (12 run against a floor of 11, green) and another deleted later (11 run, green) left nothing red, and the same held for the rows of test modules. A new test module or driver now needs its row's floor raised in the registry and the law, which changes answer 13's "a new driver runs without an edit" and is what answer 8 asked for: a file that stops running needs a visible edit.
   - Rejected: exact for the `proofs` row only; floors left as minimums.
20. **A check that each row's planted proof holds a green case on its row is built, in a change of its own,** after the gate shares the machine's CPUs and `pytests-rows` is in. The QA review of #76 found that removing the green case of `proofs-5` or of `pytests-runner` from its driver left every check green, while removing the red case was caught: the rule of a green case in every row's driver had no instrument. *(Annotated 2026-12-04: to the backlog instead, [the rest of the wall-time work](#owner-decisions-2026-12-04--the-rest-of-the-wall-time-work), answer 3.)*
   - Rejected: the backlog; no check.
21. **The other findings of #76's reviews go in a small fix pull request of their own, first,** before the change to how the gate shares CPUs, so that change is reviewed alone. Fixed there, each with a test: the rows of test modules are held at T4 by a direct assertion; the proofs rows' ids are pinned; the test of the proofs rows' scopes also names a driver in two rows, an exclusion that is not one driver's, and a narrowed first pathspec (each form that loses or doubles a driver was already red in the rows themselves at T4, which the coordinator checked by running one; a harmless form, such as an exclusion that matches nothing, is named only by this test); the race rows' pin uses the wrapper's own selection; an assertion that could not fail is replaced by one that can.
   - Rejected: inside the CPU-sharing pull request.

### Owner decisions, 2026-12-04 — the nightly's red race-stress

The nightly on main 9c6242a3 (run 47263473600) was red in `race-stress` alone: `TestARemovedAppsTableRowsAreReleased` (`internal/runtime`) failed once in its 20 runs, "the stored row k1 after Remove: held; want freed", its first failure. What the coordinator measured before asking: with a copy of the test's steps run beside the whole package (amd64, the race detector, `-count=20 -cpu 4`), the row was still held after `Remove` and one `runtime.GC()` in 10 of 76,000 runs, and a later collection freed it every time (at most six more), so nothing leaks; with Go's asynchronous preemption off (`GODEBUG=asyncpreemptoff=1`) it was held in 0 of 36,000. The collector reads the innermost frame and the saved registers of a goroutine it stopped between two instructions as if every word were a pointer, so a leftover pointer in an engine goroutine's stack can keep an unreachable row for one or more cycles. That is the best explanation of the numbers, not a proof of which goroutine. It is not the router's remove step: `Remove` waits for the sink's last marker, which the router sends from its loop after that step has returned. The test asked of one collection more than Go promises. Two answers, each as recommended.

1. **The test asserts that the row is not leaked, not that one collection frees it.** When `Remove` returns it checks that the app's tables are kept and hold no rows; then it runs collections until a weak pointer to the row is cleared, at most 100, and fails if the row is still held. A second test is its control: a Version read before `Remove` keeps the row through 20 collections, and dropping the Version frees it. The two nets on the test stay as they are. The owner's option named a deadline ("say 10 s"); the first build used one, and both blind reviews of it asked for a count of collections instead: a slow machine then watches as many cycles as a fast one, the control's watch is a witness that the row had its chances rather than a quiet interval, and a planted leak fails in milliseconds.
   - Rejected: keeping "one collection" by running the check in a child process with asynchronous preemption off (it rests on the explanation being the only cause, and tests the engine in a mode nobody runs); `Remove` waiting until the router has left its remove step (it already does).
2. **The fix goes out first, as a small pull request of its own; the review fixes of #76 (`fix/gate-76-review`, built and proven, not pushed) are pushed after it** (ground rule 11).
   - Rejected: pushing the review fixes at once, beside the fix.

### Owner decisions, 2026-12-04 — pushing commits and pull requests

The owner, the same day: "off load all long running tests to CI. if it fails then we will see and fix.", then, as a standing rule: "rather than we do big final git pr push at the end of a session or so. I want to open the PR early on and then we keep pushing to it. so that CI keep on running continously and then by the time we finish with what we set out to achieve in that branch/sessioin we are done with the PR also." Sessions had been ending with a full local T4 (about 11 minutes), nightly jobs run locally, a question before the push and then CI's run. Three answers followed, on the details.

1. **A branch's PR opens when the branch starts, and every commit that passed its hook is pushed to it without asking**, so CI runs on every step and the PR is ready when the work is. Unchanged: agents never push (the coordinator does), only the owner merges, `main` is never rewritten, and the blind reviews read the finished diff.
2. **Long runs go to CI, not the local machine:** the full tier runs on every push; nightly jobs run when the nightly workflow is started by hand on the branch (`gh workflow run nightly.yml --ref <branch>`), for a change that touches what they cover. Locally, only fast checks: the commit hook, a package's or module's own tests, planted faults. A red CI run is fixed at its root.
3. **A normal PR from the start, not a draft.**
   - Rejected: a draft until the work, its CI and its reviews are done (the coordinator's recommendation).
4. **A branch catches up with `main` by rebase and a push with lease**, on the session's own PR branch only (as recommended).
   - Rejected: merging `main` into the branch (it breaks rule 19's linear history); asking before each catch-up.
5. **The rule is written into the ground rules (rule 3 and a new rule 19a) and the sprint model** (as recommended). Changed with it, each annotated where it stands: the draft PR for a sprint that adds a CI job (2026-11-06, answer 1); an integration branch pushed only after T3 (2026-11-29, answer 4); the acceptance rigs ticked before asking to push (2026-12-03, answer 1), now before asking to merge. The sprint model's T3 and T4 rows, its combine step, G2 and its full-gate step now name the PR's CI run.
   - Rejected: keeping the rule in the coordinator's memory only.

### Owner decisions, 2026-12-04 — sharing the machine's CPUs between rows

Answer 18 of [the gate's wall time](#owner-decisions-2026-12-03--the-gates-wall-time) ordered a small change in which the gate shares the machine's CPUs between the rows it runs together. As built, the scheduler starts up to N rows at once (N is `VORSAR_CEP_WORKERS`, or the CPU count), each Python row of test modules then starts N module processes of its own, and the Go rows pass Go no limit, so `go test` and every test program use every CPU: on the owner's 14-CPU machine a full T4 runs several times more work than there are CPUs, which is what made a module's subprocess cross its 60 s cap. One answer, as recommended.

1. **Each row gets a fixed share.** The gate runs fewer rows at once and divides the CPUs between them, about 3 rows of 4 CPUs on 14. A Python row gets its share as its worker count; a Go row as Go's own limit (`GOMAXPROCS`, which also sets `go test -p`). A CI job that runs one row keeps all its CPUs, and so does an exclusive row, which always runs alone.
   - Rejected: a shared pool of CPU slots, as `make -j` hands out (the biggest change: slots shared across processes must come back when a row crashes, and Go rows would still need a fixed count); sharing only the Python test pools (the Go race rows would still use every CPU beside them); not now (a plain `make strict-gate` could still go red from its own load, and CI jobs with several rows overload their four CPUs).

### Owner decisions, 2026-12-04 — the rest of the wall-time work

With the parity probe's reason fixed (#81, answer 9 of [the gate's wall time](#owner-decisions-2026-12-03--the-gates-wall-time)), three items of that work were still open: the cache measurement (answer 7), the `pytests-rows` row (answers 16 and 18) and the green-case check (answer 20). The owner: "I don't need #4. I don't want 1-2 if we can get away not doing it. Im ok with the build speed for now." Three answers; S1.1c-13 starts next.

1. **The cache measurement is dropped** (the owner). Caches are still saved by runs on `main` only (answer 7); no comparison is reported.
2. **`pytests-rows` is not built** (as recommended). The row was for speed only and the owner accepts the gate's time as it is; the `test_rows_*` modules stay in `pytests-runner`.
   - Rejected: building the row as planned (answers 16 and 18).
3. **The green-case check goes to the [backlog](../product/backlog.md)** (as recommended). A driver without its green case can hide only a row that can never pass, and such a row is red on its first real run; a driver without its red case, which would hide a row that always passes, is already caught. The rule of a green case in every row's driver ([S1.1c-11's close-out](#owner-decisions-2026-11-29--s11c-11s-close-out), answer 2) stays, held by review.
   - Rejected: the check now, in a change of its own (answer 20).

### Owner decisions, 2026-12-04 — S1.1c-13's plan check

After [the plan check](s1-1c-13-plan-check.md) v1 and its blind reviews ([architecture](../reviews/s1-1c-13-plan-check-architecture.md), [QA](../reviews/s1-1c-13-plan-check-qa.md); three blockers between them — merges and removals with no proof, a move proof that compared only the moved code, and coarse stress ids a split empties silently; every finding dispositioned in v2's §10). Asked as multiple-choice questions, the recommendation first. Twelve answers; ten as recommended. Answers 1–12 are v2's Q1–Q8 and Q11–Q14, in order.

1. **The full loop without the semantics panel** (as recommended).
   - Rejected: with the panel; the lighter routine.
2. **One sprint, four pull requests** (as recommended): the tools; the root, io, runtime and playback tests; the other Go tests; the Python tests. A pull request planned past 85 commits is cut again before its wave, and the owner is told.
   - Rejected: three sprints, S1.1c-16 to S1.1c-18.
3. **A semantics or document check that needs an internal package stays in that package,** in a file named for the clause or document it checks; only checks that need public packages alone go to `conformance/` (as recommended).
   - Rejected: `conformance`'s tests importing internal packages; moving `errorcounts_test.go` alone.
4. **`io/inmemory`'s five tests that drive a real app stay as its unit tests** (as recommended): their assertions check the source's and sink's contract.
   - Rejected: moving them, with unit tests added first to keep the package over 90 %.
5. **The two root tests that replay a recording stay in the root package as unit tests of the recording facade** (as recommended).
   - Rejected: rewriting them as scenarios once a public replay exists.
6. **All 169 comment findings in test files (G7) are fixed in this sprint** (not the recommendation, which fixed only those in files the sprint renames or moves).
   - Rejected: only the files the sprint touches; none.
7. **A test name that uses a sprint id as data is renamed for the behaviour,** the id kept in the body (as recommended).
   - Rejected: an allow-list beside the naming row.
8. **The coordinator re-anchors `gate/nets.json`** (not the recommendation, which repeated [S1.1c-12's narrow exception](#owner-decisions-2026-11-29--s11c-12s-plan-check), decision 5): the file keeps one owner. A lane's rename commit that stales a net is followed by the coordinator's re-anchor commit when the lane is combined, so `nets-anchors` is red on the commits between and every pushed head is green.
   - Rejected: each lane editing the entries of its own packages.
9. **Runtime's tests may import parser, validate and plan** (`tools/importcheck/rules.json`'s `test_imports`; ARCHITECTURE §3 annotated), so the three playback test files that test runtime move to it; runtime's tests still may not import playback (as recommended).
   - Rejected: they stay in playback.
10. **G6-31 is closed: `runtime.NewIngest` stays exported** (as recommended). Runtime's own code calls it (`internal/runtime/app.go:66`, `sync.go:38`, `:63`), and `TestIngestMatchesDriver` needs it from playback, where the import law keeps that test.
    - Rejected: unexporting it, with the two tests that use it rewritten.
11. **Test helpers copied across packages stay,** their G8 findings closed with the reason (Go shares test code across packages only through a production package); copies within one package are merged (as recommended).
    - Rejected: a shared test-support package.
12. **The scenario package gets the root's checks:** a goleak `TestMain`, a race row, and the nightly `race-stress-root` widened to run it (as recommended). *(Annotated 2026-12-04: one nightly row per package instead, [the design note](#owner-decisions-2026-12-04--s11c-13s-design-note), answer 1.)*
    - Rejected: concurrency stories kept in the root package.

Outside the sprint, the same day: **the 15 `golangci-lint` entries of `tools/allowlists/vulns.json`, which expire on 2026-12-14, are not renewed now** (the owner: "nope. lets stick to our sprint."). Upstream's latest release is still v2.15.0 (2026-10-16), built with go1.27.0. The `vulns` row (T4, nightly) turns red on that date unless a fixed release appears first; it comes back to the owner then. *(Annotated 2026-12-12: v2.16.0 (2026-12-09), built with go1.27.4, appeared first and replaces v2.15.0, so the 15 entries go; [outside the sprint](#owner-decisions-2026-12-12--outside-the-sprint-the-linters-advisory-and-the-macos-runners), answer 1.)*

### Owner decisions, 2026-12-04 — S1.1c-13's W0 table

While the classification table was being built (W0), its lanes found three scope points the plan check had not settled: about 20 findings that change a test's body, the checks of `conformance/` once root tests move into it, and about 845 comment lines in test files that carry history ids (a rough scan; the survey listed 169). Asked as multiple-choice questions, the recommendation first. Three answers; two as recommended.

1. **The findings that change a test's body are done in this sprint, each with a plant proof** (not the recommendation, which forwarded them to S1.1c-15): a split, a merge of near-copies, dropped cases, inline code replaced by a helper. Each lands in its own commit, never inside a rename or move commit, with one plant per assertion it touches, red against the test before and against the changed test after ([2026-11-20's decision 4](#owner-decisions-2026-11-20--s11c-7s-plan-check)'s form); the rename map lists it as a `changed` entry. *(Annotated 2026-12-04: an assertion the change adds is proven red after only, [the design note](#owner-decisions-2026-12-04--s11c-13s-design-note), answer 2.)*
   - Rejected: forwarding them to S1.1c-15.
2. **`conformance/` gets the root package's checks** (as recommended): a goleak `TestMain` with its `test_external` entry, and a nightly `--repeat=20` race row over `./conformance` and `./conformance/scenario`, landed in the coordinator's first W1 commit, so the root tests that move there lose nothing. *(Annotated 2026-12-04: one nightly row per package, and the scenario package's row lands after the first move into it, [the design note](#owner-decisions-2026-12-04--s11c-13s-design-note), answer 1.)*
   - Rejected: the expect-block tests kept in the root; moving them without those checks.
3. **Every history id in a test comment is fixed in this sprint** (as recommended), lane by lane, beyond the survey's 169 (this widens [the plan check's answer 6](#owner-decisions-2026-12-04--s11c-13s-plan-check)). Comment-only edits are outside both rename proofs' comparison, so review checks them; a scan at the combine lists any left.
   - Rejected: a gate check banning history ids in test comments; the survey's 169 only.

### Owner decisions, 2026-12-04 — S1.1c-13's W0 table, the second batch

The table's lanes, its open-row and cross-lane passes and [the design note](s1-1c-13-design.md) left seven points for the owner. Asked as multiple-choice questions, the recommendation first. Seven answers, all as recommended.

1. **The rename map's `edits` may change an integer `min_wants`,** so a pytests row's exact floor moves in the same commit as the merge or move that changes its module count and every commit stays green (the design note's settlement 8).
   - Rejected: adjacent coordinator commits with one red at the exact-floor test between.
2. **`TestRatePurgeStartsFreshAnchor` moves to `internal/plan`'s `body_test.go`, beside its sibling,** and plan's tests may import `internal/clock` (`tools/importcheck/rules.json`'s `test_imports`; one line, like [the plan check's answer 9](#owner-decisions-2026-12-04--s11c-13s-plan-check)).
   - Rejected: moving it to `internal/runtime`, whose code it does not call; keeping it in playback.
3. **History ids in test failure messages and table labels are fixed in this sprint,** as string-only edits in their own commits, proven by the rename map's `literals` entries, lane by lane.
   - Rejected: leaving them until S1.1c-15.
4. **If the commit plan puts PR 3 past 85 commits, it is cut in two before its wave** — PR 3a (validate, plan, partition, clock, expr, table, text, model, metrics) and PR 3b (parser, event, conformance, the tools), stacked — and the owner is told.
   - Rejected: asking before the cut.
5. **The weaker of the two race tests is removed: the internal `TestActivateRacingRemoveOfAnInactiveApp`,** with its K2-del proof; `TestBreakitActivateRacesRemove`, which holds all its checks and three more, is kept and renamed. The survey's carried-G2-111 had the two the other way round.
   - Rejected: keeping both.
6. **The comment-only commit on `docs/language/checks/test_semantics.py` is kept;** it lands with the Python pull request and shows in its LAW Δ block.
   - Rejected: leaving `docs/language/**` untouched this sprint.
7. **The proofs wrapper's tests from `gate/runner/tests` and `gate/coverage/tests` land in one `gate/proofs/tests/test_row.py`,** beside `gate/proofs/row.py`, with the clashing names renamed; the pytests rows' floors end at `pytests` 38, `pytests-runner` 78 and `pytests-bench` 31.
   - Rejected: the runner's tests kept as `test_proofs_row.py`; two modules in `gate/proofs/tests/`.

### Owner decisions, 2026-12-04 — S1.1c-13's design note

After [the design note](s1-1c-13-design.md) v1 and its blind reviews ([architecture](../reviews/s1-1c-13-design-architecture.md): 4 blockers, 11 should-fix, 4 later; [QA](../reviews/s1-1c-13-design-qa.md): 4 blockers, 13 should-fix, 4 later). Both reviews found that two of the coordinator's settlements departed from recorded answers. Asked as multiple-choice questions. Two answers, both as recommended; the other findings are fixed in the note's v2.

1. **The nightly 20-run race coverage of the moved tests is one row per package:** `race-stress-conformance` (`./conformance`) and `race-stress-scenario` (`./conformance/scenario`); `race-stress-root` and the one-package pin of `gate/runner/tests/test_rows_go.py` stay as they are, since Go's `-timeout` bounds one test binary. The scenario package's row lands in the first commit after a test moves into it, so no nightly runs it empty. This changes [the plan check's answer 12](#owner-decisions-2026-12-04--s11c-13s-plan-check) and [the W0 table's answer 2](#owner-decisions-2026-12-04--s11c-13s-w0-table).
   - Rejected: widening `race-stress-root` and one row over both packages, which relaxes the pin and grows the root row's time limit.
2. **An assertion a body change adds is proven red after only:** its plant is marked `added`, must be red against the changed test and not caught before, and is allowed only where the proof shows the assertion is absent from the old body, so a weakened assertion cannot pass as added. This refines [the W0 table's answer 1](#owner-decisions-2026-12-04--s11c-13s-w0-table).
   - Rejected: requiring every plant to be red before and after, which an added assertion cannot meet.

### Owner decisions, 2026-12-04 — S1.1c-13's comments PR and the table reviews

With every history id in test comments fixed (54 comment-only commits, each proven by the comment checker) and the table's blind reviews in ([architecture](../reviews/s1-1c-13-table-architecture.md), [QA](../reviews/s1-1c-13-table-qa.md)). Asked as multiple-choice questions, the recommendation first. Five answers, all as recommended.

1. **History ids in PRODUCTION comments are fixed in this sprint too,** pulled forward from S1.1c-15: comment-only commits per directory, proven by the same checker; a docstring code reads, a directive and a pointer to a living document stay.
   - Rejected: keeping them in S1.1c-15.
2. **The comment commits are squashed to one per package or directory,** each re-proven by the checker.
   - Rejected: one commit per pull request; keeping every commit.
3. **The comment-only fixes land in their own pull request now,** a fifth for the sprint, before the rename waves; the comment-accuracy reviews are its blind review, and the owner merges it.
   - Rejected: carrying them in PRs 2–4; adding them to PR 1.
4. **`internal/validate`, `internal/event` and `internal/plan` gain a goleak `TestMain` (with its import-rule entry) and a nightly 20-run race row each,** so the three playback tests the level rule moves there lose no check.
   - Rejected: a listed loss for single-goroutine tests; keeping the three in playback.
5. **PR 4 is cut in two before its wave if its commit plan passes 85 commits** — PR 4a (the support modules and lanes P1, P2) and PR 4b (P3, P4, P5, the serial lane and the two rows turned on), stacked — and the owner is told.
   - Rejected: asking before the cut.

### Owner decisions, 2026-12-04 — S1.1c-13's early W1

The design note's v2 and G1 were still ahead; the tools that do not depend on the move proof both design reviews flagged drew no objection. One answer, as recommended.

1. **Four W1 tools are built now, before G1, test-first, each on its own branch:** the pytests rule that accepts `support_<topic>.py` (design §6.5), the fuzz seed check (§6.3, D12), the cross-import row's code and planted driver (§6.2, D8), and the naming row's failing exit with its word-list pin (§6.1, D7); their registry and law registration stays at the combine, as decided. Anything G1 changes in them is applied test-first afterwards. The map, K5 and ledger tools wait for G1. This lifts the sprint model's "no code for the parts the design covers before G1" for these four only.
   - Rejected: waiting for G1.
   - *Widened the same day ([S1.1c-13's W3 floors and the wider early W1](#owner-decisions-2026-12-04--s11c-13s-w3-floors-and-the-wider-early-w1), 2): the coordinator's first W1 commits and lane TS start before G1 too.*

### Owner decisions, 2026-12-04 — S1.1c-13's W3 floors and the wider early W1

After the table's content fixes, which moved about 420 Python rows into the serial lane W3s because every count-changing commit moves an exact `min_wants` floor, and with the four early W1 tools landed (their floors moved by the coordinator as each commit was picked). Asked as multiple-choice questions, the recommendation first. Two answers, both as recommended.

1. **W3's Python lanes stay parallel and never edit `gate/registry.json` or `gate/law.json`; the coordinator moves each floor as it picks the lane's commits onto the pull request in order,** recounting the row's scope in that commit's tree and writing the floor (and the rename map's integer `min_wants` edit) inside the same commit, so every commit stays exact and is proven by its hook and CI. A lane branch fails the floor pin until its commits are picked. This applies [the second batch's answer 1](#owner-decisions-2026-12-04--s11c-13s-w0-table-the-second-batch) unchanged: the floor still moves in the commit that changes the count.
   - Rejected: one serial lane for every count-changing Python commit (simplest, but most of W3 runs alone); lanes re-cut so each owns one row's floor (two lanes would edit the same law files, against one owner per file).
2. **More of W1 starts before G1, since its content is already decided:** the coordinator's first W1 commits (the scenario package's `doc.go`; goleak `TestMain`s for `conformance`, `conformance/scenario`, `internal/validate`, `internal/event` and `internal/plan`; their import-rule entries; their nightly 20-run race rows with planted drivers) and lane TS's test that pins the scenario package's import rule. The test-list comparer waits, because it reads the map format G1 approves. Anything G1 changes in them is applied test-first afterwards.
   - Rejected: waiting for G1.

### Owner decisions, 2026-12-04 — S1.1c-13's design re-review and the sprint's size

After the blind re-reviews of [the design note](s1-1c-13-design.md) v2 (architecture: 3 blockers, 12 should-fix, 4 later; QA: 1 blocker, 12 should-fix, 7 later), with W1 measured at about 20 SP against the plan's 6 and the sprint at about 49 SP. Asked as multiple-choice questions, the recommendation first. Four answers, all as recommended.

1. **One sprint; the two W1 lanes over the 8-day cap are split before they start:** TG into TG-a (the move and rename proofs) and TG-b (removals, merges and body changes), and TP into TP (the map loader, the test-list comparer and the rows) and a new lane TL (the ledger). The pace is recorded as it is.
   - Rejected: cutting the sprint after PR 1 and the comments pull requests (a mid-sprint split, against ground rule 6); moving the 68 body changes to a later sprint.
2. **Every test-body change carries at least one plant,** red before and after (an added assertion red after only), as [the W0 table's answer 1](#owner-decisions-2026-12-04--s11c-13s-w0-table) says. The design's no-plant path for a change that touches no assertion is withdrawn.
   - Rejected: keeping that path behind a check that the computation is unchanged.
3. **The history ids in `docs/language/checks/executor.py` and `docs/language/checks/test_semantics.py` are fixed** in a comment-only commit; `docs/language/review/**` and the earlier sprints' plant scripts stay as records.
   - Rejected: rewriting every file under `docs/`; touching nothing under `docs/`.
4. **The merged comments branch `s1-1c-13/comments` and the worktrees used only for it are deleted.**
   - Rejected: keeping them until the sprint closes.

*Agent count, the owner, 2026-12-04 (later the same day): "go parallel up to 15 agents" — up to 15 agents at once for S1.1c-13, replacing the six-agent allowance; ground rule 17's other parts (a fresh agent per job, one owner per file) stand.*

*TP's first steps start before G1, the owner, 2026-12-04 (asked as a multiple-choice question, answered as recommended): the shared map fixtures and the v2 map loaders (Go and Python), test-first; the other W1 lanes wait for G1. Rejected: also starting TG-a and TR; waiting for G1.*

### Owner decisions, 2026-12-04 — S1.1c-13's G1 questions, the first batch

With [the design note](s1-1c-13-design.md) v3 complete and its blind re-reviews running. Asked as multiple-choice questions, the recommendation first. Eight answers, seven as recommended.

1. **Every assertion kept beside changed non-assertion code carries its own plant,** red before and after, so no kept assertion is weakened unseen.
   - Rejected: planting only the assertions a changed variable feeds (effects through the engine, a fake or a channel leave no variable link).
2. **G3-164 is done: the 23 `bkFault`/`bkClean` calls become a table, proven with 23 plants (≠ R).**
   - Rejected: keeping the 23 calls as they are (recommended).
3. **The dry run proves a sample — one row per kind and package — plus one negative row per kind that must go red;** every real commit is still proven by the ledger in CI before it merges. This replaces the plan check's "every planned row" (D14).
   - Rejected: every planned row.
4. **The dry-run scratch branches may be pushed to GitHub,** so CI runs the ledger on them; they are never merged and are deleted afterwards.
   - Rejected: a local-only dry run.
5. **The test naming rules 11–14 (`docs/development/naming.md`) and the level rule (`docs/development/testing.md`, "Where a test lives") are approved as written.**
   - Rejected: holding G1 for comments.
6. **The file-name check gains five name forms** (Python `test_<module>_<topic>.py`, `test_<sub>_<mod>.py`, `test_support[_<topic>].py`, a driver named for its registry row, Go `helpers_internal_test.go` and `example_test.go`), **with a word index of 124 topics.**
   - Rejected: no new forms and 183 words.
7. **The four W1 test modules that fail the file-name rule are renamed now,** each for its module and a listed topic.
   - Rejected: listing their words as topics.
8. **About 50 constants named for ids used as data are renamed for what they hold.**
   - Rejected: narrowing the word list.

*G1's close, the owner, 2026-12-04 (asked as a multiple-choice question, answered as recommended): G1 passes when both blind re-reviews of the design note v3 report no blocker; every W1 lane then starts at once and the re-reviews' should-fix findings are fixed in the note in parallel. A blocker goes to the owner first. Rejected: an explicit G1 approval after the re-reviews.*

*The design re-review of v3, the owner, 2026-12-04 (two multiple-choice questions, both answered as recommended): (1) the body-change check compares the test's statements with their structure — each statement carries the blocks and branches it sits in, and every statement kind counts (break, continue, case labels) — so a statement moved into a branch or a loop's flow changed counts as a change; rejected: planting every kept check on any change. (2) The "plant every kept check" answer is narrowed soundly: a check that runs before the first changed statement (outside function literals and defers) needs no plant, a plant may change a testdata/ file, and a check no fault can reach comes to the owner as a named exception; rejected: keeping it literal and dropping unprovable body changes; reviewing unreachable checks by hand.*

*The QA re-review of v3, the owner, 2026-12-04 (two multiple-choice questions, both answered as recommended): (1) a plant on a dropped table case counts when the run reports exactly that subtest as failed with an error inside it (Go's -json events; Python's FAIL block); rejected: forbidding body changes that drop table cases. (2) A test with no assertion line has a defined check: an Example's `// Output:` block, and a no-panic or no-leak test is its own check, red when the test fails (a planted panic counts only there); rejected: refusing body changes to such tests.*

*The file-name rule's reading, the owner, 2026-12-04 (a multiple-choice question, answered as recommended): the name `test_<module>_<topic>.py` reads LOOSE — a test file's name starts with a module name or a listed topic and any further words describe it freely (the naming row still refuses history ids), as Go's `x_<word>_test.go` files do; the 123-topic index is complete and minimal under this reading. Rejected: the strict reading (every word after the module a listed topic), which would rename or merge about 35 more Python files.*

*The dry run's size, the owner, 2026-12-04 (a multiple-choice question, answered as recommended): one positive row per kind per language — the hardest case of each — plus one negative row per kind, about 35 commits; this narrows "one row per kind and package" (answer 3 of the G1 first batch), which measured 149 commits against about 194 real ones. Rejected: per kind and package; per kind and lane.*

*The final re-review of v4 and the plant cost, the owner, 2026-12-04 (four multiple-choice questions, all answered as recommended): (1) every block header — if, for, switch and case conditions, guard headers included — stays in the compared statement structure with its full text, so a changed guard is a change; rejected: accepting the gap. (2) The body changes that need more than 30 plants are dropped and their tests stay as they are: G8-95, G8-38, run_rows, G8-60, G8-26 and failure_reasons (Python), G3-141 and G8-131 (Go), about 565 plants; G3-164 stays; rejected: doing them all; moving them to a later sprint. (3) A plant may change any tracked non-test data file the test reads, since it runs only in a scratch copy; rejected: testdata/ only. (4) The exceptions found so far are approved and recorded in the sprint record — G8-61 (git's own exit status and tracked-file lists), G8-91 (the real tool cache), G8-97 (manifest checks behind an earlier check), G8-121 (a check that reads test code only), G8-160, G4-195 and G4-210 (schema-builder calls reached first by an earlier identical call); new ones come to the owner as a batch at the dry run; rejected: reviewing each one.*

*The map-form gaps, the owner, 2026-12-04 (three multiple-choice questions, all answered as recommended): (1) a Python "test move" form — named classes and helpers move from one test module to another, their test ids follow, and the proof checks each moved test is unchanged — which also covers module splits and merges; rejected: whole-module moves only. (2) A Go "reshapes" form in the rename group for declarations moving between files of one package, test ids unchanged; rejected: keeping Go files as they are. (3) A Python re-point proves the removed helper equals the support copy; rejected: no re-point form.*

*PR 4's cut, the dry run's size and the unwritable tidy-ups, the owner, 2026-12-04 (three multiple-choice questions, all answered as recommended): (1) PR 4 is cut balanced — 4a holds the support_vulns copy, P1 and P2's parallel work, all of P3 and P5; 4b holds all of P4, P1 and P2's serial parts and the turn-on last; about 55 commits each — replacing the pre-approved 4a/4b split, which made 4a depend on a module only 4b creates; rejected: the pre-approved split with one fix (about 28 against 85). (2) The dry run keeps every positive and negative, about 60 commits; rejected: trimming to about 50 or 35. (3) The planned tidy-ups no map form can write — Python helpers merged method by method into a base class or written as prose, and Go's rtEqual replaced by slices.Equal — are closed with their reason and the duplicates stay; rejected: doing them as body changes with plants.*

*The G1 re-review of v5, the owner, 2026-12-04 (three multiple-choice questions, all answered as recommended): (1) an assertion call that does work — an assertion helper such as fcDeploy, or an assert whose arguments make a call — stays in the compared structure, so a changed argument or a dropped call is a change and later checks need plants; rejected: accepting the gap. (2) The Go reshape proof is wired through the rename path by lane TG-a, and a Python re-point may add or trim exactly the import of the re-pointed helper; rejected: seeing the details first. (3) The plant runner runs `go test -json` without `-v` and hands back the raw events, so a plant is judged at its line; rejected: matching the failure line in text. G1 is then gated by one narrow blind check of the four blocker fixes; rejected: a full re-review; no further review.*

*W1 lanes before G1, the owner, 2026-12-04 (a multiple-choice question, answered as recommended): lanes TP (both loaders' v5 rules and fixtures, then the test-list comparer), TG-a (dispatch, schema-2 renames and the K5 move proof, without the reshape wiring) and TR's base (dispatch, moves, the test move, the base split, K3s) start now from the design note v5; TG-b, TG-c, TL and TR's removals, body changes and re-point start at G1. Rejected: starting every lane now; waiting for G1.*

*Agent count, the owner, 2026-12-04 (late): "keep the agent limit at 2" — two agents at once, replacing the limit of 15. The three W1 lanes just started (TP, TG-a, TR's base) were stopped before any commit and run again as slots free: the design note's v6 and the table run first.*

*The plant runner's change, the owner, 2026-12-05 (a multiple-choice question after GitNexus rated `run_side` CRITICAL, answered as recommended): only the new raw path — `run_side(…, raw=True)`, used by the plant check — runs `go test -json` without `-v` and returns the raw events; every existing caller keeps `-v` and today's output byte for byte. Rejected: dropping `-v` everywhere.*

*G1's last blocker and two build findings, the owner, 2026-12-05 (three multiple-choice questions, all answered as recommended): (1) the narrow check's blocker N1 — a Python re-point may widen an existing import of the support module by exactly the re-pointed names, one import may serve several re-points in one commit, and a whole-module import switches to the support module under the same alias — is fixed with the one-line fixes N2–N6, and G1 then passes with no further review round; rejected: another narrow check. (2) Lane TG-a may edit isRenameMap (wiring.go, HIGH), judgeOtherFiles in compareRenamedSides (renamed.go, HIGH) and compareRewritten (compare.go, CRITICAL) behaviour-preserving: every existing test stays green, compareRewritten only delegates to a new inner function with no skip list, and the schema-1 replay re-proves the old maps; rejected: a reviewed proposal per change. (3) In a literals-only map each listed literal edit is itself an allowed change and anything else still differs, so the Go literal commits can pass; rejected: dropping Go literal edits.*

*Agent count, the owner, 2026-12-05: up to 6 agents at once (raised from 2) — TG-a and TR now, TG-c and TL's first steps once the design note's v6.1 lands.*

*Agent count, the owner, 2026-12-05: up to 10 agents at once (raised from 6).*

*Agent count, the owner, 2026-12-05: up to 15 agents at once (raised from 10), adding rolling blind code reviews of the W1 code as it lands.*

*The exception batch, the owner, 2026-12-05 (multiple-choice questions): (1) counted plants — a fault that fires only on a given call, so an earlier identical call passes — are accepted, as plan.go:80's already is; the seven Go checks that looked unreachable get counted or ordinary plants, run red at their line; rejected: exceptions instead. (2) G8-97's test_toolchain_lines.py:74 and :84 switch from exception to their run-verified data plants; rejected: keeping them as exceptions. (3) The other nine candidates are shown to the owner one by one before approval.*

*The exception batch, the rest, the owner, 2026-12-05 (four multiple-choice questions after each check was shown, all answered as recommended): approved as exceptions — the three Go checks that run only under the test-only `-update` flag (tools/shape/shape_test.go:68; internal/parser/golden_test.go:47, :50); the two Python fixture witnesses test_parity_hash.py:167 and :170; test_parity_hash.py:183 and :184, which an earlier check of the same value catches first; and test_bootstrap.py:288, unreachable because the broken stand-in cannot compile. test_parity_handoff.py:200 keeps its run-verified plant C200 (a tree hash that changes what it hashes).*

*W1 build questions, the owner, 2026-12-05 (three multiple-choice questions, all answered as recommended): (1) the tests table's view `docs/sprints/s1-1c-13-tests.md` holds every row, grouped by row kind: the counts first, then one table per kind with that kind's own fields as columns, rows in the sidecar's order; rejected: one table per lane with shared columns, and counts only. (2) In a Python removal or body change, an import (or a name in one) that nothing in the module uses after the change may be dropped, and the proof prints it; every other import change is still refused; rejected: standard-library imports only, and refusing every import change. (3) A Python module is a test module only when its file name starts `test_`; the drivers' `gate/proofs/drivers/support.py` is a support module like the others (rule 16.7 and §1.2 change in both loaders); rejected: every module under `gate/proofs/drivers` a test module, as built.*

*Plant exceptions and keyed plants, the owner, 2026-12-05 (three multiple-choice questions, all answered as recommended): (1) approved as exceptions — eleven checks that fail only on a missing or unreadable tracked file or a corpus-count floor (internal/parser trivia_test.go:39, :42; golden_test.go:20, :23, :56; corpus_test.go:64, :69 and the added corpusFiles(t) check; tools/shape/shape_test.go:54, :59, :73); (2) approved as exceptions — twenty-four checks that fail only on an OS error in the test's own temporary directory (tools/archcheck archcheck_test.go's cliRoot calls :693, :699, :706, :714, :722, :730, :741, :749, :1402, :1410, :1423, :1435, :1443, :1451, :1459, :1467, :1475, the t.Fatal(err) at :751 and :1425, runCLI at :762 and :1485; breakit_s11c2_test.go:41, :42, :43); (3) keyed plants — a fault that fires only for one input the test feeds (a table row, a file name, a fixture label) — are accepted, as counted plants are; rejected: showing each check one by one, reworking the tests, and whole-fault plants only.* *(Applied by the coordinator, 2026-12-09: tools/shape/shape_test.go:58, the line that takes :54's check after lane G6's body change, is an exception on the same ground.)*

*PR 1's size, the owner, 2026-12-05 (one multiple-choice question, answered as recommended): at W1's end each fix commit is folded into the commit it repairs, so every commit is green, the docs commits are condensed to one per document stage, and the branch is cut at a green commit into two stacked pull requests of at most 100 commits each (PR 1a from main, PR 1b on 1a); `s1-1c-13/integration` is rewritten for this with force-with-lease. Rejected: squashing each lane step into one commit to keep one pull request; splitting now by prefix without the rewrite.*

*Scope and two plant questions, the owner, 2026-12-06 (three multiple-choice questions, all answered as recommended): (1) the sprint keeps its plan — every commit machine-proven and every rewritten test body backed by plants, through W1, break-it, the dry run, W2 and W3; rejected: dropping the plants for body changes, and narrowing the sprint to names and moves. (2) An approved exception carries to the unit that replaces it: a `proof.exceptions` entry may name a `successor`, the after-side unit doing the same check (G4-24's `corpusFiles(t)` replacing the excepted glob check at internal/parser/corpus_test.go:64), and the ledger accepts that added unit; rejected: any exception on an added unit, and a standing ledger finding. (3) G1-1's fcExample check (the root package's test, the unit at :32), which fails only on a missing or unreadable tracked example file, is approved as an exception; rejected: showing the code first.*

*The tests table's format, the owner, 2026-12-06 (three multiple-choice questions, all answered as recommended): (1) a new test file's row has `old_path` null, as a deleted file's has `new_path` null, and the ledger judges it present only from its wave on; rejected: the new path written in both. (2) Every test row is keyed `<old id>><new id>`, so a rename (A>B) and a body change (A>A, or B>B when it lands after the rename) are two rows, each matched to its own map entry; rejected: folding the body change into the rename's row. (3) A row's `pr` is the pull request's label, one of "1a", "1b", "2", "3a", "3b", "4a", "4b"; rejected: the whole number with the half read from the lane.*

### Owner decisions, 2026-12-06 — S1.1c-13 scoped down: the tools frozen, the refactor with what is built

The owner judged the tool building too long and too costly for a refactor of the tests, and asked for the shortest accurate way to the refactor itself, with the accuracy of production code kept. Asked as multiple-choice questions, the recommendation first; every answer as recommended. These change earlier answers of this sprint where they say so; the earlier text stands as written.

1. **The tools freeze.** Each tool lane finished the box it was in and committed only green work; nothing new starts, and the ledger's work stops for good. Changes the 2026-12-06 answer "the sprint keeps its plan" and the same day's tests-table format answers (not built) and exception-successor answer (not built).
   - Rejected: a hard stop that left the Python path, row and re-anchor checks unwired; finishing the ledger.
2. **Body changes keep their drafted plants, run by the lane.** Each body-change and removal commit carries its plant file; the lane runs each plant once against the new test with `gate/bench/mutate.py` and records it caught. No tool enforces plant coverage; the coordinator compares the proof's touched and added units with the plant file and the approved exceptions for every such commit before a pull request goes to the owner. *(Annotated on 2026-12-25: that comparison was never recorded; a machine makes it instead, by the owner's answers of 2026-12-20, "The plant check", below.)*
   - Rejected: dropping the plants; moving the body changes to a later sprint.
3. **PR 1 is squashed by tool area into one pull request** of about ten commits, each passing the commit gate, its final tree equal to the verified tip; the step-by-step history stays on the pushed branch `s1-1c-13/w1-history` until the sprint closes. Changes the 2026-12-05 answer "PR 1's size" (fold, then two stacked pull requests).
   - Rejected: fold and split as decided; merging over the cap as an exception.
4. **A pilot lane replaces the tool break-it and the dry run.** Lane G1 (13 commits) runs first; only what blocks it is fixed; one blind review of PR 1 runs alongside, not as a gate.
   - Rejected: a 15-commit dry run; both stages as planned.
5. **The plan is approved:** 307 refactor commits in five pull requests (PR 2: 82, 3a: 49, 3b: 53, 4a: 66, 4b: 57). Each commit: its proof (`astequal -renames` or `renamecheck`) exit 0, `testlist` under its map exit 0, its plants caught where it changes a body, the commit gate green. Each pull request: every commit's proof and listing re-run by the coordinator from a clean tree, a check that no production file changed, CI at T2 and T4 with the nightly nets job on the branch, a blind architecture and QA review, the owner's merge. A tool changes only for a correctness bug (a wrong refusal or a false pass), with a test that failed first; a commit that needs a feature the tools lack is listed for the owner's consent to defer.
   - Rejected: no other lane before the pilot's result is reported; changing the plan.
6. **The Python row-and-floor check (`rename_rows`) is wired into the proof, then the freeze holds.**
   - Rejected: leaving it to the gate's exact floors and scope check.
7. **The ledger is merged with PR 1 as built,** its header naming the modes that exist; its whole-table mode is not built.
   - Rejected: leaving it out of PR 1.
8. **The tests table is not committed.** At close-out one document generated from it lists every survey finding with its end (fixed by which commit, forwarded, or rejected with the reason). Each commit's map is the record of what it did.
   - Rejected: committing the table unchecked; nothing beyond the maps.

*The Python proof's count edits, the owner, 2026-12-06 (one multiple-choice question, answered as recommended): the Python law-file rule is built to accept a listed integer edit of a row's `min_wants` (in `gate/registry.json` and on its instrument in `gate/law.json`), as the Go proof does, so a Python commit that moves a module between gate rows or deletes one stays provable; one bounded task, test first, after the freeze line. Rejected: deferring those commits; deciding after the Go pull requests.*

*The blind review of the frozen tools, the owner, 2026-12-06 ([QA](../reviews/s1-1c-13-pr1-qa.md); two multiple-choice questions; the first as recommended, the second not): (1) the Python proof's four gaps on the planned commits are fixed now, each with a test that failed first, while the Go lanes run, and the Python lanes start once the fixes are verified — a schema-2 map may rename a test class or method (QA-9), a test move may add the imports its moved code reads (QA-7), a helper another module's unlisted test uses is not exempt in a removal or body change (QA-1), and a listed test method an unlisted subclass inherits is named (QA-2); rejected: deferring the Python half; running it without its proof. (2) The five false passes on code shapes the tree does not hold are fixed now too, alongside the lanes (QA-3, QA-4, QA-5, QA-6, QA-11), and every commit is re-proven with the final tools; not as recommended (a per-pull-request guard now and the fixes within 30 days).*

*The pilot lane's result and three answers, the owner, 2026-12-06 (three multiple-choice questions, all answered as recommended): the pilot (lane G1) made 14 proven commits at about 3.5 minutes each, no production file changed. (1) Within one reshape a directive comment may move between the listed files with the declaration it sits on; a directive added, dropped or changed still differs; rejected: leaving tests that carry a directive in their old file. (2) A helper type whose rename the proof refuses because fmt may print its name keeps its name and is listed for the names backlog (S1.1c-15) — `bkErrWriter` and `bkParkCtx` so far; rejected: exempting test-file types from the rule. (3) In a Python move the old module may drop an imported name only the moved code read and nothing reads after, and the new module may gain one only the arrived code reads, by name within an import statement; any other import change differs; rejected: whole import statements only.*

*The refactor's pace and four answers, the owner, 2026-12-07 (four multiple-choice questions, all answered as recommended): 58 of the 307 commits were made and proven overnight, slowed by nine lanes starving one machine. (1) At most four lanes run at once; a lane proves each commit with the fast proof (astequal or renamecheck), the gate-data checks and its plants, and the CI re-proof runs `testlist` on every push; rejected: four lanes with testlist local, and nine lanes. (2) Five wrong refusals in the tools are fixed now, each test first: a `str.format(**…)` call read as an unread form (it blocks every Python method rename), a copy's new support module judged by the row rule, a class rename and its methods' renames in one map in testlist, a removed test's gate/timing.json entry removed with it, and the plant runner's credit for a failure in a lost subtest, inside a helper's report span on the after side, or on a statement's later line; rejected: evidence instead of fix 5, and working around. (3) Standing rule: a rename one of the proof's safety rules refuses keeps its old name, the rest of its commit goes ahead, and the name is listed for the names backlog (S1.1c-15) with the tool's message; rejected: asking each time *(changed 2026-12-31, [31](#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design): where the refusal is a limit of the tool, an exact put-back counts as the proof)*. (4) tools/archcheck/archcheck_test.go:692 (`runCLI` inside the shared runner of lane G6's body change), which fails only on an OS error in the test's own temporary directory, is approved as an exception; rejected: changing the design.*

*The benchmark plant and the net-id rename, the owner, 2026-12-06 (two multiple-choice questions, both as recommended): internal/event/decode_bench_test.go:186 (BenchmarkScannerValue, finding G8-105) is an exception whose reason records that mutate runs Test functions only and that its plant was run red by hand (before :186, after :185; the output is kept with the sprint record); `corpus` in conformance keeps its name because the leftover scan meets it in the net id `g7a-3-revert-corpus`, and is listed for the names backlog.*

*Four answers on the refactor's way, the owner, 2026-12-08 (four multiple-choice questions; the first not as recommended): (1) finding G3-127 is done in two commits — first the three package-level variables of internal/expr's tests built through `call` become locals of the tests that use them (a body change), then `call` uses strings.IndexByte; not as recommended (forwarding it to the backlog). (2) Each re-anchor commit lands right after the commit that staled its nets: the coordinator reorders it so when assembling a pull request, and CI re-proves every commit; rejected: accepting a short red window. (3) A lane may edit docs/language/checks/test_semantics.py, a test, under its literals map; nothing else under docs/language changes; rejected: leaving it out. (4) PR 1 is squashed by tool area and marked ready for review once the four tool fixes in flight land green; a later tool change comes as its own pull request; rejected: keeping PR 1 open to the end.*

*Finding G3-127, the owner, 2026-12-09 (one multiple-choice question, answered as recommended; changes the 2026-12-08 answer 1): G3-127 is forwarded to the names-and-cleanup backlog (S1.1c-15) — its first step, making internal/expr's package-level test variables built through `call` locals of their test, is refused in both shapes tried because a body change may not change a package-level variable's initialiser (the proof reads initialisers as start-up of the test binary); rejected: a narrower harness rule for variables only listed tests read.*

*The refactor lanes' questions, the owner, 2026-12-09 (multiple-choice questions, answered as recommended unless noted): (1) Up to 8 lanes run at once, with the machine's load watched (the newest lane pauses above a load of 40). (2) After the disk filled, the Go build cache was cleared and the sprint's runs use a cache of their own, cleared when free space drops below 30 GB with no lane mid-proof. (3) Three plant exceptions in lane G3's overflow tests are approved: internal/playback/s3_2c_overflow_test.go:99 and :111 and s3_2c_breakit_test.go:112, each repeating a stream lookup that an earlier line of the same run already made and that fails fatally first. (4) Lane G2's three test names, which differ from the plan because earlier commits changed what the tests check, are kept: TestCloseDuringTrafficReturnsNilAndLeaksNoGoroutine, TestStartRefusesANewBodyThatReturnsANilBody and TestCloseStopsEveryGoroutineAndFiresNoPendingTimer. (5) Finding G8-174 is done with a plant for each of its 19 units; rejected: forwarding it to the backlog. (6) A Python body change may add an import when only the changed bodies read the names it brings (the listed tests and the helpers the proof accepts as changed), and the proof prints it; any other added import is still refused. This changes the 2026-12-05 W1 answer 2 for added imports; rejected: forwarding finding G8-15. (7) Twelve plant exceptions are approved: internal/validate/operands_test.go:303 and :333; internal/parser/fragment_rules_test.go:165, :183, :327, :341 and :347, parseerror_operands_test.go:15, corpus_test.go:60 and :69, golden_test.go:47 and :50, and fragment_research_test.go:118 (each reads only test code, fails only on an OS error over paths the test built, runs only under -update, or follows a fatal check that fails first; corrected on 2026-12-25: the list names thirteen lines, not twelve, and stands as listed). (8) Five added units that no plant can reach and no exception can name (internal/parser/corpus_test.go:60, parseerror_operands_test.go:15, and trivia_test.go:35 in three tests) are listed in the sprint record; rejected: a tool change. (9) Finding G8-124 is done with a new helper for the two tests that check messages, the parser's shared parse-error check unchanged; rejected: changing that shared check (about 53 plants, over the 30-plant limit) and forwarding it.*

*The tool changes after PR 1, the owner's 2026-12-08 answer 4 applied by the coordinator, 2026-12-10: the proof fixes the refactor lanes needed after the four fixes of that answer land in their own pull request (branch s1-1c-13/tools-2, stacked on PR 1), and the refactor pull requests stack on it.*

*Two answers on the refactor's tools, the owner, 2026-12-10 (multiple-choice questions, answered as recommended): (1) In a move of tests between packages, a package-level variable the move brings into a package (a moved one, or a copy the package did not hold) leaves the before/after comparison of start-up order, so the variables already in each package keep their order exactly, and the arriving variables must initialise in the destination in the order they had in their source package, in a destination test package that is new after the commit too; rejected: ignoring the arrivals' order, and keeping the refusal (which blocked every planned move into conformance/scenario). (2) Four plant exceptions in lane P5's parity hash driver test are approved after the owner read each line: gate/proofs/drivers/test_parity_hash.py:167 and :170 check the test's own file setup with only test code before them; :183 repeats run A's check of the same tree child's first line at :150; :184 is the line parity decides from, so a digest equal to the pin fails the gate check at :176 first.*

*Lanes split by pull request, the owner, 2026-12-10 (one multiple-choice question, answered as recommended): the serial lanes run one lane per pull request in parallel, and the shared gate data files are merged when each later pull request is rebased; rejected: one serial lane each. Up to 10 agents run at once when there is parallel work, with the load watched. (Applied by the coordinator: W2s runs as three lanes, for PRs 2, 3a and 3b; W3s's PR 4b part builds on its PR 4a part (the gate/tests directory and the runner tests' renames made there), so W3s runs its PR 4a part, then its PR 4b part, with PR 4b stacked on PR 4a as the plan's cut has it.)*

*The refactor's later answers, the owner, 2026-12-10 (multiple-choice questions, answered as recommended): (1) In a move of tests between packages, a start-up data builder the moved code never reaches may stay behind only if its start-up has no side effect: it writes no shared variable, starts nothing, and calls only test code and a short pinned list of known-pure standard functions; rejected: a shared-state rule, keeping the refusal. (2) Package variables whose start-up has no side effect and reads no other package variable may change start-up order, so a test file can be split by topic; rejected: keeping the data in the old file, forwarding the split. (3) After a blind review found that staying variables keep their order but not always their values, a variable a move brings in starts after every variable that stays in the destination, and a departing one must have started after every variable that stays in the source; rejected: refusing only risky interleaving, keeping the rule. (4) Plant exceptions approved: internal/parser/trivia_test.go:26 and :31, corpus_helpers_test.go:18 and :23, corpus_test.go:60, golden_test.go:23, :47, :50 and :56, and trivia_test.go:27 (each fails only on a missing corpus file, an OS error, or under -update); gate/runner/tests/test_aging.py:529 and test_known_issues_pin.py:195 and :197 (each fails only on git's own exit status or a file git no longer tracks). (5) The Go lanes come first, with up to 10 agents at once when there is parallel work and the load watched. (6) A pull request over 100 commits is split into stacked pull requests without asking the owner.* *(Applied by the coordinator: in (3), a moved variable whose start-up has no side effect may start anywhere, since it cannot change a staying variable's value; lane P4's plants P4-8 #14 to #16 and P4-11 #5 are keyed plants under the 2026-12-05 ruling; PR 3a and PR 3b stack on PR 2, because their moves take tests out of packages PR 2 renames, and PR 4b stacks on PR 4a, as the plan's cut has it.)* *(Superseded on (3)'s note by the owner's 2026-12-13 answer (1): a moved variable with no side effect may start anywhere only when it also reads nothing a start-up writes, or the same writers run before it on both sides.)* *(Superseded in part by the owner's 2026-12-15 answers "Start-up effects ruled out", below: with no start-up effect in cep's Go code, (1) has no builder left to judge, (2) asks only whether the variable reads another package variable or makes a call the proof cannot follow, and (3) is dropped with its notes.)*

*Three answers on the move proof's start-up rules, the owner, 2026-12-13 (multiple-choice questions, answered as recommended): (1) An arriving variable that reads nothing and does nothing may land anywhere; one that reads a variable some start-up step writes is accepted only if the same writers run before it on both sides, otherwise refused; rejected: refusing any reading arrival, keeping rule (3) as is. (2) The packages each test binary imports (a package's test binary: the package and its test packages, with transitive imports) are compared before and after a move, which is refused when the set changes and an added or removed package has start-up work (an init function or a variable with a start-up effect); rejected: refusing any import change, accepting the risk. (3) Moving a variable with a start-up effect is refused unless no test stays in the source's binary and none already runs in the destination's, so nothing can observe the change, and the refusal names the effect; rejected: always refusing, accepting the risk. (4) Fresh memory a start-up builder hands to a test-file helper or a pointer-receiver method, which the tool counts as a shared write (an over-refusal), is forwarded to S1.1c-15; rejected: fixing it now (function summaries).* *(Superseded in part by the owner's 2026-12-15 answers "Start-up effects ruled out", below: (1) is dropped, since no start-up writes a variable; (2) now matters for library packages only, and also compares their start-up order and a moved test's old and new binaries; (3) is left with flag registration, the one start-up effect still allowed.)*

*The Python lanes' questions, the owner, 2026-12-13 (multiple-choice questions, answered as recommended): (1) Helpers that several Python test modules share move to `support_<topic>.py` modules, so that no test module imports another; rejected: turning the cross-import check on with the remaining imports (about 12) as temporary exceptions, and leaving the check off this sprint. (2) The Python proof's gaps that block these lanes are fixed, each test first with a blind review, and the lanes finish in full: a deleted module's main guard and `del` statements, an import alias in the form ruff writes, and the comparison of lambdas are handled, and the search for a name in strings leaves out docstrings only (changed on 2026-12-15, below: only an exact name counts); rejected: fixing only the main-guard and `del` gap and forwarding the rest with the cross-import check to S1.1c-15, and stopping the lanes with what was proven. (3) The Python proof may accept a move that adds gate rows running a test, never one that removes a row, since an added run loses no check; `test_install.py` is the home of the archive tests that need it; rejected: a new test module outside the `pyfloor` row, and leaving the tests where they are. (4) `gate/bench/testledger.py`'s path constant is edited in the commit that renames `test_rows_py` to `test_rows_pytests`, so the constant never names a missing file; rejected: keeping the name `test_rows_py`. (5) The check labels of `docs/language/checks/test_semantics.py` take their words from each check's own description, and the five RT ids that living documents cite stay; rejected: dropping the ids only, which leaves bare section numbers, and forwarding the labels to S1.1c-15. (6) Finding G8-92's plant exception is approved for the line that checks the tar fixture's own layout (`whole[2 * BLOCK : 2 * BLOCK + 15] == b"demo/bin/second"`), which reads only test code; rejected: dropping that half of G8-92.*

*The late Go reviews, the nets test and the build cache, the owner, 2026-12-13 (multiple-choice questions, answered as recommended): (1) Every finding of the two blind reviews of the late Go commits (ARCH-L-1 to -9, QA-L-1 to -8) is fixed now, the plant-heavy ones included; playback's error-semantics tests that use only the runtime move to `internal/runtime`, and the import rules drop runtime's test import of plan, which its production imports already allow, with the rules' note extended; rejected: fixing the small ones and forwarding the plant-heavy ones, and forwarding all. (2) The test of the real nets list checks that the check is fast and reaches a verdict, and its name says so; whether a net is stale is the `nets-anchors` row's to say, because a rename leaves a net stale until the next commit re-anchors it; rejected: folding each rename and its re-anchor into one commit, which would change the 2026-12-08 answer 2, and keeping the strict test with its red on the commits between as an expected exception. (3) The sprint's Go build cache is cleared now and again before a wave whenever it passes about 40 GB; rejected: clearing it once, and the owner clearing space.*

*Start-up effects ruled out, the owner, 2026-12-15 (multiple-choice questions, answered as recommended): the fourth round of review on the move proof's start-up rules found six more false passes (RR2-1 to -6), so the cause is removed instead of judged. (1) A gate check keeps cep's Go code, production and tests, free of init functions and of package variables whose start-up has a side effect; registering a flag and building a plain value stay allowed. The move proof keeps only the simple checks: variable order, a moved test's old and new linked packages, and library packages with start-up work. Rejected: patching the proof again, an architecture review first, and accepting the remaining risk. cep has no init function. (2) The move proof checks the rule itself on both sides of a commit, since the gate may never have judged either; rejected: trusting the gate's row. (3) The gate and the proof share one new, strict judge: what it does not recognise is an effect, and it follows calls into other packages, libraries included, from their source, with code it cannot read counted as an effect (asked because the proof refused two real moves, W2s-2 and W2s-21); rejected: reusing the proof's own judge, approving the two moves as exceptions, and listing `reflect.TypeOf`, `fmt.Errorf` and `lexer.MustSimple` as pure. (4) The rule has no exemptions; rejected: a per-line exemption. (5) A move is refused when a moved test, or a helper it calls, writes at run time a package variable that another test of the source or destination binary reads, and equally when a test that stays writes what the moved test reads; TestMain is judged as harness; rejected: leaving run-time writes out of scope, and covering the first direction only. (6) What the rule found in the real code, answered in the evening: `participle.MustBuild`, `lexer.MustSimple` and the options they take go on the allowed list, each with its reason and a planted proof (rejected: building the grammars lazily, a production change); a call through a package-level function variable is followed when no code reassigns it or takes its address, with a planted proof for a reassigned one (rejected: rewriting `ldArrS` as a function); `v2EditableFields` in `tools/astequal/rmapcheck.go` is written as a literal (rejected: allowing `slices.Concat`); and the rule's planted proofs extend archcheck's driver and instrument (rejected: a Go test as the only proof). (7) `reflect.TypeOf` and `(reflect.Type).Elem` go on the allowed list with a planted proof, which clears W2s-2, W2s-21 and W2s-68; with (6), this allows two of the functions whose listing (3) rejected, because following their source did not clear them; rejected: forwarding the three moves.* *(As built: `Elem` is allowed only directly on the result of `reflect.TypeOf`, or on `Elem` of one, because a type that embeds `reflect.Type` can carry an `Elem` of its own.)*

*The Python proof after pull requests #92 and #93, the owner, 2026-12-15 (multiple-choice questions, answered as recommended): (1) A string counts as a read of an import only when it is exactly the name or a dotted path ending in it, the form `getattr`, `importlib` and `globals` take; a word in prose does not count, because it refused most safe drops; rejected: keeping the any-word rule. (2) Four more gaps are fixed with those of 2026-12-13, test first, with one blind review for the set: edits inside strings only, reads through a module alias after a move, a new package's `__init__.py`, and a map kind for docstring-only changes; rejected: fixing only the alias reads and the `__init__.py`, and forwarding all four. (3) The blind review of #92 ended after its merge and found four blockers (QA92-1 to -4), none met by a real test: they are fixed forward on `main`, test first, with a blind re-review; rejected: reverting #92, and recording them as known issues. (4) A body change may again add a from-import of a module outside the repository (QA92-5), as the 2026-12-09 answer (6) allows, when it binds no test class and no name unittest reads itself (`setUp*`, `tearDown*`, `load_tests`, any dunder) and only the changed bodies read it; rejected: keeping the narrower refusal. (5) The re-review found six more false passes (QA93-1 to -6) and an open question on names computed at run time (QA93-7), so the patterns are banned instead: a gate check refuses, in cep's Python test and support modules, indirect access to a test module (by a name in a string, through another module, by `vars`, `dir`, `sys.modules` or `getmodule`, or by a computed import), star and relative imports, and module-wide setup in any form, with the few real cases listed by name; the proof checks the rule on both sides and stops guessing from strings, which changes (1) and also settles the over-refusals of QA93-8; rejected: patching the proof again, and accepting the risk. (6) #93 merges now, and the owner consents to forwarding its blockers QA93-1 to -6 to the pull request that brings the ban; rejected: holding #93. (7) With the ban, a string is plain data and never a read, which ends answer (1): the gate refuses the calls that could turn a string into a name, and counting strings kept 222 of 1,529 imports from being dropped; rejected: counting both. (8) The ban also refuses a test that reads its own module's name or docstring and a function that changes a module-level value, since a move would change either silently; cep's tests do neither; rejected: writing them down as known limits. (9) The gate refuses a string that holds an import of a real test module, such as the text of a `python -c` program; rejected: a known limit.*

*The order of the work and the agent count, the owner, 2026-12-15: (1) The Go merge path comes first (the Go proof's re-check and review so that #90 can merge, the review fixes for PR 2 and then PRs 3a and 3b, then #85 to #87), and the Python proof and its lanes follow (a multiple-choice question, answered as recommended); rejected: one agent on Go and one on Python, and Python first. (2) Up to 8 agents run at once, the owner's last word that day after 2 and then 4; it replaces the 10 of 2026-12-10.*

*Tests that depend on each other, #90's merge and two Python questions, the owner, 2026-12-16 (multiple-choice questions, answered as recommended unless noted): (1) No Go test may depend on another, and this is shown by running them: a nightly gate row runs every Go test alone and every package in random order with fixed seeds, and the proof of a refactor commit does the same for the packages it touches, on both sides. The check of run-time writes to shared package variables stays as a second net and is no longer the guarantee, since the blind review of #90 found many writes it misses (QA90-1, -2, -8). Measured first: 1,883 tests of 23 packages alone and five shuffles of each package, no failure. Rejected: teaching the check each missed form, and running the tests without the check. (2) #90 merges once the second half of its blind review finds nothing that touches cep's real code; the owner consents to forwarding its open findings (QA90-1 to -7, -9 and -10) to a follow-up pull request that starts at once. Compared on the 112 cases of all the reviews, #90 refuses 21 wrong commits that `main`'s proof accepts; it accepts 10 that `main` refuses, 2 of them on purpose and 8 that `main` refused only because its start-up order rule also refused good moves. Rejected: closing every finding first, and merging before the review's second half. (3) The gate refuses a string that holds an import of a real test support module too, as it does for a test module (not as recommended); this widens the 2026-12-15 answer (9) on the Python ban; rejected: the proof counting such a string as a read, and a written limit. (4) `test_rows_race` and `test_rows_race_timeout` stop importing `RaceRow` from `test_rows_go`: its shared part moves to a support module once the ban's proof changes are in, and it comes back to the owner if the proof refuses it; rejected: a listed exception, and a body change of 43 tests (about 60 plants, over the limit of 30).*

*#90's second half and the order of the Go merges, the owner, 2026-12-16 (multiple-choice questions, answered as recommended): (1) #90 merges now. The second half of its blind review found nothing that touches cep's real code, but seven more ways in which a made-up commit could fool the proof (QA90-13 to -19); none occurs in the sprint's 236 recorded changes, and the worst, QA90-13, was on `main` already. The owner consents to forwarding all seven to the follow-up pull request, each with a test that fails first. Rejected: fixing QA90-13, or all seven, in #90 before its merge. (2) #98, which holds no move between packages, merges once its re-proof is green; #85, #86 and #87, which hold the nine moves, wait until QA90-13 is fixed and all nine pass the fixed proof. Rejected: holding all four until every gap is closed, and merging them on the reviewer's one-off comparison alone. Met the same day: the nine moves pass the fixed proof, and a copy of one with a swapped slice bound is refused.*

*#100's findings and the last history names, the owner, 2026-12-16, later the same day (multiple-choice questions, answered as recommended unless noted): (1) and (2), #90's merge and the order of the Go merges, are recorded in the paragraph above. (3) All twelve findings of #100's review (QG2-1 to -12) are fixed before it merges, then one short check of the fixes (not as recommended); rejected: the eight that matter, and the two urgent ones only. (4) The test names that still tell sprint or review history are all renamed by hand first, with a reviewer's check where the proof refuses a rename, and the naming rule then goes on with no exceptions (not as recommended; changes the earlier ruling that a refused name waits for S1.1c-15); rejected: a short list of exceptions, and leaving the rule off until S1.1c-15.*

*The last merges, the open survey findings and the file names, the owner, 2026-12-17 (multiple-choice questions, answered as recommended unless noted): (1) #99 merges now and the owner consents to forwarding its one blocker, QB99-1 (a changed helper is accepted although an unlisted test reaches it; on `main` already, met by no real commit), to a follow-up pull request before the sprint closes; rejected: fixing it in #99 first, and fixing all ten findings first. (2) Of the 139 survey findings with no recorded end, the 33 rated should-fix are fixed in this sprint and the 106 rated later stay on one list that every S4.x sprint picks from until it is empty (not as recommended); rejected: fixing only those that mislead and forwarding the rest to S1.1c-15, and fixing all 139 now. (3) The 44 test files whose names the file-name rule refuses are put right: the badly named ones renamed, the misplaced ones moved, 13 topics approved, a support module allowed a module's name, and the check switched on; rejected: approving topics for every name as it is, and forwarding to S1.1c-15. (4) All eleven findings of #100's second check (QC-1 to -11) are fixed in #100, the seven that `main` has too among them (not as recommended); rejected: fixing the four new ones and listing the other seven. (5) Two findings are rejected with their reasons: G8-17's two install tests stay, since one uses an archive whose link leaves its directory, which no test beside them does, and G8-163's recorder doubles in runtime stay, since the runtime treats them differently; rejected: merging them, at about 107 checks to prove again. (6) The 30 plant exceptions of the should-fix commits are approved, each with its reason in its map: W3s-117 (2, listed for both sides), W3s-127 (1, for both sides), W3s-128 (11), W3s-129 (4), W3s-137 (4), W3s-138 (3) and W3s-150 (2); rejected: dropping W3s-128's tidy-up with its 11.* *(Widened on (2) by the owner's answers "The order after this sprint, the list of 106 and two last changes", below, (2): every later sprint picks from the list too, not only the S4.x sprints.)*

*The rules for test names before they go on, and the ends of the last findings, the owner, 2026-12-17, later the same day (multiple-choice questions, answered as recommended unless noted): (1) The naming rule's word list is widened before #105 merges: "sprint" with a number anywhere in a name, and in a test file's name the words fix, fixes, review, reviews and round with a number; rejected: the number form only, and the list of 2026-11-20 as it was. (2) `q2` leaves that list and a test file may carry its own directory's name, so that the pattern engine can name its states q0, q1, q2 and have a `pattern_test.go`; this changes the 2026-11-20 decision 5 on `q2`; rejected: allowing `q2` in `internal/pattern` only, and keeping both strict. (3) The topics `go_rows`, `coverage` and `api` are dropped and their files renamed for the gate rows they prove, because a topic counts in every directory and these let badly named files through; `go_rows` had been approved as a fourteenth topic an hour before; with (2), `astequal` goes too, so the list ends at 133; rejected: dropping all ten that better file names could replace, and keeping all fourteen. (4) Of the 33 should-fix findings, G8-116 ends rejected (the document checker stays with the parser's tests, as decided on 2026-12-04) and G4-206's two names the proof refuses, `rgCount` and `rgState`, go to S1.1c-15; rejected: renaming the two by hand, and moving the checker. (5) G8-88, about the two install tests G8-17 keeps, stays on the S4.x list (not as recommended); rejected: closing it for G8-17's reason. (6) A S4.x sprint takes the listed findings of the directories it touches first, then others if there is room; rejected: a fixed number a sprint, and both.* *(With the owner's answers "The order after this sprint, the list of 106 and two last changes", below, (2), the list's rule goes on after S4.2: every later sprint picks from it too.)*

*The proof tools' last findings and where they stop, the owner, 2026-12-17, in the evening (multiple-choice questions, answered as recommended unless noted): (1) All seven findings of #108's blind check (QE-1 to -7) are fixed in #108 (not as recommended); rejected: fixing the four that can happen by accident or are new, and merging first. (2) All nine findings of #100's last blind check (QD-1 to -9) are fixed in #100 (not as recommended); rejected: fixing the five the last rewrite brought, and merging only the nightly order check. (3) After these fixes neither tool gets another blind check: it is finished when every case the checkers ever found is judged right and every real commit passes, 249 for Go and 187 for Python; rejected: one last short check each, and checking until a check finds nothing. (4) The about fifteen older findings on the two tools are fixed now too, the first of them QA-8, a map for tests that lets a text in production code change (not as recommended); rejected: doing them first in S1.1c-15, and leaving them as limits. (5) The older findings that only contrived code reaches are fixed as well: QB99-4, -8 and -9, the rest of QA93-10 and QA99-8, and QA90-20's `race` build tag (not as recommended); QAL2-10 and ARCH-P-14 concern merged commits and are closed; rejected: listing them all as written limits. (6) The eight findings on stopping the gate's programs (R1 to R6, QA94-4, QA92-11) go to S1.1c-15, and the stop that is lost while Python frees an object is a known issue until then (S1.1c-13-1); rejected: fixing the lost stop now. (7) The test of a closed runtime calls every entry point in one order and then in the reverse, which keeps the 2026-12-13 answer that QA-L-4 is fixed; rejected: keeping the one order. (8) ARCH-P-8 to -13, weak names and copied helpers in the gate's Python tests, go to S1.1c-15; rejected: the S4.x list, since the pattern engine's sprints seldom touch the gate. (9) The two plants of P3-4 that are switched on by the thread count (QA-P-2) are reworked, so the 2026-12-05 rule, that a plant may depend only on an input the test gives, stays as it is (not as recommended); rejected: accepting both.*

*The order after this sprint, the list of 106 and two last changes, the owner, 2026-12-17, later in the evening (multiple-choice questions, answered as recommended unless noted): (1) The small CI sprint after S1.1c-13, S1.1c-16 (the Linux jobs on the project's Mac, and a summary step that turns green when only a failed job is re-run; about 5 points), goes "Before the pattern engine, S4.1": one sprint runs at a time, and the pattern engine's pull requests already have both fixes; rejected: "Between S4.1 and S4.2" (during S4.1 every dropped job still means running the whole CI again), and "Beside S4.1" (it breaks the rule of one sprint at a time, so it would need the owner's exception). (2) The findings of the list of 106 that are left after S4.2: "Every later sprint picks too", so the rule that every S4.x sprint picks from the list until it is empty goes on after S4.2 (not as recommended); the plan has only two S4.x sprints, and 73 of the 106 are in the gate's code, which the pattern engine seldom touches; rejected: "They go to S1.1c-15", and "S4.2 must empty the list" (S4.2 is full at 13 of 13 points, so it would have to be split). (3) `TestHandleReachesNoModel`, which should show that a deployed app's handle cannot reach the engine's internal model but stops at the list of running apps and looks at nothing inside it, is completed "Now, before this sprint closes" (not as recommended); no fault in the engine is known from it; rejected: "In S4.1", and "The backlog". (4) The case labels in two tests of the proof tools that still look like finding numbers, such as 'P-E4', are renamed "Now, in #100 and #108": `tools/astequal/tokenrule_test.go` in #100 and `gate/bench/tests/test_rename_strings.py` in #108 (not as recommended); the naming rule does not read labels, so nothing was red; rejected: "S1.1c-15", with the other kept names. Left for S1.1c-16's plan check: which Linux jobs stay on GitHub's `linux-amd64` machines, since the Mac is arm64 (proposed: at least `test` and `determinism`).*

*Unsafe through reflect, and where the list of 106 starts, the owner, 2026-12-18 (multiple-choice questions, answered as recommended unless noted): (1) The model-check test of #110, `TestHandleReachesNoModel` in `nomodel_test.go`, now on `main`, reads the runtime's app list through `reflect.NewAt`, a reflect call that does what `unsafe` does; ADR-0015 bans `unsafe` everywhere (GR-24), but the gate checks only the `unsafe` import, so this use slipped past it, and the next one would too. "Remove it with a test helper": `internal/runtime` gets a small accessor that hands the test its app list, so the test needs no reflect trick, and production gains a function that exists only for that test (not as recommended); rejected: "Allow, but make the gate see it" (record this one use, and add a lint pattern that flags `reflect.NewAt` and `UnsafePointer`, so every future use needs a line-level waiver saying why), and "The ban is about the import" (ADR-0015 would ban only `import "unsafe"`, and reflect tricks would be fine). (2) S1.1c-16, placed before S4.1 the evening before, does not pick from the list of 106: "No, the list starts at S4.1", so it stays a pure CI sprint (not as recommended); rejected: "Yes, from its own folders" (the listed findings in the folders it touches anyway, `gate/ci` and the workflows). The plan's wording above S4.1's card, every sprint from S4.1 on, already says this.*

*The Python move proof's cases, the lint guards, set-up removal and reads at load, the owner, 2026-12-18, later the same morning (multiple-choice questions, answered as recommended unless noted): (1) 19 cases of #108's Python move proof needed a ruling: 5 refused that should be accepted (q7-15, q8-1, q8-4, qa93-p1-49, q5-8: safe moves refused, so a person must read or split the commit); 1 accepted that should be refused (pyban-attack-119, `support_b.use().append(1)`: a change that could slip through); 6 refused shapes that bind a test class (the `TestCase` from-imports, and a class moved with its `+=` table), proposed as documented limits; and the rest behaving rightly already or needing only a case or message fix. "Fix all six now": #108 fixes the tool so that q7-15, q8-1, q8-4, q5-8 and qa93-p1-49 are accepted and pyban-attack-119 is refused; qa93-p1-31, -32, -34, -35 and pyban-attackb-12 (from-imports that bind a test class or base) and qa99-cli5-3 (one binding per name is the way round) are documented limits; the rest are set as proposed, eight cases where the question counted seven: pyban-attack3-23 to -26 and pyban-attack4-18 accepted; qa99b-v4-13 accepted by the proof and refused by `testlist`'s run, so right for the gate as a whole; qa99b-safe-3 accepted, its map rewritten to the current schema; new-qa92_10-1 refused, with the question about its message noted. The owner's stop rule for the tool, every case the checkers ever found judged right, is taken strictly; rejected: "Fix the miss, list the rest" (#108 fixes only pyban-attack-119, and the 5 safe refusals become documented limits for S1.1c-15), and "All as they behave today" (all 19 recorded as limits, and one known way for a weakened test to pass stays open). (2) #112 removes the reflect trick and adds a test-only accessor, `AppListForTest`, to `internal/runtime`; nothing in the gate stopped either from coming back or spreading: a later `reflect.NewAt` would pass the `unsafe` ban unseen, and engine code could call `AppListForTest`, reading the runtime's state without its locks. "Guard both": `.golangci.toml` gets a `forbidigo` pattern that flags `reflect.NewAt`, `Value.UnsafePointer` and `Value.UnsafeAddr` in every file, tests included (`[unsafe]`), and one that flags `AppListForTest` outside `_test.go` files (`[testonly]`); neither turned anything red when added, and both reached `main` with #112; rejected: "Only the reflect pattern" (engine code could still call the test accessor), and "Neither, comments only" (the gate would not see the next unsafe-like reflection or misuse of the accessor). (3) Two of #108's cases, qa99b-v1-10 and qa99-new99-7, remove a set-up method (`setUp`, `asyncSetUp`) from a test class that stays, while a test the commit does not list still runs that set-up; the proof refused them, and the case set expected acceptance. "Build the rule to accept them" (not as recommended): the proof is taught to show that nothing the set-up did (write files, patch things, call `super().setUp()`) is read by an unlisted test, and accepts when that holds; it is hard to get right, with a real risk of a false pass; rejected: "Refuse; a documented limit" (the refusal stands, and the way round is to list every test that ran the set-up, or to split the commit). (4) #108's `testreach` row refuses a test module that calls certain functions as it loads; review finding QA99-11 listed 8 of them as false refusals, and the fix accepts 3 (`os.cpu_count`, `platform.system`, `timeit.default_timer`). The three it kept refused, `pickle.loads` and `dumps` (they import whatever module the bytes name), `inspect.signature` (shown to read other modules' values, and to import with `eval_str`) and `random.Random` (drawing changes shared state the rule cannot see): "Keep refused, as limits", documented limits with these reasons; a test module that needs one calls it inside a test, not at load; rejected: "Accept them as the review said" (each has a shown way to read or change what another module sees). (5) The same row accepted reading a file's content at load (`open` for reading, `tomllib.load`) but refused `os.listdir` and `shutil.which` at load, though both kinds read the file system, which something that runs earlier could change. "Refuse both kinds" (not as recommended): a test module may not read the file system as it loads, so `open`, `tomllib.load`, `os.listdir`, `shutil.which` and the reads of `pathlib.Path` and the like are refused at module load; the way round is to read in a test, `setUp`, `setUpClass` or a function a test calls; the sprint's earlier commits that held such reads are pinned as past sites of the rule, each to its file's exact texts at those commits; rejected: "Accept both kinds alike" (within one run the files are the same for every module, and the gate's test-hygiene rows catch tests that leave files behind; a product import that creates files as it loads would go unseen), and "Leave them different, documented" (a known inconsistency reviewers would keep flagging).*

*The final proof's 20 commits, the owner, 2026-12-18, at midday (multiple-choice questions, both answered as recommended): the sprint's final proof re-proves every merged commit. (1) 18 merged commits cannot be proven by a rename map: 8 renames done by hand (7 Go from #104, 1 Python from #105) and 10 deliberate test changes from review fixes (#99, #102, #103, #106). Each touches only test files, plus one comment and one `law.json` path; for example, 24a10c40 renames `qaCounted` to `countedBody`, and with `qaCounted` put back the file matches the commit before it exactly. "Re-check each in the proof": for the 8 renames the proof puts the old names back and requires an exact match with the commit before; for the 10 it checks that only test files changed, and logs the pull request and the reason; so a machine re-checks them on every run, and each pass has a stated reason; the list of 18 lives in the proof's own script, which is not kept, and is also written into the sprint record; rejected: "Named list with reasons" (the proof skips the 18 by name and nothing re-checks them), and "Record as unproven gaps" (the stop rule, every real commit passes, would not be met). (2) Two merged rename maps, W3s-190 and W3s-191, became wrong when a later rebase of their pull request added two gate rows ahead of the rows they point at: W3s-191 says row 36's floor goes from 19 to 20, but at that commit row 36 is the determinism row and the proofs row is 38; `main` is never rewritten, so the maps cannot be fixed in place. "Prove with corrected maps": the proof builds a stand-in commit, the real commit with only the map's row numbers corrected (+2), on the same parent, checks that the map is the only difference, and runs the full move proof on it; the proof runs on a stand-in, not on the literal commit; rejected: "Hand-check like the renames" (the move proof's own checks, its scope and test list, would not run on them), and "Record as unproven gaps" (the stop rule would not be met for two commits).*

*The Python proof tools after the architecture review, the owner, 2026-12-18, in the afternoon (multiple-choice questions, both answered as recommended): the [blind architecture review of the Python proof tools](../reviews/s1-1c-13-python-proof-architecture.md) on `main` @ 3bccc08e found AR-1 to -10. (1) The `testreach` row judges reading the clock as a test module loads unevenly: `STARTED = time.time()` at the top of a test module is refused, but `STARTED = datetime.datetime.now()` is accepted, and `timeit.default_timer()` is refused at load though the morning's answer (4) recorded it as allowed (AR-2). "Accept the clock": `time.time`, `monotonic`, `perf_counter`, `timeit.default_timer`, `datetime.now` and `date.today` are all accepted at load, as the morning's answer took `timeit.default_timer`; a clock read changes nothing another test sees, and no test can change the clock before modules load; `uuid4` and `random` stay refused; rejected: "Refuse the clock" (`datetime.now` and `date.today` refused too; it reverses part of the morning's answer), and "Leave as it is" (an inconsistency, and the code disagrees with the recorded answer). (2) The Python move proof and the test-list proof (`testlist`), about 22,000 lines, are not gate rows: no workflow on `main` runs them, and no planted check would notice if they broke (AR-9). The review also found that `testlist` does not re-run the tests that read a changed data file such as `gate/registry.json` (AR-4), that a missing registry skips the row checks (AR-5), two structural cleanups (AR-7, AR-8) and the past-site table to drop after the final proof (AR-6). Later sprints that fix the survey's naming findings would use these tools. "Keep them live and guarded": AR-4 and AR-5 are fixed now; a T4 check runs each tool on one good and one bad commit; the `testreach` floor is raised; the past-site table is dropped after the final proof, and the commit that proof used is tagged; AR-7 and AR-8 go to S1.1c-15; rejected: "Retire to a tag" (code on `main` that nothing checks can break silently), and "Remove them from main" (a large deletion; restoring them later costs work). The final proof found one more hand rename of the same kind as the eight, cf5520f1 (#104, the environment variable `BK_CHILD` renamed `RUNTIME_TEST_CHILD`), re-checked like them by putting the old name back, so the commits re-checked by rule are 19 (9 put back, 10 test-only) plus the 2 corrected maps. (Annotated the same night: the good-and-bad-commit checks sit beside each tool's own tests, `test_renamecheck_cli.py`, the new `test_testlist_commits.py` and astequal's Go tests, which run at T2 to T4; the gate's teeth and naming rules refuse a planted driver for tools that are no gate row; #115, a3b26e10.)*

*testlist's cost after AR-4, the owner, 2026-12-18, at night (a multiple-choice question, answered as recommended): AR-4's fix makes `testlist` re-run every Python test that may read a data file the commit changes. It is complete, but nearly every test module names `gate` in a string, so a commit that touches `gate/registry.json` re-runs about 220 modules per side, and every rename commit re-runs at least 54 more, because its new map file sits in a folder the proof tools' own tests read. For example, W3s-83, which changes `law.json`, would take about an hour per side instead of about a minute; for the final proof's 447 map commits that adds about 130 runner-hours, run one at a time. "Complete, made fast": the complete reader rule stays, `testlist` runs a side's Python modules several at once, as the gate's own test rows do, and the final proof is split into more shards (it became 120); rejected: "Complete except the maps folder" (a test that reads the maps folder, such as a pin on how many maps exist, would not be re-run per commit), and "Forward AR-4 to S1.1c-15" (the gap stays open). The owner also asked that compute-heavy runs go to GitHub CI as throw-away build jobs, not to the local machine.*

*The sprint's leftover branches, the owner, 2026-12-18, at night (a multiple-choice question, answered in the owner's own words): at the close-out the sprint leaves 150 local branches, 122 worktrees (about 5 GB) and 34 branches on GitHub: old lanes, review branches and throw-away re-proof branches such as `reproof-88` or `pr2`. Their work reached `main` in other forms after rebases, so git cannot match them commit by commit, and `main` needs nothing in them. The owner's answer: "don't delete anything yet. delete right before we start the next sprint". Offered: "Delete all, keep a private bundle" (recommended: after G5, every sprint branch saved into one local git bundle, then deleted locally and on GitHub, and the worktrees removed), "Delete only the throwaway ones" (the re-proof and timing branches and their worktrees) and "Keep everything".*

*The final proof's four testlist refusals, the owner, 2026-12-19, in the morning (a multiple-choice question, answered as recommended): `testlist`'s stricter rule (AR-4) now re-runs the gate's own tests that read data files, and the final proof found 4 commits it could not pass. Each is explained, and no test was lost: (1) 22e5f281, a subtest made from a `gate/timing.json` entry went because the commit removed that entry together with its Go test, which the map lists as removed; (2, 3) d87a5280 and 9944aa50, a gate test was red for 6 commits in the middle of #105 (a renamed file left the topic `go_rows` with no file) and green again at 3f404c5e in the same pull request; (4) 22b013fa, a gate test was red for one commit in #107 (the law's counts trailed a driver move) and green at the next, #107's head. CI ran only each pull request's head, so none of this was seen. "Prove them over the span": for a test red in the middle of a pull request, the proof runs `testlist` once over the whole red span, from the last green commit to the one that turned it green, with every map in between, and the same tests must exist and pass at both ends; each commit in the span passes its own move proof. For 22e5f281, `testlist` learns that a subtest keyed by a test the map removes goes with that test (#118). Only the flagged commits run again. Rejected: "Re-check by rule, like the 21" (weaker than proving the span), and "Record them as known gaps" (the rule that every real commit passes would not be met).*

*#105's red span, the owner, 2026-12-19, later the same morning (a multiple-choice question, answered as recommended): the span works for #107, whose red span holds only a count fix. #105's (0a3592d9 → 3f404c5e, 7 commits) also holds 3 commits that add or replace tests on purpose, so `testlist` over it would report those tests as gained or lost. Its two refactor commits, d87a5280 and 9944aa50, are red only because a renamed file left the topic `go_rows` in `gate/testtopics.json` with no file, which 3f404c5e later removed. "Stand-in with the later fix": each of the two is proven on its own, on stand-ins whose red sides carry the one change #105 made later, the `go_rows` line removed from `gate/testtopics.json`; the proof checks that a stand-in differs from the real commit by that change only, then runs the usual `testlist` per commit, as for the corrected maps. Rejected: "Span, accepting the planned test changes" (a test change inside the span could hide a refactor's effect on those tests), and "Span of the refactors only" (cherry-picks onto 0a3592d9; 9944aa50 builds on a commit that adds tests, so they may not apply cleanly).*

*The topic-count pin on #105's stand-ins, the owner, 2026-12-19, in the afternoon (a multiple-choice question, answered as recommended): a gate test pins the topic count (`APPROVED_COUNT = 136`), so a stand-in without the `go_rows` line turns it red; 3f404c5e moved the pin in the same commit, to 134, as it also dropped the topic `coverage`, whose files are renamed only later. "Yes, carry the pin too": each red side's stand-in removes the `go_rows` line and sets `APPROVED_COUNT` one lower (136 → 135), worked out from the real topic count, not copied; the proof checks that the stand-in differs from the real commit by exactly those two lines, in `gate/testtopics.json` and `gate/runner/tests/test_testnames_schema.py`, then runs the usual `testlist`. Rejected: "No, only the go_rows line" (d87a5280, and likely 9944aa50, would stay refused by the count test).*

*The proof tools' tag, the owner, 2026-12-19, in the evening (a multiple-choice question, answered as recommended): the final proof proved 571 commits with `main`'s tools at 68be9023 and the other 5 with the tools at 76391438. The two differ only by #117 (the gate's runners start no queued work after a stop; no verdict changes) and #118 (`testlist` lets a removed test's keyed subtest go, so it only refuses less). The commit the proof used is tagged before #119 drops the past-site table (the answer of 2026-12-18, in the afternoon, 2). "One tag at 763914381": the annotated tag `s1-1c-13-proof-tools` on that commit, which would prove the other 571 the same way, since neither difference can turn a pass into a refusal; its message names both runs (50327844240 at 68be9023, 50480260759 at 76391438). Rejected: "Two tags, one per run" (two places to look; re-proving history needs to know which tag fits which commit), and "One tag at 68be90235" (its `testlist` refuses 22e5f281, so it cannot re-prove the whole history alone).*

*Not a question, 2026-12-19: a gate test, `test_stop_children`'s `test_a_row_whose_term_is_handled_outside_its_wait_starts_no_further_module`, failed once in the final proof under load and stopped the line (ground rule 11); its root, a queued module that could start after a SIGTERM, was fixed in #117.*

*The plant check, the owner, 2026-12-20 (three multiple-choice questions, at night, at midday and in the afternoon; the first two answered as recommended, the third not): by the answer of 2026-12-06 (2) each check a body change touches needs a plant, a planted fault that the new test still catches, and the coordinator was to compare the two by hand. That comparison is not in the repository, and no tool made it: `testledger.plant_findings` can, but nothing has called it since the tools froze. 112 maps list plants. For example, a commit rewrites an assertion in TestX; its plant file should hold a fault that TestX's new body still catches. (1) "Check all 112 by machine now": the throw-away proof harness calls `plant_findings` for the 112 commits on GitHub, the record cites the run, and a missing plant is a finding to fix or forward before G5. Rejected: "Forward to S1.1c-15, line 4 qualified" (the plants stay unchecked), and "Accept as is" (the record claims more than was checked). (2) With the harness's own first faults fixed, 45 of the 112 commits still showed 379 findings, most of them limits of the harness. "Finish the triage, then close": it goes on until only real findings are left, and the owner rules on each. Rejected: "Close now, forward the plant check" (coverage only partly verified), and "Close now, forward everything" (known gaps leave without a ruling). (3) Asked once more whether to conclude the sprint now: "Keep going until only real findings remain". Rejected: "Conclude now, forward the plant check" (recommended).*

*How the plant check counts, the owner, 2026-12-20, in the afternoon (four multiple-choice questions, all answered as recommended): (1) 45 findings were one planted fault that covers checks of two different tests; for example, in W3s-138 one fault in `sync.go` is caught by two tests. "Allowed across different tests": within one test each check still needs its own plant. This reads the design note's "two distinct plants of one commit" as "of one test". Rejected: "Distinct across the whole commit" (more plants that prove nothing more about either test). (2) A check in a helper that several changed tests call was reported under each of them. "One plant per helper check": one plant that the helper's check catches covers it for every test that reaches it. Rejected: "One plant per test". (3) A test's checks before its first change need no plant, as they behave as before. "Yes, the cut applies in helpers too": the same holds for a check in a changed helper before that helper's own first change (06e9ce18's `check_the_limit`, :78 and :81). Rejected: "No, every check in a changed helper needs a plant". (4) The checker keys a place by file and line, with no side, so a check before the commit and an added one after it can share a key, and the exception of the first is misread (08c78726, corpus_test.go:69). "Accept it as a checker limit": recorded, and the fix goes to S1.1c-15. Rejected: "Fix the checker now" (the tagged tools would change, and the tag would move).*

*The wrong plant files and the missing plants, the owner, 2026-12-21, in the evening (four multiple-choice questions, all answered as recommended): (1) in 13 commits the plants exist, but the plant file names a wrong line, side or version text, 45 corrections in all; for example, P4-11 names lines 490, 495, 509 and 773, and the checks are 40 lines lower. "Corrected copies, checked": each of the 13 is judged on a corrected copy that a machine checks to differ from the committed file in the listed fields only, and a check that a correction uncovers is judged too. Rejected: "Accept by reading" (not checked by machine), and "Forward to S1.1c-15". (2) 36 checks have no plant: 15 that a planted fault can reach, 16 set-up or helper calls that none can reach, and the 5 of answer (3). Two more exceptions have no recorded approval, G4-14's fragment_rules_test.go:331 and P2-25's test_aging.py:395. "Write plants where possible, approve the rest": the 15 plants are written and run against their commits on GitHub, and the 16 calls and the 2 exceptions are listed for the owner to rule on after reading each. Rejected: "Approve all as exceptions" (it waives 15 checks a fault can prove), and "Forward to S1.1c-15". (3) Five added checks have no plant, but the same check before the commit has an approved exception (G6-5, archcheck_test.go:692). "Yes, the exception covers its twin", when the map pairs the two. Rejected: "No, each needs its own approval". (4) Where a map joins several tests in one group, the checker cut the whole group at the first change anywhere in it (4c6f7ad8 and a821d603, 7 findings). "Yes, per test body": each test is cut at its own first change, and a test the commit left as it was needs no plant. Rejected: "No, the whole group".*

*The 18 checks without a plant, the owner, 2026-12-25, at night (a multiple-choice question, not answered as recommended): the list of the evening of 2026-12-21, answer (2): the 16 calls no planted fault can reach (14 set-up lines in the `commit()` and `base()` helpers of a811eb5f's test class, 669ee7e5's `runValidatorCases` call, and 2b280c87's `UnusedTargetLines(testLists(t), …)` call, which fails only on an OS error) and the 2 exceptions with no recorded approval (P2-25's test_aging.py:395, that the real known-issues file has entries; G4-14's fragment_rules_test.go:331, that no placeholder survived). "Approve none": all 18 go to S1.1c-15 as open coverage gaps. Rejected: "Approve all 18" (recommended: each is a set-up call, a call site, or a check with the reason of an approved one beside it), and "Approve the 16, not the 2" (plants for the two).*

### Owner decisions, 2026-12-12 — outside the sprint: the linter's advisory and the macOS runners

Two answers, given outside S1.1c-13, and two more the next day, 2026-12-13.

1. **golangci-lint moves to v2.16.0 and the pinned Go to 1.27.5, with one dated exemption.** Main's nightly of 2026-12-11 and every pull request since have a red `vulns` row (T4, nightly), its summary naming GO-2026-7037 in golangci-lint's standard library. v2.15.0 is built with go1.27.0, and the standard library is fixed in go1.27.5. v2.16.0 (2026-12-09) is built with go1.27.4, so it clears the 15 earlier advisories (fixed in Go 1.27.2–1.27.4) whose exemptions expire on 2026-12-14, and their entries go. GO-2026-7037 is exempted in `golangci-lint` only, by one TEMP entry for 30 days (to 2027-01-11), under known issue S1.1c-5-4 and renewed only by an owner decision, until a release built with Go ≥ 1.27.5 ships. One small fix pull request on `main` carries the change. The owner: "Small fix PR on main: golangci-lint to v2.16.0 (clears the 15 older advisories that expire on 12-14, so their entries go), our pinned Go to 1.27.5, and one 30-day TEMP exemption for GO-2026-7037 in golangci-lint only, until a release built on 1.27.5 ships."
   - Rejected: golangci-lint v2.16.0 and the one exemption, with Go 1.27.5 left to the backlog; an exemption only, renewing the 15.
2. **The nightly's macOS jobs that found no runner are a GitHub outage: no change.** On 2026-12-09, 12-10 and 12-11, main's nightly macOS jobs never got a GitHub-hosted macOS arm64 runner. Each was cancelled after 15 minutes with "The job was not acquired by Runner of type hosted even after multiple attempts", and GitHub showed a notice about macOS capacity. The nightly is re-run once the linter fix lands; the owner acts only if it keeps happening. The owner: "Treat as GitHub outage: no change; record it, re-run the nightly once the lint fix lands, act only if it keeps happening."
   - Rejected: the self-hosted macOS runner (it runs only while the owner's machine is on); Intel macOS runners (they lose arm64 coverage).
3. **All six advisories fixed in Go 1.27.5 are exempted alike in golangci-lint** (2026-12-13). With v2.16.0 the `vulns` row lists six, not one: GO-2026-7037, GO-2026-7038, GO-2026-7039, GO-2026-7049, GO-2026-7051 and GO-2026-7052, all published on 2026-12-08 and fixed in go1.27.5; the nightly's summary names only a row's first failure. The other five get TEMP entries on answer 1's terms: golangci-lint only, to 2027-01-11, under known issue S1.1c-5-4, renewed only by an owner decision. The owner: "Exempt all six alike".
   - Rejected: building golangci-lint from source with the pinned Go (rejected before, [2026-11-20](#owner-decisions-2026-11-20--s11c-7s-plan-check), decision 11); waiting for a fixed release (main and every pull request stay red).
4. **The `can inline` test that known issue S1.1c-6-1 promised for the next toolchain move lands in this fix pull request, with the Go 1.27.5 bump** (2026-12-13).
   - Rejected: forwarding it to the backlog.
5. **The macOS jobs run on the project's own Mac while its runners are up** (2026-12-17; changes answer 2). GitHub again gave no macOS machine to `main`'s nightly, #107 and #108. The gate's `determinism-macos` job and the nightly's macOS jobs use the runners that the repository variable `CEP_MACOS_RUNNER` names, and GitHub's machines otherwise. A pull request from a fork and the weekly canary always stay on GitHub's machines. The owner: "yes, use my mac runners".
6. **Proof runs go to the same Mac now; Linux jobs there wait until S1.1c-13 is closed** (2026-12-17), as a small sprint of their own that adds a Linux arm64 toolchain. That sprint also fixes the summary job, which never turns green when only a run's failed jobs are re-run, because it reads the records of its own attempt only. *(Placed on 2026-12-17, later in the evening: the sprint is S1.1c-16 and runs before S4.1, the owner's answers "The order after this sprint, the list of 106 and two last changes" ([S1.1c-13's decisions](#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built)), (1).)*
   - Rejected: starting the Linux work now; fixing the summary job now.

### Owner decisions, 2026-12-26 — S1.1c-13's close-out

Six answers to multiple-choice questions, all as recommended.

1. **The four whole green nightlies on `main` @ a9fb0318 count as the sprint's green nightly.** They ran from 2026-12-20 to 2026-12-23 on the commit that holds all of the sprint's code. The three nightlies after them, on the same commit, are red in the macOS jobs only, and the project's Mac had its lid shut in all three ([the record](s1-1c-13-record.md#the-red-nightlies-of-2026-12-24-to-2026-12-26)).
   - Rejected: one more nightly on GitHub's macOS machines; one more on the project's Mac.
2. **Acceptance line 8, a green nightly on each branch before its merge, closes as missed.** It was met for #102 and #106 and missed for 18 other pull requests. It cannot be repaired after the merges, and the merged code has passed the whole nightly four times.
   - Rejected: keeping the sprint open for more proof.
3. **Three more rules from the retro join the sprint model's quality bar** (§10), beside the one the retro already had as agreed (a proof tool passes its blind review before the work that relies on it starts): a gap that a second review finds in new forms is banned by a gate rule; a pull request lists the card's rigs with each run's id before the owner is asked to merge; a pull request that changes a proof or the gate merges only after its blind review has reported.
   - Rejected: none of the three.
4. **Both open CI faults go to S1.1c-16**, which grows a little for them: the macOS jobs that fail while the project's Mac has its lid shut, and the weekly canary, red since Python 3.15.3 came out because the gate pins 3.15.2.
   - Rejected: the Python upgrade in a small pull request of its own; both in the backlog.
5. **The owner's check passes.** The coordinator ran the move proof on the real commit ec28e9c8, which it accepts, and on the same commit with one assertion flipped, which it refuses; the owner accepted that result. The close-out's rule-file changes are intended: the notes in ADR-0013 and ADR-0015, known issue S1.1c-13-1, and `gate/sprints.json` with S1.1c-13 closed and S1.1c-16 open.
   - Rejected: the owner running the script first.
6. **No new ADR for the sprint.** Its lasting rules, where a test lives and what it is called, are in naming.md and testing.md.
   - Rejected: a short ADR on the test layout, which would hold the same rules a second time.

### Owner decisions, 2026-12-26 — S1.1c-16's scope, before its plan check

Four answers to multiple-choice questions, and the plan's approval.

1. **The Linux jobs on the project's Mac are not taken up now.** The question gave the measurement ([the plan check](s1-1c-16-plan-check.md), §0, 1) and three options: drop the part, measure first, keep it as planned. The owner chose none of them: "This is not something I want to deal now." The part goes to the [backlog](../product/backlog.md) as it was planned, neither rejected nor given a sprint. *(Changes answer 6 of [2026-12-17](#owner-decisions-2026-12-12--outside-the-sprint-the-linters-advisory-and-the-macos-runners) for the Linux jobs; its summary job stays in the sprint.)*
2. **The runners switch off when the Mac's lid shuts** (not as recommended): a small watcher sends new jobs to GitHub's machines. A job already running still fails, as the question said.
   - Rejected: keeping the Mac awake with its lid shut; the nightly on GitHub's Macs.
3. **The canary's summary gets the same fix as the gate's.**
   - Rejected: only the gate and the nightly.
4. **The roadmap's additions of 2026-11-19 and 2026-12-15 are committed on this sprint's branch,** as a commit of their own.
   - Rejected: a small pull request of their own; leaving them uncommitted.
5. **The plan check is approved as written** (the same day): three items, about 3 points, the lighter routine with one blind review.

### Owner decisions, 2026-12-27 — S1.1c-16's build

1. **ruff moves to 0.17.8 together with Python 3.15.3,** as recommended, each in its own commit. The canary is red while any pinned tool has a newer release; its run 50816169477 tested the pair and found no break.
   - Rejected: Python only, with the canary's part of acceptance line 6 dropped.
2. **The sprint ends here, and the engine is next.** The owner: "lets not worry too much about my machine and its macos runners and CI configurations. lets work on the cep". What is built stays: Python 3.15.3 and ruff 0.17.8, and the lid watcher as it is. The summaries after a re-run (item A), of which no code was written, go to the [backlog](../product/backlog.md). S4.1 follows at once.
3. **The state before the pattern engine is tagged and released on GitHub,** by the SemVer scheme (the owner: "do a tag/release in git hub for this milestone", "use semver scheme"). The coordinator chose `v0.1.0-alpha.1`, a pre-release that sorts before `v0.1.0`, which stays Phase 1's exit. It is on `main` @ 18fc30b2 (gate 51984770064; the engine's code is that of a9fb0318, with four green nightlies), with [notes](../releases/v0.1.0-alpha.1.md), without binaries.

### Owner decisions, 2026-12-27 — S4.1's plan check

*Before the plan's approval; the questions, with their timelines, came from [the plan check](s4-1-plan-check.md) and its two blind reviews.*

1. **S4.1 is split into two sprints, and every sprint sends small pull requests early.** The owner: "two sprints, but keep sending PRs early+small incremental changes always. no big bag PR at the end. heavy testing off loads to CI." S4.1-1 is the matching, the evidence and live = replay; S4.1-2 is the reuse of memory, the remaining checks and the measurements. Ground rule 19 and the sprint model's §3 say so now.
   - Rejected: one sprint over the 13-point cap; the extras moved into S4.2, which is full.
2. **A rule is refused at deploy when a condition names a step that may not have happened yet:** a step may name itself and earlier steps, an absence its own event and the first step. The message names the step and suggests a table (E-PAT-007). An absence that names a later step goes to the [backlog](../product/backlog.md).
   - Rejected: supporting it in this sprint, by keeping every such event and checking again.
3. **A calculation that fails affects its own match only,** and is counted: in a step's condition, in an absence's (that event then does not defeat, so the alert fires) and in the alert's own output (the next match gets its turn, and `once` stays armed). SEMANTICS §10 gets the sentence for patterns.
   - Rejected: the whole rule skips the event, as SEMANTICS §10 reads today, since one bad value would blind the rule for that key until its match expires.
4. **With `once`, a second match may start while the first is open;** the first to complete raises the one alert. ADR-0013 §5 and the reference executor change.
   - Rejected: no second match, as ADR-0013 has it, since an unfinished first match would hide a real one.
5. **The evidence is a list in step order,** each entry with its step, its stream and all original values.
   - Rejected: a list of the values alone; one object with a key per step.

### Owner decisions, 2026-12-28 — S4.1's plan after an independent review

*Before the plan's approval. On the owner's instruction the plan was reviewed a second time, independently, in three steps: the market for the feature, the feature, and the design. The review found two faults in example 01's rule and four in the design as planned, each reproduced on the reference executor or read in the code. The eleven questions were asked as multiple-choice questions with timelines. The design that follows from the answers is [s4-1-design.md](s4-1-design.md); the plan check's [§0a](s4-1-plan-check.md#0a-what-the-independent-review-of-2026-12-28-changed) says what changed in the plan.*

1. **Example 01's rule is fixed.** Its second step must be a send. In the timed rule that is kept, an approval cancels the alert only when it approves a send, still per session. As published, the second step tested no action: an agent that read the vault at 10:00 and a wiki page at 10:01, and sent nothing, matched at 10:05, and with a real send afterwards the evidence named the second read.
   - Rejected: leave the example and document its limits.
2. **Two examples in place of one flagship.** (i) The kill switch: a sensitive read, then a send that is out of policy, stamped at the send. (ii) A request with no matching acknowledgment by its deadline, which fires in silence and escalates. The timed behaviour of the old rule stays as conformance cases. The roadmap's use-case text, S5.1's demo and the Go twin follow. With the old rule, read 10:00, send 10:03, approval 10:04 gave no alert, and without the approval the alert was stamped 10:05, after the data had left.
   - Rejected: one flagship with the fix of decision 1 and a text that says an approval up to five minutes after the read cancels the alert, also after the send.
3. **A pattern rule that reads a stream with no `idle after` is refused at deploy** (E-IDLE-001, extended to every pattern rule). A one-stream pattern without an absence passes the check today; once patterns run, its last event would wait for the next event of the stream, possibly for ever.
   - Rejected: a warning; leaving it.
4. **Capacity: measure, then decide.** The second part of S4.1 measures more (the build-up, a mass defeat, memory kept, the delay of other keys on the shard), and the owner chooses the behaviour at a limit with those numbers, before v0.1.0.
   - Rejected: a hard limit per key now; no limit with a documented load figure.
5. **Each correctness fix and its test stay in the sprint that makes the fix.** The parts are re-estimated before they start; independent work moves to a later part if that is needed to stay within 13 points.
   - Rejected: everything in the first part, over the limit.
6. **Two document lines are corrected:** the brainstorm's claim that no embeddable, real-time temporal correlation engine exists at the AI-gateway layer, and S5.1's owner check that expects the webhook "about one minute later".
   - Rejected: one of the two; neither.
7. **To the backlog, none of it in v0.1:** an absence between two steps; an alert that says which inputs were silent when it fired; holding a call before it runs, as a product question; a full comparison of the two examples against hand-written Go and one other product.
8. **An alert that cannot be produced is counted on its own,** as `FailedOutputs` in a rule's public statistics: a named API change.
   - Rejected: counting it inside `Errored`, which would then mix events and matches.
9. **A send whose record has no approval field is refused at intake** and counted as rejected; it raises no alert, and the application watches that counter. The field is required.
   - Rejected: an optional field where a missing value counts as "not approved", which would ask to disable an agent on a fact the gateway could not establish.
10. **The kill switch's policy lives in the rule:** a table of approved destinations, plus an approval on the send itself for an exception.
    - Rejected: one yes-or-no field set by the gateway.
11. **Evidence is kept whole.** The engine keeps every original value; each sink states what it accepts; where the evidence text cannot be produced, the output fails visibly and is counted.
    - Rejected: a stated size limit checked when the alert is made, under which an alert can be lost although every input was legal.
12. **Example 08 stays as published** (question 5 of [2026-12-27](#owner-decisions-2026-12-27--s41s-plan-check), answered that day and written here): its near-miss is the right events in the wrong order plus another session's write, and the "different session" condition is proven where a key holds several sessions, in example 01 and the timed rule.
    - Rejected: 08 partitioned by agent.
13. **S4.1 is three sprints and not two,** since the work sizes at 24.25 points against 16.5 the day before, and one sprint holds 13: the seams and the evidence, the kill switch, then the second example with the ported checks, speed and the measurements. This replaces the "two sprints" of [2026-12-27](#owner-decisions-2026-12-27--s41s-plan-check), 1; the small pull requests stay.
    - Rejected: two sprints, the first at 17 points.
14. **The parts are sprints of their own, S4.1a to S4.1d, and the middle one is split: sequences first, missing events next.** The owner: "yes, rename the parts and split the middle one". Two findings of the reviews of the plan's third draft led to it. The question of decision 13 had said that the not-built entries would name `S4.1-2`; the gate refuses an entry that names a part, and accepts a letter row. And the middle sprint, at 12.25 points, would build as about 15.5 by the growth of earlier sprints. The kill switch needs no absence, so S4.1b ends with it, and S4.1c adds absences and their timers. The approval of the plan follows its revision.
    - Rejected: the middle sprint in one piece.
15. **A moving count stays first in Phase 2.** "More than 50 calls by one agent in any one minute" cannot be written in v0.1; small fixed counts, sequences and missing events can. Two reviews of the rules a user can write came to the same recommendation.
    - Rejected: a threshold on a moving count in v0.1, as a sprint of its own after S4.1d.
16. **The plan is approved and S4.1a starts** (G0). The owner: "approved, start S4.1a. go parallel". So in S4.1a every job that touches no other job's files runs at the same time, reviewers included, in place of ground rule 17's two agents; its other parts stand (a fresh agent per job, one owner per file, every claim verified).

### Owner decisions, 2026-12-30 — after the blind panel on S4.1's design

*Three reviewers read the design note, none seeing another's report: an architect, a challenger who compared it with other engines, and a breaker who wrote a second matcher and ran it against the design's rules on 1,161,321 random logs without a difference. The matching rules hold and there was no blocker. Eight of the findings were the owner's to decide; they were asked as multiple-choice questions, each with an example. Where every finding went is in [the design note](s4-1-design.md#what-the-blind-panel-changed).*

1. **A stream counts as quiet when nothing has moved its time forward for `idle after`, not only when nothing has arrived.** A sender that repeats records with one old time, one every 50 seconds, kept its stream from ever counting as quiet. The rule's clock stood still, no overdue alert fired in a run of two hours, and no counter said why. The cost: genuine records much older than the clock are dropped and counted as late. This changes D3 of [2026-11-04](#owner-decisions-2026-11-04--s31-1s-clock-after-two-architecture-reviews), which measured from the last arrival. Its own pull request in S4.1a, about 1 point.
   - Rejected: leave the clock as it is and only show, in new public numbers, how far it is behind.
2. **In live mode a record dated more than one hour ahead of its arrival is refused at intake and counted as rejected.** The hour is a setting of the Go API; the replay of a recording is unchanged. Until now one record dated a year ahead made every normal record after it late, so no rule on that stream could alert. Its own pull request in S4.1a, about 1 point.
   - Rejected: no check, with a guide that says the sender's clock must be right.
3. **Five public numbers for an operator, in S4.1b:** the most matches open at once, matches dropped because another match of their key alerted first, events waiting for the clock, how far the clock is behind, and the time since each source last sent. The last is the "no data" number promised on [2026-11-04](#owner-decisions-2026-11-04--s31-1s-clock-after-two-architecture-reviews), 6, and never built. A named API change; about 1 point, which takes S4.1b from 10.5 to 11.5 (12 with 7).
   - Rejected: only the "no data" number now, the others with S4.1d's measurements; none now.
4. **An alert the receiver refuses for its size is sent again without its evidence,** marked as such and counted, by the webhook sender (S5.1). A reviewer produced an alert of 18 MB; refused, it would be lost in silence while the ten minutes between alerts held back the next one. Decision 11 of 2026-12-28 stands: the engine itself keeps the evidence whole.
   - Rejected: only count the failure, and tell the gateway to keep its fields short.
5. **A null test on one element no longer covers another element of the same stream.** The validator refuses a rule that compares an optional attribute inside an absence without testing it for null, since a reply with an empty ID would not count and the alert would fire although somebody replied. When request and reply come from one stream, a test on the request's ID silenced the finding for the reply's. Fixed now, as its own pull request in S4.1a, about 0.5 point.
   - Rejected: fix it with S4.1c, the first sprint where it can cause a wrong alert.
6. **An `expect` block fails when an alert of its rule could not be made,** and says how many. Otherwise a test that expects no alert passes because the alert was lost, for example by a division by zero. Built in S4.1b with the counter for failed outputs. *(For every rule, a plain one too: 26.)*
   - Rejected: name the number only when the block fails for another reason.
7. **Speed with many open matches: both proposals.** Plain tests that count the work done, in S4.1b (0.5 point), and the part of a condition that is the same for every open match evaluated once per event, in S4.1d, where speed is measured before and after (1 to 1.5 points). Results do not change, only the work. *(Changed the same day by 21: the counting tests are in S4.1c.)*
   - Rejected: only the counting tests; neither.
8. **The intake accepts records nested at most 9,996 levels deep, three fewer than before.** An alert's evidence wraps its event, so an event at the old limit gave an alert no JSON reader accepts. A record above the limit is refused and counted, as before. Its own small pull request in S4.1a.
   - Rejected: keep 9,999 and say so in the guide.

*The same day the owner had the corrected design, and two questions that 1 and 5 had left open, read by an independent reviewer first, and then answered four questions (9 to 12).*

9. **The clock of a quiet stream never runs ahead of real time.** After one record dated ahead of its arrival, the rule of 1 let the clock run on from the wrong date, and good records were dropped as late for about twice as long as before: for a record 10 minutes ahead, 18 minutes and not 8. The estimate is now limited to real time before the delay is taken off, which brings back the 8 and still cures the stuck sender. The cost: when a sender whose clock is always 30 seconds ahead falls silent, an alert for something that did not come can be up to about 30 seconds later. In the pull request of 1.
   - Rejected: leave it as built.
10. **Inside an absence, the validator finds an empty value wherever it can turn the result,** not only as a direct operand of a comparison: in sums, functions and text searches, and where a yes/no is expected (`and not Reply[granted]` with an optional `granted`). An empty value there counted as "no reply", and the alert fired although somebody replied. The author says what empty means, for example `coalesce(granted, false)`. The cost: a rule accepted until now can be refused until that is written. Its own pull request in S4.1a, 0.5 to 1 point. A null test anywhere in the condition still counts, also one that guards nothing; which forms count is settled before S4.1c.
    - Rejected: only sums, functions and text searches; the whole of it with S4.1c.
11. **How far a record may move the clock ahead is settled before S4.1b starts.** The limit of 9 does not hold for the record itself. An agent reads a secret at 12:00; a record dated 12:20 arrives and moves the clock to 12:18; the send at 12:04 is then late, and the kill switch misses it. Only records more than an hour ahead are refused (2). A short design with the options and what each costs a sender whose clock is slightly ahead goes to the owner before S4.1b's G0.
    - Rejected: before S4.1c, so that the kill switch would first run with the gap open; leave it, and let an operator lower the one-hour limit.
12. **The design of the pattern engine is approved** ([s4-1-design.md](s4-1-design.md), with the corrections of the review before G1). This is G1 of S4.1a: the code for matching may start, first the evidence of an alert (`AppendCapture`, `chain`).

*Three more the same day, after the reviews of S4.1a's combined build, from [a note with the options and what each costs](s4-1-clock-ahead.md), all as recommended:*

13. **A record moves the clock at most to its own arrival time** (answers 11). An agent reads a secret at 10:00; a record dated 10:21 arrives at 10:01; the send at 10:04 is no longer late, and the kill switch fires. A record that arrives within the stream's bound is never late, whatever date any other record carries. The accepted cost: the alerts of a sender whose clock runs ahead come later by its lead, and its records wait in memory that long, an hour at most.
    - Rejected: an allowance of 5 seconds, or of the stream's bound, past the arrival, since a record that uses its whole bound could still be lost; refusing records more than a minute ahead; leaving it.
14. **The clock ticks once a second by default.** `Config.TickEvery` at 0 means one second and not "none"; a negative value turns ticks off. Without ticks `idle after` does nothing in live mode: an absence on a stream that falls quiet never fires, and nothing says so. The accepted cost: one line a second in a recording.
    - Rejected: refusing to deploy a rule that needs ticks when they are off; saying it in the documents only.
15. **An event that repeats its stream's largest timestamp goes on not keeping the stream awake** (1 stands). For a source with coarse timestamps the larger of the bound and `idle after` must be at least their step; the language texts say so, and a wrong setting shows in the count of late events.
    - Rejected: a repeat keeps the stream awake, since a source stuck on one timestamp would again hold back every absence for ever.
16. **13 and 14 are built in S4.1a,** which grows from 9.25 to 10.5 points and closes after them; S4.1b keeps its 12 and begins on the corrected clock.
    - Rejected: as S4.1b's first job, which would take it to 13.25 points, over the limit of 13, so that something had to move out of it.

*Three more the same day, from a check of S4.1b's plan against the code as S4.1a leaves it (17 to 19), all as recommended:*

17. **Three of the five public numbers of 3, and example 12, move from S4.1b to S4.1c:** the events waiting for the clock, how far the clock is behind, and the time since each source last sent; and the rule that looks only at the destination. Checked against the code, S4.1b's work is 13.75 points and not 12, over the limit of 13; it is 12.5 without them, and S4.1c grows from 6 to 7.25. The accepted cost: until S4.1c an operator cannot see that a rule is silent because its clock stands still.
    - Rejected: moving only the three numbers, which leaves S4.1b at 13 with nothing to spare for what its reviews find.
18. **The new counters of the Go API are `FailedOutputs`, `MatchesHigh` and `MatchesSkipped`:** the alerts that could not be made, the most matches open at once, and the matches dropped because another match of their key alerted first. They follow the names already there, such as `OutboxHigh`.
    - Rejected: `OutputsFailed`, `MostOpenMatches` and `MatchesDropped`.
19. **S4.1b runs up to eight agents at once, as its files allow:** every job that shares no file with another runs at the same time, reviewers included. This takes the place of ground rule 17's two for S4.1b; its other parts stand.
    - Rejected: four at most; two, as the plan had it.

*One more the same day, from the blind reviews of the clock's new rule, after an independent recommendation the owner asked for, as recommended:*

20. **The alert limit counts from arrival.** For a plain rule in live mode, `output first every D` counts an alert at its own date or at its arrival, whichever is earlier. A rule alerts at most once per 5 minutes for each agent; at 10:01 a record arrives that is wrongly dated 10:51. Until now its alert held back every alert of that agent until 10:56, and only the count of suppressed alerts showed it; now it holds them back until 10:06, as any other does. The alert still shows the record's own date. It is built in S4.1a, which grows from 10.5 to 11 points. The accepted cost: a sender that repeats one future date gives an alert again each time more than D has passed, always with that date.
    - Rejected: a limit on how far apart two dates may be, on both sides, since a second sender 10 minutes ahead would then give 122 alerts an hour instead of 12; leaving it, documented.

*Four more the same day, before S4.1b starts, after two blind reviews of [its plan](s4-1b-plan-check.md), all as recommended:*

21. **The tests that count the work at 100 open matches move from S4.1b to S4.1c** (changes 7). The reviews added one point of tests that would catch a wrong or a missing alert, and took S4.1b from 12.5 to 13.5 points, over the limit of 13. It is 13 without the counting tests, and S4.1c grows from 7.25 to 7.75. They guard speed and not whether an alert is right, and S4.1c changes the same loops. The accepted cost: until S4.1c no test notices a slow loop.
    - Rejected: 13.5 points; moving the tests of keys over two streams and of very large alerts, since such rules run from S4.1b on, and a wrong key mixes two agents.
22. **`StopReport.UnfiredTimers` counts only alerts that were still waiting for time.** An agent read one file, harmlessly, and the engine is stopped: 0 and not 1. Built in S4.1b before any pattern runs.
    - Rejected: counting every open match, since a busy system would report thousands at each stop and a lost alert could not be told from them; leaving it to S4.2, since the number would change its meaning after people have seen it.
23. **Of the 106 survey findings S4.1b fixes one, G7-149, in the test that compares a live run with its replay.** With it goes the larger gap that the review of the plan found in the same test: it ignored a crash inside a rule, so lost alerts could go unseen. The other small ones wait for S4.1c and S4.1d, which have room. *(Changed the same day by 25.)*
    - Rejected: four findings, 0.35 point, which takes the sprint past 13 again.
24. **S4.1b starts as soon as #138, #140 and #141 are merged,** without another question. Patterns stay refused until all its parts are in and tested.
    - Rejected: showing the plan once more first.
25. **One agent works on the list of survey findings all the time, beside the main work** (changes 23). S4.1a fixed none of the 106 and S4.1b had one in its plan, so the debt did not shrink from sprint to sprint, as the rule of [2026-12-17](#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built) asks. The agent takes the small findings first, only in files that no job of the sprint touches, about four to six in a pull request, each pull request reviewed. This comes on top of the sprint's 13 points.
    - Rejected: starting after S4.1b; one finding now and the rest in two large steps in S4.1c and S4.1d.
26. **A lost alert fails the `expect` block of every rule, a plain one too** (widens 6, which this plan had narrowed to rules with a sequence). A rule divides `amount` by `limit` in its `select`, and a record has the limit 0: an alert was due, and the division loses it. The rule's own test that expects no alert passed; now it fails with "1 output could not be made". The accepted cost: a user's test that passes today can turn red, and such a record shows in two public counters, `Errored` and `FailedOutputs`. A division by zero in the rule's **filter** fails no block, since nobody knows whether an alert was due.
    - Rejected: only for rules with a sequence, since the same lost alert would then fail one rule's test and pass another's.

*Three more the same day, from the blind break-it on S4.1b's sequences (b13, b14a and b14b together), all as recommended:*

27. **A record gets its arrival time the moment the program hands it to the engine,** before it waits in the intake queue (changes one sentence of SEMANTICS §2.1, rev 14). An agent's read and send reach the engine on time at 10:02, and the engine is held up for three minutes by a hanging webhook. Until now everything that still waited was stamped 10:05; a clock tick among it then counted the engine's own delay as silence of the source, the read and the send came too late for the rule, and its alert was lost while the stream's count of late records stayed 0. Built in S4.1b, before sequences are switched on.
    - Rejected: skipping the ticks that waited, since quiet streams would stand still while the engine is busy, and alerts that wait for them would come much later; leaving it, documented.
28. **One very busy agent can slow every other one down, and until S4.1d a plain warning is enough** (4 of [2026-12-28](#owner-decisions-2026-12-28--s41s-plan-after-an-independent-review) stands). One agent sent 45,000 reads at once; the engine was busy for about 20 seconds, for every agent, shard and app, and alerts of other agents were lost, since their records came through too late. The README says so when sequences are switched on, and S4.1d measures this case too, before the owner chooses the limit and before v0.1.0. The accepted cost: until then `main` has this weakness.
    - Rejected: a limit now, for example 10,000 open sequences for each agent, since the number would be a guess and the busy agent's own alerts could be lost; keeping sequences off until S4.1d, since S4.1c and S4.1d build on them.
29. **A rule nested more than 100 levels deep is refused at deploy, with its line and column.** A rule file with about 70,000 brackets inside each other crashed the whole program, and every other rule with it. The fault is older than the sequences. No real rule nests more than a few levels. Built in S4.1b, in a pull request of its own.
    - Rejected: the backlog, which would leave a known crash open.

*Three on 2026-12-31 (multiple-choice questions, all as recommended), from the building of the two before:*

30. **A condition with more than 1,000 parts is refused at deploy, with its line and column, and the message tells the author to put the list in a table.** A rule generated from a blocklist, `ip == '1.1.1.1' or ip == '1.1.1.2' or …` with 300,000 parts, crashes the whole program, and every other rule with it; the limit of 100 levels (29) does not see it, since nothing in it is nested. Built in S4.1b, in a pull request of its own. The accepted cost: a real rule with more than 1,000 parts must be written with a table.
    - Rejected: the backlog, which would leave a known crash open.
31. **Where the rename proof refuses a rename for a limit of the tool, an exact put-back counts as the proof** (changes answer 3 of 2026-12-07, by which such a name stayed old). A test helper got a clearer name, and the same word stands in a Markdown file, where the tool cannot tell a name from a word. The new names are put back to the old ones by the map, and every file of the commit must then equal the file before it, byte for byte. A refusal for a real clash of names still refuses. The five pull requests that waited for this, #156, #158, #160, #165 and #166, may merge as they are.
    - Rejected: the tool's proof alone, with those renames taken out again.
32. **Alerts lost behind a webhook that hangs: the limit is documented now, and S5.1 fixes the cause.** Twelve sources feed one stream and the receiver of the alerts hangs for five minutes. The full alert queue stops the engine, as designed (ADR-0006 §5, ADR-0008 §2); the records that wait come through too late for their rule, and in the test 556 of 2,460 alerts were never sent. 27 cured this only for one source a stream. S5.1, which builds the webhook, must keep a receiver that hangs from holding up the engine for so long that alerts are lost, with this case as its test. The accepted cost: until then alerts can be lost this way, and the README says so.
    - Rejected: a field in the recording now, with the moment a record was taken in, on top of this, since it helps only a single slow source and changes the recording's format.

*One on 2026-12-31, by message:*

33. **The coordinator merges the rest of S4.1b's pull requests, each once its checks are green, and brings the sprint to its end; the next sprint does not start.** The owner's words: "can you keep merging these PRs correctly once the CI is green etc. Fix any problems along the way", and "don't start the next sprint. take current sprint to the finish line". An exception to ground rules 3 and 18, for this sprint only.

### Owner decisions, 2027-01-01 — the faults the code review of S4.1b found

An independent reviewer read S4.1b's code and the code around it after the sprint had closed, and agreed with the coordinator on how its findings are fixed: [S4.1b-2's plan check](s4-1b-2-plan-check.md). Five answers (multiple-choice questions, all as recommended):

1. **The faults are fixed before S4.1c, in a sprint of their own, S4.1b-2:** nine small pull requests, with up to six agents at once in place of ground rule 17's two. An app is started, one event is pushed into the in-memory source, the source is closed and the app stopped: the event is lost every time. Part of it is that `EndBatch` refuses a batch id longer than about 2.7 million bytes, as a row's id already is. The accepted cost: S4.1c starts later. *(Annotated 2027-01-02, [owner](#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 6: seven of the nine are merged, and the sprint closes with them. The lost event and the stop report move to S4.1b-3 and S4.1b-4.)*
   - Rejected: only the wrong replay, the parameters and the batch ids first, which would leave the lost events, the crash and the hanging `Close` open during S4.1c; S4.1c first.
2. **The public API gets one small, optional addition, `cepio.OpeningSource`,** an interface with one method, `Opening`, by which `Start` tells a source that it is about to be opened. Without it the in-memory source cannot know, when it is closed right after the start, that it still has to deliver. No existing source has to change. *(Annotated 2027-01-02, [owner](#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 3: not built. Every source and sink is bound by a plan, so each binding changes once, and `cepio.OpeningSource` is not published.)*
   - Rejected: leaving the API and only writing in the documentation that an event can be lost when `Close` follows `Start` at once.
3. **Every successful `Stop` gives the same report, and a new field, `StopReport.SourcesRunning`, names the sources that had not returned.** A source hangs, the first `Stop` gives up at its time limit, and a second one succeeds. An error that the source returns after that is not shown. *(Annotated 2027-01-02, [owner](#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 2 and 6: built in S4.1b-3.)*
   - Rejected: a later `Stop` may add the late error, since two calls could then report different things, against what the documentation says.
4. **An alert whose computed date lies outside the years 0 to 9999 counts as an alert that could not be made, in S4.1c** (brings forward what [2026-11-07](#owner-decisions-2026-11-07--s32cs-review-and-break-it), 2, had left to S5.1). A rule alerts once for each user and computes "contract end + 1 day", and one user's end date is 9999-12-31. Until now nobody gets that alert, it shows as an error of the receiver, and the rule stays silent for this user even when a later, valid match comes. Then it fails an `expect` block and uses up neither `once`, nor the skip, nor the rate limit. The accepted cost: it changes which later alerts arrive.
   - Rejected: leaving it to S5.1.
5. **An emoji written in a rule as the code `\uD83D\uDE00` is read as the one character,** as it is in an event, and half of such a code alone is refused with its line and column. Until now it became two replacement characters, so the rule never matched and nobody was told. A change of the language, in a pull request of its own after the nine, with the specification, the reference grammar and the editor extension.
   - Rejected: refusing such codes, since rules and events would still differ; leaving it.

*One more on 2027-01-02, from the architecture review of the plan, as recommended:*

6. **A stop that a source merely noticed is no source error.** An app is stopped while its source is still sending; nothing is wrong. In about three of four such stops the report named a source error, "the app is stopped", since the source's next event is refused and the source returns that refusal. `SourceErrors` then shows only real faults. A real error that comes together with the refusal is still shown. *(Annotated 2027-01-02, [owner](#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 2 and 6: built in S4.1b-3.)*
   - Rejected: leaving it and saying so in the documentation, since people would learn to ignore the field.

### Owner decisions, 2027-01-02 — the lifecycle before the connectors

The fix for the lost event (finding F36, job P4b of S4.1b-2) told a source that its `Open` was coming, and that notice needed one redesign after another. The owner asked whether this was a lifecycle for sources and sinks, and gave two directions (1, 2). The design that followed was agreed with the independent reviewer and reviewed four times (a design review, a blind architecture review, a QA review of testability, a fresh architecture re-check): [ADR-0016](../architecture/adr/ADR-0016-lifecycle.md). Seven answers to multiple-choice questions, all as recommended, are 3 to 9.

1. **The start and stop of sources and sinks is solved as architecture before anything of it is implemented.** In the owner's words: "this needs to be solved at architecture of the cep before we do the implementation", and "there needs to be deterministic init order and stop order of the sub systems of cep before things comes to live and become completely stopped". Job P4b stops.
2. **Job P6c waits for the lifecycle's design.** Its three corrections of what `Stop` reports (F19, F20, F39) are not started when P6b is merged.
   - Rejected: starting it at once, since the design could change the report.
3. **Every source and sink is bound by a plan: `WithSource("S", src.Plan())`.** A plan is a value that says how the connector is prepared, run and shut down for one start. Each binding line changes once, and a source that has only `Open` is bound through an adapter whose name says that nothing is prepared. A test showed why: with today's call, or with a new required method, a user's type that wraps a built-in source is skipped without a word. This replaces the premise of [2027-01-01](#owner-decisions-2027-01-01--the-faults-the-code-review-of-s41b-found), 2, that no existing source has to change.
   - Rejected: today's calls kept and new options beside them, since a program that keeps the old call keeps the lost event.
4. **An input that is refused is counted and never recorded.** A program sends a batch end while its app is stopping: it is refused, and until now the recording still held it, so a replay saw a batch end that never counted. `AfterDrain` then counts the inputs refused because the app was stopping or stopped. This brings known issue S3.3-1-3 forward from S8 ([2026-11-09](#owner-decisions-2026-11-09--after-pr-26s-merge), 3) to S4.1b-3.
   - Rejected: leaving it to S8, since the new stop order would be built around the old behaviour and changed again.
5. **A `Stop` that runs out of time drops no output.** A `Stop` has five seconds, and a receiver hangs while one alert is being delivered: the `Stop` reports that it ran out of time, the delivery goes on, and a later `Stop` waits for it. Only `Undeploy` and `Close` give it up. This is today's behaviour, kept.
   - Rejected: the `Stop` cutting the delivery off so that it can finish, since a stop could then lose an alert.
6. **The lifecycle is built in two sprints right after S4.1b-2 and before S4.1c:** S4.1b-3, the engine's own start and stop order behind today's API, and S4.1b-4, the connector contract. S4.1b-2 closes with its seven merged jobs. The lost event (F36) and the three corrections of the stop report (F19, F20, F39) move into the two sprints. F36 is fixed at its root in S4.1b-4, which may end a few days after 2027-01-30, the day ground rule 10 gives it. *(Annotated 2027-01-02, [owner](#owner-decisions-2027-01-02--s41b-2s-close), 1: also if that is weeks after 2027-01-30; F36 is known issue S4.1b-2-1.)* *(Annotated 2027-01-02, [owner](#owner-decisions-2027-01-02--s41b-3s-plan), 1 and 5: S4.1b-3 proved larger than one sprint. It runs in two parts, S4.1b-3-1 and S4.1b-3-2, with its preparation before the entry; S4.1b-4 follows both.)*
   - Rejected: a small fix for F36 first, with a public interface that S4.1b-4 would remove again; S4.1c first.
7. **A start, a stop or a close whose caller gave no time limit gets one of the engine's:** 30 seconds unless configured, for the whole operation and not for each connector; 0 means none. A program calls `Stop` without a limit and a source never returns: until now that `Stop` waited for ever, and now it returns an error that names the source. A clean-up that goes on after its caller has left gets 10 seconds of its own. *(Annotated 2027-01-02, [owner](#owner-decisions-2027-01-02--s41b-3s-plan), 3 and 11: "no limit" is the named value `cep.NoLimit`, and a field that is not set gives the 30 seconds, since an unset field and 0 look the same in Go. The 10 seconds for a clean-up arrive in S4.1b-4, with their first reader.)*
   - Rejected: only the caller's own limit, as today.
8. **A connector's panic in one of the new steps is treated as today's rules treat it.** A source's ends the process, as in `Open` ([2026-11-08](#owner-decisions-2026-11-08--s33-1s-review-and-break-it), 2). A sink's while it prepares makes `Start` fail with it, and a sink's while it finishes is counted, as in `Write`.
   - Rejected: containing a source's panic in the new steps, which would make them differ from `Open`.
9. **ADR-0016 is accepted.** Its public names (the plan, the session, the unit of work, the two adapters, `ErrStarting`, `ErrWorkComplete`, `StartError`, `Connectors()`) are settled with S4.1b-4's design. It changes one wording of [2026-11-07](#owner-decisions-2026-11-07--s33-1s-design-after-the-panel), 2: a source is prepared before the tables' starting rows are written, and emits nothing before them.

### Owner decisions, 2027-01-02 — S4.1b-2's close

S4.1b-2 closes with seven of its nine jobs ([its record](s4-1b-2-record.md)). Both closing reviews, an architecture review of the combined diff and a QA break-it, found no blocker. Two answers to multiple-choice questions, both as recommended, are 1 and 2. Item 3 is what the close recorded beside them; the owner was not asked about it and decided nothing in it.

1. **The lost row, finding F36, is fixed at its root in S4.1b-4, and nothing is patched before that.** In the owner's words: "Yes, fix it at the root". An app is started, one row is pushed into the in-memory source, the source is closed and the app stopped at once: `Push` returned nil and the row reaches no rule. The fault is fixed when S4.1b-4 lands, even if that is weeks after 2027-01-30, the day ground rule 10 gives it. Until then it stands in the known issues as a correctness bug, **S4.1b-2-1**, forwarded to S4.1b-4 with the owner's consent (ground rule 16).
   - Rejected: an interim patch before S4.1b-4.
2. **A `Send` that is told nil for a row dropped at a stop is fixed in S4.1b-3, and not before S4.1b-2 closes.** A program sends an event at the moment a `Stop` runs to its end: the send has passed the gate, returns nil, and the row reaches no rule (`AfterDrain` 1). The fault is older than the sprint and was found on 2027-01-02 while the lifecycle's architecture was reviewed ([ADR-0016](../architecture/adr/ADR-0016-lifecycle.md), M6). It stands in the known issues as a correctness bug, **S4.1b-2-2**, forwarded to S4.1b-3 with the owner's consent (ground rule 16), where the new stop order closes it at its root.
   - Rejected: a narrow fix on today's code before S4.1b-2 closes, since S4.1b-3 rebuilds that code and the fix would be made twice.
3. **Recorded at the close, without a decision of the owner: five more known issues, each with the sprint that takes it.** To S4.1b-3, the engine's own start and stop order: **S4.1b-2-3**, the three faults in what `Stop` reports (F19, F20, F39), whose job P6c moved there ([the lifecycle before the connectors](#owner-decisions-2027-01-02--the-lifecycle-before-the-connectors), 2 and 6); **S4.1b-2-4**, a `Stop` without a deadline stays blocked after `Close` has given up; **S4.1b-2-5**, a recording's writer that ends its own goroutine leaves `Stop` and `Close` waiting. To S4.1b-4, the connector contract: **S4.1b-2-6**, a source that cannot start is seen only at `Stop` (ADR-0016, M2); **S4.1b-2-7**, the forced test that S4.1b-2's plan named for a push that holds the source's lock, which cannot be written on the built design. These five report wrongly, wait too long or prove less than planned, and lose or change no alert, no output and no recording.

### Owner decisions, 2027-01-02 — S4.1b-3's plan

S4.1b-3, the engine's own start and stop order of [ADR-0016](../architecture/adr/ADR-0016-lifecycle.md), was planned and reviewed four times (an architecture review, a QA review, a re-check and an independent review) before its entry: [the plan check of its first part](s4-1b-3-1-plan-check.md). Fifteen answers to multiple-choice questions, every one as recommended. The first thirteen carry the numbers that the plan check gives them.

1. **S4.1b-3 runs as preparation first, then two parts.** The work came to about 25 points against a cap of 13 for a sprint, and later to about 30. The benchmarks, a measurement of one design choice and the design note are done before the sprint starts, as its entry material; then S4.1b-3-1 and S4.1b-3-2. S4.1b-4 follows both.
   - Rejected: three parts, each with its own approval, reviews and close; moving the start that can be withdrawn to the second part, which would leave a `Stop` behind a waiting `Start` doing nothing between the parts.
2. **The lost row, F36, is fixed at its root, also if that is weeks after 2027-01-30** ([S4.1b-2's close](#owner-decisions-2027-01-02--s41b-2s-close), 1, records the same answer for the known issue).
   - Rejected: the small interim fix, with a public interface that S4.1b-4 would remove again.
3. **"No limit" is a named value, `cep.NoLimit`.** A program writes `Grace: cep.NoLimit`; a field that is not set gives the 30 seconds. In Go a field that nobody set is 0, so "0 means none" would have left an unset configuration without any limit.
   - Rejected: 0 as "no limit", with the 30 seconds only for a program that asks for them.
4. **`AfterDrain` counts every call that a stopping or stopped app refuses on an input stream.** A program sends a batch end with a broken id while its app is stopping: it is refused and counted. Three kinds of call are rejected before the engine looks at whether the app is stopping, and are not counted: a batch end with an empty id, a call that names a stream that does not exist or is an output stream, and a table write.
   - Rejected: counting only calls that were otherwise valid, which puts every other check before the look at the app's state on every call.
5. **The first part is brought under the cap by moving two pieces out.** The failing tests that show today's faults are written before the sprint starts, as its test material. The launch of the sources becomes the first job of the second part.
   - Rejected: three parts.
6. **A second `Undeploy` still frees a first one that waits at a hung sink.** An `Undeploy` is stuck because a receiver hangs; a second `Undeploy` removes the app, which ends the stuck write. With the lifecycle's turn this is kept: an `Undeploy` that waits for a sink leaves the turn, as a `Stop` does.
   - Rejected: only `Close` frees it, with a note in the release notes.
7. **The new start and stop rules are tried first in a throw-away trial,** before the sprint starts, inside the design note's job. Nothing of it is merged. They replace several parts of the engine at once, with the tests that guard them.
   - Rejected: going to the design note by reading and review alone.
8. **`cep.ErrStarting` is published in the first part.** A `Start` of an app whose first `Start` is still under way gets it. The report of a failed start stays inside the engine until S4.1b-4.
   - Rejected: `ErrStarted` for that case until S4.1b-4.
9. **Up to three agents work at once in the first part:** one builder on the chain of jobs, one writing tests, one blind reviewer. Its jobs go through the same two files, so the files are the limit.
   - Rejected: up to eight as the files allow.
10. **The recorder's end goes into the second part.** A recording's writer that ends its own goroutine leaves `Stop` and `Close` waiting (known issue S4.1b-2-5); the fix is that the recorder ends at its stop record.
    - Rejected: the backlog.
11. **The 10 seconds for a clean-up that outlives its caller (`Config.CleanupBudget`) arrive in S4.1b-4,** with their first reader.
    - Rejected: a configuration field that nothing reads yet.
12. **The failing tests of the lost row and of a source that cannot get its port are written in S4.1b-4,** where they can turn green.
    - Rejected: tests that stay red on a side branch until then.
13. **A second `Undeploy` that comes while the first is still in its stop removes the app one call earlier than today.** The first `Undeploy` is stopping its app, a second arrives, and then a receiver hangs. Today the second waits at the same receiver, and a third call frees both. With the turn, the second waits for its turn, finds the app drained, and removes it at once: the first is freed, and the output that was held is given up. It is ADR-0016's rule for a removal of an app that has drained.
    - Rejected: a special case that keeps today's third call.
14. **The owner's check of S4.1b-2 is passed:** the replay test for a table column named `text_invisibles`, `api/exports.golden` unchanged, and the gate's law-change block read.
15. **A send that returns nil after the engine has closed is forwarded with the dropped send, as a second form of known issue S4.1b-2-2.** A program is still sending when `Close` gives up and the engine stops; sends that had passed the gate then return nil for events that go into a queue nobody reads (between 10 and 20 of 32 in a run on `main`, found by the independent review of the plan). It is the fault of [S4.1b-2's close](#owner-decisions-2027-01-02--s41b-2s-close), 2, reached through `Close` and not through `Stop`, and the same job of S4.1b-3-1 closes both. Forwarded to S4.1b-3 with the owner's consent (ground rule 16).
    - Rejected: a narrow check on today's code before the sprint, which closes the measured case and not the moment at which a `Close` and a send meet, in code that the sprint rebuilds.

*Three more the same evening, after the throw-away trial of 7, two of them as multiple-choice questions and both as recommended:*

16. **`ErrClosed` promises nothing about the input, and the documentation says so.** A program sends an event while another part of it calls `Close`, whose time limit runs out, so the engine shuts down at once. The send returns `ErrClosed`, and the event may have been processed or not: a program that sends it again can have it processed twice. Every other refusal (`ErrStopped`, `ErrNotStarted`, `ErrUndeployed`, and for a row the context's own error) still means that the input was not taken. No send returns nil after the engine has closed.
    - Rejected: `ErrClosed` as a proof that the event was not taken, which costs every send one more allocation and one more step.
17. **A `Close` with time left ends a `Start` that still waits for a busy engine, already in the first part.** The `Start` returns `ErrClosed` at once; until now `Close` waits until the start is done and then stops the app again. It was planned for the second part (L6's first row), and the trial built it in about nine lines without a change to an existing test.
    - Rejected: leaving it to the second part, which would write the same code twice.
18. **Up to five agents work at once, the one for the survey findings among them** (changes 9).
