"""sort.sort: which red records are pins to update and which are breaks.

The shapes as these tests read them: a record is the runner's record (`id`, `job`, `verdict`, `reason`) with
`failures`, a list of `[test id, failure text]` pairs (a non-test red, such as census.md or a go.mod toolchain line,
is a pair whose id names it); `pin_tests` maps a test id to a regular-expression string its failure text must match
(re.search); `Result.pins` and `Result.breaks` are sequences whose items name the test id or the row and failure.
Assertions read their str().
"""

import json
import unittest

from gate.canary import sort
from gate.canary.tests.support import LINE_NAMES, LINES, pin_tests_text

PIN = "gate.toolchain.tests.test_manifest.RealPins.test_ruff_version"
PIN_TESTS = {PIN: r"0\.17\.3", "census.md": r"^census\.md: ruff 0\.17\.3"}
STRUCTURAL = ["canary: ruff.path_dir changed: . → bin"]


def record(row: str, failures: list[list[str]], verdict: str = "fail") -> dict:
    # A red record's reason is verdict.decide's for a row red by its own exit code (`exit N: …`): any other reason
    # makes the record a break whatever its failures (the RedByReason tests pin that rule).
    said = "; ".join(f"{test}: {text}" for test, text in failures)
    reason = "ok" if verdict == "pass" else f"exit 1: {said}" if said else "exit 1"
    return {"id": row, "job": "lint", "verdict": verdict, "reason": reason, "failures": failures}


def text(items) -> str:
    return "\n".join(str(item) for item in items)


class Sort(unittest.TestCase):
    def setUp(self) -> None:
        from gate.canary import sort  # imported per test: a missing module fails each test by name

        self.sort = sort.sort

    def test_pin_failure_on_its_version_is_a_pin(self):
        got = self.sort([record("unit", [[PIN, "AssertionError: '0.17.5' != '0.17.3'"]])], PIN_TESTS, [])
        self.assertIn(PIN, text(got.pins))
        self.assertEqual(list(got.breaks), [])

    def test_pin_test_failing_on_a_hash_is_a_break(self):
        # The same test, red on something its pattern does not name.
        got = self.sort([record("unit", [[PIN, "AssertionError: tree_sha256 4bda7c != 9079ac"]])], PIN_TESTS, [])
        self.assertEqual(list(got.pins), [])
        self.assertIn("tree_sha256 4bda7c", text(got.breaks))

    def test_record_with_pin_and_other_failure_is_a_break(self):
        # Every failure in a record must be a pin for the record to be one.
        other = "gate.runner.tests.test_rows.Ruff.test_format"
        got = self.sort(
            [record("unit", [[PIN, "AssertionError: '0.17.5' != '0.17.3'"], [other, "AssertionError: E501 moved"]])],
            PIN_TESTS,
            [],
        )
        self.assertEqual(list(got.pins), [])
        self.assertIn(other, text(got.breaks))
        self.assertIn("E501 moved", text(got.breaks))

    def test_any_other_red_is_a_break_named(self):
        got = self.sort([record("ruff", [["ruff", "gate/x.py:3:1: E999 new rule"]])], PIN_TESTS, [])
        self.assertEqual(list(got.pins), [])
        self.assertIn("ruff", text(got.breaks))
        self.assertIn("E999 new rule", text(got.breaks))

    def test_non_test_pin_red_is_a_pin(self):
        got = self.sort(
            [record("census", [["census.md", "census.md: ruff 0.17.3 is not tools.json's 0.17.5"]])], PIN_TESTS, []
        )
        self.assertIn("census.md", text(got.pins))
        self.assertEqual(list(got.breaks), [])

    def test_a_structural_fault_makes_every_pin_a_break(self):
        # A moved path_dir is a named break, never "pins to update".
        got = self.sort([record("unit", [[PIN, "AssertionError: '0.17.5' != '0.17.3'"]])], PIN_TESTS, STRUCTURAL)
        self.assertEqual(list(got.pins), [])
        self.assertIn("canary: ruff.path_dir changed: . → bin", text(got.breaks))

    def test_a_structural_fault_alone_is_a_break(self):
        got = self.sort([record("unit", [], verdict="pass")], PIN_TESTS, STRUCTURAL)
        self.assertIn("canary: ruff.path_dir changed: . → bin", text(got.breaks))

    def test_green_records_sort_to_nothing(self):
        got = self.sort([record("unit", [], verdict="pass"), record("ruff", [], verdict="pass")], PIN_TESTS, [])
        self.assertEqual((list(got.pins), list(got.breaks)), ([], []))

    def test_a_red_record_with_no_failures_read_is_a_break(self):
        red = record("deps", [])
        red["reason"] = "deps: timed out after 180 s"
        got = self.sort([red], PIN_TESTS, [])
        self.assertEqual(list(got.pins), [])
        self.assertIn("deps", text(got.breaks))
        self.assertIn("timed out", text(got.breaks))


