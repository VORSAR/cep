"""The Python proof's compare after the break-it (S1.1c-12 W1 fix round, BK-P's F1, E8 and F2): a .py literals entry
is applied to the before side before the canonical compare, and a renamed member's keyword is rewritten only in a call
to dataclasses.replace or to an attribute ._replace. Expected verdicts are written by hand from FIX-ROUND.md."""

import json
import unittest

from gate.bench import renamecheck
from gate.bench.renamecheck import RenameMap, Verdict


def _map(py: tuple[tuple[str, str, str], ...], literals: tuple[dict[str, object], ...] = ()) -> RenameMap:
    """A map of py[] entries (module, object, to) and literals[] entries, read by the loader."""
    data: dict[str, object] = {"schema": 1, "commit": "refactor: names"}
    data["py"] = [{"module": m, "object": o, "to": t} for m, o, t in py]
    if literals:
        data["literals"] = list(literals)
    return renamecheck.load_map("test", json.dumps(data).encode())


def _compare(before: dict[str, str], after: dict[str, str], rmap: RenameMap) -> Verdict:
    """compare() with changed = every path on one side only or differing."""
    changed = frozenset(p for p in before.keys() | after.keys() if before.get(p) != after.get(p))
    return renamecheck.compare(before, after, rmap, changed)


ZZ = "gate/zz.py"
ZQ_RENAME = ("gate.zz", "zq_old", "zq_new")
ZQ_LITERAL = {"file": ZZ, "line": 2, "from": '"x.zq_old"', "to": '"x.zq_new"'}

REC = "pkg/rec.py"
REC_SHAPE = (
    "import dataclasses\n"
    "from dataclasses import dataclass\n"
    "\n"
    "\n"
    "@dataclass\n"
    "class Rec:\n"
    "    {field}: int = 0\n"
    "\n"
    "\n"
    "def replace(zq_f=0):\n"
    "    return zq_f\n"
    "\n"
    "\n"
    "def other():\n"
    "    return replace({call}=5)\n"
    "\n"
    "\n"
    "def build():\n"
    "    return Rec({field}=1)\n"
    "\n"
    "\n"
    "def make(r):\n"
    "    return dataclasses.replace(r, {field}=2)\n"
)
REC_FIELD = ("pkg.rec", "Rec.zq_f", "zq_g")

POINT = "pkg/point.py"
POINT_SHAPE = (
    "from typing import NamedTuple\n"
    "\n"
    "\n"
    "class Point(NamedTuple):\n"
    "    {field}: int = 0\n"
    "\n"
    "\n"
    "def bump(p):\n"
    "    return p._replace({field}=1)\n"
)


class LiteralAppliedTest(unittest.TestCase):
    """P-F1: each .py literals entry is applied to a copy of the before text used only for the canonical forms."""

    def test_literal_matching_the_after_string_is_equal(self) -> None:
        before = {ZZ: 'def zq_old(): ...\nS = "x.zq_old"\n'}
        after = {ZZ: 'def zq_new(): ...\nS = "x.zq_new"\n'}
        verdict = _compare(before, after, _map((ZQ_RENAME,), (ZQ_LITERAL,)))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
        self.assertEqual((verdict.modules, verdict.statements, verdict.renamed), (1, 2, 1))

    def test_literal_whose_to_is_not_the_after_string_differs(self) -> None:
        before = {ZZ: 'def zq_old(): ...\nS = "x.zq_old"\n'}
        after = {ZZ: 'def zq_new(): ...\nS = "x.zq_other"\n'}
        verdict = _compare(before, after, _map((ZQ_RENAME,), (ZQ_LITERAL,)))
        self.assertEqual((verdict.refused, verdict.differ), ((), ("gate.zz: statement 2 differs",)))


class ReplaceKeywordTest(unittest.TestCase):
    """P-E8 and F2: a renamed field's keyword is rewritten in dataclasses.replace(…) and ._replace(…) only; a repo
    function spelled replace keeps its keywords."""

    def test_repo_replace_keyword_renamed_with_the_field_differs(self) -> None:
        before = {REC: REC_SHAPE.format(field="zq_f", call="zq_f")}
        after = {REC: REC_SHAPE.format(field="zq_g", call="zq_g")}
        verdict = _compare(before, after, _map((REC_FIELD,)))
        self.assertEqual((verdict.refused, verdict.differ), ((), ("pkg.rec: other differs",)))

    def test_repo_replace_keyword_kept_with_the_field_renamed_is_equal(self) -> None:
        before = {REC: REC_SHAPE.format(field="zq_f", call="zq_f")}
        after = {REC: REC_SHAPE.format(field="zq_g", call="zq_f")}
        verdict = _compare(before, after, _map((REC_FIELD,)))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_named_tuple_replace_keyword_is_still_rewritten(self) -> None:
        before = {POINT: POINT_SHAPE.format(field="zq_f")}
        after = {POINT: POINT_SHAPE.format(field="zq_g")}
        verdict = _compare(before, after, _map((("pkg.point", "Point.zq_f", "zq_g"),)))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))


if __name__ == "__main__":
    unittest.main()
