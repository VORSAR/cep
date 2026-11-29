"""The stress row's planted proof (S1.1c-11, lane L; plan check counter-examples 21 and 22: a Python test failing
once in N runs, and a listed id that selects nothing).

Planted: the package planted/, whose tests count their own runs in a file next to their module, so the once test
fails at a fixed run without a random draw: every stress run is its own process, and the file stays in the world.
Each case lists its ids in gate/timing.json and runs the real stress row at the nightly tier, with --no-hogs (design
note N5 item 3: no CPU hogs in proofs).
"""

import json

from gate.proofs.drivers import support

COUNTER = 'import os\n\nCOUNTER = os.path.join(os.path.dirname(__file__), "counter")\n\n\n'
ONCE = (
    "import unittest\n\n"
    + COUNTER
    + "class Once(unittest.TestCase):\n"
    + "    def test_third_run_fails(self):\n"
    + '        with open(COUNTER, "ab") as f:\n'
    + '            f.write(b"x")\n'
    + "        self.assertNotEqual(os.path.getsize(COUNTER), 3, 'planted: fails on run 3')\n"
)
STEADY = (
    "import unittest\n\n\nclass Steady(unittest.TestCase):\n    def test_steady(self):\n        pass\n"
    + "\n\nclass Calm(unittest.TestCase):\n    def test_calm(self):\n        pass\n"
)


def stress_row() -> dict:
    """The real row, with --no-hogs right after gate/runner/stress.py in a copy of its command."""
    row = dict(support.registry_row("stress"))
    command = list(row["command"])
    at = command.index("gate/runner/stress.py") + 1
    row["command"] = [*command[:at], "--no-hogs", *command[at:]]
    return row


class StressPlanted(support.DriverTest):
    def run_listed(self, listed: list[tuple[str, int]]) -> support.Run:
        self.world.copy_gate()
        self.world.track("planted/__init__.py", "")
        self.world.track("planted/once.py", ONCE)
        self.world.track("planted/steady.py", STEADY)
        py = [{"id": ident, "runs": runs} for ident, runs in listed]
        self.world.track("gate/timing.json", json.dumps({"schema": 1, "go": [], "py": py}, indent=2) + "\n")
        self.world.commit()
        return self.world.run(registry=self.world.registry(stress_row()), tier="nightly")

    def test_a_python_test_failing_once_in_n_is_red_with_its_count(self):
        run = self.run_listed([("planted.once.Once", 5)])

        self.assertParityPassed(run, "stress")
        self.assertRed(run, "stress", "stress", "exit 1: planted.once.Once.test_third_run_fails: 4/5")
        self.assertIn("4/5 planted.once.Once.test_third_run_fails", run.row_stdout("stress", "stress"))

    def test_a_listed_id_that_selects_nothing_is_red_beside_a_live_one(self):
        run = self.run_listed([("planted.steady.Steady", 3), ("planted.gone", 3)])

        self.assertParityPassed(run, "stress")
        self.assertRed(run, "stress", "stress", "exit 1: planted.gone: selects no test")
        self.assertIn("3/3 planted.steady.Steady.test_steady", run.row_stdout("stress", "stress"))

    def test_a_list_whose_ids_all_pass_is_green(self):
        # Two ids, so a count of ids (2) cannot pass for the one list file the scope expects.
        run = self.run_listed([("planted.steady.Steady", 3), ("planted.steady.Calm", 2)])

        self.assertParityPassed(run, "stress")
        self.assertRow(run, "stress", "stress", True, "covered 1")
        self.assertEqual(run.tail(), ["GATE PASSED", "exit: 0"], run.stdout)
        self.assertIn("3/3 planted.steady.Steady.test_steady", run.row_stdout("stress", "stress"))
        self.assertIn("2/2 planted.steady.Calm.test_calm", run.row_stdout("stress", "stress"))
