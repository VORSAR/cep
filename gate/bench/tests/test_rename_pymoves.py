"""The Python proof's moves (gate/bench/rename_pymoves.py, through renamecheck.compare_group): the copy into a support
module, the re-point of its borrowers, and the test move between test modules, on in-memory module sets."""

import json
import re
import unittest

from gate.bench import rename_map, renamecheck

A = "gate/zz/tests/test_a.py"
B = "gate/zz/tests/test_b.py"
S = "gate/zz/tests/support_a.py"
MA, MB, MS = "gate.zz.tests.test_a", "gate.zz.tests.test_b", "gate.zz.tests.support_a"

HELPER = "def helper(case, x):\n    case.assertEqual(x, 1)\n    case.assertTrue(x)\n"
WEAK_HELPER = "def helper(case, x):\n    case.assertEqual(x, 1)\n"
A_TEXT = (
    '"""Tests of a."""\n\nimport unittest\n\nLIMIT = 3\n\n\n' + HELPER + "\n\n"
    "class ATest(unittest.TestCase):\n    def test_a(self):\n        helper(self, 1)\n"
)
A_WITHOUT_HELPER = (
    '"""Tests of a."""\n\nimport unittest\n\nLIMIT = 3\n\n\n'
    "class ATest(unittest.TestCase):\n    def test_a(self):\n        self.assertTrue(LIMIT)\n"
)
A_NOT_USING = A_WITHOUT_HELPER.replace("class ATest", HELPER + "\n\nclass ATest")
S_TEXT = '"""Helpers of the a tests."""\n\n\n' + HELPER
B_FROM_A = (
    "import unittest\n\nfrom gate.zz.tests.test_a import helper\n\n\n"
    "class BTest(unittest.TestCase):\n    def test_b(self):\n        helper(self, 1)\n"
)
B_FROM_S = B_FROM_A.replace("gate.zz.tests.test_a", "gate.zz.tests.support_a")


def _moves(*entries: dict[str, object]) -> rename_map.RenameMap:
    data = {"schema": 2, "commit": "test: a move", "moves": list(entries)}
    return rename_map.load_map("test", json.dumps(data).encode())


def _copy(*names: str, to: str = MS) -> dict[str, object]:
    return {"from": MA, "to": to, "decls": [], "copies": [{"from": f"{MA}:{n}", "to": f"{to}:{n}"} for n in names]}


def _repoint(*names: str, frm: str = MA) -> dict[str, object]:
    return {"from": frm, "to": MS, "decls": list(names), "qualifiers": {}, "copies": []}


def _verdict(before: dict[str, str], after: dict[str, str], rmap: rename_map.RenameMap) -> tuple[int, list[str]]:
    changed = frozenset(p for p in before.keys() | after.keys() if before.get(p) != after.get(p))
    verdict = renamecheck.compare_group(before, after, rmap, changed)
    return renamecheck.verdict_lines(verdict)


def _ground(*findings: tuple[str, str]) -> tuple[int, list[str]]:
    """The verdict on a commit a side of which breaks the reach rule: the rule's finding on each (side, finding)."""
    lines = [f"{side}: {finding}; the proof relies on the testreach rule" for side, finding in findings]
    return 2, [f"renamecheck: {line}" for line in (*lines, "refused")]


def _lookup(call: str) -> str:
    return f"{call} finds a module or its names at run time; import what is read"


def _whole_module(name: str) -> str:
    return f"{name} is set-up for the whole module; put it in the test's class"


def _bound_twice(entry: int, where: str, side: str, times: int = 2) -> str:
    return (
        f"renamecheck: moves[{entry}]: {where} is bound {times} times {side} the move; the proof compares a name "
        "its module binds once"
    )


def _read_twice(where: str, reader: str, side: str, times: int = 2) -> str:
    return (
        f"renamecheck: moves[0]: {where}, which {reader} reads, is bound {times} times {side} the move; the proof "
        "compares a name its module binds once"
    )


STATEMENT = "this statement runs as the module loads; move it into a test or a class's setUp"
AS_VALUE = f"test_a is the test module {MA} used as a value; read its names as test_a.<attribute>"


class CopyTest(unittest.TestCase):
    """The copy (the design note's §3.3): a support module gains copies of a test module's names, nothing else moves."""

    def test_copy_into_a_support_module_is_equal(self) -> None:
        code, lines = _verdict({A: A_TEXT}, {A: A_TEXT, S: S_TEXT}, _moves(_copy("helper")))
        self.assertEqual((code, lines[-1]), (0, "renamecheck: 2 modules, 5 statements equal; move: 1 objects"))

    def test_copy_weakened_on_the_way_is_unequal(self) -> None:
        weak = S_TEXT.replace(HELPER, WEAK_HELPER)
        code, lines = _verdict({A: A_TEXT}, {A: A_TEXT, S: weak}, _moves(_copy("helper")))
        self.assertEqual(
            (code, lines),
            (1, [f"renamecheck: moves[0]: {MS}:helper is not a copy of {MA}:helper: statement 2"]),
        )

    def test_copy_referring_to_a_name_that_stays_is_refused(self) -> None:
        before = {A: A_TEXT.replace("case.assertTrue(x)", "case.assertTrue(x < LIMIT)")}
        after = {**before, S: S_TEXT}
        code, lines = _verdict(before, after, _moves(_copy("helper")))
        self.assertEqual(code, 2)
        self.assertEqual(
            lines[0],
            f"renamecheck: moves[0]: {MA}:helper refers to {MA}:LIMIT, which does not move; add it to decls or copies",
        )

    def test_copy_onto_an_existing_name_is_refused(self) -> None:
        code, lines = _verdict({A: A_TEXT, S: S_TEXT}, {A: A_TEXT, S: S_TEXT + "\n\nX = 1\n"}, _moves(_copy("helper")))
        self.assertEqual(code, 2)
        self.assertEqual(lines[0], f"renamecheck: moves[0]: {MS}:helper exists before the copy; a copy adds a name")

    def test_copy_onto_another_name_is_refused(self) -> None:
        entry = {"from": MA, "to": MS, "decls": [], "copies": [{"from": f"{MA}:helper", "to": f"{MS}:check"}]}
        after = {A: A_TEXT, S: S_TEXT.replace("def helper", "def check")}
        code, lines = _verdict({A: A_TEXT}, after, _moves(entry))
        self.assertEqual(code, 2)
        self.assertEqual(
            lines[0], f"renamecheck: moves[0]: copies[0]: {MA}:helper copies onto {MS}:check; rename it in place first"
        )

    def test_support_module_importing_a_test_module_is_refused(self) -> None:
        after = {A: A_TEXT, S: S_TEXT.replace('"""\n\n\n', f'"""\n\nfrom {MA} import LIMIT\n\n\n')}
        code, lines = _verdict({A: A_TEXT}, after, _moves(_copy("helper")))
        self.assertEqual(code, 2)
        self.assertEqual(lines[0], f"renamecheck: moves[0]: {MS} imports the test module {MA}")


HELPER_OS = "def helper(case, x):\n    case.assertEqual(x, os.sep)\n"
A_OS = '"""Tests of a."""\n\nimport os\nimport unittest\n\n\n' + HELPER_OS
S_EXISTING = '"""Helpers of the a tests."""\n\nX = 1\n'


class ExtendedSupportTest(unittest.TestCase):
    """A copy into a support module that exists before: it may also gain the imports only the copied objects use."""

    def test_copy_into_an_existing_support_module_with_its_import_is_equal(self) -> None:
        after = S_EXISTING.replace('"""\n\n', '"""\n\nimport os\n\n') + "\n\n" + HELPER_OS
        code, lines = _verdict({A: A_OS, S: S_EXISTING}, {A: A_OS, S: after}, _moves(_copy("helper")))
        self.assertEqual(code, 0, lines)

    def test_copy_import_another_statement_of_the_support_module_uses_is_unequal(self) -> None:
        after = S_EXISTING.replace('"""\n\nX = 1', '"""\n\nimport os\n\nX = os.sep') + "\n\n" + HELPER_OS
        code, lines = _verdict({A: A_OS, S: S_EXISTING}, {A: A_OS, S: after}, _moves(_copy("helper")))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MS}: statement 1 differs"]))

    def test_copy_import_colliding_with_a_name_of_the_support_module_is_refused(self) -> None:
        before = S_EXISTING.replace("X = 1", "os = None")
        after = before.replace('"""\n\nos = None', '"""\n\nimport os\n\nos = None') + "\n\n" + HELPER_OS
        code, lines = _verdict({A: A_OS, S: before}, {A: A_OS, S: after}, _moves(_copy("helper")))
        self.assertEqual((code, lines[0]), (2, _read_twice(f"{MS}:os", "helper", "after")))


class RepointTest(unittest.TestCase):
    """The re-point (the design note's §3.3 and §3.1's re-point row): the borrowers import the support module's copy and
    the test module's definition is deleted."""

    def test_repoint_with_the_definition_deleted_is_equal(self) -> None:
        before = {A: A_NOT_USING, S: S_TEXT, B: B_FROM_A}
        after = {A: A_WITHOUT_HELPER, S: S_TEXT, B: B_FROM_S}
        code, lines = _verdict(before, after, _moves(_repoint("helper")))
        self.assertEqual((code, lines[-1].endswith("; move: 1 objects")), (0, True), lines)

    def test_repoint_with_the_source_module_still_using_the_helper_is_equal(self) -> None:
        a_after = A_TEXT.replace(HELPER + "\n\n", "").replace(
            "import unittest\n", f"import unittest\n\nfrom {MS} import helper\n"
        )
        code, _ = _verdict(
            {A: A_TEXT, S: S_TEXT, B: B_FROM_A}, {A: a_after, S: S_TEXT, B: B_FROM_S}, _moves(_repoint("helper"))
        )
        self.assertEqual(code, 0)

    def test_repoint_leaving_the_definition_in_place_is_unequal(self) -> None:
        before = {A: A_NOT_USING, S: S_TEXT, B: B_FROM_A}
        code, lines = _verdict(before, {**before, B: B_FROM_S}, _moves(_repoint("helper")))
        self.assertEqual((code, lines), (1, [f"renamecheck: moves[0]: a re-point leaves {MA}:helper in place"]))

    def test_deleted_definition_still_imported_from_the_test_module_is_refused(self) -> None:
        before = {A: A_NOT_USING, S: S_TEXT, B: B_FROM_A}
        code, lines = _verdict(before, {**before, A: A_WITHOUT_HELPER}, _moves(_repoint("helper")))
        self.assertEqual((code, lines), _ground(("after", f"{B}:3: {MA} binds no helper the check can see")))

    def test_repoint_of_a_helper_changed_since_its_copy_is_named(self) -> None:
        weak = S_TEXT.replace(HELPER, WEAK_HELPER)
        before = {A: A_NOT_USING, S: weak, B: B_FROM_A}
        code, lines = _verdict(before, {A: A_WITHOUT_HELPER, S: weak, B: B_FROM_S}, _moves(_repoint("helper")))
        self.assertEqual(
            (code, lines), (1, [f"renamecheck: moves[0]: {MS}:helper is not a copy of {MA}:helper: statement 2"])
        )

    def test_repoint_equal_to_its_copy_passes(self) -> None:
        before = {A: A_NOT_USING, S: S_TEXT, B: B_FROM_A}
        code, _ = _verdict(before, {A: A_WITHOUT_HELPER, S: S_TEXT, B: B_FROM_S}, _moves(_repoint("helper")))
        self.assertEqual(code, 0)

    def test_repoint_splitting_a_borrowers_import_is_equal(self) -> None:
        b_before = B_FROM_A.replace("import helper\n", "import LIMIT, helper\n") + "\n\nX = LIMIT\n"
        b_after = b_before.replace("import LIMIT, helper\n", f"import LIMIT\nfrom {MS} import helper\n")
        before = {A: A_NOT_USING, S: S_TEXT, B: b_before}
        code, lines = _verdict(before, {A: A_WITHOUT_HELPER, S: S_TEXT, B: b_after}, _moves(_repoint("helper")))
        self.assertEqual(code, 0, lines)

    def test_repoint_adding_an_import_of_another_name_is_unequal(self) -> None:
        s_text = S_TEXT + "\n\nEXTRA = 1\n"
        b_after = B_FROM_S.replace("import helper\n", "import EXTRA, helper\n")
        before = {A: A_NOT_USING, S: s_text, B: B_FROM_A}
        code, lines = _verdict(before, {A: A_WITHOUT_HELPER, S: s_text, B: b_after}, _moves(_repoint("helper")))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MB}: statement 2 differs"]))

    def test_repoint_adding_an_unrelated_import_is_unequal(self) -> None:
        b_after = B_FROM_S.replace("import unittest\n", "import os\nimport unittest\n")
        before = {A: A_NOT_USING, S: S_TEXT, B: B_FROM_A}
        code, lines = _verdict(before, {A: A_WITHOUT_HELPER, S: S_TEXT, B: b_after}, _moves(_repoint("helper")))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MB}: statement 1 differs"]))

    def test_repoint_import_label_counts_after_the_module_docstring(self) -> None:
        s_text = S_TEXT + "\n\nEXTRA = 1\n"
        b_before = '"""Tests of b."""\n\n' + B_FROM_A
        b_after = '"""Tests of b."""\n\n' + B_FROM_S.replace("import helper\n", "import EXTRA, helper\n")
        before = {A: A_NOT_USING, S: s_text, B: b_before}
        code, lines = _verdict(before, {A: A_WITHOUT_HELPER, S: s_text, B: b_after}, _moves(_repoint("helper")))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MB}: statement 2 differs"]))

    def _repointing_two(self, *imports: str, tail: str = "") -> tuple[int, list[str]]:
        """The verdict on a borrower of test_a's helper and test_a2's other that imports both from the support module by
        the statements imports, with tail after its class."""
        a2 = "gate/zz/tests/test_a2.py"
        a2_before = "def other(case):\n    case.assertTrue(case)\n"
        s_text = S_TEXT + "\n\n" + a2_before
        reads = B_FROM_A.replace("helper(self, 1)", "helper(self, 1)\n        check(self)") + tail
        own = f"from {MA} import helper\n"
        b_before = reads.replace(own, own + "from gate.zz.tests.test_a2 import other as check\n")
        b_after = reads.replace(own, "".join(f"{statement}\n" for statement in imports))
        before = {A: A_NOT_USING, a2: a2_before + "\n\nY = 1\n", S: s_text, B: b_before}
        after = {A: A_WITHOUT_HELPER, a2: "Y = 1\n", S: s_text, B: b_after}
        return _verdict(before, after, _moves(_repoint("helper"), _repoint("other", frm="gate.zz.tests.test_a2")))

    def test_repoint_whose_as_name_gets_its_own_statement_is_equal(self) -> None:
        """ruff writes `import x as y` as a statement of its own, so the imports of one support module are a set of
        (module, name, the name bound), in whatever statements."""
        for imports in (
            (f"from {MS} import helper", f"from {MS} import other as check"),
            (f"from {MS} import other as check", f"from {MS} import helper"),
            (f"from {MS} import helper, other as check",),
        ):
            with self.subTest(imports):
                code, lines = self._repointing_two(*imports)
                self.assertEqual(code, 0, lines)

    def test_an_import_bound_twice_is_unequal(self) -> None:
        """The set holds one of two bindings of a name, and what the module reads is the other."""
        for imports in (
            (f"from {MS} import helper", f"from {MS} import helper", f"from {MS} import other as check"),
            (f"from {MS} import helper as check", f"from {MS} import helper, other as check"),
        ):
            with self.subTest(imports):
                code, lines = self._repointing_two(*imports)
                self.assertEqual(code, 1, lines)
                self.assertIn(f"renamecheck: {MB}: statement 2 differs", lines)

    B_ROWS = (
        "import unittest\n\nfrom gate.zz.tests import test_a as rows\n\n\n"
        "class BTest(unittest.TestCase):\n    def test_b(self):\n        rows.helper(self, 1)\n"
    )

    def test_module_form_import_switched_with_the_same_alias_is_equal(self) -> None:
        b_after = self.B_ROWS.replace("import test_a as rows", "import support_a as rows")
        before = {A: A_NOT_USING, S: S_TEXT, B: self.B_ROWS}
        code, lines = _verdict(before, {A: A_WITHOUT_HELPER, S: S_TEXT, B: b_after}, _moves(_repoint("helper")))
        self.assertEqual(code, 0, lines)

    def test_module_form_import_switched_while_it_reads_an_unmoved_name_is_refused(self) -> None:
        b_before = self.B_ROWS.replace("rows.helper(self, 1)", "rows.helper(self, rows.LIMIT)")
        b_after = b_before.replace("import test_a as rows", "import support_a as rows")
        before = {A: A_NOT_USING, S: S_TEXT, B: b_before}
        code, lines = _verdict(before, {A: A_WITHOUT_HELPER, S: S_TEXT, B: b_after}, _moves(_repoint("helper")))
        self.assertEqual((code, lines), _ground(("after", f"{B}:8: {MS} binds no LIMIT the check can see")))

    def test_one_import_serving_two_repoints_is_equal(self) -> None:
        a2 = "gate/zz/tests/test_a2.py"
        a2_before = "def other(case):\n    case.assertTrue(case)\n"
        s_text = S_TEXT + "\n\n" + a2_before
        b_before = B_FROM_A.replace("import helper\n", "import helper\nfrom gate.zz.tests.test_a2 import other\n")
        b_after = B_FROM_A.replace(f"from {MA} import helper\n", f"from {MS} import helper, other\n")
        before = {A: A_NOT_USING, a2: a2_before + "\n\nY = 1\n", S: s_text, B: b_before}
        after = {A: A_WITHOUT_HELPER, a2: "Y = 1\n", S: s_text, B: b_after}
        code, lines = _verdict(
            before, after, _moves(_repoint("helper"), _repoint("other", frm="gate.zz.tests.test_a2"))
        )
        self.assertEqual(code, 0, lines)


