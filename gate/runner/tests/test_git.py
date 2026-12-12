"""gate/runner/git.py: one temporary repository per test, isolated from the caller's git configuration.

Expected values are worked out by hand from git's documented output: `--numstat -z` records are
`added\\tremoved\\tpath\\0`; `--no-renames` reports a rename as a removal and an addition; a binary file's counts are
`-`, read as 0.
"""

import os
import subprocess
import tempfile
import unittest
from unittest import mock

from gate.runner import git
from gate.runner.tests import support
from gate.runner.tests.support import IDENTITY


class GitTest(support.GateTest):
    def commit(self, message: str) -> None:
        self.git("add", "-A")
        self.git(*IDENTITY, "commit", "-q", "-m", message)

    def main_then_change(self) -> None:
        self.git("checkout", "-q", "-b", "main")
        self.track("a.txt", "a1\na2\n")
        self.track("b.txt", "b1\n")
        self.commit("base")
        self.git("checkout", "-q", "-b", "change")


class MergeBase(GitTest):
    def test_the_merge_base_with_main(self):
        self.main_then_change()
        base = self.git("rev-parse", "HEAD").decode().strip()
        self.write("a.txt", "a1\na2\na3\n")
        self.commit("change")
        self.assertEqual(git.merge_base(cwd=self.repo), base)

    def test_no_main_is_empty_never_a_guess(self):
        self.git("checkout", "-q", "-b", "work")
        self.commit("only")
        self.assertEqual(git.merge_base(cwd=self.repo), "")

    def test_head_is_the_full_sha(self):
        self.main_then_change()
        want = self.git("rev-parse", "HEAD").decode().strip()
        self.assertEqual(git.head(cwd=self.repo), want)
        self.assertEqual(len(want), 40)


class Numstat(GitTest):
    def test_two_files_in_gits_path_order(self):
        self.main_then_change()
        base = git.head(cwd=self.repo)
        self.write("b.txt", "b1\nb2\nb3\n")
        self.write("a.txt", "a2\n")
        self.commit("change")
        got = git.numstat(base, git.head(cwd=self.repo), ["a.txt", "b.txt"], cwd=self.repo)
        self.assertEqual(got, [("a.txt", 0, 1), ("b.txt", 2, 0)])

    def test_a_rename_is_a_removal_and_an_addition(self):
        self.main_then_change()
        base = git.head(cwd=self.repo)
        self.git("mv", "a.txt", "c.txt")
        self.commit("rename")
        got = git.numstat(base, git.head(cwd=self.repo), ["a.txt", "c.txt"], cwd=self.repo)
        self.assertEqual(got, [("a.txt", 0, 2), ("c.txt", 2, 0)])

    def test_a_binary_file_counts_as_zero(self):
        self.main_then_change()
        base = git.head(cwd=self.repo)
        with open(os.path.join(self.repo, "bin.dat"), "wb") as f:
            f.write(b"\x00\x01\x02\xff")
        self.commit("binary")
        got = git.numstat(base, git.head(cwd=self.repo), ["bin.dat"], cwd=self.repo)
        self.assertEqual(got, [("bin.dat", 0, 0)])

    def test_a_prefix_path_covers_the_files_under_it(self):
        self.main_then_change()
        base = git.head(cwd=self.repo)
        self.write("d/x.txt", "x\n")
        self.commit("under d")
        self.assertEqual(git.numstat(base, git.head(cwd=self.repo), ["d/"], cwd=self.repo), [("d/x.txt", 1, 0)])


class ShowAndListing(GitTest):
    def test_show_reads_a_file_at_a_revision(self):
        self.main_then_change()
        base = git.head(cwd=self.repo)
        self.write("a.txt", "changed\n")
        self.commit("change")
        self.assertEqual(git.show(base, "a.txt", cwd=self.repo), "a1\na2\n")
        self.assertEqual(git.show(git.head(cwd=self.repo), "a.txt", cwd=self.repo), "changed\n")

    def test_show_of_an_absent_file_is_none(self):
        self.main_then_change()
        self.assertIsNone(git.show(git.head(cwd=self.repo), "nope.txt", cwd=self.repo))

    def test_ls_files_lists_tracked_files_and_a_prefix(self):
        self.main_then_change()
        self.track("d/x.txt", "x\n")
        self.assertEqual(git.ls_files(["a.txt"], cwd=self.repo), ["a.txt"])
        self.assertEqual(git.ls_files(["d/"], cwd=self.repo), ["d/x.txt"])
        self.assertEqual(git.ls_files(["nope.txt"], cwd=self.repo), [])


