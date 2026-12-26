# S1.1c-13's Python lanes — blind QA review

*The blind QA review of the Python lanes' 20 plant commits, 2026-12-10, by a fresh reviewer. They merged in [#88](https://github.com/VORSAR/cep/pull/88). The dispositions given that day are the last section. Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

No test lost a check in any of the 20 plant commits, so there is no blocker. There are 7 findings: 1 should-fix (one commit's plants never show two changed checks red) and 6 later.

I reviewed p1 to 7a611f57, p3 to 689b893b, p4 to e860c5e4 and p2 to 67b5697e, its tip when I read it. Read only; the one thing I ran was the lane's own unit inventory, P3/bin/pyunits.py, with the pinned Python on P3-4.

## Findings

**QA-P-1, should-fix: P3-4 (689b893b, renames/P3-4.json), gate/bench/tests/test_gorun.py before :84 and :258 (after :77-81 and :264)**
- **What:** no plant shows these two changed checks red.
  - :84 is `wait.until(..., lambda: gone(child) and gone(grandchild))`. Plant P3-4#0 names :67 (the helper call) but fails at :78 (`assertTrue(result.timed_out)`). The recorded `at` is [':67', ':78'], so the changed wait is never reached red.
  - :258 is `wait.until("the exited leader's grandchild gone", lambda: gone(grandchild))`. No plant names it.
- **Root cause:** the ledger replaces a lambda body with a placeholder and never walks it into the statement sequence (gate/bench/testledger.py:1436).
  - pyunits reports `kept :258 -> [264]`, and the cut falls after it, at `try#1:finally`.
  - So a predicate change inside `wait.until(lambda ...)` is invisible to the plant rule.
- **Real risk is low:** the new `support.alive` (gate/bench/tests/support.py:161-166) is the exact negation of the removed `gone()`.
- **Fix:**
  - Add a plant on :84, keyed on the 2.0 s subtest: gorun skips the group's KILL at the end of the grace.
  - Add a plant on :258: drop gorun.run's `finally: _kill_group(proc.pid)`. Neither plant has been run.
  - Tell the tool owner that a lambda edit inside a check-helper call is a check change the ledger cannot see.

**QA-P-2, later: artificial plants (they count as keyed plants under the owner's ruling)**
- **P3-4#1 (:262 to :268, the leader-gone check):** it replaces the argv gorun starts with a 12-line fork/setsid wrapper that leaves the leader a zombie. No realistic gorun bug keeps alive a leader that exits on its own, so this check is really a fixture witness. An exception put to the owner would say that more honestly.
- **P4-8#14-#19:** each inserts an `assert "/<label>/" not in scratch` into gate/toolchain/parity.py.
  - The three lost subtests have realistic alternatives: #17 could use #3's mutation (drop `entry.home == real`), #18 #6's (drop the tree_sha256 compare), #19 #12's (`return set(candidates)` on a failed child).
  - For #14-#16 (the run-A checks), any realistic fault would also fail the main loop first.
- **P4-11#5:** it fakes the interpreter's `started` record from install.py. The realistic bug is the interpreter being run before its sha check.
- **Keyed on test harness state, not on an input the test feeds:**
  - P3-4#4 and #5 key on `threading.active_count()`; #4 and #6 also on `term.popen.__name__`.
  - P3-4#2 and #3 key on the text of the child's argv.
  - Each has a realistic unkeyed bug (`os.killpg` to `os.kill`; skip the SIGKILL; TERM with no KILL). The keys exist only to satisfy the one-mutation-per-assertion rule. Keying on the thread count stretches ruling (3)'s "an input the test feeds", so the owner may want to see these.
- **Display faults in gate/runner/summary.py keyed on the step name:** P5-4#3, P5-5#7, P5-6#0, P5-6#2.

**QA-P-3, later: broad plants in P5-5 (917ec48f)**
- P5-5#2 and #3 cut every row's stdout to 1 or 2 lines in gate/runner/step.py, tuned to apidiff's output layout.
- P5-5#9 (apidiff printing only the first line of its report) is the narrow, realistic form for the same assertions, :102 and :103.

**QA-P-4, later: removal plants prove a neighbour, not the test that now holds the removed check**
- **P4-10:** the apidiff render now lives in the apidiff subtest at gate/ci/tests/test_generate.py:79-84, but the plants target the nightly aging test.
- **P4-12:** the removed check now lives in the `left running processes` subtest at gate/canary/tests/test_fix_s11c4.py:67-75, but the plant targets `..._still_names_its_other_failures`.
- I checked both: the render and the record shape are identical, so coverage is kept.
- The cause is that a Python plant must fail exactly one test, and an unkeyed mutation fails every subtest.
- **Fix:** a keyed plant aimed at the subtest.

**QA-P-5, later: P4-9 (978372a3), exception at test_toolchain_lines.py:73**
- It cites G8-97, but I could not confirm :73 is among G8-97's approved units: decisions.md:2267 names only :74 and :84 (switched to plants), and s1-1c-13-design.md:863 lists no lines.
- The reason itself is true: the agreement check at :71 fails first.

**QA-P-6, later: P5-5, test_api_planted.py:95 (before)**
- The golden-regenerated `assertIn` comes after the changed `argv` line, and no plant makes it red; #4 fails at :93 instead.
- The ledger treats the helper as one step, so nothing required a plant. The check still exists.

**QA-P-7, later: duplication in new test code**
- P2-3: test_breakit_s11c1.py:74-76 copies `commit` from :38-40.
- P2-18: `compare = Compare.compare` ties ReplaceApproval to another test class and passes the test's GOMODS instead of deps.GOMODS (equal today: test_deps.py:16, deps.py:22).

## Exceptions
- **P5-7:** :167, :170, :183 and :184 are true and approved (decisions.md:2269). I recomputed their before-side line numbers.
- **P4-11:** :788 is G8-91, approved in the design note. True.
- **P4-9:** :73, see QA-P-5.

## Coverage, flakiness and the interpreter
- **Coverage:** every old check still exists in the new body or its `into` test. The replacements I checked are each equal to what they replace: `reader({})`, `copy.deepcopy`, `flip_byte`, `flip_one_byte` with its mode restore, `REPO`, `compare_rows`, and the P2-22 inherited runs (no setUp override, so they were exact duplicates).
- **Flakiness:** none new.
- **Interpreter:** no recorded output under P1-P5 or S4 holds `/opt/homebrew`, so there are no plants to list. That proves little: plant outputs print only repo-relative frames, and `/opt/homebrew/bin/python3.15` (3.15.2) is the first python3.15 on PATH.
  - **Pinned interpreter recorded:** P1-5 and P2-21.
  - **Ran under a runner that forces the pinned PATH:** P3-4, P5-4, P5-5.
  - **No record either way:**
    - P5-6, P5-7 (12-09);
    - P4-7 to P4-12 (12-09; I found no P4 runner script);
    - P2-3, P2-7 (12-09);
    - P2-16 to P2-20 (12-10, before P2's runplants.py was last changed at 13:54);
    - P2-22 (only a gate output).

## No finding
P1-5, P5-4, P5-6, P5-7, P4-7, P4-11, P2-7, P2-16, P2-19, P2-20, P2-21 and P2-22, apart from the keyed-plant notes in QA-P-2.

**Renames:** I listed P1-1, P2-2 and P4-2 in full and read four renamed test bodies. No misleading name.

**Not reached:** the rename maps P3-1/2/3, P5-1/2 and P2-4 to P2-15, the S4 support-module commits (S4-1 to S4-7), the X-* nets re-anchors, and re-running any plant myself.

## Dispositions, 2026-12-10

Given by the coordinator on the day of the review; some changed later.

| Finding | Severity | Disposition |
|---|---|---|
| QA-P-1 P3-4 lambda checks :84, :258 have no plant | should-fix | fixing: P3 lane, fixup of 689b893b with two plants run under the pinned tools; the ledger's blindness to lambda bodies in check helpers -> tool backlog |
| QA-P-2 artificial and harness-keyed plants (P3-4#1-#6, P4-8#14-#19, P4-11#5, P5 display faults) | later | recorded in the sprint record; the thread-count-keyed plants shown to the owner at close-out (keyed-plant ruling of 2026-12-05) |
| QA-P-3 broad plants P5-5#2/#3 | later | recorded; P5-5#9 is the narrow form for the same units |
| QA-P-4 removal plants on a neighbour (P4-10, P4-12) | later | recorded; coverage verified identical by the reviewer; keyed subtest plants -> backlog |
| QA-P-5 P4-9 :73 exception not listed by line | later | rejected: covered by the owner's G8-97 class approval (2026-12-04, "manifest checks behind an earlier check"); only :74 and :84 were switched to plants on 2026-12-05 |
| QA-P-6 P5-5 :95 golden assertIn without its own plant | later | recorded (ledger treats the helper as one step) |
| QA-P-7 duplication in new test code (P2-3, P2-18) | later | forwarded to the backlog |
| Interpreter evidence missing for some lanes' plant runs | — | P2 asked to verify and re-run under pinned tools; P4 confirmed pinned by lsof; P3/P5 re-running P5-4..P5-7 pinned |