S_ROOT = S_TEXT + '\n\nROOT = "/r"\nPATH = ROOT + "/x"\n'
A_ROOT = (
    f'"""Tests of a."""\n\nimport unittest\n\nfrom {MS} import ROOT\n\nPATH = ROOT + "/x"\n\n\n'
    "class ATest(unittest.TestCase):\n    def test_a(self):\n        self.assertTrue(PATH)\n"
)
A_ROOT_AFTER = (
    f'"""Tests of a."""\n\nimport unittest\n\nfrom {MS} import PATH\n\n\n'
    "class ATest(unittest.TestCase):\n    def test_a(self):\n        self.assertTrue(PATH)\n"
)


class RepointSourceImportTest(unittest.TestCase):
    """The re-point's source module may drop a name it imports when every read of it at the before side is inside the
    objects that leave and nothing reads it after; every other drop differs. A read of it from another module is the
    reach rule's to refuse: the source no longer binds what is read from it. A string that spells the name is data."""

    def test_repoint_dropping_the_support_import_only_the_leaving_object_read_is_equal(self) -> None:
        code, lines = _verdict({A: A_ROOT, S: S_ROOT}, {A: A_ROOT_AFTER, S: S_ROOT}, _moves(_repoint("PATH")))
        self.assertEqual(code, 0, lines)

    def test_repoint_dropping_one_name_of_a_support_import_only_the_leaving_object_read_is_equal(self) -> None:
        before = A_ROOT.replace("import ROOT\n", "import ROOT, helper\n").replace(
            "self.assertTrue(PATH)", "helper(self, 1)\n        self.assertTrue(PATH)"
        )
        after = A_ROOT_AFTER.replace("import PATH\n", "import PATH, helper\n").replace(
            "self.assertTrue(PATH)", "helper(self, 1)\n        self.assertTrue(PATH)"
        )
        code, lines = _verdict({A: before, S: S_ROOT}, {A: after, S: S_ROOT}, _moves(_repoint("PATH")))
        self.assertEqual(code, 0, lines)

    def test_repoint_dropping_a_support_import_a_staying_test_reads_is_unequal(self) -> None:
        before = A_ROOT.replace("self.assertTrue(PATH)", "self.assertTrue(PATH)\n        self.assertTrue(ROOT)")
        after = A_ROOT_AFTER.replace("self.assertTrue(PATH)", "self.assertTrue(PATH)\n        self.assertTrue(ROOT)")
        code, lines = _verdict({A: before, S: S_ROOT}, {A: after, S: S_ROOT}, _moves(_repoint("PATH")))
        # the staying reader's own reference changes too (bound by the import before, by nothing after)
        self.assertEqual(code, 1, lines)
        self.assertIn(f"renamecheck: {MA}: statement 2 differs", lines)

    def test_repoint_dropping_a_support_import_a_staying_constant_reads_is_unequal(self) -> None:
        before = A_ROOT.replace('PATH = ROOT + "/x"\n', 'PATH = ROOT + "/x"\nHOME = ROOT\n')
        after = A_ROOT_AFTER.replace("\n\nclass ATest", "\nHOME = ROOT\n\n\nclass ATest")
        code, lines = _verdict({A: before, S: S_ROOT}, {A: after, S: S_ROOT}, _moves(_repoint("PATH")))
        # the staying reader's own reference changes too (bound by the import before, by nothing after)
        self.assertEqual(code, 1, lines)
        self.assertIn(f"renamecheck: {MA}: statement 2 differs", lines)

    def test_repoint_dropping_a_support_import_nothing_read_is_unequal(self) -> None:
        before = A_ROOT.replace("import ROOT\n", "import ROOT, helper\n")
        code, lines = _verdict({A: before, S: S_ROOT}, {A: A_ROOT_AFTER, S: S_ROOT}, _moves(_repoint("PATH")))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MA}: statement 2 differs"]))

    def test_repoint_dropping_a_support_import_a_staying_test_looks_up_by_name_is_refused(self) -> None:
        lookup = (
            'root = getattr(sys.modules[__name__], "ROOT", None)\n        if root is not None:\n'
            "            self.assertTrue(root)\n        self.assertTrue(PATH)"
        )

        def looking(text: str) -> str:
            return text.replace("import unittest\n", "import sys\nimport unittest\n").replace(
                "self.assertTrue(PATH)", lookup
            )

        before, after = looking(A_ROOT), looking(A_ROOT_AFTER)
        code, lines = _verdict({A: before, S: S_ROOT}, {A: after, S: S_ROOT}, _moves(_repoint("PATH")))
        own = "__name__ is the module's own name; a moved test would read another"
        want = _ground(
            *(
                (side, f"{A}:{line}: {finding}")
                for side, line in (("before", 13), ("after", 11))
                for finding in (own, _lookup("sys.modules"))
            )
        )
        self.assertEqual((code, sorted(lines)), (want[0], sorted(want[1])))

    B_ROOT = (
        f"import unittest\n\nfrom {MA} import ROOT\n\n\n"
        "class BTest(unittest.TestCase):\n    def test_b(self):\n        self.assertTrue(ROOT)\n"
    )

    def test_repoint_dropping_a_support_import_another_module_imports_from_the_source_is_refused(self) -> None:
        before = {A: A_ROOT, S: S_ROOT, B: self.B_ROOT}
        got = _verdict(before, {**before, A: A_ROOT_AFTER}, _moves(_repoint("PATH")))
        self.assertEqual(got, _ground(("after", f"{B}:3: {MA} binds no ROOT the check can see")))

    def test_repoint_dropping_a_support_import_another_module_reads_through_the_source_is_refused(self) -> None:
        b = self.B_ROOT.replace(f"from {MA} import ROOT", "from gate.zz.tests import test_a as a").replace(
            "assertTrue(ROOT)", "assertTrue(a.ROOT)"
        )
        before = {A: A_ROOT, S: S_ROOT, B: b}
        got = _verdict(before, {**before, A: A_ROOT_AFTER}, _moves(_repoint("PATH")))
        self.assertEqual(got, _ground(("after", f"{B}:8: {MA} binds no ROOT the check can see")))

    S_SEP = '"""Helpers of the a tests."""\n\nimport os\n\nPATH = os.sep + "/x"\n'
    A_SEP = A_ROOT.replace(f"from {MS} import ROOT", "import os").replace("ROOT +", "os.sep +")

    def test_repoint_dropping_a_standard_import_only_the_leaving_object_read_is_equal(self) -> None:
        code, lines = _verdict(
            {A: self.A_SEP, S: self.S_SEP}, {A: A_ROOT_AFTER, S: self.S_SEP}, _moves(_repoint("PATH"))
        )
        self.assertEqual(code, 0, lines)

    def test_repoint_dropping_a_standard_import_another_module_imports_from_the_source_is_refused(self) -> None:
        b = self.B_ROOT.replace("import ROOT", "import os").replace("assertTrue(ROOT)", "assertTrue(os.sep)")
        before = {A: self.A_SEP, S: self.S_SEP, B: b}
        got = _verdict(before, {**before, A: A_ROOT_AFTER}, _moves(_repoint("PATH")))
        self.assertEqual(got, _ground(("after", f"{B}:3: {MA} binds no os the check can see")))


def _b_reading(body: str, head: str = "from gate.zz.tests import test_a\n") -> str:
    """Another test module, unchanged by the commit, whose one test is body."""
    return (
        f"import importlib\nimport unittest\nfrom unittest import mock\n\n{head}\n\n"
        f"class BTest(unittest.TestCase):\n    def test_b(self):\n        {body}\n"
    )


