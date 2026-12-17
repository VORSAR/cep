"""testledger.py: the Go proof's lines it reads, the slices of a range, and the pinned lists.

Expected values are written from the design note's forms (the Go proof's printed lines, the slice formula, the
history set, the check helpers and the decision-link slug), never from a run of the code under test.
"""

import copy
import json
import os
import subprocess
import sys
import tempfile
import unittest

from gate.bench import nets, rename_map, testledger
from gate.bench.testledger import Computation, Deferral, UnitLine, Unreadable

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
# The Go proof's goldens; each line of a golden present is parsed (TG-b writes units.txt, TG-a deferred.txt).
SIDECAR = os.path.join(REPO, "gate", "bench", "tests", "testdata", "testledger", "sidecar.json")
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


class RepoCase(unittest.TestCase):
    """A git repository of the test's own, and testledger.py run in it as the CLI runs."""

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = tmp.name
        self.env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")} | {
            "GIT_CONFIG_NOSYSTEM": "1",
            "GIT_CONFIG_GLOBAL": os.devnull,
            "GIT_AUTHOR_NAME": "t",
            "GIT_AUTHOR_EMAIL": "t@invalid",
            "GIT_COMMITTER_NAME": "t",
            "GIT_COMMITTER_EMAIL": "t@invalid",
        }
        self.git("init", "-q")

    def git(self, *argv: str) -> str:
        done = subprocess.run(["git", *argv], cwd=self.repo, env=self.env, check=True, capture_output=True)
        return done.stdout.decode().strip()

    def commit(self, files: dict[str, str | None], subject: str) -> str:
        """Write (or, for None, delete) each file and commit them all: the new commit's id."""
        for path, text in files.items():
            full = os.path.join(self.repo, path)
            if text is None:
                os.remove(full)
                continue
            os.makedirs(os.path.dirname(full), exist_ok=True)
            with open(full, "w", encoding="utf-8") as f:
                f.write(text)
        self.git("add", "-A")
        self.git("commit", "-q", "--allow-empty", "-m", subject)
        return self.git("rev-parse", "HEAD")

    def ledger(self, *argv: str) -> tuple[int, list[str]]:
        script = os.path.join(REPO, "gate", "bench", "testledger.py")
        done = subprocess.run(
            [sys.executable, "-I", "-B", script, *argv],
            cwd=self.repo,
            env=self.env,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            timeout=120,
        )
        return done.returncode, (done.stdout + done.stderr).decode("utf-8", errors="replace").splitlines()


GO_COMMENTS = """\
package x

// TestA covers G3-12 from the S1.1c-7 break-it.
func TestA(t *testing.T) {
	s := "// W2 is a string, not a comment"
	r := `/* D4 in a raw string */`
	_ = '/'
	/* a block comment
		naming fix-round 2 and S1.1c-13 */
	//nolint:x // PERMANENT reason="kept since 2026-11-20" ref=G3-1 sprint=S1.1c-5
	_, _ = s, r // lane T named, and W3
}
"""
PY_COMMENTS = """\
\"\"\"The tests of x, from the retro.\"\"\"

import unittest


class X(unittest.TestCase):
    def test_a(self):
        \"\"\"Checks the case from 2026-12-04.\"\"\"
        x = "G8-3 in a string"  # QA12 found this
        y = 1  # noqa: E501 G4-7
        z = 2  # fmt: skip D9
        return x, y, z
"""


class CommentIds(unittest.TestCase):
    def test_go_comments_are_read_by_the_scanners_rules(self):
        self.assertEqual(
            testledger.comment_history_ids("x/x_test.go", GO_COMMENTS),
            [
                (3, "finding id", "// TestA covers G3-12 from the S1.1c-7 break-it."),
                (3, "sprint id", "// TestA covers G3-12 from the S1.1c-7 break-it."),
                (3, "review step", "// TestA covers G3-12 from the S1.1c-7 break-it."),
                (9, "review step", "naming fix-round 2 and S1.1c-13 */"),
                (9, "sprint id", "naming fix-round 2 and S1.1c-13 */"),
                (11, "lane or wave", "_, _ = s, r // lane T named, and W3"),
                (11, "lane or wave", "_, _ = s, r // lane T named, and W3"),
            ],
        )

    def test_python_comments_and_docstrings_are_read(self):
        self.assertEqual(
            testledger.comment_history_ids("x/tests/test_x.py", PY_COMMENTS),
            [
                (1, "review step", '"""The tests of x, from the retro."""'),
                (8, "owner date", '"""Checks the case from 2026-12-04."""'),
                (9, "finding id", 'x = "G8-3 in a string"  # QA12 found this'),
            ],
        )

    def test_review_words_count_in_any_case(self):
        text = "package x\n\n// Break-it found it; the break-it again.\n// Fix-Round 2, then the Retro.\n"
        self.assertEqual(
            [(line, kind) for line, kind, _ in testledger.comment_history_ids("x/x_test.go", text)],
            [(3, "review step"), (3, "review step"), (4, "review step"), (4, "review step")],
        )

    def test_comment_ids_skip_the_suppression_grammar(self):
        line = '//nolint:x // PERMANENT reason="…" ref=G3-1 sprint=S1.1c-5'
        self.assertEqual(testledger.comment_history_ids("x/x_test.go", f"package x\n\n{line}\n"), [])
        self.assertEqual(
            testledger.comment_history_ids("x/x_test.go", "package x\n\n// ref=G3-1 outside a nolint comment\n"),
            [(3, "finding id", "// ref=G3-1 outside a nolint comment")],
        )

    def test_reviewed_hits_are_the_records_table(self):
        record = (
            "# The record\n\n## Reviewed history-id hits\n\n| File | Line text | Reason |\n|---|---|---|\n"
            "| x/x_test.go | // TestA covers G3-12 | a finding id the test checks \\| really |\n"
            "| x/tests/test_x.py | x = 1  # a \\| b | data |\n\n## Next\n\n| a | b | c |\n"
        )
        self.assertEqual(
            testledger.reviewed_hits(record),
            frozenset({("x/x_test.go", "// TestA covers G3-12"), ("x/tests/test_x.py", "x = 1  # a | b")}),
        )
        self.assertEqual(testledger.reviewed_hits("# The record\n"), frozenset())


class CommentIdsMode(RepoCase):
    def setUp(self) -> None:
        super().setUp()
        self.commit(
            {
                "x/x_test.go": GO_COMMENTS,
                "x/x.go": "package x\n\n// G3-99 in production code is not read\n",
                "x/testdata/y_test.go": "// G3-98 in data\n",
                "x/tests/test_x.py": PY_COMMENTS,
                "x/tests/support.py": "# G4-1 in a support module\n",
            },
            "c",
        )

    def test_comment_history_ids_are_listed_and_exit_0(self):
        code, out = self.ledger("--comment-ids", "HEAD")
        self.assertEqual(code, 0, out)
        self.assertEqual(out[-1], "testledger: 11 history ids in test comments, 0 reviewed before (report only)")
        self.assertEqual(
            out[:3],
            [
                "testledger: x/tests/support.py:1: finding id: # G4-1 in a support module",
                'testledger: x/tests/test_x.py:1: review step: """The tests of x, from the retro."""',
                'testledger: x/tests/test_x.py:8: owner date: """Checks the case from 2026-12-04."""',
            ],
        )
        self.assertFalse(any("G3-99" in line or "G3-98" in line for line in out), out)

    def test_comment_ids_since_the_record_print_only_new_hits(self):
        record = os.path.join(self.repo, "record.md")
        with open(record, "w", encoding="utf-8") as f:
            f.write(
                "## Reviewed history-id hits\n\n| File | Line text | Reason |\n|---|---|---|\n"
                "| x/x_test.go | // TestA covers G3-12 from the S1.1c-7 break-it. | the case's own name |\n"
                "| x/tests/support.py | # G4-1 in a support module | data |\n"
            )
        code, out = self.ledger("--comment-ids", "HEAD", "--since", record)
        self.assertEqual(code, 0, out)
        self.assertEqual(out[-1], "testledger: 7 history ids in test comments, 4 reviewed before (report only)")
        self.assertFalse(any("G4-1" in line or "G3-12" in line for line in out[:-1]), out)


class CommentOnlyPython(unittest.TestCase):
    BEFORE = 'import os\n\n\ndef f():\n    """Old words."""\n    # a comment\n    return os.sep\n'

    def test_docstring_only_python_commit_passes(self):
        after = self.BEFORE.replace("Old words.", "New words.").replace("# a comment", "# another comment")
        self.assertEqual(testledger.comment_only_py(self.BEFORE, after), "")

    def test_code_change_is_named_at_its_first_statement(self):
        after = self.BEFORE.replace("os.sep", "os.pathsep")
        self.assertEqual(testledger.comment_only_py(self.BEFORE, after), "not a comment-only change: f")

    def test_docstring_change_in_a_module_that_reads_docstrings_is_named(self):
        before = self.BEFORE + "\nDOC = f.__doc__\n"
        after = before.replace("Old words.", "New words.")
        self.assertEqual(testledger.comment_only_py(before, after), "not a comment-only change: f")

    def test_python_noqa_comment_changed_is_named(self):
        before = self.BEFORE.replace("# a comment", "# noqa: E501")
        after = self.BEFORE.replace("# a comment", "# noqa: E731")
        self.assertEqual(testledger.comment_only_py(before, after), "a directive comment changed")


# A fake Go proof: it logs its arguments, then for a file named in OUTCOMES prints that line and exits with that code.
FAKE_PROOF = """\
import sys
OUTCOMES = {outcomes!r}
with open({log!r}, "a", encoding="utf-8") as f:
    f.write(" ".join(sys.argv[1:]) + "\\n")
code, line = OUTCOMES.get(sys.argv[-1], (0, ""))
print(line)
sys.exit(code)
"""
GO_FILE = "package x\n\n// F returns one.\nfunc F() int { return 1 }\n"
HOOK = "#!/usr/bin/env python3\n# The hook.\nimport sys\n\nsys.exit(0)\n"
GO_MOD = "module example.com/x\n\n// The module.\ngo 1.27\n\nrequire example.com/y v1.0.0 // indirect\n"


class CommentCommits(RepoCase):
    def setUp(self) -> None:
        super().setUp()
        self.base = self.commit(
            {"x/x.go": GO_FILE, "x/y.go": GO_FILE, "hooks/pre-commit": HOOK, "go.mod": GO_MOD, "a.py": "x = 1\n"},
            "base",
        )
        tools = tempfile.TemporaryDirectory()
        self.addCleanup(tools.cleanup)
        self.tools = tools.name
        self.log = os.path.join(self.tools, "proof.log")

    def proof(self, outcomes: dict[str, tuple[int, str]] | None = None) -> str:
        path = os.path.join(self.tools, "astequal")
        with open(path, "w", encoding="utf-8") as f:
            f.write(f"#!{sys.executable} -IB\n" + FAKE_PROOF.format(outcomes=outcomes or {}, log=self.log))
        os.chmod(path, 0o755)
        return path

    def run_mode(self, proof: str) -> tuple[int, list[str]]:
        return self.ledger("--comment-commits", self.base, self.git("rev-parse", "HEAD"), "--astequal", proof)

    def logged(self) -> list[str]:
        with open(self.log, encoding="utf-8") as f:
            return f.read().splitlines()

    def test_comment_only_go_commit_runs_the_plain_mode_and_passes(self):
        sha = self.commit({"x/x.go": GO_FILE.replace("returns one", "gives one")}, "go comment")
        code, out = self.run_mode(self.proof())
        self.assertEqual(code, 0, out)
        self.assertEqual(self.logged(), [f"{self.base} {sha} x/x.go"])
        self.assertEqual(out, ["testledger: comment-commits: 1 proven, 0 skipped ()"])

    def test_comment_only_go_commit_whose_plain_mode_exits_1_is_named(self):
        sha = self.commit({"x/x.go": GO_FILE.replace("return 1", "return 2")}, "go code")
        code, out = self.run_mode(self.proof({"x/x.go": (1, "astequal: x/x.go: func F differs")}))
        self.assertEqual(code, 1, out)
        self.assertEqual(
            out,
            [
                f"testledger: commit {sha[:12]}: x/x.go: not a comment-only change: astequal: x/x.go: func F differs",
                "testledger: comment-commits: 1 proven, 0 skipped ()",
            ],
        )

    def test_comment_only_go_commit_whose_plain_mode_exits_2_is_named(self):
        sha = self.commit({"x/x.go": GO_FILE + "func G(\n"}, "go broken")
        code, out = self.run_mode(self.proof({"x/x.go": (2, "astequal: x/x.go: does not parse")}))
        self.assertEqual(code, 1, out)
        self.assertEqual(
            out[0],
            f"testledger: commit {sha[:12]}: x/x.go: not a comment-only change: astequal: x/x.go: does not parse",
        )

    def test_comment_commits_mode_proves_each_comment_commit_and_lists_the_others(self):
        self.commit({"x/x.go": GO_FILE.replace("returns one", "gives one")}, "go comment")
        self.commit({"README.md": "# x\n"}, "docs")
        self.commit({"a.py": "x = 1  # one\n"}, "py comment")
        self.commit({"x/z.go": GO_FILE}, "a new file")
        code, out = self.run_mode(self.proof())
        self.assertEqual(code, 0, out)
        self.assertEqual(out, ["testledger: comment-commits: 2 proven, 2 skipped (docs; a new file)"])

    def test_comment_commits_with_a_directive_changed_is_named(self):
        sha = self.commit({"a.py": "x = 1  # noqa: E501\n"}, "py directive")
        code, out = self.run_mode(self.proof())
        self.assertEqual(code, 1, out)
        self.assertEqual(out[0], f"testledger: commit {sha[:12]}: a.py: a directive comment changed")

    def test_comment_commits_prove_a_shebang_hook_as_python(self):
        self.commit({"hooks/pre-commit": HOOK.replace("The hook.", "The commit hook.")}, "hook comment")
        sha = self.commit({"hooks/pre-commit": HOOK.replace("exit(0)", "exit(1)")}, "hook code")
        code, out = self.run_mode(self.proof())
        self.assertEqual(code, 1, out)
        self.assertEqual(
            out,
            [
                f"testledger: commit {sha[:12]}: hooks/pre-commit: not a comment-only change: statement 2",
                "testledger: comment-commits: 2 proven, 0 skipped ()",
            ],
        )
        self.assertFalse(os.path.exists(self.log))  # the hook is never handed to the Go proof

    def test_comment_commits_range_counts_a_hook_only_commit_as_proven(self):
        self.commit({"hooks/pre-commit": HOOK.replace("The hook.", "The commit hook.")}, "hook comment")
        code, out = self.run_mode(self.proof())
        self.assertEqual(code, 0, out)
        self.assertEqual(out, ["testledger: comment-commits: 1 proven, 0 skipped ()"])

    def test_comment_commits_go_mod_comment_only_passes(self):
        self.commit({"go.mod": GO_MOD.replace("The module.", "The engine's module.")}, "go.mod comment")
        code, out = self.run_mode(self.proof())
        self.assertEqual(code, 0, out)
        self.assertEqual(out, ["testledger: comment-commits: 1 proven, 0 skipped ()"])

    def test_comment_commits_go_mod_indirect_marker_changed_is_named(self):
        sha = self.commit({"go.mod": GO_MOD.replace(" // indirect", "")}, "go.mod marker")
        code, out = self.run_mode(self.proof())
        self.assertEqual(code, 1, out)
        self.assertEqual(out[0], f"testledger: commit {sha[:12]}: go.mod: a directive comment changed")


