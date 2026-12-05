"""The testnames row's wrapper over a small repository, its files listed by the row's own scope.

Every expected line here was written by hand from gate/runner/testnames.py's line form
`<path>:<line>: <kind> <name>: <rule ids>` and the rules of gate/testnames.json, before the wrapper existed. The
wrapper reads every listed file, names each hit in the tool's order (by path, then by line), never prints the tool's
count line as a failure, names a listed file it cannot read without counting it, and turns anything the tool cannot
judge (a file that does not parse, a word list it refuses) into one failure line with nothing covered.
"""

import os
import shutil
import sys

from gate.runner.tests import support

WRAPPER = os.path.join(support.GATE, "runner", "rows", "testnames.py")
SCOPE = (
    "git",
    ":(glob)**/*_test.go",
    ":(glob)**/test_*.py",
    ":(glob)**/support.py",
    ":(glob)**/support_*.py",
    ":(glob,exclude)**/testdata/**",
)
# What a copy of the row's code needs to run from another repository: the wrapper, the tool, and what they import.
CODE = (
    "gate/__init__.py",
    "gate/term.py",
    "gate/runner/__init__.py",
    "gate/runner/workers.py",
    "gate/runner/testnames.py",
    "gate/runner/rows/__init__.py",
    "gate/runner/rows/testnames.py",
)
GO_CLEAN = "package x\n\nfunc TestAdds(t *testing.T) {}\n"
# A test module with a hit on line 4 and another on line 11: a sort of the lines as text would put line 11 first.
PY_TWO_HITS = (
    "import unittest\n"
    "\n"
    "\n"
    "class LaneA(unittest.TestCase):\n"
    "    def test_adds(self):\n"
    "        self.assertEqual(1 + 1, 2)\n"
    "\n"
    "    def test_subtracts(self):\n"
    "        self.assertEqual(1 - 1, 0)\n"
    "\n"
    "    def test_wave2(self):\n"
    "        self.assertEqual(2, 2)\n"
)


class Wrapper(support.GateTest):
    """The row over a repository: its files listed by the row's scope."""

    def run_row(self, wrapper: str = WRAPPER) -> str:
        command = (sys.executable, "-I", "-B", "-X", "utf8", wrapper, "{files}")
        self.run_rows([self.row("testnames", command=command, expected_scope=SCOPE, min_wants=1)])
        return self.reason("testnames")

    def stdout(self) -> list[str]:
        return self.row_file("lint", "testnames", "stdout").decode("utf-8", errors="replace").split("\n")

    def failed(self) -> list[str]:
        return [line.removeprefix("failed: ") for line in self.stdout() if line.startswith("failed: ")]

    def covered(self) -> list[str]:
        return [line for line in self.stdout() if line.startswith("GATE_COVERED ")]

    def test_the_row_reads_every_file_of_its_scope(self):
        self.track("internal/x/adder_test.go", GO_CLEAN)
        self.track("gate/x/tests/test_adder.py", "import unittest\n")
        self.track("gate/x/tests/support.py", "BASE = 1\n")
        self.track("gate/x/tests/support_adder.py", "def adder():\n    return 1\n")
        # Outside the scope, each named for an id: read, any of them would turn the row red.
        self.track("gate/x/tests/testdata/test_breakit.py", "class BkWorld:\n    pass\n")
        self.track("gate/x/helper_s3_2.py", "class BkWorld:\n    pass\n")
        self.track("internal/x/breakit_s3_2.go", 'package x\n\nfunc bkStr() string { return "" }\n')
        self.assertEqual(self.run_row(), "covered 4")
        self.assertEqual(self.failed(), [])

    def test_every_hit_is_named_in_the_tools_order(self):
        self.track("internal/x/a_test.go", "package x\n\nfunc TestQb3Rows(t *testing.T) {}\n")
        self.track("gate/x/tests/test_b.py", PY_TWO_HITS)
        want = [
            "gate/x/tests/test_b.py:4: class LaneA: lane or wave",
            "gate/x/tests/test_b.py:11: method test_wave2: lane or wave",
            "internal/x/a_test.go:3: func TestQb3Rows: review id with a digit",
        ]
        self.assertEqual(self.run_row(), f"exit 1: {want[0]}")
        self.assertEqual(self.failed(), want)  # the tool's count line is never a failure line
        self.assertEqual(self.covered(), ["GATE_COVERED 2"])

    def test_a_file_that_does_not_parse_is_one_failure_line_and_covers_nothing(self):
        self.track("gate/x/tests/test_bad.py", "def f(:\n")
        self.track("gate/x/tests/test_lane_a.py", "import unittest\n")  # a hit the fault hides
        want = "gate/x/tests/test_bad.py: does not parse: invalid syntax (line 1)"
        self.assertEqual(self.run_row(), f"exit 1: {want}")
        self.assertEqual(self.failed(), [want])
        self.assertEqual(self.covered(), ["GATE_COVERED 0"])

    def test_a_listed_file_that_cannot_be_read_is_named_and_not_counted(self):
        self.track("gate/x/tests/test_gone.py", "import unittest\n")
        self.track("gate/x/tests/test_b.py", PY_TWO_HITS)
        os.remove(os.path.join(self.repo, "gate/x/tests/test_gone.py"))
        want = [
            "gate/x/tests/test_gone.py: cannot be read: No such file or directory",
            "gate/x/tests/test_b.py:4: class LaneA: lane or wave",
            "gate/x/tests/test_b.py:11: method test_wave2: lane or wave",
        ]
        self.assertEqual(self.run_row(), f"exit 1: {want[0]}")
        self.assertEqual(self.failed(), want)  # the files it could read are still judged
        self.assertEqual(self.covered(), ["GATE_COVERED 1"])

    def test_a_word_list_the_tool_refuses_is_one_failure_line_and_covers_nothing(self):
        for rel in CODE:
            os.makedirs(os.path.dirname(os.path.join(self.repo, rel)), exist_ok=True)
            shutil.copy(os.path.join(support.REPO, rel), os.path.join(self.repo, rel))
        self.write("gate/testnames.json", '{"schema": 2, "note": "", "rules": []}\n')
        self.track("gate/x/tests/test_lane_a.py", "import unittest\n")  # a hit the refusal hides
        want = f"{self.repo}/gate/testnames.json: schema must be 1, not 2"
        copied = os.path.join(self.repo, "gate", "runner", "rows", "testnames.py")
        self.assertEqual(self.run_row(copied), f"exit 1: {want}")
        self.assertEqual(self.failed(), [want])
        self.assertEqual(self.covered(), ["GATE_COVERED 0"])
