"""The real pytests and pyfloor wrappers (design note §5; plan check C10; design-QA counter-example 14)."""

import os
import shutil
import signal
import sys
from unittest import mock

from gate.runner import rows
from gate.runner.tests import support

ROWS = os.path.join(support.GATE, "runner", "rows")
GOOD = "import unittest\n\n\nclass T(unittest.TestCase):\n    def test_a(self):\n        self.assertTrue(True)\n"
SKIP = "import unittest\n\n\n@unittest.skip('x')\nclass T(unittest.TestCase):\n    def test_a(self):\n        pass\n"
TESTS = ("git", ":(glob)gate/**/test_*.py", ":(glob,exclude)gate/proofs/**")


def wrapper(name):
    return (sys.executable, "-I", "-B", "-X", "utf8", os.path.join(ROWS, f"{name}.py"), "{files}")


class Base(support.GateTest):
    def setUp(self):
        super().setUp()
        self.toolchain.dirs = [os.path.dirname(sys.executable), support.tool_bin("python-floor")]
        self.track("gate/__init__.py", "")
        self.track("gate/x/__init__.py", "")

    def pytests(self):
        self.run_rows([self.row("pytests", command=wrapper("pytests"), expected_scope=TESTS, job="test")])
        return self.reason("pytests", "test")

    def out(self):
        return self.row_file("test", "pytests", "stdout").decode()