class ReadBlobs(GitTest):
    """`read_blobs` reads every file at a revision through one `git cat-file --batch`
    process, giving each path exactly what `show` gives — the text with undecodable bytes replaced, None when the
    path is absent there — so a row's git processes do not grow with the files it reads."""

    PATHS = ["a.txt", "b.txt", "with space.txt", "bytes.bin", "d/empty.txt", "d", "nope.txt"]

    def world(self) -> str:
        self.main_then_change()
        self.track("with space.txt", "spaced\n")
        self.track("d/empty.txt", "")
        with open(os.path.join(self.repo, "bytes.bin"), "wb") as f:
            f.write(b"ok \xff\xfe end\n\x00tail")
        self.commit("files")
        return git.head(cwd=self.repo)

    def test_each_path_reads_as_show_reads_it(self):
        rev = self.world()
        want = {p: git.show(rev, p, cwd=self.repo) for p in self.PATHS if p != "d"}
        got = git.read_blobs(rev, self.PATHS, cwd=self.repo)
        self.assertEqual(got.pop("d"), None)  # a directory is no file's text
        self.assertEqual(got, want)
        self.assertEqual((got["a.txt"], got["d/empty.txt"], got["nope.txt"]), ("a1\na2\n", "", None))

    def test_a_bad_revision_reads_none_for_every_path(self):
        self.world()
        self.assertEqual(git.read_blobs("0" * 40, ["a.txt", "b.txt"], cwd=self.repo), {"a.txt": None, "b.txt": None})

    def test_a_path_holding_a_newline_reads_as_show_reads_it(self):
        self.world()
        self.track("new\nline.txt", "x\n")
        self.commit("newline")
        got = git.read_blobs(git.head(cwd=self.repo), ["new\nline.txt", "a.txt"], cwd=self.repo)
        self.assertEqual(got, {"new\nline.txt": "x\n", "a.txt": "a1\na2\n"})

    def test_one_git_process_for_any_number_of_files(self):
        rev = self.world()
        counts = []
        for paths in (["a.txt"], self.PATHS):
            with mock.patch("subprocess.run", wraps=subprocess.run) as run:
                git.read_blobs(rev, paths, cwd=self.repo)
            counts.append(run.call_count)
        self.assertEqual(counts, [1, 1])

    def test_no_paths_starts_no_process(self):
        rev = self.world()
        with mock.patch("subprocess.run", wraps=subprocess.run) as run:
            self.assertEqual(git.read_blobs(rev, [], cwd=self.repo), {})
        self.assertEqual(run.call_count, 0)


class Dirty(GitTest):
    def test_a_clean_tree_is_zero(self):
        self.main_then_change()
        self.assertEqual(git.dirty(["a.txt", "b.txt"], cwd=self.repo), 0)

    def test_an_unstaged_and_a_staged_edit_count_two(self):
        self.main_then_change()
        self.write("a.txt", "edited\n")
        self.track("b.txt", "staged\n")
        self.assertEqual(git.dirty(["a.txt", "b.txt"], cwd=self.repo), 2)

    def test_an_edit_outside_the_paths_does_not_count(self):
        self.main_then_change()
        self.write("one.txt", "edited\n")
        self.assertEqual(git.dirty(["a.txt", "b.txt"], cwd=self.repo), 0)


