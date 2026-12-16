"""testorder's runner over temporary Go packages, with the pinned go: the runs that end in no verdict of go's own (a
hang, a TestMain that runs nothing, an exit inside a test), and what is left running after each. The order plants
themselves go through the row (test_rows_testorder)."""

import os
import unittest

from gate.runner import testorder
from gate.runner.tests import support
from gate.runner.tests.support_rows_go import MOD

SHORT = testorder.Limits(alone_s=2, shuffled_s=2, margin_s=2)  # for the packages that hang
TESTS = 'package p\n\nimport (\n\t"os"\n\t"os/exec"\n\t"strings"\n\t"testing"\n\t"time"\n)\n\n'
TESTS += "var (\n\t_ = os.Exit\n\t_ = exec.Command\n\t_ = strings.HasPrefix\n\t_ = time.Sleep\n)\n\n"
OK = "func TestOk(t *testing.T) {}\n"
ENV = {"VORSAR_CEP_WORKERS": "4"}


def ended(out="", err="", code=0, killed=False):
    return testorder.Ended(code, killed, out, err)


class Order(support.GateTest):
    def check(self, test, limits=testorder.LIMITS):
        """The report over one package, a, whose test file is TESTS and `test`."""
        self.write("go.mod", MOD)
        self.write("a/a.go", "package p\n")
        self.write("a/a_test.go", TESTS + test)
        out = os.path.join(self.root, "out")
        os.mkdir(out)
        env = {**support.go_env(), **ENV}
        packages = testorder.list_packages(self.repo, ".", ["./..."], env, out)
        self.assertEqual([p.path for p in packages], ["ex.com/m/a"])
        report = testorder.check(packages, root=self.repo, env=env, out_dir=out, at_once=4, limits=limits)
        self.assertEqual(os.listdir(out), [], "a run's output or a test binary was left")
        return report

    def whats(self, report):
        return [f.what for f in report.findings]

    def test_a_test_that_hangs_when_alone_is_named_and_ends_its_packages_runs(self):
        report = self.check(
            "var ready bool\n\nfunc TestA(t *testing.T) { ready = true }\n\n"
            "func TestB(t *testing.T) {\n\tfor !ready {\n\t\ttime.Sleep(time.Millisecond)\n\t}\n}\n",
            SHORT,
        )
        self.assertEqual(self.whats(report), ["ex.com/m/a: TestB hangs when it runs alone: test timed out after 2s"])
        self.assertTrue(any("TestB" in line for line in report.findings[0].tail), report.findings[0].tail)
        self.assertEqual(report.complete, frozenset(), "a package with a hang is not complete")

    def test_a_binary_that_outlives_its_own_timeout_is_stopped_from_outside(self):
        # TestMain hangs before m.Run starts go's own timer, and only when a test is to run: the listing still works.
        report = self.check(
            "func TestMain(m *testing.M) {\n\tfor _, a := range os.Args {\n"
            '\t\tif strings.HasPrefix(a, "-test.run=") {\n\t\t\ttime.Sleep(time.Hour)\n\t\t}\n\t}\n'
            "\tos.Exit(m.Run())\n}\n\n" + OK,
            SHORT,
        )
        self.assertEqual(
            self.whats(report),
            ["ex.com/m/a: TestOk hangs when it runs alone: stopped from outside, past its -test.timeout"],
        )
        # The QUIT's dump says where it waits.
        self.assertTrue(any("goroutine 1" in line for line in report.findings[0].tail), report.findings[0].tail)

    def test_a_test_that_is_never_run_is_a_finding_though_the_binary_exits_0(self):
        report = self.check(
            "func TestMain(m *testing.M) {\n\tfor _, a := range os.Args {\n"
            '\t\tif strings.HasPrefix(a, "-test.list=") {\n\t\t\tos.Exit(m.Run())\n\t\t}\n\t}\n\tos.Exit(0)\n}\n\n' + OK
        )
        self.assertEqual(
            self.whats(report),
            ["ex.com/m/a: TestOk did not run to its end alone, though its binary exited 0"]
            + [
                f"ex.com/m/a: never ran TestOk to its end shuffled with seed {seed}, though its binary exited 0"
                for seed in (1, 2, 3, 4, 5)
            ],
        )

    def test_a_package_whose_test_files_hold_no_test_has_nothing_to_run(self):
        # A package set up for its tests before it has one: its one test file holds the leak step's TestMain.
        report = self.check("func TestMain(m *testing.M) { os.Exit(m.Run()) }\n")
        self.assertEqual((report.findings, report.alone, report.complete), ((), 0, frozenset({"ex.com/m/a"})))

    def test_a_test_binary_that_lists_none_of_its_tests_is_a_finding(self):
        # What TestMain prints is not a listed test.
        report = self.check(
            'func TestMain(m *testing.M) {\n\tos.Stdout.WriteString("set up\\n")\n\tos.Exit(0)\n}\n\n' + OK
        )
        self.assertEqual(self.whats(report), ["ex.com/m/a: its test files hold tests, and its test binary lists none"])
        self.assertEqual(report.complete, frozenset())

    def test_a_package_of_benchmarks_alone_has_nothing_to_run(self):
        report = self.check('func BenchmarkB(b *testing.B) { b.Fatal("ran") }\n')
        self.assertEqual((report.findings, report.alone, report.complete), ((), 0, frozenset({"ex.com/m/a"})))

    def test_a_test_that_exits_0_from_inside_is_a_failure_not_a_pass(self):
        report = self.check("func TestExit(t *testing.T) { os.Exit(0) }\n")
        self.assertEqual(self.whats(report)[0], "ex.com/m/a: TestExit fails when it runs alone: exit 2")

    def test_a_result_line_a_test_prints_is_not_read_as_gos(self):
        report = self.check(
            'func TestPrints(t *testing.T) { os.Stdout.WriteString("--- SKIP: TestPrints (0.00s)\\n") }\n'
        )
        self.assertEqual(report.findings, ())

    def test_a_process_a_test_leaves_running_ends_with_the_tests_run(self):
        w = self.witness("held")
        report = self.check(
            "func TestLeaves(t *testing.T) {\n"
            f'\tcmd := exec.Command("/bin/sh", "-c", "exec 3>{w.path}; printf s >&3; echo held; exec sleep 600")\n'
            "\tout, err := cmd.StdoutPipe()\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n"
            "\tif err := cmd.Start(); err != nil {\n\t\tt.Fatal(err)\n\t}\n"
            "\tif _, err := out.Read(make([]byte, 5)); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n"
        )
        self.assertEqual(report.findings, ())
        w.started(6)  # one child of the run alone, one of each seed's
        w.gone()