class CollectMode(RepoCase):
    """--collect in a repository: the sidecar read at <head>, the slices from files, the range from git."""

    def setUp(self) -> None:
        super().setUp()
        self.base = self.commit({"a.txt": "a\n"}, "base")

    def range_of(self, build: str | None) -> tuple[str, list[str]]:
        sidecar = fixture()
        sidecar["proof_build"] = build
        self.commit({"docs/sprints/s1-1c-13-tests.json": json.dumps(sidecar)}, "the sidecar")
        head = self.commit({"b.txt": "b\n"}, "docs only")
        return head, self.git("rev-list", "--reverse", "--first-parent", f"{self.base}..{head}").split()

    def slice_file(self, name: str, head: str, shas: list[str], i: int, j: int, findings: dict | None = None) -> str:
        results = [
            {
                "index": k,
                "sha": shas[k],
                "kind": "docs",
                "proofs": [],
                "plants": [],
                "findings": (findings or {}).get(k, []),
            }
            for k in range(i, j)
        ]
        data = {
            "schema": 1,
            "base": self.base,
            "head": head,
            "commits": f"{i}:{j}",
            "n": len(shas),
            "proof_bin_revision": BUILD,
            "proof_bin_modified": False,
            "tools_revision": BUILD,
            "tools_clean": True,
            "results": results,
        }
        path = os.path.join(self.repo, name)
        with open(path, "w", encoding="utf-8") as f:
            json.dump(data, f)
        return path

    def test_collect_mode_with_proof_build_while_the_sidecar_has_none_exits_0(self):
        head, shas = self.range_of(None)
        one, two = self.slice_file("s1.json", head, shas, 0, 1), self.slice_file("s2.json", head, shas, 1, 2)
        code, out = self.ledger("--collect", self.base, head, one, two, "--proof-build", BUILD)
        self.assertEqual((code, out), (0, []))
        code, out = self.ledger("--collect", self.base, head, one, two)
        self.assertEqual((code, out), (1, ["testledger: collect: the sidecar has no proof_build"]))

    def test_collect_mode_with_proof_build_while_the_sidecar_has_one_exits_2(self):
        head, shas = self.range_of(BUILD)
        one = self.slice_file("s1.json", head, shas, 0, 2)
        self.assertEqual(self.ledger("--collect", self.base, head, one), (0, []))
        code, out = self.ledger("--collect", self.base, head, one, "--proof-build", BUILD)
        self.assertEqual(code, 2, out)
        self.assertEqual(
            out,
            [f"testledger: error: --proof-build is for a sidecar with no proof_build; the sidecar names {BUILD[:12]}"],
        )

    def test_collect_mode_judges_a_commit_key_by_its_subject(self):
        head, shas = self.range_of(BUILD)
        finding = f'commit {shas[1][:12]} "docs only": not a kind the ledger knows'
        one = self.slice_file("s1.json", head, shas, 0, 2, {1: [finding]})
        rows = os.path.join(self.repo, "rows.json")
        with open(rows, "w", encoding="utf-8") as f:
            json.dump({"schema": 1, "rows": {"commit:docs only": {"expect": "not a kind the ledger knows"}}}, f)
        self.assertEqual(self.ledger("--collect", self.base, head, one, "--rows", rows), (0, []))
        code, out = self.ledger("--collect", self.base, head, one)
        self.assertEqual((code, out), (1, [f"testledger: {finding}"]))

    def test_collect_mode_with_an_unreadable_slice_exits_2(self):
        head, _ = self.range_of(BUILD)
        bad = os.path.join(self.repo, "bad.json")
        with open(bad, "w", encoding="utf-8") as f:
            f.write("{")
        code, out = self.ledger("--collect", self.base, head, bad)
        self.assertEqual(code, 2, out)
        self.assertTrue(out[0].startswith(f"testledger: error: slice {bad}: not JSON"), out)


def fixture() -> dict:
    """The fixture sidecar, a complete one: every row kind, a split, a removal, a done row and each disposition form."""
    with open(SIDECAR, encoding="utf-8") as f:
        return json.load(f)


def text_of(sidecar: dict) -> str:
    return json.dumps(sidecar, ensure_ascii=False)


class Sidecar(unittest.TestCase):
    def assertRefused(self, sidecar: dict | str, message: str) -> None:
        with self.assertRaises(Unreadable) as caught:
            testledger.parse_sidecar(sidecar if isinstance(sidecar, str) else text_of(sidecar))
        self.assertEqual(str(caught.exception), f"sidecar: {message}")

    def test_the_fixture_sidecar_parses(self):
        got = testledger.parse_sidecar(text_of(fixture()))
        self.assertIsNone(got.proof_build)
        self.assertEqual(got.topics, (("lifecycle", "the app lifecycle tests of the root package"),))
        self.assertEqual(len(got.rows), 16)

    def test_sidecar_row_of_an_unknown_kind_is_refused(self):
        s = fixture()
        s["rows"][2]["kind"] = "tests"
        self.assertRefused(s, 'row 2: kind "tests" unknown')

    def test_sidecar_row_missing_a_field_of_its_kind_is_refused(self):
        s = fixture()
        del s["rows"][5]["where"]
        self.assertRefused(s, 'row 5: missing "where"')
        s = fixture()
        s["rows"][6]["level"] = "unit"
        self.assertRefused(s, 'row 6: unknown key "level"')

    def test_sidecar_key_listed_twice_is_refused(self):
        s = fixture()
        s["rows"].append(copy.deepcopy(s["rows"][6]))
        self.assertRefused(s, "row 16: helper:helpers_test.go:fcOld listed twice")

    def test_sidecar_proof_build_not_a_commit_id_is_refused(self):
        for value in ("abc123", "A" * 40, 7):
            with self.subTest(value=value):
                s = fixture()
                s["proof_build"] = value
                self.assertRefused(s, "proof_build must be null or a 40-hex commit id")
        s = fixture()
        s["proof_build"] = "0123456789abcdef0123456789abcdef01234567"
        self.assertEqual(testledger.parse_sidecar(text_of(s)).proof_build, s["proof_build"])

    def test_sidecar_duplicate_json_key_is_refused(self):
        text = text_of(fixture()).replace('"schema": 1', '"schema": 1, "schema": 1', 1)
        self.assertRefused(text, 'not JSON: duplicate key "schema"')

    def test_sidecar_value_of_the_wrong_type_or_set_is_refused(self):
        s = fixture()
        s["rows"][6]["callers"] = "3"
        self.assertRefused(s, "row 6: callers must be an integer")
        s = fixture()
        s["rows"][0]["proof"] = "K3"
        self.assertRefused(s, 'row 0: proof "K3" is not one of none, K4, K4p, K5, merge, split')
        s = fixture()
        s["rows"][2]["level"] = "fixture"  # a file's level, not a test's
        self.assertRefused(s, 'row 2: level "fixture" is not one of unit, semantics, scenario, proof-driver')

    def test_sidecar_test_id_not_canonical_is_refused(self):
        s = fixture()
        s["rows"][4]["old_id"] = "go:internal/expr.TestOld"  # a directory, not the import path
        self.assertRefused(s, "row 4: go:internal/expr.TestOld is not a test id")
        s = fixture()
        s["rows"][2]["new_id"] = "py:gate.bench.tests.test_x.X.check_a"
        self.assertRefused(s, "row 2: py:gate.bench.tests.test_x.X.check_a is not a test id")

    def test_test_row_with_both_ids_null_is_refused(self):
        s = fixture()
        s["rows"][4]["old_id"] = None
        self.assertRefused(s, "row 4: a test row names an old or a new id")

    def test_done_row_with_a_pr_is_refused(self):
        s = fixture()
        s["rows"][7]["pr"] = 2
        self.assertRefused(s, "row 7: a done row has no pr or wave")

    def test_done_in_not_a_pull_request_number_is_refused(self):
        s = fixture()
        s["rows"][7]["done_in"] = "83"
        self.assertRefused(s, "row 7: done_in must be a pull request #<n>")

    def test_split_successor_row_key_is_old_then_new(self):
        got = testledger.parse_sidecar(text_of(fixture()))
        self.assertEqual(
            got.keys[2:5],
            (
                "test:go:github.com/vorsar/cep/internal/expr.TestCompareNulls>go:github.com/vorsar/cep/internal/expr.TestCompareNullsLeft",
                "test:go:github.com/vorsar/cep/internal/expr.TestCompareNulls>go:github.com/vorsar/cep/internal/expr.TestCompareNullsRight",
                "test:go:github.com/vorsar/cep/internal/expr.TestOld",
            ),
        )
        self.assertEqual(got.keys[0], "file:lifecycle_test.go")
        self.assertEqual(
            got.keys[5:9],
            (
                "subtest:go:github.com/vorsar/cep/internal/expr.TestTable/G3-12 case",
                "helper:helpers_test.go:fcOld",
                "comment:internal/expr/compare_test.go:5",
                "comment:internal/expr/compare_test.go:9",
            ),
        )
        self.assertIsNone(got.keys[9])  # a disposition row has no key

    def test_file_row_with_every_test_removed_has_no_new_path(self):
        got = testledger.parse_sidecar(text_of(fixture()))
        self.assertIsNone(got.rows[1]["new_path"])
        self.assertEqual(got.rows[1]["proof"], "none")


class FindingIds(unittest.TestCase):
    def findings(self, s: dict) -> list[str]:
        return testledger.check_ids(testledger.parse_sidecar(text_of(s)))

    def disposition(self, s: dict, finding: str) -> dict:
        return next(r for r in s["rows"] if r["kind"] == "disposition" and r["id"] == finding)

    def test_the_fixture_sidecar_has_no_finding(self):
        self.assertEqual(self.findings(fixture()), [])

    def test_missing_id_is_named(self):
        s = fixture()
        s["rows"].remove(self.disposition(s, "G3-12"))
        self.assertEqual(self.findings(s), ["id G3-12 missing"])

    def test_doubled_id_is_named(self):
        s = fixture()
        s["rows"].append(copy.deepcopy(self.disposition(s, "G8-3")))
        self.assertEqual(self.findings(s), ["id G8-3 doubled"])

    def test_fixed_by_a_row_that_does_not_list_it_is_named(self):
        s = fixture()
        self.disposition(s, "G3-12")["disposition"] = "fixed by helper:helpers_test.go:fcOld"
        self.assertEqual(
            self.findings(s), ["id G3-12: fixed by helper:helpers_test.go:fcOld, which does not list it in ids"]
        )
        self.disposition(s, "G3-12")["disposition"] = "fixed by file:nowhere_test.go"
        self.assertEqual(self.findings(s), ["id G3-12: fixed by file:nowhere_test.go, which is no row"])

    def test_rejected_without_a_reason_is_named(self):
        s = fixture()
        self.disposition(s, "G8-3")["disposition"] = "rejected: "
        self.assertEqual(self.findings(s), ["id G8-3: rejected without a reason"])

    def test_forwarded_without_a_sprint_and_a_reason_is_named(self):
        s = fixture()
        self.disposition(s, "G4-9")["disposition"] = "forwarded: S4.1"
        self.assertEqual(self.findings(s), ["id G4-9: forwarded without a sprint and a reason"])

    def test_disposition_of_another_form_is_named(self):
        s = fixture()
        self.disposition(s, "G8-3")["disposition"] = "won't fix"
        self.assertEqual(
            self.findings(s), ['id G8-3: disposition "won\'t fix" is not fixed by, rejected:, forwarded: or gone:']
        )

    def test_comment_row_with_an_id_but_no_disposition_is_named(self):
        s = fixture()
        s["rows"].remove(self.disposition(s, "G7-1"))
        self.assertEqual(self.findings(s), ["id G7-1 missing"])

    def test_comment_row_with_no_ids_needs_no_disposition(self):
        s = fixture()
        self.assertEqual(s["rows"][8]["ids"], [])  # the witness: the row is there, with no id
        self.assertEqual(self.findings(s), [])


BASE, HEAD = "b" * 40, "c" * 40
BUILD = "d" * 40
SHAS = tuple(f"{k:040x}" for k in range(1, 7))  # a range of six commits


def slice_of(i: int, j: int, **changes: object) -> dict:
    """A slice result proving commits i … j-1 of SHAS at BUILD, each with no finding, as --prove writes it."""
    results = [
        {"index": k, "sha": SHAS[k], "kind": "docs", "proofs": [], "plants": [], "findings": []} for k in range(i, j)
    ]
    out = {
        "schema": 1,
        "base": BASE,
        "head": HEAD,
        "commits": f"{i}:{j}",
        "n": len(SHAS),
        "proof_bin_revision": BUILD,
        "proof_bin_modified": False,
        "tools_revision": BUILD,
        "tools_clean": True,
        "results": results,
    }
    out.update(changes)
    return out


class Collect(unittest.TestCase):
    def findings(
        self, *slices: dict, build: str | None = BUILD, rows: dict | None = None, row_commits: dict | None = None
    ) -> list[str]:
        parsed = [testledger.parse_slice(f"ledger-{k}.json", json.dumps(s)) for k, s in enumerate(slices, 1)]
        dry = None if rows is None else testledger.parse_rows(json.dumps(rows))
        return testledger.collect_findings(parsed, BASE, HEAD, SHAS, build, dry, row_commits or {})

    def test_collect_of_a_complete_tiling_passes(self):
        self.assertEqual(self.findings(slice_of(0, 3), slice_of(3, 6)), [])

    def test_collect_with_a_gap_between_slices_is_named(self):
        self.assertEqual(self.findings(slice_of(0, 2), slice_of(4, 6)), ["collect: commits 2:4 are in no slice"])

    def test_collect_with_overlapping_slices_is_named(self):
        self.assertEqual(self.findings(slice_of(0, 4), slice_of(3, 6)), ["collect: commit 3 is in two slices"])

    def test_collect_for_another_head_is_named(self):
        got = self.findings(slice_of(0, 3), slice_of(3, 6, head="e" * 40))
        self.assertEqual(got, [f"collect: ledger-2.json is for head {'e' * 40}, not {HEAD}"])
        got = self.findings(slice_of(0, 3, base="e" * 40), slice_of(3, 6))
        self.assertEqual(got, [f"collect: ledger-1.json is for base {'e' * 40}, not {BASE}"])

    def test_collect_with_another_count_or_commit_is_named(self):
        self.assertEqual(
            self.findings(slice_of(0, 3, n=7), slice_of(3, 6)), ["collect: ledger-1.json: n 7, not the range's 6"]
        )
        moved = slice_of(3, 6)
        moved["results"][1]["sha"] = "f" * 40
        self.assertEqual(
            self.findings(slice_of(0, 3), moved),
            [f"collect: ledger-2.json: commit 4 is {'f' * 12}, not {SHAS[4][:12]}"],
        )

    def test_collect_with_another_proof_build_is_named(self):
        got = self.findings(slice_of(0, 3, proof_bin_revision="e" * 40), slice_of(3, 6, tools_revision="a" * 40))
        self.assertEqual(
            got,
            [
                f"collect: ledger-1.json proved with {'e' * 12}, not the pinned build {BUILD[:12]}",
                f"collect: ledger-2.json proved with {'a' * 12}, not the pinned build {BUILD[:12]}",
            ],
        )

    def test_collect_with_a_modified_build_is_named(self):
        got = self.findings(slice_of(0, 3, proof_bin_modified=True), slice_of(3, 6, tools_clean=False))
        self.assertEqual(
            got,
            [
                "collect: ledger-1.json: the proof build was modified",
                "collect: ledger-2.json: the proof tools' tree was not clean",
            ],
        )

    def test_collect_before_the_proof_build_is_recorded_is_named(self):
        self.assertEqual(
            self.findings(slice_of(0, 3), slice_of(3, 6), build=None), ["collect: the sidecar has no proof_build"]
        )

    def test_collect_reports_a_range_finding_once(self):
        one, two = slice_of(0, 3), slice_of(3, 6)
        line = "gate/nets.json:12: TestA still selects go:internal/x.TestA after the re-anchor 0123456789ab"
        one["results"][0]["findings"] = [line]
        two["results"][2]["findings"] = [line, "commit 000000000006: another"]
        self.assertEqual(self.findings(one, two), [line, "commit 000000000006: another"])

    def test_unreadable_slice_is_refused(self):
        for text, message in (
            ("{", "not JSON"),
            (json.dumps({**slice_of(0, 3), "extra": 1}), "the top level is not a slice result"),
            (json.dumps(slice_of(0, 3, commits="3-0")), "commits is not <i>:<j>"),
        ):
            with self.subTest(message=message):
                with self.assertRaises(Unreadable) as caught:
                    testledger.parse_slice("ledger-1.json", text)
                self.assertTrue(str(caught.exception).startswith(f"slice ledger-1.json: {message}"), caught.exception)

    def test_collect_with_proof_build_while_the_sidecar_has_none_passes(self):
        self.assertEqual(testledger.pinned_build(None, BUILD), BUILD)
        self.assertEqual(self.findings(slice_of(0, 6), build=testledger.pinned_build(None, BUILD)), [])

    def test_collect_with_proof_build_while_the_sidecar_has_one_is_refused(self):
        with self.assertRaises(Unreadable) as caught:
            testledger.pinned_build("e" * 40, BUILD)
        self.assertEqual(
            str(caught.exception),
            f"--proof-build is for a sidecar with no proof_build; the sidecar names {'e' * 12}",
        )


