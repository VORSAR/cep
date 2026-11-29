"""The nets row's planted proof (S1.1c-11, lane A; design note N1.6 and D7, plan check counter-examples 4, 5, 11 and 12:
an escaped net, a test red without its plant, a stale net beside a live one, a tolerance net that fails, the budget
running out, a sibling subtest failing; and a green case, two nets caught).

Each world: the copied gate, the control proofs module's go.mod, a tiny package internal/clock with its test, and a
gate/nets.json of one or two nets. The real nets row runs at the nightly tier, its --budget lowered in a copy of its
command where a case needs it.
"""

import json

from gate.proofs.drivers import support

FROM = "docs/sprints/x-plants/A.json#"
CLOCK = "package clock\n\nfunc A() int { return 1 }\n\nfunc B() int { return 2 }\n"
HEADER = 'package clock\n\nimport "testing"\n\n'
READS_A = 'func TestX(t *testing.T) {\n\tif A() != 1 {\n\t\tt.Fatal("A")\n\t}\n}\n'
READS_BOTH = 'func TestX(t *testing.T) {\n\tif A() != 1 || B() != 2 {\n\t\tt.Fatal("A or B")\n\t}\n}\n'
READS_B = 'func TestY(t *testing.T) {\n\tif B() != 2 {\n\t\tt.Fatal("B")\n\t}\n}\n'
RED_AT_HEAD = 'func TestX(t *testing.T) {\n\tt.Fatal("planted: red at HEAD")\n}\n'
SIBLINGS = (
    'func TestX(t *testing.T) {\n\tt.Run("a", func(t *testing.T) {\n\t\tif A() != 1 {\n\t\t\tt.Fatal("A")\n\t\t}\n'
    '\t})\n\tt.Run("b", func(t *testing.T) {\n\t\tif B() != 2 {\n\t\t\tt.Fatal("B")\n\t\t}\n\t})\n}\n'
)


def net(id_: str, n: int, find: str, replace: str, test: str = "TestX", **over: str) -> dict:
    base = {
        "id": id_,
        "from": f"{FROM}{n}",
        "file": "internal/clock/clock.go",
        "find": find,
        "replace": replace,
        "test": test,
        "pkg": "internal/clock",
        "timeout": "60s",
        "expect": "caught",
        "guards": "the clock's values",
    }
    base.update(over)
    return base


def nets_row(budget: str = "") -> dict:
    """The real row, with --budget's value replaced in a copy of its command when `budget` is given."""
    row = dict(support.registry_row("nets"))
    command = list(row["command"])
    if budget:
        command[command.index("--budget") + 1] = budget
    row["command"] = command
    return row


class NetsPlanted(support.DriverTest):
    def run_world(self, tests: str, ns: list[dict], budget: str = "") -> support.Run:
        self.world.copy_gate()
        self.world.copy_proofs_module("control")
        self.world.track("internal/clock/clock.go", CLOCK)
        self.world.track("internal/clock/clock_test.go", HEADER + tests)
        body = {"schema": 1, "nets": ns, "retired": []}
        self.world.track("gate/nets.json", json.dumps(body, indent=2) + "\n")
        self.world.commit()
        return self.world.run(registry=self.world.registry(nets_row(budget)), tier="nightly")

    def reason(self, run: support.Run) -> str:
        record = run.record("nets", "nets")
        self.assertEqual(record["verdict"], "fail", run.stdout)
        return record["reason"]

    def test_an_escaped_net_is_red_naming_it(self):
        run = self.run_world(READS_A, [net("n1", 0, "return 2", "return 3")])

        self.assertParityPassed(run, "nets")
        self.assertRed(
            run, "nets", "nets", f"exit 1: net n1 escaped: ./internal/clock TestX passes with its plant from {FROM}0"
        )

    def test_a_test_red_without_its_plant_leaves_its_nets_unjudged(self):
        run = self.run_world(RED_AT_HEAD, [net("n1", 0, "return 1", "return 9")])

        self.assertParityPassed(run, "nets")
        self.assertRed(run, "nets", "nets", "exit 1: net n1 unjudged: ./internal/clock TestX fails without its plant")
        self.assertNotIn("net n1 caught", run.row_stdout("nets", "nets"))

    def test_a_stale_net_is_red_and_the_others_still_run(self):
        run = self.run_world(READS_A, [net("n1", 0, "return 7", "return 8"), net("n2", 1, "return 1", "return 9")])

        self.assertParityPassed(run, "nets")
        self.assertGateFailed(run)
        self.assertEqual(
            self.reason(run),
            "exit 1: net n1 stale: --find occurs 0 times in internal/clock/clock.go, not exactly once",
            run.stdout,
        )
        self.assertIn("net n2 caught", run.row_stdout("nets", "nets"))

    def test_a_tolerance_net_that_fails_is_red(self):
        run = self.run_world(READS_A, [net("n1", 0, "return 1", "return 9", expect="passes")])

        self.assertParityPassed(run, "nets")
        self.assertRed(
            run,
            "nets",
            "nets",
            f"exit 1: net n1 tolerance failed: ./internal/clock TestX fails with its plant from {FROM}0",
        )

    def test_the_budget_running_out_names_the_rest_not_run(self):
        # need: n1's group 2 * (1 + 120 + 30) = 302 s fits 400; n2's control alone needs 600 + 120 + 30 = 750 s.
        ns = [net("n1", 0, "return 1", "return 9", timeout="1s"), net("n2", 1, "return 2", "return 3", "TestY")]
        ns[1]["timeout"] = "600s"
        run = self.run_world(READS_A + READS_B, ns, budget="400")

        self.assertParityPassed(run, "nets")
        self.assertGateFailed(run)
        # A prefix only: the seconds in the parentheses vary from run to run.
        self.assertTrue(self.reason(run).startswith("exit 1: net n2 not run: the budget ran out ("), run.stdout)
        self.assertIn("net n1 caught", run.row_file("nets", "nets", "verdicts.txt"))

    def test_a_sibling_subtest_failing_is_not_caught(self):
        run = self.run_world(SIBLINGS, [net("n1", 0, "return 2", "return 3", subtest="a")])

        self.assertParityPassed(run, "nets")
        self.assertGateFailed(run)
        self.assertEqual(
            self.reason(run),
            f"exit 1: net n1 escaped: ./internal/clock TestX/a passes with its plant from {FROM}0",
            run.stdout,
        )

    def test_two_caught_nets_are_green_covering_the_list(self):
        # Two nets, so a count of nets (2) cannot pass for the one list file the scope expects.
        run = self.run_world(READS_BOTH, [net("n1", 0, "return 1", "return 9"), net("n2", 1, "return 2", "return 3")])

        self.assertParityPassed(run, "nets")
        self.assertRow(run, "nets", "nets", True, "covered 1")
        self.assertEqual(run.tail(), ["GATE PASSED", "exit: 0"], run.stdout)
        self.assertIn("net n1 caught", run.row_stdout("nets", "nets"))
        self.assertIn("net n2 caught", run.row_stdout("nets", "nets"))
