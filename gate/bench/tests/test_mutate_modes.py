"""mutate.py's other ways to run: --py (a unittest id under the pytests row's shim), a batch file whose entries carry
expectations, --repeat, and the entry points another tool calls (head_commit, run_args, run_one).

The fixture Go module and MutateToolTest, the repository each Go test owns, are support.py's.
"""

import contextlib
import faulthandler
import json
import os
import re
import shutil
import subprocess
import tempfile
import unittest

from gate.bench import mutate
from gate.bench.tests import support
from gate.bench.tests.support import CALC, CAUGHT, FIND, PY_CALC, PY_FIND, PY_TESTS, MutateToolTest

PY_TWO = """\
import sys
import unittest

from pkg import calc


class Two(unittest.TestCase):
    def test_add(self):
        self.assertEqual(calc.add(2, 3), 5)

    def test_weak(self):
        self.assertEqual(calc.add(0, 0), 0)


class Echo(unittest.TestCase):
    def test_add(self):
        self.assertEqual(calc.add(2, 3), 5)

    def test_says_ran_1(self):
        sys.stderr.write("\\nRan 1 test in 0.001s\\n")
"""


def py_repo(case: unittest.TestCase) -> tuple[str, str, dict[str, str]]:
    """The --py fixture world, owned by `case`: a ceiling, a temporary directory holding a committed repository of the
    Python calc package and the pytests row's shim. Returns (tmp, repo, env)."""
    faulthandler.dump_traceback_later(600, exit=True)
    case.addCleanup(faulthandler.cancel_dump_traceback_later)
    tmp = tempfile.TemporaryDirectory()
    case.addCleanup(tmp.cleanup)
    repo = os.path.join(tmp.name, "repo")
    os.mkdir(repo)
    env = support.git_env()
    support.write(
        repo,
        {
            "pkg/__init__.py": "",
            "pkg/calc.py": PY_CALC,
            "pkg/tests/__init__.py": "",
            "pkg/tests/test_calc.py": PY_TESTS,
            "pkg/tests/test_two.py": PY_TWO,
        },
    )
    os.makedirs(os.path.join(repo, "gate", "runner"))
    shutil.copyfile(
        os.path.join(support.REPO, "gate", "runner", "pyshim.py"),
        os.path.join(repo, "gate", "runner", "pyshim.py"),
    )
    support.git(repo, env, "init", "-q")
    support.git(repo, env, "add", "-A")
    support.git(repo, env, "commit", "-q", "-m", "c")
    return tmp.name, repo, env


