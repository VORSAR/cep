"""The real gofmt, vet, unit and cpu wrappers over temporary Go modules, with the pinned go, and the pins of the
nightly go rows' timeouts.

Teeth: each wrapper's count comes from the tool's own work, so a narrowed run is red, naming both numbers. Each
narrowed case has a full control that passes.

The race wrapper's tests are in test_rows_race and test_rows_race_timeout, over RaceRow from here: the gate
runs each test module in a process of its own, so three modules finish sooner than one holding them all.
"""

import contextlib
import dataclasses
import json
import os
import sys
import types
import unittest
from unittest import mock

from gate.runner import records, registry
from gate.runner.rows import cpu as cpu_row
from gate.runner.rows import race as race_row
from gate.runner.tests import support
from gate.runner.tests.support_rows import unsound

ROWS = os.path.join(support.GATE, "runner", "rows")
MOD = "module ex.com/m\n\ngo 1.27.0\n"
# A `go` that logs its arguments, one JSON line per call, then becomes the pinned go (Race.go_test_argv).
LOGGED_GO = """\
import json, os, sys
with open(LOG, "a", encoding="utf-8") as log:
    log.write(json.dumps(sys.argv[1:]) + "\\n")
os.execv(REAL, [REAL, *sys.argv[1:]])
"""
RACE_WRAPPER = "gate/runner/rows/race.py"  # how a registry row's command names the race wrapper
GO_KILL_MARGIN_S = 60  # cmd/go kills a test binary a minute after its -timeout (cmd/go/internal/test, testKillTimeout)
# Chosen, not measured on CI: building the race-instrumented test binary comes before both of go's clocks start, and
# the row judges test.json and writes its record after go exits; two minutes covers a cold build of one package.
STRESS_HEADROOM_S = 120
# The slowest recorded CI time of each nightly go row, in seconds, from the nightly runs 46112427392, 46114653311,
# 46115572270 and 46116481578. cpu's is the row's whole time, an upper bound for each of its two go invocations. A row
# no nightly has run yet holds a local wall (its package's go test -race -count=20 on the pinned go, the slower of two
# runs; a busy machine takes longer) until a nightly records CI's.
# Each row's go -timeout must be at least 3 x its entry (RaceStressBudget).
SLOWEST_CI_S = {
    "cpu": 37.7,
    "race-stress": 229.0,
    "race-stress-inmemory": 17.7,
    "race-stress-partition": 21.9,
    "race-stress-playback": 976.4,
    "race-stress-root": 71.7,
    "race-stress-conformance": 16.9,
    "race-stress-validate": 60.8,
    "race-stress-event": 981.9,
    "race-stress-plan": 25.3,
    "race-stress-scenario": 19.6,
}
# The pytests row's slowest recorded run in the nightly test job on macOS, in seconds (run 46124883543). It has no go
# -timeout: its row watchdog (timeout_s) must be at least 3 x this.
SLOWEST_MACOS_PYTESTS_S = 418.6


def wrapper(name, *args):
    return (sys.executable, "-I", "-B", "-X", "utf8", os.path.join(ROWS, f"{name}.py"), *args)


def race_patterns(command):
    """The package patterns of a registry command that runs the race wrapper: its arguments after the wrapper that
    start with no dash, and `./...` when there is none."""
    after = command[list(command).index(RACE_WRAPPER) + 1 :]
    return [arg for arg in after if not arg.startswith("-")] or ["./..."]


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


