"""The determinism row's planted proof (ADR-0015 §4).

The world holds the gate, the engine with its tests, the corpus's example programs, the conformance baseline and
SPEC.md. Planted: in TestDeterminismGolden's own path, 64 keys written in map iteration order, which no golden can match
(3,000 runs at 64 keys gave 3,000 orders). The row fails naming the golden test and only it.
"""

import os

from gate.proofs.drivers import support

CORPUS_TEST = "internal/playback/rule_corpus_helpers_test.go"
PLANT_SWITCH = "const plantNondeterminism = false"
PLANTED = "const plantNondeterminism = true"
PLAYBACK = "github.com/vorsar/cep/internal/playback"


class DeterminismPlanted(support.DriverTest):
    def engine_world(self) -> None:
        self.world.copy_gate()
        for rel in ("go.mod", "go.sum", "gate/tripwire.json", "docs/language/SPEC.md"):
            self.world.copy(rel)
        # SPEC.md and the baselines let the row's other test, TestBaseline, pass beside the plant.
        for prefix in ("internal", "docs/language/examples", "conformance/baseline"):
            for rel in self.world.tracked(prefix):
                self.world.copy(rel)

    def test_a_map_order_nondeterminism_is_red_against_the_golden(self):
        self.engine_world()
        path = os.path.join(self.world.repo, CORPUS_TEST)
        text = support.read_text(path)
        self.assertEqual(text.count(PLANT_SWITCH), 1, "the plant's anchor moved")
        self.world.write(CORPUS_TEST, text.replace(PLANT_SWITCH, PLANTED))
        self.world.commit()
        run = self.world.run(registry=self.world.registry(support.registry_row("determinism")), tier="T4")
        # The exact reason: TestDeterminismGolden alone is red (a world without SPEC.md and the
        # conformance baseline made TestBaseline red as well, so a bare "fail" proved nothing about the plant).
        self.assertRed(run, "determinism", "determinism", f"exit 1: {PLAYBACK}: TestDeterminismGolden")
        self.assertIn(
            "differs from testdata/determinism.golden", run.row_file("determinism", "determinism", "test.json")
        )
