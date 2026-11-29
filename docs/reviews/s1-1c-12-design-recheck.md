# S1.1c-12 design — re-check of the note v2

*A narrow blind re-check of the rename-proof design note v2 against the eleven blockers of the two design reviews, by a fresh `qa-expert` agent that wrote neither; its bypasses were run as code. Each finding's disposition is in [the design note](../sprints/s1-1c-12-design.md)'s opening tables (v2 to v4). The report is as the agent gave it; paths are repo-relative and scratch paths are left out.*

`main` @ 798a92f5. I checked facts with git grep and ran each bypass before and after (`scratchpad/recheck-nr/`). There are 6 new blockers.

- DA-1: closed. Rule 5 now applies at any depth (:302), and every transitive importer is compared (:284). Bypass: none found; `gate/proofs` Go imports no main-module package. Tests: `TestRenamedFieldOntoDeeperPromotedNameRefused`, `TestRenamedCaptureInUnchangedPackageUnequal`.
- DA-2: closed as stated (:304). Bypass: NR-1. Test: `TestRenamedNewNameSatisfiesModuleInterfaceRefused`.
- DA-3: closed as stated (:349). Bypass: NR-2. Tests: `TestRenamedLiteralEscapeRunRefused`, `…FormatVerbRunRefused`.
- DA-4: closed. (b) is marked at :386; (a) only at :17 and :690. §2.4a's own text (:294) says only "narrower"; add the departure line there.
- DA-5: closed (:525-551). Bypass: none found. One gap: check 2 compares ids and names, not dispositions, so a sidecar `rename` on a row the table rejects passes. Test: `test_unknown_disposition_is_named`.
- DQ-1: closed; the same as DA-2.
- DQ-2: closed as stated (:121, :124, :351). Bypass: NR-3. Tests: `TestRenamedCheckedSourceFileRefused`, `TestRenamedKeptPatchObjectRefused`.
- DQ-3: closed as stated (:473). Bypass: NR-4. Test: `test_class_private_attribute_read_through_dict_is_refused`.
- DQ-4: closed as stated (:485). Bypass: NR-5. Test: `test_subclass_method_reached_by_base_getattr_is_refused`.
- DQ-5: partly. The excepthook is covered for `main` only, not for threads (:483). Bypass: NR-6. Test: `test_exception_reaching_traceback_print_is_refused`.
- DQ-6: partly. Rule G is per object (:380), but ledger check 4 (:548) names no type check, so G6-40 can still fail there. Bypass: none found (exit 1, not 0). Test: `TestRenamedGoldenSameSpelledOtherObjectEqual`; no ledger test of that shape.

**NR-1 — blocker. Renaming an interface method makes an unlinked type newly satisfy the interface.** Rule 6 checks only renamed or linked receivers, and step 3 (:329) links only types that have the old name. Construction: `Labeler{Label()}`, `T.Label`, an unlinked `U.Name`, and `v.(Labeler)` in `describe`. Map: `Labeler.Label→Name`, `T.Label→Name`. The keys are equal, so the proof exits 0, but the output goes from `t other` to `t u`. **Fix:** compare each such interface's satisfying types over every module type. Add `TestRenamedInterfaceMethodOntoUnlinkedTypesMethodRefused`.

**NR-2 — blocker. The %-verb guard covers only flags and width.** Under the pair `d→delay`, `"%[1]d"`→`"%[1]delay"` passes, and the output goes from `5` to `5elay`. In Python, `"%(k)s"`→`"%(k)step"` changes `v` to `vtep`. The leftover scan flags both strings. **Fix:** parse whole directives and refuse a differing run inside one; a Python `(key)` is the only exception. Add `TestRenamedLiteralArgIndexVerbRunRefused` and `test_literal_percent_mapping_type_run_is_refused`.

**NR-3 — blocker. The lookup refusal (:351) only checks a string written inside the call.** A kept `NAME = "restart"` is passed on as `patch.object(gitnexus_reindex, NAME, create=True)`, and the proof does not refuse it. The test patches a dummy, so the real code runs. **Fix:** treat `patch.object`, `patch.multiple`, `attrgetter` and `methodcaller` as lookups, and refuse a kept string that reaches one through a name. Add `test_kept_string_reaching_patch_object_through_a_name_is_refused`.

**NR-4 — blocker. Extension (a) constrains only `self` and `x = C(…)`.** With `def make(w): return C(w)`, another module can run `json.dumps(vars(make("a")))` without ever naming C. The rename `why→reason` exits 0, and the JSON key changes. **Fix:** every `C(…)` must be bound to such an `x`. Add `test_instance_returned_unbound_refuses_class_private_rename`.

**NR-5 — blocker. Computed-name reach (:485) is tested only against the old spelling.** The rename `Sub.handle_x→do_x` sits beside `getattr(self, "do_"+k, None)`, and `run("x")` goes from `none` to `handled`. **Fix:** test both spellings. Add `test_rename_onto_getattr_pattern_is_refused`.

**NR-6 — blocker. Two printers are missed (:483).** (a) `threading.excepthook` prints the class of an exception that escapes a thread target; `scheduler.py:221/274/383` starts three. (b) "Caught first" ranges over `raise <Class>(…)` sites, so `raise err` passes vacuously. **Fix:** treat thread targets as `main`s, and count every raise. Add `test_exception_escaping_thread_target_is_refused` and `test_exception_raised_through_a_variable_is_refused`.
