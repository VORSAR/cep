"""The testnames row's proof: each planted name of a sprint, review, lane, wave or finding id turns the row red,
naming the hit exactly.

The world holds the gate's code without its tests, and three clean files of the row's scope: a Go test file, a Python
test module and a support module. Each red case adds one file whose name, or one name it declares at its top level,
is named for an id: in Go the file, a test and a helper; in Python the module, a class, a method, a helper and a
support module's class. The row is red at T2 with that name's hit line as its reason and its only failure. The green
twin holds sprint ids as data inside bodies (a Go string, a const declared inside a function, a Python string inside
a method), and the row covers all five files. The T0 cases stage a Go file on a committed world, named for a sprint's
id and for a sprint's number and its review: the row, cut to the staged file, is red at T0 too. These run the
registered row with a floor of one file, because the registered floor counts the real tree's; with that floor a world
of the three clean files and one more is red.
"""

from gate.proofs.drivers import support

ROW = "testnames"
JOB = "lint"
GO_PACKAGE = "internal/x"
PY_PACKAGE = "gate/x/tests"
BASE = {
    f"{GO_PACKAGE}/adder_test.go": 'package x\n\nimport "testing"\n\nfunc TestAdds(t *testing.T) {}\n',
    f"{PY_PACKAGE}/test_adder.py": (
        "import unittest\n\n\nclass Adds(unittest.TestCase):\n    def test_adds(self):\n"
        "        self.assertEqual(1 + 1, 2)\n"
    ),
    f"{PY_PACKAGE}/support_adder.py": "def adder(a, b):\n    return a + b\n",
}
GO_SPRINT_FILE = f"{GO_PACKAGE}/breakit_s3_2_test.go"
GO_SPRINT_TEXT = 'package x\n\nimport "testing"\n\nfunc TestSums(t *testing.T) {}\n'
GO_SPRINT_HIT = f"{GO_SPRINT_FILE}:1: file breakit_s3_2: review step, sprint id"
# A file and its test named in plain words for a sprint and its review, and the hit lines of the two names.
GO_REVIEW_FILE = f"{GO_PACKAGE}/nfa_sprint4_review_fixes_test.go"
GO_REVIEW_TEXT = 'package x\n\nimport "testing"\n\nfunc TestSprint4ReviewFindings(t *testing.T) {}\n'
GO_REVIEW_HITS = (
    f"{GO_REVIEW_FILE}:1: file nfa_sprint4_review_fixes: review word in a file name, sprint id",
    f"{GO_REVIEW_FILE}:5: func TestSprint4ReviewFindings: sprint id",
)
GO_PLANT = f"{GO_PACKAGE}/sum_test.go"
PY_PLANT = f"{PY_PACKAGE}/test_sum.py"
SUMS = "class Sums(unittest.TestCase):\n    def test_sums(self):\n        self.assertEqual(1 + 2, 3)\n"


