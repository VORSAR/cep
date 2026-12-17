"""The real race wrapper over temporary Go modules, with the pinned go: its verdicts, its --repeat flag with the
stress timeout a repeat brings, and the arguments it refuses.

Teeth: the wrapper's count comes from go test's own work, so a narrowed run is red, naming both numbers, and the
full control passes. The row's --timeout flag and go test's default timeout are in test_rows_race_timeout; both
modules' Race classes share RaceRow, which is in support_rows_go.

RacePackages holds the check a plain race row makes before go test starts: every package of the tree is in exactly
one of the tracked registry's race rows that have no --repeat.
"""

import os
from unittest import mock

from gate.runner import scope as runner_scope
from gate.runner.rows import race as race_row
from gate.runner.tests.support_rows_go import RaceRow

# A `go` that logs its arguments as LOGGED_GO does, then answers every `go list` after the first in the planted way
# and becomes the pinned go for any other call. The first `go list` is the runner's, expanding the row's scope; the
# next is the wrapper's own.
SECOND_LIST = """\
import json, os, sys
with open(LOG, "a", encoding="utf-8") as log:
    log.write(json.dumps(sys.argv[1:]) + "\\n")
with open(LOG, encoding="utf-8") as log:
    lists = sum(1 for line in log if json.loads(line)[:1] == ["list"])
if sys.argv[1:2] == ["list"] and lists > 1:
    PLANT
os.execv(REAL, [REAL, *sys.argv[1:]])
"""
LIST_EXITS_3 = SECOND_LIST.replace("PLANT", 'sys.stderr.write("go: planted\\nfailure\\n")\n    sys.exit(3)')
LIST_PRINTS_NO_JSON = SECOND_LIST.replace("PLANT", 'print("not json")\n    sys.exit(0)')


class Race(RaceRow):
    RACY = (
        'package p\n\nimport (\n\t"sync"\n\t"testing"\n)\n\n'
        "func TestRacy(t *testing.T) {\n\tn := 0\n\tvar wg sync.WaitGroup\n\tfor range 2 {\n\t\twg.Add(1)\n"
        "\t\tgo func() { defer wg.Done(); n++ }()\n\t}\n\twg.Wait()\n\t_ = n\n}\n"
    )

    def test_passing_packages(self):
        self.package("a")
        self.package("b")
        self.assertEqual(self.race(), "covered 2")

    def test_narrowed_to_one_of_two_packages_is_red(self):
        self.package("a")
        self.package("b")
        self.assertEqual(self.race("./a"), "covered 1 ≠ expected 2")

    def test_a_data_race_fails_naming_its_test(self):
        self.package("a")
        self.package("b", self.RACY)
        self.assertEqual(self.race(), "exit 1: ex.com/m/b: TestRacy")
        self.assertIn("ex.com/m/b: TestRacy", self.stdout("race", "race"))

    def test_a_repeat_gives_go_test_the_stress_timeout(self):
        # The nightly race-stress row: go test's default -timeout 10m covers all N runs in one test binary, and 20
        # runs of ./internal/runtime took 519.8 s on CI one night and 601 s (timed out) the next.
        self.assertEqual(
            self.go_test_argv("--repeat=20", "./..."),
            ["test", "-race", "-json", "-count=20", "-timeout", race_row.STRESS_TIMEOUT, "./..."],
        )

    def test_a_repeat_of_one_still_gives_go_test_the_stress_timeout(self):
        # The rule is any --repeat, not a repeat above one.
        self.assertEqual(
            self.go_test_argv("--repeat=1", "./..."),
            ["test", "-race", "-json", "-count=1", "-timeout", race_row.STRESS_TIMEOUT, "./..."],
        )

    def test_a_repeat_runs_every_test_that_many_times(self):
        # The nightly race-stress row: --repeat=N is go test's -count=N; a pass needs every run to pass.
        self.package("a")
        self.assertEqual(self.race("--repeat=3", "./..."), "covered 1")
        passes = b'"Action":"pass","Package":"ex.com/m/a","Test":"TestOk"'
        self.assertEqual(self.row_file("race", "race", "test.json").count(passes), 3)

    # One grammar for N, covered.py's for a count: a whole number from 1 to 999999999, ASCII digits, no sign, space,
    # underscore or leading zero. Anything else is refused before go runs, with one message.
    USAGE_N = "exit 1: usage: --repeat=N with N a whole number from 1 to 999999999, not "

    def test_a_repeat_that_is_not_a_number_is_a_usage_failure(self):
        self.assertRefusedBeforeGo(self.USAGE_N + "'x'", "--repeat=x", "./...")

    def test_a_repeat_of_zero_is_a_usage_failure(self):
        # go test's -count=0 runs no test, which the row would read as "no test ran": a weak reason for a bad flag.
        self.assertRefusedBeforeGo(self.USAGE_N + "'0'", "--repeat=0", "./...")

    def test_a_negative_repeat_is_a_usage_failure(self):
        # go test refuses -count=-1, which the row would read as a failed package: a weak reason for a bad flag.
        self.assertRefusedBeforeGo(self.USAGE_N + "'-1'", "--repeat=-1", "./...")

    def test_a_repeat_with_a_plus_sign_is_a_usage_failure(self):
        self.assertRefusedBeforeGo(self.USAGE_N + "'+3'", "--repeat=+3", "./...")

    def test_a_repeat_with_a_leading_space_is_a_usage_failure(self):
        self.assertRefusedBeforeGo(self.USAGE_N + "' 3'", "--repeat= 3", "./...")

    def test_a_repeat_with_an_underscore_is_a_usage_failure(self):
        self.assertRefusedBeforeGo(self.USAGE_N + "'1_0'", "--repeat=1_0", "./...")

    def test_a_repeat_with_a_leading_zero_is_a_usage_failure(self):
        self.assertRefusedBeforeGo(self.USAGE_N + "'03'", "--repeat=03", "./...")

    def test_a_repeat_in_non_ascii_digits_is_a_usage_failure(self):
        # ARABIC-INDIC DIGIT THREE, which int() reads as 3; written as an escape, never as the raw character.
        self.assertRefusedBeforeGo(self.USAGE_N + "'\u0663'", "--repeat=\u0663", "./...")

    def test_a_repeat_past_go_tests_count_is_a_usage_failure(self):
        # 2^63: go test's -count cannot hold it and exits 2, which the row would read as a bare "go test exit 2".
        self.assertRefusedBeforeGo(self.USAGE_N + "'9223372036854775808'", "--repeat=9223372036854775808", "./...")

    def test_a_repeat_with_its_value_as_the_next_argument_is_a_usage_failure(self):
        # The other arguments are package patterns, and no package pattern starts with a dash.
        self.assertRefusedBeforeGo(self.USAGE_ARG.format("--repeat"), "--repeat", "20", "./...")

    def test_a_dash_argument_is_a_usage_failure(self):
        self.assertRefusedBeforeGo(self.USAGE_ARG.format("-x"), "-x", "./...")