class Pytests(Base):
    def test_every_tracked_module_runs(self):
        self.track("gate/x/test_a.py", GOOD)
        self.track("gate/x/test_b.py", GOOD)
        self.assertEqual(self.pytests(), "covered 2")

    def test_a_top_level_gate_module_is_in_scope_and_runs(self):
        # design-QA counter-example 14, as the `:(glob)` fix leaves it: this file now runs, so its failure is seen.
        self.track("gate/test_top.py", GOOD.replace("assertTrue(True)", "fail('x')"))
        self.track("gate/x/test_a.py", GOOD)
        self.assertEqual(
            self.pytests(), "exit 1: gate/test_top.py: pyshim: gate.test_top: failed: 1 failures, 0 errors"
        )

    def test_proofs_are_outside_this_row(self):
        self.track("gate/x/test_a.py", GOOD)
        self.track("gate/proofs/__init__.py", "")
        self.track("gate/proofs/drivers/__init__.py", "")
        self.track("gate/proofs/drivers/test_d.py", "raise SystemExit('never imported here')\n")
        self.assertEqual(self.pytests(), "covered 1")

    def test_a_module_that_fails_to_import_is_named(self):
        # C10 (d).
        self.track("gate/x/test_a.py", GOOD)
        self.track("gate/x/test_bad.py", "import no_such_module_xyz\n")
        want = "exit 1: gate/x/test_bad.py: pyshim: gate.x.test_bad: import error; failed: 0 failures, 1 errors"
        self.assertEqual(self.pytests(), want)
        self.assertIn("gate/x/test_bad.py", self.out())
        self.assertIn("import error", self.out())

    def test_a_module_whose_tests_all_skip_is_named(self):
        # C10 (c).
        self.track("gate/x/test_a.py", GOOD)
        self.track("gate/x/test_skip.py", SKIP)
        self.assertEqual(self.pytests(), "exit 1: gate/x/test_skip.py: pyshim: gate.x.test_skip: skipped: 1")
        self.assertIn("gate/x/test_skip.py", self.out())
        self.assertIn("skipped", self.out())

    def test_a_module_with_no_tests_is_named(self):
        self.track("gate/x/test_a.py", GOOD)
        self.track("gate/x/test_none.py", "x = 1\n")
        self.assertEqual(self.pytests(), "exit 1: gate/x/test_none.py: pyshim: gate.x.test_none: ran 0 tests")
        self.assertIn("gate/x/test_none.py", self.out())
        self.assertIn("ran 0 tests", self.out())

    def test_a_module_that_exits_0_at_import_never_passes(self):
        # Exit 0 alone proves nothing: a module can end the process before a single test runs.
        self.track("gate/x/test_a.py", GOOD)
        self.track("gate/x/test_exit.py", "import sys\n\nsys.exit(0)\n")
        self.track("gate/x/test_hard.py", "import os\n\nos._exit(0)\n")
        self.assertEqual(self.pytests(), "exit 1: gate/x/test_exit.py: pyshim: gate.x.test_exit: import error")
        self.assertIn("gate/x/test_exit.py", self.out())
        self.assertIn("gate/x/test_hard.py", self.out())

    def test_a_module_in_a_directory_without_init_is_named(self):
        # C10 (a): namespace packages would import it silently, and the layout rule would be gone.
        self.track("gate/x/test_a.py", GOOD)
        self.track("gate/noinit/test_b.py", GOOD)
        self.assertEqual(self.pytests(), "exit 1: gate/noinit/test_b.py: gate/noinit/__init__.py is missing")
        self.assertIn("gate/noinit/test_b.py", self.out())
        self.assertIn("__init__.py", self.out())

    def test_a_tracked_misnamed_module_is_named(self):
        # C10 (b), design-QA counter-example 14.
        self.track("gate/x/test_a.py", GOOD)
        self.track("gate/x/runner_test.py", GOOD)
        self.assertEqual(self.pytests(), "exit 1: gate/x/runner_test.py: misnamed: test modules are test_*.py")

    def test_an_untracked_misnamed_module_is_named(self):
        self.track("gate/x/test_a.py", GOOD)
        self.write("gate/x/other_test.py", GOOD)
        self.assertEqual(self.pytests(), "exit 1: gate/x/other_test.py: misnamed: test modules are test_*.py")

    def test_an_untracked_test_module_is_named(self):
        self.track("gate/x/test_a.py", GOOD)
        self.write("gate/x/test_new.py", GOOD)
        self.assertEqual(self.pytests(), "exit 1: gate/x/test_new.py: untracked, so it never runs: git add it")

    def test_a_stray_file_under_tests_is_named(self):
        self.track("gate/tests/__init__.py", "")
        self.track("gate/tests/support.py", "")
        self.track("gate/tests/test_a.py", GOOD)
        self.track("gate/tests/helpers.py", "x = 1\n")
        want = "gate/tests/helpers.py: not a test module: a tests directory holds test_*.py, __init__.py and support.py"
        self.assertEqual(self.pytests(), f"exit 1: {want}")
        out = self.out()
        self.assertIn("gate/tests/helpers.py", out)
        self.assertNotIn("gate/tests/support.py", out)

    def test_a_dotted_directory_under_gate_is_named_by_the_walk(self):
        # QB10 (S1.1c-3 design §3.5; DQ-S13): the walk of gate/ judges every Python file, tracked or not, in or out
        # of this row's scope; `gate/a.b/helper.py` is neither a test module nor in the scope, so only the walk sees it.
        self.track("gate/x/test_a.py", GOOD)
        self.track("gate/a.b/helper.py", "x = 1\n")
        self.assertEqual(self.pytests(), "exit 1: gate/a.b: a dotted directory under gate/ can never be imported")
        self.assertIn("gate/a.b: a dotted directory under gate/ can never be imported", self.out())

    def test_the_named_helpers_under_tests_are_allowed(self):
        self.track("gate/tests/__init__.py", "")
        self.track("gate/tests/support.py", "x = 1\n")
        self.track("gate/tests/test_a.py", GOOD)
        self.assertEqual(self.pytests(), "covered 1")

    def test_a_row_narrowed_by_one_module_is_red(self):
        # plan check P5: the count is what ran, so a list one short is red, naming both numbers.
        self.track("gate/x/test_a.py", GOOD)
        self.track("gate/x/test_b.py", GOOD)
        short = os.path.join(self.root, "short.nul")
        with open(short, "wb") as f:
            f.write(b"gate/x/test_a.py\0")
        command = (*wrapper("pytests")[:-1], short)
        self.run_rows([self.row("pytests", command=command, expected_scope=TESTS, job="test")])
        self.assertEqual(self.reason("pytests", "test"), "covered 1 ≠ expected 2")

    def test_each_module_runs_in_its_own_process(self):
        # Module state does not leak: a global set by one module is unset in the other.
        body = GOOD.replace("assertTrue(True)", "assertNotIn('marker', vars(__import__('builtins')))")
        setter = "import builtins\n\nbuiltins.marker = 1\n" + GOOD
        self.track("gate/x/test_a.py", setter)
        self.track("gate/x/test_b.py", body)
        self.assertEqual(self.pytests(), "covered 2")

    def test_the_tests_run_under_the_pinned_interpreter(self):
        body = GOOD.replace("assertTrue(True)", "assertEqual(__import__('sys').version_info[:2], (3, 15))")
        self.track("gate/x/test_a.py", body)
        self.assertEqual(self.pytests(), "covered 1")

    def test_the_tests_run_with_warnings_as_errors(self):
        body = GOOD.replace("assertTrue(True)", "assertIn('error', __import__('sys').warnoptions)")
        self.track("gate/x/test_a.py", body)
        self.assertEqual(self.pytests(), "covered 1")


