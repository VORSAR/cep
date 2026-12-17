"""The test-order row's planted proof: each way a Go test can lean on another test of its package, or stay out of the
row's sight, is red through the real row at the nightly tier, and a tree whose tests stand alone is green.

The world holds both Go modules: the root (gate/proofs's go.mod, with internal/control) and gate/proofs itself, each
with a package whose tests stand alone. Planted beside them, one package a run:
- a test that needs a package variable an earlier test writes, in the root module;
- one that needs an environment variable an earlier test sets, in gate/proofs, the module the runner's own scope
  cannot see;
- one that fails when another test ran before it, which only a shuffled run shows;
- one that skips itself when no test ran before it;
- one that leaves a file in the package's directory, which a later test could need;
- one that runs a subtest for each entry an earlier test writes, so none when it runs alone;
- one whose name the package's test listing gives as a benchmark's;
- one in a file that the build leaves out.
Every planted package passes `go test` in its own order, shown in each run by the `unit` row beside it: the red is the
row's own.
"""

from gate.proofs.drivers import support
from gate.runner import testorder

ROW = "test-order"
MODULE = "github.com/vorsar/cep/gate/proofs"  # both modules' path: the root's go.mod is a copy of gate/proofs's
PLANTED = "internal/planted"
HEAD = 'package planted\n\nimport (\n\t"os"\n\t"testing"\n)\n\nvar _ = os.Getenv\n\n'
VARIABLE = HEAD + (
    "var ready bool\n\nfunc TestAWrites(t *testing.T) { ready = true }\n\n"
    'func TestBReads(t *testing.T) {\n\tif !ready {\n\t\tt.Fatal("planted: no test wrote ready")\n\t}\n}\n'
)
ENVIRONMENT = HEAD + (
    'func TestAWrites(t *testing.T) { os.Setenv("PLANTED_READY", "1") }\n\n'
    'func TestBReads(t *testing.T) {\n\tif os.Getenv("PLANTED_READY") == "" {\n'
    '\t\tt.Fatal("planted: no test set PLANTED_READY")\n\t}\n}\n'
)
# The test that must run first stands first in the file; a seed's order passes it only when it draws it first of five.
AFTER = HEAD + (
    "var spoiled bool\n\n"
    'func TestAFirst(t *testing.T) {\n\tif spoiled {\n\t\tt.Fatal("planted: another test ran first")\n\t}\n}\n\n'
    + "\n".join(f"func TestSpoils{i}(t *testing.T) {{ spoiled = true }}\n" for i in range(4))
)
LEAVES = HEAD + (
    'func TestAWrites(t *testing.T) {\n\tif err := os.WriteFile("left.txt", nil, 0o600); err != nil {\n'
    "\t\tt.Fatal(err)\n\t}\n}\n"
)
FILLS = HEAD + (
    "var entries = map[string]bool{}\n\n"
    'func TestAFills(t *testing.T) { entries["one"], entries["two"] = true, true }\n\n'
    "func TestBReads(t *testing.T) {\n\tfor name := range entries {\n"
    "\t\tt.Run(name, func(t *testing.T) {})\n\t}\n}\n"
)
HIDES = HEAD + (
    'func TestMain(m *testing.M) {\n\tos.Stdout.WriteString("Benchmark")\n\tos.Exit(m.Run())\n}\n\n'
    "func TestHidden(t *testing.T) {}\n"
)
ALONE = f"{MODULE}/{PLANTED}: TestBReads"