class Gofmt(GoRows):
    SCOPE = ("git", ":(glob)**/*.go")

    def gofmt(self, *args):
        self.run_rows([self.row("gofmt", command=wrapper("gofmt", *(args or ("{files}",))), expected_scope=self.SCOPE)])
        return self.reason("gofmt")

    def test_formatted_files_pass(self):
        self.go_files(3)
        self.assertEqual(self.gofmt(), "covered 3")

    def test_an_unformatted_file_fails_naming_it_and_the_fix(self):
        self.go_files(2)
        self.track("p/bad.go", "package p\nvar   x = 1\n")
        self.assertEqual(self.gofmt(), "exit 1: p/bad.go is not formatted: fix it with gofmt -w p/bad.go")
        out = self.stdout("gofmt")
        self.assertIn("p/bad.go", out)
        self.assertIn("gofmt -w p/bad.go", out)

    def test_a_file_gofmt_cannot_parse_fails_naming_it(self):
        self.track("p/broken.go", "package p\nfunc {\n")
        self.assertEqual(self.gofmt(), "exit 1: gofmt exit 2: p/broken.go:2:6: expected 'IDENT', found '{'")
        self.assertIn("p/broken.go", self.stdout("gofmt"))

    def test_files_past_one_batch_are_all_checked(self):
        self.go_files(257)
        self.assertEqual(self.gofmt(), "covered 257")
        names = os.listdir(os.path.join(self.run_dir, "rows", "lint", "gofmt"))
        self.assertEqual(sorted(n for n in names if n.startswith("gofmt.") and n.endswith(".stdout")),
                         ["gofmt.0.stdout", "gofmt.1.stdout"])  # fmt: skip  # aligned arguments

    def test_dropping_the_last_batch_is_red(self):
        # 257 expected, and the wrapper handed only the first 256.
        self.go_files(257)
        names = sorted(self.git("ls-files", "-z", "--", "*.go").split(b"\0"))[1:257]
        short = os.path.join(self.root, "short.nul")
        with open(short, "wb") as f:
            f.write(b"".join(n + b"\0" for n in names))
        self.assertEqual(self.gofmt(short), "covered 256 ≠ expected 257")

    def test_odd_file_names_are_checked_as_files(self):
        self.track("p/sp ace.go", "package p\n")
        self.track("p/-dash.go", "package p\n")
        self.assertEqual(self.gofmt(), "covered 2")


class Vet(GoRows):
    SCOPE = ("go-vet-units", "./...")

    def three_units(self):
        # Counted by hand: a 1 unit, b 1 unit, c 1 unit.
        for name in "abc":
            self.track(f"{name}/x.go", f"package {name}\n")

    def vet(self, *args):
        rows = [self.row("vet", command=wrapper("vet", *args), expected_scope=self.SCOPE)]
        self.run_rows(rows)
        return self.reason("vet")

    def test_the_real_count_equals_the_formula_on_every_shape(self):
        # Counted by hand: notests 1, intests 1, xtests 2, both 2, onlyx 1 = 7.
        self.track("notests/a.go", "package notests\n")
        self.track("intests/a.go", "package intests\n")
        self.track("intests/a_test.go", "package intests\n")
        self.track("xtests/a.go", "package xtests\n")
        self.track("xtests/a_test.go", "package xtests_test\n")
        self.track("both/a.go", "package both\n")
        self.track("both/a_test.go", "package both\n")
        self.track("both/b_test.go", "package both_test\n")
        self.track("onlyx/a_test.go", "package onlyx_test\n")
        self.assertEqual(self.vet(), "covered 7")

    def test_narrowed_to_two_of_three_units_is_red(self):
        self.three_units()
        self.assertEqual(self.vet("./a", "./b"), "covered 2 ≠ expected 3")

    def test_all_three_units_are_counted(self):
        self.three_units()
        self.assertEqual(self.vet(), "covered 3")

    def test_a_diagnostic_fails_naming_its_position_even_though_vet_exits_0(self):
        self.track("c/c.go", 'package c\n\nimport "fmt"\n\nvar S = fmt.Sprintf("%d", "x")\n')
        position = os.path.join(self.repo, "c", "c.go:5:22")
        self.assertEqual(self.vet(), f'exit 1: {position}: fmt.Sprintf format %d has arg "x" of wrong type string')
        self.assertIn("c/c.go:5", self.stdout("vet"))

    def test_a_compile_error_fails_naming_its_position(self):
        self.track("a/a.go", "package a\n")
        self.track("b/b.go", 'package b\n\nvar x int = "s"\n')
        self.assertRegex(self.vet(), r"^exit 1: go vet exit 1: .* b/b\.go:3:13: cannot use ")
        self.assertIn("b/b.go", self.stdout("vet"))

    def test_a_compile_error_only_in_a_test_file_fails(self):
        # `go build` is green here; vet's non-zero exit is the only signal.
        self.track("a/a.go", "package a\n")
        self.track("a/a_test.go", 'package a\n\nvar x int = "s"\n')
        self.assertRegex(self.vet(), r"^exit 1: go vet exit 1: .* a/a_test\.go:3:13: cannot use ")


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