class ReadByNameTest(unittest.TestCase):
    """What another module of the tree, unchanged by the commit, reads of the source module without importing the name:
    the reach rule refuses each way of it, on both sides, so no verdict rests on what a string may spell."""

    def _dropping_root(self, b: str, support: str = S_ROOT) -> tuple[int, list[str]]:
        """The verdict on the re-point of PATH after which the source no longer imports ROOT, beside module b."""
        before = {A: A_ROOT, S: support, B: b}
        return _verdict(before, {**before, A: A_ROOT_AFTER}, _moves(_repoint("PATH")))

    def _refused(self, cases: dict[str, tuple[str, int, str]]) -> None:
        """Each case's module b breaks the rule at its line, at both sides."""
        for name, (b, line, finding) in cases.items():
            with self.subTest(name):
                found = f"{B}:{line}: {finding}"
                self.assertEqual(self._dropping_root(b), _ground(("before", found), ("after", found)))

    def test_dropping_an_import_another_module_patches_or_looks_up_by_name_is_refused(self) -> None:
        patch, find = _lookup("unittest.mock.patch"), _lookup("importlib.import_module")
        self._refused(
            {
                "patch.object": (
                    _b_reading('with mock.patch.object(test_a, "ROOT", "/q"):\n            pass'),
                    10,
                    AS_VALUE,
                ),
                "patch": (_b_reading(f'with mock.patch("{MA}.ROOT", "/q"):\n            pass', head=""), 9, patch),
                "getattr": (_b_reading('self.assertTrue(getattr(test_a, "ROOT"))'), 10, AS_VALUE),
                "getattr with a default": (
                    _b_reading(
                        'root = getattr(test_a, "ROOT", None)\n        if root is not None:\n'
                        '            self.assertEqual(root, "/r")'
                    ),
                    10,
                    AS_VALUE,
                ),
                "import_module": (
                    _b_reading(f'self.assertTrue(importlib.import_module("{MA}").ROOT)', head=""),
                    9,
                    find,
                ),
            }
        )

    def test_dropping_an_import_another_module_reads_through_a_spelled_module_is_refused(self) -> None:
        patch, find = _lookup("unittest.mock.patch"), _lookup("importlib.import_module")
        relative = 'importlib.import_module(".test_a", "gate.zz.tests")'
        self._refused(
            {
                "a relative import_module": (_b_reading(f"self.assertTrue({relative}.ROOT)", head=""), 9, find),
                "a module looked up by a constant": (
                    _b_reading('self.assertTrue(getattr(importlib.import_module(A), "ROOT"))', head=f'A = "{MA}"\n'),
                    10,
                    find,
                ),
                "a patch target built on a constant": (
                    _b_reading('with mock.patch(f"{A}.ROOT", "/q"):\n            pass', head=f'A = "{MA}"\n'),
                    10,
                    patch,
                ),
                "patch.multiple": (
                    _b_reading(f'with mock.patch.multiple("{MA}", ROOT="/q"):\n            pass', head=""),
                    9,
                    _lookup("unittest.mock.patch.multiple"),
                ),
                "another name of the module": (
                    _b_reading("for m in (test_a,):\n            self.assertTrue(m.ROOT)"),
                    10,
                    AS_VALUE,
                ),
                "a name below it": (
                    _b_reading(f'with mock.patch("{MA}.ROOT.x", "/q"):\n            pass', head=""),
                    9,
                    patch,
                ),
                "a standard module of the source's": (
                    _b_reading(f'with mock.patch("{MA}.unittest.main", "/q"):\n            pass', head=""),
                    9,
                    patch,
                ),
            }
        )

    def test_dropping_an_import_patched_through_a_third_modules_alias_is_refused(self) -> None:
        c = "gate/zz/tests/test_c.py"
        b = _b_reading('with mock.patch("gate.zz.tests.test_c.a.ROOT", "/q"):\n            pass', head="")
        before = {A: A_ROOT, S: S_ROOT, B: b, c: "import gate.zz.tests.test_a as a\n\nA = a\n"}
        got = _verdict(before, {**before, A: A_ROOT_AFTER}, _moves(_repoint("PATH")))
        found = (
            f"{B}:9: {_lookup('unittest.mock.patch')}",
            f"{c}:3: a is the test module {MA} used as a value; read its names as a.<attribute>",
        )
        self.assertEqual(got, _ground(*((side, line) for side in ("before", "after") for line in found)))

    def test_dropping_an_import_a_helper_handed_the_module_reads_by_name_is_refused(self) -> None:
        support = S_ROOT + '\n\ndef root_of(module):\n    return getattr(module, "ROOT", None)\n'
        b = _b_reading("self.assertTrue(support_a.root_of(test_a))", "from gate.zz.tests import support_a, test_a\n")
        found = f"{B}:10: {AS_VALUE}"
        self.assertEqual(self._dropping_root(b, support=support), _ground(("before", found), ("after", found)))

    def test_dropping_an_import_the_source_looks_up_in_its_own_namespace_is_refused(self) -> None:
        before, after = (
            text.replace("self.assertTrue(PATH)", 'self.assertTrue(globals()["ROOT"] if PATH else 0)')
            for text in (A_ROOT, A_ROOT_AFTER)
        )
        got = _verdict({A: before, S: S_ROOT}, {A: after, S: S_ROOT}, _moves(_repoint("PATH")))
        found = _lookup("globals")
        self.assertEqual(got, _ground(("before", f"{A}:12: {found}"), ("after", f"{A}:10: {found}")))

    def test_dropping_an_import_a_string_spells_is_equal(self) -> None:
        """A string is data: the calls that could turn one into a name are refused."""
        for string in ("ROOT", f"{MA}.ROOT", "test_a.ROOT", f"{MA}:ROOT"):
            with self.subTest(string):
                before, after = (
                    text.replace("self.assertTrue(PATH)", f'self.assertTrue(PATH, "{string}")')
                    for text in (A_ROOT, A_ROOT_AFTER)
                )
                code, lines = _verdict({A: before, S: S_ROOT}, {A: after, S: S_ROOT}, _moves(_repoint("PATH")))
                self.assertEqual(code, 0, lines)
                code, lines = self._dropping_root(_b_reading(f'self.assertTrue(test_a.ATest, {{"{string}": 1}})'))
                self.assertEqual(code, 0, lines)

    def test_dropping_an_import_a_message_only_mentions_is_equal(self) -> None:
        for string in ("the ROOT path", "ROOT-lint", "run ROOT.", "/x/ROOT", "a ROOT/b", "ROOT.json is missing"):
            with self.subTest(string):
                before, after = (
                    text.replace("self.assertTrue(PATH)", f'self.assertTrue(PATH, "{string}")')
                    for text in (A_ROOT, A_ROOT_AFTER)
                )
                code, lines = _verdict({A: before, S: S_ROOT}, {A: after, S: S_ROOT}, _moves(_repoint("PATH")))
                self.assertEqual(code, 0, lines)
                code, lines = self._dropping_root(_b_reading(f'self.assertTrue(test_a.ATest, "{string}")'))
                self.assertEqual(code, 0, lines)

    def test_dropping_an_import_a_module_that_never_holds_the_source_spells_is_equal(self) -> None:
        for body in ('self.assertTrue("ROOT")', "self.assertTrue(self.ROOT)", 'self.assertTrue("gate.zz.other.ROOT")'):
            with self.subTest(body):
                code, lines = self._dropping_root(_b_reading(body, head=""))
                self.assertEqual(code, 0, lines)

    def test_repoint_dropping_an_import_that_binds_a_harness_name_is_refused(self) -> None:
        for name in ("setUpModule", "__getattr__"):
            with self.subTest(name):
                a, s = (
                    text.replace("import os\n", f"import os as {name}\n").replace("os.sep", "3")
                    for text in (RepointSourceImportTest.A_SEP, RepointSourceImportTest.S_SEP)
                )
                got = _verdict({A: a, S: s}, {A: A_ROOT_AFTER, S: s}, _moves(_repoint("PATH")))
                bound = _whole_module(name)
                found = (("before", f"{S}:3: {bound}"), ("before", f"{A}:5: {bound}"), ("after", f"{S}:3: {bound}"))
                self.assertEqual(got, _ground(*found))

    def test_a_moved_name_read_through_an_alias_is_refused_and_names_the_reader(self) -> None:
        a_before = A_ROOT.replace("assertTrue(PATH)", "assertTrue(3)")
        a_after = A_ROOT_AFTER.replace(f"from {MS} import PATH\n\n\n", "\n").replace(
            "assertTrue(PATH)", "assertTrue(3)"
        )
        for head, read, line in (
            (f"import {MA} as t\n", "t.PATH", 10),
            ("from gate.zz.tests import test_a as t\n", "t.PATH", 10),
            (f"from {MA} import PATH as p\n", "p", 5),
        ):
            with self.subTest(head):
                before = {A: a_before, S: S_ROOT, B: _b_reading(f"self.assertTrue({read})", head=head)}
                got = _verdict(before, {**before, A: a_after}, _moves(_repoint("PATH")))
                self.assertEqual(got, _ground(("after", f"{B}:{line}: {MA} binds no PATH the check can see")))

    def test_moving_a_name_another_module_still_reads_through_the_source_is_refused(self) -> None:
        a_before = A_ROOT.replace("assertTrue(PATH)", "assertTrue(3)")
        a_after = A_ROOT_AFTER.replace(f"from {MS} import PATH\n\n\n", "\n").replace(
            "assertTrue(PATH)", "assertTrue(3)"
        )
        before = {A: a_before, S: S_ROOT, B: _b_reading("self.assertTrue(test_a.PATH)")}
        got = _verdict(before, {**before, A: a_after}, _moves(_repoint("PATH")))
        self.assertEqual(got, _ground(("after", f"{B}:10: {MA} binds no PATH the check can see")))
        patch = f"{B}:10: {_lookup('unittest.mock.patch')}"
        before = {**before, B: _b_reading(f'with mock.patch("{MA}.PATH", "/q"):\n            pass')}
        got = _verdict(before, {**before, A: a_after}, _moves(_repoint("PATH")))
        self.assertEqual(got, _ground(("before", patch), ("after", patch)))
        before = {A: a_before, S: S_ROOT, B: _b_reading('self.assertTrue(test_a.ATest, "the PATH")')}
        code, lines = _verdict(before, {**before, A: a_after}, _moves(_repoint("PATH")))
        self.assertEqual(code, 0, lines)
        # the source that imports the moved name back still answers for it
        for b in (
            _b_reading("self.assertTrue(test_a.PATH)"),
            _b_reading("self.assertTrue(p)", f"from {MA} import PATH as p\n"),
        ):
            before = {A: A_ROOT, S: S_ROOT, B: b}
            code, lines = _verdict(before, {**before, A: A_ROOT_AFTER}, _moves(_repoint("PATH")))
            self.assertEqual(code, 0, lines)


MOVED = (
    "class MovedTest(unittest.TestCase):\n    def test_m(self):\n        self.assertEqual(1, 1)\n"
    "        self.assertTrue(1)\n"
)
STAYS = "class StaysTest(unittest.TestCase):\n    def test_s(self):\n        self.assertTrue(2)\n"
B_ONLY = "class BTest(unittest.TestCase):\n    def test_b(self):\n        self.assertTrue(3)\n"
HEAD = "import unittest\n\n\n"
T_A_BEFORE = HEAD + MOVED + "\n\n" + STAYS
T_A_AFTER = HEAD + STAYS
T_B_BEFORE = HEAD + B_ONLY
T_B_AFTER = HEAD + B_ONLY + "\n\n" + MOVED


def _test_move(*names: str, to: str = MB) -> dict[str, object]:
    return {"from": MA, "to": to, "decls": list(names), "qualifiers": {}, "copies": []}


