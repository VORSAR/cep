"""The real pytests and pyfloor wrappers."""

import dataclasses
import json
import os
import re
import shutil
import signal
import sys
import unittest
from unittest import mock

from gate.runner import registry, rows
from gate.runner.tests import support

ROWS = os.path.join(support.GATE, "runner", "rows")
PASSING_MODULE = (
    "import unittest\n\n\nclass T(unittest.TestCase):\n    def test_a(self):\n        self.assertTrue(True)\n"
)
SKIP = "import unittest\n\n\n@unittest.skip('x')\nclass T(unittest.TestCase):\n    def test_a(self):\n        pass\n"
TESTS = ("git", ":(glob)gate/**/test_*.py", ":(glob,exclude)gate/proofs/**")
REGISTRY = "gate/registry.json"
# How the registry names the pytests wrapper: the argument that marks a row as one that runs test modules.
REGISTERED_COMMAND = ("python3.15", "-I", "-B", "-X", "utf8", "gate/runner/rows/pytests.py", "{files}")
Y_TESTS = ("git", ":(glob)gate/y/**/test_*.py")
NOT_Y_TESTS = (*TESTS, ":(glob,exclude)gate/y/**")
# How the registry names the proofs wrapper: the argument that marks a row as one that runs proof drivers.
PROOFS_COMMAND = ("python3.15", "-I", "-B", "-X", "utf8", "gate/proofs/row.py", "{files}")
DRIVERS = ("git", ":(glob)gate/proofs/drivers/test_*.py")
FIRST_DRIVER = "gate/proofs/drivers/test_d1.py"
D2 = "gate/proofs/drivers/test_d2.py"
DRIVERS_BUT_THE_SECOND = (*DRIVERS, f":(glob,exclude){D2}")
SECOND_DRIVER_ONLY = ("git", f":(glob){D2}")
NO_PROOFS_ROW = "no proofs row runs it: add it to one proofs row's expected_scope"


def files_wrapper(name):
    return (sys.executable, "-I", "-B", "-X", "utf8", os.path.join(ROWS, f"{name}.py"), "{files}")


def proofs_wrapper(files="{files}"):
    return (sys.executable, "-I", "-B", "-X", "utf8", os.path.join(support.GATE, "proofs", "row.py"), files)


def registered(row_id, expected_scope, command=REGISTERED_COMMAND):
    """One row of a world's gate/registry.json, in the shape `registry.load` reads."""
    fields = {"id": row_id, "job": row_id, "tiers": ["T2"], "blocking": True, "timeout_s": 60, "needs": []}
    fields.update(scope=["tools"], expected_scope=list(expected_scope), min_wants=0, lands_in="S1.1a-1")
    return {**fields, "exclusive": False, "command": list(command)}


def wrapper_rows(registered_rows, marker=REGISTERED_COMMAND[5]):
    """The rows whose command names `marker`, in registry order: the pytests wrapper unless another is named."""
    return [row for row in registered_rows if marker in row.command]


def unsound(family, what, tier=""):
    """One line for each way the rows that divide one kind of work between them would leave part of it out of a
    verdict: no row at all, a row that is not blocking, a row whose tiers are not the first row's, and, when `tier`
    is named, a family that does not run at it. `what` says what the family runs, for the line of an empty one."""
    if not family:
        return [f"no row runs {what}"]
    found = []
    first = family[0]
    for row in family:
        if not row.blocking:
            found.append(f"{row.id}: not blocking")
        if set(row.tiers) != set(first.tiers):
            found.append(f"{row.id}: tiers {', '.join(row.tiers)}, but {first.id} runs at {', '.join(first.tiers)}")
    if tier and tier not in first.tiers:
        found.append(f"{first.id}: tiers {', '.join(first.tiers)}, none of them {tier}")
    return found


def uneven(registered_rows):
    """One line for each row running the pytests wrapper that is not blocking, or whose tiers are not the first such
    row's: at such a tier, or on such a verdict, part of the test modules would not count. The family must run at
    T4, so one more line if its tiers do not hold it: the strict gate's verdict would count no test module."""
    return unsound(wrapper_rows(registered_rows), "the pytests wrapper", "T4")


PROOFS_FAMILY = "the proofs wrapper"
PROOFS_GLOB = ":(glob)gate/proofs/drivers/test_*.py"  # the first pathspec of `proofs`: every driver, to exclude from
DRIVER_NAMED = re.compile(r":\(glob\)(gate/proofs/drivers/test_[a-z0-9_]+\.py)")
DRIVER_EXCLUDED = re.compile(r":\(glob,exclude\)(gate/proofs/drivers/test_[a-z0-9_]+\.py)")


def proofs_rows(registered_rows):
    """The rows whose command runs the proofs wrapper, in registry order."""
    return wrapper_rows(registered_rows, PROOFS_COMMAND[5])


def wrong_floors(family, tracked):
    """One line for each way a proofs row would let a driver go unrun unseen. A row other than `proofs` runs the
    drivers its scope names one by one: each pathspec names one tracked driver, and the row's min_wants is their
    number, so a pathspec that stops matching is red. No driver is named by two of those rows: it would run twice,
    and excluding it twice would hide that. The `proofs` row runs every other driver: its first pathspec is
    PROOFS_GLOB, every driver, and each pathspec after it excludes one driver by name, so no pattern can take out
    drivers that no row names. Its exclusions are the drivers the other rows name, no more and no fewer, each once."""
    found = []
    named = []
    namers = {}
    for row in family:
        if row.id == "proofs":
            continue
        pathspecs = row.expected_scope[1:]
        drivers = [m.group(1) for m in map(DRIVER_NAMED.fullmatch, pathspecs) if m]
        if len(drivers) != len(pathspecs):
            found.append(f"{row.id}: {len(pathspecs) - len(drivers)} of its pathspecs do not name one driver")
        if row.min_wants != len(drivers):
            found.append(f"{row.id}: min_wants {row.min_wants}, but its scope names {len(drivers)} drivers")
        found += [f"{row.id}: {driver} is not tracked" for driver in drivers if driver not in tracked]
        named += drivers
        for driver in sorted(set(drivers)):
            namers.setdefault(driver, []).append(row.id)
    found += [f"{driver}: named by more than one proofs row" for driver in sorted(namers) if len(namers[driver]) > 1]
    for row in family:
        if row.id == "proofs":
            first = row.expected_scope[1] if len(row.expected_scope) > 1 else "missing"
            exclusions = row.expected_scope[2:]
            if first != PROOFS_GLOB:
                found.append(f"proofs: its first pathspec is {first}, not {PROOFS_GLOB}")
            excluded = [m.group(1) for m in map(DRIVER_EXCLUDED.fullmatch, exclusions) if m]
            if len(excluded) != len(exclusions):
                odd = len(exclusions) - len(excluded)
                found.append(f"proofs: {odd} of its pathspecs are not the exclusion of one driver")
            if sorted(excluded) != sorted(named):
                apart = sorted(set(excluded) ^ set(named))
                apart += [f"{d} excluded more than once" for d in sorted(set(excluded)) if excluded.count(d) > 1]
                apart = apart or ["a driver named twice"]
                found.append(f"proofs: its exclusions are not the drivers the other rows name: {', '.join(apart)}")
    return found


