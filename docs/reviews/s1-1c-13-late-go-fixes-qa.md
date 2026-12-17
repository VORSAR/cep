# S1.1c-13's late Go fixes — blind QA review

*The blind QA review of the 27 commits that fixed the findings of the two reviews of the late Go commits (ARCH-L and QA-L), 2026-12-15, by a fresh reviewer, blind to the coordinator's conclusions. They merged in #98, #85, #86 and #87. Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

Verdict: no blocker by ground rule 15. 2 should-fix, 9 later.
Judged as folded. No production .go file changes, and no attribution text in any of the 27 messages.

Grading note: your brief calls any "weakened check" a blocker. QAL2-1 is one, in three tests. I graded it should-fix because
the same defects still turn many other tests red (listed there). If you hold to the brief's wording, it is the one blocker.
A 6-line fix is proven below.

## Findings

QAL2-1 should-fix, 94d3d04a, internal/playback/live_error_semantics_test.go:59-69 (conforms)
  The new harness does not see an output timestamp outside the years 0000-9999. The old one did, through AppendEvent.
  Evidence: two plants of mine in internal/plan/body.go OnEvent, run over the file's three tests:
    - output `ts` attribute = MaxInt64: parent 7e6ef266 RED at live_helpers_test.go:102; tip GREEN (exit 0)
    - output event's own Ts = MaxInt64: parent RED at live_helpers_test.go:102; tip GREEN (exit 0)
  Not lost to the suite: with either plant, internal/plan and internal/playback are red in more than 20 other tests (for
  example TestProjectionWidensAndFillsTs, TestMultiPartKeysWorkedExamples). The second also reddens internal/runtime.
  Fix: in conforms, refuse a non-null timestamp value, and e.Ts, outside 0000-9999. I tried it: the three tests stay green
  and both plants go red at :32. It needs its own plants (added).