class TestMoveTest(unittest.TestCase):
    """The test move (the design note's §3.3a): named classes and helpers move from one test module to another."""

    def test_test_move_of_a_whole_class_is_equal(self) -> None:
        code, lines = _verdict(
            {A: T_A_BEFORE, B: T_B_BEFORE}, {A: T_A_AFTER, B: T_B_AFTER}, _moves(_test_move("MovedTest"))
        )
        self.assertEqual(code, 0, lines)

    def test_test_move_adding_the_import_its_moved_class_reads_is_equal(self) -> None:
        uses = MOVED.replace("self.assertTrue(1)", "self.assertTrue(os.sep)")
        before = {A: "import os\n" + HEAD + uses + "\n\n" + STAYS, B: T_B_BEFORE}
        after = {A: HEAD + STAYS, B: "import os\n" + HEAD + B_ONLY + "\n\n" + uses}
        code, lines = _verdict(before, after, _moves(_test_move("MovedTest")))
        self.assertEqual(code, 0, lines)

    def test_test_move_moving_one_name_of_a_from_import_is_equal(self) -> None:
        uses = MOVED.replace("self.assertTrue(1)", "self.assertTrue(sep)")
        stays = STAYS.replace("self.assertTrue(2)", "self.assertTrue(path)")
        reads = B_ONLY.replace("self.assertTrue(3)", "self.assertTrue(path)")
        before = {
            A: "from os import path, sep\n" + HEAD + uses + "\n\n" + stays,
            B: "from os import path\n" + HEAD + reads,
        }
        after = {
            A: "from os import path\n" + HEAD + stays,
            B: "from os import path, sep\n" + HEAD + reads + "\n\n" + uses,
        }
        code, lines = _verdict(before, after, _moves(_test_move("MovedTest")))
        self.assertEqual(code, 0, lines)

    def test_test_move_dropping_an_import_a_kept_test_reads_is_unequal(self) -> None:
        uses = MOVED.replace("self.assertTrue(1)", "self.assertTrue(os.sep)")
        stays = STAYS.replace("self.assertTrue(2)", "self.assertTrue(os.sep)")
        before = {A: "import os\n" + HEAD + uses + "\n\n" + stays, B: T_B_BEFORE}
        after = {A: HEAD + stays, B: "import os\n" + HEAD + B_ONLY + "\n\n" + uses}
        code, lines = _verdict(before, after, _moves(_test_move("MovedTest")))
        self.assertEqual(code, 1, lines)

    def test_test_move_adding_an_import_nothing_moved_reads_is_unequal(self) -> None:
        after = {A: T_A_AFTER, B: "import os\n" + T_B_AFTER}
        code, lines = _verdict({A: T_A_BEFORE, B: T_B_BEFORE}, after, _moves(_test_move("MovedTest")))
        self.assertEqual((code, lines), (1, [f"renamecheck: {MB}: statement 1 differs"]))

    def test_test_move_adding_an_import_an_unmoved_test_reads_too_is_unequal(self) -> None:
        uses = MOVED.replace("self.assertTrue(1)", "self.assertTrue(os.sep)")
        before = {A: "import os\n" + HEAD + uses + "\n\n" + STAYS, B: T_B_BEFORE}
        reads = B_ONLY.replace("self.assertTrue(3)", "self.assertTrue(os.sep)")
        after = {A: HEAD + STAYS, B: "import os\n" + HEAD + reads + "\n\n" + uses}
        code, lines = _verdict(before, after, _moves(_test_move("MovedTest")))
        self.assertEqual(code, 1, lines)

    def test_test_move_weakening_a_class_is_named(self) -> None:
        weak = T_B_AFTER.replace("        self.assertTrue(1)\n", "")
        code, lines = _verdict({A: T_A_BEFORE, B: T_B_BEFORE}, {A: T_A_AFTER, B: weak}, _moves(_test_move("MovedTest")))
        self.assertEqual(
            (code, lines), (1, [f"renamecheck: moves[0]: {MB}:MovedTest is not a copy of {MA}:MovedTest: test_m"])
        )

    def test_a_moved_class_that_reads_a_module_name_it_binds_takes_that_name_along(self) -> None:
        """`want = staticmethod(want)` reads the module's want: in the other module, another function."""
        want, other = "def want():\n    return 1\n", "def want():\n    return 2\n"
        moved = MOVED.replace("    def test_m", "    want = staticmethod(want)\n\n    def test_m")
        a, b = f"{HEAD}{want}\n\n", f"{HEAD}{other}\n\n{B_ONLY}"
        before = {A: f"{a}{moved}\n\n{STAYS}", B: b}
        code, lines = _verdict(before, {A: a + STAYS, B: f"{b}\n\n{moved}"}, _moves(_test_move("MovedTest")))
        self.assertEqual(code, 2, lines)
        refers = f"{MA}:MovedTest refers to {MA}:want, which does not move; add it to decls or copies"
        self.assertEqual(lines[0], f"renamecheck: moves[0]: {refers}")
        borrowed = a.replace(want, f"from {MS} import want\n")
        before = {A: f"{borrowed}{moved}\n\n{STAYS}", B: b, S: want}
        after = {A: borrowed + STAYS, B: f"{b}\n\n{moved}", S: want}
        code, lines = _verdict(before, after, _moves(_test_move("MovedTest")))
        self.assertEqual(
            (code, lines[0]),
            (1, f"renamecheck: moves[0]: {MB}:MovedTest is not a copy of {MA}:MovedTest: statement 1"),
        )

    def test_a_name_a_moved_class_reads_and_binds_is_bound_once_by_its_module(self) -> None:
        moved = MOVED.replace("    def test_m", "    ROWS = [*ROWS, 2]\n\n    def test_m")
        a = f"{HEAD}from {MS} import ROWS\n\nROWS = ROWS[1:]\n\n\n"
        support = "ROWS = [1, 2]\n"
        after = {A: a + STAYS, B: f"from {MS} import ROWS\n{T_B_BEFORE}\n\n{moved}", S: support}
        code, lines = _verdict(
            {A: f"{a}{moved}\n\n{STAYS}", B: T_B_BEFORE, S: support}, after, _moves(_test_move("MovedTest"))
        )
        self.assertEqual((code, lines[0]), (2, _read_twice(f"{MA}:ROWS", "MovedTest", "before")))

    def test_test_move_leaving_the_class_in_place_is_named(self) -> None:
        code, lines = _verdict(
            {A: T_A_BEFORE, B: T_B_BEFORE}, {A: T_A_BEFORE, B: T_B_AFTER}, _moves(_test_move("MovedTest"))
        )
        self.assertEqual(
            (code, lines), (1, [f"renamecheck: moves[0]: {MA}:MovedTest is still declared after the move"])
        )

    def test_test_move_onto_an_existing_name_is_refused(self) -> None:
        b_before = HEAD + B_ONLY + "\n\nMovedTest = None\n"
        code, lines = _verdict(
            {A: T_A_BEFORE, B: b_before}, {A: T_A_AFTER, B: T_B_AFTER}, _moves(_test_move("MovedTest"))
        )
        self.assertEqual(code, 2)
        self.assertEqual(lines[0], f"renamecheck: moves[0]: decls[0]: MovedTest is already declared in {MB}")

    def _moving_a_reader(self, support: str, statement: str, read: str) -> tuple[tuple[int, list[str]], ...]:
        """The verdicts on a move of a class that reads an import by read: one that brings the import along to the
        destination while the source keeps it, and one that takes it out of the source, where the destination has it."""
        uses = MOVED.replace("self.assertTrue(1)", f"self.assertTrue({read})")
        stays = STAYS.replace("self.assertTrue(2)", f"self.assertTrue({read})")
        has = B_ONLY.replace("self.assertTrue(3)", f"self.assertTrue({read})")
        arriving = (
            {A: f"{statement}\n{HEAD}{uses}\n\n{stays}", B: T_B_BEFORE, S: support},
            {A: f"{statement}\n{HEAD}{stays}", B: f"{statement}\n{HEAD}{B_ONLY}\n\n{uses}", S: support},
        )
        departing = (
            {A: f"{statement}\n{HEAD}{uses}\n\n{STAYS}", B: f"{statement}\n{HEAD}{has}", S: support},
            {A: HEAD + STAYS, B: f"{statement}\n{HEAD}{has}\n\n{uses}", S: support},
        )
        return tuple(_verdict(*sides, _moves(_test_move("MovedTest"))) for sides in (arriving, departing))

    S_CLASSES = (
        "import dataclasses\nimport datetime\nimport unittest\n\n\n"
        "class ExtraTest(unittest.TestCase):\n    def test_extra(self):\n        self.assertTrue(True)\n\n\n"
        "class Base(unittest.TestCase):\n    def check(self):\n        self.assertTrue(True)\n\n\n"
        "class Row(Base):\n    LIMIT = 1\n\n\n"
        "class Inherits(ExtraTest):\n    pass\n\n\n"
        "@dataclasses.dataclass(frozen=True)\nclass Case:\n    name: str\n    test: str = 'x'\n    test_id: str\n\n\n"
        "NOW = datetime.datetime(2026, 1, 1)\nCASE = Case('a')\nKIND = ExtraTest\n"
    ).replace("    test: str = 'x'\n    test_id: str\n", "    test_id: str = ''\n    test: str = 'x'\n")

    def test_dropping_an_import_named_in_a_message_is_equal(self) -> None:
        """A kept test's message, dictionary key and path part spell the import's name as data."""
        uses = MOVED.replace("self.assertTrue(1)", "self.assertTrue(docsync)")
        stays = STAYS.replace(
            "self.assertTrue(2)", 'self.assertTrue({"docsync": "gate/docsync/a"}, "run docsync-lint")'
        )
        before = {A: f"from os import path as docsync\n{HEAD}{uses}\n\n{stays}", B: T_B_BEFORE}
        after = {A: HEAD + stays, B: f"from os import path as docsync\n{HEAD}{B_ONLY}\n\n{uses}"}
        code, lines = _verdict(before, after, _moves(_test_move("MovedTest")))
        self.assertEqual(code, 0, lines)

    def test_sample_data_naming_the_moved_class_is_equal(self) -> None:
        """Another test's data may spell the module and the class a commit moves: a map of this proof does."""
        c = "gate/zz/tests/test_c.py"
        data = f'{HEAD}MAP = {{"from": "{MA}", "to": "{MB}", "decls": ["MovedTest"], "py": "{MA}.MovedTest.test_m"}}\n'
        before, after = {A: T_A_BEFORE, B: T_B_BEFORE, c: data}, {A: T_A_AFTER, B: T_B_AFTER, c: data}
        code, lines = _verdict(before, after, _moves(_test_move("MovedTest")))
        self.assertEqual(code, 0, lines)

    def test_an_import_of_a_class_with_tests_that_arrives_or_departs_is_unequal(self) -> None:
        for name in ("ExtraTest", "Inherits", "KIND"):
            with self.subTest(name):
                arriving, departing = self._moving_a_reader(self.S_CLASSES, f"from {MS} import {name}", name)
                self.assertEqual(arriving, (1, [f"renamecheck: {MB}: statement 1 differs"]))
                self.assertEqual(departing, (1, [f"renamecheck: {MA}: statement 1 differs"]))

    def test_an_import_that_brings_no_test_arrives_and_departs_freely(self) -> None:
        """A base with no test, a class inheriting from it, a dataclass with a field named as a test, and instances."""
        for name in ("Base", "Row", "Case", "NOW", "CASE"):
            with self.subTest(name):
                for code, lines in self._moving_a_reader(self.S_CLASSES, f"from {MS} import {name}", name):
                    self.assertEqual(code, 0, lines)

    def test_a_new_module_that_imports_a_class_with_tests_is_unequal(self) -> None:
        for name, code in (("ExtraTest", 1), ("Base", 0)):
            with self.subTest(name):
                uses = MOVED.replace("self.assertTrue(1)", f"self.assertTrue({name})")
                stays = STAYS.replace("self.assertTrue(2)", f"self.assertTrue({name})")
                statement = f"from {MS} import {name}\n"
                before = {A: f"{statement}{HEAD}{uses}\n\n{stays}", S: self.S_CLASSES}
                after = {A: f"{statement}{HEAD}{stays}", B: f"{statement}{HEAD}{uses}", S: self.S_CLASSES}
                got = _verdict(before, after, _moves(_test_move("MovedTest")))
                self.assertEqual(got[0], code, got[1])
                if code:
                    self.assertEqual(got[1], [f"renamecheck: {MB}: import ExtraTest may bring tests"])

    def _moving_beside(self, body: str) -> tuple[int, list[str]]:
        """The verdict on a move that brings `import os as proc` to test_b, beside a test of its own with that body."""
        statement = "import os as proc\n"
        uses = MOVED.replace("self.assertTrue(1)", "self.assertTrue(proc.sep)")
        b = f"{HEAD}class BTest(unittest.TestCase):\n    def test_b(self):\n        {body}\n"
        before = {A: f"{statement}{HEAD}{uses}\n\n{STAYS}", B: b}
        return _verdict(before, {A: HEAD + STAYS, B: f"{statement}{b}\n\n{uses}"}, _moves(_test_move("MovedTest")))

    def test_an_arriving_import_beside_a_functions_own_name_is_equal(self) -> None:
        """A name a function binds, in any form, is its own, and its reads of it are no reads of the import."""
        for form, body in (
            ("an assignment", "proc = 1\n        self.assertTrue(proc)"),
            ("an unpacking", "proc, _ = 1, 2\n        self.assertTrue(proc)"),
            ("a walrus", "self.assertTrue((proc := 1) + proc)"),
            ("for", "for proc in (1,):\n            self.assertTrue(proc)"),
            ("with", "with open('x') as proc:\n            proc.read()"),
            ("except", "try:\n            pass\n        except OSError as proc:\n            print(proc)"),
            ("a comprehension", "self.assertTrue([proc for proc in (1,)])"),
            ("a local import", "import sys as proc\n        self.assertTrue(proc.argv)"),
            ("a local from-import", "from os import path as proc\n        self.assertTrue(proc.sep)"),
            ("a match", "match 1:\n            case proc:\n                self.assertTrue(proc)"),
            ("a lambda's parameter", "self.assertTrue((lambda proc: proc)(1))"),
            ("a nested function's parameter", "def f(proc):\n            return proc\n\n        self.assertTrue(f(1))"),
            ("a closure", "proc = 1\n\n        def f():\n            return proc\n\n        self.assertTrue(f())"),
            ("a nested def", "def proc():\n            return 1\n\n        self.assertTrue(proc())"),
            (
                "a class body's own",
                "class K:\n            proc = 1\n            x = proc\n\n        self.assertTrue(K.x)",
            ),
        ):
            with self.subTest(form):
                code, lines = self._moving_beside(body)
                self.assertEqual(code, 0, lines)

    def test_an_arriving_import_another_function_reads_is_unequal(self) -> None:
        for form, body in (
            ("the module's name", "self.assertTrue(proc)"),
            ("in a nested function", "def f():\n            return proc\n\n        self.assertTrue(f())"),
            (
                "beside another function's own",
                "def f():\n            proc = 1\n            return proc\n\n        f(proc)",
            ),
            ("a default beside a parameter", "def f(x=proc, proc=1):\n            return x\n\n        f()"),
            ("a comprehension's source", "self.assertTrue([proc for proc in proc])"),
            (
                "before the enclosing scope binds it",
                "def f():\n            return proc\n\n        f()\n        proc = 1",
            ),
            ("before the function binds it", "print(proc)\n        proc = 1"),
            ("a class body before it binds it", "class K:\n            x = proc\n            proc = 1"),
            (
                "a class body that may not bind it",
                "class K:\n            if self:\n                proc = 1\n            x = proc",
            ),
            (
                "a method beside its class's own",
                "class K:\n            proc = 1\n\n            def f(self):\n                return proc",
            ),
        ):
            with self.subTest(form):
                code, lines = self._moving_beside(body)
                self.assertEqual((code, lines[-1]), (1, f"renamecheck: {MB}: statement 1 differs"))

    def test_a_departing_import_beside_a_kept_functions_own_name_is_equal(self) -> None:
        statement = "import os as proc\n"
        uses = MOVED.replace("self.assertTrue(1)", "self.assertTrue(proc.sep)")
        for own, code in (("proc = 1\n        self.assertTrue(proc)", 0), ("self.assertTrue(proc)", 1)):
            with self.subTest(own):
                stays = STAYS.replace("self.assertTrue(2)", own)
                before = {A: f"{statement}{HEAD}{uses}\n\n{stays}", B: T_B_BEFORE}
                after = {A: HEAD + stays, B: f"{statement}{T_B_BEFORE}\n\n{uses}"}
                got = _verdict(before, after, _moves(_test_move("MovedTest")))
                self.assertEqual(got[0], code, got[1])

    def _moving_an_alias_read(
        self, read: str, after: str, b: str, imports: str = "from gate.zz.tests import test_b as tb\n"
    ) -> tuple[int, list[str]]:
        """The verdict on a move of a class that reads a module by an alias: before and after its move, beside b, the
        statements of test_b that stay."""
        uses = MOVED.replace("assertTrue(1)", f"assertTrue({read})")
        before = {A: f"{imports}{HEAD}{uses}\n\n{STAYS}", B: HEAD + b, S: S_ROOT}
        moved = MOVED.replace("assertTrue(1)", f"assertTrue({after})")
        return _verdict(
            before, {A: HEAD + STAYS, B: f"{HEAD}{b}\n\n{moved}", S: S_ROOT}, _moves(_test_move("MovedTest"))
        )

    def test_a_moved_class_reading_its_new_module_by_alias_is_equal(self) -> None:
        b = "LIMIT = 3\n\n\n" + B_ONLY
        code, lines = self._moving_an_alias_read("tb.LIMIT", "LIMIT", b)
        self.assertEqual(code, 0, lines)
        # in a nested scope, and beside an attribute of what it names
        code, lines = self._moving_an_alias_read("[tb.BTest.test_b for _ in 'a']", "[BTest.test_b for _ in 'a']", b)
        self.assertEqual(code, 0, lines)

    def test_a_moved_class_reading_another_modules_name_by_alias_is_unequal(self) -> None:
        b = 'LIMIT = 3\nROOT = "/q"\n\n\n' + B_ONLY
        differs = [f"renamecheck: moves[0]: {MB}:MovedTest is not a copy of {MA}:MovedTest: test_m"]
        support = "from gate.zz.tests import support_a as s\n"
        for read, after, imports in (
            ("s.ROOT", "ROOT", support),  # test_b's own ROOT is another object
            ("tb.LIMIT", "ROOT", "from gate.zz.tests import test_b as tb\n"),
            ("tb.BTest.test_b", "test_b", "from gate.zz.tests import test_b as tb\n"),
        ):
            with self.subTest(read=read, after=after):
                self.assertEqual(self._moving_an_alias_read(read, after, b, imports), (1, differs))

    def test_a_product_modules_name_read_another_way_is_unequal(self) -> None:
        """A product module is patched by its name, so a read through the module is not a read of the object."""
        product = {"gate/zz/work.py": "LIMIT = 3\n"}
        uses = MOVED.replace("assertTrue(1)", "assertTrue(work.LIMIT)")
        before = {A: f"from gate.zz import work\n{HEAD}{uses}\n\n{STAYS}", B: T_B_BEFORE, **product}
        moved = uses.replace("work.LIMIT", "LIMIT")
        after = {A: HEAD + STAYS, B: f"from gate.zz.work import LIMIT\n{T_B_BEFORE}\n\n{moved}", **product}
        code, lines = _verdict(before, after, _moves(_test_move("MovedTest")))
        self.assertEqual(code, 1, lines)
        self.assertIn(f"renamecheck: moves[0]: {MB}:MovedTest is not a copy of {MA}:MovedTest: test_m", lines)

    MAIN = '\n\nif __name__ == "__main__":\n    unittest.main()\n'

    def test_a_test_move_emptying_a_module_with_a_main_block_is_equal(self) -> None:
        for main in (self.MAIN, self.MAIN.replace("unittest.main()", "import unittest\n\n    unittest.main()")):
            with self.subTest(main):
                before = {A: HEAD + MOVED + main, B: T_B_BEFORE}
                code, lines = _verdict(before, {B: T_B_AFTER}, _moves(_test_move("MovedTest")))
                self.assertEqual(code, 0, lines)

    def test_a_test_move_into_a_new_module_with_a_main_block_is_equal(self) -> None:
        after = {A: T_A_AFTER, B: HEAD + MOVED + self.MAIN}
        code, lines = _verdict({A: T_A_BEFORE}, after, _moves(_test_move("MovedTest")))
        self.assertEqual(code, 0, lines)

    def test_a_test_move_with_a_del_of_a_borrowed_name_is_equal(self) -> None:
        """A module may delete a name it borrowed that nothing moved reads; unittest then loads no test under it."""
        statement, gone = f"from {MS} import ExtraTest", "\n\ndel ExtraTest\n"
        before = {A: f"{statement}\n{HEAD}{MOVED}{gone}", S: self.S_CLASSES}
        code, lines = _verdict(
            before, {B: f"{statement}\n{HEAD}{MOVED}{gone}", S: self.S_CLASSES}, _moves(_test_move("MovedTest"))
        )
        self.assertEqual(code, 0, lines)
        # without the del, the new module runs the borrowed class's own tests
        got = _verdict(before, {B: f"{statement}\n{HEAD}{MOVED}", S: self.S_CLASSES}, _moves(_test_move("MovedTest")))
        self.assertEqual(got, (1, [f"renamecheck: {MB}: import ExtraTest may bring tests"]))

    def test_a_del_of_a_name_the_moved_class_reads_is_refused(self) -> None:
        """A test that expects an error passes on the NameError of a name that is gone. A base class is read too: which
        reads come before the del is not followed."""
        expects = MOVED.replace("self.assertTrue(1)", "with self.assertRaises(Exception):\n            json.loads('{')")
        inherits = MOVED.replace("(unittest.TestCase)", "(ExtraTest)")
        for uses, name, statement in (
            (expects, "json", "import json"),
            (inherits, "ExtraTest", f"from {MS} import ExtraTest"),
        ):
            a, gone = f"{statement}\n{HEAD}{uses}\n\n{STAYS}", f"\n\ndel {name}\n"
            a_after, b_after = {A: HEAD + STAYS, S: self.S_CLASSES}, f"{statement}\n{HEAD}{uses}"
            for what, sides in (
                ("a new module", ({A: a}, {B: b_after + gone})),
                (
                    "an existing module",
                    ({A: a, B: T_B_BEFORE}, {B: f"{statement}\n{T_B_AFTER[: -len(MOVED)]}{uses}{gone}"}),
                ),
            ):
                with self.subTest(name=name, what=what):
                    before, after = sides
                    got = _verdict({**before, S: self.S_CLASSES}, {**a_after, **after}, _moves(_test_move("MovedTest")))
                    self.assertEqual(
                        got, (2, [_read_twice(f"{MB}:{name}", "MovedTest", "after"), "renamecheck: refused"])
                    )
            with self.subTest(name=name, what="the old module"):
                before = {A: f"{statement}\n{HEAD}{uses}{gone}", S: self.S_CLASSES}
                got = _verdict(before, {B: b_after, S: self.S_CLASSES}, _moves(_test_move("MovedTest")))
                self.assertEqual(got, (2, [_read_twice(f"{MA}:{name}", "MovedTest", "before"), "renamecheck: refused"]))

    def test_a_name_the_moved_class_reads_bound_again_is_refused(self) -> None:
        """The new module's own second binding of an imported name is what the moved class would read."""
        statement = "from os import sep\n"
        uses = MOVED.replace("self.assertTrue(1)", "self.assertTrue(sep)")
        for again in ("sep = 1\n", "def sep():\n    pass\n", "from os import path as sep\n"):
            with self.subTest(again):
                b = f"{statement}{HEAD}{again}\n\n{B_ONLY}"
                before = {A: f"{statement}{HEAD}{uses}\n\n{STAYS}", B: b}
                after = {A: HEAD + STAYS, B: f"{b}\n\n{uses}"}
                code, lines = _verdict(before, after, _moves(_test_move("MovedTest")))
                self.assertEqual((code, lines[0]), (2, _read_twice(f"{MB}:sep", "MovedTest", "after")))

    def test_a_name_imported_below_the_moved_object_that_reads_it_is_refused(self) -> None:
        """A value made as the module loads reads the builtin until the import binds the name."""
        uses = "LIMIT = len([1, 2])\n\n\n" + MOVED.replace("self.assertTrue(1)", "self.assertEqual(LIMIT, 1)")
        support = {S: "def len(x):\n    return 1\n"}
        statement = f"from {MS} import len\n"
        late = {A: f"{HEAD}{uses}\n\n{STAYS}\n\n{statement}", **support}
        first = {B: f"import unittest\n\n{statement}\n\n{uses}", **support}
        got = _verdict(late, {A: HEAD + STAYS, **first}, _moves(_test_move("LIMIT", "MovedTest")))
        want = f"renamecheck: moves[0]: {MA} imports len below LIMIT, which reads it"
        self.assertEqual(got, (2, [want, "renamecheck: refused"]))

    def test_a_moved_class_that_reads_two_modules_of_a_package_is_equal(self) -> None:
        """Each `import os.<name>` binds os, the one package."""
        statement = "import os\nimport os.path\n"
        uses = MOVED.replace("self.assertTrue(1)", "self.assertTrue(os.path.join(os.sep, 'x'))")
        before = {A: f"{statement}{HEAD}{uses}\n\n{STAYS}", B: T_B_BEFORE}
        after = {A: HEAD + STAYS, B: f"{statement}{HEAD}{B_ONLY}\n\n{uses}"}
        code, lines = _verdict(before, after, _moves(_test_move("MovedTest")))
        self.assertEqual(code, 0, lines)

    def test_a_test_move_whose_class_is_deleted_at_either_side_is_refused(self) -> None:
        """unittest never sees a class its module deletes, so the move would lose its tests, or start to run them."""
        gone = "\n\ndel MovedTest\n"
        for a, b, module, side in (
            (HEAD + MOVED, HEAD + MOVED + gone, MB, "after"),
            (HEAD + MOVED + gone, HEAD + MOVED, MA, "before"),
        ):
            with self.subTest(module):
                got = _verdict({A: a}, {B: b}, _moves(_test_move("MovedTest")))
                self.assertEqual(got, (2, [_bound_twice(0, f"{module}:MovedTest", side), "renamecheck: refused"]))

    def test_a_test_move_with_a_del_of_another_name_is_unequal(self) -> None:
        after = {A: T_A_AFTER, B: HEAD + MOVED + "\n\ndel helper\n"}
        got = _verdict({A: T_A_BEFORE}, after, _moves(_test_move("MovedTest")))
        self.assertEqual(got, (1, [f"renamecheck: {MB}: statement 3 differs"]))

    def test_a_main_block_that_does_more_is_refused(self) -> None:
        main = self.MAIN.replace("unittest.main()", "print(1)\n    unittest.main()")
        got = _verdict({A: T_A_BEFORE}, {A: T_A_AFTER, B: HEAD + MOVED + main}, _moves(_test_move("MovedTest")))
        self.assertEqual(got, _ground(("after", f"{B}:10: {STATEMENT}")))

    def test_test_move_with_a_base_left_behind_is_refused(self) -> None:
        base = "class Base(unittest.TestCase):\n    pass\n\n\n"
        a_before = HEAD + base + MOVED.replace("(unittest.TestCase)", "(Base)") + "\n\n" + STAYS
        b_after = f"from {MA} import Base\n" + T_B_AFTER.replace(
            "class MovedTest(unittest.TestCase)", "class MovedTest(Base)"
        )
        code, lines = _verdict(
            {A: a_before, B: T_B_BEFORE}, {A: HEAD + base + STAYS, B: b_after}, _moves(_test_move("MovedTest"))
        )
        self.assertEqual(code, 2)
        self.assertEqual(
            lines[0],
            f"renamecheck: moves[0]: {MA}:MovedTest refers to {MA}:Base, which does not move; "
            "add it to decls or copies",
        )

    def test_test_move_bringing_setupmodule_is_refused(self) -> None:
        b_after = T_B_AFTER + "\n\ndef setUpModule():\n    pass\n"
        got = _verdict({A: T_A_BEFORE, B: T_B_BEFORE}, {A: T_A_AFTER, B: b_after}, _moves(_test_move("MovedTest")))
        self.assertEqual(got, _ground(("after", f"{B}:15: {_whole_module('setUpModule')}")))

    def test_test_move_changing_the_source_modules_set_up_is_refused(self) -> None:
        a_after = T_A_AFTER + "\n\nunittest.addModuleCleanup(print)\n"
        got = _verdict({A: T_A_BEFORE, B: T_B_BEFORE}, {A: a_after, B: T_B_AFTER}, _moves(_test_move("MovedTest")))
        found = (_whole_module("addModuleCleanup"), STATEMENT)
        self.assertEqual(got, _ground(*(("after", f"{A}:9: {finding}") for finding in found)))

    def test_test_move_bringing_an_import_that_binds_a_harness_name_is_refused(self) -> None:
        for statement, name in (
            ("import os as __getattr__", "__getattr__"),
            ("from os import getcwd as setUpModule", "setUpModule"),
            ("from os import sep, getcwd as load_tests", "load_tests"),
        ):
            with self.subTest(statement):
                before = {A: f"{statement}\n{T_A_BEFORE}", B: T_B_BEFORE}
                after = {A: T_A_AFTER, B: f"{statement}\n{T_B_AFTER}"}
                got = _verdict(before, after, _moves(_test_move("MovedTest")))
                bound = _whole_module(name)
                self.assertEqual(got, _ground(("before", f"{A}:1: {bound}"), ("after", f"{B}:1: {bound}")))

    def test_test_move_into_a_new_module_that_imports_setupmodule_is_refused(self) -> None:
        setup, bound = "from os import getcwd as setUpModule", _whole_module("setUpModule")
        got = _verdict({A: HEAD + MOVED}, {B: f"{setup}\n{HEAD}{MOVED}"}, _moves(_test_move("MovedTest")))
        self.assertEqual(got, _ground(("after", f"{B}:1: {bound}")))
        # nor may a module take its set-up along
        before = {A: f"{setup}\n{HEAD}{MOVED}"}
        got = _verdict(before, {B: f"{setup}\n{HEAD}{MOVED}"}, _moves(_test_move("MovedTest")))
        self.assertEqual(got, _ground(("before", f"{A}:1: {bound}"), ("after", f"{B}:1: {bound}")))

    def test_test_move_emptying_and_deleting_its_module_is_accounted(self) -> None:
        code, lines = _verdict({A: HEAD + MOVED, B: T_B_BEFORE}, {B: T_B_AFTER}, _moves(_test_move("MovedTest")))
        self.assertEqual(code, 0, lines)

    def test_module_split_as_two_test_moves_is_equal(self) -> None:
        b2 = "gate/zz/tests/test_b2.py"
        moves = _moves(_test_move("MovedTest"), _test_move("StaysTest", to="gate.zz.tests.test_b2"))
        code, lines = _verdict({A: T_A_BEFORE}, {B: HEAD + MOVED, b2: HEAD + STAYS}, moves)
        self.assertEqual(code, 0, lines)

    def test_test_move_changing_an_unmoved_test_of_the_destination_is_unequal(self) -> None:
        b_after = T_B_AFTER.replace("assertTrue(3)", "assertTrue(4)")
        code, lines = _verdict(
            {A: T_A_BEFORE, B: T_B_BEFORE}, {A: T_A_AFTER, B: b_after}, _moves(_test_move("MovedTest"))
        )
        self.assertEqual((code, lines), (1, [f"renamecheck: {MB}: BTest differs"]))

    def test_test_move_mixed_with_a_copy_routes_each_entry(self) -> None:
        a_before = T_A_BEFORE + "\n\n" + HELPER
        moves = _moves(_test_move("MovedTest"), _copy("helper"))
        after = {A: T_A_AFTER + "\n\n" + HELPER, B: T_B_AFTER, S: S_TEXT}
        code, lines = _verdict({A: a_before, B: T_B_BEFORE}, after, moves)
        self.assertEqual(code, 0, lines)