class UnitWrapper(Unit):
    def test_passing_packages(self):
        self.package("a")
        self.package("b")
        self.assertEqual(self.unit(), "covered 2")

    def test_a_package_without_tests_still_counts(self):
        self.package("a")
        self.track("b/b.go", "package b\n")
        self.assertEqual(self.unit(), "covered 2")

    def test_the_artifacts_the_next_row_needs_are_in_the_row_directory(self):
        self.package("a")
        self.unit()
        self.assertIn(b'"Action":"pass"', self.row_file("test", "unit", "test.json"))
        self.assertTrue(self.row_file("test", "unit", "cover.prof").startswith(b"mode: "))

    def test_a_failing_test_fails_naming_it(self):
        self.package("a")
        self.package("b", self.BAD)
        self.assertEqual(self.unit(), "exit 1: ex.com/m/b: TestBad")
        out = self.stdout("unit", "test")
        self.assertIn("ex.com/m/b", out)
        self.assertIn("TestBad", out)

    def test_a_skipped_test_fails_naming_it(self):
        # A skipped Go test fails the row, as a skipped Python test fails pytests.
        skip = self.GOOD + '\nfunc TestLater(t *testing.T) { t.Skip("flaky") }\n'
        self.package("a", skip)
        self.assertEqual(self.unit(), "exit 1: ex.com/m/a: TestLater: skipped")
        out = self.stdout("unit", "test")
        self.assertIn("ex.com/m/a: TestLater: skipped", out)

    def test_no_test_at_all_fails(self):
        self.track("a/a.go", "package a\n")
        self.track("b/b.go", "package b\n")
        self.assertEqual(self.unit(), "exit 1: no test ran")
        self.assertIn("no test ran", self.stdout("unit", "test"))

    def test_a_test_build_failure_fails(self):
        self.package("a", 'package p\n\nvar x int = "s"\n')
        self.assertEqual(self.unit(), "exit 1: ex.com/m/a: package failed")

    def test_narrowed_to_one_of_two_packages_is_red(self):
        self.package("a")
        self.package("b")
        self.assertEqual(self.unit("./a"), "covered 1 ≠ expected 2")


