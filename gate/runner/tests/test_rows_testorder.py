"""The test-order row over temporary Go modules, with the pinned go: each way a Go test can depend on another test of
its package is red through the row, naming the package and the test or the seed, the command that repeats it and the
end of its output; a package whose tests stand alone is green.

Every planted package passes `go test` in its own order (the unit row runs over the same tree in the first test), so
it is the row's runs, alone and shuffled, that turn it red.
"""

import os
import signal
import subprocess
import unittest

from gate import wait
from gate.runner.tests import support
from gate.runner.tests.support_rows_go import GoRows, wrapper

PROOFS_MOD = "module github.com/vorsar/cep/gate/proofs\n\ngo 1.27.0\n"
LEAKY = "gate/proofs/internal/leaky"  # the planted package the row expects to fail
HEAD = 'package p\n\nimport (\n\t"os"\n\t"testing"\n)\n\nvar _ = os.Getenv\n\n'
CLEAN = HEAD + (
    "func TestOne(t *testing.T) {}\n\n"
    'func TestTwo(t *testing.T) {\n\tt.Run("a b", func(t *testing.T) {})\n}\n\n'
    'func FuzzSeeds(f *testing.F) {\n\tf.Add("x")\n\tf.Fuzz(func(t *testing.T, s string) {})\n}\n\n'
    'func Example() {\n\tos.Stdout.WriteString("x")\n\t// Output: x\n}\n\n'
    'func BenchmarkNever(b *testing.B) { b.Fatal("a benchmark ran") }\n'
)
VARIABLE = HEAD + (
    "var ready bool\n\n"
    "func TestAWrites(t *testing.T) { ready = true }\n\n"
    'func TestBReads(t *testing.T) {\n\tif !ready {\n\t\tt.Fatal("ready was never set")\n\t}\n}\n'
)
ENVIRONMENT = HEAD + (
    'func TestAWrites(t *testing.T) { os.Setenv("PLANTED_READY", "1") }\n\n'
    'func TestBReads(t *testing.T) {\n\tif os.Getenv("PLANTED_READY") == "" {\n'
    '\t\tt.Fatal("no PLANTED_READY")\n\t}\n}\n'
)
# The first in the file's order, so the suite passes; each of the four others spoils it, so a seed's order passes it
# only when it draws this test first of five.
AFTER = HEAD + (
    "var spoiled bool\n\n"
    'func TestAFirst(t *testing.T) {\n\tif spoiled {\n\t\tt.Fatal("another test ran first")\n\t}\n}\n\n'
    + "\n".join(f"func TestSpoils{i}(t *testing.T) {{ spoiled = true }}\n" for i in range(4))
)
SKIPS = VARIABLE.replace("t.Fatal", "t.Skip")
SKIPS_BELOW = SKIPS.replace(
    "func TestBReads(t *testing.T) {",
    'func TestBReads(t *testing.T) {\n\tt.Run("sub", reads)\n}\n\nfunc reads(t *testing.T) {',
)

# The second needs the file the first leaves at LEFT.
LEAVES = HEAD + (
    "func TestAWrites(t *testing.T) {\n\tif err := os.WriteFile(LEFT, nil, 0o600); err != nil {\n"
    "\t\tt.Fatal(err)\n\t}\n}\n\n"
    "func TestBReads(t *testing.T) {\n\tif _, err := os.Stat(LEFT); err != nil {\n"
    '\t\tt.Fatal("no file was left")\n\t}\n}\n'
)
LEAVES_IN_PLACE = LEAVES.replace("LEFT", '"left.txt"')
LEAVES_IN_TEMP = LEAVES.replace("LEFT", 'os.TempDir()+"/left.txt"')
# TestMain's print stands on the listing's first line, before the first test's name.
PRINTS = HEAD + (
    'func TestMain(m *testing.M) {\n\tos.Stdout.WriteString("setup: ")\n\tos.Exit(m.Run())\n}\n\n'
    "func TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) {}\n"
)
# The second checks one subtest for each entry the first writes: two in the suite's order, none when it runs alone.
FILLS = HEAD + (
    "var entries = map[string]bool{}\n\n"
    'func TestAFills(t *testing.T) { entries["one"], entries["two"] = true, true }\n\n'
    "func TestBChecks(t *testing.T) {\n\tfor name := range entries {\n"
    "\t\tt.Run(name, func(t *testing.T) {})\n\t}\n}\n"
)