class RacePackages(RaceRow):
    """A plain race row, before go test starts, reads the tracked registry's race rows that have no --repeat and
    fails for each package of `./...` that none of them runs, or that two of them run. One row over the whole tree,
    which RaceRow registers, is the passing shape that Race's tests run under."""

    NO_ROW = (
        "no race row runs it: add it to one race row's command and expected_scope in gate/registry.json, "
        "and to that row's instrument in gate/law.json"
    )
    A_ONLY = ("go", "./a")

    def failed_lines(self):
        return [line for line in self.stdout("race", "race").split("\n") if line.startswith("failed: ")]

    def assertStoppedBeforeGoTest(self, calls):
        """The wrapper listed the whole tree through the logged go, so the check had its chance, and never ran go
        test."""
        self.assertIn(["list", "-e", "-json", "./..."], calls)
        self.assertEqual([c for c in calls if c[:1] == ["test"]], [], calls)
        self.assertFalse(os.path.exists(os.path.join(self.run_dir, "rows", "race", "race", "test.json")))
        self.assertIn("GATE_COVERED 0\n", self.stdout("race", "race"))

    def test_a_package_in_no_race_row_fails_naming_it_before_go_test(self):
        self.package("b")
        self.package("c")
        self.register(self.registered("race", "./a"))
        reason, calls = self.go_calls("./a", scope=self.A_ONLY)
        self.assertEqual(reason, f"exit 1: ex.com/m/b: {self.NO_ROW}")
        self.assertEqual(
            self.failed_lines(), [f"failed: ex.com/m/b: {self.NO_ROW}", f"failed: ex.com/m/c: {self.NO_ROW}"]
        )
        self.assertStoppedBeforeGoTest(calls)

    def test_a_package_in_two_race_rows_fails_naming_both_rows_before_go_test(self):
        self.package("b")
        self.register(self.registered("race-a", "./a"), self.registered("race", "./..."))
        reason, calls = self.go_calls("./a", scope=self.A_ONLY)
        why = "rows race and race-a each run it: leave it in one row's packages"
        self.assertEqual(reason, f"exit 1: ex.com/m/a: {why}")
        self.assertEqual(self.failed_lines(), [f"failed: ex.com/m/a: {why}"])
        self.assertStoppedBeforeGoTest(calls)

    def test_every_package_in_exactly_one_of_two_rows_passes(self):
        self.package("b")
        self.register(self.registered("race-a", "./a"), self.registered("race-b", "--timeout=7m", "./b"))
        reason, calls = self.go_calls("./a", scope=self.A_ONLY)
        self.assertEqual(reason, "covered 1")
        self.assertEqual([c for c in calls if c[:1] == ["test"]], [["test", "-race", "-json", "-count=1", "./a"]])

    def test_a_row_with_a_repeat_does_not_count_as_running_a_package(self):
        self.package("b")
        self.register(self.registered("race", "./a"), self.registered("race-stress", "--repeat=20", "./b"))
        reason, calls = self.go_calls("./a", scope=self.A_ONLY)
        self.assertEqual(reason, f"exit 1: ex.com/m/b: {self.NO_ROW}")
        self.assertStoppedBeforeGoTest(calls)

    def test_a_run_with_a_repeat_makes_no_check(self):
        # The same registry fails a run without --repeat (test_a_package_in_no_race_row_...): b is in no race row.
        self.package("b")
        self.register(self.registered("race", "./a"))
        reason, calls = self.go_calls("--repeat=1", "./a", scope=self.A_ONLY)
        self.assertEqual(reason, "covered 1")
        self.assertEqual([c for c in calls if c[:1] == ["list"]], [["list", "-e", "-json", "./a"]])

    def test_a_missing_registry_fails_before_go_test(self):
        self.git("rm", "-q", "-f", "--", "gate/registry.json")
        reason, calls = self.go_calls()
        self.assertEqual(
            reason,
            "exit 1: cannot read gate/registry.json: [Errno 2] No such file or directory: 'gate/registry.json'",
        )
        self.assertEqual([c for c in calls if c[:1] == ["test"]], [], calls)
        self.assertIn("GATE_COVERED 0\n", self.stdout("race", "race"))

    def test_a_registry_that_is_not_json_fails_before_go_test(self):
        self.track("gate/registry.json", "{")
        reason, calls = self.go_calls()
        self.assertTrue(reason.startswith("exit 1: gate/registry.json: not JSON: "), reason)
        self.assertEqual([c for c in calls if c[:1] == ["test"]], [], calls)
        self.assertIn("GATE_COVERED 0\n", self.stdout("race", "race"))

    def test_a_failing_go_list_fails_before_go_test(self):
        reason, calls = self.go_calls(go=LIST_EXITS_3)
        self.assertEqual(reason, "exit 1: go list ./...: exit 3: go: planted failure")
        self.assertStoppedBeforeGoTest(calls)

    def test_a_go_list_that_prints_no_json_fails_before_go_test(self):
        reason, calls = self.go_calls(go=LIST_PRINTS_NO_JSON)
        self.assertTrue(reason.startswith("exit 1: go list ./...: unreadable output: "), reason)
        self.assertStoppedBeforeGoTest(calls)

    def test_a_package_is_what_the_runners_go_scope_counts(self):
        # The wrapper's rule for a real package is the runner's (gate/runner/scope.py), entry by entry.
        entries = [
            {"ImportPath": "ex.com/m/a"},
            {"ImportPath": "./a"},
            {"ImportPath": "."},
            {"ImportPath": "../a"},
            {"ImportPath": "ex.com/m/empty", "Error": {"Err": "no Go files in /m/empty"}},
            {"ImportPath": "ex.com/m/x", "Error": {"Err": "pattern ./x: matched no packages"}},
            {"ImportPath": "ex.com/m/broken", "Error": {"Err": "expected 'package', found 'EOF'"}},
            {},
        ]
        real = [e.get("ImportPath") for e in entries if runner_scope._is_real(e)]
        self.assertEqual(real, ["ex.com/m/a", "ex.com/m/broken", None])  # positive witness: the rule sorts these
        self.assertEqual([e.get("ImportPath") for e in entries if race_row.is_real(e)], real)

    def test_what_is_not_a_package_is_the_runners_own_list(self):
        # The wrapper keeps a copy of the runner's list: the two are one rule only while they are equal.
        self.assertEqual(race_row.NOT_A_PACKAGE, runner_scope._NOT_A_PACKAGE)
        # The wrapper's rule reads its copy: without the copy's last text, the entry that text rules out is a package.
        unmatched = {"ImportPath": "ex.com/m/x", "Error": {"Err": "pattern ./x: matched no packages"}}
        self.assertIn(runner_scope._NOT_A_PACKAGE[-1], unmatched["Error"]["Err"])
        self.assertFalse(race_row.is_real(unmatched))
        with mock.patch.object(race_row, "NOT_A_PACKAGE", runner_scope._NOT_A_PACKAGE[:-1]):
            self.assertTrue(race_row.is_real(unmatched))
