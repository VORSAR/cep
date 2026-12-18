"""The proof that the proof drivers, run by several rows, are each run by exactly one of them.

The `proofs` row runs every driver that no other proofs row names, and `proofs-2` to `proofs-5` the drivers their
scopes name, each row in a job of its own. The world holds the gate, the real gate/proofs/row.py and stand-in
drivers that start no runner; its registry is the world's tracked gate/registry.json, which the runner is given and
every row reads, so a plant here is an edit of that file. Five runs: a failing driver in the scope of `proofs-2` is
red in that row alone, naming only its file; one in the scope of each of `proofs-3`, `proofs-4` and `proofs-5` is
red in its own row alone, naming only its file; a driver that a narrowed scope leaves in no row is red in each row;
a driver in two rows' scopes is red in both, naming the two rows; and the five rows over clean drivers pass, each
covering its own, a driver that no scope names among them.
"""

import json

from gate.proofs.drivers import support

REGISTRY = "gate/registry.json"
DRIVERS = "gate/proofs/drivers"
GOOD = "import unittest\n\n\nclass T(unittest.TestCase):\n    def test_a(self):\n        self.assertTrue(True)\n"
FAILING = GOOD.replace("assertTrue(True)", "fail('planted')")
FIRST = f"{DRIVERS}/test_first.py"
SECOND = f"{DRIVERS}/test_second.py"
THIRD = f"{DRIVERS}/test_third.py"
FOURTH = f"{DRIVERS}/test_fourth.py"
FIFTH = f"{DRIVERS}/test_fifth.py"
UNNAMED = f"{DRIVERS}/test_unnamed.py"
EVERY_DRIVER = f":(glob){DRIVERS}/test_*.py"
NO_ROW = "no proofs row runs it: add it to one proofs row's expected_scope"
BOTH_ROWS = "rows proofs and proofs-2 each run it: leave it in one row's expected_scope"


def every_driver_but(*named: str) -> list[str]:
    """The scope of the row that runs every driver the other rows do not name."""
    return ["git", EVERY_DRIVER, *(f":(glob,exclude){path}" for path in named)]


def only(*named: str) -> list[str]:
    """The scope of a row that runs the drivers it names."""
    return ["git", *(f":(glob){path}" for path in named)]


def proofs_row(row_id: str, expected_scope: list[str], covers: int) -> dict:
    """A row running the proofs wrapper as gate/registry.json registers the `proofs` row, under its own id, in a job
    of its own, over its own scope; its floor is the number of stand-in drivers its scope holds here."""
    return {
        **support.registry_row("proofs"),
        "id": row_id,
        "job": row_id,
        "expected_scope": expected_scope,
        "min_wants": covers,
    }


def failed(path: str) -> str:
    """What the wrapper says of a driver whose one test fails."""
    return f"{path}: pyshim: {path.removesuffix('.py').replace('/', '.')}: failed: 1 failures, 0 errors"


