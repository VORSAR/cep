"""The race-stress-root row's planted proof and its green twin. Each copies one of the proofs module's packages to the
world's root, the one package the row names (the world's root holds go.mod and no other Go file, so the copied package
is the root package), and runs the real race-stress-root row over it at the nightly tier.

Planted: the race row's own racy package (gate/proofs/internal/racy, two goroutines writing one counter unsynchronised;
its test passes without the race detector). The row fails naming the racy test, and go ran that test 20 times: the row's
--repeat=20 reached go.

Green: the coverage proofs' good package (gate/proofs/internal/control, one pure function and its test, with no
goroutine and no shared state, so no race). The row passes, and go ran its test 20 times: the green is the race
detector's judgement of 20 runs, not a run that never reached go.
"""

import json

from gate.proofs.drivers import support

ROW = "race-stress-root"
REASON = "exit 1: github.com/vorsar/cep/gate/proofs: TestCount"


class RaceStressRootPlanted(support.DriverTest):
    def run_over(self, package: str) -> support.Run:
        """The real row at the nightly tier, over gate/proofs/internal/<package>'s two files in the row's package."""
        self.world.copy_gate()
        self.world.copy_proofs_module()
        for name in (f"{package}.go", f"{package}_test.go"):
            self.world.copy(f"gate/proofs/internal/{package}/{name}", name)
        self.world.commit()
        return self.world.run(registry=self.world.registry(support.registry_row(ROW)), tier="nightly")

    def assertRanTwentyTimes(self, run: support.Run, test: str) -> None:
        events = [json.loads(line) for line in run.row_file(ROW, ROW, "test.json").splitlines()]
        runs = [e for e in events if e.get("Action") == "run" and e.get("Test") == test]
        self.assertEqual(len(runs), 20, "the row's --repeat=20 did not reach go test's -count")

    def test_the_race_stress_root_row_catches_a_planted_race_in_the_root_package(self):
        run = self.run_over("racy")

        self.assertParityPassed(run, ROW)
        self.assertRed(run, ROW, ROW, REASON)
        self.assertRanTwentyTimes(run, "TestCount")

    def test_the_race_stress_root_row_passes_a_race_free_root_package(self):
        run = self.run_over("control")

        self.assertParityPassed(run, ROW)
        self.assertRow(run, "race-stress-root", "race-stress-root", True, "covered 1")
        self.assertEqual(run.tail(), ["GATE PASSED", "exit: 0"], run.stdout)
        self.assertRanTwentyTimes(run, "TestSign")