CASES = "CASES = [(1, 1), (2, 2)]\n"
CASES_TEST = (
    "class MovedTest(unittest.TestCase):\n    def test_m(self):\n        for got, want in CASES:\n"
    "            self.assertEqual(got, want)\n"
)


SB = "gate/zz/tests/support_b.py"
MSB = "gate.zz.tests.support_b"
T = "gate/zz/tests/test_t.py"


class SupportMoveTest(unittest.TestCase):
    """A helper moved from one support module to another in one commit: the module it reaches gains it, as a test module
    gains a moved test, and the helper there compares with the one that left."""

    def _moving(
        self, name: str, reads: str = "", head: str = "", moved: str = "    return 1\n"
    ) -> tuple[int, list[str]]:
        """The verdict on name moved from support_b to support_a, a test reading it and keep through its imports, with
        reads more lines of the test and head more imports of its module."""
        test = (
            "import unittest\n{head}\n{imports}\n\n\nclass T(unittest.TestCase):\n    def test_t(self):\n"
            f"        self.assertEqual(keep() + {name}(), 2)\n{reads}"
        )
        before = {
            S: "A = 1\n",
            SB: f"def {name}():\n    return 1\n\n\ndef keep():\n    return 1\n",
            T: test.format(head=head, imports=f"from {MSB} import keep, {name}\n"),
        }
        after = {
            S: f"A = 1\n\n\ndef {name}():\n{moved}",
            SB: "def keep():\n    return 1\n",
            T: test.format(head=head, imports=f"from {MSB} import keep\nfrom {MS} import {name}\n"),
        }
        move = {"from": MSB, "to": MS, "decls": [name], "qualifiers": {}, "copies": []}
        return _verdict(before, after, _moves(move))

    def test_a_helper_moved_between_support_modules_is_equal(self) -> None:
        for name, reads, head in (
            ("helper", "", ""),
            ("git", "        import types\n        self.assertEqual(types.SimpleNamespace(git=1).git, 1)\n", ""),
            ("git", "        self.assertEqual(['git', 'status'][0], 'git')\n", ""),
            (
                "output",
                "        err = subprocess.CalledProcessError(1, 'x', output=b'')\n"
                "        self.assertEqual(err.output, b'')\n",
                "import subprocess\n",
            ),
        ):
            with self.subTest(name=name, reads=reads):
                code, lines = self._moving(name, reads, head)
                self.assertEqual((code, lines[-1].endswith("; move: 1 objects")), (0, True), lines)

    def test_a_helper_that_changes_as_it_moves_between_support_modules_is_named(self) -> None:
        got = self._moving("helper", moved="    return 2\n")
        self.assertEqual(got, (1, [f"renamecheck: moves[0]: {MS}:helper is not a copy of {MSB}:helper: statement 1"]))


