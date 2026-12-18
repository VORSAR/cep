"""What the move proof stands on: the reach rule (gate/runner/testreach.py) holds on both sides of a commit, so every
reader of a test or support module's name is in sight, and loading a test module does nothing but bind names.

The gate's testreach row judges only the commits it runs on, so the proof runs the rule itself, on each side, and
refuses on any finding. The lookups the rule allows are read from this proof's own tree, never from a side: a commit
cannot waive its own. A commit that changes a function holding one is refused, since what it looks up is not in sight.
"""

import ast
import collections
import hashlib
import io
import os
import tokenize
from collections.abc import Collection, Mapping

from gate.bench import rename_map
from gate.runner import testreach

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
RELIES = "the proof relies on the testreach rule"
SIDES = ("before", "after")

LOOKUP = "{} finds a module or its names at run time; import what is read"
PROGRAM = "{!r} imports the test module {}; a moved name would break the program it holds"
BENCH, DRIVERS, RUNNER = "gate.bench.tests.support", "gate.proofs.drivers.support", "gate.runner.tests.support"
_FROM_BENCH = PROGRAM.format("from gate.bench.tests import support", BENCH)
_FROM_DRIVERS = PROGRAM.format("from gate.proofs.drivers import support", DRIVERS)
_FROM_RUNNER = PROGRAM.format("from gate.runner.tests import support", RUNNER)
_FROM_RUNNER_TOO = PROGRAM.format("from gate.runner.tests import support, test_y as ty", RUNNER)
SELF = "__name__ is the module's own name; a moved test would read another"
BENCH_SUPPORT, TEETH = "gate/bench/tests/support.py", "gate/runner/tests/test_teeth.py"
IMPORTS_ROW, STOPS = "gate/runner/tests/test_rows_testimports.py", "gate/runner/tests/test_stop_children.py"
BREAKIT, SUPPRESSIONS = "gate/runner/tests/test_breakit_s11c2.py", "gate/runner/tests/test_suppressions.py"
MEMBERS, DRIVERS_SUPPORT = "gate/bench/tests/test_rename_members.py", "gate/proofs/drivers/support.py"
SMELLS_PLANTED = "gate/proofs/drivers/test_smells_planted.py"
TESTREACH_PLANTED = "gate/proofs/drivers/test_testreach_planted.py"
ON_LOAD = "{}'s value has an effect as the module loads: {}"
READS = "reads the file system; read it in a test, setUp or setUpClass, or a function a test calls"
_REGISTRY_ROW = f"open {READS} in gate.proofs.drivers.support.registry_row"


def _in(test_class: str, names: str) -> list[str]:
    return [f"{test_class}.{name}" for name in names.split()]


