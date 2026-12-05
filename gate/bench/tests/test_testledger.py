"""testledger.py: the Go proof's lines it reads, the slices of a range, and the pinned lists.

Expected values are written from the design note's forms (the Go proof's printed lines, the slice formula, the
history set, the check helpers and the decision-link slug), never from a run of the code under test.
"""

import os
import subprocess
import sys
import tempfile
import unittest

from gate.bench import rename_map, testledger
from gate.bench.testledger import Computation, Deferral, UnitLine, Unreadable

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
# The Go proof's goldens; each line of a golden present is parsed (TG-b writes units.txt, TG-a deferred.txt).
GOLDENS = ("tools/astequal/testdata/lines/units.txt", "tools/astequal/testdata/lines/deferred.txt")

EXPR = "internal/expr/compare_test.go"
# One line of each form the Go proof prints for the ledger, with every optional part, drafted from its templates.
DRAFTED = {
    f"astequal: touched go:internal/expr.TestCompareNulls {EXPR}:88": UnitLine(
        "touched", "go:internal/expr.TestCompareNulls", f"{EXPR}:88"
    ),
    (
        "astequal: touched go:internal/runtime.TestBkEmit internal/runtime/breakit_test.go:95 reported in "
        "internal/runtime/helpers_test.go:40-52,internal/runtime/helpers_test.go:60-70"
    ): UnitLine(
        "touched",
        "go:internal/runtime.TestBkEmit",
        "internal/runtime/breakit_test.go:95",
        spans=("internal/runtime/helpers_test.go:40-52", "internal/runtime/helpers_test.go:60-70"),
    ),
    f"astequal: added go:internal/expr.TestCompareNullsOnBothSides {EXPR}:91": UnitLine(
        "added", "go:internal/expr.TestCompareNullsOnBothSides", f"{EXPR}:91"
    ),
    f"astequal: kept go:internal/expr.TestCompareNulls {EXPR}:96 as {EXPR}:101,{EXPR}:120": UnitLine(
        "kept", "go:internal/expr.TestCompareNulls", f"{EXPR}:96", kept_as=(f"{EXPR}:101", f"{EXPR}:120")
    ),
    f"astequal: kept go:internal/expr.TestCompareNulls {EXPR}:80 as {EXPR}:84 (before the first change)": UnitLine(
        "kept", "go:internal/expr.TestCompareNulls", f"{EXPR}:80", kept_as=(f"{EXPR}:84",), before_first_change=True
    ),
    (
        "astequal: kept go:internal/expr.TestX internal/expr/x_test.go:10 as internal/expr/x_test.go:12 reported in "
        "internal/expr/h_test.go:3-9 (before the first change) (whole test)"
    ): UnitLine(
        "kept",
        "go:internal/expr.TestX",
        "internal/expr/x_test.go:10",
        kept_as=("internal/expr/x_test.go:12",),
        spans=("internal/expr/h_test.go:3-9",),
        before_first_change=True,
        mark="whole test",
    ),
    "astequal: touched go:internal/expr.ExampleCompare internal/expr/example_test.go:30 (example output)": UnitLine(
        "touched", "go:internal/expr.ExampleCompare", "internal/expr/example_test.go:30", mark="example output"
    ),
    f"astequal: added go:internal/expr.TestNoPanic {EXPR}:140 (whole test)": UnitLine(
        "added", "go:internal/expr.TestNoPanic", f"{EXPR}:140", mark="whole test"
    ),
}
COMPUTATION = "astequal: computation go:internal/expr.TestCompareNulls: 3 statements that are not assertions differ"
DEFERRED = (
    "astequal: rows go:..TestSnapshot -> go:conformance/scenario.TestSnapshot: race-repeat count=20 tiers=[nightly] "
    "deferred: conformance/scenario has no --repeat row yet; the next commit registers one"
)


class ProofLines(unittest.TestCase):
    def test_proof_lines_golden_parse(self):
        got = testledger.parse_proof_lines("\n".join([*DRAFTED, COMPUTATION, DEFERRED]) + "\n")
        self.assertEqual(got.units, tuple(DRAFTED.values()))
        self.assertEqual(got.computations, (Computation("go:internal/expr.TestCompareNulls", 3),))
        self.assertEqual(got.deferrals, (Deferral("conformance/scenario", 20, ("nightly",)),))
        two_tiers = DEFERRED.replace("tiers=[nightly]", "tiers=[T4 nightly]")
        self.assertEqual(testledger.parse_proof_lines(two_tiers).deferrals[0].tiers, ("T4", "nightly"))
        for golden in GOLDENS:
            path = os.path.join(REPO, golden)
            if not os.path.exists(path):
                continue
            with open(path, encoding="utf-8") as f:
                lines = [line for line in f.read().splitlines() if line]
            for line in lines:
                with self.subTest(golden=golden, line=line):
                    got = testledger.parse_proof_lines(line)
                    self.assertEqual(len(got.units) + len(got.computations) + len(got.deferrals), 1, line)

    def assertRefused(self, line: str) -> None:
        with self.assertRaises(Unreadable) as caught:
            testledger.parse_proof_lines(f"astequal: other line\n{line}\n")
        self.assertEqual(str(caught.exception), f'proof line "{line}" does not parse')

    def test_deferred_line_that_does_not_parse_is_refused(self):
        self.assertRefused(DEFERRED.replace("count=20", "count=twenty"))
        self.assertRefused(DEFERRED.replace("tiers=[nightly]", "tiers=nightly"))

    def test_unparsable_touched_kept_and_computation_lines_are_refused(self):
        for line in (
            f"astequal: touched go:internal/expr.TestCompareNulls {EXPR}",  # no line number
            f"astequal: touched internal/expr.TestCompareNulls {EXPR}:88",  # no go: id
            f"astequal: added go:internal/expr.TestA {EXPR}:91 reported in {EXPR}:7",  # a span with no range
            f"astequal: kept go:internal/expr.TestCompareNulls {EXPR}:96",  # no as list
            f"astequal: kept go:internal/expr.TestCompareNulls {EXPR}:96 as go:internal/expr.TestB {EXPR}:101",
            f"astequal: kept go:internal/expr.TestA {EXPR}:80 as {EXPR}:84 (whole test) (before the first change)",
            "astequal: computation go:internal/expr.TestCompareNulls: some statements differ",
            "astequal: computation go:internal/expr.TestCompareNulls: 0 statements that are not assertions differ",
        ):
            with self.subTest(line=line):
                self.assertRefused(line)

    def test_subtest_literal_holding_kept_is_not_a_proof_line(self):
        text = "\n".join(
            (
                'astequal: literals internal/expr/compare_test.go:12: "kept" -> "kept as is"',
                f"  astequal: kept go:internal/expr.TestA {EXPR}:1",  # not at the line's start
                "astequal: rows go:internal/expr.TestA -> go:internal/eval.TestA: race tiers=[T4]",  # no deferral
                "astequal: keptx go:internal/expr.TestA",
            )
        )
        got = testledger.parse_proof_lines(text)
        self.assertEqual((got.units, got.computations, got.deferrals), ((), (), ()))


