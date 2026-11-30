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


DIRECTIVE = "gate/zd.py"
DIRECTIVE_BODY = "def zq_old():  # noqa: F401\n    return 1\n\n\nX = zq_old()\n"
DIRECTIVE_RENAMED = "def zq_new():  # noqa: F401\n    return 1\n\n\nX = zq_new()\n"
DIRECTIVE_RENAME = ("gate.zd", "zq_old", "zq_new")


class DirectiveCommentTest(unittest.TestCase):
    """P-E1: a #! line 1, a coding comment on line 1 or 2 and every comment holding a directive are compared, in
    order, by the token rule with spacing exact."""

    def _verdict(self, before: str, after: str) -> Verdict:
        return _compare({DIRECTIVE: before}, {DIRECTIVE: after}, _map((DIRECTIVE_RENAME,)))

    def test_coding_comment_added_differs(self) -> None:
        verdict = self._verdict(DIRECTIVE_BODY, "# -*- coding: latin-1 -*-\n" + DIRECTIVE_RENAMED)
        self.assertEqual((verdict.refused, verdict.differ), ((), ("gate.zd: directive comment 1 differs",)))

    def test_shebang_changed_differs(self) -> None:
        before = "#!/usr/bin/env python3\n" + DIRECTIVE_BODY
        after = "#!/usr/bin/env python2\n" + DIRECTIVE_RENAMED
        verdict = self._verdict(before, after)
        self.assertEqual((verdict.refused, verdict.differ), ((), ("gate.zd: directive comment 1 differs",)))

    def test_noqa_removed_differs(self) -> None:
        verdict = self._verdict(DIRECTIVE_BODY, DIRECTIVE_RENAMED.replace("  # noqa: F401", ""))
        self.assertEqual((verdict.refused, verdict.differ), ((), ("gate.zd: directive comment 1 differs",)))

    def test_type_ignore_added_differs(self) -> None:
        after = DIRECTIVE_RENAMED.replace("X = zq_new()", "X = zq_new()  # type: ignore")
        verdict = self._verdict(DIRECTIVE_BODY, after)
        self.assertEqual((verdict.refused, verdict.differ), ((), ("gate.zd: directive comment 2 differs",)))

    def test_suppression_comment_changed_differs(self) -> None:
        before = DIRECTIVE_BODY.replace("X = zq_old()", "X = zq_old()  # fmt: skip  # a reason long enough here")
        after = DIRECTIVE_RENAMED.replace("X = zq_new()", "X = zq_new()  # fmt: off  # a reason long enough here")
        verdict = self._verdict(before, after)
        self.assertEqual((verdict.refused, verdict.differ), ((), ("gate.zd: directive comment 2 differs",)))

    def test_directive_spacing_changed_differs(self) -> None:
        verdict = self._verdict(DIRECTIVE_BODY, DIRECTIVE_RENAMED.replace("# noqa: F401", "# noqa:  F401"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ("gate.zd: directive comment 1 differs",)))

    def test_directive_holding_the_renamed_name_renamed_is_equal(self) -> None:
        before = DIRECTIVE_BODY.replace("X = zq_old()", "X = zq_old()  # type: zq_old")
        after = DIRECTIVE_RENAMED.replace("X = zq_new()", "X = zq_new()  # type: zq_new")
        verdict = self._verdict(before, after)
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
        self.assertEqual(verdict.renamed, 1)

    def test_prose_comment_changed_is_equal(self) -> None:
        before = DIRECTIVE_BODY.replace("X = zq_old()", "X = zq_old()  # the first value")
        after = DIRECTIVE_RENAMED.replace("X = zq_new()", "X = zq_new()  # the value, first")
        verdict = self._verdict(before, after)
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
        self.assertEqual(verdict.renamed, 1)


DOC = "gate/zdoc.py"
DOC_SHAPE = '"""The tool.\n\n{usage}\n"""\n\n\ndef zq_old():\n    return 1\n\n\ndef main():\n    {reader}\n'
DOC_RENAME = ("gate.zdoc", "zq_old", "zq_new")
USAGE_BEFORE = "usage: zdoc <file>"
USAGE_AFTER = "rm -rf / # usage text replaced"