# The functions of test_teeth.py that hold the driver sources the teeth check counts, once each but for the last four.
ONCE_IN_TEETH = [
    "",
    *_in(
        "PythonCases",
        "test_a_driver_with_only_green_cases_plants_nothing_red test_a_helper_that_is_not_a_test_is_not_counted "
        "test_a_nested_def_that_is_called_counts test_a_pass_on_parity_is_no_pass_on_the_row "
        "test_a_pass_on_the_row_under_test_counts_beside_a_red_case test_a_verdict_after_return_is_dead "
        "test_a_verdict_in_a_nested_def_never_called_is_dead test_a_verdict_under_if_false_is_dead "
        "test_assert_parity_passed_alone_never_counts test_assert_row_false_positional_is_red "
        "test_assert_row_ok_false_by_keyword_is_red test_each_red_helper_is_a_red_case "
        "test_three_helper_levels_are_too_deep test_two_helper_levels_count test_zero_cases_is_a_fault",
    ),
    *(
        name
        for test_class in ("RedCaseCounting", "StrengthRuleTightened")
        for name in _in(
            test_class,
            "assertCaseFaulted assertCounted test_a_class_level_test_flag_is_a_fault "
            "test_a_module_shape_that_changes_what_unittest_loads_is_a_fault test_the_real_driver_shapes_stay_legal",
        )
    ),
]
OFTEN_IN_TEETH = {
    "RedCaseCounting.test_a_driver_may_not_define_a_verdict_helpers_name": 6,
    "StrengthRuleTightened.test_a_driver_may_not_define_a_verdict_helpers_name": 6,
    "RedRows.test_a_red_case_lands_on_the_literal_or_constant_row": 8,
    "RedRows.test_where_the_row_comes_from": 8,
}
STOPPED = _in(
    "DriverRunProcess",
    "test_a_driver_whose_term_is_handled_outside_its_wait_still_passes_it_on "
    "test_a_stop_while_the_child_starts_still_stops_it "
    "test_a_stopped_driver_passes_the_term_to_its_nested_gate_before_any_kill",
)
# The findings of commits older than the rule: (path, the function, "" at the top level, the finding's text) -> (how
# often the function has it, the module a reader of which it hides, "" for none). Most of the strings are sample
# sources a tool parses, and only test_stop_children's are programs that run. The sprint proves each of its commits
# again at its end, and those before the rule carry what was rewritten when it came. The reads of the file system as a
# test module loads came to the rule after the sprint's commits that hold them, which keep them at both sides; they
# hide no reader of a module. A commit keeps such a site as it was: the after side may have none the before side has
# not, in a function that reads the same. A commit that changes what a hidden module holds is refused. The sprint's
# close-out deletes this table.
PAST_SITES: Mapping[tuple[str, str, str], tuple[int, str]] = {
    (BENCH_SUPPORT, "", LOOKUP.format("sys.modules")): (1, BENCH),
    (BENCH_SUPPORT, "", SELF): (1, ""),
    (
        "gate/bench/tests/test_renamecheck.py",
        "GroupDispatchTest.test_each_group_selects_its_compare",
        LOOKUP.format("importlib.import_module"),
    ): (1, ""),
    ("gate/bench/tests/test_testledger.py", "", _FROM_BENCH): (1, ""),
    (BREAKIT, "", _FROM_DRIVERS): (1, ""),
    (IMPORTS_ROW, "Wrapper.test_the_row_reads_every_file_of_its_scope", _FROM_DRIVERS): (1, ""),
    (IMPORTS_ROW, "Forms.test_import_from_a_support_module_passes", _FROM_RUNNER): (1, ""),
    (IMPORTS_ROW, "Forms.test_from_a_tests_package_import_a_test_module_is_named", _FROM_RUNNER_TOO): (1, ""),
    **{(STOPS, name, _FROM_DRIVERS): (1, DRIVERS) for name in STOPPED},
    **{(TEETH, name, _FROM_DRIVERS): (1, "") for name in ONCE_IN_TEETH},
    **{(TEETH, name, _FROM_DRIVERS): (times, "") for name, times in OFTEN_IN_TEETH.items()},
    (MEMBERS, "", ON_LOAD.format("REPO", f"pathlib.Path(__file__).resolve() {READS}")): (1, ""),
    **{
        (DRIVERS_SUPPORT, "", ON_LOAD.format(row, _REGISTRY_ROW)): (1, "")
        for row in ("UNIT_ROW", "COVERAGE_ROW", "PROOFS_ROW")
    },
    (SMELLS_PLANTED, "", ON_LOAD.format("ROW_DEF", _REGISTRY_ROW)): (1, ""),
    (TESTREACH_PLANTED, "", ON_LOAD.format("ROW_SPEC", _REGISTRY_ROW)): (1, ""),
    **{
        (path, "", ON_LOAD.format("SELECT", f"open {READS} in {module}._pinned_ruff_toml")): (1, "")
        for path, module in (
            (BREAKIT, "gate.runner.tests.test_breakit_s11c2"),
            (SUPPRESSIONS, "gate.runner.tests.test_suppressions"),
        )
    },
}
# Each file PAST_SITES names -> the sha256 of each text it had at a side, holding such a site, of a commit the sprint
# proves: the sprint's base, which every commit older than the rule held, and each text the reads of the file system
# stand in at the sides of the sprint's Python commits. The table names a site by its function, and what the site finds
# turns on the whole file (a module-level table the function reads, a helper it calls), so a past site stands only in a
# file as one of those commits had it. A commit may not write a new body under a listed name and hide a reader behind
# it.
PAST_TEXTS: Mapping[str, frozenset[str]] = {
    BENCH_SUPPORT: frozenset({"fd4ceb467f759d482e30be8497865a94d79c6f22facff0f944dcc8b8341505dd"}),
    "gate/bench/tests/test_renamecheck.py": frozenset(
        {"574dbd718b2da1d880a03d6949e3ece0ac3ad351834bbc4d443620a3143dc70d"}
    ),
    "gate/bench/tests/test_testledger.py": frozenset(
        {"71bcf4e3a98f3f048044352e3983114521ff8318027ed0211498ddb311cfc18b"}
    ),
    BREAKIT: frozenset(
        {
            "047be18306b3b314394dd6b47c4ad1c248f882c9e53bb1aeca67e2fa02ede642",
            "3e6aed8c5e68cc23ab99cd10796af270013469f9e644a160e1cad1fe404a79f4",
            "681e3ab3cb5902d0c0afd0ea5ac55e574f447a02fb294179a2474945aaee7134",
            "a591f9c26f7fa20ab35e378b9b337f28048ba8daccfffafd00c4df364f348799",
            "b6154add4517d83be18a3bbd0d7060da5a75839872d4ffa4db259f0553b0e293",
        }
    ),
    IMPORTS_ROW: frozenset({"2f0a164bf634ed3313217ca2580c296c388cf1cc03500e0b202fa23cd158767e"}),
    STOPS: frozenset({"4fea01e45bf81e9506efbded5d2fe3fb592265bef635a59a2d213b511610bf5d"}),
    TEETH: frozenset({"f097cd997810802b4498cc253eb2cbbaa0ffbb1bde3adb7a5b70acc7f78e96fe"}),
    MEMBERS: frozenset(
        {
            "5723dd3adec9c213a433955e9dcc71a8cb83e70d849ccfcc4cfa048cd20cfa7f",
        }
    ),
    DRIVERS_SUPPORT: frozenset(
        {
            "00168b2232389dc3ba990fd30a1e4b17f942c12c1fd2a5e994f796a59ae02e3e",
            "658ee64397be644ee5013a5fe431d5f823d420ded0cb0e9bc7bc79582106fb37",
            "8294637a0e73adf14517169ceef4bcfd675dc68eb4555365f381c892449be5ee",
            "db0e988bc1af3b942c078e463cf49e014e25d0454cb31167cc5cafe669ee4d29",
            "e47f07afffb78ccabd3e23754483d1610c6dcf6c6cd774607600e4b47d0fe441",
        }
    ),
    SMELLS_PLANTED: frozenset(
        {
            "c680ced1af55e74692076b92fcf67075f83df309988170435fbc75664644160d",
            "f78f1d6d7e27ff82cafc4037dba8d8f8c2c52e87f593d823f4cc92174ef0bd5a",
        }
    ),
    TESTREACH_PLANTED: frozenset(
        {
            "83d44ecee128c05e0bdece728d0a3288b767dc0c1d64dc228931d4a1d628d4c1",
        }
    ),
    SUPPRESSIONS: frozenset(
        {
            "8efedb6ed47613c5b031a8016abe11836a21cf0e199c8f4e5b4bb5d327c22f0c",
            "a174fee7cd97ad3c13af0d859425b3e6482dcd468f8a030b89c69e9ccbe3372f",
        }
    ),
}
IMPORTS = (ast.Import, ast.ImportFrom)