class DryRows(unittest.TestCase):
    NEGATIVE = "commit 000000000003: not a kind the ledger knows"

    def judged(self, rows: dict, findings_at: dict, row_commits: dict) -> list[str]:
        one, two = slice_of(0, 3), slice_of(3, 6)
        for k, lines in findings_at.items():
            (one if k < 3 else two)["results"][k % 3]["findings"] = lines
        parsed = [testledger.parse_slice(f"ledger-{n}.json", json.dumps(s)) for n, s in enumerate((one, two), 1)]
        return testledger.collect_findings(
            parsed, BASE, HEAD, SHAS, BUILD, testledger.parse_rows(json.dumps({"schema": 1, "rows": rows})), row_commits
        )

    def test_dry_negative_row_with_its_expected_finding_passes(self):
        rows = {"test:go:internal/x.TestA": {"expect": "not a kind the ledger knows"}}
        self.assertEqual(self.judged(rows, {2: [self.NEGATIVE]}, {"test:go:internal/x.TestA": [2]}), [])

    def test_collect_with_rows_judges_negative_rows_from_slice_results(self):
        rows = {
            "test:go:internal/x.TestA": {"expect": "not a kind the ledger knows"},
            "commit:docs": {"expect": "pass"},
        }
        got = self.judged(rows, {2: [self.NEGATIVE]}, {"test:go:internal/x.TestA": [2], "commit:docs": [4]})
        self.assertEqual(got, [])

    def test_dry_negative_row_without_its_finding_is_named(self):
        rows = {"test:go:internal/x.TestA": {"expect": "not a kind the ledger knows"}}
        got = self.judged(rows, {}, {"test:go:internal/x.TestA": [2]})
        self.assertEqual(got, ['dry: test:go:internal/x.TestA: expected "not a kind the ledger knows", got []'])

    def test_collect_with_rows_negative_finding_on_another_commit_is_named(self):
        rows = {"test:go:internal/x.TestA": {"expect": "not a kind the ledger knows"}}
        got = self.judged(rows, {4: [self.NEGATIVE]}, {"test:go:internal/x.TestA": [2]})
        self.assertEqual(
            got,
            ['dry: test:go:internal/x.TestA: expected "not a kind the ledger knows", got []', self.NEGATIVE],
        )

    def test_dry_negative_row_with_a_second_finding_on_its_commit_is_named(self):
        rows = {"test:go:internal/x.TestA": {"expect": "not a kind the ledger knows"}}
        other = "commit 000000000003: adds 2 maps"
        both = [self.NEGATIVE, other]
        got = self.judged(rows, {2: both}, {"test:go:internal/x.TestA": [2]})
        self.assertEqual(
            got,
            [f'dry: test:go:internal/x.TestA: expected "not a kind the ledger knows", got {json.dumps(both)}'],
        )

    def test_dry_pass_key_with_a_finding_is_named(self):
        got = self.judged({"commit:docs": {"expect": "pass"}}, {4: ["commit 000000000005: x"]}, {"commit:docs": [4]})
        self.assertEqual(got, ['dry: commit:docs: expected "pass", got ["commit 000000000005: x"]'])

    def test_dry_key_naming_no_commit_is_named(self):
        got = self.judged({"commit:nothing": {"expect": "pass"}}, {}, {"commit:nothing": []})
        self.assertEqual(got, [f"dry: commit:nothing: names 0 commits of {BASE}..{HEAD}"])

    def test_dry_key_naming_two_commits_is_named(self):
        got = self.judged({"commit:docs": {"expect": "pass"}}, {}, {"commit:docs": [1, 4]})
        self.assertEqual(got, [f"dry: commit:docs: names 2 commits of {BASE}..{HEAD}"])


TREE = (
    "internal/runtime/runtime.go",
    "internal/runtime/doc.go",
    "internal/runtime/runtime_test.go",
    "internal/runtime/runtime_send_test.go",
    "internal/runtime/lifecycle_test.go",
    "internal/runtime/lifecycle_helpers_test.go",
    "internal/runtime/helpers_test.go",
    "internal/runtime/helpers_internal_test.go",
    "internal/runtime/example_test.go",
    "internal/runtime/main_test.go",
    "internal/runtime/testdata/breakit_test.go",
    "gate/bench/mutate.py",
    "gate/bench/tests/support.py",
    "gate/bench/tests/support_fixtures.py",
    "gate/bench/tests/test_mutate_runs.py",
    "gate/bench/tests/test_support.py",
    "gate/bench/tests/test_support_fixtures.py",
    "gate/runner/rows/pytests.py",
    "gate/runner/tests/test_rows_pytests_misplaced.py",
    "gate/proofs/drivers/test_racestress_root_planted.py",
    "gate/proofs/drivers/test_determinism_macos_planted.py",
)
TOPICS = ("lifecycle", "fixtures")
ROWS = ("race-stress-root", "determinism-macos", "unit")


class Names(unittest.TestCase):
    def faults(self, *extra: str) -> list[str]:
        return testledger.name_faults([*TREE, *extra], TOPICS, ROWS)

    def test_the_fixture_tree_is_named(self):
        self.assertEqual(self.faults(), [])

    def test_go_file_named_for_no_file_or_topic_is_named(self):
        self.assertEqual(
            self.faults("internal/runtime/breakit_test.go"),
            ["name internal/runtime/breakit_test.go: breakit names no file of its directory and no listed topic"],
        )

    def test_file_named_for_its_production_file_passes(self):
        self.assertEqual(self.faults("internal/runtime/doc_test.go", "internal/runtime/runtime_close_test.go"), [])

    def test_file_named_for_a_listed_topic_passes(self):
        self.assertEqual(self.faults("internal/runtime/lifecycle_stop_order_test.go"), [])

    def test_go_file_named_for_its_own_directory_passes(self):
        package = ("internal/pattern/nfa.go", "internal/pattern/state.go")
        for path in ("internal/pattern/pattern_test.go", "internal/pattern/pattern_sequence_test.go"):
            with self.subTest(path=path):
                self.assertEqual(self.faults(*package, path), [])
        for path, stem in (
            ("internal/pattern/patterns_test.go", "patterns"),
            ("internal/runtime/pattern_test.go", "pattern"),  # another directory's name
            ("internal/pattern/deep/pattern_test.go", "pattern"),  # the parent directory's name
            ("pattern_test.go", "pattern"),  # the root has no name of its own
            ("_pattern_test.go", "_pattern"),  # nor an empty one that a leading underscore would spell
        ):
            with self.subTest(path=path):
                self.assertEqual(
                    self.faults(*package, path),
                    [f"name {path}: {stem} names no file of its directory and no listed topic"],
                )

    def test_python_file_named_for_the_directory_of_the_code_it_tests_passes(self):
        package = ("gate/x/rules.py", "docs/checks/grammar.py")
        for path in (
            "gate/x/tests/test_x.py",
            "gate/x/tests/test_x_any_free_words.py",
            "gate/x/tests/support_x.py",
            "docs/checks/test_checks.py",  # no tests directory: the test's own directory holds the code
        ):
            with self.subTest(path=path):
                self.assertEqual(self.faults(*package, path), [])
        for path, stem, pkg in (
            ("gate/x/tests/test_tests.py", "tests", "gate/x"),  # the directory of the tests, not of the code
            ("gate/bench/tests/test_x.py", "x", "gate/bench"),  # another directory's name
        ):
            with self.subTest(path=path):
                self.assertEqual(
                    self.faults(*package, path), [f"name {path}: {stem} names no module of {pkg} and no listed topic"]
                )
        path = "gate/proofs/drivers/test_drivers.py"  # a driver is named for the row it proves, never its directory
        self.assertEqual(self.faults(path), [f"name {path}: drivers names no registry row and no listed topic"])

    def test_helpers_test_go_passes(self):
        self.assertIn("internal/runtime/helpers_test.go", TREE)  # the witness: judged in the tree above
        self.assertEqual(self.faults(), [])

    def test_helpers_internal_test_go_passes(self):
        self.assertIn("internal/runtime/helpers_internal_test.go", TREE)
        self.assertEqual(self.faults("internal/expr/helpers_internal_test.go"), [])

    def test_example_test_go_passes(self):
        self.assertEqual(self.faults("internal/expr/example_test.go"), [])

    def test_python_file_named_for_a_module_and_free_words_passes(self):
        self.assertEqual(self.faults("gate/bench/tests/test_mutate_any_free_words.py"), [])

    def test_python_file_named_for_a_sub_package_module_passes(self):
        self.assertIn("gate/runner/tests/test_rows_pytests_misplaced.py", TREE)
        self.assertEqual(self.faults("gate/runner/tests/test_rows.py"), [])

    def test_sub_package_form_naming_no_module_is_named(self):
        self.assertEqual(
            self.faults(path := "gate/runner/tests/test_rows_nosuch.py"),
            [f"name {path}: rows_nosuch names no module of gate/runner and no listed topic"],
        )

    def test_support_tests_named_for_their_support_module_pass(self):
        self.assertEqual(self.faults(), [])
        self.assertEqual(self.faults("gate/bench/tests/test_support_other_words.py"), [])  # the loose reading
        self.assertEqual(
            self.faults("gate/runner/tests/test_support.py"),  # no support.py beside it
            ["name gate/runner/tests/test_support.py: support names no module of gate/runner and no listed topic"],
        )

    def test_driver_named_for_its_registry_row_passes(self):
        self.assertEqual(self.faults("gate/proofs/drivers/test_unit_split.py"), [])

    def test_driver_named_for_no_registry_row_is_named(self):
        self.assertEqual(
            self.faults(path := "gate/proofs/drivers/test_shim_forged_pass.py"),
            [f"name {path}: shim_forged_pass names no registry row and no listed topic"],
        )

    def test_support_module_named_for_a_module_or_a_sub_package_passes(self):
        self.assertIn("gate/bench/mutate.py", TREE)
        for path in (
            "gate/bench/tests/support_mutate.py",
            "gate/bench/tests/support_mutate_any_free_words.py",
            "gate/runner/tests/support_rows.py",
            "gate/runner/tests/support_rows_pytests.py",
        ):
            with self.subTest(path=path):
                self.assertEqual(self.faults(path), [])

    def test_a_name_leaving_out_the_sub_package_of_its_module_is_named(self):
        self.assertIn("gate/runner/rows/pytests.py", TREE)
        for path in ("gate/runner/tests/support_pytests.py", "gate/runner/tests/test_pytests.py"):
            with self.subTest(path=path):
                self.assertEqual(
                    self.faults(path), [f"name {path}: pytests names no module of gate/runner and no listed topic"]
                )

    def test_support_module_named_for_no_module_or_topic_is_named(self):
        for path, stem, pkg in (
            ("gate/bench/tests/support_nosuch.py", "nosuch", "gate/bench"),
            ("gate/runner/tests/support_mutate.py", "mutate", "gate/runner"),  # a module of another package
            ("gate/runner/tests/support_rows_nosuch.py", "rows_nosuch", "gate/runner"),
        ):
            with self.subTest(path=path):
                self.assertEqual(
                    self.faults(path), [f"name {path}: {stem} names no module of {pkg} and no listed topic"]
                )

    def test_a_topic_no_test_file_is_named_for_is_named(self):
        tree = (*TREE, "internal/runtime/testdata/unused_test.go", "gate/bench/unused.py")
        self.assertEqual(testledger.idle_topics(tree, TOPICS), [])
        self.assertEqual(
            testledger.idle_topics(tree, (*TOPICS, "unused")), ["topic unused: no tracked test file is named for it"]
        )

    def test_the_topics_file_parses(self):
        with open(os.path.join(REPO, testledger.TOPICS), encoding="utf-8") as f:
            topics = testledger.parse_topics(f.read())
        self.assertIn("lifecycle", topics)
        with self.assertRaises(Unreadable):
            testledger.parse_topics('{"schema": 1, "topics": [{"word": "x"}]}')


class TreeNames(unittest.TestCase):
    """The naming rule over the repository's own tracked files, with gate/testtopics.json and the registry's rows."""

    def setUp(self) -> None:
        self.tracked = sorted(nets.tracked_files(REPO))
        with open(os.path.join(REPO, testledger.TOPICS), encoding="utf-8") as f:
            self.topics = testledger.parse_topics(f.read())
        with open(os.path.join(REPO, "gate", "registry.json"), encoding="utf-8") as f:
            self.rows = [row["id"] for row in json.load(f)["rows"]]

    def test_every_test_file_is_named_for_a_module_or_a_listed_topic(self):
        go, python = "internal/runtime/nothing_here_test.go", "gate/runner/tests/support_nothing_here.py"
        self.assertEqual(
            testledger.name_faults([*self.tracked, go, python], self.topics, self.rows),
            [
                f"name {python}: nothing_here names no module of gate/runner and no listed topic",
                f"name {go}: nothing_here names no file of its directory and no listed topic",
            ],
            "only the two planted names may be at fault: name a test file for the module it tests, or for a topic "
            f"listed in {testledger.TOPICS}",
        )

    def test_every_topic_names_a_tracked_test_file(self):
        self.assertEqual(
            testledger.idle_topics(self.tracked, [*self.topics, "nothing_here"]),
            ["topic nothing_here: no tracked test file is named for it"],
            f"only the planted topic may be idle: take a topic out of {testledger.TOPICS} with its last test file",
        )


def registry(*rows: tuple[str, int, list[str], str]) -> str:
    """A registry holding a race.py --repeat row per (id, count, tiers, package)."""
    script = ["python3.15", "-I", "-B", "-X", "utf8", "gate/runner/rows/race.py"]
    return json.dumps(
        {
            "schema": 1,
            "rows": [
                {"id": i, "tiers": tiers, "command": [*script, f"--repeat={n}", "--timeout=5m", pkg]}
                for i, n, tiers, pkg in rows
            ],
        }
    )


ROOT_ROW = ("race-stress-root", 20, ["nightly"], ".")
SCENARIO = Deferral("conformance/scenario", 20, ("nightly",))
MOVE, NEXT = "a" * 40, "e" * 40


class Deferrals(unittest.TestCase):
    def findings(self, deferred: tuple[Deferral, ...], after: str | None) -> list[str]:
        following = None if after is None else (NEXT, "the scenario row", registry(ROOT_ROW), after)
        return testledger.deferral_findings(MOVE, "move snapshot", deferred, following, span="b..c")

    def test_deferred_first_move_followed_by_its_registration_passes(self):
        after = registry(ROOT_ROW, ("race-stress-scenario", 20, ["nightly"], "./conformance/scenario"))
        self.assertEqual(self.findings((SCENARIO,), after), [])

    def missed(self, deferral: Deferral) -> str:
        return (
            f'commit {MOVE[:12]} "move snapshot": defers race-repeat for {deferral.to}, and the next commit '
            f'{NEXT[:12]} "the scenario row" does not register a --repeat row of count at least {deferral.count} and '
            f"tiers [{' '.join(deferral.tiers)}] over exactly ./{deferral.to}"
        )

    def test_deferred_first_move_followed_by_another_commit_is_named(self):
        self.assertEqual(self.findings((SCENARIO,), registry(ROOT_ROW)), [self.missed(SCENARIO)])

    def test_deferred_first_move_registering_a_weaker_row_is_named(self):
        for row in (
            ("race-stress-scenario", 10, ["nightly"], "./conformance/scenario"),  # a lower count
            ("race-stress-scenario", 20, ["T4"], "./conformance/scenario"),  # other tiers
            ("race-stress-scenario", 20, ["nightly"], "./conformance"),  # another package
            ("race-stress-root", 20, ["nightly"], "./conformance/scenario"),  # a changed row, not an added one
        ):
            with self.subTest(row=row):
                rows = [ROOT_ROW, row] if row[0] != ROOT_ROW[0] else [row]
                self.assertEqual(self.findings((SCENARIO,), registry(*rows)), [self.missed(SCENARIO)])

    def test_deferred_first_move_as_the_last_commit_is_named(self):
        self.assertEqual(
            self.findings((SCENARIO,), None),
            [
                f'commit {MOVE[:12]} "move snapshot": defers race-repeat for conformance/scenario, and no commit '
                "follows it in b..c"
            ],
        )

    def test_two_deferrals_in_one_commit_need_both_rows(self):
        other = Deferral("conformance", 20, ("nightly",))
        after = registry(ROOT_ROW, ("race-stress-scenario", 20, ["nightly"], "./conformance/scenario"))
        self.assertEqual(self.findings((SCENARIO, other), after), [self.missed(other)])

    def test_a_commit_with_no_deferral_has_no_finding(self):
        self.assertEqual(self.findings((), None), [])