class Wrappers(Base):
    def test_the_watchdog_reaches_a_module_the_wrapper_started(self):
        # A wrapper's children stay in its process group: in a session of their own they would outlive the row.
        self.check_the_watchdog_reaches_a_module_the_wrapper_started("")

    def test_the_watchdog_reaches_a_module_whose_term_a_thread_takes(self):
        # Only the watchdog's timer fires here, never the grace's: the row ends only if the module ends on the TERM,
        # by the shim's handler. A wait in pause() sleeps through a TERM taken just before it, and the row never
        # ends. Forced, not left to timing: a thread of the module takes every TERM.
        self.check_the_watchdog_reaches_a_module_the_wrapper_started(support.thread_taking_signal_code("SIGTERM"))

    def check_the_watchdog_reaches_a_module_the_wrapper_started(self, prelude: str) -> None:
        w = self.witness("start")
        hold = f"__import__('os').write(__import__('os').open({w.path!r}, 1), b's')\n        wait_for_signal_handlers()"
        module = prelude + support.SIGNAL_HANDLER_WAIT_CODE + GOOD.replace("self.assertTrue(True)", hold)
        self.track("gate/x/test_a.py", module)
        h = self.start([self.row("pytests", command=wrapper("pytests"), expected_scope=TESTS, job="test")])
        w.started(1)
        self.timers.expect("watchdog:test/pytests").fire()
        h.join()
        self.assertEqual(self.reason("pytests", "test"), "timeout after 60s")
        w.gone()

    def test_a_wrapper_starts_with_sigchld_at_its_default(self):
        # An ignored SIGCHLD survives exec. A real signal handler stands in for it: only this file's sibling may
        # name the ignore disposition, and any non-default value proves the reset ran.
        self.addCleanup(signal.signal, signal.SIGCHLD, signal.getsignal(signal.SIGCHLD))
        signal.signal(signal.SIGCHLD, lambda signum, frame: None)
        with mock.patch.dict(os.environ, GATE_ROW_DIR=self.root):
            self.assertEqual(rows.start(), self.root)
        self.assertEqual(signal.getsignal(signal.SIGCHLD), signal.SIG_DFL)


