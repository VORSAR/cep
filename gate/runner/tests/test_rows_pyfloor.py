"""The pyfloor wrapper: only the listed modules run, under the floor interpreter."""

import os
import shutil

from gate.runner import registry
from gate.runner.tests import support
from gate.runner.tests.support_rows import PASSING_MODULE, PythonRowsTest, files_wrapper


class Pyfloor(PythonRowsTest):
    def pyfloor(self, *paths):
        self.run_rows(
            [self.row("pyfloor", command=files_wrapper("pyfloor"), expected_scope=("git", *paths), job="lint")]
        )
        return self.reason("pyfloor")

    def test_the_modules_run_under_the_floor(self):
        body = PASSING_MODULE.replace("assertTrue(True)", "assertEqual(__import__('sys').version_info[:2], (3, 12))")
        self.track("gate/x/test_a.py", body)
        self.track("gate/x/test_b.py", body)
        self.assertEqual(self.pyfloor("gate/x/test_a.py", "gate/x/test_b.py"), "covered 2")

    def test_only_the_listed_modules_run(self):
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/x/test_other.py", "raise SystemExit('not listed')\n")
        self.assertEqual(self.pyfloor("gate/x/test_a.py"), "covered 1")

    def test_syntax_newer_than_the_floor_is_red(self):
        # An unparenthesised except is 3.14 syntax: the floor interpreter cannot import the module.
        body = PASSING_MODULE.replace(
            "self.assertTrue(True)", "try:\n            pass\n        except ValueError, TypeError:\n            pass"
        )
        self.track("gate/x/test_a.py", body)
        self.assertEqual(
            self.pyfloor("gate/x/test_a.py"), "exit 1: gate/x/test_a.py: pyshim: gate.x.test_a: import error"
        )

    def test_an_api_newer_than_the_floor_is_red(self):
        # copy.replace is new in 3.13: under the floor interpreter the test errors.
        body = PASSING_MODULE.replace("assertTrue(True)", "assertTrue(__import__('copy').replace)")
        self.track("gate/x/test_a.py", body)
        want = "exit 1: gate/x/test_a.py: pyshim: gate.x.test_a: failed: 0 failures, 1 errors"
        self.assertEqual(self.pyfloor("gate/x/test_a.py"), want)

    def test_two_modules_sharing_a_name_are_refused_before_any_runs(self):
        # run_modules, which serves pyfloor, pytests and proofs, judges its own list first. `gate/x.b/test_c.py` and
        # `gate/x/b/test_c.py` both name gate.x.b.test_c, so the dotted one would never run while its path counted as
        # passed.
        ran = os.path.join(self.root, "ran")
        body = f"with open({ran!r}, 'a') as f:\n    f.write(__file__ + '\\n')\n" + PASSING_MODULE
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
        # One of the floor modules the pyfloor row lists, at the path the row gives it, run for real from the real
        # repository through the wrapper.
        real = next(r for r in registry.load(os.path.join(support.GATE, "registry.json")) if r.id == "pyfloor")
        scope = ("git", next(p for p in real.expected_scope if p.endswith("/test_run_guard.py")))
        self.run_rows([self.row("pyfloor", command=files_wrapper("pyfloor"), expected_scope=scope)], repo=support.REPO)
        self.assertEqual(self.reason("pyfloor"), "covered 1")
