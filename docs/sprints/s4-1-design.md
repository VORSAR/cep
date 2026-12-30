# S4.1 — the design of the pattern engine (approved, G1)

*Step 1 of the full loop ([00-sprint-model.md §6](00-sprint-model.md#6-the-full-loop)): the design that the plan check's [seams](s4-1-plan-check.md#2-seams--signatures-and-stubs) grew into after an independent review of the plan on 2026-12-28 and [the owner's decisions of that day](decisions.md#owner-decisions-2026-12-28--s41s-plan-after-an-independent-review). The blind three-reviewer panel has read it, and its findings are worked in ([below](#what-the-blind-panel-changed)), with [the owner's decisions of 2026-12-30](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design). The owner approved it on 2026-12-30 ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 12).*

*Code facts cite `main` @ `080412b3c`. **The Plan** (also **P**) is [the plan check](s4-1-plan-check.md); a line number of it refers to its text at `7f04c4ce1`. **Answers Q1 to Q7 and D1 to D4** are decisions 1 to 7 and 8 to 11 of 2026-12-28. **D-2026-12-27 n** and **Q:24xx** are the decisions of 2026-12-27 ([decisions.md](decisions.md#owner-decisions-2026-12-27--s41s-plan-check)). **Spec**, **Sem** and **S** are `docs/language/SPEC.md` and `docs/language/SEMANTICS.md`; **01** is `docs/language/examples/01-agent-kill-switch.cep`. Where this note and the Plan's §2 differ, this note holds.*

| Part | Holds |
|---|---|
| 1. Matching | the state of one key; the rules for one event (E0 to E5) and one group of timers (T1 to T3), in order; what is counted |
| 2. Seams | packages and signatures; conditions compiled per shard; the output and its row; the writer; what is refused at deploy; the clock's timer reuse |
| 3. Examples | the rule files: K (the kill switch, replaces example 01), K-D (destination policy only, new 12), M (the missing acknowledgment, new 11), T (the timed approval, kept as a test rule) |
| 4. Traces | 57 logs for K, K-D, M and T with their results derived by hand; ten cases of clock progress and of validation |
| 5. Tests | the other tests: `once`, failed outputs, the invariants, order between keys, table copies, isolation of shards, the writer, the refusals; and which sprint each belongs to |
| 6. Capacity | what is measured, so the owner can choose the behaviour at a limit |

**Which sprint builds what** (decisions 13 and 14 of 2026-12-28). S4.1a: the writer, the interfaces, the emission stage, the idle rule, and the five fixes the panel and the review before G1 led to; after G1 `AppendCapture` and `chain`. S4.1b: part 1 without E1 and T1, part 2's body, output and refusals, K and K-D. S4.1c: E1, T1, waiting matches and their timers, M and T. S4.1d: reuse, the shared part of a condition (part 1 §13) and part 6.

## What changes against the Plan

1. **The examples.** The kill switch requires a real send, reads its authorization from a trusted field of the send event, has one input and no absence, and is stamped at the send. The overdue example carries the timed absence. The old timed rule stays as a test rule with `approvedAction == 'send'`. (Answers Q1, Q2.)
2. **`once`.** The first accepted output releases every match of the key; a completion whose match is gone does nothing. The Plan only set a mark.
3. **Ready is its own state.** A match whose last step arrives after every absence time has passed cancels its `Discard` and goes out in the same call; it never looks like a waiting match to the timer check.
4. **A group of timers is walked to its end** under `every`: every completion whose match survived the skip is offered. Two independent one-step starts at one instant give two alerts; two overlapping two-step matches still give one, because the skip drops the second.
5. **Every compile or configuration error is a deploy error.** `compile` returns the pattern's configuration and checks it as its last step; a shard's body compiles its own conditions. A failure inside one match (a condition, an output) is still handled per match, at run time.
6. **The output has its own row** over the captures. Today's row ignores the slot.
7. **One JSON writer** in `internal/event`, with an entry point for an evidence entry that carries the step's name.
8. **`plan` names no timer kind.** It hands the fired timers to the pattern package.
9. **`idle after` on every pattern rule**, refused at deploy otherwise. (Answer Q3.)
10. **Counters have units.** A failed output is counted on its own, once, and shows in a rule's public statistics. (Answer D1.)
11. **Capacity is measured with a guaranteed starting population**, operation counts beside times, and a real clock. (Answer Q4.)

Considered and dropped: two timers per key in place of one per match. A fired timer is forgotten by the clock (`internal/clock/rule.go:300`), so scheduling under the same reference would still allocate.

## How it was checked before the panel

- **By hand, twice, separately:** 52 of the 57 traces of part 4 (K25, K26, T16, T17 and M14 came from the review of the plan's third draft, and were run on the reference twice, separately), and the eleven cases F8 to F12 and R1 to R6 of part 5. No difference.
- **On the Python reference** (`docs/language/checks/executor.py`, by throw-away scripts): the 52 traces, the rate-limited T10, and the progress cases L1 to L4 and L10.
- **Through the Go parser and validator on `main`:** the four rule files of part 3 parse, print back unchanged and validate without a finding.
- **In Go, with made-up callbacks and without the application or a matcher:** the drain cases L5 to L8 on the real stream registry and rule clock; the decoder refuses a send whose grant field is missing or null; K's evidence text equals today's event writer with the step's name put in.
- **Not run:** any Go pattern code (none exists); any benchmark; the `Stop` cases through the application.
- **Where the Python reference and this design differ, the reference changes,** each change shown red first: a second `once` match may start while one is open; the first success clears every match; a one-step pattern completes when it starts, not by a timer. Until then the reference gives no match for F12 and the wrong order between keys for the one-step control of part 5. On `main` the validator accepts K without `idle after`; decision 3 of 2026-12-28 closes that.

## What the blind panel changed

*Three reviewers, none seeing another's report: **A** the architect, with a sketch of the seams that compiled; **C** a challenger, who compared the design with other engines by reading their code; **B** a breaker, who wrote a matcher of their own from the semantics and ran it against the design's rules on 1,161,321 random logs, and a Go prototype on the real clock and partition on 340,000 more. **No difference in a result, and no blocker.** Severity: S = should fix, L = later.*

| Finding | | Where it went |
|---|---|---|
| A1 records with a stuck timestamp hold a rule's clock still for ever | S | the clock changes, in S4.1a ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 1 and 9); C8 in part 6 |
| A2 one record dated far ahead makes every later one late | S | refused at intake beyond an hour, in S4.1a ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 2); within the hour a record moves the clock at most to its own arrival, built in S4.1a (13, which answers 11) |
| A3 a failed output does not show in an `expect` block | S | the block fails ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 6); part 2 §9 |
| A4 a fired timer without a match, and a match past its limit, were passed over in silence | S | both panic: part 1 E2, T1, T2 |
| A5, B2 "live equals playback" is claimed too widely | S | part 2 §12, sentence 1 |
| A6 an event at the nesting limit gives evidence nobody can read back | S | the intake's limit is three levels lower, in S4.1a ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 8); part 2 §6 |
| A7 an alert too large for its receiver is lost while the suppression runs | S | the webhook sender, S5.1 ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 4) |
| A8, C1 the same part of a condition is evaluated once per open match | S | part 1 §13, S4.1d ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 7); bytes per key in C6, saturation in C7 |
| A9 K's text trusts the agent's session id, and a reloaded allowlist keeps old rows | S | part 3, K |
| B1 a null test on one element silences the check of another | S | its own fix in S4.1a ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 5), and a second one for an empty value inside a sum, a function, a text search or a yes/no (10) |
| B3 no row proves the skip after a **suppressed** alert | S | R7 in part 1 §11 and part 5 §1; the note under part 4's controls |
| C2 the semantics call the skip "MATCH_RECOGNIZE semantics"; SQL and Flink prefer the first match to start, this engine the first to complete | S | the behaviour stays; part 2 §12, sentence 2, with K26 as its example |
| C3 no public number shows open, skipped or waiting work | S | five numbers in S4.1b ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 3); part 2 §9 |
| C4 what surprises someone who comes from Flink, Siddhi or SQL | S | a table in the author's guide, with S4.1c, since most of it is about absences |
| C5 the operation counts are only measured, in S4.1d | S | plain tests at n = 100, in S4.1b and S4.1c ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 7); part 5 §5 |
| A10 a name clash in `internal/event` | L | solved when the writer moved (S4.1a) |
| A11 a self-check of the state for tests | L | part 5 §2 |
| A12 partition drops the text of a panic it recovers from | L | the backlog; `Panics` counts it today |
| A13 a condition that is not a boolean | L | refused by `Check`, part 2 §2 |
| A14 `chain`'s scratch buffer keeps its largest size | L | a cap, part 2 §6 |
| A15 `PartialState` without its number; what one panic costs a key | L | part 1 §8 and §6 |
| B4, B5, B8 three sentences missing or too wide in the semantics | L | part 2 §12, sentences 3 to 5 |
| B6 `partial` has no field for the mark the rules set | L | part 1 §3, I2 |
| B7 a one-step absence longer than `within`, and a failing absence condition, have no row | L | R8 and R9 |
| B9 an alert stamped after year 9999 | L | already on S5.1's card (the sink's encoding) |
| C6 when to partition by agent and session together | L | the author's guide, with C4 |
| C7 a saved state must hold the release frontier | L | the backlog, with saved state |
| C8 two more laws: added ticks and added partitions change nothing | L | S4.2's metamorphic suite |
| C9 a limit on matches can be filled with decoys | L | part 6 §5: reaching the limit is itself an alert |

**The review before G1** (2026-12-30, by a reviewer outside the panel, on what the panel had changed). It ran the three rules that panic on the real clock and partition with a small matcher, 4,800 logs with purges and planted resets, and found no legal log that reaches one of them. It found no blocker. Its corrections are in the text: R7's count and R9's spelling (part 1 §11, part 5 §1); one failed evaluation per try that would have failed, not per waiting match (part 1 §13); the edges of the five numbers and of the `expect` verdict (part 2 §9, part 5 §2); six sentences made exact and a seventh, on what an error costs (part 2 §12); C8 with a second input that keeps sending, and what a bound before the engine must bound (part 6 §3, §5).

---

## Part 1. Matching

### 1. Words

| Word | Meaning | Name in code |
|---|---|---|
| step | a positive element `name = Stream[filter]` | `Step` |
| absence | `and not Stream[filter] for D` | `Absence` |
| match | one match in progress for one key | `partial` |
| start | the first captured event of a match; its order `(Ts, StreamID, Seq)` | `anchor` |
| start number | a counter per key, from 1, given to each match when it starts; never reused within the key's life | `spawn` |
| collecting | not every step is captured yet | `nextStep < len(Steps)` |
| waiting | every step is captured; an absence time has not passed yet | `nextStep == len(Steps)`, not ready |
| ready | every step is captured and no absence time is still open. **Exists only inside one call**: before the call returns the match is accepted or released | on the call's ready list |
| released | the match is gone: removed from the list, its captures cleared, its timer cancelled | — |

Order between two events is always `event.Compare`: `(Ts, StreamID, Seq)` (`internal/event/event.go:196`).

### 2. The program (one per rule and shard)

```go
// package pattern (internal/pattern). Imports: event, clock, expr, metrics, and nothing else
// (tools/importcheck/rules.json, the "internal/pattern" line).

type Step struct {
	Stream int       // the stream id this step reads
	Slot   int       // its capture slot (the validator's slot order, internal/validate/scope.go:26-38)
	Filter expr.Expr // nil: every event of the stream
}

type Absence struct {
	Stream int
	Slot   int       // the slot its own event is read through while its filter runs
	Filter expr.Expr // nil: every event of the stream
	For    int64     // ms from the start, end included; > 0
}

type Config struct {
	Steps    []Step    // >= 1, in written order
	Absences []Absence // in written order; may be empty
	Within   int64     // ms from the start, end included; > 0
	Once     bool      // false: `every`
	Slots    int       // len(Steps) + len(Absences)
}
```

`maxFor` = the largest `Absences[i].For`, 0 when there is none. Every sum of a time and a duration saturates at `math.MaxInt64` (as `addSat`, `internal/plan/body.go:240`); a test near the largest timestamp shows no wrap.

### 3. The state of one key

```go
type State struct {
	p    *Program
	live []*partial // in start-number order, which is also start order; live[:head] is a consumed prefix of nils
	head int        // the first entry of live still in use
	done bool       // once: an output was accepted. Nothing starts and nothing completes until the key is purged.
	next uint64     // the next start number; the first is 1
}

type partial struct {
	anchor   Order         // the start
	last     Order         // the last captured event (the skip compares with it)
	caps     []event.Event // by slot, len == Config.Slots; a stored event has Tables == nil
	nextStep int
	spawn    uint64
	ready    bool          // set in E2 or E4, read in E3; never true when a call returns
	marked   bool          // to be released by this call (E1, E3, T1, T2); never true when a call returns
}

// Order is an event's place in event order (event.Compare). Exported with exported fields: a consumer of Walk reads it.
type Order struct { Ts int64; StreamID int; Seq uint64 }
```

`partial.anchor` and `partial.last` are of type `Order`; the text below writes `anchor.ts` for `anchor.Ts`.

**Invariants.** Each holds **whenever the program returns to its caller**, and each is asserted by a test of part 5 (its name in brackets).

- I1. `live` is sorted by `spawn`, and `spawn` order equals `anchor` order. *Why:* at most one match starts per event, and events reach the body in `event.Compare` order. Claimed for flat sequences only; S4.2's pairs must prove it again. [`TestPatternLiveOrder`]
- I2. No due time is stored, and a match has **exactly one** timer: collecting → `{Discard, anchor.ts + Within, ref = spawn}`; waiting → `{Completion, anchor.ts + maxFor, ref = spawn}`. No match is ready and none is marked. `State.Timers` returns exactly these, and `partition.Rule.CheckTimers` (`internal/partition/partition.go:463`) compares them with the clock's after each completed outside operation, never in the middle of a callback. [`TestPatternDerivedTimers`]
- I3. A timer's `ref` is the start number, never an index or a reused slot. The clock orders one key's timers of one instant and kind by `ref` (`internal/clock/rule.go:34`), so start order decides. [`TestPatternLiveOrder`]
- I4. When `done` is true, `live` is empty and the key holds no pattern timer (its TTL timer may remain). [`TestPatternOnceState`]
- I5. A stored capture never holds a table copy: `Tables` is set to nil **on the stored copy**; the event passed in is not changed, since other rules read it. [`TestPatternCaptureLifetime`]

### 4. One event

`func (p *Program) OnEvent(s *State, ck *clock.Instance, e event.Event, tables expr.Row, out Out)`

The rules run in this order. Each names the cases that prove it (ids from Plan §6, and §11 below).

**E0 — a finished `once` key ignores everything.** If `s.done`, return. *(I4; F8, F10.)*

**E1 — absences first.** For each match in `live`, oldest first, and for each absence `a` with `a.Stream == e.StreamID`:
- if `e.Ts > anchor.ts + a.For`, this absence can no longer defeat this match; skip it;
- otherwise run `a.Filter` with `e` readable through `a.Slot` and the match's captures through their slots. An absence may read only its own event and the first step (D-2026-12-27 2), so every slot it reads is bound.
  - true → **mark the match for release**;
  - false or null → nothing;
  - error → count it (§7); **the event does not defeat** (D-2026-12-27 3). Another absence, or a later event, can still defeat this match.

