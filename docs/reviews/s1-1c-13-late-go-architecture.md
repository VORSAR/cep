# S1.1c-13's late Go commits — blind architecture review

*The blind architecture review of the last 60 Go commits (PR 2 at 583ebd8a, PR 3a at 8ca24644, PR 3b at 943a2d41), 2026-12-13, by a fresh reviewer. They merged in [#98](https://github.com/VORSAR/cep/pull/98), [#85](https://github.com/VORSAR/cep/pull/85), [#86](https://github.com/VORSAR/cep/pull/86) and [#87](https://github.com/VORSAR/cep/pull/87); the [review of the fixes](s1-1c-13-late-go-fixes-qa.md) followed. Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

No blockers. 5 should-fix, 4 later. Layering (ADR-0001) holds; the nightly row and the instrument edit fit the gate's shape.

## Findings

ARCH-L-1 should-fix: internal/playback/live_error_semantics_test.go:3-5 (pr2 tip; file from 1b0642bc)
  Header: "Runtime's tests may not read program text (tools/importcheck/rules.json), so the error-semantics table lives here".
  a740aeae, in the same PR, lifts that rule (runtime test_imports += parser, validate, plan), so the comment is false at the tip.
  The file imports only internal/event and internal/runtime. Its three tests (TestEachErrorClassMovesOnlyItsOwnCounters,
  TestSendPayloadRefusesAWrongTarget, TestInvisiblesFlagIsReadableOnEveryStream) never call playback or replay.
  Rules: testing.md "Where a test lives" (assertions decide the home); comments describe the code.
  Fix: now, a comment-only commit that drops the false reason. Then ask the owner whether the file moves to internal/runtime
  like the other three (the helpers it needs, buildProgram/rfc3339Millis/rtT0-equivalent, are already in runtime);
  plan-check answer 9 named three files, so this widens it.

ARCH-L-2 should-fix: internal/validate at pr3a tip, two tests of one rule in two files.
  bounds_test.go:34 TestCheckRefusesAStreamKeyedTwiceInOnePartitionClause (moved from playback, befb88f9) and
  partition_keys_test.go:35 TestCheckRefusesAStreamKeyedTwice (d19c895f). Both assert that Check reports exactly one
  E-PART-004 for `k of S, j of S`; the existing table (which wants exactly "E-PART-004") already covers the moved test's case.
  The move also opens a one-test bounds_test.go, so partition-key refusals now sit in two files.
  Rule: plan-check answer 11 ("copies within one package are merged"); naming rule 12.
  Fix: fold it into TestCheckRefusesAStreamKeyedTwice as a case (or remove it, with a plant for its app==nil check),
  delete bounds_test.go and re-anchor nets X-81. Forwarding to S1.1c-15 is acceptable.

ARCH-L-3 should-fix: internal/playback/replay_helpers_test.go:36-37 (all three tips), from ba8cf4af
  ldSec/ldMin were renamed to rtSec/rtMin inside playback, so the copies into runtime (3eb5654d) would match runtime's
  rtSec. Playback now mixes the runtime prefix with its own ld* names in one const block and one expression
  (`ldT0+20*rtMin`, driver_outputs_test.go:121; 127 uses). The same map shows the rename was not needed: it copied
  ldT0->rtT0 and ldStr->rtStr with a rename on copy.
  Rules: naming rules 2 and 7 (one prefix, one meaning per package; a name never claims what it is not).
  Fix: rename playback's rtSec/rtMin back to ldSec/ldMin (or to plain second/minute across the ld family).

ARCH-L-4 should-fix: internal/runtime/sync_allocs_test.go:12-35 (pr2 tip), from 3eb5654d
  keyedAlertProgram and keyedEvent are declared in sync_allocs_test.go and also used by sync_ratelimit_test.go:20,30.
  Rule: naming rule 13 (a helper used by more than one test file lives in helpers_test.go or <topic>_helpers_test.go).
  Fix: move both into program_helpers_test.go (or sync_helpers_test.go) as a reshape.

ARCH-L-5 should-fix: internal/parser/fragment_rules_test.go (pr3b tip), after 5b4f99c5
  The file holds no Test function. It keeps only tables and helpers for three other files: fragCases/fragCase/assertFaults
  for fragment_markdown_test.go, fragKinds for fragment_parse_test.go, and fragBindings/angleLeft for
  fragment_placeholders_test.go. Its header still says "The rule-fragment test's tables", and the fragments instrument
  (gate/law.json) still lists it as code.
  Rule: naming rules 12 and 13 (a file is named for what it tests; helpers sit beside the tests that use them).
  Fix: move each table into the one file that uses it (or its fragment_<topic>_helpers_test.go), delete the file and
  drop it from the instrument's code and paths lists.

ARCH-L-6 should-fix (forwardable): io/inmemory/helpers_test.go (pr2 tip), from 3acf41f8
  Copying the fc* facade helpers in left duplicates inside one package: testCtx (:37) is fcCeiling (:88); t0 (:35) is fcT0 (:80);
  forwardProgram (:18) and fcFwdSrc (:163) are two forwarding programs; deployForward does what fcNew+fcDeploy+fcStart do.
  Rule: plan-check answer 11 (copies within one package are merged). Plan merged its copy in 8ca24644; inmemory did not.
  Fix: merge onto one set (body changes with plants), or forward to S1.1c-15.

ARCH-L-7 later: docs/development/testing.md:5 (all tips)
  Still says the Go wait helper fcAwaitDrainRan is "in the root package's helpers_test.go". 07edc36c moved it to
  conformance/scenario/helpers_test.go.
  Rule: ground rule 22 (docs describe what is built). Fix: annotate the line.

ARCH-L-8 later: tools/importcheck/rules.json test_imports (a740aeae, 12f25f6f) and ARCHITECTURE.md:172
  (1) "internal/runtime": [..., "internal/plan"] has no effect: runtime's production imports already list internal/plan
  (rules.json imports; runtime.go/sync.go/stats.go/messages.go import it; archcheck main.go:484 ORs imports with
  test_imports). So the annotation "runtime's tests may import ... plan" suggests plan was newly allowed, which it was not.
  (2) rules.json's "note" documents every other test_imports entry with its owner citation, but not these two.
  Layering: both new edges point down the DAG (runtime->parser/validate, plan->clock). Neither target imports the
  importer, and both stay test-only, so ADR-0001 §3 holds. plan->clock cannot be narrowed further: archcheck's
  fences() (main.go:502-505) applies test_fences only to a production-fenced import, and the plan test uses just clock.WMAdvance.
  Fix: drop "internal/plan" from runtime's test_imports (or keep it as decision 9's literal text and say it is
  redundant), and extend the note. This is a question for the owner, since decision 9 names plan.