class Tree(unittest.TestCase):
    def sidecar(self) -> testledger.Sidecar:
        return testledger.parse_sidecar(text_of(fixture()))

    def tracked(self, *extra: str) -> list[str]:
        return ["conformance/scenario/lifecycle_test.go", "conformance/scenario/scenario.go", *extra]

    def test_the_fixture_tree_passes(self):
        self.assertEqual(
            testledger.check_tree(self.sidecar(), self.tracked(), (), (), ROWS, TOPICS, "W2", head=HEAD), []
        )

    def test_test_file_without_a_row_is_named(self):
        got = testledger.check_tree(
            self.sidecar(), self.tracked("x/x.go", "x/x_test.go"), (), (), ROWS, TOPICS, "W2", head=HEAD
        )
        self.assertEqual(got, ["tree x/x_test.go: no file row"])

    def test_file_row_not_in_the_tree_is_named(self):
        got = testledger.check_tree(
            self.sidecar(), ["conformance/scenario/scenario.go"], (), (), ROWS, TOPICS, "W2", head=HEAD
        )
        self.assertEqual(got, ["row file:lifecycle_test.go: conformance/scenario/lifecycle_test.go is not in the tree"])

    def test_a_later_waves_file_is_judged_at_its_old_path(self):
        tracked = ["lifecycle_test.go", "lifecycle.go", "internal/expr/old_test.go", "internal/expr/old.go"]
        got = testledger.check_tree(self.sidecar(), tracked, (), (), ROWS, TOPICS, "W1", head=HEAD)
        self.assertEqual(got, [])

    def test_a_file_named_for_nothing_is_named_in_the_tree_check(self):
        tracked = self.tracked("x/x.go", "x/breakit_test.go")
        sidecar = fixture()
        sidecar["rows"].append({**sidecar["rows"][1], "old_path": "x/breakit_test.go", "new_path": "x/breakit_test.go"})
        got = testledger.check_tree(
            testledger.parse_sidecar(text_of(sidecar)), tracked, (), (), ROWS, TOPICS, "W2", head=HEAD
        )
        self.assertEqual(got, ["name x/breakit_test.go: breakit names no file of its directory and no listed topic"])

    EXPR_ID = "go:github.com/vorsar/cep/internal/expr."
    BASE_IDS = (EXPR_ID + "TestCompareNulls", EXPR_ID + "TestOld", EXPR_ID + "TestKeep")
    HEAD_IDS = (EXPR_ID + "TestCompareNullsLeft", EXPR_ID + "TestCompareNullsRight", EXPR_ID + "TestKeep")

    def ids(self, head_ids: tuple[str, ...], through: str = "W2") -> list[str]:
        files = (
            self.tracked()
            if through == "W2"
            else ["lifecycle_test.go", "internal/expr/old_test.go", "internal/expr/old.go"]
        )
        return testledger.check_tree(self.sidecar(), files, head_ids, self.BASE_IDS, ROWS, TOPICS, through, head=HEAD)

    def test_head_ids_mapped_from_the_base_through_the_rows_pass(self):
        self.assertEqual(self.ids(self.HEAD_IDS), [])

    def test_head_id_not_the_tables_new_id_is_named(self):
        extra = self.EXPR_ID + "TestNew"
        self.assertEqual(self.ids((*self.HEAD_IDS, extra)), [f"tree {extra}: not the table's new id"])
        removed = self.EXPR_ID + "TestOld"
        self.assertEqual(self.ids((*self.HEAD_IDS, removed)), [f"tree {removed}: not the table's new id"])

    def test_row_new_id_absent_at_head_is_named(self):
        right = self.EXPR_ID + "TestCompareNullsRight"
        self.assertEqual(
            self.ids(tuple(i for i in self.HEAD_IDS if i != right)),
            [f"row test:{self.EXPR_ID}TestCompareNulls>{right}: {right} is not a test at {HEAD}"],
        )

    def test_base_id_gone_with_no_row_is_named(self):
        keep = self.EXPR_ID + "TestKeep"
        self.assertEqual(
            self.ids(tuple(i for i in self.HEAD_IDS if i != keep)),
            [f"tree {keep}: not a test at {HEAD}, and no row removes it"],
        )

    def test_a_later_waves_test_rows_are_not_applied(self):
        self.assertEqual(self.ids(self.BASE_IDS, through="W1"), [])

    def test_sidecar_topics_not_the_topics_file_are_named(self):
        topics = json.dumps({"schema": 1, "topics": [{"word": "lifecycle", "why": "another reason"}]})
        self.assertEqual(
            testledger.check_topics(self.sidecar(), topics, "c" * 40),
            [f"sidecar topics: not gate/testtopics.json's at {'c' * 40}"],
        )
        same = json.dumps({"schema": 1, "topics": fixture()["topics"]})
        self.assertEqual(testledger.check_topics(self.sidecar(), same, "c" * 40), [])


SMALL = {
    "schema": 1,
    "proof_build": None,
    "topics": [{"word": "lifecycle", "why": "the app lifecycle tests"}],
    "rows": [
        {
            "kind": "file",
            "old_path": "a_test.go",
            "new_path": "b/a_test.go",
            "level": "unit",
            "proof": "K4",
            "ids": ["G3-1", "G3-2"],
            "why": "a | b\nc",
            "lane": "G1",
            "wave": "W2",
            "pr": 2,
            "commit_group": "g",
        },
        {
            "kind": "comment",
            "where": "x_test.go:3",
            "ids": [],
            "fix": "delete",
            "why": "old",
            "lane": "G4",
            "wave": None,
            "pr": None,
            "done_in": "#83",
        },
        {"kind": "disposition", "id": "G3-1", "disposition": "fixed by file:a_test.go"},
        {"kind": "disposition", "id": "G3-2", "disposition": "rejected: kept"},
    ],
}
# The view of SMALL, written by hand from the layout: the counts, then one table per row kind in the schema's order.
SMALL_VIEW = """\
# The S1.1c-13 test table

Rendered from `docs/sprints/s1-1c-13-tests.json` by `gate/bench/testledger.py --render`; edit the sidecar and re-render.

- proof_build: null
- topics: 1
- rows: 4
- file rows: 1
- test rows: 0
- subtest rows: 0
- helper rows: 0
- comment rows: 1
- disposition rows: 2

## file rows

| old_path | new_path | level | proof | ids | why | lane | wave | pr | commit_group | done_in |
|---|---|---|---|---|---|---|---|---|---|---|
| a_test.go | b/a_test.go | unit | K4 | G3-1, G3-2 | a \\| b c | G1 | W2 | 2 | g |  |

## test rows

TEST_COLUMNS
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|

## subtest rows

| old | new | where | ids | lane | wave | pr | done_in |
|---|---|---|---|---|---|---|---|

## helper rows

| old | new | old_file | new_file | proof | callers | ids | lane | wave | pr | done_in |
|---|---|---|---|---|---|---|---|---|---|---|

## comment rows

| where | ids | fix | why | lane | wave | pr | done_in |
|---|---|---|---|---|---|---|---|
| x_test.go:3 |  | delete | old | G4 | null | null | #83 |

## disposition rows

| id | disposition |
|---|---|
| G3-1 | fixed by file:a_test.go |
| G3-2 | rejected: kept |
"""


TEST_COLUMNS = (
    "| old_id | new_id | old_file | new_file | level | proof | ids | asserts | coupled | rows_before | rows_after "
    "| lane | wave | pr | commit_group | done_in |"
)
SMALL_VIEW = SMALL_VIEW.replace("TEST_COLUMNS", TEST_COLUMNS)


class View(unittest.TestCase):
    def test_render_writes_the_layout(self):
        self.assertEqual(testledger.render(testledger.parse_sidecar(json.dumps(SMALL))), SMALL_VIEW)

    def test_rendered_view_passes(self):
        sidecar = testledger.parse_sidecar(text_of(fixture()))
        self.assertEqual(testledger.check_view(sidecar, testledger.render(sidecar)), [])

    def test_view_not_rendered_from_the_sidecar_is_named(self):
        sidecar = testledger.parse_sidecar(json.dumps(SMALL))
        edited = SMALL_VIEW.replace("| G3-2 | rejected: kept |", "| G3-2 | rejected: kept, by hand |")
        self.assertEqual(
            testledger.check_view(sidecar, edited), ["table: not what --render writes from the sidecar; re-render it"]
        )


class RenderMode(RepoCase):
    def test_render_mode_writes_the_view_file(self):
        sidecar = os.path.join(self.repo, "s.json")
        with open(sidecar, "w", encoding="utf-8") as f:
            json.dump(SMALL, f)
        out = os.path.join(self.repo, "view.md")
        self.assertEqual(self.ledger("--render", sidecar, out), (0, []))
        with open(out, encoding="utf-8") as f:
            self.assertEqual(f.read(), SMALL_VIEW)


GO_EXPR = "go:github.com/vorsar/cep/internal/expr."
PROOF = {"covered": "unchanged"}
PLANTS = {"plants": ["docs/sprints/s1-1c-13-plants/G4-7.json"]}
SPLIT_MAP = {
    "schema": 2,
    "commit": "test(expr): TestCompareNulls splits by side",
    "changed": [
        {
            "id": GO_EXPR + "TestCompareNulls",
            "finding": "G4-7",
            "into": [GO_EXPR + "TestCompareNullsLeft", GO_EXPR + "TestCompareNullsRight"],
            "proof": PLANTS,
        },
        {"id": GO_EXPR + "TestCompareNullsLeft", "finding": "G4-7", "proof": PLANTS},
        {"id": GO_EXPR + "TestCompareNullsRight", "finding": "G4-7", "proof": PLANTS},
    ],
}
REMOVAL_MAP = {
    "schema": 2,
    "commit": "test(expr): TestOld is removed",
    "removed": [{"id": GO_EXPR + "TestOld", "what": "test", "proof": PROOF}],
}
LITERAL_MAP = {
    "schema": 2,
    "commit": "test(expr): the table's case drops its history id",
    "literals": [
        {
            "file": "internal/expr/table_test.go",
            "line": 40,
            "from": '"G3-12 case"',
            "to": '"null case"',
            "test": [GO_EXPR + "TestTable"],
        }
    ],
}
RENAME_MAP = {
    "schema": 2,
    "commit": "test(expr): TestKeep -> TestKept",
    "go": [{"pkg": "github.com/vorsar/cep/internal/expr", "object": "TestKeep", "to": "TestKept"}],
}
MAP_DIR = "docs/sprints/s1-1c-13-renames/"
# The fixture sidecar's K5 file row and K3 helper row, each with its map.
LIFECYCLE_MOVE_MAP = {
    "schema": 2,
    "commit": "test(scenario): the lifecycle tests move to the scenario package",
    "moves": [
        {"from": ".", "to": "conformance/scenario", "decls": ["cep_test.fcLifecycle"], "qualifiers": {}, "copies": []}
    ],
}
HELPER_RENAME_MAP = {
    "schema": 2,
    "commit": "test: fcOld -> fcNew",
    "go": [{"pkg": "github.com/vorsar/cep", "object": "fcOld", "to": "fcNew"}],
}
BEFORE_IDS = tuple(GO_EXPR + n for n in ("TestCompareNulls", "TestOld", "TestTable", "TestKeep"))


def load(name: str, data: dict) -> rename_map.RenameMap:
    return rename_map.load_map(MAP_DIR + name, json.dumps(data).encode())


class Maps(unittest.TestCase):
    def findings(self, maps: dict[str, dict], sidecar: dict | None = None, subjects: dict | None = None) -> list[str]:
        loaded = {MAP_DIR + name: load(name, data) for name, data in maps.items()}
        added = {MAP_DIR + name: ("f" * 40, (subjects or {}).get(name, data["commit"])) for name, data in maps.items()}
        parsed = testledger.parse_sidecar(text_of(sidecar or fixture()))
        return testledger.check_maps(parsed, loaded, added, {}, "W2", BEFORE_IDS)

    def all_maps(self) -> dict[str, dict]:
        return {
            "G4-1.json": SPLIT_MAP,
            "G4-2.json": REMOVAL_MAP,
            "G3-1.json": LITERAL_MAP,
            "G1-1.json": LIFECYCLE_MOVE_MAP,
            "G1-2.json": HELPER_RENAME_MAP,
        }

    def test_maps_matching_the_sidecar_pass(self):
        self.assertEqual(self.findings(self.all_maps()), [])

    def test_sidecar_rename_without_a_map_is_named(self):
        s = fixture()
        s["rows"].append(
            {
                **s["rows"][4],
                "old_id": GO_EXPR + "TestKeep",
                "new_id": GO_EXPR + "TestKept",
                "new_file": "internal/expr/old_test.go",
                "proof": "K3",
            }
        )
        self.assertEqual(
            self.findings(self.all_maps(), s), [f"sidecar {GO_EXPR}TestKeep: → {GO_EXPR}TestKept has no map"]
        )

    def test_map_rename_not_in_the_sidecar_is_named(self):
        self.assertEqual(
            self.findings({**self.all_maps(), "G4-3.json": RENAME_MAP}),
            [f"map {MAP_DIR}G4-3.json: {GO_EXPR}TestKeep → {GO_EXPR}TestKept is not in the sidecar"],
        )

    def test_subtest_row_without_its_literal_is_named(self):
        maps = self.all_maps()
        del maps["G3-1.json"]
        self.assertEqual(self.findings(maps), [f"sidecar subtest {GO_EXPR}TestTable/G3-12 case: no literals entry"])

    def test_map_literal_no_row_lists_is_named(self):
        s = fixture()
        del s["rows"][5]
        self.assertEqual(
            self.findings(self.all_maps(), s),
            [f"map {MAP_DIR}G3-1.json: literals internal/expr/table_test.go:40 renames a subtest no row lists"],
        )

    def test_removed_row_without_its_entry_is_named(self):
        maps = self.all_maps()
        del maps["G4-2.json"]
        self.assertEqual(self.findings(maps), [f"sidecar {GO_EXPR}TestOld: removed has no removed entry"])

    def test_changed_row_without_its_entry_is_named(self):
        maps = self.all_maps()
        del maps["G4-1.json"]
        self.assertEqual(self.findings(maps), [f"sidecar {GO_EXPR}TestCompareNulls: changed has no changed entry"])

    def test_split_successors_not_the_maps_into_are_named(self):
        other = GO_EXPR + "TestCompareNullsOther"
        split = json.loads(json.dumps(SPLIT_MAP))
        split["changed"][0]["into"] = [GO_EXPR + "TestCompareNullsLeft", other]
        split["changed"][2]["id"] = other
        maps = {**self.all_maps(), "G4-1.json": split}
        left, right = GO_EXPR + "TestCompareNullsLeft", GO_EXPR + "TestCompareNullsRight"
        self.assertEqual(
            self.findings(maps),
            [
                f"sidecar {GO_EXPR}TestCompareNulls: successors {{{left}, {right}}} are not the map's into "
                f"{{{left}, {other}}}",
                f"sidecar {right}: changed has no changed entry",
                f"map {MAP_DIR}G4-1.json: changed {other} is not in the sidecar",
            ],
        )

    def rows_with(self, *rows: dict) -> dict:
        s = fixture()
        s["rows"] += list(rows)
        return s

    FILE_ROW = {
        "kind": "file",
        "old_path": "internal/expr/a_test.go",
        "new_path": "internal/expr/compare_a_test.go",
        "level": "unit",
        "proof": "K4",
        "ids": [],
        "why": "named for its file",
        "lane": "G4",
        "wave": "W2",
        "pr": 2,
        "commit_group": "expr",
    }
    FILES_MAP = {
        "schema": 2,
        "commit": "test(expr): a_test.go is compare_a_test.go",
        "files": [{"from": "internal/expr/a_test.go", "to": "internal/expr/compare_a_test.go"}],
    }
    MERGE_ROW = {
        "kind": "helper",
        "old": "strValue",
        "new": "strV",
        "old_file": "internal/plan/plan_test.go",
        "new_file": "internal/plan/plan_test.go",
        "proof": "merge",
        "callers": 2,
        "ids": [],
        "lane": "G5",
        "wave": "W2",
        "pr": 2,
    }
    MERGE_MAP = {
        "schema": 2,
        "commit": "test(plan): strValue merges into strV",
        "merges": [{"keep": "internal/plan/plan_test.strV", "drop": ["internal/plan/plan_test.strValue"]}],
    }
    COPY_ROW = {
        "kind": "helper",
        "old": "wrapper",
        "new": "wrapper",
        "old_file": "gate/runner/tests/test_rows_go.py",
        "new_file": "gate/runner/tests/support_rows.py",
        "proof": "copy",
        "callers": 4,
        "ids": [],
        "lane": "TP",
        "wave": "W2",
        "pr": 2,
    }
    COPY_MAP = {
        "schema": 2,
        "commit": "test(runner): the row helpers copied to support_rows",
        "moves": [
            {
                "from": "gate.runner.tests.test_rows_go",
                "to": "gate.runner.tests.support_rows",
                "decls": [],
                "copies": [
                    {"from": "gate.runner.tests.test_rows_go:wrapper", "to": "gate.runner.tests.support_rows:wrapper"}
                ],
            }
        ],
    }

    def test_file_and_helper_rows_with_their_maps_pass(self):
        s = self.rows_with(self.FILE_ROW, self.MERGE_ROW, self.COPY_ROW)
        maps = {**self.all_maps(), "G4-5.json": self.FILES_MAP, "G5-1.json": self.MERGE_MAP, "TP-1.json": self.COPY_MAP}
        self.assertEqual(self.findings(maps, s), [])

    def test_sidecar_file_move_without_its_map_is_named(self):
        got = self.findings(self.all_maps(), self.rows_with(self.FILE_ROW))
        self.assertEqual(got, ["sidecar file internal/expr/a_test.go: → internal/expr/compare_a_test.go has no map"])

    def test_map_files_entry_not_in_the_sidecar_is_named(self):
        got = self.findings({**self.all_maps(), "G4-5.json": self.FILES_MAP})
        self.assertEqual(
            got,
            [
                f"map {MAP_DIR}G4-5.json: files internal/expr/a_test.go → internal/expr/compare_a_test.go is not in "
                "the sidecar"
            ],
        )

    def test_helper_merge_without_its_entry_is_named(self):
        got = self.findings(self.all_maps(), self.rows_with(self.MERGE_ROW))
        self.assertEqual(got, ["sidecar helper internal/plan/plan_test.go:strValue: merge → strV has no map"])

    def test_map_merge_not_in_the_sidecar_is_named(self):
        got = self.findings({**self.all_maps(), "G5-1.json": self.MERGE_MAP})
        self.assertEqual(
            got,
            [
                f"map {MAP_DIR}G5-1.json: merges internal/plan/plan_test.strValue → internal/plan/plan_test.strV "
                "is not in the sidecar"
            ],
        )

    def test_copy_helper_without_its_entry_is_named(self):
        got = self.findings(self.all_maps(), self.rows_with(self.COPY_ROW))
        self.assertEqual(got, ["sidecar helper gate/runner/tests/test_rows_go.py:wrapper: copy → wrapper has no map"])

    def test_repoint_helper_without_its_entry_is_named(self):
        row = {**self.COPY_ROW, "proof": "repoint"}
        got = self.findings(self.all_maps(), self.rows_with(row))
        self.assertEqual(
            got, ["sidecar helper gate/runner/tests/test_rows_go.py:wrapper: repoint → wrapper has no map"]
        )
        repoint = {
            "schema": 2,
            "commit": "test(runner): the row tests read wrapper from support_rows",
            "moves": [
                {
                    "from": "gate.runner.tests.test_rows_go",
                    "to": "gate.runner.tests.support_rows",
                    "decls": ["wrapper"],
                    "copies": [],
                }
            ],
        }
        self.assertEqual(self.findings({**self.all_maps(), "TP-2.json": repoint}, self.rows_with(row)), [])

    def test_map_commit_not_its_commits_subject_is_named(self):
        got = self.findings(self.all_maps(), subjects={"G4-2.json": "test(expr): another subject"})
        self.assertEqual(
            got, [f'map {MAP_DIR}G4-2.json: commit "test(expr): TestOld is removed" is not the subject of {"f" * 12}']
        )


