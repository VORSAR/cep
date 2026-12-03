"""The real race wrapper over temporary Go modules, with the pinned go: the -timeout go test gets from the row's
--timeout flag, go's own default without a flag, and the --timeout values the row refuses.

The row's verdicts and its --repeat flag are in test_rows_go_race; both modules' Race classes share RaceRow, which
is in test_rows_go.
"""

import os

from gate.runner import registry
from gate.runner.tests import support
from gate.runner.tests.test_rows_go import RaceRow


class Race(RaceRow):
    def test_the_race_stress_inmemory_rows_own_repeat_and_timeout_reach_go_test(self):
        # WQ-7: the real row's flags, read from the registry, reach go test as -count=20 and -timeout 5m. Its one
        # package, ./io/inmemory, is not in this module, so the row's flags run over ./... here.
        row = {r.id: r for r in registry.load(os.path.join(support.GATE, "registry.json"))}["race-stress-inmemory"]
        after = list(row.command[row.command.index("gate/runner/rows/race.py") + 1 :])
        self.assertEqual(after[-1], "./io/inmemory", row.command)
        self.assertEqual(
            self.go_test_argv(*after[:-1], "./..."),
            ["test", "-race", "-json", "-count=20", "-timeout", "5m", "./..."],
        )

    def test_no_repeat_leaves_go_tests_default_timeout(self):
        self.assertEqual(self.go_test_argv("./..."), ["test", "-race", "-json", "-count=1", "./..."])

    # --timeout=Nm (S1.1c-11, lane C): a row's own go test -timeout, N whole minutes from 1 to 999 in the count's
    # grammar (ASCII digits, no sign, space, underscore or leading zero) and the unit `m` alone; go's duration would
    # overflow at 999999999m, and the registry's longest row is an hour.
    USAGE_T = "exit 1: usage: --timeout=Nm with N a whole number of minutes from 1 to 999, not "

    def test_a_timeout_gives_go_test_that_timeout_in_place_of_the_stress_timeout(self):
        self.assertEqual(
            self.go_test_argv("--repeat=3", "--timeout=40m", "./..."),
            ["test", "-race", "-json", "-count=3", "-timeout", "40m", "./..."],
        )

    def test_a_timeout_before_the_repeat_still_wins(self):
        self.assertEqual(
            self.go_test_argv("--timeout=7m", "--repeat=3", "./..."),
            ["test", "-race", "-json", "-count=3", "-timeout", "7m", "./..."],
        )

    def test_a_timeout_without_a_repeat_gives_go_test_that_timeout(self):
        self.assertEqual(
            self.go_test_argv("--timeout=7m", "./..."),
            ["test", "-race", "-json", "-count=1", "-timeout", "7m", "./..."],
        )

    def test_the_longest_timeout_reaches_go_test(self):
        self.assertEqual(
            self.go_test_argv("--timeout=999m", "./..."),
            ["test", "-race", "-json", "-count=1", "-timeout", "999m", "./..."],
        )

    def test_a_timeout_without_its_unit_is_a_usage_failure(self):
        self.assertRefusedBeforeGo(self.USAGE_T + "'10'", "--timeout=10", "./...")

    def test_a_timeout_in_seconds_is_a_usage_failure(self):
        self.assertRefusedBeforeGo(self.USAGE_T + "'600s'", "--timeout=600s", "./...")

    def test_a_timeout_that_is_not_a_number_is_a_usage_failure(self):
        self.assertRefusedBeforeGo(self.USAGE_T + "'xm'", "--timeout=xm", "./...")

    def test_a_timeout_of_zero_is_a_usage_failure(self):
        # go test's -timeout 0 disables the timeout: the opposite of what the flag is for.
        self.assertRefusedBeforeGo(self.USAGE_T + "'0m'", "--timeout=0m", "./...")

    def test_a_timeout_with_a_leading_zero_is_a_usage_failure(self):
        self.assertRefusedBeforeGo(self.USAGE_T + "'05m'", "--timeout=05m", "./...")

    def test_a_timeout_with_a_sign_is_a_usage_failure(self):
        self.assertRefusedBeforeGo(self.USAGE_T + "'+5m'", "--timeout=+5m", "./...")

    def test_a_timeout_past_999_minutes_is_a_usage_failure(self):
        self.assertRefusedBeforeGo(self.USAGE_T + "'1000m'", "--timeout=1000m", "./...")

    def test_a_timeout_in_non_ascii_digits_is_a_usage_failure(self):
        # ARABIC-INDIC DIGIT FIVE, written as an escape, never as the raw character.
        self.assertRefusedBeforeGo(self.USAGE_T + "'\u0665m'", "--timeout=\u0665m", "./...")

    def test_a_timeout_with_its_value_as_the_next_argument_is_a_usage_failure(self):
        self.assertRefusedBeforeGo(self.USAGE_ARG.format("--timeout"), "--timeout", "7m", "./...")
