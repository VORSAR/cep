"""The Python rename proof's compare (renamecheck.compare), on in-memory module sets written by hand."""

import json
import unittest
from unittest import mock

from gate.bench import rename_map, rename_scopes, rename_strings, renamecheck
from gate.bench.rename_map import RenameMap
from gate.bench.renamecheck import Verdict


def _map(py: tuple[tuple[str, str, str], ...] = (), files: tuple[tuple[str, str], ...] = ()) -> RenameMap:
    """A map of py[] entries (module, object, to) and files[] entries (from, to), read by the loader."""
    data: dict[str, object] = {"schema": 1, "commit": "refactor: names"}
    if py:
        data["py"] = [{"module": m, "object": o, "to": t} for m, o, t in py]
    if files:
        data["files"] = [{"from": f, "to": t} for f, t in files]
    return rename_map.load_map("test", json.dumps(data).encode())


def _no_string_refusals(*_: object) -> list[str]:
    return []


def _compare(before: dict[str, str], after: dict[str, str], rmap: RenameMap) -> Verdict:
    """compare() with changed = every path on one side only or differing. These cases spell no old name in a string;
    until rename_strings.string_refusals is built, a stand-in that refuses nothing takes its place for the call."""
    changed = frozenset(p for p in before.keys() | after.keys() if before.get(p) != after.get(p))
    with mock.patch.dict(rename_strings.__dict__):
        rename_strings.__dict__.setdefault("string_refusals", _no_string_refusals)
        return renamecheck.compare(before, after, rmap, changed)


A = "gate/canary/a.py"
B = "gate/canary/b.py"
C = "gate/canary/c.py"

IMPORTED_BEFORE = {
    A: "def old():\n    return 1\n",
    B: ("from gate.canary import a\nfrom gate.canary.a import old\n\n\ndef use():\n    return a.old() + old()\n"),
    C: "import gate.canary.a\n\n\ndef more():\n    return gate.canary.a.old()\n",
}
IMPORTED_AFTER = {
    A: "def new():\n    return 1\n",
    B: ("from gate.canary import a\nfrom gate.canary.a import new\n\n\ndef use():\n    return a.new() + new()\n"),
    C: "import gate.canary.a\n\n\ndef more():\n    return gate.canary.a.new()\n",
}

PAIR_SHAPE = "def {a}():\n    return 1\n\n\ndef {b}():\n    return 2\n\n\ndef use():\n    return {c}() - {d}()\n"
PAIR = PAIR_SHAPE.format(a="first", b="second", c="first", d="second")


