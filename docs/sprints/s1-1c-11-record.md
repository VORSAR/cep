# S1.1c-11 — sprint record

**Sprint:** S1.1c-11 — the nightly nets · **Routine:** lighter, with one design note and blind reviews ([decisions](decisions.md#owner-decisions-2026-11-27--s11c-11s-plan-check), 1)
**What to build and how each item is proven:** [the plan check §12](s1-1c-11-plan-check.md#12-the-card) · **How it runs:** [the plan check §1](s1-1c-11-plan-check.md#1-routine-shape-waves) · **Process:** [00-sprint-model.md](00-sprint-model.md)

*This record holds the plan check, the owner's decisions at the gates, every proof as it is made, the done-done checklist and the retro. Status stays in code and git.*

---

## Plan check (step 0)

The full plan is [s1-1c-11-plan-check.md](s1-1c-11-plan-check.md) (v2), drafted read-only from `main` @ 9b62eedf.
- **Blind reviews of v1** ([architecture](../reviews/s1-1c-11-plan-check-architecture.md), [QA](../reviews/s1-1c-11-plan-check-qa.md)): one blocker shared by both — a net judged caught with no control run — and QA's second, five plants that must pass with their plant; every finding dispositioned in v2's §10.
- **What the plan did not know at first** (§0):
  - the plant batches hold 413 plants, not 2,281 entries; 296 carry a plant, 117 are controls; 28 no longer apply at HEAD;
  - `mutate.py --batch` refuses a whole batch for one stale entry and never runs a test without its plant;
  - every new row brings an instrument and a planted proof, which run in PR CI's proofs job.
- **The sample behind §0 item 3** (seed 20261127; one `mutate.py --batch --timeout 300s` at 9b62eedf on the owner's machine; `counts: red 24, green 0, timeout 0, invalid 0`, wall 42 s): `W0-1.json#8`, `E1-drain-plants.json#6`, `E2-5-expect.json#11`, `A1-4a.json#0`, `PR3A-2-runtime.json#1`, `E1-drain-plants.json#8`, `W0-1.json#7`, `PR1-F4.json#6`, `PR1-F4.json#5`, `A2-C2.json#0`, `PR1-F2.json#3`, `E1-C7-G10-1-reverts.json#3`, `W0-3.json#5`, `E1-drain-plants.json#1`, `PR1-F2.json#4`, `A1-4a.json#9`, `E1-C7-G10-1-reverts.json#1`, `E2-5-expect.json#10`, `PR1-F6.json#0`, `W0-go.json#2`, `CD1-event-K2.json#14`, `E1-starvation-plants-2.json#0`, `W0-5.json#0`, `PR2A-3-recq.json#2` (each `docs/sprints/s1-1c-7-plants/<file>#<index>`, the population: find-text plants that apply once at HEAD, carry a plain `test` or `py`, and expect red at their new revision).

## Decisions at the gates

**Before the plan check — the owner, 2026-11-27:** the order stays the nets, then the names (asked why the refactoring had not started; three options, the recommendation kept); the low-hanging fruits first, which became W1's configuration nets.

**At G0 — the owner, 2026-11-27** ([decisions](decisions.md#owner-decisions-2026-11-27--s11c-11s-plan-check), 7–8): main green on 9b62eedf; lane C starts beside the design note; the integration branch pushed as it grows.


**The design (G1) — the owner, 2026-11-28** ([decisions](decisions.md#owner-decisions-2026-11-28--s11c-11s-design-g1); three answers, all as recommended): the seven plants on the removed `waiting` flag retired; one pure rule, `changes_from(spec, read)`, shared by the nightly and the PR check; the 117 controls listed under `retired`. The same day the owner cut every agent's time box to 10 minutes.
**The plan check — the owner, 2026-11-27** ([decisions](decisions.md#owner-decisions-2026-11-27--s11c-11s-plan-check); six answers, all as recommended): the lighter routine with one design note and blind reviews; the nets as a maintained live set with a control run and a T2 anchor check (2026-11-22's package A annotated); the macOS test job by a nightly tier; PR CI accepts the small growth; a bounded exception to testing.md rule 2 for the nets row; three green dispatched nightlies before each PR merges.

## Done-done

```
Sprint S1.1c-11 — the nightly nets · routine: lighter, with one design note and blind reviews · SP ≈ 10.5 → 13 · cap 2 weeks
Entry (G0)   ☑ card complete and approved (the plan check §12; the owner's answers)
             ☑ dependencies merged, main green (S1.1c-7 and #62 merged; main's CI on 9b62eedf green, the owner's report, 2026-11-27)
             ☑ fits the cap, lanes ≤ 8 days (§1: two waves of two lanes)
             ☑ plan check reviewed (architect, QA) and answered by the owner
             ☑ test material exists, or making it is an item (every proof driver is a lane item, §6–§7)
             ☑ `gate/current-sprint` set, the first commit (643423bb; the record opened after it, f54e3bf0)
Design (G1)  ☑ architecture findings resolved (the 10-minute review ran no the-fool pre-mortem; the plan check's did) ☑ QA testability findings resolved
             ☑ owner decisions recorded ☑ ADRs written for lasting decisions — none needed at G1 (the nets row's law is decided in decisions.md; ADR-0015 §2.2's instrument table is updated as the rows land)
Build (G2)   ☐ every lane at T2 ☐ T3 combine-check exit 0
             ☐ conformance cases for every construct shipped or changed — n/a (no construct)
             ☐ tests on the real code ☐ every breaker's red test committed
Review (G3)  ☐ architecture review of each PR's combined build: no drift
             ☐ QA review of each PR's combined build (the lighter routine; no separate break-it)
             ☐ every finding fixed, forwarded (owner consent for blockers) or rejected with reason
Verify (G4)  ☐ T4 strict-gate / CI exit 0, run complete ☐ three consecutive green dispatched nightlies per PR
             ☐ owner's check passed ☐ every acceptance line met by its named proof
Exit (G5)    ☐ two PRs, ≤ 100 commits each, merged by the owner
             ☐ main CI green on the merge commit; main's first scheduled nightly green (the owner reports)
             ☐ sprint record + five-line retro ☐ known issues ☐ sprint-plan §Status line
             ☐ documents reconciled (plan + reasons only) ☐ memory updated
             ☐ worktrees removed ☐ points and duration recorded
             ☐ the row closed in gate/sprints.json as in the plan table (the T2 pin; S1.1c-1)
```

## Proofs as made

*Each proof goes in as it is made (sprint model §10).*

**W2 begins** (2026-11-29). PR #63 (W1) merged to main at a0ea1afa; its branches and worktrees deleted (each `git cherry main` empty). `s1-1c-11/integration` re-cut from a0ea1afa for PR 2. The design note's v3 (§10) settles lane L's details; lane A's first job types eight `Stale` sites, `mutate.py:485` added to v2's seven.

**The confirming nightly and `pytests`' watchdog** ([decisions](decisions.md#owner-decisions-2026-11-28--s11c-11s-pr-1-review), 4–5). Run 46124883543 on 4b758d31, green in 14 m 40 s: `race-stress-playback` 847.0 s, `race-stress` 184.0 s, `race-stress-root` 64.2 s, `race-stress-partition` 16.2 s, `race-stress-inmemory` 2.4 s, `cpu` 31.0 s, `fuzz-parser` 616.0 s, `fuzz-decoder` 614.1 s, macOS `pytests` 418.6 s (a new slowest). f89cea09 (picked): `pytests`' `timeout_s` 1320 (3.15 × 418.6 s) and `RaceStressBudget.test_the_pytests_watchdog_is_at_least_3_x_its_slowest_macos_nightly_run` (red first on 1200: `1200 not greater than or equal to 1255.8`); the `test` job's cap 70 → 73 minutes in the three workflows. Proofs (coordinator): T2 exit 0 (run 20261128T084917Z-1c0fe8); the proofs job exit 0, 248.7 s, covered 44 (run 20261128T085327Z-bff720).

**PR 1's review and fix round.** Blind reviews of W1's combined build at dde50079 ([architecture](../reviews/s1-1c-11-pr1-architecture.md): no blocker, 2 should-fix, 4 later; [QA](../reviews/s1-1c-11-pr1-qa.md): no blocker, 3 should-fix, 5 later). The owner's three answers ([decisions](decisions.md#owner-decisions-2026-11-28--s11c-11s-pr-1-review)): a floor pin with more margin; `pytests` to 1200 s; every finding fixed now. The fix round on `s1-1c-11/w1-fixes`, picked:
- d0d3b68c — the floor pin (`SLOWEST_CI_S`, go timeout ≥ 3 × the slowest recorded CI run; red on a planted `--timeout=10m`: `600 not greater than or equal to 2929.2`), `race-stress-playback` `--timeout=55m` / `timeout_s` 3480, `pytests` `timeout_s` 1200 (the `test` job's cap 64 → 70 minutes in all three workflows), one package per race-stress row (red on a two-package row), the cpu pin's wording (WA-3), the CPU-count precondition (WQ-5);
- c60db4fc — every Go row's package arguments resolve in the repository (WA-1; red on a planted `./io/inmem`, naming the row and path);
- 953b43d4 — `NEEDS_HISTORY` equals the rows whose `gate/law.json` code closure calls `merge_base(` or `read_base(` (WA-5; derived `{aging, apidiff, lawdelta}`; red with `aging` dropped);
- 33014c6e — the cpu proof reads `test.cpu4.json` for a pass and `test.cpu1.json` for a fail (WQ-4; red with the second pass planted away);
- fd4e7586 — the `race-stress-inmemory` row's own `--repeat` and `--timeout`, read from the registry, reach go as `-count=20 -timeout 5m` (WQ-7, a unit test: the proof world keeps no go argv; red on an expected `6m`).

WQ-1 and WQ-8 are answered above in this record. One verification over the five (coordinator): T2 exit 0 (run 20261128T075402Z-fd48e4); the T4 lint job exit 0, aging PASS (run 20261128T075753Z-895819); the proofs job exit 0, 233.6 s, covered 44 (run 20261128T075809Z-31fbdb); `detect_changes` low, no process affected.

**W1's burn-in: three consecutive green nightlies on 163935ff** (decision 6), each dispatched on `s1-1c-11/integration`, none cancelled:

| Run | Wall | test (macOS) | race-stress-playback | race-stress | race-stress-root | cpu | fuzz-parser / -decoder | pytests (macOS) |
|---|---|---|---|---|---|---|---|---|
| A 46114653311 | 11 m 36 s | 4 m 21 s | 654.2 s | 179.8 s | 56.5 s | 29.8 s | 614.1 / 610.6 s | 236.7 s |
| B 46115572270 | 11 m 25 s | 7 m 14 s | 639.5 s | 228.5 s | 59.0 s | 37.7 s | 614.0 / 613.0 s | 400.4 s |
| C 46116481578 | 17 m 02 s | 5 m 51 s | 976.4 s | 229.0 s | 59.1 s | 30.7 s | 614.0 / 609.9 s | 319.0 s |

(Row times are the gate summary's; job walls include setup. The red run 46112427392 measured playback at 906.4 s.) **The budgets against N4's rule** (go `-timeout` ≥ 3 × the slowest CI run): `race-stress-playback`'s 28m was below it (slowest 16.3 min), so 30366d35 (picked) sets `--timeout=49m`, `timeout_s` 3120; T2 exit 0 (run 20261128T064400Z-624b92), the proofs job exit 0, covered 44 (run 20261128T064728Z-4b6e67). Every other new row is inside the rule. The macOS `pytests` row's 900 s watchdog is 2.25 × its slowest macOS run (400.4 s): a T2 budget the nightly inherits, outside N4's go-timeout rule, noted for the review. A widened timeout cannot turn the three green runs red, so the burn-in stands.

*The two small rows and the name map (PR 1's QA review, WQ-1 and WQ-8):* `race-stress-inmemory` ran 17.7, 2.6, 2.4 and 2.4 s and `race-stress-partition` 20.4, 16.0, 21.9 and 20.9 s in runs 46112427392, A, B and C (the gate summary's row times), both against 5m. The design note's N4.1 names for counter-examples (19) and (20) map to the built tests: `test_a_test_failing_only_at_cpu_1_is_red_naming_cpu_1` → `Cpu.test_a_test_failing_only_at_one_proc_fails_naming_cpu_1_and_the_unit_row_passes_it` (`gate/runner/tests/test_rows_go.py`) and the driver `test_cpu_planted.CpuPlanted.test_the_cpu_row_names_a_test_that_fails_only_at_one_cpu`; `test_a_test_failing_only_at_cpu_4_is_red_naming_cpu_4` → `Cpu.test_a_test_failing_only_at_four_procs_fails_naming_cpu_4`.

**W1's first burn-in nightly, red** (run 46112427392 on 1017a0d0, dispatched 05:30Z, 16 minutes): every new job green — `test` on macOS 6 m 48 s, `race-stress-playback` 15 m 22 s, `race-stress` 2 m 43 s, `race-stress-root` 1 m 23 s, `race-stress-inmemory` 32 s, `race-stress-partition` 33 s, `cpu` 48 s, `fuzz-parser` and `fuzz-decoder` about 10 m 30 s each — but the nightly `lint` job red: `aging: smells.json: no merge base with origin/main or main`. Cause: that job kept the one-commit checkout, which on a dispatched branch has no `origin/main` (on main's scheduled run HEAD is `origin/main`, so it never showed). **Fix** 989c0118 (picked): `aging` joins `NEEDS_HISTORY`, so its job checks out the full history; `nightly.yml`'s lint job gains `fetch-depth: 0`. Red first: `test_every_merge_base_row_checks_out_history_in_its_job_only` and `test_the_nightly_job_running_aging_checks_out_mains_history`; `test_generate` 32 OK after. Proofs (coordinator): T2 exit 0 (run 20261128T054824Z-5d295b); the proofs job exit 0, 230.0 s, covered 44 (run 20261128T055635Z-6f0493). A first proofs run (20261128T055200Z-78d34d) was red in two drivers with `parity: could not run …/python3.15: Operation not permitted`: the coordinator had started it with a shell `&` that outlived its tool call, and the OS refused the orphaned process's exec; launched as a managed background run it passed. The burn-in's count restarts.

**The darwin demonstration** (design note N6.5; scratch branch `s1-1c-11/darwin-demo` at dc87545b, one test `TestDarwinDemo` in `internal/clock` failing only when `runtime.GOOS == "darwin"`; run 46112477166): the nightly `test` job ran on `macos-26-arm64` and its `unit` row was red, `exit 1: github.com/vorsar/cep/internal/clock: TestDarwinDemo`; the ubuntu `cpu` job, which runs `./internal/...` (covered 13), passed the same test. The scratch branch was deleted, local and remote, after the run. (The scratch commit skipped the commit hook by mistake; `gofmt -l` and `go vet` on it were clean.)

**Lane M2, the nightly test job on macOS** (43dab1fb on `s1-1c-11/lane-m`, picked): the nine `test` rows gain `nightly` in `gate/registry.json` and `gate/law.json` (`unit`, `coverage-inclusion`, `pytests`, `semantics`, `conformance`, `baseline` → T2–T4 + nightly; `differential`, `notbuilt`, `tripwire` → T4 + nightly); `nightly.yml` gains a `test:` job on `macos-latest`, cap 64 minutes; `gate.yml` and `canary.yml` unchanged. Red first: `test_the_nightly_test_job_runs_on_macos_and_the_t4_test_job_on_linux` over the real registry (`[] != ['unit', …]`; `KeyError: 'test'`). N6.4's summary case (`test_a_nightly_test_job_that_uploaded_nothing_reads_missing_on_every_test_row`) pins existing behaviour, so the coordinator proved it can fail: `mutate.py --file gate/runner/summarize.py --find 'word, ms = "FAIL", 0' --replace 'word, ms = "PASS", 0' --py …` → `outcome: red` at 43dab1fb. Proofs (coordinator): T2 exit 0 (run 20261128T052249Z-757d1c); the proofs job alone exit 0, 228.0 s, covered 44 (run 20261128T052617Z-8d2182). W1's build is complete; the burn-in and the darwin demonstration follow.

**Lane M1, runners by tier and job, and the nightly concurrency group per ref** (86be4e75 on `s1-1c-11/lane-m`, picked): `gate/ci/generate.py`'s `RUNNERS` keyed by `(tier, job)` with `runner(tier, job)` — `("T4", "determinism-macos")` and `("nightly", "test")` on `macos-latest`, the rest on ubuntu; the nightly's group `nightly-${{ github.ref }}`; `nightly.yml` changes by that one line. GitNexus `impact` on `_job` before the edit: HIGH (callers `_jobs` → `render`, `render_canary` → `targets`). Red first: `test_runners_are_keyed_by_tier_and_job` (`'ubuntu-latest' != 'macos-latest'`) and `test_the_nightly_concurrency_group_carries_the_ref`. Proofs (coordinator): T2 exit 0 (run 20261128T051210Z-2eb57b); the proofs job alone exit 0, 225.4 s, covered 44 (run 20261128T051547Z-2199bb), the ci-fresh driver included.

**Lane C7, `race-stress-playback`** (c9879cb1 on `s1-1c-11/lane-c`, picked): `./internal/playback` under the race detector at night, `--repeat=20 --timeout=28m`, `timeout_s` 1860 (a 49-minute job), in a job of its own; measured locally on an idle machine `go test -race -count=1 ./internal/playback` 25.742 s (27.275 s wall); R = min(20, the largest with 3 × R × 0.4546 + 3 ≤ 57) = 20, N = ceil(3 × 20 × 0.4546) = 28; budget pin (red first: the row not found), law instrument, driver `test_racestress_playback_planted.py` (red on the planted race, `TestCount` run 20 times); the proofs row wants 44. Proofs (coordinator): T2 exit 0 (run 20261128T050236Z-6eac67); the proofs job alone exit 0, 230.4 s, covered 44 (run 20261128T050608Z-2c3745). The proofs job's wall stays 228–256 s across lane C (248.3 s before it). Lane C's rows are all in; their budgets are re-measured on the CI runner in the burn-in.

**Lane C6, `race-stress-root`** (00ccd942 on `s1-1c-11/lane-c`, picked): the root package `.` under the race detector at night, `--repeat=20 --timeout=5m`, `timeout_s` 480, in a job of its own; measured locally `go test -race -count=3 .` 8.827 s (10.03 s wall), extrapolated about 67 s at 20; budget pin (red first: the row not found), law instrument, driver `test_racestress_root_planted.py` (the world's root holds only `go.mod`, so the racy files are its root package; red as `exit 1: github.com/vorsar/cep/gate/proofs: TestCount`, run 20 times); the proofs row wants 43. Proofs (coordinator): T2 exit 0 (run 20261128T045225Z-69ce36); the proofs job alone exit 0, 227.9 s, covered 43 (run 20261128T045611Z-9cd62b).

**Lane C5, `race-stress-partition`** (ef098020 on `s1-1c-11/lane-c`, picked): `./internal/partition` under the race detector at night, `--repeat=20 --timeout=5m`, `timeout_s` 480, in a job of its own; measured locally `go test -race -count=3 ./internal/partition` 3.156 s (3.92 s wall), extrapolated about 26 s at 20; budget pin (red first: the row not found), law instrument, driver `test_racestress_partition_planted.py` (red on the planted race, `TestCount` run 20 times); the proofs row wants 42. Proofs (coordinator): T2 exit 0 (run 20261128T044247Z-d4bf8e); the proofs job alone exit 0, 233.0 s, covered 42 (run 20261128T044617Z-26978a).

**Lane C4, `race-stress-inmemory`** (dc4cad40 on `s1-1c-11/lane-c`, picked): `./io/inmemory` under the race detector at night, `--repeat=20 --timeout=5m`, `timeout_s` 480, in a job of its own; measured locally `go test -race -count=3 ./io/inmemory` 1.844 s (3.25 s wall with the build, go1.27.4 darwin/arm64), extrapolated 12.3 s at 20; its budget pin (red first: the row not found), law instrument and driver `test_racestress_inmemory_planted.py` (red on the planted race, `TestCount` run 20 times); the proofs row wants 41. Proofs (coordinator): T2 exit 0 (run 20261128T043317Z-0c1597); the proofs job alone exit 0, 231.5 s, covered 41 (run 20261128T043654Z-a79db7). CI budgets are re-measured in the burn-in.

**Lane C3, the `cpu` row registered** (d28db5fe on `s1-1c-11/lane-c`, picked): a nightly row of its own (`timeout_s` 2040 = 2 × (15 min + 60 s) + 120 s, pinned), its law instrument (`code` checked by `CodeClosure`), and `test_cpu_planted.py` (counter-example 20: a test failing only at `GOMAXPROCS(0) == 1` is red as `exit 1: -cpu 1: …: TestPlantedOnlyAtOneCPU`, with no `-cpu 4` line); the proofs row wants 40. Red first: the budget pin before the row existed (`'cpu' not found`); the driver against a plant that never fails (`['GATE PASSED', 'exit: 0'] != ['GATE FAILED', 'exit: 1']`). Proofs (coordinator): T2 exit 0 (run 20261128T042318Z-94dc57); the proofs job alone exit 0, 232.0 s, covered 40 (run 20261128T042648Z-5a5932); the diff adds one budget method to `test_rows_go.py` and nothing else (the graph's "Race touched" is a line shift against main's index).

**Lane C2, the nightly job split** (06338292 on `s1-1c-11/lane-c`, picked): `fuzz-parser`, `fuzz-decoder` and `race-stress` each in a nightly job of their own (caps 29, 29 and 47 minutes, replacing the one 83-minute `nightly` job); the three drivers assert their row's own job; `race.py`'s docstring follows; only `nightly.yml` regenerated. Red first: `test_fuzz_parser_planted` against the old registry, `FileNotFoundError … records/fuzz-parser/parity.json`. Proofs (coordinator): T2 exit 0 (run 20261128T040954Z-b214d9); the proofs job alone exit 0, 256.4 s, covered 39 (run 20261128T041439Z-df906b), all three drivers included; `detect_changes` low, no process affected.

**The design note** ([s1-1c-11-design.md](s1-1c-11-design.md)): v1 (db8521c5) by a fresh `refactoring-specialist` within the owner's 10-minute deadline — 417 entries classified (117 controls, 264 live nets, 16 retired, 20 stale for lane A), the anchor check measured at 0.05 s on the real set; blind reviews ([architecture](../reviews/s1-1c-11-design-architecture.md), [QA](../reviews/s1-1c-11-design-qa.md)), one blocker shared (the control's timeout); v2 (f97d5f9c) folds every finding and the owner's three G1 answers. The coordinator checked v1's `mutate.py` names and lines (`entry` :561, `changes_of` :497, `Worktrees` :767, `check_compiled` :853, `run_one` :930) and G2-15's staleness (its find text `S1.1c-7\n` left `gate/current-sprint` at 643423bb).

**Lane C, first commit** (cdd3770e on `s1-1c-11/lane-c`, picked onto the integration branch): `race.py --timeout=Nm` (a per-row go timeout; 25m stays the stress default) and the `cpu` row module (`go test -cpu=1`, then `-cpu=4`, each failure line naming its value), with 15 and 9 tests. Red first: 20 failures with `cpu.py` present and `race.py` unchanged (the 15 timeout tests on the old usage line, 5 budget pins on unregistered rows). Proofs: `test_rows_go` 61 tests OK (coordinator's re-run); T2 exit 0 on cdd3770e (run 20261128T035634Z-a91197), so the unregistered `cpu.py` passes the law checks. The proofs job before lane C: 248.3 s, exit 0 (run 20261128T034643Z-82c747). Stopped at the owner's 10-minute deadline (2026-11-28) with the four new race-stress rows, the cpu row's registry and law entries, the job split and the proof drivers not yet built.
