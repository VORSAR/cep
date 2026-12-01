"""testlist: the Go and Python test ids of two revisions compared (S1.1c-12 design note §4)."""

import faulthandler
import os
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

from gate.bench import testlist
from gate.bench.tests.support import GIT_ENV, REPO, git_env

CAP_S = 300.0  # two cold `go test -list` builds of a two-package module, two worktrees, one Python listing each

BEFORE = ["go:example.com/a.TestA", "go:example.com/a.TestB", "py:gate.x.tests.test_x.X.test_one"]


class Core(unittest.TestCase):
    def test_equal_lists_exit_0(self):
        removed, added = testlist.diff_ids(BEFORE, list(reversed(BEFORE)))
        self.assertEqual((removed, added), ([], []))
        self.assertEqual(
            testlist.comparison_verdict(removed, added, 2, 1), (0, ["testlist: 2 Go and 1 Python tests equal"])
        )

    def test_renamed_test_is_named(self):
        after = ["go:example.com/a.TestA", "go:example.com/a.TestRenamed", "py:gate.x.tests.test_x.X.test_one"]
        removed, added = testlist.diff_ids(BEFORE, after)
        self.assertEqual((removed, added), (["go:example.com/a.TestB"], ["go:example.com/a.TestRenamed"]))
        self.assertEqual(
            testlist.comparison_verdict(removed, added, 2, 1),
            (1, ["testlist: - go:example.com/a.TestB", "testlist: + go:example.com/a.TestRenamed"]),
        )

    def test_added_test_is_named(self):
        after = [*BEFORE, "py:gate.x.tests.test_x.X.test_two", "go:example.com/a.TestC"]
        removed, added = testlist.diff_ids(BEFORE, after)
        self.assertEqual((removed, added), ([], ["go:example.com/a.TestC", "py:gate.x.tests.test_x.X.test_two"]))
        self.assertEqual(
            testlist.comparison_verdict(removed, added, 3, 2),
            (1, ["testlist: + go:example.com/a.TestC", "testlist: + py:gate.x.tests.test_x.X.test_two"]),
        )

    def test_removed_test_is_named(self):
        removed, added = testlist.diff_ids(BEFORE, ["go:example.com/a.TestB"])
        self.assertEqual((removed, added), (["go:example.com/a.TestA", "py:gate.x.tests.test_x.X.test_one"], []))
        self.assertEqual(
            testlist.comparison_verdict(removed, added, 1, 0),
            (1, ["testlist: - go:example.com/a.TestA", "testlist: - py:gate.x.tests.test_x.X.test_one"]),
        )

    def test_a_doubled_id_is_a_difference(self):
        # A test module that imports another's TestCase lists its ids twice; one fewer copy runs it once fewer.
        removed, added = testlist.diff_ids([*BEFORE, BEFORE[2]], BEFORE)
        self.assertEqual((removed, added), ([BEFORE[2]], []))


class GoList(unittest.TestCase):
    def test_names_belong_to_the_next_ok_line(self):
        text = (
            "TestB\nTestA\nExampleC\n"
            "ok  \texample.com/a\t0.012s\n"
            "?   \texample.com/b\t[no test files]\n"
            "FuzzD\n"
            "ok  \texample.com/c\t(cached)\n"
        )
        self.assertEqual(
            testlist.parse_go_list(text),
            ["go:example.com/a.TestB", "go:example.com/a.TestA", "go:example.com/a.ExampleC", "go:example.com/c.FuzzD"],
        )

    def test_unparsable_line_is_refused(self):
        with self.assertRaisesRegex(testlist.Failure, r"unparsable line 2: 'FAIL\\texample.com/a \[build failed\]'"):
            testlist.parse_go_list("TestA\nFAIL\texample.com/a [build failed]\n")

    def test_names_with_no_ok_line_are_refused(self):
        with self.assertRaisesRegex(testlist.Failure, r"TestA has no ok line"):
            testlist.parse_go_list("ok  \texample.com/a\t0.1s\nTestA\n")

    def test_names_before_a_no_test_files_line_are_refused(self):
        with self.assertRaisesRegex(testlist.Failure, r"line 2: TestA before a package with no test files"):
            testlist.parse_go_list("TestA\n?   \texample.com/b\t[no test files]\n")


