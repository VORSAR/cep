"""The testimports row: no test module imports another test module; shared code is borrowed from a support module.

The tool's cases are source texts with the line each must give, written by hand from the failure line's form
`<path>:<line>: <form> imports the test module <target>; borrow from a support module`. Each red form has a green
twin: the same statement naming a support module, or a dynamic import whose name is computed, which the row does not
judge. The wrapper's cases run the row over a small repository: it reads every listed file, names each hit and each
file that does not parse or cannot be read, and counts the files it read.
"""

import os
import sys
import unittest

from gate.runner import registry
from gate.runner.rows import testimports
from gate.runner.tests import support

WRAPPER = os.path.join(support.GATE, "runner", "rows", "testimports.py")
SCOPE = (
    "git",
    ":(glob)gate/**/tests/**/*.py",
    ":(glob)gate/proofs/drivers/*.py",
    ":(glob)docs/language/checks/*.py",
    ":(glob,exclude)gate/**/testdata/**",
)
PATH = "gate/x/tests/test_a.py"
BORROW = "borrow from a support module"


# The positive witness a green case ends with: one hit, so its silence above is the row's judgement, not a parse
# that read nothing.
WITNESS = "import gate.x.tests.test_w\n"


def hit(line: int, form: str, target: str, path: str = PATH) -> str:
    return f"{path}:{line}: {form} imports the test module {target}; {BORROW}"


def witnessed(line: int) -> str:
    return hit(line, "import", "gate.x.tests.test_w")


class Forms(unittest.TestCase):
    """The tool alone: failure_lines over one source text."""

    def lines(self, text: str, path: str = PATH) -> list[str]:
        return testimports.failure_lines(path, text)

    def test_from_a_test_module_import_a_name_is_named(self):
        text = "import unittest\n\nfrom gate.runner.tests.test_x import Y\n"
        self.assertEqual(self.lines(text), [hit(3, "from-module", "gate.runner.tests.test_x")])

    def test_from_a_tests_package_import_a_test_module_is_named(self):
        text = "from gate.zz.tests import test_x\nfrom gate.zz.tests import support, test_y as ty\n"
        want = [hit(1, "from-name", "gate.zz.tests.test_x"), hit(2, "from-name", "gate.zz.tests.test_y")]
        self.assertEqual(self.lines(text), want)

    def test_import_a_test_module_as_an_alias_is_named(self):
        text = "import gate.runner.tests.test_x as tr\n"
        self.assertEqual(self.lines(text), [hit(1, "import", "gate.runner.tests.test_x")])

    def test_import_of_a_test_module_is_named(self):
        text = "import os, gate.runner.tests.test_x\nimport test_y\n"
        self.assertEqual(self.lines(text), [hit(1, "import", "gate.runner.tests.test_x"), hit(2, "import", "test_y")])

    def test_relative_import_of_a_test_module_is_named(self):
        text = "from .test_x import Y\nfrom . import test_y\nfrom ..tests import test_z\nfrom ..tests.test_w import W\n"
        want = [
            hit(1, "relative", ".test_x"),
            hit(2, "relative", ".test_y"),
            hit(3, "relative", "..tests.test_z"),
            hit(4, "relative", "..tests.test_w"),
        ]
        self.assertEqual(self.lines(text), want)

    def test_a_relative_import_of_a_support_module_passes(self):
        text = "from .support import Base\nfrom . import support_rows\nfrom ..tests import support\n" + WITNESS
        self.assertEqual(self.lines(text), [witnessed(4)])

    def test_support_module_importing_a_test_module_is_named(self):
        path = "gate/runner/tests/support_x.py"
        text = "from gate.runner.tests.test_y import Z\n"
        self.assertEqual(self.lines(text, path), [hit(1, "from-module", "gate.runner.tests.test_y", path)])

    def test_import_module_of_a_constant_test_name_is_named(self):
        text = 'import importlib\n\nmod = importlib.import_module("gate.runner.tests.test_x")\n'
        self.assertEqual(self.lines(text), [hit(3, "import_module", "gate.runner.tests.test_x")])

    def test_import_module_of_a_folded_constant_is_named(self):
        text = 'mod = importlib.import_module("gate.runner.tests." + "test_x")\n'
        self.assertEqual(self.lines(text), [hit(1, "import_module", "gate.runner.tests.test_x")])

    def test_import_module_of_an_f_string_of_constants_is_named(self):
        text = "mod = import_module(f\"gate.runner.tests.{'test_x'}\")\n"
        self.assertEqual(self.lines(text), [hit(1, "import_module", "gate.runner.tests.test_x")])

    def test_dunder_import_of_a_constant_test_name_is_named(self):
        text = 'mod = __import__("gate.runner.tests.test_x")\n'
        self.assertEqual(self.lines(text), [hit(1, "__import__", "gate.runner.tests.test_x")])

    def test_a_loader_of_a_test_file_is_named(self):
        text = (
            'spec = importlib.util.spec_from_file_location("m", "gate/runner/tests/test_x.py")\n'
            'loader = importlib.machinery.SourceFileLoader("m", path="gate/runner/tests/test_y.py")\n'
        )
        want = [hit(1, "loader", "gate/runner/tests/test_x.py"), hit(2, "loader", "gate/runner/tests/test_y.py")]
        self.assertEqual(self.lines(text), want)

    def test_runpy_of_a_test_module_is_named(self):
        text = 'runpy.run_path("gate/x/tests/test_y.py")\nrunpy.run_module(mod_name="gate.x.tests.test_z")\n'
        want = [hit(1, "runpy", "gate/x/tests/test_y.py"), hit(2, "runpy", "gate.x.tests.test_z")]
        self.assertEqual(self.lines(text), want)

    def test_import_from_a_support_module_passes(self):
        text = (
            "from gate.zz.tests.support_rows import Base\n"
            "from gate.zz.tests import support\n"
            "import gate.runner.testnames\n"
            "from gate.runner import testnames\n"
        )
        self.assertEqual(self.lines(text + WITNESS), [witnessed(5)])

    def test_dynamic_imports_of_constant_support_names_pass(self):
        text = (
            'importlib.import_module("gate.runner.rows.pytests")\n'
            '__import__("os")\n'
            'importlib.util.spec_from_file_location("m", "gate/x/tests/support.py")\n'
            'runpy.run_path("gate/run.py")\n'
            'runpy.run_module("gate.runner.testnames")\n'
        )
        self.assertEqual(self.lines(text + WITNESS), [witnessed(6)])

    def test_import_module_of_a_computed_name_is_not_judged(self):
        text = (
            "def _resolves(dotted):\n"
            '    parts = dotted.split(".")\n'
            "    for cut in range(len(parts), 0, -1):\n"
            '        obj = importlib.import_module(".".join(parts[:cut]))\n'
            "    name = 'test_' + dotted\n"
            '    return importlib.import_module(name), __import__(name), import_module("gate.x.tests.test_w")\n'
        )
        self.assertEqual(self.lines(text), [hit(6, "import_module", "gate.x.tests.test_w")])

    def test_import_module_of_an_f_string_with_a_conversion_or_a_format_spec_is_not_judged(self):
        # A conversion or a format spec computes the text from the value, so neither name is read as a constant.
        text = (
            "importlib.import_module(f\"{'gate.x.tests.test_y'!s}\")\n"
            "importlib.import_module(f\"{'gate.x.tests.test_z':s}\")\n"
        )
        self.assertEqual(self.lines(text + WITNESS), [witnessed(3)])

    def test_a_file_that_does_not_parse_is_named_with_its_line(self):
        self.assertEqual(self.lines("x = 1\ndef f(:\n"), [f"{PATH}: does not parse: invalid syntax (line 2)"])

    def test_an_invalid_escape_is_not_a_parse_failure(self):
        """Under -W error a SyntaxWarning would otherwise end the parse; an escape says nothing about an import."""
        self.assertEqual(self.lines('PATTERN = "\\d+"\nfrom .test_x import Y\n'), [hit(2, "relative", ".test_x")])