A marked match is not looked at again for this event. *(A2, A3, A4, A5, B2, B4, J1 to J3, C1, M1, V3, V7.)*

**E2 — then steps.** For each collecting, unmarked match in `live`, oldest first, with `st = Steps[nextStep]`:
- if `e.Ts > anchor.ts + Within`, **panic**. The clock discards a match past its limit before it releases a later event (`internal/clock/rule.go:130-162`), so such a match means a lost timer; passing over it would hide the loss. Partition resets the key and counts the panic. Equality passes. *(A test plants a missed discard.)*
- if `st.Stream != e.StreamID`, skip.
- run `st.Filter` with `e` readable through `st.Slot` and the captures through theirs. A step may read itself and earlier steps (D-2026-12-27 2).
  - false or null → nothing;
  - error → count it; **this match does not take the event**;
  - true → capture: `caps[st.Slot] = e` with `Tables = nil`; `last = order(e)`; `nextStep++`. If that was the last step:
    1. **cancel its `Discard` now** (`ck.Cancel(clock.Discard, spawn)`), whatever comes next;
    2. every absence time is already behind the event (`anchor.ts + a.For < e.Ts` for all `a`; true when there is no absence) → `ready = true`, and the match goes on this call's ready list. It holds **no** timer;
    3. otherwise → waiting: schedule `Completion` at `anchor.ts + maxFor` with `ref = spawn`.

A match takes one event for one step: it is visited once in this pass. A waiting match is never offered on a later, unrelated event: only its `Completion` timer completes it (A 0, B 1, X 2 with `for 5` still waits until 5). *(D1, D2, E1 to E5, M3, B1, B3, V2, W1.)*

**E3 — ready matches go out, oldest first.** For each match on the ready list call `out(Match{Start: anchor.ts, End: max(last.ts, anchor.ts + maxFor), Captures: caps})`.
- `out` returns **false** (the output could not be made) → mark this match for release, alone; go on to the next ready match **on the same event**. Nothing is skipped and `once` is not used up (D-2026-12-27 3).
- `out` returns **true** → the match is accepted. Then:
  - `every`: mark it and **every match in `live` whose `anchor` is at or before the accepted match's `last`** (skip past last). Every other ready match is among them, since each started before this event and this event is the accepted match's last capture. So no further ready match is offered;
  - `once`: set `done = true` and **mark every match in `live`**, whatever its start.
  - The event starts nothing.

*(E1, E2, C2, I1, I2, X2, F1, F8, F9, R1, R2.)*