class TestNamesPlanted(support.DriverTest):
    def setUp(self):
        super().setUp()
        self.world.copy_gate()
        for rel, text in BASE.items():
            self.world.track(rel, text)

    def run_row(self, rel: str, text: str, **over: object) -> support.Run:
        """The registered row, its floor one file unless `over` says otherwise, over the world with one file more."""
        self.world.track(rel, text)
        self.world.commit()
        return self.world.run(registry=self.world.registry({**support.registry_row(ROW), "min_wants": 1, **over}))

    def assertNamed(self, run: support.Run, *wants: str) -> None:
        """The row red with exactly one failure line for each planted name: its hit, the first one the row's reason."""
        self.assertParityPassed(run, JOB)
        failed = [out for out in run.row_stdout(JOB, ROW).split("\n") if out.startswith("failed: ")]
        self.assertEqual(failed, [f"failed: {want}" for want in wants], run.stdout)
        self.assertRed(run, JOB, ROW, f"exit 1: {wants[0]}")

    def test_a_go_file_named_for_a_sprint_is_red(self):
        self.assertNamed(self.run_row(GO_SPRINT_FILE, GO_SPRINT_TEXT), GO_SPRINT_HIT)

    def test_a_go_test_named_for_a_wave_and_lane_is_red(self):
        run = self.run_row(GO_PLANT, 'package x\n\nimport "testing"\n\nfunc TestW2LaneX(t *testing.T) {}\n')
        self.assertNamed(run, f"{GO_PLANT}:5: func TestW2LaneX: lane or wave, review id with a digit")

    def test_a_go_helper_named_for_a_review_role_is_red(self):
        run = self.run_row(GO_PLANT, 'package x\n\nfunc bkStr() string { return "x" }\n')
        self.assertNamed(run, f"{GO_PLANT}:3: func bkStr: review-role or sprint-shorthand prefix")

    def test_a_python_method_named_for_a_pull_request_is_red(self):
        text = "import unittest\n\n\nclass Sums(unittest.TestCase):\n    def test_pr3_case(self):\n"
        run = self.run_row(PY_PLANT, text + "        self.assertEqual(1 + 2, 3)\n")
        self.assertNamed(run, f"{PY_PLANT}:5: method test_pr3_case: review id with a digit")

    def test_a_python_class_named_fix_is_red(self):
        run = self.run_row(PY_PLANT, "import unittest\n\n\n" + SUMS.replace("class Sums", "class Fix"))
        self.assertNamed(run, f"{PY_PLANT}:4: class Fix: review word alone")

    def test_a_python_helper_named_for_a_review_id_is_red(self):
        text = "import unittest\n\n\ndef _qb3_world():\n    return 3\n\n\n" + SUMS.replace("1 + 2", "_qb3_world()")
        self.assertNamed(self.run_row(PY_PLANT, text), f"{PY_PLANT}:4: func _qb3_world: review id with a digit")

    def test_a_python_module_named_for_a_lane_is_red(self):
        rel = f"{PY_PACKAGE}/test_f1_feed.py"
        run = self.run_row(rel, "import unittest\n\n\n" + SUMS)
        self.assertNamed(run, f"{rel}:1: file test_f1_feed: review id with a digit")

    def test_a_support_module_holding_a_history_named_class_is_red(self):
        rel = f"{PY_PACKAGE}/support_world.py"
        run = self.run_row(rel, "class BkWorld:\n    pass\n")
        self.assertNamed(run, f"{rel}:1: class BkWorld: review-role or sprint-shorthand prefix")

    def test_a_sprint_id_as_data_inside_a_body_is_green(self):
        # The const inside the function bears a sprint id as its name: the row judges top-level names only.
        go = 'package x\n\nimport "testing"\n\nfunc TestLogs(t *testing.T) {\n'
        go += '\tconst s1_1c_13 = "S1.1c-13"\n\tt.Log("S1.1c-13", s1_1c_13)\n}\n'
        py = "import unittest\n\n\nclass Logs(unittest.TestCase):\n    def test_logs(self):\n"
        py += '        self.assertEqual("s1_1c_13".upper(), "S1_1C_13")\n'
        self.world.track(f"{GO_PACKAGE}/log_test.go", go)
        run = self.run_row(f"{PY_PACKAGE}/test_log.py", py)
        self.assertParityPassed(run, JOB)
        # The row id written literally: teeth counts a pass only on a literal row id.
        self.assertRow(run, JOB, "testnames", True, f"covered {len(BASE) + 2}")

    def test_a_scope_listing_fewer_files_than_the_registered_floor_is_red(self):
        floor = support.registry_row(ROW)["min_wants"]
        run = self.run_row(PY_PLANT, "import unittest\n\n\n" + SUMS, min_wants=floor)
        self.assertParityPassed(run, JOB)
        self.assertRed(run, JOB, ROW, f"covered {len(BASE) + 1} < min_wants {floor}")

    def run_staged(self, rel: str, text: str) -> support.Run:
        """The row at T0 on a committed world with one file staged, not committed."""
        self.world.commit()
        self.world.track(rel, text)
        return self.world.run(registry=self.world.registry({**support.registry_row(ROW), "min_wants": 1}), tier="T0")

    def test_a_staged_history_named_file_is_refused_at_t0(self):
        run = self.run_staged(GO_SPRINT_FILE, GO_SPRINT_TEXT)
        self.assertNamed(run, GO_SPRINT_HIT)
        self.assertIn("GATE_COVERED 1\n", run.row_stdout(JOB, ROW), run.stdout)  # cut to the one staged file

    def test_a_staged_file_named_for_a_numbered_sprint_and_its_review_is_refused_at_t0(self):
        run = self.run_staged(GO_REVIEW_FILE, GO_REVIEW_TEXT)
        self.assertNamed(run, *GO_REVIEW_HITS)
        self.assertIn("GATE_COVERED 1\n", run.row_stdout(JOB, ROW), run.stdout)  # cut to the one staged file
