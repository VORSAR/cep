# S1.1c-12 design — QA review

*The blind QA review of S1.1c-12's three W0 design documents (the naming guide, the rename table, the rename-proof design note v1), by a fresh `qa-expert` agent, blind to the architecture review. Each finding's disposition is in [the design note](../sprints/s1-1c-12-design.md)'s opening tables (v2 to v4). The report is as the agent gave it; paths are repo-relative and scratch paths are left out.*

6 blockers, 8 should-fix, 2 later. What I re-derived: the 15 seeded rows, checked against `main` @ 798a92f5 (Go reach with the refs tool, Python reach with git grep and ast); the 30 seeded new names; the six public rows against `api/exports.golden`; the table's summary counts. Seeds: `random.Random(20261129).sample` of the 230 ids in survey order gave G5-6, G5-109, G5-173, G5-76, G5-41, G6-30, G5-12, G5-102, G5-79, G5-185, G6-8, G6-24, G5-50, G5-161, G5-7. The same seed over the 515 distinct (row, new name) pairs in the Old -> new column gave the 30 names. Limit: I did not load the the-fool skill (time box). Its pre-mortem story is DQ-1, DQ-3, DQ-4 and DQ-5: a "rename" exits 0 and still changes behaviour. The other story is that the proof refuses a recommended row (G6-40, G5-7, G5-41) only in W3. See DQ-2 and DQ-6.

## Findings

**DQ-1: blocker. A new method name can make a type newly satisfy a *module* interface, and no rule refuses it and no compare sees it.** P2 (proof-note.md:256) links only interfaces that have the *old* name M. Edge rule (a) (:259) checks the old or new name only against interfaces declared *outside* the module. Construction: `type Labeler interface{ Label() string }`, `func describe(v any) string { if l, ok := v.(Labeler); ok { return l.Label() }; return "other" }`, `func (T) Name() string`, with the map `T.Name -> Label` and every call site renamed. Every identifier keeps its object, so the canonical forms are equal and the proof exits 0. Yet `describe(T{})` changes from "other" to T's label. Rule 5 of §2.4a (:232) checks only T's own and promoted members. No §6 test covers this. **Fix:** before the compare, compute (concrete type, module interface) satisfaction by key on both sides (`types.Implements` on T and *T, including embedders that promote the member) and refuse on any difference (exit 2, naming the pair). Add `TestRenamedNewNameSatisfiesModuleInterfaceRefused` and `TestRenamedNewNameLosesModuleInterfaceRefused`.

**DQ-2: blocker. `checked` exempts a whole file, any kind of file, and it is the only way to keep a same-spelled string, so it hides stale strings that do name the object.** No map key exists for "an occurrence the row keeps". §2.10 (:315) says "the row's couplings name as kept (none planned)", but §1.2 has no such field. Loader rule 11 (:87) does not limit `checked` to documents. Two rows in the sample cannot pass any other way:
- G5-41: `"restart"` at gate/hooks/tests/test_gitnexus_reindex.py:298 and :305 sits in a module that references `gitnexus_reindex.restart`.
- G5-7: `"id"` sits inside the very functions whose `id` local is renamed: knownissues.py:183 (`check`), law.py:722 twice (`_delta_law`), aging.py:107 (`aged`) and rows/aging.py:80 (`main`). I measured these with ast. The `#local` string needle scans exactly these functions (§2.10, §3.6 "Strings").

Once such a file is in `checked`, the scan also misses a stale `mock.patch.object(gitnexus_reindex, "restart", create=True)` or `getattr(mod, "restart", None)`. That patch would now create a dummy and the real `terminate_claude_mcp_servers` would run, and the proof still exits 0. **Fix:**
- Add a map key `kept: [{file, line, text}]`, one entry per occurrence, checked to be unchanged and to lie inside one string token.
- Make the loader refuse `.go`, `.py` and `.json` paths in `checked`, so it covers documents only.
- Tests: `TestRenamedKeptStringEqual`, `TestRenamedCheckedSourceFileRefused`, and the Python twins.

