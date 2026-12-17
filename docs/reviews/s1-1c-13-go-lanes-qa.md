# S1.1c-13's Go lanes — blind QA review

*The blind QA review of the Go lanes' plant commits and renames, 2026-12-10, by a fresh reviewer. They merged in [#98](https://github.com/VORSAR/cep/pull/98), [#85](https://github.com/VORSAR/cep/pull/85), [#86](https://github.com/VORSAR/cep/pull/86) and [#87](https://github.com/VORSAR/cep/pull/87). The dispositions given that day are the last section. Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

I reviewed all 47 plant commits and their 7 fixups, plus the test renames of 12 rename and move commits. I found no blocker, 5 should-fix findings and 5 later ones. One should-fix is a real lost check (QA-G-1), one is a weakened check with a false comment (QA-G-2), and one is a proof that does not prove what it claims (QA-G-3).

I verified by reading the code at each commit with `git show` and `git grep`, and I compared every exception with the owner's lists in decisions.md (2026-12-04, the three 2026-12-05 entries, 2026-12-06). I ran no `go test` and no plant. I did not use GitNexus: `git show` answered everything this diff review needed. The memory bank is not among my tools.

## Findings

**QA-G-1, should-fix.** f559b5d4 (map G2-11, finding G8-160).
- **Lost:** the after-Close ErrClosed checks in `TestBkGuardAfterCloseAndLeaks` (internal/runtime/breakit_test.go:185-196 before the commit). They ran after a Close that raced two Send loops and a concurrent Drain, on 4 shards with a 1 ms ticker, 20 times.
- **Also lost:** the same checks after Close on a 4-shard runtime with a ticker (api_test.go:189-203), and Tick after Close with a running internal ticker (coverage_test.go:200).
- **What holds them now:** `TestClosedRuntimeIsErrClosedFirst`, which closes a quiet one-shard runtime with no ticker.
- **Why it matters:** a race-only bug, such as the closed state left unset or a late Drain reopening an app, is no longer caught. Every G2-11 plant mutates the shared isStopped/gate branch, so the plants cannot show this gap.
- **Fix:** keep one shared after-Close loop and call it from the traffic test too, or get the owner's consent to drop the race context.

**QA-G-2, should-fix.** fbc8dddf (G4-11) together with fd0f5ff3 (G4-18).
- **Lost:** `TestValidCorpus`'s check that each of its 4 patterns matches at least one file (`glob`, internal/parser/corpus_test.go:77-85: "no corpus files match").
- **What replaces it:** `corpusFiles` only requires a total of at least 21 files. The corpus has 45 (examples 10, examples/torture 2, eval/generated 12, eval/generated/torture 16, rev5 5), so moving or emptying any one directory keeps the parser tests green.
- **False comment:** the comment on `minCorpusFiles` says the floor is "the corpus's file count" and that "fewer files means a corpus directory moved or emptied". Neither is true.
- **Mitigation:** tools/shape's corpus golden still notices a missing file.
- **Fix:** make `corpusFiles` fail when any pattern matches nothing, set the floor to the real count or drop it, and correct the comment.

**QA-G-3, should-fix.** a9fd49d1 (G3-8).
- **Problem:** plants #0-#2 cover the touched NewReader refusals (reader_test.go:271-273), but they mutate `validateApp` in reader.go, which NewDriver also calls (driver.go:38). Their after target is `TestNewDriverRefusesAnInvalidApp`, so a red there proves only the driver half.
- **No check is lost:** `TestNewReaderRefusesAnAppItCannotRead` (reader_refusals_internal_test.go:136-164) still checks all three cases exactly. But the map's `into` does not name it, and no plant targets it.
- **Fix:** add it to `into` and point the plants at NewReader's own `validateApp` call (reader.go:41).

**QA-G-4, should-fix.** Exceptions that are wrong or lack the owner's approval.
- **G2-8, coverage_test.go:271 (316ab44d): the reason is false.**
  - A plant that refuses only the first NewSchema call reaches this check. The same lane's G2-2#1 and #2 already do this to `rtSchema`.
  - The 2026-12-05 decision 1 accepts plants that fire only on a given call and says "rejected: exceptions instead". That probably supersedes the 2026-12-04 approval of G4-195; please confirm.
  - Fix: add a first-call NewSchema plant targeting `TestCvStartRefusesMore`.
- **Not approved, and a single-call plant could probably reach them:** G3-10, s3_2c_breakit_test.go:112 and s3_2c_overflow_test.go:99, :111 (327bc8d4).
- **Not approved, and the reasons look true:**
  - G4-12, fragment_rules_test.go:165.
  - G4-13, fragment_rules_test.go:183 and fragment_research_test.go:118.
  - G4-17, parseerror_operands_test.go:15.
  - G5-43, operands_test.go:303 and :333 (fixup bf460cad).
  - G6-5, archcheck_test.go:692 (listed twice; fixup 47ec80ce).
- **A tool limit, not an unreachable check:** G4-3, decode_bench_test.go:186 is a check inside a benchmark, which mutate cannot run; it was run red by hand.
- **Line numbers to confirm:**
  - G6-5's :1404 to :1487 are 2 lines off the approved :1402 to :1485.
  - G4-18's trivia_test.go:26, :31 and corpus_test.go:60 do not match the approved trivia :39, :42 and corpus :64, :69. The map also lists :26 and :31 three times each.
- **Wrong form:** G6-9's shape_test.go:58 excepts the new floor line itself. The 2026-12-06 decision says to carry the approval through a `successor` on :54's entry instead.
- **Fix:** take one batch to the owner before the pull request.