ARCH-L-9 later: history residue in program-name literals and names in moved or renamed tests
  "bk-keyed.cep" (runtime sync_allocs_test.go:41,78; sync_ratelimit_test.go:20), "bk-race.cep" (concurrency_test.go:49),
  "bk-twokeys.cep" (validate/bounds_test.go:36 at pr3a), "qa-d1.cep" (playback onarrival_purge_test.go:20,89),
  "qa-breakit-overflow.cep" (rule_expression_overflow_test.go:67), and about 20 more qa-*.cep in playback. They print in
  buildProgram's failure messages. "qa-eq" (rule_corpus_helpers_test.go:46) is also golden data.
  In io/inmemory: TestInmemorySinkKeepsEveryOutputsCanonicalAndValues (sink_test.go) stutters with its package
  (its siblings are TestSink...), and its trailing `_ = inmemory.Record{}` is a leftover from the root's import keep-alive.
  In scenario: fcSnapshotSrc/fcAB keep the facade fc prefix for test-local data.
  Rules: naming rules 6, 8 and 11; W0 second batch answer 3. Fix: string-only literal edits; forward the rest to S1.1c-15.

## Checked and sound
- Scenario level: TestAnAppRunsWhileAnotherDrainsOnAHeldSink (several apps' lifecycles) and TestTwoInPredicatesAgreeUnderUpserts
  (a multi-rule story) are scenarios. Both import only cep, io and io/inmemory. The package has a goleak TestMain, sits in the T4
  race row, and has its own nightly row.
- db5b33e2 race-stress-scenario: the row matches race-stress-root/-conformance field for field (480 s, --timeout=5m, one
  package, nightly, 7-file code list, 2-case driver). Its job is 21 min like its siblings and it is wired into strict-gate needs
  and artifacts. SLOWEST_CI_S has the local 4.4 s placeholder, the budget test and the PlainRaceRowsPin list are updated,
  and proofs min_wants goes 17->18 in both files. The driver differs from the conformance driver only in names and path.
- 9e6f62aa: the fragments instrument lists the five new helper files in both code and paths, as the instrument already did
  for its other machinery. Minor: they are listed only one commit after 8c1a6d23 created them.
- Root homes: row_test.go (row.go), sink_test.go (sink.go, incl. the row reader), input_test.go (input.go) and options_test.go
  (options.go) match their production files.
- pr3a: plan merged its copied build helper into buildChecked (8ca24644). TestAPurgeClearsTheRateLimitAnchor sits beside its siblings.
- pr3b: the expect-block and UTF-8 tests need public packages only, so they belong in conformance/. The root keeps only the expect
  tests that stay. The five fragment_<topic>_helpers_test.go files each sit beside their fragment_<topic>_test.go.
- History-named files: none of the in-scope files keeps one at its PR's tip. pr3b still holds internal/playback/breakit_s3_2b_1_test.go,
  which pr3a (its sibling) moves to validate.
  Outside the 60 commits: tools/astequal/kinds_review_test.go is at all three tips.

## Verdict per package
- root (cep): sound. Homes match production files.
- conformance/scenario: sound. Right level, right import rule and right gate rows.
- conformance: sound.
- io/inmemory: should-fix ARCH-L-6 (duplicates), later ARCH-L-9.
- internal/runtime: should-fix ARCH-L-4. The moved tests' level fits.
- internal/playback: should-fix ARCH-L-1 and ARCH-L-3.
- internal/validate (pr3a): should-fix ARCH-L-2.
- internal/plan (pr3a): sound. Duplicate merged; the clock allowance is as narrow as the tool allows.
- internal/parser (pr3b): should-fix ARCH-L-5. The helper split is otherwise well placed.
- internal/event, tools/archcheck, internal/expr (pr3a/pr3b): nothing found in the commits read.
- tools/importcheck/rules.json: layering kept. Later ARCH-L-8.
- gate rows and instruments: fit.

## What I read and ran
Read only, from the sprint's worktree, after `git fetch -q origin`; no checkout.
- `git show --stat` on all 60 commits. Full diffs of a740aeae, 12f25f6f, db5b33e2, 9e6f62aa, 3acf41f8, 8ca24644, 943a2d41 and 27f76f08,
  plus the W2s-7, W2s-21 and W2s-3 maps.
- Standards at pr2: testing.md, naming.md, ADR-0001, rules.json, decisions.md 2026-12-04 to 2026-12-10, and design §7.
- `git show` of the tip files cited above.
- `git grep` at each tip for history-named files, prefixed literals, helper users and fcAwaitDrainRan.
- python3 -I over registry.json and law.json at pr2 and pr3b.
- GitNexus query (index at main, which predates these branches, so used only to locate production symbols: plan/body.go's
  rate-limit Anchor, archcheck's imports/fences).
- No Go or gate runs; no search of the memory bank.