**E4 — otherwise the event may start a match.** If no output was accepted on this event, and `Steps[0].Stream == e.StreamID`: run `Steps[0].Filter` with `e` readable through `Steps[0].Slot` and no captures. This holds also when E3 offered matches and every output failed, and when this event was captured by an older match in E2 (the Plan's E7; R4).
- false, null → nothing; error → count it, nothing starts;
- true → a new match: `anchor = last = order(e)`, `caps[Steps[0].Slot] = e` with `Tables = nil`, `nextStep = 1`, `spawn = s.next`, `s.next++`, appended to `live`. With `once`, a second match may start while an earlier one is still open (D-2026-12-27 4). Then:
  - **more than one step** → collecting: schedule `Discard` at `anchor.ts + Within`, `ref = spawn`;
  - **one step, no absence** → ready at once: offered to `out` as in E3, once, with the same two outcomes. No timer is ever scheduled for it, and E4 is not run again for this event;
  - **one step, with an absence** → waiting: schedule `Completion` at `anchor.ts + maxFor`. No `Discard` is ever scheduled for it.

The first event never defeats its own match: E1 ran before the match existed. *(M2, M6, G2, G3, E6, E7, F2 and F3 with (A₂, B) as their result, F10, F12, R4.)*

**E5 — release.** Every marked match is released in one pass (§6). Then I2 holds.

### 5. One group of timers

The clock hands over one key's timers of one instant and one callback together, and it has already taken them all off its list before the call (`internal/clock/rule.go:194-209`). So cancelling a later timer of the same group from inside the callback has no effect, and the callback must check each `ref` itself.

**T1 — completions.** `func (p *Program) OnTimers(s *State, ck *clock.Instance, fires []clock.Timer, out Out)`. A kind other than `clock.Completion` panics (partition turns a body's panic into a reset of the key, `internal/partition/partition.go:380`). `fires` is in `ref` order, and `live` is in `spawn` order, so both are walked forward together, once. For each fire:
- the match with `spawn == fire.Ref` is in `live` and marked → **do nothing**: an earlier fire of this group released it, by the skip or by `once`. A match that now sits at the same place in memory is a different match: the test is on `spawn`.
- no match in `live` has that `spawn`, or it is still collecting → **panic**. A release cancels the match's timer (§6), so a fire without its match means that the state and the clock disagree, and an alert may be missing.
- (the skip and the fires each keep their own place in `live`: the skip may run ahead of the fires, and a marked match stays findable by its `spawn` until the group ends)
- found and waiting → call `out`:
  - **false** → mark it alone; **go on to the next fire**;
  - **true**, `every` → mark it and every match whose `anchor` is at or before its `last`; **go on to the next fire**. A later fire whose match started after that `last` is offered in its turn (two starts at one instant with one step each give two alerts);
  - **true**, `once` → `done = true`, mark every match; stop.

Then release the marked matches in one pass. *(K3, V9, V12, V13, E6, F8, F9, F11, R3, R5.)*

**T2 — discards.** `func (p *Program) OnDiscard(s *State, ck *clock.Instance, refs []uint64)`. `refs` and `live` are walked forward together: the collecting match with that `spawn` is marked; a `ref` without one → **panic**, for T1's reason. One pass releases them. *(A9, E5, N1, F3.)*

**T3 — purge and reset.** Partition drops the key's state and cancels every timer (`partition.go:390`); the pattern does nothing in `OnPurge`. The `once` mark goes with the state, so a returning key may match again. *(F5 to F7, G1, X3.)*

### 6. Release, and memory

- **One pass.** Releases are marks; one compaction of `live` per call removes the marked matches, keeps the order, and sets the freed tail of the slice to nil. No call removes matches one by one from the middle, and no call scans `live` once per timer of a group.
- **A release from the front costs nothing per survivor.** The oldest matches leave first when they run out of time, one deadline after another. Such a release sets the entry to nil and moves `head` forward; it does not move the matches behind it. The slice is shifted down only when the consumed prefix is at least as long as the part in use, so the total over n deadlines is linear. This is claimed for a population that is all collecting; a release in the middle of mixed collecting and waiting matches uses the one compaction per call.
- **The skip moves forward only.** Within one call, each accepted match's `last` is later than the one before it (it survived the earlier skip, so it started after that `last`). The skip therefore keeps a cursor into `live` and marks from where the previous skip stopped; it never starts again from the first match.
- **The ready list is the call's own.** It is emptied on every return, a panic included, in the same deferred call that clears the row.
- A release sets every element of the match's `caps` to the zero event and cancels the one timer the match holds by I2: `Discard` if collecting, `Completion` if waiting, none if ready. A timer that is firing in this group needs no cancel.
- S4.1b and S4.1c drop a released match. S4.1d keeps it on a list **of that key** for reuse, up to a stated number; a second release of the same match panics.
- `Captures` in a `Match` are lent to `out` until it returns. `out` copies what it keeps.
- **A panic costs the key everything it holds**: all its open matches, its rate limit's mark and its `once` mark. Other keys on the shard are untouched, and `Panics` counts it (`internal/partition/partition.go:380-398`). A key that lost its matches in silence would be worse.
- A panic anywhere leaves partition to reset the key (§5 T3); the program's one row is cleared on every return, the panic path included (part 2 §4).

### 7. What is counted

| Counter | Unit | Counted by |
|---|---|---|
| failed conditions | one per evaluation of a step's, an absence's or the start's filter that returned an error | `pattern`, read through `Program.Stats()` |
| events with a failed condition | one per event on which at least one such evaluation failed | `pattern`; plan adds it to `Stats.Errored` (`internal/plan/plan.go:69`) |
| failed outputs | one per match released because `out` returned false, at an event or at a timer | `plan`, once; never again in `pattern` |
| suppressed outputs | one per accepted output the rate limit held back | `plan`, as today (`Stats.Suppressed`) |
| most open matches | the largest number of matches one key held at once, since the start; a match already marked for release does not count, a one-step match that goes out at once does | `pattern`, on each start |
| skipped matches | one per match released because another match of its key was accepted: by the skip or by `once` (E3, T1); never one that was defeated, ran out of time or failed | `pattern` |

- An event with a failed condition is **not** dropped for the rule: another match may still take it and an output may still come from it. The text that calls every such event "dropped" (`internal/playback/verdict.go:185-186`) is corrected for pattern rules.
- A failed output at a timer has no event behind it, so it cannot be an "event dropped".
- A failed evaluation is never reported as proof of anything: the alert that fires after a failed absence condition is the same alert, and the counter shows that an evaluation failed for this rule.

### 8. Walk (the state as others see it)

`func (s *State) Walk(fn func(component, key string, state any))` yields, in order:
1. for each match in `live`: `("partial", <spawn in decimal>, PartialState)`, with

   ```go
   type PartialState struct {
   	Spawn       uint64        // the key above, as a number: start order
   	Start, Last Order         // Ts, StreamID, Seq
   	Next        int           // the step it waits for; len(Steps) when waiting
   	Captures    []event.Event // by slot, the stored copies; lent until fn returns
   }
   ```
2. `("spawn", "", s.next)`, always, also when `live` is empty;
3. `("once", "", true)` when `done`.

Two matches with the same times and the same filled slots but different captured values differ in `Captures`, as they must: they have different futures. `fn` copies what it keeps. Partition yields the key's buffered events, timers, birth and activity before these (`internal/partition/partition.go:449-457`). No snapshot feature is added.

`func (s *State) Timers(dst []clock.Timer) []clock.Timer` appends I2's timers.

### 9. Decided: failed outputs have their own count

A match whose output cannot be made (for example a division by zero in the `select`) is lost alone (D-2026-12-27 3). It is counted in a field of its own, `FailedOutputs`, in a rule's public statistics (`stats.go:17`, the root package's `RuleStats`): a named API change (Answer D1). It is not added to `Errored`, which would then mix events and matches; and a failure at a timer has no event.

### 10. Settled points

1. E2's limit test stays, as a defence that panics, with a test that plants a missed discard. T1 and T2 panic on a fire without its match, for the same reason.
2. After a failed output the next ready match is offered on the same event (R2, R3).
3. After E3 where every output failed, the event may still start a match (R4). A one-step failure runs E4 once and never again.
4. I1 is claimed for flat sequences. For S4.2: with `(a = S[x >= 0] and b = S[x > 0])`, an event with x = 1 fits either member and one with x = 0 fits only `a`, so giving each event to the first member that fits can lose the pair (b = 1, a = 0). S4.2 defines which pairs are allowed before it relies on I1. S4.1 refuses groups.

### 11. The new cases named above

Times in minutes. Unless said otherwise: one key, `A -> B and not H for 5 min`, `within 5 min`, no H, no rate limit. The expected results are derived by hand in part 5 §1, where each case also names the change that must make it fail. They were derived a second time, separately; the two derivations agree on all eleven.

| Id | Rule and log | Expected | Guards |
|---|---|---|---|
| F8 | `once`; A₁ 0, B₁ 1, A₂ 2, B₂ 3 | one alert, at 5; no match and no timer left | E3, T1: `once` releases every match |
| F9 | `once`; A, B, A, B all at one instant, in that order. Again with `every` | `once`: one alert at 5. `every`: both pairs at 5, in order | T1: a fire whose match is gone does nothing; T1 goes on through the group |
| F10 | `once`, one step, no absence; A₁ 1, A₂ 2 | one alert, at 1 | E4: a one-step pattern completes when it starts; E0 |
| F11 | `once`; as F8, and the output of the first match fails | one failed output at 5; one alert, at 7 | a failed output does not use up `once` |
| F12 | `once`; A 0, A 4, B 6 | one alert, (A₂, B), at 9 | D-2026-12-27 4: a second match may start while the first is open |
| R1 | `every A -> B`, no absence, `output first every 10 min`; A 0, B 1, A 8, B 9, B 12 | one alert, at 1; one suppressed | a suppressed output is a completed match, so the skip drops the match of A 8 |
| R2 | `every`, no absence; A₁(n=0) 0, A₂(n=2) 1, B 2; the output divides by `a.n` | one failed output; one alert, with A₂ | E3: the next ready match is offered on the same event |
| R3 | R2 with the absence, both starts at one instant | one failed output; one alert at 5, with A₂ | T1: the same inside one timer group |
| R4 | `once A -> A`, no absence; A₁(n=0) 0, A₂(n=2) 1, A₃ 2; the output divides by the first capture's `n` | one failed output; one alert, (A₂, A₃), at 2 | E4: an event may complete a failed output and start a match |
| R5 | `every A and not H for 5 min`; A₁, A₂ at one instant. Again with `once` | `every`: two alerts at 5. `once`: one | T1 goes on after an accepted output; the skip compares order, not time alone |
| R6 | R1 up to B 9, with `n = 0` on A 8 and the output dividing by it | one failed output, nothing suppressed, the rate limit's mark stays at 1 | the output is made before the rate limit sees it |
| R7 | `every A -> B[x == a.x]`, no absence, `output first every 10 min`; A(x1) 0, B(x1) 1, A(x1) 8, A(x2) 9, B(x1) 10, B(x2) 12 | one alert, at 1; one suppressed, at 10; one skipped (A(x2)), none open | the skip after a suppressed output: without it A(x2) lives on and alerts at 12, outside the interval |
| R8 | `every A and not N for 8 min within 5 min`; A 0. Again with N 6 | one alert, at 8. With N: none | a one-step match has no `Discard`, so an absence may be longer than `within` |
| R9 | `every A -> B and not N[10 / n == 1] for 5 min`, `n` a required integer of N (an absence has no name to put before it); A 0, B 1, N(n=0) 2 | one alert, at 5; one failed condition on one event, no failed output | a condition that fails does not defeat |

R7 to R9 came from the panel; the breaker's matcher and the design's rules agree on their alerts. The review before G1 derived them again and corrected R7's count of skipped matches and the way R9 is written.

### 12. What S4.1b builds of this part, and what S4.1c changes in it

**S4.1b** refuses a rule with an absence in `Build`, before a body can be made. In its program:
- E1 does nothing, and no match ever waits. A last capture cancels the `Discard` before E3, always; the short way out does not skip it.
- Every open match holds exactly one timer, its `Discard`. T2, purge and reset are complete.
- A one-step rule makes its output on the event that starts it, and does not enter E4 a second time.
- `partition.Body` asks for `OnTimers` all the same (`internal/partition/partition.go:49-63`). No inclusive timer is ever scheduled, so a call is a fault: it panics, and partition resets the key and counts it. The body does not embed `partition.TimerFree`, whose empty `OnDiscard` would swallow T2.

**S4.1c** touches code that S4.1b shipped: E2 and E4 choose between ready and waiting; `Timers`, release and `Walk` learn the waiting match; E1 and T1 are new; the factory accepts absences; the body binds the snapshot of the message that moved the clock. What stays as it is: the order E0 to E5, the skip, the output and its row, keys, counters, and every result of a sequence. So all of S4.1b's rows, counters and live runs run again, unchanged, in each pull request of S4.1c.

### 13. The shared part of a condition, S4.1d

A step's condition is tried against every match that waits for that step. In K, `action == 'send'` is the same question for each of them. So `compile` cuts a step's condition where it first reads a capture: `Shared`, the leading operands of its outermost `and` that read only the event itself and tables, in written order; and `Filter`, the rest. A step that has no such part keeps `Shared == nil`.

- `Shared` is evaluated **at most once per event**, and only when the first collecting match that waits for this step is reached (or E4 asks): with no such match nothing is evaluated, as today.
- False or null → no match takes the event, and no `Filter` runs: `and` stops at a left side that is false or null (`internal/expr/nodes.go:68-76`). True → `Filter` runs per match.
- An error → one failed evaluation is counted for **each evaluation that would have run and failed** without the cut, and none of those matches takes the event. That is not the number of waiting matches: one that is already defeated, whose absence time has passed, or that waits for another stream is never tried, and a start is not tried when E4 does not run. The event counts once, whatever number of conditions failed on it. So results and counters are the same with and without the cut.
- An absence's condition is cut the same way. Example: two open matches and two absences on N; the first absence defeats match 1, and the shared part of the second divides by zero: one failed evaluation, not two.
- An operand is never moved past one that reads a capture, nor out of an `or`. With nothing left after the cut, `Filter` is true.
- The result is kept per step and absence, for one call only, and is cleared on every way out, a panic included.
- The proof is a comparison: every registry row and the generated logs run with the cut on and off, and must agree in outputs and in every counter. The gain is measured in C2 before and after, and the plain rule's path is not touched.

## Part 2. Seams

*This part replaces the Plan's §2 where the two differ, and says where.*

### 1. Who does what

| Package | New in S4.1 | May import (`tools/importcheck/rules.json`) |
|---|---|---|
| `internal/pattern` (new) | `Config`, `Check`, `New`, `Program`, `State`, `Match`, `Out`, the rules of part 1 | event, clock, expr, metrics |
| `internal/plan` | the pattern body: model → `Config`, the output, the shared emission stage, a key per input stream | event, model, expr, partition, pattern, window, text, table, metrics. **Not clock** in production code; its tests may. |
| `internal/partition` | one line: `type Timer = clock.Timer` | event, clock, metrics |
| `internal/expr` | `chain`; `Row.Event`; `Scope.Schema`, `Scope.Bare`; a bare `text_invisibles` reads its own element | event, model, clock, text, table, metrics |
| `internal/event` | the canonical JSON writer, moved from playback (§6) | nothing |
| `internal/validate` | three refusals (§7) | event, model, expr, window, metrics |
| `internal/clock` | S4.1d only: fired and cancelled timers reused (§8) | event, metrics |

### 2. The pattern package's surface

```go
// Check reports why cfg cannot run: no step, a slot out of range or used twice or left unused,
// Slots != len(Steps)+len(Absences), Within <= 0, an absence with For <= 0, a condition whose type is not bool.
func Check(cfg Config) error

// New is one shard's program. cfg has passed Check; a cfg that Check refuses panics here, as a programming fault.
// Not safe for concurrent use.
func New(cfg Config) *Program

func (p *Program) NewState() State

// Match is a completed match, lent to Out until it returns.
type Match struct {
	Start, End int64
	Captures   []event.Event // by slot; the slot of an absence is the zero event
}

// Out makes the output of a match. true: the output was made (the rate limit may still hold it back).
// false: it could not be made; the match is lost, alone.
type Out func(m Match) bool

func (p *Program) OnEvent(s *State, ck *clock.Instance, e event.Event, tables expr.Row, out Out)
func (p *Program) OnTimers(s *State, ck *clock.Instance, fires []clock.Timer, out Out)
func (p *Program) OnDiscard(s *State, ck *clock.Instance, refs []uint64)
func (p *Program) Stats() Stats // failed conditions; events with a failed condition

func (s *State) Walk(fn func(component, key string, state any))
func (s *State) Timers(dst []clock.Timer) []clock.Timer
```

**Changes from the Plan's §2, S1:**

| Plan | Here | Why |
|---|---|---|
| `New(cfg) (*Program, error)` | `Check(cfg) error`, called inside `compile` at `Build`; `New(cfg) *Program` | `NewBody` has no error result (`internal/plan/plan.go:63`); an error must be a deploy error |
| `OnEvent(...) (errored bool)` | counters read through `Stats()` | one boolean cannot say what failed, or count a failure at a timer |
| `OnCompletion(s, ck, ref, out)` called by plan per timer | `OnTimers(s, ck, fires, out)`, which checks the kind itself | plan may not name `clock.Completion` (`internal/clock/clock.go:221`) |
| "set the once mark" | `once` releases every match (part 1 E3, T1) | a second waiting match alerted again |

### 3. Nothing is shared between shards, and every error is a deploy error

The plain body is the model: `Build` compiles once to fail at deploy (`internal/plan/plan.go:213`), and each `NewBody` call compiles again, so "each body owns its trees" (`plan.go:262-267`).

```go
// package plan, new file internal/plan/pattern.go

// patternSpec is what Build keeps of a pattern rule: the model's nodes and the resolved ids. It holds no compiled
// expression and is not changed after Build makes it.
type patternSpec struct { /* steps, absences, within, once, the select items, target, nattrs, tsIdx, every, the scope */ }

// compile builds, for one body, a Config with its own expression trees and a body with its own output expressions
// and buffers. Its last step is pattern.Check(cfg). The body's program is not made here.
func (s *patternSpec) compile() (pattern.Config, *patternBody, error)
```

Ordered steps:

1. `Build` resolves every stream id against plan's own table of streams, refuses an `(a and b)` group as `ErrUnsupported` (§7), and fills the `patternSpec`.
2. `Build` calls `compile()` once. Every condition and every `select` item is built with `expr.BuildRunnable`, and a construct this release cannot run is wrapped as `ErrUnsupported`, as the plain body does (`internal/plan/body.go:87-97`). `pattern.Check` runs last. Any error is `Build`'s error. `Build` throws the result away.
3. `Build` sets `Rule.OnArrival = false` for a pattern rule, in so many words (`plan.go:61`; the plain rule sets true at `plan.go:216`).
4. `NewBody` calls `compile()` again, then `pattern.New(cfg)`, stores the program in the body, and sets the body's `emit`. A failure here panics with the plain body's message form (`plan.go:265`): it can only be a programming fault, since the same unchanged recipe compiled at `Build`.
5. **Never** build one `Config` and give it to two `New` calls: the slices and the `expr.Expr` values inside would be the same objects.

Tests (part 5 §3.3, §4): an invalid `Config`, a `select` that cannot compile and a group are all refused by `Build` before any shard starts; two bodies from one `Build` share no expression, buffer or output slice.

### 4. The row a condition reads (in `pattern`)

`expr.Row` has `Value(slot, attr)`, `Invisibles(slot)` and `Table(id) *table.Version` (`internal/expr/expr.go:25-35`). `pattern` may not import `table`, so it cannot write that last method; it gets it by embedding.

```go
// package pattern
type row struct {
	expr.Row               // the tables of the event or timer being handled: Table comes from here
	caps    []event.Event  // the match's captures; nil while the start's filter runs
	cur     event.Event    // the event being tested
	curSlot int            // the slot cur is read through
}
func (r *row) Value(slot, attr int) event.Value // slot == curSlot → cur, otherwise caps[slot]
func (r *row) Invisibles(slot int) bool         // the same choice
func (r *row) Event(slot int) event.Event       // the same choice (new method of expr.Row, §6)
```

- The `tables` argument of `OnEvent` is made by plan: its body's own output row (§5.1), filled from `e.Tables` (`internal/event/event.go:193`). A timer group runs no condition, so `OnTimers` takes no tables: plan fills the same output row from the `tables` argument of `Body.OnTimers` (`internal/partition/partition.go:58-60`) before the call.
- The program keeps one `row` and clears `caps`, `cur` and the embedded `Row` on every return, a panic included (a deferred clear, as `internal/plan/body.go:170`).
- This row is used for conditions only. The output has its own (§5.1).

### 5. The plan's pattern body

```go
type patternState struct {
	pattern.State
	anchor Anchor // the rate limit's mark (internal/plan/body.go:116)
}
func (s *patternState) Walk(fn func(component, key string, state any)) // State's entries, then ("anchor", "", At) when set
// Timers is promoted from the embedded pattern.State.

type patternBody struct {
	prog   *pattern.Program
	emit   emission  // §5.2
	sel    []proj
	target int
	nattrs int
	tsIdx  int       // -1 when the output stream has no time attribute to fill
	buf    []event.Value
	row    matchRow  // §5.1
	cur    *patternState // the state of the key being handled; nil between calls
	stats  Stats     // this body's own: Suppressed (written by emit), FailedOutputs
}

func (b *patternBody) NewState(*partition.Instance) partition.OpState
func (b *patternBody) OnEvent(in *partition.Instance, e event.Event)
func (b *patternBody) OnTimers(in *partition.Instance, fires []partition.Timer, tables any)
func (b *patternBody) OnDiscard(in *partition.Instance, refs []uint64)
func (b *patternBody) OnPurge(*partition.Instance) // does nothing
func (b *patternBody) Stats() Stats
func (b *patternBody) output(m pattern.Match) bool // the pattern.Out of this body

var _ partition.Body = (*patternBody)(nil)
var _ partition.OpState = (*patternState)(nil)
var _ Counted = (*patternBody)(nil)
```

- `OnEvent` and `OnTimers` set `b.cur` to the key's state and `b.row.tables` to the snapshot of the event or of the advancing message, call the program with `b.output`, and clear `b.cur` and the whole `b.row` in a deferred call, so nothing of a key or an event is held between calls, a panic included.
- `Stats()` returns a copy of `b.stats` with `Errored` set to the program's count of events with a failed condition. It adds nothing up, so reading it twice gives the same numbers.
- `OnTimers` passes `fires` straight to `b.prog.OnTimers`. Plan reads no field of a timer and names no kind.
- `compile` makes the body complete: `b.buf = make([]event.Value, nattrs)`, once; `b.emit.stats` points at `b.stats`, never nil; `tsIdx` starts at -1.

#### 5.1 The output and its row

```go
// matchRow is the row a select reads: every slot is a capture of the completed match.
type matchRow struct {
	caps   []event.Event   // lent by the program for the length of one output call
	tables *table.Snapshot // of the completing event, or of the message that moved the clock
}
func (r *matchRow) Value(slot, attr int) event.Value { return r.caps[slot].Values[attr] }
func (r *matchRow) Invisibles(slot int) bool         { return r.caps[slot].Invisibles }
func (r *matchRow) Event(slot int) event.Event       { return r.caps[slot] }
func (r *matchRow) Table(id int) *table.Version      { return r.tables.Table(id) }
```

Today's `plan.row` ignores the slot (`internal/plan/body.go:145`); used for a pattern it would read both sides of a match from one event. `output(m)` in order:

1. bind `b.row.caps = m.Captures`, and in one deferred call clear the row's captures and `clear(b.buf)`: on every way out, an error and a panic included, the body holds nothing of the match (as the plain body, `body.go:177-181`);
2. evaluate each `select` item into `b.buf` (widening ints as the plain body does, `body.go:210-222`). An error → `b.stats.FailedOutputs++`, return **false**. Nothing else has happened: the rate limit's mark is untouched;
3. when `b.tsIdx >= 0`: `b.buf[b.tsIdx] = event.Value{Kind: event.TTimestamp, T: m.End}`;
4. call `b.emit.out(&b.cur.anchor, m.End, event.Event{StreamID: b.target, Ts: m.End, Values: buf})`, which clones the values it emits. Its second argument is the time the rate limit counts with: for a pattern the match's end, which the rule's clock has reached (#141);
5. return **true**, whether or not the rate limit held the output back. A suppressed output is a completed match: the skip and `once` apply (R1). With `once` this can never spend the one alert on a suppressed output, because a fresh state has no mark and a failed output does not set one.

**Which tables an output reads:** on an event, that event's; at a timer, those carried by the message that moved the clock, which may be newer than any captured event's. A condition has always read its own event's. Stated in the semantics, with `TestPatternSnapshotAtCompletion`. A decision that must not change later (an authorization) is carried in the event, never read from a table at output time.

#### 5.2 The emission stage, shared

```go
type emission struct {
	every int64
	emit  func(event.Event)
	stats *Stats // the owning body's own Stats; set when the body is made, never nil
}
// out was emitOrSuppress, moved without a change in #133; at, the time the rate limit counts with, came with #141.
func (s *emission) out(a *Anchor, at int64, e event.Event)
```
Both body kinds hold one. A second copy of the rule is refused in review. The plain body's benchmark may not lose 5 % (ground rule 13a).

#### 5.3 A key per input stream

`Rule.Inputs` gets one entry per distinct stream the pattern reads, in declared order, a stream used by several elements listed once; `KeyAttrs` one entry per input (`internal/plan/plan.go:58-59`). Today `rule()` reads one source stream (`plan.go:197`) and `key()` skips the others (`plan.go:226-228`). A test uses two schemas whose key columns sit at different indexes, and a stream used by two steps.

### 6. Evidence, the writer and the flag

**One writer, in `internal/event`.** Today `AppendEvent` writes the closing brace after batch, stream and the optional `ts`, and has no place for a step; recording uses the private `appendEvent` with a skipped attribute, and the helpers `appendTime`, `appendString` and `errTimeRange` (`internal/playback/encode.go:152-184`, `:214-230`; `internal/playback/recorder.go:35`, `:57`, `:76-96`).

```go
// package event: one implementation, with an optional skipped attribute and an optional step.
func AppendValue(dst []byte, v Value) ([]byte, error)
func AppendEvent(dst []byte, s Schema, e Event) ([]byte, error)                      // as today
func AppendRecordingEvent(dst []byte, s Schema, e Event, skip string) ([]byte, error) // what recording calls today
func AppendCapture(dst []byte, s Schema, e Event, step string) ([]byte, error)        // an evidence entry
```

- `AppendCapture` writes the event's form with `"step":<escaped name>` after the optional batch and before `stream`, so the names stay sorted: `attrs`, `batch`, `step`, `stream`, `ts`.
- **Exported with them:** `AppendString`, `AppendTime` and `ErrTimeRange`. A recording writes its own envelope with today's `appendString` and `appendTime` (`internal/playback/recorder.go:57-214`), and `trace.go:48`, `:63` and `verdict.go:237` use them too; without the exports playback would keep a second copy of the escaping.
- **Error texts stay as they are.** Today's texts begin with `playback: stream "S":`, and tests pin them with `errors.Is(err, errTimeRange)` (`internal/playback/encode_refusals_internal_test.go:47`, `:119`, `:122`). The functions of `event` return the text without `playback: `. `playback.AppendEvent` and `playback.AppendValue` stay as forwards that add it, so their callers do not change, the root's `sink.go:23` among them.
- The move is its own pull request with no behaviour change: the byte, allocation and refusal tests pass unchanged before anything new is added.
- `chain(a, b, …)` writes a JSON list in step order with one `AppendCapture` per argument, separated by a comma and no space (D-2026-12-27 5). Objects are compared as text, so the separator is part of the contract. The finished text is copied before the scratch buffer is used again, and a buffer that grew past 64 KiB is let go, so one large alert does not keep its size for the life of the shard.
- **Nesting.** Evidence inside an alert's own log line sits four levels deeper than in its event's payload, so the intake accepts a payload at most `MaxDepth-4` deep and every alert can be read back. Until 2026-12-30 it was `MaxDepth-1`.

**Interfaces.** `expr.Row` gains `Event(slot int) event.Event`. `expr.Scope` gains `Schema(slot int) event.Schema` and `Bare() (slot int, ok bool)`. The validator's scope has only the model's stream at hand, not a runnable schema: it builds the `event.Schema` from the model for type checking and never makes a writer. Every implementer of `Row` and `Scope` gets the new methods, with their real bodies, in the pull request that adds them: `internal/plan/body.go`, `internal/validate/scope.go`, and expr's two test helpers (`helpers_test.go`, `member_test.go`). There is no other implementer.

**The flag.** A bare `text_invisibles` reads `Bare()`'s slot, not slot 0 (`internal/expr/expr.go:155-164`). In a pattern's `select`, `Bare()` is not ok and the bare name is E-NAME-001.

### 7. Refused at deploy

| Code | Refused | Decision |
|---|---|---|
| E-PAT-007 | a step's condition names a later step; an absence's names anything but its own event and the first step | D-2026-12-27 2 |
| E-PAT-008 | `chain` with its arguments out of step order, or a step named twice | Plan §0.12 |
| E-IDLE-001, extended | **any pattern rule** that reads a stream with no `idle after` | Answer Q3 |
| E-NULL-001 and E-NULL-002, corrected | an optional attribute compared without a null test, judged per element: a test on one element's attribute no longer covers another element of the same stream | 5 of 2026-12-30 |
| `ErrUnsupported`, "a logical and group" | `(a and b)`, until S4.2 | Plan §0.12 |
| `ErrUnsupported`, "a timed absence" | `and not … for`, until S4.1c | decision 14 of 2026-12-28 |

**E-PAT-007.** The walk covers every expression of the element, a qualified `capture.text_invisibles` and a name inside a function call included. An unknown name stays E-NAME-001. "Later" and "order" are judged on capture slots, so an absence written between two steps does not shift them (`internal/validate/scope.go:26-38` gives a slot to each step and each absence).

**E-IDLE-001.** Today `timerReason` (`internal/validate/graph.go:285-298`) answers, in this order: a window; two or more streams; a pattern with an absence. **Add a last case:** any other `model.BodyPattern` rule, with the reason `"a pattern"`. The earlier cases keep their words and their order. Kept as they are: one report per stream, however many rules read it, and no report when the stream's `idle after` is itself invalid (`graph.go:271-277`). With the change go: `docs/language/errors.md`; `SPEC.md` §4.2's sentence that lists who needs `idle after`; `SEMANTICS.md`'s idleness paragraph (line 55); and one new file, `internal/validate/testdata/e-idle-001-pattern-no-absence.cep`. It does not go under `docs/language/invalid/`, where every file must fail in the parser (`internal/parser/corpus_test.go:26-37`). The row `pattern_without_absence` of `internal/validate/operands_test.go:186` expects no finding today and is the test that turns red first. A plain rule is not covered: it sees each event on arrival (`OnArrival`, `internal/partition/partition.go:104-106`). Why it is a correctness rule: a pattern's events wait in the rule's clock until the clock passes them, and without `idle after` a quiet stream never moves it.

### 8. The clock, S4.1d only

No exported change. `RuleClock` keeps fired and cancelled timers on a capped list, and `Schedule` takes one before it allocates (`internal/clock/rule.go:359`). One timer per match stays (two per key was dropped: a fired timer is deleted from the key's map, `rule.go:300`, so scheduling under the same reference allocates again).

The order inside the clock is fixed, because `takeGroup` reads a timer's `ref`, `due` and `kind` **after** `removeTimer` today (`rule.go:203-208`):

1. copy the callback's values (`ref`, or `due`, `kind`, `ref`) out of the timer;
2. remove it from the heap and from the key's map;
3. only then clear it and put it on the list;
4. on reuse, set **every** field.

The same order holds in `Cancel`, `CancelAll`, the TTL timer and a key's reset. The list never holds a pointer to a key. `TestTimerReuseGroup` (part 5 §5) covers both callback lists. The allocation pin holds below the list's cap; above it only correctness is promised.

### 9. Statistics: fields, units, paths

| Field | Unit | Type | Path to the public number |
|---|---|---|---|
| `Errored` | events on which at least one condition failed (for a plain rule: events an expression error dropped) | `plan.Stats` (`internal/plan/plan.go:66-70`) | `internal/runtime/stats.go:71` and `internal/runtime/sync.go:148` → `RuleStats.Errored` (`stats.go:17`, `:48`) |
| `Suppressed` | accepted outputs the rate limit held back | `plan.Stats` | the same two paths → `RuleStats.Suppressed` |
| `FailedOutputs` | matches lost because their output could not be made | `plan.Stats`, new (decision 8 of 2026-12-28) | the runtime's `RuleStats` (`internal/runtime/runtime.go:128`), then the same two paths → `RuleStats.FailedOutputs`, new; `api/exports.golden:62` |
| failed conditions | single evaluations that failed | `pattern.Stats`; not public | read in tests and in the body's own statistics |

Playback counts and explains errors too (`internal/playback/expect.go:134`, `internal/playback/verdict.go:185-186`); both are updated so that a pattern's event with a failed condition is not called "dropped".

**An `expect` block fails when an output of its rule failed** ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 6), also when the outputs that did come out match the list. `Counts` gains `FailedOutputs`, `blockCounts` fills it, and the verdict names the number ("1 output could not be made"). Otherwise `then X [ ]` passes on a match whose alert was lost. The verdict looks at the number **before** it returns "equal" for matching outputs (`internal/playback/verdict.go`, `firstDivergence`), and names it beside a mismatch or a panic too, at the place it reports today. A failed condition alone does not fail a block.

**Five public numbers for an operator** ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 3), in S4.1b. The names are settled in that sprint's API change.

| Number | Unit | Taken from | Over the shards |
|---|---|---|---|
| the most open matches | matches of one key, the largest since the start | `pattern.Stats` | the largest |
| skipped matches | matches | `pattern.Stats` | the sum |
| events waiting | events of the rule that its clock has not passed yet, now | the rule's clock | the sum |
| how far the clock is behind | milliseconds between the last intake stamp, the same one for every shard, and the rule's clock, now. A healthy rule shows about the largest `d` of its inputs and not 0, since a clock never passes the arrival less `d` ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 13); only the drain at `Stop` can take it past the last stamp, and the number is negative then; **none** until every input of the rule has given the clock a value, which can be after the first event (the clock then stands at the smallest `int64`, and a subtraction would overflow) | the rule's clock | the largest |
| time since the source last sent | milliseconds per source stream, now, a late or a refused input included; it grows on ticks while the source is silent; none before the first, which is not 0 | the ingest step, a field of its own: since 2026-12-30 the registry keeps the last *progress* and not the last arrival | one intake, so none |

A replay reports the first three as the live run did, read at the same place of the intake; the last two compare with a wall clock and are live only.

### 10. Decided

Failed outputs get a public field (Answer D1). §9 lists the paths it travels.

### 11. Settled points

1. `pattern.New` panics only for a programming fault after a successful `Build` of the same unchanged recipe.
2. `row.Value` chooses by `slot == curSlot`; within one legal assignment there is no clash. Which assignments a pair allows is S4.2's question.
3. `once` cannot be spent on a suppressed output (§5.1, step 5). Tested under `every` and `once`.
4. The extended E-IDLE-001 does not cover plain rules.

### 12. Sentences the semantics get

Written into SEMANTICS and SPEC §6 by S4.1b's first pull request (number 5 by S4.1c), each beside the text it corrects.

1. **Live and playback** (§2.1's guarantee, §10's determinism). *Replaying a complete recording (events, tables, ticks and the stop, if there was one) on the same release with the same configuration gives, for each rule and key, the live run's outputs in the same order, bytes included, as they are before a sink delivers them. A recording that simply ends moves no clock. A fixture written by hand need not give the live outputs: its end moves the clock to infinity, and an output made by a timer reads the tables as they are when the clock moves, which in a fixture is with its events and not with ticks.*
2. **The skip** (§6.5). In place of "MATCH_RECOGNIZE 'skip past last row' semantics": *the first accepted completion wins, and the skip then drops every match that started at or before its last captured event, in the order of §2.2. For one key, matches that are ready on the same event, and those of one timer group that are still there, are offered in the order they started; separate events of one instant run in their own order. A match whose output cannot be made is lost alone and skips nothing; a suppressed one skips as an emitted one does. SQL's `MATCH_RECOGNIZE` with `AFTER MATCH SKIP PAST LAST ROW` prefers the match that started first.* K26 is the example: two sessions read, the second one sends first, and the alert names the second.
3. **Order between keys** (§2.2). *For one rule on one shard, alerts of different keys at one instant come in the order of their events when an event completes them, and in the order in which their keys were born when a timer does: a key is born with its first released event, and again after a purge or a reset. Within one key's timer group they come in the order the matches started. Over several shards, order is promised per key only.*
4. **One instant** (§6.4). *A match with an absence whose time is not over waits until the clock is past its deadline (`wm > deadline`; the text says `wm ≥ deadline` in places), so every event of the deadline's own instant can still defeat it. A match with none still open completes on its last event, before a later event of the same instant: with `for 3 min`, A 0 and B 4 complete on B, while A 0 and B 3 still wait for an H at 3.*
5. **A failing absence condition** (§6.4). *It does not defeat. So an error in it can let an alert out that a correct condition would have stopped, and with `output first every D` an alert that was emitted then holds back the next ones for D. The rule's `Errored` counts the events on which a condition failed; it does not say which alert was touched. Write absence conditions that cannot fail.*
6. **`once`** (§6.5). *A key alerts at most once in each of its lives. A key that never falls silent for its `ttl` has one life, unless a panic resets it; a purge, a reset or a restart of the engine forgets the mark.*
7. **What an error costs** (§10, which says that an event with an expression error is dropped for the rule). *For a pattern, a condition that fails costs one try: this match does not take the event, or is not defeated by it; other matches still use the event, and it may still start one. An output that cannot be made costs its match: it is counted in `FailedOutputs`, uses up neither the skip nor `once` nor the rate limit, and the next match that is ready on the same event or timer is offered. In an `expect` block a failed output fails the block* (SPEC §6.8).

## Part 3. Examples

*Paths are relative to `main` @ `080412b3c` unless the Plan's branch is named. The rule files below are proposals until the sprint's own commits change the corpus.*

**Keep the decisions separate.** K reports a completed send that violates the example policy. M reports a missing acknowledgment. T preserves the full-window approval behavior for conformance only. These are independent programs, never a pipeline. Inputs come from the host. Output of one rule cannot feed another in this version (Sem:49). Only K requests containment, through an illustrative local endpoint. K does not prevent the first send. M escalates for investigation. T never controls an agent (Answers Q1–Q3).

### K · Kill switch

Proposed replacement for 01, retaining its name, parameter defaults, agent key, ten-minute suppression and output contract (01:6–11,17–27,45–49). One deployment here covers one tenant with globally unique agent IDs inside it. Trustworthy gateway records use UTC event time. A `read` means data was accessed. A `send` means an outbound action ran, excluding proposals, retries of the same record, errors and denials. The producer maps actual tool outcomes to these values and gives each event a stable `eventId`. Deduplicate deliveries before admission. The ID supports deduplication and evidence. The rule does not filter on it. The matcher does not prove what content the send carried. Pass opaque resource and destination identifiers, never message contents or credentials. Evidence repeats original attributes (Q:2452).

**The session id is the gateway's, never the agent's.** The rule joins the read and the send on it, so an agent that could choose it would send under a fresh one and never match. Where the gateway cannot vouch for a session, leave the session out of the condition and match per agent.

**Changing the approved destinations.** `Table.Load` and `Upsert` add and overwrite rows; they remove none (`table.go:108`). To replace the list, first write the new rows, then `Delete` the old ones: for a moment both are approved. The other order would report correct sends.

**Example policy, proposed.** The host loads sensitive resources and ordinarily permitted destinations before intake. A destination absent from the allowlist requires a valid grant for this particular send. The gateway sets the required boolean `hasSendGrant` from an authoritative check against the exact agent, session, action ID, destination and effective time when the send ran. True means an applicable exception existed then. False means no exception. Non-send events carry false. The agent cannot set this field. A missing or untrusted decision is a data-quality fault for the host, never silently coerced to false. Only use this variant where exception grants are allowed. If destinations are categorically forbidden or no grant source exists, use K-D below. For this example a missing destination is outside policy. A host unable to bind the destination must not assert a grant. Ensure table labels reflect the effective policy. Reads see the snapshot at their respective ingest positions, even if their events are later reordered (Sem:21–24,69).

```cep
language cep/0.1;

-- These expectations use the default kill_window.
param kill_window duration = 5 min;
param IAM_WEBHOOK string = 'http://localhost:9000/iam-hook';

-- Comparison setting. For lower delay on a measured feed use bounded 30 sec idle after 30 sec.
stream AgentActions (agentId string, sessionId string, eventId string,
                     action string, resource string, destination string optional,
                     hasSendGrant bool, ts timestamp)
  time ts watermark bounded 2 min idle after 1 min;

table SensitiveResources (resource string) primary key (resource);
table ApprovedDestinations (destination string) primary key (destination);

@sink(type = 'http', url = ${IAM_WEBHOOK}, @map(type = 'json'))
stream AgentKillSwitch (agentId string, sessionId string,
                        reason string, evidence object, ts timestamp);

rule AgentKillSwitch
  intent 'Request containment after a sensitive read and an out-of-policy send in the same session.'
  partition by agentId of AgentActions ttl 15 min
  from every read = AgentActions[action == 'read' and resource in SensitiveResources]
    -> egress = AgentActions[action == 'send' and sessionId == read.sessionId
                             and (destination is null or destination not in ApprovedDestinations)
                             and hasSendGrant == false]
  within ${kill_window}
  after match skip past last
  late events drop
  expect given table SensitiveResources [ {resource: 'vault'} ]
         given AgentActions [
           {agentId: 'a1', sessionId: 's1', eventId: 'r1', action: 'read', resource: 'vault', hasSendGrant: false, ts: timestamp '2026-01-01T10:00:00Z'},
           {agentId: 'a1', sessionId: 's1', eventId: 'e1', action: 'send', resource: 'vault', destination: 'outside', hasSendGrant: false, ts: timestamp '2026-01-01T10:03:00Z'} ]
         then AgentKillSwitch [
           {agentId: 'a1', sessionId: 's1', reason: 'sensitive-read-then-unapproved-egress', ts: timestamp '2026-01-01T10:03:00Z',
            evidence: '[{"attrs":{"action":"read","agentId":"a1","destination":null,"eventId":"r1","hasSendGrant":false,"resource":"vault","sessionId":"s1","ts":"2026-01-01T10:00:00.000Z"},"step":"read","stream":"AgentActions"},{"attrs":{"action":"send","agentId":"a1","destination":"outside","eventId":"e1","hasSendGrant":false,"resource":"vault","sessionId":"s1","ts":"2026-01-01T10:03:00.000Z"},"step":"egress","stream":"AgentActions"}]'} ]
  expect given table SensitiveResources [ {resource: 'vault'} ]
         given AgentActions [
           {agentId: 'a1', sessionId: 's1', eventId: 'r1', action: 'read', resource: 'vault', hasSendGrant: false, ts: timestamp '2026-01-01T10:00:00Z'},
           {agentId: 'a1', sessionId: 's1', eventId: 'e1', action: 'send', resource: 'vault', destination: 'outside', hasSendGrant: true, ts: timestamp '2026-01-01T10:03:00Z'} ]
         then AgentKillSwitch [ ]
  expect given table SensitiveResources [ {resource: 'vault'} ]
         given AgentActions [
           {agentId: 'a1', sessionId: 's1', eventId: 'r1', action: 'read', resource: 'vault', hasSendGrant: false, ts: timestamp '2026-01-01T10:00:00Z'},
           {agentId: 'a1', sessionId: 's1', eventId: 'u1', action: 'read', resource: 'wiki', hasSendGrant: false, ts: timestamp '2026-01-01T10:01:00Z'} ]
         then AgentKillSwitch [ ]
  expect given table SensitiveResources [ {resource: 'vault'} ]
         given AgentActions [
           {agentId: 'a1', sessionId: 's1', eventId: 'r1', action: 'read', resource: 'vault', hasSendGrant: false, ts: timestamp '2026-01-01T10:00:00Z'},
           {agentId: 'a1', sessionId: 's2', eventId: 'r2', action: 'read', resource: 'vault', hasSendGrant: false, ts: timestamp '2026-01-01T10:01:00Z'},
           {agentId: 'a1', sessionId: 's2', eventId: 'e1', action: 'send', resource: 'vault', destination: 'outside', hasSendGrant: false, ts: timestamp '2026-01-01T10:02:00Z'},
           {agentId: 'a1', sessionId: 's1', eventId: 'e2', action: 'send', resource: 'vault', destination: 'outside', hasSendGrant: false, ts: timestamp '2026-01-01T10:03:00Z'} ]
         then AgentKillSwitch [ {agentId: 'a1', sessionId: 's2', reason: 'sensitive-read-then-unapproved-egress', ts: timestamp '2026-01-01T10:02:00Z'} ]
  select read.agentId, read.sessionId, 'sensitive-read-then-unapproved-egress' as reason,
         chain(read, egress) as evidence
  output first every 10 min
  insert into AgentKillSwitch;
```

**Refused input.** If `hasSendGrant` is missing or null the required field fails decoding. A live payload enters the rejection path, never the matcher. That send cannot alert. Check `Stats.Streams["AgentActions"].Rejected`, including a test with one omitted field and a positive control with explicit false. The test is `TestPatternMissingGrantIsRejected`; it must fail when the field is declared `optional`, where the alert is just as silent and only the counter tells. Successful enqueue alone cannot verify admission (`internal/event/decode.go:187–208`, `internal/runtime/boundary.go:91–118`, `internal/runtime/ingest.go:90`, `stats.go:13–14,41–42`). Monitor rejections at the gateway and route missing decisions for investigation.

Use the default parameter values in the expectations. Spec:183 requires exact JSON text when asserting object fields. The expected chain uses the step names in written order, sorted attribute names, explicit nulls and the timestamp attribute only (Q:2452, `internal/playback/encode.go:152–184,214–230`). Preserve originals. The first expect above holds the literal text. A rate-limited burst supplies a single triggering example, so retain source records for investigation. A second independently qualifying session may lose its partial to the agent's skip or its output to suppression (Sem:135,180,184).

### K-D · Destination-only replacement when the producer has no grant field

Proposed `docs/language/examples/12-destination-policy.cep`. Standalone alternative to K, selected by the integrator before deployment. It claims only a violation of the destination policy. Do not deploy both on the same feed. Supply the same allowlist and sensitivity data as K. Here, as in K, null and the string `unknown` are distinct. This alternative deliberately leaves the response unbound in the sample.

```cep
language cep/0.1;

-- Comparison setting. For lower delay on a measured feed use bounded 30 sec idle after 30 sec.
stream AgentActions (agentId string, sessionId string, eventId string,
                     action string, resource string, destination string optional, ts timestamp)
  time ts watermark bounded 2 min idle after 1 min;
table SensitiveResources (resource string) primary key (resource);
table ApprovedDestinations (destination string) primary key (destination);
stream DestinationAlerts (agentId string, sessionId string, reason string, evidence object, ts timestamp);

rule DestinationViolation
  intent 'Report a sensitive read followed by a send to a missing or unlisted destination.'
  partition by agentId of AgentActions ttl 15 min
  from every read = AgentActions[action == 'read' and resource in SensitiveResources]
    -> egress = AgentActions[action == 'send' and sessionId == read.sessionId
                             and (destination is null or destination not in ApprovedDestinations)]
  within 5 min
  after match skip past last
  late events drop
  expect given table SensitiveResources [ {resource: 'vault'} ]
         given AgentActions [
           {agentId: 'a1', sessionId: 's1', eventId: 'r1', action: 'read', resource: 'vault', ts: timestamp '2026-01-01T10:00:00Z'},
           {agentId: 'a1', sessionId: 's1', eventId: 'e1', action: 'send', resource: 'vault', destination: 'outside', ts: timestamp '2026-01-01T10:03:00Z'} ]
         then DestinationAlerts [ {agentId: 'a1', sessionId: 's1', reason: 'destination-outside-policy', ts: timestamp '2026-01-01T10:03:00Z'} ]
  expect given table SensitiveResources [ {resource: 'vault'} ]
         given table ApprovedDestinations [ {destination: 'inside'} ]
         given AgentActions [
           {agentId: 'a1', sessionId: 's1', eventId: 'r1', action: 'read', resource: 'vault', ts: timestamp '2026-01-01T10:00:00Z'},
           {agentId: 'a1', sessionId: 's1', eventId: 'e1', action: 'send', resource: 'vault', destination: 'inside', ts: timestamp '2026-01-01T10:03:00Z'} ]
         then DestinationAlerts [ ]
  expect given table SensitiveResources [ {resource: 'vault'} ]
         given AgentActions [
           {agentId: 'a1', sessionId: 's1', eventId: 'r1', action: 'read', resource: 'vault', ts: timestamp '2026-01-01T10:00:00Z'},
           {agentId: 'a1', sessionId: 's2', eventId: 'r2', action: 'read', resource: 'vault', ts: timestamp '2026-01-01T10:01:00Z'},
           {agentId: 'a1', sessionId: 's2', eventId: 'e1', action: 'send', resource: 'vault', destination: 'outside', ts: timestamp '2026-01-01T10:02:00Z'},
           {agentId: 'a1', sessionId: 's1', eventId: 'e2', action: 'send', resource: 'vault', destination: 'outside', ts: timestamp '2026-01-01T10:03:00Z'} ]
         then DestinationAlerts [ {agentId: 'a1', sessionId: 's2', reason: 'destination-outside-policy', ts: timestamp '2026-01-01T10:02:00Z'} ]
  select read.agentId, read.sessionId, 'destination-outside-policy' as reason, chain(read, egress) as evidence
  output first every 10 min
  insert into DestinationAlerts;
```

### M · Missing acknowledgment

Proposed `docs/language/examples/11-overdue-ack.cep`. Two independent inputs. The host issues each request exactly once with a stable ID that is never reused for that agent. The second feed contains authenticated acknowledgments only. Wrong IDs must not defeat another pending request. Keep multiple requests per agent observable, without rate suppression. Route the output to the escalation listener, separate from the disable endpoint (Answers Q2). Source silence does not prove refusal. No extra silence field is part of this release (Answers Q7).

```cep
language cep/0.1;

stream Requests (agentId string, requestId string, ts timestamp)
  time ts watermark bounded 2 min idle after 1 min;
stream Acknowledgments (agentId string, requestId string, ts timestamp)
  time ts watermark bounded 2 min idle after 1 min;
stream Escalations (agentId string, requestId string, reason string, evidence object, ts timestamp);

rule MissingAcknowledgment
  intent 'Escalate a request without a matching acknowledgment by its five-minute deadline.'
  partition by agentId of Requests, agentId of Acknowledgments ttl 15 min
  from every req = Requests
    and not Acknowledgments[requestId == req.requestId] for 5 min
  within 5 min
  after match skip past last
  late events drop
  expect given Requests [ {agentId: 'a1', requestId: 'q1', ts: timestamp '2026-01-01T10:00:00Z'} ]
         then Escalations [ {agentId: 'a1', requestId: 'q1',
           reason: 'no matching acknowledgment observed by the deadline', ts: timestamp '2026-01-01T10:05:00Z'} ]
  expect given Requests [ {agentId: 'a1', requestId: 'q1', ts: timestamp '2026-01-01T10:00:00Z'} ]
         given Acknowledgments [ {agentId: 'a1', requestId: 'q1', ts: timestamp '2026-01-01T10:05:00Z'} ]
         then Escalations [ ]
  expect given Requests [ {agentId: 'a1', requestId: 'q1', ts: timestamp '2026-01-01T10:00:00Z'},
                          {agentId: 'a1', requestId: 'q2', ts: timestamp '2026-01-01T10:01:00Z'} ]
         given Acknowledgments [ {agentId: 'a1', requestId: 'q2', ts: timestamp '2026-01-01T10:02:00Z'} ]
         then Escalations [ {agentId: 'a1', requestId: 'q1',
           reason: 'no matching acknowledgment observed by the deadline', ts: timestamp '2026-01-01T10:05:00Z'} ]
  select req.agentId, req.requestId, 'no matching acknowledgment observed by the deadline' as reason,
         chain(req) as evidence
  insert into Escalations;
```

### T · Retained timed conformance rule

Proposed `internal/playback/testdata/timed-approval.cep`. Use the timed interpretation in isolation for regression tests. A send approval cancels for the same agent and session anywhere after the read through its inclusive deadline, even after the send. It need not authorize that individual send. This deliberately weaker rule must not drive a disable. No rate limit here so skip and later independent matches stay visible. Also run a version with 01's ten-minute suppression for C3. L1 uses its own one-step shape (Answers Q1, Sem:124–135,180, plan check:254,263).

```cep
language cep/0.1;

stream AgentActions (agentId string, sessionId string, action string,
                     resource string, destination string optional, ts timestamp)
  time ts watermark bounded 2 min idle after 1 min;
stream HumanApprovals (agentId string, sessionId string, approvedAction string, ts timestamp)
  time ts watermark bounded 2 min idle after 1 min;
table SensitiveResources (resource string) primary key (resource);
table ApprovedDestinations (destination string) primary key (destination);
stream TimedAlerts (agentId string, sessionId string, evidence object, ts timestamp);

rule TimedApprovalWindow
  intent 'Report an unlisted send if no session send approval was observed during five minutes from the read.'
  partition by agentId of AgentActions, agentId of HumanApprovals ttl 15 min
  from every read = AgentActions[action == 'read' and resource in SensitiveResources]
    -> egress = AgentActions[action == 'send' and sessionId == read.sessionId
                             and (destination is null or destination not in ApprovedDestinations)]
    and not HumanApprovals[sessionId == read.sessionId and approvedAction == 'send'] for 5 min
  within 5 min
  after match skip past last
  late events drop
  select read.agentId, read.sessionId, chain(read, egress) as evidence
  insert into TimedAlerts;
```

### Time and delivery

All four blocks use the existing two-minute delay and one-minute idle threshold for comparison. For a closely ordered gateway, replace the AgentActions time clause in K or K-D with `time ts watermark bounded 30 sec idle after 30 sec;`. That shortens detection latency but a read that reaches the stream more than 30 seconds after its own time may be dropped. No production delay has been measured. Every pattern input must declare `idle after` under Answers Q3. Fifteen minutes of state lifetime covers all default bounds and suppression periods (Sem:188). These are reproducible demo settings. For a different feed choose the delay from its observed out-of-order arrivals and check late drops before promising response times. Small delay trades tolerance for speed. While the stream stays active, progress depends on newer event timestamps, each counted at most up to its arrival. A quiet key alone does not imply a quiet stream (Spec:77, Sem:43–61,130).

A K match is stamped at the send. In the isolated, quiet test K can release at the first tick strictly over two minutes after the send, or strictly over 30 seconds for the gateway profile, given synchronized clocks and event time equal to arrival time. M and T are stamped at first capture plus five minutes and require both input clocks to pass the deadline. Times in part 4 are simulated release conditions. Use a measured end-to-end delay in `docs/sprints/sprint-plan.md:170–175`. Update the demo and S6.1 builder parity target together (Answers Q2,Q6, sprint-plan:199–203). Never put a real endpoint or credentials in the examples.

### What changes with the examples

When authorized, update 01, add 11 and 12 with their own expectations, and keep T in testdata. Correct the embedded rule at Spec:118–125 and the scenario and rule in `docs/product/02-roadmap.md:13–16,22–47`. Adjust corpus coverage, `conformance/notbuilt.json` and regenerate baselines only when the matcher works. Reconcile `internal/playback/baseline_test.go:37–40` and `internal/validate/corpus_test.go:16–20` (12 files today, 14 with both additions), and the parser differential's file floor (`internal/parser/corpus_helpers_test.go:8–11`). Preserve existing torture and dated evaluation records. Update the S5.1 HTTP check to verify K, including a positive witness that the send time has passed before accepting silence. Exercise M separately against a stub escalation listener. Keep Go builder parity for both examples (sprint-plan:170–175,199–203, Answers Q2,Q6). No approval stream participates in K.

### Decided

- **The grant field is required** (Answer D2). A send whose record lacks it is refused at intake and counted as rejected; it raises no alert, and the application watches that counter. Treating a missing value as "no grant" would ask to disable an agent on a fact the gateway could not establish.
- **The policy lives in the rule** (Answer D3): a table of approved destinations, with a grant on the send for an exception, and the destination-only variant for a hard prohibition. One trusted verdict field set by the gateway was the alternative; it would hide the policy from the rule's reader.

The producer's contract is confirmed before a real response is wired. None of the new names, fields or example paths here changes a published file until the sprint's own commits make the change.

## Part 4. Traces

*Derived by hand from part 3, before any run. Test names and paths are proposals. The default time origin is 2026-01-01 10:00:00.000 UTC. Numbers are **elapsed minutes** except the explicit millisecond offsets. A result at 3 means a stamp of 10:03, independent of delivery time.*

### Test contract

Use one registry in `internal/playback/pattern_cases_test.go` for the plan's section 6 and the additions in part 4 and part 5. Pin, per namespace, the unique ID set, the number of rows that expect output, the number that expect none and the total of expected outputs. A row that expects none has a control, listed below, that must fire. Each row compares identities, order, evidence, stamps and counters. Use namespace prefixes `plan/`, `examples/` and `restart/` so IDs such as K1 and L1 stay unambiguous. Give each row its rule or variation, log, expected observations and control. Run `TestPatternExamples` over the example rows. Direct tests for progress are separate. Start a fresh app each time. Load `SensitiveResources = {vault}` and `ApprovedDestinations = {inside}` where declared, then submit the rows in the **listed arrival order**. Use part 3's default declarations. End each ordinary fixture at infinity. Compare count, exact output order, target, identity, reason where present, timestamp and original evidence bytes. Check zero panic, key error, expression error, unexpected late and suppressed counters. Assert explicit exceptions in the table. Requirements come from the owner's decisions of 2026-12-28, `docs/language/SPEC.md:98,127,175–183`, `docs/language/SEMANTICS.md:43–61,69,110–144,180–188` and the plan's cases (`s4-1/plan@7f04c4ce1 docs/sprints/s4-1-plan-check.md:248–267`).

**Notation.** Each token is kind plus time. Colon-separated suffixes override the defaults on that record only. Unless overridden the agent is a1 and the session s1. `a2` or `s2` changes that field. For K and K-D event IDs are lowercase kind and occurrence number, e.g. the first R is r1 and the second E is e2. A second read marked U is u1. Times and IDs in the inline expects in part 3 take precedence for those literal fixtures.

- R reads vault. U reads wiki. X is an unrelated lookup of wiki. All have a null destination. E is a completed send of vault to outside. `inside` is listed, `null` has no destination. `grant` means the gateway attested a valid exception for this exact send. All other K rows have false. K-D and T have no grant attribute.
- H approves a send on the separate T stream. `other` means it approves reading a calendar. K accepts no H input. A grant for another operation or one given later must leave K's send field false. Test this also at the producer boundary. The matcher cannot infer that an upstream assertion is false.
- Q opens a request. J acknowledges. Default ID q1. `q2` overrides it. Q and J have only agent, request ID and time. The stream declarations in part 3 determine tie order, even when arrival order is reversed.
- `r1,e1@3` denotes the **input** identities captured in step order and the output timestamp. For T and M these short labels identify fixture rows only, never extra schema fields. Each K result is `AgentKillSwitch`, K-D `DestinationAlerts`, T `TimedAlerts`, M `Escalations`. `none` means no output. Derive full values by substituting the original attributes of the listed rows into part 3's projection. Use hand-authored bytes like K's first expect, not the writer under test. Q4 in `s4-1/plan docs/sprints/decisions.md:2452–2453` requires every original field. Every silent case has a positive control below.

### K and K-D · Before the send versus after the send

In K require a successful send in the read's agent and session, within five minutes inclusive, outside the ordinary destination policy and without a valid exception. K-D uses only the destination policy. Both take the first eligible next step per start. Successful completion discards starts through its final captured event. The ten-minute suppression interval includes its end (Semantics:110,117,135,180). A late grant cannot rewrite a previously recorded decision.

| ID | Rule | Arrivals | Output | Why or control |
|---|---|---|---|---|
| K01 | K | R0 E3 | r1,e1@3 | Baseline, compare part 3's exact bytes |
| K02 | K | R0 U1 | none | No send, K03 adds it |
| K03 | K | R0 U1 X2 E3 | r1,e1@3 | Unrelated actions cannot replace egress |
| K04 | K | R0 E3:grant | none | Exact grant, K01 removes it |
| K05 | K | R0 E1:grant E3 | r1,e2@3 | A grant for e1 does not cover e2 |
| K06 | K | R0 E3 | r1,e1@3 | Grant issued at 4 outside this feed. Producer must retain false at 3 |
| K07 | K | R0 E3:inside | none | Listed destination, compare K01 |
| K08 | K | R0 E3:null | r1,e1@3 | Explicit missing-destination policy |
| K09 | K | R0 E3:s2 E4:a2 | none | Session mismatch then wrong agent, compare K01 |
| K10 | K | R0 E5 | r1,e1@5 | Inclusive limit |
| K11 | K | R0 E5+1ms | none | One millisecond too late, compare K10 |
| K12 | K | R0 R1:s2 E2 E3:s2 | r1,e1@2 | Skip removes the other start. Suppressed counter stays zero |
| K13 | K | R0 E1 R8 E11 R12 E13 | r1,e1@1 r3,e3@13 | Second output exactly at 1 + 10 is suppressed once. It does not move the anchor |
| K14 | K | E3 R2 | r1,e1@3 | Within disorder allowance. Order before matching |
| K15 | K | R0 E0 | r1,e1@0 | Same timestamp and stream, sequence breaks the tie |
| K16 | K | E0 R0 | none | Cannot consume an earlier send, compare K15 |
| K17 | K-D | R0 E3 | r1,e1@3 | Destination-only reason, no grant field |
| K18 | K-D | R0 E3:inside | none | Compare K17 |
| K19 | K | U0 E3 | none | Resource outside sensitive table, compare K01 |
| K20 | K | R0 R1 E3 | r1,e1@3 | Both reads qualify. Earliest wins and consumes the other |
| K21 | K | R0 E3 E4 | r1,e1@3 | Only the first send consumes the read |
| K22 | K | R0 R4 E6 | r2,e1@6 | First start expires at 5. The second is still eligible |
| K23 | K | E3 R2+30000ms | r1,e1@3 | Gateway profile, exactly 30 seconds behind the send, admitted |
| K24 | K | E3 R2+29999ms | none | Gateway profile, one stream-late read, zero construct-late. Compare K23 |
| K25 | K | R0 R1:a2 E2:a2 E3 | r2,e1@2 r1,e2@3 | Two agents inside one suppression interval. Zero suppressed. One mark for all keys would lose the second |
| K26 | K | R0 R1:s2 E2:s2 E3 | r2,e1@2 | The second session sends first. An engine blind to the session names r1. Skip removes the other start |

**Controls.** Every silent row has one that must fire, run in a fresh app, with its full result. Where a fact defeats the match, the control is the same log without that fact (M02, M05, T02, T05 and the like: without the matching acknowledgment or approval). Where something is missing, no part of the log can fire, so the control is a stated change:

| Silent rows | Control |
|---|---|
| K02, T11 | the same log with a matching send at 3 added: `R0 U1 E3` → r1,e1@3, and `R0 U1 H2:other E3` → r1,e1@5. T11's approval of another action stays |
| K04, K07, K18 | the same log with the grant false, or the destination `outside`; the policy table stays the same in both runs |
| K09 | the same log with the first send in the read's own session |
| K11, K24 | the late record moved to the inclusive limit: K10, K23 |
| K16 | the two records in the other order: K15 |
| K19 | the read of the vault in place of the wiki |
| T16 | T17 |
| the plan's N4, N6 | N5 |
| the plan's N7, Z2, Z6 | N8, Z1, Z5 |

K23 and K24 alone use part 3's 30-second gateway profile in this table. K14 uses the two-minute comparison. K20 and K21 are repeated actions with distinct IDs. Also retain plan I1 and I2 with an exact duplicate at the matcher boundary, bypassing host deduplication. K13 checks the anchor only: its suppressed pair releases itself, so it says nothing about the skip. R1 in part 5 shows that a suppressed pair is used up, and R7 that the skip follows it.

For K06 perform two separate checks. First freeze the gateway's record for e1, then grant the same operation at 4 in the **host** and confirm the record is unchanged. Replay the frozen input and assert K01. A fixture with identical inputs alone cannot prove producer correctness. K05 also needs the host to distinguish two operation IDs. No external approvals service is required for a synthetic test (Answers Q1–Q2).

### M · An acknowledgment is scoped to the request

One capture per start. The absence is active after that capture in total order through minute 5 inclusive. Its defeat consumes only matching candidates. The key's skip cutoff is its last positive event, here the request itself. A new request after it survives even if open at the earlier deadline. No suppression. See Semantics:61,124–135 and plan case G2.

| ID | Rule | Arrivals | Output | Why or control |
|---|---|---|---|---|
| M01 | M | Q0 | q1@5 | Missing acknowledgment, evidence is only the request |
| M02 | M | Q0 J3 | none | Matching ID, compare M01 |
| M03 | M | Q0 J3:q2 | q1@5 | Same agent, other request |
| M04 | M | Q0 J3:a2 | q1@5 | Same ID, other agent |
| M05 | M | Q0 J5 | none | Events at the deadline precede timer, compare M06 |
| M06 | M | Q0 J5+1ms | q1@5 | Too late in event time to defeat, no late drop |
| M07 | M | Q0 Q1:q2 J2:q2 | q1@5 | Only q2 acknowledged |
| M08 | M | Q0 Q1:q2 | q1@5 q2@6 | Both survive independently |
| M09 | M | J0 Q0 | none | Requests declared first. Reversed arrival does not change the tie, compare M01 |
| M10 | M | J0 Q1 | q1@6 | Acknowledgment before request in event time |
| M11 | M | Q0 Q0:q2 | q1@5 q2@5 | Same deadline in one group. Second start follows first in event order |
| M12 | M | Q0 Q2 J3 | none | Duplicate ID outside the producer contract. J defeats both. Compare M13 |
| M13 | M | Q0 Q2 | q1@5 q1@7 | Same duplicate ID, no acknowledgment. Verify both original request times |
| M14 | M | Q0 Q8:q2 J5 | q1@5 q2@13 | The requests ran ahead, so J is construct-late, counted once, and cannot defeat |

Exact evidence for M01 is `[{"attrs":{"agentId":"a1","requestId":"q1","ts":"2026-01-01T10:00:00.000Z"},"step":"req","stream":"Requests"}]`. For other rows use their request attributes and times. Do not invent evidence for a missing event.

### T · Timed approval regression

Run the plan's old timed “01's shape” cases against T with `approvedAction: 'send'` on every defeating approval (including A2, A3, A8, B2, B4, C1, C4, H2, H4, K1, V1 and V7). Keep the wrong-action control T04. T is **only** the retrospective test. The following R and E labels denote the first and subsequent actual reads and sends. T has no eventId field. Use the same capture names and the two streams from part 3. Compare the full evidence. No H appears in the positive chain (Answers Q1, Semantics:124–144).

| ID | Rule | Arrivals | Output | Why or control |
|---|---|---|---|---|
| T01 | T | R0 E3 | r1,e1@5 | Full watch, later than K01 |
| T02 | T | R0 H1 E3 | none | Send approval before send, compare T01 |
| T03 | T | R0 E3 H4 | none | Later approval still inside this timed policy, compare T04 |
| T04 | T | R0 E3 H4:other | r1,e1@5 | Wrong approved action |
| T05 | T | R0 E3 H5 | none | Inclusive deadline, compare T06 |
| T06 | T | R0 E3 H5+1ms | r1,e1@5 | Outside the watch |
| T07 | T | R0 E3 H2 | none | Earlier grant delivered late but admitted, compare T01 |
| T08 | T | R0:s2 R1 H2:s2 E3:s2 E4 | r2,e2@6 | V1, a session filter or input-routing fault changes the result |
| T09 | T | R0 R1:s2 E3 E4:s2 | r1,e1@5 | C2, overlapping starts, no rate limit to hide a skip bug |
| T10 | T | R0 E3 R4:s2 E6:s2 | r1,e1@5 r2,e2@9 | C3, second start past last capture survives |
| T11 | T | R0 U1 H2:other | none | No send, compare T12 |
| T12 | T | R0 U1 E3 H4:a2 | r1,e1@5 | Other read ignored, other agent cannot defeat |
| T13 | T | R0 E3 H4:s2 | r1,e1@5 | Other session cannot defeat |
| T14 | T | R0 E3 X7 H5 | none | At the watermark H remains admissible, compare T15 |
| T15 | T | R0 E3 X7+1ms H5 | r1,e1@5 | Exactly one construct-late H, zero stream-late. The virtual floor has passed 5 |
| T16 | T | R0 H9:other E3 | none | The approvals ran ahead, so the send itself is construct-late, counted once, zero stream-late |
| T17 | T | R0 E3 H9:other | r1,e1@5 | Control for T16, the send arrives first |

Run T10 again with ten-minute suppression. Expect one result at 5 and one suppressed at 9. Compare C2, C3, V1, V7 and V8 in the plan check:254,266. Keep the one-step L1 suppression case separately.

### Live simulation, finite input and stop

L1, L6 and L10 run on the kill switch and belong to S4.1b, L2 to L4 to S4.1c. The other live quiet-key and drain proofs belong to S4.2 with L5, L7 and L8 (`docs/sprints/sprint-plan.md:128,151–152`); L6 comes early because a live kill switch can be stopped from S4.1b on. L9 is validation, in S4.1a. L10 repeats the direct tick check with a different bound. Use `TestPatternProgress` in `internal/playback/semantics_patterns_test.go` with direct driver controls. Start at the time origin. In live mode set arrival equal to event time. No events or ticks beyond those explicitly listed. The direct tests inspect outputs **before** any finalization. Use independent runs for alternative endings. Tick and stop records are part of a live recording (main `docs/sprints/decisions.md:429–440`). Fixtures at infinity have a different contract. Never sleep on real time.

| ID | Rule and actions | Expected |
|---|---|---|
| L1 | K, R0 E3. Tick 4, 5, then 5+1ms | No result at 4 or 5, then one stamped 3. Idle is eligible at 4 but the floor at 5 is exactly 3 |
| L2 | M, Q0 only. Tick 3, 5, 7, 7+1ms | No result through 7. Then one escalation stamped 5, no acknowledgment traffic |
| L3 | T, R0 E3. Tick 4, 7, 7+1ms | No result through 7. Then one stamped 5. This is 240001 ms after E |
| L4 | M, Q0 only, fixture end | Infinity releases Q and completes it at 5 |
| L5 | M, Q0 only, immediate live Stop | Drain just past 0 releases Q. No alert. One unfired completion excluding TTL |
| L6 | K, R0 E3, immediate live Stop | Drain past 3 releases both, so one stamped 3 and zero unfired body timers |
| L7 | T, R0 E3, immediate live Stop | No output. One waiting completion at 5. No fabricated deadline |
| L8 | M, Q0 and J5, live Stop | Drain past 5 processes J first. No output and zero unfired body timers |
| L11 | M, Q0, then an event of the same stream dated 21 that arrives at 1, live Stop at 2 | The drain passes the largest admitted date, 21, so the deadline of 5 fires: the alert goes out at `Stop`, as [ADR-0012](../architecture/adr/ADR-0012-streamnode-and-app-lifecycle.md) says. In S4.1c, with the first absence |
| L9 | K, omit idle declaration, then repeat with M omitting it from only the acknowledgment stream | Deploy refusal E-IDLE-001 on the deficient declaration in each. The first is a new requirement. Restore it as positive control |
| L10 | K gateway profile, R0 E3. Tick 3+29999ms, 3+30000ms, 3+30001ms | No output through the second tick. One alert stamped 3 at the third |

For L10 idle starts at 30 seconds. The floor then equals the send timestamp and only the final tick passes it. For the comparison profile, with these synchronized arrivals each idle contribution at tick t is t minus two minutes. An unseen stream starts at deployment. Release only when the minimum passes the instant. On Stop, `internal/clock/clock.go:171–185` raises each stream's contribution to at least one millisecond past the largest timestamp admitted by any input of this isolated app. No earlier tick advanced these cases further. The stop report counts physical body timers. TTL never contributes. See `internal/clock/clock.go:97–128,153–185`, `internal/clock/rule.go:138–175`, `internal/partition/partition.go:497–508`, `apphandle.go:29,66` and Answers Q3. Live multi-shard repetition belongs in part 5. L9 is a validator test, separate from the matcher.

### Note

The producer policy of part 3 determines K04 to K08. The timing and identity cases do not depend on it.

## Part 5. Tests

*Proposed acceptance tests. Derive the assertions below first; then check an independent implementation. A reference result alone never updates an expected value.*

### 1. A winner ends once for the whole key

Add `TestPatternRestartAndOutput` to `internal/playback/pattern_cases_test.go` through the driver using part 4’s shared registry. Store the failing projection rules as inline test strings in the test files. Keep them out of the published corpus. Also run the state assertions below before purge in `internal/plan/pattern_internal_test.go`. Times in minutes from part 4's origin. A and B are disjoint action kinds **on one stream** in the listed sequence. Subscripts distinguish events. H is a separate stream. Use one key, 15 min TTL, no H arrivals, no suppression unless stated, 2 min delay and 1 min idle on each input. Whole-match bound 5 min. Delayed means `A -> B and not H for 5 min`. Advance strictly past the last expected instant. Assert ordered evidence, counters and **no further output** through fixture end. Rationale in S:61,110–144,180–188, Q:2448–2453 and P:254–263.

| ID | Input and rule | Required observation and reason | Change that must fail |
|---|---|---|---|
| F8 | Delayed `once`, A₁ 0 B₁ 1 A₂ 2 B₂ 3 | Before 5 both pairs wait. First succeeds at 5. A₂ is after B₁ so ordinary skip alone leaves it. Require only (A₁,B₁) at 5, no match or body timer left | Permit concurrent starts but only set done on success |
| F9 | F8 in that same sequence, all at 0 | Two completions due at 5, already detached as a group. Only the first pair emits at 5. Repeat as `every` and require **both** pairs at 5 in order, since A₂ follows B₁ | Trust stale refs after cancellation, or exit the entire group after any success |
| F10 | `once A`, no absence, A₁ 1 A₂ 2 | The start already has all captures. Emit A₁ at 1, then remain done. `every` emits both | Enqueue a discard for every start |
| F11 | F8 with projection `10 / a.n`, n = 0 then 2 | At 5 count one failed output and lose only pair 1. Done stays false. Pair 2 emits value 5 at 7 and spends once | Apply skip or mark done on failure. Also assert zero suppression and unset rate anchor on the failure with a rate limit enabled |
| F12 | Delayed `once`, A₁ 0 A₂ 4 B 6 | A₁ expires at 5. A₂ was allowed to start and takes B, giving (A₂,B) at 9 | Prohibit concurrent starts |
| R1 | `every A -> B`, no absence, suppress for 10 min. A 0 B 1 A 8 B 9 B 12 | Emit at 1. Completion at 9 increments suppressed once and consumes A 8. B 12 finds nothing. Anchor remains 1 | Leave the suppressed pair open, change the anchor or skip projection |
| R2 | `every A -> B`, A₁(n=0) 0 A₂(n=2) 1 B 2, divide as F11 | One failure then (A₂,B) at 2 with value 5. B is still available in the same callback | Stop after the first attempt |
| R3 | R2 delayed, both starts at 0, B 2 | Both due at 5. First output fails. Second emits at 5 with A₂ and B. Repeat R2 and R3 under `once` | Remove the whole group on failure or mutate the list while advancing its index |
| R4 | `once A -> A`, no absence. A₁(n=0) 0 A₂(n=2) 1 A₃ 2, divide by first capture's n | A₂ completes a failed output and then starts the winner. One failure, (A₂,A₃) at 2 | Treat all attempts as consuming the event |
| R5 | `every A and not H for 5 min`. A₁ A₂ at 0, no H | The first last-capture order is A₁, so A₂ survives. Two results at 5, one per start. Under `once` only A₁ | Compare only timestamps, or stop walking fires on the first success |
| R6 | R1 through B 9, n = 0 at 8, divide as F11 | Second projection fails **inside** the interval. One failed output, zero suppressed, anchor 1 | Suppress before projection |
| R7 | `every A -> B[x == a.x]`, no absence, suppress for 10 min. A(x1) 0 B(x1) 1 A(x1) 8 A(x2) 9 B(x1) 10 B(x2) 12 | Emit at 1. The pair of A(x1) 8 completes at 10, inside the interval: suppressed once. Its skip drops A(x2) 9: one skipped, since a match that completes is not one. B(x2) 12 finds nothing. The rate limit's mark stays at 1 | Skip only after an emitted output: a second alert at 12 |
| R8 | `every A and not N for 8 min within 5 min`. A 0, and again with N 6 | Emit at 8, no discard at 5. With N: none | Schedule a discard for a one-step match |
| R9 | `every A -> B and not N[10 / n == 1] for 5 min`, `n` a required integer. A 0 B 1 N(n=0) 2 | Emit at 5; one failed condition, one affected event, no failed output | Treat the error as a defeat |

Pin the ID set plus subvariants together with part 4 and the plan rows in one registry. F2 and F3 in P:257 now require (A₂,B), per Q:2450. Retain the purge controls F5–7, G1 and N1–2. Add F8, F9, F10, F12, R5 to the independent checks in `docs/language/checks/`. The reference engine's start gate and ordinary skip plus done (`executor.py:379–394,493–500`) need separate tests. A gate change alone permits F8's second alert. Model failed projections with a controlled Go `Out` and a real failing expression in plan. The Python pattern matcher has no output evaluation callback. Include both the single-key and cross-key F10 controls below. Keep the generated comparison floors and independent wrong-matcher checks of P:270,279–292. Record any reference disagreement before regenerating fixtures.

### 2. State, callbacks and recovery

Use `internal/pattern/program_test.go` for the program alone with a real clock instance, conditions written by hand as `expr.Expr` values with no table, and an `Out` that records a deep copy before returning. The package may import neither `model` nor `table`, in its tests as in its code (`tools/importcheck/rules.json`), so a case that needs a compiled condition runs in plan or in the registry. Use `internal/plan/pattern_internal_test.go` for the integrated rule with partition, and `internal/plan/pattern_build_test.go` for `TestPatternBuild`. In `TestPatternTimerAgreement` call `partition.Rule.CheckTimers` after **each completed external operation**, and in the package's own tests a check of I1 to I5 over the whole state after every call (a function of the test files, not of the program). Never halfway through a callback where the clock has detached a group (`internal/clock/rule.go:181–209`). Assert the test observed both kinds. Production plan may use partition's timer alias. Only its tests may import clock (P:283, `tools/importcheck/rules.json`).

| Test | Assertions, including what makes them fail |
|---|---|
| `TestPatternLiveOrder` (I1, I3) | Force equal timestamps, distinct sequences and streams, selective defeats, reuse and new starts. Check strictly increasing anchor order by `event.Compare` and strictly increasing spawn from 1 with gaps after removal. Verify equal-due callback refs follow spawn. A physical slot as ref fails on reuse. Inspect `Walk` twice for stable order and no released entries |
| `TestPatternDerivedTimers` (I2) | Independently derive one timer per live partial. Collecting uses first + within, waiting uses first + longest absence, ref = spawn. Immediate success, failure, defeat, skip and purge leave no orphan. E.g. A0 B4 with absence 3 and within 5 emits at 4 on B, no discard at 5. At B3 a following H3 still defeats. A0 B4 with absence 8 waits beyond 5. Include J1–3, V5–6 and an unrelated event while waiting. Plant one missed cancel. Direct arithmetic tests near MaxInt64 must saturate without wrap, outside the wire timestamp tests |
| `TestPatternOnceState` (I4) | After F8–F10 and F11's success, done, empty live list, zero body timers. TTL can still be present. After purge a new instance may match. F11 midway proves failures do not spend once. A stale claim after reset fails |
| `TestPatternCaptureLifetime` (I5) | Pass an input with a non-nil marker snapshot, also observed by a sibling rule. Stored copy has nil Tables. Original retains the marker. Retain emitted evidence, reuse the body and verify the old bytes and values. Inspect released caps, unused slice tails, projection buffers and row references on every exit including panic. Plant an uncleared pointer or return borrowed bytes |
| `TestPatternFailureIsolation` | Two failing B predicates and one good for the same input using different a.n values. Good match still wins. Two failed evaluations, one affected event, zero failed outputs. Repeat with an absence predicate that errors on one start and defeats the other. First survives to fire unless a later valid defeat arrives. Include failing start, null condition, no filter, X2–4 and V15. Treating an error as a defeat or abandoning the input fails (Q:2448) |
| `TestPatternNumbers` (part 2 §9) | The peak with room for one match: A₂ completes A₁'s match, the output fails, and A₂ starts the next one: the peak stays 1. A one-step match that goes out at once counts. Skipped: R7 gives 1; a defeated, expired or failed match gives 0. The lag: none after the first input alone while a second is unseen; negative after a drain past an event dated ahead, and never before one; two shards read against one stamp. The source's age: grows on ticks in silence, falls to 0 on a late and on a refused input, and none differs from 0 |
| `TestExpectFailedOutput` (`internal/playback`) | An empty list with an empty result after a failed output fails, as do a failure followed by a match that fits the list and a failure at a timer. A suppressed output alone, a failed condition alone, and a clean block after a failing one pass. Beside a mismatch and beside a panic the number is named too |
| `TestPatternPanicReset` | Inject a panic in a condition, then separately in an output on a detached group. Count one panic, clear that key including timers and scratch, keep another key on the shard intact. A new match on the first key uses fresh values. Also verify an invalid inclusive timer kind reaches recovery in a controlled harness. Resetting the whole shard or just the current partial fails (`internal/partition/partition.go:374–390`) |

Use per-rule deltas through the body and both runtime paths. Preserve a distinction between condition evaluations, affected events, failed projections, suppression and panic (decision 8 of 2026-12-28 gives failed outputs a public number of their own; `internal/plan/plan.go:66–73`, `internal/runtime/stats.go:71`, `internal/runtime/sync.go:148`, `stats.go:17,48`). An event with one failed predicate can still produce output. Update diagnostic text that describes every such event as dropped (`internal/playback/verdict.go:185–186`).

### 3. Order, snapshot and shard tests

1. `TestPatternKeyOrder` in `internal/playback/semantics_patterns_test.go`. One stream, keys X then Y start at 0 with sequence numbers 1 and 2, so X is born first. At 1 their final steps arrive in order Y then X, sequences 3 and 4. Immediate rule must emit Y then X at 1. Repeat with absence 5 and no defeat. Timers at 5 must emit X then Y by birth. Assert **exact** single-shard order. Swapping birth and event order or sorting outputs by key hides a defect (`internal/clock/rule.go:129–155`, P:240). Keep V9, V10, W1 for within-key ties.

   **F10 order control.** One stream, filtered one-step `every A` without absence. B(X) at 0 births X without starting a match. A(Y) then A(X) at 1 must emit Y then X immediately in sequence order. A timer implementation would emit X then Y. On main the Python matcher returns X then Y on this log even though it passes the single-key F10. It also returns no output for F12, where concurrent starts require one at 9. These are reference discrepancies to fix before generating comparison fixtures (`docs/language/checks/executor.py:394–430,493–500,513–519`). F8 and F9 passing alone cannot demonstrate that a second start was open. Inspect pre-deadline state too.
2. `TestPatternSnapshotAtCompletion` in the same file. Give table keys read, send, projection distinct marker values via membership. Admit A0 when read is present. Before B1 remove read, add send and remove projection. B's filter requires send. After B arrives but **before either event is released**, remove send and add projection. Advance with a recorded tick. A and B qualify on their own snapshots. An immediate projection of membership for projection yields false. The delayed variant (deadline 5) yields true when the walk is advanced past 5 by a tick carrying that version. Change the table again after firing and recheck the old output. Repeat with progress from another key routed to another shard, with synchronized inputs or just one declared stream. Reading the start, last capture or newest table indiscriminately fails (`docs/sprints/decisions.md:404,440`). Assert a negative control for each filter by omitting its marker at intake.
3. `TestPatternBodyIsolation` in `internal/plan/pattern_internal_test.go`. Build once, call `NewBody` twice. Use the same rule and partition value, distinct event IDs, strings, invisible flags, table markers and output buffers. Interleave starts before either completes. Overlap callbacks using channels and a bounded test barrier in instrumentation, never sleeps. Assert distinct mutable expression scratch and backing arrays, complete original marker bytes at each sink and no residual pointers after return. Keep the first result through a second match. Run under `-race`. Sharing a compiled predicate, projection scratch or an output slice must fail even with separate program pointers (`internal/plan/plan.go:63,213–220,262–267`).
4. Extend `TestLiveEqualsReplay` (`internal/playback/equivalence_test.go:331–361`) with K, M and T. Check live 1 and 4 shards against replay of the **recorded** intake order, table changes and ticks. K comes with S4.1b, M and T with S4.1c. Drive progress past all asserted instants and take observations before any shutdown drain. In S4.2 repeat with a recorded Stop and assert its pending count and outputs. Compare outputs in order within a key, stamps, evidence bytes, errors, suppression and late counts. Do not impose a global live order. Include quiet input and a matching acknowledgment exactly at 5, one surviving timeout, T08, T15 with explicit equivalent progress in live mode, L1–3, L10, a purge and activity on both sides of a shard boundary. Assert coverage of each outcome and at least two active shards in the four-shard run. Plant missing tick propagation, one ignored input and shared scratch separately. Run L6, a real live `Stop` on K, in S4.1b; L5, L7 and L8 belong to the S4.2 Stop variant. In S4.1b also run a rule over two inputs without an absence on 1 and 4 shards (the plan's Z1, Z3, X4 and Z5). A playback log's virtual time is not a live tick, so the live run records ticks that move the clocks as far. Infinite fixtures stay a separate mode (part 4, P:285, `docs/sprints/decisions.md:429–440`).

### 4. Writer, compilation and deployment

| Path and proposed test | What to prove and how it goes red |
|---|---|
| `internal/event/encode_test.go`, `TestCaptureEncoding` and playback golden tests | Byte equality of existing event and recording output before and after the move. Add literal expected capture entries including step between optional batch and stream, null, an arrival-time stream, quotes, controls, non-ASCII text, invisible characters, nested object and more than 64 attributes. Check recorded input skips the engine-owned flag and evidence retains declared attributes. Wrong sort, escaping, normalization or reused backing storage fails (`internal/playback/encode.go:31–81,152–230`, Q:2452) |
| `internal/playback/pattern_cases_test.go`, `TestPatternEvidenceBounds` | Build legal individual inputs that just fit the nesting limit and separately two inputs of about 9 MiB each. The size cases run in the CI full tier. The lighter depth check stays local. Also test just below, at and just beyond the **actual serialized** input envelope limits, also respecting the live payload ceiling of MaxLogLine minus 256 minus the stream name length (`internal/runtime/boundary.go:88–117`). Verify intake, recording, playback, chain construction, emitted value and each intended consumer separately. Count the chain list, entry and attrs levels, and any outer object that embeds them. If a consumer quotes the value, account for escaping there. Assert full bytes and an independently parsed structure within bounds. Reject malformed inputs through the existing error path. No truncation, partial emission or silent loss outside a supported output bound. A shallow-only fixture misses the failure (`internal/event/decode.go:12–19`, P:245–246) |
| `internal/validate/pattern_test.go`, `TestPatternScopeAndIdle` | E-PAT-007 on a later step, including from an absence, with name, source location and table hint. Allow a step's self and earlier steps and an absence's own attributes and first capture. E-PAT-008 for reversed and repeated chain args. Keep ordered valid arguments. Test bare and qualified `text_invisibles` with only b flagged, only a flagged and only the absence input flagged. Refuse bare use in pattern select. Include an absence between two positives in the slot layout. Plant slot zero everywhere (`internal/expr/expr.go:155–164,293–317`, P:267, Q:2446) |
| Same test, plus `internal/validate/testdata/e-idle-001-pattern-no-absence.cep` and corpus controls | L9 on a one-step positive, a sequence, an absence and a multi-stream pattern. One diagnostic per deficient declaration even when shared. Keep multi-stream and window wording, no duplicate for invalid explicit idle. Plain on-arrival control still valid. Missing idle on an unseen input must fail. Resetting the old absence-only check must turn this red (`internal/validate/graph.go:259–298`, owner answers Q3) |
| `internal/plan/pattern_build_test.go`, `TestPatternBuild` and `internal/pattern/program_test.go`, `TestCheck` | Refuse the unsupported logical group at Build. Exercise each invalid configuration in part 2 including missing positives, invalid bounds, slot collisions and holes. A valid mixed sequence builds two private bodies. Use two schemas with key columns at different indexes and repeated use of a stream. Verify declaration order, distinct routing once per stream, correct key and null key error. Deferring failure to first traffic or using the first schema everywhere fails (`internal/plan/plan.go:56–63,194–228`) |

### 5. Reuse and placement

- Every correctness check comes with the code it protects: the writer's rows of section 4 and the idle rule in S4.1a; whatever needs no absence in sections 1 to 4 in S4.1b; whatever holds an absence or a completion by timer in S4.1c. S4.1d covers reuse below and part 6's measurements. The plan's §6 lists the rows and §7.1 the lines by sprint. **The state tests of section 2 by sprint.** S4.1b: start order and numbers, one `Discard` per open match also after a middle capture, the release of one match after a failed output, `done` and an empty list at F10, captures cleared on every way out, a failed condition whose match lives on and takes a later event (X5), a panic in a condition and in an output. S4.1c: defeat, waiting, a group the clock has already detached, F8, F9 and F11. S4.1d: memory used again, its order numbers and its cleared fields. S4.2 covers the live quiet-key proof and Stop variant of 3.4 (`docs/sprints/sprint-plan.md:128,151–152`). Keep the plan's existing rows except where explicit decisions supersede old expectations. Use one shared ID set and pin for driver cases. Keep the independent semantics harness count separate. Require a red test or a recorded deliberately broken variant for each assertion. Review generated fixtures independently. Use short local tests and CI for long tiers.
- **The work is counted by plain tests** ([owner](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 7), at n = 100 matches of one key, from counters that exist in the test build only. S4.1b: one event visits at most 2·n matches in E1 and E2 together, and a call compacts the list at most once, whatever it releases. S4.1c: a timer group is walked once, not once per fire. A time limit would depend on the machine; a count does not. Plant for each: the loop done per released match, per fire.
- S4.1d adds `TestPatternWarmReuse` in pattern and plan using `testing.AllocsPerRun`. Warm the **same key** to a declared peak. Cycle spawn then discard, defeat, failed output, successful completion and skip. Separate inevitable output bytes and first key birth. Check zero additional spawn allocations inside the stated reuse envelope. At the pool cap and cap + 1, always check correctness. Measure new allocations separately. Require double release to panic.
- In `internal/clock/rule_test.go` add `TestTimerReuseGroup`. Force equal-time refs 1 and 2, cancel a third, schedule a fresh ref during callback, purge and reuse on another key. Assert exact due, kind and refs for completions and discards, empty old map, no retained key pointer and no duplicate dispatch. Losing fields by clearing a timer before copying the callback record must fail (`internal/clock/rule.go:194–209,290–302,349–380`). The cap and steady-state population must be reported beside allocation results.
- Each sprint is re-estimated before its entry. If one exceeds 13 points, independent work moves with its tests as a unit, with the owner's consent (Answers Q4, Q5).

### Decided: evidence is kept whole

The engine keeps every original value for legal inputs; each sink states what it accepts; where the evidence text cannot be produced, the output fails visibly and is counted (Answer D4). A stated output bound checked when the output is made was the alternative; it can lose an alert although every input was legal. The 16 MiB limit of a recorded line governs **input recording**; it is not a limit on alert values.

## Part 6. Capacity

*Decision 4 of 2026-12-28 is "measure, then decide": the owner chooses the behaviour at a limit with the numbers, before v0.1.0. This part says what is measured and how. It decides nothing about the limit.*

### 1. Why the cost grows

Every event of a key is tried against every match in progress of that key (part 1 E1, E2). With `every`, n starts in a row make about n²/2 pairs of (new event, open match): about five billion at 100,000. E1 and E2 are separate passes over the open matches, so a pair can be visited twice. A visit is at least a stream-id comparison, and a condition evaluation when the stream fits. The Plan's figure of 27 ns is the cost of one filtered-out event in a plain rule today (Plan §7.3); it is not a measurement of patterns.

A shard handles its keys one after another, so time spent on one key delays the others on that shard. The clock's two heaps (events, timers) are per rule and shard, not per key (`internal/clock/rule.go:63-74`).

*(Annotated 2026-12-30: the delay does not stay on that shard. Once the shard's mailbox is full (1,024 messages by default), the router waits to put the next message into it and takes no other input meanwhile (`sendHead`, `internal/runtime/router.go`), so, once the intake queue is full as well, every sender of the runtime waits, whatever its key, shard or app. Measured on 8 shards and a stream with `bounded 5 sec`: 45,000 reads of one agent, sent at once, held up every sender for about 20 s, and alerts of other agents were lost, since their events were counted as late by then.)*

### 2. The rule shapes, and how the population is built

The stream has `kind`, `k`, `s` (a session, used by S-T) and the partition attribute. A start is `kind == 'start'`; a finish is `kind == 'finish'`. So an event that starts a match can never complete another one.

| Id | Rule | Why |
|---|---|---|
| S-seq | `every a = A[kind == 'start'] -> b = A[kind == 'finish' and k == a.k] within 5 min`, one input | the new kill switch's shape |
| S-abs | `every a = A[kind == 'start'] and not N[k == a.k] for 5 min within 5 min`, two inputs | the overdue example's shape: an N event is tried against every waiting match |
| S-3 | three steps, as example 08; the second captures are fed as a separate pass | a longer cursor; three captured events per match |
| S-T | `every a = A[kind == 'start'] -> b = A[kind == 'finish' and s == a.s] and not N[s == a.s] for 5 min within 5 min` | the retained timed rule: one finish moves every start of a session from collecting to waiting (n cancels and n new timers at once), and one N then defeats them all |

**Building n open matches.** Feed n start events of one key, with distinct `k` (S-seq, S-3) or one common `k` or `s` (S-abs and S-T, so that one event can defeat or advance all), at distinct millisecond stamps inside 100 seconds, or at one shared stamp for the group tests. Then move the clock to just past the last start and before the first limit: a clock equal to the last start leaves that event unreleased. The TTL is far beyond the run. **Before the timed part, assert: n matches open, n timers besides the TTL, no output.** A destructive measurement rebuilds its population for every sample.

### 3. The measurements

Population n ∈ {1, 10, 100, 1,000, 10,000, 100,000} for **one** key, unless said otherwise. Every row reports time, allocation count and bytes, and the **operation counts** named in its last column, read from counters in the test build. Time alone cannot show that a list was compacted once.

| # | Measurement | Shape | How | Reported, and what must hold |
|---|---|---|---|---|
| C1 | **Build-up** | all | the n starts of §2 | total time; time of the n-th start; visits per event in E1 and E2 together (must be ≤ 2·open; the start test of E4 and the timers are counted apart) |
| C2 | **One more event, nothing matches** | S-seq | with n open, one `kind == 'other'` event: it can neither start nor finish | time; visits |
| C3 | **One more event, one match takes it** | S-seq | with n open and distinct `k`, one finish for k₁, the oldest; the skip then releases every match started before it | time; matches released; one compaction |
| C4 | **A mass defeat** | S-abs, S-T | with n waiting and one common `k` (S-abs) or one common `s` (S-T), one N event | time; n timer cancellations (each may sift the heap, so n·log n is expected); visits linear; one compaction |
| C5 | **A mass expiry** | S-seq | n collecting matches reach their limit (a) at n distinct instants: the **total** over all n; (b) at one instant, as one group | time; for this all-collecting population the visits are linear in total: a discard moves the list's head and does not shift the survivors (part 1 §6). A mix of collecting and waiting matches is not covered by that claim |
| C5b | **A group of n completions** | S-abs with one step and n starts at one instant (part 5 R5) | (a) every output accepted; (b) every output fails | time; n outputs or n failed outputs; one pass over the group. Says whether the time includes writing the evidence |
| C5c | **Collecting to waiting, all at once** | S-T | n starts of one session, then one finish | time; n cancellations and n new timers |
| C6 | **Memory held** *(also as a column of bytes in C1 to C5c)* | S-seq, and S-3 with a wide event (50 attributes) | live bytes and live objects after a forced collection, at four points: an initialised runtime with no work (the baseline); n open; all released; after the key is purged. Repeated for five cycles | bytes per open match **and per key at each population**; after purge **no key, captured event or table copy is still reachable** (asserted by weak references or finalizers in the test). A warm plateau across cycles (the timer list, the heaps' backing arrays) is expected and reported; growth from cycle to cycle is a leak. A return to the cold baseline is not required |
| C7 | **The neighbour's delay** | S-seq | key X holds n matches, kept stable with non-matching events; key Y sends one event that can be handled at once (event time moves on). Measured separately: entering the intake to being queued for the shard; queued to the body; end to end. Median and the 99th percentile, with a quiet control. Then on 4 shards with X and Y on different shards (the shard ids are checked). Also **past saturation**: X's events arrive faster than its shard can try them, until the shard's queue is full | whether Y's delay grows with n on the same shard (expected) and on another shard (the hypothesis is "no"; a full queue in front of a shared router may still delay Y, and the measurement says so) |
| C8 | **A stalled clock** | S-abs | The delays, `idle after`, the tick's cadence and the first gap between the inputs are written beside the result. (a) The busy stream keeps sending events with one equal timestamp, closer together than its `idle after`. Since 2026-12-30 it counts as quiet all the same, so the hold is bounded; the run shows the bound. (b) Its timestamps creep forward by one millisecond per event: it is never quiet. Once with a silent second input that **declares** `idle after` and then moves on ticks: the clock falls behind without a bound, but few events wait, since the creeping stream keeps back only its last delay's worth. Once with a second input that sends at wall speed: now the events that wait grow without a bound as well. A run with the silent input alone would hide that | events held in the rule's release buffer and per key, and how far the clock is behind, at two moments before the clock moves and once after it catches up; the buffered events have not reached the body. In (b) the busy input must itself move on or stop to let the clock catch up; "how far the clock is behind" (part 2 §9) shows it to the operator. A limit on matches does not bound this |
| C9 | **Many keys, few matches** | S-seq | 100,000 keys with one open match each | time per event; bytes per key; total timers (the heap is per rule and shard). The control: cost follows matches per key, not keys |

### 4. How they are run

- **A real clock everywhere.** `Program.OnEvent` takes a `*clock.Instance`; nothing else can be passed. The benchmarks in `internal/plan` run a compiled rule, since a condition written by hand would not measure a condition; they make a `clock.NewRuleClock` and an instance (`internal/clock/rule.go:76`, `:114`) and move it by hand. Two numbers are kept apart: the body alone (the call into the program), and the clock plus the callback.
- Two levels: `internal/plan` for C1 to C5c; `internal/runtime`, a real shard, for C6 to C9.
- Every run checks its end state (population, outputs, operation counts) as well as its time. A fast wrong run is a failure.
- The pinned toolchain; mains power; each number the median of 10 runs. The long runs (n = 100,000, C6's cycles, C7's percentiles) run in CI, not on the Mac. Short forms (n ≤ 1,000) run locally.
- None is a gate. The allocation pins are separate tests (Plan §7.1, line 4). A finding, not a red build: C1 worse than quadratic; C2 to C5c worse than n·log n; C6 growing from cycle to cycle; anything still reachable after purge is a **defect**, not a finding.
- The numbers go into the sprint record as one table, with the machine and the commit. Payloads are synthetic.

### 5. What the owner then chooses

The record lists the options with the measured numbers beside them. Four conditions hold for any option: nothing is dropped or refused silently; no alert is made up; a full key must not block the events or ticks that would relieve it; and **reaching the limit is itself an alert**, since an agent that knows the limit could fill it with harmless reads and then act unseen.

| Option | At the limit | Bounds the matches of a key | Bounds the release buffer (C8) | Protects other keys on the shard | Cost |
|---|---|---|---|---|---|
| A capacity fault per key | one capacity event of the engine's own for that key (which key, how many open matches); open matches stay; no new start for that key until below a lower mark; refused starts counted | yes | no | partly: the key's own events are still tried against its open matches | a new output and two numbers per rule; coverage is lost for that key, and said so |
| A bound before the engine | the application limits events per key and the number of active keys, with a stated rate and burst, and a stated bound on how far any input may lag behind or run ahead of the others (progress of each input alone is not enough: C8 b); the size of an event too, if memory is promised. The engine publishes the load it was measured at, the most open matches since the start and the events waiting. What this bound turns away the engine never sees, so the application itself must count it and raise the alert | only if enforced and watched | only with the bound between the inputs and the bound on active keys | only if enforced | nothing in the engine |
| Both | the bound is the normal protection and the fault is the backstop | yes | with the assumption | partly | both costs |

The most open matches is a peak and never falls; a limit acts on the matches open now, which is another number. A limit on matches alone leaves the release buffer unbounded; the record must say which of the three things (matches, buffered events, the neighbours' delay) each number protects. This is a question for the owner in S4.1d, asked with the numbers.

### 6. Settled points

1. The combined shape S-T is added.
2. C7 measures the intake queue and the shard separately, and end to end.
3. C8 uses a busy stream with equal, then with creeping timestamps, and a silent second input that declares `idle after`, and for the creeping stream also one that sends at wall speed; a stream without it cannot be deployed once E-IDLE-001 is extended.