UNITS_MODULE = """\
import unittest

from gate import wait
from gate.zz.tests import support


def check(case, value):
    case.assertTrue(value)


class T(support.Base):
    def quiet(self):
        return 1

    def asserting(self):
        self.assertEqual(self.quiet(), 1)

    def test_a(self):
        x = self.quiet()
        if x:
            self.assertEqual(x, 1)
        self.asserting()
        self.based()
        check(self, x)
        wait.until("x is set", lambda: x, cap_s=1)
        with self.assertRaises(ValueError):
            int("x")
            self.assertEqual(x, 2)
        for k in range(2):
            with self.subTest(k=k):
                self.assertGreater(k, -1)

    def test_nothing(self):
        self.quiet()
"""
SUPPORT = {
    "gate/zz/tests/support.py": "import unittest\n\n\nclass Base(unittest.TestCase):\n"
    "    def based(self):\n        self.fail('no')\n"
}


def unit_lines(module: str, qualname: str) -> list[tuple[int, str]]:
    return [(u.line, u.mark) for u in testledger.assertion_units(module, qualname, SUPPORT)]


class PythonUnits(unittest.TestCase):
    def test_python_assertion_calls_and_their_units(self):
        # line 21: the guarded assertEqual; 22: a self method that asserts; 23: a base method in a support module that
        # asserts; 24: a call passing self; 25: a check helper; 26: the assertRaises with, its body included; 31: under
        # a for and a subTest
        self.assertEqual(
            unit_lines(UNITS_MODULE, "T.test_a"), [(21, ""), (22, ""), (23, ""), (24, ""), (25, ""), (26, ""), (31, "")]
        )

    def test_python_helper_that_never_asserts_is_no_unit(self):
        self.assertNotIn(19, [line for line, _ in unit_lines(UNITS_MODULE, "T.test_a")])  # x = self.quiet()

    def test_python_statements_under_assert_raises_belong_to_the_unit(self):
        units = testledger.assertion_units(UNITS_MODULE, "T.test_a", SUPPORT)
        raising = next(u for u in units if u.line == 26)
        self.assertIn("assertRaises", raising.text)
        self.assertIn("Constant(value=2)", raising.text)  # the body's assertEqual(x, 2) is the unit's text
        self.assertNotIn(28, [u.line for u in units])

    def test_python_test_with_no_assertion_is_its_own_unit(self):
        self.assertEqual(unit_lines(UNITS_MODULE, "T.test_nothing"), [(33, "whole test")])

    def test_python_assertion_units_include_the_guard(self):
        before = testledger.assertion_units(UNITS_MODULE, "T.test_a", SUPPORT)
        after = testledger.assertion_units(
            UNITS_MODULE.replace("        if x:\n", "        if not x:\n"), "T.test_a", SUPPORT
        )
        split = testledger.classify_units(before, after)
        self.assertEqual([u.line for u in split.touched], [21])
        self.assertEqual([u.line for u in split.added], [21])

    def test_assert_raises_body_changed_is_touched(self):
        before = testledger.assertion_units(UNITS_MODULE, "T.test_a", SUPPORT)
        after = testledger.assertion_units(UNITS_MODULE.replace('int("x")', 'int("y")'), "T.test_a", SUPPORT)
        self.assertEqual([u.line for u in testledger.classify_units(before, after).touched], [26])

    def test_assert_raises_body_unchanged_is_kept(self):
        before = testledger.assertion_units(UNITS_MODULE, "T.test_a", SUPPORT)
        after = testledger.assertion_units(
            UNITS_MODULE.replace("        x = self.quiet()\n", "        x = 1\n"), "T.test_a", SUPPORT
        )
        split = testledger.classify_units(before, after)
        self.assertEqual((split.touched, split.added), ((), ()))
        self.assertIn((26, (26,)), [(b.line, tuple(a.line for a in afters)) for b, afters in split.kept])

    def test_more_before_units_of_one_text_leave_the_last_touched(self):
        one = "class T:\n    def test_a(self):\n        self.fail('x')\n        self.fail('x')\n"
        after = "class T:\n    def test_a(self):\n        self.fail('x')\n"
        split = testledger.classify_units(
            testledger.assertion_units(one, "T.test_a", {}), testledger.assertion_units(after, "T.test_a", {})
        )
        self.assertEqual([u.line for u in split.touched], [4])
        self.assertEqual([(b.line, [a.line for a in afters]) for b, afters in split.kept], [(3, [3])])


SEQ_PATH = "gate/x/tests/test_seq.py"
SEQ_MODULE = """\
import unittest

CASES = [(1, 2), (3, 4)]


def run(case, n):
    return n + 1


class T(unittest.TestCase):
    def build(self):
        return run(self, 1)

    def test_a(self):
        got = run(self, 2)
        for a, b in CASES:
            if a:
                got += b
            else:
                got -= b
        with self.assertRaises(ValueError):
            int("x")
        self.assertEqual(got, 10, "the sum")
        self.assertEqual(len(CASES), 2)
        self.assertRaises(ValueError, int, "x")
        self.build()
"""


def sequence(module: str = SEQ_MODULE) -> tuple[tuple[str, str], ...]:
    return testledger.statement_sequence(module, "T.test_a", {}, path=SEQ_PATH)


class Sequence(unittest.TestCase):
    def changed(self, old: str, new: str) -> bool:
        self.assertEqual(SEQ_MODULE.count(old), 1, old)  # the witness: the edit applies once
        return sequence() != sequence(SEQ_MODULE.replace(old, new))

    def test_the_paths_of_the_sequence(self):
        paths = [path for path, _ in sequence()]
        self.assertEqual(
            paths,
            [
                "test",
                "test",
                "test/for#1:body",
                "test/for#1:body/if#1:then",
                "test/for#1:body/if#1:else",
                "test",
                "test/with#1:body",
                "test",
                "test",
                "test",
                "helper:gate.x.tests.test_seq:T.build",  # its def line (name, arguments, decorators)
                "helper:gate.x.tests.test_seq:T.build",
                "helper:gate.x.tests.test_seq:run",
                "helper:gate.x.tests.test_seq:run",
                "pkg:gate.x.tests.test_seq:CASES",
            ],
        )

    def test_python_reworded_assert_message_keeps_the_sequence(self):
        self.assertFalse(self.changed('"the sum"', '"the total"'))

    def test_python_changed_call_inside_an_assert_changes_the_sequence(self):
        self.assertTrue(self.changed("len(CASES), 2)", "len(CASES), 3)"))

    def test_python_changed_assert_raises_body_changes_the_sequence(self):
        self.assertTrue(self.changed('int("x")\n        self.assertEqual', 'int("y")\n        self.assertEqual'))

    def test_python_callable_form_assert_raises_stays_in_the_sequence(self):
        self.assertTrue(self.changed('int, "x")', 'int, "y")'))

    def test_python_changed_argument_of_a_self_passing_helper_changes_the_sequence(self):
        self.assertTrue(self.changed("run(self, 2)", "run(self, 3)"))

    def test_python_guard_header_changed_around_a_statement_changes_the_sequence(self):
        self.assertTrue(self.changed("            if a:\n", "            if a and b:\n"))

    def test_python_statement_moved_into_a_branch_changes_the_sequence(self):
        self.assertTrue(
            self.changed(
                "                got += b\n            else:\n",
                "                pass\n            else:\n                got += b\n",
            )
        )

    def test_python_else_clause_changed_changes_the_sequence(self):
        self.assertTrue(self.changed("got -= b", "got -= a"))

    def test_python_break_before_a_kept_unit_changes_the_sequence(self):
        self.assertTrue(self.changed("                got += b\n", "                got += b\n                break\n"))

    def test_python_swapped_statements_change_the_sequence(self):
        self.assertTrue(
            self.changed(
                '        self.assertRaises(ValueError, int, "x")\n        self.build()\n',
                '        self.build()\n        self.assertRaises(ValueError, int, "x")\n',
            )
        )

    def test_python_dropped_row_of_a_module_table_changes_the_sequence(self):
        self.assertTrue(self.changed("CASES = [(1, 2), (3, 4)]", "CASES = [(1, 2)]"))

    def test_python_changed_helper_body_changes_the_sequence(self):
        self.assertTrue(self.changed("return n + 1", "return n + 2"))


PLANT_FILE = "docs/sprints/s1-1c-13-plants/G5-7.json"
GO_PLANT = {
    "id": "G5-7#0",
    "assertion": "internal/expr/compare_test.go:88",
    "file": "internal/expr/compare.go",
    "find": "a < b",
    "replace": "a <= b",
    "before": {"pkg": "internal/expr", "test": "TestCompareNulls"},
    "after": {"pkg": "internal/expr", "test": "TestCompareNullsOnBothSides"},
    "timeout": "120s",
}
ADDED_PLANT = {
    "id": "G2-3#1",
    "assertion": "internal/runtime/breakit_test.go:95",
    "added": True,
    "file": "internal/runtime/breakit_test.go",
    "find": "x",
    "replace": "y",
    "parent_find": "z",
    "after": {"pkg": "internal/runtime", "test": "TestBkEmitOnUnknownStreamCrashesProcess"},
}
PY_PLANT = {
    "id": "G8-1#0",
    "assertion": "subtest:py:gate.bench.tests.test_x.X.test_a/[case a]",
    "patch": "--- a/gate/bench/x.py\n+++ b/gate/bench/x.py\n",
    "before": {"py": "gate.bench.tests.test_x.X.test_a", "subtest": "[case a]"},
    "after": {"py": "gate.bench.tests.test_x.X.test_b"},
}


class Plants(unittest.TestCase):
    def parse(self, *plants: dict) -> list:
        return testledger.parse_plants(PLANT_FILE, json.dumps({"schema": 1, "plants": list(plants)}))

    def assertRefused(self, message: str, *plants: dict, text: str | None = None) -> None:
        with self.assertRaises(Unreadable) as caught:
            if text is None:
                self.parse(*plants)
            else:
                testledger.parse_plants(PLANT_FILE, text)
        self.assertEqual(str(caught.exception), f"plant file {PLANT_FILE}: {message}")

    def test_the_three_forms_parse(self):
        go, added, py = self.parse(GO_PLANT, ADDED_PLANT, PY_PLANT)
        self.assertEqual(
            (go.id, go.before.test, go.after.pkg, go.timeout), ("G5-7#0", "TestCompareNulls", "internal/expr", "120s")
        )
        self.assertEqual((added.added, added.before, added.timeout, added.parent_find), (True, None, "120s", "z"))
        self.assertEqual(
            (py.before.py, py.before.subtest, py.patch[:5]), ("gate.bench.tests.test_x.X.test_a", "[case a]", "--- a")
        )

    def test_plant_file_unknown_key_is_refused(self):
        self.assertRefused('plant 0: unknown key "note"', {**GO_PLANT, "note": "x"})

    def test_plant_missing_a_key_is_refused(self):
        self.assertRefused('plant 1: missing "after"', GO_PLANT, {k: v for k, v in PY_PLANT.items() if k != "after"})

    def test_added_plant_with_a_before_target_is_refused(self):
        self.assertRefused(
            "plant 0: an added plant has no before target", {**ADDED_PLANT, "before": GO_PLANT["before"]}
        )

    def test_plant_without_before_and_not_added_is_refused(self):
        self.assertRefused(
            "plant 0: before is missing; only an added plant has none",
            {k: v for k, v in GO_PLANT.items() if k != "before"},
        )

    def test_plant_mutation_of_two_forms_or_none_is_refused(self):
        self.assertRefused("plant 0: the mutation is file, find and replace, or patch", {**GO_PLANT, "patch": "x"})
        self.assertRefused(
            "plant 0: the mutation is file, find and replace, or patch",
            {k: v for k, v in GO_PLANT.items() if k != "find"},
        )

    def test_parent_find_on_a_plant_not_added_is_refused(self):
        self.assertRefused("plant 0: parent_find is for an added plant with a find", {**GO_PLANT, "parent_find": "z"})

    def test_plant_id_listed_twice_is_refused(self):
        self.assertRefused("plant 1: id G5-7#0 listed twice", GO_PLANT, {**PY_PLANT, "id": "G5-7#0"})

    def test_plant_target_of_neither_form_is_refused(self):
        self.assertRefused(
            "plant 0: after names a Go test (pkg, test) or a Python id (py)",
            {**GO_PLANT, "after": {"pkg": "internal/expr", "py": "x.Y.test_a"}},
        )

    def test_plant_file_top_level_is_refused(self):
        self.assertRefused(
            "the top level is exactly schema 1 and plants, a non-empty array", text='{"schema": 1, "plants": []}'
        )
        self.assertRefused('not JSON: duplicate key "schema"', text='{"schema": 1, "schema": 1, "plants": []}')


RACE_PY = ["python3.15", "-I", "-B", "-X", "utf8", "gate/runner/rows/race.py"]
RACE_ROW = {
    "id": "race",
    "tiers": ["T4"],
    "blocking": True,
    "timeout_s": 900,
    "expected_scope": ["go", "."],
    "command": [*RACE_PY, "."],
}
PROOFS_ROW = {"id": "proofs", "tiers": ["T4"], "blocking": True, "min_wants": 17, "command": ["proofs.py"]}
ROOT_STRESS = {
    "id": "race-stress-root",
    "tiers": ["nightly"],
    "blocking": True,
    "timeout_s": 480,
    "command": [*RACE_PY, "--repeat=20", "--timeout=5m", "."],
}
SCENARIO_STRESS = {
    "id": "race-stress-scenario",
    "tiers": ["nightly"],
    "blocking": True,
    "timeout_s": 480,
    "command": [*RACE_PY, "--repeat=20", "--timeout=5m", "./conformance/scenario"],
}
SCENARIO_DRIVER = "gate/proofs/drivers/test_racestress_scenario_planted.py"


def registry_text(*rows: dict) -> str:
    return json.dumps({"schema": 1, "rows": list(rows)})


def instrument(ident: str, lands_in: str = "S1.1c-13", proofs: tuple[str, ...] = (), min_wants: int = 0) -> dict:
    return {
        "id": ident,
        "row": ident,
        "lands_in": lands_in,
        "proofs": [{"path": p, "cases": 1} for p in proofs],
        "min_wants": min_wants,
    }