class RaceStressBudget(unittest.TestCase):
    """The real nightly race-stress and cpu rows, read through the gate's registry loader: each row's timeout_s must
    hold go test's timeout, cmd/go's kill margin after it and the build-and-report headroom, and stay within the
    registry's hour, one pin per row. go's -timeout bounds one test binary, so each race-stress row names exactly one
    package, and the cpu row's two invocations each get their own. Each row's go timeout is also at least 3 x its
    slowest recorded CI run (SLOWEST_CI_S)."""

    def real_row(self, row_id):
        rows = {r.id: r for r in registry.load(os.path.join(support.GATE, "registry.json"))}
        self.assertIn(row_id, rows)
        return rows[row_id]

    def assertFits(self, row, need_s, why):
        self.assertLessEqual(need_s, row.timeout_s, f"{row.id}: {why} > timeout_s")
        self.assertLessEqual(row.timeout_s, 3600, f"{row.id}: timeout_s past the registry's hour")

    def stress_timeout_min(self, row):
        """A race-stress row's go timeout in minutes: its own --timeout, or the stress timeout without one."""
        named = [a.removeprefix("--timeout=") for a in row.command if a.startswith("--timeout=")]
        return int(named[0].removesuffix("m")) if named else race_row.STRESS_TIMEOUT_MIN

    def assertStressFits(self, row_id, package, *, own_timeout=True):
        self.assertStressRowFits(self.real_row(row_id), package, own_timeout=own_timeout)

    def assertStressRowFits(self, row, package, *, own_timeout=True):
        """A race-stress row: race.py, --repeat, one package (its expected scope too), and its go timeout — its own
        --timeout, or the stress timeout without one — with both margins inside its timeout_s."""
        self.assertIn("gate/runner/rows/race.py", row.command)
        after = row.command[row.command.index("gate/runner/rows/race.py") + 1 :]
        self.assertEqual(
            [a for a in after if not a.startswith("-")],
            [package],
            f"{row.id}: exactly one package, as go's -timeout bounds one test binary",
        )
        self.assertTrue(any(a.startswith("--repeat=") for a in row.command), row.command)
        self.assertEqual(
            ([a for a in row.command if not a.startswith("-")][-1:], tuple(row.expected_scope)),
            ([package], ("go", package)),
        )
        named = [a for a in row.command if a.startswith("--timeout=")]
        self.assertEqual(len(named), 1 if own_timeout else 0, row.command)
        minutes = self.stress_timeout_min(row)
        need_s = minutes * 60 + GO_KILL_MARGIN_S + STRESS_HEADROOM_S
        self.assertFits(row, need_s, f"go -timeout {minutes}m + {GO_KILL_MARGIN_S} s + {STRESS_HEADROOM_S} s")

    def test_race_stress_repeats_and_its_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress", "./internal/runtime", own_timeout=False)

    def test_race_stress_inmemory_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress-inmemory", "./io/inmemory")

    def test_race_stress_partition_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress-partition", "./internal/partition")

    def test_race_stress_root_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress-root", ".")

    def test_race_stress_conformance_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress-conformance", "./conformance")

    def test_race_stress_validate_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress-validate", "./internal/validate")

    def test_race_stress_event_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress-event", "./internal/event")

    def test_race_stress_plan_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress-plan", "./internal/plan")

    def test_race_stress_playback_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress-playback", "./internal/playback")

    def test_race_stress_scenario_repeats_and_its_own_go_timeout_with_margins_fits_its_timeout_s(self):
        self.assertStressFits("race-stress-scenario", "./conformance/scenario")

    def test_the_cpu_rows_two_go_timeouts_with_margins_fit_its_timeout_s(self):
        """go's -timeout bounds each test binary, not the invocation, so this sum does not bound the cpu row's wall
        when ./internal/... builds several binaries; the row's wall relies on the measured run (at most 38 s,
        SLOWEST_CI_S) against its 2040 s timeout_s."""
        row = self.real_row("cpu")
        self.assertIn("gate/runner/rows/cpu.py", row.command)
        need_s = 2 * (cpu_row.TIMEOUT_MIN * 60 + GO_KILL_MARGIN_S) + STRESS_HEADROOM_S
        self.assertFits(
            row,
            need_s,
            f"2 x (go -timeout {cpu_row.TIMEOUT_MIN}m, per test binary, + {GO_KILL_MARGIN_S} s) + headroom; the wall"
            f" relies on the measured run ({SLOWEST_CI_S['cpu']} s)",
        )

    def test_each_rows_go_timeout_is_at_least_3_x_its_slowest_recorded_ci_run(self):
        go_s = {
            row_id: self.stress_timeout_min(self.real_row(row_id)) * 60 for row_id in SLOWEST_CI_S if row_id != "cpu"
        }
        go_s["cpu"] = cpu_row.TIMEOUT_MIN * 60
        for row_id, slowest_s in sorted(SLOWEST_CI_S.items()):
            with self.subTest(row=row_id):
                self.assertGreaterEqual(
                    go_s[row_id], 3 * slowest_s, f"{row_id}: go timeout {go_s[row_id]} s < 3 x slowest CI {slowest_s} s"
                )

    def test_the_pytests_watchdog_is_at_least_3_x_its_slowest_macos_nightly_run(self):
        # Each row that runs part of the gate's test modules keeps the watchdog measured for all of them in one row.
        for row_id in ("pytests", "pytests-bench"):
            with self.subTest(row=row_id):
                row = self.real_row(row_id)
                self.assertIn("gate/runner/rows/pytests.py", row.command)
                self.assertIn("nightly", row.tiers)  # witness: the row runs at night, on macOS
                self.assertGreaterEqual(
                    row.timeout_s,
                    3 * SLOWEST_MACOS_PYTESTS_S,
                    f"{row_id}: timeout_s {row.timeout_s} < 3 x slowest macOS nightly {SLOWEST_MACOS_PYTESTS_S} s",
                )

    def test_a_race_stress_row_naming_two_packages_is_refused(self):
        row = types.SimpleNamespace(
            id="two-packages",
            command=("python3.15", "gate/runner/rows/race.py", "--repeat=20", "--timeout=5m", "./a", "./b"),
            expected_scope=("go", "./b"),
            timeout_s=480,
        )
        with self.assertRaises(AssertionError) as caught:
            self.assertStressRowFits(row, "./b")
        self.assertIn("./a", str(caught.exception))