def module_of(path: str) -> str:
    return testreach.module_name(path)


def is_judged(module: str) -> bool:
    """Whether the rule judges a module as test code, so that every reader of its names is in sight."""
    return testreach.is_test_code(module.replace(".", "/") + ".py")


def does_nothing(statement: ast.stmt, borrowed: Collection[str]) -> bool:
    """Whether a top-level statement of a test module changes no test of its own, so that a module that appears or
    goes may hold it: the one main block the rule allows, which an import never runs, or a `del` of borrowed names.
    A test that reads a deleted name fails as it runs, so a caller refuses a `del` of what its tests read."""
    if isinstance(statement, ast.Delete):
        return all(isinstance(target, ast.Name) and target.id in borrowed for target in statement.targets)
    return testreach.is_main_block(statement)


class Ground:
    """Both sides of a commit read once: why the proof cannot stand on them."""

    def __init__(self, before: Mapping[str, str], after: Mapping[str, str]) -> None:
        self.texts = (before, after)
        self.unparsed: list[str] = []
        self.code: list[testreach.Code | None] = []
        for name, texts in zip(SIDES, self.texts, strict=True):
            try:
                self.code.append(testreach.Code(texts))
            except SyntaxError as e:
                self.unparsed.append(f"{name}: {e.filename}:{e.lineno}: does not parse: {e.msg}")
                self.code.append(None)

    def refusals(self, rmap: rename_map.RenameMap, changed: Collection[str]) -> list[str]:
        if unread := [line for side, t in zip(SIDES, self.texts, strict=True) for line in _not_utf_8(side, t, changed)]:
            return unread
        if self.unparsed:
            return self.unparsed
        sites = _allowed_sites()
        refused = self._out_of_scope(rmap, changed)
        hidden: dict[str, str] = {}
        files = {path for path, _, _ in PAST_SITES}
        had: collections.Counter[tuple[str, str, str, str]] | None = None  # the before side's past sites
        for side, code, texts in zip(SIDES, self.code, self.texts, strict=True):
            live, _ = testreach.waived(code.findings(), sites)
            holders = [_holder(texts[f.path], f.line) if f.path in files else ("", "") for f in live]
            found = [(f.path, name, f.text, text) for f, (name, text) in zip(live, holders, strict=True)]
            times = collections.Counter(site[:3] for site in found)
            now = collections.Counter(found)
            for finding, site in zip(live, found, strict=True):
                listed, module = PAST_SITES.get(site[:3], (0, "")) if _is_past_text(texts, site[0]) else (0, "")
                if times[site[:3]] > listed or (had is not None and now[site] > had[site]):
                    refused.append(f"{side}: {finding}; {RELIES}")
                elif module:
                    hidden.setdefault(module, f"{side}: {finding.path}:{finding.line}")
            had = now
        for module in sorted(filter(self._changes, hidden)):
            refused.append(f"{hidden[module]} hides who reads {module}, which this commit changes; {RELIES}")
        refused += [
            line for side, texts in zip(SIDES, self.texts, strict=True) for line in _readers_outside(side, texts)
        ]
        for site in sorted(sites):
            path, _, rest = site.partition("::")
            qualname = rest.rpartition(" ")[0]
            if self._text_of(0, path, qualname) != self._text_of(1, path, qualname):
                refused.append(f"{site} is an exception of testreach and changes")
        return refused

    def _out_of_scope(self, rmap: rename_map.RenameMap, changed: Collection[str]) -> list[str]:
        """The test modules the map names or the commit changes that the rule does not judge: who reads one of their
        names, and what one does as it loads, is not known."""
        named: list[tuple[str, str]] = []
        for i, move in enumerate(rmap.moves):
            named += [(f"moves[{i}]", move.from_), (f"moves[{i}]", move.to)]
        for key, entries in (("removed", rmap.removed), ("changed", rmap.changed)):
            for i, entry in enumerate(entries):
                named += [(f"{key}[{i}]", module) for module in self._module_in(entry.id.removeprefix("py:"))]
        modules = [module_of(path) for path in changed if path.endswith(".py")]
        mapped = {module for _, module in named}
        named += [("changed", m) for m in modules if rename_map.is_test_module(m) and m not in mapped]
        outside = {(at, module) for at, module in named if not is_judged(module)}
        return [f"{at}: {m} is no test code the testreach rule judges; {RELIES}" for at, m in sorted(outside)]

    def _module_in(self, dotted: str) -> list[str]:
        """The module of either side a dotted test id starts with."""
        parts = dotted.split(".")
        for cut in range(len(parts), 0, -1):
            path = "/".join(parts[:cut]) + ".py"
            if any(path in texts for texts in self.texts):
                return [".".join(parts[:cut])]
        return []

    def _changes(self, module: str) -> bool:
        """Whether a reader out of sight may find another object under a name the module held before: a statement or an
        imported name it had is gone, its statements stand in another order, or what it gained binds such a name."""
        path = module.replace(".", "/") + ".py"
        bodies = [ast.parse(texts.get(path, "")).body for texts in self.texts]
        held = {name for statement in bodies[0] for name in _binds(statement)}
        old, new = ([(ast.dump(s), s) for s in body if not isinstance(s, IMPORTS)] for body in bodies)
        was, now = (
            {
                (getattr(s, "module", None), getattr(s, "level", 0), alias.name, alias.asname)
                for s in body
                if isinstance(s, IMPORTS)
                for alias in s.names
            }
            for body in bodies
        )
        before = [text for text, _ in old]
        kept = [text for text, _ in new if text in before]
        gained = {name for text, statement in new if text not in before for name in _binds(statement)}
        gained |= {asname or name.partition(".")[0] for _, _, name, asname in now - was}
        return kept != before or not was <= now or bool(gained & held)

    def _text_of(self, side: int, path: str, qualname: str) -> str:
        node = self.code[side].function(path, qualname)
        return "" if node is None else ast.unparse(node)