def law_text(*instruments: dict) -> str:
    return json.dumps({"schema": 1, "paths": [], "instruments": list(instruments)})


ROWS_GO = """\
import unittest

SLOWEST_CI_S = {"race-stress-root": 120.0}
STRESS_ROWS = ["race-stress-root"]


class RaceStressBudget(unittest.TestCase):
    def test_race_stress_root_fits(self):
        self.assertTrue(STRESS_ROWS)
"""
ROWS_GO_SCENARIO = ROWS_GO.replace(
    '{"race-stress-root": 120.0}', '{"race-stress-root": 120.0, "race-stress-scenario": 20.0}'
).replace('["race-stress-root"]', '["race-stress-root", "race-stress-scenario"]') + (
    "\n    def test_race_stress_scenario_fits(self):\n        self.assertTrue(STRESS_ROWS)\n"
)
BASE_REGISTRY = registry_text(RACE_ROW, PROOFS_ROW, ROOT_STRESS)
BASE_LAW = law_text(instrument("race"), instrument("proofs", min_wants=17), instrument("race-stress-root", "S1.1c-11"))
NIGHTLY = ".github/workflows/nightly.yml"
MAP_A, MAP_B = "docs/sprints/s1-1c-13-renames/G4-1.json", "docs/sprints/s1-1c-13-renames/G4-2.json"
SHA = "9" * 40
REANCHOR_MAP = {
    "schema": 2,
    "commit": "chore(nets): re-anchor G2-135",
    "edits": [
        {"file": "gate/nets.json", "net": "G2-135", "field": "test", "from": "TestUpsertRace", "to": "TestUpserts"}
    ],
}


class Kinds(unittest.TestCase):
    def kind(
        self,
        changes: dict[str, tuple[str | None, str | None]],
        rmap: dict | None = None,
        generated: dict[str, str] | None = None,
    ) -> tuple[str, list[str]]:
        """commit_kind of one commit: each path with its (before, after) text, None for absent."""
        status = {p: "A" if b is None else "D" if a is None else "M" for p, (b, a) in changes.items()}
        loaded = (
            None if rmap is None else load(next(p for p in changes if p.startswith(MAP_DIR)).rsplit("/", 1)[1], rmap)
        )
        return testledger.commit_kind(
            SHA, "the subject", [(s, p) for p, s in sorted(status.items())], loaded, changes, generated or {}
        )

    def unknown(self) -> list[str]:
        return [f'commit {SHA[:12]} "the subject": not a kind the ledger knows']

    def test_docs_commit_passes(self):
        self.assertEqual(self.kind({"docs/x.md": ("a", "b"), "README.md": ("a", "b")}), ("docs", []))
        self.assertEqual(self.kind({testledger.SIDECAR: ("{}", "{}"), testledger.TABLE: ("a", "b")}), ("docs", []))

    def test_marker_commit_passes(self):
        self.assertEqual(
            self.kind({"gate/current-sprint": ("a", "b"), "gate/sprints.json": ("{}", "{}")}), ("marker", [])
        )

    def test_law_commit_passes(self):
        self.assertEqual(self.kind({"gate/timing.json": ("{}", "{}"), "docs/x.md": ("a", "b")}), ("law", []))

    def test_topics_edit_is_a_law_commit(self):
        self.assertEqual(self.kind({"gate/testtopics.json": ("{}", "{}")}), ("law", []))

    def test_commit_of_no_known_kind_is_named(self):
        self.assertEqual(
            self.kind({"internal/x/x.go": ("a", "b"), "gate/nets.json": ("{}", "{}")}), ("", self.unknown())
        )

    def test_commit_adding_two_maps_is_named(self):
        got = self.kind({MAP_A: (None, json.dumps(RENAME_MAP)), MAP_B: (None, json.dumps(RENAME_MAP))}, RENAME_MAP)
        self.assertEqual(got, ("", [f'commit {SHA[:12]} "the subject": adds 2 maps']))

    def test_a_map_commit_is_its_maps_group(self):
        self.assertEqual(
            self.kind({MAP_A: (None, "{}"), "internal/expr/x_test.go": ("a", "b")}, RENAME_MAP), ("rename", [])
        )

    def test_reanchor_commit_with_its_map_is_its_own_kind(self):
        nets = {"gate/nets.json": ("{}", "{}")}
        self.assertEqual(rename_map.map_group(load("X-1.json", REANCHOR_MAP)), "re-anchor")  # the witness
        got = self.kind({**nets, "docs/sprints/s1-1c-13-renames/X-1.json": (None, "{}")}, REANCHOR_MAP)
        self.assertEqual(got, ("re-anchor", []))
        got = self.kind(
            {**nets, "docs/x.md": ("a", "b"), "docs/sprints/s1-1c-13-renames/X-1.json": (None, "{}")}, REANCHOR_MAP
        )
        self.assertEqual(got, ("", self.unknown()))

    def body_change(self, extra: dict) -> tuple[str, list[str]]:
        files = {
            MAP_A: (None, "{}"),
            "internal/expr/compare_test.go": ("a", "b"),
            "docs/sprints/s1-1c-13-plants/G4-7.json": (None, "{}"),
            **extra,
        }
        return self.kind(files, SPLIT_MAP)

    def test_body_change_commit_with_its_tests_plants_and_map_passes(self):
        self.assertEqual(self.body_change({}), ("body change", []))

    def test_body_change_commit_with_another_path_is_named(self):
        self.assertEqual(
            self.body_change({"internal/expr/compare.go": ("a", "b")}),
            ("body change", [f'commit {SHA[:12]} "the subject": a body-change commit changes only the tests it lists']),
        )

    def registration(self, **changes: tuple[str | None, str | None]) -> dict[str, tuple[str | None, str | None]]:
        files: dict[str, tuple[str | None, str | None]] = {
            testledger.REGISTRY: (BASE_REGISTRY, registry_text(RACE_ROW, PROOFS_ROW, ROOT_STRESS, SCENARIO_STRESS)),
            testledger.LAW: (
                BASE_LAW,
                law_text(
                    *json.loads(BASE_LAW)["instruments"], instrument("race-stress-scenario", proofs=(SCENARIO_DRIVER,))
                ),
            ),
            SCENARIO_DRIVER: (None, "import unittest\n"),
            testledger.TEST_ROWS_GO: (ROWS_GO, ROWS_GO_SCENARIO),
            NIGHTLY: ("old", "new"),
            "docs/sprints/s1-1c-13-record.md": ("a", "b"),
        }
        files.update(changes)
        return files

    def test_row_registration_commit_passes(self):
        self.assertEqual(self.kind(self.registration(), generated={NIGHTLY: "new"}), ("row registration", []))

    def test_workflow_not_what_generate_py_writes_is_named(self):
        got = self.kind(self.registration(), generated={NIGHTLY: "other"})
        self.assertEqual(got, ("row registration", [f"commit {SHA[:12]}: {NIGHTLY}: not what generate.py writes"]))

    def test_driver_edit_outside_a_registration_is_named(self):
        other = "gate/proofs/drivers/test_race_planted.py"
        got = self.kind(self.registration(**{other: ("a", "b")}), generated={NIGHTLY: "new"})
        self.assertEqual(
            got, ("row registration", [f"commit {SHA[:12]}: {other} is no proof of an instrument this commit adds"])
        )

    def test_row_registration_landing_in_another_sprint_is_named(self):
        law = law_text(
            *json.loads(BASE_LAW)["instruments"], instrument("race-stress-scenario", "S2.1", (SCENARIO_DRIVER,))
        )
        got = self.kind(self.registration(**{testledger.LAW: (BASE_LAW, law)}), generated={NIGHTLY: "new"})
        self.assertEqual(
            got, ("row registration", [f"commit {SHA[:12]}: race-stress-scenario lands in S2.1, not S1.1c-13"])
        )

    def test_row_registration_changing_an_existing_row_is_named(self):
        root = {**ROOT_STRESS, "timeout_s": 600}
        registry = registry_text(RACE_ROW, PROOFS_ROW, root, SCENARIO_STRESS)
        got = self.kind(
            self.registration(**{testledger.REGISTRY: (BASE_REGISTRY, registry)}), generated={NIGHTLY: "new"}
        )
        self.assertEqual(
            got,
            (
                "row registration",
                [f"commit {SHA[:12]}: gate/registry.json: a row registration changes race-stress-root"],
            ),
        )

    def test_row_registration_widening_race_and_moving_the_proofs_floor_passes(self):
        race = {
            **RACE_ROW,
            "command": [*RACE_PY, ".", "./conformance/scenario"],
            "expected_scope": ["go", ".", "./conformance/scenario"],
        }
        registry = registry_text(race, {**PROOFS_ROW, "min_wants": 18}, ROOT_STRESS, SCENARIO_STRESS)
        instruments = [
            i if i["id"] != "proofs" else {**i, "min_wants": 18} for i in json.loads(BASE_LAW)["instruments"]
        ]
        law = law_text(*instruments, instrument("race-stress-scenario", proofs=(SCENARIO_DRIVER,)))
        changes = self.registration(**{testledger.REGISTRY: (BASE_REGISTRY, registry), testledger.LAW: (BASE_LAW, law)})
        self.assertEqual(self.kind(changes, generated={NIGHTLY: "new"}), ("row registration", []))

    def test_row_registration_of_a_non_blocking_stress_row_is_named(self):
        registry = registry_text(RACE_ROW, PROOFS_ROW, ROOT_STRESS, {**SCENARIO_STRESS, "blocking": False})
        got = self.kind(
            self.registration(**{testledger.REGISTRY: (BASE_REGISTRY, registry)}), generated={NIGHTLY: "new"}
        )
        self.assertEqual(
            got,
            ("row registration", [f"commit {SHA[:12]}: race-stress-scenario: a stress row registered non-blocking"]),
        )

    def test_row_registration_changing_test_rows_go_beyond_its_rows_is_named(self):
        beyond = ROWS_GO_SCENARIO.replace("120.0", "150.0")
        got = self.kind(self.registration(**{testledger.TEST_ROWS_GO: (ROWS_GO, beyond)}), generated={NIGHTLY: "new"})
        self.assertEqual(
            got,
            (
                "row registration",
                [
                    f"commit {SHA[:12]}: {testledger.TEST_ROWS_GO}: a row registration changes more than its "
                    "rows' entries"
                ],
            ),
        )

    def stress_wall(self, registry: str, rows_go: str) -> tuple[str, list[str]]:
        changes = {
            testledger.REGISTRY: (BASE_REGISTRY, registry),
            testledger.TEST_ROWS_GO: (ROWS_GO, rows_go),
            NIGHTLY: ("old", "new"),
        }
        return self.kind(changes, generated={NIGHTLY: "new"})

    def test_stress_wall_commit_passes(self):
        root = {**ROOT_STRESS, "timeout_s": 900, "command": [*RACE_PY, "--repeat=20", "--timeout=10m", "."]}
        got = self.stress_wall(registry_text(RACE_ROW, PROOFS_ROW, root), ROWS_GO.replace("120.0", "190.0"))
        self.assertEqual(got, ("stress wall", []))

    def test_stress_wall_commit_changing_a_command_beyond_its_timeout_is_named(self):
        root = {**ROOT_STRESS, "command": [*RACE_PY, "--repeat=10", "--timeout=5m", "."]}
        got = self.stress_wall(registry_text(RACE_ROW, PROOFS_ROW, root), ROWS_GO)
        self.assertEqual(
            got,
            ("stress wall", [f"commit {SHA[:12]}: a stress-wall commit changes more than walls and stress timeouts"]),
        )

    def test_stress_wall_changing_test_rows_go_beyond_walls_is_named(self):
        got = self.stress_wall(BASE_REGISTRY, ROWS_GO.replace("assertTrue", "assertFalse"))
        self.assertEqual(
            got,
            ("stress wall", [f"commit {SHA[:12]}: a stress-wall commit changes more than walls and stress timeouts"]),
        )

    def turn_on(self, **changes: tuple[str | None, str | None]) -> tuple[str, list[str]]:
        driver = "gate/proofs/drivers/test_testnames_planted.py"
        before = 'ROW = "testnames"\nROW_SPEC = {"id": ROW}\n\n\ndef run(world):\n    return world.registry(ROW_SPEC)\n'
        after = 'ROW = "testnames"\n\n\ndef run(world):\n    return world.registry(support.registry_row(ROW))\n'
        ledger_before = "import unittest\n\n\nclass A(unittest.TestCase):\n    pass\n"
        ledger_after = ledger_before + "\n\nclass TreeNames(unittest.TestCase):\n    pass\n"
        files = {
            testledger.REGISTRY: (
                BASE_REGISTRY,
                registry_text(RACE_ROW, PROOFS_ROW, ROOT_STRESS, {"id": "testnames"}, {"id": "testimports"}),
            ),
            testledger.LAW: (
                BASE_LAW,
                law_text(*json.loads(BASE_LAW)["instruments"], instrument("testnames"), instrument("testimports")),
            ),
            driver: (before, after),
            testledger.LEDGER_TESTS: (ledger_before, ledger_after),
        }
        files.update(changes)
        return self.kind(files)

    def test_turn_on_swapping_row_spec_only_passes(self):
        self.assertEqual(self.turn_on(), ("turn-on", []))

    def test_turn_on_changing_a_driver_beyond_row_spec_is_named(self):
        driver = "gate/proofs/drivers/test_testnames_planted.py"
        before = 'ROW = "testnames"\nROW_SPEC = {"id": ROW}\n\n\ndef run(world):\n    return world.registry(ROW_SPEC)\n'
        after = 'ROW = "testnames"\n\n\ndef run(world):\n    return world.other(support.registry_row(ROW))\n'
        got = self.turn_on(**{driver: (before, after)})
        self.assertEqual(got, ("turn-on", [f"commit {SHA[:12]}: {driver}: the turn-on changes more than ROW_SPEC"]))

    def test_turn_on_changing_another_row_is_named(self):
        registry = registry_text(
            RACE_ROW, {**PROOFS_ROW, "min_wants": 3}, ROOT_STRESS, {"id": "testnames"}, {"id": "testimports"}
        )
        got = self.turn_on(**{testledger.REGISTRY: (BASE_REGISTRY, registry)})
        self.assertEqual(got, ("turn-on", [f"commit {SHA[:12]}: gate/registry.json: the turn-on changes proofs"]))

    def test_turn_on_adding_more_than_tree_names_to_the_ledger_tests_is_named(self):
        before = "import unittest\n\n\nclass A(unittest.TestCase):\n    pass\n"
        after = before.replace("pass", "x = 1") + "\n\nclass TreeNames(unittest.TestCase):\n    pass\n"
        got = self.turn_on(**{testledger.LEDGER_TESTS: (before, after)})
        self.assertEqual(
            got, ("turn-on", [f"commit {SHA[:12]}: {testledger.LEDGER_TESTS}: the turn-on adds more than TreeNames"])
        )


EXPR_DIR = "internal/expr"
F = "internal/expr/compare_test.go"
OLD = GO_EXPR + "TestCompareNulls"
LEFT, RIGHT = GO_EXPR + "TestCompareNullsLeft", GO_EXPR + "TestCompareNullsRight"
MAP = "docs/sprints/s1-1c-13-renames/G4-1.json"
DECISION = "owner-decisions-2026-12-05--s11c-13s-plant-answers"


def plant(
    pid: str,
    assertion: str,
    *,
    before: str | None = "TestCompareNulls",
    after: str = "TestCompareNullsLeft",
    file: str = "internal/expr/compare.go",
    added: bool = False,
    successor: str | None = None,
) -> testledger.Plant:
    return testledger.Plant(
        id=pid,
        assertion=assertion,
        file=file,
        find="a",
        replace="b",
        added=added,
        successor=successor,
        before=None if before is None else testledger.PlantTarget(pkg=EXPR_DIR, test=before),
        after=testledger.PlantTarget(pkg=EXPR_DIR, test=after),
    )


def units(touched=(), added=(), kept=(), computation=0) -> testledger.GroupUnits:
    return testledger.GroupUnits(tuple(touched), tuple(added), tuple(kept), computation)