class TestOrderPlanted(support.DriverTest):
    def run_over(self, test: str = "", root: str = "") -> support.Run:
        """The real row over the world, with `test` as the planted package's test file under the module at `root`."""
        self.world.copy_gate()
        self.world.copy_proofs_module("control")
        for rel in ("go.mod", "go.sum", "internal/control/control.go", "internal/control/control_test.go"):
            self.world.copy(f"gate/proofs/{rel}")
        if test:
            self.world.track(f"{root}{PLANTED}/planted.go", "package planted\n")
            self.world.track(f"{root}{PLANTED}/planted_test.go", test)
        self.world.commit()
        # The real row, its floor set to the one package every world's root module holds: gate/registry.json's
        # min_wants counts the repository's.
        row = dict(support.registry_row(ROW), min_wants=1)
        return self.world.run(registry=self.world.registry(support.UNIT_ROW, row), tier="nightly")

    def assertSuitePassed(self, run: support.Run, packages: int) -> None:
        """The root module's packages, the plant among them, pass go test in their own order."""
        self.assertRow(run, "test", "unit", True, f"covered {packages}")

    def test_the_row_catches_a_test_that_needs_a_variable_an_earlier_test_writes(self):
        run = self.run_over(VARIABLE)

        self.assertSuitePassed(run, 2)
        self.assertRed(run, ROW, ROW, f"exit 1: {ALONE} fails when it runs alone: exit 1")
        out = run.row_stdout(ROW, ROW)
        self.assertIn("repeat: CGO_ENABLED=0 go test -count=1 -v -run '^TestBReads$' ./internal/planted", out)
        self.assertIn("planted: no test wrote ready", out)

    def test_the_row_catches_a_test_that_needs_an_earlier_tests_environment_in_the_second_module(self):
        run = self.run_over(ENVIRONMENT, "gate/proofs/")

        self.assertSuitePassed(run, 1)
        self.assertRed(run, ROW, ROW, f"exit 1: {ALONE} fails when it runs alone: exit 1")
        out = run.row_stdout(ROW, ROW)
        self.assertIn("go -C gate/proofs test -count=1 -v -run '^TestBReads$' ./internal/planted", out)
        self.assertIn("planted: no test set PLANTED_READY", out)

    def test_the_row_catches_a_test_that_fails_when_another_ran_before_it(self):
        run = self.run_over(AFTER)

        self.assertSuitePassed(run, 2)
        out = run.row_stdout(ROW, ROW)
        seeds = [
            s for s in range(1, 6) if f"failed: {MODULE}/{PLANTED}: fails shuffled with seed {s}: TestAFirst" in out
        ]
        self.assertTrue(seeds, out)
        self.assertRed(
            run, ROW, ROW, f"exit 1: {MODULE}/{PLANTED}: fails shuffled with seed {seeds[0]}: TestAFirst: exit 1"
        )
        self.assertNotIn("runs alone", out)  # alone, every one of its tests passes

    def test_the_row_catches_a_test_that_skips_itself_when_it_runs_alone(self):
        run = self.run_over(VARIABLE.replace("t.Fatal", "t.Skip"))

        self.assertSuitePassed(run, 2)
        self.assertRed(run, ROW, ROW, f"exit 1: {ALONE} skips when it runs alone, and runs in the suite")

    def test_the_row_catches_a_test_that_leaves_a_file_in_its_packages_directory(self):
        run = self.run_over(LEAVES)

        self.assertSuitePassed(run, 2)
        package = f"{MODULE}/{PLANTED}"
        self.assertRed(
            run,
            ROW,
            ROW,
            f"exit 1: {package}: TestAWrites changes its package's directory: {PLANTED}/left.txt appeared",
        )

    def test_the_row_catches_a_test_that_runs_fewer_subtests_when_it_runs_alone(self):
        run = self.run_over(FILLS)

        self.assertSuitePassed(run, 2)
        out = run.row_stdout(ROW, ROW)
        line = f"{ALONE} runs other subtests alone than shuffled with seed "
        self.assertIn(line, out)
        seed = out.partition(line)[2].partition(":")[0]
        self.assertRed(run, ROW, ROW, f"exit 1: {line}{seed}: not alone: TestBReads/one, TestBReads/two")

    def test_the_row_catches_a_test_that_the_listing_names_as_a_benchmark(self):
        run = self.run_over(HIDES)

        self.assertSuitePassed(run, 2)
        line = f"{MODULE}/{PLANTED}: runs TestHidden shuffled with seed {testorder.SEEDS[0]}"
        self.assertRed(run, ROW, ROW, f"exit 1: {line}, and its test listing does not name it")

    def test_the_row_catches_a_test_file_that_the_build_leaves_out(self):
        run = self.run_over("//go:build race\n\n" + VARIABLE)

        self.assertSuitePassed(run, 2)
        left_out = f"this build leaves out {PLANTED}/planted_test.go: no test in it runs"
        self.assertRed(run, ROW, ROW, f"exit 1: {MODULE}/{PLANTED}: {left_out}")

    def test_the_row_passes_packages_whose_tests_stand_alone(self):
        run = self.run_over()

        self.assertParityPassed(run, ROW)
        self.assertRow(run, "test-order", "test-order", True, "covered 1")
        self.assertEqual(run.tail(), ["GATE PASSED", "exit: 0"], run.stdout)
        self.assertIn("2 tests ran alone; 2 packages in 2 modules", run.row_stdout(ROW, ROW))  # TestSign, in each