class CompareTest(unittest.TestCase):
    """The pure core: refusals, then the canonical forms compared module by module."""

    def assert_equal_verdict(self, verdict: Verdict) -> None:
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_module_level_rename_reached_through_imports_is_equal(self) -> None:
        verdict = _compare(IMPORTED_BEFORE, IMPORTED_AFTER, _map(py=(("gate.canary.a", "old", "new"),)))
        self.assert_equal_verdict(verdict)
        self.assertEqual((verdict.modules, verdict.statements, verdict.renamed), (3, 6, 1))

    def test_module_level_rename_with_one_importer_missed_is_unequal(self) -> None:
        after = dict(IMPORTED_AFTER, **{C: IMPORTED_BEFORE[C]})
        verdict = _compare(IMPORTED_BEFORE, after, _map(py=(("gate.canary.a", "old", "new"),)))
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("gate.canary.c: more differs",))

    def test_docstring_only_change_is_ignored(self) -> None:
        before = {A: '"""Module text."""\n\n\ndef old():\n    """One."""\n    return 1\n'}
        after = {A: '"""Other module text."""\n\n\ndef new():\n    """The number one."""\n    return 1\n'}
        self.assert_equal_verdict(_compare(before, after, _map(py=(("gate.canary.a", "old", "new"),))))

    def test_added_skip_is_unequal(self) -> None:
        body = "class T(unittest.TestCase):\n{skip}    def test_one(self):\n        self.assertEqual({name}(), 1)\n"
        head = "import unittest\n\n\ndef {name}():\n    return 1\n\n\n"
        before = {A: (head + body).format(name="old", skip="")}
        after = {A: (head + body).format(name="new", skip='    @unittest.skip("later")\n')}
        verdict = _compare(before, after, _map(py=(("gate.canary.a", "old", "new"),)))
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("gate.canary.a: T differs",))

    def test_changed_class_body_statement_is_unequal(self) -> None:
        source = "def {name}():\n    return 1\n\n\nclass Box:\n    LIMIT = {limit}\n"
        before = {A: source.format(name="old", limit=3)}
        after = {A: source.format(name="new", limit=4)}
        verdict = _compare(before, after, _map(py=(("gate.canary.a", "old", "new"),)))
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("gate.canary.a: Box differs",))

    def test_keyword_only_parameter_with_every_call_keyword_renamed_is_equal(self) -> None:
        source = "def run(*, {p}):\n    return {p}\n\n\ndef use():\n    return run({k1}=1) + run({k2}=2)\n"
        before = {A: source.format(p="limit", k1="limit", k2="limit")}
        after = {A: source.format(p="cap", k1="cap", k2="cap")}
        self.assert_equal_verdict(_compare(before, after, _map(py=(("gate.canary.a", "run#limit", "cap"),))))

    def test_keyword_only_parameter_with_one_call_keyword_missed_is_unequal(self) -> None:
        source = "def run(*, {p}):\n    return {p}\n\n\ndef use():\n    return run({k1}=1) + run({k2}=2)\n"
        before = {A: source.format(p="limit", k1="limit", k2="limit")}
        after = {A: source.format(p="cap", k1="cap", k2="limit")}
        verdict = _compare(before, after, _map(py=(("gate.canary.a", "run#limit", "cap"),)))
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("gate.canary.a: use differs",))

    RECORD = (
        "import dataclasses\n\n\n@dataclasses.dataclass\nclass Box:\n    {f}: int\n\n\n"
        "def grow(box):\n    return dataclasses.replace(box, {r}=box.{f} + 1)\n\n\n"
        "def make():\n    return Box({f}=1)\n"
    )

    def test_dataclass_field_with_every_keyword_renamed_is_equal(self) -> None:
        before = {A: self.RECORD.format(f="size", r="size")}
        after = {A: self.RECORD.format(f="width", r="width")}
        self.assert_equal_verdict(_compare(before, after, _map(py=(("gate.canary.a", "Box.size", "width"),))))

    def test_dataclass_field_with_replace_keyword_missed_is_unequal(self) -> None:
        before = {A: self.RECORD.format(f="size", r="size")}
        after = {A: self.RECORD.format(f="width", r="size")}
        verdict = _compare(before, after, _map(py=(("gate.canary.a", "Box.size", "width"),)))
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("gate.canary.a: grow differs",))

    PROPERTY = (
        "class Box:\n    def __init__(self):\n        self._n = 0\n\n    @property\n    def {p}(self):\n"
        "        return self._n\n\n    @{p}.setter\n    def {s}(self, n):\n        self._n = n\n\n\n"
        "def use(box):\n    box.{p} = 2\n    return box.{p}\n"
    )

    def test_property_with_setter_renamed_is_equal(self) -> None:
        before = {A: self.PROPERTY.format(p="level", s="level")}
        after = {A: self.PROPERTY.format(p="depth", s="depth")}
        self.assert_equal_verdict(_compare(before, after, _map(py=(("gate.canary.a", "Box.level", "depth"),))))

    def test_property_with_setter_missed_is_unequal(self) -> None:
        before = {A: self.PROPERTY.format(p="level", s="level")}
        after = {A: self.PROPERTY.format(p="depth", s="level")}
        verdict = _compare(before, after, _map(py=(("gate.canary.a", "Box.level", "depth"),)))
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("gate.canary.a: Box differs",))

    CHECKS = (
        "import unittest\n\n\nclass A(unittest.TestCase):\n    def setUp(self):\n        self.n = 1\n{a}\n\n"
        "class B(unittest.TestCase):\n    def setUp(self):\n        self.n = 2\n{b}"
    )
    METHOD = "\n    def test_one(self):\n        self.assertEqual(self.n, 1)\n"

    def test_method_in_the_same_class_after_a_module_rename_is_equal(self) -> None:
        before = {"gate/canary/checks_a.py": self.CHECKS.format(a=self.METHOD, b="")}
        after = {"gate/canary/checks_b.py": self.CHECKS.format(a=self.METHOD, b="")}
        rmap = _map(files=(("gate/canary/checks_a.py", "gate/canary/checks_b.py"),))
        self.assert_equal_verdict(_compare(before, after, rmap))

    def test_method_moved_into_class_with_different_setup_is_unequal(self) -> None:
        before = {"gate/canary/checks_a.py": self.CHECKS.format(a=self.METHOD, b="")}
        after = {"gate/canary/checks_b.py": self.CHECKS.format(a="", b=self.METHOD)}
        rmap = _map(files=(("gate/canary/checks_a.py", "gate/canary/checks_b.py"),))
        verdict = _compare(before, after, rmap)
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("gate.canary.checks_b: A differs",))

    def test_module_rename_with_importers_is_equal(self) -> None:
        use = (
            "from gate.zz import {m}\nimport gate.zz.{m}\nfrom gate.zz.{m} import order\n\n\n"
            "def run(xs):\n    return {m}.order(xs) + gate.zz.{m}.order(xs) + order(xs)\n"
        )
        sort = "def order(xs):\n    return sorted(xs)\n"
        before = {"gate/zz/sort.py": sort, "gate/zz/use.py": use.format(m="sort")}
        after = {"gate/zz/triage.py": sort, "gate/zz/use.py": use.format(m="triage")}
        verdict = _compare(before, after, _map(files=(("gate/zz/sort.py", "gate/zz/triage.py"),)))
        self.assert_equal_verdict(verdict)
        self.assertEqual(verdict.modules, 2)

    def test_module_rename_with_an_importer_missed_is_unequal(self) -> None:
        use = "from gate.zz import {m}\n\n\ndef run(xs):\n    return {m}.order(xs)\n"
        sort = "def order(xs):\n    return sorted(xs)\n"
        before = {"gate/zz/sort.py": sort, "gate/zz/use.py": use.format(m="sort")}
        after = {"gate/zz/triage.py": sort, "gate/zz/use.py": use.format(m="sort")}
        verdict = _compare(before, after, _map(files=(("gate/zz/sort.py", "gate/zz/triage.py"),)))
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("gate.zz.use: statement 1 differs",))

    # Capture, shadowing, swaps, chains and collisions: the new-name refusals by scope, rules 1-4 for Python.

    CAPTURE = "LIMIT = 3\n\n\ndef f():\n    cap = 1\n    return LIMIT + cap\n"

    def test_capture_is_refused(self) -> None:
        verdict = _compare(
            {A: self.CAPTURE}, {A: self.CAPTURE.replace("LIMIT", "cap")}, _map(py=(("gate.canary.a", "LIMIT", "cap"),))
        )
        self.assertEqual(
            verdict.refused, ('py[0]: "cap" is declared at gate/canary/a.py:5 in a scope inside gate.canary.a:LIMIT',)
        )

    def test_shadowing_is_refused(self) -> None:
        after = "LIMIT = 3\n\n\ndef f():\n    LIMIT = 1\n    return LIMIT + LIMIT\n"
        verdict = _compare({A: self.CAPTURE}, {A: after}, _map(py=(("gate.canary.a", "f#cap", "LIMIT"),)))
        self.assertEqual(
            verdict.refused,
            ('py[0]: "LIMIT" is declared at gate/canary/a.py:1 in a scope enclosing gate.canary.a:f#cap@1',),
        )

    def test_rename_onto_builtin_is_refused(self) -> None:
        verdict = _compare({A: PAIR}, {A: PAIR.replace("first", "len")}, _map(py=(("gate.canary.a", "first", "len"),)))
        self.assertEqual(verdict.refused, ('py[0]: "len" is predeclared',))

    def test_swap_is_equal(self) -> None:
        after = PAIR_SHAPE.format(a="second", b="first", c="second", d="first")
        rmap = _map(py=(("gate.canary.a", "first", "second"), ("gate.canary.a", "second", "first")))
        self.assert_equal_verdict(_compare({A: PAIR}, {A: after}, rmap))

    def test_swap_with_missed_reference_is_unequal(self) -> None:
        after = PAIR_SHAPE.format(a="second", b="first", c="second", d="second")
        rmap = _map(py=(("gate.canary.a", "first", "second"), ("gate.canary.a", "second", "first")))
        verdict = _compare({A: PAIR}, {A: after}, rmap)
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("gate.canary.a: use differs",))

    def test_rename_onto_existing_name_is_refused(self) -> None:
        after = PAIR.replace("first", "second")
        verdict = _compare({A: PAIR}, {A: after}, _map(py=(("gate.canary.a", "first", "second"),)))
        self.assertEqual(
            verdict.refused,
            ('py[0]: "second" is declared at gate/canary/a.py:5 in the same scope as gate.canary.a:first',),
        )

    def test_two_onto_one_is_refused(self) -> None:
        with self.assertRaisesRegex(rename_map.MapError, r"^map test: py\[1\]: two objects map onto third$"):
            _map(py=(("gate.canary.a", "first", "third"), ("gate.canary.a", "second", "third")))

    def test_old_name_still_present_is_unequal(self) -> None:
        after = (
            "def third():\n    return 1\n\n\ndef first():\n    return 1\n\n\ndef second():\n    return 2\n\n\n"
            "def use():\n    return third() - second()\n"
        )
        verdict = _compare({A: PAIR}, {A: after}, _map(py=(("gate.canary.a", "first", "third"),)))
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("gate.canary.a: first differs",))

    def test_chain_in_one_map_is_equal(self) -> None:
        after = PAIR_SHAPE.format(a="second", b="third", c="second", d="third")
        rmap = _map(py=(("gate.canary.a", "first", "second"), ("gate.canary.a", "second", "third")))
        self.assert_equal_verdict(_compare({A: PAIR}, {A: after}, rmap))

    # The refusals before any compare.

    def test_go_entries_are_refused(self) -> None:
        rmap = rename_map.load_map(
            "test",
            b'{"schema":1,"commit":"refactor: names","go":[{"pkg":"github.com/vorsar/cep/internal/event",'
            b'"object":"skipSpace","to":"skipBlank"}]}',
        )
        verdict = _compare({A: PAIR}, {A: PAIR}, rmap)
        self.assertEqual(verdict.refused, ("the map renames Go objects; run astequal -renames",))

    def test_python_map_without_python_change_is_refused(self) -> None:
        verdict = _compare({A: PAIR}, {A: PAIR}, _map(py=(("gate.canary.a", "first", "third"),)))
        self.assertEqual(
            verdict.refused, ("the map renames Python objects but no .py file differs; nothing was compared",)
        )

    def test_other_changed_file_is_judged_by_its_rule(self) -> None:
        before = {A: PAIR, "docs/x.txt": "first\n"}
        after = {A: PAIR.replace("first", "third"), "docs/x.txt": "third\n"}
        verdict = _compare(before, after, _map(py=(("gate.canary.a", "first", "third"),)))
        self.assertEqual(verdict.refused, ("docs/x.txt changed and is neither compared nor listed",))

    def test_missing_string_rule_is_refused(self) -> None:
        after = {A: PAIR.replace("first", "third")}
        changed = frozenset({A})
        with mock.patch.dict(rename_strings.__dict__):
            rename_strings.__dict__.pop("string_refusals", None)
            verdict = renamecheck.compare({A: PAIR}, after, _map(py=(("gate.canary.a", "first", "third"),)), changed)
        self.assertEqual(verdict.refused, ("py: the string rule is not built yet; the proof cannot judge strings",))

    def test_unresolved_entry_stops_before_the_compare(self) -> None:
        after = {A: PAIR.replace("first", "third")}
        verdict = _compare({A: PAIR}, after, _map(py=(("gate.canary.a", "missing", "third"),)))
        self.assertEqual(verdict.refused, ("py[0]: gate.canary.a has no object missing",))
        self.assertEqual((verdict.differ, verdict.modules), ((), 0))


