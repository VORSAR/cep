"""testorder's runner over temporary Go packages, with the pinned go: the runs that end in no verdict of go's own (a
hang, a TestMain that runs nothing, an exit inside a test), and what is left running after each. The order plants
themselves go through the row (test_rows_testorder)."""

import itertools
import json
import os
import re
import subprocess
import tempfile
import unittest
from unittest import mock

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


class OrderTest(support.GateTest):
    def check(self, test, limits=testorder.LIMITS, at_once=4, imports=()):
        """The report over one package, a, whose test file is TESTS, with imports added to its own, and `test`."""
        self.write("go.mod", MOD)
        self.write("a/a.go", "package p\n")
        self.write(
            "a/a_test.go", TESTS.replace("import (\n", "".join(["import (\n", *(f'\t"{i}"\n' for i in imports)])) + test
        )
        return self.check_tree(["ex.com/m/a"], limits, at_once)

    def check_tree(self, paths, limits=testorder.LIMITS, at_once=4):
        """The report over the tree's packages, whose import paths are `paths`."""
        out, tmp = os.path.join(self.root, "out"), os.path.join(self.root, "tmp")
        os.mkdir(out)
        os.mkdir(tmp)
        env = {**support.go_env(), **ENV}
        packages = testorder.list_packages(self.repo, ".", ["./..."], env, out)
        self.assertEqual([p.path for p in packages], paths)
        with mock.patch.object(tempfile, "tempdir", tmp):
            report = testorder.check(packages, root=self.repo, env=env, out_dir=out, at_once=at_once, limits=limits)
        self.assertEqual(os.listdir(out), [], "a run's output or a test binary was left")
        self.assertEqual(os.listdir(tmp), [], "a run's temporary folder was left")
        return report

    def whats(self, report):
        return [f.what for f in report.findings]


class Order(OrderTest):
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
                for seed in sorted(testorder.SEEDS)
            ],
        )

    def test_a_package_whose_test_files_hold_no_test_has_nothing_to_run(self):
        # A package set up for its tests before it has one: its one test file holds the leak step's TestMain.
        report = self.check("func TestMain(m *testing.M) { os.Exit(m.Run()) }\n")
        self.assertEqual((report.findings, report.alone, report.complete), ((), 0, frozenset({"ex.com/m/a"})))

    def test_a_test_binary_that_lists_none_of_its_tests_is_a_finding(self):
        report = self.check("func TestMain(m *testing.M) { os.Exit(0) }\n\n" + OK)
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
        w.started(1 + len(testorder.SEEDS))  # one child of the run alone, one of each seed's
        w.gone()


def test_func(name, body):
    return f"func {name}(t *testing.T) {{\n\t{body}\n}}\n"


def writes(path, flags="os.O_CREATE|os.O_WRONLY", text="x"):
    """Go code that writes text to a path and fails the test when it cannot."""
    return (
        f"if f, err := os.OpenFile({path!r}, {flags}, 0o600); err != nil {{ t.Fatal(err) }} "
        f'else if _, err := f.WriteString("{text}"); err != nil {{ t.Fatal(err) }} else {{ f.Close() }}'
    ).replace("'", '"')