class PyMode(unittest.TestCase):
    """--py: the unittest id runs under the pytests row's shim in a detached worktree holding the committed plant."""

    def setUp(self) -> None:
        self.tmp, self.repo, self.env = py_repo(self)
        self.before = self.snapshot()
        self.worktrees = self.git("worktree", "list", "--porcelain")
        self.checked_in_the_test = False
        self.addCleanup(self.assertUntouched)

    def git(self, *argv: str) -> str:
        return support.git(self.repo, self.env, *argv)

    def snapshot(self) -> dict[str, tuple[bytes, int]]:
        names = self.git("ls-files").splitlines()
        return {name: support.stamp(os.path.join(self.repo, name)) for name in names}

    def assertUntouched(self) -> None:
        """Every tracked file byte- and mtime-identical, and the worktree list as it was before the run.

        The test of exactly these makes them its own assertions instead: a failing cleanup is a second failure, and
        --py's red is exactly one."""
        if self.checked_in_the_test:
            return
        self.assertEqual(self.snapshot(), self.before, "a tracked file was written")
        self.assertEqual(self.git("worktree", "list", "--porcelain"), self.worktrees, "a worktree was left")

    def mutate(self, *argv: str) -> tuple[int, str]:
        return support.tool("mutate", list(argv), self.repo, self.env, os.path.join(self.tmp, "mutate.stdout"))

    def py(self, test: str, replace: str, *extra: str) -> tuple[int, str]:
        return self.mutate("--py", test, "--file", "pkg/calc.py", "--find", PY_FIND, "--replace", replace, *extra)

    def test_a_caught_python_mutation_is_red_and_a_missed_one_green(self):
        for test, code_want, word in ((CALC + "test_add", 0, "red"), (CALC + "test_weak", 1, "green")):
            with self.subTest(test):
                code, out = self.py(test, "return a - b")
                self.assertEqual(code, code_want, out)
                self.assertEqual(out.splitlines()[-1], f"outcome: {word}", out)
                self.assertIn(f"py: {test}", out)
                self.assertIn("-    return a + b\n+    return a - b\n", out)
                self.assertIn(f"copy: detached worktree at {self.git('rev-parse', 'HEAD')}", out)
                self.assertRegex(out, r"(?m)^python: Python 3\.")

    def test_a_broken_import_a_skip_or_zero_tests_is_invalid(self):
        cases = (
            ("import", CALC + "test_add", "return a +"),
            ("skip", CALC + "test_skips", "return b + a"),
            ("zero", "pkg.tests.test_calc.Empty", "return b + a"),
            ("leak", CALC + "test_fails_and_leaks", "return a - b"),
        )
        # No subTest: each failing subTest is a failure of its own, and --py's red is exactly one failure, so a
        # plant reading every case red must stop this test at its first case.
        for name, test, replace in cases:
            code, out = self.py(test, replace)
            self.assertEqual(code, 1, f"{name}: {out}")
            self.assertEqual(out.splitlines()[-1], "outcome: invalid", f"{name}: {out}")
            self.assertIn(f"report: pyshim: {test}: ", out, name)

    def test_a_test_running_git_ls_files_reads_as_in_the_tree(self):
        test = CALC + "test_lists_tracked_files"
        report = os.path.join(self.tmp, "direct.report")
        shim = os.path.join(self.repo, "gate", "runner", "pyshim.py")
        with open(os.path.join(self.tmp, "direct.stdout"), "wb") as out:
            subprocess.run(
                [support.PY, "-I", "-B", "-X", "dev", "-W", "error", shim, self.repo, test, report],
                cwd=self.repo,
                env=self.env,
                stdin=subprocess.DEVNULL,
                stdout=out,
                stderr=out,
                timeout=120,
            )
        with open(report, encoding="utf-8") as f:
            self.assertEqual(f.read(), f"pyshim: {test}: passed 1 tests\n")  # the outcome in the tree itself
        code, out = self.py(test, "return b + a")
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: green", out)

    def test_a_plant_elsewhere_leaves_git_diff_and_status_clean(self):
        code, out = self.py(CALC + "test_tree_is_clean", "return b + a")
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: green", out)

    def test_a_test_waiting_past_the_timeout_is_timeout(self):
        code, out = self.py(CALC + "test_waits_forever", "return b + a", "--timeout", "5s")
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: timeout", out)

    def test_a_python_patch_is_applied_in_the_copy(self):
        path = os.path.join(self.tmp, "calc.diff")
        with open(path, "w", encoding="utf-8") as f:
            f.write(
                "--- a/pkg/calc.py\n+++ b/pkg/calc.py\n@@ -1,2 +1,2 @@\n def add(a, b):\n"
                "-    return a + b\n+    return a - b\n"
            )
        code, out = self.mutate("--py", CALC + "test_add", "--patch", path)
        self.assertEqual(code, 0, out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)
        self.assertEqual(self.snapshot(), self.before)  # pkg/calc.py untouched

    def test_a_py_run_leaves_the_tree_and_the_worktree_list_as_they_were(self):
        self.checked_in_the_test = True
        code, out = self.py(CALC + "test_add", "return a - b")
        self.assertEqual(code, 0, out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)  # the witness: the plant ran somewhere
        self.assertIn("copy: detached worktree at ", out)
        self.assertEqual(self.snapshot(), self.before)
        self.assertEqual(self.git("worktree", "list", "--porcelain"), self.worktrees)

    def test_a_class_id_running_two_tests_with_one_failure_is_invalid_never_red(self):
        """Red is one test failing alone; unittest's last line here says it ran 2."""
        code, out = self.py("pkg.tests.test_two.Two", "return a - b")
        self.assertIn("report: pyshim: pkg.tests.test_two.Two: failed: 1 failures, 0 errors", out)  # the witness
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: invalid", out)

    def test_a_test_writing_a_ran_1_line_never_forges_a_red(self):
        """The last `Ran N tests in` line is unittest's own: an earlier one written by a test counts for nothing."""
        code, out = self.py("pkg.tests.test_two.Echo", "return a - b")
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: invalid", out)
        self.assertIn("report: pyshim: pkg.tests.test_two.Echo: failed: 1 failures, 0 errors", out)  # the witness

    def test_repeat_with_load_runs_the_py_id_each_time_and_the_hogs_are_gone(self):
        code, out = self.py(CALC + "test_add", "return a - b", "--repeat", "2", "--load")
        self.assertEqual(code, 0, out)
        self.assertEqual(out.splitlines()[-1], "caught 2/2", out)
        self.assertEqual(re.findall(r"(?m)^run \d/2: (\w+)$", out), ["red", "red"], out)
        pids = support.pids_line(out, "load:")
        self.assertGreaterEqual(len(pids), 1, out)  # the witness: hogs ran
        self.assertEqual([p for p in pids if support.alive(p)], [], out)

    def test_a_plain_batch_runs_each_py_entry_in_the_one_worktree(self):
        path = os.path.join(self.tmp, "batch.json")
        entries = [
            {"file": "pkg/calc.py", "find": PY_FIND, "replace": "return a - b", "py": CALC + "test_add"},
            {"file": "pkg/calc.py", "find": PY_FIND, "replace": "return a - b", "py": CALC + "test_weak"},
        ]
        with open(path, "w", encoding="utf-8") as f:
            json.dump(entries, f)
        code, out = self.mutate("--batch", path)
        self.assertEqual(code, 1, out)
        self.assertIn("entry 1: red", out)
        self.assertIn("entry 2: green", out)
        self.assertEqual(out.splitlines()[-1], "counts: red 1, green 1, timeout 0, invalid 0", out)