def inexact_floors(family, listed):
    """One line for each row whose min_wants is not the number of tracked files its scope lists: with a floor below
    that number a file could stop running unseen, and with one above it the row could never pass. `listed` maps a
    row's id to that number."""
    return [
        f"{row.id}: min_wants {row.min_wants}, but its scope lists {listed[row.id]} tracked files"
        for row in family
        if row.min_wants != listed[row.id]
    ]


def listed_files(rows_):
    """The number of tracked files each row's scope lists, by row id: what `git ls-files` prints for the row's
    pathspecs at the repository's root. A git that fails raises, so a failure never counts as no file."""
    counts = {}
    for row in rows_:
        code, out, err = support.run_tool(["git", "ls-files", "-z", "--", *row.expected_scope[1:]], support.REPO)
        if code != 0:
            raise AssertionError(f"{row.id}: git ls-files: exit {code}: {err.decode('utf-8', errors='replace')}")
        counts[row.id] = len(out.decode("utf-8", errors="replace").split("\0")[:-1])
    return counts


class PythonRowsTest(support.GateTest):
    def setUp(self):
        super().setUp()
        self.toolchain.dirs = [os.path.dirname(sys.executable), support.tool_bin("python-floor")]
        self.track("gate/__init__.py", "")
        self.track("gate/x/__init__.py", "")
        self.register(registered("pytests", TESTS))

    def register(self, *rows):
        """The world's tracked gate/registry.json: the rows the pytests wrapper reads the other rows' scopes from."""
        self.track(REGISTRY, json.dumps({"schema": 1, "rows": list(rows)}))

    def pytests(self, expected_scope=TESTS):
        self.run_rows(
            [self.row("pytests", command=files_wrapper("pytests"), expected_scope=expected_scope, job="test")]
        )
        return self.reason("pytests", "test")

    def out(self):
        return self.row_file("test", "pytests", "stdout").decode()