class BoundOnceTest(unittest.TestCase):
    """A moved or copied name is compared by the one statement that binds it, so a module that binds it again, in any
    form and at either side, is refused: the other binding is the one its readers get."""

    AGAIN = (
        ("def", "def CASES():\n    return []\n"),
        ("class", "class CASES:\n    pass\n"),
        ("=", "CASES = CASES[:1]\n"),
        ("a tuple", "CASES, REST = CASES[:1], 0\n"),
        ("a starred tuple", "[_, *CASES] = CASES\n"),
        ("a walrus", "REST = (CASES := CASES[:1])\n"),
        ("an annotation", "CASES: list = []\n"),
        ("+=", "CASES += [(3, 3)]\n"),
        ("import", "import json as CASES\n"),
        ("from-import", "from os import sep as CASES\n"),
        ("type", "type CASES = int\n"),
        ("del", "del CASES\n"),
    )

    def test_a_moved_name_bound_again_in_its_new_module_is_refused(self) -> None:
        moves = _moves(_test_move("CASES", "MovedTest"))
        before = HEAD + CASES + "\n\n" + CASES_TEST + "\n\n" + STAYS
        for form, again in self.AGAIN:
            for what, b_before in (("a new module", None), ("an existing module", T_B_BEFORE)):
                with self.subTest(form=form, what=what):
                    start = b_before + "\n\n" if b_before else HEAD
                    sides = {A: before, **({B: b_before} if b_before else {})}
                    moved = f"{start}{CASES}\n\n{CASES_TEST}"
                    code, lines = _verdict(sides, {A: T_A_AFTER, B: f"{moved}\n\n{again}"}, moves)
                    self.assertEqual((code, lines[0]), (2, _bound_twice(0, f"{MB}:CASES", "after")))
                    code, lines = _verdict(sides, {A: T_A_AFTER, B: moved}, moves)
                    self.assertEqual(code, 0, lines)

    def test_a_moved_name_bound_again_in_its_old_module_is_refused(self) -> None:
        moves = _moves(_test_move("CASES", "MovedTest"))
        after = {A: T_A_AFTER, B: f"{HEAD}{CASES}\n\n{CASES_TEST}"}
        for form, again in self.AGAIN:
            with self.subTest(form=form):
                before = f"{HEAD}{CASES}{again}\n\n{CASES_TEST}\n\n{STAYS}"
                code, lines = _verdict({A: before}, after, moves)
                self.assertEqual((code, lines[0]), (2, _bound_twice(0, f"{MA}:CASES", "before")))

    def test_a_moved_class_a_late_import_binds_again_is_refused(self) -> None:
        """unittest would load the imported class, which holds no test, under the moved one's name."""
        support = {S: "import unittest\n\n\nclass MovedTest(unittest.TestCase):\n    pass\n"}
        late = f"\n\nfrom {MS} import MovedTest\n"
        for b_before, b_after in ((None, HEAD + MOVED + late), (T_B_BEFORE, T_B_AFTER + late)):
            with self.subTest(b_before):
                before = {A: T_A_BEFORE, **support, **({B: b_before} if b_before else {})}
                code, lines = _verdict(before, {A: T_A_AFTER, B: b_after, **support}, _moves(_test_move("MovedTest")))
                self.assertEqual((code, lines[0]), (2, _bound_twice(0, f"{MB}:MovedTest", "after")))

    def test_a_copied_name_bound_twice_is_refused_as_it_is_copied_and_as_it_is_repointed(self) -> None:
        twice = S_TEXT + "\n\n" + WEAK_HELPER
        code, lines = _verdict({A: A_TEXT}, {A: A_TEXT, S: twice}, _moves(_copy("helper")))
        self.assertEqual((code, lines[0]), (2, _bound_twice(0, f"{MS}:helper", "after")))
        before = {A: A_NOT_USING, S: twice, B: B_FROM_A}
        code, lines = _verdict(before, {A: A_WITHOUT_HELPER, S: twice, B: B_FROM_S}, _moves(_repoint("helper")))
        self.assertEqual((code, lines[0]), (2, _bound_twice(0, f"{MS}:helper", "after")))
        a_twice = A_TEXT.replace(HELPER, HELPER + "\n\n" + WEAK_HELPER)
        code, lines = _verdict({A: a_twice}, {A: a_twice, S: S_TEXT}, _moves(_copy("helper")))
        self.assertEqual((code, lines[0]), (2, _bound_twice(0, f"{MA}:helper", "before")))

    def test_a_statement_that_binds_a_name_that_stays_is_refused(self) -> None:
        """Its module loses the name, and the new module's own name of that spelling is bound again."""
        for statement in ("CASES = (LIMIT := [(1, 1)])\n", "CASES, LIMIT = [(1, 1)], 3\n"):
            with self.subTest(statement):
                before = {A: f"{HEAD}{statement}\n\n{CASES_TEST}\n\n{STAYS}", B: HEAD + "LIMIT = 4\n\n\n" + B_ONLY}
                after = {A: T_A_AFTER, B: f"{before[B]}\n\n{statement}\n\n{CASES_TEST}"}
                code, lines = _verdict(before, after, _moves(_test_move("CASES", "MovedTest")))
                want = (
                    f"renamecheck: moves[0]: the statement that binds {MA}:CASES also binds LIMIT, which does not move"
                )
                self.assertEqual((code, lines[0]), (2, want))

    def test_moved_names_declared_in_another_order_are_refused(self) -> None:
        """A value made as the module loads may read a name, or change one, that another moved statement binds."""
        for (first, second), test in (
            (("LAST = CASES.pop()\n", "KEPT = list(CASES)\n"), "LAST, KEPT"),
            (("KEPT = len([1, 2])\n", "def len(x):\n    return 1\n"), "KEPT, 2"),
        ):
            with self.subTest(first):
                names = ("CASES", first.partition(" ")[0], "len" if "def" in second else "KEPT", "MovedTest")
                uses = CASES_TEST.replace("in CASES", f"in ({test})")
                before = {A: f"{HEAD}{CASES}{first}{second}\n\n{uses}\n\n{STAYS}"}
                moves = _moves(_test_move(*names))
                code, lines = _verdict(before, {A: T_A_AFTER, B: f"{HEAD}{CASES}{first}{second}\n\n{uses}"}, moves)
                self.assertEqual(code, 0, lines)
                code, lines = _verdict(before, {A: T_A_AFTER, B: f"{HEAD}{CASES}{second}{first}\n\n{uses}"}, moves)
                want = (
                    f"renamecheck: moves[0]: {MB} declares {names[2]} before {names[1]}, {MA} after it; what a module "
                    "makes as it loads depends on the order"
                )
                self.assertEqual((code, lines), (2, [want, "renamecheck: refused"]))

    def _swapped(self, first: str, second: str, beside: tuple[str, str] = ("", "")) -> tuple[int, list[str]]:
        """The verdict on a move of the two statements, which the target module holds in the other order, each with the
        name it binds; beside is a third one above both at both sides, and its name."""
        names = [re.search(r"\w+(?= =|\(|:)", text)[0] for text in (first, second)] + [n for n in beside[1:] if n]
        uses = MOVED.replace("(1)", f"(({', '.join(names)}))")
        head = "import contextlib\nimport re\nimport unittest\n\n\n"
        stays = f"{STAYS}\n    def test_t(self):\n        self.assertTrue((contextlib.suppress, re.compile))\n"
        parts = [beside[0]] if beside[0] else []
        was, now = ("\n\n".join([*parts, *two, uses]) for two in ((first, second), (second, first)))
        moves = _moves(_test_move(*names, "MovedTest"))
        return _verdict({A: f"{head}{was}\n\n{stays}"}, {A: head + stays, B: head + now}, moves)

    ONE = (
        "class OneTest(unittest.TestCase):\n    LIMIT = 1\n\n    def test_o(self):\n        self.assertTrue(check(2))\n"
    )
    CHECK = "def check(x):\n    return x\n"

    def test_moved_names_that_no_load_reads_change_places(self) -> None:
        """A def, a class of plain members and a literal are made alike wherever they stand, and so are two values that
        share nothing."""
        base = ("class Base(unittest.TestCase):\n    pass\n", "Base")
        set_up = "class {}(unittest.TestCase):\n    @classmethod\n    def setUpClass(cls):\n        cls.n = check(1)\n"
        for what, (first, second, *beside) in {
            "a class and the helper below it": (self.ONE, self.CHECK),
            "two classes": (
                self.ONE.replace("check", "str"),
                self.ONE.replace("OneTest", "TwoTest").replace("check", "str"),
            ),
            "two heirs of a third": ("class OneTest(Base):\n    pass\n", "class TwoTest(Base):\n    pass\n", base),
            "two literals": ("LOW = 1\n", "HIGH = [2, 'a', {3: None}]\n"),
            "a table of helpers and a class": ("ROWS = {1: check}\n", self.ONE, (self.CHECK, "check")),
            "two values": ("LOW = re.compile('a')\n", "HIGH = re.compile('b')\n"),
            "a context manager and a helper": (
                "@contextlib.contextmanager\ndef held(x):\n    yield check(x)\n",
                self.CHECK,
            ),
            "two classes with set-up": (
                *(set_up.format(name) for name in ("OneTest", "TwoTest")),
                (self.CHECK, "check"),
            ),
            "a name an annotation reads": ("def held(x: Kind) -> Kind:\n    return x\n", "class Kind:\n    pass\n"),
        }.items():
            with self.subTest(what):
                code, lines = self._swapped(first, second, *beside)
                self.assertEqual(code, 0, lines)

    def test_moved_names_that_a_load_reads_keep_their_places(self) -> None:
        for what, (first, second, *beside) in {
            "a base": ("class Base(unittest.TestCase):\n    pass\n", "class OneTest(Base):\n    pass\n"),
            "a default": ("LOW = 1\n", "def held(x=LOW):\n    return x\n"),
            "a decorator": (self.CHECK, "@check\ndef held(x):\n    return x\n"),
            "a decorator of a class": (self.CHECK, "@check\nclass Kind:\n    pass\n"),
            "a value of a class": ("LOW = 1\n", "class Kind:\n    low = LOW\n"),
            "a default in a class": ("LOW = 1\n", "class Kind:\n    def low(self, x=LOW):\n        return x\n"),
            "a name": ("LOW = [1]\n", "HIGH = LOW\n"),
            "a function's own read": (
                "LOW = [1]\n",
                "HIGH = check(1)\n",
                ("def check(x):\n    return [x, LOW]\n", "check"),
            ),
            "a builtin of that name": ("HIGH = sum([1])\n", "def sum(x):\n    return x\n"),
            "a value both take apart": ("LOW = CASES.pop()\n", "HIGH = list(CASES)\n", ("CASES = [1, 2]\n", "CASES")),
        }.items():
            with self.subTest(what):
                code, lines = self._swapped(first, second, *beside)
                self.assertEqual(code, 2, lines)
                self.assertIn("after it; what a module makes as it loads depends on the order", lines[0])

    def test_another_name_bound_twice_is_no_concern_of_the_move(self) -> None:
        """Names that stay may be bound twice at both sides, and a comprehension's variable is its own."""
        stays = "LEFT = [1]\nLEFT += [2]\n\n\n" + STAYS
        cases = "CASES = [(x, x) for x in (1, 2)]\n"
        before = {A: f"{HEAD}{cases}\n\n{CASES_TEST}\n\n{stays}", B: f"{HEAD}x = 1\nx += 1\n\n\n{B_ONLY}"}
        after = {A: HEAD + stays, B: f"{before[B]}\n\n{cases}\n\n{CASES_TEST}"}
        code, lines = _verdict(before, after, _moves(_test_move("CASES", "MovedTest")))
        self.assertEqual(code, 0, lines)