class RaceRowsScope(unittest.TestCase):
    """Every real row that runs the race wrapper expects exactly the packages its command names: its expected_scope
    is `go` and the command's package patterns, or `./...` for a command that names none. The runner counts the
    expected packages from one and go test runs the other, and the wrapper reads the command's patterns to find the
    packages no race row runs."""

    def assertScopeIsTheCommandsPackages(self, row):
        self.assertEqual(
            tuple(row.expected_scope),
            ("go", *race_patterns(row.command)),
            f"{row.id}: expected_scope is not `go` and the command's package patterns",
        )

    def test_every_race_rows_expected_scope_is_its_commands_package_patterns(self):
        rows = [r for r in registry.load(os.path.join(support.GATE, "registry.json")) if RACE_WRAPPER in r.command]
        # Positive witness: the plain race row and the nightly stress rows are all there to be checked.
        self.assertIn("race", [r.id for r in rows])
        self.assertGreaterEqual(len(rows), 6, [r.id for r in rows])
        for row in sorted(rows, key=lambda r: r.id):
            with self.subTest(row=row.id):
                self.assertScopeIsTheCommandsPackages(row)

    def test_a_row_whose_scope_misses_one_of_its_commands_packages_is_refused(self):
        row = types.SimpleNamespace(
            id="narrowed", command=("python3.15", RACE_WRAPPER, "./a", "./b"), expected_scope=("go", "./a")
        )
        with self.assertRaises(AssertionError) as caught:
            self.assertScopeIsTheCommandsPackages(row)
        self.assertIn("narrowed", str(caught.exception))

    def test_a_row_whose_scope_holds_a_package_its_command_does_not_name_is_refused(self):
        row = types.SimpleNamespace(
            id="widened", command=("python3.15", RACE_WRAPPER, "--timeout=5m", "./a"), expected_scope=("go", "./...")
        )
        with self.assertRaises(AssertionError) as caught:
            self.assertScopeIsTheCommandsPackages(row)
        self.assertIn("widened", str(caught.exception))

    def test_a_row_naming_no_package_expects_the_whole_tree(self):
        row = types.SimpleNamespace(id="whole", command=("python3.15", RACE_WRAPPER), expected_scope=("go", "./..."))
        self.assertScopeIsTheCommandsPackages(row)


def plain_race_rows(rows):
    """The rows running the race wrapper without --repeat, in registry order: the ones that divide the tree's
    packages between them, and whose packages the wrapper checks."""
    return [r for r in rows if RACE_WRAPPER in r.command and not any(a.startswith("--repeat=") for a in r.command)]