class Pytests(PythonRowsTest):
    # What the walk says of any other file in a tests directory: it names the four kinds of file one may hold.
    NOT_A_TEST_MODULE = (
        "not a test module: a tests directory holds test_*.py, __init__.py, support.py and support_<topic>.py"
    )

    def test_every_tracked_module_runs(self):
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/x/test_b.py", PASSING_MODULE)
        self.assertEqual(self.pytests(), "covered 2")

    def test_a_top_level_gate_module_is_in_scope_and_runs(self):
        # A module directly under gate/ is in the `:(glob)gate/**/test_*.py` scope: it runs, so its failure is seen.
        self.track("gate/test_top.py", PASSING_MODULE.replace("assertTrue(True)", "fail('x')"))
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.assertEqual(
            self.pytests(), "exit 1: gate/test_top.py: pyshim: gate.test_top: failed: 1 failures, 0 errors"
        )

    def test_proofs_are_outside_this_row(self):
        self.register(registered("pytests", TESTS), registered("proofs", DRIVERS, command=PROOFS_COMMAND))
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/proofs/__init__.py", "")
        self.track("gate/proofs/drivers/__init__.py", "")
        self.track("gate/proofs/drivers/test_d.py", "raise SystemExit('never imported here')\n")
        self.assertEqual(self.pytests(), "covered 1")

    def test_a_module_that_fails_to_import_is_named(self):
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/x/test_bad.py", "import no_such_module_xyz\n")
        want = "exit 1: gate/x/test_bad.py: pyshim: gate.x.test_bad: import error; failed: 0 failures, 1 errors"
        self.assertEqual(self.pytests(), want)
        self.assertIn("gate/x/test_bad.py", self.out())
        self.assertIn("import error", self.out())

    def test_a_module_whose_tests_all_skip_is_named(self):
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/x/test_skip.py", SKIP)
        self.assertEqual(self.pytests(), "exit 1: gate/x/test_skip.py: pyshim: gate.x.test_skip: skipped: 1")
        self.assertIn("gate/x/test_skip.py", self.out())
        self.assertIn("skipped", self.out())

    def test_a_module_with_no_tests_is_named(self):
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/x/test_none.py", "x = 1\n")
        self.assertEqual(self.pytests(), "exit 1: gate/x/test_none.py: pyshim: gate.x.test_none: ran 0 tests")
        self.assertIn("gate/x/test_none.py", self.out())
        self.assertIn("ran 0 tests", self.out())

    def test_a_module_that_exits_0_at_import_never_passes(self):
        # Exit 0 alone proves nothing: a module can end the process before a single test runs.
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/x/test_exit.py", "import sys\n\nsys.exit(0)\n")
        self.track("gate/x/test_hard.py", "import os\n\nos._exit(0)\n")
        self.assertEqual(self.pytests(), "exit 1: gate/x/test_exit.py: pyshim: gate.x.test_exit: import error")
        self.assertIn("gate/x/test_exit.py", self.out())
        self.assertIn("gate/x/test_hard.py", self.out())

    def test_a_module_in_a_directory_without_init_is_named(self):
        # Without __init__.py, Python imports the directory as a namespace package silently, and the layout rule
        # would be gone.
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/noinit/test_b.py", PASSING_MODULE)
        self.assertEqual(self.pytests(), "exit 1: gate/noinit/test_b.py: gate/noinit/__init__.py is missing")
        self.assertIn("gate/noinit/test_b.py", self.out())
        self.assertIn("__init__.py", self.out())

    def test_a_tracked_misnamed_module_is_named(self):
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/x/runner_test.py", PASSING_MODULE)
        self.assertEqual(self.pytests(), "exit 1: gate/x/runner_test.py: misnamed: test modules are test_*.py")

    def test_an_untracked_misnamed_module_is_named(self):
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.write("gate/x/other_test.py", PASSING_MODULE)
        self.assertEqual(self.pytests(), "exit 1: gate/x/other_test.py: misnamed: test modules are test_*.py")

    def test_an_untracked_test_module_is_named(self):
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.write("gate/x/test_new.py", PASSING_MODULE)
        self.assertEqual(self.pytests(), "exit 1: gate/x/test_new.py: untracked, so it never runs: git add it")

    def test_a_stray_file_under_tests_is_named(self):
        self.track("gate/tests/__init__.py", "")
        self.track("gate/tests/support.py", "")
        self.track("gate/tests/test_a.py", PASSING_MODULE)
        self.track("gate/tests/helpers.py", "x = 1\n")
        want = f"gate/tests/helpers.py: {self.NOT_A_TEST_MODULE}"
        self.assertEqual(self.pytests(), f"exit 1: {want}")
        out = self.out()
        self.assertIn("gate/tests/helpers.py", out)
        self.assertNotIn("gate/tests/support.py", out)

    def test_another_helper_module_in_tests_is_named(self):
        # The walk names helpers.py beside support_rows.py: it read the directory, and the support module passed it.
        self.track("gate/x/tests/__init__.py", "")
        self.track("gate/x/tests/support_rows.py", "x = 1\n")
        self.track("gate/x/tests/test_a.py", PASSING_MODULE)
        self.track("gate/x/tests/helpers.py", "x = 1\n")
        self.assertEqual(self.pytests(), f"exit 1: gate/x/tests/helpers.py: {self.NOT_A_TEST_MODULE}")
        out = self.out()
        self.assertIn(f"failed: gate/x/tests/helpers.py: {self.NOT_A_TEST_MODULE}", out)
        self.assertNotIn("support_rows.py", out)

    def test_a_support_name_without_a_snake_case_topic_is_named(self):
        # support_<topic>.py needs a topic in snake case: none, a hyphen in place of the underscore, or a capital is
        # named like any other stray file.
        names = ("support-.py", "support_.py", "support_Rows.py")  # in the order the row sorts its failures
        self.track("gate/x/tests/__init__.py", "")
        self.track("gate/x/tests/test_a.py", PASSING_MODULE)
        for name in names:
            self.track(f"gate/x/tests/{name}", "x = 1\n")
        self.assertEqual(self.pytests(), f"exit 1: gate/x/tests/support-.py: {self.NOT_A_TEST_MODULE}")
        failed = [line for line in self.out().splitlines() if line.startswith("failed: ")]
        self.assertEqual(failed, [f"failed: gate/x/tests/{name}: {self.NOT_A_TEST_MODULE}" for name in names])

    def test_a_dotted_directory_under_gate_is_named_by_the_walk(self):
        # The walk of gate/ judges every Python file, tracked or not, in or out of this row's scope;
        # `gate/a.b/helper.py` is neither a test module nor in the scope, so only the walk sees it.
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/a.b/helper.py", "x = 1\n")
        self.assertEqual(self.pytests(), "exit 1: gate/a.b: a dotted directory under gate/ can never be imported")
        self.assertIn("gate/a.b: a dotted directory under gate/ can never be imported", self.out())

    def test_the_named_helpers_under_tests_are_allowed(self):
        self.track("gate/tests/__init__.py", "")
        self.track("gate/tests/support.py", "x = 1\n")
        self.track("gate/tests/test_a.py", PASSING_MODULE)
        self.assertEqual(self.pytests(), "covered 1")

    def test_a_support_module_with_a_topic_is_allowed_in_tests(self):
        self.track("gate/x/tests/__init__.py", "")
        self.track("gate/x/tests/support_rows.py", "x = 1\n")
        self.track("gate/x/tests/test_a.py", PASSING_MODULE)
        self.assertEqual(self.pytests(), "covered 1")

    def test_a_row_narrowed_by_one_module_is_red(self):
        # The count is what ran, so a list one short is red, naming both numbers.
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/x/test_b.py", PASSING_MODULE)
        short = os.path.join(self.root, "short.nul")
        with open(short, "wb") as f:
            f.write(b"gate/x/test_a.py\0")
        command = (*files_wrapper("pytests")[:-1], short)
        self.run_rows([self.row("pytests", command=command, expected_scope=TESTS, job="test")])
        self.assertEqual(self.reason("pytests", "test"), "covered 1 ≠ expected 2")

    def test_each_module_runs_in_its_own_process(self):
        # Module state does not leak: a global set by one module is unset in the other.
        body = PASSING_MODULE.replace("assertTrue(True)", "assertNotIn('marker', vars(__import__('builtins')))")
        setter = "import builtins\n\nbuiltins.marker = 1\n" + PASSING_MODULE
        self.track("gate/x/test_a.py", setter)
        self.track("gate/x/test_b.py", body)
        self.assertEqual(self.pytests(), "covered 2")

    def test_the_tests_run_under_the_pinned_interpreter(self):
        body = PASSING_MODULE.replace("assertTrue(True)", "assertEqual(__import__('sys').version_info[:2], (3, 15))")
        self.track("gate/x/test_a.py", body)
        self.assertEqual(self.pytests(), "covered 1")

    def test_the_tests_run_with_warnings_as_errors(self):
        body = PASSING_MODULE.replace("assertTrue(True)", "assertIn('error', __import__('sys').warnoptions)")
        self.track("gate/x/test_a.py", body)
        self.assertEqual(self.pytests(), "covered 1")