class ProofsSplit(support.DriverTest):
    def setUp(self) -> None:
        super().setUp()
        self.world.copy_gate()
        for rel in ("gate/proofs/__init__.py", "gate/proofs/row.py", f"{DRIVERS}/__init__.py"):
            self.world.copy(rel)
        self.world.track(FIRST, GOOD)
        self.world.track(SECOND, GOOD)

    def run_rows(self, *rows: dict) -> support.Run:
        """A run of `rows` as the world's own tracked registry, the file the wrapper reads the rows' scopes from."""
        doc = {"schema": 1, "rows": list(rows)}
        text = json.dumps(doc, sort_keys=True, ensure_ascii=False, separators=(",", ":")) + "\n"
        path = self.world.write(REGISTRY, text)
        self.world.commit()
        return self.world.run(registry=path, tier="T4")

    def failed_lines(self, run: support.Run, row_id: str) -> list[str]:
        return [line for line in run.row_stdout(row_id, row_id).split("\n") if line.startswith("failed: ")]

    def test_a_failing_driver_of_the_second_row_is_red_in_that_row_alone(self):
        self.world.track(SECOND, FAILING)
        run = self.run_rows(proofs_row("proofs", every_driver_but(SECOND), 1), proofs_row("proofs-2", only(SECOND), 1))
        self.assertParityPassed(run, "proofs-2")
        self.assertEqual(self.failed_lines(run, "proofs-2"), [f"failed: {failed(SECOND)}"])
        self.assertRed(run, "proofs-2", "proofs-2", f"exit 1: {failed(SECOND)}")
        self.assertRow(run, "proofs", "proofs", True, "covered 1")

    def test_a_failing_driver_of_each_later_row_is_red_in_that_row_alone(self):
        for path in (THIRD, FOURTH, FIFTH):
            self.world.track(path, FAILING)
        run = self.run_rows(
            proofs_row("proofs", every_driver_but(SECOND, THIRD, FOURTH, FIFTH), 1),
            proofs_row("proofs-2", only(SECOND), 1),
            proofs_row("proofs-3", only(THIRD), 1),
            proofs_row("proofs-4", only(FOURTH), 1),
            proofs_row("proofs-5", only(FIFTH), 1),
        )
        for row_id, path in (("proofs-3", THIRD), ("proofs-4", FOURTH), ("proofs-5", FIFTH)):
            self.assertParityPassed(run, row_id)
            self.assertEqual(self.failed_lines(run, row_id), [f"failed: {failed(path)}"])
        self.assertRed(run, "proofs-3", "proofs-3", f"exit 1: {failed(THIRD)}")
        self.assertRed(run, "proofs-4", "proofs-4", f"exit 1: {failed(FOURTH)}")
        self.assertRed(run, "proofs-5", "proofs-5", f"exit 1: {failed(FIFTH)}")
        self.assertRow(run, "proofs", "proofs", True, "covered 1")
        self.assertRow(run, "proofs-2", "proofs-2", True, "covered 1")

    def test_a_driver_in_no_rows_scope_is_red_in_each_row(self):
        self.world.track(UNNAMED, GOOD)
        run = self.run_rows(
            proofs_row("proofs", every_driver_but(SECOND, UNNAMED), 1), proofs_row("proofs-2", only(SECOND), 1)
        )
        self.assertParityPassed(run, "proofs-2")
        for row_id in ("proofs", "proofs-2"):
            self.assertEqual(self.failed_lines(run, row_id), [f"failed: {UNNAMED}: {NO_ROW}"])
        self.assertRed(run, "proofs", "proofs", f"exit 1: {UNNAMED}: {NO_ROW}")
        self.assertRed(run, "proofs-2", "proofs-2", f"exit 1: {UNNAMED}: {NO_ROW}")

    def test_a_driver_in_two_rows_scopes_is_red_naming_both_rows(self):
        run = self.run_rows(proofs_row("proofs", every_driver_but(), 2), proofs_row("proofs-2", only(SECOND), 1))
        self.assertParityPassed(run, "proofs-2")
        for row_id in ("proofs", "proofs-2"):
            self.assertEqual(self.failed_lines(run, row_id), [f"failed: {SECOND}: {BOTH_ROWS}"])
        self.assertRed(run, "proofs", "proofs", f"exit 1: {SECOND}: {BOTH_ROWS}")
        self.assertRed(run, "proofs-2", "proofs-2", f"exit 1: {SECOND}: {BOTH_ROWS}")

    def test_the_clean_control_passes_each_row_over_its_own_drivers(self):
        self.world.track(UNNAMED, GOOD)  # no scope names it: the row of every other driver picks it up
        for path in (THIRD, FOURTH, FIFTH):
            self.world.track(path, GOOD)
        run = self.run_rows(
            proofs_row("proofs", every_driver_but(SECOND, THIRD, FOURTH, FIFTH), 2),
            proofs_row("proofs-2", only(SECOND), 1),
            proofs_row("proofs-3", only(THIRD), 1),
            proofs_row("proofs-4", only(FOURTH), 1),
            proofs_row("proofs-5", only(FIFTH), 1),
        )
        self.assertParityPassed(run, "proofs-2")
        self.assertParityPassed(run, "proofs-5")
        self.assertRow(run, "proofs", "proofs", True, "covered 2")
        self.assertRow(run, "proofs-2", "proofs-2", True, "covered 1")
        self.assertRow(run, "proofs-3", "proofs-3", True, "covered 1")
        self.assertRow(run, "proofs-4", "proofs-4", True, "covered 1")
        self.assertRow(run, "proofs-5", "proofs-5", True, "covered 1")
        self.assertEqual((run.tail(), run.code), (["GATE PASSED", "exit: 0"], 0))
