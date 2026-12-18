# S1.1c-13's Python proof tools — blind architecture review

*The blind architecture review of the gate's Python proof tools on `main` @ 3bccc08e1, 2026-12-18, by a fresh reviewer: the Python move proof (`gate/bench/renamecheck.py` and its `rename_*` modules), the test-list proof (`gate/bench/testlist.py`) and the `testreach` row (`gate/runner/testreach*.py`). Each finding's end is in [the findings list](../sprints/s1-1c-13-findings.md#ar--the-python-proof-tools-architecture-review) and the owner's answers on them in [decisions](../sprints/decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), "The Python proof tools after the architecture review".*

One blocker, 4 should-fix, 5 later.

**Verdict:** the overall shape holds. The move groups refuse anything they cannot judge (missing compares, unparsed sides, non-UTF-8; any exception leads to exit 2), the reach rule runs on both sides of every commit, and the allowlist comes from the proof's own tree. The past-site table is pinned to exact texts and is dormant on `main`. One blocker: the load-time file-read rule misses the unbound form of the `pathlib.Path` methods, though the owner's 2026-12-18 ruling (5) names them. Two rulings are unevenly enforced or not recorded on `main`. The rest is structure and debt.

## Findings

AR-1 blocker: gate/runner/testreach_loading.py:97-106 (`METHODS`), :146-156 (`_pure`), :361-364 (`_named_call`)
  The load-time rule misses reads of the file system written as unbound `Path` calls. `METHODS`, the global list of "methods with no effect", holds `exists`, `glob`, `is_dir`, `is_file`, `iterdir`, `read_bytes`, `read_text`, `resolve` and `rglob`, the same names as `FILE_METHODS`. `_method` checks `FILE_METHODS`, but a dotted call goes to `_named_call`, which checks only `READS_FILES` and then `_pure`. `_pure` accepts "<a `PURE` class>.<a name in `METHODS`>".
  So `X = pathlib.Path.read_text(pathlib.Path("gate/registry.json"))` and `pathlib.Path.exists(...)` at module level give no finding, while `pathlib.Path(...).read_text()` is refused. Checked by calling `testreach.findings` on in-memory text; no file was written.
  This contradicts the 2026-12-18 ruling (5), "the reads of pathlib.Path and the like are refused at module load". `rename_reach.Ground` relies on the rule for "loading a test module only binds names", so a move proof could accept this shape. No such site is in the tree.
  Fix (test first): in `_pure` (or `_named_call`), refuse a name whose last part is in `FILE_METHODS` unless the receiver is known to be no path. Better, split `METHODS` into lists per type (str/bytes, datetime, the pure `Path` methods), so a name allowed for one type is not allowed for all. Add a list test that fails when `METHODS` and `FILE_METHODS` overlap without a guard.

AR-2 should-fix: testreach_loading.py:72-90 (the `PURE` comment and `PURE_MODULES`), `METHODS` (`now`, `today`, `time`)
  Reading the clock at load is judged unevenly. The code refuses "what the moment is": `time.time()`, `uuid.uuid4()` and `timeit.default_timer()` at load all give "has an effect as the module loads". `datetime.datetime.now()` and `datetime.date.today()` pass, because `datetime` is a `PURE` module and `now` and `today` are in `METHODS` (checked as for AR-1).
  The records disagree too. 74da3e7fb says the moment stays refused. The owner's 2026-12-18 answer (4) says the fix accepts `timeit.default_timer` as it loads, but the code accepts it only under clause 3 (`FINDERS_ALLOWED`), and clause 5 still refuses it at load. The review's brief read it as "may read the machine and clock", which matches neither.
  Fix: ask the owner one question (is the clock allowed at load?), then make the lists agree: either take `now`, `today` and `utcnow` out of the `datetime` path, or add the clock functions to `PURE`. One test per form.

AR-3 should-fix: docs/sprints/decisions.md on `main`; rename_reach.py:82-89
  The rulings the code now enforces are not on `main`: no file-system reads at load; past sites pinned to exact texts; `pickle`, `inspect.signature` and `random.Random` kept refused as limits. They are only on the unmerged branch `docs/s1-1c-13-close-out` (#114; 3146db942, the 2026-12-18 entries); `main`'s decisions.md stops at 2026-12-16. Code comments cite decisions that `main`'s docs do not hold, and "The sprint's close-out deletes this table" depends on that branch.
  Fix: merge the close-out docs before, or with, the final re-proof, so `main`'s code and its recorded reasons agree (ground rule 21).

AR-4 should-fix: gate/bench/testlist.py:1168-1189 (`py_elements_at`)
  The Python subtest and pass run covers only changed `.py` modules, their import closure, and modules that hold mapped tests. Python moves may change other files, and `testlist` does not re-run the tests that read them:
  - law and registry files (`rename_others` and `rename_lawfiles` accept listed `min_wants` edits and added rows);
  - other test files read as text, a blind spot the reach rule names itself (testreach.py:50-51; `test_teeth` reads driver sources).
  A test whose subtests or verdict depend on those files is not run on either side. The net is CI's `pytests` rows, which run at T2 and above, not at the T1 commit hook. This is the same class as the recent bug: two lists (what the proof lets change, and what `testlist` runs) disagree.
  Fix: start `py_elements_at` also from every test module whose source names a changed non-`.py` path, or from every Python test module when `gate/registry.json`, `gate/law.json`, `gate/timing.json` or another test file changes. Measure the cost first.

AR-5 should-fix (low): gate/bench/renamecheck.py:1104-1106 (`_with_rows`)
  If either side lacks `gate/registry.json`, the function returns the verdict with no row or floor check and prints the usual success counts: a fallback that accepts. `rename_others` most likely refuses a deleted registry first; not confirmed. Even so, the success line claims checks that did not run.
  Fix: refuse with "gate/registry.json is missing at <side>; the rows are not judged".

AR-6 later: rename_reach.py:82-178 (`PAST_SITES`, `PAST_TEXTS`), `Ground.refusals` :219-234
  Sound for its purpose: a waiver applies only when a side's whole file hashes to a pinned text, and only up to the listed count per (path, holder, text). A site that hides a module refuses any commit that changes that module. Contained: all 12 named files on `main` were hashed and none matches a pinned text, so no new commit gets a waiver. The `testreach` row knows nothing of the table, so the gate still refuses those reads on any tree. The one leftover path is a revert that brings back an exact past text: the proof would waive it, but the row would still refuse the tree.
  Weaknesses:
  - The `""` module entries trust a person's note ("hides no reader"), which the proof cannot see. Pinning to exact texts makes that a reviewed, closed set.
  - The table ties a live tool on `main` to history: 12 hashes and lists of test-function names.
  Fix, after the final re-proof: one commit removes `PAST_SITES`, `PAST_TEXTS`, `_is_past_text`, the `hidden` and `_changes` path in `Ground.refusals`, the `_holder` call, and their cases in gate/bench/tests/test_renamecheck_reach.py, and records the final re-proof's tool commit. A later re-proof of history then runs the tools at that tagged commit instead of carrying tables for history on `main`.

AR-7 later (structural): `renamecheck.compare` (the rename group) against `compare_group` (move, split, removal, body change)
  There are two grounds for "every reader of a name is in sight". The rename group never runs `rename_reach.Ground`; it relies on guessing rules: `rename_lookups`, `rename_strings` (1,229 lines) and `rename_printed`. The other groups rely on the reach rule, which the 2026-12-15 answers (5) and (7) brought in to stop guessing from strings. A maintainer who finds a new read form must teach both, and they can disagree.
  Fix: run `Ground` for the rename group as well (it already refuses what most lookup rules look for), then shrink `rename_lookups` to what the ban does not cover, and keep `rename_strings` for printed spellings (the leftover scan) only.

AR-8 later: size and implicit data
  Large modules: rename_map.py 1,781 lines, rename_pybodies 1,507, testlist 1,284, rename_strings 1,229, renamecheck 1,217, rename_scopes 1,180, rename_pymoves 1,133, testreach_shared 1,015; about 22,000 lines of proof code in all. renamecheck imports 19 modules.
  Implicit data and dead paths:
  - A group compare returns a positional 6-tuple (renamecheck.py:139).
  - Callbacks such as `forms=` and `first_difference=` are passed in to avoid import cycles.
  - The `getattr` "not built" fallbacks (`GROUP_COMPARES`, `string_refusals`, `compare_reanchor`) are dead now that every group is built. They fail closed, but they mislead a reader.
  - Adding a rule means editing renamecheck's dispatch, the group module, and often rename_map's schema.
  Fix: a `GroupResult` dataclass and a table of group rules each module registers in; delete the "not built" paths.

AR-9 later: fit with the gate (gate/registry.json, .github/workflows)
  `testreach` is wired well: blocking at T1 to T4, with a planted driver (gate/proofs/drivers/test_testreach_planted.py, in the T4 `proofs` row). `renamecheck` and `testlist` are not gate rows, and no workflow on `main` runs them (a `git grep` of .github finds neither). Their unit tests run in `pytests-bench` (T2 and above), and no planted end-to-end driver runs them on a known-bad commit pair. The 2026-12-07 ruling says "the CI re-proof runs testlist on every push", but that lived on sprint branches only.
  The `testreach` row's `min_wants` is 1 against a scope of every `gate/**/*.py`, a weak floor if the glob ever narrowed. How law.json counts it was not checked.
  Fix: at close-out, either retire both tools to a tag, or keep a T4 driver that runs each on one good and one bad fixture commit. Raise the `testreach` floor near the real file count.

AR-10 later: messages and cost
  - testreach_loading.py:407 cuts a call to 40 characters and then adds "()". The real message reads `pathlib.Path('gate/registry.json').read_() reads the file system`, a name that does not exist. Cut at a name boundary, or print the method name apart.
  - `renamecheck._side_texts` (:988-1000) starts one `git show` per tracked `.py` file per side, plus every text on the after side. Across the re-proof of about 300 commits that is many thousands of processes. `git cat-file --batch` would use one.

## Not reviewed

- The bodies of `rename_pybodies`, `rename_pymoves`, `rename_scopes`, `rename_strings`, `rename_given`, `rename_members` and `rename_printed`, past their outlines and docstrings.
- `testreach_reads.py` and `testreach_shared.py` in depth.
- `testorder.py` past the parts `testlist` calls; only that `_left_out` judges just the directories it is given was checked.
- law.json's full instrument rows and floors.
- The code graph's index: not consulted, since it is older than `main`. The memory bank: not consulted, for lack of time.

No suite or gate was run. The only runs were small in-memory calls of `testreach.findings` and `_pure`, to confirm AR-1 and AR-2.