class PytestsRowsTogether(PythonRowsTest):
    """Several rows run the pytests wrapper, each over its own scope: a tracked test module belongs to exactly one."""

    def setUp(self):
        super().setUp()
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/y/__init__.py", "")
        self.track(
            "gate/y/test_b.py", PASSING_MODULE.replace("assertTrue(True)", "fail('the other row runs this one')")
        )

    def test_a_module_in_another_rows_scope_is_left_to_that_row(self):
        self.register(registered("pytests", NOT_Y_TESTS), registered("pytests-y", Y_TESTS))
        self.assertEqual(self.pytests(NOT_Y_TESTS), "covered 1")

    def test_a_module_in_no_rows_scope_is_named(self):
        self.register(registered("pytests", NOT_Y_TESTS), registered("pytests-y", ("git", "gate/y/test_none.py")))
        why = "no row runs it: move it into the pytests scope or directly into gate/proofs/drivers/"
        self.assertEqual(self.pytests(NOT_Y_TESTS), f"exit 1: gate/y/test_b.py: {why}")

    def test_a_module_in_two_rows_scopes_is_named_with_both_rows(self):
        self.register(registered("pytests", TESTS), registered("pytests-y", Y_TESTS))
        self.assertEqual(self.pytests(NOT_Y_TESTS), "covered 1")  # the witness: this row alone runs gate/x only
        shutil.rmtree(self.run_dir)  # the second run's own run directory
        reason = self.pytests(TESTS)
        why = "rows pytests and pytests-y each run it: leave it in one row's expected_scope"
        self.assertTrue(reason.startswith("exit 1: gate/y/test_b.py: "), reason)
        self.assertIn(f"failed: gate/y/test_b.py: {why}\n", self.out())
        self.assertNotIn("failed: gate/x/test_a.py", self.out())

    def test_a_driver_in_a_rows_scope_too_is_named_with_the_proofs_row(self):
        # The proofs row runs the modules directly in gate/proofs/drivers/: one of them in a wrapper row's scope too
        # would run in both rows.
        self.track("gate/proofs/__init__.py", "")
        self.track("gate/proofs/drivers/__init__.py", "")
        self.track("gate/proofs/drivers/test_d.py", PASSING_MODULE)
        with_drivers = ("git", ":(glob)gate/**/test_*.py", ":(glob,exclude)gate/y/**")
        proofs = registered("proofs", DRIVERS, command=PROOFS_COMMAND)
        self.register(registered("pytests", with_drivers), registered("pytests-y", Y_TESTS), proofs)
        self.pytests(with_drivers)
        why = "rows proofs and pytests each run it: leave it in one row's expected_scope"
        self.assertIn(f"failed: gate/proofs/drivers/test_d.py: {why}\n", self.out())
        self.assertNotIn("failed: gate/x/test_a.py", self.out())

    def test_a_driver_in_a_rows_scope_too_is_named_with_the_proofs_row_that_lists_it(self):
        # Several rows run the proofs wrapper: the one whose scope holds the driver is the one named.
        self.track("gate/proofs/__init__.py", "")
        self.track("gate/proofs/drivers/__init__.py", "")
        self.track(FIRST_DRIVER, PASSING_MODULE)
        self.track(D2, PASSING_MODULE)
        with_drivers = ("git", ":(glob)gate/**/test_*.py", ":(glob,exclude)gate/y/**", f":(glob,exclude){FIRST_DRIVER}")
        rows_ = [registered("proofs", DRIVERS_BUT_THE_SECOND, command=PROOFS_COMMAND)]
        rows_.append(registered("proofs-2", SECOND_DRIVER_ONLY, command=PROOFS_COMMAND))
        self.register(registered("pytests", with_drivers), registered("pytests-y", Y_TESTS), *rows_)
        self.pytests(with_drivers)
        why = "rows proofs-2 and pytests each run it: leave it in one row's expected_scope"
        self.assertIn(f"failed: {D2}: {why}\n", self.out())
        self.assertNotIn(f"failed: {FIRST_DRIVER}", self.out())

    def test_a_driver_no_proofs_row_lists_is_named(self):
        # The proofs rows run at fewer tiers than these rows: a driver left out of every one of them is red here too.
        self.track("gate/proofs/__init__.py", "")
        self.track("gate/proofs/drivers/__init__.py", "")
        self.track(FIRST_DRIVER, PASSING_MODULE)
        self.track(D2, PASSING_MODULE)
        rows_ = [registered("proofs", DRIVERS_BUT_THE_SECOND, command=PROOFS_COMMAND)]
        self.register(registered("pytests", NOT_Y_TESTS), registered("pytests-y", Y_TESTS), *rows_)
        self.assertEqual(self.pytests(NOT_Y_TESTS), f"exit 1: {D2}: {NO_PROOFS_ROW}")

    def test_a_proofs_rows_scope_that_is_not_a_git_scope_is_a_failed_line(self):
        proofs = registered("proofs", ("go", "./gate/proofs/..."), command=PROOFS_COMMAND)
        self.register(registered("pytests", NOT_Y_TESTS), registered("pytests-y", Y_TESTS), proofs)
        want = f"{REGISTRY}: row proofs: a row of test modules needs a git expected_scope, not go"
        self.assertEqual(self.pytests(NOT_Y_TESTS), f"exit 1: {want}")

    def test_a_row_with_another_command_runs_no_module_here(self):
        other = registered("floor", Y_TESTS, command=("python3.12", "gate/runner/rows/pyfloor.py", "{files}"))
        self.register(registered("pytests", NOT_Y_TESTS), other)
        why = "no row runs it: move it into the pytests scope or directly into gate/proofs/drivers/"
        self.assertEqual(self.pytests(NOT_Y_TESTS), f"exit 1: gate/y/test_b.py: {why}")

    def test_the_other_rows_scope_without_this_rows_own_entry_is_still_read(self):
        # The row's own scope is the one the runner expanded; only the other rows' come from the registry.
        self.register(registered("pytests-y", Y_TESTS))
        self.assertEqual(self.pytests(NOT_Y_TESTS), "covered 1")

    def test_a_registry_that_is_not_json_is_a_failed_line(self):
        self.track(REGISTRY, "{")
        reason = self.pytests(NOT_Y_TESTS)
        self.assertTrue(reason.startswith(f"exit 1: {REGISTRY}: not JSON: "), reason)

    def test_a_missing_registry_is_a_failed_line(self):
        self.git("rm", "-q", "-f", "--", REGISTRY)
        reason = self.pytests(NOT_Y_TESTS)
        self.assertTrue(reason.startswith(f"exit 1: cannot read {REGISTRY}: "), reason)

    def test_another_rows_scope_that_is_not_a_git_scope_is_a_failed_line(self):
        self.register(registered("pytests", NOT_Y_TESTS), registered("pytests-y", ("go", "./gate/y/...")))
        want = f"{REGISTRY}: row pytests-y: a row of test modules needs a git expected_scope, not go"
        self.pytests(NOT_Y_TESTS)
        self.assertIn(f"failed: {want}\n", self.out())

    def test_an_unreadable_registry_is_the_reason_and_no_module_is_named_for_it(self):
        # Without the other rows' scopes, which row runs a module is not known: the registry is named, no module.
        self.track("gate/proofs/__init__.py", "")
        self.track("gate/proofs/drivers/__init__.py", "")
        self.track(FIRST_DRIVER, PASSING_MODULE)
        self.register(registered("pytests", NOT_Y_TESTS), registered("pytests-y", Y_TESTS))
        # The witness: with the registry read, the driver that no proofs row lists is the row's reason.
        self.assertEqual(self.pytests(NOT_Y_TESTS), f"exit 1: {FIRST_DRIVER}: {NO_PROOFS_ROW}")
        shutil.rmtree(self.run_dir)  # the second run's own run directory
        self.track(REGISTRY, "{")
        reason = self.pytests(NOT_Y_TESTS)
        self.assertTrue(reason.startswith(f"exit 1: {REGISTRY}: not JSON: "), reason)
        self.assertEqual(self.out().count("failed: "), 1, self.out())

    def test_another_rows_unreadable_scope_names_no_module_for_it(self):
        self.register(registered("pytests", NOT_Y_TESTS), registered("pytests-y", ("go", "./gate/y/...")))
        want = f"{REGISTRY}: row pytests-y: a row of test modules needs a git expected_scope, not go"
        self.assertEqual(self.pytests(NOT_Y_TESTS), f"exit 1: {want}")
        self.assertIn("GATE_COVERED 1\n", self.out())  # the witness: the row ran its own module
        self.assertNotIn("row runs it", self.out())

    def test_another_rows_pathspec_git_refuses_is_a_failed_line(self):
        self.register(registered("pytests", NOT_Y_TESTS), registered("pytests-y", ("git", ":(nosuchmagic)gate/y")))
        self.pytests(NOT_Y_TESTS)
        self.assertRegex(
            self.out(), rf"(?m)^failed: {REGISTRY}: row pytests-y: git ls-files: exit [1-9][0-9]*: fatal: "
        )


