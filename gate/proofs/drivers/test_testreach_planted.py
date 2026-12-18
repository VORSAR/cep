"""The testreach row's proof: each planted way round an import turns the row red, naming the place and what is wrong.

The world holds the gate's code without its tests, the committed list of allowed lookups cut to that code, and one
small test package: two support modules, one of which imports the other, and a test module. Each red case adds one file
that reaches test code, or sets up a module, in one form the rule refuses, and the row is red at T2 with that one line
as its reason. The green twin reads both support modules by full name and patches a product module, and the row covers
every file of the world. The row runs with a floor of one file, because the registered floor counts the real tree's
files; with the registered floor the world's scope is red, naming its count.
"""

import json
import os

from gate.proofs.drivers import support

ROW = "testreach"
JOB = "lint"
LIST = "tools/allowlists/testreach.json"
TESTS = "gate.x.tests"
PACKAGE = "gate/x/tests"
PLANT = f"{PACKAGE}/test_z.py"
IMPORT_X = f"from {TESTS} import support_x\n"
LOOKUP = "finds a module or its names at run time; import what is read"
STATEMENT = "this statement runs as the module loads; move it into a test or a class's setUp"


def in_test(body: str) -> str:
    """A test case whose one test runs `body`, on line 6 of the text."""
    return f"import unittest\n\n\nclass Z(unittest.TestCase):\n    def test_z(self):\n        {body}\n"


