"""mutate.py --subtest: one subtest of a Go test as the target, run and judged by its own result line.

The fixture Go module and MutateToolTest, the repository each test owns, are support.py's.
"""

import re
import subprocess
import unittest

from gate.bench.tests.support import CAUGHT, MutateToolTest


def ran(out: str) -> list[str]:
    """The `ran:` lines a run printed, in order."""
    return [line for line in out.splitlines() if line.startswith("ran: ")]


class Subtests(MutateToolTest):
    """--subtest: the level path rewritten as go test names it, QuoteMeta'd and anchored per level, a probe counting
    the runs first, and the subtest's own FAIL, PASS or SKIP line judged."""

    def subtest(self, test: str, name: str, replace: str = CAUGHT) -> tuple[int, str]:
        return self.single(test, replace, "--subtest", name)

    def test_a_subtest_failing_against_the_plant_is_red_while_its_sibling_passes(self):
        code, out = self.subtest("TestTable", "F3")
        self.assertEqual(code, 0, out)
        self.assertIn("subtest: TestTable/F3", out)
        self.assertEqual(ran(out), ["ran: TestTable/F3"], out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)

    def test_a_subtest_passing_while_its_sibling_fails_is_green(self):
        code, out = self.subtest("TestTable", "F30")
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: green", out)

    def test_a_subtest_that_does_not_exist_is_invalid(self):
        code, out = self.subtest("TestTable", "NoSuch")
        self.assertEqual(code, 1, out)
        self.assertIn("probe: 0 subtests run as TestTable/NoSuch", out)
        self.assertEqual(out.splitlines()[-1], "outcome: invalid", out)

    def test_a_name_with_a_slash_spaces_or_metacharacters_runs_exactly_itself(self):
        cases = (
            ("E-SYN-001/not a participle error", "red", "TestTable/E-SYN-001/not_a_participle_error"),
            ("x+y (meta)", "green", "TestTable/x+y_(meta)"),
        )
        for name, word, full in cases:
            with self.subTest(name):
                code, out = self.subtest("TestTable", name)
                self.assertEqual(ran(out), [f"ran: {full}"], out)
                self.assertEqual(out.splitlines()[-1], f"outcome: {word}", out)

    def test_a_subtest_never_runs_a_sibling_its_name_prefixes(self):
        code, out = self.subtest("TestTable", "F3")
        self.assertEqual(ran(out), ["ran: TestTable/F3"], out)

    def test_two_subtests_rewritten_to_one_name_are_invalid(self):
        code, out = self.subtest("TestTable", "dup")
        self.assertEqual(code, 1, out)
        self.assertIn("probe: 2 subtests run as TestTable/dup", out)
        self.assertEqual(out.splitlines()[-1], "outcome: invalid", out)

    def test_a_parent_failing_before_t_run_is_invalid_never_red(self):
        code, out = self.subtest("TestSetup", "after setup")
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: invalid", out)

    def test_a_log_line_continued_as_a_fail_line_never_forges_a_red(self):
        """The verdict is go test -json's pass and fail actions for the subtest, never its output's text."""
        self.assertIn("        --- FAIL: TestForge/sub (0.00s)", self.go_v("TestForge"))  # the witness: the log line
        code, out = self.subtest("TestForge", "sub")
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: green", out)

    def test_a_depth_2_log_line_forging_its_own_fail_line_never_reads_red(self):
        """At depth 2 a t.Log continuation line is byte for byte a result line: eight spaces, then `--- FAIL:`."""
        self.assertIn("        --- FAIL: TestForge2/outer/inner (0.00s)", self.go_v("TestForge2"))  # the witness
        code, out = self.subtest("TestForge2", "outer/inner")
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: green", out)

    def test_a_depth_2_log_line_forging_its_own_pass_line_never_hides_a_red(self):
        code, out = self.subtest("TestForge3", "outer/inner")
        self.assertEqual(code, 0, out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)

    def test_a_nested_subtest_is_judged_at_its_own_depth(self):
        code, out = self.subtest("TestNest", "outer/inner")
        self.assertEqual(code, 0, out)
        self.assertEqual(ran(out), ["ran: TestNest/outer/inner"], out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)

    def test_go_spaces_in_a_subtest_name_are_rewritten_as_go_test_names_them(self):
        """U+00A0 and U+2003 (Go spaces, not ASCII): the names go test itself prints are the ones mutate.py runs."""
        done = subprocess.run(
            ["go", "test", "-count=1", "-v", "-run", "^TestSpaces$", "./m"],
            cwd=self.repo,
            env=self.env,
            capture_output=True,
            timeout=300,
        )
        names = re.findall(r"(?m)^=== RUN\s+(TestSpaces/\S+)$", done.stdout.decode("utf-8", errors="replace"))
        self.assertEqual(names, ["TestSpaces/nb_sp", "TestSpaces/em_sp"], done.stdout)  # go test's own rewriting
        for raw, go_name in zip(("nb\u00a0sp", "em\u2003sp"), names, strict=True):
            with self.subTest(go_name):
                code, out = self.subtest("TestSpaces", raw)
                self.assertEqual(code, 0, out)
                self.assertIn(f"subtest: {go_name}", out)
                self.assertEqual(ran(out), [f"ran: {go_name}"], out)
                self.assertEqual(out.splitlines()[-1], "outcome: red", out)

    def test_a_sibling_named_with_a_one_digit_suffix_is_not_counted_as_a_repeat(self):
        """go test writes a repeated name as #NN, two digits or more: a literal sibling `case#1` is another test."""
        code, out = self.subtest("TestTable", "case")
        self.assertEqual(code, 0, out)
        self.assertEqual(ran(out), ["ran: TestTable/case"], out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)

    def test_a_skipped_subtest_is_invalid(self):
        code, out = self.subtest("TestSkips", "skipped", "return b + a")
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: invalid", out)


if __name__ == "__main__":
    unittest.main()
