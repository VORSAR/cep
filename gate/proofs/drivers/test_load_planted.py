"""The load row's planted proof (S1.1c-11, lane L; plan check counter-examples 21 and 22: a test failing once in N
runs, and a listed name that selects nothing).

Planted: internal/clock, whose tests count their own runs in a package-level counter, so -count=5 inside one test
binary fails or panics at a fixed run without a random draw. Each case lists its tests in gate/timing.json and runs
the real load row at the nightly tier, with --hogs 0 (design note N5 item 3: no CPU hogs in proofs).
"""

import json

from gate.proofs.drivers import support

HEADER = 'package clock\n\nimport "testing"\n\nvar runs int\n\n'
ONCE = 'func TestOnce(t *testing.T) {\n\truns++\n\tif runs == 3 {\n\t\tt.Fatal("planted: fails on run 3")\n\t}\n}\n'
OK = "func TestOK(t *testing.T) {}\n"
ALSO_OK = "func TestAlsoOK(t *testing.T) {}\n"
PANICS = 'func TestPanics(t *testing.T) {\n\truns++\n\tif runs == 3 {\n\t\tpanic("planted: panics on run 3")\n\t}\n}\n'


def load_row() -> dict:
    """The real row, with --hogs 0 right after gate/bench/load.py in a copy of its command."""
    row = dict(support.registry_row("load"))
    command = list(row["command"])
    at = command.index("gate/bench/load.py") + 1
    row["command"] = [*command[:at], "--hogs", "0", *command[at:]]
    return row


class LoadPlanted(support.DriverTest):
    def run_listed(self, tests: str, listed: list[tuple[str, int]]) -> support.Run:
        self.world.copy_gate()
        self.world.copy_proofs_module("control")
        self.world.track("internal/clock/clock.go", "package clock\n")
        self.world.track("internal/clock/clock_test.go", HEADER + tests)
        go = [{"pkg": "internal/clock", "test": test, "count": count, "timeout_s": 300} for test, count in listed]
        self.world.track("gate/timing.json", json.dumps({"schema": 1, "go": go, "py": []}, indent=2) + "\n")
        self.world.commit()
        return self.world.run(registry=self.world.registry(load_row()), tier="nightly")

    def test_a_test_failing_once_in_n_is_red_with_its_count(self):
        run = self.run_listed(ONCE, [("TestOnce", 5)])

        self.assertParityPassed(run, "load")
        self.assertRed(run, "load", "load", "exit 1: internal/clock TestOnce: 4/5 under load")
        self.assertIn("internal/clock TestOnce: 4/5 under load (hogs 0)", run.row_stdout("load", "load"))

    def test_a_listed_name_that_selects_nothing_is_red_beside_a_live_one(self):
        run = self.run_listed(OK, [("TestOK", 5), ("TestGone", 1)])

        self.assertParityPassed(run, "load")
        self.assertRed(run, "load", "load", "exit 1: internal/clock TestGone: selects no test")
        self.assertIn("internal/clock TestOK: 5/5 under load (hogs 0)", run.row_stdout("load", "load"))

    def test_a_test_that_panics_mid_count_is_red_ran_fewer(self):
        run = self.run_listed(PANICS, [("TestPanics", 5)])

        self.assertParityPassed(run, "load")
        self.assertRed(run, "load", "load", "exit 1: internal/clock TestPanics: ran 3 times, fewer than its count 5")
        self.assertIn("internal/clock TestPanics: 2/3 under load (hogs 0)", run.row_stdout("load", "load"))

    def test_a_list_whose_tests_all_pass_is_green(self):
        # Two entries, so a count of entries (2) cannot pass for the one list file the scope expects.
        run = self.run_listed(OK + ALSO_OK, [("TestOK", 5), ("TestAlsoOK", 2)])

        self.assertParityPassed(run, "load")
        self.assertRow(run, "load", "load", True, "covered 1")
        self.assertEqual(run.tail(), ["GATE PASSED", "exit: 0"], run.stdout)
        self.assertIn("internal/clock TestOK: 5/5 under load (hogs 0)", run.row_stdout("load", "load"))
        self.assertIn("internal/clock TestAlsoOK: 2/2 under load (hogs 0)", run.row_stdout("load", "load"))
