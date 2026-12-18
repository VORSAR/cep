"""The Python proof's removals and body changes (gate/bench/rename_pybodies.py), and the reach the test ledger shares,
on in-memory module sets."""

import json
import unittest

from gate.bench import rename_map, rename_pybodies, renamecheck

A = "gate/zz/tests/test_a.py"
S = "gate/zz/tests/support_a.py"
MA, MS = "gate.zz.tests.test_a", "gate.zz.tests.support_a"

REACH_A = '''"""Tests of a."""

import unittest

from gate.zz.tests.support_a import shared

TABLE = [1, 2]
OTHER_TABLE = [3]


class Fake:
    def write(self, x):
        return norm(x)

    def unused(self):
        return 0


def norm(x):
    return x


def only_b():
    return OTHER_TABLE


class ATest(unittest.TestCase):
    def check(self, x):
        self.assertEqual(x, 1)

    def test_a(self):
        f = Fake()
        self.check(f.write(TABLE[0]) + shared())

    def test_b(self):
        self.assertTrue(only_b())
'''
REACH_S = "def shared():\n    return inner()\n\n\ndef inner():\n    return 0\n\n\ndef unrelated():\n    return 1\n"


class ReachTest(unittest.TestCase):
    """reached_helpers: every module-level name and method a root reaches, a class's methods through any use of it."""

    def test_reached_helpers_follows_a_class_to_its_methods(self) -> None:
        reached = rename_pybodies.reached_helpers({A: REACH_A, S: REACH_S}, [f"{MA}:ATest.test_a"])
        self.assertEqual(
            reached,
            {
                f"{MA}:ATest.check",
                f"{MA}:Fake",
                f"{MA}:Fake.unused",
                f"{MA}:Fake.write",
                f"{MA}:TABLE",
                f"{MA}:norm",
                f"{MS}:inner",
                f"{MS}:shared",
            },
        )

    def test_a_root_may_be_a_test_id(self) -> None:
        reached = rename_pybodies.reached_helpers({A: REACH_A, S: REACH_S}, [f"py:{MA}.ATest.test_b"])
        self.assertEqual(reached, {f"{MA}:OTHER_TABLE", f"{MA}:only_b"})

    def test_a_root_naming_nothing_reaches_nothing(self) -> None:
        self.assertEqual(rename_pybodies.reached_helpers({A: REACH_A}, [f"{MA}:ATest.test_none"]), frozenset())


if __name__ == "__main__":
    unittest.main()


B = "gate/zz/tests/test_b.py"
MB = "gate.zz.tests.test_b"
PLANT = "docs/sprints/s1-1c-13-plants/TR-1.json"

BODY = '''"""Tests of a."""

import unittest


def only_one(x):
    return x + 1


def shared(x):
    return x * 2


class Fake:
    def write(self, x):
        return x


class OneTest(unittest.TestCase):
    def setUp(self):
        self.n = 1

    def test_one(self):
        self.assertEqual(only_one(1), 2)
        self.assertEqual(shared(1), 2)

    def test_two(self):
        self.assertEqual(shared(2), 4)

    def test_three(self):
        self.assertEqual(Fake().write(3), 3)
'''


def _map(**keys: object) -> rename_map.RenameMap:
    data = {"schema": 2, "commit": "test: a body", **keys}
    return rename_map.load_map("test", json.dumps(data).encode())


def _removed(*ids: str, what: str = "test") -> rename_map.RenameMap:
    return _map(removed=[{"id": i, "what": what, "proof": {"plants": [PLANT]}} for i in ids])


def _changed(*ids: str) -> rename_map.RenameMap:
    return _map(changed=[{"id": i, "finding": "G8-1", "proof": {"plants": [PLANT]}} for i in ids])


def _verdict(before: dict[str, str], after: dict[str, str], rmap: rename_map.RenameMap) -> tuple[int, list[str]]:
    changed = frozenset(p for p in before.keys() | after.keys() if before.get(p) != after.get(p))
    return renamecheck.verdict_lines(renamecheck.compare_group(before, after, rmap, changed))


def _ground(*findings: tuple[str, str]) -> tuple[int, list[str]]:
    """The verdict on a commit a side of which breaks the reach rule: the rule's finding on each (side, finding)."""
    lines = [f"{side}: {finding}; the proof relies on the testreach rule" for side, finding in findings]
    return 2, [f"renamecheck: {line}" for line in (*lines, "refused")]


def _whole_module(name: str) -> str:
    return f"{name} is set-up for the whole module; put it in the test's class"


STATEMENT = "this statement runs as the module loads; move it into a test or a class's setUp"


def _without(text: str, block: str) -> str:
    assert block in text, block
    return text.replace(block, "", 1)


TEST_ONE = (
    "    def test_one(self):\n        self.assertEqual(only_one(1), 2)\n        self.assertEqual(shared(1), 2)\n\n"
)
ONLY_ONE = "def only_one(x):\n    return x + 1\n\n\n"


