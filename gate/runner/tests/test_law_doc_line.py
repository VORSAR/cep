"""`law.doc_line`, the line of a changed document: the headings its hunks sit under, of which it names three,
a heading inside a fence, and the hunks that change only a rule's marker, which it counts and does not name.

Every expected text is written by hand.

A doc line reads like `§5.2, §6.1, §9 (and 1 more)`. DocLineHeadingsAndMarkers asserts the headings part as the line's
start and `+<n> markers` by inclusion, so where `(and <k> more)` and `+<n> markers` sit relative to the flag is not
pinned. Its fixtures use whole-number headings only, not numbered sub-headings (`5.2 x` as `§5.2`).
"""

import unittest

from gate.runner import law

FLAG = "SPEC changed — owner decision required"
SECTIONS = "".join(f"## {n}. S{n}\n\nold {n}\n\n" for n in (5, 6, 9, 10))


class DocLine(unittest.TestCase):
    FLAG = "SPEC changed — owner decision required"
    SPEC = "# SPEC\n\n## 8. Other\n\ntext\n\n## 9. Canonical form\n\nold line\n\nmore\n"

    def test_a_change_under_a_numbered_heading(self):
        self.assertEqual(
            law.doc_line(self.SPEC, self.SPEC.replace("old line", "new line"), self.FLAG), "§9 — " + self.FLAG
        )

    def test_a_change_under_a_text_heading(self):
        adr = "# ADR\n\n## Decision\n\nwe do x\n"
        self.assertEqual(
            law.doc_line(adr, adr.replace("we do x", "we do y"), "an ADR changed — owner decision required"),
            "Decision — an ADR changed — owner decision required",
        )

    def test_two_hunks_under_two_headings_name_both(self):
        # the line names the first three distinct headings of the changed hunks, not only the first hunk's.
        new = self.SPEC.replace("text", "text changed").replace("more", "more changed")
        self.assertEqual(law.doc_line(self.SPEC, new, self.FLAG), "§8, §9 — " + self.FLAG)

    def test_no_heading_above_the_change(self):
        self.assertEqual(law.doc_line("a\nb\n", "a\nc\n", self.FLAG), self.FLAG)

    def test_a_pure_deletion_reads_the_old_text(self):
        self.assertEqual(law.doc_line(self.SPEC, self.SPEC.replace("\nmore\n", "\n"), self.FLAG), "§9 — " + self.FLAG)

    def test_added_and_removed_files(self):
        self.assertEqual(law.doc_line(None, self.SPEC, self.FLAG), "(file added) — " + self.FLAG)
        self.assertEqual(law.doc_line(self.SPEC, None, self.FLAG), "(file removed) — " + self.FLAG)

    def test_a_changed_heading_names_its_own_section(self):
        """The first changed line IS a heading: the block must name that section, not the one above it."""
        old = "# T\n\n## 1. A\nx\n\n## 2. B\ny\n"
        new = old.replace("## 2. B", "## 2. B (renamed)")
        self.assertEqual(law.doc_line(old, new, self.FLAG), f"§2 — {self.FLAG}")

    def test_a_new_section_appended_names_the_new_section(self):
        """A whole new section after the last one: the block must name the section it adds, not the last one."""
        old = "# T\n\n## 1. A\nx\n"
        new = old + "\n## 2. B\ny\n"
        self.assertEqual(law.doc_line(old, new, self.FLAG), f"§2 — {self.FLAG}")


class DocLineHeadingsAndMarkers(unittest.TestCase):
    def test_four_sections_name_three_and_one_more(self):
        new = SECTIONS
        for n in (5, 6, 9, 10):
            new = new.replace(f"old {n}\n", f"new {n}\n")
        got = law.doc_line(SECTIONS, new, FLAG)
        self.assertTrue(got.startswith("§5, §6, §9 (and 1 more)"), got)
        self.assertIn(FLAG, got)
        self.assertNotIn("first of", got)

    def test_two_hunks_under_one_heading_name_it_once(self):
        old = "## 8. Eight\n\na\n\nb\n\nc\n\nd\n"
        got = law.doc_line(old, old.replace("a\n", "A\n").replace("d\n", "D\n"), FLAG)
        self.assertEqual(got, "§8 — " + FLAG)

    def test_a_heading_inside_a_fence_is_not_a_heading(self):
        old = "## 7. Seven\n\n```\n# not a heading\n```\n\nold line\n"
        self.assertEqual(law.doc_line(old, old.replace("old line", "new line"), FLAG), "§7 — " + FLAG)

    def test_marker_only_hunks_are_counted_not_named(self):
        old = "## 3. Three\n\nrule one.\n\n## 4. Four\n\nrule two.\n\nrule three.\n"
        new = (
            old.replace("rule one.", "rule one, corrected.")
            .replace("rule two.", "rule two. <!--cep:s4-r2-->")
            .replace("rule three.", "rule three. <!--cep:s4-r3-->")
        )
        got = law.doc_line(old, new, FLAG)
        self.assertTrue(got.startswith("§3"), got)
        self.assertNotIn("§4", got)
        self.assertIn("+2 markers", got)

    def test_the_marker_regex(self):
        for text in ("<!--cep:s4-r2-->", "<!--cep-->", "<!--text-->"):
            with self.subTest(text=text):
                self.assertTrue(law.MARKER_COMMENT.search(f"a rule {text} here"))
        self.assertIsNone(law.MARKER_COMMENT.search("a rule <!-- a plain comment --> here"))


if __name__ == "__main__":
    unittest.main()
