"""The proof that the gate's test modules, run by several rows, are each run by exactly one of them.

The `pytests-bench` row runs the test modules under gate/bench/, `pytests-runner` those under gate/runner/, and
`pytests` every other one under gate/, each in a job of its own. The world holds the gate and one clean module in
the scope of `pytests` and of `pytests-bench`; its registry is the world's tracked gate/registry.json, which the
runner is given and every row reads, so a plant here is an edit of that file. Six runs: a failing module under
gate/bench/ is red in `pytests-bench` alone, naming only its file; a failing module under gate/runner/ is red in
`pytests-runner` alone, naming only its file; a module that a narrowed scope leaves in neither row is red in both; a
registry without the `pytests-bench` row is red in `pytests`, naming the module nobody runs; a module in both rows'
scopes is red in both, naming the two rows; and the three real rows, each over one clean module of its own, pass.
"""

import json

from gate.proofs.drivers import support

PYTESTS = "pytests"
BENCH = "pytests-bench"
RUNNER = "pytests-runner"
REGISTRY = "gate/registry.json"
GOOD = "import unittest\n\n\nclass T(unittest.TestCase):\n    def test_a(self):\n        self.assertTrue(True)\n"
FAILING = GOOD.replace("assertTrue(True)", "fail('planted')")
CLEAN = "gate/plants/test_clean.py"
BENCH_CLEAN = "gate/bench/plants/test_bench_clean.py"
BENCH_BROKEN = "gate/bench/plants/test_bench_broken.py"
BENCH_ORPHAN = "gate/bench/plants/test_bench_orphan.py"
RUNNER_CLEAN = "gate/runner/plants/test_runner_clean.py"
RUNNER_BROKEN = "gate/runner/plants/test_runner_broken.py"
NO_ROW = "no row runs it: move it into the pytests scope or directly into gate/proofs/drivers/"
BOTH_ROWS = f"rows {PYTESTS} and {BENCH} each run it: leave it in one row's expected_scope"


def real_row(row_id: str, **over: object) -> dict:
    """The row as gate/registry.json registers it, its floor set to the one clean module its scope holds here: the
    real floor counts the real tree's modules, which no world holds."""
    return {**support.registry_row(row_id), "min_wants": 1, **over}


