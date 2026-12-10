"""gate/runner/tests/support.py itself: the world GateTest builds and the witness its fixtures report through."""

from gate import wait
from gate.runner.tests import support


class SupportWorld(support.GateTest):
    """support.GateTest's world, run against the real git it configures."""

    def test_a_worlds_git_runs_no_background_maintenance(self):
        # git 2.54's commit starts `git maintenance run --auto --detach`, which outlives the
        # command and its group and writes into .git while the world is being removed. The world turns it off.
        for key, want in (("maintenance.auto", "false"), ("gc.auto", "0")):
            code, out, _ = support.run_tool(["git", "config", "--get", key], self.repo)
            self.assertEqual((code, out.strip()), (0, want.encode()), key)


class Witness(support.GateTest):
    def test_end_of_file_without_start_bytes_is_refused(self):
        # A fixture that never opens its FIFO must not pass on end-of-file.
        w = self.witness("start")
        with self.assertRaises(wait.WaitTimeout):
            w.started(1, cap_s=0)
        with self.assertRaises(AssertionError):
            w.gone()
