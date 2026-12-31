# Naming

*The rule for every name in the engine and the gate: Go and Python identifiers, files, modules and packages. Decided by the owner ([S1.1c-12's plan check](../sprints/decisions.md#owner-decisions-2026-11-29--s11c-12s-plan-check), decision 2; the guide approved at [S1.1c-12's G1](../sprints/decisions.md#owner-decisions-2026-11-29--s11c-12s-design-g1), decision 2). Test names follow the same rules, and the gate enforces two of them: rule 6 on test names and rule 12 on test file names.*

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
6. **A name never records history.** No sprint, review, lane, wave or design-row id in an identifier, a file name or text a user sees. The word list is `gate/testnames.json`, and [the gate enforces it on test code](#test-names); other names are held by review. A test file's name also carries no `fix`, `fixes`, `review`, `reviews` or numbered round; in the name of a test those are plain words.
7. **A name never claims what the thing is not.** ✗ `RecordingStats.Err` holds a string, but Go reserves `Err…` for error values → ✓ `FailReason`. ✗ `Sink.Drain` returns a copy and keeps the records → ✓ `Received` (`Records` already names a count in the public API). ✗ `gate/canary/sort.py`'s `sort.sort` triages red records into pins to update and breaks → ✓ `triage.classify`.
8. **Go idiom.** The package name is the last element of its import path (✗ package `cepio` in directory `io/`) and is not repeated in its names (no stutter). Initialisms keep one case (`ID`, `URL`). A type's methods share one short receiver name. A getter has no `Get`.
9. **Python idiom.** PEP 8 cases; a leading underscore for a module-private name; no module named the same as its main function (no stutter).
10. **Numbers carry units; booleans carry their direction.** A duration or size held in a plain number names its unit (`timeout_s`, not `seconds` alone when it is not obvious which seconds). A boolean says which way is true (`removing`, not `flag`).

## Test names

Rules 1–10 hold for tests too; these four say what a test's name must carry ([S1.1c-13's plan check](../sprints/decisions.md#owner-decisions-2026-12-04--s11c-13s-plan-check)).

11. **A test's name states the behaviour it asserts, read in its file.** Go: `Test<Subject><Behaviour>`, the subject being the production thing under test. Python: `test_<behaviour>` in a class named for the subject. A subtest's literal names its case, never a review or finding id. ✗ `TestRuleClock_D1_…` (a decision id), `TestVSCF1…` (a review id) → the behaviour each asserts.
12. **A file is named for what it tests.** Go: `<file>_test.go` beside the production file `<file>.go` it tests, or `<topic>_test.go` for a topic listed in `gate/testtopics.json`; Python: `test_<module>.py` for the module it tests, or `test_<topic>.py`. A test of a whole package may carry its directory's name: `pattern_test.go` in `internal/pattern`, `test_x.py` in `gate/x/tests`. More words may follow: `<file>_<words>_test.go`. [The gate holds it](#test-names). ✗ `breakit_s3_3_1_test.go`, `test_fix_s11c4.py`.
13. **Shared helpers live in helper files.** A Go package's helpers used by more than one test file live in `helpers_test.go` or `<topic>_helpers_test.go`; a Python test package's in `support.py` or `support_<name>.py`, named for the module or the topic whose tests it serves. A test module never imports another test module (the `testimports` row); [testing.md](testing.md#where-a-test-lives) says how it reads a support module. Helper names follow rules 1–10: no review-role prefixes (`bk…`, `qa…`, `pq…`).
14. **Ids are data, never names.** A sprint, review or decision id that a test uses as input stays in its body. ✗ `test_a_forward_past_s1_1c_7_is_red` → ✓ `test_a_forward_past_the_last_part_is_red`.

**The gate enforces rule 6 here.** The `testnames` row (T0–T4, so from the commit hook on) reads every `*_test.go`, `test_*.py`, `support.py` and `support_<name>.py` outside `testdata/`. It judges the file's own name and each name declared at its top level: Go functions, methods, types, variables and constants; Python classes and their methods, functions and module-level names. A name that matches a pattern of `gate/testnames.json` is red, with its file, its line and the pattern's id; a pattern with a `kind` judges names of that kind alone, as the review words judge a file's own name. There is no exception list: the fix is a better name. The row does not read subtest literals, names inside a function or comments, and it cannot judge whether a name is good; rules 11 and 14 are held by review there. In Python it also does not read these, which review holds too:

- a class's constants, and a class nested in a class;
- a test a class body assigns (`test_rows = support.rows_test`) instead of defining it;
- what a top-level `if`, `try`, `for` or `with` declares.

**The gate enforces rule 12 too.** `TreeNames` in `gate/bench/tests/test_testledger.py` (the `pytests-bench` row, T2–T4 and nightly) reads the name of every tracked Go test file, Python test module and `support_<name>.py` outside `testdata/`. A name starts with one of these, and any words after it are free:

- a production file of its directory (Go), or a module or sub-package of the package whose `tests/` directory holds it (Python); a test or support module of a sub-package's module names both, `test_rows_smells.py` and `support_rows_smells.py`;
- the name of the directory that holds the code it tests, as if a file or module had that name: `internal/pattern/pattern_sequence_test.go`, `gate/x/tests/test_x.py`;
- a topic of `gate/testtopics.json`, for a file whose subject is no one module; each topic carries its reason and names at least one tracked test file, and the list changes only with the count in `gate/runner/tests/test_testnames_schema.py`, the one place that pins it;
- for a proof driver in `gate/proofs/drivers/`, the id of the registry row it proves, its dashes dropped or made underscores.

Go also has the fixed names `helpers_test.go`, `helpers_internal_test.go`, `main_test.go`, `doc_test.go` and `example_test.go`. There is no exception list. The check cannot tell whether the module named is the one the file tests: that is held by review.

## What the guide does not do

- It does not change behaviour. A name that cannot get better without changing what the code does is forwarded, not forced.
- Every rename is proven by the rename proof ([S1.1c-12's plan check §2](../sprints/s1-1c-12-plan-check.md#2-seams)), never by review alone. Where the proof refuses for a limit of the tool, and not for a clash of names, putting the old names back counts instead: every file of the commit must then equal the file before it, byte for byte ([31](../sprints/decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design)).