class RemovalTest(unittest.TestCase):
    """compare_removed (the design note's §3.5)."""

    def test_removed_test_with_its_only_helper_is_equal(self) -> None:
        after = _without(_without(BODY, TEST_ONE), ONLY_ONE)
        code, lines = _verdict({A: BODY}, {A: after}, _removed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual(code, 0, lines)
        self.assertIn(f"renamecheck: removed with py:{MA}.OneTest.test_one: {MA}.only_one", lines)

    def test_removed_test_still_defined_is_unequal(self) -> None:
        after = _without(BODY, ONLY_ONE).replace("only_one(1), 2", "2, 2")
        code, lines = _verdict({A: BODY}, {A: after}, _removed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual(code, 1)
        self.assertIn(f"renamecheck: removed[0]: py:{MA}.OneTest.test_one is still a test after", lines)

    def test_removal_dropping_a_helper_another_test_uses_is_unequal(self) -> None:
        after = _without(_without(_without(BODY, TEST_ONE), ONLY_ONE), "def shared(x):\n    return x * 2\n\n\n")
        code, lines = _verdict({A: BODY}, {A: after}, _removed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual((code, lines[-1]), (1, f"renamecheck: {MA}: shared differs"))

    def test_test_removed_without_an_entry_is_named(self) -> None:
        after = _without(
            _without(BODY, TEST_ONE), "    def test_two(self):\n        self.assertEqual(shared(2), 4)\n\n"
        )
        code, lines = _verdict({A: BODY}, {A: _without(after, ONLY_ONE)}, _removed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual(code, 1)
        self.assertIn(f"renamecheck: py:{MA}.OneTest.test_two is removed and the map does not list it", lines)

    def test_removal_changing_setupmodule_is_refused(self) -> None:
        after = _without(_without(BODY, TEST_ONE), ONLY_ONE) + "\n\ndef setUpModule():\n    pass\n"
        code, lines = _verdict({A: BODY}, {A: after}, _removed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual((code, lines), _ground(("after", f"{A}:26: {_whole_module('setUpModule')}")))

    def test_removal_dropping_a_module_level_call_is_refused(self) -> None:
        before = BODY + "\n\nunittest.addModuleCleanup(print)\n"
        after = _without(_without(BODY, TEST_ONE), ONLY_ONE)
        code, lines = _verdict({A: before}, {A: after}, _removed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual(
            (code, lines),
            _ground(
                ("before", f"{A}:34: {_whole_module('addModuleCleanup')}"),
                ("before", f"{A}:34: {STATEMENT}"),
            ),
        )

    def test_removal_changing_setup_of_a_class_with_a_kept_test_is_refused(self) -> None:
        after = _without(_without(BODY, TEST_ONE), ONLY_ONE).replace("self.n = 1", "self.n = 2")
        code, lines = _verdict({A: BODY}, {A: after}, _removed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual(
            (code, lines[0]), (2, f"renamecheck: {MA}: OneTest.setUp is harness; a removal does not change it")
        )

    def test_inherited_run_removed_outside_a_split_is_refused(self) -> None:
        code, lines = _verdict({A: BODY}, {A: BODY}, _removed(f"py:{MA}.OneTest.test_one", what="inherited-run"))
        self.assertEqual(
            (code, lines[0]),
            (2, "renamecheck: removed[0]: an inherited run is removed only by the split that causes it"),
        )

    def test_removed_id_not_a_test_before_is_refused(self) -> None:
        code, lines = _verdict({A: BODY}, {A: BODY}, _removed(f"py:{MA}.OneTest.test_none"))
        self.assertEqual(
            (code, lines[0]),
            (2, f"renamecheck: removed[0]: py:{MA}.OneTest.test_none is not a test at the before side"),
        )

    def test_removal_with_plant_files_is_not_refused_as_unpaired(self) -> None:
        after = {A: _without(_without(BODY, TEST_ONE), ONLY_ONE), PLANT: "{}\n"}
        code, lines = _verdict({A: BODY}, after, _removed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual(code, 0, lines)

    def test_unnamed_plant_directory_file_is_refused_as_unpaired(self) -> None:
        other = "docs/sprints/s1-1c-13-plants/TR-9.json"
        after = {A: _without(_without(BODY, TEST_ONE), ONLY_ONE), PLANT: "{}\n", other: "{}\n"}
        code, lines = _verdict({A: BODY}, after, _removed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual(code, 2)
        self.assertIn(f"renamecheck: {other} is added or deleted and no files or packages entry pairs it", lines)


class BodyChangeTest(unittest.TestCase):
    """compare_changed (the design note's §3.6)."""

    def test_changed_test_body_listed_is_equal(self) -> None:
        after = BODY.replace("self.assertEqual(shared(2), 4)", "self.assertEqual(shared(3), 6)")
        code, lines = _verdict({A: BODY}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(code, 0, lines)

    def test_body_change_outside_the_changed_tests_is_unequal(self) -> None:
        after = BODY.replace("self.assertEqual(shared(2), 4)", "self.assertEqual(shared(3), 6)").replace(
            "return x * 2", "return x + x"
        )
        code, lines = _verdict({A: BODY}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(code, 1)
        self.assertEqual(
            lines[0],
            f"renamecheck: {MA}.shared differs and is used by {MA}.OneTest.test_one ({A}:25); "
            "list every test it changes",
        )

    def test_unlisted_test_body_changed_is_named(self) -> None:
        after = BODY.replace("self.assertEqual(shared(2), 4)", "self.assertEqual(shared(3), 6)").replace(
            "write(3), 3", "write(4), 4"
        )
        code, lines = _verdict({A: BODY}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(
            (code, lines), (1, [f"renamecheck: {MA}: OneTest.test_three differs and changed does not list it"])
        )

    def test_body_change_editing_a_fake_method_another_test_builds_is_unequal(self) -> None:
        before = BODY.replace("self.assertEqual(shared(2), 4)", "self.assertEqual(Fake().write(2), 2)")
        after = before.replace("        return x\n", "        return x + 0\n").replace("write(2), 2", "write(5), 5")
        code, lines = _verdict({A: before}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(code, 1)
        self.assertEqual(
            lines[0],
            f"renamecheck: {MA}.Fake.write differs and is used by {MA}.OneTest.test_three ({A}:31); "
            "list every test it changes",
        )

    def test_body_change_adding_a_module_level_call_is_refused(self) -> None:
        after = BODY + "\n\nunittest.addModuleCleanup(print)\n"
        code, lines = _verdict({A: BODY}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(
            (code, lines),
            _ground(
                ("after", f"{A}:34: {_whole_module('addModuleCleanup')}"),
                ("after", f"{A}:34: {STATEMENT}"),
            ),
        )

    def _adding_a_file(self, path: str, text: str) -> tuple[int, list[str]]:
        after = BODY.replace("self.assertEqual(shared(2), 4)", "self.assertEqual(shared(3), 6)")
        return _verdict({A: BODY}, {A: after, path: text}, _changed(f"py:{MA}.OneTest.test_two"))

    def test_a_new_packages_empty_init_is_equal(self) -> None:
        for path in ("gate/zz/new/__init__.py", "gate/zz/new/tests/__init__.py"):
            for text in ("", '"""The package."""\n', "# a comment\n"):
                with self.subTest(path=path, text=text):
                    code, lines = self._adding_a_file(path, text)
                    self.assertEqual(code, 0, lines)

    def test_a_new_packages_init_with_code_is_refused(self) -> None:
        path = "gate/zz/new/__init__.py"
        for text in ("X = 1\n", '"""The package."""\n\nimport os\n', '"""One."""\n"""Two."""\n'):
            with self.subTest(text):
                code, lines = self._adding_a_file(path, text)
                want = f"renamecheck: changed: {path} is not a test file; a body change changes test files only"
                self.assertEqual((code, lines[0]), (2, want))
        # one that was there before is no new package's
        before = {A: BODY, path: "X = 1\n"}
        after = {A: BODY.replace("shared(2), 4", "shared(3), 6"), path: ""}
        code, lines = _verdict(before, after, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(code, 2, lines)

    def test_body_change_editing_setup_of_a_class_with_an_unlisted_test_is_refused(self) -> None:
        after = BODY.replace("self.n = 1", "self.n = 2")
        code, lines = _verdict({A: BODY}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(
            (code, lines[0]), (2, f"renamecheck: {MA}: OneTest.setUp is harness; a body change does not change it")
        )

    def test_split_into_a_new_module_listing_every_test_is_equal(self) -> None:
        new = (
            '"""Split tests."""\n\nimport unittest\n\nfrom gate.zz.tests.test_a import shared\n\n\n'
            "class TwoTest(unittest.TestCase):\n    def test_two_a(self):\n        self.assertEqual(shared(2), 4)\n"
        )
        rmap = _map(
            changed=[
                {
                    "id": f"py:{MA}.OneTest.test_two",
                    "finding": "G8-1",
                    "into": [f"py:{MB}.TwoTest.test_two_a"],
                    "proof": {"plants": [PLANT]},
                },
                {"id": f"py:{MB}.TwoTest.test_two_a", "finding": "G8-1", "proof": {"plants": [PLANT]}},
            ]
        )
        after = _without(BODY, "    def test_two(self):\n        self.assertEqual(shared(2), 4)\n\n")
        code, lines = _verdict({A: BODY}, {A: after, B: new}, rmap)
        self.assertEqual(code, 0, lines)

    def test_body_change_in_a_production_module_is_refused(self) -> None:
        prod = "gate/zz/thing.py"
        after = {A: BODY.replace("shared(2), 4", "shared(3), 6"), prod: "X = 2\n"}
        code, lines = _verdict({A: BODY, prod: "X = 1\n"}, after, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(
            (code, lines[0]),
            (2, f"renamecheck: changed: {prod} is not a test file; a body change changes test files only"),
        )

    def test_changed_id_at_neither_side_is_refused(self) -> None:
        code, lines = _verdict({A: BODY}, {A: BODY}, _changed(f"py:{MA}.OneTest.test_none"))
        self.assertEqual(
            (code, lines[0]), (2, f"renamecheck: changed[0]: py:{MA}.OneTest.test_none is at neither side")
        )

    def test_body_change_with_plant_files_is_not_refused_as_unpaired(self) -> None:
        after = {A: BODY.replace("shared(2), 4", "shared(3), 6"), PLANT: "{}\n"}
        code, lines = _verdict({A: BODY}, after, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(code, 0, lines)


class UnusedImportTest(unittest.TestCase):
    """An import, or a name in one, that nothing in the module uses after a removal or body change may be dropped, and
    the proof prints it; every other import change differs but an added one (AddedImportTest)."""

    WITH_OS = BODY.replace("import unittest\n", "import os\nimport unittest\n").replace(
        "self.assertEqual(only_one(1), 2)", "self.assertEqual(only_one(1), 2)\n        self.assertTrue(os.sep)"
    )

    def test_removal_dropping_an_import_only_removed_code_used_is_equal_and_printed(self) -> None:
        one = TEST_ONE.replace("2)\n        self", "2)\n        self.assertTrue(os.sep)\n        self")
        after = _without(_without(_without(self.WITH_OS, one), ONLY_ONE), "import os\n")
        code, lines = _verdict({A: self.WITH_OS}, {A: after}, _removed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual(code, 0, lines)
        self.assertIn(f"renamecheck: {MA}: import os dropped; nothing uses it after", lines)

    def test_removal_dropping_an_import_still_used_is_unequal(self) -> None:
        before = self.WITH_OS.replace("shared(2), 4)", "shared(2), 4)\n        self.assertTrue(os.sep)")
        one = TEST_ONE.replace("2)\n        self", "2)\n        self.assertTrue(os.sep)\n        self")
        after = _without(_without(_without(before, one), ONLY_ONE), "import os\n")
        code, lines = _verdict({A: before}, {A: after}, _removed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 1 differs"]))

    def test_body_change_dropping_one_name_of_a_from_import_is_equal_and_printed(self) -> None:
        before = BODY.replace("import unittest\n", "import unittest\nfrom os import path, sep\n").replace(
            "self.assertEqual(shared(2), 4)", "self.assertTrue(sep)\n        self.assertTrue(path)"
        )
        after = before.replace("from os import path, sep\n", "from os import path\n").replace(
            "self.assertTrue(sep)\n        ", ""
        )
        code, lines = _verdict({A: before}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(code, 0, lines)
        self.assertIn(f"renamecheck: {MA}: import sep dropped; nothing uses it after", lines)


class DropHarnessImportTest(unittest.TestCase):
    def test_dropping_an_import_that_binds_a_harness_name_is_refused(self) -> None:
        # nothing in the module reads the name, but unittest does
        after = BODY.replace("self.assertEqual(shared(2), 4)", "self.assertEqual(shared(3), 6)")
        for name in ("setUpModule", "tearDownModule", "load_tests", "__getattr__", "__dir__"):
            with self.subTest(name):
                before = BODY.replace("import unittest\n", f"import unittest\nfrom os import getcwd as {name}\n")
                code, lines = _verdict({A: before}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
                self.assertEqual((code, lines), _ground(("before", f"{A}:4: {_whole_module(name)}")))


class DropReadByNameTest(unittest.TestCase):
    """A body change or a removal does not drop an import that other code may read by the name's spelling."""

    B = "gate/zz/tests/test_b.py"

    def _dropping_os(self, b: str, note: str = "x") -> tuple[int, list[str]]:
        """The verdict on a body change of test_two that stops reading os, whose import the commit drops, beside b."""
        before = BODY.replace("import unittest\n", "import os\nimport unittest\n").replace(
            "self.assertEqual(shared(2), 4)", f"self.assertTrue(os.sep, {note!r})"
        )
        after = BODY.replace("self.assertEqual(shared(2), 4)", f"self.assertTrue(shared(2), {note!r})")
        return _verdict({A: before, self.B: b}, {A: after, self.B: b}, _changed(f"py:{MA}.OneTest.test_two"))

    def test_dropping_an_import_another_module_reads_is_refused(self) -> None:
        """The rule names the reader: at the after side the module no longer binds what is read from it."""
        value = f"test_a is the test module {MA} used as a value; read its names as test_a.<attribute>"
        gone = f"{MA} binds no os the check can see"
        patch = "unittest.mock.patch finds a module or its names at run time; import what is read"
        for b, findings in (
            (
                f'from unittest import mock\n\nPATCH = mock.patch("{MA}.os.sep", "/q")\n',
                {"before": patch, "after": patch},
            ),
            ("from gate.zz.tests import test_a\n\nSEP = test_a.os.sep\n", {"after": gone}),
            (
                'from gate.zz.tests import test_a\n\nOS = getattr(test_a, "os", None)\n',
                {"before": value, "after": value},
            ),
            (f"\n\nfrom {MA} import os\n", {"after": gone}),
        ):
            with self.subTest(b):
                want = _ground(*((side, f"{B}:3: {finding}") for side, finding in findings.items()))
                self.assertEqual(self._dropping_os(b), want)

    def test_dropping_an_import_its_own_module_looks_up_by_name_is_refused(self) -> None:
        b = "def names():\n    return globals()['os']\n"
        found = f"{B}:2: globals finds a module or its names at run time; import what is read"
        self.assertEqual(self._dropping_os(b), _ground(("before", found), ("after", found)))

    def test_dropping_an_import_its_own_module_spells_in_a_string_is_equal_and_printed(self) -> None:
        """A string is data: the calls that could turn one into a name are refused."""
        code, lines = self._dropping_os("", note="os")
        self.assertEqual(code, 0, lines)
        self.assertIn(f"renamecheck: {MA}: import os dropped; nothing uses it after", lines)

    def test_dropping_an_import_of_a_class_with_tests_is_unequal(self) -> None:
        for name, code in (("ExtraTest", 1), ("KIND", 1), ("alive", 0)):
            with self.subTest(name):
                before = _with_import(BODY, f"from {MS} import {name}").replace(TWO_READS, f"self.assertTrue({name})")
                got = _verdict({A: before, S: S_NAMES}, {A: BODY, S: S_NAMES}, _changed(f"py:{MA}.OneTest.test_two"))
                self.assertEqual(got[0], code, got[1])
                two = "    def test_two(self):\n        self.assertTrue(" + name + ")\n\n"
                got = _verdict(
                    {A: before, S: S_NAMES},
                    {A: _without(_without(before, two), f"from {MS} import {name}\n"), S: S_NAMES},
                    _removed(f"py:{MA}.OneTest.test_two"),
                )
                self.assertEqual(got[0], code, got[1])

    def test_dropping_an_import_of_a_module_the_rule_does_not_judge_is_unequal(self) -> None:
        """Who reads a product module's names is not in sight, so a removal takes none out of one."""
        product = "gate/zz/work.py"
        after = _without(_without(BODY, TEST_ONE), ONLY_ONE)
        code, lines = _verdict(
            {A: BODY, product: "import os\n\nX = 1\n"},
            {A: after, product: "X = 1\n"},
            _removed(f"py:{MA}.OneTest.test_one"),
        )
        self.assertEqual((code, lines), (1, ["renamecheck: gate.zz.work: X differs"]))

    def test_a_split_off_module_that_imports_a_class_with_tests_is_unequal(self) -> None:
        for name, code in (("ExtraTest", 1), ("alive", 0)):
            with self.subTest(name):
                two = f"class TwoTest(unittest.TestCase):\n    def test_two(self):\n        self.assertTrue({name})\n"
                new = f"import unittest\n\nfrom {MS} import {name}\n\n\n{two}"
                gone = "    def test_two(self):\n        self.assertEqual(shared(2), 4)\n\n"
                got = _verdict(
                    {A: BODY, S: S_NAMES},
                    {A: _without(BODY, gone), B: new, S: S_NAMES},
                    _changed(f"py:{MA}.OneTest.test_two", f"py:{MB}.TwoTest.test_two"),
                )
                self.assertEqual(got[0], code, got[1])
                if code:
                    self.assertIn(f"renamecheck: {MB}: import ExtraTest may bring tests", got[1])

    def test_a_split_off_module_with_a_main_block_is_equal(self) -> None:
        two = "class TwoTest(unittest.TestCase):\n    def test_two(self):\n        self.assertTrue(2)\n"
        main = '\n\nif __name__ == "__main__":\n    unittest.main()\n'
        gone = "    def test_two(self):\n        self.assertEqual(shared(2), 4)\n\n"
        listed = _changed(f"py:{MA}.OneTest.test_two", f"py:{MB}.TwoTest.test_two")
        for tail, code in ((main, 0), ("\n\ndel unittest\n", 0), ("\n\ndel helper\n", 1), ("\n\ndel TwoTest\n", 1)):
            with self.subTest(tail):
                after = {A: _without(BODY, gone), B: f"import unittest\n\n\n{two}{tail}"}
                got = _verdict({A: BODY}, after, listed)
                self.assertEqual(got[0], code, got[1])
        before = {A: BODY, B: f"import unittest\n\n\n{two}{main}"}
        code, lines = _verdict(before, {A: BODY}, _removed(f"py:{MB}.TwoTest.test_two"))
        self.assertEqual(code, 0, lines)

    def test_dropping_an_import_a_message_only_mentions_is_equal_and_printed(self) -> None:
        b = 'from gate.zz.tests import test_a\n\nNOTE = test_a.shared, "the os path"\n'
        code, lines = self._dropping_os(b, note="os-release is read")
        self.assertEqual(code, 0, lines)
        self.assertIn(f"renamecheck: {MA}: import os dropped; nothing uses it after", lines)


ADD_OS = BODY.replace("import unittest\n", "import os\nimport unittest\n")
TWO_READS = "self.assertEqual(shared(2), 4)"
OS_ADDED = f"renamecheck: {MA}: import os added; only changed bodies read it"
BODY_TWO = BODY.replace("class OneTest", "def two():\n    return 2\n\n\nclass OneTest").replace(
    TWO_READS, "self.assertEqual(two(), 2)"
)


def _with_import(text: str, statement: str) -> str:
    """text with statement added after its import unittest."""
    return text.replace("import unittest\n", f"import unittest\n{statement}\n")


# A support module whose names an added import may bring: a function, a constant, a test class and a name bound to it.
S_NAMES = (
    "import unittest\n\nLIMIT = 3\n\n\ndef alive(pid):\n    return pid > 0\n\n\n"
    "class ExtraTest(unittest.TestCase):\n    def test_extra(self):\n        self.assertTrue(True)\n\n\n"
    "KIND = ExtraTest\n"
)


def _adding(statement: str, read: str, before: str = BODY) -> tuple[int, list[str]]:
    """The verdict on a body change of test_two that adds statement after import unittest and reads it by read."""
    after = _with_import(before, statement).replace(TWO_READS, read)
    return _verdict({A: before, S: S_NAMES}, {A: after, S: S_NAMES}, _changed(f"py:{MA}.OneTest.test_two"))


class AddedImportTest(unittest.TestCase):
    """A body change may add an import, or a name to one, when every occurrence of each name it binds at the after side
    lies inside a listed test or a function the proof accepts as changed with them, and it brings a module, a function
    or constant of a repository module, or a standard library name that is no test class; the proof prints it. A name
    read anywhere else, a name the module bound before, a builtin, a unittest harness name, a dunder name, a repository
    class or a name bound to one, a standard library test class, a name the proof cannot look up, a name bound twice or
    bound again inside a changed body, a * import or a name nothing reads differs at the import."""

    def test_body_change_adding_an_import_only_the_changed_test_reads_is_equal_and_printed(self) -> None:
        after = ADD_OS.replace(TWO_READS, "self.assertTrue(os.sep)")
        code, lines = _verdict({A: BODY}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(code, 0, lines)
        self.assertIn(OS_ADDED, lines)

    def test_body_change_adding_a_name_to_an_import_only_the_changed_test_reads_is_equal_and_printed(self) -> None:
        before = _with_import(BODY, f"from {MS} import LIMIT").replace(
            "self.assertEqual(shared(1), 2)", "self.assertEqual(shared(1), 2)\n        self.assertTrue(LIMIT)"
        )
        after = before.replace(f"from {MS} import LIMIT\n", f"from {MS} import LIMIT, alive\n").replace(
            TWO_READS, "self.assertTrue(alive(1))"
        )
        code, lines = _verdict({A: before, S: S_NAMES}, {A: after, S: S_NAMES}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(code, 0, lines)
        self.assertIn(f"renamecheck: {MA}: import alive added; only changed bodies read it", lines)

    def test_body_change_adding_a_function_of_a_support_module_is_equal_and_printed(self) -> None:
        code, lines = _adding(f"from {MS} import alive", "self.assertTrue(alive(1))")
        self.assertEqual(code, 0, lines)
        self.assertIn(f"renamecheck: {MA}: import alive added; only changed bodies read it", lines)

    def test_body_change_adding_a_constant_of_a_support_module_is_equal_and_printed(self) -> None:
        code, lines = _adding(f"from {MS} import LIMIT", "self.assertEqual(LIMIT, 3)")
        self.assertEqual(code, 0, lines)
        self.assertIn(f"renamecheck: {MA}: import LIMIT added; only changed bodies read it", lines)

    def test_body_change_adding_a_support_module_is_equal_and_printed(self) -> None:
        code, lines = _adding("from gate.zz.tests import support_a", "self.assertTrue(support_a.alive(1))")
        self.assertEqual(code, 0, lines)
        self.assertIn(f"renamecheck: {MA}: import support_a added; only changed bodies read it", lines)

    def test_body_change_importing_a_name_read_on_the_module_is_refused(self) -> None:
        # unittest reads setUpModule and load_tests through the module's __getattr__, and its names through __dir__
        names = ("setUpModule", "tearDownModule", "load_tests", "__getattr__", "__dir__", "__path__")
        for source in (f"from {MS} import alive", "import os", "from os import getcwd"):
            for name in names:
                with self.subTest(source=source, name=name):
                    got = _adding(f"{source} as {name}", "self.assertTrue(shared(2))")
                    self.assertEqual(got, _ground(("after", f"{A}:4: {_whole_module(name)}")))

    def test_body_change_importing_a_function_as_a_private_name_is_equal_and_printed(self) -> None:
        for name in ("_alive", "__alive", "alive__"):
            with self.subTest(name):
                code, lines = _adding(f"from {MS} import alive as {name}", f"self.assertTrue({name}(1))")
                self.assertEqual(code, 0, lines)
                self.assertIn(f"renamecheck: {MA}: import {name} added; only changed bodies read it", lines)

    def test_body_change_importing_a_test_class_is_unequal(self) -> None:
        code, lines = _adding(f"from {MS} import ExtraTest", "self.assertTrue(ExtraTest)")
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 2 differs"]))

    def test_body_change_importing_a_name_bound_to_a_class_is_unequal(self) -> None:
        code, lines = _adding(f"from {MS} import KIND", "self.assertTrue(KIND)")
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 2 differs"]))

    def _importing(self, binding: str) -> tuple[int, list[str]]:
        """The verdict on a body change of test_two that imports X, which binding adds to the support module."""
        support = S_NAMES + "\n\n" + binding + "\n"
        after = _with_import(BODY, f"from {MS} import X").replace(TWO_READS, "self.assertTrue(X)")
        sides = {A: BODY, S: support}, {A: after, S: support}
        return _verdict(*sides, _changed(f"py:{MA}.OneTest.test_two"))

    def _refused(self, bindings: dict[str, tuple[int, str]]) -> None:
        """Each binding's support module breaks the reach rule at its (line after S_NAMES's, finding), at both sides."""
        first = S_NAMES.count("\n") + 3  # the line a binding starts on
        for binding, (line, finding) in bindings.items():
            with self.subTest(binding):
                found = f"{S}:{first - 1 + line}: {finding}"
                self.assertEqual(self._importing(binding), _ground(("before", found), ("after", found)))

    def _unequal(self, bindings: tuple[str, ...]) -> None:
        for binding in bindings:
            with self.subTest(binding):
                self.assertEqual(self._importing(binding), (1, [f"renamecheck: {MA}: statement 2 differs"]))

    def test_body_change_importing_a_name_a_call_may_bind_to_a_class_is_unequal(self) -> None:
        self._unequal(
            (
                "def _make():\n    class Made(unittest.TestCase):\n        def test_made(self):\n            pass\n\n"
                "    return Made\n\n\nX = _make()",
                "X = max([ExtraTest], key=str)",
                "X = {'a': ExtraTest}.pop('a')",
            )
        )
        effect = "X's value has an effect as the module loads: "
        self._refused(
            {
                "X = unittest.skip('x')(ExtraTest)": (1, effect + "calls unittest.skip('x')"),
                "import typing\n\nX = typing.cast(type, ExtraTest)": (3, effect + "typing.cast"),
                "import builtins\n\nX = builtins.type('X', (unittest.TestCase,), {})": (3, effect + "builtins.type"),
                "X = type('X', (unittest.TestCase,), {})": (1, effect + "type"),
                "X = (lambda: ExtraTest)()": (1, effect + "calls lambda: ExtraTest"),
            }
        )

    def test_body_change_importing_a_decorated_function_or_a_decorated_class_is_unequal(self) -> None:
        as_case = "def _as_case(f):\n    return ExtraTest\n\n\n"
        self._unequal(
            (
                f"{as_case}@_as_case\ndef X():\n    pass",
                f"{as_case}@_as_case\nasync def X():\n    pass",
                f"{as_case}@_as_case\nclass X:\n    pass",
            )
        )

    def test_body_change_importing_a_constructor_call_whose_name_is_bound_again_is_unequal(self) -> None:
        self._unequal(
            (
                "def frozenset(x):\n    return ExtraTest\n\n\nX = frozenset(())",
                "import re\n\nre = LIMIT\nX = re.compile('a')",
                "X = os.path.join('a', 'b')",
            )
        )
        effect = "X's value has an effect as the module loads: "
        self._refused(
            {
                "class re:\n    compile = staticmethod(lambda p: ExtraTest)\n\n\nX = re.compile('a')": (
                    5,
                    effect + "re.compile()",
                ),
                f"import {MS} as os\n\nX = os.path.join('a', 'b')": (3, f"{MS} binds no path the check can see"),
                "from json import *\n\nX = str(1)": (1, "star import from json; import each name"),
            }
        )

    def test_body_change_importing_a_name_an_unpacking_binds_to_a_class_is_unequal(self) -> None:
        self._unequal(
            (
                "X, Y = ExtraTest, 1",
                "[Y, X] = 1, ExtraTest",
                "Y, (X, Z) = 1, (ExtraTest, 2)",
                "*Y, X = 1, 2, ExtraTest",
                "Y, X = {'a': ExtraTest, 'b': 1}.items()",
            )
        )

    def test_body_change_importing_an_operators_result_on_a_value_the_proof_does_not_know_is_unequal(self) -> None:
        self._unequal(("X = 1 + (2 if LIMIT else KIND)", "X = LIMIT < KIND", "X = X + 1"))
        plain = "class _Meta(type):\n    def __or__(cls, other):\n        return ExtraTest\n\n\n"
        plain += "class _Plain(metaclass=_Meta):\n    pass\n\n\nX = _Plain | 1"
        mock = "unittest.mock as a value finds a module or its names at run time; import what is read"
        self._refused(
            {
                plain: (6, "_Plain's value has an effect as the module loads: a metaclass"),
                "X = -unittest.mock": (1, mock),
            }
        )

    def test_body_change_importing_a_constant_of_each_known_form_is_equal_and_printed(self) -> None:
        for binding in (
            "X = frozenset({'a', 'b'})",
            "X = tuple(sorted(str(n) for n in range(LIMIT)))",
            "import re\n\nX = re.compile(r'a+')",
            "import os\n\nX = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'testdata')",
            "import os.path\n\nX = os.path.dirname(__file__)",
            "X = 'a' * 40 + f'{LIMIT}'",
            "X: int = LIMIT + 1",
            "X = -LIMIT < 2",
            "X = {'a': KIND}",
            "X, Y = 'a', ExtraTest",
            "Y = X = 3",
            "def X():\n    return ExtraTest",
        ):
            with self.subTest(binding):
                code, lines = self._importing(binding)
                self.assertEqual(code, 0, lines)
                self.assertIn(f"renamecheck: {MA}: import X added; only changed bodies read it", lines)

    def test_body_change_importing_a_submodule_its_package_binds_to_something_else_is_refused(self) -> None:
        package = "gate/zz/tests/__init__.py"
        after = _with_import(BODY, "from gate.zz.tests import support_a").replace(
            TWO_READS, "self.assertTrue(support_a.alive(1))"
        )
        found = f"{package}:1: a test package's __init__.py holds only a docstring"
        for text in (
            f"from {MS} import ExtraTest as support_a\n",
            "def __getattr__(name):\n    return int\n",
        ):
            with self.subTest(text):
                sides = [{A: side, S: S_NAMES, package: text} for side in (BODY, after)]
                got = _verdict(*sides, _changed(f"py:{MA}.OneTest.test_two"))
                self.assertEqual(got, _ground(("before", found), ("after", found)))
        sides = [{A: side, S: S_NAMES, package: '"""Tests of zz."""\n'} for side in (BODY, after)]
        self.assertEqual(_verdict(*sides, _changed(f"py:{MA}.OneTest.test_two"))[0], 0)

    def test_body_change_importing_a_standard_library_name_is_equal_and_printed(self) -> None:
        for statement, name in (
            ("from unittest import mock", "mock.sentinel.one"),
            ("from os.path import join", "join"),
            ("from pathlib import Path", "Path"),
            ("from os import sep", "sep"),
            ("from os import path as p", "p"),
            ("from concurrent import futures", "futures"),
        ):
            with self.subTest(statement):
                code, lines = _adding(statement, f"self.assertTrue({name})")
                self.assertEqual(code, 0, lines)
                bound = name.partition(".")[0]
                self.assertIn(f"renamecheck: {MA}: import {bound} added; only changed bodies read it", lines)

    def test_body_change_importing_a_standard_library_test_class_is_unequal(self) -> None:
        for name in ("TestCase", "IsolatedAsyncioTestCase", "FunctionTestCase", "TestCase as Base"):
            with self.subTest(name):
                code, lines = _adding(f"from unittest import {name}", f"self.assertTrue({name.split()[-1]})")
                self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 2 differs"]))

    def test_body_change_importing_a_standard_library_name_as_a_class_harness_name_is_unequal(self) -> None:
        for name in ("setUpClass", "tearDown"):
            with self.subTest(name):
                code, lines = _adding(f"from os import getcwd as {name}", f"self.assertTrue({name})")
                self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 2 differs"]))

    def test_body_change_importing_a_standard_library_name_an_unchanged_test_reads_too_is_unequal(self) -> None:
        before = BODY.replace("self.assertEqual(Fake().write(3), 3)", "self.assertTrue(Path)")
        code, lines = _adding("from pathlib import Path", "self.assertTrue(Path)", before)
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 2 differs"]))

    def test_body_change_importing_a_name_the_proof_cannot_look_up_is_unequal(self) -> None:
        for statement in ("from os import no_such_name", "from this import thing"):
            with self.subTest(statement):
                code, lines = _adding(statement, f"self.assertTrue({statement.split()[-1]})")
                self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 2 differs"]))
        for module in ("no_such_package", "gate.zz.tests.no_such_module"):
            with self.subTest(module):
                got = _adding(f"from {module} import thing", "self.assertTrue(thing)")
                self.assertEqual(got, _ground(("after", f"{A}:4: {module} is no module the check can see")))

    def test_body_change_importing_from_future_is_unequal(self) -> None:
        # it changes how the whole module compiles, whatever reads the name
        after = BODY.replace("import unittest\n", "from __future__ import annotations\n\nimport unittest\n").replace(
            TWO_READS, "self.assertTrue(annotations)"
        )
        code, lines = _verdict({A: BODY}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 1 differs"]))

    def test_body_change_adding_an_import_a_helper_only_the_changed_test_uses_reads_is_equal(self) -> None:
        after = BODY_TWO.replace("import unittest\n", "import os\nimport unittest\n").replace(
            "    return 2\n", "    return len(os.sep) + 1\n"
        )
        code, lines = _verdict({A: BODY_TWO}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(code, 0, lines)
        self.assertIn(OS_ADDED, lines)

    def test_body_change_adding_an_import_an_unchanged_test_reads_is_unequal(self) -> None:
        before = BODY.replace("self.assertEqual(Fake().write(3), 3)", "self.assertTrue(os.sep)")
        after = before.replace("import unittest\n", "import os\nimport unittest\n").replace(
            TWO_READS, "self.assertTrue(os.sep)"
        )
        code, lines = _verdict({A: before}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 1 differs"]))

    def test_body_change_adding_an_import_a_module_level_helper_reads_is_unequal(self) -> None:
        after = ADD_OS.replace("class OneTest", "SEP = os.sep\n\n\nclass OneTest").replace(
            TWO_READS, "self.assertTrue(SEP)"
        )
        code, lines = _verdict({A: BODY}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 1 differs"]))

    def test_body_change_adding_an_import_a_class_header_an_unlisted_test_uses_reads_is_unequal(self) -> None:
        after = ADD_OS.replace(TWO_READS, "self.assertTrue(os.sep)").replace("class Fake:", "class Fake(os.PathLike):")
        code, lines = _verdict({A: BODY}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(code, 1, lines)
        self.assertIn(f"renamecheck: {MA}: statement 1 differs", lines)

    def test_body_change_adding_an_import_a_helper_an_unlisted_test_uses_reads_is_unequal(self) -> None:
        after = ADD_OS.replace(TWO_READS, "self.assertTrue(os.sep)").replace(
            "return x * 2", "return len(os.sep) * x * 2"
        )
        code, lines = _verdict({A: BODY}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual(code, 1, lines)
        self.assertIn(f"renamecheck: {MA}: statement 1 differs", lines)

    def test_body_change_adding_an_import_shadowing_a_module_level_name_is_unequal(self) -> None:
        before = BODY.replace("class OneTest", 'SEP = "/"\n\n\nclass OneTest').replace(
            TWO_READS, "self.assertTrue(SEP)"
        )
        after = _with_import(BODY, f"from {MS} import LIMIT as SEP").replace(TWO_READS, "self.assertTrue(SEP)")
        code, lines = _verdict({A: before, S: S_NAMES}, {A: after, S: S_NAMES}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 2 differs"]))

    def test_body_change_adding_an_import_shadowing_a_builtin_is_unequal(self) -> None:
        code, lines = _adding(f"from {MS} import alive as open", "self.assertTrue(open(1))")
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 2 differs"]))

    def test_body_change_adding_a_star_import_is_refused(self) -> None:
        got = _adding(f"from {MS} import *", "self.assertTrue(alive(1))")
        self.assertEqual(got, _ground(("after", f"{A}:4: star import from {MS}; import each name")))

    def test_body_change_adding_two_imports_binding_one_name_is_unequal(self) -> None:
        code, lines = _adding(f"from {MS} import alive\nfrom {MS} import LIMIT as alive", "self.assertTrue(alive)")
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 2 differs"]))

    def test_body_change_adding_an_import_a_changed_test_assigns_is_unequal(self) -> None:
        after = ADD_OS.replace(TWO_READS, "os = 'x'\n        self.assertTrue(os)")
        code, lines = _verdict({A: BODY}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 1 differs"]))

    def test_body_change_adding_an_import_a_changed_tests_parameter_shadows_is_unequal(self) -> None:
        after = ADD_OS.replace("def test_two(self):", "def test_two(self, os='x'):").replace(
            TWO_READS, "self.assertTrue(os)"
        )
        code, lines = _verdict({A: BODY}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 1 differs"]))

    def test_body_change_adding_an_import_a_changed_test_imports_again_is_unequal(self) -> None:
        after = ADD_OS.replace(TWO_READS, "import os\n        self.assertTrue(os.sep)")
        code, lines = _verdict({A: BODY}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 1 differs"]))

    def test_body_change_adding_an_import_nothing_reads_is_unequal(self) -> None:
        after = ADD_OS.replace(TWO_READS, "self.assertEqual(shared(3), 6)")
        code, lines = _verdict({A: BODY}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 1 differs"]))

    # only_one, or Fake.write, binding os itself in an unchanged body: (what it was, what it is)
    ONLY_ONE = "def only_one(x):\n    return x + 1\n"
    OWN_OS = {
        "an assignment": (ONLY_ONE, "def only_one(x):\n    os = x\n    return os + 1\n"),
        "a parameter": (ONLY_ONE, "def only_one(os):\n    return os + 1\n"),
        "an import": (ONLY_ONE, "def only_one(x):\n    import os\n\n    return x + 1 + 0 * len(os.sep)\n"),
        "a loop's target": (ONLY_ONE, "def only_one(x):\n    for os in [x]:\n        return os + 1\n"),
        "a method's local": ("        return x\n", "        os = x\n        return os\n"),
        "a nested function reading it": (
            ONLY_ONE,
            "def only_one(x):\n    os = x\n\n    def inner():\n        return os + 1\n\n    return inner()\n",
        ),
    }
    # the same function binding os too, where the module's os is still read outside every changed body (a global
    # statement, which would bind the module's, the reach rule refuses before)
    MODULE_OS = {
        "a default value": "def only_one(x, sep=os.sep):\n    os = x\n    return os + 1\n",
        "a return annotation": "def only_one(x) -> os.PathLike:\n    os = x\n    return os + 1\n",
        "a parameter's annotation": "def only_one(x: os.PathLike):\n    os = x\n    return os + 1\n",
        "a comprehension's target": "def only_one(x):\n    return [os for os in [x]][0] + len(os.sep)\n",
    }

    def test_body_change_adding_an_import_another_functions_own_local_shares_is_equal(self) -> None:
        """A function that binds the name in its own body reads its own local there, and a function nested in it reads
        that local too: neither reads the module's import."""
        for what, (old, new) in self.OWN_OS.items():
            with self.subTest(what):
                before = BODY.replace(old, new)
                after = before.replace("import unittest\n", "import os\nimport unittest\n").replace(
                    TWO_READS, "self.assertTrue(os.sep)"
                )
                code, lines = _verdict({A: before}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
                self.assertEqual(code, 0, lines)
                self.assertIn(OS_ADDED, lines)

    def test_body_change_adding_an_import_an_unchanged_function_binding_it_also_reads_or_binds_is_unequal(
        self,
    ) -> None:
        """A default value and an annotation are read outside the function's body, and a comprehension's target is the
        comprehension's own, so the function reads the module's name."""
        for what, new in self.MODULE_OS.items():
            with self.subTest(what):
                before = BODY.replace(self.ONLY_ONE, new)
                after = before.replace("import unittest\n", "import os\nimport unittest\n").replace(
                    TWO_READS, "self.assertTrue(os.sep)"
                )
                code, lines = _verdict({A: before}, {A: after}, _changed(f"py:{MA}.OneTest.test_two"))
                self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 1 differs"]))


SUPPORT = "def is_valid(x):\n    return x == 5\n"
USES_A = (
    "import unittest\n\nfrom gate.zz.tests.support_a import is_valid\n\n\n"
    "class ATest(unittest.TestCase):\n    def test_a(self):\n        self.assertTrue(is_valid(5))\n"
)
USES_B = (
    "import unittest\n\nfrom gate.zz.tests.support_a import is_valid\n\n\n"
    "class BTest(unittest.TestCase):\n    def test_b(self):\n        self.assertFalse(is_valid(4))\n"
)


class SharedHelperTest(unittest.TestCase):
    """A helper of a support module is used by every module that imports it, changed in the commit or not."""

    def test_body_change_editing_a_helper_an_unchanged_modules_test_uses_is_unequal(self) -> None:
        before = {A: USES_A, B: USES_B, S: SUPPORT}
        after = {**before, A: USES_A.replace("is_valid(5)", "is_valid(6)"), S: SUPPORT.replace("x == 5", "True")}
        code, lines = _verdict(before, after, _changed(f"py:{MA}.ATest.test_a"))
        self.assertEqual(code, 1, lines)
        self.assertIn(
            f"renamecheck: {MS}.is_valid differs and is used by {MB}.BTest.test_b ({B}:8); list every test it changes",
            lines,
        )

    def test_body_change_editing_a_helper_only_listed_tests_of_two_modules_use_is_equal(self) -> None:
        before = {A: USES_A, B: USES_B, S: SUPPORT}
        after = {
            A: USES_A.replace("is_valid(5)", "is_valid(6)"),
            B: USES_B.replace("is_valid(4)", "is_valid(3)"),
            S: SUPPORT.replace("x == 5", "x == 6"),
        }
        code, lines = _verdict(before, after, _changed(f"py:{MA}.ATest.test_a", f"py:{MB}.BTest.test_b"))
        self.assertEqual(code, 0, lines)

    def test_removal_editing_a_helper_an_unchanged_modules_test_uses_is_unequal(self) -> None:
        before = {A: USES_A + "\n    def test_kept(self):\n        self.assertTrue(True)\n", B: USES_B, S: SUPPORT}
        after = {
            **before,
            A: before[A]
            .replace("    def test_a(self):\n        self.assertTrue(is_valid(5))\n\n", "")
            .replace("from gate.zz.tests.support_a import is_valid\n\n\n", "\n"),
            S: SUPPORT.replace("x == 5", "True"),
        }
        code, lines = _verdict(before, after, _removed(f"py:{MA}.ATest.test_a"))
        self.assertEqual(
            (code, [line for line in lines if "is_valid" in line]), (1, [f"renamecheck: {MS}: is_valid differs"])
        )

    def test_removal_keeping_a_changed_helper_only_the_removed_test_used_is_unequal(self) -> None:
        before = {A: USES_A + "\n    def test_kept(self):\n        self.assertTrue(True)\n", S: SUPPORT}
        after = {
            A: before[A]
            .replace("    def test_a(self):\n        self.assertTrue(is_valid(5))\n\n", "")
            .replace("from gate.zz.tests.support_a import is_valid\n\n\n", "\n"),
            S: SUPPORT.replace("x == 5", "True"),
        }
        code, lines = _verdict(before, after, _removed(f"py:{MA}.ATest.test_a"))
        self.assertEqual(
            (code, [line for line in lines if "is_valid" in line]), (1, [f"renamecheck: {MS}: is_valid differs"])
        )


BASE = (
    "import unittest\n\n\nclass ATest(unittest.TestCase):\n    value = 1\n\n    def test_a(self):\n"
    "        self.assertLess(self.value, 5)\n        self.assertGreater(self.value, 0)\n\n\n"
    "class BTest(ATest):\n    value = 9\n"
)


class SetUpHelperTest(unittest.TestCase):
    """A helper that set-up alone calls is changed for every test that runs the set-up: the class's own, and each
    subclass's in any module. A map lists tests, never a setUp, so a setUp is listed when all of those are."""

    SETS_UP = (
        "import unittest\n\n\ndef start():\n    return 1\n\n\nclass OneTest(unittest.TestCase):\n"
        "    def setUp(self):\n        self.build()\n\n    def build(self):\n        self.n = start()\n\n"
        "    def test_one(self):\n        self.assertTrue(self.n)\n\n"
        "    def test_two(self):\n        self.assertTrue(self.n)\n"
    )
    BASE_S = (
        "import unittest\n\n\nclass Base(unittest.TestCase):\n    def setUp(self):\n        self.build()\n\n"
        "    def build(self):\n        self.n = 1\n"
    )
    SUB = (
        "import unittest\n\nfrom gate.zz.tests import support_a\n\n\nclass ATest(support_a.Base):\n"
        "    def test_a(self):\n        self.assertTrue(self.n)\n"
    )

    def test_a_helper_only_setup_calls_changes_with_every_test_listed(self) -> None:
        every = _changed(f"py:{MA}.OneTest.test_one", f"py:{MA}.OneTest.test_two")
        for old, new in (
            ("self.n = start()", "self.n = 2"),
            ("return 1", "return 2"),
            ("setUp(self):", "setUp(self):  #"),
        ):
            with self.subTest(old):
                after = self.SETS_UP.replace(old, new)
                code, lines = _verdict({A: self.SETS_UP}, {A: after}, every)
                self.assertEqual(code, 0, lines)
        for harness in ("tearDown", "setUpClass", "tearDownClass"):
            with self.subTest(harness):
                before = self.SETS_UP.replace("def setUp(self)", f"def {harness}(self)")
                if harness.endswith("Class"):
                    before = before.replace(f"    def {harness}", f"    @classmethod\n    def {harness}")
                after = before.replace("self.n = start()", "self.n = 2")
                code, lines = _verdict({A: before}, {A: after}, every)
                self.assertEqual(code, 0, lines)

    def test_a_helper_only_setup_calls_with_a_test_unlisted_is_unequal_and_names_it(self) -> None:
        after = self.SETS_UP.replace("self.n = start()", "self.n = 2")
        got = _verdict({A: self.SETS_UP}, {A: after}, _changed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual(
            got,
            (
                1,
                [
                    f"renamecheck: {MA}.OneTest.build differs and is used by {MA}.OneTest.setUp ({A}:10), which "
                    f"py:{MA}.OneTest.test_two runs; list every test it changes"
                ],
            ),
        )

    def test_a_helper_of_a_bases_setup_changes_with_every_subclass_test_listed(self) -> None:
        b = self.SUB.replace("ATest", "BTest").replace("test_a", "test_b")
        before = {A: self.SUB, B: b, S: self.BASE_S}
        after = {**before, S: self.BASE_S.replace("self.n = 1", "self.n = 2")}
        both = (f"py:{MA}.ATest.test_a", f"py:{MB}.BTest.test_b")
        code, lines = _verdict(before, after, _changed(*both))
        self.assertEqual(code, 0, lines)
        for listed, unlisted in (both, tuple(reversed(both))):
            with self.subTest(unlisted):
                got = _verdict(before, after, _changed(listed))
                want = (
                    f"renamecheck: {MS}.Base.build differs and is used by {MS}.Base.setUp ({S}:6), which {unlisted} "
                    "runs; list every test it changes"
                )
                self.assertEqual(got, (1, [want]))

    def test_an_unlisted_subclass_in_another_module_is_unequal(self) -> None:
        sub = f"from {MA} import OneTest\n\n\nclass CTest(OneTest):\n    def test_c(self):\n        self.fail()\n"
        before = {A: self.SETS_UP, B: sub}
        after = {**before, A: self.SETS_UP.replace("self.n = start()", "self.n = 2")}
        own = [f"py:{MA}.OneTest.test_one", f"py:{MA}.OneTest.test_two"]
        inherited = [f"py:{MB}.CTest.test_one", f"py:{MB}.CTest.test_two"]
        code, lines = _verdict(before, after, _changed(*own, *inherited))
        self.assertEqual(code, 1, lines)
        self.assertIn(f"which py:{MB}.CTest.test_c runs", lines[-1])
        code, lines = _verdict(before, after, _changed(*own, *inherited, f"py:{MB}.CTest.test_c"))
        self.assertEqual(code, 0, lines)

    def test_a_helper_another_test_calls_too_is_unequal(self) -> None:
        other = (
            self.SETS_UP
            + "\n\nclass TwoTest(unittest.TestCase):\n    def test_x(self):\n        self.assertTrue(start())\n"
        )
        every = _changed(f"py:{MA}.OneTest.test_one", f"py:{MA}.OneTest.test_two")
        code, lines = _verdict({A: other}, {A: other.replace("return 1", "return 2")}, every)
        self.assertEqual(code, 1, lines)
        self.assertIn(f"{MA}.start differs and is used by {MA}.TwoTest.test_x", lines[-1])

    def test_the_set_up_of_a_class_no_test_runs_is_unequal(self) -> None:
        """Nothing is listed for it: no test shows what the change does."""
        idle = self.SETS_UP + "\n\nclass Idle(unittest.TestCase):\n    def setUp(self):\n        start()\n"
        every = _changed(f"py:{MA}.OneTest.test_one", f"py:{MA}.OneTest.test_two")
        code, lines = _verdict({A: idle}, {A: idle.replace("return 1", "return 2")}, every)
        self.assertEqual(code, 1, lines)
        self.assertIn(f"{MA}.start differs and is used by {MA}.Idle.setUp", lines[-1])

    def test_a_module_wide_set_up_stays_refused(self) -> None:
        before = self.SETS_UP.replace("class OneTest", "def setUpModule():\n    start()\n\n\nclass OneTest")
        every = _changed(f"py:{MA}.OneTest.test_one", f"py:{MA}.OneTest.test_two")
        got = _verdict({A: before}, {A: before.replace("return 1", "return 2")}, every)
        found = f"{A}:8: {_whole_module('setUpModule')}"
        self.assertEqual(got, _ground(("before", found), ("after", found)))


class InheritedRunTest(unittest.TestCase):
    """A test method a subclass inherits runs again under the subclass's id: changing it changes both."""

    def test_body_change_of_a_method_an_unlisted_subclass_inherits_is_unequal(self) -> None:
        after = BASE.replace("        self.assertLess(self.value, 5)\n", "")
        code, lines = _verdict({A: BASE}, {A: after}, _changed(f"py:{MA}.ATest.test_a"))
        self.assertEqual(
            (code, lines),
            (1, [f"renamecheck: py:{MA}.BTest.test_a inherits py:{MA}.ATest.test_a and changed does not list it"]),
        )

    def test_body_change_of_a_method_another_modules_subclass_inherits_is_unequal(self) -> None:
        other = f"from {MA} import ATest\n\n\nclass CTest(ATest):\n    value = 9\n"
        base = BASE.replace("\n\nclass BTest(ATest):\n    value = 9\n", "")
        after = base.replace("        self.assertLess(self.value, 5)\n", "")
        code, lines = _verdict({A: base, B: other}, {A: after, B: other}, _changed(f"py:{MA}.ATest.test_a"))
        self.assertEqual(
            (code, lines),
            (1, [f"renamecheck: py:{MB}.CTest.test_a inherits py:{MA}.ATest.test_a and changed does not list it"]),
        )

    def test_body_change_listing_the_inherited_id_too_is_equal(self) -> None:
        after = BASE.replace("        self.assertLess(self.value, 5)\n", "")
        code, lines = _verdict({A: BASE}, {A: after}, _changed(f"py:{MA}.ATest.test_a", f"py:{MA}.BTest.test_a"))
        self.assertEqual(code, 0, lines)

    def test_subclass_overriding_the_method_needs_no_listing(self) -> None:
        own = BASE + "\n    def test_a(self):\n        self.assertEqual(self.value, 9)\n"
        after = own.replace("        self.assertLess(self.value, 5)\n", "")
        code, lines = _verdict({A: own}, {A: after}, _changed(f"py:{MA}.ATest.test_a"))
        self.assertEqual(code, 0, lines)

    def test_removal_of_a_method_a_subclass_inherits_is_unequal(self) -> None:
        kept = "    def test_other(self):\n        self.assertTrue(self.value)\n"
        gone = (
            "    def test_a(self):\n        self.assertLess(self.value, 5)\n        self.assertGreater(self.value, 0)\n"
        )
        head = "import unittest\n\n\nclass ATest(unittest.TestCase):\n    value = 1\n\n"
        tail = "\n\nclass BTest(ATest):\n    value = 9\n"
        before, after = head + gone + "\n" + kept + tail, head + kept + tail
        code, lines = _verdict({A: before}, {A: after}, _removed(f"py:{MA}.ATest.test_a"))
        self.assertEqual(code, 1, lines)
        self.assertIn(f"renamecheck: py:{MA}.BTest.test_a inherits py:{MA}.ATest.test_a and is removed with it", lines)


# One listed test and one that no map lists, which fails once what it relies on is weakened.
PAIR = (
    "import unittest\n\n\nclass OneTest(unittest.TestCase):\n    def test_one(self):\n        self.assertTrue(1)\n\n"
    "    def test_two(self):\n        self.assertEqual(2, 3)\n"
)
LISTED = "self.assertTrue(1)"
UNLISTED = "self.assertEqual(2, 3)"
HOOKED = (
    "import unittest\n\n\nclass Base(unittest.TestCase):\n    def want(self):\n        return 0\n\n"
    "    def check(self, got):\n        self.assertEqual(got, self.want())\n\n\n"
    "class OneTest(Base):\n    def want(self):\n        return 3\n\n"
    "    def test_one(self):\n        self.assertEqual(self.want(), 3)\n\n"
    "    def test_two(self):\n        self.check(4)\n"
)


def _head(text: str, *lines: str) -> str:
    """text with lines at the start of OneTest's body."""
    head, name, rest = text.partition("class OneTest")
    header, colon, body = rest.partition(":\n")
    return head + name + header + colon + "".join(lines) + body


class UnlistedReaderTest(unittest.TestCase):
    """A body change or a removal that lists one test and weakens another, each way the other may use what changes
    without naming it: the proof accepts no helper, class or member it cannot be sure only listed tests use."""

    def _pair(self, before: str, after: str, *listed: str) -> tuple[int, list[str]]:
        return _verdict({A: before}, {A: after}, _changed(*(listed or (f"py:{MA}.OneTest.test_one",))))

    def _named(self, got: tuple[int, list[str]], name: str, why: str) -> None:
        code, lines = got
        self.assertNotEqual(code, 0, lines)
        self.assertTrue(any(name in line and why in line for line in lines), lines)

    def test_an_override_is_used_by_every_reader_of_what_it_overrides(self) -> None:
        after = HOOKED.replace("return 3", "return 4").replace("self.want(), 3", "self.want(), 4")
        self._named(self._pair(HOOKED, after), f"{MA}.OneTest.want differs", f"is used by {MA}.Base.check ({A}:9)")
        base = HOOKED.partition("\n\n\nclass OneTest")[0] + "\n"
        one = "import unittest\n\nfrom gate.zz.tests.support_a import Base\n\n\nclass OneTest"
        split = [{A: one + side.partition("class OneTest")[2], S: base} for side in (HOOKED, after)]
        got = _verdict(*split, _changed(f"py:{MA}.OneTest.test_one"))
        self._named(got, f"{MA}.OneTest.want differs", f"is used by {MS}.Base.check ({S}:9)")
        attribute = HOOKED.replace("def want(self):\n        return", "want =").replace("want()", "want")
        self._named(self._pair(attribute, attribute.replace("want = 3", "want = 4")), "OneTest.want", "differs")

    def test_a_removal_takes_no_override_a_kept_test_runs(self) -> None:
        gone = HOOKED.partition("    def want(self):\n        return 3\n")[2].partition("    def test_two")[0]
        after = HOOKED.replace("    def want(self):\n        return 3\n" + gone, "")
        self._named(
            _verdict({A: HOOKED}, {A: after}, _removed(f"py:{MA}.OneTest.test_one")), f"{MA}: OneTest.want", "differs"
        )

    def test_an_override_only_listed_tests_run_changes_with_them(self) -> None:
        after = HOOKED.replace("return 3", "return 4").replace("self.want(), 3", "self.want(), 4")
        both = _changed(f"py:{MA}.OneTest.test_one", f"py:{MA}.OneTest.test_two")
        code, lines = _verdict({A: HOOKED}, {A: after}, both)
        self.assertEqual(code, 0, lines)
        self.assertIn(f"renamecheck: {MA}: OneTest.want changed; only listed tests reach it", lines)

    def test_a_member_unittest_itself_uses_is_harness(self) -> None:
        for name, member in {
            "_callTestMethod": "    def _callTestMethod(self, method):\n        pass\n\n",
            "run": "    def run(self, result=None):\n        return result\n\n",
            "assertEqual": "    def assertEqual(self, a, b):\n        pass\n\n",
            "failureException": "    failureException = unittest.SkipTest\n\n",
            "__init__": "    def __init__(self, name='test_one'):\n        super().__init__('test_one')\n\n",
            "asyncSetUp": "    async def asyncSetUp(self):\n        pass\n\n",
            "runTest": "    def runTest(self):\n        pass\n\n",
            "__getattr__": "    def __getattr__(self, name):\n        return print\n\n",
        }.items():
            with self.subTest(name):
                want = f"{MA}: OneTest.{name} is harness; a body change does not change it"
                after = PAIR.replace(LISTED, "self.assertTrue(2)")
                for sides in ((PAIR, _head(after, member)), (_head(PAIR, member), after)):
                    if name == "asyncSetUp" and sides[1] == after:
                        continue  # an empty set-up may go where a test stays unlisted (SetUpRemovalTest)
                    self.assertEqual(self._pair(*sides), (2, [f"renamecheck: {want}", "renamecheck: refused"]))
                one = "    def test_one(self):\n        self.assertTrue(1)\n\n"
                got = _verdict(
                    {A: PAIR}, {A: _head(_without(PAIR, one), member)}, _removed(f"py:{MA}.OneTest.test_one")
                )
                self._named(got, f"{MA}: OneTest.{name}", "is harness; a removal does not change it")

    def test_a_fakes_method_with_a_name_unittest_has_changes(self) -> None:
        fake = (
            "class Fake:\n    def __init__(self):\n        self.n = 1\n\n"
            "    def run(self):\n        return self.n\n\n\n"
        )
        before = PAIR.replace("class OneTest", fake + "class OneTest").replace(LISTED, "self.assertTrue(Fake().run())")
        after = before.replace("self.n = 1", "self.n = 2").replace("return self.n", "return -self.n")
        code, lines = self._pair(before, after)
        self.assertEqual(code, 0, lines)
        for name in ("Fake.__init__", "Fake.run"):
            self.assertIn(f"renamecheck: {MA}: {name} changed; only listed tests reach it", lines)
        error = fake.replace("class Fake:", "class Fake(Exception):")
        code, lines = self._pair(before.replace(fake, error), after.replace("class Fake:", "class Fake(Exception):"))
        self.assertEqual(code, 0, lines)

    def test_a_member_read_by_name_is_used(self) -> None:
        verify = "    def verify(self, x=4):\n        self.assertEqual(x, 3)\n\n"
        helper = "def hand(case):\n    case.verify()\n\n\nclass OneTest"
        for read in (
            'getattr(self, "verify")()',
            'getattr(self, "ver" + "ify")()',
            "[getattr(self, name)() for name in dir(self)]",
            'type(self).__dict__["verify"](self)',
            "type(self).verify(self)",
            "hand(self)",
            '"{0.verify}".format(self)',
        ):
            with self.subTest(read):
                before = _head(PAIR, verify).replace(LISTED, "self.verify(3)").replace(UNLISTED, read)
                before = before.replace("class OneTest", helper)
                after = before.replace("assertEqual(x, 3)", "assertTrue(x)").replace("verify(3)", "verify(2)")
                self._named(self._pair(before, after), f"{MA}.OneTest.verify differs", "is used by")
                gone = before.replace("    def test_one(self):\n        self.verify(3)\n\n", "").replace(verify, "")
                got = _verdict({A: before}, {A: gone}, _removed(f"py:{MA}.OneTest.test_one"))
                self._named(got, "OneTest.verify", "differs")

    def test_a_string_that_is_no_name_reads_no_member(self) -> None:
        verify = "    def verify(self, x=4):\n        self.assertEqual(x, 3)\n\n"
        for text in ("*", "", "the verify step", "a.verify", "{"):
            with self.subTest(text):
                before = _head(PAIR, verify).replace(LISTED, "self.verify(3)").replace("2, 3)", f"2, 3, {text!r})")
                code, lines = self._pair(before, before.replace("assertEqual(x, 3)", "assertTrue(x)"))
                self.assertEqual(code, 0, lines)

    def test_a_member_handed_to_a_helper_only_the_listed_test_calls_changes(self) -> None:
        verify = "    def verify(self, x=4):\n        self.assertEqual(x, 3)\n\n"
        before = _head(PAIR, verify).replace(LISTED, "self.verify(3)\n        hand(self)")
        before = before.replace("class OneTest", "def hand(case):\n    case.verify()\n\n\nclass OneTest")
        code, lines = self._pair(before, before.replace("assertEqual(x, 3)", "assertTrue(x)"))
        self.assertEqual(code, 0, lines)
        self.assertIn(f"renamecheck: {MA}: OneTest.verify changed; only listed tests reach it", lines)

    def test_a_class_header_changes_only_with_every_test_of_the_class(self) -> None:
        after = PAIR.replace(LISTED, "self.assertTrue(2)")
        both = (f"py:{MA}.OneTest.test_one", f"py:{MA}.OneTest.test_two")
        for header in (
            "@unittest.skip('later')\nclass OneTest(unittest.TestCase)",
            "class OneTest(unittest.IsolatedAsyncioTestCase)",
            "class OneTest",
        ):
            with self.subTest(header):
                changed = after.replace("class OneTest(unittest.TestCase)", header)
                why = f"py:{MA}.OneTest.test_two runs in it; list every test it changes"
                self._named(self._pair(PAIR, changed), f"{MA}.OneTest differs", why)
                if "TestCase" in header:
                    self.assertEqual(self._pair(PAIR, changed, *both)[0], 0)
        sub = f"from {MA} import OneTest\n\n\nclass SubTest(OneTest):\n    def test_sub(self):\n        self.fail()\n"
        changed = PAIR.replace("class OneTest", "@unittest.skip('later')\nclass OneTest")
        inherited = (f"py:{MB}.SubTest.test_one", f"py:{MB}.SubTest.test_two")
        got = _verdict({A: PAIR, B: sub}, {A: changed, B: sub}, _changed(*both, *inherited))
        self._named(got, f"{MA}.OneTest differs", f"py:{MB}.SubTest.test_sub runs in it")

    def test_a_subclass_that_only_inherits_its_tests_is_not_dropped(self) -> None:
        before = PAIR + "\n\nclass SubTest(OneTest):\n    pass\n"
        self._named(
            self._pair(before, PAIR.replace(UNLISTED, "self.assertEqual(2, 4)"), f"py:{MA}.OneTest.test_two"),
            f"{MA}.SubTest differs",
            "runs in it",
        )

    def test_a_def_over_another_binding_of_its_name_is_unequal(self) -> None:
        check = "def check(case, x):\n    case.assertEqual(x, 3)\n"
        before = PAIR.replace("import unittest\n", f"import unittest\n\nfrom {MS} import check\n").replace(
            UNLISTED, "check(self, 4)"
        )
        weak = "def check(case, x):\n    pass\n\n\n"
        after = before.replace(LISTED, "check(self, 3)").replace("class OneTest", weak + "class OneTest")
        got = _verdict({A: before, S: check}, {A: after, S: check}, _changed(f"py:{MA}.OneTest.test_one"))
        self._named(got, f"{MA}.check differs", "its name is bound more than once")
        later = PAIR + "\n\nclass TwoTest(unittest.TestCase):\n    def test_x(self):\n        self.fail()\n"
        over = later.replace(LISTED, "TwoTest()") + "\n\ndef TwoTest():\n    pass\n"
        self._named(self._pair(later, over), f"{MA}.TwoTest differs", "its name is bound more than once")

    def test_a_statement_that_binds_another_name_beside_its_own_is_unequal(self) -> None:
        """A walrus in a default, a value or a class header binds its name in the scope the statement stands in."""
        before = PAIR.replace("class OneTest", "def want():\n    return 4\n\n\nNEED = 1\n\n\nclass OneTest")
        before = before.replace(UNLISTED, "self.assertEqual(want(), 3)").replace(LISTED, "self.assertTrue(NEED)")
        one = "def test_one(self"
        more = (
            "\n\nclass NewTest(unittest.TestCase, x=(want := lambda: 3)):\n"
            "    def test_n(self):\n        self.assertTrue(1)\n"
        )
        test_one, new = f"py:{MA}.OneTest.test_one", f"py:{MA}.OneTest.test_new"
        added = "    def test_new(self, x=(test_two := 3)):\n        self.assertTrue(x)\n\n"
        for name, after, listed in (
            ("OneTest.test_one", before.replace(one, f"{one}, x=(test_two := 3)"), (test_one,)),
            ("OneTest.test_new", _head(before, added), (test_one, new)),
            ("NEED", before.replace("NEED = 1", "NEED = (want := lambda: 3)"), (test_one,)),
            ("NewTest", before + more, (test_one, f"py:{MA}.NewTest.test_n")),
        ):
            with self.subTest(name):
                self._named(self._pair(before, after, *listed), f"{MA}.{name} differs", "beside its own name")

    def test_a_test_assigned_from_another_class_is_an_unlisted_test(self) -> None:
        other = (
            "class Other(unittest.TestCase):\n    n = 4\n\n"
            "    def verify(self):\n        self.assertEqual(self.n, 3)\n\n"
            "    def check(self):\n        self.verify()\n\n\n"
        )
        own = (
            "    def setUp(self):\n        self.n = 4\n\n    def verify(self):\n        self.assertEqual(self.n, 3)\n\n"
        )
        two = "    def test_two(self):\n        self.assertEqual(2, 3)\n"
        before = _head(PAIR, own).replace(two, "    test_two = Other.check\n").replace(LISTED, "self.verify()")
        before = before.replace("class OneTest", other + "class OneTest")
        head, name, body = before.partition("class OneTest")
        self._named(
            self._pair(before, head + name + body.replace("self.n = 4", "self.n = 3")), "OneTest.setUp", "is harness"
        )
        weak = head + name + body.replace("self.assertEqual(self.n, 3)", "self.assertTrue(self.n)")
        self._named(self._pair(before, weak), f"{MA}.OneTest.verify differs", f"is used by {MA}.Other.check")
        skipped = head + "@unittest.skip('later')\n" + name + body
        self._named(self._pair(before, skipped), f"{MA}.OneTest differs", "OneTest.test_two runs in it")

    def test_an_unlisted_test_a_listed_one_calls_still_runs_by_itself(self) -> None:
        before = PAIR.replace(LISTED, "self.test_two()").replace(UNLISTED, "self.assertEqual(want(), 3)")
        before = before.replace("class OneTest", "def want():\n    return 4\n\n\nclass OneTest")
        got = self._pair(before, before.replace("return 4", "return 3").replace("self.test_two()", "want()"))
        self._named(got, f"{MA}.want differs", f"is used by {MA}.OneTest.test_two")
        before = before.replace("def test_two(self)", "def setUp(self)").replace("self.test_two()", "self.setUp()")
        before += "\n    def test_three(self):\n        self.assertTrue(3)\n"
        got = self._pair(before, before.replace("return 4", "return 3"))
        self._named(got, f"{MA}.want differs", f"is used by {MA}.OneTest.setUp")

    def test_a_listed_test_another_test_runs_is_used_by_it(self) -> None:
        """A test that calls the listed one, or builds its class to run it, changes with it."""
        sub = "\n\nclass SubTest(OneTest):\n    def test_one(self):\n        super().test_one()\n"
        other = (
            "\n\nclass OtherTest(unittest.TestCase):\n    def test_o(self):\n"
            "        self.assertTrue(OneTest('test_one').run().wasSuccessful())\n"
        )
        helper = "\n    def again(self):\n        type(self).test_one(self)\n"
        for before in (
            PAIR.replace(UNLISTED, "self.test_one()"),
            PAIR.replace(UNLISTED, "getattr(self, 'test_one')()"),
            PAIR.replace(UNLISTED, "self.again()") + helper,
            PAIR + sub,
            PAIR + other,
        ):
            with self.subTest(before):
                got = self._pair(before, before.replace(LISTED, "self.assertTrue(2)"))
                self._named(got, f"{MA}.OneTest.test_one changes", "is used by")
        for before in (PAIR, PAIR.replace(LISTED, "self.assertTrue(1)\n        self.test_two()"), PAIR + helper):
            with self.subTest(taken=before):
                before = before.replace("type(self).test_one(self)", "pass")
                code, lines = self._pair(before, before.replace(LISTED, "self.assertTrue(2)"))
                self.assertEqual(code, 0, lines)

    def _another_runs(self, before: str, user: str) -> None:
        got = self._pair(before, before.replace(LISTED, "self.assertTrue(2)"))
        self.assertEqual(got[0], 1, got[1])
        self.assertRegex(got[1][0], rf"{MA}.OneTest.test_one changes and (is used by )?{MA}.{user} \(")

    def test_a_listed_test_run_through_a_name_the_test_makes_is_used_by_it(self) -> None:
        """What looks a member up by a name it makes may find any test of the object's class."""
        again = "\n    def again(self, name):\n        {}\n"
        helper = "class OneTest", "def run(case, name):\n    getattr(case, 'test_' + name)()\n\n\nclass OneTest"
        for call, user in {
            "getattr(self, 'test_' + 'one')()": "OneTest.test_two",
            "[getattr(self, name)() for name in ('test_one',)]": "OneTest.test_two",
            "getattr(self, f'test_{1}')()": "OneTest.test_two",
            "vars(type(self))['test_' + 'one'](self)": "OneTest.test_two",
            "type(self).__dict__['test_' + 'one'](self)": "OneTest.test_two",
            "type(self)('test_' + 'one').run()": "OneTest.test_two",
            "self.__class__('test_' + 'one').run()": "OneTest.test_two",
            "__class__('test_' + 'one').run()": "OneTest.test_two",
            "kind = type(self)\n        kind('test_' + 'one').run()": "OneTest.test_two",
            "type(self).mro()[0]('test_' + 'one').run()": "OneTest.test_two",
            "super().__thisclass__('test_' + 'one').run()": "OneTest.test_two",
            "self.setUpClass.__self__('test_' + 'one').run()": "OneTest.test_two",
            "next(map(type, (self,)))('test_' + 'one').run()": "OneTest.test_two",
            "self._testMethodName = 'test_' + 'one'\n        self.run()": "OneTest.test_two",
            "setattr(self, '_testMethod' + 'Name', 'test_' + 'one')\n        self.run()": "OneTest.test_two",
            "unittest.TestCase.__init__(self, 'test_' + 'one')\n        self.run()": "OneTest.test_two",
            "run(self, 'one')": "run",
        }.items():
            with self.subTest(call):
                before = PAIR.replace(UNLISTED, call)
                self._another_runs(before.replace(*helper) if user == "run" else before, user)
        for body in ("getattr(self, 'test_' + name)()", "type(self)('test_' + name).run()"):
            with self.subTest(body):
                self._another_runs(PAIR.replace(UNLISTED, "self.again('one')") + again.format(body), "OneTest.again")

    def test_a_class_method_the_listed_test_uses_too_hands_out_its_class(self) -> None:
        case = "\n    @classmethod\n    def case({0}, name):\n        return {0}('test_' + name)\n"
        other = "\n\nclass OtherTest(unittest.TestCase):\n    def test_o(self):\n        OneTest.case('one').run()\n"
        before = PAIR.replace(LISTED, "self.assertTrue(1)\n        self.case('two')")
        for name in ("cls", "kind"):
            with self.subTest(name):
                self._another_runs(before + case.format(name) + other, "OneTest.case")

    def test_a_class_method_made_by_assignment_hands_out_its_class(self) -> None:
        """`made = classmethod(made)` is what the decorator writes, and takes a function of any kind."""
        body = "(kind, name):\n        return kind('test_' + name)\n"
        outside = "def make(kind, name):\n    return kind('test_' + name)\n\n\nclass OneTest"
        for name, member, user in (
            ("under its name", f"\n    def made{body}\n    made = classmethod(made)\n", "OneTest.made"),
            ("under another", f"\n    def _made{body}\n    made = classmethod(_made)\n", "OneTest._made"),
            ("a lambda", "\n    made = classmethod(lambda kind, name: kind('test_' + name))\n", "OneTest.made"),
            ("a module's function", "\n    made = classmethod(make)\n", "make"),
        ):
            with self.subTest(name):
                before = PAIR.replace(UNLISTED, "self.made('one').debug()").replace("class OneTest", outside) + member
                self._another_runs(before, user)

    def test_a_static_method_or_a_property_made_by_assignment_is_read_as_one(self) -> None:
        """A static method's first parameter is whatever a caller gives it, a property's is the instance."""
        box = "class Box:\n    def look(item, name):\n        return getattr(item, 'test_' + name)\n\n"
        box += "    look = staticmethod(look)\n\n\nclass OneTest"
        before = PAIR.replace(UNLISTED, "Box.look(self, 'one')()").replace("class OneTest", box)
        self._another_runs(before, "Box.look")
        kind = "\n    def kind(case):\n        return case.__class__\n\n    kind = property(kind)\n"
        self._another_runs(PAIR.replace(UNLISTED, "self.kind('test_' + 'one').debug()") + kind, "OneTest.kind")

    def test_a_listed_test_whose_class_is_handed_out_is_used(self) -> None:
        """Whoever holds the class can run any test of it, so each thing that names the class by itself runs them."""
        other = "\n\nclass OtherTest(unittest.TestCase):\n    def test_o(self):\n        {}\n"
        for made, call, user in (
            ("\n\nAlias = OneTest\n", "Alias.test_one(self)", "Alias"),
            ("\n\nCASES = (OneTest,)\n", "[case.test_one(self) for case in CASES]", "CASES"),
            ("\n\ndef case():\n    return OneTest\n", "case().test_one(self)", "case"),
            (
                "\n\nclass SubTest(OneTest):\n    def test_one(self):\n        pass\n",
                "SubTest.mro()[1].test_one(self)",
                "OtherTest.test_o",
            ),
            (
                "",
                "unittest.defaultTestLoader.loadTestsFromTestCase(OneTest).run(unittest.TestResult())",
                "OtherTest.test_o",
            ),
            ("", "OneTest('test_' + 'one').run()", "OtherTest.test_o"),
        ):
            with self.subTest(call):
                self._another_runs(PAIR + made + other.format(call), user)

    def test_a_listed_test_no_other_can_run_changes(self) -> None:
        """The class's name, and a look-up by a made name on another object, hand out no test of it."""
        sub = "\n\nclass SubTest(OneTest):\n    def test_one(self):\n        self.assertTrue(3)\n\n"
        sub += "    def test_s(self):\n        self.assertTrue(4)\n"
        borrowed = "\n    def scan(self):\n        return 2\n\n\nclass OtherTest(unittest.TestCase):\n"
        borrowed += "    scan = OneTest.scan\n\n    def test_o(self):\n        self.assertEqual(self.scan(), 2)\n"
        for before in (
            PAIR.replace(UNLISTED, "self.assertEqual(type(self).__name__, 'x')"),
            PAIR.replace(UNLISTED, "self.assertIs(type(self.count), int)"),
            PAIR + sub,
            PAIR + borrowed,
        ):
            with self.subTest(before):
                code, lines = self._pair(before, before.replace(LISTED, "self.assertTrue(2)"))
                self.assertEqual(code, 0, lines)

    def test_a_class_a_module_only_borrows_from_and_unbinds_is_handed_to_nobody(self) -> None:
        scan = PAIR + "\n    def scan(self):\n        return 2\n"
        other = f"import unittest\n\nfrom {MA} import OneTest\n\n\nclass OtherTest(unittest.TestCase):\n"
        other += "    scan = OneTest.scan\n\n    def test_o(self):\n        self.assertEqual(self.scan(), 2)\n"
        other += "\n\ndel OneTest\n"
        after = scan.replace(LISTED, "self.assertTrue(2)")
        code, lines = _verdict({A: scan, B: other}, {A: after, B: other}, _changed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual(code, 0, lines)

    def test_product_code_that_computes_names_runs_no_test_it_is_not_given(self) -> None:
        """A product function may look names up on its own objects; given the test itself it may find any test of it."""
        product = {"gate/zz/prod.py": "def read(item, name):\n    return getattr(item, name + '_x', vars(item))\n"}
        for call, want in (("prod.read([], 'a')", 0), ("prod.read(self, 'a')", 1), ("prod.read(item=self)", 1)):
            with self.subTest(call):
                before = PAIR.replace("import unittest\n", "import unittest\n\nfrom gate.zz import prod\n")
                before = before.replace(UNLISTED, call)
                after = before.replace(LISTED, "self.assertTrue(2)")
                code, lines = _verdict(
                    {A: before, **product}, {A: after, **product}, _changed(f"py:{MA}.OneTest.test_one")
                )
                self.assertEqual(code, want, lines)

    PRODUCT = {
        "gate/zz/prod.py": "def drive(item):\n    return getattr(item, 'test_' + 'one')\n\n\n"
        "class Store:\n    def keep(self, item):\n        return getattr(item, 'test_' + 'one')\n"
    }

    def _given(self, call: str, top: str = "", tail: str = "") -> tuple[int, list[str]]:
        before = PAIR.replace("import unittest\n", "import functools\nimport unittest\n\nfrom gate.zz import prod\n")
        before = before.replace(UNLISTED, call).replace("class OneTest", top + "class OneTest") + tail
        after = before.replace(LISTED, "self.assertTrue(2)")
        return _verdict({A: before, **self.PRODUCT}, {A: after, **self.PRODUCT}, _changed(f"py:{MA}.OneTest.test_one"))

    def test_product_code_given_the_test_in_any_way_may_run_any(self) -> None:
        check = "def check(case):\n    prod.drive(case)\n\n\n"
        for name, case in {
            "in a tuple": ("prod.drive((self,))",),
            "in a table": ("prod.drive({'case': self})",),
            "spread": ("prod.drive(*[self])",),
            "by a helper": ("check(self)", check),
            "by a helper of the helper": ("outer(self)", check + "def outer(test):\n    check(case=test)\n\n\n"),
            "by a helper, second": ("pair(1, self)", "def pair(n, case):\n    prod.drive([n, case])\n\n\n"),
            "by a helper, from the rest": ("rest(1, self)", "def rest(*items):\n    prod.drive(items)\n\n\n"),
            "by a method": ("self.hand(self)", "", "\n    def hand(self, case):\n        prod.drive(case)\n"),
            "by a local function": ("def go(case):\n            prod.drive(case)\n\n        go(self)",),
            "by a lambda": ("(lambda case: prod.drive(case))(self)",),
            "under another name": ("case = self\n        prod.drive(case)",),
            "from a list": ("cases = []\n        cases.append(self)\n        prod.drive(cases)",),
            "from a loop": ("for case in (self,):\n            prod.drive(case)",),
            "by a partial": ("functools.partial(prod.drive, self)()",),
            "by unittest": ("self.addCleanup(prod.drive, self)",),
            "to a method": ("prod.Store().keep(self)",),
            "by a function it is given": ("run(prod.drive, self)", "def run(go, case):\n    go(case)\n\n\n"),
            "from a table of functions": ("GO['a'](self)", "GO = {'a': prod.drive}\n\n\n"),
            "by a local function bound again": (
                "go = print\n        go = GO['a']\n        go(self)",
                "GO = {'a': prod.drive}\n\n\n",
            ),
            "by a function given back": ("made()(self)", "def made():\n    return prod.drive\n\n\n"),
            "under a name of the module": ("go(self)", "go = prod.drive\n\n\n"),
            "as a member": ("self.go()", "", "\n    go = prod.drive\n"),
            "as a property": ("self.go", "", "\n    go = property(prod.drive)\n"),
            "from a property": ("prod.drive(self.me)", "", "\n    @property\n    def me(self):\n        return self\n"),
            "from a property made by a call": (
                "prod.drive(self.me)",
                "",
                "\n    me = property(lambda self: self)\n",
            ),
            "from what a function gives": ("prod.drive(next(iter([lambda: self]))())",),
            "under a name it is set to": (
                "world = World()\n        setattr(world, 'case', self)\n        world.run()",
                "class World:\n    case = None\n\n    def run(self):\n        prod.drive(self.case)\n\n\n",
            ),
            "kept in a fixture": (
                "World(self).run()",
                "class World:\n    def __init__(self, case):\n        self.case = case\n\n"
                "    def run(self):\n        prod.drive(self.case)\n\n\n",
            ),
            "given back by a helper": (
                "prod.drive(wrap(self))",
                "def wrap(case):\n    return [case]\n\n\n",
            ),
        }.items():
            with self.subTest(name):
                code, lines = self._given(*case)
                self.assertEqual(code, 1, lines)
                self.assertIn("may run it: it gives a test to product code", lines[0])

    def test_a_class_made_where_it_is_used_is_followed(self) -> None:
        """A class inside a test, or inside its class, binds no name of the module."""
        keeps = "def __init__(self, case):\n                self.case = case\n\n            "
        local = "class Local:\n            {}\n\n        {}"
        kit = "\n    class Kit:\n        def go(case):\n            {}\n"
        for call, tail in (
            (local.format(keeps + "def go(self):\n                prod.drive(self.case)", "Local(self).go()"), ""),
            (local.format("def go(self, case):\n                prod.drive(case)", "Local().go(self)"), ""),
            ("type(self).Kit.go(self)", kit.format("prod.drive(case)")),
            ("type(self).Kit.go(self)", kit.format("getattr(case, 'test_' + 'one')()")),
        ):
            with self.subTest(call, tail=tail):
                code, lines = self._given(call, "", tail)
                self.assertEqual(code, 1, lines)

    def test_what_python_calls_on_a_fixture_is_given_the_test(self) -> None:
        """An operator, an item or a call of a fixture runs a special method of it, which nothing names."""
        keeps = "class Box:\n    def __init__(self, case=None):\n        self.case = case\n\n    def {}\n\n\n"
        for method, call in {
            "__call__(self, case):\n        prod.drive(case)": "Box()(self)",
            "__add__(self, case):\n        prod.drive(case)": "Box() + self",
            "__setitem__(self, name, case):\n        prod.drive(case)": "Box()['a'] = self",
            "__iter__(self):\n        yield self.case": "[prod.drive(case) for case in Box(self)]",
            "__getitem__(self, name):\n        return self.case": "prod.drive(Box(self)['a'])",
            "__getattr__(self, name):\n        return self.case": "prod.drive(Box(self).any)",
            "__enter__(self):\n        return self.case\n\n    def __exit__(self, *_):\n        pass": (
                "with Box(self) as case:\n            prod.drive(case)"
            ),
        }.items():
            with self.subTest(call):
                code, lines = self._given(call, keeps.format(method))
                self.assertEqual(code, 1, lines)
        code, lines = self._given("prod.drive(Box(self))", keeps.format("size(self):\n        return 1"))
        self.assertEqual(code, 0, lines)

    def test_product_code_given_what_a_test_owns_runs_none(self) -> None:
        for name, case in {
            "a value of the test": ("self.n = [1]\n        prod.drive(self.n)",),
            "a method's result": ("prod.drive(self.count())", "", "\n    def count(self):\n        return 1\n"),
            "a helper's other argument": (
                "pair(1, self)",
                "def pair(n, case):\n    prod.drive(n)\n    case.n = n\n\n\n",
            ),
            "a helper's result": (
                "prod.drive(make(self))",
                "def make(case):\n    case.n = 1\n    return [case.n]\n\n\n",
            ),
            "a helper given no test": ("check(1)", "def check(case):\n    prod.drive(case)\n\n\n"),
            "text about it": ("prod.drive(str(self))",),
            "a member that is no function": ("self.fail()", "", "\n    size = prod.drive.__name__\n"),
            "a function beside a test given to none": (
                "check(self, prod.drive)",
                "def check(case, go):\n    case.n = go([1])\n\n\n",
            ),
        }.items():
            with self.subTest(name):
                code, lines = self._given(*case)
                self.assertEqual(code, 0, lines)

    def test_a_fixtures_method_given_the_test_looks_up_on_it(self) -> None:
        """A fixture's own parameter is an instance of it, unless the method is called with another object."""
        box = "class Box:\n    def get(self, name):\n        return getattr(self, 'test_' + name)\n\n\n"
        for call, tail in (
            ("Box.get(self, 'one')()", ""),
            ("functools.partial(Box.get, self)('one')()", ""),
            ("self.get('one')()", "\n    get = Box.get\n"),
            ("{'a': Box.get}['a'](self, 'one')()", ""),
            ("made()(self, 'one')()", "\n\ndef made():\n    return Box.get\n"),
            ("Heir.look(self)", "\n\nclass Heir(Box):\n    def look(self):\n        super().get('one')()\n"),
        ):
            with self.subTest(call):
                code, lines = self._given(call, box, tail)
                self.assertEqual(code, 1, lines)
                why = "looks up a name it makes on self, which may be a test"
                self.assertIn(f"{MA}.Box.get ({A}:9) may run it: it {why}", lines[0])

    def test_a_changed_helper_no_listed_test_reaches_is_unequal(self) -> None:
        before = PAIR.replace("class OneTest", "def spare():\n    return 1\n\n\nclass OneTest")
        after = before.replace("return 1", "return 2").replace(LISTED, "self.assertTrue(2)")
        self._named(self._pair(before, after), f"{MA}.spare differs", "no listed test reaches it")

    def test_a_name_of_one_statement_an_unlisted_test_reads_is_used(self) -> None:
        before = PAIR.replace("class OneTest", "SENT, WANT = 1, 3\n\n\nclass OneTest")
        for listed, unlisted in (("SENT", "WANT"), ("WANT", "SENT")):
            with self.subTest(unlisted):
                side = before.replace(LISTED, f"self.assertTrue({listed})").replace(
                    UNLISTED, f"self.assertEqual({unlisted}, 4)"
                )
                got = self._pair(side, side.replace("= 1, 3", "= 4, 4"))
                self._named(got, f"{MA}.SENT differs", f"is used by {MA}.OneTest.test_two")


# A listed test and an unlisted one that both rest on what `want` gives, each through a member of their class.
REST = (
    "import unittest\n\n\ndef want():\n    return 3\n\n\n"
    "def check(case):\n    case.assertEqual(case.expected(), 3)\n\n\n"
    "class OneTest(unittest.TestCase):\n    def expected(self):\n        return want()\n\n"
    "    def test_one(self):\n        self.assertTrue(self.expected())\n\n"
    "    def test_two(self):\n        check(self)\n"
)
HOOK = (
    "class Base(unittest.TestCase):\n    def expected(self):\n        return 0\n\n"
    "    def check(self):\n        check(self)\n\n\n"
)


class UnchangedMemberTest(unittest.TestCase):
    """A changed helper that a member which stays as it is calls, where an unlisted test uses that member without
    naming it: the helper is the unlisted test's too."""

    def _swap(self, *pairs: tuple[str, str]) -> str:
        text = REST
        for old, new in pairs:
            self.assertIn(old, text)
            text = text.replace(old, new)
        return text

    def _refused(self, before: str, changed: str = "want", old: str = "return 3", new: str = "return 4") -> None:
        self.assertIn(old, before)
        code, lines = _verdict({A: before}, {A: before.replace(old, new)}, _changed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual(code, 1, lines)
        self.assertTrue(any(f"{MA}.{changed} differs and is used by" in line for line in lines), lines)

    def test_a_member_read_by_its_name_alone_makes_its_helpers_the_readers(self) -> None:
        member = "def expected(self):\n        return want()"
        for name, pairs in {
            "a helper's parameter": (),
            "a class-level value": (
                (member, "expected = want()"),
                ("expected())", "expected)"),
                ("expected(),", "expected,"),
            ),
            "getattr": (("check(self)", "self.assertEqual(getattr(self, 'expected')(), 3)"),),
            "a computed name": (("check(self)", "self.assertEqual(getattr(self, 'expec' + 'ted')(), 3)"),),
            "a local name": (("check(self)", "case = self\n        self.assertEqual(case.expected(), 3)"),),
            "a lambda's parameter": (("check(self)", "(lambda t: t.assertEqual(t.expected(), 3))(self)"),),
            "an override": (
                ("check(self)\n", "self.check()\n"),
                ("class OneTest(unittest.TestCase)", HOOK + "class OneTest(Base)"),
            ),
        }.items():
            with self.subTest(name):
                self._refused(self._swap(*pairs))

    def test_what_the_member_holds_is_the_readers(self) -> None:
        number = self._swap(("return want()", "return self.number()\n\n    def number(self):\n        return want()"))
        self._refused(number)
        self._refused(number.replace("return want()", "return 1"), "OneTest.number", "return 1", "return 2")
        world = self._swap(("def want():\n    return 3", "class World:\n    size = 3"), ("want()", "World()"))
        self._refused(world.replace("(), 3)", "().size, 3)"), "World.size", "size = 3", "size = 4")

    def test_a_member_is_followed_to_the_next_one_read_by_name(self) -> None:
        """check reads first, which hands the case to what reads second, which calls want."""
        again = "def again(case):\n    return case.second()\n\n\nclass OneTest"
        members = "def first(self):\n        return again(self)\n\n    def second(self):\n        return want()"
        self._refused(
            self._swap(
                ("class OneTest", again),
                ("def expected(self):\n        return want()", members),
                ("self.expected()", "self.first() and self.second()"),
                ("case.expected()", "case.first()"),
            )
        )

    def test_a_listed_test_another_runs_by_name_hands_it_its_helpers(self) -> None:
        self._refused(self._swap(("case.assertEqual(case.expected(), 3)", "case.test_one()")))

    def test_a_test_a_base_holds_runs_on_the_class_that_gives_the_name(self) -> None:
        """The inherited test reads a member its own class does not define."""
        base = "class Base:\n    def test_two(self):\n        self.assertEqual(self.expected(), 3)\n\n\n"
        before = self._swap(
            ("class OneTest(unittest.TestCase)", base + "class OneTest(Base, unittest.TestCase)"),
            ("\n    def test_two(self):\n        check(self)\n", ""),
        )
        self._refused(before)
        self._refused(before, "OneTest.expected", "return want()", "return -want()")
        verify = before.replace("class Base:\n    def test_two", "class Base:\n    def verify")
        called = "\n    def test_two(self):\n        self.verify()\n"
        self._refused(verify + called)
        self._refused(
            verify.replace("case.assertEqual(case.expected(), 3)", "case.verify()")
            + called.replace("self.verify()", "check(self)")
        )

    def test_the_refusal_names_the_member_and_who_reads_it(self) -> None:
        code, lines = _verdict(
            {A: REST}, {A: REST.replace("return 3", "return 4")}, _changed(f"py:{MA}.OneTest.test_one")
        )
        why = (
            f"is used by {MA}.OneTest.expected ({A}:14), which {MA}.check ({A}:9) may read; list every test it changes"
        )
        self.assertEqual((code, lines[0]), (1, f"renamecheck: {MA}.want differs and {why}"))

    def test_a_removal_leaves_a_kept_test_its_helpers(self) -> None:
        one = "    def test_one(self):\n        self.assertTrue(self.expected())\n\n"
        after = _without(_without(REST, one), "def want():\n    return 3\n\n\n")
        code, lines = _verdict({A: REST}, {A: after}, _removed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual((code, lines[0]), (1, f"renamecheck: {MA}: want differs"))

    def test_a_helper_no_unlisted_test_can_reach_changes(self) -> None:
        one, two = f"py:{MA}.OneTest.test_one", f"py:{MA}.OneTest.test_two"
        apart = self._swap(("check(self)", "self.assertEqual(2, 2)"))
        other = self._swap(
            ("check(self)", "hand(self)"), ("class OneTest", "def hand(case):\n    case.size()\n\n\nclass OneTest")
        )
        # every test of the class is listed, and another class's test runs the base's own set-up and hook
        own = "    def setUp(self):\n        super().setUp()\n        self.n = want()\n\n    def expected(self):"
        hooked = REST.replace("class OneTest(unittest.TestCase)", HOOK + "class OneTest(Base)")
        hooked = hooked.replace("    def expected(self):\n        return want()", own + "\n        return want()")
        hooked += "\n\nclass OtherTest(Base):\n    def setUp(self):\n        super().setUp()\n\n"
        hooked += "    def test_o(self):\n        self.check()\n"
        hooked = hooked.replace(
            "class Base(unittest.TestCase):\n",
            "class Base(unittest.TestCase):\n    def setUp(self):\n        self.m = 1\n\n",
        )
        # a helper of the base that only another class's test calls spells the member's name, on an object of its own
        spelled = HOOK.replace("expected(self):\n        return 0", "fill(self):\n        return {'expected': 1}")
        another = "\n\nclass OtherTest(Base):\n    def test_o(self):\n        self.assertTrue(self.fill())\n"
        based = REST.replace("class OneTest(unittest.TestCase)", spelled + "class OneTest(Base)") + another
        for before, listed in (
            (REST, (one, two)),
            (apart, (one,)),
            (other, (one,)),
            (based, (one, two)),
            (hooked, (one, two)),
        ):
            with self.subTest(before):
                code, lines = _verdict({A: before}, {A: before.replace("return 3", "return 4")}, _changed(*listed))
                self.assertEqual(code, 0, lines)
                self.assertIn(f"renamecheck: {MA}: want changed; only listed tests reach it", lines)


# An unlisted test that runs visit_Name through the standard class its own class derives from.
VISITS = (
    "import ast\nimport unittest\nimport unittest.mock\n\nfrom gate.zz import prod\n\n\n"
    "def want():\n    return 3\n\n\n"
    "class OneTest(ast.NodeVisitor, unittest.TestCase):\n    def visit_Name(self, node):\n"
    "        self.assertEqual(want(), 3)\n\n    def test_one(self):\n        self.visit_Name(None)\n\n"
    "    def test_two(self):\n        self.visit(ast.parse('x'))\n"
)


class OwnBaseTest(unittest.TestCase):
    """The methods of a class from outside the gate's tests run on the test that derives from it, and may call a member
    by a name that no test's text shows."""

    PROD = {
        "gate/zz/prod.py": "class Walk:\n    def visit(self, tree):\n"
        "        return getattr(self, 'visit_' + 'Name')(tree)\n"
    }
    ONE, TWO = f"py:{MA}.OneTest.test_one", f"py:{MA}.OneTest.test_two"

    def _changed(
        self, *pairs: tuple[str, str], old: str, new: str, listed: tuple[str, ...] = (ONE,)
    ) -> tuple[int, list[str]]:
        text = VISITS
        for was, now in pairs:
            self.assertIn(was, text)
            text = text.replace(was, now)
        self.assertIn(old, text)
        return _verdict({A: text, **self.PROD}, {A: text.replace(old, new), **self.PROD}, _changed(*listed))

    BASE = "class OneTest(ast.NodeVisitor, unittest.TestCase)"
    WANT = ("return 3", "return 4")
    MEMBER = ("self.assertEqual(want(), 3)", "pass")

    def test_a_helper_a_base_may_call_is_every_tests_of_the_class(self) -> None:
        feed = "self.visit(ast.parse('x'))"
        for name, pairs in {
            "a standard class": (),
            "behind unittest's": ((self.BASE, "class OneTest(unittest.TestCase, ast.NodeVisitor)"),),
            "through a class of the gate": (
                (self.BASE, "class Walk(ast.NodeVisitor):\n    pass\n\n\nclass OneTest(Walk, unittest.TestCase)"),
            ),
            "by another name": ((self.BASE, "Walk = ast.NodeVisitor\n\n\nclass OneTest(Walk, unittest.TestCase)"),),
            "a class with a fixed name for it": (
                (self.BASE, "class OneTest(HTMLParser, unittest.TestCase)"),
                ("import ast\n", "import ast\nfrom html.parser import HTMLParser\n"),
                ("visit_Name", "handle_data"),
                (feed, "self.feed('x')\n        self.close()"),
            ),
            "a class of the product's": ((self.BASE, "class OneTest(prod.Walk, unittest.TestCase)"),),
        }.items():
            for old, new in (self.WANT, self.MEMBER):
                with self.subTest(name=name, old=old):
                    code, lines = self._changed(*pairs, old=old, new=new)
                    self.assertEqual(code, 1, lines)
                    code, lines = self._changed(*pairs, old=old, new=new, listed=(self.ONE, self.TWO))
                    self.assertEqual(code, 0, lines)

    def test_the_refusal_names_the_base_and_the_tests(self) -> None:
        why = f"may read it: it derives from ast.NodeVisitor, which may call any member; list {self.TWO}"
        code, lines = self._changed(old=self.MEMBER[0], new=self.MEMBER[1])
        self.assertEqual(
            (code, lines[0]), (1, f"renamecheck: {MA}.OneTest.visit_Name differs and {MA}.OneTest ({A}:12) {why}")
        )
        code, lines = self._changed(old=self.WANT[0], new=self.WANT[1])
        used = f"is used by {MA}.OneTest.visit_Name ({A}:14), which {MA}.OneTest ({A}:12) may read"
        self.assertEqual(
            (code, lines[0]), (1, f"renamecheck: {MA}.want differs and {used}; list every test it changes")
        )

    def test_a_base_that_calls_no_member_changes_nothing(self) -> None:
        for base in ("abc.ABC", "contextlib.AbstractContextManager"):
            with self.subTest(base):
                head = "import abc\nimport ast\nimport contextlib\n"
                pairs = (("import ast\n", head), (self.BASE, f"class OneTest({base}, unittest.TestCase)"))
                code, lines = self._changed(*pairs, old=self.MEMBER[0], new=self.MEMBER[1])
                self.assertEqual(code, 0, lines)

    def test_a_listed_test_and_a_fixture_of_its_own_change_alone(self) -> None:
        """No standard class calls a test by a name it makes; and a visitor that only a listed test makes is its own."""
        code, lines = self._changed(old="self.visit_Name(None)", new="self.assertTrue(1)")
        self.assertEqual(code, 0, lines)
        walk = "class Walk(ast.NodeVisitor):\n    def visit_Name(self, node):\n        return want()\n\n\n"
        member = "    def visit_Name(self, node):\n        self.assertEqual(want(), 3)\n\n"
        pairs = (
            (f"{self.BASE}:\n{member}", f"{walk}class OneTest(unittest.TestCase):\n"),
            ("self.visit_Name(None)", "Walk().visit(None)"),
            ("self.visit(ast.parse('x'))", "self.assertTrue(2)"),
        )
        code, lines = self._changed(*pairs, old=self.WANT[0], new=self.WANT[1])
        self.assertEqual(code, 0, lines)


PROD = "gate/zz/prod.py"
PRODUCT = {PROD: "def one():\n    return 1\n\n\nclass Store:\n    pass\n\n\ndef store():\n    return Store()\n"}
BOX = "class Box:\n    n = 1\n\n\n"


class LookUpTest(unittest.TestCase):
    """A name that is made as the test runs finds a listed test only on an object that may be one."""

    def _verdict(self, unlisted: str, top: str = "", member: str = "", *ids: str) -> tuple[int, list[str]]:
        before = PAIR.replace("import unittest\n", "import os\nimport unittest\n\nfrom gate.zz import prod\n")
        before = _head(before.replace("class OneTest", top + "class OneTest"), member).replace(UNLISTED, unlisted)
        after = before.replace(LISTED, "self.assertTrue(2)")
        return _verdict({A: before, **PRODUCT}, {A: after, **PRODUCT}, _changed(f"py:{MA}.OneTest.test_one", *ids))

    def test_a_look_up_on_an_object_that_is_no_test_finds_none(self) -> None:
        loop = "for name in ('one', 'two'):\n            "
        local = "box = Box()\n        " + loop
        for unlisted, top in (
            (loop + "self.assertTrue(getattr(prod, name))", ""),
            (loop + "self.assertTrue(hasattr(os, name))", ""),
            (loop + "self.assertTrue(getattr(os.path, name))", ""),
            ("self.assertIn('one', dir(prod))", ""),
            ("self.assertIn('one', prod.__dict__)", ""),
            ("self.assertEqual(vars(prod.store()), {})", ""),
            ("self.assertEqual(vars(prod.Store()), {})", ""),
            ("self.assertEqual(type(prod.one())(2), 2)", ""),
            ("self.assertEqual(vars(Box()), {})", BOX),
            (loop + "self.assertFalse(hasattr(Box, name))", BOX),
            (local + "setattr(box, name, 1)", BOX),
            ("box, n = Box(), 1\n        self.assertEqual((vars(box), n), ({}, 1))", BOX),
            ("self.assertTrue(Box())", "class Box:\n    def __init__(self):\n        self.kind = type(self)\n\n\n"),
            (
                "self.assertTrue(Box().get('n'))",
                BOX.rstrip() + "\n\n    def get(self, n):\n        return getattr(self, n)\n\n\n",
            ),
            ("for cls in (int, str):\n            self.assertIn(int, {cls, int})", ""),
        ):
            with self.subTest(unlisted):
                code, lines = self._verdict(unlisted, top)
                self.assertEqual(code, 0, lines)

    def test_a_look_up_on_what_may_be_a_test_may_find_any(self) -> None:
        call = "'test_' + 'one')()"
        held = "class Box:\n    def __init__(self, case):\n        self.case = case\n\n\n"
        for unlisted, top in (
            (f"box = self\n        getattr(box, {call}", BOX),
            (f"box = Box()\n        box = self\n        getattr(box, {call}", BOX),
            (f"for box in (self,):\n            getattr(box, {call}", BOX),
            (f"box = Box()\n        for box in (self,):\n            getattr(box, {call}", BOX),
            (f"(lambda box=self: getattr(box, {call})()", BOX),
            (f"getattr(Box(self).case, {call}", held),
            (f"box = Box(self)\n        getattr(box.case, {call}", held),
            (f"getattr(Box(), {call}", "class Box:\n    def __new__(cls):\n        return OneTest()\n\n\n"),
            (f"look(self, {call[:-3]})", "def look(box, name):\n    getattr(box, name)()\n\n\n"),
            (
                f"look(self, {call[:-3]})",
                BOX + "def look(box, name):\n    if not box:\n        box = Box()\n    getattr(box, name)()\n\n\n",
            ),
            (f"getattr(self if self else prod, {call}", ""),
        ):
            with self.subTest(unlisted):
                code, lines = self._verdict(unlisted, top)
                self.assertEqual(code, 1, lines)
        mix = "class Mix:\n    def test_one(self):\n        self.assertTrue(1)\n\n\nclass Box(Mix):\n    pass\n\n\n"
        for owner in ("Mix", "Box"):
            with self.subTest(owner):
                before = PAIR.replace("class OneTest(", mix + "class OneTest(Mix, ").replace(
                    "    def test_one(self):\n        self.assertTrue(1)\n\n    def test_two", "    def test_two"
                )
                before = before.replace(UNLISTED, f"getattr({owner}(), {call}")
                code, lines = _verdict(
                    {A: before},
                    {A: before.replace(LISTED, "self.assertTrue(2)")},
                    _changed(f"py:{MA}.OneTest.test_one"),
                )
                self.assertEqual(code, 1, lines)

    def test_a_set_up_that_looks_up_on_product_code_leaves_its_tests_free(self) -> None:
        member = "    def setUp(self):\n        self.missing = [n for n in ('one',) if not hasattr(prod, n)]\n\n"
        for ids in ((), (f"py:{MA}.OneTest.test_two",)):
            with self.subTest(ids):
                code, lines = self._verdict("self.assertFalse(self.missing)", "", member, *ids)
                self.assertEqual(code, 0, lines)

    def test_the_refusal_lists_the_tests_whose_set_up_does_it(self) -> None:
        """OneTest is listed whole, and another class's set-up hands its test to the helper the two share."""
        base = "class Base(unittest.TestCase):\n    def setUp(self):\n        self.rows = self.fill(self, ['id'])\n\n"
        base += "    def fill(self, box, names):\n        return [getattr(box, name) for name in names]\n\n\n"
        other = "\n\nclass OtherTest(Base):\n    def test_o(self):\n        self.assertTrue(self.rows)\n"
        before = PAIR.replace("import unittest\n", "import unittest\n\nfrom gate.zz import prod\n") + other
        before = before.replace("class OneTest(unittest.TestCase)", base + "class OneTest(Base)")
        one, two, rest = (f"py:{MA}.{name}" for name in ("OneTest.test_one", "OneTest.test_two", "OtherTest.test_o"))
        after = before.replace(LISTED, "self.assertTrue(2)")
        for listed, want in (((one, two), 1), ((one, two, rest), 0)):
            code, lines = _verdict({A: before, **PRODUCT}, {A: after, **PRODUCT}, _changed(*listed))
            self.assertEqual(code, want, lines)
            self.assertEqual(lines[0].endswith(f"on box, which may be a test; list {rest}"), bool(want), lines)

    def test_the_refusal_says_who_may_run_the_test_and_what_to_list(self) -> None:
        """A look-up is no use of the test: the line says what was looked up, where, and which tests run it."""
        helper = "    def look(self, name):\n        return getattr(self, name)()\n\n"
        two, set_up = "self.look('test_' + 'one')", "    def setUp(self):\n        getattr(self, 'n' + 'ame', None)\n\n"
        test_one, test_two = f"{MA}.OneTest.test_one", f"py:{MA}.OneTest.test_two"
        makes = "looks up a name it makes on self, which may be a test"
        for unlisted, member, why in (
            (
                "getattr(self, 'test_' + 'one')()",
                "",
                f"{MA}.OneTest.test_two ({A}:12) may run it: it {makes}",
            ),
            (two, helper, f"{MA}.OneTest.look ({A}:9) may run it: it {makes}"),
            ("self.fail()", set_up, f"{MA}.OneTest.setUp ({A}:9) may run it: it {makes}"),
            (
                "prod.store(self)",
                "",
                f"{MA}.OneTest.test_two ({A}:12) may run it: it gives a test to product code, which may look any name "
                "up",
            ),
            (
                "type(self)('test_' + 'one').run()",
                "",
                f"{MA}.OneTest.test_two ({A}:12) may run it: it takes the class of self, which may be a test",
            ),
        ):
            with self.subTest(unlisted):
                code, lines = self._verdict(unlisted, "", member)
                self.assertEqual((code, lines), (1, [f"renamecheck: {test_one} changes and {why}; list {test_two}"]))

    def test_the_refusal_names_the_object_a_look_up_is_on(self) -> None:
        """No look-up names the test it may run: the line names the code, the object it looks up on and the tests to
        list, and the code itself where no unlisted test runs it."""
        test_one, test_two = f"{MA}.OneTest.test_one", f"py:{MA}.OneTest.test_two"
        two, set_up = (
            f"{MA}.OneTest.test_two ({A}:12) may run it: it",
            f"{MA}.OneTest.setUpClass ({A}:10) may run it: it",
        )
        on_self = "looks up a name it makes on self, which may be a test"
        held = "    @classmethod\n    def setUpClass(cls):\n        {}\n\n"
        fixture = "class Box:\n    def __init__(self, case):\n        self.kind = type(case)\n\n\n"
        helper = "def look(case):\n    return getattr(case, 'test_' + 'one')\n\n\n"
        for unlisted, top, member, why in (
            ("vars(self)['test_' + 'one'](self)", "", "", f"{two} {on_self}"),
            ("self.assertIn('x', dir(self))", "", "", f"{two} {on_self}"),
            ("setattr(self, 'n' + 'ame', 1)", "", "", f"{two} {on_self}"),
            ("self.__dict__['test_' + 'one'](self)", "", "", f"{two} {on_self}"),
            (
                "getattr(type(self), 'test_' + 'one')(self)",
                "",
                "",
                f"{two} looks up a name it makes on type(self), which may be a test",
            ),
            ("self.__class__('test_' + 'one').run()", "", "", f"{two} takes the class of self, which may be a test"),
            (
                "self.fail()",
                "",
                held.format("cls.addClassCleanup(delattr, cls, 'n' + 'ame')"),
                f"{set_up} looks up a name it makes on cls, which may be a test",
            ),
            (
                "next(map(type, (self,)))('test_' + 'one').run()",
                "",
                "",
                f"{two} takes type, which may give the class of a test",
            ),
            (
                "self.fail()",
                "",
                held.format("cls('test_' + 'one').run()"),
                f"{set_up} takes cls, which may give the class of a test",
            ),
            (
                "self.assertTrue(Box(self))",
                fixture,
                "",
                f"{MA}.Box.__init__ ({A}:9) may run it: it takes the class of case, which may be a test",
            ),
            (
                "self.assertTrue(look(self))",
                helper,
                "",
                f"{MA}.look ({A}:8) may run it: it looks up a name it makes on case, which may be a test",
            ),
        ):
            with self.subTest(unlisted, member=member):
                code, lines = self._verdict(unlisted, top, member)
                self.assertEqual((code, lines), (1, [f"renamecheck: {test_one} changes and {why}; list {test_two}"]))
        look = "    def look(self, name):\n        return getattr(self, name)\n\n"
        code, lines = self._verdict("self.fail()", "", look)
        why = f"{MA}.OneTest.look ({A}:9) may run it: it {on_self}; list the tests that run {MA}.OneTest.look"
        self.assertEqual((code, lines), (1, [f"renamecheck: {test_one} changes and {why}"]))


class ClassReadTest(unittest.TestCase):
    """A class body that reads a name it binds reads the module's until it has bound its own, and what the unlisted
    tests take from the class is then the module's."""

    WANT = "def want():\n    return 3\n\n\n"
    ROWS = "ROWS = [3]\n\n\n"
    WORLD = "class World:\n    size = 3\n\n\n"

    def _verdict(self, helper: str, member: str, listed: str, unlisted: str) -> tuple[int, list[str]]:
        before = _head(PAIR.replace("class OneTest", helper + "class OneTest"), member)
        before = before.replace(LISTED, f"self.assertTrue({listed})").replace(UNLISTED, unlisted)
        return _verdict({A: before}, {A: before.replace("3", "4", 1)}, _changed(f"py:{MA}.OneTest.test_one"))

    def _refused(self, helper: str, member: str, listed: str, unlisted: str) -> None:
        code, lines = self._verdict(helper, member, listed, unlisted)
        self.assertEqual(code, 1, lines)
        self.assertRegex(lines[0], rf"{MA}\.(want|ROWS|World\.size) differs and is used by {MA}\.(OneTest|World)\.")

    def test_a_class_that_binds_the_module_name_it_reads(self) -> None:
        own = "    want = {}\n\n"
        for name, case in {
            "a static method": (self.WANT, own.format("staticmethod(want)"), "want()", "self.want()"),
            "itself": (self.WANT, own.format("want"), "want()", "type(self).want()"),
            "a property": (self.WANT, own.format("property(lambda self, f=want: f())"), "want()", "self.want"),
            "a longer list": (self.ROWS, "    ROWS = [*ROWS, 5]\n\n", "ROWS", "self.ROWS[0]"),
            "a call": (self.ROWS, "    ROWS = sorted(ROWS)\n\n", "ROWS", "self.ROWS[0]"),
            "added to": (self.ROWS, "    ROWS += [5]\n\n", "ROWS", "self.ROWS[0]"),
            "a class of its name": (
                self.WORLD,
                "    class World(World):\n        pass\n\n",
                "World.size",
                "self.World.size",
            ),
            "a generic class of its name": (
                self.WORLD,
                "    class World[T](World):\n        pass\n\n",
                "World.size",
                "self.World.size",
            ),
            "a default": (self.WANT, "    def want(self, n=want):\n        return n()\n\n", "want()", "self.want()"),
            "bound below": (self.WANT, "    n = want()\n    want = None\n\n", "want()", "self.n"),
            "declared above": (self.WANT, "    want: object\n    n = want()\n\n", "want()", "self.n"),
            "unbound above": (self.WANT, "    want = 1\n    del want\n    n = want()\n\n", "want()", "self.n"),
            "bound by a walrus beside it": (
                self.WANT,
                "    n = (want(), want := 1)\n\n",
                "want()",
                "self.n[0]",
            ),
            "a comprehension, which does not see the class": (
                self.WANT,
                "    want = 1\n    n = [want() for _ in (1,)]\n\n",
                "want()",
                "self.n[0]",
            ),
        }.items():
            with self.subTest(name):
                *shape, unlisted = case
                self._refused(*shape, f"self.assertEqual({unlisted}, 4)")

    def test_a_fixture_class_and_one_made_in_a_test(self) -> None:
        world = "class World:\n    want = staticmethod(want)\n"
        read = "self.assertEqual(World().want(), 4)"
        self._refused(self.WANT + world + "\n\n", "", "want()", read)
        local = "".join(f"        {line}\n" for line in world.splitlines()).lstrip()
        self._refused(self.WANT, "", "want()", f"{local}\n        {read}")

    def test_a_name_the_class_has_bound_is_its_own(self) -> None:
        """Only the class's binding is read here, so the module's may change with the listed test."""
        for member in ("    want = staticmethod(len)\n    n = want\n\n", "    def want(self):\n        return 4\n\n"):
            with self.subTest(member):
                code, lines = self._verdict(self.WANT, member, "want()", "self.assertTrue(type(self).want)")
                self.assertEqual(code, 0, lines)


class ImportedNameTest(unittest.TestCase):
    """A name a module or a class body only imports stands for what it imports, however many modules pass it on."""

    WANT = "def want():\n    return 3\n"
    Z = "gate/zz/tests/support_z.py"
    OTHER = "import unittest\n\n{}\n\n\nclass TwoTest(unittest.TestCase):\n    def test_two(self):\n        {}\n"

    def _verdict(self, a: str, *ids: str, **others: str) -> tuple[int, list[str]]:
        """The verdict on a change of what support_a's want gives, ids (test_one) listed."""
        before = {A: a, S: self.WANT, **others}
        after = {**before, S: self.WANT.replace("3", "4")}
        return _verdict(before, after, _changed(*(ids or (f"py:{MA}.OneTest.test_one",))))

    def _refused(self, a: str, user: str, **others: str) -> None:
        code, lines = self._verdict(a, **others)
        self.assertEqual(code, 1, lines)
        self.assertIn(f"{MS}.want differs and is used by {user}", lines[0])

    def _one(self, imported: str, member: str = "", unlisted: str = UNLISTED) -> str:
        text = _head(PAIR.replace("import unittest\n", f"import unittest\n\n{imported}\n"), member)
        read = (
            "support_a.want()" if "import support_a" in imported else "need()" if " as need" in imported else "want()"
        )
        return text.replace(LISTED, f"self.assertTrue({read})").replace(UNLISTED, unlisted)

    def test_a_helper_read_through_a_module_that_only_imports_it(self) -> None:
        tests = "from gate.zz.tests import test_a as ta"
        borrowed = f"from {MS} import want"
        z = {self.Z: borrowed + "\n"}
        through = "from gate.zz.tests import support_z"
        one = self._one(borrowed)
        for a, others, head, read in (
            (one, {}, tests, "ta.want()"),
            (one, {}, f"from {MA} import want", "want()"),
            (self._one(f"from {MS} import want as need"), {}, tests, "ta.need()"),
            (one, z, through, "support_z.want()"),
            (one, z, "from gate.zz.tests.support_z import want", "want()"),
            (self._one("from gate.zz.tests.support_z import want"), z, tests, "ta.want()"),
        ):
            with self.subTest(head, read=read):
                b = self.OTHER.format(head, f"self.assertEqual({read}, 4)")
                self._refused(a, f"{MB}.TwoTest.test_two ({B}:", **{B: b}, **others)

    def test_a_helper_one_of_two_imports_of_a_name_brings(self) -> None:
        """Which import of a block ran is not followed, so the name stands for what each brings."""
        more = {self.Z: "def want():\n    return 4\n"}
        two = "if self:\n            from gate.zz.tests.support_z import want\n        else:\n"
        two += f"            from {MS} import want\n        self.assertEqual(want(), 4)"
        self._refused(self._one("from gate.zz.tests import support_a", unlisted=two), f"{MA}.OneTest.test_two", **more)

    def test_a_listed_test_run_through_a_module_that_only_imports_its_class(self) -> None:
        passes = {B: f"from {MA} import OneTest\n"}
        runs = "self.assertTrue(test_b.OneTest('test_' + 'one').run().wasSuccessful())"
        c = {"gate/zz/tests/test_c.py": self.OTHER.format("from gate.zz.tests import test_b", runs)}
        before = {A: PAIR, **passes, **c}
        code, lines = _verdict(
            before, {**before, A: PAIR.replace(LISTED, "self.assertTrue(2)")}, _changed(f"py:{MA}.OneTest.test_one")
        )
        self.assertEqual(code, 1, lines)
        self.assertIn(f"{MA}.OneTest.test_one changes and", lines[0])

    def test_an_import_in_a_class_body(self) -> None:
        member = f"    from {MS} import want\n\n"
        module = "from gate.zz.tests import support_a"
        user = f"{MA}.OneTest.#statement 1 ({A}:7)"
        for read in ("self.want", "type(self).want", "getattr(self, 'want')", "(lambda case: case.want)(self)"):
            with self.subTest(read):
                self._refused(self._one(module, member, f"self.assertEqual({read}(), 4)"), user)
        world = f"\n\n\nclass World:\n    from {MS} import want"
        for read in ("World.want()", "World().want()", "vars(World)['want']()"):
            with self.subTest(read):
                self._refused(self._one(module + world, unlisted=f"self.assertEqual({read}, 4)"), f"{MA}.")
        local = f"class World:\n            from {MS} import want\n\n        self.assertEqual(World().want(), 4)"
        self._refused(self._one(module, unlisted=local), f"{MA}.OneTest.test_two")

    def test_an_imported_helper_only_listed_tests_read_changes(self) -> None:
        member = f"    from {MS} import want\n\n"
        z = {self.Z: f"from {MS} import want\n"}
        alone = self._one("from gate.zz.tests import support_a", member).replace("support_a.want()", "self.want()")
        for name, a, others in (
            ("in the class", alone.replace("from gate.zz.tests import support_a\n", "import os\n"), {}),
            ("through a module", self._one("from gate.zz.tests.support_z import want"), z),
        ):
            with self.subTest(name):
                code, lines = self._verdict(a, **others)
                self.assertEqual(code, 0, lines)

    def test_a_test_a_class_binds_by_assignment_runs_what_it_names(self) -> None:
        """No map can list it, so what it uses is never only a listed test's, though a listed test calls it too."""
        own = self._one("from gate.zz.tests import support_a", "    test_x = staticmethod(support_a.want)\n\n")
        self._refused(own.replace("support_a.want())", "self.test_x())"), f"{MA}.OneTest.test_x")


class ClassBodyTest(unittest.TestCase):
    """Each statement of a class's body is compared, whatever its kind and however often a name is bound."""

    PROPERTY = (
        "    @property\n    def n(self):\n        return {}\n\n    @n.setter\n    def n(self, value):\n        pass\n\n"
    )

    def _both_kinds(self, before: str, after: str) -> list[tuple[int, list[str]]]:
        """The verdicts on a body change of test_one and on a removal of it, over the same edit of the class's body."""
        one = f"    def test_one(self):\n        {LISTED}\n\n"
        test_id = f"py:{MA}.OneTest.test_one"
        changed = after.replace(LISTED, "self.assertTrue(2)")
        return [
            _verdict({A: before}, {A: changed}, _changed(test_id)),
            _verdict({A: before}, {A: _without(after, one)}, _removed(test_id)),
        ]

    def test_a_statement_that_takes_a_test_away_is_unequal(self) -> None:
        for statement, place in {
            "    del test_two\n": 3,
            "    import json as test_two\n": 3,
            "    from json import loads as test_two\n": 3,
            "    type test_two = int\n": 3,
        }.items():
            with self.subTest(statement):
                body, gone = self._both_kinds(PAIR, PAIR + "\n" + statement)
                self.assertEqual(body, (1, [f"renamecheck: {MA}: OneTest.statement {place} differs"]))
                self.assertEqual(gone, (1, [f"renamecheck: {MA}: OneTest.statement {place - 1} differs"]))

    def test_the_first_of_two_bindings_of_a_name_is_compared(self) -> None:
        rows = "    ROWS = [(4, 3)]\n    ROWS = ROWS + [(3, 3)]\n\n"
        prop = self.PROPERTY.format("4")
        for body, old, new, label in (
            (rows, "ROWS = [(4, 3)]", "ROWS = []", "ROWS"),
            (prop, "return 4", "return 3", "n"),
        ):
            for listed in ("", f"        self.assertTrue(self.{label})\n"):
                with self.subTest(label, listed=listed):
                    before = _head(PAIR, body).replace(UNLISTED, f"self.assertEqual(self.{label}, 3)")
                    for code, lines in self._both_kinds(before, before.replace(old, new)):
                        self.assertEqual(code, 1, lines)
                        self.assertIn(
                            f"renamecheck: {MA}.OneTest.{label} differs and its name is bound more than once", lines
                        )
                    reads = before.replace(UNLISTED, UNLISTED + "\n" + listed)
                    code, lines = _verdict(
                        {A: reads}, {A: reads.replace(UNLISTED, "self.fail()")}, _changed(f"py:{MA}.OneTest.test_two")
                    )
                    self.assertEqual(code, 0, lines)

    def test_what_an_unlisted_tests_getter_calls_is_used(self) -> None:
        before = _head(PAIR, self.PROPERTY.format("count()")).replace(
            "class OneTest", "def count():\n    return 4\n\n\nclass OneTest"
        )
        before = before.replace(LISTED, "self.assertTrue(self.n + count())").replace(
            UNLISTED, "self.assertEqual(self.n, 3)"
        )
        code, lines = _verdict(
            {A: before}, {A: before.replace("return 4", "return 3")}, _changed(f"py:{MA}.OneTest.test_one")
        )
        self.assertEqual(code, 1, lines)
        self.assertIn(f"{MA}.count differs and is used by {MA}.OneTest.n", lines[0])

    def test_members_in_another_order_are_unequal(self) -> None:
        rows = "    ROWS = [1]\n    MORE = ROWS + [2]\n\n"
        after = _head(PAIR, "    MORE = ROWS + [2]\n    ROWS = [1]\n\n")
        for code, lines in self._both_kinds(_head(PAIR, rows), after):
            self.assertEqual(code, 1, lines)

    def test_a_listed_test_is_a_def(self) -> None:
        one = f"    def test_one(self):\n        {LISTED}\n\n"
        code, lines = _verdict(
            {A: PAIR}, {A: _head(_without(PAIR, one), "    test_one = None\n\n")}, _changed(f"py:{MA}.OneTest.test_one")
        )
        self.assertEqual(code, 1, lines)

    def test_a_new_modules_class_holds_no_statement_that_takes_a_test_away(self) -> None:
        new = "import unittest\n\n\nclass TwoTest(unittest.TestCase):\n    def test_x(self):\n        self.fail()\n"
        listed = _changed(f"py:{MA}.OneTest.test_one", f"py:{MB}.TwoTest.test_x")
        after = PAIR.replace(LISTED, "self.assertTrue(2)")
        self.assertEqual(_verdict({A: PAIR}, {A: after, B: new}, listed)[0], 0)
        got = _verdict({A: PAIR}, {A: after, B: new + "\n    del test_x\n"}, listed)
        self.assertEqual(got, (1, [f"renamecheck: {MB}: TwoTest.statement 2 differs"]))

    def test_an_unchanged_class_level_statement_stays(self) -> None:
        body = "    import json\n    type Row = int\n    ROWS = [1]\n\n"
        for code, lines in self._both_kinds(_head(PAIR, body), _head(PAIR, body)):
            self.assertEqual(code, 0, lines)


class GoneClassTest(unittest.TestCase):
    """A class whose every test is removed goes whole: its set-up and its helpers with it."""

    GONE = (
        "\n\nclass GoneTest(unittest.TestCase):\n    import json\n    n = 1\n\n"
        "    def setUp(self):\n        self.x = start()\n\n"
        "    def spare(self):\n        return 1\n\n    def test_g(self):\n        self.assertTrue(self.x)\n"
    )
    START = "def start():\n    return 1\n\n\nclass OneTest"

    def test_a_class_is_removed_with_its_set_up(self) -> None:
        before = PAIR.replace("class OneTest", self.START) + self.GONE
        code, lines = _verdict({A: before}, {A: before.replace(self.GONE, "")}, _removed(f"py:{MA}.GoneTest.test_g"))
        self.assertEqual(code, 0, lines)
        for name in ("setUp", "spare", "n"):
            self.assertIn(f"renamecheck: removed with py:{MA}.GoneTest.test_g: {MA}.GoneTest.{name}", lines)

    def test_a_class_another_uses_is_not_removed_whole(self) -> None:
        """A kept test that still names the class would fail, or find another binding of the name."""
        before = PAIR.replace("class OneTest", self.START).replace(UNLISTED, "GoneTest.spare(self)") + self.GONE
        code, lines = _verdict({A: before}, {A: before.replace(self.GONE, "")}, _removed(f"py:{MA}.GoneTest.test_g"))
        self.assertEqual(code, 1, lines)
        self.assertIn(f"renamecheck: {MA}: GoneTest.spare differs", lines)
        weak = f"import unittest\n\nfrom {MS} import GoneTest\n"
        support = "class GoneTest:\n    def spare(self):\n        pass\n"
        before = before.replace("import unittest\n", weak)
        code, lines = _verdict(
            {A: before, S: support},
            {A: before.replace(self.GONE, ""), S: support},
            _removed(f"py:{MA}.GoneTest.test_g"),
        )
        self.assertEqual(code, 1, lines)

    def test_a_class_keeps_its_set_up_while_a_test_of_it_stays(self) -> None:
        gone = self.GONE + "\n    def test_h(self):\n        self.assertTrue(self.x)\n"
        before = PAIR.replace("class OneTest", self.START) + gone
        code, lines = _verdict({A: before}, {A: before.replace(gone, "")}, _removed(f"py:{MA}.GoneTest.test_g"))
        self.assertNotEqual(code, 0, lines)

    # what stands above OneTest and only the class that goes uses, with that class
    GOES = "class GoneTest(unittest.TestCase):\n    def setUp(self):\n        self.n = made()\n\n"
    TEST = "    def test_g(self):\n        self.assertTrue(self.n)\n"
    MADE = "def made():\n    return 1\n\n\n"
    WITH = {
        "a helper its set-up calls": (MADE, GOES + TEST, ("made",)),
        "a helper's helper": (
            MADE.replace("1", "raw()") + "def raw():\n    return 1\n\n\n",
            GOES + TEST,
            ("made", "raw"),
        ),
        "a base without tests": (
            "class Base(unittest.TestCase):\n    def setUp(self):\n        self.n = 1\n\n\n",
            "class GoneTest(Base):\n" + TEST,
            ("Base", "Base.setUp"),
        ),
        "a base and its helper": (
            MADE + GOES.replace("GoneTest", "Base") + "\n",
            "class GoneTest(Base):\n" + TEST,
            ("Base", "Base.setUp", "made"),
        ),
        "a mixin": (
            "class Mix:\n    n = 1\n\n    def ok(self):\n        return self.n\n\n\n",
            "class GoneTest(Mix, unittest.TestCase):\n" + TEST.replace("self.n", "self.ok()"),
            ("Mix", "Mix.n", "Mix.ok"),
        ),
        "a decorator's value": (
            "LATER = False\n\n\n",
            "@unittest.skipIf(LATER, 'later')\nclass GoneTest(unittest.TestCase):\n    n = 1\n\n" + TEST,
            ("LATER",),
        ),
    }

    def _going(self, above: str, gone: str, unlisted: str = UNLISTED) -> tuple[int, list[str]]:
        """The verdict on the removal of a class with what stands above it, where an unlisted test stays."""
        before = PAIR.replace("class OneTest", f"{above}class OneTest").replace(UNLISTED, unlisted) + f"\n\n{gone}"
        after = PAIR.replace(UNLISTED, unlisted)
        return _verdict({A: before}, {A: after}, _removed(f"py:{MA}.GoneTest.test_g"))

    def test_a_class_goes_with_all_that_only_it_uses(self) -> None:
        for what, (above, gone, names) in self.WITH.items():
            with self.subTest(what):
                code, lines = self._going(above, gone)
                self.assertEqual(code, 0, lines)
                for name in names:
                    self.assertIn(f"renamecheck: removed with py:{MA}.GoneTest.test_g: {MA}.{name}", lines)

    def test_what_a_kept_test_uses_does_not_go_with_the_class(self) -> None:
        """The kept test would fail as it runs, or pass without the thing: `if "made" in dir(): …`."""
        for what, (above, gone, names) in self.WITH.items():
            with self.subTest(what):
                code, lines = self._going(above, gone, f"self.assertTrue({names[0]})")
                self.assertEqual(code, 1, lines)
        heir = "class OtherTest(Base):\n    def test_o(self):\n        self.assertTrue(self.n)\n"
        above, gone, _ = self.WITH["a base and its helper"]
        before = f"{PAIR.replace('class OneTest', above + 'class OneTest')}\n\n{gone}\n\n{heir}"
        after = f"{PAIR}\n\n{heir.replace('Base', 'unittest.TestCase')}"
        code, lines = _verdict({A: before}, {A: after}, _removed(f"py:{MA}.GoneTest.test_g"))
        self.assertNotEqual(code, 0, lines)

    def test_a_helper_nothing_uses_goes_with_any_map(self) -> None:
        """A class that went earlier left it behind, and no test changes as it goes."""
        one = "    def test_one(self):\n        self.assertTrue(1)\n\n"
        for above, names in (
            (self.MADE, ("made",)),
            (self.MADE.replace("1", "raw()") + "def raw():\n    return 1\n\n\n", ("made", "raw")),
            ("class Box:\n    n = 1\n\n    def get(self):\n        return Box()\n\n\n", ("Box", "Box.n", "Box.get")),
        ):
            before = PAIR.replace("class OneTest", f"{above}class OneTest")
            for after, rmap in (
                (PAIR.replace(LISTED, "self.assertTrue(2)"), _changed(f"py:{MA}.OneTest.test_one")),
                (_without(PAIR, one), _removed(f"py:{MA}.OneTest.test_one")),
            ):
                with self.subTest(above=above, after=after):
                    code, lines = _verdict({A: before}, {A: after}, rmap)
                    self.assertEqual(code, 0, lines)
                    for name in names:
                        self.assertIn(f"renamecheck: {MA}: {name} removed; nothing uses it", lines)
                    used = before.replace(UNLISTED, f"self.assertTrue({names[-1].partition('.')[0]})")
                    code, lines = _verdict({A: used}, {A: after.replace(UNLISTED, "self.assertTrue(1)")}, rmap)
                    self.assertEqual(code, 1, lines)

    def test_a_set_up_unittest_ran_for_listed_tests_is_reached_by_them_not_unused(self) -> None:
        """unittest runs a class's setUp for each of its tests by its name alone: where the setUp goes and only listed
        tests ran it, they reach it, though nothing names it."""
        set_up = "    def setUp(self):\n        self.n = 1\n\n"
        test = "    def test_one(self):\n        self.assertEqual(self.n, 1)\n"
        before = f"import unittest\n\n\nclass OneTest(unittest.TestCase):\n{set_up}{test}"
        row = f"class Row(unittest.TestCase):\n{set_up}\n"
        after = f"import unittest\n\n\n{row}class OneTest(Row):\n{test}"
        code, lines = _verdict({A: before}, {A: after}, _changed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual(code, 0, lines)
        self.assertIn(f"renamecheck: {MA}: OneTest.setUp removed; only listed tests reach it", lines)
        self.assertNotIn(f"renamecheck: {MA}: OneTest.setUp removed; nothing uses it", lines)


def _set_up_gone(
    set_up: str,
    *,
    two: str = "self.assertEqual(1, 1)",
    above: str = "",
    below: str = "",
    base: str = "unittest.TestCase",
    head: str = "import unittest\n\n\n",
) -> tuple[int, list[str]]:
    """The verdict on a removal of OneTest.test_one that takes OneTest's set-up away, where test_two stays unlisted;
    above and below stand around the class at both sides."""
    one = "    def test_one(self):\n        self.assertTrue(self.x)\n\n"
    cls = f"class OneTest({base}):\n{set_up}{one}    def test_two(self):\n        {two}\n"
    before = f"{head}{above}{cls}{below}"
    after = before.replace(set_up, "").replace(one, "")
    return _verdict({A: before}, {A: after}, _removed(f"py:{MA}.OneTest.test_one"))


SET_X = "    def setUp(self):\n        self.x = 1\n\n"


class SetUpRemovalTest(unittest.TestCase):
    """A set-up taken from a class that stays, with a test of it left unlisted, goes where the proof shows that nothing
    that test reads changes: what runs in its place is unittest's own empty set-up, or the base's that it called first;
    it binds only values that are made with no effect on its first parameter, or runs another class's set-up that does
    so; and nothing the class, its bases, its heirs, or what they reach reads any name it bound."""

    def _refused(self, got: tuple[int, list[str]], label: str, why: str) -> None:
        code, lines = got
        self.assertEqual(code, 2, lines)
        self.assertTrue(any(f"{MA}: {label} is harness" in line and why in line for line in lines), lines)

    def test_an_async_set_up_binding_what_only_the_removed_test_read_goes(self) -> None:
        before = (
            "import unittest\n\n\nclass OneTest(unittest.IsolatedAsyncioTestCase):\n"
            "    async def asyncSetUp(self):\n        self.x = 3\n\n"
            "    async def test_one(self):\n        self.assertTrue(self.x)\n\n"
            "    async def test_two(self):\n        self.assertEqual(1, 1)\n"
        )
        after = (
            "import unittest\n\n\nclass OneTest(unittest.IsolatedAsyncioTestCase):\n"
            "    async def test_two(self):\n        self.assertEqual(1, 1)\n"
        )
        code, lines = _verdict({A: before}, {A: after}, _removed(f"py:{MA}.OneTest.test_one"))
        self.assertEqual(code, 0, lines)
        self.assertIn(f"renamecheck: {MA}: OneTest.asyncSetUp removed; no unlisted test reads what it set", lines)

    def test_a_set_up_running_a_removed_classs_set_up_goes_with_that_class(self) -> None:
        gone = (
            "class GoneTest(unittest.TestCase):\n    def setUp(self):\n        self.x = 1\n\n"
            "    def test_g(self):\n        self.assertTrue(self.x)\n\n\n"
        )
        keep = "class KeepTest(unittest.TestCase):\n    def test_k(self):\n        self.assertEqual(1, 1)\n"
        calls = keep.replace("    def test_k", "    def setUp(self):\n        GoneTest.setUp(self)\n\n    def test_k")
        before = f"import unittest\n\n\n{gone}{calls}"
        code, lines = _verdict({A: before}, {A: f"import unittest\n\n\n{keep}"}, _removed(f"py:{MA}.GoneTest.test_g"))
        self.assertEqual(code, 0, lines)
        self.assertIn(f"renamecheck: {MA}: KeepTest.setUp removed; no unlisted test reads what it set", lines)

    def test_an_empty_set_up_goes(self) -> None:
        for set_up in ("    def setUp(self):\n        pass\n\n", "    async def asyncSetUp(self):\n        pass\n\n"):
            with self.subTest(set_up):
                code, lines = _set_up_gone(set_up, two="self.assertTrue(1)")
                self.assertEqual(code, 0, lines)

    def test_a_set_up_calling_the_bases_first_goes(self) -> None:
        base = "class Base(unittest.TestCase):\n    def setUp(self):\n        self.n = 1\n\n\n"
        set_up = "    def setUp(self):\n        super().setUp()\n        self.x = 2\n\n"
        code, lines = _set_up_gone(set_up, two="self.assertEqual(self.n, 1)", above=base, base="Base")
        self.assertEqual(code, 0, lines)

    def test_a_set_up_whose_base_has_one_it_does_not_call_is_refused(self) -> None:
        base = "class Base(unittest.TestCase):\n    def setUp(self):\n        self.n = 1\n\n\n"
        self._refused(
            _set_up_gone(SET_X, above=base, base="Base"), "OneTest.setUp", f"{MA}.Base.setUp runs in its place"
        )

    def test_a_set_up_that_patches_is_refused(self) -> None:
        head = "import os\nimport unittest\nfrom unittest import mock\n\n\n"
        set_up = (
            "    def setUp(self):\n        self.x = 1\n        patcher = mock.patch.object(os, 'sep', '|')\n"
            "        patcher.start()\n        self.addCleanup(patcher.stop)\n\n"
        )
        self._refused(_set_up_gone(set_up, head=head), "OneTest.setUp", "mock.patch.object")

    def test_a_set_up_that_writes_a_file_is_refused(self) -> None:
        head = "import pathlib\nimport unittest\n\n\n"
        set_up = "    def setUp(self):\n        self.x = 1\n        pathlib.Path('f').write_text('x')\n\n"
        self._refused(_set_up_gone(set_up, head=head), "OneTest.setUp", "write_text")

    def test_a_set_up_binding_a_value_a_call_makes_is_refused(self) -> None:
        head = "import tempfile\nimport unittest\n\n\n"
        set_up = "    def setUp(self):\n        self.x = tempfile.mkdtemp()\n\n"
        self._refused(_set_up_gone(set_up, head=head), "OneTest.setUp", "tempfile.mkdtemp()")

    def test_a_set_up_adding_a_cleanup_is_refused(self) -> None:
        set_up = "    def setUp(self):\n        self.x = 1\n        self.addCleanup(list)\n\n"
        self._refused(_set_up_gone(set_up), "OneTest.setUp", "addCleanup")

    def test_a_set_up_binding_what_an_unlisted_test_reads_is_refused(self) -> None:
        got = _set_up_gone(SET_X, two="self.assertTrue(self.x)")
        self._refused(got, "OneTest.setUp", f"{MA}.OneTest.test_two reads x")

    def test_a_set_up_binding_what_a_subclass_test_reads_is_refused(self) -> None:
        sub = "\n\nclass SubTest(OneTest):\n    def test_s(self):\n        self.assertTrue(self.x)\n"
        self._refused(_set_up_gone(SET_X, below=sub), "OneTest.setUp", f"{MA}.SubTest.test_s reads x")

    def test_a_set_up_another_modules_test_runs_by_hand_and_reads_is_refused(self) -> None:
        other = (
            "import unittest\n\nfrom gate.zz.tests import test_a\n\n\nclass OtherTest(unittest.TestCase):\n"
            "    def test_o(self):\n        t = test_a.OneTest('test_two')\n        t.setUp()\n"
            "        self.assertEqual(t.x, 1)\n"
        )
        one = "    def test_one(self):\n        self.assertTrue(self.x)\n\n"
        cls = f"class OneTest(unittest.TestCase):\n{SET_X}{one}    def test_two(self):\n        self.assertTrue(1)\n"
        before = {A: f"import unittest\n\n\n{cls}", B: other}
        after = {A: before[A].replace(SET_X, "").replace(one, ""), B: other}
        got = _verdict(before, after, _removed(f"py:{MA}.OneTest.test_one"))
        self._refused(got, "OneTest.setUp", f"{MB}.OtherTest.test_o reads x")

    def test_a_set_up_binding_where_a_class_of_the_family_runs_code_as_it_binds_is_refused(self) -> None:
        """A property without a setter fails as the set-up binds its name, and __setattr__ runs as anything binds (a
        metaclass the testreach rule refuses before)."""
        prop = "class Base(unittest.TestCase):\n    @property\n    def x(self):\n        return 2\n\n\n"
        self._refused(_set_up_gone(SET_X, above=prop, base="Base"), "OneTest.setUp", f"{MA}.Base.x is bound")
        hook = "class Base(unittest.TestCase):\n    def __setattr__(self, name, value):\n        pass\n\n\n"
        self._refused(_set_up_gone(SET_X, above=hook, base="Base"), "OneTest.setUp", f"{MA}.Base.__setattr__ is bound")

    def test_a_set_up_class_binding_what_a_class_method_reads_is_refused(self) -> None:
        kept = "    @classmethod\n    def value(cls):\n        return cls.x\n\n"
        set_up = f"    @classmethod\n    def setUpClass(cls):\n        cls.x = 1\n\n{kept}"
        two = "self.assertEqual(self.value(), 1)"
        one = "    def test_one(self):\n        self.assertTrue(self.x)\n\n"
        cls = f"class OneTest(unittest.TestCase):\n{set_up}{one}    def test_two(self):\n        {two}\n"
        before = f"import unittest\n\n\n{cls}"
        after = (
            f"import unittest\n\n\nclass OneTest(unittest.TestCase):\n{kept}    def test_two(self):\n        {two}\n"
        )
        got = _verdict({A: before}, {A: after}, _removed(f"py:{MA}.OneTest.test_one"))
        self._refused(got, "OneTest.setUpClass", f"{MA}.OneTest.value reads x")

    def test_a_set_up_binding_what_an_unlisted_test_looks_up_by_name_is_refused(self) -> None:
        """The testreach rule lets a constant name through getattr and hasattr, so the proof reads the strings."""
        for two, why in (
            ("self.assertEqual(getattr(self, 'x', 2), 2)", f"{MA}.OneTest.test_two names x in a string"),
            ("self.assertFalse(hasattr(self, 'x'))", f"{MA}.OneTest.test_two names x in a string"),
            ("self.assertNotIn('y', vars(self))", f"{MA}.OneTest.test_two looks a name up"),
            ("self.assertNotIn('y', self.__dict__)", f"{MA}.OneTest.test_two looks a name up"),
        ):
            with self.subTest(two):
                self._refused(_set_up_gone(SET_X, two=two), "OneTest.setUp", why)

    def test_a_set_up_binding_a_name_unittest_reads_is_refused(self) -> None:
        set_up = "    def setUp(self):\n        self.maxDiff = None\n\n"
        self._refused(_set_up_gone(set_up), "OneTest.setUp", "maxDiff")


class NamedByTextTest(unittest.TestCase):
    """A text names a member of a test where a function that looks members up is given it, or a field of a format does,
    and nowhere else; the reach rule refuses a look-up by text in any other form."""

    TEXT = (
        "import unittest\n\n"
        "from gate.zz import prod\n\n\ndef check(case, text):\n    case.assertTrue(text)\n\n\n"
        "class OneTest(unittest.TestCase):\n    def got(self):\n        return prod.one()\n\n"
        "    def test_one(self):\n        self.assertEqual(self.got(), 1)\n\n"
        "    def test_two(self):\n        self.assertTrue(check)\n        USE\n"
    )
    PROD = {"gate/zz/prod.py": "got = 1\n\n\ndef one():\n    return 1\n\n\ndef run(*words):\n    return words\n"}

    def _used(self, use: str) -> bool:
        """Whether a weaker got is refused, where an unlisted test of its class runs use."""
        before = self.TEXT.replace("USE", use)
        after = before.replace("return prod.one()", "return 1")
        code, lines = _verdict({A: before, **self.PROD}, {A: after, **self.PROD}, _changed(f"py:{MA}.OneTest.test_one"))
        self.assertNotEqual(code, 2, lines)
        return code == 1

    def test_a_function_that_looks_members_up_by_text_uses_the_one_it_is_given(self) -> None:
        for use in (
            "getattr(self, 'got')()",
            "hasattr(self, 'got')",
            "'{0.got}'.format(self)",
            "'{case.got!r:>{width}}'.format(case=self, width=9)",
            "'{0:{1.got}}'.format('a', self)",
        ):
            with self.subTest(use):
                self.assertTrue(self._used(use))
                self.assertFalse(self._used(use.replace("got", "countTestCases")))

    def test_one_given_no_single_text_may_use_any_member(self) -> None:
        for use in (
            "getattr(self, 'go' + 't')()",
            "getattr(*[self, 'got'])()",
            "getattr(self, *['got'])()",
        ):
            with self.subTest(use):
                self.assertTrue(self._used(use))

    def test_a_text_that_nothing_looks_up_is_no_use(self) -> None:
        for use in (
            "self.assertEqual({'got': 1}['got'], 1)",
            "self.assertEqual('got', 'g' + 'ot')",
            "self.assertIn('got', ['got', 'lost'])",
            "self.assertEqual(prod.run('git', 'got')[1], 'got')",
            "check(self, 'got')",
            "check(self, text='got')",
            "self.assertTrue('{\"got\": 1}')",
            "self.assertEqual('func f() { got }'.count('got'), 1)",
            "self.assertEqual('func f() { s.got() }'.count('got'), 1)",
            "self.assertEqual('{got}'.format(got=1), '1')",
            "self.assertEqual(getattr(prod, 'got'), 1)",
            "self.addCleanup(setattr, prod, 'got', 1)",
        ):
            with self.subTest(use):
                self.assertFalse(self._used(use))