MANIFEST_PIN = (
    "gate.toolchain.tests.test_manifest.Load.test_the_committed_tools_json_loads_in_file_order_for_both_platforms"
)
MANIFEST_FILE = "gate/toolchain/tests/test_manifest.py"
LINES_FILE = "gate/toolchain/tests/test_toolchain_lines.py"
# The manifest pin's first text shape (pin_tests.json), as unittest shortens a long list's repr.
MANIFEST_TEXT = (
    "AssertionError: Lists differ: [('py[93 chars]bin'), ('go', 'go1.27.5', 'go', 'bin'), ('go[84 chars]'.')] "
    "!= [('py[93 chars]bin'), ('go', 'go1.27.4', 'go', 'bin'), ('go[84 chars]'.')]"
)
STALE = "update the toolchain line with the bump"


def red(row: str, reason: str, *failures: tuple[str, str]) -> dict:
    return {"id": row, "job": "test", "verdict": "fail", "reason": reason, "failures": [list(f) for f in failures]}


class RedByReason(unittest.TestCase):
    """verdict.decide ranks a stop, a timeout, left-running processes, a kill by signal and a coverage fault above the
    row's exit code, so a red record whose reason is not `exit …` is a break by its reason, whatever failed lines it
    printed; its pins are not listed as pins."""

    PIN_TESTS = {MANIFEST_PIN: r"AssertionError: Lists differ: \[(?:\('py|'/c/py)"}

    def test_a_record_red_by_its_exit_code_with_only_pins_is_pins(self):
        # The positive witness for the next test: the same failure under the exit-code kind is a pin.
        got = sort.sort([red("pytests", "exit 1: failed: x", (MANIFEST_PIN, MANIFEST_TEXT))], self.PIN_TESTS, [])
        self.assertEqual(got, sort.Result((f"{MANIFEST_PIN} ({MANIFEST_FILE})",), ()))

    def test_a_record_red_for_another_reason_is_a_break_by_its_reason_and_lists_no_pin(self):
        # The record's reason, not its failures, decides: a break, and the manifest pin it printed is no pin.
        for reason in (
            "timeout after 900s",
            "killed by signal 9",
            "left running processes: pid 4242 (python3.15)",
            "covered 81 ≠ expected 82",
        ):
            with self.subTest(reason=reason):
                got = sort.sort([red("pytests", reason, (MANIFEST_PIN, MANIFEST_TEXT))], self.PIN_TESTS, [])
                self.assertEqual(got, sort.Result((), (f"pytests: {reason}",)))

    def test_a_record_red_for_another_reason_still_names_its_other_failures(self):
        # The timeout is named beside the failure no pattern found.
        other = ("gate.runner.tests.test_rows.Ruff.test_format", "AssertionError: E501 moved")
        got = sort.sort(
            [red("pytests", "timeout after 900s", (MANIFEST_PIN, MANIFEST_TEXT), other)], self.PIN_TESTS, []
        )
        self.assertEqual(
            got,
            sort.Result(
                (),
                (
                    "pytests: gate.runner.tests.test_rows.Ruff.test_format: AssertionError: E501 moved",
                    "pytests: timeout after 900s",
                ),
            ),
        )


class GoOnlyCandidate(unittest.TestCase):
    """A candidate that moves only Go's patch release reds the manifest's file-order pin (pytests and pyfloor) and the
    toolchain-line tests (pytests: pyfloor's registry row runs five files, not that one); all are "pins to update",
    the toolchain-line ones named unmeasured."""

    def test_a_go_only_candidate_sorts_to_pins_and_no_breaks(self):
        # pin_tests.json names each toolchain-line test, so none of the three is a break.
        text = pin_tests_text()
        pins = sort.load_pin_tests(text)
        stale = (
            "go.mod says toolchain go1.27.4, tools.json pins go1.27.5: " + STALE + "; "
            "gate/proofs/go.mod says toolchain go1.27.4, tools.json pins go1.27.5: " + STALE
        )
        records = [
            red(
                "pytests",
                "exit 1: failed: gate/toolchain/tests/test_manifest.py: 1 failure",
                (MANIFEST_PIN, MANIFEST_TEXT),
                (LINES + LINE_NAMES[0], f"AssertionError: the witness, an unedited copy: {stale}"),
                (LINES + LINE_NAMES[1], f"AssertionError: the witness, an unedited copy: {stale}"),
                (LINES + LINE_NAMES[2], f"AssertionError: the repository: {stale}"),
            ),
            red(
                "pyfloor",
                "exit 1: failed: gate/toolchain/tests/test_manifest.py: 1 failure",
                (MANIFEST_PIN, MANIFEST_TEXT),
            ),
            {"id": "vulns", "job": "test", "verdict": "pass", "reason": "ok", "failures": []},
        ]
        got = sort.sort(records, pins, [], unmeasured=sort.unmeasured(text))
        want_pins = (
            f"{MANIFEST_PIN} ({MANIFEST_FILE})",
            *(f"{LINES}{name} ({LINES_FILE}; unmeasured pin)" for name in LINE_NAMES),
        )
        self.assertEqual(got, sort.Result(want_pins, ()))

    def test_the_note_names_the_test_that_reads_the_toolchain_lines(self):
        # test_toolchain_lines reads go.mod's toolchain lines, in pytests; the note names it.
        note = json.loads(pin_tests_text())["note"]
        self.assertNotIn("no row reads go.mod's toolchain lines", note)
        self.assertIn("test_toolchain_lines", note)


if __name__ == "__main__":
    unittest.main()
