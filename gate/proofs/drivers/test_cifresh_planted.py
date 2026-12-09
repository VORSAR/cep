"""The ci-fresh row's planted proofs.

The world holds the gate with its real registry and generator, and the real workflows, which the registry generates
byte for byte (the weekly canary's among them). Planted: a hand edit to one line of
.github/workflows/gate.yml; and, in a second world, nightly.yml never tracked. The ci-fresh row fails naming the
workflow and the fix.
"""

import os

from gate.proofs.drivers import support

GATE_YML = ".github/workflows/gate.yml"
NIGHTLY_YML = ".github/workflows/nightly.yml"
CANARY_YML = ".github/workflows/canary.yml"
ANCHOR = "    runs-on: ubuntu-latest\n"
REGISTRY = "gate/registry.json"
REGENERATE_HINT = "run make ci-workflow"


class CiFreshPlanted(support.DriverTest):
    def run_row(self) -> support.Run:
        self.world.commit()
        return self.world.run(registry=self.world.registry(support.registry_row("ci-fresh")))

    def test_a_hand_edited_workflow_is_red(self):
        self.world.copy_gate()
        self.world.copy(NIGHTLY_YML)
        self.world.copy(CANARY_YML)
        text = support.read_text(os.path.join(support.REPO, GATE_YML))
        self.assertIn(ANCHOR, text, "the plant's anchor moved")
        self.world.track(GATE_YML, text.replace(ANCHOR, "    runs-on: ubuntu-22.04\n", 1))

        run = self.run_row()

        self.assertParityPassed(run, "lint")
        self.assertRed(
            run, "lint", "ci-fresh", f"exit 1: {GATE_YML} is not what {REGISTRY} generates: {REGENERATE_HINT}"
        )

    def test_an_untracked_workflow_is_red(self):
        self.world.copy_gate()
        self.world.copy(GATE_YML)
        self.world.copy(CANARY_YML)

        run = self.run_row()

        self.assertParityPassed(run, "lint")
        self.assertRed(
            run, "lint", "ci-fresh", f"exit 1: {NIGHTLY_YML} is not tracked: {REGENERATE_HINT} and git add it"
        )