class ProofsRowsTogether(PythonRowsTest):
    """Several rows run the proofs wrapper, each over its own scope: a tracked driver belongs to exactly one."""

    def setUp(self):
        super().setUp()
        self.track("gate/proofs/__init__.py", "")
        self.track("gate/proofs/drivers/__init__.py", "")
        self.track(FIRST_DRIVER, PASSING_MODULE)
        self.track(D2, PASSING_MODULE)

    def register_proofs(self, *rows):
        """The world's tracked registry: the pytests row, and these rows, each running the proofs wrapper."""
        scopes = dict(rows)
        proofs = [registered(row_id, scope, command=PROOFS_COMMAND) for row_id, scope in scopes.items()]
        self.register(registered("pytests", TESTS), *proofs)

    def proofs(self, expected_scope, row_id="proofs"):
        self.run_rows([self.row(row_id, command=proofs_wrapper(), expected_scope=expected_scope, job=row_id)])
        return self.reason(row_id, row_id)

    def out(self, row_id="proofs"):
        return self.row_file(row_id, row_id, "stdout").decode()

    def test_one_row_over_every_driver_passes(self):
        self.register_proofs(("proofs", DRIVERS))
        self.assertEqual(self.proofs(DRIVERS), "covered 2")

    def test_a_driver_in_another_rows_scope_is_left_to_that_row(self):
        self.register_proofs(("proofs", DRIVERS_BUT_THE_SECOND), ("proofs-2", SECOND_DRIVER_ONLY))
        self.assertEqual(self.proofs(DRIVERS_BUT_THE_SECOND), "covered 1")

    def test_the_row_of_named_drivers_runs_only_its_own(self):
        self.register_proofs(("proofs", DRIVERS_BUT_THE_SECOND), ("proofs-2", SECOND_DRIVER_ONLY))
        self.assertEqual(self.proofs(SECOND_DRIVER_ONLY, "proofs-2"), "covered 1")

    def test_another_rows_scope_naming_drivers_this_tree_does_not_hold_lists_nothing(self):
        # A world that holds stand-in drivers and the real registry: the rows of named drivers name none of them.
        self.register_proofs(("proofs", DRIVERS), ("proofs-2", ("git", ":(glob)gate/proofs/drivers/test_none.py")))
        self.assertEqual(self.proofs(DRIVERS), "covered 2")

    def test_a_driver_in_no_rows_scope_is_named(self):
        self.register_proofs(
            ("proofs", DRIVERS_BUT_THE_SECOND), ("proofs-2", ("git", "gate/proofs/drivers/test_none.py"))
        )
        self.assertEqual(self.proofs(DRIVERS_BUT_THE_SECOND), f"exit 1: {D2}: {NO_PROOFS_ROW}")

    def test_a_driver_in_two_rows_scopes_is_named_with_both_rows(self):
        self.register_proofs(("proofs", DRIVERS), ("proofs-2", SECOND_DRIVER_ONLY))
        why = "rows proofs and proofs-2 each run it: leave it in one row's expected_scope"
        self.assertEqual(self.proofs(DRIVERS), f"exit 1: {D2}: {why}")
        self.assertNotIn(f"failed: {FIRST_DRIVER}", self.out())

    def test_a_driver_in_three_rows_scopes_is_named_with_each_row(self):
        self.register_proofs(("proofs", DRIVERS), ("proofs-2", SECOND_DRIVER_ONLY), ("proofs-3", SECOND_DRIVER_ONLY))
        why = "rows proofs and proofs-2 and proofs-3 each run it: leave it in one row's expected_scope"
        self.assertEqual(self.proofs(DRIVERS), f"exit 1: {D2}: {why}")

    def test_a_row_with_another_command_runs_no_driver(self):
        self.register_proofs(("proofs", DRIVERS_BUT_THE_SECOND))
        with open(os.path.join(self.repo, REGISTRY), encoding="utf-8") as f:
            doc = json.load(f)
        doc["rows"].append(registered("other", SECOND_DRIVER_ONLY))  # the pytests wrapper's command
        self.track(REGISTRY, json.dumps(doc))
        self.assertEqual(self.proofs(DRIVERS_BUT_THE_SECOND), f"exit 1: {D2}: {NO_PROOFS_ROW}")

    def test_the_other_rows_scope_without_this_rows_own_entry_is_still_read(self):
        # The row's own scope is the one the runner expanded; only the other rows' come from the registry.
        self.register_proofs(("proofs-2", SECOND_DRIVER_ONLY))
        self.assertEqual(self.proofs(DRIVERS_BUT_THE_SECOND), "covered 1")

    def test_a_driver_below_the_drivers_directory_is_no_proofs_rows(self):
        self.register_proofs(("proofs", DRIVERS))
        self.track("gate/proofs/drivers/more/__init__.py", "")
        self.track("gate/proofs/drivers/more/test_deep.py", PASSING_MODULE)
        self.assertEqual(self.proofs(DRIVERS), "covered 2")

    def test_a_registry_that_is_not_json_is_a_failed_line(self):
        self.track(REGISTRY, "{")
        reason = self.proofs(DRIVERS)
        self.assertTrue(reason.startswith(f"exit 1: {REGISTRY}: not JSON: "), reason)

    def test_a_missing_registry_is_a_failed_line(self):
        self.git("rm", "-q", "-f", "--", REGISTRY)
        reason = self.proofs(DRIVERS)
        self.assertTrue(reason.startswith(f"exit 1: cannot read {REGISTRY}: "), reason)

    def test_another_rows_scope_that_is_not_a_git_scope_is_a_failed_line(self):
        self.register_proofs(("proofs", DRIVERS_BUT_THE_SECOND), ("proofs-2", ("go", "./gate/proofs/...")))
        want = f"{REGISTRY}: row proofs-2: a row of test modules needs a git expected_scope, not go"
        self.proofs(DRIVERS_BUT_THE_SECOND)
        self.assertIn(f"failed: {want}\n", self.out())

    def test_an_unreadable_registry_is_the_reason_and_no_driver_is_named_for_it(self):
        # Without the other rows' scopes, which row runs a driver is not known: the registry is named, no driver.
        self.register_proofs(("proofs", DRIVERS_BUT_THE_SECOND))
        # The witness: with the registry read, the driver that no row lists is the row's reason.
        self.assertEqual(self.proofs(DRIVERS_BUT_THE_SECOND), f"exit 1: {D2}: {NO_PROOFS_ROW}")
        shutil.rmtree(self.run_dir)  # the second run's own run directory
        self.track(REGISTRY, "{")
        reason = self.proofs(DRIVERS_BUT_THE_SECOND)
        self.assertTrue(reason.startswith(f"exit 1: {REGISTRY}: not JSON: "), reason)
        self.assertEqual(self.out().count("failed: "), 1, self.out())

    def test_another_rows_unreadable_scope_names_no_driver_for_it(self):
        self.register_proofs(("proofs", DRIVERS_BUT_THE_SECOND), ("proofs-2", ("go", "./gate/proofs/...")))
        want = f"{REGISTRY}: row proofs-2: a row of test modules needs a git expected_scope, not go"
        self.assertEqual(self.proofs(DRIVERS_BUT_THE_SECOND), f"exit 1: {want}")
        self.assertNotIn("row runs it", self.out())

    def test_another_rows_pathspec_git_refuses_is_a_failed_line(self):
        self.register_proofs(("proofs", DRIVERS_BUT_THE_SECOND), ("proofs-2", ("git", ":(nosuchmagic)gate/proofs")))
        self.proofs(DRIVERS_BUT_THE_SECOND)
        self.assertRegex(self.out(), rf"(?m)^failed: {REGISTRY}: row proofs-2: git ls-files: exit [1-9][0-9]*: fatal: ")


