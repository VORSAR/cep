# S4.1 — plan check (2026-12-28, draft 5: four sprints, S4.1a to S4.1d; after two blind reviews of draft 3 and an independent one of draft 4; approved by the owner on 2026-12-28)

*Step 0 of the full loop ([00-sprint-model.md §6](00-sprint-model.md#6-the-full-loop)). Drafted read-only against `main` @ `18fc30b2` (tag v0.1.0-alpha.1). Every code claim cites `file:line` on that commit (main has moved to `080412b3` since, #120: documents, `tools.json` and comments only); "inferred" marks a reading not proven by a run. The owner's answers are in the decisions of [2026-12-27](decisions.md#owner-decisions-2026-12-27--s41s-plan-check) and [2026-12-28](decisions.md#owner-decisions-2026-12-28--s41s-plan-after-an-independent-review); nothing in §11 is open.*

***Draft 3** worked in an independent review of the plan and the design that came out of it, [s4-1-design.md](s4-1-design.md) ([§0a](#0a-what-the-independent-review-of-2026-12-28-changed)). **Draft 4** works in the architecture and QA reviews of draft 3 ([§10](#10-reviews-of-this-plan-check)) and the owner's cut into four sprints (decisions 13 and 14 of 2026-12-28). **Draft 5** works in an independent review of draft 4. Where §2 below and the design differ, the design holds. In this file and in the design a sprint is always named S4.1a, S4.1b, S4.1c or S4.1d; "part n" is a part of the design note.*

```
Sprints S4.1a–S4.1d — The pattern engine · routine: full · SP ≈ 29.25 as sized (card: 13, items 11; draft 2: 16.5; draft 3: 24.25) · cap 13 points and 2 weeks each
Entry (G0)   ☑ card complete and approved (Q8; decision 16 of 2026-12-28) ☑ dependencies merged (S1.1c-16 closed by #120, 2026-12-27)
             ☑ fits the cap, lanes ≤ 8 days (four sprints, decision 14) ☑ test material: making it is an item of each sprint
             ☐ `gate/current-sprint`: S4.1a with the opening pull request; S4.1b and S4.1c with the pull request that switches their rules on (§1)
             ☑ draft 3 reviewed by the architect (§10) ☑ draft 3 reviewed by QA (§10) ☑ answered by the owner (§11)
```
*At each sprint's G0 the full done-done block ([§13](00-sprint-model.md#13-done-done-the-exit-checklist)) is copied into its record.*

*(Annotated 2026-12-30: [the owner's decisions after the panel](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design) add five fixes and a limit to S4.1a (+3.75: 9.25), the five public numbers and the counting tests to S4.1b (+1.5: 12), and the shared part of a condition to S4.1d (+1.25: 8.5). In all 35.75. The tables below keep the sizes the plan was approved with.)*

*(Annotated 2026-12-30: for S4.1b, [s4-1b-plan-check.md](s4-1b-plan-check.md) holds the pull requests, tests, pins and sizes; its §6 lists what it replaces here.)*

| Sprint | What works at its end | SP | Built, if it grows like the others (25–30 %) |
|---|---|---|---|
| **S4.1a** the seams and the evidence | nothing new for a rule's author, but one refusal: a pattern rule whose stream declares no `idle after` | 5.5 | about 7 |
| **S4.1b** sequences | A, then B, then C; `once` and `every`; the evidence; the kill switch (01), the destination variant (12) and the three-step flow (08) fire, in playback and live from Go | 10.5 | about 13.5 |
| **S4.1c** missing events | "and no C for five minutes"; the overdue acknowledgment (11), the timed rule, `torture/comments` | 6.0 | about 8 |
| **S4.1d** the ported checks, speed, the measurements | the 25 ported checks; no allocation on a warm key; the numbers for the owner's choice on capacity | 7.25 | about 9 |

**SP as sized** (calibration, sprint-plan.md:37: `internal/event` = 1, the pattern core = 5; every number is an estimate; "D" is the design note's part).

| # | Item | Draft 3 | a | b | c | d | Why it moved in draft 4 |
|---|---|---|---|---|---|---|---|
| 1 | the core, `internal/pattern`, without reuse. **b:** steps, the start, `within` and its discard, the skip, `every` and `once`, ready matches, counters, `Walk`, the head index (E0, E2 to E5, T2, T3). **c:** absences, waiting matches, completion timers, a group walked to its end (E1, T1) | 5.0 | | 3.0 | 2.25 | | cut along the absence line; 0.25 for going back in |
| 2a | the canonical event writer moved to `internal/event`; the string and time writers and the range error exported | 1.25 | 1.5 | | | | three callers and four helpers were not listed (A6) |
| 2b | `AppendCapture` and `chain`, after G1 | 0.5 | 0.5 | | | | |
| 3a | the emission stage as a type; a key per input stream | 1.0 | 1.0 | | | | |
| 3b | `Row.Event`, `Scope.Schema`, `Scope.Bare` on every implementer; `text_invisibles` reads its own step's event | 0.5 | 0.5 | | | | |
| 3c | plan wiring: `compile` with the check, the output and its row, the body, `FailedOutputs` through to the public statistics; in c the completion callback | 1.75 | | 1.75 | 0.25 | | |
| 3d | refusals: E-PAT-007, E-PAT-008; "a logical and group" until S4.2; "a timed absence" until S4.1c | 0.5 | | 0.5 | | | |
| 3e | E-IDLE-001 for every pattern rule | 0.5 | 0.5 | | | | |
| 4a | the reference executor's corrections and the named Python checks | 1.0 | 1.0 | | | | |
| 4b | harness ports: 25 | 2.5 | | | | 2.5 | |
| 5a | test material: the registry, its pins and its controls; 01 and 08's expects; the timed rule; baselines, whose block key learns to read a pattern | 2.5 | | 2.0 | 1.25 | | the reviews' new rows; a control for each silent row; the block key |
| 5b | the state, failure, order, table-copy and isolation tests | 2.0 | | 1.25 | 1.0 | | split with the code they protect |
| 5c | examples 12 (b) and 11 (c), with a block of several sessions or requests each | 0.75 | | 0.25 | 0.5 | | the block is QA's finding Q8 (§10) |
| 5d | the writer's remaining tests (a); the evidence bounds (b) | 0.5 | 0.25 | 0.25 | | | with the code they protect |
| 6a | live = replay on 1 and 4 shards, under `-race`; a live `Stop` on the kill switch | 0.5 | | 0.5 | 0.25 | | |
| 6b | the engine against the corrected reference on generated logs | untagged | | 0.25 | 0.25 | | it protects the core, so it stays with it (A12, Q7) |
| 7 | two-stream multi-part keys: worked examples 3 and 4, null parts | 0.25 | | 0.25 | | | such keys deploy with S4.1b |
| 8 | survey findings | 0.5 | | | | 0.5 | |
| 9 | speed: reuse of matches per key and of timers, the pins | 1.5 | | | | 1.5 | |
| 10 | the count of open matches; the capacity measurements C1 to C9 | 1.25 | | | | 2.5 | eleven measurements on two levels were far under-sized (A12) |
| 11 | gate material: rows, the not-built list with its test and its proof, nets re-anchored, corpus counts and goldens | none | 0.25 | 0.5 | 0.25 | 0.25 | it had no line (A2 to A4) |
| | **Total: 29.25** | **24.25** | **5.5** | **10.5** | **6.0** | **7.25** | |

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

1. **The sprint before this one closed after the draft.** #120 merged on 2026-12-27 and S1.1c-16's row is closed; `gate/current-sprint` still names it. → The marker may stay there until S4.1's record exists (`gate/runner/sprintid.py:239`), and it has to: once it reads S4.1, the T4 `notbuilt` row is red until 01, 08 and `torture/comments` deploy. *(Draft 4: with four rows the marker moves as §1 says: each sprint's not-built entries expire only when the marker reaches that sprint.)*
2. **25 harness checks run on the pattern engine, not 18, and their named home is wrong.** The mapping (sprint-plan.md:110) counts the 40 checks of 2026-11-02; the harness has 50 now. Seven of the ten added since drive the pattern engine. The list by name is in §7.2. `conformance/semantics_test.go` does not exist, and testing.md's table keeps a check in `conformance/` only "when it needs public packages only". These checks stop the clock before the end, send ticks and read late counts, so they need `playback.Driver` (`internal/playback/driver.go:29`, `:33`, `:62`, `:116`). → home `internal/playback/semantics_patterns_test.go`; acceptance line 3 is reworded (§7).
3. **ADR-0013 §2 would miss a detection.** It says "the earliest-spawned live partial waiting on a matching step consumes it" (ADR-0013:21). SEMANTICS §6.2 (:110) gives the event to every match in progress, and the executor does so. Run: A(x1) 10:00, A(x2) 10:01, B 10:02, C(x2) 10:03 with `c.x == a.x` → the match (A2, B, C) fires; under the ADR's words B goes to A1 only, and nothing fires. → annotate the ADR before any code; §6 D1 is the test; P1.
4. **ADR-0013's types cannot be written where it puts them.** §1 compiles "a `model.PatternBody`" and §2 "implements `partition.OpState`"; `internal/pattern` may import only event, clock, expr and metrics (`tools/importcheck/rules.json:14`). There is no `PatternBody` either; the type is `model.Pattern` (`internal/model/model.go:212`). → plan translates the model into the pattern's own `Config`; `pattern.State` satisfies `OpState` (`internal/partition/partition.go:20`) by its methods alone (S1, S2).
5. **Plan may not import clock, yet a body with timers must name `clock.Timer`.** `Body.OnTimers(in, fires []clock.Timer, tables any)` (`partition.go:53` on). Plan's edges have no clock (`rules.json`; confirmed by a graph query of its imports), and ARCHITECTURE §3 rule 4 says plan does "not import `clock`". The plain body embeds `partition.TimerFree` (`partition.go:37`; `internal/plan/body.go:151`). → an alias, `type Timer = clock.Timer`, in `partition` (S3): plan writes `OnTimers` itself, with no adapter and no new import edge, and the window kinds of S8 and S9 need nothing more.
6. **Spawning a match allocates today, whatever the freelist does.** `Schedule` makes a `&timer{}` for every new reference (`internal/clock/rule.go:359`). Measured: 1 allocation, 48 bytes, per scheduled discard under a fresh ref, fired or cancelled; 0 for a re-armed one. Acceptance line 4 would fail. A trial copy of `rule.go` that keeps fired and cancelled timers in a list and reuses them measured 0 in all four cases; the partition, runtime, plan and playback suites passed on it, and the clock's own suite but for one test. That test's helper has to change, because it holds `*timer` values after they fired (`internal/clock/firegroup_bench_test.go:31`). No exported signature changes, so `api/clock.golden` stays. → item 1b, S4, P5.
7. **The freelist stays per key, as accepted (ADR-0010 §1, ADR-0013), and comes in S4.1d.** Draft 1 wanted one list per shard. It would gain little: a new key already costs 5 allocations for its birth and purge before any match (run by the architect), and `live []*partial` allocates once per new key whatever the list does. It would risk a lot: a release fault could put one agent's data into another agent's alert; per key it stays inside one key. → no ADR change; the pin counts a key's first match with its birth, and 0 after it. S4.1b and S4.1c allocate each match and never reuse one, so a stale capture cannot exist while the matching itself is being proven.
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
14. **Plan keys one stream only.** `rule()` reads `Body.Source.Stream` (`plan.go:197`) and `key()` skips every other stream (`plan.go:226-228`); `Rule.Inputs` and `KeyAttrs` are already per input (`plan.go:58-59`). → item 3a: one entry per distinct stream, in the order the app declares its streams, a stream used by several steps listed once. In S4.1a it is proven by a unit test only, since plan still refuses every pattern; two-stream keys deploy with S4.1b, and item 7 runs worked examples 3 and 4 and the null parts there.
15. **Two rigs the card names do not exist as named.** (a) `allocgate` is no gate row; allocation pins are Go tests the `unit` row runs (`internal/plan/body_onevent_internal_test.go:116`, `internal/runtime/hotpath_allocs_internal_test.go`). That is enough for line 4; no new row is proposed. (b) `partial-count` is a name in a list (`internal/playback/rule_corpus_helpers_test.go:153`) and `"none"` in `gate/tripwire.json:5`; nothing measures it, and the generated corpora hold no pattern rule (`rule_corpus_helpers_test.go:34-50`). → item 10, S4.1d: a high-water count in `plan.Stats` → `runtime.RuleStats` (`internal/runtime/runtime.go:128`), not in the public `cep.RuleStats` (`stats.go:17`).
16. **The not-built list changes text for two files that stay red.** `06-once-and-group` (S7) and `torture/lexical` (S9.2) are listed as "a pattern body" (`conformance/notbuilt.json`); a wrong construct is red. They become "a text operator" or "a logical and group", whichever plan refuses first. Entries "name rows, never parts" (`notbuilt.json:3`, `gate/runner/notbuilt.py:61`), so `chain` has to land before S4.1b's rules are switched on: 01 and 08 both select it. `TestBaseline` needs new baseline files and its pinned 15 blocks moved (`internal/playback/baseline_test.go:40`). → item 5; LAW Δ lines.
17. **Card item 5 asks 08 for something that cannot happen.** 08 is partitioned by `sessionId`, so `sessionId == a.sessionId` is always true inside a key. 01 is partitioned by agent, where it can be false. → Q5.
18. **What the code already does, so nobody rebuilds it.** Late events: `Buffer` reports construct-late and `partition` counts it (`rule.go:338`, `partition.go:296`). An idle key's ttl: E-TTL-002 keeps ttl ≥ every `within` and `for`, and a match starts no later than the key's last activity, so a purge can only meet a match that is already overrun (inferred; §6 G1, N1). `Pending()` counts every timer except the ttl (`partition.go:499`), discards included, so `drained_pending` would count matches in progress as well as waiting alerts → forwarded to S4.2's drain case.
19. **Per-event work grows with the matches in progress for that key.** Every event is tried against each live match. A flood of sensitive reads by one agent makes later events slower (inferred: up to about 27 ns per live match, the cost of one filtered-out event today). → measured at 1 to 100,000 in steps of ten in S4.1d, and the owner sees the number: at 27 ns each, 333 sensitive reads a second by one agent for 5 minutes is 100,000 matches, about 2.7 ms for each of its events (inferred); P6. The 21 survey findings in the directories touched are listed in §7.4 with the ones taken.
20. **Size: 16.5 points in draft 2, 29.25 now, against a cap of 13.** → Q1, Q9, decisions 13 and 14 of 2026-12-28.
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
12. **Two timers per key (P5's alternative) would still allocate:** a fired timer is deleted from the key's map (`internal/clock/rule.go:301`). → one timer per match and the reuse in the clock stay; P5 is closed.
13. **Building n open matches costs about n²/2 visits,** and a limit on matches does not bound the release buffer. → decision 4; D6.
14. **The Python reference disagrees with the design in three places** (the `once` start, the release at the first success, the one-step completion): it changes first, each change shown red (item 4a).
15. **Outside the engine:** the product documents named no close neighbour (AgentCore temporal policies and Dogwood, Pipelock); S5.1's owner check promised "about one minute". → decision 6, annotated in place.

## 1. Routine, shape, waves

**Full loop**: pattern matching is on the list in [§5](00-sprint-model.md#5-choosing-the-routine-at-the-plan-check). One design note, [s4-1-design.md](s4-1-design.md), and one blind panel cover all four sprints; both come in S4.1a. The cut follows the feature: a sequence needs no completion timer, and the kill switch is a sequence, so it can fire before the code for missing events exists.

**S4.1a — the seams and the evidence** (5.5 points; ≤ 2 agents per wave). Plan still refuses every pattern body. *It is the first part of the feature and not a refactor wave of its own (sprint model §3): each change is one the next sprint cannot do without.*
- **W0, coordinator:** the opening pull request: the four rows, the marker, the record, the not-built entries (below).
- **W1:** lane B (the writer's move) + lane V (the new methods of `Row` and `Scope` on every implementer, `text_invisibles`; then E-IDLE-001).
- **W2:** lane C (the emission stage as a type; a key per input stream) + lane Q (the reference's corrections and the named Python checks).
- **Beside W1 and W2, read-only:** the blind panel on the design note: the breaker, the challenger and the architect, none of whom sees another's report. Then the design review and **G1**.
- **W3, after G1:** lane B (`AppendCapture`, then `chain`).
- *Built before G1 although the design describes it, and why:* the writer's move, the emission stage and the key per input (moves with unchanged bytes and results, §5); the new methods and `text_invisibles` (a wrong read in today's code, §0.21); E-IDLE-001 (decision 3 of 2026-12-28 fixes it); the reference's three corrections (each follows from a recorded decision: 4 of 2026-12-27, "at most once per partition instance", and D4). Everything else in the design waits for G1.

**S4.1b — sequences** (10.5 points):
- **W0, coordinator:** `internal/pattern` created with its doc comment and the stubs of `Check`, `New`, `Program` and `State`; S3's alias; the annotations of ADR-0011 and ADR-0013 and the SEMANTICS and SPEC texts of both days' decisions.
- **W1:** lane A (the core for sequences) + lane Q (the material derived before the engine runs: 01, 12, 08's expects, the registry).
- **W2:** lane C (refusals, `FailedOutputs`, wiring) + lane Q (the state, order, table-copy and isolation tests; generated logs).
- **W3:** lane Q (live = replay) + one angle of the blind break-it; then the second angle. Then the fix round.

**S4.1c — missing events** (6.0 points): **W1** lane A (absences, waiting matches, completion timers, the group) + lane Q (11, the timed rule, their rows). **W2** lane C (the completion callback; "a timed absence" no longer refused) + lane Q (the timer, order and live tests). **W3** the blind break-it on absences and timers, then the fix round.

**S4.1d — the ported checks, speed and the measurements** (7.25 points; the ports by the lighter routine, a blind review of the reuse commits): lane D (the 25 ports, the survey findings) + lane E (reuse of matches and of timers with their pins, the count of open matches, D6's measurements). It ends with the owner's choice on capacity (decision 4 of 2026-12-28). *(Annotated 2026-12-30, from the break-it on S4.1b ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 28): the measurements also cover what one busy agent does to agents on **other** shards and to other apps, whose alerts were lost, and the memory of a table whose rows are written one at a time while events wait for the clock: each waiting event keeps the copy of the table as it was, 1.4 GB for 500 one-row writes to a table of 20,000 rows. Also the room a key keeps after many open matches, about 0.5 MB after 10,000.)*

**Pull requests** (owner, 2026-12-27: small and early, never one large one at the end; each is green and mergeable on its own). Until number 15 the engine refuses every pattern rule; until number 18 it refuses every rule with an absence. So nothing half-built can run.

| # | Sprint | Pull request | Needs |
|---|---|---|---|
| 1 | — | this plan, the owner's answers of both days, the design note's draft, the backlog rows, the corrected document lines | — |
| 2 | a | the opening: four rows in the sprint plan and in `gate/sprints.json`; the marker and S4.1a's record; the three not-built entries on their new rows, with the test and the proof that copy them | the approval |
| 3 | a | the canonical event writer moves to `internal/event` (bytes and errors equal) | — |
| 4 | a | `Row.Event`, `Scope.Schema`, `Scope.Bare`; `text_invisibles` reads its own step's event (Y1 to Y3, at expression level) | — |
| 5 | a | E-IDLE-001 for every pattern rule | — |
| 6 | a | the emission stage as a type, and a key per input stream | 4 |
| 7 | a | the reference's corrections and the named Python checks | — |
| 7a to 7d | a | *(added 2026-12-30)* the clock's quiet rule, with its limit at real time · the refusal of a record dated too far ahead · the null check per element · the intake's nesting limit | 5 for the first |
| 7e | a | *(added 2026-12-30)* an empty value inside an absence found wherever it can turn the result | 7c |
| 8 | a | the design note after the panel; the ADRs' annotations (**G1**) | the panel |
| 9 | a | `AppendCapture`, then `chain` at expression level; the close-out | 3, 4, 8 |
| 10 | b | the refusals: E-PAT-007, E-PAT-008 | 8 |
| 11 | b | the core for sequences, with its own tests | 8 |
| 12 | b | `FailedOutputs` from `plan.Stats` to the public `RuleStats`, with the golden; it reads 0 until patterns run | 8 |
| 13 | b | plan wiring behind the standing refusal, with plan's own tests | 6, 9, 11, 12 |
| 14 | b | the test material that needs no engine: 12, 08's and 01's expects, the registry's rows for sequences | 8 |
| 15 | b | **sequences on:** the refusal narrowed to "a timed absence" and "a logical and group", the marker and the record, the not-built list, baselines, the registry run, live = replay. The blind break-it reads this branch before it is merged | 10, 13, 14 |
| 16 | b | the break-it's fixes that are left; the close-out | 15 |
| 17 | c | absences, waiting matches and completion timers in the core, with its own tests | 16 |
| 18 | c | **missing events on:** the callback, 11, the timed rule, the rest of the registry, the marker and the record, the not-built list, live = replay with two inputs. The blind break-it reads it before it is merged | 17 |
| 19 | c | the break-it's fixes that are left; the close-out | 18 |

S4.1d has four: the 25 ports · the reuse of matches and timers with their pins · the count and the measurements · the survey findings and the close-out.

**The marker and the not-built list.** An entry of `conformance/notbuilt.json` names a row of the sprint plan and expires when `gate/current-sprint` reaches that row. **An entry that names a part, such as `S4.1-2`, is refused** (`gate/runner/notbuilt.py:61`; draft 3 had this wrong); a letter row such as `S4.1b` is a row by the id grammar and is accepted as it is (run on `sprintid.row_of`). So number 2 prints the rows S4.1a to S4.1d in place of S4.1, and moves the entries of 01 and 08 to S4.1b and of `torture/comments`, which holds an absence, to S4.1c. The LAW Δ block shows the move; decision 14 is its reason, since the card said the cure is the engine and never a relabel. The marker moves to S4.1a with number 2, to S4.1b with number 15 and to S4.1c with number 18, each together with that sprint's record: between sprints it may stay on the closed row just before the first open one until that row's record exists (`gate/runner/sprintid.py:239`).

**What moves with a changed file** (each in the same pull request, by the coordinator; `nets-anchors` turns a stale net red from T2 on):

| Number | Gate material |
|---|---|
| 2 | `gate/runner/tests/test_notbuilt.py` (a hand copy of the nine entries), `gate/proofs/drivers/test_notbuilt_expired.py` (the first sprint due and its files), `gate/proofs/drivers/test_lawdelta_planted.py:158`, `:190` (toggles the marker between S4.1 and S4.2) |
| 4, 9 | nets `G2-70-invisibles`; `g7a-3-revert-runnable`, `g7a-3-revert-corpus` (the `chain` placeholder in `internal/expr/expr.go`) |
| 6, 13, 15 | nets `G2-85:07`, `G2-85:09`, `G2-85:clauses`, `G2-88` (`internal/plan/plan.go`) |
| 15, 18 | the two not-built files again, as entries leave; net `PR3Q-23` (it plants on "a text operator", which a second entry takes); `gate/tripwire.json` (`drained_pending`) with net `G2-98` |
| 14, 15 | with 01's new text (14): `internal/parser/testdata/golden/01-agent-kill-switch.json`, `tools/shape/testdata/corpus.golden`, `README.md:130`, `docs/language/SYNTAX.md`; when it deploys (15): `expect_test.go:154` |
| 9 | `internal/expr/runnable_test.go:12-40`: `chain` leaves the list of constructs that cannot run and gets a test of its bytes; a text operator and `count()` stay on it |
| 15 | `internal/plan/plan_test.go:189-201` expects 01 to be refused: a rule with a timed absence takes its place until 18, and one with a group until S4.2; 01 is asserted to build |
| 15, 18 | `internal/playback/baseline_test.go:220-269`: the block key refuses a pattern today, and a test pins that. In 15 it reads the stream and the tables of every step and of the `select`; in 18 those of every absence. An unknown body is still an error. Plants: a table only the second step reads, a stream only an absence reads. A failed output is written among a block's counts only when it is above zero, so no line that exists today changes |
| 14, 15, 18 | what each listed file is refused for (`conformance/corpus_test.go:51-63` compares the words). Plan refuses a group first, then a timed absence, then an expression. From 15: 06 "a logical and group", `torture/comments` and `torture/lexical` "a timed absence". From 18: `torture/lexical` "a text operator". Between 14 and 15, 12 has an entry of its own, "a pattern body" |
| 14 (12), 18 (11) | the corpus counts, 12 files today: `conformance/corpus_test.go:22`, `gate/proofs/drivers/test_conformance_planted.py:38`, `internal/validate/corpus_test.go:16-20`, `internal/parser/corpus_helpers_test.go:8-11`, `internal/playback/baseline_test.go:37-40`; a parser golden each |
| S4.1d | net `G2-65` (`internal/clock/rule.go`); `gate/tripwire.json` (`partial-count`) |

*Agents:* in S4.1a every job that touches no other job's files runs at the same time, the reviewers included (decision 16 of 2026-12-28). In S4.1b up to eight, as its files allow ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 19). After it two at once (ground rule 17; the owner's decision that the S4.x sprints run under it as written is of 2026-11-27), unless the owner says otherwise. The waves above and §4 say what waits for what.

*Changes from the card:* the cut into four; the examples (decisions 1 and 2 of 2026-12-28); items 2a's exports, 3b, 3c's public count, 3e, 4a, 5b, 5c, 5d, 6b, 7, 8 and 11 added; 25 ports and their home; line 4 proven by Go tests, in S4.1d.

## 2. Seams — signatures and stubs

> **Superseded in part (draft 3).** The signatures below are draft 2's. [The design note](s4-1-design.md), parts 1 and 2, replaces S1 (the program: `Check` and `New`, `OnTimers` in place of `OnCompletion`, the counters, ready as a state, `once`), adds to S2 (the output's own row, the body's fields), keeps S3 (the alias, with no kind named in `plan`), keeps S4 with a fixed order of copy, remove and clear, extends S5 (one writer with three entry points), and keeps S6. Its table "Changes from the Plan's §2" names each difference and its reason. A builder reads the design note.

**S1 — the pattern program (lane A → lane C).** Draft 2's signatures are gone from here, since two of them no longer hold (`New` returned an error, `OnCompletion` took one timer): see [the design](s4-1-design.md), parts 1 and 2 §2. *Stub:* `New` returns a program whose `OnEvent` never matches, so lanes C and Q build against it and their tests are red.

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
| matching, absence, completion, skip, `every`/`once`; in S4.1d the per-key freelist | `internal/pattern` (new) | `clock.Instance` timers (`rule.go:349`, `:365`) |
| timers reused (S4.1d) | `internal/clock` | `RuleClock` (`rule.go:194`, `:290`, `:349`) |
| the alias `Timer` | `internal/partition` | — |
| canonical JSON of a value and an event | `internal/event` | `playback.AppendValue`, `AppendEvent` (`encode.go:31`, `:155`) |
| which event a bare `text_invisibles` reads | `internal/expr` | `builder.invisibles` (`expr.go:155`) |
| `chain` | `internal/expr` | the descriptor (`registry.go:122`) and the placeholder (`expr.go:293`) |
| model → `Config`, keys per input, projection, refusal of groups | `internal/plan` | `Build`'s `rule()` and `key()` (`plan.go:194`, `:226`), `project`, the emission stage |
| a condition on a step not matched yet; `chain` out of order | `internal/validate` | `scope.at` (`scope.go:42`), the filter walk (`exprs.go:22`) |
| the partial high-water mark (S4.1d) | `internal/plan` → `internal/runtime` | `Stats`, `RuleStats` (`runtime/runtime.go:128`), `statsAck` (`runtime/stats.go:60`) |
| *(draft 3)* `idle after` required of every pattern rule | `internal/validate` | `timerReason` (`graph.go:285-298`) |
| *(draft 3)* failed outputs counted | `internal/plan` → `internal/runtime` → the root package | `plan.Stats` (`plan.go:66-70`), the runtime's `RuleStats` (`runtime/runtime.go:128`), `statsAck` (`runtime/stats.go:70`), `runtime/sync.go:148`, the public `RuleStats` (`stats.go:17`, `:48`), `api/exports.golden:62` |
| *(draft 3)* the output's row over the captures; `compile` with the check | `internal/plan` | new `pattern.go`; the plain body's `compile` is the model (`body.go:87-111`) |

## 4. Ownership — one owner per file per wave

| Sprint, wave | Lane | Owns |
|---|---|---|
| a, W1 | **B** | `internal/event/encode.go` (new) and its tests; `internal/playback/encode.go`, `recorder.go`, `trace.go`, `verdict.go` (callers only; the root's `sink.go:23` keeps calling playback's forward) |
| a, W1 | **V** | `internal/expr/expr.go` (the two interfaces, `invisibles`), `helpers_test.go`, `member_test.go`; the three new methods in `internal/plan/body.go` and `internal/validate/scope.go`; then `internal/validate/graph.go`, `operands_test.go`, `testdata/e-idle-001-pattern-no-absence.cep` (new); `docs/language/errors.md`, `SPEC.md` §4.2, `SEMANTICS.md`'s idleness paragraph |
| a, W2 | **C** | `internal/plan/body.go` (the emission stage), `plan.go` (a key per input) and their tests |
| a, W2 | **Q** | `docs/language/checks/executor.py`, `test_semantics.py` |
| a, W3 | **B** | `internal/event/encode.go` (`AppendCapture`); `internal/expr/chain.go` (new), `expr.go` (the placeholder at `:293`), `registry.go`, `runnable_test.go` and tests |
| b, W1–W2 | **A** | `internal/pattern/**` with `program_test.go` (all tests of the program alone) |
| b, W1 | **Q** | `docs/language/examples/01…`, `08…`, `12-destination-policy.cep` (new); `internal/playback/pattern_cases_test.go` (the registry); baselines and `baseline_test.go` (the block key) |
| b, W2 | **C** | `internal/plan/pattern.go` (new), `plan.go`, `plan_test.go`, `pattern_build_test.go` (new: `TestPatternBuild`); `internal/validate/scope.go`, `exprs.go`, `catalog.go`, `pattern_test.go` (new) and `docs/language/errors.md`; `internal/runtime/runtime.go`, `stats.go`, `sync.go`, the root `stats.go`, `api/exports.golden`; `internal/playback/verdict.go`, `expect.go` (the wording) |
| b, W2–W3 | **Q** | `internal/plan/pattern_internal_test.go` (new: timer agreement, isolation, failures, panic); `internal/playback/semantics_patterns_test.go` (new: progress, order, table copy); `testdata/log/gen_oracle.py` and its fixtures; `equivalence_test.go` |
| c | **A, C, Q** | the same files as in b, by the same lanes; **Q** adds `docs/language/examples/11-overdue-ack.cep` and `internal/playback/testdata/timed-approval.cep` (new) |
| d | **D** | the 25 ports in `internal/playback/semantics_patterns_test.go`; the survey findings' files outside E's |
| d | **E** | `internal/pattern/**`; `internal/clock/rule.go`, `rule_test.go`, `firegroup_bench_test.go`; `internal/runtime/runtime.go`, `stats.go`; `internal/playback/rule_corpus_helpers_test.go`, `tripwire_test.go`; the benchmarks in `internal/plan` and `internal/runtime` |
| all | **Coordinator** | everything under `gate/`; `conformance/notbuilt.json`, `corpus_test.go`; the corpus counts and goldens of §1's table; `internal/partition/partition.go`'s one line; SPEC and SEMANTICS outside lane V's paragraphs, the ADRs, the sprint documents |

## 5. Design notes and the panel (before code)

*Draft 3: the note exists as a draft, [s4-1-design.md](s4-1-design.md); the panel reads it, blind, with the sources. Of the questions below, the design answers P1 (every waiting match takes the event; its case D1), P3 (the order E0 to E5), P4 (on the event or by timer, with the order test between keys), P5 (one timer per match stays: two per key would still allocate, §0a.12), P8 (captures are lent and cleared; a panic resets the key) and P9 (which table copy an output reads). The panel attacks those answers. P2, P6 and P10 stay open questions for it; P6's measurement is the design's part 6.*

One note, `s4-1-design.md`, by the coordinator from §2 and §6. **Blind panel of three:** (1) a breaker who re-implements the matcher in Python from SEMANTICS and SPEC only, without reading the executor or this draft, and compares outputs on §6 and on random logs; (2) a challenger for the state of the art; (3) an architect who runs a pre-mortem and a red-team pass. S5's writer move and S6 are refactors and need not wait for the panel; S1 and the semantics of Q2–Q4, Q6 and Q7 do. *(Draft 4: §1 lists what S4.1a builds before G1, and why.)*

- **P1 — who takes an event?** Every match in progress waiting for it (SEMANTICS §6.2, the executor), against ADR-0013's "earliest". Facts: §0.3's run; with every-match, two matches can fill on one event and the skip keeps the oldest (§6 E1). Is there a log where every-match gives a wrong alert?
- **P2 — errors.** If Q3 is answered as recommended: a failed step condition leaves that match where it was; a failed absence condition does not defeat (so the alert still fires). Is firing the safe side for every rule? A failed `select` at completion follows Q6's answer: attack it with several matches ready on one event, and with several due in one group.
- **P3 — the order inside one event:** absences, steps, completion, skip, spawn (S1). One event can defeat one match, advance another, complete a third and start a fourth. Attack each pair (§6 M1–M3, E4, E7).
- **P4 — completion on the event or by timer.** D4 decides. Facts: several matches at one instant for one key; keys completing at one instant come out in key-birth order by timer, but in the events' own order on the event. Can the output order between keys differ between live and replay, or between 1 and 4 shards?
- **P5 — one timer per match, or one per key.** Today's plan: one per match, reused (S4). Alternative ([the S3.1-1 decisions review](../reviews/s3-1-1-decisions-architecture.md), D1-4, rated later): one discard timer per key at its oldest match, since matches expire in start order; the clock's heap then grows with keys, not matches. Which is simpler to prove right under `CheckTimers`, and which is faster at 1,000 matches per key?
- **P6 — cost per event with many matches in progress.** Linear in the matches of that key. What do Flink CEP, Esper, Siddhi and SASE do (shared buffers, an index on the equality `sessionId == read.sessionId`)? Is an index worth it before v0.1.0, or is a measured, warned ceiling enough? No answer may drop a match.
- **P8 — kept events and faults.** `Tables` is nil in kept events. What state is left by a panic between completion and skip, or by a key reset? (Reuse, in S4.1d, adds: where can a released match still be read?)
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
**`once`.** (F1) A B A B → one. (F2) A1 10:00, A2 10:05:00.000, A3 10:05:00.001, B 10:06 → (A2, B). (F3) A1 10:00, A2 10:04, B 10:05:00.001 → (A2, B). *(By decision 4 of 2026-12-27: a second match may start while the first is open. Today's executor gives (A3, B) and none.)* (F4) a defeat does not spend it: R 10:00, H 10:01, R 10:03, E 10:04 → 10:08. (F5) ttl 5: match, silence, purge, match again → two. (F6) the key returns at exactly ttl → one. (F7) one millisecond later → two.
**Purge with matches in progress.** (G1) one step, `within = for = ttl = 5` → fires at 10:05, before the purge. (N1) `A -> B`, `within = ttl = 5`: A1 10:00, A2 10:05:00.001, B 10:06 → (A2, B); A1's match and its timer are gone (derived). (N2) B at 10:05:00.000 → (A1, B).
**Order of arrival.** (H1) E 10:03 arrives before R 10:02 → 10:07. (H2) H 10:02 arrives after E 10:03 → none. (H3) H 10:02 arrives after an event of 10:04:00.001 → 10:05; on the actions stream it makes H construct-late, on the approvals stream stream-late. (H4) after an event of 10:04:00.000 → admitted, none. (K1) R and H at one instant, H arrives first, its stream is declared second → none. (K2) H 10:02 arrives when the actions stream has reached 10:09 → construct-late, counted, 10:05.
**Duplicates.** (I1) the same read twice → one alert, the first read in the evidence. (I2) the same egress twice → one alert, the first egress.
**08's shape.** (N3) public read s1 10:00 and s2 10:01, public write s1 10:02 (too early), private read s1 10:03, public write s2 10:04, public write s1 10:05 → s1 only: (10:00, 10:03, 10:05).
**Rate limit.** (L1) `every a = A and not N for 5`, `output first every 10 min`, A at 10:00, 10:10:00.000 and 10:10:00.001: matches end 10:05, 10:15:00.000, 10:15:00.001 → 10:05 and 10:15:00.001.
**Not on the executor (derived).** (X1) Q2: an absence naming `egress` in 01 → E-PAT-007 at deploy; the executor raises `KeyError`. A step naming itself or an earlier step passes; naming a later one → E-PAT-007. (X2) Q3: match 1 holds `n = 0`, match 2 `n = 5`; the condition `10 / a.n > 1` errors for match 1 only → match 2 fires, `Errored` = 1. (X3) a panic in a condition → the key resets, `Panics` = 1, the next match works, its captures are not the old ones. (X4) an agent key that is null on one of two streams → `KeyErrors` + 1, matches untouched.

**From the QA review** (run on the executor unless marked). (V1) R s2 10:00, R s1 10:01, H s2 10:02, E s2 10:03, E s1 10:04 → 10:06, s1 only; an engine deaf to approvals gives 10:05 s2, one that ignores the session gives none. (V2) D1, then C(x1) 10:04 → still (A2, B, C) only. (V3) `A -> B and not N for 5`: A1 10:00, A2 10:01, N 10:02, B 10:03 → none; control without N → (A1, B). (V4) `A -> B and not B[x == a.x] for 5`: A1(x1) 10:00, A2(x2) 10:01, B(x1) 10:02 → (A2, B), 10:06. (V5) `for 3`: R s1 10:00, R s2 10:01, E s2 10:02, E s1 10:03:30 → s1 only, 10:03:30; control without E s1 → s2, 10:04. (V6) `for 3`: R 10:00, H 10:03:30, E 10:04 → 10:04. (V7) E 10:03; actions reach 10:07:00.000, then H 10:05:00.000 → none; actions at 10:07:00.001 → H construct-late, 10:05. (V8) no approvals, the log not ended: an action at 10:07:00.000 → nothing yet; at 10:07:00.001 → 10:05. (V9) `A -> A and not N for 5`: A1 10:00, A2 and A3 10:01, A4 10:04 → (A1, A2) 10:05, (A3, A4) 10:06. (V10) `A -> B and not N for 5`: A1 10:00, B1 and A2 10:02, B2 10:03; B declared first → 10:05 and 10:07; A first → 10:05. (V11) two agents: R a1 10:00, R a2 10:01, E a2 10:02, E a1 10:03 → a1 10:05, a2 10:06, each with its own events. (V12) K3, then R a2 10:06, R a3 10:07, E a2 10:08, E a3 10:09 → a1 10:05, a2 10:11, a3 10:12. (V13) three matches waiting, one jump of ten hours → 10:05, 10:07, 10:09, as step by step. (V14) start at −2:00 before 1970, H at 0 → none; without H → +3:00. (V15) `sessionId` optional and null in read and egress → none.
**From the architecture review.** (W1) A(x1) 10:00, A(x2) 10:01, then B(x2) and B(x1) at 10:02, `b.x == a.x` → (A2, B(x2)): the first event in order completes its match, and the skip drops A1. (Y1) `-> b = B[text_invisibles]`, only b flagged → match; (Y2) only a flagged → none; (Y3) `and not N[text_invisibles]`, only a flagged → the match stands (Y1–Y3 derived).
**X3, completed:** a panic loses every match in progress of that key, and only of that key: another agent's match on the same shard still fires.

**From the independent review (draft 3).** The design's part 1 §11 and part 5 §1 add F8 to F12 (`once`: one alert whatever is still waiting; a failed output does not use it up; a second match may start) and R1 to R6 (a suppressed output is a completed match; a failed output releases one match and the next is offered; a timer group is walked to its end; the output is made before the rate limit sees it). Its part 4 adds 52 traces for the kill switch (K01 to K24), the destination-only variant, the overdue acknowledgment (M01 to M13) and the timed rule (T01 to T15), each derived by hand twice, and ten cases of clock progress and of validation (L1 to L10). **Every row above that says "01's shape" runs on the timed rule** (`internal/playback/testdata/timed-approval.cep`), and every approval in it carries `approvedAction: 'send'`; without it no approval defeats. F2 and F3 give (A₂, B), by decision 4 of 2026-12-27. All rows live in one registry (§7.1, line 2a).

**From the QA review of draft 3 (draft 4), each run on the reference.** (N4) `every a = A -> b = B -> c = C within 5 min`: A 0, B 3, C 6 → none; (N5) C at 5 → one, stamped 5; (N6) C one millisecond later → none: the limit counts from the first step, not from the last one taken. (K25) the kill switch, R a1 0, R a2 1, E a2 2, E a1 3 → a2 at 2 **and** a1 at 3, nothing suppressed; an engine with one rate-limit mark for all keys gives a2 only. (K26) R s1 0, R s2 1, E s2 2, E s1 3 in one agent → s2's alert at 2, with s2's read; an engine blind to the session names s1's read. (T16) the timed rule, R 0, an approval of another action 9, E 3 → none, and the send is construct-late, counted once; (T17) its control, E before the approval → 5. (M14) Q q1 0, Q q2 8, an acknowledgment of q1 stamped 5 → q1 at 5 and q2 at 13, one construct-late.

**From the review of draft 4 (draft 5).** Each was run on the reference but X5, which it cannot express. *Two inputs without an absence*, which no row had; `A -> B within 5 min`, both inputs with two minutes' allowance: (Z1) A(x) 0, A(y) 5, B(x) 3, in that order of arrival → (A(x), B) at 3; (Z2) the same with A(y) one millisecond later → none, and B is construct-late, once. (Z3) worked example 3, a key whose parts sit in a different order on the two streams: a request (a, b) 0, two decoys that differ in one position each, the answer 3 → the pair at 3. (Z4) worked example 4, parts of two types: A(a1, 1) 0, B(a1, 2) 1, B(a1, 1) 2 → the second B at 2. (Z5) A and B at one instant, A's stream declared first → the pair; (Z6) B's declared first → none. X4 runs on two such streams, one key part optional. *Three steps:* (N7) A 0, B1 1, B2 2, C 3 where C asks for B2's value → none, since the match took B1; (N8) C asks for B1's → one at 3. *A condition that fails and is asked again:* (X5) A 0, B(n=0) 1, B(n=2) 2, the second step asking `10 / b.n > 1` → (A, the second B) at 2, one event with a failed condition: the match that met the error is still there. F1 to F3, F5 to F7 and X2 hold no absence.

**Which sprint runs which row.** A row belongs to S4.1c when its rule holds an absence, otherwise to S4.1b.

| Namespace | S4.1b (sequences) | S4.1c (missing events) |
|---|---|---|
| `plan/` (this section) | 36: D1, D2, E1 to E5, M3, G3, F1 to F3, F5 to F7, N1 to N8, X2, X4, X5, V2, W1, Y1, Y2, Z1 to Z6 | 54: A1 to A9, B1 to B4, J1 to J3, C1 to C5, E6, E7, F4, G1, G2, H1 to H4, I1, I2, K1 to K3, L1, M1, M2, M6, V1, V3 to V15, Y3 |
| `examples/` (the design's part 4) | 26: K01 to K26 (K17 and K18 on example 12) | 31: M01 to M14, T01 to T17 |
| `restart/` (the design's part 5) | 6: F10, R1, R2, R4, R6, R7 | 8: F8, F9, F11, F12, R3, R5, R8, R9 |
| **Rows** | **68** | **93** |

X1 (a deploy refusal) and X3 (a panic) are named tests of their own, not registry rows.

*Which rows become named Python checks:* D1, E7, M1, M2, C2, F2, J2, E4, F4, V2, V3, V4 and V5, each shown red with the rule it guards changed. With them the harness catches all 15 of QA's wrong executors (3 today). A2–A4, B1, E1–E3 and F1 repeat ported checks and are kept once: in the registry, since the ports come later (S4.1d).

## 7. Test plan per lane (the rig proves the line)

### 7.1 Acceptance

*Draft 4: one table, each line with its sprint. The numbers are draft 2's and 3's.*

| Line | Sprint · lane | Acceptance → rig, and how it goes red |
|---|---|---|
| **1** | b · Q, C | Example 01, the kill switch, passes its four expects: fire stamped at the send, 10:03, with the full `evidence`; a send with a grant → nothing; two reads and no send → nothing; two sessions in which the **second** session sends first → its alert, at 10:02 → **conformance runner** (`TestCorpus`), and the T4 `notbuilt` row. Red first against the stub. Plants: the stamp at the deadline (block 1); the grant ignored (2); `action == 'send'` dropped (3); the session ignored (4). Block 4 is row K26. The skip is not provable here, since the rate limit hides a second alert: it is K12, the other order, with a suppressed count of 0. |
| **2** | b · Q, C | 08's expects: N3's fire path and near miss → **conformance runner**. Plant: the step filter ignored. |
| **2a** | b, c · Q | Every registry row passes in Go → **`internal/playback/pattern_cases_test.go`**, in the namespaces and numbers of §6: 68 rows with S4.1b, 161 with S4.1c *(R7 to R9 added after the panel)*. Each row compares the identities, the times, the order, the evidence and the counters, not a number of alerts. The test pins, per namespace, the set of ids, how many rows expect an alert, how many expect none, and the total of expected alerts, so a row can be neither dropped nor weakened in silence; a plant that swaps one row's winner and leaves every count alone must turn it red. **A row that expects nothing has a control:** another row, or the same log with one stated change (a record removed, added or moved), run in a fresh app, with its own full result, which must fire. Removing a record is not enough for every row: ten of the examples' twenty silent rows have no part that fires (K02 has no send at all). The design's part 4 lists each control. Checks that look before the end of a log, V8 among them, assert the empty prefix. |
| **3** | d · D | The 25 checks of §7.2 pass in Go → **`internal/playback/semantics_patterns_test.go`** through the driver, one named subtest each, each with an assertion that fails on the stub; the test pins the 25 names. |
| **4** | d · E | Spawning allocates nothing once a key is warm → **`testing.AllocsPerRun` pins in the `unit` row** (the mechanism ADR-0010's `allocgate` names): spawn + expire, spawn + defeat, spawn + skip, on one key; a key's first match is counted with its birth. In `internal/pattern`, and through the body in `internal/plan`. Red today by construction (§0.6). A double release panics. |
| **5** | b, c · Q | `partition.Rule.CheckTimers` after each completed outside operation in `internal/plan`'s tests (never inside a callback, where the clock has taken a group off its list): the pending timers equal those `State.Timers` derives; the test asserts it saw a pending discard (b) and a pending completion (c). Plant: one missed `Cancel`. |
| **6** | b, c · Q | The engine equals the corrected reference on generated logs → fixtures written by `gen_oracle.py` before the engine runs, compared per key; floors above 0 for fired on the event, skipped, expired and, with two inputs, construct-late (b; in playback without ticks one input can never be construct-late), fired by timer and defeated (c). The independent brute-force matcher and the metamorphic suite stay in S4.2, written by another agent, as its card says. |
| **7** | b, c · Q | Live equals replay on 1 and 4 shards, compared per key, under `-race` → **`TestLiveEqualsReplay`**: the kill switch with several agents, K25's log among them, **and** a rule over two inputs without an absence (Z1, Z3, a null key part and Z5's instant), since a router that drops the second input on several shards passes with one input; its live runs move time by recorded ticks (b); the timed rule and the overdue acknowledgment, with two inputs and a completion by timer (c). Plant: one program shared by two shards. One live `Stop` on the kill switch, L6: the pending send comes out once, stamped 3, and nothing panics (b). The other `Stop` cases are S4.2's. |
| **8** | d · E | *A measurement, not a proof:* the count of open matches for 01 and 08 on generated logs that span enough time, and the advisory ceiling set from it. A missed discard is line 5's to catch. |
| **9** | a · V | A pattern rule that reads a stream with no `idle after` is refused with E-IDLE-001: a one-step pattern, a sequence, one with an absence, one with two streams; one report per stream; a plain rule is still accepted → `internal/validate`'s tests and `testdata/e-idle-001-pattern-no-absence.cep`. **Red first:** the row `pattern_without_absence` of `operands_test.go:186`, which today expects no finding. *(Not `docs/language/invalid/`: every file there must fail in the parser, `internal/parser/corpus_test.go:26-37`.)* No corpus file changes its verdict. |
| **10** | a · B | The writer's move changes no byte and no error: the existing byte, allocation and refusal tests pass unchanged. After G1, `AppendCapture` writes an entry with the step's name between `batch` and `stream`, and `chain` a list of them with no space → `internal/event`'s, `internal/expr`'s and playback's tests, against hand-written text. |
| **11** | a · Q | The reference gives F8, F9, F10, F12, R5 and the order control as the design derives them → `test_semantics.py`. F12 and the order control are red against today's executor; the others pass on it today, so each is shown red with the rule it guards changed (F8: with the start rule corrected and the release at the first success left out). |
| **12** | b, c · A | The invariants I1 to I5 of the design's part 1 hold at every return → `TestPatternLiveOrder`, `TestPatternDerivedTimers`, `TestPatternOnceState`, `TestPatternCaptureLifetime` in `internal/pattern/program_test.go`, with hand-written condition doubles. F8's and F10's faults show in the state only, so `TestPatternOnceState` is not optional. |
| **13** | b, c · C, Q | A failed condition and a failed output affect one match and are counted in their own units; a failed output shows as `FailedOutputs` in a rule's public statistics → `TestPatternFailureIsolation`, `TestPatternPanicReset`, the registry's R2, R4, R6 and X5 (b) and R3, F11 (c), the `api/` golden. |
| **14** | b · C, Q | Two bodies from one `Build` share nothing; an invalid configuration, a `select` that cannot compile, a group and, until S4.1c, an absence are refused by `Build` → `TestPatternBodyIsolation`, `TestPatternBuild`. |
| **15** | b, c · Q | Order between keys and the table copy an output reads are as the design states → `TestPatternKeyOrder`, `TestPatternSnapshotAtCompletion`; the immediate half in b, the timer half in c. |
| **16** | b, c · Q | Examples 12 (b) and 11 (c) deploy and pass a firing block, a silent block, and one with several sessions or requests (K26's log; M07: q1 and q2 open, q2 acknowledged → one escalation, q1, and nothing for q2) → the conformance runner; the corpus counts move with them. Plants: the session ignored; the absence's filter ignored. |
| **17** | d · E | The measurements C1 to C9 of the design's part 6 are in the record, each with its end state and operation counts checked → the benchmarks; then the owner's choice (decision 4 of 2026-12-28). |
| **18** | b · Q | A send whose record lacks the grant field never reaches the rule: `Stats.Streams["AgentActions"].Rejected` rises by one and nothing fires; with an explicit `false` it fires → `TestPatternMissingGrantIsRejected`. Plant: the field declared `optional`, where the alert is equally silent and only the counter tells (decision 9 of 2026-12-28). |
| **19** | b · Q | The evidence limits of the design's part 5 §4: the depth check in every run, the two 9 MiB inputs in CI's full tier → `TestPatternEvidenceBounds` (decision 11 of 2026-12-28). |
| **20** | a · clock | A stream whose events only repeat a timestamp, or arrive late, counts as quiet after its `idle after`: a due absence fires at the same time with and without them → `internal/clock`'s tests, its reference model, two named Python checks. |
| **21** | a · intake | One live event dated a year ahead, then ten normal ones: ten processed, `Rejected` 1, `Late` 0; a recording of it replays to the same counts → the root package's and `internal/runtime`'s tests. |
| **22** | a · validator | Two elements of one stream, a null test on one: the finding names the other → `internal/validate`'s tests. |
| **23** | a · intake | The deepest payload the intake accepts gives an alert line that both `encoding/json` and the log reader read → `internal/runtime`'s and `internal/playback`'s tests. |
| **24** | b · C, Q | The five public numbers report what a run did, and an `expect` block whose rule lost an output fails and says so → the root package's statistics tests, `internal/playback`'s verdict tests, the `api/` golden. |
| **25** | b, c · A | With 100 open matches of one key: at most 200 visits per event and one compaction per call (b); one pass per timer group (c) → counters in the test build. |
| **26** | d · E | Every registry row and the generated logs give the same outputs and counters with a condition's shared part evaluated once and per match → a comparison test; the gain is measured in C2. |
| **27** | a · clock | After one record dated 10 minutes ahead, a quiet stream's own floor is never past real time less the delay, and a reply on time still cancels its deadline; a source that lags gives the same clock as before → `internal/clock`'s tests, its reference model, a named Python check. |
| **28** | a · validator | Inside an absence, an optional attribute in a sum, a function, a text search or a yes/no place is refused unless it is tested for null or has a fallback; the same conditions outside an absence give what they gave → `internal/validate`'s tests. |

### 7.2 The harness checks, by name

The card's 18: **§6 (11)** 6.3 within at the boundary · 6.4 continuous absence · 6.4 approval at exactly +5 min defeats · 6.4 approval at +5 min +1 ms irrelevant · 6.4 completion rule · 6.4 RT-10 ordering · 6.4/6.5 kill-switch composite · 6.5 simultaneous completion · 6.5 skip-past-last · 6.5 partial tie-break · 6.5 restart. **Others (7)** 2.1/6.5 late drop · 2.1 watermark firing · 2.1 RT-01 empty approvals stream · 2.1 playback admission · 2.1 multi-stream watermark · 9 at-most-once marks · 9 TTL purge, check bypassed.
**Seven more, added since:** 6.4 walk · 6.5 skip · 2.1 quiet, every input · 2.1 quiet, a source 2 s late · 2.1 pending timer · 2.2 same millisecond · 9 walk. **Total 25,** all in S4.1d as one unit; what they show earlier is held by the registry (§6), by V8 and by the design's progress cases (L1, L6, L10 in S4.1b; L2 to L4 in S4.1c), which look before the end of the log. RT-09 (a derived stream) stays deferred to Phase 2.
Several are already asserted one level down with a test timer in place of a pattern (`internal/clock/harness_test.go`, `floors_test.go`; `internal/partition/rule_test.go`, `ttl_test.go`); those stay.

### 7.3 Hot-path numbers

Ground rule 13a applies to the paths these sprints refactor (S5 and S6 in S4.1a, S4 in S4.1d). The numbers below were taken **on battery and are a guide only**; W0 takes the baseline on mains power, median of 10.

| Benchmark | Guide today | Rule |
|---|---|---|
| plain body, event filtered out | 27 ns, 0 allocs | not 5 % slower (S6) |
| plain body, projected | 88 ns, 1 alloc | not 5 % slower (S6) |
| `RuleClock` fires a group | 498 ns, 0 allocs | not 5 % slower (S4) |
| `SendPath`, 1 shard, recorded | 975 ns, 4 allocs | not 5 % slower (S5's move) |
| schedule one discard under a new ref | 84–105 ns, 1 alloc | 0 allocs |
| new (S4.1d): event against 1 to 100,000 live matches | — | published; linear is expected, worse is a finding (P6) |

### 7.4 Survey findings taken

In the directories touched, 21 of the 106 are open. **Taken, all size S (9):** G4-118 (clock), G8-108 (event), G4-172 (partition), G4-145 (plan), G7-149 and G8-144 (playback), G8-168 (runtime), G4-224 and G4-225 (validate). **Next if there is room:** G8-133 (one timer-free test body in partition, which S3's tests touch). **Left on the list:** G8-103, G3-123, G8-107, G4-119, G4-120, G8-132, G8-141, G8-146, G8-147, G3-241, G8-176 (11).

*Verifiers at "done":* A: T2 + `-race` on `internal/pattern`. B: T2 + the playback and expr suites + the benchmarks of 7.3. C: T2 + every corpus file's verdict + line 5. Q: `grammar_check`, the Python harness, `make regen-baseline` showing only added blocks, line 7 under `-race`. D, E: T2 + the clock, partition and runtime suites under `-race` + the determinism and tripwire tests + the benchmarks of 7.3.

## 8. Risks and order

*Pre-mortem: it is the end of the sprint and the kill switch missed an attack. Why?*

1. **An event went to one match only, or in the wrong order** (P1, P3). *Mitigation:* the ADR annotated before code; D1, E7 and M1–M3 as named checks; line 6's fixtures.
2. **A reused match leaked an old capture into new evidence** — wrong evidence is worse than none. *Mitigation:* nothing is reused before S4.1d; its list is per key, so a fault cannot cross agents; release clears captures and a double release panics; V11, V12, X3.
3. **A match and its timer drifted apart**, so an alert never fired or fired twice. *Mitigation:* `State.Timers` derives them; `CheckTimers` after every step.
4. **One bad event blinded the rule** (§0.13). *Mitigation:* Q3; X2.
5. **A flood of reads slowed the shard for every key on it.** *Mitigation:* measured (7.3), warned, never dropped; an index is P6's to argue.
6. **The evidence shape changed after users read it.** *Mitigation:* Q4 before code; the text is in SPEC and in 01's expect.
7. **The timer reuse broke the clock.** *Mitigation:* it waits for S4.1d, under the nets of the sprints before it, in its own commit; the trial copy passed the four suites above it; the clock's own suite has to pass whole with the one helper changed.

8. *(draft 3)* **The test material was derived from a reference that is wrong in three places.** *Mitigation:* the expected results were derived by hand, twice and separately, before any run; the reference is corrected first, each correction shown red (item 4a); a reference result never updates an expected value.
9. *(draft 3)* **The kill switch trusts a field the gateway sets.** A wrong `hasSendGrant` is outside what the engine can see. *Mitigation:* the field is required, a record without it is refused and counted (decision 9 of 2026-12-28), and the example says what the producer must guarantee.

10. *(draft 4)* **S4.1b grows past 13.** *Mitigation:* it is sized at 10.5, so the usual growth brings it to about 13.5 *(12 since 2026-12-30, so about 15; its size is judged again at its G0)* *(judged on 2026-12-30: 13.75 against the code, 12.5 after three numbers and example 12 moved to S4.1c, [owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 17)*. What may move out with the owner's consent is example 12 and item 7 (0.5); the tests that protect the core do not move.

**Order:** S4.1a, with the panel and G1 inside it → S4.1b → S4.1c → S4.1d. What drives it: the core needs the design approved; `chain` has to land before 01 and 08 can leave the not-built list; a sequence needs no completion timer, so the kill switch comes first; reuse waits until both halves of the core are proven without it.

## 9. Lane briefs (skeletons; the coordinator adds paths, worktree and the report file)

*Draft 3: each brief is written from the design note's part for its lane (matching: part 1; seams: part 2; examples and traces: parts 3 and 4; tests: part 5; measurements: part 6), quoting the decided values it relies on. The skeletons below keep their common part and their order; where a skeleton and the design differ, the brief follows the design.*

**Common to all:** your own worktree and branch; the pinned toolchain first (Go 1.27.5); write only to your owned files (§4); commit early; never push or merge; run the graph's impact query before you edit a function; tests on the real code (never a mirror); a breaker's red test is committed; comments say what the code does, without ids or dates; no tool attribution anywhere; never call anything an owner decision unless the owner made it; no open-ended shells; "done" = T2 `make check` exit 0 (read the `exit:` line) plus your verifiers; report to the session scratchpad, `s4-1/lane-<n>-report.md`, and your final message gives the commits, the measurements and the open items.

**Lane A — the core (b, c).** *Goal:* the design's parts 1 and 2 §2, exactly. *b:* start, advance, complete on the event, skip, expire, `every`, `once`, purge, `Walk`, counters. *c:* defeat, wait, complete by timer, a group walked to its end. `Config` carries `Absences` from the start; plan refuses a rule that has one until S4.1c. *Read:* SEMANTICS §6, §9, §10; SPEC §6.4; ADR-0013 as annotated; `internal/clock/rule.go`; §6 above. *Order:* the state machine test-first in the order of §6. *Accept:* line 12. Its tests use hand-written conditions, since `pattern` may import neither `model` nor `table` (`tools/importcheck/rules.json`); a row that needs a real condition runs in `internal/plan` or the registry. *Not in this lane:* reuse, `and` groups, projection, rate limit, any index on conditions, the fixtures (lane Q's).

**Lane B — the writer, then the evidence (a).** *Read:* `internal/playback/encode.go`, `recorder.go`, `trace.go`, `verdict.go`; `internal/expr/expr.go:280-310`, `registry.go`. *Order:* the move (golden bytes and error texts equal; run the impact query first and state its rating) → after G1, `AppendCapture`, then `chain`. *Accept:* line 10; 7.3's rows; a stream without a time field shows `ts`. *Not in this lane:* the clock.

**Lane V — the interfaces and the idle rule (a).** *Order:* the three new methods with real bodies on every implementer → `Bare()` in `text_invisibles` (red: Y1 to Y3 at expression level) → E-IDLE-001. *Accept:* line 9. Nine files of `docs/language/invalid/` hold a one-stream sequence with no `idle after`: run them, and show that each still fails with its own code.

**Lane C — wiring and refusals (a, b, c).** *a:* the emission stage as a type; a key per input. *b:* E-PAT-007 and E-PAT-008; `FailedOutputs` along its whole path; `compile`, the body, the output and its row; the refusal narrowed. *c:* the completion callback; absences no longer refused. *Read:* `internal/plan/plan.go`, `body.go`; `internal/validate/scope.go`, `exprs.go`, `bounds.go`; errors.md's rules for a new code. *Accept:* lines 1, 2, 13, 14; worked example 3 with its two parts swapped as a plant; every file in the not-built list refused with its listed words; X1, X2, X4. *Not in this lane:* the count of open matches.

**Lane Q — the tests that say what right is (a, b, c).** *Order in a:* the reference's corrections, each red first → the named Python checks. *In b and c:* the expects by hand, confirmed on the reference → the registry's rows and pins → the generated fixtures → the state, order, table-copy and isolation tests → live = replay last. *Accept:* each expect and check that should fire seen red against the stub; each that should stay silent seen red with its plant or its control. *Not in this lane:* any production file.

**Lanes D and E (d).** D: the 25 ports; §7.4's nine findings. E: the per-key reuse, S4, line 4's pins, then the count of open matches, its ceilings and D6's measurements; its reuse commits get a blind review before the merge.

## 10. Reviews of this plan check

*Full loop: the architect reviewer and the QA agent each read this draft blind (not each other's findings) before it goes to the owner ([§8](00-sprint-model.md#8-reviews-architecture-and-qa-at-every-stage)). The author of this draft reviews none of it. Ranked on the [ground rules' scale](../ground-rules.md); each finding gets a disposition here.*

*Both reports, 2026-12-27: "ready for the owner after the named fixes". The coordinator re-ran QA's scripts and read the code behind A1, A3, A4, A6, Q4, Q7, Q11 and Q14; all stand.*

*Draft 2's reviews. In this table "part 1" and "part 2" are draft 2's two sprints.*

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
| R9 | blocker for S4.1d | a timer pool that clears on removal loses the callback's values | fixed: part 2 §8 |
| R10 | should-fix | the alias does not carry `Completion` into `plan` | fixed: part 2 §2 |
| R11 | should-fix | the writer has no step and recording has a private path | fixed: part 2 §6; item 2a |
| R12 | should-fix | no capacity contract; the build-up is quadratic; the release buffer is unbounded | decision 4; the design's part 6; item 10 |
| R13 | should-fix | counters without units; `Errored` would mix events and matches | fixed: decision 8; part 1 §7, part 2 §9 |
| R14 | should-fix | order between keys, and the table copy an output reads, are untested | fixed: lines 15; part 5 §3 |
| R15 | should-fix | changing the flagship can remove the only live test with two inputs | fixed: line 7 keeps the timed rule |
| R16 | should-fix | a silent source reads as "nobody approved" | the disable hangs on a rule with no absence (decision 2); the alert's wording; the rest to the backlog (decision 7) |
| R17 | should-fix | S5.1's owner check promises one minute | fixed: decision 6, annotated on the card |
| R18 | later | two timers per key | rejected: a fired timer is forgotten by the clock, so it would still allocate (§0a.12) |

**Draft 3, read blind by the architect reviewer and the QA agent, 2026-12-28.** Both: "ready for the owner after the named fixes", no blocker. The architect found no log on which the design's rules give a wrong result. QA derived 18 traces and the eleven `once` and failed-output cases again; all agree with the design. The coordinator re-ran or re-read A1 to A7, A9, Q1, Q3, Q4, Q5, Q9, Q10 and Q12; all stand.

| # | Severity | Finding | Disposition |
|---|---|---|---|
| A1 | should-fix | the gate refuses a not-built entry that names a part | fixed: rows S4.1a to S4.1d (decision 14); §1 |
| A2 | should-fix | the not-built list's test and proof copy it, with no owner and no size | fixed: §1's table; item 11; the coordinator |
| A3 | should-fix | ten nets sit on code these sprints rewrite; one was named | fixed: §1's table, per pull request |
| A4 | should-fix | goldens, counts and texts tied to 01 and to the corpus size were missing | fixed: §1's table |
| A5 | should-fix | "part 1" and "part 2" meant two things in two documents | fixed: sprints have names; "part n" is the design's |
| A6 | should-fix | the writer's move missed three callers and four helpers | fixed: the design's part 2 §6; item 2a; lane B |
| A7 | should-fix | `FailedOutputs` misses `internal/runtime/runtime.go` | fixed: §3; lane C; the design's part 2 §9 |
| A8 | should-fix | files with two owners, or none | fixed: §4 is one table |
| A9 | should-fix | tests in `internal/pattern` cannot build a real condition | fixed: hand-written conditions there; real ones and C1 to C5c in `internal/plan` |
| A10 | should-fix | code the design covers was built before G1 | fixed: `AppendCapture` and `chain` after G1; §1 names the rest and why |
| A11 | should-fix | the pull request that switched patterns on held half of its sprint | fixed: numbers 12 to 15 |
| A12 | should-fix | the middle sprint too big; the measurements under-sized; line 6 without a sprint | fixed: decision 14; the sizes table; line 6 in b and c |
| A13 | later | stale sentences; line numbers off by one | fixed: §0.7, §0.14, §0a.12 |
| A14 | later | `OnTimers` takes tables it does not read | fixed: the design's part 1 §5, part 2 §2 |
| Q1 | should-fix | 01's two-session block passes an engine blind to the session | fixed: the second session sends first; line 1's plants restated |
| Q2 | should-fix | no two keys inside one rate-limit interval | fixed: K25; line 7 |
| Q3 | should-fix | nothing shows that `within` counts from the first of three steps | fixed: N4 to N6 |
| Q4 | should-fix | line 11 asked for a red that today's reference cannot give | fixed: line 11 |
| Q5 | should-fix | the E-IDLE-001 file was given a home where it turns another test red | fixed: line 9 |
| Q6 | should-fix | a registry row could be weakened in silence | fixed: line 2a's pins and its mechanical control |
| Q7 | should-fix | tests without a sprint; checks draft 2 had in its first part | fixed: §6's table; lines 5 to 7 and 15 by sprint; L1, L6, L10, V8 |
| Q8 | should-fix | 11 and 12 had no block with several requests or sessions | fixed: line 16; the design's part 3 |
| Q9 | should-fix | the refused send without a grant field had no test | fixed: line 18 |
| Q10 | later | no positive event was late because the other input ran ahead | fixed: T16, T17, M14 |
| Q11 | later | two spellings of the evidence list | fixed: no space, §11 and the design's part 2 §6 |
| Q12 | later | M01 to M13, not M11 | fixed: §6 |
| Q13 | later | line 8's plant can turn nothing red | fixed: line 8 is a measurement |
| Q14 | later | the key per input is provable only as a unit test at first; its remaining tests came too late | fixed: §0.14; item 7 in S4.1b |
| Q15 | later | stale text a builder could follow | fixed: lines 2a and 3; §9 |

The reviewers' questions to the owner: the parts' names and the cut of the middle sprint are answered (decision 14). The others follow from decision 5 of 2026-12-28, by which a test stays with the code it protects, and are settled so in this draft: one live `Stop` on the kill switch (line 7), the comparison with the reference (line 6) and the two-stream keys (item 7) are in the sprint that switches the code on.

**Draft 4, an independent review, 2026-12-28.** "Ready for the owner after the fixes." The reviewer derived the eight new cases without seeing their results, and ran all 57 example logs on the reference: no difference. The cut holds: nothing in S4.1b needs a completion timer. The coordinator checked each finding at its source; all stand.

| # | Severity | Finding | Disposition |
|---|---|---|---|
| B1 | blocker | a silent row's control was to be made by removing records, which ten rows cannot give, so a correct engine could not pass | fixed: line 2a; the design's part 4 lists each control |
| B2 | blocker | switching sequences on breaks three existing tests and the baseline key, none of them listed | fixed: §1's table (9, 15, 18); §4; item 5a |
| S1 | should-fix | what S4.1b builds of the design, and what S4.1c changes in it, was nowhere written | fixed: the design's part 1 §12 |
| S2 | should-fix | no case with two inputs and no absence; the construct-late floor cannot be reached with one input | fixed: Z1 to Z6, X4; lines 6 and 7 |
| S3 | should-fix | the state tests mixed three sprints; two faults in a sequence passed every row | fixed: the design's part 5 §5; N7, N8, X5 |
| S4 | should-fix | L6 in two sprints; controls for 12 and 11 | fixed: the design's part 5 §3; lines 1 and 16 |
| S5 | should-fix | three reviewers at once against ground rule 17 | fixed: §1 |
| — | later | superseded signatures and a stale link a builder could follow | fixed: §2 S1; the design's parts 2 and 3 |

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
  `[{"attrs":{"action":"read","agentId":"a1","destination":null,"resource":"vault","sessionId":"s1","ts":"2026-01-01T10:00:00.000Z"},"step":"read","stream":"AgentActions"},{"attrs":{…},"step":"egress","stream":"AgentActions"}]`
- **Q7 — with `once`, a second match may start while the first is open;** the first to complete raises the one alert.

**Answered, 2026-12-28** ([the decisions](decisions.md#owner-decisions-2026-12-28--s41s-plan-after-an-independent-review) have the options that were rejected):

- **Q5 — example 08 stays as published** (decision 12): its near-miss is the right events in the wrong order plus another session's write.
- **Example 01's rule is fixed, and two examples replace the one flagship** (decisions 1, 2): the kill switch stamped at the send; the overdue acknowledgment; the timed behaviour kept as conformance cases.
- **A pattern rule whose stream has no `idle after` is refused at deploy** (decision 3).
- **Capacity: measure, then decide, before v0.1.0** (decision 4).
- **Each fix keeps its test in its own sprint; the parts are re-estimated before they start** (decision 5). The sizes table is that re-estimate.
- **Two document lines corrected; four items to the backlog** (decisions 6, 7).
- **Failed outputs have their own public count; a send without the approval field is refused at intake; the policy lives in the rule; evidence is kept whole** (decisions 8 to 11).

- **Q9 — S4.1 is cut into four sprints,** S4.1a to S4.1d, sequences before missing events (decisions 13 and 14).

**Q8 — the plan is approved (G0), 2026-12-28** (decision 16: "approved, start S4.1a. go parallel"), **with these changes to the card and the records:**
- *The card:* four rows, S4.1a (5.5 points), S4.1b (10.5), S4.1c (6.0) and S4.1d (7.25), 29.25 in all against the card's 11; S4.2 depends on S4.1d. The examples (01 as the kill switch stamped at the send; 11 and 12 new; the timed rule a test rule); `idle after` required of every pattern rule; 25 ported checks, not 18, in `internal/playback/semantics_patterns_test.go`, in S4.1d; line 4 (no allocation) proven by Go tests in the `unit` row, in S4.1d; one live `Stop` case taken from S4.2 (line 7); the acceptance lines of §7.1.
- *The marker and the not-built list:* as §1 says. The sprint model's G0, item 7, moves the marker with the first commit; for S4.1b and S4.1c it moves with the pull request that switches their rules on.
- *The records:* ADR-0013 annotated (§1 one program per rule and shard; §2 every waiting match gets the event; §4 `once` releases every match; §5 by decision 4 of 2026-12-27); ADR-0011 (`chain` is JSON text, `Row` grows); SEMANTICS and SPEC by the decisions of both days (SPEC §6.4 also says that an absence starts after its first event in event order, so a later event at the same instant counts), with two new error codes, E-PAT-007 and E-PAT-008, and E-IDLE-001 extended; the reference executor corrected; a public field `FailedOutputs`.
- *Warnings only:* `drained_pending` for 01 and 08 and, in S4.1d, `partial-count`, both set from a measured run.
- `and` groups stay refused until S4.2.

**Owner's check additions** (refined from the diff at the end):
- *S4.1b, by running,* in the repository with the pinned Go first on the path: `go test ./conformance -run 'TestCorpus/01-agent-kill-switch.cep' -v`. Then, in `docs/language/examples/01-agent-kill-switch.cep`, in the first block, set the send's `hasSendGrant` to `true`: the test goes red, because the alert no longer fires. Set it back, and change the send's `action` to `'read'`: red again, for the same reason. Undo the edit. *(The command runs today and reports "not built until S4.1".)*
- *S4.1b, by reading:* the `evidence` text in 01's first expect (the read, then the send, each with all its values); the block with two reads and no send (no alert); the block in which the second session sends first (its alert, not the first session's).
- *S4.1c, by running:* the registry's row T05 passes with the approval at `10:05:00.000` (no alert) and T06 with `10:05:00.001` (the alert fires). *By reading:* example 11, and R5: two requests at one instant give two alerts.
- *S4.1d, by reading:* the table of measurements, then the choice on capacity.
- *LAW Δ lines to expect:* a: `gate/sprints.json`, the marker, the not-built entries' rows, errors.md with E-IDLE-001's wider reach. b: 01 and 12 with the corpus counts, new baselines, two new codes, SPEC and SEMANTICS, the `api/` golden with `FailedOutputs`, two not-built entries gone. c: 11, the timed rule, one more entry gone. d: `gate/tripwire.json`. In each, the nets of §1's table.
