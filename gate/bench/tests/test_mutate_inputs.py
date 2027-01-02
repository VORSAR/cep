"""mutate.py, what a run is given: the refusals before any build, a --patch diff and where its hunks place, a plant gone
stale, the changes rule shared with the working-tree reader, the forms a plant and a target take, a batch file and
its counts, and the package rule.

The fixture Go module and MutateToolTest, the repository each test owns, are support.py's.
"""

import contextlib
import json
import os
import subprocess
import tempfile
import unittest
from unittest import mock

from gate.bench import mutate
from gate.bench.tests import support
from gate.bench.tests.support import BROKEN, CAUGHT, FIND, IGNORED, NEG, SEP_COMMENT, SOURCE, TAIL, MutateToolTest


class Refusals(MutateToolTest):
    """Refused with exit 2 before any go command: a fake go on PATH records every call."""

    def test_witness_the_fake_go_records_a_call(self):
        code, out = self.mutate(
            "--file", "m/m.go", "--find", FIND, "--replace", CAUGHT, "--test", "TestAdd", env=self.fake_env
        )
        self.assertEqual(code, 1, out)  # the fake prints nothing: invalid
        self.assertTrue(os.path.exists(self.log), out)

    def test_a_find_occurring_twice_is_refused(self):
        out = self.refused("--file", "m/m.go", "--find", "int", "--replace", "uint", "--test", "TestAdd")
        self.assertIn("occurs 2 times", out)  # `b int) int`

    def test_an_absent_find_is_refused(self):
        out = self.refused("--file", "m/m.go", "--find", "return a * b", "--replace", "x", "--test", "TestAdd")
        self.assertIn("occurs 0 times", out)

    def test_a_dirty_file_is_refused(self):
        with open(self.tracked, "a", encoding="utf-8") as f:
            f.write("// dirty\n")
        with open(self.tracked, "rb") as f:
            dirty = f.read()
        self.addCleanup(self.restore, "m/m.go")
        mtime = os.stat(self.tracked).st_mtime_ns
        out = self.refused("--file", "m/m.go", "--find", FIND, "--replace", CAUGHT, "--test", "TestAdd")
        self.assertIn("differs from HEAD", out)
        with open(self.tracked, "rb") as f:
            self.assertEqual(f.read(), dirty)
        self.assertEqual(os.stat(self.tracked).st_mtime_ns, mtime)

    def test_an_untracked_file_is_refused(self):
        support.write(self.repo, {"m/u.go": "package m\n\nfunc U() int { return 1 }\n"})
        out = self.refused("--file", "m/u.go", "--find", "return 1", "--replace", "return 2", "--test", "TestAdd")
        self.assertIn("not tracked", out)

    def test_a_subtest_name_is_refused(self):
        out = self.refused("--file", "m/m.go", "--find", FIND, "--replace", CAUGHT, "--test", "TestAdd/sub")
        self.assertIn("TestAdd/sub", out)

    def test_a_pkg_that_is_not_a_tracked_directory_is_refused(self):
        for pkg, reason in (("nope", "not a directory"), ("../m", "repo-relative"), ("/abs", "repo-relative")):
            with self.subTest(pkg=pkg):
                out = self.refused(
                    "--file", "m/m.go", "--find", FIND, "--replace", CAUGHT, "--test", "TestAdd", "--pkg", pkg
                )
                self.assertIn(reason, out)

    def test_help_prints_the_usage_and_exits_0_before_any_go_command(self):
        code, out = self.mutate("--help", env=self.fake_env)
        self.assertEqual(code, 0, out)
        self.assertTrue(out.startswith("usage: gate/bench/mutate.py "), out)
        self.assertNotIn("error:", out)
        self.assertFalse(os.path.exists(self.log), "a go command ran")

    def test_a_batch_entry_with_an_extra_key_is_refused_before_any_build(self):
        good = {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestAdd"}
        path = os.path.join(self.tmp, "batch.json")
        with open(path, "w", encoding="utf-8") as f:
            json.dump([good, {**good, "extra": 1}], f)
        out = self.refused("--batch", path)
        self.assertIn("entry 2", out)

    def test_an_unknown_key_or_an_expect_key_in_a_plain_batch_is_refused(self):
        head = self.git("rev-parse", "HEAD")
        plant = {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestAdd"}
        sides = {"id": "A", "old_rev": head, "new_rev": head, "expect": {"old": "red", "new": "red"}}
        cases = (
            ("bogus", "--expect", {**plant, **sides, "bogus": "x"}, "unknown keys ['bogus']"),
            ("old_rev in a plain batch", "--batch", {**plant, "old_rev": head}, "an --expect key in a plain batch"),
            ("find with patch", "--batch", {**plant, "patch": NEG_PATCH}, "patch: not both"),
            ("test with py", "--batch", {**plant, "py": "pkg.tests.Calc"}, "test or py: not both"),
            ("control with find", "--expect", {**plant, **sides, "control": True}, "a control entry has no mutation"),
        )
        for name, mode, spec, fragment in cases:
            with self.subTest(name):
                out = self.refused(mode, self.write_batch(spec))
                self.assertIn(fragment, out.splitlines()[-1])
        with self.subTest("a timeout key in an --expect batch is accepted"):
            code, out = self.mutate(
                "--expect", self.write_batch({**plant, **sides, "timeout": "30s"}), env=self.fake_env
            )
            self.assertEqual(code, 1, out)  # the fake go prints nothing: invalid, off its expectation
            self.assertNotIn("error: refused", out)

    def test_a_bad_entry_timeout_is_refused_before_any_build(self):
        # No subTest: each failing subTest is a failure of its own, and --py's red is exactly one.
        for value in ("0s", "soon", -1, True):
            out = self.refused(
                "--batch",
                self.write_batch(
                    {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestAdd", "timeout": value}
                ),
            )
            self.assertIn(f"timeout {value!r} ", out.splitlines()[-1], value)

    def test_a_plant_that_changes_nothing_is_refused_before_any_build(self):
        # No subTest: a plant reading every case wrong must stop this test at its first case (--py's one failure).
        context_only = "--- a/m/n.go\n+++ b/m/n.go\n@@ -7,3 +7,3 @@\n func Neg(a int) int {\n \treturn -a\n }\n"
        cases = (
            (["--file", "m/m.go", "--find", FIND, "--replace", FIND], "find equals replace"),
            (["--patch", self.write_patch(context_only)], "a hunk of m/n.go has the same old and new lines"),
        )
        for argv, reason in cases:
            out = self.refused(*argv, "--test", "TestAdd")
            self.assertEqual(out.splitlines()[-1], f"error: refused: a plant that changes nothing: {reason}", out)

    def test_hunks_that_cancel_out_are_refused_before_any_build(self):
        cancel = (
            "--- a/m/n.go\n+++ b/m/n.go\n@@ -4 +4 @@\n-\treturn a * b\n+\treturn a / b\n"
            "@@ -4 +4 @@\n-\treturn a / b\n+\treturn a * b\n"
        )
        good = {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestAdd"}
        out = self.refused("--batch", self.write_batch(good, {"patch": cancel, "test": "TestNeg"}))
        self.assertEqual(
            out.splitlines()[-1],
            "error: refused: batch entry 2: a plant that changes nothing: m/n.go's hunks cancel out",
        )

    def test_a_file_that_is_a_directory_is_refused_before_any_build(self):
        # No subTest: a plant reading every case wrong must stop this test at its first case (--py's one failure).
        head = self.git("rev-parse", "HEAD")
        plant = {"file": "m", "find": "x", "replace": "y", "test": "TestAdd", "pkg": "m"}
        sides = {"id": "A", "old_rev": head, "new_rev": head, "expect": {"old": "red", "new": "red"}}
        cases = (
            (["--file", "m", "--find", "x", "--replace", "y", "--test", "TestAdd", "--pkg", "m"], ""),
            (["--batch", self.write_batch(plant)], "batch entry 1: "),
            (["--expect", self.write_batch({**plant, **sides})], "batch entry 1: "),
        )
        for argv, where in cases:
            out = self.refused(*argv)
            self.assertEqual(out.splitlines()[-1], f"error: refused: {where}--file m is not a regular file", out)

    def test_a_timeout_is_read_as_time_parseduration_reads_it(self):
        """go1.27.4's time.ParseDuration, run on the pinned go: 0.5ns0.5ns -> 0, 0.9ns -> 0, 1.5ns -> 1,
        0.000000001s -> 1, 1h0.5ns -> 3600000000000 (each part's fraction truncated to whole nanoseconds); go test
        reads 0 as no timeout."""
        plant = {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestAdd"}
        for value in ("0.5ns0.5ns", "0.9ns"):  # No subTest (as above).
            out = self.refused("--batch", self.write_batch({**plant, "timeout": value}))
            self.assertEqual(out.splitlines()[-1], f"error: refused: batch entry 1: timeout {value!r} is not positive")
        with contextlib.suppress(FileNotFoundError):
            os.remove(self.log)
        kept = ("1.5ns", "0.000000001s", "1h0.5ns")
        code, out = self.mutate(
            "--batch", self.write_batch(*({**plant, "timeout": value} for value in kept)), env=self.fake_env
        )
        self.assertEqual(code, 1, out)  # the fake go test prints nothing: invalid, three times
        with open(self.log, encoding="utf-8") as f:
            tests = [line.split() for line in f if line.split()[1] == "test"]
        self.assertEqual([argv[argv.index("-timeout") + 1] for argv in tests], list(kept), out)

    def test_an_entry_timeout_go_cannot_read_is_refused_naming_the_batch_key(self):
        # No subTest (as above). Go's time.Duration holds at most 2**63 - 1 ns, about 2562047.788h.
        longest = "is longer than Go's longest duration, about 2562047h"
        cases = (
            ("0s", "timeout '0s' is not positive"),
            ("2562048h", f"timeout '2562048h' {longest}"),
            (10**30, f"timeout '1000000000000000000000000000000s' {longest}"),
            (1e20, f"timeout '100000000000000000000s' {longest}"),
            (float("inf"), "timeout inf is not a Go duration or positive seconds"),
            (float("nan"), "timeout nan is not a Go duration or positive seconds"),
        )
        plant = {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestAdd"}
        for value, reason in cases:
            out = self.refused("--batch", self.write_batch({**plant, "timeout": value}))
            self.assertEqual(out.splitlines()[-1], f"error: refused: batch entry 1: {reason}", out)

    def test_a_numeric_entry_timeout_is_written_as_a_go_duration_without_an_exponent(self):
        plant = {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestAdd"}
        with contextlib.suppress(FileNotFoundError):
            os.remove(self.log)
        path = self.write_batch({**plant, "timeout": 0.00001}, {**plant, "timeout": "2562047h"})
        code, out = self.mutate("--batch", path, env=self.fake_env)
        self.assertEqual(code, 1, out)  # the fake go test prints nothing: invalid, twice
        self.assertIn("timeout: 0.00001s\n", out)
        self.assertIn("timeout: 2562047h\n", out)
        with open(self.log, encoding="utf-8") as f:
            tests = [line.split() for line in f if line.split()[1] == "test"]
        self.assertEqual([argv[argv.index("-timeout") + 1] for argv in tests], ["0.00001s", "2562047h"], out)

    def test_an_id_that_is_not_one_token_or_a_note_holding_a_line_break_is_refused_before_any_build(self):
        # No subTest (as above).
        head = self.git("rev-parse", "HEAD")
        plant = {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestAdd"}
        sides = {"old_rev": head, "new_rev": head, "expect": {"old": "red", "new": "red"}}
        forged = "x\nexpect: 9 entries, 9 as expected; differing: none"
        cases = (
            ("--batch", {**plant, "id": "a b"}, "id 'a b' is not one printable token"),
            ("--batch", {**plant, "id": ""}, "id '' is not one printable token"),
            ("--expect", {**plant, **sides, "id": forged}, f"id {forged!r} is not one printable token"),
            ("--batch", {**plant, "note": "one\ntwo"}, "note 'one\\ntwo' holds a control character or a line break"),
            (
                "--batch",
                {**plant, "note": "one\u2028two"},
                "note 'one\\u2028two' holds a control character or a line break",
            ),
        )
        for mode, spec, reason in cases:
            out = self.refused(mode, self.write_batch(spec))
            self.assertEqual(out.splitlines()[-1], f"error: refused: batch entry 1: {reason}", out)

    def test_a_subtest_with_a_cpu_list_is_refused_before_any_build(self):
        argv = ("--file", "m/m.go", "--find", FIND, "--replace", CAUGHT, "--test", "TestTable", "--subtest", "F3")
        out = self.refused(*argv, "--cpu", "1,2")
        self.assertEqual(
            out.splitlines()[-1], "error: refused: a subtest with --cpu 1,2: go test runs it once per value"
        )
        code, out = self.mutate(*argv, "--cpu", "2", env=self.fake_env)
        self.assertEqual(code, 1, out)  # one value: the fake go ran, printed nothing, invalid


TWO_HUNKS = """\
--- a/m/n.go
+++ b/m/n.go
@@ -4 +4 @@
-\treturn a * b
+\treturn a / b
@@ -8 +8 @@
-\treturn -a
+\treturn a
"""

NEG_PATCH = """\
--- a/m/n.go
+++ b/m/n.go
@@ -7,3 +7,3 @@
 func Neg(a int) int {
-\treturn -a
+\treturn a
 }
"""


class Patch(MutateToolTest):
    """--patch: a unified diff, each hunk placed by its old lines occurring exactly once in HEAD's file."""

    def test_a_two_hunk_patch_applies_each_hunk_once(self):
        code, out = self.mutate("--patch", self.write_patch(TWO_HUNKS), "--test", "TestNeg")
        self.assertEqual(code, 0, out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)
        self.assertIn("-\treturn a * b\n+\treturn a / b\n", out)  # both hunks in the printed diff
        self.assertIn("-\treturn -a\n+\treturn a\n", out)
        self.assertIn("package: ./m", out)

    def test_a_patch_from_git_diff_output_applies(self):
        clone = os.path.join(self.tmp, "clone")
        subprocess.run(
            ["git", "clone", "-q", self.repo, clone], env=self.env, check=True, capture_output=True, timeout=60
        )
        neg = os.path.join(clone, "m", "n.go")
        with open(neg, encoding="utf-8") as f:
            text = f.read()
        self.assertEqual(text.count("\treturn -a\n"), 1)
        with open(neg, "w", encoding="utf-8") as f:
            f.write(text.replace("\treturn -a\n", "\treturn a\n"))
        done = subprocess.run(
            ["git", "-C", clone, "diff", "--no-color"], env=self.env, check=True, capture_output=True, timeout=60
        )
        diff = done.stdout.decode()
        lines = diff.splitlines()
        self.assertEqual(lines[0], "diff --git a/m/n.go b/m/n.go", diff)  # git's own headers, each witnessed first
        self.assertTrue(lines[1].startswith("index "), diff)
        self.assertEqual(lines[2:4], ["--- a/m/n.go", "+++ b/m/n.go"], diff)
        self.assertRegex(lines[4], r"^@@ -\d+,\d+ \+\d+,\d+ @@ func ", diff)
        code, out = self.mutate("--patch", self.write_patch(diff), "--test", "TestNeg")
        self.assertEqual(code, 0, out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)

    def test_a_hunk_line_without_its_newline_is_refused_before_any_build(self):
        # git apply --check calls it a corrupt patch; read as it stands, "\treturn a" took the next line's "}".
        out = self.refused("--patch", self.write_patch(NEG_PATCH.removesuffix(" }\n") + " }"), "--test", "TestNeg")
        self.assertIn("a hunk line without its newline", out.splitlines()[-1])

    def test_a_crlf_patch_is_refused_before_any_build(self):
        out = self.refused("--patch", self.write_patch(NEG_PATCH.replace("\n", "\r\n")), "--test", "TestNeg")
        self.assertIn("CRLF", out.splitlines()[-1])

    def test_a_context_line_holding_a_form_feed_or_a_line_separator_applies(self):
        patch = (
            f"--- a/m/sep.go\n+++ b/m/sep.go\n@@ -3,4 +3,4 @@\n {SEP_COMMENT}\n func Sep(a int) int {{\n"
            "-\treturn a + 1\n+\treturn a + 2\n }\n"
        )
        code, out = self.mutate("--patch", self.write_patch(patch), "--test", "TestSep")
        self.assertEqual(code, 0, out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)

    def test_a_hunk_matching_only_inside_a_line_is_refused_before_any_build(self):
        inside = "--- a/m/m.go\n+++ b/m/m.go\n@@ -4 +4 @@\n-a + b\n+a - b\n"  # m.go's line is "\treturn a + b"
        out = self.refused("--patch", self.write_patch(inside), "--test", "TestAdd")
        self.assertEqual(out.splitlines()[-1], "error: refused: a hunk of m/m.go occurs 0 times, not exactly once")

    def test_a_git_diff_hunk_whose_old_line_also_ends_another_line_applies(self):
        clone = os.path.join(self.tmp, "clone")
        subprocess.run(
            ["git", "clone", "-q", self.repo, clone], env=self.env, check=True, capture_output=True, timeout=60
        )
        support.write(
            clone,
            {
                "m/tail.go": TAIL.replace(
                    "func Neg2(a int) int {\n\treturn -a\n", "func Neg2(a int) int {\n\treturn a\n"
                )
            },
        )
        done = subprocess.run(
            ["git", "-C", clone, "diff", "--no-color", "-U0"], env=self.env, check=True, capture_output=True, timeout=60
        )
        diff = done.stdout.decode()
        self.assertIn("\n-\treturn -a\n+\treturn a\n", diff)  # zero context: the old block is "\treturn -a\n" alone
        self.assertEqual(TAIL.count("\treturn -a\n"), 2)  # Neg2's line, and the tail of Abs's "\t\treturn -a"
        code, out = self.mutate("--patch", self.write_patch(diff), "--test", "TestNeg2")
        self.assertEqual(code, 0, out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)

    def test_a_hunk_matching_twice_or_never_or_a_dirty_file_or_a_bad_header_is_refused_before_any_build(self):
        hunk = "--- a/m/n.go\n+++ b/m/n.go\n@@ -1 +1 @@\n-{old}\n+{new}\n"
        cases = (
            ("twice", hunk.format(old="\treturn a + a", new="\treturn a - a"), "occurs 2 times"),
            ("never", hunk.format(old="\treturn a % b", new="\treturn a"), "occurs 0 times"),
            ("dirty", NEG_PATCH, "differs from HEAD"),
            ("count", NEG_PATCH.replace("@@ -7,3 +7,3 @@", "@@ -7,4 +7,4 @@"), "shorter than its header"),
            ("paths", NEG_PATCH.replace("+++ b/m/n.go", "+++ b/m/m.go"), "name different files"),
        )
        for name, text, reason in cases:
            with self.subTest(name):
                if name == "dirty":
                    self.addCleanup(self.restore, "m/n.go")
                    with open(os.path.join(self.repo, "m", "n.go"), "a", encoding="utf-8") as f:
                        f.write("// dirty\n")
                out = self.refused("--patch", self.write_patch(text), "--test", "TestNeg")
                self.assertIn(reason, out)


class Stale(MutateToolTest):
    """The eight refusals that name a net gone stale (its file, find text, hunk, package or build no longer holds the
    plant) raise mutate.Stale, a Refused, with the message unchanged."""

    def test_each_stale_refusal_is_typed(self):
        head = self.git("rev-parse", "HEAD").strip()
        spec = {"file": "m/m.go", "find": FIND, "replace": "x", "test": "TestAdd", "pkg": "nope"}
        ignored = mutate.Entry(
            id="",
            changes=(mutate.Change("m/ignored.go", IGNORED, IGNORED + "// planted\n"),),
            old=mutate.Target(test="TestAdd"),
            new=mutate.Target(test="TestAdd"),
            pkg="m",
            note="",
            timeout="1m",
        )

        def compiled() -> None:
            with mutate.Worktrees() as trees:
                mutate.check_compiled([ignored], False, trees, head, False)

        sites = (
            (
                "apply",
                lambda: mutate.apply("m/m.go", "x\nx\n", [("x\n", "y\n")]),
                "a hunk of m/m.go occurs 2 times, not exactly once",
            ),
            (
                "base_text gone at rev",
                lambda: mutate.base_text("m/gone.go", head),
                f"m/gone.go does not exist at {head[:12]}",
            ),
            (
                "base_text not a blob at rev",
                lambda: mutate.base_text("m", head, "--file m"),
                "--file m is not a regular file",
            ),
            ("base_text untracked", lambda: mutate.base_text("m/untracked.go"), "m/untracked.go is not tracked"),
            (
                "base_text not a file at HEAD",
                lambda: mutate.base_text("m", None, "--file m"),
                "--file m is not a regular file",
            ),
            (
                "changes_of find count",
                lambda: mutate.changes_of({"file": "m/m.go", "find": "int", "replace": "x"}),
                "--find occurs 2 times in m/m.go, not exactly once",
            ),
            ("entry pkg", lambda: mutate.entry(spec, "1m"), "--pkg 'nope' is not a directory holding tracked files"),
            ("check_compiled", compiled, "m/ignored.go is not compiled by ./m's test build"),
        )
        with contextlib.chdir(self.repo):
            for name, call, message in sites:
                with self.subTest(site=name):
                    with self.assertRaises(mutate.Stale) as caught:
                        call()
                    self.assertEqual(str(caught.exception), message)
                    self.assertIsInstance(caught.exception, mutate.Refused)


def _worktree_read(path: str, label: str) -> str:
    """A test-local reader of the working tree: the file's bytes, decoded as UTF-8 with surrogateescape."""
    with open(path, "rb") as f:
        return f.read().decode("utf-8", errors="surrogateescape")


TWO_FILES = """\
--- a/m/m.go
+++ b/m/m.go
@@ -4 +4 @@
-\treturn a + b
+\treturn a - b
--- a/m/n.go
+++ b/m/n.go
@@ -8 +8 @@
-\treturn -a
+\treturn a
"""


class ChangesFrom(MutateToolTest):
    """changes_from(spec, read): one pure rule for a plant's changes; the nightly reads at HEAD, the PR check reads
    the working tree, and both give the same changes or the same refusal."""

    def test_a_find_net_reads_the_same_through_both_readers(self):
        spec = {"file": "m/m.go", "find": FIND, "replace": "return a - b"}
        want = (mutate.Change("m/m.go", SOURCE, SOURCE.replace(FIND, "return a - b")),)
        with contextlib.chdir(self.repo):
            self.assertEqual(mutate.changes_of(spec), want)
            self.assertEqual(mutate.changes_from(spec, _worktree_read), want)

    def test_a_two_file_patch_reads_the_same_through_both_readers(self):
        spec = {"patch": TWO_FILES}
        want = (
            mutate.Change("m/m.go", SOURCE, SOURCE.replace("\treturn a + b\n", "\treturn a - b\n")),
            mutate.Change("m/n.go", NEG, NEG.replace("\treturn -a\n", "\treturn a\n")),
        )
        with contextlib.chdir(self.repo):
            self.assertEqual(mutate.changes_of(spec), want)
            self.assertEqual(mutate.changes_from(spec, _worktree_read), want)

    def test_a_cancelling_patch_is_refused_alike_through_both_readers(self):
        spec = {
            "patch": (
                "--- a/m/n.go\n+++ b/m/n.go\n@@ -4 +4 @@\n-\treturn a * b\n+\treturn a / b\n"
                "@@ -4 +4 @@\n-\treturn a / b\n+\treturn a * b\n"
            )
        }
        message = "a plant that changes nothing: m/n.go's hunks cancel out"
        with contextlib.chdir(self.repo):
            for name, call in (
                ("changes_of", lambda: mutate.changes_of(spec)),
                ("changes_from", lambda: mutate.changes_from(spec, _worktree_read)),
            ):
                with self.subTest(reader=name):
                    with self.assertRaises(mutate.Refused) as caught:
                        call()
                    self.assertEqual(str(caught.exception), message)

    def test_changes_from_runs_no_git_and_opens_no_file(self):
        files = {"x.go": "f(a + b)\n", "y.go": "g()\n"}
        reads: list[tuple[str, str]] = []

        def read(path: str, label: str) -> str:
            reads.append((path, label))
            return files[path]

        patch = "--- a/y.go\n+++ b/y.go\n@@ -1 +1 @@\n-g()\n+h()\n"
        with tempfile.TemporaryDirectory() as bare, contextlib.chdir(bare):
            self.assertEqual(os.listdir(bare), [])  # no .git, no x.go or y.go: git or open would refuse here
            found = mutate.changes_from({"file": "x.go", "find": "a + b", "replace": "a - b"}, read)
            self.assertEqual(found, (mutate.Change("x.go", "f(a + b)\n", "f(a - b)\n"),))
            self.assertEqual(mutate.changes_from({"patch": patch}, read), (mutate.Change("y.go", "g()\n", "h()\n"),))
            self.assertEqual(os.listdir(bare), [])
        self.assertEqual(reads, [("x.go", "--file x.go"), ("y.go", "")])

    def test_a_readers_stale_refusal_passes_through_unchanged(self):
        stale = mutate.Stale("x is not tracked")

        def read(path: str, label: str) -> str:
            raise stale

        with self.assertRaises(mutate.Stale) as caught:
            mutate.changes_from({"file": "x", "find": "a", "replace": "b"}, read)
        self.assertIs(caught.exception, stale)
        self.assertEqual(str(caught.exception), "x is not tracked")


class Forms(MutateToolTest):
    """Each mode's required keys: one mutation form (file, find and replace, or patch) and one target (test or py)."""

    def batch(self, *entries: dict[str, object]) -> str:
        """The entries in a batch file of their own (a name no other call of this test reuses)."""
        fd, path = tempfile.mkstemp(suffix=".json", dir=self.tmp)
        os.close(fd)
        with open(path, "w", encoding="utf-8") as f:
            json.dump(list(entries), f)
        return path

    def test_a_mutation_or_a_target_given_twice_or_in_part_is_refused_before_any_build(self):
        good = {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestAdd"}
        patch = self.write_patch(NEG_PATCH)
        cases = (
            ("find with patch", ["--batch", self.batch({**good, "patch": NEG_PATCH})], "patch: not both"),
            (
                "no replace",
                ["--batch", self.batch({"file": "m/m.go", "find": FIND, "test": "TestAdd"})],
                "missing replace",
            ),
            ("test with py", ["--batch", self.batch({**good, "py": "pkg.tests.Calc"})], "test or py: not both"),
            ("neither target", ["--file", "m/m.go", "--find", FIND, "--replace", CAUGHT], "neither is given"),
            ("pkg with py", ["--patch", patch, "--py", "a.b", "--pkg", "m"], "not with py"),
            ("race with py", ["--patch", patch, "--py", "a.b", "--race"], "--race and --cpu"),
            ("patch with file", ["--patch", patch, "--file", "m/m.go", "--test", "TestNeg"], "not both"),
            ("a one-part py id", ["--patch", patch, "--py", "calc"], "'calc' is not a dotted unittest id"),
            ("a bad py id part", ["--patch", patch, "--py", "pkg.1x"], "'pkg.1x' is not a dotted unittest id"),
            (
                "an absolute patch path",
                [
                    "--patch",
                    self.write_patch(NEG_PATCH.replace("a/m/", "/m/").replace("b/m/", "/m/")),
                    "--test",
                    "TestNeg",
                ],
                "repo-relative",
            ),
            (
                "a new file",
                [
                    "--patch",
                    self.write_patch("--- /dev/null\n+++ b/m/x.go\n@@ -0,0 +1 @@\n+package m\n"),
                    "--test",
                    "TestNeg",
                ],
                "in place",
            ),
        )
        for name, argv, fragment in cases:
            with self.subTest(name):
                out = self.refused(*argv)
                self.assertIn(fragment, out.splitlines()[-1])

    def test_a_batch_patch_entry_holds_the_diff_text_and_a_go_entry_reads_red(self):
        code, out = self.mutate("--batch", self.batch({"patch": NEG_PATCH, "test": "TestNeg"}))
        self.assertEqual(code, 0, out)
        self.assertIn("entry 1: red", out)
        self.assertEqual(out.splitlines()[-1], "counts: red 1, green 0, timeout 0, invalid 0", out)


class Batch(MutateToolTest):
    def test_an_entry_timeout_replaces_the_runs_timeout_for_that_entry(self):
        hang = {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestHang"}
        code, out = self.mutate(
            "--batch", self.write_batch({**hang, "timeout": "2s"}, {**hang, "timeout": 3}), "--timeout", "5s"
        )
        self.assertIn("timeout: 2s", out)
        self.assertIn("timeout: 3s", out)
        self.assertNotIn("timeout: 5s", out)
        self.assertIn("entry 1: timeout", out)
        self.assertIn("entry 2: timeout", out)
        self.assertEqual(code, 1, out)

    def test_a_batch_counts_each_outcome_and_exits_1_unless_every_entry_is_red(self):
        path = os.path.join(self.tmp, "batch.json")
        entries = [
            {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestAdd", "note": "sum caught"},
            {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestWeak", "note": "zero misses it"},
            {"file": "m/m.go", "find": FIND, "replace": BROKEN, "test": "TestAdd"},
        ]
        with open(path, "w", encoding="utf-8") as f:
            json.dump(entries, f)
        code, out = self.mutate("--batch", path)
        self.assertEqual(code, 1, out)
        self.assertIn("entry 1: red", out)
        self.assertIn("entry 2: green", out)
        self.assertIn("entry 3: invalid", out)
        self.assertIn("note: zero misses it", out)
        self.assertEqual(out.splitlines()[-1], "counts: red 1, green 1, timeout 0, invalid 1", out)


TWO_FILE_PATCH = "--- a/q/r/s.go\n+++ b/q/r/s.go\n@@ -1 +1 @@\n-a\n+b\n--- a/t.go\n+++ b/t.go\n@@ -1 +1 @@\n-c\n+d\n"


class PkgOf(unittest.TestCase):
    """pkg_of is entry's package rule: pkg without its leading ./, else the first file's directory."""

    def test_the_package_rule(self):
        cases = (
            ({"file": "x/y.go", "find": "a", "replace": "b", "pkg": "./a/b"}, "a/b"),
            ({"file": "x/y.go", "find": "a", "replace": "b", "pkg": "././a"}, "a"),
            ({"file": "x/y.go", "find": "a", "replace": "b"}, "x"),
            ({"file": "root.go", "find": "a", "replace": "b"}, "."),
            ({"patch": TWO_FILE_PATCH}, "q/r"),
            ({"py": "pkg.tests.test_calc.Calc.test_add", "file": "pkg/calc.py", "find": "a", "replace": "b"}, None),
        )
        for spec, want in cases:
            with self.subTest(spec=spec):
                self.assertEqual(mutate.pkg_of(spec), want)

    def test_entry_takes_its_derived_package_from_pkg_of(self):
        # One rule: entry's package is pkg_of's, so a second copy of the rule in entry cannot drift from it.
        with tempfile.TemporaryDirectory() as tmp:
            env = support.git_env()
            support.write(tmp, {"x/y.go": "package x\nconst A = 1\n", "root.go": "package w\nconst B = 1\n"})
            support.git(tmp, env, "init", "-q")
            support.git(tmp, env, "add", "-A")
            support.git(tmp, env, "commit", "-q", "-m", "c")
            specs = (
                {"file": "x/y.go", "find": "A = 1", "replace": "A = 2", "test": "TestX"},
                {"file": "root.go", "find": "B = 1", "replace": "B = 2", "test": "TestX"},
                {"file": "x/y.go", "find": "A = 1", "replace": "A = 2", "test": "TestX", "pkg": "./x"},
            )
            with contextlib.chdir(tmp):
                for spec in specs:
                    with self.subTest(spec=spec):
                        self.assertEqual(mutate.entry(spec, "10s").pkg, mutate.pkg_of(spec))
                derived = specs[0]
                with mock.patch.object(mutate, "pkg_of", return_value="elsewhere"):
                    self.assertEqual(mutate.entry(derived, "10s").pkg, "elsewhere")


if __name__ == "__main__":
    unittest.main()