if __name__ == "__main__":
    unittest.main()


GUARD = "gate/runner/tests/test_run_guard.py"
GUARD_MOVED = "gate/tests/test_run_guard.py"
GUARD_TEXT = (
    "import os\n\nREPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname("
    "os.path.abspath(__file__)))))\n\n\ndef root():\n    return REPO\n"
)
GUARD_THREE = GUARD_TEXT.replace(
    "os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(",
    "os.path.dirname(os.path.dirname(os.path.dirname(",
).replace(")))))", "))))")


def _files_v2(*pairs: tuple[str, str]) -> RenameMap:
    data = {"schema": 2, "commit": "test: a move", "files": [{"from": f, "to": t} for f, t in pairs]}
    return rename_map.load_map("test", json.dumps(data).encode())


class PathsTest(unittest.TestCase):
    """The design note's §3.2 through compare: a schema-2 move across directories compares the repository paths a
    module builds from its own location, not their text."""

    def test_run_guard_moved_with_repo_unchanged_is_unequal(self) -> None:
        verdict = _compare({GUARD: GUARD_TEXT}, {GUARD_MOVED: GUARD_TEXT}, _files_v2((GUARD, GUARD_MOVED)))
        self.assertEqual((verdict.refused, verdict.differ), ((), ("gate.tests.test_run_guard: statement 2 differs",)))

    def test_run_guard_moved_with_repo_rebased_is_equal(self) -> None:
        verdict = _compare({GUARD: GUARD_TEXT}, {GUARD_MOVED: GUARD_THREE}, _files_v2((GUARD, GUARD_MOVED)))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_a_schema_1_map_moving_across_directories_keeps_its_verdict(self) -> None:
        verdict = _compare({GUARD: GUARD_TEXT}, {GUARD_MOVED: GUARD_TEXT}, _map(files=((GUARD, GUARD_MOVED),)))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_file_used_in_a_form_the_proof_does_not_evaluate_is_refused(self) -> None:
        text = 'HERE = __file__.rsplit("/", 1)[0]\n'
        verdict = _compare({GUARD: text}, {GUARD_MOVED: text}, _files_v2((GUARD, GUARD_MOVED)))
        self.assertEqual(
            verdict.refused[0],
            "files[0]: gate.runner.tests.test_run_guard:1: __file__ is used in a form the proof does not evaluate; "
            "a move across directories needs the plant proof",
        )

    def test_path_kept_inside_another_call_is_rebased_alone(self) -> None:
        before = "import os\n\nOK = str(os.path.dirname(__file__)).endswith('tests')\n"
        after = "import os\n\nOK = str(os.path.dirname(__file__)).endswith('tests')\n"
        moved = "gate/runner/tests/test_x.py", "gate/canary/tests/test_x.py"
        verdict = _compare({moved[0]: before}, {moved[1]: after}, _files_v2(moved))
        self.assertEqual((verdict.refused, verdict.differ), ((), ("gate.canary.tests.test_x: statement 2 differs",)))


