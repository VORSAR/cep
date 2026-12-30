"""The Go row wrappers' tests' shared worlds: a temporary Go module the pinned go runs over, the unit row's and the race
row's on it, a package of each shape go vet counts, the wrapper command a row runs, how a registry row names the race
wrapper, and a go that logs its calls."""

import dataclasses
import json
import os
import sys

from gate.runner import records
from gate.runner.tests import support
from gate.runner.tests.support_rows import ROWS

MOD = "module ex.com/m\n\ngo 1.27.0\n"
# A `go` that logs its arguments, one JSON line per call, then becomes the pinned go (RaceRow.go_test_argv).
LOGGED_GO = """\
import json, os, sys
with open(LOG, "a", encoding="utf-8") as log:
    log.write(json.dumps(sys.argv[1:]) + "\\n")
os.execv(REAL, [REAL, *sys.argv[1:]])
"""
RACE_WRAPPER = "gate/runner/rows/race.py"  # how a registry row's command names the race wrapper


def wrapper(name, *args):
    return (sys.executable, "-I", "-B", "-X", "utf8", os.path.join(ROWS, f"{name}.py"), *args)


def race_patterns(command):
    """The package patterns of a registry command that runs the race wrapper: its arguments after the wrapper that
    start with no dash, and `./...` when there is none."""
    after = command[list(command).index(RACE_WRAPPER) + 1 :]
    return [arg for arg in after if not arg.startswith("-")] or ["./..."]


def track_vet_shapes(world):
    """Track a package of each shape go vet counts: a package and its external test package are one unit each.
    Counted by hand: notests 1, intests 1, xtests 2, both 2, onlyx 1 = 7."""
    world.track("notests/a.go", "package notests\n")
    world.track("intests/a.go", "package intests\n")
    world.track("intests/a_test.go", "package intests\n")
    world.track("xtests/a.go", "package xtests\n")
    world.track("xtests/a_test.go", "package xtests_test\n")
    world.track("both/a.go", "package both\n")
    world.track("both/a_test.go", "package both\n")
    world.track("both/b_test.go", "package both_test\n")
    world.track("onlyx/a_test.go", "package onlyx_test\n")


class GoRows(support.GateTest):
    def setUp(self):
        super().setUp()
        self.toolchain.dirs = [support.tool_bin("go")]
        self.track("go.mod", MOD)

    def go_files(self, count):
        for i in range(count):
            self.write(f"p/f{i:03}.go", "package p\n")
        self.git("add", "--", "p")

    def stdout(self, row_id, job="lint"):
        return self.row_file(job, row_id, "stdout").decode("utf-8", errors="replace")


class Unit(GoRows):
    """The unit row's world: a package with a passing or a failing test, and the row run over it. It holds no test, so
    the race and the cpu tests that read its sources run none of the unit row's."""

    SCOPE = ("go", "./...")
    GOOD = 'package p\n\nimport "testing"\n\nfunc TestOk(t *testing.T) {}\n'
    BAD = 'package p\n\nimport "testing"\n\nfunc TestBad(t *testing.T) { t.Fatal("no") }\n'

    def unit(self, *args):
        rows = [self.row("unit", command=wrapper("unit", *args), expected_scope=self.SCOPE, job="test")]
        self.run_rows(rows)
        return self.reason("unit", "test")

    def package(self, name, test=GOOD):
        self.track(f"{name}/a.go", "package p\n\nfunc F() int { return 1 }\n")
        self.track(f"{name}/a_test.go", test)


class RaceRow(GoRows):
    """The race row: `go test -race -json -count=1`, with cgo on for that row alone (ADR-0015 §3.6). A data race fails
    the test it happened in, naming it. It holds no test: the Race classes of test_rows_race and
    test_rows_race_timeout extend it."""

    SCOPE = ("go", "./...")
    GOOD = Unit.GOOD

    def setUp(self):
        super().setUp()
        self.register(self.registered("race"))

    def registered(self, row_id, *args):
        """A race row as a registry holds it: the wrapper named by its repository path, then `args`."""
        command = ("python3.15", "-I", "-B", "-X", "utf8", RACE_WRAPPER, *args)
        return self.row(row_id, command=command, expected_scope=("go", *race_patterns(command)), job=row_id)

    def register(self, *rows):
        """The world's tracked gate/registry.json, which the wrapper reads the race rows from. The row a test runs
        is handed to the runner apart from it, so a test may run a row the tracked registry does not hold."""
        doc = {"schema": 1, "rows": [dataclasses.asdict(row) for row in rows]}
        self.track("gate/registry.json", records.json_bytes(doc).decode("utf-8"))

    def race(self, *args, scope=SCOPE):
        rows = [self.row("race", command=wrapper("race", *args), expected_scope=scope, job="race")]
        self.run_rows(rows)
        return self.reason("race", "race")

    def package(self, name, test=GOOD):
        self.track(f"{name}/a.go", "package p\n\nfunc F() int { return 1 }\n")
        self.track(f"{name}/a_test.go", test)

    def go_calls(self, *args, scope=SCOPE, go=LOGGED_GO):
        """The row's reason and every go call it made, logged by a `go` ahead of the pinned one that then becomes it.
        The log exists, empty, before the row starts, so a row that never runs go reads as no calls. `go` is that
        logging script's text, given LOG and REAL."""
        log = os.path.join(self.root, "go.argv")
        with open(log, "x", encoding="utf-8"):
            pass
        real = os.path.join(support.tool_bin("go"), "go")
        logbin = os.path.join(self.root, "logbin")
        self.script("go", logbin, f"LOG, REAL = {log!r}, {real!r}\n{go}")
        self.toolchain.dirs = [logbin, *self.toolchain.dirs]
        self.package("a")
        reason = self.race(*args, scope=scope)
        with open(log, encoding="utf-8") as f:
            return reason, [json.loads(line) for line in f]

    def go_test_argv(self, *args):
        """go test's arguments as the row gave them."""
        reason, calls = self.go_calls(*args)
        self.assertEqual(reason, "covered 1")
        tests = [c for c in calls if c[:1] == ["test"]]
        self.assertEqual(len(tests), 1, calls)
        return tests[0]

    def assertRefusedBeforeGo(self, reason, *args):
        """The row refuses `args` as a usage failure and never runs go test."""
        got, calls = self.go_calls(*args)
        self.assertEqual(got, reason)
        # The logged go was the row's go and had its chance: the runner's scope check (go list) went through it.
        self.assertIn(["list", "-e", "-json", "./..."], calls)
        self.assertEqual([c for c in calls if c[:1] == ["test"]], [], calls)
        self.assertFalse(os.path.exists(os.path.join(self.run_dir, "rows", "race", "race", "test.json")))

    USAGE_ARG = "exit 1: usage: {!r} is not a package pattern, --repeat=N or --timeout=Nm"
