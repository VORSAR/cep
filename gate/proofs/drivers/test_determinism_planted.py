"""The determinism row's planted proof (ADR-0015 §4).

The world holds the gate, the engine with its tests, the corpus's example programs, the conformance baseline and
SPEC.md. Planted: in TestDeterminismGolden's own path, 64 keys written in map iteration order, which no golden can match
(3,000 runs at 64 keys gave 3,000 orders). support.plant_nondeterminism builds that world and plants it, for this
driver and the determinism-macos row's alike. The row fails naming the golden test and only it.
"""

from gate.proofs.drivers import support

PLAYBACK = "github.com/vorsar/cep/internal/playback"


class DeterminismPlanted(support.DriverTest):
    def test_a_map_order_nondeterminism_is_red_against_the_golden(self):
        support.plant_nondeterminism(self)
        run = self.world.run(registry=self.world.registry(support.registry_row("determinism")), tier="T4")
        # The exact reason: TestDeterminismGolden alone is red (a world without SPEC.md and the
        # conformance baseline made TestBaseline red as well, so a bare "fail" proved nothing about the plant).
        self.assertRed(run, "determinism", "determinism", f"exit 1: {PLAYBACK}: TestDeterminismGolden")
        self.assertIn(
            "differs from testdata/determinism.golden", run.row_file("determinism", "determinism", "test.json")
        )