QAL2-2 should-fix, no commit, gate/runner/tests/test_breakit_s11c2.py:208-210
  QA-L-3 is not fixed. The docstring still says "The Go side is tools/archcheck/breakit_s11c2_test.go", a deleted file.
  It is stale on every local s1-1c-13/* and fix/* branch. It is not on your deliberately-not-done list, and the owner's
  2026-12-13 answer 1 (docs-record, decisions.md:2331) says every finding of both reviews is fixed now.
  Fix: name tools/archcheck/main_test.go, TestCasesCountsNoCaseOfAFileGoMayNotCompile.

QAL2-3 later, 94d3d04a, live_error_semantics_test.go:31-36 and :74-87
  The sink calls keep() even after conforms failed. With one extra output value, keyAndFlag indexes s.Attr past the schema,
  and TestInvisiblesFlagIsReadableOnEveryStream takes 90 s to fail: :32 is reported, then "Drain: context deadline exceeded"
  and "Close: context deadline exceeded". The old harness failed the same plant cleanly in under 3 s.
  Inferred, not traced: the index panics inside the sink and the app never drains.
  Fix: call keep only when conforms returned nil.

QAL2-4 later, 94d3d04a, live_error_semantics_test.go:22-55
  startCounting is a near copy of startLive in the same package. Plan-check answer 11 says copies within one package are
  merged. It is justified only while the move to internal/runtime is pending. If that move does not land in this sprint,
  give one harness a render function instead. Also, live_helpers_test.go:27 (runOutputs.outs "each in its AppendEvent
  form") is now untrue for these runs.

QAL2-5 later, e02949f97, commit message
  It is a `fixup!`, so autosquash keeps the old subject, "runtime's tests may import parser, validate and plan", which the
  folded change makes false. Its body gives the new subject, but a fixup drops its body. Make it `amend!`, as 86bf018b is.

QAL2-6 later, e63f176e, internal/runtime/program_helpers_test.go:95
  keyedAlertProgram's comment says "a filter that the probe events fail". In its shared home that is true of one user only.
  The suppressed-match test and the rate-limit test send n = 500, which passes `n > 100`.

QAL2-7 later, 7e6ef266 / e0993db5 / 07b1b872, io/inmemory: leftovers in the touched files
  - helpers_test.go:32 keyRow: its fill never runs (I made it panic; the package stayed green). It writes the k and ts
    attributes of the removed program, and t0 exists only for it. Using fcRow at its 6 call sites would remove keyRow and t0,
    which also settles the t0/fcT0 merge.
  - helpers_test.go:50 fcCeilingDur is named for the helper e0993db5 removed; testCtx repeats the same 60 s as a literal.
  - source_test.go:24 bkParkCtx keeps a review prefix (naming rule 13; survey G3-244, whose sibling bkNopEmitter was renamed).
  - sink_test.go:64 `_ = os.Getpid` is the same kind of import keep-alive 07b1b872 removed; `os` has no other use there.

QAL2-8 later, 58015672, gate/runner/tests/test_rows_go.py:41-43 and :56
  The comment says the pin is "the slowest of the local runs"; 19.6 s is not. The earlier QA review measured 23.25 s, and I
  got 68.2 s today with the machine at load 27-40. The budget holds even so: 3 x 68.2 = 205 s, under the row's 300 s.
  Reword it (for example "two local runs on a quiet machine"), or wait for the first nightly's wall.

QAL2-9 later, 86bf018b, gate/law.json
  The fragments instrument now lists 11 of the 12 internal/parser/fragment_*_test.go files. Only fragment_register_test.go
  is missing. It was missing before too, and no moved table went there, but three sibling topic tests were just added.

QAL2-10 later, 3af0894f (W2s-50.json), 0ec804ec (W2s-65.json)
  The maps disagree on form: W2s-18 and W2s-25 name an existing destination file in both `from` and `to`; W2s-50 and W2s-65
  name it in `to` only. astequal accepts all four.

QAL2-11 later, for the combine: fx-late-2 and fx-late-3a conflict in two files
  - internal/playback/driver_outputs_test.go: take 3a's side (the purge test moved to plan).
  - tools/importcheck/rules.json: only the one long note line conflicts; keep both new sentences.
    The test_imports lines merge by themselves.
  2+3b and 3a+3b merge cleanly. `go vet` is clean on 2+3b, and on 2+3a resolved as above (go vet does not read rules.json).

## Is each earlier finding fixed?

| Finding | State | Evidence |
|---|---|---|
| ARCH-L-1 | partly, by design | The false header is gone (758b4c15, then 94d3d04a). The file now uses nothing of playback. The move is deferred. See QAL2-1, -3, -4 |
| ARCH-L-2 | fixed | 0862cfa4 adds the whole-program check; f9f2ae29 removes bounds_test.go; nets G2-90a/b re-anchored and both caught |
| ARCH-L-3 | fixed | fb38dec4: no rtSec or rtMin left in playback |
| ARCH-L-4 | fixed | e63f176e; comment nit QAL2-6 |
| ARCH-L-5 | fixed | 3af0894f: the three tables moved byte for byte (only the file header was reworded); file gone; law updated |
| ARCH-L-6 | fixed but for t0/fcT0 (deliberate) | One program, one deadline helper, deployForward built on fcNew/fcDeploy/fcStart. Leftovers QAL2-7 |
| ARCH-L-7, QA-L-7 | fixed | 03c4e171 annotates testing.md:5; the helper is where it says |
| ARCH-L-8, QA-L-6 | fixed | e02949f9 and 118bef80; ARCHITECTURE section 3 agrees. Subject: QAL2-5 |
| ARCH-L-9 | fixed but for fcAB and qa-eq (deliberate) | b8a06e40, 968bc21b, c9d30997, 07b1b872, 0680125a. bk-twokeys.cep goes with 3a |
| QA-L-1 | fixed | 58015672; wording QAL2-8 |
| QA-L-2 | fixed | b54c5d28 names and c9e7c414 messages now state the either/or; timing.json and test_load.py follow |
| QA-L-3 | NOT fixed | QAL2-2 |
| QA-L-4 | no commit | The closed-runtime table still runs in a fixed order. No check is lost; it needs a recorded disposition |
| QA-L-5 | no commit, none needed | astequal on fc90d455 marks both assertions "(before the first change)", so no plant is owed |
| QA-L-8 | fixed | Folded W2s-18, W2s-65 and W2s-71 each prove with exit 0 |

## Do the old checks still run, as strictly?

- 07b1b872: yes. It drops only a keep-alive.
- e0993db5: yes. Same 60 s deadline.
- 7e6ef266: yes, nothing observed is lost. Same watermark, clock, row count and event times. Values[0] is still "a", and the
  batch, dropped and source-error checks are unchanged. Rows only gain i and two nulls.
- 94d3d04a: no, in one dimension (QAL2-1). Your two halves:
    - "One check got narrower": confirmed, and it is the only one. These programs output only string, int, bool and
      timestamp, so AppendEvent's other refusals (NaN/Inf, a non-text object, an invalid kind) cannot apply. Value count and
      types are still checked. The narrowing covers two places: the ts attribute and the event's own Ts.
    - "No input can produce such a value": true of the inputs, refuted as proof of no loss. A production bug can.
    - Also in startLive: freshTables is now nil (no program here has a table); the Start and Close failures are kept; the
      recorder was always nil. One point is slightly stricter: outputs are checked against the bound stream's schema.
- 0862cfa4: yes, it only adds.
- f9f2ae29: yes. Both old assertions (parses; no app and exactly one E-PART-004) are in the kept test.

## Plants re-run: 63, every one red at the assertion it claims

After side:
- W2s-33: all 25. W2s-32: 24 of 30 (not 10, 11, 17, 20, 21, 25). W2s-31: all 9. W2s-29: 1. W2s-48: 2. W2s-49: 2.
Before side:
- W2s-33: 10 (1, 2, 3, 8, 10, 11, 14, 15, 22, 24). W2s-32: 4 (1, 2, 14, 23). W2s-49: 2.
- W2s-48's two `added` plants are green at the parent, as they should be.

| Plant | Fails at (after) | Message |
|---|---|---|
| W2s-33#2 | live_error_semantics_test.go:50 | Close: runtime: closed |
| W2s-33#3 | :32 | output ... attribute "q" holds a float value |
| W2s-33#8 | :207 | S's StreamStats Rejected:2; want 1 |
| W2s-33#11 | :217 | O1: 0 outputs []; want 1 |
| W2s-33#14 | :244 | a derived stream: SendPayload returned nil |
| W2s-33#24 | :362 | key computed: read text_invisibles = false; want true |
| W2s-32#8 | sink_test.go:50 | the second Received saw the mutation |
| W2s-32#14 | source_test.go:127 | 2 records; want 3 |
| W2s-32#23 | source_test.go:169 | 11 records + Dropped 988; want 1000 |
| W2s-31#8 | sink_test.go:130 | Canonical s 0, Values[0] x; want 0 |
| W2s-48#0, W2s-49#0 | partition_keys_test.go:63 | Check = app true, [E-PART-004 ...] |
| W2s-48#1, W2s-49#1 | partition_keys_test.go:61 | parse: E-SYN-001 unexpected token "output" |

Two print a line other than their `successor`, rightly: W2s-33#1 (successor :42) prints :193, the caller, because
startCounting calls t.Helper; W2s-32#1 (successor helpers_test.go:43) prints :74, the Close check inside fcNew.
Nets G2-90a and G2-90b, applied by hand: both caught, at partition_keys_test.go:63 and :23.

## Gate data

- law.json (70493f63 + 86bf018b): right. The law, law-pin and instruments-pin tests pass (68). Completeness: QAL2-9.
- rules.json (118bef80, e02949f9): right and minimal. archcheck is green on all three tips. Dropping plan's clock, or
  runtime's validate, turns it red at the importing file. The citations match decisions.md (2026-12-04 answer 9 and second
  batch answer 2; 2026-12-13 answer 1, on docs-record only, so that branch must land too).
- 58015672: the budget is safe; the wording is QAL2-8.

## Ran

- astequal (built from s1-1c-13/tools-2, in a private clone): exit 0 for W2s-22 to W2s-33, W2s-48 and W2s-50, and for the
  folded W2s-18, -49, -65, -71 and X-77. Unfolded, X-77 (8ae54ac5) is refused, so 5ee22f33 must be folded before it is judged.
- Green at the tips: io/inmemory, internal/playback, conformance/scenario (also -race -count=20), internal/validate,
  internal/plan, internal/parser; test_load and RaceStressBudget; golangci-lint v2.16.0 on the touched Go packages except
  conformance/scenario.

## Only read, or not done

- Read only: the rename commits' diffs, the 6 W2s-32 plants above, the docs edits.
- Not run: the ledger/plant runner, the nightly nets job, full gate tiers. The branches were not rebased.
- Not used: GitNexus (its index is main, not these branches) and the memory bank (not available in this session).