class TestReachPlanted(support.DriverTest):
    def setUp(self):
        super().setUp()
        self.world.copy_gate()
        self.world.track("gate/x/__init__.py", "")
        self.world.track("gate/x/work.py", "ROOT = '/r'\n")
        self.world.track(f"{PACKAGE}/__init__.py", "")
        self.world.track(f"{PACKAGE}/support_x.py", "ROOT = '/r'\nSEEN = []\n")
        self.world.track(f"{PACKAGE}/support_y.py", f"from {TESTS} import support_x\n\nPATH = support_x.ROOT\n")
        self.world.track(f"{PACKAGE}/test_y.py", "import unittest\n\n\nclass Y(unittest.TestCase):\n    pass\n")
        with open(os.path.join(support.REPO, LIST), encoding="utf-8") as f:
            self.allowed = json.load(f)
        here = [e for e in self.allowed["entries"] if self.exists(e["target"].partition("::")[0])]
        self.allowed["entries"] = here
        self.world.track(LIST, json.dumps(self.allowed) + "\n")

    def exists(self, rel: str) -> bool:
        return os.path.exists(os.path.join(self.world.repo, rel))

    def run_row(self, rel: str, text: str, **over: object) -> support.Run:
        """The registered row, its floor one file unless `over` says otherwise: the registered floor counts the real
        tree's files, and the world holds the gate's code without its tests."""
        self.world.track(rel, text)
        self.world.commit()
        return self.world.run(registry=self.world.registry({**support.registry_row(ROW), "min_wants": 1, **over}))

    def files(self) -> int:
        """The world's tracked gate Python files: what the row covers."""
        return len([p for p in self.world.git("ls-files", "gate").split("\n") if p.endswith(".py")])

    def assertNamed(self, text: str, line: int, want: str, rel: str = PLANT) -> None:
        """The row red with exactly one failure line: the plant's."""
        self.assertOneLine(self.run_row(rel, text), f"{rel}:{line}: {want}")

    def assertOneLine(self, run: support.Run, want: str) -> None:
        self.assertParityPassed(run, JOB)
        failed = [out for out in run.row_stdout(JOB, ROW).split("\n") if out.startswith("failed: ")]
        self.assertEqual(failed, [f"failed: {want}"], run.stdout)
        self.assertRed(run, JOB, ROW, f"exit 1: {want}")

    def test_a_module_read_through_another_module_is_red(self):
        text = f"from {TESTS} import support_y\n" + in_test("self.assertTrue(support_y.support_x.ROOT)")
        module = f"{TESTS}.support_x"
        self.assertNamed(text, 7, f"{TESTS}.support_y.support_x is the test module {module}; import {module} itself")

    def as_value(self) -> str:
        module = f"{TESTS}.support_x"
        return f"support_x is the test module {module} used as a value; read its names as support_x.<attribute>"

    def test_a_module_handed_to_a_helper_is_red(self):
        self.assertNamed(IMPORT_X + in_test("self.check(support_x)"), 7, self.as_value())

    def test_vars_of_a_test_module_is_red(self):
        self.assertNamed(IMPORT_X + in_test("self.assertIn('ROOT', vars(support_x))"), 7, self.as_value())

    def test_patch_object_on_a_test_module_is_red(self):
        text = (
            "from unittest import mock\n"
            + IMPORT_X
            + in_test("self.enterContext(mock.patch.object(support_x, 'ROOT', '/q'))")
        )
        self.assertNamed(text, 8, self.as_value())

    def test_a_patch_string_naming_a_test_module_is_red(self):
        text = "from unittest import mock\n" + in_test(f"self.enterContext(mock.patch('{TESTS}.support_x.ROOT', '/q'))")
        self.assertNamed(text, 7, f"unittest.mock.patch {LOOKUP}")

    def test_sys_modules_is_red(self):
        self.assertNamed("import sys\n" + in_test(f"sys.modules['{TESTS}.support_x']"), 7, f"sys.modules {LOOKUP}")

    def test_a_computed_import_is_red(self):
        text = "import importlib\n" + in_test("importlib.import_module(f'gate.x.tests.support_{self.name}')")
        self.assertNamed(text, 7, f"importlib.import_module {LOOKUP}")

    def test_a_file_loader_on_a_support_file_is_red(self):
        call = f"importlib.machinery.SourceFileLoader('x', '{PACKAGE}/support_x.py').load_module()"
        self.assertNamed(
            "import importlib.machinery\n" + in_test(call), 7, f"importlib.machinery.SourceFileLoader {LOOKUP}"
        )

    def test_globals_is_red(self):
        self.assertNamed(in_test("self.assertIsNone(globals().get('os'))"), 6, f"globals {LOOKUP}")

    def test_a_relative_import_is_red(self):
        self.assertNamed("from .support_x import ROOT\n", 1, "relative import; name the module in full")

    def test_a_star_import_is_red(self):
        self.assertNamed(
            f"from {TESTS}.support_x import *\n", 1, f"star import from {TESTS}.support_x; import each name"
        )

    def test_setupmodule_bound_by_assignment_is_red(self):
        want = "setUpModule is set-up for the whole module; put it in the test's class"
        self.assertNamed("def prepare():\n    pass\n\n\nsetUpModule = prepare\n", 5, want)

    def test_a_statement_at_module_level_is_red(self):
        self.assertNamed("import os\n\nos.environ['X'] = '1'\n", 3, STATEMENT)

    def test_an_initialiser_that_sets_the_environment_is_red(self):
        text = "import os\n\n\ndef prepare():\n    os.putenv('X', '1')\n\n\nDONE = prepare()\n"
        why = f"os.putenv in {TESTS}.test_z.prepare"
        self.assertNamed(text, 8, f"DONE's value has an effect as the module loads: {why}")

    def test_product_code_importing_a_support_module_is_red(self):
        self.assertNamed(
            f"from {TESTS}.support_x import ROOT\n",
            1,
            f"product code imports the test code {TESTS}.support_x",
            rel="gate/x/more.py",
        )

    def test_a_test_reading_its_module_name_is_red(self):
        want = "__module__ is the module's own name; a moved test would read another"
        self.assertNamed(in_test("self.assertTrue(type(self).__module__)"), 6, want)

    def test_a_function_changing_a_module_value_is_red(self):
        want = "support_x.SEEN is shared by the module's tests; each test owns its world (testing.md rule 3)"
        self.assertNamed(IMPORT_X + in_test("support_x.SEEN.append(1)"), 7, want)

    def test_a_program_that_imports_a_test_module_is_red(self):
        program = f"from {TESTS}.test_y import Y"
        want = f"{program!r} imports the test module {TESTS}.test_y; a moved name would break the program it holds"
        self.assertNamed(in_test(f'self.run_python("{program}")'), 6, want)

    def test_a_child_process_given_a_test_module_is_red(self):
        module = f"{TESTS}.test_y"
        text = "import subprocess\nimport sys\n" + in_test(
            f"subprocess.run([sys.executable, '-m', 'unittest', '{module}'])"
        )
        want = f"{module!r} has a child process run the test module {module}; what it reads there is not in sight"
        self.assertNamed(text, 8, want)

    def test_a_class_set_through_its_instance_is_red(self):
        want = "Z is shared by the module's tests; each test owns its world (testing.md rule 3)"
        self.assertNamed(in_test("type(self).seen = 1"), 6, want)

    def test_a_list_of_a_class_filled_by_its_instance_is_red(self):
        want = "Z.seen is shared by the module's tests; each test owns its world (testing.md rule 3)"
        text = "import unittest\n\n\nclass Z(unittest.TestCase):\n    seen = []\n\n"
        self.assertNamed(text + "    def test_z(self):\n        self.seen.append(1)\n", 8, want)

    def test_a_directory_left_changed_is_red(self):
        want = "os.chdir changes the whole process and nothing here puts it back; give a cleanup what does"
        self.assertNamed("import os\n" + in_test("os.chdir('/')"), 7, want)

    def test_unittest_left_to_find_tests_in_a_child_process_is_red(self):
        text = "import subprocess\nimport sys\n" + in_test("subprocess.run([sys.executable, '-m', 'unittest', '-v'])")
        want = "unittest looks for tests in a child process and runs each module it finds; name the module it runs"
        self.assertNamed(text, 8, want)

    def test_an_exception_asked_for_another_name_is_red(self):
        text = "from gate.bench import rename_scopes\n" + in_test("rename_scopes.import_isolated(self.name)")
        name, covers = "gate.bench.rename_scopes.import_isolated", "standard-library names only"
        self.assertNamed(text, 7, f"{name} is given self.name, which its exception does not cover: {covers}")

    def test_an_unused_exception_is_red(self):
        entry = {**self.allowed["entries"][0], "target": f"{PLANT}::Z.test_z sys.modules"}
        self.world.track(LIST, json.dumps({**self.allowed, "entries": [*self.allowed["entries"], entry]}) + "\n")
        run = self.run_row(PLANT, in_test("pass"))
        self.assertOneLine(run, f"{LIST}: {entry['target']}: waives nothing (an unused target)")

    def test_imports_by_full_name_and_product_patches_are_green(self):
        body = (
            "with mock.patch.object(work, 'ROOT', '/q'), mock.patch('gate.x.work.ROOT', '/p'):\n"
            "            self.assertEqual((support_x.ROOT, PATH), ('/r', '/r'))"
        )
        imports = (
            "from unittest import mock\nfrom gate.x import work\n" + IMPORT_X + f"from {TESTS}.support_y import PATH\n"
        )
        run = self.run_row(PLANT, imports + in_test(body))
        self.assertParityPassed(run, JOB)
        files = self.files()
        self.assertRow(run, JOB, "testreach", True, f"covered {files}")  # the row id literal, as teeth reads a pass

    def test_a_scope_listing_fewer_files_than_the_registered_floor_is_red(self):
        floor = support.registry_row(ROW)["min_wants"]
        run = self.run_row(PLANT, in_test("pass"), min_wants=floor)
        self.assertParityPassed(run, JOB)
        self.assertRed(run, JOB, ROW, f"covered {self.files()} < min_wants {floor}")