class PytestsRowsPin(unittest.TestCase):
    """The real registry's rows that run the pytests wrapper share their tiers and all block: there is no tier at
    which only part of the gate's test modules runs, and no part whose failure does not count."""

    def setUp(self):
        self.rows = registry.load(os.path.join(support.GATE, "registry.json"))

    def test_the_rows_running_the_pytests_wrapper_share_their_tiers_and_block(self):
        self.assertEqual([row.id for row in wrapper_rows(self.rows)], ["pytests", "pytests-runner", "pytests-bench"])
        self.assertEqual(uneven(self.rows), [])

    def test_a_row_dropped_from_one_tier_is_named(self):
        rows_ = [dataclasses.replace(r, tiers=("T2", "T3", "T4")) if r.id == "pytests-bench" else r for r in self.rows]
        self.assertEqual(uneven(rows_), ["pytests-bench: tiers T2, T3, T4, but pytests runs at T2, T3, T4, nightly"])

    def test_a_row_made_non_blocking_is_named(self):
        rows_ = [dataclasses.replace(r, blocking=False) if r.id == "pytests" else r for r in self.rows]
        self.assertEqual(uneven(rows_), ["pytests: not blocking"])

    def test_every_row_at_the_nightly_tier_alone_is_named(self):
        family = wrapper_rows(self.rows)
        rows_ = [dataclasses.replace(r, tiers=("nightly",)) if r in family else r for r in self.rows]
        self.assertEqual(uneven(rows_), ["pytests: tiers nightly, none of them T4"])

    def test_each_row_of_test_modules_has_the_number_it_lists_as_its_floor(self):
        family = wrapper_rows(self.rows)
        counts = listed_files(family)
        for row in family:
            self.assertGreater(counts[row.id], 0, row.id)  # the witness: git listed the row's modules
        self.assertEqual(inexact_floors(family, counts), [])

    def test_a_floor_below_the_listed_modules_is_named(self):
        family = wrapper_rows(self.rows)
        listed = {row.id: row.min_wants for row in family}  # every floor exact, before the one below is planted
        n = listed["pytests-runner"]
        rows_ = [dataclasses.replace(r, min_wants=n - 1) if r.id == "pytests-runner" else r for r in family]
        want = [f"pytests-runner: min_wants {n - 1}, but its scope lists {n} tracked files"]
        self.assertEqual(inexact_floors(rows_, listed), want)

    def test_a_floor_above_the_listed_modules_is_named(self):
        family = wrapper_rows(self.rows)
        listed = {row.id: row.min_wants for row in family}  # every floor exact, before the one above is planted
        n = listed["pytests-bench"]
        rows_ = [dataclasses.replace(r, min_wants=n + 1) if r.id == "pytests-bench" else r for r in family]
        want = [f"pytests-bench: min_wants {n + 1}, but its scope lists {n} tracked files"]
        self.assertEqual(inexact_floors(rows_, listed), want)