class Expect(MutateToolTest):
    """--expect: each entry at its old and its new revision, in one worktree per revision reset between entries."""

    def setUp(self) -> None:
        super().setUp()
        self.add_python()
        self.rev1 = self.git("rev-parse", "HEAD")
        tests = os.path.join(self.repo, "m", "m_test.go")
        with open(tests, encoding="utf-8") as f:
            text = f.read()
        weak = '\t\tt.Fatal("Add(0, 0) != 0")\n\t}\n'
        self.assertEqual(text.count(weak), 1)
        with open(tests, "w", encoding="utf-8") as f:
            f.write(text.replace(weak, weak + '\tif Add(2, 3) != 5 {\n\t\tt.Fatal("Add(2, 3) != 5")\n\t}\n'))
        self.git("commit", "-q", "-am", "TestWeak strengthened")
        self.rev2 = self.git("rev-parse", "HEAD")

    def revs(self) -> dict[str, str]:
        return {"old_rev": self.rev1, "new_rev": self.rev2}

    def test_an_entry_off_its_expectation_exits_1_naming_it_and_the_control_reads_the_real_code(self):
        plant = {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestWeak"}
        weak = {"test": "TestWeak", "pkg": "m"}
        path = self.write_batch(
            {"id": "A", **plant, **self.revs(), "expect": {"old": "green", "new": "red"}},
            {"id": "B", **plant, **self.revs(), "expect": {"old": "red", "new": "red"}},
            {"id": "C", "control": True, **weak, **self.revs(), "expect": {"old": "green", "new": "green"}},
            {"id": "D", "control": True, **weak, **self.revs(), "expect": {"old": "red", "new": "green"}},
            {
                "id": "E",
                "file": "pkg/calc.py",
                "find": PY_FIND,
                "replace": "return a - b",
                "old_py": CALC + "test_weak",
                "new_py": CALC + "test_add",
                **self.revs(),
                "expect": {"old": "green", "new": "red"},
            },
        )
        code, out = self.mutate("--expect", path)
        self.assertEqual(code, 1, out)
        old, new = self.rev1[:12], self.rev2[:12]
        self.assertIn(f"entry A new {new}: red (expected red)", out)
        self.assertIn(f"entry C old {old}: green (expected green)", out)  # after A's and B's plants at both revisions
        self.assertIn(f"entry C new {new}: green (expected green)", out)
        self.assertIn(f"entry E old {old}: green (expected green)", out)
        self.assertIn(f"entry E new {new}: red (expected red)", out)
        self.assertEqual(out.splitlines()[-1], "expect: 5 entries, 3 as expected; differing: B, D", out)

    def test_the_old_sides_plant_is_printed_when_it_differs_from_the_new_sides(self):
        weak = 't.Fatal("Add(0, 0) != 0")'
        path = self.write_batch(
            {"id": "A", "file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestWeak", **self.revs()}
            | {"expect": {"old": "green", "new": "red"}},
            {
                "id": "W",
                "file": "m/m_test.go",
                "find": weak,
                "replace": weak.replace("Fatal", "Log"),
                "test": "TestWeak",
            }
            | self.revs()
            | {"expect": {"old": "green", "new": "green"}},
        )
        code, out = self.mutate("--expect", path)
        self.assertEqual(code, 0, out)
        old, new = self.rev1[:12], self.rev2[:12]
        lines = out.splitlines()
        self.assertEqual(lines.count(f"plant at old {old}:"), 1, out)  # W's alone: m/m_test.go differs between them
        self.assertEqual(lines.count(f"plant at new {new}:"), 1, out)
        at_old, at_new = lines.index(f"plant at old {old}:"), lines.index(f"plant at new {new}:")
        self.assertLess(lines.index("entry W"), at_old, out)
        self.assertNotEqual(lines[at_old + 1 : at_new], lines[at_new + 1 : at_new + 1 + at_new - at_old - 1], out)
        self.assertIn('-\t\tt.Fatal("Add(0, 0) != 0")', lines[at_old + 1 : at_new], out)
        self.assertEqual(lines[-1], "expect: 2 entries, 2 as expected; differing: none", out)

    def test_an_entry_without_a_revision_or_naming_an_absent_one_is_refused(self):
        plant = {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestWeak"}
        expect = {"expect": {"old": "green", "new": "red"}}
        cases = (
            ("missing old_rev", {"id": "A", **plant, "new_rev": self.rev2, **expect}, "missing old_rev"),
            (
                "40 zeros",
                {"id": "Z", "control": True, "test": "TestWeak", "pkg": "m", "old_rev": "0" * 40, "new_rev": self.rev2}
                | expect,
                "names no commit",
            ),
            (
                "a 12-hex prefix",
                {"id": "P", **plant, "old_rev": self.rev1[:12], "new_rev": self.rev2, **expect},
                "not a full commit id",
            ),
        )
        for name, spec, fragment in cases:
            with self.subTest(name):
                out = self.refused("--expect", self.write_batch(spec))
                self.assertIn(fragment, out.splitlines()[-1])


class Repeat(MutateToolTest):
    def test_a_deterministic_catch_is_caught_3_of_3_and_the_hogs_are_gone(self):
        code, out = self.single("TestAdd", CAUGHT, "--repeat", "3", "--load")
        self.assertEqual(code, 0, out)
        self.assertEqual(out.splitlines()[-1], "caught 3/3", out)
        self.assertEqual(out.count(": red\n"), 3, out)
        pids = support.pids_line(out, "load:")
        self.assertGreaterEqual(len(pids), 1, out)  # the witness: hogs ran
        self.assertEqual([p for p in pids if support.alive(p)], [], out)

    def test_repeat_without_load_is_refused(self):
        code, out = self.single("TestAdd", CAUGHT, "--repeat", "3")
        self.assertEqual(code, 2, out)


class HeadCommit(unittest.TestCase):
    """head_commit is HEAD's full commit id, the public name nets.py and mutate's own run share."""

    def test_head_commit_is_git_rev_parse_head(self):
        _, repo, env = py_repo(self)
        with contextlib.chdir(repo):
            got = mutate.head_commit()
        self.assertEqual(got, support.git(repo, env, "rev-parse", "HEAD"))
        self.assertRegex(got, r"^[0-9a-f]{40}$")


class RunArgs(unittest.TestCase):
    """run_args holds exactly the fields the run path reads; run_one runs a real entry through it."""

    def test_run_one_through_run_args_runs_a_real_entry(self):
        args = mutate.run_args()
        self.assertEqual(vars(args), {"race": False, "cpu": None})
        spec = {"py": CALC + "test_add", "file": "pkg/calc.py", "find": PY_FIND, "replace": "return a - b"}
        _, repo, _ = py_repo(self)
        with contextlib.chdir(repo), mutate.Worktrees() as trees, tempfile.TemporaryDirectory() as scratch:
            e = mutate.entry(spec, "60s")
            outcome, result, notes = mutate.run_one(e, args, scratch, trees, mutate.head_commit())
        self.assertEqual(outcome, "red", (result, notes))
        self.assertEqual(vars(mutate.run_args(race=True, cpu="4")), {"race": True, "cpu": "4"})


if __name__ == "__main__":
    unittest.main()
