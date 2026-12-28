# S4.1 — plan check (2026-12-28, draft 3: after an independent review and the owner's answers of that day; the split into three parts and the approval open)

*Step 0 of the full loop ([00-sprint-model.md §6](00-sprint-model.md#6-the-full-loop)). Drafted read-only against `main` @ `18fc30b2` (tag v0.1.0-alpha.1). Every code claim cites `file:line` on that commit (main has moved to `080412b3` since, #120: documents, `tools.json` and comments only); "inferred" marks a reading not proven by a run. The owner's answers are in the decisions of [2026-12-27](decisions.md#owner-decisions-2026-12-27--s41s-plan-check) and [2026-12-28](decisions.md#owner-decisions-2026-12-28--s41s-plan-after-an-independent-review); §11 marks what is still open.*

***Draft 3** works in an independent review of the plan (2026-12-28) and the design that came out of it, [s4-1-design.md](s4-1-design.md). [§0a](#0a-what-the-independent-review-of-2026-12-28-changed) lists what changed. Where §2 below and the design differ, the design holds.*

```
Sprint S4.1 — The pattern engine: the kill switch fires in playback · routine: full · SP ≈ 24.25 as sized (card: 13, items 11; draft 2: 16.5) → three sprints proposed (Q9) · cap 2 weeks each
Entry (G0)   ☐ card complete and approved (Q8 and Q9 change it) ☑ dependencies merged (S1.1c-16 closed by #120, 2026-12-27)
             ☐ fits the cap, lanes ≤ 8 days (with the split of Q9) ☑ test material: making it is an item of each part
             ☐ `gate/current-sprint`: moves as Q9 is answered (§1)
             ☐ draft 3 reviewed by the architect (§10) ☐ draft 3 reviewed by QA (§10) ☐ answered by the owner (§11)
```
*At G0 the full done-done block ([§13](00-sprint-model.md#13-done-done-the-exit-checklist)) is copied into the sprint record.*

**SP as sized** (calibration, sprint-plan.md:37: `internal/event` = 1, the pattern core = 5; every number is an estimate; "D" is the design note's part). Draft 2's 16.5 points did not hold: the design added work that was not sized, most of it tests.

| # | Item | Draft 2 | Here | Why it moved | Part (Q9) |
|---|---|---|---|---|---|
| 1 | the core, `internal/pattern`, without reuse: the rules E0 to E5 and T1 to T3, the counters, `Walk` | 4.5 | 5.0 | ready as its own state, `once` releases every match, a timer group walked to its end, the list's head index (D1) | 2 |
| 2a | the canonical event writer moved to `internal/event`, with the entry points for recording and for an evidence entry | 1.5 with 2b | 1.25 | the move has to carry recording's private path and a step's name (D2 §6) | 1 |
| 2b | `chain` | | 0.5 | | 1 |
| 3a | the emission stage as a type; a key per input stream; one test of a two-stream, two-part key | 1.75 with 3c | 1.0 | | 1 |
| 3b | `Row.Event`, `Scope.Schema`, `Scope.Bare` on every implementer; `text_invisibles` reads its own step's event | 0.25 | 0.5 | the interface growth was not counted | 1 |
| 3c | plan wiring: `patternSpec.compile` with the check as its last step, the output and its row, the body, failed outputs counted through to the public statistics | | 1.75 | D2 §3, §5, §9; decision 8 of 2026-12-28 | 2 |
| 3d | refusals: `and` groups (plan), E-PAT-007, E-PAT-008 | 0.5 | 0.5 | | 2 |
| 3e | E-IDLE-001 for every pattern rule, with errors.md, SPEC, SEMANTICS and an invalid example | new | 0.5 | decision 3 of 2026-12-28 | 1 |
| 4a | the reference executor's three corrections, each red first, and the named Python checks (draft 2's 13, and F8, F9, F10, F12, R5 and the order control) | in 5 | 1.0 | the reference disagrees with the design in three places (D, "How it was checked") | 1 |
| 4b | harness ports: 25 | 2.5 | 2.5 | moved as one unit (decision 5 of 2026-12-28) | 3 |
| 5a | test material: example 01 as the kill switch, the timed rule kept as a test rule, one registry of this plan's §6 rows with the design's K and T traces and its `once` and failed-output cases; baselines; the not-built list | 2 | 2.5 | decisions 1 and 2 of 2026-12-28; D3, D4, D5 §1 | 2 |
| 5b | the state, failure, order, table-copy and isolation tests (D5 §2, §3.1 to §3.3), `CheckTimers` after each completed outside operation | 0.25 | 2.0 | each stays with the change it protects (decision 5) | 2 |
| 5c | examples 11 (the overdue acknowledgment) and 12 (destination policy only), with their rows and `expect` blocks | new | 0.75 | decision 2; independent of the kill switch | 3 |
| 5d | the writer's remaining tests and the evidence bounds (D5 §4) | new | 0.5 | | 3 |
| 6 | live = replay with the kill switch and the timed rule on 1 and 4 shards, under `-race` | 0.5 | 0.5 | | 2 |
| 7 | the rest of two-stream multi-part keys (worked example 4, null parts) | 0.25 | 0.25 | | 3 |
| 8 | survey findings | 0.5 | 0.5 | | 3 |
| 9 | speed: reuse of matches per key, timers reused in the clock, the allocation pins, the two reuse tests | 1.25 | 1.5 | D2 §8; D5 §5 | 3 |
| 10 | the count of open matches, 01 and 08 in the generated logs with floors, the capacity measurements C1 to C9 | 0.75 | 1.25 | decision 4; D6 | 3 |
| | **Part 1 — the seams and the evidence** (no pattern rule runs) | | **4.75** | | |
| | **Part 2 — the kill switch fires** | | **12.25** | | |
| | **Part 3 — the second example, the ported checks, speed and the measurements** | | **7.25** | | |
| | **Total** | **16.5** | **24.25** | | |

Recorded sprints grew 25–30 % from card to build (sprint-plan.md:87), so part 2 may build as about 15.5. Part 2 is at the limit as sized; Q9 says what moves if it passes it.

**How it was checked.** The Python harness was run (`all 50 checks passed`); 59 counter-examples were run through the reference executor (§6); two throw-away Go tests ran against this commit with `go test -overlay` (the clock's allocations, §0.6; what the validator accepts, §0.12). Nothing was written in the repository. The code graph was current at `18fc30b2`. The coordinator re-ran the counter-examples, the two probes and the four suites, and searched the project memory: nothing there differs from decisions.md. Draft 2 changes what the two blind reviews found; §10 has each finding's outcome.

**Decided rules this plan stands on:**

| Rule, quoted | Where |
|---|---|
| D1 "everything at an instant before anything later; within one instant, released events, then the timers due then, then the strict deadlines" | [S3.1-1](decisions.md#owner-decisions-2026-11-04--s31-1s-clock-after-two-architecture-reviews), 1 (decisions.md:378) |
| D4 "A match completes at its last event when every absence deadline is already behind that event; only a match waiting out an absence window completes by timer" | same, 4 |
| D8 "Skip-past-last compares in §2.2 order `(ts, stream id, seq)`, not by timestamp alone" | same, 8 |
| D1 of S3.2a-1: "an instant is finalized only once the construct clock is past it … an event exactly at a deadline always defeats it" | [S3.2a-1](decisions.md#owner-decisions-2026-11-05--s32a-1s-design-after-the-architecture-review), 1 (decisions.md:425 on) |
| D5 of S3.2a-1: "a timer sees the tables as at the arrival whose processing fired it" | same, 5 |
| "partial-count `none` until patterns exist (S4.1)" — an advisory ceiling | S3.2b's plan check, Q7 (decisions.md:504) |
| The survey list: every sprint from S4.1 on "takes into its scope the listed findings of the directories the sprint touches first, then others if there is room" (sprint-plan.md, above the card) | [2026-12-06, scoped down](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), annotations of 2026-12-17 |

## 0. What the code says that the plan does not (read first)

1. **The sprint before this one closed after the draft.** #120 merged on 2026-12-27 and S1.1c-16's row is closed; `gate/current-sprint` still names it. → The marker may stay there until S4.1's record exists (`gate/runner/sprintid.py:239`), and it has to: once it reads S4.1, the T4 `notbuilt` row is red until 01, 08 and `torture/comments` deploy. So it moves, and the record is opened, in the pull request that switches patterns on (§1).
2. **25 harness checks run on the pattern engine, not 18, and their named home is wrong.** The mapping (sprint-plan.md:110) counts the 40 checks of 2026-11-02; the harness has 50 now. Seven of the ten added since drive the pattern engine. The list by name is in §7.2. `conformance/semantics_test.go` does not exist, and testing.md's table keeps a check in `conformance/` only "when it needs public packages only". These checks stop the clock before the end, send ticks and read late counts, so they need `playback.Driver` (`internal/playback/driver.go:29`, `:33`, `:62`, `:116`). → home `internal/playback/semantics_patterns_test.go`; acceptance line 3 is reworded (§7).
3. **ADR-0013 §2 would miss a detection.** It says "the earliest-spawned live partial waiting on a matching step consumes it" (ADR-0013:21). SEMANTICS §6.2 (:110) gives the event to every match in progress, and the executor does so. Run: A(x1) 10:00, A(x2) 10:01, B 10:02, C(x2) 10:03 with `c.x == a.x` → the match (A2, B, C) fires; under the ADR's words B goes to A1 only, and nothing fires. → annotate the ADR before any code; §6 D1 is the test; P1.
4. **ADR-0013's types cannot be written where it puts them.** §1 compiles "a `model.PatternBody`" and §2 "implements `partition.OpState`"; `internal/pattern` may import only event, clock, expr and metrics (`tools/importcheck/rules.json:14`). There is no `PatternBody` either; the type is `model.Pattern` (`internal/model/model.go:212`). → plan translates the model into the pattern's own `Config`; `pattern.State` satisfies `OpState` (`internal/partition/partition.go:20`) by its methods alone (S1, S2).
5. **Plan may not import clock, yet a body with timers must name `clock.Timer`.** `Body.OnTimers(in, fires []clock.Timer, tables any)` (`partition.go:53` on). Plan's edges have no clock (`rules.json`; confirmed by a graph query of its imports), and ARCHITECTURE §3 rule 4 says plan does "not import `clock`". The plain body embeds `partition.TimerFree` (`partition.go:37`; `internal/plan/body.go:151`). → an alias, `type Timer = clock.Timer`, in `partition` (S3): plan writes `OnTimers` itself, with no adapter and no new import edge, and the window kinds of S8 and S9 need nothing more.
6. **Spawning a match allocates today, whatever the freelist does.** `Schedule` makes a `&timer{}` for every new reference (`internal/clock/rule.go:359`). Measured: 1 allocation, 48 bytes, per scheduled discard under a fresh ref, fired or cancelled; 0 for a re-armed one. Acceptance line 4 would fail. A trial copy of `rule.go` that keeps fired and cancelled timers in a list and reuses them measured 0 in all four cases; the partition, runtime, plan and playback suites passed on it, and the clock's own suite but for one test. That test's helper has to change, because it holds `*timer` values after they fired (`internal/clock/firegroup_bench_test.go:31`). No exported signature changes, so `api/clock.golden` stays. → item 1b, S4, P5.
7. **The freelist stays per key, as accepted (ADR-0010 §1, ADR-0013), and comes in part 2.** Draft 1 wanted one list per shard. It would gain little: a new key already costs 5 allocations for its birth and purge before any match (run by the architect), and `live []*partial` allocates once per new key whatever the list does. It would risk a lot: a release fault could put one agent's data into another agent's alert; per key it stays inside one key. → no ADR change; the pin counts a key's first match with its birth, and 0 after it. Part 1 allocates each match and never reuses one, so a stale capture cannot exist while the matching itself is being proven.
8. **Completion has three descriptions; D4 is the rule.** ADR-0013 §3's first text completes a match without absences "synchronously at the last positive event" and leaves the rest to timers; its annotation makes that D4, per match. The reference executor follows D4 (`executor.py:470-480`) but for one shape: a one-step pattern without an absence completes by timer (`:497-500`). Per key the results agree (the architect ran S1's order against it on 190,000 random logs: no difference); between keys at one instant the order differs for that shape, and `expect` compares that order. → lane Q corrects the executor, with a named check shown red first. Two consequences for the code: (a) the clock orders a key's timers by `ref` when due and kind tie (`rule.go:35`), so a completion's `ref` must be the match's spawn number, never a freelist slot, or "earliest-started wins" breaks; (b) the clock removes a whole same-instant group before calling back (`rule.go:194`), so a completion killed by an earlier one in the group still arrives and must be ignored. → S1, §6 K3, P4.
9. **No document fixes what `evidence` looks like, and the encoder is out of reach.** SEMANTICS §6.6 leaves "function form at L3"; SPEC:270 says only "≥ 1 capture-name arguments, in step order". SPEC §6.8 rev 10 **can** assert it: "An `object` field takes a string holding its JSON text". Objects compare by exact text (`internal/playback/verdict.go:228`), so the shape and member order become a contract. The one canonical writer is `playback.AppendEvent` with `AppendValue` under it (`internal/playback/encode.go:31`, `:155`), which `expr` may not import; the sorted names, `stream` and the conditional `ts` are in `AppendEvent`, so moving the value writer alone would leave two copies of the form. `chain` compiles to a placeholder today (`internal/expr/expr.go:293-302`). → Q4; both writers move to `internal/event` (S5). The graph rates `AppendValue` CRITICAL (4 direct callers, all in playback; 7 flows): a pure move, golden bytes equal, in its own commit.
10. **The emission stage is locked inside the plain body.** `emitOrSuppress` is a method on `*body` (`internal/plan/body.go:228`); only `OnEvent` calls it (`:188`). → it becomes a type both bodies hold (S6); a second copy is refused in review. The anchor stays per key, as the card's C9 note says.
11. **`once` lives in `pattern.State`.** ADR-0013 §4 first said `Instance.OnceDone`; `Instance` has no such field (`partition.go:91`), and the annotation already moves it. A purge clears it with the state. → S1; no question.
12. **The validator accepts patterns the engine cannot run.** Probed on this commit; all of these pass `validate.Check` and are stopped only by plan's blanket "a pattern body" refusal (`plan.go:195`), which this sprint removes:
    - an absence naming a step that may not have matched yet: `and not N[x == c.x]`. Every capture is visible to every filter (`internal/validate/scope.go:28-37`, `internal/validate/exprs.go:22-40`). The reference executor crashes on it (`KeyError`); in Go it would index an empty capture and panic, which resets the key (inferred). The refusal also covers `c.text_invisibles`, which resolves through `Scope.Capture`. → Q2.
    - a step naming its own or a later capture; `chain(c, a, a)`. → Q2.
    - `(a and b)` groups. → plan refuses them as `ErrUnsupported` "a logical and group" until S4.2.
    - Already refused: a pattern without `partition by` (E-PART-001), a repeated name (E-PAT-006), a ttl below a bound.
13. **An error in one match's condition can blind the rule.** SEMANTICS §10 (:195) drops the event "from that rule". A pattern evaluates one event against many matches in progress; a match that captured a zero divisor would make every later event an error until it expires. → Q3, P2.
14. **Plan keys one stream only.** `rule()` reads `Body.Source.Stream` (`plan.go:197`) and `key()` skips every other stream (`plan.go:226-228`); `Rule.Inputs` and `KeyAttrs` are already per input (`plan.go:58-59`). → item 3: one entry per distinct stream, in declared order, a stream used by several steps listed once, with worked example 3 in part 1, since such keys deploy from part 1 on; item 7 runs worked example 4 and the null parts.
15. **Two rigs the card names do not exist as named.** (a) `allocgate` is no gate row; allocation pins are Go tests the `unit` row runs (`internal/plan/body_onevent_internal_test.go:116`, `internal/runtime/hotpath_allocs_internal_test.go`). That is enough for line 4; no new row is proposed. (b) `partial-count` is a name in a list (`internal/playback/rule_corpus_helpers_test.go:153`) and `"none"` in `gate/tripwire.json:5`; nothing measures it, and the generated corpora hold no pattern rule (`rule_corpus_helpers_test.go:34-50`). → item 6, part 2: a high-water count in `plan.Stats` → `runtime.RuleStats` (`internal/runtime/stats.go:60`), not in the public `cep.RuleStats` (`stats.go:17`).
16. **The not-built list changes text for two files that stay red.** `06-once-and-group` (S7) and `torture/lexical` (S9.2) are listed as "a pattern body" (`conformance/notbuilt.json`); a wrong construct is red. They become "a text operator" or "a logical and group", whichever plan refuses first. Entries "name rows, never parts" (`notbuilt.json:3`, `gate/runner/notbuilt.py:61`), so `chain` has to be in part 1: 01 and 08 both select it. `TestBaseline` needs new baseline files and its pinned 15 blocks moved (`internal/playback/baseline_test.go:40`). → item 5; LAW Δ lines.
17. **Card item 5 asks 08 for something that cannot happen.** 08 is partitioned by `sessionId`, so `sessionId == a.sessionId` is always true inside a key. 01 is partitioned by agent, where it can be false. → Q5.
18. **What the code already does, so nobody rebuilds it.** Late events: `Buffer` reports construct-late and `partition` counts it (`rule.go:338`, `partition.go:296`). An idle key's ttl: E-TTL-002 keeps ttl ≥ every `within` and `for`, and a match starts no later than the key's last activity, so a purge can only meet a match that is already overrun (inferred; §6 G1, N1). `Pending()` counts every timer except the ttl (`partition.go:499`), discards included, so `drained_pending` would count matches in progress as well as waiting alerts → forwarded to S4.2's drain case.
19. **Per-event work grows with the matches in progress for that key.** Every event is tried against each live match. A flood of sensitive reads by one agent makes later events slower (inferred: up to about 27 ns per live match, the cost of one filtered-out event today). → measured at 1 to 100,000 in steps of ten in part 2, and the owner sees the number: at 27 ns each, 333 sensitive reads a second by one agent for 5 minutes is 100,000 matches, about 2.7 ms for each of its events (inferred); P6. The 21 survey findings in the directories touched are listed in §7.4 with the ones taken.
20. **Size: 16.5 points against a cap of 13.** → Q1.
21. **`text_invisibles` in a pattern reads the wrong event.** `internal/expr/expr.go:155-164` compiles the bare name to slot 0, which in a pattern is the first step's capture. Run by the architect: `validate.Check` accepts the bare name in step 2, in an absence and in a pattern's `select`, and an expression built for slot 1 answers with slot 0's flag. `-> b = B[text_invisibles]` would miss the flagged event and fire on a clean one. Only plan's blanket refusal hides it today. → S5, item 3c, §6 Y1–Y3.
22. **Three nets would pass on nothing.** (a) A generated log spans under 400 s (`rule_corpus_helpers_test.go:64`: 40 records, each less than 10 s after the last), and 01 needs 420 s, so 01 could never fire in any seed; a ceiling of 40 cannot catch a leak in a log of 40 records. (b) 01's `output first every 10 min` hides a second alert, so C2 on 01 looks the same with a broken skip (run by QA). (c) 12 of QA's 15 wrong versions of the executor pass all 50 Python checks. → items 5 and 10, §7.
23. **`once` is stricter in ADR-0013 than in the language.** ADR-0013 §5 and the executor start no second match while one is open; SEMANTICS §6.5 and SPEC §6.4 say only "at most once per partition instance", and no check or recorded decision pins the difference. → Q7.
24. **A failed `select` at completion has no rule.** SEMANTICS §10 speaks of an event that is dropped; a completion by timer has none. → Q6; it decides S1's shape.

## 0a. What the independent review of 2026-12-28 changed

The review ran in three steps (the market for the feature, the feature, the design), each side working alone before comparing. Every finding below was reproduced on the reference executor or read in the code by both sides. The design note has the detail; "D" is its part.

1. **Example 01's rule matched an agent that sent nothing.** Its second step tests no action: read vault 10:00, read wiki 10:01 → a match at 10:05; with a real send at 10:03 the evidence names the second read. With `action == 'send'` both come out right. → decision 1; example 01 becomes the kill switch K of D3.
2. **Any approval in the session cancelled the old alert,** whatever it approved, and also after the send. → decisions 1 and 2; the timed rule T keeps that behaviour as a test rule, with `approvedAction == 'send'`.
3. **The old rule answered after the data had left:** stamped five minutes after the read, delivered once the rule's clock had passed that. → decision 2: the kill switch has no absence and is stamped at the send; the timed absence is shown by example 11.
4. **`once` raised a second alert.** With decision 4 of 2026-12-27 (a second match may start while the first is open), A₁ 0, B₁ 1, A₂ 2, B₂ 3 with an absence of 5 gives alerts at 5 and at 7 unless the first success releases every match. → D1 E3, T1; cases F8 to F12.
5. **A match that completes on its last event kept its `Discard` timer,** and would have looked like a waiting match to `CheckTimers`. → D1 E2: ready is a state of one call.
6. **A group of timers must be walked to its end** under `every`: two starts at one instant with one step each give two alerts. → D1 T1; case R5.
7. **One program per shard could still share condition objects,** and `pattern.New` could fail where no error can be returned. → D2 §3: `compile` returns the `Config` and checks it; each body compiles its own.
8. **The output had no row of its own.** Today's row ignores the slot (`internal/plan/body.go:145`). → D2 §5.1.
9. **`plan` cannot name `clock.Completion`** through the alias of S3. → D2 §2: the pattern package takes the fired timers and checks the kind.
10. **The writer has no place for a step's name,** and recording has a private path. → D2 §6.
11. **A one-stream pattern without an absence passes today's `idle after` check** (`internal/validate/graph.go:285-298`) and would hold its last event until the next one. → decision 3.
12. **Two timers per key (P5's alternative) would still allocate:** a fired timer is deleted from the key's map (`internal/clock/rule.go:300`). → one timer per match and the reuse in the clock stay; P5 is closed.
13. **Building n open matches costs about n²/2 visits,** and a limit on matches does not bound the release buffer. → decision 4; D6.
14. **The Python reference disagrees with the design in three places** (the `once` start, the release at the first success, the one-step completion): it changes first, each change shown red (item 4a).
15. **Outside the engine:** the product documents named no close neighbour (AgentCore temporal policies and Dogwood, Pipelock); S5.1's owner check promised "about one minute". → decision 6, annotated in place.

## 1. Routine, shape, waves

**Full loop**: pattern matching is on the list in [§5](00-sprint-model.md#5-choosing-the-routine-at-the-plan-check). One design note, [s4-1-design.md](s4-1-design.md), and one blind panel, both before part 2's code. Three sprints are proposed (Q9); the owner decided on two on 2026-12-27, when the size was 16.5.

**S4.1-1 — the seams and the evidence** (4.75 points; ≤ 2 agents per wave). No pattern rule runs: plan still refuses every pattern body. Refactors with unchanged golden bytes and benchmarks, the validator's one new refusal, the corrected reference, and `chain` at expression level.
- **W0, coordinator:** the new methods of `Row` and `Scope` as stubs on every implementer, so the tree compiles while the lanes work.
- **W1:** lane B (the writer's move and its two new entry points, then `chain`) + lane C (the emission stage as a type; a key per input stream).
- **W2:** lane V (E-IDLE-001; `text_invisibles`) + lane Q (the reference executor's corrections and the named Python checks).
- **Beside the waves, read-only:** the blind three-reviewer panel on the design note, then the design review and G1. Nothing of part 2 is coded before G1.

**S4.1-2 — the kill switch fires** (12.25 points):
- **W0, coordinator:** `internal/pattern` created empty with its doc comment; the stub of `Check`, `New`, `Program` and `State`; S3's alias; the annotations of ADR-0011 and ADR-0013, and the SEMANTICS and SPEC texts of the decisions of both days.
- **W1:** lane A (the core) + lane Q (the test material derived before the engine runs: example 01 as the kill switch, the timed rule, the registry).
- **W2:** lane C (plan wiring, the refusals, failed outputs counted) + lane Q (the state, failure, order, table-copy and isolation tests).
- **W3:** live = replay on 1 and 4 shards under `-race` (lane Q) + the blind break-it. Then the fix round.

**S4.1-3 — the second example, the ported checks, speed and the measurements** (7.25 points; lighter routine for the examples and the ports, a blind review of the reuse commits): lane D (examples 11 and 12, the 25 ports, worked example 4, the survey findings) + lane E (reuse of matches and of timers with their pins, the count of open matches, the generated logs, the measurements of D6). It ends with the owner's choice on capacity (decision 4 of 2026-12-28).

**Pull requests** (owner, 2026-12-27: small and early, never one large one at the end; each is green and mergeable on its own). Until the pull request that switches patterns on, the engine refuses every pattern rule, so nothing half-built can run.

| # | Part | Pull request | Needs |
|---|---|---|---|
| 1 | 1 | this plan, the owner's answers of both days, the design note's draft, the backlog rows, the corrected document lines | — |
| 2 | 1 | the canonical event writer moves to `internal/event`, with `AppendRecordingEvent` and `AppendCapture` (the move first, bytes equal; then the new entry point with its own bytes) | — |
| 3 | 1 | `Row.Event`, `Scope.Schema`, `Scope.Bare`; `text_invisibles` reads its own step's event (Y1 to Y3) | — |
| 4 | 1 | the emission stage as a type, and a key per input stream, in `plan` (no behaviour change for plain rules) | — |
| 5 | 1 | E-IDLE-001 for every pattern rule: the validator, errors.md, SPEC §4.2, SEMANTICS, an invalid example, the pinned counts | — |
| 6 | 1 | the reference executor's corrections and the named Python checks | — |
| 7 | 1 | `chain` at expression level | 2, 3 |
| 8 | 1 | the design note after the blind panel; the ADRs' annotations; the close-out of part 1 | the panel |
| 9 | 2 | the refusals at deploy: E-PAT-007, E-PAT-008 | 8 |
| 10 | 2 | the core in `internal/pattern` with its own tests: steps, the skip and the start; then absences, completions, `once` and the timers (two pull requests if the first passes about 600 lines) | 8 |
| 11 | 2 | **patterns on:** plan wiring, failed outputs in the public statistics, the marker and the record, example 01 as the kill switch, the timed rule, the not-built list, the registry, the state and order tests, live = replay. The blind break-it reads this branch before it is merged | 9, 10 |
| 12 | 2 | the break-it's fixes that are left; the close-out of part 2 | 11 |

S4.1-3 has five: examples 11 and 12 · the 25 ports and worked example 4 · the reuse of matches and timers with their pins · the count, the generated logs and the measurements · the survey findings and the close-out.

**The marker and the not-built list.** An entry of `conformance/notbuilt.json` names a row of the sprint plan and expires when `gate/current-sprint` reaches any part of that row (`gate/runner/notbuilt.py:4-6`). Examples 01 and 08 and `torture/comments` name the row S4.1 and deploy only with pull request 11. So, with three parts: the sprint plan prints S4.1-1, S4.1-2 and S4.1-3 as rows of their own, `gate/sprints.json` follows, and those three entries move from S4.1 to S4.1-2, in the commit that opens part 1's record. The LAW Δ block shows the move; it is part of Q9, since the card said the cure is the engine and never a relabel. With two parts as decided on 2026-12-27, nothing is relabelled and the marker moves with pull request 11, as draft 2 had it.

*Where more agents help:* the panel (three at once, read-only), the reviews of this draft (two), the break-it (two or three angles). Not in the build of part 2: every lane waits on lane A's core.

*Changes from the card:* the split; the examples (decisions 1 and 2 of 2026-12-28); items 2a's entry points, 3b, 3c's public count, 3e, 4a, 5b, 5c, 5d, 7 and 8 added; 25 ports and their home; line 4 proven by Go tests, in part 3.

## 2. Seams — signatures and stubs

> **Superseded in part (draft 3).** The signatures below are draft 2's. [The design note](s4-1-design.md), parts 1 and 2, replaces S1 (the program: `Check` and `New`, `OnTimers` in place of `OnCompletion`, the counters, ready as a state, `once`), adds to S2 (the output's own row, the body's fields), keeps S3 (the alias, with no kind named in `plan`), keeps S4 with a fixed order of copy, remove and clear, extends S5 (one writer with three entry points), and keeps S6. Its table "Changes from the Plan's §2" names each difference and its reason. A builder reads the design note.

**S1 — the pattern program (lane A → lane C).** Imports event, clock, expr, metrics.
```go
// package pattern
type Step struct {
	Stream int       // the stream id it reads
	Slot   int       // its capture slot: the scope's slot of this element (validate/scope.go's order)
	Filter expr.Expr // nil: every event of the stream
}
type Absence struct {
	Stream, Slot int
	Filter       expr.Expr
	For          int64 // ms from the match start, end included
}
type Config struct {
	Steps    []Step // ≥ 1, in written order
	Absences []Absence
	Within   int64
	Once     bool
	Slots    int // steps + absences
}

// New is one shard's program: plan calls it from NewBody, never from Build. Not safe for concurrent use.
func New(cfg Config) (*Program, error)

// Match is a completed match. Captures is by slot.
type Match struct {
	Start, End int64
	Captures   []event.Event
}

// Program calls out with each match that completes, oldest first. false: its output could not be made; what follows is
// Q6's answer (as recommended: only that match is lost, nothing is skipped and once is not used up).
type Out func(m Match) bool

// OnEvent gives e to every match in progress, then to step 1. errored: at least one condition failed on e (Q3).
func (p *Program) OnEvent(s *State, ck *clock.Instance, e event.Event, tables expr.Row, out Out) (errored bool)

// OnCompletion is a due completion; one whose match an earlier one of the same instant discarded does nothing.
func (p *Program) OnCompletion(s *State, ck *clock.Instance, ref uint64, out Out)
func (p *Program) OnDiscard(s *State, ck *clock.Instance, refs []uint64)
func (p *Program) NewState() State

// State is one key's matches in spawn order and the once mark. It knows its program, whose bounds give the due times.
type State struct{ /* p *Program; live []*partial; done bool; next uint64 */ }
func (s *State) Walk(fn func(component, key string, state any)) // "partial"/<spawn number>, "once"/""
func (s *State) Timers(dst []clock.Timer) []clock.Timer         // derived from the partials and the bounds, never stored
```
*A match in progress* holds `anchor{ts, stream, seq}`, the captures by slot, `next` (the step it waits for), the order of its last captured event (S4.2's groups need it, since that is not always the last step's) and its spawn number. No due time is stored: `CheckTimers` would compare a copy with itself. The row a condition reads embeds the given `expr.Row` for `Table`, since `pattern` may not import `table`. Three states: **collecting** (one `Discard` timer at `start + Within`), **waiting** (all steps matched, one `Completion` timer at `start + max(For)`), **released**. No `defeated` flag: a defeat releases at once.

*Order for one event* (each line is a rule of §6):
1. For each live match, oldest first: an absence of e's stream with `e.Ts ≤ start + For` whose filter is true → release, cancel its timer.
2. For each collecting match left, oldest first: e is on its next step's stream and the filter is true → capture (with `Tables` set to nil), step on. All steps matched: if every `start + For < e.Ts` → it is ready; otherwise → waiting, schedule its completion.
3. The ready matches are offered to `out`, oldest first, until one is accepted; a refused one is released alone. When one is accepted: release it and every other match whose anchor is at or before the accepted match's last captured event in §2.2 order, and cancel their timers; set the once mark; e starts nothing.
4. Otherwise, if e matches step 1, and (`every`, or `once` with no mark — Q7: as recommended, also while another match is open) → a new match. If the pattern has one step, rule 2's completion test applies to it at once.

*Stub:* `New` returns a program whose `OnEvent` never matches, so lanes C and Q build against it and their tests are red.

**S2 — the key's state (lane C).** `pattern.State` is also a `partition.OpState` by its methods.
```go
// package plan
type patternState struct {
	pattern.State
	anchor Anchor // plan/body.go:116
}
func (s *patternState) Walk(fn func(component, key string, state any)) // State's entries, then ("anchor", "", At) when set
```

**S3 — timers without importing clock (W0 → lane C).** One line in `partition`: `type Timer = clock.Timer`. Plan's pattern body writes `OnTimers(in *partition.Instance, fires []partition.Timer, tables any)` itself; a kind other than `Completion` panics there, which partition recovers as the body's panic.

**S4 — timers reused (part 2, lane E).** No exported change. The list clears a timer's `in` pointer, so a purged key is not kept alive, and is capped. `RuleClock` keeps fired and cancelled timers; `Schedule` takes one before it allocates; `takeGroup` copies a timer's fields before it removes it.

**S5 — values, evidence and the flag (lane B → lanes A, C, Q).**
```go
// package event (moved from playback, same text and errors; playback calls them)
func AppendValue(dst []byte, v Value) ([]byte, error)
func AppendEvent(dst []byte, s Schema, e Event) ([]byte, error)
// package expr
type Row interface { /* today's methods */ ; Event(slot int) event.Event } // chain reads the capture whole: values, batch, ts
type Scope interface { /* today's methods */
	Schema(slot int) event.Schema   // chain: the slot's stream and attributes; the step's name is chain's own argument
	Bare() (slot int, ok bool)      // the element a filter belongs to; ok false in a pattern's select
}
```
`builder.invisibles` uses `Bare()` where it uses 0 today; in a pattern's `select` a bare `text_invisibles` is E-NAME-001, like any other bare name. Implementers of `Scope`: plan, validate and two in expr's tests (`helpers_test.go:33`, `member_test.go:49`); `Row` likewise. W0 adds the methods to all of them, so the tree compiles while lane B works. The shape is Q4's answer: the log line's form, plus `step`.

**S6 — one emission stage (lane C).**
```go
// package plan
type emission struct { every int64; emit func(event.Event); stats Stats }
func (s *emission) out(a *Anchor, e event.Event) // today's emitOrSuppress, moved without a change
```
The plain body's benchmark must not lose 5 % (ground rule 13a).

## 3. Packages — where each new rule lives

| Rule | Package (pure, no I/O) | Extends |
|---|---|---|
| matching, absence, completion, skip, `every`/`once`; in part 2 the per-key freelist | `internal/pattern` (new) | `clock.Instance` timers (`rule.go:349`, `:365`) |
| timers reused (part 2) | `internal/clock` | `RuleClock` (`rule.go:194`, `:290`, `:349`) |
| the alias `Timer` | `internal/partition` | — |
| canonical JSON of a value and an event | `internal/event` | `playback.AppendValue`, `AppendEvent` (`encode.go:31`, `:155`) |
| which event a bare `text_invisibles` reads | `internal/expr` | `builder.invisibles` (`expr.go:155`) |
| `chain` | `internal/expr` | the descriptor (`registry.go:122`) and the placeholder (`expr.go:293`) |
| model → `Config`, keys per input, projection, refusal of groups | `internal/plan` | `Build`'s `rule()` and `key()` (`plan.go:194`, `:226`), `project`, the emission stage |
| a condition on a step not matched yet; `chain` out of order | `internal/validate` | `scope.at` (`scope.go:42`), the filter walk (`exprs.go:22`) |
| the partial high-water mark (part 3) | `internal/plan` → `internal/runtime` | `Stats`, `statsAck` (`runtime/stats.go:60`) |
| *(draft 3)* `idle after` required of every pattern rule | `internal/validate` | `timerReason` (`graph.go:285-298`) |
| *(draft 3)* failed outputs counted | `internal/plan` → `internal/runtime` → the root package | `plan.Stats` (`plan.go:66-70`), `statsAck` (`runtime/stats.go:71`), `runtime/sync.go:148`, `RuleStats` (`stats.go:17`, `:48`) |
| *(draft 3)* the output's row over the captures; `compile` with the check | `internal/plan` | new `pattern.go`; the plain body's `compile` is the model (`body.go:87-111`) |

## 4. Ownership — one owner per file per wave

*Draft 3: the lanes by part. A file has one owner per wave; the table below it is draft 2's and still names each lane's files, with these changes.*

| Part | Lane | Owns, in addition to or in place of the table below |
|---|---|---|
| 1 | **B** | `internal/event/encode.go` (new) with its tests; `internal/playback/encode.go` and `recorder.go` (callers only); then `internal/expr/chain.go` (new), `registry.go` |
| 1 | **C** | `internal/plan/body.go` (the emission stage as a type), `plan.go` (a key per input) and their tests |
| 1 | **V** | `internal/validate/graph.go` and its tests; `docs/language/errors.md`, `SPEC.md` §4.2, `SEMANTICS.md`'s idleness paragraph, one new file under `docs/language/invalid/`; `internal/expr/expr.go` (`invisibles`) and the `Bare` methods |
| 1 | **Q** | `docs/language/checks/executor.py`, `test_semantics.py` |
| 2 | **A** | `internal/pattern/**` |
| 2 | **C** | `internal/plan/pattern.go` (new) and tests; `internal/validate/scope.go`, `exprs.go`, `catalog.go` (E-PAT-007, E-PAT-008); `internal/runtime/stats.go`, `sync.go`, the root `stats.go` and `api/` goldens (failed outputs); `internal/playback/verdict.go`, `expect.go` (the wording); `conformance/notbuilt.json` |
| 2 | **Q** | `docs/language/examples/01-agent-kill-switch.cep`; `internal/playback/testdata/timed-approval.cep` (new); `internal/playback/pattern_cases_test.go` (the one registry); the state and order tests in `internal/pattern`, `internal/plan` and `internal/playback`; baselines; `equivalence_test.go` |
| 3 | **D** | `docs/language/examples/11-overdue-ack.cep`, `12-destination-policy.cep` (new) and the counts they move (`internal/validate/corpus_test.go:16-20`, `internal/parser/corpus_helpers_test.go:8-11`, `internal/playback/baseline_test.go:37-40`); `internal/playback/semantics_patterns_test.go` (the 25 ports) |
| 3 | **E** | as below |

| Lane | Owns |
|---|---|
| **A** | `internal/pattern/**` |
| **B** | W1: `internal/event/encode.go` (new) with its test; `internal/playback/encode.go`; `internal/expr/expr.go`, `registry.go`, a new `chain.go` and tests |
| **C** | W2: `internal/plan/plan.go`, `body.go`, new `pattern.go` and tests; `internal/validate/scope.go`, `exprs.go`, `catalog.go` and tests; with them `docs/language/errors.md` (the catalogue check reads both) and `conformance/notbuilt.json` (a listed file that deploys is red) |
| **Q** | W2 and W3: `docs/language/examples/01…`, `08…`; `docs/language/checks/executor.py` and `test_semantics.py`; `internal/playback/semantics_patterns_test.go`, `pattern_cases_test.go` (the §6 table), `testdata/log/gen_oracle.py` and its fixtures, `equivalence_test.go`; `conformance/baseline/01…`, `08…`, `torture` files; `baseline_test.go`'s two pins |
| **D** | part 2: the 11 other ports (same file, after Q), worked example 4 in `internal/plan`, the survey findings' files outside E's |
| **E** | part 2: `internal/pattern/**` after A; `internal/clock/rule.go`, `firegroup_bench_test.go`; `internal/runtime/stats.go`, `runtime.go`; `internal/playback/rule_corpus_helpers_test.go`, `tripwire_test.go` |
| **Coordinator** | `gate/current-sprint` and `gate/sprints.json` (PR 8); `gate/tripwire.json` (part 1: `drained_pending` for 01 and 08; part 2: `partial-count`) and with it `gate/nets.json`, whose net G2-98 searches for the old text; `internal/partition/partition.go`'s one line; SPEC, SEMANTICS, the ADRs, the sprint docs; the empty package before W1 |

## 5. Design notes and the panel (before code)

*Draft 3: the note exists as a draft, [s4-1-design.md](s4-1-design.md); the panel reads it, blind, with the sources. Of the questions below, the design answers P1 (every waiting match takes the event; its case D1), P3 (the order E0 to E5), P4 (on the event or by timer, with the order test between keys), P5 (one timer per match stays: two per key would still allocate, §0a.12), P8 (captures are lent and cleared; a panic resets the key) and P9 (which table copy an output reads). The panel attacks those answers. P2, P6 and P10 stay open questions for it; P6's measurement is the design's part 6.*

One note, `s4-1-design.md`, by the coordinator from §2 and §6. **Blind panel of three:** (1) a breaker who re-implements the matcher in Python from SEMANTICS and SPEC only, without reading the executor or this draft, and compares outputs on §6 and on random logs; (2) a challenger for the state of the art; (3) an architect who runs a pre-mortem and a red-team pass. S5's writer move and S6 are refactors and need not wait for the panel; S1 and the semantics of Q2–Q4, Q6 and Q7 do.

- **P1 — who takes an event?** Every match in progress waiting for it (SEMANTICS §6.2, the executor), against ADR-0013's "earliest". Facts: §0.3's run; with every-match, two matches can fill on one event and the skip keeps the oldest (§6 E1). Is there a log where every-match gives a wrong alert?
- **P2 — errors.** If Q3 is answered as recommended: a failed step condition leaves that match where it was; a failed absence condition does not defeat (so the alert still fires). Is firing the safe side for every rule? A failed `select` at completion follows Q6's answer: attack it with several matches ready on one event, and with several due in one group.
- **P3 — the order inside one event:** absences, steps, completion, skip, spawn (S1). One event can defeat one match, advance another, complete a third and start a fourth. Attack each pair (§6 M1–M3, E4, E7).
- **P4 — completion on the event or by timer.** D4 decides. Facts: several matches at one instant for one key; keys completing at one instant come out in key-birth order by timer, but in the events' own order on the event. Can the output order between keys differ between live and replay, or between 1 and 4 shards?
- **P5 — one timer per match, or one per key.** Today's plan: one per match, reused (S4). Alternative ([the S3.1-1 decisions review](../reviews/s3-1-1-decisions-architecture.md), D1-4, rated later): one discard timer per key at its oldest match, since matches expire in start order; the clock's heap then grows with keys, not matches. Which is simpler to prove right under `CheckTimers`, and which is faster at 1,000 matches per key?
- **P6 — cost per event with many matches in progress.** Linear in the matches of that key. What do Flink CEP, Esper, Siddhi and SASE do (shared buffers, an index on the equality `sessionId == read.sessionId`)? Is an index worth it before v0.1.0, or is a measured, warned ceiling enough? No answer may drop a match.
- **P8 — kept events and faults.** `Tables` is nil in kept events. What state is left by a panic between completion and skip, or by a key reset? (Reuse, part 2, adds: where can a released match still be read?)
- **P9 — tables at completion.** D5 of S3.2a-1: a timer sees the tables as at the arrival that fired it. The kill switch's `not in ApprovedDestinations` is judged when the egress arrives. A `select` that reads a table is judged minutes later. Is that the reading a rule author expects, and is it stated?
- **P10 — evidence.** The shape from Q4; a captured `object` attribute nests two to three levels deeper inside it, and the log reader refuses text beyond its depth limit (`internal/event/scanner.go:146`). Which limit applies, and who reports it?

## 6. Counter-examples (listed before coding; each becomes a row of the case table, §7.1 line 2a)

Unless said otherwise: 01's shape, key = agent, `within 5 min`, `for 5 min`, `every`, watermark 2 min; R = read, E = egress, H = approval, s1 and s2 = sessions; times on 2026-01-01. "→ 10:05" = one alert stamped 10:05. **Every outcome was run on the reference executor** except those marked "derived".

**Absence.** (A1) R 10:00, E 10:03 → 10:05. (A2) H 10:01 before E 10:03 → none. (A3) H at 10:05:00.000 → none. (A4) H at 10:05:00.001 → 10:05. (A5) H at 10:00:00.000, after R in stream order → none. (A6) the same instant, H ordered before R → 10:05. (A7) E at 10:05:00.000 → 10:05. (A8) as A7 plus H at 10:05:00.000 → none. (A9) E at 10:05:00.001 → none.
**Bounds that differ.** (B1) `for 3`, E 10:04 → 10:04, on the event. (B2) `for 3`, E 10:03:00.000, H 10:03:00.000 after it → none. (B3) `for 8`, E 10:04 → 10:08. (B4) as B3 plus H 10:07 → none. (J1) two absences, N1 for 5 and N2 for 3: N2 at 10:03 → none. (J2) N2 at 10:03:00.001 → 10:05. (J3) N1 at 10:04 → none.
**Two sessions in one agent.** (C1) R s1 10:00, R s2 10:01, H s2 10:02, E s1 10:03, E s2 10:04 → s1 only, 10:05. (C2) both exfiltrate, no approval → s1 only, 10:05; the skip discards s2's match, since it started before s1's egress (one burst, one alert). (C3) s2 reads at 10:04, after s1's egress, E s2 10:06 → s1 10:05 and s2 10:09; 01's `output first every 10 min` then suppresses the second. (C4) H s1 10:03:30 → s2 fires, 10:06. (C5) an approval for another agent → 10:05.
**Which match takes an event.** (D1) A(x1) 10:00, A(x2) 10:01, B 10:02, C(x2) 10:03 → (A2, B, C). (D2) the same with C(x1) → (A1, B, C). (E1) A1 10:00, A2 10:01, B 10:02 → (A1, B) only. (E2) A1 A2 B1 B2 → one match. (E3) A1 B1 A2 B2 → two. (E4) `A -> A`: A1–A4 → (A1, A2), (A3, A4). (E5) A1–A3 → (A1, A2). (M3) `A -> A -> A`, A1–A4 → (A1, A2, A3): one event is one step per match.
**After a match.** (E6) `A -> A`, `and not N for 5`: A1 10:00, A2 10:01, A3 10:04 → (A1, A2) at 10:05; the match (A2, A3), waiting for 10:06, is discarded by the skip, and A3's own expires. (E7) the same with `and not N[x == a.x] for 5`, an N for A1 at 10:03 → (A2, A3), start 10:01, alert 10:06: A2 filled the first match and also started its own. (K3) two sessions waiting, both due at 10:05 → one alert, s1's. (G2) one step, `and not N for 5`: A1 10:00, A2 10:01 → two alerts, 10:05 and 10:06: the skip compares with the last captured event, not the alert's time. (G3) one step, no absence, two events at one instant → two matches.
**One event, two roles.** (M1) B is both the forbidden event and the next step, 10:01; a good B 10:02 → none: the defeat comes first. (M2) a second A defeats the first match and starts its own: A1 10:00, A2 10:01 → A2 only, 10:06. (M6) the first event never defeats its own match → 10:05.
**`once`.** (F1) A B A B → one. (F2) A1 10:00; A2 10:05:00.000 starts nothing (A1 is alive); A3 10:05:00.001; B 10:06 → (A3, B). (F3) A1 10:00, A2 10:04, B 10:05:00.001 → none. *F2 and F3 follow the executor of today; with Q7 answered as recommended both give (A2, B).* (F4) a defeat does not spend it: R 10:00, H 10:01, R 10:03, E 10:04 → 10:08. (F5) ttl 5: match, silence, purge, match again → two. (F6) the key returns at exactly ttl → one. (F7) one millisecond later → two.
**Purge with matches in progress.** (G1) one step, `within = for = ttl = 5` → fires at 10:05, before the purge. (N1) `A -> B`, `within = ttl = 5`: A1 10:00, A2 10:05:00.001, B 10:06 → (A2, B); A1's match and its timer are gone (derived). (N2) B at 10:05:00.000 → (A1, B).
**Order of arrival.** (H1) E 10:03 arrives before R 10:02 → 10:07. (H2) H 10:02 arrives after E 10:03 → none. (H3) H 10:02 arrives after an event of 10:04:00.001 → 10:05; on the actions stream it makes H construct-late, on the approvals stream stream-late. (H4) after an event of 10:04:00.000 → admitted, none. (K1) R and H at one instant, H arrives first, its stream is declared second → none. (K2) H 10:02 arrives when the actions stream has reached 10:09 → construct-late, counted, 10:05.
**Duplicates.** (I1) the same read twice → one alert, the first read in the evidence. (I2) the same egress twice → one alert, the first egress.
**08's shape.** (N3) public read s1 10:00 and s2 10:01, public write s1 10:02 (too early), private read s1 10:03, public write s2 10:04, public write s1 10:05 → s1 only: (10:00, 10:03, 10:05).
**Rate limit.** (L1) `every a = A and not N for 5`, `output first every 10 min`, A at 10:00, 10:10:00.000 and 10:10:00.001: matches end 10:05, 10:15:00.000, 10:15:00.001 → 10:05 and 10:15:00.001.
**Not on the executor (derived).** (X1) Q2: an absence naming `egress` in 01 → E-PAT-007 at deploy; the executor raises `KeyError`. A step naming itself or an earlier step passes; naming a later one → E-PAT-007. (X2) Q3: match 1 holds `n = 0`, match 2 `n = 5`; the condition `10 / a.n > 1` errors for match 1 only → match 2 fires, `Errored` = 1. (X3) a panic in a condition → the key resets, `Panics` = 1, the next match works, its captures are not the old ones. (X4) an agent key that is null on one of two streams → `KeyErrors` + 1, matches untouched.

**From the QA review** (run on the executor unless marked). (V1) R s2 10:00, R s1 10:01, H s2 10:02, E s2 10:03, E s1 10:04 → 10:06, s1 only; an engine deaf to approvals gives 10:05 s2, one that ignores the session gives none. (V2) D1, then C(x1) 10:04 → still (A2, B, C) only. (V3) `A -> B and not N for 5`: A1 10:00, A2 10:01, N 10:02, B 10:03 → none; control without N → (A1, B). (V4) `A -> B and not B[x == a.x] for 5`: A1(x1) 10:00, A2(x2) 10:01, B(x1) 10:02 → (A2, B), 10:06. (V5) `for 3`: R s1 10:00, R s2 10:01, E s2 10:02, E s1 10:03:30 → s1 only, 10:03:30; control without E s1 → s2, 10:04. (V6) `for 3`: R 10:00, H 10:03:30, E 10:04 → 10:04. (V7) E 10:03; actions reach 10:07:00.000, then H 10:05:00.000 → none; actions at 10:07:00.001 → H construct-late, 10:05. (V8) no approvals, the log not ended: an action at 10:07:00.000 → nothing yet; at 10:07:00.001 → 10:05. (V9) `A -> A and not N for 5`: A1 10:00, A2 and A3 10:01, A4 10:04 → (A1, A2) 10:05, (A3, A4) 10:06. (V10) `A -> B and not N for 5`: A1 10:00, B1 and A2 10:02, B2 10:03; B declared first → 10:05 and 10:07; A first → 10:05. (V11) two agents: R a1 10:00, R a2 10:01, E a2 10:02, E a1 10:03 → a1 10:05, a2 10:06, each with its own events. (V12) K3, then R a2 10:06, R a3 10:07, E a2 10:08, E a3 10:09 → a1 10:05, a2 10:11, a3 10:12. (V13) three matches waiting, one jump of ten hours → 10:05, 10:07, 10:09, as step by step. (V14) start at −2:00 before 1970, H at 0 → none; without H → +3:00. (V15) `sessionId` optional and null in read and egress → none.
**From the architecture review.** (W1) A(x1) 10:00, A(x2) 10:01, then B(x2) and B(x1) at 10:02, `b.x == a.x` → (A2, B(x2)): the first event in order completes its match, and the skip drops A1. (Y1) `-> b = B[text_invisibles]`, only b flagged → match; (Y2) only a flagged → none; (Y3) `and not N[text_invisibles]`, only a flagged → the match stands (Y1–Y3 derived).
**X3, completed:** a panic loses every match in progress of that key, and only of that key: another agent's match on the same shard still fires.

**From the independent review (draft 3).** The design's part 1 §11 and part 5 §1 add F8 to F12 (`once`: one alert whatever is still waiting; a failed output does not use it up; a second match may start) and R1 to R6 (a suppressed output is a completed match; a failed output releases one match and the next is offered; a timer group is walked to its end; the output is made before the rate limit sees it). Its part 4 adds 52 traces for the kill switch (K01 to K24), the destination-only variant, the overdue acknowledgment (M01 to M11) and the timed rule (T01 to T15), each derived by hand twice, and ten cases of clock progress and of validation (L1 to L10). **Every row above that says "01's shape" runs on the timed rule** (`internal/playback/testdata/timed-approval.cep`), and every approval in it carries `approvedAction: 'send'`; without it no approval defeats. F2 and F3 give (A₂, B), by decision 4 of 2026-12-27. All rows live in one registry with one pinned count (§7.1, line 2a).

*Which rows become named Python checks:* D1, E7, M1, M2, C2, F2, J2, E4, F4, V2, V3, V4 and V5, each shown red with the rule it guards changed. With them the harness catches all 15 of QA's wrong executors (3 today). A2–A4, B1, E1–E3 and F1 repeat ported checks and are kept once.

## 7. Test plan per lane (the rig proves the line)

### 7.1 Acceptance

| Lane | Acceptance → rig, and how it goes red |
|---|---|
| Q, C | **1.** *(draft 3: 01 is the kill switch of the design's part 3. Its expects: fire stamped at the send, 10:03, with the full `evidence`; a send with a grant → nothing; two reads and no send → nothing; two sessions → one alert (K12). The timed rule's V1 is a row of the registry.)* 01's expects: fire at 10:05 with the full `evidence`; the defeat; two sessions (V1: 10:06, s1 only) → **conformance runner** (`TestCorpus`), and the T4 `notbuilt` row, which stays red until 01 deploys. Red first: against the stub nothing fires. Plants: absence end `<` for `≤`; approvals ignored; the session ignored; captures in arrival order, on a log that lists the egress before the read. |
| Q, C | **2.** 08's expects: N3's fire path and near miss → **conformance runner**. Plant: the step filter ignored. |
| Q | **2a.** *(draft 3: one registry for this plan's §6 rows, the design's traces and its `once` and failed-output cases, with namespaces `plan/`, `examples/` and `restart/`, one pinned count and a pinned set of ids.)* Every row of §6 passes in Go → **`internal/playback/pattern_cases_test.go`**, one table with its row count pinned; each row has its rule, its log and its outcome. The rows that show the skip (C2, C3, I1, K3) run on 01 without `output first`, which would hide a second alert. A row that expects nothing runs with its control, the same log without the defeater, which must fire: the stub alone cannot turn it red. |
| Q, D | **3.** *(reworded; draft 3: all 25 in part 3, as one unit)* the 25 checks of §7.2 pass in Go → **`internal/playback/semantics_patterns_test.go`** through the driver, one named subtest each; the test pins the count: 25. |
| E | **4.** *(part 3)* Spawning allocates nothing once a key is warm → **`testing.AllocsPerRun` pins in the `unit` row** (the mechanism ADR-0010's `allocgate` names): spawn + expire, spawn + defeat, spawn + skip, on one key; a key's first match is counted with its birth. In `internal/pattern`, and through the body in `internal/plan`. Red today by construction (§0.6). A double release panics. |
| C | **5.** *(item 5b; draft 3: after each completed outside operation, never in the middle of a callback, where the clock has taken a group off its list)* `partition.Rule.CheckTimers` after every step of the operator tests in `internal/plan` (`pattern` may not import `partition`): the pending timers equal those `State.Timers` derives, and the test asserts it saw a pending completion and a pending discard. Plant: one missed `Cancel`. |
| Q | **6.** The engine equals the corrected executor on generated logs → fixtures written by `gen_oracle.py` before the engine runs, compared per key; floors above 0 for fired by timer, fired on the event, defeated, skipped, expired, construct-late. The independent brute-force matcher and the metamorphic suite stay in S4.2, written by another agent, as its card says. |
| Q | **7.** *(draft 3: with the kill switch, which has one input, **and** the timed rule, which keeps two inputs and a timed absence in the live proof; the runs that end with `Stop` are S4.2's.)* Live equals replay with the kill switch's shape over two streams, on 1 and 4 shards, compared per key, under `-race` → **`TestLiveEqualsReplay`**. Plant: one program shared by two shards (built in `Build`, not in `NewBody`). |
| E | **8.** *(part 3)* `partial-count` for 01 and 08 on generated logs that span enough time (01 needs 420 s; a log spans under 400 s today), with few sessions, the rules' own literals and line 6's floors; the advisory ceiling is set from a measured run. Plant: one missed discard goes over it. |

**Lines added by draft 3** (each test and the change that makes it fail are in the design's part 5):

| Lane | Acceptance → rig |
|---|---|
| V | **9.** *(part 1)* A pattern rule that reads a stream with no `idle after` is refused with E-IDLE-001: a one-step pattern, a sequence, one with an absence, one with two streams; one report per stream; a plain rule is still accepted → `internal/validate`'s tests and one file under `docs/language/invalid/`. Red first: today's validator accepts the one-stream sequence. |
| B | **10.** *(part 1)* The writer's move changes no byte and no error: the existing byte, allocation and refusal tests pass unchanged, then `AppendCapture` writes an entry with the step's name between `batch` and `stream` → `internal/event`'s and playback's tests. |
| Q | **11.** *(part 1)* The reference gives F8, F9, F10, F12, R5 and the order control as the design derives them → `docs/language/checks/test_semantics.py`, each new check red against today's executor. |
| A, Q | **12.** *(part 2)* The invariants I1 to I5 of the design's part 1 hold at every return → `TestPatternLiveOrder`, `TestPatternDerivedTimers`, `TestPatternOnceState`, `TestPatternCaptureLifetime`. |
| C, Q | **13.** *(part 2)* A failed condition and a failed output affect one match and are counted in their own units; a failed output shows as `FailedOutputs` in a rule's public statistics → `TestPatternFailureIsolation`, the registry's R2 to R6, the `api/` golden. |
| C, Q | **14.** *(part 2)* Two bodies from one `Build` share nothing; an invalid configuration, a `select` that cannot compile and a group are refused by `Build` → `TestPatternBodyIsolation`, `TestPatternBuild`. |
| Q | **15.** *(part 2)* Order between keys and the table copy an output reads are as the design states → `TestPatternKeyOrder`, `TestPatternSnapshotAtCompletion`. |
| D | **16.** *(part 3)* Examples 11 and 12 deploy and their expects pass → the conformance runner; the corpus counts move with them. |
| E | **17.** *(part 3)* The measurements C1 to C9 of the design's part 6 are in the record, each with its end state and operation counts checked → the benchmarks; then the owner's choice (decision 4 of 2026-12-28). |

### 7.2 The harness checks, by name

The card's 18: **§6 (11)** 6.3 within at the boundary · 6.4 continuous absence · 6.4 approval at exactly +5 min defeats · 6.4 approval at +5 min +1 ms irrelevant · 6.4 completion rule · 6.4 RT-10 ordering · 6.4/6.5 kill-switch composite · 6.5 simultaneous completion · 6.5 skip-past-last · 6.5 partial tie-break · 6.5 restart. **Others (7)** 2.1/6.5 late drop · 2.1 watermark firing · 2.1 RT-01 empty approvals stream · 2.1 playback admission · 2.1 multi-stream watermark · 9 at-most-once marks · 9 TTL purge, check bypassed.
**Seven more, added since:** 6.4 walk · 6.5 skip (these two in part 1 with the eleven, and RT-01 of the 18, which shows that the engine does not wait for the end of the log) · 2.1 quiet, every input · 2.1 quiet, a source 2 s late · 2.1 pending timer · 2.2 same millisecond · 9 walk. **Total 25.** RT-09 (a derived stream) stays deferred to Phase 2.
Several are already asserted one level down with a test timer in place of a pattern (`internal/clock/harness_test.go`, `floors_test.go`; `internal/partition/rule_test.go`, `ttl_test.go`); those stay.

### 7.3 Hot-path numbers

Ground rule 13a applies to the paths this sprint refactors (S5 and S6 in part 1, S4 in part 2). The numbers below were taken **on battery and are a guide only**; W0 takes the baseline on mains power, median of 10.

| Benchmark | Guide today | Rule |
|---|---|---|
| plain body, event filtered out | 27 ns, 0 allocs | not 5 % slower (S6) |
| plain body, projected | 88 ns, 1 alloc | not 5 % slower (S6) |
| `RuleClock` fires a group | 498 ns, 0 allocs | not 5 % slower (S4) |
| `SendPath`, 1 shard, recorded | 975 ns, 4 allocs | not 5 % slower (S5's move) |
| schedule one discard under a new ref | 84–105 ns, 1 alloc | 0 allocs |
| new (part 2): event against 1 to 100,000 live matches | — | published; linear is expected, worse is a finding (P6) |

### 7.4 Survey findings taken

In the directories touched, 21 of the 106 are open. **Taken, all size S (9):** G4-118 (clock), G8-108 (event), G4-172 (partition), G4-145 (plan), G7-149 and G8-144 (playback), G8-168 (runtime), G4-224 and G4-225 (validate). **Next if there is room:** G8-133 (one timer-free test body in partition, which S3's tests touch). **Left on the list:** G8-103, G3-123, G8-107, G4-119, G4-120, G8-132, G8-141, G8-146, G8-147, G3-241, G8-176 (11).

*Verifiers at "done":* A: T2 + `-race` on `internal/pattern`. B: T2 + the playback and expr suites + the benchmarks of 7.3. C: T2 + every corpus file's verdict + line 5. Q: `grammar_check`, the Python harness, `make regen-baseline` showing only added blocks, line 7 under `-race`. D, E: T2 + the clock, partition and runtime suites under `-race` + the determinism and tripwire tests + the benchmarks of 7.3.

## 8. Risks and order

*Pre-mortem: it is the end of the sprint and the kill switch missed an attack. Why?*

1. **An event went to one match only, or in the wrong order** (P1, P3). *Mitigation:* the ADR annotated before code; D1, E7 and M1–M3 as named checks; line 6's fixtures.
2. **A reused match leaked an old capture into new evidence** — wrong evidence is worse than none. *Mitigation:* part 1 reuses nothing; part 2's list is per key, so a fault cannot cross agents; release clears captures and a double release panics; V11, V12, X3.
3. **A match and its timer drifted apart**, so an alert never fired or fired twice. *Mitigation:* `State.Timers` derives them; `CheckTimers` after every step.
4. **One bad event blinded the rule** (§0.13). *Mitigation:* Q3; X2.
5. **A flood of reads slowed the shard for every key on it.** *Mitigation:* measured (7.3), warned, never dropped; an index is P6's to argue.
6. **The evidence shape changed after users read it.** *Mitigation:* Q4 before code; the text is in SPEC and in 01's expect.
7. **The timer reuse broke the clock.** *Mitigation:* it waits for part 2, under part 1's nets, in its own commit; the trial copy passed the four suites above it; the clock's own suite has to pass whole with the one helper changed.

8. *(draft 3)* **The test material was derived from a reference that is wrong in three places.** *Mitigation:* the expected results were derived by hand, twice and separately, before any run; the reference is corrected first, each correction shown red (item 4a); a reference result never updates an expected value.
9. *(draft 3)* **The kill switch trusts a field the gateway sets.** A wrong `hasSendGrant` is outside what the engine can see. *Mitigation:* the field is required, a record without it is refused and counted (decision 9 of 2026-12-28), and the example says what the producer must guarantee.

**Order:** W0 → the panel and G1 → W1 → W2 → W3 → part 2. *(Draft 3: part 1's refactors and its refusal run beside the panel; nothing of part 2 is coded before G1.)* What drives it: Q6 and Q7 decide S1, so they are answered before the panel; lanes C and Q need S1's shape, not its code; `chain` has to land before 01 and 08 can leave the not-built list.

## 9. Lane briefs (skeletons; the coordinator adds paths, worktree and the report file)

*Draft 3: each brief is written from the design note's part for its lane (matching: part 1; seams: part 2; examples and traces: parts 3 and 4; tests: part 5; measurements: part 6), quoting the decided values it relies on. The skeletons below keep their common part and their order; where a skeleton and the design differ, the brief follows the design.*

**Common to all:** your own worktree and branch; the pinned toolchain first (Go 1.27.5); write only to your owned files (§4); commit early; never push or merge; run the graph's impact query before you edit a function; tests on the real code (never a mirror); a breaker's red test is committed; comments say what the code does, without ids or dates; no tool attribution anywhere; never call anything an owner decision unless the owner made it; no open-ended shells; "done" = T2 `make check` exit 0 (read the `exit:` line) plus your verifiers; report to the session scratchpad, `s4-1/lane-<n>-report.md`, and your final message gives the commits, the measurements and the open items.

**Lane A — the core.** *Goal:* S1 exactly. *Stories:* spawn, advance, defeat, complete on the event, complete by timer, skip, expire, once, purge, walk. *Read:* SEMANTICS §6, §9, §10; SPEC §6.4; ADR-0013 as annotated; `internal/clock/rule.go`; §6 above. *Provides:* S1. *Order:* the state machine test-first in the order of §6. *Accept:* the §6 rows that need no plan. *Done:* T2 + A's verifiers. *Not in this lane:* reuse of matches or timers, `and` groups, projection, rate limit, any index on conditions, the fixtures (lane Q's).

**Lane B — evidence and the flag.** *Goal:* S5. *Read:* `internal/playback/encode.go`, `internal/expr/expr.go:145-165` and `:280-310`, `registry.go`. *Order:* the writer move (no behaviour change, golden bytes equal; run the impact query and state its CRITICAL rating first) → `Bare()` and `text_invisibles` (red: Y1–Y3 at expression level) → `chain` to Q4's shape. *Accept:* 7.3's rows; `chain`'s bytes equal the expect in 01; a stream without a time field shows `ts`. *Not in this lane:* the clock.

**Lane C — wiring and refusals.** *Goal:* a pattern rule deploys and runs through `partition`. *Read:* `internal/plan/plan.go`, `body.go`; `internal/validate/scope.go`, `exprs.go`, `bounds.go`; errors.md's rules for a new code. *Provides:* S2, S6; `pattern.New` called from `NewBody`, once per shard. *Order:* S6's move → the scope and `Config` → keys per input → projection, start and end → refusals. *Accept:* lines 1, 2 and 5; worked example 3 with its two parts swapped as a plant; every file in the not-built list refused with its listed words; X1, X2, X4. *Not in this lane:* the metric (part 2).

**Lane Q — the tests that say what right is.** *Goal:* the material of lines 1–3, 6 and 7, from the sources and the executor, before the engine runs. *Order:* the executor's corrections (one-step completion, Q3, Q6 and Q7 as answered), each with a check red first → the 13 named Python checks → 01 and 08's expects by hand, confirmed on the executor → the §6 table and the fixtures → the 14 ports → baselines → live = replay last. *Accept:* each expect and check that should fire seen red against the stub; each that should stay silent seen red with its plant. *Not in this lane:* any production file.

**Lanes D and E (part 2).** D: the 11 ports; worked example 4 (types by position) and null parts; §7.4's nine. E: the freelist, S4, line 4's pins, then `PartialsHigh`, the generated logs with floors, the ceilings, the flood benchmark; its freelist and S4 commits get a blind review before the merge.

## 10. Reviews of this plan check

*Full loop: the architect reviewer and the QA agent each read this draft blind (not each other's findings) before it goes to the owner ([§8](00-sprint-model.md#8-reviews-architecture-and-qa-at-every-stage)). The author of this draft reviews none of it. Ranked on the [ground rules' scale](../ground-rules.md); each finding gets a disposition here.*

*Both reports, 2026-12-27: "ready for the owner after the named fixes". The coordinator re-ran QA's scripts and read the code behind A1, A3, A4, A6, Q4, Q7, Q11 and Q14; all stand.*

| # | Reviewer | Severity | Finding | Disposition |
|---|---|---|---|---|
| A1 | architect | blocker | `text_invisibles` in a pattern reads the first step's event | fixed in the plan: §0.21, S5, item 3c, Y1–Y3 |
| A2 | architect | should-fix | the state cannot derive its timers; a match cannot be released | fixed: S1 (`NewState`; no stored due time) |
| A3 | architect | should-fix | the wrong writer moves; no event time; two more implementers | fixed: S5, W0 |
| A4 | architect | should-fix | a list per shard is a design change with a cross-agent risk | fixed: per key, as accepted; §0.7 |
| A5 | architect | should-fix | no rule for a `select` that fails at completion | Q6; S1's `Out` |
| A6 | architect | should-fix | wrong fact about the executor's completions | fixed: §0.8; lane Q corrects the executor |
| A7 | architect | should-fix | the oracle is S4.2's and must not be the author's | fixed: §7.1 line 6 |
| A8 | architect | should-fix | pattern rules go live in part 1 with no live test | fixed: line 7 in part 1; the growth is stated |
| A9 | architect | should-fix | changes to the card are not all listed | fixed: §11, Q8 |
| A10 | architect | should-fix | S3 has a simpler form | fixed: the alias; P7 closed |
| A11 | architect | should-fix | Q2 needs exact words | fixed: Q2 |
| A12 | architect | should-fix | the flood measurement stops too early | fixed: to 100,000, in part 2 |
| A13 | architect | later | W1; small corrections | fixed: §6 W1, S1, S4; `Stats.Errored`'s comment is lane C's |
| Q1 | QA | should-fix | 01 cannot show a broken skip | fixed: V1 in 01; line 2a; the owner's check |
| Q2 | QA | should-fix | §6 has no rig; the ported checks are weak | fixed: line 2a; 13 named checks |
| Q3 | QA | should-fix | nothing runs a pattern live on two shards in part 1 | fixed: line 7 with its plant |
| Q4 | QA | should-fix | generated logs can never fire 01 | fixed: lines 6 and 8, floors |
| Q5 | QA | should-fix | the oracle's author | as A7 |
| Q6 | QA | should-fix | E7 wrong as written | fixed: E7; V3 |
| Q7 | QA | should-fix | `once` can miss an attack | Q7 |
| Q8 | QA | should-fix | RT-01 comes only in part 2 | fixed: part 1; V8 |
| Q9 | QA | should-fix | two-stream keys deploy untested | fixed: worked example 3 in part 1 |
| Q10 | QA | should-fix | silent outcomes cannot be red against the stub | fixed: controls, line 2a |
| Q11 | QA | should-fix | lane A cannot run `CheckTimers` | fixed: line 5 in `internal/plan` |
| Q12 | QA | should-fix | half of the error question is missing | fixed: Q3; the executor learns the answer |
| Q13 | QA | should-fix | L1 without its rule | fixed: L1 |
| Q14 | QA | should-fix | a gate net breaks with the ceiling | fixed: §4, the coordinator |
| Q15–Q17 | QA | later | H3, the plant's log, X3 | fixed: §6, line 1 |

**The independent review, 2026-12-28.** A second reviewer, working alone from the public sources and then from the documents and the code, reviewed the feature and the design; the coordinator checked each finding at its source before accepting it. Ranks are the reviewer's.

| # | Severity | Finding | Disposition |
|---|---|---|---|
| R1 | blocker | example 01's second step tests no action: an agent that sent nothing matches, and the evidence can name the wrong event | fixed in the plan: decision 1; item 5a; the design's part 3 (K) and K02, K03 |
| R2 | blocker | any approval in the session cancels, whatever it approves, also after the send | fixed: decisions 1, 2, 9, 10; the timed rule kept as a test rule |
| R3 | blocker | `once`: a second waiting match alerts after the first success | fixed: the design's part 1, E3 and T1; F8 to F12 |
| R4 | blocker | a ready match keeps its `Discard` | fixed: part 1, E2, I2 |
| R5 | blocker | a timer group is not walked past an accepted completion | fixed: part 1, T1; R5 |
| R6 | blocker | one program per shard can share condition objects; `New` cannot fail in `NewBody` | fixed: part 2 §3 |
| R7 | blocker | the output has no row over the captures | fixed: part 2 §5.1 |
| R8 | blocker for timely live output | a one-stream pattern without an absence needs no `idle after` today | fixed: decision 3; item 3e |
| R9 | blocker for part 3 | a timer pool that clears on removal loses the callback's values | fixed: part 2 §8 |
| R10 | should-fix | the alias does not carry `Completion` into `plan` | fixed: part 2 §2 |
| R11 | should-fix | the writer has no step and recording has a private path | fixed: part 2 §6; item 2a |
| R12 | should-fix | no capacity contract; the build-up is quadratic; the release buffer is unbounded | decision 4; the design's part 6; item 10 |
| R13 | should-fix | counters without units; `Errored` would mix events and matches | fixed: decision 8; part 1 §7, part 2 §9 |
| R14 | should-fix | order between keys, and the table copy an output reads, are untested | fixed: lines 15; part 5 §3 |
| R15 | should-fix | changing the flagship can remove the only live test with two inputs | fixed: line 7 keeps the timed rule |
| R16 | should-fix | a silent source reads as "nobody approved" | the disable hangs on a rule with no absence (decision 2); the alert's wording; the rest to the backlog (decision 7) |
| R17 | should-fix | S5.1's owner check promises one minute | fixed: decision 6, annotated on the card |
| R18 | later | two timers per key | rejected: a fired timer is forgotten by the clock, so it would still allocate (§0a.12) |

*Draft 3 itself is read blind by the architect reviewer and the QA agent before it goes to the owner; their findings and dispositions are added below.*

| # | Reviewer | Severity | Finding | Disposition |
|---|---|---|---|---|
| | | | *(pending)* | |

## 11. The owner's answers, and what is open

**Answered, 2026-12-27** ([the decisions](decisions.md#owner-decisions-2026-12-27--s41s-plan-check) have the options that were rejected):

- **Q1 — two sprints,** and small pull requests all along, never one large one at the end; heavy tests run in CI (§1).
- **Q2 — a rule that looks at a step that may not have happened yet is refused at deploy.** The check needs the rule's text only: steps have a written order, conditions name steps by name, and the engine watches for the forbidden event from the first step on.

  | Condition on | May name | Refused |
  |---|---|---|
  | a step | itself and earlier steps | a later step |
  | an absence (`and not`) | its own event and the first step | any later step |

  E-PAT-007, for `and not HumanApprovals[destination == egress.destination] for 5 min`: *this "and not" condition uses `egress`, but a HumanApprovals event can arrive before `egress` happens: use only `read`, or keep the values in a table and check them in the `egress` step.* The rewrite it names: `egress = AgentActions[… and destination not in ApprovedDestinations]`, the application adding a row when a person approves. Run on the executor: with X approved and data sent to Y, the table form alerts and an approval for the whole session does not. An approval for one agent **and** one destination cannot be written in v0.1 → [backlog](../product/backlog.md). Which step is first in an `(a and b)` group is S4.2's to define.
- **Q3 and Q6 — a calculation that fails affects its own match only.** A step's condition: that match does not take the event. An absence's condition: that event does not defeat, so the alert fires. The `select` at completion: that match is lost, nothing is skipped, `once` is not used up, and the next match gets its turn. Each failure is counted.
- **Q4 — the evidence is a list in step order;** each entry has the step, the stream and all original values: a log line's form plus `step` (names sorted, nulls written, `ts` beside them when the stream has no time field of its own, the batch id when there is one, a declared `text_invisibles` like any other field).
  `[{"attrs":{"action":"read","agentId":"a1","destination":null,"resource":"vault","sessionId":"s1","ts":"2026-01-01T10:00:00.000Z"},"step":"read","stream":"AgentActions"}, {"attrs":{…},"step":"egress","stream":"AgentActions"}]`
- **Q7 — with `once`, a second match may start while the first is open;** the first to complete raises the one alert.

**Answered, 2026-12-28** ([the decisions](decisions.md#owner-decisions-2026-12-28--s41s-plan-after-an-independent-review) have the options that were rejected):

- **Q5 — example 08 stays as published** (decision 12): its near-miss is the right events in the wrong order plus another session's write.
- **Example 01's rule is fixed, and two examples replace the one flagship** (decisions 1, 2): the kill switch stamped at the send; the overdue acknowledgment; the timed behaviour kept as conformance cases.
- **A pattern rule whose stream has no `idle after` is refused at deploy** (decision 3).
- **Capacity: measure, then decide, before v0.1.0** (decision 4).
- **Each fix keeps its test in its own sprint; the parts are re-estimated before they start** (decision 5). This draft is that re-estimate.
- **Two document lines corrected; four items to the backlog** (decisions 6, 7).
- **Failed outputs have their own public count; a send without the approval field is refused at intake; the policy lives in the rule; evidence is kept whole** (decisions 8 to 11).

**Open: Q9 — how S4.1 is cut, now that it sizes at 24.25 points and not 16.5.** The limit for one sprint is 13.
`part 1: writer, chain, keys per input, the idle rule, the corrected reference (4.75) · part 2: the core, the wiring, example 01, its tests, live = replay (12.25) · part 3: examples 11 and 12, the 25 ports, speed, the measurements (7.25)`
- **A (recommended): three sprints,** as §1 has them. *Pro:* each fits the limit and ends with something proven on its own; the riskiest code (the core) is alone with its tests in part 2. *Con:* one more sprint to open and close; the sprint plan prints three rows and three not-built entries move from the row S4.1 to S4.1-2, which the LAW Δ block shows.
- **B: two sprints, as decided on 2026-12-27,** with parts 1 and 2 together at 17 points. *Pro:* no relabel, one sprint fewer. *Con:* over the limit of 13 before any growth, and recorded sprints grew 25 to 30 %.
- If part 2 passes 13 while it is built, the order and table-copy tests (line 15) do **not** move, since they protect its code; the live = replay runs on 4 shards move to part 3 with the owner's consent.

**Open: Q8 — the approval of the plan (G0), with these changes to the card and the records:**
- *The card:* the examples (01 as the kill switch stamped at the send; 11 and 12 new; the timed rule a test rule); `idle after` required of every pattern rule; 25 ported checks, not 18, in `internal/playback/semantics_patterns_test.go`, in part 3; line 4 (no allocation) proven by Go tests in the `unit` row, in part 3; the items of the sizes table; the acceptance lines 9 to 17 of §7.1.
- *The marker and the not-built list:* as Q9 is answered (§1).
- *The records:* ADR-0013 annotated (§1 one program per rule and shard; §2 every waiting match gets the event; §4 `once` releases every match; §5 by decision 4 of 2026-12-27); ADR-0011 (`chain` is JSON text, `Row` grows); SEMANTICS and SPEC by the decisions of both days, with two new error codes, E-PAT-007 and E-PAT-008, and E-IDLE-001 extended; the reference executor corrected; a public field `FailedOutputs`.
- *Warnings only:* `drained_pending` for 01 and 08 and, in part 3, `partial-count`, both set from a measured run.
- `and` groups stay refused until S4.2.

**Owner's check additions** (refined from the diff at the end; draft 3, for part 2):
- *By running,* in the repository with the pinned Go first on the path: `go test ./conformance -run 'TestCorpus/01-agent-kill-switch.cep' -v`. Then, in `docs/language/examples/01-agent-kill-switch.cep`, in the first block, set the send's `hasSendGrant` to `true`: the test goes red, because the alert no longer fires. Set it back, and change the send's `action` to `'read'`: red again, for the same reason. Undo the edit. *(The command runs today and reports "not built until S4.1".)*
- *By running,* for the timed rule: the registry's row T05 passes with the approval at `10:05:00.000` (no alert) and T06 with `10:05:00.001` (the alert fires).
- *By reading:* the `evidence` text in 01's first expect (the read, then the send, each with all its values); the block with two reads and no send (no alert); the block with two sessions (one alert); and in the registry R5: two requests at one instant give two alerts.
- *LAW Δ lines to expect:* `gate/current-sprint` and `gate/sprints.json`; `conformance/notbuilt.json`; new baseline files; 01 and the new test rule; errors.md with two new codes and E-IDLE-001's wider reach; SPEC and SEMANTICS; the `api/` golden with `FailedOutputs`; in part 3, examples 11 and 12 with the corpus counts, and `gate/tripwire.json`.