class GrepAndTree(GitTest):
    """Exit 0 gives the paths without the `<rev>:` prefix, exit 1 gives [], any other
    exit is a GitError naming the command."""

    def world(self) -> str:
        self.main_then_change()
        self.track("internal/x/y.go", "package y\n\nvar _ = 1 //nolint:gosec // x\n")
        self.track("internal/x/z.go", "package y\n")
        self.track("gate/runner/z.py", "x = 1  # fmt: skip  # a reason\n")
        self.track("tools/allowlists/a.json", "{}\n")
        self.track("tools/allowlists/b.json", "{}\n")
        self.commit("files")
        return git.head(cwd=self.repo)

    def test_grep_files_strips_the_revision_prefix(self):
        rev = self.world()
        got = git.grep_files(rev, ["nolint", "fmt: skip"], ["*.go", "gate/"], cwd=self.repo)
        self.assertEqual(sorted(got), ["gate/runner/z.py", "internal/x/y.go"])
        self.assertEqual(sorted(git.grep_files("HEAD", ["nolint"], ["*.go"], cwd=self.repo)), ["internal/x/y.go"])

    def test_grep_files_with_no_match_is_empty(self):
        rev = self.world()
        self.assertEqual(git.grep_files(rev, ["no such text anywhere"], ["*.go"], cwd=self.repo), [])

    def test_grep_files_on_a_bad_revision_is_a_git_error_naming_the_command(self):
        self.world()
        with self.assertRaises(git.GitError) as caught:
            git.grep_files("no-such-rev", ["nolint"], ["*.go"], cwd=self.repo)
        self.assertIn("git grep", str(caught.exception))

    def test_ls_tree_lists_the_files_under_a_prefix(self):
        rev = self.world()
        self.assertEqual(
            sorted(git.ls_tree(rev, "tools/allowlists/", cwd=self.repo)),
            ["tools/allowlists/a.json", "tools/allowlists/b.json"],
        )

    def test_ls_tree_of_an_absent_prefix_is_empty(self):
        rev = self.world()
        self.assertEqual(git.ls_tree(rev, "nowhere/", cwd=self.repo), [])

    def test_ls_tree_on_a_bad_revision_is_a_git_error_naming_the_command(self):
        self.world()
        with self.assertRaises(git.GitError) as caught:
            git.ls_tree("no-such-rev", "tools/allowlists/", cwd=self.repo)
        self.assertIn("git ls-tree", str(caught.exception))


class GitFailures(GitTest):
    """A git command that exits outside its contract is a GitError naming the command and its exit code, never an
    empty answer that reads as "no files", "no changes" or a clean tree."""

    def outside(self) -> str:
        """A directory in no repository."""
        return tempfile.mkdtemp(dir=self.root)

    def test_numstat_against_an_unknown_revision_is_a_git_error(self):
        self.main_then_change()
        with self.assertRaisesRegex(git.GitError, r"^git diff failed \(exit \d+\)$"):
            git.numstat("0" * 40, git.head(cwd=self.repo), ["a.txt"], cwd=self.repo)

    def test_ls_files_outside_a_repository_is_a_git_error(self):
        with self.assertRaisesRegex(git.GitError, r"^git ls-files failed \(exit \d+\)$"):
            git.ls_files(["a.txt"], cwd=self.outside())

    def test_dirty_outside_a_repository_is_a_git_error(self):
        with self.assertRaisesRegex(git.GitError, r"^git status failed \(exit \d+\)$"):
            git.dirty(["a.txt"], cwd=self.outside())

    def test_head_of_a_repository_without_a_commit_is_a_git_error(self):
        with self.assertRaisesRegex(git.GitError, r"^git rev-parse failed \(exit \d+\)$"):
            git.head(cwd=self.repo)


class DirtyOnAStagedRename(support.GateTest):
    """git.dirty in a temporary repository on `main`."""

    def commit(self, message: str) -> None:
        self.git("add", "-A")
        self.git(*IDENTITY, "commit", "-q", "-m", message)

    def test_a_staged_rename_under_the_law_paths_is_one_edit(self):
        """The sixth line counts law files with uncommitted edits; `git status -z` reports a staged rename as two
        NUL records (new path, old path), and git.dirty counts the rename as one file."""
        self.git("checkout", "-q", "-b", "main")
        self.track("docs/a.md", "a\n")
        self.commit("main")
        self.git("mv", "docs/a.md", "docs/b.md")
        self.assertEqual(git.dirty(["docs/"], cwd=self.repo), 1)


if __name__ == "__main__":
    unittest.main()
