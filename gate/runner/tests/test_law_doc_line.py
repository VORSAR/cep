"""`law.doc_line` over several changed hunks: the first three headings it names, a heading inside a fence, and the hunks
that change only a rule's marker, which it counts and does not name.

Every expected text is written by hand.

A doc line reads like `§5.2, §6.1, §9 (and 1 more)`: the headings part is asserted as the line's start and
`+<n> markers` by inclusion, so where `(and <k> more)` and `+<n> markers` sit relative to the flag is not pinned.
These fixtures use whole-number headings only, not numbered sub-headings (`5.2 x` as `§5.2`).
"""

import unittest

from gate.runner import law

FLAG = "SPEC changed — owner decision required"
SECTIONS = "".join(f"## {n}. S{n}\n\nold {n}\n\n" for n in (5, 6, 9, 10))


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
