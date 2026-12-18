"""The determinism-macos row's planted proof.

The row runs the determinism row's command on the second OS (macOS), so it is planted as that row's proof plants
it (test_determinism_planted.py), through the same support.plant_nondeterminism: in TestDeterminismGolden's own path,
64 keys written in map iteration order, which no golden can match. The world holds the gate, the engine with its tests,
the corpus's example programs, the conformance baseline and SPEC.md, so the row's other test, TestBaseline, passes
beside the plant. Run through the real determinism-macos row at T4, the row fails naming the golden test and only it.
"""

from gate.proofs.drivers import support

PACKAGE = "github.com/vorsar/cep/internal/playback"
REASON = f"exit 1: {PACKAGE}: TestDeterminismGolden"
FAILED = [f"failed: {PACKAGE}: TestDeterminismGolden", f"failed: {PACKAGE}: package failed", "failed: go test exit 1"]


class DeterminismMacosPlanted(support.DriverTest):
    def test_a_map_order_nondeterminism_is_red_against_the_golden(self):
        support.plant_nondeterminism(self)

        run = self.world.run(registry=self.world.registry(support.registry_row("determinism-macos")), tier="T4")

        self.assertParityPassed(run, "determinism-macos")
        self.assertRed(run, "determinism-macos", "determinism-macos", REASON)
        out = run.row_stdout("determinism-macos", "determinism-macos")
        self.assertEqual([line for line in out.split("\n") if line.startswith("failed: ")], FAILED, out)
        self.assertIn(
            "differs from testdata/determinism.golden",
            run.row_file("determinism-macos", "determinism-macos", "test.json"),
        )