class NoTestLeavesTest(unittest.TestCase):
    """unittest loads no support module, so what is re-pointed or copied into one may hold no test: it would be lost
    with the test module's own. A class with a test, one that inherits it, and another name for such a class are
    refused; a base without tests, a helper and a value are not."""

    OTHER = {B: T_B_BEFORE, "gate/zz/tests/support_z.py": "import unittest\n\n\n" + B_ONLY}
    IMPORT = "import contextlib\nimport unittest\n\nfrom gate.zz.tests.support_z import BTest\n\n\n"
    MAY_HOLD = (
        ("its own test", MOVED),
        ("an inherited test", "class MovedTest(BTest):\n    pass\n"),
        ("runTest", "class MovedTest(unittest.TestCase):\n    def runTest(self):\n        self.assertTrue(1)\n"),
        ("an assigned test", "class MovedTest(unittest.TestCase):\n    test_m = BTest.test_b\n"),
        ("another name of a class", "MovedTest = BTest\n"),
        ("a class a call gives", "MovedTest = dict(a=BTest)['a']\n"),
    )
    HOLDS_NONE = (
        ("a base", "class MovedTest(unittest.TestCase):\n    def check(self):\n        self.assertTrue(1)\n"),
        ("a plain class", "class MovedTest:\n    tests = 1\n"),
        ("a value", "MovedTest = {1: BTest}\n"),
        ("a path", "MovedTest = contextlib.__name__ + '/x'\n"),
        ("a context manager", "@contextlib.contextmanager\ndef MovedTest():\n    yield BTest\n"),
    )

    def _judged(self, text: str, *more: str) -> tuple[tuple[int, list[str]], tuple[int, list[str]]]:
        """The verdicts on a copy of MovedTest and the names more into the support module, and on the re-point of
        test_a to them."""
        uses = STAYS.replace("self.assertTrue(2)", "self.assertTrue((MovedTest, BTest, contextlib))")
        a = f"{self.IMPORT}{text}\n\n{uses}"
        both = {A: a, S: self.IMPORT + text, **self.OTHER}
        after = self.IMPORT.replace("from gate", f"from {MS} import MovedTest\nfrom gate") + uses
        copied = _verdict({A: a, **self.OTHER}, both, _moves(_copy("MovedTest", *more)))
        return copied, _verdict(both, {**both, A: after}, _moves(_repoint("MovedTest", *more)))

    def test_what_may_hold_a_test_is_neither_copied_nor_repointed_into_a_support_module(self) -> None:
        want = f"renamecheck: moves[0]: {MA}:MovedTest may hold a test, which unittest does not load from {MS}"
        for what, text in self.MAY_HOLD:
            for step, got in zip(("copy", "re-point"), self._judged(text), strict=True):
                with self.subTest(what=what, step=step):
                    self.assertEqual(got, (2, [want, "renamecheck: refused"]))

    def test_what_an_operator_gives_may_hold_a_test_where_a_class_defines_one(self) -> None:
        """No class of the gate's defines an operator, so a constant built with one is a value."""
        want = f"renamecheck: moves[0]: {MA}:MovedTest may hold a test, which unittest does not load from {MS}"
        for method, value in (
            ("def __or__(self, other):\n        return BTest", "M() | 1"),
            ("__eq__ = made", "M() == 1"),
        ):
            text = f"def made(*given):\n    return BTest\n\n\nclass M:\n    {method}\n\n\nMovedTest = {value}\n"
            for step, got in zip(("copy", "re-point"), self._judged(text, "M", "made"), strict=True):
                with self.subTest(value=value, step=step):
                    self.assertEqual(got, (2, [want, "renamecheck: refused"]))

    Z = "gate/zz/tests/support_z.py"
    RETURN = "\n    return x.strftime('%Y')\n"  # of a parameter: the body does not show what it gives
    PLAIN = ("str", "bytes", "int", "float", "bool", "None")
    UNTRUSTED = (
        ("no annotation", f"def made(x):{RETURN}"),
        ("a class of classes", f"def made(x) -> type:{RETURN}"),
        ("a string", f'def made(x) -> "str":{RETURN}'),
        ("a union", f"def made(x) -> str | None:{RETURN}"),
        ("a decorator", f"import functools\n\n\n@functools.cache\ndef made(x) -> str:{RETURN}"),
        ("str rebound", f"str = int\n\n\ndef made(x) -> str:{RETURN}"),
        ("str imported", f"from gate.zz.tests.test_b import BTest as str\n\n\ndef made(x) -> str:{RETURN}"),
        ("a type parameter", f"def made[str](x: str) -> str:{RETURN}"),
        ("async", f"async def made(x) -> str:{RETURN}"),
    )

    def _judged_call(self, made: str, statement: str = "MovedTest = made(1)\n") -> tuple[tuple[int, list[str]], ...]:
        """The verdicts on the copy and the re-point of a constant that calls support_z's made."""
        text = {self.Z: f"{self.OTHER[self.Z]}\n\n{made}"}
        head = self.IMPORT.replace("import BTest", "import BTest, made")
        uses = STAYS.replace("self.assertTrue(2)", "self.assertTrue((MovedTest, BTest, made, contextlib))")
        a = f"{head}{statement}\n\n{uses}"
        both = {A: a, S: head + statement, B: T_B_BEFORE, **text}
        after = {**both, A: head.replace("from gate", f"from {MS} import MovedTest\nfrom gate") + uses}
        before = {path: both[path] for path in both if path != S}
        copied = _verdict(before, both, _moves(_copy("MovedTest")))
        return copied, _verdict(both, after, _moves(_repoint("MovedTest")))

    def test_a_constant_a_function_declares_a_plain_value_for_is_copied_and_repointed(self) -> None:
        for made in (f"def made(x) -> {kind}:{self.RETURN}" for kind in self.PLAIN):
            for statement in ("MovedTest = made(1)\n", "MovedTest: object = made(1)\n"):
                for step, (code, lines) in zip(("copy", "re-point"), self._judged_call(made, statement), strict=True):
                    with self.subTest(made=made, statement=statement, step=step):
                        self.assertEqual(code, 0, lines)

    def test_a_constant_a_function_declares_nothing_plain_for_is_refused(self) -> None:
        want = f"renamecheck: moves[0]: {MA}:MovedTest may hold a test, which unittest does not load from {MS}"
        for what, made in self.UNTRUSTED:
            for step, (code, lines) in zip(("copy", "re-point"), self._judged_call(made), strict=True):
                with self.subTest(what=what, step=step):
                    self.assertEqual((code, want in lines), (2, True), lines)

    def test_a_constant_whose_function_gives_a_test_class_against_its_declaration_is_refused(self) -> None:
        want = f"renamecheck: moves[0]: {MA}:MovedTest may hold a test, which unittest does not load from {MS}"
        for step, got in zip(
            ("copy", "re-point"), self._judged_call("def made(x) -> str:\n    return BTest\n"), strict=True
        ):
            with self.subTest(step=step):
                self.assertEqual(got, (2, [want, "renamecheck: refused"]))

    def test_a_constant_of_a_function_its_module_binds_twice_is_refused(self) -> None:
        """The reach rule does not follow such a call, so the ground refuses it before the constant is judged."""
        declared = f"def made(x) -> str:{self.RETURN}"
        for again in ("\n\ndef made(x):\n    return BTest\n", "\n\nmade = dict(a=BTest).get\n"):
            for step, (code, lines) in zip(("copy", "re-point"), self._judged_call(declared + again), strict=True):
                with self.subTest(again=again, step=step):
                    self.assertEqual(code, 2, lines)

    def test_a_constant_that_is_more_than_the_declared_call_is_refused(self) -> None:
        want = f"renamecheck: moves[0]: {MA}:MovedTest may hold a test, which unittest does not load from {MS}"
        made = f"def made(x) -> str:{self.RETURN}"
        for statement in ("MovedTest = made(1) and BTest\n", "MovedTest = made(1).join\n", "MovedTest, = made(1)\n"):
            for step, (code, lines) in zip(("copy", "re-point"), self._judged_call(made, statement), strict=True):
                with self.subTest(statement=statement, step=step):
                    self.assertEqual((code, want in lines), (2, True), lines)

    def test_a_time_stamped_by_another_test_modules_helper_is_copied_with_it_and_repointed(self) -> None:
        """The constant's module imports the helper from a second test module, and one support module takes both."""
        clock = "import datetime\n\n"
        stamp = "NOW = datetime.datetime(2026, 1, 1)\n\n\ndef stamp(moment: datetime.datetime) -> str:\n"
        stamp += '    return moment.strftime("%Y")\n'
        made = "MODIFIED = stamp(NOW - datetime.timedelta(days=3))\n"
        reads = STAYS.replace("self.assertTrue(2)", "self.assertTrue((MODIFIED, datetime))")
        own = B_ONLY.replace("self.assertTrue(3)", "self.assertTrue((stamp(NOW), datetime))")
        a = f"{clock}{HEAD[:-2]}\nfrom {MB} import NOW, stamp\n\n{made}\n\n{reads}"
        before = {A: a, B: f"{clock}{HEAD}{stamp}\n\n{own}"}
        both = {**before, S: f"{clock}{stamp}\n\n{made}"}
        after = {
            A: f"{clock}{HEAD[:-2]}\nfrom {MS} import MODIFIED\n\n\n{reads}",
            B: f"{clock}{HEAD[:-2]}\nfrom {MS} import NOW, stamp\n\n\n{own}",
            S: both[S],
        }
        names = {MB: ["NOW", "stamp"], MA: ["MODIFIED"]}
        copies = (
            {"from": m, "to": MS, "decls": [], "copies": [{"from": f"{m}:{n}", "to": f"{MS}:{n}"} for n in held]}
            for m, held in names.items()
        )
        for sides, entries in (
            ((before, both), copies),
            ((both, after), (_repoint(*held, frm=m) for m, held in names.items())),
        ):
            code, lines = _verdict(*sides, _moves(*entries))
            self.assertEqual(code, 0, lines)

    def test_what_holds_no_test_is_copied_and_repointed(self) -> None:
        for what, text in self.HOLDS_NONE:
            for step, (code, lines) in zip(("copy", "re-point"), self._judged(text), strict=True):
                with self.subTest(what=what, step=step):
                    self.assertEqual(code, 0, lines)


if __name__ == "__main__":
    unittest.main()


SUPPORT_UP = "gate/zz/support_a.py"
MSU = "gate.zz.support_a"
DATA = 'def data():\n    return os.path.join(os.path.dirname(os.path.abspath(__file__)), "testdata")\n'
A_DATA = '"""Tests of a."""\n\nimport os\n\n\n' + DATA


class CopyPathsTest(unittest.TestCase):
    """A copy into a module of another directory compares the repository paths its objects build (§3.2 under §3.3)."""

    def test_copy_into_another_directory_rebases_its_paths(self) -> None:
        rebased = DATA.replace('"testdata"', '"tests", "testdata"')
        after = {A: A_DATA, SUPPORT_UP: '"""Helpers."""\n\nimport os\n\n\n' + rebased}
        code, lines = _verdict({A: A_DATA}, after, _moves(_copy("data", to=MSU)))
        self.assertEqual(code, 0, lines)

    def test_copy_into_another_directory_with_an_unrebased_path_is_unequal(self) -> None:
        after = {A: A_DATA, SUPPORT_UP: '"""Helpers."""\n\nimport os\n\n\n' + DATA}
        code, lines = _verdict({A: A_DATA}, after, _moves(_copy("data", to=MSU)))
        self.assertEqual(
            (code, lines), (1, [f"renamecheck: moves[0]: {MSU}:data is not a copy of {MA}:data: statement 1"])
        )


VULNS = "gate/zz/tests/test_vulns.py"
SUP = "gate/zz/tests/support_vulns.py"
MV, MSV = "gate.zz.tests.test_vulns", "gate.zz.tests.support_vulns"
SCAN_BEFORE = (
    "import unittest\n\n\nclass Scan(unittest.TestCase):\n    LIMIT = 1\n\n    def setUp(self):\n        self.n = 1\n\n"
    "    def test_a(self):\n        self.assertEqual(self.n, 1)\n\n"
    "    def test_b(self):\n        self.assertTrue(self.n)\n"
    "\n\nclass Exempt(Scan):\n    def test_own(self):\n        self.assertTrue(self.LIMIT)\n"
)
SCAN_BASE = (
    '"""Test-free bases."""\n\nimport unittest\n\n\nclass Scan(unittest.TestCase):\n    LIMIT = 1\n\n'
    "    def setUp(self):\n        self.n = 1\n"
)
SCAN_AFTER = (
    "import unittest\n\nfrom gate.zz.tests.support_vulns import Scan as ScanBase\n"
    "from gate.zz.tests import support_vulns as bases\n\n\n"
    "class Scan(bases.Scan):\n    def test_a(self):\n        self.assertEqual(self.n, 1)\n\n"
    "    def test_b(self):\n        self.assertTrue(self.n)\n\n\nclass Exempt(ScanBase):\n    def test_own(self):\n"
    "        self.assertTrue(self.LIMIT)\n"
)


def _split(*removed: str) -> rename_map.RenameMap:
    data = {
        "schema": 2,
        "commit": "test: a split",
        "moves": [
            {
                "from": MV,
                "to": MSV,
                "decls": [],
                "copies": [{"from": f"{MV}:Scan", "to": f"{MSV}:Scan"}],
                "split": ["Scan"],
            }
        ],
        "removed": [
            {"id": i, "what": "inherited-run", "proof": {"plants": ["docs/sprints/s1-1c-13-plants/TR-1.json"]}}
            for i in removed
        ],
    }
    return rename_map.load_map("test", json.dumps(data).encode())


LOST = (f"py:{MV}.Exempt.test_a", f"py:{MV}.Exempt.test_b")