class PlainRaceRowsPin(unittest.TestCase):
    """The real registry's race rows without --repeat are `race` and `race-event`, both blocking and at one set of
    tiers that holds T4: every package is raced for the strict gate's verdict. A --repeat on each of them would
    leave no row that checks the packages, so the two ids are pinned."""

    WHAT = "the race wrapper without --repeat"

    def setUp(self):
        self.rows = registry.load(os.path.join(support.GATE, "registry.json"))

    def faults(self, rows):
        return unsound(plain_race_rows(rows), self.WHAT, "T4")

    def replaced(self, row_ids, **fields):
        return [dataclasses.replace(r, **fields) if r.id in row_ids else r for r in self.rows]

    def test_the_plain_race_rows_are_these_two_share_their_tiers_block_and_run_at_t4(self):
        self.assertEqual([r.id for r in plain_race_rows(self.rows)], ["race", "race-event"])
        self.assertEqual(self.faults(self.rows), [])

    def test_a_row_dropped_to_the_nightly_tier_is_named(self):
        rows = self.replaced(("race-event",), tiers=("nightly",))
        self.assertEqual(self.faults(rows), ["race-event: tiers nightly, but race runs at T4"])

    def test_both_rows_at_the_nightly_tier_alone_are_named(self):
        rows = self.replaced(("race", "race-event"), tiers=("nightly",))
        self.assertEqual(self.faults(rows), ["race: tiers nightly, none of them T4"])

    def test_a_row_made_non_blocking_is_named(self):
        self.assertEqual(self.faults(self.replaced(("race",), blocking=False)), ["race: not blocking"])

    def test_a_repeat_on_every_race_row_leaves_no_plain_row_and_is_named(self):
        rows = []
        for r in self.rows:
            if RACE_WRAPPER in r.command and r in plain_race_rows(self.rows):
                at = r.command.index(RACE_WRAPPER) + 1
                r = dataclasses.replace(r, command=(*r.command[:at], "--repeat=1", *r.command[at:]))
            rows.append(r)
        self.assertEqual([r.id for r in plain_race_rows(rows)], [])
        self.assertEqual(self.faults(rows), ["no row runs the race wrapper without --repeat"])

    def wrapper_ids(self):
        """The ids of the rows the race wrapper itself takes as running it without --repeat, in its order. The
        wrapper reads the registry by a path relative to the repository's root, so it is called from there."""
        with contextlib.chdir(support.REPO):
            found, failures = race_row.plain_rows()
        self.assertEqual(failures, [])
        return list(found)

    def test_the_wrapper_selects_the_same_rows(self):
        # plain_race_rows repeats the wrapper's rule: the pin holds the wrapper only while the two select alike.
        self.assertEqual(self.wrapper_ids(), ["race", "race-event"])

    def test_the_wrapper_with_another_repeat_flag_selects_the_repeating_rows_too(self):
        # The witness that the wrapper's own rule decides the test above: with a flag no row uses in the place of
        # --repeat=, the rows that repeat count as plain ones.
        repeating = [r.id for r in self.rows if RACE_WRAPPER in r.command and r not in plain_race_rows(self.rows)]
        self.assertTrue(repeating, "the witness: a race row with --repeat= for the wrapper to let in")
        unused = "--a-flag-no-row-uses="
        self.assertEqual([r.id for r in self.rows if any(a.startswith(unused) for a in r.command)], [])
        every = ["race", "race-event", "race-stress", "race-stress-inmemory", "race-stress-partition"]
        every += ["race-stress-root", "race-stress-conformance", "race-stress-validate", "race-stress-event"]
        every += ["race-stress-plan", "race-stress-playback", "race-stress-scenario"]
        with mock.patch.object(race_row, "REPEAT", unused):
            self.assertEqual(self.wrapper_ids(), every)


# No test of its own. The Race classes of test_rows_race and test_rows_race_timeout extend it; its GOOD is
# Unit's, so it is defined beside Unit.
class RaceRow(GoRows):
    """The race row: `go test -race -json -count=1`, with cgo on for that row alone (ADR-0015 §3.6). A data race fails
    the test it happened in, naming it."""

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


