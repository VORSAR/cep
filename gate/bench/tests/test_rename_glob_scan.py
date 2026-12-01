"""The pattern and fragment needles of a moved file in the leftover scan of non-.py files (decisions.md, S1.1c-12's
PR 1 review, answer 5; the Go proof's scanglob.go): a glob pattern whose match the move changes, or a word-boundary
fragment of the old base name the new one does not share, left in a string of a non-.py file is a leftover. Invented
move gate/zz/zz_out.py -> gate/zz/zz_handoff.py; expected values written by hand from the rule."""

import unittest

from gate.bench.tests import test_rename_scan

SOURCES = {"gate/zz/zz_out.py": "def go():\n    pass\n"}
MOVED = [{"from": "gate/zz/zz_out.py", "to": "gate/zz/zz_handoff.py"}]
YAML = "conf/x.yml"


def refused(after: str, before: str | None = None, **lists: object) -> list[str]:
    """The scan's refusals for one YAML file holding after (its before side before, else the same text)."""
    before_texts = None if before is None else {YAML: before}
    return test_rename_scan.scan(SOURCES, {YAML: after}, before_texts, files=MOVED, **lists)[0]


class MovedFilePatternAndFragment(unittest.TestCase):
    def test_pattern_or_fragment_left_is_refused(self) -> None:
        cases = {
            'glob: "*_out.py"\n': 'leftover conf/x.yml:1: "*_out.py" (pattern)',
            'path: "gate/zz/z?_out.py"\n': 'leftover conf/x.yml:1: "gate/zz/z?_out.py" (pattern)',
            'suffix: "_out.py"\n': 'leftover conf/x.yml:1: "_out.py" (fragment)',
            'tail: "out.py"\n': 'leftover conf/x.yml:1: "out.py" (fragment)',
        }
        for text, want in cases.items():
            with self.subTest(text=text):
                self.assertEqual(refused(text), [want])

    def test_pattern_left_in_json_value_is_refused(self) -> None:
        got = test_rename_scan.scan(SOURCES, {"conf/x.json": '{"glob": "*_out.py"}\n'}, files=MOVED)[0]
        self.assertEqual(got, ['leftover conf/x.json:1: "*_out.py" (pattern)'])

    def test_pattern_the_before_side_holds_entering_is_refused(self) -> None:
        # deviation 1 (GLOB-GO): a token matching the new base name only is a leftover when the before side holds it
        self.assertEqual(refused('glob: "*_handoff.py"\n'), ['leftover conf/x.yml:1: "*_handoff.py" (pattern)'])

    def test_pattern_written_for_the_new_name_is_equal(self) -> None:
        # the positive witness: test_pattern_the_before_side_holds_entering_is_refused, the same token
        self.assertEqual(refused('glob: "*_handoff.py"\n', before='glob: "*_out.py"\n'), [])

    def test_neighbours_and_comment_are_equal(self) -> None:
        # the positive witness: test_pattern_or_fragment_left_is_refused, the same harness
        text = 'globs: ["zz_*.py", "*.py", "other/*_out.py", "zz_", ".py", "_"]\n# "*_out.py" "_out.py"\n'
        self.assertEqual(refused(text), [])

    def test_kept_pattern_is_equal(self) -> None:
        kept = {"file": YAML, "line": 1, "index": 0, "text": '"*_out.py"'}
        self.assertEqual(refused('glob: "*_out.py"\n', kept=[kept]), [])


if __name__ == "__main__":
    unittest.main()
