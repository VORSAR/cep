"""The testreach row over a repository: what it reads, the order of its lines, and what stops its judgement.

The rule's own cases are test_testreach.py's. Here the row runs over a small tree with its list of allowed lookups:
each finding and each listed site that waives nothing is one line, and a file that cannot be judged, or a list that
does not load, is the row's whole answer, because the rule reads every file to judge one.
"""

import json
import os
import sys
import unittest

from gate.runner.tests import support

WRAPPER = os.path.join(support.GATE, "runner", "rows", "testreach.py")
SCOPE = ("git", ":(glob)gate/**/*.py", ":(glob,exclude)gate/**/testdata/**")
LIST = "tools/allowlists/testreach.json"
LOADER = "import importlib\n\n\ndef load(name):\n    return importlib.import_module(name)\n"
SITE = "gate/x/work.py::load importlib.import_module"
LOOKUP = "finds a module or its names at run time; import what is read"
STAR = "star import from os; import each name"


def listing(*targets: str) -> str:
    entries = [
        {"target": t, "kind": "PERMANENT", "reason": "a reason long enough", "sprint": "S1", "ref": "docs/a.md#b"}
        for t in targets
    ]
    return json.dumps({"schema": 1, "note": "n", "rule": "testreach", "entries": entries}) + "\n"


class Wrapper(support.GateTest):
    def setUp(self):
        super().setUp()
        self.track(LIST, listing())

    def run_row(self) -> str:
        command = (sys.executable, "-I", "-B", "-X", "utf8", WRAPPER, "{files}")
        self.run_rows([self.row("testreach", command=command, expected_scope=SCOPE)])
        return self.reason("testreach")

    def stdout(self) -> str:
        return self.row_file("lint", "testreach", "stdout").decode("utf-8", errors="replace")

    def failed(self) -> list[str]:
        return [line.removeprefix("failed: ") for line in self.stdout().split("\n") if line.startswith("failed: ")]

    def test_the_row_reads_every_file_of_its_scope(self):
        self.track("gate/x/work.py", "import os\n")
        self.track("gate/x/tests/support_y.py", "ROOT = 1\n")
        self.track("gate/x/tests/test_y.py", "from gate.x.tests.support_y import ROOT\n")
        self.track("gate/proofs/drivers/test_p.py", "import unittest\n")
        self.track("gate/x/testdata/broken.py", "def f(:\n")  # a fixture: not read
        self.assertEqual(self.run_row(), "covered 4")

    def test_every_finding_is_named_in_order(self):
        self.track("gate/x/tests/test_b.py", "from os import *\n")
        self.track("gate/x/tests/test_a.py", "import os\nprint(os.sep)\nfrom os import *\n")
        self.track("gate/x/work.py", LOADER)
        want = [
            "gate/x/tests/test_a.py:2: this statement runs as the module loads; move it into a test or a class's setUp",
            f"gate/x/tests/test_a.py:3: {STAR}",
            f"gate/x/tests/test_b.py:1: {STAR}",
            f"gate/x/work.py:5: importlib.import_module {LOOKUP}",
        ]
        self.assertEqual(self.run_row(), f"exit 1: {want[0]}")
        self.assertEqual(self.failed(), want)
        self.assertIn("GATE_COVERED 3\n", self.stdout())

    def test_a_listed_lookup_is_green(self):
        self.track(LIST, listing(SITE))
        self.track("gate/x/work.py", LOADER)
        self.assertEqual(self.run_row(), "covered 1")

    def test_a_listed_site_that_waives_nothing_is_red(self):
        gone = "gate/x/work.py::gone importlib.import_module"
        self.track(LIST, listing(SITE, gone))
        self.track("gate/x/work.py", LOADER)
        self.assertEqual(self.run_row(), f"exit 1: {LIST}: {gone}: waives nothing (an unused target)")

    def test_a_list_that_does_not_load_is_red(self):
        self.track("gate/x/work.py", "import os\n")
        self.track(LIST, '{"schema": 1}\n')
        self.assertEqual(self.run_row(), f"exit 1: {LIST}: keys schema, want schema, note, rule, entries")

    def test_a_list_that_is_gone_is_red(self):
        self.track("gate/x/work.py", "import os\n")
        os.remove(os.path.join(self.repo, LIST))
        self.assertEqual(self.run_row(), f"exit 1: {LIST}: cannot be read: No such file or directory")

    def test_files_that_do_not_parse_are_the_whole_answer(self):
        self.track("gate/x/tests/test_bad.py", "def f(:\n")
        self.track("gate/x/tests/test_worse.py", "x = 1\ny = (\n")
        self.track("gate/x/tests/test_good.py", "from os import *\n")
        want = [
            "gate/x/tests/test_bad.py: does not parse: invalid syntax (line 1)",
            "gate/x/tests/test_worse.py: does not parse: '(' was never closed (line 2)",
        ]
        self.assertEqual(self.run_row(), f"exit 1: {want[0]}")
        self.assertEqual(self.failed(), want)

    def test_a_listed_file_that_cannot_be_read_is_red_and_not_counted(self):
        self.track("gate/x/tests/test_gone.py", "import unittest\n")
        self.track("gate/x/tests/test_here.py", "import unittest\n")
        os.remove(os.path.join(self.repo, "gate/x/tests/test_gone.py"))
        want = "gate/x/tests/test_gone.py: cannot be read: No such file or directory"
        self.assertEqual(self.run_row(), f"exit 1: {want}")
        self.assertIn("GATE_COVERED 1\n", self.stdout())


if __name__ == "__main__":
    unittest.main()
