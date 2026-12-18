"""What a look-up that may find any name counts as (gate/bench/rename_looks.py): only an object that a test may really
be, followed to where it is used, leads to the changed test."""

import json
import unittest

from gate.bench import rename_map, renamecheck

A = "gate/zz/tests/test_a.py"
MA = "gate.zz.tests.test_a"
PROD = {"gate/zz/prod.py": "def one():\n    return 1\n\n\ndef two():\n    return 2\n"}
PLANT = "docs/sprints/s1-1c-13-plants/TR-1.json"
HEAD = "import unittest\n\nfrom gate.zz import prod\n\n\n"
ONE = f"py:{MA}.OneTest.test_one"
TWO = f"py:{MA}.OneTest.test_two"
OTHER = f"py:{MA}.OtherTest.test_o"
LISTED, CHANGED = "self.assertEqual(prod.one(), 1)", "self.assertEqual(1, prod.one())"


def _verdict(before: str, *listed: str) -> tuple[int, list[str]]:
    """The verdict on a commit that changes test_one's body only, with the tests listed as changed."""
    after = before.replace(LISTED, CHANGED)
    data = {"schema": 2, "commit": "t: x"}
    data["changed"] = [{"id": i, "finding": "G8-1", "proof": {"plants": [PLANT]}} for i in listed]
    rmap = rename_map.load_map("test", json.dumps(data).encode())
    group = renamecheck.compare_group({A: before, **PROD}, {A: after, **PROD}, rmap, frozenset({A}))
    return renamecheck.verdict_lines(group)


def _pair(two: str, members: str = "", base: str = "unittest.TestCase", top: str = "") -> str:
    """A module whose OneTest has test_one, which changes, and test_two, which does not."""
    one = f"    def test_one(self):\n        {LISTED}\n\n    def test_two(self):\n        {two}\n"
    return f"{HEAD}{top}class OneTest({base}):\n{one}{members}"


FILL = "class Base(unittest.TestCase):\n{set_up}    def fill(self, box, names):\n"
FILL += "        return [getattr(box, name) for name in names]\n\n\n"
OTHER_TEST = "\n\nclass OtherTest(Base):\n    def test_o(self):\n        {body}\n"


def _fill(set_up: str, other: str, two: str = "self.assertEqual(prod.two(), 2)") -> str:
    """Base.fill looks up the names it is given on the object it is given; OtherTest, no heir of OneTest, uses it."""
    return _pair(two, base="Base", top=FILL.format(set_up=set_up)) + OTHER_TEST.format(body=other)


class NeighbourTest(unittest.TestCase):
    """A look-up in a test or a helper that no listed test reaches, on what no test of the class can be, leaves the
    changed test to its listing."""

    def test_a_class_method_that_hands_its_class_to_a_cleanup_of_one_spelled_name(self) -> None:
        set_up = "\n    @classmethod\n    def setUpClass(cls):\n        cls.n = 2\n"
        set_up += "        cls.addClassCleanup(delattr, cls, 'n')\n"
        code, lines = _verdict(_pair("self.assertEqual(prod.two(), self.n)", set_up), ONE)
        self.assertEqual(code, 0, lines)

    def test_a_helper_of_a_base_given_only_a_module_by_a_test_of_another_class(self) -> None:
        code, lines = _verdict(_fill("", "self.assertTrue(self.fill(prod, ['one']))"), ONE)
        self.assertEqual(code, 0, lines)

    def test_a_helper_of_a_base_given_only_a_module_by_the_base_set_up(self) -> None:
        set_up = "    def setUp(self):\n        self.rows = self.fill(prod, ['one'])\n\n"
        code, lines = _verdict(_fill(set_up, "self.assertTrue(self.rows)"), ONE, TWO)
        self.assertEqual(code, 0, lines)

    def test_the_class_of_a_standard_method_function(self) -> None:
        code, lines = _verdict(_pair("self.countTestCases.__func__.__class__"), ONE)
        self.assertEqual(code, 0, lines)


class StillRefusedTest(unittest.TestCase):
    """The same shapes refuse where what is looked up on may be a test of the class."""

    def _refused(self, before: str, *listed: str) -> list[str]:
        code, lines = _verdict(before, *listed)
        self.assertEqual(code, 1, lines)
        return lines

    def test_a_class_handed_to_a_cleanup_that_may_do_anything(self) -> None:
        for cleanup in ("prod.one, cls", "setattr, prod, 'n', cls", "delattr, cls, 'test_' + 'one'", "cls, 'test_one'"):
            with self.subTest(cleanup):
                set_up = f"\n    @classmethod\n    def setUpClass(cls):\n        cls.addClassCleanup({cleanup})\n"
                self._refused(_pair("self.assertTrue(2)", set_up), ONE)

    def test_a_cleanup_method_of_the_class_own(self) -> None:
        own = "\n    @classmethod\n    def addClassCleanup(cls, f, *args):\n        cls('test_one').run()\n"
        set_up = "\n    @classmethod\n    def setUpClass(cls):\n        cls.addClassCleanup(delattr, cls, 'n')\n"
        self._refused(_pair("self.assertTrue(2)", set_up + own), ONE)

    def test_a_helper_of_a_base_given_what_may_be_a_test(self) -> None:
        for two, other in (
            ("self.fill(self, ['test_' + 'one'])", "self.assertTrue(1)"),
            ("box = self\n        self.fill(box, ['test_' + 'one'])", "self.assertTrue(1)"),
            ("self.fill(box=self, names=['test_' + 'one'])", "self.assertTrue(1)"),
            ("self.fill(*[self, ['test_' + 'one']])", "self.assertTrue(1)"),
            ("f = self.fill\n        f(self, ['test_' + 'one'])", "self.assertTrue(1)"),
            ("Base.fill(self, self, ['test_' + 'one'])", "self.assertTrue(1)"),
            ("self.assertTrue(2)", "self.fill(self, ['test_' + 'one'])"),
            ("getattr(self, 'fi' + 'll')(self, ['test_' + 'one'])", "self.assertTrue(1)"),
        ):
            with self.subTest(two=two, other=other):
                self._refused(_fill("", other, two), ONE)

    def test_the_class_of_a_method_function_the_tests_may_bind(self) -> None:
        for two, members in (
            ("classmethod(self).__func__.__class__('test_one').run()", ""),
            (
                "self.countTestCases.__func__.__class__('test_one').run()",
                "\n    def setUp(self):\n        self.countTestCases = classmethod(self)\n",
            ),
            (
                "self.countTestCases.__func__.__class__('test_one').run()",
                "\n    countTestCases = classmethod(lambda c: c)\n",
            ),
            (
                "self.run.__func__.__class__('test_one').run()",
                "\n    def run(self, result=None):\n        return self\n",
            ),
        ):
            with self.subTest(two=two, members=members):
                self._refused(_pair(two, members), ONE)


if __name__ == "__main__":
    unittest.main()