class ProofsRowsPin(unittest.TestCase):
    """The real registry's rows that run the proofs wrapper: `proofs` and rows named after it, all blocking and at
    one set of tiers that holds T4, so no proof driver is left out of the strict gate's verdict; and each row of
    named drivers with a floor that is the number it names."""

    def setUp(self):
        self.rows = registry.load(os.path.join(support.GATE, "registry.json"))
        self.family = proofs_rows(self.rows)
        self.named = [row for row in self.family if row.id != "proofs"]
        code, out, err = support.run_tool(["git", "ls-files", "-z", "--", "gate/proofs/drivers"], support.REPO)
        self.assertEqual(code, 0, err)
        self.tracked = set(out.decode("utf-8", errors="replace").split("\0"))

    def replaced(self, row_id, **fields):
        """The proofs rows, the one named `row_id` with `fields` replaced."""
        return [dataclasses.replace(row, **fields) if row.id == row_id else row for row in self.family]

    def whole(self):
        """The `proofs` row: the one that runs every driver the other rows do not name."""
        (row,) = [row for row in self.family if row.id == "proofs"]
        return row

    def in_the_middle(self, scope, pathspec):
        """`scope` with `pathspec` put in its middle: neither its first pathspec nor its last, the two places a
        check could look at by position."""
        at = len(scope) // 2
        self.assertTrue(1 < at < len(scope), scope)
        return (*scope[:at], pathspec, *scope[at:])

    def test_the_rows_running_the_proofs_wrapper_share_their_tiers_block_and_run_at_t4(self):
        self.assertEqual([row.id for row in self.family], ["proofs", "proofs-2", "proofs-3", "proofs-4", "proofs-5"])
        self.assertEqual(unsound(self.family, PROOFS_FAMILY, "T4"), [])

    def test_a_row_dropped_to_the_nightly_tier_is_named(self):
        self.assertTrue(self.named, "the witness: a proofs row beside `proofs` to move")
        moved = self.named[-1].id
        want = [f"{moved}: tiers nightly, but proofs runs at T4"]
        self.assertEqual(unsound(self.replaced(moved, tiers=("nightly",)), PROOFS_FAMILY, "T4"), want)

    def test_every_row_at_the_nightly_tier_alone_is_named(self):
        rows_ = [dataclasses.replace(row, tiers=("nightly",)) for row in self.family]
        self.assertEqual(unsound(rows_, PROOFS_FAMILY, "T4"), ["proofs: tiers nightly, none of them T4"])

    def test_a_row_made_non_blocking_is_named(self):
        moved = self.named[-1].id
        self.assertEqual(unsound(self.replaced(moved, blocking=False), PROOFS_FAMILY, "T4"), [f"{moved}: not blocking"])

    def test_a_registry_with_no_proofs_row_is_named(self):
        rows_ = [row for row in self.rows if row not in self.family]
        self.assertEqual(unsound(proofs_rows(rows_), PROOFS_FAMILY, "T4"), ["no row runs the proofs wrapper"])

    def test_each_row_of_named_drivers_has_their_number_as_its_floor_and_proofs_excludes_them(self):
        self.assertTrue(self.named, "the witness: a row of named drivers to check")
        for row in self.named:
            self.assertGreater(len(row.expected_scope), 1, row.id)
        self.assertEqual(wrong_floors(self.family, self.tracked), [])

    def test_a_floor_below_the_number_of_named_drivers_is_named(self):
        row = self.named[0]
        count = len(row.expected_scope) - 1
        want = [f"{row.id}: min_wants {count - 1}, but its scope names {count} drivers"]
        self.assertEqual(wrong_floors(self.replaced(row.id, min_wants=count - 1), self.tracked), want)

    def test_a_named_driver_that_is_not_tracked_is_named(self):
        row = self.named[0]
        gone = row.expected_scope[1].removeprefix(":(glob)")
        self.assertIn(gone, self.tracked)
        self.assertEqual(wrong_floors(self.family, self.tracked - {gone}), [f"{row.id}: {gone} is not tracked"])

    def test_a_pathspec_that_names_more_than_one_driver_is_named(self):
        row = self.named[0]
        scope = (*row.expected_scope[:-1], ":(glob)gate/proofs/drivers/test_*.py")
        count = len(row.expected_scope) - 2
        gone = row.expected_scope[-1].removeprefix(":(glob)")
        want = [
            f"{row.id}: 1 of its pathspecs do not name one driver",
            f"{row.id}: min_wants {count + 1}, but its scope names {count} drivers",
            f"proofs: its exclusions are not the drivers the other rows name: {gone}",
        ]
        self.assertEqual(wrong_floors(self.replaced(row.id, expected_scope=scope), self.tracked), want)

    def test_a_named_driver_that_proofs_does_not_exclude_is_named(self):
        (whole,) = [row for row in self.family if row.id == "proofs"]
        kept = whole.expected_scope[-1].removeprefix(":(glob,exclude)")
        self.assertIn(kept, self.tracked)
        want = [f"proofs: its exclusions are not the drivers the other rows name: {kept}"]
        rows_ = self.replaced("proofs", expected_scope=whole.expected_scope[:-1])
        self.assertEqual(wrong_floors(rows_, self.tracked), want)

    def test_a_driver_named_by_two_rows_and_excluded_twice_is_named(self):
        first, second = self.named[0], self.named[1]
        driver = first.expected_scope[1].removeprefix(":(glob)")
        self.assertIn(driver, self.tracked)
        changes = {
            second.id: {
                "expected_scope": self.in_the_middle(second.expected_scope, f":(glob){driver}"),
                "min_wants": second.min_wants + 1,
            },
            "proofs": {"expected_scope": self.in_the_middle(self.whole().expected_scope, f":(glob,exclude){driver}")},
        }
        rows_ = [dataclasses.replace(row, **changes.get(row.id, {})) for row in self.family]
        self.assertEqual(wrong_floors(rows_, self.tracked), [f"{driver}: named by more than one proofs row"])

    def test_a_wildcard_exclusion_among_the_exclusions_of_proofs_is_named(self):
        scope = self.in_the_middle(self.whole().expected_scope, ":(glob,exclude)gate/proofs/drivers/test_n*.py")
        want = ["proofs: 1 of its pathspecs are not the exclusion of one driver"]
        self.assertEqual(wrong_floors(self.replaced("proofs", expected_scope=scope), self.tracked), want)

    def test_a_narrowed_first_pathspec_of_proofs_is_named(self):
        whole = self.whole()
        self.assertEqual(whole.expected_scope[1], PROOFS_GLOB)
        narrowed = ":(glob)gate/proofs/drivers/test_[a-m]*.py"
        scope = (whole.expected_scope[0], narrowed, *whole.expected_scope[2:])
        want = [f"proofs: its first pathspec is {narrowed}, not :(glob)gate/proofs/drivers/test_*.py"]
        self.assertEqual(wrong_floors(self.replaced("proofs", expected_scope=scope), self.tracked), want)

    def test_a_driver_proofs_excludes_twice_is_named(self):
        whole = self.whole()
        again = whole.expected_scope[2]
        driver = again.removeprefix(":(glob,exclude)")
        self.assertIn(driver, self.tracked)
        scope = self.in_the_middle(whole.expected_scope, again)
        want = [f"proofs: its exclusions are not the drivers the other rows name: {driver} excluded more than once"]
        self.assertEqual(wrong_floors(self.replaced("proofs", expected_scope=scope), self.tracked), want)

    def test_each_proofs_row_has_the_number_of_drivers_it_lists_as_its_floor(self):
        counts = listed_files(self.family)
        for row in self.family:
            self.assertGreater(counts[row.id], 0, row.id)  # the witness: git listed the row's drivers
        self.assertEqual(inexact_floors(self.family, counts), [])

    def test_a_floor_of_proofs_below_its_drivers_is_named(self):
        listed = {row.id: row.min_wants for row in self.family}  # every floor exact, before the one below is planted
        n = listed["proofs"]
        want = [f"proofs: min_wants {n - 1}, but its scope lists {n} tracked files"]
        self.assertEqual(inexact_floors(self.replaced("proofs", min_wants=n - 1), listed), want)

    def test_a_floor_of_proofs_above_its_drivers_is_named(self):
        listed = {row.id: row.min_wants for row in self.family}  # every floor exact, before the one above is planted
        n = listed["proofs"]
        want = [f"proofs: min_wants {n + 1}, but its scope lists {n} tracked files"]
        self.assertEqual(inexact_floors(self.replaced("proofs", min_wants=n + 1), listed), want)


class Wrappers(PythonRowsTest):
    def test_the_watchdog_reaches_a_module_the_wrapper_started(self):
        # A wrapper's children stay in its process group: in a session of their own they would outlive the row.
        self.check_the_watchdog_reaches_a_module_the_wrapper_started("")

    def test_the_watchdog_reaches_a_module_whose_term_a_thread_takes(self):
        # Only the watchdog's timer fires here, never the grace's: the row ends only if the module ends on the TERM,
        # by the shim's handler. A wait in pause() sleeps through a TERM taken just before it, and the row never
        # ends. Forced, not left to timing: a thread of the module takes every TERM.
        self.check_the_watchdog_reaches_a_module_the_wrapper_started(support.thread_taking_signal_code("SIGTERM"))

    def check_the_watchdog_reaches_a_module_the_wrapper_started(self, prelude: str) -> None:
        w = self.witness("start")
        hold = f"__import__('os').write(__import__('os').open({w.path!r}, 1), b's')\n        wait_for_signal_handlers()"
        module = prelude + support.SIGNAL_HANDLER_WAIT_CODE + PASSING_MODULE.replace("self.assertTrue(True)", hold)
        self.track("gate/x/test_a.py", module)
        h = self.start([self.row("pytests", command=files_wrapper("pytests"), expected_scope=TESTS, job="test")])
        w.started(1)
        self.timers.expect("watchdog:test/pytests").fire()
        h.join()
        self.assertEqual(self.reason("pytests", "test"), "timeout after 60s")
        w.gone()