class SplitTest(unittest.TestCase):
    """The base split (the design note's §3.4): a test-free copy of a borrowed base, the tests left on the test
    module's class, and each borrower rebased on the copy losing the runs it inherited."""

    def test_inherited_run_removed_by_rebasing_on_a_split_base_is_equal(self) -> None:
        code, lines = _verdict({VULNS: SCAN_BEFORE}, {VULNS: SCAN_AFTER, SUP: SCAN_BASE}, _split(*LOST))
        self.assertEqual(code, 0, lines)

    def test_base_split_leaving_setup_in_the_test_module_is_refused(self) -> None:
        after = SCAN_AFTER.replace("bases.Scan):\n", "bases.Scan):\n    def setUp(self):\n        pass\n\n")
        code, lines = _verdict({VULNS: SCAN_BEFORE}, {VULNS: after, SUP: SCAN_BASE}, _split(*LOST))
        self.assertEqual(code, 2)
        self.assertEqual(
            lines[0],
            "renamecheck: moves[0]: split Scan: setUp stays in the test module; a split moves every statement but the "
            "tests",
        )

    def test_base_split_with_a_changed_method_is_unequal(self) -> None:
        base = SCAN_BASE.replace("self.n = 1", "self.n = 2")
        code, lines = _verdict({VULNS: SCAN_BEFORE}, {VULNS: SCAN_AFTER, SUP: base}, _split(*LOST))
        self.assertEqual((code, lines), (1, ["renamecheck: moves[0]: split Scan: setUp"]))

    def test_a_split_that_imports_a_class_with_tests_is_unequal(self) -> None:
        extra = "\n\nclass ExtraTest(unittest.TestCase):\n    def test_extra(self):\n        self.assertTrue(1)\n"
        after = SCAN_AFTER.replace("import Scan as ScanBase", "import ExtraTest, Scan as ScanBase")
        before = {VULNS: SCAN_BEFORE, SUP: "import unittest\n" + extra}
        got = _verdict(before, {VULNS: after, SUP: SCAN_BASE + extra}, _split(*LOST))
        self.assertEqual(got, (1, [f"renamecheck: {MV}: import ExtraTest may bring tests"]))
        # one the module imported before brings nothing new
        kept = f"from {MSV} import ExtraTest\n"
        got = _verdict(
            {**before, VULNS: kept + SCAN_BEFORE}, {VULNS: kept + SCAN_AFTER, SUP: SCAN_BASE + extra}, _split(*LOST)
        )
        self.assertEqual(got[0], 0, got[1])

    def test_rebase_dropping_an_own_test_is_unequal(self) -> None:
        after = SCAN_AFTER.replace("self.assertTrue(self.LIMIT)", "pass")
        code, lines = _verdict({VULNS: SCAN_BEFORE}, {VULNS: after, SUP: SCAN_BASE}, _split(*LOST))
        self.assertEqual((code, lines), (1, [f"renamecheck: split Scan: {MV}.Exempt: test_own"]))

    def test_inherited_runs_lost_without_removed_entries_are_named(self) -> None:
        code, lines = _verdict({VULNS: SCAN_BEFORE}, {VULNS: SCAN_AFTER, SUP: SCAN_BASE}, _split(LOST[0]))
        self.assertEqual(
            (code, lines), (1, [f"renamecheck: split Scan: {LOST[1]} is no longer run and removed does not list it"])
        )

    def test_removed_inherited_run_the_split_does_not_cause_is_refused(self) -> None:
        stray = f"py:{MV}.Scan.test_a"
        code, lines = _verdict({VULNS: SCAN_BEFORE}, {VULNS: SCAN_AFTER, SUP: SCAN_BASE}, _split(*LOST, stray))
        self.assertEqual(code, 2)
        self.assertEqual(lines[0], f"renamecheck: removed[2]: {stray} is not an inherited run this split removes")

    CHECK, WEAK = "gate/zz/tests/support_y.py", "gate/zz/tests/support_z.py"
    IMPORT = "from gate.zz.tests.support_y import WANT, check\n"
    HELPERS = {
        CHECK: "WANT = 2\n\n\ndef check(case, x):\n    case.assertEqual(x, WANT)\n",
        WEAK: "WANT = 3\n\n\ndef check(case, x):\n    case.assertTrue(x)\n",
    }
    VERIFY = (
        "\n    def verify(self):\n        check(self, len([1, self.n]))\n        self.assertEqual(self.n + 1, WANT)\n"
    )
    TEST_V = "\n    def test_v(self):\n        self.verify()\n"

    def _splitting_a_reader(
        self, statement: str, at_a: str = "", kept: str | None = None, edit: tuple[str, str] = ("", "")
    ) -> tuple[int, list[str]]:
        """The verdict on a split of a base that calls an imported helper, the support module importing by statement;
        the test module keeps the helper's import as kept (unchanged by default), gains the import at_a below its
        class, and has edit's text replaced at both sides."""
        scan = SCAN_BEFORE.replace("import unittest\n", f"import unittest\n\n{self.IMPORT}", 1)
        before = scan.replace("\n    def test_a(self)", f"{self.VERIFY}{self.TEST_V}\n    def test_a(self)")
        kept = SCAN_AFTER.replace(
            "import unittest\n\n", f"import unittest\n\n{self.IMPORT if kept is None else kept}", 1
        )
        if edit[0]:
            before, kept = before.replace(*edit), kept.replace(*edit)
        kept = kept.replace("(bases.Scan):\n    def test_a(self)", f"(bases.Scan):{self.TEST_V}\n    def test_a(self)")
        base = SCAN_BASE.replace("import unittest\n", f"import unittest\n\n{statement}", 1) + self.VERIFY
        sides = ({VULNS: before, **self.HELPERS}, {VULNS: kept + at_a, SUP: base, **self.HELPERS})
        return _verdict(*sides, _split(*LOST, f"py:{MV}.Exempt.test_v"))

    def test_a_split_whose_support_module_imports_what_the_base_reads_is_equal(self) -> None:
        code, lines = self._splitting_a_reader(self.IMPORT)
        self.assertEqual(code, 0, lines)

    def test_a_split_whose_support_module_imports_another_object_is_unequal(self) -> None:
        for form, statement in (
            ("another helper", "from gate.zz.tests.support_y import WANT\nfrom gate.zz.tests.support_z import check\n"),
            (
                "another constant",
                "from gate.zz.tests.support_y import check\nfrom gate.zz.tests.support_z import WANT\n",
            ),
            ("a standard one", f"from operator import lt as check\n{self.IMPORT.replace(', check', '')}"),
            ("a builtin's name", f"{self.IMPORT}from gate.zz.tests.support_z import check as len\n"),
        ):
            with self.subTest(form):
                got = self._splitting_a_reader(statement)
                self.assertEqual(got, (1, ["renamecheck: moves[0]: split Scan: verify"]))

    def test_a_split_whose_support_module_has_another_base_class_is_unequal(self) -> None:
        for name in ("IsolatedAsyncioTestCase", "FunctionTestCase"):
            before = SCAN_BEFORE.replace("import unittest\n", "from unittest import TestCase\n")
            after = SCAN_AFTER.replace("import unittest\n", "from unittest import TestCase\n")
            before, after, support = (
                text.replace("(unittest.TestCase)", "(TestCase)")
                for text in (before, after, SCAN_BASE.replace("import unittest\n", "from unittest import TestCase\n"))
            )
            code, lines = _verdict({VULNS: before}, {VULNS: after, SUP: support}, _split(*LOST))
            self.assertEqual(code, 0, lines)
            support = support.replace("import TestCase", f"import {name} as TestCase")
            with self.subTest(name):
                code, lines = _verdict({VULNS: before}, {VULNS: after, SUP: support}, _split(*LOST))
                self.assertEqual((code, lines[0]), (1, "renamecheck: moves[0]: split Scan: bases"))

    def test_a_split_dropping_an_import_only_the_base_read_is_equal(self) -> None:
        """The test module may drop a name it imports when every read of it at the before side is in the split class
        and nothing reads it after, as a move's source module may."""
        for what, kept in (("the import", ""), ("one name of it", "from gate.zz.tests.support_y import WANT\n")):
            with self.subTest(what):
                code, lines = self._splitting_a_reader(self.IMPORT, kept=kept)
                self.assertEqual(code, 0, lines)

    def test_a_split_dropping_an_import_the_base_reads_as_another_object_is_unequal(self) -> None:
        """The support module's import of the name stands for another object than the one that left."""
        statement = "from gate.zz.tests.support_y import WANT\nfrom gate.zz.tests.support_z import check\n"
        got = self._splitting_a_reader(statement, kept="")
        self.assertEqual(got, (1, ["renamecheck: moves[0]: split Scan: verify"]))

    def test_a_split_dropping_an_import_a_staying_reader_reads_is_unequal(self) -> None:
        dropped = f"renamecheck: {MV}: statement 2 differs"
        for what, edit in (
            ("a test of the split class", ("self.assertEqual(self.n, 1)", "self.assertEqual(self.n + 1, WANT)")),
            ("a borrower", ("self.assertTrue(self.LIMIT)", "self.assertTrue(self.LIMIT < WANT)")),
        ):
            with self.subTest(what):
                code, lines = self._splitting_a_reader(self.IMPORT, kept="", edit=edit)
                self.assertEqual((code, dropped in lines), (1, True), lines)
            with self.subTest(f"{what}, the import kept"):
                code, lines = self._splitting_a_reader(self.IMPORT, edit=edit)
                self.assertEqual(code, 0, lines)

    def test_a_split_dropping_an_import_that_may_bring_a_test_is_unequal(self) -> None:
        """unittest runs a test class the test module imports, so the import that leaves takes its runs along."""
        extra = "\n\nclass ExtraTest(unittest.TestCase):\n    def test_extra(self):\n        self.assertTrue(1)\n"
        helpers = {**self.HELPERS, self.CHECK: "import unittest\n\n" + self.HELPERS[self.CHECK] + extra}
        imports = self.IMPORT.replace("WANT, check", "WANT, ExtraTest, check")
        verify = self.VERIFY + "        self.assertTrue(ExtraTest)\n"
        scan = SCAN_BEFORE.replace("import unittest\n", f"import unittest\n\n{imports}", 1)
        before = scan.replace("\n    def test_a(self)", f"{verify}{self.TEST_V}\n    def test_a(self)")
        kept = SCAN_AFTER.replace(
            "(bases.Scan):\n    def test_a(self)", f"(bases.Scan):{self.TEST_V}\n    def test_a(self)"
        )
        base = SCAN_BASE.replace("import unittest\n", f"import unittest\n\n{imports}", 1) + verify
        rmap = _split(*LOST, f"py:{MV}.Exempt.test_v")
        code, lines = _verdict({VULNS: before, **helpers}, {VULNS: kept, SUP: base, **helpers}, rmap)
        self.assertEqual((code, f"renamecheck: {MV}: statement 2 differs" in lines), (1, True), lines)
        # the same import kept passes, so only the drop is judged
        kept = kept.replace("import unittest\n\n", f"import unittest\n\n{imports}", 1)
        code, lines = _verdict({VULNS: before, **helpers}, {VULNS: kept, SUP: base, **helpers}, rmap)
        self.assertEqual(code, 0, lines)

    def test_a_split_dropping_an_import_another_module_reads_from_the_test_module_is_refused(self) -> None:
        """The test module no longer binds what another module imports from it: the reach rule's to refuse."""
        b = "import unittest\n\nfrom gate.zz.tests.test_vulns import check\n\n\n" + (
            "class BTest(unittest.TestCase):\n    def test_b(self):\n        check(self, 2)\n"
        )
        scan = SCAN_BEFORE.replace("import unittest\n", f"import unittest\n\n{self.IMPORT}", 1)
        before = scan.replace("\n    def test_a(self)", f"{self.VERIFY}{self.TEST_V}\n    def test_a(self)")
        kept = SCAN_AFTER.replace(
            "(bases.Scan):\n    def test_a(self)", f"(bases.Scan):{self.TEST_V}\n    def test_a(self)"
        )
        base = SCAN_BASE.replace("import unittest\n", f"import unittest\n\n{self.IMPORT}", 1) + self.VERIFY
        sides = ({VULNS: before, B: b, **self.HELPERS}, {VULNS: kept, SUP: base, B: b, **self.HELPERS})
        got = _verdict(*sides, _split(*LOST, f"py:{MV}.Exempt.test_v"))
        self.assertEqual(got, _ground(("after", f"{B}:3: {MV} binds no check the check can see")))

    def test_a_split_whose_support_import_binds_a_name_of_the_test_module_again_is_refused(self) -> None:
        """The support module may import anything, so a name taken from it can stand for another object."""
        for name in ("Scan", "Exempt", "check"):
            with self.subTest(name):
                again = "from gate.zz.tests.support_z import check as Exempt\n" if name == "Exempt" else ""
                statement = self.IMPORT + again
                code, lines = self._splitting_a_reader(statement, f"\n\nfrom {MSV} import {name}\n")
                want = f"renamecheck: moves[0]: split Scan: {MV} binds {name} again by an import of {MSV}"
                self.assertEqual((code, want in lines), (2, True), lines)

    def test_a_split_that_changes_a_class_header_is_unequal(self) -> None:
        skip = '@unittest.skip("later")\n'
        for what, kept, base, lost, want in (
            ("the base", "", skip, "", "moves[0]: split Scan: decorators"),
            ("the test class", skip, "", "", "moves[0]: split Scan: decorators"),
            ("a borrower", "", "", skip, f"split Scan: {MV}.Exempt: decorators"),
        ):
            with self.subTest(what):
                after = SCAN_AFTER.replace("class Scan", f"{kept}class Scan").replace(
                    "class Exempt", f"{lost}class Exempt"
                )
                support = SCAN_BASE.replace("class Scan", f"{base}class Scan")
                got = _verdict({VULNS: SCAN_BEFORE}, {VULNS: after, SUP: support}, _split(*LOST))
                self.assertEqual((got[0], got[1][0]), (1, f"renamecheck: {want}"))

    def test_a_split_whose_borrower_has_a_borrower_is_refused(self) -> None:
        """A class below the borrower loses the inherited runs too, and no line of the map says so."""
        below = "\n\nclass Below(Exempt):\n    pass\n"
        got = _verdict({VULNS: SCAN_BEFORE + below}, {VULNS: SCAN_AFTER + below, SUP: SCAN_BASE}, _split(*LOST))
        want = f"renamecheck: moves[0]: split Scan: {MV}.Below inherits it through another class"
        self.assertEqual(got, (2, [want, "renamecheck: refused"]))

    def test_a_split_whose_test_reads_super_is_refused(self) -> None:
        """The base of the test module's class is another class after the split."""
        sides = (
            text.replace("self.assertEqual(self.n, 1)", "super().assertEqual(self.n, 1)")
            for text in (SCAN_BEFORE, SCAN_AFTER)
        )
        before, after = sides
        got = _verdict({VULNS: before}, {VULNS: after, SUP: SCAN_BASE}, _split(*LOST))
        want = "renamecheck: moves[0]: split Scan: test_a reads super, which is another class after the split"
        self.assertEqual(got, (2, [want, "renamecheck: refused"]))