ROWS = "gate/zz/rows.py"
USER = "gate/zz/tests/test_r.py"
ALIAS_BEFORE = {
    ROWS: "def run():\n    return 1\n",
    USER: "from gate.zz import rows as rows_mod\nfrom gate.zz.rows import run as go\n\n\n"
    "def t():\n    return rows_mod.run() + go()\n",
}


def _alias_map(old: str, to: str) -> RenameMap:
    data = {
        "schema": 2,
        "commit": "test: an alias",
        "py": [{"module": "gate.zz.tests.test_r", "object": old, "to": to}],
    }
    return rename_map.load_map("test", json.dumps(data).encode())


class ImportAliasTest(unittest.TestCase):
    """An import alias renamed in place (a K3 rename): the alias and every use renamed is equal; a missed use
    differs."""

    def test_module_alias_renamed_with_every_use_is_equal(self) -> None:
        after = {**ALIAS_BEFORE, USER: ALIAS_BEFORE[USER].replace("rows_mod", "row")}
        verdict = _compare(ALIAS_BEFORE, after, _alias_map("rows_mod", "row"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_name_alias_renamed_with_every_use_is_equal(self) -> None:
        after = {**ALIAS_BEFORE, USER: ALIAS_BEFORE[USER].replace("as go", "as go_run").replace("go()", "go_run()")}
        verdict = _compare(ALIAS_BEFORE, after, _alias_map("go", "go_run"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_module_alias_renamed_with_a_missed_use_differs(self) -> None:
        text = ALIAS_BEFORE[USER].replace("as rows_mod", "as row")
        verdict = _compare(ALIAS_BEFORE, {**ALIAS_BEFORE, USER: text}, _alias_map("rows_mod", "row"))
        self.assertEqual(verdict.differ, ("gate.zz.tests.test_r: t differs",))


FROM, TO = "gate/zz/tests/test_from.py", "gate/zz/tests/test_to.py"
M_FROM, M_TO = "gate.zz.tests.test_from", "gate.zz.tests.test_to"
KEEPS = "class {}(unittest.TestCase):\n    def test_kept(self):\n        self.assertTrue(1)\n"
IMPORTS = "import unittest\n"


def _moved(
    before: str, after: str, *names: str, from_head: str = IMPORTS, to_head: str = IMPORTS
) -> tuple[int, list[str]]:
    """The exit code and lines for the statements before, which bind names, moved from one test module to another as
    after."""
    from_rest, to_rest = KEEPS.format("FromTest"), KEEPS.format("ToTest")
    module = "{}\n{}\n\n{}"
    before_side = {FROM: module.format(from_head, before, from_rest), TO: module.format(to_head, "", to_rest)}
    after_side = {FROM: module.format(from_head, "", from_rest), TO: module.format(to_head, after, to_rest)}
    move = {"from": M_FROM, "to": M_TO, "decls": list(names), "qualifiers": {}, "copies": []}
    data = {"schema": 2, "commit": "test: a move", "moves": [move]}
    rmap = rename_map.load_map("test", json.dumps(data).encode())
    return renamecheck.verdict_lines(renamecheck.compare_group(before_side, after_side, rmap, frozenset((FROM, TO))))


def _not_a_copy(name: str) -> tuple[int, list[str]]:
    return 1, [f"renamecheck: moves[0]: {M_TO}:{name} is not a copy of {M_FROM}:{name}: {name}"]


class ImportedNamesOfAMove(unittest.TestCase):
    """A moved statement reads a name an import of a module outside the repo binds: the same spelling is the same
    object only when both modules import it from the same place."""

    def test_a_moved_name_imported_from_elsewhere_in_its_new_module_is_unequal(self) -> None:
        from_head, to_head = (IMPORTS + f"from json import {name} as f\nKEPT = f\n" for name in ("dumps", "loads"))
        text = "EDITS = [f]\n"
        self.assertEqual(_moved(text, text, "EDITS", from_head=from_head, to_head=to_head), _not_a_copy("EDITS"))
        self.assertEqual(_moved(text, text, "EDITS", from_head=from_head, to_head=from_head)[0], 0)
        text = "def edit(x):\n    return f(x)\n"
        code, lines = _moved(text, text, "edit", from_head=from_head, to_head=to_head)
        self.assertEqual((code, lines), (1, [_not_a_copy("edit")[1][0].removesuffix("edit") + "statement 1"]))

    def test_a_moved_name_two_imports_bind_is_refused(self) -> None:
        shape = IMPORTS + "from json import dumps as f\nfrom json import {} as f\n"
        from_head, to_head = shape.format("loads"), shape.format("dump")
        text = "EDITS = [f]\n"
        twice = (
            f"moves[0]: {module}:f, which EDITS reads, is bound 2 times {side} the move; the proof compares a name its "
            "module binds once"
            for module, side in ((M_FROM, "before"), (M_TO, "after"))
        )
        got = _moved(text, text, "EDITS", from_head=from_head, to_head=to_head)
        self.assertEqual(got, (2, [f"renamecheck: {line}" for line in (*twice, "refused")]))

    def test_a_moved_name_imported_in_another_form_is_equal(self) -> None:
        heads = {"from_head": "from unittest import mock\n", "to_head": "import unittest.mock as mock\n"}
        text = "EDITS = [mock.Mock]\n"
        code, lines = _moved(text, text, "EDITS", **{side: IMPORTS + head for side, head in heads.items()})
        self.assertEqual(code, 0, lines)


# Each module binds t in scopes of its own around the moved statement, a different number of times, so a key that
# counts over the module differs between the sides.
SCOPES_BEFORE = IMPORTS + "\nFIRST = (lambda t: t, lambda t: -t)\n"
SCOPES_AFTER = IMPORTS + "\nt = 0\n"


class ScopesOfAModuleLevelStatementMove(unittest.TestCase):
    """A lambda or generator expression outside every def moves with the statement that holds it: its names are keyed
    within that statement, and everything else it reads is judged as a moved def's is."""

    def assert_moves(self, text: str, *names: str) -> None:
        code, lines = _moved(text, text, *(names or ("EDITS",)), from_head=SCOPES_BEFORE, to_head=SCOPES_AFTER)
        self.assertEqual(code, 0, lines)

    def assert_not_a_copy(self, before: str, after: str, *names: str, to_head: str = SCOPES_AFTER) -> None:
        got = _moved(before, after, *(names or ("EDITS",)), from_head=SCOPES_BEFORE, to_head=to_head)
        self.assertEqual(got, _not_a_copy("EDITS"))

    def test_a_module_level_lambda_moves(self) -> None:
        self.assert_moves('EDITS = (\n    ("one", lambda t: t + 1),\n    ("two", lambda t: t.replace("a", "b")),\n)\n')

    def test_a_moved_lambda_that_changes_is_unequal(self) -> None:
        before = "EDITS = lambda t, u=1: t - u\n"
        self.assert_moves(before)
        for what, after in (
            ("its body", "EDITS = lambda t, u=1: t + u\n"),
            ("the parameter it reads", "EDITS = lambda t, u=1: u - t\n"),
            ("its default", "EDITS = lambda t, u=2: t - u\n"),
            ("its parameters' order", "EDITS = lambda u, t=1: t - u\n"),
        ):
            with self.subTest(what):
                self.assert_not_a_copy(before, after)

    def test_a_module_level_generator_expression_moves(self) -> None:
        self.assert_moves("EDITS = tuple(t * u for t in (1, 2) for u in (t, 3))\n")
        self.assert_not_a_copy("EDITS = tuple(t for t in (1, 2))\n", "EDITS = tuple(-t for t in (1, 2))\n")

    def test_a_module_level_comprehension_moves(self) -> None:
        for text in (
            "EDITS = [t + u for t in (1, 2) for u in (t, 3)]\n",
            "EDITS = {t for t in (1, 2)} | {t + 1 for t in (3, 4)}\n",
            "EDITS = {t: (lambda u: t + u) for t in (1, 2)}\n",
            "EDITS = [[t for t in range(t)] for t in (1, 2)]\n",
            '@unittest.skipIf([t for t in ()], "no")\ndef EDITS(x=[t for t in (1, 2)]):\n    return x\n',
        ):
            with self.subTest(text):
                self.assert_moves(text)

    def test_a_moved_comprehension_that_changes_is_unequal(self) -> None:
        for before, after in (
            ("EDITS = [t for t in (1, 2)]\n", "EDITS = [-t for t in (1, 2)]\n"),
            ("EDITS = [t * u for t in (1, 2) for u in (3, 4)]\n", "EDITS = [u * t for t in (1, 2) for u in (3, 4)]\n"),
            ("EDITS = [[t for t in range(t)] for t in (1, 2)]\n", "EDITS = [[u for t in range(t)] for u in (1, 2)]\n"),
            ("EDITS = [t for t in (1, 2) if t]\n", "EDITS = [t for t in (1, 2)]\n"),
        ):
            with self.subTest(after):
                self.assert_not_a_copy(before, after)

    def test_a_moved_comprehension_reading_a_name_of_the_module_is_unequal(self) -> None:
        """The first iterable is read outside the comprehension; a := in it binds a name of the module."""
        before = IMPORTS + "\nFIRST = (lambda t: t, lambda t: -t)\n"
        to_head = SCOPES_AFTER + "\n\ndef len(x):\n    return 1\n"
        text = "EDITS = [len for len in len]\n"
        self.assertEqual(_moved(text, text, "EDITS", from_head=before, to_head=to_head), _not_a_copy("EDITS"))
        text = "EDITS = [(u := t) for t in (1, 2)]\n"
        along = f"moves[0]: the statement that binds {M_FROM}:EDITS also binds u, which does not move"
        got = _moved(text, text, "EDITS", from_head=before, to_head=to_head)
        self.assertEqual(got, (2, [f"renamecheck: {along}", "renamecheck: refused"]))

    def test_a_moved_comprehension_storing_into_an_object_of_the_module_is_unequal(self) -> None:
        heads = (IMPORTS + f"\nif KEEPS:\n    d = {held}\n" for held in ("{}", "{1: 1}"))
        text = "EDITS = [0 for d[0] in (1, 2)]\n"
        code, lines = _moved(text, text, "EDITS", from_head=next(heads), to_head=next(heads))
        self.assertNotEqual(code, 0, lines)

    def test_a_comprehensions_variable_renamed_with_the_module_name_it_shares_is_unequal(self) -> None:
        before = {A: "t = 1\nL = [t for t in (1, 2)]\nM = t\n"}
        for after in ("u = 1\nL = [t for t in (1, 2)]\nM = t\n", "u = 1\nL = [u for t in (1, 2)]\nM = u\n"):
            with self.subTest(after):
                verdict = _compare(before, {A: after}, _map(py=(("gate.canary.a", "t", "u"),)))
                self.assertNotEqual((verdict.refused, verdict.differ), ((), ()))

    def test_a_nested_lambda_moves(self) -> None:
        self.assert_moves("EDITS = lambda t: lambda u: (lambda t: t + u)(t)\n")
        self.assert_not_a_copy("EDITS = lambda t: lambda u: t\n", "EDITS = lambda t: lambda u: u\n")

    def test_a_scope_in_a_decorator_or_a_default_moves(self) -> None:
        skip = '@unittest.skipIf(any(t for t in (0,)), "no")\n'
        self.assert_moves(f"{skip}{skip}def edit(x=lambda t: t):\n    return x(1)\n", "edit")

    def test_a_moved_lambda_reading_another_object_of_its_name_is_unequal(self) -> None:
        text = "EDITS = lambda t: len(t)\n"
        self.assert_moves(text)
        self.assert_not_a_copy(text, text, to_head=SCOPES_AFTER + "\n\ndef len(x):\n    return 1\n")

    def test_a_moved_lambda_reading_another_import_of_its_name_is_unequal(self) -> None:
        from_head, to_head = (IMPORTS + f"from json import {name} as f\nKEPT = f\n" for name in ("dumps", "loads"))
        text = "EDITS = lambda t: f(t)\n"
        self.assertEqual(_moved(text, text, "EDITS", from_head=from_head, to_head=to_head), _not_a_copy("EDITS"))
        self.assertEqual(_moved(text, text, "EDITS", from_head=from_head, to_head=from_head)[0], 0)

    def test_two_lambdas_swapped_in_one_statement_are_unequal(self) -> None:
        first, second = "lambda t: t + 1", "lambda t: t + 2"
        self.assert_not_a_copy(f"EDITS = ({first}, {second})\n", f"EDITS = ({second}, {first})\n")

    def test_a_scope_is_counted_within_its_statement(self) -> None:
        source = "t = 1\nA = lambda t: t\nB = (\n    lambda t: t,\n    lambda u: tuple(t for t in u),\n)\n"
        module = rename_scopes.index_modules({FROM: source})[M_FROM]
        names = rename_scopes.references({M_FROM: module}, M_FROM)
        keys = [
            (node.lineno, rename_scopes.statement_scope_key(module, found))
            for node, found in names.items()
            if isinstance(found, rename_scopes.Binding) and found.holder > 0
        ]
        self.assertEqual(sorted(keys), [(2, "#t@1"), (4, "#t@1"), (5, "#t@2"), (5, "#t@2"), (5, "#u@1")])

    def test_a_lambda_of_a_statement_sharing_its_line_is_unequal(self) -> None:
        """A scope is placed by its line, which here names two statements: the move is refused, though it is a copy."""
        lines = "EDITS = lambda t: t{}OTHER = 1\n"
        apart, together = lines.format("\n"), lines.format("; ")
        self.assert_moves(apart, "EDITS", "OTHER")
        self.assert_not_a_copy(together, together, "EDITS", "OTHER")
