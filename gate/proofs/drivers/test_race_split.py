"""The proof that the tree's packages, raced by two rows, are each raced by exactly one of them.

The `race-event` row races ./internal/event and the `race` row the other packages, each in a job of its own. A go
pattern cannot exclude a package, so the `race` row names its packages one by one, and each row checks, before go
test starts, that every package of the tree is in exactly one race row's packages. The world holds the gate and
copies of the proofs module's packages under the names a test gives them; its registry is the world's tracked
gate/registry.json, which the runner is given and the rows read, so a plant here is a package or an edit of that
file. Four runs: a data race planted in internal/event is red in `race-event`, naming its test; a package that
neither row names is red in both, naming it; a package that both rows name is red in both, naming the two rows; and
the two rows over two clean packages pass.

Only the first and the last run reach go test, over one package and over two: the other two runs fail before it
starts. The first run's registry holds the `race-event` row alone, over a tree of its one package, so the run
builds one race-instrumented test and no more.
"""

import json
import os

from gate.proofs.drivers import support

RACE = "race"
EVENT = "race-event"
REGISTRY = "gate/registry.json"
WRAPPER = "gate/runner/rows/race.py"
MODULE = "github.com/vorsar/cep/gate/proofs"
EVENT_PACKAGE = "./internal/event"
CONTROL_PACKAGE = "./internal/control"
RACY_TEST = f"{MODULE}/internal/event: TestCount"
NO_ROW = (
    "no race row runs it: add it to one race row's command and expected_scope in gate/registry.json, "
    "and to that row's instrument in gate/law.json"
)
BOTH_ROWS = f"rows {RACE} and {EVENT} each run it: leave it in one row's packages"


def race_row(row_id: str, *packages: str) -> dict:
    """The real race row under `row_id`, in a job of that name, over `packages`: the real rows' packages are the
    real tree's, which no world holds."""
    row = support.registry_row(RACE)
    command = row["command"][: row["command"].index(WRAPPER) + 1]
    return {**row, "id": row_id, "job": row_id, "command": [*command, *packages], "expected_scope": ["go", *packages]}


class RaceSplit(support.DriverTest):
    def setUp(self) -> None:
        super().setUp()
        self.world.copy_gate()
        self.world.copy_proofs_module()

    def package(self, name: str, source: str = "control") -> None:
        """The proofs module's `source` package, copied to internal/<name>."""
        prefix = f"gate/proofs/internal/{source}/"
        for rel in self.world.tracked(prefix):
            self.world.copy(rel, f"internal/{name}/{rel.removeprefix(prefix)}")

    def run_rows(self, *rows: dict) -> support.Run:
        """A T4 run of `rows` as the world's own tracked registry, the file the wrapper reads the race rows from."""
        doc = {"schema": 1, "rows": list(rows)}
        text = json.dumps(doc, sort_keys=True, ensure_ascii=False, separators=(",", ":")) + "\n"
        path = self.world.write(REGISTRY, text)
        self.world.commit()
        return self.world.run(registry=path, tier="T4")

    def failed_lines(self, run: support.Run, row_id: str) -> list[str]:
        return [line for line in run.row_stdout(row_id, row_id).split("\n") if line.startswith("failed: ")]

    def assertGoTestNeverStarted(self, run: support.Run, row_id: str) -> None:
        self.assertFalse(os.path.exists(os.path.join(run.run_dir, "rows", row_id, row_id, "test.json")), run.stdout)

    def test_a_planted_race_in_the_event_package_is_red_in_the_event_row(self):
        self.package("event", "racy")
        run = self.run_rows(race_row(EVENT, EVENT_PACKAGE))
        self.assertParityPassed(run, EVENT)
        self.assertEqual(self.failed_lines(run, EVENT)[:1], [f"failed: {RACY_TEST}"])
        self.assertRed(run, EVENT, EVENT, f"exit 1: {RACY_TEST}")

    def test_a_package_in_no_race_row_is_red_in_both_rows_naming_it(self):
        self.package("event")
        self.package("control")
        self.package("extra")
        run = self.run_rows(race_row(EVENT, EVENT_PACKAGE), race_row(RACE, CONTROL_PACKAGE))
        self.assertParityPassed(run, EVENT)
        why = f"{MODULE}/internal/extra: {NO_ROW}"
        for row_id in (EVENT, RACE):
            self.assertEqual(self.failed_lines(run, row_id), [f"failed: {why}"])
            self.assertGoTestNeverStarted(run, row_id)
        self.assertRed(run, EVENT, EVENT, f"exit 1: {why}")
        self.assertRed(run, RACE, RACE, f"exit 1: {why}")

    def test_a_package_in_two_race_rows_is_red_in_both_rows_naming_the_two(self):
        self.package("event")
        self.package("control")
        run = self.run_rows(race_row(EVENT, EVENT_PACKAGE), race_row(RACE, CONTROL_PACKAGE, EVENT_PACKAGE))
        self.assertParityPassed(run, EVENT)
        why = f"{MODULE}/internal/event: {BOTH_ROWS}"
        for row_id in (EVENT, RACE):
            self.assertEqual(self.failed_lines(run, row_id), [f"failed: {why}"])
            self.assertGoTestNeverStarted(run, row_id)
        self.assertRed(run, EVENT, EVENT, f"exit 1: {why}")
        self.assertRed(run, RACE, RACE, f"exit 1: {why}")

    def test_the_clean_control_passes_both_rows(self):
        self.package("event")
        self.package("control")
        run = self.run_rows(race_row(EVENT, EVENT_PACKAGE), race_row(RACE, CONTROL_PACKAGE))
        self.assertParityPassed(run, EVENT)
        self.assertRow(run, "race-event", "race-event", True, "covered 1")
        self.assertRow(run, "race", "race", True, "covered 1")
        self.assertEqual((run.tail(), run.code), (["GATE PASSED", "exit: 0"], 0))
