# S1.1c-12 PR 2 (W2) — architecture review

*The blind architecture review of W2's combined build (`90f9f503..s1-1c-12/w2` at fb1415a9, before W2 was rebased onto main: 58 commits — the start, 56 rename commits, the sync), by a fresh `architect-reviewer` agent with a 15-minute box, blind to the QA review. It sampled 24 rename commits across all six lanes and scanned every map's old names in the files each commit touched. Dispositions: [the owner's answers](../sprints/decisions.md#owner-decisions-2026-12-02--s11c-12s-w2-review-and-fix-round) and the fix round (the amended commits are named in the [record](../sprints/s1-1c-12-record.md)).*

**Verdict:** no blockers; five should-fix, six later.

- **WA2-1 — should-fix.** The table's summary was not recounted by the sync (it still showed the plan's counts). **Fixed:** the sync recounts it from the sidecar, and G5-50 (forwarded at the plan) takes the forwarded rows' wave-null form.
- **WA2-2 — should-fix.** Rows were forwarded whole where the proof refused only some names; the owner's answer 5 says "the refused row or part". G5-39, G5-43, G5-20 and G5-26 have provable names that stand alone. **Owner:** their provable parts land in W3 as split rows.
- **WA2-3 — should-fix.** `tools/archcheck` comments still named `Stale`, `Unused` and `generated` after G5-179 and G5-180. **Fixed** in L4-3.
- **WA2-4 — should-fix.** `Runtime.stopping` is a second name for `isStopped` (naming.md rule 2's own bad example); no row lists it. **Forwarded** to S1.1c-15: delete `stopping`, its callers call `isStopped`.
- **WA2-5 — should-fix.** Comments in other lanes still named `process`, `diverge` and `Copy`. **Fixed** in L1-4, L3-3 and L5-10.
- **WA2-6 — later.** `gate/runner/vulndb.py`'s alias comment became false when G5-64 renamed the parameter. **Fixed** in L5-12: the comment is true; deleting the alias stays forwarded with G5-64.
- **WA2-7 — later.** `applyMessage`'s doc comment still said "shard step" (the word index gives `step` to the Stepper). **Fixed** in L1-4.
- **WA2-8 — later.** `raiseStamp`'s doc comment described a verb as a noun. **Fixed** in L1-2.
- **WA2-9 — later.** Test failure messages naming a renamed function were handled differently across lanes. **Owner:** rename them now as literals; **fixed** in L3-3 (G5-126's four messages).
- **WA2-10 — later.** `foundPreTypingFinding` reads like a query but records findings. **Forwarded** to S1.1c-15 (`reportPreTypingFinding`).
- **WA2-11 — later.** Every rename commit carried a "(cherry picked from commit …)" line naming a lane hash that never reaches main. **Fixed:** the rebase onto main dropped them.

**Found sound:** the sampled new names against naming.md and their rows; no change beyond a rename that alters meaning (the wraps and one moved comment keep it); the sync consistent with the maps (56 maps cover the landed W2 rows, every forwarded row carries a reason in the proof's terms).
