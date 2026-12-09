"""The hooks' own rules: the commit guard and the push plan."""

import unittest

from gate.hooks import pre_commit, pre_push

ZERO = "0" * 40
A, B, C = "a" * 40, "b" * 40, "c" * 40


class CommitGuard(unittest.TestCase):
    def test_a_staged_file_with_unstaged_changes_is_named(self):
        self.assertEqual(pre_commit.partly_staged_paths([b"a.go", b"b.go"], [b"b.go", b"c.go"]), ["b.go"])

    def test_no_path_both_staged_and_unstaged_is_named(self):
        self.assertEqual(pre_commit.partly_staged_paths([b"a.go"], [b"c.go"]), [])

    def test_the_refusal_lines_name_the_fix(self):
        self.assertEqual(
            pre_commit.refusal_lines(["b.go"]),
            ["b.go has unstaged changes: stage them or stash them, so the check sees what you commit"],
        )


class PlanPushChecks(unittest.TestCase):
    def plan_push_checks(self, lines, head=A, clean=True):
        return pre_push.plan_push_checks(lines, head=head, clean=clean, peel=lambda sha: sha)

    def test_a_clean_head_is_checked(self):
        self.assertEqual(self.plan_push_checks([f"refs/heads/m {A} refs/heads/m {B}"]), [("refs/heads/m", A, "check")])

    def test_a_deletion_is_skipped(self):
        self.assertEqual(self.plan_push_checks([f"(delete) {ZERO} refs/heads/m {B}"]), [])

    def test_two_refs_at_one_sha_check_once(self):
        got = self.plan_push_checks([f"refs/heads/m {A} refs/heads/m {B}", f"refs/heads/n {A} refs/heads/n {ZERO}"])
        self.assertEqual(got, [("refs/heads/m", A, "check")])

    def test_anything_but_a_clean_head_is_left_to_ci(self):
        self.assertEqual(self.plan_push_checks([f"refs/heads/o {C} refs/heads/o {B}"]), [("refs/heads/o", C, "ci")])
        self.assertEqual(
            self.plan_push_checks([f"refs/heads/m {A} refs/heads/m {B}"], clean=False), [("refs/heads/m", A, "ci")]
        )

    def test_a_tag_is_peeled_to_its_commit(self):
        got = pre_push.plan_push_checks(
            [f"refs/tags/v1 {C} refs/tags/v1 {ZERO}"], head=A, clean=True, peel=lambda sha: A
        )
        self.assertEqual(got, [("refs/tags/v1", A, "check")])


if __name__ == "__main__":
    unittest.main()