**DQ-3: blocker. Extension (a), the class-private attribute rule, lets an attribute name escape as data.** Its conditions (proof-note.md:392) forbid passing, returning, storing or capturing `self` or `x`. They do not forbid `self.__dict__`, `vars(self)`, `__slots__`, formatting `self` in an f-string or `print`, `copy`/`pickle`, or a bound method that escapes. Construction: inside C, `def dump(self): return json.dumps(self.__dict__)`, with the map `C.why -> reason`. Every access is `self.why` and `self` is never passed, so the rule allows it, the compare is equal and the proof exits 0. The JSON key changes. **Fix:** require every use of `self` or `x` to be `self.<attr>` or a call of C's own method on it, and refuse on any other use. Test: `test_class_private_attribute_read_through_dict_is_refused`.

**DQ-4: blocker. The computed-name narrowing maps a `self` receiver to "that class's members" only, so a base class that dispatches by name misses its subclasses.** See §3.6, :404. Construction: `class Base: def run(self, k): return getattr(self, "do_" + k)()` and `class Sub(Base): def do_x(self): ...`, with the map `Sub.do_x -> handle_x`. Base has no member that starts with `do_`, so nothing is refused, the canonical forms are equal and the proof exits 0. `run("x")` now raises. **Fix:** for `self`/`cls` in a method of C, the reach is the members of C, its repo bases and every repo subclass. Test: `test_subclass_method_reached_by_base_getattr_is_refused`.

**DQ-5: blocker. The printed-class-name rule misses printers that exist in this tree.** It knows only `type(e).__name__`, `__qualname__`, `repr`, `!r` and `%r` (proof-note.md:402-403). It misses:
- `traceback.print_exc()` at gate/runner/pyshim.py:65 (it prints the class of `ImportFailed` and of its cause)
- unittest's `_exc_info_to_string` at gate/runner/stress.py:111
- `logging.exception`
- the default excepthook on an exception that nobody catches
- `e.__class__.__name__`
- `str()` or an f-string of a list or tuple that holds exceptions, which prints each one's repr

Renaming an exception class that reaches any of these changes text a user sees, and the proof exits 0. **Fix:** add these printers to the rule, treat formatting a container as repr of its elements, and treat a class that can propagate out of `main` as printed. Tests: `test_exception_reaching_traceback_print_is_refused` and `test_exceptions_in_a_formatted_list_are_refused`.

**DQ-6: blocker. Rule G (golden) and `renameledger` check 3 project the golden by whole-word spelling, so G6-40, a recommended public row, can never pass.** 17 golden lines outside G6-40's ten spell `String`, `Int`, `Float`, `Bool`, `Timestamp`, `Duration` or `Object` as other objects:
- the `reader.*` method entries, :106-114
- the `RowReader` methods, :148-154
- `TickEvery time.Duration`, :18
- the `Timestamp int64` fields, :143 and :190

Whole-word projection rewrites all of them, so a correct commit exits 1. The note also says an over-substitution "shows as a difference from the regenerated file in check (1)" (:299). That is wrong: check (1) compares the committed golden with the regenerated one and never sees the projection. A second gap: rule G does not say whether `#local` pairs are applied. G6-2 renames the receiver `h -> in`, which golden :57-58 spell. **Fix:** project by object, not by spelling. Either run apipartition on the before tree with the map applied, or rewrite only an entry's `<ident>` when that entry's declaration is mapped, and only those signature identifiers whose type-checked object is mapped (locals only inside their own entry). Add tests `TestRenamedGoldenSameSpelledOtherObjectEqual` (the G6-40 shape) and `TestRenamedGoldenReceiverRenameEqual`.

**DQ-7: should-fix. The worked example in §1.2 is a map the proof refuses.** Its `edits` (proof-note.md:44-46) rewrite g2-120's `file` (`sync.go -> stepper.go`) and the registry value `io -> cepio`, and the path forms P already make both changes. §2.9 applies P first, so each `from` is no longer found (exit 2). The token rule also refuses the path edit, because `sync -> stepper` is not a pair in the map. `valid/edits.json` ("the §1.2 edits") will load and teach lanes to write maps that get refused. **Fix:** remove those two entries from the example. Add a refusal, `edits[<i>]: the path forms already make this change`, with an invalid fixture and a rule-N test.