class Cpu(GoRows):
    """The cpu row: `go test -json -count=1 -cpu=1`, then `-cpu=4`, two invocations so that each
    failure line names the -cpu value it failed at (one `-cpu 1,4` run names a test the same at both)."""

    SCOPE = ("go", "./...")
    GOOD = Unit.GOOD
    BAD = Unit.BAD
    # Fails only when the test runs on one OS thread for Go code.
    ONE = (
        'package p\n\nimport (\n\t"runtime"\n\t"testing"\n)\n\n'
        'func TestProcs(t *testing.T) {\n\tif runtime.GOMAXPROCS(0) == 1 {\n\t\tt.Fatal("GOMAXPROCS 1")\n\t}\n}\n'
    )
    FOUR = ONE.replace("== 1", "== 4").replace("GOMAXPROCS 1", "GOMAXPROCS 4")

    def package(self, name, test=GOOD):
        self.track(f"{name}/a.go", "package p\n\nfunc F() int { return 1 }\n")
        self.track(f"{name}/a_test.go", test)

    def cpu_row(self, *args):
        return self.row("cpu", command=wrapper("cpu", *args), expected_scope=self.SCOPE, job="cpu")

    def cpu(self, *args):
        self.run_rows([self.cpu_row(*args)])
        return self.reason("cpu", "cpu")

    def test_passing_packages(self):
        self.package("a")
        self.package("b")
        self.assertEqual(self.cpu(), "covered 2")

    def test_each_invocation_runs_every_test_once(self):
        self.package("a")
        self.assertEqual(self.cpu(), "covered 1")
        passes = b'"Action":"pass","Package":"ex.com/m/a","Test":"TestOk"'
        for value in (1, 4):
            self.assertEqual(self.row_file("cpu", "cpu", f"test.cpu{value}.json").count(passes), 1, value)

    def test_a_test_failing_only_at_one_proc_fails_naming_cpu_1_and_the_unit_row_passes_it(self):
        # The unit row runs at its share of the run's CPUs (more than one) and passes; the cpu row names -cpu 1.
        self.package("a", self.ONE)
        unit_row = self.row("unit", command=wrapper("unit"), expected_scope=self.SCOPE, job="test")
        self.run_rows([unit_row, self.cpu_row()])
        self.assertEqual(self.reason("unit", "test"), "covered 1")
        self.assertEqual(self.reason("cpu", "cpu"), "exit 1: -cpu 1: ex.com/m/a: TestProcs")
        out = self.stdout("cpu", "cpu")
        self.assertIn("failed: -cpu 1: ex.com/m/a: TestProcs", out)
        self.assertNotIn("-cpu 4: ex.com/m/a", out)

    def test_a_test_failing_only_at_four_procs_fails_naming_cpu_4(self):
        self.package("a", self.FOUR)
        self.assertEqual(self.cpu(), "exit 1: -cpu 4: ex.com/m/a: TestProcs")
        self.assertNotIn("-cpu 1: ex.com/m/a", self.stdout("cpu", "cpu"))

    def test_a_test_failing_at_both_values_is_named_at_each(self):
        self.package("a", self.BAD)
        self.assertEqual(self.cpu(), "exit 1: -cpu 1: ex.com/m/a: TestBad")
        out = self.stdout("cpu", "cpu")
        self.assertIn("failed: -cpu 1: ex.com/m/a: TestBad", out)
        self.assertIn("failed: -cpu 4: ex.com/m/a: TestBad", out)

    def test_no_test_at_all_fails_at_each_value(self):
        self.track("a/a.go", "package a\n")
        self.assertEqual(self.cpu(), "exit 1: -cpu 1: no test ran")
        self.assertIn("failed: -cpu 4: no test ran", self.stdout("cpu", "cpu"))

    def test_narrowed_to_one_of_two_packages_is_red(self):
        self.package("a")
        self.package("b")
        self.assertEqual(self.cpu("./a"), "covered 1 ≠ expected 2")

    def test_go_test_gets_each_cpu_value_and_the_rows_timeout_in_order(self):
        log = os.path.join(self.root, "go.argv")
        with open(log, "x", encoding="utf-8"):
            pass
        real = os.path.join(support.tool_bin("go"), "go")
        logbin = os.path.join(self.root, "logbin")
        self.script("go", logbin, f"LOG, REAL = {log!r}, {real!r}\n{LOGGED_GO}")
        self.toolchain.dirs = [logbin, *self.toolchain.dirs]
        self.package("a")
        self.assertEqual(self.cpu("./..."), "covered 1")
        with open(log, encoding="utf-8") as f:
            tests = [c for c in map(json.loads, f) if c[:1] == ["test"]]
        timeout = ["-timeout", cpu_row.TIMEOUT]
        self.assertEqual(
            tests,
            [
                ["test", "-json", "-count=1", "-cpu=1", *timeout, "./..."],
                ["test", "-json", "-count=1", "-cpu=4", *timeout, "./..."],
            ],
        )

    def test_a_dash_argument_is_a_usage_failure(self):
        self.package("a")
        self.assertEqual(self.cpu("-x", "./..."), "exit 1: usage: '-x' is not a package pattern")
        self.assertFalse(os.path.exists(os.path.join(self.run_dir, "rows", "cpu", "cpu", "test.cpu1.json")))
