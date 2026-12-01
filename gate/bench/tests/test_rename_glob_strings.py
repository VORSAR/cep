"""The pattern and fragment needles of a moved file in the .py string scan (decisions.md, S1.1c-12's PR 1 review,
answer 5; the Go proof's scanglob.go): a glob pattern whose match the move changes, or a word-boundary fragment of the
old base name the new one does not share, left in an after-side .py string is a leftover; a docstring and a comment
never count. Invented move gate/zz/zz_out.py -> gate/zz/zz_handoff.py; expected values written by hand from the rule."""

import json
import unittest

from gate.bench import rename_map, rename_scopes, rename_strings

MOVED_BODY = "def go():\n    pass\n"
USER = "gate/zz/zz_uses.py"


def refused(after: str, before: str | None = None, kept: tuple[object, ...] = ()) -> list[str]:
    """The .py string scan's refusals for one module of the tree holding after (its before side before, else the same
    text), the moved module beside it."""
    top: dict[str, object] = {"schema": 1, "commit": "c"}
    top["files"] = [{"from": "gate/zz/zz_out.py", "to": "gate/zz/zz_handoff.py"}]
    if kept:
        top["kept"] = list(kept)
    rmap = rename_map.load_map("test", json.dumps(top).encode())
    before_texts = {"gate/zz/zz_out.py": MOVED_BODY, USER: after if before is None else before}
    after_texts = {"gate/zz/zz_handoff.py": MOVED_BODY, USER: after}
    before_index, after_index = rename_scopes.index_modules(before_texts), rename_scopes.index_modules(after_texts)
    return rename_strings.string_refusals(before_index, after_index, rmap, [], before_texts, after_texts)


class MovedFilePatternAndFragmentInAPyString(unittest.TestCase):
    def test_pattern_or_fragment_left_is_refused(self) -> None:
        cases = {
            'import glob\nFOUND = glob.glob("*_out.py")\n': f'leftover {USER}:2: "*_out.py" (pattern)',
            'PATH = "gate/zz/z?_out.py"\n': f'leftover {USER}:1: "gate/zz/z?_out.py" (pattern)',
            'def ends(name):\n    return name.endswith("_out.py")\n': f'leftover {USER}:2: "_out.py" (fragment)',
            'TAIL = "out.py"\n': f'leftover {USER}:1: "out.py" (fragment)',
        }
        for text, want in cases.items():
            with self.subTest(text=text):
                self.assertEqual(refused(text), [want])

    def test_pattern_the_before_side_holds_entering_is_refused(self) -> None:
        # deviation 1 (GLOB-GO): a token matching the new base name only is a leftover when the before side holds it
        self.assertEqual(refused('GLOB = "*_handoff.py"\n'), [f'leftover {USER}:1: "*_handoff.py" (pattern)'])

    def test_pattern_written_for_the_new_name_is_equal(self) -> None:
        # the positive witness: test_pattern_the_before_side_holds_entering_is_refused, the same token
        self.assertEqual(refused('GLOB = "*_handoff.py"\n', before='GLOB = "*_out.py"\n'), [])

    def test_neighbours_docstring_and_comment_are_equal(self) -> None:
        # the positive witness: test_pattern_or_fragment_left_is_refused, the same harness
        text = (
            '"""*_out.py"""\n'
            'GLOBS = ["zz_*.py", "*.py", "other/*_out.py", "zz_", ".py", "_"]  # "*_out.py" "_out.py"\n'
            "def tail():\n"
            '    """_out.py"""\n'
        )
        self.assertEqual(refused(text), [])

    def test_kept_pattern_is_equal(self) -> None:
        # the positive witness: test_pattern_or_fragment_left_is_refused's first case, the same token unkept
        kept = {"file": USER, "line": 1, "index": 0, "text": '"*_out.py"'}
        self.assertEqual(refused('GLOB = "*_out.py"\n', kept=(kept,)), [])


if __name__ == "__main__":
    unittest.main()