class TestOrder(GoRows):
    SCOPE = ("go", "./...")

    def setUp(self):
        super().setUp()
        self.track("gate/proofs/go.mod", PROOFS_MOD)
        self.package("gate/proofs/internal/control", CLEAN)

    def package(self, directory, test):
        self.track(f"{directory}/a.go", "package p\n")
        self.track(f"{directory}/a_test.go", test)

    def order_row(self, *args):
        return self.row(
            "test-order",
            command=wrapper("testorder", *args),
            expected_scope=self.SCOPE,
            job="test-order",
            timeout_s=200,
        )

    def order(self, *args):
        self.run_rows([self.order_row(*args)])
        return self.reason("test-order", "test-order")

    def out(self):
        return self.stdout("test-order", "test-order")

    def assertFinding(self, line, repeat, tail):
        """The row's output holds the failure line, and above it the command that repeats it and its output's end."""
        lines = self.out().splitlines()
        self.assertIn(f"failed: {line}", lines)
        at = lines.index(line)
        self.assertEqual(lines[at + 1], f"    repeat: {repeat}")
        block = []
        for shown in lines[at + 2 :]:
            if not shown.startswith("    | "):
                break
            block.append(shown)
        self.assertTrue(any(tail in shown for shown in block), self.out())

    def test_a_package_whose_tests_stand_alone_passes_and_every_test_ran_alone(self):
        self.package("a", CLEAN)
        self.track("b/b.go", "package b\n")
        unit = self.row("unit", command=wrapper("unit"), expected_scope=self.SCOPE, job="test")
        self.run_rows([unit, self.order_row()])
        self.assertEqual(self.reason("unit", "test"), "covered 2")
        self.assertEqual(self.reason("test-order", "test-order"), "covered 2")
        # a and control: two tests, a fuzz target and an example each, and no benchmark; b has no test.
        self.assertIn(
            "8 tests ran alone; 3 packages in 2 modules, those with tests shuffled with seeds 5 11546 19163 18962 "
            "26585 536 17554 11544 533, one of more than 60 tests with the first 5\n",
            self.out(),
        )

    def test_a_test_that_needs_an_earlier_tests_write_to_a_package_variable_is_red(self):
        self.package("a", VARIABLE)
        self.assertEqual(self.order(), "exit 1: ex.com/m/a: TestBReads fails when it runs alone: exit 1")
        self.assertFinding(
            "ex.com/m/a: TestBReads fails when it runs alone: exit 1",
            "CGO_ENABLED=0 go test -count=1 -v -run '^TestBReads$' ./a",
            "ready was never set",
        )
        self.assertNotIn("TestAWrites fails", self.out())

    def test_a_test_that_needs_an_earlier_tests_environment_variable_is_red(self):
        self.package("a", ENVIRONMENT)
        self.assertEqual(self.order(), "exit 1: ex.com/m/a: TestBReads fails when it runs alone: exit 1")
        self.assertIn("no PLANTED_READY", self.out())

    def test_a_test_that_fails_when_another_ran_before_it_is_red_naming_the_seed(self):
        self.package("a", AFTER)
        self.assertRegex(self.order(), r"^exit 1: ex\.com/m/a: fails shuffled with seed \d+: TestAFirst: exit 1$")
        self.assertNotIn("alone: ", self.out())
        line = next(x for x in self.out().splitlines() if x.startswith("ex.com/m/a: fails shuffled"))
        seed = line.partition("seed ")[2].partition(":")[0]
        self.assertFinding(line, f"CGO_ENABLED=0 go test -count=1 -v -shuffle={seed} ./a", "another test ran first")

    def test_a_test_that_skips_itself_when_alone_is_red_and_said_to_run_in_the_suite(self):
        self.package("a", SKIPS)
        line = "ex.com/m/a: TestBReads skips when it runs alone, and runs in the suite"
        self.assertEqual(self.order(), f"exit 1: {line}")
        self.assertFinding(line, "CGO_ENABLED=0 go test -count=1 -v -run '^TestBReads$' ./a", "ready was never set")
        self.assertNotIn("skips TestBReads shuffled", self.out())  # named once

    def test_a_subtest_that_skips_when_its_test_runs_alone_is_red(self):
        self.package("a", SKIPS_BELOW)
        self.assertEqual(
            self.order(),
            "exit 1: ex.com/m/a: TestBReads skips when it runs alone (TestBReads/sub), and runs in the suite",
        )

    def test_a_test_that_leaves_a_file_in_the_packages_directory_is_red_naming_it_and_the_file(self):
        # Whether the test that needs the file finds it depends on which of the two runs first: only the finding on the
        # test that leaves it is certain.
        self.package("a", LEAVES_IN_PLACE)
        self.assertRegex(self.order(), r"^exit 1: ")
        out = self.out()
        self.assertIn(
            "ex.com/m/a: TestAWrites changes its package's directory: a/left.txt was written\n"
            "    repeat: CGO_ENABLED=0 go test -count=1 -v -run '^TestAWrites$' ./a\n",
            out,
        )
        self.assertNotIn("TestBReads changes", out)
        self.assertIn("\nGATE_COVERED 1\n", out)

    def test_a_test_that_needs_a_file_another_left_in_the_temporary_folder_is_red(self):
        self.package("a", LEAVES_IN_TEMP)
        self.assertEqual(self.order(), "exit 1: ex.com/m/a: TestBReads fails when it runs alone: exit 1")
        self.assertIn("no file was left", self.out())

    def test_a_test_that_runs_fewer_subtests_when_alone_is_red_naming_them(self):
        self.package("a", FILLS)
        self.assertRegex(
            self.order(),
            r"^exit 1: ex\.com/m/a: TestBChecks runs other subtests alone than shuffled with seed [0-9]+: "
            r"not alone: TestBChecks/one, TestBChecks/two$",
        )
        self.assertIn("\n    repeat: CGO_ENABLED=0 go test -count=1 -v -run '^TestBChecks$' ./a\n", self.out())
        self.assertNotIn("TestAFills runs", self.out())

    def test_a_listing_with_a_line_that_is_no_tests_name_is_red_and_its_package_is_not_counted(self):
        self.package("a", PRINTS)
        line = "ex.com/m/a: its test listing holds a line that is no test's name: 'setup: TestA'"
        self.assertEqual(self.order(), f"exit 1: {line}")
        self.assertFinding(line, "CGO_ENABLED=0 go test -count=1 -v -list '.*' ./a", "setup: TestA")
        self.assertIn("\nGATE_COVERED 0\n", self.out())

    def test_a_package_whose_test_file_the_build_leaves_out_is_red_and_not_counted(self):
        self.package("a", "//go:build race\n\n" + CLEAN)
        self.package("b", CLEAN)
        line = "ex.com/m/a: this build leaves out a/a_test.go: no test in it runs"
        self.assertEqual(self.order(), f"exit 1: {line}")
        self.assertIn("\nGATE_COVERED 1\n", self.out())

    def test_a_directory_go_lists_no_package_for_is_red_when_it_holds_a_test_file(self):
        self.package("a", CLEAN)
        self.track("b/c/b_test.go", "//go:build race\n\n" + CLEAN)
        self.track("other/go.mod", "module ex.com/other\n\ngo 1.27.0\n")
        skipped = (
            "_off/off_test.go",
            "b/.off/off_test.go",
            "other/o_test.go",
        )  # no ./... of the two modules holds them
        for path in skipped:
            self.track(path, CLEAN)
        self.order()
        self.assertEqual(
            [line for line in self.out().splitlines() if line.startswith("failed: ")],
            [
                f"failed: ./{os.path.dirname(path)}: this build leaves out {path}: no test in it runs"
                for path in sorted((*skipped, "b/c/b_test.go"))
            ],
        )
        self.assertIn("\nGATE_COVERED 1\n", self.out())

    def test_a_test_file_among_a_packages_test_data_is_no_finding(self):
        # It is input of the package's own tests, as a tool's test reads planted Go code there.
        self.package("a", CLEAN)
        self.track("a/testdata/planted/p_test.go", "//go:build race\n\n" + VARIABLE)
        self.assertEqual(self.order(), "covered 1")

    def test_the_second_modules_packages_run_too_and_their_commands_name_the_module(self):
        self.package("a", CLEAN)
        self.package("gate/proofs/internal/planted", VARIABLE)
        path = "github.com/vorsar/cep/gate/proofs/internal/planted"
        self.assertEqual(self.order(), f"exit 1: {path}: TestBReads fails when it runs alone: exit 1")
        self.assertIn("go -C gate/proofs test -count=1 -v -run '^TestBReads$' ./internal/planted", self.out())

    def test_a_second_module_with_no_package_is_red(self):
        self.package("a", CLEAN)
        self.git("rm", "-q", "-r", "-f", "gate/proofs/internal")
        self.assertEqual(self.order(), "exit 1: go list ./... in gate/proofs: no package")

    def test_a_package_that_does_not_build_is_red_and_the_others_still_run(self):
        self.package("a", 'package p\n\nvar x int = "s"\n')
        self.package("b", VARIABLE)
        line = "ex.com/m/a: its test binary does not build: exit 1"
        self.assertEqual(self.order(), f"exit 1: {line}")
        self.assertFinding(line, "CGO_ENABLED=0 go test -count=1 -v -run '^$' ./a", "cannot use")
        self.assertIn("failed: ex.com/m/b: TestBReads fails when it runs alone: exit 1", self.out())
        self.assertIn("\nGATE_COVERED 1\n", self.out())

    def test_a_planted_package_red_by_design_is_expected_red(self):
        self.package("a", CLEAN)
        self.package(LEAKY, 'package p\n\nimport "testing"\n\nfunc TestStart(t *testing.T) { t.Fatal("planted") }\n')
        self.assertEqual(self.order(), "covered 1")
        self.assertIn(f"github.com/vorsar/cep/{LEAKY}: fails by design", self.out())

    def test_a_planted_package_that_no_longer_fails_is_red(self):
        self.package("a", CLEAN)
        self.package(LEAKY, CLEAN)
        self.assertEqual(
            self.order(),
            f"exit 1: github.com/vorsar/cep/{LEAKY}: fails by design, and no run of it failed: take it out of "
            "RED_BY_DESIGN",
        )

    def test_a_planted_package_that_does_not_build_is_red(self):
        self.package("a", CLEAN)
        self.package(LEAKY, 'package p\n\nvar x int = "s"\n')
        self.assertEqual(self.order(), f"exit 1: github.com/vorsar/cep/{LEAKY}: its test binary does not build: exit 1")

    def test_an_argument_is_a_usage_failure_before_go_runs(self):
        self.package("a", VARIABLE)
        self.assertEqual(self.order("./a"), "exit 1: usage: the row takes no argument, not './a'")

    def test_a_stopped_row_leaves_no_test_process(self):
        self.assertNothingOutlives(signal.SIGTERM)

    def test_a_killed_row_leaves_no_test_process_and_no_temporary_folder(self):
        self.assertNothingOutlives(signal.SIGKILL)

    def assertNothingOutlives(self, signum):
        # The row's own process group alone is told to stop, as the runner tells it; the test binary is in a session of
        # its own, and the child the test started holds the witness.
        w = self.witness("held")
        self.package("a", HOLDS.replace("FIFO", w.path))
        row_dir = os.path.join(self.root, "row")
        os.mkdir(row_dir)
        tmp = os.path.join(self.root, "tmp")
        os.mkdir(tmp)
        env = {**support.go_env(), "GATE_ROW_DIR": row_dir, "VORSAR_CEP_WORKERS": "2", "TMPDIR": tmp}
        with open(os.path.join(self.root, "row.out"), "wb") as out:
            proc = subprocess.Popen(
                wrapper("testorder"),
                cwd=self.repo,
                env=env,
                stdin=subprocess.DEVNULL,
                stdout=out,
                stderr=out,
                start_new_session=True,
            )
        self.addCleanup(proc.wait)
        self.addCleanup(proc.kill)
        w.started(1)
        os.killpg(proc.pid, signum)
        self.assertNotEqual(proc.wait(timeout=wait.DEFAULT_CAP_S), 0)
        w.gone()
        wait.until("the row's temporary folder to be gone", lambda: not os.listdir(tmp))


# A test that starts a child in its own process group, waits until the child holds the witness, then never ends.
HOLDS = (
    'package p\n\nimport (\n\t"os/exec"\n\t"testing"\n\t"time"\n)\n\n'
    "func TestHolds(t *testing.T) {\n"
    '\tcmd := exec.Command("/bin/sh", "-c", "exec 3>FIFO; printf s >&3; exec sleep 600")\n'
    "\tif err := cmd.Start(); err != nil {\n\t\tt.Fatal(err)\n\t}\n"
    "\ttime.Sleep(time.Hour)\n}\n"
)


if __name__ == "__main__":
    unittest.main()
