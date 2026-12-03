# Naming

*The rule for every name in the engine and the gate: Go and Python identifiers, files, modules and packages. Decided by the owner ([S1.1c-12's plan check](../sprints/decisions.md#owner-decisions-2026-11-29--s11c-12s-plan-check), decision 2; the guide approved at [S1.1c-12's G1](../sprints/decisions.md#owner-decisions-2026-11-29--s11c-12s-design-g1), decision 2). Test names follow the same rules and S1.1c-13's naming row.*

The owner's rule, which every line below serves: **"naming best practices based on the intent of the logic, where it's being used, use case, layer etc. don't put dump names period!"**

## The rules

Each rule has a name from this tree that breaks it and the name that keeps it. Where rules meet, rule 1 judges the result: a name that reads right at its call site, in its layer's words, is the goal the other rules serve.

1. **A name says what the thing is for, read where it is used.** Judge a name at its call site, not at its declaration.
   - Predicates read as yes/no questions: `Is…`, `Has…`, `Can…`. ✗ `if !event.ExactObject(text)` (a noun; it hides the question) → ✓ `if !event.IsRecordableObject(text)`. ✗ `e.Invisibles = text.IngestFlags(e.Values)` (one bool, named like a list) → ✓ `text.HasInvisibles(e.Values)`.
   - Functions that act are verb phrases; types and values are nouns; a constructor is `New<Type>`.
2. **One word, one meaning, per package — and across the public API as one, because the embedder reads every public package as one vocabulary; one meaning, one word.** ✗ `Table.Snapshot` returns one table's version while the type `Snapshot` holds every table's view → two words. ✗ `Pos` for "position" and, in `PosElem`, for "positive". ✗ `isClosed`, `Closed` and `stopping` for one state. The engine's terms come from [ARCHITECTURE §9](../architecture/ARCHITECTURE.md#9-glossary-for-agent-briefs). A new engine term (a word for a concept of the engine's semantics: time, state, matching, delivery, replay) joins the glossary before it is used: the rename table marks each one, and the glossary entry lands before the first commit that uses it.
3. **Each layer speaks its own vocabulary.** The public API speaks the embedder's language, the engine the glossary's, the gate's code rows, tiers, law and proofs. ✗ `StopReport.DrainedPending` (engine jargon in the public API) → ✓ `UnfiredTimers`, what the caller sees.
4. **No vague word stands alone.** `info`, `data`, `item`, `value`, `out`, `mk`, `handle`, `check`, `do`, `run`, `util`, `helper`, `manager`, `stuff` say nothing by themselves; one may appear only beside a word that does the saying. The qualifier read at the call site counts as that word: a Go package name, or a Python module name where the module is imported (`anchors.check` passes; `check` imported bare does not). ✗ `cep.Info` (it is the binary's build identity) · ✗ `item` in `io/inmemory` · ✗ `Error` alone in three gate tools, each meaning "cannot be judged".
5. **A name's length follows its scope.** One letter only for a loop index, a receiver or a closure of at most two lines. A package-level or exported name is a full word or phrase. ✗ `IdleClause.D`, ✗ the exported fields `Value.I`, `Value.F`.
6. **A name never records history.** No sprint, review, lane, wave or design-row id in an identifier, a file name or text a user sees. The word list is `gate/testnames.json`.
7. **A name never claims what the thing is not.** ✗ `RecordingStats.Err` holds a string, but Go reserves `Err…` for error values → ✓ `FailReason`. ✗ `Sink.Drain` returns a copy and keeps the records → ✓ `Received` (`Records` already names a count in the public API). ✗ `gate/canary/sort.py`'s `sort.sort` triages red records into pins to update and breaks → ✓ `triage.classify`.
8. **Go idiom.** The package name is the last element of its import path (✗ package `cepio` in directory `io/`) and is not repeated in its names (no stutter). Initialisms keep one case (`ID`, `URL`). A type's methods share one short receiver name. A getter has no `Get`.
9. **Python idiom.** PEP 8 cases; a leading underscore for a module-private name; no module named the same as its main function (no stutter).
10. **Numbers carry units; booleans carry their direction.** A duration or size held in a plain number names its unit (`timeout_s`, not `seconds` alone when it is not obvious which seconds). A boolean says which way is true (`removing`, not `flag`).

## What the guide does not do

- It does not change behaviour. A name that cannot get better without changing what the code does is forwarded, not forced.
- It does not rename tests: S1.1c-13 does, after the production names settle.
- Every rename is proven by the rename proof ([S1.1c-12's plan check §2](../sprints/s1-1c-12-plan-check.md#2-seams)), never by review alone.