**DQ-8: should-fix. The string needle's third scope, "the files the table row lists under couplings" (§2.10, :310), has no way into the tool.** The tool reads only the map, the before revision and the after revision (§2.1, §2.13), and the map has no couplings key. As written, that scope is silently empty, so a proof driver or law file that quotes a name which is not distinctive is never scanned. **Fix:** add `scan: [path]` to the map, filled from the row's couplings and checked by `renameledger` against the table. Or specify that the adapter parses the table. Test: `TestRenamedLeftInCouplingFileRefused`.

**DQ-9: should-fix. §3.6's second bullet, as written, refuses rows that the note and the table call provable, and P4's "upper bounds" are not upper bounds.** The rule: any module that formats `repr`, `!r` or `%r` of a non-except value refuses every class that module refers to.
- gate/runner/rows/vulns.py formats `!r` of plain strings at :241, :246, :254 and :265, and it refers to `gomods.Failed`. So G5-50 is refused, yet its row says "provable".
- gate/runner/main.py and gate/runner/scheduler.py also format `!r`. So G5-69 `Deps` and G5-86 `_Done` are refused, yet §3.6 gives them as allowed examples.
- meas/p4.py:63 counts only `__name__` and `__qualname__` (12 modules). 35 production modules (64 with tests) format `!r`, `repr` or `%r`, so 11/37 undercounts this arm.

**Fix:** limit the arm to values whose bound or annotated type can be the class (a `str` cannot be), and re-measure with every printer arm before G1.

**DQ-10: should-fix. Net `replace` text and patch `+` lines are checked only by the token rule, and it matches pairs by spelling, not by object, so a mutant can be re-anchored onto the wrong object.** G5-1 maps two objects spelled `what`: `row.what -> ownerLabel` and `row.put#what -> setterName`. An edit to G2-2-type's `replace` that turns the parameter's `what` into `ownerLabel` passes the token rule (:295) and nothing ties it to the source (:298). The mutant then no longer plants the decided fault; if it fails to build, the net may read as caught. **Fix:** prove the mutant pair as a rename. Apply the before mutation to the before source and the after mutation to the after source, run the core with the same map, and require them equal. Test: `TestRenamedNetMutantOntoSameSpelledObjectUnequal`.

**DQ-11: should-fix. §6 has no named test for a number of refusals and loader messages.**
- §2.12: `<pkg> has no object` (item 2); type alias (item 6); `reorders package initialisation` (item 7); `packages[<i>]: <to> already exists` (item 8); `the map is not in the commit` (item 10).
- §2.9: an added or deleted path with no pairing; rule T "neither compared nor listed"; rule R "not what <test> writes"; rule J `edits ... not found`; rule N `listed but ... unchanged`.
- P7: the `fmt` `%+v`/`%#v`/`%T` row, and the "other reflect/gob/xml/template import" row.
- P2(a): a type that gains an outside interface under the new name (`T.Foo -> Write`).
- Loader fixtures: `<k> must be a string`; `@01`; `files` with `from = to` or a different extension; nested `packages`; nets edit without net/field; pointer edit naming net; empty `text` test or why; a nets `text` entry with a flag.
- `renameledger`: unknown disposition; rejected without a reason; map `commit` that is not the subject; one passing case for each closed-list kind.
- The shared Python/Go `others/` fixture set lists no cases.

**Fix:** add each one to §6 as a named test with its exit code. Each needs a green twin, per the retro rule of a green case in every row's driver.

**DQ-12: should-fix. The wave counts in the table summary do not match the rows.** By the wave column the rows give W1 5, W2 175, W3 40 and none 10. The summary says 5, 172, 42 and 11. The disposition summary itself (forward 5 + rejected 4 + gone 1) gives none = 10. `renameledger --through` reads this column. **Fix:** regenerate the summary from the rows.

