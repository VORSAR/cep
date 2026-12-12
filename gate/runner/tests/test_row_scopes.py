"""Every test module some row runs, and a floor that cannot shrink unseen.

Test modules no row runs: the pytests row excludes gate/proofs/** and the proofs row covers only
gate/proofs/drivers/test_*.py, so a tracked test module anywhere else under gate/proofs/ (gate/proofs/tests/,
gate/proofs/, a directory below drivers/) is run by neither row; the pytests wrapper's search for test files "that would
silently never run" looks there, so such a module is red, never a pass with its failing test unrun. The witness: the
same failing module where the row does look turns it red.

A floor that cannot shrink unseen: pyfloor's min_wants pins its expected_scope, so a floor module renamed away is red,
never passed unseen. The pyfloor row names its test modules by literal path, and `git ls-files` drops a pathspec that
matches nothing without a word, so renaming one of them (here test_manifest.py, whose subject install.py imports) would
shrink the row's covered count to match a shorter list. The witness: the modules as registered pass.
"""

import dataclasses
import os

from gate.runner import registry
from gate.runner.tests import support
from gate.runner.tests.test_rows_py import PASSING_MODULE, PythonRowsTest, files_wrapper

FAILING = PASSING_MODULE.replace("assertTrue(True)", "fail('planted: this test must run and fail')")
NO_ROW = "no row runs it: move it into the pytests scope or directly into gate/proofs/drivers/"


class ModuleRunByNoRow(PythonRowsTest):
    def assertRedNaming(self, rel: str, why: str = NO_ROW) -> None:
        self.assertEqual(self.pytests(), f"exit 1: {rel}: {why}", self.out())

    def test_the_failing_module_is_red_where_pytests_looks(self):
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/x/test_planted.py", FAILING)
        self.assertRedNaming("gate/x/test_planted.py", "pyshim: gate.x.test_planted: failed: 1 failures, 0 errors")

    def test_a_test_module_in_a_tests_directory_beside_the_drivers_is_named_as_run_by_no_row(self):
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/proofs/__init__.py", "")
        self.track("gate/proofs/tests/__init__.py", "")
        self.track("gate/proofs/tests/test_row.py", FAILING)
        self.assertRedNaming("gate/proofs/tests/test_row.py")

    def test_a_test_module_at_the_top_of_gate_proofs_is_named_as_run_by_no_row(self):
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/proofs/__init__.py", "")
        self.track("gate/proofs/test_row.py", FAILING)
        self.assertRedNaming("gate/proofs/test_row.py")

    def test_a_test_module_one_directory_below_the_drivers_is_named_as_run_by_no_row(self):
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/proofs/__init__.py", "")
        self.track("gate/proofs/drivers/__init__.py", "")
        self.track("gate/proofs/drivers/more/__init__.py", "")
        self.track("gate/proofs/drivers/more/test_driver.py", FAILING)
        self.assertRedNaming("gate/proofs/drivers/more/test_driver.py")


class PyfloorScopeCannotShrinkUnseen(PythonRowsTest):
    def floor(self) -> registry.Row:
        """The pyfloor row exactly as gate/registry.json has it; only its wrapper is the real one by absolute path."""
        rows = registry.load(os.path.join(support.GATE, "registry.json"))
        (row,) = [r for r in rows if r.id == "pyfloor"]
        return dataclasses.replace(row, command=files_wrapper("pyfloor"))

    def plant(self, row: registry.Row, renamed: str = "") -> dict:
        """Track every floor module as a trivial passing test; the one named `renamed` under a new name."""
        paths = row.expected_scope[1:]
        for path in paths:
            parts = path.split("/")[:-1]
            for depth in range(1, len(parts) + 1):
                init = "/".join([*parts[:depth], "__init__.py"])
                if not os.path.exists(os.path.join(self.repo, init)):
                    self.track(init, "")
            self.track(path.replace("/test_", "/test_moved_") if path == renamed else path, PASSING_MODULE)
        self.run_rows([row])
        return self.record("lint", "pyfloor")

    def test_the_registered_floor_modules_pass(self):
        row = self.floor()
        count = len(row.expected_scope[1:])
        self.assertEqual(count, row.min_wants, row.expected_scope)  # min_wants pins the list's length
        record = self.plant(row)
        self.assertEqual((record["verdict"], record["reason"]), ("pass", f"covered {count}"))

    def test_a_renamed_floor_module_does_not_pass_unseen(self):
        row = self.floor()
        renamed = "gate/toolchain/tests/test_manifest.py"
        self.assertIn(renamed, row.expected_scope)
        record = self.plant(row, renamed)
        self.assertEqual(record["verdict"], "fail", f"pyfloor passed without {renamed}: {record}")