class LeftBehind(OrderTest):
    """A run leaves its package's directory as it was: what it adds, changes or takes away is named with the test."""

    IDLE = test_func("TestIdle", "time.Sleep(20 * time.Millisecond)")

    def left(self, test, at_once=4):
        return self.whats(self.check(test + self.IDLE, at_once=at_once))

    def test_only_the_test_that_leaves_the_file_is_named_though_others_run_beside_it(self):
        self.assertEqual(
            self.left(test_func("TestLeaves", writes("left.txt"))),
            ["ex.com/m/a: TestLeaves changes its package's directory: a/left.txt was written"],
        )

    def test_a_tracked_file_a_test_changes_or_removes_is_named(self):
        self.track("a/testdata/kept.txt", "kept\n")
        self.track("a/testdata/gone.txt", "gone\n")
        changes = test_func("TestChanges", writes("testdata/kept.txt", "os.O_APPEND|os.O_WRONLY", "more"))
        removes = test_func("TestRemoves", '_ = os.Remove("testdata/gone.txt")')
        self.assertEqual(
            self.left(changes + removes, at_once=1),
            [
                "ex.com/m/a: TestChanges changes its package's directory: a/testdata/kept.txt changed",
                "ex.com/m/a: its directory changed while TestRemoves ran, which does not change it when it runs again: "
                "a/testdata/gone.txt is gone",
            ],
        )

    def test_a_file_a_later_test_removes_is_still_named(self):
        # One at a time and in this order, so the last test always takes away what the first one left.
        test = test_func("TestA", writes("left.txt")) + test_func("TestZ", '_ = os.Remove("left.txt")')
        self.assertEqual(
            self.left(test, at_once=1), ["ex.com/m/a: TestA changes its package's directory: a/left.txt was written"]
        )

    def test_the_finding_is_the_same_when_go_test_ran_in_the_tree_before(self):
        # An earlier `go test`, or the unit row beside this one, leaves what the tests write: the file that is not
        # git's stands there before the first run, and git's own file holds the new bytes already.
        self.write("go.mod", MOD)
        self.track("a/kept.txt", "kept\n")
        changes = test_func("TestChanges", writes("kept.txt", "os.O_TRUNC|os.O_WRONLY"))
        leaves = test_func("TestLeaves", writes("left.txt"))
        self.write("a/a_test.go", TESTS + changes + leaves)
        first = self.whats(self.check_tree(["ex.com/m/a"]))
        self.assertEqual(
            first,
            [
                "ex.com/m/a: TestChanges changes its package's directory: a/kept.txt changed",
                "ex.com/m/a: TestLeaves changes its package's directory: a/left.txt was written",
            ],
        )
        with open(os.path.join(self.repo, "a", "kept.txt")) as f:
            self.assertEqual((f.read(), os.path.exists(os.path.join(self.repo, "a", "left.txt"))), ("x", True))
        for folder in ("out", "tmp"):
            os.rmdir(os.path.join(self.root, folder))
        self.assertEqual(self.whats(self.check_tree(["ex.com/m/a"])), first)

    def test_a_change_no_run_makes_again_is_red_naming_the_runs_of_that_time(self):
        once = 'if _, err := os.Stat("once.txt"); err == nil { return }\n' + writes("once.txt")
        self.assertEqual(
            self.left(test_func("TestOnce", once), at_once=1),
            [
                "ex.com/m/a: its directory changed while TestOnce ran, which does not change it when it runs again: "
                "a/once.txt was written"
            ],
        )

    def test_a_file_git_ignores_is_named_only_when_a_run_is_seen_writing_it(self):
        self.track(".gitignore", "*.log\ntmp/\n")
        # The once-written file stands for another program's: no run writes it when it runs again.
        once = 'if _, err := os.Stat("tmp"); err == nil { return }\n_ = os.Mkdir("tmp", 0o700)\n'
        self.assertEqual(
            self.left(test_func("TestLogs", writes("run.log")) + test_func("TestOnce", once + writes("tmp/x"))),
            ["ex.com/m/a: TestLogs changes its package's directory: a/run.log was written"],
        )

    def test_a_test_that_leaves_its_directory_as_it_was_is_no_finding(self):
        self.track("a/golden.txt", "x")
        brief = '\nt.Cleanup(func() { os.Remove("brief.txt") })\ntime.Sleep(50 * time.Millisecond)'
        clean = (
            test_func("TestGolden", writes("golden.txt"))  # git's file, written again with the same bytes
            + test_func("TestCleans", writes("brief.txt") + brief)
            + test_func("TestTemp", 'f, _ := os.Create(t.TempDir() + "/x")\nf.Close()')
        )
        self.assertEqual(self.left(clean), [])

    ELSEWHERE = "ex.com/m/b: TestLeaves changes files outside its package's directory: "

    def left_elsewhere(self, *written, root=""):
        """What is found when package b's test leaves each of those paths, named from its directory, beside package a,
        whose test leaves nothing, and a package at the tree's root when there is a test for it."""
        self.write("go.mod", MOD)
        self.write("a/a_test.go", TESTS + self.IDLE)
        self.write("b/b_test.go", TESTS + test_func("TestLeaves", "\n".join(map(writes, written))) + self.IDLE)
        if root:
            self.write("root_test.go", TESTS + root)
        return self.whats(self.check_tree([*(["ex.com/m"] if root else []), "ex.com/m/a", "ex.com/m/b"]))

    def test_a_file_left_in_another_packages_directory_or_in_none_is_named_with_the_test(self):
        self.assertEqual(
            self.left_elsewhere("../a/left.txt", "../shared.txt"),
            [self.ELSEWHERE + "a/left.txt was written, shared.txt was written"],
        )

    def test_an_ignored_file_left_in_another_packages_directory_or_in_none_is_named_with_the_test(self):
        self.track(".gitignore", "*.log\ntmp/\n")
        self.assertEqual(
            self.left_elsewhere("../a/left.log", "../out.log"),
            [self.ELSEWHERE + "a/left.log was written, out.log was written"],
        )

    def test_an_ignored_file_left_in_the_root_packages_directory_is_named_with_the_test(self):
        # The package at the tree's root holds whatever no other package does.
        self.track(".gitignore", "*.log\n")
        self.assertEqual(self.left_elsewhere("../out.log", root=self.IDLE), [self.ELSEWHERE + "out.log was written"])

    def test_a_file_outside_the_package_that_no_run_makes_again_is_red_unless_git_ignores_it(self):
        self.track(".gitignore", "*.log\n")
        once = "".join(
            f'if _, err := os.Stat("../{name}"); err != nil {{ {writes(f"../{name}")} }}\n'
            for name in ("once.log", "once.txt")
        )
        self.assertEqual(
            self.left(test_func("TestOnce", once)),
            ["the tree: its files outside the tested packages' directories changed: once.txt was written"],
        )

    def test_every_run_has_an_empty_temporary_folder_of_its_own_and_none_is_left(self):
        seen = os.path.join(self.root, "seen")
        os.mkdir(seen)
        body = (
            "entries, err := os.ReadDir(os.TempDir())\n"
            'if err != nil || len(entries) != 0 { t.Fatalf("not empty: %v, %v", entries, err) }\n'
            'name := strings.ReplaceAll(os.TempDir(), "/", "|")\n'
            f'if err := os.WriteFile("{seen}/"+name, nil, 0o600); err != nil {{ t.Fatal(err) }}\n'
            'if err := os.Mkdir(os.TempDir()+"/left", 0o500); err != nil { t.Fatal(err) }'
        )
        self.assertEqual(self.left(test_func("TestTemp", body)), [])
        folders = [name.replace("|", "/") for name in os.listdir(seen)]
        self.assertEqual(len(folders), 1 + len(testorder.SEEDS), folders)
        self.assertEqual([f for f in folders if os.path.exists(f)], [])


