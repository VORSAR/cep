"""The testimports row's proof: each planted import of a test module turns the row red, naming the import exactly.

The world holds the gate's code without its tests, and one small test package: an empty __init__.py, a support module
and a test module. Each red case adds one file that imports the test module in one form: a name from it, it from its
package, it under an alias, it relatively, it from a support module, and it through importlib.import_module of a
constant. The row is red at T2 with that import's line as its reason. The green twin borrows from the support module
instead, and the row covers the package's four files. The T0 case stages one importing file on a committed world: the
row, cut to the staged file, is red at T0 too.
"""

from gate.proofs.drivers import support

ROW = "testimports"
JOB = "lint"
PACKAGE = "gate/x/tests"
SUPPORT = f"{PACKAGE}/support_x.py"
TESTED = f"{PACKAGE}/test_y.py"
PLANT = f"{PACKAGE}/test_z.py"
FILES = 4  # the package's __init__.py, support module and test module, and the plant
BORROW = "borrow from a support module"


class TestImportsPlanted(support.DriverTest):
    def setUp(self):
        super().setUp()
        self.world.copy_gate()
        self.world.track(f"{PACKAGE}/__init__.py", "")
        self.world.track(SUPPORT, "class Base:\n    pass\n")
        self.world.track(
            TESTED, "import unittest\n\n\nclass Y(unittest.TestCase):\n    def test_y(self):\n        pass\n"
        )

    def run_row(self, rel: str, text: str) -> support.Run:
        self.world.track(rel, text)
        self.world.commit()
        return self.world.run(registry=self.world.registry(support.registry_row(ROW)))

    def assertNamed(self, rel: str, text: str, line: int, form: str, target: str) -> None:
        self.assertNamedIn(self.run_row(rel, text), rel, line, form, target)

    def assertNamedIn(self, run: support.Run, rel: str, line: int, form: str, target: str) -> None:
        """The row red with exactly one failure line: the planted import's."""
        want = f"{rel}:{line}: {form} imports the test module {target}; {BORROW}"
        self.assertParityPassed(run, JOB)
        failed = [out for out in run.row_stdout(JOB, ROW).split("\n") if out.startswith("failed: ")]
        self.assertEqual(failed, [f"failed: {want}"], run.stdout)
        self.assertRed(run, JOB, ROW, f"exit 1: {want}")

    def test_from_a_test_module_import_a_name_is_red(self):
        text = "import unittest\n\nfrom gate.x.tests.test_y import Y\n"
        self.assertNamed(PLANT, text, 3, "from-module", "gate.x.tests.test_y")

    def test_from_a_tests_package_import_a_test_module_is_red(self):
        self.assertNamed(PLANT, "from gate.x.tests import test_y\n", 1, "from-name", "gate.x.tests.test_y")

    def test_import_a_test_module_as_an_alias_is_red(self):
        self.assertNamed(PLANT, "import gate.x.tests.test_y as ty\n", 1, "import", "gate.x.tests.test_y")

    def test_relative_import_of_a_test_module_is_red(self):
        self.assertNamed(PLANT, "from .test_y import Y\n", 1, "relative", ".test_y")

    def test_support_module_importing_a_test_module_is_red(self):
        rel = f"{PACKAGE}/support_z.py"
        self.assertNamed(rel, "from gate.x.tests.test_y import Y\n", 1, "from-module", "gate.x.tests.test_y")

    def test_import_module_of_a_constant_test_name_is_red(self):
        text = 'import importlib\n\nY = importlib.import_module("gate.x.tests.test_y").Y\n'
        self.assertNamed(PLANT, text, 3, "import_module", "gate.x.tests.test_y")

    def test_an_import_from_a_support_module_is_green(self):
        run = self.run_row(PLANT, "from gate.x.tests.support_x import Base\n")
        self.assertParityPassed(run, JOB)
        self.assertRow(run, JOB, "testimports", True, f"covered {FILES}")  # the row id literal, as teeth reads a pass

    def test_a_staged_test_module_import_is_refused_at_t0(self):
        self.world.commit()
        self.world.track(PLANT, "from gate.x.tests.test_y import Y\n")  # staged, not committed
        run = self.world.run(registry=self.world.registry(support.registry_row(ROW)), tier="T0")
        self.assertNamedIn(run, PLANT, 1, "from-module", "gate.x.tests.test_y")
        self.assertIn("GATE_COVERED 1\n", run.row_stdout(JOB, ROW), run.stdout)  # cut to the one staged file