class Judging(unittest.TestCase):
    def test_a_failed_shuffled_run_names_each_failed_test_in_the_packages_order(self):
        out = "\x16--- FAIL: TestB (0.00s)\n\x16--- PASS: TestC (0.00s)\n\x16--- FAIL: TestA (0.00s)\n"
        self.assertEqual(
            testorder.shuffled_problem(3, ["TestA", "TestB", "TestC"], ended(out, code=1)),
            "fails shuffled with seed 3: TestA, TestB: exit 1",
        )

    def test_a_failed_shuffled_run_that_names_no_test_says_so(self):
        self.assertEqual(
            testorder.shuffled_problem(1, ["TestA"], ended("\x16--- PASS: TestA (0.00s)\n", code=1)),
            "fails shuffled with seed 1: no test is named: exit 1",
        )

    def test_a_test_that_skips_only_in_a_seeds_order_is_named_there(self):
        out = "\x16--- SKIP: TestA (0.00s)\n\x16--- PASS: TestB (0.00s)\n"
        self.assertEqual(
            testorder.shuffled_problem(2, ["TestA", "TestB"], ended(out)), "skips TestA shuffled with seed 2"
        )
        self.assertEqual(testorder.shuffled_problem(2, ["TestA", "TestB"], ended(out), {"TestA"}), "")

    def test_the_tail_is_the_end_of_each_output_without_gos_marks(self):
        n = testorder.TAIL_LINES
        out = "".join(f"\x16line {i}\n" for i in range(n + 5))
        self.assertEqual(ended(out, "leak\n").tail(), (*(f"line {i}" for i in range(5, n + 5)), "leak"))

    def test_the_tail_of_a_crash_starts_where_go_says_what_happened(self):
        n = testorder.TAIL_LINES
        err = "noise\npanic: test timed out after 2s\n" + "".join(f"goroutine {i}\n" for i in range(n))
        self.assertEqual(
            ended("", err).tail(), ("panic: test timed out after 2s", *(f"goroutine {i}" for i in range(n - 1)))
        )


if __name__ == "__main__":
    unittest.main()
