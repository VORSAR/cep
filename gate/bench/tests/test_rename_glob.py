"""The Python proof's glob name matcher (decisions.md, S1.1c-12's PR 1 review, answer 5): Go path.Match's results
for '*', '?', '[...]', '[^...]' and '\\' escapes ('!' no negation; a malformed pattern matches no name), read from
the table both proofs share. Expected values written by hand from path.Match's rules."""

import json
import pathlib
import unittest

from gate.bench import rename_glob

NAME_PATTERNS = pathlib.Path(__file__).parent / "testdata" / "renamecheck" / "name_patterns.json"


class NamePatternTable(unittest.TestCase):
    def test_shared_table_rows_agree_with_path_match(self) -> None:
        table = json.loads(NAME_PATTERNS.read_text(encoding="utf-8"))
        self.assertEqual(len(table["cases"]), 21)
        for case in table["cases"]:
            with self.subTest(pattern=case["pattern"], old=case["old"], new=case["new"]):
                got = rename_glob.pattern_match_differs(case["pattern"], case["old"], case["new"])
                self.assertEqual(got, case["want"])


class NameMatches(unittest.TestCase):
    def test_matches_and_misses(self) -> None:
        cases = [
            ("*_out.py", "zz_out.py", True),
            ("*_out.py", "zz_handoff.py", False),
            ("*", "a/b", False),  # '*' never crosses '/'
            ("?", "/", False),
            ("[!a]", "!", True),  # '!' is a member, not a negation
            ("[!a]", "b", False),
            ("[^a]", "b", True),
            ("[a-c]x", "bx", True),
            ("[\\]]", "]", True),
            ("\\", "\\", False),  # a trailing escape is malformed
            ("a[", "a", False),
            ("[]a]", "]", False),  # an empty class is malformed
            ("*[", "x", False),  # malformed after a failed star match
            ("x*", "y", False),
            ("", "", True),
            ("", "a", False),
        ]
        for pattern, name, want in cases:
            with self.subTest(pattern=pattern, name=name):
                self.assertEqual(rename_glob.name_matches(pattern, name), want)


if __name__ == "__main__":
    unittest.main()
