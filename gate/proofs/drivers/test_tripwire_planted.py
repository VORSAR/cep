"""The metric tripwire row's planted proof (ADR-0015 §3.11).

The world holds the gate, the engine with its tests, the corpus's example programs and gate/tripwire.json. Planted: an
outbox ceiling of 0, so the corpus's first output is one over it (a single Advance emitting past the ceiling); and a
ceilings file with no entry for sink-depth (zero-config-is-failure).
"""

import json
import os

from gate.proofs.drivers import support

PLAYBACK = "github.com/vorsar/cep/internal/playback"
TRIPWIRE_RED = f"exit 1: {PLAYBACK}: TestCorpusHighWaterMarksStayUnderTheirCeilings"


class TripwirePlanted(support.DriverTest):
    def engine_world(self) -> None:
        self.world.copy_gate()
        for rel in ("go.mod", "go.sum", "gate/tripwire.json", "docs/language/SPEC.md"):
            self.world.copy(rel)
        # SPEC.md and conformance/baseline are TestBaseline's; this row runs the ceilings test alone.
        for prefix in ("internal", "docs/language/examples", "conformance/baseline"):
            for rel in self.world.tracked(prefix):
                self.world.copy(rel)

    def ceilings(self, edit) -> None:
        path = os.path.join(self.world.repo, "gate", "tripwire.json")
        with open(path, encoding="utf-8") as f:
            data = json.load(f)
        edit(data)
        self.world.write("gate/tripwire.json", json.dumps(data) + "\n")

    def run_row(self, job: str, row_id: str):
        self.world.commit()
        return self.world.run(registry=self.world.registry(support.registry_row(row_id)), tier="T4")

    def test_an_advance_over_the_outbox_ceiling_is_red(self):
        self.engine_world()
        self.ceilings(lambda d: d["outbox"].update(ceiling=0))
        run = self.run_row("test", "tripwire")
        record = run.record("test", "tripwire")
        self.assertEqual(record["verdict"], "fail", run.stdout)
        self.assertIn("TestCorpusHighWaterMarksStayUnderTheirCeilings", record["reason"], record)
        self.assertRed(run, "test", "tripwire", TRIPWIRE_RED)  # the exact reason
        self.assertIn("over its blocking ceiling 0", run.row_file("test", "tripwire", "test.json"))

    def test_a_metric_without_a_ceiling_is_red(self):
        self.engine_world()
        self.ceilings(lambda d: d.pop("sink-depth"))
        run = self.run_row("test", "tripwire")
        record = run.record("test", "tripwire")
        self.assertEqual(record["verdict"], "fail", run.stdout)
        self.assertRed(run, "test", "tripwire", TRIPWIRE_RED)  # the exact reason
        self.assertIn("no ceiling configured for sink-depth", run.row_file("test", "tripwire", "test.json"))