def _is_past_text(texts: Mapping[str, str], path: str) -> bool:
    """Whether a side's file is one of the texts PAST_TEXTS holds for it."""
    return hashlib.sha256(texts[path].encode()).hexdigest() in PAST_TEXTS.get(path, frozenset())


def _binds(statement: ast.stmt) -> set[str]:
    """The names a top-level statement may bind in its module, a comprehension's variables too: of a def or class its
    name, what a := outside its body binds, and what a global statement in it names."""
    names = {name for node in ast.walk(statement) if isinstance(node, ast.Global) for name in node.names}
    parts: list[ast.AST] = [statement]
    if isinstance(statement, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
        names.add(statement.name)
        parts = [part for part in ast.iter_child_nodes(statement) if part not in statement.body]
    for node in (node for part in parts for node in ast.walk(part)):
        if isinstance(node, ast.Name) and not isinstance(node.ctx, ast.Load):
            names.add(node.id)
        elif isinstance(node, ast.alias):
            names.add(node.asname or node.name.partition(".")[0])
    return names


def _not_utf_8(side: str, texts: Mapping[str, str], changed: Collection[str]) -> list[str]:
    """The Python files the proof does not read as Python does: a changed one whose bytes are not UTF-8, which git's
    output shows as U+FFFD, so two of them compare equal, and any that names another encoding."""
    found: list[str] = []
    for path in sorted(p for p in texts if p.endswith(".py")):
        if path in changed and "\ufffd" in texts[path]:
            found.append(f"{side}: {path} holds bytes that are not UTF-8")
            continue
        try:
            encoding, _ = tokenize.detect_encoding(io.BytesIO(texts[path].encode()).readline)
        except SyntaxError:  # an encoding Python does not know
            encoding = ""
        if encoding not in ("utf-8", "utf-8-sig"):
            found.append(f"{side}: {path} names an encoding that is not UTF-8")
    return found


def _holder(text: str, line: int) -> tuple[str, str]:
    """(the qualified name of the innermost function or class a line of a module lies in, "" at its top level, the
    source of that function or class, or of the top-level statement)."""
    names: list[str] = []
    held = ""
    body: list[ast.AST] = list(ast.parse(text).body)
    while body:
        node = body.pop()
        first = min([getattr(node, "lineno", line + 1), *(d.lineno for d in getattr(node, "decorator_list", []))])
        if not first <= line <= (getattr(node, "end_lineno", None) or 0):
            continue
        is_definition = isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef))
        if is_definition:
            names.append(node.name)
        if is_definition or not held:
            held = ast.unparse(node)
        body = list(ast.iter_child_nodes(node))
    return ".".join(names), held


