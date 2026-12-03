# S1.1c-12 PR 3 (W3) — architecture review

*The blind architecture review of W3's combined build (`99f282e5..s1-1c-12/w3` at 8af5fcad: 24 commits, 15 rename commits), by a fresh `architect-reviewer` agent with a 15-minute box, blind to the QA review and to the coordinator's conclusions. Each finding ends fixed (with its commit), forwarded or answered by the owner ([decisions](../sprints/decisions.md#owner-decisions-2026-12-03--pr-3s-review)).*

**Verdict:** no blockers; four should-fix, three later.

- **WA3-1 — should-fix.** The sprint plan's status line still described W3 as planned (one serial lane, 43 rows, `io/` → `cepio/`). **Fixed:** the line says what was built; the old line went to the status log.
- **WA3-2 — should-fix.** The table's "owner's list in plain words" and its "new engine terms" read as built for rows W3 forwarded (G6-4, G6-6's `ErrConnectorNotBuilt`, G6-38, G6-40 and others). **Fixed:** a dated annotation on each section names the forwarded rows and says each row's Disposition column decides (ground rule 4: annotate, not rewrite).
- **WA3-3 — should-fix (an owner question).** The public `cepio` constants were left half renamed (`Invalid` beside `TypeString`, `Append` beside `ModeChangelog`) after `Invalid` and `Append` were forwarded as common words. **Owner:** G6-40 forwarded whole, so all ten rename together in S1.1c-15; `Writer` → `RecordingWriter` stays (rebuilt as X-33).
- **WA3-4 — should-fix.** `internal/expr/member_test.go:218`'s comment named `Snapshot()` for the renamed `Table.CurrentVersion()` (and `Set.Snapshot()` still exists). **Fixed** in X-10.
- **WA3-5 — later.** `StopReport.UnfiredTimers`'s comment still says `(drained_pending)` (the ADR-0012 metric's name, which reads like the old field name). **Forwarded** to S1.1c-15 (comments, G7).
- **WA3-6 — later.** `StreamInput`'s receiver and `emitter.h` are still `h` (from "handler"); `emitEntry`'s doc says "one item". **Forwarded** to S1.1c-15.
- **WA3-7 — later.** Copies that kept an old name: `gate/runner/testnames.py`'s `_blank` (a copy of `escapes._blank_comments_and_literals`), `gate/coverage/tests/test_main.py`'s `FIX` (mirrors `FIX_HINT`), `internal/event/object_reference_test.go`'s `cleanLenReference`. **Forwarded:** the production copy to S1.1c-15, the two test names to S1.1c-13.

**Found sound:** 16 new names spot-checked against naming.md and their rows, public ones first; no change beyond a rename that alters meaning (a word-level diff of every changed `.go` and `.py` file shows only renamed tokens, listed literals and formatting the proof covers); all 15 maps equal their sidecar rows on every field, every forwarded row or part carries a reason, the summary counts match the sidecar; the live documents' annotations say what was built.