**QA-G-5, should-fix.** a9d4655a and its fixup 03141579 (G3-2).
- `TestIngestFlagUndeclaredStream` now also runs the declared stream SD (s3_2b_2_errors_test.go:314 at the g3 tip), but it keeps the "Undeclared" name.
- Fix: rename it to name both streams.

**Later:**
- **QA-G-6:** several plants on setup checks fail every test in their package: G1-1#3, G2-3#1, G2-4#1, G2-7#3, and the G2-11 plant at breakit_test.go:155. That is the only way to reach a setup check, but the record should say these are broad on purpose.
- **QA-G-7:** 6b77bc5d no longer tests a string key on two inputs with a value.
- **QA-G-8:** f1f6eef0's `angleLeft` now uses the same `anglePattern` as the code it checks, so the check is no longer independent (test code only).
- **QA-G-9:** in 5e944b61, `runCLICases` gives `TestFixUnusedTargets` the looser output check for exit code 2. That test has no exit-2 case today, so nothing is lost yet.
- **QA-G-10:** 83c4b0f8 names each sub-benchmark by its raw JSON input, which makes `-bench` filtering awkward. The results can no longer be compared with the earlier `BenchmarkScannerValue` figures.

## No finding
- **g1:** 589ddc6a, b33b0d1b, 72b93282.
- **g2:** aaeb2bc7, e495cccb, 9f55e1f9, 2becdf35, 82011778, 965307c8, 7b7fcc14, c74f2967, ccc1c871 with befac82c, 05b7dcd4.
- **g3:** da41eb53, 4a34c734, 1f201b4e, c4e1746a.
- **g4:** 9c9e4053 with f556a38f, 2eddc0a3, 37409070, 3e62a1ac (all 25 removed rows have exact twins checked the same way), 2f04aeeb, 80d9aae5, aa936ea6.
- **g5:** 8920812e, 50503f65, 04d6a118, fe870f91, f46107b5, 4b4ee027 with bf460cad, d6911f1a.
- **g6:** 36aa4f5b, 85b39998.
- **Flakiness:** no body change adds a sleep, a wall-clock wait, an unbounded goroutine or a dependence on map order.
- **Renames:** I read the rename lists of 1a7a6f0d, 4f8fb781, 67464dc5, 97c615f3, 596f5072, b1f63724, eff2b5d7, 315382ba, 5a48e507, c5030388, f823dde3 and 72c6d4bb, and checked three bodies against their new names. None is misleading and none sits in the wrong package; the one weak name is QA-G-5.

## Not reached
- **Plants not run:** no plant was run, so none of the "caught" claims is verified. The lanes ran plants only against the new test, so the before-commit runs of the added plants G2-4#6 and G2-6#0 were probably never made. G2-6#0 could fail there.
- **Large plant files skimmed:** G2-11, G3-3, G3-5, G2-12 and G2-13 were read only for their target lines and mutations.
- **Line numbers spot-checked:** plant target lines were checked only in G1-1, G2-6, G2-8 and G3-8.
- **Other renames:** rename and move commits beyond the 12 listed were not reread.

## Dispositions, 2026-12-10

Given by the coordinator on the day of the review; some changed later.

| Finding | Severity | Disposition |
|---|---|---|
| QA-G-1 G2-11 lost after-Close checks under traffic | should-fix | fixed by the QA review's fix lane: new body-change commit on PR 2 (branch `s1-1c-13/qa-go-2`) with plants |
| QA-G-2 G4 corpus per-pattern check lost, false floor comment | should-fix | fixed by the QA review's fix lane: new body-change commit on PR 3b (branch `s1-1c-13/qa-go-3b`) |
| QA-G-3 G3-8 plants prove only the driver half; into missing | should-fix | fixed by the QA review's fix lane: fixup of a9fd49d1 (map + plants) |
| QA-G-4 G2-8 coverage_test.go:271 exception | should-fix | fixed by the QA review's fix lane: fixup of 316ab44d, exception -> keyed plant (2026-12-05 decision 1) |
| QA-G-4 G3-10 three exceptions "not approved; single-call plant could reach" | should-fix | rejected: approved by the owner 2026-12-09; no production code runs between the two lookups of the same program, so no plant can fail the second alone |
| QA-G-4 G4-12/13/17, G5-43, G6-5 :692, G4-3 benchmark "not approved" | should-fix | rejected: approved by the owner (2026-12-06, 2026-12-09, 2026-12-10); the reviewer read an older decisions.md |
| QA-G-4 line numbers G6-5 :1404-:1487, G4-18 trivia :26/:31, corpus :60 | should-fix | being checked by the QA review's fix lane (same checks moved by earlier commits, or different lines) |
| QA-G-4 G6-9 shape_test.go:58 plain exception instead of a successor | should-fix | rejected as a defect: the tools have no successor key; the 2026-12-06 ruling was applied as a plain exception (recorded in the sprint record) |
| QA-G-5 TestIngestFlagUndeclaredStream name too narrow | should-fix | fixed by the QA review's fix lane: rename commit on PR 2 (or names backlog if refused) |
| QA-G-6 broad plants on setup checks | later | recorded in the sprint record as broad on purpose |
| QA-G-7 6b77bc5d no string key on two inputs with a value | later | forwarded to the backlog |
| QA-G-8 angleLeft shares anglePattern with the code it checks | later | forwarded to the backlog |
| QA-G-9 runCLICases looser exit-2 check | later | forwarded to the backlog |
| QA-G-10 sub-benchmark names from raw JSON | later | forwarded to the backlog |
| Not reached: G2-4#6, G2-6#0 before-runs | — | being re-run by the QA review's fix lane |
