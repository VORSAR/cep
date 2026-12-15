"""The tree hash in a child: how a failed child is reported, and that a finished hash leaves no live group."""

import errno
import os
import sys
import tempfile
import unittest
from unittest import mock

from gate.runner import proc
from gate.toolchain import manifest, parity

TOOL_DIGEST = "ab" * 32


def a_tool() -> manifest.Tool:
    return manifest.Tool(
        name="go",
        version="1.0",
        command="go",
        path_dir="bin",
        version_argv=("version",),
        version_line="go1.0",
        url="https://example.invalid/go.tar.gz",
        archive_sha256="00" * 32,
        strip="go/",
        exec_sha256={"bin/go": "00" * 32},
        tree_sha256=TOOL_DIGEST,
    )


def refusing_spawn(argv, **_kw):
    raise OSError(errno.EMFILE, "Too many open files")


class TreeChildFailureIsNotADamagedTool(unittest.TestCase):
    """A tree child that cannot start, crashes or is killed is not a damaged tool: `_tree_failure` names how the
    child failed (with the first line of its stderr when it wrote one), never `go: tree differs: run make clean-tools
    tools`, whose advice (re-download every tool) cannot help. The cap has its own reason for the same cause: a slow
    disk is not a damaged tool either."""

    def setUp(self) -> None:
        self.dir = tempfile.TemporaryDirectory(prefix="bk-s11c3-")
        self.addCleanup(self.dir.cleanup)
        self.home = os.path.join(self.dir.name, "home")
        os.makedirs(self.home)
        self.scratch = os.path.join(self.dir.name, "scratch")
        os.makedirs(self.scratch)

    def reason(self, spawn, argv) -> str | None:
        tree = parity.TreeHashContext(spawn=spawn, env={"PATH": os.defpath}, scratch=self.scratch)
        with mock.patch.object(parity, "TREE_CHILD", parity.TREE_CHILD if argv is None else tuple(argv)):
            return parity._tree_failure(a_tool(), self.home, tree)

    def test_a_child_that_cannot_start_is_not_a_damaged_tool(self):
        got = self.reason(refusing_spawn, None)
        self.assertEqual(got, "go: tree hash could not start: [Errno 24] Too many open files")

    def test_a_child_that_crashes_is_not_a_damaged_tool(self):
        got = self.reason(parity.popen, (sys.executable, "-I", "-B", "-c", "raise RuntimeError('the hasher broke')"))
        self.assertEqual(got, "go: tree hash failed (exit 1): Traceback (most recent call last):")

    def test_a_child_killed_by_a_signal_is_not_a_damaged_tool(self):
        got = self.reason(
            parity.popen, (sys.executable, "-I", "-B", "-c", "import os, signal; os.kill(os.getpid(), signal.SIGKILL)")
        )
        self.assertEqual(got, "go: tree hash failed (exit -9)")


class FinishedTreeHashLeavesNoLiveGroup(unittest.TestCase):
    """After a tree hash finishes, the parity Group no longer names the reaped child's process group, so a later stop
    cannot TERM, probe or KILL a group the kernel may have handed to another process. `tree_digest` reaps with a capped
    `proc.wait` (never `Group.reap`, which has no cap); the Group forgets a leader once any wait has reaped it, so the
    pid-reuse window is the instant of reap's probe, not the time until the next spawn."""

    def test_the_group_forgets_a_reaped_tree_child(self):
        with tempfile.TemporaryDirectory(prefix="bk-s11c3-") as d:
            home = os.path.join(d, "home")
            os.makedirs(home)
            group = proc.Group()
            got = parity.tree_digest(
                home,
                spawn=group.spawn,
                argv=(
                    sys.executable,
                    "-I",
                    "-B",
                    "-c",
                    f"print({home!r}); print({TOOL_DIGEST!r}); print({TOOL_DIGEST!r})",
                ),
                env={"PATH": os.defpath},
                scratch=d,
            )
            self.assertEqual(got.digest, TOOL_DIGEST)
            self.assertIsNone(
                group._pgid, "BK-L2: the parity group still names the reaped tree child's pid as its live group"
            )


if __name__ == "__main__":
    unittest.main()