class PlantFindings(unittest.TestCase):
    def findings(
        self,
        group: testledger.GroupUnits,
        plants,
        lost=(),
        exceptions=(),
        approved=None,
        mutations=None,
        news=(LEFT, RIGHT),
    ) -> list[str]:
        return testledger.plant_findings(
            OLD,
            "changed",
            (OLD,),
            news,
            group,
            lost,
            plants,
            exceptions,
            approved or {},
            {DECISION},
            lambda p: p.endswith("_test.go"),
            map_path=MAP,
            mutations=mutations or {p.id: p.id for p in plants},
        )

    def test_changed_split_dropping_an_assertion_without_its_plant_is_named(self):
        got = self.findings(units(touched=(f"{F}:10", f"{F}:12")), [plant("p1", f"{F}:10")])
        self.assertEqual(got, [f"changed {OLD}: touched assertion {F}:12 has no plant"])

    def test_changed_plant_targeting_another_test_after_is_named(self):
        got = self.findings(units(touched=(f"{F}:10",)), [plant("p1", f"{F}:10", after="TestOther")])
        self.assertEqual(got, [f"changed {OLD}: plant p1: after {GO_EXPR}TestOther is not {{{LEFT}, {RIGHT}}}"])

    def test_plant_before_target_outside_the_old_ids_is_named(self):
        got = self.findings(units(touched=(f"{F}:10",)), [plant("p1", f"{F}:10", before="TestOther")])
        self.assertEqual(got, [f"changed {OLD}: plant p1: before {GO_EXPR}TestOther is not {{{OLD}}}"])

    def test_plant_in_a_test_file_is_refused(self):
        with self.assertRaises(Unreadable) as caught:
            self.findings(units(touched=(f"{F}:10",)), [plant("p1", f"{F}:10", file=F)])
        self.assertEqual(str(caught.exception), f"plant p1: {F} is a test file; a plant mutates the code a test checks")

    def test_added_plant_in_the_test_file_holding_its_assertion_passes(self):
        got = self.findings(
            units(kept=((f"{F}:5", (f"{F}:5",), False),), added=(f"{F}:20",)),
            [plant("p1", f"{F}:20", before=None, file=F, added=True)],
        )
        self.assertEqual(got, [])

    def test_plant_mutating_a_testdata_file_passes(self):
        got = self.findings(
            units(touched=(f"{F}:10",)), [plant("p1", f"{F}:10", file="internal/expr/testdata/want.txt")]
        )
        self.assertEqual(got, [])

    def test_plant_mutating_a_non_test_data_file_passes(self):
        self.assertEqual(
            self.findings(units(touched=(f"{F}:10",)), [plant("p1", f"{F}:10", file="gate/registry.json")]), []
        )

    def test_added_plant_on_an_assertion_present_before_is_named(self):
        got = self.findings(
            units(kept=((f"{F}:10", (f"{F}:10",), False),)), [plant("p1", f"{F}:10", before=None, added=True)]
        )
        self.assertEqual(got, [f"changed {OLD}: plant p1: added, but {F}:10 is not an assertion the change adds"])

    def test_added_assertion_without_a_plant_is_named(self):
        got = self.findings(units(touched=(f"{F}:10",), added=(f"{F}:30",)), [plant("p1", f"{F}:10")])
        self.assertEqual(got, [f"changed {OLD}: added assertion {F}:30 has no plant"])

    def test_lost_subtest_without_a_plant_is_named(self):
        got = self.findings(units(touched=(f"{F}:10",)), [plant("p1", f"{F}:10")], lost=(f"{OLD}/case_a",))
        self.assertEqual(got, [f"changed {OLD}: lost subtest {OLD}/case_a has no plant"])
        lost_plant = plant("p2", f"subtest:{OLD}/case_a")
        self.assertEqual(
            self.findings(units(touched=(f"{F}:10",)), [plant("p1", f"{F}:10"), lost_plant], lost=(f"{OLD}/case_a",)),
            [],
        )

    def test_body_change_with_nothing_to_cover_and_one_plant_on_a_kept_unit_passes(self):
        self.assertEqual(self.findings(units(kept=((f"{F}:10", (f"{F}:10",), False),)), [plant("p1", f"{F}:10")]), [])

    def kept_pair(self, computation: int) -> testledger.GroupUnits:
        return units(
            touched=(f"{F}:8",),
            kept=((f"{F}:10", (f"{F}:10",), False), (f"{F}:12", (f"{F}:12",), False)),
            computation=computation,
        )

    def test_changed_computation_beside_a_planted_unit_needs_a_plant_on_every_kept_unit(self):
        got = self.findings(self.kept_pair(2), [plant("p1", f"{F}:8"), plant("p2", f"{F}:10")])
        self.assertEqual(
            got,
            [
                f"changed {OLD}: kept assertion {F}:12 has no plant; the change alters 2 statements that are not "
                "assertions"
            ],
        )

    def test_changed_computation_with_every_kept_unit_planted_passes(self):
        plants = [plant("p1", f"{F}:8"), plant("p2", f"{F}:10"), plant("p3", f"{F}:12")]
        self.assertEqual(self.findings(self.kept_pair(2), plants), [])
        self.assertEqual(self.findings(self.kept_pair(0), [plant("p1", f"{F}:8")]), [])  # no computation: none asked

    def test_kept_unit_before_the_first_change_needs_no_plant(self):
        group = units(touched=(f"{F}:8",), kept=((f"{F}:5", (f"{F}:5",), True),), computation=1)
        self.assertEqual(self.findings(group, [plant("p1", f"{F}:8")]), [])

    def test_reshaped_assertion_covered_by_its_successor_plant_passes(self):
        group = units(touched=(f"{F}:10",), added=(f"{F}:40",))
        self.assertEqual(self.findings(group, [plant("p1", f"{F}:10", successor=f"{F}:40")]), [])

    def test_successor_naming_an_unchanged_unit_is_named(self):
        group = units(touched=(f"{F}:10",), kept=((f"{F}:12", (f"{F}:12",), True),))
        got = self.findings(group, [plant("p1", f"{F}:10", successor=f"{F}:12")])
        self.assertEqual(got, [f"changed {OLD}: plant p1: successor {F}:12 is not an assertion the change adds"])

    def test_successor_on_an_added_plant_is_named(self):
        group = units(added=(f"{F}:40",))
        got = self.findings(group, [plant("p1", f"{F}:40", before=None, added=True, successor=f"{F}:40")])
        self.assertEqual(got, [f"changed {OLD}: plant p1: successor {F}:40 is not an assertion the change adds"])

    def test_successor_on_a_kept_units_plant_is_named(self):
        group = units(kept=((f"{F}:12", (f"{F}:12",), False),), added=(f"{F}:40",))
        got = self.findings(group, [plant("p1", f"{F}:12", successor=f"{F}:40")])
        self.assertEqual(got, [f"changed {OLD}: plant p1: successor {F}:40 is not an assertion the change adds"])

    def test_plant_on_a_unit_the_change_does_not_touch_is_named(self):
        got = self.findings(units(touched=(f"{F}:10",)), [plant("p1", f"{F}:10"), plant("p2", f"{F}:99")])
        self.assertEqual(got, [f"changed {OLD}: plant p2: {F}:99 is not an assertion unit of this change"])

    def test_two_plants_with_one_mutation_are_named(self):
        group = units(touched=(f"{F}:10", f"{F}:12"), added=(f"{F}:40", f"{F}:42"))
        plants = [plant("p1", f"{F}:10", successor=f"{F}:40"), plant("p2", f"{F}:12", successor=f"{F}:42")]
        got = self.findings(group, plants, mutations={"p1": "m", "p2": "m"})
        self.assertEqual(got, [f"changed {OLD}: plant p2: the same mutation as plant p1 covers another assertion"])

    def test_inherited_runs_sharing_one_assertion_and_mutation_pass(self):
        group = units(touched=(f"{F}:10", f"{F}:12"), added=(f"{F}:40",))
        plants = [plant("p1", f"{F}:10", successor=f"{F}:40"), plant("p2", f"{F}:12", successor=f"{F}:40")]
        self.assertEqual(self.findings(group, plants, mutations={"p1": "m", "p2": "m"}), [])

    def exception_case(self, approved: dict, unit: str = f"{F}:12") -> list[str]:
        group = units(touched=(f"{F}:10", f"{F}:12"))
        exceptions = (rename_map.PlantException(unit, "a setup check no mutation reaches"),)
        return self.findings(group, [plant("p1", f"{F}:10")], exceptions=exceptions, approved=approved)

    def test_owner_exception_in_the_record_passes(self):
        self.assertEqual(self.exception_case({(MAP, f"{F}:12"): f"decisions.md#{DECISION}"}), [])

    def test_exception_without_the_owners_approval_is_named(self):
        self.assertEqual(
            self.exception_case({}), [f"changed {OLD}: exception {F}:12 has no owner approval in the record"]
        )

    def test_exception_whose_decision_link_names_no_decision_is_named(self):
        got = self.exception_case({(MAP, f"{F}:12"): "decisions.md#nothing-here"})
        self.assertEqual(
            got,
            [
                f"changed {OLD}: exception {F}:12: the record's decision link decisions.md#nothing-here names no "
                "decision"
            ],
        )

    def test_exception_on_an_added_or_planted_unit_is_named(self):
        got = self.exception_case({(MAP, f"{F}:10"): f"decisions.md#{DECISION}"}, unit=f"{F}:10")
        self.assertEqual(
            got,
            [
                f"changed {OLD}: touched assertion {F}:12 has no plant",
                f"changed {OLD}: exception {F}:10 is not a kept or touched unit without a plant",
            ],
        )

    def test_removed_entry_exception_in_the_record_passes(self):
        removed = GO_EXPR + "TestOld"
        keep = GO_EXPR + "TestKeep"
        exceptions = (rename_map.PlantException(f"{F}:12", "setup"),)
        got = testledger.plant_findings(
            removed,
            "removed",
            (removed,),
            (keep,),
            units(touched=(f"{F}:10", f"{F}:12")),
            (),
            [plant("p1", f"{F}:10", before="TestOld", after="TestKeep")],
            exceptions,
            {(MAP, f"{F}:12"): f"decisions.md#{DECISION}"},
            {DECISION},
            lambda p: p.endswith("_test.go"),
            map_path=MAP,
            mutations={"p1": "m"},
        )
        self.assertEqual(got, [])

    def test_removed_plant_after_target_in_another_package_is_named(self):
        removed = GO_EXPR + "TestOld"
        other = testledger.Plant(
            id="p1",
            assertion=f"{F}:10",
            file="internal/expr/compare.go",
            find="a",
            replace="b",
            before=testledger.PlantTarget(pkg=EXPR_DIR, test="TestOld"),
            after=testledger.PlantTarget(pkg="internal/eval", test="TestKeep"),
        )
        got = testledger.plant_findings(
            removed,
            "removed",
            (removed,),
            (GO_EXPR + "TestKeep",),
            units(touched=(f"{F}:10",)),
            (),
            [other],
            (),
            {},
            set(),
            lambda p: p.endswith("_test.go"),
            map_path=MAP,
            mutations={"p1": "m"},
        )
        self.assertEqual(
            got,
            [
                f"removed {removed}: plant p1: after go:github.com/vorsar/cep/internal/eval.TestKeep is not a test "
                "of internal/expr"
            ],
        )


CAPTURED = os.path.join(REPO, "gate", "bench", "tests", "testdata", "testledger")


def captured(name: str) -> str:
    """A captured run's output: gojson/<name>.jsonl, go test -json's stdout from mutate's raw argv (go test -json
    -count=1 -run <pattern> -timeout 120s ./p) on go1.27.4 probe packages; pyerr/<name>.stderr, a pyshim run's stderr.
    Each was captured once, the run's directory written as /work and the home directory as /home/gate."""
    with open(os.path.join(CAPTURED, name), encoding="utf-8") as f:
        return f.read()


GORUN_UNIT = "gate/bench/tests/test_gorun.py:291"
GORUN_ID = (
    "gate.bench.tests.test_gorun.SecondInterruptInTheGrace."
    + "test_a_second_interrupt_during_the_grace_still_kills_the_group"
)


class FailedAt(unittest.TestCase):
    def go(self, name: str) -> testledger.Failures:
        return testledger.failed_at("go", captured(f"gojson/{name}.jsonl"), "/work")

    def test_failed_at_reads_a_failing_subtest_from_captured_go_json(self):
        got = self.go("table")
        self.assertEqual((got.lines, got.subtests, got.panicked), ({("table_test.go", 13)}, {"TestTable/two"}, False))

    def test_failed_at_ignores_a_logf_line(self):
        self.assertEqual(self.go("logf").lines, {("logf_test.go", 8)})

    def test_failed_at_reads_a_childs_line_from_error_continue(self):
        self.assertEqual(self.go("child").lines, {("child_test.go", 7), ("inner_test.go", 12)})

    def test_failed_at_reads_a_child_failure_inside_the_parents_message(self):
        self.assertIn(("inner_test.go", 12), self.go("child").lines)

    def test_failed_at_ignores_panic_stack_lines(self):
        got = self.go("panic")
        self.assertIn("panic_test.go:7", captured("gojson/panic.jsonl"))  # the witness: the stack names the line
        self.assertEqual((got.lines, got.panicked), (frozenset(), True))

    def test_failed_at_reads_a_failing_example(self):
        got = self.go("example")
        self.assertEqual((got.examples, got.panicked, got.lines), ({"ExampleAdd"}, False, frozenset()))

    def test_failed_at_reads_python_failures_from_stderr(self):
        got = testledger.failed_at("py", captured("pyerr/subtest_fail.stderr"), "/work")
        self.assertEqual(got.lines, {("gate/bench/tests/test_zz_probe.py", 8)})
        self.assertEqual(got.subtests, {"gate.bench.tests.test_zz_probe.Probe.test_cases/(n=2)"})

    def test_failed_at_strips_the_worktree_prefix(self):
        got = testledger.failed_at("py", captured("pyerr/wait_timeout.stderr"), "/work")
        self.assertEqual(got.lines, frozenset())  # an ERROR block is no failure line
        self.assertEqual(
            got.errors,
            (
                (
                    "gate.wait.WaitTimeout",
                    frozenset(
                        {
                            (GORUN_UNIT.rpartition(":")[0], 291),
                            (GORUN_UNIT.rpartition(":")[0], 330),
                            ("gate/wait.py", 43),
                        }
                    ),
                ),
            ),
        )


class CheckHelperJudge(unittest.TestCase):
    SAID = f"pyshim: {GORUN_ID}: failed: 0 failures, 1 errors"

    def judge(self, stderr: str, unit: str = GORUN_UNIT, code: int = 1, said: str = SAID) -> str:
        return testledger.judge_check_helper(code, said, stderr, GORUN_ID, unit, "/work")

    def test_wait_until_unit_caught_by_its_wait_timeout_through_a_self_method(self):
        self.assertEqual(self.judge(captured("pyerr/wait_timeout.stderr")), "caught")

    def test_the_same_error_with_no_frame_at_the_units_line_is_invalid(self):
        self.assertEqual(
            self.judge(captured("pyerr/wait_timeout.stderr"), unit="gate/bench/tests/test_gorun.py:292"), "invalid"
        )

    def test_an_error_of_another_class_is_invalid(self):
        other = captured("pyerr/wait_timeout.stderr").replace("gate.wait.WaitTimeout:", "ValueError:")
        self.assertEqual(self.judge(other), "invalid")

    def test_a_failure_is_not_a_check_helpers_red(self):
        said = f"pyshim: {GORUN_ID}: failed: 1 failures, 0 errors"
        self.assertEqual(self.judge(captured("pyerr/wait_timeout.stderr"), said=said), "invalid")


REV, PARENT = "a" * 40, "b" * 40
TARGET = "./internal/expr TestCompareNullsLeft"


def plant_run(**changes: object) -> testledger.PlantRun:
    fields: dict = {
        "plant": "p1",
        "rev": REV,
        "target": TARGET,
        "control": "green",
        "outcome": "red",
        "word": "caught",
        "at": ("compare_test.go:88",),
        "wanted": ("internal/expr/compare_test.go:88",),
    }
    fields.update(changes)
    return testledger.PlantRun(**fields)


class RunFindings(unittest.TestCase):
    def test_a_run_caught_at_its_line_passes(self):
        self.assertEqual(testledger.run_findings([plant_run()]), [])

    def test_a_control_not_green_is_named(self):
        got = testledger.run_findings([plant_run(control="red", outcome="", word="unjudged")])
        self.assertEqual(got, [f"plant p1: {TARGET} fails without its plant at {REV[:12]}"])

    def test_a_plant_not_caught_is_named(self):
        got = testledger.run_findings([plant_run(outcome="green", word="escaped", at=())])
        self.assertEqual(got, [f"plant p1 is not caught by {TARGET} at {REV[:12]}"])

    def test_plant_caught_before_at_another_line_is_named(self):
        got = testledger.run_findings([plant_run(at=("compare_test.go:90",))])
        self.assertEqual(
            got,
            [
                f"plant p1: {TARGET} at {REV[:12]} failed, but not at internal/expr/compare_test.go:88 "
                "(it failed at compare_test.go:90, or by a panic or an error)"
            ],
        )

    def test_plant_red_by_a_panic_is_named(self):
        got = testledger.run_findings([plant_run(at=())])
        self.assertEqual(
            got,
            [
                f"plant p1: {TARGET} at {REV[:12]} failed, but not at internal/expr/compare_test.go:88 "
                "(it failed at nothing, or by a panic or an error)"
            ],
        )

    def test_plant_caught_at_its_line_through_a_helper_span_passes(self):
        run = plant_run(
            at=("helpers_test.go:41",), wanted=("internal/expr/compare_test.go:88", "internal/expr/helpers_test.go:41")
        )
        self.assertEqual(testledger.run_findings([run]), [])

    def test_added_plant_caught_before_is_named(self):
        got = testledger.run_findings([plant_run(rev=PARENT, expect="passes", word="tolerance failed", wanted=())])
        self.assertEqual(got, [f"plant p1: added, but caught by {TARGET} at {PARENT[:12]}; the assertion is not new"])

    def test_added_plant_red_after_only_passes(self):
        runs = [plant_run(rev=PARENT, expect="passes", outcome="green", word="passes", at=(), wanted=()), plant_run()]
        self.assertEqual(testledger.run_findings(runs), [])

    def test_a_whole_test_unit_is_caught_by_any_failure(self):
        self.assertEqual(testledger.run_findings([plant_run(at=(), wanted=())]), [])