class Blame(support.GateTest):
    """The same findings whichever runs were going when a change was first seen. The runs are scripted: each writes
    its test's files at once, then holds still while the runs planned inside it go from start to end."""

    WRITES = {"TestA": ["both.txt"], "TestB": ["both.txt"], "TestC": [], "TestD": ["own.txt"]}

    def found(self, inside):
        """The findings on one package whose tests start in this order, where `inside` names the test that starts
        and ends inside another's run."""
        os.makedirs(os.path.join(self.repo, "a"), exist_ok=True)
        package = testorder.Package("ex.com/m/a", os.path.join(self.repo, "a"), ".", "./a", ("a_test.go",))
        tree = testorder._Tree(self.repo)

        def directory(rel):
            return testorder._Directory(tree, rel, ())

        check = testorder._Check(package, "a.test", testorder.LIMITS, directory("a"), directory("."))
        check.names = list(self.WRITES)
        waiting = dict(inside)

        def run(argv, _cwd, _timeout_s):
            name = argv[-1].removeprefix("-test.run=^").removesuffix("$")
            for path in self.WRITES[name]:  # a new file in the old one's place, so no two writes look alike
                os.rename(self.write("next", "x"), os.path.join(self.repo, "a", path))
            if name in waiting:
                check.run_alone(runs, waiting.pop(name))
            return ended(f"\x16--- PASS: {name} (0.00s)\n")

        runs = mock.Mock(run=run)
        for name in self.WRITES:
            if name not in inside.values():
                check.run_alone(runs, name)
        check.settle(runs)
        self.assertEqual(sorted(check.alone), sorted(self.WRITES))
        for path in ("both.txt", "own.txt"):
            os.remove(os.path.join(self.repo, "a", path))
        return [f.what for f in check.findings()]

    def test_the_first_test_that_makes_the_change_is_named_however_the_runs_overlap(self):
        expected = [
            "ex.com/m/a: TestA changes its package's directory: a/both.txt was written",
            "ex.com/m/a: TestD changes its package's directory: a/own.txt was written",
        ]
        plans = (
            {},  # one after another
            {"TestA": "TestB"},  # B ends first, when A has written the file too
            {"TestA": "TestD"},  # D's file is seen first
            {"TestB": "TestD"},  # B is going when D's file is seen, so it runs again
            {"TestA": "TestB", "TestB": "TestC", "TestC": "TestD"},
        )
        for inside in plans:
            with self.subTest(inside=inside):
                self.assertEqual(self.found(inside), expected)


