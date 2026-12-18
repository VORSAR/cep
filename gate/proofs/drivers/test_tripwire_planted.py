"""The metric tripwire row's planted proof (ADR-0015 §3.11).

The world (support.copy_playback_world) holds the gate, the engine with its tests, the corpus's example programs and
gate/tripwire.json; the SPEC.md and conformance baseline it also holds are TestBaseline's, and this row runs the
ceilings test alone. Planted: an outbox ceiling of 0, so the corpus's first output is one over it (a single Advance
emitting past the ceiling); and a ceilings file with no entry for sink-depth (zero-config-is-failure).
"""

import json
import os

from gate.proofs.drivers import support

TRIPWIRE_RED = f"exit 1: {support.PLAYBACK}: TestCorpusHighWaterMarksStayUnderTheirCeilings"


class TripwirePlanted(support.DriverTest):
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
        support.copy_playback_world(self.world)
        self.ceilings(lambda d: d["outbox"].update(ceiling=0))
        run = self.run_row("test", "tripwire")
        record = run.record("test", "tripwire")
        self.assertEqual(record["verdict"], "fail", run.stdout)
        self.assertIn("TestCorpusHighWaterMarksStayUnderTheirCeilings", record["reason"], record)
        self.assertRed(run, "test", "tripwire", TRIPWIRE_RED)  # the exact reason
        self.assertIn("over its blocking ceiling 0", run.row_file("test", "tripwire", "test.json"))

    def test_a_metric_without_a_ceiling_is_red(self):
        support.copy_playback_world(self.world)
        self.ceilings(lambda d: d.pop("sink-depth"))
        run = self.run_row("test", "tripwire")
        record = run.record("test", "tripwire")
        self.assertEqual(record["verdict"], "fail", run.stdout)
        self.assertRed(run, "test", "tripwire", TRIPWIRE_RED)  # the exact reason
        self.assertIn("no ceiling configured for sink-depth", run.row_file("test", "tripwire", "test.json"))