class Start(PythonRowsTest):
    def test_start_resets_sigchld_to_its_default(self):
        # An ignored SIGCHLD survives exec. A real signal handler stands in for it: only test_sigchld.py may name the
        # ignore disposition (ruff.toml's one TID251 waiver for SIG_IGN), and any non-default value proves the reset
        # ran.
        self.addCleanup(signal.signal, signal.SIGCHLD, signal.getsignal(signal.SIGCHLD))
        signal.signal(signal.SIGCHLD, lambda signum, frame: None)
        with mock.patch.dict(os.environ, GATE_ROW_DIR=self.root):
            self.assertEqual(rows.start(), self.root)
        self.assertEqual(signal.getsignal(signal.SIGCHLD), signal.SIG_DFL)


class Pyfloor(PythonRowsTest):
    def pyfloor(self, *paths):
        self.run_rows(
            [self.row("pyfloor", command=files_wrapper("pyfloor"), expected_scope=("git", *paths), job="lint")]
        )
        return self.reason("pyfloor")

    def test_the_modules_run_under_the_floor(self):
        body = PASSING_MODULE.replace("assertTrue(True)", "assertEqual(__import__('sys').version_info[:2], (3, 12))")
        self.track("gate/x/test_a.py", body)
        self.track("gate/x/test_b.py", body)
        self.assertEqual(self.pyfloor("gate/x/test_a.py", "gate/x/test_b.py"), "covered 2")

    def test_only_the_listed_modules_run(self):
        self.track("gate/x/test_a.py", PASSING_MODULE)
        self.track("gate/x/test_other.py", "raise SystemExit('not listed')\n")
        self.assertEqual(self.pyfloor("gate/x/test_a.py"), "covered 1")

    def test_syntax_newer_than_the_floor_is_red(self):
        # An unparenthesised except is 3.14 syntax: the floor interpreter cannot import the module.
        body = PASSING_MODULE.replace(
            "self.assertTrue(True)", "try:\n            pass\n        except ValueError, TypeError:\n            pass"
        )
        self.track("gate/x/test_a.py", body)
        self.assertEqual(
            self.pyfloor("gate/x/test_a.py"), "exit 1: gate/x/test_a.py: pyshim: gate.x.test_a: import error"
        )

    def test_an_api_newer_than_the_floor_is_red(self):
        # copy.replace is new in 3.13: under the floor interpreter the test errors.
        body = PASSING_MODULE.replace("assertTrue(True)", "assertTrue(__import__('copy').replace)")
        self.track("gate/x/test_a.py", body)
        want = "exit 1: gate/x/test_a.py: pyshim: gate.x.test_a: failed: 0 failures, 1 errors"
        self.assertEqual(self.pyfloor("gate/x/test_a.py"), want)

    def test_two_modules_sharing_a_name_are_refused_before_any_runs(self):
        # run_modules, which serves pyfloor, pytests and proofs, judges its own list first. `gate/x.b/test_c.py` and
        # `gate/x/b/test_c.py` both name gate.x.b.test_c, so the dotted one would never run while its path counted as
        # passed.
        ran = os.path.join(self.root, "ran")
        body = f"with open({ran!r}, 'a') as f:\n    f.write(__file__ + '\\n')\n" + PASSING_MODULE
        self.track("gate/x/b/__init__.py", "")
        self.track("gate/x/b/test_c.py", body)
        self.assertEqual(self.pyfloor("gate/x/b/test_c.py"), "covered 1")
        self.assertTrue(os.path.exists(ran), "the witness: a module that runs writes the marker")
        os.remove(ran)
        shutil.rmtree(self.run_dir)  # the second run's own run directory
        self.track("gate/x.b/test_c.py", body)
        reason = self.pyfloor("gate/x/b/test_c.py", "gate/x.b/test_c.py")
        self.assertTrue(reason.startswith("exit 1: "), reason)
        out = self.row_file("lint", "pyfloor", "stdout").decode()
        self.assertIn("gate/x.b/test_c.py and gate/x/b/test_c.py share the module name gate.x.b.test_c", out)
        self.assertFalse(os.path.exists(ran), "a module ran although the listing was refused")

    def test_the_real_guard_module_passes_under_the_floor(self):
        # One of the floor modules pyfloor's expected_scope lists, run for real from the real repository through the
        # wrapper.
        scope = ("git", "gate/runner/tests/test_run_guard.py")
        self.run_rows([self.row("pyfloor", command=files_wrapper("pyfloor"), expected_scope=scope)], repo=support.REPO)
        self.assertEqual(self.reason("pyfloor"), "covered 1")


class TrackedListFailure(support.GateTest):
    def test_a_failed_git_ls_files_is_a_failed_line(self):
        outside = os.path.join(self.root, "outside")  # no repository here or above: git ls-files fails
        os.mkdir(outside)
        listing = os.path.join(self.root, "files.nul")
        with open(listing, "wb"):
            pass
        env = dict(support.base_env(), GATE_ROW_DIR=self.run_dir, GIT_CEILING_DIRECTORIES=self.root)
        argv = [sys.executable, "-I", "-B", "-X", "utf8", os.path.join(ROWS, "pytests.py"), listing]
        code, out, err = support.run_tool(argv, outside, env)
        text = out.decode("utf-8", errors="replace")
        self.assertEqual(code, 1, err.decode("utf-8", errors="replace"))
        self.assertRegex(text, r"\AGATE_COVERED 0\nfailed: git ls-files: exit [1-9][0-9]*: fatal: not a git repository")
        self.assertEqual(text.count("failed: "), 1, text)

    def test_the_proofs_rows_failed_git_ls_files_is_a_failed_line(self):
        # No repository here or above: neither the registry nor the tracked drivers can be read, and each is a line.
        outside = os.path.join(self.root, "outside")
        os.mkdir(outside)
        listing = os.path.join(self.root, "files.nul")
        with open(listing, "wb"):
            pass
        env = dict(support.base_env(), GATE_ROW="proofs", GATE_ROW_DIR=self.run_dir)
        env["GIT_CEILING_DIRECTORIES"] = self.root
        code, out, err = support.run_tool(list(proofs_wrapper(listing)), outside, env)
        text = out.decode("utf-8", errors="replace")
        self.assertEqual(code, 1, text + err.decode("utf-8", errors="replace"))
        self.assertRegex(text, r"(?m)^failed: git ls-files: exit [1-9][0-9]*: fatal: not a git repository")
        self.assertRegex(text, rf"(?m)^failed: cannot read {REGISTRY}: ")
        self.assertEqual(text.count("failed: "), 2, text)