class GoingAt(support.GateTest):
    """The runs that a file's time of change points to."""

    def test_a_run_counts_for_a_file_whose_time_lags_behind_the_clock_and_not_for_an_older_or_a_later_one(self):
        package = testorder.Package("ex.com/m/a", self.repo, ".", ".", ("a_test.go",))
        directory = testorder._Directory(testorder._Tree(self.repo), ".", ())
        started, over = 5_000_000_000, 6_000_000_000
        clock = mock.Mock(side_effect=[started, over])
        check = testorder._Check(package, "a.test", testorder.LIMITS, directory, directory, clock)
        check.names = ["TestA"]
        check.run_alone(mock.Mock(run=lambda *_: ended()), "TestA")
        lag = testorder.CLOCK_STEP_NS
        times = (started - lag - 1, started - lag, over, over + 1)
        self.assertEqual([bool(check.going_at(when)) for when in times], [False, True, True, False])


class Subtests(OrderTest):
    """A test runs the same subtests alone as in the suite."""

    FILL = "var entries = map[string]bool{}\n\n" + test_func("TestA", 'entries["1"], entries["2"] = true, true')
    RANDOM = "fmt.Sprint(rand.Uint64())"

    def subtests(self, body):
        head = TESTS.replace('\t"os"\n', '\t"fmt"\n\t"math/rand/v2"\n\t"os"\n').replace(
            "\t_ = os.Exit\n", "\t_ = os.Exit\n\t_ = fmt.Sprint\n\t_ = rand.Uint64\n"
        )
        self.write("go.mod", MOD)
        self.write("a/a_test.go", head + self.FILL + test_func("TestB", body))
        return self.whats(self.check_tree(["ex.com/m/a"]))

    def run_one(self, name):
        return f"t.Run({name}, func(t *testing.T) {{}})\n"

    def test_names_that_change_from_run_to_run_are_compared_by_all_but_their_numbers(self):
        names = ("t.TempDir()", self.RANDOM, '"pid "+fmt.Sprint(os.Getpid())', '"same"')
        self.assertEqual(self.subtests("".join(map(self.run_one, names))), [])

    def test_a_lost_subtest_whose_name_changes_from_run_to_run_is_red(self):
        found = self.subtests(f"for range entries {{ {self.run_one(self.RANDOM)} }}")
        self.assertEqual(len(found), 1, found)
        self.assertRegex(
            found[0], r": TestB runs other subtests alone than shuffled with seed \d+: not alone: TestB/\d+"
        )

    def test_a_number_that_holds_from_run_to_run_is_compared_beside_names_that_change(self):
        found = self.subtests(self.run_one(self.RANDOM) + self.run_one('fmt.Sprint("entries ", len(entries))'))
        self.assertEqual(len(found), 1, found)
        self.assertRegex(found[0], r"seed \d+: not alone: TestB/entries_2; only alone: TestB/entries_0$")

    def test_a_subtest_that_runs_only_alone_is_red(self):
        found = self.subtests(f"if len(entries) == 0 {{ {self.run_one('"first"')} }}")
        self.assertEqual(len(found), 1, found)
        self.assertRegex(found[0], r"shuffled with seed \d+: only alone: TestB/first$")