class Pyfloor(Base):
    def pyfloor(self, *paths):
        self.run_rows([self.row("pyfloor", command=wrapper("pyfloor"), expected_scope=("git", *paths), job="lint")])
        return self.reason("pyfloor")

    def test_the_modules_run_under_the_floor(self):
        body = GOOD.replace("assertTrue(True)", "assertEqual(__import__('sys').version_info[:2], (3, 12))")
        self.track("gate/x/test_a.py", body)
        self.track("gate/x/test_b.py", body)
        self.assertEqual(self.pyfloor("gate/x/test_a.py", "gate/x/test_b.py"), "covered 2")

    def test_only_the_listed_modules_run(self):
        self.track("gate/x/test_a.py", GOOD)
        self.track("gate/x/test_other.py", "raise SystemExit('not listed')\n")
        self.assertEqual(self.pyfloor("gate/x/test_a.py"), "covered 1")

    def test_syntax_newer_than_the_floor_is_red(self):
        # 3.14's unparenthesised except, design note §8 test_pyfloor.
        body = GOOD.replace(
            "self.assertTrue(True)", "try:\n            pass\n        except ValueError, TypeError:\n            pass"
        )
        self.track("gate/x/test_a.py", body)
        self.assertEqual(
            self.pyfloor("gate/x/test_a.py"), "exit 1: gate/x/test_a.py: pyshim: gate.x.test_a: import error"
        )

    def test_an_api_newer_than_the_floor_is_red(self):
        # copy.replace is 3.13, design note §8 test_pyfloor.
        body = GOOD.replace("assertTrue(True)", "assertTrue(__import__('copy').replace)")
        self.track("gate/x/test_a.py", body)
        want = "exit 1: gate/x/test_a.py: pyshim: gate.x.test_a: failed: 0 failures, 1 errors"
        self.assertEqual(self.pyfloor("gate/x/test_a.py"), want)

    def test_two_modules_sharing_a_name_are_refused_before_any_runs(self):
        # QB10 (S1.1c-3 design §3.5; DQ-S13, DA-L8): run_modules, which serves pyfloor, pytests and proofs, judges
        # its own list first. `gate/x.b/test_c.py` and `gate/x/b/test_c.py` both name gate.x.b.test_c, so the dotted
        # one would never run while its path counted as passed.
        ran = os.path.join(self.root, "ran")
        body = f"with open({ran!r}, 'a') as f:\n    f.write(__file__ + '\\n')\n" + GOOD
        self.track("gate/x/b/__init__.py", "")
        self.track("gate/x/b/test_c.py", body)
        self.assertEqual(self.pyfloor("gate/x/b/test_c.py"), "covered 1")
        self.assertTrue(os.path.exists(ran), "the witness: a module that runs writes the marker")
        os.remove(ran)
        shutil.rmtree(self.run_dir)  # the second run's own run directory
        self.track("gate/x.b/test_c.py", body)
        reason = self.pyfloor("gate/x/b/test_c.py", "gate/x.b/test_c.py")
        self.assertTrue(reason.startswith("exit 1: "), reason)
        out = self.row_file("lint", "pyfloor", "stdout").decode()
        self.assertIn("gate/x.b/test_c.py and gate/x/b/test_c.py share the module name gate.x.b.test_c", out)
        self.assertFalse(os.path.exists(ran), "a module ran although the listing was refused")

    def test_the_real_guard_module_passes_under_the_floor(self):
        # The one floor module on this branch: run for real, from the real repository, through the wrapper.
        scope = ("git", "gate/runner/tests/test_run_guard.py")
        self.run_rows([self.row("pyfloor", command=wrapper("pyfloor"), expected_scope=scope)], repo=support.REPO)
        self.assertEqual(self.reason("pyfloor"), "covered 1")


class TrackedListFailure(support.GateTest):
    def test_a_failed_git_ls_files_is_a_failed_line(self):
        outside = os.path.join(self.root, "outside")  # no repository here or above: git ls-files fails
        os.mkdir(outside)
        listing = os.path.join(self.root, "files.nul")
        with open(listing, "wb"):
            pass
        env = dict(support.base_env(), GATE_ROW_DIR=self.run_dir, GIT_CEILING_DIRECTORIES=self.root)
        argv = [sys.executable, "-I", "-B", "-X", "utf8", os.path.join(ROWS, "pytests.py"), listing]
        code, out, err = support.run_tool(argv, outside, env)
        text = out.decode("utf-8", errors="replace")
        self.assertEqual(code, 1, err.decode("utf-8", errors="replace"))
        self.assertRegex(text, r"\AGATE_COVERED 0\nfailed: git ls-files: exit [1-9][0-9]*: fatal: not a git repository")
        self.assertEqual(text.count("failed: "), 1, text)
