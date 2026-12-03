"""The real race wrapper over temporary Go modules, with the pinned go: its verdicts, its --repeat flag with the
stress timeout a repeat brings, and the arguments it refuses.

Teeth: the wrapper's count comes from go test's own work, so a narrowed run is red, naming both numbers, and the
full control passes. The row's --timeout flag and go test's default timeout are in test_rows_go_race_timeout; both
modules' Race classes share RaceRow, which is in test_rows_go.
"""

from gate.runner.rows import race as race_row
from gate.runner.tests.test_rows_go import RaceRow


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