class Listing(OrderTest):
    """Every test the package holds is listed, and runs alone by the name the listing gives it."""

    HIDES = 'func TestMain(m *testing.M) {\n\tos.Stdout.WriteString("Benchmark")\n\tos.Exit(m.Run())\n}\n\n' + OK
    HIDDEN = f"ex.com/m/a: runs TestOk shuffled with seed {testorder.SEEDS[0]}, and its test listing does not name it"

    def test_a_test_whose_name_the_listing_gives_as_a_benchmarks_is_named(self):
        report = self.check(self.HIDES + "func TestToo(t *testing.T) {}\n")
        self.assertEqual(self.whats(report), [self.HIDDEN])
        self.assertEqual((report.alone, report.complete), (1, frozenset()))

    def test_a_packages_only_test_whose_name_the_listing_gives_as_a_benchmarks_is_named(self):
        report = self.check(self.HIDES)
        self.assertEqual(self.whats(report), [self.HIDDEN])
        self.assertEqual((report.alone, report.complete), (0, frozenset()))

    def test_a_listing_that_names_a_test_twice_is_red(self):
        # TestMain runs the suite twice, so in each run the second time round leans on the first.
        report = self.check("func TestMain(m *testing.M) {\n\tm.Run()\n\tos.Exit(m.Run())\n}\n\n" + OK)
        self.assertEqual(self.whats(report), ["ex.com/m/a: its test listing names TestOk more than once"])
        self.assertEqual((report.alone, report.complete), (0, frozenset()))

    def test_a_binary_that_runs_every_test_whichever_it_is_told_to_run_is_red(self):
        # Each run alone is the whole suite, where a test that leans on another passes.
        report = self.check(
            'func TestMain(m *testing.M) {\n\tflag.Parse()\n\t_ = flag.Set("test.run", "")\n\tos.Exit(m.Run())\n}\n\n'
            + OK
            + "func TestToo(t *testing.T) {}\n",
            imports=("flag",),
        )
        self.assertEqual(
            self.whats(report),
            [
                "ex.com/m/a: TestOk is not alone when it runs alone: TestToo runs too",
                "ex.com/m/a: TestToo is not alone when it runs alone: TestOk runs too",
            ],
        )

    def test_a_left_out_test_file_is_named_beside_the_runs_of_the_files_the_build_takes(self):
        self.write("a/b_test.go", "//go:build race\n\npackage p\n")
        self.write("a/_c_test.go", "package p\n")
        report = self.check(OK)
        self.assertEqual(
            self.whats(report),
            ["ex.com/m/a: this build leaves out a/_c_test.go, a/b_test.go: no test in them runs"],
        )
        self.assertEqual((report.alone, report.complete), (1, frozenset()))


