"""testlist.py run on a commit of a temporary repository, as a commit that moves or renames tests runs it: a commit that
changes product code only keeps every Go and Python test and passes, and a commit that drops one Go test and one
Python test names each. The expected lines are the tool's texts, counted by hand for these files: the before side
lists TestA and TestB in the root module, TestP in the gate/proofs module, and X.test_one and X.test_two."""

import faulthandler
import os
import subprocess
import sys
import tempfile
import unittest

from gate.bench.tests.support import REPO, git_env, write

CAP_S = 300.0  # four cold `go test -list` builds of two modules, two worktrees, one Python listing each
TESTLIST = os.path.join(REPO, "gate", "bench", "testlist.py")

MODULE = "module example.com/t\n\ngo 1.22\n"
PROOFS = "module example.com/t/gate/proofs\n\ngo 1.22\n"
A_TEST = 'package a\n\nimport "testing"\n\nfunc TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) {}\n'
P_TEST = 'package p\n\nimport "testing"\n\nfunc TestP(t *testing.T) {}\n'
PY_TEST = (
    "import unittest\n\n\nclass X(unittest.TestCase):\n    def test_one(self):\n        pass\n\n"
    "    def test_two(self):\n        pass\n"
)
BEFORE = {
    "go.mod": MODULE,
    "a/a.go": "package a\n",
    "a/a_test.go": A_TEST,
    "gate/proofs/go.mod": PROOFS,
    "gate/proofs/p/p_test.go": P_TEST,
    "gate/__init__.py": "",
    "gate/x/__init__.py": "",
    "gate/x/tests/__init__.py": "",
    "gate/x/tests/test_x.py": PY_TEST,
}


class CommitTest(unittest.TestCase):
    """Each test commits the before side and one change after it in a repository of its own, then runs the tool from
    this tree on the two commits with the repository as its working directory."""

    def setUp(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        tmp = tempfile.TemporaryDirectory(prefix="testlist-commits-")
        self.addCleanup(tmp.cleanup)
        self.repo = os.path.join(tmp.name, "repo")
        self.env = git_env()
        os.makedirs(self.repo)
        self.git("init", "-q", "-b", "main")

    def git(self, *argv: str) -> str:
        with tempfile.TemporaryFile() as out:
            subprocess.run(
                ["git", *argv], cwd=self.repo, env=self.env, stdin=subprocess.DEVNULL, stdout=out, check=True
            )
            out.seek(0)
            return out.read().decode("utf-8", errors="replace")

    def commit(self, files: dict[str, str]) -> str:
        """Write files (relative path to text), commit every change, and return the commit's hash."""
        write(self.repo, files)
        self.git("add", "-A")
        self.git("-c", "core.hooksPath=/dev/null", "commit", "-q", "-m", "change")
        return self.git("rev-parse", "HEAD").strip()

    def run_testlist(self, a_test: str, py_test: str) -> tuple[int, str, str]:
        """The tool's exit code, stdout and stderr on the before side and a commit that changes a/a.go's product code
        and writes a_test and py_test in place of a/a_test.go and test_x.py."""
        before = self.commit(BEFORE)
        after = self.commit(
            {
                "a/a.go": "package a\n\nfunc A() int { return 1 }\n",
                "a/a_test.go": a_test,
                "gate/x/tests/test_x.py": py_test,
            }
        )
        with tempfile.TemporaryFile() as out, tempfile.TemporaryFile() as err:
            code = subprocess.run(
                [sys.executable, "-I", "-B", TESTLIST, before, after],
                cwd=self.repo,
                env=self.env,
                stdin=subprocess.DEVNULL,
                stdout=out,
                stderr=err,
                timeout=CAP_S,
            ).returncode
            out.seek(0)
            err.seek(0)
            return code, out.read().decode("utf-8", errors="replace"), err.read().decode("utf-8", errors="replace")

    def test_a_commit_that_keeps_every_test_exit_0(self):
        self.assertEqual(self.run_testlist(A_TEST, PY_TEST), (0, "testlist: 3 Go and 2 Python tests equal\n", ""))

    def test_a_commit_that_drops_a_go_and_a_python_test_names_each_exit_1(self):
        a_test = A_TEST.replace("\n\nfunc TestB(t *testing.T) {}\n", "\n")
        py_test = PY_TEST.replace("\n\n    def test_two(self):\n        pass\n", "\n")
        want = "testlist: - go:example.com/t/a.TestB\ntestlist: - py:gate.x.tests.test_x.X.test_two\n"
        self.assertEqual(self.run_testlist(a_test, py_test), (1, want, ""))


if __name__ == "__main__":
    unittest.main()
