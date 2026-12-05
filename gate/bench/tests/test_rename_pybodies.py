"""The Python proof's removals and body changes (gate/bench/rename_pybodies.py), and the reach the test ledger shares,
on in-memory module sets."""

import unittest

from gate.bench import rename_pybodies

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