class PytestsSplit(support.DriverTest):
    def setUp(self) -> None:
        super().setUp()
        self.world.copy_gate()
        self.world.track("gate/plants/__init__.py", "")
        self.world.track(CLEAN, GOOD)
        self.world.track("gate/bench/plants/__init__.py", "")
        self.world.track(BENCH_CLEAN, GOOD)

    def run_rows(self, *rows: dict) -> support.Run:
        """A run of `rows` as the world's own tracked registry, the file the wrapper reads the rows' scopes from."""
        doc = {"schema": 1, "rows": list(rows)}
        text = json.dumps(doc, sort_keys=True, ensure_ascii=False, separators=(",", ":")) + "\n"
        path = self.world.write(REGISTRY, text)
        self.world.commit()
        return self.world.run(registry=path)

    def failed_lines(self, run: support.Run, row_id: str) -> list[str]:
        return [line for line in run.row_stdout(row_id, row_id).split("\n") if line.startswith("failed: ")]

    def test_a_failing_bench_module_is_red_in_the_bench_row_alone(self):
        self.world.track(BENCH_BROKEN, FAILING)
        run = self.run_rows(real_row(PYTESTS), real_row(BENCH))
        self.assertParityPassed(run, BENCH)
        why = "pyshim: gate.bench.plants.test_bench_broken: failed: 1 failures, 0 errors"
        self.assertEqual(self.failed_lines(run, BENCH), [f"failed: {BENCH_BROKEN}: {why}"])
        self.assertRed(run, BENCH, BENCH, f"exit 1: {BENCH_BROKEN}: {why}")
        self.assertRow(run, "pytests", "pytests", True, "covered 1")

    def test_a_failing_runner_module_is_red_in_the_runner_row_alone(self):
        self.world.track("gate/runner/plants/__init__.py", "")
        self.world.track(RUNNER_CLEAN, GOOD)
        self.world.track(RUNNER_BROKEN, FAILING)
        run = self.run_rows(real_row(PYTESTS), real_row(BENCH), real_row(RUNNER))
        self.assertParityPassed(run, RUNNER)
        why = "pyshim: gate.runner.plants.test_runner_broken: failed: 1 failures, 0 errors"
        self.assertEqual(self.failed_lines(run, RUNNER), [f"failed: {RUNNER_BROKEN}: {why}"])
        self.assertRed(run, RUNNER, RUNNER, f"exit 1: {RUNNER_BROKEN}: {why}")
        self.assertRow(run, "pytests", "pytests", True, "covered 1")
        self.assertRow(run, "pytests-bench", "pytests-bench", True, "covered 1")

    def test_a_module_in_neither_rows_scope_is_red_in_both_rows(self):
        self.world.track(BENCH_ORPHAN, GOOD)
        run = self.run_rows(real_row(PYTESTS), real_row(BENCH, expected_scope=["git", BENCH_CLEAN]))
        self.assertParityPassed(run, BENCH)
        for row_id in (BENCH, PYTESTS):
            self.assertEqual(self.failed_lines(run, row_id), [f"failed: {BENCH_ORPHAN}: {NO_ROW}"])
        self.assertRed(run, BENCH, BENCH, f"exit 1: {BENCH_ORPHAN}: {NO_ROW}")
        self.assertRed(run, PYTESTS, PYTESTS, f"exit 1: {BENCH_ORPHAN}: {NO_ROW}")

    def test_a_registry_without_the_bench_row_is_red_in_the_other_row(self):
        run = self.run_rows(real_row(PYTESTS))
        self.assertParityPassed(run, PYTESTS)
        self.assertEqual(self.failed_lines(run, PYTESTS), [f"failed: {BENCH_CLEAN}: {NO_ROW}"])
        self.assertRed(run, PYTESTS, PYTESTS, f"exit 1: {BENCH_CLEAN}: {NO_ROW}")

    def test_a_module_in_both_rows_scopes_is_red_naming_both_rows(self):
        scope = [arg for arg in real_row(PYTESTS)["expected_scope"] if arg != ":(glob,exclude)gate/bench/**"]
        self.assertEqual(len(scope) + 1, len(real_row(PYTESTS)["expected_scope"]), "the exclusion to drop is there")
        run = self.run_rows(real_row(PYTESTS, expected_scope=scope), real_row(BENCH))
        self.assertParityPassed(run, BENCH)
        for row_id in (BENCH, PYTESTS):
            self.assertEqual(self.failed_lines(run, row_id), [f"failed: {BENCH_CLEAN}: {BOTH_ROWS}"])
        self.assertRed(run, BENCH, BENCH, f"exit 1: {BENCH_CLEAN}: {BOTH_ROWS}")
        self.assertRed(run, PYTESTS, PYTESTS, f"exit 1: {BENCH_CLEAN}: {BOTH_ROWS}")

    def test_the_clean_control_passes_each_of_the_three_rows(self):
        self.world.track("gate/runner/plants/__init__.py", "")
        self.world.track(RUNNER_CLEAN, GOOD)
        run = self.run_rows(real_row(PYTESTS), real_row(BENCH), real_row(RUNNER))
        self.assertParityPassed(run, BENCH)
        self.assertParityPassed(run, RUNNER)
        self.assertRow(run, "pytests", "pytests", True, "covered 1")
        self.assertRow(run, "pytests-bench", "pytests-bench", True, "covered 1")
        self.assertRow(run, "pytests-runner", "pytests-runner", True, "covered 1")
        self.assertEqual((run.tail(), run.code), (["GATE PASSED", "exit: 0"], 0))