**DQ-13: should-fix. Rows still argue from first-draft rules that the note has replaced.** G5-79 is split into two commits only because "the whole-word substitution would rewrite" the 12 `runs` lines in nets.json. §2.9 no longer substitutes. 10 rows cite substitution and 14 rows say "proof would refuse". G5-7 asks for key forms (`check#<listcomp>`, `main#<lambda>`) that §1.2 and §3.3 replace with `<func>#id@<k>`. **Fix:** re-decide each of these rows under the note's rules before G1 (open point 6), and drop the G5-79 split unless a reason remains.

**DQ-14: should-fix. Three of the 30 sampled names are weak under the guide.**
- G5-67 `golangci.covered#data -> testdata_files` holds a count (`count = data = 0`, gate/runner/golangci.py:281). That breaks rule 10 (numbers carry units) and rule 7 (it reads as a list). Use `testdata_file_count`.
- G5-81 `smells.judge#pinned -> undroppable` names a `set[Key]` (gate/runner/rows/smells.py:299) with an adjective. Rule 1 says values are nouns. Use `undroppable_keys`.
- G5-28 `Sorted -> PinsAndBreaks` names a type after its two fields, not what it is (rule 1). This one is borderline. Something like `TriageResult` would read better beside `triage.classify`.

The other 27 hold.

**DQ-15: later. Small gaps in reach and couplings in the sample.** G5-76's list of other `_named` definitions misses gate/runner/vulndb.py:364. G6-30's reach ("21 + 8 refs") leaves out `Driver.sync`'s 15 refs. **Fix:** add both.

**DQ-16: later. Example functions are not covered.** A rename of an identifier that an `Example<Ident>` function names breaks `go vet` and forces a test rename. None exists today (only `Example_embed` and archcheck's `ExampleX`). **Fix:** refuse a rename whose old name is named by an `Example…` function, and add one test.

Re-derived, all correct against the code:
- **Sampled rows, reach and status.** G5-6, G5-109, G5-173, G5-12, G5-102, G5-185, G6-8, G6-24 and G5-161 are right. G6-30 is right too (all 7 named tests exist, and g2-120 is the only non-doc reference to the path).
- **Sampled rows, reach correct, other findings filed.** G5-76 and G6-30 (DQ-15), G5-41 and G5-7 (DQ-2), G5-79 (DQ-13) and G5-50 (DQ-9).
- **Public rows against the golden.** G6-1 :11 and :52 (refs 3 and 1). G6-2 :3, :55, :57 and :58 (refs 8 and 2). G6-4 :1-10 and :71 (26 refs). G6-39 :197 (43 refs). G6-40 has exactly ten lines (125-128, 133-135, 140, 179-180), with refs 6, 4, 3, 4, 4, 3, 4, 3, 20 and 3. G6-41 :96 and :182 (2 refs).
- **Disposition counts.** 204 / 8 / 6 / 2 / 5 / 4 / 1 = 230, and 26 renames with a forward.

## The proof note's open points

1. Yes, measure it in TG's and TP's first commit, on G5-7, G5-27, G6-18 and G5-41. Handle the noise with per-occurrence `kept` entries (DQ-2), not by splitting rows; keep the ceiling only as an alarm.
2. Yes, give it a departures row and put it to the owner. Add DQ-1's satisfaction check first, because the scope rule alone is not a complete reading of Appendix A's "no binding changes".
3. List linked objects explicitly in the map, and have the proof refuse a map that leaves one out (case 8 becomes exit 2). Then the table, the maps and `renameledger` check 2 all see the same set.
4. Refuse outright now, and model it only when a Python test first regenerates a file.
5. Pin the sort key in TG's first test. Also replace whole-word projection with projection by object (DQ-6), or G6-40 cannot pass.
6. Yes, before G1, with every printer arm (repr, `!r`, `%r`, traceback, logging) counted (DQ-9), and send the corrected count to the owner.
7. Keep explicit `edits`. Have the table writers emit candidate edits with each row's couplings (the proof checks them anyway), and close the mutant gap (DQ-10).
8. Keep Markdown in the distinctive scan. A live doc that names a renamed object is exactly what should be caught. `checked` (documents only) and `kept` cover the closed records.
9. Accept it. The lanes report each such refusal with its call path, and the count goes to the owner.
