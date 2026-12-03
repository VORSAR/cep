"""Race proof (owner, 2026-11-05: the race row pulled forward from S3.2b; ADR-0015 §3.4 "the race step catches a
planted race").

Planted: gate/proofs/internal/racy, two goroutines writing one counter unsynchronised, whose test passes without the
race detector, beside internal/control. The unit row runs both green; the race row, with -race and cgo on for itself,
fails naming the racy test.

The race row here is the real one over the world's whole tree: the real row's packages are the real tree's, which
the world does not hold. The registry is the world's tracked gate/registry.json, which the runner is given and the
race row reads, so the row finds every package of the world in exactly one race row.
"""

import json

from gate.proofs.drivers import support

RACY = "github.com/vorsar/cep/gate/proofs/internal/racy: TestCount"
REGISTRY = "gate/registry.json"
WRAPPER = "gate/runner/rows/race.py"


def whole_tree_race_row() -> dict:
    row = support.registry_row("race")
    command = row["command"][: row["command"].index(WRAPPER) + 1]
    return {**row, "command": [*command, "./..."], "expected_scope": ["go", "./..."]}


class RacePlanted(support.DriverTest):
    def test_the_race_row_catches_a_planted_race_the_unit_row_passes(self):
        self.world.copy_gate()
        self.world.copy_proofs_module("racy", "control")
        doc = {"schema": 1, "rows": [support.UNIT_ROW, whole_tree_race_row()]}
        text = json.dumps(doc, sort_keys=True, ensure_ascii=False, separators=(",", ":")) + "\n"
        registry = self.world.write(REGISTRY, text)
        self.world.commit()

        run = self.world.run(registry=registry, tier="T4")

        self.assertRow(run, "test", "unit", True, "covered 2")
        self.assertRed(run, "race", "race", f"exit 1: {RACY}")