class Slices(unittest.TestCase):
    def test_slice_bounds_tile_the_range(self):
        # i = floor((k-1)*n/8), j = floor(k*n/8), worked by hand.
        want = {
            0: [(0, 0)] * 8,
            7: [(0, 0), (0, 1), (1, 2), (2, 3), (3, 4), (4, 5), (5, 6), (6, 7)],
            8: [(0, 1), (1, 2), (2, 3), (3, 4), (4, 5), (5, 6), (6, 7), (7, 8)],
            123: [(0, 15), (15, 30), (30, 46), (46, 61), (61, 76), (76, 92), (92, 107), (107, 123)],
        }
        for n, bounds in want.items():
            with self.subTest(n=n):
                self.assertEqual([testledger.slice_bounds(k, 8, n) for k in range(1, 9)], bounds)


class SliceMode(unittest.TestCase):
    def test_slice_mode_prints_the_kth_slice_of_the_first_parent_range(self):
        with tempfile.TemporaryDirectory() as tmp:
            env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")} | {
                "GIT_CONFIG_NOSYSTEM": "1",
                "GIT_CONFIG_GLOBAL": os.devnull,
                "GIT_AUTHOR_NAME": "t",
                "GIT_AUTHOR_EMAIL": "t@invalid",
                "GIT_COMMITTER_NAME": "t",
                "GIT_COMMITTER_EMAIL": "t@invalid",
            }

            def git(*argv: str) -> str:
                done = subprocess.run(["git", *argv], cwd=tmp, env=env, check=True, capture_output=True)
                return done.stdout.decode().strip()

            git("init", "-q")
            for n in range(4):
                git("commit", "-q", "--allow-empty", "-m", f"c{n}")
            base, head = git("rev-list", "--max-parents=0", "HEAD"), git("rev-parse", "HEAD")
            script = os.path.join(REPO, "gate", "bench", "testledger.py")
            got = []
            for k in (1, 2):
                done = subprocess.run(
                    [sys.executable, "-I", "-B", script, "--slice", f"{k}/2", base, head],
                    cwd=tmp,
                    env=env,
                    stdin=subprocess.DEVNULL,
                    capture_output=True,
                    timeout=60,
                )
                self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
                got.append(done.stdout.decode())
            self.assertEqual(got, ["0:1\n", "1:3\n"])  # three commits after base: floor(3/2) = 1


class Pinned(unittest.TestCase):
    def test_the_history_set_is_the_approved_list(self):
        approved = (
            ":(glob)docs/sprints/s[0-9]*.md",
            ":(glob)docs/sprints/s[0-9]*.json",
            ":(glob)docs/sprints/s[0-9]*/**",
            "docs/sprints/history.md",
            "docs/sprints/decisions.md",
            ":(glob)docs/reviews/**",
        )
        self.assertEqual(testledger.HISTORY, approved)
        self.assertEqual(rename_map.HISTORY, approved)
        fixtures = os.path.join(REPO, "tools", "astequal", "testdata", "renamemap")
        live = os.path.join(fixtures, "invalid", "checked-live-doc.json")
        with open(live, "rb") as f:
            data = f.read()
        with self.assertRaises(rename_map.MapError) as caught:
            rename_map.load_map(live, data)
        self.assertIn(
            "checked[0]: docs/development/testing.md is live; fix the leftover or keep it", str(caught.exception)
        )
        v1 = os.path.join(fixtures, "valid", "v1-checked-live-doc-still-loads.json")
        with open(v1, "rb") as f:
            rename_map.load_map(v1, f.read())  # schema 1: a live checked document still loads

    def test_check_helpers_are_the_pinned_list(self):
        self.assertEqual(
            testledger.CHECK_HELPERS,
            (("gate.wait.until", "gate.wait.WaitTimeout"), ("gate.wait.get", "gate.wait.WaitTimeout")),
        )

    def test_decision_slug_of_a_real_heading(self):
        heading = "Owner decisions, 2026-12-04 — S1.1c-13's G1 questions, the first batch"
        self.assertEqual(
            testledger.decision_slug(heading), "owner-decisions-2026-12-04--s11c-13s-g1-questions-the-first-batch"
        )


if __name__ == "__main__":
    unittest.main()