MODULE = "module example.com/t\n\ngo 1.22\n"
PROOFS = "module example.com/t/gate/proofs\n\ngo 1.22\n"
A_TEST = 'package a\n\nimport "testing"\n\nfunc TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) {}\n'
P_TEST = 'package p\n\nimport "testing"\n\nfunc TestP(t *testing.T) {}\n'
PY_TEST = "import unittest\n\n\nclass X(unittest.TestCase):\n    def test_one(self):\n        pass\n"


class Adapter(unittest.TestCase):
    def setUp(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = os.path.join(tmp.name, "repo")
        self.env = git_env()
        files = {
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
        for name, text in files.items():
            self.write(name, text)
        self.git("init", "-q", "-b", "main")
        self.commit("good")
        self.good = self.git("rev-parse", "HEAD").strip()

    def write(self, name: str, text: str) -> None:
        path = os.path.join(self.repo, name)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)

    def git(self, *argv: str) -> str:
        with tempfile.TemporaryFile() as out:
            subprocess.run(
                ["git", *argv], cwd=self.repo, env=self.env, stdin=subprocess.DEVNULL, stdout=out, check=True
            )
            out.seek(0)
            return out.read().decode("utf-8", errors="replace")

    def commit(self, message: str) -> None:
        self.git("add", "-A")
        self.git("-c", "core.hooksPath=/dev/null", "commit", "-q", "-m", message)

    def run_testlist(self, *revs: str) -> tuple[int, str]:
        script = os.path.join(REPO, "gate", "bench", "testlist.py")
        with tempfile.TemporaryFile() as out:
            code = subprocess.run(
                [sys.executable, "-I", "-B", script, *revs],
                cwd=self.repo,
                env=self.env,
                stdin=subprocess.DEVNULL,
                stdout=out,
                stderr=subprocess.STDOUT,
                timeout=CAP_S,
            ).returncode
            out.seek(0)
            return code, out.read().decode("utf-8", errors="replace")

    def test_equal_revisions_list_both_languages(self):
        # The positive witness for the refusal below: the same module lists every id at a building revision.
        self.assertEqual(self.run_testlist(self.good, self.good), (0, "testlist: 3 Go and 1 Python tests equal\n"))

    def test_package_that_does_not_build_exits_2(self):
        self.write("a/a.go", 'package a\n\nfunc broken() int { return "no" }\n')
        self.commit("broken")
        code, out = self.run_testlist(self.good, "HEAD")
        self.assertEqual(code, 2, out)
        self.assertRegex(out, r"^testlist: go test -list at HEAD: exit 1\b")
        self.assertEqual(self.git("worktree", "list", "--porcelain").count("worktree "), 1)  # none left behind


if __name__ == "__main__":
    unittest.main()


class OuterRepositoryTest(unittest.TestCase):
    """PR 1 review WQ2-1: a test's git commands run in its own temporary repo; GIT_DIR or GIT_INDEX_FILE inherited
    from a hook, a rebase or a shell must not point them at another repository."""

    def test_an_inherited_git_dir_is_never_written(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            sentinel = os.path.join(tmp, "sentinel")
            clean = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")} | GIT_ENV
            subprocess.run(["git", "init", "-q", "-b", "main", sentinel], env=clean, check=True)
            outer = {
                "GIT_DIR": os.path.join(sentinel, ".git"),
                "GIT_INDEX_FILE": os.path.join(sentinel, ".git", "index"),
            }
            with mock.patch.dict(os.environ, outer):
                case = Adapter("test_equal_revisions_list_both_languages")
                try:
                    case.setUp()
                except subprocess.CalledProcessError:
                    pass
                finally:
                    case.doCleanups()
            log = subprocess.run(
                ["git", "-C", sentinel, "log", "--all", "--oneline"], env=clean, capture_output=True, text=True
            )
            self.assertEqual(log.stdout, "")
            status = subprocess.run(
                ["git", "-C", sentinel, "status", "--porcelain"], env=clean, capture_output=True, text=True
            )
            self.assertEqual(status.stdout, "")
