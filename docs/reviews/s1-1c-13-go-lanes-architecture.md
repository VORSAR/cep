# S1.1c-13's Go lanes — blind architecture review

*The blind architecture review of the six Go lanes' tests (g1 to g6), 2026-12-10, by a fresh reviewer. They merged in [#98](https://github.com/VORSAR/cep/pull/98), [#85](https://github.com/VORSAR/cep/pull/85), [#86](https://github.com/VORSAR/cep/pull/86) and [#87](https://github.com/VORSAR/cep/pull/87). The dispositions given that day are the last section. Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

Most tests now sit at the right level, in the right home, under names that say what they assert. Two tests are still hidden in history-named files (blockers by the brief's scale), and 10 findings are should-fix.

I read the lane tips without building or running anything. g1 is at 8eda88f1 (base 81ee624b); g2–g6 were compared with 4c475964 (g6 is at 80714068). The rules came from testing.md, naming.md rules 1–14, ADR-0001, the plan check, the design note and decisions.md up to 2026-12-10. I ran the file-name rule as built (`name_faults` in `gate/bench/testledger.py`) on each tip, over the lane's own folders.

I read the W2s branches (w2s, w2s-3a, w2s-3b) only to see which lane leftovers a serial lane already picks up.

GitNexus `cep` was used to find where production symbols live. Production files do not change in this sprint, so those lookups hold. I could not read `gitnexus://repo/cep/context` (no resource tool in this session), so the index commit is not recorded. The memory bank was not available, so no memory was used.

## What the file-name rule reports at each tip
- **g1:** 3 files — `breakit_s3_3_1_test.go`, `breakit_s3_3_2_test.go`, `fixround_s3_3_2_test.go`.
- **g2:** 1 file — `internal/runtime/s3_2b_2_recorder_test.go`; w2s moves it.
- **g3:** 11 playback files. w2s removes some. These are still there on w2s and w2s-3a: `breakit_s3_2b_1`, `breakit_s3_2b_1_race`, `s3_2b_2_build`, `s3_2b_2_fixround`, `s3_2c_breakit`, `s3_2c_overflow`.
- **g4 and g5:** none.
- **g6:**
  - `tools/archcheck/breakit_s11c2_test.go`.
  - `tools/archcheck/scenariorule_test.go`.
  - Eight files in `tools/astequal`, which no lane touched.

## Findings
**ARCH-G-1 — blocker (by the brief's scale)**
- `breakit_s3_3_1_test.go` (root) holds `TestWriterFromAPanickingFillIsDisarmed`, a unit test of row.go's RowWriter.
- Its twin, `TestRowWriterKeptPastFillPanics`, is in `row_test.go`. On w2s, this is the only test left in the history-named file. No W2s commit I read moves it.
- Fix: move it to `row_test.go` and delete the file.

**ARCH-G-2 — blocker (by the brief's scale)**
- `tools/archcheck/breakit_s11c2_test.go` holds `TestBreakitGeneratedHeaderAnywhere`, a test of `isGenerated` in main.go. It is still there on w2s-3b.
- A Python docstring names this Go file: `gate/runner/tests/test_breakit_s11c2.py:210`.
- Fix: move it to `main_test.go` under a name for what it asserts, and update the Python docstring in the W3 lane.

**ARCH-G-3 — should-fix (may be a refused rename)**
- `internal/runtime/panic_recovery_test.go`: `TestBkEmitOnUnknownStreamCrashesProcess` asserts the process survives, the opposite of its name. It breaks naming rules 7, 11 and 13 (the `Bk` prefix; the env marker is `BK_CHILD`).
- The child run's pattern repeats the name in a string, `-test.run=^TestBk…$`, which is probably why the rename proof refuses it.
- Fix: build the pattern from `t.Name()` first (a body change with its plant), then rename the test.

**ARCH-G-4 — should-fix**
- Root `sink_test.go`: `TestInmemorySinkKeepsEveryOutputsCanonicalAndValues` tests `inmemory.Sink`. It belongs in `io/inmemory/sink_test.go`.

**ARCH-G-5 — should-fix**
- Root `row_test.go` is named for row.go but also holds sink.go's RowReader test and input.go's SendRow tests. Move those tests to `sink_test.go` and a new `input_test.go`.

**ARCH-G-6 — should-fix**
- `TestDeployOptionsRefuseNil` (`options_test.go`) also asserts that a repeated WithConnectors is an error, which its name does not say.
- The same options.go rule (a repeated option is an error) is tested in `deploy_test.go`'s `TestRepeatedOptionIsAnError`. Put both checks in `options_test.go`.

**ARCH-G-7 — should-fix: stale file references in playback comments**
- `hotpath_allocs_internal_test.go:5` names `breakit2_test.go`'s test. g3 deleted that file in 72c6d4bb; the test is now in `encode_roundtrip_test.go:136`.
- `equivalence_test.go:9` names `s3_2b_2_recorder_test.go`, which w2s removes (8a66351d).
- The rename commits' comment scan does not look for removed file names.

**ARCH-G-8 — should-fix: divergence-text tests split across playback files**
- `verdict_test.go`'s header claims the divergence-text tests. `TestDivergenceTexts`, `TestMissingOutputNamesTheDrop`, `TestAlignedReportOnRateLimitTraps` and `TestNegativeZeroIsNotZero` remain in `expect_test.go`.
- `expect_verdict_internal_test.go` tests verdict.go's functions under an `expect_` name.

**ARCH-G-9 — should-fix (forward to W2s)**
- `TestFromPlanCarriesNoBlocks`, in playback `expect_test.go`, asserts `runtime.FromPlan` (runtime/sync.go).
- Its comment says it lives in playback because plan's tests may not import runtime. The owner's 2026-12-04 answer 9 (w2s commit 2e7fe06a) now lets runtime's tests import plan, so it belongs in runtime.

**ARCH-G-10 — should-fix: history ids left in comments, messages and case labels**
- playback `expect_test.go:200`: "(X9)", a row id from the S3.3-2 design.
- validate `expects_test.go`: the comment cites X1–X10, and "X1"…"X10" are the case labels (naming rules 11 and 14).
- parser `fragment_research_test.go:78, :82`: "R-F3 counted" in failure messages.
- event `decode_test.go:166` and `oracle_helpers_test.go:378, :390`: bare "§4.x" citations that the file's own legend no longer defines.
- playback failure messages, unchanged on w2s and w2s-3a:
  - "owner Q1/Q2" (`recorder_test.go:245`, `:285`).
  - "review F4" and "owner D1, MUST 14" (`recording_limits_test.go:99`, `:121`, `:161`).
  - "owner, 2026-11-06" (`s3_2c_overflow_test.go:110`, `:118`).
- g3's commit 82e1fb3c says the playback failure messages drop these.

**ARCH-G-11 — should-fix**
- `internal/event/event_extra_test.go` holds only two helpers, used only by `schema_test.go`. It also keeps a stale "Sources cited below" legend, and "extra" says nothing.
- Fix: move the helpers and delete the file.

**ARCH-G-12 — should-fix (each may be a refused rename): review-role prefixes left (naming rule 13)**
- runtime `qaCounted`.
- partition `bkState`, `bkBody`, `bkQuiet`.
- plan `pqT0`, `pqTs`.
- expr `qa(q, name)`.
- playback `frFar`.
- Already on the owner's refused list: `bkParkCtx` and `bkErrWriter`.

**Later (ARCH-G-13 to ARCH-G-20)**
- **G-13, root package:**
  - `deploy_test.go` still mixes Stats, Input, connector and starting-row tests.
  - Vague names: `TestSendRowChecks`, `TestLifecycleErrors`, `TestLifecycleTable`.
  - `fcAgentEvents` has no doc comment and returns value tuples, not events, next to `fcAgentEvent`, which returns a fill.
  - Expect helpers use two prefixes, `ex*` and `ef*`.
- **G-14, runtime:**
  - `helpers_internal_test.go` (600 lines) says it holds helpers more than one file uses, but four have one user.
  - Old file prefixes such as `rs*` and `cg*` now name shared helpers.
- **G-15, parser:**
  - `TestParseLiteralRefusesAMalformedOverride` is in `lexer_test.go`, but `ParseLiteral` is in literal.go.
  - joinPragma is tested in two files.
  - `TestExpectPositions` belongs with the lowering tests.
- **G-16, table:** the one-letter package-level helper `s` breaks naming rule 5.
- **G-17, partition:** `TestPendingExcludesTTL` sits in `panic_test.go`.
- **G-18:** the `_internal_test.go` suffix is used in some packages and not others, and unevenly within plan. No written rule covers it.
- **G-19:** vague test names across packages, listed in the saved report. There are also bare "§n" citations with no document named.
- **G-20:** `tools/archcheck/main_test.go` is 1,764 lines in one file.

**ARCH-G-21 — question for the coordinator**
- No lane touched `tools/astequal`. Eight of its test files fail the file-name rule; several carry history words (`design_*`, `othersfix`, `kinds_review`).
- Please confirm this is the tools freeze (owner, 2026-12-06), not a gap, and that the names backlog lists these files.

## Verdict per package
- **Root `cep`:** mostly right. ARCH-G-1, G-4, G-5 and G-6 remain; the other leftovers are W2s's.
- **io:** good.
- **io/inmemory:** good.
- **runtime:** good homes. One misleading name (G-3) and a loose helper file remain.
- **playback:** partly done. Eleven history files are left for W2s, and G-7, G-8 and G-10 apply.
- **event:** good apart from G-11 and the §4.x citations.
- **parser:** good apart from R-F3 and G-15.
- **clock:** good; name styles are mixed.
- **expr:** good apart from `qa`.
- **metrics:** good.
- **model:** good.
- **partition:** good apart from the `bk*` names.
- **plan:** good apart from the `pq*` names.
- **table:** good apart from `s` and vague names.
- **text:** good.
- **validate:** good apart from the X1–X10 labels.
- **apipartition:** good.
- **shape:** good.
- **archcheck:** good apart from G-2.
- **astequal:** not touched.

## Not reached
- Subtest case names were sampled, not all read.
- `tools/astequal`'s test names were not reviewed.
- Whether each "may be a refused rename" was in fact refused is not confirmed: no names backlog is committed on the lane branches.

## Dispositions, 2026-12-10

Given by the coordinator on the day of the review; some changed later.

| Finding | Severity | Disposition |
|---|---|---|
| ARCH-G-1 TestWriterFromAPanickingFillIsDisarmed in breakit_s3_3_1_test.go | blocker (brief's scale) | fixing: the architecture review's fix lane, reshape into row_test.go (PR 2) |
| ARCH-G-2 TestBreakitGeneratedHeaderAnywhere in breakit_s11c2_test.go | blocker (brief's scale) | fixing: W2s-3b pack 31 (PR 3b); Python docstring -> W3s |
| ARCH-G-3 TestBkEmitOnUnknownStreamCrashesProcess misleading name | should-fix | forwarded: names backlog (refused rename, G2-21; unquoted in tools/astequal fixtures); marked misleading, first in line |
| ARCH-G-4 inmemory sink test in root | should-fix | fixing: the architecture review's fix lane (PR 2) |
| ARCH-G-5 row_test.go mixes sink/input tests | should-fix | fixing: the architecture review's fix lane (PR 2) |
| ARCH-G-6 options tests split / name | should-fix | fixing: the architecture review's fix lane (PR 2) |
| ARCH-G-7 stale file names in playback comments | should-fix | fixing: W2s at the end of its PR 2 part |
| ARCH-G-8 divergence-text tests split | should-fix | fixing: W2s at the end of its PR 2 part |
| ARCH-G-9 TestFromPlanCarriesNoBlocks belongs in runtime | should-fix | fixing: W2s after the harness purity fix |
| ARCH-G-10 history ids in messages/labels | should-fix | fixing: validate -> the architecture review's fix lane (PR 3a); playback -> W2s; parser/event -> W2s-3b; refused ones -> names backlog |
| ARCH-G-11 event_extra_test.go | should-fix | fixing: W2s-3b |
| ARCH-G-12 review-role prefixes | should-fix | qaCounted, bkState/bkBody, frFar, bkParkCtx, bkErrWriter: forwarded (refused renames, names backlog); plan pqT0/pqTs: the architecture review's fix lane if time; bkQuiet, expr qa: the architecture review's fix lane tries |
| ARCH-G-13..G-20 | later | forwarded to the backlog |
| ARCH-G-21 tools/astequal test file names | question | answered: tools freeze (owner 2026-12-06); forwarded to the names backlog |
| ARCH-G-9 (update) | should-fix | forwarded to the backlog: the move is refused by design §2.4.9's path-literal rule (a "." used as a field-path separator reads as the package's directory); tool false positive -> tool backlog; the test stays in playback |