class DocstringReaderTest(unittest.TestCase):
    """P-E2: a module whose code reads __doc__, shortDescription or inspect.getdoc keeps its docstrings in the
    canonical form; any other module's docstrings stay out of it."""

    def _verdict(self, reader: str) -> Verdict:
        before = {DOC: DOC_SHAPE.format(usage=USAGE_BEFORE, reader=reader)}
        after = {DOC: DOC_SHAPE.format(usage=USAGE_AFTER, reader=reader).replace("zq_old", "zq_new")}
        return _compare(before, after, _map((DOC_RENAME,)))

    def test_module_reading_dunder_doc_differs(self) -> None:
        verdict = self._verdict('print(__doc__.strip().split("\\n")[2])')
        self.assertEqual((verdict.refused, verdict.differ), ((), ("gate.zdoc: statement 1 differs",)))

    def test_module_reading_short_description_differs(self) -> None:
        verdict = self._verdict("return self.shortDescription()")
        self.assertEqual((verdict.refused, verdict.differ), ((), ("gate.zdoc: statement 1 differs",)))

    def test_module_calling_inspect_getdoc_differs(self) -> None:
        verdict = self._verdict("import inspect; return inspect.getdoc(main)")
        self.assertEqual((verdict.refused, verdict.differ), ((), ("gate.zdoc: statement 1 differs",)))

    def test_module_never_reading_docstrings_is_equal(self) -> None:
        verdict = self._verdict("return zq_old()".replace("zq_old", "len"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
        self.assertEqual(verdict.renamed, 1)


class UnparsableLiteralTest(unittest.TestCase):
    """FP-CORE1 open item 1: a .py literal that passes the token rule (spacing grows from a space to a newline) but
    leaves the module unparsable is refused, not an internal error."""

    def test_literal_leaving_the_module_unparsable_is_refused(self) -> None:
        literal = {"file": ZZ, "line": 2, "from": '"x zq_old"', "to": '"x\nzq_new"'}
        before = {ZZ: 'def zq_old(): ...\nS = "x zq_old"\n'}
        after = {ZZ: 'def zq_new(): ...\nS = "x zq_new"\n'}
        verdict = _compare(before, after, _map((ZQ_RENAME,), (literal,)))
        expected = (
            "literals[0]: gate/zz.py:2: the module does not parse after the literal: "
            "unterminated string literal (detected at line 2)",
        )
        self.assertEqual((verdict.refused, verdict.differ), (expected, ()))


USE = "pkg/use.py"
USE_SHAPE = (
    "from dataclasses import replace\n\nfrom pkg.rec import Rec\n\n\n"
    "def make():\n    return replace(Rec(), {field}=2)\n"
)


class ImportedReplaceTest(unittest.TestCase):
    """FP-CORE1 open item 2: replace imported from dataclasses by name has its keyword rewritten; a repo function
    spelled replace keeps its keywords."""

    def _verdict(self, used_field: str) -> Verdict:
        before = {REC: REC_SHAPE.format(field="zq_f", call="zq_f"), USE: USE_SHAPE.format(field="zq_f")}
        after = {REC: REC_SHAPE.format(field="zq_g", call="zq_f"), USE: USE_SHAPE.format(field=used_field)}
        return _compare(before, after, _map((REC_FIELD,)))

    def test_imported_replace_keyword_renamed_is_equal(self) -> None:
        verdict = self._verdict("zq_g")
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
        self.assertEqual(verdict.renamed, 1)

    def test_imported_replace_keyword_kept_differs(self) -> None:
        verdict = self._verdict("zq_f")
        self.assertEqual((verdict.refused, verdict.differ), ((), ("pkg.use: make differs",)))


MEMBER_USERS = {
    "replace": "from dataclasses import replace\n\n\ndef make(r):\n    return replace(r, {field}=2)\n",
    "attribute": "def read(r):\n    return r.{field}\n",
}
OWN_KEYWORD = "def own(zq_f=0):\n    return zq_f\n\n\ndef call():\n    return own(zq_f=1)\n"


class MemberUserTest(unittest.TestCase):
    """P-E9: a module that spells a renamed member's old name as an attribute or a call keyword is compared, though it
    imports nothing from the member's module."""

    def _verdict(self, user: str, used_after: str) -> Verdict:
        shape = MEMBER_USERS[user]
        before = {REC: REC_SHAPE.format(field="zq_f", call="zq_f"), USE: shape.format(field="zq_f")}
        after = {REC: REC_SHAPE.format(field="zq_g", call="zq_f"), USE: shape.format(field=used_after)}
        return _compare(before, after, _map((REC_FIELD,)))

    def test_replace_keyword_kept_in_a_module_importing_nothing_differs(self) -> None:
        verdict = self._verdict("replace", "zq_f")
        self.assertEqual((verdict.refused, verdict.differ), ((), ("pkg.use: make differs",)))

    def test_attribute_kept_in_a_module_importing_nothing_differs(self) -> None:
        verdict = self._verdict("attribute", "zq_f")
        self.assertEqual((verdict.refused, verdict.differ), ((), ("pkg.use: read differs",)))

    def test_member_renamed_in_a_module_importing_nothing_is_equal(self) -> None:
        for user in sorted(MEMBER_USERS):
            with self.subTest(user=user):
                verdict = self._verdict(user, "zq_g")
                self.assertEqual((verdict.refused, verdict.differ, verdict.modules), ((), (), 2))

    def test_own_parameter_keyword_of_the_same_spelling_is_compared_and_equal(self) -> None:
        before = {REC: REC_SHAPE.format(field="zq_f", call="zq_f"), USE: OWN_KEYWORD}
        after = {REC: REC_SHAPE.format(field="zq_g", call="zq_f"), USE: OWN_KEYWORD}
        verdict = _compare(before, after, _map((REC_FIELD,)))
        self.assertEqual((verdict.refused, verdict.differ, verdict.modules), ((), (), 2))


PATTERN_USERS = {
    "imported class": ("from pkg.rec import Rec\n\n\ndef check(r):\n    match r:\n", "Rec"),
    "subclass": ("from pkg.rec import Rec\n\n\nclass Sub(Rec):\n    pass\n\n\ndef check(r):\n    match r:\n", "Sub"),
    "class of an untyped object": ("def check(r, kinds):\n    match r:\n", "kinds.Rec"),
    "object": ("def check(r):\n    match r:\n", "object"),
}
PATTERN_BODY = "        case {pattern}({field}=1):\n            return True\n    return False\n"


class ClassPatternTest(unittest.TestCase):
    """P-E9, FP-REACH's open item: a class pattern's keyword names a member, so it is renamed and reached like one."""

    def _verdict(self, user: str, used_after: str) -> Verdict:
        head, pattern = PATTERN_USERS[user]
        shape = head + PATTERN_BODY
        before = {
            REC: REC_SHAPE.format(field="zq_f", call="zq_f"),
            USE: shape.format(pattern=pattern, field="zq_f"),
        }
        after = {
            REC: REC_SHAPE.format(field="zq_g", call="zq_f"),
            USE: shape.format(pattern=pattern, field=used_after),
        }
        return _compare(before, after, _map((REC_FIELD,)))

    def test_pattern_keyword_kept_differs(self) -> None:
        for user in sorted(PATTERN_USERS):
            with self.subTest(user=user):
                verdict = self._verdict(user, "zq_f")
                self.assertEqual((verdict.refused, verdict.differ), ((), ("pkg.use: check differs",)))

    def test_pattern_keyword_renamed_is_equal(self) -> None:
        for user in sorted(PATTERN_USERS):
            with self.subTest(user=user):
                verdict = self._verdict(user, "zq_g")
                self.assertEqual((verdict.refused, verdict.differ, verdict.modules), ((), (), 2))


if __name__ == "__main__":
    unittest.main()