class Seeds(OrderTest):
    """The seeds run every two tests of a package of up to SMALL tests in both orders. The orders come from go's own
    generator, as testing shuffles; the package below shows that they are the ones a test binary runs in."""

    PROGRAM = """package main

import (
	"encoding/json"
	"math/rand"
	"os"
)

func main() {
	var asked [][2]int64
	if err := json.NewDecoder(os.Stdin).Decode(&asked); err != nil {
		panic(err)
	}
	orders := [][]int{}
	for _, a := range asked {
		order := make([]int, a[0])
		for i := range order {
			order[i] = i
		}
		r := rand.New(rand.NewSource(a[1]))
		r.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		orders = append(orders, order)
	}
	if err := json.NewEncoder(os.Stdout).Encode(orders); err != nil {
		panic(err)
	}
}
"""

    def orders(self, asked):
        """go's order of n tests under a seed, for each (n, seed)."""
        program, given = self.write("main.go", self.PROGRAM), self.write("asked.json", json.dumps(asked))
        with open(given, "rb") as f:
            done = subprocess.run(
                ["go", "run", program], cwd=self.repo, env=support.go_env(), stdin=f, capture_output=True, check=True
            )
        return dict(zip(asked, json.loads(done.stdout), strict=True))

    def test_every_pair_of_tests_of_a_small_package_runs_in_both_orders(self):
        sizes = range(2, testorder.SMALL + 1)
        orders = self.orders([(n, seed) for n in sizes for seed in testorder.seeds_for(n)])
        missed = []
        for n in sizes:
            first = {
                pair for seed in testorder.seeds_for(n) for pair in itertools.combinations(orders[n, seed], 2)
            }  # (i, j): i ran before j
            missed += [(n, i, j) for i in range(n) for j in range(n) if i != j and (i, j) not in first]
        self.assertEqual((len(missed), missed[:3]), (0, []))

    def seeds_run(self, tests):
        """The seeds that a package with that many tests runs in, where SMALL is 3."""
        seen = os.path.join(self.root, "seen")
        os.mkdir(seen)
        main = (  # leaves the name of each seed's run
            "func TestMain(m *testing.M) {\n\tfor _, a := range os.Args {\n"
            '\t\tif strings.HasPrefix(a, "-test.shuffle=") {\n'
            f'\t\t\t_ = os.WriteFile("{seen}/"+a[14:], nil, 0o600)\n\t\t}}\n'
            "\t}\n\tos.Exit(m.Run())\n}\n\n"
        )
        # go shuffles neither of these.
        others = "func FuzzF(f *testing.F) { f.Fuzz(func(t *testing.T, s string) {}) }\n\n"
        others += "func Example() {\n\t// Output:\n}\n"
        with mock.patch.object(testorder, "SMALL", 3):
            report = self.check(main + "".join(test_func(f"TestN{i}", "") for i in range(tests)) + others)
        self.assertEqual((self.whats(report), report.alone), ([], tests + 2))
        return sorted(map(int, os.listdir(seen)))

    def test_a_package_of_up_to_the_small_number_of_tests_runs_in_every_seed(self):
        self.assertEqual(self.seeds_run(3), sorted(testorder.SEEDS))

    def test_a_larger_package_runs_in_the_first_five_seeds_alone(self):
        self.assertEqual(testorder.SMALL, 60)
        self.assertEqual(self.seeds_run(4), sorted(testorder.SEEDS[:5]))

    def test_the_orders_are_the_ones_a_test_binary_runs_in(self):
        names = [f"TestN{i}" for i in range(12)]
        self.write("go.mod", MOD)
        self.write("a/a_test.go", TESTS + "".join(test_func(name, "") for name in names))
        seed = testorder.SEEDS[0]
        argv = ["go", "test", "-v", f"-shuffle={seed}", "./a"]
        code, out, err = support.run_tool(argv, self.repo, support.go_env())
        self.assertEqual(code, 0, err)
        ran = re.findall(r"^=== RUN   (\w+)$", out.decode(), re.M)
        self.assertEqual(ran, [names[i] for i in self.orders([(12, seed)])[12, seed]])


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
