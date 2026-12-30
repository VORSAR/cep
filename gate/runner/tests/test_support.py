"""gate/runner/tests/support.py itself: the world GateTest builds and the witness its fixtures report through."""

import os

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

    def test_a_process_still_there_at_the_cap_fails_with_the_callers_message(self):
        w = self.witness("start")
        holder = os.open(w.path, os.O_WRONLY)
        self.addCleanup(os.close, holder)
        os.write(holder, b"s")
        w.started(1)
        with self.assertRaisesRegex(wait.WaitTimeout, "every process holding .*/start to be gone"):
            w.gone(cap_s=0)
        with self.assertRaisesRegex(AssertionError, "^the holder outlived the row$"):
            w.gone(cap_s=0, message="the holder outlived the row")
