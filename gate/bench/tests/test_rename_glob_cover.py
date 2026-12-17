"""The edit scope's cover of a moved file's pattern and fragment needles, and the token rule's stem-tail pairs (the Go
proof's editscope.go formCovered and tokenrule.go addStemFragmentPairs): a literal turning a pattern into the form whose
matches of the two base names are the old one's swapped, or a fragment into a fragment of the new base name, is a
rename; any other edit of either is refused. Invented move gate/zz/zz_out.py -> gate/zz/zz_handoff.py; expected values
written by hand from the rule."""

import dataclasses
import json
import unittest

from gate.bench import rename_map, rename_pairing
from gate.bench.tests import support_rename_editscope as test_rename_editscope
from gate.bench.tests import support_rename_scan as test_rename_scan

SOURCES = {"gate/zz/zz_out.py": "def go():\n    pass\n"}
MOVED = [{"from": "gate/zz/zz_out.py", "to": "gate/zz/zz_handoff.py"}]
YAML = "conf/x.yml"


def literal_refusals(before_value: str, after_value: str) -> list[str]:
    """The scan's refusals for one YAML line glob: "<before_value>" a literal turns into "<after_value>"."""
    before, after = f'glob: "{before_value}"\n', f'glob: "{after_value}"\n'
    literal = {"file": YAML, "line": 1, "from": f'"{before_value}"', "to": f'"{after_value}"'}
    return test_rename_scan.scan(SOURCES, {YAML: after}, {YAML: before}, files=MOVED, literals=[literal])[0]


def outside(old: str, new: str) -> str:
    return (
        f'literals[0]: conf/x.yml:1: "{old}" → "{new}" is outside the leftover scan of {old}'
        " (not qualified, not distinctive, conf/x.yml not in its fixed set)"
    )


class PatternAndFragmentLiteralCover(unittest.TestCase):
    def test_pattern_turned_into_the_new_names_form_is_a_rename(self) -> None:
        # the positive witness of the refusal below: the same harness refuses "*_out.py" -> "*_x.py"
        self.assertEqual(literal_refusals("*_out.py", "*_handoff.py"), [])

    def test_fragment_turned_into_the_new_names_fragment_is_a_rename(self) -> None:
        self.assertEqual(literal_refusals("_out.py", "_handoff.py"), [])

    def test_pattern_turned_into_one_that_does_not_swap_the_matches_is_refused(self) -> None:
        self.assertEqual(literal_refusals("*_out.py", "*_x.py"), [outside("_out", "_x")])

    def test_fragment_turned_into_no_fragment_of_the_new_name_is_refused(self) -> None:
        self.assertEqual(literal_refusals("_out.py", "_x.py"), [outside("_out", "_x")])

    def test_base_name_cover_stays(self) -> None:
        self.assertEqual(literal_refusals("gate/zz/zz_out.py", "gate/zz/zz_handoff.py"), [])


USES = "gate/zz/zz_uses.py"


def py_literal_refusals(before_value: str, after_value: str) -> list[str]:
    """The edit scope's refusals for one .py string "<before_value>" (line 1 of gate/zz/zz_uses.py) a literal turns
    into "<after_value>", under the same move."""
    sources = {**SOURCES, USES: f'NAME = "{before_value}"\n'}
    after = {USES: f'NAME = "{after_value}"\n'}
    literal = {"file": USES, "line": 1, "from": f'"{before_value}"', "to": f'"{after_value}"'}
    return test_rename_editscope.scan(sources, sources, after, files=MOVED, literals=[literal])


def py_outside(old: str, new: str) -> str:
    return (
        f'literals[0]: gate/zz/zz_uses.py:1: "{old}" → "{new}" is outside the leftover scan of {old}'
        " (not qualified, not distinctive, gate/zz/zz_uses.py not in its fixed set)"
    )


class PatternAndFragmentPythonLiteralCover(unittest.TestCase):
    """The same cover in a .py string, where rename_strings' scan reports the unedited token."""

    def test_pattern_turned_into_the_new_names_form_is_a_rename(self) -> None:
        # the positive witness of the refusal below: the same harness refuses "*_out.py" -> "*_x.py"
        self.assertEqual(py_literal_refusals("*_out.py", "*_handoff.py"), [])

    def test_fragment_turned_into_the_new_names_fragment_is_a_rename(self) -> None:
        self.assertEqual(py_literal_refusals("_out.py", "_handoff.py"), [])

    def test_pattern_turned_into_one_that_does_not_swap_the_matches_is_refused(self) -> None:
        self.assertEqual(py_literal_refusals("*_out.py", "*_x.py"), [py_outside("_out", "_x")])

    def test_fragment_turned_into_no_fragment_of_the_new_name_is_refused(self) -> None:
        self.assertEqual(py_literal_refusals("_out.py", "_x.py"), [py_outside("_out", "_x")])


def pairs(move_to: str) -> dict[str, list[str]]:
    """The token rule's pairs of the map moving gate/zz/zz_out.py to move_to (built past load_map, which refuses a
    move changing the extension, so the twin can reach rename_pairs)."""
    files = [{"from": "gate/zz/zz_out.py", "to": "gate/zz/zz_handoff.py"}]
    rmap = rename_map.load_map("m.json", json.dumps({"schema": 1, "commit": "c", "files": files}).encode())
    moved = dataclasses.replace(rmap.files[0], to=move_to)
    return rename_pairing.rename_pairs(dataclasses.replace(rmap, files=(moved,)))


class StemTailPairs(unittest.TestCase):
    def test_a_py_move_pairs_its_stem_tails(self) -> None:
        got = pairs("gate/zz/zz_handoff.py")
        self.assertEqual(got.get("_out"), ["_handoff"])
        self.assertEqual(got.get("out"), ["handoff"])

    def test_a_move_to_another_extension_pairs_no_stem_tails(self) -> None:
        # the positive witness: test_a_py_move_pairs_its_stem_tails, the same stems
        got = pairs("gate/zz/zz_handoff.txt")
        self.assertNotIn("_out", got)
        self.assertNotIn("out", got)


if __name__ == "__main__":
    unittest.main()
