"""The Python token rule's pairs for a file move (rename_pairing.rename_pairs), as the Go proof pairs them.
Expected pairs are written by hand from the rule's text."""

import dataclasses
import unittest

from gate.bench import rename_map, rename_pairing


class GoFileMovePairsTest(unittest.TestCase):
    """The token rule's pairs for a Go file move match the Go reference (tokenrule.go addFileMoveElements): a .go → .go
    move pairs its differing path elements without the extension, as a .py move pairs its dotted parts; the shared
    others/ rules run one map through both proofs' rule functions."""

    def test_go_file_move_pairs_its_base_name(self) -> None:
        moves = (rename_map.PathMove("p/z.go", "p/b.go"), rename_map.PathMove("q/x.py", "q/y.py"))
        rmap = dataclasses.replace(
            rename_map.load_map("TG-1.json", b'{"schema":1,"commit":"c","files":[{"from":"p/z.go","to":"p/b.go"}]}'),
            files=moves,
        )
        self.assertEqual(rename_pairing.rename_pairs(rmap), {"z": ["b"], "x": ["y"]})

    def test_move_to_another_extension_pairs_nothing(self) -> None:
        rmap = dataclasses.replace(
            rename_map.load_map("TG-1.json", b'{"schema":1,"commit":"c","files":[{"from":"p/z.go","to":"p/b.go"}]}'),
            files=(rename_map.PathMove("p/z.go", "p/b.txt"),),
        )
        self.assertEqual(rename_pairing.rename_pairs(rmap), {})