class Wrapper(support.GateTest):
    """The row over a repository: its files listed by the row's scope."""

    def run_row(self) -> str:
        command = (sys.executable, "-I", "-B", "-X", "utf8", WRAPPER, "{files}")
        self.run_rows([self.row("testimports", command=command, expected_scope=SCOPE)])
        return self.reason("testimports")

    def failed(self) -> list[str]:
        stdout = self.row_file("lint", "testimports", "stdout").decode("utf-8", errors="replace")
        return [line.removeprefix("failed: ") for line in stdout.split("\n") if line.startswith("failed: ")]

    def test_the_row_reads_every_file_of_its_scope(self):
        self.track("gate/tests/test_top.py", "from gate.tests import support\n")
        self.track("gate/x/tests/test_y.py", "from gate.x.tests.support_x import Base\n")
        self.track("gate/x/tests/deep/test_z.py", "from gate.x.tests.support_x import Base\n")
        self.track("gate/proofs/drivers/test_p.py", "from gate.zz.tests import support\n")
        self.track("docs/language/checks/test_c.py", "import unittest\n")
        # Outside the scope: read, either would turn the row red.
        self.track("gate/x/helper.py", "from gate.x.tests.test_y import Base\n")
        self.track("gate/x/tests/testdata/test_planted.py", "from gate.x.tests.test_y import Base\n")
        self.assertEqual(self.run_row(), "covered 5")

    def test_the_registered_scope_is_the_one_these_tests_run(self):
        rows = [r for r in registry.load(os.path.join(support.GATE, "registry.json")) if r.id == "testimports"]
        self.assertEqual([r.expected_scope for r in rows], [SCOPE])

    def test_every_hit_is_named_in_order(self):
        self.track("gate/x/tests/test_b.py", "from gate.x.tests.test_a import A\n")
        self.track("gate/x/tests/test_a.py", "import os\nfrom . import test_b\n")
        want = [
            hit(2, "relative", ".test_b", "gate/x/tests/test_a.py"),
            hit(1, "from-module", "gate.x.tests.test_a", "gate/x/tests/test_b.py"),
        ]
        self.assertEqual(self.run_row(), f"exit 1: {want[0]}")
        self.assertEqual(self.failed(), want)

    def test_a_file_that_does_not_parse_is_red(self):
        self.track("gate/x/tests/test_bad.py", "def f(:\n")
        self.track("gate/x/tests/test_good.py", "import unittest\n")
        self.assertEqual(self.run_row(), "exit 1: gate/x/tests/test_bad.py: does not parse: invalid syntax (line 1)")

    def test_a_listed_file_that_cannot_be_read_is_red_and_not_counted(self):
        self.track("gate/x/tests/test_gone.py", "import unittest\n")
        self.track("gate/x/tests/test_here.py", "import unittest\n")
        os.remove(os.path.join(self.repo, "gate/x/tests/test_gone.py"))
        want = "gate/x/tests/test_gone.py: cannot be read: No such file or directory"
        self.assertEqual(self.run_row(), f"exit 1: {want}")
        stdout = self.row_file("lint", "testimports", "stdout").decode("utf-8", errors="replace")
        self.assertIn("GATE_COVERED 1\n", stdout)