PROBE = "github.com/vorsar/cep/p"  # the ledger names a Go test under the repository's module


def attributed(language: str, golden: str, target: testledger.PlantTarget, wanted: tuple[str, ...]) -> list[str]:
    """run_findings on a caught run whose failures failed_at reads from a captured run, as run_plants records them."""
    failures = testledger.failed_at(language, captured(golden), "/work")
    at = tuple(sorted(f"{f}:{n}" for f, n in failures.lines))
    run = plant_run(at=at, subtests=testledger.failing_subtests(target, failures), wanted=wanted)
    return testledger.run_findings([run])


def not_at(wanted: str, lines: str) -> list[str]:
    said = f"failed, but not at {wanted} (it failed at {lines}, or by a panic or an error)"
    return [f"plant p1: {TARGET} at {REV[:12]} {said}"]


class LostSubtestAttribution(unittest.TestCase):
    DUP = testledger.PlantTarget(pkg="p", test="TestDup")
    PY = testledger.PlantTarget(py="gate.bench.tests.test_zz_probe.Probe.test_cases")

    def dup(self, wanted: str) -> list[str]:
        return attributed("go", "gojson/dup.jsonl", self.DUP, (wanted,))

    def test_lost_subtest_plant_caught_in_its_numbered_subtest_at_any_line_passes(self):
        self.assertEqual(self.dup(f"subtest:go:{PROBE}.TestDup/same#01"), [])

    def test_lost_subtest_plant_caught_in_the_subtest_itself_passes(self):
        self.assertEqual(self.dup(f"subtest:go:{PROBE}.TestDup/same#01/sum"), [])

    def test_lost_subtest_plant_failing_in_a_sibling_subtest_is_named(self):
        wanted = f"subtest:go:{PROBE}.TestDup/same"
        self.assertEqual(self.dup(wanted), not_at(wanted, "dup_test.go:18"))

    def test_lost_subtest_plant_failing_in_a_sibling_of_its_nested_subtest_is_named(self):
        wanted = f"subtest:go:{PROBE}.TestDup/other/sum"
        self.assertEqual(self.dup(wanted), not_at(wanted, "dup_test.go:18"))

    def test_lost_python_subtest_plant_caught_in_its_subtest_passes(self):
        wanted = "subtest:py:gate.bench.tests.test_zz_probe.Probe.test_cases/(n=2)"
        self.assertEqual(attributed("py", "pyerr/subtest_fail.stderr", self.PY, (wanted,)), [])

    def test_lost_python_subtest_plant_failing_in_a_sibling_subtest_is_named(self):
        wanted = "subtest:py:gate.bench.tests.test_zz_probe.Probe.test_cases/(n=1)"
        got = attributed("py", "pyerr/subtest_fail.stderr", self.PY, (wanted,))
        self.assertEqual(got, not_at(wanted, "gate/bench/tests/test_zz_probe.py:8"))


SPAN_UNIT = "p/span_test.go:7"  # expectSum's second call; expectSum (lines 10-14) has no t.Helper()
SPAN_PLACES = tuple(f"p/span_test.go:{n}" for n in range(10, 15))


class SpanAttribution(unittest.TestCase):
    SPAN = testledger.PlantTarget(pkg="p", test="TestSpan")

    def test_a_units_report_span_follows_its_place(self):
        got = testledger.wanted_places((SPAN_UNIT, "p/span_test.go:6"), {SPAN_UNIT: SPAN_PLACES})
        self.assertEqual(got, (SPAN_UNIT, *SPAN_PLACES, "p/span_test.go:6"))

    def test_a_failure_inside_the_units_report_span_is_the_units(self):
        wanted = testledger.wanted_places((SPAN_UNIT,), {SPAN_UNIT: SPAN_PLACES})
        self.assertEqual(attributed("go", "gojson/span.jsonl", self.SPAN, wanted), [])

    def test_a_failure_outside_the_units_report_span_is_named(self):
        wanted = testledger.wanted_places((SPAN_UNIT,), {SPAN_UNIT: SPAN_PLACES[:2]})
        got = attributed("go", "gojson/span.jsonl", self.SPAN, wanted)
        self.assertEqual(got, not_at(SPAN_UNIT, "span_test.go:12"))

    def test_another_units_report_span_is_not_this_units(self):
        wanted = testledger.wanted_places((SPAN_UNIT,), {"p/span_test.go:6": SPAN_PLACES})
        got = attributed("go", "gojson/span.jsonl", self.SPAN, wanted)
        self.assertEqual(got, not_at(SPAN_UNIT, "span_test.go:12"))


STMT_UNIT = "p/stmt_test.go:8"  # `got := pair{`, whose checked(...) call on line 10 go test reports
GO_TOKENS = """\
package p

func TestT(t *testing.T) {
	check(t, `a {
b`, "}", '{') // }
	t.Errorf("x")
}
"""
PY_STATEMENT = """\
class T(unittest.TestCase):
    def test_a(self):
        self.assertEqual(
            f(1),
            2,
        )
        self.fail("x")
"""


class StatementAttribution(unittest.TestCase):
    STMT = testledger.PlantTarget(pkg="p", test="TestStmt")

    def read(self, path: str) -> str | None:
        return {"p/stmt_test.go": PROBE_STMT}.get(path)

    def test_a_go_statements_lines_run_to_its_last_line(self):
        self.assertEqual(testledger.statement_lines("p/stmt_test.go", PROBE_STMT, 8), (8, 9, 10, 11))

    def test_a_one_line_go_statement_is_its_line(self):
        self.assertEqual(testledger.statement_lines("p/stmt_test.go", PROBE_STMT, 13), (13,))

    def test_a_function_literals_body_is_not_its_statements(self):
        self.assertEqual(testledger.statement_lines("p/dup_test.go", PROBE_DUP, 15), (15, 21))

    def test_brackets_in_go_strings_runes_and_comments_do_not_count(self):
        self.assertEqual(testledger.statement_lines("p/t_test.go", GO_TOKENS, 4), (4, 5))

    def test_a_python_statements_lines_run_to_its_last_line(self):
        self.assertEqual(testledger.statement_lines("x/test_x.py", PY_STATEMENT, 3), (3, 4, 5, 6))
        self.assertEqual(testledger.statement_lines("x/test_x.py", PY_STATEMENT, 7), (7,))

    def test_a_units_statement_lines_follow_its_place(self):
        got = testledger.wanted_places((STMT_UNIT,), {}, self.read)
        self.assertEqual(got, (STMT_UNIT, "p/stmt_test.go:9", "p/stmt_test.go:10", "p/stmt_test.go:11"))

    def test_a_file_with_no_text_leaves_the_place_alone(self):
        self.assertEqual(testledger.wanted_places(("p/gone_test.go:8",), {}, self.read), ("p/gone_test.go:8",))

    def test_a_failure_on_a_later_line_of_the_units_statement_is_the_units(self):
        wanted = testledger.wanted_places((STMT_UNIT,), {}, self.read)
        self.assertEqual(attributed("go", "gojson/stmt.jsonl", self.STMT, wanted), [])

    def test_a_failure_on_another_statement_is_named(self):
        wanted = testledger.wanted_places(("p/stmt_test.go:13",), {}, self.read)
        got = attributed("go", "gojson/stmt.jsonl", self.STMT, wanted)
        self.assertEqual(got, not_at("p/stmt_test.go:13", "stmt_test.go:10"))


# run_plants in a process of its own, cwd the fixture repo (mutate reads git from its cwd): argv is the repo root of
# this tree, the plants' JSON, the parent, the commit, the result file and the units' report spans as places.
RUN_PLANTS_PROGRAM = """\
import dataclasses, json, sys, tempfile
sys.path.insert(0, sys.argv[1])
from gate.bench import mutate, testledger
plants = testledger.parse_plants("plants.json", sys.argv[2])
spans = {place: tuple(within) for place, within in json.loads(sys.argv[6]).items()}
with tempfile.TemporaryDirectory() as scratch, mutate.Worktrees() as trees:
    runs = testledger.run_plants(plants, sys.argv[3], sys.argv[4], trees, scratch, spans=spans)
with open(sys.argv[5], "w", encoding="utf-8") as f:
    json.dump({"runs": [dataclasses.asdict(r) for r in runs], "findings": testledger.run_findings(runs)}, f)
"""
# The probe package's tests, each passing at the fixture's parent; PROBE_PLANT makes Add(1, 2) return 0, which fails
# one case of each. The captured gojson/dup, stmt and span runs are go test -json's stdout with that plant applied.
PROBE_DUP = """\
package p

import "testing"

func TestDup(t *testing.T) {
	cases := []struct {
		name    string
		a, b, w int
	}{
		{"same", 1, 1, 2},
		{"same", 1, 2, 3},
		{"other", 2, 2, 4},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Run("sum", func(t *testing.T) {
				if got := Add(c.a, c.b); got != c.w {
					t.Errorf("Add(%d, %d) = %d, want %d", c.a, c.b, got, c.w)
				}
			})
		})
	}
}
"""
PROBE_STMT = """\
package p

import "testing"

type pair struct{ a, b int }

func TestStmt(t *testing.T) {
	got := pair{
		a: Add(1, 1),
		b: checked(t, Add(1, 2), 3),
	}
	if got.a != 2 {
		t.Errorf("got.a = %d, want 2", got.a)
	}
}

func checked(t *testing.T, got, want int) int {
	t.Helper()
	if got != want {
		t.Errorf("got %d, want %d", got, want)
	}
	return got
}
"""
PROBE_SPAN = """\
package p

import "testing"

func TestSpan(t *testing.T) {
	expectSum(t, 1, 1, 2)
	expectSum(t, 1, 2, 3)
}

func expectSum(t *testing.T, a, b, want int) {
	if got := Add(a, b); got != want {
		t.Errorf("Add(%d, %d) = %d, want %d", a, b, got, want)
	}
}
"""
PROBE_PLANT = {"file": "p/p.go", "find": "return a + b", "replace": "if a == 1 && b == 2 { return 0 }; return a + b"}
GO_PLANT_TEST = """\
package p

import "testing"

func TestAdd(t *testing.T) {
	if Add(0, 0) != 0 {
		t.Errorf("Add(0, 0) != 0")
	}
	if Add(2, 3) != 5 {
		t.Errorf("Add(2, 3) != 5")
	}
}
"""


class RunPlants(RepoCase):
    def setUp(self) -> None:
        super().setUp()
        self.parent = self.commit(
            {
                "go.mod": "module example.com/m\n\ngo 1.27\n",
                "p/p.go": "package p\n\nfunc Add(a, b int) int { return a + b }\n",
                "p/p_test.go": GO_PLANT_TEST,
                "p/dup_test.go": PROBE_DUP,
                "p/stmt_test.go": PROBE_STMT,
                "p/span_test.go": PROBE_SPAN,
            },
            "parent",
        )
        self.sha = self.commit({"README.md": "x\n"}, "commit")

    def run_plants(self, assertion: str, spans: dict[str, list[str]] | None = None, **changes: object) -> dict:
        spec = {
            "id": "p1",
            "assertion": assertion,
            "file": "p/p.go",
            "find": "a + b",
            "replace": "a - b",
            "before": {"pkg": "p", "test": "TestAdd"},
            "after": {"pkg": "p", "test": "TestAdd"},
        } | changes
        out = os.path.join(self.repo, "..", "runs.json")
        argv = [
            sys.executable,
            "-I",
            "-B",
            "-c",
            RUN_PLANTS_PROGRAM,
            REPO,
            json.dumps({"schema": 1, "plants": [spec]}),
            self.parent,
            self.sha,
            out,
            json.dumps(spans or {}),
        ]
        done = subprocess.run(
            argv, cwd=self.repo, env=self.env, stdin=subprocess.DEVNULL, capture_output=True, timeout=600
        )
        self.assertEqual(done.returncode, 0, done.stderr.decode("utf-8", errors="replace"))
        with open(out, encoding="utf-8") as f:
            return json.load(f)

    def test_run_plants_catches_a_go_plant_at_its_line_on_a_real_module(self):
        got = self.run_plants("p/p_test.go:10")
        self.assertEqual(
            [(r["rev"], r["word"], r["at"]) for r in got["runs"]],
            [(self.parent, "caught", ["p_test.go:10"]), (self.sha, "caught", ["p_test.go:10"])],
        )
        self.assertEqual(got["findings"], [])

    def test_run_plants_catches_a_go_plant_at_another_line_is_named(self):
        got = self.run_plants("p/p_test.go:7")
        self.assertEqual(
            got["findings"][0],
            f"plant p1: ./p TestAdd at {self.parent[:12]} failed, but not at p/p_test.go:7 (it failed at p_test.go:10, "
            "or by a panic or an error)",
        )

    def caught_both_sides(self, got: dict) -> None:
        self.assertEqual([(r["rev"], r["word"]) for r in got["runs"]], [(self.parent, "caught"), (self.sha, "caught")])
        self.assertEqual(got["findings"], [])

    def test_run_plants_credits_a_lost_subtest_plant_failing_in_that_subtest(self):
        dup = {"pkg": "p", "test": "TestDup"}
        got = self.run_plants(f"subtest:go:{PROBE}.TestDup/same#01", before=dup, after=dup, **PROBE_PLANT)
        self.assertEqual(got["runs"][0]["at"], ["dup_test.go:18"])  # the witness: it fails at a line, not the unit's
        self.caught_both_sides(got)

    def test_run_plants_credits_a_successor_failing_inside_its_report_span_on_the_after_side(self):
        span = {"pkg": "p", "test": "TestSpan"}
        spans = {SPAN_UNIT: list(SPAN_PLACES)}
        got = self.run_plants(SPAN_UNIT, spans, before=span, after=span, successor=SPAN_UNIT, **PROBE_PLANT)
        self.assertEqual(got["runs"][1]["at"], ["span_test.go:12"])  # the witness: inside the span, not at the unit
        self.caught_both_sides(got)

    def test_run_plants_credits_a_failure_on_a_later_line_of_the_units_statement(self):
        stmt = {"pkg": "p", "test": "TestStmt"}
        got = self.run_plants(STMT_UNIT, before=stmt, after=stmt, successor=STMT_UNIT, **PROBE_PLANT)
        self.assertEqual(got["runs"][0]["at"], ["stmt_test.go:10"])  # the witness: a later line, not the unit's
        self.caught_both_sides(got)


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

    def test_the_history_annotated_and_law_sets_match_as_git_pathspecs(self):
        cases = {
            "docs/sprints/s1-1c-13-design.md": (True, False, True),
            "docs/sprints/s1-1c-13-tests.json": (True, False, False),
            "docs/sprints/s1-1c-13-renames/TG-1.json": (True, False, False),
            "docs/sprints/decisions.md": (True, False, True),
            "docs/sprints/sprint-plan.md": (False, False, True),
            "docs/reviews/s1-1c-13/qa.md": (True, False, True),
            "docs/development/testing.md": (False, False, True),
            "docs/architecture/adr/ADR-0015-build-enforcement-hostile-gate.md": (False, True, True),
            "docs/architecture/ARCHITECTURE.md": (False, False, True),
            "gate/registry.json": (False, False, True),
            "gate/testtopics.json": (False, False, True),
            "tools/importcheck/rules.json": (False, False, True),
            "gate/nets.json": (False, False, False),
            "internal/runtime/breakit_test.go": (False, False, False),
        }
        for path, (history, annotated, law) in cases.items():
            with self.subTest(path=path):
                self.assertEqual(testledger.in_history(path), history)
                self.assertEqual(testledger.in_history(path), rename_map.in_history(path))
                self.assertEqual(testledger.in_annotated(path), annotated)
                self.assertEqual(testledger.is_law_path(path), law)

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