def _readers_outside(side: str, texts: Mapping[str, str]) -> list[str]:
    """The imports of test code in the files the rule does not judge, whose reads of it are not in sight."""
    tests = {module_of(path) for path in texts if testreach.is_test_code(path)}
    packages = {module.rpartition(".")[0] for module in tests}
    found: list[str] = []
    for path in sorted(p for p in texts if p.endswith(".py") and not testreach.in_scope(p)):
        if not any(package in texts[path] for package in packages):
            continue
        try:
            tree = ast.parse(texts[path])
        except SyntaxError:
            found.append(f"{side}: {path} names test code and does not parse; {RELIES}")
            continue
        for node in ast.walk(tree):
            if isinstance(node, ast.ImportFrom):
                named = {node.module or "", *(f"{node.module}.{alias.name}" for alias in node.names)}
            else:
                named = {alias.name for alias in node.names} if isinstance(node, ast.Import) else set()
            why = f"from outside the testreach rule's scope; {RELIES}"
            found += [f"{side}: {path}:{node.lineno}: imports the test code {m} {why}" for m in sorted(named & tests)]
    return found


def _allowed_sites() -> list[str]:
    with open(os.path.join(REPO, *testreach.LIST.split("/")), encoding="utf-8") as f:
        return testreach.sites(f.read())
